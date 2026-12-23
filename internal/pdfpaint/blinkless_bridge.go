package pdfpaint

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"

	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdfdom"
)

var errNilBlinklessDisplay = errors.New("layout: nil blinkless display")

// ResultFromBlinkless converts a Blinkless Display (laid out with
// Options.IncludePagination enabled) into a local layout.Result ready for
// Paint / PaintContext. Font faces are parsed once per unique Blinkless font
// handle so internal/pdf embeds the exact faces Blinkless shaped against.
func ResultFromBlinkless(display *blinklayout.Display) (*Result, error) {
	return ResultFromBlinklessCollected(display, nil)
}

// BlinklessBridgeScratch holds reusable backing slices for repeated bridged
// chunk layouts on one worker goroutine. Callers must finish painting and
// copying any retained metadata from the previous Result before reusing it.
type BlinklessBridgeScratch struct {
	ops      []Op
	gridRuns []GridRun
	gridSegs []GridSeg
	fonts    map[any]*pdf.Font
}

// ResultFromBlinklessCollected is ResultFromBlinkless for a display laid out
// with collector.Visit as Options.PaginationVisitor: the collector already
// holds the bridged boxes, so the pagination metadata never exists as one
// PrintBox per box. A nil collector builds one from display.Pagination.Boxes.
func ResultFromBlinklessCollected(display *blinklayout.Display, collector *BlinklessCollector) (*Result, error) {
	return ResultFromBlinklessWithScratch(display, collector, nil)
}

func (s *BlinklessBridgeScratch) allocSlices(
	opCount, gridRunCount, gridSegCount int,
) ([]Op, []GridRun, []GridSeg, map[any]*pdf.Font) {
	if s == nil {
		var (
			gridRuns []GridRun
			gridSegs []GridSeg
		)

		if gridRunCount > 0 {
			gridRuns = make([]GridRun, gridRunCount)
			gridSegs = make([]GridSeg, gridSegCount)
		}

		return make([]Op, opCount), gridRuns, gridSegs, make(map[any]*pdf.Font)
	}

	if s.fonts == nil {
		s.fonts = make(map[any]*pdf.Font)
	}

	if cap(s.ops) < opCount {
		s.ops = make([]Op, opCount)
	} else {
		s.ops = s.ops[:opCount]
	}

	var (
		gridRuns []GridRun
		gridSegs []GridSeg
	)

	if gridRunCount > 0 {
		if cap(s.gridRuns) < gridRunCount {
			s.gridRuns = make([]GridRun, gridRunCount)
		} else {
			s.gridRuns = s.gridRuns[:gridRunCount]
		}

		if cap(s.gridSegs) < gridSegCount {
			s.gridSegs = make([]GridSeg, gridSegCount)
		} else {
			s.gridSegs = s.gridSegs[:gridSegCount]
		}

		gridRuns = s.gridRuns
		gridSegs = s.gridSegs
	}

	return s.ops, gridRuns, gridSegs, s.fonts
}

// ResultFromBlinklessWithScratch is ResultFromBlinklessCollected reusing
// caller-owned scratch backing arrays across independent chunks on one worker.
func ResultFromBlinklessWithScratch(
	display *blinklayout.Display,
	collector *BlinklessCollector,
	scratch *BlinklessBridgeScratch,
) (*Result, error) {
	if display == nil {
		return nil, errNilBlinklessDisplay
	}

	defaultFont, err := pdf.DefaultFont()
	if err != nil {
		return nil, fmt.Errorf("layout: blinkless default font: %w", err)
	}

	groups := make(map[*blinklayout.DisplayGroup]*BlendGroup)

	// Pre-size one flat arena for all GridRun and GridSeg payloads instead of
	// allocating a separate header and backing slice per table border op.
	totalGridRuns, totalGridSegs := countBlinklessGridPayloads(display.Ops)
	ops, gridRuns, gridSegs, fonts := scratch.allocSlices(len(display.Ops), totalGridRuns, totalGridSegs)
	runIdx, segIdx := 0, 0

	for i := range display.Ops {
		ops[i] = convertBlinklessOp(
			&display.Ops[i], fonts, groups, defaultFont,
			gridRuns, gridSegs, &runIdx, &segIdx,
		)
	}

	res := &Result{ //nolint:exhaustruct // pagination fills the remaining fields below
		Ops:    ops,
		Width:  float64(display.Width) * display.PointsPerPixel,
		Height: float64(display.Height) * display.PointsPerPixel,
	}

	if display.Pagination != nil {
		if collector == nil {
			collector = NewBlinklessCollector()
			for idx := range display.Pagination.Boxes {
				collector.Visit(display.Pagination, idx, &display.Pagination.Boxes[idx])
			}
		}

		res.root, res.boxes = collector.finish()

		// Legacy Result.Height is the natural laid-out height (root box
		// bottom), not the canvas height: Display.Height is raised to the
		// requested viewport, which would corrupt HF auto-margin
		// measurement and footer placement that read res.Height.
		if res.root != nil {
			res.Height = res.root.y + res.root.height
		}

		applyBlinklessFilters(res, display, groups)
		applyBlinklessCopyInto(res)
		applyBlinklessMasks(res, groups)
		applyBlinklessAnchorVisible(res, display)
		applyBlinklessBackdropFilters(res)
		collector.recordHeadingMeta(res)
	} else {
		applyBlinklessFilters(res, display, groups)
	}

	return res, nil
}

func countBlinklessGridPayloads(ops []blinklayout.DisplayOp) (int, int) {
	runs, segs := 0, 0

	for i := range ops {
		if g := ops[i].Grid; g != nil && len(g.Segs) > 0 {
			runs++
			segs += len(g.Segs)
		}
	}

	return runs, segs
}

//nolint:funlen // 1:1 field copy from blinklayout.DisplayOp to pdfpaint.Op
func convertBlinklessOp(
	src *blinklayout.DisplayOp,
	fonts map[any]*pdf.Font,
	groups map[*blinklayout.DisplayGroup]*BlendGroup,
	defaultFont *pdf.Font,
	gridRuns []GridRun,
	gridSegs []GridSeg,
	runIdx, segIdx *int,
) Op {
	operation := Op{ //nolint:exhaustruct // Font, Grid and extra attach below
		ID:                 src.ID,
		X:                  src.X,
		Y:                  src.Y,
		W:                  src.W,
		H:                  src.H,
		R:                  src.R,
		G:                  src.G,
		B:                  src.B,
		Alpha:              src.Alpha,
		Width:              src.Width,
		Size:               src.Size,
		LetterSpacing:      src.LetterSpacing,
		InkDescent:         src.InkDescent,
		Text:               src.Text,
		Radius:             src.Radius,
		RadiusTopLeft:      src.RadiusTopLeft,
		RadiusTopRight:     src.RadiusTopRight,
		RadiusBottomRight:  src.RadiusBottomRight,
		RadiusBottomLeft:   src.RadiusBottomLeft,
		RadiusY:            src.RadiusY,
		RadiusTopLeftY:     src.RadiusTopLeftY,
		RadiusTopRightY:    src.RadiusTopRightY,
		RadiusBottomRightY: src.RadiusBottomRightY,
		RadiusBottomLeftY:  src.RadiusBottomLeftY,
		StickyID:           src.StickyID,
		ZIndex:             src.ZIndex,
		RotateDeg:          src.RotateDeg,
		Kind:               convertBlinklessKind(src.Kind),
		StrokeMask:         src.StrokeMask,
		LineInset:          src.LineInset,
		Bold:               src.Bold,
		FakeOblique:        src.FakeOblique,
		IsJPEG:             src.IsJPEG,
		IsBackground:       src.IsBackground,
		Fixed:              src.Fixed,
		Pinned:             src.Pinned,
		ZIndexSet:          src.ZIndexSet,
		Positioned:         src.Positioned,
		PositionedSeq:      src.PositionedSeq,
		XformSet:           src.XformSet,
	}

	if src.Font != nil {
		operation.Font = resolveBlinklessFont(src.Font, fonts, defaultFont)
	}

	applyBlinklessGrid(&operation, src, gridRuns, gridSegs, runIdx, segIdx)

	operation.bindEmptyExtra()
	copyBlinklessExtra(&operation, src, groups)
	copyBlinklessPath(&operation, src)
	applyBlinklessProjection(&operation, src)
	applyBlinklessTextWidth(&operation, src)
	applyBlinklessBgFixed(&operation, src)

	return operation
}

func applyBlinklessGrid(
	operation *Op,
	src *blinklayout.DisplayOp,
	gridRuns []GridRun,
	gridSegs []GridSeg,
	runIdx, segIdx *int,
) {
	if src.Grid == nil || len(src.Grid.Segs) == 0 {
		return
	}

	n := len(src.Grid.Segs)
	start := *segIdx
	segs := gridSegs[start : start+n : start+n]
	*segIdx = start + n

	for i, seg := range src.Grid.Segs {
		segs[i] = GridSeg{
			X: seg.X, Y: seg.Y, W: seg.W, H: seg.H,
			Width: seg.Width, R: seg.R, G: seg.G, B: seg.B,
			LineInset: seg.LineInset,
		}
	}

	rIdx := *runIdx
	*runIdx = rIdx + 1
	gridRuns[rIdx].Segs = segs
	operation.Grid = &gridRuns[rIdx]
}

func applyBlinklessTextWidth(operation *Op, src *blinklayout.DisplayOp) {
	if operation.Kind != OpText {
		return
	}

	m := src.Transform()
	if m.B == 0 && m.C == 0 && m.D == 1 && m.E == 0 && m.F == 0 && m.A > 0 && m.A != 1 {
		operation.SetFontWidthPercent(m.A * percentScaleFactor)
		operation.XformSet = false
	}
}

func applyBlinklessBgFixed(operation *Op, src *blinklayout.DisplayOp) {
	if info := src.BgFixedValue(); info != nil {
		operation.setBgFixed(&bgFixedInfo{
			AnchorX: info.AnchorX, AnchorY: info.AnchorY,
			TileW: info.TileW, TileH: info.TileH,
			PageW: info.PageW, PageH: info.PageH,
			ClipDX: info.ClipDX, ClipDY: info.ClipDY,
			ClipW: info.ClipW, ClipH: info.ClipH,
			RepeatX: info.RepeatX, RepeatY: info.RepeatY,
		})
	}
}

// blinklessCurveSteps is how many line segments one quad or cubic command of
// a Blinkless OpPath is flattened into for the PDF polygon painter.
const blinklessCurveSteps = 12

// copyBlinklessPath turns a Blinkless OpPath (corner-shape fill or border
// stroke) into the op the PDF painter already draws: a fill or stroke op that
// carries the flattened outline as PathPoints.
func copyBlinklessPath(operation *Op, src *blinklayout.DisplayOp) {
	if src.Kind != blinklayout.DisplayOpPath {
		return
	}

	path, ok := src.CornerPathValue()
	if !ok || len(path.Cmds) == 0 {
		return
	}

	var (
		points []CornerShapePoint
		last   blinklayout.DisplayPoint
	)

	for _, cmd := range path.Cmds {
		// PathClose adds no new points, so its case body stays empty.
		switch cmd.Verb {
		case blinklayout.PathMoveTo, blinklayout.PathLineTo:
			last = cmd.Pts[0]
			points = append(points, CornerShapePoint{X: last.X, Y: last.Y})
		case blinklayout.PathQuadTo:
			control, end := cmd.Pts[0], cmd.Pts[1]
			points = appendBlinklessQuadPoints(points, last, control, end)
			last = end
		case blinklayout.PathCubicTo:
			control1, control2, end := cmd.Pts[0], cmd.Pts[1], cmd.Pts[2]
			points = appendBlinklessCubicPoints(points, last, control1, control2, end)
			last = end
		case blinklayout.PathClose:
		}
	}

	if path.Stroke {
		operation.Kind = OpStrokeRect
	} else {
		operation.Kind = OpFillRect
	}

	operation.setPathPoints(points)
}

func appendBlinklessQuadPoints(
	points []CornerShapePoint,
	last, control, end blinklayout.DisplayPoint,
) []CornerShapePoint {
	for step := 1; step <= blinklessCurveSteps; step++ {
		u := float64(step) / blinklessCurveSteps
		v := 1 - u
		points = append(points, CornerShapePoint{
			X: v*v*last.X + 2*v*u*control.X + u*u*end.X,
			Y: v*v*last.Y + 2*v*u*control.Y + u*u*end.Y,
		})
	}

	return points
}

func appendBlinklessCubicPoints(
	points []CornerShapePoint,
	last, control1, control2, end blinklayout.DisplayPoint,
) []CornerShapePoint {
	for step := 1; step <= blinklessCurveSteps; step++ {
		u := float64(step) / blinklessCurveSteps
		v := 1 - u
		points = append(points, CornerShapePoint{
			X: v*v*v*last.X + 3*v*v*u*control1.X + 3*v*u*u*control2.X + u*u*u*end.X,
			Y: v*v*v*last.Y + 3*v*v*u*control1.Y + 3*v*u*u*control2.Y + u*u*u*end.Y,
		})
	}

	return points
}

func convertBlinklessKind(kind blinklayout.DisplayKind) OpKind {
	switch kind {
	case blinklayout.DisplayOpFillRect:
		return OpFillRect
	case blinklayout.DisplayOpStrokeRect:
		return OpStrokeRect
	case blinklayout.DisplayOpLine:
		return OpLine
	case blinklayout.DisplayOpText:
		return OpText
	case blinklayout.DisplayOpImage:
		return OpImage
	default:
		return convertBlinklessExtraKind(kind)
	}
}

func convertBlinklessExtraKind(kind blinklayout.DisplayKind) OpKind {
	switch kind {
	case blinklayout.DisplayOpLinkURI:
		return OpLinkURI
	case blinklayout.DisplayOpBullet:
		return OpBullet
	case blinklayout.DisplayOpGridRun:
		return OpGridRun
	case blinklayout.DisplayOpNoop:
		return opKindNoop
	default:
		return OpUnknown
	}
}

type blinklessFontCacheKey struct {
	src     any
	dataLen int
}

//nolint:gochecknoglobals // immutable parsed pdf.Font cache keyed by Blinkless face handle
var blinklessParsedFontCache sync.Map

func lookupCachedBlinklessFont(src any, dataLen int) (*pdf.Font, bool) {
	if !reflect.TypeOf(src).Comparable() {
		return nil, false
	}

	shared, ok := blinklessParsedFontCache.Load(blinklessFontCacheKey{src: src, dataLen: dataLen})
	if !ok {
		return nil, false
	}

	fnt, typed := shared.(*pdf.Font)

	return fnt, typed && fnt != nil
}

func storeCachedBlinklessFont(src any, dataLen int, parsed *pdf.Font) *pdf.Font {
	if !reflect.TypeOf(src).Comparable() {
		return parsed
	}

	actual, _ := blinklessParsedFontCache.LoadOrStore(blinklessFontCacheKey{src: src, dataLen: dataLen}, parsed)
	if fnt, ok := actual.(*pdf.Font); ok && fnt != nil {
		return fnt
	}

	return parsed
}

func resolveBlinklessFont(
	src interface{ Bytes() []byte },
	cache map[any]*pdf.Font,
	fallback *pdf.Font,
) *pdf.Font {
	if cached, ok := cache[src]; ok {
		return cached
	}

	data := src.Bytes()
	if len(data) == 0 {
		cache[src] = fallback

		return fallback
	}

	if fnt, ok := lookupCachedBlinklessFont(src, len(data)); ok {
		cache[src] = fnt

		return fnt
	}

	parsed, err := pdf.ParseFontBytes(data)
	if err != nil || parsed == nil {
		cache[src] = fallback

		return fallback
	}

	// The Blinkless face lives in an internal package, so its exported
	// PostScriptName field (the PDF /BaseFont label, e.g. LiberationSans-Bold
	// or the @font-face family) is read by reflection. Re-parsing the bytes
	// alone loses it.
	if name := blinklessPostScriptName(src); name != "" {
		parsed.PostScriptName = name
	} else {
		parsed.LoadNames()
	}

	parsed = storeCachedBlinklessFont(src, len(data), parsed)
	cache[src] = parsed

	return parsed
}

func blinklessPostScriptName(src any) string {
	value := reflect.ValueOf(src)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return ""
		}

		value = value.Elem()
	}

	if value.Kind() != reflect.Struct {
		return ""
	}

	f := value.FieldByName("PostScriptName")
	if !f.IsValid() || f.Kind() != reflect.String {
		return ""
	}

	return f.String()
}

func copyBlinklessExtra(
	operation *Op,
	src *blinklayout.DisplayOp,
	groups map[*blinklayout.DisplayGroup]*BlendGroup,
) {
	applyBlinklessImageExtras(operation, src)
	applyBlinklessPaintExtras(operation, src)
	copyBlinklessTextExtra(operation, src)

	if number, rise := src.FootnoteCall(); number != 0 {
		extra := operation.detachExtra()
		extra.FootnoteCall, extra.FootnoteRise = number, rise
	}

	if id, parent := src.StackCtx(); id != 0 {
		extra := operation.detachExtra()
		extra.StackCtxID, extra.StackCtxParentID = id, parent
	}

	if src.IsCanvasBackground() || src.IsCanvasLayer() {
		operation.setCanvasBackground()
	}

	if src.IsCanvasFill() {
		operation.detachExtra().CanvasFill = true
	}

	applyBlinklessGroupExtra(operation, src, groups)
}

func applyBlinklessImageExtras(operation *Op, src *blinklayout.DisplayOp) {
	if uri := src.LinkURI(); uri != "" {
		operation.setURI(uri)
	}

	if data, width, height := src.ImageBytes(); len(data) > 0 {
		operation.setImage(data, width, height, src.ImageAlt())
	}

	if kw := src.ImageRendering(); kw != "" {
		*operation = operation.withImageRendering(kw)
	}
}

// blinklessElementOpacity is the element opacity alone. DisplayOp.Opacity
// already folds in the color alpha, which the painters multiply in again.
func blinklessElementOpacity(src *blinklayout.DisplayOp) float64 {
	opacity := src.Opacity()
	if src.Alpha > 0 && src.Alpha < 1 {
		opacity /= src.Alpha
	}

	return opacity
}

func applyBlinklessPaintExtras(operation *Op, src *blinklayout.DisplayOp) {
	if mode := src.BlendModeName(); mode != "" && mode != blendNormal {
		operation.setBlendMode(mode)
	}

	if src.XformSet {
		m := src.Transform()
		operation.setXform(Matrix2D{A: m.A, B: m.B, C: m.C, D: m.D, E: m.E, F: m.F})
	}

	if opacity := blinklessElementOpacity(src); opacity > 0 && opacity < 1 {
		operation.setPaintOpacity(opacity)
	}

	if ff := src.FontFeatures(); ff != "" {
		operation.setFontFeatures(ff)
	}

	if lang := src.TextLanguage(); lang != "" {
		operation.setTextLanguage(lang)
	}

	if tt := src.TextTransformValue(); tt != "" {
		operation.setTextTransform(tt)
	}
}

func applyBlinklessGroupExtra(
	operation *Op,
	src *blinklayout.DisplayOp,
	groups map[*blinklayout.DisplayGroup]*BlendGroup,
) {
	if g := src.Group(); g != nil {
		mapped := mapBlinklessGroup(g, groups)
		if mark := src.GroupBoundary(); mark != 0 {
			operation.setGroupMark(mapped, mark)
		} else {
			operation.setBlendGroup(mapped)
		}
	}
}

func mapBlinklessGroup(
	src *blinklayout.DisplayGroup,
	cache map[*blinklayout.DisplayGroup]*BlendGroup,
) *BlendGroup {
	if src == nil {
		return nil
	}

	if existing, ok := cache[src]; ok {
		return existing
	}

	dst := &BlendGroup{ //nolint:exhaustruct // Parent and mask fields attach below
		ID:             src.ID,
		Mode:           src.Mode,
		Isolate:        src.Isolate,
		BackdropFilter: src.BackdropFilter,
		Filter:         src.Filter,
		Mask:           blinklessSoftMask(src.Mask),
	}
	cache[src] = dst

	if src.Parent != nil {
		dst.Parent = mapBlinklessGroup(src.Parent, cache)
	}

	return dst
}

const bridgeSlabSize = 256

// BlinklessCollector turns Blinkless pagination boxes into bridged boxes one
// at a time, so the 600-byte PrintBox for each box is never held for the whole
// document. Pass Visit as blinklayout.Options.PaginationVisitor, then hand the
// collector to ResultFromBlinklessCollected.
type BlinklessCollector struct {
	boxes       []*box
	nodes       []*pdfdom.Node
	links       []blinklessLink
	thead       map[*box]bool
	tfoot       map[*box]bool
	heads       []blinklessHeading
	styles      map[blinklessStyleKey]*ResolvedStyle
	boxSlabs    []*[bridgeSlabSize]box
	nodeSlabs   []*[bridgeSlabSize]pdfdom.Node
	boxSlabIdx  int
	boxPos      int
	nodeSlabIdx int
	nodePos     int
	visited     int
}

// Reset prepares the collector for another independent chunk on the same
// worker, reusing its box/node slabs and deduplicated ResolvedStyle map.
func (c *BlinklessCollector) Reset() {
	c.boxes = c.boxes[:0]
	c.nodes = c.nodes[:0]
	c.links = c.links[:0]
	c.heads = c.heads[:0]
	clear(c.thead)
	clear(c.tfoot)
	c.boxSlabIdx = 0
	c.boxPos = 0
	c.nodeSlabIdx = 0
	c.nodePos = 0
	c.visited = 0
}

func (c *BlinklessCollector) allocBox() *box {
	if c.boxSlabIdx >= len(c.boxSlabs) {
		c.boxSlabs = append(c.boxSlabs, new([bridgeSlabSize]box))
	}

	slot := &c.boxSlabs[c.boxSlabIdx][c.boxPos]
	c.boxPos++

	if c.boxPos >= bridgeSlabSize {
		c.boxSlabIdx++
		c.boxPos = 0
	}

	return slot
}

func (c *BlinklessCollector) allocNode() *pdfdom.Node {
	if c.nodeSlabIdx >= len(c.nodeSlabs) {
		c.nodeSlabs = append(c.nodeSlabs, new([bridgeSlabSize]pdfdom.Node))
	}

	slot := &c.nodeSlabs[c.nodeSlabIdx][c.nodePos]
	c.nodePos++

	if c.nodePos >= bridgeSlabSize {
		c.nodeSlabIdx++
		c.nodePos = 0
	}

	return slot
}

// blinklessLink is what the parent-child pass needs from a PrintBox.
type blinklessLink struct {
	parent, domIndex int
}

// blinklessHeading is a heading or bookmark box found while collecting.
type blinklessHeading struct {
	idx  int
	meta headingBookmarkMeta
}

// NewBlinklessCollector returns an empty collector.
func NewBlinklessCollector() *BlinklessCollector {
	//nolint:exhaustruct // the slices grow on Visit
	return &BlinklessCollector{styles: make(map[blinklessStyleKey]*ResolvedStyle)}
}

// Visit bridges one pagination box. Blinkless calls it in preorder with the
// box's index and reuses pageBox afterwards, so Visit copies what it keeps.
func (c *BlinklessCollector) Visit(meta *blinklayout.PaginationMeta, idx int, pageBox *blinklayout.PrintBox) {
	if idx != len(c.boxes) {
		panic(fmt.Sprintf("pdfpaint: pagination box %d visited out of order (have %d)", idx, len(c.boxes)))
	}

	domNode := c.blinklessBoxNode(pageBox)
	boxNode := c.blinklessBridgeBox(meta, pageBox, idx, domNode)

	c.nodes = append(c.nodes, domNode)
	c.boxes = append(c.boxes, boxNode)
	c.links = append(c.links, blinklessLink{parent: pageBox.ParentIndex, domIndex: pageBox.DOMIndex})

	if pageBox.IsThead || strings.EqualFold(pageBox.Tag, "th") {
		if c.thead == nil {
			c.thead = make(map[*box]bool)
		}

		c.thead[boxNode] = true
	}

	if pageBox.IsTfoot {
		if c.tfoot == nil {
			c.tfoot = make(map[*box]bool)
		}

		c.tfoot[boxNode] = true
	}

	if isBlinklessHeadingBox(pageBox) {
		c.heads = append(c.heads, blinklessHeading{idx: idx, meta: headingBookmarkMeta{
			tag:      pageBox.Tag,
			text:     pageBox.HeadingText,
			level:    pageBox.BookmarkLevel,
			levelSet: pageBox.BookmarkLevelSet,
			label:    pageBox.BookmarkLabel,
			labelSet: pageBox.BookmarkLabelSet,
			open:     !pageBox.BookmarkStateClosed,
		}})
	}

	c.visited++
}

// finish links the collected boxes into a tree and applies table headers. It
// returns the root and the boxes in preorder, or nil, nil when none were seen.
func (c *BlinklessCollector) finish() (*box, []*box) {
	if len(c.boxes) == 0 {
		return nil, nil
	}

	c.link()
	applyBlinklessTableHeaders(c.boxes, c.thead, c.tfoot)

	return c.boxes[0], c.boxes
}

func (c *BlinklessCollector) link() {
	boxes, nodes := c.boxes, c.nodes

	for idx, edge := range c.links {
		if edge.parent < 0 || edge.parent >= len(boxes) {
			continue
		}

		parent := boxes[edge.parent]
		parent.children = append(parent.children, boxes[idx])
		nodes[idx].Parent = nodes[edge.parent]

		// Reading order needs each node's DOM sibling index; holes are
		// filled with inert nodes so index comparisons stay valid.
		if edge.domIndex >= 0 {
			parentNode := nodes[edge.parent]
			for len(parentNode.Children) <= edge.domIndex {
				filler := c.allocNode()
				*filler = pdfdom.Node{} //nolint:exhaustruct // inert filler node
				parentNode.Children = append(parentNode.Children, filler)
			}

			parentNode.Children[edge.domIndex] = nodes[idx]
		}
	}
}

// recordHeadingMeta stores heading and bookmark metadata on res, keyed by the
// bridged DOM node.
func (c *BlinklessCollector) recordHeadingMeta(res *Result) {
	if res == nil || len(c.boxes) != len(res.boxes) {
		return
	}

	for _, head := range c.heads {
		boxNode := res.boxes[head.idx]
		if boxNode == nil || boxNode.node == nil {
			continue
		}

		if res.headingMeta == nil {
			res.headingMeta = make(map[*pdfdom.Node]headingBookmarkMeta)
		}

		res.headingMeta[boxNode.node] = head.meta
	}
}

// applyBlinklessTableHeaders fills the legacy rows/headerRows/footerRows
// fields on bridged table boxes from the Blinkless IsThead and IsTfoot cell
// flags, so repeatTableHeaders can clone those rows onto continuation pages.
// A leading all-th row counts as a header too, mirroring the legacy
// resolveHeaderRows fallback for tables without an explicit thead.
func applyBlinklessTableHeaders(boxes []*box, thead, tfoot map[*box]bool) {
	for _, tbl := range boxes {
		if tbl == nil || tbl.kind != boxKindTable {
			continue
		}

		// Every table needs its rows, header or not: pagination moves a row
		// that does not fit the page foot as one piece.
		if rows, hdr, foot := bridgeTableHeaderRows(tbl, thead, tfoot); len(rows) > 0 {
			markBridgedRowSpans(rows)
			tbl.rows = rows
			tbl.headerRows = hdr
			tbl.footerRows = foot
		}
	}
}

// bridgeTableHeaderRows returns the grouped cell rows and the leading
// header-row and trailing footer-row counts for one bridged table. Both counts
// are zero when the table has nothing to repeat.
func bridgeTableHeaderRows(tbl *box, thead, tfoot map[*box]bool) ([][]*box, int, int) {
	rows, ok := bridgeCellRows(tbl)
	if !ok {
		return nil, 0, 0
	}

	foot := 0
	for foot < len(rows) && rowAllThead(rows[len(rows)-1-foot], tfoot) {
		foot++
	}

	body := len(rows) - foot
	hdr := 0

	for hdr < body && rowAllThead(rows[hdr], thead) {
		hdr++
	}

	// Without a body row there is nothing to repeat around.
	if body == 0 {
		return rows, 0, 0
	}

	if hdr == body {
		hdr = 0
	}

	return rows, hdr, foot
}

// markBridgedRowSpans recovers rowSpan and rowBoxH, which the pagination
// metadata does not carry, from cell geometry: a cell spans every row that
// starts inside it. Without them a row holding a tall rowspan cell measures as
// tall as the whole span and pagination keeps pushing it to the next page.
func markBridgedRowSpans(rows [][]*box) {
	for start, row := range rows {
		height := row[0].height
		for _, cell := range row[1:] {
			height = min(height, cell.height)
		}

		for _, cell := range row {
			span := 1
			for start+span < len(rows) && rows[start+span][0].y < cell.y+cell.height-0.5 {
				span++
			}

			if span > 1 {
				cell.rowSpan = span
				// The shortest cell of the row is the row itself. A row made
				// only of spanning cells ends where the next row starts.
				cell.rowBoxH = min(height, rows[start+1][0].y-cell.y)
			}
		}
	}
}

func rowAllThead(row []*box, thead map[*box]bool) bool {
	if len(row) == 0 {
		return false
	}

	for _, cell := range row {
		if !thead[cell] {
			return false
		}
	}

	return true
}

func (c *BlinklessCollector) blinklessBoxNode(pageBox *blinklayout.PrintBox) *pdfdom.Node {
	var attrs map[string]string

	if pageBox.ID != "" || pageBox.Class != "" || pageBox.WKTarget != "" || len(pageBox.CopyAttrs) > 0 {
		attrs = make(map[string]string)
		for name, val := range pageBox.CopyAttrs {
			attrs[name] = val
		}

		if pageBox.ID != "" {
			attrs["id"] = pageBox.ID
		}

		if pageBox.Class != "" {
			attrs["class"] = pageBox.Class
		}

		if pageBox.WKTarget != "" {
			attrs["data-wk-target"] = pageBox.WKTarget
		}
	}

	var children []*pdfdom.Node

	if pageBox.HeadingText != "" {
		textNode := c.allocNode()
		*textNode = pdfdom.Node{ //nolint:exhaustruct // text leaf node
			Type: pdfdom.TextNode,
			Text: pageBox.HeadingText,
		}
		children = []*pdfdom.Node{textNode}
	}

	node := c.allocNode()
	*node = pdfdom.Node{ //nolint:exhaustruct // synthetic bridge node
		Type:     pdfdom.ElementNode,
		Name:     pageBox.Tag,
		Attrs:    attrs,
		Children: children,
	}

	return node
}

func blinklessBoxKind(pageBox *blinklayout.PrintBox) boxKind {
	kind := boxKindBlock

	switch {
	case pageBox.IsTable:
		kind = boxKindTable
	case pageBox.IsTableCell:
		kind = boxKindCell
	}

	return kind
}

func (c *BlinklessCollector) blinklessBridgeBox(
	meta *blinklayout.PaginationMeta,
	pageBox *blinklayout.PrintBox,
	idx int,
	domNode *pdfdom.Node,
) *box {
	boxNode := c.allocBox()
	*boxNode = box{ //nolint:exhaustruct // remaining box fields stay zero in the bridge
		node:      domNode,
		style:     sharedBlinklessBoxStyle(c.styles, meta, pageBox, idx),
		x:         pageBox.X,
		y:         pageBox.Y,
		w:         pageBox.W,
		height:    pageBox.H,
		kind:      blinklessBoxKind(pageBox),
		sticky:    pageBox.Sticky,
		stickyID:  pageBox.StickyID,
		stickyTop: pageBox.StickyInsets[0], stickyRight: pageBox.StickyInsets[1],
		stickyBottom: pageBox.StickyInsets[2], stickyLeft: pageBox.StickyInsets[3],
		stickyTopSet: pageBox.StickySet[0], stickyRightSet: pageBox.StickySet[1],
		stickyBottomSet: pageBox.StickySet[2], stickyLeftSet: pageBox.StickySet[3],
		opStart: pageBox.OpStart,
		opEnd:   pageBox.OpEnd,

		bgRepaint: pageBox.RepaintBackground,
		bgHeight:  pageBox.H,
	}

	return boxNode
}

// blinklessStyleKey holds every PrintBox field blinklessBoxStyle reads. Most
// boxes in a long table repeat the same values, so equal keys share one
// ResolvedStyle (about 6 KB) instead of each box owning a copy.
type blinklessStyleKey struct {
	Display, FlexWrap, Position, Overflow, Float, PageName string
	BreakBefore, BreakAfter, BreakInside, MarginBreak      string
	MarginTop, PaddingBottom, PaddingLeft, PaddingTop      float64
	StyleHeight, StyleHeightPct                            float64
	Orphans, Widows, FlexOrder                             int
	ReadingFlow, FootnoteDisplay, FootnotePolicy           string
	CopyInto, FlowFrom, ReadingOrder, WritingMode          string
	Fixed, Sticky, HasCalloutChrome, BorderBoxSizing       bool
	StickyInsets                                           [4]float64
	StickySet                                              [4]bool
	BorderLeft, BorderTop, BorderBottom, BorderRight       float64
}

// sharedBlinklessBoxStyle returns the style for pageBox, reusing an equal one
// built earlier. Callers must clone before mutating a box's style. The root
// box (idx 0) carries the root color scheme and is never shared.
func sharedBlinklessBoxStyle(
	styles map[blinklessStyleKey]*ResolvedStyle,
	meta *blinklayout.PaginationMeta,
	pageBox *blinklayout.PrintBox,
	idx int,
) *ResolvedStyle {
	if idx == 0 {
		return blinklessBoxStyle(meta, pageBox, idx)
	}

	key := blinklessStyleKey{
		Display: pageBox.Display, FlexWrap: pageBox.FlexWrap, Position: pageBox.Position,
		Overflow: pageBox.Overflow, Float: pageBox.Float, PageName: pageBox.PageName,
		BreakBefore: pageBox.BreakBefore, BreakAfter: pageBox.BreakAfter,
		BreakInside: pageBox.BreakInside, MarginBreak: pageBox.MarginBreak,
		MarginTop: pageBox.MarginTop, PaddingBottom: pageBox.PaddingBottom,
		PaddingLeft: pageBox.PaddingLeft, PaddingTop: pageBox.PaddingTop,
		StyleHeight: pageBox.StyleHeight, StyleHeightPct: pageBox.StyleHeightPct,
		Orphans: pageBox.Orphans, Widows: pageBox.Widows, FlexOrder: pageBox.FlexOrder,
		ReadingFlow: pageBox.ReadingFlow, FootnoteDisplay: pageBox.FootnoteDisplay,
		FootnotePolicy: pageBox.FootnotePolicy, CopyInto: pageBox.CopyInto,
		FlowFrom: pageBox.FlowFrom, ReadingOrder: pageBox.ReadingOrder,
		WritingMode: pageBox.WritingMode,
		Fixed:       pageBox.Fixed, Sticky: pageBox.Sticky,
		HasCalloutChrome: pageBox.HasCalloutChrome, BorderBoxSizing: pageBox.BorderBoxSizing,
		StickyInsets: pageBox.StickyInsets, StickySet: pageBox.StickySet,
		BorderLeft: pageBox.BorderLeft, BorderTop: pageBox.BorderTop,
		BorderBottom: pageBox.BorderBottom, BorderRight: pageBox.BorderRight,
	}

	if sty, ok := styles[key]; ok {
		return sty
	}

	sty := blinklessBoxStyle(meta, pageBox, idx)
	styles[key] = sty

	return sty
}

func blinklessBoxStyle(
	meta *blinklayout.PaginationMeta,
	pageBox *blinklayout.PrintBox,
	idx int,
) *ResolvedStyle {
	sty := &ResolvedStyle{ //nolint:exhaustruct // bridge style carries only pagination fields
		Opacity:         1,
		Display:         pageBox.Display,
		FlexWrap:        pageBox.FlexWrap,
		Position:        pageBox.Position,
		WritingMode:     pageBox.WritingMode,
		Overflow:        pageBox.Overflow,
		Float:           pageBox.Float,
		PageName:        pageBox.PageName,
		PageBreakBefore: pageBox.BreakBefore,
		PageBreakAfter:  pageBox.BreakAfter,
		PageBreakInside: pageBox.BreakInside,
		MarginBreak:     pageBox.MarginBreak,
		MarginTop:       pageBox.MarginTop,
		PaddingBottom:   pageBox.PaddingBottom,
		Height:          pageBox.StyleHeight,
		HeightPercent:   pageBox.StyleHeightPct,
		Orphans:         pageBox.Orphans,
		Widows:          pageBox.Widows,

		FlexOrder:       pageBox.FlexOrder,
		ReadingFlow:     orDefault(pageBox.ReadingFlow, "normal"),
		FootnoteDisplay: orDefault(pageBox.FootnoteDisplay, "block"),
		FootnotePolicy:  orDefault(pageBox.FootnotePolicy, "auto"),
		CopyInto:        pageBox.CopyInto,
		FlowFrom:        pageBox.FlowFrom,
		PaddingLeft:     pageBox.PaddingLeft,
		PaddingTop:      pageBox.PaddingTop,
	}

	if order, err := strconv.Atoi(strings.TrimSpace(pageBox.ReadingOrder)); err == nil {
		sty.ReadingOrder, sty.ReadingOrderSet = order, true
	}

	if pageBox.Fixed {
		sty.Position = positionFixed
	}

	applyBlinklessBoxChrome(sty, pageBox)

	if pageBox.BorderBoxSizing {
		sty.BoxSizing = "border-box"
	}

	if idx == 0 {
		sty.ColorScheme = meta.RootColorScheme
		sty.ColorAdjust = meta.RootColorAdjust
	}

	return sty
}

func applyBlinklessBoxChrome(sty *ResolvedStyle, pageBox *blinklayout.PrintBox) {
	if pageBox.Sticky {
		sty.Position = positionSticky
		sty.Top, sty.TopAuto = pageBox.StickyInsets[0], !pageBox.StickySet[0]
		sty.Right, sty.RightAuto = pageBox.StickyInsets[1], !pageBox.StickySet[1]
		sty.Bottom, sty.BottomAuto = pageBox.StickyInsets[2], !pageBox.StickySet[2]
		sty.Left, sty.LeftAuto = pageBox.StickyInsets[3], !pageBox.StickySet[3]
	}

	if pageBox.HasCalloutChrome {
		sty.BGColor[3] = 1
		sty.BorderLeft.Style = solidKeyword
		sty.BorderLeft.Width = 3
	}

	sty.BorderLeft.Width, sty.BorderTop.Width = pageBox.BorderLeft, pageBox.BorderTop
	sty.BorderBottom.Width, sty.BorderRight.Width = pageBox.BorderBottom, pageBox.BorderRight
}

func blinklessSoftMask(src *blinklayout.MaskDescriptor) *pdf.SoftMask {
	if src == nil || src.Raster == nil || len(src.Raster.ImageBytes) == 0 {
		return nil
	}

	decoded, err := decodeImageBytes(src.Raster.ImageBytes)
	if err != nil {
		return nil
	}

	rgba := toNRGBA(decoded)
	bounds := rgba.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	if width < 1 || height < 1 {
		return nil
	}

	gray := make([]byte, width*height)

	for y := range height {
		for x := range width {
			gray[y*width+x] = rgba.NRGBAAt(bounds.Min.X+x, bounds.Min.Y+y).A
		}
	}

	return &pdf.SoftMask{Gray: gray, Width: width, Height: height} //nolint:exhaustruct // BBox set by painter
}

// applyBlinklessBackdropFilters propagates BackdropFilter from group begin
// markers onto their owning boxes and splices the filtered backdrop rasters
// into res.Ops so PDF output matches Blinkless/Skialess backdrop-filter blur.
func applyBlinklessBackdropFilters(res *Result) {
	if res == nil || res.root == nil || len(res.Ops) == 0 {
		return
	}

	if !blinklessPropagateBackdropFilters(res) {
		return
	}

	eng := &engine{ //nolint:exhaustruct // scratch engine for backdrop splice
		ops:      res.Ops,
		nextOpID: blinklessMaxOpID(res.Ops),
	}
	eng.applyBackdropFilters(res.root)
	res.Ops = eng.ops
}

func blinklessMaxOpID(ops []Op) uint64 {
	var maxID uint64

	for idx := range ops {
		if ops[idx].ID > maxID {
			maxID = ops[idx].ID
		}
	}

	return maxID
}

// blinklessPropagateBackdropFilters gives each backdrop group to one box. An
// ancestor whose ops start with the group, such as a wrapper around a filtered
// header, is not its owner.
func blinklessPropagateBackdropFilters(res *Result) bool {
	owners := make(map[int]*box) // by the group's begin op

	for _, boxNode := range res.boxes {
		if !opensBackdropGroup(res.Ops, boxNode) {
			continue
		}

		// The owner is the smallest box holding the whole group.
		best, found := owners[boxNode.opStart]
		if boxNode.opEnd >= groupEndIndex(res.Ops, boxNode.opStart) && (!found || boxNode.opEnd < best.opEnd) {
			owners[boxNode.opStart] = boxNode
		}
	}

	for begin, boxNode := range owners {
		applyBackdropBox(boxNode, res.Ops[begin].Group().BackdropFilter)
	}

	return len(owners) > 0
}

func opensBackdropGroup(ops []Op, boxNode *box) bool {
	if boxNode == nil || boxNode.style == nil || boxNode.opStart < 0 || boxNode.opStart >= len(ops) {
		return false
	}

	operation := &ops[boxNode.opStart]
	group := operation.Group()

	return group != nil && operation.IsGroupBegin() && hasBackdropFilter(group.BackdropFilter)
}

// groupEndIndex is the op closing the group opened at begin.
func groupEndIndex(ops []Op, begin int) int {
	depth := 0

	for idx := begin; idx < len(ops); idx++ {
		switch {
		case ops[idx].IsGroupBegin():
			depth++
		case ops[idx].IsGroupEnd():
			depth--
		}

		if depth == 0 {
			return idx
		}
	}

	return len(ops) - 1
}

func applyBackdropBox(boxNode *box, filter string) {
	// Styles can be shared between boxes: clone before mutating.
	own := *boxNode.style
	boxNode.style = &own
	boxNode.style.BackdropFilter = filter

	if boxNode.style.FontSize <= 0 {
		boxNode.style.FontSize = backdropFilterFontSize
	}
}

// bridgeCellRows groups the cell children of a bridged table into rows. The
// Blinkless pagination metadata has no <tr> boxes, so cells hang directly off
// the table box; cells that share a top edge form one row. Returns false when
// the table has no cell children or holds anything besides cells and captions
// (the caller then falls back to the plain child walk).
func bridgeCellRows(table *box) ([][]*box, bool) {
	var rows [][]*box

	var rowY float64

	for _, child := range table.children {
		if child == nil {
			continue
		}

		if child.kind != boxKindCell {
			if child.node != nil && strings.EqualFold(child.node.Name, htmlCaption) {
				continue
			}

			return nil, false
		}

		if len(rows) == 0 || math.Abs(child.y-rowY) > 0.5 {
			rows = append(rows, nil)
			rowY = child.y
		}

		rows[len(rows)-1] = append(rows[len(rows)-1], child)
	}

	return rows, len(rows) > 0
}

// copyBlinklessTextExtra carries the glyph-level payloads Blinkless stamps on
// a text op: stroke outline, word spacing, autospace, synthesis gate and the
// outline marker.
func copyBlinklessTextExtra(operation *Op, src *blinklayout.DisplayOp) {
	if width, color, ok := src.TextStroke(); ok {
		extra := operation.detachedExtraCopy()
		extra.TextStrokeWidth = width
		extra.TextStrokeColor = color
		extra.TextStrokeClear = 1 - src.TextStrokeAlpha()
		operation.opExtra = extra
	}

	if ws := src.TextWordSpacing(); ws != 0 {
		*operation = operation.withWordSpacing(ws)
	}

	if as := src.TextAutospace(); as != "" {
		*operation = operation.withTextAutospace(as)
	}

	if src.NoFakeBoldValue() {
		operation.detachExtra().NoFakeBold = true
	}

	if src.UprightText() {
		copyUprightText(operation, src)
	}

	if src.Outline() {
		operation.setOutline()
	}

	copyBlinklessTextClip(operation, src)
	copyBlinklessTextFill(operation, src)
}

// textClipReach bounds the clip around an op. An axis that does not clip
// comes through as a huge span, which is too large to write to a PDF.
const textClipReach = 1e4

// copyBlinklessTextClip carries the overflow clip of a text op that is partly
// outside its box. A transformed op is left alone: the clip would turn with it.
func copyBlinklessTextClip(operation *Op, src *blinklayout.DisplayOp) {
	clipX, clipY, clipW, clipH, ok := src.OverflowClip()
	if !ok || src.XformSet {
		return
	}

	left, right := max(clipX, src.X-textClipReach), min(clipX+clipW, src.X+textClipReach)
	top, bottom := max(clipY, src.Y-textClipReach), min(clipY+clipH, src.Y+textClipReach)

	extra := operation.detachExtra()
	extra.TextClipDX, extra.TextClipDY = left-src.X, top-src.Y
	extra.TextClipW, extra.TextClipH = max(right-left, 0), max(bottom-top, 0)
	extra.TextClipSet = true
}

func orDefault(val, def string) string {
	if val == "" {
		return def
	}

	return val
}
