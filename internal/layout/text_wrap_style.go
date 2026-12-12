package layout

// text-wrap-style: avoid-short-last-line consumer. Upstream Blinkless
// internal/layout/inline_balance.go:14 defines the keyword and
// inline_balance.go:237-290 the can-apply gate plus width search; its
// accepted-value gate is style_value_accept.go:382 (longhand only: the
// text-wrap shorthand set is auto/balance/stable upstream, and the local
// shorthand validator in style_linebreak_valid.go keeps that shape).
//
// The width search is the same orphan fix prettyLineWidth already runs:
// pack greedily, and when the last line holds one word, scan narrower for
// the widest width that keeps the line count with at least
// prettyMinLastWords words on the last line. Upstream keeps a separate
// avoidShortLineWidth over its prettyPackLines stat list; the local
// prettyPackStats counter is the same greedy pack, so this file delegates
// to prettyLineWidth instead of duplicating the scan.

const textWrapStyleAvoidShort = "avoid-short-last-line"

// avoidShortCanApply reports whether a block's paragraphs may use
// avoid-short-last-line wrapping: no active floats, no line clamp, no
// first-line indent, and no nowrap mode. Mirrors prettyCanApply and
// upstream avoidShortCanApply (inline_balance.go:241).
func avoidShortCanApply(floats *floatState, clampLimit int, blockStyle *ResolvedStyle) bool {
	if blockStyle == nil || clampLimit != 0 || blockStyle.TextIndent != 0 ||
		blockStyle.TextWrapStyle != textWrapStyleAvoidShort || textWrapStyleNowrap(blockStyle) {
		return false
	}

	return floats == nil || (!floats.hasLeft && !floats.hasRight)
}

// avoidShortLineWidth returns the narrower break width that avoids a short
// last line, or 0 when greedy wrapping already ends well. Same search as
// prettyLineWidth (see the file comment); kept as its own entry point so
// the inline pack hook names the style value it serves.
func avoidShortLineWidth(items []inlineItem, contentW, epsilon float64) float64 {
	return prettyLineWidth(items, contentW, epsilon)
}
