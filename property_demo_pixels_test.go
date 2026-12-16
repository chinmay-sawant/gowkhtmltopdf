package gowkhtmltopdf_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"testing"

	gowkhtmltopdf "github.com/chinmay-sawant/gowkhtmltopdf"
)

// Pixel-level checks behind the pending rows of the CSS property demo
// sheets (testdata/properties). Each helper renders a small snippet with the
// image engine and measures it, so a visual "looks the same" doubt becomes a
// number. shape-rendering (528), text-spacing (589) and text-spacing-trim
// (590) are not here: the image engine ignores them, and their PDF-path
// proofs live in internal/convert (TestPrintSVGPaintShapeRendering and the
// text-spacing tests).

func propPixels(t *testing.T, body string) image.Image {
	t.Helper()

	allow := true
	doc := &gowkhtmltopdf.ImageDocument{
		Source:          gowkhtmltopdf.HTML([]byte(`<!doctype html><meta charset="utf-8"><body style="margin:0;background:#fff">` + body)),
		Width:           400,
		Format:          "png",
		AllowLocalFiles: allow,
		FontPaths:       []string{"testdata/fonts/implemented-audit"},
	}

	raw, err := doc.Image(context.Background())
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	return img
}

// inkBox returns the bounding box of non-white pixels.
func inkBox(img image.Image) image.Rectangle {
	b := img.Bounds()
	box := image.Rectangle{Min: b.Max, Max: b.Min}

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r>>8 > 245 && g>>8 > 245 && bl>>8 > 245 {
				continue
			}

			if x < box.Min.X {
				box.Min.X = x
			}

			if y < box.Min.Y {
				box.Min.Y = y
			}

			if x+1 > box.Max.X {
				box.Max.X = x + 1
			}

			if y+1 > box.Max.Y {
				box.Max.Y = y + 1
			}
		}
	}

	return box
}

func samePixels(a, b image.Image) bool {
	return fmt.Sprint(a.Bounds()) == fmt.Sprint(b.Bounds()) && bytes.Equal(pixBytes(a), pixBytes(b))
}

func pixBytes(img image.Image) []byte {
	var buf bytes.Buffer

	_ = png.Encode(&buf, img)

	return buf.Bytes()
}

func TestPropDemoTextEmphasis580(t *testing.T) {
	mark := func(style string) image.Image {
		return propPixels(t, `<div style="font-size:40px;line-height:80px;padding-left:10px"><span style="text-emphasis-style:`+style+`">Mm</span></div>`)
	}
	tri, dot := mark("filled triangle"), mark("filled circle")
	t.Logf("triangle box=%v circle box=%v", inkBox(tri), inkBox(dot))

	if samePixels(tri, dot) {
		t.Fatal("filled triangle marks are pixel-identical to filled circle marks")
	}
}

func TestPropDemoTextRendering587(t *testing.T) {
	r := func(v string) image.Image {
		return propPixels(t, `<div style="font-size:22px;text-rendering:`+v+`">ffi office</div>`)
	}
	if samePixels(r("optimizeLegibility"), r("optimizeSpeed")) {
		t.Error("text-rendering hints produce pixel-identical text")
	}
}

func TestPropDemoDashJustify539(t *testing.T) {
	r := func(extra string) image.Image {
		return propPixels(t, `<svg width="120" height="38" viewBox="0 0 120 38"><rect x="10" y="7" width="100" height="24" style="`+extra+`stroke:#1f4b99;stroke-width:3;stroke-dasharray:7 4;fill:none;"/></svg>`)
	}
	stretch, plain := r("stroke-dash-justify:stretch;"), r("")
	t.Logf("identical=%v", samePixels(stretch, plain))

	if samePixels(stretch, plain) {
		t.Error("stroke-dash-justify:stretch left the dash pattern unchanged")
	}
}
