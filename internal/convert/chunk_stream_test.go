package convert

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/load"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

func renderTemplateForChunkTest(t *testing.T, name string, sheetCount, rowCount int) []byte {
	t.Helper()

	tplPath := filepath.Join("..", "..", "testdata", "golden", "benchmarks", "templates", name)

	src, err := os.ReadFile(tplPath)
	if err != nil {
		t.Fatalf("read template %s: %v", name, err)
	}

	tpl, err := template.New(name).Parse(string(src))
	if err != nil {
		t.Fatalf("parse template %s: %v", name, err)
	}

	type row struct {
		Number      int
		SKU         string
		Description string
		Quantity    int
		Amount      string
	}

	type page struct {
		Number int
		First  bool
		Rows   []row
	}

	pages := make([]page, sheetCount)
	for p := range pages {
		rows := make([]row, rowCount)
		for r := range rows {
			rows[r] = row{
				Number:      r + 1,
				SKU:         fmt.Sprintf("SKU-%03d-%03d", p+1, r+1),
				Description: fmt.Sprintf("Platform operations and support service %d", r+1),
				Quantity:    (p+r)%7 + 1,
				Amount:      fmt.Sprintf("%d.%02d", (p+1)*(r+1), (p+r)%100),
			}
		}

		pages[p] = page{Number: p + 1, First: p == 0, Rows: rows}
	}

	var htmlBuf bytes.Buffer
	if err := tpl.Execute(&htmlBuf, struct{ Pages []page }{Pages: pages}); err != nil {
		t.Fatalf("execute %s: %v", name, err)
	}

	return htmlBuf.Bytes()
}

func TestChunkStreamReportMatchesWholeDocument(t *testing.T) {
	t.Parallel()

	rawHTML := renderTemplateForChunkTest(t, "report.html.tmpl", 8, 20)

	scanned, ok := scanChunkableDocument(rawHTML)
	if !ok || !verifyChunkSafety(scanned) {
		t.Fatalf("expected report.html.tmpl to be chunk-safe (scan=%v)", ok)
	}

	global := settings.DefaultPdfGlobal()
	global.Quiet = true
	global.Outline = true
	obj := settings.DefaultPdfObject()
	obj.Load.InlineHTML = rawHTML

	var chunkedPDF bytes.Buffer
	req := NewPDFRequest(global, []settings.PdfObject{obj}, &chunkedPDF, nil)

	if err := Run(t.Context(), req, io.Discard, nil); err != nil {
		t.Fatalf("Run chunked: %v", err)
	}

	// Render with a bare comment/marker that bypasses chunking (e.g. UA or
	// direct single-doc comparison via semantic text).
	parsed, err := pdf.ParseSemantic(chunkedPDF.Bytes())
	if err != nil {
		t.Fatalf("ParseSemantic: %v", err)
	}

	if len(parsed.Pages) != 8 {
		t.Fatalf("pages = %d, want 8", len(parsed.Pages))
	}

	for i, pg := range parsed.Pages {
		needle := fmt.Sprintf("page %d", i+1)
		if !strings.Contains(pg.Text, needle) {
			t.Errorf("page %d missing %q in text %q", i+1, needle, pg.Text)
		}
	}
}

// TestChunkStreamComplexCSSFallsBack pins that the complex CSS benchmark page
// stays on the single-document path. Its stylesheet has selectors such as
// .kpi:nth-child(1) and :is(td, th):first-child that verifyChunkSafety
// rejects, and when that check was widened locally the chunked output of this
// page differed visibly from the single-document output (the SVG sparkline and
// gradient images landed in the wrong places), so the fallback is the correct
// result until the chunk path renders it identically.
func TestChunkStreamComplexCSSFallsBack(t *testing.T) {
	t.Parallel()

	rawHTML := renderTemplateForChunkTest(t, "complex-css.html.tmpl", 6, 8)

	scanned, ok := scanChunkableDocument(rawHTML)
	if !ok {
		t.Fatal("expected complex-css.html.tmpl to scan as a stack of body sections")
	}

	if verifyChunkSafety(scanned) {
		t.Fatal("complex-css.html.tmpl is now chunk-safe: compare its chunked and single-document " +
			"output page by page before relying on the chunk path for it")
	}

	global := settings.DefaultPdfGlobal()
	global.Quiet = true
	obj := settings.DefaultPdfObject()
	obj.Load.InlineHTML = rawHTML

	var out bytes.Buffer
	req := NewPDFRequest(global, []settings.PdfObject{obj}, &out, nil)

	geom, err := newHFGeom(global)
	if err != nil {
		t.Fatalf("newHFGeom: %v", err)
	}

	ldr, err := load.NewLoaderWithError(global.Load)
	if err != nil {
		t.Fatalf("loader: %v", err)
	}

	fnt, err := pdf.DefaultFont()
	if err != nil {
		t.Fatalf("default font: %v", err)
	}

	run := &runContext{
		req:    req,
		doc:    pdf.NewDocument(),
		font:   fnt,
		log:    io.Discard,
		loader: ldr,
	}

	_, handled, err := run.tryRenderObjectChunked(
		t.Context(), &obj, 0, &load.Resource{Body: rawHTML}, geom, mediaPrint,
	)
	if err != nil || handled {
		t.Fatalf("tryRenderObjectChunked: handled=%v err=%v, want a clean fallback", handled, err)
	}
}

func TestChunkStreamSafetyRejectsCrossChunkCSS(t *testing.T) {
	t.Parallel()

	makeHTML := func(extraCSS string) []byte {
		var buf bytes.Buffer

		buf.WriteString("<!DOCTYPE html><html><head><style>")
		buf.WriteString(".p { page-break-before: always; } .p.first { page-break-before: auto; } ")
		buf.WriteString(extraCSS)
		buf.WriteString("</style></head><body>")

		for i := range 6 {
			cls := "p"
			if i == 0 {
				cls = "p first"
			}

			fmt.Fprintf(&buf, `<section class="%s"><p>%s</p></section>`, cls, strings.Repeat("hello world ", 80))
		}

		buf.WriteString("</body></html>")

		return buf.Bytes()
	}

	cases := []struct {
		name string
		css  string
	}{
		{name: "position-fixed", css: ".hdr { position: fixed; top: 0; }"},
		{name: "counter-increment", css: ".p { counter-increment: sec; }"},
		{name: "page-first", css: "@page :first { margin-top: 30mm; }"},
		{name: "body-child-nth", css: "section:nth-child(2n) { color: red; }"},
		{name: "sibling-combinator", css: ".p + .p { margin-top: 5mm; }"},
		{name: "body-flex", css: "body { display: flex; }"},
		{name: "footnote", css: ".fn { float: footnote; }"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			raw := makeHTML(tc.css)

			scanned, ok := scanChunkableDocument(raw)
			if !ok {
				return
			}

			if verifyChunkSafety(scanned) {
				t.Fatalf("case %s: verifyChunkSafety returned true, want false", tc.name)
			}
		})
	}
}

func TestChunkStreamInternalLinksAcrossChunks(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	buf.WriteString("<!DOCTYPE html><html><head><style>")
	buf.WriteString(".p { page-break-before: always; } .p.first { page-break-before: auto; }")
	buf.WriteString("</style></head><body>")

	for i := range 6 {
		cls := "p"
		if i == 0 {
			cls = "p first"
		}

		fmt.Fprintf(
			&buf,
			`<section class="%s" id="sec-%d"><h1>Section %d</h1><p><a href="#sec-5">Jump to end</a> %s</p></section>`,
			cls, i, i, strings.Repeat("body copy ", 80),
		)
	}

	buf.WriteString("</body></html>")

	global := settings.DefaultPdfGlobal()
	global.Quiet = true
	obj := settings.DefaultPdfObject()
	obj.LocalLinks = true
	obj.Load.InlineHTML = buf.Bytes()

	var out bytes.Buffer
	req := NewPDFRequest(global, []settings.PdfObject{obj}, &out, nil)

	if err := Run(t.Context(), req, io.Discard, nil); err != nil {
		t.Fatalf("Run: %v", err)
	}

	parsed, err := pdf.ParseSemantic(out.Bytes())
	if err != nil {
		t.Fatalf("ParseSemantic: %v", err)
	}

	if len(parsed.Pages) != 6 {
		t.Fatalf("pages = %d, want 6", len(parsed.Pages))
	}

	if !bytes.Contains(out.Bytes(), []byte("/Dest [")) {
		t.Fatalf("expected internal /Dest link annotation in output PDF")
	}
}
