package layout

// anchorVisibleCandidate is one absolute box whose position-visibility
// includes anchor-visible. Placement against the anchor already ran in
// resolveAnchorPositions; only the hide decision waits here, because
// true page assignment exists only after pagination (forced breaks,
// named pages and break-avoid snapping all settle as final op Y
// positions in paginateOps, and paginateOps returns no page index).
type anchorVisibleCandidate struct {
	target *box
	anchor *box
}

// recordAnchorVisibleCandidate queues one placed target for the
// post-pagination anchor-visible decision. placeAnchorTarget calls it
// once per target, after a winning candidate exists.
func (e *engine) recordAnchorVisibleCandidate(target, anchor *box) {
	if e == nil || target == nil || anchor == nil || target == anchor {
		return
	}

	e.anchorVisible = append(e.anchorVisible, anchorVisibleCandidate{
		target: target,
		anchor: anchor,
	})
}

// applyAnchorVisibleHides hides every recorded target whose anchor
// landed on a different painted page. It runs from splitCrossingRects,
// right after the footnote pass, so op Y positions are final and box op
// ranges still index the pre-split display list. A box paints on every
// page its op span touches; hide iff that page set shares no page with
// the anchor set. Hand-built Results carry no candidates and skip the
// pass. Repainting one Result re-decides from the same op geometry, so
// a hide stays hidden.
//
//nolint:cyclop // applyAnchorVisibleHides keeps its decision branches together
func applyAnchorVisibleHides(res *Result, contentH float64) {
	if res == nil || contentH <= 0 || len(res.anchorVisible) == 0 {
		return
	}

	for _, cand := range res.anchorVisible {
		if cand.target == nil || cand.anchor == nil {
			continue
		}

		// A fixed anchor paints on every page, so it always shares one.
		if cand.anchor.style != nil && cand.anchor.style.Position == positionFixed {
			continue
		}

		targetFirst, targetLast, targetOK := paintedBoxPageSpan(res, cand.target, contentH)
		anchorFirst, anchorLast, anchorOK := paintedBoxPageSpan(res, cand.anchor, contentH)

		if !targetOK || !anchorOK {
			continue
		}

		if targetFirst <= anchorLast && anchorFirst <= targetLast {
			continue
		}

		hideBoxOps(res, cand.target)
	}
}

// paintedBoxPageSpan returns the first and last painted pages of one
// box from its non-fixed, non-hidden ops. A box with no such ops (an
// empty anchor) falls back to its box span so the decision still runs.
//
//nolint:cyclop // paintedBoxPageSpan keeps its decision branches together
func paintedBoxPageSpan(res *Result, boxNode *box, contentH float64) (int, int, bool) {
	first, last := -1, -1

	//nolint:nestif // the nested guard belongs with the block it protects
	if boxNode != nil && boxNode.opStart >= 0 && boxNode.opEnd >= boxNode.opStart {
		end := boxNode.opEnd
		if end >= len(res.Ops) {
			end = len(res.Ops) - 1
		}

		for idx := boxNode.opStart; idx <= end; idx++ {
			paintOp := &res.Ops[idx]
			if paintOp.Fixed || paintOp.Kind == opKindNoop {
				continue
			}

			opFirst, opLast, ok := paintedOpPageSpan(paintOp, contentH)
			if !ok {
				continue
			}

			if first < 0 || opFirst < first {
				first = opFirst
			}

			if opLast > last {
				last = opLast
			}
		}
	}

	if first >= 0 {
		return first, last, true
	}

	if boxNode == nil {
		return 0, 0, false
	}

	return boxPageSpan(boxNode.y, boxNode.height, contentH)
}

// paintedOpPageSpan maps one op to the pages its ink span touches. The
// edge epsilon follows namedPageNames: an edge exactly on a boundary
// belongs to the page it starts. An unrepresentable end clamps to the
// start page, matching the named-page reader.
func paintedOpPageSpan(paintOp *Op, contentH float64) (int, int, bool) {
	if paintOp == nil {
		return 0, 0, false
	}

	first, bounded := checkedFlowPageOfY(paintOp.Y+namedPageEdgeEpsilon, contentH)
	if !bounded {
		return 0, 0, false
	}

	inkH := opInkHeight(*paintOp)
	if inkH < 0 {
		inkH = 0
	}

	endY := paintOp.Y + inkH - namedPageEdgeEpsilon
	if endY < paintOp.Y {
		endY = paintOp.Y
	}

	last, bounded := checkedFlowPageOfY(endY, contentH)
	if !bounded {
		return first, first, true
	}

	return first, last, true
}

// boxPageSpan maps a box rect to its page span for boxes without ops.
func boxPageSpan(yCoord, height, contentH float64) (int, int, bool) {
	first, bounded := checkedFlowPageOfY(yCoord+namedPageEdgeEpsilon, contentH)
	if !bounded {
		return 0, 0, false
	}

	if height < 0 {
		height = 0
	}

	endY := yCoord + height - namedPageEdgeEpsilon
	if endY < yCoord {
		endY = yCoord
	}

	last, bounded := checkedFlowPageOfY(endY, contentH)
	if !bounded {
		return first, first, true
	}

	return first, last, true
}

// hideBoxOps no-ops every op in one box range. Deferred chrome was
// spliced into these ranges by finalizeChrome at layout time, so the
// range covers backgrounds and borders as well as content.
func hideBoxOps(res *Result, boxNode *box) {
	if res == nil || boxNode == nil || boxNode.opStart < 0 || boxNode.opEnd < boxNode.opStart {
		return
	}

	end := boxNode.opEnd
	if end >= len(res.Ops) {
		end = len(res.Ops) - 1
	}

	for idx := boxNode.opStart; idx <= end; idx++ {
		res.Ops[idx].Kind = opKindNoop
	}
}
