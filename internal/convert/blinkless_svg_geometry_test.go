package convert

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 101.1 SVG geometry and markers: cx, cy, d, marker, marker-end,
// marker-mid, marker-start, path-length, r, rx, ry, vector-effect, x, y.
// Inline SVG rasterizes to one embedded PNG, so each case asserts on the
// inflated image samples (plus the soft mask) rather than on vector ops.
// Every case differs from its control by one declaration: a valid inline
// CSS value must replace the presentation attribute, and a malformed later
// declaration must leave the earlier valid value (or the attribute) alone.

type svgGeomRaster struct {
	w, h  int
	rgb   []byte
	alpha []byte // nil means fully opaque
}

var svgGeomImageRe = regexp.MustCompile(`/Subtype /Image /Width (\d+) /Height (\d+) /ColorSpace /(DeviceRGB|DeviceG` +
	`ray)`)

func svgGeomRasterize(t *testing.T, body string) (svgGeomRaster, pdf.ImageBox) {
	t.Helper()

	return svgGeomRasterizeRules(t, "", body)
}

// svgGeomDecodeImage decompresses one image XObject payload from
// its dictionary match and returns the plain bytes with the parsed
// dimensions and color space.
func svgGeomDecodeImage(t *testing.T, raw []byte, match []int) ([]byte, int, int, string) {
	t.Helper()

	loc := match[0]
	tail := raw[loc:min(loc+512, len(raw))]

	lenMatch := regexp.MustCompile(`/Length (\d+)`).FindSubmatch(tail)
	if lenMatch == nil {
		t.Fatalf("image dict without length near %q", tail[:60])
	}

	length, err := strconv.Atoi(string(lenMatch[1]))
	if err != nil {
		t.Fatal(err)
	}

	streamAt := bytes.Index(tail, []byte("stream"))
	if streamAt < 0 {
		t.Fatal("image dict without stream")
	}

	start := loc + streamAt + len("stream")

	if raw[start] == '\r' {
		start++
	}

	start++ // newline after the stream keyword

	compressed := raw[start : start+length]

	reader, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}

	plain, err := io.ReadAll(reader)
	_ = reader.Close()

	if err != nil {
		t.Fatal(err)
	}

	iw, _ := strconv.Atoi(string(raw[match[2]:match[3]]))
	ih, _ := strconv.Atoi(string(raw[match[4]:match[5]]))
	space := string(raw[match[6]:match[7]])

	return plain, iw, ih, space
}

func svgGeomRasterizeRules(t *testing.T, rules, body string) (svgGeomRaster, pdf.ImageBox) {
	t.Helper()

	ops, raw := printReplacedImagePDF(t, rules, body)
	img := replacedOneImage(t, ops)

	var rgbStream, grayStream []byte

	var w, h int

	for _, match := range svgGeomImageRe.FindAllSubmatchIndex(raw, -1) {
		plain, iw, ih, space := svgGeomDecodeImage(t, raw, match)

		if space == "DeviceRGB" {
			w, h, rgbStream = iw, ih, plain
		} else {
			grayStream = plain
		}
	}

	if rgbStream == nil || len(rgbStream) != w*h*3 {
		t.Fatalf("rgb stream %d bytes for %dx%d", len(rgbStream), w, h)
	}

	if grayStream != nil && len(grayStream) != w*h {
		t.Fatalf("alpha stream %d bytes for %dx%d", len(grayStream), w, h)
	}

	return svgGeomRaster{w: w, h: h, rgb: rgbStream, alpha: grayStream}, img
}

func (r svgGeomRaster) at(fx, fy float64) (int, int, int, int) {
	x := min(max(int(fx*float64(r.w)), 0), r.w-1)
	y := min(max(int(fy*float64(r.h)), 0), r.h-1)
	off := (y*r.w + x) * 3
	alpha := 255

	if r.alpha != nil {
		alpha = int(r.alpha[y*r.w+x])
	}

	return int(r.rgb[off]), int(r.rgb[off+1]), int(r.rgb[off+2]), alpha
}

func (r svgGeomRaster) painted(fx, fy float64, pred func(red, green, blue int) bool) bool {
	red, green, blue, alpha := r.at(fx, fy)

	return alpha > 128 && pred(red, green, blue)
}

func svgGeomIsRed(red, green, blue int) bool { return red > 180 && green < 110 && blue < 110 }

func svgGeomIsBlue(red, green, blue int) bool { return blue > 180 && red < 110 && green < 110 }

func svgGeomIsBlack(red, green, blue int) bool { return red < 70 && green < 70 && blue < 70 }

func svgGeomSVG(inner string) string {
	return `<svg width="100" height="60" viewBox="0 0 100 60">` + inner + `</svg>`
}

func checkGeomPoint(t *testing.T, label string, raster svgGeomRaster, fx, fy float64, pred func(int, int, int) bool,
	want bool) {
	t.Helper()

	if got := raster.painted(fx, fy, pred); got != want {
		red, green, blue, alpha := raster.at(fx, fy)
		t.Errorf("%s: painted(%g,%g)=%v want %v (rgba %d %d %d %d)", label, fx, fy, got, want, red, green, blue, alpha)
	}
}

// svgGeomOverrideCase is one CSS-overrides-attribute row.
type svgGeomOverrideCase struct {
	name       string
	control    string // shape with the presentation attribute only
	styled     string // same shape, one CSS geometry declaration added
	attrPoint  [2]float64
	movedPoint [2]float64
	// attrPointRedStyled is false when the point is only inside the
	// attribute geometry; for a pure resize (r/rx/ry) the shared center
	// stays red in both.
	attrPointRedStyled bool
}

// svgGeomOverrideCases returns the CSS-overrides table.
func svgGeomOverrideCases() []svgGeomOverrideCase {
	return []svgGeomOverrideCase{
		{
			name:       "cx",
			control:    `<circle cx="20" cy="30" r="12" fill="#ff0000"/>`,
			styled:     `<circle cx="20" cy="30" r="12" fill="#ff0000" style="cx:72"/>`,
			attrPoint:  [2]float64{0.20, 0.5},
			movedPoint: [2]float64{0.72, 0.5},
		},
		{
			name:       "cy",
			control:    `<circle cx="50" cy="15" r="10" fill="#ff0000"/>`,
			styled:     `<circle cx="50" cy="15" r="10" fill="#ff0000" style="cy:45"/>`,
			attrPoint:  [2]float64{0.5, 0.25},
			movedPoint: [2]float64{0.5, 0.75},
		},
		{
			name:               "r",
			attrPointRedStyled: true,
			control:            `<circle cx="50" cy="30" r="6" fill="#ff0000"/>`,
			styled:             `<circle cx="50" cy="30" r="6" fill="#ff0000" style="r:18"/>`,
			attrPoint:          [2]float64{0.50, 0.5},
			movedPoint:         [2]float64{0.63, 0.5},
		},
		{
			name:               "rx",
			attrPointRedStyled: true,
			control:            `<ellipse cx="50" cy="30" rx="10" ry="20" fill="#ff0000"/>`,
			styled:             `<ellipse cx="50" cy="30" rx="10" ry="20" fill="#ff0000" style="rx:35"/>`,
			attrPoint:          [2]float64{0.50, 0.5},
			movedPoint:         [2]float64{0.80, 0.5},
		},
		{
			name:               "ry",
			attrPointRedStyled: true,
			control:            `<ellipse cx="50" cy="30" rx="35" ry="8" fill="#ff0000"/>`,
			styled:             `<ellipse cx="50" cy="30" rx="35" ry="8" fill="#ff0000" style="ry:22"/>`,
			attrPoint:          [2]float64{0.5, 0.5},
			movedPoint:         [2]float64{0.5, 0.83},
		},
		{
			name:       "x",
			control:    `<rect x="10" y="18" width="30" height="24" fill="#ff0000"/>`,
			styled:     `<rect x="10" y="18" width="30" height="24" fill="#ff0000" style="x:60"/>`,
			attrPoint:  [2]float64{0.25, 0.5},
			movedPoint: [2]float64{0.75, 0.5},
		},
		{
			name:       "y",
			control:    `<rect x="35" y="5" width="30" height="20" fill="#ff0000"/>`,
			styled:     `<rect x="35" y="5" width="30" height="20" fill="#ff0000" style="y:35"/>`,
			attrPoint:  [2]float64{0.5, 0.25},
			movedPoint: [2]float64{0.5, 0.75},
		},
	}
}

func TestPrintSVGGeometryCSSOverridesAttrs(t *testing.T) {
	t.Parallel()

	for _, testCase := range svgGeomOverrideCases() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			control, _ := svgGeomRasterize(t, svgGeomSVG(testCase.control))
			styled, _ := svgGeomRasterize(t, svgGeomSVG(testCase.styled))

			checkGeomPoint(t, testCase.name+" control at attr", control, testCase.attrPoint[0], testCase.attrPoint[1],
				svgGeomIsRed, true)
			checkGeomPoint(t, testCase.name+" control at css", control, testCase.movedPoint[0], testCase.movedPoint[1],
				svgGeomIsRed, false)
			checkGeomPoint(t, testCase.name+" css at attr", styled, testCase.attrPoint[0], testCase.attrPoint[1], svgGeomIsRed,
				testCase.attrPointRedStyled)
			checkGeomPoint(t, testCase.name+" css at css", styled, testCase.movedPoint[0], testCase.movedPoint[1],
				svgGeomIsRed, true)
		})
	}

	// A malformed later declaration preserves the earlier valid one, and a
	// lone malformed declaration leaves the presentation attribute in place.
	malformed := []struct {
		name      string
		shape     string
		attrPoint [2]float64
		cssPoint  [2]float64
	}{
		{"valid kept over later bogus", `<circle cx="20" cy="30" r="12" fill="#ff0000" style="cx:72;cx:bogus"/>`,
			[2]float64{0.20, 0.5}, [2]float64{0.72, 0.5}},
		{"bogus only keeps attr", `<circle cx="20" cy="30" r="12" fill="#ff0000" style="cx:bogus"/>`, [2]float64{0.20, 0.5},
			[2]float64{0.72, 0.5}},
		{"negative r keeps attr", `<circle cx="50" cy="30" r="12" fill="#ff0000" style="r:-5"/>`, [2]float64{0.58, 0.5},
			[2]float64{0.72, 0.5}},
	}

	for _, testCase := range malformed {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			raster, _ := svgGeomRasterize(t, svgGeomSVG(testCase.shape))
			wantAttr := testCase.name != "valid kept over later bogus"

			checkGeomPoint(t, testCase.name+" attr", raster, testCase.attrPoint[0], testCase.attrPoint[1], svgGeomIsRed,
				wantAttr)
			checkGeomPoint(t, testCase.name+" css", raster, testCase.cssPoint[0], testCase.cssPoint[1], svgGeomIsRed, !wantAttr)
		})
	}
}

func TestPrintSVGGeometryPathD(t *testing.T) {
	t.Parallel()

	const small = `<path d="M10 10 h4 v4 h-4 Z" fill="#ff0000"/>`

	control, _ := svgGeomRasterize(t, svgGeomSVG(small))
	checkGeomPoint(t, "attr d small rect", control, 0.12, 0.20, svgGeomIsRed, true)
	checkGeomPoint(t, "attr d far rect", control, 0.75, 0.5, svgGeomIsRed, false)

	styled, _ := svgGeomRasterize(t, svgGeomSVG(
		`<path d="M10 10 h4 v4 h-4 Z" fill="#ff0000" style="d:path('M60 10 H90 V50 H60 Z')"/>`))
	checkGeomPoint(t, "css d far rect", styled, 0.75, 0.5, svgGeomIsRed, true)
	checkGeomPoint(t, "css d small rect gone", styled, 0.12, 0.20, svgGeomIsRed, false)

	bogusAfter, _ := svgGeomRasterize(t, svgGeomSVG(
		`<path d="M10 10 h4 v4 h-4 Z" fill="#ff0000" style="d:path('M60 10 H90 V50 H60 Z');d:bogus"/>`))
	checkGeomPoint(t, "css d kept over bogus", bogusAfter, 0.75, 0.5, svgGeomIsRed, true)

	noneValue, _ := svgGeomRasterize(t, svgGeomSVG(
		`<path d="M10 10 h4 v4 h-4 Z" fill="#ff0000" style="d:none"/>`))
	checkGeomPoint(t, "css d none keeps attr", noneValue, 0.12, 0.20, svgGeomIsRed, true)
	checkGeomPoint(t, "css d none far empty", noneValue, 0.75, 0.5, svgGeomIsRed, false)
}

const svgGeomMarkerDefs = `<defs>` +
	`<marker id="dotr" markerWidth="10" markerHeight="10" refX="5" refY="5" orient="auto"><circle cx="5" cy="5" r="3.5` +
	`" fill="#ff0000"/></marker>` +
	`<marker id="dotb" markerWidth="10" markerHeight="10" refX="5" refY="5" orient="auto"><circle cx="5" cy="5" r="3.5` +
	`" fill="#0000ff"/></marker>` +
	`</defs>`

func TestPrintSVGGeometryMarkers(t *testing.T) {
	t.Parallel()

	const line = `<path d="M8 30 L92 30" fill="none" stroke="#000000" stroke-width="2" %s/>`

	rasterizeLine := func(t *testing.T, extra string, style string) svgGeomRaster {
		t.Helper()

		shape := svgGeomLineExtra(line, extra, style)

		raster, _ := svgGeomRasterize(t, svgGeomSVG(svgGeomMarkerDefs+shape))

		return raster
	}

	noMarker := rasterizeLine(t, "", "")
	checkGeomPoint(t, "no marker at end", noMarker, 0.92, 0.5, svgGeomIsRed, false)

	endAttr := rasterizeLine(t, `marker-end="url(#dotr)"`, "")
	checkGeomPoint(t, "marker-end attr at end", endAttr, 0.92, 0.5, svgGeomIsRed, true)
	checkGeomPoint(t, "marker-end attr not at start", endAttr, 0.08, 0.5, svgGeomIsRed, false)

	endCSS := rasterizeLine(t, "", "marker-end:url(#dotr)")
	checkGeomPoint(t, "marker-end css at end", endCSS, 0.92, 0.5, svgGeomIsRed, true)

	endOverride := rasterizeLine(t, `marker-end="url(#dotr)"`, "marker-end:url(#dotb)")
	checkGeomPoint(t, "marker-end css blue", endOverride, 0.92, 0.5, svgGeomIsBlue, true)
	checkGeomPoint(t, "marker-end css not red", endOverride, 0.92, 0.5, svgGeomIsRed, false)

	endNone := rasterizeLine(t, `marker-end="url(#dotr)"`, "marker-end:none")
	checkGeomPoint(t, "marker-end css none removes", endNone, 0.92, 0.5, svgGeomIsRed, false)

	startAttr := rasterizeLine(t, `marker-start="url(#dotr)"`, "")
	checkGeomPoint(t, "marker-start attr at start", startAttr, 0.08, 0.5, svgGeomIsRed, true)
	checkGeomPoint(t, "marker-start attr not at end", startAttr, 0.92, 0.5, svgGeomIsRed, false)

	const elbow = `<path d="M8 45 L50 15 L92 45" fill="none" stroke="#000000" stroke-width="2" %s/>`

	midCSS, _ := svgGeomRasterize(t, svgGeomSVG(svgGeomMarkerDefs+svgGeomLineExtra(elbow, "", "marker-mid:url(#dotr)")))
	checkGeomPoint(t, "marker-mid css at vertex", midCSS, 0.5, 0.25, svgGeomIsRed, true)
	checkGeomPoint(t, "marker-mid css not at end", midCSS, 0.92, 0.75, svgGeomIsRed, false)

	// The shorthand expands onto all three vertices; the serializer splits
	// the shape so the canvas draws each marker on the real path.
	shorthand, _ := svgGeomRasterize(t, svgGeomSVG(svgGeomMarkerDefs+svgGeomLineExtra(elbow, "", "marker:url(#dotr)")))
	checkGeomPoint(t, "marker shorthand at start", shorthand, 0.08, 0.75, svgGeomIsRed, true)
	checkGeomPoint(t, "marker shorthand at mid", shorthand, 0.5, 0.25, svgGeomIsRed, true)
	checkGeomPoint(t, "marker shorthand at end", shorthand, 0.92, 0.75, svgGeomIsRed, true)

	shorthandAttr, _ := svgGeomRasterize(t, svgGeomSVG(svgGeomMarkerDefs+svgGeomLineExtra(elbow, `marker="url(#dotr)"`,
		"")))
	checkGeomPoint(t, "marker attr shorthand at end", shorthandAttr, 0.92, 0.75, svgGeomIsRed, true)
}

func svgGeomLineExtra(template, extra, style string) string {
	shape := ""

	if extra != "" {
		shape += extra + " "
	}

	if style != "" {
		shape += `style="` + style + `" `
	}

	return fmt.Sprintf(template, shape)
}

func TestPrintSVGGeometryPathLength(t *testing.T) {
	t.Parallel()

	// The path measures 80 units. dasharray 20 20 paints [10,30) then a gap
	// to 50. path-length 160 halves every dash: on at 35, off at 25.
	const shape = `<path d="M10 30 H90" fill="none" stroke="#000000" stroke-width="6" stroke-dasharray="20 20" %s/>`

	cases := []struct {
		name  string
		extra string
		at35  bool // black at x=35 (halved dashes)
		at25  bool // black at x=25 (unscaled dashes)
	}{
		{"control unscaled", "", false, true},
		{"attr pathLength halves dashes", `pathLength="160"`, true, false},
		{"css path-length halves dashes", ``, true, false},
		{"css path-length overrides attr", `pathLength="160"`, false, true},
		{"css none disables attr", `pathLength="160"`, false, true},
	}

	styles := map[string]string{
		"control unscaled":               "",
		"attr pathLength halves dashes":  "",
		"css path-length halves dashes":  "path-length:160",
		"css path-length overrides attr": "path-length:80",
		"css none disables attr":         "path-length:none",
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			raster, _ := svgGeomRasterize(t, svgGeomSVG(svgGeomLineExtra(shape, testCase.extra, styles[testCase.name])))

			checkGeomPoint(t, testCase.name+" x35", raster, 0.35, 0.5, svgGeomIsBlack, testCase.at35)
			checkGeomPoint(t, testCase.name+" x25", raster, 0.25, 0.5, svgGeomIsBlack, testCase.at25)
		})
	}
}

func svgGeomBlackRunHeight(raster svgGeomRaster, fx float64) int {
	x := min(max(int(fx*float64(raster.w)), 0), raster.w-1)
	count := 0

	for y := range raster.h {
		off := (y*raster.w + x) * 3
		alpha := 255

		if raster.alpha != nil {
			alpha = int(raster.alpha[y*raster.w+x])
		}

		if alpha > 128 && svgGeomIsBlack(int(raster.rgb[off]), int(raster.rgb[off+1]), int(raster.rgb[off+2])) {
			count++
		}
	}

	return count
}

func TestPrintSVGGeometryVectorEffect(t *testing.T) {
	t.Parallel()

	// width 200 over a 100-unit viewBox: root scale 2. A 6-unit stroke is
	// 12 device units plain, 6 with non-scaling-stroke.
	const shape = `<line x1="10" y1="30" x2="90" y2="30" stroke="#000000" stroke-width="6" %s/>`

	render := func(t *testing.T, extra, style string) int {
		t.Helper()

		body := `<svg width="200" height="120" viewBox="0 0 100 60">` +
			svgGeomLineExtra(shape, extra, style) + `</svg>`

		raster, _ := svgGeomRasterize(t, body)

		return svgGeomBlackRunHeight(raster, 0.5)
	}

	plain := render(t, "", "")
	scaled := render(t, `vector-effect="non-scaling-stroke"`, "")
	cssScaled := render(t, `vector-effect="none"`, "vector-effect:non-scaling-stroke")
	bogusKeeps := render(t, `vector-effect="non-scaling-stroke"`, "vector-effect:bogus")

	t.Logf("stroke heights plain=%d scaled=%d css=%d bogus=%d", plain, scaled, cssScaled, bogusKeeps)

	if plain == 0 || scaled == 0 {
		t.Fatalf("stroke heights plain=%d scaled=%d, want both painted", plain, scaled)
	}

	if float64(scaled) > float64(plain)*0.75 {
		t.Errorf("non-scaling-stroke height %d, want well under plain %d", scaled, plain)
	}

	if float64(cssScaled) > float64(plain)*0.75 {
		t.Errorf("css vector-effect height %d, want well under plain %d", cssScaled, plain)
	}

	if bogusKeeps != scaled {
		t.Errorf("bogus css height %d, want attr value kept at %d", bogusKeeps, scaled)
	}
}

// TestPrintSVGGeometryStylesheetOverridesAttrs proves stylesheet-rule
// declarations (stored on ResolvedStyle by the cascade handlers) beat the
// presentation attributes, one property at a time against an attribute-only
// control with the same shape.
func TestPrintSVGGeometryStylesheetOverridesAttrs(t *testing.T) {
	t.Parallel()

	t.Run("cx", func(t *testing.T) {
		t.Parallel()

		const shape = `<circle id="s" cx="20" cy="30" r="12" fill="#ff0000"/>`

		control, _ := svgGeomRasterize(t, svgGeomSVG(shape))
		styled, _ := svgGeomRasterizeRules(t, "circle{cx:72}", svgGeomSVG(shape))

		checkGeomPoint(t, "cx control attr", control, 0.20, 0.5, svgGeomIsRed, true)
		checkGeomPoint(t, "cx control css", control, 0.72, 0.5, svgGeomIsRed, false)
		checkGeomPoint(t, "cx sheet attr gone", styled, 0.20, 0.5, svgGeomIsRed, false)
		checkGeomPoint(t, "cx sheet css", styled, 0.72, 0.5, svgGeomIsRed, true)
	})

	t.Run("r", func(t *testing.T) {
		t.Parallel()

		const shape = `<circle id="s" cx="50" cy="30" r="6" fill="#ff0000"/>`

		control, _ := svgGeomRasterize(t, svgGeomSVG(shape))
		styled, _ := svgGeomRasterizeRules(t, "circle{r:18}", svgGeomSVG(shape))

		checkGeomPoint(t, "r control center", control, 0.50, 0.5, svgGeomIsRed, true)
		checkGeomPoint(t, "r control rim", control, 0.63, 0.5, svgGeomIsRed, false)
		checkGeomPoint(t, "r sheet center", styled, 0.50, 0.5, svgGeomIsRed, true)
		checkGeomPoint(t, "r sheet rim", styled, 0.63, 0.5, svgGeomIsRed, true)
	})

	t.Run("d", func(t *testing.T) {
		t.Parallel()

		const shape = `<path id="s" d="M10 10 h4 v4 h-4 Z" fill="#ff0000"/>`

		control, _ := svgGeomRasterize(t, svgGeomSVG(shape))
		styled, _ := svgGeomRasterizeRules(t, "path{d:path('M60 10 H90 V50 H60 Z')}", svgGeomSVG(shape))

		checkGeomPoint(t, "d control small", control, 0.12, 0.20, svgGeomIsRed, true)
		checkGeomPoint(t, "d control far", control, 0.75, 0.5, svgGeomIsRed, false)
		checkGeomPoint(t, "d sheet far", styled, 0.75, 0.5, svgGeomIsRed, true)
		checkGeomPoint(t, "d sheet small gone", styled, 0.12, 0.20, svgGeomIsRed, false)
	})

	svgGeomCheckStylesheetTail(t)
}

// svgGeomCheckStylesheetTail pins marker-start, path-length and
// vector-effect stylesheet overrides.
func svgGeomCheckStylesheetTail(t *testing.T) {
	t.Helper()

	t.Run("marker-start", func(t *testing.T) {
		t.Parallel()

		const shape = `<path id="s" d="M8 30 L92 30" fill="none" stroke="#000000" stroke-width="2" marker-start="url(#dot` +
			`b)"/>`

		control, _ := svgGeomRasterize(t, svgGeomSVG(svgGeomMarkerDefs+shape))
		styled, _ := svgGeomRasterizeRules(t, "path{marker-start:url(#dotr)}", svgGeomSVG(svgGeomMarkerDefs+shape))

		checkGeomPoint(t, "marker-start control blue", control, 0.08, 0.5, svgGeomIsBlue, true)
		checkGeomPoint(t, "marker-start control not red", control, 0.08, 0.5, svgGeomIsRed, false)
		checkGeomPoint(t, "marker-start sheet red", styled, 0.08, 0.5, svgGeomIsRed, true)
		checkGeomPoint(t, "marker-start sheet not blue", styled, 0.08, 0.5, svgGeomIsBlue, false)
	})

	t.Run("path-length", func(t *testing.T) {
		t.Parallel()

		const shape = `<path id="s" d="M10 30 H90" fill="none" stroke="#000000" stroke-width="6" stroke-dasharray="20 20"` +
			` pathLength="160"/>`

		control, _ := svgGeomRasterize(t, svgGeomSVG(shape))
		styled, _ := svgGeomRasterizeRules(t, "path{path-length:80}", svgGeomSVG(shape))

		checkGeomPoint(t, "path-length control x35 halved", control, 0.35, 0.5, svgGeomIsBlack, true)
		checkGeomPoint(t, "path-length control x25 gap", control, 0.25, 0.5, svgGeomIsBlack, false)
		checkGeomPoint(t, "path-length sheet x35 gap", styled, 0.35, 0.5, svgGeomIsBlack, false)
		checkGeomPoint(t, "path-length sheet x25 on", styled, 0.25, 0.5, svgGeomIsBlack, true)
	})

	t.Run("vector-effect", func(t *testing.T) {
		t.Parallel()

		const shape = `<line id="s" x1="10" y1="30" x2="90" y2="30" stroke="#000000" stroke-width="6" vector-effect="none"/>`

		const body = `<svg width="200" height="120" viewBox="0 0 100 60">` + shape + `</svg>`

		control, _ := svgGeomRasterize(t, body)
		styled, _ := svgGeomRasterizeRules(t, "line{vector-effect:non-scaling-stroke}", body)

		plain := svgGeomBlackRunHeight(control, 0.5)
		scaled := svgGeomBlackRunHeight(styled, 0.5)

		t.Logf("stylesheet vector-effect heights plain=%d scaled=%d", plain, scaled)

		if plain == 0 || scaled == 0 {
			t.Fatalf("heights plain=%d scaled=%d, want both painted", plain, scaled)
		}

		if float64(scaled) > float64(plain)*0.75 {
			t.Errorf("stylesheet non-scaling-stroke height %d, want well under attr plain %d", scaled, plain)
		}
	})
}
