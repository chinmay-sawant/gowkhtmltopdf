package layout

import (
	"strings"
	"unicode/utf8"
)

const (
	fadeHalfDivisor        = 2
	fadeMinAlpha           = 0.02
	fadeFullAlphaThreshold = 0.999
)

// Phase 98 tail helpers for the five text-line properties whose consumers
// sit in shared inline files: hanging-punctuation force-end packing,
// text-spacing-trim leading trim, line-break strict/loose/normal/auto
// chunk adjustment, and text-overflow fade. Each helper is called from
// the one hook that owns its packing or paint decision; all of the
// bounded logic lives here so the shared files keep tiny diffs.

// forceEndPackCredit returns the hanging credit (the trailing closing
// punctuation advance) that lets an item stay on the current line under
// hanging-punctuation:force-end, or 0 when no credit applies.
//
// The packing distinction versus allow-end: allow-end only shifts the
// aligned width at emit time, so the packer counts the punctuation at
// full advance and wraps the item when it overflows. Force-end may hang
// during packing too. The credit applies only when the overflow is no
// larger than the punctuation advance and the item would end the line
// (no following item, a forced break follows, or the following item
// does not fit after this one at full advance). A mid-line punctuation
// mark never earns the credit.
//
//nolint:cyclop // forceEndPackCredit keeps its decision branches together
func (e *engine) forceEndPackCredit(items []inlineItem, idx int, lineAdv, adv, lineW float64) float64 {
	if idx < 0 || idx >= len(items) {
		return 0
	}

	item := &items[idx]
	if item.img || item.blockBox != nil || item.forceBreak || item.text == "" || item.style == nil {
		return 0
	}

	if !hangingPunctuationHas(item.style.HangingPunctuation, "force-end") {
		return 0
	}

	trimmed := strings.TrimRight(item.text, " \t")
	if trimmed == "" {
		return 0
	}

	r, _ := utf8.DecodeLastRuneInString(trimmed)
	if !isHangingClosePunct(r) {
		return 0
	}

	credit := e.measureRuneFace(r, item.style)
	if credit <= 0 || lineAdv+adv-lineW > credit+inlineFitEpsilon {
		return 0
	}

	if next := idx + 1; next < len(items) && !items[next].forceBreak {
		nextAdv := items[next].marginL + items[next].w + items[next].marginR
		if lineAdv+adv+nextAdv <= lineW+inlineFitEpsilon {
			return 0 // punctuation would sit mid-line, not at the hanging end
		}
	}

	return credit
}

// isTextSpacingTrimLeadingRune reports whether r is a line-start rune
// that text-spacing-trim may hang by half its advance: fullwidth opening
// punctuation, plus the ideographic space U+3000 that can survive at a
// line start under preserved whitespace.
func isTextSpacingTrimLeadingRune(r rune) bool {
	return isFullwidthOpenPunct(r) || r == '\u3000'
}

// lineBreakAdjustChunk moves a split point earlier when the bounded
// line-break table forbids a break at node in runes. It runs only for
// overflow splits (the caller excludes the word-break:break-all /
// line-break:anywhere grapheme path), so anywhere stays unconditional.
//
// The table is a lite subset of UAX 14 pair rules keyed by the existing
// rune classes, not the full Line_Break property table (roughly forty
// classes over thousands of ranges) and not rules LB9-LB31. Tiers:
// strict forbids breaks before closing punctuation, nonstarters, and
// the stricter Japanese set (prolonged sound mark, iteration marks,
// small squared forms); normal and auto forbid before closing
// punctuation and nonstarters; loose forbids only before closing
// punctuation. Every non-anywhere tier forbids a break right after
// opening punctuation.
func lineBreakAdjustChunk(style *ResolvedStyle, runes []rune, node int) int {
	if style == nil || node <= 1 || node >= len(runes) {
		return node
	}

	mode := strings.ToLower(strings.TrimSpace(style.LineBreak))
	if mode == overflowWrapAnywhere || mode == "unconditional" {
		return node
	}

	for node > 1 && node < len(runes) &&
		(lineBreakForbidsBefore(mode, runes[node]) || isLineBreakOpenPunct(runes[node-1])) {
		node--
	}

	return node
}

func lineBreakForbidsBefore(mode string, runeVal rune) bool {
	if isLineBreakClosePunct(runeVal) {
		return true
	}

	if mode == "loose" {
		return false
	}

	if isLineBreakNonstarterPunct(runeVal) {
		return true
	}

	if mode == containValueStrict && isLineBreakStrictExtraPunct(runeVal) {
		return true
	}

	return false
}

// isLineBreakClosePunct is the bounded CL/CP/EX/IS set: East Asian
// closing punctuation plus the ASCII closing and terminal marks.
func isLineBreakClosePunct(r rune) bool {
	switch r {
	case '。', '、', '！', '？', '：', '；', '）', '］', '｝', '｣', '」', '』',
		'〉', '》', '】', '〕',
		')', ']', '}', '.', ',', '!', '?', ':', ';', '%':
		return true
	default:
		return false
	}
}

// isLineBreakNonstarterPunct is the small-kana nonstarter set.
func isLineBreakNonstarterPunct(r rune) bool {
	switch r {
	case 'ぁ', 'ぃ', 'ぅ', 'ぇ', 'ぉ', 'っ', 'ゃ', 'ゅ', 'ょ', 'ゎ', 'ゕ', 'ゖ',
		'ァ', 'ィ', 'ゥ', 'ェ', 'ォ', 'ッ', 'ャ', 'ュ', 'ョ', 'ヮ', 'ヵ', 'ヶ',
		'ㇰ', '㇭', '㇮', '㇯', 'ㇵ', 'ㇶ', 'ㇷ', 'ㇸ', 'ㇹ', 'ㇺ', 'ㇻ', 'ㇼ',
		'ㇽ', 'ㇾ', 'ㇿ':
		return true
	default:
		return false
	}
}

// isLineBreakStrictExtraPunct adds the marks only the strict tier keeps
// off a line start: prolonged sound mark, iteration marks, middle dot.
func isLineBreakStrictExtraPunct(r rune) bool {
	switch r {
	case 'ー', '々', 'ゝ', 'ゞ', 'ヽ', 'ヾ', '・':
		return true
	default:
		return false
	}
}

// isLineBreakOpenPunct is the bounded OP set: a break must not land
// right after one of these.
func isLineBreakOpenPunct(r rune) bool {
	if isFullwidthOpenPunct(r) {
		return true
	}

	switch r {
	case '(', '[', '{', '‘', '“', '‹', '«':
		return true
	default:
		return false
	}
}

// textOverflowFadeKeyword is the fade form of text-overflow. Upstream
// rejects it (applyAdvancedProps takes only clip, ellipsis and quoted
// strings; textOverflowMarker returns false for it), so the local
// setter and cascade gate accept it and this file consumes it.
const textOverflowFadeKeyword = "fade"

// fadeZoneEm is the width before the right edge over which the fade
// alpha ramps from opaque to transparent: two em, the lite bound for
// this consumer (wide enough that the ramp spans several glyphs at
// common text sizes). Glyphs past the edge are truncated first, so
// no fully transparent text reaches the PDF text layer.
const fadeZoneEm = 2.0

// applyTextOverflowFade truncates an overflowing item at the avail
// edge (no marker, unlike ellipsis) and reports whether the faded
// emitter should paint it. It mirrors applyEllipsis in
// inline_paint.go, including the lite assumption that the item starts
// at the containing block's content edge. Vertical writing and text
// shadow runs keep the normal path so their extra paint passes stay
// consistent.
func (e *engine) applyTextOverflowFade(item *inlineItem) bool {
	if item == nil || item.style == nil || item.text == "" {
		return false
	}

	if item.style.TextOverflow != textOverflowFadeKeyword {
		return false
	}

	if isVerticalWritingMode(item.style.WritingMode) || item.style.TextShadowSet {
		return false
	}

	avail, ok := e.ellipsisAvail(item)
	if !ok || avail < minEllipsisAvail {
		return false
	}

	totalW := e.measureTextFace(item.text, item.style)
	if totalW <= avail+0.5 {
		return false // fits: no fade, paint normally
	}

	trimmed := e.truncateForEllipsis(item.text, avail, item.style)
	item.text = trimmed
	item.w = e.inlineTextWidth(trimmed, item.style, item.chrome)

	return true
}

// fadeAlphaFor samples the right-edge ramp at a glyph center: opaque
// before the fade zone, linear to zero at the avail edge.
func fadeAlphaFor(center, avail, zone float64) float64 {
	if zone <= 0 || avail <= 0 {
		return 1
	}

	if center <= avail-zone {
		return 1
	}

	alpha := (avail - center) / zone
	if alpha < 0 {
		return 0
	}

	if alpha > 1 {
		return 1
	}

	return alpha
}

// emitFadedTextRuns paints an item already truncated by
// applyTextOverflowFade as one op per rune, each carrying the constant
// alpha the ramp gives its center. Per-op constant alpha is the
// carrier the PDF writer already supports (SetGroupOpacity per
// distinct value in paint.go, FillAlpha in the raster adapter), so no
// soft-mask group is needed for a single run. Returns the end cursor
// and the painted span, mirroring emitInlineFaceRuns.
//
//nolint:cyclop,funlen // emitFadedTextRuns keeps its decision branches together
func (e *engine) emitFadedTextRuns(
	item *inlineItem, leftX, baseline, size, ascent, descent float64,
) (float64, float64) {
	avail, ok := e.ellipsisAvail(item)
	if !ok {
		avail = item.w
	}

	face := e.font
	if run, primary := e.primaryFaceRun(item.text, item.style); primary {
		face = run.face
	} else if styled := e.faceFor(item.style); styled != nil {
		face = styled
	}

	shaped := transformInlineText(stripSoftHyphens(item.text), item.style.TextTransform)
	paintSize := size
	paintBaseline := baseline

	if scText, sc := synthesizeSmallCapsText(item.style, shaped); sc != 1 {
		shaped = scText
		paintSize = size * sc
	}

	if posScale, posShift := synthesizePositionAdjust(item.style, paintSize); posScale != 1 || posShift != 0 {
		paintSize *= posScale
		paintBaseline += posShift
	}

	scaleRatio := 1.0
	if size > 0 && paintSize != size {
		scaleRatio = paintSize / size
	}

	zone := paintSize * fadeZoneEm
	child := item.style.Color
	penX := leftX
	cum := 0.0

	var prev rune

	for _, shapedRune := range shaped {
		runeW := e.measureRuneFace(shapedRune, item.style) * scaleRatio
		gap := 0.0

		if prev != 0 {
			gap = textAutospaceGap(item.style, prev, shapedRune, item.style.FontSize*e.scale)
		}

		center := cum + gap + runeW/fadeHalfDivisor
		alpha := fadeAlphaFor(center, avail, zone)

		if alpha > fadeMinAlpha {
			textOp := Op{ //nolint:exhaustruct // intentional zero fields
				Kind: OpText, X: penX + gap, Y: paintBaseline, W: runeW, H: item.h,
				Text: string(shapedRune), Font: face, Size: paintSize,
				InkDescent:    descent,
				LetterSpacing: item.style.LetterSpacing * e.scale,
				Bold:          item.style.FontWeight >= fontWeightBoldValue,
				R:             child[0], G: child[1], B: child[2],
				RotateDeg: inlineRunRotation(item.style, string(shapedRune)),
			}
			if alpha < fadeFullAlphaThreshold {
				textOp.Alpha = alpha
			}

			e.add(withTextStroke(decorateTextOp(textOp, item.style), item.style, e.scale))
		}

		penX += gap + runeW
		cum += gap + runeW
		prev = shapedRune
	}

	if item.href != "" && cum > 0 {
		e.add((Op{ //nolint:exhaustruct // intentional zero fields
			Kind: OpLinkURI, X: leftX, Y: baseline - ascent, W: cum,
			H: ascent + descent,
		}).withURI(item.href))
	}

	return penX, cum
}
