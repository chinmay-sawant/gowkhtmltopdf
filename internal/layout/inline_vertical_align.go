package layout

import (
	"strconv"
	"strings"
)

// vertical-align keyword spellings and the proportional sub/super shifts. A
// positive shift raises a run from the baseline; every consumer subtracts it.
const (
	verticalAlignSub   = "sub"
	verticalAlignSuper = "super"

	verticalAlignSubRatio   = 0.2
	verticalAlignSuperRatio = 0.4

	// hangingAscentRatio scales a font ascent to its hanging baseline
	// offset above alphabetic (no face exposes a hanging metric).
	hangingAscentRatio = 0.8
)

// alignedInlineTop is the canvas Y of an atomic inline box (image or
// inline-block). Keywords match CSS vertical-align; a length shift raises
// (positive) or lowers (negative) a baseline-aligned box.
func (e *engine) alignedInlineTop(item *inlineItem, lineY, lineH, baseline float64) float64 {
	if item.style == nil {
		return baseline - item.h
	}

	switch item.style.VerticalAlign {
	case cssVerticalAlignTop:
		return lineY
	case cssVerticalAlignMiddle:
		return lineY + (lineH-item.h)/2
	case cssVerticalAlignBottom:
		return lineY + lineH - item.h
	default:
		return baseline - applyBaselineSourceAscent(item, item.h) - e.scalePt(e.effectiveVerticalAlignShift(item.style))
	}
}

// effectiveVerticalAlignShift maps vertical-align keywords and lengths to a
// pt shift where positive raises. Handles sub/super and % of line-height
// in addition to plain <length> stored in VerticalAlignShift.
func (e *engine) effectiveVerticalAlignShift(style *ResolvedStyle) float64 {
	if style == nil {
		return 0
	}

	switch strings.ToLower(strings.TrimSpace(style.VerticalAlign)) {
	case verticalAlignSub:
		return style.FontSize * -verticalAlignSubRatio
	case verticalAlignSuper:
		return style.FontSize * verticalAlignSuperRatio
	}
	// If VerticalAlign looks like a percent (e.g. "50%"), compute against
	// line-height per CSS spec.
	if pct := strings.TrimSpace(style.VerticalAlign); strings.HasSuffix(pct, "%") {
		if percent, ok := parsePercent(pct); ok {
			lineH := lineHeightOf(style)

			return lineH * percent / oneHundred
		}
	}

	return style.VerticalAlignShift + e.alignmentBaselineShift(style) + e.baselineShiftValue(style)
}

// effectiveVerticalAlignShiftInBox is effectiveVerticalAlignShift with the
// parent-relative hanging rule: alignment-baseline: hanging aligns the
// child's hanging baseline with the containing box's hanging baseline, so
// the shift is 0.8 * (parent ascent - child ascent) instead of the child's
// own hanging offset. Every other case falls back to the plain shift.
// Mirrors upstream Blinkless effectiveVerticalAlignShiftInBox.
func (e *engine) effectiveVerticalAlignShiftInBox(style *ResolvedStyle, boxNode *box) float64 {
	if style == nil {
		return 0
	}

	if boxNode != nil && boxNode.style != nil && boxNode.style != style {
		va := strings.ToLower(strings.TrimSpace(style.VerticalAlign))
		if va == "" || va == baselineName {
			if strings.EqualFold(strings.TrimSpace(style.AlignmentBaseline), dominantBaselineHanging) {
				parentAscent, _, _ := e.baselineFontMetrics(boxNode.style)
				childAscent, _, _ := e.baselineFontMetrics(style)

				return style.VerticalAlignShift + e.baselineShiftValue(style) +
					hangingAscentRatio*(parentAscent-childAscent)
			}
		}
	}

	return e.effectiveVerticalAlignShift(style)
}

// Baseline selector spellings and fallbacks for the metric shift table below.
// Alphabetic, ideographic, and middle reuse the initial-letter and
// vertical-align constants (same CSS keywords).
const (
	baselineAuto                 = "auto"
	baselineName                 = namedFlowKeywordBaseline
	baselineCentral              = "central"
	baselineMath                 = "mathematical"
	baselineBeforeEdge           = "text-before-edge"
	baselineBeforeEdgeAlt        = "before-edge"
	baselineAfterEdge            = "text-after-edge"
	baselineAfterEdgeAlt         = "after-edge"
	baselineHalfDivisor          = 2
	baselineFallbackFontSize     = 12
	baselineXHeightFallbackRatio = 0.5

	dominantBaselineHanging = initialLetterAlignHanging
)

// dominantBaselineHangingRatio is the hanging-baseline rise above alphabetic
// as a fraction of font size: Chrome aligns a 16px hanging run about 5px
// above alphabetic (5/16). Faces expose no hanging metric, so the fixed
// ratio stands in for it.
const dominantBaselineHangingRatio = 0.3125

// baselineFontMetrics returns the ascent, descent, and x-height behind style
// in style points, with print fallbacks when the face or its metrics are
// missing. Ascent sits above alphabetic, descent below it.
func (e *engine) baselineFontMetrics(style *ResolvedStyle) (float64, float64, float64) {
	size := style.FontSize
	if size <= 0 {
		size = baselineFallbackFontSize
	}

	face := e.faceFor(style)
	if face == nil || face.UnitsPerEm() <= 0 {
		return size * fallbackAscentRatio, size * fallbackDescentRatio, size * baselineXHeightFallbackRatio
	}

	upem := float64(face.UnitsPerEm())
	ascent := float64(face.Ascent()) / upem * size

	if ascent < 0 {
		ascent = 0
	}

	descent := float64(-face.Descent()) / upem * size

	if descent < 0 {
		descent = 0
	}

	xHeight := float64(face.XHeight()) / upem * size

	if xHeight <= 0 {
		xHeight = size * baselineXHeightFallbackRatio
	}

	return ascent, descent, xHeight
}

// baselineShiftFromMetrics maps one baseline selector to a pt shift where
// positive raises above alphabetic. Alphabetic is the zero reference.
// Ideographic sits one descent below alphabetic, central halves the em box,
// middle and mathematical halve the x-height, and the before/after edges sit
// at ascent/descent. Selectors outside the table pin to alphabetic (0).
func (e *engine) baselineShiftFromMetrics(style *ResolvedStyle, selector string) float64 {
	switch selector {
	case "", baselineAuto, initialLetterAlignAlpha, baselineName:
		return 0
	case dominantBaselineHanging:
		return style.FontSize * dominantBaselineHangingRatio
	}

	ascent, descent, xHeight := e.baselineFontMetrics(style)

	switch selector {
	case initialLetterAlignIdeo:
		return -descent
	case baselineCentral:
		return (ascent - descent) / baselineHalfDivisor
	case cssVerticalAlignMiddle, baselineMath:
		return xHeight / baselineHalfDivisor
	case baselineBeforeEdge, baselineBeforeEdgeAlt:
		return ascent
	case baselineAfterEdge, baselineAfterEdgeAlt:
		return -descent
	default:
		return 0
	}
}

// alignmentBaselineShift maps alignment-baseline, deferring to
// dominant-baseline when alignment-baseline is auto or baseline. It applies
// only when vertical-align is the baseline default.
//
//nolint:cyclop // alignmentBaselineShift keeps its decision branches together
func (e *engine) alignmentBaselineShift(style *ResolvedStyle) float64 {
	if style == nil {
		return 0
	}

	va := style.VerticalAlign
	if va != "" && va != baselineName {
		switch strings.ToLower(strings.TrimSpace(va)) {
		case baselineName, "":
			// Baseline default: the alignment baseline applies.
		default:
			return 0
		}
	}

	alignBase := style.AlignmentBaseline
	if alignBase == "" || alignBase == baselineAuto || alignBase == baselineName {
		db := style.DominantBaseline
		if db == "" || db == baselineAuto {
			return 0
		}

		return e.baselineShiftFromMetrics(style, strings.ToLower(strings.TrimSpace(db)))
	}

	switch selector := strings.ToLower(strings.TrimSpace(alignBase)); selector {
	case "", "auto", baselineName:
		return e.baselineShiftFromMetrics(style, strings.ToLower(strings.TrimSpace(style.DominantBaseline)))
	default:
		return e.baselineShiftFromMetrics(style, selector)
	}
}

func parsePercent(value string) (float64, bool) {
	trimmed := strings.TrimSpace(value)
	if !strings.HasSuffix(trimmed, "%") {
		return 0, false
	}

	num := strings.TrimSpace(strings.TrimSuffix(trimmed, "%"))
	parsed, err := strconv.ParseFloat(num, 64)

	if err != nil {
		return 0, false
	}

	return parsed, true
}
