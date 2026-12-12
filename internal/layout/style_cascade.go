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
			"column-rule", "column-rule-width", "column-rule-style", "column-rule-color",
			"column-rule-break", "column-rule-inset", "column-rule-inset-cap",
			"column-rule-inset-cap-start", "column-rule-inset-cap-end", "column-rule-inset-start",
			"column-rule-inset-end", "column-rule-inset-junction", "column-rule-inset-junction-start",
			"column-rule-inset-junction-end", "column-rule-visibility-items":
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

func mergeCustomPropsInner(parentProps, raw map[string]string, registered map[string]css.PropertyRule) map[string]string {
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
	{[]string{"line-height"}, func(dst, src *ResolvedStyle) {
		dst.LineHeight = src.LineHeight
		dst.LineHeightUnitless = src.LineHeightUnitless
	}},
	{[]string{"text-align"}, func(dst, src *ResolvedStyle) { dst.TextAlign = src.TextAlign }},
	{[]string{"text-align-last"}, func(dst, src *ResolvedStyle) { dst.TextAlignLast = src.TextAlignLast }},
	{[]string{"text-transform"}, func(dst, src *ResolvedStyle) { dst.TextTransform = src.TextTransform }},
	{[]string{"white-space"}, func(dst, src *ResolvedStyle) { dst.WhiteSpace = src.WhiteSpace }},
	{[]string{"white-space-collapse"}, func(dst, src *ResolvedStyle) { dst.WhiteSpaceCollapse = src.WhiteSpaceCollapse }},
	{[]string{"white-space-trim"}, func(dst, src *ResolvedStyle) { dst.WhiteSpaceTrim = src.WhiteSpaceTrim }},
	{[]string{"text-wrap"}, func(dst, src *ResolvedStyle) { dst.TextWrap = src.TextWrap }},
	{[]string{"text-wrap-mode"}, func(dst, src *ResolvedStyle) { dst.TextWrapMode = src.TextWrapMode }},
	{[]string{"text-wrap-style"}, func(dst, src *ResolvedStyle) { dst.TextWrapStyle = src.TextWrapStyle }},
	{[]string{tabSizeProperty}, func(dst, src *ResolvedStyle) { dst.TabSize = src.TabSize }},
	{[]string{"hyphens"}, func(dst, src *ResolvedStyle) { dst.Hyphens = src.Hyphens }},
	{[]string{"hyphenate-character"}, func(dst, src *ResolvedStyle) { dst.HyphenateCharacter = src.HyphenateCharacter }},
	{[]string{"text-justify"}, func(dst, src *ResolvedStyle) { dst.TextJustify = src.TextJustify }},
	{[]string{"line-break"}, func(dst, src *ResolvedStyle) { dst.LineBreak = src.LineBreak }},
	// overflow-wrap / word-wrap and word-break are inherited (CSS Text).
	{
		[]string{"overflow-wrap", "word-wrap"},
		func(dst, src *ResolvedStyle) { dst.OverflowWrap = src.OverflowWrap },
	},
	{[]string{"word-break"}, func(dst, src *ResolvedStyle) { dst.WordBreak = src.WordBreak }},
	{[]string{"clip-rule"}, func(dst, src *ResolvedStyle) { dst.ClipRule = src.ClipRule }},
	{
		[]string{"vertical-align"},
		func(dst, src *ResolvedStyle) {
			dst.VerticalAlign = src.VerticalAlign
			dst.VerticalAlignShift = src.VerticalAlignShift
		},
	},
	{
		[]string{"dominant-baseline"},
		func(dst, src *ResolvedStyle) { dst.DominantBaseline = src.DominantBaseline },
	},
	{
		[]string{"text-decoration"},
		func(dst, src *ResolvedStyle) { dst.TextDecoration = src.TextDecoration },
	},
	{
		[]string{"letter-spacing"},
		func(dst, src *ResolvedStyle) { dst.LetterSpacing = src.LetterSpacing },
	},
	{
		[]string{"word-spacing"},
		func(dst, src *ResolvedStyle) { dst.WordSpacing = src.WordSpacing },
	},
	{
		[]string{"word-space-transform"},
		func(dst, src *ResolvedStyle) { dst.WordSpaceTransform = src.WordSpaceTransform },
	},
	{
		[]string{"marker-start", "marker-mid", "marker-end", "vector-effect"},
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
		[]string{"list-style-type", "list-style"},
		func(dst, src *ResolvedStyle) { dst.ListStyleType = src.ListStyleType },
	},
	{
		[]string{"list-style-position", "list-style"},
		func(dst, src *ResolvedStyle) { dst.ListStylePosition = src.ListStylePosition },
	},
	{
		[]string{"list-style-image", "list-style"},
		func(dst, src *ResolvedStyle) { dst.ListStyleImage = src.ListStyleImage },
	},
	{
		[]string{"quotes"},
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
	{[]string{"orphans"}, func(dst, src *ResolvedStyle) { dst.Orphans = src.Orphans }},
	{[]string{"widows"}, func(dst, src *ResolvedStyle) { dst.Widows = src.Widows }},
	// CSS page is not inherited at computed-value time, but auto uses the
	// parent used value. Copying when the property is unspecified matches that.
	{[]string{pageKeyword}, func(dst, src *ResolvedStyle) { dst.PageName = src.PageName }},
	{[]string{"writing-mode"}, func(dst, src *ResolvedStyle) { dst.WritingMode = src.WritingMode }},
	{[]string{"direction"}, func(dst, src *ResolvedStyle) { dst.Direction = src.Direction }},
	{[]string{"text-indent"}, func(dst, src *ResolvedStyle) { dst.TextIndent = src.TextIndent }},
	{[]string{"fill"}, func(dst, src *ResolvedStyle) {
		dst.Fill = src.Fill
		dst.FillSet = src.FillSet
		dst.FillOpacity = src.FillOpacity
		dst.FillOpacitySet = src.FillOpacitySet
		dst.StrokeOpacity = src.StrokeOpacity
	}},
	{
		[]string{
			"fill-rule", "shape-rendering", "color-interpolation", "color-interpolation-filters",
			"paint-order", "text-anchor", "fill-break", "fill-origin", "fill-position",
			"fill-repeat", "fill-size",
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
	{[]string{"stroke"}, func(dst, src *ResolvedStyle) {
		dst.Stroke = src.Stroke
		dst.StrokeSet = src.StrokeSet
		dst.StrokeColorOnly = src.StrokeColorOnly
	}},
	{[]string{"stroke-width"}, func(dst, src *ResolvedStyle) {
		dst.StrokeWidth = src.StrokeWidth
		dst.StrokeWidthSet = src.StrokeWidthSet
	}},
	{[]string{"stroke-linecap"}, func(dst, src *ResolvedStyle) { dst.StrokeLineCap = src.StrokeLineCap }},
	{[]string{"stroke-linejoin"}, func(dst, src *ResolvedStyle) { dst.StrokeLineJoin = src.StrokeLineJoin }},
	{[]string{"stroke-dasharray"}, func(dst, src *ResolvedStyle) { dst.StrokeDashArray = src.StrokeDashArray }},
	{[]string{"stroke-dashoffset"}, func(dst, src *ResolvedStyle) { dst.StrokeDashOffset = src.StrokeDashOffset }},
	{[]string{"stroke-miterlimit"}, func(dst, src *ResolvedStyle) { dst.StrokeMiterLimit = src.StrokeMiterLimit }},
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
		"font-language-override", "font-optical-sizing", "font-palette", "font-variation-settings",
		"font-feature-settings", "font-kerning", "font-size-adjust", "font-stretch", "font-width",
		"font-synthesis", "font-synthesis-weight", "font-synthesis-style",
		"font-synthesis-small-caps", "font-synthesis-position",
		"font-variant", "font-variant-caps", "font-variant-ligatures", "font-variant-numeric",
		"font-variant-position", "font-variant-east-asian", "font-variant-alternates",
		"font-variant-emoji",
	}, copyInheritedFontShapingProps},
	{[]string{"image-orientation"}, func(dst, src *ResolvedStyle) {
		dst.ImageOrientation = src.ImageOrientation
		dst.ImageOrientationAngle = src.ImageOrientationAngle
	}},
	{[]string{"image-rendering"}, func(dst, src *ResolvedStyle) {
		dst.ImageRendering = src.ImageRendering
	}},
	{[]string{"image-resolution"}, func(dst, src *ResolvedStyle) {
		dst.ImageResolution = src.ImageResolution
		dst.ImageResolutionDPI = src.ImageResolutionDPI
	}},
	{[]string{"text-combine-upright"}, func(dst, src *ResolvedStyle) { dst.TextCombineUpright = src.TextCombineUpright }},
	{[]string{"text-decoration-skip"}, func(dst, src *ResolvedStyle) {
		dst.TextDecorationSkip = src.TextDecorationSkip
		dst.TextDecorationSkipBox = src.TextDecorationSkipBox
		dst.TextDecorationSkipSpaces = src.TextDecorationSkipSpaces
	}},
	// Phase 87.4: the new inherited text-box-edge / spacing /
	// hyphenate-limit / hanging fields share a single entry (same coalesce
	// pattern as text-decoration-skip).
	{[]string{
		"text-autospace", "text-box-edge", "text-spacing", "text-spacing-trim",
		"hanging-punctuation",
		"hyphenate-limit-chars", "hyphenate-limit-last", "hyphenate-limit-lines", "hyphenate-limit-zone",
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
	{[]string{"initial-letter-align", "initial-letter-wrap"}, func(dst, src *ResolvedStyle) {
		dst.InitialLetterAlign = src.InitialLetterAlign
		dst.InitialLetterWrap = src.InitialLetterWrap
	}},
	{[]string{"text-orientation"}, func(dst, src *ResolvedStyle) { dst.TextOrientation = src.TextOrientation }},
	{[]string{"glyph-orientation-vertical"}, func(dst, src *ResolvedStyle) {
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
//
//nolint:gochecknoglobals // derived from the static inherit table
var inheritablePropBits = func() map[string][2]uint64 {
	bits := make(map[string][2]uint64, len(inheritableProps))

	for i, entry := range inheritableProps {
		word, bit := i>>6, uint64(1)<<uint(i&63)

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
		if declared[i>>6]&(uint64(1)<<uint(i&63)) != 0 {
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
	for _, d := range uaRules(node.Name) {
		applyCascadeWin(wins, nil, d.Prop, d.Value, 0, 0, 0, -1, 0, false)
	}

	// author sheets in source order (shared matchedRules walk)
	for _, hit := range hits {
		for _, d := range hit.rule.Decls {
			if !supportedDeclaration(d.Value) {
				continue
			}

			applyCascadeDeclaration(wins, losers, d.Prop, d.Value, hit.a, hit.b, hit.c, hit.rule.Order, hit.rule.Layer, d.Important)
		}
	}

	// inline style attribute: outranks all normal declarations and all sheet
	// important declarations (spec 1<<maxIntShift).
	for _, d := range inlineDecls {
		if !supportedDeclaration(d.Value) {
			continue
		}

		applyCascadeDeclaration(wins, losers, d.Prop, d.Value, inlineStylePriority, 0, 0, inlineStylePriority, 0, d.Important)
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
		for _, d := range hit.rule.Decls {
			if !supportedDeclaration(d.Value) {
				continue
			}

			applyCascadeDeclaration(wins, losers, d.Prop, d.Value, hit.a, hit.b, hit.c, hit.rule.Order, hit.rule.Layer, d.Important)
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

	if prop == "-webkit-filter" {
		return "filter"
	}

	switch prop {
	case "-webkit-mask", "-webkit-mask-image", "-webkit-mask-clip",
		"-webkit-mask-composite", "-webkit-mask-origin", "-webkit-mask-position",
		"-webkit-mask-repeat", "-webkit-mask-size":
		return strings.TrimPrefix(prop, "-webkit-")
	case "-webkit-perspective":
		return "perspective"
	case "-webkit-perspective-origin":
		return "perspective-origin"
	case "-webkit-transform-style":
		return "transform-style"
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
	switch prop {
	case inlineSizingProperty:
		return validInlineSizing(value)
	case printColorAdjust, legacyColorAdjust, colorSchemeProperty:
		return validPrintColor(prop, value)
	case propBorderCollapse, propBorderSpacing, propCaptionSide, "empty-cells", propTableLayout:
		return validTableValue(prop, value)
	case zoomProperty:
		return validZoom(value)
	case fieldSizingProperty:
		return validFieldSizing(value)
	case "contain", propContainIntrinsicSize, propContainIntrinsicWidth, propContainIntrinsicHeight,
		propContainIntrinsicBlock, propContainIntrinsicInl, propContentVisibility,
		propContainerType, propContainerName, containerKeyword:
		return validContainCascadeValue(prop, value)
	case propPosition, propZIndex, "top", "right", "bottom", "left", insetKeyword,
		cssPropInsetBlock, cssPropInsetInline,
		cssPropInsetBlockStart, cssPropInsetBlockEnd,
		cssPropInsetInlineStart, cssPropInsetInlineEnd:
		return validPositionCascadeValue(prop, value)
	case "grid-template-columns", "grid-template-rows",
		"grid-auto-columns", "grid-auto-rows":
		if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
			return true
		}

		return validGridTrackListValue(value)
	case "break-before", "page-break-before", "break-after", "page-break-after",
		"break-inside", "page-break-inside", "margin-break",
		"box-decoration-break", "-webkit-box-decoration-break",
		"orphans", "widows":
		return validBreakCascadeValue(prop, value)
	case "text-box", "text-box-trim", "text-box-edge",
		"initial-letter", "initial-letter-align", "initial-letter-wrap",
		"line-height", "line-padding", "line-fit-edge":
		return validLineGeometryCascadeValue(prop, value)
	case "overflow", "overflow-x", "overflow-y", "overflow-block", "overflow-inline",
		"overflow-clip-margin", "overflow-clip-margin-block", "overflow-clip-margin-block-end",
		"overflow-clip-margin-block-start", "overflow-clip-margin-bottom",
		"overflow-clip-margin-inline", "overflow-clip-margin-inline-end",
		"overflow-clip-margin-inline-start", "overflow-clip-margin-left",
		"overflow-clip-margin-right", "overflow-clip-margin-top":
		return validOverflowCascadeValue(prop, value)
	case "flex-direction", "flex-wrap", "justify-content", "align-items",
		"align-content", "align-self", "justify-items", "justify-self",
		"flex-flow", "place-content", "place-items", "place-self",
		flexKeyword, "flex-grow", "flex-shrink", "flex-basis", "flex-line-count", "order",
		gapKeyword, "grid-gap", "row-gap", "column-gap", "grid-row-gap", "grid-column-gap":
		return validFlexCascadeValue(prop, value)
	case "counter-reset", "counter-increment", "counter-set",
		"quotes", "list-style-type", "list-style-position":
		return validCounterCascadeValue(prop, value)
	case "font", "font-family", "font-size", "font-size-adjust", "font-style",
		"font-weight", "font-width", "font-stretch",
		"font-feature-settings", "font-kerning", "font-language-override",
		"font-optical-sizing", "font-palette", "font-synthesis",
		"font-synthesis-position", "font-synthesis-small-caps",
		"font-synthesis-style", "font-synthesis-weight",
		"font-variant", "font-variant-alternates", "font-variant-caps",
		"font-variant-east-asian", "font-variant-emoji", "font-variant-ligatures",
		"font-variant-numeric", "font-variant-position", "font-variation-settings":
		return validFontCascadeValue(prop, value)
	case "block-ellipsis", "hyphens", "hyphenate-character",
		"hyphenate-limit-chars", "hyphenate-limit-last", "hyphenate-limit-lines",
		"hyphenate-limit-zone", "line-clamp", "max-lines", "text-overflow",
		"text-wrap", "text-wrap-mode", "text-wrap-style",
		"white-space", "white-space-collapse", "white-space-trim",
		"overflow-wrap", "word-wrap", "word-break", "line-break":
		return validLineBreakCascadeValue(prop, value)
	case "text-decoration", "text-decoration-line", "text-decoration-color",
		"text-decoration-style", "text-decoration-thickness", "text-decoration-inset",
		"text-decoration-skip", "text-decoration-skip-box", "text-decoration-skip-ink",
		"text-decoration-skip-self", "text-decoration-skip-spaces",
		"text-emphasis", "text-emphasis-color", "text-emphasis-position",
		"text-emphasis-skip", "text-emphasis-style", "text-shadow",
		"text-underline-offset", "text-underline-position":
		return validDecorationCascadeValue(prop, value)
	case textStrokeColorProperty:
		return validTextStrokeColorCascadeValue(value)
	case textStrokeProp, textStrokeWidthProp:
		return validDecorationCascadeValue(prop, value)
	case textRenderingProperty:
		return validTextRenderingCascadeValue(value)
	case "hanging-punctuation", "letter-spacing", "word-spacing", "tab-size",
		"text-align", "text-align-all", "text-align-last", "text-autospace",
		"text-group-align", "text-indent", "text-justify",
		"text-spacing", "text-spacing-trim", "text-transform", "word-space-transform", "text-fit":
		return validSpacingCascadeValue(prop, value)
	case "direction", "writing-mode", "vertical-align", "unicode-bidi",
		"text-orientation", "text-combine-upright", "glyph-orientation-vertical",
		"dominant-baseline", "alignment-baseline", "baseline-source":
		return validBaselineCascadeValue(prop, value)
	case "bookmark-label", "bookmark-level", "bookmark-state",
		"footnote-display", "footnote-policy", "link-parameters",
		"reading-flow", "reading-order", "string-set":
		return validNavCascadeValue(prop, value)
	case "box-snap", "continue", "copy-into", "flow-from", "flow-into",
		"flow-tolerance", "region-fragment", "wrap-after", "wrap-before",
		"wrap-flow", "wrap-inside", "wrap-through":
		return ValidNamedFlowCascadeValue(prop, value)
	case "frame-sizing", "min-intrinsic-sizing",
		"block-step", "block-step-align", "block-step-insert", "block-step-round", "block-step-size",
		"line-grid", "line-height-step", "line-snap",
		"baseline-shift", "marker-side":
		return validDraftCascadeValue(prop, value)
	case "ruby-align", "ruby-merge", "ruby-overhang", "ruby-position",
		"math-depth", "math-shift", "math-style":
		return ValidRubyMathCascadeValue(prop, value)
	case "shape-outside", "shape-margin", "shape-inside", "shape-padding",
		"shape-image-threshold":
		return validShapeCascadeValue(prop, value)
	case "float-offset", "float-reference", "float-defer":
		return validFloatCascadeValue(prop, value)
	case "float", "clear":
		return validFloatClearCascadeValue(prop, value)
	case "opacity", "mix-blend-mode", "isolation", "filter", "-webkit-filter", "backdrop-filter":
		return validCompositingCascadeValue(prop, value)
	case "anchor-name", "anchor-scope", "position-anchor", "position-area",
		"position-try", "position-try-fallbacks", "position-try-order", "position-visibility":
		return validAnchorCascadeValue(prop, value)
	case "border-clip", "border-top-clip", "border-right-clip", "border-bottom-clip",
		"border-left-clip", "border-block-clip", "border-block-start-clip",
		"border-block-end-clip", "border-inline-clip", "border-inline-start-clip",
		"border-inline-end-clip", "border-limit", "border-boundary", "border-shape":
		return ValidBorderClipCascadeValue(prop, value)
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
		return ValidCornerShapeCascadeValue(prop, value)
	case "rotate", "scale", "translate", "transform", "transform-origin", "transform-box",
		"offset", "offset-path", "offset-distance", "offset-rotate", "offset-anchor", "offset-position",
		"perspective", "perspective-origin", "backface-visibility", "transform-style":
		return ValidTransformCascadeValue(prop, value)
	case "clip", "clip-path", "clip-rule":
		return validClipCascadeValue(prop, value)
	case "fill", "fill-opacity", "fill-color", "fill-image", "fill-rule",
		"shape-rendering", "color-interpolation", "color-interpolation-filters", "text-anchor",
		"paint-order", "stop-color", "stop-opacity", "flood-color", "flood-opacity",
		"lighting-color", "fill-break", "fill-origin", "fill-position", "fill-repeat", "fill-size":
		return validSVGPaintCascadeValue(prop, value)
	case "cx", "cy", "r", "rx", "ry", "x", "y", "d",
		"marker", "marker-start", "marker-mid", "marker-end",
		"path-length", "vector-effect":
		return validSVGGeometryCascadeValue(prop, value)
	case "stroke", "stroke-align", "stroke-alignment", "stroke-break", "stroke-color",
		"stroke-dash-corner", "stroke-dash-justify", "stroke-dashadjust", "stroke-dasharray",
		"stroke-dashcorner", "stroke-dashoffset", "stroke-image", "stroke-linecap",
		"stroke-linejoin", "stroke-miterlimit", "stroke-opacity", "stroke-origin",
		"stroke-position", "stroke-repeat", "stroke-size", "stroke-width":
		return validSVGStrokeCascadeValue(prop, value)
	case "mask", "mask-clip", "mask-composite", "mask-image", "mask-mode",
		"mask-origin", "mask-position", "mask-repeat", "mask-size", "mask-type",
		"-webkit-mask", "-webkit-mask-clip", "-webkit-mask-composite", "-webkit-mask-image",
		"-webkit-mask-origin", "-webkit-mask-position", "-webkit-mask-repeat", "-webkit-mask-size":
		return validMaskCascadeValue(prop, value)
	case "image-orientation", "image-resolution", "object-view-box",
		"object-fit", "object-position", "image-rendering":
		return validImageAdjustCascadeValue(prop, value)
	case "background-color", "background-image", "background-blend-mode",
		"background-attachment", "background-position", "background-position-x",
		"background-position-y", "background-position-block", "background-position-inline",
		"background-repeat", "background-repeat-x", "background-repeat-y",
		"background-repeat-block", "background-repeat-inline":
		return validBackgroundCascadeValue(prop, value)
	case "column-count", "column-width", "column-height", "column-span",
		"column-fill", "column-wrap", "columns",
		"column-rule", "column-rule-width", "column-rule-style", "column-rule-color",
		"column-rule-break", "column-rule-inset", "column-rule-inset-cap",
		"column-rule-inset-cap-start", "column-rule-inset-cap-end", "column-rule-inset-start",
		"column-rule-inset-end", "column-rule-inset-junction", "column-rule-inset-junction-start",
		"column-rule-inset-junction-end", "column-rule-visibility-items":
		return validMulticolCascadeValue(prop, value)
	case "row-rule", "row-rule-width", "row-rule-style", "row-rule-color",
		"row-rule-break", "row-rule-inset", "row-rule-inset-cap",
		"row-rule-inset-cap-start", "row-rule-inset-cap-end", "row-rule-inset-start",
		"row-rule-inset-end", "row-rule-inset-junction", "row-rule-inset-junction-start",
		"row-rule-inset-junction-end", "row-rule-visibility-items",
		"rule", "rule-width", "rule-style", "rule-color", "rule-break",
		"rule-inset", "rule-inset-cap", "rule-inset-start", "rule-inset-end",
		"rule-inset-junction", "rule-overlap", "rule-visibility-items":
		return ValidPrintGapRuleCascadeValue(prop, value)
	case "border-image", "border-image-source", "border-image-slice",
		"border-image-width", "border-image-outset", "border-image-repeat":
		return validBorderImageCascadeValue(prop, value)
	case "mask-border", "mask-border-source", "mask-border-slice",
		"mask-border-width", "mask-border-outset", "mask-border-repeat", "mask-border-mode":
		return validMaskBorderCascadeValue(prop, value)
	case "border", "border-top", "border-right", "border-bottom", "border-left",
		"border-width", "border-style", "border-color",
		"border-top-width", "border-right-width", "border-bottom-width", "border-left-width",
		"border-top-style", "border-right-style", "border-bottom-style", "border-left-style",
		"border-top-color", "border-right-color", "border-bottom-color", "border-left-color",
		"border-block", "border-block-start", "border-block-end",
		"border-inline", "border-inline-start", "border-inline-end",
		"border-block-width", "border-block-start-width", "border-block-end-width",
		"border-inline-width", "border-inline-start-width", "border-inline-end-width",
		"border-block-style", "border-block-start-style", "border-block-end-style",
		"border-inline-style", "border-inline-start-style", "border-inline-end-style",
		"border-block-color", "border-block-start-color", "border-block-end-color",
		"border-inline-color", "border-inline-start-color", "border-inline-end-color",
		"border-radius", "border-top-left-radius", "border-top-right-radius",
		"border-bottom-right-radius", "border-bottom-left-radius",
		"border-left-radius", "border-right-radius",
		"border-top-radius", "border-bottom-radius",
		"border-block-start-radius", "border-block-end-radius",
		"border-inline-start-radius", "border-inline-end-radius",
		"border-start-start-radius", "border-start-end-radius",
		"border-end-start-radius", "border-end-end-radius",
		"outline", "outline-width", "outline-style", "outline-color", "outline-offset":
		return validBorderCascadeValue(prop, value)
	default:
		return validBackgroundBox(prop, value)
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
	if width, height := sizeAxes(prop); width != "" {
		widthValue, heightValue, ok := sizePair(prop, value)
		if !ok {
			// An invalid pair must leave both earlier axes intact.
			return nil, true
		}

		return []logicalPropDecl{{width, widthValue}, {height, heightValue}}, true
	}

	if expanded, ok := expandContainDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandFontDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandListStyleDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandBackgroundDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandTextBoxDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandFlexDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandColumnsDeclaration(prop, value); ok {
		return expanded, true
	}

	if expanded, ok := expandColumnRuleInsetDeclaration(prop, value); ok {
		return expanded, true
	}

	if gapDecls, ok := ExpandPrintGapRuleDeclaration(prop, value); ok {
		mapped := make([]logicalPropDecl, 0, len(gapDecls))

		for _, decl := range gapDecls {
			mapped = append(mapped, logicalPropDecl{prop: decl.Prop, val: decl.Val})
		}

		return mapped, true
	}

	if expanded, ok := expandTextStrokeDeclaration(prop, value); ok {
		return expanded, true
	}

	return expandLogicalBoxDeclaration(prop, value)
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
		return [4]string{"border-top", "border-right", "border-bottom", "border-left"}
	case borderWidthKeyword:
		return [4]string{"border-top-width", "border-right-width", "border-bottom-width", "border-left-width"}
	case borderStyleKeyword:
		return [4]string{"border-top-style", "border-right-style", "border-bottom-style", "border-left-style"}
	case borderColorKeyword:
		return [4]string{"border-top-color", "border-right-color", "border-bottom-color", "border-left-color"}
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
			out = append(out, logicalPropDecl{prop: "list-style-type", val: typ})

			break
		}
	}

	for _, tok := range strings.Fields(value) {
		if pos := parseListStylePosition(tok); pos != "" {
			out = append(out, logicalPropDecl{prop: "list-style-position", val: pos})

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
	if prop != "font" {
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
		out = append(out, logicalPropDecl{prop: "line-height", val: line})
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
	case cssFontWeightBold, "bolder", "lighter":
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
		return []logicalPropDecl{{"border-top", value}, {"border-bottom", value}}, true
	case cssPropBorderInline:
		return []logicalPropDecl{{"border-left", value}, {"border-right", value}}, true
	case cssPropBorderBlockStart:
		return []logicalPropDecl{{"border-top", value}}, true
	case cssPropBorderBlockEnd:
		return []logicalPropDecl{{"border-bottom", value}}, true
	case cssPropBorderInlineStart:
		return []logicalPropDecl{{"border-left", value}}, true
	case cssPropBorderInlineEnd:
		return []logicalPropDecl{{"border-right", value}}, true
	case cssPropBorderBlockColor:
		return []logicalPropDecl{{"border-top-color", value}, {"border-bottom-color", value}}, true
	case cssPropBorderInlineColor:
		return []logicalPropDecl{{"border-left-color", value}, {"border-right-color", value}}, true
	case cssPropBorderBlockStartColor:
		return []logicalPropDecl{{"border-top-color", value}}, true
	case cssPropBorderBlockEndColor:
		return []logicalPropDecl{{"border-bottom-color", value}}, true
	case cssPropBorderInlineStartColor:
		return []logicalPropDecl{{"border-left-color", value}}, true
	case cssPropBorderInlineEndColor:
		return []logicalPropDecl{{"border-right-color", value}}, true
	case cssPropBorderBlockStyle:
		return []logicalPropDecl{{"border-top-style", value}, {"border-bottom-style", value}}, true
	case cssPropBorderInlineStyle:
		return []logicalPropDecl{{"border-left-style", value}, {"border-right-style", value}}, true
	case cssPropBorderBlockStartStyle:
		return []logicalPropDecl{{"border-top-style", value}}, true
	case cssPropBorderBlockEndStyle:
		return []logicalPropDecl{{"border-bottom-style", value}}, true
	case cssPropBorderInlineStartStyle:
		return []logicalPropDecl{{"border-left-style", value}}, true
	case cssPropBorderInlineEndStyle:
		return []logicalPropDecl{{"border-right-style", value}}, true
	case cssPropBorderBlockWidth:
		return []logicalPropDecl{{"border-top-width", value}, {"border-bottom-width", value}}, true
	case cssPropBorderInlineWidth:
		return []logicalPropDecl{{"border-left-width", value}, {"border-right-width", value}}, true
	case cssPropBorderBlockStartWidth:
		return []logicalPropDecl{{"border-top-width", value}}, true
	case cssPropBorderBlockEndWidth:
		return []logicalPropDecl{{"border-bottom-width", value}}, true
	case cssPropBorderInlineStartWidth:
		return []logicalPropDecl{{"border-left-width", value}}, true
	case cssPropBorderInlineEndWidth:
		return []logicalPropDecl{{"border-right-width", value}}, true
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

	if val, found := raw["font"]; found {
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
	case "bolder":
		return current + fontWeightStep
	case "lighter":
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
	"display", "writing-mode", "direction", marginProperty, paddingProperty, borderProperty, borderTopProperty,
	borderRightProperty, borderBottomProperty, borderLeftProperty,
	gapKeyword, flexKeyword, containerKeyword,
	cssPropMarginInline, cssPropMarginBlock, cssPropPaddingInline, cssPropPaddingBlock,
	insetKeyword, cssPropInsetBlock, cssPropInsetInline, "column-rule",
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

//nolint:cyclop,goconst,funlen // vendor prefix lookup map
func normalizeVendorPrefix(prop string) string {
	if !strings.HasPrefix(prop, "-webkit-") {
		return prop
	}

	switch prop {
	case "-webkit-box-sizing", "-webkit-background-clip", "-webkit-background-origin", "-webkit-background-size",
		"-webkit-mask", "-webkit-mask-image", "-webkit-mask-clip",
		"-webkit-mask-origin", "-webkit-mask-position", "-webkit-mask-repeat", "-webkit-mask-size":
		return strings.TrimPrefix(prop, "-webkit-")
	case "-webkit-border-radius":
		return "border-radius"
	case "-webkit-border-top-left-radius":
		return "border-top-left-radius"
	case "-webkit-border-top-right-radius":
		return "border-top-right-radius"
	case "-webkit-border-bottom-left-radius":
		return "border-bottom-left-radius"
	case "-webkit-border-bottom-right-radius":
		return "border-bottom-right-radius"
	case "-webkit-transform":
		return "transform"
	case "-webkit-transform-origin":
		return "transform-origin"
	case "-webkit-backface-visibility":
		return "backface-visibility"
	case "-webkit-perspective":
		return "perspective"
	case "-webkit-perspective-origin":
		return "perspective-origin"
	case "-webkit-transform-style":
		return "transform-style"
	case "-webkit-flex":
		return "flex"
	case "-webkit-flex-basis":
		return "flex-basis"
	case "-webkit-flex-direction":
		return "flex-direction"
	case "-webkit-flex-flow":
		return "flex-flow"
	case "-webkit-flex-grow":
		return "flex-grow"
	case "-webkit-flex-shrink":
		return "flex-shrink"
	case "-webkit-flex-wrap":
		return "flex-wrap"
	case "-webkit-justify-content":
		return "justify-content"
	case "-webkit-align-content":
		return "align-content"
	case "-webkit-align-items":
		return "align-items"
	case "-webkit-align-self":
		return "align-self"
	case "-webkit-order":
		return "order"
	case "-webkit-box-shadow":
		return "box-shadow"
	case "-webkit-filter":
		return "filter"
	case "-webkit-box-align":
		return "align-items"
	case "-webkit-box-flex":
		return "flex-grow"
	case "-webkit-box-ordinal-group":
		return "order"
	case "-webkit-box-orient":
		return "flex-direction"
	case "-webkit-box-pack":
		return "justify-content"
	case "-webkit-text-fill-color":
		return "color"
	default:
		return prop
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
	case "-webkit-box-align":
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
	case "-webkit-box-pack":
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
	case "-webkit-box-orient":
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
	case "-webkit-box-ordinal-group":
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
