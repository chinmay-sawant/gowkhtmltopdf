package convert

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 102.3 corner shapes (rows 102.3.1-102.3.34). Upstream Blinkless at
// 12057074894d implements the full store and paint in
// internal/layout/style_corner_shape*.go and corner_shape_paint.go. The
// local tree stores and applies the shapes and paints them from
// layout_chrome.go prependChrome: a non-round uniform box replaces its
// radiused fill and border stroke with baked outline points on the
// OpFillRect/OpStrokeRect ops (op_extra.go), drawn as polygon paths in
// paint.go. These tests pin the helper layer in
// internal/layout/corner_shape.go (keyword parsing, the cascade
// validator for all 34 names, expansion, logical mapping, the apply
// dispatch with a recording setter, and outline geometry at unequal
// radii) plus the PDF paint: bevel chamfers and scoop samples on the
// fill and border paths at two radii.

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

func cornerShapeCheckValidatorExtras(t *testing.T) {
	t.Helper()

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

func cornerShapeValidatorCases() []struct {
	prop string
	good string
	bad  []string
} {
	return []struct {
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
		{"corner-shape", "bevel scoop notch squircle",
			[]string{"bevel scoop notch squircle round", "bevel bogus", "12pt", ""}},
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
}

// All 34 names (102.3.1-102.3.34): one valid value and malformed values per
// name. The validator is the cascade gate the integrator wires into
// validCascadeValue; false means the declaration cannot win, so a malformed
// later value preserves the earlier valid winner.
func TestPrintCornerShapeValidatorsAll34(t *testing.T) {
	t.Parallel()

	cases := cornerShapeValidatorCases()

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

	cornerShapeCheckValidatorExtras(t)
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

	cornerShapeCheckExpansionRejects(t)
	cornerShapeCheckExpansionPairs(t)
}

func cornerShapeCheckExpansionRejects(t *testing.T) {
	t.Helper()

	for _, value := range []string{"", "bevel scoop notch squircle round", "bevel bogus", "12pt"} {
		if _, _, ok := layout.ExpandCornerShapeValue(value); ok {
			t.Errorf("ExpandCornerShapeValue(%q) accepted, want rejected", value)
		}
	}
}

func cornerShapeCheckExpansionPairs(t *testing.T) {
	t.Helper()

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

	cornerShapeCheckPropCorners(t)
}

func cornerShapeCheckPropCorners(t *testing.T) {
	t.Helper()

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
type cornerShapeApplyRecorder struct {
	values   [4]float64
	keywords [4]string
	calls    [4]int
}

func (rec *cornerShapeApplyRecorder) record(_ *layout.ResolvedStyle, corner int, kValue float64, keyword string) {
	rec.values[corner], rec.keywords[corner], rec.calls[corner] = kValue, keyword, rec.calls[corner]+1
}

func (rec *cornerShapeApplyRecorder) reset() {
	rec.values = [4]float64{}
	rec.keywords = [4]string{}
	rec.calls = [4]int{}
}

func cornerShapeApplyBasic(t *testing.T, style *layout.ResolvedStyle, rec *cornerShapeApplyRecorder) {
	t.Helper()

	if !layout.ApplyCornerShapeProps(style, "corner-top-left-shape", "bevel", 16, rec.record) {
		t.Fatal("corner-top-left-shape: apply reported not owned")
	}

	if rec.calls[0] != 1 || !cornerShapeKEqual(rec.values[0], 0) || rec.keywords[0] != "bevel" {
		t.Errorf("corner-top-left-shape bevel: rec.calls=%v k=%v kw=%v", rec.calls, rec.values, rec.keywords)
	}

	rec.reset()

	layout.ApplyCornerShapeProps(style, "corner-shape", "scoop bevel notch squircle", 16, rec.record)

	want := [4]float64{-1, 0, math.Inf(-1), 2}

	for idx := range want {
		if rec.calls[idx] != 1 || !cornerShapeKEqual(rec.values[idx], want[idx]) {
			t.Errorf("corner-shape four values: corner %d rec.calls=%d k=%g, want k=%g",
				idx, rec.calls[idx], rec.values[idx], want[idx])
		}
	}
}

func cornerShapeApplyRadius(t *testing.T, style *layout.ResolvedStyle, rec *cornerShapeApplyRecorder) {
	t.Helper()

	// Shorthand radius piece applies through the existing radius setter.
	rec.reset()

	style.BorderRadiusTopLeft = 7

	layout.ApplyCornerShapeProps(style, "corner-top-left", "12pt bevel", 16, rec.record)

	if !cornerShapeClose(style.BorderRadiusTopLeft, 12) {
		t.Errorf("corner-top-left radius piece: BorderRadiusTopLeft=%g, want 12", style.BorderRadiusTopLeft)
	}

	if rec.calls[0] != 1 || !cornerShapeKEqual(rec.values[0], 0) {
		t.Errorf("corner-top-left shape piece: rec.calls=%v k=%v, want bevel on corner 0", rec.calls, rec.values)
	}

	// Malformed shorthand preserves the earlier radius and stores no shape.
	rec.reset()

	style.BorderRadiusTopLeft = 7

	layout.ApplyCornerShapeProps(style, "corner-top-left", "bogus junk", 16, rec.record)

	if !cornerShapeClose(style.BorderRadiusTopLeft, 7) || rec.calls != [4]int{} {
		t.Errorf("malformed corner-top-left overwrote earlier value: radius=%g rec.calls=%v, want 7 and none",
			style.BorderRadiusTopLeft, rec.calls)
	}
}

func cornerShapeApplyNilSetter(t *testing.T, style *layout.ResolvedStyle) {
	t.Helper()

	// Nil setter: radius pieces still apply, shape pieces validate and drop.
	style.BorderRadiusBottomLeft, style.BorderRadiusBottomRight = 0, 0
	layout.ApplyCornerShapeProps(style, "corner-bottom", "10pt scoop bevel", 16, nil)

	if !cornerShapeClose(style.BorderRadiusBottomLeft, 10) || !cornerShapeClose(style.BorderRadiusBottomRight, 10) {
		t.Errorf("corner-bottom radius piece with nil setter: BL=%g BR=%g, want 10 and 10",
			style.BorderRadiusBottomLeft, style.BorderRadiusBottomRight)
	}

	// Top shorthand resets the radius piece when only a shape is given.
	style2 := layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}
	layout.ApplyCornerShapeProps(&style2, "corner", "24pt bevel", 16, nil)

	if !cornerShapeClose(style2.BorderRadiusTopLeft, 24) || !cornerShapeClose(style2.BorderRadiusBottomRight, 24) {
		t.Fatalf("corner radius piece: TL=%g BR=%g, want 24 and 24",
			style2.BorderRadiusTopLeft, style2.BorderRadiusBottomRight)
	}

	layout.ApplyCornerShapeProps(&style2, "corner", "scoop", 16, nil)

	if !cornerShapeClose(style2.BorderRadiusTopLeft, 0) {
		t.Errorf("corner shape-only reset: TL radius=%g, want 0", style2.BorderRadiusTopLeft)
	}
}

func cornerShapeApplyLogical(t *testing.T, style *layout.ResolvedStyle, rec *cornerShapeApplyRecorder) {
	t.Helper()

	// Logical single shape in vertical writing: start-start is top-right.
	rec.reset()

	vertical := layout.ResolvedStyle{WritingMode: "vertical-rl", Direction: "ltr"}
	layout.ApplyCornerShapeProps(&vertical, "corner-start-start-shape", "notch", 16, rec.record)

	if rec.calls[1] != 1 || !cornerShapeKEqual(rec.values[1], math.Inf(-1)) {
		t.Errorf("vertical corner-start-start-shape: rec.calls=%v k=%v, want notch on corner 1 (top-right)",
			rec.calls, rec.values)
	}

	// Unknown property reports not owned.
	if layout.ApplyCornerShapeProps(style, "corner-nope", "bevel", 16, rec.record) {
		t.Error("unknown corner property reported owned")
	}
}

func TestPrintCornerShapeApplyAndMalformedPreserves(t *testing.T) {
	t.Parallel()

	rec := &cornerShapeApplyRecorder{}
	style := layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}

	cornerShapeApplyBasic(t, &style, rec)
	cornerShapeApplyRadius(t, &style, rec)
	cornerShapeApplyNilSetter(t, &style)
	cornerShapeApplyLogical(t, &style, rec)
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

	cornerShapeCheckMidpoints(t, rx, ry, mid)
	cornerShapeCheckSuperellipse(t, mid)
	cornerShapeCheckEndpoints(t, rx, ry)
	radii, radiiY, wantCount := cornerShapeCheckBevelOutline(t)
	cornerShapeCheckOtherOutlines(t, radii, radiiY, wantCount)
}

func cornerShapeCheckMidpoints(t *testing.T, rx, ry float64, mid func(float64) (float64, float64)) {
	t.Helper()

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

	wx, wy := mid(0)
	// Two radii: the bevel midpoint scales linearly with both axes.
	hx, hy := layout.CornerShapeCurvePoint(0, 60, 24, 0.5)
	if !cornerShapeClose(hx, 2*wx) || !cornerShapeClose(hy, 2*wy) {
		t.Errorf("bevel midpoint at double radii (%g,%g), want (%g,%g)", hx, hy, 2*wx, 2*wy)
	}
}

func cornerShapeCheckSuperellipse(t *testing.T, mid func(float64) (float64, float64)) {
	t.Helper()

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
}

func cornerShapeCheckEndpoints(t *testing.T, rx, ry float64) {
	t.Helper()

	// Endpoints are exact for every K.
	for _, kValue := range []float64{-1, 0, 1, 2, math.Inf(1), math.Inf(-1)} {
		x0, y0 := layout.CornerShapeCurvePoint(kValue, rx, ry, 0)
		x1, y1 := layout.CornerShapeCurvePoint(kValue, rx, ry, 1)

		if !cornerShapeClose(x0, rx) || !cornerShapeClose(y0, 0) || !cornerShapeClose(x1, 0) || !cornerShapeClose(y1, ry) {
			t.Errorf("K=%g endpoints (%g,%g)-(%g,%g), want (%g,0)-(0,%g)", kValue, x0, y0, x1, y1, rx, ry)
		}
	}
}

func cornerShapeCheckBevelOutline(t *testing.T) ([4]float64, [4]float64, int) {
	t.Helper()

	// Full outline tracing at unequal per-corner radii.
	radii := [4]float64{40, 10, 20, 30}
	radiiY := [4]float64{20, 5, 10, 15}
	bevels := [4]float64{0, 0, 0, 0}

	points := layout.AppendCornerShapeOutline(nil, 0, 0, 120, 60, radii, radiiY, bevels)
	wantBevel := []layout.CornerShapePoint{
		{X: 110, Y: 0}, {X: 120, Y: 5}, // top-right: horizontal edge, vertical edge
		{X: 120, Y: 50}, {X: 100, Y: 60}, // bottom-right
		{X: 30, Y: 60}, {X: 0, Y: 45}, // bottom-left
		{X: 0, Y: 20}, {X: 40, Y: 0}, // top-left
	}

	if len(points) != len(wantBevel) {
		t.Fatalf("bevel outline has %d points %v, want %d", len(points), points, len(wantBevel))
	}

	for idx, wantPoint := range wantBevel {
		if !cornerShapeClose(points[idx].X, wantPoint.X) || !cornerShapeClose(points[idx].Y, wantPoint.Y) {
			t.Errorf("bevel outline point %d = (%g,%g), want (%g,%g)",
				idx, points[idx].X, points[idx].Y, wantPoint.X, wantPoint.Y)
		}
	}

	return radii, radiiY, len(wantBevel)
}

func cornerShapeOutlineContains(list []layout.CornerShapePoint, x, y float64) bool {
	for _, point := range list {
		if cornerShapeClose(point.X, x) && cornerShapeClose(point.Y, y) {
			return true
		}
	}

	return false
}

func cornerShapeCheckOtherOutlines(t *testing.T, radii, radiiY [4]float64, wantCount int) {
	t.Helper()

	scoops := layout.AppendCornerShapeOutline(nil, 0, 0, 120, 60, radii, radiiY, [4]float64{-1, -1, -1, -1})
	if len(scoops) <= wantCount {
		t.Errorf("scoop outline has %d points, want sampled points beyond bevel %d", len(scoops), wantCount)
	}

	squares := layout.AppendCornerShapeOutline(nil, 0, 0, 120, 60, radii, radiiY, [4]float64{
		math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(1),
	})
	if !cornerShapeOutlineContains(squares, 120, 0) || !cornerShapeOutlineContains(squares, 0, 60) {
		t.Errorf("square outline %v should pass through the outer corners", squares)
	}

	notches := layout.AppendCornerShapeOutline(nil, 0, 0, 120, 60, radii, radiiY, [4]float64{
		math.Inf(-1), math.Inf(-1), math.Inf(-1), math.Inf(-1),
	})
	if !cornerShapeOutlineContains(notches, 40, 20) || !cornerShapeOutlineContains(notches, 110, 5) {
		t.Errorf("notch outline %v should pass through the inner corners", notches)
	}

	if !layout.CornerShapeIsRound([4]float64{1, 1, 1, 1}) || layout.CornerShapeIsRound([4]float64{1, 0, 1, 1}) {
		t.Error("CornerShapeIsRound misclassifies round sets")
	}
}

// cornerRawPath is one m/l/c path from an uncompressed content stream,
// in PDF page space (y up), with one curve flag per segment.
type cornerRawPath struct {
	points []pdf.Point
	curve  []bool
}

// cornerShapeRawPaths renders rules on one uncompressed A4 page and
// returns the red fill path, the blue stroke path, and the page ops
// (for the fill bounding box). PageOps alone records only the fill
// bounding box, so the shaped fill outline is read from the operators.
func cornerShapeRawPaths(t *testing.T, rules string) (cornerRawPath, cornerRawPath, *pdf.PageOps) {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body><div></div></body></html>`
	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false
	req.Global.UseCompression = false

	raw := string(runPDF(t, req))
	ops, err := pdf.ParsePageOps([]byte(raw))

	if err != nil {
		t.Fatal(err)
	}

	if ops.Pages != 1 {
		t.Fatalf("rules %q: pages=%d, want 1", rules, ops.Pages)
	}

	red := [3]float64{1, 0, 0}
	blue := [3]float64{0, 0, 1}

	var fillPath, strokePath cornerRawPath

	for _, stream := range cornerShapeStreams(raw) {
		if !strings.Contains(stream, "1 0 0 rg") {
			continue
		}

		f, s := cornerShapeParseStream(stream, red, blue)
		if len(f.points) > 0 {
			fillPath = f
		}

		if len(s.points) > 0 {
			strokePath = s
		}
	}

	if len(fillPath.points) == 0 || len(strokePath.points) == 0 {
		t.Fatalf("rules %q: no red fill or blue stroke path in content streams", rules)
	}

	return fillPath, strokePath, ops
}

func cornerShapeStreams(raw string) []string {
	var streams []string

	for {
		start := strings.Index(raw, "stream\n")
		if start < 0 {
			return streams
		}

		raw = raw[start+len("stream\n"):]

		end := strings.Index(raw, "\nendstream")
		if end < 0 {
			return streams
		}

		streams = append(streams, raw[:end])
		raw = raw[end:]
	}
}

func cornerShapeLastPoint(nums []float64) pdf.Point {
	return pdf.Point{X: nums[len(nums)-2], Y: nums[len(nums)-1]}
}

func cornerShapeLastColor(nums []float64) [3]float64 {
	return [3]float64{nums[len(nums)-3], nums[len(nums)-2], nums[len(nums)-1]}
}

func cornerShapeAppendSegment(cur *cornerRawPath, nums []float64, isCurve bool) {
	if len(nums) < 2 {
		return
	}

	cur.points = append(cur.points, cornerShapeLastPoint(nums))
	cur.curve = append(cur.curve, isCurve)
}

func cornerShapeRectPath(nums []float64) (cornerRawPath, bool) {
	if len(nums) < 4 {
		return cornerRawPath{}, false
	}

	xPos, yPos, wPos, hPos := nums[len(nums)-4], nums[len(nums)-3], nums[len(nums)-2], nums[len(nums)-1]

	path := cornerRawPath{points: []pdf.Point{
		{X: xPos, Y: yPos}, {X: xPos + wPos, Y: yPos},
		{X: xPos + wPos, Y: yPos + hPos}, {X: xPos, Y: yPos + hPos}, {X: xPos, Y: yPos},
	}, curve: []bool{false, false, false, false}}

	return path, true
}

func cornerShapeLastColorFrom(nums []float64, cur [3]float64) [3]float64 {
	if len(nums) < 3 {
		return cur
	}

	return cornerShapeLastColor(nums)
}

// cornerShapeParseStream walks one content stream and returns the last
// path filled with fillColor and the last path stroked with strokeColor.
// cornerShapeStreamState carries the path-building state while
// cornerShapeParseStream walks one content stream token by token.
type cornerShapeStreamState struct {
	fillPath, strokePath cornerRawPath
	nums                 []float64
	fillCur, strokeCur   [3]float64
	cur                  cornerRawPath
	active               bool
	fillColor            [3]float64
	strokeColor          [3]float64
}

func (state *cornerShapeStreamState) step(token string) {
	if value, err := strconv.ParseFloat(token, 64); err == nil {
		state.nums = append(state.nums, value)

		return
	}

	if !state.dispatchColor(token) {
		state.dispatchPath(token)
		state.dispatchPaint(token)
	}

	state.nums = state.nums[:0]
}

func (state *cornerShapeStreamState) dispatchColor(token string) bool {
	switch token {
	case "rg":
		state.fillCur = cornerShapeLastColorFrom(state.nums, state.fillCur)

		return true
	case "RG":
		state.strokeCur = cornerShapeLastColorFrom(state.nums, state.strokeCur)

		return true
	default:
		return false
	}
}

func (state *cornerShapeStreamState) dispatchPath(token string) {
	switch token {
	case "m":
		if len(state.nums) >= 2 {
			state.cur = cornerRawPath{points: []pdf.Point{cornerShapeLastPoint(state.nums)}}
			state.active = true
		}
	case "l":
		if state.active {
			cornerShapeAppendSegment(&state.cur, state.nums, false)
		}
	case "c":
		if state.active {
			cornerShapeAppendSegment(&state.cur, state.nums, true)
		}
	case "re":
		if path, ok := cornerShapeRectPath(state.nums); ok {
			state.cur = path
			state.active = true
		}
	}
}

func (state *cornerShapeStreamState) dispatchPaint(token string) {
	switch token {
	case "f", "F", "f*":
		if state.active && state.fillCur == state.fillColor {
			state.fillPath = state.cur
		}

		state.active = false
		state.cur = cornerRawPath{}
	case "S", "s":
		if state.active && state.strokeCur == state.strokeColor {
			state.strokePath = state.cur
		}

		state.active = false
		state.cur = cornerRawPath{}
	}
}

// cornerShapeParseStream walks one content stream and returns the last
// path filled with fillColor and the last path stroked with strokeColor.
func cornerShapeParseStream(stream string, fillColor, strokeColor [3]float64) (cornerRawPath, cornerRawPath) {
	state := cornerShapeStreamState{fillColor: fillColor, strokeColor: strokeColor}

	for _, token := range strings.Fields(stream) {
		state.step(token)
	}

	return state.fillPath, state.strokePath
}

func cornerRedFill(t *testing.T, ops *pdf.PageOps) pdf.FillRect {
	t.Helper()

	for _, fill := range ops.Fills {
		if cornerShapeClose(fill.Color[0], 1) && cornerShapeClose(fill.Color[1], 0) &&
			cornerShapeClose(fill.Color[2], 0) {
			return fill
		}
	}

	t.Fatalf("no red fill in %+v", ops.Fills)

	return pdf.FillRect{}
}

// cornerRelPoints maps a PDF path to canvas-relative points inside the
// fill box: x from the left edge, y from the top edge.
func cornerRelPoints(path cornerRawPath, fill pdf.FillRect) []layout.CornerShapePoint {
	points := make([]layout.CornerShapePoint, 0, len(path.points))

	for _, point := range path.points {
		points = append(points, layout.CornerShapePoint{
			X: point.X - fill.X,
			Y: fill.Y + fill.H - point.Y,
		})
	}

	return points
}

// cornerRequireOutline asserts the raw path is the expected outline
// plus its closing point, with every segment straight (no curves).
func cornerRequireOutline(
	t *testing.T, label string, path cornerRawPath, fill pdf.FillRect, want []layout.CornerShapePoint,
) {
	t.Helper()

	got := cornerRelPoints(path, fill)

	wantClosed := append(append([]layout.CornerShapePoint(nil), want...), want[0])

	if len(got) != len(wantClosed) {
		t.Fatalf("%s: path has %d points %v, want %d outline points plus close", label, len(got), got, len(wantClosed))
	}

	for idx := range path.curve {
		if path.curve[idx] {
			t.Errorf("%s: segment %d is a curve, want straight lines only", label, idx)
		}
	}

	for idx, wantPoint := range wantClosed {
		if !cornerShapeClose(got[idx].X, wantPoint.X) || !cornerShapeClose(got[idx].Y, wantPoint.Y) {
			t.Errorf("%s: point %d = (%g,%g), want (%g,%g)",
				label, idx, got[idx].X, got[idx].Y, wantPoint.X, wantPoint.Y)
		}
	}
}

func cornerInteriorCount(points []layout.CornerShapePoint, inX, inY func(float64) bool) int {
	count := 0

	for _, point := range points {
		if inX(point.X) && inY(point.Y) {
			count++
		}
	}

	return count
}

const (
	cornerShapePDFBoxW = 124.0
	cornerShapePDFBoxH = 64.0
)

func cornerShapeCheckRoundControl(
	t *testing.T, rulesFor func(float64, string) string,
) (cornerRawPath, cornerRawPath, pdf.FillRect) {
	t.Helper()

	// Round control at 20pt: curve segments on fill and stroke.
	controlFillPath, controlStrokePath, controlOps := cornerShapeRawPaths(t, rulesFor(20, ""))
	control := cornerRedFill(t, controlOps)

	if !cornerShapeClose(control.W, cornerShapePDFBoxW) || !cornerShapeClose(control.H, cornerShapePDFBoxH) {
		t.Fatalf("control fill box %gx%g, want %gx%g",
			control.W, control.H, cornerShapePDFBoxW, cornerShapePDFBoxH)
	}

	for label, path := range map[string]cornerRawPath{"fill": controlFillPath, "stroke": controlStrokePath} {
		curves := 0

		for _, isCurve := range path.curve {
			if isCurve {
				curves++
			}
		}

		if curves < 4 {
			t.Errorf("round control %s path has %d curve segments, want at least 4 corners", label, curves)
		}
	}

	return controlFillPath, controlStrokePath, control
}

func cornerShapeCheckPDFRadius(t *testing.T, radius float64, rulesFor func(float64, string) string) {
	t.Helper()

	radii := [4]float64{radius, radius, radius, radius}

	bevelWant := []layout.CornerShapePoint{
		{X: cornerShapePDFBoxW - radius, Y: 0}, {X: cornerShapePDFBoxW, Y: radius},
		{X: cornerShapePDFBoxW, Y: cornerShapePDFBoxH - radius}, {X: cornerShapePDFBoxW - radius, Y: cornerShapePDFBoxH},
		{X: radius, Y: cornerShapePDFBoxH}, {X: 0, Y: cornerShapePDFBoxH - radius},
		{X: 0, Y: radius}, {X: radius, Y: 0},
	}

	fillPath, strokePath, ops := cornerShapeRawPaths(t, rulesFor(radius, "corner-shape:bevel;"))
	fill := cornerRedFill(t, ops)

	if !cornerShapeClose(fill.W, cornerShapePDFBoxW) || !cornerShapeClose(fill.H, cornerShapePDFBoxH) {
		t.Errorf("bevel r=%g: fill box %gx%g, want %gx%g",
			radius, fill.W, fill.H, cornerShapePDFBoxW, cornerShapePDFBoxH)
	}

	cornerRequireOutline(t, "bevel fill", fillPath, fill, bevelWant)
	cornerRequireOutline(t, "bevel stroke", strokePath, fill, bevelWant)

	scoopWant := layout.AppendCornerShapeOutline(
		nil, 0, 0, cornerShapePDFBoxW, cornerShapePDFBoxH, radii, radii, [4]float64{-1, -1, -1, -1})

	fillPath, strokePath, ops = cornerShapeRawPaths(t, rulesFor(radius, "corner-shape:scoop;"))
	fill = cornerRedFill(t, ops)

	cornerRequireOutline(t, "scoop fill", fillPath, fill, scoopWant)
	cornerRequireOutline(t, "scoop stroke", strokePath, fill, scoopWant)

	mid := radius * math.Sqrt2 / 2

	cornerShapeCheckScoopMidpoint(t, radius, mid, fillPath, strokePath, fill)
}

func cornerShapeCheckScoopMidpoint(
	t *testing.T, radius, mid float64, fillPath, strokePath cornerRawPath, fill pdf.FillRect,
) {
	t.Helper()

	for label, path := range map[string]cornerRawPath{"fill": fillPath, "stroke": strokePath} {
		points := cornerRelPoints(path, fill)
		found := false

		for _, point := range points {
			if cornerShapeClose(point.X, mid) && cornerShapeClose(point.Y, mid) {
				found = true
			}
		}

		if !found {
			t.Errorf("scoop %s r=%g: no sampled point at concave midpoint (%g,%g) in %v", label, radius, mid, mid, points)
		}

		inside := cornerInteriorCount(points,
			func(xVal float64) bool { return xVal > 0 && xVal < radius },
			func(yVal float64) bool { return yVal > 0 && yVal < radius })
		if inside != 7 {
			t.Errorf("scoop %s r=%g: %d interior top-left samples, want 7", label, radius, inside)
		}
	}
}

func cornerShapeCheckMixedCorners(t *testing.T, rulesFor func(float64, string) string) {
	t.Helper()

	// Mixed corners: scoop top-left and bottom-right, bevel top-right
	// and bottom-left (border-radius copy rules for two values).
	_, mixedStroke, mixedOps := cornerShapeRawPaths(t, rulesFor(20, "corner-shape:scoop bevel;"))
	mixedFill := cornerRedFill(t, mixedOps)
	mixedPoints := cornerRelPoints(mixedStroke, mixedFill)

	if inside := cornerInteriorCount(mixedPoints,
		func(xVal float64) bool { return xVal > 0 && xVal < 20 },
		func(yVal float64) bool { return yVal > 0 && yVal < 20 }); inside != 7 {
		t.Errorf("mixed scoop top-left: %d interior samples, want 7 (stroke %v)", inside, mixedPoints)
	}

	if inside := cornerInteriorCount(mixedPoints,
		func(xVal float64) bool { return xVal > cornerShapePDFBoxW-20 && xVal < cornerShapePDFBoxW },
		func(yVal float64) bool { return yVal > 0 && yVal < 20 }); inside != 0 {
		t.Errorf("mixed bevel top-right: %d interior samples, want 0 (stroke %v)", inside, mixedPoints)
	}
}

func cornerShapeCheckMalformedPreserves(
	t *testing.T, rulesFor func(float64, string) string,
	controlFillPath, controlStrokePath cornerRawPath, control pdf.FillRect,
) {
	t.Helper()

	// Malformed shape preserves the round geometry point for point.
	badFillPath, badStrokePath, _ := cornerShapeRawPaths(t, rulesFor(20, "corner-shape:bogus;"))
	badFill := cornerRelPoints(badFillPath, control)
	badStroke := cornerRelPoints(badStrokePath, control)

	if len(badFill) != len(controlFillPath.points) || len(badStroke) != len(controlStrokePath.points) {
		t.Fatalf("malformed path lengths fill %d/%d stroke %d/%d, want round control",
			len(badFill), len(controlFillPath.points), len(badStroke), len(controlStrokePath.points))
	}

	cornerShapeCheckMalformedCurves(t, "fill", badFillPath, controlFillPath)
	cornerShapeCheckMalformedPoints(t, badFill, badFillPath, controlFillPath, control)
	cornerShapeCheckMalformedCurves(t, "stroke", badStrokePath, controlStrokePath)
}

func cornerShapeCheckMalformedCurves(t *testing.T, label string, bad, control cornerRawPath) {
	t.Helper()

	for idx := range bad.curve {
		if bad.curve[idx] != control.curve[idx] {
			t.Errorf("malformed %s segment %d curve=%v, want round control %v",
				label, idx, bad.curve[idx], control.curve[idx])
		}
	}
}

func cornerShapeCheckMalformedPoints(
	t *testing.T, badFill []layout.CornerShapePoint,
	badFillPath, controlFillPath cornerRawPath, control pdf.FillRect,
) {
	t.Helper()

	for idx := range badFill {
		wantPoint := controlFillPath.points[idx]
		if !cornerShapeClose(badFill[idx].X+control.X, badFillPath.points[idx].X) ||
			!cornerShapeClose(badFill[idx].Y, control.Y+control.H-wantPoint.Y) {
			t.Errorf("malformed fill point %d diverges from round control", idx)
		}
	}
}

func cornerShapeCheckVerticalBevel(t *testing.T) {
	t.Helper()

	// Vertical writing gets its own round control, since physical
	// width and height may swap roles there. The bevel stroke keeps
	// a straight 20pt chamfer segment in relative coordinates.
	const vbase = "div{writing-mode:vertical-rl;width:120pt;height:60pt;background:red;" +
		"border:2pt solid blue;border-radius:20pt;"

	_, vStroke, vBevelOps := cornerShapeRawPaths(t, vbase+"corner-shape:bevel;}")
	vFill := cornerRedFill(t, vBevelOps)
	vPoints := cornerRelPoints(vStroke, vFill)

	chamfer := false

	for idx := 0; idx+1 < len(vPoints); idx++ {
		if vStroke.curve[idx] {
			continue
		}

		dx := math.Abs(vPoints[idx+1].X - vPoints[idx].X)
		dy := math.Abs(vPoints[idx+1].Y - vPoints[idx].Y)

		if cornerShapeClose(dx, 20) && cornerShapeClose(dy, 20) {
			chamfer = true
		}
	}

	if !chamfer {
		t.Errorf("vertical bevel stroke has no straight 20pt chamfer segment in %v", vPoints)
	}
}

// PDF controls with the paint hook landed: a rounded red box with a
// blue border paints bevel as straight chamfer segments and scoop as
// sampled concave points inside each corner box, on both the fill
// path and the border stroke, at two radii. The round control keeps
// curve segments; a malformed shape preserves the round geometry
// exactly. Canvas box is 124x64 (120x60 content plus 2pt borders).
func TestPrintCornerShapePDFControls(t *testing.T) {
	t.Parallel()

	rulesFor := func(radius float64, decl string) string {
		return "div{width:120pt;height:60pt;background:red;border:2pt solid blue;border-radius:" +
			strconv.FormatFloat(radius, 'f', -1, 64) + "pt;" + decl + "}"
	}

	controlFillPath, controlStrokePath, control := cornerShapeCheckRoundControl(t, rulesFor)

	for _, radius := range []float64{20, 10} {
		cornerShapeCheckPDFRadius(t, radius, rulesFor)
	}

	cornerShapeCheckMixedCorners(t, rulesFor)

	cornerShapeCheckMalformedPreserves(t, rulesFor, controlFillPath, controlStrokePath, control)

	cornerShapeCheckVerticalBevel(t)
}
