package convert

import "testing"

// Phase 101.2.7 (stroke-dash-justify) and 101.2.8 (stroke-dashadjust)
// PDF proof. Inline SVG reaches the PDF as one raster image, so cases
// sample the embedded image pixels at arc-length positions worked
// out in the comments, and compare pinned-time PDF digests for the
// equality cases (printSVGStrokeCase and svgStrokeDigest live in
// blinkless_svg_strokes_test.go, svgPaintPixel in
// blinkless_svg_paint_test.go).
//
// Dash geometry uses stroke-width 1 throughout, so the canvas dash
// scaling by stroke width is the identity and the spans below are
// exact user-unit arc lengths, the same setup as the upstream
// blinkless TestPaintExtDashJustify case. Upstream fits open and
// closed subpaths alike (an open one ends on a final dash), and the
// layout bake names stroke-dashadjust as stroke-dash-justify.

func sdjPaintedAt(t *testing.T, data []byte, fracX, fracY float64) bool {
	t.Helper()

	_, mask := svgPaintPixel(t, data, fracX, fracY)

	return mask > 128
}

// sdjOpenBody is a 56 unit open polyline segment, dashes 6 on and
// 3 off. Control spans: [0,6],[9,15],[18,24],[27,33],[36,42],
// [45,51],[54,56].
const sdjOpenBody = `<svg width="120" height="40" viewBox="0 0 120 40">` +
	`<polyline id="p" points="8,20 64,20" fill="none" stroke="#000000" stroke-width="1" stroke-dasharray="6 3"/></svg>`

// sdjClosedBody is a 40x15 polygon, perimeter 110, dashes 10 on and
// 10 off. Control spans: [0,10],[20,30],[40,50],[60,70],[80,90],
// [100,110].
const sdjClosedBody = `<svg width="120" height="40" viewBox="0 0 120 40">` +
	`<polygon id="p" points="8,8 48,8 48,23 8,23" fill="none" stroke="#000000" stroke-width="1" stroke-dasharray="10 1` +
	`0"/></svg>`

// sdjScaledBody is the open segment at double scale: 112 units,
// dashes 12 on and 6 off.
const sdjScaledBody = `<svg width="240" height="80" viewBox="0 0 240 80">` +
	`<polyline id="p" points="16,40 128,40" fill="none" stroke="#000000" stroke-width="1" stroke-dasharray="12 6"/></svg>`

// TestPrintSVGStrokeDashJustifyOpen covers stretch gaps on the open
// polyline (101.2.7 and the 101.2.8 alias). The fit grows gaps from
// 3 to 4 (5 periods plus a final dash in 56), so spans become
// [0,6],[10,16],[20,26],[30,36],[40,46],[50,56]: painted arc length
// 38 of 56 in the control, 36 of 56 fitted.
func TestPrintSVGStrokeDashJustifyOpen(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{}", sdjOpenBody)
	stretched := printSVGStrokeCase(t, "#p{stroke-dash-justify:stretch gaps}", sdjOpenBody)
	adjust := printSVGStrokeCase(t, "#p{stroke-dashadjust:stretch gaps}", sdjOpenBody)

	probes := []struct {
		x         float64
		control   bool
		stretched bool
		arc       float64
	}{
		{17.5, true, false, 9.5},
		{23.5, false, true, 15.5},
		{60.5, false, true, 52.5},
		{63.5, true, true, 55.5},
		{11.0, true, true, 3},
		{15.0, false, false, 7},
	}

	for _, probe := range probes {
		fracX := probe.x / 120

		if got := sdjPaintedAt(t, control, fracX, 0.5); got != probe.control {
			t.Errorf("arc %g: control painted=%v, want %v", probe.arc, got, probe.control)
		}

		if got := sdjPaintedAt(t, stretched, fracX, 0.5); got != probe.stretched {
			t.Errorf("arc %g: stretch gaps painted=%v, want %v", probe.arc, got, probe.stretched)
		}
	}

	svgStrokeDiffer(t, "open stretch gaps vs control", control, stretched)
	svgStrokeSame(t, "dashadjust stretch gaps equals dash-justify", stretched, adjust)

	// Compress dashes: dashes shrink to 38/7, arc 14.5 falls in the
	// fitted gap [13.86,16.86] where the control has a dash.
	compressed := printSVGStrokeCase(t, "#p{stroke-dash-justify:compress dashes}", sdjOpenBody)

	if sdjPaintedAt(t, compressed, 22.5/120, 0.5) {
		t.Error("compress dashes: arc 14.5 should be in the fitted gap")
	}

	if !sdjPaintedAt(t, compressed, 17.0/120, 0.5) {
		t.Error("compress dashes: arc 9 should be in the fitted dash [8.43,13.86]")
	}

	svgStrokeDiffer(t, "open compress dashes vs control", control, compressed)

	// Stroke-dashoffset is reset by a fit, as upstream does: with
	// offset 3 the control phase shifts, the fitted pattern does
	// not move.
	offsetBody := `<svg width="120" height="40" viewBox="0 0 120 40">` +
		`<polyline id="p" points="8,20 64,20" fill="none" stroke="#000000" stroke-width="1" stroke-dasharray="6 3" stroke` +
		`-dashoffset="3"/></svg>`

	offsetControl := printSVGStrokeCase(t, "#p{}", offsetBody)
	offsetFitted := printSVGStrokeCase(t, "#p{stroke-dash-justify:stretch gaps}", offsetBody)

	svgStrokeDiffer(t, "dashoffset alone shifts the phase", control, offsetControl)
	svgStrokeSame(t, "fit resets dashoffset", stretched, offsetFitted)
}

// TestPrintSVGStrokeDashJustifyClosedSeam covers a whole-period fit
// on a closed polygon (101.2.7). Stretching fits 5 periods of 22 in
// the perimeter 110: spans [0,11],[22,33],[44,55],[66,77],[88,99].
// Below the seam (8,8) on the closing edge the control dash
// [100,110] paints where the fitted last gap [99,110] is empty.
func TestPrintSVGStrokeDashJustifyClosedSeam(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{}", sdjClosedBody)
	stretched := printSVGStrokeCase(t, "#p{stroke-dash-justify:stretch}", sdjClosedBody)

	probes := []struct {
		x, y      float64
		control   bool
		stretched bool
		note      string
	}{
		{40, 8, false, true, "arc 32 on the top edge"},
		{8, 9, true, false, "arc 109 just below the seam (8,8)"},
		{8, 17.5, true, false, "arc 100.5 on the closing edge"},
		{13, 8, true, true, "arc 5 in the first dash"},
	}

	for _, probe := range probes {
		fracX, fracY := probe.x/120, probe.y/40

		if got := sdjPaintedAt(t, control, fracX, fracY); got != probe.control {
			t.Errorf("%s: control painted=%v, want %v", probe.note, got, probe.control)
		}

		if got := sdjPaintedAt(t, stretched, fracX, fracY); got != probe.stretched {
			t.Errorf("%s: stretch painted=%v, want %v", probe.note, got, probe.stretched)
		}
	}

	svgStrokeDiffer(t, "closed stretch vs control", control, stretched)
}

// TestPrintSVGStrokeDashJustifyScaled covers the open segment at
// double user-unit scale (101.2.7): 112 units, dashes 12 on and
// 6 off, stretch gaps grows gaps to 8. Arc 31 (x=47) and arc 105
// (x=121) are gaps in the control and dashes in the fit.
func TestPrintSVGStrokeDashJustifyScaled(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{}", sdjScaledBody)
	stretched := printSVGStrokeCase(t, "#p{stroke-dash-justify:stretch gaps}", sdjScaledBody)

	for _, x := range []float64{47, 121} {
		if sdjPaintedAt(t, control, x/240, 0.5) {
			t.Errorf("scaled control: x=%g should be in a dash gap", x)
		}

		if !sdjPaintedAt(t, stretched, x/240, 0.5) {
			t.Errorf("scaled stretch gaps: x=%g should be in a fitted dash", x)
		}
	}

	svgStrokeDiffer(t, "scaled stretch gaps vs control", control, stretched)
}

// TestPrintSVGStrokeDashJustifyValues covers the accepted values,
// the alias order, and malformed handling (101.2.7, 101.2.8).
// Upstream grammar: justify takes stretch or compress and dashes
// or gaps in either order, each at most once; dashadjust takes the
// mode first with an optional target. A malformed repeat keeps the
// earlier valid value; malformed alone, none, and a shape with no
// dash list paint the control.
func TestPrintSVGStrokeDashJustifyValues(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{}", sdjOpenBody)
	stretched := printSVGStrokeCase(t, "#p{stroke-dash-justify:stretch gaps}", sdjOpenBody)

	// Either order spells the same fit.
	reversed := printSVGStrokeCase(t, "#p{stroke-dash-justify:gaps stretch}", sdjOpenBody)
	svgStrokeSame(t, "gaps stretch equals stretch gaps", stretched, reversed)

	// No-effect values paint the control.
	for _, rules := range []string{
		"#p{stroke-dash-justify:none}",
		"#p{stroke-dashadjust:none}",
		"#p{stroke-dash-justify:bogus}",
		"#p{stroke-dash-justify:stretch compress}",
		"#p{stroke-dash-justify:dashes dashes}",
		"#p{stroke-dashadjust:dashes}",
		"#p{stroke-dashadjust:gaps stretch}",
		"#p{stroke-dashadjust:stretch gaps extra}",
	} {
		got := printSVGStrokeCase(t, rules, sdjOpenBody)
		svgStrokeSame(t, rules+" paints the control", control, got)
	}

	// A malformed repeat keeps the earlier valid value, for both
	// spellings.
	keptJustify := printSVGStrokeCase(t,
		"#p{stroke-dash-justify:stretch gaps;stroke-dash-justify:bogus}", sdjOpenBody)
	svgStrokeSame(t, "malformed justify repeat keeps stretch gaps", stretched, keptJustify)

	keptAdjust := printSVGStrokeCase(t,
		"#p{stroke-dashadjust:stretch gaps;stroke-dashadjust:bogus}", sdjOpenBody)
	svgStrokeSame(t, "malformed dashadjust repeat keeps stretch gaps", stretched, keptAdjust)

	// Justify wins over dashadjust whatever the declaration order.
	for _, rules := range []string{
		"#p{stroke-dashadjust:compress dashes;stroke-dash-justify:stretch gaps}",
		"#p{stroke-dash-justify:stretch gaps;stroke-dashadjust:compress dashes}",
	} {
		got := printSVGStrokeCase(t, rules, sdjOpenBody)
		svgStrokeSame(t, rules+" justify wins", stretched, got)
	}

	// The same declarations as presentation attributes paint like
	// the CSS cases.
	attrBody := `<svg width="120" height="40" viewBox="0 0 120 40">` +
		`<polyline id="p" points="8,20 64,20" fill="none" stroke="#000000" stroke-width="1" stroke-dasharray="6 3" stroke` +
		`-dash-justify="stretch gaps"/></svg>`

	attrFitted := printSVGStrokeCase(t, "#p{}", attrBody)

	if !sdjPaintedAt(t, attrFitted, 23.5/120, 0.5) || sdjPaintedAt(t, attrFitted, 17.5/120, 0.5) {
		t.Error("attribute stroke-dash-justify should paint the fitted spans")
	}

	svgStrokeSame(t, "attribute justify equals CSS justify", stretched, attrFitted)
}
