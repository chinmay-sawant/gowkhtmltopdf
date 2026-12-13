package layout

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	minHyphenRunCount = 2
)

const (
	noEllipsisKeyword = "no-ellipsis"
)

const (
	hyphenationManual      = "manual"
	defaultHyphenateWord   = 5
	defaultHyphenateBefore = 2
	defaultHyphenateAfter  = 2
	hyphenationPercentBase = 100
)

// hyphenationAllowed reports whether soft-hyphen breaks may fire for style.
// hyphens:none suppresses SHY breaks; manual and auto both honor authored SHY
// (true dictionary auto is out of this batch).
func hyphenationAllowed(style *ResolvedStyle) bool {
	if style == nil {
		return true // CSS initial hyphens:manual
	}

	switch style.Hyphens {
	case cssDisplayNone:
		return false
	case hyphenationManual, "auto", "":
		return true
	default:
		return true
	}
}

func hyphenateCharacterOf(style *ResolvedStyle) string {
	if style == nil || style.HyphenateCharacter == "" || style.HyphenateCharacter == "auto" {
		return "-"
	}

	// A marker with a space can only be a malformed multi-token value that
	// reached the style layer (the wave-3 setter strips quotes without
	// validating); fall back to "-" instead of emitting the bogus tokens.
	if strings.Contains(style.HyphenateCharacter, " ") {
		return "-"
	}

	return style.HyphenateCharacter
}

func hyphenateLimitWord(style *ResolvedStyle) int {
	if style == nil || style.HyphenateLimitMinWord <= 0 {
		return defaultHyphenateWord
	}

	return style.HyphenateLimitMinWord
}

func hyphenateLimitBefore(style *ResolvedStyle) int {
	if style == nil || style.HyphenateLimitMinBefore <= 0 {
		return defaultHyphenateBefore
	}

	return style.HyphenateLimitMinBefore
}

func hyphenateLimitAfter(style *ResolvedStyle) int {
	if style == nil || style.HyphenateLimitMinAfter <= 0 {
		return defaultHyphenateAfter
	}

	return style.HyphenateLimitMinAfter
}

// hyphenateZoneWidth is the trailing slack that must remain for a SHY break
// to be preferred (hyphenate-limit-zone). Zero means any slack is fine.
func (e *engine) hyphenateZoneWidth(style *ResolvedStyle, lineW float64) float64 {
	if style == nil {
		return 0
	}

	if style.HyphenateLimitZonePct >= 0 {
		return lineW * style.HyphenateLimitZonePct / hyphenationPercentBase
	}

	if style.HyphenateLimitZonePt > 0 {
		return e.scalePt(style.HyphenateLimitZonePt)
	}

	return 0
}

// shyBreakIndex picks a soft-hyphen split that fits remainW, honors
// hyphenate-limit-chars, and (when zone > 0) keeps leftover slack inside the
// zone. Returns the rune index of the SHY (exclusive end of left piece) or -1.
//
//nolint:cyclop,nestif // soft-hyphen selection combines width, zone, and limit rules
func (e *engine) shyBreakIndex(
	text string, style *ResolvedStyle, remainW, lineW float64,
) int {
	if !hyphenationAllowed(style) || text == "" || style == nil {
		return -1
	}

	runes := []rune(text)
	hyphen := hyphenateCharacterOf(style)
	hyphenW := 0.0

	for _, r := range hyphen {
		hyphenW += e.measureRuneFace(r, style)
	}

	minWord := hyphenateLimitWord(style)
	minBefore := hyphenateLimitBefore(style)
	minAfter := hyphenateLimitAfter(style)
	zone := e.hyphenateZoneWidth(style, lineW)

	letterCount := countLetters(runes)
	if letterCount < minWord {
		return -1
	}

	best := -1
	width := 0.0

	for runeIndex, candidate := range runes {
		if candidate == softHyphenRune {
			before := countLetters(runes[:runeIndex])
			after := countLetters(runes[runeIndex+1:])

			if before >= minBefore && after >= minAfter {
				leftW := width + hyphenW
				if leftW <= remainW+inlineFitEpsilon {
					slack := remainW - leftW
					if zone <= 0 || slack <= zone+inlineFitEpsilon {
						best = runeIndex
					}
				}
			}
			// SHY itself has zero advance.
			continue
		}

		width += e.measureRuneFace(candidate, style)
		em := style.FontSize * e.scale

		if runeIndex > 0 {
			width += textAutospaceGap(style, runes[runeIndex-1], candidate, em)
		}
	}

	return best
}

func countLetters(runes []rune) int {
	letters := 0

	for _, candidate := range runes {
		if candidate != softHyphenRune && unicode.IsLetter(candidate) {
			letters++
		}
	}

	return letters
}

// applyBlockEllipsisMarker rewrites the trailing clamp ellipsis that
// inline.go appends to a line cut by line-clamp/max-lines into the marker
// block-ellipsis names. The default (unset or ellipsis) already appended
// the single U+2026 character, so it is kept; no-ellipsis drops it and a
// string replaces it. This runs once per packed line, gates on the suffix
// check, and only allocates when a custom marker actually replaces text.
func applyBlockEllipsisMarker(item *inlineItem) {
	if item == nil || item.style == nil || item.style.CustomProps == nil {
		return
	}

	if !strings.HasSuffix(item.text, "…") {
		return
	}

	switch marker := item.style.CustomProps[blockEllipsisCustomKey]; marker {
	case "", textOverflowEllipsis:
		// Default U+2026 already appended by the clamp path.
	case noEllipsisKeyword:
		item.text = strings.TrimSuffix(item.text, "…")
	default:
		item.text = strings.TrimSuffix(item.text, "…") + blockEllipsisString(marker)
	}
}

// blockEllipsisString removes the quotes and backslash escapes of one
// quoted block-ellipsis string (upstream fragUnquote).
func blockEllipsisString(text string) string {
	if len(text) < minHyphenRunCount {
		return text
	}

	var out strings.Builder

	out.Grow(len(text) - minHyphenRunCount)

	for i := 1; i < len(text)-1; i++ {
		if text[i] == '\\' && i+1 < len(text)-1 {
			i++
		}

		out.WriteByte(text[i])
	}

	return out.String()
}

// blockEllipsisLineLimit returns the line count that fits inside a fixed-height
// clipping box when block-ellipsis is explicitly set (ellipsis or a string)
// without line-clamp or max-lines. Returns 0 when not applicable.
func (e *engine) blockEllipsisLineLimit(boxNode *box) int {
	if boxNode == nil || boxNode.style == nil || boxNode.style.CustomProps == nil {
		return 0
	}

	style := boxNode.style
	if !hasExplicitBlockEllipsis(style) || !blockEllipsisOverflowClips(style) {
		return 0
	}

	limit, ok := fixedBlockEllipsisHeight(style)
	if !ok {
		return 0
	}

	if limit <= 0 {
		return 1
	}

	lineH := lineHeightOf(style)
	if lineH <= 0 {
		return 0
	}

	n := int(math.Floor(limit/lineH + continueLimitEpsilon))
	if n < 1 {
		n = 1
	}

	return n
}

func hasExplicitBlockEllipsis(style *ResolvedStyle) bool {
	be := style.CustomProps[blockEllipsisCustomKey]

	return be != "" && be != noEllipsisKeyword
}

func blockEllipsisOverflowClips(style *ResolvedStyle) bool {
	return style.Overflow == overflowHidden || style.Overflow == overflowClip ||
		style.OverflowY == overflowHidden || style.OverflowY == overflowClip
}

func fixedBlockEllipsisHeight(style *ResolvedStyle) (float64, bool) {
	limit := -1.0

	if style.Height >= 0 && style.HeightPercent < 0 {
		limit = style.Height
	}

	if style.MaxHeight >= 0 && style.MaxHeightPercent < 0 && (limit < 0 || style.MaxHeight < limit) {
		limit = style.MaxHeight
	}

	if limit < 0 {
		return 0, false
	}

	if style.BoxSizing == "border-box" {
		limit -= style.PaddingTop + style.PaddingBottom +
			style.BorderTop.Width + style.BorderBottom.Width
	}

	return limit, true
}

// lineEndsWithHyphen reports that the packed line finished with a hyphenation
// character (used for hyphenate-limit-lines consecutive tracking).
func lineEndsWithHyphen(line []inlineItem) bool {
	for idx := len(line) - 1; idx >= 0; idx-- {
		applyBlockEllipsisMarker(&line[idx])

		text := strings.TrimRight(line[idx].text, " ")
		if text == "" {
			continue
		}

		hyphen := hyphenateCharacterOf(line[idx].style)
		if hyphen != "" && strings.HasSuffix(text, hyphen) {
			return true
		}

		return false
	}

	return false
}

// maybeSplitHyphen splits item at a fitting soft hyphen. Returns nil when no
// SHY break applies.
func (e *engine) maybeSplitHyphen(item inlineItem, remainW, lineW float64) []inlineItem {
	if item.img || item.blockBox != nil || item.forceBreak || item.text == "" || item.noSplit {
		return nil
	}

	idx := e.shyBreakIndex(item.text, item.style, remainW, lineW)
	if idx < 0 {
		return nil
	}

	runes := []rune(item.text)
	hyphen := hyphenateCharacterOf(item.style)
	left := string(runes[:idx]) + hyphen
	right := string(runes[idx+1:])

	if strings.TrimSpace(right) == "" {
		return nil
	}

	return e.chunkParts(item, []string{left, right})
}

// stripSoftHyphens removes U+00AD for paint/measure when hyphens:none (SHY
// must not render and must not create breaks).
func stripSoftHyphens(text string) string {
	if !strings.ContainsRune(text, softHyphenRune) {
		return text
	}

	return strings.Map(func(r rune) rune {
		if r == softHyphenRune {
			return -1
		}

		return r
	}, text)
}

// hangingPunctuationFirstWidth returns the advance of a leading opening
// punctuation mark when hanging-punctuation:first is set.
func (e *engine) hangingPunctuationFirstWidth(style *ResolvedStyle, text string) float64 {
	if style == nil || text == "" {
		return 0
	}

	if !hangingPunctuationHas(style.HangingPunctuation, "first") {
		return 0
	}

	r := []rune(text)[0]
	if !isHangingOpenPunct(r) {
		return 0
	}

	return e.measureRuneFace(r, style)
}

func hangingPunctuationHas(val, flag string) bool {
	if val == "" || val == cssDisplayNone {
		return false
	}

	for _, tok := range strings.Fields(val) {
		if tok == flag {
			return true
		}
	}

	return false
}

// hangingPunctuationTrailingWidth returns the advance of a trailing
// closing punctuation mark when the flag set hangs line ends: allow-end
// and force-end hang on every line, last hangs only on the final line
// (CSS Text hanging-punctuation). The caller subtracts it from the
// aligned width, mirroring hangingPunctuationFirstWidth at the start:
// on right, center and justified lines the closing ink then sits past
// the line end by its advance. allow-end versus force-end packing
// differences (whether the mark may overflow during line breaking)
// are not modeled; both consume here with the same emit math.
func (e *engine) hangingPunctuationTrailingWidth(style *ResolvedStyle, text string, lastLine bool) float64 {
	if style == nil || text == "" {
		return 0
	}

	if !hangingPunctuationTrailingEnabled(style.HangingPunctuation, lastLine) {
		return 0
	}

	r, _ := utf8.DecodeLastRuneInString(text)
	if !isHangingClosePunct(r) {
		return 0
	}

	return e.measureRuneFace(r, style)
}

func hangingPunctuationTrailingEnabled(val string, lastLine bool) bool {
	if hangingPunctuationHas(val, "allow-end") || hangingPunctuationHas(val, "force-end") {
		return true
	}

	return lastLine && hangingPunctuationHas(val, "last")
}

func isHangingClosePunct(r rune) bool {
	switch r {
	case '"', '\'', ')', ']', '}', '»', '›', '”', '’', '〉', '》',
		'】', '〕', '」', '』', '）', '］', '｝', '｣', '。', '、', '！',
		'？', '：', '；', '.', ',', '!', '?', ':', ';':
		return true
	default:
		return false
	}
}

// textOverflowCustomKey stores a quoted text-overflow string in
// CustomProps, following the block-ellipsis precedent. The setter that
// writes it (clone-on-write) lives in style_advanced_props.go; this
// consumer also reads a quoted value left in the TextOverflow field.
const textOverflowCustomKey = "__text_overflow"

// textOverflowCustomMarker resolves the custom string form of
// text-overflow. ok is false for clip, the ellipsis keyword (paint
// keeps its own path in inline_paint.go) and the fade form: fade needs
// a gradient alpha mask over the run, which the paint path has no
// carrier for, so it stays unsupported rather than faking a marker.
func textOverflowCustomMarker(style *ResolvedStyle) (string, bool) {
	if style == nil {
		return "", false
	}

	if style.CustomProps != nil {
		if raw, present := style.CustomProps[textOverflowCustomKey]; present {
			trimmed := strings.TrimSpace(raw)
			if isQuotedTextOverflow(trimmed) {
				return blockEllipsisString(trimmed), true
			}

			return trimmed, trimmed != ""
		}
	}

	field := strings.TrimSpace(style.TextOverflow)
	if isQuotedTextOverflow(field) {
		return blockEllipsisString(field), true
	}

	return "", false
}

func isQuotedTextOverflow(text string) bool {
	return len(text) >= minHyphenRunCount && (text[0] == '"' || text[0] == '\'')
}

// applyTextOverflowMarker truncates the last text item of a line with
// the custom text-overflow string when the line overflows availW. It
// mirrors applyEllipsis in inline_paint.go (budget is avail minus the
// marker width) but runs at emit time with the line width, and only
// for the string form. Reports whether it truncated.
//
//nolint:cyclop // applyTextOverflowMarker keeps its decision branches together
func (e *engine) applyTextOverflowMarker(line []inlineItem, availW float64) bool {
	if len(line) == 0 || availW <= 0 {
		return false
	}

	last := &line[len(line)-1]
	if last.img || last.blockBox != nil || last.forceBreak || last.style == nil || last.text == "" {
		return false
	}

	marker, ok := textOverflowCustomMarker(last.style)
	if !ok {
		return false
	}

	totalW := 0.0
	for i := range line {
		totalW += line[i].marginL + line[i].w + line[i].marginR
	}

	if totalW <= availW+0.5 {
		return false
	}

	othersW := totalW - (last.marginL + last.w + last.marginR)
	availForLast := availW - othersW - last.marginL - last.marginR

	if availForLast <= 0 {
		return false
	}

	budget := availForLast - e.measureTextFace(marker, last.style) - 1

	if last.chrome {
		budget -= e.inlineChromeLeft(last.style) + e.inlineChromeRight(last.style)
	}

	if budget <= 0 {
		last.text = marker
		last.w = e.inlineTextWidth(marker, last.style, last.chrome)

		return true
	}

	last.text = e.truncateForEllipsis(last.text, budget, last.style) + marker
	last.w = e.inlineTextWidth(last.text, last.style, last.chrome)

	return true
}

func isHangingOpenPunct(r rune) bool {
	switch r {
	case '"', '\'', '`', '(', '[', '{', '«', '『', '「', '（', '［', '｛', '｢',
		'‘', '“', '‹', '〈', '《', '【', '〔':
		return true
	default:
		return false
	}
}

// The PDF engine treats column, page and spread boundaries as paragraph ends.
func hyphenateLimitLastBlocks(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	switch style.HyphenateLimitLast {
	case pageBreakAlways, floatRefColumn, floatRefPage, "spread":
		return true
	default:
		return false
	}
}
