package pdfpaint

import (
	"math"
	"sort"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdfdom"
)

// Break-pass pagination constants: text-ink ratios, keep-together thresholds,
// and the nudge limit below which a shift is a no-op.
const (
	textAscenderRatio     = 0.8
	textDescenderRatio    = 0.35
	headingKeepMinRoom    = 24
	keepTogetherMinShift  = 0.001
	keepTogetherHalfRatio = 0.5
)

func isAvoidInsideBreak(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	// "avoid-column" is column-only upstream (Blinkless PageBreaks matches
	// avoid/avoid-page only), so it must never page-keep here.
	switch style.PageBreakInside {
	case pageBreakAvoid, "avoid-page":
		return true
	default:
		return false
	}
}

// avoidInside walks post-order and moves page-break-inside:avoid boxes wholly
// to the next page when they span multiple pages but fit one content height.
// Aside callouts are lifted earlier by keepImplicitAsides (before text snap).
func avoidInside(res *Result, contentH float64) bool {
	var walk func(b *box, inTable bool) bool
	walk = func(boxNode *box, inTable bool) bool {
		changed := false
		childInTable := inTable || boxNode.kind == boxKindTable

		for _, c := range boxNode.children {
			if walk(c, childInTable) {
				changed = true
			}
		}

		// Table cells inherit the avoid policy from table-row pagination, but
		// moving cells independently splits the collapsed grid. rowsIntact
		// owns the row-level move and keeps the cell borders/text together.
		if !inTable && !boxInsideTable(boxNode) && boxNode.height > 0 && isAvoidInsideBreak(boxNode.style) {
			if keepTogetherForAvoid(res, boxNode, contentH) {
				changed = true
			}
		}

		return changed
	}

	return walk(res.root, false)
}

func shouldKeepImplicitAside(boxNode *box, inTable bool) bool {
	return !inTable && !boxInsideTable(boxNode) && boxNode.height > 0 && implicitAtomicBox(boxNode)
}

// keepImplicitAsides is the pre-snap pass: move aside callouts that overflow
// the remaining page height while their ops are still a rigid unit.
func keepImplicitAsides(res *Result, contentH float64) bool {
	if res == nil || res.root == nil || contentH <= 0 {
		return false
	}

	var walk func(b *box, inTable bool) bool
	walk = func(boxNode *box, inTable bool) bool {
		changed := false
		childInTable := inTable || boxNode.kind == boxKindTable

		for _, child := range boxNode.children {
			if walk(child, childInTable) {
				changed = true
			}
		}

		if shouldKeepImplicitAside(boxNode, inTable) && keepTogetherForAvoid(res, boxNode, contentH) {
			changed = true
		}

		return changed
	}

	return walk(res.root, false)
}

// implicitAtomicBox is an aside callout that should not start on one page
// and finish on the next when it fits a single content height. Sections,
// lists, and tables stay fragmentable so dense avoid-lists do not cascade.
func implicitAtomicBox(boxNode *box) bool {
	if boxNode == nil || boxNode.node == nil {
		return false
	}

	switch boxNode.node.Name {
	case "aside":
		return true
	default:
		return false
	}
}

// boxInsideTable reports whether a box belongs to a table subtree. Some table
// descendants are kept in row metadata instead of the normal child tree, so
// the DOM ancestry is the reliable guard for avoiding independent cell moves.
func boxInsideTable(boxNode *box) bool {
	if boxNode == nil || boxNode.node == nil {
		return false
	}

	for node := boxNode.node.Parent; node != nil; node = node.Parent {
		if isTableElement(node.Name) {
			return true
		}
	}

	return false
}

func isTableElement(name string) bool {
	switch name {
	case "table", htmlCaption, htmlColgroup, htmlThead, htmlTbody, htmlTfoot, "tr", "td", "th":
		return true
	default:
		return false
	}
}

// keepTogetherForAvoid shifts one unbreakable box wholly to the next page
// when it straddles the boundary but fits a full page. Remaining-Y is the
// space left on the current page; if height > remaining the box moves.
// Returns whether a shift happened.
func keepTogetherForAvoid(res *Result, boxNode *box, contentH float64) bool {
	// Ink bottom is a canvas Y. Compare it to the border-box bottom so a
	// card low on the page is not treated as taller than the page.
	bottom := boxNode.y + boxNode.height
	if ink := boxInkExtent(res, boxNode); ink > bottom {
		bottom = ink
	}

	height := bottom - boxNode.y
	layoutOut := int(boxNode.y / contentH)
	hi := int(bottom / contentH)

	if hi <= layoutOut || height > contentH+layoutCoordEpsilon {
		return false
	}

	remaining := float64(layoutOut+1)*contentH - boxNode.y
	if rejectKeepTogetherShift(boxNode, remaining, contentH) {
		return false
	}

	deltaY := float64(layoutOut+1)*contentH - boxNode.y
	if deltaY <= layoutCoordEpsilon {
		return false
	}

	if implicitAtomicBox(boxNode) {
		beforeY := nextForcedBreakY(res, boxNode.y)
		if boxNode.y+height+deltaY > beforeY-layoutCoordEpsilon {
			return false
		}

		shiftImplicitUnit(res, boxNode, deltaY, beforeY)
	} else {
		shiftFlowY(res, boxNode.opStart, boxNode.opEnd, boxNode.y, deltaY)
	}

	return true
}

const initialShiftedRootsCap = 8

func isCandidateDescendant(candidate, boxNode *box) bool {
	return boxNode.node != nil && candidate.node != nil && isDescendantNode(candidate.node, boxNode.node)
}

func isCandidateOutOfImplicitScope(candidate *box, fromY, beforeY float64) bool {
	if math.IsInf(beforeY, 1) || candidate.y <= fromY || candidate.y >= beforeY {
		return true
	}

	return candidate.style != nil && candidate.style.PageBreakBefore == pageBreakAlways
}

func shiftImplicitCandidate(res *Result, candidate *box, deltaY float64, shiftedRoots []*box) []*box {
	if ancestor := shiftedAncestor(candidate, shiftedRoots); ancestor != nil {
		// Ops already moved with the ancestor's opStart-opEnd range.
		candidate.y += deltaY

		return shiftedRoots
	}

	if candidate.opStart <= candidate.opEnd {
		shiftOpsOnly(res, candidate.opStart, candidate.opEnd, deltaY)
	}

	candidate.y += deltaY

	return append(shiftedRoots, candidate)
}

// shiftImplicitUnit moves one aside and the in-section siblings after it
// (footer, trailing copy), stopping before the next page-break-before:always.
// Nested boxes under an already-shifted sibling only update box.y - their ops
// were shifted with the ancestor's op range (avoids double-shifting a progress
// bar inside a following paragraph, which collapsed its height to 0).
func shiftImplicitUnit(res *Result, boxNode *box, deltaY, beforeY float64) {
	if res == nil || boxNode == nil || deltaY == 0 {
		return
	}

	shiftOpsOnly(res, boxNode.opStart, boxNode.opEnd, deltaY)

	fromY := boxNode.y
	boxNode.y += deltaY

	shiftedRoots := make([]*box, 0, initialShiftedRootsCap)

	for _, candidate := range flowBoxList(res) {
		if candidate == nil || candidate == boxNode {
			continue
		}

		if isCandidateDescendant(candidate, boxNode) {
			candidate.y += deltaY

			continue
		}

		if isCandidateOutOfImplicitScope(candidate, fromY, beforeY) {
			continue
		}

		shiftedRoots = shiftImplicitCandidate(res, candidate, deltaY, shiftedRoots)
	}
}

// shiftedAncestor returns a previously shifted root that contains candidate.
func shiftedAncestor(candidate *box, roots []*box) *box {
	if candidate == nil || candidate.node == nil {
		return nil
	}

	for _, root := range roots {
		if root == nil || root.node == nil {
			continue
		}

		if isDescendantNode(candidate.node, root.node) {
			return root
		}
	}

	return nil
}

// nextForcedBreakY is the canvas Y of the next page-break-before:always box
// after afterY, or +Inf if none follows.
func nextForcedBreakY(res *Result, afterY float64) float64 {
	next := math.Inf(1)
	if res == nil {
		return next
	}

	for _, candidate := range flowBoxList(res) {
		if candidate == nil || candidate.style == nil || candidate.style.PageBreakBefore != pageBreakAlways {
			continue
		}

		if candidate.y > afterY && candidate.y < next {
			next = candidate.y
		}
	}

	return next
}

// rejectKeepTogetherShift reports that moving the box would leave too much
// empty space on the current page. Atomic cards only lift when they start
// in the last keepTogetherMaxBlankRatio of the page; short avoid list items
// keep preferSplitOverBlank so wiki-style reference lists do not cascade.
func rejectKeepTogetherShift(boxNode *box, remaining, contentH float64) bool {
	if implicitAtomicBox(boxNode) {
		// Only lift a card that starts in the last band of the page.
		// Mid-page cards that barely overflow would blank too much and
		// shove following in-section content onto an extra page.
		return remaining > contentH*0.2
	}

	if preferSplitOverBlank(remaining, boxNode.height, contentH) {
		return true
	}

	// Large explicit-avoid boxes: prefer split when less than half the box
	// fits (rowspan tables / tall avoid blocks).
	return remaining < boxNode.height*keepTogetherHalfRatio && boxNode.height > contentH*0.35
}

// boxInkExtent returns the bottom edge of the box's ink ops (boxNode.y when
// the op range is invalid or holds no ink).
func boxInkExtent(res *Result, boxNode *box) float64 {
	if boxNode.opStart > boxNode.opEnd || boxNode.opStart < 0 || boxNode.opEnd >= len(res.Ops) {
		return boxNode.y
	}

	bot := boxNode.y

	for k := boxNode.opStart; k <= boxNode.opEnd; k++ {
		paintOp := res.Ops[k]
		outBox := paintOp.Y

		switch paintOp.Kind {
		case OpText, OpBullet:
			outBox += opVisibleInkHeight(paintOp)
		case OpFillRect, OpStrokeRect, OpLine, OpGridRun, OpImage, OpLinkURI, OpUnknown, opKindNoop:
			if paintOp.H > 0 {
				outBox += paintOp.H
			}
		}

		if outBox > bot {
			bot = outBox
		}
	}

	return bot
}

// opInkHeight keeps pagination geometry tied to the line box emitted during
// layout. Text operations carry the resolved CSS line-height in H; the
// default ratio is only for legacy/generated operations that did not record it.
func opInkHeight(paintOp Op) float64 {
	if paintOp.H > 0 {
		return paintOp.H
	}

	if paintOp.Kind == OpText || paintOp.Kind == OpBullet {
		return paintOp.Size * textLineHeightFactor
	}

	return 0
}

// opLineBoxBelow is how far a line reaches under its baseline: the line box
// bottom (half the leading under the descent), and never less than the glyph
// descent. A line stays on a page when this much fits, as in Chrome.
// blinkless multicol uses the same rule (lineBoxBelow).
func opLineBoxBelow(paintOp Op) float64 {
	lineH := opInkHeight(paintOp)
	font := paintOp.Font

	if font == nil || font.UnitsPerEm() <= 0 || paintOp.InkDescent <= 0 || paintOp.RotateDeg != 0 {
		return lineH
	}

	ascent := float64(font.Ascent()) * paintOp.Size / float64(font.UnitsPerEm())

	return max(paintOp.InkDescent, (lineH-ascent+paintOp.InkDescent)/two)
}

func opVisibleInkHeight(paintOp Op) float64 {
	if (paintOp.Kind == OpText || paintOp.Kind == OpBullet) && paintOp.InkDescent > 0 {
		return paintOp.InkDescent
	}

	return opInkHeight(paintOp)
}

type beforeAlwaysTarget struct {
	box   *box
	start int
}

type breakEvent struct {
	start int
	dy    float64
}

// breakScanState encapsulates the scan state and break event accumulator
// used by beforeAlways to resolve forced page breaks.
type breakScanState struct {
	opIdx    int
	eventAt  int
	curOff   float64
	maxEff   float64
	events   []breakEvent
	suffixDy []float64
}

func newBreakScanState(opCount, targetCount int) *breakScanState {
	return &breakScanState{
		opIdx:    0,
		eventAt:  0,
		curOff:   0,
		maxEff:   0,
		events:   make([]breakEvent, 0, targetCount),
		suffixDy: make([]float64, opCount+1),
	}
}

func (s *breakScanState) advance(ops []Op, limit int) {
	for s.opIdx < limit {
		for s.eventAt < len(s.events) && s.events[s.eventAt].start <= s.opIdx {
			s.curOff += s.events[s.eventAt].dy
			s.eventAt++
		}

		eff := ops[s.opIdx].Y + s.curOff
		if eff > s.maxEff {
			s.maxEff = eff
		}

		s.opIdx++
	}
}

func (s *breakScanState) applyBreak(start int, deltaY float64, opCount int) {
	if start < opCount {
		s.suffixDy[start] += deltaY
	}

	s.events = append(s.events, breakEvent{start: start, dy: deltaY})
}

func shiftBoxesForForcedBreak(
	boxes []*box, targetBox *box, fromY, deltaY float64, start int, stats *forceBreakStats,
) {
	for _, boxNode := range boxes {
		if stats != nil {
			stats.visits++
		}

		if boxNode == targetBox || boxNode.y > fromY || (boxNode.y == fromY && boxNode.opStart >= start) {
			if stats != nil {
				stats.moves++
			}

			boxNode.y += deltaY
		}
	}
}

// forceBreakStats carries test-only counters for the forced-break passes.
// Production runs with a nil stats pointer, so the counter branches stay cold.
type forceBreakStats struct {
	calls    int // beforeAlways invocations
	targets  int // targets seen
	changed  int // targets shifted
	visits   int // shiftBoxesForForcedBreak loop iterations
	moves    int // shiftBoxesForForcedBreak predicate hits
	batched  int // calls resolved by the sorted batch path
	negative int // negative target deltas (batch fallback trigger)
	boxCount int
	opCount  int
}

// forceBreakHook receives one beforeAlways call's counters when a test installs
// it. It is never set in production.
var forceBreakHook func(forceBreakStats) //nolint:gochecknoglobals // test hook

// forceBreakBatchDisabled forces the exact per-target scan instead of the
// sorted batch. Tests set it to compare both paths on identical inputs;
// production never writes it.
var forceBreakBatchDisabled bool //nolint:gochecknoglobals // test hook

func applySuffixDifferences(ops []Op, suffixDy []float64) {
	cum := 0.0

	for idx := range ops {
		cum += suffixDy[idx]
		// Pinned: thead clones sit at the end of the display list but belong
		// mid-document; suffix shifts must not drag them across page edges.
		if cum == 0 || ops[idx].Fixed || ops[idx].Pinned {
			continue
		}

		shiftOpY(&ops[idx], cum)
	}
}

func collectBeforeAlwaysTargets(root *box, boxes []*box, opCount int) []beforeAlwaysTarget {
	targetBoxes := collectBeforeAlwaysBoxes(root)
	targets := make([]beforeAlwaysTarget, 0, len(targetBoxes))

	for _, boxNode := range targetBoxes {
		targets = append(targets, beforeAlwaysTarget{
			box:   boxNode,
			start: beforeAlwaysOpStart(boxNode, boxes, opCount),
		})
	}

	if len(targets) > 1 {
		sort.SliceStable(targets, func(i, j int) bool {
			return targets[i].start < targets[j].start
		})
	}

	return targets
}

// beforeAlways moves page-break-before:always boxes onto a fresh page after
// everything that precedes them. Targets are collected in document order and
// processed by ascending opStart. Forced-break dys are recorded on a difference
// array and applied to ops in one O(n) pass (plus O(boxes) live box updates per
// break). Flow indexes are rebuilt once at the end.
//
//nolint:cyclop // skip flag plus the existing target/batch dispatch
func beforeAlways(res *Result, contentH float64) bool {
	if res != nil && res.skipInitialBeforeAlways {
		return false
	}

	if res == nil || res.root == nil || contentH <= 0 {
		return false
	}

	boxes := flowBoxList(res)
	opCount := len(res.Ops)
	targets := collectBeforeAlwaysTargets(res.root, boxes, opCount)

	if len(targets) == 0 {
		return false
	}

	stats := forceBreakStats{ //nolint:exhaustruct // zero counters start at zero
		calls: 1, targets: len(targets), boxCount: len(boxes), opCount: opCount,
	}

	var statsPtr *forceBreakStats
	if forceBreakHook != nil {
		statsPtr = &stats

		defer func() { forceBreakHook(stats) }()
	}

	var suffixDy []float64

	changed := false
	batched := false

	if !forceBreakBatchDisabled {
		if dy, batchChanged, ok := beforeAlwaysBatch(
			boxes, targets, res.Ops, opCount, contentH, statsPtr,
		); ok {
			suffixDy = dy
			changed = batchChanged
			batched = true
			stats.batched++
		}
	}

	if !batched {
		suffixDy, changed = beforeAlwaysScan(boxes, targets, res.Ops, opCount, contentH, statsPtr)
	}

	if !changed {
		return false
	}

	applySuffixDifferences(res.Ops, suffixDy)
	invalidateFlowIndex(res)
	ensureFlowIndex(res, contentH)

	return true
}

// beforeAlwaysScan is the per-target shift scan: exact for any shape, and the
// fallback when the sorted batch precondition fails.
func beforeAlwaysScan(
	boxes []*box, targets []beforeAlwaysTarget, ops []Op, opCount int, contentH float64, stats *forceBreakStats,
) ([]float64, bool) {
	state := newBreakScanState(opCount, len(targets))
	changed := false

	for _, target := range targets {
		if processBeforeAlwaysTarget(target, boxes, state, ops, opCount, contentH, stats) {
			changed = true

			if stats != nil {
				stats.changed++
			}
		}
	}

	return state.suffixDy, changed
}

// maxBatchBoundaryRun bounds the equal-Y run the batch path evaluates exactly;
// a taller run falls back to the per-target scan.
const maxBatchBoundaryRun = 64

// beforeAlwaysBatch applies every forced-break shift in one sorted pass when
// the flow boxes and the targets ascend in Y. Strict-suffix coverage follows
// from the sorted order, and equal-Y runs are evaluated with the exact
// per-target predicate. It returns the op suffix difference array, whether
// anything moved, and ok=false when the shape (or a negative delta) requires
// the exact per-target scan. Final box Y values replay the covering deltas in
// event order, so placements match the scan bit for bit.
func beforeAlwaysBatch(
	boxes []*box, targets []beforeAlwaysTarget, ops []Op, opCount int, contentH float64, stats *forceBreakStats,
) ([]float64, bool, bool) {
	if !boxesAscendByY(boxes) || !targetsAscendByY(targets) {
		return nil, false, false
	}

	batch := batchShiftState{ //nolint:exhaustruct // run state starts empty
		state:       newBreakScanState(opCount, len(targets)),
		deltas:      make([]float64, 0, len(targets)),
		deltaTy:     make([]float64, 0, len(targets)),
		boundaryIdx: make([]int, 0, len(targets)),
		boundaryDy:  make([]float64, 0, len(targets)),
		runTy:       math.Inf(-1),
	}

	for _, target := range targets {
		if !batch.add(boxes, target, ops, opCount, contentH, stats) {
			return nil, false, false
		}
	}

	if len(batch.deltas) == 0 {
		return batch.state.suffixDy, false, true
	}

	batch.applyBoxes(boxes)

	return batch.state.suffixDy, true, true
}

// batchShiftState accumulates one beforeAlways batch: changed deltas in event
// order plus the equal-Y boundary shifts, replayed on boxes at the end.
type batchShiftState struct {
	state       *breakScanState
	deltas      []float64
	deltaTy     []float64
	boundaryIdx []int
	boundaryDy  []float64
	runVirtual  []float64
	runTy       float64
	runStart    int
	runEnd      int
}

// loadRun prepares the equal-Y boundary run for originY. It returns false when
// the run is too tall for the exact boundary evaluation.
func (batch *batchShiftState) loadRun(boxes []*box, originY float64) bool {
	if originY == batch.runTy {
		return true
	}

	batch.runTy = originY
	batch.runStart = sort.Search(len(boxes), func(i int) bool { return boxes[i].y >= originY })
	batch.runEnd = sort.Search(len(boxes), func(i int) bool { return boxes[i].y > originY })

	if batch.runEnd-batch.runStart > maxBatchBoundaryRun {
		return false
	}

	if cap(batch.runVirtual) < batch.runEnd-batch.runStart {
		batch.runVirtual = make([]float64, batch.runEnd-batch.runStart)
	}

	batch.runVirtual = batch.runVirtual[:batch.runEnd-batch.runStart]

	base := originY
	for i := range batch.deltas {
		base += batch.deltas[i]
	}

	for i := range batch.runVirtual {
		batch.runVirtual[i] = base
	}

	return true
}

// runVirtualY returns the box's current Y, or its original Y when the box is
// not in the flattened list (the scan cannot move it either).
func (batch *batchShiftState) runVirtualY(boxes []*box, targetBox *box) float64 {
	for i := batch.runStart; i < batch.runEnd; i++ {
		if boxes[i] == targetBox {
			return batch.runVirtual[i-batch.runStart]
		}
	}

	return targetBox.y
}

// clampBeforeAlwaysStart clamps a forced-break start index into [0, opCount]
// and reports whether any preceding ops exist (ok=false at start==0 avoids
// creating a blank leading page per CSS Fragmentation).
func clampBeforeAlwaysStart(start, opCount int) (int, bool) {
	if start <= 0 {
		return 0, false
	}

	if start > opCount {
		return opCount, opCount > 0
	}

	return start, true
}

// add processes one target. It returns false to bail out to the exact scan.
func (batch *batchShiftState) add(
	boxes []*box, target beforeAlwaysTarget, ops []Op, opCount int, contentH float64, stats *forceBreakStats,
) bool {
	originY := target.box.y

	if !batch.loadRun(boxes, originY) {
		return false
	}

	targetVirtual := batch.runVirtualY(boxes, target.box)

	start, hasPriorOps := clampBeforeAlwaysStart(target.start, opCount)
	if !hasPriorOps {
		return true
	}

	batch.state.advance(ops, start)

	targetY, alreadyFresh := forcedBreakTargetY(targetVirtual, batch.state.maxEff, contentH)

	if target.box.style != nil && target.box.style.MarginBreak == marginBreakKeep {
		targetY += target.box.style.MarginTop
	}

	if alreadyFresh {
		return true
	}

	deltaY := targetY - targetVirtual
	if math.Abs(deltaY) <= layoutCoordEpsilon {
		return true
	}

	// A negative delta can pull a target above boxes that missed earlier
	// deltas, which breaks the original-Y suffix split. The scan is exact.
	if deltaY < 0 {
		return false
	}

	batch.state.applyBreak(start, deltaY, opCount)
	batch.deltas = append(batch.deltas, deltaY)
	batch.deltaTy = append(batch.deltaTy, originY)

	if stats != nil {
		stats.changed++
	}

	batch.applyRun(boxes, target.box, targetVirtual, start, deltaY)

	return true
}

// applyRun shifts the equal-Y boundary boxes that the exact per-target
// predicate selects.
func (batch *batchShiftState) applyRun(boxes []*box, targetBox *box, targetVirtual float64, start int, deltaY float64) {
	for runIdx := batch.runStart; runIdx < batch.runEnd; runIdx++ {
		vi := batch.runVirtual[runIdx-batch.runStart]

		covered := boxes[runIdx] == targetBox || vi > targetVirtual ||
			(vi == targetVirtual && boxes[runIdx].opStart >= start)
		if !covered {
			continue
		}

		batch.runVirtual[runIdx-batch.runStart] += deltaY

		batch.boundaryIdx = append(batch.boundaryIdx, runIdx)
		batch.boundaryDy = append(batch.boundaryDy, deltaY)
	}
}

// applyBoxes replays the recorded deltas per box: strict deltas first in event
// order, then the equal-Y boundary deltas.
func (batch *batchShiftState) applyBoxes(boxes []*box) {
	strict := 0

	for boxIdx := range boxes {
		for strict < len(batch.deltaTy) && batch.deltaTy[strict] < boxes[boxIdx].y {
			strict++
		}

		if strict == 0 {
			continue
		}

		y := boxes[boxIdx].y
		for i := range strict {
			y += batch.deltas[i]
		}

		boxes[boxIdx].y = y
	}

	for n := range batch.boundaryIdx {
		boxes[batch.boundaryIdx[n]].y += batch.boundaryDy[n]
	}
}

// boxesAscendByY reports whether the flattened box list is non-decreasing in Y.
func boxesAscendByY(boxes []*box) bool {
	for i := 0; i+1 < len(boxes); i++ {
		if boxes[i].y > boxes[i+1].y {
			return false
		}
	}

	return true
}

// targetsAscendByY reports whether target original Ys are non-decreasing.
func targetsAscendByY(targets []beforeAlwaysTarget) bool {
	for i := 0; i+1 < len(targets); i++ {
		if targets[i].box.y > targets[i+1].box.y {
			return false
		}
	}

	return true
}

func processBeforeAlwaysTarget(
	target beforeAlwaysTarget,
	boxes []*box,
	state *breakScanState,
	ops []Op,
	opCount int,
	contentH float64,
	stats *forceBreakStats,
) bool {
	start, hasPriorOps := clampBeforeAlwaysStart(target.start, opCount)
	if !hasPriorOps {
		return false
	}

	state.advance(ops, start)

	boxY := target.box.y
	targetY, alreadyFresh := forcedBreakTargetY(boxY, state.maxEff, contentH)

	if target.box != nil && target.box.style != nil && target.box.style.MarginBreak == marginBreakKeep {
		targetY += target.box.style.MarginTop
	}

	if alreadyFresh {
		return false
	}

	deltaY := targetY - boxY
	if math.Abs(deltaY) <= layoutCoordEpsilon {
		return false
	}

	if stats != nil && deltaY < 0 {
		stats.negative++
	}

	state.applyBreak(start, deltaY, opCount)
	shiftBoxesForForcedBreak(boxes, target.box, boxY, deltaY, start, stats)

	return true
}

// forcedBreakTargetY is the canvas Y of the first page top after preceding
// ink. A coordinate epsilon below a page multiple is that next page's top;
// a real sliver still on the previous page is not.
func forcedBreakTargetY(boxY, maxEff, contentH float64) (float64, bool) {
	if contentH <= 0 {
		return boxY, true
	}

	lastPage := int(maxEff / contentH)
	if lastPage < 0 {
		lastPage = 0
	}

	pageOff := math.Mod(boxY, contentH)
	if pageOff < 0 {
		pageOff += contentH
	}

	loPage := int(boxY / contentH)
	if contentH-pageOff <= layoutCoordEpsilon {
		loPage++
		pageOff = 0
	}

	onLaterPage := loPage > lastPage
	if onLaterPage && pageOff <= layoutCoordEpsilon {
		return boxY, true
	}

	if onLaterPage {
		return float64(loPage) * contentH, false
	}

	return float64(lastPage+1) * contentH, false
}

// beforeAlwaysOpStart returns the first operation after a forced-break box.
// Empty break markers have no own operation range; using their stale build
// start would shift a suffix from an earlier sibling (fixture-21/28).
func beforeAlwaysOpStart(boxNode *box, boxes []*box, opCount int) int {
	if boxNode.opStart >= 0 && boxNode.opStart <= boxNode.opEnd {
		return boxNode.opStart
	}

	for idx, candidate := range boxes {
		if candidate != boxNode {
			continue
		}

		for _, following := range boxes[idx+1:] {
			if following.opStart >= 0 && following.opStart <= following.opEnd {
				return following.opStart
			}
		}

		return opCount
	}

	return opCount
}

// collectBeforeAlwaysBoxes returns boxes with page-break-before:always in
// preorder (document order).
func collectBeforeAlwaysBoxes(root *box) []*box {
	var out []*box

	var walk func(*box)
	walk = func(boxNode *box) {
		if boxNode.style.PageBreakBefore == pageBreakAlways {
			out = append(out, boxNode)
		}

		for _, child := range boxNode.children {
			walk(child)
		}
	}
	walk(root)

	return out
}

// afterBreaks walks in document order and applies page-break-after:
// always|avoid to the box that follows each box in flow.
func afterBreaks(res *Result, contentH float64) bool {
	boxes := flowBoxList(res)

	changed := false

	for i, boxNode := range boxes {
		next := nextFlowSibling(boxes, i)
		if next == nil || boxNode.opStart > boxNode.opEnd {
			continue
		}

		lastPage := int(boxMaxOpY(res, boxNode) / contentH)

		switch boxNode.style.PageBreakAfter {
		case pageBreakAlways:
			if shiftAfterAlways(res, next, lastPage, contentH) {
				changed = true
			}
		case pageBreakAvoid:
			if keepAfterAvoid(res, boxNode, next, lastPage, contentH) {
				changed = true
			}
		}
	}

	return changed
}

// nextFlowSibling returns the first box after i that emitted ops.
//
//nolint:varnamelen,wsl // sibling scan uses conventional index names
func nextFlowSibling(boxes []*box, i int) *box {
	if i < 0 || i >= len(boxes) {
		return nil
	}

	current := boxes[i]
	for j := i + 1; j < len(boxes); j++ {
		candidate := boxes[j]
		if current.node != nil && candidate.node != nil && isDescendantNode(candidate.node, current.node) {
			continue
		}

		if candidate.opStart <= candidate.opEnd {
			return candidate
		}
	}

	return nil
}

// isDescendantNode reports whether candidate is below ancestor in the DOM.
// The flattened box list is preorder, so page-break-after must skip every
// descendant before it can reach the following flow sibling.
func isDescendantNode(candidate, ancestor *pdfdom.Node) bool {
	for node := candidate.Parent; node != nil; node = node.Parent {
		if node == ancestor {
			return true
		}
	}

	return false
}

// boxMaxOpY returns the lowest Y of any op in the box's range.
func boxMaxOpY(res *Result, boxNode *box) float64 {
	lastY := res.Ops[boxNode.opStart].Y
	for k := boxNode.opStart + 1; k <= boxNode.opEnd; k++ {
		if res.Ops[k].Y > lastY {
			lastY = res.Ops[k].Y
		}
	}

	return lastY
}

// shiftAfterAlways pushes the next box to the page after this box's last op.
func shiftAfterAlways(res *Result, next *box, lastPage int, contentH float64) bool {
	dy := float64(lastPage+1)*contentH - next.y
	if dy <= 0 {
		return false
	}

	shiftFlowY(res, next.opStart, next.opEnd, next.y, dy)

	return true
}

// keepAfterAvoid keeps a page-break-after:avoid box with the following box
// across page boundaries: it clears the landing band, then sits the box just
// above the (possibly pushed) sibling. Returns whether it moved.
func keepAfterAvoid(res *Result, boxNode, next *box, lastPage int, contentH float64) bool {
	// A following forced break is stronger than page-break-after:avoid on the
	// preceding box. Keeping the two boxes together would move the preceding
	// content onto the forced-break page, and the next fixpoint would then move
	// that page again, producing one extra page per iteration (fixture-03).
	if next.style.PageBreakBefore == pageBreakAlways {
		return false
	}

	// Do NOT collapse natural flow spacing when they already share a
	// page (that pulled .keep boxes up onto paragraph baselines -
	// fixture-08 Forms index overlap).
	nextPage := int(next.y / contentH)
	if nextPage <= lastPage {
		return false
	}
	// Place the heading on next's page without a full-page shiftFlowY
	// (that blanked pages after avoid-inside tables). Clear the
	// page-top band first: paginateOps may already have snapped a
	// prior paragraph's continuation to pageStart - that text is
	// NOT `next` (next is the following sibling), so we must push
	// every op in the landing band, not only next.
	pageStart := float64(nextPage) * contentH

	need := avoidKeepBand(res, boxNode)

	const gap = 10.0
	need += gap
	bandTop := pageStart + need
	minY, minIdx := minOpYOnPage(res, nextPage, contentH, bandTop)

	if minIdx >= 0 && minY < bandTop-layoutCoordEpsilon {
		push := bandTop - minY
		shiftFlowY(res, minIdx, minIdx, minY-layoutCoordEpsilon, push)
	}

	target := bandTop - need // == pageStart when band was cleared
	if target < pageStart {
		target = pageStart
	}
	// Prefer sitting just above the (possibly pushed) next sibling.
	if next.y-need > target {
		target = next.y - need
	}

	if target < pageStart {
		target = pageStart
	}

	deltaY := target - boxNode.y
	if deltaY <= keepTogetherMinShift {
		return false
	}

	shiftOpsOnly(res, boxNode.opStart, boxNode.opEnd, deltaY)
	boxNode.y += deltaY

	return true
}

// minOpYOnPage finds the lowest non-fixed op on the page, starting from
// bandTop (returns -1 when none sit above it).
func minOpYOnPage(res *Result, nextPage int, contentH, bandTop float64) (float64, int) {
	minY := bandTop
	minIdx := -1

	for idx := range res.Ops {
		paintOp := &res.Ops[idx]
		if paintOp.Fixed {
			continue
		}

		if int(paintOp.Y/contentH) != nextPage {
			continue
		}

		if paintOp.Y < minY {
			minY = paintOp.Y
			minIdx = idx
		}
	}

	return minY, minIdx
}

// avoidKeepBand measures how much room the box needs on next's page (ink
// extent, else border-box height).
func avoidKeepBand(res *Result, boxNode *box) float64 {
	need := boxNode.height
	if need < 1 {
		need = 12
	}

	if ink := avoidKeepInkExtent(res, boxNode); ink > need {
		need = ink
	}

	return need
}

// avoidKeepInkExtent returns the ink band height of the box's ops (0 when the
// op range is invalid).
func avoidKeepInkExtent(res *Result, boxNode *box) float64 {
	if boxNode.opStart > boxNode.opEnd || boxNode.opStart < 0 || boxNode.opEnd >= len(res.Ops) {
		return 0
	}

	top, bot := boxNode.y, boxNode.y

	for k := boxNode.opStart; k <= boxNode.opEnd; k++ {
		yStart, yEnd := opInkEdges(res.Ops[k])

		if yStart < top {
			top = yStart
		}

		if yEnd > bot {
			bot = yEnd
		}
	}

	return bot - top
}

// opInkEdges returns the top and bottom ink edges of one op.
func opInkEdges(paintOp Op) (float64, float64) {
	yStart, yEnd := paintOp.Y, paintOp.Y

	switch paintOp.Kind {
	case OpText, OpBullet:
		yStart = paintOp.Y - paintOp.Size*textAscenderRatio
		yEnd = paintOp.Y + paintOp.Size*textDescenderRatio
	case OpLine, OpGridRun:
		if paintOp.H == 0 {
			yEnd = paintOp.Y + math.Max(paintOp.Width, 1)
		} else {
			yEnd = paintOp.Y + paintOp.H
		}
	case OpFillRect, OpStrokeRect, OpImage, OpLinkURI, OpUnknown, opKindNoop:
		if paintOp.H > 0 {
			yEnd = paintOp.Y + paintOp.H
		}
	}

	return yStart, yEnd
}

// keepHeadingWithNext moves a heading to the next page when it would sit alone
// near the bottom (less than ~2 line-heights of room for following content).
func keepHeadingWithNext(res *Result, contentH float64) bool {
	if res.root == nil {
		return false
	}

	boxes := flowBoxList(res)

	changed := false

	for idx, boxNode := range boxes {
		if boxNode.node == nil || !isHeadingName(boxNode.node.Name) || boxNode.opStart > boxNode.opEnd {
			continue
		}

		page := int(boxNode.y / contentH)

		room := float64(page+1)*contentH - (boxNode.y + boxNode.height)
		if room >= headingKeepMinRoom { // ~2 lines at 12pt
			continue
		}
		// Find next flow sibling with ops.
		next := nextBelowSibling(boxes, idx, boxNode.y)
		if next == nil || !strandsHeading(boxes[idx:], next, page, contentH) {
			continue
		}
		// Move heading + following content together so the heading does not
		// land on top of a line that already snapped to the next page.
		dy := float64(page+1)*contentH - boxNode.y
		if dy > 0 {
			shiftFlowY(res, boxNode.opStart, boxNode.opEnd, boxNode.y, dy)

			changed = true
		}
	}

	return changed
}

// strandsHeading reports whether next leaves a heading on page alone. next
// starting on the following page strands it too, unless a forced break asked
// for that.
func strandsHeading(boxes []*box, next *box, page int, contentH float64) bool {
	nextPage := int(next.y / contentH)
	if nextPage > page+1 {
		return false
	}

	return nextPage <= page || !forcedBreakBetween(boxes, next)
}

// forcedBreakBetween reports a forced break after boxes[0] and up to next.
func forcedBreakBetween(boxes []*box, next *box) bool {
	for _, boxNode := range boxes {
		if boxNode == next {
			break
		}

		if boxNode.style != nil && boxNode.style.PageBreakAfter == pageBreakAlways {
			return true
		}
	}

	return next.style != nil && next.style.PageBreakBefore == pageBreakAlways
}

// nextBelowSibling returns the first flow sibling with ops at or below y.
func nextBelowSibling(boxes []*box, from int, y float64) *box {
	for j := from + 1; j < len(boxes); j++ {
		if boxes[j].opStart <= boxes[j].opEnd && boxes[j].y >= y {
			return boxes[j]
		}
	}

	return nil
}

func isHeadingName(name string) bool {
	switch name {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	}

	return false
}

// normalizeLeadingRoundedCallouts removes a leading continuation gap from a
// short rounded block when no text or image ink precedes it on that page.
//
//nolint:wsl // the 32pt band is the renderer's continuation-gap threshold
func normalizeLeadingRoundedCallouts(res *Result, contentH float64) {
	if res == nil || contentH <= 0 {
		return
	}

	for _, boxNode := range flowBoxList(res) {
		if boxNode.height <= 0 || boxNode.height > contentH*0.35 || !hasRoundedOwnChrome(res, boxNode) {
			continue
		}

		// Match pageBuckets / shiftSamePageFromY: boundary-aligned Y must not
		// fall into the previous page via float truncation.
		page, ok := checkedFlowPageOfY(boxNode.y+layoutEpsilon, contentH)
		if !ok {
			continue
		}

		pageTop := float64(page) * contentH
		leadingOffset := boxNode.y - pageTop
		if leadingOffset <= layoutEpsilon || leadingOffset > 32 {
			continue
		}

		// Same-page only. shiftFlowY would also pull later pages backward
		// and can undo page-break-before:always (fixture-56 domain-05).
		shiftSamePageFromY(res, boxNode.y-layoutCoordEpsilon, page, contentH, pageTop-boxNode.y)
	}
}

func shiftSamePageOps(res *Result, fromY float64, page int, contentH, deltaY float64) {
	for idx := range res.Ops {
		if res.Ops[idx].Fixed || res.Ops[idx].Y < fromY {
			continue
		}

		opPage, ok := checkedFlowPageOfY(res.Ops[idx].Y+layoutEpsilon, contentH)
		if !ok || opPage != page {
			continue
		}

		shiftOpY(&res.Ops[idx], deltaY)
	}
}

func shiftSamePageBoxes(res *Result, fromY float64, page int, contentH, deltaY float64) {
	for _, boxNode := range flowBoxList(res) {
		if boxNode.y < fromY {
			continue
		}

		boxPage, ok := checkedFlowPageOfY(boxNode.y+layoutEpsilon, contentH)
		if !ok || boxPage != page {
			continue
		}

		boxNode.y += deltaY
	}
}

// shiftSamePageFromY applies deltaY to ops and boxes at or below fromY that
// still sit on page. Later pages are left alone.
//
// Page membership uses Y+layoutEpsilon so a coordinate that is exactly
// k*contentH (a forced page-break target) is not classified as the previous
// page via float truncation. Without the bump, normalizeLeadingRoundedCallouts
// can pull the next section's ops backward while leaving its box.y on the
// intended page (fixture-56 domain-09 / page-14 underline).
func shiftSamePageFromY(res *Result, fromY float64, page int, contentH, deltaY float64) {
	if res == nil || deltaY == 0 || contentH <= 0 {
		return
	}

	shiftSamePageOps(res, fromY, page, contentH, deltaY)
	shiftSamePageBoxes(res, fromY, page, contentH, deltaY)
	invalidateFlowIndex(res)
}

// hasRoundedOwnChrome identifies a short block whose background and side rail
// must fragment together. Splitting these callouts leaves the vertical rail
// on the continuation page while the rounded fill starts below it.
//
//nolint:cyclop,wsl // ownership predicate intentionally mirrors paint chrome
func hasRoundedOwnChrome(res *Result, boxNode *box) bool {
	if res == nil || boxNode == nil || boxNode.style == nil || boxNode.opStart < 0 || boxNode.opEnd >= len(res.Ops) {
		return false
	}
	if boxNode.style.BorderRadius <= 0 && boxNode.style.BorderRadiusPercent <= 0 && boxNode.style.BGColor[3] <= 0 {
		return false
	}
	if boxNode.style.BorderLeft.Style != solidKeyword || boxNode.style.BorderLeft.Width <= 2 {
		return false
	}

	hasRail := false

	forEachLineIndex(res.Ops, boxNode.opStart, boxNode.opEnd, func(opIdx, segIdx int) {
		if hasRail {
			return
		}

		op := lineViewAt(res.Ops, opIdx, segIdx)
		if op.Kind == OpLine && op.W == 0 && op.H > 0 &&
			nearLayout(op.X, boxNode.x) && nearLayout(op.Y, boxNode.y) {
			hasRail = true
		}
	})

	return hasRail
}

// preferSplitOverBlank reports whether a keep-together shift would leave an
// unacceptably large empty band on the current page. Shared by avoidInside
// and orphans/widows so dense page-break-inside:avoid lists do not cascade
// expanding gaps between consecutive short blocks.
//
// h should be the border-box height (not ink): line-snap can inflate ink
// across a page boundary without making the box "tall".
func preferSplitOverBlank(remaining, height, contentH float64) bool {
	if contentH <= 0 {
		return false
	}
	// Never blank more than half a page to keep a box together.
	if remaining > contentH*0.5 {
		return true
	}
	// Short/medium boxes (list items, citations, cards ~1-4 lines): only
	// keep-together when nearly at the page end. Each keep-together does
	// shiftFlowY on following siblings; sequences of short avoid items
	// otherwise expand inter-item gaps by remaining on every fixpoint
	// iteration (wiki references left 26-38pt bands).
	if height > 0 && height < contentH*0.35 {
		// Allow at most ~1.2 line-heights of trailing blank (or half the
		// box), whichever is larger - true end-of-page overflow only.
		// Tighter than the prior 24pt/0.75h guard so modest remainders
		// never keep short avoid siblings apart.
		maxBlank := 14.0
		if height*keepTogetherHalfRatio > maxBlank {
			maxBlank = height * keepTogetherHalfRatio
		}

		if remaining > maxBlank {
			return true
		}
	}

	return false
}
