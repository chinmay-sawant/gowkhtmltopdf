// line-fit-edge decides whether an inline span's padding and border
// grow its line box. leading (the initial) keeps the chrome on top of
// the half-leading; text leaves it out. Ported from the Blinkless
// module (inline_line_fit.go), adapted to flat ResolvedStyle fields.
package layout

import "strings"

const (
	lineFitEdgeProp = "line-fit-edge"
)

const (
	lineFitEdgeLeading = "leading"
	lineFitEdgeText    = "text"
)

// applyLineFitEdgeProps owns line-fit-edge. The property is inherited.
func applyLineFitEdgeProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext,
	parent *ResolvedStyle, hasParent bool,
) bool {
	if prop != lineFitEdgeProp {
		return false
	}

	parentValue := lineFitEdgeLeading
	if parent != nil && parent.LineFitEdge != "" {
		parentValue = parent.LineFitEdge
	}

	next, ok := inheritedToken(
		value, parentValue, lineFitEdgeLeading, hasParent, normalizeLineFitEdge,
	)
	if ok {
		style.LineFitEdge = next
	}

	return true
}

func normalizeLineFitEdge(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case lineFitEdgeLeading:
		return lineFitEdgeLeading, true
	case lineFitEdgeText:
		return lineFitEdgeText, true
	default:
		return "", false
	}
}

// lineFitEdgeContribution is the span's padding and border added to
// the line box. leading (and any non-text value) keeps that chrome on
// top of the half-leading already in ascent and descent. text leaves
// the chrome out.
func (e *engine) lineFitEdgeContribution(item *inlineItem, ascent, descent float64) (float64, float64) {
	if lineFitEdgeDropsChrome(item) {
		return ascent, descent
	}

	top := e.inlineChromeTop(item.style)
	bottom := e.inlineChromeBottom(item.style)

	return ascent + top, descent + bottom
}

// lineFitEdgeDropsChrome reports that this item must not grow the line
// box by its padding or border. Missing chrome keeps the old zero
// add. text drops chrome that is present.
func lineFitEdgeDropsChrome(item *inlineItem) bool {
	if item == nil || item.style == nil || !item.chrome {
		return true
	}

	return item.style.LineFitEdge == lineFitEdgeText
}
