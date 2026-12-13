package svg

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func sjvRaster(t *testing.T, doc string) image.Image {
	t.Helper()

	data, _, _, err := Rasterize([]byte(doc), 1024)
	if err != nil {
		t.Fatalf("rasterize: %v", err)
	}

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	return img
}

func sjvInk(img image.Image) int {
	count := 0
	b := img.Bounds()

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
				count++
			}
		}
	}

	return count
}

func sjvDoc(body string) string {
	return `<svg width="240" height="76" viewBox="0 0 120 38" xmlns="http://www.w3.org/2000/svg">` + body + `</svg>`
}

func TestMiterLimitBevelsSharpCorner(t *testing.T) {
	t.Parallel()

	mk := func(limit string) string {
		return sjvDoc(`<polyline points="50,34 60,4 70,34" style="stroke-miterlimit:` + limit +
			`;stroke:#1f4b99;stroke-width:8;fill:none;"/>`)
	}

	low, high := sjvInk(sjvRaster(t, mk("2"))), sjvInk(sjvRaster(t, mk("10")))
	if low >= high {
		t.Fatalf("limit 2 should bevel the tip (less ink): low=%d high=%d", low, high)
	}
}

func TestNonScalingStrokeKeepsWidth(t *testing.T) {
	t.Parallel()

	mk := func(effect string) string {
		return sjvDoc(`<g transform="scale(2)"><line x1="2" y1="8" x2="42" y2="8" style="` + effect +
			`stroke:#1f4b99;stroke-width:3;"/></g>`)
	}

	fixed, scaled := sjvInk(sjvRaster(t, mk("vector-effect:non-scaling-stroke;"))), sjvInk(sjvRaster(t, mk("")))
	if fixed*3 > scaled*2 {
		t.Fatalf("non-scaling stroke should be about half as thick: fixed=%d scaled=%d", fixed, scaled)
	}
}

func TestCrispEdgesHasNoPartialAlpha(t *testing.T) {
	t.Parallel()

	mk := func(mode string) string {
		return sjvDoc(`<polygon points="12,32 60,4 108,32" style="shape-rendering:` + mode + `;fill:#1f4b99;"/>`)
	}

	partial := func(img image.Image) int {
		count := 0
		b := img.Bounds()

		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if _, _, _, a := img.At(x, y).RGBA(); a != 0 && a != 0xffff {
					count++
				}
			}
		}

		return count
	}

	if n := partial(sjvRaster(t, mk("crispEdges"))); n != 0 {
		t.Fatalf("crispEdges left %d partial-alpha pixels", n)
	}

	if n := partial(sjvRaster(t, mk("geometricPrecision"))); n == 0 {
		t.Fatal("geometricPrecision should stay anti-aliased")
	}
}

func TestBaselineShiftMovesText(t *testing.T) {
	t.Parallel()

	mk := func(attr string) string {
		return `<svg width="240" height="80" viewBox="0 0 120 40" xmlns="http://www.w3.org/2000/svg">` +
			`<text x="6" y="20" font-size="14" font-family="Liberation Sans" fill="#000" ` + attr + `>Mid</text></svg>`
	}

	top := func(doc string) int {
		img := sjvRaster(t, doc)
		b := img.Bounds()

		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
					return y
				}
			}
		}

		return -1
	}

	base := top(mk(""))
	if base < 0 {
		t.Skip("default faces unavailable")
	}

	if got := top(mk(`dominant-baseline="hanging"`)); got <= base {
		t.Fatalf("hanging should move text down: base=%d got=%d", base, got)
	}

	if got := top(mk(`style="dominant-baseline:central"`)); got <= base {
		t.Fatalf("central should move text down: base=%d got=%d", base, got)
	}

	if got := top(mk(`alignment-baseline="text-after-edge"`)); got >= base {
		t.Fatalf("text-after-edge should move text up: base=%d got=%d", base, got)
	}
}
