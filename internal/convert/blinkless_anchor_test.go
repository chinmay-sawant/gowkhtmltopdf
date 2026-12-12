package convert

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Anchor placement geometry. Tests reuse posOps from blinkless_position_test.go:
// #cb is position:relative with margin 20pt top / 10pt left, 200x100 content
// and 5pt padding, so its padding box (the containing block) spans
// x 10..220, top 20..130 and flow content starts at x 15, top 25. A4 is
// 841.89pt tall. Anchors are blue, targets are red.
const (
	anchorRules = "#a{anchor-name:--a;width:40pt;height:30pt;background:blue}"
	anchorBody  = `<div id="cb"><div id="a"></div><div id="t"></div></div>`
)

func anchorRed() [3]float64 { return [3]float64{1, 0, 0} }

// anchorRect builds the expected fill for a box at page x, top (down from
// page top) with the given size and color.
func anchorRect(x, top float64, color [3]float64) pdf.FillRect {
	const w, h = 30.0, 20.0

	return pdf.FillRect{X: x, Y: posPageH - top - h, W: w, H: h, Color: color}
}

func anchorFillsOf(ops *pdf.PageOps, color [3]float64) []pdf.FillRect {
	var out []pdf.FillRect

	for _, fill := range ops.Fills {
		if fill.Color == color {
			out = append(out, fill)
		}
	}

	return out
}

func anchorTargetRule(extra string) string {
	return "#t{position:absolute;width:30pt;height:20pt;background:red;" + extra + "}"
}

func anchorBigRule(extra string) string {
	return "#t{position:absolute;width:200pt;height:100pt;background:red;" + extra + "}"
}

// anchorTargetRun renders body with rules and returns the red fills.
func anchorTargetRun(t *testing.T, rules, body string) []pdf.FillRect {
	t.Helper()

	ops := posOps(t, rules, body, 1)

	return anchorFillsOf(ops, anchorRed())
}

func checkAnchorRect(t *testing.T, name string, got []pdf.FillRect, want pdf.FillRect) {
	t.Helper()

	if len(got) != 1 {
		t.Fatalf("%s: red fills %v, want one %+v", name, got, want)
	}

	if !samePosFill(got[0], want) {
		t.Errorf("%s: got %+v, want %+v", name, got[0], want)
	}
}

func TestPrintAnchorPlacementBasic(t *testing.T) {
	t.Parallel()

	// The anchor sits in flow at x 15, top 25, 40x30. A bottom area with
	// auto insets centers the 30pt target on the anchor: x = 15+(40-30)/2
	// = 20, top = 25+30 = 55.

	control := anchorTargetRun(t, anchorRules+anchorTargetRule(";top:0pt;left:0pt"), anchorBody)
	checkAnchorRect(t, "control", control, anchorRect(10, 20, anchorRed()))

	placed := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--a;position-area:bottom"), anchorBody)
	checkAnchorRect(t, "102.1.3 position-anchor + 102.1.4 bottom", placed, anchorRect(20, 55, anchorRed()))

	if samePosFill(placed[0], control[0]) {
		t.Errorf("anchored placement did not move the box: %+v", placed[0])
	}

	// position-anchor:auto binds the single in-scope anchor.
	auto := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:auto;position-area:bottom"), anchorBody)
	checkAnchorRect(t, "auto single anchor", auto, anchorRect(20, 55, anchorRed()))

	// Center area overlaps the anchor center: x 20, top 25+(30-20)/2 = 30.
	center := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--a;position-area:center"), anchorBody)
	checkAnchorRect(t, "center", center, anchorRect(20, 30, anchorRed()))

	// Right area: x = anchor right edge 55; y centered on anchor = 30.
	right := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--a;position-area:right"), anchorBody)
	checkAnchorRect(t, "right", right, anchorRect(55, 30, anchorRed()))

	// A second name on the same anchor resolves through that name.
	multi := anchorTargetRun(t,
		"#a{anchor-name:--a,--b;width:40pt;height:30pt;background:blue}"+anchorTargetRule(";position-anchor:--b;position-"+
			"area:bottom"),
		anchorBody)
	checkAnchorRect(t, "second anchor-name", multi, anchorRect(20, 55, anchorRed()))
}

func TestPrintAnchorPlacementScopes(t *testing.T) {
	t.Parallel()

	// Two scopes each hold a --x anchor. s1 anchor: top 25. s2 flows after
	// s1 (30pt), so its anchor sits at top 55. Each target must bind its
	// own scope: bottom placements at top 55 and top 85, x 20. Without
	// scope filtering both would take the last anchor (s2) and land at 85.
	const rules = ".sc{anchor-scope:--x}" +
		".a{anchor-name:--x;width:40pt;height:30pt;background:blue}" +
		".t{position:absolute;position-anchor:--x;position-area:bottom;width:30pt;height:20pt;background:red}"

	const body = `<div id="cb"><div class="sc"><div class="a"></div><div class="t"></div></div>` +
		`<div class="sc"><div class="a"></div><div class="t"></div></div></div>`

	got := anchorTargetRun(t, rules, body)
	if len(got) != 2 {
		t.Fatalf("scoped targets: red fills %v", got)
	}

	want1 := anchorRect(20, 55, anchorRed())
	want2 := anchorRect(20, 85, anchorRed())

	found1, found2 := false, false

	for _, fill := range got {
		found1 = found1 || samePosFill(fill, want1)
		found2 = found2 || samePosFill(fill, want2)
	}

	if !found1 || !found2 {
		t.Errorf("scoped targets %v, want rects %+v and %+v", got, want1, want2)
	}

	// An anchor inside a scoped wrapper is invisible to a target outside
	// it: the target keeps its offset position (x 10, top 20).
	outsideRules := "#sc{anchor-scope:--a}" + anchorRules +
		"#t{position:absolute;top:0pt;left:0pt;position-anchor:--a;position-area:bottom;width:30pt;height:20pt;background" +
		":red}"

	const outsideBody = `<div id="cb"><div id="sc"><div id="a"></div></div><div id="t"></div></div>`

	outside := anchorTargetRun(t, outsideRules, outsideBody)
	checkAnchorRect(t, "target outside scope", outside, anchorRect(10, 20, anchorRed()))
}

func TestPrintAnchorPlacementFallbackAtEdge(t *testing.T) {
	t.Parallel()

	// Anchor top 25, target 20 tall: a top area would put the target at
	// top 5, above the containing block top (20), so its region cannot
	// fit it. The bottom fallback lands at top 55.

	base := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--a;position-area:top"), anchorBody)
	checkAnchorRect(t, "102.1.5 base kept when no fallback fits", base, anchorRect(20, 20, anchorRed()))

	fallback := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--a;position-area:top;position-try-f"+
		"allbacks:bottom"), anchorBody)
	checkAnchorRect(t, "102.1.6 bottom fallback", fallback, anchorRect(20, 55, anchorRed()))

	if samePosFill(fallback[0], base[0]) {
		t.Errorf("fallback did not change the rectangle: %+v", fallback[0])
	}

	// The flip-block tactic flips the base top area to bottom.
	tactic := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--a;position-area:top;position-try-fal"+
		"lbacks:flip-block"), anchorBody)
	checkAnchorRect(t, "flip-block tactic", tactic, anchorRect(20, 55, anchorRed()))
}

func TestPrintAnchorPlacementTryOrder(t *testing.T) {
	t.Parallel()

	// Anchor with margin-top 40pt: flow top 65, x 15, 40x30 (y 65..95).
	// Base left cannot fit (region x 10..15). Fallbacks right and bottom
	// both fit: right = x 55, top 70 (centered); bottom = x 20, top 95.
	// Region widths: bottom spans the full CB (210), right spans 165.
	// most-width therefore picks bottom even when right is listed first,
	// while normal order picks the first fitting fallback.
	const rules = "#a{anchor-name:--a;width:40pt;height:30pt;background:blue;margin-top:40pt}"

	normal := anchorTargetRun(t, rules+anchorTargetRule(";position-anchor:--a;position-area:left;position-try-fallback"+
		"s:right,bottom"), anchorBody)
	checkAnchorRect(t, "normal order picks right", normal, anchorRect(55, 70, anchorRed()))

	mostWidth := anchorTargetRun(t, rules+anchorTargetRule(";position-anchor:--a;position-area:left;position-try-fallb"+
		"acks:right,bottom;position-try-order:most-width"), anchorBody)
	checkAnchorRect(t, "102.1.7 most-width picks bottom", mostWidth, anchorRect(20, 95, anchorRed()))

	// The position-try shorthand carries order plus fallbacks.
	shorthand := anchorTargetRun(t, rules+anchorTargetRule(";position-anchor:--a;position-area:left;position-try:most-"+
		"width right,bottom"), anchorBody)
	checkAnchorRect(t, "102.1.5 shorthand", shorthand, anchorRect(20, 95, anchorRed()))

	if samePosFill(normal[0], mostWidth[0]) {
		t.Errorf("try order did not change selection: %+v", normal[0])
	}
}

func TestPrintAnchorPlacementVisibility(t *testing.T) {
	t.Parallel()

	// anchor-valid with a missing anchor hides the box entirely.
	hidden := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--missing;position-area:bottom;positio"+
		"n-visibility:anchor-valid"), anchorBody)

	if len(hidden) != 0 {
		t.Errorf("anchor-valid missing anchor: red fills %v, want none", hidden)
	}

	// The same box without position-visibility paints at its offsets.
	painted := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--missing;position-area:bottom;top:0p"+
		"t;left:0pt"), anchorBody)
	checkAnchorRect(t, "missing anchor paints without visibility", painted, anchorRect(10, 20, anchorRed()))

	// anchor-valid with a present anchor paints at the anchored rect.
	valid := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--a;position-area:bottom;position-visib"+
		"ility:anchor-valid"), anchorBody)
	checkAnchorRect(t, "anchor-valid present", valid, anchorRect(20, 55, anchorRed()))

	// no-overflow: a 200x100 target fits neither the bottom region
	// (75 tall) nor the right region (165 wide), so it is hidden; without
	// the keyword the clamped base candidate paints.

	overflowHidden := anchorTargetRun(t, anchorRules+anchorBigRule(";position-anchor:--a;position-area:bottom;position"+
		"-try-fallbacks:right;position-visibility:no-overflow"), anchorBody)

	if len(overflowHidden) != 0 {
		t.Errorf("no-overflow: red fills %v, want none", overflowHidden)
	}

	overflowBase := anchorTargetRun(t, anchorRules+anchorBigRule(";position-anchor:--a;position-area:bottom;position-t"+
		"ry-fallbacks:right"), anchorBody)

	if len(overflowBase) != 1 || overflowBase[0].W != 200 || overflowBase[0].H != 100 {
		t.Errorf("no-overflow control should paint the base: %v", overflowBase)
	}
}

func TestPrintAnchorPlacementMalformedAndCyclic(t *testing.T) {
	t.Parallel()

	// A malformed later position-area keeps the earlier valid value.
	malformedArea := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--a;position-area:bottom;positi"+
		"on-area:bogusarea"), anchorBody)
	checkAnchorRect(t, "malformed area keeps winner", malformedArea, anchorRect(20, 55, anchorRed()))

	// A malformed later position-anchor keeps the earlier name.
	malformedAnchor2 := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--a;position-anchor:--a --b;"+
		"position-area:bottom"), anchorBody)
	checkAnchorRect(t, "malformed anchor keeps winner", malformedAnchor2, anchorRect(20, 55, anchorRed()))

	// A malformed later anchor-name keeps the earlier name.
	malformedName := anchorTargetRun(t,
		"#a{anchor-name:--a;anchor-name:notdashed;width:40pt;height:30pt;background:blue}"+anchorTargetRule(";position-an"+
			"chor:--a;position-area:bottom"),
		anchorBody)
	checkAnchorRect(t, "malformed anchor-name keeps winner", malformedName, anchorRect(20, 55, anchorRed()))

	// One malformed fallback entry invalidates the whole declaration, so
	// the base top placement (clamped to top 20) stands.
	badFallback := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--a;position-area:top;position-tr"+
		"y-fallbacks:bottom,bogus-entry"), anchorBody)
	checkAnchorRect(t, "malformed fallback entry drops declaration", badFallback, anchorRect(20, 20, anchorRed()))

	// An unknown @position-try ident is skipped (no local rule store);
	// the base placement stands and conversion terminates.
	unknownIdent := anchorTargetRun(t, anchorRules+anchorTargetRule(";position-anchor:--a;position-area:top;position-t"+
		"ry-fallbacks:--loop"), anchorBody)
	checkAnchorRect(t, "unknown try ident skipped", unknownIdent, anchorRect(20, 20, anchorRed()))

	// Self-anchoring never resolves to the box itself: offsets stand.
	selfBody := `<div id="cb"><div id="t"></div></div>`
	self := anchorTargetRun(t,
		"#t{anchor-name:--s;position-anchor:--s;position-area:bottom;position:absolute;top:0pt;left:0pt;width:30pt;height"+
			":20pt;background:red}",
		selfBody)
	checkAnchorRect(t, "self anchor terminates at offsets", self, anchorRect(10, 20, anchorRed()))
}

func TestPrintAnchorPlacementChainTerminates(t *testing.T) {
	t.Parallel()

	// A anchors B below it; B (moved) anchors C below it. Walk order is
	// document order, so C resolves against B after B moved. Both targets
	// set left:0, so the horizontal axis keeps the offset position x 10:
	// A top 25 h30 -> B top 55; B h20 -> C top 75.
	const rules = "#a{anchor-name:--a;width:40pt;height:30pt;background:blue}" +
		"#b{anchor-name:--b;position:absolute;top:0pt;left:0pt;position-anchor:--a;position-area:bottom;width:30pt;height" +
		":20pt;background:red}" +
		"#c{position:absolute;top:0pt;left:0pt;position-anchor:--b;position-area:bottom;width:30pt;height:20pt;background" +
		":red}"

	const body = `<div id="cb"><div id="a"></div><div id="b"></div><div id="c"></div></div>`

	got := anchorTargetRun(t, rules, body)
	if len(got) != 2 {
		t.Fatalf("chain: red fills %v", got)
	}

	wantB := anchorRect(10, 55, anchorRed())
	wantC := anchorRect(10, 75, anchorRed())

	foundB, foundC := false, false

	for _, fill := range got {
		foundB = foundB || samePosFill(fill, wantB)
		foundC = foundC || samePosFill(fill, wantC)
	}

	if !foundB || !foundC {
		t.Errorf("chain: got %v, want %+v and %+v", got, wantB, wantC)
	}

	// Sanity: both rects are inside the page and distinct.
	if math.Abs(got[0].Y-got[1].Y) < 0.01 {
		t.Errorf("chain boxes overlap: %v", got)
	}
}
