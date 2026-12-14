//nolint:all
//go:generate go run ../../scripts/gen-style-intern -dir . -out style_intern_gen.go
package pdfpaint

import (

)

// CSS keyword constants shared by the cascade (goconst).
const (
	inheritKeyword                = "inherit"
	solidKeyword                  = "solid"
	clearKeyword                  = "clear"
	visibleKeyword                = contentVisibilityVisible
	pageKeyword                   = "page"
	avoidKeyword                  = "avoid"
	avoidPageValue                = "avoid-page"
	remUnit                       = "rem"
	divElementName                = "div"
	styleElement                  = "style"
	borderWidthKeyword            = "border-width"
	borderStyleKeyword            = "border-style"
	borderColorKeyword            = "border-color"
	gapKeyword                    = "gap"
	containerKeyword              = "container"
	flexKeyword                   = "flex"
	flexStartKeyword              = "flex-start"
	cssPropMarginInline           = "margin-inline"
	cssPropMarginBlock            = "margin-block"
	cssPropPaddingInline          = "padding-inline"
	cssPropPaddingBlock           = "padding-block"
	cssPropInsetBlock             = "inset-block"
	cssPropInsetInline            = "inset-inline"
	cssPropInsetBlockStart        = "inset-block-start"
	cssPropInsetBlockEnd          = "inset-block-end"
	cssPropInsetInlineStart       = "inset-inline-start"
	cssPropInsetInlineEnd         = "inset-inline-end"
	cssPropBorderBlock            = "border-block"
	cssPropBorderInline           = "border-inline"
	cssPropBorderBlockStart       = "border-block-start"
	cssPropBorderBlockEnd         = "border-block-end"
	cssPropBorderInlineStart      = "border-inline-start"
	cssPropBorderInlineEnd        = "border-inline-end"
	cssPropBorderBlockColor       = "border-block-color"
	cssPropBorderInlineColor      = "border-inline-color"
	cssPropBorderBlockStartColor  = "border-block-start-color"
	cssPropBorderBlockEndColor    = "border-block-end-color"
	cssPropBorderInlineStartColor = "border-inline-start-color"
	cssPropBorderInlineEndColor   = "border-inline-end-color"
	cssPropBorderBlockStyle       = "border-block-style"
	cssPropBorderInlineStyle      = "border-inline-style"
	cssPropBorderBlockStartStyle  = "border-block-start-style"
	cssPropBorderBlockEndStyle    = "border-block-end-style"
	cssPropBorderInlineStartStyle = "border-inline-start-style"
	cssPropBorderInlineEndStyle   = "border-inline-end-style"
	cssPropBorderBlockWidth       = "border-block-width"
	cssPropBorderInlineWidth      = "border-inline-width"
	cssPropBorderBlockStartWidth  = "border-block-start-width"
	cssPropBorderBlockEndWidth    = "border-block-end-width"
	cssPropBorderInlineStartWidth = "border-inline-start-width"
	cssPropBorderInlineEndWidth   = "border-inline-end-width"
	cssDirectionLTR               = "ltr"
	cssDirectionRTL               = "rtl"
)

// hashFontFamily fingerprints a CSS font-family list without allocating.
func hashFontFamily(fams []string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)

	hash := uint64(offset64)

	for _, fam := range fams {
		for i := range len(fam) {
			hash ^= uint64(fam[i])
			hash *= prime64
		}

		hash ^= 0xff // token separator
		hash *= prime64
	}

	return hash
}

// fontWeightStep is the bolder/lighter adjustment applied to the current
// weight (CSS Fonts 3 §3.3; clamped by the 100..900 numeric range).
const fontWeightStep = 100

// asciiFoldBit is the single-bit mask that lowercases an ASCII letter
// (s[i]|asciiFoldBit maps 'A'-'Z' to 'a'-'z').
const asciiFoldBit = 0x20

// ResolvedStyle is the used style of one element: values the layout engine
// consumes, in points (or unitless where noted). Only the phase-04 subset is
// modeled; everything else keeps its initial value.
//
//nolint:lll // the resolved-style table keeps field comments beside each property
type ResolvedStyle struct {
	Display     string
	IsWebkitBox bool   // true when display was -webkit-box / -webkit-inline-box (legacy)
	Position    string // "static" | "relative" | "absolute" | fieldSizingFixed | "sticky"
	// Anchor positioning declarations (stored raw, resolved in
	// style_position_stacking.go).
	AnchorName           string
	AnchorScope          string
	PositionAnchor       string
	PositionArea         string
	PositionTry          string
	PositionTryFallbacks string
	PositionTryOrder     string
	PositionVisibility   string
	Float                string  // cssDisplayNone | floatLeft | floatRight
	Clear                string  // cssDisplayNone | floatLeft | floatRight | "both"
	BoxSizing            string  // "content-box" | "border-box"
	Top                  float64 // position offsets (pt); 0 = unset for absolute uses Auto flags
	Right                float64
	Bottom               float64
	Left                 float64
	TopAuto              bool
	RightAuto            bool
	BottomAuto           bool
	LeftAuto             bool
	FlexDirection        string  // "row" | fxCol | "row-reverse" | "column-reverse"
	FlexWrap             string  // "nowrap" | columnWrapWrap | "wrap-reverse"
	JustifyContent       string  // flex-start | flex-end | center | space-between | space-around | space-evenly
	AlignItems           string  // stretch | flex-start | center | flex-end
	AlignContent         string  // flex-start | flex-end | center | space-between | space-around | space-evenly | stretch
	AlignSelf            string  // auto | stretch | flex-start | flex-end | center | start | end
	JustifyItems         string  // grid: stretch | start | end | center
	JustifySelf          string  // grid item: auto | stretch | start | end | center
	Gap                  float64 // flex/grid gap shorthand (pt); kept for backward compat
	RowGap               float64 // pt; 0 with ColumnGap 0 → layout falls back to Gap
	ColumnGap            float64
	ColumnGapNormal      bool    // true when column-gap is normal/initial (multicol → 1em; flex/grid → 0)
	ColumnCount          int     // 0 = auto; ≥1 = used count hint
	ColumnWidth          float64 // -1 = auto; else length in pt
	ColumnHeight         float64 // -1 = auto; else length in pt (Multicol 2)
	ColumnWrap           string  // "auto" | "nowrap" | columnWrapWrap
	ColumnSpan           string  // cssDisplayNone | "all" (multicol spanner)
	ColumnFill           string  // balanceKeyword | overflowAuto
	ColumnRuleWidth      float64 // pt; CSS initial medium
	ColumnRuleStyle      string  // none | solid | dashed | dotted
	ColumnRuleColor      [3]float64
	ColumnRuleColorSet   bool // false → paint uses currentColor (Color)
	// Row gap rules (CSS Gaps 1, phase 102.5.16-102.5.42). Insets are flat
	// value/percent/overlap-join triples; zero is the initial inset.
	RowRuleWidth                  float64
	RowRuleStyle                  string
	RowRuleColor                  [3]float64
	RowRuleColorSet               bool
	RowRuleBreak                  string
	RowRuleVisibilityItems        string
	RuleOverlap                   string
	RowRuleInsetCapStartVal       float64
	RowRuleInsetCapStartPct       bool
	RowRuleInsetCapStartJoin      bool
	RowRuleInsetCapEndVal         float64
	RowRuleInsetCapEndPct         bool
	RowRuleInsetCapEndJoin        bool
	RowRuleInsetJunctionStartVal  float64
	RowRuleInsetJunctionStartPct  bool
	RowRuleInsetJunctionStartJoin bool
	RowRuleInsetJunctionEndVal    float64
	RowRuleInsetJunctionEndPct    bool
	RowRuleInsetJunctionEndJoin   bool
	// Initial-letter drop/raised caps (CSS Inline 3). Size 0 = normal.
	// Authoring: apply on a real leading element (e.g. <span>); :first-letter
	// is rejected by the CSS selector parser.
	InitialLetterSize   float64 // size in lines; 0 = normal
	InitialLetterSink   int     // sink lines; 0 with size>0 means size (drop)
	InitialLetterAlign  string  // alphabetic | ideographic | hanging | leading
	InitialLetterWrap   string  // none | first | all | grid | <length>
	InlineSizing        string  // Explicit normal or stretch uses the parent line metrics.
	FieldSizing         string  // content sizes an auto textarea to its text; empty or fixed keeps rows.
	ZoomFactor          float64 // own declared zoom factor; 1 = normal (97.2.21)
	EffectiveZoomFactor float64 // own times ancestors' effective zoom; 1 = normal
	FlexGrow            float64
	FlexShrink          float64 // default 1; 0 disables shrink
	FlexBasis           float64 // -1 = auto
	FlexBasisPercent    float64 // >=0 means % of flex container content main size (width/height)
	FlexOrder           int
	FlexLineCount       int // max flex lines before nowrap overflow; 0 = no cap (draft)
	ZIndex              int
	ZIndexSet           bool
	// WritingMode is CSS writing-mode ("horizontal-tb" | "vertical-rl" | "vertical-lr").
	WritingMode string
	// Direction is CSS direction ("ltr" | "rtl").
	Direction           string
	Filter              string
	BackdropFilter      string // computed backdrop-filter list, "" or "none" = no effect
	MixBlendMode        string // normal | multiply | screen | ...
	BackgroundBlendMode string // comma-separated background layer modes
	Isolation           string // auto | isolate
	GridTemplateColumns string // raw grid-template-columns value
	GridTemplateRows    string
	GridTemplateAreas   string  // raw grid-template-areas value
	GridArea            string  // named area (custom-ident); empty = line-based placement
	GridAutoFlow        string  // "row" | fxCol | "dense" | "row dense" | "column dense"
	GridAutoColumns     string  // raw grid-auto-columns value (auto | length | minmax(...))
	GridAutoRows        string  // raw grid-auto-rows value
	GridColumnSpan      int     // from grid-column: span N (default 1)
	GridColumnStart     int     // 1-based; 0 = auto
	GridRowSpan         int     // from grid-row: span N (default 1)
	GridRowStart        int     // 1-based; 0 = auto
	Width               float64 // -1 = auto; absolute length in pt when WidthPercent < 0
	WidthPercent        float64 // >=0 means width is that % of the containing block at layout time
	Height              float64 // -1 = auto; absolute length in pt when HeightPercent < 0
	HeightPercent       float64 // >=0 means height is that % of the CB; indefinite CB → auto (cyclic honesty)
	MinWidth            float64 // absolute pt when MinWidthPercent < 0; 0 = auto (content min for flex)
	MinWidthPercent     float64 // >=0 means % of containing block (deferred like WidthPercent)
	MinWidthSet         bool    // true when min-width was explicitly declared, including 0
	MaxWidth            float64
	MaxWidthPercent     float64 // >=0 means % of containing block / img clamp context
	MinHeight           float64
	MinHeightPercent    float64 // >=0 means % of CB height; indefinite → ignore
	MaxHeight           float64
	MaxHeightPercent    float64 // >=0 means % of CB height; -1 = none/auto (mirrors MaxWidthPercent)
	Overflow            string  // contentVisibilityVisible | "hidden" | overflowScroll | "auto" | overflowClip (non-visible = sticky scrollport)
	OverflowX           string
	OverflowY           string
	// Visibility is CSS visibility: "visible" | "hidden" | "collapse".
	// Empty means visible. hidden and collapse skip paint and keep layout size.
	Visibility                                                                                     string
	MarginTop                                                                                      float64
	MarginRight                                                                                    float64
	MarginBottom                                                                                   float64
	MarginLeft                                                                                     float64
	MarginTopAuto                                                                                  bool // margin-top: auto in a flex column
	MarginBottomAuto                                                                               bool // margin-bottom: auto in a flex column
	MarginLeftAuto                                                                                 bool // margin-left: auto (horizontal centering with right auto)
	MarginRightAuto                                                                                bool // margin-right: auto
	PaddingTop                                                                                     float64
	PaddingRight                                                                                   float64
	PaddingBottom                                                                                  float64
	PaddingLeft                                                                                    float64
	BorderTop                                                                                      border
	BorderRight                                                                                    border
	BorderBottom                                                                                   border
	BorderLeft                                                                                     border
	BorderRadius                                                                                   float64
	BorderRadiusPercent                                                                            float64
	BorderRadiusTopLeft, BorderRadiusTopRight, BorderRadiusBottomRight, BorderRadiusBottomLeft     float64
	BorderRadiusTopLeftY, BorderRadiusTopRightY, BorderRadiusBottomRightY, BorderRadiusBottomLeftY float64
	// Corner shape per physical corner: superellipse K (1 = round)
	// and canonical keyword (round initial).
	CornerShapeTopLeft, CornerShapeTopRight, CornerShapeBottomRight, CornerShapeBottomLeft                             float64
	CornerShapeTopLeftKeyword, CornerShapeTopRightKeyword, CornerShapeBottomRightKeyword, CornerShapeBottomLeftKeyword string
	// Advanced border edges (102.4): clip lists, limit, boundary, shape.
	BorderClip, BorderTopClip, BorderRightClip, BorderBottomClip, BorderLeftClip         string
	BorderBlockClip, BorderBlockStartClip, BorderBlockEndClip, BorderInlineClip          string
	BorderInlineStartClip, BorderInlineEndClip, BorderLimit, BorderBoundary, BorderShape string
	Color                                                                                [3]float64
	BGColor                                                                              [4]float64 // rgba, 0..1
	// AccentColor is CSS accent-color when authored; AccentColorSet is false
	// when the property is absent so widgets can keep their default fill.
	AccentColor    [3]float64
	AccentColorSet bool
	FontFamily     []string
	// famHash is the FNV-1a fingerprint of FontFamily, computed once during
	// style resolution. Text measurement reuses
	// it instead of re-hashing the family list per run.
	famHash            uint64
	FontSize           float64 // pts
	FontWeight         int
	FontItalic         bool
	LineHeight         float64 // pts; 0 = "normal"
	LineHeightUnitless float64 // multiplier when line-height was unitless; 0 otherwise
	TextAlign          string  // floatLeft | floatRight | "center" | "justify"
	TextAlignLast      string  // "auto" | "left" | "right" | "center" | "justify"
	TextTransform      string  // "none" | "uppercase" | "lowercase" | "capitalize"
	VerticalAlign      string  // namedFlowKeywordBaseline | "top" | cssVerticalAlignMiddle | cssVerticalAlignBottom
	VerticalAlignShift float64 // pt; CSS length vertical-align (positive raises)
	// DominantBaseline and AlignmentBaseline are the CSS Inline 3 baseline
	// selectors. DominantBaseline is inherited, AlignmentBaseline is not.
	// Empty or "auto" defers to the alphabetic baseline.
	DominantBaseline   string
	AlignmentBaseline  string
	WhiteSpace         string // "normal" | "nowrap" | "pre" | "pre-wrap" | "pre-line"
	WhiteSpaceCollapse string // namedFlowKeywordCollapse | "preserve" | "preserve-breaks" | "preserve-spaces" | breakSpacesKeyword
	WhiteSpaceTrim     string // "none" | "discard-before" | "discard-after" | "discard-inner"
	TextWrap           string
	TextWrapMode       string
	TextWrapStyle      string
	TabSize            float64
	Hyphens            string
	HyphenateCharacter string
	// HyphenateLimitMinWord/Before/After are hyphenate-limit-chars components.
	// Zero means CSS auto (5 / 2 / 2) at the SHY consumer.
	HyphenateLimitMinWord   int
	HyphenateLimitMinBefore int
	HyphenateLimitMinAfter  int
	HyphenateLimitLast      string  // "none" | pageBreakAlways | "column" | "page" | "spread"
	HyphenateLimitLines     int     // -1 = no-limit (initial)
	HyphenateLimitZonePt    float64 // absolute zone; ignored when ZonePercent >= 0
	HyphenateLimitZonePct   float64 // 0..100 when set; -1 means use ZonePt
	HangingPunctuation      string  // "none" | "first" | "last" | "allow-end" | …
	TextJustify             string
	LineBreak               string
	// OverflowWrap is CSS overflow-wrap / word-wrap: "normal" | "break-word" | "anywhere".
	OverflowWrap string
	// WordBreak is CSS word-break: "normal" | "break-all" | "keep-all".
	WordBreak               string
	TextDecoration          string // cssDisplayNone | cssTextDecorationUnderline | "line-through"
	TextDecorationLine      string
	TextDecorationColor     [3]float64
	TextDecorationColorSet  bool
	TextDecorationStyle     string
	TextDecorationThickness float64
	TextUnderlineOffset     float64
	TextUnderlinePosition   string
	TextShadowX             float64
	TextShadowY             float64
	TextShadowBlur          float64
	TextShadowColor         [3]float64
	TextShadowSet           bool
	// TextStrokeColor is the -webkit-text-stroke-color used color. Set
	// is false at the currentcolor initial, where the stroke follows
	// the fill (text_stroke_color.go).
	TextStrokeColor    [3]float64
	TextStrokeColorSet bool
	// TextStrokeWidth is the -webkit-text-stroke-width in points. 0 is
	// the initial and paints no stroke (text_stroke.go).
	TextStrokeWidth float64
	// TextRendering is the canonical text-rendering keyword: auto
	// (initial), optimizeSpeed, optimizeLegibility, or
	// geometricPrecision (text_rendering.go).
	TextRendering string
	LetterSpacing float64
	// WordSpacing is CSS word-spacing in points; 0 is normal.
	WordSpacing float64
	// WordSpaceTransform is CSS word-space-transform. "none" (initial)
	// leaves U+200B and wbr alone. "space" replaces them with U+0020.
	// "ideographic-space" replaces them with U+3000. Either may pair
	// with auto-phrase; no phrase breaks are inserted.
	WordSpaceTransform string
	TextIndent         float64
	ListStyleType      string // "disc" | "circle" | "square" | "decimal" | cssDisplayNone | …
	BorderCollapse     string // "separate" | namedFlowKeywordCollapse
	BorderSpacing      float64
	BorderSpacingV     float64
	TableLayout        string // overflowAuto | fieldSizingFixed
	CaptionSide        string // "top" | "bottom" | "left" | "right"; empty means top
	IsReplaced         bool   // img, hr
	PageBreakBefore    string // "" | pageBreakAlways | "avoid"
	PageBreakAfter     string // "" | pageBreakAlways | "avoid"
	PageBreakInside    string // "" | pageBreakAlways | "avoid"
	// MarginBreak is CSS margin-break ("auto" | "keep" | "discard") for page breaks.
	MarginBreak string
	// PageName is the CSS page used value: empty is auto, else a lower-case
	// named page ident. Specified auto keeps the parent used value.
	PageName      string
	Orphans       int    // CSS orphans; inherited; initial 2; integer ≥ 1
	Widows        int    // CSS widows; inherited; initial 2; integer ≥ 1
	EmptyCells    string // "show" | "hide"; inherited per CSS Tables 3; "" = show (initial)
	ContainerType string // "" | "normal" | "inline-size" | "size"
	ContainerName string // space-separated lower-case names; empty = none
	// Static 2D CSS transforms (paint-time CTM; sibling flow unchanged).
	Transform            Matrix2D
	HasTransform         bool
	TranslateXPercent    float64 // % of border-box width for `translate` longhand
	TranslateXPercentSet bool
	TranslateYPercent    float64 // % of border-box height
	TranslateYPercentSet bool
	// Motion path and 3D camera declarations (stored raw, resolved
	// at stamp time in transform.go).
	Offset               string
	OffsetPath           string
	OffsetDistance       string
	OffsetRotate         string
	OffsetAnchor         string
	OffsetPosition       string
	PerspectiveDist      float64
	HasPerspective       bool
	PerspectiveOriginSet bool
	TransformStyle       string // flat (initial) | preserve-3d
	BackfaceVisibility   string // visible (initial) | hidden
	Transform3D          [16]float64
	HasTransform3D       bool
	Opacity              float64 // 0..1; initial 1; also from filter:opacity()
	Content              string
	GridColumnEnd        int
	GridRowEnd           int
	// Outline* is CSS outline. Empty OutlineStyle means none. Does not affect layout size.
	OutlineWidth    float64
	OutlineStyle    string
	OutlineColor    [3]float64
	OutlineColorSet bool
	OutlineOffset   float64
	// BackgroundImage is a raw url(...) target for the first layer, empty if none.
	BackgroundImage        string
	BackgroundPosX         string
	BackgroundPosY         string
	BackgroundSize         string
	BackgroundRepeat       string
	BackgroundRepeatX      string
	BackgroundRepeatY      string
	BackgroundRepeatBlock  string
	BackgroundRepeatInline string
	BackgroundClip         string
	BackgroundOrigin       string
	BackgroundAttachment   string
	// ClipPath is the canonical clip-path value: inset() | circle() | ellipse()
	// | polygon() | url(#id). Empty means no clip (none / unsupported / invalid).
	// A url(#id) value settles at mask time against a same-document
	// <clipPath> (clip_path_url.go).
	ClipPath string
	// ClipRule is the inherited clip-rule keyword: nonzero (initial)
	// or evenodd. Applied to polygon clip shapes at mask time.
	ClipRule string
	// CSS mask layer values (lists as authored, initial per spec).
	MaskImage         string // "none" initial
	MaskMode          string // match-source initial
	MaskComposite     string // add initial
	MaskPosition      string // 0% 0% initial
	MaskRepeat        string // repeat initial
	MaskSize          string // auto initial
	MaskOrigin        string // border-box initial
	MaskClip          string // border-box initial
	MaskType          string // alpha | luminance; "" undeclared
	BorderImageSource string
	BorderImageSlice  string
	BorderImageWidth  string
	BorderImageOutset string
	BorderImageRepeat string
	// CSS mask-border values (strings as authored; empty = initial
	// handling in the mask-border consumer).
	MaskBorderSource string
	MaskBorderSlice  string
	MaskBorderWidth  string
	MaskBorderOutset string
	MaskBorderRepeat string
	MaskBorderMode   string
	// ListStylePosition is "inside" or "outside"; empty means outside.
	ListStylePosition string
	QuotesRaw         string
	QuotesOpen        string
	QuotesClose       string
	CounterReset      string
	CounterIncrement  string
	CounterSet        string
	ListStyleImage    string
	BoxShadowX        float64
	BoxShadowY        float64
	BoxShadowBlur     float64
	BoxShadowSpread   float64
	BoxShadowColor    [3]float64
	BoxShadowSet      bool
	BoxShadowInset    bool
	BoxShadowRaw      string
	Fill              [3]float64
	FillSet           bool
	FillOpacity       float64
	FillOpacitySet    bool
	// SVG paint declarations (101.3 storage; raster emulation for
	// several lives in internal/svg and is not yet ported).
	FillRule                  string // nonzero initial | evenodd
	ShapeRendering            string // auto initial | optimizespeed | crispedges | geometricprecision
	ColorInterpolation        string // srgb initial | linearrgb
	ColorInterpolationFilters string // srgb initial | linearrgb
	// ColorInterpolationFiltersSet reports declaration provenance for the
	// value above: true when a declaration on this element set it (wide
	// keywords included), or when an ancestor that declared it passed it
	// down through inheritance. The SVG bake writes the attribute only
	// then, so a never-declared element keeps the rasterizer default
	// (linear) instead of the srgb initial, matching upstream
	// layout_svg.go:481-489.
	ColorInterpolationFiltersSet bool
	SVGStopColor                 string
	SVGStopOpacity               string
	SVGPaintOrder                string
	SVGFloodColor                string
	SVGFloodOpacity              string
	LightingColor                string
	SVGFillImage                 string
	FillBreak                    string
	FillOrigin                   string
	FillPosition                 string
	FillRepeat                   string
	FillSize                     string
	TextAnchor                   string // start | middle | end
	Stroke                       [3]float64
	StrokeSet                    bool
	// StrokeColorOnly is true when Stroke came from stroke-color rather
	// than an ordinary stroke declaration. The SVG bake precedence is
	// ordinary stroke, then stroke-image, then stroke-color (upstream
	// svg_paint_ext.go), which needs the two sources told apart.
	StrokeColorOnly  bool
	StrokeWidth      float64
	StrokeWidthSet   bool
	StrokeOpacity    float64
	StrokeDashArray  []float64
	StrokeDashOffset float64
	StrokeLineCap    string
	StrokeLineJoin   string
	StrokeMiterLimit float64
	// SVG geometry properties (canonical strings; empty = unset).
	SVGCx                    string
	SVGCy                    string
	SVGR                     string
	SVGRx                    string
	SVGRy                    string
	SVGX                     string
	SVGY                     string
	SVGD                     string
	SVGMarkerStart           string
	SVGMarkerMid             string
	SVGMarkerEnd             string
	SVGPathLength            string
	SVGVectorEffect          string
	TextOverflow             string
	LineClamp                int
	MaxLines                 int
	MarginTrim               string
	BoxDecorationBreak       string
	TextDecorationSkipInk    string
	OverflowClipMarginTop    float64
	OverflowClipMarginRight  float64
	OverflowClipMarginBottom float64
	OverflowClipMarginLeft   float64
	// Containment and content visibility (CSS Containment).
	Contain                    string  // "none" or space-separated: size layout paint style content
	ContainIntrinsicWidth      float64 // pt; -1 = auto/unset
	ContainIntrinsicHeight     float64 // pt; -1 = auto/unset
	ContainIntrinsicBlockSize  float64 // pt; -1 = auto/unset
	ContainIntrinsicInlineSize float64 // pt; -1 = auto/unset
	ContentVisibility          string  // contentVisibilityVisible | "hidden" | "auto"
	// Print color adjustment family.
	ColorAdjust       string // print-color-adjust/color-adjust: "economy" | "exact"
	ForcedColorAdjust string // "auto" | "none"
	ColorScheme       string // raw value: "normal" | "light" | "dark" | "light dark" | "only light"
	DynamicRangeLimit string // raw value
	// Font variation / shaping overrides.
	FontLanguageOverride  string // "normal" or quoted string
	FontOpticalSizing     string // "auto" | "none"
	FontPalette           string // raw value
	FontVariationSettings string // raw value
	// OpenType feature / variant / synthesis / width / size-adjust (CSS Fonts).
	FontFeatureSettings    string  // "normal" or canonical `"tag" N, ...`
	FontKerning            string  // "auto" | "normal" | "none"
	FontSizeAdjust         float64 // aspect number; used when FontSizeAdjustSet
	FontSizeAdjustSet      bool
	FontSizeAdjustFromFont bool    // from-font: used size keeps the specified size
	FontWidth              float64 // percent; 100 = normal
	FontSynthesisWeight    bool    // true = auto (allow fake bold)
	FontSynthesisStyle     bool    // true = auto; no consumer yet
	FontSynthesisSmallCaps bool    // true = auto; no consumer yet
	FontSynthesisPosition  bool    // true = auto; no consumer yet
	FontVariantCaps        string  // "normal" | small-caps | ...
	FontVariantLigatures   string  // "normal" | "none" | keyword list
	FontVariantNumeric     string  // "normal" | keyword list
	FontVariantPosition    string  // "normal" | "sub" | verticalAlignSuper
	FontVariantEastAsian   string  // "normal" | keyword list
	FontVariantAlternates  string  // historical-forms / stylistic() / styleset() / swash(); OT tags
	FontVariantEmoji       string  // normal|text|emoji|unicode; presentation consumer
	// Image adjustment.
	ImageOrientation      string  // "from-image" | "none" | raw angle
	ImageOrientationAngle float64 // degrees; 0 = unset
	ImageResolution       string  // "from-image" | raw resolution token
	ImageResolutionDPI    float64 // 0 = unset/from-image
	ObjectViewBox         string  // raw value
	ObjectFit             string  // fill | contain | cover | none | scale-down
	ObjectPositionX       string  // background-position-x grammar subset
	ObjectPositionY       string
	// ImageRendering is the image-rendering keyword: auto (initial),
	// optimizeQuality, or optimizeSpeed. Inherited.
	ImageRendering string
	// AspectRatio is width/height; 0 means auto/unset.
	AspectRatio float64
	// CSS Shapes (outside wrap) + page-float extras (87.6).
	ShapeOutside       string  // "none" | circle()/ellipse()/inset() canonical
	ShapeMargin        float64 // pt when ShapeMarginPercent < 0
	ShapeMarginPercent float64 // >=0 means % of reference diagonal/√2; -1 = length
	// CSS Shapes inside + image threshold. ShapeInside is not
	// inherited; ""/auto keeps the content box.
	ShapeInside         string  // "auto" | circle()/ellipse()/inset()/polygon() canonical
	ShapeInsideBox      string  // "" = content-box; margin/border/padding/content-box
	ShapeInsideOutside  bool    // shape-inside: outside-shape copies ShapeOutside
	ShapePadding        float64 // pt when ShapePaddingPercent < 0
	ShapePaddingPercent float64 // >=0 means % of reference diagonal/√2; -1 = length
	ShapeImageThreshold float64 // 0..1 alpha cutoff for url() shape masks; 0 initial
	FloatOffset         float64 // pt nudge on placeFloat when FloatOffsetPercent < 0
	FloatOffsetPercent  float64 // >=0 means % of float border-box height; -1 = length
	FloatReference      string  // floatRefInline | "column" | "region" | "page"
	FloatDefer          string  // "" | "last" | decimal column count
	// Advanced text support.
	TextCombineUpright       string  // "none" | "all" | "digits N"
	TextDecorationInset      float64 // pt; start inset
	TextDecorationInsetEnd   float64 // pt; end inset (defaults to start inset)
	TextDecorationSkip       string  // raw shorthand value
	TextDecorationSkipBox    string
	TextDecorationSkipSelf   string
	TextDecorationSkipSpaces string
	TextOrientation          string // "mixed" | "upright" | "sideways"
	// GlyphOrientationVertical is the SVG glyph orientation in vertical
	// text: ""/auto keeps text-orientation behavior, 0 stacks glyphs
	// upright, 90 keeps the rotated form.
	GlyphOrientationVertical string
	// BaselineSource picks the first or last baseline set of an
	// inline-level box for alignment with the parent line. Not
	// inherited. Initial auto.
	BaselineSource string
	// Named-flow declarations (stored raw, planner in named_flows.go).
	BoxSnap        string
	Continue       string
	CopyInto       string
	FlowFrom       string
	FlowInto       string
	FlowIntoKind   string
	FlowTolerance  string
	RegionFragment string
	WrapAfter      string
	WrapBefore     string
	WrapFlow       string
	WrapInside     string
	WrapThrough    string
	// Navigation and reading-order declarations. None inherit.
	// BookmarkLevel is -1 unset, 0 none, >=1 explicit level.
	BookmarkLabel   string
	BookmarkLevel   int
	BookmarkState   string // open (initial) | closed
	FootnoteDisplay string // block (initial) | inline | compact
	FootnotePolicy  string // auto (initial) | line | block
	LinkParameters  string
	ReadingFlow     string // normal (initial) | source-order | flex-visual | ...
	ReadingOrder    int
	ReadingOrderSet bool
	StringSet       string
	UnicodeBidi     string // "normal" | "embed" | "isolate" | "bidi-override" | "isolate-override" | "plaintext"
	// CSS Inline 3 text-box family (trim is not inherited; edge is).
	TextBoxTrim      string // "none" | textBoxTrimStartKeyword | trimEndKeyword | "trim-both"
	TextBoxEdgeOver  string // "auto" | "text" | "cap" | "ex" | …
	TextBoxEdgeUnder string // "auto" | "text" | initialLetterAlignAlpha | …
	// LinePadding is CSS line-padding in points. It insets both ends
	// of every line, including lines after the first. Zero is initial.
	LinePadding float64
	// LineFitEdge is line-fit-edge. "leading" (initial) keeps the
	// span padding and border in the line box. "text" leaves them out.
	LineFitEdge string
	// CSS Text 4/5 spacing + group align + fit.
	TextAutospace   string // "no-autospace" | "ideograph-alpha" | …
	TextSpacing     string // "normal" | textBoxTrimStartKeyword | …
	TextSpacingTrim string // spaceAllKeyword | textBoxTrimStartKeyword | "trim-both" | …
	TextGroupAlign  string // "none" | RubyAlignStart | namedFlowKeywordEnd | "left" | "right" | "center"
	TextFit         string // normalized text-fit grammar; ""/none is initial
	// CustomProps holds resolved CSS custom properties (--*) for this element
	// (inherited). Shared with the parent map when the element declares none.
	CustomProps map[string]string
}

const (
	widthMaxContent = -2.0
	widthMinContent = -3.0
)

func isIntrinsicWidth(width float64) bool {
	return width == widthMaxContent || width == widthMinContent
}

type border struct {
	Width      float64 // layout width in CSS points, retained for pagination geometry
	PaintWidth float64 // device paint width; zero means use Width
	Style      string  // cssDisplayNone | "solid" | "dashed" | "dotted"
	Color      [3]float64
	// Transparent marks a fully transparent color: layout keeps its width,
	// paint emits nothing. Zero value false keeps every other border opaque.
	Transparent bool
}
