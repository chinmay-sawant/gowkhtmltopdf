package pdfpaint

import "strings"

// breakBeforeContainer moves pushed content's containers with it. When an
// image or a line of text is the first content of a box that starts lower than
// the page top, Chrome breaks before that box, so its top padding opens the
// next page instead of staying behind. It reports whether it moved anything.
func breakBeforeContainer(res *Result, idx int, paintOp *Op, boundary float64) bool {
	below, ok := pushedDepth(paintOp)
	if !ok {
		return false
	}

	var path []*box
	if !findBoxPathForOp(res.root, idx, &path) {
		return false
	}

	for _, boxNode := range path {
		if !opensWith(res, boxNode, paintOp, below, boundary) || blockEndsAbove(boxNode, lineTop(paintOp)) ||
			(paintOp.Kind == OpText && !hasTopEdge(boxNode)) {
			continue
		}

		shiftFlowY(res, boxNode.opStart, boxNode.opEnd, boxNode.y, boundary-boxNode.y)

		return true
	}

	return false
}

// breakOrSnapForward moves a line whose glyphs reach above its page down onto
// it, taking its padded containers along when the line opens them.
func breakOrSnapForward(res *Result, idx int, paintOp *Op, boundary float64) {
	if !breakBeforeContainer(res, idx, paintOp, boundary) {
		snapOpForward(res, idx, paintOp, boundary)
	}
}

// moveBlockToNextPage moves a block kept together for orphans, together with
// the padded containers its first line opens.
func moveBlockToNextPage(res *Result, boxNode *box, boundary, deltaY float64) {
	for idx := max(boxNode.opStart, 0); idx <= boxNode.opEnd && idx < len(res.Ops); idx++ {
		if res.Ops[idx].Kind != OpText {
			continue
		}

		if breakBeforeContainer(res, idx, &res.Ops[idx], boundary) {
			return
		}

		break
	}

	shiftFlowY(res, boxNode.opStart, boxNode.opEnd, boxNode.y, deltaY)
}

// keepTopEdgesWhole handles a top border or padding that itself reaches the
// page edge. The first line then already sits on the next page, so nothing is
// pushed, yet Chrome still breaks before the box. It reports a move.
func keepTopEdgesWhole(res *Result, contentH float64) bool {
	if res.root == nil || contentH <= 0 {
		return false
	}

	changed := false

	for _, boxNode := range flowBoxList(res) {
		if !hasTopEdge(boxNode) || strings.HasPrefix(boxNode.style.Display, "table-") {
			continue
		}

		boundary := float64(int((boxNode.y+layoutEpsilon)/contentH)+1) * contentH
		if boxNode.y+boxNode.style.PaddingTop+boxNode.style.BorderTop.Width < boundary-layoutEpsilon {
			continue
		}

		idx := firstInkOp(res, boxNode)
		if idx >= 0 && breakBeforeContainer(res, idx, &res.Ops[idx], boundary) {
			changed = true
		}
	}

	return changed
}

// firstInkOp returns boxNode's first text or image op, or -1.
func firstInkOp(res *Result, boxNode *box) int {
	for i := max(boxNode.opStart, 0); i <= boxNode.opEnd && i < len(res.Ops); i++ {
		if res.Ops[i].Kind == OpText || res.Ops[i].Kind == OpImage {
			return i
		}
	}

	return -1
}

// pushedDepth returns how far an image or an upright in-flow line reaches
// below its op's Y. Other ops do not carry their containers along.
func pushedDepth(paintOp *Op) (float64, bool) {
	switch {
	case paintOp.Kind == OpImage:
		return paintOp.H, true
	case paintOp.Kind == OpText && paintOp.RotateDeg == 0 && !paintOp.Positioned && !paintOp.XformSet:
		return opLineBoxBelow(*paintOp), true
	default:
		return 0, false
	}
}

// hasTopEdge reports a box with top padding or a top border to leave behind.
// Without one, moving the line alone already matches.
func hasTopEdge(boxNode *box) bool {
	style := boxNode.style

	return style != nil && (style.PaddingTop > 0 ||
		(style.BorderTop.Width > 0 && style.BorderTop.Style != cssDisplayNone))
}

// blockEndsAbove reports a box inside boxNode that ends above top. Chrome can
// break after it, so it and the padding above it stay on their page.
func blockEndsAbove(boxNode *box, top float64) bool {
	for _, child := range boxNode.children {
		if child.height > layoutEpsilon && child.y+child.height <= top+layoutEpsilon {
			return true
		}

		if blockEndsAbove(child, top) {
			return true
		}
	}

	return false
}

// lineTop returns the top of an image, or of a line's glyphs.
func lineTop(paintOp *Op) float64 {
	if paintOp.Kind == OpText {
		return paintOp.Y - paintOp.Size*snapAscenderRatio
	}

	return paintOp.Y
}

// opensWith reports a box that starts on the page ending at boundary, holds no
// text or image above the pushed one, and still fits a page down to the bottom
// of that content.
func opensWith(res *Result, boxNode *box, pushed *Op, below, boundary float64) bool {
	contentH := res.flowPageSize
	gap := pushed.Y - boxNode.y

	startsOnPage := boxNode.y > boundary-contentH+layoutEpsilon && boxNode.y < boundary
	if contentH <= 0 || gap <= layoutEpsilon || gap+below > contentH || !startsOnPage {
		return false
	}

	return !inkAbove(res, boxNode, pushed.Y)
}

// inkAbove reports text or an image in boxNode that sits above y.
func inkAbove(res *Result, boxNode *box, y float64) bool {
	for i := max(boxNode.opStart, 0); i <= boxNode.opEnd && i < len(res.Ops); i++ {
		other := &res.Ops[i]
		if (other.Kind == OpText || other.Kind == OpImage) && other.Y < y-layoutEpsilon {
			return true
		}
	}

	return false
}
