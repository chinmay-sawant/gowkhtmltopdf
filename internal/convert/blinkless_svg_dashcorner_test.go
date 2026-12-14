package convert

import "testing"

// Phase 101.2.10 (stroke-dashcorner) PDF proof. stroke-dashcorner is
// the alias spelling of stroke-dash-corner (101.2.6, proved in
// blinkless_svg_stroke_break_test.go): upstream stores the two
// spellings in separate fields (declared_fields.go StrokeDashCorner
// and StrokeDashCorner2), normalizes both with one case
// (declared_svgpaint.go), serializes one stroke-dash-corner attribute
// with firstNonEmpty(dash-corner, dashcorner) (svg_paint_ext.go), and
// the raster reader tries stroke-dash-corner before stroke-dashcorner
// (paint_ext_emulate.go reader.get). The hyphenated name therefore
// wins whenever both are set, in either declaration order.
//
// Probe geometry is the pair 1 open polyline (strokeBreakOpenBody):
// top edge 40 long, dashes 2 on and 10 off, dash [36,38] ends 2 before
// the corner at arc 40 (point 48,8). Reach 3 stretches the dash over
// the corner; reach 1 is out of reach and stays bare. Probe (47,8) is
// arc 39, probe (48.2,8) sits just past the corner in the stroke band.

func TestPrintSVGStrokeDashCornerAliasPaint(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{}", strokeBreakOpenBody)
	covered := printSVGStrokeCase(t, "#p{stroke-dashcorner:3px}", strokeBreakOpenBody)
	short := printSVGStrokeCase(t, "#p{stroke-dashcorner:1px}", strokeBreakOpenBody)

	probes := [][2]float64{{47.0 / 120, 8.0 / 40}, {48.2 / 120, 8.0 / 40}}

	for idx, probe := range probes {
		if strokeBreakPaintedAt(t, control, probe[0], probe[1]) {
			t.Errorf("probe %d: control paints the corner gap, check the test geometry", idx)
		}

		if !strokeBreakPaintedAt(t, covered, probe[0], probe[1]) {
			t.Errorf("probe %d: stroke-dashcorner 3px should stretch the dash over the corner", idx)
		}

		if idx == 0 && strokeBreakPaintedAt(t, short, probe[0], probe[1]) {
			t.Errorf("probe %d: stroke-dashcorner 1px is 1px from arc 39 and must stay bare", idx)
		}

		if idx == 1 && !strokeBreakPaintedAt(t, short, probe[0], probe[1]) {
			t.Errorf("probe %d: stroke-dashcorner 1px paints a 1px corner dash centered on the vertex", idx)
		}
	}

	svgStrokeDiffer(t, "dashcorner 3px vs control", control, covered)
	svgStrokeDiffer(t, "dashcorner 1px vs control", control, short)
	svgStrokeSame(t, "dashcorner 3px equals dash-corner 3px", covered,
		printSVGStrokeCase(t, "#p{stroke-dash-corner:3px}", strokeBreakOpenBody))

	// Default values equal the control.
	svgStrokeSame(t, "dashcorner none equals control", control,
		printSVGStrokeCase(t, "#p{stroke-dashcorner:none}", strokeBreakOpenBody))
	svgStrokeSame(t, "dashcorner 0px equals control", control,
		printSVGStrokeCase(t, "#p{stroke-dashcorner:0px}", strokeBreakOpenBody))

	// A malformed dashcorner repeat keeps the earlier valid value of
	// the same spelling, and a malformed dashcorner alone is inert.
	svgStrokeSame(t, "malformed dashcorner repeat keeps 3px", covered,
		printSVGStrokeCase(t, "#p{stroke-dashcorner:3px;stroke-dashcorner:bogus}", strokeBreakOpenBody))
	svgStrokeSame(t, "malformed dashcorner alone equals control", control,
		printSVGStrokeCase(t, "#p{stroke-dashcorner:bogus}", strokeBreakOpenBody))
}

func TestPrintSVGStrokeDashCornerAliasPrecedence(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{}", strokeBreakOpenBody)
	covered := printSVGStrokeCase(t, "#p{stroke-dash-corner:3px}", strokeBreakOpenBody)
	short := printSVGStrokeCase(t, "#p{stroke-dash-corner:1px}", strokeBreakOpenBody)
	fracX, fracY := 47.0/120, 8.0/40

	// firstNonEmpty order: dash-corner wins over dashcorner in both
	// declaration orders, including when the dashcorner value is the
	// reaching one and the dash-corner value is not.
	wins := []string{
		"#p{stroke-dash-corner:3px;stroke-dashcorner:1px}",
		"#p{stroke-dashcorner:1px;stroke-dash-corner:3px}",
	}

	for _, rules := range wins {
		got := printSVGStrokeCase(t, rules, strokeBreakOpenBody)
		svgStrokeSame(t, rules+" keeps dash-corner 3px", covered, got)

		if !strokeBreakPaintedAt(t, got, fracX, fracY) {
			t.Errorf("%s: probe arc 39 should be painted", rules)
		}
	}

	loses := []string{
		"#p{stroke-dash-corner:1px;stroke-dashcorner:3px}",
		"#p{stroke-dashcorner:3px;stroke-dash-corner:1px}",
	}

	for _, rules := range loses {
		got := printSVGStrokeCase(t, rules, strokeBreakOpenBody)
		svgStrokeSame(t, rules+" keeps dash-corner 1px", short, got)

		if strokeBreakPaintedAt(t, got, fracX, fracY) {
			t.Errorf("%s: probe arc 39 should stay bare (dash-corner 1px wins)", rules)
		}
	}

	// A malformed dashcorner declaration does not displace a valid
	// dash-corner value, in either order.
	svgStrokeSame(t, "malformed dashcorner after valid dash-corner", covered,
		printSVGStrokeCase(t, "#p{stroke-dash-corner:3px;stroke-dashcorner:bogus}", strokeBreakOpenBody))
	svgStrokeSame(t, "malformed dashcorner before valid dash-corner", covered,
		printSVGStrokeCase(t, "#p{stroke-dashcorner:bogus;stroke-dash-corner:3px}", strokeBreakOpenBody))

	svgStrokeDiffer(t, "precedence winner vs control", control, covered)
}

func TestPrintSVGStrokeDashCornerAliasStandaloneAndSeam(t *testing.T) {
	t.Parallel()

	covered := printSVGStrokeCase(t, "#p{stroke-dashcorner:3px}", strokeBreakOpenBody)
	fracX, fracY := 47.0/120, 8.0/40

	// The alias as a presentation attribute reaches the raster reader
	// directly (the layout serializer copies it verbatim), so this
	// case pins the standalone reader spelling, not the CSS bake.
	attrBody := `<svg width="120" height="40" viewBox="0 0 120 40">` +
		`<polyline id="p" points="8,8 48,8 48,28" fill="none" stroke="#000000" stroke-width="1" stroke-dasharray="2 10" s` +
		`troke-dashcorner="3"/></svg>`

	attrCovered := printSVGStrokeCase(t, "#p{}", attrBody)

	if !strokeBreakPaintedAt(t, attrCovered, fracX, fracY) {
		t.Error("attribute stroke-dashcorner=3 should stretch the dash over the corner")
	}

	svgStrokeSame(t, "attribute dashcorner 3 equals CSS 3px at width 1", covered, attrCovered)

	// Both spellings as attributes: the raster reader tries
	// stroke-dash-corner first regardless of tag order, so 1px wins
	// (matching standalone stroke-dash-corner: 1px, not 3px) and probe
	// arc 39 stays bare.
	short := printSVGStrokeCase(t, "#p{stroke-dash-corner:1px}", strokeBreakOpenBody)

	for _, extra := range []string{
		` stroke-dash-corner="1" stroke-dashcorner="3"`,
		` stroke-dashcorner="3" stroke-dash-corner="1"`,
	} {
		body := `<svg width="120" height="40" viewBox="0 0 120 40">` +
			`<polyline id="p" points="8,8 48,8 48,28" fill="none" stroke="#000000" stroke-width="1" stroke-dasharray="2 10"` +
			extra + `/></svg>`

		got := printSVGStrokeCase(t, "#p{}", body)
		svgStrokeSame(t, "both attributes"+extra+" keep dash-corner 1", short, got)

		if strokeBreakPaintedAt(t, got, fracX, fracY) {
			t.Errorf("both attributes%s: probe arc 39 should stay bare", extra)
		}
	}

	// Closed polygon seam under the alias spelling (pair 1 geometry):
	// perimeter 120, dashes 10 on and 2 off, last dash arc [108,118],
	// seam at (8,8); probe (8,9.5) is arc 118.5.
	seamControl := printSVGStrokeCase(t, "#p{}", strokeBreakClosedBody)
	seamCovered := printSVGStrokeCase(t, "#p{stroke-dashcorner:3px}", strokeBreakClosedBody)
	sx, sy := 8.0/120, 9.5/40

	if strokeBreakPaintedAt(t, seamControl, sx, sy) {
		t.Fatal("seam control: arc 118.5 should be in a dash gap, check the test geometry")
	}

	if !strokeBreakPaintedAt(t, seamCovered, sx, sy) {
		t.Error("seam stroke-dashcorner 3px should stretch the last dash over the seam (8,8)")
	}

	svgStrokeDiffer(t, "seam dashcorner 3px vs control", seamControl, seamCovered)
}
