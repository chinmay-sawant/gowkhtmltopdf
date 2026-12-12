package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// validTableValue reports whether value is legal for one of the five table
// properties. An illegal declaration is dropped before the cascade picks a
// winner, so an earlier legal value stays in force. Other properties pass.
func validTableValue(prop, value string) bool {
	text := strings.ToLower(strings.TrimSpace(value))
	if containsVarFunc(text) || tableWideKeyword(text) {
		return true
	}

	switch prop {
	case propBorderCollapse, propTableLayout, "empty-cells":
		return validTableKeyword(prop, text)
	case propCaptionSide:
		return validCaptionSide(text)
	case propBorderSpacing:
		return validBorderSpacing(text)
	default:
		return true
	}
}

// validTableKeyword checks the three table properties that take one of two
// keywords.
func validTableKeyword(prop, text string) bool {
	switch prop {
	case propBorderCollapse:
		return text == borderCollapseValue || text == "separate"
	case propTableLayout:
		return text == positionFixed || text == overflowAuto
	default:
		return text == "show" || text == "hide"
	}
}

func validCaptionSide(text string) bool {
	switch text {
	case cssVerticalAlignTop, cssVerticalAlignBottom, floatLeft, floatRight,
		"block-start", "block-end", "inline-start", "inline-end":
		return true
	default:
		return false
	}
}

func tableWideKeyword(text string) bool {
	switch text {
	case inheritKeyword, cssKeywordInitial, cssKeywordUnset, cssKeywordRevert, resetRevertLayer:
		return true
	default:
		return false
	}
}

// validBorderSpacing accepts one or two non-negative lengths. A percentage is
// not a length here, and a function such as calc() is left to the length parser.
func validBorderSpacing(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 || len(fields) > 2 {
		return false
	}

	for _, field := range fields {
		if strings.Contains(field, "(") {
			continue
		}

		number, unit, ok := css.ParseLength(field)
		if !ok || number < 0 || unit == "%" {
			return false
		}
	}

	return true
}

// cellHoldsBlankText reports whether the cell has text that is not collapsible
// white space, such as a no-break space. That text makes the cell non-empty
// even though it paints nothing.
func cellHoldsBlankText(node *html.Node) bool {
	if node == nil {
		return false
	}

	for _, child := range node.Children {
		if child.Type == html.TextNode && strings.Trim(child.Text, " \t\n\r\f") != "" {
			return true
		}

		if cellHoldsBlankText(child) {
			return true
		}
	}

	return false
}
