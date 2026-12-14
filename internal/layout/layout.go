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
package layout

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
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

// Static validation errors for Options and PaintOptions. Dynamic values are
// wrapped with %w at the return site so messages keep their detail.
var (
	errInvalidViewportWidth  = errors.New("layout: width must be finite and greater than zero")
	errInvalidViewportHeight = errors.New("layout: height must be finite and non-negative")
	errInvalidZoom           = errors.New("layout: zoom must be zero or a finite positive value")
	errInvalidMediaValue     = errors.New("layout: media")
)

// Options controls a Layout run.
type Options struct {
	Width    float64 // viewport/content width in points
	Height   float64 // viewport height in points (for % heights)
	Font     *pdf.Font
	Faces    *pdf.FaceSet  // optional Liberation family; defaults loaded when nil
	Registry *pdf.Registry // optional discovered fonts (--font-path)
	Sheets   []*css.Stylesheet
	Media    string // "print" or "screen"; "" = apply "all" rules only
	// State carries the ids of the focused, hovered, and pressed elements for
	// the stateful pseudo-classes. An empty state matches none of them.
	State css.MatchState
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

// validate rejects option values that would otherwise be silently clamped
// or ignored: a non-positive viewport width, a negative viewport height (0
// means unset), a negative or non-finite zoom (zoomScale would clamp it to
// 1), and media values other than print, screen, or empty.
func (o Options) validate() error {
	if !finitePositive(o.Width) {
		return fmt.Errorf("%w, got %g", errInvalidViewportWidth, o.Width)
	}

	if !finiteNonNegative(o.Height) {
		return fmt.Errorf("%w, got %g", errInvalidViewportHeight, o.Height)
	}

	if o.Zoom != 0 && !finitePositive(o.Zoom) {
		return fmt.Errorf("%w, got %g", errInvalidZoom, o.Zoom)
	}

	switch strings.ToLower(strings.TrimSpace(o.Media)) {
	case "", "print", "screen":
		return nil
	default:
		return fmt.Errorf("%w %q is not print or screen", errInvalidMediaValue, o.Media)
	}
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

	root        *box                               // element box tree, kept for Paint (Locations)
	headingMeta map[*html.Node]headingBookmarkMeta // bridge heading/bookmark metadata for OutlineHeadings
	boxes       []*box                             // flattened box list for repeated pagination updates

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
	Node *html.Node
	Page int
	X, Y float64
	W, H float64
}

// NodeRef provides the neutral node projection used by outline.
func (loc ElementLocation) NodeRef() *html.Node { return loc.Node }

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

type engine struct {
	opts     Options
	ctx      context.Context //nolint:containedctx // ctx is checked at recursion boundaries (checkContext)
	err      error
	font     *pdf.Font // default/regular face (metrics fallback)
	faces    *pdf.FaceSet
	registry *pdf.Registry
	// styles holds immutable resolved styles per node (from resolveStylesCtx).
	// Transient layout sizes use styleOverrides and engine-generated anonymous
	// nodes use syntheticStyles; callers use stylePtr for shared
	// *ResolvedStyle without a second copy.
	styles          map[*html.Node]*ResolvedStyle
	syntheticStyles map[*html.Node]*ResolvedStyle
	styleOverrides  []styleOverride
	ops             []Op
	// stackCtxs / nextStackCtx are the nesting context stamp stack
	// (cascade_contexts.go): one frame per pushZ scope.
	stackCtxs    []stackCtxFrame
	nextStackCtx int32
	gridScratch  []GridSeg // reusable row-grid collector storage
	noEmit       bool      // measurement mode: compute geometry without emitting ops
	// maxRotatedRunW is the widest rotated (sideways) text advance seen in the
	// current build subtree. verticalWritingHeight consumes it instead of
	// scanning e.ops so measured geometry matches emitted geometry when
	// noEmit drops the rotated text ops.
	maxRotatedRunW float64
	height         float64
	scale          float64 // zoom factor applied to style lengths (>= 1)
	zIndex         int
	zIndexSet      bool
	positioned     bool
	posSeq         int // PositionedSeq stamped on new ops
	posSeqNext     int
	absFrames      []absFrame                  // containing blocks of open positioned ancestors
	absStatic      map[*html.Node]absStaticPos // flow position of deferred absolute boxes
	blendMode      string
	// blendGroup is the CSS element group that owns newly emitted ops
	// (mix-blend-mode or isolation: isolate). nil means page-level paint.
	// blendGroupOwner is the style that created the innermost group, so the
	// same element's inline runs are not wrapped in a second group.
	blendGroup      *BlendGroup
	blendGroupOwner *ResolvedStyle
	nextGroupID     int
	stickySeq       int // monotonically increasing sticky box IDs (for Op.StickyID)
	// transformCBDepth counts ancestors with transform≠none; fixed→absolute CB.
	transformCBDepth int
	// imgMaxW > 0 clamps replaced <img> boxes to this containing-block width
	// (table cell / float / inline formatting context).
	imgMaxW float64
	// inlineCBW is the inline formatting context's content width when > 0;
	// used so width:% on inline-blocks resolves against the real CB.
	inlineCBW float64
	// imgCache resolves each <img src> at most once per Layout run (measure
	// and build share the same decode).
	imgCache map[string]*imageRef
	// containers is the last size-container map used for cascade (nil if none);
	// pseudo-content reuses it so @container gates match cascadeRaw.
	containers map[*html.Node]sizeContainer
	// bfcFloats is the floatState of the nearest enclosing BFC. Ordinary
	// blocks reuse it so floats affect later siblings; BFC roots push a
	// fresh state (see pushBFCFloats).
	bfcFloats *floatState
	// bfcStack restores previous BFC float states without allocating a
	// closure per push (table cells establish a BFC each).
	bfcStack []*floatState
	// bfcPool recycles floatState values for pushBFCFloats.
	bfcPool []*floatState
	// measureFloatDepth is non-zero while a noEmit measure pass is running.
	// Measurement must not leave floats in the enclosing BFC, or a later real
	// build packs a new float beside a ghost one (case 29: float:left in a
	// column flex item landed at the right content edge).
	measureFloatDepth int
	// measureFloats is the scratch state float registration is redirected to
	// during the outermost measure scope; savedBFCFloats restores the live
	// state when that scope ends.
	measureFloats  floatState
	savedBFCFloats *floatState
	// absCBHeights carries the containing-block height to deferred absolute
	// children after their in-flow parent has finished determining its size.
	absCBHeights map[*html.Node]float64
	// initialCBHeight is Options.Height while that viewport is the percentage
	// basis for the root element. flowCBHeight points at it for that element.
	initialCBHeight float64
	flowCBHeight    *float64 // nil means the in-flow containing-block height is indefinite
	// inlineItemPool recycles temporary inline-item backing arrays. The pool is
	// engine-local because layout is single-threaded and nested inline layout
	// must retain each active caller's slice.
	inlineItemPool [][]inlineItem
	// deferredChrome holds background/border ops to splice in one linear
	// pass (finalizeChrome) for the common non-sticky/non-fixed/non-transform
	// path. Sticky/fixed/transform boxes still splice immediately.
	deferredChrome []chromeEntry
	// anchorVisible queues anchor-visible hide candidates recorded by
	// placeAnchorTarget; finalizeResult copies them onto the Result.
	anchorVisible []anchorVisibleCandidate
	nextOpID      uint64
	// faceByStyle caches faceFor results for this Layout run (family hash +
	// weight/italic). Avoids repeating registry lookups on every measure call.
	faceByStyle map[faceStyleKey]*pdf.Font
	// faceByRune caches faceForRune fallback results for this Layout run
	// (only glyphs missing from the primary face). Key uses a family hash so
	// lookups allocate no joined family string.
	faceByRune map[faceRuneKey]*pdf.Font
	// needsXformStamp is set when any built box has transform≠none or
	// opacity<1 so stampBoxTransforms can skip the full tree walk.
	needsXformStamp bool
	decorBreak      decorBreakState // box-decoration-break slice state (inline_decoration_break.go)
	// pageSnapHeight records the finite Options.Height that multicol column
	// snapping used (0 when no multicol page-height snapping ran). Paint
	// rejects a mismatch instead of splitting ops at a boundary the layout
	// never snapped to.
	pageSnapHeight float64
	// namedFlows and namedFlowScanDone carry the named-flow registry for
	// one Layout run (flow_wrap_wire.go): flow idents map to their
	// source node, scanned once per run.
	namedFlows      map[string]*namedFlowWire
	namedFlowScanOK bool
}

// styleOverride temporarily substitutes one node's resolved style while that
// node is built. Overrides are engine-local and form a stack so nested builds
// always observe the most recent override for the same node.
type styleOverride struct {
	node  *html.Node
	style *ResolvedStyle
}

// faceStyleKey is the faceFor cache key for one CSS face identity, including
// variation axes so instanced faces are not reused across settings.
type faceStyleKey struct {
	famHash     uint64
	weight      int
	italic      bool
	optical     string
	variations  string
	opticalSize uint64
}

// faceRuneKey is the faceForRune fallback cache key for one (style face
// identity, rune). famHash is FNV-1a over FontFamily tokens (no Join alloc).
type faceRuneKey struct {
	famHash     uint64
	weight      int
	italic      bool
	r           rune
	optical     string
	variations  string
	opticalSize uint64
}

// chromeEntry records one box's background/border ops for insertion before
// the content op at index `at`. Owner is the box that requested chrome so
// chrome-only ranges and geometry shifts can be applied after merge.
type chromeEntry struct {
	at  int
	ops []Op
	b   *box
}

// faceFor selects the TrueType face for a resolved style (bold/italic),
// preferring CSS font-family matches from the opt-in registry, then the
// bundled Liberation FaceSet.
func (e *engine) faceFor(sty *ResolvedStyle) *pdf.Font {
	if sty == nil {
		return e.font
	}

	optical, variations, sizeBits := variationCacheBits(sty)
	key := faceStyleKey{
		famHash:     sty.famHash,
		weight:      sty.FontWeight,
		italic:      sty.FontItalic,
		optical:     optical,
		variations:  variations,
		opticalSize: sizeBits,
	}

	if e.faceByStyle != nil {
		if f, ok := e.faceByStyle[key]; ok {
			return f
		}
	}

	face := e.lookupFaceFor(sty)

	if e.faceByStyle == nil {
		e.faceByStyle = make(map[faceStyleKey]*pdf.Font)
	}

	e.faceByStyle[key] = face

	return face
}

// lookupFaceFor is the uncached faceFor path.
func (e *engine) lookupFaceFor(sty *ResolvedStyle) *pdf.Font {
	if sty == nil {
		return e.font
	}

	return resolveFontVariants(sty, e.lookupBaseFaceFor(sty))
}

// lookupBaseFaceFor resolves the CSS family/weight/italic face without the
// font-variation family consumer.
func (e *engine) lookupBaseFaceFor(sty *ResolvedStyle) *pdf.Font {
	if e.registry != nil {
		if f := e.registry.Lookup(sty.FontFamily, sty.FontWeight, sty.FontItalic); f != nil {
			return f
		}
	}

	if e.faces != nil {
		if f := e.faces.ResolveFamily(sty.FontFamily, sty.FontWeight, sty.FontItalic); f != nil {
			return f
		}

		if f := e.faces.Resolve(sty.FontWeight, sty.FontItalic); f != nil {
			return f
		}
	}

	return e.font
}

// faceForRune picks the first CSS font-family face (then defaults) that has a
// glyph for r — browser-like fallback so Hangul/Latin/CJK can come from
// different faces in one run.
//
// Fast path: when the primary face covers r (common for Latin/report text),
// return it without a map lookup. Fallback faces are cached under a hash key
// that does not allocate a joined family string.
func (e *engine) faceForRune(sty *ResolvedStyle, runeValue rune) *pdf.Font {
	if sty == nil {
		return e.font
	}

	primary := e.faceFor(sty)

	if isRuneWhitespace(runeValue) {
		return primary
	}

	if primary != nil && primary.GlyphID(runeValue) != 0 {
		return primary
	}

	return e.faceForRuneFallback(sty, runeValue, primary)
}

// faceForRuneFallback resolves and caches a non-primary face for a missing glyph.
func (e *engine) faceForRuneFallback(sty *ResolvedStyle, runeValue rune, primary *pdf.Font) *pdf.Font {
	if sty == nil {
		return primary
	}

	optical, variations, sizeBits := variationCacheBits(sty)
	key := faceRuneKey{
		famHash:     sty.famHash,
		weight:      sty.FontWeight,
		italic:      sty.FontItalic,
		r:           runeValue,
		optical:     optical,
		variations:  variations,
		opticalSize: sizeBits,
	}

	if e.faceByRune != nil {
		if f, ok := e.faceByRune[key]; ok {
			return f
		}
	}

	face := e.lookupFaceForRune(sty, runeValue)
	if face == nil {
		face = primary
	}

	if e.faceByRune == nil {
		e.faceByRune = make(map[faceRuneKey]*pdf.Font)
	}

	e.faceByRune[key] = face

	return face
}

// lookupFaceForRune is the uncached face resolution path.
func (e *engine) lookupFaceForRune(sty *ResolvedStyle, runeValue rune) *pdf.Font {
	if sty == nil {
		return e.font
	}

	return resolveFontVariants(sty, e.lookupBaseFaceForRune(sty, runeValue))
}

// lookupBaseFaceForRune resolves a per-rune fallback face without instancing.
func (e *engine) lookupBaseFaceForRune(sty *ResolvedStyle, runeValue rune) *pdf.Font {
	if f := e.registryFamilyWithGlyph(sty, runeValue); f != nil {
		return f
	}

	if f := e.facesWithGlyph(sty, runeValue); f != nil {
		return f
	}

	if e.font != nil && e.font.GlyphID(runeValue) != 0 {
		return e.font
	}

	// Last resort: any opt-in registry face that covers this codepoint
	// (DejaVu/Noto when --font-path / --use-system-fonts scanned them).
	if f := e.registryGlyphFallback(sty, runeValue); f != nil {
		return f
	}

	return e.faceFor(sty)
}

// isRuneWhitespace reports whether r is a rune that inline layout trims.
func isRuneWhitespace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r'
}

// registryGlyphFallback is the last-resort registry lookup: any opt-in face
// covering r, regardless of CSS font-family.
func (e *engine) registryGlyphFallback(st *ResolvedStyle, r rune) *pdf.Font {
	if e.registry == nil || st == nil {
		return nil
	}

	return e.registry.FindWithGlyph(r, st.FontWeight, st.FontItalic)
}

// registryFamilyWithGlyph looks up the first CSS font-family face that has a
// glyph for runeValue.
func (e *engine) registryFamilyWithGlyph(style *ResolvedStyle, runeValue rune) *pdf.Font {
	if e.registry == nil || style == nil {
		return nil
	}

	// Reuse a one-element slice header so Lookup does not allocate per family.
	var one [1]string

	for _, fam := range style.FontFamily {
		one[0] = fam

		f := e.registry.Lookup(one[:], style.FontWeight, style.FontItalic)
		if f != nil && f.GlyphID(runeValue) != 0 {
			return f
		}
	}

	return nil
}

// facesWithGlyph resolves the default faces and returns the first that has a
// glyph for runeValue.
//
//nolint:cyclop // ordered fallback search is intentionally explicit
func (e *engine) facesWithGlyph(style *ResolvedStyle, runeValue rune) *pdf.Font {
	if e.faces == nil || style == nil {
		return nil
	}

	if f := e.faces.ResolveFamily(style.FontFamily, style.FontWeight, style.FontItalic); f != nil &&
		f.GlyphID(runeValue) != 0 {
		return f
	}

	if f := e.faces.Resolve(style.FontWeight, style.FontItalic); f != nil && f.GlyphID(runeValue) != 0 {
		return f
	}

	if style.FontWeight >= fontWeightBoldValue && e.faces.UnicodeFallbackBold != nil &&
		e.faces.UnicodeFallbackBold.GlyphID(runeValue) != 0 {
		return e.faces.UnicodeFallbackBold
	}

	if e.faces.UnicodeFallback != nil && e.faces.UnicodeFallback.GlyphID(runeValue) != 0 {
		return e.faces.UnicodeFallback
	}

	return nil
}

// scalePt applies the engine zoom factor to a style length in points.
func (e *engine) scalePt(v float64) float64 { return v * e.scale }

// zoomScale returns the effective zoom factor: any positive opts.Zoom
// (values below 1 shrink; 0 means no zoom).
func zoomScale(z float64) float64 {
	if z > 0 {
		return z
	}

	return 1
}

func (e *engine) add(paintOp Op) {
	if e.checkContext() || e.noEmit {
		return
	}

	if paintOp.ID == 0 {
		e.nextOpID++
		paintOp.ID = e.nextOpID
	}

	if !e.noEmit {
		paintOp.bindEmptyExtra()
		paintOp.ZIndex = opZIndex(e.zIndex)
		paintOp.ZIndexSet = e.zIndexSet
		paintOp.Positioned = e.positioned
		paintOp.PositionedSeq = opSeq(e.posSeq)
		paintOp.stampStackCtx(e)

		if e.blendGroup != nil {
			// Group members carry the group pointer, not the inherited blend
			// mode: the painter composites the buffered group once instead of
			// blending every operation separately.
			paintOp.setBlendGroup(e.blendGroup)
		} else if paintOp.BlendMode == "" || paintOp.BlendMode == blendNormal {
			paintOp.setBlendMode(e.blendMode)
		}

		e.ops = append(e.ops, paintOp)
	}
}

// checkContext is intentionally cheap and is called at recursive layout
// boundaries. Existing Layout callers keep the same behavior through the
// background-context wrapper, while LayoutContext can stop large documents
// during tree construction instead of waiting for painting.
func (e *engine) checkContext() bool {
	if e.err != nil {
		return true
	}

	if e.ctx == nil {
		return false
	}

	if err := e.ctx.Err(); err != nil {
		e.err = err

		return true
	}

	return false
}

// blendScope captures the state pushZ overrides for one element so popZ can
// restore it and close the element's group.
type blendScope struct {
	prevZ          int
	prevZSet       bool
	prevPositioned bool
	prevPosSeq     int
	prevBlendMode  string
	prevGroup      *BlendGroup
	prevGroupOwner *ResolvedStyle
	// beginMark is the op index of this element's begin marker, -1 when the
	// element creates no group.
	beginMark int
}

// pushZ enters one element's stacking and compositing scope, emitting the
// group begin marker when mix-blend-mode or isolation creates a group. owner
// is the resolved style pointer that identifies the element.
func (e *engine) pushZ(style ResolvedStyle, owner *ResolvedStyle) blendScope {
	prev := blendScope{
		prevZ:          e.zIndex,
		prevZSet:       e.zIndexSet,
		prevPositioned: e.positioned,
		prevPosSeq:     e.posSeq,
		prevBlendMode:  e.blendMode,
		prevGroup:      e.blendGroup,
		prevGroupOwner: e.blendGroupOwner,
		beginMark:      -1,
	}
	createsBlendContext := style.MixBlendMode != blendNormal || style.Isolation == "isolate" ||
		hasBackdropFilter(style.BackdropFilter)

	e.enterPositioned(style.Position)

	e.enterStackingContext(style, createsBlendContext)
	e.stampPushZ(style, createsBlendContext)
	e.enterBlendIsolation(style, owner)

	if e.blendGroup != prev.prevGroup {
		prev.beginMark = e.addGroupMark(e.blendGroup, groupMarkBegin)
	}

	return prev
}

// enterStackingContext applies CSS stacking-context creation: an explicit
// z-index wins, otherwise transform, opacity, blend, or isolation reset the
// level to zero.
func (e *engine) enterStackingContext(style ResolvedStyle, createsBlendContext bool) {
	if style.ZIndexSet {
		e.zIndex = style.ZIndex
		e.zIndexSet = true
	} else if style.HasTransform || style.Opacity < 1 || createsBlendContext {
		// CSS: transform, opacity, blend, and isolation create a stacking context.
		e.zIndex = 0
		e.zIndexSet = true
	}
}

// enterBlendIsolation applies the transform stamp and enters the element's
// blend group. An HTML element that blends, or that isolates, is an isolated
// group per CSS Compositing 3.2, so the group starts on a transparent
// backdrop; descendants inherit the group membership instead of the mode.
//
//nolint:cyclop // enterBlendIsolation keeps its decision branches together
func (e *engine) enterBlendIsolation(style ResolvedStyle, owner *ResolvedStyle) {
	if style.HasTransform || style.Opacity < 1 {
		e.needsXformStamp = true
	}

	// normalizeBlendMode accepts the CSS vocabulary; the style apply arm
	// already normalized MixBlendMode, so only "normal"/empty skip.
	mode := ""
	if style.MixBlendMode != "" && style.MixBlendMode != blendNormal {
		mode = style.MixBlendMode
	}

	// A masked element needs a group even without blend mode or
	// isolation: the group form is what the PDF /SMask applies to.
	// softMaskForStyle returns nil on the empty/none fast path, so
	// unmasked elements keep the original early return.
	mask, maskSpec := e.softMaskForStyle(style)

	var maskBorderSpec *maskBorderGroupSpec

	if maskSpec == nil {
		maskBorderSpec = e.maskBorderGroupSpecForStyle(style)
	}

	if mode == "" && style.Isolation != "isolate" && mask == nil && maskSpec == nil && maskBorderSpec == nil &&
		!hasBackdropFilter(style.BackdropFilter) {
		return
	}

	e.nextGroupID++
	e.blendGroup = &BlendGroup{
		ID:             e.nextGroupID,
		Mode:           mode,
		Isolate:        true,
		Parent:         e.blendGroup,
		Mask:           mask,
		maskSpec:       maskSpec,
		maskBorderSpec: maskBorderSpec,
		BackdropFilter: style.BackdropFilter,
		maskRect:       [4]float64{},
	}
	e.blendGroupOwner = owner

	if style.Isolation == "isolate" {
		e.blendMode = ""
	}

	if mode != "" {
		e.blendMode = mode
	}
}

// addGroupMark appends a begin/end boundary op for group and returns its op
// index, or -1 when emission is suppressed.
func (e *engine) addGroupMark(group *BlendGroup, mark uint8) int {
	if group == nil || e.checkContext() || e.noEmit {
		return -1
	}

	e.nextOpID++

	markOp := Op{ //nolint:exhaustruct // marker ops carry only identity and scope
		ID:            e.nextOpID,
		Kind:          OpUnknown,
		ZIndex:        opZIndex(e.zIndex),
		ZIndexSet:     e.zIndexSet,
		Positioned:    e.positioned,
		PositionedSeq: opSeq(e.posSeq),
	}
	markOp.stampStackCtx(e)
	markOp.setGroupMark(group, mark)
	e.ops = append(e.ops, markOp)

	return len(e.ops) - 1
}

// patchGroupMark stamps the owning element's geometry onto a boundary marker.
// Flow scans (table sliver repair, row tops, page buckets) read op Y, so a
// zero-height marker at the canvas origin would move unrelated boxes.
func (e *engine) patchGroupMark(idx int, posX, posY, width, height float64) {
	if idx < 0 || idx >= len(e.ops) {
		return
	}

	e.ops[idx].X = posX
	e.ops[idx].Y = posY
	e.ops[idx].W = width
	e.ops[idx].H = height
}

// popZ restores the scope pushZ saved. When the element created a group, the
// end marker is emitted here so the markers stay balanced even when the
// subtree build emitted no paint operations.
func (e *engine) popZ(scope blendScope, boxNode *box) {
	if scope.beginMark >= 0 {
		if boxNode != nil {
			e.placeMaskOnBox(boxNode)
			e.placeMaskBorderOnBox(boxNode)
			e.patchGroupMark(scope.beginMark, boxNode.x, boxNode.y, boxNode.w, boxNode.height)
		}

		endMark := e.addGroupMark(e.blendGroup, groupMarkEnd)

		if boxNode != nil {
			e.patchGroupMark(endMark, boxNode.x, boxNode.y, boxNode.w, boxNode.height)
		}
	}

	e.zIndex = scope.prevZ
	e.zIndexSet = scope.prevZSet
	e.positioned = scope.prevPositioned
	e.posSeq = scope.prevPosSeq
	e.blendMode = scope.prevBlendMode
	e.blendGroup = scope.prevGroup
	e.blendGroupOwner = scope.prevGroupOwner
	e.stampPopZ()
}

// Layout renders the document into a display list.
func Layout(root *html.Node, opts Options) (*Result, error) {
	return LayoutContext(context.Background(), root, opts)
}

// LayoutContext renders the document into a display list and observes ctx at
// style-pass and recursive tree-construction checkpoints. Layout remains the
// compatibility entry point for callers that do not need cancellation.
func LayoutContext(ctx context.Context, //nolint:revive // legacy Layout adapter
	root *html.Node, opts Options,
) (*Result, error) {
	return layoutContext(ctx, root, opts, nil)
}

// WithWorkspace is the sequential internal layout form that
// borrows display-list storage from workspace. Call workspace.Release after
// Paint and metadata projection, before the next layout using it.
func WithWorkspace(ctx context.Context, root *html.Node, opts Options, workspace *Workspace) (*Result, error) {
	return layoutContext(ctx, root, opts, workspace)
}

func layoutContext(
	ctx context.Context,
	root *html.Node, opts Options, workspace *Workspace,
) (*Result, error) {
	return layoutContextWithStyles(ctx, root, opts, workspace, nil)
}

// newEngine constructs the layout engine state (extracted from LayoutContext
// for clarity).
func newEngine(
	ctx context.Context, opts Options, faces *pdf.FaceSet, font *pdf.Font,
	styles map[*html.Node]*ResolvedStyle, containers map[*html.Node]sizeContainer, ops []Op,
) *engine {
	return &engine{ //nolint:exhaustruct // intentional zero fields
		opts:       opts,
		ctx:        ctx,
		font:       font,
		faces:      faces,
		registry:   opts.Registry,
		styles:     styles,
		scale:      zoomScale(opts.Zoom),
		containers: containers,
		ops:        ops,
	}
}

// finalizeResult builds the display list and Result from the constructed
// engine (extracted from LayoutContext for clarity).
func finalizeResult(eng *engine, root *html.Node, opts Options) (*Result, error) {
	eng.seedInitialContainingBlock()
	boxNode := eng.build(root, opts.Width, 0, 0)

	if eng.err != nil {
		return nil, eng.err
	}
	// Merge deferred background/border ops before stamping sticky/fixed flags
	// and CSS transforms (those passes need final op indices).
	eng.resolveAnchorPositions(boxNode)
	// Named-flow remainders with no later region hide before the chrome
	// merge invalidates op indices (flow_wrap_wire.go).
	eng.finishNamedFlowsWire(boxNode)
	eng.finalizeChrome(boxNode)

	boxes := make([]*box, 0)
	flattenBoxes(boxNode, &boxes)

	res := &Result{ //nolint:exhaustruct // intentional zero fields
		Ops:            eng.ops,
		Width:          opts.Width,
		Height:         opts.Height,
		pageSnapHeight: eng.pageSnapHeight,
		anchorVisible:  eng.anchorVisible,
		root:           boxNode,
		boxes:          boxes,
	}
	if boxNode != nil {
		res.Height = boxNode.y + boxNode.height
	}

	if res.Height < eng.height {
		res.Height = eng.height
	}
	// Paint-time CSS transforms/opacity: stamp composed CTMs after geometry
	// is final so transform-origin % resolves against the border box.
	// Skip the full tree walk when no element had transform/opacity.
	if eng.needsXformStamp {
		stampBoxTransforms(boxNode, IdentityMatrix(), res.Ops)
	}

	res.MaxContentX, res.HasFragmentLinks = censusOps(res.Ops, opts.Width)

	return res, nil
}

// censusOps records the right edge of fill/stroke/image ops and whether any
// link URI is a same-document fragment. Width is the floor so MaxContentX is
// never zero after a real Layout (zero stays the hand-built Result signal).
func censusOps(ops []Op, width float64) (float64, bool) {
	maxX := width
	hasFrag := false

	for idx := range ops {
		switch ops[idx].Kind {
		case OpFillRect, OpStrokeRect, OpImage:
			if ext := ops[idx].X + ops[idx].W; ext > maxX {
				maxX = ext
			}
		case OpLinkURI:
			if !hasFrag && strings.HasPrefix(ops[idx].URI, "#") {
				hasFrag = true
			}
		case OpLine, OpGridRun, OpText, OpBullet, OpUnknown, opKindNoop:
			continue
		}
	}

	return maxX, hasFrag
}

// resolveStylesForLayout runs the cascade, re-cascading once when @container
// rules match measured size containers (a nested remount covers container-type
// changes). Returns the final styles and the container map used (nil when no
// size containers matched).
func resolveStylesForLayout(
	root *html.Node, opts Options,
) (map[*html.Node]*ResolvedStyle, map[*html.Node]sizeContainer) {
	styles, containers, _ := resolveStylesForLayoutContext(context.Background(), root, opts)

	return styles, containers
}

//nolint:wsl // container remount gates are intentionally kept in lifecycle order.
func resolveStylesForLayoutContext(
	ctx context.Context, root *html.Node, opts Options,
) (map[*html.Node]*ResolvedStyle, map[*html.Node]sizeContainer, error) {
	// Pass 1: cascade without @container (used sizes unknown).
	styles, err := resolveStylesWithContext(ctx, root, opts, nil)
	if err != nil {
		return nil, nil, err
	}

	if !css.HasContainerRules(opts.Sheets) {
		return styles, nil, nil
	}
	// After definite inline sizes of size containers are known, re-cascade so
	// matching @container rules apply, then lay out once with final styles.
	cinfo, err := measureSizeContainersContext(ctx, root, styles, opts.Width)
	if err != nil {
		return nil, nil, err
	}
	if len(cinfo) == 0 {
		return styles, nil, nil
	}

	styles, err = resolveStylesWithContext(ctx, root, opts, cinfo)
	if err != nil {
		return nil, nil, err
	}

	// One nested remount: @container may change nested container-type.
	cinfo2, err := measureSizeContainersContext(ctx, root, styles, opts.Width)
	if err != nil {
		return nil, nil, err
	}
	if len(cinfo2) != len(cinfo) || !sameSizeContainers(cinfo, cinfo2) {
		styles, err = resolveStylesWithContext(ctx, root, opts, cinfo2)
		if err != nil {
			return nil, nil, err
		}

		return styles, cinfo2, nil
	}

	return styles, cinfo, nil
}

// sameSizeContainers reports whether two container measurements agree for
// every node (a changed used inline size / font size forces another pass).
func sameSizeContainers(a, b map[*html.Node]sizeContainer) bool {
	for n, sa := range a {
		sb, ok := b[n]
		if !ok || !sameSizeContainerState(sa, sb) {
			return false
		}
	}

	return true
}

func (e *engine) stylePtr(node *html.Node) *ResolvedStyle {
	for _, override := range slices.Backward(e.styleOverrides) {
		if override.node == node {
			return override.style
		}
	}

	if p := e.syntheticStyles[node]; p != nil {
		return p
	}

	styles := e.styles
	if p := styles[node]; p != nil {
		return p
	}

	// Missing node (should not happen for walked trees): stable empty style.
	return &zeroResolvedStyle
}

// hasStyle reports whether node has a resolved, overridden, or synthetic
// style. stylePtr returns the shared zero style when it does not.
func (e *engine) hasStyle(node *html.Node) bool {
	return e.stylePtr(node) != &zeroResolvedStyle
}

// setSyntheticStyle records the used style of an engine-generated anonymous
// node (flex/multicol item wrappers). Synthetic styles live beside the
// immutable cascade map so every reader observes them through stylePtr.
func (e *engine) setSyntheticStyle(node *html.Node, style *ResolvedStyle) {
	if e.syntheticStyles == nil {
		e.syntheticStyles = make(map[*html.Node]*ResolvedStyle)
	}

	e.syntheticStyles[node] = style
}

// styleVal returns a by-value ResolvedStyle for APIs that still take values.
// Prefer field access on stylePtr to avoid the copy when possible.
func (e *engine) styleVal(node *html.Node) ResolvedStyle {
	return *e.stylePtr(node)
}

// HorizChrome returns unscaled horizontal padding plus border width.
func (s *ResolvedStyle) HorizChrome() float64 {
	if s == nil {
		return 0
	}

	return s.PaddingLeft + s.PaddingRight + s.BorderLeft.Width + s.BorderRight.Width
}

// horizontalChrome returns the scaled horizontal padding and border width for
// sizing helpers.
func (s *ResolvedStyle) horizontalChrome(eng *engine) float64 {
	return eng.scalePt(s.PaddingLeft) + eng.scalePt(s.PaddingRight) +
		eng.scalePt(s.BorderLeft.Width) + eng.scalePt(s.BorderRight.Width)
}

// verticalChrome returns the scaled vertical padding and border width for
// sizing helpers.
func (s *ResolvedStyle) verticalChrome(eng *engine) float64 {
	return eng.scalePt(s.PaddingTop) + eng.scalePt(s.PaddingBottom) +
		eng.scalePt(s.BorderTop.Width) + eng.scalePt(s.BorderBottom.Width)
}

// buildWithStyle builds node with an engine-local style override. The override
// remains live through the complete recursive build, so boxes created for node
// can safely retain its pointer while descendants continue to read their own
// resolved styles from e.styles.
func (e *engine) buildWithStyle(
	node *html.Node, override *ResolvedStyle, availW, posX, posY float64,
) *box {
	if override == nil {
		return e.build(node, availW, posX, posY)
	}

	e.styleOverrides = append(e.styleOverrides, styleOverride{node: node, style: override})
	defer e.popStyleOverride()

	return e.build(node, availW, posX, posY)
}

func (e *engine) popStyleOverride() {
	e.styleOverrides = e.styleOverrides[:len(e.styleOverrides)-1]
}

func flattenBoxes(boxNode *box, out *[]*box) {
	if boxNode == nil {
		return
	}

	*out = append(*out, boxNode)
	for _, child := range boxNode.children {
		flattenBoxes(child, out)
	}
}

// minOpCapacity floors the preallocated op display list.
const minOpCapacity = 64

func estimateOpCapacity(root *html.Node) int {
	if root == nil {
		return 0
	}

	nodes, cells := 0, 0

	root.Walk(func(node *html.Node) {
		nodes++

		if node.Type == html.ElementNode && (node.Name == "td" || node.Name == "th") {
			cells++
		}
	})

	// Collapsed table grids batch a row's border lines into one OpGridRun, so
	// the old 3/2 ops-per-node bound over-reserved by about two entries per
	// cell (the grid lines a cell used to contribute). Subtract that bound;
	// append growth still covers documents that emit more than the estimate.
	const gridLinesPerCell = 2

	capacity := nodes*three/two - gridLinesPerCell*cells
	if capacity < minOpCapacity {
		capacity = minOpCapacity
	}

	const maxCapacity = 1 << 20
	if capacity > maxCapacity {
		capacity = maxCapacity
	}

	return capacity
}

// box is one laid-out box.
type box struct {
	node *html.Node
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
	hasInk            bool // cell has non-whitespace ink (see nodeHasTableInk)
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
	firstBaseline  float64

	// rowSpacing is the used vertical border-spacing between rows of a table box.
	rowSpacing float64
	// table cells
	col, span int
	row       int // owning table row index, set once at placement
	rowSpan   int // vertical span (default 1) for <td rowspan>
	// rowBoxH is the height of the cell's starting row only. For rowspan>1,
	// h covers the full span (background/borders) while rowBoxH is what
	// rowsIntact uses so bottom-edge paint ops do not make the first row
	// look multi-page.
	rowBoxH    float64
	contentW   float64 // max-content border-box (preferred column contribution)
	contentMin float64 // min-content border-box (shrink floor)
	contentH   float64
	// rows[i] holds the cell boxes of table row i, in document order. The
	// row's op range is from rows[i][0].opStart to rows[i][len-1].opEnd.
	rows [][]*box
	// headerRows is the number of leading rows that came from <thead> /
	// table-header-group (for repeating headers across pages).
	headerRows int
	// sticky: print-scoped position:sticky (see sticky.go). Insets are scaled
	// points; cb* is filled at pagination time from the parent box.
	// stickyPort is the nearest overflow:auto|scroll|hidden|clip ancestor
	// (scrollport at offset 0); nil means page content box is the scrollport.
	stickyID                 int
	stickyTop, stickyRight   float64
	stickyBottom, stickyLeft float64
	stickyPort               *box
	cbX, cbY, cbW, cbH       float64
	// replaced image (nil when missing/failed); shared decode via resolveImage.
	img *imageRef
}

func (e *engine) build(node *html.Node, availW, posX, posY float64) *box {
	if e.checkContext() {
		return nil
	}

	if node.Type == html.TextNode {
		return nil
	}

	sty := e.styleVal(node)

	if sty.Display == cssDisplayNone {
		return nil
	}

	// Measure builds must not record floats in the live BFC (see
	// beginMeasureFloats). Pair with endMeasureFloats before returning.
	measure := e.noEmit
	if measure {
		e.beginMeasureFloats()
	}

	scope := e.pushZ(e.zIndexApplies(node, sty), e.stylePtr(node))
	// Ancestor transforms only (own transform does not change this box's CB).
	underXformCB := e.transformCBDepth > 0
	start := len(e.ops)
	// verticalWritingHeight reads the widest rotated run in this box's
	// subtree. Reset the accumulator for the subtree and merge it back into
	// the parent scope after the build so sibling content cannot leak in.
	previousRotatedRunW := e.maxRotatedRunW
	e.maxRotatedRunW = 0

	boxNode := e.buildDisplayBox(node, sty, availW, posX, posY, underXformCB)

	if boxNode != nil {
		boxNode.opStart, boxNode.opEnd = start, len(e.ops)-1
		e.finishBuiltBox(boxNode, sty, availW, underXformCB)
	}

	if e.maxRotatedRunW < previousRotatedRunW {
		e.maxRotatedRunW = previousRotatedRunW
	}

	e.popZ(scope, boxNode)

	if measure {
		e.endMeasureFloats()
	}

	return boxNode
}

// buildDisplayBox runs the display dispatch for build: replaced elements,
// out-of-flow positioning, then the in-flow formatting context. The
// transform containing-block depth is owned here so descendants built by the
// in-flow branch see this box exactly as build did before the extraction.
func (e *engine) buildDisplayBox(
	node *html.Node, sty ResolvedStyle, availW, posX, posY float64, underXformCB bool,
) *box {
	var boxNode *box
	// Out-of-flow positioning wraps the display type so fixed/absolute flex
	// and grid containers, and replaced elements, get their offsets applied.
	// Transformed ancestors establish a CB for fixed (treated as absolute).
	if isOutOfFlowPosition(sty.Position) {
		boxNode = e.buildOutOfFlowIfPositioned(node, sty, availW, posX, posY, underXformCB)
	}

	if boxNode == nil && !isOutOfFlowPosition(sty.Position) {
		boxNode = e.buildReplacedBox(node, sty, availW, posX, posY)
	}
	// Descendants of a transformed box see this as a containing block.
	if sty.HasTransform {
		e.transformCBDepth++
		defer func() { e.transformCBDepth-- }()
	}

	if boxNode == nil {
		boxNode = e.buildInFlowDisplay(node, sty, availW, posX, posY)
	}

	return boxNode
}

// finishBuiltBox applies position post-processing to a built box: relative
// offset, sticky tagging, and the viewport-fixed op stamp.
func (e *engine) finishBuiltBox(boxNode *box, sty ResolvedStyle, availW float64, underXformCB bool) {
	if sty.Position == positionRelative {
		e.applyRelativeOffset(boxNode, availW)
	}

	if sty.Position == positionSticky {
		e.tagSticky(boxNode)
	}

	if sty.Position == positionFixed && !underXformCB {
		// Only viewport-fixed when not under a transformed ancestor CB.
		e.markOpsFixed(boxNode.opStart, boxNode.opEnd)
	}
}

// buildOutOfFlowIfPositioned wraps fixed/absolute boxes in an out-of-flow
// formatting context (fixed under a transformed ancestor is absolute).
func (e *engine) buildOutOfFlowIfPositioned(
	node *html.Node, sty ResolvedStyle, availW, posX, posY float64, underXformCB bool,
) *box {
	if sty.Position == positionFixed {
		return e.buildOutOfFlow(node, sty, availW, posX, posY, !underXformCB)
	}

	if sty.Position == positionAbsolute {
		return e.buildOutOfFlow(node, sty, availW, posX, posY, false)
	}

	return nil
}

func isTableDisplay(d string) bool {
	switch d {
	case displayTable, displayTableRow, displayRowGroup, displayHeaderGroup,
		displayFooterGroup, displayTableCell, displayTableCaption:
		return true
	}

	return false
}

// useBlockForTableDisplay reports elements that set display:table only for
// shrink-to-fit (wiki figure thumbs) rather than real tabular structure.
func useBlockForTableDisplay(node *html.Node) bool {
	if node == nil || node.Type != html.ElementNode {
		return false
	}

	if node.Name == displayTable {
		return false
	}
	// Real tables nest tr/tbody/thead/tfoot/colgroup; figures nest a/img/figcaption.
	for _, c := range node.Children {
		if c.Type != html.ElementNode {
			continue
		}

		switch c.Name {
		case "tr", htmlTbody, htmlThead, htmlTfoot, htmlColgroup, "col", htmlCaption:
			return false
		}
	}

	return true
}

// buildBlock lays out a block-level box.
//
//nolint:cyclop // block layout owns ordered CSS flow phases
func (e *engine) buildBlock(node *html.Node, style ResolvedStyle, availW, posX, posY float64) *box {
	boxNode := &box{ //nolint:exhaustruct // intentional zero fields
		node: node, style: e.stylePtr(node), kind: boxKindBlock, x: posX, y: posY,
	}
	boxStyle := &style
	w, margL := resolveBlockWidth(e, node, boxStyle, availW)
	boxNode.w = w

	boxNode.x = posX + margL
	contentX, contentW := e.contentBox(boxNode.x, boxNode.w, boxStyle)

	// Content ops are recorded first so we know the box height; background
	// and borders are then inserted *before* those ops so paint order is
	// bg → borders → children (otherwise fills cover text).
	contentStart := len(e.ops)

	curY := e.scalePt(boxStyle.PaddingTop) + e.scalePt(borderLayoutWidth(boxStyle, boxStyle.BorderTop))
	enclose := e.pushBFCFloats(style, contentX, contentW)
	widget := node.Name == htmlMeter || node.Name == "progress"
	chkWidget := isInputCheckbox(node)
	children := blockFlowChildren(node, widget || chkWidget)

	if chkWidget {
		curY = applyCheckboxAutoSize(e, style, boxNode, curY)
	}

	previousCB, _ := e.setFlowCB(style)
	// The synthetic document box has an auto height, so setFlowCB drops the
	// viewport. The html element's containing block is that viewport.
	if node.Name == "#document" && e.flowCBHeight == nil {
		e.seedInitialContainingBlock()
	}

	curY = e.flowListItemChildren(node, boxNode, children, style, contentW, contentX, posY, curY)
	e.flowCBHeight = previousCB
	curY = e.autoSizedControlContentBottom(node, boxStyle, widget, curY)

	if enclose && e.bfcFloats != nil {
		curY = e.bfcFloats.extentCy(posY, curY)
	}

	e.popBFCFloats(enclose)

	if isVerticalWritingMode(style.WritingMode) && style.Height < 0 && style.HeightPercent < 0 {
		curY = e.verticalWritingHeight(curY, style)
	}

	// list marker (outside the principal box content — in the marker area)
	if node.Name == "li" && boxNode.firstBaseline > 0 {
		e.emitListMarker(node, style, contentX, boxNode.firstBaseline)
	}

	// Bottom padding and border are inside the border box (space above the
	// bottom border / letterhead rules - fixture-07/16). The shared resolver
	// adds them once for every formatting context and then applies
	// height/min-height/max-height.
	resolvedHeightStyle := withAspectRatioHeight(style, contentW, e)
	boxNode.height = e.applyHeightConstraintsWithCB(&resolvedHeightStyle,
		e.borderBoxBottom(resolvedHeightStyle, curY), e.containingBlockHeight())
	e.paintWidgetControl(node, style, boxNode, widget, chkWidget, posY)

	e.paintPositionedPseudo(node, style, boxNode, pseudoBefore)
	e.paintPositionedPseudo(node, style, boxNode, pseudoAfter)

	e.prependChrome(contentStart, boxNode, style, boxNode.x, posY, boxNode.w, boxNode.height)

	return boxNode
}

// nativeWidgetAutoContentBottom returns the content-flow endpoint for an
// auto-sized native value control whose border-box height is one scaled font
// size. Padding and the top border are already part of the flow coordinate;
// the caller adds bottom padding after this endpoint.
func (e *engine) nativeWidgetAutoContentBottom(style ResolvedStyle) float64 {
	targetHeight := e.scalePt(style.FontSize)
	topChrome := e.scalePt(style.BorderTop.Width + style.PaddingTop)
	contentHeight := targetHeight - topChrome - e.scalePt(style.PaddingBottom)

	if contentHeight < 0 {
		contentHeight = 0
	}

	return topChrome + contentHeight
}

// paintPositionedPseudo paints generated content whose used position takes it
// out of the host's normal inline flow. This covers block and flex-item hosts
// such as diagram cards; inline hosts continue through collectInlineSpan.
func (e *engine) paintPositionedPseudo( //nolint:cyclop
	node *html.Node, host ResolvedStyle, boxNode *box, pseudoElem string,
) {
	text := e.pseudoContent(node, pseudoElem)
	if text == "" || boxNode == nil {
		return
	}

	style := e.pseudoStyle(node, pseudoElem, host)
	if style.Position != positionAbsolute && style.Position != positionFixed {
		return
	}

	face := e.faceFor(style)
	size := style.FontSize * e.scale

	if face == nil || size <= 0 {
		return
	}

	contentX, contentW := e.contentBox(boxNode.x, boxNode.w, &host)
	pseudoX := contentX + e.scalePt(style.MarginLeft)

	if !style.LeftAuto {
		pseudoX = contentX + e.scalePt(style.Left)
	} else if !style.RightAuto {
		pseudoX = contentX + contentW - e.measureTextFace(text, style) - e.scalePt(style.Right)
	}

	staticAfter := pseudoElem == pseudoAfter && style.TopAuto && style.BottomAuto
	pseudoY := boxNode.y + e.scalePt(host.PaddingTop) + e.scalePt(host.BorderTop.Width) +
		e.scalePt(style.MarginTop)

	if staticAfter {
		// An absolutely positioned ::after without an inset uses the static
		// position after its block host, not the host's content origin. This is
		// the baseline position used by diagram connectors between stacked cards.
		pseudoY = boxNode.y + boxNode.height + e.scalePt(style.MarginTop)
	}

	if !style.TopAuto {
		pseudoY = boxNode.y + e.scalePt(style.Top)
	} else if !style.BottomAuto {
		pseudoY = boxNode.y + boxNode.height - e.scalePt(style.Bottom)
	}

	baseline := pseudoY + e.fontAscent(size)

	if staticAfter {
		baseline = pseudoY
	}

	scope := e.pushZ(*style, style)
	e.add(Op{ //nolint:exhaustruct // generated pseudo text has no DOM box
		Kind: OpText, X: pseudoX, Y: baseline, W: e.measureTextFace(text, style),
		H: style.LineHeight * e.scale, Text: text, Font: face, Size: size,
		InkDescent: e.fontDescentFace(face, size),
		R:          style.Color[0], G: style.Color[1], B: style.Color[2],
		Bold: style.FontWeight >= fontWeightBoldValue,
	})
	e.popZ(scope, nil)
}

func (e *engine) paintValueWidget(node *html.Node, style ResolvedStyle, leftX, topY, width, height float64) {
	minValue, maxValue := 0.0, 1.0
	if node.Name == htmlMeter {
		minValue = widgetNumber(node.Attribute("min"), 0)
		maxValue = widgetNumber(node.Attribute("max"), 1)
	}

	if maxValue <= minValue {
		return
	}

	value := widgetNumber(node.Attribute("value"), minValue)

	ratio := (value - minValue) / (maxValue - minValue)
	if ratio < 0 {
		ratio = 0
	} else if ratio > 1 {
		ratio = 1
	}

	contentX, contentW := e.contentBox(leftX, width, &style)
	contentY := topY + e.scalePt(style.BorderTop.Width) + e.scalePt(style.PaddingTop)

	contentH := height - e.scalePt(style.BorderTop.Width+style.BorderBottom.Width) -
		e.scalePt(style.PaddingTop+style.PaddingBottom)
	if contentW <= 0 || contentH <= 0 || ratio <= 0 {
		return
	}

	// Native progress/meter fill: CSS accent-color, then an authored
	// background, then the widget default. Custom properties participate
	// only after they resolve into those properties (e.g. accent-color:
	// var(--token)); inherited document tokens are not scanned here.
	color := widgetValueColor(node.Name, style)

	const indicatorRatio = 0.3

	indicatorH := e.scalePt(style.FontSize) * indicatorRatio
	if indicatorH <= 0 || indicatorH > contentH {
		indicatorH = contentH
	}

	indicatorY := contentY + (contentH-indicatorH)/two

	e.add(Op{ //nolint:exhaustruct // intentional zero fields
		Kind: OpFillRect, X: contentX, Y: indicatorY, W: contentW * ratio, H: indicatorH,
		R: color[0], G: color[1], B: color[2], Alpha: 1,
		Radius: usedBorderRadius(style, contentW*ratio, indicatorH),
	})
}

func widgetValueColor(tag string, style ResolvedStyle) [3]float64 {
	if style.AccentColorSet {
		return style.AccentColor
	}

	if tag == htmlMeter {
		return style.Color
	}

	if tag == htmlInput {
		return [3]float64{0, 0.46, 1}
	}

	return [3]float64{0, 0.5, 0}
}

func widgetNumber(raw string, fallback float64) float64 {
	if value, err := strconv.ParseFloat(raw, 64); err == nil {
		return value
	}

	return fallback
}

// closedDetailsChildren implements the print-time disclosure rule: a closed
// details element paints its summary but does not lay out the hidden payload.
func closedDetailsChildren(node *html.Node) []*html.Node {
	for _, child := range node.Children {
		if child.Type == html.ElementNode && child.Name == "summary" {
			return []*html.Node{child}
		}
	}

	return nil
}

// blockFlowChildren returns the children a block should flow: fallback text is
// dropped for native controls (meter, progress, checkbox, radio), and a closed
// details element collapses to its summary.
func blockFlowChildren(node *html.Node, nativeControl bool) []*html.Node {
	children := node.Children
	if nativeControl {
		children = nil // fallback text is replaced by the native-style control
	}

	if node.Name == "details" {
		_, open := node.Attrs[emphasisStyleOpen]
		if !open {
			children = closedDetailsChildren(node)
		}
	}

	return children
}

// applyHeightConstraints enforces the used/min/max-height constraints on the
// current content height (extracted so buildBlock stays readable).
// cbH is the containing-block height for % heights: <0 means indefinite (auto).
func (e *engine) applyHeightConstraints(style ResolvedStyle, curY float64) float64 {
	return e.applyHeightConstraintsWithCB(&style, curY, -1)
}

func (e *engine) clampBlockMaxHeight(style *ResolvedStyle, curY, cbH, vChrome float64) float64 {
	if style.MaxHeightPercent >= 0 && cbH >= 0 && cbH < 1e12 {
		maxH := cbH * style.MaxHeightPercent / oneHundred
		if style.BoxSizing != borderBox {
			maxH += vChrome
		}

		if curY > maxH {
			return maxH
		}

		return curY
	}

	if style.MaxHeight >= 0 {
		maxHeight := e.scalePt(style.MaxHeight)
		if style.BoxSizing != borderBox {
			maxHeight += vChrome
		}

		if curY > maxHeight {
			return maxHeight
		}
	}

	return curY
}

func (e *engine) calcMinHeight(style *ResolvedStyle, cbH, vChrome float64) float64 {
	if style.MinHeightPercent >= 0 && cbH >= 0 && cbH < 1e12 {
		minH := cbH * style.MinHeightPercent / oneHundred
		if style.BoxSizing != borderBox {
			minH += vChrome
		}

		if minH < 0 {
			return 0
		}

		return minH
	}

	minHeight := e.scalePt(style.MinHeight)
	if style.BoxSizing != borderBox {
		minHeight += vChrome
	}

	if minHeight < 0 {
		return 0
	}

	return minHeight
}

func (e *engine) clampBlockMinHeight(style *ResolvedStyle, curY, cbH, vChrome float64) float64 {
	minH := e.calcMinHeight(style, cbH, vChrome)
	if minH > 0 && curY < minH {
		return minH
	}

	return curY
}

// borderBoxBottom adds a box's auto bottom chrome (padding-bottom and
// border-bottom) to a content-flow bottom. Every formatting context calls it
// so an auto-height bordered box is the same height whether it is a block,
// flex container, multicol container, grid, table, or measured cell. The
// border-image device width is used when the border paints as an image.
func (e *engine) borderBoxBottom(style ResolvedStyle, contentBottom float64) float64 {
	boxStyle := &style
	contentBottom += e.scalePt(boxStyle.PaddingBottom)
	contentBottom += e.scalePt(borderLayoutWidth(boxStyle, boxStyle.BorderBottom))

	return contentBottom
}

// applyHeightConstraintsWithCB is the definite-CB form for min/max percent.
func (e *engine) applyHeightConstraintsWithCB(style *ResolvedStyle, curY float64, cbH float64) float64 {
	if h, ok := resolveUsedHeight(style, cbH, e); ok {
		if style.HeightPercent >= 0 {
			curY = h
		} else if curY < h {
			curY = h
		}
	}

	vChrome := 0.0
	if style.BoxSizing != borderBox {
		vChrome = style.verticalChrome(e)
	}

	curY = e.clampBlockMaxHeight(style, curY, cbH, vChrome)

	return e.clampBlockMinHeight(style, curY, cbH, vChrome)
}

// resolveBlockWidth computes a block's used border-box width and the scaled
// left margin. Horizontal auto margins center (or push) a definite-width box.
func resolveBlockWidth(eng *engine, node *html.Node, style *ResolvedStyle, availW float64) (float64, float64) {
	margR := eng.scalePt(style.MarginRight)
	margL := eng.scalePt(style.MarginLeft)
	// Default: fill remaining width after horizontal margins.
	width := availW - margL - margR
	if width < 0 {
		width = 0
	}

	definiteW, intrinsicW := resolveDefiniteWidth(eng, node, style, availW, &width)
	// content-box (default): specified width is the content width, so the
	// border box grows by horizontal padding + border. border-box: specified
	// width already is the border-box size.
	if definiteW && !intrinsicW && style.BoxSizing != borderBox {
		width += style.horizontalChrome(eng)
	}

	width = clampBlockMinMax(eng, style, availW, width)
	margL = resolveAutoMargins(style, definiteW, width, availW, margL, margR)

	return width, margL
}

// resolveAutoMargins centers (or pushes) a definite-width block via auto
// horizontal margins (CSS2.1 §10.3.3).
func resolveAutoMargins(style *ResolvedStyle, definiteW bool, width, availW, margL, margR float64) float64 {
	if definiteW && (style.MarginLeftAuto || style.MarginRightAuto) {
		free := availW - width
		if free < 0 {
			free = 0
		}

		switch {
		case style.MarginLeftAuto && style.MarginRightAuto:
			margL = free / two
		case style.MarginLeftAuto:
			margL = free - margR
			if margL < 0 {
				margL = 0
			}
		}
	}

	return margL
}

// clampBlockMinMax applies the min/max-width constraints to w.
func clampBlockMinMax(eng *engine, style *ResolvedStyle, availW, width float64) float64 {
	width = clampBlockMaxWidth(eng, style, availW, width)

	return clampBlockMinWidth(eng, style, availW, width)
}

func clampBlockMinWidth(eng *engine, style *ResolvedStyle, availW, width float64) float64 {
	hChrome := 0.0
	if style.BoxSizing != borderBox {
		hChrome = style.horizontalChrome(eng)
	}

	if style.MinWidthPercent >= 0 && availW > 0 && availW < 1e12 {
		minW := availW * style.MinWidthPercent / oneHundred

		if style.BoxSizing != borderBox {
			minW += hChrome
		}

		if width < minW {
			return minW
		}

		return width
	}

	if style.MinWidth > 0 {
		minW := eng.scalePt(style.MinWidth)
		if style.BoxSizing != borderBox {
			minW += hChrome
		}

		if width < minW {
			return minW
		}
	}

	return width
}

func clampBlockMaxWidth(eng *engine, style *ResolvedStyle, availW, width float64) float64 {
	hChrome := 0.0
	if style.BoxSizing != borderBox {
		hChrome = style.horizontalChrome(eng)
	}

	if style.MaxWidthPercent >= 0 && availW > 0 && availW < 1e12 {
		maxW := availW * style.MaxWidthPercent / oneHundred

		if style.BoxSizing != borderBox {
			maxW += hChrome
		}

		if width > maxW {
			return maxW
		}

		return width
	}

	if style.MaxWidth >= 0 {
		maxW := eng.scalePt(style.MaxWidth)
		if style.BoxSizing != borderBox {
			maxW += hChrome
		}

		if width > maxW {
			return maxW
		}
	}

	return width
}

// resolveUsedHeight returns a definite border-box height when the style has a
// usable height. HeightPercent requires a definite containing-block height
// (cbH >= 0); otherwise the percentage is treated as auto (cyclic honesty).
func resolveUsedHeight(sty *ResolvedStyle, cbH float64, engN *engine) (float64, bool) {
	if sty.HeightPercent >= 0 {
		if cbH < 0 {
			return 0, false
		}

		height := cbH * sty.HeightPercent / oneHundred
		if sty.BoxSizing != borderBox {
			height += sty.verticalChrome(engN)
		}

		return height, true
	}

	if sty.Height < 0 {
		return 0, false
	}

	height := engN.scalePt(sty.Height)
	if sty.BoxSizing != borderBox {
		height += sty.verticalChrome(engN)
	}

	return height, true
}

// buildOutOfFlow places absolute (viewportFixed=false) or fixed
// (viewportFixed=true) boxes. Fixed under a transformed ancestor is absolute
// (caller passes viewportFixed=false). Fixed ops are marked by build().
func (e *engine) buildOutOfFlow(node *html.Node, sty ResolvedStyle, availW, x, y float64, viewportFixed bool) *box {
	cbX, cbY, cbW := x, y, availW
	if viewportFixed {
		cbX, cbY = 0, 0

		cbW = e.opts.Width
		if cbW <= 0 {
			cbW = availW
		}
	}

	start := len(e.ops)

	sty = e.resolveOutOfFlowInsets(node, sty, cbW, viewportFixed)
	buildW := e.absoluteBuildWidth(node, sty, cbW)

	boxNode := e.buildInFlowDisplay(node, sty, buildW, cbX, cbY)
	if boxNode == nil {
		return nil
	}

	boxNode.opStart, boxNode.opEnd = start, len(e.ops)-1

	absX, absY := e.absPlacement(node, sty, boxNode, cbX, cbY, cbW, viewportFixed)

	dx, dy := absX-boxNode.x, absY-boxNode.y
	boxNode.x, boxNode.y = absX, absY
	e.shiftBoxOps(boxNode, dx, dy)

	return boxNode
}

// absoluteBuildWidth is the width available while building an abspos/fixed box.
// Specified width uses the containing block as the build ceiling. When left and
// right are both set, width fills the remaining space. Otherwise width is
// shrink-to-fit capped by the remaining CB space (CSS 2.1 §10.3.7).
func (e *engine) absoluteBuildWidth(node *html.Node, sty ResolvedStyle, cbW float64) float64 {
	if sty.Width >= 0 || sty.WidthPercent >= 0 {
		return cbW
	}

	if !sty.LeftAuto && !sty.RightAuto {
		buildW := cbW - e.scalePt(sty.Left+sty.Right)
		if buildW < 0 {
			return 0
		}

		return buildW
	}

	avail := cbW
	if !sty.LeftAuto {
		avail -= e.scalePt(sty.Left)
	}

	if !sty.RightAuto {
		avail -= e.scalePt(sty.Right)
	}

	if avail < 0 {
		avail = 0
	}

	return e.floatIntrinsicAvail(node, sty, avail)
}

// resolveAbsY places the out-of-flow box vertically: top wins, then bottom
// (fixed resolves against the viewport bottom; absolute uses the containing
// block's bottom when its deferred height is known).
//
//nolint:wsl // ordered absolute-positioning cases mirror CSS precedence
func (e *engine) resolveAbsY(sty ResolvedStyle, boxNode *box, cbY float64, viewportFixed bool, cbH float64) float64 {
	if !sty.TopAuto {
		return cbY + e.scalePt(sty.Top)
	}

	if sty.BottomAuto {
		return cbY
	}

	if viewportFixed {
		absY := e.opts.Height - boxNode.height - e.scalePt(sty.Bottom)
		if absY < 0 {
			return e.scalePt(sty.Bottom)
		}

		return absY
	}
	if cbH > 0 {
		return cbY + cbH - boxNode.height - e.scalePt(sty.Bottom)
	}

	return cbY + e.scalePt(sty.Bottom)
}

// buildInFlowDisplay builds flex/grid/multicol/table/block ignoring position.
// Single display dispatch shared with build() so abspos/fixed get the same
// formatting context (including table display:table-as-block heuristic).
//
//nolint:cyclop // buildInFlowDisplay keeps its decision branches together
func (e *engine) buildInFlowDisplay(nodeN *html.Node, sty ResolvedStyle, availW, posX, posY float64) *box {
	if replaced := e.buildReplacedBox(nodeN, sty, availW, posX, posY); replaced != nil {
		return replaced
	}

	if nodeN.Name == "math" {
		return e.buildMathBox(nodeN, sty, availW, posX, posY)
	}

	if sty.Display == displayFlex || sty.Display == displayInlineFlex {
		return e.buildFlex(nodeN, sty, availW, posX, posY)
	}

	if sty.Display == displayGrid || sty.Display == displayInlineGrid || sty.Display == displaySubgrid {
		return e.buildGrid(nodeN, sty, availW, posX, posY)
	}

	if isMulticol(sty) {
		return e.buildMulticol(nodeN, sty, availW, posX, posY)
	}

	if isTableDisplay(sty.Display) {
		// MediaWiki thumbs use figure{display:table;float:right} purely for
		// shrink-to-fit. Routing those through buildTable drops nested <img>
		// (no table-row/cell structure) and leaves empty floated boxes that
		// clear following paragraphs with huge gaps. Treat non-table hosts
		// without table-structure children as ordinary blocks.
		if useBlockForTableDisplay(nodeN) {
			return e.buildBlock(nodeN, sty, availW, posX, posY)
		}

		return e.buildTable(nodeN, sty, availW, posX, posY)
	}

	return e.buildBlock(nodeN, sty, availW, posX, posY)
}
