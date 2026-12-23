package pdfpaint

import (
	"math"
	"slices"
)

// float: footnote (CSS Generated Content for Paged Media 3, section 2).
//
// Blinkless leaves a superscript call in the flow and lays each footnote body
// out after the document, as a child of the root box. The bodies are lifted
// off before pagination and put at the foot of their call's page afterwards,
// under a separator line:
//
//   - footnote-display block stacks bodies; inline and compact share a line
//     when one-line bodies fit side by side.
//   - footnote-policy auto splits a body that does not fit and carries the
//     rest to the next page. line moves the call's line to the next page
//     instead, and block moves the whole paragraph.
//
// Not covered: @footnote, ::footnote-call and ::footnote-marker author rules.

const (
	footnoteFloatValue   = "footnote"
	footnoteDisplayBlock = "block"
	footnotePolicyLine   = namedFlowKeywordLine
	footnotePolicyBlock  = "block"

	// footnoteSepSpace is the room above the first body for the separator.
	footnoteSepSpace  = 6.0
	footnoteSepInsetY = 2.0
	footnoteSepWidth  = 0.5
	footnoteRowGap    = 2.0
	footnoteColumnGap = 8.0
	// footnoteAscent and footnoteDescent bound a text op around its baseline,
	// as shares of the font size.
	footnoteAscent   = 0.9
	footnoteDescent  = 0.25
	footnoteMaxPages = 100000
	footnoteHalf     = 0.5
)

// footnoteNote is one lifted body. Its ops keep their layout coordinates.
type footnoteNote struct {
	box    *box
	number int
	ops    []Op
	top    float64 // the body's layout top; the box moves when placed
}

// footnotePart is the piece of a body that goes on one page: the ops between
// from and to below the body's top.
type footnotePart struct {
	note     *footnoteNote
	from, to float64
	x, y     float64 // place in the area
}

type footnoteSet struct {
	notes  []*footnoteNote
	placed [][]Op // per note, in page coordinates
	seps   []Op
}

func isFootnoteBox(boxNode *box) bool {
	return boxNode != nil && boxNode.style != nil && boxNode.style.Float == footnoteFloatValue
}

// liftFootnotes takes the footnote bodies out of the display list and box
// tree, so pagination sees only the body text and its calls.
func liftFootnotes(res *Result) {
	if res == nil || res.root == nil || res.footnotes != nil ||
		!slices.ContainsFunc(res.root.children, isFootnoteBox) {
		return
	}

	set := &footnoteSet{notes: nil, placed: nil, seps: nil}
	lifted := make([]bool, len(res.Ops))
	gone := map[*box]bool{}
	children := make([]*box, 0, len(res.root.children))

	for _, child := range res.root.children {
		if !isFootnoteBox(child) {
			children = append(children, child)

			continue
		}

		set.notes = append(set.notes, liftNote(res, child, len(set.notes)+1, lifted))
		markSubtree(child, gone)
	}

	kept := res.Ops[:0]

	for i := range res.Ops {
		if !lifted[i] {
			kept = append(kept, res.Ops[i])
		}
	}

	res.Ops = kept
	res.root.children = children
	res.root.opEnd = len(kept) - 1
	res.root.height = set.notes[0].top - res.root.y
	res.boxes = slices.DeleteFunc(slices.Clone(res.boxes), func(b *box) bool { return gone[b] })
	res.footnotes = set
	releaseFlowIndex(res)
}

// liftNote copies one body's ops and marks them as taken.
func liftNote(res *Result, body *box, number int, lifted []bool) *footnoteNote {
	note := &footnoteNote{box: body, number: number, ops: nil, top: body.y}

	if body.opStart < 0 || body.opEnd < body.opStart || body.opEnd >= len(res.Ops) {
		return note
	}

	note.ops = slices.Clone(res.Ops[body.opStart : body.opEnd+1])

	for i := body.opStart; i <= body.opEnd; i++ {
		lifted[i] = true
	}

	return note
}

func markSubtree(root *box, marked map[*box]bool) {
	var subtree []*box

	flattenBoxes(root, &subtree)

	for _, inner := range subtree {
		marked[inner] = true
	}
}

// footnoteExtent returns the top and bottom of one op.
func footnoteExtent(op *Op) (float64, float64) {
	if op.Kind == OpText || op.Kind == OpBullet {
		return op.Y - op.Size*footnoteAscent, op.Y + max(op.InkDescent, op.Size*footnoteDescent)
	}

	return op.Y, op.Y + op.H
}

// footnoteBackdrop reports an op that may cross a page line: it is split
// later, so it neither forces a cut nor follows one unless it starts below.
func footnoteBackdrop(op *Op) bool {
	return isSplittable(op) || op.Grid != nil || isFlowBackground(op)
}

// rows returns the bottom of each text line, measured from the body's top.
func (n *footnoteNote) rows() []float64 {
	var tops []float64

	for i := range n.ops {
		if n.ops[i].Kind == OpText {
			top, _ := footnoteExtent(&n.ops[i])
			tops = append(tops, top-n.top)
		}
	}

	slices.Sort(tops)

	var ends []float64

	for i := 1; i < len(tops); i++ {
		if tops[i]-tops[i-1] > 1 {
			ends = append(ends, tops[i])
		}
	}

	return append(ends, n.box.height)
}

// fit returns how far down the body can be taken within room, and whether
// that takes at least one more line than from.
func (n *footnoteNote) fit(from, room float64) (float64, bool) {
	reach := from

	for _, end := range n.rows() {
		if end > from && end-from <= room+layoutCoordEpsilon {
			reach = end
		}
	}

	return reach, reach > from
}

// sharesLine reports a one-line inline or compact body.
func (n *footnoteNote) sharesLine() bool {
	display := n.box.style.FootnoteDisplay

	return display != "" && display != footnoteDisplayBlock && len(n.rows()) == 1
}

// arrangeFootnotes places the parts of one area and returns its height.
func arrangeFootnotes(parts []footnotePart, width float64) float64 {
	if len(parts) == 0 {
		return 0
	}

	top, lineH, nextX := 0.0, 0.0, 0.0

	for idx := range parts {
		part := &parts[idx]
		height := part.to - part.from
		inline := part.note.sharesLine()

		if inline && nextX > 0 && nextX+part.note.box.w <= width+layoutCoordEpsilon {
			part.x, part.y = nextX, top
			nextX += part.note.box.w + footnoteColumnGap
			lineH = max(lineH, height)

			continue
		}

		if idx > 0 {
			top += lineH + footnoteRowGap
		}

		part.x, part.y = 0, top
		lineH, nextX = height, 0

		if inline {
			nextX = part.note.box.w + footnoteColumnGap
		}
	}

	return footnoteSepSpace + top + lineH
}

// footnotePager walks the pages, filling each footnote area.
type footnotePager struct {
	res      *Result
	contentH float64
	next     int            // first note whose call has no page yet
	carried  []footnotePart // rest of split bodies, in order
	shifted  bool           // body text has moved, so later pages need checks
}

// call returns the op index of a note's call, or -1.
func (p *footnotePager) call(number int) int {
	for i := range p.res.Ops {
		if got, _ := p.res.Ops[i].footnoteCall(); got == number {
			return i
		}
	}

	return -1
}

// paragraphTop is the top of the innermost block holding the op.
func (p *footnotePager) paragraphTop(opIdx int, fallback float64) float64 {
	top := fallback

	for _, boxNode := range p.res.boxes {
		if boxNode.style != nil && boxNode.style.Display != floatRefInline &&
			boxNode.opStart <= opIdx && opIdx <= boxNode.opEnd {
			top = boxNode.y // document order: the last match is innermost
		}
	}

	return top
}

// room is the height left for one more body on a page whose body text must
// stay above floor.
func (p *footnotePager) room(used []footnotePart, floor, bottom float64) float64 {
	height := arrangeFootnotes(used, p.res.Width)
	if height == 0 {
		height = footnoteSepSpace
	} else {
		height += footnoteRowGap
	}

	return bottom - floor - height
}

// fillCarried takes the rest of split bodies and reports whether all fit.
func (p *footnotePager) fillCarried(parts *[]footnotePart, top, bottom float64) bool {
	for len(p.carried) > 0 {
		part := p.carried[0]

		reach, ok := part.note.fit(part.from, p.room(*parts, top, bottom))
		if !ok {
			if len(*parts) > 0 {
				return false
			}

			reach = part.to // one line taller than a page: let it overflow
		}

		taken := part
		taken.to = reach
		*parts = append(*parts, taken)

		if reach < part.to-layoutCoordEpsilon {
			p.carried[0].from = reach

			return false
		}

		p.carried = p.carried[1:]
	}

	return true
}

// callSpan is where a note's call sits.
type callSpan struct {
	idx         int // op index, or -1
	top, bottom float64
}

func (p *footnotePager) callSpan(number int, pageTop float64) callSpan {
	span := callSpan{idx: p.call(number), top: pageTop, bottom: pageTop}
	if span.idx < 0 {
		return span
	}

	call := &p.res.Ops[span.idx]
	_, rise := call.footnoteCall()
	span.top = call.Y - rise
	span.bottom = span.top + max(call.H, rise+call.Size*footnoteDescent)

	return span
}

// moveFrom returns the Y to push to the next page so a call that cannot keep
// its body moves with it, or false when the body is to be split instead.
func (p *footnotePager) moveFrom(note *footnoteNote, call callSpan, pageTop float64, some bool) (float64, bool) {
	policy := note.box.style.FootnotePolicy
	keep := (policy == footnotePolicyLine || policy == footnotePolicyBlock) &&
		note.box.height+footnoteSepSpace+(call.bottom-call.top) <= p.contentH

	if (!keep && some) || call.top <= pageTop+layoutCoordEpsilon {
		return 0, false
	}

	if keep && policy == footnotePolicyBlock {
		if para := p.paragraphTop(call.idx, call.top); para > pageTop+layoutCoordEpsilon {
			return para, true
		}
	}

	return call.top, true
}

// fill collects the parts of one page and the Y from which its body text must
// move to the next page, or +Inf. Calls at or below limit belong to a later
// page.
func (p *footnotePager) fill(top, bottom, limit float64) ([]footnotePart, float64) {
	var parts []footnotePart

	if !p.fillCarried(&parts, top, bottom) {
		return parts, math.Inf(1)
	}

	for p.next < len(p.res.footnotes.notes) {
		note := p.res.footnotes.notes[p.next]
		whole := footnotePart{note: note, from: 0, to: note.box.height, x: 0, y: 0}

		call := p.callSpan(note.number, top)
		if call.idx >= 0 && call.top >= limit-layoutCoordEpsilon {
			break
		}

		free := p.room(parts, max(call.bottom, top), bottom)
		if whole.to <= free+layoutCoordEpsilon {
			parts = append(parts, whole)
			p.next++

			continue
		}

		reach, some := note.fit(0, free)
		if from, move := p.moveFrom(note, call, top, some); move {
			return parts, from
		}

		p.next++

		if some {
			head := whole
			head.to = reach
			parts = append(parts, head)
			whole.from = reach
		}

		if whole.from < whole.to-layoutCoordEpsilon {
			p.carried = append(p.carried, whole)

			break
		}
	}

	return parts, math.Inf(1)
}

// footnoteMiddle places an op above or below a cut.
func footnoteMiddle(paintOp *Op) float64 {
	top, bottom := footnoteExtent(paintOp)

	return (top + bottom) * footnoteHalf
}

// movesFrom reports whether a push from cut carries the op.
func movesFrom(paintOp *Op, cut float64) bool {
	middle := footnoteMiddle(paintOp)
	if footnoteBackdrop(paintOp) {
		middle = paintOp.Y
	}

	return !paintOp.Fixed && paintOp.Kind != opKindNoop && middle >= cut-layoutCoordEpsilon
}

// forcedShift is how far content after a forced break must move: nothing,
// unless what moved would now share its page, when it takes a new one.
func (p *footnotePager) forcedShift(cut, forced, delta float64) float64 {
	segment := cut

	for i := range p.res.Ops {
		if paintOp := &p.res.Ops[i]; movesFrom(paintOp, cut) && paintOp.Y < forced-layoutCoordEpsilon {
			_, bottom := footnoteExtent(paintOp)
			segment = max(segment, bottom)
		}
	}

	if segment+delta > forced+layoutCoordEpsilon {
		return p.contentH
	}

	return 0
}

// push moves body content from cut down to the next page top.
func (p *footnotePager) push(cut, bottom float64) {
	delta := bottom - cut
	forced := nextForcedBreakY(p.res, cut)
	after := 0.0

	if !math.IsInf(forced, 1) {
		after = p.forcedShift(cut, forced, delta)
	}

	shift := func(y float64) float64 {
		if y >= forced-layoutCoordEpsilon {
			return after
		}

		return delta
	}

	for i := range p.res.Ops {
		if movesFrom(&p.res.Ops[i], cut) {
			shiftOpY(&p.res.Ops[i], shift(p.res.Ops[i].Y))
		}
	}

	for _, boxNode := range p.res.boxes {
		if boxNode.y >= cut-layoutCoordEpsilon {
			boxNode.y += shift(boxNode.y)
		}
	}

	p.shifted = true
}

// cutAt returns the top of the highest line on the page that reaches below
// limit, or +Inf.
func (p *footnotePager) cutAt(top, bottom, limit float64) float64 {
	cut := math.Inf(1)

	for i := range p.res.Ops {
		paintOp := &p.res.Ops[i]
		if paintOp.Fixed || paintOp.Kind == opKindNoop || footnoteBackdrop(paintOp) {
			continue
		}

		opTop, opBottom := footnoteExtent(paintOp)
		if middle := footnoteMiddle(paintOp); middle > top && middle < bottom && opBottom > limit+layoutCoordEpsilon {
			cut = min(cut, opTop)
		}
	}

	return cut
}

func (p *footnotePager) bodyBottom() float64 {
	bottom := 0.0

	for i := range p.res.Ops {
		if !p.res.Ops[i].Fixed && p.res.Ops[i].Kind != opKindNoop {
			bottom = max(bottom, p.res.Ops[i].Y)
		}
	}

	return bottom
}

// emit copies one part's ops to its place on the page.
func (p *footnotePager) emit(part footnotePart, areaTop float64) {
	set := p.res.footnotes
	note := part.note
	last := part.to >= note.box.height-layoutCoordEpsilon
	deltaY := areaTop + footnoteSepSpace + part.y - (note.top + part.from)

	for _, paintOp := range note.ops {
		middle := footnoteMiddle(&paintOp) - note.top
		if (part.from > 0 && middle < part.from) || (!last && middle >= part.to) {
			continue
		}

		if paintOp.Grid != nil {
			grid := *paintOp.Grid
			grid.Segs = slices.Clone(grid.Segs)
			paintOp.Grid = &grid
		}

		shiftOpY(&paintOp, deltaY)
		shiftOpX(&paintOp, part.x)
		set.placed[note.number-1] = append(set.placed[note.number-1], paintOp)
	}

	if part.from == 0 {
		shiftBoxGeometry(note.box, part.x, deltaY)
	}
}

// placeFootnotes puts the lifted bodies on their pages, once, and returns them
// to the display list and box tree.
func placeFootnotes(res *Result, contentH float64) {
	if res == nil || res.footnotes == nil || res.footnotes.placed != nil || contentH <= 0 {
		return
	}

	res.footnotes.placed = make([][]Op, len(res.footnotes.notes))
	lastBottom := paginateFootnotes(res, contentH)
	restoreFootnotes(res, lastBottom)
	releaseFlowIndex(res)
	ensureFlowIndex(res, contentH)
}

// paginateFootnotes walks the pages until every body is placed and returns the
// bottom of the last page holding an area.
func paginateFootnotes(res *Result, contentH float64) float64 {
	set := res.footnotes
	pager := &footnotePager{res: res, contentH: contentH, next: 0, carried: nil, shifted: false}
	lastBottom := 0.0

	for page := range footnoteMaxPages {
		top := float64(page) * contentH
		bottom := top + contentH
		pending := pager.next < len(set.notes) || len(pager.carried) > 0

		if !pending && (!pager.shifted || pager.bodyBottom() < top) {
			break
		}

		if areaTop, ok := pager.page(top, bottom); ok {
			set.seps = append(set.seps, Op{ //nolint:exhaustruct // separator line
				Kind: OpLine, Y: areaTop + footnoteSepInsetY, W: res.Width, Width: footnoteSepWidth,
			})
			lastBottom = bottom
		}
	}

	return lastBottom
}

// page fills one page's area, moving body text out of its way, and returns the
// area's top. When orphans or widows move the break up, the area is filled
// again, so that the notes of the lines that left follow them.
func (p *footnotePager) page(top, bottom float64) (float64, bool) {
	next, carried := p.next, slices.Clone(p.carried)
	limit := bottom

	var (
		parts       []footnotePart
		height, cut float64
	)

	for {
		p.next, p.carried = next, slices.Clone(carried)
		parts, cut = p.fill(top, bottom, limit)
		height = arrangeFootnotes(parts, p.res.Width)

		if height <= 0 && !p.shifted && math.IsInf(cut, 1) && limit >= bottom {
			break
		}

		cut = min(limit, cut, p.cutAt(top, bottom, bottom-height))
		if cut >= bottom {
			break
		}

		kept := p.keepLines(top, cut)
		if kept >= cut-layoutCoordEpsilon {
			p.push(cut, bottom)

			break
		}

		limit = kept
	}

	if height == 0 {
		return 0, false
	}

	areaTop := max(top, bottom-height)

	for _, part := range parts {
		p.emit(part, areaTop)
	}

	return areaTop, true
}

// restoreFootnotes appends the placed ops and returns the bodies to the tree,
// each with a contiguous op range.
func restoreFootnotes(res *Result, lastBottom float64) {
	set := res.footnotes

	for i, note := range set.notes {
		note.box.opStart = len(res.Ops)
		res.Ops = append(res.Ops, set.placed[i]...)
		note.box.opEnd = len(res.Ops) - 1
		res.root.children = append(res.root.children, note.box)
		flattenBoxes(note.box, &res.boxes)
	}

	res.Ops = append(res.Ops, set.seps...)
	res.root.opEnd = len(res.Ops) - 1
	res.root.height = max(res.root.height, lastBottom-res.root.y)
}
