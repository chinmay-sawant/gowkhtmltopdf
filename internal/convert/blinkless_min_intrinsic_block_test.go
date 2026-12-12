package convert

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Row 97.2.17 remaining halves: block-axis compression through the
// column flex automatic minimum, and grid min-content tracks
// (including a compressed box inside a grid item).
//
// Block-axis numbers come from the column cases below. The scroll
// container holds eight block lines at the default 12pt text size:
// 8 x 14.4pt line height = 115.2pt, plus its 13pt of vertical chrome
// (4pt padding top, 6pt padding bottom, 2pt border top, 1pt border
// bottom) = 128.2pt, which is the flex item automatic minimum in
// every control case. Compressed cases shrink the red item to the
// 13pt chrome alone. The container is 70pt high with a fixed 60pt
// blue sibling, so the 10pt left over forces the red item onto its
// floor in both directions.
//
// Grid numbers use the same text metrics as the batch 5 token: the
// four short words in the plain grid cases measure 26.695pt each
// (the longest word, hence the min-content track) while the whole
// unwrapped line measures 114.088pt (the max-content track).

const minIntrinsicBlockChrome = "padding-top:4pt;padding-bottom:6pt;border-top:2pt solid #000;border-bottom:1pt sol" +
	"id #000"

func minIntrinsicColumnFlexOps(t *testing.T, sRules, body string) (pdf.FillRect, pdf.FillRect) {
	t.Helper()

	var red, blue pdf.FillRect

	rules := ".f{display:flex;flex-direction:column;width:200pt;height:70pt}" +
		".a{flex:1 1 auto;background:red}.b{flex:none;height:60pt;background:blue}.s{" + sRules + "}"

	ops := printBoxOps(t, rules, body, true)
	if len(ops.Fills) != 2 {
		t.Fatalf("fills %v, want red item plus blue sibling", ops.Fills)
	}

	red, blue = ops.Fills[0], ops.Fills[1]
	if red.Color != [3]float64{1, 0, 0} || blue.Color != [3]float64{0, 0, 1} {
		t.Fatalf("fills %v, want red then blue", ops.Fills)
	}

	return red, blue
}

func minIntrinsicColumnBody() string {
	return `<div class="f"><div class="a"><div class="s">` + strings.Repeat("<div>line</div>", 8) + `</div></div><div ` +
		`class="b"></div></div>`
}

func TestPrintMinIntrinsicSizingBlockAxisColumnFlex(t *testing.T) {
	t.Parallel()

	body := minIntrinsicColumnBody()

	for _, testCase := range []struct {
		name, sRules string
		height       float64
	}{
		{"control legacy default", "overflow-y:scroll;" + minIntrinsicBlockChrome, 128.2},
		{"explicit legacy", "overflow-y:scroll;min-intrinsic-sizing:legacy;" + minIntrinsicBlockChrome, 128.2},
		{"zero-if-scroll compresses", "overflow-y:scroll;min-intrinsic-sizing:zero-if-scroll;" + minIntrinsicBlockChrome, 13},
		{"tokens in either order", "overflow-y:scroll;min-intrinsic-sizing:zero-if-extrinsic zero-if-scroll;" +
			minIntrinsicBlockChrome, 13},
		{"malformed keeps earlier valid", "overflow-y:scroll;min-intrinsic-sizing:zero-if-scroll;min-intrinsic-sizing:bog" +
			"us;" + minIntrinsicBlockChrome, 13},
		{"malformed alone stays legacy", "overflow-y:scroll;min-intrinsic-sizing:bogus;" + minIntrinsicBlockChrome, 128.2},
	} {
		red, blue := minIntrinsicColumnFlexOps(t, testCase.sRules, body)
		if !tableNear(red.H, testCase.height) || !tableNear(red.W, 200) || !tableNear(blue.H, 60) || !tableNear(blue.W, 200) {
			t.Errorf("%s: red %+v blue %+v, want red height %.3f width 200 and blue height 60 width 200", testCase.name, red,
				blue, testCase.height)
		}
	}

	// Compression needs a scroll container in the block axis: no
	// overflow, or scroll only in the inline axis, keeps the tall
	// content floor even with zero-if-scroll declared.
	for _, testCase := range []struct{ name, sRules string }{
		{"visible overflow", "min-intrinsic-sizing:zero-if-scroll;" + minIntrinsicBlockChrome},
		{"inline axis scroll only", "overflow-x:scroll;min-intrinsic-sizing:zero-if-scroll;" + minIntrinsicBlockChrome},
	} {
		red, _ := minIntrinsicColumnFlexOps(t, testCase.sRules, body)
		if !tableNear(red.H, 128.2) {
			t.Errorf("%s: red %+v, want control height 128.2", testCase.name, red)
		}
	}

	minIntrinsicBlockCheckMaxHeightLabel(t, body)
}

// minIntrinsicBlockCheckMaxHeightLabel pins the extrinsic max-height
// cases and the label-line content beside the scroll container.
func minIntrinsicBlockCheckMaxHeightLabel(t *testing.T, body string) {
	t.Helper()

	// Absolute max-height is an extrinsic size on the block axis.
	// Its control floor is the clamped content: 60pt max-height plus
	// 13pt chrome = 73pt. Compression drops the content part only.
	for _, testCase := range []struct {
		name, sRules string
		height       float64
	}{
		{"control max-height only", "max-height:60pt;" + minIntrinsicBlockChrome, 73},
		{"zero-if-extrinsic compresses", "max-height:60pt;min-intrinsic-sizing:zero-if-extrinsic;" +
			minIntrinsicBlockChrome, 13},
		{"no extrinsic size no compression", "min-intrinsic-sizing:zero-if-extrinsic;" + minIntrinsicBlockChrome, 128.2},
	} {
		red, blue := minIntrinsicColumnFlexOps(t, testCase.sRules, body)
		if !tableNear(red.H, testCase.height) || !tableNear(blue.H, 60) {
			t.Errorf("%s: red %+v blue %+v, want red height %.3f and blue height 60", testCase.name, red, blue, testCase.height)
		}
	}

	// Content beside the scroll container still counts: a label line
	// in the flex item adds its 14.4pt line height to the 13pt chrome.
	labelBody := `<div class="f"><div class="a">label<div class="s">` + strings.Repeat("<div>line</div>", 8) +
		`</div></div><div class="b"></div></div>`

	red, _ := minIntrinsicColumnFlexOps(t, "overflow-y:scroll;min-intrinsic-sizing:zero-if-scroll;"+
		minIntrinsicBlockChrome, labelBody)

	if !tableNear(red.H, 27.4) {
		t.Errorf("label plus compressed container: red %+v, want height 27.4 (14.4 label line plus 13 chrome)", red)
	}
}

func minIntrinsicGridOps(t *testing.T, template, body string) (pdf.FillRect, pdf.FillRect) {
	t.Helper()

	var first, second pdf.FillRect

	rules := ".g{display:grid;grid-template-columns:" + template + ";width:200pt}.a{background:red}.b{background:blue}"
	ops := printBoxOps(t, rules, body, true)

	if len(ops.Fills) != 2 {
		t.Fatalf("fills %v, want first item plus second item", ops.Fills)
	}

	first, second = ops.Fills[0], ops.Fills[1]
	if first.Color != [3]float64{1, 0, 0} || second.Color != [3]float64{0, 0, 1} {
		t.Fatalf("fills %v, want red then blue", ops.Fills)
	}

	return first, second
}

func TestPrintMinIntrinsicSizingGridMinContentTracks(t *testing.T) {
	t.Parallel()

	words := `<div class="g"><div class="a">aaaa bbbb cccc dddd</div><div class="b"></div></div>`

	// Plain min-content tracks size to the longest word, not the
	// unwrapped line. The max-content control pins the line width.
	for _, testCase := range []struct {
		name, template string
		width          float64
	}{
		{"minmax min-content", "minmax(min-content,100pt) 100pt", 26.695},
		{"bare min-content", "min-content 100pt", 26.695},
		{"max-content control", "max-content 100pt", 114.088},
	} {
		first, second := minIntrinsicGridOps(t, testCase.template, words)
		if !tableNear(first.W, testCase.width) || !tableNear(second.X, testCase.width) || !tableNear(second.W, 100) {
			t.Errorf("%s: first %+v second %+v, want first track %.3f and second at that edge width 100", testCase.name, first,
				second, testCase.width)
		}
	}

	// Auto tracks keep their pre-split max-content bases. Both items
	// start from their unwrapped line widths (the four-word line and
	// "ee ff") and split the 200pt leftover evenly: 145.369 and
	// 54.631. This pins the bounded scope of the grid change.
	autoBody := `<div class="g"><div class="a">aaaa bbbb cccc dddd</div><div class="b">ee ff</div></div>`
	first, second := minIntrinsicGridOps(t, "auto auto", autoBody)

	if !tableNear(first.W, 145.369) || !tableNear(second.X, 145.369) || !tableNear(second.W, 54.631) {
		t.Errorf("auto tracks: first %+v second %+v, want widths 145.369 and 54.631", first, second)
	}

	minIntrinsicGridCheckToken(t)
}

// minIntrinsicGridCheckToken pins the compressed scroll container
// contribution to a grid item min-content track.
func minIntrinsicGridCheckToken(t *testing.T) {
	t.Helper()

	// A compressed scroll container inside a grid item contributes
	// only its horizontal chrome (two 5pt paddings) to the item
	// min-content width, so the min-content track drops from the
	// 20-character token width to 10pt. The token is the batch 5
	// token (frameSizingTokenWidth) inside a .s with no border.
	tokenBody := `<div class="g"><div class="a"><div class="s">` + frameSizingToken + `</div></div><div class="b"></di` +
		`v></div>`

	gridRules := ".s{padding:0 5pt;%s}"

	for _, testCase := range []struct {
		name, decl string
		width      float64
	}{
		{"control legacy default", "overflow-x:scroll", frameSizingTokenWidth},
		{"zero-if-scroll compresses", "overflow-x:scroll;min-intrinsic-sizing:zero-if-scroll", 10},
	} {
		ops := printBoxOps(t, ".g{display:grid;grid-template-columns:min-content 100pt;width:200pt}.a{background:red}.b{b"+
			"ackground:blue}"+fmt.Sprintf(gridRules, testCase.decl), tokenBody, true)

		if len(ops.Fills) != 2 {
			t.Fatalf("%s: fills %v, want first item plus second item", testCase.name, ops.Fills)
		}

		first, second := ops.Fills[0], ops.Fills[1]
		if !tableNear(first.W, testCase.width) || !tableNear(second.X, testCase.width) || !tableNear(second.W, 100) {
			t.Errorf("%s: first %+v second %+v, want first track %.3f and second at that edge width 100", testCase.name, first,
				second, testCase.width)
		}
	}
}

func TestPrintMinIntrinsicSizingPercentageExtrinsicExcluded(t *testing.T) {
	t.Parallel()

	// Inline axis: percentage width and max-width never trigger
	// zero-if-extrinsic. Intrinsic measurement has no containing
	// block to resolve them against (frame_sizing.go), so the token
	// floor stays at the control width. Reuses the batch 5 helper.
	const rowBase = ".f{display:flex;width:200pt}.a{flex:1 1 auto;background:red}.s{%s}.b{flex:none;width:100pt;backgr" +
		"ound:blue}"

	for _, testCase := range []struct{ name, sRules string }{
		{"percent max-width", "max-width:50%;min-intrinsic-sizing:zero-if-extrinsic"},
		{"percent width", "width:50%;min-intrinsic-sizing:zero-if-extrinsic"},
	} {
		red, blue := frameSizingFlexOps(t, fmt.Sprintf(rowBase, testCase.sRules))
		if !tableNear(red.W, frameSizingTokenWidth) || !tableNear(blue.X, frameSizingTokenWidth) {
			t.Errorf("%s: red %+v blue %+v, want control width %.3f", testCase.name, red, blue, frameSizingTokenWidth)
		}
	}

	// Block axis: percentage max-height never triggers compression
	// either. The normal measure resolves it against the definite
	// 70pt container in real layout (50% of 70pt is 35pt, plus 13pt
	// chrome = 48pt) and the floor stays there instead of dropping
	// to the 13pt chrome.
	red, _ := minIntrinsicColumnFlexOps(t,
		"max-height:50%;min-intrinsic-sizing:zero-if-extrinsic;"+minIntrinsicBlockChrome,
		minIntrinsicColumnBody())

	if !tableNear(red.H, 48) {
		t.Errorf("percent max-height: red %+v, want uncompressed height 48", red)
	}
}
