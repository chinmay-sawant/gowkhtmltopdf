package convert

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 102.3 per-name corner cases, batch B (16 spellings):
//
//	corner-inline-start, corner-inline-start-shape,
//	corner-left, corner-left-shape,
//	corner-right, corner-right-shape,
//	corner-start-end, corner-start-end-shape,
//	corner-start-start, corner-start-start-shape,
//	corner-top, corner-top-left, corner-top-left-shape,
//	corner-top-right, corner-top-right-shape, corner-top-shape.
//
// The shared corner-shape chrome path is already pinned by
// blinkless_corner_shapes_test.go (corner-shape on all corners, mixed
// corners, malformed preserves round). These tests prove each remaining
// spelling reaches its own corner(s) in PDF output: a round control
// (border-radius:20pt, no corner declaration) is compared with the
// declared case. Named corners must show the declared signature and
// differ from control; unnamed corners must keep the control geometry.
//
// Physical mapping in horizontal-tb ltr (corner_shape.go
// CornerShapePropCorners: top-left 0, top-right 1, bottom-right 2,
// bottom-left 3): start-start = TL, start-end = TR,
// inline-start / left = TL+BL, right = TR+BR, top = TL+TR.
//
// Logical (start/end/inline) spellings are proved here in horizontal
// writing only (default horizontal-tb, ltr). Vertical writing mode and
// rtl direction are not exercised at PDF level in this file; the
// logical-to-physical map for those is pinned at helper level by
// TestPrintCornerShapeLogicalMapping in blinkless_corner_shapes_test.go.
//
// Paint note: when any corner is non-round, prependChrome traces the
// whole box with AppendCornerShapeOutline, which also samples round
// corners (corner_shape.go:894). So an unnamed round corner in outline
// mode is 7 sampled points on the control circle, not curve segments
// like the all-round control. "Matches control" below therefore means:
// edge endpoints at the control radius (20pt) and every interior sample
// on the control circle (distance 20 from the inner corner point),
// with no scoop or bevel signature. A second exact check compares the
// candidate point-for-point with a reference built from primitives the
// existing pillar already pins (border-radius radii + corner-shape
// four-value shapes in TL TR BR BL order).
//
// Value forms follow the showcase cards: shape-only properties take
// `scoop`; shorthands take `18px bevel` (18px = 13.5pt at 0.75pt/px).

const (
	cornerNamesBBoxW    = 124.0 // 120pt content + 2pt border each side
	cornerNamesBBoxH    = 64.0
	cornerNamesBControl = 20.0 // control border-radius, pt
	cornerNamesBBevelR  = 13.5 // 18px in pt
)

func cornerNamesBCornerLabels() [4]string {
	return [4]string{"top-left", "top-right", "bottom-right", "bottom-left"}
}

type cornerNamesBCase struct {
	prop  string
	decl  string
	named []int
	bevel bool // shorthand `18px bevel`; otherwise shape-only `scoop`
}

func cornerNamesBRules(decl string) string {
	return "div{width:120pt;height:60pt;background:red;border:2pt solid blue;border-radius:20pt;" + decl + "}"
}

// Reference: mixed border-radius (named shorthand corners at 13.5pt,
// others at the 20pt control radius) plus corner-shape with the
// declared shape on named corners and round elsewhere, TL TR BR BL.
func cornerNamesBReferenceRules(named []int, bevel bool) string {
	radii := [4]string{"20pt", "20pt", "20pt", "20pt"}
	shapes := [4]string{"round", "round", "round", "round"}

	for _, corner := range named {
		if bevel {
			radii[corner] = "13.5pt"
			shapes[corner] = "bevel"
		} else {
			shapes[corner] = "scoop"
		}
	}

	return "div{width:120pt;height:60pt;background:red;border:2pt solid blue;border-radius:" +
		strings.Join(radii[:], " ") + ";corner-shape:" + strings.Join(shapes[:], " ") + ";}"
}

// cornerNamesBToLocal maps a canvas-relative point (x from left, y from
// top) into corner-local coordinates: u along the horizontal edge away
// from the outer corner, v along the vertical edge away from it.
func cornerNamesBToLocal(point layout.CornerShapePoint, width, height float64, corner int) layout.CornerShapePoint {
	switch corner {
	case 1:
		return layout.CornerShapePoint{X: width - point.X, Y: point.Y}
	case 2:
		return layout.CornerShapePoint{X: width - point.X, Y: height - point.Y}
	case 3:
		return layout.CornerShapePoint{X: point.X, Y: height - point.Y}
	default:
		return point
	}
}

// cornerNamesBLocalInRegion returns, in path order, the corner-local
// points of one corner square of the given size.
func cornerNamesBLocalInRegion(points []layout.CornerShapePoint, width, height float64, corner int,
	region float64) []layout.CornerShapePoint {
	var local []layout.CornerShapePoint

	for _, point := range points {
		lp := cornerNamesBToLocal(point, width, height, corner)

		if lp.X >= -0.01 && lp.Y >= -0.01 && lp.X <= region+0.01 && lp.Y <= region+0.01 {
			local = append(local, lp)
		}
	}

	return local
}

func cornerNamesBPointIndex(points []layout.CornerShapePoint, xPos, yPos float64) int {
	for idx, point := range points {
		if cornerShapeClose(point.X, xPos) && cornerShapeClose(point.Y, yPos) {
			return idx
		}
	}

	return -1
}

func cornerNamesBInteriorCount(points []layout.CornerShapePoint, limit float64) int {
	count := 0

	for _, point := range points {
		if point.X > 0.01 && point.Y > 0.01 && point.X < limit-0.01 && point.Y < limit-0.01 {
			count++
		}
	}

	return count
}

// Scoop signature at the 20pt control radius: edge endpoints unchanged,
// 7 interior samples, midpoint at (20/sqrt2, 20/sqrt2) past the bevel
// line (normalized sum sqrt2 > 1).
func cornerNamesBRequireScoop(t *testing.T, label string, local []layout.CornerShapePoint) {
	t.Helper()

	if cornerNamesBPointIndex(local, cornerNamesBControl, 0) < 0 || cornerNamesBPointIndex(local, 0,
		cornerNamesBControl) < 0 {
		t.Errorf("%s: scoop edge endpoints missing in %v, want (20,0) and (0,20)", label, local)
	}

	if inside := cornerNamesBInteriorCount(local, cornerNamesBControl); inside != 7 {
		t.Errorf("%s: scoop interior samples=%d, want 7 in %v", label, inside, local)
	}

	mid := cornerNamesBControl / math.Sqrt2

	if cornerNamesBPointIndex(local, mid, mid) < 0 {
		t.Errorf("%s: scoop midpoint (%g,%g) not found in %v", label, mid, mid, local)
	}

	maxSum := 0.0

	for _, point := range local {
		if sum := point.X + point.Y; sum > maxSum {
			maxSum = sum
		}
	}

	if maxSum <= 28 {
		t.Errorf("%s: scoop max u+v=%g, want > 28 (past bevel line sums to 20)", label, maxSum)
	}
}

// Bevel signature for `18px bevel` (13.5pt): edge endpoints at 13.5pt,
// no interior samples, and the two endpoints adjacent in the path
// (one straight chamfer segment).
func cornerNamesBRequireBevel(t *testing.T, label string, local []layout.CornerShapePoint) {
	t.Helper()

	first := cornerNamesBPointIndex(local, cornerNamesBBevelR, 0)
	second := cornerNamesBPointIndex(local, 0, cornerNamesBBevelR)

	if first < 0 || second < 0 {
		t.Errorf("%s: bevel edge endpoints missing in %v, want (13.5,0) and (0,13.5)", label, local)

		return
	}

	if diff := first - second; diff != 1 && diff != -1 {
		t.Errorf("%s: bevel endpoints not adjacent (indices %d,%d) in %v", label, first, second, local)
	}

	if inside := cornerNamesBInteriorCount(local, cornerNamesBBevelR); inside != 0 {
		t.Errorf("%s: bevel interior samples=%d, want 0 in %v", label, inside, local)
	}

	if cornerNamesBPointIndex(local, cornerNamesBControl, 0) >= 0 || cornerNamesBPointIndex(local, 0,
		cornerNamesBControl) >= 0 {
		t.Errorf("%s: bevel corner still has 20pt control endpoints in %v", label, local)
	}
}

// Round corner matching control: edge endpoints at 20pt, 7 interior
// samples on the control circle (distance 20 from inner corner
// (20,20)), midpoint at (20-20/sqrt2, 20-20/sqrt2), all sums strictly
// inside the bevel line (no scoop, no bevel).
func cornerNamesBRequireRound(t *testing.T, label string, local []layout.CornerShapePoint) {
	t.Helper()

	if cornerNamesBPointIndex(local, cornerNamesBControl, 0) < 0 || cornerNamesBPointIndex(local, 0,
		cornerNamesBControl) < 0 {
		t.Errorf("%s: round edge endpoints missing in %v, want control (20,0) and (0,20)", label, local)
	}

	if inside := cornerNamesBInteriorCount(local, cornerNamesBControl); inside != 7 {
		t.Errorf("%s: round interior samples=%d, want 7 sampled points in %v", label, inside, local)
	}

	mid := cornerNamesBControl - cornerNamesBControl/math.Sqrt2

	if cornerNamesBPointIndex(local, mid, mid) < 0 {
		t.Errorf("%s: round midpoint (%g,%g) not found in %v", label, mid, mid, local)
	}

	cornerNamesBCheckRoundPoints(t, label, local)
}

// cornerNamesBCheckRoundPoints pins every interior round sample to
// the control circle and inside the bevel line.
func cornerNamesBCheckRoundPoints(t *testing.T, label string, local []layout.CornerShapePoint) {
	t.Helper()

	for _, point := range local {
		if point.X <= 0.01 || point.Y <= 0.01 || point.X >= 19.99 || point.Y >= 19.99 {
			continue
		}

		dist := math.Hypot(cornerNamesBControl-point.X, cornerNamesBControl-point.Y)

		if math.Abs(dist-cornerNamesBControl) > 0.1 {
			t.Errorf("%s: round sample (%g,%g) off control circle: distance from (20,20)=%g, want 20", label, point.X, point.Y,
				dist)
		}

		if point.X+point.Y >= 19 {
			t.Errorf("%s: round sample (%g,%g) sum %g reaches bevel line, want strictly inside", label, point.X, point.Y,
				point.X+point.Y)
		}
	}
}

func cornerNamesBRequireSamePath(t *testing.T, label string, candPath, refPath cornerRawPath, candFill,
	refFill pdf.FillRect) {
	t.Helper()

	cand := cornerRelPoints(candPath, candFill)
	ref := cornerRelPoints(refPath, refFill)

	if len(cand) != len(ref) {
		t.Errorf("%s: candidate path has %d points %v, want reference %d points %v", label, len(cand), cand, len(ref), ref)

		return
	}

	for idx := range cand {
		if !cornerShapeClose(cand[idx].X, ref[idx].X) || !cornerShapeClose(cand[idx].Y, ref[idx].Y) {
			t.Errorf("%s: point %d candidate (%g,%g), want reference (%g,%g)", label, idx, cand[idx].X, cand[idx].Y,
				ref[idx].X, ref[idx].Y)
		}
	}

	if len(candPath.curve) != len(refPath.curve) {
		t.Errorf("%s: candidate has %d segment flags, want reference %d", label, len(candPath.curve), len(refPath.curve))
	}

	for idx := range candPath.curve {
		if idx < len(refPath.curve) && candPath.curve[idx] != refPath.curve[idx] {
			t.Errorf("%s: segment %d curve=%v, want reference %v", label, idx, candPath.curve[idx], refPath.curve[idx])
		}
	}
}

func cornerNamesBRun(t *testing.T, tc cornerNamesBCase) {
	t.Helper()

	_, controlStrokePath, controlOps := cornerShapeRawPaths(t, cornerNamesBRules(""))
	controlFill := cornerRedFill(t, controlOps)
	controlStroke := cornerRelPoints(controlStrokePath, controlFill)

	curves := 0

	for _, isCurve := range controlStrokePath.curve {
		if isCurve {
			curves++
		}
	}

	if curves < 4 {
		t.Fatalf("%s: round control stroke has %d curve segments, want at least 4", tc.prop, curves)
	}

	candFillPath, candStrokePath, candOps := cornerShapeRawPaths(t, cornerNamesBRules(tc.decl))
	candFill := cornerRedFill(t, candOps)

	if !cornerShapeClose(candFill.W, cornerNamesBBoxW) || !cornerShapeClose(candFill.H, cornerNamesBBoxH) {
		t.Fatalf("%s: declared fill box %gx%g, want %gx%g", tc.prop, candFill.W, candFill.H, cornerNamesBBoxW,
			cornerNamesBBoxH)
	}

	refFillPath, refStrokePath, refOps := cornerShapeRawPaths(t, cornerNamesBReferenceRules(tc.named, tc.bevel))
	refFill := cornerRedFill(t, refOps)

	cornerNamesBRequireSamePath(t, tc.prop+" fill", candFillPath, refFillPath, candFill, refFill)
	cornerNamesBRequireSamePath(t, tc.prop+" stroke", candStrokePath, refStrokePath, candFill, refFill)

	candStroke := cornerRelPoints(candStrokePath, candFill)
	candFillPoints := cornerRelPoints(candFillPath, candFill)

	named := [4]bool{}

	for _, corner := range tc.named {
		named[corner] = true
	}

	for corner := range 4 {
		label := tc.prop + " " + cornerNamesBCornerLabels()[corner]
		ctrlLocal := cornerNamesBLocalInRegion(controlStroke, controlFill.W, controlFill.H, corner, cornerNamesBControl)
		candLocal := cornerNamesBLocalInRegion(candStroke, candFill.W, candFill.H, corner, cornerNamesBControl)
		fillLocal := cornerNamesBLocalInRegion(candFillPoints, candFill.W, candFill.H, corner, cornerNamesBControl)

		cornerNamesBCheckCorner(t, label, tc.bevel, named[corner], ctrlLocal, candLocal, fillLocal)
	}
}

// cornerNamesBCheckCorner pins one corner: the control endpoints
// exist, then bevel, scoop or round requirements apply to the
// candidate stroke and fill locals.
func cornerNamesBCheckCorner(
	t *testing.T, label string, bevel, isNamed bool, ctrlLocal, candLocal, fillLocal []layout.CornerShapePoint,
) {
	t.Helper()

	if cornerNamesBPointIndex(ctrlLocal, cornerNamesBControl, 0) < 0 || cornerNamesBPointIndex(ctrlLocal, 0,
		cornerNamesBControl) < 0 {
		t.Fatalf("%s: control endpoints missing in %v", label, ctrlLocal)
	}

	if isNamed && bevel {
		cornerNamesBRequireBevel(t, label+" stroke", candLocal)
		cornerNamesBRequireBevel(t, label+" fill", fillLocal)

		if cornerNamesBPointIndex(ctrlLocal, cornerNamesBBevelR, 0) >= 0 {
			t.Errorf("%s: control already has 13.5pt endpoint, bevel change not attributable", label)
		}

		return
	}

	if isNamed {
		cornerNamesBRequireScoop(t, label+" stroke", candLocal)
		cornerNamesBRequireScoop(t, label+" fill", fillLocal)

		if inside := cornerNamesBInteriorCount(ctrlLocal, cornerNamesBControl); inside != 0 {
			t.Errorf("%s: control interior samples=%d, want 0 so scoop change is attributable", label, inside)
		}

		return
	}

	cornerNamesBRequireRound(t, label+" stroke", candLocal)
	cornerNamesBRequireRound(t, label+" fill", fillLocal)
}

func TestPrintCornerInlineStart102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-inline-start", decl: "corner-inline-start: 18px bevel;",
		named: []int{0, 3}, bevel: true})
}

func TestPrintCornerInlineStartShape102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-inline-start-shape", decl: "corner-inline-start-shape: scoop;",
		named: []int{0, 3}})
}

func TestPrintCornerLeft102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-left", decl: "corner-left: 18px bevel;", named: []int{0, 3},
		bevel: true})
}

func TestPrintCornerLeftShape102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-left-shape", decl: "corner-left-shape: scoop;", named: []int{0, 3}})
}

func TestPrintCornerRight102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-right", decl: "corner-right: 18px bevel;", named: []int{1, 2},
		bevel: true})
}

func TestPrintCornerRightShape102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-right-shape", decl: "corner-right-shape: scoop;", named: []int{1,
		2}})
}

func TestPrintCornerStartEnd102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-start-end", decl: "corner-start-end: 18px bevel;", named: []int{1},
		bevel: true})
}

func TestPrintCornerStartEndShape102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-start-end-shape", decl: "corner-start-end-shape: scoop;",
		named: []int{1}})
}

func TestPrintCornerStartStart102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-start-start", decl: "corner-start-start: 18px bevel;",
		named: []int{0}, bevel: true})
}

func TestPrintCornerStartStartShape102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-start-start-shape", decl: "corner-start-start-shape: scoop;",
		named: []int{0}})
}

func TestPrintCornerTop102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-top", decl: "corner-top: 18px bevel;", named: []int{0, 1},
		bevel: true})
}

func TestPrintCornerTopLeft102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-top-left", decl: "corner-top-left: 18px bevel;", named: []int{0},
		bevel: true})
}

func TestPrintCornerTopLeftShape102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-top-left-shape", decl: "corner-top-left-shape: scoop;",
		named: []int{0}})
}

func TestPrintCornerTopRight102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-top-right", decl: "corner-top-right: 18px bevel;", named: []int{1},
		bevel: true})
}

func TestPrintCornerTopRightShape102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-top-right-shape", decl: "corner-top-right-shape: scoop;",
		named: []int{1}})
}

func TestPrintCornerTopShape102B(t *testing.T) {
	t.Parallel()
	cornerNamesBRun(t, cornerNamesBCase{prop: "corner-top-shape", decl: "corner-top-shape: scoop;", named: []int{0, 1}})
}

// Malformed declarations store nothing: the declared box paints
// exactly the round control, point for point, on fill and stroke.
func TestPrintCornerNamesBMalformed102B(t *testing.T) {
	t.Parallel()

	controlFillPath, controlStrokePath, controlOps := cornerShapeRawPaths(t, cornerNamesBRules(""))
	controlFill := cornerRedFill(t, controlOps)

	for _, decl := range []string{
		"corner-inline-start: bogus;",
		"corner-left-shape: bogus;",
		"corner-start-end: bogus;",
		"corner-start-start-shape: bogus junk;",
		"corner-top: bogus;",
		"corner-top-left: bogus;",
		"corner-top-right-shape: bogus;",
	} {
		candFillPath, candStrokePath, candOps := cornerShapeRawPaths(t, cornerNamesBRules(decl))
		candFill := cornerRedFill(t, candOps)

		cornerNamesBRequireSamePath(t, decl+" fill", candFillPath, controlFillPath, candFill, controlFill)
		cornerNamesBRequireSamePath(t, decl+" stroke", candStrokePath, controlStrokePath, candFill, controlFill)
	}
}
