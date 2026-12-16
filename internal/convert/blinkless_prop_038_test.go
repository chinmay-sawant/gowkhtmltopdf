package convert

import "testing"

// Row 479 of prop-038: position-visibility: anchor-visible paints the target
// while its anchor shares the visible page, and hides the target when the
// anchor moves off that page. A forced break moves the anchor to page 2 while
// the absolutely positioned target stays anchored to the page 1 box.
func TestProp038PositionVisibilityAnchorVisibleOffPage(t *testing.T) {
	t.Parallel()

	const target = "#t{position:absolute;top:0pt;left:0pt;width:30pt;height:20pt;" +
		"background:red;position-anchor:--a;position-area:bottom;position-visibility:"

	const anchorSamePage = "#a{anchor-name:--a;width:40pt;height:30pt;background:blue}"

	const anchorNextPage = "#a{anchor-name:--a;width:40pt;height:30pt;background:blue;" +
		"page-break-before:always}"

	const body = `<div id="cb"><div id="t"></div></div><div id="a"></div>`

	visible := anchorTargetRunPages(t, anchorSamePage+target+"anchor-visible}", body, 1)
	if len(visible) != 1 {
		t.Fatalf("anchor-visible with anchor on the same page: red fills %v, want one", visible)
	}

	hidden := anchorTargetRunPages(t, anchorNextPage+target+"anchor-visible}", body, 2)
	if len(hidden) != 0 {
		t.Fatalf("anchor-visible with anchor off page: red fills %v, want none", hidden)
	}

	always := anchorTargetRunPages(t, anchorNextPage+target+"always}", body, 2)
	if len(always) != 1 {
		t.Fatalf("position-visibility:always control: red fills %v, want one", always)
	}
}
