package pdfpaint

import "math"

// Footnote consumers for CSS Generated Content for Paged Media 3,
// section 2 (float: footnote, footnote-display, footnote-policy).
//
// Upstream subset statement (blinkless internal/layout/footnote.go):
// float: footnote elements are collected in document order, the used
// footnote-display/footnote-policy values are reported per footnote, and
// footnotes are grouped by policy for a host list. Upstream has no
// footnote area and no page splitter, so the used values move no box
// there; footnote content stays in normal flow at its DOM position.
//
// This local port keeps that collector and grouping, and adds the
// smallest honest placement that fits the owned pagination seam
// (splitCrossingRects, called once per Paint):
//
//   - footnote-display block: the note starts on its own line (shifted
//     one line step below a same-line predecessor).
//   - footnote-display inline: the note flows after same-line text.
//   - footnote-display compact: inline when the note fits after the
//     same-line predecessor on the page, otherwise block.
//   - footnote-policy block: a group that would straddle a page
//     boundary moves whole to the next page when it fits one page.
//   - footnote-policy auto/line: no forcing; the note may split. A
//     note earlier pagination pushed whole to a page top gets its
//     first line back on the previous page when that slot is free.
//
// Per-page footnote area (footnote_area.go, upstream follow-up seam):
// block-display notes collect at the bottom of their call page above
// the bottom margin, under a separator line, and body ops at or below
// the reserved area top shift down so notes never overlap body text.
// Inline notes (and compact notes that fit the call line) keep the
// in-flow placement above with no area and no separator. Areas taller
// than one page, and call lines inside the reserved zone, fall back
// to the in-flow placement.
//
// Detection requires float: footnote to reach ResolvedStyle.Float.
// The handler (setFloatKeyword) and cascade gate
// (validFloatClearCascadeValue) live in shared files owned by the
// integrator; until they accept "footnote" this file finds no
// footnotes and changes nothing.
//
// Allocation: one census scan over the flat box list, then one
// collector slice allocated once per Paint when footnotes exist.
// No per-line allocation; grouping reuses index spans.

const (
	footnoteFloatValue     = "footnote"
	footnoteDisplayBlock   = "block"
	footnoteDisplayInline  = floatRefInline
	footnoteDisplayCompact = "compact"
	footnotePolicyAuto     = "auto"
	footnotePolicyLine     = namedFlowKeywordLine
	footnotePolicyBlock    = "block"
)

// footnoteItem is one collected footnote box in document order.
type footnoteItem struct {
	box     *box
	number  int
	display string
	policy  string
	// inline records that the note stayed on its call line, so the area
	// pass leaves it there.
	inline bool
}

// footnoteGroup is a span of collector items sharing one policy fate:
// consecutive block-policy notes merge into one group, every other
// note is a singleton group (upstream GroupFootnotesByPolicy).
type footnoteGroup struct {
	start, end int // item index range [start, end)
	block      bool
}

func footnoteUsedDisplay(style *ResolvedStyle) string {
	if style == nil {
		return footnoteDisplayBlock
	}

	switch style.FootnoteDisplay {
	case footnoteDisplayBlock, footnoteDisplayInline, footnoteDisplayCompact:
		return style.FootnoteDisplay
	default:
		return footnoteDisplayBlock
	}
}

func footnoteUsedPolicy(style *ResolvedStyle) string {
	if style == nil {
		return footnotePolicyAuto
	}

	switch style.FootnotePolicy {
	case footnotePolicyAuto, footnotePolicyLine, footnotePolicyBlock:
		return style.FootnotePolicy
	default:
		return footnotePolicyAuto
	}
}

func isFootnoteBox(boxNode *box) bool {
	return boxNode != nil && boxNode.style != nil && boxNode.style.Float == footnoteFloatValue
}

// collectFootnotes walks the box tree in document order collecting
// outermost float: footnote boxes. A footnote nested inside another
// footnote rides with its ancestor and is not collected separately.
func collectFootnotes(root *box, capacity int) []footnoteItem {
	items := make([]footnoteItem, 0, capacity)

	var walk func(boxNode *box, inside bool)

	walk = func(boxNode *box, inside bool) {
		if boxNode == nil {
			return
		}

		here := inside

		if !inside && isFootnoteBox(boxNode) {
			items = append(items, footnoteItem{
				box:     boxNode,
				number:  len(items) + 1,
				display: footnoteUsedDisplay(boxNode.style),
				policy:  footnoteUsedPolicy(boxNode.style),
				inline:  false,
			})
			here = true
		}

		for _, child := range boxNode.children {
			walk(child, here)
		}
	}
	walk(root, false)

	return items
}

// groupFootnotesByPolicy partitions items the upstream way: a run of
// consecutive block-policy notes is one keep-together group, each
// auto or line note is its own group. Spans alias the items slice, so
// grouping allocates only the span slice (once, capacity = items).
func groupFootnotesByPolicy(items []footnoteItem) []footnoteGroup {
	groups := make([]footnoteGroup, 0, len(items))
	start := -1

	flush := func(end int) {
		if start >= 0 {
			groups = append(groups, footnoteGroup{start: start, end: end, block: true})
			start = -1
		}
	}

	for idx := range items {
		if items[idx].policy != footnotePolicyBlock {
			flush(idx)
			groups = append(groups, footnoteGroup{start: idx, end: idx + 1, block: false})

			continue
		}

		if start < 0 {
			start = idx
		}
	}

	flush(len(items))

	return groups
}

// footnoteOpRange reports the valid op index range of a footnote box.
func footnoteOpRange(boxNode *box, opCount int) (int, int, bool) {
	if boxNode == nil || boxNode.opStart < 0 || boxNode.opEnd < boxNode.opStart || boxNode.opEnd >= opCount {
		return 0, 0, false
	}

	return boxNode.opStart, boxNode.opEnd, true
}

// footnoteLineStep returns one line step for a block display shift:
// the smallest positive gap between distinct op Y values in the
// range, falling back to the box height, then the first op height.
func footnoteLineStep(res *Result, boxNode *box) float64 {
	start, end, ok := footnoteOpRange(boxNode, len(res.Ops))
	if !ok {
		return 0
	}

	step := math.Inf(1)
	prevY := math.NaN()

	for idx := start; idx <= end; idx++ {
		opY := res.Ops[idx].Y
		if math.IsNaN(prevY) {
			prevY = opY

			continue
		}

		if gap := opY - prevY; gap > 1e-9 && gap < step {
			step = gap
		}

		if opY != prevY {
			prevY = opY
		}
	}

	if !math.IsInf(step, 1) {
		return step
	}

	if boxNode.height > 0 {
		return boxNode.height
	}

	return res.Ops[start].H
}

// sameLineEnd returns the right edge of the ops that share a footnote's first
// op Y, or zero when the line holds nothing else. The note floats ahead of its
// line, so text painted after it counts too; this note and the ones still to
// be placed (pending) do not.
func sameLineEnd(res *Result, pending []footnoteItem, lineY float64) float64 {
	skip := footnoteOpsMask(res, pending)
	end := 0.0

	for idx := range res.Ops {
		paintOp := &res.Ops[idx]
		if skip[idx] || paintOp.Fixed || paintOp.Kind == opKindNoop {
			continue
		}

		if math.Abs(paintOp.Y-lineY) > layoutCoordEpsilon {
			continue
		}

		if edge := paintOp.X + paintOp.W; edge > end {
			end = edge
		}
	}

	return end
}

// shiftFootnote moves one footnote box and every op in its range by
// (deltaX, deltaY). Boxes move with their ops so locations stay aligned.
func shiftFootnote(res *Result, boxNode *box, deltaX, deltaY float64) {
	if deltaX == 0 && deltaY == 0 {
		return
	}

	start, end, ok := footnoteOpRange(boxNode, len(res.Ops))
	if !ok {
		return
	}

	for idx := start; idx <= end; idx++ {
		if deltaX != 0 {
			shiftOpX(&res.Ops[idx], deltaX)
		}

		if deltaY != 0 {
			shiftOpY(&res.Ops[idx], deltaY)
		}
	}

	shiftBoxGeometry(boxNode, deltaX, deltaY)
}

// applyFootnoteDisplay performs the footnote-display used value for
// one note, in flow at the pagination seam. Inline and compact (when
// it fits) place the note after the text of its line; block (and a
// compact note that does not fit) drop it one line below them.
func applyFootnoteDisplay(res *Result, pending []footnoteItem) {
	item := &pending[0]
	boxNode := item.box

	start, _, ok := footnoteOpRange(boxNode, len(res.Ops))
	if !ok {
		return
	}

	lineY := res.Ops[start].Y
	lineEnd := sameLineEnd(res, pending, lineY)

	if lineEnd <= boxNode.x+1e-9 {
		// No same-line predecessor to flow after or break from: the
		// note already starts its own line at the flow position.
		return
	}

	inline := item.display == footnoteDisplayInline ||
		(item.display == footnoteDisplayCompact && lineEnd+boxNode.w <= res.Width+1e-9)

	if inline {
		item.inline = true

		shiftFootnote(res, boxNode, lineEnd-boxNode.x, 0)

		return
	}

	// Block: own line below the interrupted line. The following flow
	// content is not reflowed here; that needs the footnote area pass.
	if step := footnoteLineStep(res, boxNode); step > 0 {
		shiftFootnote(res, boxNode, 0, step)
	}
}

// applyFootnotePolicyBlock moves one block-policy group whole to the
// next page when its ops straddle a page boundary and the group fits
// a single page. A group taller than one page is left to split, so
// oversized notes terminate instead of shifting forever.
//
//nolint:cyclop // applyFootnotePolicyBlock keeps its decision branches together
func applyFootnotePolicyBlock(res *Result, items []footnoteItem, group footnoteGroup, contentH float64) {
	minY := math.Inf(1)
	maxBottom := math.Inf(-1)

	for idx := group.start; idx < group.end; idx++ {
		start, end, ok := footnoteOpRange(items[idx].box, len(res.Ops))
		if !ok {
			continue
		}

		for opIdx := start; opIdx <= end; opIdx++ {
			paintOp := &res.Ops[opIdx]
			if paintOp.Y < minY {
				minY = paintOp.Y
			}

			if bottom := paintOp.Y + paintOp.H; bottom > maxBottom {
				maxBottom = bottom
			}
		}
	}

	if math.IsInf(minY, 1) || math.IsInf(maxBottom, -1) {
		return
	}

	height := maxBottom - minY
	if height > contentH {
		return
	}

	firstPage, okFirst := checkedFlowPageOfY(minY, contentH)
	lastPage, okLast := checkedFlowPageOfY(maxBottom-blockStepEpsilon, contentH)

	if !okFirst || !okLast || firstPage == lastPage {
		return
	}

	deltaY := float64(firstPage+1)*contentH - minY
	if deltaY <= 0 {
		return
	}

	for idx := group.start; idx < group.end; idx++ {
		shiftFootnote(res, items[idx].box, 0, deltaY)
	}
}

// applyFootnotePolicySplitBack handles auto/line notes that earlier
// pagination pushed wholly to a page top because the note straddled
// the boundary: the first line belongs on the previous page's last
// line slot when that slot is free. A note already starting mid-page
// (natural line split) is untouched. Single-line notes and occupied
// slots are left alone, so the shift always terminates.
//
//nolint:cyclop // applyFootnotePolicySplitBack keeps its decision branches together
func applyFootnotePolicySplitBack(res *Result, items []footnoteItem, group footnoteGroup, contentH float64) {
	if group.end-group.start != 1 {
		return
	}

	boxNode := items[group.start].box

	start, end, found := footnoteOpRange(boxNode, len(res.Ops))
	if !found {
		return
	}

	firstPage, found := checkedFlowPageOfY(boxNode.y, contentH)
	if !found || firstPage == 0 {
		return
	}

	if offset := boxNode.y - float64(firstPage)*contentH; offset > 1e-6 || offset < -1e-6 {
		return
	}

	step := footnoteLineStep(res, boxNode)
	if step <= 0 || boxNode.height <= step {
		return
	}

	// Target the previous page's last line slot: the baseline sits
	// just above the page boundary by the first line's glyph descent.
	// Pagination can leave extra lead between the box top and the
	// first op baseline (snap-to-boundary moves following flow ops),
	// so derive the shift from the live first op Y instead of one step.
	descent := res.Ops[start].InkDescent
	if descent <= 0 || descent > step {
		descent = step
	}

	boundary := float64(firstPage) * contentH
	targetTop := boundary - descent
	deltaY := targetTop - res.Ops[start].Y

	if deltaY >= -1e-9 {
		return
	}

	for idx := range res.Ops {
		if idx >= start && idx <= end {
			continue
		}

		paintOp := &res.Ops[idx]
		if paintOp.Fixed || paintOp.Kind == opKindNoop {
			continue
		}

		page, pageOK := checkedFlowPageOfY(paintOp.Y, contentH)
		if pageOK && page == firstPage-1 && paintOp.Y >= targetTop-step-1e-9 {
			return
		}
	}

	shiftFootnote(res, boxNode, 0, deltaY)
}

// applyFootnotes is the pagination-seam consumer: collect footnote
// boxes once, apply footnote-display per note in document order,
// then apply footnote-policy grouping. It is a no-op (one flat scan,
// no allocation) for documents without float: footnote boxes.
func applyFootnotes(res *Result, contentH float64) {
	if res == nil || res.root == nil || contentH <= 0 || len(res.Ops) == 0 {
		return
	}

	count := 0

	for _, boxNode := range res.boxes {
		if isFootnoteBox(boxNode) {
			count++
		}
	}

	if count == 0 {
		// Hand-built results may lack the flat list; fall back to the
		// tree census without allocating on the miss path.
		items := collectFootnotes(res.root, 0)
		if len(items) == 0 {
			return
		}

		applyCollectedFootnotes(res, items, contentH)

		return
	}

	items := collectFootnotes(res.root, count)
	applyCollectedFootnotes(res, items, contentH)
}

func applyCollectedFootnotes(res *Result, items []footnoteItem, contentH float64) {
	for i := range items {
		applyFootnoteDisplay(res, items[i:])
	}

	for _, group := range groupFootnotesByPolicy(items) {
		if group.block {
			applyFootnotePolicyBlock(res, items, group, contentH)
		} else {
			applyFootnotePolicySplitBack(res, items, group, contentH)
		}
	}

	// Per-page footnote area last: display and policy have settled
	// call lines and group destinations, so areas collect from
	// final positions (internal/layout/footnote_area.go).
	applyFootnoteAreas(res, items, contentH)
}
