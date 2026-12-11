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
// Zero (and 0%) means the normal factor 1, as in CSS Viewport. Anything else,
// including a negative value or a second token, is rejected.
func parseZoomFactor(value string) (float64, bool) {
	fields := strings.Fields(strings.ToLower(value))
	if len(fields) != 1 {
		return 0, false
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
func applyElementZoom(style *ResolvedStyle, raw map[string]string) {
	value, found := raw[zoomProperty]
	if !found {
		return
	}

	factor, ok := parseZoomFactor(value)
	if !ok || factor == 1 {
		return
	}

	scaleAxis(&style.Width, style.WidthPercent, factor)
	scaleAxis(&style.Height, style.HeightPercent, factor)
	scaleAxis(&style.MinWidth, style.MinWidthPercent, factor)
	scaleAxis(&style.MinHeight, style.MinHeightPercent, factor)
	scaleAxis(&style.MaxWidth, style.MaxWidthPercent, factor)
	scaleAxis(&style.MaxHeight, style.MaxHeightPercent, factor)

	for _, length := range []*float64{
		&style.MarginTop, &style.MarginRight, &style.MarginBottom, &style.MarginLeft,
		&style.PaddingTop, &style.PaddingRight, &style.PaddingBottom, &style.PaddingLeft,
		&style.BorderTop.Width, &style.BorderRight.Width, &style.BorderBottom.Width, &style.BorderLeft.Width,
		&style.BorderTop.PaintWidth, &style.BorderRight.PaintWidth,
		&style.BorderBottom.PaintWidth, &style.BorderLeft.PaintWidth,
		&style.FontSize, &style.LineHeight,
	} {
		*length *= factor
	}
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
