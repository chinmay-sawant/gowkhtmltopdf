package pdfpaint

import (
	"bytes"
	"strings"
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

func TestResultFromBlinklessPaintsMultiPageVectorPDF(t *testing.T) {
	t.Parallel()

	src := `<!DOCTYPE html><html><head><style>
		body { margin: 0; font-size: 12pt; }
		.p1 { height: 220pt; background: #e8eef8; border: 2px solid #1f4b99; }
		.p2 { page-break-before: always; padding: 8pt; }
	</style></head><body>
		<div class="p1"><p>Blinkless Page One</p></div>
		<div class="p2"><p>Blinkless Page Two</p></div>
	</body></html>`

	display := blinklessBridgeTestDisplay(t, src)
	defer display.Release()

	res, err := ResultFromBlinkless(display)
	if err != nil {
		t.Fatalf("ResultFromBlinkless: %v", err)
	}

	pdfDoc := pdf.NewDocument()

	opts := PaintOptions{
		PageWidth:    300,
		PageHeight:   300,
		MarginTop:    20,
		MarginRight:  20,
		MarginBottom: 20,
		MarginLeft:   20,
	}
	if err := PaintContext(t.Context(), pdfDoc, res, opts); err != nil {
		t.Fatalf("PaintContext: %v", err)
	}

	var buf bytes.Buffer
	if err := pdfDoc.Write(&buf); err != nil {
		t.Fatalf("pdfDoc.Write: %v", err)
	}

	sem, err := pdf.ParseSemantic(buf.Bytes())
	if err != nil {
		t.Fatalf("pdf.ParseSemantic: %v", err)
	}

	if len(sem.Pages) != 2 {
		t.Fatalf("page count = %d, want 2", len(sem.Pages))
	}

	if !strings.Contains(sem.Pages[0].Text, "Blinkless Page One") {
		t.Errorf("page 1 text = %q, want %q", sem.Pages[0].Text, "Blinkless Page One")
	}

	if !strings.Contains(sem.Pages[1].Text, "Blinkless Page Two") {
		t.Errorf("page 2 text = %q, want %q", sem.Pages[1].Text, "Blinkless Page Two")
	}
}

func blinklessBridgeTestDisplay(t *testing.T, src string) *blinklayout.Display {
	t.Helper()

	doc, err := blinkhtml.Parse([]byte(src))
	if err != nil {
		t.Fatalf("blinkhtml.Parse: %v", err)
	}

	styled, err := blinkcss.Apply(t.Context(), doc, blinkcss.Options{
		WidthPx:  400,
		HeightPx: 400,
		Media:    "print",
	})
	if err != nil {
		t.Fatalf("blinkcss.Apply: %v", err)
	}

	display, err := blinklayout.DisplayListOptions(t.Context(), styled, blinklayout.Options{
		IncludePagination: true,
	})
	if err != nil {
		t.Fatalf("blinklayout.DisplayListOptions: %v", err)
	}

	return display
}
