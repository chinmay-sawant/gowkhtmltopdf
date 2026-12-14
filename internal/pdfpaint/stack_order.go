package pdfpaint

// stackOrder is the per-sort index over stamped ops: context parent chain
// plus the z-index each context was created with.
type stackOrder struct {
	parent map[int32]int32
	zOf    map[int32]int32
}

// buildStackOrder rebuilds the context tree from one op list. An op's
// stamped ZIndex is its innermost context's z-index, so the first op seen
// for a context records that context's level.
func buildStackOrder(ops []Op) stackOrder {
	order := stackOrder{
		parent: make(map[int32]int32),
		zOf:    make(map[int32]int32),
	}

	for idx := range ops {
		ctxID, parent := ops[idx].stackCtx()
		if ctxID == 0 {
			continue
		}

		order.parent[ctxID] = parent

		if _, ok := order.zOf[ctxID]; !ok {
			var z int32
			if ops[idx].ZIndexSet {
				z = ops[idx].ZIndex
			}

			order.zOf[ctxID] = z
		}
	}

	return order
}

// path returns the context chain root-first for one context id. The walk
// is capped at the number of known contexts so a corrupt parent cycle
// cannot spin.
func (order stackOrder) path(id int32) []int32 {
	var rev []int32

	for cur := id; cur != 0 && len(rev) <= len(order.parent); cur = order.parent[cur] {
		rev = append(rev, cur)
	}

	for lo, hi := 0, len(rev)-1; lo < hi; lo, hi = lo+1, hi-1 {
		rev[lo], rev[hi] = rev[hi], rev[lo]
	}

	return rev
}

// compare orders two ops by their context paths. It returns 0 when the
// paths are equal or one prefixes the other (the flat comparator decides
// inside one context), and -1/+1 when the first differing context level
// decides: lower context z-index first, lower context id (creation
// order) on a z tie.
func (order stackOrder) compare(left, right *Op) int {
	leftID, _ := left.stackCtx()
	rightID, _ := right.stackCtx()

	if leftID == 0 || rightID == 0 || len(order.parent) == 0 {
		return 0
	}

	leftPath, rightPath := order.path(leftID), order.path(rightID)

	for level := 0; level < len(leftPath) && level < len(rightPath); level++ {
		if leftPath[level] == rightPath[level] {
			continue
		}

		if leftZ, rightZ := order.zOf[leftPath[level]], order.zOf[rightPath[level]]; leftZ != rightZ {
			return cmpInt32(leftZ, rightZ)
		}

		return cmpInt32(leftPath[level], rightPath[level])
	}

	return 0
}

func cmpInt32(left, right int32) int {
	switch {
	case left < right:
		return -1
	case left > right:
		return 1
	default:
		return 0
	}
}
