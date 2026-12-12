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
// border-boundary mirrors upstream border_boundary.go:8-15 (addBorderBoundary):
// the grammar is none, parent, or display. parent appends runs of the parent
// corner curves inside the child border box, stroked with the child top
// border color and width inset by half the width; the ordinary rectangular
// border still paints. display needs a screen outline no box stores, so it
// adds nothing, and none adds nothing. Side names such as block-start are
// not in the grammar: the cascade gate rejects them, so they keep control
// paint.

import "strings"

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

// addBorderBoundary appends parent corner curve runs to the deferred chrome
// of every box declaring border-boundary: parent. It runs at the top of
// finalizeChrome, before the deferred merge, so appended ops ride the same
// splice as the rest of the box chrome (upstream layout_chrome.go:1018).
// Boxes whose chrome spliced immediately (sticky, fixed, transform) never
// enter deferredChrome and get no runs, upstream behavior included.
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

		parent := parents[entry.b]
		if parent == nil {
			continue
		}

		extra := e.borderBoundaryOps(entry.b, parent)
		if len(extra) == 0 {
			continue
		}

		if len(entry.ops) > 0 {
			boundaryStampOps(extra, entry.ops[0])
		}

		entry.ops = append(entry.ops, extra...)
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

// borderBoundaryOps builds the parent curve runs inside one child as OpLine
// segments between consecutive traced points. The local display list has no
// open-path op kind, so each run becomes short line ops in the child top
// border color and width, matching the upstream open stroke path
// (border_boundary.go:145-155).
//
//nolint:cyclop // borderBoundaryOps keeps its decision branches together
func (e *engine) borderBoundaryOps(child, parent *box) []Op {
	if parent.style == nil || child.style == nil {
		return nil
	}

	side := child.style.BorderTop
	if side.Transparent || side.Style == "" || side.Style == cssDisplayNone ||
		side.Style == overflowHidden || borderPaint(side) <= 0 {
		return nil
	}

	radii, radiiY := usedBorderRadiiXY(*parent.style, parent.w, parent.height)
	width := e.scalePt(borderPaint(side))
	inset := width / borderShapeHalfDivisor

	var ops []Op

	for corner := range radii {
		radX, radY := radii[corner]-inset, radiiY[corner]-inset
		if radX <= 0 || radY <= 0 {
			continue
		}

		points, runs := BorderBoundaryRuns(
			corner, parent.x, parent.y, parent.w, parent.height, radX, radY, inset,
			child.x, child.y, child.w, child.height, nil, nil)

		for _, run := range runs {
			for step := 1; step < run.Count; step++ {
				from := points[run.Start+step-1]
				to := points[run.Start+step]

				op := Op{ //nolint:exhaustruct // intentional zero fields
					Kind: OpLine, X: from.X, Y: from.Y, W: to.X - from.X, H: to.Y - from.Y,
					R: side.Color[0], G: side.Color[1], B: side.Color[2], Width: width,
				}
				op.bindEmptyExtra()
				ops = append(ops, op)
			}
		}
	}

	return ops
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
