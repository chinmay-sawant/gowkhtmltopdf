package imageout

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/bitmap"
)

// image-rendering: pixelated and crisp-edges scale a small image with
// nearest-neighbor, so a scaled-up 2x2 checker keeps exactly two colors, while
// auto smooths the edges and produces blended colors.
func TestImageRenderingPixelatedKeepsHardPixels(t *testing.T) {
	t.Parallel()

	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	blue, gold := color.NRGBA{31, 75, 153, 255}, color.NRGBA{242, 183, 5, 255}
	src.SetNRGBA(0, 0, blue)
	src.SetNRGBA(1, 1, blue)
	src.SetNRGBA(1, 0, gold)
	src.SetNRGBA(0, 1, gold)

	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}

	for _, mode := range []string{"pixelated", "crisp-edges"} {
		if got := countRenderedImageColors(t, buf.Bytes(), mode); got != 2 {
			t.Errorf("%s colors = %d, want 2 hard pixels", mode, got)
		}
	}

	if got := countRenderedImageColors(t, buf.Bytes(), "auto"); got <= 2 {
		t.Errorf("auto colors = %d, want blended edge colors", got)
	}
}

func countRenderedImageColors(t *testing.T, imageData []byte, rendering string) int {
	t.Helper()

	page := `<!DOCTYPE html><body style="margin:0"><img src="a.png" width="40" height="40" ` +
		`style="image-rendering:` + rendering + `"></body>`
	doc, err := blinkhtml.Parse([]byte(page))

	if err != nil {
		t.Fatal(err)
	}

	styled, err := blinkcss.Apply(t.Context(), doc, blinkcss.Options{WidthPx: 60, HeightPx: 60, Media: "screen"})
	if err != nil {
		t.Fatal(err)
	}

	display, err := blinklayout.DisplayListOptions(t.Context(), styled, blinklayout.Options{
		Images: func(string) ([]byte, error) { return imageData, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer display.Release()

	img, err := bitmap.Paint(display)
	if err != nil {
		t.Fatal(err)
	}

	seen := map[[3]uint32]bool{}

	for y := range 40 {
		for x := range 40 {
			red, green, blue, _ := img.At(x, y).RGBA()
			seen[[3]uint32{red >> 8, green >> 8, blue >> 8}] = true
		}
	}

	return len(seen)
}
