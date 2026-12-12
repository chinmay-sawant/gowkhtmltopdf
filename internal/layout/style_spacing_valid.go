package layout

import (
	"strconv"
	"strings"
)

const (
	interWordKeyword = "inter-word"
)

// validSpacingCascadeValue rejects malformed spacing and alignment
// declarations before the cascade picks a winner. Accepted sets mirror
// the setters in style_properties.go, style_text_props.go and
// style_text_spacing_props.go. var() and CSS-wide keywords pass through.
//
//nolint:cyclop,funlen // validSpacingCascadeValue keeps its decision branches together
func validSpacingCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case "hanging-punctuation":
		return isHangingPunctuationValue(val)
	case "letter-spacing", "word-spacing":
		if val == contentNormal {
			return true
		}

		_, ok := plainLength(val, containValidateFontSize, 0)

		return ok
	case "tab-size":
		if number, err := strconv.ParseFloat(val, 64); err == nil && number >= 0 {
			return true
		}

		length, ok := plainLength(val, containValidateFontSize, 0)

		return ok && length >= 0
	case "text-align", textAlignAllProperty:
		switch val {
		case floatLeft, fxCenter, cssTextAlignJustify, floatRight, fxEnd, fxStart:
			return true
		}

		return false
	case textAlignLastProperty:
		switch val {
		case overflowAuto, floatLeft, floatRight, fxCenter, cssTextAlignJustify, fxStart, fxEnd:
			return true
		}

		return false
	case "text-autospace":
		return isTextAutospaceValue(val)
	case "text-group-align":
		return isTextGroupAlignValue(val)
	case "text-indent":
		_, ok := plainLength(val, containValidateFontSize, 0)

		return ok
	case textJustifyProperty:
		switch val {
		case overflowAuto, cssDisplayNone, interWordKeyword, "inter-character":
			return true
		}

		return false
	case "text-spacing":
		return isTextSpacingValue(val)
	case "text-spacing-trim":
		return isTextSpacingTrimValue(val)
	case wordSpaceTransformProp:
		return wordSpaceTransformValueAccepted(value)
	case "text-fit":
		return isTextFitValue(val)
	case "text-transform":
		switch val {
		case textTransformNone, textTransformUppercase, textTransformLowercase, textTransformCapitalize:
			return true
		}

		return false
	default:
		return true
	}
}

func isTextSpacingValue(val string) bool {
	if val == contentNormal {
		return true
	}

	tokens := strings.Fields(val)
	if len(tokens) == 0 || len(tokens) > 2 {
		return false
	}

	for _, tok := range tokens {
		switch tok {
		case textBoxTrimStartKeyword, trimEndKeyword, textBoxTrimBothKeyword, trimAllKeyword, "trim-auto",
			"space-first", "space-last", spaceAllKeyword, spaceOrTrimKeyword:
		default:
			return false
		}
	}

	return true
}
