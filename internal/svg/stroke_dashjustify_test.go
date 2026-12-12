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

// Phase 101.2.7 (stroke-dash-justify) and 101.2.8 (stroke-dashadjust)
// raster cases. Geometry follows the upstream blinkless
// TestPaintExtDashJustify case (internal/svg in blinkless): stroke
// width 1, so the canvas dash scaling is the identity and dash spans
// below are exact user-unit arc lengths.

func sdjRaster(t *testing.T, source string) gdbimage.Image {
	t.Helper()

	pngBytes, _, _, err := svg.Rasterize([]byte(source), 480)
	if err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatal(err)
	}

	return img
}

func sdjBytes(t *testing.T, source string) []byte {
	t.Helper()

	pngBytes, _, _, err := svg.Rasterize([]byte(source), 480)
	if err != nil {
		t.Fatal(err)
	}

	return pngBytes
}

// sdjPaintedAt samples one user-unit point on a viewW x viewH viewBox.
func sdjPaintedAt(img gdbimage.Image, viewW, viewH, x, y float64) bool {
	bounds := img.Bounds()
	px := bounds.Min.X + int(x*float64(bounds.Dx())/viewW)
	py := bounds.Min.Y + int(y*float64(bounds.Dy())/viewH)

	if px < bounds.Min.X || px >= bounds.Max.X || py < bounds.Min.Y || py >= bounds.Max.Y {
		return false
	}

	pixel, okPixel := color.NRGBAModel.Convert(img.At(px, py)).(color.NRGBA)
	if !okPixel {
		return false
	}

	return pixel.A > 128
}

func sdjOpenSVG(extra string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40" viewBox="0 0 120 40">` +
		`<polyline points="8,20 64,20" fill="none" stroke="#000" stroke-width="1" stroke-dasharray="6 3"` + extra + `/></svg>`
}

// TestStrokeDashJustifyOpenStretchGaps: the open segment is 56 long
// with dashes 6 on and 3 off (period 9). The control spans are arc
// [0,6],[9,15],[18,24],[27,33],[36,42],[45,51],[54,56]. Stretching
// the gaps fits 5 periods plus a final dash: gaps grow to 4, spans
// become [0,6],[10,16],[20,26],[30,36],[40,46],[50,56].
func TestStrokeDashJustifyOpenStretchGaps(t *testing.T) {
	t.Parallel()

	control := sdjRaster(t, sdjOpenSVG(""))
	stretched := sdjRaster(t, sdjOpenSVG(` stroke-dash-justify="stretch gaps"`))
	adjust := sdjRaster(t, sdjOpenSVG(` stroke-dashadjust="stretch gaps"`))

	probes := []struct {
		x         float64
		control   bool
		stretched bool
		arc       float64
	}{
		{17.5, true, false, 9.5},  // control dash [9,15], fitted gap [6,10]
		{23.5, false, true, 15.5}, // control gap [15,18], fitted dash [10,16]
		{60.5, false, true, 52.5}, // control gap [51,54], fitted dash [50,56]
		{63.5, true, true, 55.5},  // both end on a dash
		{11.0, true, true, 3},     // inside the first dash in both
		{15.0, false, false, 7},   // a gap in both ([6,9] and [6,10])
	}

	for _, probe := range probes {
		if got := sdjPaintedAt(control, 120, 40, probe.x, 20); got != probe.control {
			t.Errorf("arc %g (x=%g): control painted=%v, want %v", probe.arc, probe.x, got, probe.control)
		}

		if got := sdjPaintedAt(stretched, 120, 40, probe.x, 20); got != probe.stretched {
			t.Errorf("arc %g (x=%g): stretch gaps painted=%v, want %v", probe.arc, probe.x, got, probe.stretched)
		}

		if got := sdjPaintedAt(adjust, 120, 40, probe.x, 20); got != probe.stretched {
			t.Errorf("arc %g (x=%g): dashadjust painted=%v, want %v (same as justify)", probe.arc, probe.x, got, probe.stretched)
		}
	}

	// The alias paints the same fitted geometry.
	if !bytes.Equal(sdjBytes(t, sdjOpenSVG(` stroke-dash-justify="stretch gaps"`)),
		sdjBytes(t, sdjOpenSVG(` stroke-dashadjust="stretch gaps"`))) {
		t.Error("dashadjust raster differs from dash-justify raster for the same value")
	}

	// none, malformed values, and an absent dash list paint the
	// control bytes.
	controlBytes := sdjBytes(t, sdjOpenSVG(""))
	for _, extra := range []string{
		` stroke-dash-justify="none"`,
		` stroke-dash-justify="bogus"`,
		` stroke-dash-justify="stretch compress"`,
		` stroke-dashadjust="dashes"`,
		` stroke-dashadjust="gaps stretch"`,
	} {
		if !bytes.Equal(controlBytes, sdjBytes(t, sdjOpenSVG(extra))) {
			t.Errorf("%s changed the raster, want the control bytes", extra)
		}
	}

	// A malformed repeat in the style attribute keeps the earlier
	// valid value.
	styled := strings.Replace(sdjOpenSVG(""), `stroke-dasharray="6 3"`,
		`stroke-dasharray="6 3" style="stroke-dash-justify:stretch gaps;stroke-dash-justify:bogus"`, 1)
	styledImg := sdjRaster(t, styled)

	if !sdjPaintedAt(styledImg, 120, 40, 23.5, 20) || sdjPaintedAt(styledImg, 120, 40, 17.5, 20) {
		t.Error("style stretch gaps with a malformed repeat should paint the fitted spans")
	}
}

// TestStrokeDashJustifyOpenCompressDashes: compressing the dashes
// fits 6 periods in the 56 segment (ceil(50/9)=6 by the upstream open
// span math): dashes shrink to 38/7=5.4286, spans become
// [0,5.43],[8.43,13.86],[16.86,22.29],...,[50.57,56].
func TestStrokeDashJustifyOpenCompressDashes(t *testing.T) {
	t.Parallel()

	control := sdjRaster(t, sdjOpenSVG(""))
	compressed := sdjRaster(t, sdjOpenSVG(` stroke-dash-justify="compress dashes"`))

	// Arc 14.5: control dash [9,15] painted, compressed gap
	// [13.86,16.86] empty. Arc 9: both painted.
	if !sdjPaintedAt(control, 120, 40, 22.5, 20) {
		t.Fatal("control: arc 14.5 should be in dash [9,15], check the test geometry")
	}

	if sdjPaintedAt(compressed, 120, 40, 22.5, 20) {
		t.Error("compress dashes: arc 14.5 should be in the fitted gap [13.86,16.86]")
	}

	if !sdjPaintedAt(compressed, 120, 40, 17, 20) {
		t.Error("compress dashes: arc 9 should be in the fitted dash [8.43,13.86]")
	}
}

// TestStrokeDashJustifyClosedSeam: a 40x15 polygon has perimeter 110.
// With dashes 10 on and 10 off the control spans are arc
// [0,10],[20,30],[40,50],[60,70],[80,90],[100,110]. Stretching both
// fits 5 periods of 22: fitted spans are [0,11],[22,33],[44,55],
// [66,77],[88,99], so the seam phase moves: just below the seam
// (8,8) on the closing edge the control is on a dash and the fitted
// pattern is in its last gap.
func TestStrokeDashJustifyClosedSeam(t *testing.T) {
	t.Parallel()

	bodyFor := func(extra string) string {
		return `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40" viewBox="0 0 120 40">` +
			`<polygon points="8,8 48,8 48,23 8,23" fill="none" stroke="#000" ` +
			`stroke-width="1" stroke-dasharray="10 10"` + extra + `/></svg>`
	}

	control := sdjRaster(t, bodyFor(""))
	stretched := sdjRaster(t, bodyFor(` stroke-dash-justify="stretch"`))

	probes := []struct {
		x, y      float64
		control   bool
		stretched bool
		note      string
	}{
		{40, 8, false, true, "arc 32: control gap [30,40], fitted dash [22,33]"},
		{8, 9, true, false, "arc 109: control dash [100,110] at the seam, fitted gap [99,110]"},
		{8, 17.5, true, false, "arc 100.5 on the closing edge: control dash, fitted gap"},
		{13, 8, true, true, "arc 5: first dash in both"},
	}

	for _, probe := range probes {
		if got := sdjPaintedAt(control, 120, 40, probe.x, probe.y); got != probe.control {
			t.Errorf("%s: control painted=%v, want %v", probe.note, got, probe.control)
		}

		if got := sdjPaintedAt(stretched, 120, 40, probe.x, probe.y); got != probe.stretched {
			t.Errorf("%s: stretch painted=%v, want %v", probe.note, got, probe.stretched)
		}
	}
}

// TestStrokeDashJustifyScaledOpen: the same open shape at double
// scale. Segment 112 long, dashes 12 on and 6 off. Stretch gaps
// fits 5 periods: gaps grow to 8, spans are [0,12],[20,32],...,
// [100,112]. Arc 31 and arc 105 are gaps in the control and dashes
// in the fit.
func TestStrokeDashJustifyScaledOpen(t *testing.T) {
	t.Parallel()

	bodyFor := func(extra string) string {
		return `<svg xmlns="http://www.w3.org/2000/svg" width="240" height="80" viewBox="0 0 240 80">` +
			`<polyline points="16,40 128,40" fill="none" stroke="#000" ` +
			`stroke-width="1" stroke-dasharray="12 6"` + extra + `/></svg>`
	}

	control := sdjRaster(t, bodyFor(""))
	stretched := sdjRaster(t, bodyFor(` stroke-dash-justify="stretch gaps"`))

	for _, x := range []float64{47, 121} {
		if sdjPaintedAt(control, 240, 80, x, 40) {
			t.Errorf("scaled control: x=%g should be in a dash gap", x)
		}

		if !sdjPaintedAt(stretched, 240, 80, x, 40) {
			t.Errorf("scaled stretch gaps: x=%g should be in a fitted dash", x)
		}
	}
}
