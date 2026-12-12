package layout

import (
	"math"
	"testing"
)

// TestFlatten3DAtMatchesDirectProjectionNearReference guards the preserve-3d
// card drift: the 2D affine is a three-point fit of a perspective divide, so
// fitting at the page origin misplaced boxes far from it. Fitted at the box
// origin, the affine must land that point exactly where the 3D projection
// does.
func TestFlatten3DAtMatchesDirectProjectionNearReference(t *testing.T) {
	const (
		refX, refY = 394.7, 421.1
		dist       = 262.5
	)

	chain := translation3DMat(refX, refY, 0).
		mul(rotateX3D(16)).
		mul(translation3DMat(-refX, -refY, 0)).
		mul(translation3DMat(0, 0, 8))

	fit, _ := chain.flatten3DAt(refX, refY, refX, refY, dist)
	atOrigin, _ := chain.flatten3D(refX, refY, dist)

	// A point near the box: the direct projection is the reference answer.
	const px, py = 380.0, 425.0

	tx, ty, tz := chain.apply3D(px, py, 0)
	scale := dist / (dist - tz)
	wantX, wantY := refX+(tx-refX)*scale, refY+(ty-refY)*scale

	gotX := fit.A*px + fit.C*py + fit.E
	gotY := fit.B*px + fit.D*py + fit.F
	farX := atOrigin.A*px + atOrigin.C*py + atOrigin.E
	farY := atOrigin.B*px + atOrigin.D*py + atOrigin.F

	if math.Abs(gotX-wantX) > 0.5 || math.Abs(gotY-wantY) > 0.5 {
		t.Fatalf("fit at box origin: got (%.2f,%.2f), want (%.2f,%.2f)", gotX, gotY, wantX, wantY)
	}

	if math.Abs(farX-wantX) < 2 && math.Abs(farY-wantY) < 2 {
		t.Fatalf("page-origin fit should drift here (got %.2f,%.2f, want %.2f,%.2f); the test no longer guards anything", farX, farY, wantX, wantY)
	}
}
