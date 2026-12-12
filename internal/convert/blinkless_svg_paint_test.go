package convert

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Phase 101.3 SVG paint tests. Inline SVG rasterizes to one PNG image, so
// these sample the embedded image XObject pixels (and its SMask) instead of
// PageOps fills. Colors are exact at solid interior fractions; mask bytes
// carry a tolerance for the 0.5 alpha cases.

type svgPaintImage struct {
	width, height int
	gray          bool
	data          []byte
}

var (
	svgPaintWidthRe  = regexp.MustCompile(`/Width (\d+)`)
	svgPaintHeightRe = regexp.MustCompile(`/Height (\d+)`)
	svgPaintLengthRe = regexp.MustCompile(`/Length (\d+)`)
)

func svgPaintPDF(t *testing.T, rules, body string) []byte {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:200pt 200pt;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`
	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	return runPDF(t, req)
}

func svgPaintImages(t *testing.T, raw []byte) []svgPaintImage {
	t.Helper()

	var out []svgPaintImage

	for search := 0; ; {
		idx := bytes.Index(raw[search:], []byte("/Subtype /Image"))
		if idx < 0 {
			break
		}

		start := search + idx

		dictEnd := bytes.Index(raw[start:], []byte("stream\n"))
		if dictEnd < 0 {
			t.Fatal("image dict without stream")
		}

		dict := string(raw[start : start+dictEnd])
		dataStart := start + dictEnd + len("stream\n")

		atoi := func(re *regexp.Regexp) int {
			match := re.FindStringSubmatch(dict)
			if match == nil {
				t.Fatalf("image dict %q lacks a field", dict)
			}

			value, err := strconv.Atoi(match[1])
			if err != nil {
				t.Fatal(err)
			}

			return value
		}

		length := atoi(svgPaintLengthRe)
		if dataStart+length > len(raw) {
			t.Fatal("image stream runs past the PDF")
		}

		data := raw[dataStart : dataStart+length]
		if strings.Contains(dict, "/FlateDecode") {
			reader, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}

			data, err = io.ReadAll(reader)
			_ = reader.Close()

			if err != nil {
				t.Fatal(err)
			}
		}

		out = append(out, svgPaintImage{
			width:  atoi(svgPaintWidthRe),
			height: atoi(svgPaintHeightRe),
			gray:   strings.Contains(dict, "/DeviceGray"),
			data:   data,
		})
		search = dataStart + length
	}

	if len(out) == 0 {
		t.Fatal("no image XObject in PDF")
	}

	return out
}

// svgPaintPixel samples the first RGB image at a fraction of its size and
// returns the RGB bytes plus the SMask byte at the same spot (255 when the
// image carries no mask, which reads as opaque).
func svgPaintPixel(t *testing.T, raw []byte, fracX, fracY float64) ([3]byte, int) {
	t.Helper()

	images := svgPaintImages(t, raw)

	var rgb, gray *svgPaintImage

	for i := range images {
		img := &images[i]
		if img.gray {
			if gray == nil {
				gray = img
			}
		} else if rgb == nil {
			rgb = img
		}
	}

	if rgb == nil {
		t.Fatalf("no RGB image in %d images", len(images))
	}

	x := int(fracX * float64(rgb.width-1))
	y := int(fracY * float64(rgb.height-1))
	off := (y*rgb.width + x) * 3
	if off+3 > len(rgb.data) {
		t.Fatalf("pixel %d,%d outside %dx%d payload", x, y, rgb.width, rgb.height)
	}

	color := [3]byte{rgb.data[off], rgb.data[off+1], rgb.data[off+2]}
	mask := 255

	if gray != nil && gray.width == rgb.width && gray.height == rgb.height {
		if goff := y*gray.width + x; goff < len(gray.data) {
			mask = int(gray.data[goff])
		}
	}

	return color, mask
}

func svgPaintNear(got, want [3]byte, tol int) bool {
	for i := range got {
		diff := int(got[i]) - int(want[i])
		if diff < 0 {
			diff = -diff
		}

		if diff > tol {
			return false
		}
	}

	return true
}

const svgPaintRect = `<svg width="60" height="60" viewBox="0 0 60 60"><rect x="0" y="0" width="60" height="60" %s/></svg>`

func TestPrintSVGPaintFill(t *testing.T) {
	t.Parallel()

	red := [3]byte{255, 0, 0}
	blue := [3]byte{0, 0, 255}
	green := [3]byte{0, 255, 0}

	for _, testCase := range []struct {
		name  string
		rules string
		attrs string
		want  [3]byte
	}{
		{"stylesheet only", "rect{fill:red}", "", red},
		{"attribute only", "", `fill="blue"`, blue},
		{"inline style", "", `style="fill:#00ff00"`, green},
		{"stylesheet named hex", "rect{fill:#ff0000}", "", red},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			body := strings.Replace(svgPaintRect, "%s", testCase.attrs, 1)
			color, mask := svgPaintPixel(t, svgPaintPDF(t, testCase.rules, body), 0.5, 0.5)

			if !svgPaintNear(color, testCase.want, 4) || mask < 250 {
				t.Errorf("got %v mask %d, want %v opaque", color, mask, testCase.want)
			}
		})
	}

	t.Run("stylesheet none", func(t *testing.T) {
		t.Parallel()

		color, mask := svgPaintPixel(t, svgPaintPDF(t, "rect{fill:none}", strings.Replace(svgPaintRect, "%s", "", 1)), 0.5, 0.5)

		if mask > 10 {
			t.Errorf("fill:none gave color %v mask %d, want transparent", color, mask)
		}
	})
}

func TestPrintSVGPaintFillStylesheetOverridesAttribute(t *testing.T) {
	t.Parallel()

	t.Run("fill beats presentation attribute", func(t *testing.T) {
		t.Parallel()

		body := strings.Replace(svgPaintRect, "%s", `fill="blue"`, 1)
		color, _ := svgPaintPixel(t, svgPaintPDF(t, "rect{fill:red}", body), 0.5, 0.5)

		if !svgPaintNear(color, [3]byte{255, 0, 0}, 4) {
			t.Errorf("stylesheet fill lost to attribute: got %v, want red", color)
		}
	})

	t.Run("fill-opacity beats presentation attribute", func(t *testing.T) {
		t.Parallel()

		body := strings.Replace(svgPaintRect, "%s", `fill="red" fill-opacity="1"`, 1)
		_, mask := svgPaintPixel(t, svgPaintPDF(t, "rect{fill-opacity:0.25}", body), 0.5, 0.5)

		if mask < 50 || mask > 80 {
			t.Errorf("stylesheet fill-opacity lost to attribute: mask %d, want about 64", mask)
		}
	})

	t.Run("malformed fill keeps earlier winner", func(t *testing.T) {
		t.Parallel()

		body := strings.Replace(svgPaintRect, "%s", "", 1)
		color, _ := svgPaintPixel(t, svgPaintPDF(t, "rect{fill:red;fill:bogus}", body), 0.5, 0.5)

		if !svgPaintNear(color, [3]byte{255, 0, 0}, 4) {
			t.Errorf("malformed fill replaced the winner: got %v, want red", color)
		}
	})
}

func TestPrintSVGPaintFillOpacity(t *testing.T) {
	t.Parallel()

	body := strings.Replace(svgPaintRect, "%s", `fill="red"`, 1)

	half := svgPaintPDF(t, "rect{fill-opacity:0.5}", body)
	color, mask := svgPaintPixel(t, half, 0.5, 0.5)

	// The writer stores premultiplied RGB beside the mask, so half red reads
	// [127 0 0] at mask 127 rather than [255 0 0].
	if !svgPaintNear(color, [3]byte{127, 0, 0}, 4) || mask < 115 || mask > 140 {
		t.Errorf("fill-opacity:0.5 gave %v mask %d, want half red at about 128", color, mask)
	}

	full := svgPaintPDF(t, "rect{fill-opacity:1}", body)
	if _, fullMask := svgPaintPixel(t, full, 0.5, 0.5); fullMask < 250 {
		t.Errorf("fill-opacity:1 mask %d, want opaque", fullMask)
	}

	malformed := svgPaintPDF(t, "rect{fill-opacity:0.5;fill-opacity:bogus}", body)
	if _, badMask := svgPaintPixel(t, malformed, 0.5, 0.5); badMask < 115 || badMask > 140 {
		t.Errorf("malformed fill-opacity replaced the winner: mask %d, want about 128", badMask)
	}
}

func TestPrintSVGPaintFillColor(t *testing.T) {
	t.Parallel()

	body := strings.Replace(svgPaintRect, "%s", "", 1)

	color, _ := svgPaintPixel(t, svgPaintPDF(t, "rect{fill-color:#00ff00}", body), 0.5, 0.5)
	if !svgPaintNear(color, [3]byte{0, 255, 0}, 4) {
		t.Errorf("fill-color alone: got %v, want green", color)
	}

	// fill-color is an alias onto the same Fill field as fill, and cascade
	// application reaches it after fill, so it wins in both source orders.
	// (Upstream's paint-ext bake gives ordinary fill precedence instead; that
	// precedence is not adopted here.)
	for _, rules := range []string{
		"rect{fill:red;fill-color:#00ff00}",
		"rect{fill-color:#00ff00;fill:red}",
	} {
		got, _ := svgPaintPixel(t, svgPaintPDF(t, rules, body), 0.5, 0.5)
		if !svgPaintNear(got, [3]byte{0, 255, 0}, 4) {
			t.Errorf("%s: fill-color alias should win, got %v, want green", rules, got)
		}
	}

	malformed := svgPaintPDF(t, "rect{fill-color:#00ff00;fill-color:bogus}", body)
	if got, _ := svgPaintPixel(t, malformed, 0.5, 0.5); !svgPaintNear(got, [3]byte{0, 255, 0}, 4) {
		t.Errorf("malformed fill-color replaced the winner: got %v, want green", got)
	}
}

func TestPrintSVGPaintFillImage(t *testing.T) {
	t.Parallel()

	body := strings.Replace(svgPaintRect, "%s", "", 1)

	color, _ := svgPaintPixel(t, svgPaintPDF(t, "rect{fill-image:#ff00ff}", body), 0.5, 0.5)
	if !svgPaintNear(color, [3]byte{255, 0, 255}, 4) {
		t.Errorf("fill-image color layer: got %v, want magenta", color)
	}

	const gradientBody = `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<linearGradient id="g" x1="0%" y1="0%" x2="100%" y2="100%">` +
		`<stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/>` +
		`</linearGradient><rect width="60" height="60" fill="url(#g)"/></svg>`

	control, _ := svgPaintPixel(t, svgPaintPDF(t, "", gradientBody), 0.9, 0.9)
	tiled, _ := svgPaintPixel(t, svgPaintPDF(t,
		"rect{fill-image:url(#g);fill-size:12px 12px;fill-repeat:repeat;fill-position:0 0;fill-origin:fill-box;fill-break:bounding-box}",
		gradientBody), 0.9, 0.9)

	if control == tiled {
		t.Errorf("fill-image tiling painters did not move the corner pixel: both %v", control)
	}
}

func TestPrintSVGPaintGradientStops(t *testing.T) {
	t.Parallel()

	const body = `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<linearGradient id="g" x1="0%" y1="0%" x2="100%" y2="0%">` +
		`<stop class="a" offset="0" stop-color="#0000ff" stop-opacity="1"/>` +
		`<stop offset="1" stop-color="#ffffff" stop-opacity="1"/></linearGradient>` +
		`<rect width="60" height="60" fill="url(#g)"/></svg>`

	control, _ := svgPaintPixel(t, svgPaintPDF(t, "", body), 0.03, 0.5)
	if !svgPaintNear(control, [3]byte{0, 0, 255}, 30) {
		t.Fatalf("control left edge %v, want blue-ish", control)
	}

	recolored, _ := svgPaintPixel(t, svgPaintPDF(t, ".a{stop-color:red}", body), 0.03, 0.5)
	if !svgPaintNear(recolored, [3]byte{255, 0, 0}, 30) {
		t.Errorf("stop-color override: got %v, want red-ish", recolored)
	}

	_, fadedMask := svgPaintPixel(t, svgPaintPDF(t, ".a{stop-opacity:0}", body), 0.03, 0.5)
	if fadedMask > 40 {
		t.Errorf("stop-opacity:0 left edge mask %d, want near transparent", fadedMask)
	}
}

func TestPrintSVGPaintFillRule(t *testing.T) {
	t.Parallel()

	const body = `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<path d="M0 0H60V60H0Z M20 20H40V40H20Z" fill="red"/></svg>`

	_, holeMask := svgPaintPixel(t, svgPaintPDF(t, "path{fill-rule:evenodd}", body), 0.5, 0.5)
	if holeMask > 10 {
		t.Errorf("fill-rule:evenodd center mask %d, want a hole", holeMask)
	}

	_, filledMask := svgPaintPixel(t, svgPaintPDF(t, "path{fill-rule:nonzero}", body), 0.5, 0.5)
	if filledMask < 250 {
		t.Errorf("fill-rule:nonzero center mask %d, want filled", filledMask)
	}

	// A self-crossing star is one subpath whose center winds twice, so
	// evenodd leaves the center empty where nonzero fills it. This path
	// exercises the settle fallback, not the nested-subpath reversal.
	const starBody = `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<path d="M30 3L45.9 51.8L4.3 21.6L55.7 21.6L14.1 51.8Z" fill="red"/></svg>`

	_, starHole := svgPaintPixel(t, svgPaintPDF(t, "path{fill-rule:evenodd}", starBody), 0.5, 0.5)
	if starHole > 10 {
		t.Errorf("fill-rule:evenodd star center mask %d, want a hole", starHole)
	}

	_, starFilled := svgPaintPixel(t, svgPaintPDF(t, "path{fill-rule:nonzero}", starBody), 0.5, 0.5)
	if starFilled < 250 {
		t.Errorf("fill-rule:nonzero star center mask %d, want filled", starFilled)
	}
}

func TestPrintSVGPaintOrder(t *testing.T) {
	t.Parallel()

	body := strings.Replace(svgPaintRect, "%s", `fill="red" stroke="blue" stroke-width="6"`, 1)

	normal, _ := svgPaintPixel(t, svgPaintPDF(t, "", body), 0.04, 0.5)
	if !svgPaintNear(normal, [3]byte{0, 0, 255}, 30) {
		t.Fatalf("control stroke band %v, want blue-ish", normal)
	}

	reordered, _ := svgPaintPixel(t, svgPaintPDF(t, "rect{paint-order:stroke fill}", body), 0.04, 0.5)
	if !svgPaintNear(reordered, [3]byte{255, 0, 0}, 30) {
		t.Errorf("paint-order stroke-first band %v, want the fill painted over it (red-ish)", reordered)
	}
}

func TestPrintSVGPaintTextAnchor(t *testing.T) {
	t.Parallel()

	const body = `<svg width="120" height="60" viewBox="0 0 120 60">` +
		`<text x="60" y="40" font-size="20">ABC</text></svg>`

	// "ABC" at font-size 20 spans roughly x=60..96 from the start anchor
	// (fractions 0.50-0.80) and x=42..78 when centered (0.35-0.65). Ink means
	// an opaque pixel in the text band; the default text fill is black, so
	// the mask alone decides. Batch 7 outlines SVG text to glyph paths
	// (internal/svg/text_outline_local.go), so a single probe pixel can
	// land on a glyph edge (alpha 90 measured on the A diagonal);
	// sample a small neighborhood and take the strongest pixel instead.
	inkAt := func(rules string, fracX float64) bool {
		data := svgPaintPDF(t, rules, body)
		best := 0

		for _, dx := range []float64{-0.008, 0, 0.008} {
			for _, dy := range []float64{-0.017, 0, 0.017} {
				_, mask := svgPaintPixel(t, data, fracX+dx, 0.55+dy)
				if mask > best {
					best = mask
				}
			}
		}

		return best > 200
	}

	// Positive control: some opaque pixel exists in the text band at all.
	// Scanning the mask payload avoids depending on one glyph pixel.
	controlImages := svgPaintImages(t, svgPaintPDF(t, "", body))

	var controlGray *svgPaintImage

	for i := range controlImages {
		if controlImages[i].gray {
			controlGray = &controlImages[i]

			break
		}
	}

	inked := false

	if controlGray != nil {
		for y := controlGray.height / 4; y < controlGray.height*4/5 && !inked; y++ {
			for x := range controlGray.width {
				if int(controlGray.data[y*controlGray.width+x]) > 200 {
					inked = true

					break
				}
			}
		}
	}

	if !inked {
		t.Fatal("control (start anchor) paints no ink in the text band; text is not rendering")
	}

	if inkAt("", 0.40) {
		t.Error("control (start anchor) unexpectedly paints left of the anchor")
	}

	if !inkAt("text{text-anchor:middle}", 0.40) {
		t.Error("text-anchor:middle did not paint left of the anchor point")
	}
}

func TestPrintSVGPaintShapeRendering(t *testing.T) {
	t.Parallel()

	body := strings.Replace(svgPaintRect, "%s", `fill="red"`, 1)

	auto, _ := svgPaintPixel(t, svgPaintPDF(t, "rect{shape-rendering:auto}", body), 0.5, 0.5)
	crisp, _ := svgPaintPixel(t, svgPaintPDF(t, "rect{shape-rendering:crispEdges}", body), 0.5, 0.5)

	if !svgPaintNear(auto, [3]byte{255, 0, 0}, 4) || !svgPaintNear(crisp, [3]byte{255, 0, 0}, 4) {
		t.Errorf("full-cover rect should stay red in both: auto %v crisp %v", auto, crisp)
	}

	// The discriminating case is a half-pixel edge: crispEdges snaps it, auto
	// antialiases. Compare the whole raster payloads of the two renders; any
	// snapped edge changes bytes somewhere along the left edge.
	const edgeBody = `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<rect x="10.5" y="0" width="40" height="60" fill="red"/></svg>`

	autoImages := svgPaintImages(t, svgPaintPDF(t, "rect{shape-rendering:auto}", edgeBody))
	crispImages := svgPaintImages(t, svgPaintPDF(t, "rect{shape-rendering:crispEdges}", edgeBody))

	same := len(autoImages) == len(crispImages)

	for i := range autoImages {
		if same && !bytes.Equal(autoImages[i].data, crispImages[i].data) {
			same = false
		}
	}

	if same {
		t.Error("shape-rendering did not change the half-pixel edge raster")
	}
}

func TestPrintSVGPaintFloodAndLighting(t *testing.T) {
	t.Parallel()

	const floodBody = `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<filter id="f"><feFlood flood-color="#0000ff" flood-opacity="1"/>` +
		`<feComposite operator="in" in2="SourceGraphic"/></filter>` +
		`<rect width="60" height="60" fill="#00ff00" filter="url(#f)"/></svg>`

	control, _ := svgPaintPixel(t, svgPaintPDF(t, "", floodBody), 0.5, 0.5)
	flooded, _ := svgPaintPixel(t, svgPaintPDF(t, "feFlood{flood-color:#ff0000}", floodBody), 0.5, 0.5)

	if !svgPaintNear(flooded, [3]byte{255, 0, 0}, 30) {
		t.Errorf("flood-color override: got %v (control %v), want red-ish", flooded, control)
	}

	_, fadedMask := svgPaintPixel(t, svgPaintPDF(t, "feFlood{flood-opacity:0}", floodBody), 0.5, 0.5)
	if fadedMask > 40 {
		t.Errorf("flood-opacity:0 mask %d, want near transparent", fadedMask)
	}

	const lightBody = `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<filter id="f"><feDiffuseLighting lighting-color="#0000ff" diffuseConstant="2">` +
		`<feDistantLight azimuth="45" elevation="60"/></feDiffuseLighting>` +
		`<feComposite operator="in" in2="SourceGraphic"/></filter>` +
		`<rect width="60" height="60" fill="#ffffff" filter="url(#f)"/></svg>`

	blueLight, _ := svgPaintPixel(t, svgPaintPDF(t, "", lightBody), 0.5, 0.5)
	redLight, _ := svgPaintPixel(t, svgPaintPDF(t, "feDiffuseLighting{lighting-color:#ff0000}", lightBody), 0.5, 0.5)

	if blueLight == redLight {
		t.Errorf("lighting-color override did not change the lit pixel: both %v", blueLight)
	}
}

func TestPrintSVGPaintColorInterpolation(t *testing.T) {
	t.Parallel()

	const body = `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<linearGradient id="g" x1="0%" y1="0%" x2="100%" y2="0%">` +
		`<stop offset="0" stop-color="#000000"/><stop offset="1" stop-color="#ffffff"/>` +
		`</linearGradient><rect width="60" height="60" fill="url(#g)"/></svg>`

	srgb, _ := svgPaintPixel(t, svgPaintPDF(t, "rect{color-interpolation:srgb}", body), 0.5, 0.5)
	linear, _ := svgPaintPixel(t, svgPaintPDF(t, "rect{color-interpolation:linearRGB}", body), 0.5, 0.5)

	if int(linear[0]) < int(srgb[0])+20 {
		t.Errorf("linearRGB midpoint %v should sit well above the sRGB midpoint %v", linear, srgb)
	}

	filterLinear, _ := svgPaintPixel(t, svgPaintPDF(t, "rect{color-interpolation-filters:linearRGB}", body), 0.5, 0.5)
	if filterLinear == srgb {
		t.Errorf("color-interpolation-filters did not change the midpoint: both %v", filterLinear)
	}
}
