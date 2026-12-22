package pdfpaint

import (
	"math"
	"slices"
)

// Boxes without side borders (body, a section with only a background) take no
// part in the rail repair in paint_pagination_chrome.go, so they kept their
// unpaginated height and content pushed to a later page hung below them.
//
// Content can also overflow a box on purpose (floats, negative margins,
// max-height). recordNaturalOverflow remembers that amount before anything
// moves, so only the overflow pagination added makes a box grow.
func recordNaturalOverflow(res *Result) {
	var walk func(*box)

	walk = func(boxNode *box) {
		if boxNode == nil {
			return
		}

		if boxNode.kind == boxKindTable {
			boxNode.naturalOverflow = cellsOverflow(res.Ops, boxNode)
		} else if growsWithContent(boxNode) {
			boxNode.escaped = appendEscapingFloats(nil, boxNode, boxNode.y+boxNode.height)
			boxNode.naturalOverflow = contentOverflow(res.Ops, boxNode)
		}

		for _, child := range boxNode.children {
			walk(child)
		}
	}

	walk(res.root)
}

// growsWithContent reports a box whose height follows its content. Tables and
// their parts have their own pagination repair.
func growsWithContent(boxNode *box) bool {
	return boxNode.kind != boxKindCell && boxNode.node != nil && boxNode.style != nil && boxNode.height > 0 &&
		!hasDefiniteHeight(boxNode) && !isTableElement(boxNode.node.Name) && !boxInsideTable(boxNode)
}

// appendEscapingFloats collects the floats under boxNode that reach below
// bottom. The box does not contain them, so it must not grow when one of them
// moves to a later page.
func appendEscapingFloats(dst []*box, boxNode *box, bottom float64) []*box {
	for _, child := range boxNode.children {
		if child == nil {
			continue
		}

		floated := child.style != nil && (child.style.Float == floatLeft || child.style.Float == floatRight)
		if floated && child.y+child.height > bottom+layoutCoordEpsilon {
			dst = append(dst, child)

			continue
		}

		dst = appendEscapingFloats(dst, child, bottom)
	}

	return dst
}

// contentOverflow is how far the lowest child box or text reaches below the
// box bottom. It is negative when bottom padding is left over. Rects are not
// counted: the box's own background ends on its bottom and would hide that.
func contentOverflow(ops []Op, boxNode *box) float64 {
	bottom := lastInFlowChildBottom(boxNode)

	for idx := max(boxNode.opStart, 0); idx <= boxNode.opEnd && idx < len(ops); idx++ {
		operation := &ops[idx]
		if (operation.Kind == OpText || operation.Kind == OpBullet) && !operation.Fixed && !operation.Positioned &&
			!inBoxOps(boxNode.escaped, idx) {
			bottom = math.Max(bottom, opInkBottom(*operation))
		}
	}

	return bottom - (boxNode.y + boxNode.height)
}

func inBoxOps(boxes []*box, idx int) bool {
	return slices.ContainsFunc(boxes, func(boxNode *box) bool {
		return idx >= boxNode.opStart && idx <= boxNode.opEnd
	})
}

// stretchBorderlessBox grows a box by the overflow pagination added and pulls
// its own background and bottom rule down with it.
func stretchBorderlessBox(res *Result, boxNode *box) {
	var grow float64

	switch {
	case boxNode.kind == boxKindTable:
		grow = cellsOverflow(res.Ops, boxNode) - boxNode.naturalOverflow
	case growsWithContent(boxNode):
		grow = contentOverflow(res.Ops, boxNode) - boxNode.naturalOverflow
	}

	if grow <= layoutCoordEpsilon {
		return
	}

	oldBottom := boxNode.y + boxNode.height
	boxNode.height += grow

	// Own ops are the ones no child emitted; a child background that shares
	// this box's edges belongs to the child.
	next := max(boxNode.opStart, 0)
	stretchOwn := func(end int) {
		for ; next < end && next < len(res.Ops); next++ {
			if !res.Ops[next].Fixed {
				stretchOwnBoxChrome(&res.Ops[next], boxNode, oldBottom, oldBottom+grow)
			}
		}
	}

	for _, child := range boxNode.children {
		if child == nil || child.opEnd < child.opStart {
			continue
		}

		stretchOwn(child.opStart)
		next = max(next, child.opEnd+1)
	}

	stretchOwn(boxNode.opEnd + 1)
}

// cellsOverflow is contentOverflow for a table: how far what its cells paint
// reaches below its bottom. Rows pushed to a later page, and the repeated
// headers that pushed them, would otherwise hang below the table background.
func cellsOverflow(ops []Op, table *box) float64 {
	bottom := table.y

	for _, row := range table.rows {
		for _, cell := range row {
			for idx := max(cell.opStart, 0); idx <= cell.opEnd && idx < len(ops); idx++ {
				if !ops[idx].Fixed && !ops[idx].Positioned {
					bottom = math.Max(bottom, opInkBottom(ops[idx]))
				}
			}
		}
	}

	return bottom - (table.y + table.height)
}
