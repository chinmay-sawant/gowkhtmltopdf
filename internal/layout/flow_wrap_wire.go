package layout

// Layout consumers for the phase 102.7 named-flow and wrap family
// (continue, flow-from, flow-into, flow-tolerance, region-fragment,
// wrap-after, wrap-before, wrap-flow, wrap-inside, wrap-through).
// box-snap and copy-into stay storage only here, matching upstream:
// box-snap has no layout consumer upstream (declared_draft.go) and
// copy-into only enumerates named copies (frag_outline.go), which the
// planner in named_flows.go already covers with AppendNamedFlowCopies.
//
// Upstream Blinkless at
// github.com/chinmay-sawant/blinkless@v0.1.16-allocfix.3.0.20261211122227-12057074894d
// owns the reference semantics this file ports:
//   - continueActive / continueLineLimit: continue_clamp.go:45,64, wired
//     in inline.go:366.
//   - wrapInsideGroupFits / wrapBreakGluesPair: wrap_break.go:126,144,
//     wired in inline_collect.go:710 and inline_split.go:215.
//   - wrap-before / wrap-after line hooks: inline_collect.go:651,665.
//   - flexWrapBreakBefore / flexWrapBreakAfter: wrap_break.go:110,117,
//     wired in flex_lines.go:78,118.
//   - masonryToleranceOf / column: masonry_tolerance.go:114,132, wired
//     in grid_masonry.go:58.
//   - placeExclusion / wrapThrough bypass: exclusion.go:145,205, wired
//     in layout_flow.go:934,955.
//   - namedFlowBegin / namedFlowFinish / cut / adopt:
//     named_flow.go:313,484,546, wired in layout_flow.go:290,360.
//
// Bounds versus upstream. Styles are flat here, so consumers read
// ResolvedStyle fields directly instead of upstream style groups.
// continue drops its ContinueLines input (upstream flex_children.go
// stamps it on anonymous flex items; no local equivalent field exists).
// Exclusions cover block-level boxes in flow layout only, and a
// wrap-through: none subtree keeps floats built inside it from leaking
// to later siblings. Named flows paint on one canvas: a region swaps
// in the source content, whole child boxes move as units across a cut,
// a straddling child donates only ops at or below the cut unless it
// carries region-fragment: break, and a remainder with no later region
// is hidden instead of inventing a page. PlanNamedFlows
// (named_flows.go:878) stays the planner reference for fragment
// order; the begin/finish mechanism below is the layout-time form of
// the same chain walk and supersedes it at op granularity.

import (
	"math"
	"sort"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// continue keywords (continue_clamp.go grammar, storage in named_flows.go).
const (
	continueValueDiscard      = "discard"
	continueValueCollapse     = namedFlowKeywordCollapse
	continueValueWebkitLegacy = "-webkit-legacy"
	continueLimitEpsilon      = 1e-6
)

// continueActive reports whether the box continue value clamps lines.
func continueActive(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	switch strings.ToLower(style.Continue) {
	case continueValueCollapse, continueValueDiscard:
		return true
	case continueValueWebkitLegacy:
		return style.IsWebkitBox && style.FlexDirection == fxCol
	default:
		return false
	}
}

// continueLineLimit returns how many lines the box keeps under
// continue, or 0 for no limit. The limit is the whole number of lines
// that fit the definite content height (at least one).
func (e *engine) continueLineLimit(boxNode *box) int {
	if boxNode == nil || boxNode.style == nil {
		return 0
	}

	return e.continueLimitFor(boxNode.style)
}

// continueHeightCap returns the content height lines must fit, or -1
// when the style has no definite cap. discard honors height first,
// then max-height; collapse honors max-height only.
//
//nolint:cyclop // continueHeightCap keeps its decision branches together
func continueHeightCap(style *ResolvedStyle) float64 {
	limit := -1.0

	if strings.EqualFold(style.Continue, continueValueDiscard) &&
		style.Height >= 0 && style.HeightPercent < 0 {
		limit = style.Height
	}

	if style.MaxHeight >= 0 && style.MaxHeightPercent < 0 &&
		(limit < 0 || style.MaxHeight < limit) {
		limit = style.MaxHeight
	}

	if limit >= 0 && style.BoxSizing == "border-box" {
		limit -= style.PaddingTop + style.PaddingBottom
	}

	if limit < 0 {
		return -1
	}

	return limit
}

func (e *engine) continueLimitFor(style *ResolvedStyle) int {
	if !continueActive(style) {
		return 0
	}

	limit := continueHeightCap(style)
	if limit < 0 {
		return 0
	}

	lineH := lineHeightOf(style)
	if lineH <= 0 {
		return 0
	}

	count := int(math.Floor(limit/lineH + continueLimitEpsilon))
	if count < 1 {
		count = 1
	}

	return count
}

// wrapInsideGroupFits reports whether the items one element contributed
// fit the available inline line width as one group. e.inlineCBW is set
// by the collector; 0 means unknown, so the group stays breakable.
func (e *engine) wrapInsideGroupFits(items []inlineItem, start int) bool {
	width := e.inlineCBW
	if width <= 0 {
		return false
	}

	total := 0.0

	for idx := start; idx < len(items); idx++ {
		total += items[idx].marginL + items[idx].w + items[idx].marginR
	}

	return total <= width+inlineFitEpsilon
}

// wrapBreakGluesPair reports that the packer should skip the soft wrap
// between prev and item: an avoid boundary within one em of slack, or
// a soft wrap inside a wrap-inside: avoid group.
func (e *engine) wrapBreakGluesPair(prev, item inlineItem, adv float64) bool {
	if item.forceBreak || prev.forceBreak {
		return false
	}

	if item.avoidInside && prev.avoidInside {
		return true
	}

	if !item.avoidBefore && !prev.avoidAfter {
		return false
	}

	return wrapBreakFitsSlack(item, e.scale, adv)
}

func wrapBreakFitsSlack(item inlineItem, scale, adv float64) bool {
	if item.style == nil {
		return false
	}

	slack := item.style.FontSize * scale
	if slack <= 0 {
		return false
	}

	return adv <= slack
}

func wrapBreakAvoids(value string) bool {
	return strings.EqualFold(value, namedFlowKeywordAvoid) ||
		strings.EqualFold(value, namedFlowKeywordAvoidLine)
}

func hasFlowWrapProps(sty *ResolvedStyle) bool {
	if sty == nil {
		return false
	}

	return sty.WrapBefore != "" || sty.WrapAfter != "" || sty.WrapInside != ""
}

// applyFlowWrapFlags marks the items one inline element contributed:
// avoid boundaries on its first and last item, and avoidInside on the
// whole group when wrap-inside asks for it and the group fits.
func (e *engine) applyFlowWrapFlags(sty *ResolvedStyle, items []inlineItem, start int) {
	if sty == nil || start >= len(items) {
		return
	}

	if wrapBreakAvoids(sty.WrapBefore) && !items[start].forceBreak {
		items[start].avoidBefore = true
	}

	if wrapBreakAvoids(sty.WrapAfter) && !items[len(items)-1].forceBreak {
		items[len(items)-1].avoidAfter = true
	}

	if !wrapBreakAvoids(sty.WrapInside) {
		return
	}

	if !e.wrapInsideGroupFits(items, start) {
		return
	}

	for idx := start; idx < len(items); idx++ {
		items[idx].avoidInside = true
	}
}

// flexWrapBreakBefore reports wrap-before: flex on one measured flex item.
func (e *engine) flexWrapBreakBefore(item flexMeas) bool {
	st := e.stylePtr(item.n)

	return st != nil && strings.EqualFold(st.WrapBefore, namedFlowKeywordFlex)
}

// flexWrapBreakAfter reports wrap-after: flex on one measured flex item.
func (e *engine) flexWrapBreakAfter(item flexMeas) bool {
	st := e.stylePtr(item.n)

	return st != nil && strings.EqualFold(st.WrapAfter, namedFlowKeywordFlex)
}

// masonryTolerance is the resolved container knob for the masonry packer.
// normal resolves to one em at the container font size, a length to
// that length in points, zero to no slack, and infinitem keeps the
// shortest column choice.
type masonryTolerance struct {
	infinite bool
	slack    float64
}

func masonryToleranceOf(eng *engine, container *ResolvedStyle) masonryTolerance {
	if container == nil {
		return masonryTolerance{} //nolint:exhaustruct // zero knob keeps shortest-column choice
	}

	raw := strings.TrimSpace(container.FlowTolerance)

	switch {
	case strings.EqualFold(raw, namedFlowKeywordInfinite):
		return masonryTolerance{infinite: true} //nolint:exhaustruct // slack stays 0
	case raw == "" || strings.EqualFold(raw, namedFlowKeywordNormal):
		return masonryTolerance{slack: eng.scalePt(container.FontSize)} //nolint:exhaustruct // infinite stays false
	}

	value, unit, ok := css.ParseLength(raw)
	if !ok || value < 0 || unit == "%" {
		return masonryTolerance{} //nolint:exhaustruct // malformed reads as normal zero slack fallback below
	}

	points, converted := lengthToPt(value, unit, container.FontSize)
	if !converted {
		return masonryTolerance{slack: eng.scalePt(container.FontSize)} //nolint:exhaustruct // explicit initial value
	}

	return masonryTolerance{slack: eng.scalePt(points)} //nolint:exhaustruct // infinite stays false
}

// column returns the column for one auto-placed item of block size itemH.
func (tol masonryTolerance) column(colBot []float64, span int, itemH float64) int {
	if tol.infinite {
		return shortestMasonryColumn(colBot, span)
	}

	type candidate struct {
		col   int
		start float64
	}

	candidates := make([]candidate, 0, len(colBot))

	for col := 0; col+span <= len(colBot); col++ {
		candidates = append(candidates, candidate{col: col, start: masonrySpanStart(colBot, col, span)})
	}

	if len(candidates) == 0 {
		return 0
	}

	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].start < candidates[j].start })

	for idx, cand := range candidates {
		if idx == len(candidates)-1 {
			return cand.col
		}

		next := candidates[idx+1].start
		if next <= cand.start {
			return cand.col
		}

		if cand.start+itemH <= next+tol.slack {
			return cand.col
		}
	}

	return candidates[0].col
}

// exclusionApplies reports the block-level, non-floated shape a
// wrap-flow exclusion box must have.
func exclusionApplies(sty *ResolvedStyle) bool {
	return sty != nil && sty.WrapFlow != "" && sty.Float == cssDisplayNone
}

// placeExclusion contributes one built exclusion box to the BFC wrapping
// context. contentX/contentW are the BFC content box, used to compare
// the free gaps on each side.
func (f *floatState) placeExclusion(fbox *box, wrapFlow string, contentX, contentW float64) {
	if f == nil || fbox == nil || fbox.w <= 0 {
		return
	}

	bottom := fbox.y + fbox.height
	flow := strings.ToLower(wrapFlow)

	switch flow {
	case namedFlowKeywordClear:
		f.placeLeft(fbox, bottom, 0)
		f.placeRight(fbox, bottom, 0)
		f.leftShape, f.rightShape = nil, nil
	case namedFlowKeywordStart, namedFlowKeywordEnd, namedFlowKeywordBoth,
		namedFlowKeywordMinimum, namedFlowKeywordMaximum:
		side := wrapFlowLineSide(fbox, flow, contentX, contentW)

		if side == namedFlowKeywordStart {
			f.placeRight(fbox, bottom, 0)
			f.rightShape = nil
		} else {
			f.placeLeft(fbox, bottom, 0)
			f.leftShape = nil
		}
	}
}

func wrapFlowLineSide(fbox *box, wrapFlow string, contentX, contentW float64) string {
	leftGap := fbox.x - contentX
	rightGap := contentX + contentW - (fbox.x + fbox.w)

	switch wrapFlow {
	case namedFlowKeywordStart:
		return namedFlowKeywordStart
	case namedFlowKeywordEnd:
		return namedFlowKeywordEnd
	case namedFlowKeywordMinimum:
		if leftGap < rightGap {
			return namedFlowKeywordStart
		}

		return namedFlowKeywordEnd
	default:
		if leftGap >= rightGap {
			return namedFlowKeywordStart
		}

		return namedFlowKeywordEnd
	}
}

// beginWrapThroughBypass swaps in a scratch floatState while a
// wrap-through: none element builds so exclusions from outside do not
// shorten its lines. The returned state (nil when no bypass applies)
// restores the live state.
func (e *engine) beginWrapThroughBypass(floats *floatState, sty *ResolvedStyle) *floatState {
	if sty == nil || !strings.EqualFold(sty.WrapThrough, namedFlowKeywordNone) || floats == nil {
		return nil
	}

	saved := *floats
	*floats = newFloatState(floats.contentX, floats.contentW)

	return &saved
}

func endWrapThroughBypass(floats, saved *floatState) {
	if saved == nil || floats == nil {
		return
	}

	*floats = *saved
}

// namedFlowWire is one flow ident collected for the current Layout run.
type namedFlowWire struct {
	source  *html.Node
	element bool
	placed  bool
	pending *namedFlowOverflowWire
}

type namedFlowOverflowWire struct {
	boxes  []*box
	ops    []int
	x      float64
	top    float64
	height float64
}

type namedFlowFrameWire struct {
	flow           *namedFlowWire
	contentOpStart int
	childStart     int
	contentX       float64
	cutY           float64
	adopted        bool
	contentBoxes   []*box
	contentOps     []int
	sourceOverride bool
}

func namedFlowChildMentionsWire(eng *engine, children []*html.Node) bool {
	for _, child := range children {
		if child.Type != html.ElementNode {
			continue
		}

		style := eng.stylePtr(child)
		if style != nil && (style.FlowInto != "" || style.FlowFrom != "") {
			return true
		}
	}

	return false
}

func namedFlowRootWire(node *html.Node) *html.Node {
	for node != nil && node.Parent != nil {
		node = node.Parent
	}

	return node
}

func (e *engine) scanNamedFlowsWire(root *html.Node) {
	if root == nil {
		return
	}

	if e.namedFlows == nil {
		e.namedFlows = make(map[string]*namedFlowWire)
	}

	root.Walk(func(node *html.Node) {
		if node.Type != html.ElementNode {
			return
		}

		style := e.stylePtr(node)
		if style == nil || style.FlowInto == "" {
			return
		}

		if _, exists := e.namedFlows[style.FlowInto]; exists {
			return
		}

		e.namedFlows[style.FlowInto] = &namedFlowWire{ //nolint:exhaustruct // pending starts nil
			source:  node,
			element: strings.EqualFold(style.FlowIntoKind, namedFlowKeywordElement),
		}
	})
}

// namedFlowBeginWire is the flowChildren pre-hook. It withholds a
// source children, replaces a region children with the named flow
// content, and captures the op and child cursors plus the region cut
// for the post-hook.
//
//nolint:cyclop // namedFlowBeginWire keeps its decision branches together
func (e *engine) namedFlowBeginWire(
	parent *box, children *[]*html.Node, sty *ResolvedStyle, contentX, posY, curY float64,
) *namedFlowFrameWire {
	if e.noEmit {
		return nil
	}

	if !e.namedFlowScanOK &&
		(sty.FlowInto != "" || sty.FlowFrom != "" || namedFlowChildMentionsWire(e, *children)) {
		e.scanNamedFlowsWire(namedFlowRootWire(namedFlowSeedWire(parent, *children)))
		e.namedFlowScanOK = true
	}

	if sty.FlowInto != "" {
		*children = nil

		return nil
	}

	if sty.FlowFrom == "" {
		if e.namedFlows != nil {
			*children = e.namedFlowFilterWire(*children)
		}

		return nil
	}

	flow := e.namedFlows[sty.FlowFrom]
	if flow == nil {
		*children = nil

		return nil
	}

	frame := &namedFlowFrameWire{ //nolint:exhaustruct // cut and buckets fill in below
		flow:     flow,
		contentX: contentX,
	}

	if flow.placed {
		*children = nil
		frame.adopted = true
	} else {
		flow.placed = true
		e.namedFlowRegionChildrenWire(children, flow, frame)
	}

	frame.childStart = -1

	if parent != nil {
		frame.childStart = len(parent.children)
	}

	frame.contentOpStart = len(e.ops)

	if limit, ok := e.namedFlowContentLimitWire(sty); ok {
		frame.cutY = posY + curY + limit
	}

	return frame
}

func (e *engine) namedFlowRegionChildrenWire(
	children *[]*html.Node, flow *namedFlowWire, frame *namedFlowFrameWire,
) {
	if !flow.element {
		*children = flow.source.Children

		return
	}

	*children = []*html.Node{flow.source}
	override := *e.stylePtr(flow.source)
	override.FlowInto = ""
	override.FlowIntoKind = ""

	e.styleOverrides = append(e.styleOverrides, styleOverride{node: flow.source, style: &override})
	frame.sourceOverride = true
}

func (e *engine) namedFlowFilterWire(children []*html.Node) []*html.Node {
	if !namedFlowHasElementSourceWire(e, children) {
		return children
	}

	out := make([]*html.Node, 0, len(children))

	for _, child := range children {
		if !namedFlowIsElementSourceWire(e, child) {
			out = append(out, child)
		}
	}

	return out
}

func namedFlowHasElementSourceWire(e *engine, children []*html.Node) bool {
	for _, child := range children {
		if namedFlowIsElementSourceWire(e, child) {
			return true
		}
	}

	return false
}

func namedFlowIsElementSourceWire(e *engine, child *html.Node) bool {
	if child.Type != html.ElementNode {
		return false
	}

	st := e.stylePtr(child)

	return st != nil && st.FlowInto != "" &&
		strings.EqualFold(st.FlowIntoKind, namedFlowKeywordElement)
}

func namedFlowSeedWire(parent *box, children []*html.Node) *html.Node {
	if parent != nil && parent.node != nil {
		return parent.node
	}

	for _, child := range children {
		if child != nil {
			return child
		}
	}

	return nil
}

func (e *engine) namedFlowContentLimitWire(sty *ResolvedStyle) (float64, bool) {
	if sty == nil || sty.Height < 0 {
		return 0, false
	}

	limit := e.scalePt(sty.Height)

	if sty.BoxSizing == "border-box" {
		limit -= e.scalePt(sty.PaddingTop+sty.PaddingBottom) +
			e.scalePt(borderLayoutWidth(sty, sty.BorderTop)+borderLayoutWidth(sty, sty.BorderBottom))
	}

	if limit <= 0 {
		return 0, false
	}

	return limit, true
}

// namedFlowFinishWire is the flowChildren post-hook: it adopts a
// previous region remainder, then cuts this region content at its
// definite height so the next region can continue it.
func (e *engine) namedFlowFinishWire(
	frame *namedFlowFrameWire, parent *box, posY, curY float64,
) float64 {
	if frame == nil {
		return curY
	}

	if frame.sourceOverride {
		e.popStyleOverride()
	}

	if frame.flow == nil {
		return curY
	}

	if frame.flow.pending != nil {
		curY += e.adoptNamedFlowOverflowWire(frame, frame.flow.pending, frame.contentX, posY+curY)
		frame.flow.pending = nil
	}

	if frame.cutY > 0 {
		frame.flow.pending = e.cutNamedFlowOverflowWire(frame, parent, frame.cutY)
	}

	return curY
}

func (e *engine) adoptNamedFlowOverflowWire(
	frame *namedFlowFrameWire, pending *namedFlowOverflowWire, contentX, contentTop float64,
) float64 {
	offsetX := contentX - pending.x
	offsetY := contentTop - pending.top

	for _, boxNode := range pending.boxes {
		e.shiftBoxOps(boxNode, offsetX, offsetY)
		boxNode.x += offsetX
		boxNode.y += offsetY
	}

	for _, idx := range pending.ops {
		if idx >= 0 && idx < len(e.ops) {
			e.ops[idx].X += offsetX
			e.ops[idx].Y += offsetY
		}
	}

	frame.adopted = true
	frame.contentBoxes = pending.boxes
	frame.contentOps = pending.ops

	return pending.height
}

func (e *engine) cutNamedFlowOverflowWire(
	frame *namedFlowFrameWire, parent *box, cutY float64,
) *namedFlowOverflowWire {
	pending := &namedFlowOverflowWire{ //nolint:exhaustruct // buckets fill below
		x:   frame.contentX,
		top: math.MaxFloat64,
	}

	owned := make(map[int]*box)
	movedWhole := make(map[*box]bool)

	for _, boxNode := range namedFlowOverflowCandidatesWire(frame, parent) {
		if boxNode == nil || boxNode.opEnd < boxNode.opStart {
			continue
		}

		for idx := boxNode.opStart; idx <= boxNode.opEnd; idx++ {
			owned[idx] = boxNode
		}

		if !e.namedFlowBoxMovesWholeWire(boxNode, cutY) {
			continue
		}

		pending.boxes = append(pending.boxes, boxNode)
		movedWhole[boxNode] = true
		pending.top = math.Min(pending.top, boxNode.y)

		if bottom := boxNode.y + boxNode.height; bottom > pending.height {
			pending.height = bottom
		}
	}

	e.collectNamedFlowOverflowOpsWire(frame, owned, movedWhole, cutY, pending)

	if len(pending.boxes) == 0 && len(pending.ops) == 0 {
		return nil
	}

	pending.height -= pending.top
	if pending.height < 0 {
		pending.height = 0
	}

	return pending
}

func namedFlowOverflowCandidatesWire(frame *namedFlowFrameWire, parent *box) []*box {
	switch {
	case frame.adopted:
		return frame.contentBoxes
	case parent != nil && frame.childStart >= 0:
		return parent.children[frame.childStart:]
	default:
		return nil
	}
}

func (e *engine) namedFlowBoxMovesWholeWire(boxNode *box, cutY float64) bool {
	if boxNode.y >= cutY {
		return true
	}

	if boxNode.y+boxNode.height <= cutY {
		return false
	}

	return boxNode.style != nil &&
		strings.EqualFold(boxNode.style.RegionFragment, namedFlowKeywordBreak)
}

func (e *engine) collectNamedFlowOverflowOpsWire(
	frame *namedFlowFrameWire, owned map[int]*box, movedWhole map[*box]bool,
	cutY float64, pending *namedFlowOverflowWire,
) {
	consider := func(idx int) {
		if idx < 0 || idx >= len(e.ops) || e.ops[idx].Kind == opKindNoop {
			return
		}

		if e.ops[idx].Y < cutY {
			return
		}

		pending.ops = append(pending.ops, idx)
		pending.top = math.Min(pending.top, e.ops[idx].Y-e.ops[idx].H)

		if bottom := e.ops[idx].Y + e.ops[idx].H; bottom > pending.height {
			pending.height = bottom
		}
	}

	if frame.adopted {
		for _, idx := range frame.contentOps {
			consider(idx)
		}

		return
	}

	for idx := frame.contentOpStart; idx < len(e.ops); idx++ {
		if e.namedFlowOpTravelsWithBoxWire(owned, movedWhole, idx, cutY) {
			continue
		}

		consider(idx)
	}
}

func (e *engine) namedFlowOpTravelsWithBoxWire(
	owned map[int]*box, movedWhole map[*box]bool, idx int, cutY float64,
) bool {
	boxNode, boxed := owned[idx]
	if !boxed {
		return false
	}

	if movedWhole[boxNode] {
		return true
	}

	return boxNode.y+boxNode.height <= cutY
}

// finishNamedFlowsWire hides the remainders of flows that never
// reached another region: the content past the last region box is
// not painted. Runs before the chrome merge so op indices are valid.
// copy-into copies settle here too (copy_into_wire.go): source ops
// and deferred chrome are still in build coordinates.
func (e *engine) finishNamedFlowsWire(root *box) {
	for _, flow := range e.namedFlows {
		if flow.pending == nil {
			continue
		}

		for _, idx := range flow.pending.ops {
			if idx >= 0 && idx < len(e.ops) {
				e.ops[idx].Kind = opKindNoop
			}
		}

		for _, boxNode := range flow.pending.boxes {
			e.hideBoxOpsWire(boxNode)
		}

		flow.pending = nil
	}

	e.emitCopyIntoWire(root)
}

func (e *engine) hideBoxOpsWire(boxNode *box) {
	if boxNode == nil || boxNode.opEnd < boxNode.opStart {
		return
	}

	for idx := boxNode.opStart; idx <= boxNode.opEnd && idx < len(e.ops); idx++ {
		e.ops[idx].Kind = opKindNoop
	}
}
