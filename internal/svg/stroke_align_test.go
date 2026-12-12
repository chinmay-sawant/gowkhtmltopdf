package svg_test

import (
	"bytes"
	"image"
	_ "image/png"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/svg"
)

// Standalone SVG (the <img> raster path) for stroke-align and
// stroke-alignment: the attribute and the style attribute spellings
// reach the same alignment rewrite the layout serializer feeds. A
// 60x40 rect at (20,20) with a 12 unit stroke in a 100x80 viewBox:
// 3 units outside the left edge is (17,40), 3 units inside is (23,40).
func TestStrokeAlignRaster(t *testing.T) {
	t.Parallel()

	painted := func(t *testing.T, extra string, x, y int) bool {
		t.Helper()

		source := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="80" viewBox="0 0 100 80">` +
			`<rect x="20" y="20" width="60" height="40" fill="none" stroke="#cc0000" stroke-width="12" ` + extra + `/></svg>`
		pngBytes, width, height, err := svg.Rasterize([]byte(source), 256)

		if err != nil {
			t.Fatal(err)
		}

		img, _, err := image.Decode(bytes.NewReader(pngBytes))
		if err != nil {
			t.Fatal(err)
		}

		bounds := img.Bounds()
		px := x * bounds.Dx() / width
		py := y * bounds.Dy() / height

		_, _, _, alpha := img.At(bounds.Min.X+px, bounds.Min.Y+py).RGBA()

		return alpha>>8 > 128
	}

	for _, tc := range []struct {
		name        string
		extra       string
		outside, in bool
	}{
		{"control", "", true, true},
		{"alignment inner attr", `stroke-alignment="inner"`, false, true},
		{"alignment outer attr", `stroke-alignment="outer"`, true, false},
		{"alignment center attr", `stroke-alignment="center"`, true, true},
		{"align inset attr", `stroke-align="inset"`, false, true},
		{"align outset attr", `stroke-align="outset"`, true, false},
		{"alignment inner style", `style="stroke-alignment:inner"`, false, true},
		{"align inset style", `style="stroke-align:inset"`, false, true},
		{"align center beats alignment", `stroke-align="center" stroke-alignment="inner"`, true, true},
		{"bogus align falls back", `stroke-align="bogus" stroke-alignment="outer"`, true, false},
		{"malformed style repeat keeps inner", `style="stroke-alignment:inner;stroke-alignment:bogus"`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := painted(t, tc.extra, 17, 40); got != tc.outside {
				t.Errorf("3 outside left edge: painted = %v, want %v", got, tc.outside)
			}

			if got := painted(t, tc.extra, 23, 40); got != tc.in {
				t.Errorf("3 inside left edge: painted = %v, want %v", got, tc.in)
			}
		})
	}
}
