package convert

import "testing"

// Phase 101.2.17 (stroke-origin) and 101.2.18 (stroke-position) PDF
// proof. Upstream grammar (declared_svgpaint.go:138,149-152): origin
// is one keyword of match-parent, fill-box, stroke-box, content-box,
// padding-box, border-box; position is a comma list of one to four
// length, percentage or keyword tokens (svgPaintPosition, :284-297).
// Upstream consumer (paint_ext_tile.go:48-60,67-84;
// paint_ext_emit.go:153-187,267-272): the origin box is the fill box
// grown by half the stroke width for stroke-box and border-box, and
// the fill box itself for every other value; tiles are then laid out
// in that box by tilelayout.Position (free space is box minus tile)
// and repeat starts step by the tile size. The local consumer is
// EmulateSVGStrokeImageTiles (internal/svg/stroke_image.go) over
// the stroke tile layout in internal/svg/stroke_repeat.go; the
// stroke origin box and position token handling live in
// internal/svg/stroke_origin.go.
//
// Geometry (pair 2 style): a 48x24 rect at (8,8) in a 64x40 viewBox,
// stroke width 6, shape bounds (8,8)-(56,32), top stroke band
// y 5-11, left band x 5-11. With stroke-size:12px 12px the fill-box
// tiles start at x 8,20,32,44; stroke-box grows the origin box by 3
// on every side so tiles start at 5,17,29,41,53 (a 3 unit shift);
// stroke-position:6px 0px moves the starts to 14,26,38 (a 6 unit
// shift). The horizontal gradient runs red to blue across each tile,
// so probe (31,8) sits at fraction 11/12 (blue) under fill-box and
// 2/12 (red) under stroke-box.

const strokeOriginVertGradient = `<linearGradient id="gv" x1="0%" y1="0%" x2="0%" y2="100%">` +
	`<stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/></linearGradient>`

const strokeOriginVertBody = `<svg width="64" height="40" viewBox="0 0 64 40">` + strokeOriginVertGradient +
	`<rect id="r" x="8" y="8" width="48" height="24" fill="none" stroke-width="6"/></svg>`

// strokeOriginRules builds the #r rule for the horizontal gradient
// body: the tiled stroke-image paint plus extra declarations.
func strokeOriginRules(extra string) string {
	return "#r{stroke-image:url(#g);stroke-size:12px 12px" + extra + "}"
}

// strokeOriginVertRules is strokeOriginRules for the vertical body.
func strokeOriginVertRules(extra string) string {
	return "#r{stroke-image:url(#gv);stroke-size:12px 12px" + extra + "}"
}

// strokeOriginMid asserts a probe is painted (opaque) but neither red
// nor blue dominant: the tile fraction there is near the middle.
func strokeOriginMid(t *testing.T, label string, data []byte, x, y float64) {
	t.Helper()

	color, mask := strokeImagePixel(t, data, x, y)

	if mask < 200 {
		t.Errorf("%s: probe (%g,%g) mask %d, want an opaque stroke band pixel", label, x, y, mask)
	}

	red, blue := int(color[0]), int(color[2])

	if red-blue > 60 || blue-red > 60 {
		t.Errorf("%s: probe (%g,%g) = %v, want neither red nor blue dominant by more than 60", label, x, y, color)
	}
}

// TestPrintSVGStrokeOriginTiles covers 101.2.17: with a fixed
// stroke-size, stroke-box (and border-box, which upstream maps to
// the same grown box) shifts every tile start by 3 units, flipping
// probes (31,8) and (18,8) from blue to red. Every other accepted
// origin value maps to the fill box upstream, so it equals the
// control with no origin declaration.
func TestPrintSVGStrokeOriginTiles(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, strokeOriginRules(""), strokeImagePlainBody)
	strokeBox := printSVGStrokeCase(t, strokeOriginRules(";stroke-origin:stroke-box"), strokeImagePlainBody)

	strokeImageDominant(t, "fill-box origin tile end", control, 31, 8, false)
	strokeImageDominant(t, "fill-box origin tile end", control, 18, 8, false)
	strokeImageDominant(t, "stroke-box origin tile start", strokeBox, 31, 8, true)
	strokeImageDominant(t, "stroke-box origin tile start", strokeBox, 18, 8, true)
	svgStrokeDiffer(t, "stroke-box origin vs fill-box control", control, strokeBox)

	borderBox := printSVGStrokeCase(t, strokeOriginRules(";stroke-origin:border-box"), strokeImagePlainBody)
	svgStrokeSame(t, "border-box equals stroke-box grown box", strokeBox, borderBox)

	for _, origin := range []string{"fill-box", "content-box", "padding-box", "match-parent"} {
		got := printSVGStrokeCase(t, strokeOriginRules(";stroke-origin:"+origin), strokeImagePlainBody)
		svgStrokeSame(t, "stroke-origin:"+origin, control, got)
	}
}

// TestPrintSVGStrokePositionTiles covers 101.2.18: a 6px x offset
// moves the tile starts from 8,20,32 to 14,26,38, turning probe
// (25,8) blue and (15,8) red where the control sits near the tile
// middle; a 6px y offset does the same on the vertical gradient at
// (8,25) and (8,15). The two-axis form moves both axes at once.
func TestPrintSVGStrokePositionTiles(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, strokeOriginRules(""), strokeImagePlainBody)
	xShift := printSVGStrokeCase(t, strokeOriginRules(";stroke-position:6px 0px"), strokeImagePlainBody)

	strokeOriginMid(t, "no position x middle", control, 25, 8)
	strokeOriginMid(t, "no position x middle", control, 15, 8)
	strokeImageDominant(t, "x shifted tile end", xShift, 25, 8, false)
	strokeImageDominant(t, "x shifted tile start", xShift, 15, 8, true)
	svgStrokeDiffer(t, "stroke-position 6px 0px vs control", control, xShift)

	// 4.5pt is 6px at 96/72, and 0.375pc is 6px at 16px per pc
	// (upstream paintExtLength units); both land on the same tiles.
	ptShift := printSVGStrokeCase(t, strokeOriginRules(";stroke-position:4.5pt 0px"), strokeImagePlainBody)
	svgStrokeSame(t, "stroke-position 4.5pt equals 6px", xShift, ptShift)

	pcShift := printSVGStrokeCase(t, strokeOriginRules(";stroke-position:0.375pc 0px"), strokeImagePlainBody)
	svgStrokeSame(t, "stroke-position 0.375pc equals 6px", xShift, pcShift)

	vertControl := printSVGStrokeCase(t, strokeOriginVertRules(""), strokeOriginVertBody)
	yShift := printSVGStrokeCase(t, strokeOriginVertRules(";stroke-position:0px 6px"), strokeOriginVertBody)

	strokeOriginMid(t, "no position y middle", vertControl, 8, 25)
	strokeOriginMid(t, "no position y middle", vertControl, 8, 15)
	strokeImageDominant(t, "y shifted tile end", yShift, 8, 25, false)
	strokeImageDominant(t, "y shifted tile start", yShift, 8, 15, true)
	svgStrokeDiffer(t, "stroke-position 0px 6px vs control", vertControl, yShift)

	twoAxis := printSVGStrokeCase(t, strokeOriginRules(";stroke-position:6px 6px"), strokeImagePlainBody)
	strokeImageDominant(t, "two-axis tile end", twoAxis, 25, 8, false)
	strokeImageDominant(t, "two-axis tile start", twoAxis, 15, 8, true)
	svgStrokeDiffer(t, "stroke-position 6px 6px vs control", control, twoAxis)

	twoAxisVert := printSVGStrokeCase(t, strokeOriginVertRules(";stroke-position:6px 6px"), strokeOriginVertBody)
	strokeImageDominant(t, "two-axis vert tile end", twoAxisVert, 8, 25, false)
	strokeImageDominant(t, "two-axis vert tile start", twoAxisVert, 8, 15, true)
}

// TestPrintSVGStrokeOriginPositionDefaults covers the zero points
// and malformed handling: the default origin and a zero position
// equal the control digest, and a malformed repeat of either
// property keeps the earlier valid value.
func TestPrintSVGStrokeOriginPositionDefaults(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, strokeOriginRules(""), strokeImagePlainBody)
	strokeBox := printSVGStrokeCase(t, strokeOriginRules(";stroke-origin:stroke-box"), strokeImagePlainBody)
	xShift := printSVGStrokeCase(t, strokeOriginRules(";stroke-position:6px 0px"), strokeImagePlainBody)

	svgStrokeSame(t, "zero stroke-position equals control", control,
		printSVGStrokeCase(t, strokeOriginRules(";stroke-position:0px 0px"), strokeImagePlainBody))
	svgStrokeSame(t, "malformed stroke-origin alone equals control", control,
		printSVGStrokeCase(t, strokeOriginRules(";stroke-origin:bogus"), strokeImagePlainBody))
	svgStrokeSame(t, "malformed stroke-position alone equals control", control,
		printSVGStrokeCase(t, strokeOriginRules(";stroke-position:bogus"), strokeImagePlainBody))

	svgStrokeSame(t, "malformed stroke-origin keeps stroke-box", strokeBox,
		printSVGStrokeCase(t, strokeOriginRules(";stroke-origin:stroke-box;stroke-origin:bogus"), strokeImagePlainBody))
	svgStrokeSame(t, "malformed stroke-position keeps 6px", xShift,
		printSVGStrokeCase(t, strokeOriginRules(";stroke-position:6px 0px;stroke-position:left bogus"), strokeImagePlainBody))
}
