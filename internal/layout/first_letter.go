package layout

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// pseudoFirstLetter is the ::first-letter pseudo-element name.
const pseudoFirstLetter = "first-letter"

// applyFirstLetter splits the first letter of a block's first text run into its
// own inline item and gives it the ::first-letter style. That style is the
// host style plus every matching ::first-letter rule, so color, font-size and
// initial-letter all work; the initial-letter pass then treats the item as a
// drop cap. Leading punctuation such as an opening quote travels with the
// letter, as in CSS Pseudo 4.
func (e *engine) applyFirstLetter(boxNode *box, items []inlineItem) []inlineItem {
	if e == nil || boxNode == nil || boxNode.node == nil || boxNode.style == nil || boxNode.kind != boxKindBlock {
		return items
	}

	idx := firstTextItemIndex(items)
	if idx < 0 {
		return items
	}

	ctx := e.pseudoStyleContext()
	if len(cascadePseudoRaw(ctx, boxNode.node, pseudoFirstLetter)) == 0 {
		return items
	}

	text := items[idx].text
	end := firstLetterEnd(text)

	if end <= 0 {
		return items
	}

	sty := e.pseudoStyle(boxNode.node, pseudoFirstLetter, *items[idx].style)
	letter := e.textItem(text[:end], sty)
	letter.href = items[idx].href

	out := make([]inlineItem, 0, len(items)+1)
	out = append(out, items[:idx]...)
	out = append(out, letter)

	if end < len(text) {
		rest := items[idx]
		rest.text = text[end:]
		rest.w = e.measureTextFace(transformInlineText(rest.text, rest.style.TextTransform), rest.style)
		rest.marginL = 0
		out = append(out, rest)
	}

	return append(out, items[idx+1:]...)
}

// firstTextItemIndex returns the first item that carries visible text, or -1
// when something that is not text (an image, a block, a forced break) or a run
// that starts with a space comes first.
func firstTextItemIndex(items []inlineItem) int {
	for idx := range items {
		item := items[idx]
		if item.forceBreak || item.img || item.blockBox != nil || item.style == nil {
			return -1
		}

		if item.text == "" {
			continue
		}

		if strings.TrimLeftFunc(item.text, unicode.IsSpace) != item.text {
			return -1
		}

		return idx
	}

	return -1
}

// firstLetterEnd returns the byte length of the first-letter prefix: any
// leading punctuation plus one letter or digit. It returns 0 when the text has
// no letter to style.
func firstLetterEnd(text string) int {
	pos := 0

	for pos < len(text) {
		decodedRune, size := utf8.DecodeRuneInString(text[pos:])
		pos += size

		switch {
		case unicode.IsLetter(decodedRune) || unicode.IsDigit(decodedRune):
			return pos
		case unicode.IsPunct(decodedRune):
			continue
		default:
			return 0
		}
	}

	return 0
}
