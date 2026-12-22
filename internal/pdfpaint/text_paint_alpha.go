package pdfpaint

// textPaintAlphas returns the fill and outline alpha of one text run, and
// whether they differ from the op's own constant alpha (element opacity times
// color alpha), which the page painter has already set.
func textPaintAlphas(paintOp *Op) (float64, float64, bool) {
	current := pdfPaintOpacity(paintOp, true)
	element := pdfPaintOpacity(paintOp, false)
	fill := current

	if image, ok := paintOp.TextFillImageValue(); ok && image.FlatClear > 0 {
		fill = element * (1 - image.FlatClear)
	}

	// An outline has its own alpha, without the fill's. Fake bold is not an
	// outline and follows the fill.
	stroke := fill
	if _, _, ok := paintOp.TextStroke(); ok {
		stroke = element * (1 - paintOp.opExtra.TextStrokeClear)
	}

	return fill, stroke, fill != current || stroke != current
}
