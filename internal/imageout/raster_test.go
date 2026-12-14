package imageout

import (
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

//nolint:cyclop // fixture setup and display-list probe intentionally stay together
func TestFixture56UsesRoundedTopOverlayGeometry(t *testing.T) {
	t.Parallel()

	base := filepath.Join("..", "..", "testdata", "golden")

	htmlData, err := os.ReadFile(filepath.Join(base, "fixture-56-architecture-diagram.html"))
	if err != nil {
		t.Fatal(err)
	}

	cssData, err := os.ReadFile(filepath.Join(base, "fixture-56-architecture-diagram.css"))
	if err != nil {
		t.Fatal(err)
	}

	doc, err := blinkhtml.Parse(htmlData)
	if err != nil {
		t.Fatal(err)
	}

	sheet, err := blinkcss.Parse(string(cssData))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := blinkcss.Apply(t.Context(), doc, blinkcss.Options{
		WidthPx:  1024,
		HeightPx: 1024,
		Media:    "screen",
		Extra:    []*blinkcss.Sheet{sheet},
	})
	if err != nil {
		t.Fatal(err)
	}

	disp, err := blinklayout.DisplayListOptions(t.Context(), styled, blinklayout.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer disp.Release()

	overlays := 0

	for _, op := range disp.Ops {
		if op.Kind == blinklayout.DisplayOpStrokeRect && op.StrokeMask == 1 && op.Radius > 0 {
			overlays++
		}
	}

	if overlays == 0 {
		t.Fatal("fixture 56 emitted no rounded top StrokeMask overlays")
	}
}

func TestRenderContextHonorsCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := RenderHTML(ctx, []byte(`<html><body><p>cancel me</p></body></html>`), RenderOptions{Width: 200})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RenderHTML error = %v, want context.Canceled", err)
	}
}

func TestTTFRasterAntiAliased(t *testing.T) {
	t.Parallel()

	src := []byte(`<html><body><h1>Acme Widgets</h1><p>Invoice line item spacing.</p></body></html>`)

	img, err := RenderHTML(t.Context(), src, RenderOptions{
		Width: 400, Background: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Count unique colors: 5x7 bitmap had ~few solid colors; AA TTF has many.
	seen := map[color.Color]struct{}{}

	b := img.Bounds()
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for pixelX := b.Min.X; pixelX < b.Max.X; pixelX++ {
			seen[img.At(pixelX, py)] = struct{}{}
			if len(seen) > 40 {
				return
			}
		}
	}

	if len(seen) < 10 {
		t.Errorf("unique colors = %d, want >= 10 (AA TTF text)", len(seen))
	}
}

// inkSpan returns the min/max X of painted (non-white) pixels.
func inkSpan(img image.Image) (int, int) {
	b := img.Bounds()
	minX, maxX := b.Max.X, b.Min.X

	for py := b.Min.Y; py < b.Max.Y; py++ {
		for pixelX := b.Min.X; pixelX < b.Max.X; pixelX++ {
			r, g, bl, _ := img.At(pixelX, py).RGBA()
			if r < 0xf000 || g < 0xf000 || bl < 0xf000 {
				if pixelX < minX {
					minX = pixelX
				}

				if pixelX > maxX {
					maxX = pixelX
				}
			}
		}
	}

	return minX, maxX
}

func TestTTFAdvanceMatchesLayoutWidth(t *testing.T) {
	t.Parallel()

	face, err := pdf.DefaultFont()
	if err != nil {
		t.Fatal(err)
	}

	sample := "Acme"

	var layoutW float64
	for _, r := range sample {
		layoutW += face.AdvanceInPoints(r, 12)
	}

	imgW := layoutW * ptToPx
	if imgW < 10 || imgW > 200 {
		t.Fatalf("unexpected width scale %v", imgW)
	}

	htmlSrc := `<html><body style="margin:0;padding:0"><p style="margin:0;font-size:12pt">` +
		sample + `</p></body></html>`

	img, err := RenderHTML(t.Context(), []byte(htmlSrc), RenderOptions{
		Width: 200, SmartWidth: false, Background: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	minX, maxX := inkSpan(img)
	if maxX <= minX {
		t.Fatal("no ink found")
	}

	span := float64(maxX - minX)
	if span < imgW*0.4 || span > imgW*2.5 {
		t.Errorf("ink span %v vs advance-based %v", span, imgW)
	}
}
