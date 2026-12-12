package convert

import (
	"bytes"
	gdbimage "image"
	"image/png"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/svg"
)

// Phase 101.2.4 (stroke-break), 101.3.4 (fill-break), and 101.4.2
// (clip-path url(#id)) PDF and raster proof.
//
// clip-path: an inline SVG rect naming a same-document <clipPath> must
// paint only inside the clip circle (center (60,38) painted, corner
// (18,13) bare in a 240x76 viewBox). Cases run through the layout
// serializer, so they also prove the inline style bake. Raster cases
// call svg.Rasterize directly for the standalone path and pin the
// upstream clip-rule behavior.
//
// Breaks: a shape is one fragment, so every fill-break / stroke-break
// mode places the gradient on the shape box itself and must paint
// byte-identical to the control (pinned-time PDF digest). The
// multi-fragment text placement stays open: this engine has no SVG
// text outline path, so <text> runs produce no fragment geometry.

func bcDrawn(t *testing.T, data []byte, fracX, fracY float64) bool {
	t.Helper()

	_, mask := svgPaintPixel(t, data, fracX, fracY)

	return mask > 128
}

func bcClipBody(rectExtra string) string {
	return `<svg width="240" height="76" viewBox="0 0 240 76">` +
		`<defs><clipPath id="cp"><circle cx="60" cy="38" r="26"/></clipPath></defs>` +
		`<rect x="15" y="10" width="95" height="56" fill="#7aa5e8" ` + rectExtra + `/></svg>`
}

// bcClipProbes are (center painted, corner painted) expectations in
// viewBox fractions: center (60,38), corner (18,13).
func bcClipProbes() [2][2]float64 {
	return [2][2]float64{{60.0 / 240, 38.0 / 76}, {18.0 / 240, 13.0 / 76}}
}

func bcAssertClip(t *testing.T, name string, data []byte, corner bool) {
	t.Helper()

	const center = true

	if got := bcDrawn(t, data, bcClipProbes()[0][0], bcClipProbes()[0][1]); got != center {
		t.Errorf("%s: center (60,38) drawn=%v, want %v", name, got, center)
	}

	if got := bcDrawn(t, data, bcClipProbes()[1][0], bcClipProbes()[1][1]); got != corner {
		t.Errorf("%s: corner (18,13) drawn=%v, want %v", name, got, corner)
	}
}

func TestPrintSVGClipPathURLReference(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "", bcClipBody(""))
	bcAssertClip(t, "control", control, true)

	styleClip := printSVGStrokeCase(t, "", bcClipBody(`style="clip-path:url(#cp)"`))
	bcAssertClip(t, "style clip-path url(#cp)", styleClip, false)
	svgStrokeDiffer(t, "style clip vs control", control, styleClip)

	attrClip := printSVGStrokeCase(t, "", bcClipBody(`clip-path="url(#cp)"`))
	bcAssertClip(t, "attribute clip-path", attrClip, false)

	// Missing id: the resolver finds no clipPath and upstream keeps the
	// authored tag, so the raster stays the control raster.
	missing := printSVGStrokeCase(t, "", bcClipBody(`style="clip-path:url(#missing)"`))
	bcAssertClip(t, "missing id", missing, true)
	svgStrokeSame(t, "missing id keeps control raster", control, missing)

	// Defaults and malformed values: none and bogus alone never clip,
	// and a malformed repeat keeps the earlier valid declaration (the
	// serializer bakes the last valid inline value).
	for name, extra := range map[string]string{
		"none alone":            `style="clip-path:none"`,
		"malformed alone":       `style="clip-path:bogus"`,
		"empty id alone":        `style="clip-path:url(#)"`,
		"malformed after valid": `style="clip-path:url(#cp);clip-path:bogus"`,
		"valid after malformed": `style="clip-path:bogus;clip-path:url(#cp)"`,
	} {
		got := printSVGStrokeCase(t, "", bcClipBody(extra))

		if name == "malformed after valid" || name == "valid after malformed" {
			bcAssertClip(t, name, got, false)
		} else {
			bcAssertClip(t, name, got, true)
		}
	}
}

func TestPrintSVGClipPathTransformAndUnits(t *testing.T) {
	t.Parallel()

	// A transform on the <clipPath> element shifts the clip circle from
	// center (60,38) to (160,38) in a 240x76 viewBox.
	transformBody := `<svg width="240" height="76" viewBox="0 0 240 76">` +
		`<defs><clipPath id="cp" transform="translate(100 0)"><circle cx="60" cy="38" r="26"/></clipPath></defs>` +
		`<rect x="15" y="10" width="190" height="56" fill="#7aa5e8" style="clip-path:url(#cp)"/></svg>`

	shifted := printSVGStrokeCase(t, "", transformBody)

	if bcDrawn(t, shifted, 60.0/240, 38.0/76) {
		t.Error("transformed clip: original center (60,38) must be bare")
	}

	if !bcDrawn(t, shifted, 160.0/240, 38.0/76) {
		t.Error("transformed clip: shifted center (160,38) must be painted")
	}

	if bcDrawn(t, shifted, 18.0/240, 13.0/76) {
		t.Error("transformed clip: corner (18,13) must be bare")
	}

	// clipPathUnits objectBoundingBox: circle (0.5,0.5,r=0.25) over a
	// rect at (20,10) sized 80x40 becomes the ellipse centered (60,30)
	// with radii (20,10) in a 120x60 viewBox.
	obbBody := `<svg width="120" height="60" viewBox="0 0 120 60">` +
		`<defs><clipPath id="cp" clipPathUnits="objectBoundingBox"><circle cx="0.5" cy="0.5" r="0.25"/></clipPath></defs>` +
		`<rect x="20" y="10" width="80" height="40" fill="#7aa5e8" style="clip-path:url(#cp)"/></svg>`

	obb := printSVGStrokeCase(t, "", obbBody)

	probes := []struct {
		name string
		x, y float64
		want bool
	}{
		{"ellipse center (60,30)", 60, 30, true},
		{"inside x radius (75,30)", 75, 30, true},
		{"past x radius (85,30)", 85, 30, false},
		{"past y radius (60,44)", 60, 44, false},
		{"rect corner (22,12)", 22, 12, false},
	}

	// (75,30) is dx=15 < rx=20 painted; (85,30) is dx=25 > rx bare.
	for _, probe := range probes {
		if got := bcDrawn(t, obb, probe.x/120, probe.y/60); got != probe.want {
			t.Errorf("objectBoundingBox %s: drawn=%v, want %v", probe.name, got, probe.want)
		}
	}

	obbControl := printSVGStrokeCase(t, "",
		`<svg width="120" height="60" viewBox="0 0 120 60"><rect x="20" y="10" width="80" height="40" fill="#7aa5e8"/></svg>`)
	svgStrokeDiffer(t, "objectBoundingBox clip vs control", obbControl, obb)
}

func bcRasterImage(t *testing.T, src string) gdbimage.Image {
	t.Helper()

	pngBytes, _, _, err := svg.Rasterize([]byte(src), 480)
	if err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatal(err)
	}

	return img
}

func bcRasterDrawn(img gdbimage.Image, x, y, w, h float64) bool {
	b := img.Bounds()
	px := b.Min.X + int(x*float64(b.Dx())/w)
	py := b.Min.Y + int(y*float64(b.Dy())/h)
	rCh, gCh, bCh, aCh := img.At(px, py).RGBA()

	_ = [3]uint32{rCh, gCh, bCh}

	return aCh>>8 > 128
}

func bcRasterBytes(t *testing.T, src string) []byte {
	t.Helper()

	pngBytes, _, _, err := svg.Rasterize([]byte(src), 480)
	if err != nil {
		t.Fatal(err)
	}

	return pngBytes
}

// TestSVGClipPathRasterRules pins the upstream clip_emulate behavior on
// the standalone raster path: clip-rule evenodd on the clip child cuts
// the star center, nonzero keeps it, and a missing or malformed
// reference leaves the bytes untouched.
func TestSVGClipPathRasterRules(t *testing.T) {
	t.Parallel()

	star := `M60 5 L95 75 L10 30 L110 30 L25 75 Z`
	mk := func(rule, extra string) string {
		return `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80" viewBox="0 0 120 80">` +
			`<defs><clipPath id="s"><path d="` + star + `" clip-rule="` + rule + `"/></clipPath></defs>` +
			`<rect x="0" y="0" width="120" height="80" fill="#c0392b" clip-path="url(#s)" ` + extra + `/></svg>`
	}

	nz := bcRasterImage(t, mk("nonzero", ""))
	eo := bcRasterImage(t, mk("evenodd", ""))

	if !bcRasterDrawn(nz, 60, 45, 120, 80) {
		t.Error("nonzero clip: star center (60,45) must be painted")
	}

	if bcRasterDrawn(eo, 60, 45, 120, 80) {
		t.Error("evenodd clip: star center (60,45) must be hollow")
	}

	if !bcRasterDrawn(eo, 60, 18, 120, 80) {
		t.Error("evenodd clip: star arm (60,18) must stay painted")
	}

	if bcRasterDrawn(eo, 5, 5, 120, 80) {
		t.Error("clip: corner (5,5) outside the star must be bare")
	}

	plainBytes := bcRasterBytes(t, `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80" viewBox="0 0 120 80">`+
		`<rect x="0" y="0" width="120" height="80" fill="#c0392b"/></svg>`)

	for name, extra := range map[string]string{
		"missing id":   `clip-path="url(#nope)"`,
		"malformed":    `clip-path="bogus"`,
		"empty id":     `clip-path="url(#)"`,
		"basic shape":  `clip-path="circle(30% at 50% 50%)"`,
		"none":         `clip-path="none"`,
		"no clip-path": ``,
	} {
		src := `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80" viewBox="0 0 120 80">` +
			`<rect x="0" y="0" width="120" height="80" fill="#c0392b" ` + extra + `/></svg>`

		if got := bcRasterBytes(t, src); !bytes.Equal(got, plainBytes) {
			t.Errorf("%s: raster differs from the unclipped control", name)
		}
	}

	// A transform on a clip child shifts that child's geometry.
	childBody := `<svg xmlns="http://www.w3.org/2000/svg" width="240" height="76" viewBox="0 0 240 76">` +
		`<defs><clipPath id="cp"><circle cx="60" cy="38" r="26" transform="translate(100 0)"/></clipPath></defs>` +
		`<rect x="15" y="10" width="190" height="56" fill="#7aa5e8" clip-path="url(#cp)"/></svg>`

	child := bcRasterImage(t, childBody)

	if bcRasterDrawn(child, 60, 38, 240, 76) {
		t.Error("child transform clip: (60,38) must be bare")
	}

	if !bcRasterDrawn(child, 160, 38, 240, 76) {
		t.Error("child transform clip: (160,38) must be painted")
	}
}

const bcGradDefs = `<defs>` +
	`<linearGradient id="g" x1="0" y1="0" x2="1" y2="0">` +
	`<stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/>` +
	`</linearGradient></defs>`

// TestPrintSVGBreakNoopOnShapes covers 101.3.4 (fill-break) and
// 101.2.4 (stroke-break) on gradient-painted shapes: one shape is one
// fragment, so bounding-box, slice, clone, and malformed repeats all
// paint the control raster. The text placement is open (no SVG text
// outline path in this engine); see the file header.
func TestPrintSVGBreakNoopOnShapes(t *testing.T) {
	t.Parallel()

	fillBody := func(extra string) string {
		return `<svg width="120" height="60" viewBox="0 0 120 60">` + bcGradDefs +
			`<rect id="p" x="10" y="10" width="100" height="40" fill="url(#g)" ` + extra + `/></svg>`
	}

	fillControl := printSVGStrokeCase(t, "", fillBody(""))
	svgStrokeSame(t, "fill-break control sanity", fillControl, printSVGStrokeCase(t, "", fillBody(`fill-break="boundin`+
		`g-box"`)))

	for _, tc := range []struct {
		name  string
		rules string
		body  string
	}{
		{"fill-break slice attribute", "", fillBody(`fill-break="slice"`)},
		{"fill-break clone attribute", "", fillBody(`fill-break="clone"`)},
		{"fill-break bogus attribute", "", fillBody(`fill-break="bogus"`)},
		{"fill-break slice style", "", fillBody(`style="fill-break:slice"`)},
		{"fill-break clone then bogus style", "", fillBody(`style="fill-break:clone;fill-break:bogus"`)},
		{"fill-break slice stylesheet", "#p{fill-break:slice}", fillBody("")},
		{"fill-break clone stylesheet", "#p{fill-break:clone}", fillBody("")},
	} {
		svgStrokeSame(t, tc.name, fillControl, printSVGStrokeCase(t, tc.rules, tc.body))
	}

	strokeBody := func(extra string) string {
		return `<svg width="120" height="60" viewBox="0 0 120 60">` + bcGradDefs +
			`<rect id="p" x="10" y="10" width="100" height="40" fill="none" stroke="url(#g)" stroke-width="3" ` + extra +
			`/></svg>`
	}

	strokeControl := printSVGStrokeCase(t, "", strokeBody(""))
	svgStrokeSame(t, "stroke-break control sanity", strokeControl, printSVGStrokeCase(t, "", strokeBody(`stroke-break=`+
		`"bounding-box"`)))

	// The gradient stroke must actually be present at the left edge
	// midpoint (10,30), so the digest equalities below are not vacuous.
	if !bcDrawn(t, strokeControl, 10.0/120, 30.0/60) {
		t.Fatal("stroke-break control: gradient stroke missing at (10,30), check the test geometry")
	}

	for _, tc := range []struct {
		name  string
		rules string
		body  string
	}{
		{"stroke-break slice attribute", "", strokeBody(`stroke-break="slice"`)},
		{"stroke-break clone attribute", "", strokeBody(`stroke-break="clone"`)},
		{"stroke-break bogus attribute", "", strokeBody(`stroke-break="bogus"`)},
		{"stroke-break slice style", "", strokeBody(`style="stroke-break:slice"`)},
		{"stroke-break clone then bogus style", "", strokeBody(`style="stroke-break:clone;stroke-break:bogus"`)},
		{"stroke-break slice stylesheet", "#p{stroke-break:slice}", strokeBody("")},
		{"stroke-break clone stylesheet", "#p{stroke-break:clone}", strokeBody("")},
	} {
		svgStrokeSame(t, tc.name, strokeControl, printSVGStrokeCase(t, tc.rules, tc.body))
	}
}
