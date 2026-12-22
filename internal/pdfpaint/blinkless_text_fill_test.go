package pdfpaint

import (
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// background-clip: text with a transparent fill paints the gradient through
// the glyphs, so the bridge must carry it from the Blinkless op.
func TestBlinklessTextFillGradientBridged(t *testing.T) {
	t.Parallel()

	res := paginatedResult(t, `<html><body><div style="font-size:30px;`+
		`background:linear-gradient(135deg,#fff2cb,#aa7c11);-webkit-background-clip:text;`+
		`-webkit-text-fill-color:transparent">ALEXANDRIA</div></body></html>`)

	for i := range res.Ops {
		op := &res.Ops[i]
		if !strings.Contains(op.Text, "ALEXANDRIA") {
			continue
		}

		fill, ok := op.TextFillImageValue()
		if !ok || len(fill.Image) == 0 || fill.W <= 0 || fill.H <= 0 {
			t.Fatalf("text op has no gradient fill: %+v", fill)
		}

		// The rectangle is relative to the baseline origin of the run.
		if fill.Y >= 0 || fill.Y+fill.H <= 0 {
			t.Errorf("fill rect y=%.1f h=%.1f does not straddle the baseline", fill.Y, fill.H)
		}

		t.Logf("color %v %v %v alpha %v opacity %v", op.R, op.G, op.B, op.Alpha, op.Opacity())

		return
	}

	t.Fatal("no text op")
}

// The glyph clip of a gradient fill takes effect at ET, so the render mode
// must not switch back to 0 inside the text object.
func TestTextFillClipKeepsRenderModeUntilET(t *testing.T) {
	t.Parallel()

	content := pdf.NewContent()
	op := &Op{Kind: OpText, Text: "A", Size: 12}
	drawTextRun(content, op, 0, 700, PaintOptions{}, 842, "F0", true)

	stream := string(content.Bytes())
	_, after, found := strings.Cut(stream, "7 Tr")
	body, _, _ := strings.Cut(after, "ET")

	if !found || strings.Contains(body, " Tr") {
		t.Errorf("render mode changes between the glyphs and ET:\n%s", stream)
	}
}
