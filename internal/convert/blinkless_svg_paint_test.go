package convert

import (
	"bytes"
	"strings"
	"testing"
)

// Phase 101.3 SVG paint tests. Inline SVG rasterizes to one PNG image, so
// these sample the embedded image XObject pixels (and its SMask) instead of
// PageOps fills. Colors are exact at solid interior fractions; mask bytes
// carry a tolerance for the 0.5 alpha cases.

// svgPaintImage aliases ftImage so the paint probes share the
// filters image decoder.
type svgPaintImage = ftImage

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

	return ftImages(t, raw)
}

// svgPaintPixel samples the first RGB image at a fraction of its size and
// returns the RGB bytes plus the SMask byte at the same spot (255 when the
// image carries no mask, which reads as opaque).
func svgPaintPixel(t *testing.T, raw []byte, fracX, fracY float64) ([3]byte, int) {
	t.Helper()

	return ftPixel(t, raw, fracX, fracY)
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

const svgPaintRect = `<svg width="60" height="60" viewBox="0 0 60 60"><rect x="0" y="0" width="60" height="60" %s/>` +
	`</svg>`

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

		color, mask := svgPaintPixel(t, svgPaintPDF(t, "rect{fill:none}", strings.Replace(svgPaintRect, "%s", "", 1)), 0.5,
			0.5)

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

	// An ordinary fill declaration wins over fill-color in both source orders.
	// Chrome 143 does not implement fill-color (CSS Fill and Stroke 3), so
	// fill:red is all it paints; fill-color only fills the gap when no
	// ordinary fill exists. The legacy engine let fill-color win both orders
	// (decision log: plans/0.2.7/99-svg-test-decisions.md).
	for _, rules := range []string{
		"rect{fill:red;fill-color:#00ff00}",
		"rect{fill-color:#00ff00;fill:red}",
	} {
		got, _ := svgPaintPixel(t, svgPaintPDF(t, rules, body), 0.5, 0.5)
		if !svgPaintNear(got, [3]byte{255, 0, 0}, 4) {
			t.Errorf("%s: ordinary fill should win, got %v, want red", rules, got)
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
		"rect{fill-image:url(#g);fill-size:12px 12px;fill-repeat:repeat;fill-position:0 0;fill-origin:fill-box;fill-break"+
			":bounding-box}",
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

// svgPaintTextAnchorInkAt reports whether any pixel in a small
// neighborhood of (fracX, 0.55) is opaque ink under rules.
func svgPaintTextAnchorInkAt(t *testing.T, body, rules string, fracX float64) bool {
	t.Helper()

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

// svgPaintCheckTextInk reports whether the control render carries
// any opaque pixel in the text band mask payload.
func svgPaintCheckTextInk(t *testing.T, body string) bool {
	t.Helper()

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

	return inked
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
	inked := svgPaintCheckTextInk(t, body)

	if !inked {
		t.Fatal("control (start anchor) paints no ink in the text band; text is not rendering")
	}

	if svgPaintTextAnchorInkAt(t, body, "", 0.40) {
		t.Error("control (start anchor) unexpectedly paints left of the anchor")
	}

	if !svgPaintTextAnchorInkAt(t, body, "text{text-anchor:middle}", 0.40) {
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

	// color-interpolation belongs to the gradient element, not to the shape
	// that references it, so the rule targets linearGradient. The old rule on
	// rect only worked in the legacy engine (decision log: 99-svg-test-decisions.md).
	srgb, _ := svgPaintPixel(t, svgPaintPDF(t, "linearGradient{color-interpolation:srgb}", body), 0.5, 0.5)
	linear, _ := svgPaintPixel(t, svgPaintPDF(t, "linearGradient{color-interpolation:linearRGB}", body), 0.5, 0.5)

	if int(linear[0]) < int(srgb[0])+20 {
		t.Errorf("linearRGB midpoint %v should sit well above the sRGB midpoint %v", linear, srgb)
	}

	// color-interpolation-filters applies to filter primitives only, so it
	// must not move a gradient midpoint.
	filterLinear, _ := svgPaintPixel(t, svgPaintPDF(t, "rect{color-interpolation-filters:linearRGB}", body), 0.5, 0.5)
	if filterLinear != srgb {
		t.Errorf("color-interpolation-filters moved a gradient midpoint: %v, want unchanged %v", filterLinear, srgb)
	}
}
