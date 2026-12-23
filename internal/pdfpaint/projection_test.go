package pdfpaint

import "testing"

// Pagination moves ops after projection, so both the outline of a projected
// quad and the pivot of a projected text run have to follow.
func TestProjectionFollowsMovedOp(t *testing.T) {
	t.Parallel()

	shape := Op{Kind: OpFillRect, X: 10, Y: 20, W: 30, H: 40}
	shape.detachExtra().pathAnchor = &[2]float64{10, 20}
	shiftOpY(&shape, 100)

	if got := shape.movedPathPoints([]CornerShapePoint{{X: 12, Y: 25}})[0]; got != (CornerShapePoint{X: 12, Y: 125}) {
		t.Errorf("moved point = %v", got)
	}

	if isSplittable(&shape) {
		t.Error("a projected quad must not be cut into rectangles")
	}

	text := Op{Kind: OpText, X: 10, Y: 20}
	text.detachExtra().glyphBasis = &[4]float64{0.5, 0.2, 0, 2}
	shiftOpY(&text, 100)

	m := text.paintXform()
	if x, y := m.A*text.X+m.C*text.Y+m.E, m.B*text.X+m.D*text.Y+m.F; x != text.X || y != text.Y {
		t.Errorf("run origin maps to %v,%v, want %v,%v", x, y, text.X, text.Y)
	}
}
