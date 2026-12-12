package convert

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 102.7 wiring tests: continue, flow-from, flow-into,
// flow-tolerance, region-fragment, wrap-after, wrap-before, wrap-flow,
// wrap-inside and wrap-through gain layout consumers in
// internal/layout/flow_wrap_wire.go. box-snap and copy-into stay
// storage only, matching upstream, and the last test pins that.
//
// Text runs are in PDF page space (origin bottom-left), so a run on a
// later canvas line has a smaller Y. Band checks use background fills
// on the region boxes, whose FillRect Y/H span the same page space.

func flowWrapRun(t *testing.T, ops *pdf.PageOps, want string) pdf.TextRun {
	t.Helper()

	for _, run := range ops.Texts {
		if run.Text == want || strings.Contains(run.Text, want) {
			return run
		}
	}

	t.Fatalf("no text run containing %q in %+v", want, ops.Texts)

	return pdf.TextRun{} //nolint:exhaustruct // unreachable after Fatalf
}

func flowWrapFill(t *testing.T, ops *pdf.PageOps, r, g, b float64) pdf.FillRect {
	t.Helper()

	for _, fill := range ops.Fills {
		if math.Abs(fill.Color[0]-r) < 0.05 && math.Abs(fill.Color[1]-g) < 0.05 && math.Abs(fill.Color[2]-b) < 0.05 {
			return fill
		}
	}

	t.Fatalf("no fill near rgb(%g,%g,%g) in %+v", r, g, b, ops.Fills)

	return pdf.FillRect{} //nolint:exhaustruct // unreachable after Fatalf
}

func flowWrapInBand(run pdf.TextRun, fill pdf.FillRect) bool {
	return run.Y >= fill.Y-1 && run.Y <= fill.Y+fill.H+1
}

func flowWrapSameLine(a, b pdf.TextRun) bool {
	return math.Abs(a.Y-b.Y) < 2
}

// TestPrintFlowWrapContinueDiscard pins continue: discard and
// continue: collapse against a normal control (102.7.2). The box has a
// definite 12pt height at 12pt line-height, so the limit keeps one
// line and drops the rest instead of painting past the height.
func TestPrintFlowWrapContinueDiscard(t *testing.T) {
	t.Parallel()

	const rules = "p{margin:0}.c{width:120pt;height:12pt;font-size:12pt;line-height:12pt}"
	const body = `<div class="c">alpha beta gamma delta epsilon zeta eta theta iota kappa</div>`

	control := printBoxOps(t, rules, body, true)

	rows := map[float64]bool{}

	for _, run := range control.Texts {
		rows[math.Round(run.Y)] = true
	}

	if len(rows) < 3 {
		t.Fatalf("control paints %d rows, want overflow lines for a clamp probe: %+v", len(rows), control.Texts)
	}

	for _, value := range []string{"discard", "collapse"} {
		// discard honors height; collapse honors max-height only
		// (upstream continueHeightCap), so collapse gets max-height.
		variant := rules + ".c{continue:" + value + "}"

		if value == "collapse" {
			variant = rules + ".c{max-height:12pt;continue:collapse}"
		}

		changed := printBoxOps(t, variant, body, true)
		flowWrapRun(t, changed, "alpha")

		for _, word := range []string{"kappa", "theta"} {
			for _, run := range changed.Texts {
				if strings.Contains(run.Text, word) {
					t.Errorf("continue:%s kept %q run %+v, want lines past 12pt height dropped", value, word, run)
				}
			}
		}

		if len(changed.Texts) >= len(control.Texts) {
			t.Errorf("continue:%s paints %d runs, control paints %d, want fewer",
				value, len(changed.Texts), len(control.Texts))
		}
	}

	// Malformed and normal keep every line.
	for _, value := range []string{"normal", "bogus"} {
		changed := printBoxOps(t, rules+".c{continue:"+value+"}", body, true)
		flowWrapRun(t, changed, "kappa")
	}
}

// TestPrintFlowWrapBeforeAfterLine pins wrap-before: line and
// wrap-after: line (102.7.9, 102.7.8): the marked span leaves its
// line-mates behind or ahead on their own line.
func TestPrintFlowWrapBeforeAfterLine(t *testing.T) {
	t.Parallel()

	const rules = "p{margin:0;width:200pt;font-size:12pt;line-height:14pt}"

	t.Run("before", func(t *testing.T) {
		t.Parallel()

		const body = `<p>alpha <span>beta</span> gamma</p>`

		control := printBoxOps(t, rules, body, true)
		if !flowWrapSameLine(flowWrapRun(t, control, "alpha"), flowWrapRun(t, control, "beta")) {
			t.Fatalf("control beta off the alpha line: %+v", control.Texts)
		}

		changed := printBoxOps(t, rules, `<p>alpha <span style="wrap-before:line">beta</span> gamma</p>`, true)
		alpha := flowWrapRun(t, changed, "alpha")
		beta := flowWrapRun(t, changed, "beta")

		if flowWrapSameLine(alpha, beta) {
			t.Errorf("wrap-before:line kept beta on the first line: alpha %+v beta %+v", alpha, beta)
		}

		if math.Abs(beta.X-alpha.X) > 2 {
			t.Errorf("wrap-before:line beta x %g, want line start near alpha x %g", beta.X, alpha.X)
		}

		malformed := printBoxOps(t, rules, `<p>alpha <span style="wrap-before:bogus">beta</span> gamma</p>`, true)
		if !flowWrapSameLine(flowWrapRun(t, malformed, "alpha"), flowWrapRun(t, malformed, "beta")) {
			t.Errorf("wrap-before:bogus moved beta off the line: %+v", malformed.Texts)
		}
	})

	t.Run("after", func(t *testing.T) {
		t.Parallel()

		const body = `<p><span>alpha</span> beta gamma</p>`

		control := printBoxOps(t, rules, body, true)
		if !flowWrapSameLine(flowWrapRun(t, control, "alpha"), flowWrapRun(t, control, "beta")) {
			t.Fatalf("control beta off the alpha line: %+v", control.Texts)
		}

		changed := printBoxOps(t, rules, `<p><span style="wrap-after:line">alpha</span> beta gamma</p>`, true)

		if flowWrapSameLine(flowWrapRun(t, changed, "alpha"), flowWrapRun(t, changed, "beta")) {
			t.Errorf("wrap-after:line kept beta beside alpha: %+v", changed.Texts)
		}
	})
}

// TestPrintFlowWrapInsideAvoid pins wrap-inside: avoid (102.7.11): the
// span group fits the content width as one piece, so it moves whole
// to the next line instead of splitting across the remainder.
func TestPrintFlowWrapInsideAvoid(t *testing.T) {
	t.Parallel()

	const rules = "body{font-family:monospace;font-size:10pt;line-height:12pt;margin:0;width:200pt}p{margin:0}"
	body := `<p>aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa ` +
		`<span>cccccccccccc dddddddddddd eeee</span></p>`

	control := printBoxOps(t, rules, body, true)
	controlFirst := flowWrapRun(t, control, "cccccccccccc")
	controlLast := flowWrapRun(t, control, "eeee")

	if flowWrapSameLine(controlFirst, controlLast) {
		t.Fatalf("control span group already on one line, probe is vacuous: %+v", control.Texts)
	}

	changedBody := strings.Replace(body, "<span>", `<span style="wrap-inside:avoid">`, 1)
	changed := printBoxOps(t, rules, changedBody, true)

	if !flowWrapSameLine(flowWrapRun(t, changed, "cccccccccccc"), flowWrapRun(t, changed, "eeee")) {
		t.Errorf("wrap-inside:avoid split the group: %+v", changed.Texts)
	}
}

// TestPrintFlowWrapFlexBreaks pins wrap-before: flex and
// wrap-after: flex on flex items in a wrapping row container.
func TestPrintFlowWrapFlexBreaks(t *testing.T) {
	t.Parallel()

	const rules = ".f{display:flex;flex-wrap:wrap;width:200pt;font-size:12pt}.i{width:80pt}"
	const body = `<div class="f"><div class="i">alpha</div><div class="i">beta</div><div class="i">gamma</div></div>`

	control := printBoxOps(t, rules, body, true)

	if !flowWrapSameLine(flowWrapRun(t, control, "alpha"), flowWrapRun(t, control, "beta")) {
		t.Fatalf("control beta off the alpha flex line: %+v", control.Texts)
	}

	before := printBoxOps(t, rules,
		`<div class="f"><div class="i">alpha</div><div class="i" style="wrap-before:flex">beta</div><div class="i">gamma</div></div>`, true)

	if flowWrapSameLine(flowWrapRun(t, before, "alpha"), flowWrapRun(t, before, "beta")) {
		t.Errorf("wrap-before:flex kept beta on the first flex line: %+v", before.Texts)
	}

	after := printBoxOps(t, rules,
		`<div class="f"><div class="i" style="wrap-after:flex">alpha</div><div class="i">beta</div><div class="i">gamma</div></div>`, true)

	if flowWrapSameLine(flowWrapRun(t, after, "alpha"), flowWrapRun(t, after, "beta")) {
		t.Errorf("wrap-after:flex kept beta beside alpha: %+v", after.Texts)
	}
}

// TestPrintFlowWrapToleranceMasonry pins flow-tolerance (102.7.6) in
// row masonry packing. Item b is 60pt tall beside a 20pt-tall first
// item: infinite keeps b in the shortest (second) column at the top,
// while 0px slack skips that column because b would stick out past
// the neighboring column bottom by more than the slack.
func TestPrintFlowWrapToleranceMasonry(t *testing.T) {
	t.Parallel()

	const rules = ".g{display:grid;grid-template-rows:masonry;grid-template-columns:100pt 100pt;column-gap:10pt;width:210pt;font-size:12pt}"
	const body = `<div class="g"><div style="height:20pt">itema</div><div style="height:60pt">itemb</div></div>`

	infinite := printBoxOps(t, rules+".g{flow-tolerance:infinite}", body, true)
	itemA := flowWrapRun(t, infinite, "itema")
	itemB := flowWrapRun(t, infinite, "itemb")

	if itemB.X < itemA.X+50 {
		t.Errorf("flow-tolerance:infinite itemb x %g, want second column past itema x %g", itemB.X, itemA.X)
	}

	if !flowWrapSameLine(itemA, itemB) {
		t.Errorf("flow-tolerance:infinite itemb y %g, want top line at itema y %g", itemB.Y, itemA.Y)
	}

	zero := printBoxOps(t, rules+".g{flow-tolerance:0px}", body, true)
	zeroB := flowWrapRun(t, zero, "itemb")

	if zeroB.X > 100 {
		t.Errorf("flow-tolerance:0px itemb x %g, want first column under itema", zeroB.X)
	}

	if zeroB.Y >= itemA.Y-5 {
		t.Errorf("flow-tolerance:0px itemb y %g, want below itema y %g by its 20pt height", zeroB.Y, itemA.Y)
	}
}

// TestPrintFlowWrapFlowExclusion pins wrap-flow: both (102.7.10 internal
// id wrap-flow): a block box becomes an exclusion, later content keeps
// the same Y and its lines start after the box.
func TestPrintFlowWrapFlowExclusion(t *testing.T) {
	t.Parallel()

	const rules = ".w{width:200pt;font-size:12pt;line-height:14pt}.exc{width:60pt;height:30pt}"
	const body = `<div class="w"><div class="exc">EXC</div><p style="margin:0">alpha beta gamma delta epsilon zeta eta theta</p></div>`

	control := printBoxOps(t, rules, body, true)
	controlAlpha := flowWrapRun(t, control, "alpha")

	if controlAlpha.X > 10 {
		t.Fatalf("control alpha x %g beside the box, want full-width start", controlAlpha.X)
	}

	changed := printBoxOps(t, rules+".exc{wrap-flow:both}", body, true)
	exc := flowWrapRun(t, changed, "EXC")
	alpha := flowWrapRun(t, changed, "alpha")

	if !flowWrapSameLine(exc, alpha) {
		t.Errorf("wrap-flow:both alpha y %g, want the EXC line y %g: %+v", alpha.Y, exc.Y, changed.Texts)
	}

	if alpha.X < 50 {
		t.Errorf("wrap-flow:both alpha x %g, want lines starting after the 60pt box", alpha.X)
	}

	malformed := printBoxOps(t, rules+".exc{wrap-flow:bogus}", body, true)
	if !flowWrapSameLine(flowWrapRun(t, malformed, "EXC"), flowWrapRun(t, malformed, "alpha")) {
		// Control puts alpha below EXC; malformed must keep that.
		if flowWrapRun(t, malformed, "alpha").X > 10 {
			t.Errorf("wrap-flow:bogus changed alpha x: %+v", malformed.Texts)
		}
	}

	if flowWrapSameLine(flowWrapRun(t, malformed, "EXC"), flowWrapRun(t, malformed, "alpha")) {
		t.Errorf("wrap-flow:bogus pulled alpha beside EXC, want control geometry: %+v", malformed.Texts)
	}
}

// TestPrintFlowWrapThroughNone pins wrap-through: none (102.7.12): the
// marked block builds against a scratch float state, so a float
// outside it does not shorten its first line.
func TestPrintFlowWrapThroughNone(t *testing.T) {
	t.Parallel()

	const rules = ".w{width:200pt;font-size:12pt;line-height:14pt}.f{float:left;width:60pt;height:30pt}"
	const body = `<div class="w"><div class="f">FFLT</div><div>alpha beta gamma delta epsilon zeta</div></div>`

	control := printBoxOps(t, rules, body, true)

	if controlAlpha := flowWrapRun(t, control, "alpha"); controlAlpha.X < 50 {
		t.Fatalf("control alpha x %g, want shortened line beside the 60pt float", controlAlpha.X)
	}

	changedBody := strings.Replace(body, "<div>alpha", `<div style="wrap-through:none">alpha`, 1)
	changed := printBoxOps(t, rules, changedBody, true)

	if alpha := flowWrapRun(t, changed, "alpha"); alpha.X > 10 {
		t.Errorf("wrap-through:none alpha x %g, want full-width start through the float area", alpha.X)
	}
}

// TestPrintFlowWrapNamedFlowRegion pins flow-into plus flow-from
// (102.7.5, 102.7.4): the source content paints inside the region box
// past a 50pt spacer, and the source position stays empty.
func TestPrintFlowWrapNamedFlowRegion(t *testing.T) {
	t.Parallel()

	const rules = "p{margin:0;font-size:12pt;line-height:14pt}" +
		".sp{height:50pt}.reg{height:40pt;background:#a9c8f5}"
	const body = `<div class="src"><p>AlphaStory</p></div><div class="sp"></div><div class="reg">RegionOne</div>`

	control := printBoxOps(t, rules, body, true)
	controlRun := flowWrapRun(t, control, "AlphaStory")

	changed := printBoxOps(t, rules+".src{flow-into:story}.reg{flow-from:story}", body, true)
	changedRun := flowWrapRun(t, changed, "AlphaStory")
	band := flowWrapFill(t, changed, 0.663, 0.784, 0.961)

	if !flowWrapInBand(changedRun, band) {
		t.Errorf("flow-from region run y %g x %g outside region band %+v", changedRun.Y, changedRun.X, band)
	}

	if controlRun.Y-changedRun.Y < 30 {
		t.Errorf("named flow moved AlphaStory only %gpt, want past the 50pt spacer (control y %g, changed y %g)",
			controlRun.Y-changedRun.Y, controlRun.Y, changedRun.Y)
	}

	for _, run := range changed.Texts {
		if strings.Contains(run.Text, "RegionOne") {
			t.Errorf("raw region child RegionOne painted %+v, want it replaced by the flow content", run)
		}
	}
}

// TestPrintFlowWrapRegionFragmentBreak pins region-fragment
// (102.7.7) with the upstream fixture shape: a straddling paragraph
// carrying region-fragment: break moves whole into the second
// region, while the auto control splits across both regions.
func TestPrintFlowWrapRegionFragmentBreak(t *testing.T) {
	t.Parallel()

	const rules = "body{font-family:monospace;font-size:10pt;margin:0}" +
		"p{margin:0}#b{flow-from:article;height:24pt;width:200pt;background:#a9c8f5}" +
		"#c{flow-from:article;width:200pt;background:#f3b8b8}"
	words := "alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima " +
		"mike november oscar papa quebec romeo sierra tango uniform victor whiskey xray yankee zulu"
	body := `<div style="flow-into:article content"><p style="region-fragment:break">` + words + `</p></div>` +
		`<div id="b"></div><div class="sp" style="height:6pt"></div><div id="c"></div>`

	changed := printBoxOps(t, rules, body, true)
	bandB := flowWrapFill(t, changed, 0.663, 0.784, 0.961)
	bandC := flowWrapFill(t, changed, 0.953, 0.722, 0.722)

	alpha := flowWrapRun(t, changed, "alpha")

	if !flowWrapInBand(alpha, bandC) {
		t.Errorf("region-fragment:break alpha y %g outside second region band %+v (first band %+v)",
			alpha.Y, bandC, bandB)
	}

	if flowWrapInBand(alpha, bandB) {
		t.Errorf("region-fragment:break left alpha inside the first region band %+v", bandB)
	}

	zulu := flowWrapRun(t, changed, "zulu")

	if !flowWrapInBand(zulu, bandC) {
		t.Errorf("region-fragment:break zulu y %g outside second region band %+v", zulu.Y, bandC)
	}

	// Auto control: the same paragraph starts inside the first region
	// and continues into the second.
	autoBody := strings.Replace(body, "region-fragment:break", "region-fragment:auto", 1)
	auto := printBoxOps(t, rules, autoBody, true)
	autoB := flowWrapFill(t, auto, 0.663, 0.784, 0.961)
	autoC := flowWrapFill(t, auto, 0.953, 0.722, 0.722)
	autoAlpha := flowWrapRun(t, auto, "alpha")

	if !flowWrapInBand(autoAlpha, autoB) {
		t.Errorf("region-fragment:auto alpha y %g outside first region band %+v, want a split start",
			autoAlpha.Y, autoB)
	}

	if !flowWrapInBand(flowWrapRun(t, auto, "zulu"), autoC) {
		t.Errorf("region-fragment:auto zulu outside second region band %+v: %+v", autoC, auto.Texts)
	}

}

// TestPrintFlowWrapBoxSnapCopyIntoStorage pins 102.7.1 box-snap and
// 102.7.3 copy-into as storage only: a valid declaration paints the
// same text and fills as the control, matching upstream.
func TestPrintFlowWrapBoxSnapCopyIntoStorage(t *testing.T) {
	t.Parallel()

	const rules = ".b{width:120pt;font-size:12pt}p{margin:0}"
	const body = `<div class="b"><p>AlphaText</p></div>`

	control := printBoxOps(t, rules, body, true)
	changed := printBoxOps(t, rules+".b{box-snap:block-start;copy-into:title content}", body, true)

	if len(changed.Texts) != len(control.Texts) || len(changed.Fills) != len(control.Fills) {
		t.Fatalf("box-snap/copy-into changed op counts: texts %d vs %d, fills %d vs %d",
			len(changed.Texts), len(control.Texts), len(changed.Fills), len(changed.Fills))
	}

	for idx := range control.Texts {
		if changed.Texts[idx] != control.Texts[idx] {
			t.Errorf("run %d changed: got %+v, control %+v", idx, changed.Texts[idx], control.Texts[idx])
		}
	}
}
