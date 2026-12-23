package convert

import (
	"math"
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 100.3 logical border halves: border-block/inline edges, logical
// corner radii, and outlines. Each case renders the logical declaration
// against a one-declaration-different physical control on the same
// 120x60pt box at the page origin, then checks exact stroke geometry
// (side, width, color, segment count) in PDF page space.

type borderLogicalWantEdge struct {
	count int // -1 means more than one segment (dashed/dotted)
	width float64
	color [3]float64
}

type borderLogicalEdge struct {
	count int
	width float64
	color [3]float64
}

func borderLogicalRender(t *testing.T, rules string) *pdf.PageOps {
	t.Helper()

	return printBoxOps(t, rules, "<div></div>", true)
}

func borderLogicalBox(t *testing.T, decl string) *pdf.PageOps {
	t.Helper()

	return borderLogicalRender(t, "div{width:120pt;height:60pt;"+decl+"}")
}

// borderLogicalEdges classifies strokes into [top, right, bottom, left].
// The fixture box is 120x60pt of content at the page origin, so a
// horizontal stroke in the top 30pt of the page is the top edge and one
// below that is the bottom edge; likewise x < 60 is the left edge. A
// min/max grouping would misclassify single-edge cases.
func borderLogicalClassifyEdge(s pdf.StrokeSegment, pageH float64) int {
	isHoriz := math.Abs(s.Y1-s.Y2) < 0.01 && math.Abs(s.X1-s.X2) >= 0.01
	isVert := math.Abs(s.X1-s.X2) < 0.01 && math.Abs(s.Y1-s.Y2) >= 0.01

	switch {
	case isHoriz && s.Y1 > pageH-30:
		return 0
	case isHoriz:
		return 2
	case isVert && s.X1 < 60:
		return 3
	case isVert:
		return 1
	default:
		return -1
	}
}

func borderLogicalEdges(ops *pdf.PageOps) [4]borderLogicalEdge {
	var out [4]borderLogicalEdge

	pageH := ops.MediaBoxes[0][3]

	for _, s := range ops.Strokes {
		idx := borderLogicalClassifyEdge(s, pageH)

		if idx < 0 {
			continue
		}

		out[idx].count++
		out[idx].width, out[idx].color = s.Width, s.Color
	}

	return out
}

func borderLogicalCheckEdges(t *testing.T, name string, got [4]borderLogicalEdge, want [4]borderLogicalWantEdge) {
	t.Helper()

	sides := [4]string{"top", "right", "bottom", "left"}

	for i := range want {
		g, w := got[i], want[i]

		if w.width == 0 && w.count == 0 {
			if g.count != 0 {
				t.Errorf("%s: %s edge painted %d segments w=%g %v, want none", name, sides[i], g.count, g.width, g.color)
			}

			continue
		}

		countOK := g.count == w.count || (w.count < 0 && g.count > 1)
		if !countOK || math.Abs(g.width-w.width) > 0.01 || g.color != w.color {
			t.Errorf("%s: %s edge = {count %d w %g color %v}, want {count %d w %g color %v}",
				name, sides[i], g.count, g.width, g.color, w.count, w.width, w.color)
		}
	}
}

func borderLogicalEqualEdges(t *testing.T, name string, got, control *pdf.PageOps) {
	t.Helper()

	if !slices.Equal(got.Strokes, control.Strokes) {
		t.Errorf("%s: strokes differ from physical control\n got %v\nwant %v", name, got.Strokes, control.Strokes)
	}
}

type borderLogicalEdgeCase struct {
	name     string
	base     string // declarations shared by logical and control (may be "")
	logical  string
	physical string
	want     [4]borderLogicalWantEdge // top, right, bottom, left
}

func borderLogicalRunEdgeCases(t *testing.T, cases []borderLogicalEdgeCase) {
	t.Helper()

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			decl := func(extra string) string {
				if c.base == "" {
					return extra
				}

				return c.base + ";" + extra
			}

			got := borderLogicalBox(t, decl(c.logical))
			control := borderLogicalBox(t, decl(c.physical))

			borderLogicalCheckEdges(t, c.name, borderLogicalEdges(got), c.want)
			borderLogicalEqualEdges(t, c.name, got, control)
		})
	}
}

func borderLogicalLTRBlockCases(red, blue, black [3]float64, none borderLogicalWantEdge) []borderLogicalEdgeCase {
	return []borderLogicalEdgeCase{
		// 100.3.2 border-block: both block edges from one shorthand.
		{"border-block", "", "border-block:4pt solid red",
			"border-top:4pt solid red;border-bottom:4pt solid red",
			[4]borderLogicalWantEdge{{1, 4, red}, none, {1, 4, red}, none}},
		// 100.3.3 border-block-color.
		{"border-block-color", "border-top:4pt solid black;border-bottom:6pt solid black",
			"border-block-color:red", "border-top-color:red;border-bottom-color:red",
			[4]borderLogicalWantEdge{{1, 4, red}, none, {1, 6, red}, none}},
		// 100.3.4 border-block-end.
		{"border-block-end", "", "border-block-end:5pt solid blue",
			"border-bottom:5pt solid blue",
			[4]borderLogicalWantEdge{none, none, {1, 5, blue}, none}},
		// 100.3.5 border-block-end-color.
		{"border-block-end-color", "border-bottom:5pt solid black",
			"border-block-end-color:blue", "border-bottom-color:blue",
			[4]borderLogicalWantEdge{none, none, {1, 5, blue}, none}},
		// 100.3.7 border-block-end-style: dashed expands to many segments.
		// Base style comes from the physical shorthand so the case does
		// not depend on logical-vs-physical longhand pass order.
		{"border-block-end-style", "border-bottom:3pt solid black",
			"border-block-end-style:dashed", "border-bottom-style:dashed",
			[4]borderLogicalWantEdge{none, none, {-1, 3, black}, none}},
		// 100.3.8 border-block-end-width.
		{"border-block-end-width", "border-bottom-style:solid;border-bottom-color:black",
			"border-block-end-width:6pt", "border-bottom-width:6pt",
			[4]borderLogicalWantEdge{none, none, {1, 6, black}, none}},
		// 100.3.9 border-block-start.
		{"border-block-start", "", "border-block-start:4pt solid red",
			"border-top:4pt solid red",
			[4]borderLogicalWantEdge{{1, 4, red}, none, none, none}},
		// 100.3.10 border-block-start-color.
		{"border-block-start-color", "border-top:4pt solid black",
			"border-block-start-color:red", "border-top-color:red",
			[4]borderLogicalWantEdge{{1, 4, red}, none, none, none}},
		// 100.3.12 border-block-start-style.
		{"border-block-start-style", "border-top:3pt solid black",
			"border-block-start-style:dashed", "border-top-style:dashed",
			[4]borderLogicalWantEdge{{-1, 3, black}, none, none, none}},
		// 100.3.13 border-block-start-width, thick keyword (5px = 3.75pt).
		{"border-block-start-width-thick", "border-top-style:solid",
			"border-block-start-width:thick", "border-top-width:thick",
			[4]borderLogicalWantEdge{{1, 3.75, black}, none, none, none}},
		// 100.3.14 border-block-style: both block edges.
		{"border-block-style", "border-top:3pt solid black;border-bottom:3pt solid black",
			"border-block-style:dashed", "border-top-style:dashed;border-bottom-style:dashed",
			[4]borderLogicalWantEdge{{-1, 3, black}, none, {-1, 3, black}, none}},
		// 100.3.15 border-block-width: both block edges, unequal bases kept.
		{"border-block-width", "border-top-style:solid;border-bottom-style:solid",
			"border-block-width:6pt", "border-top-width:6pt;border-bottom-width:6pt",
			[4]borderLogicalWantEdge{{1, 6, black}, none, {1, 6, black}, none}},
	}
}

func borderLogicalLTRInlineCases(red, blue, black [3]float64, none borderLogicalWantEdge) []borderLogicalEdgeCase {
	return []borderLogicalEdgeCase{
		// 100.3.26 border-inline.
		{"border-inline", "", "border-inline:4pt solid blue",
			"border-left:4pt solid blue;border-right:4pt solid blue",
			[4]borderLogicalWantEdge{none, {1, 4, blue}, none, {1, 4, blue}}},
		// 100.3.27 border-inline-color.
		{"border-inline-color", "border-left:4pt solid black;border-right:5pt solid black",
			"border-inline-color:red", "border-left-color:red;border-right-color:red",
			[4]borderLogicalWantEdge{none, {1, 5, red}, none, {1, 4, red}}},
		// 100.3.28 border-inline-end.
		{"border-inline-end", "", "border-inline-end:5pt solid blue",
			"border-right:5pt solid blue",
			[4]borderLogicalWantEdge{none, {1, 5, blue}, none, none}},
		// 100.3.29 border-inline-end-color.
		{"border-inline-end-color", "border-right:5pt solid black",
			"border-inline-end-color:blue", "border-right-color:blue",
			[4]borderLogicalWantEdge{none, {1, 5, blue}, none, none}},
		// 100.3.31 border-inline-end-style.
		{"border-inline-end-style", "border-right:3pt solid black",
			"border-inline-end-style:dashed", "border-right-style:dashed",
			[4]borderLogicalWantEdge{none, {-1, 3, black}, none, none}},
		// 100.3.32 border-inline-end-width.
		{"border-inline-end-width", "border-right-style:solid",
			"border-inline-end-width:7pt", "border-right-width:7pt",
			[4]borderLogicalWantEdge{none, {1, 7, black}, none, none}},
		// 100.3.33 border-inline-start.
		{"border-inline-start", "", "border-inline-start:5pt solid red",
			"border-left:5pt solid red",
			[4]borderLogicalWantEdge{none, none, none, {1, 5, red}}},
		// 100.3.34 border-inline-start-color.
		{"border-inline-start-color", "border-left:5pt solid black",
			"border-inline-start-color:red", "border-left-color:red",
			[4]borderLogicalWantEdge{none, none, none, {1, 5, red}}},
		// 100.3.36 border-inline-start-style.
		{"border-inline-start-style", "border-left:3pt solid black",
			"border-inline-start-style:dashed", "border-left-style:dashed",
			[4]borderLogicalWantEdge{none, none, none, {-1, 3, black}}},
		// 100.3.37 border-inline-start-width.
		{"border-inline-start-width", "border-left-style:solid;border-right-style:solid;border-right-width:2pt",
			"border-inline-start-width:7pt", "border-left-width:7pt",
			[4]borderLogicalWantEdge{none, {1, 2, black}, none, {1, 7, black}}},
		// 100.3.38 border-inline-style.
		{"border-inline-style", "border-left:3pt solid black;border-right:3pt solid black",
			"border-inline-style:dashed", "border-left-style:dashed;border-right-style:dashed",
			[4]borderLogicalWantEdge{none, {-1, 3, black}, none, {-1, 3, black}}},
		// 100.3.39 border-inline-width.
		{"border-inline-width", "border-left-style:solid;border-right-style:solid",
			"border-inline-width:7pt", "border-left-width:7pt;border-right-width:7pt",
			[4]borderLogicalWantEdge{none, {1, 7, black}, none, {1, 7, black}}},
	}
}

func TestPrintBorderLogicalEdgesLTR(t *testing.T) {
	t.Parallel()

	red, blue, black := [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 0, 0}
	none := borderLogicalWantEdge{}

	borderLogicalRunEdgeCases(t, borderLogicalLTRBlockCases(red, blue, black, none))
	borderLogicalRunEdgeCases(t, borderLogicalLTRInlineCases(red, blue, black, none))
}

func TestPrintBorderLogicalRTL(t *testing.T) {
	t.Parallel()

	red, blue, black := [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 0, 0}
	none := borderLogicalWantEdge{}
	rtl := "direction:rtl;"

	borderLogicalRunEdgeCases(t, []borderLogicalEdgeCase{
		// Inline start is the right edge in rtl.
		{"rtl border-inline-start", rtl, "border-inline-start:5pt solid red",
			"border-right:5pt solid red",
			[4]borderLogicalWantEdge{none, {1, 5, red}, none, none}},
		{"rtl border-inline-end", rtl, "border-inline-end:5pt solid blue",
			"border-left:5pt solid blue",
			[4]borderLogicalWantEdge{none, none, none, {1, 5, blue}}},
		// Unequal inline sides in one rule: start wider and red, end blue.
		{"rtl inline-start-end-unequal", rtl,
			"border-inline-start:7pt solid red;border-inline-end:3pt solid blue",
			"border-right:7pt solid red;border-left:3pt solid blue",
			[4]borderLogicalWantEdge{none, {1, 7, red}, none, {1, 3, blue}}},
		{"rtl border-inline-start-width", rtl + "border-right-style:solid",
			"border-inline-start-width:7pt", "border-right-width:7pt",
			[4]borderLogicalWantEdge{none, {1, 7, black}, none, none}},
		{"rtl border-inline-start-color", rtl + "border-right:5pt solid black",
			"border-inline-start-color:red", "border-right-color:red",
			[4]borderLogicalWantEdge{none, {1, 5, red}, none, none}},
		{"rtl border-inline-start-style", rtl + "border-right:3pt solid black",
			"border-inline-start-style:dashed", "border-right-style:dashed",
			[4]borderLogicalWantEdge{none, {-1, 3, black}, none, none}},
		{"rtl border-inline-end-width", rtl + "border-left-style:solid",
			"border-inline-end-width:6pt", "border-left-width:6pt",
			[4]borderLogicalWantEdge{none, none, none, {1, 6, black}}},
		{"rtl border-inline-end-color", rtl + "border-left:5pt solid black",
			"border-inline-end-color:blue", "border-left-color:blue",
			[4]borderLogicalWantEdge{none, none, none, {1, 5, blue}}},
		{"rtl border-inline-end-style", rtl + "border-left:3pt solid black",
			"border-inline-end-style:dashed", "border-left-style:dashed",
			[4]borderLogicalWantEdge{none, none, none, {-1, 3, black}}},
		// Block axis does not flip with direction in horizontal writing.
		{"rtl border-block-start", rtl, "border-block-start:4pt solid red",
			"border-top:4pt solid red",
			[4]borderLogicalWantEdge{{1, 4, red}, none, none, none}},
		{"rtl border-inline", rtl, "border-inline:4pt solid blue",
			"border-left:4pt solid blue;border-right:4pt solid blue",
			[4]borderLogicalWantEdge{none, {1, 4, blue}, none, {1, 4, blue}}},
	})

	// Direction inherited from the parent flips inline-start too.
	t.Run("rtl inherited direction", func(t *testing.T) {
		t.Parallel()

		got := printBoxOps(t, "main{direction:rtl}div{width:120pt;height:60pt;border-inline-start:5pt solid red}",
			"<main><div></div></main>", true)
		// The control keeps the right-to-left parent, which also puts the box
		// at the right edge.
		control := printBoxOps(t, "main{direction:rtl}div{width:120pt;height:60pt;border-right:5pt solid red}",
			"<main><div></div></main>", true)

		borderLogicalCheckEdges(t, "inherited", borderLogicalEdges(got),
			[4]borderLogicalWantEdge{none, {1, 5, red}, none, none})
		borderLogicalEqualEdges(t, "inherited", got, control)
	})
}

func TestPrintBorderLogicalVertical(t *testing.T) {
	t.Parallel()

	red, blue, black := [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 0, 0}
	none := borderLogicalWantEdge{}
	vrl := "writing-mode:vertical-rl;"
	vlr := "writing-mode:vertical-lr;"
	vrlRTL := "writing-mode:vertical-rl;direction:rtl;"

	// vertical-rl: block axis runs right-to-left, inline axis top-to-bottom (ltr).
	borderLogicalRunEdgeCases(t, []borderLogicalEdgeCase{
		{"vrl border-block-start", vrl, "border-block-start:4pt solid red",
			"border-right:4pt solid red",
			[4]borderLogicalWantEdge{none, {1, 4, red}, none, none}},
		{"vrl border-block-end", vrl, "border-block-end:5pt solid blue",
			"border-left:5pt solid blue",
			[4]borderLogicalWantEdge{none, none, none, {1, 5, blue}}},
		{"vrl border-inline-start", vrl, "border-inline-start:5pt solid red",
			"border-top:5pt solid red",
			[4]borderLogicalWantEdge{{1, 5, red}, none, none, none}},
		{"vrl border-inline-end", vrl, "border-inline-end:5pt solid blue",
			"border-bottom:5pt solid blue",
			[4]borderLogicalWantEdge{none, none, {1, 5, blue}, none}},
		{"vrl border-block", vrl, "border-block:4pt solid red",
			"border-left:4pt solid red;border-right:4pt solid red",
			[4]borderLogicalWantEdge{none, {1, 4, red}, none, {1, 4, red}}},
		{"vrl border-inline", vrl, "border-inline:4pt solid blue",
			"border-top:4pt solid blue;border-bottom:4pt solid blue",
			[4]borderLogicalWantEdge{{1, 4, blue}, none, {1, 4, blue}, none}},
		{"vrl border-block-start-width", vrl + "border-right-style:solid",
			"border-block-start-width:7pt", "border-right-width:7pt",
			[4]borderLogicalWantEdge{none, {1, 7, black}, none, none}},
		{"vrl border-inline-start-color", vrl + "border-top:5pt solid black",
			"border-inline-start-color:red", "border-top-color:red",
			[4]borderLogicalWantEdge{{1, 5, red}, none, none, none}},
		{"vrl border-block-end-style", vrl + "border-left:3pt solid black",
			"border-block-end-style:dashed", "border-left-style:dashed",
			[4]borderLogicalWantEdge{none, none, none, {-1, 3, black}}},
		// vertical-lr: block axis runs left-to-right.
		{"vlr border-block-start", vlr, "border-block-start:4pt solid red",
			"border-left:4pt solid red",
			[4]borderLogicalWantEdge{none, none, none, {1, 4, red}}},
		{"vlr border-block-end", vlr, "border-block-end:5pt solid blue",
			"border-right:5pt solid blue",
			[4]borderLogicalWantEdge{none, {1, 5, blue}, none, none}},
		{"vlr border-inline-start", vlr, "border-inline-start:5pt solid red",
			"border-top:5pt solid red",
			[4]borderLogicalWantEdge{{1, 5, red}, none, none, none}},
		// vertical-rl + rtl: inline axis flips, block axis does not.
		{"vrl-rtl border-inline-start", vrlRTL, "border-inline-start:5pt solid red",
			"border-bottom:5pt solid red",
			[4]borderLogicalWantEdge{none, none, {1, 5, red}, none}},
		{"vrl-rtl border-inline-end", vrlRTL, "border-inline-end:5pt solid blue",
			"border-top:5pt solid blue",
			[4]borderLogicalWantEdge{{1, 5, blue}, none, none, none}},
		{"vrl-rtl border-block-start", vrlRTL, "border-block-start:4pt solid red",
			"border-right:4pt solid red",
			[4]borderLogicalWantEdge{none, {1, 4, red}, none, none}},
	})
}

func TestPrintBorderLogicalPairs(t *testing.T) {
	t.Parallel()

	red, blue, black := [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 0, 0}
	none := borderLogicalWantEdge{}

	borderLogicalRunEdgeCases(t, []borderLogicalEdgeCase{
		// Two values are start then end.
		{"border-block-width pair", "border-top-style:solid;border-bottom-style:solid",
			"border-block-width:2pt 6pt", "border-top-width:2pt;border-bottom-width:6pt",
			[4]borderLogicalWantEdge{{1, 2, black}, none, {1, 6, black}, none}},
		{"border-inline-width pair ltr", "border-left-style:solid;border-right-style:solid",
			"border-inline-width:2pt 6pt", "border-left-width:2pt;border-right-width:6pt",
			[4]borderLogicalWantEdge{none, {1, 6, black}, none, {1, 2, black}}},
		{"border-inline-width pair rtl", "direction:rtl;border-left-style:solid;border-right-style:solid",
			"border-inline-width:2pt 6pt", "border-right-width:2pt;border-left-width:6pt",
			[4]borderLogicalWantEdge{none, {1, 2, black}, none, {1, 6, black}}},
		{"border-inline-width pair vrl", "writing-mode:vertical-rl;border-top-style:solid;border-bottom-style:solid",
			"border-inline-width:2pt 6pt", "border-top-width:2pt;border-bottom-width:6pt",
			[4]borderLogicalWantEdge{{1, 2, black}, none, {1, 6, black}, none}},
		{"border-block-width pair vrl", "writing-mode:vertical-rl;border-left-style:solid;border-right-style:solid",
			"border-block-width:2pt 6pt", "border-right-width:2pt;border-left-width:6pt",
			[4]borderLogicalWantEdge{none, {1, 2, black}, none, {1, 6, black}}},
		{"border-block-color pair", "border-top:4pt solid black;border-bottom:4pt solid black",
			"border-block-color:red blue", "border-top-color:red;border-bottom-color:blue",
			[4]borderLogicalWantEdge{{1, 4, red}, none, {1, 4, blue}, none}},
		{"border-inline-color pair ltr", "border-left:4pt solid black;border-right:4pt solid black",
			"border-inline-color:red blue", "border-left-color:red;border-right-color:blue",
			[4]borderLogicalWantEdge{none, {1, 4, blue}, none, {1, 4, red}}},
		{"border-inline-color pair rtl", "direction:rtl;border-left:4pt solid black;border-right:4pt solid black",
			"border-inline-color:red blue", "border-right-color:red;border-left-color:blue",
			[4]borderLogicalWantEdge{none, {1, 4, red}, none, {1, 4, blue}}},
		{"border-block-color pair vrl", "writing-mode:vertical-rl;border-left:4pt solid black;border-right:4pt solid black",
			"border-block-color:red blue", "border-right-color:red;border-left-color:blue",
			[4]borderLogicalWantEdge{none, {1, 4, red}, none, {1, 4, blue}}},
		{"border-block-style pair", "border-top-width:3pt;border-bottom-width:3pt",
			"border-block-style:solid dashed", "border-top-style:solid;border-bottom-style:dashed",
			[4]borderLogicalWantEdge{{1, 3, black}, none, {-1, 3, black}, none}},
		{"border-inline-style pair ltr", "border-left-width:3pt;border-right-width:3pt",
			"border-inline-style:dashed solid", "border-left-style:dashed;border-right-style:solid",
			[4]borderLogicalWantEdge{none, {1, 3, black}, none, {-1, 3, black}}},
		{"border-inline-style pair rtl", "direction:rtl;border-left-width:3pt;border-right-width:3pt",
			"border-inline-style:dashed solid", "border-right-style:dashed;border-left-style:solid",
			[4]borderLogicalWantEdge{none, {-1, 3, black}, none, {1, 3, black}}},
	})
}

// borderLogicalRadii reads [TL, TR, BR, BL] x-radii from a rounded border
// stroke path: the top straight segment starts after the TL radius and
// ends before the TR radius; the bottom straight segment does the same
// for BL and BR. Box is 124x64pt (120x60 content + 2pt border each side).
func borderLogicalRadii(ops *pdf.PageOps) [4]float64 {
	topY, bottomY := math.Inf(-1), math.Inf(1)
	maxX := math.Inf(-1)

	for _, s := range ops.Strokes {
		if math.Abs(s.Y1-s.Y2) < 0.01 {
			topY = math.Max(topY, s.Y1)
			bottomY = math.Min(bottomY, s.Y1)
		}

		maxX = math.Max(maxX, math.Max(s.X1, s.X2))
	}

	// Sharp corners emit zero-length horizontal segments at the corner
	// point, so aggregate: left radius is the smallest x on that edge,
	// right radius is maxX minus the largest x on that edge.
	topLo, topHi := math.Inf(1), math.Inf(-1)
	bottomLo, bottomHi := math.Inf(1), math.Inf(-1)

	for _, s := range ops.Strokes {
		if math.Abs(s.Y1-s.Y2) >= 0.01 {
			continue
		}

		lo, hi := math.Min(s.X1, s.X2), math.Max(s.X1, s.X2)

		if math.Abs(s.Y1-topY) < 0.01 {
			topLo = math.Min(topLo, lo)
			topHi = math.Max(topHi, hi)
		}

		if math.Abs(s.Y1-bottomY) < 0.01 {
			bottomLo = math.Min(bottomLo, lo)
			bottomHi = math.Max(bottomHi, hi)
		}
	}

	return [4]float64{topLo, maxX - topHi, maxX - bottomHi, bottomLo}
}

type borderLogicalRadiusCase struct {
	name     string
	logical  string
	physical string
	want     [4]float64 // TL, TR, BR, BL
}

func borderLogicalRadiusCornerCases(rtl, vrl, vlr, vrlRTL string) []borderLogicalRadiusCase {
	return []borderLogicalRadiusCase{
		{"border-start-start-radius ltr", "border-start-start-radius:16pt", "border-top-left-radius:16pt",
			[4]float64{16, 0, 0, 0}},
		{"border-start-start-radius rtl", rtl + "border-start-start-radius:16pt", "border-top-right-radius:16pt",
			[4]float64{0, 16, 0, 0}},
		{"border-start-start-radius vrl", vrl + "border-start-start-radius:16pt", "border-top-right-radius:16pt",
			[4]float64{0, 16, 0, 0}},
		{"border-start-start-radius vlr", vlr + "border-start-start-radius:16pt", "border-top-left-radius:16pt",
			[4]float64{16, 0, 0, 0}},
		{"border-start-start-radius vrl-rtl", vrlRTL + "border-start-start-radius:16pt", "border-bottom-right-radius:16pt",
			[4]float64{0, 0, 16, 0}},
		{"border-start-end-radius ltr", "border-start-end-radius:16pt", "border-top-right-radius:16pt",
			[4]float64{0, 16, 0, 0}},
		{"border-start-end-radius rtl", rtl + "border-start-end-radius:16pt", "border-top-left-radius:16pt",
			[4]float64{16, 0, 0, 0}},
		{"border-start-end-radius vrl", vrl + "border-start-end-radius:16pt", "border-bottom-right-radius:16pt",
			[4]float64{0, 0, 16, 0}},
		{"border-start-end-radius vlr", vlr + "border-start-end-radius:16pt", "border-bottom-left-radius:16pt",
			[4]float64{0, 0, 0, 16}},
		{"border-end-start-radius ltr", "border-end-start-radius:16pt", "border-bottom-left-radius:16pt",
			[4]float64{0, 0, 0, 16}},
		{"border-end-start-radius rtl", rtl + "border-end-start-radius:16pt", "border-bottom-right-radius:16pt",
			[4]float64{0, 0, 16, 0}},
		{"border-end-start-radius vrl", vrl + "border-end-start-radius:16pt", "border-top-left-radius:16pt",
			[4]float64{16, 0, 0, 0}},
		{"border-end-start-radius vlr", vlr + "border-end-start-radius:16pt", "border-top-right-radius:16pt",
			[4]float64{0, 16, 0, 0}},
		{"border-end-end-radius ltr", "border-end-end-radius:16pt", "border-bottom-right-radius:16pt",
			[4]float64{0, 0, 16, 0}},
		{"border-end-end-radius rtl", rtl + "border-end-end-radius:16pt", "border-bottom-left-radius:16pt",
			[4]float64{0, 0, 0, 16}},
		{"border-end-end-radius vrl", vrl + "border-end-end-radius:16pt", "border-bottom-left-radius:16pt",
			[4]float64{0, 0, 0, 16}},
		{"border-end-end-radius vlr", vlr + "border-end-end-radius:16pt", "border-bottom-right-radius:16pt",
			[4]float64{0, 0, 16, 0}},
	}
}

func borderLogicalRadiusSideCases(rtl, vrl, vlr, vrlRTL string) []borderLogicalRadiusCase {
	return []borderLogicalRadiusCase{
		{"border-block-start-radius ltr", "border-block-start-radius:16pt",
			"border-top-left-radius:16pt;border-top-right-radius:16pt", [4]float64{16, 16, 0, 0}},
		{"border-block-start-radius rtl", rtl + "border-block-start-radius:16pt",
			"border-top-left-radius:16pt;border-top-right-radius:16pt", [4]float64{16, 16, 0, 0}},
		{"border-block-start-radius vrl", vrl + "border-block-start-radius:16pt",
			"border-top-right-radius:16pt;border-bottom-right-radius:16pt", [4]float64{0, 16, 16, 0}},
		{"border-block-start-radius vlr", vlr + "border-block-start-radius:16pt",
			"border-top-left-radius:16pt;border-bottom-left-radius:16pt", [4]float64{16, 0, 0, 16}},
		{"border-block-end-radius ltr", "border-block-end-radius:16pt",
			"border-bottom-left-radius:16pt;border-bottom-right-radius:16pt", [4]float64{0, 0, 16, 16}},
		{"border-block-end-radius vrl", vrl + "border-block-end-radius:16pt",
			"border-top-left-radius:16pt;border-bottom-left-radius:16pt", [4]float64{16, 0, 0, 16}},
		{"border-block-end-radius vlr", vlr + "border-block-end-radius:16pt",
			"border-top-right-radius:16pt;border-bottom-right-radius:16pt", [4]float64{0, 16, 16, 0}},
		{"border-inline-start-radius ltr", "border-inline-start-radius:16pt",
			"border-top-left-radius:16pt;border-bottom-left-radius:16pt", [4]float64{16, 0, 0, 16}},
		{"border-inline-start-radius rtl", rtl + "border-inline-start-radius:16pt",
			"border-top-right-radius:16pt;border-bottom-right-radius:16pt", [4]float64{0, 16, 16, 0}},
		{"border-inline-start-radius vrl", vrl + "border-inline-start-radius:16pt",
			"border-top-left-radius:16pt;border-top-right-radius:16pt", [4]float64{16, 16, 0, 0}},
		{"border-inline-start-radius vrl-rtl", vrlRTL + "border-inline-start-radius:16pt",
			"border-bottom-left-radius:16pt;border-bottom-right-radius:16pt", [4]float64{0, 0, 16, 16}},
		{"border-inline-end-radius ltr", "border-inline-end-radius:16pt",
			"border-top-right-radius:16pt;border-bottom-right-radius:16pt", [4]float64{0, 16, 16, 0}},
		{"border-inline-end-radius rtl", rtl + "border-inline-end-radius:16pt",
			"border-top-left-radius:16pt;border-bottom-left-radius:16pt", [4]float64{16, 0, 0, 16}},
		{"border-inline-end-radius vrl", vrl + "border-inline-end-radius:16pt",
			"border-bottom-left-radius:16pt;border-bottom-right-radius:16pt", [4]float64{0, 0, 16, 16}},
		{"border-inline-end-radius vlr-rtl", "writing-mode:vertical-lr;direction:rtl;border-inline-end-radius:16pt",
			"border-top-left-radius:16pt;border-top-right-radius:16pt", [4]float64{16, 16, 0, 0}},
	}
}

func borderLogicalRadiusCases(rtl, vrl, vlr, vrlRTL string) []borderLogicalRadiusCase {
	cases := borderLogicalRadiusCornerCases(rtl, vrl, vlr, vrlRTL)

	return append(cases, borderLogicalRadiusSideCases(rtl, vrl, vlr, vrlRTL)...)
}

func borderLogicalCheckRadiusCase(t *testing.T, box string, c borderLogicalRadiusCase) {
	t.Helper()

	got := borderLogicalRender(t, "div{"+box+c.logical+"}")
	control := borderLogicalRender(t, "div{"+box+c.physical+"}")

	if radii := borderLogicalRadii(got); radii != c.want {
		t.Errorf("%s: radii TL,TR,BR,BL = %v, want %v", c.name, radii, c.want)
	}

	borderLogicalEqualEdges(t, c.name, got, control)

	plain := borderLogicalRender(t, "div{"+box+"}")

	if slices.Equal(got.Strokes, plain.Strokes) {
		t.Errorf("%s: radius had no effect vs no-radius control", c.name)
	}

	// The background fill keeps the same border-box extent.
	if len(got.Fills) != 1 || len(plain.Fills) != 1 || got.Fills[0].X != plain.Fills[0].X ||
		got.Fills[0].Y != plain.Fills[0].Y || got.Fills[0].W != plain.Fills[0].W || got.Fills[0].H != plain.Fills[0].H {
		t.Errorf("%s: fill moved with radius: %v vs %v", c.name, got.Fills, plain.Fills)
	}
}

func borderLogicalCheckEllipseRadius(t *testing.T, box string) {
	t.Helper()

	got := borderLogicalRender(t, "div{"+box+"border-start-start-radius:20pt 8pt}")
	control := borderLogicalRender(t, "div{"+box+"border-top-left-radius:20pt 8pt}")

	if radii := borderLogicalRadii(got); radii != [4]float64{20, 0, 0, 0} {
		t.Errorf("ellipse: x-radii = %v, want TL 20 only", radii)
	}

	topY := math.Inf(-1)

	for _, s := range got.Strokes {
		topY = math.Max(topY, math.Max(s.Y1, s.Y2))
	}

	leftTop := math.Inf(-1)

	for _, s := range got.Strokes {
		if math.Abs(s.X1-s.X2) < 0.01 && math.Abs(s.X1) < 0.01 {
			leftTop = math.Max(leftTop, math.Max(s.Y1, s.Y2))
		}
	}

	if math.Abs(topY-leftTop-8) > 0.01 {
		t.Errorf("ellipse: y-radius = %g, want 8 (top %g left-top %g)", topY-leftTop, topY, leftTop)
	}

	borderLogicalEqualEdges(t, "ellipse", got, control)
}

func TestPrintBorderLogicalRadii(t *testing.T) {
	t.Parallel()

	const box = "width:120pt;height:60pt;border:2pt solid red;background:yellow;"

	rtl := "direction:rtl;"
	vrl := "writing-mode:vertical-rl;"
	vlr := "writing-mode:vertical-lr;"
	vrlRTL := "writing-mode:vertical-rl;direction:rtl;"

	for _, c := range borderLogicalRadiusCases(rtl, vrl, vlr, vrlRTL) {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			borderLogicalCheckRadiusCase(t, box, c)
		})
	}

	// Elliptical logical radius: x radius ends the top straight segment,
	// y radius ends the left straight segment.
	t.Run("border-start-start-radius ellipse", func(t *testing.T) {
		t.Parallel()

		borderLogicalCheckEllipseRadius(t, box)
	})
}

func borderLogicalOutlineBox(t *testing.T, decl string) *pdf.PageOps {
	t.Helper()

	return borderLogicalRender(t, "div{width:120pt;height:60pt;background:white;"+decl+"}")
}

// borderLogicalOutlineGap returns the outline stroke extremes. The box
// fill is the border box at (0, pageH-60) size 120x60 with no border.
func borderLogicalOutlineFill(t *testing.T, ops *pdf.PageOps) pdf.FillRect {
	t.Helper()

	if len(ops.Strokes) == 0 {
		t.Fatalf("no outline strokes")
	}

	pageH := ops.MediaBoxes[0][3]
	fill := ops.Fills[0]

	if fill.X != 0 || fill.W != 120 || fill.H != 60 || math.Abs(fill.Y-(pageH-60)) > 0.01 {
		t.Fatalf("border box fill = %+v, want 120x60 at page top", fill)
	}

	return fill
}

func borderLogicalOutlineExtremes(
	t *testing.T, ops *pdf.PageOps, wantWidth float64, wantColor [3]float64,
) (float64, float64, float64, float64) {
	t.Helper()

	minX, maxX, minY, maxY := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)

	for _, s := range ops.Strokes {
		if math.Abs(s.Width-wantWidth) > 0.01 || s.Color != wantColor {
			t.Fatalf("outline stroke = %+v, want width %g color %v", s, wantWidth, wantColor)
		}

		minX = math.Min(minX, math.Min(s.X1, s.X2))
		maxX = math.Max(maxX, math.Max(s.X1, s.X2))
		minY = math.Min(minY, math.Min(s.Y1, s.Y2))
		maxY = math.Max(maxY, math.Max(s.Y1, s.Y2))
	}

	return minX, maxX, minY, maxY
}

func borderLogicalOutlineGap(t *testing.T, ops *pdf.PageOps, wantWidth, wantOffset float64, wantColor [3]float64) {
	t.Helper()

	fill := borderLogicalOutlineFill(t, ops)
	minX, maxX, minY, maxY := borderLogicalOutlineExtremes(t, ops, wantWidth, wantColor)
	inflate := wantOffset + wantWidth/2

	if math.Abs(minX+inflate) > 0.01 || math.Abs(maxX-(fill.X+fill.W+inflate)) > 0.01 ||
		math.Abs(minY-(fill.Y-inflate)) > 0.01 || math.Abs(maxY-(fill.Y+fill.H+inflate)) > 0.01 {
		t.Fatalf("outline extremes x[%g,%g] y[%g,%g], want inflate %g around fill %+v",
			minX, maxX, minY, maxY, inflate, fill)
	}

	// Gap between the border-box edge and the stroke inner edge = offset.
	if gap := fill.X - (minX + wantWidth/2); math.Abs(gap-wantOffset) > 0.01 {
		t.Fatalf("outline gap = %g, want offset %g", gap, wantOffset)
	}
}

func borderLogicalCheckOutlineStyle(t *testing.T, blue [3]float64) {
	t.Helper()

	base := "outline-width:3pt;outline-color:blue;outline-offset:2pt;"

	solid := borderLogicalOutlineBox(t, base+"outline-style:solid")
	if len(solid.Strokes) != 4 {
		t.Fatalf("solid strokes = %d, want 4", len(solid.Strokes))
	}

	borderLogicalOutlineGap(t, solid, 3, 2, blue)

	dashed := borderLogicalOutlineBox(t, base+"outline-style:dashed")
	if len(dashed.Strokes) <= 4 {
		t.Fatalf("dashed strokes = %d, want more than 4 segments", len(dashed.Strokes))
	}

	borderLogicalOutlineGap(t, dashed, 3, 2, blue)

	none := borderLogicalOutlineBox(t, base+"outline-style:none")
	if len(none.Strokes) != 0 {
		t.Fatalf("none strokes = %v, want 0", none.Strokes)
	}
}

func borderLogicalCheckOutlineStill(t *testing.T) {
	t.Helper()

	body := "<div><span></span></div>"
	rules := "span{background:red;display:block;width:10pt;height:10pt}"

	control := printBoxOps(t, "div{width:120pt;height:60pt;background:white}"+rules, body, true)
	got := printBoxOps(t,
		"div{width:120pt;height:60pt;background:white;outline:4pt solid blue;outline-offset:6pt}"+rules, body, true)

	if len(control.Strokes) != 0 || len(got.Strokes) != 4 {
		t.Fatalf("control strokes %v, outline strokes %d", control.Strokes, len(got.Strokes))
	}

	if !slices.Equal(got.Fills, control.Fills) {
		t.Fatalf("fills moved by outline: got %v control %v", got.Fills, control.Fills)
	}
}

func borderLogicalCheckOutlineShorthand(t *testing.T, blue [3]float64) {
	t.Helper()

	got := borderLogicalOutlineBox(t, "outline:3pt solid blue")
	control := borderLogicalOutlineBox(t, "outline-width:3pt;outline-style:solid;outline-color:blue")

	if len(got.Strokes) != 4 {
		t.Fatalf("strokes = %d, want 4 sides", len(got.Strokes))
	}

	borderLogicalOutlineGap(t, got, 3, 0, blue)
	borderLogicalEqualEdges(t, "outline shorthand", got, control)
}

func borderLogicalCheckOutlineTokenOrder(t *testing.T, blue [3]float64) {
	t.Helper()

	got := borderLogicalOutlineBox(t, "outline:blue solid 4pt;outline-offset:1pt")
	control := borderLogicalOutlineBox(t, "outline:4pt solid blue;outline-offset:1pt")

	borderLogicalOutlineGap(t, got, 4, 1, blue)
	borderLogicalEqualEdges(t, "token order", got, control)
}

func borderLogicalCheckOutlineColor(t *testing.T, blue [3]float64) {
	t.Helper()

	got := borderLogicalOutlineBox(t, "outline-width:5pt;outline-style:solid;outline-color:blue")
	borderLogicalOutlineGap(t, got, 5, 0, blue)

	// Color alone defaults to a solid medium outline (outline.go
	// defaulting: style solid when color set, width medium = 3px).
	alone := borderLogicalOutlineBox(t, "outline-color:blue")
	borderLogicalOutlineGap(t, alone, 2.25, 0, blue)
}

func borderLogicalCheckOutlineWidth(t *testing.T, blue [3]float64) {
	t.Helper()

	for _, c := range []struct {
		value string
		width float64
	}{
		{"5pt", 5},
		{"thin", 0.75},
		{"medium", 2.25},
		{"thick", 3.75},
	} {
		ops := borderLogicalOutlineBox(t, "outline-style:solid;outline-color:blue;outline-width:"+c.value)
		borderLogicalOutlineGap(t, ops, c.width, 0, blue)
	}
}

func borderLogicalCheckOutlineOffset(t *testing.T, blue [3]float64) {
	t.Helper()

	for _, offset := range []float64{0, 5, -1} {
		decl := "outline:2pt solid blue;outline-offset:"

		switch offset {
		case 0:
			decl += "0pt"
		case 5:
			decl += "5pt"
		default:
			decl += "-1pt"
		}

		ops := borderLogicalOutlineBox(t, decl)
		borderLogicalOutlineGap(t, ops, 2, offset, blue)
	}
}

func TestPrintBorderLogicalOutline(t *testing.T) {
	t.Parallel()

	blue := [3]float64{0, 0, 1}

	// 100.3.62 outline shorthand vs its longhands, exact geometry.
	t.Run("outline shorthand", func(t *testing.T) {
		t.Parallel()

		borderLogicalCheckOutlineShorthand(t, blue)
	})

	t.Run("outline shorthand token order", func(t *testing.T) {
		t.Parallel()

		borderLogicalCheckOutlineTokenOrder(t, blue)
	})

	// 100.3.63 outline-color.
	t.Run("outline-color", func(t *testing.T) {
		t.Parallel()

		borderLogicalCheckOutlineColor(t, blue)
	})

	// 100.3.65 outline-style: solid one segment per side, dashed many, none zero.
	t.Run("outline-style", func(t *testing.T) {
		t.Parallel()

		borderLogicalCheckOutlineStyle(t, blue)
	})

	// 100.3.66 outline-width: length and keywords.
	t.Run("outline-width", func(t *testing.T) {
		t.Parallel()

		borderLogicalCheckOutlineWidth(t, blue)
	})

	// 100.3.64 outline-offset: positive, zero, negative gaps.
	t.Run("outline-offset", func(t *testing.T) {
		t.Parallel()

		borderLogicalCheckOutlineOffset(t, blue)
	})

	// Outline never moves content: fills identical with and without it.
	t.Run("outline does not move content", func(t *testing.T) {
		t.Parallel()

		borderLogicalCheckOutlineStill(t)
	})
}

func TestPrintBorderLogicalMalformed(t *testing.T) {
	t.Parallel()

	// A bogus later declaration must preserve the earlier valid winner
	// (evidence rule 3). Each case compares against the valid-only render.
	for _, c := range []struct {
		name      string
		valid     string
		malformed string // replaces the tail of valid via a second declaration
	}{
		{"border-block-start shorthand", "border-block-start:4pt solid red", "border-block-start:bogus"},
		{"border-inline-start shorthand", "border-inline-start:5pt solid red", "border-inline-start:bogus"},
		{"border-block-width", "border-top-style:solid;border-bottom-style:solid;border-block-width:6pt",
			"border-block-width:bogus"},
		{"border-block-width pair second bogus", "border-block-width:6pt;border-top-style:solid;border-bottom-style:solid",
			"border-block-width:2pt bogus"},
		{"border-block-start-color", "border-top:4pt solid black;border-block-start-color:red",
			"border-block-start-color:bogus"},
		{"border-block-style", "border-top-width:3pt;border-bottom-width:3pt;border-block-style:dashed",
			"border-block-style:bogus"},
		{"border-inline-end-width", "border-right-style:solid;border-inline-end-width:7pt", "border-inline-end-width:bogus"},
		{"border-start-start-radius", "border:2pt solid red;border-start-start-radius:16pt",
			"border-start-start-radius:bogus"},
		{"border-block-start-radius", "border:2pt solid red;border-block-start-radius:16pt",
			"border-block-start-radius:bogus"},
		{"border-inline-end-radius", "border:2pt solid red;border-inline-end-radius:16pt", "border-inline-end-radius:bogus"},
		{"outline-width", "outline-style:solid;outline-color:blue;outline-width:5pt", "outline-width:bogus"},
		{"outline-color", "outline-width:3pt;outline-style:solid;outline-color:blue", "outline-color:bogus"},
		{"outline-style dashed", "outline-width:3pt;outline-color:blue;outline-offset:2pt;outline-style:dashed",
			"outline-style:bogus"},
		{"outline-offset", "outline:2pt solid blue;outline-offset:5pt", "outline-offset:bogus"},
		{"outline shorthand", "outline:3pt solid blue", "outline:bogus"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			const box = "width:120pt;height:60pt;"

			valid := borderLogicalBox(t, c.valid)
			got := borderLogicalRender(t, "div{"+box+c.valid+";"+c.malformed+"}")

			if len(valid.Strokes) == 0 {
				t.Fatalf("%s: valid-only control paints no strokes, case is vacuous", c.name)
			}

			if !slices.Equal(got.Strokes, valid.Strokes) {
				t.Errorf("%s: malformed declaration changed the paint\n got %v\nwant %v", c.name, got.Strokes, valid.Strokes)
			}
		})
	}
}
