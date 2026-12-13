//nolint:cyclop // CSS Text 4/5 spacing property parsers
package layout

import "strings"

// applyTextAutospaceProps owns text-autospace, text-spacing, text-spacing-trim,
// text-group-align, and text-fit. Named to avoid clashing with the existing
// letter/word-spacing helper applyTextSpacingProps in style_properties.go.
func applyTextAutospaceProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext,
	_ *ResolvedStyle, _ bool,
) bool {
	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case "text-autospace":
		if isTextAutospaceValue(val) {
			style.TextAutospace = val
		}
	case "text-spacing":
		applyTextSpacingShorthand(style, val)
	case "text-spacing-trim":
		if isTextSpacingTrimValue(val) {
			style.TextSpacingTrim = val
		}
	case "text-group-align":
		if isTextGroupAlignValue(val) {
			style.TextGroupAlign = val
		}
	case "text-fit":
		// Upstream grammar; the normalized value drives applyTextFit.
		if normalized, ok := normalizeTextFit(val); ok {
			style.TextFit = normalized
		}
	default:
		return false
	}

	return true
}

func applyTextSpacingShorthand(style *ResolvedStyle, val string) {
	style.TextSpacing = val

	// text-spacing: none = space-all + no-autospace; normal = normal normal.
	switch val {
	case cssDisplayNone:
		style.TextSpacingTrim = spaceAllKeyword
		style.TextAutospace = textAutospaceNone

		return
	case contentNormal:
		style.TextSpacingTrim = contentNormal
		style.TextAutospace = contentNormal

		return
	}

	// Mirror trim keywords onto text-spacing-trim and autospace keywords onto
	// text-autospace when present.
	var autospace []string

	for _, tok := range strings.Fields(val) {
		if isTextSpacingTrimValue(tok) {
			style.TextSpacingTrim = tok
		} else if isTextAutospaceValue(tok) {
			autospace = append(autospace, tok)
		}
	}

	if len(autospace) > 0 {
		style.TextAutospace = strings.Join(autospace, " ")
	}
}

func isTextAutospaceValue(val string) bool {
	switch val {
	case "no-autospace", contentNormal, "auto",
		textAutospaceIdeographAlpha, "ideograph-numeric", emphasisSkipPunctuation,
		"insert", "replace":
		return true
	default:
		// Allow space-separated combinations used by the draft.
		for _, tok := range strings.Fields(val) {
			switch tok {
			case "ideograph-alpha", "ideograph-numeric", emphasisSkipPunctuation,
				"insert", "replace", "auto", "no-autospace":
				continue
			default:
				return false
			}
		}

		return val != ""
	}
}

func isTextSpacingTrimValue(val string) bool {
	switch val {
	case spaceAllKeyword, "normal", "space-first", textBoxTrimStartKeyword, textBoxTrimBothKeyword,
		spaceOrTrimKeyword, trimAllKeyword, "trim-auto":
		return true
	default:
		return false
	}
}

func isTextGroupAlignValue(val string) bool {
	switch val {
	case cssDisplayNone, RubyAlignStart, namedFlowKeywordEnd, "left", "right", "center":
		return true
	default:
		return false
	}
}

func isTextFitValue(val string) bool {
	_, ok := normalizeTextFit(val)

	return ok
}
