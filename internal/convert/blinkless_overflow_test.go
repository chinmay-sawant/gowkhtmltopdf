package convert

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 99.6 overflow evidence. A fixed 48x40pt clip box at margin 20pt
// holds an absolutely positioned red kid that protrudes 12pt past one or
// two padding edges. PageOps FillRect values are PDF points, y up, Y is
// the rect bottom. Clipping truncates the kid rect at the padding edge
// (plus any overflow-clip-margin), so exact edge deltas prove the effect.
// Edges are kid edge minus pad edge: L/R/B/T. Positive R or T means the
// kid protrudes right or above; negative L or B means it protrudes left
// or below. Visible kid edges: leftOut L-12 R-40 B20 T-4; rightOut L40
// R12 B20 T-4; topOut L6 R-6 B34 T12; bottomOut L6 R-6 B-12 T-34;
// cornerOut L40 R12 B-12 T-34. Truncation never moves an unclipped edge.

const (
	overflowKidLeftOut   = "left:-12pt;top:4pt;width:20pt;height:16pt"
	overflowKidRightOut  = "right:-12pt;top:4pt;width:20pt;height:16pt"
	overflowKidTopOut    = "top:-12pt;left:6pt;width:36pt;height:18pt"
	overflowKidBottomOut = "bottom:-12pt;left:6pt;width:36pt;height:18pt"
	overflowKidCornerOut = "right:-12pt;bottom:-12pt;width:20pt;height:18pt"
)

func overflowNear(a, b float64) bool {
	return math.Abs(a-b) <= 0.01
}

// printOverflowPadKid renders one clip box and returns the blue parent
// padding rect and the red kid rect.
func printOverflowPadKid(t *testing.T, clipDecl, kidDecl string) (pdf.FillRect, pdf.FillRect) {
	t.Helper()

	rules := ".clip{position:relative;width:48pt;height:40pt;margin:20pt 0 0 20pt;background:blue;" +
		clipDecl + "}.kid{position:absolute;background:red;" + kidDecl + "}"
	ops := printBoxOps(t, rules, `<div class="clip"><div class="kid"></div></div>`, true)

	var pad, kid pdf.FillRect

	kidOK := false

	for _, fill := range ops.Fills {
		if fill.Color == [3]float64{0, 0, 1} {
			pad = fill
		}

		if fill.Color == [3]float64{1, 0, 0} {
			kid = fill
			kidOK = true
		}
	}

	if pad.W == 0 || pad.H == 0 {
		t.Fatalf("%s / %s: parent fill missing, fills=%v", clipDecl, kidDecl, ops.Fills)
	}

	if !kidOK {
		t.Fatalf("%s / %s: kid fill missing, fills=%v", clipDecl, kidDecl, ops.Fills)
	}

	return pad, kid
}

func checkOverflowEdges(
	t *testing.T, name, clipDecl string, pad, kid pdf.FillRect, wantL, wantR, wantB, wantT float64,
) {
	t.Helper()

	left, right := kid.X-pad.X, kid.X+kid.W-(pad.X+pad.W)
	bottom, top := kid.Y-pad.Y, kid.Y+kid.H-(pad.Y+pad.H)

	if !overflowNear(left, wantL) || !overflowNear(right, wantR) ||
		!overflowNear(bottom, wantB) || !overflowNear(top, wantT) {
		t.Errorf("%s (%s): edges L%g R%g B%g T%g, want L%g R%g B%g T%g (pad %+v kid %+v)",
			name, clipDecl, left, right, bottom, top, wantL, wantR, wantB, wantT, pad, kid)
	}
}

func TestPrintOverflowKeywords(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		decl, kid string
		wL, wR    float64
		wB, wT    float64
	}{
		{"overflow visible keeps corner kid", "overflow:visible", overflowKidCornerOut, 40, 12, -12, -34},
		{"overflow hidden clips corner kid", "overflow:hidden", overflowKidCornerOut, 40, 0, 0, -34},
		{"overflow clip clips corner kid", "overflow:clip", overflowKidCornerOut, 40, 0, 0, -34},
		{"overflow scroll clips corner kid", "overflow:scroll", overflowKidCornerOut, 40, 0, 0, -34},
		{"overflow auto clips corner kid", "overflow:auto", overflowKidCornerOut, 40, 0, 0, -34},
		{"overflow-x hidden clips left kid", "overflow-x:hidden", overflowKidLeftOut, 0, -40, 20, -4},
		{"overflow-x clip clips right kid", "overflow-x:clip", overflowKidRightOut, 40, 0, 20, -4},
		{"overflow-y hidden clips top kid", "overflow-y:hidden", overflowKidTopOut, 6, -6, 34, 0},
		{"overflow-y scroll clips bottom kid", "overflow-y:scroll", overflowKidBottomOut, 6, -6, 0, -34},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			pad, kid := printOverflowPadKid(t, tc.decl, tc.kid)
			checkOverflowEdges(t, tc.name, tc.decl, pad, kid, tc.wL, tc.wR, tc.wB, tc.wT)
		})
	}
}

func TestPrintOverflowAxisIsolation(t *testing.T) {
	t.Parallel()

	// CSS Overflow: "clip" on one axis leaves "visible" on the other
	// axis visible, so only the clip axis truncates the corner kid.

	for _, tc := range []struct {
		name   string
		decl   string
		wL, wR float64
		wB, wT float64
	}{
		{"overflow-x clip keeps bottom overflow", "overflow-x:clip", 40, 0, -12, -34},
		{"overflow-y clip keeps right overflow", "overflow-y:clip", 40, 12, 0, -34},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pad, kid := printOverflowPadKid(t, tc.decl, overflowKidCornerOut)
			checkOverflowEdges(t, tc.name, tc.decl, pad, kid, tc.wL, tc.wR, tc.wB, tc.wT)
		})
	}
}

func TestPrintOverflowLogicalAxes(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		decl, kid string
		wL, wR    float64
		wB, wT    float64
	}{
		{"overflow-block hidden horizontal clips top", "overflow-block:hidden", overflowKidTopOut, 6, -6, 34, 0},
		{"overflow-inline hidden horizontal clips left", "overflow-inline:hidden", overflowKidLeftOut, 0, -40, 20, -4},
		{"overflow-block visible horizontal keeps top", "overflow-block:visible", overflowKidTopOut, 6, -6, 34, 12},
		{"overflow-block hidden vertical clips left", "writing-mode:vertical-rl;overflow-block:hidden", overflowKidLeftOut,
			0, -40, 20, -4},
		{"overflow-inline hidden vertical clips top", "writing-mode:vertical-rl;overflow-inline:hidden", overflowKidTopOut,
			6, -6, 34, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			pad, kid := printOverflowPadKid(t, tc.decl, tc.kid)
			checkOverflowEdges(t, tc.name, tc.decl, pad, kid, tc.wL, tc.wR, tc.wB, tc.wT)
		})
	}
}

func TestPrintOverflowClipMarginPhysical(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		decl, kid string
		wL, wR    float64
		wB, wT    float64
	}{
		{"clip flushes top without margin", "overflow:clip", overflowKidTopOut, 6, -6, 34, 0},
		{"margin-top 8 keeps 8 above top", "overflow:clip;overflow-clip-margin-top:8pt", overflowKidTopOut, 6, -6, 34, 8},
		{"clip flushes bottom without margin", "overflow:clip", overflowKidBottomOut, 6, -6, 0, -34},
		{"margin-bottom 8 keeps 8 below bottom", "overflow:clip;overflow-clip-margin-bottom:8pt", overflowKidBottomOut, 6,
			-6, -8, -34},
		{"clip flushes left without margin", "overflow:clip", overflowKidLeftOut, 0, -40, 20, -4},
		{"margin-left 8 keeps 8 left of edge", "overflow:clip;overflow-clip-margin-left:8pt", overflowKidLeftOut, -8, -40,
			20, -4},
		{"clip flushes right without margin", "overflow:clip", overflowKidRightOut, 40, 0, 20, -4},
		{"margin-right 8 keeps 8 right of edge", "overflow:clip;overflow-clip-margin-right:8pt", overflowKidRightOut, 40,
			8, 20, -4},
		{"margin-right -4 invalid ignored", "overflow:clip;overflow-clip-margin-right:-4pt", overflowKidRightOut, 40, 0, 20,
			-4},
		{"margin inert under visible overflow", "overflow:visible;overflow-clip-margin-left:8pt", overflowKidLeftOut, -12,
			-40, 20, -4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			pad, kid := printOverflowPadKid(t, tc.decl, tc.kid)
			checkOverflowEdges(t, tc.name, tc.decl, pad, kid, tc.wL, tc.wR, tc.wB, tc.wT)
		})
	}
}

func TestPrintOverflowClipMarginShorthand(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		decl, kid string
		wL, wR    float64
		wB, wT    float64
	}{
		{"shorthand 8pt keeps 8 left", "overflow:clip;overflow-clip-margin:8pt", overflowKidLeftOut, -8, -40, 20, -4},
		{"shorthand 8pt keeps 8 above top", "overflow:clip;overflow-clip-margin:8pt", overflowKidTopOut, 6, -6, 34, 8},
		{"shorthand 10pt 4pt keeps 10 above top", "overflow:clip;overflow-clip-margin:10pt 4pt", overflowKidTopOut, 6, -6,
			34, 10},
		{"shorthand 10pt 4pt keeps 4 left", "overflow:clip;overflow-clip-margin:10pt 4pt", overflowKidLeftOut, -4, -40, 20,
			-4},
		{"shorthand visual-box keeps 8 left", "overflow:clip;overflow-clip-margin:padding-box 8pt", overflowKidLeftOut, -8,
			-40, 20, -4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			pad, kid := printOverflowPadKid(t, tc.decl, tc.kid)
			checkOverflowEdges(t, tc.name, tc.decl, pad, kid, tc.wL, tc.wR, tc.wB, tc.wT)
		})
	}
}

func TestPrintOverflowClipMarginLogical(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		decl, kid string
		wL, wR    float64
		wB, wT    float64
	}{
		{"block-start horizontal keeps 8 above top", "overflow:clip;overflow-clip-margin-block-start:8pt",
			overflowKidTopOut, 6, -6, 34, 8},
		{"block-end horizontal keeps 8 below bottom", "overflow:clip;overflow-clip-margin-block-end:8pt",
			overflowKidBottomOut, 6, -6, -8, -34},
		{"block horizontal keeps 8 above top", "overflow:clip;overflow-clip-margin-block:8pt", overflowKidTopOut, 6, -6,
			34, 8},
		{"inline-start horizontal keeps 8 left", "overflow:clip;overflow-clip-margin-inline-start:8pt", overflowKidLeftOut,
			-8, -40, 20, -4},
		{"inline-end horizontal keeps 8 right", "overflow:clip;overflow-clip-margin-inline-end:8pt", overflowKidRightOut,
			40, 8, 20, -4},
		{"inline horizontal keeps 8 left", "overflow:clip;overflow-clip-margin-inline:8pt", overflowKidLeftOut, -8, -40,
			20, -4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			pad, kid := printOverflowPadKid(t, tc.decl, tc.kid)
			checkOverflowEdges(t, tc.name, tc.decl, pad, kid, tc.wL, tc.wR, tc.wB, tc.wT)
		})
	}
}

func TestPrintOverflowClipMarginLogicalRTL(t *testing.T) {
	t.Parallel()

	// RTL: inline-start is the right edge, inline-end is the left edge.
	// The inline shorthand sets both sides, so it holds either way.

	for _, tc := range []struct {
		name      string
		decl, kid string
		wL, wR    float64
		wB, wT    float64
	}{
		{"inline-start rtl keeps 8 right", "direction:rtl;overflow:clip;overflow-clip-margin-inline-start:8pt",
			overflowKidRightOut, 40, 8, 20, -4},
		{"inline-end rtl keeps 8 left", "direction:rtl;overflow:clip;overflow-clip-margin-inline-end:8pt",
			overflowKidLeftOut, -8, -40, 20, -4},
		{"inline rtl keeps 8 right", "direction:rtl;overflow:clip;overflow-clip-margin-inline:8pt", overflowKidRightOut,
			40, 8, 20, -4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			pad, kid := printOverflowPadKid(t, tc.decl, tc.kid)
			checkOverflowEdges(t, tc.name, tc.decl, pad, kid, tc.wL, tc.wR, tc.wB, tc.wT)
		})
	}
}

func TestPrintOverflowClipMarginLogicalVertical(t *testing.T) {
	t.Parallel()

	// vertical-rl: block-start is right, block-end is left,
	// inline-start is top, inline-end is bottom.

	for _, tc := range []struct {
		name      string
		decl, kid string
		wL, wR    float64
		wB, wT    float64
	}{
		{"block-start vertical keeps 8 right",
			"writing-mode:vertical-rl;overflow:clip;overflow-clip-margin-block-start:8pt", overflowKidRightOut, 40, 8, 20, -4},
		{"block-end vertical keeps 8 left", "writing-mode:vertical-rl;overflow:clip;overflow-clip-margin-block-end:8pt",
			overflowKidLeftOut, -8, -40, 20, -4},
		{"inline-start vertical keeps 8 above top",
			"writing-mode:vertical-rl;overflow:clip;overflow-clip-margin-inline-start:8pt", overflowKidTopOut, 6, -6, 34, 8},
		{"inline-end vertical keeps 8 below bottom",
			"writing-mode:vertical-rl;overflow:clip;overflow-clip-margin-inline-end:8pt", overflowKidBottomOut, 6, -6, -8, -34},
		{"block vertical keeps 8 right", "writing-mode:vertical-rl;overflow:clip;overflow-clip-margin-block:8pt",
			overflowKidRightOut, 40, 8, 20, -4},
		{"inline vertical keeps 8 above top", "writing-mode:vertical-rl;overflow:clip;overflow-clip-margin-inline:8pt",
			overflowKidTopOut, 6, -6, 34, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pad, kid := printOverflowPadKid(t, tc.decl, tc.kid)
			checkOverflowEdges(t, tc.name, tc.decl, pad, kid, tc.wL, tc.wR, tc.wB, tc.wT)
		})
	}
}

func TestPrintOverflowMalformedPreserve(t *testing.T) {
	t.Parallel()

	// A lone malformed value is rejected and behaves as unset.
	for _, tc := range []struct {
		name      string
		decl, kid string
		wL, wR    float64
		wB, wT    float64
	}{
		{"overflow bogus alone stays visible", "overflow:bogus", overflowKidCornerOut, 40, 12, -12, -34},
		{"overflow-x bogus alone stays visible", "overflow-x:bogus", overflowKidLeftOut, -12, -40, 20, -4},
		{"margin-top bogus alone flushes top", "overflow:clip;overflow-clip-margin-top:bogus", overflowKidTopOut, 6, -6,
			34, 0},
		{"shorthand bogus alone flushes left", "overflow:clip;overflow-clip-margin:bogus", overflowKidLeftOut, 0, -40, 20,
			-4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			pad, kid := printOverflowPadKid(t, tc.decl, tc.kid)
			checkOverflowEdges(t, tc.name, tc.decl, pad, kid, tc.wL, tc.wR, tc.wB, tc.wT)
		})
	}

	// Malformed after valid must keep the earlier valid winner.

	for _, tc := range []struct {
		name      string
		decl, kid string
		wL, wR    float64
		wB, wT    float64
	}{
		{"overflow hidden then bogus", "overflow:hidden;overflow:bogus", overflowKidCornerOut, 40, 0, 0, -34},
		{"overflow-x hidden then bogus", "overflow-x:hidden;overflow-x:bogus", overflowKidLeftOut, 0, -40, 20, -4},
		{"overflow-y hidden then bogus", "overflow-y:hidden;overflow-y:bogus", overflowKidTopOut, 6, -6, 34, 0},
		{"overflow-block hidden then bogus", "overflow-block:hidden;overflow-block:bogus", overflowKidTopOut, 6, -6, 34, 0},
		{"overflow-inline hidden then bogus", "overflow-inline:hidden;overflow-inline:bogus", overflowKidLeftOut, 0, -40,
			20, -4},
		{"margin-top 8 then bogus", "overflow:clip;overflow-clip-margin-top:8pt;overflow-clip-margin-top:bogus",
			overflowKidTopOut, 6, -6, 34, 8},
		{"margin-left 8 then bogus", "overflow:clip;overflow-clip-margin-left:8pt;overflow-clip-margin-left:bogus",
			overflowKidLeftOut, -8, -40, 20, -4},
		{"shorthand 8 then bogus", "overflow:clip;overflow-clip-margin:8pt;overflow-clip-margin:bogus", overflowKidLeftOut,
			-8, -40, 20, -4},
		{"block-start 8 then bogus",
			"overflow:clip;overflow-clip-margin-block-start:8pt;overflow-clip-margin-block-start:bogus", overflowKidTopOut, 6,
			-6, 34, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pad, kid := printOverflowPadKid(t, tc.decl, tc.kid)
			checkOverflowEdges(t, tc.name, tc.decl, pad, kid, tc.wL, tc.wR, tc.wB, tc.wT)
		})
	}
}
