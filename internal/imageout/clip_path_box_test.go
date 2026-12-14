package imageout

import (
	"image/color"
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/bitmap"
)

// paintPixels lays page out and returns a pixel reader over the painted bitmap.
func paintPixels(t *testing.T, page string, w, h int) func(x, y int) color.NRGBA {
	t.Helper()

	ctx := t.Context()

	doc, err := blinkhtml.Parse([]byte(page))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := blinkcss.Apply(ctx, doc, blinkcss.Options{WidthPx: w, HeightPx: h, Media: "screen"})
	if err != nil {
		t.Fatal(err)
	}

	display, err := blinklayout.DisplayListOptions(ctx, styled, blinklayout.Options{})
	if err != nil {
		t.Fatal(err)
	}

	img, err := bitmap.Paint(display)
	if err != nil {
		t.Fatal(err)
	}

	return func(x, y int) color.NRGBA {
		pixel, ok := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
		if !ok {
			t.Fatalf("pixel at (%d,%d) did not convert to NRGBA", x, y)
		}

		return pixel
	}
}

// clip-path clips a solid-color box with a border, not only a raster
// background: outside the triangle the page shows through.
func TestClipPathClipsSolidBox(t *testing.T) {
	t.Parallel()

	px := paintPixels(t, `<body style="margin:0;background:#fff"><div style="width:100px;height:80px;`+
		`background:#1f4b99;border:6px solid #e4572e;box-sizing:border-box;`+
		`clip-path:polygon(50% 0,100% 100%,0 100%)"></div></body>`, 120, 100)

	if got := px(4, 4); got.R < 240 || got.G < 240 || got.B < 240 {
		t.Errorf("top-left corner outside the triangle = %+v, want the white page", got)
	}

	if got := px(50, 60); got.B < 120 || got.R > 80 {
		t.Errorf("inside the triangle = %+v, want the blue background", got)
	}
}

// inset(... round r) rounds the corners of a solid box.
func TestClipPathInsetRound(t *testing.T) {
	t.Parallel()

	px := paintPixels(t, `<body style="margin:0;background:#fff"><div style="width:100px;height:60px;`+
		`background:#1f4b99;clip-path:inset(0 round 24px)"></div></body>`, 120, 80)

	if got := px(1, 1); got.R < 240 {
		t.Errorf("rounded corner = %+v, want the white page", got)
	}

	if got := px(50, 30); got.B < 120 || got.R > 80 {
		t.Errorf("centre = %+v, want blue", got)
	}
}

// clip-path also clips the text and children of the box.
func TestClipPathClipsChildren(t *testing.T) {
	t.Parallel()

	px := paintPixels(t, `<body style="margin:0;background:#fff"><div style="width:100px;height:60px;`+
		`clip-path:circle(20px at 50% 50%)">`+
		`<div style="width:100px;height:60px;background:#1f4b99"></div></div></body>`, 120, 80)

	if got := px(2, 2); got.R < 240 {
		t.Errorf("child painted outside the circle: %+v", got)
	}

	if got := px(50, 30); got.B < 120 || got.R > 80 {
		t.Errorf("child centre = %+v, want blue", got)
	}
}
