package layout

import (
	"math"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

const (
	boxSnapHalfDivisor = 2
)

// Bounded consumer for box-snap (102.7.1). Storage and grammar live in
// named_flows.go (ParseBoxSnapValue). Upstream Blinkless stores the
// value only: declared_draft.go normalizeDraftDeclared accepts it and
// no reader exists in draft_layout.go or flex_lines.go.
//
// The property comes from css-line-grid-1 section 3.2, not from a
// fragment container. A block box snaps to the baseline grid of its
// parent: take the unsnapped layout position, then shift the block
// toward block-end until the chosen anchor lands on a grid line
// (section 3.2). Section 3 says the shift affects layout, so the
// caller adds the shift to the flow advance and following boxes lay
// out after the shifted box. Values: block-start snaps the box
// block-start edge, block-end the block-end edge, center centers the
// box between a grid text-over baseline and a later text-under
// baseline, baseline snaps the first line box baseline, and
// last-baseline snaps the last line box baseline.
//
// Bounded model, stated once:
//   - The grid exists only when the direct parent declares
//     line-grid:create, with pitch equal to the parent line height
//     and the first grid baseline where the parent first text
//     baseline would fall. This reuses the anchor formula of the
//     line-snap consumer in draft_stepping.go (lineGridSnapShift).
//     Without a creator parent, box-snap does nothing, whatever the
//     container height. An inherited box-snap does not count either:
//     only a declaration on the child box itself is read, so the
//     spec inherited yes setting stays unimplemented.
//   - The shift is downward only and smaller than one pitch, the
//     smallest shift that puts the anchor on a grid line.
//   - Anchors are border-box edges: block-start is the border top,
//     block-end the border bottom, center the border-box middle. For
//     center the target line is the midpoint between the text-over
//     line (baseline minus ascent) and the text-under line (baseline
//     plus descent) of the same grid cycle. The spec allows a later
//     under line as the pair partner; that choice differs only by
//     whole pitches and is not modeled.
//   - baseline reads the box firstBaseline. last-baseline reads the
//     largest OpText Y in the box op range (OpText Y is the baseline,
//     see layout.go). A box with no text or no height does not snap,
//     matching the spec rule for empty boxes that collapse through.
//   - Only normal block flow children reach this hook, through
//     layoutBlockChild. Flex items, grid items, table internals,
//     floats and out-of-flow boxes keep their natural position.
//   - The hook runs after the line-snap hook in layoutBlockChild, so
//     a box with both properties can shift twice. Section 4.1 asks
//     for a single combined adjustment; that interaction is not
//     modeled beyond each anchor landing on the grid in turn.

// boxSnapShift returns the downward shift for one laid-out block
// child, or zero when box-snap is unset, none, malformed-by-storage,
// empty, or has no creator parent to snap to. parentTop is the
// parent border-box top in layout units.
//
//nolint:cyclop,funlen // boxSnapShift keeps its decision branches together
func (e *engine) boxSnapShift(
	child *html.Node, childStyle *ResolvedStyle, boxNode *box, parentTop float64,
) float64 {
	if child == nil || childStyle == nil || boxNode == nil || boxNode.height <= 0 {
		return 0
	}

	snap := childStyle.BoxSnap
	if snap == "" || strings.EqualFold(snap, namedFlowKeywordNone) {
		return 0
	}

	parent := child.Parent
	if parent == nil {
		return 0
	}

	parentStyle := e.stylePtr(parent)
	if parentStyle == nil || draftPropValue(parentStyle, draftLineGridKey) != "create" {
		return 0
	}

	pitch := e.scalePt(lineHeightOf(parentStyle))
	if pitch <= 0 {
		return 0
	}

	contentTop := parentTop +
		e.scalePt(borderLayoutWidth(parentStyle, parentStyle.BorderTop)) +
		e.scalePt(parentStyle.PaddingTop)

	ascent, descent := e.inlineFontMetrics("x", parentStyle)
	extra := (pitch - ascent - descent) / boxSnapHalfDivisor

	if extra < 0 {
		extra = 0
	}

	gridBase := contentTop + ascent + extra
	target := gridBase

	var anchor float64

	switch {
	case strings.EqualFold(snap, namedFlowKeywordBlockStart):
		anchor = boxNode.y
	case strings.EqualFold(snap, namedFlowKeywordBlockEnd):
		anchor = boxNode.y + boxNode.height
	case strings.EqualFold(snap, namedFlowKeywordCenter):
		anchor = boxNode.y + boxNode.height/boxSnapHalfDivisor
		target = gridBase + (descent-ascent)/boxSnapHalfDivisor
	case strings.EqualFold(snap, namedFlowKeywordBaseline):
		if boxNode.firstBaseline <= 0 {
			return 0
		}

		anchor = boxNode.firstBaseline
	case strings.EqualFold(snap, namedFlowKeywordLastBaseline):
		anchor = e.boxSnapLastBaseline(boxNode)
		if anchor <= 0 {
			return 0
		}
	default:
		return 0
	}

	if anchor < 0 {
		return 0
	}

	rel := anchor - target
	shift := math.Ceil(rel/pitch-blockStepEpsilon)*pitch - rel

	if shift < blockStepEpsilon {
		return 0
	}

	return shift
}

// boxSnapLastBaseline returns the last line baseline inside a built
// box: the largest OpText Y in its op range. Zero when the box
// emitted no text op, which bounds last-baseline out for textless
// boxes such as images and empty blocks.
func (e *engine) boxSnapLastBaseline(boxNode *box) float64 {
	last := 0.0

	if boxNode.opEnd < boxNode.opStart {
		return 0
	}

	for k := boxNode.opStart; k <= boxNode.opEnd && k < len(e.ops); k++ {
		if e.ops[k].Kind == OpText && e.ops[k].Y > last {
			last = e.ops[k].Y
		}
	}

	return last
}
