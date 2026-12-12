// word-space-transform (CSS Text 4) replaces expandable separators in
// an element's text. none changes nothing. space writes U+0020.
// ideographic-space writes U+3000. auto-phrase is stored with either
// of those keywords and inserts no phrase breaks, because this engine
// has no phrase detector. A token outside the grammar leaves the
// previous value. The property inherits. Ported from the Blinkless
// module (inline_word_space.go) minus the forced-break edge guard:
// a U+200B at a text edge next to a forced break expands here where
// upstream keeps it.
package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

const (
	wordSpaceTransformProp = "word-space-transform"
)

const (
	wordSpaceTransformNone        = "none"
	wordSpaceTransformSpace       = "space"
	wordSpaceTransformIdeographic = "ideographic-space"
	wordSpaceTransformAutoPhrase  = "auto-phrase"
	// wordSpaceKeywordAndPhrase is the field count of a keyword plus a phrase.
	wordSpaceKeywordAndPhrase = 2
	wordSpaceTagWBR           = "wbr"

	// wordSpaceZWSP is U+200B, an expandable separator.
	wordSpaceZWSP = '\u200B'
	// wordSpaceIdeographic is U+3000, the ideographic-space replacement.
	wordSpaceIdeographic = '\u3000'
)

// applyWordSpaceTransformProps owns word-space-transform. Registered
// in styleGroups. A bad token leaves the stored value alone.
func applyWordSpaceTransformProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext,
	parent *ResolvedStyle, hasParent bool,
) bool {
	if prop != wordSpaceTransformProp {
		return false
	}

	if next, ok := resolveWordSpaceTransform(value, parent, hasParent); ok {
		style.WordSpaceTransform = next
	}

	return true
}

// wordSpaceTransformValueAccepted is the cascade gate. CSS-wide
// keywords are accepted before this runs where the gate passes them
// through. auto-phrase alone is outside the grammar.
func wordSpaceTransformValueAccepted(value string) bool {
	_, ok := normalizeWordSpaceTransform(value)

	return ok
}

// resolveWordSpaceTransform returns the used value. ok is false when
// value is outside the grammar, so the caller keeps the previous value.
func resolveWordSpaceTransform(value string, parent *ResolvedStyle, hasParent bool) (string, bool) {
	parentValue := wordSpaceTransformNone
	if hasParent && parent != nil && parent.WordSpaceTransform != "" {
		parentValue = parent.WordSpaceTransform
	}

	if used, ok := cssWideValue(value, parentValue, wordSpaceTransformNone, hasParent); ok {
		return used, true
	}

	if strings.EqualFold(strings.TrimSpace(value), resetRevertLayer) {
		return wordSpaceTransformNone, true
	}

	return normalizeWordSpaceTransform(value)
}

// normalizeWordSpaceTransform accepts none, space, ideographic-space,
// and either of the last two paired with auto-phrase in either order.
func normalizeWordSpaceTransform(value string) (string, bool) {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(value)))

	switch len(fields) {
	case 1:
		switch fields[0] {
		case wordSpaceTransformNone, wordSpaceTransformSpace, wordSpaceTransformIdeographic:
			return fields[0], true
		default:
			return "", false
		}
	case wordSpaceKeywordAndPhrase:
		keyword := fields[0]
		phrase := fields[1]

		if keyword == wordSpaceTransformAutoPhrase {
			keyword, phrase = phrase, keyword
		}

		if phrase != wordSpaceTransformAutoPhrase {
			return "", false
		}

		switch keyword {
		case wordSpaceTransformSpace, wordSpaceTransformIdeographic:
			return keyword + " " + wordSpaceTransformAutoPhrase, true
		default:
			return "", false
		}
	default:
		return "", false
	}
}

// wordSpaceReplacement is the rune space or ideographic-space writes.
// none, an empty value, and auto-phrase with no separator keyword
// return 0.
func wordSpaceReplacement(style *ResolvedStyle) rune {
	if style == nil {
		return 0
	}

	switch style.WordSpaceTransform {
	case wordSpaceTransformSpace, wordSpaceTransformSpace + " " + wordSpaceTransformAutoPhrase:
		return ' '
	case wordSpaceTransformIdeographic, wordSpaceTransformIdeographic + " " + wordSpaceTransformAutoPhrase:
		return wordSpaceIdeographic
	default:
		return 0
	}
}

// transformWordSpaceText rewrites expandable U+200B separators before
// measure. auto-phrase adds no characters.
func transformWordSpaceText(text string, style *ResolvedStyle) string {
	if text == "" || style == nil {
		return text
	}

	repl := wordSpaceReplacement(style)
	if repl == 0 || !strings.ContainsRune(text, wordSpaceZWSP) {
		return text
	}

	var out strings.Builder

	out.Grow(len(text))

	for _, character := range text {
		if character == wordSpaceZWSP {
			character = repl
		}

		out.WriteRune(character)
	}

	return out.String()
}

// collectWbr emits the replacement for a wbr element. none adds
// nothing. A wbr directly beside a forced break stays empty.
func (e *engine) collectWbr(node *html.Node, sty *ResolvedStyle, out *[]inlineItem) {
	repl := wordSpaceReplacement(sty)
	if repl == 0 || wordSpaceSiblingIsBreak(node, false) || wordSpaceSiblingIsBreak(node, true) {
		return
	}

	*out = append(*out, e.textItem(string(repl), sty))
}

// wordSpaceSiblingIsBreak reports that the adjacent sibling in one
// direction is a br element.
func wordSpaceSiblingIsBreak(node *html.Node, forward bool) bool {
	if node == nil || node.Parent == nil {
		return false
	}

	kids := node.Parent.Children

	for idx, child := range kids {
		if child != node {
			continue
		}

		if forward && idx+1 < len(kids) {
			return kids[idx+1].Name == cssTagBR
		}

		if !forward && idx > 0 {
			return kids[idx-1].Name == cssTagBR
		}

		return false
	}

	return false
}
