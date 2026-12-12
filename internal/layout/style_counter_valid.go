package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const (
	counterQuoteSkip = 2
)

// validCounterCascadeValue rejects malformed counter, quotes and
// list-style declarations before the cascade picks a winner, so a bad
// later declaration leaves the earlier valid one in force. Accepted sets
// mirror the counter appliers in counter.go and the list-style parsers in
// style_values.go. var() and CSS-wide keywords pass through unchanged.
func validCounterCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case "counter-reset", "counter-increment", "counter-set":
		return validCounterListValue(val)
	case "quotes":
		return validQuotesValue(val)
	case "list-style-type":
		if parseListStyleType(val) != "" {
			return true
		}

		return isQuotedStringValue(val)
	case "list-style-position":
		return parseListStylePosition(val) != ""
	default:
		return true
	}
}

// validCounterListValue accepts none or one or more [ident integer?]
// pairs. A stray integer, a doubled integer, a function token or a mixed
// none rejects the whole declaration.
func validCounterListValue(val string) bool {
	if val == cssDisplayNone {
		return true
	}

	tokens := strings.Fields(val)
	expectIdent := true

	for _, tok := range tokens {
		if tok == cssDisplayNone || strings.Contains(tok, "(") {
			return false
		}

		if _, err := strconv.Atoi(tok); err == nil {
			if expectIdent {
				return false
			}

			expectIdent = true

			continue
		}

		if !expectIdent || !css.IsIdentToken(tok) {
			return false
		}

		expectIdent = false
	}

	// Ending after an ident (default value) or after its integer are both
	// complete pairs; every invalid state already returned false above.
	return true
}

// validQuotesValue accepts none or an even count of quoted strings with
// nothing else between them.
//
//nolint:cyclop // validQuotesValue keeps its decision branches together
func validQuotesValue(val string) bool {
	if val == cssDisplayNone {
		return true
	}

	count := 0

	for idx := 0; idx < len(val); {
		currByte := val[idx]

		switch {
		case currByte == ' ' || currByte == '\t' || currByte == '\n' || currByte == '\r':
			idx++
		case currByte == '"' || currByte == '\'':
			end := strings.IndexByte(val[idx+1:], currByte)
			if end < 0 {
				return false
			}

			count++
			idx += end + counterQuoteSkip
		default:
			return false
		}
	}

	return count >= twoTokens && count%2 == 0
}

func isQuotedStringValue(val string) bool {
	if len(val) < singleQuotedContentMinLen {
		return false
	}

	if val[0] != '"' && val[0] != '\'' {
		return false
	}

	return strings.IndexByte(val[1:], val[0]) == len(val)-2
}
