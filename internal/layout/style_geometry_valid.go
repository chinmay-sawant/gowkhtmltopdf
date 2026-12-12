package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

// validLineGeometryCascadeValue rejects malformed text-box, initial-letter
// and line-height declarations before the cascade picks a winner, so a bad
// later declaration leaves the earlier valid one in force. Accepted sets
// mirror the apply handlers in style_text_box_props.go,
// style_initial_letter_props.go and applyTextLayoutProps. var() and
// CSS-wide keywords pass through unchanged.
//
//nolint:cyclop // validLineGeometryCascadeValue keeps its decision branches together
func validLineGeometryCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case textBoxProperty, "initial-letter-align", "initial-letter-wrap":
		var scratch ResolvedStyle

		scratch.FontSize = 16

		if prop == textBoxProperty {
			return applyTextBoxProps(&scratch, prop, val, containValidateFontSize, nil, nil, false)
		}

		return applyInitialLetterProps(&scratch, prop, val, containValidateFontSize, nil, nil, false)
	case "text-box-trim":
		_, ok := parseTextBoxTrim(val)

		return ok
	case "text-box-edge":
		_, _, ok := parseTextBoxEdge(val)

		return ok
	case "initial-letter":
		if val == initialLetterNormal {
			return true
		}

		tokens := strings.Fields(val)
		if len(tokens) == 0 || len(tokens) > 3 {
			return false
		}

		_, _, ok := parseInitialLetterTokens(tokens)

		return ok
	case "line-height":
		return validLineHeightValue(val)
	case linePaddingProp:
		return linePaddingLengthAccepted(value)
	case lineFitEdgeProp:
		return val == lineFitEdgeLeading || val == lineFitEdgeText
	default:
		return true
	}
}

func validLineHeightValue(val string) bool {
	if val == contentNormal {
		return true
	}

	if ratio, ok := css.ParseNumber(val); ok {
		return ratio >= 0
	}

	if number, unit, ok := css.ParseLength(val); ok && number >= 0 {
		if unit == "%" {
			return true
		}

		_, ok := lengthToPt(number, unit, containValidateFontSize)

		return ok
	}

	return false
}

// validBaselineCascadeValue rejects malformed direction, writing-mode,
// vertical-align and baseline selector declarations before the cascade
// picks a winner. Accepted sets mirror their setters. var() and CSS-wide
// keywords pass through unchanged.
//
//nolint:cyclop,funlen // validBaselineCascadeValue keeps its decision branches together
func validBaselineCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case directionProperty:
		return val == cssDirectionLTR || val == cssDirectionRTL
	case "writing-mode":
		return val == writingModeHorizontalTB || val == writingModeVerticalRL || val == writingModeVerticalLR
	case "vertical-align":
		switch val {
		case namedFlowKeywordBaseline, cssVerticalAlignTop, cssVerticalAlignMiddle,
			cssVerticalAlignBottom, verticalAlignSub, verticalAlignSuper:
			return true
		}

		_, ok := plainLength(val, containValidateFontSize, 0)

		return ok
	case unicodeBidiProperty:
		return isUnicodeBidiValue(val)
	case "text-orientation":
		return val == textOrientationMixed || val == textOrientationUpright || val == textOrientationSideways
	case "baseline-source":
		return val == baselineSourceAuto || val == baselineSourceFirst || val == baselineSourceLast
	case "glyph-orientation-vertical":
		if val == overflowAuto {
			return true
		}

		_, ok := glyphOrientationVerticalDegreesValue(val)

		return ok
	case "text-combine-upright":
		_, ok := parseTextCombineUpright(val)

		return ok
	case dominantBaselineProperty:
		switch val {
		case "auto", initialLetterAlignAlpha, initialLetterAlignHanging,
			initialLetterAlignIdeo, cssVerticalAlignMiddle, baselineCentral,
			baselineMath, baselineBeforeEdge, baselineAfterEdge:
			return true
		}

		return false
	case alignmentBaselineProperty:
		switch val {
		case "auto", namedFlowKeywordBaseline, initialLetterAlignAlpha, initialLetterAlignHanging,
			initialLetterAlignIdeo, cssVerticalAlignMiddle, baselineCentral,
			baselineMath, baselineBeforeEdge, baselineAfterEdge, "before-edge", "after-edge":
			return true
		}

		return false
	default:
		return true
	}
}

// expandTextBoxDeclaration expands the text-box shorthand into its trim and
// edge longhands so shorthand and longhands compete in source order. The
// shorthand resets trim to none and edge to auto before setting the tokens
// it carries. An unreadable value expands to nothing, leaving earlier
// declarations intact.
func expandTextBoxDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != textBoxProperty {
		return nil, false
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" || containsVarFunc(val) || tableWideKeyword(val) {
		return nil, false
	}

	if val == contentNormal {
		return []logicalPropDecl{
			{prop: "text-box-trim", val: cssDisplayNone},
			{prop: "text-box-edge", val: overflowAuto},
		}, true
	}

	parts := strings.Fields(val)
	trim := cssDisplayNone
	rest := parts

	if parsed, ok := parseTextBoxTrim(parts[0]); ok {
		trim, rest = parsed, parts[1:]
	}

	edge := overflowAuto

	if len(rest) > 0 {
		if _, _, ok := parseTextBoxEdge(strings.Join(rest, " ")); !ok {
			return nil, true
		}

		edge = strings.Join(rest, " ")
	}

	return []logicalPropDecl{
		{prop: "text-box-trim", val: trim},
		{prop: "text-box-edge", val: edge},
	}, true
}
