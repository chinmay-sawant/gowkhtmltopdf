package convert

import (
	"math"
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 102.4 advanced edges (rows 102.4.1-102.4.14). Upstream Blinkless at
// 12057074894d implements the full store and paint in
// internal/layout/declared_shapes.go, shapes_border_clip.go,
// border_shape_paint.go, and border_boundary.go. The local tree has no
// BorderClip style fields and no paint consumer yet (layout_chrome.go
// prependChrome emits ordinary border ops and paint.go draws rects, rounded
// rects, and lines only), so these tests pin the local helper layer in
// internal/layout/border_clip.go: the cascade validator for all fourteen
// names, storage normalization, logical mapping in ltr, rtl, and vertical
// writing, clip and limit span geometry, OpLine clipping, and the
// border-shape and border-boundary outline geometry. The PDF control test
// pins only invariants that stay true after the paint hooks land (one page,
// unchanged fill and stroke geometry); the clipped stroke itself is open
// until the integrator wires the store, cascade, apply, and paint hooks.

func advEdgeClose(got, want float64) bool { return math.Abs(got-want) <= 0.01 }

const advEdgeNone = "none"

func advEdgeSpansEqual(got []layout.BorderClipSpan, want ...layout.BorderClipSpan) bool {
	if len(got) != len(want) {
		return false
	}

	for idx := range want {
		if !advEdgeClose(got[idx].From, want[idx].From) || !advEdgeClose(got[idx].To, want[idx].To) {
			return false
		}
	}

	return true
}

func advEdgeCheckValidatorExtras(t *testing.T) {
	t.Helper()

	// Remaining clip names with their own good values, so every one of the
	// eleven spellings carries a positive case.
	for _, prop := range []string{
		"border-block-clip", "border-block-end-clip", "border-block-start-clip",
		"border-bottom-clip", "border-clip", "border-inline-clip",
		"border-inline-end-clip", "border-inline-start-clip", "border-left-clip",
		"border-right-clip", "border-top-clip",
	} {
		if !layout.ValidBorderClipCascadeValue(prop, "20pt 10pt") {
			t.Errorf("%s: good clip list rejected", prop)
		}
	}

	// var() and CSS-wide keywords pass the gate, matching the border gate.
	for _, value := range []string{"var(--clip)", "initial", "inherit"} {
		if !layout.ValidBorderClipCascadeValue("border-clip", value) {
			t.Errorf("border-clip: %q should pass the gate", value)
		}
	}

	// Unknown properties pass through untouched.
	if !layout.ValidBorderClipCascadeValue("not-an-edge-prop", "bogus") {
		t.Error("unknown property should pass the advanced-edge gate")
	}

	// Extra valid spellings pinned against upstream TestDeclaredShapesGrammar.
	for _, tc := range []struct{ prop, value string }{
		{"border-limit", "top 10pt"},
		{"border-limit", "RIGHT 25%"},
		{"border-limit", "corners 10pt"},
		{"border-shape", "inset(0 round 4pt) border-box"},
		{"border-shape", "polygon(0 0, 10pt 0, 10pt 10pt)"},
		{"border-shape", "path('M0 0L10 10')"},
		{"border-shape", "xywh(0 0 10pt 10pt) view-box"},
	} {
		if !layout.ValidBorderClipCascadeValue(tc.prop, tc.value) {
			t.Errorf("%s: valid value %q rejected", tc.prop, tc.value)
		}
	}
}

// All fourteen names (102.4.1-102.4.14): one valid value and malformed
// values per name. The validator is the cascade gate the integrator wires
// into validCascadeValue; false means the declaration cannot win, so a
// malformed later value preserves the earlier valid winner.
func TestPrintBorderClipEdgesValidatorsAll14(t *testing.T) {
	t.Parallel()

	cases := []struct {
		prop string
		good string
		bad  []string
	}{
		// The eleven clip names share one grammar (102.4.1-.4, .6-.10, .12, .14).
		{"border-block-clip", "20pt 10pt", []string{"-2pt", "5", "none 4pt", "4vw", "", "bogus"}},
		{"border-block-end-clip", "1em", []string{"1em bogus", "-1em"}},
		{"border-block-start-clip", "10% 1FR 2fr", []string{"10% -1fr", "none none"}},
		{"border-bottom-clip", "0 5pt", []string{"0 5"}},
		{"border-clip", advEdgeNone, []string{"none 4pt", "20pt none"}},
		{"border-inline-clip", "20pt 10pt 1fr", []string{"fr", "1.5frx"}},
		{"border-inline-end-clip", "50%", []string{"-50%"}},
		{"border-inline-start-clip", "1rem 2q", []string{"1rem 2zz"}},
		{"border-left-clip", "12pt", []string{"12"}},
		{"border-right-clip", "3pc 1in", []string{"3pc bogus"}},
		{"border-top-clip", "2cm 3mm", []string{"2cm -3mm"}},
		// border-limit (102.4.11).
		{"border-limit", "left 4em", []string{"top", "sides 1pt 2pt", "left", "all 4pt", "bogus 4pt", "left -4pt", ""}},
		{"border-limit", "sides 50%", []string{"sides 50"}},
		{"border-limit", "corners", []string{"corners bogus"}},
		{"border-limit", "all", []string{"all all"}},
		// border-boundary (102.4.5).
		{"border-boundary", "PARENT", []string{"screen", "parent display", ""}},
		{"border-boundary", "display", []string{"none parent"}},
		// border-shape (102.4.13).
		{"border-shape", "ellipse(50% 50%)",
			[]string{"border-box", "blob(1px)", "circle(4pt", "ellipse(50% 50%) ellipse(40% 40%) ellipse(30% 30%)"}},
		{"border-shape", "circle(40%) border-box ellipse(30% 30%)",
			[]string{"border-box circle(40%)", "circle(40%) border-box border-box"}},
		{"border-shape", advEdgeNone, []string{"none circle(40%)"}},
	}

	for _, tc := range cases {
		if !layout.ValidBorderClipCascadeValue(tc.prop, tc.good) {
			t.Errorf("%s: valid value %q rejected", tc.prop, tc.good)
		}

		for _, bad := range tc.bad {
			if bad == tc.good {
				continue
			}

			if layout.ValidBorderClipCascadeValue(tc.prop, bad) {
				t.Errorf("%s: malformed value %q accepted, want rejected so the earlier winner stands", tc.prop, bad)
			}
		}
	}

	advEdgeCheckValidatorExtras(t)
}

// Clip span geometry against the upstream numbers (TestBorderClipSplitsEveryEdge
// and TestBorderClipFlexAndPercent at 12057074894d), in pt on a 100pt edge.
func TestPrintBorderClipEdgesClipSpans(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		list string
		edge float64
		want []layout.BorderClipSpan
	}{
		{"paint skip paint implicit trailing flex", "20pt 10pt", 100,
			[]layout.BorderClipSpan{{From: 0, To: 20}, {From: 30, To: 100}}},
		{"none paints whole edge", advEdgeNone, 100,
			[]layout.BorderClipSpan{{From: 0, To: 100}}},
		{"percent uses the edge length", "10% 10pt", 100,
			[]layout.BorderClipSpan{{From: 0, To: 10}, {From: 20, To: 100}}},
		{"flex and percent upstream example", "10% 10pt 1fr 20pt 1fr", 100,
			[]layout.BorderClipSpan{{From: 0, To: 10}, {From: 20, To: 50}, {From: 70, To: 100}}},
		{"single fixed part, implicit flex is the skipped part", "25pt", 100,
			[]layout.BorderClipSpan{{From: 0, To: 25}}},
		{"fixed parts overshoot the edge", "80pt 80pt 80pt", 100,
			[]layout.BorderClipSpan{{From: 0, To: 80}}},
		{"zero parts paint nothing", "0 10pt", 100,
			[]layout.BorderClipSpan{{From: 10, To: 100}}},
		{"em resolves against the font size", "2em 1em", 100,
			[]layout.BorderClipSpan{{From: 0, To: 32}, {From: 48, To: 100}}},
		{"vertical edge length", "20pt 10pt", 40,
			[]layout.BorderClipSpan{{From: 0, To: 20}, {From: 30, To: 40}}},
	}

	for _, tc := range cases {
		got := layout.BorderClipSpans(tc.list, tc.edge, 16, nil)
		if !advEdgeSpansEqual(got, tc.want...) {
			t.Errorf("%s: BorderClipSpans(%q, %g) = %v, want %v", tc.name, tc.list, tc.edge, got, tc.want)
		}
	}

	// Uppercase flex and none fold the same way.
	if got := layout.BorderClipSpans("NONE", 100, 16, nil); !advEdgeSpansEqual(got,
		layout.BorderClipSpan{From: 0, To: 100}) {
		t.Errorf("NONE spans = %v, want whole edge", got)
	}

	// A degenerate edge paints nothing.
	if got := layout.BorderClipSpans("20pt 10pt", 0, 16, nil); len(got) != 0 {
		t.Errorf("zero edge spans = %v, want none", got)
	}
}

// Border-limit geometry against upstream TestBorderLimit numbers, plus the
// wrong-axis and whole-edge rules.
func TestPrintBorderClipEdgesLimitSpans(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		limit   string
		side    int
		edge    float64
		applied bool
		want    []layout.BorderClipSpan
	}{
		{"left keeps from the named end on top", "left 40pt", layout.BorderClipEdgeTop, 100, true,
			[]layout.BorderClipSpan{{From: 0, To: 40}}},
		{"right keeps from the right end on bottom", "right 40pt", layout.BorderClipEdgeBottom, 100, true,
			[]layout.BorderClipSpan{{From: 60, To: 100}}},
		{"top keyword limits vertical edges", "top 10pt", layout.BorderClipEdgeLeft, 40, true,
			[]layout.BorderClipSpan{{From: 0, To: 10}}},
		{"left keyword does not limit vertical edges", "left 40pt", layout.BorderClipEdgeLeft, 40, false, nil},
		{"top keyword does not limit horizontal edges", "top 10pt", layout.BorderClipEdgeTop, 100, false, nil},
		{"sides keeps a centered stretch horizontal", "sides 50%", layout.BorderClipEdgeTop, 100, true,
			[]layout.BorderClipSpan{{From: 25, To: 75}}},
		{"sides keeps a centered stretch vertical", "sides 50%", layout.BorderClipEdgeLeft, 40, true,
			[]layout.BorderClipSpan{{From: 10, To: 30}}},
		{"corners keeps both ends", "corners 10pt", layout.BorderClipEdgeTop, 100, true,
			[]layout.BorderClipSpan{{From: 0, To: 10}, {From: 90, To: 100}}},
		{"corners covering the edge stays whole", "corners 60pt", layout.BorderClipEdgeTop, 100, false, nil},
		{"all stays whole", "all", layout.BorderClipEdgeTop, 100, false, nil},
		{"missing length stays whole", "sides", layout.BorderClipEdgeTop, 100, true,
			[]layout.BorderClipSpan{{From: 0, To: 100}}},
		{"length clamps to the edge", "left 400pt", layout.BorderClipEdgeTop, 100, true,
			[]layout.BorderClipSpan{{From: 0, To: 100}}},
	}

	for _, tc := range cases {
		got, applied := layout.BorderLimitSpans(tc.limit, tc.side, tc.edge, 16, nil)
		if applied != tc.applied || !advEdgeSpansEqual(got, tc.want...) {
			t.Errorf("%s: BorderLimitSpans(%q, edge %d, %g) = (%v, %v), want (%v, %v)",
				tc.name, tc.limit, tc.side, tc.edge, got, applied, tc.want, tc.applied)
		}
	}

	// Clip and limit intersect: clip paints [0,20]+[30,100], limit keeps
	// the left 40pt, so only [0,20] and [30,40] survive.
	values := layout.BorderClipStyle{Clip: "20pt 10pt", Limit: "left 40pt"}
	style := layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}

	got, cut := values.SpansForEdge(&style, layout.BorderClipEdgeTop, 100, 40, 16, nil)
	if !cut || !advEdgeSpansEqual(got, layout.BorderClipSpan{From: 0, To: 20}, layout.BorderClipSpan{From: 30, To: 40}) {
		t.Errorf("clip+limit top spans = %v (cut %v), want [0,20] [30,40]", got, cut)
	}

	// No declaration: whole edge, not cut.
	empty := layout.BorderClipStyle{}
	got, cut = empty.SpansForEdge(&style, layout.BorderClipEdgeTop, 100, 40, 16, nil)

	if cut || !advEdgeSpansEqual(got, layout.BorderClipSpan{From: 0, To: 100}) {
		t.Errorf("undeclared top spans = %v (cut %v), want whole edge uncut", got, cut)
	}
}

func advEdgeCheckPhysicalPrecedence(t *testing.T, full layout.BorderClipStyle) {
	t.Helper()

	// Physical longhands win on every edge in every mode.
	for _, style := range []layout.ResolvedStyle{
		{WritingMode: "horizontal-tb", Direction: "ltr"},
		{WritingMode: "horizontal-tb", Direction: "rtl"},
		{WritingMode: "vertical-rl", Direction: "ltr"},
		{WritingMode: "vertical-lr", Direction: "rtl"},
	} {
		want := map[int]string{
			layout.BorderClipEdgeTop: "top", layout.BorderClipEdgeRight: "right",
			layout.BorderClipEdgeBottom: "bottom", layout.BorderClipEdgeLeft: "left",
		}

		for side, wantValue := range want {
			if got := full.ValueForEdge(&style, side); got != wantValue {
				t.Errorf("style %+v edge %d: physical precedence got %q, want %q", style, side, got, wantValue)
			}
		}
	}
}

func advEdgeCheckDirectEdges(t *testing.T) {
	t.Helper()

	// Direct edge mapping, plus the nil-style horizontal ltr default.
	if edge, ok := layout.BorderClipPhysicalEdge(&layout.ResolvedStyle{
		WritingMode: "vertical-rl", Direction: "rtl",
	}, "inline-start"); !ok || edge != layout.BorderClipEdgeBottom {
		t.Errorf("vertical-rl rtl inline-start edge = (%d, %v), want bottom", edge, ok)
	}

	if edge, ok := layout.BorderClipPhysicalEdge(nil, "block-start"); !ok || edge != layout.BorderClipEdgeTop {
		t.Errorf("nil style block-start edge = (%d, %v), want top", edge, ok)
	}

	if _, ok := layout.BorderClipPhysicalEdge(nil, "sideways"); ok {
		t.Error("unknown logical side reported an edge")
	}
}

func advEdgeCheckAxisPrecedence(t *testing.T) {
	t.Helper()

	// Axis shorthand beats border-clip; border-clip is the last resort.
	axisOnly := layout.BorderClipStyle{Clip: "clip", Block: "block", Inline: "inline"}
	ltr := layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}

	if got := axisOnly.ValueForEdge(&ltr, layout.BorderClipEdgeTop); got != "block" {
		t.Errorf("axis top = %q, want block", got)
	}

	if got := axisOnly.ValueForEdge(&ltr, layout.BorderClipEdgeLeft); got != "inline" {
		t.Errorf("axis left = %q, want inline", got)
	}

	clipOnly := layout.BorderClipStyle{Clip: "clip"}
	if got := clipOnly.ValueForEdge(&ltr, layout.BorderClipEdgeRight); got != "clip" {
		t.Errorf("border-clip fallback = %q, want clip", got)
	}

	// A physical `none` overrides the shorthand, as upstream pins.
	override := layout.BorderClipStyle{Clip: "20pt 10pt", Top: advEdgeNone}
	if got := override.ValueForEdge(&ltr, layout.BorderClipEdgeTop); got != advEdgeNone {
		t.Errorf("physical none override = %q, want none", got)
	}

	spans, cut := override.SpansForEdge(&ltr, layout.BorderClipEdgeTop, 100, 40, 16, nil)
	if cut || !advEdgeSpansEqual(spans, layout.BorderClipSpan{From: 0, To: 100}) {
		t.Errorf("none override top spans = %v (cut %v), want whole edge uncut", spans, cut)
	}
}

// Logical-to-physical mapping through the local writing-mode and direction
// map, against horizontal controls, plus the fixed precedence physical >
// logical > axis > border-clip.
func TestPrintBorderClipEdgesLogicalMappingAndPrecedence(t *testing.T) {
	t.Parallel()

	full := layout.BorderClipStyle{
		Clip: "clip", Top: "top", Right: "right", Bottom: "bottom", Left: "left",
		Block: "block", BlockStart: "block-start", BlockEnd: "block-end",
		Inline: "inline", InlineStart: "inline-start", InlineEnd: "inline-end",
	}

	advEdgeCheckPhysicalPrecedence(t, full)

	// Logical longhands (physical cleared) follow the local map.
	cleared := full
	cleared.Top, cleared.Right, cleared.Bottom, cleared.Left = "", "", "", ""

	cases := []struct {
		name  string
		style layout.ResolvedStyle
		want  [4]string // top, right, bottom, left
	}{
		{"horizontal ltr", layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"},
			[4]string{"block-start", "inline-end", "block-end", "inline-start"}},
		{"horizontal rtl", layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "rtl"},
			[4]string{"block-start", "inline-start", "block-end", "inline-end"}},
		{"vertical-rl ltr", layout.ResolvedStyle{WritingMode: "vertical-rl", Direction: "ltr"},
			[4]string{"inline-start", "block-start", "inline-end", "block-end"}},
		{"vertical-lr rtl", layout.ResolvedStyle{WritingMode: "vertical-lr", Direction: "rtl"},
			[4]string{"inline-end", "block-end", "inline-start", "block-start"}},
	}

	for _, tc := range cases {
		for side := range 4 {
			if got := cleared.ValueForEdge(&tc.style, side); got != tc.want[side] {
				t.Errorf("%s edge %d: logical value %q, want %q", tc.name, side, got, tc.want[side])
			}
		}
	}

	advEdgeCheckDirectEdges(t)

	advEdgeCheckAxisPrecedence(t)
}

// Apply dispatch with a recording setter: valid values store their
// normalized form, storage-only initials clear, and malformed values
// store nothing so the earlier winner stands.
type advEdgeRecorder struct {
	stored map[string]string
}

func (rec *advEdgeRecorder) setter(_ *layout.ResolvedStyle, prop, value string) {
	rec.stored[prop] = value
}

func (rec *advEdgeRecorder) reset() {
	rec.stored = map[string]string{}
}

func advEdgeCheckApplyStores(t *testing.T, style *layout.ResolvedStyle, rec *advEdgeRecorder) {
	t.Helper()

	rec.reset()

	if !layout.ApplyBorderClipProps(style, "border-top-clip", "20pt 10pt", rec.setter) {
		t.Fatal("border-top-clip: apply reported not owned")
	}

	if rec.stored["border-top-clip"] != "20pt 10pt" {
		t.Errorf("border-top-clip stored %q, want authored list", rec.stored["border-top-clip"])
	}

	rec.reset()
	layout.ApplyBorderClipProps(style, "border-clip", "NONE", rec.setter)

	if rec.stored["border-clip"] != advEdgeNone {
		t.Errorf("border-clip NONE stored %q, want visible none marker", rec.stored["border-clip"])
	}

	rec.reset()
	layout.ApplyBorderClipProps(style, "border-limit", "all", rec.setter)

	if value, present := rec.stored["border-limit"]; !present || value != "" {
		t.Errorf("border-limit all stored (%q, present %v), want empty initial", value, present)
	}

	rec.reset()
	layout.ApplyBorderClipProps(style, "border-boundary", "Parent", rec.setter)

	if rec.stored["border-boundary"] != "parent" {
		t.Errorf("border-boundary Parent stored %q, want parent", rec.stored["border-boundary"])
	}

	rec.reset()
	layout.ApplyBorderClipProps(style, "border-boundary", advEdgeNone, rec.setter)

	if value, present := rec.stored["border-boundary"]; !present || value != "" {
		t.Errorf("border-boundary none stored (%q, present %v), want empty initial", value, present)
	}
}

func advEdgeCheckApplyShapeMalformed(t *testing.T, style *layout.ResolvedStyle, rec *advEdgeRecorder) {
	t.Helper()

	rec.reset()
	layout.ApplyBorderClipProps(style, "border-shape", "ellipse(50% 50%)", rec.setter)

	if rec.stored["border-shape"] != "ellipse(50% 50%)" {
		t.Errorf("border-shape stored %q, want authored shape", rec.stored["border-shape"])
	}

	rec.reset()
	layout.ApplyBorderClipProps(style, "border-shape", advEdgeNone, rec.setter)

	if value, present := rec.stored["border-shape"]; !present || value != "" {
		t.Errorf("border-shape none stored (%q, present %v), want empty initial", value, present)
	}

	// Malformed later values store nothing for every property class.
	for prop, bogus := range map[string]string{
		"border-clip":            "20pt bogus",
		"border-top-clip":        "-2pt",
		"border-inline-end-clip": "5",
		"border-limit":           "top",
		"border-boundary":        "screen",
		"border-shape":           "circle(4pt",
	} {
		rec.reset()
		layout.ApplyBorderClipProps(style, prop, bogus, rec.setter)

		if len(rec.stored) != 0 {
			t.Errorf("%s malformed %q stored %v, want earlier winner preserved", prop, bogus, rec.stored)
		}
	}
}

func TestPrintBorderClipEdgesApplyMalformedPreserves(t *testing.T) {
	t.Parallel()

	rec := &advEdgeRecorder{}
	style := layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}

	advEdgeCheckApplyStores(t, &style, rec)
	advEdgeCheckApplyShapeMalformed(t, &style, rec)

	// Nil setter validates and drops without storing or panicking.
	layout.ApplyBorderClipProps(&style, "border-clip", "20pt 10pt", nil)

	// Unknown property reports not owned.
	if layout.ApplyBorderClipProps(&style, "border-nope", "20pt", rec.setter) {
		t.Error("unknown property reported owned")
	}

	// Normalization rejects the same malformed set directly.
	for prop, bogus := range map[string]string{
		"border-clip": "bogus", "border-limit": "left", "border-boundary": "screen", "border-shape": "blob(1pt)",
	} {
		if _, ok := layout.NormalizeBorderClipValue(prop, bogus); ok {
			t.Errorf("NormalizeBorderClipValue(%s, %q) accepted, want rejected", prop, bogus)
		}
	}
}

type advEdgePart struct{ x, y, w, h float64 }

func advEdgeCollectParts(got []layout.Op) []advEdgePart {
	var parts []advEdgePart

	for _, op := range got {
		if op.Kind == layout.OpLine {
			parts = append(parts, advEdgePart{op.X, op.Y, op.W, op.H})
		}
	}

	return parts
}

func advEdgeCheckClippedParts(t *testing.T, parts, want []advEdgePart) {
	t.Helper()

	if len(parts) != len(want) {
		t.Fatalf("clipped line parts = %v, want %v", parts, want)
	}

	for idx := range want {
		if !advEdgeClose(parts[idx].x, want[idx].x) || !advEdgeClose(parts[idx].y, want[idx].y) ||
			!advEdgeClose(parts[idx].w, want[idx].w) || !advEdgeClose(parts[idx].h, want[idx].h) {
			t.Errorf("part %d = %+v, want %+v", idx, parts[idx], want[idx])
		}
	}
}

func advEdgeCheckTopOnlyClip(t *testing.T, ops []layout.Op, style *layout.ResolvedStyle) {
	t.Helper()

	// One physical longhand cuts only its own edge.
	topOnly := layout.BorderClipStyle{Top: "20pt 10pt"}
	gotTop := layout.ClipBorderOps(ops, topOnly, style, 10, 10, 100, 40)

	countLines := 0

	for _, op := range gotTop {
		if op.Kind == layout.OpLine {
			countLines++
		}
	}

	if countLines != 6 { // top 2 parts + right, bottom, left, interior
		t.Errorf("top-only clip line count = %d, want 6 ops %v", countLines, gotTop)
	}

	// No declaration: ops returned unchanged (same slice contents).
	plain := layout.ClipBorderOps(ops, layout.BorderClipStyle{}, style, 10, 10, 100, 40)
	if len(plain) != len(ops) {
		t.Errorf("undeclared clip changed op count %d -> %d", len(ops), len(plain))
	}
}

// OpLine clipping on the local op shape: a 100x40 box at (10,10) with
// border-clip: 20pt 10pt cuts the same spans upstream pins, per edge, and
// leaves non-border ops alone. A physical longhand cuts only its edge.
func TestPrintBorderClipEdgesClipBorderOps(t *testing.T) {
	t.Parallel()

	line := func(x, y, w, h float64) layout.Op {
		return layout.Op{Kind: layout.OpLine, X: x, Y: y, W: w, H: h, Width: 3}
	}

	ops := []layout.Op{
		line(10, 10, 100, 0), // top
		line(110, 10, 0, 40), // right
		line(10, 50, 100, 0), // bottom
		line(10, 10, 0, 40),  // left
		line(10, 30, 100, 0), // interior rule, not an edge
		{Kind: layout.OpFillRect, X: 10, Y: 10, W: 100, H: 40},
	}

	style := layout.ResolvedStyle{WritingMode: "horizontal-tb", Direction: "ltr"}
	values := layout.BorderClipStyle{Clip: "20pt 10pt"}
	got := layout.ClipBorderOps(ops, values, &style, 10, 10, 100, 40)

	parts := advEdgeCollectParts(got)

	want := []advEdgePart{
		{10, 10, 20, 0}, {40, 10, 70, 0}, // top
		{110, 10, 0, 20}, {110, 40, 0, 10}, // right
		{10, 50, 20, 0}, {40, 50, 70, 0}, // bottom
		{10, 10, 0, 20}, {10, 40, 0, 10}, // left
		{10, 30, 100, 0}, // interior untouched
	}

	advEdgeCheckClippedParts(t, parts, want)
	advEdgeCheckTopOnlyClip(t, ops, &style)
}

// Border-shape outline geometry: single ellipse and circle trace inside
// the border box, inset returns its rectangle, and the untraced or
// two-shape forms report no outline, matching upstream
// TestBorderShapeEllipsePath scope.
func TestPrintBorderClipEdgesShapeOutline(t *testing.T) {
	t.Parallel()

	advEdgeCheckEllipseOutline(t)
	advEdgeCheckCircleOutline(t)
	advEdgeCheckInsetOutline(t)
	advEdgeCheckUntracedShapes(t)
}

func advEdgeExtents(points []layout.BorderClipPoint) (float64, float64, float64, float64) {
	minX, maxX, minY, maxY := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)

	for _, point := range points {
		minX, maxX = math.Min(minX, point.X), math.Max(maxX, point.X)
		minY, maxY = math.Min(minY, point.Y), math.Max(maxY, point.Y)
	}

	return minX, maxX, minY, maxY
}

func advEdgeCheckEllipseOutline(t *testing.T) {
	t.Helper()

	points, ok := layout.BorderShapeOutline("ellipse(50% 50%)", 16, 10, 10, 100, 60, 1, nil)
	if !ok || len(points) != 72 {
		t.Fatalf("ellipse outline = (%d points, ok %v), want 72 points", len(points), ok)
	}

	if !advEdgeClose(points[0].X, 60) || !advEdgeClose(points[0].Y, 10) {
		t.Errorf("ellipse first point (%g,%g), want top center (60,10)", points[0].X, points[0].Y)
	}

	minX, maxX, minY, maxY := advEdgeExtents(points)

	if !advEdgeClose(minX, 10) || !advEdgeClose(maxX, 110) || !advEdgeClose(minY, 10) || !advEdgeClose(maxY, 70) {
		t.Errorf("ellipse extents x[%g,%g] y[%g,%g], want the 100x60 box at (10,10)", minX, maxX, minY, maxY)
	}
}

func advEdgeCheckCircleOutline(t *testing.T) {
	t.Helper()

	// Circle: equal radii, extents show rx == ry == 20 around the center.
	circle, ok := layout.BorderShapeOutline("circle(20pt)", 16, 10, 10, 100, 60, 1, nil)
	if !ok || len(circle) != 72 {
		t.Fatalf("circle outline = (%d points, ok %v), want 72 points", len(circle), ok)
	}

	cMinX, cMaxX, cMinY, cMaxY := advEdgeExtents(circle)

	if !advEdgeClose(cMaxX-cMinX, 40) || !advEdgeClose(cMaxY-cMinY, 40) {
		t.Errorf("circle extents %gx%g, want 40x40", cMaxX-cMinX, cMaxY-cMinY)
	}
}

func advEdgeCheckInsetOutline(t *testing.T) {
	t.Helper()

	// Inset returns its four corners.
	inset, ok := layout.BorderShapeOutline("inset(10pt)", 16, 10, 10, 100, 60, 1, nil)
	wantInset := []layout.BorderClipPoint{{X: 20, Y: 20}, {X: 100, Y: 20}, {X: 100, Y: 60}, {X: 20, Y: 60}}

	if !ok || len(inset) != len(wantInset) {
		t.Fatalf("inset outline = (%v, ok %v), want %v", inset, ok, wantInset)
	}

	for idx := range wantInset {
		if !advEdgeClose(inset[idx].X, wantInset[idx].X) || !advEdgeClose(inset[idx].Y, wantInset[idx].Y) {
			t.Errorf("inset point %d = (%g,%g), want (%g,%g)",
				idx, inset[idx].X, inset[idx].Y, wantInset[idx].X, wantInset[idx].Y)
		}
	}
}

func advEdgeCheckUntracedShapes(t *testing.T) {
	t.Helper()

	// A geometry-box keyword after the shape reads as the border box.
	if _, ok := layout.BorderShapeOutline("ellipse(50% 50%) border-box", 16, 10, 10, 100, 60, 1, nil); !ok {
		t.Error("ellipse with border-box should trace")
	}

	for _, value := range []string{
		"", advEdgeNone,
		"ellipse(50% 50%) ellipse(40% 40%)", // two-shape band: unpainted upstream
		"polygon(0 0, 10pt 0, 10pt 10pt)",   // validated, not traced
		"path('M0 0L10 10')",                // validated, not traced
		"blob(1pt)",                         // rejected by the validator
	} {
		if _, ok := layout.BorderShapeOutline(value, 16, 10, 10, 100, 60, 1, nil); ok {
			t.Errorf("BorderShapeOutline(%q) traced, want no outline", value)
		}
	}
}

// Border-boundary runs: parent corner curves clipped to the child box,
// against upstream TestBorderBoundaryParentTracesCurve scope. Radii here
// are already inset-reduced, as the paint hook will pass them.
func TestPrintBorderClipEdgesBoundaryRuns(t *testing.T) {
	t.Parallel()

	advEdgeCheckBoundaryTopLeft(t)
	advEdgeCheckBoundaryClear(t)
	advEdgeCheckBoundaryBottomRight(t)
	advEdgeCheckBoundaryUnknown(t)
}

func advEdgeCheckBoundaryTopLeft(t *testing.T) {
	t.Helper()

	// Top-left corner of a 150x60 parent at the origin, curve radii
	// 38x18 inset 2: center (40,20), curve spans x 2..40, y 2..20.
	points, runs := layout.BorderBoundaryRuns(
		0, 0, 0, 150, 60, 38, 18, 2,
		0, 0, 50, 20, nil, nil)

	if len(runs) != 1 || runs[0].Count != 25 {
		t.Fatalf("top-left runs = %v over %d points, want one 25-point run", runs, len(points))
	}

	for _, point := range points {
		if point.X < -0.01 || point.X > 50.01 || point.Y < -0.01 || point.Y > 20.01 {
			t.Errorf("boundary point (%g,%g) leaves the child box", point.X, point.Y)
		}
	}
}

func advEdgeCheckBoundaryClear(t *testing.T) {
	t.Helper()

	// A child clear of the curve gets no run.
	points, runs := layout.BorderBoundaryRuns(
		0, 0, 0, 150, 60, 38, 18, 2,
		100, 30, 50, 20, nil, nil)

	if len(points) != 0 || len(runs) != 0 {
		t.Errorf("clear child boundary = (%v points, %v runs), want none", len(points), len(runs))
	}
}

func advEdgeCheckBoundaryBottomRight(t *testing.T) {
	t.Helper()

	// Bottom-right corner inside a child covering that corner region.
	points, runs := layout.BorderBoundaryRuns(
		2, 0, 0, 150, 60, 38, 18, 2,
		100, 30, 50, 30, nil, nil)

	if len(runs) == 0 {
		t.Fatalf("bottom-right runs = %v, want at least one run", runs)
	}

	for _, point := range points {
		if point.X < 99.99 || point.X > 150.01 || point.Y < 29.99 || point.Y > 60.01 {
			t.Errorf("bottom-right boundary point (%g,%g) outside child", point.X, point.Y)
		}
	}
}

func advEdgeCheckBoundaryUnknown(t *testing.T) {
	t.Helper()

	// An unknown corner traces nothing.
	points, runs := layout.BorderBoundaryRuns(
		7, 0, 0, 150, 60, 38, 18, 2,
		0, 0, 50, 20, nil, nil)

	if len(points) != 0 || len(runs) != 0 {
		t.Errorf("corner 7 boundary = (%v, %v), want none", points, runs)
	}
}

type advEdgePDFClipCase struct {
	name string
	decl string
	want [4][][2]float64 // top, right, bottom, left
}

func advEdgeCheckPDFControl(t *testing.T, control *pdf.PageOps) {
	t.Helper()

	if len(control.Strokes) == 0 || len(control.Fills) == 0 {
		t.Fatalf("control paints no border: strokes %v fills %v", control.Strokes, control.Fills)
	}

	if len(control.Fills) != 1 || !advEdgeClose(control.Fills[0].W, 120) || !advEdgeClose(control.Fills[0].H, 60) {
		t.Fatalf("control fill = %v, want one 120x60 border-box fill", control.Fills)
	}
}

func advEdgeCheckPDFClipCase(t *testing.T, base string, tc advEdgePDFClipCase) {
	t.Helper()

	got := printBoxOps(t, base+tc.decl+"}", "<div></div>", true)

	if len(got.Fills) != 1 || !advEdgeClose(got.Fills[0].W, 120) || !advEdgeClose(got.Fills[0].H, 60) {
		t.Errorf("%s: fill = %v, want the unchanged 120x60 border box", tc.name, got.Fills)
	}

	if spans := advEdgeSpansOf(got); !advEdgeSpansMatch(spans, tc.want) {
		t.Errorf("%s: edge spans [top right bottom left] = %v, want %v", tc.name, spans, tc.want)
	}
}

func advEdgeCheckPDFIdentical(t *testing.T, base string, control *pdf.PageOps) {
	t.Helper()

	// Border-shape paint replacement is wired (see
	// blinkless_border_shape_test.go); border-boundary parent adds runs
	// only inside a rounded parent corner, which this flat fixture lacks,
	// so it and malformed values keep control paint here.
	for _, tc := range []struct {
		name string
		decl string
	}{
		{"border-boundary parent on flat box adds no run", "border-boundary:parent;"},
		{"border-boundary display keeps rect border", "border-boundary:display;"},
		{"malformed clip preserves control paint", "border-clip:bogus;"},
	} {
		got := printBoxOps(t, base+tc.decl+"}", "<div></div>", true)

		if !slices.Equal(got.Strokes, control.Strokes) || !slices.Equal(got.Fills, control.Fills) {
			t.Errorf("%s: paint differs from control\n got strokes %v fills %v\nwant strokes %v fills %v",
				tc.name, got.Strokes, got.Fills, control.Strokes, control.Fills)
		}
	}
}

// PDF controls: the clip and limit declarations are wired through
// prependChrome, so their stroke endpoints move in the PDF. Each case
// renders a 120x60pt border-box div (the upstream fixture shape) against
// the no-declaration control, then reads painted spans per edge in
// points from the edge start (left end for horizontal edges, top end for
// vertical ones). Border-shape ellipse paint has its own PDF cases in
// blinkless_border_shape_test.go; the boundary and malformed cases here
// pin control-identical paint (a malformed clip value must also keep
// control paint because the gate rejects it, so the earlier state
// stands).
func TestPrintBorderClipEdgesPDFControls(t *testing.T) {
	t.Parallel()

	const base = "div{box-sizing:border-box;width:120pt;height:60pt;background:#ffffff;border:3pt solid #ff0000;"

	control := printBoxOps(t, base+"}", "<div></div>", true)
	advEdgeCheckPDFControl(t, control)

	wholeH := [][2]float64{{1.5, 118.5}}
	wholeV := [][2]float64{{1.5, 58.5}}
	cutH := [][2]float64{{1.5, 18.5}, {31.5, 118.5}}
	cutV := [][2]float64{{1.5, 18.5}, {31.5, 58.5}}

	for _, tc := range []advEdgePDFClipCase{
		{"border-clip cuts every edge", "border-clip:20pt 10pt;", [4][][2]float64{cutH, cutV, cutH, cutV}},
		{"border-top-clip cuts top only", "border-top-clip:20pt 10pt;", [4][][2]float64{cutH, wholeV, wholeH, wholeV}},
		{"border-block-clip cuts block edges", "border-block-clip:20pt 10pt;", [4][][2]float64{cutH, wholeV, cutH, wholeV}},
		{"border-inline-start-clip cuts left in ltr", "border-inline-start-clip:20pt 10pt;",
			[4][][2]float64{wholeH, wholeV, wholeH, cutV}},
		{"border-left-clip cuts left only", "border-left-clip:20pt 10pt;", [4][][2]float64{wholeH, wholeV, wholeH, cutV}},
		{"border-right-clip cuts right only", "border-right-clip:20pt 10pt;", [4][][2]float64{wholeH, cutV, wholeH, wholeV}},
		{"border-bottom-clip cuts bottom only", "border-bottom-clip:20pt 10pt;",
			[4][][2]float64{wholeH, wholeV, cutH, wholeV}},
		{"border-block-end-clip cuts bottom in ltr", "border-block-end-clip:20pt 10pt;",
			[4][][2]float64{wholeH, wholeV, cutH, wholeV}},
		{"border-inline-clip cuts inline edges", "border-inline-clip:20pt 10pt;",
			[4][][2]float64{wholeH, cutV, wholeH, cutV}},
		{"border-inline-end-clip cuts right in ltr", "border-inline-end-clip:20pt 10pt;",
			[4][][2]float64{wholeH, cutV, wholeH, wholeV}},
		{"border-limit left keeps 40pt of horizontal edges", "border-limit:left 40pt;",
			[4][][2]float64{{{1.5, 38.5}}, wholeV, {{1.5, 38.5}}, wholeV}},
	} {
		advEdgeCheckPDFClipCase(t, base, tc)
	}

	advEdgeCheckPDFIdentical(t, base, control)

	// Vertical writing: block-start is the right edge in vertical-rl, so
	// border-block-start-clip cuts only the right edge there.
	const vbase = "div{writing-mode:vertical-rl;box-sizing:border-box;width:120pt;height:60pt;" +
		"background:#ffffff;border:3pt solid #ff0000;"

	vgot := printBoxOps(t, vbase+"border-block-start-clip:20pt 10pt;}", "<div></div>", true)
	vwant := [4][][2]float64{wholeH, cutV, wholeH, wholeV}

	if spans := advEdgeSpansOf(vgot); !advEdgeSpansMatch(spans, vwant) {
		t.Errorf("vertical-rl border-block-start-clip: edge spans = %v, want %v", spans, vwant)
	}
}

// advEdgeSpansOf reads painted spans per physical edge ([top, right,
// bottom, left]) from a 120x60 border-box render at the page origin, in
// points from the edge start. Horizontal spans are x ranges; vertical
// spans measure down from the page top.
func advEdgeClassifySegment(seg pdf.StrokeSegment, pageTop float64) (int, [2]float64, bool) {
	horizontal := math.Abs(seg.Y1-seg.Y2) <= 0.01 && math.Abs(seg.X1-seg.X2) > 0.01
	vertical := math.Abs(seg.X1-seg.X2) <= 0.01 && math.Abs(seg.Y1-seg.Y2) > 0.01

	switch {
	case horizontal && math.Abs(seg.Y1-pageTop) <= 2.0:
		return 0, advEdgeSpan(seg.X1, seg.X2), true
	case horizontal:
		return 2, advEdgeSpan(seg.X1, seg.X2), true
	case vertical && seg.X1 > 60:
		return 1, advEdgeSpan(pageTop-seg.Y1, pageTop-seg.Y2), true
	case vertical:
		return 3, advEdgeSpan(pageTop-seg.Y1, pageTop-seg.Y2), true
	default:
		return 0, [2]float64{}, false
	}
}

func advEdgeSortSpans(spans [][2]float64) {
	slices.SortFunc(spans, func(a, b [2]float64) int {
		switch {
		case a[0] < b[0]-0.01:
			return -1
		case a[0] > b[0]+0.01:
			return 1
		default:
			return 0
		}
	})
}

func advEdgeSpansOf(ops *pdf.PageOps) [4][][2]float64 {
	pageTop := ops.MediaBoxes[0][3]

	var out [4][][2]float64

	for _, seg := range ops.Strokes {
		edge, span, ok := advEdgeClassifySegment(seg, pageTop)

		if !ok {
			continue
		}

		out[edge] = append(out[edge], span)
	}

	for idx := range out {
		advEdgeSortSpans(out[idx])
	}

	return out
}

func advEdgeSpan(a, b float64) [2]float64 {
	if a <= b {
		return [2]float64{a, b}
	}

	return [2]float64{b, a}
}

func advEdgeSpansMatch(got, want [4][][2]float64) bool {
	for edge := range want {
		if len(got[edge]) != len(want[edge]) {
			return false
		}

		for idx := range want[edge] {
			if !advEdgeClose(got[edge][idx][0], want[edge][idx][0]) ||
				!advEdgeClose(got[edge][idx][1], want[edge][idx][1]) {
				return false
			}
		}
	}

	return true
}
