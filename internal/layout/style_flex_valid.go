package layout

import (
	"math"
	"strconv"
	"strings"
)

const (
	flexPairTokenCount   = 2
	flexTripleTokenCount = 3
)

// validFlexCascadeValue rejects malformed flex, alignment and gap
// declarations before the cascade picks a winner, so a bad later
// declaration leaves the earlier valid one in force. Accepted sets mirror
// the setters in style_properties.go and the parsers in style_values.go.
// var() and CSS-wide keywords pass through unchanged.
//
//nolint:cyclop,funlen // validFlexCascadeValue keeps its decision branches together
func validFlexCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case flexDirectionProperty:
		return flexKeywordIn(val, fxRow, fxCol, fxRowRev, fxColRev)
	case flexWrapProperty:
		return flexKeywordIn(val, cssWhiteSpaceNowrap, fxWrap, fxWrapRev)
	case justifyContentProperty:
		return flexKeywordIn(val, flexStartKeyword, fxFlexEnd, fxCenter, fxBetween, fxAround, fxEvenly, fxStart, fxEnd)
	case alignItemsProperty:
		return flexKeywordIn(val, fxStretch, flexStartKeyword, fxFlexEnd, fxCenter, fxStart, fxEnd, namedFlowKeywordBaseline)
	case alignContentProperty:
		return flexKeywordIn(val, flexStartKeyword, fxFlexEnd, fxCenter, fxBetween,
			fxAround, fxEvenly, fxStretch, fxStart, fxEnd)
	case alignSelfProperty:
		return flexKeywordIn(val, overflowAuto, fxStretch, flexStartKeyword, fxFlexEnd,
			fxCenter, fxStart, fxEnd, namedFlowKeywordBaseline)
	case justifyItemsProperty:
		return flexKeywordIn(val, fxStretch, fxStart, fxEnd, fxCenter, flexStartKeyword, fxFlexEnd)
	case justifySelfProperty:
		return flexKeywordIn(val, overflowAuto, fxStretch, fxStart, fxEnd, fxCenter, flexStartKeyword, fxFlexEnd)
	case flexGrowProperty, flexShrinkProperty:
		return validFlexFactor(val)
	case flexBasisProperty:
		return validFlexBasisToken(val)
	case orderProperty:
		_, err := strconv.Atoi(val)

		return err == nil
	case flexLineCountProperty:
		n, err := strconv.Atoi(val)

		return err == nil && n > 0
	case gapKeyword, gridGapProperty:
		return validFlexGapValue(val, true)
	case rowGapProperty, gridRowGapProperty:
		return validFlexGapValue(val, false)
	case columnGapProperty, gridColumnGapProperty:
		return val == contentNormal || validFlexGapValue(val, false)
	case flexFlowProperty:
		return validFlexFlowValue(val)
	case placeContentProperty:
		return validPlacePair(val, alignContentProperty)
	case placeItemsProperty:
		return validPlacePair(val, alignItemsProperty)
	case placeSelfProperty:
		return validPlacePair(val, alignSelfProperty)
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
	if val == overflowAuto || val == fieldSizingContent {
		return true
	}

	if _, ok := lengthBox(val, containValidateFontSize, 0, overflowAuto); ok {
		return true
	}

	return flexIsBasis(val)
}

func validFlexGapValue(val string, shorthand bool) bool {
	tokens := splitTopLevelWhitespace(val)
	if len(tokens) == 0 || len(tokens) > 2 {
		return false
	}

	if !shorthand && len(tokens) != 1 {
		return false
	}

	for _, tok := range tokens {
		if shorthand {
			if _, _, ok := parseGapComponent(tok, containValidateFontSize, 0); !ok {
				return false
			}

			continue
		}

		if v, ok := lengthBox(tok, containValidateFontSize, 0, cssDisplayNone); !ok || v < 0 {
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
	case alignContentProperty:
		return flexKeywordIn(align, flexStartKeyword, fxFlexEnd, fxCenter, fxBetween,
			fxAround, fxEvenly, fxStretch, fxStart, fxEnd) &&
			flexKeywordIn(justify, flexStartKeyword, fxFlexEnd, fxCenter, fxBetween, fxAround, fxEvenly, fxStart, fxEnd)
	case alignItemsProperty:
		return flexKeywordIn(align, fxStretch, flexStartKeyword, fxFlexEnd, fxCenter,
			fxStart, fxEnd, namedFlowKeywordBaseline) &&
			flexKeywordIn(justify, fxStretch, fxStart, fxEnd, fxCenter, flexStartKeyword, fxFlexEnd)
	default:
		return flexKeywordIn(align, overflowAuto, fxStretch, flexStartKeyword, fxFlexEnd,
			fxCenter, fxStart, fxEnd, namedFlowKeywordBaseline) &&
			flexKeywordIn(justify, overflowAuto, fxStretch, fxStart, fxEnd, fxCenter, flexStartKeyword, fxFlexEnd)
	}
}

//nolint:cyclop // validFlexShorthandValue keeps its decision branches together
func validFlexShorthandValue(val string) bool {
	if val == cssDisplayNone || val == overflowAuto {
		return true
	}

	tokens := strings.Fields(val)
	switch len(tokens) {
	case 1:
		return validFlexFactor(tokens[0]) || flexIsBasis(tokens[0])
	case flexPairTokenCount:
		return validFlexFactor(tokens[0]) && (validFlexFactor(tokens[1]) || flexIsBasis(tokens[1]))
	case flexTripleTokenCount:
		return validFlexFactor(tokens[0]) && validFlexFactor(tokens[1]) && flexIsBasis(tokens[2])
	default:
		return false
	}
}

// expandFlexDeclaration expands gap, flex-flow, place-* and flex into their
// longhands so shorthand and longhands compete in source order. Omitted
// parts reset to the shorthand initials, mirroring the apply parsers.
//
//nolint:cyclop // expandFlexDeclaration keeps its decision branches together
func expandFlexDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	switch prop {
	case gapKeyword, gridGapProperty:
		return expandGapDeclaration(value)
	case flexFlowProperty:
		return expandFlexFlowDeclaration(value)
	case placeContentProperty:
		align, justify, ok := splitPlacePair(strings.ToLower(strings.TrimSpace(value)))
		if !ok {
			return nil, false
		}

		return []logicalPropDecl{
			{prop: alignContentProperty, val: align},
			{prop: justifyContentProperty, val: justify},
		}, true
	case placeItemsProperty:
		align, justify, ok := splitPlacePair(strings.ToLower(strings.TrimSpace(value)))
		if !ok {
			return nil, false
		}

		return []logicalPropDecl{
			{prop: alignItemsProperty, val: align},
			{prop: justifyItemsProperty, val: justify},
		}, true
	case placeSelfProperty:
		align, justify, ok := splitPlacePair(strings.ToLower(strings.TrimSpace(value)))
		if !ok {
			return nil, false
		}

		return []logicalPropDecl{
			{prop: alignSelfProperty, val: align},
			{prop: justifySelfProperty, val: justify},
		}, true
	case flexKeyword:
		return expandFlexShorthandDeclaration(value)
	default:
		return nil, false
	}
}

func expandGapDeclaration(value string) ([]logicalPropDecl, bool) {
	tokens := splitTopLevelWhitespace(value)
	if len(tokens) == 0 || len(tokens) > 2 {
		return nil, false
	}

	row, col := tokens[0], tokens[0]
	if len(tokens) == flexPairTokenCount {
		col = tokens[1]
	}

	return []logicalPropDecl{
		{prop: rowGapProperty, val: row},
		{prop: columnGapProperty, val: col},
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
		{prop: flexDirectionProperty, val: dir},
		{prop: flexWrapProperty, val: wrap},
	}, true
}

//nolint:cyclop // expandFlexShorthandDeclaration keeps its decision branches together
func expandFlexShorthandDeclaration(value string) ([]logicalPropDecl, bool) {
	val := strings.ToLower(strings.TrimSpace(value))
	decl := func(grow, shrink, basis string) ([]logicalPropDecl, bool) {
		return []logicalPropDecl{
			{prop: flexGrowProperty, val: grow},
			{prop: flexShrinkProperty, val: shrink},
			{prop: flexBasisProperty, val: basis},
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
	case flexPairTokenCount:
		if !validFlexFactor(tokens[0]) {
			return nil, false
		}

		if validFlexFactor(tokens[1]) {
			return decl(tokens[0], tokens[1], "0%")
		}

		if flexIsBasis(tokens[1]) {
			return decl(tokens[0], "1", tokens[1])
		}
	case flexTripleTokenCount:
		if validFlexFactor(tokens[0]) && validFlexFactor(tokens[1]) && flexIsBasis(tokens[2]) {
			return decl(tokens[0], tokens[1], tokens[2])
		}
	}

	return nil, false
}
