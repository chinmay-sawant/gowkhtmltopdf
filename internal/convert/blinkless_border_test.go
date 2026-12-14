package convert

import (
	"math"
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 100.3 physical border halves. Each case paints a 120x60pt
// border-box div with fixed geometry so stroke width, color, edge
// position and the inner span offset can be read exactly from page ops.
// Controls differ by one declaration (or one declaration value).

const borderSideTol = 0.1

func borderRed() [3]float64 { return [3]float64{1, 0, 0} }

func borderGreen() [3]float64 { return [3]float64{0, 1, 0} }

func borderBlue() [3]float64 { return [3]float64{0, 0, 1} }

func borderYellow() [3]float64 { return [3]float64{1, 1, 0} }

func borderSideOps(t *testing.T, decl string) *pdf.PageOps {
	t.Helper()

	rules := "div{box-sizing:border-box;width:120pt;height:60pt;background:#ffffff;" + decl +
		"}span{display:block;height:100%;background:#00ff00}"

	return printBoxOps(t, rules, "<div><span></span></div>", true)
}

func borderSideNear(got, want float64) bool {
	return math.Abs(got-want) <= borderSideTol
}

func borderSideColorNear(got, want [3]float64) bool {
	for i := range got {
		if math.Abs(got[i]-want[i]) > 0.01 {
			return false
		}
	}

	return true
}

// borderSideBoxes returns the div border-box fill and the span content
// fill. Offsets between them are the layout border widths (padding is 0).
func borderSideBoxes(t *testing.T, ops *pdf.PageOps) (pdf.FillRect, pdf.FillRect) {
	t.Helper()

	var div, span pdf.FillRect

	var divs, spans int

	for _, fill := range ops.Fills {
		switch {
		case borderSideColorNear(fill.Color, [3]float64{1, 1, 1}):
			div, divs = fill, divs+1
		case borderSideColorNear(fill.Color, borderGreen()):
			span, spans = fill, spans+1
		}
	}

	if divs != 1 || spans != 1 {
		t.Fatalf("expected one div and one span fill, got %d/%d in %v", divs, spans, ops.Fills)
	}

	if !borderSideNear(div.W, 120) || !borderSideNear(div.H, 60) || !borderSideNear(div.X, 0) {
		t.Fatalf("unexpected div border box %+v", div)
	}

	return div, span
}

// borderSideOffsets returns layout border widths in TRBL order.
func borderSideOffsets(div, span pdf.FillRect) [4]float64 {
	return [4]float64{
		(div.Y + div.H) - (span.Y + span.H),
		(div.X + div.W) - (span.X + span.W),
		span.Y - div.Y,
		span.X - div.X,
	}
}

func borderSideCheckOffsets(t *testing.T, label string, got, want [4]float64) {
	t.Helper()

	for i := range got {
		if !borderSideNear(got[i], want[i]) {
			t.Errorf("%s: offsets TRBL %v, want %v", label, got, want)

			return
		}
	}
}

// borderSideSegments returns stroked segments on one edge band. Curve
// chords (radius arcs) are diagonal and never match the axis filters.
func borderSideSegments(ops *pdf.PageOps, div pdf.FillRect, side string) []pdf.StrokeSegment {
	var out []pdf.StrokeSegment

	top, bottom := div.Y+div.H, div.Y
	left, right := div.X, div.X+div.W

	for _, seg := range ops.Strokes {
		horizontal := math.Abs(seg.Y1-seg.Y2) <= 0.01
		vertical := math.Abs(seg.X1-seg.X2) <= 0.01

		if borderSideSegmentOnSide(seg, side, horizontal, vertical, top, bottom, left, right) {
			out = append(out, seg)
		}
	}

	return out
}

// borderSideSegmentOnSide reports whether seg lies on the named
// edge band of the div box.
func borderSideSegmentOnSide(
	seg pdf.StrokeSegment, side string, horizontal, vertical bool, top, bottom, left, right float64,
) bool {
	switch side {
	case "top":
		return horizontal && math.Abs(seg.Y1-top) <= 6.5
	case "bottom":
		return horizontal && math.Abs(seg.Y1-bottom) <= 6.5
	case "left":
		return vertical && math.Abs(seg.X1-left) <= 6.5
	case "right":
		return vertical && math.Abs(seg.X1-right) <= 6.5
	}

	return false
}

func borderSideRequire(t *testing.T, label string, ops *pdf.PageOps, div pdf.FillRect,
	side string, width float64, color [3]float64,
) []pdf.StrokeSegment {
	t.Helper()

	segs := borderSideSegments(ops, div, side)
	if len(segs) == 0 {
		t.Fatalf("%s: no %s stroke segments in %v", label, side, ops.Strokes)
	}

	for _, seg := range segs {
		if !borderSideNear(seg.Width, width) || !borderSideColorNear(seg.Color, color) {
			t.Fatalf("%s: %s segment %+v, want width %g color %v", label, side, seg, width, color)
		}
	}

	return segs
}

// borderSideRequireSome requires at least one segment of the given
// width and color on the edge band. The rounded unequal case also
// carries the full base stroke, so band exclusivity does not hold there.
func borderSideRequireSome(t *testing.T, label string, ops *pdf.PageOps, div pdf.FillRect,
	side string, width float64, color [3]float64,
) []pdf.StrokeSegment {
	t.Helper()

	var out []pdf.StrokeSegment

	for _, seg := range borderSideSegments(ops, div, side) {
		if borderSideNear(seg.Width, width) && borderSideColorNear(seg.Color, color) {
			out = append(out, seg)
		}
	}

	if len(out) == 0 {
		t.Fatalf("%s: no %s segment width %g color %v in %v", label, side, width, color, ops.Strokes)
	}

	return out
}

// borderSideDotFills returns filled squares of one color. A dotted
// fragment inset by its own width collapses to a point op, which the
// painter emits as a filled square (paint.go drawLine collapse branch).
func borderSideDotFills(ops *pdf.PageOps, color [3]float64) []pdf.FillRect {
	var out []pdf.FillRect

	for _, fill := range ops.Fills {
		if borderSideColorNear(fill.Color, color) {
			out = append(out, fill)
		}
	}

	return out
}

// borderSideCheckOverrideOrder pins later shorthand/longhand
// winning per side.
func borderSideCheckOverrideOrder(t *testing.T) {
	t.Helper()

	t.Run("border-side-override-order", func(t *testing.T) {
		t.Parallel()

		later := borderSideOps(t, "border:3pt solid #ff0000;border-top:5pt solid #0000ff")
		div, span := borderSideBoxes(t, later)
		borderSideCheckOffsets(t, "later side", borderSideOffsets(div, span), [4]float64{5, 3, 3, 3})
		borderSideRequire(t, "later side top", later, div, "top", 5, borderBlue())
		borderSideRequire(t, "later side bottom", later, div, "bottom", 3, borderRed())

		earlier := borderSideOps(t, "border-top:5pt solid #0000ff;border:3pt solid #ff0000")
		eDiv, eSpan := borderSideBoxes(t, earlier)
		borderSideCheckOffsets(t, "later border", borderSideOffsets(eDiv, eSpan), [4]float64{3, 3, 3, 3})
		borderSideRequire(t, "later border top", earlier, eDiv, "top", 3, borderRed())
	})

	for _, tc := range []struct {
		side    string
		decl    string
		offsets [4]float64
		center  func(div pdf.FillRect) (horizontal bool, at float64)
	}{
		{"top", "border-top:4pt solid #ff0000", [4]float64{4, 0, 0, 0},
			func(d pdf.FillRect) (bool, float64) { return true, d.Y + d.H - 2 }},
		{"right", "border-right:4pt solid #ff0000", [4]float64{0, 4, 0, 0},
			func(d pdf.FillRect) (bool, float64) { return false, d.X + d.W - 2 }},
		{"bottom", "border-bottom:4pt solid #ff0000", [4]float64{0, 0, 4, 0},
			func(d pdf.FillRect) (bool, float64) { return true, d.Y + 2 }},
		{"left", "border-left:4pt solid #ff0000", [4]float64{0, 0, 0, 4},
			func(d pdf.FillRect) (bool, float64) { return false, d.X + 2 }},
	} {
		t.Run(tc.side+"-shorthand", func(t *testing.T) {
			t.Parallel()

			got := borderSideOps(t, tc.decl)
			div, span := borderSideBoxes(t, got)
			borderSideCheckOffsets(t, tc.decl, borderSideOffsets(div, span), tc.offsets)

			if len(got.Strokes) != 1 {
				t.Fatalf("%s: strokes %v, want 1", tc.decl, got.Strokes)
			}

			segs := borderSideRequire(t, tc.decl, got, div, tc.side, 4, borderRed())
			horizontal, at := tc.center(div)

			coord := segs[0].Y1
			if !horizontal {
				coord = segs[0].X1
			}

			if !borderSideNear(coord, at) {
				t.Errorf("%s: centerline at %g, want %g (mixed-width half inset)", tc.decl, coord, at)
			}
		})
	}
}

func TestPrintBorderSideShorthand(t *testing.T) {
	t.Parallel()

	t.Run("border", func(t *testing.T) {
		t.Parallel()

		control := borderSideOps(t, "")
		cDiv, cSpan := borderSideBoxes(t, control)
		borderSideCheckOffsets(t, "control", borderSideOffsets(cDiv, cSpan), [4]float64{})

		if len(control.Strokes) != 0 {
			t.Fatalf("control strokes %v, want none", control.Strokes)
		}

		got := borderSideOps(t, "border:3pt solid #ff0000")
		div, span := borderSideBoxes(t, got)
		borderSideCheckOffsets(t, "border", borderSideOffsets(div, span), [4]float64{3, 3, 3, 3})

		if len(got.Strokes) != 4 {
			t.Fatalf("border strokes %v, want 4 segments", got.Strokes)
		}

		for _, side := range []string{"top", "right", "bottom", "left"} {
			segs := borderSideRequire(t, "border", got, div, side, 3, borderRed())
			if len(segs) != 1 {
				t.Fatalf("border %s: %d segments, want 1", side, len(segs))
			}
		}

		top := borderSideSegments(got, div, "top")[0]
		if !borderSideNear(top.Y1, div.Y+div.H) || !borderSideNear(math.Min(top.X1, top.X2), div.X) ||
			!borderSideNear(math.Max(top.X1, top.X2), div.X+div.W) {
			t.Errorf("border top segment %+v, want full top edge", top)
		}
	})

	borderSideCheckOverrideOrder(t)

	borderSideCheckUnequalSides(t)
}

// borderSideCheckUnequalSides pins unequal side widths and
// the dashed/dotted segment counts.
// borderSideCheckUnequalLeftDots pins the dotted left fills
// as width-4 squares on the left edge.
func borderSideCheckUnequalLeftDots(t *testing.T, left []pdf.FillRect, div pdf.FillRect) {
	t.Helper()

	for _, fill := range left {
		if !borderSideNear(fill.X, div.X) || !borderSideNear(fill.W, 4) ||
			fill.Y < div.Y-0.1 || fill.Y+fill.H > div.Y+div.H+0.1 {
			t.Errorf("unequal left dot fill %+v, want width-4 square on left edge", fill)
		}
	}
}

func borderSideCheckUnequalSides(t *testing.T) {
	t.Helper()

	t.Run("unequal-sides", func(t *testing.T) {
		t.Parallel()

		decl := "border-top:2pt solid #ff0000;border-right:3pt dashed #00ff00;" +
			"border-bottom:5pt solid #0000ff;border-left:4pt dotted #ffff00"

		got := borderSideOps(t, decl)
		div, span := borderSideBoxes(t, got)
		borderSideCheckOffsets(t, "unequal", borderSideOffsets(div, span), [4]float64{2, 3, 5, 4})

		if segs := borderSideRequire(t, "unequal top", got, div, "top", 2, borderRed()); len(segs) != 1 {
			t.Errorf("unequal top: %d segments, want 1 solid", len(segs))
		}

		if segs := borderSideRequire(t, "unequal bottom", got, div, "bottom", 5, borderBlue()); len(segs) != 1 {
			t.Errorf("unequal bottom: %d segments, want 1 solid", len(segs))
		}

		right := borderSideRequire(t, "unequal right", got, div, "right", 3, borderGreen())
		left := borderSideDotFills(got, borderYellow())

		for _, seg := range right {
			if !borderSideNear(seg.X1, right[0].X1) {
				t.Fatalf("unequal right dashed segments not collinear: %v", right)
			}
		}

		borderSideCheckUnequalLeftDots(t, left, div)

		if len(right) < 2 || len(left) <= len(right) {
			t.Errorf("unequal: dashed right %d segments, dotted left %d fills, want dotted more", len(right), len(left))
		}
	})
}

// borderSideLonghandCheckWidthColor pins the width and color
// longhands for one side.
func borderSideLonghandCheckWidthColor(t *testing.T, side string) {
	t.Helper()

	prop := "border-" + side

	t.Run(side+"-width", func(t *testing.T) {
		t.Parallel()

		base := prop + "-style:solid;" + prop + "-color:#ff0000;"
		control := borderSideOps(t, base+prop+"-width:1pt")
		cDiv, cSpan := borderSideBoxes(t, control)
		borderSideRequire(t, "control", control, cDiv, side, 1, borderRed())

		got := borderSideOps(t, base+prop+"-width:4pt")
		div, span := borderSideBoxes(t, got)
		borderSideRequire(t, side+"-width", got, div, side, 4, borderRed())

		wantC, wantG := [4]float64{}, [4]float64{}
		idx := map[string]int{"top": 0, "right": 1, "bottom": 2, "left": 3}[side]
		wantC[idx], wantG[idx] = 1, 4
		borderSideCheckOffsets(t, "control", borderSideOffsets(cDiv, cSpan), wantC)
		borderSideCheckOffsets(t, side+"-width", borderSideOffsets(div, span), wantG)
	})

	t.Run(side+"-color", func(t *testing.T) {
		t.Parallel()

		base := prop + "-style:solid;" + prop + "-width:3pt;"
		control := borderSideOps(t, base+prop+"-color:#ff0000")
		cDiv, cSpan := borderSideBoxes(t, control)
		borderSideRequire(t, "control", control, cDiv, side, 3, borderRed())

		got := borderSideOps(t, base+prop+"-color:#0000ff")
		div, span := borderSideBoxes(t, got)
		borderSideRequire(t, side+"-color", got, div, side, 3, borderBlue())

		if borderSideOffsets(div, span) != borderSideOffsets(cDiv, cSpan) {
			t.Errorf("%s-color moved content: %v vs %v",
				side, borderSideOffsets(div, span), borderSideOffsets(cDiv, cSpan))
		}
	})
}

// borderSideLonghandCheckStyle pins the style longhand for one side.
func borderSideLonghandCheckStyle(t *testing.T, side string) {
	t.Helper()

	prop := "border-" + side

	t.Run(side+"-style", func(t *testing.T) {
		t.Parallel()

		base := prop + "-width:3pt;" + prop + "-color:#ff0000;"
		control := borderSideOps(t, base+prop+"-style:none")
		cDiv, cSpan := borderSideBoxes(t, control)

		if len(control.Strokes) != 0 {
			t.Fatalf("%s-style none: strokes %v, want none", side, control.Strokes)
		}

		got := borderSideOps(t, base+prop+"-style:solid")
		div, span := borderSideBoxes(t, got)

		if segs := borderSideRequire(t, side+"-style", got, div, side, 3, borderRed()); len(segs) != 1 {
			t.Fatalf("%s-style solid: %d segments, want 1", side, len(segs))
		}

		// Used width is 0 for style none, so the solid case moves
		// content inward by its width on this side only.
		idx := map[string]int{"top": 0, "right": 1, "bottom": 2, "left": 3}[side]
		wantNone, wantSolid := [4]float64{}, [4]float64{}
		wantSolid[idx] = 3

		borderSideCheckOffsets(t, "none", borderSideOffsets(cDiv, cSpan), wantNone)
		borderSideCheckOffsets(t, "solid", borderSideOffsets(div, span), wantSolid)

		dashed := borderSideOps(t, base+prop+"-style:dashed")
		dDiv, dSpan := borderSideBoxes(t, dashed)

		if segs := borderSideRequire(t, side+"-style dashed", dashed, dDiv, side, 3, borderRed()); len(segs) < 2 {
			t.Errorf("%s-style dashed: %d segments, want many", side, len(segs))
		}

		borderSideCheckOffsets(t, "dashed", borderSideOffsets(dDiv, dSpan), wantSolid)
	})
}

func TestPrintBorderSideLonghands(t *testing.T) {
	t.Parallel()

	for _, side := range []string{"top", "right", "bottom", "left"} {
		borderSideLonghandCheckWidthColor(t, side)
		borderSideLonghandCheckStyle(t, side)
	}
}

// borderSideCheckWidthGroup pins the border-width shorthand
// group and centerline insets.
func borderSideCheckWidthGroup(t *testing.T) {
	t.Helper()

	t.Run("border-width", func(t *testing.T) {
		t.Parallel()

		for _, tc := range []struct {
			value   string
			offsets [4]float64
		}{
			{"2pt 4pt 6pt 8pt", [4]float64{2, 4, 6, 8}},
			{"3pt 5pt", [4]float64{3, 5, 3, 5}},
			{"3pt 5pt 7pt", [4]float64{3, 5, 7, 5}},
			{"thin medium thick 2pt", [4]float64{0.75, 2.25, 3.75, 2}},
		} {
			base := "border-style:solid;border-color:#ff0000;border-width:"
			got := borderSideOps(t, base+tc.value)
			div, span := borderSideBoxes(t, got)
			borderSideCheckOffsets(t, tc.value, borderSideOffsets(div, span), tc.offsets)

			for i, side := range []string{"top", "right", "bottom", "left"} {
				borderSideRequire(t, tc.value+" "+side, got, div, side, tc.offsets[i], borderRed())
			}
		}

		// Mixed widths inset each centerline by half its own width.
		got := borderSideOps(t, "border-style:solid;border-color:#ff0000;border-width:2pt 4pt 6pt 8pt")
		div, _ := borderSideBoxes(t, got)

		for side, want := range map[string]float64{
			"top":    div.Y + div.H - 1,
			"right":  div.X + div.W - 2,
			"bottom": div.Y + 3,
			"left":   div.X + 4,
		} {
			seg := borderSideSegments(got, div, side)[0]
			coord := seg.Y1

			if side == "right" || side == "left" {
				coord = seg.X1
			}

			if !borderSideNear(coord, want) {
				t.Errorf("border-width %s centerline %g, want %g", side, coord, want)
			}
		}
	})
}

func TestPrintBorderSideShorthandGroups(t *testing.T) {
	t.Parallel()

	borderSideCheckWidthGroup(t)

	t.Run("border-width-order", func(t *testing.T) {
		t.Parallel()

		// The later declaration wins per side. border-width sets all
		// four widths, so a later border-width overrides an earlier
		// border-top-width and vice versa.
		base := "border-style:solid;border-color:#ff0000;"
		later := borderSideOps(t, base+"border-top-width:5pt;border-width:2pt")
		div, span := borderSideBoxes(t, later)
		borderSideCheckOffsets(t, "later shorthand", borderSideOffsets(div, span), [4]float64{2, 2, 2, 2})
		borderSideRequire(t, "later shorthand top", later, div, "top", 2, borderRed())

		earlier := borderSideOps(t, base+"border-width:2pt;border-top-width:5pt")
		eDiv, eSpan := borderSideBoxes(t, earlier)
		borderSideCheckOffsets(t, "later longhand", borderSideOffsets(eDiv, eSpan), [4]float64{5, 2, 2, 2})
		borderSideRequire(t, "later longhand top", earlier, eDiv, "top", 5, borderRed())
	})

	borderSideCheckStyleGroup(t)

	t.Run("border-color", func(t *testing.T) {
		t.Parallel()

		base := "border-width:3pt;border-style:solid;"
		got := borderSideOps(t, base+"border-color:#ff0000 #00ff00 #0000ff #ffff00")
		div, span := borderSideBoxes(t, got)
		borderSideCheckOffsets(t, "border-color", borderSideOffsets(div, span), [4]float64{3, 3, 3, 3})

		for side, color := range map[string][3]float64{
			"top": borderRed(), "right": borderGreen(), "bottom": borderBlue(), "left": borderYellow(),
		} {
			borderSideRequire(t, "border-color "+side, got, div, side, 3, color)
		}

		two := borderSideOps(t, base+"border-color:#ff0000 #00ff00")
		tDiv, _ := borderSideBoxes(t, two)
		borderSideRequire(t, "two-value top", two, tDiv, "top", 3, borderRed())
		borderSideRequire(t, "two-value right", two, tDiv, "right", 3, borderGreen())
		borderSideRequire(t, "two-value bottom", two, tDiv, "bottom", 3, borderRed())
		borderSideRequire(t, "two-value left", two, tDiv, "left", 3, borderGreen())
	})
}

// borderSideCheckStyleGroup pins the border-style shorthand group:
// solid, dashed, none and dotted sides.
func borderSideCheckStyleGroup(t *testing.T) {
	t.Helper()

	t.Run("border-style", func(t *testing.T) {
		t.Parallel()

		base := "border-width:3pt;border-color:#ff0000;"
		got := borderSideOps(t, base+"border-style:solid dashed none dotted")
		div, span := borderSideBoxes(t, got)
		borderSideCheckOffsets(t, "border-style", borderSideOffsets(div, span), [4]float64{3, 3, 0, 3})

		if segs := borderSideRequire(t, "top solid", got, div, "top", 3, borderRed()); len(segs) != 1 {
			t.Errorf("border-style top: %d segments, want 1", len(segs))
		}

		if segs := borderSideRequire(t, "right dashed", got, div, "right", 3, borderRed()); len(segs) < 2 {
			t.Errorf("border-style right: %d segments, want many", len(segs))
		}

		if segs := borderSideSegments(got, div, "bottom"); len(segs) != 0 {
			t.Errorf("border-style bottom none: %v, want no segments", segs)
		}

		dots := borderSideDotFills(got, borderRed())
		for _, fill := range dots {
			if !borderSideNear(fill.X, div.X) || !borderSideNear(fill.W, 3) {
				t.Errorf("border-style left dot fill %+v, want width-3 square on left edge", fill)
			}
		}

		if len(dots) < 2 {
			t.Errorf("border-style left: %d dot fills, want many", len(dots))
		}
	})
}

// borderSideSegmentEdge classifies a stroke segment against the div
// border edges: 1 top, 2 bottom, 3 left, 4 right, 0 none.
func borderSideSegmentEdge(seg pdf.StrokeSegment, horizontal, vertical bool, top, bottom, left, right float64) int {
	switch {
	case horizontal && math.Abs(seg.Y1-top) <= 0.6:
		return 1
	case horizontal && math.Abs(seg.Y1-bottom) <= 0.6:
		return 2
	case vertical && math.Abs(seg.X1-left) <= 0.6:
		return 3
	case vertical && math.Abs(seg.X1-right) <= 0.6:
		return 4
	}

	return 0
}

// borderSideRadii measures corner radii from the full rounded stroke:
// horizontal segments on the top/bottom edges and vertical segments on
// the left/right edges. Index order is TL, TR, BR, BL.
func borderSideRadii(ops *pdf.PageOps, div pdf.FillRect) ([4]float64, [4]float64) {
	top, bottom := div.Y+div.H, div.Y
	left, right := div.X, div.X+div.W

	var rx, ry [4]float64

	var topMinX, topMaxX, botMinX, botMaxX float64

	var leftMinY, leftMaxY, rightMinY, rightMaxY float64

	topMinX, botMinX, leftMinY, rightMinY = math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(1)
	topMaxX, botMaxX, leftMaxY, rightMaxY = math.Inf(-1), math.Inf(-1), math.Inf(-1), math.Inf(-1)

	for _, seg := range ops.Strokes {
		length := math.Hypot(seg.X2-seg.X1, seg.Y2-seg.Y1)
		if length <= 0.01 {
			continue
		}

		horizontal := math.Abs(seg.Y1-seg.Y2) <= 0.01
		vertical := math.Abs(seg.X1-seg.X2) <= 0.01
		minX, maxX := math.Min(seg.X1, seg.X2), math.Max(seg.X1, seg.X2)
		minY, maxY := math.Min(seg.Y1, seg.Y2), math.Max(seg.Y1, seg.Y2)

		switch borderSideSegmentEdge(seg, horizontal, vertical, top, bottom, left, right) {
		case 1:
			topMinX, topMaxX = math.Min(topMinX, minX), math.Max(topMaxX, maxX)
		case 2:
			botMinX, botMaxX = math.Min(botMinX, minX), math.Max(botMaxX, maxX)
		case 3:
			leftMinY, leftMaxY = math.Min(leftMinY, minY), math.Max(leftMaxY, maxY)
		case 4:
			rightMinY, rightMaxY = math.Min(rightMinY, minY), math.Max(rightMaxY, maxY)
		}
	}

	rx = [4]float64{topMinX - left, right - topMaxX, right - botMaxX, botMinX - left}
	ry = [4]float64{top - leftMaxY, top - rightMaxY, rightMinY - bottom, leftMinY - bottom}

	return rx, ry
}

func TestPrintBorderSideRadii(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		decl string
		want [4]float64
	}{
		{"border-top-left-radius:12pt", [4]float64{12, 0, 0, 0}},
		{"border-top-right-radius:12pt", [4]float64{0, 12, 0, 0}},
		{"border-bottom-right-radius:12pt", [4]float64{0, 0, 12, 0}},
		{"border-bottom-left-radius:12pt", [4]float64{0, 0, 0, 12}},
		{"border-top-radius:12pt", [4]float64{12, 12, 0, 0}},
		{"border-bottom-radius:12pt", [4]float64{0, 0, 12, 12}},
		{"border-left-radius:12pt", [4]float64{12, 0, 0, 12}},
		{"border-right-radius:12pt", [4]float64{0, 12, 12, 0}},
		{"border-radius:12pt", [4]float64{12, 12, 12, 12}},
		{"border-radius:12pt 6pt 18pt 24pt", [4]float64{12, 6, 18, 24}},
	} {
		t.Run(tc.decl, func(t *testing.T) {
			t.Parallel()

			base := "border:2pt solid #ff0000;"
			got := borderSideOps(t, base+tc.decl)
			div, span := borderSideBoxes(t, got)
			rx, ry := borderSideRadii(got, div)

			for i, label := range []string{"TL", "TR", "BR", "BL"} {
				if !borderSideNear(rx[i], tc.want[i]) || !borderSideNear(ry[i], tc.want[i]) {
					t.Errorf("%s %s radius X=%g Y=%g, want %g", tc.decl, label, rx[i], ry[i], tc.want[i])
				}
			}

			// Radius must not move content: compare against the 0pt
			// one-declaration control on the same border.
			zero := borderSideOps(t, base+"border-radius:0pt")
			_, zSpan := borderSideBoxes(t, zero)

			if span != zSpan {
				t.Errorf("%s moved content: span %+v vs zero-radius %+v", tc.decl, span, zSpan)
			}
		})
	}

	borderSideCheckRadiiTail(t)
}

// borderSideCheckRadiiTail pins slash radii, rounded unequal
// sides, and accent-top-only radii.
func borderSideCheckRadiiTail(t *testing.T) {
	t.Helper()

	borderSideCheckRadiiSlash(t)
	borderSideCheckRadiiRounded(t)
	borderSideCheckRadiiAccent(t)
}

// borderSideCheckRadiiSlash pins slash radii.
func borderSideCheckRadiiSlash(t *testing.T) {
	t.Helper()

	t.Run("border-radius-slash", func(t *testing.T) {
		t.Parallel()

		got := borderSideOps(t, "border:2pt solid #ff0000;border-radius:12pt / 6pt")
		div, _ := borderSideBoxes(t, got)
		rx, ry := borderSideRadii(got, div)

		for i, label := range []string{"TL", "TR", "BR", "BL"} {
			if !borderSideNear(rx[i], 12) || !borderSideNear(ry[i], 6) {
				t.Errorf("slash %s radius X=%g Y=%g, want 12/6", label, rx[i], ry[i])
			}
		}
	})
}

// borderSideCheckRadiiRounded pins rounded unequal sides.
func borderSideCheckRadiiRounded(t *testing.T) {
	t.Helper()

	t.Run("rounded-unequal-sides", func(t *testing.T) {
		t.Parallel()

		decl := "border-top:2pt solid #ff0000;border-right:3pt solid #00ff00;" +
			"border-bottom:5pt solid #0000ff;border-left:4pt solid #ffff00;border-radius:12pt"

		got := borderSideOps(t, decl)
		// Blinkless paints unequal rounded borders as four mitered curved
		// border fills (red/green/blue/yellow) alongside the white div and
		// inner green span fill. Pick the inner span by its larger area.
		var div, span pdf.FillRect
		var haveDiv, haveSpan, haveRed, haveBlue, haveYellow bool
		var greenCount int
		for _, fill := range got.Fills {
			switch fill.Color {
			case [3]float64{1, 1, 1}:
				div, haveDiv = fill, true
			case borderGreen():
				greenCount++
				if !haveSpan || fill.W*fill.H > span.W*span.H {
					span, haveSpan = fill, true
				}
			case borderRed():
				haveRed = true
			case borderBlue():
				haveBlue = true
			case borderYellow():
				haveYellow = true
			}
		}

		if !haveDiv || !haveSpan {
			t.Fatalf("missing div or span fill in %+v", got.Fills)
		}

		borderSideCheckOffsets(t, "rounded unequal", borderSideOffsets(div, span), [4]float64{2, 3, 5, 4})

		if !haveRed || greenCount < 2 || !haveBlue || !haveYellow {
			t.Errorf("expected all four curved border fills (red=%v green=%d blue=%v yellow=%v) in %+v",
				haveRed, greenCount, haveBlue, haveYellow, got.Fills)
		}
	})
}

// borderSideCheckRadiiAccent pins accent-top-only radius.
func borderSideCheckRadiiAccent(t *testing.T) {
	t.Helper()

	t.Run("accent-top-only", func(t *testing.T) {
		t.Parallel()

		got := borderSideOps(t, "border-top:3pt solid #ff0000;border-top-radius:12pt")
		div, span := borderSideBoxes(t, got)
		borderSideCheckOffsets(t, "accent", borderSideOffsets(div, span), [4]float64{3, 0, 0, 0})

		segs := borderSideRequire(t, "accent top", got, div, "top", 3, borderRed())

		var minX, maxX float64

		for i, seg := range segs {
			if i == 0 {
				minX, maxX = seg.X1, seg.X2
			}

			minX, maxX = math.Min(minX, math.Min(seg.X1, seg.X2)), math.Max(maxX, math.Max(seg.X1, seg.X2))
		}

		if !borderSideNear(minX-div.X, 10.5) || !borderSideNear(div.X+div.W-maxX, 10.5) {
			t.Errorf("accent top X span %g..%g, want insets 10.5/10.5", minX, maxX)
		}

		zero := borderSideOps(t, "border-top:3pt solid #ff0000;border-top-radius:0pt")
		_, zSpan := borderSideBoxes(t, zero)

		if span != zSpan {
			t.Errorf("accent radius moved content: %+v vs %+v", span, zSpan)
		}
	})
}

// borderSideMalformedCase is one malformed border-side row.
type borderSideMalformedCase struct {
	name      string
	validDecl string
	bogusDecl string
}

// borderSideMalformedCases builds the malformed border-side table.
func borderSideMalformedCases() []borderSideMalformedCase {
	cases := make([]borderSideMalformedCase, 0, 29)

	for _, side := range []string{"top", "right", "bottom", "left"} {
		cases = append(cases,
			borderSideMalformedCase{side + "-width",
				side + "-style:solid;" + side + "-color:#ff0000;" + side + "-width:3pt",
				side + "-style:solid;" + side + "-color:#ff0000;" + side + "-width:3pt;" + side + "-width:bogus"},
			borderSideMalformedCase{side + "-style",
				side + "-width:3pt;" + side + "-color:#ff0000;" + side + "-style:solid",
				side + "-width:3pt;" + side + "-color:#ff0000;" + side + "-style:solid;" + side + "-style:bogus"},
			borderSideMalformedCase{side + "-color",
				side + "-style:solid;" + side + "-width:3pt;" + side + "-color:#ff0000",
				side + "-style:solid;" + side + "-width:3pt;" + side + "-color:#ff0000;" + side + "-color:bogus"},
			borderSideMalformedCase{side + "-shorthand",
				side + ":3pt solid #ff0000",
				side + ":3pt solid #ff0000;" + side + ":bogus"},
		)
	}

	for _, corner := range []string{
		"border-top-left-radius", "border-top-right-radius",
		"border-bottom-right-radius", "border-bottom-left-radius",
	} {
		cases = append(cases, borderSideMalformedCase{corner,
			"border:2pt solid #ff0000;" + corner + ":12pt",
			"border:2pt solid #ff0000;" + corner + ":12pt;" + corner + ":bogus"})
	}

	for _, pair := range []string{
		"border-top-radius", "border-bottom-radius", "border-left-radius", "border-right-radius",
	} {
		cases = append(cases, borderSideMalformedCase{pair,
			"border:2pt solid #ff0000;" + pair + ":12pt",
			"border:2pt solid #ff0000;" + pair + ":12pt;" + pair + ":bogus"})
	}

	cases = append(cases,
		borderSideMalformedCase{"border",
			"border:3pt solid #ff0000",
			"border:3pt solid #ff0000;border:bogus"},
		borderSideMalformedCase{"border-width",
			"border-style:solid;border-color:#ff0000;border-width:3pt",
			"border-style:solid;border-color:#ff0000;border-width:3pt;border-width:bogus"},
		borderSideMalformedCase{"border-style",
			"border-width:3pt;border-color:#ff0000;border-style:solid",
			"border-width:3pt;border-color:#ff0000;border-style:solid;border-style:bogus"},
		borderSideMalformedCase{"border-color",
			"border-width:3pt;border-style:solid;border-color:#ff0000",
			"border-width:3pt;border-style:solid;border-color:#ff0000;border-color:bogus"},
		borderSideMalformedCase{"border-radius",
			"border:2pt solid #ff0000;border-radius:12pt",
			"border:2pt solid #ff0000;border-radius:12pt;border-radius:bogus"},
	)

	return cases
}

func TestPrintBorderSideMalformed(t *testing.T) {
	t.Parallel()

	cases := borderSideMalformedCases()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			control := borderSideOps(t, tc.validDecl)
			got := borderSideOps(t, tc.bogusDecl)

			if !slices.Equal(got.Strokes, control.Strokes) || !slices.Equal(got.Fills, control.Fills) {
				t.Errorf("%s: bogus value displaced the earlier winner\n got strokes %v fills %v\nwant strokes %v fills %v",
					tc.name, got.Strokes, got.Fills, control.Strokes, control.Fills)
			}
		})
	}
}

// TestPrintBorderColorSpacedFunctional pins border color longhands whose
// functional values carry internal whitespace, such as hsl(160, 68%, 36%).
// The cascade validation gate tokenizes color values, and a plain
// whitespace split counts one spaced function as several tokens, drops the
// declaration, and leaves the shorthand color in place. Fixtures 57 and 58
// hit this on .kpi-card:nth-of-type border-block-start-color overrides.
// borderColorCheckLogicalNth pins logical nth-of-type spaced
// hsl border colors across the KPI cards.
func borderColorCheckLogicalNth(t *testing.T, base, green, amber, sky [3]float64) {
	t.Helper()

	t.Run("logical-nth-of-type-overrides", func(t *testing.T) {
		t.Parallel()

		rules := ".kpi-row{display:flex;flex-flow:row wrap;gap:12px}" +
			".kpi-card{flex:1 1 22%;min-width:110px;border-block-start:3px solid hsl(222, 50%, 35%)}" +
			".kpi-card:nth-of-type(2){border-block-start-color:hsl(160, 68%, 36%)}" +
			".kpi-card:nth-of-type(3){border-block-start-color:hsl(38, 92%, 46%)}" +
			".kpi-card:nth-of-type(4){border-block-start-color:hsl(196, 90%, 42%)}"

		body := `<div class="kpi-row">` +
			`<div class="kpi-card">A</div><div class="kpi-card">B</div>` +
			`<div class="kpi-card">C</div><div class="kpi-card">D</div></div>`

		ops := printBoxOps(t, rules, body, true)

		var tops []pdf.StrokeSegment

		for _, seg := range ops.Strokes {
			if math.Abs(seg.Y1-seg.Y2) <= 0.01 {
				tops = append(tops, seg)
			}
		}

		slices.SortFunc(tops, func(a, b pdf.StrokeSegment) int {
			switch {
			case a.X1 < b.X1:
				return -1
			case a.X1 > b.X1:
				return 1
			default:
				return 0
			}
		})

		want := [][3]float64{base, green, amber, sky}

		if len(tops) != len(want) {
			t.Fatalf("top strokes %v, want %d card top edges", tops, len(want))
		}

		for idx, seg := range tops {
			if !borderSideColorNear(seg.Color, want[idx]) {
				t.Errorf("card %d top color %v, want %v", idx+1, seg.Color, want[idx])
			}
		}
	})
}

func TestPrintBorderColorSpacedFunctional(t *testing.T) {
	t.Parallel()

	base := [3]float64{0.176, 0.278, 0.525}  // hsl(222, 50%, 35%)
	green := [3]float64{0.114, 0.604, 0.443} // hsl(160, 68%, 36%)
	amber := [3]float64{0.882, 0.573, 0.035} // hsl(38, 92%, 46%)
	sky := [3]float64{0.043, 0.596, 0.796}   // hsl(196, 90%, 42%)

	borderColorCheckLogicalNth(t, base, green, amber, sky)

	t.Run("physical-longhand", func(t *testing.T) {
		t.Parallel()

		got := borderSideOps(t, "border-top:3pt solid #ff0000;border-top-color:hsl(160, 68%, 36%)")
		div, _ := borderSideBoxes(t, got)
		borderSideRequire(t, "spaced hsl top-color", got, div, "top", 3, green)
	})

	t.Run("border-color-group", func(t *testing.T) {
		t.Parallel()

		got := borderSideOps(t, "border-width:3pt;border-style:solid;border-color:rgb(255, 0, 0) rgb(0, 0, 255)")
		div, _ := borderSideBoxes(t, got)
		borderSideRequire(t, "spaced rgb top", got, div, "top", 3, borderRed())
		borderSideRequire(t, "spaced rgb right", got, div, "right", 3, borderBlue())
		borderSideRequire(t, "spaced rgb bottom", got, div, "bottom", 3, borderRed())
	})

	t.Run("logical-pair", func(t *testing.T) {
		t.Parallel()

		got := borderSideOps(t, "border-width:3pt;border-style:solid;"+
			"border-block-color:hsl(160, 68%, 36%) hsl(38, 92%, 46%)")

		div, _ := borderSideBoxes(t, got)
		borderSideRequire(t, "spaced hsl block-start", got, div, "top", 3, green)
		borderSideRequire(t, "spaced hsl block-end", got, div, "bottom", 3, amber)
	})

	t.Run("bogus-spaced-still-rejected", func(t *testing.T) {
		t.Parallel()

		got := borderSideOps(t, "border-top:3pt solid #ff0000;border-top-color:hsl(160, 68%, 36%);"+
			"border-top-color:hsl(bogus, 68%, 36%)")

		div, _ := borderSideBoxes(t, got)
		borderSideRequire(t, "bogus spaced hsl keeps winner", got, div, "top", 3, green)
	})
}
