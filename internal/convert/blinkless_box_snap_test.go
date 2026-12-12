package convert

import (
	"math"
	"reflect"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const boxSnapCenter = "center"

// 102.7.1 box-snap bounded consumer in internal/layout/
// box_snap_apply.go, hooked into layoutBlockChild after the
// line-snap hook. The property comes from css-line-grid-1 section
// 3.2: a block box shifts down to the baseline grid its direct
// parent creates with line-grid:create. Here the creator parent is
// 12pt/20pt, so the pitch is 20pt, and the snapped child is the
// 18pt/24pt red paragraph Beta. PDF text runs sit in page space
// with the origin at bottom-left, so distances from the page top
// grow downward, toward block-end in layout space.
func boxSnapFillTop(t *testing.T, ops *pdf.PageOps) float64 {
	t.Helper()

	return stepTopDown(ops, stepFill(t, ops, stepRed()))
}

func boxSnapTextDown(t *testing.T, ops *pdf.PageOps, text string) float64 {
	t.Helper()

	return ops.MediaBoxes[0][3] - baselineRun(t, ops, text).Y
}

func boxSnapMod20(v float64) float64 {
	m := math.Mod(v, 20)
	if m < 0 {
		m += 20
	}

	return m
}

func TestPrintBoxSnapGridShift(t *testing.T) {
	t.Parallel()

	const base = "p{margin:0}.b{font-size:18pt;line-height:24pt;background:red}.a{font-size:10pt;line-height:12pt}"

	const creator = ".g{line-grid:create;font-size:12pt;line-height:20pt}"

	const single = `<div class="g"><p class="b">Beta</p></div>`

	const pair = `<div class="g"><p class="b">Beta</p><p class="a">Alpha</p></div>`

	control := printBoxOps(t, base+creator, single, true)
	controlTop := boxSnapFillTop(t, control)
	controlBase := boxSnapTextDown(t, control, "Beta")
	controlFill := stepFill(t, control, stepRed())

	t.Logf("control fillTopDown=%v fillH=%v betaBaseDown=%v betaPdfY=%v",
		controlTop, controlFill.H, controlBase, baselineRun(t, control, "Beta").Y)

	anchors := map[string]float64{}

	for _, value := range []string{"block-start", "block-end", boxSnapCenter, "baseline", "last-baseline"} {
		ops := printBoxOps(t, base+creator+".b{box-snap:"+value+"}", single, true)
		fill := stepFill(t, ops, stepRed())
		top := boxSnapFillTop(t, ops)
		baseDown := boxSnapTextDown(t, ops, "Beta")
		shift := top - controlTop

		anchor := boxSnapAnchorFor(value, top, fill.H, baseDown)

		anchors[value] = anchor

		t.Logf("box-snap:%s shift=%v fillTopDown=%v fillH=%v betaBaseDown=%v betaPdfY=%v anchorDown=%v anchorMod20=%v",
			value, shift, top, fill.H, baseDown, baselineRun(t, ops, "Beta").Y, anchor, boxSnapMod20(anchor))

		if shift < -0.01 || shift >= 20 {
			t.Errorf("box-snap:%s shift = %v, want downward shift in [0,20)", value, shift)
		}

		// Center snaps the border-box middle (top plus 12pt here)
		// to the midpoint between the text-over and text-under
		// lines of one grid cycle, not to a grid baseline, so its
		// anchor modulo differs from the other four values. With
		// the repo default font at 12pt/20pt that midpoint lands
		// the box top exactly 18pt down.
		if value == boxSnapCenter && math.Abs(shift-18) > 0.01 {
			t.Errorf("box-snap:center shift = %v, want 18", shift)
		}
	}

	// block-start, block-end, baseline and last-baseline all land
	// their anchor on the same grid line set, so their anchor
	// positions agree modulo the 20pt pitch. Beta is one line, so
	// its first and last baselines coincide.
	ref := boxSnapMod20(anchors["block-start"])

	for _, value := range []string{"block-end", "baseline", "last-baseline"} {
		if d := math.Abs(boxSnapMod20(anchors[value]) - ref); d > 0.01 && d < 19.99 {
			t.Errorf("box-snap:%s anchor mod20 = %v, want %v (all grid anchors share one line set)",
				value, boxSnapMod20(anchors[value]), ref)
		}
	}

	boxSnapCheckPairShift(t, base, creator, pair)
}

// boxSnapAnchorFor returns the snap anchor position for one
// box-snap value: edge, center, or text baseline.
func boxSnapAnchorFor(value string, top, fillH, baseDown float64) float64 {
	switch value {
	case "block-start":
		return top
	case "block-end":
		return top + fillH
	case boxSnapCenter:
		return top + fillH/2
	default:
		return baseDown
	}
}

// boxSnapCheckPairShift pins the following sibling moving by the
// same shift as the snapped box under block-start.
func boxSnapCheckPairShift(t *testing.T, base, creator, pair string) {
	t.Helper()

	// The following sibling lays out after the shifted box
	// (css-line-grid-1 section 3), so Alpha moves by the same
	// shift as Beta under block-start.
	pairControl := printBoxOps(t, base+creator, pair, true)
	pairSnapped := printBoxOps(t, base+creator+".b{box-snap:block-start}", pair, true)
	betaShift := boxSnapFillTop(t, pairSnapped) - boxSnapFillTop(t, pairControl)
	alphaShift := boxSnapTextDown(t, pairSnapped, "Alpha") - boxSnapTextDown(t, pairControl, "Alpha")

	t.Logf("pair block-start betaShift=%v alphaShift=%v alphaDownControl=%v alphaDownSnapped=%v",
		betaShift, alphaShift,
		boxSnapTextDown(t, pairControl, "Alpha"), boxSnapTextDown(t, pairSnapped, "Alpha"))

	if betaShift <= 0.01 {
		t.Errorf("pair block-start shift = %v, want a positive snap shift", betaShift)
	}

	if math.Abs(alphaShift-betaShift) > 0.01 {
		t.Errorf("following sibling shift = %v, want the Beta shift %v", alphaShift, betaShift)
	}
}

func TestPrintBoxSnapBounds(t *testing.T) {
	t.Parallel()

	const base = "p{margin:0}.b{font-size:18pt;line-height:24pt;background:red}"

	const creator = ".g{line-grid:create;font-size:12pt;line-height:20pt}"

	const body = `<div class="g"><p class="b">Beta</p></div>`

	control := printBoxOps(t, base+creator, body, true)

	// none, a malformed value alone, no creator parent, and a
	// definite-height parent without a creator all keep the
	// control geometry exactly. Container height alone creates
	// no grid in css-line-grid-1, so the 200pt case must not move.
	for _, rules := range []string{
		base + creator + ".b{box-snap:none}",
		base + creator + ".b{box-snap:bogus}",
		base + ".b{box-snap:block-start}",
		base + ".g{height:200pt}.b{box-snap:block-start}",
		base + ".g{line-grid:20px;font-size:12pt;line-height:20pt}.b{box-snap:block-start}",
	} {
		changed := printBoxOps(t, rules, body, true)
		if !reflect.DeepEqual(changed.Texts, control.Texts) || !reflect.DeepEqual(changed.Fills, control.Fills) {
			t.Errorf("%q moved geometry:\n got texts %+v fills %+v\nwant texts %+v fills %+v",
				rules, changed.Texts, changed.Fills, control.Texts, control.Fills)
		}
	}

	// A malformed later declaration keeps the earlier valid one,
	// so this matches the plain block-start snap from the grid
	// test, expressed here against its own control: it must move.
	valid := printBoxOps(t, base+creator+".b{box-snap:block-start}", body, true)
	kept := printBoxOps(t, base+creator+".b{box-snap:block-start;box-snap:bogus}", body, true)

	if !reflect.DeepEqual(kept.Texts, valid.Texts) || !reflect.DeepEqual(kept.Fills, valid.Fills) {
		t.Errorf("malformed later box-snap displaced the valid one:\n got texts %+v fills %+v\nwant texts %+v fills %+v",
			kept.Texts, kept.Fills, valid.Texts, valid.Fills)
	}

	if reflect.DeepEqual(kept.Texts, control.Texts) {
		t.Errorf("valid-then-malformed box-snap kept control geometry, want the block-start snap %+v", control.Texts)
	}

	// An empty snapped box does not move the following text.
	const emptyBody = `<div class="g"><p class="b e"></p><p class="b">Beta</p></div>`

	const emptyBase = base + ".e{height:0pt}"

	emptyControl := printBoxOps(t, emptyBase+creator, emptyBody, true)
	emptySnapped := printBoxOps(t, emptyBase+creator+".e{box-snap:block-start}", emptyBody, true)

	if !reflect.DeepEqual(emptySnapped.Texts, emptyControl.Texts) {
		t.Errorf("empty box-snap moved following text:\n got %+v\nwant %+v", emptySnapped.Texts, emptyControl.Texts)
	}
}
