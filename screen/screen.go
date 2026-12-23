package screen

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"strings"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/layout"
	"github.com/chinmay-sawant/skialess/bitmap"
)

// Sentinel errors for caller mistakes. Engine failures are wrapped errors
// and do not match these.
var (
	ErrNilContext = errors.New("screen: nil context")
	ErrEmptyHTML  = errors.New("screen: empty html")
	ErrBadSize    = errors.New("screen: width and height must be positive")
	errNoImage    = errors.New("screen: no image")
)

// Box is one element the host can hit-test.
// It is the layout package's box, in CSS pixels.
type Box = layout.Box

// Frame is one laid-out HTML document.
type Frame struct {
	PNG    []byte
	Boxes  []Box
	Width  int
	Height int
}

// hostOptions leaves CSS filters to skialess, which paints the groups.
//
//nolint:exhaustruct,gochecknoglobals // read only
var hostOptions = blinklayout.Options{HostFilters: true, InsideBorders: true}

// Render parses source, applies its style sheets, lays the document out,
// and returns a PNG plus the element rectangles from that layout.
// widthPx and heightPx are the viewport in CSS pixels.
// Linked style sheets and images are not fetched.
func Render(ctx context.Context, source []byte, widthPx, heightPx int) (*Frame, error) {
	if err := validateRenderInputs(ctx, source, widthPx, heightPx); err != nil {
		return nil, err
	}

	doc, err := blinkhtml.Parse(source)
	if err != nil {
		return nil, fmt.Errorf("screen: parse: %w", err)
	}

	styled, err := blinkcss.Apply(ctx, doc, blinkcss.Options{
		WidthPx:          widthPx,
		HeightPx:         heightPx,
		ViewportWidthPt:  0,
		ViewportHeightPt: 0,
		Media:            "screen",
		Extra:            nil,
		Focus:            "",
		Hover:            "",
		Active:           "",
		RestrictNetwork:  false,
		BaseURL:          "",
		Fetch:            nil,
		FontPaths:        nil,
		PageBoxViewport:  nil,
		Log:              nil,
	})
	if err != nil {
		return nil, fmt.Errorf("screen: css: %w", err)
	}

	display, err := blinklayout.DisplayListOptions(ctx, styled, hostOptions)
	if err != nil {
		return nil, fmt.Errorf("screen: layout: %w", err)
	}
	defer display.Release()

	var paintOpts bitmap.PaintOptions

	img, err := bitmap.PaintWithOptions(ctx, display, paintOpts)
	if err != nil {
		return nil, fmt.Errorf("screen: paint: %w", err)
	}

	if img == nil {
		return nil, errNoImage
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("screen: png: %w", err)
	}

	bounds := img.Bounds()

	return &Frame{
		PNG:    buf.Bytes(),
		Boxes:  boxesFrom(display.Boxes),
		Width:  bounds.Dx(),
		Height: bounds.Dy(),
	}, nil
}

func validateRenderInputs(ctx context.Context, source []byte, widthPx, heightPx int) error {
	if ctx == nil {
		return ErrNilContext
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("screen: context: %w", err)
	}

	if strings.TrimSpace(string(source)) == "" {
		return ErrEmptyHTML
	}

	if widthPx <= 0 || heightPx <= 0 {
		return ErrBadSize
	}

	return nil
}

func boxesFrom(src []blinklayout.Box) []Box {
	boxes := make([]Box, len(src))
	for idx, item := range src {
		boxes[idx] = Box{
			ID:     item.ID,
			Tag:    item.Tag,
			Action: item.Action,
			Text:   item.Text,
			X:      item.X,
			Y:      item.Y,
			W:      item.W,
			H:      item.H,
		}
	}

	return boxes
}
