package convert

import "testing"

// Phase 101.2.12 (stroke-image) PDF proof. Upstream grammar is the
// shared svgPaintLayer list (declared_svgpaint.go): none,
// context-fill, context-stroke, a CSS gradient, a color, or url(...)
// with an optional none or color fallback. Only a same-document
// url(#id), none or a color maps onto the stroke attribute
// (svgPaintAttrAlpha), and an image paint wins over stroke-color
// while an ordinary stroke wins over both (svg_paint_ext.go).
// The raster consumer tiles a url(#id) gradient stroke with the
// stroke-origin, stroke-position, stroke-repeat and stroke-size
// longhands by cutting the stroke region per tile
// (internal/svg/paint_ext_tile.go, paint_ext_emit.go); the local
// consumer is EmulateSVGStrokeImageTiles in internal/svg/stroke_image.go.
//
// Geometry: a 48x24 rect at (8,8) in a 64x40 viewBox, stroke width 6,
// so the top stroke band spans y 5-11 and x 5-59. The gradient runs
// red at the left of the shape box (x=8) to blue at the right
// (x=56). Untiled probes: (10,8) sits at gradient fraction 2/48
// (mostly red) and (54,8) at 46/48 (mostly blue). With
// stroke-size:12px 12px the tiles start at x=8,20,32,44, so probe
// (21,8) is 1/12 into its tile (mostly red) and (31,8) is 11/12
// into its tile (mostly blue), where the untiled gradient is near
// its midpoint instead.

const strokeImageGradient = `<linearGradient id="g" x1="0%" y1="0%" x2="100%" y2="0%">` +
	`<stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/></linearGradient>`

const strokeImagePlainBody = `<svg width="64" height="40" viewBox="0 0 64 40">` + strokeImageGradient +
	`<rect id="r" x="8" y="8" width="48" height="24" fill="none" stroke-width="6"/></svg>`

const strokeImageSolidBody = `<svg width="64" height="40" viewBox="0 0 64 40">` + strokeImageGradient +
	`<rect id="r" x="8" y="8" width="48" height="24" fill="none" stroke="#00ff00" stroke-width="6"/></svg>`

func strokeImagePixel(t *testing.T, data []byte, x, y float64) ([3]byte, int) {
	t.Helper()

	return svgPaintPixel(t, data, x/64, y/40)
}

func strokeImageDominant(t *testing.T, label string, data []byte, x, y float64, red bool) {
	t.Helper()

	color, mask := strokeImagePixel(t, data, x, y)

	if mask < 200 {
		t.Errorf("%s: probe (%g,%g) mask %d, want an opaque stroke band pixel", label, x, y, mask)
	}

	if red && int(color[0]) <= int(color[2])+60 {
		t.Errorf("%s: probe (%g,%g) = %v, want red dominant by more than 60", label, x, y, color)
	}

	if !red && int(color[2]) <= int(color[0])+60 {
		t.Errorf("%s: probe (%g,%g) = %v, want blue dominant by more than 60", label, x, y, color)
	}
}

// TestPrintSVGStrokeImagePaint covers the untiled paint: a CSS
// stroke-image naming the gradient paints the stroke band with the
// referenced gradient (red left, blue right), measurably unlike the
// solid green control, and the same declaration as a standalone
// stroke-image attribute paints through the raster reader.
func TestPrintSVGStrokeImagePaint(t *testing.T) {
	t.Parallel()

	solid := printSVGStrokeCase(t, "#r{}", strokeImageSolidBody)
	solidColor, _ := strokeImagePixel(t, solid, 10, 8)

	if !svgPaintNear(solidColor, [3]byte{0, 255, 0}, 4) {
		t.Fatalf("solid control probe (10,8) = %v, want green", solidColor)
	}

	untiled := printSVGStrokeCase(t, "#r{stroke-image:url(#g)}", strokeImagePlainBody)
	strokeImageDominant(t, "CSS stroke-image left", untiled, 10, 8, true)
	strokeImageDominant(t, "CSS stroke-image right", untiled, 54, 8, false)
	svgStrokeDiffer(t, "stroke-image gradient vs solid green", solid, untiled)

	left, _ := strokeImagePixel(t, untiled, 10, 8)
	right, _ := strokeImagePixel(t, untiled, 54, 8)

	if left == right {
		t.Errorf("gradient stroke probes identical (%v), want distinct red and blue ends", left)
	}

	// Standalone spelling: stroke-image as a markup attribute with no
	// stroke paint reaches the raster reader directly.
	attrBody := `<svg width="64" height="40" viewBox="0 0 64 40">` + strokeImageGradient +
		`<rect id="r" x="8" y="8" width="48" height="24" fill="none" stroke-image="url(#g)" stroke-width="6"/></svg>`

	attrImage := printSVGStrokeCase(t, "#r{}", attrBody)
	strokeImageDominant(t, "attribute stroke-image left", attrImage, 10, 8, true)
	strokeImageDominant(t, "attribute stroke-image right", attrImage, 54, 8, false)
	svgStrokeDiffer(t, "attribute stroke-image vs solid green", solid, attrImage)

	// A plain color layer paints that color, like the sibling
	// fill-image color case.
	colored := printSVGStrokeCase(t, "#r{stroke-image:#ff00ff}", strokeImagePlainBody)
	color, mask := strokeImagePixel(t, colored, 10, 8)

	if !svgPaintNear(color, [3]byte{255, 0, 255}, 4) || mask < 200 {
		t.Errorf("stroke-image color layer probe = %v mask %d, want magenta opaque", color, mask)
	}

	svgStrokeDiffer(t, "stroke-image color vs solid green", solid, colored)
}

// TestPrintSVGStrokeImageTiles covers the tiled paint: with
// stroke-size 12px the gradient restarts every 12 user units along
// the stroke band, so the probe at (31,8) turns blue where the
// untiled gradient is still near its midpoint.
func TestPrintSVGStrokeImageTiles(t *testing.T) {
	t.Parallel()

	untiled := printSVGStrokeCase(t, "#r{stroke-image:url(#g)}", strokeImagePlainBody)
	tiled := printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:12px 12px}", strokeImagePlainBody)

	strokeImageDominant(t, "tiled stroke-image tile start", tiled, 21, 8, true)
	strokeImageDominant(t, "tiled stroke-image tile end", tiled, 31, 8, false)

	untiledMid, _ := strokeImagePixel(t, untiled, 31, 8)
	tiledMid, _ := strokeImagePixel(t, tiled, 31, 8)

	if untiledMid == tiledMid {
		t.Errorf("probe (31,8) unchanged by tiling: both %v", tiledMid)
	}

	svgStrokeDiffer(t, "tiled vs untiled stroke-image", untiled, tiled)

	solid := printSVGStrokeCase(t, "#r{}", strokeImageSolidBody)
	svgStrokeDiffer(t, "tiled stroke-image vs solid green", solid, tiled)

	// The fill-image tile pattern with an authored stroke paint: the
	// tiling longhands alone (plus the named image) move the probe.
	authoredBody := `<svg width="64" height="40" viewBox="0 0 64 40">` + strokeImageGradient +
		`<rect id="r" x="8" y="8" width="48" height="24" fill="none" stroke="url(#g)" stroke-width="6"/></svg>`

	authoredTiled := printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:12px 12px}", authoredBody)
	strokeImageDominant(t, "authored tiled stroke-image tile start", authoredTiled, 21, 8, true)
	strokeImageDominant(t, "authored tiled stroke-image tile end", authoredTiled, 31, 8, false)
	svgStrokeDiffer(t, "authored tiled vs untiled", untiled, authoredTiled)
}

// TestPrintSVGStrokeImageMissingMalformed covers failure handling: a
// malformed repeat keeps the earlier valid image, and an external
// reference drops to no paint (the upstream serializer maps only
// same-document references). A reference to a missing same-document
// paint server is written through unchanged, matching upstream
// svgPaintAttrAlpha and the sibling fill tiling, which leave an
// unresolvable gradient to canvas paint resolution; the CSS case
// therefore paints exactly like the authored stroke="url(#nope)"
// control, and unlike the valid gradient.
func TestPrintSVGStrokeImageMissingMalformed(t *testing.T) {
	t.Parallel()

	valid := printSVGStrokeCase(t, "#r{stroke-image:url(#g)}", strokeImagePlainBody)
	none := printSVGStrokeCase(t, "#r{}", strokeImagePlainBody)

	svgStrokeSame(t, "malformed stroke-image keeps valid url(#g)", valid,
		printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-image:bogus}", strokeImagePlainBody))
	svgStrokeSame(t, "malformed stroke-image alone paints no stroke", none,
		printSVGStrokeCase(t, "#r{stroke-image:bogus}", strokeImagePlainBody))

	svgStrokeSame(t, "external stroke-image reference drops to no stroke", none,
		printSVGStrokeCase(t, "#r{stroke-image:url(x.png)}", strokeImagePlainBody))

	missing := printSVGStrokeCase(t, "#r{stroke-image:url(#nope)}", strokeImagePlainBody)

	authoredMissingBody := `<svg width="64" height="40" viewBox="0 0 64 40">` + strokeImageGradient +
		`<rect id="r" x="8" y="8" width="48" height="24" fill="none" stroke="url(#nope)" stroke-width="6"/></svg>`

	svgStrokeSame(t, "missing paint server equals authored url(#nope) stroke", missing,
		printSVGStrokeCase(t, "#r{}", authoredMissingBody))
	svgStrokeDiffer(t, "missing paint server vs no stroke", none, missing)
	svgStrokeDiffer(t, "valid stroke-image vs missing paint server", valid, missing)
}
