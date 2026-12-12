package layout

import "strings"

// -webkit-text-stroke draws an outline of the given width around each glyph
// and paints it filled, in PDF terms text render mode 2. The width longhand
// is a <line-width>: thin, medium, thick, or a length of at least 0. It
// starts at 0, which paints no stroke. The shorthand takes a width and a
// color in either order and resets the longhand it leaves out. Upstream
// owner: blinkless internal/layout/text_stroke.go:5-13 (apply at :24-41,
// width grammar at :44-51, shorthand at :70-100, op carrier at :155-181),
// pinned at blinkless v0.1.16-allocfix.3.0.20261211122227-12057074894d.
//
// State lives on ResolvedStyle next to the color fields from
// text_stroke_color.go: TextStrokeWidth (points, 0 is none) here, and
// TextStrokeColor with TextStrokeColorSet there. The shorthand stores its
// color through setTextStrokeColorValue, so the color longhand and the
// shorthand share one storage. The op carrier is opExtra.TextStrokeWidth
// and opExtra.TextStrokeColor, resolved at emit time by withTextStroke.
//
// The -webkit-text-stroke-color longhand itself is owned by
// text_stroke_color.go (applyTextStrokeColorProps). This file owns the
// width longhand, the shorthand, and the paint carrier.

const (
	textStrokeProp      = "-webkit-text-stroke"
	textStrokeWidthProp = "-webkit-text-stroke-width"
)

// parseTextStrokeWidth reads a <line-width>. A negative length is invalid,
// matching upstream text_stroke.go:44-51.
func parseTextStrokeWidth(value string, fsize float64) (float64, bool) {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "-") {
		return 0, false
	}

	return parseOutlineWidth(trimmed, fsize)
}

// setTextStrokeWidth stores a valid width. A value that fails its grammar
// leaves the previous value in place.
func setTextStrokeWidth(style *ResolvedStyle, value string, fsize float64) {
	if width, ok := parseTextStrokeWidth(value, fsize); ok {
		style.TextStrokeWidth = width
	}
}

// parseTextStrokeShorthand classifies "<width> || <color>" tokens. A token
// that is neither, or a repeated kind, rejects the whole value. It writes
// nothing, so the cascade validator and the apply path share one grammar.
func parseTextStrokeShorthand(value string, fsize float64, current [3]float64) (
	float64, string, bool, bool,
) {
	var width float64

	var haveWidth bool

	var colorToken string

	var haveColor bool

	for _, token := range splitOutsideParens(value) {
		if parsed, parsedOK := parseTextStrokeWidth(token, fsize); parsedOK && !haveWidth {
			width, haveWidth = parsed, true

			continue
		}

		if _, parsedOK := parseUsedColor(token, current); parsedOK && !haveColor {
			colorToken, haveColor = token, true

			continue
		}

		return 0, "", false, false
	}

	if !haveWidth && !haveColor {
		return 0, "", false, false
	}

	return width, colorToken, haveColor, true
}

// validTextStrokeShorthandValue is the cascade-time dry run of
// parseTextStrokeShorthand, so a malformed later shorthand drops before the
// cascade picks a winner and the earlier valid winner stays in force.
func validTextStrokeShorthandValue(value string) bool {
	width, colorToken, haveColor, ok := parseTextStrokeShorthand(value, containValidateFontSize, [3]float64{})
	_ = width
	_ = colorToken
	_ = haveColor

	return ok
}

// applyTextStrokeShorthand sets both longhands from the shorthand value. The
// omitted longhand resets: no width token means width 0, no color token
// means the stroke color clears back to currentcolor (the fill). A refused
// value leaves both longhands untouched.
func applyTextStrokeShorthand(style *ResolvedStyle, value string, fsize float64) {
	width, colorToken, haveColor, ok := parseTextStrokeShorthand(value, fsize, style.Color)
	if !ok {
		return
	}

	style.TextStrokeWidth = width
	style.TextStrokeColor = [3]float64{}
	style.TextStrokeColorSet = false

	if haveColor {
		setTextStrokeColorValue(style, colorToken)
	}
}

// isTopLevelSpace reports whether char is a separator outside any
// parentheses.
func isTopLevelSpace(char rune, depth int) bool {
	return (char == ' ' || char == '\t' || char == '\n') && depth == 0
}

// splitOutsideParens splits on whitespace that is not inside parentheses,
// so rgb(0, 0, 255) stays one shorthand token.
func splitOutsideParens(value string) []string {
	var parts []string

	depth, start := 0, -1

	for pos, char := range value {
		switch {
		case char == '(':
			depth++
		case char == ')' && depth > 0:
			depth--
		}

		isSpace := isTopLevelSpace(char, depth)

		switch {
		case isSpace && start >= 0:
			parts = append(parts, value[start:pos])
			start = -1
		case !isSpace && start < 0:
			start = pos
		}
	}

	if start >= 0 {
		parts = append(parts, value[start:])
	}

	return parts
}

// withTextStroke records the stroke on a text op. A run with no stroke width
// pays nothing. The width scales with the engine scale, like letter
// spacing at the same emit site. The color resolves through
// resolvedTextStrokeColor in text_stroke_color.go: a stored stroke color
// wins, and an unset color follows the fill.
func withTextStroke(paintOp Op, style *ResolvedStyle, scale float64) Op {
	if style == nil || style.TextStrokeWidth <= 0 {
		return paintOp
	}

	extra := paintOp.detachedExtraCopy()
	extra.TextStrokeWidth = style.TextStrokeWidth * scale
	extra.TextStrokeColor = resolvedTextStrokeColor(style, [3]float64{paintOp.R, paintOp.G, paintOp.B})
	paintOp.opExtra = extra

	return paintOp
}

// TextStroke returns the glyph outline of a text op: its width in points and
// its resolved color. ok is false when the run has no stroke.
func (op Op) TextStroke() (float64, [3]float64, bool) {
	if op.opExtra == nil || op.opExtra.TextStrokeWidth <= 0 {
		return 0, [3]float64{}, false
	}

	return op.opExtra.TextStrokeWidth, op.opExtra.TextStrokeColor, true
}
