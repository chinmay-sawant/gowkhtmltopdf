package gowkhtmltopdf

import (
	"bytes"
	"encoding/base64"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

func invoiceSource(t *testing.T) []byte {
	t.Helper()

	source, err := os.ReadFile("testdata/blinkless/invoice.html")
	if err != nil {
		t.Fatal(err)
	}

	return source
}

func invoicePDF(t *testing.T, source []byte) ([]byte, *pdf.SemanticDoc) {
	t.Helper()

	doc := NewDocument(Page{Source: HTML(source)})
	off := false
	doc.Compression = &off
	doc.SmartShrinking = &off

	data, err := doc.PDF(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	parsed, err := pdf.ParseSemantic(data)
	if err != nil {
		t.Fatal(err)
	}

	return data, parsed
}

func TestBlinklessInvoicePDF(t *testing.T) {
	t.Parallel()

	source := invoiceSource(t)
	data, parsed := invoicePDF(t, source)

	if len(parsed.Pages) != 2 || !strings.Contains(parsed.Pages[0].Text, "Total 42") ||
		!strings.Contains(parsed.Pages[1].Text, "Details 96") || !bytes.Contains(data, []byte("/FontFile2")) {
		t.Fatalf("invoice pages: %+v", parsed.Pages)
	}

	links := parsed.Pages[1].Annots
	if len(links) != 1 || links[0].URI != "https://example.org/invoice/96" {
		t.Fatalf("receipt link: %+v", links)
	}

	_, control := invoicePDF(t, bytes.Replace(source, []byte("page: details"), nil, 1))
	if len(control.Pages) != 1 {
		t.Errorf("without named page: got %d pages", len(control.Pages))
	}
}

func TestInvoicePaintControls(t *testing.T) {
	t.Parallel()

	source := invoiceSource(t)
	data, _ := invoicePDF(t, source)

	for _, testCase := range []struct{ remove, before, after string }{
		{"all: unset", "1 0 0 rg", "0.086 0.29 0.502 rg"},
		{"-webkit-background-clip: content-box", "12 793.89 84 36 re", "18 799.89 72 24 re"},
	} {
		control, _ := invoicePDF(t, bytes.Replace(source, []byte(testCase.remove), nil, 1))
		if !bytes.Contains(control, []byte(testCase.before)) || bytes.Contains(data, []byte(testCase.before)) ||
			!bytes.Contains(data, []byte(testCase.after)) {
			t.Errorf("expected %q to change %q to %q", testCase.remove, testCase.before, testCase.after)
		}
	}
}

func TestBlinklessInvoiceDisplay(t *testing.T) {
	t.Parallel()

	tree, err := blinkhtml.Parse(invoiceSource(t))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := blinkcss.Apply(t.Context(), tree, blinkcss.Options{Media: "print", WidthPx: 762, HeightPx: 1091})
	if err != nil {
		t.Fatal(err)
	}

	display, err := blinklayout.DisplayList(t.Context(), styled)
	if err != nil {
		t.Fatal(err)
	}
	defer display.Release()

	stamp, receipt, total := invoiceOps(display)
	if display.PointsPerPixel != 0.75 || !stamp || !receipt || !total {
		t.Fatalf("stamp=%t receipt=%t total=%t points/px=%g", stamp, receipt, total, display.PointsPerPixel)
	}
}

func invoiceOps(display *blinklayout.Display) (bool, bool, bool) {
	var stamp, receipt, total bool

	for _, idx := range display.Order {
		operation := display.Ops[idx]

		if operation.Kind == blinklayout.DisplayOpFillRect {
			stamp = [4]float64{operation.X, operation.Y, operation.W, operation.H} ==
				[4]float64{6, 6, 72, 24} && display.OpOwners[idx] >= 0
		}

		if operation.LinkURI() == "https://example.org/invoice/96" {
			receipt = operation.W > 0 && operation.H > 0
		}

		if operation.Text == "Total 42" {
			total = operation.Kind == blinklayout.DisplayOpText
		}
	}

	return stamp, receipt, total
}

func TestInvoiceImageClip(t *testing.T) {
	t.Parallel()

	var doc ImageDocument
	doc.Source = HTML(invoiceSource(t))
	doc.Width, doc.Height, doc.Format = 320, 240, "png"

	data, err := doc.Image(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	gold := color.RGBA{R: 255, G: 204, A: 255}

	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 240 ||
		color.RGBAModel.Convert(img.At(3, 3)) != white || color.RGBAModel.Convert(img.At(64, 36)) != gold {
		t.Fatalf("bounds=%v padding=%v content=%v", img.Bounds(), img.At(3, 3), img.At(64, 36))
	}
}

func TestWebkitBackgroundImagePDF(t *testing.T) {
	t.Parallel()

	logo, err := os.ReadFile("testdata/golden/logo.png")
	if err != nil {
		t.Fatal(err)
	}

	source := `<!DOCTYPE html><style>@page {margin:12pt;size:A4} body {margin:0}
	div {width:80pt;height:60pt;padding:10pt;background-repeat:no-repeat;
	background-image:url(data:image/png;base64,` + base64.StdEncoding.EncodeToString(logo) + `);
	-webkit-background-origin:content-box;-webkit-background-size:30pt 20pt}
	</style><div></div>`
	data, _ := invoicePDF(t, []byte(source))

	if !bytes.Contains(data, []byte("30 0 0 20 22 799.89 cm")) {
		t.Fatal("missing 30 by 20 point image at the padded content origin")
	}

	for _, decl := range []string{"-webkit-background-origin:content-box;", "-webkit-background-size:30pt 20pt"} {
		control, _ := invoicePDF(t, []byte(strings.Replace(source, decl, "", 1)))
		if bytes.Contains(control, []byte("30 0 0 20 22 799.89 cm")) {
			t.Errorf("removing %q did not change image placement", decl)
		}
	}
}
