package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

// Column-rule gap decorations (css-gaps-1) for multicol containers.
//
// The multicol line emitter in multicol.go (emitColumnRules) currently
// paints one full-height rule per gap from the ColumnRuleWidth, Style and
// Color fields. This file carries the rest of the decoration geometry:
//
//   - cap insets shorten the ends of each segment (the multicol line has
//     no junctions, so cap ends are the only segment endpoints);
//   - junction insets and column-rule-break need crossing gaps, which a
//     multicol line does not have (a column-span:all spanner already
//     interrupts the rule by splitting emission into per-segment lines);
//     the segment algorithm below implements the upstream junction and
//     span maths so a future grid consumer can call it directly;
//   - column-rule-visibility-items filters interior gap segments by
//     adjacent column occupancy (css-gaps-1 section 3.4); the outer
//     content edges are not gaps and never paint.
//
// Storage: the inset, break and visibility values ride in CustomProps
// under __column_rule_* keys, stamped by the handlers in
// style_multicol_props.go. That follows the __emph_* and __tab_size
// precedent for values whose ResolvedStyle fields are not yet declared.
// Preferred end state (integrator, style.go): value fields
// ColumnRuleBreak string, ColumnRuleVisibilityItems string and four
// columnRuleInset-typed fields; the decode helpers below then become
// field reads and the stamps go away. Two cascade patches are also
// needed for the stamps to behave: the column-rule-* names in the
// validMulticolCascadeValue dispatch and in internalCustomPropWriters
// (style_cascade.go), and delegation from emitColumnRules in
// multicol.go to paintColumnRules below.

// column-rule-break values (css-gaps-1).
const columnRuleBreakIntersection = "intersection"

// column-rule-visibility-items values (css-gaps-1).
const (
	columnRuleVisibilityAll     = "all"
	columnRuleVisibilityAround  = "around"
	columnRuleVisibilityBetween = "between"
)

// CustomProps stamp keys for the column-rule decoration values. Stamps
// hold normalized values: keywords lowercased, insets encoded by
// encodeColumnRuleInset (pt length, percent number with %, or the
// overlap-join keyword). columnRuleOwnedKey marks a map this package
// cloned before stamping, so a shared inherited map is never mutated.
const (
	columnRuleBreakKey              = "__column_rule_break"
	columnRuleVisibilityKey         = "__column_rule_visibility_items"
	columnRuleInsetCapStartKey      = "__column_rule_inset_cap_start"
	columnRuleInsetCapEndKey        = "__column_rule_inset_cap_end"
	columnRuleInsetJunctionStartKey = "__column_rule_inset_junction_start"
	columnRuleInsetJunctionEndKey   = "__column_rule_inset_junction_end"
	columnRuleOwnedKey              = "__column_rule_owned"
)

// Inset property names expanded by expandColumnRuleInsetDeclaration.
const (
	columnRuleInsetProp              = "column-rule-inset"
	columnRuleInsetCapProp           = "column-rule-inset-cap"
	columnRuleInsetJunctionProp      = "column-rule-inset-junction"
	columnRuleInsetStartProp         = "column-rule-inset-start"
	columnRuleInsetEndProp           = "column-rule-inset-end"
	columnRuleInsetCapStartProp      = "column-rule-inset-cap-start"
	columnRuleInsetCapEndProp        = "column-rule-inset-cap-end"
	columnRuleInsetJunctionStartProp = "column-rule-inset-junction-start"
	columnRuleInsetJunctionEndProp   = "column-rule-inset-junction-end"

	columnRuleFontSize = 16
)

// zeroColumnRuleInset is the initial inset value.
func zeroColumnRuleInset() columnRuleInset {
	return columnRuleInset{value: 0, percent: false, overlapJoin: false}
}

// zeroColumnRuleInsets is the all-initial inset set.
func zeroColumnRuleInsets() columnRuleInsets {
	return columnRuleInsets{
		capStart:      zeroColumnRuleInset(),
		capEnd:        zeroColumnRuleInset(),
		junctionStart: zeroColumnRuleInset(),
		junctionEnd:   zeroColumnRuleInset(),
	}
}

// columnRuleInset is one parsed <inset-value> (css-gaps-1). Percent holds
// a percentage number; OverlapJoin marks the overlap-join keyword;
// otherwise Value is a length in points. The zero value is the initial
// 0pt. Lengths are stored in points at parse time (the handler passes the
// element font size) and scaled at emission, matching ColumnRuleWidth.
type columnRuleInset struct {
	value       float64
	percent     bool
	overlapJoin bool
}

// parseColumnRuleInset parses one <inset-value>: overlap-join, a
// percentage, or a length. Negative lengths are legal offsets. auto,
// inherit and initial are not inset values. A failed parse leaves the
// caller's earlier value in force.
func parseColumnRuleInset(value string, fsize float64) (columnRuleInset, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return zeroColumnRuleInset(), false
	}

	if strings.EqualFold(trimmed, "overlap-join") {
		return columnRuleInset{value: 0, percent: false, overlapJoin: true}, true
	}

	if percent, unit, ok := css.ParseLength(trimmed); ok && unit == "%" {
		return columnRuleInset{value: percent, percent: true, overlapJoin: false}, true
	}

	if strings.EqualFold(trimmed, overflowAuto) || strings.EqualFold(trimmed, inheritKeyword) ||
		strings.EqualFold(trimmed, cssKeywordInitial) {
		return zeroColumnRuleInset(), false
	}

	length, ok := lengthBox(trimmed, fsize, 0, overflowAuto)
	if !ok {
		return zeroColumnRuleInset(), false
	}

	return columnRuleInset{value: length, percent: false, overlapJoin: false}, true
}

// encodeColumnRuleInset renders one inset as its CustomProps stamp.
func encodeColumnRuleInset(inset columnRuleInset) string {
	switch {
	case inset.overlapJoin:
		return "overlap-join"
	case inset.percent:
		return strconv.FormatFloat(inset.value, 'f', -1, 64) + "%"
	default:
		return strconv.FormatFloat(inset.value, 'f', -1, 64)
	}
}

// decodeColumnRuleInset reads one stamp back. An unset or unreadable
// stamp is the initial zero inset.
func decodeColumnRuleInset(stamp string) columnRuleInset {
	if stamp == "overlap-join" {
		return columnRuleInset{value: 0, percent: false, overlapJoin: true}
	}

	if strings.HasSuffix(stamp, "%") {
		if number, err := strconv.ParseFloat(strings.TrimSuffix(stamp, "%"), 64); err == nil {
			return columnRuleInset{value: number, percent: true, overlapJoin: false}
		}

		return zeroColumnRuleInset()
	}

	number, err := strconv.ParseFloat(stamp, 64)
	if err != nil {
		return zeroColumnRuleInset()
	}

	return columnRuleInset{value: number, percent: false, overlapJoin: false}
}

// columnRuleInsets is the four inset values that apply to column rules.
type columnRuleInsets struct {
	capStart      columnRuleInset
	capEnd        columnRuleInset
	junctionStart columnRuleInset
	junctionEnd   columnRuleInset
}

// columnRuleInsetsFromStyle reads the four stamped insets. A style with
// no stamps reads as all-initial.
func columnRuleInsetsFromStyle(style ResolvedStyle) columnRuleInsets {
	if style.CustomProps == nil {
		return zeroColumnRuleInsets()
	}

	return columnRuleInsets{
		capStart:      decodeColumnRuleInset(style.CustomProps[columnRuleInsetCapStartKey]),
		capEnd:        decodeColumnRuleInset(style.CustomProps[columnRuleInsetCapEndKey]),
		junctionStart: decodeColumnRuleInset(style.CustomProps[columnRuleInsetJunctionStartKey]),
		junctionEnd:   decodeColumnRuleInset(style.CustomProps[columnRuleInsetJunctionEndKey]),
	}
}

// columnRuleJunction is one crossing-gap interval along a column rule.
//
//nolint:unused // kept for the future grid consumer named in the file header
type columnRuleJunction struct {
	start, end float64 // interval along the rule, layout space
	crossSize  float64 // crossing gap size, the percentage basis
	flanked    bool    // items on opposing sides span across the junction
}

// columnRuleSpan is one child item interval covering the decorated gap.
//
//nolint:unused // kept for the future grid consumer named in the file header
type columnRuleSpan struct {
	start, end float64
}

// columnRuleEndpoint is one segment endpoint on a gap centerline.
type columnRuleEndpoint struct {
	pos       float64
	start     bool // start endpoint; false for an end endpoint
	junction  bool // created at a gap junction
	crossSize float64
}

// columnRuleSegment is one painted piece of a column rule.
type columnRuleSegment struct {
	start, end float64
}

// columnRuleEndpointPair is one start and one end endpoint: the pair at
// the gap bounds and at each junction.
//
//nolint:unused // kept for the future grid consumer named in the file header
const columnRuleEndpointPair = 2

// computeColumnRuleSegments computes the painted segments of one column
// rule between bounds (css-gaps-1: determine gap decoration segments).
// Port of the upstream gapRuleSegments algorithm: endpoints run from the
// start bound to the end bound, with an end endpoint entering and a
// start endpoint exiting each junction. A candidate pair is dropped when
// its band intersects a spanning child item; pairs merge while the
// merged candidate stays clear of such items and, for break
// intersection, stays flanked by spanning items at every junction
// strictly between its endpoints. Multicol passes no junctions or spans,
// so each call returns the single cap-inset segment of the line.
//
//nolint:unused // kept for the future grid consumer named in the file header
func (e *engine) computeColumnRuleSegments(
	bounds [2]float64, insets columnRuleInsets, brk string,
	junctions []columnRuleJunction, spans []columnRuleSpan, crossRuleW float64,
) []columnRuleSegment {
	endpoints := columnRuleEndpoints(bounds, junctions)
	if len(endpoints) < columnRuleEndpointPair {
		return nil
	}

	if brk == cssDisplayNone {
		segment := [2]columnRuleEndpoint{endpoints[0], endpoints[len(endpoints)-1]}

		return []columnRuleSegment{e.columnRuleOffsetSegment(insets, segment, crossRuleW)}
	}

	var segments []columnRuleSegment

	for len(endpoints) >= 2 {
		current := [2]columnRuleEndpoint{endpoints[0], endpoints[1]}
		endpoints = endpoints[2:]

		if columnRuleDiscontiguous(spans, current[0].pos, current[1].pos) {
			continue
		}

		for len(endpoints) >= 2 {
			next := [2]columnRuleEndpoint{endpoints[0], endpoints[1]}
			if columnRuleDiscontiguous(spans, current[0].pos, next[1].pos) {
				break
			}

			if brk == columnRuleBreakIntersection &&
				!columnRuleFlanked(junctions, current[0].pos, next[1].pos) {
				break
			}

			current[1] = next[1]
			endpoints = endpoints[2:]
		}

		segments = append(segments, e.columnRuleOffsetSegment(insets, current, crossRuleW))
	}

	return segments
}

// columnRuleEndpoints orders the segment endpoints of one rule. The list
// alternates start and end endpoints starting from the start bound.
//
//nolint:unused // kept for the future grid consumer named in the file header
func columnRuleEndpoints(bounds [2]float64, junctions []columnRuleJunction) []columnRuleEndpoint {
	endpoints := make([]columnRuleEndpoint, 0, columnRuleEndpointPair+len(junctions)*columnRuleEndpointPair)
	endpoints = append(endpoints, columnRuleEndpoint{pos: bounds[0], start: true, junction: false, crossSize: 0})

	for _, junction := range junctions {
		endpoints = append(endpoints,
			columnRuleEndpoint{pos: junction.start, start: false, junction: true, crossSize: junction.crossSize},
			columnRuleEndpoint{pos: junction.end, start: true, junction: true, crossSize: junction.crossSize},
		)
	}

	endpoints = append(endpoints, columnRuleEndpoint{pos: bounds[1], start: false, junction: false, crossSize: 0})

	return endpoints
}

// columnRuleDiscontiguous reports whether the band from start to end
// along the rule intersects a child item covering the gap.
//
//nolint:unused // kept for the future grid consumer named in the file header
func columnRuleDiscontiguous(spans []columnRuleSpan, start, end float64) bool {
	for _, span := range spans {
		if span.start < end && span.end > start {
			return true
		}
	}

	return false
}

// columnRuleFlanked reports whether every junction strictly between
// start and end is flanked by spanning items on opposing sides.
//
//nolint:unused // kept for the future grid consumer named in the file header
func columnRuleFlanked(junctions []columnRuleJunction, start, end float64) bool {
	for _, junction := range junctions {
		if start < junction.start && junction.end < end && !junction.flanked {
			return false
		}
	}

	return true
}

// columnRuleOffsetSegment applies the insets to one segment pair.
// Positive start-side insets move the start endpoint toward the end;
// positive end-side insets move the end endpoint toward the start.
// overlap-join extends both endpoint kinds into their junction instead.
func (e *engine) columnRuleOffsetSegment(
	insets columnRuleInsets, segment [2]columnRuleEndpoint, crossRuleW float64,
) columnRuleSegment {
	start := segment[0].pos + e.columnRuleInsetOffset(insets, segment[0], true, crossRuleW)
	end := segment[1].pos - e.columnRuleInsetOffset(insets, segment[1], false, crossRuleW)

	return columnRuleSegment{start: start, end: end}
}

// columnRuleInsetPercentDivisor converts a percentage inset to a fraction.
const columnRuleInsetPercentDivisor = 100

// columnRuleInsetOffset returns the distance the endpoint moves before
// the direction sign is applied. Junction endpoints read the junction
// insets, cap endpoints the cap insets. Percentages resolve against the
// crossing gap size at junctions and are 0 at caps; overlap-join extends
// into the junction by half the crossing gap plus half the used crossing
// rule width, and is 0 at caps.
func (e *engine) columnRuleInsetOffset(
	insets columnRuleInsets, endpoint columnRuleEndpoint, isStart bool, crossRuleW float64,
) float64 {
	inset := insets.capStart
	if !isStart {
		inset = insets.capEnd
	}

	if endpoint.junction {
		if isStart {
			inset = insets.junctionStart
		} else {
			inset = insets.junctionEnd
		}
	}

	switch {
	case inset.overlapJoin:
		if !endpoint.junction {
			return 0
		}

		return -(endpoint.crossSize/2 + crossRuleW/2)
	case inset.percent:
		if !endpoint.junction {
			return 0
		}

		return endpoint.crossSize * inset.value / columnRuleInsetPercentDivisor
	default:
		return e.scalePt(inset.value)
	}
}

// columnOccupiedAt reports whether column i received content.
func columnOccupiedAt(occupied []bool, i int) bool {
	return i >= 0 && i < len(occupied) && occupied[i]
}

// columnRuleGapPaints reports whether the gap between columns i and
// i+1 paints under column-rule-visibility-items: all always paints,
// around when either neighboring column is occupied, and between or
// normal (the multicol initial) only when both are occupied. More
// content in later lines or segments counts as occupied, so a gap
// above a spanner still paints when the columns fill below it. A nil
// occupancy slice (unknown) paints every gap.
func columnRuleGapPaints(style ResolvedStyle, occupied []bool, hasMore bool, gapIndex int) bool {
	if occupied == nil {
		return true
	}

	left := hasMore || columnOccupiedAt(occupied, gapIndex)
	right := hasMore || columnOccupiedAt(occupied, gapIndex+1)
	vis := ""

	if style.CustomProps != nil {
		vis = strings.ToLower(strings.TrimSpace(style.CustomProps[columnRuleVisibilityKey]))
	}

	switch vis {
	case columnRuleVisibilityAll:
		return true
	case columnRuleVisibilityAround:
		return left || right
	default:
		return left && right
	}
}

// paintColumnRules paints the column rules between columns for one
// multicol line, filtered by column occupancy under
// column-rule-visibility-items. Each gap rule is one segment of the line: cap-start moves the
// top end down and cap-end moves the bottom end up, unless an edge
// touches a spanner band, in which case that end is a junction
// endpoint (see column_rule_inset.go). A collapsed segment paints
// nothing. The caller is emitColumnRules in multicol.go.
// columnRulePaintParams resolves the scaled rule width and paint
// color for column rules. ok is false when no rule paints.
func (e *engine) columnRulePaintParams(style ResolvedStyle) (float64, [3]float64, bool) {
	if style.ColumnRuleStyle == "" || style.ColumnRuleStyle == cssDisplayNone {
		return 0, [3]float64{}, false
	}

	ruleW := e.scalePt(style.ColumnRuleWidth)
	if ruleW <= 0 {
		return 0, [3]float64{}, false
	}

	var col [3]float64
	if style.ColumnRuleColorSet {
		col = style.ColumnRuleColor
	} else {
		col = style.Color
	}

	return ruleW, col, true
}

// emitColumnRuleSegment paints one rule segment at one x position.
func (e *engine) emitColumnRuleSegment(
	style ResolvedStyle, segment columnRuleSegment, ruleX, ruleW float64, col [3]float64,
) {
	height := segment.end - segment.start
	if height <= 0 {
		return
	}

	e.emitBorderLine(ruleX, segment.start, 0, height, ruleW, style.ColumnRuleStyle, col[0], col[1], col[2])
}

func (e *engine) paintColumnRules(
	style ResolvedStyle, contentX, colW, gap float64, nCols int, yTop, lineH float64,
	edges columnRuleLineEdges, occupied []bool, hasMore bool,
) {
	if e == nil || e.noEmit || nCols <= 1 || lineH <= 0 {
		return
	}

	ruleW, col, ok := e.columnRulePaintParams(style)
	if !ok {
		return
	}

	insets := columnRuleInsetsFromStyle(style)

	brk := ""
	if style.CustomProps != nil {
		brk = style.CustomProps[columnRuleBreakKey]
	}

	segments := []columnRuleSegment{
		e.columnRuleLineSegment(insets, brk, [2]float64{yTop, yTop + lineH}, edges),
	}

	for i := range nCols - 1 {
		if !columnRuleGapPaints(style, occupied, hasMore, i) {
			continue
		}

		ruleX := contentX + float64(i+1)*(colW+gap) - gap/two

		for _, segment := range segments {
			e.emitColumnRuleSegment(style, segment, ruleX, ruleW, col)
		}
	}
}

// expandColumnRuleInsetDeclaration expands the column-rule-inset*
// shorthands into longhands so a shorthand and a longhand compete per
// property by specificity and source order. A value that does not parse
// returns false so the cascade keeps the earlier declaration. The
// dispatch lives in expandShorthandDeclaration (style_cascade.go),
// which the integrator owns; until it lands, the direct handlers in
// style_multicol_props.go still apply a winning shorthand on its own.
func expandColumnRuleInsetDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	switch prop {
	case columnRuleInsetCapProp:
		return expandColumnRuleInsetPair(value, columnRuleInsetCapStartProp, columnRuleInsetCapEndProp)
	case columnRuleInsetJunctionProp:
		return expandColumnRuleInsetPair(value, columnRuleInsetJunctionStartProp, columnRuleInsetJunctionEndProp)
	case columnRuleInsetStartProp:
		return expandColumnRuleInsetSide(value, true)
	case columnRuleInsetEndProp:
		return expandColumnRuleInsetSide(value, false)
	case columnRuleInsetProp:
		return expandColumnRuleInsetShorthand(value)
	default:
		return nil, false
	}
}

// expandColumnRuleInsetPair expands a one-or-two-value inset pair. One
// value fills both sides.
func expandColumnRuleInsetPair(value, startProp, endProp string) ([]logicalPropDecl, bool) {
	fields := strings.Fields(value)
	if len(fields) == 0 || len(fields) > two {
		return nil, false
	}

	for _, field := range fields {
		if _, ok := parseColumnRuleInset(field, columnRuleFontSize); !ok {
			return nil, false
		}
	}

	end := fields[0]
	if len(fields) == two {
		end = fields[1]
	}

	return []logicalPropDecl{
		{prop: startProp, val: fields[0]},
		{prop: endProp, val: end},
	}, true
}

// expandColumnRuleInsetSide expands inset-start or inset-end into the
// cap and junction longhands of that side.
func expandColumnRuleInsetSide(value string, start bool) ([]logicalPropDecl, bool) {
	trimmed := strings.TrimSpace(value)
	if _, ok := parseColumnRuleInset(trimmed, columnRuleFontSize); !ok {
		return nil, false
	}

	capProp := columnRuleInsetCapEndProp
	junctionProp := columnRuleInsetJunctionEndProp

	if start {
		capProp = columnRuleInsetCapStartProp
		junctionProp = columnRuleInsetJunctionStartProp
	}

	return []logicalPropDecl{
		{prop: capProp, val: trimmed},
		{prop: junctionProp, val: trimmed},
	}, true
}

// expandColumnRuleInsetShorthand expands the
// "<cap> [ / <junction> ]?" grammar. Omitted junction values copy the
// cap values, and an omitted end copies the start.
func expandColumnRuleInsetShorthand(value string) ([]logicalPropDecl, bool) {
	capPart, junctionPart, hasJunction := strings.Cut(value, "/")

	capDecls, ok := expandColumnRuleInsetPair(capPart, columnRuleInsetCapStartProp, columnRuleInsetCapEndProp)
	if !ok {
		return nil, false
	}

	junctionValue := capPart
	if hasJunction {
		junctionValue = junctionPart
	}

	junctionDecls, junctionOK := expandColumnRuleInsetPair(
		junctionValue, columnRuleInsetJunctionStartProp, columnRuleInsetJunctionEndProp,
	)
	if !junctionOK {
		return nil, false
	}

	return append(capDecls, junctionDecls...), true
}
