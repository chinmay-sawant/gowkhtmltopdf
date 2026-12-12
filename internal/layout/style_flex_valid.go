package layout

import (
	"math"
	"strconv"
	"strings"
)

// validFlexCascadeValue rejects malformed flex, alignment and gap
// declarations before the cascade picks a winner, so a bad later
// declaration leaves the earlier valid one in force. Accepted sets mirror
// the setters in style_properties.go and the parsers in style_values.go.
// var() and CSS-wide keywords pass through unchanged.
func validFlexCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case "flex-direction":
		return flexKeywordIn(val, fxRow, fxCol, fxRowRev, fxColRev)
	case "flex-wrap":
		return flexKeywordIn(val, cssWhiteSpaceNowrap, fxWrap, fxWrapRev)
	case "justify-content":
		return flexKeywordIn(val, flexStartKeyword, fxFlexEnd, fxCenter, fxBetween, fxAround, fxEvenly, fxStart, fxEnd)
	case "align-items":
		return flexKeywordIn(val, fxStretch, flexStartKeyword, fxFlexEnd, fxCenter, fxStart, fxEnd, "baseline")
	case "align-content":
		return flexKeywordIn(val, flexStartKeyword, fxFlexEnd, fxCenter, fxBetween, fxAround, fxEvenly, fxStretch, fxStart, fxEnd)
	case "align-self":
		return flexKeywordIn(val, overflowAuto, fxStretch, flexStartKeyword, fxFlexEnd, fxCenter, fxStart, fxEnd, "baseline")
	case "justify-items":
		return flexKeywordIn(val, fxStretch, fxStart, fxEnd, fxCenter, flexStartKeyword, fxFlexEnd)
	case "justify-self":
		return flexKeywordIn(val, overflowAuto, fxStretch, fxStart, fxEnd, fxCenter, flexStartKeyword, fxFlexEnd)
	case "flex-grow", "flex-shrink":
		return validFlexFactor(val)
	case "flex-basis":
		return validFlexBasisToken(val)
	case "order":
		_, err := strconv.Atoi(val)

		return err == nil
	case "flex-line-count":
		n, err := strconv.Atoi(val)

		return err == nil && n > 0
	case gapKeyword, "grid-gap":
		return validFlexGapValue(val, true)
	case "row-gap", "grid-row-gap":
		return validFlexGapValue(val, false)
	case "column-gap", "grid-column-gap":
		return val == contentNormal || validFlexGapValue(val, false)
	case "flex-flow":
		return validFlexFlowValue(val)
	case "place-content":
		return validPlacePair(val, "align-content")
	case "place-items":
		return validPlacePair(val, "align-items")
	case "place-self":
		return validPlacePair(val, "align-self")
	case flexKeyword:
		return validFlexShorthandValue(val)
	default:
		return true
	}
}

func flexKeywordIn(val string, keywords ...string) bool {
	for _, keyword := range keywords {
		if val == keyword {
			return true
		}
	}

	return false
}

func validFlexFactor(val string) bool {
	number, err := strconv.ParseFloat(val, 64)

	return err == nil && number >= 0 && !math.IsInf(number, 0)
}

func validFlexBasisToken(val string) bool {
	if val == overflowAuto || val == "content" {
		return true
	}

	if _, ok := lengthBox(val, 16, 0, overflowAuto); ok {
		return true
	}

	return flexIsBasis(val)
}

func validFlexGapValue(val string, shorthand bool) bool {
	tokens := strings.Fields(val)
	if len(tokens) == 0 || len(tokens) > 2 {
		return false
	}

	if !shorthand && len(tokens) != 1 {
		return false
	}

	for _, tok := range tokens {
		if shorthand {
			if _, _, ok := parseGapComponent(tok, 16, 0); !ok {
				return false
			}

			continue
		}

		if v, ok := lengthBox(tok, 16, 0, cssDisplayNone); !ok || v < 0 {
			return false
		}
	}

	return true
}

func validFlexFlowValue(val string) bool {
	tokens := strings.Fields(val)
	if len(tokens) == 0 || len(tokens) > 2 {
		return false
	}

	for _, tok := range tokens {
		if !flexKeywordIn(tok, fxRow, fxCol, fxRowRev, fxColRev, cssWhiteSpaceNowrap, fxWrap, fxWrapRev) {
			return false
		}
	}

	return true
}

func validPlacePair(val, kind string) bool {
	align, justify, ok := splitPlacePair(val)
	if !ok {
		return false
	}

	switch kind {
	case "align-content":
		return flexKeywordIn(align, flexStartKeyword, fxFlexEnd, fxCenter, fxBetween, fxAround, fxEvenly, fxStretch, fxStart, fxEnd) &&
			flexKeywordIn(justify, flexStartKeyword, fxFlexEnd, fxCenter, fxBetween, fxAround, fxEvenly, fxStart, fxEnd)
	case "align-items":
		return flexKeywordIn(align, fxStretch, flexStartKeyword, fxFlexEnd, fxCenter, fxStart, fxEnd, "baseline") &&
			flexKeywordIn(justify, fxStretch, fxStart, fxEnd, fxCenter, flexStartKeyword, fxFlexEnd)
	default:
		return flexKeywordIn(align, overflowAuto, fxStretch, flexStartKeyword, fxFlexEnd, fxCenter, fxStart, fxEnd, "baseline") &&
			flexKeywordIn(justify, overflowAuto, fxStretch, fxStart, fxEnd, fxCenter, flexStartKeyword, fxFlexEnd)
	}
}

func validFlexShorthandValue(val string) bool {
	if val == cssDisplayNone || val == overflowAuto {
		return true
	}

	tokens := strings.Fields(val)
	switch len(tokens) {
	case 1:
		return validFlexFactor(tokens[0]) || flexIsBasis(tokens[0])
	case 2:
		return validFlexFactor(tokens[0]) && (validFlexFactor(tokens[1]) || flexIsBasis(tokens[1]))
	case 3:
		return validFlexFactor(tokens[0]) && validFlexFactor(tokens[1]) && flexIsBasis(tokens[2])
	default:
		return false
	}
}

// expandFlexDeclaration expands gap, flex-flow, place-* and flex into their
// longhands so shorthand and longhands compete in source order. Omitted
// parts reset to the shorthand initials, mirroring the apply parsers.
func expandFlexDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	switch prop {
	case gapKeyword, "grid-gap":
		return expandGapDeclaration(value)
	case "flex-flow":
		return expandFlexFlowDeclaration(value)
	case "place-content":
		align, justify, ok := splitPlacePair(strings.ToLower(strings.TrimSpace(value)))
		if !ok {
			return nil, false
		}

		return []logicalPropDecl{
			{prop: "align-content", val: align},
			{prop: "justify-content", val: justify},
		}, true
	case "place-items":
		align, justify, ok := splitPlacePair(strings.ToLower(strings.TrimSpace(value)))
		if !ok {
			return nil, false
		}

		return []logicalPropDecl{
			{prop: "align-items", val: align},
			{prop: "justify-items", val: justify},
		}, true
	case "place-self":
		align, justify, ok := splitPlacePair(strings.ToLower(strings.TrimSpace(value)))
		if !ok {
			return nil, false
		}

		return []logicalPropDecl{
			{prop: "align-self", val: align},
			{prop: "justify-self", val: justify},
		}, true
	case flexKeyword:
		return expandFlexShorthandDeclaration(value)
	default:
		return nil, false
	}
}

func expandGapDeclaration(value string) ([]logicalPropDecl, bool) {
	tokens := strings.Fields(strings.TrimSpace(value))
	if len(tokens) == 0 || len(tokens) > 2 {
		return nil, false
	}

	row, col := tokens[0], tokens[0]
	if len(tokens) == 2 {
		col = tokens[1]
	}

	return []logicalPropDecl{
		{prop: "row-gap", val: row},
		{prop: "column-gap", val: col},
	}, true
}

func expandFlexFlowDeclaration(value string) ([]logicalPropDecl, bool) {
	dir, wrap := fxRow, cssWhiteSpaceNowrap
	found := false

	for _, tok := range strings.Fields(strings.ToLower(strings.TrimSpace(value))) {
		switch tok {
		case fxRow, fxCol, fxRowRev, fxColRev:
			dir, found = tok, true
		case cssWhiteSpaceNowrap, fxWrap, fxWrapRev:
			wrap, found = tok, true
		default:
			return nil, false
		}
	}

	if !found {
		return nil, false
	}

	return []logicalPropDecl{
		{prop: "flex-direction", val: dir},
		{prop: "flex-wrap", val: wrap},
	}, true
}

func expandFlexShorthandDeclaration(value string) ([]logicalPropDecl, bool) {
	val := strings.ToLower(strings.TrimSpace(value))
	decl := func(grow, shrink, basis string) ([]logicalPropDecl, bool) {
		return []logicalPropDecl{
			{prop: "flex-grow", val: grow},
			{prop: "flex-shrink", val: shrink},
			{prop: "flex-basis", val: basis},
		}, true
	}

	switch val {
	case cssDisplayNone:
		return decl("0", "0", overflowAuto)
	case overflowAuto:
		return decl("1", "1", overflowAuto)
	}

	tokens := strings.Fields(val)
	switch len(tokens) {
	case 1:
		if validFlexFactor(tokens[0]) {
			return decl(tokens[0], "1", "0%")
		}

		if flexIsBasis(tokens[0]) {
			return decl("1", "1", tokens[0])
		}
	case 2:
		if !validFlexFactor(tokens[0]) {
			return nil, false
		}

		if validFlexFactor(tokens[1]) {
			return decl(tokens[0], tokens[1], "0%")
		}

		if flexIsBasis(tokens[1]) {
			return decl(tokens[0], "1", tokens[1])
		}
	case 3:
		if validFlexFactor(tokens[0]) && validFlexFactor(tokens[1]) && flexIsBasis(tokens[2]) {
			return decl(tokens[0], tokens[1], tokens[2])
		}
	}

	return nil, false
}
