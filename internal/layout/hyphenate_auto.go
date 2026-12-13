package layout

import (
	"strings"
	"unicode"
)

const softHyphen = "\u00ad"

// autoHyphenateMinAfter is the default minimum number of letters left after a
// hyphen when the author set no hyphenate-limit-chars.
const autoHyphenateMinAfter = 3

// autoHyphenate inserts soft hyphens into long Latin words so the normal
// soft-hyphen breaker can split them for hyphens: auto. It is a rule-based
// syllable splitter, not a dictionary: it breaks between vowel groups, keeps
// common digraphs and stop-plus-liquid clusters together, and honours the
// hyphenate-limit-chars minimums. Words that already hold a soft hyphen,
// words with non-Latin letters and short words are left alone.
func autoHyphenate(text string, style *ResolvedStyle) string {
	if style == nil || style.Hyphens != "auto" || text == "" {
		return text
	}

	minWord := hyphenateLimitWord(style)
	before := hyphenateLimitBefore(style)
	after := hyphenateLimitAfter(style)
	if style.HyphenateLimitMinAfter <= 0 {
		after = autoHyphenateMinAfter // typography avoids one or two letter tails
	}

	var out strings.Builder

	runes := []rune(text)

	for start := 0; start < len(runes); {
		if !unicode.IsLetter(runes[start]) {
			out.WriteRune(runes[start])

			start++

			continue
		}

		end := start
		for end < len(runes) && (unicode.IsLetter(runes[end]) || runes[end] == '­') {
			end++
		}

		out.WriteString(hyphenateWord(runes[start:end], minWord, before, after))

		start = end
	}

	return out.String()
}

func hyphenateWord(word []rune, minWord, before, after int) string {
	plain := string(word)

	if len(word) < minWord || strings.Contains(plain, softHyphen) || !isLatinWord(word) {
		return plain
	}

	breaks := syllableBreaks(word)

	var out strings.Builder

	last := 0

	for _, idx := range breaks {
		if idx < before || len(word)-idx < after || idx-last < 1 || !hasRealVowel(word[idx:]) {
			continue
		}

		out.WriteString(string(word[last:idx]))
		out.WriteString(softHyphen)

		last = idx
	}

	out.WriteString(string(word[last:]))

	return out.String()
}

func isLatinWord(word []rune) bool {
	for _, r := range word {
		if r > 0x24f || !unicode.IsLetter(r) {
			return false
		}
	}

	return true
}

func isVowelRune(r rune) bool {
	switch unicode.ToLower(r) {
	case 'a', 'e', 'i', 'o', 'u', 'y', 'à', 'á', 'â', 'ä', 'è', 'é', 'ê', 'ë', 'ì', 'í', 'î', 'ï',
		'ò', 'ó', 'ô', 'ö', 'ù', 'ú', 'û', 'ü':
		return true
	}

	return false
}

// inseparablePairs stay on one side of a break: consonant digraphs and the
// stop-plus-liquid clusters that can open a syllable.
var inseparablePairs = map[string]bool{ //nolint:gochecknoglobals // static rule table
	"th": true, "ch": true, "sh": true, "ph": true, "gh": true, "wh": true, "ck": true, "ng": true, "qu": true,
	"br": true, "cr": true, "dr": true, "fr": true, "gr": true, "pr": true, "tr": true,
	"bl": true, "cl": true, "fl": true, "gl": true, "pl": true, "sl": true,
}

var vowelDigraphs = map[string]bool{ //nolint:gochecknoglobals // static rule table
	"ea": true, "ee": true, "oo": true, "ou": true, "ai": true, "ay": true, "oa": true, "oi": true,
	"oy": true, "ie": true, "ei": true, "au": true, "aw": true, "ow": true, "ue": true, "ui": true,
}

// syllableBreaks returns the rune indexes where a hyphen may go (the break
// sits before the rune at that index).
func syllableBreaks(word []rune) []int {
	low := []rune(strings.ToLower(string(word)))

	var breaks []int

	idx := 0

	for idx < len(low) {
		// Skip the current vowel group.
		for idx < len(low) && !isVowelRune(low[idx]) {
			idx++
		}

		groupEnd := idx
		for groupEnd < len(low) && isVowelRune(low[groupEnd]) {
			groupEnd++
		}

		if groupEnd >= len(low) {
			break
		}

		clusterEnd := groupEnd
		for clusterEnd < len(low) && !isVowelRune(low[clusterEnd]) {
			clusterEnd++
		}

		if clusterEnd >= len(low) {
			break // trailing consonants never start a syllable
		}

		if pos, ok := clusterBreak(low, groupEnd, clusterEnd); ok {
			breaks = append(breaks, pos)
		}

		idx = clusterEnd
	}

	return withVowelHiatus(low, breaks)
}

// clusterBreak decides where to break inside the consonants low[start:end]
// that sit between two vowel groups.
func clusterBreak(low []rune, start, end int) (int, bool) {
	size := end - start

	switch {
	case size == 1:
		if low[start] == 'x' {
			return start + 1, true
		}

		return start, true
	case size == 2:
		if inseparablePairs[string(low[start:start+2])] {
			return start, true
		}

		return start + 1, true
	default:
		if inseparablePairs[string(low[start+1:start+3])] {
			return start + 1, true
		}

		return start + 2, true
	}
}

// withVowelHiatus adds breaks between adjacent vowels that do not form a
// common digraph, such as the a-o of "extraordinary", then returns the sorted
// result.
func withVowelHiatus(low []rune, breaks []int) []int {
	for idx := 1; idx < len(low); idx++ {
		if isVowelRune(low[idx-1]) && isVowelRune(low[idx]) && !vowelDigraphs[string(low[idx-1:idx+1])] {
			breaks = append(breaks, idx)
		}
	}

	for i := 1; i < len(breaks); i++ {
		for j := i; j > 0 && breaks[j-1] > breaks[j]; j-- {
			breaks[j-1], breaks[j] = breaks[j], breaks[j-1]
		}
	}

	return breaks
}

// hasRealVowel reports whether the tail holds a vowel other than a final y,
// so a break never leaves a tail like "ry".
func hasRealVowel(tail []rune) bool {
	for idx, r := range tail {
		if isVowelRune(r) && !(idx == len(tail)-1 && unicode.ToLower(r) == 'y') {
			return true
		}
	}

	return false
}
