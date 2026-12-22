package pdfpaint

import (
	"math"
	"slices"
)

// avoidPushSlack absorbs the float noise between a moved box and its page edge.
const avoidPushSlack = 1.0

// heldFrame is a box whose unbreakable or force-broken descendant starts at y.
type heldFrame struct {
	frame *box
	y     float64
}

// framesAboveAvoidBoxes lists every box above each avoid-inside or forced-break
// box outside tables. When such a box was moved to the next page, the frames around it
// still continue over the page edge and keep filling the page, as in Chrome.
func framesAboveAvoidBoxes(root *box) []heldFrame {
	var (
		held      []heldFrame
		ancestors []*box
		walk      func(*box)
	)

	walk = func(boxNode *box) {
		if boxNode == nil {
			return
		}

		if startsOnOwnPage(boxNode.style) && !boxInsideTable(boxNode) {
			for _, frame := range ancestors {
				held = append(held, heldFrame{frame: frame, y: boxNode.y})
			}
		}

		ancestors = append(ancestors, boxNode)

		for _, child := range boxNode.children {
			walk(child)
		}

		ancestors = ancestors[:len(ancestors)-1]
	}
	walk(root)

	return held
}

func startsOnOwnPage(style *ResolvedStyle) bool {
	return isAvoidInsideBreak(style) || style != nil && style.PageBreakBefore == pageBreakAlways
}

// framesMovedOverEdge reports whether paintOp is the fill or a side rail of a
// box whose such descendant starts the page below pageBot.
func framesMovedOverEdge(held []heldFrame, paintOp *Op, pageBot float64) bool {
	return slices.ContainsFunc(held, func(item heldFrame) bool {
		if math.Abs(item.y-pageBot) > avoidPushSlack {
			return false
		}

		left, right := item.frame.x, item.frame.x+item.frame.w
		if paintOp.Kind == OpLine {
			return nearLayout(paintOp.X, left) || nearLayout(paintOp.X, right)
		}

		return nearLayout(paintOp.X, left) && nearLayout(paintOp.W, item.frame.w)
	})
}
