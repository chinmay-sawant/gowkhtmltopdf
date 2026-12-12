package convert

import "testing"

// Phase 101.2.19 (stroke-repeat) and 101.2.20 (stroke-size) PDF
// proof. Upstream grammar (declared_svgpaint.go:153-156,299-346):
// stroke-repeat is one keyword (repeat-x, repeat-y, repeat, space,
// round, no-repeat) or two of repeat, space, round, no-repeat;
// stroke-size is cover, contain, or one or two of auto, a
// non-negative length and a non-negative percentage. Upstream tile
// math (internal/tilelayout Rects, TileSize, RepeatModes, AxisStarts;
// internal/svg/paint_ext_tile.go paintExtTileRects with
// paintExtLength): the origin box is the size basis, round rescales
// the tile to a whole count across the box, space keeps the tile and
// spreads the starts between the box edges, and a repeat mode tiles
// over the stroke-box cover while no-repeat places one tile at the
// positioned origin and leaves the rest of the band unpainted. The
// local consumer is srStrokeTileRects (internal/svg/stroke_repeat.go)
// over EmulateSVGStrokeImageTiles.
//
// Geometry (pair 2 style): a 48x24 rect at (8,8) in a 64x40 viewBox,
// stroke width 6, origin box (8,8)-(56,32), top band y 5-11, bottom
// band y 29-35, left band x 5-11. The horizontal gradient runs red
// to blue across each tile. With a 12px tile under repeat the starts
// are x -4,8,20,32,44,56 and y -4,8,20,32 over the cover.

func strokeRepeatEmpty(t *testing.T, label string, data []byte, x, y float64) {
	t.Helper()

	_, mask := strokeImagePixel(t, data, x, y)

	if mask >= 200 {
		t.Errorf("%s: probe (%g,%g) mask %d, want an unpainted transparent pixel", label, x, y, mask)
	}
}

// TestPrintSVGStrokeRepeatModes covers the repeat modes at a fixed
// 12px tile: repeat restarts the gradient along the whole band,
// no-repeat paints only the single tile at (8,8)-(20,20), repeat-x
// tiles the top band but not the bottom, repeat-y tiles the left
// band but not the top right.
func TestPrintSVGStrokeRepeatModes(t *testing.T) {
	t.Parallel()

	base := "#r{stroke-image:url(#g);stroke-size:12px 12px"

	repeat := printSVGStrokeCase(t, base+"}", strokeImagePlainBody)
	strokeImageDominant(t, "repeat tile start", repeat, 21, 8, true)
	strokeImageDominant(t, "repeat tile end", repeat, 31, 8, false)
	strokeImageDominant(t, "repeat bottom band", repeat, 9, 30, true)

	noRepeat := printSVGStrokeCase(t, base+";stroke-repeat:no-repeat}", strokeImagePlainBody)
	strokeImageDominant(t, "no-repeat single tile", noRepeat, 10, 9, true)
	strokeRepeatEmpty(t, "no-repeat past the tile", noRepeat, 21, 8)
	strokeRepeatEmpty(t, "no-repeat bottom band", noRepeat, 9, 30)
	svgStrokeDiffer(t, "no-repeat vs repeat", repeat, noRepeat)

	repeatX := printSVGStrokeCase(t, base+";stroke-repeat:repeat-x}", strokeImagePlainBody)
	strokeImageDominant(t, "repeat-x top tile start", repeatX, 21, 9, true)
	strokeImageDominant(t, "repeat-x top tile end", repeatX, 31, 9, false)
	strokeRepeatEmpty(t, "repeat-x bottom band", repeatX, 21, 32)
	svgStrokeDiffer(t, "repeat-x vs repeat", repeat, repeatX)
	svgStrokeDiffer(t, "repeat-x vs no-repeat", noRepeat, repeatX)

	repeatY := printSVGStrokeCase(t, base+";stroke-repeat:repeat-y}", strokeImagePlainBody)
	strokeImageDominant(t, "repeat-y left band", repeatY, 10, 25, true)
	strokeRepeatEmpty(t, "repeat-y top right", repeatY, 54, 8)
	strokeRepeatEmpty(t, "repeat-y top past the tile", repeatY, 21, 8)
	svgStrokeDiffer(t, "repeat-y vs repeat", repeat, repeatY)
	svgStrokeDiffer(t, "repeat-y vs repeat-x", repeatX, repeatY)

	// Explicit repeat and the two-token form land on the same tiles
	// as the default repeat.
	svgStrokeSame(t, "explicit repeat equals the default repeat", repeat,
		printSVGStrokeCase(t, base+";stroke-repeat:repeat}", strokeImagePlainBody))
	svgStrokeSame(t, "repeat no-repeat on the y axis equals repeat-x tiles", repeatX,
		printSVGStrokeCase(t, base+";stroke-repeat:repeat no-repeat}", strokeImagePlainBody))
}

// TestPrintSVGStrokeRepeatSpaceRound covers the distribution modes.
// Space at 10px: 4 tiles across the 48 box with a 2.666... gap, so
// starts are 8, 20.666..., 33.333..., 46 and probe (19,8) falls in
// the gap while (21,8) starts a tile. Round at 14px: the tile
// stretches to 48/round(48/14)=16 wide, so starts are 8, 24, 40 and
// probe (23,8) is blue at fraction 15/16 where plain repeat at 14px
// (starts 8, 22, 36) puts it red at fraction 1/14.
func TestPrintSVGStrokeRepeatSpaceRound(t *testing.T) {
	t.Parallel()

	space := printSVGStrokeCase(t,
		"#r{stroke-image:url(#g);stroke-repeat:space;stroke-size:10px 10px}", strokeImagePlainBody)

	repeat10 := printSVGStrokeCase(t,
		"#r{stroke-image:url(#g);stroke-size:10px 10px}", strokeImagePlainBody)

	strokeRepeatEmpty(t, "space gap probe", space, 19, 9)
	strokeImageDominant(t, "space tile start", space, 21, 9, true)
	strokeImageDominant(t, "space tile end", space, 30, 9, false)
	strokeImageDominant(t, "space last tile start", space, 47, 9, true)
	strokeImageDominant(t, "repeat fills the space gap", repeat10, 19, 9, true)
	svgStrokeDiffer(t, "space vs repeat at 10px", repeat10, space)

	round := printSVGStrokeCase(t,
		"#r{stroke-image:url(#g);stroke-repeat:round;stroke-size:14px 14px}", strokeImagePlainBody)

	repeat14 := printSVGStrokeCase(t,
		"#r{stroke-image:url(#g);stroke-size:14px 14px}", strokeImagePlainBody)

	strokeImageDominant(t, "round stretched tile end", round, 23, 8, false)
	strokeImageDominant(t, "round stretched tile start", round, 25, 8, true)
	strokeImageDominant(t, "repeat 14px tile start at 22", repeat14, 23, 8, true)
	svgStrokeDiffer(t, "round vs repeat at 14px", repeat14, round)
}

// TestPrintSVGStrokeSizeCases covers the size grammar outcomes:
// percentages of the origin box, one value (auto other axis = box
// edge), one axis auto under no-repeat (the tile height or width is
// observable through coverage), absolute units, cover, and the
// defaults equaling the pair 2 control digests.
func TestPrintSVGStrokeSizeCases(t *testing.T) {
	t.Parallel()

	px12 := printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:12px 12px}", strokeImagePlainBody)
	untiled := printSVGStrokeCase(t, "#r{stroke-image:url(#g)}", strokeImagePlainBody)

	svgStrokeSame(t, "stroke-size 25% 50% equals 12px 12px (percent of the 48x24 origin box)", px12,
		printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:25% 50%}", strokeImagePlainBody))

	autoCase := printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:12px auto}", strokeImagePlainBody)
	svgStrokeSame(t, "single stroke-size 12px equals 12px auto", autoCase,
		printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:12px}", strokeImagePlainBody))

	// 12px auto under no-repeat is a 12x24 tile reaching the bottom
	// band at (9,31); 12px 12px under no-repeat stops at y=20.
	autoTall := printSVGStrokeCase(t,
		"#r{stroke-image:url(#g);stroke-repeat:no-repeat;stroke-size:12px auto}", strokeImagePlainBody)
	strokeImageDominant(t, "12px auto tile reaches the bottom band", autoTall, 9, 31, true)

	autoWide := printSVGStrokeCase(t,
		"#r{stroke-image:url(#g);stroke-repeat:no-repeat;stroke-size:auto 12px}", strokeImagePlainBody)
	strokeImageDominant(t, "auto 12px tile reaches the right band", autoWide, 54, 9, false)
	strokeRepeatEmpty(t, "auto 12px tile stops above the bottom band", autoWide, 54, 31)

	square := printSVGStrokeCase(t,
		"#r{stroke-image:url(#g);stroke-repeat:no-repeat;stroke-size:12px 12px}", strokeImagePlainBody)
	strokeRepeatEmpty(t, "12px 12px tile stops above the bottom band", square, 9, 31)
	svgStrokeDiffer(t, "12px auto vs 12px 12px under no-repeat", autoTall, square)

	// Absolute units paintExtLength converts: 0.125in and 9pt are
	// both exactly 12 user units.
	svgStrokeSame(t, "stroke-size 0.125in equals 12px", px12,
		printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:0.125in 12px}", strokeImagePlainBody))
	svgStrokeSame(t, "stroke-size 9pt equals 12px", px12,
		printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:9pt 9pt}", strokeImagePlainBody))

	// Cover, auto and a lone repeat all give the origin-box tile
	// repeated over the cover, so they equal each other. They differ
	// from the untiled paint only in the fringe outside the bounds
	// (x<8 or y<8 parts of the band), where the neighbouring tile
	// copy paints instead of the clamped untiled gradient.
	coverCase := printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:cover}", strokeImagePlainBody)
	svgStrokeSame(t, "stroke-size cover equals stroke-size auto", coverCase,
		printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:auto}", strokeImagePlainBody))
	svgStrokeSame(t, "stroke-repeat alone equals stroke-size auto", coverCase,
		printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-repeat:repeat}", strokeImagePlainBody))
	svgStrokeDiffer(t, "origin-box tile over the cover vs untiled fringe", untiled, coverCase)
	svgStrokeSame(t, "explicit two-axis 12px equals the pair 2 size-only control", px12,
		printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:12px 12px}", strokeImagePlainBody))
}

// TestPrintSVGStrokeRepeatSizeMalformed: a malformed repeat or size
// keeps the earlier valid value, and a malformed value alone paints
// like the control (grammar drops it before the bake; a malformed
// standalone attribute fails the tile layout and paints untiled).
func TestPrintSVGStrokeRepeatSizeMalformed(t *testing.T) {
	t.Parallel()

	px12 := printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:12px 12px}", strokeImagePlainBody)
	noRepeat := printSVGStrokeCase(t,
		"#r{stroke-image:url(#g);stroke-repeat:no-repeat;stroke-size:12px 12px}", strokeImagePlainBody)

	untiled := printSVGStrokeCase(t, "#r{stroke-image:url(#g)}", strokeImagePlainBody)

	svgStrokeSame(t, "malformed stroke-repeat keeps no-repeat", noRepeat,
		printSVGStrokeCase(t,
			"#r{stroke-image:url(#g);stroke-repeat:no-repeat;stroke-size:12px 12px;stroke-repeat:bogus}",
			strokeImagePlainBody))
	svgStrokeSame(t, "malformed stroke-size keeps 12px", px12,
		printSVGStrokeCase(t,
			"#r{stroke-image:url(#g);stroke-size:12px 12px;stroke-size:bogus}",
			strokeImagePlainBody))
	svgStrokeSame(t, "malformed stroke-repeat alone equals the default repeat", px12,
		printSVGStrokeCase(t,
			"#r{stroke-image:url(#g);stroke-size:12px 12px;stroke-repeat:bogus}",
			strokeImagePlainBody))
	svgStrokeSame(t, "malformed stroke-size alone equals untiled", untiled,
		printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:bogus}", strokeImagePlainBody))
	svgStrokeSame(t, "negative stroke-size alone equals untiled", untiled,
		printSVGStrokeCase(t, "#r{stroke-image:url(#g);stroke-size:-12px}", strokeImagePlainBody))
	svgStrokeSame(t, "three-token stroke-repeat keeps the default repeat at 12px", px12,
		printSVGStrokeCase(t,
			"#r{stroke-image:url(#g);stroke-size:12px 12px;stroke-repeat:repeat repeat repeat}",
			strokeImagePlainBody))

	// Standalone attributes bypass the layout grammar: a bogus
	// repeat attribute fails the raster tile layout, so the authored
	// stroke paints untiled across the bounds.
	authoredBody := `<svg width="64" height="40" viewBox="0 0 64 40">` + strokeImageGradient +
		`<rect id="r" x="8" y="8" width="48" height="24" fill="none" stroke="url(#g)" stroke-width="6"/></svg>`

	attrBogusBody := `<svg width="64" height="40" viewBox="0 0 64 40">` + strokeImageGradient +
		`<rect id="r" x="8" y="8" width="48" height="24" fill="none" stroke="url(#g)" stroke-width="6" stroke-size="12px ` +
		`12px" stroke-repeat="bogus"/></svg>`

	svgStrokeSame(t, "bogus stroke-repeat attribute paints untiled like authored stroke",
		printSVGStrokeCase(t, "#r{}", authoredBody),
		printSVGStrokeCase(t, "#r{}", attrBogusBody))
}
