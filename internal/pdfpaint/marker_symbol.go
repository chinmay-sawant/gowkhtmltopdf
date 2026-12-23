package pdfpaint

import (
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// markerShape returns the fill or stroke that draws a disc, circle or square
// list marker. The geometry is Blinkless's, shared with image output. The op
// stays an OpBullet until it is drawn, so pagination treats it as before.
func markerShape(paintOp *Op) (Op, bool) {
	if paintOp.Kind != OpBullet {
		return Op{}, false //nolint:exhaustruct // unused
	}

	source := blinklayout.DisplayOp{ //nolint:exhaustruct // only the marker geometry is read
		Kind: blinklayout.DisplayOpBullet, Text: paintOp.Text,
		X: paintOp.X, Y: paintOp.Y, W: paintOp.W, H: paintOp.H, Width: paintOp.Width,
	}

	drawn, ok := source.MarkerShape()
	if !ok {
		return Op{}, false //nolint:exhaustruct // unused
	}

	shape := *paintOp
	shape.Kind = convertBlinklessKind(drawn.Kind)
	shape.X, shape.Y, shape.W, shape.H = drawn.X, drawn.Y, drawn.W, drawn.H
	shape.Width, shape.Radius = drawn.Width, drawn.Radius

	return shape, true
}

func (p *pagePainter) drawMarkerShape(shape *Op, target *pdf.Content) {
	// Hidden text under a filtered picture: a shape has no invisible form.
	if shape.opExtra != nil && shape.invisible {
		return
	}

	if shape.Kind == OpStrokeRect {
		drawStroke(target, shape, p.pageN, p.contentH, p.opts, p.pageH)

		return
	}

	drawFill(target, shape, p.pageN, p.contentH, p.opts, p.pageH)
}
