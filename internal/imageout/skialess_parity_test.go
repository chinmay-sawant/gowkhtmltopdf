package imageout_test

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	bcss "github.com/chinmay-sawant/blinkless/css"
	bhtml "github.com/chinmay-sawant/blinkless/html"
	blayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/imageout"
	"github.com/chinmay-sawant/skialess/bitmap"
)

type parityProbe struct {
	name string
	x, y int
	want color.RGBA
}

func paintBlinklessSkialessRGBA(t *testing.T, source string, width, height int) *image.RGBA {
	t.Helper()

	ctx := t.Context()

	doc, err := bhtml.Parse([]byte(source))
	if err != nil {
		t.Fatalf("blinkless html.Parse: %v", err)
	}

	styled, err := bcss.Apply(ctx, doc, bcss.Options{
		WidthPx:  width,
		HeightPx: height,
		Media:    "screen",
	})
	if err != nil {
		t.Fatalf("blinkless css.Apply: %v", err)
	}

	display, err := blayout.DisplayListOptions(ctx, styled, blayout.Options{})
	if err != nil {
		t.Fatalf("blinkless DisplayListOptions: %v", err)
	}

	painted, err := bitmap.Paint(display)
	if err != nil {
		t.Fatalf("skialess bitmap.Paint: %v", err)
	}

	if painted == nil {
		t.Fatal("skialess bitmap.Paint returned nil image")
	}

	bounds := painted.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(rgba, rgba.Bounds(), painted, bounds.Min, draw.Src)

	return rgba
}

func TestBlinklessSkialessBitmapCrossValidation(t *testing.T) {
	t.Parallel()

	const (
		width  = 120
		height = 80
	)

	source := `<html><body style="margin:0;background:#ffffff">` +
		`<div style="width:60px;height:40px;background:#ff0000;border:4px solid #0000ff;box-sizing:border-box"></div>` +
		`<div style="width:60px;height:40px;background:#00ff00;opacity:0.5"></div>` +
		`</body></html>`

	skialessRGBA := paintBlinklessSkialessRGBA(t, source, width, height)

	localImg, err := imageout.RenderHTML(t.Context(), []byte(source), imageout.RenderOptions{
		Width:      width,
		Height:     height,
		Background: true,
	})
	if err != nil {
		t.Fatalf("imageout.RenderHTML: %v", err)
	}

	assertProbeParity(t, skialessRGBA, localImg, parityProbes())
	assertOpacityParity(t, skialessRGBA, localImg)
}

func parityProbes() []parityProbe {
	return []parityProbe{
		{name: "border blue", x: 1, y: 20, want: color.RGBA{R: 0, G: 0, B: 255, A: 255}},
		{name: "fill red", x: 20, y: 20, want: color.RGBA{R: 255, G: 0, B: 0, A: 255}},
		{name: "outside white", x: 90, y: 20, want: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
	}
}

func assertProbeParity(t *testing.T, skialess *image.RGBA, local image.Image, probes []parityProbe) {
	t.Helper()

	for _, probe := range probes {
		gotSkialess := skialess.RGBAAt(probe.x, probe.y)
		if gotSkialess != probe.want {
			t.Errorf("%s: skialess pixel(%d,%d) = %+v, want %+v",
				probe.name, probe.x, probe.y, gotSkialess, probe.want)
		}

		gotLocal, _ := color.RGBAModel.Convert(local.At(probe.x, probe.y)).(color.RGBA)
		if gotLocal != gotSkialess {
			t.Errorf("%s: parity mismatch at (%d,%d): local=%+v skialess=%+v",
				probe.name, probe.x, probe.y, gotLocal, gotSkialess)
		}
	}
}

func assertOpacityParity(t *testing.T, skialess *image.RGBA, local image.Image) {
	t.Helper()
	// Verify semi-transparent green over white composited consistently in both engines.
	gotAlphaSkialess := skialess.RGBAAt(20, 60)
	gotAlphaLocal, _ := color.RGBAModel.Convert(local.At(20, 60)).(color.RGBA)

	diff := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}

		return int(b - a)
	}

	if diff(gotAlphaSkialess.R, gotAlphaLocal.R) > 2 ||
		diff(gotAlphaSkialess.G, gotAlphaLocal.G) > 2 ||
		diff(gotAlphaSkialess.B, gotAlphaLocal.B) > 2 {
		t.Errorf("opacity green mismatch: local=%+v skialess=%+v", gotAlphaLocal, gotAlphaSkialess)
	}
}
