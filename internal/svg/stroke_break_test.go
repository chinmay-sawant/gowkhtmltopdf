package svg_test

import (
	"bytes"
	gdbimage "image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/svg"
)

// Phase 101.2.4 and 101.2.6 raster cases. Geometry mirrors the upstream
// blinkless TestPaintExtDashCorner case (internal/svg in blinkless):
// stroke width 1, so the canvas dash scaling is the identity and dash
// spans below are exact user-unit arc lengths.

func sbRaster(t *testing.T, body string) gdbimage.Image {
	t.Helper()

	src := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40" viewBox="0 0 120 40">` +
		body + `</svg>`)
	pngBytes, _, _, err := svg.Rasterize(src, 480)

	if err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatal(err)
	}

	return img
}

func sbBytes(t *testing.T, body string) []byte {
	t.Helper()

	src := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40" viewBox="0 0 120 40">` +
		body + `</svg>`)
	pngBytes, _, _, err := svg.Rasterize(src, 480)

	if err != nil {
		t.Fatal(err)
	}

	return pngBytes
}

// sbPaintedAt samples one logical point on a 120x40 viewBox.
func sbPaintedAt(img gdbimage.Image, x, y float64) bool {
	bounds := img.Bounds()
	px := bounds.Min.X + int(x*float64(bounds.Dx())/120)
	py := bounds.Min.Y + int(y*float64(bounds.Dy())/40)

	if px < bounds.Min.X || px >= bounds.Max.X || py < bounds.Min.Y || py >= bounds.Max.Y {
		return false
	}

	pixel, okPixel := color.NRGBAModel.Convert(img.At(px, py)).(color.NRGBA)
	if !okPixel {
		return false
	}

	return pixel.A > 128
}

func sbWantPainted(t *testing.T, img gdbimage.Image, x float64, want bool, msg string) {
	t.Helper()

	if sbPaintedAt(img, x, 8) != want {
		t.Error(msg)
	}
}

const sbOpenPolyline = `<polyline points="8,8 48,8 48,28" fill="none" stroke="#000" ` +
	`stroke-width="1" stroke-dasharray="2 10" %s/>`

// TestStrokeBreakDashCornerOpenPolyline: the top edge is 40 long, so
// with dashes 2 on and 10 off the dash [36,38] ends 2 before the corner
// at arc 40 (point 48,8). Reach 3 stretches it over the corner to arc
// 40.5; reach 1 does not reach; none and 0 paint like the control.
func TestStrokeBreakDashCornerOpenPolyline(t *testing.T) {
	t.Parallel()

	bodyFor := func(value string) string {
		extra := ""

		if value != "" {
			extra = " stroke-dash-corner=\"" + value + "\""
		}

		return strings.Replace(sbOpenPolyline, "%s", extra, 1)
	}

	base := sbRaster(t, bodyFor(""))
	covered := sbRaster(t, bodyFor("3"))
	coveredPx := sbRaster(t, bodyFor("3px"))
	short := sbRaster(t, bodyFor("1"))
	none := sbRaster(t, bodyFor("none"))
	zero := sbRaster(t, bodyFor("0"))

	// 47,8 is arc 39 on the top edge: inside the gap in the control,
	// inside the stretched dash with reach 3.
	if sbPaintedAt(base, 47, 8) {
		t.Fatal("control: arc 39 should be in a dash gap, check the test geometry")
	}

	sbWantPainted(t, covered, 47, true,
		"stroke-dash-corner 3: the dash should reach over the corner (48,8)")
	sbWantPainted(t, covered, 48.2, true,
		"stroke-dash-corner 3: the dash should reach over the corner (48,8)")
	sbWantPainted(t, coveredPx, 47, true,
		"stroke-dash-corner 3px: the dash should reach over the corner")
	sbWantPainted(t, short, 47, false,
		"stroke-dash-corner 1: the dash end is 2 away, out of reach, the corner must stay bare")
	sbWantPainted(t, short, 48.2, false,
		"stroke-dash-corner 1: the dash end is 2 away, out of reach, the corner must stay bare")
	sbWantPainted(t, none, 47, false, "stroke-dash-corner none: must paint like the control")
	sbWantPainted(t, zero, 47, false, "stroke-dash-corner 0: must paint like the control")

	// No span moves for reach 1, none or 0, so the rewrite must not
	// fire at all and the raster stays byte-identical to the control.
	baseBytes := sbBytes(t, bodyFor(""))
	for _, value := range []string{"1", "none", "0"} {
		if !bytes.Equal(baseBytes, sbBytes(t, bodyFor(value))) {
			t.Errorf("stroke-dash-corner %s changed the raster, want the control bytes", value)
		}
	}
}

// TestStrokeBreakDashCornerClosedSeam: a 40x20 polygon has perimeter
// 120. With dashes 10 on and 2 off the last dash is arc [108,118] and
// the seam is the top-left corner (8,8) at arc 0 and 120. Reach 3
// stretches the last dash to the seam; the probe (8,9.5) is arc 118.5
// on the closing edge.
func TestStrokeBreakDashCornerClosedSeam(t *testing.T) {
	t.Parallel()

	bodyFor := func(extra string) string {
		return `<polygon points="8,8 48,8 48,28 8,28" fill="none" stroke="#000" ` +
			`stroke-width="1" stroke-dasharray="10 2"` + extra + `/>`
	}

	base := sbRaster(t, bodyFor(""))
	covered := sbRaster(t, bodyFor(` stroke-dash-corner="3"`))
	short := sbRaster(t, bodyFor(` stroke-dash-corner="1"`))

	if sbPaintedAt(base, 8, 9.5) {
		t.Fatal("control: arc 118.5 should be in a dash gap, check the test geometry")
	}

	if !sbPaintedAt(covered, 8, 9.5) {
		t.Error("stroke-dash-corner 3: the last dash should reach the seam (8,8)")
	}

	if sbPaintedAt(short, 8, 9.5) {
		t.Error("stroke-dash-corner 1: the dash end is 2 before the seam, out of reach")
	}
}

// TestStrokeBreakDashCornerScaled checks the same open shape at double
// user-unit scale: top edge 80, dashes 4 on and 20 off, so the dash
// [72,76] ends 4 before the corner at arc 80 (point 96,16 in a
// 240x80 viewBox). Reach 6 covers it; reach 2 does not.
func TestStrokeBreakDashCornerScaled(t *testing.T) {
	t.Parallel()

	bodyFor := func(extra string) string {
		return `<svg xmlns="http://www.w3.org/2000/svg" width="240" height="80" viewBox="0 0 240 80">` +
			`<polyline points="16,16 96,16 96,56" fill="none" stroke="#000" ` +
			`stroke-width="1" stroke-dasharray="4 20"` + extra + `/>` +
			`</svg>`
	}

	raster := func(extra string) gdbimage.Image {
		pngBytes, _, _, err := svg.Rasterize([]byte(bodyFor(extra)), 480)
		if err != nil {
			t.Fatal(err)
		}

		img, err := png.Decode(bytes.NewReader(pngBytes))
		if err != nil {
			t.Fatal(err)
		}

		return img
	}

	paintedAt240 := func(img gdbimage.Image, x, y float64) bool {
		bounds := img.Bounds()
		px := bounds.Min.X + int(x*float64(bounds.Dx())/240)
		py := bounds.Min.Y + int(y*float64(bounds.Dy())/80)

		_, _, _, alpha := img.At(px, py).RGBA()

		return alpha>>8 > 128
	}

	base := raster("")
	covered := raster(` stroke-dash-corner="6"`)
	short := raster(` stroke-dash-corner="2"`)

	// 94,16 is arc 78: in the gap [76,100] for the control and reach 2,
	// inside the stretched dash [72,80.5] for reach 6.
	if paintedAt240(base, 94, 16) {
		t.Fatal("control: arc 78 should be in a dash gap, check the test geometry")
	}

	if !paintedAt240(covered, 94, 16) {
		t.Error("scaled stroke-dash-corner 6: the dash should reach over the corner (96,16)")
	}

	if paintedAt240(short, 94, 16) {
		t.Error("scaled stroke-dash-corner 2: the dash end is 4 away, out of reach")
	}
}

// TestStrokeBreakPlacementMath pins the fragment placement helper
// (the stroke twin of FillBreakPlacement) and the value grammar.
func TestStrokeBreakPlacementMath(t *testing.T) {
	t.Parallel()

	fragments := []svg.TileRect{
		{X0: 0, Y0: 0, X1: 10, Y1: 10},
		{X0: 20, Y0: 0, X1: 35, Y1: 10},
	}

	cases := []struct {
		mode  string
		index int
		want  svg.TileRect
	}{
		{"bounding-box", 1, svg.TileRect{X0: 0, Y0: 0, X1: 35, Y1: 10}},
		{"clone", 1, svg.TileRect{X0: 20, Y0: 0, X1: 35, Y1: 10}},
		{"slice", 1, svg.TileRect{X0: 10, Y0: 0, X1: 35, Y1: 10}},
		{"slice", 0, svg.TileRect{X0: 0, Y0: 0, X1: 25, Y1: 10}},
		{"bogus-value", 0, svg.TileRect{X0: 0, Y0: 0, X1: 35, Y1: 10}},
		{"", 1, svg.TileRect{X0: 0, Y0: 0, X1: 35, Y1: 10}},
	}

	for _, testCase := range cases {
		got, ok := svg.StrokeBreakPlacement(testCase.mode, fragments, testCase.index)
		if !ok || got != testCase.want {
			t.Errorf("mode %q index %d: got %+v ok=%v, want %+v", testCase.mode, testCase.index, got, ok, testCase.want)
		}
	}

	// One shape is one fragment: every mode returns its own box.
	single := []svg.TileRect{{X0: 8, Y0: 8, X1: 48, Y1: 28}}
	for _, mode := range []string{"bounding-box", "slice", "clone"} {
		got, ok := svg.StrokeBreakPlacement(mode, single, 0)
		if !ok || got != single[0] {
			t.Errorf("single fragment mode %q: got %+v ok=%v, want %+v", mode, got, ok, single[0])
		}
	}

	if _, ok := svg.StrokeBreakPlacement("clone", fragments, 2); ok {
		t.Error("out of range index should report false")
	}

	if got := svg.StrokeBreakValue("SLICE"); got != "slice" {
		t.Errorf("StrokeBreakValue SLICE: got %q, want slice", got)
	}

	if got := svg.StrokeBreakValue("fill"); got != "bounding-box" {
		t.Errorf("StrokeBreakValue fill: got %q, want bounding-box", got)
	}
}
