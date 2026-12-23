package pdf

import (
	"image"
	"image/color"
	"testing"
)

// The soft mask carries the alpha, so the color samples must not be multiplied
// by it too.
func TestImagePixelsKeepStraightColor(t *testing.T) {
	t.Parallel()

	half := color.NRGBA{R: 255, A: 128}
	straight := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	straight.SetNRGBA(0, 0, half)

	premultiplied := image.NewRGBA(straight.Rect)
	premultiplied.Set(0, 0, half)

	for _, img := range []image.Image{straight, premultiplied} {
		rgba := make([]byte, rgbChannels)
		if src, ok := img.(*image.NRGBA); ok {
			renderNRGBAPixels(src, src.Rect, rgba, false)
		} else {
			renderGenericPixels(img, img.Bounds(), rgba, false)
		}

		if rgba[0] < 254 || rgba[1] != 0 || rgba[2] != 0 {
			t.Errorf("%T: stored color %v, want full red", img, rgba)
		}
	}
}
