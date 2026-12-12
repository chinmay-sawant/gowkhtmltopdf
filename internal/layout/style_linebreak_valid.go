package layout

import (
	"strconv"
	"strings"
)

// validLineBreakCascadeValue rejects malformed line-breaking declarations
// before the cascade picks a winner, so a bad later declaration leaves the
// earlier valid one in force. Accepted sets mirror the setters in
// style_text_props.go, style_hyphenation_props.go and
// style_properties.go. var() and CSS-wide keywords pass through unchanged.
func validLineBreakCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case "block-ellipsis":
		return val == "no-ellipsis" || val == "ellipsis" || isBlockEllipsisString(strings.TrimSpace(value))
	case "hyphens":
		return val == cssDisplayNone || val == "manual" || val == overflowAuto
	case "hyphenate-character":
		// Auto, a quoted string, or one bare single-rune token (the
		// upstream unquoted ~ case). Two tokens fail, and a bare
		// multi-rune ident such as bogus is not a character value.
		return val == overflowAuto || isQuotedStringValue(val) ||
			(len(strings.Fields(val)) == 1 && len([]rune(val)) == 1)
	case "hyphenate-limit-chars":
		return validHyphenateLimitCharsValue(val)
	case "hyphenate-limit-last":
		return isHyphenateLimitLastValue(val)
	case "hyphenate-limit-lines":
		if val == "no-limit" {
			return true
		}

		n, err := strconv.Atoi(val)

		return err == nil && n >= 0
	case "hyphenate-limit-zone":
		return validHyphenateLimitZoneValue(val)
	case "line-clamp", "max-lines":
		if val == cssDisplayNone {
			return true
		}

		n, err := strconv.Atoi(val)

		return err == nil && n > 0
	case "text-overflow":
		return val == "clip" || val == "ellipsis" || val == "fade" || isQuotedStringValue(strings.TrimSpace(value))
	case "text-wrap":
		return validTextWrapValue(val)
	case "text-wrap-mode":
		return val == "wrap" || val == cssWhiteSpaceNowrap
	case "text-wrap-style":
		return validTextWrapStyleValue(val)
	case "white-space":
		switch val {
		case contentNormal, cssWhiteSpaceNowrap, cssWhiteSpacePre, cssWhiteSpacePreWrap, cssWhiteSpacePreLine:
			return true
		}

		return false
	case "white-space-collapse":
		switch val {
		case "collapse", "preserve", "preserve-breaks", "preserve-spaces", "break-spaces":
			return true
		}

		return false
	case "white-space-trim":
		return validWhiteSpaceTrimValue(val)
	case "overflow-wrap", "word-wrap":
		switch val {
		case contentNormal, "break-word", overflowWrapAnywhere, "break-spaces":
			return true
		}

		return false
	case "word-break":
		switch val {
		case contentNormal, "break-all", "keep-all", "break-word":
			return true
		}

		return false
	case "line-break":
		return validLineBreakKeywordValue(val)
	default:
		return true
	}
}

func validHyphenateLimitCharsValue(val string) bool {
	if val == overflowAuto {
		return true
	}

	tokens := strings.Fields(val)
	if len(tokens) == 0 || len(tokens) > maxHyphenateLimitValues {
		return false
	}

	for _, tok := range tokens {
		if tok == overflowAuto {
			continue
		}

		n, err := strconv.Atoi(tok)
		if err != nil || n < 0 {
			return false
		}
	}

	return true
}

func validHyphenateLimitZoneValue(val string) bool {
	if strings.HasSuffix(val, "%") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(val, "%"), 64)

		return err == nil && n >= 0
	}

	length, ok := plainLength(val, 16, 0)

	return ok && length >= 0
}

func validTextWrapStyleValue(val string) bool {
	switch val {
	case overflowAuto, "balance", "pretty", "stable", "avoid-short-last-line":
		return true
	default:
		return false
	}
}

func validTextWrapValue(val string) bool {
	tokens := strings.Fields(val)
	if len(tokens) == 0 || len(tokens) > 2 {
		return false
	}

	seenMode, seenStyle := false, false

	for _, tok := range tokens {
		switch tok {
		case "wrap", cssWhiteSpaceNowrap:
			if seenMode {
				return false
			}

			seenMode = true
		// Shorthand style set mirrors upstream
		// textWrapShorthandValueAccepted (auto/balance/stable only):
		// pretty and avoid-short-last-line are longhand-only there,
		// so text-wrap:pretty drops here and keeps an earlier valid
		// shorthand winner. Auto was missing locally and dropped.
		case overflowAuto, "balance", "stable":
			if seenStyle {
				return false
			}

			seenStyle = true
		default:
			return false
		}
	}

	return true
}

func validWhiteSpaceTrimValue(val string) bool {
	switch val {
	case cssDisplayNone, "discard-before", "discard-after", "discard-inner":
		return true
	default:
		return false
	}
}

func validLineBreakKeywordValue(val string) bool {
	switch val {
	case overflowAuto, contentNormal, "strict", "loose", "anywhere", "unconditional":
		return true
	default:
		return false
	}
}
