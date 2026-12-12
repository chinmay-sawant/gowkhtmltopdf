package layout

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const (
	clipRectFieldCount   = 4
	clipValidateFontSize = 12
)

const (
	clipRuleProp = "clip-rule"
)

// groupFrame is one open element group while a page fragment is painted.
type groupFrame struct {
	group   *BlendGroup
	content *pdf.Content
}

// groupStack tracks CSS element groups across the paint of one page or header
// band. Operations carry their group pointer, so page splits and paint-order
// reordering cannot detach a fragment from its group: each page fragment is
// buffered and composited on its own (the page-fragment subset), and no
// operation is ever dropped. Frames nest by the group parent chain, not by
// open order, so a sibling operation that paint order sorts between a group's
// members still paints into the parent stream. Groups nest: an inner group's
// Form XObject is emitted into the enclosing group's buffer.
type groupStack struct {
	page      *pdf.Page
	bbox      [4]float64
	remaining map[*BlendGroup]int
	frames    []groupFrame
	// Canvas-to-PDF geometry for soft-mask form placement
	// (mask_place.go placedMask). geomSet is false until the
	// paint entry points record it, keeping legacy placement.
	geomPageIdx  int
	geomContentH float64
	geomMarginL  float64
	geomMarginT  float64
	geomPageH    float64
	geomSet      bool
}

func newGroupStack(page *pdf.Page) groupStack {
	stack := groupStack{ //nolint:exhaustruct // remaining and frames fill during painting
		page: page,
	}
	if page != nil {
		// The form content paints in page coordinates, so the page box is a
		// conservative bounding box that never clips a group fragment.
		stack.bbox = [4]float64{0, 0, page.Width(), page.Height()}
	}

	return stack
}

// hasBlendGroups reports whether any op belongs to a CSS element group or
// marks one. Paint skips all group bookkeeping when this is false, keeping the
// ungrouped path a no-op.
func hasBlendGroups(ops []Op) bool {
	for i := range ops {
		if ops[i].Group() != nil || ops[i].GroupBoundary() != 0 {
			return true
		}
	}

	return false
}

// groupPaints reports whether the operation writes pixels a group must own.
func groupPaints(op *Op) bool {
	if op == nil || op.GroupBoundary() != 0 {
		return false
	}

	return op.Kind != opKindNoop && op.Kind != OpLinkURI
}

// prepare counts, per page fragment, how many paint operations reference each
// group. A group closes after its last counted operation has been painted.
func (s *groupStack) prepare(ops []Op, orders ...[]int) {
	for _, order := range orders {
		for _, idx := range order {
			if idx < 0 || idx >= len(ops) {
				continue
			}

			if !groupPaints(&ops[idx]) {
				continue
			}

			for group := ops[idx].Group(); group != nil; group = group.Parent {
				if s.remaining == nil {
					s.remaining = map[*BlendGroup]int{}
				}

				s.remaining[group]++
			}
		}
	}
}

// target returns the content stream that accepts op's paint: the buffer owned
// by the operation's own group chain, or fallback when the operation belongs
// to no group. Routing by the operation's group, not by the innermost open
// frame, is what keeps a plain sibling that paint order sorts between a
// group's operations from being captured by that group's buffer.
func (s *groupStack) target(op *Op, fallback *pdf.Content) *pdf.Content {
	if group := op.Group(); group != nil {
		if content := s.frameContent(group); content != nil {
			return content
		}
	}

	return fallback
}

// frameContent returns the open frame's buffer for group, or nil.
func (s *groupStack) frameContent(group *BlendGroup) *pdf.Content {
	for idx := len(s.frames) - 1; idx >= 0; idx-- {
		if s.frames[idx].group == group {
			return s.frames[idx].content
		}
	}

	return nil
}

// enter opens every group buffer in the operation's chain that is not open
// yet, outermost first. Each new frame nests inside its parent group's buffer
// (or fallback at the page root), so two sibling groups become two sibling
// forms no matter how their operations interleave in paint order.
func (s *groupStack) enter(op *Op, fallback *pdf.Content) {
	group := op.Group()
	if group == nil || s.page == nil || s.page.Doc() == nil {
		return
	}

	for _, node := range groupChain(group) {
		if s.frameContent(node) != nil {
			continue
		}

		parent := fallback
		if content := s.frameContent(node.Parent); content != nil {
			parent = content
		}

		s.frames = append(s.frames, groupFrame{group: node, content: parent.BeginTransparencyGroup()})
	}
}

// leave decrements the operation's group counts and closes every group whose
// last fragment operation has now been painted. A frame closes into its parent
// group's buffer (or the fallback stream at the root) once no open descendant
// still needs it, so closing order never reparents an open sibling.
func (s *groupStack) leave(op *Op, fallback *pdf.Content) error {
	group := op.Group()
	if group == nil {
		return nil
	}

	for node := group; node != nil; node = node.Parent {
		s.remaining[node]--
	}

	return s.closeReady(fallback)
}

// closeReady composes every frame whose counted operations have all painted,
// deepest first so a child form lands in its parent's buffer before the parent
// closes. Counts guarantee remaining[parent] >= remaining[child], so a parent
// only becomes ready after every descendant frame it owns.
func (s *groupStack) closeReady(fallback *pdf.Content) error {
	for {
		ready, readyDepth := -1, -1

		for idx := range s.frames {
			if s.remaining[s.frames[idx].group] > 0 {
				continue
			}

			if depth := groupDepth(s.frames[idx].group); depth > readyDepth {
				ready, readyDepth = idx, depth
			}
		}

		if ready < 0 {
			return nil
		}

		frame := s.frames[ready]
		s.frames = append(s.frames[:ready], s.frames[ready+1:]...)

		parent := fallback
		if content := s.frameContent(frame.group.Parent); content != nil {
			parent = content
		}

		var err error

		if frame.group.Mask != nil {
			err = parent.EndTransparencyGroupWithSoftMask(frame.content, frame.group.Mode, s.bbox, s.placedMask(frame.group))
		} else {
			err = parent.EndTransparencyGroup(frame.content, frame.group.Mode, s.bbox)
		}

		if err != nil {
			return fmt.Errorf("layout: transparency group: %w", err)
		}
	}
}

// groupChain returns group's ancestors, root first.
func groupChain(group *BlendGroup) []*BlendGroup {
	depth := groupDepth(group)
	chain := make([]*BlendGroup, depth)

	for node := group; node != nil; node = node.Parent {
		depth--
		chain[depth] = node
	}

	return chain
}

// groupDepth returns the number of groups in group's parent chain.
func groupDepth(group *BlendGroup) int {
	depth := 0

	for node := group; node != nil; node = node.Parent {
		depth++
	}

	return depth
}

// --- Phase 101.4 clipping: clip, clip-path (verify), clip-rule ---
//
// clip-path basic shapes already store canonically in ResolvedStyle.ClipPath
// (clip_path.go applyClipPathProps) and mask image/background raster layers
// at their emit sites. This section adds the two missing properties:
//
//   - clip-rule stores in ResolvedStyle.ClipRule (inherited; mask sites
//     apply it through withClipRule) and also folds into the stored
//     polygon() as its inline fill rule. Longhands apply in alphabetical
//     order (style_cascade.go applyRestProps), so clip-path is already
//     stored when clip-rule runs on the same element. An inline polygon()
//     rule keeps winning, exactly as upstream Blinkless withClipRule does.
//   - clip (deprecated CSS2 rect) stores its canonical rect(...) text in
//     ClipPath and is resolved against the border box at paint-op time by
//     clipDeprecatedRect below. parseClipPathShape rejects rect(), so the
//     raster mask sites stay no-ops for a clip-only element.

// clipRectEdges is a parsed deprecated clip rect: each edge is auto (no cut
// on that side) or a length resolved by the clip-path length parser.
// Mirrors upstream Blinkless internal/layout/style_leftovers.go:324.
type clipRectEdges struct {
	top, right, bottom, left clipPathLength
	topAuto, rightAuto       bool
	bottomAuto, leftAuto     bool
}

// applyClipProps owns clip and clip-rule (registered in styleGroups in
// style_cascade.go after applyClipPathProps). Invalid values leave the
// previous declaration intact.
func applyClipProps(
	style *ResolvedStyle, prop, value string, fsize float64, _ *styleContext,
	_ *ResolvedStyle, _ bool,
) bool {
	switch prop {
	case overflowClip:
		applyClipProperty(style, value, fsize)

		return true
	case clipRuleProp:
		applyClipRuleProperty(style, value)

		return true
	default:
		return false
	}
}

// applyClipProperty owns the deprecated clip property. auto clears to the
// no-clip initial; a valid rect() stores canonically in ClipPath. Anything
// else leaves the previous value intact. Only absolutely positioned boxes
// clip (checked at the clip site, per CSS 2.1). Mirrors upstream
// style_leftovers.go applyClipProperty (Chrome 143.0.7499.40).
func applyClipProperty(style *ResolvedStyle, value string, fsize float64) {
	normalized := normalizeCSSValue(value)
	if normalized == "auto" {
		style.ClipPath = ""

		return
	}

	if edges, ok := parseDeprecatedClipRect(normalized, fsize); ok {
		style.ClipPath = formatDeprecatedClipRect(edges)
	}
}

// applyClipRuleProperty owns the standalone clip-rule property. Only the
// nonzero and evenodd fill rules are accepted; anything else leaves the
// previous value intact. The rule is stored in ClipRule (inherited by
// descendants, applied at mask time by withClipRule) and also folds into a
// stored polygon() clip-path as its inline fill rule, so mask sites that
// read only ClipPath keep working (upstream withClipRule semantics: an
// inline rule already present wins, other shapes ignore the rule at
// containment time).
func applyClipRuleProperty(style *ResolvedStyle, value string) {
	normalized := normalizeCSSValue(value)
	if normalized != clipPathEvenOdd && normalized != clipPathNonZero {
		return
	}

	style.ClipRule = normalized
	style.ClipPath = foldClipRuleIntoPolygon(style.ClipPath, normalized)
}

// withClipRule folds the standalone clip-rule property into a parsed
// clip-path shape. A polygon() with its own inline fill rule keeps that
// rule; every other shape ignores the rule at containment time. Mirrors
// upstream layout_images.go withClipRule.
func withClipRule(shape clipPathShape, rule string) clipPathShape {
	if shape.fillRule == "" {
		shape.fillRule = rule
	}

	return shape
}

// foldClipRuleIntoPolygon inserts rule as the inline fill rule of a stored
// polygon() value. Non-polygon values and polygons that already carry an
// inline rule are returned unchanged.
func foldClipRuleIntoPolygon(clipPath, rule string) string {
	const polygonPrefix = "polygon("

	if !strings.HasPrefix(clipPath, polygonPrefix) {
		return clipPath
	}

	rest := clipPath[len(polygonPrefix):]
	first := rest

	if idx := strings.IndexByte(rest, ','); idx >= 0 {
		first = strings.TrimSpace(rest[:idx])
	}

	if first == clipPathEvenOdd || first == clipPathNonZero {
		return clipPath
	}

	return polygonPrefix + rule + ", " + strings.TrimSpace(rest)
}

// parseDeprecatedClipRect parses rect(top, right, bottom, left) where each
// component is auto or a non-negative length. Lengths reuse
// parseClipPathLength so clip maps onto the existing clip-path machinery.
// Commas are required per CSS 2.1 but stray spacing is tolerated. Mirrors
// upstream style_leftovers.go parseDeprecatedClipRect.
func parseDeprecatedClipRect(raw string, fsize float64) (clipRectEdges, bool) {
	var empty clipRectEdges

	lowered := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(lowered, "rect(") || !strings.HasSuffix(lowered, ")") {
		return empty, false
	}

	inner := lowered[len("rect(") : len(lowered)-1]
	inner = strings.ReplaceAll(inner, ",", " ")

	fields := strings.Fields(inner)
	if len(fields) != clipRectFieldCount {
		return empty, false
	}

	var edges clipRectEdges

	autos := []*bool{&edges.topAuto, &edges.rightAuto, &edges.bottomAuto, &edges.leftAuto}
	lengths := []*clipPathLength{&edges.top, &edges.right, &edges.bottom, &edges.left}

	for fieldIdx, field := range fields {
		if field == "auto" {
			*autos[fieldIdx] = true

			continue
		}

		length, ok := parseClipPathLength(field, fsize)
		if !ok {
			return empty, false
		}

		*lengths[fieldIdx] = length
	}

	return edges, true
}

// formatDeprecatedClipRect renders parsed edges back to canonical rect()
// text for storage in ClipPath. Absolute lengths arrive in points from
// parseClipPathLength and reparse identically with a pt suffix.
func formatDeprecatedClipRect(edges clipRectEdges) string {
	parts := make([]string, clipRectFieldCount)
	lengths := []clipPathLength{edges.top, edges.right, edges.bottom, edges.left}
	autos := []bool{edges.topAuto, edges.rightAuto, edges.bottomAuto, edges.leftAuto}

	for partIdx := range parts {
		if autos[partIdx] {
			parts[partIdx] = "auto"

			continue
		}

		if lengths[partIdx].percent {
			parts[partIdx] = strconv.FormatFloat(lengths[partIdx].value*100, 'g', -1, 64) + "%"

			continue
		}

		parts[partIdx] = strconv.FormatFloat(lengths[partIdx].value, 'g', -1, 64) + "pt"
	}

	return "rect(" + strings.Join(parts, ", ") + ")"
}

// validClipCascadeValue gates clip, clip-path and clip-rule before the
// cascade picks a winner, so a malformed later declaration cannot erase an
// earlier valid one (the batch root cause in 96-canonical-blinkless.md).
// Wired from validCascadeValue in style_cascade.go.
// clip-path url(#id) references with the exact internal form stay accepted
// and settle at mask time (clip_path_url.go); external or malformed url()
// values are rejected here so an earlier valid declaration keeps winning.
//
//nolint:cyclop // validClipCascadeValue keeps its decision branches together
func validClipCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	normalized := normalizeCSSValue(value)

	switch prop {
	case clipRuleProp:
		return normalized == clipPathEvenOdd || normalized == clipPathNonZero
	case overflowClip:
		if normalized == "auto" {
			return true
		}

		_, ok := parseDeprecatedClipRect(normalized, clipValidateFontSize)

		return ok
	case "clip-path":
		if normalized == clipPathNone {
			return true
		}

		if strings.HasPrefix(normalized, "url(") {
			_, ok := parseClipPathURLRef(value)

			return ok
		}

		_, ok := parseClipPathShape(normalized, clipValidateFontSize)

		return ok
	default:
		return true
	}
}

// clipDeprecatedRect applies the deprecated CSS2 clip property to an
// absolutely positioned box. The rect() declaration is stored canonically
// in ClipPath (applyClipProperty above); here it resolves against the
// border box and cuts the box's ops, descendants included, per CSS 2.1
// section 11.1.2. Static and relative boxes keep their paint: Chrome
// 143.0.7499.40 ignores clip there, as does clip:auto (stored as no
// ClipPath). Mirrors upstream overflow_clip.go clipDeprecatedRect.
// Called at the end of clipOverflowTree in overflow_clip.go.
func (e *engine) clipDeprecatedRect(boxNode *box) {
	edges, ok := e.deprecatedClipEdges(boxNode)
	if !ok {
		return
	}

	rect, hasArea := e.deprecatedClipBounds(boxNode, edges)
	if !hasArea {
		e.deactivateBoxRange(boxNode)

		return
	}

	clipOpsRange(e.ops, boxNode.opStart, boxNode.opEnd, rect)
}

// deprecatedClipEdges validates the box and parses its stored clip rect:
// only absolutely positioned boxes with a well-formed range clip.
func (e *engine) deprecatedClipEdges(boxNode *box) (clipRectEdges, bool) {
	var empty clipRectEdges

	if e == nil || boxNode == nil || boxNode.style == nil || boxNode.style.ClipPath == "" {
		return empty, false
	}

	if boxNode.style.Position != positionAbsolute && boxNode.style.Position != positionFixed {
		return empty, false
	}

	if boxNode.opEnd < boxNode.opStart || boxNode.opStart < 0 {
		return empty, false
	}

	return parseDeprecatedClipRect(boxNode.style.ClipPath, boxNode.style.FontSize)
}

// deactivateBoxRange hides every op a box emitted.
func (e *engine) deactivateBoxRange(boxNode *box) {
	if e == nil || boxNode == nil {
		return
	}

	for i := boxNode.opStart; i <= boxNode.opEnd && i < len(e.ops); i++ {
		DeactivateOp(&e.ops[i])
	}
}

// deprecatedClipBounds resolves parsed clip edges against the border box
// in canvas points. rect() lengths measure from the border-box top-left
// origin; auto edges read as the matching border-box edge. hasArea=false
// reports an empty rect (nothing visible).
func (e *engine) deprecatedClipBounds(boxNode *box, edges clipRectEdges) (clipRect, bool) {
	boxX, boxY, boxW, boxH := boxNode.x, boxNode.y, boxNode.w, boxNode.height
	left, top := boxX, boxY
	right, bottom := boxX+boxW, boxY+boxH

	if !edges.leftAuto {
		left = boxX + resolveDeprecatedClipEdge(edges.left, boxW, e)
	}

	if !edges.topAuto {
		top = boxY + resolveDeprecatedClipEdge(edges.top, boxH, e)
	}

	if !edges.rightAuto {
		right = boxX + resolveDeprecatedClipEdge(edges.right, boxW, e)
	}

	if !edges.bottomAuto {
		bottom = boxY + resolveDeprecatedClipEdge(edges.bottom, boxH, e)
	}

	rect := clipRect{x: left, y: top, w: right - left, h: bottom - top}
	if rect.w <= 0 || rect.h <= 0 {
		return clipRect{}, false //nolint:exhaustruct // empty rect
	}

	return rect, true
}

// resolveDeprecatedClipEdge resolves one stored clip edge to canvas
// points: percentages read against the border-box dimension (already
// canvas points), absolute lengths scale from style points.
func resolveDeprecatedClipEdge(length clipPathLength, base float64, eng *engine) float64 {
	if length.percent {
		return length.value * base
	}

	if eng == nil {
		return length.value
	}

	return eng.scalePt(length.value)
}
