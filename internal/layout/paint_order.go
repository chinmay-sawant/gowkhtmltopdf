package layout

import "sort"

const (
	paintLayerChrome = iota
	paintLayerContent
	paintLayerOutline
)

// PaintOrder returns operation indices in the canonical display-list paint
// order. PDF and raster adapters consume this same policy; backend drawing
// remains responsible for interpreting each operation.
func PaintOrder(ops []Op) []int {
	idx := make([]int, len(ops))
	for i := range ops {
		idx[i] = i
	}

	sortPaintIndices(ops, idx)

	return idx
}

// paintOrderSubset returns an ordered copy of an operation subset. All
// adapters use this policy so a band cannot accidentally fall back to source
// order while the paginated body uses paint order.
func paintOrderSubset(ops []Op, idxs []int) []int {
	ordered := append([]int(nil), idxs...)
	sortPaintIndices(ops, ordered)

	return ordered
}

// sortPaintIndices sorts an existing operation subset without changing which
// operations it contains. Pagination tests use this compatibility helper for
// fixed and per-page lists; the comparison itself lives in paintOrderBefore.
func sortPaintIndices(ops []Op, idxs []int) {
	sort.SliceStable(idxs, func(i, j int) bool {
		return paintOrderBefore(ops, idxs[i], idxs[j])
	})
}

// paintOrderBefore puts canvas backgrounds first, then sorts flat by the
// innermost stacking context's z-index. Nested stacking contexts cannot
// be ordered here: an op carries
// only the innermost context's ZIndex (stamped in add from e.zIndex, which
// enterStackingContext overwrites per element) and the innermost positioned
// element's PositionedSeq. Two documents can stamp identical (ZIndex,
// PositionedSeq, document order) triples yet need different paint orders:
// A(z-index:1) containing A1(z-index:9999) beside B(z-index:2) must paint
// A, A1, B, while a top-level X(z-index:9999) beside the same A and B must
// paint A, B, X. The ancestor context identity is lost at stamp time, so
// no comparator over Op alone can tell them apart. Fixing this needs a
// stamp-time change (integrator patch): retain the stacking-context parent
// chain, for example a StackCtxID plus StackCtxParentID pair on Op stamped
// in add from an engine context stack pushed in pushZ, then compare root
// to leaf paths in PaintOrder by rebuilding the parent map once per call.
// See the phase 97 report for the full sketch.
func paintOrderBefore(ops []Op, left, right int) bool {
	leftOp, rightOp := &ops[left], &ops[right]

	// Canvas-propagated backgrounds paint below every stacking band,
	// including negative z-index content. Ordinary ancestor backgrounds
	// keep their z-index band and paint above negative descendants.
	if leftCanvas, rightCanvas := leftOp.isCanvasBackground(), rightOp.isCanvasBackground(); leftCanvas != rightCanvas {
		return leftCanvas
	}

	var leftZ, rightZ int32
	if leftOp.ZIndexSet {
		leftZ = leftOp.ZIndex
	}

	if rightOp.ZIndexSet {
		rightZ = rightOp.ZIndex
	}

	if leftZ != rightZ {
		return leftZ < rightZ
	}

	if leftOp.Positioned != rightOp.Positioned {
		return !leftOp.Positioned
	}

	if leftOp.Positioned && leftOp.PositionedSeq != rightOp.PositionedSeq {
		return leftOp.PositionedSeq < rightOp.PositionedSeq
	}

	leftLayer, rightLayer := paintLayer(leftOp), paintLayer(rightOp)
	if leftLayer != rightLayer {
		return leftLayer < rightLayer
	}

	return left < right
}

// paintLayer orders ops within a z-index band: ordinary chrome under content,
// outlines above descendant content.
func paintLayer(paintOp *Op) int {
	if paintOp.IsBackground {
		return paintLayerChrome
	}

	if paintOp.isOutline() {
		return paintLayerOutline
	}

	switch paintOp.Kind {
	case OpFillRect, OpStrokeRect, OpLine, OpGridRun:
		return paintLayerChrome
	case OpText, OpImage, OpLinkURI, OpBullet, OpUnknown, opKindNoop:
		return paintLayerContent
	}

	return paintLayerContent
}
