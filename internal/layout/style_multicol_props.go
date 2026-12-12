package layout

import (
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

	if applyColumnRuleProps(style, prop, value, fsize) {
		return true
	}

	return applyColumnFillSpanProps(style, prop, value)
}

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
	default:
		return false
	}

	return true
}

func applyColumnRuleShorthand(style *ResolvedStyle, value string, fsize float64) {
	width, ruleStyle, color, ok := parseRuleShorthand(value, fsize, style.Color)
	if !ok {
		return
	}

	style.ColumnRuleWidth = width
	style.ColumnRuleStyle = ruleStyle
	style.ColumnRuleColor = color
	style.ColumnRuleColorSet = true
}

func applyColumnCountWidthProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case "column-count":
		return setColumnCountValue(style, value)
	case "column-width":
		return setColumnWidthValue(style, value, fsize, viewportW)
	case "columns":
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
	case "columns":
		return validColumnsShorthandValue(val)
	default:
		return true
	}
}

func validMulticolLength(val string) bool {
	if val == overflowAuto {
		return true
	}

	v, ok := lengthBox(val, 16, 0, overflowAuto)

	return ok && v >= 0
}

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
func expandColumnsDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != "columns" {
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
