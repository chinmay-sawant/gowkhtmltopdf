package layout

import "github.com/chinmay-sawant/gowkhtmltopdf/internal/css"

// This file carries two bounded helpers that used to be impossible at their
// call sites:
//
//  1. Revert-layer retention. The cascade winner map keeps only the top
//     declaration per property, so when an all:revert-layer declaration in
//     layer B deletes the layer-B winner, the layer-A value it must roll
//     back to has already been discarded. When a pre-scan of the matched
//     declarations sees an all:revert-layer for the element, the cascade
//     additionally retains the best declaration per (property, layer) in a
//     layerLosers map. After the fold, applyRevertLayerRollback installs
//     the best lower-layer loser for every property the reset left absent.
//     Retention is opt-in per element (only when the pre-scan fires), so
//     elements without all:revert-layer pay one cheap pre-scan and no map.
//
//  2. Nested stacking contexts. Each op is stamped at emit time with the
//     innermost stacking context it belongs to and that context's parent
//     (engine stack pushed in pushZ, read in add). Paint order rebuilds
//     the context parent map once per sort and compares root-to-leaf
//     context paths: the first level where two ops sit in different
//     contexts decides by those contexts' z-indexes (creation order on a
//     z tie), so a subtree sorts as a unit under its root context and the
//     inner z-index only orders ops inside the same context. Ops without
//     a stamp (page level, hand-built lists) fall through to the flat
//     comparator in paint_order.go unchanged.

// layerLosers retains the best cascaded declaration per property per layer
// for one element. It is allocated only when the element's matched rules
// contain an all:revert-layer declaration.
type layerLosers map[string]map[int]cascadeWin

// recordLoser folds candidate into the per-layer best table. Every
// candidate is recorded, win or lose, because the eventual winner is only
// known once the reset has deleted its same-layer winner.
func recordLoser(losers layerLosers, prop string, candidate cascadeWin) {
	if losers == nil {
		return
	}

	byLayer := losers[prop]
	if byLayer == nil {
		byLayer = make(map[int]cascadeWin)
		losers[prop] = byLayer
	}

	if current, ok := byLayer[candidate.layer]; !ok || candidate.beats(current) {
		byLayer[candidate.layer] = candidate
	}
}

// cascadeHasRevertLayer reports whether any declaration in decls is an
// all:revert-layer reset. It is the opt-in gate for loser retention.
func cascadeHasRevertLayer(decls []css.Declaration) bool {
	for _, d := range decls {
		if d.Prop == allProperty && resetValue(d.Value) == resetRevertLayer {
			return true
		}
	}

	return false
}

func cascadeHitsHaveRevertLayer(hits []ruleHit) bool {
	for _, hit := range hits {
		if cascadeHasRevertLayer(hit.rule.Decls) {
			return true
		}
	}

	return false
}

// applyRevertLayerRollback runs after the cascade fold. If the surviving
// all winner is revert-layer, every resettable property the reset deleted
// (absent from wins) rolls back to the best retained declaration from a
// layer below the reset's layer. Properties still present keep their
// winner: a later declaration that beats the reset, a higher-layer
// winner, and a lower-layer winner that arrived before the reset but was
// never deleted all survive untouched. Properties with no eligible loser
// stay absent and take the unset fallback in applyRawToUsed (inherit when
// inherited, initial otherwise), matching the pre-retention behavior.
func applyRevertLayerRollback(wins map[string]cascadeWin, losers layerLosers) {
	if losers == nil {
		return
	}

	reset, ok := wins[allProperty]
	if !ok || reset.value != resetRevertLayer {
		return
	}

	for prop, byLayer := range losers {
		if !resetsProperty(prop) {
			continue
		}

		if _, present := wins[prop]; present {
			continue
		}

		if best, found := bestLoserBelowReset(byLayer, reset); found {
			wins[prop] = best
		}
	}
}

func bestLoserBelowReset(byLayer map[int]cascadeWin, reset cascadeWin) (cascadeWin, bool) {
	var best cascadeWin

	found := false

	for layer, win := range byLayer {
		if layer == reset.layer || !layerBeats(reset.layer, layer) || win.beats(reset) {
			continue
		}

		if !found || layerBeats(layer, best.layer) {
			best, found = win, true
		}
	}

	return best, found
}

// stackCtxFrame is one pushZ scope in the engine stacking-context stack.
// Exactly one frame is pushed per pushZ call; id is 0 when the element
// creates no context, so popping is unconditional and balanced.
type stackCtxFrame struct {
	id     int32
	parent int32
}

// stampPushZ enters one element's stacking scope after
// enterStackingContext has applied the same creation test to e.zIndex:
// an explicit z-index, or transform, opacity, blend, or isolation. The
// new context's parent is the innermost enclosing context.
func (e *engine) stampPushZ(style ResolvedStyle, createsBlendContext bool) {
	parent, _ := e.stackTopCtx()
	frame := stackCtxFrame{id: 0, parent: parent}

	if style.ZIndexSet || style.HasTransform || style.Opacity < 1 || createsBlendContext {
		e.nextStackCtx++
		frame.id = e.nextStackCtx
	}

	e.stackCtxs = append(e.stackCtxs, frame)
}

// stampPopZ leaves the innermost pushZ scope.
func (e *engine) stampPopZ() {
	if n := len(e.stackCtxs); n > 0 {
		e.stackCtxs = e.stackCtxs[:n-1]
	}
}

// stackTopCtx returns the innermost context id and its parent, or zeros
// at page level.
func (e *engine) stackTopCtx() (int32, int32) {
	for idx := len(e.stackCtxs) - 1; idx >= 0; idx-- {
		if e.stackCtxs[idx].id != 0 {
			return e.stackCtxs[idx].id, e.stackCtxs[idx].parent
		}
	}

	return 0, 0
}

// stackCtx returns the op's stamped innermost context and its parent.
func (op *Op) stackCtx() (int32, int32) {
	if op == nil || op.opExtra == nil {
		return 0, 0
	}

	return op.opExtra.StackCtxID, op.opExtra.StackCtxParentID
}

// stampStackCtx stamps the engine's innermost context onto the op. Ops at
// page level keep the zero stamp and allocate nothing.
func (op *Op) stampStackCtx(e *engine) {
	ctxID, parent := e.stackTopCtx()
	if ctxID == 0 {
		return
	}

	extra := op.detachExtra()
	extra.StackCtxID = ctxID
	extra.StackCtxParentID = parent
}

// stackOrder is the per-sort index over stamped ops: context parent chain
// plus the z-index each context was created with.
type stackOrder struct {
	parent map[int32]int32
	zOf    map[int32]int32
}

// buildStackOrder rebuilds the context tree from one op list. An op's
// stamped ZIndex is its innermost context's z-index, so the first op seen
// for a context records that context's level.
func buildStackOrder(ops []Op) stackOrder {
	order := stackOrder{
		parent: make(map[int32]int32),
		zOf:    make(map[int32]int32),
	}

	for idx := range ops {
		ctxID, parent := ops[idx].stackCtx()
		if ctxID == 0 {
			continue
		}

		order.parent[ctxID] = parent

		if _, ok := order.zOf[ctxID]; !ok {
			var z int32
			if ops[idx].ZIndexSet {
				z = ops[idx].ZIndex
			}

			order.zOf[ctxID] = z
		}
	}

	return order
}

// path returns the context chain root-first for one context id. The walk
// is capped at the number of known contexts so a corrupt parent cycle
// cannot spin.
func (order stackOrder) path(id int32) []int32 {
	var rev []int32

	for cur := id; cur != 0 && len(rev) <= len(order.parent); cur = order.parent[cur] {
		rev = append(rev, cur)
	}

	for lo, hi := 0, len(rev)-1; lo < hi; lo, hi = lo+1, hi-1 {
		rev[lo], rev[hi] = rev[hi], rev[lo]
	}

	return rev
}

// compare orders two ops by their context paths. It returns 0 when the
// paths are equal or one prefixes the other (the flat comparator decides
// inside one context), and -1/+1 when the first differing context level
// decides: lower context z-index first, lower context id (creation
// order) on a z tie.
func (order stackOrder) compare(left, right *Op) int {
	leftID, _ := left.stackCtx()
	rightID, _ := right.stackCtx()

	if leftID == 0 || rightID == 0 || len(order.parent) == 0 {
		return 0
	}

	leftPath, rightPath := order.path(leftID), order.path(rightID)

	for level := 0; level < len(leftPath) && level < len(rightPath); level++ {
		if leftPath[level] == rightPath[level] {
			continue
		}

		if leftZ, rightZ := order.zOf[leftPath[level]], order.zOf[rightPath[level]]; leftZ != rightZ {
			return cmpInt32(leftZ, rightZ)
		}

		return cmpInt32(leftPath[level], rightPath[level])
	}

	return 0
}

func cmpInt32(left, right int32) int {
	switch {
	case left < right:
		return -1
	case left > right:
		return 1
	default:
		return 0
	}
}
