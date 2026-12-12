//nolint:all
//go:generate go run ../../scripts/gen-style-intern -dir . -out style_intern_gen.go
package layout

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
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
	TopPct, RightPct     insetPercent // bare percentage insets, resolved against the containing block
	BottomPct, LeftPct   insetPercent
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
	TransformOrigin      transformOriginSpec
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
	PerspectiveOrigin    transformOriginSpec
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

// initialStyle returns the CSS initial values.
func initialStyle() ResolvedStyle { //nolint:funlen // complete CSS initial-value record
	return ResolvedStyle{ //nolint:exhaustruct // intentional zero fields
		Display:                floatRefInline,
		Position:               "static",
		Float:                  cssDisplayNone,
		FlexGrow:               0,
		FlexShrink:             1,
		FlexBasis:              -1,
		FlexBasisPercent:       -1,
		Clear:                  cssDisplayNone,
		BoxSizing:              "content-box",
		TopAuto:                true,
		RightAuto:              true,
		BottomAuto:             true,
		LeftAuto:               true,
		FlexDirection:          "row",
		FlexWrap:               "nowrap",
		JustifyContent:         "flex-start",
		AlignItems:             "stretch",
		AlignContent:           "stretch",
		AlignSelf:              overflowAuto,
		JustifyItems:           "stretch",
		JustifySelf:            overflowAuto,
		ColumnGapNormal:        true,
		ColumnWidth:            -1,
		ColumnHeight:           -1,
		ColumnWrap:             columnWrapAuto,
		ColumnSpan:             cssDisplayNone,
		ColumnFill:             balanceKeyword,
		ZoomFactor:             1,
		EffectiveZoomFactor:    1,
		RowRuleWidth:           borderWidth(mediumKeyword, 0),
		RowRuleStyle:           cssDisplayNone,
		RowRuleBreak:           contentNormal,
		RowRuleVisibilityItems: contentNormal,
		RuleOverlap:            "row-over-column",
		ColumnRuleWidth:        borderWidth(mediumKeyword, 0),
		ColumnRuleStyle:        cssDisplayNone,
		InitialLetterAlign:     initialLetterAlignAlpha,
		InitialLetterWrap:      "none",
		Width:                  -1,
		WidthPercent:           -1,
		Height:                 -1,
		HeightPercent:          -1,
		MinWidth:               0,
		MinWidthPercent:        -1,
		MaxWidth:               -1,
		MaxWidthPercent:        -1,
		MinHeight:              0,
		MinHeightPercent:       -1,
		MaxHeight:              -1,
		MaxHeightPercent:       -1,
		Overflow:               contentVisibilityVisible,
		OverflowX:              contentVisibilityVisible,
		OverflowY:              contentVisibilityVisible,
		Visibility:             visibleKeyword,
		Color:                  [3]float64{0, 0, 0},
		BGColor:                [4]float64{0, 0, 0, 0},
		FontFamily:             nil,
		// Empty family hashes to the FNV-1a offset, matching what
		// resolveElementStyle records for elements without font-family.
		famHash:                   hashFontFamily(nil),
		FontSize:                  12, // 16px at 96dpi
		FontWeight:                400,
		TextTransform:             textTransformNone,
		VerticalAlign:             namedFlowKeywordBaseline,
		DominantBaseline:          "auto",
		AlignmentBaseline:         "auto",
		BaselineSource:            baselineSourceAuto,
		BookmarkLevel:             -1,
		BookmarkState:             emphasisStyleOpen,
		FootnoteDisplay:           "block",
		FootnotePolicy:            "auto",
		ReadingFlow:               "normal",
		WhiteSpace:                "normal",
		TabSize:                   defaultTabSize,
		HyphenateCharacter:        "-",
		HyphenateLimitLast:        cssDisplayNone,
		HyphenateLimitLines:       -1,
		HyphenateLimitZonePct:     -1,
		HangingPunctuation:        cssDisplayNone,
		OverflowWrap:              "normal",
		WordBreak:                 "normal",
		TextDecoration:            cssDisplayNone,
		TextRendering:             textRenderingAuto,
		ListStyleType:             "disc",
		BorderCollapse:            "separate",
		BorderSpacing:             0,
		TableLayout:               overflowAuto,
		GridColumnSpan:            1,
		GridRowSpan:               1,
		WritingMode:               writingModeHorizontalTB,
		Direction:                 cssDirectionLTR,
		MixBlendMode:              blendNormal,
		BackgroundBlendMode:       blendNormal,
		Isolation:                 "auto",
		Orphans:                   2,
		Widows:                    2,
		EmptyCells:                "",
		Transform:                 IdentityMatrix(),
		TransformOrigin:           defaultTransformOrigin(),
		TransformStyle:            "flat",
		BackfaceVisibility:        contentVisibilityVisible,
		Opacity:                   1,
		FillOpacity:               1,
		FillRule:                  "nonzero",
		ShapeRendering:            "auto",
		ColorInterpolation:        srgbKeyword,
		ColorInterpolationFilters: srgbKeyword,
		StrokeOpacity:             1,

		// Re-added support properties (2026-09-12 demotions).
		Contain:                       "none",
		ContainIntrinsicWidth:         -1,
		ContainIntrinsicHeight:        -1,
		ContainIntrinsicBlockSize:     -1,
		ContainIntrinsicInlineSize:    -1,
		ContentVisibility:             contentVisibilityVisible,
		ColorAdjust:                   "economy",
		ForcedColorAdjust:             "auto",
		ColorScheme:                   "normal",
		DynamicRangeLimit:             "no-limit",
		FontLanguageOverride:          "normal",
		FontOpticalSizing:             "auto",
		FontPalette:                   "normal",
		FontVariationSettings:         "normal",
		FontFeatureSettings:           "normal",
		FontKerning:                   "auto",
		FontWidth:                     100,
		FontSynthesisWeight:           true,
		FontSynthesisStyle:            true,
		FontSynthesisSmallCaps:        true,
		FontSynthesisPosition:         true,
		FontVariantCaps:               "normal",
		FontVariantLigatures:          "normal",
		FontVariantNumeric:            "normal",
		FontVariantPosition:           "normal",
		FontVariantEastAsian:          "normal",
		FontVariantAlternates:         "normal",
		FontVariantEmoji:              "normal",
		ImageOrientation:              imageAdjustFromImage,
		ImageResolution:               imageAdjustFromImage,
		ObjectViewBox:                 "none",
		ObjectFit:                     "fill",
		CornerShapeTopLeft:            1,
		CornerShapeTopRight:           1,
		CornerShapeBottomRight:        1,
		CornerShapeBottomLeft:         1,
		CornerShapeTopLeftKeyword:     cornerShapeKeywordRound,
		CornerShapeTopRightKeyword:    cornerShapeKeywordRound,
		CornerShapeBottomRightKeyword: cornerShapeKeywordRound,
		CornerShapeBottomLeftKeyword:  cornerShapeKeywordRound,
		MaskImage:                     "none",
		MaskMode:                      "match-source",
		MaskComposite:                 "add",
		MaskPosition:                  "0% 0%",
		MaskRepeat:                    maskRepeatRepeat,
		MaskSize:                      "auto",
		MaskOrigin:                    "border-box",
		MaskClip:                      "border-box",
		ObjectPositionX:               "50%",
		ObjectPositionY:               "50%",
		ImageRendering:                imageRenderingAuto,
		ShapeOutside:                  shapeOutsideNone,
		ShapeMarginPercent:            -1,
		ShapeInside:                   shapeInsideAuto,
		ShapePaddingPercent:           -1,
		FloatOffsetPercent:            -1,
		FloatReference:                floatRefInline,
		TextCombineUpright:            "none",
		TextDecorationSkip:            "auto",
		TextDecorationSkipBox:         "none",
		TextDecorationSkipSelf:        "auto",
		TextDecorationSkipSpaces:      "start end",
		TextOrientation:               "mixed",
		UnicodeBidi:                   "normal",
		TextBoxTrim:                   cssDisplayNone,
		TextBoxEdgeOver:               "auto",
		TextBoxEdgeUnder:              "auto",
		LineFitEdge:                   lineFitEdgeLeading,
		TextAutospace:                 "no-autospace",
		WordSpaceTransform:            wordSpaceTransformNone,
		TextSpacing:                   contentNormal,
		TextSpacingTrim:               spaceAllKeyword,
		TextGroupAlign:                cssDisplayNone,
		TextFit:                       cssDisplayNone,
	}
}

// defaultTextStyle covers a text node without an element parent. Ordinary
// text nodes reuse their parent's style because text has no declarations of
// its own and the inline layout path only consumes inherited text properties.
var defaultTextStyle = initialStyle() //nolint:gochecknoglobals // immutable text default

// styleContext carries per-element resolution inputs.
type styleContext struct {
	ctx       context.Context //nolint:containedctx // resolver owns one bounded cancellation source.
	err       error
	work      uint32
	sheets    []*css.Stylesheet
	media     string
	viewportW float64 // containing-block width for % of margins/padding/width
	viewportH float64 // for % of height
	// properties holds @property registrations from sheets for custom-property
	// initial values and inheritance.
	properties map[string]css.PropertyRule
	// state carries the focused, hovered, and pressed ids for stateful
	// pseudo-classes.
	state css.MatchState
	// remBase is the used font-size of the root element for rem units (pt).
	// 0 means the CSS initial medium size (16px → 12pt).
	remBase float64
	// printLinkUnderline is the opt-in --print-link-underline operator policy.
	printLinkUnderline bool
	// containers maps size-query containers (inline-size|size) to their used
	// content-box inline size. nil means first pass: skip @container rules.
	containers map[*html.Node]sizeContainer
	// ruleHits is reused between sequential cascade lookups. A lookup consumes
	// the returned slice before the next element is resolved.
	ruleHits []ruleHit
	// Cascade maps are reused between sequential element lookups. Their values
	// are consumed before the next element is resolved.
	cascadeWins  map[string]cascadeWin
	cascadeProps map[string]string
	// memo caches element resolutions for repeated declaration shapes. It is
	// pass-local: every resolution pass builds a fresh styleContext, and
	// container re-cascade passes do not use it.
	memo styleResolutionMemo
}

// pollContext checks cancellation at bounded work intervals. Style matching is
// intentionally hot, so the interval avoids a context lookup for every CSS
// declaration while keeping cancellation latency proportional to a small
// amount of cascade work rather than the complete document.
func (ctx *styleContext) pollContext() bool {
	if ctx == nil || ctx.err != nil || ctx.ctx == nil {
		return ctx != nil && ctx.err != nil
	}

	ctx.work++
	if ctx.work&63 != 0 {
		return false
	}

	if err := ctx.ctx.Err(); err != nil {
		ctx.err = err

		return true
	}

	return false
}

// sizeContainer is one element that establishes a size query container.
type sizeContainer struct {
	inlineSize float64 // content-box inline size in pt
	blockSize  float64 // content-box block size in pt; negative = unknown
	fontSize   float64 // used font-size (em base for query lengths)
	names      string  // space-separated container-name values
}

// sameSizeContainerState reports whether a second container measurement is
// equivalent to the previous one. Container queries can use em lengths, so a
// changed used font-size is just as significant as a changed inline size or
// name. Keeping this comparison here gives the convergence loop one policy
// for deciding whether a second style pass is required.
func sameSizeContainerState(a, b sizeContainer) bool {
	return nearlyEqual(a.inlineSize, b.inlineSize) &&
		nearlyEqual(a.blockSize, b.blockSize) &&
		nearlyEqual(a.fontSize, b.fontSize) &&
		a.names == b.names
}

func nearlyEqual(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9
}

// resolveStylesWith is the single cascade entry: Options + optional size
// containers for @container rules (nil = first pass, skip container queries).
// Values are heap-backed once; the engine reuses these pointers (no second copy).
func resolveStylesWith(
	root *html.Node, opts Options, containers map[*html.Node]sizeContainer,
) map[*html.Node]*ResolvedStyle {
	styles, _ := resolveStylesWithContext(context.Background(), root, opts, containers)

	return styles
}

func resolveStylesWithContext(
	ctx context.Context, root *html.Node, opts Options, containers map[*html.Node]sizeContainer,
) (map[*html.Node]*ResolvedStyle, error) {
	return resolveStylesCtx(root, &styleContext{ //nolint:exhaustruct // intentional zero fields
		ctx:                ctx,
		sheets:             opts.Sheets,
		properties:         registeredProperties(opts.Sheets),
		media:              opts.Media,
		viewportW:          opts.Width,
		viewportH:          opts.Height,
		printLinkUnderline: opts.PrintLinkUnderline,
		containers:         containers,
		state:              opts.State,
	})
}

// resolveStyles walks the tree top-down (test helper; no operator policies).
// @container rules are ignored on this first pass (no used sizes yet).
func resolveStyles(
	root *html.Node, sheets []*css.Stylesheet, media string, viewportW, viewportH float64,
) map[*html.Node]*ResolvedStyle {
	return resolveStylesWith(root, Options{ //nolint:exhaustruct // intentional zero fields
		Sheets: sheets, Media: media, Width: viewportW, Height: viewportH,
	}, nil)
}

// resolveStylesWithContainers is the second style pass: @container rules are
// applied when their query matches the nearest eligible ancestor in containers.
// Test helper; media/viewport always come from the caller's fixture.
func resolveStylesWithContainers(
	root *html.Node,
	sheets []*css.Stylesheet,
	media string, //nolint:unparam // test helper: media fixed per call site
	viewportW, viewportH float64, //nolint:unparam // test helper: viewport fixed per call site
	containers map[*html.Node]sizeContainer,
) map[*html.Node]*ResolvedStyle {
	return resolveStylesWith(root, Options{ //nolint:exhaustruct // intentional zero fields
		Sheets: sheets, Media: media, Width: viewportW, Height: viewportH,
	}, containers)
}

func resolveStylesCtx(root *html.Node, ctx *styleContext) (map[*html.Node]*ResolvedStyle, error) {
	nodeCount, err := countStyleNodesContext(ctx.ctx, root)
	if err != nil {
		return nil, err
	}

	out := make(map[*html.Node]*ResolvedStyle, nodeCount)
	store := styleStore{} //nolint:exhaustruct // intentional zero-value store

	var walk func(n *html.Node, parent *ResolvedStyle)
	walk = func(node *html.Node, parent *ResolvedStyle) {
		if ctx.pollContext() {
			return
		}

		var sty *ResolvedStyle

		switch node.Type {
		case html.ElementNode:
			sty = resolveElementStyleMemo(node, ctx, parent, &store)
		case html.TextNode:
			sty = parent
			if sty == nil {
				sty = &defaultTextStyle
			}
		case html.CommentNode, html.DoctypeNode:
			// No style resolution; store a shared zero so map lookups stay non-nil.
			sty = &zeroResolvedStyle
		}

		out[node] = sty

		// Text nodes have no declarations of their own. Pointing them at the
		// already-resolved parent avoids allocating another full style copy per
		// text-bearing element while preserving inherited text properties.
		for _, child := range node.Children {
			if child.Type == html.TextNode {
				out[child] = sty

				continue
			}

			walk(child, sty)
		}
	}
	walk(root, nil)

	if ctx.err != nil {
		return nil, ctx.err
	}

	return out, nil
}

// countStyleNodes counts the nodes needed for the result map. ResolvedStyle
// values are allocated lazily by styleStore, so an element count is no longer
// needed to reserve one full style record per element.
//
//nolint:wsl // nil-root and recursive walk checks are explicit traversal gates.
func countStyleNodesContext(ctx context.Context, root *html.Node) (int, error) {
	nodeCount := 0
	visited := 0

	var walk func(*html.Node) error
	walk = func(node *html.Node) error {
		visited++
		if visited&63 == 0 && ctx != nil {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("layout: style node count: %w", err)
			}
		}

		nodeCount++

		for _, child := range node.Children {
			if child.Type == html.TextNode {
				nodeCount++

				continue
			}

			if err := walk(child); err != nil {
				return err
			}
		}

		return nil
	}

	if root == nil {
		return 0, nil
	}
	if err := walk(root); err != nil {
		return 0, err
	}

	return nodeCount, nil
}

// styleStoreChunkSize keeps resolved styles in small stable backing arrays. A
// chunk's capacity is never exceeded, so pointers returned from append stay
// valid even when later chunks are appended.
const styleStoreChunkSize = 64

// styleStore owns resolved styles for one resolution pass. It deliberately
// does not cross Layout calls or @container re-cascade passes.
//
// Stored styles are immutable after insertion. append interns an exact
// duplicate (styleInternFingerprint bucket plus styleInternEqual verification)
// instead of storing another copy, so repeated table cells and inherited text
// styles share one ~3.4 KiB record. The fingerprint is only a bucket key; the
// equality check is the sharing decision.
type styleStore struct {
	candidate ResolvedStyle
	chunks    [][]ResolvedStyle
	// intern maps a candidate fingerprint to stored records. Buckets stay
	// small because most documents repeat a few dozen distinct styles.
	intern map[uint64][]*ResolvedStyle
}

func (s *styleStore) append(style ResolvedStyle) *ResolvedStyle {
	fingerprint := styleInternFingerprint(&style)

	for _, stored := range s.intern[fingerprint] {
		if styleInternEqual(stored, &style) {
			return stored
		}
	}

	if len(s.chunks) == 0 || len(s.chunks[len(s.chunks)-1]) == styleStoreChunkSize {
		s.chunks = append(s.chunks, make([]ResolvedStyle, 0, styleStoreChunkSize))
	}

	chunk := len(s.chunks) - 1
	s.chunks[chunk] = append(s.chunks[chunk], style)
	stored := &s.chunks[chunk][len(s.chunks[chunk])-1]

	if s.intern == nil {
		s.intern = make(map[uint64][]*ResolvedStyle)
	}

	s.intern[fingerprint] = append(s.intern[fingerprint], stored)

	return stored
}

// zeroResolvedStyle is the empty style for comment/doctype nodes (shared).
var zeroResolvedStyle ResolvedStyle //nolint:gochecknoglobals // immutable zero sentinel

// applyRawToUsed turns a cascade raw map into a used ResolvedStyle. Element
// and pseudo-element resolution share this sequence so neither path can skip
// custom-property inheritance or var() substitution: inheritProps copies
// inherited properties, mergeCustomProps folds in the node's custom
// properties, resolveRawVars substitutes var() references, then the font,
// remaining, and unitless line-height passes run. node is nil for generated
// content (no html rem-base update).
//
//nolint:wsl // the raw-to-used sequence mirrors CSS inheritance order.
func applyRawToUsed(
	node *html.Node, ctx *styleContext, parent *ResolvedStyle, sty *ResolvedStyle, raw map[string]string,
) {
	*sty = initialStyle()

	var parentProps map[string]string

	if parent != nil {
		if raw[allProperty] == resetInherit {
			applyAllInherit(sty, parent)
		} else if raw[allProperty] == resetInitial {
			sty.Direction = parent.Direction
		} else {
			inheritProps(sty, parent, raw)
		}

		parentProps = parent.CustomProps
	}

	var registered map[string]css.PropertyRule
	if ctx != nil {
		registered = ctx.properties
	}

	sty.CustomProps = mergeCustomProps(parentProps, raw, registered)
	raw = resolveRawVars(raw, sty.CustomProps)

	parentSize := sty.FontSize
	if parent != nil {
		parentSize = parent.FontSize
	}

	applyFontProps(sty, raw, parentSize, ctx)

	if node != nil && node.Name == "html" && sty.FontSize > 0 && ctx != nil {
		ctx.remBase = sty.FontSize
	}

	applyRestProps(sty, raw, ctx, parent)
	if raw[allProperty] != resetInitial {
		inheritUnitlessLineHeight(sty, parent, raw)
	}

	applyZoomScaled(sty, raw, effectiveZoom(parent), ownZoom(parent))
	applyFieldSizing(sty, parent, raw)

	// Used border width is zero when the side style is none, hidden
	// or unset, even if a width was authored (CSS 2.1 used-value rule).
	for _, side := range []*border{
		&sty.BorderTop, &sty.BorderRight, &sty.BorderBottom, &sty.BorderLeft,
	} {
		if side.Style == "" || side.Style == cssDisplayNone || side.Style == overflowHidden {
			side.Width = 0
			side.PaintWidth = 0
		}
	}

	// FontFamily is final here (inherited, or parsed by applyFontProps /
	// parseFontShorthand); fingerprint it once so inline text measurement
	// does not re-hash the family list per run.
	sty.famHash = hashFontFamily(sty.FontFamily)
}

// resolveElementStyle cascades one element: the shared raw-to-used sequence
// plus the operator and blockify policies.
func resolveElementStyle(
	node *html.Node, ctx *styleContext, parent, sty *ResolvedStyle,
) {
	resolveElementStyleWithHits(node, ctx, parent, sty, matchedElementHits(ctx, node))
}

// matchedElementHits returns the author-rule matches for node. Split out so
// the memo path can build its key from the same list the cascade consumed.
func matchedElementHits(ctx *styleContext, node *html.Node) []ruleHit {
	if ctx == nil {
		return nil
	}

	return ctx.matchedRules(node, "")
}

// resolveElementStyleWithHits is resolveElementStyle with the matched rules
// already computed.
func resolveElementStyleWithHits(
	node *html.Node, ctx *styleContext, parent, sty *ResolvedStyle, hits []ruleHit,
) {
	raw := cascadeRaw(ctx, node, hits)
	applyRawToUsed(node, ctx, parent, sty, raw)

	// Opt-in operator policy (--print-link-underline): underline
	// anchors with href after the cascade. Default off so author CSS
	// (including text-decoration: inherit from the parent) wins otherwise.
	if ctx != nil && ctx.printLinkUnderline && node.Name == "a" && strings.TrimSpace(node.Attribute("href")) != "" {
		sty.TextDecoration = cssTextDecorationUnderline
	}
	// CSS2.1 §9.7: float ≠ none blockifies table-internal / inline
	// displays before layout (table/flex/grid stay). Floated <table>
	// keeps display:table so fixture-29 wrapper packing still works.
	if sty.Float != cssDisplayNone {
		sty.Display = blockifyDisplayForFloat(sty.Display)
	}
}

// hasExplicitLineHeight reports whether a declaration sets line-height either
// directly or through a font shorthand containing a slash value.
func hasExplicitLineHeight(raw map[string]string) bool {
	if _, ok := raw["line-height"]; ok {
		return true
	}

	font, ok := raw["font"]

	return ok && strings.Contains(font, "/")
}

func inheritUnitlessLineHeight(sty, parent *ResolvedStyle, raw map[string]string) {
	if parent == nil || hasExplicitLineHeight(raw) || parent.LineHeightUnitless <= 0 {
		return
	}

	sty.LineHeightUnitless = parent.LineHeightUnitless
	sty.LineHeight = sty.FontSize * sty.LineHeightUnitless
}
