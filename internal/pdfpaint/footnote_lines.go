package pdfpaint

import (
	"cmp"
	"slices"
)

// footnoteLineGap is how far apart, as a share of the font size, two text
// middles must be to count as two lines. A raised call stays on its line.
const footnoteLineGap = 0.6

// keepLines returns the Y to break at so that the break at cut leaves no
// paragraph with fewer lines than its orphans and widows (CSS Fragmentation 3,
// rule 3). A paragraph that already starts the page is left as cut.
func (p *footnotePager) keepLines(pageTop, cut float64) float64 {
	kept := cut

	for _, boxNode := range p.res.boxes {
		if boxNode.kind != boxKindBlock || boxNode.style == nil || hasNestedFlowChild(boxNode) {
			continue
		}

		kept = min(kept, p.paragraphBreak(boxNode, pageTop, cut))
	}

	return kept
}

// paragraphBreak is keepLines for one block.
func (p *footnotePager) paragraphBreak(boxNode *box, pageTop, cut float64) float64 {
	lines := p.lineTops(boxNode, pageTop)
	before, _ := slices.BinarySearch(lines, cut-layoutCoordEpsilon)
	after := len(lines) - before
	orphans, widows := resolveOrphansWidows(boxNode)

	if before == 0 || after == 0 || (before >= orphans && after >= widows) {
		return cut
	}

	if keep := len(lines) - widows; before >= orphans && keep >= orphans {
		return lines[keep]
	}

	if boxNode.y <= pageTop+layoutCoordEpsilon {
		return cut
	}

	return boxNode.y
}

// lineTops returns the sorted tops of the block's text lines below pageTop.
func (p *footnotePager) lineTops(boxNode *box, pageTop float64) []float64 {
	var texts []*Op

	for i := max(boxNode.opStart, 0); i <= boxNode.opEnd && i < len(p.res.Ops); i++ {
		paintOp := &p.res.Ops[i]
		if (paintOp.Kind == OpText || paintOp.Kind == OpBullet) && !paintOp.Fixed &&
			footnoteMiddle(paintOp) > pageTop {
			texts = append(texts, paintOp)
		}
	}

	slices.SortFunc(texts, func(a, b *Op) int {
		return cmp.Compare(footnoteMiddle(a), footnoteMiddle(b))
	})

	var tops []float64

	last := 0.0

	for _, paintOp := range texts {
		top, _ := footnoteExtent(paintOp)
		middle := footnoteMiddle(paintOp)

		if len(tops) == 0 || middle-last > paintOp.Size*footnoteLineGap {
			tops = append(tops, top)
			last = middle

			continue
		}

		tops[len(tops)-1] = min(tops[len(tops)-1], top)
	}

	return tops
}
