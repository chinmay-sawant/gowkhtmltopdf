package pdfpaint

import (
	"math/rand"
	"reflect"
	"testing"
)

// refOpOwnedBy is the original closure-based opOwnedBy, kept as the reference
// that the allocation-free version must match.
func refOpOwnedBy(oper *Op, boxNode *box, phase opOwnerPhase) bool {
	if oper == nil || boxNode == nil {
		return false
	}

	if oper.Kind == OpGridRun {
		owned := false

		oper.forEachLine(func(line Op) {
			if !owned && refOpOwnedBy(&line, boxNode, phase) {
				owned = true
			}
		})

		return owned
	}

	return opLineOwnedBy(oper, boxNode, phase)
}

// TestOpOwnedByGridRunMatchesReference drives grid runs whose segments sit on
// and off the box edges and checks the loop agrees with the closure walk for
// every phase, including cases that are owned and cases that are not.
func TestOpOwnedByGridRunMatchesReference(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewSource(7)) //nolint:gosec // deterministic test data
	boxNode := &box{x: 10, y: 20, w: 200, height: 100}

	edges := []float64{10, 210, 20, 120, 55, 300}
	insets := []uint8{0, 1, 2}

	var owned, notOwned int

	for range 4000 {
		segs := make([]GridSeg, 1+rng.Intn(6))
		for idx := range segs {
			seg := GridSeg{
				X: edges[rng.Intn(len(edges))], Y: edges[rng.Intn(len(edges))],
				Width: 1, LineInset: insets[rng.Intn(len(insets))],
			}

			if rng.Intn(2) == 0 {
				seg.H = float64(rng.Intn(110))
			} else {
				seg.W = float64(rng.Intn(210))
			}

			segs[idx] = seg
		}

		grid := &Op{Kind: OpGridRun, Grid: &GridRun{Segs: segs}}

		for _, phase := range []opOwnerPhase{opOwnerChrome, opOwnerClip, opOwnerSeal} {
			want := refOpOwnedBy(grid, boxNode, phase)
			if got := opOwnedBy(grid, boxNode, phase); got != want {
				t.Fatalf("phase %d segs %+v: got %v, want %v", phase, segs, got, want)
			}

			if want {
				owned++
			} else {
				notOwned++
			}
		}
	}

	if owned == 0 || notOwned == 0 {
		t.Fatalf("test covered only one outcome (owned=%d notOwned=%d)", owned, notOwned)
	}
}

func TestChromeOwnerIndexBounds(t *testing.T) {
	t.Parallel()

	boxNode := &box{}
	owners := chromeOwnerIndex{nil, boxNode}

	for _, tc := range []struct {
		idx  int
		want *box
	}{{-1, nil}, {0, nil}, {1, boxNode}, {2, nil}, {1 << 20, nil}} {
		if got := owners.of(tc.idx); got != tc.want {
			t.Errorf("of(%d) = %p, want %p", tc.idx, got, tc.want)
		}
	}
}

// TestSortPaintIndicesWithMatchesBuiltOrder pins that sorting many subsets
// with one prebuilt stacking order equals sorting each with its own.
func TestSortPaintIndicesWithMatchesBuiltOrder(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewSource(11)) //nolint:gosec // deterministic test data
	zValues := []int32{-2, -1, 0, 1, 2}
	ops := make([]Op, 400)

	for idx := range ops {
		ops[idx] = Op{Kind: OpFillRect, X: float64(idx), Y: float64(rng.Intn(50)), W: 5, H: 5}
		if rng.Intn(3) == 0 {
			ops[idx].ZIndexSet, ops[idx].ZIndex = true, zValues[rng.Intn(len(zValues))]
		}

		ops[idx].Positioned = rng.Intn(4) == 0
	}

	order := buildStackOrder(ops)

	for range 50 {
		subset := rng.Perm(len(ops))[:20+rng.Intn(100)]
		a := append([]int(nil), subset...)
		b := append([]int(nil), subset...)

		sortPaintIndices(ops, a)
		sortPaintIndicesWith(order, ops, b)

		if !reflect.DeepEqual(a, b) {
			t.Fatalf("orders differ for subset %v\n%v\n%v", subset, a, b)
		}
	}
}
