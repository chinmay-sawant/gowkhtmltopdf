package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

// validFontCascadeValue rejects malformed font declarations before the
// cascade picks a winner, so a bad later declaration leaves the earlier
// valid one in force. Accepted sets delegate to the existing font parsers.
// var() and CSS-wide keywords pass through unchanged.
//
//nolint:gocyclo,cyclop,funlen // validFontCascadeValue keeps its decision branches together
func validFontCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case "font-style":
		return val == contentNormal || val == cssFontStyleItalic || val == cssFontStyleOblique
	case "font-weight":
		if val == contentNormal || val == cssFontWeightBold || val == "bolder" || val == "lighter" {
			return true
		}

		number, ok := css.ParseNumber(val)

		return ok && number >= 100 && number <= 900
	case "font-size":
		return validFontSizeValue(val)
	case "font":
		return validFontShorthandGate(val)
	case "font-family":
		return len(css.ParseFontFamily(value)) > 0
	case "font-size-adjust":
		_, _, _, ok := parseFontSizeAdjustValue(value)

		return ok
	case "font-width", "font-stretch":
		_, ok := parseFontWidthValue(value)

		return ok
	case "font-feature-settings":
		_, ok := parseFontFeatureSettingsValue(value)

		return ok
	case "font-kerning":
		return val == fontKerningAuto || val == fontKerningNormal || val == fontKerningNone
	case "font-variant":
		return validFontVariantShorthandGate(val)
	case "font-variant-caps":
		_, ok := normalizeFontVariantCaps(value)

		return ok
	case "font-variant-ligatures":
		_, ok := normalizeFontVariantLigatures(value)

		return ok
	case "font-variant-numeric":
		_, ok := normalizeFontVariantNumeric(value)

		return ok
	case "font-variant-position":
		_, ok := normalizeFontVariantPosition(value)

		return ok
	case "font-variant-east-asian":
		_, ok := normalizeFontVariantEastAsian(value)

		return ok
	case "font-variant-alternates":
		_, ok := normalizeFontVariantAlternates(value)

		return ok
	case "font-variant-emoji":
		_, ok := normalizeFontVariantEmoji(value)

		return ok
	case "font-language-override":
		_, ok := normalizeFontLanguageOverride(value)

		return ok
	case "font-optical-sizing":
		return val == fontOpticalAuto || val == fontOpticalNone
	case "font-palette":
		_, ok := normalizeFontPalette(value)

		return ok
	case "font-variation-settings":
		_, ok := parseFontVariationSettings(value)

		return ok
	case "font-synthesis":
		return validFontSynthesisShorthandGate(val)
	case "font-synthesis-weight", "font-synthesis-style",
		"font-synthesis-small-caps", "font-synthesis-position":
		_, ok := parseFontSynthesisLonghand(value)

		return ok
	default:
		return true
	}
}

func validFontSizeValue(val string) bool {
	if _, ok := fontSizeKeyword(val, containValidateFontSize); ok {
		return true
	}

	if _, parsed := clampLength(val, containValidateFontSize, 0); parsed {
		return true
	}

	number, _, ok := css.ParseLength(val)

	return ok && number >= 0
}

// validFontShorthandGate mirrors parseFontShorthand token order: leading
// style and weight keywords, then a required size token (with optional
// /line-height), then the family list.
func validFontShorthandGate(val string) bool {
	for _, page := range strings.Fields(val) {
		switch page {
		case cssFontStyleItalic, cssFontStyleOblique, "bold", contentNormal:
			continue
		}

		if number, ok := css.ParseNumber(page); ok && number >= 100 && number <= 900 {
			continue
		}

		sizePart, linePart, hasLine := strings.Cut(page, "/")
		if !validFontSizeValue(sizePart) {
			return false
		}

		if hasLine && !validLineHeightValue(linePart) {
			return false
		}

		return true
	}

	return false
}

func validFontVariantShorthandGate(val string) bool {
	if val == fontVariantNormal || val == fontKerningNone || val == fontVariantCapsSmall {
		return true
	}

	tokens := strings.Fields(val)
	if len(tokens) == 0 {
		return false
	}

	for _, tok := range tokens {
		switch {
		case isFontVariantCapsKeyword(tok), isFontVariantPositionKeyword(tok),
			isFontVariantLigatureKeyword(tok), isFontVariantNumericKeyword(tok),
			isFontVariantEastAsianKeyword(tok):
		default:
			return false
		}
	}

	return true
}

func validFontSynthesisShorthandGate(val string) bool {
	if val == cssDisplayNone {
		return true
	}

	tokens := strings.Fields(val)
	if len(tokens) == 0 {
		return false
	}

	for _, tok := range tokens {
		switch tok {
		case "weight", "style", fontVariantCapsSmall, propPosition:
		default:
			return false
		}
	}

	return true
}
