package pdfpaint

import (
	"context"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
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
// flow shifts, so the break positions are final. A box that grows pushes what
// follows down, so that text is snapped to the pages again.
func continueTallVerticalRuns(ctx context.Context, res *Result, contentH float64) error {
	if res == nil || res.root == nil || contentH <= 0 {
		return nil
	}

	count := len(res.Ops) // continuations are appended after these
	grew := false

	// One box at a time: its growth moves the boxes below before they split.
	for idx := range count {
		// Table rows that fit a page have moved whole by now, so a run still
		// crossing sits in a row taller than the page.
		if verticalRunCrosses(&res.Ops[idx], contentH) {
			grew = continueVerticalBox(res, idx, count, contentH) || grew
		}
	}

	if len(res.Ops) == count {
		return nil
	}

	invalidateFlowIndex(res)

	if !grew {
		return nil
	}

	return snapCrossingTextOps(ctx, res, contentH, false)
}

// continueVerticalBox splits every crossing run of the box holding op idx and
// grows the box to hold them. It reports whether the box grew.
func continueVerticalBox(res *Result, idx, count int, contentH float64) bool {
	path := make([]*box, 0, flexLineItemPathCap)
	if !snapOpBoxPath(res.root, idx, &path) {
		return false
	}

	boxNode := path[len(path)-1]
	for runIdx := idx; runIdx <= boxNode.opEnd && runIdx < count; runIdx++ {
		if verticalRunCrosses(&res.Ops[runIdx], contentH) {
			splitColumnRun(res, runIdx, min(boxNode.opEnd, count-1), contentH)
		}
	}

	end := columnsEnd(res.Ops, boxNode, count)

	// The continuations are part of the box: they must not move as the flow
	// below it does.
	continued := slices.Clone(res.Ops[count:])
	res.Ops = res.Ops[:count]

	invalidateFlowIndex(res)

	// The box's own runs stay where the split put them.
	placed := verticalRunTops(res.Ops, boxNode)
	grew := growVerticalBox(res, boxNode, end)

	for idx, top := range placed {
		shiftOpY(&res.Ops[idx], top-res.Ops[idx].Y)
	}

	res.Ops = append(res.Ops, continued...)

	return grew
}

// columnsEnd is the lowest end of the box's vertical runs, including the
// continuations appended from count on.
func columnsEnd(ops []Op, boxNode *box, count int) float64 {
	end := 0.0

	for idx := max(boxNode.opStart, 0); idx < len(ops); idx++ {
		inBox := idx <= boxNode.opEnd || idx >= count
		if paintOp := &ops[idx]; inBox && paintOp.Kind == OpText && paintOp.RotateDeg == verticalRunDeg {
			end = max(end, paintOp.Y+paintOp.W)
		}
	}

	return end
}

// verticalRunTops maps the box's vertical runs to their positions.
func verticalRunTops(ops []Op, boxNode *box) map[int]float64 {
	tops := make(map[int]float64)

	for idx := max(boxNode.opStart, 0); idx <= boxNode.opEnd && idx < len(ops); idx++ {
		if ops[idx].Kind == OpText && ops[idx].RotateDeg == verticalRunDeg {
			tops[idx] = ops[idx].Y
		}
	}

	return tops
}

// splitColumnRun breaks a crossing run over as many pages as it needs, and
// moves the later runs of its column down by the room left blank. A column has
// several runs where the font or style changes.
func splitColumnRun(res *Result, runIdx, lastRun int, contentH float64) {
	for part := runIdx; verticalRunCrosses(&res.Ops[part], contentH); part = len(res.Ops) - 1 {
		was := res.Ops[part]
		full := runAdvance(&was, was.Text)

		if !splitVerticalRun(res, part, contentH) {
			return
		}

		rest := &res.Ops[len(res.Ops)-1]
		// Where the rest would have started had the run not broken.
		from := was.Y + runAdvance(&was, was.Text[:len(was.Text)-len(rest.Text)])*was.W/full
		shiftColumn(res.Ops[runIdx+1:lastRun+1], rest, from, rest.Y-from)
	}
}

// shiftColumn moves the vertical runs of rest's column starting at or after
// from. Runs of one column share a baseline, give or take their fonts.
func shiftColumn(ops []Op, rest *Op, from, deltaY float64) {
	for i := range ops {
		paintOp := &ops[i]
		if paintOp.Kind == OpText && paintOp.RotateDeg == verticalRunDeg &&
			math.Abs(paintOp.X-rest.X) < rest.Size/2 && paintOp.Y >= from-layoutCoordEpsilon {
			shiftOpY(paintOp, deltaY)
		}
	}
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
	fits := func(end int) bool {
		return run.Y+runAdvance(&run, strings.TrimRight(run.Text[:end], " "))*scale <= pageEnd
	}
	graphemes := graphemeOffsets(run.Text)
	breaks := breakOffsets(run.Text, graphemes)
	cut := lastFitting(breaks, fits)

	// A word longer than a page fits no column, so it breaks between
	// characters, as overflow-wrap would.
	if cut == 0 {
		word := run.Text
		if len(breaks) > 0 {
			word = run.Text[:breaks[0]]
		}

		if runAdvance(&run, strings.TrimRight(word, " "))*scale > contentH {
			cut = lastFitting(graphemes, fits)
		}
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

// lastFitting is the last offset that fits, or 0.
func lastFitting(offsets []int, fits func(int) bool) int {
	cut := 0

	for _, end := range offsets {
		if !fits(end) {
			break
		}

		cut = end
	}

	return cut
}

// graphemeOffsets lists the byte offsets between grapheme clusters.
func graphemeOffsets(text string) []int {
	var (
		seg segmenter.Segmenter
		out []int
	)

	seg.Init([]rune(text))

	offset := 0

	for clusters := seg.GraphemeIterator(); clusters.Next(); {
		offset += len(string(clusters.Grapheme().Text))
		if offset < len(text) {
			out = append(out, offset)
		}
	}

	return out
}

// breakOffsets lists the cluster offsets where a column may break: after a
// space, and between characters when either side is CJK.
func breakOffsets(text string, graphemes []int) []int {
	var out []int

	for _, offset := range graphemes {
		prev, _ := utf8.DecodeLastRuneInString(text[:offset])
		char, _ := utf8.DecodeRuneInString(text[offset:])
		cjk := (isCJK(prev) || isCJK(char)) && char != ' ' &&
			!strings.ContainsRune(noLineStart, char) && !strings.ContainsRune(noLineEnd, prev)

		if prev == ' ' || cjk {
			out = append(out, offset)
		}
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
