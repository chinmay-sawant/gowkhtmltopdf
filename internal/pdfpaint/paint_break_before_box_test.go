package pdfpaint

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
)

// An image that opens a padded box and does not fit the page takes the box's
// top padding to the next page, as Chrome does.
func TestPushedImageKeepsContainerPadding(t *testing.T) {
	t.Parallel()

	const padding = 60.0

	res := imageResult(t, fmt.Sprintf(`<!DOCTYPE html><html><body style="margin:0">`+
		`<div style="height:%.2fpt"></div><section style="padding-top:%.0fpt;background:#eee">`+
		`<img style="display:block;width:100pt;height:200pt" src="a.png"></section></body></html>`,
		float64(footerContentH)-100, padding))

	want := float64(footerContentH) + padding

	for _, paintOp := range res.Ops {
		if paintOp.Kind == OpImage {
			if math.Abs(paintOp.Y-want) > 0.5 {
				t.Fatalf("image at y=%.2f, want %.2f", paintOp.Y, want)
			}

			return
		}
	}

	t.Fatal("no image op")
}

// imageResult is paginatedResult with every image source resolving to a PNG.
func imageResult(t *testing.T, src string) *Result {
	t.Helper()

	var pixel bytes.Buffer
	if err := png.Encode(&pixel, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatalf("png: %v", err)
	}

	doc, err := blinkhtml.Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	styled, err := blinkcss.Apply(t.Context(), doc, blinkcss.Options{WidthPx: 600, HeightPx: 533, Media: "print"})
	if err != nil {
		t.Fatalf("css: %v", err)
	}

	collector := NewBlinklessCollector()

	display, err := blinklayout.DisplayListOptions(t.Context(), styled, blinklayout.Options{
		IncludePagination: true, SkipBoxes: true, PaginationVisitor: collector.Visit,
		Images: func(string) ([]byte, error) { return pixel.Bytes(), nil },
	})
	if err != nil {
		t.Fatalf("display: %v", err)
	}

	t.Cleanup(display.Release)

	res, err := ResultFromBlinklessCollected(display, collector)
	if err != nil {
		t.Fatalf("bridge: %v", err)
	}

	if err := paginateOps(t.Context(), res, footerContentH); err != nil {
		t.Fatalf("paginate: %v", err)
	}

	return res
}
