package convert

import (
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const backgroundFixedSpacerBody = `<div style="height:210pt"></div><div class="t"></div>`

// Row 100.1.2 background-attachment: fixed. Bounded model implemented in
// internal/layout/background_fixed.go: the positioning area is the page
// content box, the layer paints only on pages where the element has a
// fragment, at the same page-relative anchor on each such page, clipped to
// the element fragment. These tests replace the expectations of the batch 6
// pinning test in blinkless_cascade_misc_test.go, whose geometry (element
// flush at a page top-left) cannot tell fixed from scroll. All cases use a
// 200pt square page with zero margins. PDF image boxes are page space with
// y up from the bottom, so a tile at page-local layout y (down from the
// content top) with height h reads back at PDF Y = 200 - y - h.

// bgFixedOps renders one page-200 document and reads its image boxes back.
func bgFixedOps(t *testing.T, css string, body string) *pdf.PageOps {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:200pt 200pt;margin:0}body{margin:0}` +
		css + `</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	ops, err := pdf.ParsePageOps(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	return ops
}

func wantFixedImage(t *testing.T, ops *pdf.PageOps, page int, x, y, w, h float64) {
	t.Helper()

	for _, img := range ops.Images {
		if img.Page == page && nearBg(img.X, x) && nearBg(img.Y, y) &&
			nearBg(img.W, w) && nearBg(img.H, h) {
			return
		}
	}

	t.Fatalf("no image page=%d at (%g,%g) %gx%g; images=%v", page, x, y, w, h, ops.Images)
}

func rejectFixedImage(t *testing.T, ops *pdf.PageOps, page int, x, y, w, h float64) {
	t.Helper()

	for _, img := range ops.Images {
		if img.Page == page && nearBg(img.X, x) && nearBg(img.Y, y) &&
			nearBg(img.W, w) && nearBg(img.H, h) {
			t.Fatalf("unexpected image page=%d at (%g,%g) %gx%g; images=%v", page, x, y, w, h, ops.Images)
		}
	}
}

func fixedTargetRule(t *testing.T, extra string) string {
	t.Helper()

	return `.t{width:80pt;height:40pt;background-image:` + bgLayerURL(t) +
		`;background-repeat:no-repeat;background-size:20pt 20pt;` + extra + `}`
}

// Element offset inside page 2: a 210pt spacer puts the box at page-local
// (10,10) on page index 1. Scroll anchors the 20pt tile at the box padding
// origin (10,10), reading back X10 Y170 20x20 on page 1 only. Fixed anchors
// at the page origin (0,0): the tile rect page-local (0,0) 20x20 clipped to
// the box (10,10) 80x40 leaves (10,10) 10x10, reading back X10 Y180 10x10
// on page 1 only. Nothing paints on page 0.
func TestPrintBackgroundAttachmentFixedPageTwoOffset(t *testing.T) {
	t.Parallel()

	body := backgroundFixedSpacerBody
	rule := func(attachment string) string {
		return `.t{margin-left:10pt}` + fixedTargetRule(t, "background-attachment:"+attachment)
	}

	scroll := bgFixedOps(t, rule("scroll"), body)
	local := bgFixedOps(t, rule("local"), body)
	fixed := bgFixedOps(t, rule("fixed"), body)

	if len(scroll.Images) != 1 {
		t.Fatalf("scroll images=%v, want the single page 2 tile", scroll.Images)
	}

	wantFixedImage(t, scroll, 1, 10, 170, 20, 20)

	if !slices.Equal(local.Images, scroll.Images) {
		t.Fatalf("local images=%v, want scroll images %v", local.Images, scroll.Images)
	}

	if len(fixed.Images) != 1 {
		t.Fatalf("fixed images=%v, want one clipped tile on page 2 only", fixed.Images)
	}

	wantFixedImage(t, fixed, 1, 10, 180, 10, 10)
	rejectFixedImage(t, fixed, 0, 10, 180, 10, 10)

	if slices.Equal(fixed.Images, scroll.Images) {
		t.Fatalf("fixed images equal scroll %v, want page-anchored clipping", fixed.Images)
	}
}

// Malformed after fixed keeps the earlier valid fixed: the bogus second
// declaration is rejected at the cascade gate, so the result equals the
// fixed control exactly and differs from scroll.
func TestPrintBackgroundAttachmentFixedMalformedKeepsFixed(t *testing.T) {
	t.Parallel()

	body := backgroundFixedSpacerBody
	base := `.t{margin-left:10pt}`

	fixed := bgFixedOps(t, base+fixedTargetRule(t, "background-attachment:fixed"), body)
	malformed := bgFixedOps(t, base+fixedTargetRule(t,
		"background-attachment:fixed;background-attachment:bogus"), body)

	scroll := bgFixedOps(t, base+fixedTargetRule(t, "background-attachment:scroll"), body)

	if !slices.Equal(malformed.Images, fixed.Images) {
		t.Fatalf("malformed-after-fixed images=%v, want fixed images %v",
			malformed.Images, fixed.Images)
	}

	if slices.Equal(malformed.Images, scroll.Images) {
		t.Fatalf("malformed-after-fixed fell back to scroll %v, want kept fixed", malformed.Images)
	}

	wantFixedImage(t, malformed, 1, 10, 180, 10, 10)
}

// Multi-page element (150x450 on 200pt pages, position 50% 50%, tile
// 20x20). Fixed resolves the position against the page: anchor page-local
// ((200-20)/2, (200-20)/2) = (90,90) on every fragment page, reading back
// X90 Y90 20x20 on pages 0 and 1 and nothing on page 2 (the fragment there
// is only 50pt tall and never reaches the tile). Scroll resolves against
// the element: anchor (65,215), one tile on page 1 at local (65,15), X65
// Y165.
func TestPrintBackgroundAttachmentFixedMultiPage(t *testing.T) {
	t.Parallel()

	rule := func(attachment string) string {
		return `.t{width:150pt;height:450pt;background-image:` + bgLayerURL(t) +
			`;background-repeat:no-repeat;background-size:20pt 20pt;` +
			`background-position:50% 50%;background-attachment:` + attachment + `}`
	}

	body := `<div class="t"></div>`

	fixed := bgFixedOps(t, rule("fixed"), body)
	scroll := bgFixedOps(t, rule("scroll"), body)

	if len(fixed.Images) != 2 {
		t.Fatalf("fixed images=%v, want identical page-relative tile on pages 0 and 1", fixed.Images)
	}

	wantFixedImage(t, fixed, 0, 90, 90, 20, 20)
	wantFixedImage(t, fixed, 1, 90, 90, 20, 20)
	rejectFixedImage(t, fixed, 2, 90, 90, 20, 20)

	if len(scroll.Images) != 1 {
		t.Fatalf("scroll images=%v, want the single element-anchored tile", scroll.Images)
	}

	wantFixedImage(t, scroll, 1, 65, 165, 20, 20)
}

// Percentages resolve against the page box. Same page 2 offset box, but
// background-size:50% 50% and default position. Fixed sizes the tile to
// 100x100 at the page origin, clipped to the 80x40 box: page 1, X0, local
// y10, Y150, 80x40. Scroll sizes to 50% of the 80x40 origin box: 40x20 at
// the box, page 1, X0, Y170.
func TestPrintBackgroundAttachmentFixedPercentSize(t *testing.T) {
	t.Parallel()

	body := backgroundFixedSpacerBody
	rule := func(attachment string) string {
		return `.t{width:80pt;height:40pt;background-image:` + bgLayerURL(t) +
			`;background-repeat:no-repeat;background-size:50% 50%;` +
			`background-attachment:` + attachment + `}`
	}

	fixed := bgFixedOps(t, rule("fixed"), body)
	scroll := bgFixedOps(t, rule("scroll"), body)

	wantFixedImage(t, fixed, 1, 0, 150, 80, 40)
	wantFixedImage(t, scroll, 1, 0, 170, 40, 20)

	if len(fixed.Images) != 1 || len(scroll.Images) != 1 {
		t.Fatalf("fixed=%v scroll=%v, want one image each", fixed.Images, scroll.Images)
	}
}

// Repeat tiling stays page-anchored per fragment page. Same 150x450 box at
// 50% 50% with repeat: fixed tiles step 20pt from the page anchor, so an
// interior tile sits at page-local (10,10) on page 1 (X10 Y170). Scroll
// tiles step from the element anchor (65,215) instead, so its page 1
// interior tiles sit at local X5 with tops on the 20pt grid from the page
// top (X5 Y180 for the first full row), a different phase.
func TestPrintBackgroundAttachmentFixedRepeatPhase(t *testing.T) {
	t.Parallel()

	rule := func(attachment string) string {
		return `.t{width:150pt;height:450pt;background-image:` + bgLayerURL(t) +
			`;background-repeat:repeat;background-size:20pt 20pt;` +
			`background-position:50% 50%;background-attachment:` + attachment + `}`
	}

	body := `<div class="t"></div>`

	fixed := bgFixedOps(t, rule("fixed"), body)
	scroll := bgFixedOps(t, rule("scroll"), body)

	wantFixedImage(t, fixed, 1, 10, 170, 20, 20)
	wantFixedImage(t, fixed, 0, 10, 170, 20, 20)
	rejectFixedImage(t, fixed, 1, 5, 180, 20, 20)

	wantFixedImage(t, scroll, 1, 5, 180, 20, 20)
	rejectFixedImage(t, scroll, 1, 10, 170, 20, 20)
}
