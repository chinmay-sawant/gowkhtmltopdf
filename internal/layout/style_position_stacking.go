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
	dx, dy := 0.0, 0.0

	if !resolved.LeftAuto {
		dx = e.scalePt(resolved.Left)
	} else if !resolved.RightAuto {
		dx = -e.scalePt(resolved.Right)
	}

	if !resolved.TopAuto {
		dy = e.scalePt(resolved.Top)
	} else if !resolved.BottomAuto {
		dy = -e.scalePt(resolved.Bottom)
	}

	return dx, dy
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

// validAnchorCascadeValue is the cascade gate for the eight anchor
// properties. A malformed later declaration is dropped here so the earlier
// valid value keeps winning. CSS-wide keywords and var() pass through; the
// handler re-parses and keeps the previous value on failure.
func validAnchorCascadeValue(prop, value string) bool {
	trimmed := strings.TrimSpace(value)

	if isCSSWideKeyword(trimmed) || containsVarFunc(value) {
		return true
	}

	switch prop {
	case "anchor-name":
		_, ok := parseAnchorNameListValue(value)

		return ok
	case "anchor-scope":
		_, ok := parseAnchorScopeValue(value)

		return ok
	case "position-anchor":
		_, ok := parsePositionAnchorValue(value)

		return ok
	case "position-area":
		_, ok := parsePositionAreaValue(value)

		return ok
	case "position-try-fallbacks":
		_, ok := parseTryFallbacksValue(value)

		return ok
	case "position-try-order":
		_, ok := parseTryOrderValue(value)

		return ok
	case "position-try":
		_, _, _, ok := expandPositionTryValue(value)

		return ok
	case "position-visibility":
		_, ok := parseAnchorVisibilityValue(value)

		return ok
	default:
		return false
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
	if isCSSWideKeyword(trimmed) {
		switch prop {
		case "anchor-name", "anchor-scope", "position-anchor", "position-area",
			"position-try-fallbacks", "position-try-order", "position-visibility", "position-try":
			applyAnchorWideValue(style, prop, strings.ToLower(trimmed), parent, hasParent)

			return true
		}
	}

	switch prop {
	case "anchor-name":
		if names, ok := parseAnchorNameListValue(value); ok {
			style.AnchorName = names
		}
	case "anchor-scope":

		if scope, ok := parseAnchorScopeValue(value); ok {
			style.AnchorScope = scope
		}
	case "position-anchor":
		if name, ok := parsePositionAnchorValue(value); ok {
			style.PositionAnchor = name
		}
	case "position-area":
		if area, ok := parsePositionAreaValue(value); ok {
			style.PositionArea = area
		}
	case "position-try-fallbacks":
		if fallbacks, ok := parseTryFallbacksValue(value); ok {
			style.PositionTryFallbacks = fallbacks
		}
	case "position-try-order":
		if order, ok := parseTryOrderValue(value); ok {
			style.PositionTryOrder = order
		}
	case "position-visibility":
		if vis, ok := parseAnchorVisibilityValue(value); ok {
			style.PositionVisibility = vis
		}
	case "position-try":
		order, fallbacks, _, ok := expandPositionTryValue(value)
		if ok {
			style.PositionTryOrder = order
			style.PositionTryFallbacks = fallbacks
		}
	default:
		return false
	}

	return true
}

// applyAnchorWideValue resolves a CSS-wide keyword for one anchor
// property. inherit copies the parent used string (strings share storage,
// no copy allocation); initial, unset, revert and revert-layer reset to
// the empty initial value.
func applyAnchorWideValue(style *ResolvedStyle, prop, keyword string, parent *ResolvedStyle, hasParent bool) {
	fromParent := keyword == inheritKeyword && hasParent && parent != nil

	pick := func(parentVal string) string {
		if fromParent {
			return parentVal
		}

		return ""
	}

	switch prop {
	case "anchor-name":
		style.AnchorName = pick(parentAnchorField(parent, fromParent, func(s *ResolvedStyle) string { return s.AnchorName }))
	case "anchor-scope":
		style.AnchorScope = pick(parentAnchorField(parent, fromParent, func(s *ResolvedStyle) string { return s.AnchorScope }))
	case "position-anchor":
		style.PositionAnchor = pick(parentAnchorField(parent, fromParent, func(s *ResolvedStyle) string { return s.PositionAnchor }))
	case "position-area":
		style.PositionArea = pick(parentAnchorField(parent, fromParent, func(s *ResolvedStyle) string { return s.PositionArea }))
	case "position-try-fallbacks":
		style.PositionTryFallbacks = pick(parentAnchorField(parent, fromParent, func(s *ResolvedStyle) string { return s.PositionTryFallbacks }))
	case "position-try-order":
		style.PositionTryOrder = pick(parentAnchorField(parent, fromParent, func(s *ResolvedStyle) string { return s.PositionTryOrder }))
	case "position-visibility":
		style.PositionVisibility = pick(parentAnchorField(parent, fromParent, func(s *ResolvedStyle) string { return s.PositionVisibility }))
	case "position-try":
		style.PositionTryOrder = pick(parentAnchorField(parent, fromParent, func(s *ResolvedStyle) string { return s.PositionTryOrder }))
		style.PositionTryFallbacks = pick(parentAnchorField(parent, fromParent, func(s *ResolvedStyle) string { return s.PositionTryFallbacks }))
	}
}

func parentAnchorField(parent *ResolvedStyle, fromParent bool, get func(*ResolvedStyle) string) string {
	if !fromParent || parent == nil {
		return ""
	}

	return get(parent)
}

// isAnchorDashedIdent reports whether s is a dashed-ident (--name): two
// hyphens plus at least one ident character, no leading digit after the
// hyphens. Case is preserved; anchor names compare case-sensitively.
func isAnchorDashedIdent(s string) bool {
	if len(s) < 3 || s[0] != '-' || s[1] != '-' {
		return false
	}

	for i := 2; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '-':
			if i == 2 && c >= '0' && c <= '9' {
				return false
			}
		case c >= 0x80:
			// Non-ASCII bytes of a UTF-8 ident pass; width is not
			// re-validated because storage keeps the author spelling.
		default:
			return false
		}
	}

	return true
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
	return tok == "center" || tok == "span-all" ||
		isAnchorVerticalToken(tok) || isAnchorHorizontalToken(tok) || isAnchorAmbiguousToken(tok)
}

func isAnchorVerticalToken(tok string) bool {
	switch tok {
	case "top", "bottom", "span-top", "span-bottom",
		"y-start", "y-end", "span-y-start", "span-y-end",
		"self-y-start", "self-y-end", "span-self-y-start", "span-self-y-end",
		"block-start", "block-end", "span-block-start", "span-block-end",
		"self-block-start", "self-block-end", "span-self-block-start", "span-self-block-end":
		return true
	default:
		return false
	}
}

func isAnchorHorizontalToken(tok string) bool {
	switch tok {
	case "left", "right", "span-left", "span-right",
		"x-start", "x-end", "span-x-start", "span-x-end",
		"self-x-start", "self-x-end", "span-self-x-start", "span-self-x-end",
		"inline-start", "inline-end", "span-inline-start", "span-inline-end",
		"self-inline-start", "self-inline-end", "span-self-inline-start", "span-self-inline-end":
		return true
	default:
		return false
	}
}

func isAnchorAmbiguousToken(tok string) bool {
	switch tok {
	case "start", "end", "span-start", "span-end",
		"self-start", "self-end", "span-self-start", "span-self-end":
		return true
	default:
		return false
	}
}

func isAnchorTryTactic(tok string) bool {
	switch strings.ToLower(tok) {
	case "flip-block", "flip-inline", "flip-start", "flip-x", "flip-y":
		return true
	default:
		return false
	}
}

func isAnchorTrySize(tok string) bool {
	switch strings.ToLower(strings.TrimSpace(tok)) {
	case "most-width", "most-height", "most-block-size", "most-inline-size":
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

	ident := false
	tactics := 0

	for _, tok := range fields {
		switch {
		case isAnchorDashedIdent(tok):
			if ident {
				return false
			}

			ident = true
		case isAnchorTryTactic(tok):
			tactics++
		default:
			return false
		}
	}

	return ident || tactics > 0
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
func expandPositionTryValue(value string) (string, string, bool, bool) {
	trimmed := strings.TrimSpace(value)

	if isCSSWideKeyword(trimmed) {
		return "", "", true, true
	}

	fields := strings.Fields(trimmed)
	if len(fields) >= 2 {
		if order, ok := parseTryOrderValue(fields[0]); ok {
			rest := strings.TrimSpace(trimmed[len(fields[0]):])
			if fallbacks, ok := parseTryFallbacksValue(rest); ok {
				return order, fallbacks, true, true
			}

			return "", "", false, false
		}
	}

	if len(fields) == 1 {
		if order, ok := parseTryOrderValue(trimmed); ok {
			if _, isFallbacks := parseTryFallbacksValue(trimmed); !isFallbacks {
				return order, "", true, true
			}
		}
	}

	fallbacks, ok := parseTryFallbacksValue(trimmed)
	if !ok {
		return "", "", false, false
	}

	return "normal", fallbacks, true, true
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

	var hidden []*box

	var walk func(b, cb *box)

	walk = func(b, cb *box) {
		if b == nil {
			return
		}

		if e.placeAnchorTarget(b, root, cb) {
			hidden = append(hidden, b)
		}

		next := cb
		if b.style != nil && isPositionedValue(b.style.Position) {
			next = b
		}

		for _, child := range b.children {
			walk(child, next)
		}
	}

	walk(root, nil)

	if len(hidden) == 0 {
		return
	}

	skip := make(map[*box]struct{})

	for _, b := range hidden {
		for s := range markBoxSubtree(b) {
			skip[s] = struct{}{}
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
func (e *engine) placeAnchorTarget(target, root, cb *box) bool {
	if e == nil || target == nil || target.style == nil || target.node == nil {
		return false
	}

	sty := target.style
	if sty.Position != positionAbsolute && sty.Position != positionFixed {
		return false
	}

	visibility := sty.PositionVisibility
	area := strings.TrimSpace(sty.PositionArea)

	if (area == "" || strings.EqualFold(area, "none")) && !anchorVisibilityRequiresAnchor(visibility) {
		return false
	}

	explicit := ""

	if name := strings.TrimSpace(sty.PositionAnchor); isAnchorDashedIdent(name) {
		explicit = name
	}

	anchor := e.findAnchorForTarget(root, target, explicit)
	if anchor == nil {
		if explicit != "" && anchorVisibilityRequiresAnchor(visibility) {
			hideAnchorTarget(e, target)

			return true
		}

		return false
	}

	if area == "" || strings.EqualFold(area, "none") {
		return false
	}

	cbX, cbY, cbW, cbH := anchorContainingRect(sty, cb, root, e.opts.Width, e.opts.Height)

	cands := collectAnchorCandidates(sty, anchor, target, cbX, cbY, cbW, cbH, e.opts.Sheets)
	if len(cands) == 0 {
		return false
	}

	win, hidden := pickAnchorCandidate(cands, sty, target)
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
	if sty.Position == positionAbsolute && anchorVisibilityHas(visibility, "anchor-visible") {
		e.recordAnchorVisibleCandidate(target, anchor)
	}

	dx := win.x - target.x
	dy := win.y - target.y
	if dx == 0 && dy == 0 {
		return false
	}

	target.x = win.x
	target.y = win.y
	e.shiftBoxOps(target, dx, dy)

	return false
}

// hideAnchorTarget no-ops every op the target subtree emitted. Deferred
// chrome entries for the subtree are dropped by resolveAnchorPositions.
func hideAnchorTarget(e *engine, target *box) {
	if e == nil || target == nil {
		return
	}

	if target.opEnd >= target.opStart {
		for k := target.opStart; k <= target.opEnd && k < len(e.ops); k++ {
			e.ops[k].Kind = opKindNoop
		}
	}
}

// anchorContainingRect returns the containing-block rect candidates are
// clamped into and regions are measured against. Fixed boxes use the
// viewport; absolute boxes use the nearest positioned ancestor box the
// walk carried down, falling back to the viewport rect.
func anchorContainingRect(sty *ResolvedStyle, cb, root *box, viewW, viewH float64) (float64, float64, float64, float64) {
	if sty != nil && sty.Position == positionFixed {
		return 0, 0, viewW, anchorViewportHeight(viewH, root)
	}

	if cb != nil {
		return cb.x, cb.y, cb.w, cb.height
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
	var nearest *box

	nearestDist := -1
	var last *box

	autoBox := (*box)(nil)
	autoCount := 0

	var walk func(b *box)

	walk = func(b *box) {
		if b == nil {
			return
		}

		if b != target && b.node != nil && b.node != target.node {
			if sty := e.stylePtr(b.node); sty != nil && sty.AnchorName != "" {
				if explicit != "" {
					if anchorNameListContains(sty.AnchorName, explicit) &&
						e.anchorInScope(b.node, target.node, explicit) {
						last = b

						if dist := anchorAncestorDistance(target.node, b.node); dist >= 0 &&
							(nearestDist < 0 || dist < nearestDist) {
							nearest, nearestDist = b, dist
						}
					}
				} else {
					if e.anchorInScopeAnyName(b.node, target.node, sty.AnchorName) {
						autoCount++
						autoBox = b
					}
				}
			}
		}

		for _, child := range b.children {
			walk(child)
		}
	}

	walk(root)

	if explicit != "" {
		if nearest != nil {
			return nearest
		}

		return last
	}

	if autoCount == 1 {
		return autoBox
	}

	return nil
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

	add := func(area string, isBase, flipV, flipH bool) {
		if anchor == nil || target == nil {
			return
		}

		norm := normalizeCSSValue(area)
		if norm == "" || norm == "none" {
			return
		}

		leftAuto, rightAuto := sty.LeftAuto, sty.RightAuto
		topAuto, bottomAuto := sty.TopAuto, sty.BottomAuto

		if flipV {
			topAuto, bottomAuto = bottomAuto, topAuto
		}

		if flipH {
			leftAuto, rightAuto = rightAuto, leftAuto
		}

		x, y, ok := anchorAreaGeometry(norm, anchor, target.w, target.height, target.x, target.y, leftAuto, rightAuto, topAuto, bottomAuto)
		if !ok {
			return
		}

		x = clampAnchorRectStart(x, target.w, cbX, cbW)
		y = clampAnchorRectStart(y, target.height, cbY, cbH)

		rx0, ry0, rx1, ry1 := anchorRegionRect(norm, anchor, cbX, cbY, cbW, cbH)

		cands = append(cands, anchorCandidate{
			area: norm, isBase: isBase, x: x, y: y,
			rx0: rx0, ry0: ry0, rx1: rx1, ry1: ry1,
		})
	}

	add(sty.PositionArea, true, false, false)

	entries := strings.Split(sty.PositionTryFallbacks, ",")
	for idx, entry := range entries {
		if idx >= anchorMaxFallbacks {
			break
		}

		area, flipV, flipH, ok := resolveAnchorFallbackEntry(strings.TrimSpace(entry), sty.PositionArea, sheets)
		if !ok {
			continue
		}

		add(area, false, flipV, flipH)
	}

	return orderAnchorCandidates(cands, sty.PositionTryOrder)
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

	ident := ""

	tactics := make([]string, 0, len(fields))

	for _, tok := range fields {
		switch {
		case isAnchorDashedIdent(tok):
			if ident != "" {
				return "", false, false, false
			}

			ident = tok
		case isAnchorTryTactic(tok):
			tactics = append(tactics, tok)
		default:
			return "", false, false, false
		}
	}

	area := base

	if ident != "" {
		resolved, ok := resolvePositionTryIdentArea(ident, sheets)
		if !ok {
			return "", false, false, false
		}

		area = resolved
	} else if len(tactics) == 0 {
		return "", false, false, false
	}

	flipV, flipH := false, false

	for _, tactic := range tactics {
		area = flipAnchorArea(area, tactic)

		switch tactic {
		case "flip-block", "flip-y":
			flipV = !flipV
		case "flip-inline", "flip-x":
			flipH = !flipH
		case "flip-start":
			flipV = !flipV
			flipH = !flipH
		}
	}

	if !validAnchorAreaTokens(area) {
		return "", false, false, false
	}

	return area, flipV, flipH, true
}

// orderAnchorCandidates stably sorts candidates by the try-size axis,
// largest region first. normal (and unknown values) keep document order.
func orderAnchorCandidates(cands []anchorCandidate, order string) []anchorCandidate {
	key := strings.ToLower(strings.TrimSpace(order))
	if key != "most-width" && key != "most-inline-size" && key != "most-height" && key != "most-block-size" {
		return cands
	}

	sorted := append([]anchorCandidate(nil), cands...)

	trySize := func(c anchorCandidate) float64 {
		if key == "most-width" || key == "most-inline-size" {
			return c.rx1 - c.rx0
		}

		return c.ry1 - c.ry0
	}

	for i := 1; i < len(sorted); i++ {
		cur := sorted[i]
		curKey := trySize(cur)
		j := i - 1

		for j >= 0 && trySize(sorted[j]) < curKey {
			sorted[j+1] = sorted[j]
			j--
		}

		sorted[j+1] = cur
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

	for i := range cands {
		if anchorRectInside(cands[i].x, cands[i].y, target.w, target.height, cands[i].rx0, cands[i].ry0, cands[i].rx1, cands[i].ry1) {
			out := cands[i]

			return &out, false
		}
	}

	if anchorVisibilityHas(sty.PositionVisibility, "no-overflow") {
		return nil, true
	}

	for i := range cands {
		if cands[i].isBase {
			out := cands[i]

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
	case "span-all":
		return min(cbY0, anchorY), max(cbY1, anchorY+anchorH)
	case "span-top", "span-y-start", "span-self-y-start", "span-block-start",
		"span-self-block-start", "span-start", "span-self-start":
		return min(cbY0, anchorY), anchorY + anchorH
	case "span-bottom", "span-y-end", "span-self-y-end", "span-block-end",
		"span-self-block-end", "span-end", "span-self-end":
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
	case "span-all":
		return min(cbX0, anchorX), max(cbX1, anchorX+anchorW)
	case "span-left", "span-x-start", "span-self-x-start", "span-inline-start",
		"span-self-inline-start", "span-start", "span-self-start":
		return min(cbX0, anchorX), anchorX + anchorW
	case "span-right", "span-x-end", "span-self-x-end", "span-inline-end",
		"span-self-inline-end", "span-end", "span-self-end":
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

	var x, y float64

	switch kind {
	case "vertical":
		if leftAuto && rightAuto {
			x = anchorHorizontalAreaX("span-all", anchor.x, anchor.w, targetW)
		} else {
			x = fallbackX
		}

		switch {
		case anchorTrackSide(vert) > 0:
			y = anchorVerticalAreaY(vert, anchor.y, anchor.height, targetH)
		case topAuto:
			y = anchorVerticalAreaY(vert, anchor.y, anchor.height, targetH)
		default:
			y = fallbackY
		}
	case "horizontal":
		if topAuto && bottomAuto {
			y = anchorVerticalAreaY("span-all", anchor.y, anchor.height, targetH)
		} else {
			y = fallbackY
		}

		switch {
		case anchorTrackSide(horiz) > 0:
			x = anchorHorizontalAreaX(horiz, anchor.x, anchor.w, targetW)
		case leftAuto:
			x = anchorHorizontalAreaX(horiz, anchor.x, anchor.w, targetW)
		default:
			x = fallbackX
		}
	case "center":
		x = anchor.x + (anchor.w-targetW)/2
		y = anchor.y + (anchor.height-targetH)/2
	case "span-all":
		if leftAuto && rightAuto {
			x = anchorHorizontalAreaX("span-all", anchor.x, anchor.w, targetW)
		} else {
			x = fallbackX
		}

		if topAuto && bottomAuto {
			y = anchorVerticalAreaY("span-all", anchor.y, anchor.height, targetH)
		} else {
			y = fallbackY
		}
	case "double":
		switch anchorTrackSide(vert) {
		case 1:
			y = anchorVerticalAreaY(vert, anchor.y, anchor.height, targetH)
		case -1:
			if topAuto {
				y = anchorVerticalAreaY(vert, anchor.y, anchor.height, targetH)
			} else {
				y = fallbackY
			}
		default:
			if vert == "span-all" && (!topAuto || !bottomAuto) {
				y = fallbackY
			} else {
				y = anchorVerticalAreaY(vert, anchor.y, anchor.height, targetH)
			}
		}

		switch anchorTrackSide(horiz) {
		case 1:
			x = anchorHorizontalAreaX(horiz, anchor.x, anchor.w, targetW)
		case -1:
			if leftAuto {
				x = anchorHorizontalAreaX(horiz, anchor.x, anchor.w, targetW)
			} else {
				x = fallbackX
			}
		default:
			if horiz == "span-all" && (!leftAuto || !rightAuto) {
				x = fallbackX
			} else {
				x = anchorHorizontalAreaX(horiz, anchor.x, anchor.w, targetW)
			}
		}
	default:
		return 0, 0, false
	}

	return x, y, true
}

// anchorTrackSide classifies one area track: -1 sits before the anchor,
// +1 sits after it, 0 aligns with it.
func anchorTrackSide(tok string) int {
	switch tok {
	case "top", "y-start", "self-y-start", "block-start", "self-block-start",
		"start", "self-start", "span-top", "span-y-start", "span-self-y-start",
		"span-block-start", "span-self-block-start", "span-start", "span-self-start",
		"left", "x-start", "self-x-start", "inline-start", "self-inline-start",
		"span-left", "span-x-start", "span-self-x-start", "span-inline-start",
		"span-self-inline-start":
		return -1
	case "bottom", "y-end", "self-y-end", "block-end", "self-block-end",
		"end", "self-end", "span-bottom", "span-y-end", "span-self-y-end",
		"span-block-end", "span-self-block-end", "span-end", "span-self-end",
		"right", "x-end", "self-x-end", "inline-end", "self-inline-end",
		"span-right", "span-x-end", "span-self-x-end", "span-inline-end",
		"span-self-inline-end":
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
		tok := tokens[0]
		switch {
		case isAnchorVerticalToken(tok):
			return tok, "span-all", "vertical", true
		case isAnchorHorizontalToken(tok):
			return "span-all", tok, "horizontal", true
		case tok == "center":
			return tok, tok, "center", true
		case tok == "span-all":
			return tok, tok, "span-all", true
		case isAnchorAmbiguousToken(tok):
			return tok, tok, "double", true
		default:
			return "", "", "", false
		}
	case 2:
		first, second := tokens[0], tokens[1]
		firstVert, firstHoriz := isAnchorVerticalToken(first), isAnchorHorizontalToken(first)
		secondVert, secondHoriz := isAnchorVerticalToken(second), isAnchorHorizontalToken(second)

		switch {
		case firstVert && secondHoriz:
			return first, second, "double", true
		case firstHoriz && secondVert:
			return second, first, "double", true
		case firstVert && !secondVert && !secondHoriz:
			return first, second, "double", true
		case !firstVert && !firstHoriz && secondHoriz:
			return first, second, "double", true
		case firstHoriz && !secondVert && !secondHoriz:
			return second, first, "double", true
		case !firstVert && !firstHoriz && secondVert:
			return second, first, "double", true
		case !firstVert && !firstHoriz && !secondVert && !secondHoriz:
			return first, second, "double", true
		default:
			return "", "", "", false
		}
	default:
		return "", "", "", false
	}
}

func anchorVerticalAreaY(vert string, anchorY, anchorH, targetH float64) float64 {
	switch vert {
	case "bottom", "y-end", "self-y-end", "block-end", "self-block-end", "end", "self-end":
		return anchorY + anchorH
	case "span-bottom", "span-y-end", "span-self-y-end", "span-block-end", "span-self-block-end", "span-end", "span-self-end":
		return anchorY
	case "span-top", "span-y-start", "span-self-y-start", "span-block-start", "span-self-block-start", "span-start", "span-self-start":
		return anchorY + anchorH - targetH
	case "center", "span-all":
		return anchorY + (anchorH-targetH)/2
	default:
		return anchorY - targetH
	}
}

func anchorHorizontalAreaX(horiz string, anchorX, anchorW, targetW float64) float64 {
	switch horiz {
	case "right", "x-end", "self-x-end", "inline-end", "self-inline-end", "end", "self-end":
		return anchorX + anchorW
	case "span-right", "span-x-end", "span-self-x-end", "span-inline-end", "span-self-inline-end", "span-end", "span-self-end":
		return anchorX
	case "span-left", "span-x-start", "span-self-x-start", "span-inline-start", "span-self-inline-start", "span-start", "span-self-start":
		return anchorX + anchorW - targetW
	case "center", "span-all":
		return anchorX + (anchorW-targetW)/2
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
	case "flip-block", "flip-y":
		vert = flipAnchorVerticalToken(vert)
	case "flip-inline", "flip-x":
		horiz = flipAnchorHorizontalToken(horiz)
	case "flip-start":
		vert, horiz = flipAnchorStartToken(horiz), flipAnchorStartToken(vert)

		switch kind {
		case "vertical":
			kind = "horizontal"
		case "horizontal":
			kind = "vertical"
		}
	default:
		return area
	}

	switch kind {
	case "vertical":
		return vert
	case "horizontal":
		return horiz
	case "center", "span-all":
		if vert == horiz {
			return vert
		}

		return vert + " " + horiz
	default:
		return vert + " " + horiz
	}
}

func flipAnchorVerticalToken(tok string) string {
	switch tok {
	case "top":
		return "bottom"
	case "bottom":
		return "top"
	case "y-start":
		return "y-end"
	case "y-end":
		return "y-start"
	case "self-y-start":
		return "self-y-end"
	case "self-y-end":
		return "self-y-start"
	case "block-start":
		return "block-end"
	case "block-end":
		return "block-start"
	case "self-block-start":
		return "self-block-end"
	case "self-block-end":
		return "self-block-start"
	case "start":
		return "end"
	case "end":
		return "start"
	case "self-start":
		return "self-end"
	case "self-end":
		return "self-start"
	case "span-top":
		return "span-bottom"
	case "span-bottom":
		return "span-top"
	case "span-y-start":
		return "span-y-end"
	case "span-y-end":
		return "span-y-start"
	case "span-self-y-start":
		return "span-self-y-end"
	case "span-self-y-end":
		return "span-self-y-start"
	case "span-block-start":
		return "span-block-end"
	case "span-block-end":
		return "span-block-start"
	case "span-self-block-start":
		return "span-self-block-end"
	case "span-self-block-end":
		return "span-self-block-start"
	case "span-start":
		return "span-end"
	case "span-end":
		return "span-start"
	case "span-self-start":
		return "span-self-end"
	case "span-self-end":
		return "span-self-start"
	default:
		return tok
	}
}

func flipAnchorHorizontalToken(tok string) string {
	switch tok {
	case "left":
		return "right"
	case "right":
		return "left"
	case "x-start":
		return "x-end"
	case "x-end":
		return "x-start"
	case "self-x-start":
		return "self-x-end"
	case "self-x-end":
		return "self-x-start"
	case "inline-start":
		return "inline-end"
	case "inline-end":
		return "inline-start"
	case "self-inline-start":
		return "self-inline-end"
	case "self-inline-end":
		return "self-inline-start"
	case "start":
		return "end"
	case "end":
		return "start"
	case "self-start":
		return "self-end"
	case "self-end":
		return "self-start"
	case "span-left":
		return "span-right"
	case "span-right":
		return "span-left"
	case "span-x-start":
		return "span-x-end"
	case "span-x-end":
		return "span-x-start"
	case "span-self-x-start":
		return "span-self-x-end"
	case "span-self-x-end":
		return "span-self-x-start"
	case "span-inline-start":
		return "span-inline-end"
	case "span-inline-end":
		return "span-inline-start"
	case "span-self-inline-start":
		return "span-self-inline-end"
	case "span-self-inline-end":
		return "span-self-inline-start"
	case "span-start":
		return "span-end"
	case "span-end":
		return "span-start"
	case "span-self-start":
		return "span-self-end"
	case "span-self-end":
		return "span-self-start"
	default:
		return tok
	}
}

func flipAnchorStartToken(tok string) string {
	switch tok {
	case "top":
		return "left"
	case "left":
		return "top"
	case "bottom":
		return "right"
	case "right":
		return "bottom"
	case "y-start":
		return "x-start"
	case "x-start":
		return "y-start"
	case "y-end":
		return "x-end"
	case "x-end":
		return "y-end"
	case "self-y-start":
		return "self-x-start"
	case "self-x-start":
		return "self-y-start"
	case "self-y-end":
		return "self-x-end"
	case "self-x-end":
		return "self-y-end"
	case "block-start":
		return "inline-start"
	case "inline-start":
		return "block-start"
	case "block-end":
		return "inline-end"
	case "inline-end":
		return "block-end"
	case "self-block-start":
		return "self-inline-start"
	case "self-inline-start":
		return "self-block-start"
	case "self-block-end":
		return "self-inline-end"
	case "self-inline-end":
		return "self-inline-start"
	case "span-top":
		return "span-left"
	case "span-left":
		return "span-top"
	case "span-bottom":
		return "span-right"
	case "span-right":
		return "span-bottom"
	case "span-y-start":
		return "span-x-start"
	case "span-x-start":
		return "span-y-start"
	case "span-y-end":
		return "span-x-end"
	case "span-x-end":
		return "span-y-end"
	case "span-self-y-start":
		return "span-self-x-start"
	case "span-self-x-start":
		return "span-self-y-start"
	case "span-self-y-end":
		return "span-self-x-end"
	case "span-self-x-end":
		return "span-self-y-end"
	case "span-block-start":
		return "span-inline-start"
	case "span-inline-start":
		return "span-block-start"
	case "span-block-end":
		return "span-inline-end"
	case "span-inline-end":
		return "span-block-end"
	case "span-self-block-start":
		return "span-self-inline-start"
	case "span-self-inline-start":
		return "span-self-block-start"
	case "span-self-block-end":
		return "span-self-inline-end"
	case "span-self-inline-end":
		return "span-self-inline-start"
	case "span-start":
		return "span-start"
	case "span-end":
		return "span-end"
	default:
		return tok
	}
}
