package convert

import (
	"math"
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 102.4.13 border-shape and 102.4.5 border-boundary paint (local
// consumer in internal/layout/border_shape_paint.go). Upstream Blinkless at
// 12057074894d implements border-shape in border_shape_paint.go:104-156
// (borderShapePaint replaces the background fill and the border stroke with
// the traced outline when one basic shape resolves) and border-boundary in
// border_boundary.go:8-15 (grammar is none, parent, or display; parent
// appends parent corner curve runs inside the child box). The grammar is
// pinned upstream in declared_shapes.go:73-76, so side names such as
// block-start are malformed values that keep control paint; they are not
// per-side selectors.

func bwShapeClose(got, want float64) bool { return math.Abs(got-want) <= 0.01 }

// bwShapeEndpoints returns stroke segment endpoints in box coordinates:
// x from the page left edge, y down from the page top. The test boxes sit
// at the page origin, so box coordinates are page coordinates.
func bwShapeEndpoints(ops *pdf.PageOps) [][2]float64 {
	pageTop := ops.MediaBoxes[0][3]

	points := make([][2]float64, 0, 2*len(ops.Strokes))

	for _, seg := range ops.Strokes {
		points = append(points,
			[2]float64{seg.X1, pageTop - seg.Y1},
			[2]float64{seg.X2, pageTop - seg.Y2})
	}

	return points
}

func bwShapeNearPoint(points [][2]float64, x, y, tol float64) bool {
	for _, point := range points {
		if math.Abs(point[0]-x) <= tol && math.Abs(point[1]-y) <= tol {
			return true
		}
	}

	return false
}

// TestPrintBorderShapeEllipsePaintsOutline: ellipse(50% 50%) on a 120x60pt
// border box replaces the rectangular border stroke with the traced
// ellipse: no stroke vertex lands near a box corner, vertices land on all
// four edge midpoints, and the segment count jumps from the control 4
// sides to the 72-gon plus its closing segment. none, two shapes, an
// untraced polygon, and malformed values keep control paint, and a
// non-uniform border keeps its rectangular sides (the stroke replacement
// needs one uniform border, upstream border_shape_paint.go:143-146).
func TestPrintBorderShapeEllipsePaintsOutline(t *testing.T) {
	t.Parallel()

	const base = "div{box-sizing:border-box;width:120pt;height:60pt;background:#ffffff;border:3pt solid #ff0000;"

	control := printBoxOps(t, base+"}", "<div></div>", true)

	if len(control.Strokes) != 4 {
		t.Fatalf("control strokes = %v, want the 4 rectangular sides", control.Strokes)
	}

	got := printBoxOps(t, base+"border-shape:ellipse(50% 50%);}", "<div></div>", true)

	if len(got.Strokes) < 70 {
		t.Fatalf("ellipse strokes = %d segments, want the traced 72-gon (73 segments)", len(got.Strokes))
	}

	t.Logf("ellipse segments=%d control segments=%d", len(got.Strokes), len(control.Strokes))

	if slices.Equal(got.Strokes, control.Strokes) {
		t.Error("ellipse paint equals the rectangular control")
	}

	bwCheckEllipsePoints(t, bwShapeEndpoints(got))

	if len(got.Fills) != 1 || !bwShapeClose(got.Fills[0].W, 120) || !bwShapeClose(got.Fills[0].H, 60) {
		t.Errorf("ellipse fill = %v, want one fill spanning the 120x60 box (ellipse extents touch every edge)", got.Fills)
	}

	bwCheckEllipseInvalidShapes(t, base, control)
	bwCheckEllipseNonUniform(t, base)
}

// bwCheckEllipsePoints pins ellipse vertices: corners absent,
// edge midpoints present.
func bwCheckEllipsePoints(t *testing.T, points [][2]float64) {
	t.Helper()

	for _, corner := range [][2]float64{{0, 0}, {120, 0}, {0, 60}, {120, 60}} {
		if bwShapeNearPoint(points, corner[0], corner[1], 6) {
			t.Errorf("ellipse stroke vertex near corner %v, want corners absent", corner)
		}
	}

	for _, mid := range [][2]float64{{60, 0}, {120, 30}, {60, 60}, {0, 30}} {
		if !bwShapeNearPoint(points, mid[0], mid[1], 1) {
			t.Errorf("ellipse stroke has no vertex at edge midpoint %v", mid)
		}
	}
}

// bwCheckEllipseInvalidShapes pins invalid border-shape values to
// the rectangular control paint.
func bwCheckEllipseInvalidShapes(t *testing.T, base string, control *pdf.PageOps) {
	t.Helper()

	for _, decl := range []string{
		"border-shape:none;",
		"border-shape:ellipse(50% 50%) ellipse(40% 40%);",
		"border-shape:blob(1pt);",
		"border-shape:ellipse(50% 50%;",
	} {
		kept := printBoxOps(t, base+decl+"}", "<div></div>", true)

		if !slices.Equal(kept.Strokes, control.Strokes) || !slices.Equal(kept.Fills, control.Fills) {
			t.Errorf("%s changed control paint\n got strokes %v fills %v\nwant strokes %v fills %v",
				decl, kept.Strokes, kept.Fills, control.Strokes, control.Fills)
		}
	}

	// CSS Borders 4: polygon() is a valid <basic-shape> that Blinkless paints.
	poly := printBoxOps(t, base+"border-shape:polygon(0 0,120pt 0,120pt 60pt);}", "<div></div>", true)
	if slices.Equal(poly.Strokes, control.Strokes) {
		t.Errorf("border-shape:polygon() matched rectangular control, want polygon outline")
	}
}

// bwCheckEllipseNonUniform pins non-uniform border widths keeping
// the rectangular sides under border-shape.
func bwCheckEllipseNonUniform(t *testing.T, base string) {
	t.Helper()

	// Non-uniform border widths keep the rectangular sides: the stroke
	// replacement requires one uniform border.
	wideBase := base + "border-top-width:9pt;"

	wideControl := printBoxOps(t, wideBase+"}", "<div></div>", true)
	wideGot := printBoxOps(t, wideBase+"border-shape:ellipse(50% 50%);}", "<div></div>", true)

	if !slices.Equal(wideGot.Strokes, wideControl.Strokes) {
		t.Errorf("non-uniform border-shape strokes = %v, want the rectangular sides %v",
			wideGot.Strokes, wideControl.Strokes)
	}
}

// bwCheckBoundaryRunEndpoints pins every boundary run endpoint
// inside the 50x20 child box at the origin.
func bwCheckBoundaryRunEndpoints(t *testing.T, runs []pdf.StrokeSegment, pageTop float64) {
	t.Helper()

	for _, seg := range runs {
		for _, end := range [][2]float64{
			{seg.X1, pageTop - seg.Y1},
			{seg.X2, pageTop - seg.Y2},
		} {
			if end[0] < -1 || end[0] > 51 || end[1] < -1 || end[1] > 21 {
				t.Errorf("boundary run endpoint %v leaves the 50x20 child box at the origin", end)
			}
		}
	}
}

// bwCheckBoundaryReplacedSides pins the upstream replacement semantics:
// no rectangular control side survives verbatim, and the clipped polygon
// stroke keeps straight right and bottom runs inset by half the border
// width (2pt for the 4pt probe border on the 50x20 child).
func bwCheckBoundaryReplacedSides(t *testing.T, control, got *pdf.PageOps, pageTop float64) {
	t.Helper()

	for _, seg := range control.Strokes {
		for _, cand := range got.Strokes {
			if cand == seg {
				t.Errorf("boundary kept rectangular control side %v", seg)
			}
		}
	}

	haveBottom, haveRight := bwBoundaryStraightRuns(got, pageTop)

	if !haveBottom {
		t.Errorf("boundary stroke has no inset bottom run near canvas y=18: %v", got.Strokes)
	}

	if !haveRight {
		t.Errorf("boundary stroke has no inset right run near canvas x=48: %v", got.Strokes)
	}
}

// bwBoundaryStraightRuns reports whether the polygon stroke kept its
// straight bottom run (inset to canvas y=18) and right run (inset to
// canvas x=48) for the 50x20 child with a 4pt border.
func bwBoundaryStraightRuns(got *pdf.PageOps, pageTop float64) (bool, bool) {
	var bottom, right bool

	for _, seg := range got.Strokes {
		if seg.Y1 == seg.Y2 && math.Abs(pageTop-seg.Y1-18) < 0.5 && math.Abs(seg.X2-seg.X1) > 20 {
			bottom = true
		}

		if seg.X1 == seg.X2 && math.Abs(seg.X1-48) < 0.5 && math.Abs(seg.Y2-seg.Y1) > 5 {
			right = true
		}
	}

	return bottom, right
}

// bwBoundaryDiagonal counts stroke segments that run diagonally (both
// deltas nonzero), the shape of a traced corner curve run. Rectangular
// border sides are axis aligned, so a control box has none.
func bwBoundaryDiagonal(ops *pdf.PageOps) []pdf.StrokeSegment {
	var out []pdf.StrokeSegment

	for _, seg := range ops.Strokes {
		if math.Abs(seg.X2-seg.X1) > 0.01 && math.Abs(seg.Y2-seg.Y1) > 0.01 {
			out = append(out, seg)
		}
	}

	return out
}

// TestPrintBorderBoundaryParentPaintsCurve: a child in the corner of a
// rounded parent with border-boundary:parent is redrawn clipped to the
// parent outline: diagonal curve segments replace the rectangular border,
// matching upstream border_boundary.go. none, display, a child clear of
// every parent curve, and side-name values (outside the
// none|parent|display grammar, so the cascade gate rejects them) keep the
// rectangular control paint.
func TestPrintBorderBoundaryParentPaintsCurve(t *testing.T) {
	t.Parallel()

	const rules = "section{box-sizing:border-box;width:150pt;height:60pt;border-radius:50%;background:#eeeeee}" +
		"div{box-sizing:border-box;width:50pt;height:20pt;border:4pt solid #ff0000;"

	const body = "<section><div></div></section>"

	control := printBoxOps(t, rules+"}", body, true)

	if len(bwBoundaryDiagonal(control)) != 0 {
		t.Fatalf("control has diagonal runs %v, want only rectangular sides", bwBoundaryDiagonal(control))
	}

	got := printBoxOps(t, rules+"border-boundary:parent;}", body, true)
	runs := bwBoundaryDiagonal(got)

	if len(runs) == 0 {
		t.Fatal("border-boundary:parent in the parent corner painted no curve run")
	}

	t.Logf("boundary diagonal run segments=%d control strokes=%d total strokes=%d", len(runs), len(control.Strokes),
		len(got.Strokes))

	bwCheckBoundaryRunEndpoints(t, runs, got.MediaBoxes[0][3])
	bwCheckBoundaryReplacedSides(t, control, got, got.MediaBoxes[0][3])

	for _, decl := range []string{
		"border-boundary:none;",
		"border-boundary:display;",
		"border-boundary:top;",
		"border-boundary:right;",
		"border-boundary:bottom;",
		"border-boundary:left;",
		"border-boundary:block-start;",
		"border-boundary:block-end;",
		"border-boundary:inline-start;",
		"border-boundary:inline-end;",
	} {
		kept := printBoxOps(t, rules+decl+"}", body, true)

		if !slices.Equal(kept.Strokes, control.Strokes) {
			t.Errorf("%s changed control paint: strokes %v, want %v", decl, kept.Strokes, control.Strokes)
		}
	}

	// A child clear of every parent corner curve gets no run. Use padding-top
	// on section so div sits 25pt inside section instead of collapsing its
	// margin-top out of section (CSS 2.1 section 8.3.1).
	const clearRules = "section{box-sizing:border-box;width:150pt;height:60pt;" +
		"padding-top:25pt;border-radius:50%;background:#eeeeee}" +
		"div{box-sizing:border-box;width:30pt;height:10pt;margin-left:60pt;" +
		"border:4pt solid #ff0000;border-boundary:parent;}"

	clearOps := printBoxOps(t, clearRules, body, true)

	if diagonals := bwBoundaryDiagonal(clearOps); len(diagonals) != 0 {
		t.Errorf("clear child boundary runs = %v, want none", diagonals)
	}
}
