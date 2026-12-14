package convert

import "testing"

// Phase 101.2.4 (stroke-break) and 101.2.6 (stroke-dash-corner) PDF proof.
// Inline SVG reaches the PDF as one raster image, so cases sample the
// embedded image pixels at arc-length positions worked out in the
// comments, and compare pinned-time PDF digests for the equality cases
// (printSVGStrokeCase and svgStrokeDigest live in
// blinkless_svg_strokes_test.go).
//
// Dash geometry uses stroke-width 1 throughout, so the canvas dash
// scaling by stroke width is the identity and the spans below are exact
// user-unit arc lengths, the same setup as the upstream blinkless
// TestPaintExtDashCorner case.

func strokeBreakPaintedAt(t *testing.T, data []byte, fracX, fracY float64) bool {
	t.Helper()

	_, mask := svgPaintPixel(t, data, fracX, fracY)

	return mask > 128
}

const strokeBreakOpenBody = `<svg width="120" height="40" viewBox="0 0 120 40">` +
	`<polyline id="p" points="8,8 48,8 48,28" fill="none" stroke="#000000" stroke-width="1" stroke-dasharray="2 10"/><` +
	`/svg>`

const strokeBreakClosedBody = `<svg width="120" height="40" viewBox="0 0 120 40">` +
	`<polygon id="p" points="8,8 48,8 48,28 8,28" fill="none" stroke="#000000" stroke-width="1" stroke-dasharray="10 2` +
	`"/></svg>`

const strokeBreakScaledBody = `<svg width="240" height="80" viewBox="0 0 240 80">` +
	`<polyline id="p" points="16,16 96,16 96,56" fill="none" stroke="#000000" stroke-width="1" stroke-dasharray="4 20"` +
	`/></svg>`

// TestPrintSVGStrokeDashCornerPaint covers 101.2.6. On the open
// polyline the top edge is 40 long and the dash [36,38] ends 2 before
// the corner at arc 40 (point 48,8). Probe (47,8) is arc 39 and probe
// (48.2,8) sits just past the corner inside the stroke band.
func TestPrintSVGStrokeDashCornerPaint(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{}", strokeBreakOpenBody)
	covered := printSVGStrokeCase(t, "#p{stroke-dash-corner:3px}", strokeBreakOpenBody)
	short := printSVGStrokeCase(t, "#p{stroke-dash-corner:1px}", strokeBreakOpenBody)

	probes := [][2]float64{{47.0 / 120, 8.0 / 40}, {48.2 / 120, 8.0 / 40}}

	for idx, probe := range probes {
		if strokeBreakPaintedAt(t, control, probe[0], probe[1]) {
			t.Errorf("probe %d: control paints the corner gap, check the test geometry", idx)
		}

		if !strokeBreakPaintedAt(t, covered, probe[0], probe[1]) {
			t.Errorf("probe %d: stroke-dash-corner 3px should stretch the dash over the corner", idx)
		}

		if idx == 0 && strokeBreakPaintedAt(t, short, probe[0], probe[1]) {
			t.Errorf("probe %d: stroke-dash-corner 1px is 1px from arc 39 and must stay bare", idx)
		}

		if idx == 1 && !strokeBreakPaintedAt(t, short, probe[0], probe[1]) {
			t.Errorf("probe %d: stroke-dash-corner 1px paints a 1px corner dash centered on the vertex", idx)
		}
	}

	svgStrokeDiffer(t, "dash-corner 3px vs control", control, covered)
	svgStrokeDiffer(t, "dash-corner 1px vs control", control, short)

	// Default and malformed values.
	none := printSVGStrokeCase(t, "#p{stroke-dash-corner:none}", strokeBreakOpenBody)
	svgStrokeSame(t, "dash-corner none equals control", control, none)

	zero := printSVGStrokeCase(t, "#p{stroke-dash-corner:0px}", strokeBreakOpenBody)
	if strokeBreakPaintedAt(t, zero, probes[0][0], probes[0][1]) {
		t.Error("dash-corner 0px should paint like the control")
	}

	bogusOnly := printSVGStrokeCase(t, "#p{stroke-dash-corner:bogus}", strokeBreakOpenBody)
	svgStrokeSame(t, "malformed dash-corner alone equals control", control, bogusOnly)

	bogusAfter := printSVGStrokeCase(t, "#p{stroke-dash-corner:3px;stroke-dash-corner:bogus}", strokeBreakOpenBody)
	svgStrokeSame(t, "malformed dash-corner keeps the earlier 3px", covered, bogusAfter)

	percentAfter := printSVGStrokeCase(t, "#p{stroke-dash-corner:3px;stroke-dash-corner:10%}", strokeBreakOpenBody)
	svgStrokeSame(t, "percentage dash-corner keeps the earlier 3px", covered, percentAfter)

	// The same declaration as a presentation attribute (unitless reach
	// 3) must paint like the CSS 3px case at width 1.
	attrBody := `<svg width="120" height="40" viewBox="0 0 120 40">` +
		`<polyline id="p" points="8,8 48,8 48,28" fill="none" stroke="#000000" stroke-width="1" stroke-dasharray="2 10" s` +
		`troke-dash-corner="3"/></svg>`

	attrCovered := printSVGStrokeCase(t, "#p{}", attrBody)

	if !strokeBreakPaintedAt(t, attrCovered, probes[0][0], probes[0][1]) {
		t.Error("attribute stroke-dash-corner=3 should stretch the dash over the corner")
	}

	svgStrokeSame(t, "attribute dash-corner 3 equals CSS 3px at width 1", covered, attrCovered)
}

// TestPrintSVGStrokeDashCornerSeam covers the wrap-around seam of a
// closed polygon (101.2.6). The 40x20 polygon has perimeter 120; with
// dashes 10 on and 2 off the last dash is arc [108,118] and the seam
// is the top-left corner (8,8). Probe (8,9.5) is arc 118.5 on the
// closing edge: a gap in the control, covered once reach 3 stretches
// the last dash to the seam.
func TestPrintSVGStrokeDashCornerSeam(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{}", strokeBreakClosedBody)
	covered := printSVGStrokeCase(t, "#p{stroke-dash-corner:3px}", strokeBreakClosedBody)
	short := printSVGStrokeCase(t, "#p{stroke-dash-corner:1px}", strokeBreakClosedBody)

	fracX, fracY := 8.0/120, 9.5/40

	if strokeBreakPaintedAt(t, control, fracX, fracY) {
		t.Fatal("control: arc 118.5 should be in a dash gap, check the test geometry")
	}

	if !strokeBreakPaintedAt(t, covered, fracX, fracY) {
		t.Error("stroke-dash-corner 3px should stretch the last dash over the seam (8,8)")
	}

	if strokeBreakPaintedAt(t, short, fracX, fracY) {
		t.Error("stroke-dash-corner 1px is out of reach (gap 2) and must stay bare at the seam")
	}

	svgStrokeDiffer(t, "seam dash-corner 3px vs control", control, covered)

	// Reach 1 does not extend the seam (gap 2), but it is not inert on
	// this polygon: a dash starts exactly at the arc 60 corner, so the
	// pad rule stretches it back half a width over that corner.
	svgStrokeDiffer(t, "seam dash-corner 1px vs control (arc 60 dash-start corner)", control, short)
}

// TestPrintSVGStrokeDashCornerScaled covers the same open shape at
// double user-unit scale (101.2.6): top edge 80, dashes 4 on and 20
// off, dash [72,76] ends 4 before the corner at arc 80 (point 96,16).
// Probe (94,16) is arc 78.
func TestPrintSVGStrokeDashCornerScaled(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{}", strokeBreakScaledBody)
	covered := printSVGStrokeCase(t, "#p{stroke-dash-corner:6px}", strokeBreakScaledBody)
	short := printSVGStrokeCase(t, "#p{stroke-dash-corner:2px}", strokeBreakScaledBody)

	fracX, fracY := 94.0/240, 16.0/80

	if strokeBreakPaintedAt(t, control, fracX, fracY) {
		t.Fatal("control: arc 78 should be in a dash gap, check the test geometry")
	}

	if !strokeBreakPaintedAt(t, covered, fracX, fracY) {
		t.Error("scaled stroke-dash-corner 6px should reach over the corner (96,16)")
	}

	if strokeBreakPaintedAt(t, short, fracX, fracY) {
		t.Error("scaled stroke-dash-corner 2px is out of reach (gap 4) and must stay bare")
	}

	svgStrokeDiffer(t, "scaled dash-corner 6px vs control", control, covered)
}

// TestPrintSVGStrokeBreakNoopOnShapes covers 101.2.4. Upstream treats a
// shape as one fragment, so bounding-box, slice and clone all place a
// gradient stroke on the shape box itself and paint identically; the
// multi-fragment text placement needs a text outline path this package
// does not have (the same open piece recorded for fill-break in phase
// 101.3.4). Malformed values keep the earlier valid value, which is
// also the control picture on a shape.
func TestPrintSVGStrokeBreakNoopOnShapes(t *testing.T) {
	t.Parallel()

	for _, body := range []struct {
		name string
		body string
	}{
		{"open polyline", strokeBreakOpenBody},
		{"closed polygon", strokeBreakClosedBody},
		{"scaled polyline", strokeBreakScaledBody},
	} {
		control := printSVGStrokeCase(t, "#p{}", body.body)

		for _, rules := range []string{
			"#p{stroke-break:bounding-box}",
			"#p{stroke-break:slice}",
			"#p{stroke-break:clone}",
			"#p{stroke-break:fill}",
			"#p{stroke-break:slice;stroke-break:fill}",
			"#p{stroke-break:clone;stroke-break:bogus}",
		} {
			got := printSVGStrokeCase(t, rules, body.body)
			svgStrokeSame(t, body.name+" "+rules, control, got)
		}
	}
}
