package convert

import "testing"

// Integrator precedence pins for the phase 101.2 alias pairs. Upstream
// serializes each pair with firstNonEmpty(primary, alias) and a writer
// that skips "none" (svg_paint_ext.go), so a primary "none" blocks the
// alias entirely instead of falling through to it. The stroke-image
// layer likewise wins over stroke-color in that writer while an
// ordinary authored stroke attribute wins over both. The local bake
// helpers in internal/layout/svg_strokes.go implement the same order;
// these cases pin the painted result for each combination.

// TestPrintSVGStrokeDashJustifyNoneBlocksDashadjust covers 101.2.7 and
// 101.2.8: justify none plus a fitting dashadjust paints exactly like
// the control, where the alias alone would stretch gaps (arc 9.5 flips
// from painted to empty under the fit).
func TestPrintSVGStrokeDashJustifyNoneBlocksDashadjust(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{}", sdjOpenBody)
	blocked := printSVGStrokeCase(t,
		"#p{stroke-dash-justify:none;stroke-dashadjust:stretch gaps}", sdjOpenBody)

	svgStrokeSame(t, "justify none blocks dashadjust", control, blocked)

	if !sdjPaintedAt(t, blocked, 17.5/120, 0.5) {
		t.Error("arc 9.5 bare under justified-none case, want the control dash painted")
	}
}

// TestPrintSVGStrokeDashCornerNoneBlocksDashcorner covers 101.2.6 and
// 101.2.10: dash-corner none plus a reaching dashcorner paints exactly
// like the control (probe arc 39 stays bare), where dashcorner 3px
// alone stretches the dash over the corner.
func TestPrintSVGStrokeDashCornerNoneBlocksDashcorner(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{}", strokeBreakOpenBody)
	blocked := printSVGStrokeCase(t,
		"#p{stroke-dash-corner:none;stroke-dashcorner:3px}", strokeBreakOpenBody)

	svgStrokeSame(t, "dash-corner none blocks dashcorner", control, blocked)

	if strokeBreakPaintedAt(t, blocked, 47.0/120, 8.0/40) {
		t.Error("arc 39 covered under dash-corner none case, want the control gap bare")
	}
}

// TestPrintSVGStrokeOrdinaryBeatsImage covers the other half of the
// upstream order: an ordinary stroke declaration wins over
// stroke-image in either declaration order, so the band stays the
// solid stroke color and the draft row pin
// (TestPrintSVGStrokeDraftNoRaster) keeps its control raster.
func TestPrintSVGStrokeOrdinaryBeatsImage(t *testing.T) {
	t.Parallel()

	solid := printSVGStrokeCase(t, "#r{}", strokeImageSolidBody)

	for _, css := range []string{
		"#r{stroke:#00ff00;stroke-image:url(#g)}",
		"#r{stroke-image:url(#g);stroke:#00ff00}",
		"#r{stroke:#00ff00;stroke-image:url(#nope)}",
	} {
		painted := printSVGStrokeCase(t, css, strokeImagePlainBody)
		svgStrokeSame(t, css+" keeps the solid stroke", solid, painted)
	}
}

// TestPrintSVGStrokeImageBeatsStrokeColor covers 101.2.12 against
// 101.2.5: with both stroke-color and stroke-image declared (either
// order), the stroke band paints the image gradient, red at the left
// probe and blue at the right, not the solid stroke-color green.
func TestPrintSVGStrokeImageBeatsStrokeColor(t *testing.T) {
	t.Parallel()

	solid := printSVGStrokeCase(t, "#r{}", strokeImageSolidBody)

	for _, css := range []string{
		"#r{stroke-color:#00ff00;stroke-image:url(#g)}",
		"#r{stroke-image:url(#g);stroke-color:#00ff00}",
	} {
		painted := printSVGStrokeCase(t, css, strokeImagePlainBody)
		strokeImageDominant(t, css+" left", painted, 10, 8, true)
		strokeImageDominant(t, css+" right", painted, 54, 8, false)
		svgStrokeDiffer(t, css+" vs solid stroke-color", solid, painted)
	}
}
