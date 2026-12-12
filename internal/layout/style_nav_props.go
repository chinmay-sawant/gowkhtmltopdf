package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

// Navigation and reading-order property parsers (phase 99.3). Values
// are stored once at resolve time; consumers live in outline
// collection and the PDF writer. None of these properties inherit.
func applyNavProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	switch prop {
	case "bookmark-label":
		if ok := validBookmarkLabelValue(value); ok {
			style.BookmarkLabel = strings.TrimSpace(value)
		}
	case "bookmark-level":
		if level, ok := parseBookmarkLevelNav(value); ok {
			style.BookmarkLevel = level
		}
	case "bookmark-state":
		val := strings.ToLower(strings.TrimSpace(value))
		if val == "open" || val == "closed" {
			style.BookmarkState = val
		}
	case "footnote-display":
		val := strings.ToLower(strings.TrimSpace(value))
		if val == "block" || val == "inline" || val == "compact" {
			style.FootnoteDisplay = val
		}
	case "footnote-policy":
		val := strings.ToLower(strings.TrimSpace(value))
		if val == "auto" || val == "line" || val == "block" {
			style.FootnotePolicy = val
		}
	case "link-parameters":
		if validLinkParametersValue(value) {
			style.LinkParameters = strings.TrimSpace(value)
		}
	case "reading-flow":
		val := strings.ToLower(strings.TrimSpace(value))
		if validReadingFlowValue(val) {
			style.ReadingFlow = val
		}
	case "reading-order":
		if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
			style.ReadingOrder = n
			style.ReadingOrderSet = true
		}
	case "string-set":
		if validStringSetValue(value) {
			style.StringSet = strings.TrimSpace(value)
		}
	default:
		return false
	}

	return true
}

// validNavCascadeValue rejects malformed navigation declarations
// before the cascade picks a winner, delegating to the same parsers
// as the handler.
func validNavCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.TrimSpace(value)
	if val == "" {
		return false
	}

	switch prop {
	case "bookmark-label":
		return validBookmarkLabelValue(value)
	case "bookmark-level":
		_, ok := parseBookmarkLevelNav(value)

		return ok
	case "bookmark-state":
		lower := strings.ToLower(val)

		return lower == "open" || lower == "closed"
	case "footnote-display":
		lower := strings.ToLower(val)

		return lower == "block" || lower == "inline" || lower == "compact"
	case "footnote-policy":
		lower := strings.ToLower(val)

		return lower == "auto" || lower == "line" || lower == "block"
	case "link-parameters":
		return validLinkParametersValue(value)
	case "reading-flow":
		return validReadingFlowValue(strings.ToLower(val))
	case "reading-order":
		_, err := strconv.Atoi(val)

		return err == nil
	case "string-set":
		return validStringSetValue(value)
	default:
		return true
	}
}

func parseBookmarkLevelNav(value string) (int, bool) {
	trimmed := strings.TrimSpace(value)
	if strings.EqualFold(trimmed, "none") {
		return 0, true
	}

	level, err := strconv.Atoi(trimmed)
	if err != nil || level < 1 {
		return 0, false
	}

	return level, true
}

func validReadingFlowValue(val string) bool {
	switch val {
	case "normal", "source-order", "flex-visual", "flex-flow", "grid-rows", "grid-columns", "grid-order":
		return true
	default:
		return false
	}
}

// splitContentListTokens splits a content list on top-level
// whitespace, keeping quoted strings and parenthesized functions
// together.
func splitContentListTokens(val string) []string {
	var tokens []string

	for i := 0; i < len(val); {
		for i < len(val) && (val[i] == ' ' || val[i] == '\t' || val[i] == '\n' || val[i] == '\r') {
			i++
		}

		if i >= len(val) {
			break
		}

		start := i

		if val[i] == '"' || val[i] == '\'' {
			quote := val[i]
			i++

			for i < len(val) {
				if val[i] == '\\' {
					i++

					if i < len(val) {
						i++
					}

					continue
				}

				if val[i] == quote {
					i++
					break
				}

				i++
			}
		} else {
			depth := 0
			for i < len(val) {
				ch := val[i]
				if depth == 0 && (ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r') {
					break
				}

				if ch == '(' {
					depth++
				} else if ch == ')' && depth > 0 {
					depth--
				}

				i++
			}
		}

		tokens = append(tokens, val[start:i])
	}

	return tokens
}

// validBookmarkLabelValue accepts none or a content list: quoted
// strings, content functions, and open/close-quote keywords.
func validBookmarkLabelValue(value string) bool {
	val := strings.TrimSpace(value)
	if val == "" {
		return false
	}

	if strings.EqualFold(val, "none") {
		return true
	}

	tokens := splitContentListTokens(val)
	if len(tokens) == 0 || len(tokens) > 16 {
		return false
	}

	for _, tok := range tokens {
		if !validContentListToken(tok) {
			return false
		}
	}

	return true
}

func validContentListToken(tok string) bool {
	switch strings.ToLower(tok) {
	case "open-quote", "close-quote", "no-open-quote", "no-close-quote":
		return true
	}

	if len(tok) >= 2 && (tok[0] == '"' || tok[0] == '\'') && tok[len(tok)-1] == tok[0] {
		return true
	}

	if idx := strings.IndexByte(tok, '('); idx > 0 && strings.HasSuffix(tok, ")") && balancedParens(tok) {
		return true
	}

	return css.IsIdentToken(tok)
}

func validLinkParametersValue(value string) bool {
	val := strings.TrimSpace(value)
	if strings.EqualFold(val, "none") {
		return true
	}

	if val == "" {
		return false
	}

	for _, part := range splitCommaLayers(val) {
		trimmed := strings.TrimSpace(part)
		if !strings.HasPrefix(strings.ToLower(trimmed), "param(") || !balancedParens(trimmed) {
			return false
		}
	}

	return true
}

func validStringSetValue(value string) bool {
	val := strings.TrimSpace(value)
	if val == "" {
		return false
	}

	lower := strings.ToLower(val)
	if lower == "none" || lower == "initial" {
		return true
	}

	tokens := splitContentListTokens(val)
	if len(tokens) == 0 || len(tokens) > 16 {
		return false
	}

	if !css.IsIdentToken(tokens[0]) {
		return false
	}

	for _, tok := range tokens[1:] {
		if !validContentListToken(tok) {
			return false
		}
	}

	return true
}
