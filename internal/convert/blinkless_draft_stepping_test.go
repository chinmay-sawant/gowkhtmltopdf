package convert

import (
	"math"
	"reflect"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// 98.6.1 to 98.6.5 (block-step family), 98.6.10 (line-grid) and
// 98.6.14 (line-snap) bounded consumers in internal/layout/
// draft_stepping.go, hooked into layoutBlockChild.
//
// Block step follows css-rhythm-1: the declarations on a block box
// round that box outer height to a multiple of block-step-size
// (24px = 18pt here). It is not a container grid and it does not
// inherit, so the stepped boxes below carry the declarations
// themselves and following siblings land on step multiples.
// Text-rendering (98.7.17) and marker-side (99.2.9) keep their
// pinned no-PDF-effect behavior; their bake evidence lives in
// internal/layout/draft_stepping_test.go.

// stepTopDown converts a fill rect to its distance from the page top.
func stepTopDown(ops *pdf.PageOps, fill pdf.FillRect) float64 {
	return ops.MediaBoxes[0][3] - fill.Y - fill.H
}

// stepFill returns the fill rect with exactly this color.
func stepFill(t *testing.T, ops *pdf.PageOps, color [3]float64) pdf.FillRect {
	t.Helper()

	for _, fill := range ops.Fills {
		if fill.Color == color {
			return fill
		}
	}

	t.Fatalf("no fill with color %v in %v", color, ops.Fills)

	return pdf.FillRect{}
}

func stepRed() [3]float64 { return [3]float64{1, 0, 0} }

func stepGreen() [3]float64 { return [3]float64{0, 1, 0} }

func stepBlue() [3]float64 { return [3]float64{0, 0, 1} }

// 98.6.5 block-step-size and 98.6.1 block-step shorthand: three
// irregular heights (10pt, 20pt, 5pt) each carrying a 24px step with
// align start round up to 18pt, 36pt, and 18pt of outer height, so
// border tops land on 0, 18pt, and 54pt from the container top.
// Margin-box insert keeps each border box at its authored height.
func TestPrintBlockStepSizeRoundsOuterHeight(t *testing.T) {
	t.Parallel()

	const rules = ".s{width:120pt;margin:0;block-step-align:start}" +
		".a{height:10pt;background:red}.b{height:20pt;background:lime}.c{height:5pt;background:blue}"

	const body = `<div class="s a"></div><div class="s b"></div><div class="s c"></div>`

	longhands := printBoxOps(t, rules+".s{block-step-size:24px}", body, true)
	red := stepFill(t, longhands, stepRed())
	green := stepFill(t, longhands, stepGreen())
	blue := stepFill(t, longhands, stepBlue())

	if math.Abs(stepTopDown(longhands, green)-stepTopDown(longhands, red)-18) > 0.01 ||
		math.Abs(stepTopDown(longhands, blue)-stepTopDown(longhands, green)-36) > 0.01 {
		t.Errorf("stepped tops not on 18pt multiples: red=%v green=%v blue=%v",
			stepTopDown(longhands, red), stepTopDown(longhands, green), stepTopDown(longhands, blue))
	}

	if red.H != 10 || green.H != 20 || blue.H != 5 {
		t.Errorf("margin-box insert changed border heights: %v %v %v", red.H, green.H, blue.H)
	}

	// The shorthand with the same parts paints identical geometry.
	shorthand := printBoxOps(t, rules+".s{block-step:24px start}", body, true)
	if !reflect.DeepEqual(shorthand.Fills, longhands.Fills) {
		t.Errorf("block-step shorthand geometry differs:\n got %v\nwant %v", shorthand.Fills, longhands.Fills)
	}

	// Without any step declaration the second box starts at 10pt.
	control := printBoxOps(t, rules, body, true)
	cred := stepFill(t, control, stepRed())
	cgreen := stepFill(t, control, stepGreen())

	if math.Abs(stepTopDown(control, cgreen)-stepTopDown(control, cred)-10) > 0.01 {
		t.Fatalf("control second top not at 10pt: %v vs %v",
			stepTopDown(control, cgreen), stepTopDown(control, cred))
	}
}

// 98.6.4 block-step-round: up, down, and nearest land the following
// marker at different multiples. A 20pt box at an 18pt step rounds
// up to 36 and down or nearest to 18. A 30pt box rounds nearest up
// to 36 while down stays at 18.
func TestPrintBlockStepRoundModes(t *testing.T) {
	t.Parallel()

	markerTop := func(height, decl string) float64 {
		t.Helper()

		ops := printBoxOps(t,
			".s{width:120pt;height:"+height+"pt;margin:0;background:red;block-step-size:24px;block-step-align:start;"+decl+"}"+
				".n{height:5pt;background:blue}",
			`<div class="s"></div><div class="n"></div>`, true)

		return stepTopDown(ops, stepFill(t, ops, stepBlue())) - stepTopDown(ops, stepFill(t, ops, stepRed()))
	}

	for _, tc := range []struct {
		height, decl string
		want         float64
	}{
		{"20", "block-step-round:up", 36},
		{"20", "block-step-round:down", 18},
		{"20", "block-step-round:nearest", 18},
		{"20", "", 36},
		{"30", "block-step-round:nearest", 36},
		{"30", "block-step-round:down", 18},
		{"30", "block-step-round:up", 36},
	} {
		if got := markerTop(tc.height, tc.decl); math.Abs(got-tc.want) > 0.01 {
			t.Errorf("height %s %q: next top offset = %v, want %v", tc.height, tc.decl, got, tc.want)
		}
	}
}

// 98.6.2 block-step-align: a 10pt box rounding up to 18pt (delta
// 8pt) puts all extra space after itself for start, before itself
// for end, and half on each side for center and for auto. The next
// box sits at 18pt in every case.
func TestPrintBlockStepAlign(t *testing.T) {
	t.Parallel()

	run := func(decl string) (float64, float64) {
		t.Helper()

		ops := printBoxOps(t,
			".s{width:120pt;height:10pt;margin:0;background:red;block-step-size:24px;block-step-round:up;"+decl+"}"+
				".n{height:5pt;background:blue}",
			`<div class="s"></div><div class="n"></div>`, true)

		red := stepFill(t, ops, stepRed())
		blue := stepFill(t, ops, stepBlue())

		return stepTopDown(ops, red), stepTopDown(ops, blue)
	}

	unstepped := printBoxOps(t,
		".s{width:120pt;height:10pt;margin:0;background:red}.n{height:5pt;background:blue}",
		`<div class="s"></div><div class="n"></div>`, true)

	controlTop := stepTopDown(unstepped, stepFill(t, unstepped, stepRed()))
	cases := []struct {
		decl      string
		wantShift float64
	}{
		{"block-step-align:start", 0},
		{"block-step-align:end", 8},
		{"block-step-align:center", 4},
		{"", 4},
		{"block-step-align:auto;align-self:start", 0},
		{"block-step-align:auto;align-self:end", 8},
	}

	for _, tc := range cases {
		top, next := run(tc.decl)

		if math.Abs(top-controlTop-tc.wantShift) > 0.01 {
			t.Errorf("%q: stepped top shift = %v, want %v", tc.decl, top-controlTop, tc.wantShift)
		}

		if math.Abs(next-controlTop-18) > 0.01 {
			t.Errorf("%q: next top offset = %v, want 18", tc.decl, next-controlTop)
		}
	}
}

// 98.6.3 block-step-insert: the extra space from rounding a 10pt
// box up to 18pt sits outside the border for margin-box (border
// height stays 10pt) and inside it for padding-box and content-box
// (border height grows to 18pt). Content-box shares the padding-box
// geometry in this bounded consumer; see draft_stepping.go.
func TestPrintBlockStepInsert(t *testing.T) {
	t.Parallel()

	run := func(insert string) pdf.FillRect {
		t.Helper()

		ops := printBoxOps(t,
			".s{width:120pt;height:10pt;margin:0;background:red;block-step-size:24px;"+
				"block-step-align:start;block-step-insert:"+insert+"}.n{height:5pt;background:blue}",
			`<div class="s"></div><div class="n"></div>`, true)

		return stepFill(t, ops, stepRed())
	}

	if got := run("margin-box"); got.H != 10 {
		t.Errorf("margin-box border height = %v, want 10", got.H)
	}

	for _, insert := range []string{"padding-box", "content-box"} {
		if got := run(insert); got.H != 18 {
			t.Errorf("%s border height = %v, want 18", insert, got.H)
		}
	}
}

// Malformed block-step values keep the control geometry, and a
// malformed later declaration keeps the earlier valid winner.
func TestPrintBlockStepMalformedKeepsControl(t *testing.T) {
	t.Parallel()

	const head = ".s{width:120pt;height:10pt;margin:0;background:red;block-step-align:start"

	const body = `<div class="s"></div><div class="n"></div>`

	const tail = ".n{height:5pt;background:blue}"

	nextOffset := func(decl string) float64 {
		t.Helper()

		ops := printBoxOps(t, head+decl+"}"+tail, body, true)

		return stepTopDown(ops, stepFill(t, ops, stepBlue())) - stepTopDown(ops, stepFill(t, ops, stepRed()))
	}

	for decl, want := range map[string]float64{
		"":                       10,
		";block-step-size:10%":   10,
		";block-step-size:bogus": 10,
		";block-step-size:24px;block-step-size:10%":                             18,
		";block-step-size:24px;block-step-round:sideways":                       18,
		";block-step-size:24px;block-step-round:down;block-step-round:sideways": 0,
	} {
		if got := nextOffset(decl); math.Abs(got-want) > 0.01 {
			t.Errorf("%q: next offset = %v, want %v", decl, got, want)
		}
	}
}

// The block-step family does not inherit: a stepped parent does not
// step an undeclared child (the child keeps its 10pt border height
// even under a padding-box parent step), while the same child with
// its own declaration rounds to 18pt.
func TestPrintBlockStepDoesNotInherit(t *testing.T) {
	t.Parallel()

	const body = `<div class="p"><div class="k"></div><div class="n"></div></div>`

	const rules = ".p{block-step-size:24px;block-step-insert:padding-box;block-step-align:start}" +
		".k{height:10pt;background:red}.n{height:5pt;background:blue}"

	ops := printBoxOps(t, rules, body, true)
	child := stepFill(t, ops, stepRed())
	next := stepFill(t, ops, stepBlue())

	if child.H != 10 {
		t.Errorf("inherited step changed child border height to %v, want 10", child.H)
	}

	if math.Abs(stepTopDown(ops, next)-stepTopDown(ops, child)-10) > 0.01 {
		t.Errorf("next offset inside stepped parent = %v, want 10",
			stepTopDown(ops, next)-stepTopDown(ops, child))
	}

	own := printBoxOps(t, rules+".k{block-step-size:24px;block-step-insert:padding-box;block-step-align:start}", body,
		true)

	if got := stepFill(t, own, stepRed()); got.H != 18 {
		t.Errorf("own step border height = %v, want 18", got.H)
	}
}

// 98.6.10 line-grid and 98.6.14 line-snap: a direct parent with
// line-grid:create at 12pt/20pt makes a 20pt baseline grid. Two
// paragraphs with different font sizes (10pt/12pt and 18pt/24pt),
// each a single line, snap their first baselines down to grid
// lines, so the baseline difference is a whole multiple of 20pt in
// layout coordinates. Without a creator, without line-snap, with
// line-snap:contain, or with malformed values, geometry matches
// the control exactly.
func TestPrintLineGridSnap(t *testing.T) {
	t.Parallel()

	const paras = `<p class="a">Alpha</p><p class="b">Beta</p>`

	const base = "p{margin:0}.a{font-size:10pt;line-height:12pt}.b{font-size:18pt;line-height:24pt}"

	down := func(ops *pdf.PageOps, text string) float64 {
		return -baselineRun(t, ops, text).Y
	}

	control := printBoxOps(t, base, paras, false)
	snapped := printBoxOps(t, base+".g{line-grid:create;line-snap:baseline;font-size:12pt;line-height:20pt}",
		`<div class="g">`+paras+`</div>`, false)

	diff := down(snapped, "Beta") - down(snapped, "Alpha")
	if diff <= 0 || math.Abs(diff/20-math.Round(diff/20)) > 0.001 {
		t.Errorf("snapped baseline difference = %v, want a positive multiple of 20", diff)
	}

	for _, text := range []string{"Alpha", "Beta"} {
		shift := down(snapped, text) - down(control, text)
		if shift < -0.01 {
			t.Errorf("%s shifted up by %v under snap, want downward only", text, shift)
		}
	}

	// Single larger paragraph: its own snap shift stays under one pitch.
	single := printBoxOps(t, base+".g{line-grid:create;line-snap:baseline;font-size:12pt;line-height:20pt}",
		`<div class="g"><p class="b">Beta</p></div>`, false)

	singleControl := printBoxOps(t, base, `<p class="b">Beta</p>`, false)
	shift := down(single, "Beta") - down(singleControl, "Beta")

	if shift < -0.01 || shift >= 20 {
		t.Errorf("single snap shift = %v, want in [0,20)", shift)
	}

	// No creator, no snap value, contain, and malformed forms all
	// keep the control text geometry.
	for _, rules := range []string{
		base + ".g{line-grid:create;font-size:12pt;line-height:20pt}",
		base + ".g{line-grid:create;line-snap:contain;font-size:12pt;line-height:20pt}",
		base + ".g{line-grid:20px;line-snap:baseline;font-size:12pt;line-height:20pt}",
		base + ".g{line-grid:create;line-snap:grid;font-size:12pt;line-height:20pt}",
		base + ".g{line-snap:baseline;font-size:12pt;line-height:20pt}",
	} {
		changed := printBoxOps(t, rules, `<div class="g">`+paras+`</div>`, false)
		if !reflect.DeepEqual(changed.Texts, control.Texts) {
			t.Errorf("%q moved text:\n got %+v\nwant %+v", rules, changed.Texts, control.Texts)
		}
	}
}
