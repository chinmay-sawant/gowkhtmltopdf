// SVG stroke presentation and Fill/Stroke 3 draft longhands (phase 101.2).
// The core longhands write the existing ResolvedStyle Stroke fields. The
// draft longhands have no field yet, so they store normalized text in
// CustomProps under "__stroke_" keys (the text-emphasis / block-ellipsis
// precedent: CustomProps is interned and inherited, cloned on write).
// Ported grammars from Blinkless internal/layout/declared_svgpaint.go
// (normalizeSvgPaintDeclared) and its consumer mapping in
// internal/layout/svg_paint_ext.go (writeSVGPaintExtShaping). Invalid
// values never write, so an earlier valid winner stays.
package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const (
	svgLineJoinInnerKeyword = "inner"
	svgTextCompressKeyword  = "compress"
)

// CustomProps keys for the draft stroke longhands with no ResolvedStyle
// field. Internal keys never collide with author custom properties (--*).
const (
	svgStrokeAlignKey      = "__stroke_align"
	svgStrokeAlignmentKey  = "__stroke_alignment"
	svgStrokeBreakKey      = "__stroke_break"
	svgStrokeDashCornerKey = "__stroke_dash_corner"
	svgStrokeDashJustKey   = "__stroke_dash_justify"
	svgStrokeDashAdjustKey = "__stroke_dashadjust"
	svgStrokeDashCorn2Key  = "__stroke_dashcorner"
	svgStrokeImageKey      = "__stroke_image"
	svgStrokeOriginKey     = "__stroke_origin"
	svgStrokePositionKey   = "__stroke_position"
	svgStrokeRepeatKey     = "__stroke_repeat"
	svgStrokeSizeKey       = "__stroke_size"
)

// applySVGStrokeProps owns every stroke declaration. Registered on
// styleGroups ahead of the color group so its strict grammar replaces the
// older loose arms in applySVGPresentationProps / applyLeftoversProps.
// A malformed value leaves the stored field untouched.
//
//nolint:cyclop // applySVGStrokeProps keeps its decision branches together
func applySVGStrokeProps(
	style *ResolvedStyle, prop, value string, fsize float64, _ *styleContext,
	_ *ResolvedStyle, _ bool,
) bool {
	switch prop {
	case strokeProperty:
		applySVGStrokePaint(style, value)
	case strokeColorProperty:
		applySVGStrokeColor(style, value)
	case "stroke-width":
		if width, ok := svgStrokeWidthLength(value, fsize); ok {
			style.StrokeWidth = width
			style.StrokeWidthSet = true
		}
	case strokeOpacityProperty:
		if opacity, ok := parseOpacityValue(value); ok {
			style.StrokeOpacity = opacity
		}
	case "stroke-dasharray":
		if dashes, ok := parseSVGStrokeDashArray(value, fsize); ok {
			style.StrokeDashArray = dashes
		}
	case "stroke-dashoffset":
		if offset, ok := plainLength(value, fsize, 0); ok {
			style.StrokeDashOffset = offset
		}
	case "stroke-linecap":
		if capName := strings.ToLower(strings.TrimSpace(value)); svgStrokeLineCap(capName) {
			style.StrokeLineCap = capName
		}
	case "stroke-linejoin":
		if join := strings.ToLower(strings.TrimSpace(value)); svgStrokeLineJoin(join) {
			style.StrokeLineJoin = join
		}
	case "stroke-miterlimit":
		if limit, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil && limit >= 1 {
			style.StrokeMiterLimit = limit
		}
	case strokeAlignProperty, strokeAlignmentProperty, strokeBreakProperty, strokeDashCornerProperty,
		strokeDashJustifyProperty, strokeDashadjustProperty, strokeDashcornerProperty, strokeImageProperty,
		strokeOriginProperty, strokePositionProperty, strokeRepeatProperty, strokeSizeProperty:
		applySVGStrokeDraft(style, prop, value)
	default:
		return false
	}

	return true
}

// applySVGStrokePaint stores the stroke paint. "none" mirrors the fill
// precedent: zero color with zero opacity marks no paint.
func applySVGStrokePaint(style *ResolvedStyle, value string) {
	if strings.EqualFold(strings.TrimSpace(value), cssDisplayNone) {
		style.Stroke = [3]float64{}
		style.StrokeSet = true
		style.StrokeColorOnly = false
		style.StrokeOpacity = 0

		return
	}

	if color, ok := parseUsedColor(value, style.Color); ok {
		style.Stroke = color
		style.StrokeSet = true
		style.StrokeColorOnly = false
	}
}

// applySVGStrokeColor stores the first color of the stroke-color list, the
// layer the rasterizer paints (upstream svg_paint_ext.go). A list with any
// bad item keeps the earlier value.
func applySVGStrokeColor(style *ResolvedStyle, value string) {
	items, ok := normalizeSVGStrokeColorList(value)
	if !ok || len(items) == 0 {
		return
	}

	if color, parsed := parseUsedColor(items[0], style.Color); parsed {
		style.Stroke = color
		style.StrokeSet = true
		style.StrokeColorOnly = true
	}
}

// applySVGStrokeDraft validates one draft longhand and stores its canonical
// text. A bad value leaves the earlier stored text untouched.
func applySVGStrokeDraft(style *ResolvedStyle, prop, value string) {
	normalized, ok := normalizeSVGStrokeDraft(prop, value)
	if !ok {
		return
	}

	setSVGStrokeDraft(style, svgStrokeDraftKey(prop), normalized)
}

//nolint:cyclop // svgStrokeDraftKey keeps its decision branches together
func svgStrokeDraftKey(prop string) string {
	switch prop {
	case strokeAlignProperty:
		return svgStrokeAlignKey
	case strokeAlignmentProperty:
		return svgStrokeAlignmentKey
	case strokeBreakProperty:
		return svgStrokeBreakKey
	case strokeDashCornerProperty:
		return svgStrokeDashCornerKey
	case strokeDashJustifyProperty:
		return svgStrokeDashJustKey
	case strokeDashadjustProperty:
		return svgStrokeDashAdjustKey
	case strokeDashcornerProperty:
		return svgStrokeDashCorn2Key
	case strokeImageProperty:
		return svgStrokeImageKey
	case strokeOriginProperty:
		return svgStrokeOriginKey
	case strokePositionProperty:
		return svgStrokePositionKey
	case strokeRepeatProperty:
		return svgStrokeRepeatKey
	case strokeSizeProperty:
		return svgStrokeSizeKey
	}

	return ""
}

// setSVGStrokeDraft clones CustomProps before writing so a shared parent
// map is never mutated.
func setSVGStrokeDraft(style *ResolvedStyle, key, normalized string) {
	if key == "" {
		return
	}

	props := make(map[string]string, len(style.CustomProps)+1)
	for existingKey, existingValue := range style.CustomProps {
		props[existingKey] = existingValue
	}

	props[key] = normalized
	style.CustomProps = props
}

// svgStrokeDraftValue reads one stored draft longhand, or "".
func svgStrokeDraftValue(style *ResolvedStyle, key string) string {
	if style == nil || style.CustomProps == nil {
		return ""
	}

	return style.CustomProps[key]
}

// svgStrokeAlignmentValue maps stroke-align/stroke-alignment onto the
// consumer spelling "inner" or "outer" ("" for center), mirroring upstream
// writeSVGPaintExtShaping. stroke-align wins over stroke-alignment.
func svgStrokeAlignmentValue(style *ResolvedStyle) string {
	switch svgStrokeDraftValue(style, svgStrokeAlignKey) {
	case "inset":
		return svgLineJoinInnerKeyword
	case outsetKeyword:
		return "outer"
	case "center":
		return ""
	}

	switch svgStrokeDraftValue(style, svgStrokeAlignmentKey) {
	case svgLineJoinInnerKeyword, "outer":
		return svgStrokeDraftValue(style, svgStrokeAlignmentKey)
	}

	return ""
}

// svgStrokeDashJustifyValue returns the effective dash fitting text:
// stroke-dash-justify first, then the stroke-dashadjust alias. Reserved
// "none" on the primary spelling blocks the alias, matching upstream
// firstNonEmpty plus its none-skipping writer (svg_paint_ext.go).
func svgStrokeDashJustifyValue(style *ResolvedStyle) string {
	if value := svgStrokeDraftValue(style, svgStrokeDashJustKey); value != "" {
		return value
	}

	if value := svgStrokeDraftValue(style, svgStrokeDashAdjustKey); value != cssDisplayNone {
		return value
	}

	return ""
}

// svgStrokeDashCornerValue returns the effective dash corner length text:
// stroke-dash-corner first, then the stroke-dashcorner alias. Reserved
// "none" on the primary spelling blocks the alias, matching upstream
// firstNonEmpty plus its none-skipping writer (svg_paint_ext.go).
func svgStrokeDashCornerValue(style *ResolvedStyle) string {
	if value := svgStrokeDraftValue(style, svgStrokeDashCornerKey); value != "" {
		return value
	}

	if value := svgStrokeDraftValue(style, svgStrokeDashCorn2Key); value != cssDisplayNone {
		return value
	}

	return ""
}

// svgStrokeFirstLayer returns the first item of a stored comma list.
func svgStrokeFirstLayer(text string) string {
	parts := splitCommaLayers(text)
	if len(parts) == 0 {
		return ""
	}

	return strings.TrimSpace(parts[0])
}

// svgStrokeImageAttr maps the first stroke-image layer onto a stroke
// attribute value the rasterizer reads, or "" when it has no equivalent.
// Only a same-document url(#id), none, or a color maps; other urls drop.
func svgStrokeImageAttr(style *ResolvedStyle) string {
	item := svgStrokeFirstLayer(svgStrokeDraftValue(style, svgStrokeImageKey))

	switch {
	case item == "" || strings.HasPrefix(item, "context-") ||
		strings.HasPrefix(item, "url(") && !strings.HasPrefix(item, "url(#"):
		return ""
	case item == cssDisplayNone || strings.HasPrefix(item, "url(#"):
		return item
	}

	if color, ok := parseUsedColor(item, [3]float64{}); ok {
		return cssColorHex(color)
	}

	return ""
}

// svgStrokeDashArrayAttr formats the dash list for a stroke-dasharray
// attribute, or "" when no dash list is stored.
func svgStrokeDashArrayAttr(style *ResolvedStyle) string {
	if style == nil || len(style.StrokeDashArray) == 0 {
		return ""
	}

	var builder strings.Builder

	for idx, dash := range style.StrokeDashArray {
		if idx > 0 {
			builder.WriteByte(' ')
		}

		builder.WriteString(strconv.FormatFloat(dash, 'g', -1, 64))
	}

	return builder.String()
}

// --- cascade gate ---------------------------------------------------------

// validSVGStrokeCascadeValue rejects malformed stroke declarations before
// they displace an earlier winner. Wire it into validCascadeValue beside
// the other per-family gates.
//
//nolint:cyclop // validSVGStrokeCascadeValue keeps its decision branches together
func validSVGStrokeCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.TrimSpace(value)
	if val == "" {
		return false
	}

	switch prop {
	case strokeProperty:
		return strings.EqualFold(val, cssDisplayNone) || svgStrokeColorOK(val)
	case strokeColorProperty:
		_, ok := normalizeSVGStrokeColorList(val)

		return ok
	case "stroke-width":
		return validSVGStrokeWidthValue(val)
	case strokeOpacityProperty:
		_, ok := parseOpacityValue(val)

		return ok
	case "stroke-dasharray":
		return validSVGStrokeDashArrayValue(val)
	case "stroke-dashoffset":
		_, _, ok := css.ParseLength(val)

		return ok
	case "stroke-linecap":
		return svgStrokeLineCap(strings.ToLower(val))
	case "stroke-linejoin":
		return svgStrokeLineJoin(strings.ToLower(val))
	case "stroke-miterlimit":
		limit, err := strconv.ParseFloat(val, 64)

		return err == nil && limit >= 1
	case strokeAlignProperty, strokeAlignmentProperty, strokeBreakProperty, strokeDashCornerProperty,
		strokeDashJustifyProperty, strokeDashadjustProperty, strokeDashcornerProperty, strokeImageProperty,
		strokeOriginProperty, strokePositionProperty, strokeRepeatProperty, strokeSizeProperty:
		_, ok := normalizeSVGStrokeDraft(prop, val)

		return ok
	default:
		return true
	}
}

func svgStrokeColorOK(value string) bool {
	_, ok := parseUsedColor(value, [3]float64{})

	return ok
}

func svgStrokeLineCap(value string) bool {
	switch value {
	case "butt", cornerShapeKeywordRound, "square":
		return true
	}

	return false
}

func svgStrokeLineJoin(value string) bool {
	switch value {
	case "miter", cornerShapeKeywordRound, "bevel":
		return true
	}

	return false
}

// svgStrokeWidthLength resolves a stroke-width length. Percentages are not
// part of the grammar. Negative widths drop.
func svgStrokeWidthLength(value string, fsize float64) (float64, bool) {
	if _, unit, ok := css.ParseLength(strings.TrimSpace(value)); !ok || unit == "%" {
		return 0, false
	}

	width, ok := plainLength(value, fsize, 0)

	return width, ok && width >= 0
}

func validSVGStrokeWidthValue(value string) bool {
	number, unit, ok := css.ParseLength(value)
	if !ok || unit == "%" || number < 0 {
		return false
	}

	return true
}

// svgStrokeDashTokens splits a dash list on commas and whitespace.
func svgStrokeDashTokens(value string) []string {
	return strings.Fields(strings.ReplaceAll(value, ",", " "))
}

// validSVGStrokeDashArrayValue accepts none or a non-empty list of
// non-negative lengths and numbers.
func validSVGStrokeDashArrayValue(value string) bool {
	val := strings.TrimSpace(value)
	if strings.EqualFold(val, cssDisplayNone) {
		return true
	}

	tokens := svgStrokeDashTokens(val)
	if len(tokens) == 0 {
		return false
	}

	for _, token := range tokens {
		number, unit, ok := css.ParseLength(token)
		if !ok || unit == "%" || number < 0 {
			return false
		}
	}

	return true
}

// parseSVGStrokeDashArray parses the whole list or reports false so the
// caller keeps the earlier list. "none" clears the list. Unlike the older
// applyStrokeDashArray it never appends onto the previous value.
func parseSVGStrokeDashArray(value string, fsize float64) ([]float64, bool) {
	val := strings.TrimSpace(value)
	if strings.EqualFold(val, cssDisplayNone) {
		return nil, true
	}

	tokens := svgStrokeDashTokens(val)
	if len(tokens) == 0 {
		return nil, false
	}

	dashes := make([]float64, 0, len(tokens))

	for _, token := range tokens {
		if _, unit, ok := css.ParseLength(token); !ok || unit == "%" {
			return nil, false
		}

		length, ok := plainLength(token, fsize, 0)
		if !ok || length < 0 {
			return nil, false
		}

		dashes = append(dashes, length)
	}

	return dashes, true
}

// --- draft grammars (upstream normalizeSvgPaintDeclared ports) ------------

//nolint:cyclop // normalizeSVGStrokeDraft keeps its decision branches together
func normalizeSVGStrokeDraft(prop, value string) (string, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", false
	}

	switch prop {
	case strokeBreakProperty:
		return svgStrokeOneKeyword(text, []string{"bounding-box", "slice", "clone"})
	case strokeAlignProperty:
		return svgStrokeOneKeyword(text, []string{"center", "inset", outsetKeyword})
	case strokeAlignmentProperty:
		return svgStrokeOneKeyword(text, []string{"center", svgLineJoinInnerKeyword, "outer"})
	case strokeDashCornerProperty, strokeDashcornerProperty:
		return normalizeSVGStrokeDashCorner(text)
	case strokeDashJustifyProperty:
		return normalizeSVGStrokeDashJustify(text)
	case strokeDashadjustProperty:
		return normalizeSVGStrokeDashAdjust(text)
	case strokeImageProperty:
		return normalizeSVGStrokePaintList(text, normalizeSVGStrokeLayer)
	case strokeOriginProperty:
		return svgStrokeOneKeyword(text, []string{
			matchParentKeyword, "fill-box", "stroke-box", "content-box", "padding-box", "border-box",
		})
	case strokePositionProperty:
		return normalizeSVGStrokePaintList(text, normalizeSVGStrokePosition)
	case strokeRepeatProperty:
		return normalizeSVGStrokePaintList(text, normalizeSVGStrokeRepeat)
	case strokeSizeProperty:
		return normalizeSVGStrokePaintList(text, normalizeSVGStrokeSize)
	}

	return "", false
}

func svgStrokeOneKeyword(text string, set []string) (string, bool) {
	lower := strings.ToLower(text)
	for _, keyword := range set {
		if lower == keyword {
			return keyword, true
		}
	}

	return "", false
}

// normalizeSVGStrokeColorList validates a comma list of colors. An empty
// item invalidates the whole list.
func normalizeSVGStrokeColorList(text string) ([]string, bool) {
	parts := splitCommaLayers(strings.TrimSpace(text))
	if len(parts) == 0 {
		return nil, false
	}

	items := make([]string, 0, len(parts))

	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" || !svgStrokeColorOK(item) {
			return nil, false
		}

		items = append(items, item)
	}

	return items, true
}

// normalizeSVGStrokePaintList validates a comma list item by item.
func normalizeSVGStrokePaintList(text string, item func(string) (string, bool)) (string, bool) {
	parts := splitCommaLayers(text)
	if len(parts) == 0 {
		return "", false
	}

	normalized := make([]string, 0, len(parts))

	for _, part := range parts {
		value, ok := item(strings.TrimSpace(part))
		if !ok || value == "" {
			return "", false
		}

		normalized = append(normalized, value)
	}

	return strings.Join(normalized, ", "), true
}

// normalizeSVGStrokeLayer accepts one <paint>: none, context-fill,
// context-stroke, a CSS gradient, a color, or url(...) with an optional
// none or color fallback.
func normalizeSVGStrokeLayer(text string) (string, bool) {
	lower := strings.ToLower(text)
	switch lower {
	case cssDisplayNone, "context-fill", "context-stroke":
		return lower, true
	}

	if isGradientFunc(text) {
		return text, true
	}

	if strings.HasPrefix(lower, "url(") {
		end := strings.Index(text, ")")
		if end < 0 {
			return "", false
		}

		rest := strings.TrimSpace(text[end+1:])
		if rest == "" {
			return text, true
		}

		if fallback, ok := normalizeSVGStrokeLayer(rest); ok &&
			!strings.HasPrefix(fallback, "url(") && !isGradientFunc(fallback) {
			return strings.TrimSpace(text[:end+1]) + " " + fallback, true
		}

		return "", false
	}

	if svgStrokeColorOK(text) {
		return strings.ToLower(text), true
	}

	return "", false
}

// svgStrokeLengthPercentToken reports whether token is a length or a
// percentage. A bare 0 counts as a length.
func svgStrokeLengthPercentToken(token string) bool {
	number, unit, ok := css.ParseLength(token)
	if !ok {
		return false
	}

	if unit == "" {
		return number == 0
	}

	return true
}

func normalizeSVGStrokePosition(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 0 || len(fields) > 4 {
		return "", false
	}

	for _, token := range fields {
		switch token {
		case "left", "right", "top", "bottom", "center":
			continue
		}

		if !svgStrokeLengthPercentToken(token) {
			return "", false
		}
	}

	return strings.Join(fields, " "), true
}

func normalizeSVGStrokeRepeat(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	switch len(fields) {
	case 1:
		switch fields[0] {
		case "repeat-x", "repeat-y", maskRepeatRepeat, "space", cornerShapeKeywordRound, maskRepeatNoRepeat:
			return fields[0], true
		}
	case twoTokens:
		for _, token := range fields {
			switch token {
			case maskRepeatRepeat, "space", cornerShapeKeywordRound, maskRepeatNoRepeat:
				continue
			default:
				return "", false
			}
		}

		return strings.Join(fields, " "), true
	}

	return "", false
}

//nolint:cyclop // normalizeSVGStrokeSize keeps its decision branches together
func normalizeSVGStrokeSize(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 1 && (fields[0] == "cover" || fields[0] == "contain") {
		return fields[0], true
	}

	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}

	for _, token := range fields {
		if token == "auto" {
			continue
		}

		number, _, ok := css.ParseLength(token)
		if !ok || number < 0 || !svgStrokeLengthPercentToken(token) {
			return "", false
		}
	}

	return strings.Join(fields, " "), true
}

// normalizeSVGStrokeDashCorner accepts none or one non-negative length.
// Percentages and unitless non-zero numbers drop (upstream draftLength).
func normalizeSVGStrokeDashCorner(text string) (string, bool) {
	if strings.EqualFold(text, cssDisplayNone) {
		return cssDisplayNone, true
	}

	number, unit, ok := css.ParseLength(text)
	if !ok || unit == "%" || number < 0 {
		return "", false
	}

	if unit == "" {
		if number != 0 {
			return "", false
		}

		return "0", true
	}

	return strings.ToLower(strings.TrimSpace(text)), true
}

// normalizeSVGStrokeDashJustify accepts none, or stretch | compress and
// dashes | gaps in either order, each at most once. Canonical order is
// mode first.
//
//nolint:cyclop // normalizeSVGStrokeDashJustify keeps its decision branches together
func normalizeSVGStrokeDashJustify(text string) (string, bool) {
	lower := strings.ToLower(text)
	if lower == cssDisplayNone {
		return lower, true
	}

	var mode, target string

	for _, token := range strings.Fields(lower) {
		switch {
		case (token == "stretch" || token == svgTextCompressKeyword) && mode == "":
			mode = token
		case (token == "dashes" || token == "gaps") && target == "":
			target = token
		default:
			return "", false
		}
	}

	parts := make([]string, 0, twoTokens)

	for _, part := range []string{mode, target} {
		if part != "" {
			parts = append(parts, part)
		}
	}

	return strings.Join(parts, " "), len(parts) > 0
}

// normalizeSVGStrokeDashAdjust accepts none, or stretch | compress with an
// optional dashes | gaps.
func normalizeSVGStrokeDashAdjust(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))

	switch {
	case len(fields) == 1 && (fields[0] == cssDisplayNone || fields[0] == "stretch" ||
		fields[0] == svgTextCompressKeyword):
		return fields[0], true
	case len(fields) == 2 && (fields[0] == "stretch" || fields[0] == svgTextCompressKeyword) &&
		(fields[1] == "dashes" || fields[1] == "gaps"):
		return fields[0] + " " + fields[1], true
	}

	return "", false
}
