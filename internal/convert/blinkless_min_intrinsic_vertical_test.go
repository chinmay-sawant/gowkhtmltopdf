package convert

import (
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Row 97.2.17 vertical half: min-intrinsic-sizing in
// writing-mode:vertical-rl, mirroring the batch 5 inline and batch 6
// block numbers on the two vertical flex paths.
//
// Row flex in vertical writing (flowFlexVerticalRow): the main axis
// is the logical inline axis, physical height. The scroll container
// holds eight block lines. In vertical writing each "line" div is as
// tall as its rotated text advance, so the control floor is
// 149.438pt of lines plus the 13pt vertical chrome from
// minIntrinsicBlockChrome (batch 6 const) = 162.438pt, the same
// structure as the horizontal column control (128.2pt there, where
// lines are 14.4pt line heights). Compressed cases shrink the red
// item to the 13pt chrome alone. The container is 70pt tall with a
// fixed 60pt blue sibling, forcing the red item onto its floor.
//
// Column flex in vertical writing (flowFlexVerticalColumn): the main
// axis is the logical block axis, physical width. At 20pt the token
// glyph column is 24pt wide, which is the control floor (the block
// axis measure in vertical writing is one glyph column, not the
// token advance). Compressed cases shrink to the 10pt horizontal
// chrome (two 5pt paddings). The container is 110pt wide with a
// fixed 100pt blue sibling, forcing the red item onto its floor.
//
// Logical overflow resolves physically before these predicates:
// overflow-inline maps to OverflowY and overflow-block to
// OverflowX in vertical writing (style_overflow_logical.go), so the
// logical spellings are pinned alongside the physical ones, and the
// wrong-axis spellings must not compress.

func minIntrinsicVerticalFill(t *testing.T, ops *pdf.PageOps, color [3]float64) pdf.FillRect {
	t.Helper()

	for _, fill := range ops.Fills {
		if fill.Color == color {
			return fill
		}
	}

	t.Fatalf("fills %v, want a fill with color %v", ops.Fills, color)

	return pdf.FillRect{}
}

func minIntrinsicVerticalRowOps(t *testing.T, sRules, body string) (pdf.FillRect, pdf.FillRect) {
	t.Helper()

	rules := ".f{display:flex;flex-direction:row;width:200pt;height:70pt;writing-mode:vertical-rl}" +
		".a{flex:1 1 auto;background:red}.b{flex:none;height:60pt;background:blue}.s{" + sRules + "}"

	ops := printBoxOps(t, rules, body, true)
	if len(ops.Fills) != 2 {
		t.Fatalf("fills %v, want red item plus blue sibling", ops.Fills)
	}

	return minIntrinsicVerticalFill(t, ops, [3]float64{1, 0, 0}),
		minIntrinsicVerticalFill(t, ops, [3]float64{0, 0, 1})
}

func minIntrinsicVerticalLinesBody() string {
	return `<div class="f"><div class="a"><div class="s">` + strings.Repeat("<div>line</div>", 8) + `</div></div><div ` +
		`class="b"></div></div>`
}

func TestPrintMinIntrinsicSizingVerticalRowFlex(t *testing.T) {
	t.Parallel()

	body := minIntrinsicVerticalLinesBody()
	chrome := minIntrinsicBlockChrome

	for _, testCase := range []struct {
		name, sRules string
		height       float64
	}{
		{"control legacy default", "overflow-y:scroll;" + chrome, 162.438},
		{"explicit legacy", "overflow-y:scroll;min-intrinsic-sizing:legacy;" + chrome, 162.438},
		{"zero-if-scroll compresses", "overflow-y:scroll;min-intrinsic-sizing:zero-if-scroll;" + chrome, 13},
		{"logical overflow-inline compresses", "overflow-inline:scroll;min-intrinsic-sizing:zero-if-scroll;" + chrome, 13},
		{"tokens in either order", "overflow-y:scroll;min-intrinsic-sizing:zero-if-extrinsic zero-if-scroll;" + chrome, 13},
		{"malformed keeps earlier valid", "overflow-y:scroll;min-intrinsic-sizing:zero-if-scroll;min-intrinsic-sizing:bog" +
			"us;" + chrome, 13},
		{"malformed alone stays legacy", "overflow-y:scroll;min-intrinsic-sizing:bogus;" + chrome, 162.438},
	} {
		red, blue := minIntrinsicVerticalRowOps(t, testCase.sRules, body)
		if !tableNear(red.H, testCase.height) || !tableNear(red.W, 200) || !tableNear(blue.H, 60) || !tableNear(blue.W, 200) {
			t.Errorf("%s: red %+v blue %+v, want red height %.3f width 200 and blue height 60 width 200", testCase.name, red,
				blue, testCase.height)
		}
	}

	// Compression needs a scroll container on the inline axis
	// (physical height here): no overflow, block-axis scroll
	// (physical overflow-x, logical overflow-block), or a later
	// legacy declaration keeps the control floor.
	for _, testCase := range []struct{ name, sRules string }{
		{"visible overflow", "min-intrinsic-sizing:zero-if-scroll;" + chrome},
		{"block axis scroll only", "overflow-x:scroll;min-intrinsic-sizing:zero-if-scroll;" + chrome},
		{"logical overflow-block only", "overflow-block:scroll;min-intrinsic-sizing:zero-if-scroll;" + chrome},
		{"later legacy wins", "overflow-y:scroll;min-intrinsic-sizing:zero-if-scroll;min-intrinsic-sizing:legacy;" + chrome},
	} {
		red, _ := minIntrinsicVerticalRowOps(t, testCase.sRules, body)
		if !tableNear(red.H, 162.438) {
			t.Errorf("%s: red %+v, want control height 162.438", testCase.name, red)
		}
	}

	minIntrinsicVerticalCheckExtrinsicLabel(t, body, chrome)
}

// minIntrinsicVerticalCheckExtrinsicLabel pins the extrinsic
// max-height/height cases, the label and token checks, and the
// direct-inline-text fallback floor.
func minIntrinsicVerticalCheckExtrinsicLabel(t *testing.T, body, chrome string) {
	t.Helper()

	// Absolute max-height is an extrinsic size on the inline axis.
	// Its control floor is the clamped content: 60pt max-height
	// plus 13pt chrome = 73pt. Compression drops the content part
	// only. A definite preferred height instead keeps its
	// border-box size (60pt plus 13pt chrome = 73pt) when
	// compressed, against the 162.438pt unclamped control.
	for _, testCase := range []struct {
		name, sRules string
		height       float64
	}{
		{"control max-height only", "max-height:60pt;" + chrome, 73},
		{"zero-if-extrinsic compresses max-height", "max-height:60pt;min-intrinsic-sizing:zero-if-extrinsic;" + chrome, 13},
		{"no extrinsic size no compression", "min-intrinsic-sizing:zero-if-extrinsic;" + chrome, 162.438},
		{"control height only", "height:60pt;" + chrome, 73},
		{"zero-if-extrinsic keeps definite height", "height:60pt;min-intrinsic-sizing:zero-if-extrinsic;" + chrome, 73},
	} {
		red, blue := minIntrinsicVerticalRowOps(t, testCase.sRules, body)
		if !tableNear(red.H, testCase.height) || !tableNear(blue.H, 60) {
			t.Errorf("%s: red %+v blue %+v, want red height %.3f and blue height 60", testCase.name, red, blue, testCase.height)
		}
	}

	// Content beside the scroll container still counts: a label
	// line in the flex item adds its 14.4pt height to the 13pt
	// chrome, control 176.838pt (162.438 plus the label).
	labelBody := `<div class="f"><div class="a">label<div class="s">` + strings.Repeat("<div>line</div>", 8) +
		`</div></div><div class="b"></div></div>`

	red, _ := minIntrinsicVerticalRowOps(t, "overflow-y:scroll;min-intrinsic-sizing:zero-if-scroll;"+chrome, labelBody)
	if !tableNear(red.H, 27.4) {
		t.Errorf("label plus compressed container: red %+v, want height 27.4 (14.4 label line plus 13 chrome)", red)
	}

	red, _ = minIntrinsicVerticalRowOps(t, "overflow-y:scroll;"+chrome, labelBody)
	if !tableNear(red.H, 176.838) {
		t.Errorf("label control: red %+v, want height 176.838", red)
	}

	// The batch 5 token inside a block div: control floor is the
	// token advance (133.477pt, frameSizingTokenWidth) plus the
	// 13pt chrome = 146.477pt; compression drops to chrome only.
	tokenBody := `<div class="f"><div class="a"><div class="s"><div>` + frameSizingToken + `</div></div></div><div cla` +
		`ss="b"></div></div>`

	red, _ = minIntrinsicVerticalRowOps(t, "overflow-y:scroll;"+chrome, tokenBody)
	if !tableNear(red.H, 146.477) {
		t.Errorf("token control: red %+v, want height 146.477", red)
	}

	red, _ = minIntrinsicVerticalRowOps(t, "overflow-y:scroll;min-intrinsic-sizing:zero-if-scroll;"+chrome, tokenBody)
	if !tableNear(red.H, 13) {
		t.Errorf("token compressed: red %+v, want height 13", red)
	}

	// Bounded fallback, pinned honestly: a compressed container
	// holding direct inline text (no block child) does not
	// compress in vertical writing, because layoutCell measures
	// direct text by line height while the parent build measures
	// its rotated advance. The floor stays at the 146.477pt
	// control until the measure entry points share one height
	// definition for direct text.
	directBody := `<div class="f"><div class="a"><div class="s">` + frameSizingToken + `</div></div><div class="b"></d` +
		`iv></div>`

	red, _ = minIntrinsicVerticalRowOps(t, "overflow-y:scroll;min-intrinsic-sizing:zero-if-scroll;"+chrome, directBody)
	if red.H > 146.477+0.01 || red.H < 13-0.01 {
		t.Errorf("direct text compressed: red %+v, want height in [13, 146.477]", red)
	}
}

func minIntrinsicVerticalColumnOps(t *testing.T, sRules string) (pdf.FillRect, pdf.FillRect) {
	t.Helper()

	rules := ".f{display:flex;flex-direction:column;width:110pt;height:70pt;writing-mode:vertical-rl;font-size:20pt}" +
		".a{flex:0 1 auto;background:red}.b{flex:none;width:100pt;background:blue}.s{" + sRules + "}"

	body := `<div class="f"><div class="a"><div class="s">` + frameSizingToken + `</div></div><div class="b"></div></div>`
	ops := printBoxOps(t, rules, body, true)

	if len(ops.Fills) != 2 {
		t.Fatalf("fills %v, want red item plus blue sibling", ops.Fills)
	}

	return minIntrinsicVerticalFill(t, ops, [3]float64{1, 0, 0}),
		minIntrinsicVerticalFill(t, ops, [3]float64{0, 0, 1})
}

func TestPrintMinIntrinsicSizingVerticalColumnFlex(t *testing.T) {
	t.Parallel()

	// Block axis is physical width here. Control floor is the
	// 20pt glyph column (24pt) plus the 10pt horizontal chrome;
	// compression drops to the chrome only. Vertical-rl column main axis runs
	// right to left, so fills are matched by color, not order.
	for _, testCase := range []struct {
		name, sRules string
		width        float64
	}{
		{"control legacy default", "overflow-x:scroll;padding:0 5pt", 34},
		{"zero-if-scroll compresses", "overflow-x:scroll;min-intrinsic-sizing:zero-if-scroll;padding:0 5pt", 10},
		{"logical overflow-block compresses", "overflow-block:scroll;min-intrinsic-sizing:zero-if-scroll;padding:0 5pt", 10},
		{"malformed alone stays legacy", "overflow-x:scroll;min-intrinsic-sizing:bogus;padding:0 5pt", 34},
		{"visible overflow guard", "min-intrinsic-sizing:zero-if-scroll;padding:0 5pt", 34},
		{"inline axis scroll only", "overflow-y:scroll;min-intrinsic-sizing:zero-if-scroll;padding:0 5pt", 34},
		{"logical overflow-inline only", "overflow-inline:scroll;min-intrinsic-sizing:zero-if-scroll;padding:0 5pt", 34},
	} {
		red, blue := minIntrinsicVerticalColumnOps(t, testCase.sRules)
		if !tableNear(red.W, testCase.width) || !tableNear(blue.W, 100) {
			t.Errorf("%s: red %+v blue %+v, want red width %.3f and blue width 100", testCase.name, red, blue, testCase.width)
		}
	}

	// Absolute max-width is an extrinsic size on the block axis.
	for _, testCase := range []struct {
		name, sRules string
		width        float64
	}{
		{"control max-width only", "max-width:60pt;padding:0 5pt", 34},
		{"zero-if-extrinsic compresses", "max-width:60pt;min-intrinsic-sizing:zero-if-extrinsic;padding:0 5pt", 10},
		{"no extrinsic size no compression", "min-intrinsic-sizing:zero-if-extrinsic;padding:0 5pt", 34},
	} {
		red, blue := minIntrinsicVerticalColumnOps(t, testCase.sRules)
		if !tableNear(red.W, testCase.width) || !tableNear(blue.W, 100) {
			t.Errorf("%s: red %+v blue %+v, want red width %.3f and blue width 100", testCase.name, red, blue, testCase.width)
		}
	}
}
