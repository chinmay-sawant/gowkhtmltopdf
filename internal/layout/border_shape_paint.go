package layout

// Border-shape outline paint and border-boundary parent runs (CSS Borders 4
// draft, phase 102.4.13 and 102.4.5). The parse, validate, and geometry layer
// lives in border_clip.go; this file is the paint consumer.
//
// border-shape mirrors upstream border_shape_paint.go:104-156
// (borderShapePaint): when the value resolves to one traced outline, the
// background fill and the border stroke are replaced by path ops following
// that outline. The stroke replacement needs one uniform solid border, the
// same gate the local corner-shape stroke uses in prependChrome; a
// non-uniform border keeps the ordinary border ops while the fill still
// follows the shape. none, two shapes, and untraced shapes (polygon, path,
// xywh, rect, shape) resolve to no outline and keep ordinary paint, and a
// border-image source suppresses only the stroke replacement.
//
// border-boundary mirrors upstream border_boundary.go:8-18
// (addBorderBoundary): the grammar is none, parent, or display. parent
// redraws the child clipped to the parent's rounded outline: where the
// child border box reaches a parent corner curve, the rectangular fill and
// border are replaced by the clipped polygon filled with the background
// and stroked with the child top border color and width inset by half the
// width. A child that stays inside the outline keeps its ordinary chrome.
// display needs a screen outline no box stores, so it adds nothing, and
// none adds nothing. Side names such as block-start are not in the grammar:
// the cascade gate rejects them, so they keep control paint.

import (
	"math"
	"strings"
)

const (
	borderShapeHalfDivisor = 2
)

// borderShapePaintOps builds the fill and border ops that replace the
// ordinary chrome when border-shape resolves. fillHandled and
// borderHandled report which replacement the caller must use; a false
// return keeps the ordinary fill or border for that piece. The caller
// (prependChrome) gates on a non-shaped corner box, matching upstream
// precedence in its layout_chrome.go:551-554.
//
//nolint:cyclop // borderShapePaintOps keeps its decision branches together
func (e *engine) borderShapePaintOps(
	sty ResolvedStyle, posX, posY, width, height float64,
) (Op, Op, bool, bool) {
	var fillOp, borderOp Op

	var fillHandled bool

	if strings.TrimSpace(sty.BorderShape) == "" {
		return Op{}, Op{}, false, false //nolint:exhaustruct // empty sentinel with handled flags false
	}

	outline, ok := BorderShapeOutline(sty.BorderShape, sty.FontSize, posX, posY, width, height, e.scale, nil)
	if !ok || len(outline) == 0 {
		return Op{}, Op{}, false, false //nolint:exhaustruct // empty sentinel with handled flags false
	}

	points := make([]CornerShapePoint, len(outline))
	for idx, point := range outline {
		points[idx] = CornerShapePoint(point)
	}

	if sty.BGColor[3] > 0 && e.backgroundPaintEnabled(&sty) {
		fillOp = Op{ //nolint:exhaustruct // intentional zero fields
			Kind: OpFillRect, X: posX, Y: posY, W: width, H: height,
			R: sty.BGColor[0], G: sty.BGColor[1], B: sty.BGColor[2], Alpha: sty.BGColor[3],
		}
		fillOp.setPathPoints(points)

		fillHandled = true
	}

	if sty.BorderImageSource != "" {
		return fillOp, Op{}, fillHandled, false //nolint:exhaustruct // empty border sentinel, not handled
	}

	if !uniformRoundedBorder(sty) || sty.BorderTop.Transparent || borderPaint(sty.BorderTop) <= 0 {
		return fillOp, Op{}, fillHandled, false //nolint:exhaustruct // empty border sentinel, not handled
	}

	base := sty.BorderTop
	borderOp = Op{ //nolint:exhaustruct // intentional zero fields
		Kind: OpStrokeRect, X: posX, Y: posY, W: width, H: height,
		R: base.Color[0], G: base.Color[1], B: base.Color[2], Width: e.scalePt(borderPaint(base)),
	}
	borderOp.setPathPoints(points)

	return fillOp, borderOp, fillHandled, true
}

// addBorderBoundary redraws every box declaring border-boundary: parent
// clipped to its parent's rounded outline. It runs at the top of
// finalizeChrome, before the deferred merge, so replaced ops ride the same
// splice as the rest of the box chrome (upstream layout_chrome.go:1018).
// Boxes whose chrome spliced immediately (sticky, fixed, transform) never
// enter deferredChrome and keep their rectangular chrome, upstream
// behavior included.
func (e *engine) addBorderBoundary(root *box) {
	if len(e.deferredChrome) == 0 {
		return
	}

	var parents map[*box]*box

	for index := range e.deferredChrome {
		entry := &e.deferredChrome[index]
		if entry.b == nil || entry.b.style == nil || entry.b.style.BorderBoundary != "parent" {
			continue
		}

		if parents == nil {
			parents = borderBoundaryParents(root)
		}

		if parent := parents[entry.b]; parent != nil {
			entry.ops = e.borderBoundaryChrome(entry.b, parent, entry.ops)
		}
	}
}

// borderBoundaryParents maps every box under root to its parent.
func borderBoundaryParents(root *box) map[*box]*box {
	out := map[*box]*box{}

	var walk func(node *box)

	walk = func(node *box) {
		for _, child := range node.children {
			if child != nil {
				out[child] = node

				walk(child)
			}
		}
	}

	if root != nil {
		walk(root)
	}

	return out
}

// borderBoundaryEps matches upstream borderEps (shapes_border_clip.go).
const (
	borderBoundaryEps       = 1e-6
	borderBoundaryCorners   = 4
	borderBoundaryMinPoints = 3
	borderBoundaryGrow      = 2
	borderBoundaryQuarter   = math.Pi / 2
)

// borderBoundaryChrome returns ops with the child's rectangular background
// and border swapped for the child box clipped to the parent's rounded
// outline, mirroring upstream border_boundary.go:69-121. It returns ops
// unchanged when the child stays inside the outline or its border does not
// paint. The replacement fill and stroke ride the shaped fill/stroke ops
// (path points over the polygon bounds), like border-shape paint above.
//
//nolint:cyclop // borderBoundaryChrome keeps its decision branches together
func (e *engine) borderBoundaryChrome(child, parent *box, ops []Op) []Op {
	if parent.style == nil || child.style == nil {
		return ops
	}

	side := child.style.BorderTop
	if side.Transparent || side.Style == "" || side.Style == cssDisplayNone ||
		side.Style == overflowHidden || borderPaint(side) <= 0 {
		return ops
	}

	radii, radiiY := usedBorderRadiiXY(*parent.style, parent.w, parent.height)
	outline := roundedEllipseOutline(parent.x, parent.y, parent.x+parent.w, parent.y+parent.height, radii, radiiY)

	rect := []CornerShapePoint{
		{X: child.x, Y: child.y}, {X: child.x + child.w, Y: child.y},
		{X: child.x + child.w, Y: child.y + child.height}, {X: child.x, Y: child.y + child.height},
	}

	clipped := clipConvexPolygon(rect, outline, 0)
	if len(clipped) < borderBoundaryMinPoints || math.Abs(polygonArea(clipped)-child.w*child.height) < borderBoundaryEps {
		return ops
	}

	kept := make([]Op, 0, len(ops)+borderBoundaryGrow)

	for _, paintOp := range ops {
		switch {
		case paintOp.Kind == OpLine || paintOp.Kind == OpStrokeRect:
			continue
		case paintOp.Kind == OpFillRect &&
			math.Abs(paintOp.X-child.x) < borderBoundaryEps && math.Abs(paintOp.Y-child.y) < borderBoundaryEps &&
			math.Abs(paintOp.W-child.w) < borderBoundaryEps && math.Abs(paintOp.H-child.height) < borderBoundaryEps:
			continue
		}

		kept = append(kept, paintOp)
	}

	start := len(kept)

	if bg := child.style.BGColor; bg[3] > 0 && e.backgroundPaintEnabled(child.style) {
		fill := boundaryPolygonOp(clipped, false)
		fill.R, fill.G, fill.B, fill.Alpha = bg[0], bg[1], bg[2], bg[3]
		kept = append(kept, fill)
	}

	width := e.scalePt(borderPaint(side))

	if inner := shrinkConvexPolygon(clipped, width/borderShapeHalfDivisor); len(inner) >= borderBoundaryMinPoints {
		stroke := boundaryPolygonOp(inner, true)
		stroke.R, stroke.G, stroke.B, stroke.Width = side.Color[0], side.Color[1], side.Color[2], width
		kept = append(kept, stroke)
	}

	if len(ops) > 0 && len(kept) > start {
		boundaryStampOps(kept[start:], ops[0])
	}

	return kept
}

// boundaryPolygonOp builds a shaped fill or stroke op over a polygon: the
// op rect is the polygon's own bounding box and the points ride as baked
// path points in layout coordinates, like border-shape paint.
func boundaryPolygonOp(points []CornerShapePoint, stroke bool) Op {
	minX, minY, maxX, maxY := points[0].X, points[0].Y, points[0].X, points[0].Y

	for _, point := range points[1:] {
		minX, maxX = math.Min(minX, point.X), math.Max(maxX, point.X)
		minY, maxY = math.Min(minY, point.Y), math.Max(maxY, point.Y)
	}

	kind := OpFillRect
	if stroke {
		kind = OpStrokeRect
	}

	op := Op{Kind: kind, X: minX, Y: minY, W: maxX - minX, H: maxY - minY} //nolint:exhaustruct // intentional zero fields
	op.setPathPoints(points)

	return op
}

// roundedEllipseOutline traces a rounded rectangle clockwise from the
// top-left corner, with an elliptical arc (radii x, radiiY) at each corner,
// mirroring upstream border_boundary.go:151-177.
func roundedEllipseOutline(minX, minY, maxX, maxY float64, radii, radiiY [4]float64) []CornerShapePoint {
	points := make([]CornerShapePoint, 0, borderBoundaryCorners*(borderBoundarySteps+1))
	quarter := borderBoundaryQuarter

	corner := func(centerX, centerY, radiusX, radiusY, from float64) {
		if radiusX <= 0 || radiusY <= 0 {
			points = append(points, CornerShapePoint{X: centerX, Y: centerY})

			return
		}

		for step := range borderBoundarySteps + 1 {
			angle := from + quarter*float64(step)/borderBoundarySteps
			points = append(points, CornerShapePoint{
				X: centerX + radiusX*math.Cos(angle), Y: centerY + radiusY*math.Sin(angle),
			})
		}
	}

	corner(minX+radii[0], minY+radiiY[0], radii[0], radiiY[0], math.Pi)
	corner(maxX-radii[1], minY+radiiY[1], radii[1], radiiY[1], math.Pi+quarter)
	corner(maxX-radii[2], maxY-radiiY[2], radii[2], radiiY[2], 0)
	corner(minX+radii[3], maxY-radiiY[3], radii[3], radiiY[3], quarter)

	if radii[0] <= 0 || radiiY[0] <= 0 {
		points[0] = CornerShapePoint{X: minX, Y: minY}
	}

	return points
}

// clipConvexPolygon clips subject to the inside of a clockwise convex clip
// polygon, each edge pushed inward by inset (Sutherland-Hodgman), mirroring
// upstream border_boundary.go:181-200.
func clipConvexPolygon(subject, clip []CornerShapePoint, inset float64) []CornerShapePoint {
	out := subject

	for index := range clip {
		from, to := clip[index], clip[(index+1)%len(clip)]
		deltaX, deltaY := to.X-from.X, to.Y-from.Y
		length := math.Hypot(deltaX, deltaY)

		if length < borderBoundaryEps {
			continue
		}

		out = clipHalfPlane(out, from, -deltaY/length, deltaX/length, inset)
		if len(out) == 0 {
			return nil
		}
	}

	return out
}

// shrinkConvexPolygon moves every edge of a clockwise convex polygon inward.
func shrinkConvexPolygon(points []CornerShapePoint, dist float64) []CornerShapePoint {
	return clipConvexPolygon(points, points, dist)
}

// clipHalfPlane keeps the part of poly whose signed distance from the line
// through origin, along the unit normal (nx, ny), is at least dist.
func clipHalfPlane(poly []CornerShapePoint, origin CornerShapePoint, nx, ny, dist float64) []CornerShapePoint {
	signed := func(p CornerShapePoint) float64 { return (p.X-origin.X)*nx + (p.Y-origin.Y)*ny - dist }

	out := make([]CornerShapePoint, 0, len(poly)+borderBoundaryGrow)

	for index, cur := range poly {
		prev := poly[(index+len(poly)-1)%len(poly)]
		dCur, dPrev := signed(cur), signed(prev)

		if (dCur >= 0) != (dPrev >= 0) {
			t := dPrev / (dPrev - dCur)
			out = append(out, CornerShapePoint{X: prev.X + (cur.X-prev.X)*t, Y: prev.Y + (cur.Y-prev.Y)*t})
		}

		if dCur >= 0 {
			out = append(out, cur)
		}
	}

	return out
}

// polygonArea returns the absolute area of a simple polygon.
func polygonArea(points []CornerShapePoint) float64 {
	area := 0.0

	for index, cur := range points {
		next := points[(index+1)%len(points)]
		area += cur.X*next.Y - next.X*cur.Y
	}

	return math.Abs(area) / borderShapeHalfDivisor
}

// boundaryStampOps copies the paint order stamps of the first deferred
// chrome op onto appended boundary ops so they paint in the child band.
func boundaryStampOps(ops []Op, src Op) {
	for idx := range ops {
		ops[idx].ZIndex = src.ZIndex
		ops[idx].ZIndexSet = src.ZIndexSet
		ops[idx].Positioned = src.Positioned
		ops[idx].PositionedSeq = src.PositionedSeq

		if src.opExtra == nil {
			continue
		}

		if src.BlendGroup != nil {
			ops[idx].setBlendGroup(src.BlendGroup)
		}

		if src.BlendMode != "" {
			ops[idx].setBlendMode(src.BlendMode)
		}
	}
}
