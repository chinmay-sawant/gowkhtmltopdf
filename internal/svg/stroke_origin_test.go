package svg

import (
	"bytes"
	"image"
	_ "image/png"
	"sort"
	"testing"
)

// Unit proof for stroke-origin (101.2.17) and stroke-position
// (101.2.18) tile geometry. Shape bounds are (8,8)-(56,32) with
// stroke width 6, so the fill box is 48x24, the stroke and border
// boxes grow it by 3 per side to (5,5)-(59,35), and the cover box
// grows it by 6 per side to (2,2)-(62,38). With 12px tiles the
// repeat starts are 8,20,32 under fill-box, 5,17,29 under
// stroke-box (a 3 unit shift), and 14,26,38 under a 6px x position
// (a 6 unit shift). Upstream: blinkless paint_ext_tile.go:52-60
// (origin box) and tilelayout.Position (free space offsets).

func siOriginStarts(t *testing.T, spec FillTileSpec, bounds TileRect) (xs, ys []float64) {
	t.Helper()

	box := siStrokeOriginBox(spec.Origin, bounds, 6)
	rects, ok := srStrokeTileRects(spec, box, siStrokeCoverBox(bounds, 6), NaturalTileSize{})
	if !ok {
		t.Fatalf("tile layout failed for spec %+v box %+v", spec, box)
	}

	seenX, seenY := map[float64]bool{}, map[float64]bool{}

	for _, r := range rects {
		if !seenX[r.X0] {
			seenX[r.X0] = true
			xs = append(xs, r.X0)
		}

		if !seenY[r.Y0] {
			seenY[r.Y0] = true
			ys = append(ys, r.Y0)
		}
	}

	sort.Float64s(xs)
	sort.Float64s(ys)

	return xs, ys
}

func siOriginHas(values []float64, want float64) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}

	return false
}

func TestSiStrokeOriginBoxValues(t *testing.T) {
	t.Parallel()

	bounds := TileRect{X0: 8, Y0: 8, X1: 56, Y1: 32}
	grown := TileRect{X0: 5, Y0: 5, X1: 59, Y1: 35}

	for _, tc := range []struct {
		origin string
		want   TileRect
	}{
		{"stroke-box", grown},
		{"border-box", grown},
		{"fill-box", bounds},
		{"content-box", bounds},
		{"padding-box", bounds},
		{"match-parent", bounds},
		{"", bounds},
		{"bogus", bounds},
	} {
		if got := siStrokeOriginBox(tc.origin, bounds, 6); got != tc.want {
			t.Errorf("origin %q: box %+v, want %+v", tc.origin, got, tc.want)
		}
	}

	cover := siStrokeCoverBox(bounds, 6)
	wantCover := TileRect{X0: 2, Y0: 2, X1: 62, Y1: 38}

	if cover != wantCover {
		t.Errorf("cover box: %+v, want %+v", cover, wantCover)
	}
}

func TestSiStrokeTileStartsOriginPosition(t *testing.T) {
	t.Parallel()

	bounds := TileRect{X0: 8, Y0: 8, X1: 56, Y1: 32}
	sized := FillTileSpec{Size: "12px 12px"}

	xs, _ := siOriginStarts(t, sized, bounds)

	for _, want := range []float64{8, 20, 32, 44} {
		if !siOriginHas(xs, want) {
			t.Errorf("fill-box starts %v, want %g present", xs, want)
		}
	}

	xs, _ = siOriginStarts(t, FillTileSpec{Origin: "stroke-box", Size: "12px 12px"}, bounds)

	for _, want := range []float64{5, 17, 29, 41} {
		if !siOriginHas(xs, want) {
			t.Errorf("stroke-box starts %v, want %g present (3 unit shift)", xs, want)
		}
	}

	if siOriginHas(xs, 8) {
		t.Errorf("stroke-box starts %v still contain fill-box start 8", xs)
	}

	xs, ys := siOriginStarts(t, FillTileSpec{Size: "12px 12px", Position: "6px 0px"}, bounds)

	for _, want := range []float64{14, 26, 38} {
		if !siOriginHas(xs, want) {
			t.Errorf("x-shifted starts %v, want %g present (6 unit shift)", xs, want)
		}
	}

	if !siOriginHas(ys, 8) {
		t.Errorf("x-shifted y starts %v, want unchanged 8 present", ys)
	}

	xs, ys = siOriginStarts(t, FillTileSpec{Size: "12px 12px", Position: "0px 6px"}, bounds)

	for _, want := range []float64{14, 26} {
		if !siOriginHas(ys, want) {
			t.Errorf("y-shifted starts %v, want %g present (6 unit shift)", ys, want)
		}
	}

	if !siOriginHas(xs, 8) {
		t.Errorf("y-shifted x starts %v, want unchanged 8 present", xs)
	}

	// One length token: x offset 6, y centered in the 12 units of
	// free space (24 box height minus 12 tile), so both starts sit
	// at 14 with no-repeat.
	rects, ok := srStrokeTileRects(
		FillTileSpec{Size: "12px 12px", Repeat: "no-repeat", Position: "6px"},
		bounds, siStrokeCoverBox(bounds, 6), NaturalTileSize{})
	if !ok || len(rects) != 1 || rects[0].X0 != 14 || rects[0].Y0 != 14 {
		t.Errorf("one-token position rects %+v ok=%v, want one rect at (14,14)", rects, ok)
	}

	// Keyword and percentage positions resolve against free space:
	// right bottom puts the 12px tile at (8+36, 8+12); 50% puts it
	// at 8+18 on x.
	rects, ok = srStrokeTileRects(
		FillTileSpec{Size: "12px 12px", Repeat: "no-repeat", Position: "right bottom"},
		bounds, siStrokeCoverBox(bounds, 6), NaturalTileSize{})
	if !ok || len(rects) != 1 || rects[0].X0 != 44 || rects[0].Y0 != 20 {
		t.Errorf("right bottom rects %+v ok=%v, want one rect at (44,20)", rects, ok)
	}

	rects, ok = srStrokeTileRects(
		FillTileSpec{Size: "12px 12px", Repeat: "no-repeat", Position: "50% 0%"},
		bounds, siStrokeCoverBox(bounds, 6), NaturalTileSize{})
	if !ok || len(rects) != 1 || rects[0].X0 != 26 || rects[0].Y0 != 8 {
		t.Errorf("50%% 0%% rects %+v ok=%v, want one rect at (26,8)", rects, ok)
	}
}

// Standalone raster spelling: stroke-origin and stroke-position as
// markup attributes or style declarations reach the same tile
// layout. Probe (31,8) is tile fraction 11/12 (blue) under the
// fill box and 2/12 (red) under stroke-box; probe (25,8) turns
// blue under a 6px x position.
func TestStrokeOriginRaster(t *testing.T) {
	t.Parallel()

	painted := func(t *testing.T, extra string, x, y int) (int, int, uint32) {
		t.Helper()

		source := `<svg xmlns="http://www.w3.org/2000/svg" width="64" height="40" viewBox="0 0 64 40">` +
			`<linearGradient id="g" x1="0%" y1="0%" x2="100%" y2="0%">` +
			`<stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/></linearGradient>` +
			`<rect x="8" y="8" width="48" height="24" fill="none" stroke="url(#g)" stroke-width="6" ` + extra + `/></svg>`
		pngBytes, width, height, err := Rasterize([]byte(source), 256)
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

		r, _, b, a := img.At(bounds.Min.X+px, bounds.Min.Y+py).RGBA()

		return int(r >> 8), int(b >> 8), a >> 8
	}

	redDominant := func(t *testing.T, label, extra string, x, y int, red bool) {
		t.Helper()

		r, b, a := painted(t, extra, x, y)

		if a <= 128 {
			t.Errorf("%s: probe (%d,%d) alpha %d, want opaque", label, x, y, a)
		}

		if red && r <= b+60 {
			t.Errorf("%s: probe (%d,%d) rgb(%d,%d), want red dominant", label, x, y, r, b)
		}

		if !red && b <= r+60 {
			t.Errorf("%s: probe (%d,%d) rgb(%d,%d), want blue dominant", label, x, y, r, b)
		}
	}

	size := `stroke-size="12px 12px"`
	redDominant(t, "control attr", size, 31, 8, false)
	redDominant(t, "stroke-box attr", size+` stroke-origin="stroke-box"`, 31, 8, true)
	redDominant(t, "border-box attr", size+` stroke-origin="border-box"`, 31, 8, true)
	redDominant(t, "fill-box attr", size+` stroke-origin="fill-box"`, 31, 8, false)
	redDominant(t, "position attr", size+` stroke-position="6px 0px"`, 25, 8, false)
	redDominant(t, "position style", `style="stroke-size:12px 12px;stroke-position:6px 0px"`, 25, 8, false)
	redDominant(t, "origin style", `style="stroke-size:12px 12px;stroke-origin:stroke-box"`, 18, 8, true)
}
