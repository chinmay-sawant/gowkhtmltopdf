package imageout

import (
	"bytes"
	"context"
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

	colors := func(rendering string) int {
		page := `<!DOCTYPE html><body style="margin:0"><img src="a.png" width="40" height="40" ` +
			`style="image-rendering:` + rendering + `"></body>`

		ctx := context.Background()

		doc, err := blinkhtml.Parse([]byte(page))
		if err != nil {
			t.Fatal(err)
		}

		styled, err := blinkcss.Apply(ctx, doc, blinkcss.Options{WidthPx: 60, HeightPx: 60, Media: "screen"})
		if err != nil {
			t.Fatal(err)
		}

		display, err := blinklayout.DisplayListOptions(ctx, styled, blinklayout.Options{
			Images: func(string) ([]byte, error) { return buf.Bytes(), nil },
		})
		if err != nil {
			t.Fatal(err)
		}

		img, err := bitmap.Paint(display)
		if err != nil {
			t.Fatal(err)
		}

		seen := map[color.NRGBA]bool{}

		for y := 0; y < 40; y++ {
			for x := 0; x < 40; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				seen[color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}] = true
			}
		}

		return len(seen)
	}

	if got := colors("pixelated"); got != 2 {
		t.Errorf("pixelated colors = %d, want 2 hard pixels", got)
	}

	if got := colors("crisp-edges"); got != 2 {
		t.Errorf("crisp-edges colors = %d, want 2", got)
	}

	if got := colors("auto"); got <= 2 {
		t.Errorf("auto colors = %d, want blended edge colors", got)
	}
}
