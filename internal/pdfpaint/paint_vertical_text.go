package pdfpaint

// verticalRunDeg is the rotation Blinkless gives a vertical writing-mode run.
const verticalRunDeg = -90

// keepVerticalTextBoxes moves a box holding vertical writing-mode text to the
// next page when a run would cross the page foot. Such a run reads downward,
// so its length, not its line height, decides whether it fits, and it cannot
// be split. The whole box moves so its frame stays with the text. A box taller
// than a page stays put.
func keepVerticalTextBoxes(res *Result, contentH float64) {
	if res == nil || res.root == nil || contentH <= 0 {
		return
	}

	tableRanges := tablePaintRanges(res) // table rows move whole

	for idx := range res.Ops {
		if !opInPaintRange(idx, tableRanges) && verticalRunCrosses(&res.Ops[idx], contentH) {
			keepOpBoxOnOnePage(res, idx, contentH)
		}
	}
}

// verticalRunCrosses reports a vertical run that reads past its page foot.
func verticalRunCrosses(paintOp *Op, contentH float64) bool {
	if paintOp.Kind != OpText || paintOp.RotateDeg != verticalRunDeg || paintOp.Fixed {
		return false
	}

	page, found := checkedFlowPageOfY(paintOp.Y, contentH)

	return found && paintOp.Y+paintOp.W > float64(page+1)*contentH+layoutEpsilon
}

// keepOpBoxOnOnePage moves the innermost box holding op idx to the next page
// when the box straddles a page boundary and fits one page.
func keepOpBoxOnOnePage(res *Result, idx int, contentH float64) {
	path := make([]*box, 0, flexLineItemPathCap)
	if !snapOpBoxPath(res.root, idx, &path) {
		return
	}

	boxNode := path[len(path)-1]

	// Read the page from the box: its top may sit above the run's.
	page, found := checkedFlowPageOfY(boxNode.y, contentH)
	if !found || boxNode.height > contentH {
		return
	}

	pageEnd := float64(page+1) * contentH
	if deltaY := pageEnd - boxNode.y; boxNode.y+boxNode.height > pageEnd && deltaY > layoutCoordEpsilon {
		shiftFlowY(res, boxNode.opStart, boxNode.opEnd, boxNode.y, deltaY)
	}
}
