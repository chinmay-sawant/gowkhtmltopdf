package pdfpaint

import blinklayout "github.com/chinmay-sawant/blinkless/layout"

// copyBlinklessTextFill carries the gradient that paints the glyphs of a text
// op (fill-image, or background-clip: text). Blinkless hands it out as an image
// op in canvas points; the painter wants it relative to the run's origin, so it
// follows the text through pagination.
func copyBlinklessTextFill(operation *Op, src *blinklayout.DisplayOp) {
	img, ok := src.TextFillImage()
	if !ok || img.IsJPEG {
		return
	}

	data, width, height := img.ImageBytes()
	operation.detachExtra().TextFill = &TextFill{
		Image: data, ImgW: width, ImgH: height,
		X: img.X - src.X, Y: img.Y - src.Y, W: img.W, H: img.H,
		FlatClear: 1 - src.TextFlatAlpha(),
	}
}
