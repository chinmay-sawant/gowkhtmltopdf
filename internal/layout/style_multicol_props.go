package layout

import (
	"maps"
	"strconv"
	"strings"
)

// Multicol Level 2 extras: column-height / column-wrap.
const (
	columnWrapAuto   = "auto"
	columnWrapWrap   = "wrap"
	columnWrapNowrap = "nowrap"
)

// applyMulticolGroup handles column-* props (count/width/columns, rule,
// fill/span, height, wrap).
func applyMulticolGroup(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	if applyColumnCountWidthProps(style, prop, value, fsize, ctx.viewportW) {
		return true
	}

	if applyColumnHeightWrapProps(style, prop, value, fsize, ctx.viewportW) {
		return true
	}

	if applyRowRuleProps(style, prop, value, fsize) {
		return true
	}

	if applyColumnRuleProps(style, prop, value, fsize) {
		return true
	}

	return applyColumnFillSpanProps(style, prop, value)
}

//nolint:cyclop // applyColumnRuleProps keeps its decision branches together
func applyColumnRuleProps(style *ResolvedStyle, prop, value string, fsize float64) bool {
	switch prop {
	case "column-rule":
		applyColumnRuleShorthand(style, value, fsize)
	case "column-rule-width":
		if width, parsed := parseOutlineWidth(value, fsize); parsed {
			style.ColumnRuleWidth = width
		}
	case "column-rule-style":
		if ruleStyle, parsed := parseOutlineStyle(value); parsed {
			style.ColumnRuleStyle = ruleStyle
		}
	case "column-rule-color":
		if color, parsed := parseUsedColor(value, style.Color); parsed {
			style.ColumnRuleColor = color
			style.ColumnRuleColorSet = true
		}
	case "column-rule-break":
		applyColumnRuleKeyword(style, value, columnRuleBreakKey,
			cssDisplayNone, contentNormal, columnRuleBreakIntersection)
	case "column-rule-visibility-items":
		applyColumnRuleKeyword(style, value, columnRuleVisibilityKey,
			columnRuleVisibilityAll, columnRuleVisibilityAround, columnRuleVisibilityBetween, contentNormal)
	default:
		return applyColumnRuleInsetProps(style, prop, value, fsize)
	}

	return true
}

// applyColumnRuleKeyword stamps one keyword decoration value when it is
// in the accepted set. An unaccepted value leaves any earlier stamp in
// force.
func applyColumnRuleKeyword(style *ResolvedStyle, value, key string, keywords ...string) {
	word := strings.ToLower(strings.TrimSpace(value))

	for _, keyword := range keywords {
		if word == keyword {
			stampColumnRuleValue(style, key, word)

			return
		}
	}
}

// stampColumnRuleValue stores one decoration stamp. The style map is
// cloned on the first stamp for this element so an inherited shared map
// is never mutated; column-rule-owned marks a map already cloned here.
func stampColumnRuleValue(style *ResolvedStyle, key, val string) {
	if style.CustomProps == nil {
		style.CustomProps = map[string]string{}
	}

	if style.CustomProps[columnRuleOwnedKey] == "" {
		style.CustomProps = maps.Clone(style.CustomProps)
		style.CustomProps[columnRuleOwnedKey] = "1"
	}

	style.CustomProps[key] = val
}

func stampColumnRuleInset(style *ResolvedStyle, key string, inset columnRuleInset) {
	stampColumnRuleValue(style, key, encodeColumnRuleInset(inset))
}

// applyColumnRuleInsetProps stores the column-rule-inset-* properties:
// the four longhands, the cap and junction pairs, the inset-start and
// inset-end side pairs, and the inset shorthand. Every declaration is
// parsed whole before any stamp moves, so a malformed value leaves the
// earlier winner in force.
//
//nolint:cyclop // applyColumnRuleInsetProps keeps its decision branches together
func applyColumnRuleInsetProps(style *ResolvedStyle, prop, value string, fsize float64) bool {
	switch prop {
	case "column-rule-inset-cap-start":
		applyColumnRuleInsetSide(style, value, fsize, columnRuleInsetCapStartKey)
	case "column-rule-inset-cap-end":
		applyColumnRuleInsetSide(style, value, fsize, columnRuleInsetCapEndKey)
	case "column-rule-inset-junction-start":
		applyColumnRuleInsetSide(style, value, fsize, columnRuleInsetJunctionStartKey)
	case "column-rule-inset-junction-end":
		applyColumnRuleInsetSide(style, value, fsize, columnRuleInsetJunctionEndKey)
	case "column-rule-inset-cap":
		applyColumnRuleInsetPair(style, value, fsize, columnRuleInsetCapStartKey, columnRuleInsetCapEndKey)
	case "column-rule-inset-junction":
		applyColumnRuleInsetPair(style, value, fsize, columnRuleInsetJunctionStartKey, columnRuleInsetJunctionEndKey)
	case "column-rule-inset-start":
		applyColumnRuleInsetBothSides(style, value, fsize, columnRuleInsetCapStartKey, columnRuleInsetJunctionStartKey)
	case "column-rule-inset-end":
		applyColumnRuleInsetBothSides(style, value, fsize, columnRuleInsetCapEndKey, columnRuleInsetJunctionEndKey)
	case "column-rule-inset":
		applyColumnRuleInsetShorthand(style, value, fsize)
	default:
		return false
	}

	return true
}

func applyColumnRuleInsetSide(style *ResolvedStyle, value string, fsize float64, key string) {
	if inset, parsed := parseColumnRuleInset(value, fsize); parsed {
		stampColumnRuleInset(style, key, inset)
	}
}

func applyColumnRuleInsetPair(
	style *ResolvedStyle, value string, fsize float64, startKey, endKey string,
) {
	if start, end, parsed := parseColumnRuleInsetPair(value, fsize); parsed {
		stampColumnRuleInset(style, startKey, start)
		stampColumnRuleInset(style, endKey, end)
	}
}

func applyColumnRuleInsetBothSides(
	style *ResolvedStyle, value string, fsize float64, capKey, junctionKey string,
) {
	if inset, parsed := parseColumnRuleInset(value, fsize); parsed {
		stampColumnRuleInset(style, capKey, inset)
		stampColumnRuleInset(style, junctionKey, inset)
	}
}

// applyColumnRuleInsetShorthand stores "<cap> [ / <junction> ]?". An
// omitted junction copies the cap values; one value fills both cap sides.
func applyColumnRuleInsetShorthand(style *ResolvedStyle, value string, fsize float64) {
	capPart, junctionPart, hasJunction := strings.Cut(value, "/")

	capStart, capEnd, parsed := parseColumnRuleInsetPair(capPart, fsize)
	if !parsed {
		return
	}

	junctionValue := capPart

	if hasJunction {
		junctionValue = junctionPart
	}

	junctionStart, junctionEnd, junctionParsed := parseColumnRuleInsetPair(junctionValue, fsize)
	if !junctionParsed {
		return
	}

	stampColumnRuleInset(style, columnRuleInsetCapStartKey, capStart)
	stampColumnRuleInset(style, columnRuleInsetCapEndKey, capEnd)
	stampColumnRuleInset(style, columnRuleInsetJunctionStartKey, junctionStart)
	stampColumnRuleInset(style, columnRuleInsetJunctionEndKey, junctionEnd)
}

// parseColumnRuleInsetPair parses a one-or-two-token inset pair. One
// value fills both sides.
func parseColumnRuleInsetPair(value string, fsize float64) (columnRuleInset, columnRuleInset, bool) {
	fields := strings.Fields(value)
	if len(fields) == 0 || len(fields) > 2 {
		return columnRuleInset{value: 0, percent: false, overlapJoin: false},
			columnRuleInset{value: 0, percent: false, overlapJoin: false}, false
	}

	start, parsed := parseColumnRuleInset(fields[0], fsize)
	if !parsed {
		return columnRuleInset{value: 0, percent: false, overlapJoin: false},
			columnRuleInset{value: 0, percent: false, overlapJoin: false}, false
	}

	end := start

	if len(fields) == twoTokens {
		var endParsed bool

		end, endParsed = parseColumnRuleInset(fields[1], fsize)
		if !endParsed {
			return columnRuleInset{value: 0, percent: false, overlapJoin: false},
				columnRuleInset{value: 0, percent: false, overlapJoin: false}, false
		}
	}

	return start, end, true
}

func applyColumnRuleShorthand(style *ResolvedStyle, value string, fsize float64) {
	width, ruleStyle, color, ok := parseRuleShorthand(value, fsize, style.Color)
	if !ok {
		return
	}

	style.ColumnRuleWidth = width
	style.ColumnRuleStyle = ruleStyle

	// An omitted color (or an explicit currentColor) must not bake the
	// color in force during the shorthand pass: the color longhand
	// applies afterwards, so leaving ColorSet false lets the emitter
	// read the resolved element color at paint time.
	if columnRuleShorthandHasColor(value, fsize, style.Color) {
		style.ColumnRuleColor = color
		style.ColumnRuleColorSet = true
	} else {
		style.ColumnRuleColorSet = false
	}
}

// columnRuleShorthandHasColor reports whether the shorthand carries a
// color token other than currentColor. Width and style tokens are not
// colors.
func columnRuleShorthandHasColor(value string, fsize float64, current [3]float64) bool {
	for start := 0; ; {
		token, next, ok := nextSpaceToken(value, start)
		if !ok {
			return false
		}

		if strings.EqualFold(token, "currentColor") {
			start = next

			continue
		}

		if _, parsed := parseOutlineStyle(token); parsed {
			start = next

			continue
		}

		if _, parsed := parseOutlineWidth(token, fsize); parsed {
			start = next

			continue
		}

		if _, parsed := parseUsedColor(token, current); parsed {
			return true
		}

		start = next
	}
}

func applyColumnCountWidthProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case "column-count":
		return setColumnCountValue(style, value)
	case "column-width":
		return setColumnWidthValue(style, value, fsize, viewportW)
	case columnsProperty:
		parseColumnsShorthand(style, value, fsize, viewportW)
	default:
		return false
	}

	return true
}

func setColumnCountValue(style *ResolvedStyle, value string) bool {
	if value == overflowAuto {
		style.ColumnCount = 0
	} else if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && n >= 1 {
		style.ColumnCount = n
	}

	return true
}

func setColumnWidthValue(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	if value == overflowAuto {
		style.ColumnWidth = -1
	} else if v, ok := lengthBox(value, fsize, viewportW, overflowAuto); ok && v >= 0 {
		style.ColumnWidth = v
	}

	return true
}

func applyColumnHeightWrapProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case "column-height":
		return setColumnHeightValue(style, value, fsize, viewportW)
	case "column-wrap":
		return setColumnWrapValue(style, value)
	default:
		return false
	}
}

func setColumnHeightValue(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	val := strings.TrimSpace(value)
	if val == overflowAuto {
		style.ColumnHeight = -1

		return true
	}

	if v, ok := lengthBox(val, fsize, viewportW, overflowAuto); ok && v >= 0 {
		style.ColumnHeight = v
	}

	return true
}

func setColumnWrapValue(style *ResolvedStyle, value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case columnWrapAuto, columnWrapWrap, columnWrapNowrap:
		style.ColumnWrap = strings.ToLower(strings.TrimSpace(value))
	}

	return true
}

func applyColumnFillSpanProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "column-span":
		switch value {
		case cssDisplayNone, "all":
			style.ColumnSpan = value
		}
	case "column-fill":
		switch value {
		case balanceKeyword, overflowAuto:
			style.ColumnFill = value
		}
	default:
		return false
	}

	return true
}

// validMulticolCascadeValue rejects malformed column-count, column-width,
// column-height, column-span, column-fill, column-wrap and columns values
// before the cascade picks a winner, so a bad later declaration leaves the
// earlier valid one in force. Accepted sets mirror the setters below and in
// parseColumnsShorthand (style_values.go). var() and CSS-wide keywords pass
// through unchanged. The dispatch lives in validCascadeValue
// (style_cascade.go), which the integrator owns.
//
//nolint:cyclop,funlen // validMulticolCascadeValue keeps its decision branches together
func validMulticolCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case "column-count":
		if val == overflowAuto {
			return true
		}

		n, err := strconv.Atoi(val)

		return err == nil && n >= 1
	case "column-width", "column-height":
		return validMulticolLength(val)
	case "column-span":
		return val == cssDisplayNone || val == columnSpanAll
	case "column-fill":
		return val == balanceKeyword || val == overflowAuto
	case "column-wrap":
		switch val {
		case columnWrapAuto, columnWrapWrap, columnWrapNowrap:
			return true
		}

		return false
	case columnsProperty:
		return validColumnsShorthandValue(val)
	case "column-rule":
		var scratch ResolvedStyle

		return validLogicalBorderShorthand(&scratch, val)
	case "column-rule-width":
		_, parsed := parseOutlineWidth(val, containValidateFontSize)

		return parsed
	case "column-rule-style":
		_, parsed := parseOutlineStyle(val)

		return parsed
	case "column-rule-color":
		_, parsed := parseUsedColor(value, [3]float64{})

		return parsed
	case "column-rule-break":
		switch val {
		case cssDisplayNone, contentNormal, columnRuleBreakIntersection:
			return true
		}

		return false
	case "column-rule-visibility-items":
		switch val {
		case columnRuleVisibilityAll, columnRuleVisibilityAround,
			columnRuleVisibilityBetween, contentNormal:
			return true
		}

		return false
	case "column-rule-inset-cap-start", "column-rule-inset-cap-end",
		"column-rule-inset-junction-start", "column-rule-inset-junction-end",
		"column-rule-inset-start", "column-rule-inset-end":
		_, parsed := parseColumnRuleInset(val, containValidateFontSize)

		return parsed
	case "column-rule-inset-cap", "column-rule-inset-junction":
		return validColumnRuleInsetPairValue(val)
	case "column-rule-inset":
		return validColumnRuleInsetValue(val)
	default:
		return true
	}
}

func validColumnRuleInsetPairValue(val string) bool {
	fields := strings.Fields(val)
	if len(fields) == 0 || len(fields) > 2 {
		return false
	}

	for _, field := range fields {
		if _, parsed := parseColumnRuleInset(field, containValidateFontSize); !parsed {
			return false
		}
	}

	return true
}

func validColumnRuleInsetValue(val string) bool {
	capPart, junctionPart, hasJunction := strings.Cut(val, "/")
	if !validColumnRuleInsetPairValue(capPart) {
		return false
	}

	if !hasJunction {
		return true
	}

	return validColumnRuleInsetPairValue(junctionPart)
}

func validMulticolLength(val string) bool {
	if val == overflowAuto {
		return true
	}

	v, ok := lengthBox(val, containValidateFontSize, 0, overflowAuto)

	return ok && v >= 0
}

//nolint:cyclop // validColumnsShorthandValue keeps its decision branches together
func validColumnsShorthandValue(val string) bool {
	main, heightPart, hasHeight := strings.Cut(val, "/")
	seenCount, seenWidth := false, false

	for _, tok := range strings.Fields(main) {
		switch {
		case tok == overflowAuto:
		case validMulticolCountToken(tok) && !seenCount:
			seenCount = true
		case validMulticolLength(tok) && tok != overflowAuto && !seenWidth:
			seenWidth = true
		default:
			return false
		}
	}

	if !hasHeight {
		return true
	}

	fields := strings.Fields(heightPart)

	return len(fields) == 1 && validMulticolLength(fields[0])
}

// expandColumnsDeclaration expands columns into its longhands so the
// shorthand and a longhand compete per property by specificity and source
// order, the way expandFlexDeclaration handles flex. Omitted components
// reset to auto, including column-height when the Multicol-2 slash part is
// absent, mirroring parseColumnsShorthand. An unreadable token drops the
// whole shorthand and leaves earlier winners intact. The dispatch lives in
// expandShorthandDeclaration (style_cascade.go), which the integrator owns.
//
//nolint:cyclop // expandColumnsDeclaration keeps its decision branches together
func expandColumnsDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != columnsProperty {
		return nil, false
	}

	if containsVarFunc(value) {
		return nil, false
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if tableWideKeyword(val) {
		return nil, false
	}

	main, heightPart, hasHeight := strings.Cut(val, "/")
	countTok, widthTok := overflowAuto, overflowAuto
	seenCount, seenWidth := false, false

	for _, tok := range strings.Fields(main) {
		switch {
		case tok == overflowAuto:
		case validMulticolCountToken(tok) && !seenCount:
			countTok, seenCount = tok, true
		case tok != overflowAuto && validMulticolLength(tok) && !seenWidth:
			widthTok, seenWidth = tok, true
		default:
			return nil, true
		}
	}

	heightTok := overflowAuto

	if hasHeight {
		fields := strings.Fields(heightPart)
		if len(fields) != 1 || !validMulticolLength(fields[0]) {
			return nil, true
		}

		heightTok = fields[0]
	}

	return []logicalPropDecl{
		{"column-count", countTok},
		{"column-width", widthTok},
		{"column-height", heightTok},
	}, true
}

func validMulticolCountToken(tok string) bool {
	n, err := strconv.Atoi(tok)

	return err == nil && n >= 1
}

// columnWrapCreatesRows reports whether overflow past column-height (or a
// definite container height) should open a new multicol row in the block
// direction.
//
// Multicol-2:
//   - wrap: always open further rows
//   - nowrap: one row only (overflow columns in the inline direction are not
//     shipped; leftover items are not packed into a second block-direction row)
//   - auto: wrap when column-height is definite, otherwise nowrap
func columnWrapCreatesRows(style ResolvedStyle) bool {
	switch style.ColumnWrap {
	case columnWrapWrap:
		return true
	case columnWrapNowrap:
		return false
	default: // auto
		return style.ColumnHeight >= 0
	}
}
