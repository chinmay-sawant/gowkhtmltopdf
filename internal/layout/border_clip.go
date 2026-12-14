package layout

import (
	"math"
	"strconv"
	"strings"
)

// Advanced edges (CSS Borders 4 / Shapes draft, phase 102.4): the eleven
// border-*-clip properties, border-limit, border-boundary, and border-shape.
//
// This file is the parse, validate, map, and geometry layer only. It does
// not paint. The local paint path has no consumer for these values yet:
// ResolvedStyle has no clip, limit, boundary, or shape fields, and
// layout_chrome.go prependChrome still emits ordinary border ops. Wiring
// therefore needs hooks in shared files, listed again in the phase report:
//
//  1. style.go: fourteen string fields on ResolvedStyle (see
//     BorderClipStyle for the field list), empty initial values.
//  2. style_cascade.go validCascadeValue: route the fourteen names to
//     ValidBorderClipCascadeValue, beside the corner-shape gate, so a
//     malformed later declaration never wins over an earlier valid one.
//  3. style_properties.go applyBorderGroup: route the same names to
//     ApplyBorderClipProps with a setter that stores the normalized string
//     on the matching new field.
//  4. layout_chrome.go prependChrome: when the clip or limit is active,
//     run the assembled border chrome through ClipBorderOps; when
//     border-shape resolves, replace fill and border with
//     BorderShapeOutline points; border-boundary: parent appends traced
//     runs from BorderBoundaryRuns in finalizeChrome. paint.go needs a
//     polyline or path op before the shape and boundary outlines can
//     reach the PDF; today it only draws rects, rounded rects, and lines.
//
// Upstream Blinkless at 12057074894d already does all three steps:
// declared_shapes.go (normalize), shapes_border_clip.go (span geometry
// and op clipping), border_shape_paint.go, and border_boundary.go (paint).
// The grammar and span math here follow that implementation, with three
// deliberate differences:
//
//   - Logical clip mapping reuses the local writing-mode and direction map
//     (logicalBlockStartEdge, logicalInlineStartEdge in
//     style_logical_border.go), the same map logical borders and radii
//     use locally. Upstream borderClipValue hard-codes a horizontal
//     left-to-right map, so its logical clips do not flip in rtl or
//     vertical writing. The test file pins the local map against physical
//     controls in all four modes.
//   - Storage keeps the trimmed authored text instead of upstream's
//     lowercased rejoin. The geometry parsers below fold case per token,
//     so the effect is identical and the store costs one subslice.
//   - Token counts cap at borderClipMaxTokens. Upstream accepts any
//     count; sixteen parts per edge is far past any authored list and
//     keeps every scratch buffer on the stack.
//
// Edge indices everywhere in this file are physical: 0 top, 1 right,
// 2 bottom, 3 left, the order borderOpsSides emits sides in
// (layout_chrome.go:173). Spans are measured in points from the start of
// the edge: the left end of a horizontal edge, the top end of a vertical
// one, matching upstream shapesSpan.

const (
	BorderClipEdgeTop = iota
	BorderClipEdgeRight
	BorderClipEdgeBottom
	BorderClipEdgeLeft
)

// borderClipMaxTokens caps the parts in one clip list (see header).
const borderClipMaxTokens = 16

// borderClipSpanCap bounds painted spans per edge: alternating parts of a
// capped list paint at most half the parts, plus one whole-edge span.
const borderClipSpanCap = borderClipMaxTokens/2 + 2

// Property names owned by this file and unit conversion factors for
// borderClipLengthPt.
const (
	borderClipProp            = "border-clip"
	borderClipTopProp         = "border-top-clip"
	borderClipRightProp       = "border-right-clip"
	borderClipBottomProp      = "border-bottom-clip"
	borderClipLeftProp        = "border-left-clip"
	borderClipBlockProp       = "border-block-clip"
	borderClipBlockStartProp  = "border-block-start-clip"
	borderClipBlockEndProp    = "border-block-end-clip"
	borderClipInlineProp      = "border-inline-clip"
	borderClipInlineStartProp = "border-inline-start-clip"
	borderClipInlineEndProp   = "border-inline-end-clip"
	borderClipLimitProp       = "border-limit"
	borderClipBoundaryProp    = "border-boundary"
	borderClipShapeProp       = "border-shape"
	borderClipDisplayKeyword  = "display"
	borderClipRemBasePx       = 16
	borderClipPtPerPica       = 12
	borderClipPtPerInch       = 72
	borderClipCmPerInch       = 2.54
	borderClipMmPerInch       = 25.4
	borderClipQPerInch        = 101.6
)

// BorderClipSpan is one painted stretch of a border edge, measured in
// points from the edge start.
type BorderClipSpan struct {
	From, To float64
}

// BorderClipStyle is the stored advanced-edge state for one box. The
// integrator mirrors these fourteen strings onto ResolvedStyle fields of
// the same names (BorderClip, BorderTopClip, and so on); empty means the
// property is absent or carries its initial value, except the clip
// `none` marker, which stays visible so a longhand can override a
// shorthand (upstream declared_shapes.go keeps it for the same reason).
type BorderClipStyle struct {
	Clip        string
	Top         string
	Right       string
	Bottom      string
	Left        string
	Block       string
	BlockStart  string
	BlockEnd    string
	Inline      string
	InlineStart string
	InlineEnd   string
	Limit       string
	Boundary    string
	Shape       string
}

// Active reports whether any clip or limit declaration can cut an edge.
func (values BorderClipStyle) Active() bool {
	if values.Limit != "" {
		return true
	}

	for _, value := range []string{
		values.Clip, values.Top, values.Right, values.Bottom, values.Left,
		values.Block, values.BlockStart, values.BlockEnd,
		values.Inline, values.InlineStart, values.InlineEnd,
	} {
		if value != "" {
			return true
		}
	}

	return false
}

// BorderClipStyleOf builds the paint-time clip state from a resolved
// style's advanced-edge fields.
func BorderClipStyleOf(sty *ResolvedStyle) BorderClipStyle {
	if sty == nil {
		return BorderClipStyle{} //nolint:exhaustruct // zero state
	}

	return BorderClipStyle{
		Clip:        sty.BorderClip,
		Top:         sty.BorderTopClip,
		Right:       sty.BorderRightClip,
		Bottom:      sty.BorderBottomClip,
		Left:        sty.BorderLeftClip,
		Block:       sty.BorderBlockClip,
		BlockStart:  sty.BorderBlockStartClip,
		BlockEnd:    sty.BorderBlockEndClip,
		Inline:      sty.BorderInlineClip,
		InlineStart: sty.BorderInlineStartClip,
		InlineEnd:   sty.BorderInlineEndClip,
		Limit:       sty.BorderLimit,
		Boundary:    sty.BorderBoundary,
		Shape:       sty.BorderShape,
	}
}

// BorderClipSetter stores one normalized advanced-edge value. prop is the
// authored property name and value is the storage form from
// NormalizeBorderClipValue. A nil setter validates and drops the value.
type BorderClipSetter func(style *ResolvedStyle, prop, value string)

// borderClipKind classifies one of the fourteen owned property names.
type borderClipKind int

const (
	borderClipKindClip borderClipKind = iota
	borderClipKindLimit
	borderClipKindBoundary
	borderClipKindShape
)

func borderClipKindOf(prop string) (borderClipKind, bool) {
	switch prop {
	case borderClipProp, borderClipTopProp, borderClipRightProp, borderClipBottomProp,
		borderClipLeftProp, borderClipBlockProp, borderClipBlockStartProp,
		borderClipBlockEndProp, borderClipInlineProp, borderClipInlineStartProp,
		borderClipInlineEndProp:
		return borderClipKindClip, true
	case borderClipLimitProp:
		return borderClipKindLimit, true
	case borderClipBoundaryProp:
		return borderClipKindBoundary, true
	case borderClipShapeProp:
		return borderClipKindShape, true
	default:
		return 0, false
	}
}

// --- token scanning (no allocation: fixed buffers, subslices) ---

// borderClipNumberUnit splits "12.5px" into its number and unit. The unit
// is returned in authored case; callers compare with EqualFold. The scan
// mirrors upstream shapesNumberUnit: optional sign, digits, one dot run.
// borderClipScanEnd returns the end of the numeric prefix of token:
// an optional sign, then digits and dots.
func borderClipScanEnd(token string) int {
	end := 0
	if end < len(token) && (token[end] == '+' || token[end] == '-') {
		end++
	}

	for end < len(token) {
		char := token[end]
		if (char < '0' || char > '9') && char != '.' {
			break
		}

		end++
	}

	return end
}

func borderClipNumberUnit(token string) (float64, string, bool) {
	end := borderClipScanEnd(token)
	if end == 0 {
		return 0, "", false
	}

	number, err := strconv.ParseFloat(token[:end], 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, "", false
	}

	return number, token[end:], true
}

// borderClipLengthUnit reports whether unit (case-insensitive) is one of
// the length-percentage units the draft grammars accept. The empty unit
// is the bare zero, handled by callers.
func borderClipLengthUnit(unit string) bool {
	switch {
	case strings.EqualFold(unit, "px"), strings.EqualFold(unit, "pt"),
		strings.EqualFold(unit, "pc"), strings.EqualFold(unit, "in"),
		strings.EqualFold(unit, "cm"), strings.EqualFold(unit, "mm"),
		strings.EqualFold(unit, "q"), strings.EqualFold(unit, "rem"),
		strings.EqualFold(unit, "em"), unit == "%":
		return true
	default:
		return false
	}
}

// parseBorderClipLength parses one non-negative length-percentage token.
// A bare 0 is a length; a bare nonzero number is not.
func parseBorderClipLength(token string) (float64, bool) {
	number, unit, ok := borderClipNumberUnit(token)
	if !ok || number < 0 {
		return 0, false
	}

	if unit == "" {
		return number, number == 0
	}

	if borderClipLengthUnit(unit) {
		return number, true
	}

	return 0, false
}

// parseBorderClipFlex parses a `<flex>` token such as 2fr.
func parseBorderClipFlex(token string) (float64, bool) {
	number, unit, ok := borderClipNumberUnit(token)

	return number, ok && strings.EqualFold(unit, "fr") && number >= 0
}

// borderClipLengthPt resolves one validated token to points. A percentage
// resolves against edge, em against fontPt, rem against 16px. A flex
// token or an unknown unit resolves to 0, matching upstream
// shapesLengthPt.
func borderClipLengthPt(token string, edge, fontPt float64) float64 {
	number, unit, ok := borderClipNumberUnit(token)
	if !ok || number < 0 {
		return 0
	}

	switch {
	case unit == "%":
		return edge * number / oneHundred
	case strings.EqualFold(unit, "em"):
		if fontPt < 0 || math.IsNaN(fontPt) {
			return 0
		}

		return number * fontPt
	case strings.EqualFold(unit, "rem"):
		return pxToPt(borderClipRemBasePx) * number
	default:
		return borderClipAbsoluteUnitPt(unit, number)
	}
}

// borderClipAbsoluteUnitPt resolves an absolute length unit to
// points. Percentages, em, and rem resolve in borderClipLengthPt.
func borderClipAbsoluteUnitPt(unit string, number float64) float64 {
	switch {
	case strings.EqualFold(unit, "px"):
		return pxToPt(number)
	case strings.EqualFold(unit, "pt"):
		return number
	case strings.EqualFold(unit, "pc"):
		return number * borderClipPtPerPica
	case strings.EqualFold(unit, "in"):
		return number * borderClipPtPerInch
	case strings.EqualFold(unit, "cm"):
		return number * borderClipPtPerInch / borderClipCmPerInch
	case strings.EqualFold(unit, "mm"):
		return number * borderClipPtPerInch / borderClipMmPerInch
	case strings.EqualFold(unit, "q"):
		return number * borderClipPtPerInch / borderClipQPerInch
	default:
		return 0
	}
}

// --- validators and storage normalization ---

// validBorderClipList reports whether value matches
// `none | [ <length-percentage [0,inf]> | <flex> ]+`, with the token cap
// from the file header. `none` must stand alone.
func validBorderClipList(value string) bool {
	var tokens [borderClipMaxTokens]string

	count := splitSpaceTokens(value, tokens[:])
	if count == 0 || count > borderClipMaxTokens {
		return false
	}

	if count == 1 && strings.EqualFold(tokens[0], "none") {
		return true
	}

	for idx := range count {
		if length, ok := parseBorderClipLength(tokens[idx]); ok && length >= 0 {
			continue
		}

		if _, ok := parseBorderClipFlex(tokens[idx]); ok {
			continue
		}

		return false
	}

	return true
}

// borderLimitLengthAccepted reports whether tokens[1] parses as a
// non-negative length-percentage.
func borderLimitLengthAccepted(tokens [3]string) bool {
	length, ok := parseBorderClipLength(tokens[1])

	return ok && length >= 0
}

// validBorderLimitValue reports whether value matches
// `all | [ sides | corners ] <length-percentage>? |
// [ top | right | bottom | left ] <length-percentage>`.
func validBorderLimitValue(value string) bool {
	var tokens [3]string

	count := splitSpaceTokens(value, tokens[:])
	if count == 0 || count > two {
		return false
	}

	switch {
	case strings.EqualFold(tokens[0], "all"):
		return count == 1
	case strings.EqualFold(tokens[0], borderLimitSidesKeyword),
		strings.EqualFold(tokens[0], "corners"):
		if count == 1 {
			return true
		}

		return borderLimitLengthAccepted(tokens)
	case strings.EqualFold(tokens[0], "top"), strings.EqualFold(tokens[0], "right"),
		strings.EqualFold(tokens[0], "bottom"), strings.EqualFold(tokens[0], "left"):
		if count != two {
			return false
		}

		return borderLimitLengthAccepted(tokens)
	default:
		return false
	}
}

// borderLimitSidesKeyword is the border-limit keyword for the four sides.
const borderLimitSidesKeyword = "sides"

// validBorderBoundaryValue reports whether value is none, parent, or
// display, case-insensitive.
func validBorderBoundaryValue(value string) bool {
	switch {
	case strings.EqualFold(value, "none"), strings.EqualFold(value, "parent"),
		strings.EqualFold(value, borderClipDisplayKeyword):
		return true
	default:
		return false
	}
}

// borderClipBasicShape reports whether name is a basic-shape function
// border-shape accepts, mirroring upstream shapesBasicShape.
func borderClipBasicShape(name string) bool {
	switch {
	case strings.EqualFold(name, "inset"), strings.EqualFold(name, "circle"),
		strings.EqualFold(name, "ellipse"), strings.EqualFold(name, "polygon"),
		strings.EqualFold(name, "path"), strings.EqualFold(name, "xywh"),
		strings.EqualFold(name, "shape"), strings.EqualFold(name, objectViewBoxRectShape):
		return true
	default:
		return false
	}
}

// borderClipGeometryBox reports whether word is a geometry-box keyword
// border-shape accepts, mirroring upstream shapesGeometryBox (the local
// shapeBox* constants plus fill-box, stroke-box, view-box).
func borderClipGeometryBox(word string) bool {
	switch {
	case strings.EqualFold(word, shapeBoxMargin), strings.EqualFold(word, shapeBoxBorder),
		strings.EqualFold(word, shapeBoxPadding), strings.EqualFold(word, shapeBoxContent),
		strings.EqualFold(word, "fill-box"), strings.EqualFold(word, "stroke-box"),
		strings.EqualFold(word, "view-box"):
		return true
	default:
		return false
	}
}

// borderClipShapeToken reports whether token is one basic-shape function
// such as circle(40%). The token comes from splitSpaceTokens, which keeps
// a parenthesized group whole, so an unclosed function fails the suffix
// check instead of leaking a partial token.
func borderClipShapeToken(token string) bool {
	open := strings.IndexByte(token, '(')
	if open <= 0 || token[len(token)-1] != ')' {
		return false
	}

	return borderClipBasicShape(token[:open])
}

// validBorderShapeValue reports whether value matches
// `none | [ <basic-shape> <geometry-box>? ]{1,2}`. A geometry box must
// directly follow its shape.
func validBorderShapeValue(value string) bool {
	trimmed := strings.TrimSpace(value)
	if strings.EqualFold(trimmed, "none") {
		return true
	}

	var tokens [6]string

	count := splitSpaceTokens(trimmed, tokens[:])
	if count == 0 || count > len(tokens) {
		return false
	}

	shapes := 0
	prevShape := false

	for idx := range count {
		token := tokens[idx]
		if borderClipShapeToken(token) {
			shapes++
			prevShape = true

			continue
		}

		if !borderClipGeometryBox(token) || !prevShape {
			return false
		}

		prevShape = false
	}

	return shapes >= 1 && shapes <= 2
}

// ValidBorderClipCascadeValue is the cascade gate for the fourteen
// advanced-edge names. Wire it into validCascadeValue
// (style_cascade.go) beside the corner-shape gate: a false return
// rejects the declaration before it can win, so a malformed later value
// preserves the earlier valid winner. var() and CSS-wide keywords pass,
// matching validBorderCascadeValue. Unknown properties also pass.
func ValidBorderClipCascadeValue(prop, value string) bool {
	kind, owned := borderClipKindOf(prop)
	if !owned {
		return true
	}

	text := strings.ToLower(strings.TrimSpace(value))
	if containsVarFunc(value) || tableWideKeyword(text) {
		return true
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}

	switch kind {
	case borderClipKindClip:
		return validBorderClipList(trimmed)
	case borderClipKindLimit:
		return validBorderLimitValue(trimmed)
	case borderClipKindBoundary:
		return validBorderBoundaryValue(trimmed)
	case borderClipKindShape:
		return validBorderShapeValue(trimmed)
	default:
		return false
	}
}

// NormalizeBorderClipValue returns the storage form of one validated
// advanced-edge value, or false when the value does not match the
// property grammar. Storage rules mirror upstream normalizeShapesDeclared
// (declared_shapes.go): a clip `none` stays visible as the interned
// "none", while border-limit `all`, border-boundary `none`, and
// border-shape `none` store as the empty initial. Other values store as
// the trimmed authored subslice; case and spacing fold at geometry time.
func NormalizeBorderClipValue(prop, value string) (string, bool) {
	kind, owned := borderClipKindOf(prop)
	if !owned {
		return "", false
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", false
	}

	switch kind {
	case borderClipKindClip:
		return normalizeBorderClipListValue(trimmed)
	case borderClipKindLimit:
		return normalizeBorderLimitStoreValue(trimmed)
	case borderClipKindBoundary:
		return normalizeBorderBoundaryStoreValue(trimmed)
	case borderClipKindShape:
		return normalizeBorderShapeStoreValue(trimmed)
	default:
		return "", false
	}
}

func normalizeBorderClipListValue(trimmed string) (string, bool) {
	if !validBorderClipList(trimmed) {
		return "", false
	}

	var tokens [2]string
	if splitSpaceTokens(trimmed, tokens[:]) == 1 && strings.EqualFold(tokens[0], "none") {
		return "none", true
	}

	return trimmed, true
}

func normalizeBorderLimitStoreValue(trimmed string) (string, bool) {
	if !validBorderLimitValue(trimmed) {
		return "", false
	}

	if strings.EqualFold(trimmed, "all") {
		return "", true
	}

	return trimmed, true
}

func normalizeBorderBoundaryStoreValue(trimmed string) (string, bool) {
	if !validBorderBoundaryValue(trimmed) {
		return "", false
	}

	switch {
	case strings.EqualFold(trimmed, "parent"):
		return "parent", true
	case strings.EqualFold(trimmed, borderClipDisplayKeyword):
		return borderClipDisplayKeyword, true
	default:
		return "", true
	}
}

func normalizeBorderShapeStoreValue(trimmed string) (string, bool) {
	if !validBorderShapeValue(trimmed) {
		return "", false
	}

	if strings.EqualFold(trimmed, "none") {
		return "", true
	}

	return trimmed, true
}

// ApplyBorderClipProps handles all fourteen advanced-edge properties.
// Wire it into applyBorderGroup (style_properties.go) with the real
// setter once the style fields exist. It reports true for owned names
// even when the value is malformed; a malformed value stores nothing, so
// the previous declaration stays. var() and CSS-wide keywords pass the
// gate but carry no literal value here; the cascade resolves custom
// properties before apply, and wide keywords need per-property reset
// handling in the integrator's setter.
func ApplyBorderClipProps(style *ResolvedStyle, prop, value string, set BorderClipSetter) bool {
	if _, owned := borderClipKindOf(prop); !owned || style == nil {
		return false
	}

	if !ValidBorderClipCascadeValue(prop, value) {
		return true
	}

	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	normalized, ok := NormalizeBorderClipValue(prop, value)
	if !ok {
		return true
	}

	if set != nil {
		set(style, prop, normalized)
	}

	return true
}

// --- logical mapping and per-edge resolution ---

// BorderClipPhysicalEdge names the physical edge a logical clip name
// selects through the local writing-mode and direction map. side is one
// of namedFlowKeywordBlockStart, namedFlowKeywordBlockEnd, marginTrimInlineStart, marginTrimInlineEnd. A nil
// style reads as horizontal left-to-right.
// borderClipStyleOrZero returns style, or a zero style when nil so
// the logical edge maps read the horizontal left-to-right defaults.
func borderClipStyleOrZero(style *ResolvedStyle) *ResolvedStyle {
	if style != nil {
		return style
	}

	var zeroStyle ResolvedStyle

	return &zeroStyle
}

// borderClipEdgeIndex names the physical edge index for an edge word.
// Anything other than top, right, or bottom reads as left.
func borderClipEdgeIndex(edge string) int {
	switch edge {
	case "top":
		return BorderClipEdgeTop
	case "right":
		return BorderClipEdgeRight
	case "bottom":
		return BorderClipEdgeBottom
	default:
		return BorderClipEdgeLeft
	}
}

func BorderClipPhysicalEdge(style *ResolvedStyle, side string) (int, bool) {
	style = borderClipStyleOrZero(style)

	var edge string

	switch side {
	case namedFlowKeywordBlockStart:
		edge = logicalBlockStartEdge(style)
	case namedFlowKeywordBlockEnd:
		edge = logicalOppositeEdge(logicalBlockStartEdge(style))
	case marginTrimInlineStart:
		edge = logicalInlineStartEdge(style)
	case marginTrimInlineEnd:
		edge = logicalOppositeEdge(logicalInlineStartEdge(style))
	default:
		return 0, false
	}

	return borderClipEdgeIndex(edge), true
}

// ValueForEdge picks the clip list that applies to one physical edge. A
// physical longhand beats a logical longhand, which beats the axis
// shorthand, which beats border-clip. The cascade keeps no source order
// between these names, so this fixed precedence stands in for it, the
// same choice upstream borderClipValue makes. The logical step uses the
// local writing-mode and direction map (see the file header for the
// deliberate difference from upstream).
// borderClipEdgeValues resolves the physical, logical, and axis
// clip values for one edge. ok is false for an out-of-range side.
func borderClipEdgeValues(
	values BorderClipStyle, side int, blockStart, inlineStart string,
) (string, string, string, bool) {
	var physical, logical, axis string

	switch side {
	case BorderClipEdgeTop:
		physical = values.Top
		axis = axisClipValue(values, blockStart == "top" || blockStart == "bottom")
		logical = logicalEdgeClipValue(values, "top", blockStart, inlineStart)
	case BorderClipEdgeRight:
		physical = values.Right
		axis = axisClipValue(values, blockStart == "right" || blockStart == "left")
		logical = logicalEdgeClipValue(values, "right", blockStart, inlineStart)
	case BorderClipEdgeBottom:
		physical = values.Bottom
		axis = axisClipValue(values, blockStart == "top" || blockStart == "bottom")
		logical = logicalEdgeClipValue(values, "bottom", blockStart, inlineStart)
	case BorderClipEdgeLeft:
		physical = values.Left
		axis = axisClipValue(values, blockStart == "right" || blockStart == "left")
		logical = logicalEdgeClipValue(values, "left", blockStart, inlineStart)
	default:
		return "", "", "", false
	}

	return physical, logical, axis, true
}

func (values BorderClipStyle) ValueForEdge(style *ResolvedStyle, side int) string {
	style = borderClipStyleOrZero(style)

	blockStart := logicalBlockStartEdge(style)
	inlineStart := logicalInlineStartEdge(style)

	physical, logical, axis, ok := borderClipEdgeValues(values, side, blockStart, inlineStart)
	if !ok {
		return ""
	}

	for _, value := range []string{physical, logical, axis, values.Clip} {
		if value != "" {
			return value
		}
	}

	return ""
}

func axisClipValue(values BorderClipStyle, blockAxis bool) string {
	if blockAxis {
		return values.Block
	}

	return values.Inline
}

func logicalEdgeClipValue(values BorderClipStyle, edge, blockStart, inlineStart string) string {
	switch edge {
	case blockStart:
		return values.BlockStart
	case logicalOppositeEdge(blockStart):
		return values.BlockEnd
	case inlineStart:
		return values.InlineStart
	default:
		return values.InlineEnd
	}
}

// --- span geometry ---

// BorderClipSpans turns one clip list into the painted spans of an edge
// that is edge points long, appended to dst (pass a slice with spare
// capacity to stay allocation free; the input list is never copied).
// Parts alternate painted, skipped, painted. Fixed parts take their
// length, flex parts share what is left, and a list with no flex part
// gets an implicit trailing 1fr so the rest of the edge is painted.
// `none` paints the whole edge. Malformed tokens resolve to zero length;
// the cascade gate rejects them before storage.
func BorderClipSpans(list string, edge, fontPt float64, dst []BorderClipSpan) []BorderClipSpan {
	if !(edge > 0) {
		return dst
	}

	trimmed := strings.TrimSpace(list)
	if strings.EqualFold(trimmed, "none") {
		return append(dst, BorderClipSpan{From: 0, To: edge})
	}

	var tokens [borderClipMaxTokens]string

	count := splitSpaceTokens(trimmed, tokens[:])
	if count == 0 {
		return append(dst, BorderClipSpan{From: 0, To: edge})
	}

	if count > borderClipMaxTokens {
		count = borderClipMaxTokens
	}

	sizes, flexes, fixed, flexSum := borderClipTokenSizes(tokens, count, edge, fontPt)

	parts := count

	if flexSum == 0 {
		flexes[parts] = 1
		flexSum = 1
		parts++
	}

	free := edge - fixed
	if free < 0 {
		free = 0
	}

	return appendBorderClipPainted(dst, parts, sizes, flexes, flexSum, free, edge)
}

// borderClipTokenSizes resolves fixed lengths and flex weights for
// the first count clip tokens.
func borderClipTokenSizes(
	tokens [borderClipMaxTokens]string, count int, edge, fontPt float64,
) ([borderClipMaxTokens + 1]float64, [borderClipMaxTokens + 1]float64, float64, float64) {
	var sizes [borderClipMaxTokens + 1]float64

	var flexes [borderClipMaxTokens + 1]float64

	fixed, flexSum := 0.0, 0.0

	for idx := range count {
		if weight, ok := parseBorderClipFlex(tokens[idx]); ok {
			flexes[idx] = weight
			flexSum += weight

			continue
		}

		sizes[idx] = borderClipLengthPt(tokens[idx], edge, fontPt)
		fixed += sizes[idx]
	}

	return sizes, flexes, fixed, flexSum
}

// appendBorderClipPainted walks the parts in order, appending the
// even (painted) stretches, clipped at the edge end.
func appendBorderClipPainted(
	dst []BorderClipSpan, parts int,
	sizes, flexes [borderClipMaxTokens + 1]float64, flexSum, free, edge float64,
) []BorderClipSpan {
	cursor := 0.0

	for idx := range parts {
		length := sizes[idx]
		if flexes[idx] > 0 {
			length = free * flexes[idx] / flexSum
		}

		if idx%2 == 0 && length > 0 {
			spanEnd := cursor + length
			if spanEnd > edge {
				spanEnd = edge
			}

			if spanEnd > cursor {
				dst = append(dst, BorderClipSpan{From: cursor, To: spanEnd})
			}
		}

		cursor += length
		if cursor >= edge {
			break
		}
	}

	return dst
}

// BorderLimitSpans turns border-limit into painted spans for one edge,
// appended to dst. The second return reports whether the limit cuts the
// edge at all; false means the edge stays whole (including `all` and a
// wrong-axis side keyword). `<side> <length>` keeps that much of every
// edge along the side axis, measured from the named end. `sides
// <length>` keeps a centered stretch. `corners <length>` keeps that much
// at each end. A missing length keeps the whole edge, except corners
// with no length, which follows the same whole-edge rule.
func BorderLimitSpans(limit string, side int, edge, fontPt float64, dst []BorderClipSpan) ([]BorderClipSpan, bool) {
	if !(edge > 0) {
		return dst, false
	}

	var tokens [3]string

	count := splitSpaceTokens(strings.TrimSpace(limit), tokens[:])
	if count == 0 || count > two {
		return dst, false
	}

	horizontal := side == BorderClipEdgeTop || side == BorderClipEdgeBottom

	if borderLimitWrongAxis(tokens[0], horizontal) {
		return dst, false
	}

	length := borderLimitKeptLength(tokens, count, edge, fontPt)

	return appendBorderLimitSpan(dst, tokens[0], edge, length)
}

// borderLimitKeptLength resolves the kept length of a border-limit:
// the whole edge without a length token, else the clamped token.
func borderLimitKeptLength(tokens [3]string, count int, edge, fontPt float64) float64 {
	length := edge
	if count == two {
		length = borderClipLengthPt(tokens[1], edge, fontPt)
		if length > edge {
			length = edge
		}

		if length < 0 {
			length = 0
		}
	}

	return length
}

// appendBorderLimitSpan appends the spans one limit keyword keeps.
func appendBorderLimitSpan(
	dst []BorderClipSpan, keyword string, edge, length float64,
) ([]BorderClipSpan, bool) {
	switch {
	case strings.EqualFold(keyword, "left"), strings.EqualFold(keyword, "top"):
		return append(dst, BorderClipSpan{From: 0, To: length}), true
	case strings.EqualFold(keyword, "right"), strings.EqualFold(keyword, "bottom"):
		return append(dst, BorderClipSpan{From: edge - length, To: edge}), true
	case strings.EqualFold(keyword, borderLimitSidesKeyword):
		return append(dst, BorderClipSpan{From: (edge - length) / two, To: (edge + length) / two}), true
	case strings.EqualFold(keyword, "corners"):
		if length*two >= edge {
			return dst, false
		}

		dst = append(dst, BorderClipSpan{From: 0, To: length})

		return append(dst, BorderClipSpan{From: edge - length, To: edge}), true
	default:
		return dst, false
	}
}

// borderLimitWrongAxis reports whether the limit keyword names an axis
// the edge does not run along: left and right limit the horizontal
// edges, top and bottom the vertical ones.
func borderLimitWrongAxis(keyword string, horizontal bool) bool {
	switch {
	case strings.EqualFold(keyword, "left"), strings.EqualFold(keyword, "right"):
		return !horizontal
	case strings.EqualFold(keyword, "top"), strings.EqualFold(keyword, "bottom"):
		return horizontal
	default:
		return false
	}
}

// BorderClipIntersectSpans returns the stretches both span lists paint,
// appended to dst.
func BorderClipIntersectSpans(left, right []BorderClipSpan, dst []BorderClipSpan) []BorderClipSpan {
	for _, a := range left {
		for _, b := range right {
			from := math.Max(a.From, b.From)
			to := math.Min(a.To, b.To)

			if to > from {
				dst = append(dst, BorderClipSpan{From: from, To: to})
			}
		}
	}

	return dst
}

// SpansForEdge computes the painted spans of one physical edge of a
// width by height (border box) box: the clip list first, then the
// border-limit intersection, mirroring upstream borderEdgeSpans. dst is
// truncated and reused as scratch. The second return reports whether
// clip or limit cut the edge. style may be nil (horizontal ltr map).
func (values BorderClipStyle) SpansForEdge(
	style *ResolvedStyle, side int, width, height, fontPt float64, dst []BorderClipSpan,
) ([]BorderClipSpan, bool) {
	edge := width
	if side == BorderClipEdgeRight || side == BorderClipEdgeLeft {
		edge = height
	}

	if !(edge > 0) || side < BorderClipEdgeTop || side > BorderClipEdgeLeft {
		return dst[:0], false
	}

	dst = dst[:0]
	dst = append(dst, BorderClipSpan{From: 0, To: edge})

	cut := false

	if list := values.ValueForEdge(style, side); list != "" && !strings.EqualFold(strings.TrimSpace(list), "none") {
		dst = BorderClipSpans(list, edge, fontPt, dst[:0])
		cut = true
	}

	if limit, applied := BorderLimitSpans(values.Limit, side, edge, fontPt, nil); applied {
		var scratch [borderClipSpanCap * 2]BorderClipSpan

		dst = BorderClipIntersectSpans(dst, limit, scratch[:0])
		cut = true
	}

	return dst, cut
}

// ClipBorderOps cuts the OpLine border ops in ops to the painted spans
// of their edges (border box at posX, posY with size width by height).
// Ops that are not horizontal or vertical lines on an edge band pass
// through untouched, as do boxes with no clip or limit declaration.
// Dashed and dotted segments clip segment by segment, the same result
// upstream clipBorderOps reaches on its display ops. Rounded
// OpStrokeRect chrome is not an OpLine and passes through uncut; see
// the patch notes in the phase report.
//
// Allocation: one result slice grown from ops capacity when a cut
// changes the count, plus one small span slice per cut edge. Boxes
// without a declaration allocate nothing and return ops unchanged.
func ClipBorderOps(
	ops []Op, values BorderClipStyle, style *ResolvedStyle,
	posX, posY, width, height float64,
) []Op {
	if !values.Active() || len(ops) == 0 {
		return ops
	}

	fontPt := clippedBorderFontSize(style)

	spans, cut := borderClipEdgeSpans(values, style, width, height, fontPt)

	anyCut := anyBorderClipCut(cut)

	out := make([]Op, 0, len(ops))

	for _, line := range ops {
		side, ok := borderClipOpSide(line, posX, posY, width, height)
		if !ok {
			out = append(out, line)

			continue
		}

		// Inset every border side of a clipped box so square line caps
		// stay inside each segment's [From, To] span instead of projecting
		// half the stroke width into the clipped gap, while keeping
		// unclipped sides flush at the four corners.
		if anyCut && line.LineInset == 0 {
			line.LineInset = borderClipSideLineInset(side)
		}

		if !cut[side] {
			out = append(out, line)

			continue
		}

		out = appendBorderClippedLine(out, line, side, spans[side], posX, posY)
	}

	if borderClipOpsUnchanged(out, ops) {
		return ops
	}

	return out
}

func clippedBorderFontSize(style *ResolvedStyle) float64 {
	if style != nil {
		return style.FontSize
	}

	return 0
}

func anyBorderClipCut(cut [4]bool) bool {
	return cut[0] || cut[1] || cut[2] || cut[3]
}

func borderClipSideLineInset(side int) uint8 {
	switch side {
	case BorderClipEdgeTop:
		return LineInsetTop
	case BorderClipEdgeRight:
		return LineInsetRight
	case BorderClipEdgeBottom:
		return LineInsetBottom
	case BorderClipEdgeLeft:
		return LineInsetLeft
	default:
		return 0
	}
}

// borderClipEdgeSpans computes the painted spans and cut flags of
// all four edges.
func borderClipEdgeSpans(
	values BorderClipStyle, style *ResolvedStyle, width, height, fontPt float64,
) ([4][]BorderClipSpan, [4]bool) {
	var spans [4][]BorderClipSpan

	var cut [4]bool

	for side := BorderClipEdgeTop; side <= BorderClipEdgeLeft; side++ {
		var sideSpans []BorderClipSpan

		sideSpans, cut[side] = values.SpansForEdge(style, side, width, height, fontPt, sideSpans)
		spans[side] = sideSpans
	}

	return spans, cut
}

// borderClipOpsUnchanged reports whether clipping left every op as it was.
func borderClipOpsUnchanged(out, ops []Op) bool {
	if len(out) != len(ops) {
		return false
	}

	for idx := range out {
		if out[idx] != ops[idx] {
			return false
		}
	}

	return true
}

// borderClipEps is how far a line may sit from an edge coordinate and
// still belong to it. Local border ops carry exact box coordinates (the
// mixed-width inset is a LineInset flag, not a coordinate shift), so the
// paint epsilon is enough.
const borderClipEps = layoutCoordEpsilon

func nearBorderCoord(first, second float64) bool {
	return math.Abs(first-second) <= borderClipEps
}

// borderClipOpSide names the edge an OpLine border op belongs to.
func borderClipOpSide(line Op, posX, posY, width, height float64) (int, bool) {
	if line.Kind != OpLine {
		return 0, false
	}

	switch {
	case line.H == 0 && line.W > 0:
		if nearBorderCoord(line.Y, posY) {
			return BorderClipEdgeTop, true
		}

		if nearBorderCoord(line.Y, posY+height) {
			return BorderClipEdgeBottom, true
		}
	case line.W == 0 && line.H > 0:
		if nearBorderCoord(line.X, posX) {
			return BorderClipEdgeLeft, true
		}

		if nearBorderCoord(line.X, posX+width) {
			return BorderClipEdgeRight, true
		}
	}

	return 0, false
}

// appendBorderClippedLine appends the parts of one border line op that
// fall inside the painted spans of its edge.
func appendBorderClippedLine(out []Op, line Op, side int, spans []BorderClipSpan, posX, posY float64) []Op {
	horizontal := side == BorderClipEdgeTop || side == BorderClipEdgeBottom

	from, end := line.Y, line.Y+line.H
	origin := posY

	if horizontal {
		from, end = line.X, line.X+line.W
		origin = posX
	}

	for _, span := range spans {
		low := math.Max(from, origin+span.From)
		high := math.Min(end, origin+span.To)

		if high-low <= 0 {
			continue
		}

		part := line
		if horizontal {
			part.X, part.W = low, high-low
		} else {
			part.Y, part.H = low, high-low
		}

		out = append(out, part)
	}

	return out
}

// --- border-shape outline geometry ---

// BorderClipPoint is one outline point in canvas coordinates (y down).
type BorderClipPoint struct {
	X, Y float64
}

// borderShapeSegments is how many straight segments trace a full ellipse,
// matching upstream borderShapeSegments.
const borderShapeSegments = 72

// BorderShapeOutline traces the first basic shape of a border-shape value
// against the border box at (posX, posY) with the given size, appended
// to dst. ok is false for `none`, for two shapes (the two-shape band is
// not painted upstream either), and for shapes this tree does not trace
// here (polygon, path, xywh, rect, shape). Circle, ellipse, and inset
// resolve through the same resolvers shape-outside uses, with margin 0
// and the caller's scale; a geometry-box keyword after the shape is
// read as the border box, as upstream does. Inset returns its four
// corners; circle and ellipse return borderShapeSegments points
// clockwise from the top.
func BorderShapeOutline(
	value string, fontPt float64, posX, posY, width, height, scale float64, dst []BorderClipPoint,
) ([]BorderClipPoint, bool) {
	token, single := borderShapeTokenFor(value, width, height)
	if !single {
		return dst, false
	}

	name, args, parsed := splitShapeFunction(token)
	if !parsed {
		return dst, false
	}

	if scale == 0 || math.IsNaN(scale) {
		scale = 1
	}

	shape := borderShapeExclusion(name, args, posX, posY, width, height, fontPt, scale)
	if shape == nil {
		return dst, false
	}

	if shape.kind == shapeKindInset {
		return append(dst,
			BorderClipPoint{X: shape.x0, Y: shape.y0}, BorderClipPoint{X: shape.x1, Y: shape.y0},
			BorderClipPoint{X: shape.x1, Y: shape.y1}, BorderClipPoint{X: shape.x0, Y: shape.y1}), true
	}

	for step := range borderShapeSegments {
		angle := two*math.Pi*float64(step)/borderShapeSegments - math.Pi/two
		dst = append(dst, BorderClipPoint{
			X: shape.cx + shape.rx*math.Cos(angle),
			Y: shape.cy + shape.ry*math.Sin(angle),
		})
	}

	return dst, true
}

// borderShapeTokenFor returns the single shape token of a
// border-shape value. ok is false for empty, none, degenerate boxes,
// and multi-shape values.
func borderShapeTokenFor(value string, width, height float64) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.EqualFold(trimmed, "none") || !(width > 0 && height > 0) {
		return "", false
	}

	return borderShapeSingleToken(trimmed)
}

// borderShapeExclusion resolves circle, ellipse, and inset shapes
// through the shape-outside resolvers. Other names return nil.
func borderShapeExclusion(
	name, args string, posX, posY, width, height, fontPt, scale float64,
) *shapeExclusion {
	switch {
	case strings.EqualFold(name, listStyleCircle):
		return resolveCircleExclusion(args, posX, posY, width, height, 0, fontPt, scale)
	case strings.EqualFold(name, shapeEllipseKeyword):
		return resolveEllipseExclusion(args, posX, posY, width, height, 0, fontPt, scale)
	case strings.EqualFold(name, insetKeyword):
		return resolveInsetExclusion(args, posX, posY, width, height, 0, fontPt, scale)
	default:
		return nil
	}
}

// borderShapeSingleToken returns the one basic-shape token of a
// border-shape value, or false for none or two shapes.
func borderShapeSingleToken(raw string) (string, bool) {
	var tokens [6]string

	count := splitSpaceTokens(raw, tokens[:])
	if count == 0 || count > len(tokens) {
		return "", false
	}

	found := ""
	shapes := 0

	for idx := range count {
		if borderClipShapeToken(tokens[idx]) {
			shapes++

			if found == "" {
				found = tokens[idx]
			}
		}
	}

	return found, shapes == 1
}

// --- border-boundary geometry ---

// borderBoundarySteps is how many segments trace one quarter of a corner
// curve, matching upstream borderBoundarySteps.
const borderBoundarySteps = 24

// BorderBoundaryRun indexes one traced run inside a points slice:
// points[Start : Start+Count] is one continuous stretch of curve.
type BorderBoundaryRun struct {
	Start, Count int
}

// BorderBoundaryRuns traces one parent corner curve (corner 0 top-left,
// 1 top-right, 2 bottom-right, 3 bottom-left) inset by inset from the
// parent border box, and appends the stretches that lie inside the child
// border box to dst. Runs are appended to runs as absolute index ranges
// into the returned points slice. This mirrors upstream
// borderBoundaryRuns with plain rectangles instead of engine boxes; the
// caller supplies the parent used radii already reduced by the inset,
// as upstream borderBoundaryOps does.
func BorderBoundaryRuns(
	corner int,
	parentX, parentY, parentW, parentH, radX, radY, inset float64,
	childX, childY, childW, childH float64,
	dst []BorderClipPoint, runs []BorderBoundaryRun,
) ([]BorderClipPoint, []BorderBoundaryRun) {
	if !(radX > 0 && radY > 0) {
		return dst, runs
	}

	centerX, centerY, start, ok := borderBoundaryCenter(
		corner, parentX, parentY, parentW, parentH, radX, radY, inset,
	)
	if !ok {
		return dst, runs
	}

	runStart := -1

	flush := func(end int) {
		if runStart >= 0 && end-runStart > 1 {
			runs = append(runs, BorderBoundaryRun{Start: runStart, Count: end - runStart})
		}

		runStart = -1
	}

	for step := 0; step <= borderBoundarySteps; step++ {
		angle := start + math.Pi/two*float64(step)/borderBoundarySteps
		point := BorderClipPoint{X: centerX + radX*math.Cos(angle), Y: centerY + radY*math.Sin(angle)}

		if !borderBoundaryPointInside(point, childX, childY, childW, childH) {
			flush(len(dst))

			continue
		}

		if runStart < 0 {
			runStart = len(dst)
		}

		dst = append(dst, point)
	}

	flush(len(dst))

	return dst, runs
}

// borderBoundaryCenter resolves the ellipse center and start angle
// of one parent corner curve. Corners are 0 top-left, 1 top-right,
// 2 bottom-right, and 3 bottom-left. ok is false for other corners.
func borderBoundaryCenter(
	corner int, parentX, parentY, parentW, parentH, radX, radY, inset float64,
) (float64, float64, float64, bool) {
	centerX, centerY, start := parentX+inset+radX, parentY+inset+radY, math.Pi
	right, bottom := parentX+parentW-inset, parentY+parentH-inset

	switch corner {
	case 1:
		centerX, centerY, start = right-radX, parentY+inset+radY, three*math.Pi/two
	case two:
		centerX, centerY, start = right-radX, bottom-radY, 0
	case three:
		centerX, centerY, start = parentX+inset+radX, bottom-radY, math.Pi/two
	default:
		if corner != 0 {
			return 0, 0, 0, false
		}
	}

	return centerX, centerY, start, true
}

// borderBoundaryPointInside reports whether point lies inside the
// child border box, within the border clip epsilon.
func borderBoundaryPointInside(point BorderClipPoint, childX, childY, childW, childH float64) bool {
	return point.X >= childX-borderClipEps && point.X <= childX+childW+borderClipEps &&
		point.Y >= childY-borderClipEps && point.Y <= childY+childH+borderClipEps
}
