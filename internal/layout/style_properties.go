package layout

import (
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const (
	avoidColumnValue = "avoid-column"
)

const (
	borderRadiusValueCount  = 4
	borderRadiusPairCount   = 2
	borderRadiusTripleCount = 3
	twoTokens               = 2
	propMarginInlineStart   = "margin-inline-start"
	propMarginInlineEnd     = "margin-inline-end"
	propMarginBlockStart    = "margin-block-start"
	propMarginBlockEnd      = "margin-block-end"
	propPaddingInlineStart  = "padding-inline-start"
	propPaddingInlineEnd    = "padding-inline-end"
	propPaddingBlockStart   = "padding-block-start"
	propPaddingBlockEnd     = "padding-block-end"
	propBlockSize           = "block-size"
	propMinInlineSize       = "min-inline-size"
	propMaxInlineSize       = "max-inline-size"
	propMinBlockSize        = "min-block-size"
	propMaxBlockSize        = "max-block-size"

	gridRowStartProp    = "grid-row-start"
	gridColumnStartProp = "grid-column-start"

	insetTwoSideCount   = 2
	insetThreeSideCount = 3

	verticalAlignSubFactor        = 0.2
	verticalAlignSuperFactor      = 0.4
	verticalAlignLineHeightFactor = 1.2
	percentDivisor                = 100.0
)

func applyDisplayGroup(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	if applyDisplayFlowProps(style, prop, value) {
		return true
	}

	return applyDisplayEffectProps(style, prop, value)
}

// applyDisplayFlowProps owns the display/position/float/clear/box-sizing/
// writing-mode/overflow keyword properties.
//
//nolint:cyclop // display/flow keyword properties
func applyDisplayFlowProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "display":
		setDisplayKeyword(style, value)
	case propPosition:
		setPositionKeyword(style, value)
	case floatKeyword:
		setFloatKeyword(style, value)
	case clearKeyword:
		setClearKeyword(style, value)
	case "box-sizing":
		setBoxSizingKeyword(style, value)
	case "writing-mode":
		setWritingModeKeyword(style, value)
	case directionProperty:
		val := strings.ToLower(strings.TrimSpace(value))
		if val == cssDirectionLTR || val == cssDirectionRTL {
			style.Direction = val
		}
	case overflowProperty, overflowXProperty, overflowYProperty:
		setOverflowKeyword(style, prop, value)
	default:
		return false
	}

	return true
}

func setDisplayKeyword(style *ResolvedStyle, value string) {
	switch value {
	case displayBlock, floatRefInline, cssDisplayNone, displayListItem, displayTable, displayTableRow, displayTableCell,
		displayRowGroup, displayHeaderGroup, displayFooterGroup,
		cssDisplayInlineBlock, displayTableCaption, "table-column", "table-column-group",
		displayFlex, displayInlineFlex, displayGrid, displayInlineGrid, displaySubgrid, displayFlowRoot:
		style.Display = value
	case "-webkit-box":
		// Legacy 2009 flexible box. Map to modern flex so remapped
		// -webkit-box-align/orient/pack/flex participate in layout.
		style.Display = displayFlex
		style.IsWebkitBox = true
		style.WhiteSpace = cssWhiteSpaceNowrap
	case "-webkit-inline-box":
		style.Display = displayInlineFlex
		style.IsWebkitBox = true
		style.WhiteSpace = cssWhiteSpaceNowrap
	}
}

func setPositionKeyword(style *ResolvedStyle, value string) {
	switch value {
	case "static", "relative", "absolute", positionFixed, "sticky":
		style.Position = value
	}
}

func setFloatKeyword(style *ResolvedStyle, value string) {
	switch value {
	case floatLeft, floatRight, cssDisplayNone, footnoteFloatValue:
		style.Float = value
	}
}

func setClearKeyword(style *ResolvedStyle, value string) {
	switch value {
	case floatLeft, floatRight, clearBoth, cssDisplayNone:
		style.Clear = value
	}
}

func setBoxSizingKeyword(style *ResolvedStyle, value string) {
	switch value {
	case "content-box", borderBox:
		style.BoxSizing = value
	}
}

// setOverflowKeyword applies overflow on either axis; a non-visible overflow
// on an axis creates a sticky scrollport (CSS Position 3).
func setOverflowKeyword(style *ResolvedStyle, prop, value string) {
	overflow, ok := parseOverflowKeyword(value)
	if !ok {
		return
	}

	switch prop {
	case overflowProperty:
		style.Overflow = overflow
		style.OverflowX = overflow
		style.OverflowY = overflow
	case overflowXProperty:
		style.OverflowX = overflow
		if overflow != visibleKeyword {
			style.Overflow = overflow
		}
	case overflowYProperty:
		style.OverflowY = overflow
		if overflow != visibleKeyword {
			style.Overflow = overflow
		}
	}
}

func setWritingModeKeyword(style *ResolvedStyle, value string) {
	switch value {
	case writingModeHorizontalTB, writingModeVerticalRL, writingModeVerticalLR:
		style.WritingMode = value
	}
}

// applyDisplayEffectProps owns z-index, opacity, filter:opacity() and visibility.
func applyDisplayEffectProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case propZIndex:
		setZIndexValue(style, value)
	case "opacity":
		setOpacityValue(style, value)
	case "filter":
		setFilterValue(style, value)
	case "backdrop-filter":
		setBackdropFilterValue(style, value)
	case "inline-sizing":
		style.InlineSizing = strings.ToLower(value)
	case "visibility":
		setVisibilityValue(style, value)
	default:
		return false
	}

	return true
}

func setZIndexValue(style *ResolvedStyle, value string) {
	if value == overflowAuto {
		style.ZIndexSet = false
		style.ZIndex = 0
	} else if v, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
		style.ZIndex = v
		style.ZIndexSet = true
	}
}

func setOpacityValue(style *ResolvedStyle, value string) {
	if v, ok := parseOpacityValue(value); ok {
		style.Opacity = v
	}
}

func setFilterValue(style *ResolvedStyle, value string) {
	style.Filter = value
	if v, ok := parseFilterOpacity(value); ok {
		style.Opacity *= v
	}
}

func setVisibilityValue(style *ResolvedStyle, value string) {
	switch value {
	case visibleKeyword, overflowHidden, borderCollapseValue:
		style.Visibility = value
	}
}

// applyPositionGroup handles the top/right/bottom/left offsets.
func applyPositionGroup(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	if applyLogicalInset(style, prop, value, fsize, ctx) {
		return true
	}

	switch prop {
	case cssVerticalAlignTop:
		style.setInset(insetTop, value, fsize, ctx.viewportH)
	case floatRight:
		style.setInset(insetRight, value, fsize, ctx.viewportW)
	case cssVerticalAlignBottom:
		style.setInset(insetBottom, value, fsize, ctx.viewportH)
	case floatLeft:
		style.setInset(insetLeft, value, fsize, ctx.viewportW)
	default:
		return false
	}

	return true
}

// applyFlexGroup handles flex layout props and the gap family.
func applyFlexGroup(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	switch prop {
	case gapKeyword, rowGapProperty, columnGapProperty, gridGapProperty, gridRowGapProperty, gridColumnGapProperty:
		return applyGapProps(style, prop, value, fsize, ctx)
	case flexDirectionProperty, flexWrapProperty, justifyContentProperty, alignItemsProperty,
		alignContentProperty, alignSelfProperty, justifyItemsProperty, justifySelfProperty,
		flexFlowProperty, placeContentProperty, placeItemsProperty, placeSelfProperty:
		return applyFlexAlignmentProps(style, prop, value)
	case flexKeyword, flexGrowProperty, flexShrinkProperty, flexBasisProperty, flexLineCountProperty, orderProperty:
		return applyFlexBasisProps(style, prop, value, fsize, ctx)
	default:
		return false
	}
}

// applyFlexAlignmentProps owns the flex/grid alignment keywords.
func applyFlexAlignmentProps(style *ResolvedStyle, prop, value string) bool {
	if applyPlaceAndFlowShorthands(style, prop, value) {
		return true
	}

	return applyFlexKeywordProps(style, prop, value)
}

func applyFlexKeywordProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case flexDirectionProperty:
		setFlexDirectionValue(style, value)
	case flexWrapProperty:
		setFlexWrapValue(style, value)
	case justifyContentProperty:
		setJustifyContentValue(style, value)
	case alignItemsProperty:
		setAlignItemsValue(style, value)
	case alignContentProperty:
		setAlignContentValue(style, value)
	case alignSelfProperty:
		setAlignSelfValue(style, value)
	case justifyItemsProperty:
		setJustifyItemsValue(style, value)
	case justifySelfProperty:
		setJustifySelfValue(style, value)
	default:
		return false
	}

	return true
}

func applyPlaceAndFlowShorthands(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case flexFlowProperty:
		parseFlexFlow(style, value)
	case placeContentProperty:
		parsePlaceContent(style, value)
	case placeItemsProperty:
		parsePlaceItems(style, value)
	case placeSelfProperty:
		parsePlaceSelf(style, value)
	default:
		return false
	}

	return true
}

func setFlexDirectionValue(style *ResolvedStyle, value string) {
	switch value {
	case fxRow, fxCol, fxRowRev, fxColRev:
		style.FlexDirection = value
	}
}

func setFlexWrapValue(style *ResolvedStyle, value string) {
	if value == cssWhiteSpaceNowrap || value == fxWrap || value == fxWrapRev {
		style.FlexWrap = value
	}
}

func setJustifyContentValue(style *ResolvedStyle, value string) {
	switch value {
	case flexStartKeyword, fxFlexEnd, fxCenter, fxBetween, fxAround, fxEvenly, fxStart, fxEnd:
		style.JustifyContent = value
	}
}

func setAlignItemsValue(style *ResolvedStyle, value string) {
	switch value {
	case fxStretch, flexStartKeyword, fxFlexEnd, fxCenter, fxStart, fxEnd, namedFlowKeywordBaseline:
		style.AlignItems = value
	}
}

func setAlignContentValue(style *ResolvedStyle, value string) {
	switch value {
	case flexStartKeyword, fxFlexEnd, fxCenter, fxBetween, fxAround,
		fxEvenly, fxStretch, fxStart, fxEnd:
		style.AlignContent = value
	}
}

func setAlignSelfValue(style *ResolvedStyle, value string) {
	switch value {
	case overflowAuto, fxStretch, flexStartKeyword, fxFlexEnd, fxCenter, fxStart, fxEnd, namedFlowKeywordBaseline:
		style.AlignSelf = value
	}
}

func setJustifyItemsValue(style *ResolvedStyle, value string) {
	switch value {
	case fxStretch, fxStart, fxEnd, fxCenter, flexStartKeyword, fxFlexEnd:
		style.JustifyItems = value
	}
}

func setJustifySelfValue(style *ResolvedStyle, value string) {
	switch value {
	case overflowAuto, fxStretch, fxStart, fxEnd, fxCenter, flexStartKeyword, fxFlexEnd:
		style.JustifySelf = value
	}
}

// applyFlexBasisProps owns the flex shorthand, grow/shrink/basis and order.
func applyFlexBasisProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case flexKeyword:
		parseFlexShorthand(style, value, fsize, ctx.viewportW)
	case flexGrowProperty:
		setFlexGrowValue(style, value)
	case flexShrinkProperty:
		setFlexShrinkValue(style, value)
	case flexBasisProperty:
		setFlexBasisValue(style, value, fsize, ctx.viewportW)
	case flexLineCountProperty:
		setFlexLineCountValue(style, value)
	case orderProperty:
		setFlexOrderValue(style, value)
	default:
		return false
	}

	return true
}

func setFlexGrowValue(style *ResolvedStyle, value string) {
	if v, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil && v >= 0 {
		style.FlexGrow = v
	}
}

func setFlexShrinkValue(style *ResolvedStyle, value string) {
	if v, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil && v >= 0 {
		style.FlexShrink = v
	}
}

func setFlexBasisValue(style *ResolvedStyle, value string, fsize, viewportW float64) {
	if value == overflowAuto {
		style.FlexBasis = -1
		style.FlexBasisPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		style.FlexBasisPercent = v
		style.FlexBasis = -1
	} else if v, ok := lengthBox(value, fsize, viewportW, overflowAuto); ok {
		style.FlexBasis = v
		style.FlexBasisPercent = -1
	}
}

func setFlexLineCountValue(style *ResolvedStyle, value string) {
	if v, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && v > 0 {
		style.FlexLineCount = v
	}
}

func setFlexOrderValue(style *ResolvedStyle, value string) {
	if v, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
		style.FlexOrder = v
	}
}

// applyGridGroup handles grid template/placement props.
func applyGridGroup(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	if applyGridTemplateProps(style, prop, value) {
		return true
	}

	return applyGridPlacementProps(style, prop, value)
}

func applyGridTemplateProps(style *ResolvedStyle, prop, value string) bool {
	if applyGridTemplateCoreProps(style, prop, value) {
		return true
	}

	return applyGridTemplateAutoProps(style, prop, value)
}

func applyGridTemplateCoreProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "grid-template-columns":
		style.GridTemplateColumns = value
	case "grid-template-rows":
		style.GridTemplateRows = value
	case "grid-template-areas":
		style.GridTemplateAreas = value
	case "grid-area":
		parseGridArea(style, value)
	default:
		return false
	}

	return true
}

func applyGridTemplateAutoProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "grid-auto-flow":
		style.GridAutoFlow = parseGridAutoFlowValue(value)
	case "grid-auto-columns":
		style.GridAutoColumns = strings.TrimSpace(value)
	case "grid-auto-rows":
		style.GridAutoRows = strings.TrimSpace(value)
	case "grid-template":
		parseGridTemplateShorthand(style, value)
	case "grid":
		parseGridShorthand(style, value)
	default:
		return false
	}

	return true
}

func applyGridPlacementProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "grid-column":
		parseGridColumn(style, value)
	case gridColumnStartProp:
		setGridStartIndex(style, gridColumnStartProp, value)
	case "grid-column-end":
		applyGridEndOnly(style, false, value)
	case "grid-row":
		parseGridRow(style, value)
	case gridRowStartProp:
		setGridStartIndex(style, gridRowStartProp, value)
	case "grid-row-end":
		applyGridEndOnly(style, true, value)
	default:
		return false
	}

	return true
}

func setGridStartValue(style *ResolvedStyle, prop string, line int) {
	if prop == gridRowStartProp {
		style.GridRowStart = line
	} else {
		style.GridColumnStart = line
	}
}

// setGridStartIndex parses a grid line index: auto (0), -1, or positive. Ignores [name].
func setGridStartIndex(style *ResolvedStyle, prop, value string) {
	clean := strings.TrimSpace(stripGridLineNames(value))

	if clean == "" || strings.EqualFold(clean, "auto") {
		setGridStartValue(style, prop, 0)

		return
	}

	if strings.HasPrefix(clean, "[") {
		return
	}

	line, err := strconv.Atoi(clean)
	if err != nil || line == 0 {
		return
	}

	setGridStartValue(style, prop, line)
}

// applyBoxGroup handles the sizing and box props (width/height/margins/padding).
func applyBoxGroup(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	if applyBoxSizingProps(style, prop, value, fsize, ctx) {
		return true
	}

	if applyLogicalBoxProps(style, prop, value, fsize, ctx) {
		return true
	}

	return applyBoxSpacingProps(style, prop, value, fsize, ctx.viewportW)
}

func applyBoxSizingProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case "width", "height":
		return applyBoxMainSizeProps(style, prop, value, fsize, ctx)
	case "min-width", "min-height":
		return applyBoxMinExtentProps(style, prop, value, fsize, ctx)
	case "max-width", "max-height":
		return applyBoxMaxExtentProps(style, prop, value, fsize, ctx)
	default:
		return false
	}
}

func applyBoxSpacingProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case "margin":
		return applyMarginShorthandProps(style, value, fsize, viewportW)
	case "margin-top", "margin-bottom":
		return applyMarginVerticalProps(style, prop, value, fsize, viewportW)
	case "margin-right", "margin-left":
		return applyMarginHorizontalProps(style, prop, value, fsize, viewportW)
	case "padding":
		return applyPaddingShorthandProps(style, value, fsize, viewportW)
	case "padding-top", "padding-right", "padding-bottom", "padding-left":
		return applyPaddingSideProps(style, prop, value, fsize, viewportW)
	default:
		return false
	}
}

func applyBoxMainSizeProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case widthProperty:
		return setWidthValue(style, value, fsize, ctx)
	case heightProperty:
		return setHeightValue(style, value, fsize, ctx)
	default:
		return false
	}
}

//nolint:nestif // width parsing preserves intrinsic and deferred flex values in order
func setWidthValue(style *ResolvedStyle, value string, fsize float64, ctx *styleContext) bool {
	value = strings.TrimSpace(value)
	if value == maxContentKeyword {
		style.Width = widthMaxContent
		style.WidthPercent = -1
	} else if value == minContentKeyword {
		style.Width = widthMinContent
		style.WidthPercent = -1
	} else if calcPercent, calcAbsolute, ok := calcFlexWidth(value, fsize); ok {
		if calcPercent >= 0 {
			style.WidthPercent = calcPercent
			style.Width = -1
		} else {
			style.Width = calcAbsolute
			style.WidthPercent = -1
		}
	} else if value == overflowAuto {
		style.Width = -1
		style.WidthPercent = -1
	} else if v, ok := vminVmaxPt(value, ctx.viewportW, ctx.viewportH); ok {
		style.Width = v
		style.WidthPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		// Resolve % against the layout containing block (availW), not
		// the viewport — nested width:100% must fill the parent cell.
		style.WidthPercent = v
		style.Width = -1
	} else if v, ok := lengthBox(value, fsize, ctx.viewportW, overflowAuto); ok {
		style.Width = v
		style.WidthPercent = -1
	}

	return true
}

//nolint:cyclop,nlreturn,wsl // the supported deferred calc grammar is intentionally small
func calcFlexWidth(value string, fsize float64) (float64, float64, bool) {
	if len(value) < len("calc()") || !strings.EqualFold(value[:5], "calc(") || value[len(value)-1] != ')' {
		return -1, 0, false
	}

	parts := strings.Fields(value[5 : len(value)-1])
	if len(parts) == 1 {
		if percent, unit, ok := css.ParseLength(parts[0]); ok && unit == "%" {
			return percent, 0, true
		}
		return -1, 0, false
	}
	if len(parts) != calcParts || (parts[1] != "+" && parts[1] != "-") {
		return -1, 0, false
	}

	for _, part := range []string{parts[0], parts[2]} {
		if _, unit, ok := css.ParseLength(part); ok && unit == "%" {
			other := parts[2]
			if part == parts[2] {
				other = parts[0]
			}
			absolute, parsed := lengthBox(other, fsize, 0, overflowAuto)
			if parsed {
				return -1, absolute, true
			}
		}
	}

	return -1, 0, false
}

func setHeightValue(style *ResolvedStyle, value string, fsize float64, ctx *styleContext) bool {
	if value == overflowAuto {
		style.Height = -1
		style.HeightPercent = -1
	} else if v, ok := vminVmaxPt(value, ctx.viewportW, ctx.viewportH); ok {
		style.Height = v
		style.HeightPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		// Defer % height to layout; indefinite containing block → auto
		// (cyclic percentage honesty for flex/grid children).
		style.HeightPercent = v
		style.Height = -1
	} else if v, ok := lengthBox(value, fsize, ctx.viewportH, overflowAuto); ok {
		style.Height = v
		style.HeightPercent = -1
	}

	return true
}

func applyBoxMinExtentProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case minWidthProperty:
		return setMinWidthValue(style, value, fsize, ctx.viewportW)
	case minHeightProperty:
		return setMinHeightValue(style, value, fsize, ctx.viewportH)
	default:
		return false
	}
}

func setMinWidthValue(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	style.MinWidthSet = true

	if value == overflowAuto || value == cssDisplayNone {
		style.MinWidth = 0
		style.MinWidthPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		style.MinWidthPercent = v
		style.MinWidth = 0
	} else if v, ok := lengthBox(value, fsize, viewportW, cssDisplayNone); ok {
		style.MinWidth = v
		style.MinWidthPercent = -1
	}

	return true
}

func setMinHeightValue(style *ResolvedStyle, value string, fsize, viewportH float64) bool {
	if value == overflowAuto || value == cssDisplayNone {
		style.MinHeight = 0
		style.MinHeightPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		style.MinHeightPercent = v
		style.MinHeight = 0
	} else if v, ok := lengthBox(value, fsize, viewportH, cssDisplayNone); ok {
		style.MinHeight = v
		style.MinHeightPercent = -1
	}

	return true
}

func applyBoxMaxExtentProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case maxWidthProperty:
		return setMaxWidthValue(style, value, fsize, ctx.viewportW)
	case maxHeightProperty:
		return setMaxHeightValue(style, value, fsize, ctx.viewportH)
	default:
		return false
	}
}

func setMaxWidthValue(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	if value == cssDisplayNone {
		style.MaxWidth = -1
		style.MaxWidthPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		style.MaxWidthPercent = v
		style.MaxWidth = -1
	} else if v, ok := lengthBox(value, fsize, viewportW, cssDisplayNone); ok {
		style.MaxWidth = v
		style.MaxWidthPercent = -1
	}

	return true
}

func setMaxHeightValue(style *ResolvedStyle, value string, fsize, viewportH float64) bool {
	if value == cssDisplayNone {
		style.MaxHeight = -1
		style.MaxHeightPercent = -1
	} else if v, unit, ok := css.ParseLength(value); ok && unit == "%" {
		style.MaxHeightPercent = v
		style.MaxHeight = -1
	} else if v, ok := lengthBox(value, fsize, viewportH, cssDisplayNone); ok {
		style.MaxHeight = v
		style.MaxHeightPercent = -1
	}

	return true
}

func applyMarginShorthandProps(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	setFourMargin(style, value, fsize, viewportW)

	return true
}

func applyMarginVerticalProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case "margin-top":
		style.MarginTop, style.MarginTopAuto = marginLenAuto(value, fsize, viewportW)
	case "margin-bottom":
		style.MarginBottom, style.MarginBottomAuto = marginLenAuto(value, fsize, viewportW)
	default:
		return false
	}

	return true
}

func applyMarginHorizontalProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case "margin-right":
		style.MarginRight, style.MarginRightAuto = marginLenAuto(value, fsize, viewportW)
	case "margin-left":
		style.MarginLeft, style.MarginLeftAuto = marginLenAuto(value, fsize, viewportW)
	default:
		return false
	}

	return true
}

func applyPaddingShorthandProps(style *ResolvedStyle, value string, fsize, viewportW float64) bool {
	setFour(style, value,
		&style.PaddingTop, &style.PaddingRight, &style.PaddingBottom, &style.PaddingLeft,
		fsize, viewportW)

	return true
}

func applyPaddingSideProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case "padding-top":
		style.PaddingTop = marginLen(value, fsize, viewportW)
	case "padding-right":
		style.PaddingRight = marginLen(value, fsize, viewportW)
	case "padding-bottom":
		style.PaddingBottom = marginLen(value, fsize, viewportW)
	case "padding-left":
		style.PaddingLeft = marginLen(value, fsize, viewportW)
	default:
		return false
	}

	return true
}

func mapsLogicalToPhysical(style *ResolvedStyle) bool {
	return style.WritingMode == "" || style.WritingMode == writingModeHorizontalTB
}

func applyLogicalBoxProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case cssPropMarginInline, propMarginInlineStart, propMarginInlineEnd,
		cssPropMarginBlock, propMarginBlockStart, propMarginBlockEnd:
		return applyLogicalMargin(style, prop, value, fsize, ctx.viewportW)
	case cssPropPaddingInline, propPaddingInlineStart, propPaddingInlineEnd,
		cssPropPaddingBlock, propPaddingBlockStart, propPaddingBlockEnd:
		return applyLogicalPadding(style, prop, value, fsize, ctx.viewportW)
	case containerInlineSize, propBlockSize,
		propMinInlineSize, propMaxInlineSize,
		propMinBlockSize, propMaxBlockSize:
		return applyLogicalSize(style, prop, value, fsize, ctx)
	default:
		return false
	}
}

func applyLogicalSize(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	if isVerticalWritingMode(style.WritingMode) {
		return applyLogicalSizeVertical(style, prop, value, fsize, ctx)
	}

	return applyLogicalSizeHorizontal(style, prop, value, fsize, ctx)
}

func applyLogicalSizeVertical(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case containerInlineSize:
		return setHeightValue(style, value, fsize, ctx)
	case propBlockSize:
		return setWidthValue(style, value, fsize, ctx)
	case propMinInlineSize:
		return setMinHeightValue(style, value, fsize, ctx.viewportH)
	case propMaxInlineSize:
		return setMaxHeightValue(style, value, fsize, ctx.viewportH)
	case propMinBlockSize:
		return setMinWidthValue(style, value, fsize, ctx.viewportW)
	case propMaxBlockSize:
		return setMaxWidthValue(style, value, fsize, ctx.viewportW)
	default:
		return false
	}
}

func applyLogicalSizeHorizontal(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case containerInlineSize:
		return setWidthValue(style, value, fsize, ctx)
	case propBlockSize:
		return setHeightValue(style, value, fsize, ctx)
	case propMinInlineSize:
		return setMinWidthValue(style, value, fsize, ctx.viewportW)
	case propMaxInlineSize:
		return setMaxWidthValue(style, value, fsize, ctx.viewportW)
	case propMinBlockSize:
		return setMinHeightValue(style, value, fsize, ctx.viewportH)
	case propMaxBlockSize:
		return setMaxHeightValue(style, value, fsize, ctx.viewportH)
	default:
		return false
	}
}

func applyLogicalInset(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case insetKeyword, cssPropInsetBlock, cssPropInsetInline,
		"inset-block-start", "inset-block-end",
		"inset-inline-start", "inset-inline-end":
		if mapsLogicalToPhysical(style) {
			assignLogicalInset(style, prop, value, fsize, ctx.viewportW, ctx.viewportH)
		}

		return true
	default:
		return false
	}
}

func assignLogicalInset(style *ResolvedStyle, prop, value string, fsize, viewportW, viewportH float64) {
	switch prop {
	case insetKeyword:
		applyInsetShorthand(style, value, fsize, viewportW, viewportH)
	case cssPropInsetBlock:
		start, end, parsed := logicalPair(value)
		if parsed {
			style.setInset(insetTop, start, fsize, viewportH)
			style.setInset(insetBottom, end, fsize, viewportH)
		}
	case cssPropInsetInline:
		start, end, parsed := logicalPair(value)
		if parsed {
			setInlineInset(style, true, start, fsize, viewportW)
			setInlineInset(style, false, end, fsize, viewportW)
		}
	case "inset-block-start":
		style.setInset(insetTop, value, fsize, viewportH)
	case "inset-block-end":
		style.setInset(insetBottom, value, fsize, viewportH)
	case "inset-inline-start":
		setInlineInset(style, true, value, fsize, viewportW)
	case "inset-inline-end":
		setInlineInset(style, false, value, fsize, viewportW)
	}
}

// setInlineInset writes an inline-start or inline-end inset to the physical
// side the element's direction selects: left for start in ltr, right in rtl.
func setInlineInset(style *ResolvedStyle, start bool, value string, fsize, viewportW float64) {
	if start != (style.Direction == cssDirectionRTL) {
		style.setInset(insetLeft, value, fsize, viewportW)

		return
	}

	style.setInset(insetRight, value, fsize, viewportW)
}

func applyInsetShorthand(style *ResolvedStyle, value string, fsize, viewportW, viewportH float64) {
	var val [4]string

	count := splitSpaceTokens(value, val[:])
	if count == 0 {
		return
	}

	top, right, bottom, left := val[0], val[0], val[0], val[0]

	switch {
	case count > insetThreeSideCount:
		top, right, bottom, left = val[0], val[1], val[2], val[3]
	case count == insetThreeSideCount:
		top, right, bottom, left = val[0], val[1], val[2], val[1]
	case count == insetTwoSideCount:
		top, right, bottom, left = val[0], val[1], val[0], val[1]
	}

	style.setInset(insetTop, top, fsize, viewportH)
	style.setInset(insetRight, right, fsize, viewportW)
	style.setInset(insetBottom, bottom, fsize, viewportH)
	style.setInset(insetLeft, left, fsize, viewportW)
}

func logicalPair(value string) (string, string, bool) {
	var tok [2]string

	n := splitSpaceTokens(value, tok[:])
	if n == 0 {
		return "", "", false
	}

	if n == 1 {
		return tok[0], tok[0], true
	}

	return tok[0], tok[1], true
}

// applyBorderGroup handles the border shorthand and per-side props.
//
//nolint:cyclop // border shorthand and per-side props
func applyBorderGroup(
	style *ResolvedStyle, prop, value string, fsize float64, _ *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	if applyOutlineProps(style, prop, value, fsize) {
		return true
	}

	if applyRadiusLonghand(style, prop, value, fsize) {
		return true
	}

	if ApplyCornerShapeProps(style, prop, value, fsize, setCornerShapeField) {
		return true
	}

	if ApplyBorderClipProps(style, prop, value, setBorderClipField) {
		return true
	}

	switch prop {
	case "border":
		return applyBorderAllSides(style, value, fsize)
	case borderTopProperty, borderRightProperty, borderBottomProperty, borderLeftProperty:
		return applyBorderOneSide(style, prop, value, fsize)
	case borderWidthKeyword, "border-top-width", "border-right-width", "border-bottom-width", "border-left-width":
		return applyBorderWidthProps(style, prop, value, fsize)
	case borderStyleKeyword, borderColorKeyword,
		"border-top-color", "border-right-color", "border-bottom-color", "border-left-color",
		"border-top-style", "border-right-style", "border-bottom-style", "border-left-style":
		return applyBorderStyleColorProps(style, prop, value)
	case "border-block", "border-block-start", "border-block-end",
		"border-block-width", "border-block-start-width", "border-block-end-width",
		"border-block-style", "border-block-start-style", "border-block-end-style",
		"border-block-color", "border-block-start-color", "border-block-end-color",
		"border-inline", "border-inline-start", "border-inline-end",
		"border-inline-width", "border-inline-start-width", "border-inline-end-width",
		"border-inline-style", "border-inline-start-style", "border-inline-end-style",
		"border-inline-color", "border-inline-start-color", "border-inline-end-color":
		return applyLogicalBorderProps(style, prop, value, fsize)
	case "border-image", "border-image-source", "border-image-slice",
		"border-image-width", "border-image-outset", "border-image-repeat":
		return applyBorderImageProps(style, prop, value)
	case "mask-border", "mask-border-source", "mask-border-slice",
		"mask-border-width", "mask-border-outset", "mask-border-repeat", "mask-border-mode",
		"-webkit-mask-box-image", "-webkit-mask-box-image-outset", "-webkit-mask-box-image-repeat",
		"-webkit-mask-box-image-slice", "-webkit-mask-box-image-source", "-webkit-mask-box-image-width":
		return applyMaskBorderProps(style, prop, value)
	case "border-radius":
		return setBorderRadius(style, value, fsize)
	default:
		return false
	}
}

// setBorderClipField stores one normalized advanced-edge value.
//
//nolint:cyclop // setBorderClipField keeps its decision branches together
func setBorderClipField(style *ResolvedStyle, prop, value string) {
	switch prop {
	case "border-clip":
		style.BorderClip = value
	case "border-top-clip":
		style.BorderTopClip = value
	case "border-right-clip":
		style.BorderRightClip = value
	case "border-bottom-clip":
		style.BorderBottomClip = value
	case "border-left-clip":
		style.BorderLeftClip = value
	case "border-block-clip":
		style.BorderBlockClip = value
	case "border-block-start-clip":
		style.BorderBlockStartClip = value
	case "border-block-end-clip":
		style.BorderBlockEndClip = value
	case "border-inline-clip":
		style.BorderInlineClip = value
	case "border-inline-start-clip":
		style.BorderInlineStartClip = value
	case "border-inline-end-clip":
		style.BorderInlineEndClip = value
	case "border-limit":
		style.BorderLimit = value
	case "border-boundary":
		style.BorderBoundary = value
	case "border-shape":
		style.BorderShape = value
	}
}

// setCornerShapeField stores one physical corner shape by index:
// 0 top-left, 1 top-right, 2 bottom-right, 3 bottom-left.
func setCornerShapeField(style *ResolvedStyle, corner int, kValue float64, keyword string) {
	switch corner {
	case 0:
		style.CornerShapeTopLeft, style.CornerShapeTopLeftKeyword = kValue, keyword
	case 1:
		style.CornerShapeTopRight, style.CornerShapeTopRightKeyword = kValue, keyword
	case borderRadiusPairCount:
		style.CornerShapeBottomRight, style.CornerShapeBottomRightKeyword = kValue, keyword
	case borderRadiusTripleCount:
		style.CornerShapeBottomLeft, style.CornerShapeBottomLeftKeyword = kValue, keyword
	}
}

func applyBorderAllSides(style *ResolvedStyle, value string, fsize float64) bool {
	if strings.EqualFold(strings.TrimSpace(value), cssDisplayNone) || strings.TrimSpace(value) == "0" {
		zero := border{Width: 0, PaintWidth: 0, Style: "", Color: [3]float64{0, 0, 0}, Transparent: false}
		style.BorderTop, style.BorderRight, style.BorderBottom, style.BorderLeft = zero, zero, zero, zero

		return true
	}

	if b, ok := parseBorder(value, fsize, style.Color); ok {
		style.BorderTop, style.BorderRight, style.BorderBottom, style.BorderLeft = b, b, b, b
	}

	return true
}

func applyBorderOneSide(style *ResolvedStyle, prop, value string, fsize float64) bool {
	switch prop {
	case "border-top":
		setBorderSide(style, &style.BorderTop, value, fsize)
	case "border-right":
		setBorderSide(style, &style.BorderRight, value, fsize)
	case "border-bottom":
		setBorderSide(style, &style.BorderBottom, value, fsize)
	case "border-left":
		setBorderSide(style, &style.BorderLeft, value, fsize)
	default:
		return false
	}

	return true
}

func setBorderSide(style *ResolvedStyle, side *border, value string, fsize float64) {
	if strings.EqualFold(strings.TrimSpace(value), cssDisplayNone) || strings.TrimSpace(value) == "0" {
		*side = border{Width: 0, PaintWidth: 0, Style: "", Color: [3]float64{0, 0, 0}, Transparent: false}

		return
	}

	if b, ok := parseBorder(value, fsize, style.Color); ok {
		*side = b
	}
}

func applyBorderWidthProps(style *ResolvedStyle, prop, value string, fsize float64) bool {
	switch prop {
	case borderWidthKeyword:
		setFourBorderWidth(style, value, fsize)
	case "border-top-width":
		style.BorderTop.Width = borderWidth(value, fsize)
		style.BorderTop.PaintWidth = borderPaintWidth(value, fsize)
	case "border-right-width":
		style.BorderRight.Width = borderWidth(value, fsize)
		style.BorderRight.PaintWidth = borderPaintWidth(value, fsize)
	case "border-bottom-width":
		style.BorderBottom.Width = borderWidth(value, fsize)
		style.BorderBottom.PaintWidth = borderPaintWidth(value, fsize)
	case "border-left-width":
		style.BorderLeft.Width = borderWidth(value, fsize)
		style.BorderLeft.PaintWidth = borderPaintWidth(value, fsize)
	default:
		return false
	}

	return true
}

//nolint:mnd // generic trbl tuple expansion; 1, 2, 3 tokens
func expandTRBL[T any](vals []T) [4]T {
	switch len(vals) {
	case 1:
		return [4]T{vals[0], vals[0], vals[0], vals[0]}
	case 2:
		return [4]T{vals[0], vals[1], vals[0], vals[1]}
	case 3:
		return [4]T{vals[0], vals[1], vals[2], vals[1]}
	default:
		return [4]T{vals[0], vals[1], vals[2], vals[3]}
	}
}

func setFourBorderWidth(style *ResolvedStyle, value string, fsize float64) {
	var val [4]string

	count := splitSpaceTokens(value, val[:])
	if count == 0 || count > 4 {
		return
	}

	widths := make([]float64, count)
	pWidths := make([]float64, count)

	for idx := range count {
		widths[idx] = borderWidth(val[idx], fsize)
		pWidths[idx] = borderPaintWidth(val[idx], fsize)
	}

	w := expandTRBL(widths)
	p := expandTRBL(pWidths)

	style.BorderTop.Width, style.BorderRight.Width = w[0], w[1]
	style.BorderBottom.Width, style.BorderLeft.Width = w[2], w[3]
	style.BorderTop.PaintWidth, style.BorderRight.PaintWidth = p[0], p[1]
	style.BorderBottom.PaintWidth, style.BorderLeft.PaintWidth = p[2], p[3]
}

func setFourBorderStyle(style *ResolvedStyle, value string) {
	var val [4]string

	count := splitSpaceTokens(value, val[:])
	if count == 0 || count > 4 {
		return
	}

	styles := make([]string, count)

	for idx := range count {
		s := strings.ToLower(strings.TrimSpace(val[idx]))
		if s != solidKeyword && s != borderStyleDashed && s != borderStyleDotted {
			s = cssDisplayNone
		}

		styles[idx] = s
	}

	st := expandTRBL(styles)
	style.BorderTop.Style = st[0]
	style.BorderRight.Style = st[1]
	style.BorderBottom.Style = st[2]
	style.BorderLeft.Style = st[3]
}

func setFourBorderColor(style *ResolvedStyle, value string) {
	var val [4]string

	count := splitSpaceTokens(value, val[:])
	if count == 0 || count > 4 {
		return
	}

	colors := make([][3]float64, count)
	transparent := make([]bool, count)

	for idx := range count {
		c, alpha, ok := parseUsedColorAlpha(val[idx], style.Color)
		if !ok {
			return
		}

		colors[idx] = c
		transparent[idx] = alpha <= 0
	}

	col := expandTRBL(colors)
	style.BorderTop.Color = col[0]
	style.BorderRight.Color = col[1]
	style.BorderBottom.Color = col[2]
	style.BorderLeft.Color = col[3]

	tr := expandTRBL(transparent)
	style.BorderTop.Transparent = tr[0]
	style.BorderRight.Transparent = tr[1]
	style.BorderBottom.Transparent = tr[2]
	style.BorderLeft.Transparent = tr[3]
}

//nolint:cyclop // border shorthand/property dispatch
func applyBorderStyleColorProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case borderStyleKeyword:
		setFourBorderStyle(style, value)
	case borderColorKeyword:
		setFourBorderColor(style, value)
	case "border-top-color":
		setBorderColor(&style.BorderTop, value, style.Color)
	case "border-right-color":
		setBorderColor(&style.BorderRight, value, style.Color)
	case "border-bottom-color":
		setBorderColor(&style.BorderBottom, value, style.Color)
	case "border-left-color":
		setBorderColor(&style.BorderLeft, value, style.Color)
	case "border-top-style":
		setBorderStyleSide(&style.BorderTop, value)
	case "border-right-style":
		setBorderStyleSide(&style.BorderRight, value)
	case "border-bottom-style":
		setBorderStyleSide(&style.BorderBottom, value)
	case "border-left-style":
		setBorderStyleSide(&style.BorderLeft, value)
	default:
		return false
	}

	return true
}

func setBorderStyleSide(side *border, value string) {
	s := strings.ToLower(strings.TrimSpace(value))
	if s != solidKeyword && s != borderStyleDashed && s != borderStyleDotted {
		s = cssDisplayNone
	}

	side.Style = s
}

func setBorderColor(side *border, value string, current [3]float64) {
	if c, alpha, ok := parseUsedColorAlpha(value, current); ok {
		side.Color = c
		side.Transparent = alpha <= 0
	}
}

// applyColorGroup handles foreground and background colors.
func applyColorGroup(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, parent *ResolvedStyle, hasParent bool,
) bool {
	if applyColorForegroundProps(style, prop, value, parent, hasParent) {
		return true
	}

	return applyColorBackgroundProps(style, prop, value)
}

//nolint:cyclop // foreground props are a flat mapping over color candidates
func applyColorForegroundProps(style *ResolvedStyle, prop, value string, parent *ResolvedStyle, hasParent bool) bool {
	switch prop {
	case "color":
		if value == inheritKeyword || isCurrentColor(value) {
			if hasParent && parent != nil {
				style.Color = parent.Color
			}
		} else if c, ok := parseUsedColor(value, style.Color); ok {
			style.Color = c
		}
	case "accent-color":
		if value == inheritKeyword || isCurrentColor(value) {
			if hasParent && parent != nil {
				style.AccentColor = parent.AccentColor
				style.AccentColorSet = true
			}

			return true
		}

		if r, g, b, _, ok := css.ParseColor(value); ok {
			style.AccentColor = [3]float64{float64(r) / 255, float64(g) / 255, float64(b) / 255}
			style.AccentColorSet = true
		}
	default:
		return false
	}

	return true
}

//nolint:cyclop // color background properties
func applyColorBackgroundProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case backgroundColorProp:
		if r, g, b, a, ok := css.ParseColor(value); ok {
			style.BGColor = [4]float64{float64(r) / 255, float64(g) / 255, float64(b) / 255, a}
		}
	case "background":
		applyBackgroundShorthand(style, value)
	case backgroundImageProp:
		applyBackgroundImageValue(style, value)
	case backgroundPositionProp:
		if x, y, ok := ParseBackgroundPosition(value); ok {
			style.BackgroundPosX = x
			style.BackgroundPosY = y
		}
	case backgroundPositionXProp, backgroundPositionInlineProp:
		style.BackgroundPosX = strings.TrimSpace(value)
	case backgroundPositionYProp, backgroundPositionBlockProp:
		style.BackgroundPosY = strings.TrimSpace(value)
	case "background-size":
		style.BackgroundSize = strings.TrimSpace(value)
	case backgroundRepeatProp:
		setBackgroundRepeatShorthand(style, value)
	case backgroundRepeatXProp:
		style.BackgroundRepeatX = strings.TrimSpace(value)
	case backgroundRepeatYProp:
		style.BackgroundRepeatY = strings.TrimSpace(value)
	case backgroundRepeatInlineProp:
		style.BackgroundRepeatInline = strings.TrimSpace(value)
	case backgroundRepeatBlockProp:
		style.BackgroundRepeatBlock = strings.TrimSpace(value)
	case "background-clip":
		style.BackgroundClip = strings.ToLower(strings.TrimSpace(value))
	case "background-origin":
		style.BackgroundOrigin = strings.ToLower(strings.TrimSpace(value))
	case backgroundAttachmentProp:
		style.BackgroundAttachment = strings.ToLower(strings.TrimSpace(value))
	default:
		return false
	}

	return true
}

// firstBackgroundColor returns the first parseable color field in a
// background shorthand.
func firstBackgroundColor(value string) (int, int, int, float64, bool) {
	tok, ok := firstBackgroundColorToken(value)
	if !ok {
		return 0, 0, 0, 0, false
	}

	return css.ParseColor(tok)
}

// firstBackgroundColorToken returns the first color field in a background
// shorthand as written. The whole value is tried first so a color carrying
// internal spaces, such as rgb(0, 0, 0), survives the field scan.
func firstBackgroundColorToken(value string) (string, bool) {
	if _, _, _, _, ok := css.ParseColor(value); ok {
		return strings.TrimSpace(value), true
	}

	for start := 0; start < len(value); {
		for start < len(value) {
			runeValue, size := utf8.DecodeRuneInString(value[start:])
			if !unicode.IsSpace(runeValue) {
				break
			}

			start += size
		}

		end := start
		for end < len(value) {
			runeValue, size := utf8.DecodeRuneInString(value[end:])
			if unicode.IsSpace(runeValue) {
				break
			}

			end += size
		}

		if start < end {
			if _, _, _, _, ok := css.ParseColor(value[start:end]); ok {
				return value[start:end], true
			}
		}

		start = end
	}

	return "", false
}

// applyTextGroup handles typography and list props.
func applyTextGroup(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext,
	parent *ResolvedStyle, hasParent bool,
) bool {
	switch prop {
	case textAlignLastProperty, textAlignAllProperty, tabSizeProperty, textWrapProperty,
		textWrapModeProperty, textWrapStyleProperty,
		whiteSpaceCollapseProperty, whiteSpaceTrimProperty, hyphensProperty, hyphenateCharacterProperty,
		textJustifyProperty, lineBreakProperty, textDecorationLineProperty, textDecorationColorProperty,
		textDecorationStyleProperty, textDecorationThicknessProperty,
		textUnderlineOffsetProperty, textUnderlinePositionProperty, textShadowProperty,
		textEmphasisProperty, textEmphasisStyleProperty, textEmphasisColorProperty,
		textEmphasisPositionProperty, textEmphasisSkipProperty,
		textStrokeWidthProp, textStrokeProp:
		return applyTextPropsWave3(style, prop, value, fsize, parent, hasParent)
	}

	if applyTextLayoutProps(style, prop, value) {
		return true
	}

	if applyTextWrapProps(style, prop, value) {
		return true
	}

	if applyTextDecorationProps(style, prop, value, parent, hasParent) {
		return true
	}

	if applyListProps(style, prop, value) {
		return true
	}

	if applyGeneratedContentProps(style, prop, value) {
		return true
	}

	return applyTextSpacingProps(style, prop, value, fsize, ctx)
}

func applyTextLayoutProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "line-height":
		if !validLineHeightValue(strings.ToLower(strings.TrimSpace(value))) {
			return false
		}

		style.LineHeightUnitless = 0
		if ratio, ok := css.ParseNumber(value); ok {
			style.LineHeightUnitless = ratio
		}

		style.LineHeight = lineHeight(value, style.FontSize)
	case "text-align":
		setTextAlignValue(style, value)
	case "text-transform":
		setTextTransformValue(style, value)
	case "vertical-align":
		setVerticalAlignValue(style, value)
	case "white-space":
		setWhiteSpaceValue(style, value)
	default:
		return false
	}

	return true
}

func setTextTransformValue(style *ResolvedStyle, value string) {
	switch value {
	case textTransformNone, textTransformUppercase, textTransformLowercase, textTransformCapitalize:
		style.TextTransform = value
	}
}

func setTextAlignValue(style *ResolvedStyle, value string) {
	switch value {
	case floatLeft, fxCenter, cssTextAlignJustify:
		style.TextAlign = value
	case floatRight, fxEnd:
		style.TextAlign = floatRight
	case fxStart:
		style.TextAlign = floatLeft
	}
}

func setVerticalAlignValue(style *ResolvedStyle, value string) {
	trimmed := strings.TrimSpace(value)
	low := strings.ToLower(trimmed)

	switch low {
	case namedFlowKeywordBaseline, cssVerticalAlignTop, cssVerticalAlignMiddle, cssVerticalAlignBottom:
		style.VerticalAlign = low
		style.VerticalAlignShift = 0
	case verticalAlignSub:
		style.VerticalAlign = verticalAlignSub
		style.VerticalAlignShift = style.FontSize * verticalAlignSubFactor
	case verticalAlignSuper:
		style.VerticalAlign = verticalAlignSuper
		style.VerticalAlignShift = style.FontSize * -verticalAlignSuperFactor
	default:
		if strings.HasSuffix(low, "%") {
			numStr := strings.TrimSpace(strings.TrimSuffix(trimmed, "%"))
			if pct, err := strconv.ParseFloat(numStr, 64); err == nil {
				lineHeight := style.LineHeight
				if lineHeight <= 0 {
					lineHeight = verticalAlignLineHeightFactor * style.FontSize
				}

				style.VerticalAlign = trimmed
				style.VerticalAlignShift = lineHeight * pct / percentDivisor

				return
			}
		}

		if shift, ok := plainLength(value, style.FontSize, 0); ok {
			style.VerticalAlign = namedFlowKeywordBaseline
			style.VerticalAlignShift = shift
		}
	}
}

func setWhiteSpaceValue(style *ResolvedStyle, value string) {
	switch value {
	case contentNormal, cssWhiteSpaceNowrap, cssWhiteSpacePre,
		cssWhiteSpacePreWrap, cssWhiteSpacePreLine:
		style.WhiteSpace = value
	}
}

func applyTextWrapProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "overflow-wrap", "word-wrap":
		setOverflowWrapValue(style, value)
	case "word-break":
		setWordBreakValue(style, value)
	default:
		return false
	}

	return true
}

func setOverflowWrapValue(style *ResolvedStyle, value string) {
	// word-wrap is the legacy alias of overflow-wrap.
	switch value {
	case contentNormal, overflowWrapBreakWord, overflowWrapAnywhere:
		style.OverflowWrap = value
	case breakSpacesKeyword:
		// Treat like anywhere for line breaking (extra space preservation omitted).
		style.OverflowWrap = overflowWrapAnywhere
	}
}

func setWordBreakValue(style *ResolvedStyle, value string) {
	switch value {
	case contentNormal, "break-all", "keep-all":
		style.WordBreak = value
	case overflowWrapBreakWord:
		// Legacy alias ≈ overflow-wrap:anywhere + word-break:normal.
		style.OverflowWrap = overflowWrapAnywhere
	}
}

//nolint:cyclop // applyTextDecorationProps keeps its decision branches together
func applyTextDecorationProps(style *ResolvedStyle, prop, value string, parent *ResolvedStyle, hasParent bool) bool {
	switch prop {
	case "text-decoration":
		if strings.EqualFold(strings.TrimSpace(value), inheritKeyword) {
			if hasParent && parent != nil {
				style.TextDecoration = parent.TextDecoration
			}

			return true
		}

		parts, ok := parseTextDecorationShorthandTokens(value, style.FontSize, style.Color)
		if !ok {
			return true
		}

		// The shorthand resets every longhand it does not carry.
		style.TextDecorationStyle = ""
		style.TextDecorationColorSet = false
		style.TextDecorationThickness = 0

		if len(parts.lines) > 0 {
			setTextDecorationLine(style, strings.Join(parts.lines, " "))
		} else {
			style.TextDecorationLine = cssDisplayNone
			style.TextDecoration = cssDisplayNone
		}

		if parts.style != "" {
			setTextDecorationStyle(style, parts.style)
		}

		if parts.hasColor {
			if color, parsed := parseUsedColor(parts.color, style.Color); parsed {
				style.TextDecorationColor = color
				style.TextDecorationColorSet = true
			}
		}

		if parts.thickness != "" {
			setTextDecorationThickness(style, parts.thickness, style.FontSize)
		}
	default:
		return false
	}

	return true
}

func applyListProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "list-style-type":
		if t := parseListStyleType(value); t != "" {
			style.ListStyleType = t
		}
	case "list-style-position":
		if pos := parseListStylePosition(value); pos != "" {
			style.ListStylePosition = pos
		}
	case "list-style":
		applyListStyleImageValue(style, value)

		for _, tok := range strings.Fields(value) {
			if t := parseListStyleType(tok); t != "" {
				style.ListStyleType = t
			}

			if pos := parseListStylePosition(tok); pos != "" {
				style.ListStylePosition = pos
			}
		}
	default:
		return false
	}

	return true
}

func applyTextSpacingProps(style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext) bool {
	switch prop {
	case "letter-spacing":
		style.LetterSpacing = marginLen(value, fsize, ctx.viewportW)
	case "word-spacing":
		if value == contentNormal {
			style.WordSpacing = 0
		} else {
			style.WordSpacing = marginLen(value, fsize, ctx.viewportW)
		}
	case "text-indent":
		style.TextIndent = marginLen(value, fsize, ctx.viewportW)
	default:
		return false
	}

	return true
}

// applyTableBreakGroup handles table layout, page-break, orphans/widows, and container queries.
func applyTableBreakGroup(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext,
	parent *ResolvedStyle, hasParent bool,
) bool {
	switch prop {
	case propBorderCollapse, propBorderSpacing, propTableLayout, propCaptionSide:
		return applyTableProps(style, prop, value, fsize, ctx.viewportW)
	case pageBreakBeforeProperty, breakBeforeProperty, pageBreakAfterProperty, breakAfterProperty,
		pageBreakInsideProperty, breakInsideProperty, marginBreakProperty:
		return applyPageBreakProps(style, prop, value)
	case pageKeyword:
		return applyPageNameProp(style, value, parent)
	case orphansProperty, widowsProperty:
		return applyOrphansWidowsProps(style, prop, value)
	case propContainerType, propContainerName, containerKeyword:
		return applyContainerProps(style, prop, value, parent, hasParent)
	default:
		return false
	}
}

func applyTableProps(style *ResolvedStyle, prop, value string, fsize, viewportW float64) bool {
	switch prop {
	case propBorderCollapse:
		if value == borderCollapseValue || value == "separate" {
			style.BorderCollapse = value
		}
	case propBorderSpacing:
		applyBorderSpacingValue(style, value, fsize, viewportW)
	case propTableLayout:
		if value == positionFixed || value == overflowAuto {
			style.TableLayout = value
		}
	case propCaptionSide:
		applyCaptionSideValue(style, value)
	default:
		return false
	}

	return true
}

func applyBorderSpacingValue(style *ResolvedStyle, value string, fsize, viewportW float64) {
	fields := strings.Fields(strings.TrimSpace(value))
	if len(fields) >= twoTokens {
		style.BorderSpacing = marginLen(fields[0], fsize, viewportW)
		style.BorderSpacingV = marginLen(fields[1], fsize, viewportW)
	} else if len(fields) == 1 {
		sp := marginLen(fields[0], fsize, viewportW)
		style.BorderSpacing = sp
		style.BorderSpacingV = sp
	}
}

func applyCaptionSideValue(style *ResolvedStyle, value string) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case cssVerticalAlignTop, cssVerticalAlignBottom, floatLeft, floatRight,
		"block-start", "block-end", "inline-start", "inline-end":
		style.CaptionSide = value
	}
}

func applyPageBreakProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case pageBreakBeforeProperty, breakBeforeProperty:
		return applyBreakBeforeProps(style, value)
	case pageBreakAfterProperty, breakAfterProperty:
		return applyBreakAfterProps(style, value)
	case pageBreakInsideProperty, breakInsideProperty:
		return applyBreakInsideProps(style, value)
	case marginBreakProperty:
		val := strings.ToLower(strings.TrimSpace(value))
		if val == marginBreakKeep || val == "discard" || val == "auto" {
			style.MarginBreak = val

			return true
		}

		return false
	case "page":
		return applyLeftoversProps(style, prop, value, 0)
	default:
		return false
	}
}

func applyBreakBeforeProps(style *ResolvedStyle, value string) bool {
	// column → page always is a multicol approximation.
	// avoid-column is column-only (CSS Break) — do NOT map to page avoid
	// (wiki .mw-references-columns li{break-inside:avoid-column} was
	// leaving huge gaps between reference list items).
	switch value {
	case pageBreakAlways, fxCol, pageKeyword, floatLeft, floatRight:
		style.PageBreakBefore = pageBreakAlways
	case avoidKeyword, avoidPageValue:
		style.PageBreakBefore = avoidKeyword
	default:
		return false
	}

	return true
}

func applyBreakAfterProps(style *ResolvedStyle, value string) bool {
	switch value {
	case pageBreakAlways, fxCol, pageKeyword, floatLeft, floatRight:
		style.PageBreakAfter = pageBreakAlways
	case avoidKeyword, avoidPageValue:
		style.PageBreakAfter = avoidKeyword
	default:
		return false
	}

	return true
}

func applyBreakInsideProps(style *ResolvedStyle, value string) bool {
	// avoid-column is stored distinctly: it is column-only and the page
	// pagination pass must not page-keep for it (isAvoidInsideBreak).
	switch strings.ToLower(strings.TrimSpace(value)) {
	case pageBreakAlways, pageKeyword:
		style.PageBreakInside = pageBreakAlways
	case avoidKeyword, avoidPageValue:
		style.PageBreakInside = avoidKeyword
	case avoidColumnValue:
		style.PageBreakInside = avoidColumnValue
	case overflowAuto:
		style.PageBreakInside = ""
	default:
		return false
	}

	return true
}

// validBreakCascadeValue rejects malformed break, margin-break, orphans,
// widows and box-decoration-break values before the cascade picks a
// winner, so a bad later declaration leaves the earlier valid one in
// force. Accepted sets mirror the apply handlers below. var() and
// CSS-wide keywords pass through unchanged.
//
//nolint:cyclop // validBreakCascadeValue keeps its decision branches together
func validBreakCascadeValue(prop, value string) bool {
	val := strings.ToLower(strings.TrimSpace(value))
	if containsVarFunc(val) || tableWideKeyword(val) {
		return true
	}

	switch prop {
	case breakBeforeProperty, pageBreakBeforeProperty, breakAfterProperty, pageBreakAfterProperty:
		// auto is the initial value and must be able to override an
		// earlier always. avoid-column is valid here too: the apply
		// handlers treat it as a no-op for pages, but rejecting it at
		// the gate would let an earlier always win instead.
		switch val {
		case pageBreakAlways, fxCol, pageKeyword, floatLeft, floatRight,
			avoidKeyword, avoidPageValue, overflowAuto, avoidColumnValue:
			return true
		}
	case breakInsideProperty, pageBreakInsideProperty:
		switch val {
		case pageBreakAlways, pageKeyword, avoidKeyword, avoidPageValue, avoidColumnValue, overflowAuto:
			return true
		}
	case marginBreakProperty:
		switch val {
		case overflowAuto, marginBreakKeep, "discard":
			return true
		}
	case "box-decoration-break", "-webkit-box-decoration-break":
		return val == "slice" || val == "clone"
	case orphansProperty, widowsProperty:
		_, ok := parseOrphansWidowsInt(val)

		return ok
	}

	return false
}

func applyPageNameProp(style *ResolvedStyle, value string, parent *ResolvedStyle) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return true
	}

	low := strings.ToLower(value)
	switch low {
	case "auto", inheritKeyword:
		if parent != nil {
			style.PageName = parent.PageName
		}

		return true
	case resetInitial, resetUnset:
		style.PageName = ""

		return true
	}

	if !css.IsIdentToken(value) {
		return false
	}

	style.PageName = low

	return true
}

func applyOrphansWidowsProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case orphansProperty:
		if n, ok := parseOrphansWidowsInt(value); ok {
			style.Orphans = n
		}
	case widowsProperty:
		if n, ok := parseOrphansWidowsInt(value); ok {
			style.Widows = n
		}
	default:
		return false
	}

	return true
}

// applyTransformGroup handles transform and transform-origin.
func applyTransformGroup(
	style *ResolvedStyle, prop, value string, fsize float64, _ *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	switch prop {
	case transformProperty:
		applyTransformListValue(style, value, fsize)
	case "transform-origin":
		if spec, ok := parseTransformOrigin(value, fsize); ok {
			// transform-box applies in the same pass in sorted
			// property order; keep its stored box across origin resets.
			spec.Box = style.TransformOrigin.Box
			style.TransformOrigin = spec
		}
	case "rotate":
		ApplyRotate(style, value)

		return true
	case "scale":
		ApplyScale(style, value)

		return true
	case "translate":
		ApplyTranslate(style, value, fsize)

		return true
	case "transform-box", "transform-style", "perspective", "perspective-origin",
		"backface-visibility",
		"offset", "offset-path", "offset-distance", "offset-rotate", "offset-anchor", "offset-position":
		return applyLeftoversProps(style, prop, value, fsize)
	default:
		if applyAdvancedProps(style, prop, value, fsize) {
			return true
		}

		return false
	}

	return true
}

// applyTransformListValue stores a parsed transform list and its translate
// percents. Animations/transitions are ignored: cascaded static value only.
func applyTransformListValue(style *ResolvedStyle, value string, fsize float64) {
	matrix, xPercent, yPercent, has, ok, side, has3D := parseTransformList3D(value, fsize)
	if !ok {
		return
	}

	style.Transform = matrix
	style.HasTransform = has
	style.Transform3D = [16]float64(side)
	style.HasTransform3D = has3D

	accumulateTranslateXPercent(style, xPercent)
	accumulateTranslateYPercent(style, yPercent)
}

func accumulateTranslateXPercent(style *ResolvedStyle, xPercent float64) {
	if math.IsNaN(xPercent) {
		return
	}

	if !style.TranslateXPercentSet {
		style.TranslateXPercent = xPercent
		style.TranslateXPercentSet = true

		return
	}

	style.TranslateXPercent += xPercent
}

func accumulateTranslateYPercent(style *ResolvedStyle, yPercent float64) {
	if math.IsNaN(yPercent) {
		return
	}

	if !style.TranslateYPercentSet {
		style.TranslateYPercent = yPercent
		style.TranslateYPercentSet = true

		return
	}

	style.TranslateYPercent += yPercent
}

// applyIgnoredGroup parses but ignores the animation/transition family.
func applyIgnoredGroup(st *ResolvedStyle, prop, value string) {
	_ = st
	_ = prop
	_ = value
}

// parseOrphansWidowsInt accepts a CSS <integer ≥ 1>. Invalid values are
// ignored by the caller (declaration dropped).
func parseOrphansWidowsInt(value string) (int, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}

	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return 0, false
	}

	return n, true
}

// parseColumnsShorthand parses CSS columns: [ <column-width> || <column-count> ].
// Both longhands reset to auto before applying tokens (CSS Cascading).
