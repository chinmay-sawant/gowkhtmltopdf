package convert

import "testing"

// clip-path:url(#id) on HTML elements, resolved against a same-document
// inline SVG <clipPath> (internal/layout/clip_path_url.go). Geometry
// mirrors the batch 6 SVG case (blinkless_svg_break_clip_test.go): a
// shape clipped by a circle, centre painted and corner bare. A 40x40px
// box at the origin: userSpaceOnUse units are CSS px, so a circle at
// (20,20) r=12 covers the centre pixel (20,20) and the (20,10) probe,
// and leaves (1,1) and (20,4) bare.

func clipURLImgSource(t *testing.T, style, defs string) string {
	t.Helper()

	return `<html><head><style>body{margin:0}</style></head><body style="margin:0">` +
		`<img src="` + clipRedDataURI(t) + `" style="display:block;width:40px;height:40px;` + style + `">` + defs +
		`</body></html>`
}

func clipURLAssertProbes(t *testing.T, name, source string, probes []struct {
	x, y int
	red  bool
}) {
	t.Helper()

	img := clipLayoutOpImage(t, source)

	for _, probe := range probes {
		if got := clipPixel(t, img, probe.x, probe.y) == clipRedPx(); got != probe.red {
			t.Errorf("%s: pixel (%d,%d) red=%v, want %v", name, probe.x, probe.y, got, probe.red)
		}
	}
}

func TestPrintClipPathURLCircleUserSpace(t *testing.T) {
	t.Parallel()

	defs := `<svg width="0" height="0"><defs><clipPath id="cp">` +
		`<circle cx="20" cy="20" r="12"/></clipPath></defs></svg>`

	probes := []struct {
		x, y int
		red  bool
	}{
		{20, 20, true},  // clip circle centre
		{20, 10, true},  // inside r=12 (dy=10)
		{20, 4, false},  // outside r=12 (dy=16)
		{1, 1, false},   // corner outside the circle
		{38, 38, false}, // opposite corner
	}

	clipURLAssertProbes(t, "userSpaceOnUse circle",
		clipURLImgSource(t, "clip-path:url(#cp)", defs), probes)

	// Control: same document without the reference paints every probe.
	clipURLAssertProbes(t, "no clip control",
		clipURLImgSource(t, "", defs), []struct {
			x, y int
			red  bool
		}{
			{20, 20, true}, {20, 4, true}, {1, 1, true},
		})
}

func TestPrintClipPathURLTransformOnClipPath(t *testing.T) {
	t.Parallel()

	// A transform on the <clipPath> element shifts a left-half rect clip
	// (x 0..20) into the right half (x 20..40).
	defs := `<svg width="0" height="0"><defs><clipPath id="cp" transform="translate(20 0)">` +
		`<rect x="0" y="0" width="20" height="40"/></clipPath></defs></svg>`

	clipURLAssertProbes(t, "clipPath transform translate(20 0)",
		clipURLImgSource(t, "clip-path:url(#cp)", defs), []struct {
			x, y int
			red  bool
		}{
			{30, 20, true},  // inside shifted rect
			{10, 20, false}, // outside shifted rect
			{1, 1, false},   // corner stays bare
		})

	// A transform on the clip child shifts the same rect.
	childDefs := `<svg width="0" height="0"><defs><clipPath id="cp">` +
		`<rect x="0" y="0" width="20" height="40" transform="translate(20 0)"/></clipPath></defs></svg>`

	clipURLAssertProbes(t, "child transform translate(20 0)",
		clipURLImgSource(t, "clip-path:url(#cp)", childDefs), []struct {
			x, y int
			red  bool
		}{
			{30, 20, true}, {10, 20, false}, {1, 1, false},
		})
}

func TestPrintClipPathURLObjectBoundingBox(t *testing.T) {
	t.Parallel()

	// objectBoundingBox: circle (0.5,0.5) r=0.25 over a 40x20px box is
	// the ellipse centred (20,10) with radii (10,5).
	src := clipRedDataURI(t)
	source := `<html><head><style>body{margin:0}</style></head><body style="margin:0">` +
		`<img src="` + src + `" style="display:block;width:40px;height:20px;clip-path:url(#cp)">` +
		`<svg width="0" height="0"><defs><clipPath id="cp" clipPathUnits="objectBoundingBox">` +
		`<circle cx="0.5" cy="0.5" r="0.25"/></clipPath></defs></svg></body></html>`

	clipURLAssertProbes(t, "objectBoundingBox circle", source, []struct {
		x, y int
		red  bool
	}{
		{20, 10, true},  // ellipse centre
		{28, 10, true},  // inside x radius (dx=8<10)
		{32, 10, false}, // past x radius (dx=12>10)
		{20, 16, false}, // past y radius (dy=6>5)
		{1, 1, false},   // corner outside the ellipse
	})
}

func TestPrintClipPathURLMissingAndMalformed(t *testing.T) {
	t.Parallel()

	defs := `<svg width="0" height="0"><defs><clipPath id="cp">` +
		`<circle cx="20" cy="20" r="12"/></clipPath></defs></svg>`

	probes := []struct {
		x, y int
		red  bool
	}{
		{20, 20, true}, {1, 1, true},
	}

	for _, tc := range []struct {
		name  string
		style string
	}{
		{"missing id keeps paint", "clip-path:url(#missing)"},
		{"empty id keeps paint", "clip-path:url(#)"},
		{"external fragment keeps paint", "clip-path:url(other.svg#cp)"},
		{"bare name keeps paint", "clip-path:url(cp)"},
		{"malformed keeps paint", "clip-path:bogus"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			clipURLAssertProbes(t, tc.name, clipURLImgSource(t, tc.style, defs), probes)
		})
	}

	// A malformed url() declaration after a valid basic shape keeps the
	// basic shape: the cascade gate rejects the malformed reference, so
	// the earlier valid declaration wins.
	clipURLAssertProbes(t, "malformed url after valid basic shape",
		clipURLImgSource(t, "clip-path:inset(25%);clip-path:url(#)", defs), []struct {
			x, y int
			red  bool
		}{
			{20, 20, true}, {1, 1, false},
		})
}

func TestPrintClipPathURLInlineImage(t *testing.T) {
	t.Parallel()

	// The same reference on an inline (non-block) img goes through the
	// inline image paint path.
	src := clipRedDataURI(t)
	source := `<html><head><style>body{margin:0}</style></head><body style="margin:0">` +
		`<img src="` + src + `" style="width:40px;height:40px;clip-path:url(#cp)">` +
		`<svg width="0" height="0"><defs><clipPath id="cp">` +
		`<circle cx="20" cy="20" r="12"/></clipPath></defs></svg></body></html>`

	clipURLAssertProbes(t, "inline img circle", source, []struct {
		x, y int
		red  bool
	}{
		{20, 20, true}, {1, 1, false},
	})
}

func TestPrintClipPathURLBackgroundImage(t *testing.T) {
	t.Parallel()

	// A div background-image raster layer masks through the same settled
	// shape (background paint path).
	src := clipRedDataURI(t)
	style := "width:40px;height:40px;background-image:url(" + src +
		");background-size:40px 40px;clip-path:url(#cp)"

	source := `<html><head><style>body{margin:0}</style></head><body style="margin:0">` +
		`<div style="` + style + `"></div>` +
		`<svg width="0" height="0"><defs><clipPath id="cp">` +
		`<circle cx="20" cy="20" r="12"/></clipPath></defs></svg></body></html>`

	clipURLAssertProbes(t, "background circle", source, []struct {
		x, y int
		red  bool
	}{
		{20, 20, true}, {1, 1, false},
	})
}

func TestPrintClipPathURLClipRuleEvenOddChild(t *testing.T) {
	t.Parallel()

	// clip-rule on the clip child applies to that child geometry: the
	// pentagram centre (double wound) is a hole under evenodd and stays
	// painted under the nonzero default (pre-existing star test).
	defs := `<svg width="0" height="0"><defs><clipPath id="star">` +
		`<polygon points="20,4 29.4,33 4.8,15 35.2,15 10.6,33" clip-rule="evenodd"/></clipPath></defs></svg>`

	clipURLAssertProbes(t, "evenodd child star",
		clipURLImgSource(t, "clip-path:url(#star)", defs), []struct {
			x, y int
			red  bool
		}{
			{20, 20, false}, // double-wound centre is a hole
			{20, 8, true},   // top arm stays painted
			{1, 1, false},   // corner outside the star
		})
}
