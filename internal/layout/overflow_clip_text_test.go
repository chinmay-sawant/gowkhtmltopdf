package layout

import "testing"

// TestClipTextOpCutsStraddlingRun checks that a text run crossing the right
// clip edge keeps painting but is bounded to the edge, while a run fully
// inside stays untouched and a run fully outside is dropped.
func TestClipTextOpCutsStraddlingRun(t *testing.T) {
	t.Parallel()

	clip := clipRect{x: 10, y: 0, w: 100, h: 40}

	straddle := Op{Kind: OpText, X: 20, Y: 20, W: 200, H: 10, Size: 10}
	clipPaintOp(&straddle, clip)

	x0, x1, set := straddle.textClipX()
	if !set || x0 != 20 || x1 != 110 {
		t.Fatalf("straddling run clip = (%v, %v, %v), want (20, 110, true)", x0, x1, set)
	}

	inside := Op{Kind: OpText, X: 20, Y: 20, W: 50, H: 10, Size: 10}
	clipPaintOp(&inside, clip)

	if _, _, set := inside.textClipX(); set {
		t.Fatal("run inside the clip must not get a text clip")
	}

	outside := Op{Kind: OpText, X: 150, Y: 20, W: 50, H: 10, Size: 10}
	clipPaintOp(&outside, clip)

	if outside.Kind != opKindNoop {
		t.Fatalf("run outside the clip kind = %v, want noop", outside.Kind)
	}
}
