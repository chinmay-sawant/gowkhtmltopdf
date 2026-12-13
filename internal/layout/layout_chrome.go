//nolint:all
package layout

import (
	"math"
	"sort"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

func (e *engine) markOpsFixed(start, end int) {
	if end < start {
		return
	}

	for i := start; i <= end && i < len(e.ops); i++ {
		e.ops[i].Fixed = true
	}
}

// appendBorderLineOps appends border segment ops into dst (may be nil).
func appendBorderLineOps(
	dst []Op, posX, posY, boxW, boxH, width float64, style string, red, green, blue float64,
) []Op {
	var buf [8]GridSeg

	segs := appendBorderLineSegments(buf[:0], posX, posY, boxW, boxH, width, style, red, green, blue)
	for idx := range segs {
		dst = append(dst, gridSegOp(segs[idx]))
	}

	return dst
}

// appendBorderLineSegments appends one border edge as grid segments: one
// segment for solid styles, the expanded dash/dot run otherwise.
func appendBorderLineSegments(
	dst []GridSeg, posX, posY, boxW, boxH, width float64, style string, red, green, blue float64,
) []GridSeg {
	if width <= 0 || style == cssDisplayNone || (boxW <= 0 && boxH <= 0) {
		return dst
	}

	if style == borderStyleDouble {
		return appendDoubleBorderSegments(dst, posX, posY, boxW, boxH, width, red, green, blue)
	}

	if style != borderStyleDashed && style != borderStyleDotted {
		return append(dst, GridSeg{X: posX, Y: posY, W: boxW, H: boxH, Width: width, R: red, G: green, B: blue})
	}

	return appendDashedLineGridSegments(
		dst, posX, posY, boxW, boxH, width, style == borderStyleDotted, red, green, blue,
	)
}

// gridSegOp converts one grid segment into the OpLine it stands for.
func gridSegOp(seg GridSeg) Op {
	return Op{ //nolint:exhaustruct // intentional zero fields
		Kind: OpLine, X: seg.X, Y: seg.Y, W: seg.W, H: seg.H,
		Width: seg.Width, R: seg.R, G: seg.G, B: seg.B, LineInset: seg.LineInset,
	}
}

func appendBorderLineOpsForSide(
	dst []Op, posX, posY, boxW, boxH, width float64, style string,
	red, green, blue float64, lineInset uint8,
) []Op {
	start := len(dst)
	dst = appendBorderLineOps(dst, posX, posY, boxW, boxH, width, style, red, green, blue)
	if lineInset == 0 {
		return dst
	}

	for idx := start; idx < len(dst); idx++ {
		dst[idx].LineInset = lineInset
	}

	return dst
}

// dashedSegmentMetrics derives the draw and gap lengths for one dashed or
// dotted edge and the upper bound on the segment count. Callers that size a
// shared buffer for several sides use the bound to allocate once.
func dashedSegmentMetrics(length, width float64, dotted bool) (drawLen, gap float64, segments int) {
	drawLen, gap = width*3, width*2 // three=3, two=2 inlined; remaining two/three usages parked
	if dotted {
		drawLen, gap = width, width*1.5
	}

	if drawLen < 0.5 { // halfRatio 0.5 inlined
		drawLen = 0.5
	}

	if gap < 0.5 { // halfRatio 0.5 inlined
		gap = 0.5
	}

	return drawLen, gap, int(length/(drawLen+gap)) + 1
}

// borderSideOpCount returns the largest number of ops one border side can
// append: one line for solid styles, the dashed segment bound otherwise.
// length is an upper bound on the painted edge length of that side.
func borderSideOpCount(length, width float64, style string) int {
	if style == borderStyleDouble {
		return 2
	}

	if style != borderStyleDashed && style != borderStyleDotted {
		return 1
	}

	_, _, segments := dashedSegmentMetrics(length, width, style == borderStyleDotted)
	if segments < 1 {
		return 1
	}

	return segments
}

// appendDashedLineGridSegments expands a dashed/dotted border edge into grid
// segments.
func appendDashedLineGridSegments(
	dst []GridSeg, posX, posY, boxW, boxH, width float64, dotted bool, red, green, blue float64,
) []GridSeg {
	horizontal := boxW > 0
	length := boxW

	if !horizontal {
		length = boxH
	}

	drawLen, gap, n := dashedSegmentMetrics(length, width, dotted)

	if cap(dst)-len(dst) < n {
		// Grow once for the expected segment count.
		grown := make([]GridSeg, len(dst), len(dst)+n)
		copy(grown, dst)
		dst = grown
	}

	for pos := 0.0; pos < length-0.001; pos += drawLen + gap {
		seg := math.Min(drawLen, length-pos)
		if seg <= 0 {
			break
		}

		segX, segY, segW, segH := posX+pos, posY, seg, 0.0
		if !horizontal {
			segX, segY, segW, segH = posX, posY+pos, 0.0, seg
		}

		dst = append(dst, GridSeg{
			X: segX, Y: segY, W: segW, H: segH,
			Width: width, R: red, G: green, B: blue,
		})
	}

	return dst
}

// emitBorderLine appends one edge's border segments straight onto e.ops —
// no intermediate []Op (hot path for box borders).
func (e *engine) emitBorderLine(posX, posY, boxW, boxH, width float64, style string, red, green, blue float64) {
	var buf [8]GridSeg

	segs := appendBorderLineSegments(buf[:0], posX, posY, boxW, boxH, width, style, red, green, blue)
	for i := range segs {
		e.add(gridSegOp(segs[i]))
	}
}

// borderOps returns the four border line ops for the given border box.
func (e *engine) borderOps(sty ResolvedStyle, posX, posY, wid, height float64) []Op {
	return e.borderOpsSides(sty, posX, posY, wid, height, true, true, true, true)
}

// borderOpsSides emits the requested sides of a border box.
func (e *engine) borderOpsSides(
	sty ResolvedStyle, posX, posY, wid, height float64, top, right, bottom, left bool,
) []Op {
	wTop := 0.0
	if top && sty.BorderTop.Style != cssDisplayNone && !sty.BorderTop.Transparent && borderPaint(sty.BorderTop) > 0 {
		wTop = e.scalePt(borderPaint(sty.BorderTop))
	}

	wRight := 0.0
	if right && sty.BorderRight.Style != cssDisplayNone && !sty.BorderRight.Transparent && borderPaint(sty.BorderRight) > 0 {
		wRight = e.scalePt(borderPaint(sty.BorderRight))
	}

	wBottom := 0.0
	if bottom && sty.BorderBottom.Style != cssDisplayNone && !sty.BorderBottom.Transparent &&
		borderPaint(sty.BorderBottom) > 0 {
		wBottom = e.scalePt(borderPaint(sty.BorderBottom))
	}

	wLeft := 0.0
	if left && sty.BorderLeft.Style != cssDisplayNone && !sty.BorderLeft.Transparent && borderPaint(sty.BorderLeft) > 0 {
		wLeft = e.scalePt(borderPaint(sty.BorderLeft))
	}

	mixed := wTop != wRight || wTop != wBottom || wTop != wLeft

	topInset := borderSideLineInset(mixed, sty.BorderTop.Style, LineInsetTop)
	rightInset := borderSideLineInset(mixed, sty.BorderRight.Style, LineInsetRight)
	bottomInset := borderSideLineInset(mixed, sty.BorderBottom.Style, LineInsetBottom)
	leftInset := borderSideLineInset(mixed, sty.BorderLeft.Style, LineInsetLeft)

	// Size the slice once for the active sides. Edge lengths passed to the
	// dashed splitter are at most wid/height, so bounding with those keeps the
	// single allocation an upper bound; the per-call growth fallback still
	// covers every other appendDashedLineSegments caller.
	capHint := 0
	if wTop > 0 {
		capHint += borderSideOpCount(wid, wTop, sty.BorderTop.Style)
	}

	if wRight > 0 {
		capHint += borderSideOpCount(height, wRight, sty.BorderRight.Style)
	}

	if wBottom > 0 {
		capHint += borderSideOpCount(wid, wBottom, sty.BorderBottom.Style)
	}

	if wLeft > 0 {
		capHint += borderSideOpCount(height, wLeft, sty.BorderLeft.Style)
	}

	ops := make([]Op, 0, capHint)

	if wTop > 0 {
		adjL := 0.0
		if wLeft > 0 && wLeft > wTop {
			adjL = (wLeft + wTop) / 2.0
		}
		adjR := 0.0
		if wRight > 0 && wRight > wTop {
			adjR = (wRight + wTop) / 2.0
		}
		topX := posX + adjL
		topW := wid - adjL - adjR
		if topW > 0 {
			ops = appendBorderLineOpsForSide(ops, topX, posY, topW, 0, wTop, sty.BorderTop.Style,
				sty.BorderTop.Color[0], sty.BorderTop.Color[1], sty.BorderTop.Color[2], topInset)
		}
	}

	if wRight > 0 {
		adjT := 0.0
		if wTop > 0 && wTop > wRight {
			adjT = (wTop + wRight) / 2.0
		}
		adjB := 0.0
		if wBottom > 0 && wBottom > wRight {
			adjB = (wBottom + wRight) / 2.0
		}
		rightY := posY + adjT
		rightH := height - adjT - adjB
		if rightH > 0 {
			ops = appendBorderLineOpsForSide(ops, posX+wid, rightY, 0, rightH, wRight, sty.BorderRight.Style,
				sty.BorderRight.Color[0], sty.BorderRight.Color[1], sty.BorderRight.Color[2], rightInset)
		}
	}

	if wBottom > 0 {
		adjL := 0.0
		if wLeft > 0 && wLeft > wBottom {
			adjL = (wLeft + wBottom) / 2.0
		}
		adjR := 0.0
		if wRight > 0 && wRight > wBottom {
			adjR = (wRight + wBottom) / 2.0
		}
		botX := posX + adjL
		botW := wid - adjL - adjR
		if botW > 0 {
			ops = appendBorderLineOpsForSide(ops, botX, posY+height, botW, 0, wBottom, sty.BorderBottom.Style,
				sty.BorderBottom.Color[0], sty.BorderBottom.Color[1], sty.BorderBottom.Color[2], bottomInset)
		}
	}

	if wLeft > 0 {
		adjT := 0.0
		if wTop > 0 && wTop > wLeft {
			adjT = (wTop + wLeft) / 2.0
		}
		adjB := 0.0
		if wBottom > 0 && wBottom > wLeft {
			adjB = (wBottom + wLeft) / 2.0
		}
		leftY := posY + adjT
		leftH := height - adjT - adjB
		if leftH > 0 {
			ops = appendBorderLineOpsForSide(ops, posX, leftY, 0, leftH, wLeft, sty.BorderLeft.Style,
				sty.BorderLeft.Color[0], sty.BorderLeft.Color[1], sty.BorderLeft.Color[2], leftInset)
		}
	}

	return ops
}

// borderSideLineInset returns the inward paint inset for one border side.
// Mixed-width frames inset every side so the wider strip owns the corner.
// Dashed and dotted sides always inset: their fragments sit centered in the
// strip instead of straddling the border-box edge, so the authored stroke
// width lands inside the box (Chrome's dotted geometry).
func borderSideLineInset(mixed bool, style string, flag uint8) uint8 {
	if mixed || isDashedOrDottedStyle(style) {
		return flag
	}

	return 0
}

func hasVerticalBorder(sty ResolvedStyle) bool {
	left := borderPaint(sty.BorderLeft) > 0 && sty.BorderLeft.Style != cssDisplayNone
	right := borderPaint(sty.BorderRight) > 0 && sty.BorderRight.Style != cssDisplayNone

	return left || right
}

const htmlFigure = "figure"

func isCaptionBox(caption *box) bool {
	if caption == nil || caption.node == nil || caption.style == nil {
		return false
	}

	return caption.node.Name == "figcaption" || caption.style.Display == displayTableCaption
}

func isCollapsedThumbPair(parent *html.Node, parentStyle, captionStyle *ResolvedStyle) bool {
	if parent == nil || parentStyle == nil || captionStyle == nil {
		return false
	}

	isFigure := parent.Name == htmlFigure || parentStyle.Display == displayTable
	if !isFigure || !hasVerticalBorder(*parentStyle) || !hasVerticalBorder(*captionStyle) {
		return false
	}

	if parentStyle.BorderCollapse == borderCollapseValue {
		return true
	}

	return borderPaint(parentStyle.BorderBottom) <= 0 && borderPaint(captionStyle.BorderTop) <= 0
}

// collapsedThumbCaption reports a MediaWiki-style figure/figcaption pair
// whose CSS is display:table + border-collapse (or matching open sides).
// Those sides must paint as one frame, not a second caption box.
func (e *engine) collapsedThumbCaption(caption *box) (*ResolvedStyle, bool) {
	if e == nil || !isCaptionBox(caption) {
		return nil, false
	}

	parent := caption.node.Parent
	if parent == nil {
		return nil, false
	}

	parentStyle := e.stylePtr(parent)
	if !isCollapsedThumbPair(parent, parentStyle, caption.style) {
		return nil, false
	}

	return parentStyle, true
}

// thumbImageInsideFigure reports an <img> whose nearest figure uses the
// collapsed thumb frame. Its left/right/top sit on the figure rails; only
// the bottom separator should paint.
func (e *engine) thumbImageInsideFigure(node *html.Node) bool {
	if e == nil || node == nil || node.Name != cssTagImg {
		return false
	}

	for parent := node.Parent; parent != nil; parent = parent.Parent {
		if parent.Name != htmlFigure {
			continue
		}

		for _, child := range parent.Children {
			if child != nil && child.Name == "figcaption" {
				captionBox := &box{node: child, style: e.stylePtr(child)} //nolint:exhaustruct // style probe only
				_, ok := e.collapsedThumbCaption(captionBox)

				return ok
			}
		}

		return false
	}

	return false
}

// chromeMustSpliceImmediately reports boxes whose chrome must land in e.ops
// during the build: sticky (StickyID stamp), fixed (Fixed stamp), and
// transform (op-range exclusive CTM stamp). Common static/relative boxes defer.
func chromeMustSpliceImmediately(st ResolvedStyle) bool {
	if st.HasTransform {
		return true
	}

	switch st.Position {
	case positionSticky, positionFixed:
		return true
	}

	return false
}

// prependChrome inserts background + border ops at insertAt so they paint
// under any content ops already appended for this box.
//
// Common path defers the splice until finalizeChrome (one linear merge).
// Sticky/fixed/transform keep an immediate splice so mid-build StickyID/Fixed
// stamps and transform exclusive ranges stay correct without re-derivation.
//
//nolint:cyclop,wsl,funlen // paint ordering and border geometry stay together
func (e *engine) prependChrome(insertAt int, boxNode *box, sty ResolvedStyle, posX, posY, width, height float64) {
	if e.noEmit {
		return
	}
	if isNeutralFrameSection(boxNode.node, sty) {
		sty.BorderTop = sty.BorderBottom
	}

	if overflowClipsPaint(sty.Overflow) && insertAt >= 0 && insertAt <= len(e.ops) {
		clipOpsSlice(e.ops[insertAt:], e.paddingBoxRect(posX, posY, width, height, sty))
	}

	// Keep descendant clipping above, including explicitly visible descendants.
	if hidesPaint(&sty) {
		return
	}

	canvasBG := e.isCanvasBackgroundBox(boxNode)

	var chrome []Op
	radii, radiiY := usedBorderRadiiXY(sty, width, height)
	radius := uniformRadius(radii)
	// Outset box-shadow paints behind the background so blur rings do not
	// cover the border box. Inset shadows must paint after the background
	// (CSS Backgrounds §7.1 / fixture-61 box-shadow-position), or the fill
	// hides them.
	chrome = e.appendBoxShadow(chrome, sty, posX, posY, width, height, radii, radiiY, false)

	shapeK, shaped := cornerShapePaintK(sty)

	var shapedOutline []CornerShapePoint
	if shaped && hasRoundedRadii(radii) {
		shapedOutline = cornerShapeOutlinePoints(posX, posY, width, height, radii, radiiY, shapeK)
	}

	// Border-shape outline replacement (border_shape_paint.go). A shaped
	// corner box keeps the corner-shape paint, so these ops are only used
	// when no corner is shaped.
	borderShapeFillOp, borderShapeBorderOp, borderShapeFill, borderShapeBorder := e.borderShapePaintOps(sty, posX, posY, width, height)

	if sty.BGColor[3] > 0 && e.backgroundPaintEnabled(&sty) {
		if shaped {
			if fillOp, ok := shapedFillOp(sty, posX, posY, width, height, radii, radiiY, shapeK, shapedOutline); ok {
				if canvasBG {
					fillOp.setCanvasBackground()
				}

				chrome = append(chrome, fillOp)
			}
		} else if borderShapeFill {
			if canvasBG {
				borderShapeFillOp.setCanvasBackground()
			}

			chrome = append(chrome, borderShapeFillOp)
		} else {
			bgOp := Op{ //nolint:exhaustruct // intentional zero fields
				Kind: OpFillRect, X: posX, Y: posY, W: width, H: height,
				R: sty.BGColor[0], G: sty.BGColor[1], B: sty.BGColor[2], Alpha: sty.BGColor[3], Radius: radius,
				RadiusTopLeft: radii[0], RadiusTopRight: radii[1], RadiusBottomRight: radii[2], RadiusBottomLeft: radii[3],
			}

			if canvasBG {
				bgOp.setCanvasBackground()
			}

			bgClip := strings.ToLower(strings.TrimSpace(sty.BackgroundClip))
			if bgClip == "content-box" || bgClip == "padding-box" {
				cx, cy, cw, ch := resolveBackgroundClipBox(sty, posX, posY, width, height)
				clip := clipRect{x: cx, y: cy, w: cw, h: ch}
				if !clip.empty() {
					clipRectOp(&bgOp, clip)
					if bgOp.W > 0 && bgOp.H > 0 {
						chrome = append(chrome, bgOp)
					}
				}
			} else {
				chrome = append(chrome, bgOp)
			}
		}
	}
	bgImageStart := len(chrome)
	chrome = e.appendBackgroundImage(chrome, sty, posX, posY, width, height)

	if canvasBG {
		for i := bgImageStart; i < len(chrome); i++ {
			chrome[i].setCanvasBackground()
		}
	}

	chrome = e.appendBoxShadow(chrome, sty, posX, posY, width, height, radii, radiiY, true)

	borderStart := len(chrome)
	clipValues := BorderClipStyleOf(&sty)

	if sty.BorderImageSource != "" {
		chrome = e.appendBorderImage(chrome, sty, posX, posY, width, height)
	} else if sty.MaskBorderSource != "" && !maskBorderGroupApplies(sty) {
		chrome = e.appendMaskBorderFrame(
			chrome, sty, sty.MaskBorderSource, sty.MaskBorderSlice,
			sty.MaskBorderWidth, sty.MaskBorderOutset, sty.MaskBorderRepeat,
			posX, posY, width, height,
		)
	} else if clipValues.Active() {
		// Clipped edges paint square lines so ClipBorderOps can cut
		// them; rounded stroke rects have no line segments to clip.
		chrome = append(chrome, e.collapsedOrFullBorderOps(boxNode, sty, posX, posY, width, height)...)
	} else {
		switch {
		// Shaped outline replaces the stroke only for a uniform solid
		// border (upstream corner_shape_paint.go: differing side width,
		// color, or style keeps borderHandled false). Mixed sides keep
		// the round base stroke plus masked overlays below, dashed and
		// dotted sides keep their segmented lines, and masked accent
		// ops (roundedTopPath and kin) stay round.
		case shaped && len(shapedOutline) > 0 && uniformRoundedBorder(sty) &&
			!sty.BorderTop.Transparent && borderPaint(sty.BorderTop) > 0:
			chrome = append(chrome, e.shapedBorderOps(sty, posX, posY, width, height, shapedOutline)...)
		case borderShapeBorder && !shaped:
			chrome = append(chrome, borderShapeBorderOp)
		case hasRoundedRadii(radii) && roundedSolidBorder(sty):
			chrome = append(chrome, e.roundedBorderOps(sty, posX, posY, width, height, radii)...)
		case hasRoundedRadii(radii) && roundedAccentBorder(sty):
			chrome = append(chrome, e.roundedAccentBorderOps(sty, posX, posY, width, height, radii)...)
		case hasRoundedRadii(radii) && uniformRoundedDashedBorder(sty):
			chrome = append(chrome, e.roundedDashedBorderOps(sty, posX, posY, width, height, radii)...)
		default:
			chrome = append(chrome, e.collapsedOrFullBorderOps(boxNode, sty, posX, posY, width, height)...)
		}
	}
	if clipValues.Active() && sty.BorderImageSource == "" &&
		(sty.MaskBorderSource == "" || maskBorderGroupApplies(sty)) {
		clipped := ClipBorderOps(chrome[borderStart:], clipValues, &sty, posX, posY, width, height)
		chrome = append(chrome[:borderStart], clipped...)
	}

	if boxNode != nil && outlinePaints(&sty) {
		effW, _ := effectiveOutline(&sty)
		boxNode.outlineInflate = e.scalePt(outlineInflate(effW, sty.OutlineOffset))
	}
	chrome = append(chrome, e.outlineOps(&sty, posX, posY, width, height)...)
	stampOpRadiiY(chrome, radiiY)
	if len(chrome) == 0 {
		return
	}

	for i := range chrome {
		chrome[i].bindEmptyExtra()
		chrome[i].ZIndex = opZIndex(e.zIndex)
		chrome[i].ZIndexSet = e.zIndexSet
		chrome[i].Positioned = e.positioned
		chrome[i].PositionedSeq = opSeq(e.posSeq)
		chrome[i].stampStackCtx(e)
		if e.blendGroup != nil {
			chrome[i].setBlendGroup(e.blendGroup)
		} else if chrome[i].BlendMode == "" || chrome[i].BlendMode == blendNormal {
			chrome[i].setBlendMode(e.blendMode)
		}
	}

	if !chromeMustSpliceImmediately(sty) {
		e.deferredChrome = append(e.deferredChrome, chromeEntry{at: insertAt, ops: chrome, b: boxNode})

		return
	}
	// Immediate splice (sticky/fixed/transform).
	tail := append([]Op(nil), e.ops[insertAt:]...)
	e.ops = e.ops[:insertAt]
	e.ops = append(e.ops, chrome...)
	e.ops = append(e.ops, tail...)
	// Keep deferred insert indices valid after this mid-build splice.
	n := len(chrome)

	for i := range e.deferredChrome {
		if e.deferredChrome[i].at >= insertAt {
			e.deferredChrome[i].at += n
		}
	}
}

// collapsedOrFullBorderOps paints a single joined frame for a collapsed
// figure/figcaption thumb: the figure already owns the vertical rails, so the
// caption emits only the closing bottom edge at the figure's border-box width.
func (e *engine) collapsedOrFullBorderOps(
	boxNode *box, sty ResolvedStyle, posX, posY, width, height float64,
) []Op {
	parentStyle, ok := e.collapsedThumbCaption(boxNode)
	if !ok {
		return e.borderOps(sty, posX, posY, width, height)
	}

	padL := e.scalePt(parentStyle.PaddingLeft + parentStyle.BorderLeft.Width)
	padR := e.scalePt(parentStyle.PaddingRight + parentStyle.BorderRight.Width)

	return e.borderOpsSides(sty, posX-padL, posY, width+padL+padR, height, false, false, true, false)
}

// isNeutralFrameSection recognizes a generic frame pattern rather than a
// fixture ID or literal text: a section with a solid, neutral outer border
// keeps its top edge consistent with its bottom edge across page fragments.
//
//nolint:wsl // generic frame checks remain adjacent to their border gates.
func isNeutralFrameSection(node *html.Node, sty ResolvedStyle) bool {
	if node == nil || node.Name != htmlSection {
		return false
	}
	if sty.BorderTop.Style != solidKeyword || sty.BorderBottom.Style != solidKeyword {
		return false
	}

	return nearlyEqual(sty.BorderTop.Width, sty.BorderBottom.Width)
}

func uniformRadius(radii [4]float64) float64 {
	if radii[0] == radii[1] && radii[1] == radii[2] && radii[2] == radii[3] {
		return radii[0]
	}

	return 0
}

func hasRoundedRadii(radii [4]float64) bool {
	for _, radius := range radii {
		if radius > 0 {
			return true
		}
	}

	return false
}

func uniformRoundedBorder(sty ResolvedStyle) bool {
	top := sty.BorderTop

	return top.Width > 0 && top.Style == solidKeyword &&
		top == sty.BorderRight && top == sty.BorderBottom && top == sty.BorderLeft
}

// cornerShapeOutlineCap bounds one traced outline: four corners, each
// contributing at most cornerShapeSegments+1 points (the two edge
// points plus seven interior samples for a finite non-bevel K; bevel,
// square, and notch contribute fewer). Pre-sizing to the cap keeps the
// trace to one allocation per shaped box.
const cornerShapeOutlineCap = 4 * (cornerShapeSegments + 1)

// cornerShapePaintK returns the per-corner K values in top-left,
// top-right, bottom-right, bottom-left order and whether any corner is
// non-round. The zero style carries K=0 with empty keywords (bevel by
// value, unset by intent); the cascade always stores a keyword beside
// K, so an all-empty keyword set reads as round and never diverts a
// hand-built or sentinel style onto the shaped path.
func cornerShapePaintK(sty ResolvedStyle) ([4]float64, bool) {
	shapeK := [4]float64{
		sty.CornerShapeTopLeft, sty.CornerShapeTopRight,
		sty.CornerShapeBottomRight, sty.CornerShapeBottomLeft,
	}
	if CornerShapeIsRound(shapeK) {
		return shapeK, false
	}

	keywords := [4]string{
		sty.CornerShapeTopLeftKeyword, sty.CornerShapeTopRightKeyword,
		sty.CornerShapeBottomRightKeyword, sty.CornerShapeBottomLeftKeyword,
	}

	for _, keyword := range keywords {
		if keyword != "" {
			return shapeK, true
		}
	}

	return shapeK, false
}

// cornerShapeOutlinePoints traces the shaped outer outline of one box
// into a pre-sized slice. Radii are the used border radii for the box;
// AppendCornerShapeOutline clamps them per corner.
func cornerShapeOutlinePoints(
	posX, posY, width, height float64,
	radii, radiiY [4]float64, shapeK [4]float64,
) []CornerShapePoint {
	if !(width > 0 && height > 0) {
		return nil
	}

	points := make([]CornerShapePoint, 0, cornerShapeOutlineCap)

	return AppendCornerShapeOutline(points, posX, posY, width, height, radii, radiiY, shapeK)
}

// shapedFillOp builds the shaped background fill replacing the radiused
// OpFillRect. The fill box follows the same background-clip rule as the
// round fill: content-box and padding-box clip the fill box (traced on
// the clipped box with the border-box radii clamped into it), any other
// value keeps the border box and reuses borderOutline. Radius fields
// stay zero; the baked points replace the ellipse at paint.
func shapedFillOp(
	sty ResolvedStyle, posX, posY, width, height float64,
	radii, radiiY [4]float64, shapeK [4]float64, borderOutline []CornerShapePoint,
) (Op, bool) {
	fillOp := Op{ //nolint:exhaustruct // intentional zero fields
		Kind: OpFillRect, X: posX, Y: posY, W: width, H: height,
		R: sty.BGColor[0], G: sty.BGColor[1], B: sty.BGColor[2], Alpha: sty.BGColor[3],
	}

	bgClip := strings.ToLower(strings.TrimSpace(sty.BackgroundClip))
	if bgClip == "content-box" || bgClip == "padding-box" {
		cx, cy, cw, ch := resolveBackgroundClipBox(sty, posX, posY, width, height)
		clip := clipRect{x: cx, y: cy, w: cw, h: ch}
		if clip.empty() {
			return Op{}, false //nolint:exhaustruct // empty sentinel with ok=false
		}

		clipRectOp(&fillOp, clip)
	}

	if fillOp.W <= 0 || fillOp.H <= 0 {
		return Op{}, false //nolint:exhaustruct // empty sentinel with ok=false
	}

	points := borderOutline
	if fillOp.X != posX || fillOp.Y != posY || fillOp.W != width || fillOp.H != height || len(points) == 0 {
		points = cornerShapeOutlinePoints(fillOp.X, fillOp.Y, fillOp.W, fillOp.H, radii, radiiY, shapeK)
	}

	if len(points) == 0 {
		return Op{}, false //nolint:exhaustruct // empty sentinel with ok=false
	}

	fillOp.setPathPoints(points)

	return fillOp, true
}

// shapedBorderOps builds the shaped uniform-border stroke replacing the
// rounded OpStrokeRect. The caller gates on a uniform solid border, so
// one outline stroke paints all four sides with the shared side color
// and width; radius fields stay zero.
func (e *engine) shapedBorderOps(
	sty ResolvedStyle, posX, posY, width, height float64, outline []CornerShapePoint,
) []Op {
	if len(outline) == 0 {
		return nil
	}

	base := sty.BorderTop
	borderOp := Op{ //nolint:exhaustruct // intentional zero fields
		Kind: OpStrokeRect, X: posX, Y: posY, W: width, H: height,
		R: base.Color[0], G: base.Color[1], B: base.Color[2], Width: e.scalePt(borderPaint(base)),
	}
	borderOp.setPathPoints(outline)

	return []Op{borderOp}
}

func roundedSolidBorder(sty ResolvedStyle) bool {
	return sty.BorderTop.Width > 0 && sty.BorderRight.Width > 0 &&
		sty.BorderBottom.Width > 0 && sty.BorderLeft.Width > 0 &&
		sty.BorderTop.Style == solidKeyword && sty.BorderRight.Style == solidKeyword &&
		sty.BorderBottom.Style == solidKeyword && sty.BorderLeft.Style == solidKeyword
}

func roundedAccentBorder(sty ResolvedStyle) bool {
	return (sty.BorderTop.Width > 0 && sty.BorderTop.Style == solidKeyword) ||
		(sty.BorderRight.Width > 0 && sty.BorderRight.Style == solidKeyword) ||
		(sty.BorderBottom.Width > 0 && sty.BorderBottom.Style == solidKeyword) ||
		(sty.BorderLeft.Width > 0 && sty.BorderLeft.Style == solidKeyword)
}

func squareSideBorderRadii(side border, radii [4]float64, left bool) [4]float64 {
	const radiusWidthSlack = 0.25
	if left {
		if radii[0] <= borderPaint(side)+radiusWidthSlack && radii[3] <= borderPaint(side)+radiusWidthSlack {
			return [4]float64{}
		}

		return radii
	}

	if radii[1] <= borderPaint(side)+radiusWidthSlack && radii[2] <= borderPaint(side)+radiusWidthSlack {
		return [4]float64{}
	}

	return radii
}

// roundedBorderOps keeps the rounded outer geometry for a solid border whose
// sides differ in width or color. The base stroke supplies the corner arcs;
// differing sides are overlaid as masked OpStrokeRect sides so accent rails
// keep corner arcs without a second imageout OpLine rewrite.
func (e *engine) roundedBorderOps(
	sty ResolvedStyle, posX, posY, width, height float64, radii [4]float64,
) []Op {
	// Use the bottom side as the base geometry. CSS frequently uses an
	// accented top rail (for example the architecture pipeline cards); using
	// BorderTop here would spread that accent across the rounded stroke on all
	// four sides before the per-side overlays are painted.
	base := sty.BorderBottom
	var ops []Op
	if !base.Transparent {
		ops = append(ops, Op{ //nolint:exhaustruct // intentional zero fields
			Kind: OpStrokeRect, X: posX, Y: posY, W: width, H: height,
			R: base.Color[0], G: base.Color[1], B: base.Color[2], Width: e.scalePt(borderPaint(base)),
			Radius: uniformRadius(radii), RadiusTopLeft: radii[0], RadiusTopRight: radii[1],
			RadiusBottomRight: radii[2], RadiusBottomLeft: radii[3],
		})
	}

	type mixedSide struct {
		border border
		mask   uint8
	}

	sides := []mixedSide{
		{border: sty.BorderTop, mask: StrokeMaskTop},
		{border: sty.BorderRight, mask: StrokeMaskRight},
		{border: sty.BorderBottom, mask: StrokeMaskBottom},
		{border: sty.BorderLeft, mask: StrokeMaskLeft},
	}

	for _, side := range sides {
		if side.border == base || side.border.Style != solidKeyword || side.border.Transparent {
			continue
		}

		sideRadii := radii
		if side.mask == StrokeMaskLeft || side.mask == StrokeMaskRight {
			sideRadii = squareSideBorderRadii(side.border, radii, side.mask == StrokeMaskLeft)
		}

		ops = append(ops, Op{ //nolint:exhaustruct // intentional zero fields
			Kind: OpStrokeRect, X: posX, Y: posY, W: width, H: height,
			R: side.border.Color[0], G: side.border.Color[1], B: side.border.Color[2],
			Width: e.scalePt(borderPaint(side.border)), Radius: uniformRadius(sideRadii),
			RadiusTopLeft: sideRadii[0], RadiusTopRight: sideRadii[1],
			RadiusBottomRight: sideRadii[2], RadiusBottomLeft: sideRadii[3],
			StrokeMask: side.mask,
		})
	}

	return ops
}

// roundedAccentBorderOps keeps a solid accent rail curved when the remaining
// border sides are absent or use dotted/dashed styles.
// Solid remnant sides use StrokeMask* overlays; dashed/dotted sides stay as
// segmented OpLines that stop at the corner radii.
func (e *engine) roundedAccentBorderOps(
	sty ResolvedStyle,
	posX, posY, width, height float64,
	radii [4]float64,
) []Op {
	var ops []Op

	appendSolidMask := func(side border, mask uint8, sideRadii [4]float64) {
		if side.Transparent || borderPaint(side) <= 0 || side.Style != solidKeyword {
			return
		}

		ops = append(ops, Op{ //nolint:exhaustruct // intentional zero fields
			Kind: OpStrokeRect, X: posX, Y: posY, W: width, H: height,
			R: side.Color[0], G: side.Color[1], B: side.Color[2],
			Width: e.scalePt(borderPaint(side)), Radius: uniformRadius(sideRadii),
			RadiusTopLeft: sideRadii[0], RadiusTopRight: sideRadii[1],
			RadiusBottomRight: sideRadii[2], RadiusBottomLeft: sideRadii[3],
			StrokeMask: mask,
		})
	}

	appendDashedSide := func(sideX, sideY, sideW, sideH float64, side border) {
		if side.Transparent || borderPaint(side) <= 0 || side.Style == solidKeyword {
			return
		}

		ops = appendBorderLineOps(
			ops, sideX, sideY, sideW, sideH,
			e.scalePt(borderPaint(side)), side.Style,
			side.Color[0], side.Color[1], side.Color[2],
		)
	}

	rightRadii := squareSideBorderRadii(sty.BorderRight, radii, false)
	leftRadii := squareSideBorderRadii(sty.BorderLeft, radii, true)
	appendSolidMask(sty.BorderTop, StrokeMaskTop, radii)
	appendSolidMask(sty.BorderRight, StrokeMaskRight, rightRadii)
	appendSolidMask(sty.BorderBottom, StrokeMaskBottom, radii)
	appendSolidMask(sty.BorderLeft, StrokeMaskLeft, leftRadii)

	appendDashedSide(posX+radii[0], posY, math.Max(width-radii[0]-radii[1], 0), 0, sty.BorderTop)
	appendDashedSide(posX+width, posY+radii[1], 0, math.Max(height-radii[1]-radii[2], 0), sty.BorderRight)
	appendDashedSide(posX+radii[3], posY+height, math.Max(width-radii[3]-radii[2], 0), 0, sty.BorderBottom)
	appendDashedSide(posX, posY+radii[0], 0, math.Max(height-radii[0]-radii[3], 0), sty.BorderLeft)

	return ops
}

// finalizeChrome merges deferred background/border ops into e.ops in one
// linear pass and reindexes box op ranges. Paint order for multiple entries
// at the same index follows document order (ancestors before descendants,
// earlier siblings before later ones).
func (e *engine) finalizeChrome(root *box) {
	e.addBorderBoundary(root)

	if len(e.deferredChrome) > 0 {
		entries := e.deferredChrome
		e.deferredChrome = nil

		out, oldToNew, ownerChrome := mergeDeferredChrome(e.ops, entries, boxPreorder(root))

		e.ops = out

		// Remap content op ranges, expand owners with their chrome, then union
		// parent ranges over children so ancestor ranges still cover nested chrome.
		remapBoxRangesWithChrome(root, oldToNew, ownerChrome)
		unionChildOpRanges(root)

		// Deferred chrome under sticky ancestors never received StickyID at build
		// time; re-stamp from the box tree. Fixed content already marked Fixed -
		// expand Fixed onto chrome in the same range when any op is Fixed.
		restampStickyFixed(root, e.ops)
	}

	// Filtered backdrop rasters splice in after chrome ranges are final
	// and before overflow clips run, so clips see the raster too.
	e.applyBackdropFilters(root)

	e.applyOverflowClips(root)
}

// chromeSpan is an inclusive op range owned by one box's chrome.
type chromeSpan struct{ start, end int }

// mergeDeferredChrome splices deferred background/border ops into oldOps in
// one linear pass. Paint order for multiple entries at the same index follows
// document order (ancestors before descendants, earlier siblings before later
// ones) so sibling op ranges stay disjoint. The merged sequence is built
// backwards so spare capacity in oldOps is reused in place when it fits;
// otherwise one exact-sized list is allocated.
func mergeDeferredChrome(
	oldOps []Op, entries []chromeEntry, paintOrder map[*box]int,
) ([]Op, []int, map[*box]chromeSpan) {
	// Sort by insert index ascending; within one index, document order keeps
	// an outer box under its descendants without letting a later sibling's
	// chrome splice ahead of an earlier sibling's.
	type indexed struct {
		ord int
		ent chromeEntry
	}

	order := make([]indexed, len(entries))
	for i, ent := range entries {
		order[i] = indexed{ord: i, ent: ent}
	}

	sort.SliceStable(order, func(i, j int) bool {
		if order[i].ent.at != order[j].ent.at {
			return order[i].ent.at < order[j].ent.at
		}

		ri, iRanked := paintOrder[order[i].ent.b]
		rj, jRanked := paintOrder[order[j].ent.b]

		if iRanked && jRanked && ri != rj {
			return ri < rj
		}
		// Same box (or a box outside the tree): later register paints first,
		// which keeps an outer entry under its inner entries.
		return order[i].ord > order[j].ord
	})

	totalChrome := 0
	for _, it := range order {
		totalChrome += len(it.ent.ops)
	}

	// Fill the merged list backwards: the forward sequence is
	// [chrome at idx][oldOps[idx]] per index plus a trailing chrome block, so
	// walking backwards writes old ops first, then the chrome block that
	// precedes each one. Spare capacity in oldOps is used in place; otherwise
	// one exact-sized list is allocated (no append growth).
	need := len(oldOps) + totalChrome

	var out []Op
	if cap(oldOps)-len(oldOps) >= totalChrome {
		out = oldOps[:need]
	} else {
		out = make([]Op, need)
	}

	oldToNew := make([]int, len(oldOps))
	ownerChrome := map[*box]chromeSpan{}
	write := need

	// Trailing chrome lands after every old op: entries whose at is past the
	// last op. A negative at is unreachable by the forward cursor and blocks it
	// for the rest of the walk, so then every entry becomes trailing.
	firstTrailing := len(order)
	for firstTrailing > 0 && order[firstTrailing-1].ent.at >= len(oldOps) {
		firstTrailing--
	}

	if len(order) > 0 && order[0].ent.at < 0 {
		firstTrailing = 0
	}

	oidx := len(order) - 1
	for oidx >= firstTrailing {
		ent := order[oidx].ent
		start := write - len(ent.ops)
		copy(out[start:], ent.ops)
		recordOwnerChrome(ownerChrome, ent.b, start, write-1)

		write = start
		oidx--
	}

	for idx := len(oldOps) - 1; idx >= 0; idx-- {
		write--
		out[write] = oldOps[idx]
		oldToNew[idx] = write

		for oidx >= 0 && order[oidx].ent.at == idx {
			ent := order[oidx].ent
			start := write - len(ent.ops)
			copy(out[start:], ent.ops)
			recordOwnerChrome(ownerChrome, ent.b, start, write-1)

			write = start
			oidx--
		}
	}

	return out, oldToNew, ownerChrome
}

// boxPreorder ranks every box in document (preorder) order so deferred chrome
// entries that share an insertion index splice in document order: ancestors
// before descendants, earlier siblings before later ones. Registration order
// alone reverses unrelated siblings at a shared index, which let a later
// section's chrome splice ahead of an earlier section's subtree and left the
// earlier section's op range covering the later chrome (Chrome Flex sections
// 11-13: the later overflow clips then deactivated the earlier fills).
func boxPreorder(root *box) map[*box]int {
	ranks := make(map[*box]int)

	rank := 0

	var walk func(b *box)

	walk = func(b *box) {
		if b == nil {
			return
		}

		ranks[b] = rank
		rank++

		for _, child := range b.children {
			walk(child)
		}
	}

	walk(root)

	return ranks
}

// recordOwnerChrome widens the chrome op span recorded for a box so a later
// (outer) entry keeps the owner's range covering all of its chrome.
func recordOwnerChrome(ownerChrome map[*box]chromeSpan, boxNode *box, start, endIdx int) {
	if boxNode == nil || endIdx < start {
		return
	}

	if prev, ok := ownerChrome[boxNode]; ok {
		if start < prev.start {
			prev.start = start
		}

		if endIdx > prev.end {
			prev.end = endIdx
		}

		ownerChrome[boxNode] = prev

		return
	}

	ownerChrome[boxNode] = chromeSpan{start: start, end: endIdx}
}

// remapBoxRangesWithChrome rewrites box op ranges through the old→new index
// map, then expands each owner with its recorded chrome span.
func remapBoxRangesWithChrome(root *box, oldToNew []int, ownerChrome map[*box]chromeSpan) {
	var remap func(b *box)
	remap = func(boxNode *box) {
		if boxNode == nil {
			return
		}

		if boxNode.opEnd >= boxNode.opStart && boxNode.opStart >= 0 && boxNode.opEnd < len(oldToNew) {
			boxNode.opStart = oldToNew[boxNode.opStart]
			boxNode.opEnd = oldToNew[boxNode.opEnd]
		}

		if span, ok := ownerChrome[boxNode]; ok {
			mergeOwnerChromeSpan(boxNode, span)
		}

		for _, child := range boxNode.children {
			remap(child)
		}
	}
	remap(root)
}

// mergeOwnerChromeSpan unions a box's content range with its chrome span.
func mergeOwnerChromeSpan(boxNode *box, span chromeSpan) {
	if boxNode.opEnd < boxNode.opStart {
		boxNode.opStart, boxNode.opEnd = span.start, span.end

		return
	}

	if span.start < boxNode.opStart {
		boxNode.opStart = span.start
	}

	if span.end > boxNode.opEnd {
		boxNode.opEnd = span.end
	}
}

// unionChildOpRanges widens every box range over its children's ranges so
// ancestor ranges still cover nested chrome.
func unionChildOpRanges(root *box) {
	var unionChildren func(b *box)
	unionChildren = func(boxNode *box) {
		if boxNode == nil {
			return
		}

		for _, child := range boxNode.children {
			unionChildren(child)

			if child.opEnd < child.opStart {
				continue
			}

			if boxNode.opEnd < boxNode.opStart {
				boxNode.opStart, boxNode.opEnd = child.opStart, child.opEnd

				continue
			}

			if child.opStart < boxNode.opStart {
				boxNode.opStart = child.opStart
			}

			if child.opEnd > boxNode.opEnd {
				boxNode.opEnd = child.opEnd
			}
		}
	}
	unionChildren(root)
}

// restampStickyFixed re-applies StickyID from sticky boxes and expands Fixed
// onto the full op range when the box was viewport-fixed (any op already Fixed).
func restampStickyFixed(boxNode *box, ops []Op) {
	if boxNode == nil {
		return
	}

	reapplyStickyID(boxNode, ops)
	expandFixedOps(boxNode, ops)

	for _, c := range boxNode.children {
		restampStickyFixed(c, ops)
	}
}

// reapplyStickyID stamps StickyID onto a sticky box's whole op range.
func reapplyStickyID(boxNode *box, ops []Op) {
	if !boxNode.sticky || boxNode.stickyID == 0 || boxNode.opEnd < boxNode.opStart || boxNode.opStart < 0 {
		return
	}

	for i := boxNode.opStart; i <= boxNode.opEnd && i < len(ops); i++ {
		ops[i].StickyID = boxNode.stickyID
	}
}

// expandFixedOps spreads the Fixed mark over a viewport-fixed box's op range
// when any op in it is already Fixed (chrome added after build is included).
func expandFixedOps(boxNode *box, ops []Op) {
	if boxNode.style.Position != positionFixed || boxNode.opEnd < boxNode.opStart || boxNode.opStart < 0 {
		return
	}

	hasFixed := false

	for i := boxNode.opStart; i <= boxNode.opEnd && i < len(ops); i++ {
		if ops[i].Fixed {
			hasFixed = true

			break
		}
	}

	if !hasFixed {
		return
	}

	for i := boxNode.opStart; i <= boxNode.opEnd && i < len(ops); i++ {
		ops[i].Fixed = true
	}
}

// contentBox returns the content-box origin and width for a border box.
// Single home for "content = border-box − scaled padding − scaled border".

// borderStyleDouble is the border-style value drawn as two thin parallel lines.
const borderStyleDouble = "double"

// paintedBorderStyle reports the border styles the engine draws. The 3D styles
// (groove, ridge, inset, outset) fall back to a solid line.
func paintedBorderStyle(style string) bool {
	switch style {
	case solidKeyword, borderStyleDashed, borderStyleDotted, borderStyleDouble,
		"groove", "ridge", "inset", outsetKeyword:
		return true
	default:
		return false
	}
}

// appendDoubleBorderSegments draws a double border edge as two lines, each a
// third of the width, with a gap of a third between them. Edges narrower than
// three device units cannot show a gap, so they stay one solid line.
func appendDoubleBorderSegments(
	dst []GridSeg, posX, posY, boxW, boxH, width float64, red, green, blue float64,
) []GridSeg {
	const minDoubleWidth = 3.0

	if width < minDoubleWidth*0.5 {
		return append(dst, GridSeg{X: posX, Y: posY, W: boxW, H: boxH, Width: width, R: red, G: green, B: blue})
	}

	third := width / minDoubleWidth

	if boxW > 0 && boxH == 0 { // horizontal edge: offset the lines in y
		return append(dst,
			GridSeg{X: posX, Y: posY - third, W: boxW, H: boxH, Width: third, R: red, G: green, B: blue},
			GridSeg{X: posX, Y: posY + third, W: boxW, H: boxH, Width: third, R: red, G: green, B: blue})
	}

	return append(dst, // vertical edge: offset the lines in x
		GridSeg{X: posX - third, Y: posY, W: boxW, H: boxH, Width: third, R: red, G: green, B: blue},
		GridSeg{X: posX + third, Y: posY, W: boxW, H: boxH, Width: third, R: red, G: green, B: blue})
}
