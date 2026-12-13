package layout

import (
	"context"
	"fmt"
	"image"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/imageout"
	ilayout "github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pubstate"
	"github.com/chinmay-sawant/skialess/bitmap"
)

// ptToPx converts a layout point to one CSS pixel at zoom 1.
const ptToPx = 96.0 / 72.0

// Box is one element border box in CSS pixels.
// Action is the data-action attribute. Text is the descendant text.
type Box struct {
	ID     string
	Tag    string
	Action string
	Text   string
	X      float64
	Y      float64
	W      float64
	H      float64
}

// Result is one placement and the picture painted from it.
type Result struct {
	img    image.Image
	boxes  []Box
	width  int
	height int
}

// Options carries the optional inputs a placement can use beyond the styled
// document itself.
type Options struct {
	// Images returns encoded image bytes (PNG, JPEG, or SVG) for one source,
	// such as an <img src> value or a CSS background-image url(...) target.
	// Nil means no source resolves, so image paint is skipped.
	Images func(src string) ([]byte, error)
}

// Lay places doc and paints the picture from that same placement.
func Lay(ctx context.Context, doc *css.Document) (*Result, error) {
	return LayOptions(ctx, doc, Options{Images: nil})
}

// LayOptions is Lay with the optional image resolver.
func LayOptions(ctx context.Context, doc *css.Document, options Options) (*Result, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("layout: context: %w", err)
	}

	styled, ok := pubstate.StyledOf(doc)
	if !ok {
		return nil, ErrNilDocument
	}

	img, err := paintStyled(ctx, styled, options)
	if err != nil {
		return nil, err
	}

	//nolint:exhaustruct // fixed viewport, backgrounds on, no crop, no smart width
	res, err := imageout.LayoutResult(ctx, styled.Root, imageout.RenderOptions{
		Width:      styled.WidthPx,
		Height:     styled.HeightPx,
		Sheets:     styled.Sheets,
		Media:      styled.Media,
		Background: true,
		Registry:   styled.Registry,
		State:      styled.State,
		Images:     options.Images,
	})
	if err != nil {
		return nil, fmt.Errorf("layout: place: %w", err)
	}

	bounds := img.Bounds()

	return &Result{
		img:    img,
		boxes:  boxesFrom(ilayout.PlacedElements(res)),
		width:  bounds.Dx(),
		height: bounds.Dy(),
	}, nil
}

func paintStyled(ctx context.Context, styled pubstate.Styled, options Options) (image.Image, error) {
	blinkDoc, err := blinkhtml.Parse(styled.Source)
	if err != nil {
		return nil, fmt.Errorf("layout: parse: %w", err)
	}

	extraSheets, err := parseExtraSheets(styled.ExtraCSS)
	if err != nil {
		return nil, err
	}

	blinkStyled, err := blinkcss.Apply(ctx, blinkDoc, blinkcss.Options{
		WidthPx:         styled.WidthPx,
		HeightPx:        styled.HeightPx,
		Media:           styled.Media,
		Extra:           extraSheets,
		Focus:           styled.State.Focus,
		Hover:           styled.State.Hover,
		Active:          styled.State.Active,
		RestrictNetwork: false,
		BaseURL:         "",
		Fetch:           nil,
		FontPaths:       nil,
	})
	if err != nil {
		return nil, fmt.Errorf("layout: css: %w", err)
	}

	display, err := blinklayout.DisplayListOptions(ctx, blinkStyled, blinklayout.Options{
		Images:       options.Images,
		RetainState:  false,
		CullWindow:   nil,
		Zoom:         0,
		NoBackground: false,
	})
	if err != nil {
		return nil, fmt.Errorf("layout: place: %w", err)
	}
	defer display.Release()

	var paintOpts bitmap.PaintOptions

	img, err := bitmap.PaintWithOptions(ctx, display, paintOpts)
	if err != nil {
		return nil, fmt.Errorf("layout: paint: %w", err)
	}

	if img == nil {
		return nil, errNoImage
	}

	return img, nil
}

func parseExtraSheets(sources []string) ([]*blinkcss.Sheet, error) {
	if len(sources) == 0 {
		return nil, nil
	}

	sheets := make([]*blinkcss.Sheet, 0, len(sources))

	for _, source := range sources {
		parsed, err := blinkcss.Parse(source)
		if err != nil {
			return nil, fmt.Errorf("layout: css parse: %w", err)
		}

		sheets = append(sheets, parsed)
	}

	return sheets, nil
}

// Image returns the painted picture.
func (r *Result) Image() image.Image {
	if r == nil {
		return nil
	}

	return r.img
}

// Boxes returns the element boxes. The slice is the one Lay built.
func (r *Result) Boxes() []Box {
	if r == nil {
		return nil
	}

	return r.boxes
}

// Size returns the picture size in pixels.
func (r *Result) Size() (int, int) {
	if r == nil {
		return 0, 0
	}

	return r.width, r.height
}

func boxesFrom(placed []ilayout.PlacedElement) []Box {
	boxes := make([]Box, len(placed))

	for i, item := range placed {
		boxes[i] = Box{
			ID:     item.ID,
			Tag:    item.Tag,
			Action: item.Action,
			Text:   item.Text,
			X:      item.X * ptToPx,
			Y:      item.Y * ptToPx,
			W:      item.W * ptToPx,
			H:      item.H * ptToPx,
		}
	}

	return boxes
}
