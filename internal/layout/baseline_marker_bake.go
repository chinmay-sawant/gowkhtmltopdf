package layout

import "strings"

const (
	svgShapePathTag = "path"
)

const (
	polygonKeyword = "polygon"
)

// baseline-shift (98.3.2) and marker-side (99.2.9) consumers plus the
// -webkit-text-stroke shorthand cascade expansion (98.7.21).
//
// Storage already exists: draft_props.go validates both names into
// CustomProps (draftBaselineShiftKey, draftMarkerSideKey), ported from
// upstream svgBaselineShift/svgMarkerSide in blinkless
// internal/layout/declared_svg.go:56-99. Upstream consumers are SVG-only:
// the bake in blinkless internal/layout/svgleft_attrs.go:59 (baseline-shift
// on text content elements) and :67 (marker-side on marked shapes), plus
// the tspan consumer in blinkless internal/svg/text_outline.go:448 backed
// by baselineShift at :517-551. Upstream has no HTML inline consumer for
// either name, and its marker-side raster test pins no pixel effect
// (blinkless internal/svg/text_outline_test.go:189-227).
//
// This file adds the local consumers: an inline paint shift for HTML text
// (baselineShiftValue, hooked into effectiveVerticalAlignShift), SVG bake
// attribute readers for layout_svg.go, and the cascade-time text-stroke
// shorthand expansion so a shorthand and its longhands compete in source
// order instead of the name-sorted apply pass.

// baselineShiftValue maps a stored baseline-shift to a pt shift where
// positive raises, for the inline paint paths that consume
// effectiveVerticalAlignShift (text runs in inline_paint.go, atomic inline
// boxes in inline.go and inline_vertical_align.go). Lengths parse through
// plainLength with the font size as both em basis and percentage basis,
// matching the upstream SVG consumer (a percentage of the parent font
// size). sub and super reuse the vertical-align proportional shifts.
// top, center, and bottom map onto the metric baseline selectors.
//
// baseline-shift does not inherit upstream, but the local CustomProps
// merge over-inherits stored draft values (draft_props.go). The display
// gate is the available proxy: the shift applies to inline-level boxes
// only, so a block container's own declaration does not move the text
// directly inside it.
//
//nolint:cyclop // baselineShiftValue keeps its decision branches together
func (e *engine) baselineShiftValue(style *ResolvedStyle) float64 {
	if style == nil {
		return 0
	}

	switch strings.ToLower(strings.TrimSpace(style.Display)) {
	case "", floatRefInline, "inline-block", "inline-flex", "inline-grid", "inline-table":
	default:
		return 0
	}

	text := draftPropValue(style, draftBaselineShiftKey)
	if text == "" {
		return 0
	}

	switch text {
	case verticalAlignSub:
		return style.FontSize * -verticalAlignSubRatio
	case verticalAlignSuper:
		return style.FontSize * verticalAlignSuperRatio
	case "top":
		return e.baselineShiftFromMetrics(style, baselineBeforeEdge)
	case "center":
		return e.baselineShiftFromMetrics(style, baselineCentral)
	case "bottom":
		return e.baselineShiftFromMetrics(style, baselineAfterEdge)
	}

	if shift, ok := plainLength(text, style.FontSize, style.FontSize); ok {
		return shift
	}

	return 0
}

// svgBaselineShiftAttr reads the stored baseline-shift for the SVG bake in
// layout_svg.go. An authored presentation attribute wins because the bake
// writes only when the attribute was not already written, mirroring
// upstream writeSVGLeftoverAttrs (svgleft_attrs.go:59).
func svgBaselineShiftAttr(style *ResolvedStyle) string {
	return draftPropValue(style, draftBaselineShiftKey)
}

// svgMarkerSideAttr reads the stored marker-side for the SVG bake in
// layout_svg.go, mirroring upstream svgleft_attrs.go:67.
func svgMarkerSideAttr(style *ResolvedStyle) string {
	return draftPropValue(style, draftMarkerSideKey)
}

// svgMarkedShapeName reports whether a lowercased element name takes
// marker-side, mirroring upstream svgMarkedShape (svgleft_attrs.go:21-28).
func svgMarkedShapeName(name string) bool {
	switch name {
	case svgShapePathTag, namedFlowKeywordLine, "polyline", polygonKeyword,
		objectViewBoxRectShape, listStyleCircle, shapeEllipseKeyword:
		return true
	default:
		return false
	}
}

// expandTextStrokeDeclaration expands -webkit-text-stroke into its width
// and color longhand declarations at cascade time, like
// expandListStyleDeclaration and the flex/gap expansions in
// expandShorthandDeclaration. Both longhands always expand: an omitted
// width resets to 0 and an omitted color resets to currentcolor, matching
// applyTextStrokeShorthand in text_stroke.go. Tokens keep their authored
// text so relative units resolve against the element font size at apply
// time. A value this function cannot classify (var(), a CSS-wide
// keyword, an unknown token) returns false and keeps the raw shorthand
// key on the existing post-cascade path.
//
//nolint:cyclop // expandTextStrokeDeclaration keeps its decision branches together
func expandTextStrokeDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != textStrokeProp {
		return nil, false
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" || containsVarFunc(trimmed) || tableWideKeyword(strings.ToLower(trimmed)) {
		return nil, false
	}

	widthToken, colorToken := "", ""

	for _, token := range splitOutsideParens(trimmed) {
		if widthToken == "" {
			if _, ok := parseTextStrokeWidth(token, containValidateFontSize); ok {
				widthToken = token

				continue
			}
		}

		if colorToken == "" {
			if isCurrentColor(token) {
				colorToken = token

				continue
			}

			if _, ok := parseUsedColor(token, [3]float64{}); ok {
				colorToken = token

				continue
			}
		}

		return nil, false
	}

	if widthToken == "" && colorToken == "" {
		return nil, false
	}

	if widthToken == "" {
		widthToken = "0"
	}

	if colorToken == "" {
		colorToken = "currentcolor"
	}

	return []logicalPropDecl{
		{prop: textStrokeWidthProp, val: widthToken},
		{prop: textStrokeColorProperty, val: colorToken},
	}, true
}
