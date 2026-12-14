package pdfpaint

import "math"

// Per-page footnote area for float: footnote notes (phase 99.3, properties
// footnote-display 99.3.4 and footnote-policy 99.3.5).
//
// Upstream blinkless has no footnote area, no separator and no page
// splitter (internal/layout/footnote.go:11-30 in the module cache): notes
// stay in flow and GroupFootnotesByPolicy only groups them for a host
// list. This local pass adds the follow-up seam upstream names: a
// per-page footnote area at the bottom of the call page, above the
// bottom margin, with a separator line between body and area.
//
// Design, bounded to the local model:
//   - footnote-display block notes (the initial value) collect into the
//     area of their call page. A compact note that did not fit inline
//     (see applyFootnoteDisplay) collects the same way.
//   - footnote-display inline notes, and compact notes that fit the
//     call line, keep the verified in-flow placement: no area, no
//     separator. That is what separates separator presence by display
//     mode.
//   - The call page is the page of the nearest preceding non-footnote
//     op. A footnote-policy block group instead keeps the page the
//     policy pass already moved it to, so keep-together still wins.
//   - Reservation: every non-fixed op at or below the area top shifts
//     down by the reserved area height (separator space plus stacked
//     note heights), carrying later pages with it. Body text therefore
//     ends above the separator and notes never overlap body text.
//     Container boxes that merely span the area keep their geometry;
//     their background chrome may run under the area (bounded limit).
//   - Fallbacks, all leaving the note at its post-display/policy
//     position: area taller than one page, or a call line that would
//     itself be displaced into the reserved zone. Oversized notes
//     split across pages as before.

const (
	// footnoteSepSpace reserves room above the first note for the
	// separator line and its padding.
	footnoteSepSpace = 6.0
	// footnoteAreaGap is the gap between stacked notes in one area.
	footnoteAreaGap = 2.0
	// footnoteSepWidth is the separator stroke width in points.
	footnoteSepWidth = 0.5
	// footnoteSepInsetY places the separator line inside the reserved
	// separator space, below its top edge.
	footnoteSepInsetY = 2.0
)

// footnoteAreaCandidate is one display-collected note awaiting area
// placement, with its extent measured from live ops.
type footnoteAreaCandidate struct {
	item    footnoteItem
	itemIdx int // index into the collector slice (policy lookup)
	minY    float64
	height  float64
	opStart int
	opEnd   int
	done    bool
}

// footnoteItemExtent returns the op extent (top, bottom) of one note.
func footnoteItemExtent(res *Result, item footnoteItem) (float64, float64, int, int, bool) {
	start, end, ok := footnoteOpRange(item.box, len(res.Ops))
	if !ok {
		return 0, 0, 0, 0, false
	}

	minY := math.Inf(1)
	maxBottom := math.Inf(-1)

	for idx := start; idx <= end; idx++ {
		paintOp := &res.Ops[idx]
		if paintOp.Y < minY {
			minY = paintOp.Y
		}

		if bottom := paintOp.Y + paintOp.H; bottom > maxBottom {
			maxBottom = bottom
		}
	}

	if math.IsInf(minY, 1) || math.IsInf(maxBottom, -1) {
		return 0, 0, 0, 0, false
	}

	return minY, maxBottom, start, end, true
}

// footnoteOpsMask marks every op owned by any collected footnote, so
// preceding-op scans can skip footnote text itself.
func footnoteOpsMask(res *Result, items []footnoteItem) []bool {
	mask := make([]bool, len(res.Ops))

	for _, item := range items {
		start, end, ok := footnoteOpRange(item.box, len(res.Ops))
		if !ok {
			continue
		}

		for idx := start; idx <= end; idx++ {
			mask[idx] = true
		}
	}

	return mask
}

// footnotePrecedingOp returns the index of the nearest op before
// opStart that is not fixed, not a no-op and not footnote text, or -1.
func footnotePrecedingOp(res *Result, opStart int, mask []bool) int {
	for idx := opStart - 1; idx >= 0; idx-- {
		paintOp := &res.Ops[idx]
		if paintOp.Fixed || paintOp.Kind == opKindNoop || mask[idx] {
			continue
		}

		return idx
	}

	return -1
}

// footnoteAreaPage returns the page a candidate's note collects on:
// the policy destination page for block-policy group members, else
// the call page (page of the nearest preceding body op).
func footnoteAreaPage(
	res *Result, cand *footnoteAreaCandidate, mask []bool, contentH float64, inBlockGroup bool,
) (int, bool) {
	if inBlockGroup || cand.opStart <= 0 {
		return checkedFlowPageOfY(cand.minY, contentH)
	}

	prev := footnotePrecedingOp(res, cand.opStart, mask)
	if prev < 0 {
		return checkedFlowPageOfY(cand.minY, contentH)
	}

	return checkedFlowPageOfY(res.Ops[prev].Y, contentH)
}

// placeFootnoteAreaPage reserves and paints one page's footnote area:
// displaces body ops at or below the area top, stacks the page notes
// at the page bottom and appends the separator line op. Separator ops
// append at the end of the display list so existing box op ranges
// stay valid; paint order inside the reserved strip is unaffected.
//
//nolint:gocognit,gocyclo,cyclop,funlen // placeFootnoteAreaPage keeps its nested guards with the steps they protect
func placeFootnoteAreaPage(res *Result, pageItems []*footnoteAreaCandidate, page int, contentH float64, mask []bool) {
	totalH := footnoteSepSpace

	for idx, cand := range pageItems {
		if idx > 0 {
			totalH += footnoteAreaGap
		}

		totalH += cand.height
	}

	if totalH > contentH {
		return
	}

	pageTop := float64(page) * contentH
	areaTop := float64(page+1)*contentH - totalH

	if areaTop < pageTop {
		return
	}

	// A call line inside the reserved zone would be displaced away
	// from its note; keep the in-flow placement for this page instead.
	for _, cand := range pageItems {
		prev := footnotePrecedingOp(res, cand.opStart, mask)
		if prev >= 0 && res.Ops[prev].Y >= areaTop-1e-9 {
			return
		}
	}

	inArea := make([]bool, len(res.Ops))
	sepX := math.Inf(1)
	sepW := 0.0

	for _, cand := range pageItems {
		for idx := cand.opStart; idx <= cand.opEnd; idx++ {
			inArea[idx] = true
		}

		if cand.item.box != nil {
			if cand.item.box.x < sepX {
				sepX = cand.item.box.x
			}

			if cand.item.box.w > sepW {
				sepW = cand.item.box.w
			}
		}
	}

	// Reservation: shift body (and later footnotes, which ride the
	// flow) at or below the area top down by the reserved height.
	for idx := range res.Ops {
		paintOp := &res.Ops[idx]
		if paintOp.Fixed || paintOp.Kind == opKindNoop || inArea[idx] {
			continue
		}

		if paintOp.Y >= areaTop-1e-9 {
			shiftOpY(paintOp, totalH)
		}
	}

	// Keep flat box tops in sync for boxes starting in the shifted
	// zone (one direct shift per box; ancestors spanning the zone
	// keep their geometry, the bounded limit named above).
	for _, boxNode := range res.boxes {
		if boxNode == nil || boxNode.y < areaTop-1e-9 {
			continue
		}

		inside := boxNode.opStart >= 0 && boxNode.opEnd >= boxNode.opStart
		if inside {
			skip := false

			for _, cand := range pageItems {
				if boxNode.opStart >= cand.opStart && boxNode.opEnd <= cand.opEnd {
					skip = true

					break
				}
			}

			if skip {
				continue
			}
		}

		boxNode.y += totalH
	}

	// Stack the notes at the page bottom, separator space first.
	cursor := areaTop + footnoteSepSpace

	for _, cand := range pageItems {
		minY, _, _, _, ok := footnoteItemExtent(res, cand.item)
		if ok {
			shiftFootnote(res, cand.item.box, 0, cursor-minY)
		}

		cursor += cand.height + footnoteAreaGap
	}

	if math.IsInf(sepX, 1) {
		sepX = 0
	}

	lineW := res.Width - sepX
	if lineW <= 0 {
		lineW = sepW
	}

	if lineW > 0 {
		res.Ops = append(res.Ops, Op{ //nolint:exhaustruct // separator line, zero fields are the point
			Kind: OpLine, X: sepX, Y: areaTop + footnoteSepInsetY, W: lineW, H: 0,
			Width: footnoteSepWidth, R: 0, G: 0, B: 0,
		})
	}
}

// applyFootnoteAreas is the per-page footnote area pass. It runs after
// the display and policy passes in applyCollectedFootnotes, so call
// pages and policy destinations are already settled. Candidates are
// processed in document order; each page group is recomputed live
// because an earlier page's reservation shifts later flow down.
//
//nolint:gocognit,cyclop,funlen // applyFootnoteAreas keeps its nested guards with the steps they protect
func applyFootnoteAreas(res *Result, items []footnoteItem, contentH float64) {
	if res == nil || contentH <= 0 || len(items) == 0 {
		return
	}

	mask := footnoteOpsMask(res, items)
	blockGroupOf := make([]bool, len(items))

	for _, group := range groupFootnotesByPolicy(items) {
		if !group.block {
			continue
		}

		for idx := group.start; idx < group.end; idx++ {
			blockGroupOf[idx] = true
		}
	}

	cands := make([]*footnoteAreaCandidate, 0, len(items))

	for idx, item := range items {
		isBlock := item.display == footnoteDisplayBlock

		if item.display == footnoteDisplayCompact {
			start, _, ok := footnoteOpRange(item.box, len(res.Ops))
			if !ok {
				continue
			}

			lineY := res.Ops[start].Y
			lineEnd := sameLinePredecessorEnd(res, start, lineY)
			fitsInline := lineEnd > item.box.x+1e-9 && lineEnd+item.box.w <= res.Width+1e-9

			if fitsInline {
				continue // compact inline: verified in-flow placement, no area
			}

			isBlock = true
		}

		if !isBlock {
			continue // inline: no area, no separator
		}

		minY, maxBottom, start, end, ok := footnoteItemExtent(res, item)
		if !ok {
			continue
		}

		cands = append(cands, &footnoteAreaCandidate{
			item: item, itemIdx: idx, minY: minY,
			height: maxBottom - minY, opStart: start, opEnd: end, done: false,
		})
	}

	for _, cand := range cands {
		if cand.done {
			continue
		}

		// Recompute this candidate's live extent and page: earlier
		// reservations may have shifted its flow position.
		minY, maxBottom, start, end, ok := footnoteItemExtent(res, cand.item)
		if !ok {
			cand.done = true

			continue
		}

		cand.minY, cand.opStart, cand.opEnd = minY, start, end
		cand.height = maxBottom - minY

		page, pageOK := footnoteAreaPage(res, cand, mask, contentH, blockGroupOf[cand.itemIdx])
		if !pageOK {
			cand.done = true

			continue
		}

		var pageItems []*footnoteAreaCandidate

		for _, other := range cands {
			if other.done {
				continue
			}

			otherMinY, otherMax, otherStart, otherEnd, otherOK := footnoteItemExtent(res, other.item)
			if !otherOK {
				other.done = true

				continue
			}

			other.minY, other.opStart, other.opEnd = otherMinY, otherStart, otherEnd
			other.height = otherMax - otherMinY

			otherPage, otherOK := footnoteAreaPage(res, other, mask, contentH, blockGroupOf[other.itemIdx])
			if otherOK && otherPage == page {
				pageItems = append(pageItems, other)
			}
		}

		if len(pageItems) == 0 {
			cand.done = true

			continue
		}

		placeFootnoteAreaPage(res, pageItems, page, contentH, mask)

		for _, placed := range pageItems {
			placed.done = true
		}
	}
}
