package layout

import "github.com/chinmay-sawant/gowkhtmltopdf/internal/html"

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
