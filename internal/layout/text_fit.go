package layout

import (
	"math"
	"strconv"
	"strings"
)

const (
	textFitGrowKeyword = "grow"
)

// text-fit scaling, ported from the Blinkless module (text_fit.go and the
// declared_shapes.go grammar) and adapted to flat ResolvedStyle fields and
// collected inline items. The normalized declared value lives in
// ResolvedStyle.TextFit; applyTextFit runs on the inline items of one
// block instead of mutating text node styles before collection.

// textFitIterations bounds the re-measure loop. Glyph advances are close to
// linear in font size, so the second pass only trims rounding.
const textFitIterations = 3

// textFitSpec is a parsed text-fit value.
type textFitSpec struct {
	grow, shrink bool
	// limit is the scale cap as a ratio (1.5 for 150%), or 0 for none.
	limit float64
}

// parseTextFit reads the normalized declared value. The mode words
// consistent, per-line and per-line-all pick how several lines share one
// scale. A block with one text line has one scale, so they read the same.
func parseTextFit(value string) (textFitSpec, bool) {
	if value == "" || value == "none" {
		return textFitSpec{grow: false, shrink: false, limit: 0}, false
	}

	fields := strings.Fields(value)
	if len(fields) == 0 {
		return textFitSpec{grow: false, shrink: false, limit: 0}, false
	}

	spec := textFitSpec{grow: fields[0] == textFitGrowKeyword, shrink: fields[0] == "shrink", limit: 0}
	if !spec.grow && !spec.shrink {
		return textFitSpec{grow: false, shrink: false, limit: 0}, false
	}

	last := fields[len(fields)-1]
	if strings.HasSuffix(last, "%") {
		if number, err := strconv.ParseFloat(strings.TrimSuffix(last, "%"), 64); err == nil && number > 0 {
			spec.limit = number / percentScaleFactor
		}
	}

	return spec, true
}

// textFitTail checks the optional mode and percentage that follow the first
// keyword of text-fit.
func textFitTail(rest []string) bool {
	if len(rest) > 0 && (rest[0] == "consistent" || rest[0] == "per-line" || rest[0] == "per-line-all") {
		rest = rest[1:]
	}

	switch len(rest) {
	case 0:
		return true
	case 1:
		number, unit, ok := textFitNumberUnit(rest[0])

		return ok && unit == "%" && number >= 0
	}

	return false
}

// normalizeTextFit accepts
// `[ none | grow | shrink ] [ consistent | per-line | per-line-all ]? <percentage>?`.
// A lone none is the initial value and normalizes to "".
func normalizeTextFit(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 0 {
		return "", false
	}

	if fields[0] != "none" && fields[0] != textFitGrowKeyword && fields[0] != "shrink" {
		return "", false
	}

	if !textFitTail(fields[1:]) {
		return "", false
	}

	if len(fields) == 1 && fields[0] == "none" {
		return "", true
	}

	return strings.Join(fields, " "), true
}

// textFitNumberByte reports whether char may sit at index of a number.
func textFitNumberByte(char byte, index int) bool {
	return (char >= '0' && char <= '9') || char == '.' || (index == 0 && (char == '+' || char == '-'))
}

// textFitNumberUnit splits "12.5px" into its number and lowercase unit.
func textFitNumberUnit(token string) (float64, string, bool) {
	token = strings.ToLower(token)
	end := 0

	for end < len(token) && textFitNumberByte(token[end], end) {
		end++
	}

	number, err := strconv.ParseFloat(token[:end], 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, "", false
	}

	return number, token[end:], true
}

// textFitScale searches for the font-size scale at which the items fill
// contentW. It returns 1 when the declaration asks for no change. The loop
// follows the upstream textFitSize search translated from an absolute size
// to a multiplier, applied per item so mixed item sizes keep their ratio.
//
//nolint:cyclop // textFitScale keeps its decision branches together
func (e *engine) textFitScale(spec textFitSpec, items []inlineItem, contentW float64) float64 {
	scale := 1.0

	for range textFitIterations {
		width := e.textFitItemsWidth(items, scale)
		if width <= 0 {
			return 1
		}

		ratio := contentW / width
		if (ratio < 1 && !spec.shrink) || (ratio > 1 && !spec.grow) || (ratio > 0.9999 && ratio < 1.0001) {
			break
		}

		next := scale * ratio
		if ratio < 1 {
			next *= 0.9999 // stay on the fitting side of rounding
		}

		if spec.limit > 0 && ratio < 1 {
			next = max(next, spec.limit)
		}

		if spec.limit > 0 && ratio > 1 {
			next = min(next, spec.limit)
		}

		scale = next
	}

	return scale
}

// textFitItemsWidth measures every item at the candidate scale through the
// same inlineTextWidth and measureTextFace path collection uses. Probes are
// stack copies of each item style with only FontSize scaled.
func (e *engine) textFitItemsWidth(items []inlineItem, scale float64) float64 {
	total := 0.0

	for idx := range items {
		item := &items[idx]
		probe := *item.style
		probe.FontSize = item.style.FontSize * scale
		total += item.marginL + e.inlineTextWidth(
			transformInlineText(item.text, probe.TextTransform), &probe, item.chrome) + item.marginR
	}

	return total
}

// applyTextFit scales the font of a block whose inline items are plain text
// so the whole text fits one line of the content box. For text-fit: shrink
// a line wider than the box gets a smaller font. For grow a narrower line
// gets a larger one. A percentage caps the scale: shrink stops at that
// fraction of the font, grow at that multiple. Each scaled item gets one
// cloned style so shared resolved styles are never mutated. A block holding
// images, block boxes, forced breaks or vertical writing runs keeps its
// declared font size.
//
//nolint:cyclop // applyTextFit keeps its decision branches together
func (e *engine) applyTextFit(items []inlineItem, blockStyle *ResolvedStyle, contentW float64) {
	if len(items) == 0 || blockStyle == nil || contentW <= 0 {
		return
	}

	spec, ok := parseTextFit(blockStyle.TextFit)
	if !ok {
		return
	}

	hasInk := false

	for idx := range items {
		item := &items[idx]
		if item.style == nil || item.img || item.blockBox != nil || item.forceBreak ||
			isVerticalWritingMode(item.style.WritingMode) {
			return
		}

		if strings.TrimSpace(item.text) != "" {
			hasInk = true
		}
	}

	if !hasInk {
		return
	}

	scale := e.textFitScale(spec, items, contentW)
	if scale == 1 || scale <= 0 {
		return
	}

	for idx := range items {
		item := &items[idx]
		cloned := *item.style
		cloned.FontSize = item.style.FontSize * scale

		// Keep any chrome contribution to the item height fixed while the
		// line-height part follows the scaled font.
		heightDelta := item.h - lineHeightOf(item.style)*e.scale

		item.style = &cloned
		item.w = e.inlineTextWidth(transformInlineText(item.text, cloned.TextTransform), &cloned, item.chrome)
		item.h = lineHeightOf(&cloned)*e.scale + heightDelta
	}
}
