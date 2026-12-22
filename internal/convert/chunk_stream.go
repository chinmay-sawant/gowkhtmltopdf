package convert

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"runtime"
	"sync"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/convert/prepare"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/load"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/outline"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
	layout "github.com/chinmay-sawant/gowkhtmltopdf/internal/pdfpaint"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

const (
	// chunkMaxWorkers balances parallel throughput against live heap RSS and
	// Blinkless shared-cache contention (more workers add arenas and lock wait).
	chunkMaxWorkers    = 4
	chunkSectionsBatch = 1
	pendingWindowMul   = 2
)

type chunkJob struct {
	index int
	start int
	end   int
}

type chunkOutput struct {
	index      int
	subDoc     *pdf.Document
	headings   []*outline.Heading
	navigation bodyNavigation
	pageNames  []string
	overflow   bool
	err        error
}

type chunkWorkerScratch struct {
	collector *layout.BlinklessCollector
	bridge    *layout.BlinklessBridgeScratch
	htmlBuf   bytes.Buffer
	flateComp *pdf.FlateCompressor
}

type chunkStreamConfig struct {
	scanned        scannedChunkDoc
	res            *load.Resource
	state          *objectState
	objectRender   objectRenderContext
	resources      prepare.ResourceContext
	fetchCache     *blinklessFetchCache
	media          string
	layoutOpts     layout.Options
	paintOpts      layout.PaintOptions
	policy         pdf.WriterPolicy
	useCompression bool
	grayscale      bool
	sharedImages   *pdf.SharedImageCache
	checkShrink    bool
	fontPaths      []string
	globalWeb      settings.Web
	objWeb         settings.Web
	log            io.Writer
}

// tryRenderObjectChunked streams a multi-section document through a bounded
// parallel worker pool when every section boundary has a verified hard page
// break and no cross-chunk CSS dependencies exist. Only a small window of
// chunks lives in memory at once, and pages are flate-compressed on workers
// before merging into the target PDF Document.
//
// When any precondition fails (or a later chunk overflows beyond chunk 0's
// smart-shrink zoom), it returns (nil, false, nil) so renderObject falls back
// transparently to the single-document path.
//
//nolint:cyclop,funlen // coordinates probe, bounded worker pool, and ordered merge
func (run *runContext) tryRenderObjectChunked(
	ctx context.Context,
	obj *settings.PdfObject,
	idx int,
	res *load.Resource,
	geom hfGeom,
	media string,
) (*objectState, bool, error) {
	if run.doc.IsUA() {
		return nil, false, nil
	}

	scanned, ok := scanChunkableDocument(res.Body)
	if !ok || !verifyChunkSafety(scanned) {
		return nil, false, nil
	}

	resources := prepare.NewResourceContext(run.loader, res.Base, obj.Load)
	fetchCache := &blinklessFetchCache{} //nolint:exhaustruct // cache fills on demand

	resolvedGeom, docTitle, probeOK := run.probeChunkShell(ctx, obj, res, scanned, geom, media, resources, fetchCache)
	if !probeOK {
		return nil, false, nil
	}

	geom = resolvedGeom

	state, objectRender, err := run.buildChunkObjectState(
		ctx, obj, idx, res, geom, media, resources, fetchCache, docTitle,
	)
	if err != nil {
		return nil, false, err
	}

	// Stage into a fresh document when pages already exist so a smart-shrink
	// overflow rollback never mutates prior objects in run.doc.
	targetDoc := run.doc
	staged := false

	if run.doc.PageCount() > 0 {
		stageDoc, stageErr := pdf.NewDocumentWithPolicy(run.doc.Policy())
		if stageErr != nil {
			return nil, false, nil //nolint:nilerr // fail closed to whole-document path
		}

		targetDoc = stageDoc
		staged = true
	}

	before := run.doc.PageCount()
	hasHF := headerHasContent(state.header) || headerHasContent(state.footer)
	canPrecompress := run.req.Global.UseCompression && !hasHF && run.req.Global.Copies <= 1

	overflow, err := run.executeChunkStream(
		ctx, targetDoc, scanned, res, state, objectRender,
		resources, fetchCache, media, canPrecompress,
	)
	if err != nil {
		return nil, true, fmt.Errorf("object %d (%s): %w", idx+1, obj.Page, err)
	}

	if overflow {
		if !staged {
			freshDoc, freshErr := pdf.NewDocumentWithPolicy(run.doc.Policy())
			if freshErr == nil {
				run.doc = freshDoc
			}
		}

		return nil, false, nil
	}

	if staged {
		if importErr := run.doc.ImportSubDocument(targetDoc); importErr != nil {
			return nil, true, fmt.Errorf("object %d (%s): import staged pages: %w", idx+1, obj.Page, importErr)
		}
	}

	state.pages = run.doc.PageCount() - before
	state.offset = before

	return state, true, nil
}

func (run *runContext) probeChunkShell(
	ctx context.Context,
	obj *settings.PdfObject,
	res *load.Resource,
	scanned scannedChunkDoc,
	geom hfGeom,
	media string,
	resources prepare.ResourceContext,
	fetchCache *blinklessFetchCache,
) (hfGeom, string, bool) {
	var probeBuf bytes.Buffer

	probeHTML := buildChunkHTML(&probeBuf, scanned, res.Body, 0, 0)

	probeDoc, err := blinkhtml.Parse(probeHTML)
	if err != nil {
		return geom, "", false
	}

	probeInput := blinklessBodyInput{ //nolint:exhaustruct // shell probe only needs HTML and CSS options
		doc:        probeDoc,
		rawHTML:    probeHTML,
		baseURL:    res.Base,
		resources:  resources,
		fetchCache: fetchCache,
		fontPaths:  run.req.Global.FontPaths,
		media:      media,
		globalWeb:  run.req.Global.Web,
		objWeb:     obj.Web,
		log:        run.log,
	}

	initOpts := layout.Options{ //nolint:exhaustruct // viewport dimensions only
		Width:  geom.contentW,
		Height: geom.contentH,
	}
	initW, initH := blinklessViewportPx(initOpts)
	initCSSOpts := blinklessCSSOptions(
		probeInput, initOpts, initW, initH,
		buildConvertBlinkExtraSheets(probeInput),
	)
	initCSSOpts.PageBoxViewport = func(inline []blinkcss.PageRule) (float64, float64) {
		resolved := applyCSSPageRules(geom, inline)

		return resolved.contentW, resolved.contentH
	}

	if styledProbe, cssErr := blinkcss.Apply(ctx, probeDoc, initCSSOpts); cssErr == nil && styledProbe != nil {
		geom = applyCSSPageRules(geom, styledProbe.PageRules())
	}

	// If @page produced conditional overrides, fall back to whole-document path.
	if geom.first != nil || geom.left != nil || geom.right != nil || len(geom.named) > 0 {
		return geom, "", false
	}

	return geom, outline.CollapseWS(probeDoc.Title()), true
}

//nolint:funlen // mirrors renderObject's objectState and objectRenderContext construction
func (run *runContext) buildChunkObjectState(
	ctx context.Context,
	obj *settings.PdfObject,
	idx int,
	res *load.Resource,
	geom hfGeom,
	media string,
	resources prepare.ResourceContext,
	fetchCache *blinklessFetchCache,
	docTitle string,
) (*objectState, objectRenderContext, error) {
	imagesEnabled := settings.ResolveImages(run.req.Global.Web, nil, obj)
	imagesFn := func(src string) ([]byte, error) {
		if !imagesEnabled {
			return nil, errImagesDisabled
		}

		if cached, hit := fetchCache.get(src); hit {
			return cached, nil
		}

		fetched, fetchErr := resources.Fetch(ctx, src)
		if fetchErr != nil {
			return nil, fmt.Errorf("fetch image resource %q: %w", src, fetchErr)
		}

		fetchCache.put(src, fetched.Body)

		return fetched.Body, nil
	}

	printUL := run.req.Global.Web.PrintLinkUnderline || obj.Web.PrintLinkUnderline
	header, footer := applyPageMarginBoxes(
		obj.HeaderFor(run.req.Global), obj.FooterFor(run.req.Global), geom.pageBoxes,
	)
	state := &objectState{ //nolint:exhaustruct // intentional zero-value fields
		obj:           obj,
		idx:           idx,
		header:        header,
		footer:        footer,
		repl:          mergedReplaces(obj, run.req.Global),
		base:          res.Base,
		lp:            obj.Load,
		registry:      run.registry,
		resources:     resources,
		imagesEnabled: imagesEnabled,
		media:         media,
		geom:          geom,
		imagesFn:      imagesFn,
		doctitle:      docTitle,
	}

	reg, err := effectiveMargins(ctx, run.loader, run.font, run.req.Global, state, run.log)
	if err != nil {
		return nil, objectRenderContext{}, fmt.Errorf("object %d (%s): %w", idx+1, obj.Page, err)
	}

	state.registry = reg

	objectRender := objectRenderContext{
		global:             run.req.Global,
		obj:                obj,
		font:               run.font,
		registry:           reg,
		zoom:               obj.Load.ZoomFactor,
		imagesFn:           imagesFn,
		printLinkUnderline: printUL,
	}

	return state, objectRender, nil
}

//nolint:funlen // coordinates lead chunk probe, bounded workers, and ordered merge
func (run *runContext) executeChunkStream(
	ctx context.Context,
	targetDoc *pdf.Document,
	scanned scannedChunkDoc,
	res *load.Resource,
	state *objectState,
	objectRender objectRenderContext,
	resources prepare.ResourceContext,
	fetchCache *blinklessFetchCache,
	media string,
	canPrecompress bool,
) (bool, error) {
	numSections := len(scanned.sections)
	chunkCount := (numSections + chunkSectionsBatch - 1) / chunkSectionsBatch
	cfg := chunkStreamConfig{ //nolint:exhaustruct // layoutOpts and checkShrink filled after lead chunk
		scanned:        scanned,
		res:            res,
		state:          state,
		objectRender:   objectRender,
		resources:      resources,
		fetchCache:     fetchCache,
		media:          media,
		paintOpts:      paintOptions(state.geom),
		policy:         targetDoc.Policy(),
		useCompression: run.req.Global.UseCompression,
		grayscale:      run.req.Global.Grayscale,
		sharedImages:   pdf.NewSharedImageCache(),
		fontPaths:      run.req.Global.FontPaths,
		globalWeb:      run.req.Global.Web,
		objWeb:         state.obj.Web,
		// Workers log fetch and font warnings concurrently.
		log: newLockedWriter(run.log),
	}

	leadScratch := newChunkWorkerScratch(canPrecompress)
	defer leadScratch.release()

	chunk0End := min(chunkSectionsBatch, numSections)

	chunk0, resolvedRender, err := run.renderLeadChunk(
		ctx, chunkJob{index: 0, start: 0, end: chunk0End}, &cfg, leadScratch,
	)
	if err != nil {
		return false, err
	}

	pageOffset := 0

	if importErr := targetDoc.ImportSubDocument(chunk0.subDoc); importErr != nil {
		return false, fmt.Errorf("import lead chunk: %w", importErr)
	}

	mergeChunkMetadata(state, chunk0, pageOffset)
	pageOffset += chunk0.subDoc.PageCount()

	remaining := chunkCount - 1
	if remaining <= 0 {
		return false, nil
	}

	cfg.objectRender = resolvedRender
	cfg.layoutOpts = state.bodyLayoutOpts(resolvedRender)
	cfg.checkShrink = resolvedRender.global.SmartShrinking && resolvedRender.zoom == objectRender.zoom

	return runChunkWorkerPool(ctx, targetDoc, &cfg, chunkCount, numSections, pageOffset, canPrecompress)
}

func runChunkWorkerPool(
	ctx context.Context,
	targetDoc *pdf.Document,
	cfg *chunkStreamConfig,
	chunkCount, numSections, pageOffset int,
	canPrecompress bool,
) (bool, error) {
	workers := min(runtime.GOMAXPROCS(0), chunkMaxWorkers)
	workers = min(workers, chunkCount-1)

	if workers < 1 {
		workers = 1
	}

	chunkCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan chunkJob, workers)
	results := make(chan chunkOutput, workers)

	var waitGroup sync.WaitGroup

	for range workers {
		waitGroup.Add(1)

		go func() {
			defer waitGroup.Done()

			scratch := newChunkWorkerScratch(canPrecompress)
			defer scratch.release()

			for job := range jobs {
				if chunkCtx.Err() != nil {
					return
				}

				out := renderOneChunk(chunkCtx, job, cfg, scratch)

				select {
				case results <- out:
				case <-chunkCtx.Done():
					return
				}
			}
		}()
	}

	go feedChunkJobs(chunkCtx, jobs, chunkCount, numSections)

	go func() {
		waitGroup.Wait()
		close(results)
	}()

	return drainChunkResults(results, cancel, targetDoc, cfg.state, workers, pageOffset)
}

func feedChunkJobs(ctx context.Context, jobs chan<- chunkJob, chunkCount, numSections int) {
	defer close(jobs)

	for cIdx := 1; cIdx < chunkCount; cIdx++ {
		start := cIdx * chunkSectionsBatch
		end := min(start+chunkSectionsBatch, numSections)

		select {
		case jobs <- chunkJob{index: cIdx, start: start, end: end}:
		case <-ctx.Done():
			return
		}
	}
}

//nolint:cyclop,funlen // ordered reorder buffer with overflow/error cancellation
func drainChunkResults(
	results <-chan chunkOutput,
	cancel context.CancelFunc,
	targetDoc *pdf.Document,
	state *objectState,
	workers, pageOffset int,
) (bool, error) {
	pending := make(map[int]chunkOutput, workers*pendingWindowMul)
	nextIdx := 1

	var (
		firstErr error
		overflow bool
	)

	for out := range results {
		if out.overflow {
			overflow = true

			cancel()

			continue
		}

		if out.err != nil {
			if !overflow && firstErr == nil {
				firstErr = out.err

				cancel()
			}

			continue
		}

		if firstErr != nil || overflow {
			continue
		}

		pending[out.index] = out

		for {
			ready, ok := pending[nextIdx]
			if !ok {
				break
			}

			delete(pending, nextIdx)

			chunkPages := ready.subDoc.PageCount()

			if importErr := targetDoc.ImportSubDocument(ready.subDoc); importErr != nil {
				firstErr = fmt.Errorf("import chunk %d: %w", ready.index, importErr)

				cancel()

				break
			}

			mergeChunkMetadata(state, ready, pageOffset)
			pageOffset += chunkPages
			nextIdx++
		}
	}

	if overflow {
		return true, nil
	}

	if firstErr != nil {
		return false, firstErr
	}

	return false, nil
}

func newChunkWorkerScratch(canPrecompress bool) *chunkWorkerScratch {
	scratch := &chunkWorkerScratch{ //nolint:exhaustruct // htmlBuf starts empty; flateComp optional
		collector: layout.NewBlinklessCollector(),
		bridge:    &layout.BlinklessBridgeScratch{},
	}
	if canPrecompress {
		scratch.flateComp = pdf.AcquireFlateCompressor()
	}

	return scratch
}

func (s *chunkWorkerScratch) release() {
	if s != nil && s.flateComp != nil {
		s.flateComp.Release()
		s.flateComp = nil
	}
}

// renderLeadChunk lays out chunk 0, resolves smart-shrink zoom if chunk 0
// overflows horizontally (re-laying out chunk 0 once at that zoom), and paints
// it so the remaining chunks can run once in parallel at the resolved zoom.
func (run *runContext) renderLeadChunk(
	ctx context.Context,
	job chunkJob,
	cfg *chunkStreamConfig,
	scratch *chunkWorkerScratch,
) (chunkOutput, objectRenderContext, error) {
	chunkHTML := buildChunkHTML(&scratch.htmlBuf, cfg.scanned, cfg.res.Body, job.start, job.end)

	blinkInput := blinklessBodyInput{ //nolint:exhaustruct // initStyled unused in chunk path
		rawHTML:       chunkHTML,
		baseURL:       cfg.res.Base,
		resources:     cfg.resources,
		fetchCache:    cfg.fetchCache,
		fontPaths:     cfg.fontPaths,
		media:         cfg.media,
		globalWeb:     cfg.globalWeb,
		objWeb:        cfg.objWeb,
		log:           cfg.log,
		collector:     scratch.collector,
		bridgeScratch: scratch.bridge,
	}

	lres, resolvedRender, err := layoutBody(
		ctx,
		cfg.state,
		cfg.objectRender,
		run.log,
		func(options layout.Options) (*layout.Result, error) {
			return layoutBodyViaBlinkless(ctx, blinkInput, options)
		},
	)
	if err != nil {
		return chunkOutput{}, resolvedRender, err
	}

	leadCfg := *cfg
	leadCfg.objectRender = resolvedRender
	out := paintChunkResult(ctx, job.index, lres, &leadCfg, scratch.flateComp)

	if out.err != nil {
		return chunkOutput{}, resolvedRender, out.err
	}

	return out, resolvedRender, nil
}

func renderOneChunk(
	ctx context.Context,
	job chunkJob,
	cfg *chunkStreamConfig,
	scratch *chunkWorkerScratch,
) chunkOutput {
	chunkHTML := buildChunkHTML(&scratch.htmlBuf, cfg.scanned, cfg.res.Body, job.start, job.end)

	blinkInput := blinklessBodyInput{ //nolint:exhaustruct // initStyled unused in chunk path
		rawHTML:       chunkHTML,
		baseURL:       cfg.res.Base,
		resources:     cfg.resources,
		fetchCache:    cfg.fetchCache,
		fontPaths:     cfg.fontPaths,
		media:         cfg.media,
		globalWeb:     cfg.globalWeb,
		objWeb:        cfg.objWeb,
		log:           cfg.log,
		collector:     scratch.collector,
		bridgeScratch: scratch.bridge,
	}

	lres, err := layoutBodyViaBlinkless(ctx, blinkInput, cfg.layoutOpts)
	if err != nil {
		return chunkOutput{index: job.index, err: err} //nolint:exhaustruct // error-only output
	}

	if cfg.checkShrink {
		if measuredWidth(lres) > cfg.state.geom.contentW+smartShrinkMinOverflow {
			return chunkOutput{index: job.index, overflow: true} //nolint:exhaustruct // overflow-only output
		}
	}

	return paintChunkResult(ctx, job.index, lres, cfg, scratch.flateComp)
}

func paintChunkResult(
	ctx context.Context,
	index int,
	lres *layout.Result,
	cfg *chunkStreamConfig,
	flateComp *pdf.FlateCompressor,
) chunkOutput {
	if err := applyBodyPolicies(ctx, cfg.state, cfg.objectRender, lres); err != nil {
		return chunkOutput{index: index, err: err} //nolint:exhaustruct // error-only output
	}

	subDoc, err := pdf.NewDocumentWithPolicy(cfg.policy)
	if err != nil {
		return chunkOutput{index: index, err: err} //nolint:exhaustruct // error-only output
	}

	subDoc.SetCompression(cfg.useCompression)
	subDoc.SetGrayscale(cfg.grayscale)
	subDoc.SetSharedImageCache(cfg.sharedImages)

	if err := layout.PaintContext(ctx, subDoc, lres, cfg.paintOpts); err != nil {
		return chunkOutput{index: index, err: err} //nolint:exhaustruct // error-only output
	}

	if flateComp != nil {
		subDoc.PrecompressPages(flateComp)
	}

	headings := collectObjectHeadings(lres, *cfg.state.obj)
	detachHeadingNodes(headings)

	navigation := collectBodyNavigation(lres)
	pageNames := layout.PageNames(lres, cfg.state.geom.contentH)

	return chunkOutput{ //nolint:exhaustruct // overflow and err stay zero on success
		index:      index,
		subDoc:     subDoc,
		headings:   headings,
		navigation: navigation,
		pageNames:  pageNames,
	}
}

// detachHeadingNodes copies the tiny DOM node header kept on each heading so
// worker-local BlinklessCollector node slabs can be reused on the next chunk
// without aliasing retained outline nodes.
func detachHeadingNodes(headings []*outline.Heading) {
	for _, heading := range headings {
		if heading == nil || heading.Node == nil {
			continue
		}

		copied := *heading.Node
		copied.Parent = nil
		copied.Children = nil
		heading.Node = &copied
	}
}

func buildChunkHTML(buf *bytes.Buffer, scanned scannedChunkDoc, raw []byte, startSec, endSec int) []byte {
	const closingTail = "</body></html>"

	size := len(scanned.headPrefix) + len(scanned.bodyOpen) + len(closingTail)
	if startSec < endSec {
		size += scanned.sections[endSec-1].end - scanned.sections[startSec].start
	}

	buf.Reset()

	if buf.Cap() < size {
		buf.Grow(size - buf.Len())
	}

	buf.Write(scanned.headPrefix)
	buf.Write(scanned.bodyOpen)

	if startSec < endSec {
		buf.Write(raw[scanned.sections[startSec].start:scanned.sections[endSec-1].end])
	}

	buf.WriteString(closingTail)

	return buf.Bytes()
}

func mergeChunkMetadata(state *objectState, out chunkOutput, pageOffset int) {
	yShift := float64(pageOffset) * state.geom.contentH

	for _, heading := range out.headings {
		heading.Page += pageOffset
		heading.Y += yShift
	}

	if len(out.headings) > 0 {
		state.headings = append(state.headings, out.headings...)
	}

	if len(out.pageNames) > 0 {
		state.geom.pageNames = append(state.geom.pageNames, out.pageNames...)
	}

	mergeChunkNavigation(state, out.navigation, pageOffset, yShift)
}

func mergeChunkNavigation(state *objectState, nav bodyNavigation, pageOffset int, yShift float64) {
	if len(nav.ids) > 0 {
		if state.navigation.ids == nil {
			state.navigation.ids = make(map[string]layout.ElementLocation, len(nav.ids))
			state.navigation.idElems = make(map[string]*pdf.StructElem, len(nav.ids))
		}

		for id, loc := range nav.ids {
			loc.Page += pageOffset
			loc.Y += yShift
			state.navigation.ids[id] = loc
		}

		for id, elem := range nav.idElems {
			state.navigation.idElems[id] = elem
		}
	}

	if len(nav.links) > 0 {
		for i := range nav.links {
			nav.links[i].loc.Y += yShift
			if nav.links[i].loc.Page >= 0 {
				nav.links[i].loc.Page += pageOffset
			}
		}

		state.navigation.links = append(state.navigation.links, nav.links...)
	}
}

// lockedWriter serializes log writes from concurrent chunk workers.
type lockedWriter struct {
	mu     sync.Mutex
	writer io.Writer
}

// newLockedWriter wraps writer; a nil writer stays nil so logging stays off.
func newLockedWriter(writer io.Writer) io.Writer {
	if writer == nil {
		return nil
	}

	return &lockedWriter{writer: writer} //nolint:exhaustruct // zero mutex
}

func (w *lockedWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	n, err := w.writer.Write(data)
	if err != nil {
		return n, fmt.Errorf("write log: %w", err)
	}

	return n, nil
}
