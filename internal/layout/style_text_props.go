//nolint:cyclop,funlen,mnd,goconst,wsl,nlreturn // text and decoration property helpers
package layout

import (
	"strconv"
	"strings"
)

// applyTextPropsWave3 handles CSS text and text-decoration properties.
func applyTextPropsWave3(
	style *ResolvedStyle, prop, value string, fsize float64, _ *ResolvedStyle, _ bool,
) bool {
	switch prop {
	case textAlignLastProperty:
		setTextAlignLast(style, value)
	case textAlignAllProperty:
		setTextAlignValue(style, value)
		setTextAlignLast(style, value)
	case tabSizeProperty:
		setTabSize(style, value, fsize)
	case textWrapProperty:
		setTextWrap(style, value)
	case textWrapModeProperty:
		setTextWrapMode(style, value)
	case textWrapStyleProperty:
		setTextWrapStyle(style, value)
	case whiteSpaceCollapseProperty:
		setWhiteSpaceCollapse(style, value)
	case whiteSpaceTrimProperty:
		setWhiteSpaceTrim(style, value)
	case hyphensProperty:
		setHyphens(style, value)
	case hyphenateCharacterProperty:
		setHyphenateCharacter(style, value)
	case textJustifyProperty:
		setTextJustify(style, value)
	case lineBreakProperty:
		setLineBreakKeyword(style, value)

	case textDecorationLineProperty:
		setTextDecorationLine(style, value)
	case textDecorationColorProperty:
		if c, ok := parseUsedColor(value, style.Color); ok {
			style.TextDecorationColor = c
			style.TextDecorationColorSet = true
		}
	case textDecorationStyleProperty:
		setTextDecorationStyle(style, value)
	case textDecorationThicknessProperty:
		setTextDecorationThickness(style, value, fsize)
	case textUnderlineOffsetProperty:
		if off, ok := plainLength(value, fsize, 0); ok {
			style.TextUnderlineOffset = off
		}
	case textUnderlinePositionProperty:
		setTextUnderlinePosition(style, value)
	case textStrokeWidthProp:
		setTextStrokeWidth(style, value, fsize)
	case textStrokeProp:
		applyTextStrokeShorthand(style, value, fsize)
	case textShadowProperty:
		applyTextShadow(style, value, fsize)
	case textEmphasisProperty:
		setTextEmphasis(style, value)
	case textEmphasisStyleProperty:
		setTextEmphasisStyle(style, value)
	case textEmphasisColorProperty:
		setTextEmphasisColor(style, value)
	case textEmphasisPositionProperty:
		setTextEmphasisPosition(style, value)
	case textEmphasisSkipProperty:
		setTextEmphasisSkip(style, value)

	default:
		return false
	}

	return true
}

func ensureEmphasisMap(style *ResolvedStyle) {
	if style.CustomProps == nil {
		style.CustomProps = make(map[string]string)
	}
}

func setTextEmphasis(style *ResolvedStyle, value string) {
	ensureEmphasisMap(style)
	val := strings.TrimSpace(value)
	low := strings.ToLower(val)
	if low == "" {
		return
	}

	if low == "none" {
		style.CustomProps["__emph_style"] = "none"
		return
	}

	// Validate every token before writing anything, so a malformed
	// shorthand keeps the earlier valid winner.
	var styleToks []string

	colorTok := ""

	for _, tok := range strings.Fields(val) {
		tl := strings.ToLower(tok)
		if isEmphasisStyleKeyword(tl) {
			styleToks = append(styleToks, tl)

			continue
		}

		if _, ok := parseUsedColor(tok, style.Color); ok {
			colorTok = tok

			continue
		}

		return
	}

	if len(styleToks) > 0 {
		style.CustomProps["__emph_style"] = strings.Join(styleToks, " ")
	}

	if colorTok != "" {
		style.CustomProps["__emph_color"] = colorTok
	}

	if style.CustomProps["__emph_style"] == "" {
		style.CustomProps["__emph_style"] = emphasisStyleFilled
	}
}

func setTextEmphasisStyle(style *ResolvedStyle, value string) {
	ensureEmphasisMap(style)
	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return
	}

	if val == "none" {
		style.CustomProps["__emph_style"] = "none"
		return
	}

	for _, tok := range strings.Fields(val) {
		if !isEmphasisStyleKeyword(tok) {
			return
		}
	}

	style.CustomProps["__emph_style"] = val
}

func setTextEmphasisColor(style *ResolvedStyle, value string) {
	ensureEmphasisMap(style)

	if _, ok := parseUsedColor(value, style.Color); ok {
		style.CustomProps["__emph_color"] = strings.TrimSpace(value)
	}
}

func setTextEmphasisPosition(style *ResolvedStyle, value string) {
	ensureEmphasisMap(style)
	val := strings.ToLower(strings.TrimSpace(value))
	if val == "over" || val == RubyPositionUnder {
		style.CustomProps["__emph_position"] = val
	}
}

func setTextEmphasisSkip(style *ResolvedStyle, value string) {
	ensureEmphasisMap(style)
	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return
	}

	if val == "none" {
		style.CustomProps["__emph_skip"] = val
		return
	}

	for _, tok := range strings.Fields(val) {
		switch tok {
		case RubyOverhangSpaces, emphasisSkipPunctuation, "symbols", "narrow":
		default:
			return
		}
	}

	style.CustomProps["__emph_skip"] = val
}

// isEmphasisStyleKeyword reports the text-emphasis-style keywords other
// than none: the filled/open fill plus the shape.
func isEmphasisStyleKeyword(tok string) bool {
	switch tok {
	case emphasisStyleFilled, emphasisStyleOpen, "dot", listStyleCircle, "double-circle", "triangle", "sesame":
		return true
	default:
		return false
	}
}

// setTextUnderlinePosition stores auto | from-font | under | left | right.
// Invalid values keep the earlier winner.
func setTextUnderlinePosition(style *ResolvedStyle, value string) {
	val := strings.ToLower(strings.TrimSpace(value))
	switch val {
	case overflowAuto, underlinePositionFromFont, RubyPositionUnder, "left", "right":
		style.TextUnderlinePosition = val
	}
}

func setTextAlignLast(style *ResolvedStyle, value string) {
	val := strings.ToLower(strings.TrimSpace(value))
	switch val {
	case "auto", floatLeft, floatRight, fxCenter, cssTextAlignJustify, RubyAlignStart, namedFlowKeywordEnd:
		style.TextAlignLast = val
	}
}

func setTabSize(style *ResolvedStyle, value string, fsize float64) {
	val := strings.TrimSpace(value)
	if n, err := strconv.ParseFloat(val, 64); err == nil && n >= 0 {
		style.TabSize = n
		if style.CustomProps != nil {
			delete(style.CustomProps, "__tab_size_is_length")
		}
		return
	}
	if length, ok := plainLength(val, fsize, 0); ok && length >= 0 {
		style.TabSize = length
		ensureEmphasisMap(style)
		style.CustomProps["__tab_size_is_length"] = "1"
	}
}

const (
	textJustifyNone           = "none"
	textJustifyInterCharacter = "inter-character"
)

// setTextJustify stores validated text-justify tokens. no-compress is
// kept for the mode helper to strip; it only forbids shrinking, which
// this engine never does.
func setTextJustify(style *ResolvedStyle, value string) {
	val := strings.ToLower(strings.TrimSpace(value))
	tokens := strings.Fields(val)
	if len(tokens) == 0 {
		return
	}

	for _, tok := range tokens {
		switch tok {
		case overflowAuto, cssDisplayNone, interWordKeyword, textJustifyInterCharacter, "no-compress":
		default:
			return
		}
	}

	style.TextJustify = val
}

// textJustifyMode normalizes a text-justify value to its justification
// method (auto | none | inter-word | inter-character). The no-compress
// modifier is stripped. Unknown values fall back to auto.
func textJustifyMode(style *ResolvedStyle) string {
	if style == nil {
		return overflowAuto
	}

	cleaned := strings.ReplaceAll(strings.ToLower(style.TextJustify), "no-compress", " ")

	for _, field := range strings.Fields(cleaned) {
		switch field {
		case cssDisplayNone:
			return textJustifyNone
		case textJustifyInterCharacter:
			return textJustifyInterCharacter
		case interWordKeyword:
			return interWordKeyword
		}
	}

	return overflowAuto
}

func setTextWrapStyle(style *ResolvedStyle, value string) {
	val := strings.ToLower(strings.TrimSpace(value))
	if validTextWrapStyleValue(val) {
		style.TextWrapStyle = val
	}
}

func setWhiteSpaceTrim(style *ResolvedStyle, value string) {
	val := strings.ToLower(strings.TrimSpace(value))
	if validWhiteSpaceTrimValue(val) {
		style.WhiteSpaceTrim = val
	}
}

func setHyphenateCharacter(style *ResolvedStyle, value string) {
	val := strings.ToLower(strings.TrimSpace(value))
	// Upstream accepts auto or one token, quoted or bare, and strips
	// surrounding quotes unconditionally. A quoted string may hold
	// spaces. Bare tokens count only as a single rune (the unquoted
	// ~ case); a bare multi-rune ident such as bogus is rejected so
	// malformed declarations keep the earlier valid character.
	if val == overflowAuto || isQuotedStringValue(val) ||
		(len(strings.Fields(val)) == 1 && len([]rune(val)) == 1) {
		style.HyphenateCharacter = strings.Trim(strings.TrimSpace(value), `"'`)
	}
}

func setLineBreakKeyword(style *ResolvedStyle, value string) {
	val := strings.ToLower(strings.TrimSpace(value))
	if validLineBreakKeywordValue(val) {
		style.LineBreak = val
	}
}

func setTextWrap(style *ResolvedStyle, value string) {
	if !validTextWrapValue(strings.ToLower(strings.TrimSpace(value))) {
		return
	}

	style.TextWrap = strings.TrimSpace(value)
	for _, tok := range strings.Fields(value) {
		tok = strings.ToLower(tok)
		if tok == columnWrapWrap || tok == "nowrap" {
			setTextWrapMode(style, tok)
		} else {
			style.TextWrapStyle = tok
		}
	}
}

func setTextWrapMode(style *ResolvedStyle, value string) {
	val := strings.ToLower(strings.TrimSpace(value))
	if val != columnWrapWrap && val != cssWhiteSpaceNowrap {
		return
	}

	style.TextWrapMode = val
	if val == "nowrap" {
		style.WhiteSpace = cssWhiteSpaceNowrap
	} else if val == columnWrapWrap && style.WhiteSpace == cssWhiteSpaceNowrap {
		style.WhiteSpace = contentNormal
	}
}

func setWhiteSpaceCollapse(style *ResolvedStyle, value string) {
	val := strings.ToLower(strings.TrimSpace(value))
	switch val {
	case namedFlowKeywordCollapse, whiteSpacePreserveValue, preserveBreaksKeyword,
		preserveSpacesKeyword, breakSpacesKeyword:
	default:
		return
	}

	style.WhiteSpaceCollapse = val
	switch val {
	case namedFlowKeywordCollapse:
		style.WhiteSpace = contentNormal
	case whiteSpacePreserveValue:
		style.WhiteSpace = cssWhiteSpacePre
	case preserveBreaksKeyword:
		style.WhiteSpace = cssWhiteSpacePreLine
	case preserveSpacesKeyword, breakSpacesKeyword:
		style.WhiteSpace = cssWhiteSpacePreWrap
	}
}

func setHyphens(style *ResolvedStyle, value string) {
	val := strings.ToLower(strings.TrimSpace(value))
	switch val {
	case "none", hyphenationManual, "auto":
		style.Hyphens = val
	}
}

func setTextDecorationLine(style *ResolvedStyle, value string) {
	toks := strings.Fields(strings.ToLower(strings.TrimSpace(value)))
	if len(toks) == 0 {
		return
	}

	var underline, overline, lineThrough, blink, none bool

	for _, tok := range toks {
		switch tok {
		case cssTextDecorationUnderline:
			if underline {
				return
			}

			underline = true
		case cssTextDecorationOverline:
			if overline {
				return
			}

			overline = true
		case cssTextDecorationLineThrough:
			if lineThrough {
				return
			}

			lineThrough = true
		case blinkKeyword:
			if blink {
				return
			}

			blink = true
		case "none":
			if none {
				return
			}

			none = true
		default:
			return
		}
	}

	if none && len(toks) > 1 {
		return
	}

	style.TextDecorationLine = strings.Join(toks, " ")

	switch {
	case underline:
		style.TextDecoration = cssTextDecorationUnderline
	case lineThrough:
		style.TextDecoration = cssTextDecorationLineThrough
	case overline:
		style.TextDecoration = cssTextDecorationOverline
	default:
		style.TextDecoration = cssDisplayNone
	}
}

func setTextDecorationStyle(style *ResolvedStyle, value string) {
	val := strings.ToLower(strings.TrimSpace(value))
	switch val {
	case solidKeyword, "double", "dotted", "dashed", "wavy":
		style.TextDecorationStyle = val
	}
}

func setTextDecorationThickness(style *ResolvedStyle, value string, fsize float64) {
	val := strings.TrimSpace(value)
	if val == "auto" || val == underlinePositionFromFont {
		style.TextDecorationThickness = 0
		return
	}
	if th, ok := plainLength(val, fsize, 0); ok && th > 0 {
		style.TextDecorationThickness = th
	}
}

func applyTextShadow(style *ResolvedStyle, value string, fsize float64) {
	val := strings.TrimSpace(value)
	if val == "" || strings.EqualFold(val, cssDisplayNone) {
		style.TextShadowSet = false
		style.TextShadowX, style.TextShadowY, style.TextShadowBlur = 0, 0, 0
		if style.CustomProps != nil {
			delete(style.CustomProps, "__text_shadow_extra")
			delete(style.CustomProps, "__text_shadow_raw")
		}
		return
	}

	shadows := splitCommaRespectParens(val)
	if len(shadows) == 0 {
		return
	}

	// First shadow goes into the primary fields for backward compat.
	// Parse and validate it fully before writing, so a malformed value
	// keeps the earlier valid shadow.
	parts := strings.Fields(shadows[0])
	if len(parts) < 2 {
		return
	}

	offsetX, okX := plainLength(parts[0], fsize, 0)
	offsetY, okY := plainLength(parts[1], fsize, 0)

	if !okX || !okY {
		return
	}

	blur := 0.0
	idx := 2

	if idx < len(parts) {
		if b, ok := plainLength(parts[idx], fsize, 0); ok {
			if b < 0 {
				return
			}

			blur = b
			idx++
		}
	}

	color := style.Color

	if idx < len(parts) {
		c, ok := parseUsedColor(strings.Join(parts[idx:], " "), style.Color)
		if !ok {
			return
		}

		color = c
	}

	style.TextShadowX = offsetX
	style.TextShadowY = offsetY
	style.TextShadowBlur = blur
	style.TextShadowColor = color
	style.TextShadowSet = true
	// Store remaining shadows encoded for paint.
	if len(shadows) > 1 {
		ensureEmphasisMap(style)
		var extra []string
		for _, sh := range shadows[1:] {
			p := parseSingleShadow(sh, fsize, style.Color)
			extra = append(extra, shadowEncode(p))
		}
		style.CustomProps["__text_shadow_extra"] = strings.Join(extra, "|")
		style.CustomProps["__text_shadow_raw"] = val
	} else if style.CustomProps != nil {
		delete(style.CustomProps, "__text_shadow_extra")
		delete(style.CustomProps, "__text_shadow_raw")
	}
}

type shadowSpec struct {
	x, y, blur float64
	color      [3]float64
}

func parseSingleShadow(input string, fsize float64, fallback [3]float64) shadowSpec {
	var shadow shadowSpec
	shadow.color = fallback
	parts := strings.Fields(input)
	if len(parts) >= 1 {
		if x, ok := plainLength(parts[0], fsize, 0); ok {
			shadow.x = x
		}
	}
	if len(parts) >= 2 {
		if y, ok := plainLength(parts[1], fsize, 0); ok {
			shadow.y = y
		}
	}
	if len(parts) >= 3 {
		applyShadowBlurColor(&shadow, parts, fsize, fallback)
	}
	return shadow
}

func applyShadowBlurColor(shadow *shadowSpec, parts []string, fsize float64, fallback [3]float64) {
	blur, ok := plainLength(parts[2], fsize, 0)
	if !ok || blur < 0 {
		// Third token is actually color when blur absent.
		if c, ok := parseUsedColor(strings.Join(parts[2:], " "), fallback); ok {
			shadow.color = c
		}

		return
	}

	shadow.blur = blur

	if len(parts) < 4 {
		return
	}

	if c, ok := parseUsedColor(strings.Join(parts[3:], " "), fallback); ok {
		shadow.color = c
	}
}

func shadowEncode(shadow shadowSpec) string {
	return strings.Join([]string{
		strconv.FormatFloat(shadow.x, 'f', -1, 64),
		strconv.FormatFloat(shadow.y, 'f', -1, 64),
		strconv.FormatFloat(shadow.blur, 'f', -1, 64),
		strconv.FormatFloat(shadow.color[0], 'f', -1, 64),
		strconv.FormatFloat(shadow.color[1], 'f', -1, 64),
		strconv.FormatFloat(shadow.color[2], 'f', -1, 64),
	}, ",")
}

func shadowDecode(input string) (shadowSpec, bool) {
	empty := shadowSpec{x: 0, y: 0, blur: 0, color: [3]float64{}}
	parts := strings.Split(input, ",")
	if len(parts) != 6 {
		return empty, false
	}
	var shadow shadowSpec
	var err error
	if shadow.x, err = strconv.ParseFloat(parts[0], 64); err != nil {
		return empty, false
	}
	if shadow.y, err = strconv.ParseFloat(parts[1], 64); err != nil {
		return empty, false
	}
	if shadow.blur, err = strconv.ParseFloat(parts[2], 64); err != nil {
		return empty, false
	}
	if shadow.color[0], err = strconv.ParseFloat(parts[3], 64); err != nil {
		return empty, false
	}
	if shadow.color[1], err = strconv.ParseFloat(parts[4], 64); err != nil {
		return empty, false
	}
	if shadow.color[2], err = strconv.ParseFloat(parts[5], 64); err != nil {
		return empty, false
	}
	return shadow, true
}

func splitCommaRespectParens(input string) []string {
	var out []string
	depth := 0
	start := 0
	for idx, r := range input {
		switch r {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				part := strings.TrimSpace(input[start:idx])
				if part != "" {
					out = append(out, part)
				}
				start = idx + 1
			}
		}
	}
	part := strings.TrimSpace(input[start:])
	if part != "" {
		out = append(out, part)
	}
	return out
}
