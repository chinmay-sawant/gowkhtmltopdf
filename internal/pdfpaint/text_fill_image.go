package pdfpaint

// fill-image on HTML text (CSS Fill and Stroke 3), mirroring upstream
// Blinkless text_fill.go: an OpText carries the paint itself. A CSS
// gradient rides on the op as a TextFill: a PNG of the gradient stretched
// over the run's glyph box (ascent above the baseline to descent below).
// The PDF painter draws the glyphs as a clip (render mode 7) over that
// image; the run's flat color stays painted underneath as the fallback
// behind transparent stops. The rectangle is per run, so each line
// fragment gets a whole gradient (upstream fill-break: clone); the
// bounding-box and slice groupings upstream needs are not ported. Plain
// color and url() layers keep their existing paths (fill-color alias for
// colors, SVG bake for shapes) and do not attach here.

// TextFill is a gradient image that paints the glyphs of one text op.
//
// Image is the encoded PNG of the gradient. X, Y, W and H are the
// rectangle it covers, in canvas points relative to the op's own X and Y
// (Y is the baseline): the glyph box of the run.
type TextFill struct {
	Image      []byte
	ImgW, ImgH int
	X, Y, W, H float64
	// FlatClear is 1 minus the alpha of the run color painted underneath, so
	// 0 is opaque. The gradient itself is faded by element opacity only.
	FlatClear float64
}

// TextFillImageValue returns the fill-image gradient payload of a text op,
// or false when the run has none.
func (op Op) TextFillImageValue() (*TextFill, bool) {
	if op.opExtra == nil || op.opExtra.TextFill == nil {
		return nil, false
	}

	return op.opExtra.TextFill, true
}

// withTextFillImage records a gradient fill-image on one text run. A run
// with no gradient layer, a degenerate glyph box, or a quarter-turned
// rotation (whose rectangle the local painter cannot turn with the
// glyphs) is returned unchanged and keeps its flat color. scaleFactor
// rescales ascent and descent for synthesized small caps and position
// adjustments, matching the painted size.
