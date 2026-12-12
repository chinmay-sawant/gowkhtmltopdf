//nolint:cyclop // SVG paint dispatch has one arm per property
package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const (
	srgbKeyword = "srgb"
)

// Phase 101.3 SVG paint and gradients.
//
// Ownership note: this file adds handlers and validators only. Registration
// (styleGroups, validCascadeValue, inheritProps in style_cascade.go), the
// ResolvedStyle fields listed below (style.go), the layout_svg.go bake and
// any internal/svg emulation are integrator patches, reported with the
// phase 101.3 result instead of edited here.
//
// Proposed ResolvedStyle fields (value types only, upstream svg group names):
//
//	FillRule, ShapeRendering, ColorInterpolation, ColorInterpolationFilters string
//	SVGStopColor, SVGStopOpacity, SVGPaintOrder string
//	SVGFloodColor, SVGFloodOpacity string
//	LightingColor string
//	FillBreak, FillColor, FillImage, FillOrigin, FillPosition, FillRepeat, FillSize string
//	TextAnchor string
//
// Initials upstream: FillRule "nonzero", ShapeRendering "auto",
// ColorInterpolation "srgb", ColorInterpolationFilters "srgb".
// fill-color and stroke-color paint through the existing Fill/Stroke fields
// today, so their aliases need no new field. fill-image with a plain color
// or none does the same; url() and gradient layers need SVGFillImage string
// plus the layout_svg.go bake (ordinary fill still wins, as upstream).
//
// Keyword arms below validate and claim the property; an invalid value
// leaves the field untouched so an earlier valid declaration survives once
// validSVGPaintCascadeValue is wired into validCascadeValue.

// applySVGPaintProps owns the phase 101.3 SVG paint properties.
//
//nolint:gocognit,gocyclo,funlen // applySVGPaintProps keeps its nested guards with the steps they protect
func applySVGPaintProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, parent *ResolvedStyle, hasParent bool,
) bool {
	if style == nil {
		return false
	}

	trimmed := strings.TrimSpace(value)

	switch prop {
	case "fill":
		applySVGFillValue(style, trimmed)
	case "fill-opacity":
		if opacity, parsed := parseOpacityValue(trimmed); parsed {
			style.FillOpacity = opacity
			style.FillOpacitySet = true
		}
	case "fill-color":
		applySVGPaintColorAlias(style, trimmed, true, parent, hasParent)
	case strokeColorProperty:
		applySVGPaintColorAlias(style, trimmed, false, parent, hasParent)
	case "fill-image":
		if v, ok := normalizeSVGPaintFillImage(trimmed); ok {
			style.SVGFillImage = v
		}

		applySVGFillImageValue(style, trimmed)
	case fillRuleProperty:
		if v, ok := normalizeSVGPaintFillRule(trimmed); ok {
			style.FillRule = v
		}
	case shapeRenderingProperty:
		if v, ok := normalizeSVGPaintShapeRendering(trimmed); ok {
			style.ShapeRendering = v
		}
	case colorInterpolationProperty:
		if v, ok := normalizeSVGPaintColorInterpolation(trimmed); ok {
			style.ColorInterpolation = v
		}
	case colorInterpolationFiltersProperty:
		// Declaration provenance: a valid value, and a wide keyword
		// (inherit/unset take the parent, initial/revert take the srgb
		// initial, via cssWideValue), mark the property declared so the
		// bake writes it. An invalid value leaves value and flag
		// untouched, so an earlier valid declaration survives.
		parentValue := srgbKeyword
		if parent != nil && parent.ColorInterpolationFilters != "" {
			parentValue = parent.ColorInterpolationFilters
		}

		if v, ok := cssWideValue(trimmed, parentValue, srgbKeyword, hasParent); ok {
			style.ColorInterpolationFilters = v
			style.ColorInterpolationFiltersSet = true
		} else if v, ok := normalizeSVGPaintColorInterpolation(trimmed); ok {
			style.ColorInterpolationFilters = v
			style.ColorInterpolationFiltersSet = true
		}
	case textAnchorProperty:
		if v, ok := normalizeSVGPaintTextAnchor(trimmed); ok {
			style.TextAnchor = v
		}
	case "paint-order":
		if v, ok := normalizeSVGPaintOrder(trimmed); ok {
			style.SVGPaintOrder = v
		}
	case "stop-color":
		if v, ok := normalizeSVGPaintStopColor(trimmed, style.Color); ok {
			style.SVGStopColor = v
		}
	case "stop-opacity":
		if v, ok := normalizeSVGPaintOpacity(trimmed); ok {
			style.SVGStopOpacity = v
		}
	case "flood-opacity":
		if v, ok := normalizeSVGPaintOpacity(trimmed); ok {
			style.SVGFloodOpacity = v
		}
	case "flood-color":
		if v, ok := normalizeSVGPaintColorHex(trimmed, style.Color); ok {
			style.SVGFloodColor = v
		}
	case "lighting-color":
		if v, ok := normalizeSVGPaintLightingColor(trimmed); ok {
			style.LightingColor = v
		}
	case "fill-break":
		if v, ok := normalizeSVGPaintFillBreak(trimmed); ok {
			style.FillBreak = v
		}
	case "fill-origin":
		if v, ok := normalizeSVGPaintFillOrigin(trimmed); ok {
			style.FillOrigin = v
		}
	case "fill-position":
		if v, ok := normalizeSVGPaintFillPosition(trimmed); ok {
			style.FillPosition = v
		}
	case "fill-repeat":
		if v, ok := normalizeSVGPaintFillRepeat(trimmed); ok {
			style.FillRepeat = v
		}
	case "fill-size":
		if v, ok := normalizeSVGPaintFillSize(trimmed); ok {
			style.FillSize = v
		}
	default:
		return false
	}

	return true
}

// applyColorGroup claims fill and fill-opacity first through
// applySVGPresentationProps; this arm only fires when registration order
// changes. It mirrors that handler so the two never disagree.
func applySVGFillValue(style *ResolvedStyle, value string) {
	if strings.EqualFold(value, cssDisplayNone) {
		style.Fill = [3]float64{}
		style.FillSet = true
		style.FillOpacity = 0
	} else if color, parsed := parseUsedColor(value, style.Color); parsed {
		style.Fill = color
		style.FillSet = true
	}
}

// applySVGPaintColorAlias stores fill-color / stroke-color onto the Fill /
// Stroke fields the SVG serializer already reads. inherit and unset copy the
// parent; other CSS-wide keywords keep the current value.
func applySVGPaintColorAlias(style *ResolvedStyle, value string, fill bool, parent *ResolvedStyle, hasParent bool) {
	switch strings.ToLower(value) {
	case inheritKeyword, cssKeywordUnset:
		if hasParent && parent != nil {
			if fill {
				style.Fill, style.FillSet = parent.Fill, parent.FillSet
			} else {
				style.Stroke, style.StrokeSet = parent.Stroke, parent.StrokeSet
			}
		}
	case cssKeywordInitial, cssKeywordRevert:
		// Initial fill-color is currentColor in the draft; leaving the
		// field alone keeps the ordinary color path in charge.
	default:
		color, parsed := parseUsedColor(value, style.Color)
		if !parsed {
			return
		}

		if fill {
			style.Fill, style.FillSet = color, true
			// fill-color also paints HTML text (CSS Fill and Stroke 3), so it
			// drives the glyph color the same way -webkit-text-fill-color does.
			style.Color = color
		} else {
			style.Stroke, style.StrokeSet = color, true
		}
	}
}

// applySVGFillImageValue paints the first fill-image layer when it is a plain
// color or none and no ordinary fill was declared. url() and gradient layers
// validate in validSVGPaintCascadeValue and wait for the SVGFillImage field
// plus bake; they leave Fill untouched here.
func applySVGFillImageValue(style *ResolvedStyle, value string) {
	if style.FillSet {
		return
	}

	first := strings.TrimSpace(firstSVGPaintListItem(value))
	if first == "" {
		return
	}

	if strings.EqualFold(first, cssDisplayNone) {
		applySVGFillValue(style, first)

		return
	}

	if color, parsed := parseUsedColor(first, style.Color); parsed {
		style.Fill, style.FillSet = color, true
	}
}

func firstSVGPaintListItem(value string) string {
	parts := splitCommaRespectParens(value)
	if len(parts) == 0 {
		return ""
	}

	return parts[0]
}

// validSVGPaintCascadeValue gates the cascade winner selection: a malformed
// paint declaration must not replace an earlier valid one. Wiring belongs in
// validCascadeValue beside the other per-family gates.
//
//nolint:funlen // validSVGPaintCascadeValue keeps its ordered steps together
func validSVGPaintCascadeValue(prop, value string) bool {
	if containsVarFunc(value) {
		return true
	}

	switch strings.ToLower(strings.TrimSpace(value)) {
	case inheritKeyword, cssKeywordInitial, cssKeywordUnset, cssKeywordRevert:
		return true
	}

	switch prop {
	case "fill":
		trimmed := strings.TrimSpace(value)

		return strings.EqualFold(trimmed, cssDisplayNone) || isSVGPaintColor(trimmed, [3]float64{})
	case "fill-opacity", "stop-opacity", "flood-opacity":
		_, ok := normalizeSVGPaintOpacity(value)

		return ok
	case "fill-color", strokeColorProperty:
		return isSVGPaintColor(strings.TrimSpace(value), [3]float64{})
	case "fill-image":
		_, ok := normalizeSVGPaintFillImage(value)

		return ok
	case fillRuleProperty:
		_, ok := normalizeSVGPaintFillRule(value)

		return ok
	case shapeRenderingProperty:
		_, ok := normalizeSVGPaintShapeRendering(value)

		return ok
	case colorInterpolationProperty, colorInterpolationFiltersProperty:
		_, ok := normalizeSVGPaintColorInterpolation(value)

		return ok
	case textAnchorProperty:
		_, ok := normalizeSVGPaintTextAnchor(value)

		return ok
	case "paint-order":
		_, ok := normalizeSVGPaintOrder(value)

		return ok
	case "stop-color":
		_, ok := normalizeSVGPaintStopColor(value, [3]float64{})

		return ok
	case "flood-color":
		_, ok := normalizeSVGPaintColorHex(value, [3]float64{})

		return ok
	case "lighting-color":
		_, ok := normalizeSVGPaintLightingColor(value)

		return ok
	case "fill-break":
		_, ok := normalizeSVGPaintFillBreak(value)

		return ok
	case "fill-origin":
		_, ok := normalizeSVGPaintFillOrigin(value)

		return ok
	case "fill-position":
		_, ok := normalizeSVGPaintFillPosition(value)

		return ok
	case "fill-repeat":
		_, ok := normalizeSVGPaintFillRepeat(value)

		return ok
	case "fill-size":
		_, ok := normalizeSVGPaintFillSize(value)

		return ok
	default:
		return true
	}
}

func isSVGPaintColor(value string, current [3]float64) bool {
	_, parsed := parseUsedColor(value, current)

	return parsed
}

func normalizeSVGPaintFillRule(value string) (string, bool) {
	switch normalized := normalizeCSSValue(value); normalized {
	case "nonzero", "evenodd":
		return normalized, true
	default:
		return "", false
	}
}

func normalizeSVGPaintShapeRendering(value string) (string, bool) {
	switch normalized := normalizeCSSValue(value); normalized {
	case "auto", optimizeSpeedKeyword, "crispedges", "geometricprecision":
		return normalized, true
	default:
		return "", false
	}
}

func normalizeSVGPaintColorInterpolation(value string) (string, bool) {
	normalized := strings.ReplaceAll(normalizeCSSValue(value), "-", "")

	switch normalized {
	case "auto", srgbKeyword:
		return srgbKeyword, true
	case "linearrgb":
		return normalized, true
	default:
		return "", false
	}
}

func normalizeSVGPaintTextAnchor(value string) (string, bool) {
	switch normalized := normalizeCSSValue(value); normalized {
	case RubyAlignStart, cssVerticalAlignMiddle, namedFlowKeywordEnd:
		return normalized, true
	default:
		return "", false
	}
}

// normalizeSVGPaintOrder takes normal alone, or fill/stroke/markers once
// each in any order. Three bools keep it allocation-free.
func normalizeSVGPaintOrder(value string) (string, bool) {
	normalized := normalizeCSSValue(value)
	if normalized == "normal" {
		return normalized, true
	}

	var seenFill, seenStroke, seenMarkers bool

	out := make([]string, 0, len(strings.Fields(normalized)))

	for _, tok := range strings.Fields(normalized) {
		switch tok {
		case "fill":
			if seenFill {
				return "", false
			}

			seenFill = true
		case strokeProperty:
			if seenStroke {
				return "", false
			}

			seenStroke = true
		case "markers":
			if seenMarkers {
				return "", false
			}

			seenMarkers = true
		default:
			return "", false
		}

		out = append(out, tok)
	}

	if len(out) == 0 {
		return "", false
	}

	return strings.Join(out, " "), true
}

// normalizeSVGPaintOpacity accepts a plain number in 0..1 or a percentage in
// 0%..100% and returns the trimmed source text the canvas parser reads.
func normalizeSVGPaintOpacity(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", false
	}

	if strings.HasSuffix(trimmed, "%") {
		f, err := strconv.ParseFloat(strings.TrimSpace(trimmed[:len(trimmed)-1]), 64)
		if err != nil || f < 0 || f > 100 {
			return "", false
		}

		return trimmed, true
	}

	f, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || f < 0 || f > 1 {
		return "", false
	}

	return trimmed, true
}

// svgPaintColorPassthrough reports whether the canvas parser reads the color
// as written: #rgb, #rrggbb, rgb() or rgba().
func svgPaintColorPassthrough(value string) bool {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "#") {
		hex := trimmed[1:]
		if len(hex) != 3 && len(hex) != 6 {
			return false
		}

		for i := range len(hex) {
			c := hex[i]
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
				return false
			}
		}

		return true
	}

	lower := strings.ToLower(trimmed)

	return strings.HasPrefix(lower, "rgb(") && strings.HasSuffix(lower, ")") ||
		strings.HasPrefix(lower, "rgba(") && strings.HasSuffix(lower, ")")
}

// normalizeSVGPaintStopColor canonicalizes a stop-color like upstream: a
// parser-readable color passes through, currentColor is refused, and a named
// color converts to hex so the rasterizer never sees a name it reads as black.
func normalizeSVGPaintStopColor(value string, current [3]float64) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if svgPaintColorPassthrough(trimmed) {
		return trimmed, true
	}

	if strings.EqualFold(trimmed, currentColorKeyword) {
		return "", false
	}

	color, parsed := parseUsedColor(trimmed, current)
	if !parsed {
		return "", false
	}

	return cssColorHex(color), true
}

// normalizeSVGPaintColorHex is the flood-color form: parser-readable colors
// pass through (currentColor included), named colors convert to hex.
func normalizeSVGPaintColorHex(value string, current [3]float64) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if svgPaintColorPassthrough(trimmed) {
		return trimmed, true
	}

	color, parsed := parseUsedColor(trimmed, current)
	if !parsed {
		return "", false
	}

	return cssColorHex(color), true
}

func normalizeSVGPaintLightingColor(value string) (string, bool) {
	text := strings.TrimSpace(value)
	if _, parsed := parseUsedColor(text, [3]float64{}); parsed {
		return strings.ToLower(text), true
	}

	return "", false
}

func normalizeSVGPaintFillBreak(value string) (string, bool) {
	switch normalized := normalizeCSSValue(value); normalized {
	case "bounding-box", "slice", "clone":
		return normalized, true
	default:
		return "", false
	}
}

func normalizeSVGPaintFillOrigin(value string) (string, bool) {
	switch normalized := normalizeCSSValue(value); normalized {
	case matchParentKeyword, "fill-box", "stroke-box", "content-box", "padding-box", "border-box":
		return normalized, true
	default:
		return "", false
	}
}

func normalizeSVGPaintFillRepeat(value string) (string, bool) {
	return normalizeSVGPaintList(value, func(part string) (string, bool) {
		tokens := strings.Fields(normalizeCSSValue(part))
		if len(tokens) < 1 || len(tokens) > 2 {
			return "", false
		}

		for _, tok := range tokens {
			switch tok {
			case maskRepeatRepeat, "space", cornerShapeKeywordRound, maskRepeatNoRepeat, "repeat-x", "repeat-y":
			default:
				return "", false
			}
		}

		if len(tokens) == 2 && (tokens[0] == "repeat-x" || tokens[0] == "repeat-y" ||
			tokens[1] == "repeat-x" || tokens[1] == "repeat-y") {
			return "", false
		}

		return strings.Join(tokens, " "), true
	})
}

func normalizeSVGPaintFillSize(value string) (string, bool) {
	return normalizeSVGPaintList(value, func(part string) (string, bool) {
		tokens := strings.Fields(normalizeCSSValue(part))
		if len(tokens) < 1 || len(tokens) > 2 {
			return "", false
		}

		for _, tok := range tokens {
			if tok == "auto" || tok == "cover" || tok == "contain" {
				continue
			}

			if _, _, parsed := css.ParseLength(tok); !parsed {
				return "", false
			}
		}

		if len(tokens) == 2 && (tokens[0] == "cover" || tokens[0] == "contain" ||
			tokens[1] == "cover" || tokens[1] == "contain") {
			return "", false
		}

		return strings.Join(tokens, " "), true
	})
}

func normalizeSVGPaintFillPosition(value string) (string, bool) {
	return normalizeSVGPaintList(value, func(part string) (string, bool) {
		tokens := strings.Fields(normalizeCSSValue(part))
		if len(tokens) < 1 || len(tokens) > 4 {
			return "", false
		}

		for _, tok := range tokens {
			switch tok {
			case "left", "right", "center", "top", "bottom":
			default:
				if _, _, parsed := css.ParseLength(tok); !parsed {
					return "", false
				}
			}
		}

		var builder strings.Builder

		for i, tok := range tokens {
			if i > 0 {
				builder.WriteByte(' ')
			}

			builder.WriteString(tok)
		}

		return builder.String(), true
	})
}

func normalizeSVGPaintFillImage(value string) (string, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", false
	}

	return normalizeSVGPaintList(text, func(part string) (string, bool) {
		trimmed := strings.TrimSpace(part)
		lower := strings.ToLower(trimmed)

		switch {
		case strings.EqualFold(trimmed, cssDisplayNone), isSVGPaintColor(trimmed, [3]float64{}):
			return lower, true
		case strings.HasPrefix(lower, "url(") && strings.HasSuffix(lower, ")"):
			return trimmed, true
		case svgPaintIsGradientName(lower):
			return trimmed, true
		default:
			return "", false
		}
	})
}

func svgPaintIsGradientName(lower string) bool {
	for _, name := range []string{
		"linear-gradient(", "radial-gradient(", "conic-gradient(",
		"repeating-linear-gradient(", "repeating-radial-gradient(", "repeating-conic-gradient(",
	} {
		if strings.HasPrefix(lower, name) && strings.HasSuffix(lower, ")") {
			return true
		}
	}

	return false
}

// normalizeSVGPaintList validates a comma list item by item. An empty item
// makes the whole list invalid.
func normalizeSVGPaintList(value string, item func(string) (string, bool)) (string, bool) {
	parts := splitCommaRespectParens(value)
	if len(parts) == 0 {
		return "", false
	}

	out := make([]string, 0, len(parts))

	for _, part := range parts {
		if strings.TrimSpace(part) == "" {
			return "", false
		}

		norm, ok := item(part)
		if !ok {
			return "", false
		}

		out = append(out, norm)
	}

	return strings.Join(out, ", "), true
}
