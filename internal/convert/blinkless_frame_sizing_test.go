package convert

import (
	"fmt"
	"testing"
)

// Rows 97.2.5 (frame-sizing) and 97.2.17 (min-intrinsic-sizing).
//
// Reference breaks use the 20-character unbreakable token below at the
// UA text size printBoxOps paints: its advance is 133.477pt, measured
// from the control fills in every case (the token width is the flex
// item automatic minimum in the legacy control, so the red item paints
// 133.477pt wide and pushes the blue 100pt sibling to x 133.477 inside
// a 200pt row). Compressed cases shrink the red item to exactly 100pt
// (200pt row minus the fixed blue sibling), which leaves the token to
// wrap inside the item at that width.
//
// frame-sizing has no consumer test here because none is honest yet:
// css-sizing-4 section 5.3 limits it to an iframe whose embedded
// document opted in sharing its layout size, and this engine loads no
// embedded document and paints no iframe box (the sized-iframe case
// below pins zero fills). The frame cases pin the no-fake-effect
// boundary on a plain div and on a sized iframe instead: every valid
// value, and a bogus value after a valid one, must leave the control
// geometry untouched. Storage survival for frame-sizing is proven at
// the cascade gate in internal/layout (validDraftCascadeValue), not by
// ink, because no valid value may move ink without an embedded
// document.

const frameSizingToken = "aaaaaaaaaaaaaaaaaaaa"

const frameSizingTokenWidth = 133.477

func frameSizingFlexOps(t *testing.T, rules string) (struct{ X, W float64 }, struct{ X, W float64 }) {
	t.Helper()

	ops := printBoxOps(t, rules, `<div class="f"><div class="a"><div class="s">`+frameSizingToken+`</div></div><div cl`+
		`ass="b"></div></div>`, true)

	if len(ops.Fills) != 2 {
		t.Fatalf("fills %v, want red item plus blue sibling", ops.Fills)
	}

	redFill, blueFill := ops.Fills[0], ops.Fills[1]
	if redFill.Color != [3]float64{1, 0, 0} || blueFill.Color != [3]float64{0, 0, 1} {
		t.Fatalf("fills %v, want red then blue", ops.Fills)
	}

	return struct {
			X, W float64
		}{redFill.X, redFill.W}, struct {
			X, W float64
		}{blueFill.X, blueFill.W}
}

func TestPrintMinIntrinsicSizingZeroIfScrollFlex(t *testing.T) {
	t.Parallel()

	const base = ".f{display:flex;width:200pt}.a{flex:1 1 auto;background:red}.s{overflow-x:scroll%s}.b{flex:none;widt" +
		"h:100pt;background:blue}"

	for _, testCase := range []struct {
		name, decl string
		width      float64
	}{
		{"control legacy default", "", frameSizingTokenWidth},
		{"explicit legacy", ";min-intrinsic-sizing:legacy", frameSizingTokenWidth},
		{"zero-if-scroll compresses", ";min-intrinsic-sizing:zero-if-scroll", 100},
		{"tokens in either order", ";min-intrinsic-sizing:zero-if-extrinsic zero-if-scroll", 100},
		{"malformed keeps earlier valid", ";min-intrinsic-sizing:zero-if-scroll;min-intrinsic-sizing:bogus", 100},
		{"malformed alone stays legacy", ";min-intrinsic-sizing:bogus", frameSizingTokenWidth},
		{"later legacy wins", ";min-intrinsic-sizing:zero-if-scroll;min-intrinsic-sizing:legacy", frameSizingTokenWidth},
	} {
		red, blue := frameSizingFlexOps(t, fmt.Sprintf(base, testCase.decl))
		if !tableNear(red.W, testCase.width) || !tableNear(blue.X, testCase.width) || !tableNear(blue.W, 100) {
			t.Errorf("%s: red %+v blue %+v, want red width %.3f and blue at that edge width 100", testCase.name, red, blue,
				testCase.width)
		}
	}

	// Compression needs a scroll container in the inline axis: no
	// overflow, or scroll only in the block axis, keeps the token
	// floor even with zero-if-scroll declared.
	for _, testCase := range []struct{ name, rules string }{
		{"visible overflow", ".f{display:flex;width:200pt}.a{flex:1 1 auto;background:red}.s{min-intrinsic-sizing:zero-if" +
			"-scroll}.b{flex:none;width:100pt;background:blue}"},
		{"block axis scroll only", ".f{display:flex;width:200pt}.a{flex:1 1 auto;background:red}.s{overflow-y:scroll;min-" +
			"intrinsic-sizing:zero-if-scroll}.b{flex:none;width:100pt;background:blue}"},
	} {
		red, blue := frameSizingFlexOps(t, testCase.rules)
		if !tableNear(red.W, frameSizingTokenWidth) || !tableNear(blue.X, frameSizingTokenWidth) {
			t.Errorf("%s: red %+v blue %+v, want control width %.3f", testCase.name, red, blue, frameSizingTokenWidth)
		}
	}
}

func TestPrintMinIntrinsicSizingZeroIfExtrinsicFlex(t *testing.T) {
	t.Parallel()

	const base = ".f{display:flex;width:200pt}.a{flex:1 1 auto;background:red}.s{%s}.b{flex:none;width:100pt;backgroun" +
		"d:blue}"

	for _, testCase := range []struct {
		name, sRules string
		width        float64
	}{
		{"control max-width only", "max-width:60pt", frameSizingTokenWidth},
		{"zero-if-extrinsic compresses", "max-width:60pt;min-intrinsic-sizing:zero-if-extrinsic", 100},
		{"malformed keeps earlier valid",
			"max-width:60pt;min-intrinsic-sizing:zero-if-extrinsic;min-intrinsic-sizing:bogus", 100},
		{"no extrinsic size no compression", "min-intrinsic-sizing:zero-if-extrinsic", frameSizingTokenWidth},
	} {
		red, blue := frameSizingFlexOps(t, fmt.Sprintf(base, testCase.sRules))
		if !tableNear(red.W, testCase.width) || !tableNear(blue.X, testCase.width) || !tableNear(blue.W, 100) {
			t.Errorf("%s: red %+v blue %+v, want red width %.3f and blue at that edge width 100", testCase.name, red, blue,
				testCase.width)
		}
	}
}

func TestPrintMinIntrinsicSizingNotInherited(t *testing.T) {
	t.Parallel()

	const base = ".f{display:flex;width:200pt}.a{flex:1 1 auto;background:red;min-intrinsic-sizing:zero-if-scroll}.s{o" +
		"verflow-x:scroll%s}.b{flex:none;width:100pt;background:blue}"

	for _, testCase := range []struct {
		name, decl string
		width      float64
	}{
		{"child does not inherit", "", frameSizingTokenWidth},
		{"child inherit copies parent", ";min-intrinsic-sizing:inherit", 100},
		{"child inherit then malformed keeps inherit", ";min-intrinsic-sizing:inherit;min-intrinsic-sizing:bogus", 100},
		{"child legacy overrides parent", ";min-intrinsic-sizing:legacy", frameSizingTokenWidth},
	} {
		red, blue := frameSizingFlexOps(t, fmt.Sprintf(base, testCase.decl))
		if !tableNear(red.W, testCase.width) || !tableNear(blue.X, testCase.width) {
			t.Errorf("%s: red %+v blue %+v, want red width %.3f", testCase.name, red, blue, testCase.width)
		}
	}
}

func TestPrintFrameSizingNoEmbeddedDocumentNoEffect(t *testing.T) {
	t.Parallel()

	// A plain div is not an iframe with an embedded document, so no
	// frame-sizing value may resize it: control geometry is a 40pt by
	// 20pt fill at the origin.
	for _, declaration := range []string{
		"",
		"frame-sizing:auto",
		"frame-sizing:content-width",
		"frame-sizing:content-height",
		"frame-sizing:content-block-size",
		"frame-sizing:content-inline-size",
		"frame-sizing:content-height;frame-sizing:bogus",
	} {
		ops := printBoxOps(t, "div{background:red;width:40pt;height:20pt;"+declaration+"}", "<div>t</div>", true)
		if len(ops.Fills) != 1 {
			t.Fatalf("%q: fills %v, want the single div fill", declaration, ops.Fills)
		}

		fill := ops.Fills[0]
		if !tableNear(fill.X, 0) || !tableNear(fill.W, 40) || !tableNear(fill.H, 20) {
			t.Errorf("%q: fill %+v, want x 0 width 40 height 20 (control geometry)", declaration, fill)
		}
	}

	// Batch 7: a sized iframe paints its stage-1 box at the stated
	// size (internal/layout/frame_math_layout.go). This source does
	// not resolve to an opted-in embedded document, so frame-sizing
	// keeps the stated 100x50 under every value, malformed included.
	// Opted-in sizing proof lives in TestPrintFrameMathSizingOptInSrcdoc.
	for _, declaration := range []string{
		"",
		"frame-sizing:content-height",
		"frame-sizing:content-width;frame-sizing:bogus",
	} {
		ops := printBoxOps(t, "iframe{width:100pt;height:50pt;background:red;"+declaration+"}", `<iframe src="x.html"></i`+
			`frame>`, true)

		if len(ops.Fills) != 1 {
			t.Errorf("%q: fills %v, want the single stated-size iframe fill", declaration, ops.Fills)

			continue
		}

		fill := ops.Fills[0]
		if !tableNear(fill.W, 100) || !tableNear(fill.H, 50) {
			t.Errorf("%q: fill %+v, want width 100 height 50 (stated size kept)", declaration, fill)
		}
	}
}
