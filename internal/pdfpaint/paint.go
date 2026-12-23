package pdfpaint

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/errs"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

var errNilContext = errs.ErrNilContext

// Static validation errors for PaintOptions. Dynamic values are wrapped with
// %w at the return site so messages keep their detail.
var (
	errInvalidPaintPage   = errors.New("layout: paint page must be finite and greater than zero")
	errInvalidPaintMargin = errors.New("layout: paint margin")
	// errPageSnapMismatch rejects painting a multicol result at a content
	// height other than the one its columns snapped against.
	errPageSnapMismatch = errors.New("layout: paint content height does not match the layout page height")
)

// Page-break keyword constants shared by the pagination passes.
const (
	pageBreakAvoid  = "avoid"
	pageBreakAlways = "always"
)

// rowChromeCap bounds the initial row-chrome candidate slice; a snap touches
// one row's fills (a handful) regardless of display-list size.
const rowChromeCap = 4

// rowChromeBandTolerance is the widest band row chrome can sit in above a
// snapped op: candidate fills are at most 40pt tall and may reach 2pt past
// the op's top.
const rowChromeBandTolerance = 42

// splitSlackPerCrossing is the per-op headroom reserved for page-split
// fragments; a crossing rect yields at least two fragments.
const splitSlackPerCrossing = 2

// layoutCoordEpsilon is the coordinate tolerance for pagination shifts and
// same-band tests, matching nearLayout.
const layoutCoordEpsilon = 0.01

const percentScaleFactor = 100

// maxLatin1Rune gates fake-bold synthesis to Latin text; stroking CJK/Type0
// outlines creates horizontal streak artifacts.
const maxLatin1Rune = 0xFF

// fakeBoldStrokeRatio scales the synthesized bold stroke from the font size.
const fakeBoldStrokeRatio = 0.06

// pdfTextRenderFillStroke is the PDF text rendering mode for fill plus stroke.
const pdfTextRenderFillStroke = 2

// pdfTextRenderInvisible shows glyphs that paint nothing.
const pdfTextRenderInvisible = 3

// pdfTextRenderClip is the PDF text rendering mode that adds the glyph
// outlines to the clipping path without painting. fill-image gradients
// paint through it (text_fill_image.go).
const pdfTextRenderClip = 7

// PaintOptions describes the destination page geometry, in points.
type PaintOptions struct {
	PageWidth    float64
	PageHeight   float64
	MarginTop    float64
	MarginBottom float64
	MarginLeft   float64
	MarginRight  float64
	// First, when non-nil, is the page-0 margin box from @page :first.
	First *PageMargins `exhaustruct:"optional"`
	// Left / Right are @page :left / :right. LTR: page 1 is :right.
	Left  *PageMargins `exhaustruct:"optional"`
	Right *PageMargins `exhaustruct:"optional"`
	// Named maps lower-case @page ident margins. Size stays unnamed.
	Named map[string]PageMargins `exhaustruct:"optional"`
	// pageNames is filled at paint after pagination: page index -> page ident.
	pageNames []string `exhaustruct:"optional"`
	// colorAdjust carries the root element's resolved color-adjust family
	// state (color-scheme, forced-color-adjust, dynamic-range-limit) into the
	// shared draw* helpers. Unexported: PaintContext derives it from the
	// document root; the zero value is light / auto / no-limit.
	colorAdjust paintColorAdjust `exhaustruct:"optional"`
}

// Dark color-scheme defaults: canvas #121212, default text #e8e8e8.
const (
	darkSchemeCanvasChannel = 18.0 / 255.0
	darkSchemeTextChannel   = 232.0 / 255.0
)

// paintColorAdjust is the root element's color-adjust state as paint consumes
// it. color-scheme, forced-color-adjust, and dynamic-range-limit all inherit,
// so the root's used values are the document defaults. darkCanvas is set only
// when the used scheme is dark and the root declares no background color of
// its own.
type paintColorAdjust struct {
	scheme            string
	forcedColorAdjust string
	rangeLimit        string
	darkCanvas        bool
}

// rootColorAdjust resolves the paint-time color-adjust state once per Paint.
// Missing root style data means light / auto / no-limit, which paints exactly
// as the engine did before these properties existed.
func rootColorAdjust(res *Result) paintColorAdjust {
	style := rootElementStyle(res)
	if style == nil {
		return paintColorAdjust{} //nolint:exhaustruct // light/auto/no-limit defaults
	}

	scheme := usedColorScheme(style.ColorScheme)

	return paintColorAdjust{
		scheme:            scheme,
		forcedColorAdjust: style.ForcedColorAdjust,
		rangeLimit:        style.DynamicRangeLimit,
		darkCanvas:        scheme == colorSchemeDark && style.BGColor[3] == 0,
	}
}

// rootElementStyle returns the html element's style for a laid-out document,
// falling back to the outermost box for fragment results (body blocks) and
// hand-built Results. nil means no color-adjust data is available.
func rootElementStyle(res *Result) *ResolvedStyle {
	if res == nil {
		return nil
	}

	if htmlBox := findRootElementBox(res.root); htmlBox != nil {
		return htmlBox.style
	}

	if res.root != nil {
		return res.root.style
	}

	return nil
}

// findRootElementBox returns the box for the document's html element, if the
// tree has one. Parsed documents root at a #document box, so res.root.style is
// not the html style.
func findRootElementBox(boxNode *box) *box {
	if boxNode == nil {
		return nil
	}

	if boxNode.node != nil && boxNode.node.Name == htmlRootName {
		return boxNode
	}

	for _, child := range boxNode.children {
		if found := findRootElementBox(child); found != nil {
			return found
		}
	}

	return nil
}

// usedColorScheme picks the scheme a print render uses: the first listed
// light/dark token wins (so "light dark" is light, "dark light" is dark),
// "only light"/"only dark" force their token, and "normal" is light. Values
// are normalized by the apply arm.
func usedColorScheme(value string) string {
	for _, token := range strings.Fields(strings.ToLower(value)) {
		switch token {
		case colorSchemeDark:
			return colorSchemeDark
		case colorSchemeLight:
			return colorSchemeLight
		}
	}

	return colorSchemeLight
}

// paintColorSchemeCanvas fills the page with the dark canvas default when the
// root selected a dark scheme and declared no background color. Light schemes
// leave the PDF page white, which is already the default canvas. Tagged PDF
// treats the canvas as a background artifact like other chrome fills.
func paintColorSchemeCanvas(content *pdf.Content, page *pdf.Page, cfg paintColorAdjust, isUA bool) {
	if content == nil || page == nil || !cfg.darkCanvas {
		return
	}

	if isUA {
		content.BeginArtifact("Background")
	}

	content.SetFillColor(darkSchemeCanvasChannel, darkSchemeCanvasChannel, darkSchemeCanvasChannel)
	content.Rect(0, 0, page.Width(), page.Height())
	content.Fill()

	if isUA {
		content.EndArtifact()
	}
}

// paintTextColor resolves the fill color for a text op. Dark scheme replaces
// text still at the initial black, because that is how "no author color" and
// "explicit color: black" both reach paint: ResolvedStyle has no ColorSet flag
// to tell them apart (report: a ColorSet bool would make this exact). Author
// colors other than black pass through. Print has no forced-colors mode, so
// forced-color-adjust: none (keep author colors) opts out of this UA default
// and auto defers to it.
func paintTextColor(paintOp *Op, cfg paintColorAdjust) (float64, float64, float64) {
	if cfg.scheme != colorSchemeDark || cfg.forcedColorAdjust == forcedColorAdjustNone {
		return paintOp.R, paintOp.G, paintOp.B
	}

	if paintOp.R == 0 && paintOp.G == 0 && paintOp.B == 0 {
		return darkSchemeTextChannel, darkSchemeTextChannel, darkSchemeTextChannel
	}

	return paintOp.R, paintOp.G, paintOp.B
}

// sRGBRangeLimit clamps channels to the sRGB range when dynamic-range-limit
// asks for a limited output range. The PDF writer and the PNG/JPEG rasterizer
// both emit sRGB, so standard and constrained-high clamp; high and no-limit
// pass through (the writer cannot represent the extra range either way).
func sRGBRangeLimit(r, g, b float64, limit string) (float64, float64, float64) {
	if limit != dynamicRangeLimitStandard && limit != dynamicRangeLimitConstrainedHigh {
		return r, g, b
	}

	return clamp01(r), clamp01(g), clamp01(b)
}

// validate rejects page geometry that would otherwise be silently reset:
// non-positive page dimensions and negative margins. The content-height check
// (margins swallowing the page) is intentionally not an error: header/footer
// auto margins (Margin.Top <0) can legitimately produce a header taller than
// the page (see TestHTMLHeaderTallContentClipped) and the engine clips such
// headers while the body fallback (contentH = PageHeight) keeps conversion
// alive, matching wkhtmltopdf.
func (opts PaintOptions) validate() error {
	if !finitePositive(opts.PageWidth) || !finitePositive(opts.PageHeight) {
		return fmt.Errorf("%w, got %g x %g",
			errInvalidPaintPage, opts.PageWidth, opts.PageHeight)
	}

	for _, margin := range []struct {
		name  string
		value float64
	}{
		{name: "top", value: opts.MarginTop},
		{name: "bottom", value: opts.MarginBottom},
		{name: "left", value: opts.MarginLeft},
		{name: "right", value: opts.MarginRight},
	} {
		if !finiteNonNegative(margin.value) {
			return fmt.Errorf("%w %s must be finite and non-negative, got %g",
				errInvalidPaintMargin, margin.name, margin.value)
		}
	}

	return nil
}

// PageMargins is one page-box margin set in points.
type PageMargins struct {
	Top, Right, Bottom, Left float64
}

// Paint paginates the display list across pages and paints it into doc.
//
// Pagination is box-aware (phase 05): ops are placed on the page containing
// their top edge; rect-type ops that cross a page boundary are split at the
// boundary; text, images and links move wholly (text ops are already
// line-level). Page-break policies are honored: page-break-before/after:
// always, page-break-inside: avoid (best-effort, box must fit one page),
// aside callouts that overflow remaining Y are lifted to the next page, and
// table rows never split.
//
// After pagination Paint fills res.Pages (page → op indices) and res.Locations
// (element boxes in document order with their page and canvas rect).
func Paint(doc *pdf.Document, res *Result, opts PaintOptions) error {
	return PaintContext(context.Background(), doc, res, opts)
}

// PaintContext is the cancellation-aware form of Paint. The legacy Paint
// entrypoint remains a background-context adapter for package callers that do
// not have a request context.
//
//nolint:cyclop,funlen // paint initialization and pagination coordination
func PaintContext(ctx context.Context, doc *pdf.Document, res *Result, opts PaintOptions) error {
	if ctx == nil {
		return errNilContext
	}

	if err := opts.validate(); err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	if doc == nil || res == nil {
		return nil
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("layout: paint context: %w", err)
	}

	contentH := opts.PageHeight - opts.MarginTop - opts.MarginBottom
	if contentH <= 0 {
		contentH = opts.PageHeight
	}

	// The single validation point below runs after every pagination pass, so
	// the empty-document path and the pre-pagination state share this check
	// instead of each running a full op scan of their own.
	if !finitePositive(contentH) {
		return errInvalidContentHeight
	}

	if res.pageSnapHeight > 0 && math.Abs(contentH-res.pageSnapHeight) > layoutCoordEpsilon {
		return fmt.Errorf("%w: multicol snapped to %gpt, paint content height is %gpt",
			errPageSnapMismatch, res.pageSnapHeight, contentH)
	}

	// Resolve the root color-adjust family once; every page shares it.
	opts.colorAdjust = rootColorAdjust(res)

	if len(res.Ops) == 0 {
		page := doc.AddPage(opts.PageWidth, opts.PageHeight)
		paintColorSchemeCanvas(page.Content(), page, opts.colorAdjust, doc.IsUA())
		populateLocations(res, contentH, nil)

		return nil
	}

	liftFootnotes(res)
	applyNamedPageBreaks(res)

	if err := paginateOps(ctx, res, contentH); err != nil {
		return err
	}

	stretchPaginatedChrome(res)

	// Split rect ops at page boundaries first so sticky clamps the natural
	// fragment geometry that will actually be painted (fixture-31).
	splitChanged := splitCrossingRects(res, contentH)

	// Drop row shells left behind when text snapped to the next page
	// (fixture-31: empty white rows after Row 27 on page 1).
	orphanChanged := stripOrphanRowChrome(res, contentH)
	if splitChanged || orphanChanged {
		stretchPaginatedChrome(res)
	}

	// Close open tops on table continuations after rowspan/vertical splits.
	capTablePageBreaks(res, contentH)

	// Print-scoped sticky: clamp the natural fragment without fixed-style
	// continuation clones.
	if applyStickyPrint(res, contentH) {
		stretchPaginatedChrome(res)
	}

	// Fixed background layers become per-page tiles only now, after every
	// pagination shift has settled (background_fixed.go). Expansion
	// rewrites the slice, so the position:fixed index list is recollected.
	expandFixedBackgroundLayers(res, contentH)
	fixedIdx := fixedOpIndices(res)

	if err := validatePaintPageIndices(res.Ops, contentH); err != nil {
		return err
	}

	// Re-derive pages after splits and sticky (new ops / Y shifts).
	opPage := buildPagesAfterSplits(res, contentH, fixedIdx)

	populateLocations(res, contentH, opPage)

	// Structure elements are only assigned for PDF/UA documents; a non-UA
	// repaint clears them only when an earlier paint into a UA document left
	// some behind.
	if doc.IsUA() || res.hasStructElems {
		clearStructureElements(res.Ops)
		res.hasStructElems = false
	}

	if err := buildStructureTree(doc, res); err != nil {
		return err
	}

	opts.pageNames = namedPageNames(res, contentH)

	// Pagination shifts box/op Y; transform matrices were baked against the
	// pre-shift origins. Rebake so scale/rotate stay with their boxes on
	// continuation pages (fixture-62 #65 / #104-106 Effect cells).

	if err := paintPages(ctx, doc, res, opts, contentH, fixedIdx, hasBlendGroups(res.Ops)); err != nil {
		return err
	}

	// Every flow reader has run: pagination, splitting, sticky, locations,
	// page names, and paint. Drop the pagination-only indexes so headers and
	// icons are not retained through PDF finalization. A later paint or
	// pagination pass rebuilds them through ensureFlowIndex. Ops, Pages,
	// Locations, boxes, and root stay: conversion reads them after Paint for
	// page names, headings, and navigation.
	releaseFlowIndex(res)

	return nil
}

// fixedOpIndices collects the indices of viewport-fixed ops, which are
// stamped on every page at viewport-relative coords. The count pass returns
// nil for the common no-fixed-op document without reserving len(ops) slots.
func fixedOpIndices(res *Result) []int {
	count := 0

	for i := range res.Ops {
		if res.Ops[i].Fixed {
			count++
		}
	}

	if count == 0 {
		return nil
	}

	fixedIdx := make([]int, 0, count)

	for i := range res.Ops {
		if res.Ops[i].Fixed {
			fixedIdx = append(fixedIdx, i)
		}
	}

	return fixedIdx
}

// buildPagesAfterSplits re-derives page buckets from the final op Y
// positions after rect splits and sticky shifts added or moved ops. The
// forced fresh build reuses the scratch store; the buckets are then handed to
// res.Pages, so the scratch is cleared and a later rebuild allocates fresh
// rather than resetting arrays res.Pages still holds.
func buildPagesAfterSplits(res *Result, contentH float64, _ []int) []int {
	if res == nil {
		return nil
	}

	if !buildPageIndex(res.Ops, contentH, layoutEpsilon, &res.flowScratch) {
		res.Pages = nil

		return nil
	}

	res.Pages = make([][]int, len(res.flowScratch.pages))
	copy(res.Pages, res.flowScratch.pages)

	opPage := res.flowScratch.pageOf
	res.flowScratch.reset()

	return opPage
}

var (
	errInvalidContentHeight = errors.New("layout: invalid content height")
	errOutOfRangePageIndex  = errors.New("layout: operation has an out-of-range page index")
)

// validatePaintPageIndices rejects coordinates that cannot be represented by
// the bounded pagination index. Returning an error keeps an oversized page
// distinct from page zero or the final index bucket.
func validatePaintPageIndices(ops []Op, contentH float64) error {
	if contentH <= 0 || math.IsNaN(contentH) || math.IsInf(contentH, 0) {
		return fmt.Errorf("%w: %v", errInvalidContentHeight, contentH)
	}

	for idx := range ops {
		if ops[idx].Fixed {
			continue
		}

		if _, ok := checkedFlowPageOfY(ops[idx].Y, contentH); !ok {
			return fmt.Errorf("layout: operation %d %w", idx, errOutOfRangePageIndex)
		}
	}

	return nil
}

// contentSizeHint estimates initial Content buffer size from display list ops.
func contentSizeHint(ops []Op, pageIdxs, fixedIdxs []int) int {
	const (
		bytesPerTextOp  = 128
		bytesPerOtherOp = 64
		minCapacity     = 1024
	)

	estimate := (len(pageIdxs) + len(fixedIdxs)) * bytesPerOtherOp

	for _, idx := range pageIdxs {
		if idx >= 0 && idx < len(ops) && ops[idx].Kind == OpText {
			estimate += bytesPerTextOp
		}
	}

	if estimate < minCapacity {
		return minCapacity
	}

	return estimate
}

// paintPages paints every page: page content ops first, then the fixed layer
// with page-local coordinates. The font-name map and group bookkeeping are
// allocated once and reused across pages; a face registers on each content
// stream (page or group buffer) that actually paints with it.
//
//nolint:funlen // one pass per page; shared font and group bookkeeping cover content and fixed layers
func paintPages(
	ctx context.Context, doc *pdf.Document, res *Result, opts PaintOptions,
	contentH float64, fixedIdx []int, hasGroups bool,
) error {
	var paintErr error

	// fixedIdx is page-independent and never mutated between pages, so apply
	// the shared PaintOrder policy once instead of once per page.
	fixedOrder := fixedIdx
	order := buildStackOrder(res.Ops)
	sortPaintIndicesWith(order, res.Ops, fixedOrder)

	fontNames := map[*pdf.Font]string{}
	fontContent := map[string]*pdf.Content{}

	var child *pdf.Content

	var page *pdf.Page

	pageOrder := make([]int, 0, len(res.Pages))
	fills := canvasFills(res.Ops)
	isUA := doc != nil && doc.IsUA()

	for pageIdx, idxs := range res.Pages {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("layout: paint context: %w", err)
		}

		page = doc.AddPage(opts.PageWidth, opts.PageHeight)
		child = page.Content()
		child.Grow(contentSizeHint(res.Ops, idxs, fixedOrder))

		// Names are page-local: a cleared map makes the first use on each page
		// re-register the face on that page's content stream.
		clear(fontNames)

		// Canvas default paints before every op on the page.
		paintColorSchemeCanvas(child, page, opts.colorAdjust, isUA)
		paintCanvasFills(child, fills, opts.forPage(pageIdx), page, isUA)

		pageOrder = dropCanvasFills(res.Ops, append(pageOrder[:0], idxs...))
		sortPaintIndicesWith(order, res.Ops, pageOrder)

		var groups groupStack
		if hasGroups {
			groups = newGroupStack(page)
			groups.setGeom(pageIdx, contentH, opts.forPage(pageIdx).MarginLeft, opts.forPage(pageIdx).MarginTop, page.Height())
			groups.prepare(res.Ops, pageOrder, fixedOrder)
		}

		painter := pagePainter{
			child:       child,
			page:        page,
			pageN:       pageIdx,
			contentH:    contentH,
			pageH:       page.Height(),
			opts:        opts.forPage(pageIdx),
			fontNames:   fontNames,
			fontContent: fontContent,
			nextFont:    0,
			nextImg:     0,
			err:         paintErr,
			isUA:        isUA,
			hasGroups:   hasGroups,
			groups:      groups,
		}

		for _, idx := range pageOrder {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("layout: paint context: %w", err)
			}

			painter.paintOp(&res.Ops[idx])
		}
		// Fixed layer: page-local coords (pageIdx 0 math on every page).
		painter.pageN = 0

		for _, idx := range fixedOrder {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("layout: paint context: %w", err)
			}

			painter.paintOp(&res.Ops[idx])
		}

		paintErr = painter.err
	}

	return paintErr
}

type pagePainter struct {
	child    *pdf.Content
	page     *pdf.Page
	pageN    int
	contentH float64
	pageH    float64
	opts     PaintOptions
	// fontNames maps a face to its page-local resource name; fontContent
	// remembers which content stream each name was registered on so group
	// buffers get their own /Font entries. Both are reused across pages.
	fontNames   map[*pdf.Font]string
	fontContent map[string]*pdf.Content
	nextFont    int
	nextImg     int
	err         error
	isUA        bool
	hasGroups   bool
	groups      groupStack
}

// fontName returns the page-local resource name for face and registers it on
// target, the content stream that accepts this operation's paint (the page or
// the operation's own group buffer). Ungrouped documents do no bookkeeping
// beyond the pre-group font-name lookup.
func (p *pagePainter) fontName(face *pdf.Font, target *pdf.Content) string {
	if face == nil {
		return "F0"
	}

	name, ok := p.fontNames[face]
	if !ok {
		name = "F" + strconv.Itoa(p.nextFont)
		p.nextFont++
		p.fontNames[face] = name
		target.UseEmbeddedFont(name, face)

		if p.hasGroups {
			p.recordFontContent(name, target)
		}

		return name
	}

	if !p.hasGroups {
		return name
	}

	if p.fontContent[name] != target {
		target.UseEmbeddedFont(name, face)
		p.recordFontContent(name, target)
	}

	return name
}

// recordFontContent remembers which content stream a font name was registered
// on. The map is allocated on the first grouped font use only.
func (p *pagePainter) recordFontContent(name string, target *pdf.Content) {
	if p.fontContent == nil {
		p.fontContent = map[string]*pdf.Content{}
	}

	p.fontContent[name] = target
}

//nolint:cyclop // marked content and opacity/transform wrapping for ops
func (p *pagePainter) paintOp(paintOp *Op) {
	paintOp.bindEmptyExtra()

	if paintOp.Kind == opKindNoop || paintOp.GroupBoundary() != 0 {
		return
	}

	elem := paintOp.StructElem

	if paintOp.Kind == OpLinkURI {
		ref := drawLinkXform(p.page, paintOp, p.pageN, p.contentH, p.opts)
		if ref != 0 && elem != nil {
			elem.SetObjRef(ref, p.page)
		}

		return
	}

	if p.hasGroups {
		p.groups.enter(paintOp, p.child)
	}

	target := p.child

	if p.hasGroups {
		target = p.groups.target(paintOp, p.child)
	}

	needBlend := paintOp.BlendMode != "" && paintOp.BlendMode != blendNormal
	// Alpha always reaches the stream as constant alpha: pre-compositing
	// against white is wrong once an operation can sit over a non-white
	// backdrop (a colored parent or another group), and the raster adapter
	// keeps raw alpha as well. SetGroupOpacity gives every distinct value its
	// own ExtGState so many values on one stream stay independent.
	opacity := pdfPaintOpacity(paintOp, true)
	needGS := paintOp.XformSet || opacity < 1 || needBlend

	if needGS {
		target.Save()
	}

	if paintOp.XformSet {
		a, b, cc, d, e, f := pdfCTMFromCSS(paintOp.paintXform(), p.pageN, p.contentH, p.opts, p.page.Height())
		target.Transform(a, b, cc, d, e, f)
	}

	if opacity < 1 {
		target.SetGroupOpacity(opacity)
	}

	if needBlend {
		target.SetBlendMode(paintOp.BlendMode)
	}

	p.paintWrappedOp(paintOp, target)

	if needGS {
		target.Restore()
	}

	if p.hasGroups {
		if err := p.groups.leave(paintOp, p.child); err != nil && p.err == nil {
			p.err = err
		}
	}
}

// paintWrappedOp dispatches one op through the UA marked-content wrappers,
// or directly when tagging is off.
//
//nolint:cyclop // UA marked-content dispatch over op kinds, moved out of paintOp
func (p *pagePainter) paintWrappedOp(paintOp *Op, target *pdf.Content) {
	elem := paintOp.StructElem

	switch {
	case p.isUA && elem != nil && paintOp.Kind != OpFillRect && paintOp.Kind != OpStrokeRect && paintOp.Kind != OpLine:
		mcid := p.page.AllocMCID(elem)
		target.BeginMarkedContent(string(elem.Tag), mcid)
		p.drawPageOp(paintOp, target)
		target.EndMarkedContent()
	case p.isUA && paintOp.Kind == OpFillRect:
		target.BeginArtifact("Background")
		p.drawPageOp(paintOp, target)
		target.EndArtifact()
	case p.isUA && (paintOp.Kind == OpStrokeRect || paintOp.Kind == OpLine || paintOp.Kind == OpGridRun):
		target.BeginArtifact("Layout")
		p.drawPageOp(paintOp, target)
		target.EndArtifact()
	case p.isUA:
		target.BeginArtifact("Layout")
		p.drawPageOp(paintOp, target)
		target.EndArtifact()
	default:
		p.drawPageOp(paintOp, target)
	}
}

// hideInvisible switches target to invisible text for an op that asks for it
// and returns what undoes that.
func hideInvisible(paintOp *Op, target *pdf.Content) func() {
	if paintOp.opExtra == nil || !paintOp.invisible {
		return func() {}
	}

	target.Save()
	target.TextRenderMode(pdfTextRenderInvisible)

	return target.Restore
}

// drawPageOp dispatches one op to the shared fill/stroke/line/text/image
// drawing routines. target is the page content or the innermost group buffer.
func (p *pagePainter) drawPageOp(paintOp *Op, target *pdf.Content) {
	defer hideInvisible(paintOp, target)()

	switch paintOp.Kind {
	case OpFillRect:
		drawFill(target, paintOp, p.pageN, p.contentH, p.opts, p.pageH)
	case OpStrokeRect:
		drawStroke(target, paintOp, p.pageN, p.contentH, p.opts, p.pageH)
	case OpLine:
		drawLine(target, paintOp, p.pageN, p.contentH, p.opts, p.pageH)
	case OpGridRun:
		p.drawGridRun(paintOp, target)
	case OpText, OpBullet:
		p.drawTextOrMarker(paintOp, target)
	case OpImage:
		name := "I" + strconv.Itoa(p.nextImg)
		p.nextImg++

		err := drawImage(
			p.page, target, paintOp, p.pageN, p.contentH, p.opts, p.pageH, name,
		)
		if err != nil && p.err == nil {
			p.err = err
		}
	case OpLinkURI, OpUnknown, opKindNoop:
	}
}

// drawTextOrMarker draws a text run. A symbol list marker is drawn as a shape,
// with its glyph kept as invisible text so it still extracts and tags.
func (p *pagePainter) drawTextOrMarker(paintOp *Op, target *pdf.Content) {
	if shape, ok := markerShape(paintOp); ok {
		p.drawMarkerShape(&shape, target)
		target.Save()
		target.TextRenderMode(pdfTextRenderInvisible)

		defer target.Restore()
	}

	drawText(target, paintOp, p.pageN, p.contentH, p.opts, p.pageH, p.fontName(paintOp.Font, target))
}

// PaintStyle is the resolved per-op appearance that PDF and image adapters
// share: raw RGB plus source alpha, stroke min-width, and the Latin-only
// fake-bold gate (stroking CJK/Type0 outlines creates horizontal streaks).
type PaintStyle struct {
	FillR, FillG, FillB float64 // raw source RGB; alpha travels separately
	FillAlpha           float64 // source alpha, 1 when opaque or unset
	StrokeWidth         float64
	FakeBold            bool
}

// StyleOf resolves paint-semantics for op. Layout owns these decisions so
// convert HF and imageout adapters do not drift. Translucent fills keep their
// source RGB and alpha: the PDF painter emits constant alpha through an
// ExtGState, so a fill over a colored parent or inside a group composites
// correctly instead of being flattened against white. The raster adapter draws
// the same raw color with draw.Over (see imageout.paint).
func StyleOf(paintOp *Op) PaintStyle {
	if paintOp == nil {
		return PaintStyle{FillAlpha: 1, StrokeWidth: 1} //nolint:exhaustruct // intentional zero fields
	}

	pstyle := PaintStyle{ //nolint:exhaustruct // intentional zero fields
		FillR: paintOp.R, FillG: paintOp.G, FillB: paintOp.B, FillAlpha: 1,
		StrokeWidth: paintOp.Width,
	}
	if pstyle.StrokeWidth <= 0 {
		pstyle.StrokeWidth = 1
	}

	if paintOp.Alpha > 0 && paintOp.Alpha < 1 {
		pstyle.FillAlpha = paintOp.Alpha
	}

	pstyle.FakeBold = FakeBoldFor(paintOp)

	return pstyle
}

func pdfPaintOpacity(paintOp *Op, includeAlpha bool) float64 {
	opacity := 1.0
	if paintOp == nil {
		return opacity
	}

	paintOp.bindEmptyExtra()

	if paintOp.PaintOpacity > 0 && paintOp.PaintOpacity < 1 {
		opacity = paintOp.PaintOpacity
	}

	if includeAlpha && paintOp.Alpha > 0 && paintOp.Alpha < 1 {
		opacity *= paintOp.Alpha
	}

	return opacity
}

// FakeBoldFor reports whether CSS bold should be synthesized for op (Latin
// only; CJK stroking produces streak artifacts).
func FakeBoldFor(paintOp *Op) bool {
	noFakeBold := paintOp != nil && paintOp.opExtra != nil && paintOp.opExtra.NoFakeBold
	if paintOp == nil || noFakeBold || !paintOp.Bold ||
		(paintOp.Font != nil && paintOp.Font.Bold()) {
		return false
	}

	for _, r := range paintOp.Text {
		if r > maxLatin1Rune {
			return false
		}
	}

	return true
}

// BandOptions configures PaintBand (shared op→PDF dispatch for body and HF).
type BandOptions struct {
	OriginX, OriginY float64 // canvas origin on the page (y-down canvas → PDF via OriginY)
	// ContentH and Page geometry for canvasToPDF when using pageIdx 0 math.
	// When ContentH is 0, OriginY is treated as the PDF y of canvas y=0 top
	// edge and coordinates are mapped as PDF_y = OriginY - canvas_y.
	ContentH float64
	PageH    float64
	Margins  PaintOptions // MarginLeft/Top used when ContentH > 0
}

// PaintBand paints ops onto an existing page's content stream. Body and HF
// share one draw* table (radius, StrokeMask, RotateDeg, opacity, transforms,
// fake-bold). BandOptions only map the canvas origin (or full page margins
// when ContentH > 0). Pagination and fixed stamps are skipped; z-sorting uses
// PaintOrder. Link ops are left to the caller (annotations need document
// context). Returns the first image-embed error, if any.
func PaintBand(p *pdf.Page, c *pdf.Content, ops []Op, opts BandOptions) error {
	return PaintBandContext(context.Background(), p, c, ops, opts)
}

// PaintBandContext is the cancellation-aware form of PaintBand used for
// HTML headers and footers.
func PaintBandContext(ctx context.Context, page *pdf.Page, chld *pdf.Content, ops []Op, opts BandOptions) error {
	if ctx == nil {
		return errNilContext
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	if page == nil || chld == nil {
		return nil
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("layout: paint band context: %w", err)
	}

	fontNames := map[*pdf.Font]string{}

	var fontContent map[string]*pdf.Content

	nextFont := 0
	resName := func(target *pdf.Content, face *pdf.Font) string {
		if face == nil {
			return "F0"
		}

		name, ok := fontNames[face]
		if !ok {
			name = "B" + strconv.Itoa(nextFont)
			nextFont++
			fontNames[face] = name
		}

		if fontContent[name] != target {
			target.UseEmbeddedFont(name, face)

			// The band content needs no tracking: a repeated registration is
			// harmless, and skipping the write keeps ungrouped bands
			// allocation-free. Group buffers are recorded so a later return
			// to the band content re-registers the name there.
			if target != chld {
				if fontContent == nil {
					fontContent = map[string]*pdf.Content{}
				}

				fontContent[name] = target
			}
		}

		return name
	}

	return paintBandOps(ctx, page, chld, ops, opts, resName)
}

// bandPaintGeom maps BandOptions onto the shared canvasToPDF / draw* inputs.
// When ContentH is unset (HF origin-only bands), OriginX/OriginY become the
// margin and page-height so PDF_y = OriginY - canvas_y.
func bandPaintGeom(opts BandOptions, page *pdf.Page) (float64, float64, PaintOptions) {
	contentH := opts.ContentH
	if contentH > 0 {
		pageH := opts.PageH
		if pageH <= 0 && page != nil {
			pageH = page.Height()
		}

		return contentH, pageH, opts.Margins
	}

	margins := PaintOptions{ //nolint:exhaustruct // origin-only band mapping
		MarginLeft: opts.OriginX,
	}

	return 0, opts.OriginY, margins
}

// paintBandOps dispatches every op onto the band content stream in the same
// PaintOrder used by the paginated body and raster adapter. Element groups
// (mix-blend-mode / isolation) buffer their ops and composite once, exactly
// like the body page path. Link operations are still skipped here because
// annotations need document context and are wired by the caller in
// display-list order.
//
//nolint:cyclop // group buffering adds two branches to the band dispatch loop
func paintBandOps(
	ctx context.Context, page *pdf.Page, chld *pdf.Content, ops []Op, opts BandOptions,
	resName func(*pdf.Content, *pdf.Font) string,
) error {
	nextImg := 0
	contentH, pageH, margins := bandPaintGeom(opts, page)

	ordered := PaintOrder(ops)
	hasGroups := hasBlendGroups(ops)

	var groups groupStack

	if hasGroups {
		groups = newGroupStack(page)
		groups.setGeom(0, contentH, margins.MarginLeft, margins.MarginTop, pageH)
		groups.prepare(ops, ordered)
	}

	var firstErr error

	for _, idx := range ordered {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("layout: paint band context: %w", err)
		}

		paintOp := &ops[idx]
		if paintOp.Kind == OpLinkURI || paintOp.Kind == opKindNoop || paintOp.GroupBoundary() != 0 {
			continue
		}

		target := chld

		if hasGroups {
			groups.enter(paintOp, chld)
			target = groups.target(paintOp, chld)
		}

		paintBandOp(target, page, paintOp, contentH, pageH, margins, resName, &nextImg, &firstErr)

		if hasGroups {
			if err := groups.leave(paintOp, chld); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}

	return firstErr
}

// paintBandOp paints one band op: graphics-state save, transform, opacity,
// then the shared draw dispatch, and a final restore. chld is the operation's
// own target: the page content or its group buffer.
//
//nolint:cyclop,wsl // band op opacity, transform and artifact wrapping
func paintBandOp(
	chld *pdf.Content, page *pdf.Page, paintOp *Op, contentH, pageH float64,
	margins PaintOptions, resName func(*pdf.Content, *pdf.Font) string, nextImg *int, firstErr *error,
) {
	paintOp.bindEmptyExtra()

	needBlend := paintOp.BlendMode != "" && paintOp.BlendMode != blendNormal
	// Same constant-alpha policy as the body painter: SetGroupOpacity so
	// distinct values on one stream cannot overwrite each other's resource.
	opacity := pdfPaintOpacity(paintOp, true)
	needGS := paintOp.XformSet || opacity < 1 || needBlend
	if needGS {
		chld.Save()
	}

	if paintOp.XformSet {
		a, b, cc, d, e, f := pdfCTMFromCSS(paintOp.paintXform(), 0, contentH, margins, pageH)
		chld.Transform(a, b, cc, d, e, f)
	}

	if opacity < 1 {
		chld.SetGroupOpacity(opacity)
	}
	if needBlend {
		chld.SetBlendMode(paintOp.BlendMode)
	}

	isUA := page != nil && page.Doc() != nil && (page.Doc().Policy().IsPDFUA1() || page.Doc().Policy().IsPDFUA2())
	needArtifact := isUA && chld.MarkedDepth() == 0
	if needArtifact {
		chld.BeginArtifact("Pagination")
	}

	drawBandOp(chld, page, paintOp, contentH, pageH, margins, resName, nextImg, firstErr)

	if needArtifact {
		chld.EndArtifact()
	}

	if needGS {
		chld.Restore()
	}
}

// drawBandOp dispatches one band op through the same draw* routines as body Paint.
//
//nolint:cyclop // grid runs replay segments, adding one dispatch arm
func drawBandOp(
	chld *pdf.Content, page *pdf.Page, paintOp *Op, contentH, pageH float64,
	margins PaintOptions, resName func(*pdf.Content, *pdf.Font) string, nextImg *int, firstErr *error,
) {
	switch paintOp.Kind {
	case OpFillRect:
		drawFill(chld, paintOp, 0, contentH, margins, pageH)
	case OpStrokeRect:
		drawStroke(chld, paintOp, 0, contentH, margins, pageH)
	case OpLine:
		drawLine(chld, paintOp, 0, contentH, margins, pageH)
	case OpGridRun:
		for idx := range paintOp.Grid.Segs {
			line := paintOp.Grid.asLine(paintOp, idx)
			drawLine(chld, &line, 0, contentH, margins, pageH)
		}
	case OpText, OpBullet:
		drawText(chld, paintOp, 0, contentH, margins, pageH, resName(chld, paintOp.Font))
	case OpImage:
		name := "I" + strconv.Itoa(*nextImg)
		*nextImg++

		if err := drawImage(page, chld, paintOp, 0, contentH, margins, pageH, name); err != nil && *firstErr == nil {
			*firstErr = err
		}
	case OpLinkURI, OpUnknown, opKindNoop:
	}
}

//nolint:cyclop,nestif // location walk plus id census is one pass
func populateLocations(res *Result, contentH float64, opPage []int) {
	res.Locations = nil
	res.HasIDs = false

	if res.root == nil {
		return
	}

	// The flattened box list mirrors the preorder walk below, so the
	// element-location count is known in advance: one append, no growth.
	count := 0

	for _, b := range res.boxes {
		if b.node != nil {
			count++
		}
	}

	res.Locations = make([]ElementLocation, 0, count)

	var walk func(b *box)
	walk = func(boxNode *box) {
		if boxNode.node != nil {
			page := -1
			if boxNode.opStart <= boxNode.opEnd && boxNode.opStart < len(opPage) {
				page = opPage[boxNode.opStart]
			}

			if page < 0 {
				page = int(boxNode.y / contentH)
				if page < 0 {
					page = 0
				}
			}

			if !res.HasIDs && boxNode.node.Attribute("id") != "" {
				res.HasIDs = true
			}

			res.Locations = append(res.Locations, ElementLocation{
				Node: boxNode.node, Page: page, X: boxNode.x, Y: boxNode.y, W: boxNode.w, H: boxNode.height,
			})
		}

		for _, c := range boxNode.children {
			walk(c)
		}
	}
	walk(res.root)
}

// canvasToPDF converts a canvas point (y down, origin at content top-left of
// page 0) to PDF coordinates on the given page.
func canvasToPDF(opX, opY float64, pageIdx int, contentH float64, opts PaintOptions, pageH float64) (float64, float64) {
	x := opts.MarginLeft + opX
	y := pageH - opts.MarginTop - opY + float64(pageIdx)*contentH

	return x, y
}

//nolint:varnamelen,wsl // PDF path helpers use compact graphics-state names
func drawFill(c *pdf.Content, op *Op, pageIdx int, contentH float64, opts PaintOptions, pageH float64) {
	x, y := canvasToPDF(op.X, op.Y+op.H, pageIdx, contentH, opts, pageH)
	ps := StyleOf(op)
	fillR, fillG, fillB := sRGBRangeLimit(ps.FillR, ps.FillG, ps.FillB, opts.colorAdjust.rangeLimit)
	c.SetFillColor(fillR, fillG, fillB)
	if points, ok := op.PathPointsValue(); ok && len(points) >= 2 {
		drawShapedPath(c, op, points, pageIdx, contentH, opts, pageH, false)

		return
	}

	if op.Radius > 0 || opHasRoundedCorners(op) {
		rx, ry := OpRadiiXY(op)
		roundedRectPathCorners(c, x, y, op.W, op.H, rx, ry)
	} else {
		c.Rect(x, y, op.W, op.H)
	}
	c.Fill()
}

// drawShapedPath paints one baked corner-shape outline as a closed
// polygon path: fill for a background, stroke for a uniform border.
// Pagination fragments and overflow clipping truncate the op rect
// after the outline was baked at layout time, so when the outline now
// extends past the op rect the path is clipped to the rect first (the
// fragment band for a split stroke, the padding box for a clipped
// fill); an untruncated op paints with no clip at all, which keeps the
// round path byte-identical for every other op.
func drawShapedPath(
	pdfContent *pdf.Content, paintOp *Op, points []CornerShapePoint,
	pageIdx int, contentH float64, opts PaintOptions, pageH float64, stroke bool,
) {
	points = paintOp.movedPathPoints(points)

	clipped := shapedPathNeedsClip(paintOp, points)
	if clipped {
		rectX, rectY := canvasToPDF(paintOp.X, paintOp.Y+paintOp.H, pageIdx, contentH, opts, pageH)

		pdfContent.Save()
		pdfContent.Rect(rectX, rectY, paintOp.W, paintOp.H)
		pdfContent.Clip()
	}

	for idx, point := range points {
		pointX, pointY := canvasToPDF(point.X, point.Y, pageIdx, contentH, opts, pageH)
		if idx == 0 {
			pdfContent.MoveTo(pointX, pointY)
		} else {
			pdfContent.LineTo(pointX, pointY)
		}
	}

	// Close back to the first point so the closing edge (the top edge
	// segment from the last corner to the first) strokes too; fill
	// would close implicitly, stroke would not.
	firstX, firstY := canvasToPDF(points[0].X, points[0].Y, pageIdx, contentH, opts, pageH)
	pdfContent.LineTo(firstX, firstY)

	if stroke {
		pdfContent.Stroke()
	} else {
		pdfContent.Fill()
	}

	if clipped {
		pdfContent.Restore()
	}
}

// shapedPathNeedsClip reports whether the baked outline extends past
// the op rect by more than the layout epsilon, which happens only
// after a pagination split or overflow clip truncated the rect.
func shapedPathNeedsClip(paintOp *Op, points []CornerShapePoint) bool {
	if len(points) == 0 {
		return false
	}

	minX, minY := points[0].X, points[0].Y
	maxX, maxY := minX, minY

	for _, point := range points[1:] {
		minX = math.Min(minX, point.X)
		minY = math.Min(minY, point.Y)
		maxX = math.Max(maxX, point.X)
		maxY = math.Max(maxY, point.Y)
	}

	return minX < paintOp.X-layoutCoordEpsilon || minY < paintOp.Y-layoutCoordEpsilon ||
		maxX > paintOp.X+paintOp.W+layoutCoordEpsilon || maxY > paintOp.Y+paintOp.H+layoutCoordEpsilon
}

//nolint:varnamelen,wsl // PDF path helpers use compact graphics-state names
func drawMaskedStroke(c *pdf.Content, op *Op, x, y, width float64) {
	rx, ry := OpRadiiXY(op)
	if op.StrokeMask&StrokeMaskTop != 0 {
		roundedTopPath(c, x, y, op.W, op.H, width, rx, ry)
		c.Stroke()
	}
	if op.StrokeMask&StrokeMaskBottom != 0 {
		roundedBottomPath(c, x, y, op.W, width, rx, ry)
		c.Stroke()
	}
	if op.StrokeMask&StrokeMaskLeft != 0 {
		roundedLeftPath(c, x, y, op.H, width, rx, ry)
		c.Stroke()
	}
	if op.StrokeMask&StrokeMaskRight != 0 {
		roundedRightPath(c, x, y, op.W, op.H, width, rx, ry)
		c.Stroke()
	}
}

//nolint:varnamelen,wsl // PDF path helpers use compact graphics-state names
func drawStroke(c *pdf.Content, op *Op, pageIdx int, contentH float64, opts PaintOptions, pageH float64) {
	x, y := canvasToPDF(op.X, op.Y+op.H, pageIdx, contentH, opts, pageH)
	strokeR, strokeG, strokeB := sRGBRangeLimit(op.R, op.G, op.B, opts.colorAdjust.rangeLimit)
	c.SetStrokeColor(strokeR, strokeG, strokeB)
	width := op.Width
	if width <= 0 {
		width = 1
	}
	c.SetLineWidth(width)
	if points, ok := op.PathPointsValue(); ok && len(points) >= 2 {
		// Shaped uniform border. A pagination split stamps a
		// StrokeMask on later fragments; the baked outline clipped to
		// the fragment rect already paints only the open sides, so
		// the points branch wins over the masked round sides (which
		// carry no points and stay round for mixed borders).
		drawShapedPath(c, op, points, pageIdx, contentH, opts, pageH, true)

		return
	}

	if op.StrokeMask != 0 {
		// Partial / open multi-page frames: paint each selected side.
		drawMaskedStroke(c, op, x, y, width)

		return
	}
	if op.Radius > 0 || opHasRoundedCorners(op) {
		rx, ry := OpRadiiXY(op)
		roundedRectPathCorners(c, x, y, op.W, op.H, rx, ry)
	} else {
		c.Rect(x, y, op.W, op.H)
	}
	c.Stroke()
}

// roundedTopPath emits the top edge and its two corner arcs in PDF
// coordinates. It is an open path because the remaining edges may use a
// different CSS border style.
//
//nolint:varnamelen // PDF path builder uses conventional short receiver names
func roundedTopPath(
	c *pdf.Content,
	originX, originY, boxWidth, boxHeight, strokeWidth float64,
	rx, ry [4]float64,
) {
	const kappa = 0.5522847498

	strokeInset := strokeWidth / 2 //nolint:mnd // half the stroke width insets the centerline radius
	leftRX := math.Max(rx[0]-strokeInset, 0)
	leftRY := math.Max(ry[0]-strokeInset, 0)
	rightRX := math.Max(rx[1]-strokeInset, 0)
	rightRY := math.Max(ry[1]-strokeInset, 0)
	topY := originY + boxHeight - strokeInset
	leftX := originX
	rightX := originX + boxWidth

	if leftRX <= 0 || leftRY <= 0 {
		c.MoveTo(leftX, topY)
	} else {
		c.MoveTo(leftX, topY-leftRY)
		c.CurveTo(
			leftX, topY-leftRY+kappa*leftRY,
			leftX+leftRX-kappa*leftRX, topY,
			leftX+leftRX, topY,
		)
	}

	c.LineTo(rightX-rightRX, topY)

	if rightRX > 0 && rightRY > 0 {
		c.CurveTo(
			rightX-rightRX+kappa*rightRX, topY,
			rightX, topY-rightRY+kappa*rightRY,
			rightX, topY-rightRY,
		)
	} else {
		c.LineTo(rightX, topY)
	}
}

// roundedLeftPath emits the left edge and its two corner arcs in PDF
// coordinates. It is open because the remaining edges may use other paint.
//
//nolint:varnamelen // PDF path builder uses conventional geometry names
func roundedLeftPath(
	c *pdf.Content,
	originX, originY, boxHeight, strokeWidth float64,
	rx, ry [4]float64,
) {
	const kappa = 0.5522847498

	strokeInset := strokeWidth / 2 //nolint:mnd // half the stroke width insets the centerline radius
	leftX := originX + strokeInset
	topRX := math.Max(rx[0]-strokeInset, 0)
	topRY := math.Max(ry[0]-strokeInset, 0)
	bottomRX := math.Max(rx[3]-strokeInset, 0)
	bottomRY := math.Max(ry[3]-strokeInset, 0)
	topY := originY + boxHeight
	botY := originY

	if bottomRX > 0 && bottomRY > 0 {
		c.MoveTo(leftX+bottomRX, botY)
		c.CurveTo(
			leftX+bottomRX-kappa*bottomRX, botY,
			leftX, botY+bottomRY-kappa*bottomRY,
			leftX, botY+bottomRY,
		)
	} else {
		c.MoveTo(leftX, botY)
	}

	c.LineTo(leftX, topY-topRY)

	if topRX > 0 && topRY > 0 {
		c.CurveTo(
			leftX, topY-topRY+kappa*topRY,
			leftX+topRX-kappa*topRX, topY,
			leftX+topRX, topY,
		)
	} else {
		c.LineTo(leftX, topY)
	}
}

// roundedBottomPath emits the bottom edge and its two corner arcs (PDF coords).
//
//nolint:varnamelen // PDF path builder uses conventional short receiver names
func roundedBottomPath(
	c *pdf.Content,
	originX, originY, boxWidth, strokeWidth float64,
	rx, ry [4]float64,
) {
	const kappa = 0.5522847498

	strokeInset := strokeWidth / 2 //nolint:mnd // half the stroke width insets the centerline radius
	leftRX := math.Max(rx[3]-strokeInset, 0)
	leftRY := math.Max(ry[3]-strokeInset, 0)
	rightRX := math.Max(rx[2]-strokeInset, 0)
	rightRY := math.Max(ry[2]-strokeInset, 0)
	leftX := originX
	rightX := originX + boxWidth
	botY := originY + strokeInset

	if leftRX <= 0 || leftRY <= 0 {
		c.MoveTo(leftX, botY)
	} else {
		c.MoveTo(leftX, botY+leftRY)
		c.CurveTo(
			leftX, botY+leftRY-kappa*leftRY,
			leftX+leftRX-kappa*leftRX, botY,
			leftX+leftRX, botY,
		)
	}

	c.LineTo(rightX-rightRX, botY)

	if rightRX > 0 && rightRY > 0 {
		c.CurveTo(
			rightX-rightRX+kappa*rightRX, botY,
			rightX, botY+rightRY-kappa*rightRY,
			rightX, botY+rightRY,
		)
	} else {
		c.LineTo(rightX, botY)
	}
}

// roundedRightPath emits the right edge and its two corner arcs (PDF coords).
//
//nolint:varnamelen // PDF path builder uses conventional geometry names
func roundedRightPath(
	c *pdf.Content,
	originX, originY, boxWidth, boxHeight, strokeWidth float64,
	rx, ry [4]float64,
) {
	const kappa = 0.5522847498

	strokeInset := strokeWidth / 2 //nolint:mnd // half the stroke width insets the centerline radius
	rightX := originX + boxWidth - strokeInset
	topRX := math.Max(rx[1]-strokeInset, 0)
	topRY := math.Max(ry[1]-strokeInset, 0)
	bottomRX := math.Max(rx[2]-strokeInset, 0)
	bottomRY := math.Max(ry[2]-strokeInset, 0)
	topY := originY + boxHeight
	botY := originY

	if topRX > 0 && topRY > 0 {
		c.MoveTo(rightX-topRX, topY)
		c.CurveTo(
			rightX-topRX+kappa*topRX, topY,
			rightX, topY-topRY+kappa*topRY,
			rightX, topY-topRY,
		)
	} else {
		c.MoveTo(rightX, topY)
	}

	c.LineTo(rightX, botY+bottomRY)

	if bottomRX > 0 && bottomRY > 0 {
		c.CurveTo(
			rightX, botY+bottomRY-kappa*bottomRY,
			rightX-bottomRX+kappa*bottomRX, botY,
			rightX-bottomRX, botY,
		)
	} else {
		c.LineTo(rightX, botY)
	}
}

func opRadii(op *Op) [4]float64 {
	if op.RadiusTopLeft == 0 && op.RadiusTopRight == 0 && op.RadiusBottomRight == 0 && op.RadiusBottomLeft == 0 {
		return [4]float64{op.Radius, op.Radius, op.Radius, op.Radius}
	}

	return [4]float64{op.RadiusTopLeft, op.RadiusTopRight, op.RadiusBottomRight, op.RadiusBottomLeft}
}

func opHasRoundedCorners(op *Op) bool {
	for _, radius := range opRadii(op) {
		if radius > 0 {
			return true
		}
	}

	return false
}

// roundedRectPathCorners emits a PDF path for CSS order: top-left,
// top-right, bottom-right, bottom-left. PDF's origin is bottom-left here.
//
//nolint:varnamelen // PDF path helper mirrors the standard Bezier approximation
func roundedRectPathCorners(c *pdf.Content, originX, originY, width, height float64, rx, ry [4]float64) {
	const (
		kappa = 0.5522847498
		half  = 2.0
	)

	if !opRadiiPositive(rx) {
		c.Rect(originX, originY, width, height)

		return
	}

	clampEllipseRadii(rx[:], ry[:], width, height, half)

	topLeftX, topLeftY := rx[0], ry[0]
	topRightX, topRightY := rx[1], ry[1]
	bottomRightX, bottomRightY := rx[2], ry[2]
	bottomLeftX, bottomLeftY := rx[3], ry[3]
	c.MoveTo(originX+bottomLeftX, originY)
	c.LineTo(originX+width-bottomRightX, originY)
	c.CurveTo(
		originX+width-bottomRightX+kappa*bottomRightX, originY,
		originX+width, originY+bottomRightY-kappa*bottomRightY,
		originX+width, originY+bottomRightY,
	)
	c.LineTo(originX+width, originY+height-topRightY)
	c.CurveTo(
		originX+width, originY+height-topRightY+kappa*topRightY,
		originX+width-topRightX+kappa*topRightX, originY+height,
		originX+width-topRightX, originY+height,
	)
	c.LineTo(originX+topLeftX, originY+height)
	c.CurveTo(
		originX+topLeftX-kappa*topLeftX, originY+height,
		originX, originY+height-topLeftY+kappa*topLeftY,
		originX, originY+height-topLeftY,
	)
	c.LineTo(originX, originY+bottomLeftY)
	c.CurveTo(
		originX, originY+bottomLeftY-kappa*bottomLeftY,
		originX+bottomLeftX-kappa*bottomLeftX, originY,
		originX+bottomLeftX, originY,
	)
}

func clampEllipseRadii(radiusX, radiusY []float64, width, height, half float64) {
	for idx := range radiusX {
		if radiusX[idx] < 0 {
			radiusX[idx] = 0
		}

		if radiusY[idx] < 0 {
			radiusY[idx] = 0
		}

		if radiusX[idx] > width/half {
			radiusX[idx] = width / half
		}

		if radiusY[idx] > height/half {
			radiusY[idx] = height / half
		}

		if radiusX[idx] <= 0 {
			radiusY[idx] = 0
		} else if radiusY[idx] <= 0 {
			radiusY[idx] = radiusX[idx]
		}
	}
}

func opRadiiPositive(radii [4]float64) bool {
	for _, radius := range radii {
		if radius > 0 {
			return true
		}
	}

	return false
}

func drawLine(chld *pdf.Content, paintOp *Op, pageIdx int, contentH float64, opts PaintOptions, pageH float64) {
	lineX, lineY, lineW, lineH, width := paintOp.PaintLineGeometry()
	xEnd, yEnd := canvasToPDF(lineX, lineY, pageIdx, contentH, opts, pageH)
	xTwo, yTwo := canvasToPDF(lineX+lineW, lineY+lineH, pageIdx, contentH, opts, pageH)

	strokeR, strokeG, strokeB := sRGBRangeLimit(paintOp.R, paintOp.G, paintOp.B, opts.colorAdjust.rangeLimit)

	if lineW == 0 && lineH == 0 {
		// An inset dotted fragment collapses to its dot centre. A
		// single-point stroked path is renderer-dependent (MuPDF paints
		// nothing), so fill the square the square cap would have covered.
		chld.SetFillColor(strokeR, strokeG, strokeB)
		chld.Rect(xEnd-width/2, yEnd-width/2, width, width)
		chld.Fill()

		return
	}

	chld.SetStrokeColor(strokeR, strokeG, strokeB)
	chld.SetLineWidth(width)
	// Square caps project half the stroke past each endpoint so axis-aligned
	// border sides meet at outer corners (butt caps leave a width/2 notch).
	const pdfLineCapSquare = 2

	// Column and row rules end on their path, so they keep the butt cap.
	if paintOp.LineInset != LineInsetCaps {
		chld.SetLineCap(pdfLineCapSquare)
	}

	chld.MoveTo(xEnd, yEnd)
	chld.LineTo(xTwo, yTwo)
	chld.Stroke()
	chld.SetLineCap(0) // restore PDF default butt for later strokes
}

// drawText paints one text op, inside a PDF clip rectangle when the op was
// cut by an overflow edge (copyBlinklessTextClip).
func drawText(
	chld *pdf.Content, paintOp *Op, pageIdx int, contentH float64, opts PaintOptions, pageH float64, fontName string,
) {
	clipX, clipY, clipW, clipH, clipped := paintOp.textClip()
	if !clipped {
		drawFlatTextRun(chld, paintOp, pageIdx, contentH, opts, pageH, fontName)
		drawTextFillImage(chld, paintOp, pageIdx, contentH, opts, pageH, fontName)

		return
	}

	pdfX, pdfY := canvasToPDF(clipX, clipY+clipH, pageIdx, contentH, opts, pageH)

	chld.Save()
	chld.Rect(pdfX, pdfY, clipW, clipH)
	chld.Clip()
	drawFlatTextRun(chld, paintOp, pageIdx, contentH, opts, pageH, fontName)
	drawTextFillImage(chld, paintOp, pageIdx, contentH, opts, pageH, fontName)
	chld.Restore()
}

// drawFlatTextRun paints the run in its flat color. A gradient underlay or an
// outline with an alpha of its own replaces the op's constant alpha.
func drawFlatTextRun(
	chld *pdf.Content, paintOp *Op, pageIdx int, contentH float64, opts PaintOptions, pageH float64, fontName string,
) {
	fillAlpha, strokeAlpha, separate := textPaintAlphas(paintOp)
	if !separate {
		drawTextRun(chld, paintOp, pageIdx, contentH, opts, pageH, fontName, false)

		return
	}

	// PDF fills and strokes a glyph as one knockout group, so a translucent
	// outline would erase the fill under it instead of tinting it as CSS does.
	// Such a run is painted twice: the fill alone, then the outline over it.
	if _, _, ok := paintOp.TextStroke(); ok && strokeAlpha > 0 && strokeAlpha < 1 && fillAlpha > 0 {
		fillOnly, extra := *paintOp, *paintOp.opExtra
		extra.TextStrokeWidth = 0
		fillOnly.opExtra = &extra

		chld.Save()
		chld.SetPaintAlpha(fillAlpha, fillAlpha)
		drawTextRun(chld, &fillOnly, pageIdx, contentH, opts, pageH, fontName, false)
		chld.Restore()

		fillAlpha = 0
	}

	chld.Save()
	chld.SetPaintAlpha(fillAlpha, strokeAlpha)
	drawTextRun(chld, paintOp, pageIdx, contentH, opts, pageH, fontName, false)
	chld.Restore()
}

// drawTextFillImage paints a fill-image gradient through the glyphs of one
// text run (text_fill_image.go). The flat run color has already painted
// underneath as the fallback behind transparent stops. The glyphs are
// shown again in render mode 7, which adds their outlines to the clipping
// path without painting, and the gradient image fills that clip. A run
// with no gradient, or an image that fails to embed, keeps the flat paint.
func drawTextFillImage(
	chld *pdf.Content, paintOp *Op, pageIdx int, contentH float64, opts PaintOptions, pageH float64, fontName string,
) {
	fill, ok := paintOp.TextFillImageValue()
	if !ok || len(fill.Image) == 0 {
		return
	}

	rectX, rectY := canvasToPDF(paintOp.X+fill.X, paintOp.Y+fill.Y+fill.H, pageIdx, contentH, opts, pageH)
	name := fmt.Sprintf("TF%d", paintOp.ID)

	chld.Save()
	drawTextRun(chld, paintOp, pageIdx, contentH, opts, pageH, fontName, true)

	err := chld.AddPNGImageInterpolate(name, rectX, rectY, fill.W, fill.H, fill.Image, 0)

	chld.Restore()

	if err != nil {
		return
	}
}

func drawTextRun( //nolint:cyclop,funlen // drawTextRun keeps its ordered steps together
	chld *pdf.Content, paintOp *Op, pageIdx int, contentH float64, opts PaintOptions, pageH float64, fontName string,
	clipOnly bool,
) {
	paintOp.bindEmptyExtra()

	posX, posY := canvasToPDF(paintOp.X, paintOp.Y, pageIdx, contentH, opts, pageH)
	fillR, fillG, fillB := paintTextColor(paintOp, opts.colorAdjust)
	fillR, fillG, fillB = sRGBRangeLimit(fillR, fillG, fillB, opts.colorAdjust.rangeLimit)
	chld.SetFillColor(fillR, fillG, fillB)

	if fontName == "" {
		fontName = "F0"
	}

	chld.SetFont(fontName, paintOp.Size)
	chld.BeginText()

	skew := 0.0
	if paintOp.FakeOblique {
		skew = synthObliqueSkew
	}

	upright := paintOp.uprightText()

	switch {
	case upright:
		// Each glyph gets its own text matrix below.
	case paintOp.RotateDeg == 90 || paintOp.RotateDeg == -90:
		if paintOp.RotateDeg < 0 {
			chld.TextMatrix(0, -1, 1, 0, posX, posY)
		} else {
			chld.TextMatrix(0, 1, -1, 0, posX, posY)
		}
	case skew != 0:
		// Shear in PDF text space: x' = x + skew*y (italic lean).
		chld.TextMatrix(1, 0, skew, 1, posX, posY)
	default:
		chld.TextAt(posX, posY)
	}

	chld.SetCharSpacing(paintOp.LetterSpacing)

	wordSpacing := paintOp.textWordSpacing()
	if wordSpacing != 0 {
		chld.SetWordSpacing(wordSpacing)
	}

	fontWidth := paintOp.FontWidthPercent()
	scaled := fontWidth != percentScaleFactor

	if scaled {
		chld.SetHorizontalScaling(fontWidth)
	}
	// Fake bold only for Latin when CSS wants bold but the face is not bold.
	// Stroking CJK/Type0 outlines creates horizontal streak artifacts.
	// An authored -webkit-text-stroke (text_stroke.go) outranks fake bold:
	// its width and resolved color drive the same fill+stroke mode.
	fakeBold := FakeBoldFor(paintOp)
	strokeWidth, strokeColor, hasStroke := paintOp.TextStroke()

	if hasStroke {
		sr, sg, sb := sRGBRangeLimit(strokeColor[0], strokeColor[1], strokeColor[2], opts.colorAdjust.rangeLimit)
		chld.SetStrokeColor(sr, sg, sb)
		chld.SetLineWidth(strokeWidth)
		chld.TextRenderMode(pdfTextRenderFillStroke) // fill + stroke
	} else if fakeBold {
		chld.SetStrokeColor(fillR, fillG, fillB)
		chld.SetLineWidth(paintOp.Size * fakeBoldStrokeRatio)
		chld.TextRenderMode(pdfTextRenderFillStroke) // fill + stroke
	}

	if clipOnly {
		// Glyph outlines join the clipping path; nothing paints. The
		// caller fills the clip (drawTextFillImage).
		chld.TextRenderMode(pdfTextRenderClip)
	}

	text := transformInlineText(paintOp.Text, paintOp.TextTransform)
	if upright {
		showUprightText(chld, paintOp, text, pageIdx, contentH, opts, pageH, skew)
	} else if gap := paintOp.TextAutospaceGap(); gap > 0 {
		chld.TextShowLanguageFeaturesWithAutospace(text, paintOp.TextLanguage(), paintOp.FontFeatures(), gap)
	} else {
		chld.TextShowLanguageFeatures(text, paintOp.TextLanguage(), paintOp.FontFeatures())
	}

	// A clip-only run keeps mode 7 until ET: switching back inside the text
	// object drops the glyph clip, and the caller's Restore resets the mode.
	if (fakeBold || hasStroke) && !clipOnly {
		chld.TextRenderMode(0)
	}

	if wordSpacing != 0 {
		chld.SetWordSpacing(0)
	}

	chld.EndText()

	if scaled {
		chld.SetHorizontalScaling(percentScaleFactor)
	}
}

func drawImage(
	_ *pdf.Page, chld *pdf.Content, paintOp *Op, pageIdx int, contentH float64,
	opts PaintOptions, pageH float64, name string,
) error {
	paintOp.bindEmptyExtra()

	posX, posY := canvasToPDF(paintOp.X, paintOp.Y+paintOp.H, pageIdx, contentH, opts, pageH)

	if name == "" {
		name = "I0"
	}

	interpolate := uint8(0)

	switch paintOp.ImageRendering() {
	case imageRenderingQuality:
		interpolate = 2
	case imageRenderingSpeed:
		interpolate = 1
	}

	if paintOp.IsJPEG {
		if err := chld.AddJPEGImageInterpolate(
			name, posX, posY, paintOp.W, paintOp.H, paintOp.Image, interpolate,
		); err != nil {
			return fmt.Errorf("layout: embed jpeg %s: %w", name, err)
		}

		return nil
	}

	if err := chld.AddPNGImageInterpolate(name, posX, posY, paintOp.W, paintOp.H, paintOp.Image, interpolate); err != nil {
		return fmt.Errorf("layout: embed png %s: %w", name, err)
	}

	return nil
}

// drawLinkXform places a URI annotation. Annotations are page-space (not under
// content-stream CTM), so CSS transforms are applied to the canvas rect first.
func drawLinkXform(page *pdf.Page, paintOp *Op, pageIdx int, contentH float64, opts PaintOptions) pdf.ObjRef {
	paintOp.bindEmptyExtra()

	if len(paintOp.URI) > 0 && paintOp.URI[0] == '#' {
		return 0
	}

	x1Val, yMin, xMax, y1Val := paintOp.X, paintOp.Y, paintOp.X+paintOp.W, paintOp.Y+paintOp.H
	if paintOp.XformSet {
		x1Val, yMin, xMax, y1Val = linkXformBounds(paintOp)
	}

	llx, lly := canvasToPDF(x1Val, y1Val, pageIdx, contentH, opts, page.Height())
	urx, ury := canvasToPDF(xMax, yMin, pageIdx, contentH, opts, page.Height())

	if llx > urx {
		llx, urx = urx, llx
	}

	if lly > ury {
		lly, ury = ury, lly
	}

	return page.AddLinkURI([4]float64{llx, lly, urx, ury}, paintOp.URI)
}

// linkXformBounds returns the axis-aligned canvas bounds of the op rect after
// its CSS transform (annotation rectangles are page-space, not CTM-space).
func linkXformBounds(paintOp *Op) (float64, float64, float64, float64) {
	corners := [4][2]float64{
		{paintOp.X, paintOp.Y}, {paintOp.X + paintOp.W, paintOp.Y},
		{paintOp.X, paintOp.Y + paintOp.H}, {paintOp.X + paintOp.W, paintOp.Y + paintOp.H},
	}
	minX, minY := math.MaxFloat64, math.MaxFloat64
	maxX, maxY := -math.MaxFloat64, -math.MaxFloat64

	for _, pt := range corners {
		textX, typeY := paintOp.Xform.Apply(pt[0], pt[1])
		minX = math.Min(minX, textX)
		minY = math.Min(minY, typeY)
		maxX = math.Max(maxX, textX)
		maxY = math.Max(maxY, typeY)
	}

	return minX, minY, maxX, maxY
}
