package layout

import "strings"

// applyTextBoxProps owns text-box / text-box-trim / text-box-edge (CSS Inline 3).
func applyTextBoxProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext,
	_ *ResolvedStyle, _ bool,
) bool {
	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case textBoxProperty:
		return applyTextBoxShorthand(style, val)
	case "text-box-trim":
		trim, ok := parseTextBoxTrim(val)
		if !ok {
			return false
		}

		style.TextBoxTrim = trim
	case "text-box-edge":
		over, under, ok := parseTextBoxEdge(val)
		if !ok {
			return false
		}

		style.TextBoxEdgeOver = over
		style.TextBoxEdgeUnder = under
	default:
		return false
	}

	return true
}

// applyTextBoxShorthand validates every token before writing any field, so a
// shorthand with a bogus edge token does not apply its trim token either.
func applyTextBoxShorthand(style *ResolvedStyle, val string) bool {
	if val == contentNormal {
		style.TextBoxTrim = cssDisplayNone
		style.TextBoxEdgeOver = "auto"
		style.TextBoxEdgeUnder = "auto"

		return true
	}

	parts := strings.Fields(val)
	if len(parts) == 0 {
		return false
	}

	rest := parts
	trim := ""
	hasTrim := false

	if parsed, ok := parseTextBoxTrim(parts[0]); ok {
		trim, hasTrim, rest = parsed, true, parts[1:]
	}

	if len(rest) == 0 {
		if hasTrim {
			style.TextBoxTrim = trim
		}

		return hasTrim
	}

	over, under, ok := parseTextBoxEdge(strings.Join(rest, " "))
	if !ok {
		return false
	}

	if hasTrim {
		style.TextBoxTrim = trim
	}

	style.TextBoxEdgeOver = over
	style.TextBoxEdgeUnder = under

	return true
}

func parseTextBoxTrim(val string) (string, bool) {
	switch val {
	case cssDisplayNone, textBoxTrimStartKeyword, trimEndKeyword, textBoxTrimBothKeyword:
		return val, true
	default:
		return "", false
	}
}

const textBoxEdgePartCount = 2

func parseTextBoxEdge(val string) (string, string, bool) {
	parts := strings.Fields(val)
	switch len(parts) {
	case 1:
		switch parts[0] {
		case "auto":
			return "auto", "auto", true
		case "text":
			return "text", "text", true
		default:
			return "", "", false
		}
	case textBoxEdgePartCount:
		if !isTextBoxEdgeOver(parts[0]) || !isTextBoxEdgeUnder(parts[1]) {
			return "", "", false
		}

		return parts[0], parts[1], true
	default:
		return "", "", false
	}
}

func isTextBoxEdgeOver(val string) bool {
	switch val {
	case "auto", "text", "cap", "ex", initialLetterAlignIdeo, "ideographic-ink":
		return true
	default:
		return false
	}
}

func isTextBoxEdgeUnder(val string) bool {
	switch val {
	case "auto", "text", initialLetterAlignAlpha, initialLetterAlignIdeo, "ideographic-ink":
		return true
	default:
		return false
	}
}
