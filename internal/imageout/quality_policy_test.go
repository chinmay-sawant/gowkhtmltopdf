package imageout

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func nrgbaAt(img image.Image, x, y int) color.NRGBA {
	c, _ := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)

	return c
}

func channelDelta(a, b uint8) int {
	if a > b {
		return int(a) - int(b)
	}

	return int(b) - int(a)
}

func TestThinBordersPaintContinuousEdge(t *testing.T) {
	t.Parallel()

	src := `<html><body style="margin:0;background:#ffffff">` +
		`<div style="margin:10px;width:100px;height:40px;border:1px solid #000000;box-sizing:border-box"></div>` +
		`</body></html>`

	img, err := RenderHTML(t.Context(), []byte(src), RenderOptions{
		Width: 140, Height: 70, Background: true,
	})
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}

	inkedCols := 0

	for index := range 97 {
		x := index + 12
		c := nrgbaAt(img, x, 10)

		if c.R < 200 && c.G < 200 && c.B < 200 {
			inkedCols++
		}
	}

	if inkedCols < 90 {
		t.Fatalf("top 1px border inked %d/97 columns, want continuous edge", inkedCols)
	}
}

func TestRoundedBorderArcPaintsAndOutsideCornerStaysClear(t *testing.T) {
	t.Parallel()

	src := `<html><body style="margin:0;background:#ffffff">` +
		`<div style="margin:10px;width:100px;height:60px;border:2px solid #0000ff;` +
		`border-radius:16px;box-sizing:border-box"></div>` +
		`</body></html>`

	img, err := RenderHTML(t.Context(), []byte(src), RenderOptions{
		Width: 140, Height: 90, Background: true,
	})
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}

	// Outer corner (10,10) sits outside the 16px rounded corner and must stay white.
	corner := nrgbaAt(img, 10, 10)
	if corner.R < 245 || corner.G < 245 || corner.B < 245 {
		t.Fatalf("outside rounded corner (10,10) = %+v, want white", corner)
	}

	// Top midpoint (60,10) must be painted blue.
	topMid := nrgbaAt(img, 60, 10)
	if topMid.B < 180 || topMid.R > 80 {
		t.Fatalf("top border midpoint (60,10) = %+v, want blue", topMid)
	}
}

func TestTranslucentFillCompositesToExpectedChannel(t *testing.T) {
	t.Parallel()

	src := `<html><body style="margin:0;background:#ffffff">` +
		`<div style="width:80px;height:60px;background:rgba(255,0,0,0.5)"></div>` +
		`</body></html>`

	img, err := RenderHTML(t.Context(), []byte(src), RenderOptions{
		Width: 100, Height: 80, Background: true,
	})
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}

	got := nrgbaAt(img, 40, 30)
	if channelDelta(got.R, 255) > 2 || channelDelta(got.G, 128) > 3 || channelDelta(got.B, 128) > 3 || got.A != 255 {
		t.Fatalf("50%% red over white = %+v, want ~(255,128,128,255)", got)
	}
}

func TestTransformedOpsLandAtExpectedCanvasPositions(t *testing.T) {
	t.Parallel()

	src := `<html><body style="margin:0;background:#ffffff">` +
		`<div style="width:40px;height:40px;background:#00aa00;transform:translate(50px, 20px)"></div>` +
		`</body></html>`

	img, err := RenderHTML(t.Context(), []byte(src), RenderOptions{
		Width: 120, Height: 80, Background: true,
	})
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}

	orig := nrgbaAt(img, 10, 10)
	if orig.R < 245 || orig.G < 245 || orig.B < 245 {
		t.Fatalf("origin (10,10) = %+v, want white (box translated away)", orig)
	}

	moved := nrgbaAt(img, 70, 40)
	if moved.G < 150 || moved.R > 20 || moved.B > 20 {
		t.Fatalf("translated box center (70,40) = %+v, want green", moved)
	}
}

func TestTransparentRasterKeepsUnpaintedAlphaZeroThroughPNG(t *testing.T) {
	t.Parallel()

	src := `<html><body style="margin:0">` +
		`<div style="width:30px;height:30px;background:#ff0000"></div>` +
		`</body></html>`

	img, err := RenderHTML(t.Context(), []byte(src), RenderOptions{
		Width: 80, Height: 60, Background: true, Transparent: true,
	})
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}

	raw, err := encode(img, formatPNG, 0, false)
	if err != nil {
		t.Fatalf("encode PNG: %v", err)
	}

	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}

	if got := nrgbaAt(decoded, 60, 40); got.A != 0 {
		t.Fatalf("unpainted pixel (60,40) = %+v, want alpha 0", got)
	}

	if got := nrgbaAt(decoded, 15, 15); got.R < 240 || got.A != 255 {
		t.Fatalf("painted pixel (15,15) = %+v, want opaque red", got)
	}
}
