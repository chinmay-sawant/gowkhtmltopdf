package pdfpaint

import (
	"bytes"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// The canvas background color covers the page content box of every page, below
// and around the body, as Chrome prints it.
func TestCanvasColorCoversEveryPage(t *testing.T) {
	t.Parallel()

	res := paginatedResult(t, `<html><body style="margin:20px;background:#f00">`+
		`<div style="height:900px"></div><p>end</p></body></html>`)
	doc := pdf.NewDocument()
	doc.SetCompression(false)

	err := Paint(doc, res, PaintOptions{
		PageWidth: 470, PageHeight: footerContentH + 20,
		MarginTop: 10, MarginBottom: 10, MarginLeft: 10, MarginRight: 10,
	})
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := doc.Write(&out); err != nil {
		t.Fatal(err)
	}

	pages := doc.PageCount()
	full := "10 10 450 " // content box origin and width

	if got := strings.Count(out.String(), full); pages < 2 || got != pages {
		t.Errorf("%d full-width canvas fills on %d pages\n%s", got, pages, out.String()[:1500])
	}

	if got := strings.Count(out.String(), "1 0 0 rg"); got != pages {
		t.Errorf("red filled %d times, want once per page (%d)", got, pages)
	}
}
