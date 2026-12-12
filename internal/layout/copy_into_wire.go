package layout

// copy-into consumer (phase 102.7.3): an element with a valid
// copy-into declaration also paints a copy of itself inside every
// flow-from region named by its entries. The original paints in place;
// the copy is additional paint, mirroring the draft model where the
// element is duplicated into the named fragment container.
//
// Upstream Blinkless at
// github.com/chinmay-sawant/blinkless@v0.1.16-allocfix.3.0.20261211122227-12057074894d
// has no such layout consumer. Its semantics, read from source:
//
//   - declared_frag.go:162 copyIntoLevel accepts element, content,
//     text, or attr(name) as the <content-level>; normalizeCopyInto
//     (declared_frag.go:179) accepts none or a comma list of
//     <ident> <content-level> entries.
//   - frag_outline.go:99 CopiedFragment is "the element text (or
//     attribute value) under a name a host can place elsewhere, such
//     as in a running header"; CopiedFragments (frag_outline.go:112)
//     walks the tree in document order, entries in declaration order
//     within an element, and copy-into: none adds nothing.
//   - copiedFromList (frag_outline.go:157) sets the copied text from
//     bookmarkElementText(node) for every non-attr level: element,
//     content and text all yield the same descendant text (script and
//     style subtrees skipped, whitespace collapsed, per
//     bookmark_outline.go:495). Only attr(name) differs: the text is
//     the named attribute value (frag_outline.go:168).
//
// So upstream defines the names, the level words and a host-facing
// text export, but no placement. The placement below is the bounded
// local wiring the phase asks for, following the batch 7 named-flow
// region model in flow_wrap_wire.go. Level mapping for painting:
//
//   - element: the whole subtree, content ops plus the deferred
//     background/border chrome of the source box and its descendants.
//   - content: the subtree content ops plus descendant chrome, with
//     the source element's own chrome left out (children only).
//   - text: OpText and OpBullet ops of the subtree only. No chrome
//     and no images, which is the paint form of upstream's
//     descendant-text export.
//   - attr(name): one text op carrying the attribute value. It
//     clones the first text op in the source range for font, size and
//     color when one exists, and is synthesized from the source
//     style otherwise. An empty attribute value paints nothing.
//
// Mechanism: op copying at finalize, before finalizeChrome merges
// deferred chrome (the same settle point finishNamedFlowsWire uses
// for flow remainders). Re-laying out a cloned subtree inside the
// region was rejected: a region can precede its source in document
// order, so the source ops may not exist when the region builds, and
// a second build would re-register floats, anchors, counters and
// footnotes into the live engine. Copying the settled ops needs none
// of that, and the batch 7 overflow adoption already translates op
// ranges this way. Copies append at the end of e.ops, so they paint
// above the region background chrome and below nothing; pagination
// still assigns them by their translated Y.
//
// Bounds:
//
//   - The first flow-from box in box-tree preorder for a name
//     receives the copies. Later regions with the same name get
//     none (the batch 7 chain serves flow-into remainders, not
//     copies). Matching is case-insensitive, like the planner.
//   - Copies stack in document order (box-tree preorder, then
//     declaration order within an element) starting at the region
//     content top, after any flow-into content already placed in
//     that region. Each copy advances the cursor by the source box
//     height (element), its content height (content), or its text
//     extent (text and attr).
//   - A region with a definite content height clips copies at the
//     cut, the same rule as flow-into overflow: a copied op whose
//     translated Y reaches the cut is dropped, ops straddling the
//     cut keep whole. There is no horizontal clip.
//   - Copied ops are clones with fresh IDs. Fixed, pinned, sticky,
//     positioned, z-index, transform and stacking-context stamps are
//     cleared, group markers and OpUnknown boundary ops are dropped,
//     baked corner-shape outlines are dropped, and structure tags
//     are detached. A copy therefore paints plain at the region
//     position without inheriting the source's page or layer
//     behavior, and no box owns it, so box-range passes (transform
//     stamps, overflow clips) skip it.
//   - Deferred chrome is flattened ahead of the copy's content ops,
//     so descendant background/content interleaving inside one copy
//     is not preserved. Sources are boxes: only elements that build
//     a box (block-level and replaced content in practice) copy;
//     repeat boxes for one node copy once from the first box.
//   - A source with no region paints normally and copies nowhere.
//     A region with no source keeps batch 7 behavior: its own
//     children are withheld and only copies land in it.

import (
	"slices"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// copyIntoRegionWire is one flow-from box booked for copy placement.
type copyIntoRegionWire struct {
	box        *box
	contentX   float64
	contentTop float64
	cutY       float64 // 0 when the region height is indefinite
	cursorY    float64
}

// emitCopyIntoWire appends copy-into copies for every booked source
// into its named region. It runs from finishNamedFlowsWire, after
// flow remainders settle and before the chrome merge remaps op
// ranges, so source ranges and deferred chrome are still in build
// coordinates.
//
//nolint:cyclop // emitCopyIntoWire keeps its decision branches together
func (e *engine) emitCopyIntoWire(root *box) {
	if root == nil || e.noEmit {
		return
	}

	var boxes []*box

	flattenBoxes(root, &boxes)

	regions := e.copyIntoRegionsWire(boxes)
	if len(regions) == 0 {
		return
	}

	origLen := len(e.ops)
	seenSource := make(map[*html.Node]bool)

	for _, src := range boxes {
		if src == nil || src.node == nil || src.style == nil || seenSource[src.node] {
			continue
		}

		entries, ok := copyIntoEntriesWire(src.style.CopyInto)
		if !ok {
			continue
		}

		seenSource[src.node] = true

		for _, entry := range entries {
			region := regions[strings.ToLower(entry[0])]
			if region == nil || region.box == src {
				continue
			}

			e.emitOneCopyIntoWire(src, entry[1], region, origLen)
		}
	}
}

// copyIntoEntriesWire parses a stored copy-into value into its
// name/level entries. none, wide keywords and malformed values add
// nothing, matching AppendNamedFlowCopies.
func copyIntoEntriesWire(value string) ([namedFlowMaxCopyIntoEntries][2]string, bool) {
	var entries [namedFlowMaxCopyIntoEntries][2]string

	trimmed := strings.TrimSpace(value)
	if trimmed == "" || namedFlowIsWide(trimmed) || strings.EqualFold(trimmed, namedFlowKeywordNone) {
		return entries, false
	}

	if _, ok := namedFlowCopyEntries(trimmed, &entries); !ok {
		return entries, false
	}

	return entries, true
}

// copyIntoRegionsWire books the first flow-from box per name in
// box-tree preorder. The cursor starts below any flow-into content
// already placed in the region.
func (e *engine) copyIntoRegionsWire(boxes []*box) map[string]*copyIntoRegionWire {
	regions := make(map[string]*copyIntoRegionWire)
	seenNode := make(map[*html.Node]bool)

	for _, regionBox := range boxes {
		if regionBox == nil || regionBox.node == nil || regionBox.style == nil {
			continue
		}

		name := regionBox.style.FlowFrom
		if name == "" || seenNode[regionBox.node] {
			continue
		}

		key := strings.ToLower(name)
		if _, booked := regions[key]; booked {
			continue
		}

		seenNode[regionBox.node] = true
		contentX, contentTop := e.copyIntoContentOriginWire(regionBox)

		region := &copyIntoRegionWire{ //nolint:exhaustruct // cutY fills below
			box:        regionBox,
			contentX:   contentX,
			contentTop: contentTop,
			cursorY:    contentTop + e.copyIntoPlacedHeightWire(regionBox, contentTop),
		}

		if limit, ok := e.namedFlowContentLimitWire(regionBox.style); ok {
			region.cutY = contentTop + limit
		}

		regions[key] = region
	}

	return regions
}

// copyIntoPlacedHeightWire is the height of content already placed
// in a region box (flow-into children), so copies stack after it.
func (e *engine) copyIntoPlacedHeightWire(regionBox *box, contentTop float64) float64 {
	placed := 0.0

	for _, child := range regionBox.children {
		if child == nil {
			continue
		}

		if bottom := child.y + child.height - contentTop; bottom > placed {
			placed = bottom
		}
	}

	return placed
}

// copyIntoContentOriginWire returns the content-box top-left of a
// box in canvas coordinates.
func (e *engine) copyIntoContentOriginWire(boxNode *box) (float64, float64) {
	if boxNode == nil || boxNode.style == nil {
		return 0, 0
	}

	sty := boxNode.style
	contentX := boxNode.x + e.scalePt(sty.PaddingLeft) +
		e.scalePt(borderLayoutWidth(sty, sty.BorderLeft))
	contentTop := boxNode.y + e.scalePt(sty.PaddingTop) +
		e.scalePt(borderLayoutWidth(sty, sty.BorderTop))

	return contentX, contentTop
}

// emitOneCopyIntoWire paints one copy of src at the region cursor
// and advances the cursor by the copy height.
func (e *engine) emitOneCopyIntoWire(src *box, level string, region *copyIntoRegionWire, origLen int) {
	srcContentX, srcContentTop := e.copyIntoContentOriginWire(src)

	painted, height := e.copyIntoPaintWire(src, level, region, origLen, srcContentX, srcContentTop)
	if !painted {
		return
	}

	region.cursorY += height
}

// copyIntoPaintWire selects and appends the ops for one level. It
// reports whether anything was selected and the copy height for
// stacking, measured before clipping.
func (e *engine) copyIntoPaintWire(
	src *box, level string, region *copyIntoRegionWire, origLen int, srcContentX, srcContentTop float64,
) (bool, float64) {
	switch {
	case strings.EqualFold(level, namedFlowKeywordText):
		return e.copyIntoTextOpsWire(src, region, origLen, srcContentX, srcContentTop)
	case strings.EqualFold(level, namedFlowKeywordElement):
		return e.copyIntoSubtreeOpsWire(src, region, origLen, src.x, src.y, true)
	case strings.EqualFold(level, namedFlowKeywordContent):
		return e.copyIntoSubtreeOpsWire(src, region, origLen, srcContentX, srcContentTop, false)
	default:
		return e.copyIntoAttrOpWire(src, level, region, origLen, srcContentX, srcContentTop)
	}
}

// copyIntoSubtreeOpsWire paints a subtree copy: deferred chrome
// first (the source box included only at element level), then the
// content ops in the source op range. Height is the box height at
// element level and the content height at content level.
//
//nolint:cyclop // copyIntoSubtreeOpsWire keeps its decision branches together
func (e *engine) copyIntoSubtreeOpsWire(
	src *box, region *copyIntoRegionWire, origLen int, originX, originY float64, includeOwnChrome bool,
) (bool, float64) {
	deltaX := region.contentX - originX
	deltaY := region.cursorY - originY
	painted := false

	subtree := make(map[*box]bool)
	collectCopySubtreeWire(src, subtree)

	for idx := range e.deferredChrome {
		entry := &e.deferredChrome[idx]
		if entry.b == src && !includeOwnChrome {
			continue
		}

		if !subtree[entry.b] {
			continue
		}

		for _, chromeOp := range entry.ops {
			if e.appendCopyIntoOpWire(chromeOp, deltaX, deltaY, region.cutY) {
				painted = true
			}
		}
	}

	if src.opEnd >= src.opStart {
		// An empty range is legitimate here: a chrome-only source
		// (empty background box) still copies its chrome above.
		for idx := src.opStart; idx <= src.opEnd && idx < origLen; idx++ {
			if e.appendCopyIntoOpWire(e.ops[idx], deltaX, deltaY, region.cutY) {
				painted = true
			}
		}
	}

	if includeOwnChrome {
		return painted, src.height
	}

	return painted, e.copyIntoContentHeightWire(src)
}

// copyIntoTextOpsWire paints the text level: OpText and OpBullet ops
// of the source range only, translated from the source content
// origin. Height is the selected text extent.
//
//nolint:cyclop // copyIntoTextOpsWire keeps its decision branches together
func (e *engine) copyIntoTextOpsWire(
	src *box, region *copyIntoRegionWire, origLen int, srcContentX, srcContentTop float64,
) (bool, float64) {
	if src.opEnd < src.opStart {
		return false, 0
	}

	deltaX := region.contentX - srcContentX
	deltaY := region.cursorY - srcContentTop
	painted := false
	top, bottom, haveText := 0.0, 0.0, false

	for idx := src.opStart; idx <= src.opEnd && idx < origLen; idx++ {
		paintOp := e.ops[idx]
		if paintOp.Kind != OpText && paintOp.Kind != OpBullet {
			continue
		}

		if e.appendCopyIntoOpWire(paintOp, deltaX, deltaY, region.cutY) {
			painted = true
		}

		opTop, opBottom := copyIntoTextExtentWire(paintOp)
		if !haveText || opTop < top {
			top = opTop
		}

		if !haveText || opBottom > bottom {
			bottom = opBottom
		}

		haveText = true
	}

	if !haveText {
		return false, 0
	}

	return painted, bottom - top
}

// copyIntoAttrOpWire paints the attr(name) level: one text op with
// the attribute value, cloned from the first text op in the source
// range when present.
func (e *engine) copyIntoAttrOpWire(
	src *box, level string, region *copyIntoRegionWire, origLen int, srcContentX, srcContentTop float64,
) (bool, float64) {
	if src.node == nil {
		return false, 0
	}

	arg := ""
	if prefix := len(namedFlowKeywordAttrPrefix); len(level) > prefix {
		arg = level[prefix : len(level)-1]
	}

	if arg == "" {
		return false, 0
	}

	value := strings.TrimSpace(src.node.Attribute(arg))
	if value == "" {
		return false, 0
	}

	deltaX := region.contentX - srcContentX
	deltaY := region.cursorY - srcContentTop

	for idx := src.opStart; src.opEnd >= src.opStart && idx <= src.opEnd && idx < origLen; idx++ {
		paintOp := e.ops[idx]
		if paintOp.Kind != OpText {
			continue
		}

		paintOp.Text = value

		if e.appendCopyIntoOpWire(paintOp, deltaX, deltaY, region.cutY) {
			top, bottom := copyIntoTextExtentWire(paintOp)

			return true, bottom - top
		}

		return false, 0
	}

	return e.copyIntoSyntheticAttrOpWire(src, value, region)
}

// copyIntoSyntheticAttrOpWire builds the attr text op from the
// source style when the source range holds no text op to clone.
func (e *engine) copyIntoSyntheticAttrOpWire(src *box, value string, region *copyIntoRegionWire) (bool, float64) {
	if src.style == nil {
		return false, 0
	}

	sty := src.style
	size := e.scalePt(sty.FontSize)
	height := e.scalePt(lineHeightOf(sty))

	paintOp := decorateTextOp(Op{ //nolint:exhaustruct // intentional zero fields
		Kind: OpText, X: region.contentX, Y: region.cursorY + size*4/5,
		W: e.measureTextFace(value, sty), H: height,
		Text: value, Font: e.faceFor(sty), Size: size,
		R: sty.Color[0], G: sty.Color[1], B: sty.Color[2],
	}, sty)

	if !e.appendCopyIntoOpWire(paintOp, 0, 0, region.cutY) {
		return false, 0
	}

	return true, height
}

// copyIntoContentHeightWire is a box's used content height: its
// border-box height minus scaled padding and border widths.
func (e *engine) copyIntoContentHeightWire(src *box) float64 {
	if src == nil || src.style == nil {
		return 0
	}

	sty := src.style
	height := src.height - e.scalePt(sty.PaddingTop+sty.PaddingBottom) -
		e.scalePt(borderLayoutWidth(sty, sty.BorderTop)+borderLayoutWidth(sty, sty.BorderBottom))

	if height < 0 {
		return 0
	}

	return height
}

// copyIntoTextExtentWire returns the vertical extent of one text op
// in canvas coordinates: line top above the baseline, ink bottom
// below it.
func copyIntoTextExtentWire(paintOp Op) (float64, float64) {
	top := paintOp.Y - paintOp.H
	bottom := paintOp.Y + paintOp.InkDescent

	if paintOp.InkDescent <= 0 {
		bottom = paintOp.Y
	}

	return top, bottom
}

// collectCopySubtreeWire records src and every descendant box.
func collectCopySubtreeWire(src *box, subtree map[*box]bool) {
	if src == nil || subtree[src] {
		return
	}

	subtree[src] = true

	for _, child := range src.children {
		collectCopySubtreeWire(child, subtree)
	}
}

// appendCopyIntoOpWire clones one op, clears the stamps that tie it
// to the source position, translates it into the region, and
// appends it unless the region cut drops it. Group boundary markers
// and no-ops never copy.
func (e *engine) appendCopyIntoOpWire(paintOp Op, deltaX, deltaY, cutY float64) bool {
	if paintOp.Kind == OpUnknown || paintOp.Kind == opKindNoop {
		return false
	}

	if cutY > 0 && paintOp.Y+deltaY >= cutY {
		return false
	}

	copied := paintOp.Clone()
	copied.ID = 0

	e.nextOpID++
	copied.ID = e.nextOpID

	if copied.Grid != nil {
		copied.Grid = &GridRun{Segs: slices.Clone(copied.Grid.Segs)}
	}

	copied.Fixed = false
	copied.Pinned = false
	copied.StickyID = 0
	copied.Positioned = false
	copied.PositionedSeq = 0
	copied.ZIndex = 0
	copied.ZIndexSet = false
	copied.XformSet = false
	copied.Xform = Matrix2D{A: 0, B: 0, C: 0, D: 0, E: 0, F: 0}

	if copied.opExtra != nil {
		copied.opExtra.StructElem = nil
		copied.opExtra.BlendGroup = nil
		copied.opExtra.GroupMark = 0
		copied.opExtra.StackCtxID = 0
		copied.opExtra.StackCtxParentID = 0
		copied.opExtra.IsCanvasBackground = false
		copied.opExtra.IsOutline = false
		copied.opExtra.PathPoints = nil
		copied.opExtra.bgFixed = nil
	}

	shiftOpX(&copied, deltaX)
	shiftOpY(&copied, deltaY)

	e.ops = append(e.ops, copied)

	return true
}
