package convert

import (
	"context"
	"fmt"
	"io"
	"math"
	"strings"
	"sync"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/convert/prepare"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/line"
	layout "github.com/chinmay-sawant/gowkhtmltopdf/internal/pdfpaint"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

const blinkPtToPx = 96.0 / 72.0

// blinkNormalLineHeightRatio is the print line-height:normal ratio this
// product keeps for Blinkless layout.
const blinkNormalLineHeightRatio = 1.2

type blinklessFetchCache struct {
	mu    sync.Mutex
	items map[string][]byte
}

func (c *blinklessFetchCache) get(rawURL string) ([]byte, bool) {
	if c == nil {
		return nil, false
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	b, ok := c.items[rawURL]

	return b, ok
}

func (c *blinklessFetchCache) put(rawURL string, body []byte) {
	if c == nil {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.items == nil {
		c.items = make(map[string][]byte)
	}

	c.items[rawURL] = body
}

// blinklessBodyInput bundles the prepared document inputs needed to lay out a
// PDF body through Blinkless as the single HTML + CSS + layout engine.
type blinklessBodyInput struct {
	doc           *blinkhtml.Document
	rawHTML       []byte
	baseURL       string
	resources     prepare.ResourceContext
	fetchCache    *blinklessFetchCache
	fontPaths     []string
	media         string
	globalWeb     settings.Web
	objWeb        settings.Web
	log           io.Writer
	initStyled    *blinkcss.Document
	initWidthPx   int
	initHeightPx  int
	initViewportW float64
	initViewportH float64
	collector     *layout.BlinklessCollector
	bridgeScratch *layout.BlinklessBridgeScratch
}

func resolveBlinklessStyled(
	ctx context.Context,
	doc *blinkhtml.Document,
	input blinklessBodyInput,
	opts layout.Options,
) (*blinkcss.Document, error) {
	widthPx, heightPx := blinklessViewportPx(opts)

	if input.initStyled != nil &&
		widthPx == input.initWidthPx && heightPx == input.initHeightPx &&
		math.Abs(opts.Width-input.initViewportW) < 1e-6 &&
		math.Abs(opts.Height-input.initViewportH) < 1e-6 {
		return input.initStyled, nil
	}

	extra := buildConvertBlinkExtraSheets(input)
	cssOpts := blinklessCSSOptions(input, opts, widthPx, heightPx, extra)

	styled, err := blinkcss.Apply(ctx, doc, cssOpts)
	if err != nil {
		return nil, fmt.Errorf("blinkless css apply: %w", err)
	}

	return styled, nil
}

// layoutBodyViaBlinkless parses (when input.doc is nil), cascades, and lays
// out HTML through Blinkless, then bridges the resulting Display +
// PaginationMeta into a layout.Result ready for PaintContext.
func layoutBodyViaBlinkless(
	ctx context.Context,
	input blinklessBodyInput,
	opts layout.Options,
) (*layout.Result, error) {
	doc := input.doc
	if doc == nil {
		var err error

		doc, err = blinkhtml.Parse(input.rawHTML)
		if err != nil {
			return nil, fmt.Errorf("blinkless parse html: %w", err)
		}
	}

	styled, err := resolveBlinklessStyled(ctx, doc, input, opts)
	if err != nil {
		return nil, err
	}

	// Lock zoom to 1 when opts.Zoom is unset so convert.layoutBody keeps sole
	// ownership of SmartShrinking instead of double-scaling with Blinkless's
	// built-in print fit.
	zoom := opts.Zoom
	if zoom <= 0 {
		zoom = 1
	}

	collector := input.collector
	if collector != nil {
		collector.Reset()
	} else {
		collector = layout.NewBlinklessCollector()
	}

	layoutOpts := blinklayout.Options{ //nolint:exhaustruct // RetainState/CullWindow stay zero
		Zoom:              zoom,
		NoBackground:      !opts.Background,
		Images:            opts.Images,
		IncludePagination: true,
		SkipBoxes:         true,
		PaginationVisitor: collector.Visit,
		// Print product keeps the 1.2 ratio for line-height:normal.
		NormalLineHeightRatio: blinkNormalLineHeightRatio,
	}

	display, err := blinklayout.DisplayListOptions(ctx, styled, layoutOpts)
	if err != nil {
		return nil, fmt.Errorf("blinkless display list: %w", err)
	}

	defer display.Release()

	bridged, err := layout.ResultFromBlinklessWithScratch(display, collector, input.bridgeScratch)
	if err != nil {
		return nil, fmt.Errorf("blinkless bridge display: %w", err)
	}

	return bridged, nil
}

func blinklessViewportPx(opts layout.Options) (int, int) {
	widthPx := int(math.Round(opts.Width * blinkPtToPx))
	heightPx := int(math.Round(opts.Height * blinkPtToPx))

	if widthPx <= 0 {
		widthPx = 794
	}

	if heightPx <= 0 {
		heightPx = widthPx
	}

	return widthPx, heightPx
}

func blinklessLoaderFetch(input blinklessBodyInput) func(context.Context, string) ([]byte, error) {
	return func(fetchCtx context.Context, rawURL string) ([]byte, error) {
		if cached, ok := input.fetchCache.get(rawURL); ok {
			return cached, nil
		}

		sub, fetchErr := input.resources.Fetch(fetchCtx, rawURL)
		if fetchErr != nil {
			line.Emit(input.log, line.Warn, "blinkless subresource %q: %v", rawURL, fetchErr)

			return nil, fmt.Errorf("fetch subresource %q: %w", rawURL, fetchErr)
		}

		input.fetchCache.put(rawURL, sub.Body)

		return sub.Body, nil
	}
}

func blinklessCSSOptions(
	input blinklessBodyInput,
	opts layout.Options,
	widthPx, heightPx int,
	extra []*blinkcss.Sheet,
) blinkcss.Options {
	loaderFetch := blinklessLoaderFetch(input)

	return blinkcss.Options{ //nolint:exhaustruct // interactive state stays zero in print
		WidthPx:  widthPx,
		HeightPx: heightPx,
		// Exact points so A4 stays 595.28pt instead of the 794px rounding.
		ViewportWidthPt:  opts.Width,
		ViewportHeightPt: opts.Height,
		Media:            input.media,
		BaseURL:          input.baseURL,
		Fetch:            loaderFetch,
		FontPaths:        input.fontPaths,
		Extra:            extra,
		Log:              input.log, // stylesheet and @font-face refusals
	}
}

func buildConvertBlinkExtraSheets(input blinklessBodyInput) []*blinkcss.Sheet {
	var sheets []*blinkcss.Sheet

	prepOpts := prepare.BuildOptions(0, 0, "", 1, input.globalWeb, input.objWeb)
	if prepOpts.SimplifyDOM {
		if sheet, err := blinkcss.Parse(prepare.SimplifyChromeCSS); err == nil && sheet != nil {
			sheets = append(sheets, sheet)
		}

		if strings.EqualFold(strings.TrimSpace(prepOpts.SimplifyProfile), "mediawiki") {
			if sheet, err := blinkcss.Parse(prepare.SimplifyMediaWikiCSS); err == nil && sheet != nil {
				sheets = append(sheets, sheet)
			}
		}
	}

	return sheets
}
