package pdfpaint

import (
	"context"
	"strings"
	"unicode"
)

// verticalRunDeg is the rotation Blinkless gives a vertical writing-mode run.
const verticalRunDeg = -90

// keepVerticalTextBoxes moves a box holding vertical writing-mode text to the
// next page when a run would cross the page foot. Such a run reads downward,
// so its length, not its line height, decides whether it fits, and it cannot
// be split mid glyph. The whole box moves so its frame stays with the text. A
// box taller than a page stays put; continueTallVerticalRuns breaks its runs.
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

// continueTallVerticalRuns breaks each run still crossing a page foot between
// two words and continues it at the top of the next page. It runs after all
// flow shifts, so the break positions are final. Boxes that grow push what
// follows down, so that text is snapped to the pages again.
func continueTallVerticalRuns(ctx context.Context, res *Result, contentH float64) error {
	if res == nil || res.root == nil || contentH <= 0 {
		return nil
	}

	count := len(res.Ops)
	boxes, ends := splitVerticalRuns(res, contentH)

	if len(res.Ops) == count {
		return nil
	}

	invalidateFlowIndex(res)

	grew := false
	for _, boxNode := range boxes {
		grew = growVerticalBox(res, boxNode, ends[boxNode]) || grew
	}

	if !grew {
		return nil
	}

	return snapCrossingTextOps(ctx, res, contentH, false)
}

// splitVerticalRuns splits the crossing runs. It returns the boxes holding
// them in document order and the lowest run end in each.
func splitVerticalRuns(res *Result, contentH float64) ([]*box, map[*box]float64) {
	ends := make(map[*box]float64)

	var boxes []*box

	for idx := range len(res.Ops) {
		// Table rows that fit a page have moved whole by now, so a run still
		// crossing sits in a row taller than the page.
		if !verticalRunCrosses(&res.Ops[idx], contentH) {
			continue
		}

		last := idx
		// Continuations are appended and checked in turn.
		for verticalRunCrosses(&res.Ops[last], contentH) && splitVerticalRun(res, last, contentH) {
			last = len(res.Ops) - 1
		}

		path := make([]*box, 0, flexLineItemPathCap)
		if !snapOpBoxPath(res.root, idx, &path) {
			continue
		}

		boxNode := path[len(path)-1]
		if _, seen := ends[boxNode]; !seen {
			boxes = append(boxes, boxNode)
		}

		ends[boxNode] = max(ends[boxNode], res.Ops[last].Y+res.Ops[last].W)
	}

	return boxes, ends
}

// growVerticalBox lengthens a box whose continued runs now end below it, since
// each page break leaves part of a line blank, and moves what follows down.
// Inside a table the whole table's rules stretch, so the row stays framed.
func growVerticalBox(res *Result, boxNode *box, end float64) bool {
	bottom := boxNode.y + boxNode.height
	grow := end - bottom

	if grow <= layoutCoordEpsilon {
		return false
	}

	framed := boxNode
	if table := enclosingTable(res.root, boxNode.opStart); table != nil {
		framed = table
	}

	for idx := framed.opStart; idx <= framed.opEnd && idx < len(res.Ops); idx++ {
		stretchRules(&res.Ops[idx], bottom, grow)
	}

	for idx := range res.Ops {
		if res.Ops[idx].Y > bottom-layoutCoordEpsilon {
			shiftFlowY(res, idx, idx, bottom-layoutCoordEpsilon, grow)

			break
		}
	}

	boxNode.height += grow
	if framed != boxNode {
		framed.height += grow
	}

	return true
}

// stretchRules lengthens fills, borders and grid lines that reach bottom. Ones
// starting below it move with the flow instead.
func stretchRules(paintOp *Op, bottom, grow float64) {
	edge := bottom - layoutCoordEpsilon
	if paintOp.Grid == nil {
		if isSplittable(paintOp) && reaches(paintOp.Y, paintOp.H, edge) {
			paintOp.H += grow
		}

		return
	}

	if paintOp.Y >= edge {
		return // the whole grid moves with the flow
	}

	if reaches(paintOp.Y, paintOp.H, edge) {
		paintOp.H += grow
	}

	for idx := range paintOp.Grid.Segs {
		seg := &paintOp.Grid.Segs[idx]
		if seg.Y >= edge {
			seg.Y += grow
		} else if reaches(seg.Y, seg.H, edge) {
			seg.H += grow
		}
	}
}

// reaches reports a rule starting above edge that runs down to it.
func reaches(top, height, edge float64) bool {
	return height > 0 && top < edge && top+height >= edge
}

// enclosingTable is the outermost table painting op idx, or nil.
func enclosingTable(root *box, idx int) *box {
	path := make([]*box, 0, flexLineItemPathCap)
	if !snapOpBoxPath(root, idx, &path) {
		return nil
	}

	for _, boxNode := range path {
		if boxNode.kind == boxKindTable {
			return boxNode
		}
	}

	return nil
}

// splitVerticalRun keeps the words of run idx that fit above the page foot and
// appends the rest as a new run on the next page. It reports false when there
// is no word break that helps.
func splitVerticalRun(res *Result, idx int, contentH float64) bool {
	run := res.Ops[idx]

	page, found := checkedFlowPageOfY(run.Y, contentH)
	full := runAdvance(&run, run.Text)

	if !found || full <= 0 || page >= maxFlowPageIndex {
		return false
	}

	pageEnd := float64(page+1) * contentH
	// The laid-out length includes spacing and condensing; scale to it.
	scale := run.W / full
	cut := 0

	for _, end := range breakOffsets(run.Text) {
		if run.Y+runAdvance(&run, strings.TrimRight(run.Text[:end], " "))*scale > pageEnd {
			break
		}

		cut = end
	}

	// Not even one word fits: move the whole run, unless it starts the page.
	if cut == 0 {
		if run.Y-float64(page)*contentH <= layoutEpsilon {
			return false
		}
	}

	rest := run
	rest.opExtra = cloneOpExtra(run.opExtra)
	rest.Text = run.Text[cut:]
	rest.W = runAdvance(&run, rest.Text) * scale
	rest.Y = pageEnd
	res.Ops = append(res.Ops, rest)

	res.Ops[idx].Text = strings.TrimRight(run.Text[:cut], " ")
	res.Ops[idx].W = runAdvance(&run, res.Ops[idx].Text) * scale

	return true
}

// Punctuation that may not start, or end, a CJK line.
const (
	noLineStart = "、。，．：；！？）］｝〉》」』】"
	noLineEnd   = "（［｛〈《「『【"
)

// breakOffsets lists the byte offsets where a column may break: after a space,
// and between characters when either side is CJK.
func breakOffsets(text string) []int {
	var out []int

	prev := rune(0)

	for offset, char := range text {
		cjk := (isCJK(prev) || isCJK(char)) && char != ' ' &&
			!strings.ContainsRune(noLineStart, char) && !strings.ContainsRune(noLineEnd, prev)
		if offset > 0 && (prev == ' ' || cjk) {
			out = append(out, offset)
		}

		prev = char
	}

	return out
}

func isCJK(char rune) bool {
	return unicode.In(char, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		char >= 0x3000 && char <= 0x303F || char >= 0xFF00 && char <= 0xFF60
}

// runAdvance is the unspaced advance of text in the run's font and size.
func runAdvance(run *Op, text string) float64 {
	if run.Font == nil {
		return 0
	}

	total := 0.0
	for _, char := range text {
		total += run.Font.AdvanceInPoints(char, run.Size)
	}

	return total
}
