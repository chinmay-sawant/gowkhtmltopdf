package pdfpaint

import (
	"cmp"
	"math"
	"slices"
)

// repeatBand is the vertical area one repeated header or footer clone covers.
type repeatBand struct{ top, bottom float64 }

func bandOf(clones []Op, top float64) repeatBand {
	band := repeatBand{top: top, bottom: top}
	for idx := range clones {
		band.bottom = max(band.bottom, clones[idx].Y+max(clones[idx].H, clones[idx].InkDescent))
	}

	return band
}

// keepTallCellTextClear moves lines of spanning or over-tall cells out of
// repeated headers and footers and off page edges. Rows move whole, but such a
// cell's text runs past its first row, so nothing else places it.
func keepTallCellTextClear(res *Result, contentH float64) {
	if res.root == nil || contentH <= 0 {
		return
	}

	moved := false

	for _, table := range tableBoxes(res.root) {
		if spansPages(res, table, contentH) {
			moved = flowTableTallCells(res, table, contentH) || moved
		}
	}

	if moved {
		invalidateFlowIndex(res)
	}
}

// flowTableTallCells places the lines of the table's spanning or large cells.
func flowTableTallCells(res *Result, table *box, contentH float64) bool {
	moved := false

	for _, row := range table.rows[table.headerRows:] {
		for _, cell := range row {
			if cell.rowSpan > 1 || cell.height > contentH/footerRepeatMaxPageShare {
				moved = flowCellLines(res, cell, contentH) || moved
			}
		}
	}

	return moved
}

// flowCellLines walks one cell's text top to bottom. A line that does not fit
// its page's free area moves down, and later lines keep their line spacing
// below it. A jump already in the text, left by a row move, absorbs the shift.
func flowCellLines(res *Result, cell *box, contentH float64) bool {
	var lines []*Op

	for idx := max(cell.opStart, 0); idx <= cell.opEnd && idx < len(res.Ops); idx++ {
		if paintOp := &res.Ops[idx]; paintOp.Kind == OpText && paintOp.RotateDeg == 0 && !paintOp.Fixed {
			lines = append(lines, paintOp)
		}
	}

	slices.SortStableFunc(lines, func(left, right *Op) int { return cmp.Compare(left.Y, right.Y) })

	moved := false
	wasY, nowY := math.Inf(-1), math.Inf(-1) // previous line, before and after

	drift := 0.0 // how far the last line ended below where it was

	for _, line := range lines {
		oldY := line.Y
		spacing := min(oldY-wasY, line.Size*textLineHeightFactor)
		shiftOpY(line, max(0, nowY+spacing-oldY))
		shiftOpY(line, linePush(res.repeatBands, line, contentH))
		moved = moved || line.Y > oldY
		wasY, nowY = oldY, line.Y
		drift = line.Y - oldY
	}

	if moved {
		tightenLastPage(lines, drift, contentH)
	}

	return moved
}

// maxLineSqueeze is the most one line gap may close, in font sizes, so that
// only leading is taken.
const maxLineSqueeze = 0.15

// tightenLastPage closes up the line gaps on the cell's last page to win back
// drift, so the text does not run past the cell into the next row.
func tightenLastPage(lines []*Op, drift, contentH float64) {
	if drift <= layoutCoordEpsilon {
		return
	}

	last := lines[len(lines)-1]
	page, _ := checkedFlowPageOfY(last.Y, contentH)
	first := len(lines) - 1

	for first > 0 {
		if prev, _ := checkedFlowPageOfY(lines[first-1].Y, contentH); prev != page {
			break
		}

		first--
	}

	tail := lines[first:]

	gaps := 0

	for idx := 1; idx < len(tail); idx++ {
		if tail[idx].Y > tail[idx-1].Y+layoutCoordEpsilon {
			gaps++
		}
	}

	if gaps == 0 {
		return
	}

	step := min(drift/float64(gaps), last.Size*maxLineSqueeze)
	raise, prevY := 0.0, tail[0].Y

	for _, line := range tail[1:] {
		if line.Y > prevY+layoutCoordEpsilon {
			raise += step
		}

		prevY = line.Y
		shiftOpY(line, -raise)
	}
}

// linePush is how far down a text line must go to sit wholly between the
// repeated header and footer of one page.
func linePush(bands []repeatBand, line *Op, contentH float64) float64 {
	top := line.Y - line.Size*snapAscenderRatio
	bottom := line.Y + opInkHeight(*line) // baseline to ink bottom

	page, ok := checkedFlowPageOfY(top, contentH)
	if !ok {
		return 0
	}

	pageTop := float64(page) * contentH
	start, end := freeArea(bands, pageTop, contentH)

	switch {
	case top < start-layoutEpsilon:
		return start - top
	case bottom > end+layoutEpsilon:
		nextStart, _ := freeArea(bands, pageTop+contentH, contentH)

		return nextStart - top
	}

	return 0
}

// freeArea is the part of the page at pageTop that repeated bands leave free.
// A page without a repeated header starts free at its top edge.
func freeArea(bands []repeatBand, pageTop, contentH float64) (float64, float64) {
	start, end := pageTop, pageTop+contentH

	for _, band := range bands {
		switch {
		case withinTol(band.top, pageTop):
			start = max(start, band.bottom)
		case band.top > pageTop && band.top < pageTop+contentH:
			end = min(end, band.top)
		}
	}

	return start, end
}
