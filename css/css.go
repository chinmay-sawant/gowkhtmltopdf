package css

import (
	"context"
	"fmt"
	"strings"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pubstate"
)

func registerStyled() {
	pubstate.RegisterStyled(func(doc any) (pubstate.Styled, bool) {
		styled, ok := doc.(*Document)
		if !ok || styled == nil || styled.doc == nil {
			return pubstate.Styled{}, false //nolint:exhaustruct // the document is not styled
		}

		return pubstate.Styled{
			Doc:      styled.doc,
			Media:    styled.media,
			WidthPx:  styled.widthPx,
			HeightPx: styled.heightPx,
			Focus:    styled.focus,
			Hover:    styled.hover,
			Active:   styled.active,
		}, true
	})
}

// Sheet is one parsed stylesheet.
type Sheet struct {
	sheet *blinkcss.Sheet
}

// Document is one HTML tree plus the stylesheets that apply to it.
type Document struct {
	doc      *blinkcss.Document
	media    string
	widthPx  int
	heightPx int
	focus    string
	hover    string
	active   string
}

// Options selects the viewport and any stylesheets beyond the document.
// WidthPx and HeightPx are CSS pixels. Media is "screen" or "print".
// An empty Media means screen. Extra sheets are applied after the
// document's own style elements.
type Options struct {
	WidthPx  int
	HeightPx int
	Media    string
	Extra    []*Sheet
	// Focus, Hover, and Active carry the ids of the focused, hovered, and
	// pressed elements for the stateful pseudo-classes. Empty means none.
	Focus  string
	Hover  string
	Active string
}

// Parse parses one stylesheet.
func Parse(source string) (*Sheet, error) {
	sheet, err := blinkcss.Parse(source)
	if err != nil {
		return nil, fmt.Errorf("css: parse: %w", err)
	}

	if sheet == nil {
		return nil, errEmptySheet
	}

	return &Sheet{sheet: sheet}, nil
}

// Apply collects the document's style elements and the extra sheets.
// The returned document is what layout.Lay places. The HTML tree is the
// one html.Parse produced.
func Apply(ctx context.Context, doc *html.Document, opts Options) (*Document, error) {
	registerStyled()

	if err := validateApplyInputs(ctx, doc, opts); err != nil {
		return nil, err
	}

	kind, err := mediaKind(opts.Media)
	if err != nil {
		return nil, err
	}

	blinkDoc := pubstate.HTMLDoc(doc)
	if blinkDoc == nil {
		return nil, errUnreadable
	}

	extra, err := unpackExtraSheets(opts.Extra)
	if err != nil {
		return nil, err
	}

	styled, err := blinkcss.Apply(ctx, blinkDoc, blinkcss.Options{
		WidthPx:          opts.WidthPx,
		HeightPx:         opts.HeightPx,
		ViewportWidthPt:  0,
		ViewportHeightPt: 0,
		Media:            kind,
		Extra:            extra,
		Focus:            opts.Focus,
		Hover:            opts.Hover,
		Active:           opts.Active,
		RestrictNetwork:  false,
		BaseURL:          "",
		Fetch:            nil,
		FontPaths:        nil,
		PageBoxViewport:  nil,
		Log:              nil,
	})
	if err != nil {
		return nil, fmt.Errorf("css: apply: %w", err)
	}

	return &Document{
		doc:      styled,
		media:    kind,
		widthPx:  opts.WidthPx,
		heightPx: opts.HeightPx,
		focus:    opts.Focus,
		hover:    opts.Hover,
		active:   opts.Active,
	}, nil
}

func validateApplyInputs(ctx context.Context, doc *html.Document, opts Options) error {
	if ctx == nil {
		return ErrNilContext
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("css: context: %w", err)
	}

	if doc == nil {
		return ErrNilDocument
	}

	if opts.WidthPx <= 0 || opts.HeightPx <= 0 {
		return ErrBadSize
	}

	return nil
}

func mediaKind(media string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(media)) {
	case "", "screen":
		return "screen", nil
	case "print":
		return "print", nil
	default:
		return "", fmt.Errorf("%w: %q", ErrBadMedia, media)
	}
}

func unpackExtraSheets(extra []*Sheet) ([]*blinkcss.Sheet, error) {
	if len(extra) == 0 {
		return nil, nil
	}

	out := make([]*blinkcss.Sheet, 0, len(extra))

	for _, sheet := range extra {
		if sheet == nil || sheet.sheet == nil {
			return nil, errNilSheet
		}

		out = append(out, sheet.sheet)
	}

	return out, nil
}
