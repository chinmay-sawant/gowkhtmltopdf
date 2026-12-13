package imageout

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"path/filepath"
	"strings"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/convert/prepare"
	renderpipeline "github.com/chinmay-sawant/gowkhtmltopdf/internal/convert/render"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/errs"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/line"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/load"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
	"github.com/chinmay-sawant/skialess/bitmap"
)

const (
	qualityMaxPercent  = 100
	opaqueAlpha        = 255
	channelShift       = 8
	formatPNG          = "png"
	formatJPG          = "jpg"
	maxRasterWidth     = 16_384
	maxRasterHeight    = 16_384
	maxRasterPixels    = 64 * 1024 * 1024
	maxRasterBytes     = 256 << 20
	directRasterPixels = 2 * 1024 * 1024 // fast-PNG threshold (2 Mi pixels)
	maxImageEncoded    = 32 << 20
	maxImageFetches    = 64
	maxImageFetchBytes = 32 << 20
)

var (
	errNilRoot         = errors.New("imageout: nil root")
	errNilContext      = errs.ErrNilContext
	errCropNoIntersect = errors.New("imageout: crop rectangle does not intersect the canvas")
	errNilRequest      = errors.New("gowkhtmltopdf: nil request")
	errNothingToRender = errors.New("load-error policy is skip; nothing to render")
	errImagesDisabled  = errors.New("gowkhtmltopdf: images disabled")
	errNilOutput       = ErrMissingOutput
	errUnsupportedFmt  = errors.New("unsupported format")
	errRasterTooLarge  = errors.New("imageout: raster exceeds resource budget")
	errEncodedTooLarge = errors.New("imageout: encoded image exceeds resource budget")
	// errNegativeDimension reports a RenderOptions width or height below
	// zero; 0 keeps the documented defaults (1024 viewport, content height).
	errNegativeDimension = errors.New("imageout: width and height must be non-negative")
	// errInvalidCropRect reports negative crop offsets or dimensions.
	errInvalidCropRect = errors.New("imageout: crop offsets and dimensions must be non-negative")
	// errInvalidMediaType reports a media value other than print, screen,
	// or empty (which applies only "all" rules).
	errInvalidMediaType = errors.New("imageout: media must be print, screen, or empty")
	// errInvalidZoom reports a zoom other than 0 or a finite positive value,
	// matching layout.Options' zoom contract.
	errInvalidZoom = errors.New("imageout: zoom must be zero or a finite positive value")
)

// ptToPx maps layout canvas points to output pixels. The layout engine works
// in points with CSS pixels at 96 dpi (1 px = 0.75 pt, see
// layout/style.go pxToPt), so rasterizing at 1 CSS px = 1 output px means
// multiplying every point by 96/72.
const cssPxToPt = 0.75 // CSS px to layout points (1px = 0.75pt at 96dpi)

const ptToPx = 96.0 / 72.0

// rasterSS is the supersample scale referenced by rasterbudget.go when
// converting supersampled pixel limits back to CSS pixels.
const rasterSS = 2

// screenWidthDefault is the wkhtmltoimage default viewport width in pixels
// (settings.ImageGlobal.Width default is already 1024; this guards against
// 0-width RenderOptions).
const screenWidthDefault = 1024

// maxSmartViewport caps the smart-width viewport growth in pixels.
const maxSmartViewport = 4096

// maxSmartWidthLayouts bounds complete layout passes for one image render.
// The final layout result is returned when content still exceeds the cap.
const maxSmartWidthLayouts = 8

// RenderOptions controls one RenderHTML or LayoutResult call. Width/Height and
// Crop are in output pixels; the layout viewport is Width CSS pixels at 96 dpi.
type RenderOptions struct {
	Width       int // viewport width in pixels; <= 0 means 1024
	Height      int // minimum canvas height in pixels; 0 = content height
	Padding     int // output pixels added to every canvas edge
	Font        *pdf.Font
	Registry    *pdf.Registry // optional --font-path / system faces (CJK)
	Sheets      []*css.Stylesheet
	Media       string // "screen" (default), "print" or ""
	State       css.MatchState
	Images      func(src string) ([]byte, error)
	Background  bool // paint background colors
	Transparent bool // PNG background: alpha 0 instead of white
	Crop        image.Rectangle
	SmartWidth  bool // grow the viewport until content fits (default on)
	// PrintLinkUnderline mirrors --print-link-underline (opt-in).
	PrintLinkUnderline bool
	// Zoom scales style lengths in layout; 0 keeps the layout default of 1,
	// matching layout.Options.Zoom. Values must be 0 or finite positive.
	Zoom float64
}

// Validate rejects caller mistakes before any layout or rasterization
// work: negative Width/Height (0 keeps the documented defaults), a crop
// with negative offsets or dimensions, a zoom other than 0 or finite positive,
// and media values other than print, screen, or empty. The dimension and crop
// halves share validateCanvasGeometry with Request.Validate so the app
// preflight covers the same numbers before opening the output.
func (o RenderOptions) Validate() error {
	if err := validateCanvasGeometry(o.Width, o.Height, o.Padding,
		[4]int{o.Crop.Min.X, o.Crop.Min.Y, o.Crop.Dx(), o.Crop.Dy()}, 0); err != nil {
		return err
	}

	if o.Zoom != 0 && !finitePositive(o.Zoom) {
		return fmt.Errorf("%w: got %g", errInvalidZoom, o.Zoom)
	}

	switch strings.ToLower(strings.TrimSpace(o.Media)) {
	case "", "print", "screen":
		return nil
	default:
		return fmt.Errorf("%w: got %q", errInvalidMediaType, o.Media)
	}
}

// validateCanvasGeometry rejects the negative canvas numbers shared by
// Request.Validate and RenderOptions.Validate. cropFloor is the lowest crop
// value the caller's layer accepts: -1 keeps CropSettings' "unset" sentinel,
// 0 requires an already-resolved crop rectangle.
func validateCanvasGeometry(width, height, padding int, crop [4]int, cropFloor int) error {
	if width < 0 || height < 0 || padding < 0 {
		return fmt.Errorf("%w: got %dx%d with %dpx padding", errNegativeDimension, width, height, padding)
	}

	for _, value := range crop {
		if value < cropFloor {
			return fmt.Errorf("%w: got left=%d top=%d width=%d height=%d",
				errInvalidCropRect, crop[0], crop[1], crop[2], crop[3])
		}
	}

	return nil
}

// finitePositive reports whether value is finite and greater than zero,
// mirroring internal/layout's zoom and viewport predicate.
func finitePositive(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value > 0
}

// RenderHTML parses, lays out, and rasterizes source through blinkless and
// skialess/bitmap.PaintWithOptions.
func RenderHTML(ctx context.Context, source []byte, opts RenderOptions) (image.Image, error) {
	if ctx == nil {
		return nil, errNilContext
	}

	if err := opts.Validate(); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("imageout: context: %w", err)
	}

	doc, err := blinkhtml.Parse(source)
	if err != nil {
		return nil, fmt.Errorf("imageout: parse html: %w", err)
	}

	viewport := resolveImageViewport(opts.Width, opts.Height)
	widthPx := int(viewport.WidthPx)
	heightPx := int(viewport.HeightPx)

	if heightPx <= 0 {
		heightPx = widthPx
	}

	cssOpts := blinkcss.Options{ //nolint:exhaustruct // optional fields stay zero
		WidthPx:  widthPx,
		HeightPx: heightPx,
		Media:    opts.Media,
		Focus:    opts.State.Focus,
		Hover:    opts.State.Hover,
		Active:   opts.State.Active,
	}
	layoutOpts := blinklayout.Options{ //nolint:exhaustruct // RetainState/CullWindow stay zero
		Zoom:         opts.Zoom,
		NoBackground: !opts.Background,
		Images:       opts.Images,
	}

	display, err := layoutBlinkDisplay(ctx, doc, cssOpts, layoutOpts, opts.SmartWidth, opts.Height)
	if err != nil {
		return nil, err
	}
	defer display.Release()

	return paintHTMLDisplay(ctx, display, opts)
}

func paintHTMLDisplay(ctx context.Context, display *blinklayout.Display, opts RenderOptions) (image.Image, error) {
	if err := validateDisplayBudget(display, opts.Padding, opts.Zoom); err != nil {
		return nil, err
	}

	img, err := bitmap.PaintWithOptions(ctx, display, bitmap.PaintOptions{
		Transparent: opts.Transparent,
		Padding:     opts.Padding,
		Crop:        opts.Crop,
		MaxPixels:   maxRasterPixels,
	})
	if err != nil {
		if errors.Is(err, bitmap.ErrCropNoIntersect) {
			return nil, errCropNoIntersect
		}

		return nil, fmt.Errorf("imageout: paint: %w", err)
	}

	return img, nil
}

// layoutResult lays out root at the SmartWidth-grown or fixed viewport.
func layoutResult(ctx context.Context, root *html.Node, opts RenderOptions, font *pdf.Font) (*layout.Result, error) {
	if opts.SmartWidth {
		return layoutSmartWidth(ctx, root, opts, font)
	}

	viewport := float64(opts.Width)
	if viewport <= 0 {
		viewport = screenWidthDefault
	}

	res, err := layout.LayoutContext(ctx, root, layoutOptions(opts, font, viewport))
	if err != nil {
		return nil, fmt.Errorf("imageout: layout: %w", err)
	}

	return res, nil
}

// layoutOptions builds layout.Options for a viewport of viewportPx pixels.
func layoutOptions(opts RenderOptions, font *pdf.Font, viewportPx float64) layout.Options {
	heightPt := float64(opts.Height) * cssPxToPt
	if heightPt <= 0 {
		heightPt = viewportPx * cssPxToPt
	}

	return layout.Options{ //nolint:exhaustruct // intentional zero/partial fields
		Width:              viewportPx * cssPxToPt,
		Height:             heightPt,
		Font:               font,
		Registry:           opts.Registry,
		Sheets:             opts.Sheets,
		Media:              opts.Media,
		State:              opts.State,
		Images:             opts.Images,
		Background:         opts.Background,
		PrintLinkUnderline: opts.PrintLinkUnderline,
		Zoom:               opts.Zoom,
	}
}

// imageViewport is one resolved image-mode layout viewport in the two units
// the pipeline needs: CSS pixels for the raster context (RenderOptions) and
// points for media matching. HeightPt falls back to WidthPt when the caller
// left Height unset, mirroring layoutOptions, so linked and imported sheet
// media queries evaluate against the geometry layout will actually use.
type imageViewport struct {
	WidthPx  float64
	HeightPx float64 // 0 keeps content height for the raster canvas
	WidthPt  float64
	HeightPt float64
}

// resolveImageViewport resolves image Width/Height settings into the layout
// viewport. WidthPx defaults to screenWidthDefault, matching RenderOptions'
// 0-width fallback, and HeightPt defaults to WidthPt when Height is 0.
func resolveImageViewport(width, height int) imageViewport {
	widthPx := float64(width)
	if widthPx <= 0 {
		widthPx = screenWidthDefault
	}

	heightPx := float64(height)
	if heightPx < 0 {
		heightPx = 0
	}

	widthPt := widthPx * cssPxToPt

	heightPt := heightPx * cssPxToPt
	if heightPt <= 0 {
		heightPt = widthPt
	}

	return imageViewport{
		WidthPx:  widthPx,
		HeightPx: heightPx,
		WidthPt:  widthPt,
		HeightPt: heightPt,
	}
}

// layoutSmartWidth lays out repeatedly, growing the viewport by 1.5x while
// painted content overflows the right edge (the layout engine always fills
// the full viewport width, so overflow is measured from the display list:
// max op.X+op.W). Growth is capped at maxSmartViewport pixels and at
// maxSmartWidthLayouts complete layout passes.
func layoutSmartWidth(
	ctx context.Context, root *html.Node, opts RenderOptions, font *pdf.Font,
) (*layout.Result, error) {
	viewport := float64(opts.Width)
	if viewport <= 0 {
		viewport = screenWidthDefault
	}

	var res *layout.Result

	for range maxSmartWidthLayouts {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("imageout: context: %w", err)
		}

		var err error

		res, err = layout.LayoutContext(ctx, root, layoutOptions(opts, font, viewport))
		if err != nil {
			return nil, fmt.Errorf("imageout: layout: %w", err)
		}

		if viewport >= maxSmartViewport || contentWidthPx(res) <= viewport+0.5 {
			return res, nil
		}

		viewport *= 1.5
		if viewport > maxSmartViewport {
			viewport = maxSmartViewport
		}
	}

	return res, nil
}

// contentWidthPx returns the rightmost painted edge of the display list,
// converted to pixels. Link annotations do not paint and are ignored.
func contentWidthPx(res *layout.Result) float64 {
	maxW := 0.0

	for i := range res.Ops {
		op := &res.Ops[i]
		if op.Kind == layout.OpLinkURI {
			continue
		}

		if e := op.X + op.W; e > maxW {
			maxW = e
		}
	}

	return maxW * ptToPx
}

// CanvasHeight resolves the canvas height in points for a placement: the
// larger of the laid-out content height and the requested minimum (--height).
func CanvasHeight(res *layout.Result, opts RenderOptions) float64 {
	return maxHeight(res, opts)
}

func maxHeight(res *layout.Result, opts RenderOptions) float64 {
	h := res.Height
	if hp := float64(opts.Height) * cssPxToPt; hp > h {
		h = hp
	}

	return h
}

// RunRequest drives image conversion from an image-only request. req.Output
// receives encoded PNG/JPEG bytes; callers must supply a writer.
func RunRequest(ctx context.Context, req *Request, log io.Writer) error {
	if req == nil {
		return errNilRequest
	}

	if ctx == nil {
		return errNilContext
	}

	if err := req.Validate(); err != nil {
		return fmt.Errorf("imageout: validate: %w", err)
	}

	if log == nil {
		log = io.Discard
	}
	// Policy A: one quiet bit — CLI --quiet sets Global.Quiet (not Image.Quiet).
	if req.Global.Quiet {
		log = io.Discard
	}

	pipeline, err := newImagePipeline(req, log)
	if err != nil {
		return err
	}

	if err := renderpipeline.Run(ctx, pipeline); err != nil {
		return fmt.Errorf("imageout: render pipeline: %w", err)
	}

	return nil
}

// newImagePipeline builds the image pipeline and its loader from the request.
func newImagePipeline(req *Request, log io.Writer) (*imagePipeline, error) {
	obj := &req.Objects[0]

	loader, err := load.NewLoaderWithError(imageLoadGlobal(req.Global, req.Image))
	if err != nil {
		return nil, fmt.Errorf("imageout: loader: %w", err)
	}

	loader.SetLog(log)
	pdf.LogFontRegistryScan(req.Global, log)

	return &imagePipeline{ //nolint:exhaustruct // display is populated during RenderObjects
		req:    req,
		obj:    obj,
		loader: loader,
		log:    log,
	}, nil
}

// pendingDisplayRaster is the blinkless display list Finalize paints via
// skialess/bitmap and encodes through writeEncodedOutput.
type pendingDisplayRaster struct {
	display     *blinklayout.Display
	transparent bool
	padding     int
	zoom        float64
	crop        image.Rectangle
}

type imagePipeline struct {
	req     *Request
	obj     *settings.PdfObject
	loader  *load.Loader
	log     io.Writer
	img     image.Image
	display pendingDisplayRaster
}

// Compile-time check: imagePipeline satisfies the shared render lifecycle seam.
var _ renderpipeline.Pipeline = (*imagePipeline)(nil)

func (p *imagePipeline) RenderObjects(ctx context.Context) error {
	imgSet := &p.req.Image

	res, err := p.loader.Load(ctx, p.obj.Page, p.obj.Load)
	if err != nil {
		return fmt.Errorf("imageout: load %q: %w", p.obj.Page, err)
	}

	if res.Skip {
		return fmt.Errorf("load %q: %w", p.obj.Page, errNothingToRender)
	}

	doc, err := blinkhtml.Parse(res.Body)
	if err != nil {
		return fmt.Errorf("imageout: parse html: %w", err)
	}

	resources := prepare.NewResourceContext(p.loader, res.Base, p.obj.Load)
	loaderFetch := p.resourceFetcher(resources)

	viewport := resolveImageViewport(imgSet.Width, imgSet.Height)
	media := mediaFor(p.req.Global, *imgSet, p.obj)
	imagesEnabled := settings.ResolveImages(p.req.Global.Web, imgSet, p.obj)

	cache := map[string][]byte{}
	imagesFn := makeResourceImageFetcher(ctx, imagesEnabled, resources, cache)

	widthPx := int(viewport.WidthPx)
	heightPx := int(viewport.HeightPx)

	if heightPx <= 0 {
		heightPx = widthPx
	}

	cssOpts := blinkcss.Options{ //nolint:exhaustruct // Focus/Hover/Active/RestrictNetwork stay zero
		WidthPx:   widthPx,
		HeightPx:  heightPx,
		Media:     media,
		BaseURL:   res.Base,
		Fetch:     loaderFetch,
		FontPaths: p.req.Global.FontPaths,
		Extra:     buildBlinkExtraSheets(p.req.Global.Web, imgSet.Web, p.obj.Web),
	}
	layoutOpts := blinklayout.Options{ //nolint:exhaustruct // RetainState/CullWindow stay zero
		Zoom:         p.obj.Load.ZoomFactor,
		NoBackground: !p.req.Global.Background,
		Images:       imagesFn,
	}

	display, err := layoutBlinkDisplay(ctx, doc, cssOpts, layoutOpts, imgSet.SmartWidth, imgSet.Height)
	if err != nil {
		return err
	}

	p.display = pendingDisplayRaster{
		display:     display,
		transparent: imgSet.Transparent,
		padding:     imgSet.Padding,
		zoom:        p.obj.Load.ZoomFactor,
		crop:        cropRect(imgSet.Crop),
	}

	return nil
}

func (p *imagePipeline) resourceFetcher(
	resources prepare.ResourceContext,
) func(context.Context, string) ([]byte, error) {
	return func(fetchCtx context.Context, rawURL string) ([]byte, error) {
		sub, fetchErr := resources.Fetch(fetchCtx, rawURL)
		if fetchErr != nil {
			if isFontResourceURL(rawURL) {
				line.Emit(p.log, line.Warn, "@font-face src %q: %v", rawURL, fetchErr)
			} else {
				line.Emit(p.log, line.Warn, "subresource %q: %v", rawURL, fetchErr)
			}

			return nil, fmt.Errorf("imageout: fetch resource %q: %w", rawURL, fetchErr)
		}

		return sub.Body, nil
	}
}

func (p *imagePipeline) Assemble(context.Context) error {
	return nil
}

func (p *imagePipeline) Finalize(ctx context.Context) error {
	if p.display.display != nil && p.img == nil {
		return p.encodePendingDisplay(ctx)
	}

	return writeEncodedOutput(ctx, p.req, p.img, p.log)
}

func (p *imagePipeline) encodePendingDisplay(ctx context.Context) error {
	if ctx == nil {
		return errNilContext
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("imageout: context: %w", err)
	}

	display := p.display.display
	defer func() {
		display.Release()

		p.display.display = nil
	}()

	if err := validateDisplayBudget(display, p.display.padding, p.display.zoom); err != nil {
		return err
	}

	img, err := bitmap.PaintWithOptions(ctx, display, bitmap.PaintOptions{
		Transparent: p.display.transparent,
		Padding:     p.display.padding,
		Crop:        p.display.crop,
		MaxPixels:   maxRasterPixels,
	})
	if err != nil {
		if errors.Is(err, bitmap.ErrCropNoIntersect) {
			return errCropNoIntersect
		}

		return fmt.Errorf("imageout: paint: %w", err)
	}

	p.img = img

	return writeEncodedOutput(ctx, p.req, p.img, p.log)
}

func layoutBlinkDisplay(
	ctx context.Context,
	doc *blinkhtml.Document,
	cssOpts blinkcss.Options,
	layoutOpts blinklayout.Options,
	smartWidth bool,
	reqHeightPx int,
) (*blinklayout.Display, error) {
	styled, err := blinkcss.Apply(ctx, doc, cssOpts)
	if err != nil {
		return nil, fmt.Errorf("imageout: css: %w", err)
	}

	display, err := layoutBlinkPasses(ctx, styled, cssOpts, layoutOpts, smartWidth, reqHeightPx)
	if err != nil {
		return nil, err
	}

	if reqHeightPx <= 0 && display != nil {
		display.Height = displayContentHeightPx(display)
	}

	return display, nil
}

func layoutBlinkPasses(
	ctx context.Context,
	styled *blinkcss.Document,
	cssOpts blinkcss.Options,
	layoutOpts blinklayout.Options,
	smartWidth bool,
	reqHeightPx int,
) (*blinklayout.Display, error) {
	viewport := float64(cssOpts.WidthPx)

	var display *blinklayout.Display

	var err error

	passes := smartWidthPasses(smartWidth)
	for pass := range passes {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("imageout: context: %w", err)
		}

		if pass > 0 {
			nextW := int(math.Round(viewport))
			nextH := relayoutHeight(cssOpts.HeightPx, nextW, reqHeightPx)

			styled, err = blinkcss.Relayout(ctx, styled, nextW, nextH, "", "", "")
			if err != nil {
				return nil, fmt.Errorf("imageout: css relayout: %w", err)
			}
		}

		display, err = blinklayout.DisplayListOptions(ctx, styled, layoutOpts)
		if err != nil {
			return nil, fmt.Errorf("imageout: layout: %w", err)
		}

		if !needsWiderViewport(smartWidth, viewport, display) {
			break
		}

		if pass == passes-1 {
			break
		}

		display.Release()

		viewport *= 1.5
		if viewport > maxSmartViewport {
			viewport = maxSmartViewport
		}
	}

	return display, nil
}

func smartWidthPasses(smartWidth bool) int {
	if smartWidth {
		return maxSmartWidthLayouts
	}

	return 1
}

func relayoutHeight(currentHeight, nextWidth, requestedHeight int) int {
	if requestedHeight <= 0 {
		return nextWidth
	}

	return currentHeight
}

func needsWiderViewport(smartWidth bool, viewport float64, display *blinklayout.Display) bool {
	return smartWidth && viewport < maxSmartViewport && displayContentWidthPx(display) > viewport+0.5
}

func displayContentWidthPx(display *blinklayout.Display) float64 {
	if display == nil {
		return 0
	}

	maxW := float64(display.Width)

	for i := range display.Boxes {
		edge := display.Boxes[i].X + display.Boxes[i].W
		// A box inside an overflow clip paints no ink past the clip's right
		// edge, so a clipped nowrap row must not widen the canvas.
		if display.Boxes[i].HasOverflowClip {
			if clipEdge := display.Boxes[i].OverflowClip[0] + display.Boxes[i].OverflowClip[2]; clipEdge < edge {
				edge = clipEdge
			}
		}

		if edge > maxW {
			maxW = edge
		}
	}

	scale := display.PixelPerPoint
	if scale <= 0 {
		scale = ptToPx
	}

	if edge := displayOpsContentWidthPx(display, scale); edge > maxW {
		maxW = edge
	}

	return maxW
}

func displayOpsContentWidthPx(display *blinklayout.Display, scale float64) float64 {
	maxWidth := 0.0

	for i := range display.Ops {
		operation := &display.Ops[i]
		if ignoredDisplayOp(operation) {
			continue
		}

		edge := operation.X + operation.W
		if clipX, _, clipW, _, clipped := operation.OverflowClip(); clipped && clipX+clipW < edge {
			edge = clipX + clipW
		}

		if edge *= scale; edge > maxWidth {
			maxWidth = edge
		}
	}

	return maxWidth
}

func displayContentHeightPx(display *blinklayout.Display) int {
	if display == nil {
		return 1
	}

	maxY := 0.0

	for i := range display.Boxes {
		if bottom := display.Boxes[i].Y + display.Boxes[i].H; bottom > maxY {
			maxY = bottom
		}
	}

	scale := display.PixelPerPoint
	if scale <= 0 {
		scale = ptToPx
	}

	if bottom := displayOpsContentHeightPx(display, scale); bottom > maxY {
		maxY = bottom
	}

	height := int(math.Ceil(maxY))
	if height < 1 {
		height = 1
	}

	if display.Height > 0 && height > display.Height {
		height = display.Height
	}

	return height
}

func displayOpsContentHeightPx(display *blinklayout.Display, scale float64) float64 {
	maxHeight := 0.0

	for i := range display.Ops {
		operation := &display.Ops[i]
		if ignoredDisplayOp(operation) {
			continue
		}

		bottom := operation.Y + operation.H
		if operation.Kind == blinklayout.DisplayOpText || operation.Kind == blinklayout.DisplayOpBullet {
			if descender := operation.Y + operation.Size*textDescenderScale; descender > bottom {
				bottom = descender
			}
		}

		if bottom *= scale; bottom > maxHeight {
			maxHeight = bottom
		}
	}

	return maxHeight
}

const textDescenderScale = 0.3

func ignoredDisplayOp(operation *blinklayout.DisplayOp) bool {
	switch operation.Kind {
	case blinklayout.DisplayOpLinkURI, blinklayout.DisplayOpNoop, blinklayout.DisplayOpUnknown:
		return true
	}

	return operation.IsCanvasBackground()
}

func validateDisplayBudget(display *blinklayout.Display, padding int, zoom float64) error {
	if display == nil {
		return errRasterTooLarge
	}

	finalW := display.Width + rasterPaddingFactor*padding
	finalH := display.Height + rasterPaddingFactor*padding

	err := validateRasterSize(finalW, finalH)
	if err == nil {
		return nil
	}

	budget := rasterBudget{zoom: zoom, remedy: true}
	if finalH > maxRasterHeight {
		if fit, ok := budget.fitZoom(float64(finalH), float64(maxRasterHeight)); ok {
			return fmt.Errorf("%w; try --zoom <= %.2f", err, fit)
		}
	} else if pixels := int64(finalW) * int64(finalH); pixels > maxRasterPixels {
		if fit, ok := budget.fitZoom(float64(pixels), float64(maxRasterPixels)); ok {
			return fmt.Errorf("%w; try --zoom <= %.2f", err, fit)
		}
	}

	return err
}

const rasterPaddingFactor = 2

func buildBlinkExtraSheets(webs ...settings.Web) []*blinkcss.Sheet {
	opts := prepare.BuildOptions(0, 0, "", 1, webs...)
	if !opts.SimplifyDOM {
		return nil
	}

	var sheets []*blinkcss.Sheet

	if sheet, err := blinkcss.Parse(prepare.SimplifyChromeCSS); err == nil && sheet != nil {
		sheets = append(sheets, sheet)
	}

	if strings.EqualFold(strings.TrimSpace(opts.SimplifyProfile), "mediawiki") {
		if sheet, err := blinkcss.Parse(prepare.SimplifyMediaWikiCSS); err == nil && sheet != nil {
			sheets = append(sheets, sheet)
		}
	}

	return sheets
}

func isFontResourceURL(rawURL string) bool {
	trimmed := rawURL
	if idx := strings.IndexAny(trimmed, "?#"); idx >= 0 {
		trimmed = trimmed[:idx]
	}

	switch strings.ToLower(filepath.Ext(trimmed)) {
	case ".ttf", ".otf", ".woff", ".woff2", ".eot":
		return true
	default:
		return false
	}
}

func makeResourceImageFetcher(
	ctx context.Context,
	imagesEnabled bool,
	resources prepare.ResourceContext,
	cache map[string][]byte,
) func(string) ([]byte, error) {
	var cacheBytes int

	return func(src string) ([]byte, error) {
		if !imagesEnabled {
			return nil, errImagesDisabled
		}

		if b, ok := cache[src]; ok {
			return b, nil
		}

		res, err := resources.Fetch(ctx, src)
		if err != nil {
			return nil, fmt.Errorf("fetch %q: %w", src, err)
		}

		if len(cache) < maxImageFetches && cacheBytes <= maxImageFetchBytes-len(res.Body) {
			cache[src] = res.Body
			cacheBytes += len(res.Body)
		}

		return res.Body, nil
	}
}

// writeEncodedOutput resolves the format, composites onto white for
// transparent JPEG, and writes the encoded bytes to req.Output. The context
// can stop work before encoding and before the external write starts. An
// io.Writer cannot be interrupted by this context once Write has started.
func writeEncodedOutput(ctx context.Context, req *Request, img image.Image, log io.Writer) error {
	if ctx == nil {
		return errNilContext
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("imageout: context: %w", err)
	}

	imgSet := &req.Image

	if req.Output == nil {
		return errNilOutput
	}

	format, err := resolveFormat(imgSet.Format, "")
	if err != nil {
		return err
	}

	if format == formatJPG && imgSet.Transparent {
		line.Emit(log, line.Warn, "--transparent ignored for JPEG output (white background used)")

		img = onWhite(img)
	}

	// The pooled scratch is written to the sink before it returns to the pool,
	// so the encoded bytes are never copied out and a failed encode still
	// writes nothing.
	buf := acquireEncodeBuffer()
	defer releaseEncodeBuffer(buf)

	if err := encodeInto(buf, img, format, imgSet.Quality, !imgSet.Transparent); err != nil {
		return fmt.Errorf("encode %s: %w", format, err)
	}

	return writeOutputBytes(ctx, req, buf)
}

func writeOutputBytes(ctx context.Context, req *Request, buf *limitedImageBuffer) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("imageout: context: %w", err)
	}

	count, err := req.Output.Write(buf.Bytes())
	if err != nil {
		return fmt.Errorf("write output: %w", err)
	}

	if count != buf.Len() {
		return fmt.Errorf("write output: %w", io.ErrShortWrite)
	}

	return nil
}

// imageLoadGlobal resolves the shared and image-owned load settings before
// constructing the loader.
func imageLoadGlobal(global settings.PdfGlobal, image settings.ImageGlobal) settings.LoadGlobal {
	return load.ResolveEffectiveLoadGlobal(global.Load, image.Load)
}

// mediaFor resolves the layout media via settings.ResolveImageMedia (P1-4).
func mediaFor(global settings.PdfGlobal, image settings.ImageGlobal, obj *settings.PdfObject) string {
	return settings.ResolveImageMedia(global, image, obj)
}

// cropRect converts image settings into a pixel rectangle; returns the zero
// rectangle (no crop) when any value is unset (defaults are -1).
func cropRect(c settings.CropSettings) image.Rectangle {
	if c.Left < 0 || c.Top < 0 || c.Width <= 0 || c.Height <= 0 {
		return image.Rectangle{} //nolint:exhaustruct // intentional zero/partial fields
	}

	return image.Rect(c.Left, c.Top, c.Left+c.Width, c.Top+c.Height)
}

// resolveFormat picks the output format: the --format flag wins, otherwise
// the output file extension (.jpg/.jpeg), otherwise PNG.
func resolveFormat(flag, output string) (string, error) {
	fmtName := strings.ToLower(strings.TrimSpace(flag))
	if fmtName == "" {
		switch strings.ToLower(filepath.Ext(output)) {
		case ".jpg", ".jpeg":
			fmtName = formatJPG
		default:
			fmtName = formatPNG
		}
	}

	switch fmtName {
	case formatPNG:
		return formatPNG, nil
	case formatJPG, "jpeg":
		return formatJPG, nil
	}

	return "", fmt.Errorf("%w %q (supported: png, jpg)", errUnsupportedFmt, flag)
}

// ResolveFormat exposes the format policy to the application adapter without
// coupling the image engine to the CLI command type.
func ResolveFormat(flag, output string) (string, error) {
	return resolveFormat(flag, output)
}

// onWhite composites img onto a white background (JPEG has no alpha).
func onWhite(img image.Image) image.Image {
	bounds := img.Bounds()
	if err := validateRasterSize(bounds.Dx(), bounds.Dy()); err != nil {
		return img
	}

	dst := image.NewNRGBA(bounds)
	draw.Draw(
		dst,
		dst.Bounds(),
		image.NewUniform(color.White),
		image.Point{}, //nolint:exhaustruct // intentional zero/partial fields
		draw.Src,
	)
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Over)

	return dst
}
