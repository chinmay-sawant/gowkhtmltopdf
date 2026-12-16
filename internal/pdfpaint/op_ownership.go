package pdfpaint

import "math"

// opOwnerPhase selects the position tolerance a pagination pass uses when it
// asks whether an op paints a box's own chrome.
type opOwnerPhase int

const (
	// opOwnerChrome classifies ink during chrome repair.
	opOwnerChrome opOwnerPhase = iota
	// opOwnerClip classifies paint during overflow clipping.
	opOwnerClip
	// opOwnerSeal classifies chrome during sticky-section sealing.
	opOwnerSeal
)

// opOwnerTolerance is the position tolerance each pass accepted before the
// predicates were unified: chrome repair and clipping used layout epsilon,
// the sticky seal used 1pt.
func opOwnerTolerance(phase opOwnerPhase) float64 {
	if phase == opOwnerSeal {
		return 1
	}

	return layoutCoordEpsilon
}

// opOwnedBy reports whether op paints boxNode's own frame chrome rather than
// its content: the border-box rect or a page fragment of it, a straight or
// masked border side, an outline stroke, or a box-shadow layer. Chrome
// repair, overflow clipping, and sticky-section sealing all route through
// this one predicate; before the unification only clipping knew outline
// shapes, so an outline counted as content ink and stretched the box.
func opOwnedBy(oper *Op, boxNode *box, phase opOwnerPhase) bool {
	if oper == nil || boxNode == nil {
		return false
	}

	if oper.Kind == OpGridRun {
		// Loop directly instead of through forEachLine: a closure call
		// makes every expanded line escape to the heap.
		for idx := range oper.Grid.Segs {
			line := oper.Grid.asLine(oper, idx)
			if opLineOwnedBy(&line, boxNode, phase) {
				return true
			}
		}

		return false
	}

	return opLineOwnedBy(oper, boxNode, phase)
}

// opLineOwnedBy is opOwnedBy for a single non-grid op. It is separate from
// opOwnedBy so the grid loop does not recurse: recursion made each expanded
// line escape to the heap.
func opLineOwnedBy(oper *Op, boxNode *box, phase opOwnerPhase) bool {
	switch oper.Kind {
	case OpFillRect, OpStrokeRect:
		return opOwnsBoxPaint(oper, boxNode, phase)
	case OpLine:
		if opOwnsBoxSide(oper, boxNode, phase) {
			return true
		}

		return opOwnsBoxOutline(oper, boxNode)
	case OpUnknown, OpGridRun, OpText, OpImage, OpLinkURI, OpBullet, opKindNoop:
		return false
	}

	return false
}

// opOwnsBoxPaint reports whether a fill or stroke paints the box's own frame
// chrome: its rect, a shadow layer, a masked side, or the outline.
func opOwnsBoxPaint(oper *Op, boxNode *box, phase opOwnerPhase) bool {
	if opOwnsBoxRect(oper, boxNode, phase) || opOwnsBoxShadow(oper, boxNode, phase) {
		return true
	}

	if oper.Kind == OpStrokeRect && oper.StrokeMask != 0 {
		return opOwnsBoxSide(oper, boxNode, phase) || opOwnsBoxOutline(oper, boxNode)
	}

	return opOwnsBoxOutline(oper, boxNode)
}

// opOwnsBoxRect reports a fill/stroke of the box frame. Chrome repair also
// accepts page-split fragments; the seal accepts page fragments whose Y sits
// inside the box; overflow clipping keeps the exact-frame rule.
func opOwnsBoxRect(oper *Op, boxNode *box, phase opOwnerPhase) bool {
	if oper.Kind != OpFillRect && oper.Kind != OpStrokeRect {
		return false
	}

	tol := opOwnerTolerance(phase)
	if math.Abs(oper.X-boxNode.x) > tol || math.Abs(oper.W-boxNode.w) > tol {
		return false
	}

	exact := math.Abs(oper.Y-boxNode.y) <= tol && math.Abs(oper.H-boxNode.height) <= tol

	switch phase {
	case opOwnerClip:
		return exact
	case opOwnerSeal:
		// The section box height can be stale by the time a page-leading
		// fragment is repaired; the caller matches X/W and color, so a shape
		// with the right frame is owned regardless of Y.
		return true
	case opOwnerChrome:
		return opOwnsChromeRectFragment(oper, boxNode, exact, tol)
	}

	return false
}

// opOwnsChromeRectFragment reports whether a fill or stroke of the box frame
// stays inside the box vertically: chrome repair also accepts page-split
// fragments that start above the box but end within it.
func opOwnsChromeRectFragment(oper *Op, boxNode *box, exact bool, tol float64) bool {
	if exact {
		return true
	}

	return oper.Y >= boxNode.y-tol && oper.Y+oper.H <= boxNode.y+boxNode.height+1
}

// opOwnsBoxSide reports a straight or masked border side. Chrome repair keeps
// its border-existing and dash-shape checks; clipping and sealing match edge
// proximity and overlap.
func opOwnsBoxSide(oper *Op, boxNode *box, phase opOwnerPhase) bool {
	tol := opOwnerTolerance(phase)
	if opIsVerticalSide(oper) {
		return opOwnsVerticalSide(oper, boxNode, phase, tol)
	}

	return opOwnsHorizontalSide(oper, boxNode, phase, tol)
}

// opIsVerticalSide reports whether oper draws a vertical rail: a zero-width
// line or a masked left or right stroke.
func opIsVerticalSide(oper *Op) bool {
	if oper.Kind == OpLine && oper.W == 0 {
		return true
	}

	return oper.Kind == OpStrokeRect &&
		(oper.StrokeMask == StrokeMaskLeft || oper.StrokeMask == StrokeMaskRight)
}

// opOwnsVerticalSide reports a vertical rail on the box's left or right edge.
func opOwnsVerticalSide(oper *Op, boxNode *box, phase opOwnerPhase, tol float64) bool {
	if oper.H <= 0 {
		return false
	}

	onLeft := math.Abs(oper.X-boxNode.x) <= tol
	onRight := math.Abs(oper.X-(boxNode.x+boxNode.w)) <= tol

	if !onLeft && !onRight {
		return false
	}

	// The seal matches rails by edge and color; its target box height can be
	// stale after pagination, so no vertical overlap check.
	if phase == opOwnerSeal {
		return true
	}

	if oper.Y > boxNode.y+boxNode.height+tol || oper.Y+oper.H < boxNode.y-tol {
		return false
	}

	if phase != opOwnerChrome {
		return true
	}

	return chromeVerticalBorderExists(oper, boxNode, onLeft, onRight)
}

// opOwnsHorizontalSide reports a horizontal rail on the box's top or bottom
// edge.
func opOwnsHorizontalSide(oper *Op, boxNode *box, phase opOwnerPhase, tol float64) bool {
	if oper.Kind != OpLine || oper.H != 0 || oper.W <= 0 {
		return false
	}

	onTop := math.Abs(oper.Y-boxNode.y) <= tol
	onBottom := math.Abs(oper.Y-(boxNode.y+boxNode.height)) <= tol

	if !onTop && !onBottom {
		return false
	}

	if oper.X+oper.W < boxNode.x-tol || oper.X > boxNode.x+boxNode.w+tol {
		return false
	}

	if phase != opOwnerChrome {
		return true
	}

	return opOwnsChromeHorizontalSide(oper, boxNode, tol, onTop, onBottom)
}

// opOwnsChromeHorizontalSide reports whether a horizontal rail matches the
// chrome-repair shape checks for the box's top or bottom border.
func opOwnsChromeHorizontalSide(oper *Op, boxNode *box, tol float64, onTop, onBottom bool) bool {
	if boxNode == nil || boxNode.style == nil {
		return false
	}

	style := boxNode.style

	if math.Abs(oper.W-boxNode.w) <= tol {
		return true
	}

	if onTop && isDashedOrDottedStyle(style.BorderTop.Style) {
		return true
	}

	if onBottom && isDashedOrDottedStyle(style.BorderBottom.Style) {
		return true
	}

	if opMiteredHorizontalRail(oper, boxNode, onTop) {
		return true
	}

	return looksLikeDashSegmentLength(oper.W, oper.Width)
}

// opMiteredHorizontalRail reports a top/bottom border rail shortened by the
// miter joints where a wider vertical border meets it (see borderOpsSides:
// each wider vertical side pulls the rail in by (vertical+horizontal)/2).
// The rail's stroke width recovers the engine scale from the raw style width,
// so this comparison needs no engine. Without it, a box with a 3pt left
// border and 1pt elsewhere fails the exact-width check, its bottom rail counts
// as content ink, and chrome repair adds padding-bottom a second time
// (fixture-43 page 2 "Risk boundary" callout grew 8pt below its border).
func opMiteredHorizontalRail(oper *Op, boxNode *box, onTop bool) bool {
	style := boxNode.style
	if style == nil || oper.Width <= 0 {
		return false
	}

	stroke := style.BorderBottom
	if onTop {
		stroke = style.BorderTop
	}

	rawStroke := borderPaint(stroke)
	if rawStroke <= 0 {
		return false
	}

	scale := oper.Width / rawStroke
	inset := 0.0

	if wLeft := borderPaint(style.BorderLeft) * scale; wLeft > oper.Width {
		inset += (wLeft + oper.Width) / two
	}

	if wRight := borderPaint(style.BorderRight) * scale; wRight > oper.Width {
		inset += (wRight + oper.Width) / two
	}

	return math.Abs(oper.W-(boxNode.w-inset)) <= opOwnerTolerance(opOwnerChrome)
}

// chromeVerticalBorderExists reports the box side a vertical rail can belong
// to for the chrome-repair pass.
func chromeVerticalBorderExists(oper *Op, boxNode *box, onLeft, onRight bool) bool {
	if oper.H > boxNode.height+1e-6 {
		return false
	}

	if boxNode == nil || boxNode.style == nil {
		return false
	}

	style := boxNode.style

	if onLeft && !(style.BorderLeft.Width > 0 && style.BorderLeft.Style != cssDisplayNone) {
		return false
	}

	if onRight && !(style.BorderRight.Width > 0 && style.BorderRight.Style != cssDisplayNone) {
		return false
	}

	return true
}

// opOwnsBoxOutline reports an op that traces the outline frame around boxNode.
// The scaled inflate is stamped on the box where outline ops are emitted, so
// paint-time checks need no engine scale.
func opOwnsBoxOutline(oper *Op, boxNode *box) bool {
	inflate := boxNode.outlineInflate
	if inflate <= 0 {
		return false
	}

	if oper.Kind == OpStrokeRect && oper.StrokeMask == 0 {
		return withinTol(oper.X, boxNode.x-inflate) &&
			withinTol(oper.Y, boxNode.y-inflate) &&
			withinTol(oper.W, boxNode.w+2*inflate) &&
			withinTol(oper.H, boxNode.height+2*inflate)
	}

	// Dashed/dotted outlines are many short segments: use edge overlap, not a
	// full-frame match.
	return lineOnRectEdges(
		oper,
		boxNode.x-inflate, boxNode.y-inflate,
		boxNode.w+2*inflate, boxNode.height+2*inflate,
	)
}

const clipPointTolerance = 0.01

func lineOnRectEdges(oper *Op, rectX, rectY, rectW, rectH float64) bool {
	if oper == nil {
		return false
	}

	if oper.Kind == OpGridRun {
		onEdge := false

		oper.forEachLine(func(line Op) {
			if !onEdge && lineOnRectEdges(&line, rectX, rectY, rectW, rectH) {
				onEdge = true
			}
		})

		return onEdge
	}

	if oper.Kind != OpLine {
		return false
	}

	if math.Abs(oper.H) <= clipPointTolerance && oper.W > 0 {
		return horizontalOnRectEdges(oper, rectX, rectY, rectW, rectH)
	}

	if math.Abs(oper.W) <= clipPointTolerance && oper.H > 0 {
		return verticalOnRectEdges(oper, rectX, rectY, rectW, rectH)
	}

	return false
}

func horizontalOnRectEdges(oper *Op, rectX, rectY, rectW, rectH float64) bool {
	if oper == nil {
		return false
	}

	onTop := math.Abs(oper.Y-rectY) <= clipPointTolerance
	onBot := math.Abs(oper.Y-(rectY+rectH)) <= clipPointTolerance

	if !onTop && !onBot {
		return false
	}

	return oper.X+oper.W >= rectX-clipPointTolerance && oper.X <= rectX+rectW+clipPointTolerance
}

func verticalOnRectEdges(oper *Op, rectX, rectY, rectW, rectH float64) bool {
	if oper == nil {
		return false
	}

	onLeft := math.Abs(oper.X-rectX) <= clipPointTolerance
	onRight := math.Abs(oper.X-(rectX+rectW)) <= clipPointTolerance

	if !onLeft && !onRight {
		return false
	}

	return oper.Y+oper.H >= rectY-clipPointTolerance && oper.Y <= rectY+rectH+clipPointTolerance
}

// withinTol reports whether two layout coordinates agree within epsilon.
func withinTol(a, b float64) bool {
	return math.Abs(a-b) <= layoutCoordEpsilon
}

// opOwnsBoxShadow reports a box-shadow layer: a fill shaped like the border
// box grown uniformly on both axes (spread and blur only grow it; offsets
// translate it). Gated on the box's own shadow so an unrelated translated
// fill of the same size cannot match.
func opOwnsBoxShadow(oper *Op, boxNode *box, phase opOwnerPhase) bool {
	if oper.Kind != OpFillRect || boxNode.style == nil || !boxNode.style.BoxShadowSet {
		return false
	}

	tol := opOwnerTolerance(phase)

	deltaW := oper.W - boxNode.w
	deltaH := oper.H - boxNode.height

	if deltaW < -tol || deltaH < -tol || math.Abs(deltaW-deltaH) > tol {
		return false
	}

	exactFrame := math.Abs(deltaW) <= tol && math.Abs(deltaH) <= tol &&
		math.Abs(oper.X-boxNode.x) <= tol && math.Abs(oper.Y-boxNode.y) <= tol

	return !exactFrame
}
