package convert

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 102.3 corner shapes (rows 102.3.1-102.3.34). Upstream Blinkless at
// 12057074894d implements the full store and paint in
// internal/layout/style_corner_shape*.go and corner_shape_paint.go. The
// local tree has no CornerShape style fields and no paint consumer yet
// (layout_chrome.go prependChrome and paint.go roundedRectPathCorners emit
// rounded rectangles only), so these tests pin the local helper layer in
// internal/layout/corner_shape.go: keyword parsing, the cascade validator
// for all 34 names, expansion, logical mapping, the apply dispatch with a
// recording setter, and outline geometry at unequal radii. The PDF control
// test pins only invariants that stay true after the paint hook lands
// (one page, same fill box); the scoop and bevel stroke itself is open
// until the integrator wires the store, cascade, apply, and paint hooks.

func cornerShapeClose(got, want float64) bool { return math.Abs(got-want) <= 0.01 }

func cornerShapeKEqual(got, want float64) bool {
	if math.IsInf(want, 1) {
		return math.IsInf(got, 1)
	}

	if math.IsInf(want, -1) {
		return math.IsInf(got, -1)
	}

	return cornerShapeClose(got, want)
}

// 102.3.24 corner-shape keyword map: round 1, squircle 2, square +Inf,
// bevel 0, scoop -1, notch -Inf, superellipse() numeric and infinite forms.
func TestPrintCornerShapeKeywords(t *testing.T) {
	t.Parallel()

	cases := []struct {
		value   string
		wantK   float64
		keyword string
		ok      bool
	}{
		{"round", 1, "round", true},
		{"ROUND", 1, "round", true},
		{" squircle ", 2, "squircle", true},
		{"square", math.Inf(1), "square", true},
		{"bevel", 0, "bevel", true},
		{"scoop", -1, "scoop", true},
		{"notch", math.Inf(-1), "notch", true},
		{"superellipse(3)", 3, "superellipse(3)", true},
		{"superellipse(-2.5)", -2.5, "superellipse(-2.5)", true},
		{"superellipse(0)", 0, "superellipse(0)", true},
		{"SuperEllipse( 2 )", 2, "SuperEllipse( 2 )", true},
		{"superellipse(infinity)", math.Inf(1), "superellipse(infinity)", true},
		{"superellipse(+infinity)", math.Inf(1), "superellipse(+infinity)", true},
		{"superellipse(-infinity)", math.Inf(-1), "superellipse(-infinity)", true},
		{"superellipse(INFINITY)", math.Inf(1), "superellipse(INFINITY)", true},
		{"", 0, "", false},
		{"roundish", 0, "", false},
		{"10pt", 0, "", false},
		{"bevel scoop", 0, "", false},
		{"superellipse()", 0, "", false},
		{"superellipse(abc)", 0, "", false},
		{"superellipse(NaN)", 0, "", false},
		{"superellipse(inf)", 0, "", false},
		{"superellipse(1,2)", 0, "", false},
		{"superellipse(1", 0, "", false},
	}

	for _, tc := range cases {
		kValue, keyword, ok := layout.ParseCornerShapeValue(tc.value)
		if ok != tc.ok {
			t.Errorf("ParseCornerShapeValue(%q) ok=%v, want %v", tc.value, ok, tc.ok)

			continue
		}

		if !ok {
			continue
		}

		if !cornerShapeKEqual(kValue, tc.wantK) || keyword != tc.keyword {
			t.Errorf("ParseCornerShapeValue(%q) = (%g, %q), want (%g, %q)",
				tc.value, kValue, keyword, tc.wantK, tc.keyword)
		}
	}
}

// All 34 names (102.3.1-102.3.34): one valid value and malformed values per
// name. The validator is the cascade gate the integrator wires into
// validCascadeValue; false means the declaration cannot win, so a malformed
// later value preserves the earlier valid winner.
func TestPrintCornerShapeValidatorsAll34(t *testing.T) {
	t.Parallel()

	cases := []struct {
		prop string
		good string
		bad  []string
	}{
		// Single-corner shape longhands (102.3.8, .10, .13, .15, .31, .33 and logical kin).
		{"corner-bottom-left-shape", "bevel", []string{"bevel bogus", "12pt", "bogus", ""}},
		{"corner-bottom-right-shape", "scoop", []string{"scoop notch", "-12pt"}},
		{"corner-end-end-shape", "notch", []string{"notch square squircle"}},
		{"corner-end-start-shape", "square", []string{"square bevel"}},
		{"corner-start-end-shape", "squircle", []string{"squircle round"}},
		{"corner-start-start-shape", "superellipse(2)", []string{"superellipse()", "superellipse(NaN)"}},
		{"corner-top-left-shape", "superellipse(infinity)", []string{"superellipse(inf)"}},
		{"corner-top-right-shape", "round", []string{"roundish"}},
		// Pair shape longhands.
		{"corner-block-end-shape", "bevel scoop", []string{"bevel scoop notch", "bogus", "bevel 12pt"}},
		{"corner-block-start-shape", "scoop", []string{"scoop bevel notch squircle"}},
		{"corner-bottom-shape", "notch bevel", []string{"notch bevel square"}},
		{"corner-inline-end-shape", "square squircle", []string{"square squircle round"}},
		{"corner-inline-start-shape", "round scoop", []string{"round scoop bevel"}},
		{"corner-left-shape", "bevel", []string{"bevel scoop notch"}},
		{"corner-right-shape", "scoop bevel", []string{"scoop bevel notch"}},
		{"corner-top-shape", "bevel scoop", []string{"bevel scoop notch"}},
		// corner-shape shorthand (102.3.24).
		{"corner-shape", "bevel scoop notch squircle", []string{"bevel scoop notch squircle round", "bevel bogus", "12pt", ""}},
		// Side shorthands: radius piece, shape piece, or both.
		{"corner-block-end", "12pt bevel scoop", []string{"12pt bevel scoop notch", "-12pt bevel", "bogus"}},
		{"corner-block-start", "bevel", []string{"bevel scoop notch"}},
		{"corner-bottom", "10pt scoop bevel", []string{"10pt scoop bevel notch"}},
		{"corner-inline-end", "scoop bevel", []string{"scoop bevel notch"}},
		{"corner-inline-start", "8pt notch", []string{"8pt notch bevel square"}},
		{"corner-left", "12pt bevel", []string{"12pt bevel scoop notch"}},
		{"corner-right", "bevel scoop", []string{"bevel scoop notch"}},
		{"corner-top", "16pt / 8pt scoop", []string{"16pt scoop bevel notch", "16pt / bogus"}},
		// Single-corner shorthands.
		{"corner-bottom-left", "12pt bevel", []string{"12pt bevel scoop", "-12pt bevel", "bogus"}},
		{"corner-bottom-right", "scoop", []string{"scoop bevel", "12pt 14pt 16pt"}},
		{"corner-end-end", "14pt notch", []string{"14pt notch square"}},
		{"corner-end-start", "bevel", []string{"bevel scoop"}},
		{"corner-start-end", "10pt squircle", []string{"10pt squircle bevel"}},
		{"corner-start-start", "square", []string{"square scoop"}},
		{"corner-top-left", "24pt bevel", []string{"24pt bevel scoop", "bogus junk"}},
		{"corner-top-right", "20pt / 10pt scoop", []string{"20pt scoop bevel"}},
		// Top-level shorthand (102.3.1).
		{"corner", "24pt bevel scoop", []string{"bevel scoop notch squircle round", "-24pt bevel", "bogus", ""}},
	}

	if len(cases) != 34 {
		t.Fatalf("validator table has %d rows, want 34", len(cases))
	}

	for _, tc := range cases {
		if !layout.ValidCornerShapeCascadeValue(tc.prop, tc.good) {
			t.Errorf("%s: valid value %q rejected", tc.prop, tc.good)
		}

		for _, bad := range tc.bad {
			if layout.ValidCornerShapeCascadeValue(tc.prop, bad) {
				t.Errorf("%s: malformed value %q accepted, want rejected so the earlier winner stands", tc.prop, bad)
			}
		}
	}

	// var() and CSS-wide keywords pass the gate, matching the border gate.
	for _, value := range []string{"var(--shape)", "initial", "inherit"} {
		if !layout.ValidCornerShapeCascadeValue("corner-top-left-shape", value) {
			t.Errorf("corner-top-left-shape: %q should pass the gate", value)
		}
	}

	// Unknown properties pass through untouched.
	if !layout.ValidCornerShapeCascadeValue("not-a-corner-prop", "bogus") {
		t.Error("unknown property should pass the corner-shape gate")
	}

	// Unspaced slash radii stay valid, matching border-radius tokenization.
	for _, tc := range []struct{ prop, value string }{
		{"corner-top", "16pt/8pt scoop"},
		{"corner-top-right", "20pt/10pt scoop"},
		{"corner", "24pt/12pt bevel"},
	} {
		if !layout.ValidCornerShapeCascadeValue(tc.prop, tc.value) {
			t.Errorf("%s: unspaced slash value %q rejected", tc.prop, tc.value)
		}
	}
}

// corner-shape expansion (1-4 values, border-radius copy rules) and pair
// expansion (1-2 values).
func TestPrintCornerShapeExpansionAndPairs(t *testing.T) {
	t.Parallel()

	sides := []struct {
		value string
		want  [4]float64
	}{
		{"bevel", [4]float64{0, 0, 0, 0}},
		{"scoop bevel", [4]float64{-1, 0, -1, 0}},
		{"scoop bevel notch", [4]float64{-1, 0, math.Inf(-1), 0}},
		{"scoop bevel notch squircle", [4]float64{-1, 0, math.Inf(-1), 2}},
		{"superellipse(3)", [4]float64{3, 3, 3, 3}},
	}

	for _, tc := range sides {
		ks, _, ok := layout.ExpandCornerShapeValue(tc.value)
		if !ok {
			t.Errorf("ExpandCornerShapeValue(%q) rejected", tc.value)

			continue
		}

		for idx := range tc.want {
			if !cornerShapeKEqual(ks[idx], tc.want[idx]) {
				t.Errorf("ExpandCornerShapeValue(%q)[%d] = %g, want %g (TL TR BR BL order)",
					tc.value, idx, ks[idx], tc.want[idx])
			}
		}
	}

	for _, value := range []string{"", "bevel scoop notch squircle round", "bevel bogus", "12pt"} {
		if _, _, ok := layout.ExpandCornerShapeValue(value); ok {
			t.Errorf("ExpandCornerShapeValue(%q) accepted, want rejected", value)
		}
	}

	firstK, secondK, _, _, ok := layout.ParseCornerShapePair("scoop")
	if !ok || !cornerShapeKEqual(firstK, -1) || !cornerShapeKEqual(secondK, -1) {
		t.Errorf("ParseCornerShapePair(scoop) = (%g, %g, ok=%v), want both -1", firstK, secondK, ok)
	}

	firstK, secondK, _, _, ok = layout.ParseCornerShapePair("bevel notch")
	if !ok || !cornerShapeKEqual(firstK, 0) || !cornerShapeKEqual(secondK, math.Inf(-1)) {
		t.Errorf("ParseCornerShapePair(bevel notch) = (%g, %g, ok=%v), want (0, -Inf)", firstK, secondK, ok)
	}

	if _, _, _, _, ok = layout.ParseCornerShapePair("bevel scoop notch"); ok {
		t.Error("ParseCornerShapePair with three values accepted, want rejected")
	}
}

// Logical-to-physical mapping through the local writing-mode and direction
// map, against horizontal controls. Corner indices: TL 0, TR 1, BR 2, BL 3.
func TestPrintCornerShapeLogicalMapping(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		style      layout.ResolvedStyle
		startStart int
		startEnd   int
		endStart   int
		endEnd     int
	}{
		{"horizontal ltr", layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}, 0, 1, 3, 2},
		{"horizontal rtl", layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "rtl"}, 1, 0, 2, 3},
		{"vertical-rl ltr", layout.ResolvedStyle{WritingMode: "vertical-rl", Direction: "ltr"}, 1, 2, 0, 3},
		{"vertical-lr rtl", layout.ResolvedStyle{WritingMode: "vertical-lr", Direction: "rtl"}, 3, 0, 2, 1},
	}

	for _, tc := range cases {
		want := map[string]int{
			"start-start": tc.startStart,
			"start-end":   tc.startEnd,
			"end-start":   tc.endStart,
			"end-end":     tc.endEnd,
		}

		for logical, wantIdx := range want {
			got, ok := layout.CornerShapeLogicalIndex(&tc.style, logical)
			if !ok || got != wantIdx {
				t.Errorf("%s: CornerShapeLogicalIndex(%s) = (%d, %v), want %d", tc.name, logical, got, ok, wantIdx)
			}
		}
	}

	// Pair and side order per property name.
	pairs := []struct {
		prop  string
		style layout.ResolvedStyle
		want0 int
		want1 int
	}{
		{"corner-bottom-shape", layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}, 3, 2},
		{"corner-left-shape", layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}, 0, 3},
		{"corner-right-shape", layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}, 1, 2},
		{"corner-block-end-shape", layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}, 3, 2},
		{"corner-block-start-shape", layout.ResolvedStyle{WritingMode: "vertical-rl", Direction: "ltr"}, 1, 2},
		{"corner-inline-end-shape", layout.ResolvedStyle{WritingMode: "vertical-rl", Direction: "ltr"}, 2, 3},
		{"corner-inline-start", layout.ResolvedStyle{WritingMode: "vertical-lr", Direction: "rtl"}, 3, 2},
	}

	for _, tc := range pairs {
		corners, count, ok := layout.CornerShapePropCorners(&tc.style, tc.prop)
		if !ok || count != 2 || corners[0] != tc.want0 || corners[1] != tc.want1 {
			t.Errorf("CornerShapePropCorners(%s) = (%v, %d, %v), want [%d %d]", tc.prop, corners, count, ok, tc.want0, tc.want1)
		}
	}

	if _, _, ok := layout.CornerShapePropCorners(&layout.ResolvedStyle{}, "corner-shape"); ok {
		t.Error("corner-shape should have no fixed corner pair")
	}

	if _, ok := layout.CornerShapeLogicalIndex(nil, "start-start"); !ok {
		t.Error("nil style should read as horizontal ltr (top-left)")
	}
}

// Apply dispatch with a recording setter: each property class stores the
// right corners, radius pieces land on the existing BorderRadius fields,
// and malformed values store nothing (earlier winner preserved).
func TestPrintCornerShapeApplyAndMalformedPreserves(t *testing.T) {
	t.Parallel()

	var gotK [4]float64

	var gotKeyword [4]string

	var calls [4]int

	setter := func(_ *layout.ResolvedStyle, corner int, kValue float64, keyword string) {
		gotK[corner], gotKeyword[corner], calls[corner] = kValue, keyword, calls[corner]+1
	}

	reset := func() {
		gotK = [4]float64{}
		gotKeyword = [4]string{}
		calls = [4]int{}
	}

	style := layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}

	if !layout.ApplyCornerShapeProps(&style, "corner-top-left-shape", "bevel", 16, setter) {
		t.Fatal("corner-top-left-shape: apply reported not owned")
	}

	if calls[0] != 1 || !cornerShapeKEqual(gotK[0], 0) || gotKeyword[0] != "bevel" {
		t.Errorf("corner-top-left-shape bevel: calls=%v k=%v kw=%v", calls, gotK, gotKeyword)
	}

	reset()

	layout.ApplyCornerShapeProps(&style, "corner-shape", "scoop bevel notch squircle", 16, setter)
	want := [4]float64{-1, 0, math.Inf(-1), 2}
	for idx := range want {
		if calls[idx] != 1 || !cornerShapeKEqual(gotK[idx], want[idx]) {
			t.Errorf("corner-shape four values: corner %d calls=%d k=%g, want k=%g", idx, calls[idx], gotK[idx], want[idx])
		}
	}

	// Shorthand radius piece applies through the existing radius setter.
	reset()
	style.BorderRadiusTopLeft = 7

	layout.ApplyCornerShapeProps(&style, "corner-top-left", "12pt bevel", 16, setter)
	if !cornerShapeClose(style.BorderRadiusTopLeft, 12) {
		t.Errorf("corner-top-left radius piece: BorderRadiusTopLeft=%g, want 12", style.BorderRadiusTopLeft)
	}

	if calls[0] != 1 || !cornerShapeKEqual(gotK[0], 0) {
		t.Errorf("corner-top-left shape piece: calls=%v k=%v, want bevel on corner 0", calls, gotK)
	}

	// Malformed shorthand preserves the earlier radius and stores no shape.
	reset()
	style.BorderRadiusTopLeft = 7
	layout.ApplyCornerShapeProps(&style, "corner-top-left", "bogus junk", 16, setter)

	if !cornerShapeClose(style.BorderRadiusTopLeft, 7) || calls != [4]int{} {
		t.Errorf("malformed corner-top-left overwrote earlier value: radius=%g calls=%v, want 7 and none",
			style.BorderRadiusTopLeft, calls)
	}

	// Nil setter: radius pieces still apply, shape pieces validate and drop.
	style.BorderRadiusBottomLeft, style.BorderRadiusBottomRight = 0, 0
	layout.ApplyCornerShapeProps(&style, "corner-bottom", "10pt scoop bevel", 16, nil)

	if !cornerShapeClose(style.BorderRadiusBottomLeft, 10) || !cornerShapeClose(style.BorderRadiusBottomRight, 10) {
		t.Errorf("corner-bottom radius piece with nil setter: BL=%g BR=%g, want 10 and 10",
			style.BorderRadiusBottomLeft, style.BorderRadiusBottomRight)
	}

	// Top shorthand resets the radius piece when only a shape is given.
	style2 := layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}
	layout.ApplyCornerShapeProps(&style2, "corner", "24pt bevel", 16, nil)
	if !cornerShapeClose(style2.BorderRadiusTopLeft, 24) || !cornerShapeClose(style2.BorderRadiusBottomRight, 24) {
		t.Fatalf("corner radius piece: TL=%g BR=%g, want 24 and 24", style2.BorderRadiusTopLeft, style2.BorderRadiusBottomRight)
	}

	layout.ApplyCornerShapeProps(&style2, "corner", "scoop", 16, nil)
	if !cornerShapeClose(style2.BorderRadiusTopLeft, 0) {
		t.Errorf("corner shape-only reset: TL radius=%g, want 0", style2.BorderRadiusTopLeft)
	}

	// Logical single shape in vertical writing: start-start is top-right.
	reset()
	vertical := layout.ResolvedStyle{WritingMode: "vertical-rl", Direction: "ltr"}
	layout.ApplyCornerShapeProps(&vertical, "corner-start-start-shape", "notch", 16, setter)

	if calls[1] != 1 || !cornerShapeKEqual(gotK[1], math.Inf(-1)) {
		t.Errorf("vertical corner-start-start-shape: calls=%v k=%v, want notch on corner 1 (top-right)", calls, gotK)
	}

	// Unknown property reports not owned.
	if layout.ApplyCornerShapeProps(&style, "corner-nope", "bevel", 16, setter) {
		t.Error("unknown corner property reported owned")
	}
}

// Geometry at unequal radii: bevel lies on the chamfer line, scoop bulges
// past it toward the inner corner, round and squircle stay inside it, and
// the same shape scales with the radius at two radii.
func TestPrintCornerShapeGeometryUnequalRadii(t *testing.T) {
	t.Parallel()

	const (
		rx = 30.0
		ry = 12.0
	)

	mid := func(kValue float64) (float64, float64) {
		x, y := layout.CornerShapeCurvePoint(kValue, rx, ry, 0.5)

		return x, y
	}

	// Normalized midpoint sums u+v: bevel 1, scoop > 1, round and squircle < 1.
	for _, tc := range []struct {
		name string
		k    float64
		rel  func(sum float64) bool
	}{
		{"bevel on chamfer", 0, func(sum float64) bool { return cornerShapeClose(sum, 1) }},
		{"scoop concave past bevel", -1, func(sum float64) bool { return sum > 1.2 }},
		{"round inside bevel", 1, func(sum float64) bool { return sum < 0.8 }},
		{"squircle inside round", 2, func(sum float64) bool { return sum < 0.586 }},
	} {
		x, y := mid(tc.k)
		sum := x/rx + y/ry
		if !tc.rel(sum) {
			t.Errorf("%s: midpoint (%g, %g) normalized sum %g", tc.name, x, y, sum)
		}
	}

	// superellipse(0) == bevel and superellipse(-1) == scoop, by construction.
	bevelK, _, _ := layout.ParseCornerShapeValue("superellipse(0)")
	scoopK, _, _ := layout.ParseCornerShapeValue("superellipse(-1)")
	bx, by := mid(bevelK)
	sx, sy := mid(scoopK)
	wx, wy := mid(0)
	vx, vy := mid(-1)

	if !cornerShapeClose(bx, wx) || !cornerShapeClose(by, wy) {
		t.Errorf("superellipse(0) midpoint (%g,%g), want bevel (%g,%g)", bx, by, wx, wy)
	}

	if !cornerShapeClose(sx, vx) || !cornerShapeClose(sy, vy) {
		t.Errorf("superellipse(-1) midpoint (%g,%g), want scoop (%g,%g)", sx, sy, vx, vy)
	}

	// Two radii: the bevel midpoint scales linearly with both axes.
	hx, hy := layout.CornerShapeCurvePoint(0, 60, 24, 0.5)
	if !cornerShapeClose(hx, 2*wx) || !cornerShapeClose(hy, 2*wy) {
		t.Errorf("bevel midpoint at double radii (%g,%g), want (%g,%g)", hx, hy, 2*wx, 2*wy)
	}

	// Endpoints are exact for every K.
	for _, kValue := range []float64{-1, 0, 1, 2, math.Inf(1), math.Inf(-1)} {
		x0, y0 := layout.CornerShapeCurvePoint(kValue, rx, ry, 0)
		x1, y1 := layout.CornerShapeCurvePoint(kValue, rx, ry, 1)
		if !cornerShapeClose(x0, rx) || !cornerShapeClose(y0, 0) || !cornerShapeClose(x1, 0) || !cornerShapeClose(y1, ry) {
			t.Errorf("K=%g endpoints (%g,%g)-(%g,%g), want (%g,0)-(0,%g)", kValue, x0, y0, x1, y1, rx, ry)
		}
	}

	// Full outline tracing at unequal per-corner radii.
	radii := [4]float64{40, 10, 20, 30}
	radiiY := [4]float64{20, 5, 10, 15}
	bevels := [4]float64{0, 0, 0, 0}

	points := layout.AppendCornerShapeOutline(nil, 0, 0, 120, 60, radii, radiiY, bevels)
	wantBevel := []layout.CornerShapePoint{
		{110, 0}, {120, 5}, // top-right: horizontal edge, vertical edge
		{120, 50}, {100, 60}, // bottom-right
		{30, 60}, {0, 45}, // bottom-left
		{0, 20}, {40, 0}, // top-left
	}

	if len(points) != len(wantBevel) {
		t.Fatalf("bevel outline has %d points %v, want %d", len(points), points, len(wantBevel))
	}

	for idx, wantPoint := range wantBevel {
		if !cornerShapeClose(points[idx].X, wantPoint.X) || !cornerShapeClose(points[idx].Y, wantPoint.Y) {
			t.Errorf("bevel outline point %d = (%g,%g), want (%g,%g)", idx, points[idx].X, points[idx].Y, wantPoint.X, wantPoint.Y)
		}
	}

	contains := func(list []layout.CornerShapePoint, x, y float64) bool {
		for _, point := range list {
			if cornerShapeClose(point.X, x) && cornerShapeClose(point.Y, y) {
				return true
			}
		}

		return false
	}

	scoops := layout.AppendCornerShapeOutline(nil, 0, 0, 120, 60, radii, radiiY, [4]float64{-1, -1, -1, -1})
	if len(scoops) <= len(wantBevel) {
		t.Errorf("scoop outline has %d points, want sampled points beyond bevel %d", len(scoops), len(wantBevel))
	}

	squares := layout.AppendCornerShapeOutline(nil, 0, 0, 120, 60, radii, radiiY, [4]float64{
		math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(1),
	})
	if !contains(squares, 120, 0) || !contains(squares, 0, 60) {
		t.Errorf("square outline %v should pass through the outer corners", squares)
	}

	notches := layout.AppendCornerShapeOutline(nil, 0, 0, 120, 60, radii, radiiY, [4]float64{
		math.Inf(-1), math.Inf(-1), math.Inf(-1), math.Inf(-1),
	})
	if !contains(notches, 40, 20) || !contains(notches, 110, 5) {
		t.Errorf("notch outline %v should pass through the inner corners", notches)
	}

	if !layout.CornerShapeIsRound([4]float64{1, 1, 1, 1}) || layout.CornerShapeIsRound([4]float64{1, 0, 1, 1}) {
		t.Error("CornerShapeIsRound misclassifies round sets")
	}
}

// PDF controls: a rounded red box with a blue border paints one page and
// the same fill box with and without a corner-shape declaration, in
// horizontal and vertical writing. This pins paint stability only; the
// shaped stroke itself has no local consumer yet (see file header), so
// these cases must be re-pointed at straight bevel segments once the
// paint hook lands.
func TestPrintCornerShapePDFControls(t *testing.T) {
	t.Parallel()

	redFill := func(t *testing.T, rules string) pdf.FillRect {
		t.Helper()

		ops := printBoxOps(t, rules, "<div></div>", true)
		if ops.Pages != 1 {
			t.Fatalf("rules %q: pages=%d, want 1", rules, ops.Pages)
		}

		for _, fill := range ops.Fills {
			if cornerShapeClose(fill.Color[0], 1) && cornerShapeClose(fill.Color[1], 0) &&
				cornerShapeClose(fill.Color[2], 0) {
				return fill
			}
		}

		t.Fatalf("rules %q: no red fill in %+v", rules, ops.Fills)

		return pdf.FillRect{}
	}

	const base = "div{width:120pt;height:60pt;background:red;border:2pt solid blue;border-radius:20pt;"

	control := redFill(t, base+"}")
	// Content-box sizing: the 120x60 content plus the 2pt border on each
	// side paints a 124x64 fill box.
	if !cornerShapeClose(control.W, 124) || !cornerShapeClose(control.H, 64) {
		t.Fatalf("control fill box %gx%g, want 124x64", control.W, control.H)
	}

	for _, tc := range []struct {
		name string
		decl string
	}{
		{"bevel all corners", "corner-shape:bevel;"},
		{"scoop top-left only", "corner-top-left-shape:scoop;"},
		{"unequal bevel and scoop", "corner-shape:scoop bevel;"},
		{"malformed preserves radius paint", "corner-shape:bogus;"},
	} {
		got := redFill(t, base+tc.decl+"}")
		if got.X != control.X || got.Y != control.Y || got.W != control.W || got.H != control.H {
			t.Errorf("%s: fill box (%g,%g,%g,%g), want control (%g,%g,%g,%g)",
				tc.name, got.X, got.Y, got.W, got.H, control.X, control.Y, control.W, control.H)
		}
	}

	// Vertical writing gets its own round control, since physical width and
	// height may swap roles there.
	const vbase = "div{writing-mode:vertical-rl;width:120pt;height:60pt;background:red;" +
		"border:2pt solid blue;border-radius:20pt;"

	vcontrol := redFill(t, vbase+"}")
	vbevel := redFill(t, vbase+"corner-shape:bevel;}")

	if vbevel.X != vcontrol.X || vbevel.Y != vcontrol.Y || vbevel.W != vcontrol.W || vbevel.H != vcontrol.H {
		t.Errorf("vertical bevel fill box (%g,%g,%g,%g), want vertical control (%g,%g,%g,%g)",
			vbevel.X, vbevel.Y, vbevel.W, vbevel.H, vcontrol.X, vcontrol.Y, vcontrol.W, vcontrol.H)
	}
}
