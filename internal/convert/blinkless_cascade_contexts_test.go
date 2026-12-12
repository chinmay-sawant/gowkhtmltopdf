package convert

import (
	"testing"
)

// Phase 97.1.1 (all: revert-layer exact rollback) and 97.4.13 (z-index
// nested stacking contexts). Each case differs from its control by one
// declaration and reads the answer back from the PDF, per the phase 96
// evidence rules: control versus changed output, malformed input keeps
// the earlier winner, and the exact command is recorded in the phase
// proof notes by the integrator.

// 97.1.1: all:revert-layer in layer b rolls each property back to the
// winning declaration in the next lower layer (a), not to the inherited
// value and not to the deleted layer-b value. Retention lives in
// internal/layout/cascade_contexts.go (applyRevertLayerRollback).
// revertLayerCase is one revert-layer rollback row.
type revertLayerCase struct {
	name string
	css  string
	want [3]float64
}

// revertLayerCases returns the rollback table rows.
func revertLayerCases() []revertLayerCase {
	red := [3]float64{1, 0, 0}
	lime := [3]float64{0, 1, 0}
	blue := [3]float64{0, 0, 1}
	magenta := [3]float64{1, 0, 1}

	return []revertLayerCase{
		{
			"layer b rolls back to layer a lime",
			"body{color:#ff0000}@layer a{span{color:#00ff00}}@layer b{span{color:#0000ff;all:revert-layer}}",
			lime,
		},
		{
			"layer order statement with rules reversed still rolls back to a",
			"body{color:#ff0000}@layer a,b;@layer b{span{color:#0000ff;all:revert-layer}}@layer a{span{color:#00ff00}}",
			lime,
		},
		{
			"all:revert does not roll back to a layer, falls to inherited red",
			"body{color:#ff0000}@layer a{span{color:#00ff00}}@layer b{span{color:#0000ff;all:revert}}",
			red,
		},
		{
			"all:inherit copies the parent red, not the lower layer",
			"body{color:#ff0000}@layer a{span{color:#00ff00}}@layer b{span{color:#0000ff;all:inherit}}",
			red,
		},
		{
			"unlayered revert-layer with no lower layer falls back to inherited red",
			"body{color:#ff0000}span{color:#0000ff;all:revert-layer}",
			red,
		},
		{
			"later stronger color beats the revert-layer rollback",
			"body{color:#ff0000}@layer a{span{color:#00ff00}}@layer b{span{color:#0000ff;all:revert-layer;color:#ff00ff}}",
			magenta,
		},
		{
			"malformed revert-layer keeps the earlier blue",
			"body{color:#ff0000}@layer a{span{color:#00ff00}}@layer b{span{color:#0000ff;all:revert-layer extra}}",
			blue,
		},
		{
			"control without the reset keeps the layer b blue",
			"body{color:#ff0000}@layer a{span{color:#00ff00}}@layer b{span{color:#0000ff}}",
			blue,
		},
	}
}

func TestPrintRevertLayerExactRollback(t *testing.T) {
	t.Parallel()

	const body = "<span>inkrl</span>"

	cases := revertLayerCases()

	for _, testCase := range cases {
		ops := printBoxOps(t, testCase.css, body, true)
		got := miscTailText(t, ops, "inkrl")

		if got.Color != testCase.want {
			t.Errorf("%s: text color = %v, want %v (texts %v)", testCase.name, got.Color, testCase.want, ops.Texts)
		}
	}
}

// The same rollback carries font-size, not only color: layer b 30pt
// rolls back to layer a 9pt, where the inherit fallback would be the
// body 40pt and no rollback would keep 30pt.
func TestPrintRevertLayerFontSize(t *testing.T) {
	t.Parallel()

	ops := printBoxOps(t,
		"body{font-size:40pt}@layer a{span{font-size:9pt}}@layer b{span{font-size:30pt;all:revert-layer}}",
		"<span>inkfs</span>", true)

	got := miscTailText(t, ops, "inkfs")

	if !tableNear(got.Size, 9) {
		t.Fatalf("revert-layer font size = %+v, want 9pt (layer a), not 30pt (layer b) or 40pt (inherited)", got)
	}
}

// 97.4.13: children of a stacking context sort as a unit under the
// context root's z-index. A(z-index:1) holding A1(z-index:999) beside
// B(z-index:2) must paint A, A1, B. The flat control puts the same
// z-index:999 box at top level, where it must paint last: A, B, X. The
// pair discriminates nested-context ordering from the old flat sort.
func TestPrintNestedStackingContexts(t *testing.T) {
	t.Parallel()

	red := [3]float64{1, 0, 0}
	lime := [3]float64{0, 1, 0}
	blue := [3]float64{0, 0, 1}
	yellow := [3]float64{1, 1, 0}

	container := ".c{position:relative;width:300pt;height:150pt}"
	aRule := ".a{position:absolute;left:10pt;top:10pt;width:150pt;height:100pt;background:#ff0000;z-index:1}"
	bRule := ".b{position:absolute;left:100pt;top:60pt;width:150pt;height:80pt;background:#0000ff;z-index:2}"

	t.Run("nested A1 z999 paints before sibling B z2", func(t *testing.T) {
		t.Parallel()

		ops := printBoxOps(t,
			container+aRule+".a1{position:absolute;left:10pt;top:10pt;width:80pt;height:50pt;background:#00ff00;z-index:999}"+
				bRule,
			`<div class="c"><div class="a">Aone<div class="a1">A1one</div></div><div class="b">Bone</div></div>`, true)

		redIdx := miscTailFillIndex(t, ops, red)
		limeIdx := miscTailFillIndex(t, ops, lime)
		blueIdx := miscTailFillIndex(t, ops, blue)

		if !(redIdx < limeIdx && limeIdx < blueIdx) {
			t.Fatalf("fill paint order A=%d A1=%d B=%d, want A < A1 < B; fills %v",
				redIdx, limeIdx, blueIdx, ops.Fills)
		}

		aText := miscTailTextIndex(t, ops, "Aone")
		a1Text := miscTailTextIndex(t, ops, "A1one")
		bText := miscTailTextIndex(t, ops, "Bone")

		if !(a1Text < bText) {
			t.Fatalf("text paint order A=%d A1=%d B=%d, want A1 before B; texts %v",
				aText, a1Text, bText, ops.Texts)
		}
	})

	nestedStackingCheckFlatAndInner(t, container, aRule, bRule, red, lime, blue, yellow)
}

// nestedStackingCheckFlatAndInner pins the top-level z999 box
// painting last and inner z-index ordering within its context.
func nestedStackingCheckFlatAndInner(
	t *testing.T, container, aRule, bRule string, red, lime, blue, yellow [3]float64,
) {
	t.Helper()

	t.Run("top-level X z999 paints after B z2", func(t *testing.T) {
		t.Parallel()

		ops := printBoxOps(t,
			container+aRule+bRule+".x{position:absolute;left:10pt;top:10pt;width:80pt;height:50pt;background:#00ff00;z-index"+
				":999}",
			`<div class="c"><div class="a">Aone</div><div class="b">Bone</div><div class="x">Xone</div></div>`, true)

		redIdx := miscTailFillIndex(t, ops, red)
		limeIdx := miscTailFillIndex(t, ops, lime)
		blueIdx := miscTailFillIndex(t, ops, blue)

		if !(redIdx < blueIdx && blueIdx < limeIdx) {
			t.Fatalf("fill paint order A=%d B=%d X=%d, want A < B < X; fills %v",
				redIdx, blueIdx, limeIdx, ops.Fills)
		}
	})

	t.Run("inner z-index orders only within the context", func(t *testing.T) {
		t.Parallel()

		ops := printBoxOps(t,
			container+aRule+
				".a1{position:absolute;left:10pt;top:10pt;width:80pt;height:50pt;background:#00ff00;z-index:999}"+
				".a2{position:absolute;left:20pt;top:60pt;width:80pt;height:30pt;background:#ffff00;z-index:-1}"+bRule,
			`<div class="c"><div class="a">Aone<div class="a1">A1one</div><div class="a2">A2one</div></div><div class="b">Bo`+
				`ne</div></div>`, true)

		yellowIdx := miscTailFillIndex(t, ops, yellow)
		limeIdx := miscTailFillIndex(t, ops, lime)
		blueIdx := miscTailFillIndex(t, ops, blue)

		if !(yellowIdx < limeIdx && limeIdx < blueIdx) {
			t.Fatalf("fill paint order A2=%d A1=%d B=%d, want A2 < A1 < B (whole A unit before B); fills %v",
				yellowIdx, limeIdx, blueIdx, ops.Fills)
		}
	})
}
