// Package layout turns the parsed HTML tree plus resolved styles into a
// display list: absolute-positioned drawing operations in a continuous
// canvas (y grows downward from the top of the page content area). Painting
// into a pdf.Document is done by Paint (paint.go).
//
// Report-engine scope: block and inline flow, margin collapsing between
// siblings, tables (separate borders, colspan), images, lists, text wrapping
// with the embedded Liberation Sans font, float lite (left/right + clear),
// real inline-block, box-sizing, position relative/absolute/fixed lite,
// print-scoped sticky (page content box = scrollport; overflow boxes at
// scroll offset 0 — see sticky.go), and a
// partial flex (row/column) subset, CSS grid lite (tracks, gap, column span),
// and CSS multi-column lite (column-count/width/gap/span/fill).
package pdfpaint

import (
	"context"
	"math"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdfdom"
)

const (
	htmlTbody    = "tbody"
	htmlThead    = "thead"
	htmlCaption  = "caption"
	htmlColgroup = "colgroup"
	htmlTfoot    = "tfoot"
	htmlInput    = "input"
)

// CSS keyword constants shared by the layout engine. Kept here so repeated
// string literals resolve through one named value (goconst).
const (
	positionAbsolute        = "absolute"
	positionFixed           = fieldSizingFixed
	positionRelative        = "relative"
	positionStatic          = "static"
	positionSticky          = "sticky"
	balanceKeyword          = "balance"
	htmlMeter               = "meter"
	displayBlock            = "block"
	displayFlex             = "flex"
	displayGrid             = "grid"
	displayInlineFlex       = "inline-flex"
	displayInlineGrid       = "inline-grid"
	displaySubgrid          = "subgrid"
	displayFlowRoot         = "flow-root"
	displayTable            = "table"
	displayTableCell        = "table-cell"
	displayTableCaption     = "table-caption"
	displayTableRow         = "table-row"
	displayRowGroup         = "table-row-group"
	displayHeaderGroup      = "table-header-group"
	displayFooterGroup      = "table-footer-group"
	displayListItem         = "list-item"
	listStyleDisc           = "disc"
	listStyleSquare         = "square"
	listStyleDecimal        = "decimal"
	listPosInside           = "inside"
	listPosOutside          = "outside"
	htmlSection             = "section"
	pseudoBefore            = "before"
	pseudoAfter             = "after"
	bulletDisc              = "\u2022"
	borderCollapseValue     = namedFlowKeywordCollapse
	marginBreakKeep         = "keep"
	overflowWrapAnywhere    = "anywhere"
	overflowWrapBreakWord   = "break-word"
	borderStyleDashed       = "dashed"
	borderStyleDotted       = "dotted"
	textTransformNone       = "none"
	textTransformUppercase  = "uppercase"
	textTransformLowercase  = "lowercase"
	textTransformCapitalize = "capitalize"
	tableCellKind           = "cell"
	defaultTabSize          = 8
)

// Options controls a Layout run.
type Options struct {
	Width    float64 // viewport/content width in points
	Height   float64 // viewport height in points (for % heights)
	Font     *pdf.Font
	Faces    *pdf.FaceSet  // optional Liberation family; defaults loaded when nil
	Registry *pdf.Registry // optional discovered fonts (--font-path)
	Media    string        // "print" or "screen"; "" = apply "all" rules only
	// State carries the ids of the focused, hovered, and pressed elements for
	// the stateful pseudo-classes. An empty state matches none of them.
	// ImagesContext is the cancellation-aware image resolver. When set, it
	// takes precedence over Images.
	ImagesContext func(ctx context.Context, src string) ([]byte, error)
	Images        func(src string) ([]byte, error)
	Background    bool    // paint background colors
	DebugBoxes    bool    // outline every box for test/golden output
	Zoom          float64 // zoom factor; style lengths are scaled by it (any positive value, < 1 shrinks)
	// PrintLinkUnderline is an opt-in operator policy (--print-link-underline):
	// after cascade, force text-decoration:underline on a[href]. Default off
	// so author CSS (including inherit → none) is honored.
	PrintLinkUnderline bool
}

func finitePositive(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value > 0
}

func finiteNonNegative(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0
}

// Result is a display list plus the canvas bounds.
type Result struct {
	Ops    []Op
	Width  float64
	Height float64

	root        *box                                 // element box tree, kept for Paint (Locations)
	headingMeta map[*pdfdom.Node]headingBookmarkMeta // bridge heading/bookmark metadata for OutlineHeadings
	footnotes   *footnoteSet                         // lifted footnote bodies (footnote.go)
	boxes       []*box                               // flattened box list for repeated pagination updates

	// flowPages indexes non-fixed operations by their current canvas page while
	// pagination is settling. It is rebuilt when the display list is rewritten
	// and updated in place by shiftFlowY so flow shifts do not rescan operations
	// that are before the affected page.
	flowPages    [][]int
	flowPageOf   []int
	flowPos      []int
	flowPageSize float64
	flowBoxes    [][]int
	flowBoxPage  []int
	flowBoxPos   []int

	// flowStore, flowBoxStore and flowScratch retain the flow-index backing
	// arrays across rebuilds. The live flow* fields are cleared on
	// invalidation (callers detect a missing index by length) while these
	// stores keep the capacity for the next rebuild. releaseFlowIndex clears
	// the stores at the PDF-05 release point.
	flowStore    flowIndexStorage
	flowBoxStore flowIndexStorage
	flowScratch  flowIndexStorage

	// anchorVisible holds absolute boxes whose position-visibility
	// includes anchor-visible. Placement ran at layout time; the hide
	// decision waits for pagination (anchor_visible_pages.go).
	anchorVisible []anchorVisibleCandidate

	// hasAvoidInside and hasAfterBreak are style-only census facts rebuilt at
	// the top of each pagination pass. The fixpoint skips a policy walk when
	// its fact is false.
	hasAvoidInside bool
	hasAfterBreak  bool

	// hasStructElems records that buildStructureTree assigned structure
	// elements. A later non-UA repaint must still clear them.
	hasStructElems bool

	// pageSnapHeight records the page content height that multicol column
	// snapping used during Layout (Options.Height). Paint compares it with
	// its own content height so columns cannot snap to one boundary while
	// paint splits at another. Zero means no page-height-dependent snapping
	// ran, so any paint height is acceptable.
	pageSnapHeight float64

	// Pages maps page index → indices into Ops of the ops painted on that
	// page. Filled by Paint using its pagination semantics (an op goes to
	// the page containing its top edge; ops crossing a page boundary move
	// wholly to the next page).
	Pages [][]int
	// Locations lists every element box in document order with the page its
	// first op landed on and its canvas rect. Filled by Paint; boxes without
	// ops use the page of their y position.
	Locations []ElementLocation

	// MaxContentX is the right edge of fill, stroke, and image ops. Layout
	// sets it to at least Width so convert can skip a second op walk. Zero
	// means unknown (hand-built Result values).
	MaxContentX float64
	// HasIDs is set during Paint when any location node has an id attribute.
	HasIDs bool
	// HasFragmentLinks is set during Layout when any OpLinkURI starts with '#'.
	HasFragmentLinks bool
	// skipInitialBeforeAlways is set for independently painted body blocks.
	// Those results already start a new PDF page, so page-break-before:always
	// on the block itself would insert a blank page.
	skipInitialBeforeAlways bool
	// snapDeferred: text after a repeating table still awaits its page snap.
	snapDeferred bool
	// repeatBands are the page areas covered by repeated header and footer
	// clones.
	repeatBands []repeatBand
}

// CloneResult returns an independent pagination result. Display-list image
// bytes, page/index slices, and the layout-owned box graph are copied so a
// second paint or pagination pass cannot mutate the source result through a
// shallow alias.
func CloneResult(res *Result) *Result {
	if res == nil {
		return nil
	}

	clone := *res
	clone.Ops = cloneOps(res.Ops)
	clone.Pages = cloneIndexPages(res.Pages)
	clone.Locations = append([]ElementLocation(nil), res.Locations...)
	clone.flowPages = cloneIndexPages(res.flowPages)
	clone.flowPageOf = append([]int(nil), res.flowPageOf...)
	clone.flowPos = append([]int(nil), res.flowPos...)
	clone.flowBoxes = cloneIndexPages(res.flowBoxes)
	clone.flowBoxPage = append([]int(nil), res.flowBoxPage...)
	clone.flowBoxPos = append([]int(nil), res.flowBoxPos...)
	// The retained stores are scratch capacity: a clone must not reset arrays
	// the source still uses, so it starts with empty stores.
	clone.flowStore.reset()
	clone.flowBoxStore.reset()
	clone.flowScratch.reset()
	// cloneOps nils StructElem on every op, so the clone has no assigned
	// structure elements even when the source did.
	clone.hasStructElems = false

	boxes := make(map[*box]*box, len(res.boxes))
	clone.root = cloneBoxGraph(res.root, boxes)
	clone.boxes = make([]*box, len(res.boxes))

	for i, source := range res.boxes {
		clone.boxes[i] = cloneBoxGraph(source, boxes)
	}

	clone.anchorVisible = append([]anchorVisibleCandidate(nil), res.anchorVisible...)

	for i := range clone.anchorVisible {
		clone.anchorVisible[i].target = boxes[clone.anchorVisible[i].target]
		clone.anchorVisible[i].anchor = boxes[clone.anchorVisible[i].anchor]
	}

	return &clone
}

func cloneOps(src []Op) []Op {
	if src == nil {
		return nil
	}

	dst := make([]Op, len(src))
	for i := range src {
		dst[i] = src[i]
		dst[i].opExtra = cloneOpExtra(src[i].opExtra)
	}

	return dst
}

func cloneIndexPages(src [][]int) [][]int {
	if src == nil {
		return nil
	}

	dst := make([][]int, len(src))
	for i := range src {
		dst[i] = append([]int(nil), src[i]...)
	}

	return dst
}

func cloneBoxGraph(src *box, seen map[*box]*box) *box {
	if src == nil {
		return nil
	}

	if clone, ok := seen[src]; ok {
		return clone
	}

	clone := *src
	clone.children = nil
	clone.rows = nil
	clone.stickyPort = nil
	seen[src] = &clone

	for _, child := range src.children {
		clone.children = append(clone.children, cloneBoxGraph(child, seen))
	}

	for _, row := range src.rows {
		clonedRow := make([]*box, 0, len(row))
		for _, cell := range row {
			clonedRow = append(clonedRow, cloneBoxGraph(cell, seen))
		}

		clone.rows = append(clone.rows, clonedRow)
	}

	clone.stickyPort = cloneBoxGraph(src.stickyPort, seen)

	return &clone
}

// Workspace owns reusable display-list storage for sequential internal
// layouts. It is deliberately separate from Result so the established Layout
// and LayoutContext APIs keep their independent-result contract.
//
// A Workspace is not safe for concurrent use. Call Release only after Paint
// and every consumer has copied the result metadata it needs.
type Workspace struct {
	ops []Op
}

// Release returns a painted Result's display-list backing storage to w and
// clears Result references that would otherwise retain its box tree and paint
// indexes. It is a no-op for nil inputs.
func (w *Workspace) Release(res *Result) {
	if w == nil || res == nil {
		return
	}

	ops := res.Ops
	for i := range ops {
		ops[i] = Op{} //nolint:exhaustruct // drop extra pointers so Release can GC rare payloads
	}

	w.ops = ops[:0]
	res.Ops = nil
	res.root = nil
	res.boxes = nil
	res.flowPages = nil
	res.flowPageOf = nil
	res.flowPos = nil
	res.flowBoxes = nil
	res.flowBoxPage = nil
	res.flowBoxPos = nil
	res.flowStore.reset()
	res.flowBoxStore.reset()
	res.flowScratch.reset()
	res.Pages = nil
	res.Locations = nil
}

// ElementLocation describes where one element box landed after pagination.
// X/Y/W/H are in canvas coordinates (y down from the top of the page content
// area); Page is the page index the box's first op was painted on.
type ElementLocation struct {
	Node *pdfdom.Node
	Page int
	X, Y float64
	W, H float64
}

// NodeRef provides the neutral node projection used by outline.
func (loc ElementLocation) NodeRef() *pdfdom.Node { return loc.Node }

// PageIndex provides the neutral page projection used by outline.
func (loc ElementLocation) PageIndex() int { return loc.Page }

// Bounds provides the neutral rectangle projection used by outline.
func (loc ElementLocation) Bounds() (float64, float64, float64, float64) {
	return loc.X, loc.Y, loc.W, loc.H
}

// OpKind discriminates display-list operations. uint8 keeps the hot Op
// record packed; the enum is smaller than 256 values.
type OpKind uint8

const (
	// OpUnknown is the zero value of OpKind. Layout emits it only as the
	// boundary marker of a blend or isolation group, which carries no paint,
	// and painters treat it as inert so a zero Op cannot paint as OpFillRect.
	OpUnknown OpKind = iota
	OpFillRect
	OpStrokeRect
	OpLine
	OpText
	OpImage
	OpLinkURI
	OpBullet
	// OpGridRun is one table row's collapsed border grid emitted as a single
	// display-list entry. Grid holds the ordered line segments the row used to
	// append as individual OpLine entries; painters replay them in order.
	OpGridRun
)

// Stroke masks are used only by rounded border display-list operations.
const (
	StrokeMaskTop uint8 = 1 << iota
	StrokeMaskRight
	StrokeMaskBottom
	StrokeMaskLeft
)

// LineInset selects the side of a mixed-width CSS border whose stroke should
// be painted inward from the border-box edge.
const (
	LineInsetTop uint8 = 1 << iota
	LineInsetRight
	LineInsetBottom
	LineInsetLeft
	// LineInsetCaps mirrors blinkless: a gap rule stroke that ends on its
	// path ends. The PDF painter keeps the path and uses a butt cap.
	LineInsetCaps
)

// Op is one display-list operation. Coordinates are in canvas points; for
// OpText and OpBullet, Y is the baseline.
//
// Rare payloads (URI, Image, Xform, BlendMode, structure tags, text-transform,
// and text synthesis gates)
// live on the embedded *opExtra so the hot record is 256 bytes. Promoted
// field names stay so readers (paint, convert, imageout, tests) keep op.URI
// and op.Image. Writers must detachExtra before mutating those fields.
//
//nolint:recvcheck // paint readers take Op by value; extra writers need *Op
type Op struct {
	// ID is the stable logical identity of the operation. Pagination may split
	// one operation into several fragments; fragments retain this ID so
	// location/range ownership can be remapped without treating a fragment as
	// a new document operation.
	ID uint64

	X, Y    float64
	W, H    float64
	R, G, B float64 // 0..1
	Alpha   float64
	Width   float64 // stroke width for OpLine

	Size float64
	// LetterSpacing is the CSS letter-spacing value in points for text paint.
	LetterSpacing float64
	// InkDescent is the glyph descent below the baseline. H remains the line
	// box height; pagination uses this narrower metric for generated text so a
	// line is not moved merely because its leading crosses a page boundary.
	InkDescent float64

	Text string
	Font *pdf.Font
	// Grid holds the line segments of an OpGridRun. Nil for every other kind.
	Grid *GridRun
	*opExtra

	// Radius is the uniform border radius for rounded fill/stroke rectangles.
	// RadiusY is the vertical radius when corners are elliptical; 0 means ry=rx.
	Radius                                                                 float64
	RadiusTopLeft, RadiusTopRight, RadiusBottomRight, RadiusBottomLeft     float64
	RadiusY                                                                float64
	RadiusTopLeftY, RadiusTopRightY, RadiusBottomRightY, RadiusBottomLeftY float64

	// StickyID links display-list ops to a position:sticky box after parent
	// prependChrome shifts op indices (0 = not sticky).
	StickyID int
	// ZIndex paints later (higher) above earlier ops when non-zero or set.
	ZIndex int32
	// PositionedSeq numbers the innermost positioned element that emitted the
	// op, in document order. Positioned ops in one z-index band paint element
	// by element so a later overlapping box covers an earlier box's text.
	PositionedSeq int32
	// RotateDeg rotates the glyph around its baseline origin (PDF text matrix).
	// Independent of CSS transform CTM (which wraps the whole op via Xform).
	RotateDeg float32

	Kind OpKind
	// StrokeMask selects sides for a rounded OpStrokeRect. Zero means the
	// complete rounded rectangle; non-zero masks are used for mixed CSS
	// borders whose accented side must retain its corner arcs.
	StrokeMask uint8
	// LineInset selects inward paint geometry for mixed-width straight borders.
	// The logical OpLine coordinates remain on the border-box edge so
	// pagination ownership checks keep using layout geometry.
	LineInset   uint8
	Bold        bool
	FakeOblique bool // synthesize italic skew when face is upright
	IsJPEG      bool
	// IsBackground marks background/border images that belong to the chrome layer.
	IsBackground bool
	// Fixed marks ops from position:fixed boxes; Paint stamps them on every
	// page at viewport-relative coordinates.
	Fixed bool
	// Pinned keeps canvas Y stable under later index-suffix flow shifts
	// (repeated thead clones appended after document ops). Unlike Fixed,
	// pinned ops paint only on their natural page.
	Pinned bool
	// ZIndexSet marks an explicitly assigned ZIndex (including zero).
	ZIndexSet bool
	// Positioned marks operations emitted by an absolute/fixed subtree. Within
	// the same z-index band, positioned descendants paint above in-flow text,
	// while their own backgrounds remain below their own content.
	Positioned bool
	// XformSet marks a baked Xform; identity matrices stay unset.
	XformSet bool
}

// PaintLineGeometry returns the line geometry after applying mixed-border
// inward painting. The returned width is in the same points as the operation.
func (paintOp Op) PaintLineGeometry() (float64, float64, float64, float64, float64) {
	width := paintOp.Width
	if width <= 0 {
		width = 1
	}

	lineX, lineY, lineW, lineH := paintOp.X, paintOp.Y, paintOp.W, paintOp.H

	const halfWidthRatio = 0.5
	halfWidth := width * halfWidthRatio

	switch paintOp.LineInset {
	case LineInsetTop:
		lineX += halfWidth
		lineY += halfWidth
		lineW -= width
	case LineInsetRight:
		lineX -= halfWidth
		lineY += halfWidth
		lineH -= width
	case LineInsetBottom:
		lineX += halfWidth
		lineY -= halfWidth
		lineW -= width
	case LineInsetLeft:
		lineX += halfWidth
		lineY += halfWidth
		lineH -= width
	}

	if paintOp.LineInset != 0 {
		if lineW < 0 {
			lineW = 0
		}

		if lineH < 0 {
			lineH = 0
		}
	}

	return lineX, lineY, lineW, lineH, width
}

type box struct {
	node *pdfdom.Node
	// style points at the shared cascade ResolvedStyle (engine.styles).
	// Using a pointer avoids embedding ~1.3KB of style into every box — table
	// cells dominate box count on multi-page reports.
	style     *ResolvedStyle
	x, y      float64 // border-box top-left
	w, height float64 // border-box size
	// outlineInflate is the scaled distance from the border box to the
	// outline stroke centerline (0 when no outline paints). Stamped where
	// outline ops are emitted so paint-time ownership checks need no engine
	// scale (opOwnedBy).
	outlineInflate float64
	kind           boxKind
	// packed flags — keep together to avoid padding.
	paginationShifted bool // row was moved by a table pagination fixpoint
	sticky            bool
	stickyTopSet      bool
	stickyRightSet    bool
	stickyBottomSet   bool
	stickyLeftSet     bool
	// opStart/opEnd bound the inclusive range of e.ops indices that this
	// box's subtree emitted. opEnd < opStart means the box emitted nothing
	// (e.g. boxes built during a noEmit measure pass).
	opStart, opEnd int
	children       []*box
	flowIndex      int // transient index in Result.boxes during pagination

	// naturalOverflow is the content overflow below the box before pagination
	// moved anything (recordNaturalOverflow).
	naturalOverflow float64
	// escaped are the floats that hung below the box before pagination.
	escaped []*box

	// bgRepaint lays the background images out again; bgHeight is the box
	// height they are painted for. Nil without background images.
	bgRepaint repaintFunc
	bgHeight  float64

	// rowSpacing is the used vertical border-spacing between rows of a table box.
	rowSpacing float64
	// table cells
	rowSpan int // vertical span (default 1) for <td rowspan>
	// rowBoxH is the height of the cell's starting row only. For rowspan>1,
	// h covers the full span (background/borders) while rowBoxH is what
	// rowsIntact uses so bottom-edge paint ops do not make the first row
	// look multi-page.
	rowBoxH float64
	// gapAbove is the unpaginated space between the paint of this row and of the
	// row above, set on a row's first cell. A spacer row, or a tall row with
	// little paint, leaves room there that is not a stale gap.
	gapAbove float64
	// flowed is the unpaginated placing of a tall cell's text.
	flowed *cellText
	// rows[i] holds the cell boxes of table row i, in document order. The
	// row's op range is from rows[i][0].opStart to rows[i][len-1].opEnd.
	rows [][]*box
	// headerRows is the number of leading rows that came from <thead> /
	// table-header-group (for repeating headers across pages).
	headerRows int
	// footerRows is the number of trailing rows that came from <tfoot> /
	// table-footer-group (for repeating footers across pages).
	footerRows int
	// sticky: print-scoped position:sticky (see sticky.go). Insets are scaled
	// points; cb* is filled at pagination time from the parent box.
	// stickyPort is the nearest overflow:auto|scroll|hidden|clip ancestor
	// (scrollport at offset 0); nil means page content box is the scrollport.
	stickyID                 int
	stickyTop, stickyRight   float64
	stickyBottom, stickyLeft float64
	stickyPort               *box
	cbX, cbY, cbW, cbH       float64
}
