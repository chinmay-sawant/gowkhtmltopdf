package layout

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

func TestClipOpToPaintAreaCropsImagePixels(t *testing.T) {
	t.Parallel()

	src := image.NewNRGBA(image.Rect(0, 0, 100, 20))
	yellow := color.NRGBA{R: 0xf2, G: 0xb7, B: 0x05, A: 0xff}

	for y := range 20 {
		for x := range 50 {
			src.SetNRGBA(x, y, yellow)
		}
	}

	op := Op{
		Kind: OpImage,
		X:    0,
		Y:    0,
		W:    100,
		H:    20,
	}
	op.setImage(clipTestPNGBytes(t, src), 100, 20, "")

	clipOpToPaintArea(&op, clipRect{x: 60, y: 0, w: 40, h: 20})

	if op.X != 60 || op.Y != 0 || op.W != 40 || op.H != 20 {
		t.Fatalf("clipped rect = (%g,%g %gx%g), want (60,0 40x20)", op.X, op.Y, op.W, op.H)
	}

	decoded, err := decodeImageBytes(op.Image)
	if err != nil {
		t.Fatalf("decode cropped image: %v", err)
	}

	got := toNRGBA(decoded)
	if got.Bounds().Dx() != 40 || got.Bounds().Dy() != 20 {
		t.Fatalf("cropped dimensions = %dx%d, want 40x20", got.Bounds().Dx(), got.Bounds().Dy())
	}

	requireClipPixelsTransparent(t, got)
}

func clipTestPNGBytes(t *testing.T, src image.Image) []byte {
	t.Helper()

	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	return buf.Bytes()
}

func requireClipPixelsTransparent(t *testing.T, got *image.NRGBA) {
	t.Helper()

	for y := range got.Bounds().Dy() {
		for x := range got.Bounds().Dx() {
			if px := got.NRGBAAt(x, y); px.A != 0 {
				t.Fatalf("unexpected non-transparent pixel at (%d,%d): %+v", x, y, px)
			}
		}
	}
}

func TestClipBorderOpsPreservesExactVisualGap(t *testing.T) {
	t.Parallel()

	const (
		posX, posY   = 10.0, 10.0
		boxW, boxH   = 100.0, 40.0
		strokeW      = 3.0
		gapStartPt   = 20.0
		gapLenPt     = 12.0
		coordEpsilon = 1e-6
	)

	ops := []Op{
		{Kind: OpLine, X: posX, Y: posY, W: boxW, H: 0, Width: strokeW},
		{Kind: OpLine, X: posX + boxW, Y: posY, W: 0, H: boxH, Width: strokeW},
		{Kind: OpLine, X: posX, Y: posY + boxH, W: boxW, H: 0, Width: strokeW},
		{Kind: OpLine, X: posX, Y: posY, W: 0, H: boxH, Width: strokeW},
	}

	style := ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}
	values := BorderClipStyle{Block: "20pt 12pt"}

	got := ClipBorderOps(ops, values, &style, posX, posY, boxW, boxH)

	var topSegs []Op

	for _, op := range got {
		if op.Kind != OpLine {
			continue
		}

		if op.LineInset == 0 {
			t.Fatalf("clipped box border line missing LineInset: %+v", op)
		}

		if op.H == 0 && math.Abs(op.Y-posY) <= coordEpsilon {
			topSegs = append(topSegs, op)
		}
	}

	if len(topSegs) != 2 {
		t.Fatalf("top segment count = %d, want 2 (%+v)", len(topSegs), topSegs)
	}

	requireBorderClipVisualGap(t, topSegs, posX, gapStartPt, gapLenPt, coordEpsilon)
}

func requireBorderClipVisualGap(
	t *testing.T,
	topSegs []Op,
	posX, gapStartPt, gapLenPt, coordEpsilon float64,
) {
	t.Helper()

	x0, _, w0, _, sw0 := topSegs[0].PaintLineGeometry()
	x1, _, seg1W, seg1H, sw1 := topSegs[1].PaintLineGeometry()

	if seg1H != 0 || seg1W <= 0 {
		t.Errorf("seg1 painted size = %gx%g, want a positive-width horizontal segment", seg1W, seg1H)
	}

	// drawLine uses square caps extending sw/2 past each painted endpoint.
	seg0VisualEnd := x0 + w0 + sw0/2
	seg1VisualStart := x1 - sw1/2
	visualGap := seg1VisualStart - seg0VisualEnd

	if math.Abs(seg0VisualEnd-(posX+gapStartPt)) > coordEpsilon {
		t.Errorf("seg0 visual end = %g, want %g", seg0VisualEnd, posX+gapStartPt)
	}

	if math.Abs(seg1VisualStart-(posX+gapStartPt+gapLenPt)) > coordEpsilon {
		t.Errorf("seg1 visual start = %g, want %g", seg1VisualStart, posX+gapStartPt+gapLenPt)
	}

	if math.Abs(visualGap-gapLenPt) > coordEpsilon {
		t.Errorf("visual gap = %g, want %g", visualGap, gapLenPt)
	}
}
