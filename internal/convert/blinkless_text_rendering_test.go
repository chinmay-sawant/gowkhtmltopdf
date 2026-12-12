package convert

import (
	"slices"
	"testing"
)

// 98.7.17 text-rendering honesty check (wave 100.40).
//
// Upstream Blinkless stores the canonical value and bakes it into
// serialized SVG only (internal/layout/layout_svg.go:598-602,
// svgBakeTextRendering at :792-805, declared_fields.go:95-96). It
// toggles no kerning, ligature, or layout-quality setting for auto,
// optimizeSpeed, optimizeLegibility, or geometricPrecision, and its
// raster test pins byte-identical output for the non-auto values
// (internal/svg/text_outline_test.go:188-224). This engine now stores
// and validates the value the same way (internal/layout/
// text_rendering.go, field ResolvedStyle.TextRendering), and this test
// pins the honest consequence at PDF level: identical page operations
// for every accepted value on the bundled face, including a
// ligature-prone string. Storage, canonicalization, inheritance, and
// malformed handling are proved in internal/layout/
// text_rendering_test.go (TestTextRendering*); a PDF-visible shaping
// difference is not claimed.
func TestPrintTextRenderingHonesty(t *testing.T) {
	t.Parallel()

	control := textPaintOps(t, "", "fi ink")

	for _, value := range []string{
		"text-rendering:auto",
		"text-rendering:optimizeSpeed",
		"text-rendering:optimizeLegibility",
		"text-rendering:geometricPrecision",
		// Malformed later value keeps the earlier valid one; at PDF
		// level both are no-ops, so this also pins unchanged output.
		"text-rendering:optimizeLegibility;text-rendering:bogus",
		"text-rendering:bogus",
	} {
		ops := textPaintOps(t, value, "fi ink")

		if !slices.Equal(control.Texts, ops.Texts) ||
			!slices.Equal(control.Strokes, ops.Strokes) ||
			!slices.Equal(control.Fills, ops.Fills) {
			t.Errorf("%s changed ops: control %+v, got %+v", value, control, ops)
		}
	}
}
