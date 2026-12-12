package layout

import "strings"

const (
	blinkKeyword = "blink"
)

const (
	emphasisStyleOpen = "open"
)

// validDecorationCascadeValue rejects malformed text-decoration,
// text-emphasis, text-shadow and underline declarations before the
// cascade picks a winner, so a bad later declaration leaves the earlier
// valid one in force. Accepted sets mirror the setters in
// style_text_props.go and style_text_support_props.go. var() and
// CSS-wide keywords pass through unchanged.
//
//nolint:gocyclo,cyclop,funlen // validDecorationCascadeValue keeps its decision branches together
func validDecorationCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case "text-decoration":
		_, ok := parseTextDecorationShorthandTokens(val, containValidateFontSize, [3]float64{})

		return ok
	case textDecorationLineProperty:
		return validTextDecorationLineValue(val)
	case textDecorationColorProperty, "text-emphasis-color":
		_, ok := parseUsedColor(value, [3]float64{})

		return ok
	case textDecorationStyleProperty:
		switch val {
		case solidKeyword, "double", "dotted", "dashed", "wavy":
			return true
		}

		return false
	case textDecorationThicknessProperty:
		if val == overflowAuto || val == underlinePositionFromFont {
			return true
		}

		thickness, ok := plainLength(val, containValidateFontSize, 0)

		return ok && thickness > 0
	case "text-decoration-inset":
		_, ok := parseTextDecorationInset(val, containValidateFontSize)

		return ok
	case "text-decoration-skip":
		var scratch ResolvedStyle

		return applyTextDecorationSkipShorthand(&scratch, val)
	case "text-decoration-skip-box":
		return val == cssDisplayNone || val == columnSpanAll
	case "text-decoration-skip-self":
		_, ok := parseTextDecorationSkipSelf(val)

		return ok
	case "text-decoration-skip-spaces":
		_, ok := parseTextDecorationSkipSpaces(val)

		return ok
	case "text-decoration-skip-ink":
		return val == overflowAuto || val == cssDisplayNone || val == columnSpanAll
	case "text-emphasis":
		return validTextEmphasisValue(value)
	case "text-emphasis-style":
		return validTextEmphasisStyleValue(val)
	case "text-emphasis-position":
		return val == "over" || val == RubyPositionUnder
	case "text-emphasis-skip":
		return validTextEmphasisSkipValue(val)
	case "text-shadow":
		return validTextShadowValue(value)
	case textUnderlineOffsetProperty:
		if val == overflowAuto {
			return true
		}

		_, ok := plainLength(val, containValidateFontSize, 0)

		return ok
	case textUnderlinePositionProperty:
		switch val {
		case overflowAuto, underlinePositionFromFont, RubyPositionUnder, "left", "right":
			return true
		}

		return false
	case textStrokeWidthProp:
		_, ok := parseTextStrokeWidth(val, containValidateFontSize)

		return ok
	case textStrokeProp:
		return validTextStrokeShorthandValue(value)
	default:
		return true
	}
}

func validTextDecorationLineValue(val string) bool {
	toks := strings.Fields(val)
	if len(toks) == 0 {
		return false
	}

	seen := map[string]bool{}

	for _, tok := range toks {
		switch tok {
		case cssTextDecorationUnderline, cssTextDecorationOverline,
			cssTextDecorationLineThrough, blinkKeyword, cssDisplayNone:
			if seen[tok] {
				return false
			}

			seen[tok] = true
		default:
			return false
		}
	}

	return !seen[cssDisplayNone] || len(toks) == 1
}

// textDecorationParts is the categorized token set of one
// text-decoration shorthand declaration.
type textDecorationParts struct {
	lines     []string
	style     string
	color     string
	thickness string
	hasColor  bool
}

// parseTextDecorationShorthandTokens classifies shorthand tokens into
// line, style, color and thickness parts. Any unrecognized, duplicated
// or conflicting token rejects the whole declaration.
//
//nolint:gocognit,cyclop,funlen // nested guards stay with their steps
func parseTextDecorationShorthandTokens(
	val string, fsize float64, fallback [3]float64,
) (textDecorationParts, bool) {
	var parts textDecorationParts

	var buf [8]string

	count := splitSpaceTokens(val, buf[:])
	if count == 0 || count > len(buf) {
		return parts, false
	}

	seenLine := map[string]bool{}

	for _, tok := range buf[:count] {
		lower := strings.ToLower(tok)
		switch lower {
		case cssTextDecorationUnderline, cssTextDecorationOverline, cssTextDecorationLineThrough, blinkKeyword:
			if seenLine[lower] {
				return parts, false
			}

			seenLine[lower] = true

			parts.lines = append(parts.lines, lower)
		case cssDisplayNone:
			if count != 1 {
				return parts, false
			}

			parts.lines = append(parts.lines, lower)
		case solidKeyword, "double", "dotted", "dashed", "wavy":
			if parts.style != "" {
				return parts, false
			}

			parts.style = lower
		case overflowAuto, underlinePositionFromFont:
			if parts.thickness != "" {
				return parts, false
			}

			parts.thickness = lower
		default:
			if parts.thickness == "" {
				if thickness, ok := plainLength(tok, fsize, 0); ok && thickness > 0 {
					parts.thickness = tok

					continue
				}
			}

			if parts.hasColor {
				return parts, false
			}

			if _, ok := parseUsedColor(tok, fallback); !ok {
				return parts, false
			}

			parts.color, parts.hasColor = tok, true
		}
	}

	return parts, parts.hasColor || len(parts.lines) > 0 || parts.style != "" || parts.thickness != ""
}

func validTextEmphasisValue(value string) bool {
	val := strings.TrimSpace(value)
	if val == "" {
		return false
	}

	if strings.EqualFold(val, cssDisplayNone) {
		return true
	}

	tokens := strings.Fields(val)
	seenFill, seenShape := false, false

	for _, tok := range tokens {
		lower := strings.ToLower(tok)
		if lower == emphasisStyleFilled || lower == emphasisStyleOpen {
			if seenFill {
				return false
			}

			seenFill = true

			continue
		}

		if isEmphasisStyleKeyword(lower) {
			if seenShape {
				return false
			}

			seenShape = true

			continue
		}

		if _, ok := parseUsedColor(tok, [3]float64{}); !ok {
			return false
		}
	}

	return true
}

func validTextEmphasisStyleValue(val string) bool {
	if val == cssDisplayNone {
		return true
	}

	tokens := strings.Fields(val)
	if len(tokens) == 0 {
		return false
	}

	for _, tok := range tokens {
		if !isEmphasisStyleKeyword(tok) {
			return false
		}
	}

	return true
}

func validTextEmphasisSkipValue(val string) bool {
	if val == cssDisplayNone {
		return true
	}

	tokens := strings.Fields(val)
	if len(tokens) == 0 {
		return false
	}

	for _, tok := range tokens {
		switch tok {
		case RubyOverhangSpaces, emphasisSkipPunctuation, "symbols", "narrow":
		default:
			return false
		}
	}

	return true
}

func validTextShadowValue(value string) bool {
	val := strings.TrimSpace(value)
	if val == "" || strings.EqualFold(val, cssDisplayNone) {
		return true
	}

	for _, part := range splitCommaRespectParens(val) {
		fields := strings.Fields(part)
		if len(fields) < twoTokens {
			return false
		}

		if _, ok := plainLength(fields[0], containValidateFontSize, 0); !ok {
			return false
		}

		if _, ok := plainLength(fields[1], containValidateFontSize, 0); !ok {
			return false
		}
	}

	return true
}
