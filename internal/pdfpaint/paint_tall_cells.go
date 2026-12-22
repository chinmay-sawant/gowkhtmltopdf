package pdfpaint

import (
	"cmp"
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

	for _, boxNode := range flowBoxList(res) {
		if boxNode.flowed != nil && textCrossesPages(res, boxNode.flowed, contentH) {
			flowCellLines(res, boxNode.flowed, contentH)

			moved = true
		}
	}

	if moved {
		invalidateFlowIndex(res)
	}
}

// textCrossesPages reports text that is on more than one page or needs moving
// to sit inside its page.
func textCrossesPages(res *Result, text *cellText, contentH float64) bool {
	first, _ := checkedFlowPageOfY(res.Ops[text.lines[0]].Y, contentH)

	for _, idx := range text.lines {
		line := &res.Ops[idx]
		if page, _ := checkedFlowPageOfY(line.Y, contentH); page != first {
			return true
		}

		if linePush(res.repeatBands, line, contentH) > layoutEpsilon {
			return true
		}
	}

	return false
}

// cellText is where a tall cell's text sat before pagination. Row moves drag
// some of its lines along and not others, so the lines are placed again from
// this afterwards.
type cellText struct {
	lines []int     // op indexes, top to bottom
	ys    []float64 // their baselines
	// below is the row under the cell, nil when the table ends with it or
	// has no row list; room is the distance from the last baseline to it.
	below []*box
	room  float64
	marks []lineMark // links, underlines and inline fills of the lines
}

// lineMark ties an op to the line it decorates.
type lineMark struct {
	op, line int     // op index and position in cellText.lines
	offset   float64 // op top less the line's baseline
}

// recordTallCellText notes the text layout of spanning or large cells. Tables
// without a header or footer have no row list, so there only cells taller than
// a page are noted.
func recordTallCellText(res *Result, contentH float64) {
	if res.root == nil || contentH <= 0 {
		return
	}

	for _, table := range tableBoxes(res.root) {
		recordRowListText(res, table, contentH)
	}

	for _, cell := range flowBoxList(res) {
		if cell.kind == boxKindCell && cell.flowed == nil && cell.height > contentH {
			cell.flowed = readCellText(res, cell)
		}
	}
}

// recordRowListText notes the spanning and large cells of a table with a row
// list, and the row under each.
func recordRowListText(res *Result, table *box, contentH float64) {
	for rowIndex := table.headerRows; rowIndex < len(table.rows); rowIndex++ {
		for _, cell := range table.rows[rowIndex] {
			if cell.rowSpan > 1 || cell.height > contentH/footerRepeatMaxPageShare {
				cell.flowed = readCellText(res, cell)
				noteRowBelow(res, table, cell.flowed, rowIndex+max(cell.rowSpan, 1))
			}
		}
	}
}

func readCellText(res *Result, cell *box) *cellText {
	text := &cellText{lines: nil, ys: nil, below: nil, room: 0, marks: nil}

	for idx := max(cell.opStart, 0); idx <= cell.opEnd && idx < len(res.Ops); idx++ {
		if paintOp := &res.Ops[idx]; paintOp.Kind == OpText && paintOp.RotateDeg == 0 && !paintOp.Fixed {
			text.lines = append(text.lines, idx)
		}
	}

	if len(text.lines) == 0 {
		return nil
	}

	slices.SortStableFunc(text.lines, func(left, right int) int {
		return cmp.Compare(res.Ops[left].Y, res.Ops[right].Y)
	})

	for _, idx := range text.lines {
		text.ys = append(text.ys, res.Ops[idx].Y)
	}

	text.readMarks(res, cell)

	return text
}

func (text *cellText) readMarks(res *Result, cell *box) {
	for idx := max(cell.opStart, 0); idx <= cell.opEnd && idx < len(res.Ops); idx++ {
		if pos, ok := text.markedLine(res, &res.Ops[idx]); ok {
			text.marks = append(text.marks, lineMark{op: idx, line: pos, offset: res.Ops[idx].Y - text.ys[pos]})
		}
	}
}

// markedLine finds the line a link, underline or inline fill belongs to. It
// must lie within that line's text, which the cell's own borders do not.
func (text *cellText) markedLine(res *Result, mark *Op) (int, bool) {
	if mark.Kind != OpLinkURI && mark.Kind != OpLine && mark.Kind != OpFillRect && mark.Kind != OpStrokeRect {
		return 0, false
	}

	size := res.Ops[text.lines[0]].Size
	pos, _ := slices.BinarySearch(text.ys, mark.Y-size/2)

	for ; pos < len(text.ys) && text.ys[pos] <= mark.Y+size; pos++ {
		line := &res.Ops[text.lines[pos]]
		if mark.H <= 2*line.Size && mark.X >= line.X-1 && mark.X+mark.W <= line.X+line.W+1 {
			return pos, true
		}
	}

	return 0, false
}

func noteRowBelow(res *Result, table *box, text *cellText, next int) {
	if text == nil || next >= len(table.rows) {
		return
	}

	if _, _, top, _, ok := rowPaintBand(table.rows[next], res); ok {
		text.below, text.room = table.rows[next], top-text.ys[len(text.ys)-1]
	}
}

// maxLineSqueeze is the most one line gap may close, in font sizes, so that
// only leading is taken.
const maxLineSqueeze = 0.15

// squeezePasses bounds the search for a line gap that ends the text in place.
const squeezePasses = 8

// flowCellLines lays one cell's text out again from its first line, with the
// line spacing it had. Each page break leaves part of a line blank, which would
// end the text below its cell, so the line gaps close up to win that back.
func flowCellLines(res *Result, text *cellText, contentH float64) {
	target := lowestBaseline(res, text)
	gaps := 0

	for pos := 1; pos < len(text.ys); pos++ {
		if text.ys[pos] > text.ys[pos-1]+layoutCoordEpsilon {
			gaps++
		}
	}

	limit := res.Ops[text.lines[0]].Size * maxLineSqueeze
	squeeze := 0.0

	for pass := 0; ; pass++ {
		over := placeLines(res, text, squeeze, contentH) - target
		if over <= layoutCoordEpsilon || gaps == 0 || squeeze >= limit || pass == squeezePasses {
			break
		}

		squeeze = min(limit, squeeze+over/float64(gaps))
	}

	for _, mark := range text.marks {
		paintOp := &res.Ops[mark.op]
		shiftOpY(paintOp, res.Ops[text.lines[mark.line]].Y+mark.offset-paintOp.Y)
	}
}

// lowestBaseline is how far down the last line may go and keep what is under
// the cell clear. Without a row below, the text may not grow past its laid-out
// height.
func lowestBaseline(res *Result, text *cellText) float64 {
	if text.below != nil {
		if _, _, top, _, ok := rowPaintBand(text.below, res); ok {
			return top - text.room
		}
	}

	return res.Ops[text.lines[0]].Y + text.ys[len(text.ys)-1] - text.ys[0]
}

// placeLines puts every line below the one before it, closing each gap by
// squeeze. A line that does not fit its page's free area moves down, and the
// later lines follow. It returns the last baseline.
func placeLines(res *Result, text *cellText, squeeze, contentH float64) float64 {
	prev := 0.0

	for pos, idx := range text.lines {
		line := &res.Ops[idx]

		if pos > 0 {
			gap := text.ys[pos] - text.ys[pos-1]
			if gap > layoutCoordEpsilon {
				gap -= squeeze
			}

			shiftOpY(line, prev+gap-line.Y)
		}

		shiftOpY(line, linePush(res.repeatBands, line, contentH))
		prev = line.Y
	}

	return prev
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
