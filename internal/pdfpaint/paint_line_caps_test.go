package pdfpaint

import (
	"bytes"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// TestDrawLineRuleEndsUseButtCap: a column rule stroke must stop at the ends
// of its path, while a border line keeps the square cap that fills corners.
func TestDrawLineRuleEndsUseButtCap(t *testing.T) {
	t.Parallel()

	paint := func(inset uint8) []byte {
		content := pdf.NewContent()
		line := Op{Kind: OpLine, X: 10, Y: 10, H: 40, Width: 8, R: 1, LineInset: inset}
		drawLine(content, &line, 0, 800, PaintOptions{}, 842)

		return content.Bytes()
	}

	if got := paint(0); !bytes.Contains(got, []byte("2 J")) {
		t.Fatalf("border line lost its square cap: %s", got)
	}

	if got := paint(LineInsetCaps); bytes.Contains(got, []byte("2 J")) {
		t.Fatalf("rule line projects past its ends: %s", got)
	}
}
