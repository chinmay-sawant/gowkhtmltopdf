package layout

import (
	"math"
	"slices"
	"strings"
)

// Copy-into for the Blinkless bridge. Blinkless exports the copy-into and
// flow-from declarations through PrintBox but places nothing, so the bridge
// copies settled ops into the first flow-from region of each name, the same
// model copy_into_wire.go used on the legacy engine: the original paints in
// place, the copy stacks in the region content box, and a region with a
// definite height drops copies that reach its cut.

type bridgeCopyRegion struct {
	box        *box
	contentX   float64
	contentTop float64
	cutY       float64
	cursorY    float64
}

type bridgeCopier struct {
	res    *Result
	origN  int
	nextID uint64
}

// applyBlinklessCopyInto appends the copies after all original ops.
func applyBlinklessCopyInto(res *Result) {
	if res == nil || len(res.boxes) == 0 {
		return
	}

	regions := bridgeCopyRegions(res.boxes)
	if len(regions) == 0 {
		return
	}

	copier := &bridgeCopier{res: res, origN: len(res.Ops)}

	for idx := range res.Ops {
		if id := res.Ops[idx].ID; id > copier.nextID {
			copier.nextID = id
		}
	}

	seen := make(map[*box]bool)

	for _, src := range res.boxes {
		if src == nil || src.style == nil || seen[src] {
			continue
		}

		entries, ok := copyIntoEntriesWire(src.style.CopyInto)
		if !ok {
			continue
		}

		seen[src] = true

		for _, entry := range entries {
			region := regions[strings.ToLower(entry[0])]
			if region == nil || region.box == src {
				continue
			}

			copier.emitOne(src, entry[1], region)
		}
	}
}

func bridgeCopyRegions(boxes []*box) map[string]*bridgeCopyRegion {
	regions := make(map[string]*bridgeCopyRegion)

	for _, regionBox := range boxes {
		if regionBox == nil || regionBox.style == nil || regionBox.style.FlowFrom == "" {
			continue
		}

		key := strings.ToLower(regionBox.style.FlowFrom)
		if _, booked := regions[key]; booked {
			continue
		}

		contentX, contentTop := bridgeContentOrigin(regionBox)
		placed := 0.0

		for _, child := range regionBox.children {
			if child != nil {
				placed = math.Max(placed, child.y+child.height-contentTop)
			}
		}

		region := &bridgeCopyRegion{
			box: regionBox, contentX: contentX, contentTop: contentTop, cursorY: contentTop + placed,
		}

		if sty := regionBox.style; sty.Height >= 0 {
			limit := sty.Height
			if sty.BoxSizing == "border-box" {
				limit -= sty.PaddingTop + sty.PaddingBottom + sty.BorderTop.Width + sty.BorderBottom.Width
			}

			if limit > 0 {
				region.cutY = contentTop + limit
			}
		}

		regions[key] = region
	}

	return regions
}

func bridgeContentOrigin(boxNode *box) (float64, float64) {
	sty := boxNode.style

	return boxNode.x + sty.PaddingLeft + sty.BorderLeft.Width, boxNode.y + sty.PaddingTop + sty.BorderTop.Width
}

func bridgeContentHeight(src *box) float64 {
	sty := src.style
	height := src.height - sty.PaddingTop - sty.PaddingBottom - sty.BorderTop.Width - sty.BorderBottom.Width

	return math.Max(height, 0)
}

func (c *bridgeCopier) emitOne(src *box, level string, region *bridgeCopyRegion) {
	srcX, srcTop := bridgeContentOrigin(src)

	var (
		painted bool
		height  float64
	)

	switch {
	case strings.EqualFold(level, namedFlowKeywordText):
		painted, height = c.textOps(src, region, srcX, srcTop)
	case strings.EqualFold(level, namedFlowKeywordElement):
		painted, height = c.subtreeOps(src, region, src.x, src.y, true)
	case strings.EqualFold(level, namedFlowKeywordContent):
		painted, height = c.subtreeOps(src, region, srcX, srcTop, false)
	default:
		painted, height = c.attrOp(src, level, region, srcX, srcTop)
	}

	if painted {
		region.cursorY += height
	}
}

func (c *bridgeCopier) opRange(src *box) (int, int, bool) {
	if src.opEnd < src.opStart || src.opStart < 0 {
		return 0, 0, false
	}

	return src.opStart, min(src.opEnd, c.origN-1), true
}

func (c *bridgeCopier) subtreeOps(
	src *box, region *bridgeCopyRegion, originX, originY float64, ownChrome bool,
) (bool, float64) {
	deltaX := region.contentX - originX
	deltaY := region.cursorY - originY
	painted := false

	if start, end, ok := c.opRange(src); ok {
		for idx := start; idx <= end; idx++ {
			op := c.res.Ops[idx]
			if !ownChrome && bridgeIsOwnChrome(&op, src) {
				continue
			}

			if c.append(op, deltaX, deltaY, region.cutY) {
				painted = true
			}
		}
	}

	if ownChrome {
		return painted, src.height
	}

	return painted, bridgeContentHeight(src)
}

// bridgeIsOwnChrome reports a fill or stroke op that paints the source box
// itself (same rect), which content level leaves out.
func bridgeIsOwnChrome(op *Op, src *box) bool {
	if op.Kind != OpFillRect && op.Kind != OpStrokeRect {
		return false
	}

	const eps = 0.5

	return math.Abs(op.X-src.x) < eps && math.Abs(op.Y-src.y) < eps &&
		math.Abs(op.W-src.w) < eps && math.Abs(op.H-src.height) < eps
}

func (c *bridgeCopier) textOps(src *box, region *bridgeCopyRegion, srcX, srcTop float64) (bool, float64) {
	start, end, ok := c.opRange(src)
	if !ok {
		return false, 0
	}

	deltaX := region.contentX - srcX
	deltaY := region.cursorY - srcTop
	painted := false
	top, bottom, have := 0.0, 0.0, false

	for idx := start; idx <= end; idx++ {
		op := c.res.Ops[idx]
		if op.Kind != OpText && op.Kind != OpBullet {
			continue
		}

		if c.append(op, deltaX, deltaY, region.cutY) {
			painted = true
		}

		opTop, opBottom := copyIntoTextExtentWire(op)
		if !have || opTop < top {
			top = opTop
		}

		if !have || opBottom > bottom {
			bottom = opBottom
		}

		have = true
	}

	if !have {
		return false, 0
	}

	return painted, bottom - top
}

func (c *bridgeCopier) attrOp(src *box, level string, region *bridgeCopyRegion, srcX, srcTop float64) (bool, float64) {
	if src.node == nil {
		return false, 0
	}

	arg := ""
	if prefix := len(namedFlowKeywordAttrPrefix); len(level) > prefix {
		arg = level[prefix : len(level)-1]
	}

	value := strings.TrimSpace(src.node.Attribute(arg))
	if arg == "" || value == "" {
		return false, 0
	}

	start, end, ok := c.opRange(src)
	if !ok {
		return false, 0
	}

	for idx := start; idx <= end; idx++ {
		op := c.res.Ops[idx]
		if op.Kind != OpText {
			continue
		}

		op.Text = value

		if c.append(op, region.contentX-srcX, region.cursorY-srcTop, region.cutY) {
			top, bottom := copyIntoTextExtentWire(op)

			return true, bottom - top
		}

		return false, 0
	}

	return false, 0
}

func (c *bridgeCopier) append(op Op, deltaX, deltaY, cutY float64) bool {
	if op.Kind == OpUnknown || op.Kind == opKindNoop {
		return false
	}

	if cutY > 0 && op.Y+deltaY >= cutY {
		return false
	}

	copied := op.Clone()
	c.nextID++
	copied.ID = uint64(c.nextID)

	if copied.Grid != nil {
		copied.Grid = &GridRun{Segs: slices.Clone(copied.Grid.Segs)}
	}

	copied.Fixed, copied.Pinned, copied.StickyID = false, false, 0
	copied.Positioned, copied.PositionedSeq = false, 0
	copied.ZIndex, copied.ZIndexSet = 0, false
	copied.XformSet = false
	copied.Xform = Matrix2D{}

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

	c.res.Ops = append(c.res.Ops, copied)

	return true
}
