package gowkhtmltopdf_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"testing"

	gowkhtmltopdf "github.com/chinmay-sawant/gowkhtmltopdf"
)

// Pixel-level checks behind the pending rows of the CSS property demo
// sheets (testdata/properties). Each helper renders a small snippet with the
// image engine and measures it, so a visual "looks the same" doubt becomes a
// number.

func propPixels(t *testing.T, body string) image.Image {
	t.Helper()

	return propPixelsZoom(t, body, 0)
}

func propPixelsZoom(t *testing.T, body string, zoom float64) image.Image {
	t.Helper()

	allow := true
	doc := &gowkhtmltopdf.ImageDocument{
		Source: gowkhtmltopdf.HTML([]byte(
			`<!doctype html><meta charset="utf-8"><body style="margin:0;background:#fff">` + body)),
		Width:           400,
		Format:          "png",
		Zoom:            zoom,
		AllowLocalFiles: allow,
		FontPaths:       []string{"testdata/fonts/implemented-audit"},
	}

	raw, err := doc.Image(t.Context())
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
	t.Parallel()

	mark := func(style string) image.Image {
		return propPixels(t, `<div style="font-size:40px;line-height:80px;padding-left:10px">`+
			`<span style="text-emphasis-style:`+style+`">Mm</span></div>`)
	}
	tri, dot := mark("filled triangle"), mark("filled circle")
	t.Logf("triangle box=%v circle box=%v", inkBox(tri), inkBox(dot))

	if samePixels(tri, dot) {
		t.Fatal("filled triangle marks are pixel-identical to filled circle marks")
	}
}

func TestPropDemoTextRendering587(t *testing.T) {
	t.Parallel()

	r := func(v string) image.Image {
		return propPixels(t, `<div style="font-size:22px;text-rendering:`+v+`">ffi office</div>`)
	}
	if samePixels(r("optimizeLegibility"), r("optimizeSpeed")) {
		t.Error("text-rendering hints produce pixel-identical text")
	}
}

func TestPropDemoDashJustify539(t *testing.T) {
	t.Parallel()

	r := func(extra string) image.Image {
		return propPixels(t, `<svg width="120" height="38" viewBox="0 0 120 38">`+
			`<rect x="10" y="7" width="100" height="24" style="`+extra+
			`stroke:#1f4b99;stroke-width:3;stroke-dasharray:7 4;fill:none;"/></svg>`)
	}
	stretch, plain := r("stroke-dash-justify:stretch;"), r("")
	t.Logf("identical=%v", samePixels(stretch, plain))

	if samePixels(stretch, plain) {
		t.Error("stroke-dash-justify:stretch left the dash pattern unchanged")
	}
}

// partialPixels counts blended pixels: those more than 12 levels away from
// both white and the solid fill, so colour rounding does not count.
func partialPixels(img image.Image) int {
	near := func(v uint32, want int) bool {
		d := int(v>>8) - want
		if d < 0 {
			d = -d
		}

		return d <= 12
	}

	n := 0
	b := img.Bounds()

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			white := near(r, 255) && near(g, 255) && near(bl, 255)
			solid := near(r, 0x1f) && near(g, 0x4b) && near(bl, 0x99)

			if !white && !solid {
				n++
			}
		}
	}

	return n
}

func TestPropDemoShapeRendering528(t *testing.T) {
	t.Parallel()

	tri := func(mode string) image.Image {
		return propPixels(t, `<svg width="120" height="64" viewBox="0 0 120 64">`+
			`<polygon points="8,58 112,40 30,6" style="shape-rendering:`+mode+`;fill:#1f4b99;"/></svg>`)
	}

	crisp, smooth := partialPixels(tri("crispEdges")), partialPixels(tri("geometricPrecision"))
	if crisp != 0 || smooth < 20 {
		t.Errorf("crispEdges partial pixels = %d (want 0), geometricPrecision = %d (want many)", crisp, smooth)
	}
}

func TestPropDemoTextSpacing589And590(t *testing.T) {
	t.Parallel()

	const font = `font-family:'Gowk Features';font-size:22px;white-space:nowrap;`

	width := func(decl string) int {
		return inkBox(propPixels(t, `<div style="`+font+decl+`">&#12300;&#20013;&#12301;&#12300;&#25991;&#12301;</div>`)).Dx()
	}

	for _, pair := range [][3]string{
		{"text-spacing:normal", "text-spacing:none", "text-spacing"},
		{"text-spacing-trim:normal", "text-spacing-trim:space-all", "text-spacing-trim"},
	} {
		trimmed, full := width(pair[0]), width(pair[1])
		if trimmed >= full {
			t.Errorf("%s: normal width %dpx should be narrower than %dpx", pair[2], trimmed, full)
		}
	}
}

// crispEdges must stay hard when the page is zoomed: the 1x raster is scaled
// with nearest-neighbour sampling instead of being filtered.
func TestPropDemoShapeRendering528AtZoom(t *testing.T) {
	t.Parallel()

	for _, zoom := range []float64{0.5, 1, 1.5, 2, 3} {
		img := propPixelsZoom(t, `<svg width="120" height="64" viewBox="0 0 120 64">`+
			`<polygon points="8,58 112,40 30,6" style="shape-rendering:crispEdges;fill:#1f4b99;"/></svg>`, zoom)

		if n := partialPixels(img); n != 0 {
			t.Errorf("zoom %v: crispEdges left %d blended pixels", zoom, n)
		}
	}
}
