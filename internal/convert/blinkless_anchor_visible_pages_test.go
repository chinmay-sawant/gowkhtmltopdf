package convert

import (
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// 102.1.8 true anchor-visible: the hide decision runs after pagination,
// so forced breaks, named pages and spacer overflow all count as page
// assignment. Geometry matches TestPrintPositionTailAnchorVisible: the
// anchor sits in flow at x 0 after #cb, so the bottom candidate centers
// at x 5 and clamps into the #cb padding box at x 10, top 110 (30x20).
// anchor-valid controls paint that clamped rect on page 1.
func TestPrintAnchorVisibleTruePages(t *testing.T) {
	t.Parallel()

	const target = "#t{position:absolute;top:0pt;left:0pt;width:30pt;height:20pt;background:red;position-anchor:--a;po" +
		"sition-area:bottom;position-visibility:"

	const anchorRule = "#a{anchor-name:--a;width:40pt;height:30pt;background:blue}"

	const cbBody = `<div id="cb"><div id="t"></div></div><div id="a"></div>`

	wantPainted := anchorRect(10, 110, anchorRed())

	// Forced break: page-break-before pushes the anchor to page 2 while
	// the target clamps onto page 1. Nominal bands share page 1, so the
	// batch 6 band check painted here; true assignment hides.
	const breakRule = "#a{anchor-name:--a;width:40pt;height:30pt;background:blue;page-break-before:always}"

	hidden := anchorTargetRunPages(t, breakRule+target+"anchor-visible}", cbBody, 2)
	if len(hidden) != 0 {
		t.Errorf("anchor-visible forced-break anchor: red fills %v, want none", hidden)
	}

	valid := anchorTargetRunPages(t, breakRule+target+"anchor-valid}", cbBody, 2)
	checkAnchorRect(t, "anchor-valid forced-break anchor paints clamped", valid, wantPainted)

	// Named page: page:chapter on the anchor sibling differs from the
	// auto name of #cb, so applyNamedPageBreaks forces the same break.
	const namedRule = "#a{anchor-name:--a;width:40pt;height:30pt;background:blue;page:chapter}"

	namedHidden := anchorTargetRunPages(t, namedRule+target+"anchor-visible}", cbBody, 2)
	if len(namedHidden) != 0 {
		t.Errorf("anchor-visible named-page anchor: red fills %v, want none", namedHidden)
	}

	namedValid := anchorTargetRunPages(t, namedRule+target+"anchor-valid}", cbBody, 2)
	checkAnchorRect(t, "anchor-valid named-page anchor paints clamped", namedValid, wantPainted)

	// Spacer case from batch 6 under true assignment: 860pt spacer puts
	// the anchor on page 2 (A4 content height 841.89pt), target page 1.
	const spacer = "#spacer{height:860pt}"

	spacerBody := `<div id="cb"><div id="t"></div></div><div id="spacer"></div><div id="a"></div>`

	spacerHidden := anchorTargetRunPages(t, anchorRule+spacer+target+"anchor-visible}", spacerBody, 2)
	if len(spacerHidden) != 0 {
		t.Errorf("anchor-visible spacer anchor: red fills %v, want none", spacerHidden)
	}

	spacerValid := anchorTargetRunPages(t, anchorRule+spacer+target+"anchor-valid}", spacerBody, 2)
	checkAnchorRect(t, "anchor-valid spacer anchor paints clamped", spacerValid, wantPainted)

	// Same-page control: no spacer, no break; anchor and target share
	// page 1, so the target paints.
	samePage := anchorTargetRunPages(t, anchorRule+target+"anchor-visible}", cbBody, 1)
	checkAnchorRect(t, "anchor-visible same page paints", samePage, wantPainted)

	// Malformed later visibility keeps the anchor-visible winner, here
	// against the forced-break geometry.
	badLate := anchorTargetRunPages(t, breakRule+target+"anchor-visible;position-visibility:bogus}", cbBody, 2)
	if len(badLate) != 0 {
		t.Errorf("malformed later visibility should keep anchor-visible: red fills %v", badLate)
	}
}

func anchorTargetRunPages(t *testing.T, rules, body string, pages int) []pdf.FillRect {
	t.Helper()

	ops := posOps(t, rules, body, pages)

	return anchorFillsOf(ops, anchorRed())
}
