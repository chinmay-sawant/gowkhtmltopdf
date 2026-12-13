package layout

import (
	"bytes"
	"image/png"
	"testing"
)

// TestRadialGradientLengthStopsMakeADot checks that px color stops are measured
// from the radius, so a 4px to 5px hard edge paints a small dot, not a solid fill.
func TestRadialGradientLengthStopsMakeADot(t *testing.T) {
	t.Parallel()

	data, _, _, ok := renderGradientPNG(
		"radial-gradient(circle, #0000ff 4px, transparent 5px)", 60, 40, [3]float64{})
	if !ok {
		t.Fatal("gradient did not render")
	}

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	if _, _, _, alpha := img.At(30, 20).RGBA(); alpha == 0 {
		t.Fatal("center of the dot is transparent")
	}

	if _, _, _, alpha := img.At(2, 2).RGBA(); alpha != 0 {
		t.Fatal("corner outside the dot is painted")
	}
}

func TestRadialGradientCircleIsRound(t *testing.T) {
	t.Parallel()

	rad, ok := parseRadialGradient("radial-gradient(circle closest-side, red 80%, blue)", [3]float64{})
	if !ok {
		t.Fatal("parse failed")
	}

	radX, radY := radialRadii(rad, 100, 50, 1)
	if radX != radY || radX != 25 {
		t.Fatalf("closest-side circle radii %v %v, want 25 25", radX, radY)
	}
}

func TestGradientStopTwoPositions(t *testing.T) {
	t.Parallel()

	stops := parseGradientStops([]string{"red 0 40%", "blue 41%"}, [3]float64{})
	if len(stops) != 3 || stops[1].pos != 0.4 {
		t.Fatalf("two-position stop gave %+v", stops)
	}
}
