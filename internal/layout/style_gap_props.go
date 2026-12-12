package layout

// splitTopLevelWhitespace splits on whitespace runs outside any
// parentheses, so a calc() or var() component containing spaces stays
// one token. Gap shorthand values use it because their components may
// be calc expressions such as calc(1.1rem * 0.6).
//
//nolint:cyclop // splitTopLevelWhitespace keeps its decision branches together
func splitTopLevelWhitespace(value string) []string {
	var parts []string

	depth := 0
	start := -1

	for idx := range len(value) {
		currByte := value[idx]

		switch {
		case currByte == '(':
			depth++

			if start < 0 {
				start = idx
			}
		case currByte == ')':
			if depth > 0 {
				depth--
			}

			if start < 0 {
				start = idx
			}
		case currByte == ' ' || currByte == '\t' || currByte == '\n' || currByte == '\r' || currByte == '\f':
			if depth == 0 && start >= 0 {
				parts = append(parts, value[start:idx])
				start = -1
			}
		default:
			if start < 0 {
				start = idx
			}
		}
	}

	if start >= 0 {
		parts = append(parts, value[start:])
	}

	return parts
}

// applyGapProps owns gap, row-gap, column-gap, and the legacy grid-* aliases.
func applyGapProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case gapKeyword, gridGapProperty:
		return applyGapShorthand(style, value, fsize, ctx.viewportW)
	case rowGapProperty, gridRowGapProperty:
		return applyRowGap(style, value, fsize, ctx.viewportW)
	case columnGapProperty, gridColumnGapProperty:
		return applyColumnGap(style, value, fsize, ctx.viewportW)
	default:
		return false
	}
}

func parseGapComponent(tok string, fsize, viewportW float64) (float64, bool, bool) {
	if tok == contentNormal {
		return 0, true, true
	}

	if v, ok := lengthBox(tok, fsize, viewportW, cssDisplayNone); ok && v >= 0 {
		return v, false, true
	}

	return 0, false, false
}

func applyGapShorthand(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	parts := splitTopLevelWhitespace(value)
	switch len(parts) {
	case 1:
		gapVal, isNormal, ok := parseGapComponent(parts[0], fsize, viewportW)
		if !ok {
			return true
		}

		style.Gap = gapVal
		style.RowGap = gapVal
		style.ColumnGap = gapVal
		style.ColumnGapNormal = isNormal
	case maxTwoValueArgs:
		rowV, _, rowOK := parseGapComponent(parts[0], fsize, viewportW)
		colV, colNormal, colOK := parseGapComponent(parts[1], fsize, viewportW)

		if !rowOK || !colOK {
			return true
		}

		style.Gap = rowV
		style.RowGap = rowV
		style.ColumnGap = colV
		style.ColumnGapNormal = colNormal
	}

	return true
}

func applyRowGap(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	if v, ok := lengthBox(value, fsize, viewportW, cssDisplayNone); ok && v >= 0 {
		style.RowGap = v
		style.Gap = v
	}

	return true
}

func applyColumnGap(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	if value == contentNormal {
		style.ColumnGap = 0
		style.ColumnGapNormal = true
	} else if v, ok := lengthBox(value, fsize, viewportW, cssDisplayNone); ok && v >= 0 {
		style.ColumnGap = v
		style.ColumnGapNormal = false
	}

	return true
}
