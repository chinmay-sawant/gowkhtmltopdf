package convert

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const cornerNamesAScoop = "scoop"

const cornerNamesABevel = "bevel"

const cornerNamesARound = "round"

// Phase 102.3 rows 102.3.1-102.3.17, first half of the corner-name
// spellings: corner, corner-block-end(-shape), corner-block-start(-shape),
// corner-bottom(-left(-shape), -right(-shape), -shape), corner-end-end(-shape),
// corner-end-start(-shape), corner-inline-end(-shape).
//
// The pillar in blinkless_corner_shapes_test.go verified corner-shape
// itself. These cases prove each sibling spelling reaches its own named
// corner(s) in the painted PDF (red fill path and blue border stroke),
// leaves every unnamed corner geometrically identical to the round
// control, and that a bogus value keeps the control geometry exactly.
//
// Canvas box is 124x64 (120x60 content plus 2pt borders) at radius 20pt.
// Corner indices follow layout: TL 0, TR 1, BR 2, BL 3. Horizontal ltr
// logical mapping: block-start = top side, block-end = bottom side,
// inline-end = right side, end-end = bottom-right, end-start = bottom-left.

type cornerNamesAPathProbe struct {
	kind          string
	interior      int
	scoopInterior int
	roundInterior int
	maxSum        float64
	circleMaxErr  float64
	curveSegs     int
	chamferDX     float64
	chamferDY     float64
	signatures    []string
	regionPoints  []layout.CornerShapePoint
}

const (
	cornerNamesATL = 0
	cornerNamesATR = 1
	cornerNamesABR = 2
	cornerNamesABL = 3
)

// cornerNamesARegionBounds returns the x/y bounds of one corner
// region expanded by eps, and whether corner is a known corner.
func cornerNamesARegionBounds(corner int, eps float64) (float64, float64, float64, float64, bool) {
	const (
		boxW   = 124.0
		boxH   = 64.0
		radius = 20.0
	)

	switch corner {
	case cornerNamesATL:
		return -eps, radius + eps, -eps, radius + eps, true
	case cornerNamesATR:
		return boxW - radius - eps, boxW + eps, -eps, radius + eps, true
	case cornerNamesABR:
		return boxW - radius - eps, boxW + eps, boxH - radius - eps, boxH + eps, true
	case cornerNamesABL:
		return -eps, radius + eps, boxH - radius - eps, boxH + eps, true
	default:
		return 0, 0, 0, 0, false
	}
}

func cornerNamesAInRegion(corner int, p layout.CornerShapePoint) bool {
	xLo, xHi, yLo, yHi, ok := cornerNamesARegionBounds(corner, 0.01)
	if !ok {
		return false
	}

	return p.X >= xLo && p.X <= xHi && p.Y >= yLo && p.Y <= yHi
}

func cornerNamesAInterior(corner int, p layout.CornerShapePoint) bool {
	xLo, xHi, yLo, yHi, ok := cornerNamesARegionBounds(corner, 0)
	if !ok {
		return false
	}

	return p.X > xLo && p.X < xHi && p.Y > yLo && p.Y < yHi
}

// cornerNamesAProbeSegments fills the segment signatures and
// kind classification on probe from the path segments.
// cornerNamesAProbeSegment folds one path segment into probe:
// signature, curve count, or chamfer extents.
func cornerNamesAProbeSegment(probe *cornerNamesAPathProbe, corner, _ int, from, to layout.CornerShapePoint,
	isCurve bool) {
	mid := layout.CornerShapePoint{X: (from.X + to.X) / 2, Y: (from.Y + to.Y) / 2}

	if !cornerNamesAInRegion(corner, mid) {
		return
	}

	probe.signatures = append(probe.signatures, fmt.Sprintf("(%g,%g)->(%g,%g) curve=%v",
		from.X, from.Y, to.X, to.Y, isCurve))

	if isCurve {
		probe.curveSegs++
	} else {
		dx := to.X - from.X
		if dx < 0 {
			dx = -dx
		}

		dy := to.Y - from.Y
		if dy < 0 {
			dy = -dy
		}

		if cornerShapeClose(dx, 20) && cornerShapeClose(dy, 20) {
			probe.chamferDX, probe.chamferDY = dx, dy
		}
	}
}

func cornerNamesAProbeSegments(probe *cornerNamesAPathProbe, corner int, path cornerRawPath,
	points []layout.CornerShapePoint) {
	for seg := 0; seg < len(path.curve) && seg+1 < len(points); seg++ {
		cornerNamesAProbeSegment(probe, corner, seg, points[seg], points[seg+1], path.curve[seg])
	}

	switch {
	case probe.scoopInterior > 0:
		probe.kind = cornerNamesAScoop
	case probe.chamferDX != 0 || probe.chamferDY != 0:
		probe.kind = cornerNamesABevel
	case probe.curveSegs > 0 || probe.roundInterior > 0:
		probe.kind = cornerNamesARound
	}
}

func cornerNamesAProbeCorner(corner int, path cornerRawPath, points []layout.CornerShapePoint) cornerNamesAPathProbe {
	probe := cornerNamesAPathProbe{kind: "none"}

	// Normalized edge-distance sum discriminates the sampled shapes:
	// bevel lies on sum 1, a round arc sampled point sums below 1, and
	// a scoop point bulges past the chamfer with sum above 1. The arc
	// centre per corner lets sampled round points be checked on the
	// radius-20 circle the bezier control draws.
	centres := [4]layout.CornerShapePoint{{X: 20, Y: 20}, {X: 104, Y: 20}, {X: 104, Y: 44}, {X: 20, Y: 44}}
	sums := [4]func(layout.CornerShapePoint) float64{
		func(p layout.CornerShapePoint) float64 { return (p.X + p.Y) / 20 },
		func(p layout.CornerShapePoint) float64 { return ((124 - p.X) + p.Y) / 20 },
		func(p layout.CornerShapePoint) float64 { return ((124 - p.X) + (64 - p.Y)) / 20 },
		func(p layout.CornerShapePoint) float64 { return (p.X + (64 - p.Y)) / 20 },
	}

	for _, point := range points {
		if cornerNamesAInRegion(corner, point) {
			probe.regionPoints = append(probe.regionPoints, point)
		}

		if cornerNamesAInterior(corner, point) {
			probe.interior++

			sum := sums[corner](point)
			if sum > probe.maxSum {
				probe.maxSum = sum
			}

			if sum > 1.05 {
				probe.scoopInterior++
			} else {
				probe.roundInterior++
			}

			dx := point.X - centres[corner].X
			dy := point.Y - centres[corner].Y

			if err := math.Abs(math.Sqrt(dx*dx+dy*dy) - 20); err > probe.circleMaxErr {
				probe.circleMaxErr = err
			}
		}
	}

	cornerNamesAProbeSegments(&probe, corner, path, points)

	return probe
}

func cornerNamesAProbes(path cornerRawPath, fill pdf.FillRect) [4]cornerNamesAPathProbe {
	points := cornerRelPoints(path, fill)

	var probes [4]cornerNamesAPathProbe

	for corner := range 4 {
		probes[corner] = cornerNamesAProbeCorner(corner, path, points)
	}

	return probes
}

func cornerNamesAHasPoint(points []layout.CornerShapePoint, x, y float64) bool {
	for _, point := range points {
		if cornerShapeClose(point.X, x) && cornerShapeClose(point.Y, y) {
			return true
		}
	}

	return false
}

func cornerNamesAAnchors(corner int) [2]layout.CornerShapePoint {
	switch corner {
	case cornerNamesATR:
		return [2]layout.CornerShapePoint{{X: 104, Y: 0}, {X: 124, Y: 20}}
	case cornerNamesABR:
		return [2]layout.CornerShapePoint{{X: 124, Y: 44}, {X: 104, Y: 64}}
	case cornerNamesABL:
		return [2]layout.CornerShapePoint{{X: 0, Y: 44}, {X: 20, Y: 64}}
	default:
		return [2]layout.CornerShapePoint{{X: 20, Y: 0}, {X: 0, Y: 20}}
	}
}

func cornerNamesASignatureEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for idx := range a {
		if a[idx] != b[idx] {
			return false
		}
	}

	return true
}

// cornerNamesACase is one corner-names A table row.
type cornerNamesACase struct {
	prop    string
	decl    string
	kind    string
	corners []int
}

// cornerNamesACheckCorner pins one corner probe against its
// kind expectation or the round control.
// cornerNamesACheckAffectedScoop pins affected scoop corners.
func cornerNamesACheckAffectedScoop(t *testing.T, tc cornerNamesACase, label, cornerName string,
	probe cornerNamesAPathProbe) {
	t.Helper()

	if probe.scoopInterior != 7 {
		t.Errorf("%s %s corner %s: scoop interior=%d, want 7 (segs=%v)", tc.prop, label, cornerName,
			probe.scoopInterior, probe.signatures)
	}

	if !cornerShapeClose(probe.maxSum, math.Sqrt2) {
		t.Errorf("%s %s corner %s: scoop max normalized sum=%g, want sqrt2 %g", tc.prop, label, cornerName,
			probe.maxSum, math.Sqrt2)
	}
}

// cornerNamesACheckAffectedBevel pins affected bevel corners.
func cornerNamesACheckAffectedBevel(t *testing.T, tc cornerNamesACase, label, cornerName string,
	probe cornerNamesAPathProbe) {
	t.Helper()

	const radius = 20.0

	if probe.interior != 0 {
		t.Errorf("%s %s corner %s: bevel interior=%d, want 0", tc.prop, label, cornerName, probe.interior)
	}

	if !cornerShapeClose(probe.chamferDX, radius) || !cornerShapeClose(probe.chamferDY, radius) {
		t.Errorf("%s %s corner %s: bevel chamfer (%g,%g), want (%g,%g)", tc.prop, label, cornerName,
			probe.chamferDX, probe.chamferDY, radius, radius)
	}

	if probe.curveSegs != 0 {
		t.Errorf("%s %s corner %s: bevel corner has %d curve segments, want 0", tc.prop, label, cornerName,
			probe.curveSegs)
	}
}

// cornerNamesACheckUnnamedCorner pins unnamed corners against
// the round control.
func cornerNamesACheckUnnamedCorner(t *testing.T, tc cornerNamesACase, label string, corner int, cornerName string,
	probe, controlProbe cornerNamesAPathProbe) {
	t.Helper()

	if probe.kind != cornerNamesARound {
		t.Errorf("%s %s corner %s: unnamed kind=%s, want round control (segs=%v)", tc.prop, label, cornerName,
			probe.kind, probe.signatures)
	}

	if probe.scoopInterior != 0 {
		t.Errorf("%s %s corner %s: unnamed corner has %d scoop samples, want 0", tc.prop, label, cornerName,
			probe.scoopInterior)
	}

	anchors := cornerNamesAAnchors(corner)

	for _, anchor := range anchors {
		if !cornerNamesAHasPoint(probe.regionPoints, anchor.X, anchor.Y) {
			t.Errorf("%s %s corner %s: unnamed corner missing control anchor (%g,%g) in %v",
				tc.prop, label, cornerName, anchor.X, anchor.Y, probe.regionPoints)
		}
	}

	if probe.curveSegs > 0 {
		if !cornerNamesASignatureEqual(probe.signatures, controlProbe.signatures) {
			t.Errorf("%s %s corner %s: unnamed segments %v differ from control %v",
				tc.prop, label, cornerName, probe.signatures, controlProbe.signatures)
		}

		return
	}

	// A shaped box bakes every corner to sampled
	// straight segments, so an unnamed round corner
	// is 7 sampled arc points on the same radius-20
	// circle the control bezier draws, between the
	// same two anchors checked above.
	if probe.roundInterior != 7 {
		t.Errorf("%s %s corner %s: unnamed sampled round interior=%d, want 7 (segs=%v)",
			tc.prop, label, cornerName, probe.roundInterior, probe.signatures)
	}

	if probe.circleMaxErr > 0.05 {
		t.Errorf("%s %s corner %s: unnamed sampled round circle err=%g, want <=0.05 (segs=%v)",
			tc.prop, label, cornerName, probe.circleMaxErr, probe.signatures)
	}
}

func cornerNamesACheckCorner(
	t *testing.T, tc cornerNamesACase, label string, corner int, cornerName string, affected bool,
	probe, controlProbe cornerNamesAPathProbe,
) {
	t.Helper()

	t.Logf("%s %s corner %s affected=%v: kind=%s interior=%d scoopInt=%d roundInt=%d maxSum=%g circleErr=%g curves"+
		"=%d chamfer=(%g,%g)",
		tc.prop, label, cornerName, affected, probe.kind,
		probe.interior, probe.scoopInterior, probe.roundInterior, probe.maxSum, probe.circleMaxErr,
		probe.curveSegs, probe.chamferDX, probe.chamferDY)

	if affected && probe.kind != tc.kind {
		t.Errorf("%s %s corner %s: kind=%s, want %s (segs=%v)", tc.prop, label, cornerName, probe.kind,
			tc.kind, probe.signatures)
	}

	if affected && tc.kind == cornerNamesAScoop {
		cornerNamesACheckAffectedScoop(t, tc, label, cornerName, probe)
	}

	if affected && tc.kind == cornerNamesABevel {
		cornerNamesACheckAffectedBevel(t, tc, label, cornerName, probe)
	}

	if affected {
		return
	}

	cornerNamesACheckUnnamedCorner(t, tc, label, corner, cornerName, probe, controlProbe)
}

// cornerNamesACheckCase runs one corner-names case as a subtest.
func cornerNamesACheckCase(
	t *testing.T, tc cornerNamesACase, controlFillPath, controlStrokePath cornerRawPath,
	controlFill pdf.FillRect, controlFillProbes, controlStrokeProbes [4]cornerNamesAPathProbe,
	rulesFor func(decl string) string, boxW, boxH float64, cornerName [4]string,
) {
	t.Helper()

	t.Run(strings.ReplaceAll(tc.prop, "-", "_"), func(t *testing.T) {
		t.Parallel()

		affected := map[int]bool{}

		for _, corner := range tc.corners {
			affected[corner] = true
		}

		fillPath, strokePath, ops := cornerShapeRawPaths(t, rulesFor(tc.decl))
		fill := cornerRedFill(t, ops)

		if !cornerShapeClose(fill.W, boxW) || !cornerShapeClose(fill.H, boxH) {
			t.Fatalf("%s: fill box %gx%g, want %gx%g", tc.prop, fill.W, fill.H, boxW, boxH)
		}

		for label, pair := range map[string][2]cornerRawPath{
			"fill":   {fillPath, controlFillPath},
			"stroke": {strokePath, controlStrokePath},
		} {
			probes := cornerNamesAProbes(pair[0], fill)

			var controlProbes [4]cornerNamesAPathProbe

			if label == "fill" {
				controlProbes = controlFillProbes
			} else {
				controlProbes = controlStrokeProbes
			}

			for corner := range 4 {
				cornerNamesACheckCorner(t, tc, label, corner, cornerName[corner], affected[corner], probes[corner],
					controlProbes[corner])
			}
		}

		cornerNamesACheckBadCase(t, tc, controlFillPath, controlStrokePath, controlFill, rulesFor, boxW, boxH)
	})
}

// cornerNamesACheckBadCase pins the bogus value keeping the
// round control point for point.
// cornerNamesACheckBadCurves pins bogus curve flags matching
// the control path segment for segment.
func cornerNamesACheckBadCurves(t *testing.T, tc cornerNamesACase, label string, badPath, controlPath cornerRawPath) {
	t.Helper()

	for idx := range badPath.curve {
		if idx >= len(controlPath.curve) || badPath.curve[idx] != controlPath.curve[idx] {
			t.Errorf("%s bogus %s segment %d curve=%v, want control %v",
				tc.prop, label, idx, badPath.curve[idx], controlPath.curve)
		}
	}
}

func cornerNamesACheckBadCase(
	t *testing.T, tc cornerNamesACase, controlFillPath, controlStrokePath cornerRawPath,
	controlFill pdf.FillRect, rulesFor func(decl string) string, boxW, boxH float64,
) {
	t.Helper()

	// Malformed value: bogus keeps the round control point for point.
	badDecl := tc.prop + ":bogus;"
	badFillPath, badStrokePath, badOps := cornerShapeRawPaths(t, rulesFor(badDecl))
	badFill := cornerRedFill(t, badOps)

	if !cornerShapeClose(badFill.W, boxW) || !cornerShapeClose(badFill.H, boxH) {
		t.Fatalf("%s bogus: fill box %gx%g, want %gx%g", tc.prop, badFill.W, badFill.H, boxW, boxH)
	}

	for label, pair := range map[string]struct {
		badPath, controlPath cornerRawPath
	}{
		"fill":   {badFillPath, controlFillPath},
		"stroke": {badStrokePath, controlStrokePath},
	} {
		badPoints := cornerRelPoints(pair.badPath, badFill)
		controlPoints := cornerRelPoints(pair.controlPath, controlFill)

		if len(badPoints) != len(controlPoints) {
			t.Errorf("%s bogus %s: %d points, want round control %d (bad=%v control=%v)",
				tc.prop, label, len(badPoints), len(controlPoints), badPoints, controlPoints)

			continue
		}

		for idx := range badPoints {
			if !cornerShapeClose(badPoints[idx].X, controlPoints[idx].X) ||
				!cornerShapeClose(badPoints[idx].Y, controlPoints[idx].Y) {
				t.Errorf("%s bogus %s point %d = (%g,%g), want control (%g,%g)",
					tc.prop, label, idx, badPoints[idx].X, badPoints[idx].Y, controlPoints[idx].X, controlPoints[idx].Y)
			}
		}

		cornerNamesACheckBadCurves(t, tc, label, pair.badPath, pair.controlPath)
	}
}

// cornerNamesACases returns the 17-row corner-names table.
func cornerNamesACases() []cornerNamesACase {
	return []cornerNamesACase{
		{"corner", "corner:20pt bevel;", cornerNamesABevel, []int{cornerNamesATL, cornerNamesATR, cornerNamesABR,
			cornerNamesABL}},
		{"corner-block-end", "corner-block-end:20pt bevel;", cornerNamesABevel, []int{cornerNamesABL, cornerNamesABR}},
		{"corner-block-end-shape", "corner-block-end-shape:scoop;", cornerNamesAScoop, []int{cornerNamesABL, cornerNamesABR}},
		{"corner-block-start", "corner-block-start:20pt bevel;", cornerNamesABevel, []int{cornerNamesATL, cornerNamesATR}},
		{"corner-block-start-shape", "corner-block-start-shape:scoop;", cornerNamesAScoop, []int{cornerNamesATL,
			cornerNamesATR}},
		{"corner-bottom", "corner-bottom:20pt bevel;", cornerNamesABevel, []int{cornerNamesABL, cornerNamesABR}},
		{"corner-bottom-left", "corner-bottom-left:20pt bevel;", cornerNamesABevel, []int{cornerNamesABL}},
		{"corner-bottom-left-shape", "corner-bottom-left-shape:scoop;", cornerNamesAScoop, []int{cornerNamesABL}},
		{"corner-bottom-right", "corner-bottom-right:20pt bevel;", cornerNamesABevel, []int{cornerNamesABR}},
		{"corner-bottom-right-shape", "corner-bottom-right-shape:scoop;", cornerNamesAScoop, []int{cornerNamesABR}},
		{"corner-bottom-shape", "corner-bottom-shape:scoop;", cornerNamesAScoop, []int{cornerNamesABL, cornerNamesABR}},
		{"corner-end-end", "corner-end-end:20pt bevel;", cornerNamesABevel, []int{cornerNamesABR}},
		{"corner-end-end-shape", "corner-end-end-shape:scoop;", cornerNamesAScoop, []int{cornerNamesABR}},
		{"corner-end-start", "corner-end-start:20pt bevel;", cornerNamesABevel, []int{cornerNamesABL}},
		{"corner-end-start-shape", "corner-end-start-shape:scoop;", cornerNamesAScoop, []int{cornerNamesABL}},
		{"corner-inline-end", "corner-inline-end:20pt bevel;", cornerNamesABevel, []int{cornerNamesATR, cornerNamesABR}},
		{"corner-inline-end-shape", "corner-inline-end-shape:scoop;", cornerNamesAScoop, []int{cornerNamesATR,
			cornerNamesABR}}}
}

func TestPrintCornerNamesA(t *testing.T) {
	t.Parallel()

	const (
		boxW = 124.0
		boxH = 64.0
	)

	rulesFor := func(decl string) string {
		return "div{width:120pt;height:60pt;background:red;border:2pt solid blue;border-radius:20pt;" + decl + "}"
	}

	controlFillPath, controlStrokePath, controlOps := cornerShapeRawPaths(t, rulesFor(""))
	controlFill := cornerRedFill(t, controlOps)

	if !cornerShapeClose(controlFill.W, boxW) || !cornerShapeClose(controlFill.H, boxH) {
		t.Fatalf("control fill box %gx%g, want %gx%g", controlFill.W, controlFill.H, boxW, boxH)
	}

	controlFillProbes := cornerNamesAProbes(controlFillPath, controlFill)
	controlStrokeProbes := cornerNamesAProbes(controlStrokePath, controlFill)

	for corner, probe := range controlFillProbes {
		t.Logf("control fill corner %d: kind=%s interior=%d scoopInt=%d roundInt=%d maxSum=%g curves=%d chamfer=(%g,%g)",
			corner, probe.kind, probe.interior, probe.scoopInterior, probe.roundInterior,
			probe.maxSum, probe.curveSegs, probe.chamferDX, probe.chamferDY)
	}

	for corner, probe := range controlStrokeProbes {
		if probe.kind != cornerNamesARound {
			t.Fatalf("control stroke corner %d kind=%s, want round (segs=%v)", corner, probe.kind, probe.signatures)
		}
	}

	cases := cornerNamesACases()

	if len(cases) != 17 {
		t.Fatalf("corner names A table has %d rows, want 17", len(cases))
	}

	cornerName := [4]string{"TL", "TR", "BR", "BL"}

	for _, tc := range cases {
		cornerNamesACheckCase(t, tc, controlFillPath, controlStrokePath, controlFill, controlFillProbes,
			controlStrokeProbes, rulesFor, boxW, boxH, cornerName)
	}
}
