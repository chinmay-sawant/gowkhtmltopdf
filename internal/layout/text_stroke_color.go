package layout

import "strings"

// -webkit-text-stroke-color is a <color> and starts at currentcolor, the
// fill color of the run (upstream blinkless internal/layout/text_stroke.go:8,
// :32-33, :53-66). All three text-stroke properties inherit upstream
// (text_stroke.go:10, :148-150); the color copy rides the coalesced
// inheritableProps entry in style_cascade.go.
//
// The drawing list carries the stroke on the text op extra. The companion
// paint path in text_stroke.go owns that carrier and the PDF stroking
// paint; this file owns only the color grammar, storage, and resolution.
// The integration hook is already in place: withTextStroke at
// text_stroke.go:157 resolves the carrier color through
// resolvedTextStrokeColor below, which is a stored stroke color when
// TextStrokeColorSet, else the fill (upstream text_stroke.go:162-166).
const textStrokeColorProperty = "-webkit-text-stroke-color"

// applyTextStrokeColorProps owns -webkit-text-stroke-color. A value that
// fails its grammar leaves the previous value, matching upstream
// setTextStrokeColor at text_stroke.go:55-66.
func applyTextStrokeColorProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, parent *ResolvedStyle, hasParent bool,
) bool {
	if prop != textStrokeColorProperty {
		return false
	}

	switch resetValue(value) {
	case resetInherit, resetUnset:
		if parent != nil && hasParent {
			style.TextStrokeColor = parent.TextStrokeColor
			style.TextStrokeColorSet = parent.TextStrokeColorSet
		} else {
			style.TextStrokeColor = [3]float64{}
			style.TextStrokeColorSet = false
		}

		return true
	case resetInitial, resetRevert, resetRevertLayer:
		style.TextStrokeColor = [3]float64{}
		style.TextStrokeColorSet = false

		return true
	}

	setTextStrokeColorValue(style, value)

	return true
}

// setTextStrokeColorValue stores a color. currentcolor clears the stored
// color so the stroke follows the fill, as at upstream text_stroke.go:56-65.
// A malformed value leaves the earlier valid value in place.
func setTextStrokeColorValue(style *ResolvedStyle, value string) {
	if isCurrentColor(value) {
		style.TextStrokeColor = [3]float64{}
		style.TextStrokeColorSet = false

		return
	}

	if color, ok := parseUsedColor(value, style.Color); ok {
		style.TextStrokeColor = color
		style.TextStrokeColorSet = true
	}
}

// resolvedTextStrokeColor is the paint-side resolution hook used by
// withTextStroke: a stored stroke color wins over the fill, and an
// unset color (initial currentcolor) follows the fill.
func resolvedTextStrokeColor(style *ResolvedStyle, fill [3]float64) [3]float64 {
	if style != nil && style.TextStrokeColorSet {
		return style.TextStrokeColor
	}

	return fill
}

// validTextStrokeColorCascadeValue rejects malformed declarations before
// the cascade picks a winner, so a later bad value keeps the earlier
// valid one. var() and CSS-wide keywords pass through, as in
// validDecorationCascadeValue for text-decoration-color.
func validTextStrokeColorCascadeValue(value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	if isCurrentColor(value) {
		return true
	}

	_, ok := parseUsedColor(value, [3]float64{})

	return ok
}
