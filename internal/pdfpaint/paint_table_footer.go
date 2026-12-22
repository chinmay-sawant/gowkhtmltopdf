package pdfpaint

// footerRepeatMaxPageShare is the tallest footer that repeats, as a divisor of
// the content height: a footer over a quarter page would crowd out the body.
const footerRepeatMaxPageShare = 4

// footerTable is the per-table state of the page-by-page header and footer
// repeat.
type footerTable struct {
	tbl                 *box
	rows                [][]*box
	bodyStart, bodyEnd  int
	hdrFirst, hdrLast   int
	hdrTop, hdrH        float64
	footFirst, footLast int
	footH, contentH     float64
}

// newFooterTable reports whether the table's footer can repeat.
func newFooterTable(res *Result, tbl *box, contentH float64) (footerTable, bool) {
	tab := footerTable{ //nolint:exhaustruct // header and footer bands attach below
		tbl: tbl, rows: tbl.rows, bodyStart: tbl.headerRows,
		bodyEnd: len(tbl.rows) - tbl.footerRows, contentH: contentH,
	}
	if tbl.footerRows <= 0 || tab.bodyStart >= tab.bodyEnd {
		return tab, false
	}

	tab.footFirst, tab.footLast, _, tab.footH = rowSpan(tab.rows[tab.bodyEnd:], res)
	if tab.footFirst < 0 || tab.footH <= 0 || tab.footH > contentH/footerRepeatMaxPageShare {
		return tab, false
	}

	if tab.bodyStart > 0 {
		tab.hdrFirst, tab.hdrLast, tab.hdrTop, tab.hdrH = rowSpan(tab.rows[:tab.bodyStart], res)
		if tab.hdrFirst < 0 || tab.hdrH <= 0 {
			return tab, false
		}
	}

	return tab, true
}

// band returns the current top and bottom of one row. A row without paint
// reports the top of the flow, so the walk steps over it.
func (tab *footerTable) band(idx int) (float64, float64) {
	first, _, top, bottom, found := rowOpGeometry(tab.rows[idx])
	if !found || first < 0 {
		return 0, 0
	}

	return top, bottom
}

// moveDown shifts row idx, and everything after it, down by deltaY.
func (tab *footerTable) moveDown(res *Result, idx int, deltaY float64) {
	first, last, top, _, ok := rowOpGeometry(tab.rows[idx])
	if !ok || deltaY <= layoutCoordEpsilon {
		return
	}

	shiftFlowY(res, first, last, top-layoutCoordEpsilon, deltaY)

	for _, cell := range tab.rows[idx] {
		cell.paginationShifted = true
	}
}

// rowspanCut moves a cut that falls inside a rowspan group back to the row the
// span starts on. A group that starts the page cannot move, so it splits.
func (tab *footerTable) rowspanCut(cut, first int) int {
	for start := first; start < cut; start++ {
		for _, cell := range tab.rows[start] {
			if cell.rowSpan > 1 && start+cell.rowSpan > cut {
				if start == first {
					return cut
				}

				return tab.rowspanCut(start, first)
			}
		}
	}

	return cut
}

// repeatTableFooterOnPages walks the pages a table covers, in order. Each
// continuation page gets the header clone, and each page the table runs past
// gets a footer clone under its last whole row. Rows only ever move down and
// each page is visited once, so the walk ends. It reports whether it ran.
func repeatTableFooterOnPages(res *Result, tbl *box, contentH float64) bool {
	tab, usable := newFooterTable(res, tbl, contentH)
	if !usable {
		return false
	}

	top, _ := tab.band(0)

	firstPage, ok := checkedFlowPageOfY(top+layoutEpsilon, contentH)
	if !ok {
		return false
	}

	next := tab.bodyStart

	for page := firstPage; page < maxFlowPageIndex; page++ {
		var more bool

		next, more = tab.repeatOnPage(res, page, next, page > firstPage)
		if !more {
			break
		}
	}

	return true
}

// repeatOnPage handles one page. next is the first body row that may sit on
// it; it returns the value for the following page and whether the table
// continues.
func (tab *footerTable) repeatOnPage(res *Result, page, next int, continued bool) (int, bool) {
	pageTop := float64(page) * tab.contentH
	pageEnd := pageTop + tab.contentH
	next, onPage := tab.firstRowOn(next, pageTop, pageEnd)

	if onPage && continued && tab.bodyStart > 0 &&
		!pageStartsInTallRow(tab.rows[tab.bodyStart:tab.bodyEnd], pageTop, tab.contentH-tab.hdrH) {
		top, _ := tab.band(next)
		tab.moveDown(res, next, pageTop+tab.hdrH-top)
		cloneHeaderOps(res, tab.hdrFirst, tab.hdrLast, tab.hdrTop, pageTop)
	}

	// Close stale row gaps before measuring: closing them later would pull
	// rows away from the footer clone placed under them.
	closeRowGapsAndFollow(res, tab.tbl, next, pageEnd, tab.contentH)

	if tab.footerTop(res)+tab.footH <= pageEnd+layoutEpsilon {
		return next, false // the last page keeps the original footer
	}

	if !onPage {
		return next, true
	}

	return tab.placeFooter(res, next, pageEnd), true
}

// firstRowOn returns the first body row from next that starts at or below
// pageTop, and whether it starts before pageEnd.
func (tab *footerTable) firstRowOn(next int, pageTop, pageEnd float64) (int, bool) {
	for ; next < tab.bodyEnd; next++ {
		if top, _ := tab.band(next); top >= pageTop-layoutEpsilon {
			return next, top < pageEnd-layoutEpsilon
		}
	}

	return next, false
}

func (tab *footerTable) footerTop(res *Result) float64 {
	_, _, top, height := rowSpan(tab.rows[tab.bodyEnd:], res)
	if height <= 0 {
		return 0
	}

	return top
}

// placeFooter moves the rows that leave no room for a footer to the next page
// and clones the footer under the last row kept. It returns the first row of
// the following page.
func (tab *footerTable) placeFooter(res *Result, first int, pageEnd float64) int {
	limit := pageEnd - tab.footH - tab.tbl.rowSpacing + layoutEpsilon
	cut := first

	for ; cut < tab.bodyEnd; cut++ {
		if _, bottom := tab.band(cut); bottom > limit {
			break
		}
	}

	// Every row fits but the footer does not: the last row goes with it.
	cut = tab.rowspanCut(min(cut, tab.bodyEnd-1), first)
	if cut <= first {
		return first // no whole row fits above a footer on this page
	}

	if top, _ := tab.band(cut); top < pageEnd-layoutEpsilon {
		tab.moveDown(res, cut, pageEnd+tab.hdrH-top)
	}

	_, keptBottom := tab.band(cut - 1)
	cloneHeaderOps(res, tab.footFirst, tab.footLast, tab.footerTop(res), keptBottom+tab.tbl.rowSpacing)

	return cut
}
