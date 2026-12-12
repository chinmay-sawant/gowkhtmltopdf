package layout

import (
	"math"
	"strconv"
	"strings"
)

const (
	zoomProperty = "zoom"
	// zoomPercentBase is the divisor that turns a percentage into a factor.
	zoomPercentBase = 100
)

// parseZoomFactor reads one non-negative number or percentage. 150% is 1.5.
// Zero (and 0%) means the normal factor 1, as in CSS Viewport, and so does
// the keyword normal. Anything else, including a negative value or a second
// token, is rejected.
func parseZoomFactor(value string) (float64, bool) {
	fields := strings.Fields(strings.ToLower(value))
	if len(fields) != 1 {
		return 0, false
	}

	if fields[0] == "normal" {
		return 1, true
	}

	token, percent := strings.CutSuffix(fields[0], "%")

	number, err := strconv.ParseFloat(token, 64)
	if err != nil || number < 0 || math.IsNaN(number) || number > 1e6 {
		return 0, false
	}

	if number == 0 {
		return 1, true
	}

	if percent {
		return number / zoomPercentBase, true
	}

	return number, true
}

// validZoom reports whether a zoom declaration may enter the cascade, so a
// malformed value leaves an earlier valid factor in place.
func validZoom(value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	_, ok := parseZoomFactor(value)

	return ok
}

// applyElementZoom multiplies the element's own used lengths by its zoom
// factor: width, height and their min and max limits, margins, padding,
// border widths, font size and line height. A percentage, auto and a
// content keyword stay as they are. Descendants inherit the scaled font size
// but their own absolute lengths are not scaled, and the factor is not
// inherited.
//
// Descendant scaling and zoom:inherit need the parent's factors, which the
// resolved style does not carry yet (no Zoom field on ResolvedStyle). The
// integrator patch that adds ZoomFactor and EffectiveZoomFactor fields and
// passes parent values (see applyZoomScaled) turns scaling on. Until then
// this wrapper passes neutral parent factors, so behavior is unchanged:
// only the element's own declared factor scales its own lengths.
func applyElementZoom(style *ResolvedStyle, raw map[string]string) {
	applyZoomScaled(style, raw, 1, 1)
}

// applyZoomScaled scales the element's absolute lengths by its effective
// zoom: the product of the parent's effective factor and this element's own
// factor. An element with no zoom declaration has own factor 1, so a
// descendant of a zoom:2 ancestor still scales by 2. zoom:inherit copies
// the parent's own factor, so it multiplies on top of the ancestor factor
// (nested zooms multiply, as in Blinkless applyZoomProps, whose handler
// stores the parent factor on inherit). Percentages, auto and intrinsic
// keywords are left alone by scaleAxis and the length loop below (the loop
// only touches plain lengths; percentage axes keep their percent fields).
//
// Integrator wiring (shared patch, exact):
//   - style.go ResolvedStyle: add ZoomFactor, EffectiveZoomFactor float64.
//   - style.go initialStyle: ZoomFactor: 1, EffectiveZoomFactor: 1.
//   - style_intern_gen.go: add both fields to fingerprint, equality and
//     the field-name table (regenerate or hand-add like FieldSizing).
//   - style.go applyRawToUsed: replace applyElementZoom(sty, raw) with
//     applyZoomScaled(sty, raw, effectiveZoom(parent), ownZoom(parent)),
//     where both helpers read the new fields and return 1 for a nil or
//     zero parent. A zero EffectiveZoomFactor on a parent style built
//     outside applyRawToUsed (scratch probes) also reads as 1.
func applyZoomScaled(style *ResolvedStyle, raw map[string]string, parentEffective, parentOwn float64) {
	own := ownZoomFactor(raw, normalizedZoomFactor(parentOwn))
	effective := normalizedZoomFactor(parentEffective) * own

	style.ZoomFactor = own
	style.EffectiveZoomFactor = effective

	if effective == 1 && own == 1 {
		return
	}

	scaleStyleByZoom(style, own, effective, raw)
}

// ownZoom reads a parent style's own zoom factor; nil and zero-value
// parents read as the initial factor 1.
func ownZoom(s *ResolvedStyle) float64 {
	if s == nil {
		return 1
	}

	return normalizedZoomFactor(s.ZoomFactor)
}

// effectiveZoom reads a parent style's effective zoom factor the same way.
func effectiveZoom(s *ResolvedStyle) float64 {
	if s == nil {
		return 1
	}

	return normalizedZoomFactor(s.EffectiveZoomFactor)
}

// ownZoomFactor returns this element's declared zoom factor. No declaration
// and the wide keywords other than inherit give 1. inherit gives the
// parent's own factor. A malformed value the cascade gate should have
// dropped also gives 1, leaving the length scale untouched.
func ownZoomFactor(raw map[string]string, parentOwn float64) float64 {
	value, found := raw[zoomProperty]
	if !found {
		return 1
	}

	switch strings.ToLower(strings.TrimSpace(value)) {
	case inheritKeyword:
		return parentOwn
	case cssKeywordInitial, cssKeywordUnset, cssKeywordRevert, "revert-layer":
		return 1
	}

	factor, ok := parseZoomFactor(value)
	if !ok {
		return 1
	}

	return factor
}

// normalizedZoomFactor maps a missing or invalid stored factor (zero value
// styles, NaN, infinity) to the initial factor 1.
func normalizedZoomFactor(factor float64) float64 {
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return 1
	}

	return factor
}

// scaleStyleByZoom multiplies plain absolute lengths by the effective
// factor. Font size and line height are inherited used values: the parent
// already applied its effective factor to them, so an undeclared font size
// scales by this element's own factor only, while a declared one (which
// resolved against unzoomed lengths) scales by the full effective factor.
// This matches the former own-only behavior when parentEffective is 1.
func scaleStyleByZoom(style *ResolvedStyle, own, effective float64, raw map[string]string) {
	scaleAxis(&style.Width, style.WidthPercent, effective)
	scaleAxis(&style.Height, style.HeightPercent, effective)
	scaleAxis(&style.MinWidth, style.MinWidthPercent, effective)
	scaleAxis(&style.MinHeight, style.MinHeightPercent, effective)
	scaleAxis(&style.MaxWidth, style.MaxWidthPercent, effective)
	scaleAxis(&style.MaxHeight, style.MaxHeightPercent, effective)

	for _, length := range []*float64{
		&style.MarginTop, &style.MarginRight, &style.MarginBottom, &style.MarginLeft,
		&style.PaddingTop, &style.PaddingRight, &style.PaddingBottom, &style.PaddingLeft,
		&style.BorderTop.Width, &style.BorderRight.Width, &style.BorderBottom.Width, &style.BorderLeft.Width,
		&style.BorderTop.PaintWidth, &style.BorderRight.PaintWidth,
		&style.BorderBottom.PaintWidth, &style.BorderLeft.PaintWidth,
	} {
		*length *= effective
	}

	style.FontSize *= zoomFontFactor(raw, own, effective, "font-size")
	style.LineHeight *= zoomFontFactor(raw, own, effective, "line-height")
}

// zoomFontFactor picks the scale for an inherited length: the effective
// factor when this element declared the property (or the font shorthand,
// which sets both), else the own factor.
func zoomFontFactor(raw map[string]string, own, effective float64, prop string) float64 {
	if _, ok := raw[prop]; ok {
		return effective
	}

	if _, ok := raw["font"]; ok {
		return effective
	}

	return own
}

// scaleAxis scales a length that is a plain point value. A negative value is
// auto, none or an intrinsic keyword, and a set percent means the length is
// resolved later against the containing block.
func scaleAxis(length *float64, percent, factor float64) {
	if *length > 0 && percent < 0 {
		*length *= factor
	}
}

const (
	fieldSizingProperty = "field-sizing"
	fieldSizingContent  = "content"
	fieldSizingFixed    = "fixed"
)

// validFieldSizing reports whether a field-sizing declaration may enter the
// cascade.
func validFieldSizing(value string) bool {
	text := strings.ToLower(strings.TrimSpace(value))

	return text == fieldSizingContent || text == fieldSizingFixed ||
		containsVarFunc(text) || tableWideKeyword(text)
}

// applyFieldSizing records field-sizing from the cascade result. The property
// is not inherited, so inherit copies the parent value and the other
// css-wide keywords reset it to the initial fixed sizing.
func applyFieldSizing(style, parent *ResolvedStyle, raw map[string]string) {
	value, ok := raw[fieldSizingProperty]
	if !ok {
		return
	}

	switch text := strings.ToLower(strings.TrimSpace(value)); text {
	case fieldSizingContent, fieldSizingFixed:
		style.FieldSizing = text
	case inheritKeyword:
		if parent != nil {
			style.FieldSizing = parent.FieldSizing
		}
	}
}
