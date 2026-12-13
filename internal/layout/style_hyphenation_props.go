package layout

import (
	"strconv"
	"strings"
)

// blockEllipsisCustomKey stores the normalized block-ellipsis value in
// CustomProps, following the internal-key precedent for text-emphasis.
// CustomProps is already interned and inherited, so no new ResolvedStyle
// field is needed; the map is cloned on write so a shared parent map is
// never mutated.
const blockEllipsisCustomKey = "__block_ellipsis"

// applyHyphenationProps owns hanging-punctuation and hyphenate-limit-*.
// Existing hyphens / hyphenate-character stay in applyTextPropsWave3; this
// group only adds the limit longhands and hanging punctuation. It also owns
// block-ellipsis, whose marker consumer lives in inline_hyphenation.go.
//
//nolint:cyclop // applyHyphenationProps keeps its decision branches together
func applyHyphenationProps(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext,
	_ *ResolvedStyle, _ bool,
) bool {
	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case "block-ellipsis":
		// Use the original value, not the lower-cased val: a quoted marker
		// keeps its case (upstream normalizeBlockEllipsis in declared_frag.go).
		applyBlockEllipsis(style, strings.TrimSpace(value))
	case "hanging-punctuation":
		if isHangingPunctuationValue(val) {
			style.HangingPunctuation = val
		}
	case "hyphenate-limit-chars":
		applyHyphenateLimitChars(style, val)
	case "hyphenate-limit-last":
		if isHyphenateLimitLastValue(val) {
			style.HyphenateLimitLast = val
		}
	case "hyphenate-limit-lines":
		applyHyphenateLimitLines(style, val)
	case "hyphenate-limit-zone":
		applyHyphenateLimitZone(style, val, fsize, ctx)
	default:
		return false
	}

	return true
}

func isHangingPunctuationValue(val string) bool {
	if val == cssDisplayNone {
		return true
	}

	for _, tok := range strings.Fields(val) {
		switch tok {
		case "first", "last", "allow-end", "force-end":
			continue
		default:
			return false
		}
	}

	return true
}

func applyHyphenateLimitChars(style *ResolvedStyle, val string) {
	if val == "auto" {
		style.HyphenateLimitMinWord = 0
		style.HyphenateLimitMinBefore = 0
		style.HyphenateLimitMinAfter = 0

		return
	}

	parts := strings.Fields(val)
	nums := make([]int, 0, len(parts))

	for _, part := range parts {
		if part == "auto" {
			nums = append(nums, 0)

			continue
		}

		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return
		}

		nums = append(nums, n)
	}

	if len(nums) == 0 || len(nums) > maxHyphenateLimitValues {
		return
	}

	style.HyphenateLimitMinWord = nums[0]
	style.HyphenateLimitMinBefore = 0
	style.HyphenateLimitMinAfter = 0

	if len(nums) == 1 {
		return
	}

	style.HyphenateLimitMinBefore = nums[1]
	style.HyphenateLimitMinAfter = nums[1]

	if len(nums) == maxHyphenateLimitValues {
		style.HyphenateLimitMinAfter = nums[2]
	}
}

const maxHyphenateLimitValues = 3

// applyBlockEllipsis accepts no-ellipsis, ellipsis, auto, or one quoted string
// (upstream normalizeBlockEllipsis). Any other value leaves the earlier
// valid marker untouched.
func applyBlockEllipsis(style *ResolvedStyle, text string) {
	low := strings.ToLower(text)

	var normalized string

	switch {
	case low == noEllipsisKeyword || low == textOverflowEllipsis:
		normalized = low
	case low == "auto":
		// CSS Overflow 4 spells the default marker "auto"; it is the
		// same single U+2026 as the legacy "ellipsis" keyword.
		normalized = textOverflowEllipsis
	case isBlockEllipsisString(text):
		normalized = text
	default:
		return
	}

	props := make(map[string]string, len(style.CustomProps)+1)
	for key, value := range style.CustomProps {
		props[key] = value
	}

	props[blockEllipsisCustomKey] = normalized
	style.CustomProps = props
}

// isBlockEllipsisString reports whether text is one complete quoted string.
func isBlockEllipsisString(text string) bool {
	if len(text) < 2 || (text[0] != '"' && text[0] != '\'') {
		return false
	}

	for i := 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case text[0]:
			return i == len(text)-1
		}
	}

	return false
}

func isHyphenateLimitLastValue(val string) bool {
	switch val {
	case cssDisplayNone, pageBreakAlways, floatRefColumn, "page", "spread":
		return true
	default:
		return false
	}
}

func applyHyphenateLimitLines(style *ResolvedStyle, val string) {
	if val == "no-limit" {
		style.HyphenateLimitLines = -1

		return
	}

	n, err := strconv.Atoi(val)
	if err != nil || n < 0 {
		return
	}

	style.HyphenateLimitLines = n
}

func applyHyphenateLimitZone(style *ResolvedStyle, val string, fsize float64, ctx *styleContext) {
	val = strings.TrimSpace(val)
	if strings.HasSuffix(val, "%") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(val, "%"), 64)
		if err != nil || n < 0 {
			return
		}

		style.HyphenateLimitZonePct = n
		style.HyphenateLimitZonePt = 0

		return
	}

	viewport := 0.0
	if ctx != nil {
		viewport = ctx.viewportW
	}

	if length, ok := plainLength(val, fsize, viewport); ok && length >= 0 {
		style.HyphenateLimitZonePt = length
		style.HyphenateLimitZonePct = -1
	}
}
