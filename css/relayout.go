package css

import (
	"context"
	"fmt"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
)

// Relayout restyles doc for a new viewport and pointer state without
// reparsing the HTML or the stylesheet text. It shares doc's tree, which must
// not change between Apply and Relayout, and reuses its parsed sheets and
// font registry inside Blinkless.
//
// Use the result for the next layout and hit test. A source or theme change
// needs a fresh Apply, because Relayout keeps doc's tree and extra sheets. A
// nil doc returns ErrNilDocument and a non-positive size returns ErrBadSize.
func Relayout(
	ctx context.Context, doc *Document,
	width, height int, focus, hover, active string,
) (*Document, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("css: context: %w", err)
	}

	if doc == nil {
		return nil, ErrNilDocument
	}

	if width <= 0 || height <= 0 {
		return nil, ErrBadSize
	}

	if doc.doc == nil {
		return nil, errUnreadable
	}

	next, err := blinkcss.Relayout(ctx, doc.doc, width, height, focus, hover, active)
	if err != nil {
		return nil, fmt.Errorf("css: relayout: %w", err)
	}

	return &Document{
		doc:      next,
		media:    doc.media,
		widthPx:  width,
		heightPx: height,
		focus:    focus,
		hover:    hover,
		active:   active,
	}, nil
}
