package layout

import (
	"math"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

const (
	stepCenterFraction = 0.5
	stepHalfDivisor    = 2
)

// Bounded consumers for the block-step family (98.6.1 to 98.6.5),
// line-grid and line-snap (98.6.10, 98.6.14), plus the SVG bake reader
// for text-rendering (98.7.17). Storage and grammars already live in
// draft_props.go (block-step family, line-grid, line-snap) and
// text_rendering.go (text-rendering).
//
// Block step follows css-rhythm-1 (W3C Working Draft, 17 February
// 2026), sections 2.1 to 2.4: the properties apply to a block-level
// box itself, are not inherited, and round the box outer height to a
// multiple of block-step-size. block-step-round picks up, down, or
// nearest (ties up). block-step-insert picks where the extra space
// goes: margin-box outside the border, padding-box inside the border
// as padding, or content-box by growing the content area.
// block-step-align picks the side: start puts the extra space on the
// end side, end puts it on the start side, center splits it, and auto
// resolves through align-self for margin-box (center otherwise in
// this bounded consumer).
//
// Scope limits, stated plainly:
//   - Only normal block flow children reach the hook in
//     layoutBlockChild (layout_flow.go). Flex and grid items,
//     inline-blocks, table internal boxes, floats, out-of-flow boxes,
//     and the root box keep their natural height.
//   - padding-box and content-box share one geometry here: the
//     border box grows by the adjustment and the content shifts by
//     the start-side share. The background-clip distinction between
//     the two insert values is not modeled, and a sticky or fixed
//     box keeps its original chrome height on this path (its chrome
//     splices immediately instead of deferring).
//   - Margin collapsing with the adjustment is approximate: the
//     start-side share is applied as a post-build shift and the
//     end-side share is added to the flow advance, so zero-margin
//     stacks land exactly on step multiples and margined stacks land
//     within one collapsed margin of them.
//   - Down and nearest can shrink a box below its content. The
//     border box never shrinks below its padding plus border chrome;
//     content then overflows, the same posture as max-height.
//
// Line grid follows css-line-grid-1 sections 2 and 3.1 in bounded
// form: a direct parent block container with line-grid:create makes
// a baseline grid whose pitch is the parent line height and whose
// first grid baseline is where the parent first text baseline would
// fall (parent ascent plus half the leading slack, matching
// lineMetrics in inline.go). A direct block child whose effective
// line-snap is baseline has its first baseline shifted down to the
// next grid baseline. Limits: the grid creator must be the direct
// parent, only the first baseline of each direct block child snaps
// (later lines follow when their line height equals the pitch),
// line-snap:contain does not snap, and inline runs directly inside
// the creator do not snap.
//
// Text-rendering has no layout effect here or upstream. The bake
// reader below only feeds the serializer in layout_svg.go, mirroring
// upstream svgBakeTextRendering: non-auto values bake as canonical
// camelCase on SVG text content elements, auto bakes nothing, and
// the pinned canvas rasterizer ignores the attribute either way.

const blockStepEpsilon = 1e-9

// blockStepPlan computes the height adjustment for one block box.
//
// boxH is the current border-box height, outer is the current outer
// (margin-box) height, and chrome is the minimum border-box height
// (padding plus border). All three are layout units (scaled points).
// before and after are the start-side and end-side shares of the
// adjustment. growth is the amount the border box itself grows when
// inside is true (padding-box or content-box); for margin-box the
// border box is unchanged and before/after flow through margins.
// ok is false when no adjustment applies (no size, none, zero size,
// or the height already sits on a step multiple).
//
//nolint:cyclop // blockStepPlan keeps its decision branches together
func (e *engine) blockStepPlan(
	style *ResolvedStyle, boxH, outer, chrome float64,
) (float64, float64, float64, bool, bool) {
	var before, after, growth float64

	var inside bool

	if style == nil || outer < 0 {
		return 0, 0, 0, false, false
	}

	sizeText := draftPropValue(style, draftBlockStepSizeKey)
	if sizeText == "" || sizeText == "none" {
		return 0, 0, 0, false, false
	}

	stepPt, valid := plainLength(sizeText, style.FontSize, 0)
	if !valid || stepPt <= 0 {
		return 0, 0, 0, false, false
	}

	step := e.scalePt(stepPt)
	if step <= 0 {
		return 0, 0, 0, false, false
	}

	rounded := blockStepRounded(outer, step, draftPropValue(style, draftBlockStepRoundKey))
	delta := rounded - outer

	if math.Abs(delta) < blockStepEpsilon {
		return 0, 0, 0, false, false
	}

	insert := draftPropValue(style, draftBlockStepInsertKey)
	if insert == "" {
		insert = shapeBoxMargin
	}

	inside = insert != shapeBoxMargin

	align := blockStepAlignValue(style, insert)
	before = delta * align
	after = delta - before

	if inside {
		growth = delta

		if delta < 0 && boxH+growth < chrome {
			// A down or nearest shrink never eats the chrome.
			// Keep the shares proportional to what remains.
			effective := chrome - boxH
			if effective > 0 {
				effective = 0
			}

			scale := effective / delta
			growth = effective
			before = delta * align * scale
			after = growth - before
		}
	}

	return before, after, growth, inside, true
}

// blockStepRounded rounds outer to a multiple of step per the round
// keyword. Empty means the initial up. Nearest ties go up.
func blockStepRounded(outer, step float64, round string) float64 {
	ratio := outer / step

	switch round {
	case "down":
		return math.Floor(ratio+blockStepEpsilon) * step
	case "nearest":
		return math.Floor(ratio+stepCenterFraction+blockStepEpsilon) * step
	default: // up and the initial value
		return math.Ceil(ratio-blockStepEpsilon) * step
	}
}

// blockStepAlignValue resolves block-step-align to the fraction of
// the adjustment placed on the start side: start puts it all on the
// end side (0), end puts it all on the start side (1), and center
// splits it (0.5). Auto follows align-self for margin-box per
// css-rhythm-1 section 2.3 and falls back to center.
func blockStepAlignValue(style *ResolvedStyle, insert string) float64 {
	switch draftPropValue(style, draftBlockStepAlignKey) {
	case RubyAlignStart:
		return 0
	case namedFlowKeywordEnd:
		return 1
	case "center":
		return stepCenterFraction
	}

	if insert == shapeBoxMargin {
		switch style.AlignSelf {
		case RubyAlignStart, flexStartKeyword:
			return 0
		case namedFlowKeywordEnd, "flex-end":
			return 1
		case "center":
			return stepCenterFraction
		}
	}

	return stepCenterFraction
}

// lineGridSnapShift returns the downward shift that puts a direct
// block child first baseline on the grid its direct parent creates
// with line-grid:create. parentTop is the parent border-box top in
// layout units. Zero means no snap: wrong snap value, no creator
// parent, no pitch, or the baseline already sits on a grid line.
//
//nolint:cyclop // lineGridSnapShift keeps its decision branches together
func (e *engine) lineGridSnapShift(
	child *html.Node, childStyle *ResolvedStyle, firstBaseline, parentTop float64,
) float64 {
	if child == nil || childStyle == nil || firstBaseline <= 0 {
		return 0
	}

	if draftPropValue(childStyle, draftLineSnapKey) != namedFlowKeywordBaseline {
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
	extra := (pitch - ascent - descent) / stepHalfDivisor

	if extra < 0 {
		extra = 0
	}

	gridBase := contentTop + ascent + extra
	rel := firstBaseline - gridBase
	shift := math.Ceil(rel/pitch-blockStepEpsilon)*pitch - rel

	if shift < blockStepEpsilon {
		return 0
	}

	return shift
}

// shiftBoxContentOnly moves the content of a built box down by dy
// without moving the box own border-box top. It is the padding-box
// and content-box insert path: the border box stays put and grows,
// only the content (its ops, descendant deferred chrome, and child
// geometry) shifts. Chrome spliced immediately into the op range
// (sticky or fixed boxes) shifts with the content; that rare path is
// a stated limit of this bounded consumer.
//
//nolint:cyclop // shiftBoxContentOnly keeps its decision branches together
func (e *engine) shiftBoxContentOnly(boxNode *box, deltaY float64) {
	if deltaY == 0 || boxNode == nil {
		return
	}

	if boxNode.opEnd >= boxNode.opStart {
		for k := boxNode.opStart; k <= boxNode.opEnd && k < len(e.ops); k++ {
			shiftOpY(&e.ops[k], deltaY)
		}
	}

	inSubtree := markBoxSubtree(boxNode)
	delete(inSubtree, boxNode)

	for idx := range e.deferredChrome {
		if _, ok := inSubtree[e.deferredChrome[idx].b]; !ok {
			continue
		}

		for j := range e.deferredChrome[idx].ops {
			shiftOpY(&e.deferredChrome[idx].ops[j], deltaY)
		}
	}

	for _, child := range boxNode.children {
		shiftBoxGeometry(child, 0, deltaY)
	}

	if boxNode.firstBaseline > 0 {
		boxNode.firstBaseline += deltaY
	}
}

// regrowBoxChrome rebuilds one box own deferred chrome (background
// and borders) at a new border-box height. The common deferred path
// stores prebuilt ops, so a post-build height change must replace
// the entry or the background would keep the old height. Boxes whose
// chrome spliced immediately (sticky, fixed, transformed) have no
// deferred entry; they report false and keep the original chrome
// height, a stated limit of the inside insert path.
func (e *engine) regrowBoxChrome(boxNode *box, style ResolvedStyle, newHeight float64) bool {
	for idx := len(e.deferredChrome) - 1; idx >= 0; idx-- {
		if e.deferredChrome[idx].b != boxNode {
			continue
		}

		at := e.deferredChrome[idx].at
		e.deferredChrome = append(e.deferredChrome[:idx], e.deferredChrome[idx+1:]...)
		e.prependChrome(at, boxNode, style, boxNode.x, boxNode.y, boxNode.w, newHeight)

		return true
	}

	return false
}

// svgTextRenderingAttr reads the stored text-rendering keyword for
// the SVG bake in layout_svg.go. Auto (and unset) bake nothing,
// matching upstream svgBakeTextRendering.
func svgTextRenderingAttr(style *ResolvedStyle) string {
	if style == nil || style.TextRendering == "" || style.TextRendering == textRenderingAuto {
		return ""
	}

	return style.TextRendering
}
