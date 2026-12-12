package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// isPositionedValue reports every position keyword except static. Relative,
// absolute, fixed and sticky boxes all paint above in-flow content and are
// the boxes z-index applies to (CSS Positioned Layout, painting order).
func isPositionedValue(position string) bool {
	return position != "" && position != positionStatic
}

// enterPositioned stamps ops built under a positioned element. Each positioned
// element gets its own sequence number in document order, so overlapping
// positioned siblings paint one after the other, background then content.
func (e *engine) enterPositioned(position string) {
	if !isPositionedValue(position) {
		return
	}

	e.positioned = true
	e.posSeqNext++
	e.posSeq = e.posSeqNext
}

// zIndexApplies reports whether the element's z-index takes effect. CSS only
// honors z-index on positioned boxes and on flex or grid items; on any other
// box the declaration is stored but ignored. The returned style has the
// z-index cleared when it does not apply.
func (e *engine) zIndexApplies(node *html.Node, sty ResolvedStyle) ResolvedStyle {
	if !sty.ZIndexSet || isPositionedValue(sty.Position) {
		return sty
	}

	if node != nil && node.Parent != nil {
		parent := e.stylePtr(node.Parent)
		if parent != nil && isFlexOrGridDisplay(parent.Display) {
			return sty
		}
	}

	sty.ZIndexSet = false
	sty.ZIndex = 0

	return sty
}

// relativeInsetDelta returns the paint offset for a position:relative box:
// left over right and top over bottom, with percentages resolved against
// the containing block. Block-level relatives apply it in applyRelativeOffset
// (flex.go) from finishBuiltBox. Inline-level boxes never reach that path:
// a span flattens into inline items and an inline image or inline-block is
// relocated onto its line by emitInlineText, emitInlineImage and
// emitInlineBlock, each of which recomputes the box position from the line
// cursor and so cancels or never sees the offset.
//
// Integrator wiring (shared patch, exact): stamp this delta on the inline
// item at collect time, where the containing width is known, and add it at
// emit time without moving the line cursor.
//   - inline.go: add relDX, relDY float64 to inlineItem.
//   - inline_collect.go collectInlineSpan: after collecting children, if
//     sty.Position is relative, add relativeInsetDelta(sty, e.inlineCBW,
//     e.containingBlockHeight()) to relDX/relDY of every new item. Do the
//     same in collectImageItem and collectInlineBlockItem for the single
//     item they append (nested spans accumulate with +=).
//   - inline_collect.go inlineChromeApplies: drop the Position != static
//     condition on the parent, or a relative span keeps no background or
//     border chrome at all. Absolute inline spans flatten here too, so
//     judge that case when applying.
//   - inline_paint.go emitInlineText: paint chrome and runs at
//     leftX+item.relDX and baseline+item.relDY; advance the cursor from
//     the unshifted leftX as today.
//   - inline_image.go emitInlineImage: paint borders and bitmap at the
//     shifted leftX/top; keep the cursor advance from the unshifted leftX.
//   - inline_paint.go emitInlineBlock: add item.relDX/relDY to dx/dy.
//     finishBuiltBox already shifted the throwaway build by the same
//     delta, and dx cancels it today; adding the delta back restores the
//     relative offset on the line.
func (e *engine) relativeInsetDelta(sty ResolvedStyle, cbW, cbH float64) (float64, float64) {
	if sty.Position != positionRelative {
		return 0, 0
	}

	resolved := e.resolveInsetPercents(sty, cbW, cbH)
	deltaX, deltaY := 0.0, 0.0

	if !resolved.LeftAuto {
		deltaX = e.scalePt(resolved.Left)
	} else if !resolved.RightAuto {
		deltaX = -e.scalePt(resolved.Right)
	}

	if !resolved.TopAuto {
		deltaY = e.scalePt(resolved.Top)
	} else if !resolved.BottomAuto {
		deltaY = -e.scalePt(resolved.Bottom)
	}

	return deltaX, deltaY
}

// absFrame is the containing block an absolute descendant resolves against:
// the padding box of the nearest positioned ancestor, as page coordinates.
type absFrame struct {
	x, width, y float64
	height      float64 // padding box height when a plain length set it, else 0
}

// absContainingBlock picks the containing block for the absolute and fixed
// children of one box. A positioned, transformed or contained box is its own
// block (padding box). Any other box passes the nearest ancestor's block on,
// and with no such ancestor the initial containing block at the page origin
// applies. ownHeight reports whether the box is the containing block, which is
// the only case where its used height is known when the children are placed.
// release must run when the box's flow ends.
func (e *engine) absContainingBlock(
	sty ResolvedStyle, contentX, contentW, originY float64,
) (float64, float64, float64, bool, func()) {
	cbX, cbW, cbY := e.flowAbsCB(sty, contentX, contentW, originY)

	if sty.HasTransform || containsLayout(sty) || containsPaint(sty) || isPositionedValue(sty.Position) {
		e.absFrames = append(e.absFrames, absFrame{x: cbX, width: cbW, y: cbY, height: e.specifiedPaddingBoxHeight(sty)})

		return cbX, cbW, cbY, true, func() { e.absFrames = e.absFrames[:len(e.absFrames)-1] }
	}

	if n := len(e.absFrames); n > 0 {
		top := e.absFrames[n-1]

		return top.x, top.width, top.y, false, func() {}
	}

	icbW := e.opts.Width
	if icbW <= 0 {
		icbW = contentW
	}

	return 0, icbW, 0, false, func() {}
}

// opZIndex narrows a z-index to the packed Op field. Values beyond 32 bits
// clamp, which keeps their order against every realistic z-index.
func opZIndex(zIndex int) int32 {
	const limit = 1<<31 - 1
	if zIndex > limit {
		return limit
	}

	if zIndex < -limit {
		return -limit
	}

	return int32(zIndex)
}

// opSeq narrows a positioned sequence number to the packed Op field.
func opSeq(seq int) int32 {
	return opZIndex(seq)
}

// isOutOfFlowPosition reports absolute and fixed boxes. Their used display is
// blockified, so an inline replaced element is painted where it is placed
// instead of being deferred to a line box.
func isOutOfFlowPosition(position string) bool {
	return position == positionAbsolute || position == positionFixed
}

// buildReplacedBox builds the replaced elements that paint themselves
// (img, inline svg, hr). It returns nil for every other element.
func (e *engine) buildReplacedBox(node *html.Node, sty ResolvedStyle, availW, posX, posY float64) *box {
	switch node.Name {
	case cssTagImg:
		return e.buildImage(node, sty, posX, posY, true)
	case cssTagSVG:
		return e.buildInlineSVG(node, sty, posX, posY, true)
	case "hr":
		return e.buildHR(node, sty, availW, posX, posY)
	case "iframe":
		return e.buildIframeBox(node, sty, availW, posX, posY)
	}

	return nil
}

// absStaticPos is where an absolute or fixed box would sit in normal flow.
// An axis whose offsets are both auto uses it (CSS static position).
type absStaticPos struct {
	x, y float64
}

func (e *engine) recordAbsStatic(node *html.Node, x, y float64) {
	if e.absStatic == nil {
		e.absStatic = make(map[*html.Node]absStaticPos)
	}

	e.absStatic[node] = absStaticPos{x: x, y: y}
}

// stretchAbsHeight gives an absolute box with a definite top, a definite
// bottom and an auto height the span between them, measured in the
// containing block (CSS 2.1 section 10.6.4). cbHeight is 0 when the block's
// height is not known yet, which leaves the height alone.
func (e *engine) stretchAbsHeight(node *html.Node, sty ResolvedStyle, cbHeight float64) ResolvedStyle {
	if !e.canStretchAbsHeight(node, sty, cbHeight) {
		return sty
	}

	span := cbHeight - e.scalePt(sty.Top) - e.scalePt(sty.Bottom)
	if sty.BoxSizing != borderBox {
		span -= sty.verticalChrome(e)
	}

	if span < 0 {
		span = 0
	}

	sty.Height = span / e.scale

	return sty
}

// canStretchAbsHeight reports whether the box has two definite vertical
// offsets, an auto height, and a known containing block height. Replaced
// elements keep their intrinsic height.
func (e *engine) canStretchAbsHeight(node *html.Node, sty ResolvedStyle, cbHeight float64) bool {
	if cbHeight <= 0 || e.scale <= 0 || node.Name == cssTagImg || node.Name == cssTagSVG {
		return false
	}

	return !sty.TopAuto && !sty.BottomAuto && sty.Height < 0 && sty.HeightPercent < 0
}

// absPlacement returns the top-left corner of an absolute or fixed box.
// Definite offsets win, left over right (right over left in rtl) and top over
// bottom. An axis whose offsets are both auto uses the static position.
func (e *engine) absPlacement(
	node *html.Node, sty ResolvedStyle, boxNode *box, cbX, cbY, cbW float64, viewportFixed bool,
) (float64, float64) {
	absX := cbX

	switch {
	case !sty.LeftAuto && !(sty.Direction == cssDirectionRTL && !sty.RightAuto):
		absX = cbX + e.scalePt(sty.Left)
	case !sty.RightAuto:
		absX = cbX + cbW - boxNode.w - e.scalePt(sty.Right)
	default:
		if static, ok := e.absStatic[node]; ok {
			absX = static.x
		}
	}

	absY := e.resolveAbsY(sty, boxNode, cbY, viewportFixed, e.outOfFlowCBHeight(node, viewportFixed))

	if static, ok := e.absStatic[node]; ok && sty.TopAuto && sty.BottomAuto {
		absY = static.y
	}

	return absX, absY
}

// anchorMaxFallbacks bounds position-try-fallbacks entries considered for
// one target. Entries past the cap are ignored at use time; the cascade
// parser also rejects a longer list so a malformed authoring keeps the
// earlier winner instead of silently truncating.
const anchorMaxFallbacks = 8

const (
	anchorAreaSpanAll             = "span-all"
	anchorAreaSpanBottom          = "span-bottom"
	anchorAreaYStart              = "y-start"
	anchorAreaSpanSelfYStart      = "span-self-y-start"
	anchorAreaSpanBlockStart      = "span-block-start"
	anchorAreaSpanSelfBlockStart  = "span-self-block-start"
	anchorAreaSpanRight           = "span-right"
	anchorAreaXEnd                = "x-end"
	anchorAreaSelfXEnd            = "self-x-end"
	anchorAreaSpanInlineStart     = "span-inline-start"
	anchorAreaSelfInlineStart     = "self-inline-start"
	anchorAreaSpanStart           = "span-start"
	anchorAreaSelfEnd             = "self-end"
	anchorTacticFlipY             = "flip-y"
	anchorTrySizeMostWidth        = "most-width"
	anchorPairTokenCount          = 2
	anchorIdentNonASCIIByteMin    = 0x80
	anchorAreaSpanTop             = "span-top"
	anchorAreaSpanYStart          = "span-y-start"
	anchorAreaSelfYEnd            = "self-y-end"
	anchorAreaSpanBlockEnd        = "span-block-end"
	anchorAreaSpanSelfBlockEnd    = "span-self-block-end"
	anchorAreaSpanLeft            = "span-left"
	anchorAreaSpanXStart          = "span-x-start"
	anchorAreaSpanSelfXEnd        = "span-self-x-end"
	anchorAreaSpanInlineEnd       = "span-inline-end"
	anchorAreaSpanSelfInlineStart = "span-self-inline-start"
	anchorAreaSpanEnd             = "span-end"
	anchorAreaSpanSelfStart       = "span-self-start"
	anchorTacticFlipBlock         = "flip-block"
	anchorTrySizeMostInlineSize   = "most-inline-size"
	anchorAreaYEnd                = "y-end"
	anchorAreaSpanSelfYEnd        = "span-self-y-end"
	anchorAreaSelfBlockEnd        = "self-block-end"
	anchorAreaSpanXEnd            = "span-x-end"
	anchorAreaSpanSelfXStart      = "span-self-x-start"
	anchorAreaSelfInlineEnd       = "self-inline-end"
	anchorAreaSpanSelfEnd         = "span-self-end"
	anchorTacticFlipX             = "flip-x"
	anchorAreaSpanYEnd            = "span-y-end"
	anchorAreaSpanSelfInlineEnd   = "span-self-inline-end"
	anchorTacticFlipStart         = "flip-start"
	anchorTacticFlipInline        = "flip-inline"
)

// validAnchorCascadeValue is the cascade gate for the eight anchor
// properties. A malformed later declaration is dropped here so the earlier
// valid value keeps winning. CSS-wide keywords and var() pass through; the
// handler re-parses and keeps the previous value on failure.
func validAnchorCascadeValue(prop, value string) bool {
	trimmed := strings.TrimSpace(value)

	if isCSSWideKeyword(trimmed) || containsVarFunc(value) {
		return true
	}

	if matched, valid := validAnchorCascadePrimary(prop, value); matched {
		return valid
	}

	if matched, valid := validAnchorCascadeSecondary(prop, value); matched {
		return valid
	}

	return false
}

func validAnchorCascadePrimary(prop, value string) (bool, bool) {
	switch prop {
	case anchorNameProperty:
		_, ok := parseAnchorNameListValue(value)

		return true, ok
	case anchorScopeProperty:
		_, ok := parseAnchorScopeValue(value)

		return true, ok
	case positionAnchorProperty:
		_, ok := parsePositionAnchorValue(value)

		return true, ok
	case positionAreaProperty:
		_, ok := parsePositionAreaValue(value)

		return true, ok
	default:
		return false, false
	}
}

func validAnchorCascadeSecondary(prop, value string) (bool, bool) {
	switch prop {
	case positionTryFallbacksProperty:
		_, ok := parseTryFallbacksValue(value)

		return true, ok
	case positionTryOrderProperty:
		_, ok := parseTryOrderValue(value)

		return true, ok
	case positionTryProperty:
		_, _, ok := expandPositionTryValue(value)

		return true, ok
	case positionVisibilityProperty:
		_, ok := parseAnchorVisibilityValue(value)

		return true, ok
	default:
		return false, false
	}
}

// applyAnchorProps owns the eight anchor longhands (anchor-name,
// anchor-scope, position-anchor, position-area, position-try-fallbacks,
// position-try-order, position-visibility) plus the position-try shorthand.
// It matches styleGroupFn so the integrator registers it in styleGroups.
// Storage is plain strings on ResolvedStyle (see the proposed style.go
// fields): dashed-ident lists are comma-joined, areas and tactics keep
// their normalized keyword spelling, and the empty string is the initial
// value for every property. Invalid values keep the previous used value.
func applyAnchorProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext,
	parent *ResolvedStyle, hasParent bool,
) bool {
	trimmed := strings.TrimSpace(value)

	// Only claim wide keywords for the anchor properties owned below.
	// Claiming every property here starved later groups of their wide
	// values (for example color-interpolation-filters:initial never
	// reached the SVG paint arm).
	if isCSSWideKeyword(trimmed) && anchorWideApplies(prop) {
		applyAnchorWideValue(style, prop, strings.ToLower(trimmed), parent, hasParent)

		return true
	}

	if applyAnchorPropsPrimary(style, prop, value) {
		return true
	}

	if applyAnchorPropsSecondary(style, prop, value) {
		return true
	}

	return false
}

func anchorWideApplies(prop string) bool {
	switch prop {
	case anchorNameProperty, anchorScopeProperty, positionAnchorProperty, positionAreaProperty,
		positionTryFallbacksProperty, positionTryOrderProperty, positionVisibilityProperty, positionTryProperty:
		return true
	default:
		return false
	}
}

func applyParsedAnchorString(
	style *ResolvedStyle,
	value string,
	parseAnchorValue func(string) (string, bool),
	assignAnchorValue func(*ResolvedStyle, string),
) bool {
	parsed, ok := parseAnchorValue(value)

	if ok {
		assignAnchorValue(style, parsed)
	}

	return true
}

func applyAnchorPropsPrimary(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case anchorNameProperty:
		return applyParsedAnchorString(
			style, value, parseAnchorNameListValue,
			func(target *ResolvedStyle, parsed string) { target.AnchorName = parsed },
		)
	case anchorScopeProperty:
		return applyParsedAnchorString(
			style, value, parseAnchorScopeValue,
			func(target *ResolvedStyle, parsed string) { target.AnchorScope = parsed },
		)
	case positionAnchorProperty:
		return applyParsedAnchorString(
			style, value, parsePositionAnchorValue,
			func(target *ResolvedStyle, parsed string) { target.PositionAnchor = parsed },
		)
	case positionAreaProperty:
		return applyParsedAnchorString(
			style, value, parsePositionAreaValue,
			func(target *ResolvedStyle, parsed string) { target.PositionArea = parsed },
		)
	default:
		return false
	}
}

func applyAnchorPropsSecondary(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case positionTryFallbacksProperty:
		return applyParsedAnchorString(
			style, value, parseTryFallbacksValue,
			func(target *ResolvedStyle, parsed string) { target.PositionTryFallbacks = parsed },
		)
	case positionTryOrderProperty:
		return applyParsedAnchorString(
			style, value, parseTryOrderValue,
			func(target *ResolvedStyle, parsed string) { target.PositionTryOrder = parsed },
		)
	case positionVisibilityProperty:
		return applyParsedAnchorString(
			style, value, parseAnchorVisibilityValue,
			func(target *ResolvedStyle, parsed string) { target.PositionVisibility = parsed },
		)
	case positionTryProperty:
		return applyPositionTryAnchorValue(style, value)
	default:
		return false
	}
}

func applyPositionTryAnchorValue(style *ResolvedStyle, value string) bool {
	order, fallbacks, ok := expandPositionTryValue(value)

	if ok {
		style.PositionTryOrder = order
		style.PositionTryFallbacks = fallbacks
	}

	return true
}

// applyAnchorWideValue resolves a CSS-wide keyword for one anchor
// property. inherit copies the parent used string (strings share storage,
// no copy allocation); initial, unset, revert and revert-layer reset to
// the empty initial value.
func applyAnchorWideValue(style *ResolvedStyle, prop, keyword string, parent *ResolvedStyle, hasParent bool) {
	if prop == positionTryProperty {
		applyAnchorWideValue(style, positionTryOrderProperty, keyword, parent, hasParent)
		applyAnchorWideValue(style, positionTryFallbacksProperty, keyword, parent, hasParent)

		return
	}

	field := anchorStyleField(style, prop)

	if field == nil {
		return
	}

	*field = anchorWideParentString(parent, prop, keyword, hasParent)
}

func anchorStyleField(style *ResolvedStyle, prop string) *string {
	switch prop {
	case anchorNameProperty:
		return &style.AnchorName
	case anchorScopeProperty:
		return &style.AnchorScope
	case positionAnchorProperty:
		return &style.PositionAnchor
	case positionAreaProperty:
		return &style.PositionArea
	case positionTryFallbacksProperty:
		return &style.PositionTryFallbacks
	case positionTryOrderProperty:
		return &style.PositionTryOrder
	case positionVisibilityProperty:
		return &style.PositionVisibility
	default:
		return nil
	}
}

func anchorWideParentString(parent *ResolvedStyle, prop, keyword string, hasParent bool) string {
	if keyword == inheritKeyword && hasParent && parent != nil {
		if parentField := anchorStyleField(parent, prop); parentField != nil {
			return *parentField
		}
	}

	return ""
}

// isAnchorDashedIdent reports whether s is a dashed-ident (--name): two
// hyphens plus at least one ident character, no leading digit after the
// hyphens. Case is preserved; anchor names compare case-sensitively.
func isAnchorDashedIdent(ident string) bool {
	if len(ident) < 3 || ident[0] != '-' || ident[1] != '-' {
		return false
	}

	if ident[2] >= '0' && ident[2] <= '9' {
		return false
	}

	for idx := 2; idx < len(ident); idx++ {
		if !isAnchorIdentByte(ident[idx]) {
			return false
		}
	}

	return true
}

func isAnchorIdentByte(charByte byte) bool {
	return (charByte >= 'a' && charByte <= 'z') ||
		(charByte >= 'A' && charByte <= 'Z') ||
		(charByte >= '0' && charByte <= '9') ||
		charByte == '_' || charByte == '-' ||
		charByte >= anchorIdentNonASCIIByteMin
}

// parseAnchorNameListValue validates anchor-name: none or a comma list of
// dashed-idents. It returns the comma-joined storage form; none maps to
// the empty initial value.
func parseAnchorNameListValue(value string) (string, bool) {
	if strings.EqualFold(strings.TrimSpace(value), "none") {
		return "", true
	}

	entries := strings.Split(value, ",")
	if len(entries) > anchorMaxFallbacks {
		return "", false
	}

	names := make([]string, 0, len(entries))

	for _, entry := range entries {
		fields := strings.Fields(strings.TrimSpace(entry))
		if len(fields) != 1 || !isAnchorDashedIdent(fields[0]) {
			return "", false
		}

		names = append(names, fields[0])
	}

	if len(names) == 0 {
		return "", false
	}

	return strings.Join(names, ","), true
}

// parseAnchorScopeValue validates anchor-scope: none, all, or a comma list
// of dashed-idents. Storage is "all" or the comma-joined names; none
// maps to the empty initial value.
func parseAnchorScopeValue(value string) (string, bool) {
	norm := normalizeCSSValue(value)

	if norm == "none" {
		return "", true
	}

	if norm == "all" {
		return "all", true
	}

	return parseAnchorNameListValue(value)
}

// parsePositionAnchorValue validates position-anchor: auto or one
// dashed-ident. Other keywords (normal, none, match-parent) are rejected
// so the cascade keeps the previous value, matching the upstream handler.
func parsePositionAnchorValue(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)

	if strings.EqualFold(trimmed, "auto") {
		return "auto", true
	}

	if isAnchorDashedIdent(trimmed) {
		return trimmed, true
	}

	return "", false
}

// parsePositionAreaValue validates position-area: none or one to two
// area keywords. Storage is "none" or the normalized keyword spelling.
func parsePositionAreaValue(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)

	if strings.EqualFold(trimmed, "none") {
		return "none", true
	}

	if !validAnchorAreaTokens(value) {
		return "", false
	}

	return normalizeCSSValue(value), true
}

// validAnchorAreaTokens reports whether every whitespace-separated token
// is a position-area keyword and there are one or two of them.
func validAnchorAreaTokens(value string) bool {
	fields := strings.Fields(normalizeCSSValue(value))
	if len(fields) < 1 || len(fields) > 2 {
		return false
	}

	for _, tok := range fields {
		if !isAnchorAreaToken(tok) {
			return false
		}
	}

	return true
}

func isAnchorAreaToken(tok string) bool {
	return tok == "center" || tok == anchorAreaSpanAll ||
		isAnchorVerticalToken(tok) || isAnchorHorizontalToken(tok) || isAnchorAmbiguousToken(tok)
}

func isAnchorVerticalToken(tok string) bool {
	switch tok {
	case "top", "bottom", anchorAreaSpanTop, anchorAreaSpanBottom,
		anchorAreaYStart, anchorAreaYEnd, anchorAreaSpanYStart, anchorAreaSpanYEnd,
		"self-y-start", anchorAreaSelfYEnd, anchorAreaSpanSelfYStart, anchorAreaSpanSelfYEnd,
		"block-start", "block-end", anchorAreaSpanBlockStart, anchorAreaSpanBlockEnd,
		"self-block-start", anchorAreaSelfBlockEnd, anchorAreaSpanSelfBlockStart, anchorAreaSpanSelfBlockEnd:
		return true
	default:
		return false
	}
}

func isAnchorHorizontalToken(tok string) bool {
	switch tok {
	case "left", "right", anchorAreaSpanLeft, anchorAreaSpanRight,
		"x-start", anchorAreaXEnd, anchorAreaSpanXStart, anchorAreaSpanXEnd,
		"self-x-start", anchorAreaSelfXEnd, anchorAreaSpanSelfXStart, anchorAreaSpanSelfXEnd,
		"inline-start", "inline-end", anchorAreaSpanInlineStart, anchorAreaSpanInlineEnd,
		anchorAreaSelfInlineStart, anchorAreaSelfInlineEnd, anchorAreaSpanSelfInlineStart, anchorAreaSpanSelfInlineEnd:
		return true
	default:
		return false
	}
}

func isAnchorAmbiguousToken(tok string) bool {
	switch tok {
	case "start", "end", anchorAreaSpanStart, anchorAreaSpanEnd,
		"self-start", anchorAreaSelfEnd, anchorAreaSpanSelfStart, anchorAreaSpanSelfEnd:
		return true
	default:
		return false
	}
}

func isAnchorTryTactic(tok string) bool {
	switch strings.ToLower(tok) {
	case anchorTacticFlipBlock, anchorTacticFlipInline, anchorTacticFlipStart, anchorTacticFlipX, anchorTacticFlipY:
		return true
	default:
		return false
	}
}

func isAnchorTrySize(tok string) bool {
	switch strings.ToLower(strings.TrimSpace(tok)) {
	case anchorTrySizeMostWidth, "most-height", "most-block-size", anchorTrySizeMostInlineSize:
		return true
	default:
		return false
	}
}

// parseTryFallbacksValue validates position-try-fallbacks: none or a
// bounded comma list of entries. Each entry is a pure position-area, a
// dashed-ident with optional try-tactics, or try-tactics alone. Storage
// keeps the comma-joined trimmed entries; none maps to empty.
func parseTryFallbacksValue(value string) (string, bool) {
	if strings.EqualFold(strings.TrimSpace(value), "none") {
		return "", true
	}

	entries := strings.Split(value, ",")
	if len(entries) < 1 || len(entries) > anchorMaxFallbacks {
		return "", false
	}

	out := make([]string, 0, len(entries))

	for _, entry := range entries {
		trimmed := strings.TrimSpace(entry)
		if !validAnchorFallbackEntry(trimmed) {
			return "", false
		}

		out = append(out, trimmed)
	}

	return strings.Join(out, ","), true
}

// validAnchorFallbackEntry validates one comma-separated fallback entry.
func validAnchorFallbackEntry(entry string) bool {
	if entry == "" {
		return false
	}

	if validAnchorAreaTokens(entry) {
		return true
	}

	fields := strings.Fields(entry)

	if len(fields) < 1 || len(fields) > 4 {
		return false
	}

	return validAnchorFallbackFields(fields)
}

func validAnchorFallbackFields(fields []string) bool {
	identSeen := false
	tactics := 0

	for _, tok := range fields {
		switch {
		case isAnchorDashedIdent(tok):
			if identSeen {
				return false
			}

			identSeen = true
		case isAnchorTryTactic(tok):
			tactics++
		default:
			return false
		}
	}

	return identSeen || tactics > 0
}

// parseTryOrderValue validates position-try-order: normal or a try-size.
func parseTryOrderValue(value string) (string, bool) {
	norm := normalizeCSSValue(value)

	if norm == "normal" || isAnchorTrySize(norm) {
		return norm, true
	}

	return "", false
}

// parseAnchorVisibilityValue validates position-visibility: always alone,
// or one to three distinct tokens from anchor-valid, anchor-visible and
// no-overflow.
func parseAnchorVisibilityValue(value string) (string, bool) {
	norm := normalizeCSSValue(value)

	if norm == "always" {
		return norm, true
	}

	fields := strings.Fields(norm)
	if len(fields) < 1 || len(fields) > 3 {
		return "", false
	}

	seen := ""

	for _, tok := range fields {
		switch tok {
		case "anchor-valid", "anchor-visible", "no-overflow":
		default:
			return "", false
		}

		if strings.Contains(seen, tok) {
			return "", false
		}

		seen += tok + " "
	}

	return norm, true
}

// expandPositionTryValue expands the position-try shorthand into order
// plus fallbacks storage. A leading order keyword followed by fallbacks
// sets both; a lone try-size sets order and clears fallbacks; anything
// else must be fallbacks-only with order reset to normal. ok=false keeps
// the previous longhand values.
func expandPositionTryValue(value string) (string, string, bool) {
	trimmed := strings.TrimSpace(value)

	if isCSSWideKeyword(trimmed) {
		return "", "", true
	}

	fields := strings.Fields(trimmed)

	if len(fields) > 1 {
		if order, ok := parseTryOrderValue(fields[0]); ok {
			rest := strings.TrimSpace(trimmed[len(fields[0]):])

			if fallbacks, ok := parseTryFallbacksValue(rest); ok {
				return order, fallbacks, true
			}

			return "", "", false
		}
	}

	if len(fields) == 1 {
		if order, ok := parseTryOrderValue(trimmed); ok {
			if _, isFallbacks := parseTryFallbacksValue(trimmed); !isFallbacks {
				return order, "", true
			}
		}
	}

	fallbacks, ok := parseTryFallbacksValue(trimmed)

	if !ok {
		return "", "", false
	}

	return "normal", fallbacks, true
}

// anchorNameListContains reports whether the comma-joined storage list
// holds name. The scan is index-based over the stored string and
// allocates nothing.
func anchorNameListContains(list, name string) bool {
	for start := 0; start < len(list); {
		end := strings.IndexByte(list[start:], ',')

		var segment string

		if end < 0 {
			segment = list[start:]
			start = len(list)
		} else {
			segment = list[start : start+end]
			start += end + 1
		}

		if strings.TrimSpace(segment) == name {
			return true
		}
	}

	return false
}

// anchorScopeCovers reports whether a stored anchor-scope value scopes
// the given anchor name: "all" covers everything, otherwise the name
// must appear in the comma-joined list.
func anchorScopeCovers(scope, name string) bool {
	if strings.EqualFold(strings.TrimSpace(scope), "all") {
		return true
	}

	return anchorNameListContains(scope, name)
}

// anchorVisibilityHas reports whether a stored position-visibility value
// contains one keyword token.
func anchorVisibilityHas(visibility, keyword string) bool {
	for _, tok := range strings.Fields(visibility) {
		if strings.EqualFold(tok, keyword) {
			return true
		}
	}

	return false
}

// anchorCandidate is one position-try option: the area it came from, the
// clamped top-left it would place the target at, and the region rect the
// placed box must fit inside to win.
type anchorCandidate struct {
	area   string
	isBase bool
	x, y   float64
	rx0    float64
	ry0    float64
	rx1    float64
	ry1    float64
}

// resolveAnchorPositions places absolute and fixed boxes that carry a
// position-area against their in-scope anchor box. It runs once after
// the box tree is built and before deferred chrome is spliced in, so
// anchors laid out anywhere in the document are visible and moved boxes
// carry their backgrounds and borders through shiftBoxOps. The build-time
// containing-block walk in absPlacement cannot do this job: at that point
// a sibling anchor's finished box is no longer reachable (the engine
// keeps no node-to-box registry, layout.go engine struct) and an anchor
// later in document order has not been built yet.
//
// Bounds: every target is placed at most once in this single walk, a box
// can never anchor to itself, fallback entries are capped at
// anchorMaxFallbacks, and placement never recurses into re-placement. A
// mutual anchor pair therefore terminates on pre-move geometry for the
// later box instead of oscillating. Cost: one tree walk per document
// (no allocation when no box carries anchor properties), plus one
// anchor-search walk per anchored target. No maps are built except on
// the rare hide path, where subtree membership is marked once.
func (e *engine) resolveAnchorPositions(root *box) {
	if e == nil || root == nil {
		return
	}

	hidden := e.resolveAnchorWalk(root, root, nil, nil)
	e.dropHiddenAnchorChrome(hidden)
}

func (e *engine) resolveAnchorWalk(currentBox, root, containingBlock *box, hidden []*box) []*box {
	if currentBox == nil {
		return hidden
	}

	if e.placeAnchorTarget(currentBox, root, containingBlock) {
		hidden = append(hidden, currentBox)
	}

	nextContainingBlock := containingBlock

	if currentBox.style != nil && isPositionedValue(currentBox.style.Position) {
		nextContainingBlock = currentBox
	}

	for _, child := range currentBox.children {
		hidden = e.resolveAnchorWalk(child, root, nextContainingBlock, hidden)
	}

	return hidden
}

func (e *engine) dropHiddenAnchorChrome(hidden []*box) {
	if len(hidden) == 0 {
		return
	}

	skip := make(map[*box]struct{})

	for _, hiddenBox := range hidden {
		for markedBox := range markBoxSubtree(hiddenBox) {
			skip[markedBox] = struct{}{}
		}
	}

	kept := make([]chromeEntry, 0, len(e.deferredChrome))

	for _, entry := range e.deferredChrome {
		if _, ok := skip[entry.b]; !ok {
			kept = append(kept, entry)
		}
	}

	e.deferredChrome = kept
}

// placeAnchorTarget moves one absolute or fixed target against its
// anchor. It reports true when the target was hidden (its ops were
// no-opped and its deferred chrome is dropped by the caller).
func (e *engine) placeAnchorTarget(target, root, containingBlock *box) bool {
	sty, eligible := anchorTargetStyle(e, target)

	if !eligible {
		return false
	}

	visibility := sty.PositionVisibility
	area := strings.TrimSpace(sty.PositionArea)

	if anchorAreaIsNone(area) && !anchorVisibilityRequiresAnchor(visibility) {
		return false
	}

	explicit := anchorExplicitName(sty)
	anchor := e.findAnchorForTarget(root, target, explicit)

	if anchor == nil {
		return hideAnchorTargetForMissing(e, target, explicit, visibility)
	}

	if anchorAreaIsNone(area) {
		return false
	}

	win, hidden := e.anchorWinningCandidate(sty, anchor, target, containingBlock, root)

	if hidden {
		hideAnchorTarget(e, target)

		return true
	}

	if win == nil {
		return false
	}

	// anchor-visible: record the pair now and hide after pagination,
	// when forced breaks, named pages and avoid snapping have settled
	// into final op positions (anchor_visible_pages.go). Placement
	// below is unchanged; the deferred pass only no-ops ops.
	e.recordAnchorVisibleIfNeeded(sty, target, anchor, visibility)

	deltaX := win.x - target.x
	deltaY := win.y - target.y

	if deltaX == 0 && deltaY == 0 {
		return false
	}

	target.x = win.x
	target.y = win.y
	e.shiftBoxOps(target, deltaX, deltaY)

	return false
}

func anchorTargetStyle(engine *engine, target *box) (*ResolvedStyle, bool) {
	if engine == nil || target == nil || target.style == nil || target.node == nil {
		return nil, false
	}

	if target.style.Position != positionAbsolute && target.style.Position != positionFixed {
		return nil, false
	}

	return target.style, true
}

func anchorAreaIsNone(area string) bool {
	return area == "" || strings.EqualFold(area, "none")
}

func anchorExplicitName(sty *ResolvedStyle) string {
	name := strings.TrimSpace(sty.PositionAnchor)

	if isAnchorDashedIdent(name) {
		return name
	}

	return ""
}

func hideAnchorTargetForMissing(engine *engine, target *box, explicit, visibility string) bool {
	if explicit != "" && anchorVisibilityRequiresAnchor(visibility) {
		hideAnchorTarget(engine, target)

		return true
	}

	return false
}

func (e *engine) anchorWinningCandidate(
	sty *ResolvedStyle, anchor, target, containingBlock, root *box,
) (*anchorCandidate, bool) {
	cbX, cbY, cbW, cbH := anchorContainingRect(sty, containingBlock, root, e.opts.Width, e.opts.Height)
	cands := collectAnchorCandidates(sty, anchor, target, cbX, cbY, cbW, cbH, e.opts.Sheets)

	if len(cands) == 0 {
		return nil, false
	}

	win, hidden := pickAnchorCandidate(cands, sty, target)

	if hidden {
		return nil, true
	}

	return win, false
}

func (e *engine) recordAnchorVisibleIfNeeded(sty *ResolvedStyle, target, anchor *box, visibility string) {
	if sty.Position == positionAbsolute && anchorVisibilityHas(visibility, "anchor-visible") {
		e.recordAnchorVisibleCandidate(target, anchor)
	}
}

// hideAnchorTarget no-ops every op the target subtree emitted. Deferred
// chrome entries for the subtree are dropped by resolveAnchorPositions.
func hideAnchorTarget(engine *engine, target *box) {
	if engine == nil || target == nil {
		return
	}

	if target.opEnd >= target.opStart {
		for idx := target.opStart; idx <= target.opEnd && idx < len(engine.ops); idx++ {
			engine.ops[idx].Kind = opKindNoop
		}
	}
}

// anchorContainingRect returns the containing-block rect candidates are
// clamped into and regions are measured against. Fixed boxes use the
// viewport; absolute boxes use the nearest positioned ancestor box the
// walk carried down, falling back to the viewport rect.
func anchorContainingRect(
	sty *ResolvedStyle, containingBlock, root *box, viewW, viewH float64,
) (float64, float64, float64, float64) {
	if sty != nil && sty.Position == positionFixed {
		return 0, 0, viewW, anchorViewportHeight(viewH, root)
	}

	if containingBlock != nil {
		return containingBlock.x, containingBlock.y, containingBlock.w, containingBlock.height
	}

	return 0, 0, viewW, anchorViewportHeight(viewH, root)
}

func anchorViewportHeight(viewH float64, root *box) float64 {
	if viewH > 0 {
		return viewH
	}

	if root != nil {
		return root.y + root.height
	}

	return 0
}

// findAnchorForTarget selects the anchor box for one target by walking
// the finished box tree in pre-order. An explicit name prefers the
// nearest DOM ancestor carrying it, else the last in-scope box in tree
// order. Auto (empty explicit) uses the anchor only when exactly one
// in-scope anchor box exists. The target itself is never a candidate, so
// self-anchoring cycles terminate as no anchor.
func (e *engine) findAnchorForTarget(root, target *box, explicit string) *box {
	search := anchorSearchState{
		engine:      e,
		target:      target,
		explicit:    explicit,
		nearest:     nil,
		nearestDist: -1,
		last:        nil,
		autoBox:     nil,
		autoCount:   0,
	}

	search.walk(root)

	if explicit != "" {
		if search.nearest != nil {
			return search.nearest
		}

		return search.last
	}

	if search.autoCount == 1 {
		return search.autoBox
	}

	return nil
}

type anchorSearchState struct {
	engine      *engine
	target      *box
	explicit    string
	nearest     *box
	nearestDist int
	last        *box
	autoBox     *box
	autoCount   int
}

func (search *anchorSearchState) walk(currentBox *box) {
	if currentBox == nil {
		return
	}

	search.consider(currentBox)

	for _, child := range currentBox.children {
		search.walk(child)
	}
}

func (search *anchorSearchState) consider(currentBox *box) {
	if currentBox == search.target || currentBox.node == nil ||
		currentBox.node == search.target.node {
		return
	}

	sty := search.engine.stylePtr(currentBox.node)

	if sty == nil || sty.AnchorName == "" {
		return
	}

	if search.explicit != "" {
		search.considerExplicit(currentBox, sty)

		return
	}

	if search.engine.anchorInScopeAnyName(currentBox.node, search.target.node, sty.AnchorName) {
		search.autoCount++
		search.autoBox = currentBox
	}
}

func (search *anchorSearchState) considerExplicit(currentBox *box, sty *ResolvedStyle) {
	if !anchorNameListContains(sty.AnchorName, search.explicit) {
		return
	}

	if !search.engine.anchorInScope(currentBox.node, search.target.node, search.explicit) {
		return
	}

	search.last = currentBox

	if dist := anchorAncestorDistance(search.target.node, currentBox.node); dist >= 0 &&
		(search.nearestDist < 0 || dist < search.nearestDist) {
		search.nearest, search.nearestDist = currentBox, dist
	}
}

// anchorInScopeAnyName reports whether any name carried by an anchor box
// is in scope for the target.
func (e *engine) anchorInScopeAnyName(anchorNode, target *html.Node, names string) bool {
	for start := 0; start < len(names); {
		end := strings.IndexByte(names[start:], ',')

		var segment string

		if end < 0 {
			segment = names[start:]
			start = len(names)
		} else {
			segment = names[start : start+end]
			start += end + 1
		}

		if name := strings.TrimSpace(segment); name != "" && e.anchorInScope(anchorNode, target, name) {
			return true
		}
	}

	return false
}

// anchorInScope reports whether anchorNode's name is visible to target.
// A scope on the anchor or one of its ancestors that lists the name (or
// all) hides the anchor from targets outside that scope element's
// subtree. No scope hides nothing.
func (e *engine) anchorInScope(anchorNode, target *html.Node, name string) bool {
	if anchorNode == nil || target == nil {
		return false
	}

	for scopeNode := anchorNode; scopeNode != nil; scopeNode = scopeNode.Parent {
		sty := e.stylePtr(scopeNode)

		if sty == nil || !anchorScopeCovers(sty.AnchorScope, name) {
			continue
		}

		return isAnchorDescendantOf(target, scopeNode)
	}

	return true
}

func isAnchorDescendantOf(node, scope *html.Node) bool {
	for n := node; n != nil; n = n.Parent {
		if n == scope {
			return true
		}
	}

	return false
}

// anchorAncestorDistance returns the DOM distance from target up to
// ancestor, or -1 when ancestor is not an ancestor of target.
func anchorAncestorDistance(target, ancestor *html.Node) int {
	dist := 0

	for n := target; n != nil; n = n.Parent {
		if n == ancestor {
			return dist
		}

		dist++
	}

	return -1
}

// collectAnchorCandidates builds the bounded option list: the base area
// first, then resolved fallback entries in order, finally reordered by
// position-try-order. Dashed-ident entries resolve their position-area
// from the @position-try rule store (see position_tail.go); unknown
// idents are skipped. Tactic entries flip the base (or resolved) area.
// Each candidate point is clamped into the containing block and carries
// its area region rect for the fit test.
func collectAnchorCandidates(
	sty *ResolvedStyle, anchor, target *box, cbX, cbY, cbW, cbH float64, sheets []*css.Stylesheet,
) []anchorCandidate {
	cands := make([]anchorCandidate, 0, 1+anchorMaxFallbacks)

	if baseCandidate, ok := buildAnchorCandidate(
		sty.PositionArea, true, false, false, sty, anchor, target, cbX, cbY, cbW, cbH,
	); ok {
		cands = append(cands, baseCandidate)
	}

	entries := strings.Split(sty.PositionTryFallbacks, ",")

	for idx, entry := range entries {
		if idx >= anchorMaxFallbacks {
			break
		}

		area, flipV, flipH, ok := resolveAnchorFallbackEntry(
			strings.TrimSpace(entry), sty.PositionArea, sheets,
		)

		if !ok {
			continue
		}

		if candidate, built := buildAnchorCandidate(
			area, false, flipV, flipH, sty, anchor, target, cbX, cbY, cbW, cbH,
		); built {
			cands = append(cands, candidate)
		}
	}

	return orderAnchorCandidates(cands, sty.PositionTryOrder)
}

func buildAnchorCandidate(
	area string, isBase, flipV, flipH bool, sty *ResolvedStyle, anchor, target *box,
	cbX, cbY, cbW, cbH float64,
) (anchorCandidate, bool) {
	emptyCandidate := anchorCandidate{
		area: "", isBase: false, x: 0, y: 0, rx0: 0, ry0: 0, rx1: 0, ry1: 0,
	}

	if anchor == nil || target == nil {
		return emptyCandidate, false
	}

	norm := normalizeCSSValue(area)

	if norm == "" || norm == "none" {
		return emptyCandidate, false
	}

	leftAuto, rightAuto := sty.LeftAuto, sty.RightAuto
	topAuto, bottomAuto := sty.TopAuto, sty.BottomAuto

	if flipV {
		topAuto, bottomAuto = bottomAuto, topAuto
	}

	if flipH {
		leftAuto, rightAuto = rightAuto, leftAuto
	}

	candX, candY, ok := anchorAreaGeometry(
		norm, anchor, target.w, target.height, target.x, target.y,
		leftAuto, rightAuto, topAuto, bottomAuto,
	)

	if !ok {
		return emptyCandidate, false
	}

	candX = clampAnchorRectStart(candX, target.w, cbX, cbW)
	candY = clampAnchorRectStart(candY, target.height, cbY, cbH)

	rx0, ry0, rx1, ry1 := anchorRegionRect(norm, anchor, cbX, cbY, cbW, cbH)

	return anchorCandidate{
		area: norm, isBase: isBase, x: candX, y: candY,
		rx0: rx0, ry0: ry0, rx1: rx1, ry1: ry1,
	}, true
}

// resolveAnchorFallbackEntry resolves one stored fallback entry to an
// area plus inset-flip parity. Pure areas return as written. Tactic-only
// entries flip the base area. An entry carrying one dashed-ident reads
// its area from the @position-try store (unknown idents are rejected so
// the caller skips the entry) and tactics then flip that resolved area.
func resolveAnchorFallbackEntry(entry, base string, sheets []*css.Stylesheet) (string, bool, bool, bool) {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(entry)))

	if len(fields) == 0 || len(fields) > 4 {
		return "", false, false, false
	}

	if validAnchorAreaTokens(entry) {
		return normalizeCSSValue(entry), false, false, true
	}

	ident, tactics, ok := anchorFallbackEntryParts(fields)

	if !ok {
		return "", false, false, false
	}

	area := base

	if ident != "" {
		resolved, resolvedOK := resolvePositionTryIdentArea(ident, sheets)

		if !resolvedOK {
			return "", false, false, false
		}

		area = resolved
	} else if len(tactics) == 0 {
		return "", false, false, false
	}

	area, flipV, flipH := applyAnchorTactics(area, tactics)

	if !validAnchorAreaTokens(area) {
		return "", false, false, false
	}

	return area, flipV, flipH, true
}

func anchorFallbackEntryParts(fields []string) (string, []string, bool) {
	ident := ""
	tactics := make([]string, 0, len(fields))

	for _, tok := range fields {
		switch {
		case isAnchorDashedIdent(tok):
			if ident != "" {
				return "", nil, false
			}

			ident = tok
		case isAnchorTryTactic(tok):
			tactics = append(tactics, tok)
		default:
			return "", nil, false
		}
	}

	return ident, tactics, true
}

func applyAnchorTactics(area string, tactics []string) (string, bool, bool) {
	flipV, flipH := false, false

	for _, tactic := range tactics {
		area = flipAnchorArea(area, tactic)

		switch tactic {
		case anchorTacticFlipBlock, anchorTacticFlipY:
			flipV = !flipV
		case anchorTacticFlipInline, anchorTacticFlipX:
			flipH = !flipH
		case anchorTacticFlipStart:
			flipV = !flipV
			flipH = !flipH
		}
	}

	return area, flipV, flipH
}

// orderAnchorCandidates stably sorts candidates by the try-size axis,
// largest region first. normal (and unknown values) keep document order.
func orderAnchorCandidates(cands []anchorCandidate, order string) []anchorCandidate {
	key := strings.ToLower(strings.TrimSpace(order))
	if key != anchorTrySizeMostWidth && key != anchorTrySizeMostInlineSize &&
		key != "most-height" && key != "most-block-size" {
		return cands
	}

	sorted := append([]anchorCandidate(nil), cands...)

	trySize := func(c anchorCandidate) float64 {
		if key == anchorTrySizeMostWidth || key == anchorTrySizeMostInlineSize {
			return c.rx1 - c.rx0
		}

		return c.ry1 - c.ry0
	}

	for i := 1; i < len(sorted); i++ {
		cur := sorted[i]
		curKey := trySize(cur)
		insertIndex := i - 1

		for insertIndex >= 0 && trySize(sorted[insertIndex]) < curKey {
			sorted[insertIndex+1] = sorted[insertIndex]
			insertIndex--
		}

		sorted[insertIndex+1] = cur
	}

	return sorted
}

// pickAnchorCandidate selects the first candidate (in try order) whose
// placed box fits its area region. When none fits, the box keeps the
// base candidate, unless position-visibility includes no-overflow, in
// which case it is hidden.
func pickAnchorCandidate(
	cands []anchorCandidate, sty *ResolvedStyle, target *box,
) (*anchorCandidate, bool) {
	if len(cands) == 0 || sty == nil || target == nil {
		return nil, false
	}

	for candidateIndex := range cands {
		inside := anchorRectInside(
			cands[candidateIndex].x, cands[candidateIndex].y, target.w, target.height,
			cands[candidateIndex].rx0, cands[candidateIndex].ry0, cands[candidateIndex].rx1, cands[candidateIndex].ry1,
		)

		if inside {
			out := cands[candidateIndex]

			return &out, false
		}
	}

	if anchorVisibilityHas(sty.PositionVisibility, "no-overflow") {
		return nil, true
	}

	for candidateIndex := range cands {
		if cands[candidateIndex].isBase {
			out := cands[candidateIndex]

			return &out, false
		}
	}

	out := cands[0]

	return &out, false
}

func anchorRectInside(x, y, w, h, rx0, ry0, rx1, ry1 float64) bool {
	if w < 0 || h < 0 {
		return false
	}

	return x >= rx0-0.01 && y >= ry0-0.01 && x+w <= rx1+0.01 && y+h <= ry1+0.01
}

// clampAnchorRectStart shifts one axis start so the box stays inside the
// containing-block span when it can fit there at all.
func clampAnchorRectStart(start, size, cbStart, cbSize float64) float64 {
	if cbSize <= 0 || size >= cbSize {
		return cbStart
	}

	if start < cbStart {
		return cbStart
	}

	if start+size > cbStart+cbSize {
		return cbStart + cbSize - size
	}

	return start
}

// anchorRegionRect returns the position-area region for one area: the
// inset-modified containing-block rect a candidate box must fit inside.
func anchorRegionRect(area string, anchor *box, cbX, cbY, cbW, cbH float64) (float64, float64, float64, float64) {
	vert, horiz, _, ok := splitAnchorArea(area)
	if !ok || anchor == nil {
		return cbX, cbY, cbX + cbW, cbY + cbH
	}

	ry0, ry1 := anchorVerticalRegion(vert, anchor.y, anchor.height, cbY, cbY+cbH)
	rx0, rx1 := anchorHorizontalRegion(horiz, anchor.x, anchor.w, cbX, cbX+cbW)

	return rx0, ry0, rx1, ry1
}

func anchorVerticalRegion(vert string, anchorY, anchorH, cbY0, cbY1 float64) (float64, float64) {
	switch vert {
	case "center":
		return anchorY, anchorY + anchorH
	case anchorAreaSpanAll:
		return min(cbY0, anchorY), max(cbY1, anchorY+anchorH)
	case anchorAreaSpanTop, anchorAreaSpanYStart, anchorAreaSpanSelfYStart, anchorAreaSpanBlockStart,
		anchorAreaSpanSelfBlockStart, anchorAreaSpanStart, anchorAreaSpanSelfStart:
		return min(cbY0, anchorY), anchorY + anchorH
	case anchorAreaSpanBottom, anchorAreaSpanYEnd, anchorAreaSpanSelfYEnd, anchorAreaSpanBlockEnd,
		anchorAreaSpanSelfBlockEnd, anchorAreaSpanEnd, anchorAreaSpanSelfEnd:
		return anchorY, max(cbY1, anchorY+anchorH)
	case "":
		return cbY0, cbY1
	default:
		if anchorTrackSide(vert) > 0 {
			return anchorY + anchorH, max(cbY1, anchorY+anchorH)
		}

		if anchorTrackSide(vert) < 0 {
			return min(cbY0, anchorY), anchorY
		}

		return cbY0, cbY1
	}
}

func anchorHorizontalRegion(horiz string, anchorX, anchorW, cbX0, cbX1 float64) (float64, float64) {
	switch horiz {
	case "center":
		return anchorX, anchorX + anchorW
	case anchorAreaSpanAll:
		return min(cbX0, anchorX), max(cbX1, anchorX+anchorW)
	case anchorAreaSpanLeft, anchorAreaSpanXStart, anchorAreaSpanSelfXStart, anchorAreaSpanInlineStart,
		anchorAreaSpanSelfInlineStart, anchorAreaSpanStart, anchorAreaSpanSelfStart:
		return min(cbX0, anchorX), anchorX + anchorW
	case anchorAreaSpanRight, anchorAreaSpanXEnd, anchorAreaSpanSelfXEnd, anchorAreaSpanInlineEnd,
		anchorAreaSpanSelfInlineEnd, anchorAreaSpanEnd, anchorAreaSpanSelfEnd:
		return anchorX, max(cbX1, anchorX+anchorW)
	case "":
		return cbX0, cbX1
	default:
		if anchorTrackSide(horiz) > 0 {
			return anchorX + anchorW, max(cbX1, anchorX+anchorW)
		}

		if anchorTrackSide(horiz) < 0 {
			return min(cbX0, anchorX), anchorX
		}

		return cbX0, cbX1
	}
}

// anchorAreaGeometry returns the target top-left for one area. Single
// vertical areas span the horizontal axis (centered on the anchor when
// horizontal insets are auto); single horizontal areas mirror that.
func anchorAreaGeometry(
	area string, anchor *box, targetW, targetH float64,
	fallbackX, fallbackY float64, leftAuto, rightAuto, topAuto, bottomAuto bool,
) (float64, float64, bool) {
	vert, horiz, kind, ok := splitAnchorArea(area)

	if !ok {
		return 0, 0, false
	}

	params := anchorGeometryParams{
		vert: vert, horiz: horiz, kind: kind, anchor: anchor,
		targetW: targetW, targetH: targetH, fallbackX: fallbackX, fallbackY: fallbackY,
		leftAuto: leftAuto, rightAuto: rightAuto, topAuto: topAuto, bottomAuto: bottomAuto,
	}

	return params.point()
}

type anchorGeometryParams struct {
	vert       string
	horiz      string
	kind       string
	anchor     *box
	targetW    float64
	targetH    float64
	fallbackX  float64
	fallbackY  float64
	leftAuto   bool
	rightAuto  bool
	topAuto    bool
	bottomAuto bool
}

func (params anchorGeometryParams) point() (float64, float64, bool) {
	switch params.kind {
	case "vertical":
		pointX, pointY := params.verticalPoint()

		return pointX, pointY, true
	case "horizontal":
		pointX, pointY := params.horizontalPoint()

		return pointX, pointY, true
	case "center":
		pointX, pointY := params.centerPoint()

		return pointX, pointY, true
	case anchorAreaSpanAll:
		pointX, pointY := params.spanAllPoint()

		return pointX, pointY, true
	case "double":
		pointX, pointY := params.doublePoint()

		return pointX, pointY, true
	default:
		return 0, 0, false
	}
}

func (params anchorGeometryParams) verticalPoint() (float64, float64) {
	pointX := params.fallbackX

	if params.leftAuto && params.rightAuto {
		pointX = anchorHorizontalAreaX(anchorAreaSpanAll, params.anchor.x, params.anchor.w, params.targetW)
	}

	return pointX, params.verticalTrackY()
}

func (params anchorGeometryParams) verticalTrackY() float64 {
	switch {
	case anchorTrackSide(params.vert) > 0:
		return anchorVerticalAreaY(params.vert, params.anchor.y, params.anchor.height, params.targetH)
	case params.topAuto:
		return anchorVerticalAreaY(params.vert, params.anchor.y, params.anchor.height, params.targetH)
	default:
		return params.fallbackY
	}
}

func (params anchorGeometryParams) horizontalPoint() (float64, float64) {
	pointY := params.fallbackY

	if params.topAuto && params.bottomAuto {
		pointY = anchorVerticalAreaY(anchorAreaSpanAll, params.anchor.y, params.anchor.height, params.targetH)
	}

	return params.horizontalTrackX(), pointY
}

func (params anchorGeometryParams) horizontalTrackX() float64 {
	switch {
	case anchorTrackSide(params.horiz) > 0:
		return anchorHorizontalAreaX(params.horiz, params.anchor.x, params.anchor.w, params.targetW)
	case params.leftAuto:
		return anchorHorizontalAreaX(params.horiz, params.anchor.x, params.anchor.w, params.targetW)
	default:
		return params.fallbackX
	}
}

func (params anchorGeometryParams) centerPoint() (float64, float64) {
	return params.anchor.x + (params.anchor.w-params.targetW)/inlineHalfDivisor,
		params.anchor.y + (params.anchor.height-params.targetH)/inlineHalfDivisor
}

func (params anchorGeometryParams) spanAllPoint() (float64, float64) {
	pointX := params.fallbackX

	if params.leftAuto && params.rightAuto {
		pointX = anchorHorizontalAreaX(anchorAreaSpanAll, params.anchor.x, params.anchor.w, params.targetW)
	}

	pointY := params.fallbackY

	if params.topAuto && params.bottomAuto {
		pointY = anchorVerticalAreaY(anchorAreaSpanAll, params.anchor.y, params.anchor.height, params.targetH)
	}

	return pointX, pointY
}

func (params anchorGeometryParams) doublePoint() (float64, float64) {
	return params.doubleHorizontalX(), params.doubleVerticalY()
}

func (params anchorGeometryParams) doubleVerticalY() float64 {
	switch anchorTrackSide(params.vert) {
	case 1:
		return anchorVerticalAreaY(params.vert, params.anchor.y, params.anchor.height, params.targetH)
	case -1:
		if params.topAuto {
			return anchorVerticalAreaY(params.vert, params.anchor.y, params.anchor.height, params.targetH)
		}

		return params.fallbackY
	default:
		if params.vert == anchorAreaSpanAll && (!params.topAuto || !params.bottomAuto) {
			return params.fallbackY
		}

		return anchorVerticalAreaY(params.vert, params.anchor.y, params.anchor.height, params.targetH)
	}
}

func (params anchorGeometryParams) doubleHorizontalX() float64 {
	switch anchorTrackSide(params.horiz) {
	case 1:
		return anchorHorizontalAreaX(params.horiz, params.anchor.x, params.anchor.w, params.targetW)
	case -1:
		if params.leftAuto {
			return anchorHorizontalAreaX(params.horiz, params.anchor.x, params.anchor.w, params.targetW)
		}

		return params.fallbackX
	default:
		if params.horiz == anchorAreaSpanAll && (!params.leftAuto || !params.rightAuto) {
			return params.fallbackX
		}

		return anchorHorizontalAreaX(params.horiz, params.anchor.x, params.anchor.w, params.targetW)
	}
}

// anchorTrackSide classifies one area track: -1 sits before the anchor,
// +1 sits after it, 0 aligns with it.
func anchorTrackSide(tok string) int {
	switch tok {
	case "top", anchorAreaYStart, "self-y-start", "block-start", "self-block-start",
		"start", "self-start", anchorAreaSpanTop, anchorAreaSpanYStart, anchorAreaSpanSelfYStart,
		anchorAreaSpanBlockStart, anchorAreaSpanSelfBlockStart, anchorAreaSpanStart, anchorAreaSpanSelfStart,
		"left", "x-start", "self-x-start", "inline-start", anchorAreaSelfInlineStart,
		anchorAreaSpanLeft, anchorAreaSpanXStart, anchorAreaSpanSelfXStart, anchorAreaSpanInlineStart,
		anchorAreaSpanSelfInlineStart:
		return -1
	case "bottom", anchorAreaYEnd, anchorAreaSelfYEnd, "block-end", anchorAreaSelfBlockEnd,
		"end", anchorAreaSelfEnd, anchorAreaSpanBottom, anchorAreaSpanYEnd, anchorAreaSpanSelfYEnd,
		anchorAreaSpanBlockEnd, anchorAreaSpanSelfBlockEnd, anchorAreaSpanEnd, anchorAreaSpanSelfEnd,
		"right", anchorAreaXEnd, anchorAreaSelfXEnd, "inline-end", anchorAreaSelfInlineEnd,
		anchorAreaSpanRight, anchorAreaSpanXEnd, anchorAreaSpanSelfXEnd, anchorAreaSpanInlineEnd,
		anchorAreaSpanSelfInlineEnd:
		return 1
	default:
		return 0
	}
}

// splitAnchorArea divides an area into vertical and horizontal tracks.
// kind is vertical, horizontal, center, span-all or double.
func splitAnchorArea(area string) (string, string, string, bool) {
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(area)))

	switch len(tokens) {
	case 1:
		return splitAnchorAreaSingle(tokens[0])
	case anchorPairTokenCount:
		return splitAnchorAreaPair(tokens[0], tokens[1])
	default:
		return "", "", "", false
	}
}

func splitAnchorAreaSingle(tok string) (string, string, string, bool) {
	switch {
	case isAnchorVerticalToken(tok):
		return tok, anchorAreaSpanAll, "vertical", true
	case isAnchorHorizontalToken(tok):
		return anchorAreaSpanAll, tok, "horizontal", true
	case tok == "center":
		return tok, tok, "center", true
	case tok == anchorAreaSpanAll:
		return tok, tok, anchorAreaSpanAll, true
	case isAnchorAmbiguousToken(tok):
		return tok, tok, "double", true
	default:
		return "", "", "", false
	}
}

func splitAnchorAreaPair(first, second string) (string, string, string, bool) {
	firstVert, firstHoriz := isAnchorVerticalToken(first), isAnchorHorizontalToken(first)
	secondVert, secondHoriz := isAnchorVerticalToken(second), isAnchorHorizontalToken(second)

	sameAxisPair := (firstVert && secondVert) || (firstHoriz && secondHoriz)

	if sameAxisPair {
		return "", "", "", false
	}

	if firstHoriz || secondVert {
		return second, first, "double", true
	}

	return first, second, "double", true
}

func anchorVerticalAreaY(vert string, anchorY, anchorH, targetH float64) float64 {
	switch vert {
	case "bottom", anchorAreaYEnd, anchorAreaSelfYEnd, "block-end", anchorAreaSelfBlockEnd, "end", anchorAreaSelfEnd:
		return anchorY + anchorH
	case anchorAreaSpanBottom, anchorAreaSpanYEnd, anchorAreaSpanSelfYEnd,
		anchorAreaSpanBlockEnd, anchorAreaSpanSelfBlockEnd, anchorAreaSpanEnd, anchorAreaSpanSelfEnd:
		return anchorY
	case anchorAreaSpanTop, anchorAreaSpanYStart, anchorAreaSpanSelfYStart,
		anchorAreaSpanBlockStart, anchorAreaSpanSelfBlockStart, anchorAreaSpanStart, anchorAreaSpanSelfStart:
		return anchorY + anchorH - targetH
	case "center", anchorAreaSpanAll:
		return anchorY + (anchorH-targetH)/inlineHalfDivisor
	default:
		return anchorY - targetH
	}
}

func anchorHorizontalAreaX(horiz string, anchorX, anchorW, targetW float64) float64 {
	switch horiz {
	case "right", anchorAreaXEnd, anchorAreaSelfXEnd, "inline-end", anchorAreaSelfInlineEnd, "end", anchorAreaSelfEnd:
		return anchorX + anchorW
	case anchorAreaSpanRight, anchorAreaSpanXEnd, anchorAreaSpanSelfXEnd,
		anchorAreaSpanInlineEnd, anchorAreaSpanSelfInlineEnd, anchorAreaSpanEnd, anchorAreaSpanSelfEnd:
		return anchorX
	case anchorAreaSpanLeft, anchorAreaSpanXStart, anchorAreaSpanSelfXStart,
		anchorAreaSpanInlineStart, anchorAreaSpanSelfInlineStart, anchorAreaSpanStart, anchorAreaSpanSelfStart:
		return anchorX + anchorW - targetW
	case "center", anchorAreaSpanAll:
		return anchorX + (anchorW-targetW)/inlineHalfDivisor
	default:
		return anchorX - targetW
	}
}

// flipAnchorArea mirrors one area across the axis a try-tactic names.
func flipAnchorArea(area, tactic string) string {
	vert, horiz, kind, ok := splitAnchorArea(area)

	if !ok {
		return area
	}

	switch strings.ToLower(strings.TrimSpace(tactic)) {
	case anchorTacticFlipBlock, anchorTacticFlipY:
		vert = flipAnchorVerticalToken(vert)
	case anchorTacticFlipInline, anchorTacticFlipX:
		horiz = flipAnchorHorizontalToken(horiz)
	case anchorTacticFlipStart:
		vert, horiz = flipAnchorStartToken(horiz), flipAnchorStartToken(vert)
		kind = anchorKindAfterFlipStart(kind)
	default:
		return area
	}

	return renderFlippedAnchorArea(vert, horiz, kind)
}

func anchorKindAfterFlipStart(kind string) string {
	switch kind {
	case "vertical":
		return "horizontal"
	case "horizontal":
		return "vertical"
	default:
		return kind
	}
}

func renderFlippedAnchorArea(vert, horiz, kind string) string {
	switch kind {
	case "vertical":
		return vert
	case "horizontal":
		return horiz
	case "center", anchorAreaSpanAll:
		if vert == horiz {
			return vert
		}

		return vert + " " + horiz
	default:
		return vert + " " + horiz
	}
}

func flipAnchorVerticalToken(tok string) string {
	flippedByToken := map[string]string{
		"top":                        "bottom",
		"bottom":                     "top",
		anchorAreaYStart:             anchorAreaYEnd,
		anchorAreaYEnd:               anchorAreaYStart,
		"self-y-start":               anchorAreaSelfYEnd,
		anchorAreaSelfYEnd:           "self-y-start",
		"block-start":                "block-end",
		"block-end":                  "block-start",
		"self-block-start":           anchorAreaSelfBlockEnd,
		anchorAreaSelfBlockEnd:       "self-block-start",
		"start":                      "end",
		"end":                        "start",
		"self-start":                 anchorAreaSelfEnd,
		anchorAreaSelfEnd:            "self-start",
		anchorAreaSpanTop:            anchorAreaSpanBottom,
		anchorAreaSpanBottom:         anchorAreaSpanTop,
		anchorAreaSpanYStart:         anchorAreaSpanYEnd,
		anchorAreaSpanYEnd:           anchorAreaSpanYStart,
		anchorAreaSpanSelfYStart:     anchorAreaSpanSelfYEnd,
		anchorAreaSpanSelfYEnd:       anchorAreaSpanSelfYStart,
		anchorAreaSpanBlockStart:     anchorAreaSpanBlockEnd,
		anchorAreaSpanBlockEnd:       anchorAreaSpanBlockStart,
		anchorAreaSpanSelfBlockStart: anchorAreaSpanSelfBlockEnd,
		anchorAreaSpanSelfBlockEnd:   anchorAreaSpanSelfBlockStart,
		anchorAreaSpanStart:          anchorAreaSpanEnd,
		anchorAreaSpanEnd:            anchorAreaSpanStart,
		anchorAreaSpanSelfStart:      anchorAreaSpanSelfEnd,
		anchorAreaSpanSelfEnd:        anchorAreaSpanSelfStart,
	}

	if flipped, ok := flippedByToken[tok]; ok {
		return flipped
	}

	return tok
}
func flipAnchorHorizontalToken(tok string) string {
	flippedByToken := map[string]string{
		"left":                        "right",
		"right":                       "left",
		"x-start":                     anchorAreaXEnd,
		anchorAreaXEnd:                "x-start",
		"self-x-start":                anchorAreaSelfXEnd,
		anchorAreaSelfXEnd:            "self-x-start",
		"inline-start":                "inline-end",
		"inline-end":                  "inline-start",
		anchorAreaSelfInlineStart:     anchorAreaSelfInlineEnd,
		anchorAreaSelfInlineEnd:       anchorAreaSelfInlineStart,
		"start":                       "end",
		"end":                         "start",
		"self-start":                  anchorAreaSelfEnd,
		anchorAreaSelfEnd:             "self-start",
		anchorAreaSpanLeft:            anchorAreaSpanRight,
		anchorAreaSpanRight:           anchorAreaSpanLeft,
		anchorAreaSpanXStart:          anchorAreaSpanXEnd,
		anchorAreaSpanXEnd:            anchorAreaSpanXStart,
		anchorAreaSpanSelfXStart:      anchorAreaSpanSelfXEnd,
		anchorAreaSpanSelfXEnd:        anchorAreaSpanSelfXStart,
		anchorAreaSpanInlineStart:     anchorAreaSpanInlineEnd,
		anchorAreaSpanInlineEnd:       anchorAreaSpanInlineStart,
		anchorAreaSpanSelfInlineStart: anchorAreaSpanSelfInlineEnd,
		anchorAreaSpanSelfInlineEnd:   anchorAreaSpanSelfInlineStart,
		anchorAreaSpanStart:           anchorAreaSpanEnd,
		anchorAreaSpanEnd:             anchorAreaSpanStart,
		anchorAreaSpanSelfStart:       anchorAreaSpanSelfEnd,
		anchorAreaSpanSelfEnd:         anchorAreaSpanSelfStart,
	}

	if flipped, ok := flippedByToken[tok]; ok {
		return flipped
	}

	return tok
}
func flipAnchorStartToken(tok string) string {
	flippedByToken := map[string]string{
		"top":                         "left",
		"left":                        "top",
		"bottom":                      "right",
		"right":                       "bottom",
		anchorAreaYStart:              "x-start",
		"x-start":                     anchorAreaYStart,
		anchorAreaYEnd:                anchorAreaXEnd,
		anchorAreaXEnd:                anchorAreaYEnd,
		"self-y-start":                "self-x-start",
		"self-x-start":                "self-y-start",
		anchorAreaSelfYEnd:            anchorAreaSelfXEnd,
		anchorAreaSelfXEnd:            anchorAreaSelfYEnd,
		"block-start":                 "inline-start",
		"inline-start":                "block-start",
		"block-end":                   "inline-end",
		"inline-end":                  "block-end",
		"self-block-start":            anchorAreaSelfInlineStart,
		anchorAreaSelfInlineStart:     "self-block-start",
		anchorAreaSelfBlockEnd:        anchorAreaSelfInlineEnd,
		anchorAreaSelfInlineEnd:       anchorAreaSelfInlineStart,
		anchorAreaSpanTop:             anchorAreaSpanLeft,
		anchorAreaSpanLeft:            anchorAreaSpanTop,
		anchorAreaSpanBottom:          anchorAreaSpanRight,
		anchorAreaSpanRight:           anchorAreaSpanBottom,
		anchorAreaSpanYStart:          anchorAreaSpanXStart,
		anchorAreaSpanXStart:          anchorAreaSpanYStart,
		anchorAreaSpanYEnd:            anchorAreaSpanXEnd,
		anchorAreaSpanXEnd:            anchorAreaSpanYEnd,
		anchorAreaSpanSelfYStart:      anchorAreaSpanSelfXStart,
		anchorAreaSpanSelfXStart:      anchorAreaSpanSelfYStart,
		anchorAreaSpanSelfYEnd:        anchorAreaSpanSelfXEnd,
		anchorAreaSpanSelfXEnd:        anchorAreaSpanSelfYEnd,
		anchorAreaSpanBlockStart:      anchorAreaSpanInlineStart,
		anchorAreaSpanInlineStart:     anchorAreaSpanBlockStart,
		anchorAreaSpanBlockEnd:        anchorAreaSpanInlineEnd,
		anchorAreaSpanInlineEnd:       anchorAreaSpanBlockEnd,
		anchorAreaSpanSelfBlockStart:  anchorAreaSpanSelfInlineStart,
		anchorAreaSpanSelfInlineStart: anchorAreaSpanSelfBlockStart,
		anchorAreaSpanSelfBlockEnd:    anchorAreaSpanSelfInlineEnd,
		anchorAreaSpanSelfInlineEnd:   anchorAreaSpanSelfInlineStart,
		anchorAreaSpanStart:           anchorAreaSpanStart,
		anchorAreaSpanEnd:             anchorAreaSpanEnd,
	}

	if flipped, ok := flippedByToken[tok]; ok {
		return flipped
	}

	return tok
}
