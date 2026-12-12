package svg

import (
	"sort"
	"testing"
)

// Phase 101.2.19 (stroke-repeat) and 101.2.20 (stroke-size) tile math.
// Upstream: blinkless internal/tilelayout Rects, TileSize, RepeatModes,
// AxisStarts and Position, called from internal/svg/paint_ext_tile.go
// paintExtTileRects with paintExtLength (paint_ext_emulate.go). The
// port is srStrokeTileRects in stroke_repeat.go.
//
// Fixture geometry mirrors the PDF proof: origin box (8,8)-(56,32),
// 48x24, cover stroke box (2,2)-(62,38), gradient with no intrinsic
// size. Expected starts below are hand computed from the upstream
// formulas, not copied from the implementation.

func srTestBox() TileRect {
	return TileRect{X0: 8, Y0: 8, X1: 56, Y1: 32}
}

func srTestCover() TileRect {
	return TileRect{X0: 2, Y0: 2, X1: 62, Y1: 38}
}

func srStarts(t *testing.T, rects []TileRect) ([]float64, []float64, float64, float64) {
	t.Helper()

	if len(rects) == 0 {
		t.Fatal("no rects")
	}

	width, height := rects[0].W(), rects[0].H()

	var startsX, startsY []float64

	seenX, seenY := map[float64]bool{}, map[float64]bool{}

	for _, r := range rects {
		if !seenX[r.X0] {
			seenX[r.X0] = true

			startsX = append(startsX, r.X0)
		}

		if !seenY[r.Y0] {
			seenY[r.Y0] = true

			startsY = append(startsY, r.Y0)
		}
	}

	sort.Float64s(startsX)
	sort.Float64s(startsY)

	return startsX, startsY, width, height
}

func srCheckSize(t *testing.T, label string, width, height, wantW, wantH float64) {
	t.Helper()

	if width != wantW || height != wantH {
		t.Errorf("%s tile = %gx%g, want %gx%g", label, width, height, wantW, wantH)
	}
}

func srCheckUnitTile(t *testing.T, size string, width, height float64) {
	t.Helper()

	if diff := width - 12; diff < -1e-9 || diff > 1e-9 {
		t.Errorf("size %q width = %v, want 12", size, width)
	}

	if diff := height - 12; diff < -1e-9 || diff > 1e-9 {
		t.Errorf("size %q height = %v, want 12", size, height)
	}
}

func srCheckSingleTile(t *testing.T, label string, rects []TileRect, want TileRect) {
	t.Helper()

	if len(rects) != 1 || rects[0] != want {
		t.Errorf("%s = %v, want the single tile %+v", label, rects, want)
	}
}

func srWantStarts(t *testing.T, label string, got, want []float64) {
	t.Helper()

	if len(got) != len(want) {
		t.Errorf("%s: starts %v, want %v", label, got, want)

		return
	}

	for i := range want {
		if diff := got[i] - want[i]; diff < -1e-9 || diff > 1e-9 {
			t.Errorf("%s: start[%d] = %v, want %v (all %v)", label, i, got[i], want[i], got)
		}
	}
}

func srRun(t *testing.T, label string, spec FillTileSpec) []TileRect {
	t.Helper()

	rects, ok := srStrokeTileRects(spec, srTestBox(), srTestCover(), NaturalTileSize{})
	if !ok {
		t.Fatalf("%s: tile layout rejected", label)
	}

	return rects
}

// TestStrokeRepeatModes covers one mode per axis case: repeat tiles
// along both axes over the cover, no-repeat places one tile at the
// positioned origin, repeat-x and repeat-y tile one axis only.
func TestStrokeRepeatModes(t *testing.T) {
	t.Parallel()

	rects := srRun(t, "repeat 12px", FillTileSpec{Size: "12px 12px"})
	xs, ys, w, h := srStarts(t, rects)
	srWantStarts(t, "repeat xs", xs, []float64{-4, 8, 20, 32, 44, 56})
	srWantStarts(t, "repeat ys", ys, []float64{-4, 8, 20, 32})

	if len(rects) != 24 || w != 12 || h != 12 {
		t.Errorf("repeat: %d rects of %gx%g, want 24 of 12x12", len(rects), w, h)
	}

	rects = srRun(t, "default repeat 12px", FillTileSpec{Repeat: "repeat", Size: "12px 12px"})
	if same := srRun(t, "empty repeat 12px", FillTileSpec{Size: "12px 12px"}); len(same) != len(rects) {
		t.Errorf("explicit repeat differs from the default-ing repeat")
	}

	rects = srRun(t, "no-repeat 12px", FillTileSpec{Repeat: "no-repeat", Size: "12px 12px"})
	xs, ys, _, _ = srStarts(t, rects)
	srWantStarts(t, "no-repeat xs", xs, []float64{8})
	srWantStarts(t, "no-repeat ys", ys, []float64{8})

	if len(rects) != 1 || rects[0] != (TileRect{X0: 8, Y0: 8, X1: 20, Y1: 20}) {
		t.Errorf("no-repeat rects = %v, want the single tile (8,8)-(20,20)", rects)
	}

	rects = srRun(t, "repeat-x 12px", FillTileSpec{Repeat: "repeat-x", Size: "12px 12px"})
	xs, ys, _, _ = srStarts(t, rects)
	srWantStarts(t, "repeat-x xs", xs, []float64{-4, 8, 20, 32, 44, 56})
	srWantStarts(t, "repeat-x ys", ys, []float64{8})

	if len(rects) != 6 {
		t.Errorf("repeat-x: %d rects, want 6", len(rects))
	}

	rects = srRun(t, "repeat-y 12px", FillTileSpec{Repeat: "repeat-y", Size: "12px 12px"})
	xs, ys, _, _ = srStarts(t, rects)
	srWantStarts(t, "repeat-y xs", xs, []float64{8})
	srWantStarts(t, "repeat-y ys", ys, []float64{-4, 8, 20, 32})

	if len(rects) != 4 {
		t.Errorf("repeat-y: %d rects, want 4", len(rects))
	}

	// Two-token form: the second token is the vertical axis.
	rects = srRun(t, "no-repeat repeat 12px", FillTileSpec{Repeat: "no-repeat repeat", Size: "12px 12px"})
	xs, ys, _, _ = srStarts(t, rects)
	srWantStarts(t, "no-repeat repeat xs", xs, []float64{8})
	srWantStarts(t, "no-repeat repeat ys", ys, []float64{-4, 8, 20, 32})
}

// TestStrokeRepeatSpaceRound covers the distribution modes. Space
// keeps the tile size: floor(48/10)=4 tiles across with gap
// (48-40)/3=2.666..., floor(24/10)=2 down with gap 4. Round
// rescales: 48/round(48/14)=48/3=16 wide, 24/round(24/14)=24/2=12
// high, then tiles like repeat.
func TestStrokeRepeatSpaceRound(t *testing.T) {
	t.Parallel()

	rects := srRun(t, "space 10px", FillTileSpec{Repeat: "space", Size: "10px 10px"})
	xs, ys, w, h := srStarts(t, rects)
	srWantStarts(t, "space xs", xs, []float64{8, 8 + 10 + 8.0/3, 8 + 2*(10+8.0/3), 46})
	srWantStarts(t, "space ys", ys, []float64{8, 22})

	if len(rects) != 8 || w != 10 || h != 10 {
		t.Errorf("space: %d rects of %gx%g, want 8 of 10x10", len(rects), w, h)
	}

	// Fewer than two whole tiles fit: space falls back to the single
	// positioned tile on that axis.
	rects = srRun(t, "space 30px", FillTileSpec{Repeat: "space", Size: "30px 30px"})
	xs, ys, _, _ = srStarts(t, rects)
	srWantStarts(t, "space 30px xs", xs, []float64{8})
	srWantStarts(t, "space 30px ys", ys, []float64{8})

	rects = srRun(t, "round 14px", FillTileSpec{Repeat: "round", Size: "14px 14px"})
	xs, ys, w, h = srStarts(t, rects)
	srWantStarts(t, "round xs", xs, []float64{-8, 8, 24, 40, 56})
	srWantStarts(t, "round ys", ys, []float64{-4, 8, 20, 32})

	if len(rects) != 20 || w != 16 || h != 12 {
		t.Errorf("round: %d rects of %gx%g, want 20 of 16x12 (stretched from 14px)", len(rects), w, h)
	}

	// Round on one axis only: 48/round(48/10)=48/5=9.6 wide.
	rects = srRun(t, "round no-repeat 10px", FillTileSpec{Repeat: "round no-repeat", Size: "10px 10px"})
	xs, ys, w, h = srStarts(t, rects)
	srWantStarts(t, "round no-repeat xs", xs, []float64{-1.6, 8, 17.6, 27.2, 36.8, 46.4, 56})
	srWantStarts(t, "round no-repeat ys", ys, []float64{8})

	if w != 9.6 || h != 10 {
		t.Errorf("round no-repeat tile = %gx%g, want 9.6x10", w, h)
	}
}

// TestStrokeSizeResolution covers the size grammar outcomes: explicit
// two-axis sizes, one axis with auto (the auto edge is the origin box
// edge for a gradient), a single value, percentages of the origin
// box, cover, and the absolute length units upstream accepts.
func TestStrokeSizeResolution(t *testing.T) {
	t.Parallel()

	rects := srRun(t, "12px auto", FillTileSpec{Size: "12px auto"})
	_, ys, w, h := srStarts(t, rects)
	srWantStarts(t, "12px auto ys", ys, []float64{-16, 8, 32})

	srCheckSize(t, "12px auto", w, h, 12, 24)

	single := srRun(t, "12px", FillTileSpec{Size: "12px"})
	if len(single) != len(rects) || single[0] != rects[0] {
		t.Errorf("single 12px differs from 12px auto: %v vs %v", single[0], rects[0])
	}

	rects = srRun(t, "auto 12px no-repeat", FillTileSpec{Repeat: "no-repeat", Size: "auto 12px"})

	srCheckSingleTile(t, "auto 12px no-repeat", rects, TileRect{X0: 8, Y0: 8, X1: 56, Y1: 20})

	pct := srRun(t, "25% 50%", FillTileSpec{Size: "25% 50%"})
	px := srRun(t, "12px 12px", FillTileSpec{Size: "12px 12px"})

	if len(pct) != len(px) {
		t.Fatalf("25%% 50%%: %d rects, want %d like 12px 12px", len(pct), len(px))
	}

	for i := range px {
		if pct[i] != px[i] {
			t.Errorf("25%% 50%% rect[%d] = %v, want %v (percent of the 48x24 origin box)", i, pct[i], px[i])
		}
	}

	rects = srRun(t, "50% auto", FillTileSpec{Size: "50% auto"})
	xs, _, w, h := srStarts(t, rects)
	srWantStarts(t, "50% auto xs", xs, []float64{-16, 8, 32, 56})

	srCheckSize(t, "50% auto", w, h, 24, 24)

	// Cover and contain with no intrinsic size give the origin box,
	// exactly like the default size.
	for _, size := range []string{"", "auto", "auto auto", "cover", "contain"} {
		got := srRun(t, "size "+size, FillTileSpec{Size: size})
		_, _, w, h := srStarts(t, got)

		srCheckSize(t, "size "+size, w, h, 48, 24)
	}

	// Absolute units upstream paintExtLength converts: each of these
	// is exactly 12 user units.
	unitSizes := []string{
		"0.125in 12px", "0.75pc 12px", "9pt 9pt",
		"3.175mm 12px", "0.3175cm 12px", "12.7q 12px",
	}

	for _, size := range unitSizes {
		got := srRun(t, "units "+size, FillTileSpec{Size: size})
		_, _, w, h := srStarts(t, got)

		srCheckUnitTile(t, size, w, h)
	}
}

// TestStrokeRepeatMalformed: values outside the upstream grammar fail
// the layout (ok false), so the caller keeps the authored paint. The
// HTML path drops them earlier and keeps the earlier valid value.
func TestStrokeRepeatMalformed(t *testing.T) {
	t.Parallel()

	for _, repeat := range []string{"bogus", "repeat bogus", "repeat-x repeat", "repeat repeat repeat", "repeat-x space"} {
		spec := FillTileSpec{Repeat: repeat, Size: "12px 12px"}

		if _, ok := srStrokeTileRects(spec, srTestBox(), srTestCover(), NaturalTileSize{}); ok {
			t.Errorf("repeat %q: layout ok, want rejected", repeat)
		}
	}

	for _, size := range []string{"bogus", "-12px", "12px 12px 12px", "12em", "0px", "cover 12px", "12px -5%"} {
		if _, ok := srStrokeTileRects(FillTileSpec{Size: size}, srTestBox(), srTestCover(), NaturalTileSize{}); ok {
			t.Errorf("size %q: layout ok, want rejected", size)
		}
	}
}

// TestStrokePositionedTile: stroke-position moves the single
// no-repeat tile; right bottom puts its far corner flush with the
// origin box far corner (free space 36x12 added to the (8,8) origin).
func TestStrokePositionedTile(t *testing.T) {
	t.Parallel()

	rects := srRun(t, "no-repeat right bottom", FillTileSpec{
		Repeat: "no-repeat", Size: "12px 12px", Position: "right bottom",
	})

	if len(rects) != 1 || rects[0] != (TileRect{X0: 44, Y0: 20, X1: 56, Y1: 32}) {
		t.Errorf("positioned no-repeat = %v, want the single tile (44,20)-(56,32)", rects)
	}
}
