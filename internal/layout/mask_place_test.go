package layout

import "testing"

// Placement math for phase 101.5 (mask_place.go). The end-to-end
// PDF probes live in internal/convert/blinkless_mask_placement_test.go;
// these tests pin the pure helpers with exact numbers.

func TestMaskPlaceBoxRect(t *testing.T) {
	t.Parallel()

	border := clipRect{x: 10, y: 20, w: 144, h: 96}
	chrome := maskPlaceChrome{
		borderL: 12, borderR: 12, borderT: 12, borderB: 12,
		padL: 12, padR: 12, padT: 12, padB: 12,
	}

	cases := []struct {
		token string
		want  clipRect
	}{
		{"border-box", border},
		{"padding-box", clipRect{x: 22, y: 32, w: 120, h: 72}},
		{"content-box", clipRect{x: 34, y: 44, w: 96, h: 48}},
		{"no-clip", border},
		{"fill-box", border},
		{"", border},
		{"bogus-box", border},
	}

	for _, tc := range cases {
		if got := maskBoxRectForToken(border, chrome, tc.token); got != tc.want {
			t.Errorf("token %q rect = %v, want %v", tc.token, got, tc.want)
		}
	}
}

func TestMaskPlaceGradientTileSize(t *testing.T) {
	t.Parallel()

	cases := []struct {
		size  string
		wantW float64
		wantH float64
	}{
		{"auto", 96, 48},
		{"cover", 96, 48},
		{"contain", 96, 48},
		{"", 96, 48},
		{"48pt", 48, 48}, // upstream: one length keeps the origin height
		{"48pt 24pt", 48, 24},
		{"50% 50%", 48, 24},
		{"auto 24pt", 96, 24},
		{"24pt auto", 24, 48},
	}

	for _, tc := range cases {
		gotW, gotH := maskGradientTileSize(tc.size, 96, 48, 12)
		if gotW != tc.wantW || gotH != tc.wantH {
			t.Errorf("size %q tile = %.1fx%.1f, want %.1fx%.1f", tc.size, gotW, gotH, tc.wantW, tc.wantH)
		}
	}
}

func TestMaskPlaceTileLocal(t *testing.T) {
	t.Parallel()

	repeatAxis := bgTileAxis{first: 10, step: 48, size: 48, count: 2}
	spaceAxis := bgTileAxis{first: 0, step: 60, size: 48, count: 2}

	cases := []struct {
		pt   float64
		axis bgTileAxis
		want float64
		ok   bool
	}{
		{10, repeatAxis, 0, true},
		{57, repeatAxis, 47, true},
		{58, repeatAxis, 0, true},
		{105, repeatAxis, 47, true},
		{106, repeatAxis, 0, false},
		{9, repeatAxis, 0, false},
		{55, spaceAxis, 0, false},
		{61, spaceAxis, 1, true},
	}

	for _, tc := range cases {
		got, ok := maskTileLocal(tc.pt, tc.axis)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("tile local at %.0f = %.1f,%v, want %.1f,%v", tc.pt, got, ok, tc.want, tc.ok)
		}
	}
}

func TestMaskPlacePositionAnchor(t *testing.T) {
	t.Parallel()

	origin := clipRect{x: 5, y: 7, w: 96, h: 48}

	cases := []struct {
		position string
		wantX    float64
		wantY    float64
	}{
		{"0% 0%", 5, 7},
		{"48pt 0", 53, 7},
		{"100% 100%", 53, 7},
		{"right bottom", 53, 7},
		{"center", 29, 7},
		{"left 10pt top 5pt", 15, 12},
		{"bogus", 5, 7},
	}

	for _, tc := range cases {
		gotX, gotY := maskPositionAnchor(tc.position, origin, 48, 48)
		if gotX != tc.wantX || gotY != tc.wantY {
			t.Errorf("position %q anchor = %.1f,%.1f, want %.1f,%.1f", tc.position, gotX, gotY, tc.wantX, tc.wantY)
		}
	}
}

// TestMaskPlaceGradientCanvas builds a placed raster from a bare
// style: a 48pt gradient tile at the origin of a 96x48 box fades
// across x=0..48 and leaves x>=48 transparent under no-repeat.
func TestMaskPlaceGradientCanvas(t *testing.T) {
	t.Parallel()

	eng := &engine{scale: 1}
	style := ResolvedStyle{
		MaskImage:  "linear-gradient(to right, rgba(255,255,255,1), rgba(255,255,255,0))",
		MaskSize:   "48pt 48pt",
		MaskRepeat: maskRepeatNoRepeat,
		FontSize:   12,
	}

	spec := eng.maskSpecForStyle(style)
	if spec == nil {
		t.Fatal("maskSpecForStyle returned nil for a gradient mask")
	}

	mask, rect := eng.placedMask(spec, clipRect{w: 96, h: 48})
	if mask == nil {
		t.Fatal("placedMask returned nil")
	}

	if mask.Width != 96 || mask.Height != 48 {
		t.Fatalf("placed raster = %dx%d, want 96x48", mask.Width, mask.Height)
	}

	if rect != [4]float64{0, 0, 96, 48} {
		t.Fatalf("canvas rect = %v, want [0 0 96 48]", rect)
	}

	alpha := func(x, y int) float64 {
		return float64(mask.Gray[y*mask.Width+x]) / 255
	}

	if got := alpha(10, 24); got < 0.75 || got > 0.81 {
		t.Errorf("alpha(10,24) = %.3f, want about %.3f", got, 1-10.5/48)
	}

	if got := alpha(60, 24); got != 0 {
		t.Errorf("alpha(60,24) = %.3f, want 0 outside the tile", got)
	}
}
