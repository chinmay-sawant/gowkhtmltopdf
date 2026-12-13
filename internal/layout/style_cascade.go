package layout

import (
	"maps"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

const (
	borderProperty       = "border"
	borderTopProperty    = "border-top"
	borderBottomProperty = "border-bottom"
	borderLeftProperty   = "border-left"
	borderRightProperty  = "border-right"

	marginProperty  = "margin"
	paddingProperty = "padding"

	textEmphasisProperty         = "text-emphasis"
	textEmphasisStyleProperty    = "text-emphasis-style"
	textEmphasisColorProperty    = "text-emphasis-color"
	textEmphasisPositionProperty = "text-emphasis-position"
	textEmphasisSkipProperty     = "text-emphasis-skip"
	textShadowProperty           = "text-shadow"
	tabSizeProperty              = "tab-size"

	inlineStylePriority = 1 << 30

	defaultRootFontPx = 16

	fontWeightNormalValue = 400
	fontWeightBoldValue   = 700

	cssFontStyleItalic  = "italic"
	cssFontStyleOblique = "oblique"
	cssFontWeightBold   = "bold"

	boxShorthandTwoSides   = 2
	boxShorthandThreeSides = 3
)

// Property name constants shared by the cascade property dispatch
// below. The same spellings are matched in the family validators and
// appliers, so the literals live in one place in this file.
const (
	backdropFilterProperty            = "backdrop-filter"
	backfaceVisibilityProperty        = "backface-visibility"
	blockEllipsisProperty             = "block-ellipsis"
	bookmarkLabelProperty             = "bookmark-label"
	borderBlockStartRadiusProperty    = "border-block-start-radius"
	borderBottomRadiusProperty        = "border-bottom-radius"
	borderBottomRightRadiusProperty   = "border-bottom-right-radius"
	borderEndEndRadiusProperty        = "border-end-end-radius"
	borderInlineStartRadiusProperty   = "border-inline-start-radius"
	borderLeftColorProperty           = "border-left-color"
	borderLeftRadiusProperty          = "border-left-radius"
	borderRightWidthProperty          = "border-right-width"
	borderStartEndRadiusProperty      = "border-start-end-radius"
	borderTopLeftRadiusProperty       = "border-top-left-radius"
	borderTopStyleProperty            = "border-top-style"
	breakBeforeProperty               = "break-before"
	columnRuleBreakProperty           = "column-rule-break"
	columnRuleColorProperty           = "column-rule-color"
	columnRuleVisibilityItemsProperty = "column-rule-visibility-items"
	columnSpanProperty                = "column-span"
	columnsProperty                   = "columns"
	dominantBaselineProperty          = "dominant-baseline"
	fillPositionProperty              = "fill-position"
	fillRuleProperty                  = "fill-rule"
	filterProperty                    = "filter"
	flexBasisProperty                 = "flex-basis"
	flexDirectionProperty             = "flex-direction"
	floatReferenceProperty            = "float-reference"
	fontFeatureSettingsProperty       = "font-feature-settings"
	fontProperty                      = "font"
	fontStretchProperty               = "font-stretch"
	fontSynthesisPositionProperty     = "font-synthesis-position"
	fontSynthesisProperty             = "font-synthesis"
	fontSynthesisWeightProperty       = "font-synthesis-weight"
	fontVariantEastAsianProperty      = "font-variant-east-asian"
	fontVariantPositionProperty       = "font-variant-position"
	fontVariantProperty               = "font-variant"
	fontWeightLighter                 = "lighter"
	footnotePolicyProperty            = "footnote-policy"
	gridGapProperty                   = "grid-gap"
	hyphenateLimitLastProperty        = "hyphenate-limit-last"
	hyphenateLimitZoneProperty        = "hyphenate-limit-zone"
	imageResolutionProperty           = "image-resolution"
	initialLetterWrapProperty         = "initial-letter-wrap"
	justifyItemsProperty              = "justify-items"
	letterSpacingProperty             = "letter-spacing"
	lineHeightProperty                = "line-height"
	listStylePositionProperty         = "list-style-position"
	objectPositionProperty            = "object-position"
	offsetPositionProperty            = "offset-position"
	outlineOffsetProperty             = "outline-offset"
	overflowWrapProperty              = "overflow-wrap"
	overflowXProperty                 = "overflow-x"
	pageBreakInsideProperty           = "page-break-inside"
	paintOrderProperty                = "paint-order"
	pathLengthProperty                = "path-length"
	perspectiveOriginProperty         = "perspective-origin"
	perspectiveProperty               = "perspective"
	placeItemsProperty                = "place-items"
	positionAreaProperty              = "position-area"
	positionTryFallbacksProperty      = "position-try-fallbacks"
	readingFlowProperty               = "reading-flow"
	shapeImageThresholdProperty       = "shape-image-threshold"
	shapePaddingProperty              = "shape-padding"
	strokeColorProperty               = "stroke-color"
	strokeDashCornerProperty          = "stroke-dash-corner"
	strokeDashcornerProperty          = "stroke-dashcorner"
	strokeMiterlimitProperty          = "stroke-miterlimit"
	strokeSizeProperty                = "stroke-size"
	textAlignProperty                 = "text-align"
	textAnchorProperty                = "text-anchor"
	textBoxTrimProperty               = "text-box-trim"
	textCombineUprightProperty        = "text-combine-upright"
	textDecorationProperty            = "text-decoration"
	textDecorationSkipProperty        = "text-decoration-skip"
	textDecorationSkipSelfProperty    = "text-decoration-skip-self"
	textDecorationStyleProperty       = "text-decoration-style"
	textJustifyProperty               = "text-justify"
	textTransformProperty             = "text-transform"
	textUnderlinePositionProperty     = "text-underline-position"
	textWrapModeProperty              = "text-wrap-mode"
	transformBoxProperty              = "transform-box"
	transformStyleProperty            = "transform-style"
	verticalAlignProperty             = "vertical-align"
	webkitFilterProperty              = "-webkit-filter"
	webkitPerspectiveOriginProperty   = "-webkit-perspective-origin"
	webkitPerspectiveProperty         = "-webkit-perspective"
	webkitTransformStyleProperty      = "-webkit-transform-style"
	whiteSpaceProperty                = "white-space"
	widowsProperty                    = "widows"
	alignItemsProperty                = "align-items"
	alignSelfProperty                 = "align-self"
	alignmentBaselineProperty         = "alignment-baseline"
	bookmarkStateProperty             = "bookmark-state"
	borderBlockEndRadiusProperty      = "border-block-end-radius"
	borderBottomColorProperty         = "border-bottom-color"
	borderBottomLeftRadiusProperty    = "border-bottom-left-radius"
	borderBottomWidthProperty         = "border-bottom-width"
	borderEndStartRadiusProperty      = "border-end-start-radius"
	borderInlineEndRadiusProperty     = "border-inline-end-radius"
	borderRightRadiusProperty         = "border-right-radius"
	borderRightStyleProperty          = "border-right-style"
	borderStartStartRadiusProperty    = "border-start-start-radius"
	borderTopRadiusProperty           = "border-top-radius"
	borderTopRightRadiusProperty      = "border-top-right-radius"
	breakAfterProperty                = "break-after"
	colorInterpolationFiltersProperty = "color-interpolation-filters"
	columnCountProperty               = "column-count"
	columnGapProperty                 = "column-gap"
	columnRuleWidthProperty           = "column-rule-width"
	columnWrapProperty                = "column-wrap"
	fillColorProperty                 = "fill-color"
	fillOriginProperty                = "fill-origin"
	floatOffsetProperty               = "float-offset"
	fontKerningProperty               = "font-kerning"
	fontPaletteProperty               = "font-palette"
	fontSizeAdjustProperty            = "font-size-adjust"
	fontSynthesisSmallCapsProperty    = "font-synthesis-small-caps"
	fontSynthesisStyleProperty        = "font-synthesis-style"
	fontVariantAlternatesProperty     = "font-variant-alternates"
	fontVariantLigaturesProperty      = "font-variant-ligatures"
	fontVariationSettingsProperty     = "font-variation-settings"
	fontWeightBolder                  = "bolder"
	fontWidthProperty                 = "font-width"
	footnoteDisplayProperty           = "footnote-display"
	hangingPunctuationProperty        = "hanging-punctuation"
	hyphenateLimitCharsProperty       = "hyphenate-limit-chars"
	hyphensProperty                   = "hyphens"
	imageOrientationProperty          = "image-orientation"
	initialLetterAlignProperty        = "initial-letter-align"
	lineBreakProperty                 = "line-break"
	marginBreakProperty               = "margin-break"
	offsetPathProperty                = "offset-path"
	orderProperty                     = "order"
	orphansProperty                   = "orphans"
	outlineColorProperty              = "outline-color"
	overflowInlineProperty            = "overflow-inline"
	placeSelfProperty                 = "place-self"
	shapeOutsideProperty              = "shape-outside"
	stringSetProperty                 = "string-set"
	strokeAlignProperty               = "stroke-align"
	strokeDashJustifyProperty         = "stroke-dash-justify"
	strokeImageProperty               = "stroke-image"
	strokeLinejoinProperty            = "stroke-linejoin"
	strokePositionProperty            = "stroke-position"
	textAlignAllProperty              = "text-align-all"
	textBoxProperty                   = "text-box"
	textDecorationColorProperty       = "text-decoration-color"
	textDecorationSkipBoxProperty     = "text-decoration-skip-box"
	textDecorationSkipSpacesProperty  = "text-decoration-skip-spaces"
	textDecorationThicknessProperty   = "text-decoration-thickness"
	textGroupAlignProperty            = "text-group-align"
	textOrientationProperty           = "text-orientation"
	textSpacingTrimProperty           = "text-spacing-trim"
	textUnderlineOffsetProperty       = "text-underline-offset"
	textWrapProperty                  = "text-wrap"
	transformProperty                 = "transform"
	unicodeBidiProperty               = "unicode-bidi"
	webkitBoxAlignProperty            = "-webkit-box-align"
	webkitBoxOrdinalGroupProperty     = "-webkit-box-ordinal-group"
	webkitBoxOrientProperty           = "-webkit-box-orient"
	webkitBoxPackProperty             = "-webkit-box-pack"
	whiteSpaceTrimProperty            = "white-space-trim"
	alignContentProperty              = "align-content"
	anchorScopeProperty               = "anchor-scope"
	bookmarkLevelProperty             = "bookmark-level"
	borderBottomStyleProperty         = "border-bottom-style"
	borderLeftWidthProperty           = "border-left-width"
	borderRadiusProperty              = "border-radius"
	borderTopColorProperty            = "border-top-color"
	breakInsideProperty               = "break-inside"
	columnFillProperty                = "column-fill"
	columnRuleStyleProperty           = "column-rule-style"
	columnWidthProperty               = "column-width"
	directionProperty                 = "direction"
	fillImageProperty                 = "fill-image"
	fillSizeProperty                  = "fill-size"
	flexFlowProperty                  = "flex-flow"
	flexGrowProperty                  = "flex-grow"
	floatDeferProperty                = "float-defer"
	fontLanguageOverrideProperty      = "font-language-override"
	fontOpticalSizingProperty         = "font-optical-sizing"
	fontVariantCapsProperty           = "font-variant-caps"
	fontVariantEmojiProperty          = "font-variant-emoji"
	fontVariantNumericProperty        = "font-variant-numeric"
	glyphOrientationVerticalProperty  = "glyph-orientation-vertical"
	hyphenateCharacterProperty        = "hyphenate-character"
	hyphenateLimitLinesProperty       = "hyphenate-limit-lines"
	initialLetterProperty             = "initial-letter"
	justifyContentProperty            = "justify-content"
	linkParametersProperty            = "link-parameters"
	listStyleTypeProperty             = "list-style-type"
	objectFitProperty                 = "object-fit"
	objectViewBoxProperty             = "object-view-box"
	offsetAnchorProperty              = "offset-anchor"
	outlineWidthProperty              = "outline-width"
	overflowYProperty                 = "overflow-y"
	pageBreakAfterProperty            = "page-break-after"
	positionVisibilityProperty        = "position-visibility"
	readingOrderProperty              = "reading-order"
	rowGapProperty                    = "row-gap"
	shapeMarginProperty               = "shape-margin"
	shapeRenderingProperty            = "shape-rendering"
	strokeDashadjustProperty          = "stroke-dashadjust"
	strokeLinecapProperty             = "stroke-linecap"
	strokeOpacityProperty             = "stroke-opacity"
	strokeProperty                    = "stroke"
	strokeRepeatProperty              = "stroke-repeat"
	textAutospaceProperty             = "text-autospace"
	textBoxEdgeProperty               = "text-box-edge"
	textDecorationInsetProperty       = "text-decoration-inset"
	textDecorationLineProperty        = "text-decoration-line"
	textIndentProperty                = "text-indent"
	textSpacingProperty               = "text-spacing"
	textWrapStyleProperty             = "text-wrap-style"
	transformOriginProperty           = "transform-origin"
	whiteSpaceCollapseProperty        = "white-space-collapse"
	wordSpacingProperty               = "word-spacing"
	wordWrapProperty                  = "word-wrap"
	borderLeftStyleProperty           = "border-left-style"
	borderRightColorProperty          = "border-right-color"
	borderTopWidthProperty            = "border-top-width"
	colorInterpolationProperty        = "color-interpolation"
	columnHeightProperty              = "column-height"
	columnRuleProperty                = "column-rule"
	fillRepeatProperty                = "fill-repeat"
	flexLineCountProperty             = "flex-line-count"
	flexWrapProperty                  = "flex-wrap"
	gridColumnGapProperty             = "grid-column-gap"
	justifySelfProperty               = "justify-self"
	offsetDistanceProperty            = "offset-distance"
	outlineProperty                   = "outline"
	overflowBlockProperty             = "overflow-block"
	pageBreakBeforeProperty           = "page-break-before"
	placeContentProperty              = "place-content"
	positionAnchorProperty            = "position-anchor"
	positionTryOrderProperty          = "position-try-order"
	shapeInsideProperty               = "shape-inside"
	strokeBreakProperty               = "stroke-break"
	strokeOriginProperty              = "stroke-origin"
	textAlignLastProperty             = "text-align-last"
	textFitProperty                   = "text-fit"
	wordBreakProperty                 = "word-break"
	writingModeProperty               = "writing-mode"
	anchorNameProperty                = "anchor-name"
	fillBreakProperty                 = "fill-break"
	flexShrinkProperty                = "flex-shrink"
	gridRowGapProperty                = "grid-row-gap"
	offsetRotateProperty              = "offset-rotate"
	outlineStyleProperty              = "outline-style"
	overflowProperty                  = "overflow"
	positionTryProperty               = "position-try"
	strokeAlignmentProperty           = "stroke-alignment"
	offsetProperty                    = "offset"
)

// internalCustomPropWriters reports whether raw declares a property whose
// applier stores engine bookkeeping in CustomProps. An element that declares
// no --* property inherits the parent's map; when one of these appliers runs,
// mergeCustomProps must hand it a copy or the parent's stored style would be
// mutated after insertion (styleStore interning shares records).
func internalCustomPropWriters(raw map[string]string) bool {
	for prop := range raw {
		switch prop {
		case textEmphasisProperty, textEmphasisStyleProperty, textEmphasisColorProperty,
			textEmphasisPositionProperty, textEmphasisSkipProperty,
			textShadowProperty, tabSizeProperty,
			columnRuleProperty, columnRuleWidthProperty, columnRuleStyleProperty, columnRuleColorProperty,
			columnRuleBreakProperty, columnRuleInsetProp, columnRuleInsetCapProp,
			columnRuleInsetCapStartProp, columnRuleInsetCapEndProp, columnRuleInsetStartProp,
			columnRuleInsetEndProp, columnRuleInsetJunctionProp, columnRuleInsetJunctionStartProp,
			columnRuleInsetJunctionEndProp, columnRuleVisibilityItemsProperty:
			return true
		}
	}

	return false
}

// mergeCustomProps inherits parent custom properties and overlays any --*
// declarations from raw, resolving var() chains via css.ResolveCustomProps.
// registered holds @property registrations: a property not declared here
// takes its initial value unless it inherits and the parent supplied one,
// and a non-inherited registered property never inherits the parent's value.
// mergeCustomProps wraps the merge with the interim column-rule
// stamp strip: __column_rule_* stamps do not inherit, so a child
// that does not declare the matching property must not keep the
// parent's stamp. The stamp is reapplied by the handler when the
// property is declared. The non-inherited frame-sizing and
// min-intrinsic-sizing draft keys (frame_sizing.go) get the same
// strip through draftKeyNeedsStrip.
func mergeCustomProps(parentProps, raw map[string]string, registered map[string]css.PropertyRule) map[string]string {
	out := mergeCustomPropsInner(parentProps, raw, registered)

	needsStrip := false

	for key := range out {
		if strings.HasPrefix(key, "__column_rule_") {
			prop := strings.ReplaceAll(strings.TrimPrefix(key, "__"), "_", "-")
			if _, declared := raw[prop]; !declared {
				needsStrip = true

				break
			}
		}

		if draftKeyNeedsStrip(key, raw) {
			needsStrip = true

			break
		}
	}

	if !needsStrip {
		return out
	}

	cloned := maps.Clone(out)
	for key := range cloned {
		if strings.HasPrefix(key, "__column_rule_") {
			prop := strings.ReplaceAll(strings.TrimPrefix(key, "__"), "_", "-")
			if _, declared := raw[prop]; !declared {
				delete(cloned, key)
			}
		}

		if draftKeyNeedsStrip(key, raw) {
			delete(cloned, key)
		}
	}

	return cloned
}

func mergeCustomPropsInner(
	parentProps, raw map[string]string, registered map[string]css.PropertyRule,
) map[string]string {
	declared := declaredCustomProps(raw)

	if len(declared) == 0 && len(registered) == 0 {
		if len(parentProps) > 0 && internalCustomPropWriters(raw) {
			return maps.Clone(parentProps)
		}

		return parentProps
	}

	if len(declared) == 0 {
		out := make(map[string]string, len(parentProps)+len(registered))
		for name, value := range parentProps {
			out[name] = value
		}

		applyRegisteredProps(out, registered, nil)

		return out
	}

	resolved := css.ResolveCustomProps(declared, parentProps)
	if len(registered) > 0 {
		applyRegisteredProps(resolved, registered, declared)
	}

	return resolved
}

// declaredCustomProps collects the --* declarations from raw. It returns nil
// when raw declares none.
func declaredCustomProps(raw map[string]string) map[string]string {
	var declared map[string]string

	for prop, value := range raw {
		if strings.HasPrefix(prop, "--") {
			if declared == nil {
				declared = make(map[string]string)
			}

			declared[prop] = value
		}
	}

	return declared
}

// applyRegisteredProps folds @property registrations into a custom-property
// map. declared lists the properties declared on this element: a declared
// value wins. A registered property that is not declared takes its initial
// value unless it inherits and an inherited value is present; a
// non-inherited registration drops the inherited value first.
func applyRegisteredProps(
	props map[string]string, registered map[string]css.PropertyRule, declared map[string]string,
) {
	for name, reg := range registered {
		if _, ok := declared[name]; ok {
			continue
		}

		if reg.Inherits {
			if value, ok := props[name]; ok && strings.TrimSpace(value) != "" {
				continue
			}
		}

		if reg.Initial != "" {
			props[name] = reg.Initial
		} else {
			delete(props, name)
		}
	}
}

// registeredProperties merges @property registrations from every sheet. A
// later registration of the same name replaces an earlier one.
func registeredProperties(sheets []*css.Stylesheet) map[string]css.PropertyRule {
	var out map[string]css.PropertyRule

	for _, sheet := range sheets {
		if sheet == nil {
			continue
		}

		for _, reg := range sheet.Properties {
			if out == nil {
				out = make(map[string]css.PropertyRule)
			}

			out[reg.Name] = reg
		}
	}

	return out
}

// resolveRawVars expands var() in cascaded property values using customProps.
// Custom property keys (--*) are left unchanged (already resolved in the map).
// When no value contains var(), raw is returned as-is (no map copy).
//
//nolint:cyclop // hot path; flat scan then expand of var() refs stays readable
func resolveRawVars(raw map[string]string, customProps map[string]string) map[string]string {
	if len(raw) == 0 {
		return raw
	}

	needs := false

	for prop, val := range raw {
		if strings.HasPrefix(prop, "--") {
			continue
		}

		if containsVarFunc(val) {
			needs = true

			break
		}
	}

	if !needs {
		return raw
	}

	lookup := func(name string) (string, bool) {
		if customProps == nil {
			return "", false
		}

		v, ok := customProps[name]

		return v, ok && strings.TrimSpace(v) != ""
	}
	out := make(map[string]string, len(raw))

	for prop, val := range raw {
		if strings.HasPrefix(prop, "--") {
			out[prop] = val

			continue
		}

		if containsVarFunc(val) {
			out[prop] = css.ResolveVars(val, lookup)
		} else {
			out[prop] = val
		}
	}

	return out
}

// containsVarFunc reports whether s has a CSS var( function (ASCII, case-insensitive)
// without allocating a lowercased copy of s.
func containsVarFunc(s string) bool {
	for i := 0; i+4 <= len(s); i++ {
		if (s[i]|asciiFoldBit) == 'v' && (s[i+1]|asciiFoldBit) == 'a' && (s[i+2]|asciiFoldBit) == 'r' && s[i+3] == '(' {
			return true
		}
	}

	return false
}

// blockifyDisplayForFloat maps specified display to the used value when
// float is left|right (CSS2.1 §9.7). table stays table (floated table
// wrapper); table-cell/row/… and inlines become block.
func blockifyDisplayForFloat(decl string) string {
	switch decl {
	case "inline", "inline-block", "inline-table", "inline-flex", "inline-grid",
		"run-in", "table-row-group", "table-header-group", "table-footer-group",
		"table-row", "table-cell", "table-caption", "table-column",
		"table-column-group", "list-item":
		return displayBlock
	default:
		return decl
	}
}

// inheritCopy is one inheritable property group: the CSS property names
// (declaring any of them on the element suppresses the copy) and the closure
// that copies the parent's resolved value into the child.
type inheritCopy struct {
	names []string
	copy  func(dst, src *ResolvedStyle)
}

// inheritableProps is the immutable inherit table used by inheritProps.
// Package-level so inheritProps does not allocate a new slice, name slices,
// and closures on every styled node (was ~40% of alloc_objects on 500-page PDF).
var inheritableProps = []inheritCopy{ //nolint:gochecknoglobals // static inherit table
	{[]string{"color"}, func(dst, src *ResolvedStyle) { dst.Color = src.Color }},
	{[]string{"accent-color"}, func(dst, src *ResolvedStyle) {
		dst.AccentColor = src.AccentColor
		dst.AccentColorSet = src.AccentColorSet
	}},
	{[]string{"font-family"}, func(dst, src *ResolvedStyle) { dst.FontFamily = src.FontFamily }},
	{[]string{"font-size"}, func(dst, src *ResolvedStyle) { dst.FontSize = src.FontSize }},
	{[]string{"font-weight"}, func(dst, src *ResolvedStyle) { dst.FontWeight = src.FontWeight }},
	{[]string{"font-style"}, func(dst, src *ResolvedStyle) { dst.FontItalic = src.FontItalic }},
	{[]string{lineHeightProperty}, func(dst, src *ResolvedStyle) {
		dst.LineHeight = src.LineHeight
		dst.LineHeightUnitless = src.LineHeightUnitless
	}},
	{[]string{textAlignProperty}, func(dst, src *ResolvedStyle) { dst.TextAlign = src.TextAlign }},
	{[]string{textAlignLastProperty}, func(dst, src *ResolvedStyle) { dst.TextAlignLast = src.TextAlignLast }},
	{[]string{textTransformProperty}, func(dst, src *ResolvedStyle) { dst.TextTransform = src.TextTransform }},
	{[]string{whiteSpaceProperty}, func(dst, src *ResolvedStyle) { dst.WhiteSpace = src.WhiteSpace }},
	{[]string{whiteSpaceCollapseProperty}, func(dst, src *ResolvedStyle) {
		dst.WhiteSpaceCollapse = src.WhiteSpaceCollapse
	}},
	{[]string{whiteSpaceTrimProperty}, func(dst, src *ResolvedStyle) { dst.WhiteSpaceTrim = src.WhiteSpaceTrim }},
	{[]string{textWrapProperty}, func(dst, src *ResolvedStyle) { dst.TextWrap = src.TextWrap }},
	{[]string{textWrapModeProperty}, func(dst, src *ResolvedStyle) { dst.TextWrapMode = src.TextWrapMode }},
	{[]string{textWrapStyleProperty}, func(dst, src *ResolvedStyle) { dst.TextWrapStyle = src.TextWrapStyle }},
	{[]string{tabSizeProperty}, func(dst, src *ResolvedStyle) { dst.TabSize = src.TabSize }},
	{[]string{hyphensProperty}, func(dst, src *ResolvedStyle) { dst.Hyphens = src.Hyphens }},
	{[]string{hyphenateCharacterProperty}, func(dst, src *ResolvedStyle) {
		dst.HyphenateCharacter = src.HyphenateCharacter
	}},
	{[]string{textJustifyProperty}, func(dst, src *ResolvedStyle) { dst.TextJustify = src.TextJustify }},
	{[]string{lineBreakProperty}, func(dst, src *ResolvedStyle) { dst.LineBreak = src.LineBreak }},
	// overflow-wrap / word-wrap and word-break are inherited (CSS Text).
	{
		[]string{overflowWrapProperty, wordWrapProperty},
		func(dst, src *ResolvedStyle) { dst.OverflowWrap = src.OverflowWrap },
	},
	{[]string{wordBreakProperty}, func(dst, src *ResolvedStyle) { dst.WordBreak = src.WordBreak }},
	{[]string{"clip-rule"}, func(dst, src *ResolvedStyle) { dst.ClipRule = src.ClipRule }},
	{
		[]string{verticalAlignProperty},
		func(dst, src *ResolvedStyle) {
			dst.VerticalAlign = src.VerticalAlign
			dst.VerticalAlignShift = src.VerticalAlignShift
		},
	},
	{
		[]string{dominantBaselineProperty},
		func(dst, src *ResolvedStyle) { dst.DominantBaseline = src.DominantBaseline },
	},
	{
		[]string{textDecorationProperty},
		func(dst, src *ResolvedStyle) { dst.TextDecoration = src.TextDecoration },
	},
	{
		[]string{letterSpacingProperty},
		func(dst, src *ResolvedStyle) { dst.LetterSpacing = src.LetterSpacing },
	},
	{
		[]string{wordSpacingProperty},
		func(dst, src *ResolvedStyle) { dst.WordSpacing = src.WordSpacing },
	},
	{
		[]string{"word-space-transform"},
		func(dst, src *ResolvedStyle) { dst.WordSpaceTransform = src.WordSpaceTransform },
	},
	{
		[]string{"marker-start", "marker-mid", "marker-end", svgVectorEffectProperty},
		func(dst, src *ResolvedStyle) {
			dst.SVGMarkerStart = src.SVGMarkerStart
			dst.SVGMarkerMid = src.SVGMarkerMid
			dst.SVGMarkerEnd = src.SVGMarkerEnd
			dst.SVGVectorEffect = src.SVGVectorEffect
		},
	},
	{[]string{inlineSizingProperty}, func(dst, src *ResolvedStyle) { dst.InlineSizing = src.InlineSizing }},
	{[]string{"visibility"}, func(dst, src *ResolvedStyle) { dst.Visibility = src.Visibility }},
	{[]string{propCaptionSide}, func(dst, src *ResolvedStyle) { dst.CaptionSide = src.CaptionSide }},
	{
		[]string{listStyleTypeProperty, "list-style"},
		func(dst, src *ResolvedStyle) { dst.ListStyleType = src.ListStyleType },
	},
	{
		[]string{listStylePositionProperty, "list-style"},
		func(dst, src *ResolvedStyle) { dst.ListStylePosition = src.ListStylePosition },
	},
	{
		[]string{"list-style-image", "list-style"},
		func(dst, src *ResolvedStyle) { dst.ListStyleImage = src.ListStyleImage },
	},
	{
		[]string{cssPropQuotes},
		func(dst, src *ResolvedStyle) {
			dst.QuotesRaw = src.QuotesRaw
			dst.QuotesOpen = src.QuotesOpen
			dst.QuotesClose = src.QuotesClose
		},
	},
	{
		[]string{propBorderCollapse},
		func(dst, src *ResolvedStyle) { dst.BorderCollapse = src.BorderCollapse },
	},
	{
		[]string{propBorderSpacing},
		func(dst, src *ResolvedStyle) {
			dst.BorderSpacing = src.BorderSpacing
			dst.BorderSpacingV = src.BorderSpacingV
		},
	},
	{[]string{orphansProperty}, func(dst, src *ResolvedStyle) { dst.Orphans = src.Orphans }},
	{[]string{widowsProperty}, func(dst, src *ResolvedStyle) { dst.Widows = src.Widows }},
	// CSS page is not inherited at computed-value time, but auto uses the
	// parent used value. Copying when the property is unspecified matches that.
	{[]string{pageKeyword}, func(dst, src *ResolvedStyle) { dst.PageName = src.PageName }},
	{[]string{writingModeProperty}, func(dst, src *ResolvedStyle) { dst.WritingMode = src.WritingMode }},
	{[]string{directionProperty}, func(dst, src *ResolvedStyle) { dst.Direction = src.Direction }},
	{[]string{textIndentProperty}, func(dst, src *ResolvedStyle) { dst.TextIndent = src.TextIndent }},
	{[]string{"fill"}, func(dst, src *ResolvedStyle) {
		dst.Fill = src.Fill
		dst.FillSet = src.FillSet
		dst.FillOpacity = src.FillOpacity
		dst.FillOpacitySet = src.FillOpacitySet
		dst.StrokeOpacity = src.StrokeOpacity
	}},
	{
		[]string{
			fillRuleProperty, shapeRenderingProperty, colorInterpolationProperty, colorInterpolationFiltersProperty,
			paintOrderProperty, textAnchorProperty, fillBreakProperty, fillOriginProperty, fillPositionProperty,
			fillRepeatProperty, fillSizeProperty,
		},
		func(dst, src *ResolvedStyle) {
			dst.FillRule = src.FillRule
			dst.ShapeRendering = src.ShapeRendering
			dst.ColorInterpolation = src.ColorInterpolation
			dst.ColorInterpolationFilters = src.ColorInterpolationFilters
			dst.ColorInterpolationFiltersSet = src.ColorInterpolationFiltersSet
			dst.SVGPaintOrder = src.SVGPaintOrder
			dst.TextAnchor = src.TextAnchor
			dst.FillBreak = src.FillBreak
			dst.FillOrigin = src.FillOrigin
			dst.FillPosition = src.FillPosition
			dst.FillRepeat = src.FillRepeat
			dst.FillSize = src.FillSize
		},
	},
	{[]string{strokeProperty}, func(dst, src *ResolvedStyle) {
		dst.Stroke = src.Stroke
		dst.StrokeSet = src.StrokeSet
		dst.StrokeColorOnly = src.StrokeColorOnly
	}},
	{[]string{"stroke-width"}, func(dst, src *ResolvedStyle) {
		dst.StrokeWidth = src.StrokeWidth
		dst.StrokeWidthSet = src.StrokeWidthSet
	}},
	{[]string{strokeLinecapProperty}, func(dst, src *ResolvedStyle) { dst.StrokeLineCap = src.StrokeLineCap }},
	{[]string{strokeLinejoinProperty}, func(dst, src *ResolvedStyle) { dst.StrokeLineJoin = src.StrokeLineJoin }},
	{[]string{"stroke-dasharray"}, func(dst, src *ResolvedStyle) { dst.StrokeDashArray = src.StrokeDashArray }},
	{[]string{"stroke-dashoffset"}, func(dst, src *ResolvedStyle) { dst.StrokeDashOffset = src.StrokeDashOffset }},
	{[]string{strokeMiterlimitProperty}, func(dst, src *ResolvedStyle) { dst.StrokeMiterLimit = src.StrokeMiterLimit }},
	{[]string{"text-decoration-skip-ink"}, func(dst, src *ResolvedStyle) {
		dst.TextDecorationSkipInk = src.TextDecorationSkipInk
	}},
	{[]string{"empty-cells"}, func(dst, src *ResolvedStyle) { dst.EmptyCells = src.EmptyCells }},
	// Re-added support properties (2026-09-12 demotions): inherited per
	// plans/0.2.6/catalog/mapping.json. The text-decoration-skip entry also
	// copies its inherited longhands with the parent entry.
	{[]string{"color-adjust", "print-color-adjust"}, func(dst, src *ResolvedStyle) {
		dst.ColorAdjust = src.ColorAdjust
	}},
	{[]string{"forced-color-adjust"}, func(dst, src *ResolvedStyle) { dst.ForcedColorAdjust = src.ForcedColorAdjust }},
	{[]string{"color-scheme"}, func(dst, src *ResolvedStyle) { dst.ColorScheme = src.ColorScheme }},
	{[]string{"dynamic-range-limit"}, func(dst, src *ResolvedStyle) { dst.DynamicRangeLimit = src.DynamicRangeLimit }},
	// One inherit entry for the CSS Fonts shaping cluster: declaring any
	// name in the group suppresses the group copy.
	{[]string{
		fontLanguageOverrideProperty, fontOpticalSizingProperty, fontPaletteProperty, fontVariationSettingsProperty,
		fontFeatureSettingsProperty, fontKerningProperty, fontSizeAdjustProperty, fontStretchProperty, fontWidthProperty,
		fontSynthesisProperty, fontSynthesisWeightProperty, fontSynthesisStyleProperty,
		fontSynthesisSmallCapsProperty, fontSynthesisPositionProperty,
		fontVariantProperty, fontVariantCapsProperty, fontVariantLigaturesProperty, fontVariantNumericProperty,
		fontVariantPositionProperty, fontVariantEastAsianProperty, fontVariantAlternatesProperty,
		fontVariantEmojiProperty,
	}, copyInheritedFontShapingProps},
	{[]string{imageOrientationProperty}, func(dst, src *ResolvedStyle) {
		dst.ImageOrientation = src.ImageOrientation
		dst.ImageOrientationAngle = src.ImageOrientationAngle
	}},
	{[]string{imageRenderingProp}, func(dst, src *ResolvedStyle) {
		dst.ImageRendering = src.ImageRendering
	}},
	{[]string{imageResolutionProperty}, func(dst, src *ResolvedStyle) {
		dst.ImageResolution = src.ImageResolution
		dst.ImageResolutionDPI = src.ImageResolutionDPI
	}},
	{[]string{textCombineUprightProperty}, func(dst, src *ResolvedStyle) {
		dst.TextCombineUpright = src.TextCombineUpright
	}},
	{[]string{textDecorationSkipProperty}, func(dst, src *ResolvedStyle) {
		dst.TextDecorationSkip = src.TextDecorationSkip
		dst.TextDecorationSkipBox = src.TextDecorationSkipBox
		dst.TextDecorationSkipSpaces = src.TextDecorationSkipSpaces
	}},
	// Phase 87.4: the new inherited text-box-edge / spacing /
	// hyphenate-limit / hanging fields share a single entry (same coalesce
	// pattern as text-decoration-skip).
	{[]string{
		textAutospaceProperty, textBoxEdgeProperty, textSpacingProperty, textSpacingTrimProperty,
		hangingPunctuationProperty,
		hyphenateLimitCharsProperty, hyphenateLimitLastProperty, hyphenateLimitLinesProperty, hyphenateLimitZoneProperty,
		"line-padding", "line-fit-edge", "text-rendering", textStrokeColorProperty,
		textStrokeWidthProp, textStrokeProp,
	}, func(dst, src *ResolvedStyle) {
		dst.TextAutospace = src.TextAutospace
		dst.TextBoxEdgeOver = src.TextBoxEdgeOver
		dst.TextBoxEdgeUnder = src.TextBoxEdgeUnder
		dst.LinePadding = src.LinePadding
		dst.LineFitEdge = src.LineFitEdge
		dst.TextSpacing = src.TextSpacing
		dst.TextSpacingTrim = src.TextSpacingTrim
		dst.HangingPunctuation = src.HangingPunctuation
		dst.HyphenateLimitMinWord = src.HyphenateLimitMinWord
		dst.HyphenateLimitMinBefore = src.HyphenateLimitMinBefore
		dst.HyphenateLimitMinAfter = src.HyphenateLimitMinAfter
		dst.HyphenateLimitLast = src.HyphenateLimitLast
		dst.HyphenateLimitLines = src.HyphenateLimitLines
		dst.HyphenateLimitZonePt = src.HyphenateLimitZonePt
		dst.HyphenateLimitZonePct = src.HyphenateLimitZonePct
		dst.TextRendering = src.TextRendering
		dst.TextStrokeColor = src.TextStrokeColor
		dst.TextStrokeColorSet = src.TextStrokeColorSet
		dst.TextStrokeWidth = src.TextStrokeWidth
	}},
	// initial-letter is not inherited; align/wrap are (CSS Inline 3).
	{[]string{initialLetterAlignProperty, initialLetterWrapProperty}, func(dst, src *ResolvedStyle) {
		dst.InitialLetterAlign = src.InitialLetterAlign
		dst.InitialLetterWrap = src.InitialLetterWrap
	}},
	{[]string{textOrientationProperty}, func(dst, src *ResolvedStyle) { dst.TextOrientation = src.TextOrientation }},
	{[]string{glyphOrientationVerticalProperty}, func(dst, src *ResolvedStyle) {
		dst.GlyphOrientationVertical = src.GlyphOrientationVertical
	}},
}

// inheritablePropBits maps an inheritable property name to the bit set of its
// inheritableProps entries. Names can be shared between entries (list-style
// appears in the type and position entries), so bits are ORed. Built once from
// the table so inheritProps can fold the element's declarations into two words
// instead of testing every entry against the raw map (about 65 lookups per
// element before this). Entries 0-63 live in word 0 and entries 64-127 in
// word 1: the mask was widened from one uint64 word to [2]uint64 when the
// table grew past 64 entries, because uint64(1) << i is 0 for i >= 64.
const (
	inheritableWordShift   = 6
	inheritableWordBitMask = 63
)

func inheritableEntryWord(idx int) int {
	return idx >> inheritableWordShift
}

func inheritableEntryBit(idx int) uint64 {
	return uint64(1) << (idx & inheritableWordBitMask)
}

//nolint:gochecknoglobals // derived from the static inherit table
var inheritablePropBits = func() map[string][2]uint64 {
	bits := make(map[string][2]uint64, len(inheritableProps))

	for i, entry := range inheritableProps {
		word, bit := inheritableEntryWord(i), inheritableEntryBit(i)

		for _, name := range entry.names {
			cur := bits[name]
			cur[word] |= bit
			bits[name] = cur
		}
	}

	return bits
}()

// declaredInheritableMask folds the raw declarations into one bit per
// inheritableProps entry, across the two mask words. Iterating the raw keys
// (about 10 per element) replaces the per-entry raw map lookups.
func declaredInheritableMask(raw map[string]string) [2]uint64 {
	var mask [2]uint64

	for prop := range raw {
		if bits, ok := inheritablePropBits[prop]; ok {
			mask[0] |= bits[0]
			mask[1] |= bits[1]
		}
	}

	return mask
}

// inheritProps copies inheritable properties from the parent, unless the
// element declares its own value (present in raw). The declared-set mask is a
// local two-word value; it deliberately does not grow ResolvedStyle, whose
// byte size is pinned by the interning and storage tests.
func inheritProps(dst *ResolvedStyle, parent *ResolvedStyle, raw map[string]string) {
	if parent == nil {
		return
	}

	declared := declaredInheritableMask(raw)

	for i := range inheritableProps {
		if declared[inheritableEntryWord(i)]&inheritableEntryBit(i) != 0 {
			continue
		}

		inheritableProps[i].copy(dst, parent)
	}
}

// ruleHit is one selector match from the shared cascade rule walk. rule
// points into its stylesheet, so pointer identity is the exact rule identity
// the style memo keys on; ruleHit therefore stays comparable and comparable
// field-for-field.
type ruleHit struct {
	rule    *css.Rule
	a, b, c int
}

// matchedRules walks sheets with the cascade's gates (media, @container,
// selector match, specificity). pseudoElem != "" matches ::before/::after
// shapes instead of the element (pseudo-content path).
//
//nolint:wsl // cascade gates are intentionally evaluated in source order.
func (ctx *styleContext) matchedRules(node *html.Node, pseudoElem string) []ruleHit {
	if ctx == nil {
		return nil
	}
	if ctx.pollContext() {
		return nil
	}

	// Reuse one growable buffer across sequential element lookups. The caller
	// consumes the returned slice before resolving the next element.
	hits := ctx.ruleHits[:0]
	for _, sheet := range ctx.sheets {
		if ctx.pollContext() {
			return nil
		}
		hits = ctx.appendSheetRuleHits(hits, sheet, node, pseudoElem)
	}

	ctx.ruleHits = hits

	return hits
}

// appendSheetRuleHits appends matches from one stylesheet into hits.
func (ctx *styleContext) appendSheetRuleHits(
	hits []ruleHit, sheet *css.Stylesheet, node *html.Node, pseudoElem string,
) []ruleHit {
	if sheet == nil {
		return hits
	}

	for idx := range sheet.Rules {
		if ctx.pollContext() {
			return hits
		}

		rule := &sheet.Rules[idx]
		if !css.MediaMatches(rule.Media, ctx.media, ctx.viewportW, ctx.viewportH) {
			continue
		}

		if !ctx.containerGateMatches(node, rule) {
			continue
		}

		if rule.Supports != nil && !css.SupportsMatches(rule.Supports, engineSupportsProperty) {
			continue
		}

		hits = ctx.appendRuleSelectorHits(hits, rule, node, pseudoElem)
	}

	return hits
}

// appendRuleSelectorHits appends matching selectors of one rule into hits.
//
//nolint:wsl // selector gates are intentionally evaluated in source order.
func (ctx *styleContext) appendRuleSelectorHits(
	hits []ruleHit, rule *css.Rule, node *html.Node, pseudoElem string,
) []ruleHit {
	for _, sel := range rule.Selectors {
		if ctx.pollContext() {
			return hits
		}
		if !ctx.selectorMatches(sel, node, pseudoElem) {
			continue
		}

		a, b, c := css.Specificity(sel)
		hits = append(hits, ruleHit{rule: rule, a: a, b: b, c: c})
	}

	return hits
}

// selectorMatches reports whether sel matches node, using the pseudo-shape
// matcher when pe is non-empty and the cascade's runtime state.
func (ctx *styleContext) selectorMatches(sel css.Selector, node *html.Node, pe string) bool {
	if pe != "" {
		return ctx.state.MatchesPseudo(sel, node, pe)
	}

	return ctx.state.Matches(sel, node)
}

// containerGateMatches checks the rule's @container query against the nearest
// eligible size container (skipped on passes without container sizes).
func (ctx *styleContext) containerGateMatches(node *html.Node, runic *css.Rule) bool {
	if runic.Container == nil {
		return true
	}

	if ctx.containers == nil {
		return false // pass 1 / pseudo pass without sizes: skip
	}

	info, ok := findSizeContainer(node, runic.Container.Name, ctx.containers)

	return ok && runic.Container.Cond.MatchesWithSize(info.inlineSize, info.blockSize, info.fontSize)
}

// cascadeWinHint is the initial capacity for cascade winner maps. Most elements
// win a small handful of properties (UA + a few author rules).
const cascadeWinHint = 8

// cascadeWin is the winning cascaded declaration for one property: value plus
// the specificity/order bits needed to compare later candidates. important is
// a separate cascade layer (any !important beats any normal); layer is the
// @layer rank (0 = unlayered, which beats every ranked layer).
type cascadeWin struct {
	value               string
	ids, classes, types int
	order               int
	layer               int
	important           bool
}

// cascadeRaw returns the winning declaration per property for the element
// across UA sheet, the already matched author rules and the inline style
// attribute. Uses one winner map (value+spec+order+important) instead of six
// maps. hits is the matched-rule list, passed in so the caller can reuse it as
// the style memo key.
//
//nolint:cyclop // hot path; three fixed cascade tiers read clearer than one loop
func cascadeRaw( //nolint:funlen // cascade tiers are deliberately visible in one hot-path function
	ctx *styleContext, node *html.Node, hits []ruleHit,
) map[string]string {
	var wins map[string]cascadeWin
	if ctx == nil {
		wins = make(map[string]cascadeWin, cascadeWinHint)
	} else {
		wins = ctx.cascadeWins
		if wins == nil {
			wins = make(map[string]cascadeWin, cascadeWinHint)
			ctx.cascadeWins = wins
		} else {
			clear(wins)
		}
	}

	// Revert-layer retention is opt-in: only an element whose matched
	// declarations contain all:revert-layer pays for the loser table
	// (cascade_contexts.go). UA declarations are never retained, so a
	// rollback with no lower author layer keeps the unset fallback.
	inlineDecls := css.ParseInline(node.Attribute("style"))

	var losers layerLosers
	if cascadeHitsHaveRevertLayer(hits) || cascadeHasRevertLayer(inlineDecls) {
		losers = make(layerLosers)
	}

	// UA sheet (lowest priority; specificity 0, order -1)
	for _, decl := range uaRules(node.Name) {
		applyCascadeWin(wins, nil, decl.Prop, decl.Value, 0, 0, 0, -1, 0, false)
	}

	// author sheets in source order (shared matchedRules walk)
	for _, hit := range hits {
		for _, decl := range hit.rule.Decls {
			if !supportedDeclaration(decl.Value) {
				continue
			}

			applyCascadeDeclaration(
				wins, losers, decl.Prop, decl.Value, hit.a, hit.b, hit.c, hit.rule.Order, hit.rule.Layer, decl.Important,
			)
		}
	}

	// inline style attribute: outranks all normal declarations and all sheet
	// important declarations (spec 1<<maxIntShift).
	for _, decl := range inlineDecls {
		if !supportedDeclaration(decl.Value) {
			continue
		}

		applyCascadeDeclaration(
			wins, losers, decl.Prop, decl.Value, inlineStylePriority, 0, 0, inlineStylePriority, 0, decl.Important,
		)
	}

	applyRevertLayerRollback(wins, losers)

	if len(wins) == 0 {
		if ctx != nil && ctx.cascadeProps != nil {
			clear(ctx.cascadeProps)
		}

		return nil
	}

	var out map[string]string
	if ctx == nil {
		out = make(map[string]string, len(wins))
	} else {
		out = ctx.cascadeProps
		if out == nil {
			out = make(map[string]string, len(wins))
			ctx.cascadeProps = out
		} else {
			clear(out)
		}
	}

	for prop, w := range wins {
		out[prop] = w.value
	}

	return out
}

// cascadePseudoRaw returns the winning declarations for a generated
// ::before/::after box. Pseudo-elements have no inline attribute or UA rule of
// their own; their declarations come from the author rules that matched the
// host and pseudo shape.
func cascadePseudoRaw(ctx *styleContext, node *html.Node, pseudoElem string) map[string]string {
	if ctx == nil || node == nil {
		return nil
	}

	wins := ctx.cascadeWins
	if wins == nil {
		wins = make(map[string]cascadeWin, cascadeWinHint)
		ctx.cascadeWins = wins
	} else {
		clear(wins)
	}

	pseudoHits := ctx.matchedRules(node, pseudoElem)

	var losers layerLosers
	if cascadeHitsHaveRevertLayer(pseudoHits) {
		losers = make(layerLosers)
	}

	for _, hit := range pseudoHits {
		for _, decl := range hit.rule.Decls {
			if !supportedDeclaration(decl.Value) {
				continue
			}

			applyCascadeDeclaration(
				wins, losers, decl.Prop, decl.Value, hit.a, hit.b, hit.c, hit.rule.Order, hit.rule.Layer, decl.Important,
			)
		}
	}

	applyRevertLayerRollback(wins, losers)

	if len(wins) == 0 {
		return nil
	}

	out := make(map[string]string, len(wins))
	for prop, win := range wins {
		out[prop] = win.value
	}

	return out
}

// Aliases must compete with their base before specificity and order are resolved.
func cascadeProperty(prop string) string {
	if prop == legacyColorAdjust {
		return printColorAdjust
	}

	if prop == webkitFilterProperty {
		return filterProperty
	}

	switch prop {
	case webkitMaskProp, webkitMaskImageProp, webkitMaskClipProp,
		"-webkit-mask-composite", webkitMaskOriginProp, webkitMaskPositionProp,
		webkitMaskRepeatProp, webkitMaskSizeProp:
		return strings.TrimPrefix(prop, "-webkit-")
	case webkitPerspectiveProperty:
		return perspectiveProperty
	case webkitPerspectiveOriginProperty:
		return perspectiveOriginProperty
	case webkitTransformStyleProperty:
		return transformStyleProperty
	}

	if canonical, ok := maskBorderCanonicalProperty(prop); ok {
		return canonical
	}

	if strings.HasPrefix(prop, "-webkit-background-") {
		return normalizeVendorPrefix(prop)
	}

	return prop
}

func validCascadeValue(prop, value string) bool {
	if matched, valid := validCascadePrimary(prop, value); matched {
		return valid
	}

	if matched, valid := validCascadeSecondary(prop, value); matched {
		return valid
	}

	if matched, valid := validCascadeTertiary(prop, value); matched {
		return valid
	}

	if matched, valid := validCascadeQuaternary(prop, value); matched {
		return valid
	}

	if matched, valid := validCascadeQuintary(prop, value); matched {
		return valid
	}

	if matched, valid := validCascadeFinal(prop, value); matched {
		return valid
	}

	return validBackgroundBox(prop, value)
}

func validGridTrackCascadeValue(value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	return validGridTrackListValue(value)
}

func validCascadePrimary(prop, value string) (bool, bool) {
	switch prop {
	case inlineSizingProperty:
		return true, validInlineSizing(value)
	case printColorAdjust, legacyColorAdjust, colorSchemeProperty:
		return true, validPrintColor(prop, value)
	case propBorderCollapse, propBorderSpacing, propCaptionSide, "empty-cells", propTableLayout:
		return true, validTableValue(prop, value)
	case zoomProperty:
		return true, validZoom(value)
	case fieldSizingProperty:
		return true, validFieldSizing(value)
	case "contain", propContainIntrinsicSize, propContainIntrinsicWidth, propContainIntrinsicHeight,
		propContainIntrinsicBlock, propContainIntrinsicInl, propContentVisibility,
		propContainerType, propContainerName, containerKeyword:
		return true, validContainCascadeValue(prop, value)
	case propPosition, propZIndex, "top", "right", "bottom", "left", insetKeyword,
		cssPropInsetBlock, cssPropInsetInline,
		cssPropInsetBlockStart, cssPropInsetBlockEnd,
		cssPropInsetInlineStart, cssPropInsetInlineEnd:
		return true, validPositionCascadeValue(prop, value)
	case "grid-template-columns", "grid-template-rows",
		"grid-auto-columns", "grid-auto-rows":
		return true, validGridTrackCascadeValue(value)
	default:
		return false, false
	}
}

func validCascadeSecondary(prop, value string) (bool, bool) {
	switch prop {
	case breakBeforeProperty, pageBreakBeforeProperty, breakAfterProperty, pageBreakAfterProperty,
		breakInsideProperty, pageBreakInsideProperty, marginBreakProperty,
		"box-decoration-break", "-webkit-box-decoration-break",
		orphansProperty, widowsProperty:
		return true, validBreakCascadeValue(prop, value)
	case textBoxProperty, textBoxTrimProperty, textBoxEdgeProperty,
		initialLetterProperty, initialLetterAlignProperty, initialLetterWrapProperty,
		lineHeightProperty, "line-padding", "line-fit-edge":
		return true, validLineGeometryCascadeValue(prop, value)
	case overflowProperty, overflowXProperty, overflowYProperty, overflowBlockProperty, overflowInlineProperty,
		"overflow-clip-margin", "overflow-clip-margin-block", "overflow-clip-margin-block-end",
		"overflow-clip-margin-block-start", "overflow-clip-margin-bottom",
		"overflow-clip-margin-inline", "overflow-clip-margin-inline-end",
		"overflow-clip-margin-inline-start", "overflow-clip-margin-left",
		"overflow-clip-margin-right", "overflow-clip-margin-top":
		return true, validOverflowCascadeValue(prop, value)
	case flexDirectionProperty, flexWrapProperty, justifyContentProperty, alignItemsProperty,
		alignContentProperty, alignSelfProperty, justifyItemsProperty, justifySelfProperty,
		flexFlowProperty, placeContentProperty, placeItemsProperty, placeSelfProperty,
		flexKeyword, flexGrowProperty, flexShrinkProperty, flexBasisProperty, flexLineCountProperty, orderProperty,
		gapKeyword, gridGapProperty, rowGapProperty, columnGapProperty, gridRowGapProperty, gridColumnGapProperty:
		return true, validFlexCascadeValue(prop, value)
	case cssPropCounterReset, cssPropCounterIncrement, cssPropCounterSet,
		cssPropQuotes, listStyleTypeProperty, listStylePositionProperty:
		return true, validCounterCascadeValue(prop, value)
	case fontProperty, "font-family", "font-size", fontSizeAdjustProperty, "font-style",
		"font-weight", fontWidthProperty, fontStretchProperty,
		fontFeatureSettingsProperty, fontKerningProperty, fontLanguageOverrideProperty,
		fontOpticalSizingProperty, fontPaletteProperty, fontSynthesisProperty,
		fontSynthesisPositionProperty, fontSynthesisSmallCapsProperty,
		fontSynthesisStyleProperty, fontSynthesisWeightProperty,
		fontVariantProperty, fontVariantAlternatesProperty, fontVariantCapsProperty,
		fontVariantEastAsianProperty, fontVariantEmojiProperty, fontVariantLigaturesProperty,
		fontVariantNumericProperty, fontVariantPositionProperty, fontVariationSettingsProperty:
		return true, validFontCascadeValue(prop, value)
	case blockEllipsisProperty, hyphensProperty, hyphenateCharacterProperty,
		hyphenateLimitCharsProperty, hyphenateLimitLastProperty, hyphenateLimitLinesProperty,
		hyphenateLimitZoneProperty, "line-clamp", "max-lines", "text-overflow",
		textWrapProperty, textWrapModeProperty, textWrapStyleProperty,
		whiteSpaceProperty, whiteSpaceCollapseProperty, whiteSpaceTrimProperty,
		overflowWrapProperty, wordWrapProperty, wordBreakProperty, lineBreakProperty:
		return true, validLineBreakCascadeValue(prop, value)
	case textDecorationProperty, textDecorationLineProperty, textDecorationColorProperty,
		textDecorationStyleProperty, textDecorationThicknessProperty, textDecorationInsetProperty,
		textDecorationSkipProperty, textDecorationSkipBoxProperty, "text-decoration-skip-ink",
		textDecorationSkipSelfProperty, textDecorationSkipSpacesProperty,
		"text-emphasis", "text-emphasis-color", "text-emphasis-position",
		"text-emphasis-skip", "text-emphasis-style", "text-shadow",
		textUnderlineOffsetProperty, textUnderlinePositionProperty:
		return true, validDecorationCascadeValue(prop, value)
	default:
		return false, false
	}
}

func validCascadeTertiary(prop, value string) (bool, bool) {
	switch prop {
	case textStrokeColorProperty:
		return true, validTextStrokeColorCascadeValue(value)
	case textStrokeProp, textStrokeWidthProp:
		return true, validDecorationCascadeValue(prop, value)
	case textRenderingProperty:
		return true, validTextRenderingCascadeValue(value)
	case hangingPunctuationProperty, letterSpacingProperty, wordSpacingProperty, "tab-size",
		textAlignProperty, textAlignAllProperty, textAlignLastProperty, textAutospaceProperty,
		textGroupAlignProperty, textIndentProperty, textJustifyProperty,
		textSpacingProperty, textSpacingTrimProperty, textTransformProperty, "word-space-transform", textFitProperty:
		return true, validSpacingCascadeValue(prop, value)
	case directionProperty, writingModeProperty, verticalAlignProperty, unicodeBidiProperty,
		textOrientationProperty, textCombineUprightProperty, glyphOrientationVerticalProperty,
		dominantBaselineProperty, alignmentBaselineProperty, "baseline-source":
		return true, validBaselineCascadeValue(prop, value)
	case bookmarkLabelProperty, bookmarkLevelProperty, bookmarkStateProperty,
		footnoteDisplayProperty, footnotePolicyProperty, linkParametersProperty,
		readingFlowProperty, readingOrderProperty, stringSetProperty:
		return true, validNavCascadeValue(prop, value)
	case "box-snap", "continue", "copy-into", "flow-from", "flow-into",
		"flow-tolerance", "region-fragment", "wrap-after", "wrap-before",
		"wrap-flow", "wrap-inside", "wrap-through":
		return true, ValidNamedFlowCascadeValue(prop, value)
	case "frame-sizing", "min-intrinsic-sizing",
		"block-step", "block-step-align", "block-step-insert", "block-step-round", "block-step-size",
		"line-grid", "line-height-step", "line-snap",
		"baseline-shift", "marker-side":
		return true, validDraftCascadeValue(prop, value)
	default:
		return false, false
	}
}

func validCascadeQuaternary(prop, value string) (bool, bool) {
	switch prop {
	case "ruby-align", "ruby-merge", "ruby-overhang", "ruby-position",
		"math-depth", "math-shift", "math-style":
		return true, ValidRubyMathCascadeValue(prop, value)
	case shapeOutsideProperty, shapeMarginProperty, shapeInsideProperty, shapePaddingProperty,
		shapeImageThresholdProperty:
		return true, validShapeCascadeValue(prop, value)
	case floatOffsetProperty, floatReferenceProperty, floatDeferProperty:
		return true, validFloatCascadeValue(prop, value)
	case "float", "clear":
		return true, validFloatClearCascadeValue(prop, value)
	case "opacity", "mix-blend-mode", "isolation", filterProperty, webkitFilterProperty, backdropFilterProperty:
		return true, validCompositingCascadeValue(prop, value)
	case anchorNameProperty, anchorScopeProperty, positionAnchorProperty, positionAreaProperty,
		positionTryProperty, positionTryFallbacksProperty, positionTryOrderProperty, positionVisibilityProperty:
		return true, validAnchorCascadeValue(prop, value)
	case "border-clip", "border-top-clip", "border-right-clip", "border-bottom-clip",
		"border-left-clip", "border-block-clip", "border-block-start-clip",
		"border-block-end-clip", "border-inline-clip", "border-inline-start-clip",
		"border-inline-end-clip", "border-limit", "border-boundary", "border-shape":
		return true, ValidBorderClipCascadeValue(prop, value)
	default:
		return false, false
	}
}

func validCascadeQuintary(prop, value string) (bool, bool) {
	switch prop {
	case "corner", "corner-shape",
		"corner-top", "corner-right", "corner-bottom", "corner-left",
		"corner-top-left", "corner-top-right", "corner-bottom-right", "corner-bottom-left",
		"corner-top-shape", "corner-right-shape", "corner-bottom-shape", "corner-left-shape",
		"corner-top-left-shape", "corner-top-right-shape", "corner-bottom-right-shape", "corner-bottom-left-shape",
		"corner-block-start", "corner-block-end", "corner-inline-start", "corner-inline-end",
		"corner-block-start-shape", "corner-block-end-shape",
		"corner-inline-start-shape", "corner-inline-end-shape",
		"corner-start-start", "corner-start-end", "corner-end-start", "corner-end-end",
		"corner-start-start-shape", "corner-start-end-shape",
		"corner-end-start-shape", "corner-end-end-shape":
		return true, ValidCornerShapeCascadeValue(prop, value)
	case "rotate", "scale", "translate", transformProperty, transformOriginProperty, transformBoxProperty,
		offsetProperty, offsetPathProperty, offsetDistanceProperty, offsetRotateProperty,
		offsetAnchorProperty, offsetPositionProperty,
		perspectiveProperty, perspectiveOriginProperty, backfaceVisibilityProperty, transformStyleProperty:
		return true, ValidTransformCascadeValue(prop, value)
	case "clip", "clip-path", "clip-rule":
		return true, validClipCascadeValue(prop, value)
	case "fill", "fill-opacity", fillColorProperty, fillImageProperty, fillRuleProperty,
		shapeRenderingProperty, colorInterpolationProperty, colorInterpolationFiltersProperty, textAnchorProperty,
		paintOrderProperty, "stop-color", "stop-opacity", "flood-color", "flood-opacity",
		"lighting-color", fillBreakProperty, fillOriginProperty, fillPositionProperty, fillRepeatProperty, fillSizeProperty:
		return true, validSVGPaintCascadeValue(prop, value)
	case "cx", "cy", "r", "rx", "ry", "x", "y", "d",
		"marker", "marker-start", "marker-mid", "marker-end",
		pathLengthProperty, svgVectorEffectProperty:
		return true, validSVGGeometryCascadeValue(prop, value)
	case strokeProperty, strokeAlignProperty, strokeAlignmentProperty, strokeBreakProperty, strokeColorProperty,
		strokeDashCornerProperty, strokeDashJustifyProperty, strokeDashadjustProperty, "stroke-dasharray",
		strokeDashcornerProperty, "stroke-dashoffset", strokeImageProperty, strokeLinecapProperty,
		strokeLinejoinProperty, strokeMiterlimitProperty, strokeOpacityProperty, strokeOriginProperty,
		strokePositionProperty, strokeRepeatProperty, strokeSizeProperty, "stroke-width":
		return true, validSVGStrokeCascadeValue(prop, value)
	case "mask", "mask-clip", "mask-composite", "mask-image", "mask-mode",
		"mask-origin", "mask-position", "mask-repeat", "mask-size", "mask-type",
		webkitMaskProp, webkitMaskClipProp, "-webkit-mask-composite", webkitMaskImageProp,
		webkitMaskOriginProp, webkitMaskPositionProp, webkitMaskRepeatProp, webkitMaskSizeProp:
		return true, validMaskCascadeValue(prop, value)
	default:
		return false, false
	}
}

func validCascadeFinal(prop, value string) (bool, bool) {
	switch prop {
	case imageOrientationProperty, imageResolutionProperty, objectViewBoxProperty,
		objectFitProperty, objectPositionProperty, imageRenderingProp:
		return true, validImageAdjustCascadeValue(prop, value)
	case "background-color", "background-image", "background-blend-mode",
		"background-attachment", "background-position", "background-position-x",
		"background-position-y", "background-position-block", "background-position-inline",
		"background-repeat", "background-repeat-x", "background-repeat-y",
		"background-repeat-block", "background-repeat-inline":
		return true, validBackgroundCascadeValue(prop, value)
	case columnCountProperty, columnWidthProperty, columnHeightProperty, columnSpanProperty,
		columnFillProperty, columnWrapProperty, columnsProperty,
		columnRuleProperty, columnRuleWidthProperty, columnRuleStyleProperty, columnRuleColorProperty,
		columnRuleBreakProperty, columnRuleInsetProp, columnRuleInsetCapProp,
		columnRuleInsetCapStartProp, columnRuleInsetCapEndProp, columnRuleInsetStartProp,
		columnRuleInsetEndProp, columnRuleInsetJunctionProp, columnRuleInsetJunctionStartProp,
		columnRuleInsetJunctionEndProp, columnRuleVisibilityItemsProperty:
		return true, validMulticolCascadeValue(prop, value)
	case "row-rule", "row-rule-width", "row-rule-style", "row-rule-color",
		"row-rule-break", "row-rule-inset", "row-rule-inset-cap",
		"row-rule-inset-cap-start", "row-rule-inset-cap-end", "row-rule-inset-start",
		"row-rule-inset-end", "row-rule-inset-junction", "row-rule-inset-junction-start",
		"row-rule-inset-junction-end", "row-rule-visibility-items",
		"rule", "rule-width", "rule-style", "rule-color", "rule-break",
		"rule-inset", "rule-inset-cap", "rule-inset-start", "rule-inset-end",
		"rule-inset-junction", "rule-overlap", "rule-visibility-items":
		return true, ValidPrintGapRuleCascadeValue(prop, value)
	case "border-image", "border-image-source", "border-image-slice",
		"border-image-width", "border-image-outset", "border-image-repeat":
		return true, validBorderImageCascadeValue(prop, value)
	case "mask-border", "mask-border-source", "mask-border-slice",
		"mask-border-width", "mask-border-outset", "mask-border-repeat", "mask-border-mode":
		return true, validMaskBorderCascadeValue(prop, value)
	case "border", borderTopProperty, borderRightProperty, borderBottomProperty, borderLeftProperty,
		"border-width", "border-style", "border-color",
		borderTopWidthProperty, borderRightWidthProperty, borderBottomWidthProperty, borderLeftWidthProperty,
		borderTopStyleProperty, borderRightStyleProperty, borderBottomStyleProperty, borderLeftStyleProperty,
		borderTopColorProperty, borderRightColorProperty, borderBottomColorProperty, borderLeftColorProperty,
		"border-block", "border-block-start", "border-block-end",
		"border-inline", "border-inline-start", "border-inline-end",
		"border-block-width", "border-block-start-width", "border-block-end-width",
		"border-inline-width", "border-inline-start-width", "border-inline-end-width",
		"border-block-style", "border-block-start-style", "border-block-end-style",
		"border-inline-style", "border-inline-start-style", "border-inline-end-style",
		"border-block-color", "border-block-start-color", "border-block-end-color",
		"border-inline-color", "border-inline-start-color", "border-inline-end-color",
		borderRadiusProperty, borderTopLeftRadiusProperty, borderTopRightRadiusProperty,
		borderBottomRightRadiusProperty, borderBottomLeftRadiusProperty,
		borderLeftRadiusProperty, borderRightRadiusProperty,
		borderTopRadiusProperty, borderBottomRadiusProperty,
		borderBlockStartRadiusProperty, borderBlockEndRadiusProperty,
		borderInlineStartRadiusProperty, borderInlineEndRadiusProperty,
		borderStartStartRadiusProperty, borderStartEndRadiusProperty,
		borderEndStartRadiusProperty, borderEndEndRadiusProperty,
		outlineProperty, outlineWidthProperty, outlineStyleProperty, outlineColorProperty, outlineOffsetProperty:
		return true, validBorderCascadeValue(prop, value)
	default:
		return false, false
	}
}

// applyCascadeDeclaration expands box shorthands before selecting winners.
// A shorthand and a longhand compete per physical property: the declaration
// that wins by specificity and source order must win that side, regardless of
// which form it used. Keeping the shorthand intact until after the cascade
// made an earlier margin-top declaration override a later margin shorthand.
func applyCascadeDeclaration(
	wins map[string]cascadeWin, losers layerLosers,
	prop, value string,
	ids, classes, types, order, layer int,
	important bool,
) {
	prop = cascadeProperty(prop)
	if !validCascadeValue(prop, value) {
		return
	}

	if expanded, ok := expandShorthandDeclaration(prop, value); ok {
		for _, item := range expanded {
			applyCascadeDeclaration(wins, losers, item.prop, item.val, ids, classes, types, order, layer, important)
		}

		return
	}

	values, ok := expandBoxShorthand(prop, value)
	if !ok {
		applyCascadeWin(wins, losers, prop, value, ids, classes, types, order, layer, important)

		return
	}

	// The longhand names are static per shorthand; concatenating them here
	// used to allocate a fresh property string for every side of every
	// shorthand declaration (6.4 MB per 500-page conversion in the profile).
	for idx, longhand := range boxShorthandLonghands(prop) {
		applyCascadeWin(wins, losers, longhand, values[idx], ids, classes, types, order, layer, important)
	}
}

// expandShorthandDeclaration decodes the winning side of one shorthand into
// the longhand declarations that carry its origin and specificity. Each
// expansion returns false for a prop it does not own or a value it cannot
// read, so the raw key keeps the post-cascade fallback path.
func expandShorthandDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if expanded, ok := expandSizePairDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandPrimaryShorthandDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandSecondaryShorthandDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandColumnRuleInsetDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandPrintGapShorthandDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandTextStrokeDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandMaskBorderDeclaration(prop, value); ok {
		return expanded, true
	}

	return expandLogicalBoxDeclaration(prop, value)
}

func expandSizePairDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	width, height := sizeAxes(prop)

	if width == "" {
		return nil, false
	}

	widthValue, heightValue, ok := sizePair(prop, value)

	if !ok {
		// An invalid pair must leave both earlier axes intact.
		return nil, true
	}

	return []logicalPropDecl{{width, widthValue}, {height, heightValue}}, true
}

func expandPrimaryShorthandDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if expanded, ok := expandContainDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandFontDeclaration(prop, value); ok {
		return expanded, true
	}

	return expandListStyleDeclaration(prop, value)
}

func expandSecondaryShorthandDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if expanded, ok := expandBackgroundDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandTextBoxDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandFlexDeclaration(prop, value); ok {
		return expanded, true
	}

	return expandColumnsDeclaration(prop, value)
}

func expandPrintGapShorthandDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	gapDecls, ok := ExpandPrintGapRuleDeclaration(prop, value)

	if !ok {
		return nil, false
	}

	mapped := make([]logicalPropDecl, 0, len(gapDecls))

	for _, decl := range gapDecls {
		mapped = append(mapped, logicalPropDecl{prop: decl.Prop, val: decl.Val})
	}

	return mapped, true
}

// boxShorthandLonghands returns the four physical longhand names for a box
// shorthand, in top/right/bottom/left order, or the zero array for any other
// property. Callers reach it only after expandBoxShorthand reported success
// for margin, padding, or border. Literal returns keep the names static
// without package globals.
func boxShorthandLonghands(prop string) [4]string {
	switch prop {
	case marginProperty:
		return [4]string{"margin-top", "margin-right", "margin-bottom", "margin-left"}
	case paddingProperty:
		return [4]string{"padding-top", "padding-right", "padding-bottom", "padding-left"}
	case borderProperty:
		return [4]string{borderTopProperty, borderRightProperty, borderBottomProperty, borderLeftProperty}
	case borderWidthKeyword:
		return [4]string{borderTopWidthProperty, borderRightWidthProperty, borderBottomWidthProperty, borderLeftWidthProperty}
	case borderStyleKeyword:
		return [4]string{borderTopStyleProperty, borderRightStyleProperty, borderBottomStyleProperty, borderLeftStyleProperty}
	case borderColorKeyword:
		return [4]string{borderTopColorProperty, borderRightColorProperty, borderBottomColorProperty, borderLeftColorProperty}
	default:
		return [4]string{}
	}
}

type logicalPropDecl struct {
	prop string
	val  string
}

// expandListStyleDeclaration expands the list-style shorthand into its
// type, position, and image longhands so each part joins the cascade with
// the shorthand's own origin and specificity. Without this, the shorthand
// and a weaker-origin longhand (such as the UA disc on ul) coexist as
// separate raw keys and the later-applied longhand wins regardless of
// origin. Only components present in the value expand; the rest keep
// whatever the cascade decided.
func expandListStyleDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != "list-style" {
		return nil, false
	}

	var out []logicalPropDecl

	for _, tok := range strings.Fields(value) {
		if typ := parseListStyleType(tok); typ != "" {
			out = append(out, logicalPropDecl{prop: listStyleTypeProperty, val: typ})

			break
		}
	}

	for _, tok := range strings.Fields(value) {
		if pos := parseListStylePosition(tok); pos != "" {
			out = append(out, logicalPropDecl{prop: listStylePositionProperty, val: pos})

			break
		}
	}

	if url, ok := firstCSSUrl(value); ok {
		out = append(out, logicalPropDecl{prop: "list-style-image", val: `url("` + url + `")`})
	} else if listStyleImageNone(value) {
		out = append(out, logicalPropDecl{prop: "list-style-image", val: "none"})
	}

	if len(out) == 0 {
		return nil, false
	}

	return out, true
}

// expandBackgroundDeclaration expands the background shorthand into the color
// and image longhands the painter reads, so the shorthand and a longhand
// compete per property with each declaration's own origin, specificity, and
// source order. Without this, the UA background-color on a button, select, or
// textarea coexists with an author background shorthand as a separate raw key,
// and the later-applied longhand wins regardless of origin.
func expandBackgroundDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != "background" {
		return nil, false
	}

	decls, ok := ExpandBackgroundShorthand(value)
	if !ok {
		return nil, false
	}

	out := make([]logicalPropDecl, 0, len(decls))

	for _, decl := range decls {
		out = append(out, logicalPropDecl{prop: decl.Prop, val: decl.Val})
	}

	if len(out) == 0 {
		return nil, false
	}

	return out, true
}

// hasBackgroundImage reports whether a background shorthand carries an image
// the painter can resolve: a url(), a gradient, or none.
func hasBackgroundImage(value string) bool {
	if _, ok := firstCSSUrl(value); ok {
		return true
	}

	trimmed := strings.TrimSpace(value)

	return isGradientFunc(trimmed) || strings.EqualFold(trimmed, "none")
}

// expandFontDeclaration expands the font shorthand into its size,
// line-height, style, weight, and family longhands so each component joins
// the cascade with the shorthand's own origin, specificity, and source
// order. The shorthand used to be applied after every longhand, so an
// earlier `font` beat a later `font-size` regardless of order. Values the
// expansion cannot read (var() references, system fonts) keep the raw key
// and fall back to parseFontShorthand after resolveRawVars.
func expandFontDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != fontProperty {
		return nil, false
	}

	parts := strings.Fields(value)
	out := make([]logicalPropDecl, 0, len(parts))

	for idx := range parts {
		tok := parts[idx]

		// font-size with an attached line-height, e.g. 12pt/1.4.
		if strings.Contains(tok, "/") {
			return expandFontSizeToken(out, parts, idx), true
		}

		lower := strings.ToLower(tok)

		if decl, handled := fontPrefixDecl(lower); handled {
			// Style, variant, weight, or stretch keyword positions. normal is
			// the initial value; variant and stretch have no readers.
			if decl.prop != "" {
				out = append(out, decl)
			}

			continue
		}

		if isFontWeightNumber(tok) {
			out = append(out, logicalPropDecl{prop: "font-weight", val: tok})

			continue
		}

		// First token that is not a prefix component starts the required size.
		out = append(out, logicalPropDecl{prop: "font-size", val: tok})

		return appendFontFamilyTail(out, parts, idx), true
	}

	// A valid font shorthand requires a size. Missing or unreadable values
	// stay intact for the post-cascade fallback.
	return nil, false
}

// expandFontSizeToken expands one size token that carries a line-height, e.g.
// 12pt/1.4, plus the family tokens that follow it, onto out.
func expandFontSizeToken(out []logicalPropDecl, parts []string, idx int) []logicalPropDecl {
	size, line, _ := strings.Cut(parts[idx], "/")
	out = append(out, logicalPropDecl{prop: "font-size", val: size})

	if line != "" {
		out = append(out, logicalPropDecl{prop: lineHeightProperty, val: line})
	}

	return appendFontFamilyTail(out, parts, idx)
}

// fontPrefixDecl returns the longhand a font shorthand prefix keyword sets.
// handled reports whether lower is a prefix keyword at all; keywords whose
// declaration is empty (normal, variant, and stretch positions) are handled
// but contribute no longhand.
func fontPrefixDecl(lower string) (logicalPropDecl, bool) {
	switch lower {
	case cssFontStyleItalic, cssFontStyleOblique:
		return logicalPropDecl{prop: "font-style", val: lower}, true
	case cssFontWeightBold, fontWeightBolder, fontWeightLighter:
		return logicalPropDecl{prop: "font-weight", val: lower}, true
	case contentNormal, fontVariantCapsSmall, "condensed", "expanded",
		"semi-condensed", "semi-expanded", "ultra-condensed", "ultra-expanded":
		return logicalPropDecl{}, true //nolint:exhaustruct // intentional empty keyword position
	}

	return logicalPropDecl{}, false //nolint:exhaustruct // intentional empty keyword position
}

// isFontWeightNumber reports whether tok is a numeric font weight 100..900.
func isFontWeightNumber(tok string) bool {
	n, ok := css.ParseNumber(tok)

	return ok && n >= 100 && n <= 900
}

// appendFontFamilyTail appends the tokens after idx as font-family, if any.
func appendFontFamilyTail(out []logicalPropDecl, parts []string, idx int) []logicalPropDecl {
	if idx+1 < len(parts) {
		out = append(out, logicalPropDecl{prop: "font-family", val: strings.Join(parts[idx+1:], " ")})
	}

	return out
}

// expandLogicalBoxDeclaration expands logical margin/padding/inset/border
// declarations to their physical counterpart properties for horizontal-tb.
func expandLogicalBoxDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if decls, ok := expandLogicalMarginPadding(prop, value); ok {
		return decls, true
	}

	if decls, ok := expandLogicalInset(prop, value); ok {
		return decls, true
	}

	return expandLogicalBorder(prop, value)
}

//nolint:cyclop,funlen // logical margin/padding mapping table
func expandLogicalMarginPadding(prop, value string) ([]logicalPropDecl, bool) {
	if prop == cssPropMarginInline || prop == cssPropMarginBlock ||
		prop == "margin-inline-start" || prop == "margin-inline-end" ||
		prop == "margin-block-start" || prop == "margin-block-end" ||
		prop == cssPropPaddingInline || prop == cssPropPaddingBlock ||
		prop == "padding-inline-start" || prop == "padding-inline-end" ||
		prop == "padding-block-start" || prop == "padding-block-end" {
		// Logical sides depend on the inherited direction and writing mode.
		// Keep them for the resolved-style pass instead of freezing them to
		// physical sides before that context is available.
		return nil, false
	}

	switch prop {
	case cssPropMarginBlock:
		start, end, ok := logicalPair(value)
		if !ok {
			return nil, false
		}

		return []logicalPropDecl{{"margin-top", start}, {"margin-bottom", end}}, true
	case cssPropMarginInline:
		start, end, ok := logicalPair(value)
		if !ok {
			return nil, false
		}

		return []logicalPropDecl{{"margin-left", start}, {"margin-right", end}}, true
	case "margin-block-start":
		return []logicalPropDecl{{"margin-top", value}}, true
	case "margin-block-end":
		return []logicalPropDecl{{"margin-bottom", value}}, true
	case "margin-inline-start":
		return []logicalPropDecl{{"margin-left", value}}, true
	case "margin-inline-end":
		return []logicalPropDecl{{"margin-right", value}}, true
	case cssPropPaddingBlock:
		start, end, ok := logicalPair(value)
		if !ok {
			return nil, false
		}

		return []logicalPropDecl{{"padding-top", start}, {"padding-bottom", end}}, true
	case cssPropPaddingInline:
		start, end, ok := logicalPair(value)
		if !ok {
			return nil, false
		}

		return []logicalPropDecl{{"padding-left", start}, {"padding-right", end}}, true
	case "padding-block-start":
		return []logicalPropDecl{{"padding-top", value}}, true
	case "padding-block-end":
		return []logicalPropDecl{{"padding-bottom", value}}, true
	case "padding-inline-start":
		return []logicalPropDecl{{"padding-left", value}}, true
	case "padding-inline-end":
		return []logicalPropDecl{{"padding-right", value}}, true
	default:
		return nil, false
	}
}

func expandLogicalInset(prop, value string) ([]logicalPropDecl, bool) {
	switch prop {
	case insetKeyword:
		return expandInsetShorthand(value)
	case cssPropInsetBlock:
		start, end, ok := logicalPair(value)
		if !ok {
			return nil, false
		}

		return []logicalPropDecl{{"top", start}, {"bottom", end}}, true
	case cssPropInsetInline, cssPropInsetInlineStart, cssPropInsetInlineEnd:
		// Inline sides depend on the inherited direction, so the resolved-style
		// pass maps them (applyLogicalInset) once direction is known.
		return nil, false
	case cssPropInsetBlockStart:
		return []logicalPropDecl{{"top", value}}, true
	case cssPropInsetBlockEnd:
		return []logicalPropDecl{{"bottom", value}}, true
	default:
		return nil, false
	}
}

//nolint:cyclop,funlen // logical border mapping table
func expandLogicalBorder(prop, value string) ([]logicalPropDecl, bool) {
	// Logical sides depend on direction and writing mode, known only
	// in the resolved-style pass. Keep declarations raw for
	// applyLogicalBorderProps instead of freezing them to
	// horizontal-ltr physical sides here, mirroring margin/padding.
	switch prop {
	case cssPropBorderBlock, cssPropBorderInline,
		cssPropBorderBlockStart, cssPropBorderBlockEnd,
		cssPropBorderInlineStart, cssPropBorderInlineEnd,
		cssPropBorderBlockColor, cssPropBorderInlineColor,
		cssPropBorderBlockStartColor, cssPropBorderBlockEndColor,
		cssPropBorderInlineStartColor, cssPropBorderInlineEndColor,
		cssPropBorderBlockStyle, cssPropBorderInlineStyle,
		cssPropBorderBlockStartStyle, cssPropBorderBlockEndStyle,
		cssPropBorderInlineStartStyle, cssPropBorderInlineEndStyle,
		cssPropBorderBlockWidth, cssPropBorderInlineWidth,
		cssPropBorderBlockStartWidth, cssPropBorderBlockEndWidth,
		cssPropBorderInlineStartWidth, cssPropBorderInlineEndWidth:
		return nil, false
	}

	switch prop {
	case cssPropBorderBlock:
		return []logicalPropDecl{{borderTopProperty, value}, {borderBottomProperty, value}}, true
	case cssPropBorderInline:
		return []logicalPropDecl{{borderLeftProperty, value}, {borderRightProperty, value}}, true
	case cssPropBorderBlockStart:
		return []logicalPropDecl{{borderTopProperty, value}}, true
	case cssPropBorderBlockEnd:
		return []logicalPropDecl{{borderBottomProperty, value}}, true
	case cssPropBorderInlineStart:
		return []logicalPropDecl{{borderLeftProperty, value}}, true
	case cssPropBorderInlineEnd:
		return []logicalPropDecl{{borderRightProperty, value}}, true
	case cssPropBorderBlockColor:
		return []logicalPropDecl{{borderTopColorProperty, value}, {borderBottomColorProperty, value}}, true
	case cssPropBorderInlineColor:
		return []logicalPropDecl{{borderLeftColorProperty, value}, {borderRightColorProperty, value}}, true
	case cssPropBorderBlockStartColor:
		return []logicalPropDecl{{borderTopColorProperty, value}}, true
	case cssPropBorderBlockEndColor:
		return []logicalPropDecl{{borderBottomColorProperty, value}}, true
	case cssPropBorderInlineStartColor:
		return []logicalPropDecl{{borderLeftColorProperty, value}}, true
	case cssPropBorderInlineEndColor:
		return []logicalPropDecl{{borderRightColorProperty, value}}, true
	case cssPropBorderBlockStyle:
		return []logicalPropDecl{{borderTopStyleProperty, value}, {borderBottomStyleProperty, value}}, true
	case cssPropBorderInlineStyle:
		return []logicalPropDecl{{borderLeftStyleProperty, value}, {borderRightStyleProperty, value}}, true
	case cssPropBorderBlockStartStyle:
		return []logicalPropDecl{{borderTopStyleProperty, value}}, true
	case cssPropBorderBlockEndStyle:
		return []logicalPropDecl{{borderBottomStyleProperty, value}}, true
	case cssPropBorderInlineStartStyle:
		return []logicalPropDecl{{borderLeftStyleProperty, value}}, true
	case cssPropBorderInlineEndStyle:
		return []logicalPropDecl{{borderRightStyleProperty, value}}, true
	case cssPropBorderBlockWidth:
		return []logicalPropDecl{{borderTopWidthProperty, value}, {borderBottomWidthProperty, value}}, true
	case cssPropBorderInlineWidth:
		return []logicalPropDecl{{borderLeftWidthProperty, value}, {borderRightWidthProperty, value}}, true
	case cssPropBorderBlockStartWidth:
		return []logicalPropDecl{{borderTopWidthProperty, value}}, true
	case cssPropBorderBlockEndWidth:
		return []logicalPropDecl{{borderBottomWidthProperty, value}}, true
	case cssPropBorderInlineStartWidth:
		return []logicalPropDecl{{borderLeftWidthProperty, value}}, true
	case cssPropBorderInlineEndWidth:
		return []logicalPropDecl{{borderRightWidthProperty, value}}, true
	default:
		return nil, false
	}
}

func expandBoxShorthand(prop, value string) ([4]string, bool) {
	var values [4]string

	switch prop {
	case marginProperty, paddingProperty, borderWidthKeyword, borderStyleKeyword, borderColorKeyword:
		// 1–4 space-separated sides (CSS box shorthand). The border
		// TRBL shorthands expand so they compete with per-side
		// longhands by source order instead of fixed apply order.
	case borderProperty:
		// border: <width> <style> <color> applies the same value to every side.
		// Expand so it competes with border-top/right/bottom/left longhands
		// (otherwise an earlier border-top can paint after a later border).
		values = [4]string{value, value, value, value}

		return values, true
	default:
		return values, false
	}

	var tokens [4]string
	count := splitSpaceTokens(value, tokens[:])

	if count < 1 || count > len(tokens) {
		return values, false
	}

	switch count {
	case 1:
		values = [4]string{tokens[0], tokens[0], tokens[0], tokens[0]}
	case boxShorthandTwoSides:
		values = [4]string{tokens[0], tokens[1], tokens[0], tokens[1]}
	case boxShorthandThreeSides:
		values = [4]string{tokens[0], tokens[1], tokens[2], tokens[1]}
	default:
		values = tokens
	}

	return values, true
}

// supportedDeclaration reports whether a declaration value can be computed.
// The modern color functions (oklch, oklab, color-mix, light-dark) resolve
// through ParseColor now, so nothing is rejected here.
func supportedDeclaration(string) bool {
	return true
}

// applyCascadeWin folds one declaration into the winner map when its layer,
// specificity, or source order beats the current winner.
func applyCascadeWin(
	wins map[string]cascadeWin, losers layerLosers,
	prop, value string, ids, classes, types, order, layer int, important bool,
) {
	candidate := cascadeWin{
		value: value, ids: ids, classes: classes, types: types,
		order: order, layer: layer, important: important,
	}

	if prop != allProperty && resetsProperty(prop) {
		recordLoser(losers, prop, candidate)
	}

	if prop == allProperty {
		applyReset(wins, candidate)

		return
	}

	if reset, ok := wins[allProperty]; ok && resetsProperty(prop) && !candidate.beats(reset) {
		return
	}

	if current, ok := wins[prop]; !ok || candidate.beats(current) {
		wins[prop] = candidate
	}
}

// layerBeats reports whether the candidate @layer rank outranks the current
// one. Rank 0 is unlayered and beats every ranked layer; among ranked layers,
// later-declared (higher rank) beats earlier.
func layerBeats(candidate, current int) bool {
	if candidate == current {
		return false
	}

	if candidate == 0 {
		return true
	}

	if current == 0 {
		return false
	}

	return candidate > current
}

// specificityBeats reports whether (ids, classes, types) with the given source
// order wins over the current winning specificity/order.
func specificityBeats(cur [4]int, ids, classes, types, order, curOrder int) bool {
	if ids > cur[0] {
		return true
	}

	if ids < cur[0] {
		return false
	}

	if classes > cur[1] {
		return true
	}

	if classes < cur[1] {
		return false
	}

	if types > cur[2] {
		return true
	}

	if types < cur[2] {
		return false
	}

	return order >= curOrder
}

// applyFontProps resolves font-size/family/weight/style/font first, using the
// parent's size for percentages and em, and ctx.remBase for rem.
func applyFontProps(style *ResolvedStyle, raw map[string]string, parentSize float64, ctx *styleContext) {
	remBase := pxToPt(defaultRootFontPx)
	if ctx != nil && ctx.remBase > 0 {
		remBase = ctx.remBase
	}

	applyFontSizeValue(style, raw, parentSize, ctx, remBase)
	applyFontFamilyValue(style, raw)
	applyFontWeightValue(style, raw)
	applyFontStyleValue(style, raw)

	if val, found := raw[fontProperty]; found {
		parseFontShorthand(style, val, remBase)
	}
}

func applyFontSizeValue(
	style *ResolvedStyle, raw map[string]string, parentSize float64, ctx *styleContext, remBase float64,
) {
	val, found := raw["font-size"]
	if !found {
		return
	}

	containing := 0.0
	if ctx != nil {
		containing = ctx.viewportW
	}

	if pt, parsed := clampLength(val, parentSize, containing); parsed {
		style.FontSize = pt

		return
	}

	style.FontSize = fontSize(val, parentSize, remBase)
}

func applyFontFamilyValue(style *ResolvedStyle, raw map[string]string) {
	val, found := raw["font-family"]
	if !found {
		return
	}

	if fam := css.ParseFontFamily(val); len(fam) > 0 {
		style.FontFamily = fam
	}
}

func applyFontWeightValue(style *ResolvedStyle, raw map[string]string) {
	val, found := raw["font-weight"]
	if found {
		style.FontWeight = resolveFontWeight(style.FontWeight, val)
	}
}

func applyFontStyleValue(style *ResolvedStyle, raw map[string]string) {
	val, found := raw["font-style"]
	if found {
		style.FontItalic = val == cssFontStyleItalic || val == cssFontStyleOblique
	}
}

// resolveFontWeight maps a font-weight keyword/number onto a weight value.
func resolveFontWeight(current int, val string) int {
	switch val {
	case contentNormal:
		return fontWeightNormalValue
	case cssFontWeightBold:
		return fontWeightBoldValue
	case fontWeightBolder:
		return current + fontWeightStep
	case fontWeightLighter:
		return current - fontWeightStep
	default:
		if n, ok := css.ParseNumber(val); ok && n >= 100 && n <= 900 {
			return int(n)
		}
	}

	return current
}

// restShorthandProps are applied before other cascaded properties so a winning
// longhand (e.g. margin-bottom) always overrides its shorthand (margin).
// Package-level to avoid per-node slice/array rebuilds.
var restShorthandProps = [...]string{ //nolint:gochecknoglobals // static apply order
	"display", writingModeProperty, directionProperty, marginProperty, paddingProperty, borderProperty, borderTopProperty,
	borderRightProperty, borderBottomProperty, borderLeftProperty,
	gapKeyword, flexKeyword, containerKeyword,
	cssPropMarginInline, cssPropMarginBlock, cssPropPaddingInline, cssPropPaddingBlock,
	insetKeyword, cssPropInsetBlock, cssPropInsetInline, columnRuleProperty,
	cssPropBorderBlock, cssPropBorderInline, cssPropBorderBlockStart, cssPropBorderBlockEnd,
	cssPropBorderInlineStart, cssPropBorderInlineEnd, cssPropBorderBlockWidth, cssPropBorderBlockStyle,
	cssPropBorderBlockColor, cssPropBorderInlineWidth, cssPropBorderInlineStyle, cssPropBorderInlineColor,
}

// restShorthandSet is derived from restShorthandProps so the longhand pass
// exclusion cannot drift from the ordered shorthand pass (display used to be
// missing from the hand-written switch and was applied twice).
var restShorthandSet = func() map[string]struct{} { //nolint:gochecknoglobals // derived from the apply table
	set := make(map[string]struct{}, len(restShorthandProps))

	for _, prop := range restShorthandProps {
		set[prop] = struct{}{}
	}

	return set
}()

// restLonghandStack is the stack scratch for the remaining longhands. Most
// elements declare far fewer than this many; larger declaration sets grow
// the slice on the heap the way any append would.
const restLonghandStack = 32

// applyRestProps resolves every non-font property once the font size is known.
// Shorthands run first in a fixed order. Remaining longhands still run in
// alphabetical order because longhands can overlap: overflow and overflow-x
// both write OverflowX, so the alphabetically later name must apply last for
// output to stay byte-identical. The order is reproduced with an insertion
// sort over a stack buffer, so the pass allocates no per-element key slice
// and does not call sort.Strings.
func applyRestProps(
	style *ResolvedStyle, raw map[string]string, ctx *styleContext,
	parent *ResolvedStyle,
) {
	if len(raw) == 0 {
		return
	}

	fsize := style.FontSize
	hasParent := parent != nil

	for _, prop := range restShorthandProps {
		value, ok := raw[prop]
		if !ok {
			continue
		}

		applyStyleProp(style, prop, value, fsize, ctx, parent, hasParent)
	}

	var keys [restLonghandStack]string

	rest := keys[:0]

	for key := range raw {
		if _, shorthand := restShorthandSet[key]; shorthand {
			continue
		}

		rest = append(rest, key)
	}

	rest = sortRestLonghandProps(rest)

	for _, prop := range rest {
		applyStyleProp(style, prop, raw[prop], fsize, ctx, parent, hasParent)
	}
}

// sortRestLonghandProps insertion-sorts property names into the byte order
// sort.Strings produced. A typical element has about ten remaining longhands,
// so an in-place insertion sort is cheaper than the allocation the old
// per-element slice plus stdlib sort needed.
func sortRestLonghandProps(props []string) []string {
	for i := 1; i < len(props); i++ {
		prop := props[i]
		prev := i - 1

		for prev >= 0 && props[prev] > prop {
			props[prev+1] = props[prev]
			prev--
		}

		props[prev+1] = prop
	}

	return props
}

// styleGroupFn is one property-group handler in the applyStyleProp dispatch.
// Groups return false when they do not own prop.
type styleGroupFn func(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext,
	parent *ResolvedStyle, hasParent bool,
) bool

// styleGroups is the immutable dispatch order for applyStyleProp.
// Package-level so applyStyleProp does not rebuild the 16-entry array on
// every cascaded property of every element.
var styleGroups = [...]styleGroupFn{ //nolint:gochecknoglobals // static dispatch table
	applyDisplayGroup,
	applyPositionGroup,
	applyAnchorProps,
	applyFlexGroup,
	applyMulticolGroup,
	applyGridGroup,
	applyBoxGroup,
	applyBorderGroup,
	applySVGStrokeProps,
	applyColorGroup,
	applyTextGroup,
	applyTableBreakGroup,
	applyTransformGroup,
	// Re-added support groups (2026-09-12 demotions): stubs registered here,
	// follow-up agents fill the bodies.
	applyContainmentProps,
	applyColorAdjustProps,
	applyFontVariantProps,
	applyFontFeatureProps,
	applyFontSynthesisProps,
	applyFontWidthProps,
	applyFontSizeAdjustProps,
	applyImageAdjustProps,
	applyTextStrokeColorProps,
	applyTextRenderingProps,
	applyTextSupportProps,
	applyOverflowLogicalProps,
	applyAspectRatioProps,
	applyTextBoxProps,
	applyLinePaddingProps,
	applyLineFitEdgeProps,
	applyWordSpaceTransformProps,
	applyBaselineSourceProps,
	applyNavProps,
	applyNamedFlowProps,
	applyTextAutospaceProps,
	applyHyphenationProps,
	applyRubyMathProps,
	applyInitialLetterProps,
	applyShapeProps,
	applyFloatPageProps,
	applyClipPathProps,
	applySVGPaintProps,
	applyClipProps,
	applyMaskProps,
	applySVGGeometryProps,
	applyDraftProps,
}

func normalizeVendorPrefix(prop string) string {
	if !strings.HasPrefix(prop, "-webkit-") {
		return prop
	}

	if webkitTrimPrefixProperty(prop) {
		return strings.TrimPrefix(prop, "-webkit-")
	}

	if target, ok := webkitBorderPrefixTarget(prop); ok {
		return target
	}

	if target, ok := webkitTransformPrefixTarget(prop); ok {
		return target
	}

	if target, ok := webkitFlexPrefixTarget(prop); ok {
		return target
	}

	if target, ok := webkitAlignPrefixTarget(prop); ok {
		return target
	}

	if target, ok := webkitMiscPrefixTarget(prop); ok {
		return target
	}

	return prop
}

func webkitTrimPrefixProperty(prop string) bool {
	switch prop {
	case "-webkit-box-sizing", "-webkit-background-clip", "-webkit-background-origin", "-webkit-background-size",
		webkitMaskProp, webkitMaskImageProp, webkitMaskClipProp,
		webkitMaskOriginProp, webkitMaskPositionProp, webkitMaskRepeatProp, webkitMaskSizeProp:
		return true
	default:
		return false
	}
}

func webkitBorderPrefixTarget(prop string) (string, bool) {
	switch prop {
	case "-webkit-border-radius":
		return borderRadiusProperty, true
	case "-webkit-border-top-left-radius":
		return borderTopLeftRadiusProperty, true
	case "-webkit-border-top-right-radius":
		return borderTopRightRadiusProperty, true
	case "-webkit-border-bottom-left-radius":
		return borderBottomLeftRadiusProperty, true
	case "-webkit-border-bottom-right-radius":
		return borderBottomRightRadiusProperty, true
	default:
		return "", false
	}
}

func webkitTransformPrefixTarget(prop string) (string, bool) {
	switch prop {
	case "-webkit-transform":
		return transformProperty, true
	case "-webkit-transform-origin":
		return transformOriginProperty, true
	case "-webkit-backface-visibility":
		return backfaceVisibilityProperty, true
	case webkitPerspectiveProperty:
		return perspectiveProperty, true
	case webkitPerspectiveOriginProperty:
		return perspectiveOriginProperty, true
	default:
		return "", false
	}
}

func webkitFlexPrefixTarget(prop string) (string, bool) {
	switch prop {
	case "-webkit-flex":
		return flexKeyword, true
	case "-webkit-flex-basis":
		return flexBasisProperty, true
	case "-webkit-flex-direction":
		return flexDirectionProperty, true
	case "-webkit-flex-flow":
		return flexFlowProperty, true
	case "-webkit-flex-grow":
		return flexGrowProperty, true
	case "-webkit-flex-shrink":
		return flexShrinkProperty, true
	case "-webkit-flex-wrap":
		return flexWrapProperty, true
	default:
		return "", false
	}
}

func webkitAlignPrefixTarget(prop string) (string, bool) {
	switch prop {
	case "-webkit-justify-content":
		return justifyContentProperty, true
	case "-webkit-align-content":
		return alignContentProperty, true
	case "-webkit-align-items":
		return alignItemsProperty, true
	case "-webkit-align-self":
		return alignSelfProperty, true
	case "-webkit-order":
		return orderProperty, true
	case webkitBoxAlignProperty:
		return alignItemsProperty, true
	default:
		return "", false
	}
}

func webkitMiscPrefixTarget(prop string) (string, bool) {
	switch prop {
	case webkitTransformStyleProperty:
		return transformStyleProperty, true
	case "-webkit-box-shadow":
		return "box-shadow", true
	case webkitFilterProperty:
		return filterProperty, true
	case "-webkit-box-flex":
		return flexGrowProperty, true
	case webkitBoxOrdinalGroupProperty:
		return orderProperty, true
	case webkitBoxOrientProperty:
		return flexDirectionProperty, true
	case webkitBoxPackProperty:
		return justifyContentProperty, true
	case "-webkit-text-fill-color":
		return "color", true
	default:
		return "", false
	}
}

// applyStyleProp routes one cascaded property to the group that owns it.
//
//nolint:wsl // branching on effectiveProp
func applyStyleProp(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext,
	parent *ResolvedStyle, hasParent bool,
) {
	effectiveProp := normalizeVendorPrefix(prop)
	effectiveValue := value
	if effectiveProp != prop {
		effectiveValue = remapWebkitValue(prop, value)
	}

	for _, group := range styleGroups {
		if group(style, effectiveProp, effectiveValue, fsize, ctx, parent, hasParent) {
			return
		}
	}

	applyIgnoredGroup(style, prop, value)
}

// engineSupportsProperty reports whether the engine has an apply arm for the
// property: the @supports probe runs the same dispatch table as applyStyleProp
// on a scratch style. Unknown properties are claimed by no group and report
// false. The value participates because some groups gate on it before
// claiming the property.
func engineSupportsProperty(prop, value string) bool {
	if prop == allProperty {
		return resetValue(value) != ""
	}

	if width, _ := sizeAxes(prop); width != "" {
		_, _, ok := sizePair(prop, value)

		return ok
	}

	effectiveProp := normalizeVendorPrefix(prop)
	if !validCascadeValue(effectiveProp, value) {
		return false
	}

	effectiveValue := value
	if effectiveProp != prop {
		effectiveValue = remapWebkitValue(prop, value)
	}

	var scratch ResolvedStyle

	scratchCtx := styleContext{} //nolint:exhaustruct // zero values model the @supports probe context

	for _, group := range styleGroups {
		if group(&scratch, effectiveProp, effectiveValue, 0, &scratchCtx, nil, false) {
			return true
		}
	}

	return false
}

//nolint:cyclop,goconst,wsl,nlreturn,funlen // 2009 box value remaps
func remapWebkitValue(prop, value string) string {
	trimmed := strings.TrimSpace(value)
	low := strings.ToLower(trimmed)
	switch prop {
	case webkitBoxAlignProperty:
		switch low {
		case "start":
			return flexStartKeyword
		case "end":
			return fxFlexEnd
		case "center":
			return fxCenter
		case "stretch":
			return fxStretch
		case "baseline":
			return "baseline"
		default:
			return low
		}
	case webkitBoxPackProperty:
		switch low {
		case "start":
			return flexStartKeyword
		case "end":
			return fxFlexEnd
		case "center":
			return fxCenter
		case "justify":
			return fxBetween
		default:
			return low
		}
	case webkitBoxOrientProperty:
		switch low {
		case "horizontal":
			return fxRow
		case "vertical":
			return fxCol
		case "inline-axis":
			return fxRow
		case "block-axis":
			return fxCol
		default:
			return low
		}
	case webkitBoxOrdinalGroupProperty:
		if n, err := strconv.Atoi(trimmed); err == nil {
			if n > 0 {
				n--
			}
			return strconv.Itoa(n)
		}
		return trimmed
	default:
		return value
	}
}

// applyDisplayGroup handles display, position-adjacent flow and stacking props.
