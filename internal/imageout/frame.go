package imageout

import (
	"context"
	"fmt"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// LayoutResult lays out root and returns the display list without
// rasterizing it. It is the shared front half of RenderLayout and of the
// public layout.DisplayList entry, so both paths build an identical placement
// before either one paints.
func LayoutResult(ctx context.Context, root *html.Node, opts RenderOptions) (*layout.Result, error) {
	if root == nil {
		return nil, errNilRoot
	}

	if err := opts.Validate(); err != nil {
		return nil, err
	}

	if ctx == nil {
		return nil, errNilContext
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("imageout: context: %w", err)
	}

	font := opts.Font
	if font == nil {
		var err error

		font, err = pdf.DefaultFont()
		if err != nil {
			return nil, fmt.Errorf("imageout: default font: %w", err)
		}
	}

	return layoutResult(ctx, root, opts, font)
}
