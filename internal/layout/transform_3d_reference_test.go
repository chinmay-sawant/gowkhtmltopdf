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
	t.Parallel()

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
		t.Fatalf("page-origin fit should drift here (got %.2f,%.2f, want %.2f,%.2f); "+
			"the test no longer guards anything", farX, farY, wantX, wantY)
	}
}

// cardWidthUnderStage lays out a perspective stage, a rotated wrapper with the
// given transform-style and a card lifted by translateZ, and returns the
// painted width of the card's xformed fill.
func cardWidthUnderStage(t *testing.T, style string) float64 {
	t.Helper()

	css := sheet(t, `
body { margin: 0 }
.stage { width: 200pt; height: 80pt; perspective: 195pt }
.wrap { width: 150pt; height: 40pt; transform: rotateX(10deg); transform-style: `+style+` }
.card { width: 75pt; height: 20pt; background: #cc0000; transform: translateZ(45pt) }
`)
	res := layoutHTML(t,
		`<html><body><div class="stage"><div class="wrap"><div class="card"></div></div></div></body></html>`, css)

	for _, op := range res.Ops {
		if op.Kind != OpFillRect || op.R < 0.7 || op.G > 0.2 || !op.XformSet {
			continue
		}

		mat := op.Xform

		return op.W * mat.A
	}

	t.Fatal("card fill with a transform not found")

	return 0
}

// TestPerspectiveStopsAtFlatParent pins the CSS rule that perspective reaches
// a grandchild only through a preserve-3d chain. A flat wrapper keeps the
// card at its natural width; preserve-3d lets translateZ enlarge it.
func TestPerspectiveStopsAtFlatParent(t *testing.T) {
	t.Parallel()

	flat := cardWidthUnderStage(t, "flat")
	preserved := cardWidthUnderStage(t, "preserve-3d")

	if flat < 74 || flat > 76 {
		t.Fatalf("flat wrapper: card width %.2f, want about 75", flat)
	}

	if preserved < flat*1.2 {
		t.Fatalf("preserve-3d wrapper: card width %.2f, want at least 1.2x the flat %.2f", preserved, flat)
	}
}
