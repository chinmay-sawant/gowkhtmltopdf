package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const (
	gridOrderKeyword = "grid-order"
)

const (
	gridColumnsKeyword = "grid-columns"
)

const (
	flexVisualKeyword = "flex-visual"
)

const (
	sourceOrderKeyword = "source-order"
)

// Navigation and reading-order property parsers (phase 99.3). Values
// are stored once at resolve time; consumers live in outline
// collection and the PDF writer. None of these properties inherit.
//
//nolint:cyclop // applyNavProps keeps its decision branches together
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
		if val == emphasisStyleOpen || val == "closed" {
			style.BookmarkState = val
		}
	case "footnote-display":
		val := strings.ToLower(strings.TrimSpace(value))
		if val == "block" || val == floatRefInline || val == "compact" {
			style.FootnoteDisplay = val
		}
	case "footnote-policy":
		val := strings.ToLower(strings.TrimSpace(value))
		if val == "auto" || val == namedFlowKeywordLine || val == "block" {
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
//
//nolint:cyclop // validNavCascadeValue keeps its decision branches together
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

		return lower == emphasisStyleOpen || lower == "closed"
	case "footnote-display":
		lower := strings.ToLower(val)

		return lower == "block" || lower == floatRefInline || lower == "compact"
	case "footnote-policy":
		lower := strings.ToLower(val)

		return lower == "auto" || lower == namedFlowKeywordLine || lower == "block"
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
	case "normal", sourceOrderKeyword, flexVisualKeyword, flexFlowProperty,
		"grid-rows", gridColumnsKeyword, gridOrderKeyword:
		return true
	default:
		return false
	}
}

// splitContentListTokens splits a content list on top-level
// whitespace, keeping quoted strings and parenthesized functions
// together.
//
//nolint:gocognit,cyclop // splitContentListTokens keeps its nested guards with the steps they protect
func splitContentListTokens(val string) []string {
	var tokens []string

	for idx := 0; idx < len(val); {
		for idx < len(val) && (val[idx] == ' ' || val[idx] == '\t' || val[idx] == '\n' || val[idx] == '\r') {
			idx++
		}

		if idx >= len(val) {
			break
		}

		start := idx

		//nolint:nestif // the nested guard belongs with the block it protects
		if val[idx] == '"' || val[idx] == '\'' {
			quote := val[idx]
			idx++

			for idx < len(val) {
				if val[idx] == '\\' {
					idx++

					if idx < len(val) {
						idx++
					}

					continue
				}

				if val[idx] == quote {
					idx++

					break
				}

				idx++
			}
		} else {
			depth := 0

			for idx < len(val) {
				currByte := val[idx]
				if depth == 0 && (currByte == ' ' || currByte == '\t' || currByte == '\n' || currByte == '\r') {
					break
				}

				if currByte == '(' {
					depth++
				} else if currByte == ')' && depth > 0 {
					depth--
				}

				idx++
			}
		}

		tokens = append(tokens, val[start:idx])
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

	parts := splitCommaLayers(val)
	if len(parts) == 0 {
		return false
	}

	for _, part := range parts {
		if _, _, ok := parseOneLinkParam(part); !ok {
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
	if lower == "none" || lower == resetInitial {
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
