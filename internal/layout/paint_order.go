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
// The stacking-context tree is rebuilt once from the full op list, so page
// subsets order by the same nesting as the whole display list.
func sortPaintIndices(ops []Op, idxs []int) {
	order := buildStackOrder(ops)

	sort.SliceStable(idxs, func(i, j int) bool {
		return paintOrderBefore(order, ops, idxs[i], idxs[j])
	})
}

// paintOrderBefore puts canvas backgrounds first, then orders by
// stacking-context path, then by the flat rules below. Ops carry a
// stamp-time context chain (StackCtxID plus StackCtxParentID on the op
// extra, set in add from the engine stack pushed in pushZ; see
// cascade_contexts.go), so A(z-index:1) containing A1(z-index:9999)
// beside B(z-index:2) paints A, A1, B: A1 and B first differ at the root
// context level, where A's z-index 1 loses to B's 2 as a unit. A
// top-level X(z-index:9999) beside the same A and B paints A, B, X
// instead, because X's path differs from A's and B's at that same root
// level. When both paths agree up to the shorter one (ops inside one
// context, or an ancestor against its own descendant), the flat rules
// below decide, which preserves the existing within-context order.
func paintOrderBefore(order stackOrder, ops []Op, left, right int) bool {
	leftOp, rightOp := &ops[left], &ops[right]

	// Canvas-propagated backgrounds paint below every stacking band,
	// including negative z-index content. Ordinary ancestor backgrounds
	// keep their z-index band and paint above negative descendants.
	if leftCanvas, rightCanvas := leftOp.isCanvasBackground(), rightOp.isCanvasBackground(); leftCanvas != rightCanvas {
		return leftCanvas
	}

	if cmp := order.compare(leftOp, rightOp); cmp != 0 {
		return cmp < 0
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
