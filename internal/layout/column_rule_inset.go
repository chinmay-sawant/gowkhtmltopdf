package layout

import (
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// Spanner junctions for multicol column rules (css-gaps-1, phase 102.5).
//
// A column-span:all spanner splits a multicol container into separate
// column rows. The vertical column rule therefore ends at the spanner
// band on one row and starts again below it on the next row. Those two
// ends are junction endpoints in the css-gaps-1 segment algorithm: the
// segment above the band enters the junction and the segment below it
// exits the junction. This file wires that meaning into the multicol
// emitter:
//
//   - the end of the row above a spanner reads column-rule-inset-
//     junction-end instead of the cap-end inset;
//   - the start of the row below a spanner reads column-rule-inset-
//     junction-start instead of the cap-start inset;
//   - column-rule-break:intersection paints a further segment through
//     the spanner band itself, inset by the junction insets at both
//     band edges. The spanner spans every column, so it flanks the
//     junction on opposing sides by construction.
//
// Rows that do not touch a spanner keep cap endpoints, so cap insets
// behave exactly as before. Percentage junction insets resolve against
// the spanner band height, the crossing size along the rule, matching
// the junction crossSize basis in computeColumnRuleSegments.
// column-rule-break:none keeps cap endpoints at spanner edges and
// paints no band segment: multicol rows are separate fragments, so the
// grid meaning of none (one segment across every junction) does not
// merge them here.
//
// Upstream Blinkless note: its multicol emitter paints cap insets only
// and states that a multicol line has no junctions (gap_rules.go and
// the multicol emitColumnRules in the blinkless module). The junction
// reading above is the local spanner geometry the phase 102 showcase
// cards pin: the band is a crossing the rule meets at a spanning
// heading. Grid junction merging stays with the grid paint paths.

type columnRuleLineEdges struct {
	topJunction     bool
	bottomJunction  bool
	topCrossSize    float64 // preceding spanner band height, percent basis
	bottomCrossSize float64 // following spanner band height, percent basis
}

// columnRuleLineSegment returns the one painted segment of a multicol
// line between bounds. An edge that touches a spanner band is a
// junction endpoint and reads the matching junction inset; any other
// edge is a cap endpoint. column-rule-break:none forces cap endpoints.
func (e *engine) columnRuleLineSegment(
	insets columnRuleInsets, brk string, bounds [2]float64, edges columnRuleLineEdges,
) columnRuleSegment {
	topJunction := edges.topJunction && brk != cssDisplayNone
	bottomJunction := edges.bottomJunction && brk != cssDisplayNone

	segment := [2]columnRuleEndpoint{
		{pos: bounds[0], start: true, junction: topJunction, crossSize: edges.topCrossSize},
		{pos: bounds[1], start: false, junction: bottomJunction, crossSize: edges.bottomCrossSize},
	}

	return e.columnRuleOffsetSegment(insets, segment, 0)
}

// columnRuleSpannerBandHeight measures one spanner segment the way
// flowMulticolSpanner lays it out: top margin advance plus child
// height per kid. Used for the percent basis of the row above a
// spanner, whose band has not been laid out yet at that point.
func (e *engine) columnRuleSpannerBandHeight(nodes []*html.Node, contentW float64) float64 {
	height := 0.0

	for _, kid := range nodes {
		kidStyle := e.stylePtr(kid)
		height += collapseMargins(0, e.scalePt(kidStyle.MarginTop))
		height += e.measureMulticolChildHeight(kid, contentW)
	}

	return height
}

// paintColumnRuleSpannerContinuation paints the column rule segment
// through one spanner band when column-rule-break is intersection.
// Both band edges are junction endpoints, so junction-start insets the
// top of the band segment and junction-end insets the bottom. The
// segment collapses to nothing when the insets meet or cross.
//
//nolint:cyclop // paintColumnRuleSpannerContinuation keeps its decision branches together
func (e *engine) paintColumnRuleSpannerContinuation(
	style ResolvedStyle, contentX, colW, gap float64, nCols int, bandTop, bandBottom float64,
) {
	if e == nil || e.noEmit || nCols <= 1 || bandBottom <= bandTop {
		return
	}

	if style.ColumnRuleStyle == "" || style.ColumnRuleStyle == cssDisplayNone {
		return
	}

	ruleW := e.scalePt(style.ColumnRuleWidth)
	if ruleW <= 0 {
		return
	}

	brk := ""
	if style.CustomProps != nil {
		brk = style.CustomProps[columnRuleBreakKey]
	}

	if brk != columnRuleBreakIntersection {
		return
	}

	insets := columnRuleInsetsFromStyle(style)
	crossSize := bandBottom - bandTop
	segment := e.columnRuleOffsetSegment(insets, [2]columnRuleEndpoint{
		{pos: bandTop, start: true, junction: true, crossSize: crossSize},
		{pos: bandBottom, start: false, junction: true, crossSize: crossSize},
	}, 0)

	height := segment.end - segment.start
	if height <= 0 {
		return
	}

	var col [3]float64
	if style.ColumnRuleColorSet {
		col = style.ColumnRuleColor
	} else {
		col = style.Color
	}

	xPositions := make([]float64, 0, nCols)

	for i := range nCols - 1 {
		xPositions = append(xPositions, contentX+float64(i+1)*(colW+gap)-gap/2)
	}

	if columnRulePaintsEdges(style) {
		right := contentX + float64(nCols)*colW + float64(nCols-1)*gap
		xPositions = append([]float64{contentX}, append(xPositions, right)...)
	}

	for _, ruleX := range xPositions {
		e.emitBorderLine(ruleX, segment.start, 0, height, ruleW, style.ColumnRuleStyle, col[0], col[1], col[2])
	}
}
