package layout

import "strings"

// text-rendering storage and validation, mirroring upstream Blinkless.
//
// Upstream accepts auto, optimizeSpeed, optimizeLegibility, and
// geometricPrecision (internal/layout/layout_svg.go:792-805
// svgBakeTextRendering, canonical camelCase), stores the normalized
// value on declaredStyle.TextRendering (declared_fields.go:95-96), and
// treats the property as inherited (declared_fields.go:525-527,
// declared_svg.go:18-19). The only consumer upstream is SVG
// serialization: layout_svg.go:598-602 bakes text-rendering="..." into
// the serialized SVG. Upstream toggles no kerning, ligature, or layout
// quality setting for any value; its own raster test
// TestSVGPropertiesWithNoRenderingEffect (internal/svg/
// text_outline_test.go:188-224) pins identical raster bytes for the
// three non-auto values, and TestBehaviorSvgGeoTextRenderingGap
// (internal/layout/css_behavior_svg_geo_test.go:270-284) states the
// pinned canvas has no text-rendering case. This engine follows that
// honest limit: the value is stored and validated here, and no HTML
// shaper or PDF paint effect is claimed for it.
const (
	textRenderingProperty           = "text-rendering"
	textRenderingAuto               = "auto"
	textRenderingOptimizeSpeed      = "optimizeSpeed"
	textRenderingOptimizeLegibility = "optimizeLegibility"
	textRenderingGeometricPrecision = "geometricPrecision"
)

// parseTextRenderingValue validates one text-rendering value and returns
// its canonical camelCase form, matching svgBakeTextRendering at
// upstream layout_svg.go:792-805. Matching is case-insensitive.
func parseTextRenderingValue(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case textRenderingAuto:
		return textRenderingAuto, true
	case optimizeSpeedKeyword:
		return textRenderingOptimizeSpeed, true
	case "optimizelegibility":
		return textRenderingOptimizeLegibility, true
	case "geometricprecision":
		return textRenderingGeometricPrecision, true
	default:
		return "", false
	}
}

// applyTextRenderingProps owns text-rendering. A malformed value leaves
// the previous value in place. CSS-wide keywords resolve against the
// parent (inherit, unset) or the initial auto (initial, revert), the
// same pattern as inheritedToken in style_color_adjust_props.go.
func applyTextRenderingProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, parent *ResolvedStyle, hasParent bool,
) bool {
	if prop != textRenderingProperty {
		return false
	}

	parentValue := textRenderingAuto
	if parent != nil {
		parentValue = parent.TextRendering
	}

	if canonical, ok := inheritedToken(
		value, parentValue, textRenderingAuto, hasParent, parseTextRenderingValue,
	); ok {
		style.TextRendering = canonical
	}

	return true
}

// validTextRenderingCascadeValue rejects malformed declarations before
// the cascade picks a winner, so a later bad value keeps the earlier
// valid one. var() and CSS-wide keywords pass through.
func validTextRenderingCascadeValue(value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	_, ok := parseTextRenderingValue(value)

	return ok
}
