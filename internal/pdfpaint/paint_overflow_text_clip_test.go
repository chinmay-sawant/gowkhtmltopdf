package pdfpaint

import (
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// TestStraddlingTextIsClippedToItsBox: a line half outside an overflow:hidden
// box used to be painted whole, across the border.
func TestStraddlingTextIsClippedToItsBox(t *testing.T) {
	t.Parallel()

	const boxBottom = 22.5 // 30px

	res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px;line-height:20px">`+
		`<div style="height:30px;width:200px;overflow:hidden">first<br>second</div></body></html>`)

	for idx := range res.Ops {
		paintOp := &res.Ops[idx]
		if paintOp.Kind != OpText || paintOp.Text != "second" {
			continue
		}

		_, clipY, _, clipH, ok := paintOp.textClip()
		if !ok || clipY+clipH > boxBottom+layoutEpsilon {
			t.Fatalf("clip bottom = %.2f (set %v), want %.2f", clipY+clipH, ok, boxBottom)
		}

		content := pdf.NewContent()
		drawText(content, paintOp, 0, footerContentH, PaintOptions{}, footerContentH, "F1")

		if stream := string(content.Bytes()); !strings.Contains(stream, "re\nW n\n") {
			t.Errorf("no clip path around the straddling line:\n%s", stream)
		}

		return
	}

	t.Fatal("straddling line not painted")
}
