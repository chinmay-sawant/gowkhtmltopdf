package layout

import "strings"

// validOverflowCascadeValue rejects malformed overflow and
// overflow-clip-margin declarations before the cascade picks a winner, so
// a bad later declaration leaves the earlier valid one in force. Accepted
// sets mirror parseOverflowKeyword and the clip-margin applier in
// style_advanced_props.go. var() and CSS-wide keywords pass through.
func validOverflowCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case overflowProperty, overflowXProperty, overflowYProperty, overflowBlockProperty, overflowInlineProperty:
		_, ok := parseOverflowKeyword(val)

		return ok
	case "overflow-clip-margin", "overflow-clip-margin-block", "overflow-clip-margin-block-end",
		"overflow-clip-margin-block-start", "overflow-clip-margin-bottom",
		"overflow-clip-margin-inline", "overflow-clip-margin-inline-end",
		"overflow-clip-margin-inline-start", "overflow-clip-margin-left",
		"overflow-clip-margin-right", "overflow-clip-margin-top":
		return validOverflowClipMarginValue(val)
	default:
		return true
	}
}

// validOverflowClipMarginValue accepts the clip-margin grammar the applier
// reads: an optional visual-box keyword plus length tokens, or a lone
// visual-box keyword. Every token must be one of the two.
func validOverflowClipMarginValue(val string) bool {
	tokens := strings.Fields(val)
	if len(tokens) == 0 {
		return false
	}

	for _, tok := range tokens {
		switch tok {
		case "content-box", "padding-box", "border-box", "fill-box", "stroke-box", "view-box":
			continue
		}

		if _, ok := parseAdvancedLengthOK(tok, containValidateFontSize); !ok {
			return false
		}
	}

	return true
}
