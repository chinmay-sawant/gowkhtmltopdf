package pdfpaint

import (
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// uprightText reports a vertical run whose glyphs stand upright. X is the
// column baseline, Y the top of the run and W its length.
func (op Op) uprightText() bool {
	return op.opExtra != nil && op.opExtra.UprightText
}

// verticalForm reports a rune whose glyph already sits where vertical text
// wants it.
func (op Op) verticalForm(char rune) bool {
	return op.opExtra != nil && op.opExtra.VerticalForm != nil && op.opExtra.VerticalForm(char)
}

// copyUprightText marks operation as an upright run. Its Font is the face of
// vertical glyph forms the engine chose (CSS vertical text, OpenType vert).
func copyUprightText(operation *Op, src *blinklayout.DisplayOp) {
	extra := operation.detachExtra()
	extra.UprightText = true

	if src.Font != nil {
		extra.VerticalForm = src.Font.HasVerticalForm
	}
}

// showUprightText draws the glyphs of an upright run down its column, in
// reading order, inside the text object drawTextRun opened.
func showUprightText(
	chld *pdf.Content, paintOp *Op, text string, pageIdx int, contentH float64, opts PaintOptions, pageH, skew float64,
) {
	if paintOp.Font == nil {
		return
	}

	glyphs := blinklayout.UprightGlyphs(text, paintOp.X, paintOp.Y, paintOp.W, paintOp.Size,
		int(paintOp.Font.Ascent()), int(paintOp.Font.Descent()),
		func(char rune) float64 { return paintOp.Font.AdvanceInPoints(char, paintOp.Size) },
		paintOp.verticalForm)

	chld.SetCharSpacing(0)

	for _, glyph := range glyphs {
		posX, posY := canvasToPDF(glyph.X, glyph.Y, pageIdx, contentH, opts, pageH)
		chld.TextMatrix(1, 0, skew, 1, posX, posY)
		chld.TextShowLanguageFeatures(glyph.Text, paintOp.TextLanguage(), paintOp.FontFeatures())
	}
}
