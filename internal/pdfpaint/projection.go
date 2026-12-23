package pdfpaint

import blinklayout "github.com/chinmay-sawant/blinkless/layout"

// Content under a 3D projection. Blinkless projects fills and borders into
// paths and gives each text run the local direction and scale of the plane.
// Both are stored relative to the op, so pagination can move them.

// applyBlinklessProjection carries a projected path or glyph basis onto op.
func applyBlinklessProjection(operation *Op, src *blinklayout.DisplayOp) {
	if basis, ok := src.GlyphBasisValue(); ok {
		operation.XformSet = true
		operation.detachExtra().glyphBasis = &[4]float64{basis.A, basis.B, basis.C, basis.D}
		operation.setXform(operation.paintXform())
	}

	path, ok := src.PathValue()
	if !ok || (operation.Kind != OpFillRect && operation.Kind != OpStrokeRect) {
		return
	}

	points := make([]CornerShapePoint, len(path.Points))
	for i, point := range path.Points {
		points[i] = CornerShapePoint{X: point.X, Y: point.Y}
	}

	operation.setPathPoints(points)
	operation.detachExtra().pathAnchor = &[2]float64{operation.X, operation.Y}
	operation.Radius = 0
}

// isProjectedShape reports a projected quad, which cannot be cut into page
// fragments as a rectangle can.
func (op Op) isProjectedShape() bool {
	return op.opExtra != nil && op.opExtra.pathAnchor != nil
}

// movedPathPoints returns the outline of a projected quad where the op is now.
func (op Op) movedPathPoints(points []CornerShapePoint) []CornerShapePoint {
	if !op.isProjectedShape() {
		return points
	}

	deltaX, deltaY := op.X-op.opExtra.pathAnchor[0], op.Y-op.opExtra.pathAnchor[1]
	moved := make([]CornerShapePoint, len(points))

	for i, point := range points {
		moved[i] = CornerShapePoint{X: point.X + deltaX, Y: point.Y + deltaY}
	}

	return moved
}

// paintXform is the op's canvas transform. A projected text run turns about
// its own origin, wherever pagination has put it.
func (op Op) paintXform() Matrix2D {
	if op.opExtra == nil || op.opExtra.glyphBasis == nil {
		return op.Xform
	}

	basis := op.opExtra.glyphBasis

	return Matrix2D{
		A: basis[0], B: basis[1], C: basis[2], D: basis[3],
		E: op.X - (basis[0]*op.X + basis[2]*op.Y),
		F: op.Y - (basis[1]*op.X + basis[3]*op.Y),
	}
}
