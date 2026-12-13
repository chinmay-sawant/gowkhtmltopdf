package layout

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

const (
	trimAllKeyword = "trim-all"
)

const (
	spaceAllKeyword    = "space-all"
	spaceOrTrimKeyword = "space-or-trim"
)

const (
	// autospaceGapEm is the lite inter-script gap for ideograph-alpha (1/8 em).
	autospaceGapEm = 0.125
	// softHyphenRune is Unicode SOFT HYPHEN (U+00AD).
	softHyphenRune              = '\u00AD'
	textAutospaceNone           = "no-autospace"
	textAutospaceIdeographAlpha = "ideograph-alpha"
	textSpacingTrimRatio        = 0.5
)

// textAutospaceGap returns the extra advance inserted between prev and cur
// when text-autospace requests ideograph/alpha spacing.
func textAutospaceGap(style *ResolvedStyle, prev, cur rune, emSize float64) float64 {
	if style == nil {
		return 0
	}

	if trim := spacingTrimGap(style, prev, cur, emSize); trim != 0 {
		return trim
	}

	if !autospaceIdeographAlpha(style.TextAutospace) {
		return 0
	}

	if prev == 0 || cur == 0 || prev == softHyphenRune || cur == softHyphenRune {
		return 0
	}

	if IsIdeographAlphaBoundary(prev, cur) {
		return emSize * autospaceGapEm
	}

	return 0
}

// IsIdeographAlphaBoundary reports either direction of an ideograph/Latin
// boundary. The image painter uses the same classifier as layout measurement.
func IsIdeographAlphaBoundary(a, b rune) bool {
	return ideographAlphaPair(a, b) || ideographAlphaPair(b, a)
}

// TextAutospaceGap returns the point-sized gap requested by a text op.
// Paint backends use it to reproduce the layout advance between the same
// ideograph and alphabetic boundaries.
func (op Op) TextAutospaceGap() float64 {
	if !autospaceIdeographAlpha(op.TextAutospace()) || op.Size <= 0 {
		return 0
	}

	return op.Size * autospaceGapEm
}

func autospaceIdeographAlpha(val string) bool {
	if val == "" || val == textAutospaceNone {
		return false
	}

	if val == textAutospaceIdeographAlpha || val == "auto" || val == contentNormal {
		return true
	}

	for _, tok := range strings.Fields(val) {
		if tok == textAutospaceIdeographAlpha || tok == "auto" {
			return true
		}
	}

	return false
}

func ideographAlphaPair(a, b rune) bool {
	return isIdeographicRune(a) && isLatinAlphaRune(b)
}

func isIdeographicRune(candidate rune) bool {
	switch {
	case candidate >= 0x3040 && candidate <= 0x30FF: // Hiragana + Katakana
		return true
	case candidate >= 0x3400 && candidate <= 0x9FFF: // CJK unified + ext A
		return true
	case candidate >= 0xF900 && candidate <= 0xFAFF: // CJK compatibility ideographs
		return true
	case candidate >= 0xFF66 && candidate <= 0xFF9D: // halfwidth katakana
		return true
	default:
		return unicode.In(candidate, unicode.Han, unicode.Hiragana, unicode.Katakana)
	}
}

func isLatinAlphaRune(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
}

// textSpacingTrimLeading returns how much to hang/trim at the start of a line
// for text-spacing-trim (lite: leading fullwidth punctuation only).
//
//nolint:cyclop // textSpacingTrimLeading keeps its decision branches together
func (e *engine) textSpacingTrimLeading(style *ResolvedStyle, text string) float64 {
	if style == nil || text == "" {
		return 0
	}

	trim := style.TextSpacingTrim
	if trim == "" || trim == spaceAllKeyword || trim == contentNormal {
		return 0
	}

	// trim-all carries the leading side too (text_lines_tail.go holds
	// the rune set); trim-both already trimmed both ends.
	if trim != textBoxTrimStartKeyword && trim != textBoxTrimBothKeyword &&
		trim != spaceOrTrimKeyword && trim != trimAllKeyword {
		return 0
	}

	r := []rune(text)[0]
	if !isTextSpacingTrimLeadingRune(r) {
		return 0
	}

	return e.measureRuneFace(r, style) * textSpacingTrimRatio
}

// textSpacingTrimTrailing returns how much to trim at the end of a
// line for text-spacing-trim, inverted from textSpacingTrimLeading:
// trailing fullwidth closing punctuation hangs by half its advance.
// The grammar has no trim-end token (isTextSpacingTrimValue); the end
// side is carried by trim-both and trim-all.
func (e *engine) textSpacingTrimTrailing(style *ResolvedStyle, text string) float64 {
	if style == nil || text == "" {
		return 0
	}

	switch style.TextSpacingTrim {
	case textBoxTrimBothKeyword, trimAllKeyword, spaceOrTrimKeyword:
	default:
		return 0
	}

	r, _ := utf8.DecodeLastRuneInString(text)
	if !isFullwidthClosePunct(r) {
		return 0
	}

	return e.measureRuneFace(r, style) * textSpacingTrimRatio
}

func isFullwidthClosePunct(r rune) bool {
	switch r {
	case '」', '』', '）', '］', '｝', '｣', '〉', '》', '】', '〕':
		return true
	default:
		return false
	}
}

// guardWordSpaceItems keeps a word-space separator at a text edge when
// that edge sits against a forced break, adapted from upstream
// Blinkless inline_word_space.go (guardWordSpaceEdges and the
// wordSpaceBreakNeighbors walk in the pinned module). Upstream marks
// the edge with a sentinel before textItem expands separators and
// transformWordSpaceText restores it; locally textItem has already
// expanded U+200B to the replacement rune by the time items reach
// collectAndPrepareInlineItems, so an edge replacement rune against a
// forced break is rebuilt as U+200B directly. Interior neighbors come
// from the item list (preserved newlines and br elements inside inline
// spans arrive as forceBreak items); the run edges come from
// wordSpaceRunEdgeBreaks because the local UA sheet gives br
// display:block, which splits inline runs at br elements before
// collection. One string is built per item, only when an edge
// separator is actually protected; width is then re-measured.
//
//nolint:cyclop // guardWordSpaceItems keeps its decision branches together
func (e *engine) guardWordSpaceItems(items []inlineItem, runLeadBreak, runTrailBreak bool) {
	for idx := range items {
		item := &items[idx]
		if item.img || item.blockBox != nil || item.forceBreak || item.style == nil || item.text == "" {
			continue
		}

		repl := wordSpaceReplacement(item.style)
		if repl == 0 || isAllWordSpaceRepl(item.text, repl) {
			continue
		}

		leadBreak := wordSpaceBreakBeforeItem(items, idx) || (idx == 0 && runLeadBreak)
		trailBreak := wordSpaceBreakAfterItem(items, idx) || (idx == len(items)-1 && runTrailBreak)

		if !leadBreak && !trailBreak {
			continue
		}

		guarded, protected := protectWordSpaceEdges(item.text, repl, leadBreak, trailBreak)
		if !protected {
			continue
		}

		item.text = guarded
		item.w = e.inlineTextWidth(item.text, item.style, item.chrome)
	}
}

func wordSpaceBreakBeforeItem(items []inlineItem, idx int) bool {
	for j := idx - 1; j >= 0; j-- {
		if items[j].forceBreak {
			return true
		}

		if wordSpaceItemSignificant(items[j]) {
			return false
		}
	}

	return false
}

func wordSpaceBreakAfterItem(items []inlineItem, idx int) bool {
	for j := idx + 1; j < len(items); j++ {
		if items[j].forceBreak {
			return true
		}

		if wordSpaceItemSignificant(items[j]) {
			return false
		}
	}

	return false
}

// wordSpaceRunEdgeBreaks ports the upstream break-neighbor walk to
// this run's first and last text nodes: a br before the first text or
// after the last text is a forced break at that run edge.
func (e *engine) wordSpaceRunEdgeBreaks(nodes []*html.Node) (bool, bool) {
	first, last := e.firstLastTextNodes(nodes)
	if first == nil {
		return false, false
	}

	lead, _ := e.wordSpaceBreakNeighbors(first)
	_, trail := e.wordSpaceBreakNeighbors(last)

	return lead, trail
}

func (e *engine) firstLastTextNodes(nodes []*html.Node) (*html.Node, *html.Node) {
	var first, last *html.Node

	var walk func(node *html.Node)

	walk = func(node *html.Node) {
		if node == nil {
			return
		}

		if node.Type == html.TextNode {
			if first == nil {
				first = node
			}

			last = node

			return
		}

		if node.Type == html.ElementNode && e.stylePtr(node) != nil && e.stylePtr(node).Display == cssDisplayNone {
			return
		}

		for _, child := range node.Children {
			walk(child)
		}
	}

	for _, node := range nodes {
		walk(node)
	}

	return first, last
}

// wordSpaceBreakNeighbors reports a forced break before and after
// node, ported from upstream wordSpaceBreakNeighbors.
func (e *engine) wordSpaceBreakNeighbors(node *html.Node) (bool, bool) {
	if node == nil {
		return false, false
	}

	return e.wordSpaceBreakFrom(node, false), e.wordSpaceBreakFrom(node, true)
}

// wordSpaceBreakFrom walks to the next significant sibling. Inline
// boxes and empty text are not content, so a br on the far side of
// them still counts.
func (e *engine) wordSpaceBreakFrom(node *html.Node, forward bool) bool {
	for node != nil {
		sib := wordSpaceSibling(node, forward)
		if sib == nil {
			parent := node.Parent
			if !e.wordSpaceInlineBoundary(parent) {
				return false
			}

			node = parent

			continue
		}

		hit, cont := e.wordSpaceBreakAt(sib, forward)
		if !cont {
			return hit
		}

		node = sib
	}

	return false
}

// wordSpaceBreakAt reports whether node is a br, or whether the walk
// should keep going through an inline box. cont is false when the
// answer is final.
func (e *engine) wordSpaceBreakAt(node *html.Node, forward bool) (bool, bool) {
	if node == nil {
		return false, false
	}

	switch node.Type {
	case html.CommentNode, html.DoctypeNode:
		return false, true
	case html.TextNode:
		if node.Text == "" {
			return false, true
		}

		return false, false
	case html.ElementNode:
		return e.wordSpaceBreakInElement(node, forward)
	case html.NodeUnknown:
		return false, false
	default:
		return false, false
	}
}

// wordSpaceBreakInElement applies wordSpaceBreakAt to an element node.
func (e *engine) wordSpaceBreakInElement(node *html.Node, forward bool) (bool, bool) {
	if node.Name == cssTagBR {
		return true, false
	}

	if !e.wordSpaceInlineBoundary(node) || len(node.Children) == 0 {
		return false, e.wordSpaceInlineBoundary(node)
	}

	var inner *html.Node
	if forward {
		inner = node.Children[0]
	} else {
		inner = node.Children[len(node.Children)-1]
	}

	return e.wordSpaceBreakInside(inner, forward)
}

// wordSpaceBreakInside continues the search from a node already
// entered.
func (e *engine) wordSpaceBreakInside(node *html.Node, forward bool) (bool, bool) {
	hit, cont := e.wordSpaceBreakAt(node, forward)
	if !cont {
		return hit, false
	}

	return e.wordSpaceBreakFrom(node, forward), false
}

// wordSpaceInlineBoundary reports an inline box the break walk may
// cross.
func (e *engine) wordSpaceInlineBoundary(node *html.Node) bool {
	if node == nil || node.Type != html.ElementNode || node.Name == cssTagBR {
		return false
	}

	sty := e.stylePtr(node)

	return sty != nil && sty.Display == cssDisplayInline
}

// wordSpaceSibling returns the adjacent child of node's parent.
func wordSpaceSibling(node *html.Node, forward bool) *html.Node {
	if node == nil || node.Parent == nil {
		return nil
	}

	kids := node.Parent.Children

	for idx, child := range kids {
		if child != node {
			continue
		}

		if forward && idx+1 < len(kids) {
			return kids[idx+1]
		}

		if !forward && idx > 0 {
			return kids[idx-1]
		}

		return nil
	}

	return nil
}

func wordSpaceItemSignificant(item inlineItem) bool {
	return item.img || item.blockBox != nil || item.text != ""
}

// protectWordSpaceEdges swaps a protected edge separator for U+200B.
// An edge counts as a separator when it is U+200B or the replacement
// rune textItem already wrote for it.
//
//nolint:cyclop // protectWordSpaceEdges keeps its decision branches together
func protectWordSpaceEdges(text string, repl rune, keepLead, keepTrail bool) (string, bool) {
	if text == "" || repl == 0 || (!keepLead && !keepTrail) {
		return text, false
	}

	lead, leadSize := utf8.DecodeRuneInString(text)
	trail, trailSize := utf8.DecodeLastRuneInString(text)

	replaceLead := keepLead && wordSpaceEdgeIsSeparator(lead, repl)
	replaceTrail := keepTrail && wordSpaceEdgeIsSeparator(trail, repl)

	if !replaceLead && !replaceTrail {
		return text, false
	}

	if replaceLead && replaceTrail && leadSize == len(text) {
		return string(wordSpaceZWSP), true
	}

	return rebuildWordSpaceEdges(text, replaceLead, replaceTrail, leadSize, trailSize), true
}

// isAllWordSpaceRepl reports that text is only replacement runes
// (an authored space run or a wbr item), which the guard must leave
// alone; only a separator at the edge of real text is protected.
func isAllWordSpaceRepl(text string, repl rune) bool {
	for _, r := range text {
		if r != repl {
			return false
		}
	}

	return text != ""
}

func wordSpaceEdgeIsSeparator(r, repl rune) bool {
	return r == wordSpaceZWSP || r == repl
}

// rebuildWordSpaceEdges writes text with the flagged edge runes
// swapped for U+200B. leadSize and trailSize are their byte lengths.
func rebuildWordSpaceEdges(text string, replaceLead, replaceTrail bool, leadSize, trailSize int) string {
	var out strings.Builder

	out.Grow(len(text))

	start := 0
	end := len(text)

	if replaceLead {
		out.WriteRune(wordSpaceZWSP)

		start = leadSize
	}

	if replaceTrail {
		end -= trailSize
	}

	if start < end {
		out.WriteString(text[start:end])
	}

	if replaceTrail {
		out.WriteRune(wordSpaceZWSP)
	}

	return out.String()
}

func isFullwidthOpenPunct(r rune) bool {
	switch r {
	case '「', '『', '（', '［', '｛', '｢', '〈', '《', '【', '〔':
		return true
	default:
		return false
	}
}

// resolveTextGroupAlign maps text-group-align onto the shared line-origin
// align keywords when text-align left the line at start.
//
//nolint:cyclop // group alignment maps several CSS aliases to line origins
func resolveTextGroupAlign(block *ResolvedStyle, textAlign string) string {
	if block == nil {
		return textAlign
	}

	groupAlign := block.TextGroupAlign
	if groupAlign == "" || groupAlign == cssDisplayNone {
		return textAlign
	}

	// Lite: group-align wins when the line would otherwise start-align.
	if textAlign != "" && textAlign != floatLeft && textAlign != fxStart {
		return textAlign
	}

	switch groupAlign {
	case "center":
		return fxCenter
	case fxEnd, "right":
		return floatRight
	case fxStart, "left":
		return floatLeft
	default:
		return textAlign
	}
}
