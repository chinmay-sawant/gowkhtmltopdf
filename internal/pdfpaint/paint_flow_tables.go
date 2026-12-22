package pdfpaint

import (
	"context"
	"math"
	"slices"
	"sort"
)

// rowsIntact keeps each table row on a single page: a row spanning multiple
// pages moves wholly to the next.
func rowsIntact(res *Result, contentH float64) bool {
	var walk func(b *box) bool
	walk = func(boxNode *box) bool {
		changed := false

		for _, c := range boxNode.children {
			if walk(c) {
				changed = true
			}
		}

		for _, row := range boxNode.rows {
			if shiftRowToPage(res, row, contentH) {
				changed = true
			}
		}

		return changed
	}

	return walk(res.root)
}

// normalizeTableRowGaps removes stale vertical gaps left when pagination first
// moves a row to the next page and a later fixpoint pulls the table back.
// Collapsed table rows should remain adjacent when both rows fit on one page.
//
// Gap size comes from painted ops (vertical rules when present), not cell.y.
// Thead-repeat used to call shiftFlowY and then shiftTableRowBoxes, so cell.y
// drifted ahead of the display list; cell-based gaps looked closed while the
// PDF still showed a white seam (fixture-60 props 51/52, 104/105).
func normalizeTableRowGaps(res *Result, contentH float64) {
	if res == nil || res.root == nil || contentH <= 0 {
		return
	}

	for _, table := range flowBoxList(res) {
		if table.kind != boxKindTable || len(table.rows) < 2 {
			continue
		}

		closeTableRowGaps(res, table, 1, math.Inf(1), contentH)
	}
}

// recordRowGaps notes the space layout painted between each table's rows.
func recordRowGaps(res *Result) {
	for _, table := range flowBoxList(res) {
		if table.kind != boxKindTable {
			continue
		}

		for idx := 1; idx < len(table.rows); idx++ {
			_, _, _, above, aboveOK := rowPaintBand(table.rows[idx-1], res)
			_, _, top, _, ok := rowPaintBand(table.rows[idx], res)

			if aboveOK && ok {
				table.rows[idx][0].gapAbove = top - above
			}
		}
	}
}

// closeTableRowGaps closes one table's stale row gaps, from row from up to the
// first row that starts at or below stopY.
//
//nolint:cyclop,wsl // table-row geometry checks intentionally stay together
func closeTableRowGaps(res *Result, table *box, from int, stopY, contentH float64) {
	for rowIndex := max(from, 1); rowIndex < len(table.rows); rowIndex++ {
		_, _, previousTop, previousBottom, previousOK := rowPaintBand(table.rows[rowIndex-1], res)

		first, last, currentTop, currentBottom, currentOK := rowPaintBand(table.rows[rowIndex], res)

		if !previousOK || !currentOK || first < 0 || last < first {
			continue
		}

		if previousTop >= stopY {
			return
		}

		previousPage := int(previousTop / contentH)
		currentPage := int(currentTop / contentH)

		if previousPage != currentPage {
			if int(previousBottom/contentH) == previousPage {
				closeContinuationHeaderGap(res, table, rowIndex, currentPage, currentTop, contentH)
			}

			continue
		}

		if int(currentBottom/contentH) != currentPage {
			continue
		}

		// border-spacing between separate-border rows is intended space,
		// not a stale gap, so only the excess over it is pulled back.
		// Room layout left there, as for a spacer row, is intended too.
		gap := currentTop - previousBottom - max(table.rowSpacing, table.rows[rowIndex][0].gapAbove)
		if gap <= layoutEpsilon {
			continue
		}

		// Do not collapse the band reserved for a repeated thead on
		// continuation pages (fixture-60 page-2 header overlapping body).
		if table.headerRows > 0 && currentPage > 0 {
			pageTop := float64(currentPage) * contentH
			_, _, _, hdrH := rowSpan(table.rows[:table.headerRows], res)
			if hdrH < 1 {
				hdrH = previousBottom - previousTop
			}
			minTop := pageTop + hdrH
			if currentTop-gap < minTop {
				gap = currentTop - minTop
				if gap <= layoutEpsilon {
					continue
				}
			}
		}

		// Pull this row and every later same-page body row up together.
		// shiftOpsOnly on only the gapped row leaves following rows behind
		// (fixture-56 Surface/Contract: ImageConverter crushed into
		// Converter while RunPDF kept the stale gap below).
		shiftTableRowsUp(res, table.rows[rowIndex:], currentPage, contentH, gap)
	}
}

// closeRowGapsAndFollow is closeTableRowGaps that also pulls the content after
// the table up by as much as the table's bottom rose. Only rows move otherwise,
// and the following text is left that far down, sometimes alone on a new page.
func closeRowGapsAndFollow(res *Result, table *box, from int, stopY, contentH float64) {
	before := tableBottom(res, table)
	closeTableRowGaps(res, table, from, stopY, contentH)

	rise := before - tableBottom(res, table)
	if rise <= layoutEpsilon {
		return
	}

	end := len(res.Ops) // an empty range: only the flow below fromY moves
	shiftFlowY(res, end, end-1, before-layoutCoordEpsilon, -rise)
}

// rowPaintEdges is the painted top and bottom of one row, zero without paint.
func rowPaintEdges(res *Result, row []*box) (float64, float64) {
	_, _, top, bottom, _ := rowPaintBand(row, res) //nolint:dogsled // only the Y band matters here

	return top, bottom
}

// spansPages reports whether the table's first and last rows paint on
// different pages.
func spansPages(res *Result, table *box, contentH float64) bool {
	first, _ := rowPaintEdges(res, table.rows[0])
	last, _ := rowPaintEdges(res, table.rows[len(table.rows)-1])

	return math.Floor(first/contentH) != math.Floor(last/contentH)
}

// tableBottom is the painted bottom of the table's last row, or 0 without
// paint. It reads the ops: cell.y can run ahead of them after a header repeat.
func tableBottom(res *Result, table *box) float64 {
	_, bottom := rowPaintEdges(res, table.rows[len(table.rows)-1])

	return bottom
}

// shiftTableRowsUp moves consecutive same-page table rows up by gap, stopping
// at the first row that sits on another page or has no geometry.
func shiftTableRowsUp(res *Result, rows [][]*box, page int, contentH, gap float64) {
	if gap <= layoutEpsilon {
		return
	}

	for _, row := range rows {
		first, last, top, _, ok := rowPaintBand(row, res)
		if !ok || first < 0 || last < first {
			return
		}

		if int(top/contentH) != page {
			return
		}

		shiftOpsOnly(res, first, last, -gap)
		shiftTableRowBoxes(row, -gap)
	}
}

// closeContinuationHeaderGap pulls the first body rows of a continuation page
// back up to the repeated header bottom when a sliver repair on an earlier
// page dragged the following flow down (fixture-64 page 7: row 63 sat 63.65pt
// under the header). Nothing else pulls a row back up across a page boundary,
// so without this the band stays visible for the rest of the table.
//
// The pull is skipped when anything but pinned header furniture sits above the
// row: real content keeps the row where it is.
func closeContinuationHeaderGap(
	res *Result, table *box, rowIndex, page int, currentTop, contentH float64,
) {
	if res == nil || table == nil || page <= 0 || contentH <= 0 || table.headerRows <= 0 {
		return
	}

	hdrH := repeatedHeaderHeight(res, table)
	if hdrH <= 0 {
		return
	}

	// Room left under the row above may run onto this page.
	_, _, _, above, _ := rowPaintBand(table.rows[rowIndex-1], res) //nolint:dogsled // only the bottom matters
	minTop := max(float64(page)*contentH+hdrH, above+table.rows[rowIndex][0].gapAbove)

	gap := currentTop - minTop
	if gap <= layoutEpsilon {
		return
	}

	if !onlyPinnedInkAbove(res, page, currentTop, contentH) {
		return
	}

	shiftTableRowsUp(res, table.rows[rowIndex:], page, contentH, gap)
}

// repeatedHeaderHeight returns the painted height of a table's header band,
// or 0 when the band has no geometry.
func repeatedHeaderHeight(res *Result, table *box) float64 {
	first, last, _, hdrH := rowSpan(table.rows[:table.headerRows], res)
	if first < 0 || last < first || hdrH < 1 {
		return 0
	}

	return hdrH
}

// onlyPinnedInkAbove reports whether the page band above limitY holds only
// pinned repeated-header clones. Fixed stamps paint outside flow and are
// ignored.
func onlyPinnedInkAbove(res *Result, page int, limitY, contentH float64) bool {
	if res == nil || contentH <= 0 {
		return false
	}

	for idx := range res.Ops {
		paintOp := &res.Ops[idx]
		if paintOp.Fixed || paintOp.Y >= limitY-layoutEpsilon {
			continue
		}

		if int(paintOp.Y/contentH) != page {
			continue
		}

		if !paintOp.Pinned {
			return false
		}
	}

	return true
}

// rowPaintBand returns the op range and painted Y band for a table row.
// Prefer vertical grid rules when present so inter-row seams match what the
// PDF shows; fall back to the full op ink bounds.
func rowPaintBand(row []*box, res *Result) (int, int, float64, float64, bool) {
	first, last := rowOpRange(row)
	if res == nil || first < 0 || last < first || first >= len(res.Ops) {
		return -1, -1, 0, 0, false
	}

	if last >= len(res.Ops) {
		last = len(res.Ops) - 1
	}

	inkTop, inkBottom, hasInk := rowInkBand(res.Ops[first : last+1])

	vertTop, vertBottom, hasVert := rowVerticalBand(res.Ops[first : last+1])

	if !hasInk {
		return first, last, 0, 0, false
	}

	if hasVert {
		return first, last, vertTop, vertBottom, true
	}

	return first, last, inkTop, inkBottom, true
}

// rowOpBand returns the painted top and bottom Y of one op.
func rowOpBand(paintOp Op) (float64, float64) {
	opBottom := paintOp.Y

	if paintOp.H > 0 {
		opBottom = paintOp.Y + paintOp.H
	}

	return paintOp.Y, opBottom
}

// rowInkBand returns the painted Y band over ops (false when empty). Grid
// runs contribute each segment, so a batched row keeps the same band.
func rowInkBand(ops []Op) (float64, float64, bool) {
	var bandTop, bandBottom float64

	banded := false

	visitLineOps(ops, func(paintOp Op) {
		opTop, opBottom := rowOpBand(paintOp)

		if !banded || opTop < bandTop {
			bandTop = opTop
		}

		if !banded || opBottom > bandBottom {
			bandBottom = opBottom
		}

		banded = true
	})

	return bandTop, bandBottom, banded
}

// rowRuleMinHeight is the shortest line op that counts as a table vertical
// grid rule; shorter marks are text decorations, not grid borders.
const rowRuleMinHeight = 0.5

// isVerticalRule reports whether paintOp is a table vertical grid rule: a
// tall line op with near-zero width.
func isVerticalRule(paintOp Op) bool {
	return paintOp.Kind == OpLine &&
		math.Abs(paintOp.W) < layoutCoordEpsilon &&
		paintOp.H > rowRuleMinHeight
}

// rowVerticalBand returns the Y band of the vertical grid rules in ops
// (false when none are present).
func rowVerticalBand(ops []Op) (float64, float64, bool) {
	var vertTop, vertBottom float64

	haveVert := false

	visitLineOps(ops, func(paintOp Op) {
		if !isVerticalRule(paintOp) {
			return
		}

		opTop, opBottom := rowOpBand(paintOp)

		if !haveVert || opTop < vertTop {
			vertTop = opTop
		}

		if !haveVert || opBottom > vertBottom {
			vertBottom = opBottom
		}

		haveVert = true
	})

	return vertTop, vertBottom, haveVert
}

func shiftTableRowBoxes(row []*box, deltaY float64) {
	for _, cell := range row {
		if cell == nil {
			continue
		}

		shiftTableBox(cell, deltaY)

		if deltaY != 0 {
			cell.paginationShifted = true
		}
	}
}

func shiftTableBox(boxNode *box, deltaY float64) {
	if boxNode == nil {
		return
	}

	boxNode.y += deltaY
	for _, child := range boxNode.children {
		shiftTableBox(child, deltaY)
	}
}

// shiftRowToPage moves a table row wholly to the next page when it spans
// multiple pages. Returns whether it moved.
//
//nolint:wsl // row shifting and marker updates must stay adjacent.
func shiftRowToPage(res *Result, row []*box, contentH float64) bool {
	if len(row) == 0 {
		return false
	}

	first, last, rowTop, rowBottom, ok := rowOpGeometry(row)
	if !ok {
		return false
	}

	layoutOut, hi := int(rowTop/contentH), int(rowBottom/contentH)
	// A row taller than a page splits wherever it is. Moving it would leave a
	// blank page on every pass.
	if hi <= layoutOut || rowBottom-rowTop > contentH {
		return false
	}
	// Move only to the next page start. Using hi*contentH when the
	// row's measured bottom spans multiple pages (e.g. rowspan
	// paint height leaking into rowBoxH) skipped blank pages
	// between filmography and awards on long wiki tables.
	deltaY := float64(layoutOut+1)*contentH - rowTop
	if deltaY <= layoutCoordEpsilon {
		return false
	}
	// fromY slightly above rowTop so border-collapse grid
	// lines that sit exactly on the row edge (and later
	// rows / chrome below) shift with the cells - otherwise
	// content moves and the grid stays behind (gapped /
	// misaligned music-video tables across page breaks).
	// shiftFlowY already updates table cell boxes via
	// shiftFlowBoxes; do not shiftTableRowBoxes again or
	// cell.y advances twice while ops advance once (fixture-56
	// Surface/Contract ImageConverter desync / crush).
	shiftFlowY(res, first, last, rowTop-layoutCoordEpsilon, deltaY)
	for _, cell := range row {
		if cell != nil {
			cell.paginationShifted = true
		}
	}

	return true
}

// rowOpGeometry returns the op range and starting-row geometry of a row:
// opStart..opEnd across its cells and the row band top/bottom (rowspan cells
// use their starting-row height, not the full span paint extent).
func rowOpGeometry(row []*box) (int, int, float64, float64, bool) {
	first, last := -1, -1
	haveGeom := false

	var rowTop, rowBottom float64

	for _, cell := range row {
		first, last = extendRowOpRange(first, last, cell)
		// Use starting-row geometry, not full rowspan paint extent.
		// Rowspan cells emit bottom borders at y+h (full span); scanning
		// those ops made the first row look multi-page and cascaded
		// blank pages (wiki awards tables with rowspan=10+).
		top, bot := rowCellGeometry(cell)

		if !haveGeom {
			rowTop, rowBottom, haveGeom = top, bot, true

			continue
		}

		if top < rowTop {
			rowTop = top
		}

		if bot > rowBottom {
			rowBottom = bot
		}
	}

	return first, last, rowTop, rowBottom, first >= 0 && haveGeom
}

// extendRowOpRange widens the row's op range with one cell's ops.
func extendRowOpRange(first, last int, cell *box) (int, int) {
	if cell.opStart > cell.opEnd {
		return first, last
	}

	if first < 0 {
		first = cell.opStart
	}

	if cell.opEnd > last {
		last = cell.opEnd
	}

	return first, last
}

// rowCellGeometry returns the starting-row band of one cell: rowspan cells
// use their starting-row height, not the full span paint extent.
func rowCellGeometry(cell *box) (float64, float64) {
	top := cell.y

	h := cell.height
	if cell.rowSpan > 1 && cell.rowBoxH > 0 {
		h = cell.rowBoxH
	}

	return top, top + h
}

// repeatTableHeaders clones thead and tfoot row ops onto every page that
// continues a multi-page table body, moving body content to make room.
// Nested tables: each table repeats only its own thead and tfoot. A table
// whose footer cannot repeat still repeats its header.
func repeatTableHeaders(ctx context.Context, res *Result, contentH float64) error {
	if res.root == nil || contentH <= 0 {
		return nil
	}

	moved := false
	for _, tblBox := range tableBoxes(res.root) {
		// A footer repeat moves whole rows, so later tables are re-checked.
		if moved {
			rowsIntact(res, contentH)
		}

		if repeatTableFooterOnPages(res, tblBox, contentH) {
			moved = true
		} else if tblBox.headerRows > 0 {
			repeatTableHeaderOnPages(res, tblBox, contentH)

			// A table that fits one page had no pagination to leave a gap.
			// No rowsIntact rerun for this: the header repeat leaves cell.y
			// ahead of the ops, so it would move rows from stale geometry.
			if spansPages(res, tblBox, contentH) {
				closeRowGapsAndFollow(res, tblBox, 1, math.Inf(1), contentH)
			}
		}
	}

	if moved {
		rowsIntact(res, contentH)
	} else if !res.snapDeferred {
		return nil
	}

	// Text after a repeating table was left for now; see
	// firstRepeatingTableEnd.
	return snapCrossingTextOps(ctx, res, contentH, false)
}

// tableBoxes collects every table with a header or footer band.
func tableBoxes(root *box) []*box {
	var tables []*box

	var walk func(b *box)
	walk = func(b *box) {
		if b.kind == boxKindTable && b.headerRows+b.footerRows > 0 && b.headerRows+b.footerRows < len(b.rows) {
			tables = append(tables, b)
		}

		for _, c := range b.children {
			walk(c)
		}
	}
	walk(root)

	return tables
}

// repeatTableHeaderOnPages clones one table's thead onto its continuation
// pages, shifting the body rows down by the header height.
//
//nolint:cyclop // table header repetition algorithm
func repeatTableHeaderOnPages(res *Result, tblBox *box, contentH float64) {
	nHdr := tblBox.headerRows
	if nHdr > len(tblBox.rows) {
		nHdr = len(tblBox.rows)
	}

	hdrFirst, hdrLast, hdrTop, hdrH := rowSpan(tblBox.rows[:nHdr], res)
	if hdrFirst < 0 || hdrH <= 0 {
		return
	}

	firstPage, ok := checkedFlowPageOfY(tblBox.y, contentH)
	if !ok {
		return
	}

	pages := headerContinuationPages(tblBox, firstPage, res, contentH)
	processed := map[int]bool{}

	for {
		processedPage := false

		// Process low pages first. Reserving header space can move a tail row
		// onto a new page, so recalculate the page set after each pass.
		for _, page := range sortedPageKeys(pages) {
			if page <= firstPage || processed[page] {
				continue
			}

			processed[page] = true
			processedPage = true
			pageTop := float64(page) * contentH

			if pageStartsInTallRow(tblBox.rows[nHdr:], pageTop, contentH-hdrH) {
				continue
			}

			shiftFrom, shiftTo, bodyTop := tableBodyRange(tblBox, page, res, contentH)

			if shiftFrom >= 0 && bodyTop >= 0 && bodyTop < pageTop+hdrH-0.5 {
				deltaY := pageTop + hdrH - bodyTop
				if deltaY > 0 {
					shiftFlowY(res, shiftFrom, shiftTo, bodyTop-layoutCoordEpsilon, deltaY)
					// Table cells are not always moved with the op range (skipBoxShift
					// edge cases), so keep cell.y in step with the body shift.
					// normalizeTableRowGaps measures paint gaps, so a cell.y drift
					// no longer hides white seams between continuation rows.
					shiftTableBodyBoxesFrom(tblBox, page, contentH, deltaY)
				}
			}

			placeSliverBodyBelowHeader(res, tblBox, pageTop, hdrH, contentH-hdrH)
			// Guaranteed clearance: body must start at/after the header band.
			ensureBodyBelowRepeatedHeader(res, tblBox, page, pageTop, hdrH, contentH)
			cloneHeaderOps(res, hdrFirst, hdrLast, hdrTop, pageTop)
		}

		if !processedPage {
			break
		}

		pages = headerContinuationPages(tblBox, firstPage, res, contentH)
	}
}

// hasCellTallerThan reports whether a cell of the row, rowspan included, is
// taller than roomH.
func hasCellTallerThan(row []*box, roomH float64) bool {
	return slices.ContainsFunc(row, func(cell *box) bool { return cell.height > roomH })
}

// pageStartsInTallRow reports whether the page begins inside a row too tall to
// sit under a repeated header. Such a page gets no header: a clone would be
// painted over the continuing row's text.
func pageStartsInTallRow(rows [][]*box, pageTop, roomH float64) bool {
	for _, row := range rows {
		_, _, top, bottom, ok := rowOpGeometry(row)
		if ok && bottom-top > roomH && top < pageTop-layoutEpsilon && bottom > pageTop+layoutEpsilon {
			return true
		}
	}

	return false
}

// shiftTableBodyBoxesFrom updates cell.y for body rows whose top is on or
// after page, matching a shiftFlowY applied to those rows' ops.
func shiftTableBodyBoxesFrom(tblBox *box, page int, contentH, deltaY float64) {
	if tblBox == nil || deltaY == 0 || contentH <= 0 {
		return
	}

	for _, row := range tblBox.rows[tblBox.headerRows:] {
		_, _, top, _, ok := rowOpGeometry(row)
		if !ok {
			continue
		}

		topPage, pageOK := checkedFlowPageOfY(top, contentH)
		if !pageOK || topPage < page {
			continue
		}

		shiftTableRowBoxes(row, deltaY)
	}
}

func sortedPageKeys(pages map[int]bool) []int {
	out := make([]int, 0, len(pages))
	for page := range pages {
		out = append(out, page)
	}

	sort.Ints(out)

	return out
}

// ensureBodyBelowRepeatedHeader pushes the first body ops on a continuation
// page down when they still sit inside the repeated thead band.
func ensureBodyBelowRepeatedHeader(
	res *Result, tblBox *box, page int, pageTop, hdrH, contentH float64,
) {
	if res == nil || tblBox == nil || hdrH <= 0 {
		return
	}

	minTop := pageTop + hdrH

	shiftFrom, shiftTo, bodyTop := tableBodyRange(tblBox, page, res, contentH)

	if shiftFrom < 0 || bodyTop < 0 {
		return
	}

	if bodyTop >= minTop-layoutEpsilon {
		return
	}

	deltaY := minTop - bodyTop
	if deltaY > 0 {
		shiftFlowY(res, shiftFrom, shiftTo, bodyTop-layoutCoordEpsilon, deltaY)
		shiftTableBodyBoxesFrom(tblBox, page, contentH, deltaY)
	}
}

const (
	tableSliverLookback      = 8.0
	tableSliverInspectHeight = 20.0
)

// placeSliverBodyBelowHeader pulls whole body rows that still intersect the
// repeated-thead band (or the lookback sliver above the page) down below the
// header. It must move each row's full op range together: shifting only the
// ops that sit inside the band splits borders from text (fixture-60 page-3
// empty gap under thead with body text starting a row-height lower).
//
//nolint:cyclop // table header sliver handling has exhaustive intersecting-row checks
func placeSliverBodyBelowHeader(res *Result, tblBox *box, pageTop, hdrH, roomH float64) {
	if res == nil || tblBox == nil || hdrH <= 0 {
		return
	}

	target := pageTop + hdrH
	loBound := pageTop - tableSliverLookback
	hiBound := pageTop + hdrH

	for _, row := range tblBox.rows[tblBox.headerRows:] {
		first, last := rowOpRange(row)
		if first < 0 || last < first {
			continue
		}

		rowTop := -1.0
		intersects := false

		for idx := first; idx <= last && idx < len(res.Ops); idx++ {
			posY := res.Ops[idx].Y
			if rowTop < 0 || posY < rowTop {
				rowTop = posY
			}

			if posY >= loBound && posY < hiBound {
				intersects = true
			}
		}

		// A cell too tall for one page that started further up is split, not
		// misplaced: pushing all of it below this header runs away page by
		// page.
		if !intersects || rowTop < 0 || rowTop < loBound && hasCellTallerThan(row, roomH) {
			continue
		}

		deltaY := target - rowTop
		if deltaY <= layoutCoordEpsilon {
			continue
		}

		shiftFlowY(res, first, last, rowTop-layoutCoordEpsilon, deltaY)
		shiftTableRowBoxes(row, deltaY)
	}
}

func accumulateSliverOp(paintOp Op, idx int, loBound, hiBound float64, fromIdx, toIdx *int, top, bottom *float64) {
	posY := paintOp.Y
	if posY < loBound || posY >= hiBound {
		return
	}

	if *fromIdx < 0 || idx < *fromIdx {
		*fromIdx = idx
	}

	if idx > *toIdx {
		*toIdx = idx
	}

	if *top < 0 || posY < *top {
		*top = posY
	}

	if bot := posY + opInkHeight(paintOp); bot > *bottom {
		*bottom = bot
	}
}

// sliverBodyOps is the body-row paint sitting in [pageTop-8, pageTop+hdrH).
func sliverBodyOps(tblBox *box, pageTop, hdrH float64, res *Result) (int, int, float64, float64) {
	fromIdx, toIdx := -1, -1
	top, bottom := -1.0, -1.0
	loBound := pageTop - tableSliverLookback
	hiBound := pageTop + hdrH

	for _, row := range tblBox.rows[tblBox.headerRows:] {
		first, last := rowOpRange(row)
		if first < 0 {
			continue
		}

		for idx := first; idx <= last && idx < len(res.Ops); idx++ {
			accumulateSliverOp(res.Ops[idx], idx, loBound, hiBound, &fromIdx, &toIdx, &top, &bottom)
		}
	}

	return fromIdx, toIdx, top, bottom
}

// headerContinuationPages is the set of pages holding table body rows.
func headerContinuationPages(tblBox *box, _ int, res *Result, contentH float64) map[int]bool {
	pages := map[int]bool{}

	for _, row := range tblBox.rows[tblBox.headerRows:] {
		top := rowYBounds(row, res)
		if top < 0 {
			continue
		}

		page, ok := checkedFlowPageOfY(top, contentH)
		if ok {
			pages[page] = true

			off := math.Mod(top, contentH)
			if off < 0 {
				off += contentH
			}

			if off > contentH-tableSliverLookback {
				nextTop := float64(page+1) * contentH

				sliverFrom, _, sliverTop, _ := sliverBodyOps(tblBox, nextTop, tableSliverInspectHeight, res)
				if sliverFrom >= 0 && sliverTop >= 0 {
					pages[page+1] = true
				}
			}
		}
	}

	return pages
}

// tableBodyRange returns the op range and top Y of the body rows that start
// on the given page.
func tableBodyRange(tblBox *box, page int, res *Result, contentH float64) (int, int, float64) {
	shiftFrom, shiftTo := -1, -1
	bodyTop := -1.0

	for _, row := range tblBox.rows[tblBox.headerRows:] {
		face, lst := rowOpRange(row)
		if face < 0 {
			continue
		}

		top := rowYBounds(row, res)

		topPage, ok := checkedFlowPageOfY(top, contentH)
		if !ok || topPage < page {
			continue
		}

		if bodyTop < 0 || top < bodyTop {
			bodyTop = top
		}

		if shiftFrom < 0 || face < shiftFrom {
			shiftFrom = face
		}

		if lst > shiftTo {
			shiftTo = lst
		}
	}

	return shiftFrom, shiftTo, bodyTop
}

// cloneHeaderOps copies the thead op range to the page top. The clone count
// is known up front, so the display list grows once instead of per op.
// Clones are Pinned so later page-break-before suffix shifts (by op index)
// cannot pull them back onto the previous page.
func cloneHeaderOps(res *Result, hdrFirst, hdrLast int, hdrTop, pageTop float64) {
	if hdrFirst < 0 || hdrFirst > hdrLast || hdrFirst >= len(res.Ops) {
		return
	}

	if hdrLast >= len(res.Ops) {
		hdrLast = len(res.Ops) - 1
	}

	start := len(res.Ops)
	res.Ops = append(res.Ops, make([]Op, hdrLast-hdrFirst+1)...)

	for hdrIndex := hdrFirst; hdrIndex <= hdrLast; hdrIndex++ {
		headerOp := res.Ops[hdrIndex]
		if headerOp.Grid != nil {
			headerOp.Grid = &GridRun{Segs: slices.Clone(headerOp.Grid.Segs)}
		}

		shiftOpY(&headerOp, pageTop-hdrTop)
		headerOp.Pinned = true
		// Clones are in-flow page furniture, not position:fixed stamps.
		headerOp.Fixed = false
		res.Ops[start+hdrIndex-hdrFirst] = headerOp
	}

	res.repeatBands = append(res.repeatBands, bandOf(res.Ops[start:], pageTop))

	// Header clones extend the display list after the page index was built.
	// Drop the cached buckets so later pagination shifts see the new ops.
	invalidateFlowIndex(res)
}

func rowOpRange(row []*box) (int, int) {
	first, last := -1, -1

	for _, cell := range row {
		if cell.opStart <= cell.opEnd {
			if first < 0 || cell.opStart < first {
				first = cell.opStart
			}

			if cell.opEnd > last {
				last = cell.opEnd
			}
		}
	}

	return first, last
}

func rowYBounds(row []*box, res *Result) float64 {
	first, last := rowOpRange(row)
	if first < 0 || first >= len(res.Ops) {
		return -1
	}

	top, bottom := opBottomEdge(res.Ops[first])

	for k := first + 1; k <= last && k < len(res.Ops); k++ {
		posY, bot := opBottomEdge(res.Ops[k])
		if posY < top {
			top = posY
		}

		if bot > bottom {
			bottom = bot
		}
	}

	return rowCellBounds(row, top, bottom)
}

// opBottomEdge returns an op's top Y and approximate bottom Y.
func opBottomEdge(paintOp Op) (float64, float64) {
	posY := paintOp.Y

	height := opInkHeight(paintOp)

	return posY, posY + height
}

// rowCellBounds returns the row band top for rowYBounds. It keeps the
// op-derived top and must not pull top upward from cell.y: after ops are
// shifted by pagination, stale cell.y would report the wrong page for
// header-repeat body detection (fixture-60 page-2 thead overlap).
func rowCellBounds(row []*box, top, bottom float64) float64 {
	_ = row
	_ = bottom

	return top
}

func rowSpan(rows [][]*box, res *Result) (int, int, float64, float64) {
	first, last, top, bottom, ok := rowsBandGeometry(rows, res)
	if !ok {
		return -1, -1, 0, 0
	}

	height := bottom - top
	if height >= 1 {
		return first, last, top, height
	}

	return first, last, top, sumRowHeights(rows)
}

// rowsBandGeometry returns the op range and Y band of the rows.
func rowsBandGeometry(rows [][]*box, res *Result) (int, int, float64, float64, bool) {
	first, last := -1, -1
	top, bottom := 0.0, 0.0
	set := false

	for _, row := range rows {
		rowFirst, rowLast, rowTop, rowBottom, rowOK := rowBandExtent(row, res)
		if !rowOK {
			continue
		}

		first, last = extendBandRange(first, last, rowFirst, rowLast)
		top, bottom, set = extendBandBounds(top, bottom, rowTop, rowBottom, set)
	}

	return first, last, top, bottom, first >= 0 && set
}

// rowBandExtent returns the op range and Y band of one row.
func rowBandExtent(row []*box, _ *Result) (int, int, float64, float64, bool) {
	first, last, top, bottom, ok := rowOpGeometry(row)
	if !ok {
		return -1, -1, 0, 0, false
	}

	return first, last, top, bottom, true
}

// extendBandRange widens the band's op range with one row's range.
func extendBandRange(first, last, rowFirst, rowLast int) (int, int) {
	if first < 0 || rowFirst < first {
		first = rowFirst
	}

	if rowLast > last {
		last = rowLast
	}

	return first, last
}

// extendBandBounds widens the band's Y bounds with one row's band.
func extendBandBounds(top, bottom, rowTop, rowBottom float64, set bool) (float64, float64, bool) {
	if !set || rowTop < top {
		top = rowTop
	}

	if !set || rowBottom > bottom {
		bottom = rowBottom
	}

	return top, bottom, true
}

// sumRowHeights falls back to the sum of the cells' heights when the op band
// is too thin to measure (rows without op Y spread).
func sumRowHeights(rows [][]*box) float64 {
	height := 0.0

	for _, row := range rows {
		rowH := 0.0
		for _, cell := range row {
			if cell.height > rowH {
				rowH = cell.height
			}
		}

		height += rowH
	}

	return height
}
