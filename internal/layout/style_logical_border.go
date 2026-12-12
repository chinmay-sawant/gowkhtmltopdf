//nolint:all
package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

// Logical edge mapping follows the same conventions as the margin/padding
// handlers in style_logical_box.go: writing-mode chooses which physical
// edges the block and inline axes run along, and direction flips only the
// inline axis. Direction and writing-mode are already resolved when this
// handler runs: applyRestProps applies them first (style_cascade.go
// restShorthandProps), ahead of every border property.

func logicalBlockStartEdge(style *ResolvedStyle) string {
	switch style.WritingMode {
	case writingModeVerticalRL:
		return "right"
	case writingModeVerticalLR:
		return "left"
	default:
		return "top"
	}
}

func logicalInlineStartEdge(style *ResolvedStyle) string {
	if isVerticalWritingMode(style.WritingMode) {
		if style.Direction == cssDirectionRTL {
			return "bottom"
		}

		return "top"
	}

	if style.Direction == cssDirectionRTL {
		return "right"
	}

	return "left"
}

func logicalOppositeEdge(edge string) string {
	switch edge {
	case "top":
		return "bottom"
	case "bottom":
		return "top"
	case "left":
		return "right"
	default:
		return "left"
	}
}

func logicalRadiusCorner(style *ResolvedStyle, corner string) (*float64, *float64) {
	blockStart := logicalBlockStartEdge(style)
	inlineStart := logicalInlineStartEdge(style)

	var blockEdge, inlineEdge string

	switch corner {
	case "start-start":
		blockEdge, inlineEdge = blockStart, inlineStart
	case "start-end":
		blockEdge, inlineEdge = blockStart, logicalOppositeEdge(inlineStart)
	case "end-start":
		blockEdge, inlineEdge = logicalOppositeEdge(blockStart), inlineStart
	case "end-end":
		blockEdge, inlineEdge = logicalOppositeEdge(blockStart), logicalOppositeEdge(inlineStart)
	default:
		return nil, nil
	}

	return physicalRadiusCorner(style, blockEdge, inlineEdge)
}

// physicalRadiusCorner maps a (block edge, inline edge) pair, which is
// always one horizontal and one vertical physical edge, to the corner
// radius fields for that corner.
func physicalRadiusCorner(style *ResolvedStyle, blockEdge, inlineEdge string) (*float64, *float64) {
	switch {
	case blockEdge == "top" && inlineEdge == "left", blockEdge == "left" && inlineEdge == "top":
		return &style.BorderRadiusTopLeft, &style.BorderRadiusTopLeftY
	case blockEdge == "top" && inlineEdge == "right", blockEdge == "right" && inlineEdge == "top":
		return &style.BorderRadiusTopRight, &style.BorderRadiusTopRightY
	case blockEdge == "bottom" && inlineEdge == "left", blockEdge == "left" && inlineEdge == "bottom":
		return &style.BorderRadiusBottomLeft, &style.BorderRadiusBottomLeftY
	case blockEdge == "bottom" && inlineEdge == "right", blockEdge == "right" && inlineEdge == "bottom":
		return &style.BorderRadiusBottomRight, &style.BorderRadiusBottomRightY
	default:
		return nil, nil
	}
}

// applyLogicalRadiusLonghand handles CSS logical corner radii and logical side radii.
func applyLogicalRadiusLonghand(style *ResolvedStyle, prop, value string, fsize float64) bool {
	switch prop {
	case "border-start-start-radius":
		dx, dy := logicalRadiusCorner(style, "start-start")
		if dx != nil {
			setCornerRadius(style, dx, dy, value, fsize)
		}
	case "border-start-end-radius":
		dx, dy := logicalRadiusCorner(style, "start-end")
		if dx != nil {
			setCornerRadius(style, dx, dy, value, fsize)
		}
	case "border-end-start-radius":
		dx, dy := logicalRadiusCorner(style, "end-start")
		if dx != nil {
			setCornerRadius(style, dx, dy, value, fsize)
		}
	case "border-end-end-radius":
		dx, dy := logicalRadiusCorner(style, "end-end")
		if dx != nil {
			setCornerRadius(style, dx, dy, value, fsize)
		}
	case "border-block-start-radius":
		d1x, d1y := logicalRadiusCorner(style, "start-start")
		d2x, d2y := logicalRadiusCorner(style, "start-end")
		if d1x != nil && d2x != nil {
			setCornerRadius(style, d1x, d1y, value, fsize)
			setCornerRadius(style, d2x, d2y, value, fsize)
		}
	case "border-block-end-radius":
		d1x, d1y := logicalRadiusCorner(style, "end-start")
		d2x, d2y := logicalRadiusCorner(style, "end-end")
		if d1x != nil && d2x != nil {
			setCornerRadius(style, d1x, d1y, value, fsize)
			setCornerRadius(style, d2x, d2y, value, fsize)
		}
	case "border-inline-start-radius":
		d1x, d1y := logicalRadiusCorner(style, "start-start")
		d2x, d2y := logicalRadiusCorner(style, "end-start")
		if d1x != nil && d2x != nil {
			setCornerRadius(style, d1x, d1y, value, fsize)
			setCornerRadius(style, d2x, d2y, value, fsize)
		}
	case "border-inline-end-radius":
		d1x, d1y := logicalRadiusCorner(style, "start-end")
		d2x, d2y := logicalRadiusCorner(style, "end-end")
		if d1x != nil && d2x != nil {
			setCornerRadius(style, d1x, d1y, value, fsize)
			setCornerRadius(style, d2x, d2y, value, fsize)
		}
	default:
		return false
	}

	return true
}

// logicalBorderSidePtr returns the physical border field for a logical
// side ("block-start", "block-end", "inline-start", or "inline-end").
func logicalBorderSidePtr(style *ResolvedStyle, side string) *border {
	var edge string

	switch side {
	case "block-start":
		edge = logicalBlockStartEdge(style)
	case "block-end":
		edge = logicalOppositeEdge(logicalBlockStartEdge(style))
	case "inline-start":
		edge = logicalInlineStartEdge(style)
	case "inline-end":
		edge = logicalOppositeEdge(logicalInlineStartEdge(style))
	default:
		return nil
	}

	switch edge {
	case "top":
		return &style.BorderTop
	case "right":
		return &style.BorderRight
	case "bottom":
		return &style.BorderBottom
	default:
		return &style.BorderLeft
	}
}

func validLogicalBorderWidthToken(token string) bool {
	switch token {
	case thinKeyword, mediumKeyword, thickKeyword:
		return true
	}

	length, _, ok := css.ParseLength(token)

	return ok && length >= 0
}

func validLogicalBorderStyleToken(token string) bool {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case solidKeyword, borderStyleDashed, borderStyleDotted, cssDisplayNone, overflowHidden,
		"double", "groove", "ridge", "inset", outsetKeyword:
		return true
	default:
		return false
	}
}

// logicalBorderPairTokens splits a 1- or 2-token logical pair value. More
// tokens (or none) report false so the caller leaves every side alone.
func logicalBorderPairTokens(value string) (string, string, bool) {
	var tok [4]string

	count := splitSpaceTokens(value, tok[:])
	if count == 0 || count > 2 {
		return "", "", false
	}

	if count == 1 {
		return tok[0], tok[0], true
	}

	return tok[0], tok[1], true
}

func setLogicalBorderWidth(side *border, token string, fsize float64) {
	side.Width = borderWidth(token, fsize)
	side.PaintWidth = borderPaintWidth(token, fsize)
}

// validLogicalBorderShorthand reports whether every token of a border
// shorthand classifies as a style, width, or color. parseBorder alone is
// lenient (an unknown token paints a 1pt solid black edge), so the
// logical handler validates first and leaves the side untouched on junk.
func validLogicalBorderShorthand(style *ResolvedStyle, value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}

	if strings.EqualFold(trimmed, cssDisplayNone) || trimmed == "0" {
		return true
	}

	for start := 0; ; {
		token, next, ok := nextSpaceToken(trimmed, start)
		if !ok {
			return true
		}

		if _, parsed := parseOutlineStyle(token); parsed {
			// solid/dashed/dotted/none
		} else if strings.EqualFold(token, overflowHidden) {
			// hidden style keyword
		} else if validLogicalBorderWidthToken(token) {
			// width token
		} else if _, parsed := parseUsedColor(token, style.Color); !parsed {
			return false
		}

		start = next
	}
}

// applyLogicalBorderProps handles the logical border edges, their
// width/style/color longhands, and the border-block/border-inline
// shorthands at resolved-style time, when direction and writing-mode are
// known. Pair longhands (border-block-width and kin) take one value for
// both sides or two values in start/end order.
//
// Wiring (integrator, shared files): style_cascade.go expandLogicalBorder
// must stop freezing these to horizontal-ltr physical properties, and
// style_properties.go applyBorderGroup must route them here instead of
// returning false. Until then the cascade expansion wins and this handler
// is unreachable from the public pipeline.
func applyLogicalBorderProps(style *ResolvedStyle, prop, value string, fsize float64) bool {
	switch prop {
	case cssPropBorderBlock, cssPropBorderBlockStart, cssPropBorderBlockEnd,
		cssPropBorderInline, cssPropBorderInlineStart, cssPropBorderInlineEnd:
		if !validLogicalBorderShorthand(style, value) {
			return true
		}

		switch prop {
		case cssPropBorderBlock:
			setBorderSide(style, logicalBorderSidePtr(style, "block-start"), value, fsize)
			setBorderSide(style, logicalBorderSidePtr(style, "block-end"), value, fsize)
		case cssPropBorderBlockStart:
			setBorderSide(style, logicalBorderSidePtr(style, "block-start"), value, fsize)
		case cssPropBorderBlockEnd:
			setBorderSide(style, logicalBorderSidePtr(style, "block-end"), value, fsize)
		case cssPropBorderInline:
			setBorderSide(style, logicalBorderSidePtr(style, "inline-start"), value, fsize)
			setBorderSide(style, logicalBorderSidePtr(style, "inline-end"), value, fsize)
		case cssPropBorderInlineStart:
			setBorderSide(style, logicalBorderSidePtr(style, "inline-start"), value, fsize)
		case cssPropBorderInlineEnd:
			setBorderSide(style, logicalBorderSidePtr(style, "inline-end"), value, fsize)
		}

		return true
	case cssPropBorderBlockWidth, cssPropBorderBlockStartWidth, cssPropBorderBlockEndWidth,
		cssPropBorderInlineWidth, cssPropBorderInlineStartWidth, cssPropBorderInlineEndWidth:
		return applyLogicalBorderWidth(style, prop, value, fsize)
	case cssPropBorderBlockStyle, cssPropBorderBlockStartStyle, cssPropBorderBlockEndStyle,
		cssPropBorderInlineStyle, cssPropBorderInlineStartStyle, cssPropBorderInlineEndStyle:
		return applyLogicalBorderStyle(style, prop, value)
	case cssPropBorderBlockColor, cssPropBorderBlockStartColor, cssPropBorderBlockEndColor,
		cssPropBorderInlineColor, cssPropBorderInlineStartColor, cssPropBorderInlineEndColor:
		return applyLogicalBorderColor(style, prop, value)
	default:
		return false
	}
}

// logicalBorderPairSides returns the start and end side pointers for a
// pair property, or the single side twice handled by the caller. pair
// reports whether prop is the two-side form.
func logicalBorderWidthSides(style *ResolvedStyle, prop string) (start, end *border, pair, handled bool) {
	switch prop {
	case cssPropBorderBlockWidth:
		return logicalBorderSidePtr(style, "block-start"), logicalBorderSidePtr(style, "block-end"), true, true
	case cssPropBorderBlockStartWidth:
		return logicalBorderSidePtr(style, "block-start"), nil, false, true
	case cssPropBorderBlockEndWidth:
		return logicalBorderSidePtr(style, "block-end"), nil, false, true
	case cssPropBorderInlineWidth:
		return logicalBorderSidePtr(style, "inline-start"), logicalBorderSidePtr(style, "inline-end"), true, true
	case cssPropBorderInlineStartWidth:
		return logicalBorderSidePtr(style, "inline-start"), nil, false, true
	case cssPropBorderInlineEndWidth:
		return logicalBorderSidePtr(style, "inline-end"), nil, false, true
	default:
		return nil, nil, false, false
	}
}

func applyLogicalBorderWidth(style *ResolvedStyle, prop, value string, fsize float64) bool {
	startSide, endSide, pair, handled := logicalBorderWidthSides(style, prop)
	if !handled {
		return false
	}

	if pair {
		startTok, endTok, ok := logicalBorderPairTokens(value)
		if !ok || !validLogicalBorderWidthToken(startTok) || !validLogicalBorderWidthToken(endTok) {
			return true
		}

		setLogicalBorderWidth(startSide, startTok, fsize)
		setLogicalBorderWidth(endSide, endTok, fsize)

		return true
	}

	token := strings.TrimSpace(value)
	if !validLogicalBorderWidthToken(token) {
		return true
	}

	setLogicalBorderWidth(startSide, token, fsize)

	return true
}

func applyLogicalBorderStyle(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case cssPropBorderBlockStyle:
		startTok, endTok, ok := logicalBorderPairTokens(value)
		if !ok || !validLogicalBorderStyleToken(startTok) || !validLogicalBorderStyleToken(endTok) {
			return true
		}

		setBorderStyleSide(logicalBorderSidePtr(style, "block-start"), startTok)
		setBorderStyleSide(logicalBorderSidePtr(style, "block-end"), endTok)
	case cssPropBorderBlockStartStyle:
		if validLogicalBorderStyleToken(value) {
			setBorderStyleSide(logicalBorderSidePtr(style, "block-start"), value)
		}
	case cssPropBorderBlockEndStyle:
		if validLogicalBorderStyleToken(value) {
			setBorderStyleSide(logicalBorderSidePtr(style, "block-end"), value)
		}
	case cssPropBorderInlineStyle:
		startTok, endTok, ok := logicalBorderPairTokens(value)
		if !ok || !validLogicalBorderStyleToken(startTok) || !validLogicalBorderStyleToken(endTok) {
			return true
		}

		setBorderStyleSide(logicalBorderSidePtr(style, "inline-start"), startTok)
		setBorderStyleSide(logicalBorderSidePtr(style, "inline-end"), endTok)
	case cssPropBorderInlineStartStyle:
		if validLogicalBorderStyleToken(value) {
			setBorderStyleSide(logicalBorderSidePtr(style, "inline-start"), value)
		}
	case cssPropBorderInlineEndStyle:
		if validLogicalBorderStyleToken(value) {
			setBorderStyleSide(logicalBorderSidePtr(style, "inline-end"), value)
		}
	default:
		return false
	}

	return true
}

func applyLogicalBorderPairColor(style *ResolvedStyle, startKind, endKind, value string) bool {
	startTok, endTok, ok := logicalBorderPairTokens(value)
	if !ok {
		return true
	}

	if _, _, parsed := parseUsedColorAlpha(startTok, style.Color); !parsed {
		return true
	}

	if _, _, parsed := parseUsedColorAlpha(endTok, style.Color); !parsed {
		return true
	}

	setBorderColor(logicalBorderSidePtr(style, startKind), startTok, style.Color)
	setBorderColor(logicalBorderSidePtr(style, endKind), endTok, style.Color)

	return true
}

func applyLogicalBorderOneColor(style *ResolvedStyle, kind, value string) bool {
	token := strings.TrimSpace(value)
	if _, _, parsed := parseUsedColorAlpha(token, style.Color); parsed {
		setBorderColor(logicalBorderSidePtr(style, kind), token, style.Color)
	}

	return true
}

// validBorderCascadeValue rejects malformed border, radius and
// outline declarations before the cascade picks a winner. It covers
// physical and logical names. var() and CSS-wide keywords pass.
func validBorderCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.TrimSpace(value)
	if val == "" {
		return false
	}

	lower := strings.ToLower(val)

	switch {
	case isBorderWidthProp(prop):
		return validBorderWidthTokens(val, borderTokenLimit(prop))
	case isBorderStyleProp(prop):
		return validBorderStyleTokens(val, borderTokenLimit(prop))
	case isBorderColorProp(prop):
		return validBorderColorTokens(value, borderTokenLimit(prop))
	case prop == borderProperty || prop == "border-top" || prop == "border-right" ||
		prop == "border-bottom" || prop == "border-left" ||
		strings.HasPrefix(prop, "border-block") || strings.HasPrefix(prop, "border-inline"):
		if isBorderPairProp(prop) || prop == cssPropBorderBlock || prop == cssPropBorderInline {
			return validBorderPairShorthand(val)
		}

		var scratch ResolvedStyle

		return validLogicalBorderShorthand(&scratch, val)
	case isBorderRadiusProp(prop):
		return validBorderRadiusTokens(val, prop)
	case prop == "outline":
		return validOutlineShorthandValue(val)
	case prop == "outline-width":
		_, ok := parseOutlineWidth(val, 16)

		return ok
	case prop == "outline-style":
		_, ok := parseOutlineStyle(lower)

		return ok
	case prop == "outline-color":
		_, ok := parseUsedColor(value, [3]float64{})

		return ok
	case prop == "outline-offset":
		_, ok := plainLength(val, 16, 0)

		return ok
	default:
		return true
	}
}

func isBorderPairProp(prop string) bool {
	switch prop {
	case cssPropBorderBlockWidth, cssPropBorderBlockStyle, cssPropBorderBlockColor,
		cssPropBorderInlineWidth, cssPropBorderInlineStyle, cssPropBorderInlineColor:
		return true
	default:
		return false
	}
}

// borderTokenLimit is the token count a border width/style/color
// property accepts: 4 for the physical shorthands, 2 for logical
// pairs, 1 for single sides.
func borderTokenLimit(prop string) int {
	switch prop {
	case borderWidthKeyword, borderStyleKeyword, borderColorKeyword:
		return 4
	}

	if isBorderPairProp(prop) {
		return 2
	}

	return 1
}

func isBorderWidthProp(prop string) bool {
	switch prop {
	case borderWidthKeyword, "border-top-width", "border-right-width",
		"border-bottom-width", "border-left-width",
		cssPropBorderBlockWidth, cssPropBorderBlockStartWidth, cssPropBorderBlockEndWidth,
		cssPropBorderInlineWidth, cssPropBorderInlineStartWidth, cssPropBorderInlineEndWidth:
		return true
	default:
		return false
	}
}

func isBorderStyleProp(prop string) bool {
	switch prop {
	case borderStyleKeyword, "border-top-style", "border-right-style",
		"border-bottom-style", "border-left-style",
		cssPropBorderBlockStyle, cssPropBorderBlockStartStyle, cssPropBorderBlockEndStyle,
		cssPropBorderInlineStyle, cssPropBorderInlineStartStyle, cssPropBorderInlineEndStyle:
		return true
	default:
		return false
	}
}

func isBorderColorProp(prop string) bool {
	switch prop {
	case borderColorKeyword, "border-top-color", "border-right-color",
		"border-bottom-color", "border-left-color",
		cssPropBorderBlockColor, cssPropBorderBlockStartColor, cssPropBorderBlockEndColor,
		cssPropBorderInlineColor, cssPropBorderInlineStartColor, cssPropBorderInlineEndColor:
		return true
	default:
		return false
	}
}

func isBorderRadiusProp(prop string) bool {
	switch prop {
	case "border-radius", "border-top-left-radius", "border-top-right-radius",
		"border-bottom-right-radius", "border-bottom-left-radius",
		"border-left-radius", "border-right-radius",
		"border-top-radius", "border-bottom-radius",
		"border-block-start-radius", "border-block-end-radius",
		"border-inline-start-radius", "border-inline-end-radius",
		"border-start-start-radius", "border-start-end-radius",
		"border-end-start-radius", "border-end-end-radius":
		return true
	default:
		return false
	}
}

func validBorderWidthTokens(val string, maxTokens int) bool {
	tokens := strings.Fields(val)

	if len(tokens) == 0 || len(tokens) > maxTokens {
		return false
	}

	for _, tok := range tokens {
		if !validLogicalBorderWidthToken(tok) {
			return false
		}
	}

	return true
}

func validBorderStyleTokens(val string, maxTokens int) bool {
	tokens := strings.Fields(strings.ToLower(val))

	if len(tokens) == 0 || len(tokens) > maxTokens {
		return false
	}

	for _, tok := range tokens {
		if !validLogicalBorderStyleToken(tok) {
			return false
		}
	}

	return true
}

func validBorderColorTokens(val string, maxTokens int) bool {
	// Functional colors (hsl, rgb, hsla) carry internal whitespace, so
	// tokenize with the paren-aware splitter the border handlers use
	// downstream. strings.Fields would count one spaced hsl() value as
	// three tokens and reject it at the cascade gate.
	var tokens [4]string

	count := splitSpaceTokens(val, tokens[:])

	if count == 0 || count > maxTokens || count > len(tokens) {
		return false
	}

	for idx := range count {
		if _, ok := parseUsedColor(tokens[idx], [3]float64{}); !ok {
			return false
		}
	}

	return true
}

// validBorderPairShorthand accepts a two-token border pair shorthand
// (start value then end value) where each half is none, 0, or a valid
// single border shorthand.
func validBorderPairShorthand(val string) bool {
	var buf [4]string

	count := splitSpaceTokens(val, buf[:])
	if count == 0 || count > 8 {
		return false
	}

	// Single-side and pair shorthands both validate token by token via
	// the scratch-style shorthand classifier; pair halves are validated
	// by checking every token classifies.
	var scratch ResolvedStyle

	return validLogicalBorderShorthand(&scratch, val)
}

func validBorderRadiusTokens(val, prop string) bool {
	parts := strings.Split(val, "/")
	if len(parts) > 2 {
		return false
	}

	for _, part := range parts {
		tokens := strings.Fields(part)
		maxTokens := 2
		if prop == "border-radius" {
			maxTokens = 4
		}

		if len(tokens) == 0 || len(tokens) > maxTokens {
			return false
		}

		for _, tok := range tokens {
			length, _, ok := css.ParseLength(tok)
			if !ok || length < 0 {
				return false
			}
		}
	}

	return true
}

func validOutlineShorthandValue(val string) bool {
	var scratch ResolvedStyle

	return validLogicalBorderShorthand(&scratch, val)
}

func applyLogicalBorderColor(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case cssPropBorderBlockColor:
		return applyLogicalBorderPairColor(style, "block-start", "block-end", value)
	case cssPropBorderBlockStartColor:
		return applyLogicalBorderOneColor(style, "block-start", value)
	case cssPropBorderBlockEndColor:
		return applyLogicalBorderOneColor(style, "block-end", value)
	case cssPropBorderInlineColor:
		return applyLogicalBorderPairColor(style, "inline-start", "inline-end", value)
	case cssPropBorderInlineStartColor:
		return applyLogicalBorderOneColor(style, "inline-start", value)
	case cssPropBorderInlineEndColor:
		return applyLogicalBorderOneColor(style, "inline-end", value)
	default:
		return false
	}
}
