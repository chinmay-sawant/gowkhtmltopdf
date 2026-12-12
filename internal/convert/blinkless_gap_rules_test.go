package convert

import (
	"math"
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 102.5.16-102.5.42 row and shorthand gap rules. Upstream
// Blinkless at 12057074894d implements the full store and paint in
// internal/layout/style_gap_rules.go and internal/layout/gap_rules.go
// (segment algorithm line 216, paintGridGapRules line 410, junction
// and span derivation lines 554-744). The local tree now wires all 27
// names through the cascade validator, shorthand expansion, and the
// flat apply store in internal/layout/gap_rules.go, and
// layoutStandardGrid paints inter-row rules via paintGridRowRules.
// These tests pin that helper layer (validator, malformed-preserves
// store, expansion, segment geometry) plus the PDF stroke geometry.
// Two partials remain open: visibility around/all content-edge rules
// are not painted (inter-row gaps only), and grid column rules are
// stored but not painted in grid context.

func gapRuleNear(got, want float64) bool { return math.Abs(got-want) <= 0.011 }

func gapRuleInsetNear(got layout.PrintGapRuleInset, want float64) bool {
	return !got.Percent && !got.OverlapJoin && gapRuleNear(got.Value, want)
}

func gapRuleWantSegments(
	t *testing.T, name string, got, want []layout.PrintGapRuleSegment,
) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("%s: segments %v, want %v", name, got, want)
	}

	for idx := range want {
		if !gapRuleNear(got[idx].Start, want[idx].Start) ||
			!gapRuleNear(got[idx].End, want[idx].End) {
			t.Errorf("%s segment %d = %+v, want %+v", name, idx, got[idx], want[idx])
		}
	}
}

// All 27 names (102.5.16-102.5.42): one valid value and malformed
// values per name. The validator is the cascade gate the integrator
// wires into validCascadeValue; false means the declaration cannot
// win, so a malformed later value preserves the earlier valid winner.
// gapValidatorCase is one validator table row.
type gapValidatorCase struct {
	prop string
	good []string
	bad  []string
}

// gapValidatorCases returns the 27-row validator table.
func gapValidatorCases() []gapValidatorCase {
	return []gapValidatorCase{
		{"row-rule", []string{"3pt solid #c00", "solid", advEdgeNone}, []string{"bogus", "3pt bogus", "solid solid",
			"3pt 4pt"}},
		{"row-rule-break", []string{advEdgeNone, "normal", "intersection"}, []string{"bogus", "none normal", ""}},
		{"row-rule-color", []string{"#00f", "#00f #f00", "auto"}, []string{"bogus", "#00f bogus"}},
		{"row-rule-inset", []string{"10pt", "10pt 4pt", "10pt / 2pt 1pt", "-6pt / 50%"}, []string{"bogus", "auto",
			"1pt 2pt 3pt", "1pt /", "/ 2pt", "1pt / 2pt / 3pt"}},
		{"row-rule-inset-cap", []string{"10pt", "10pt 4pt"}, []string{"1pt 2pt 3pt", "bogus"}},
		{"row-rule-inset-cap-end", []string{"4pt"}, []string{"4pt 5pt", "bogus"}},
		{"row-rule-inset-cap-start", []string{"4pt"}, []string{"4pt 5pt", "bogus"}},
		{"row-rule-inset-end", []string{"overlap-join"}, []string{"auto", "1pt 2pt"}},
		{"row-rule-inset-junction", []string{"2pt 1pt"}, []string{"1pt 2pt 3pt", "bogus"}},
		{"row-rule-inset-junction-end", []string{"2pt"}, []string{"2pt 1pt", "bogus"}},
		{"row-rule-inset-junction-start", []string{"2pt"}, []string{"2pt 1pt", "bogus"}},
		{"row-rule-inset-start", []string{"50%"}, []string{"auto", "1pt 2pt"}},
		{"row-rule-style", []string{"dashed", "solid dashed", "auto"}, []string{"bogus", "double"}},
		{"row-rule-visibility-items", []string{"around"}, []string{"bogus", "around between", "edges"}},
		{"row-rule-width", []string{"thick", "3pt 6pt", "auto"}, []string{"-1pt", "bogus", "10%"}},
		{"rule", []string{"3pt solid #c00"}, []string{"bogus", "3pt bogus"}},
		{"rule-break", []string{advEdgeNone}, []string{"bogus", "none normal"}},
		{"rule-color", []string{"#00f"}, []string{"bogus"}},
		{"rule-inset", []string{"10pt / 2pt"}, []string{"1pt 2pt 3pt", "bogus"}},
		{"rule-inset-cap", []string{"10pt"}, []string{"1pt 2pt 3pt"}},
		{"rule-inset-end", []string{"3pt"}, []string{"3pt 4pt"}},
		{"rule-inset-junction", []string{"overlap-join"}, []string{"1pt 2pt 3pt"}},
		{"rule-inset-start", []string{"5pt"}, []string{"auto"}},
		{"rule-overlap", []string{"column-over-row", "row-over-column"}, []string{"bogus",
			"row-over-column column-over-row"}},
		{"rule-style", []string{"dotted"}, []string{"bogus"}},
		{"rule-visibility-items", []string{"between"}, []string{"bogus", "edges"}},
		{"rule-width", []string{"6pt"}, []string{"-6pt", "bogus"}},
	}
}

func TestPrintGapRuleValidatorsAll27(t *testing.T) {
	t.Parallel()

	cases := gapValidatorCases()

	if len(cases) != 27 {
		t.Fatalf("validator cases = %d, want 27", len(cases))
	}

	for _, tc := range cases {
		for _, good := range tc.good {
			if !layout.ValidPrintGapRuleCascadeValue(tc.prop, good) {
				t.Errorf("%s: %q rejected, want accepted", tc.prop, good)
			}
		}

		for _, bad := range tc.bad {
			if layout.ValidPrintGapRuleCascadeValue(tc.prop, bad) {
				t.Errorf("%s: %q accepted, want rejected", tc.prop, bad)
			}
		}
	}

	// var() and CSS-wide keywords pass the gate unchanged, like the
	// other family validators.
	if !layout.ValidPrintGapRuleCascadeValue("row-rule-width", "var(--w)") ||
		!layout.ValidPrintGapRuleCascadeValue("row-rule-inset", "initial") {
		t.Error("var() / initial must pass the gate")
	}

	// Column-rule longhands are the other family's gate, not this one.
	if !layout.ValidPrintGapRuleCascadeValue("column-rule-width", "bogus") {
		t.Error("column-rule-width must pass through this validator untouched")
	}
}

func TestPrintGapRuleInsetParsing(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		value string
		want  layout.PrintGapRuleInset
		ok    bool
	}{
		{"10pt", layout.PrintGapRuleInset{Value: 10}, true},
		{"-6pt", layout.PrintGapRuleInset{Value: -6}, true},
		{"50%", layout.PrintGapRuleInset{Value: 50, Percent: true}, true},
		{"overlap-join", layout.PrintGapRuleInset{OverlapJoin: true}, true},
		{"OVERLAP-JOIN", layout.PrintGapRuleInset{OverlapJoin: true}, true},
		{"auto", layout.PrintGapRuleInset{}, false},
		{"inherit", layout.PrintGapRuleInset{}, false},
		{"initial", layout.PrintGapRuleInset{}, false},
		{"bogus", layout.PrintGapRuleInset{}, false},
		{"", layout.PrintGapRuleInset{}, false},
	} {
		got, ok := layout.ParsePrintGapRuleInset(tc.value, 12)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParsePrintGapRuleInset(%q) = (%+v, %v), want (%+v, %v)",
				tc.value, got, ok, tc.want, tc.ok)
		}
	}
}

// Malformed preserves the earlier winner at the store layer too: apply
// a good value, then a bad one, and the state is byte-identical.
func TestPrintGapRuleMalformedPreservesEarlier(t *testing.T) {
	t.Parallel()

	blue := [3]float64{0, 0, 1}

	cases := []struct {
		prop string
		good string
		bad  string
	}{
		{"row-rule", "3pt solid #c00", "bogus"},
		{"row-rule-break", "intersection", "bogus"},
		{"row-rule-color", "#00f", "bogus"},
		{"row-rule-inset", "10pt / 2pt", "1pt / bogus"},
		{"row-rule-inset-cap", "10pt 4pt", "1pt 2pt 3pt"},
		{"row-rule-inset-cap-end", "4pt", "auto"},
		{"row-rule-inset-cap-start", "4pt", "bogus"},
		{"row-rule-inset-end", "5pt", "auto"},
		{"row-rule-inset-junction", "2pt 1pt", "bogus"},
		{"row-rule-inset-junction-end", "2pt", "bogus"},
		{"row-rule-inset-junction-start", "2pt", "bogus"},
		{"row-rule-inset-start", "5pt", "auto"},
		{"row-rule-style", "dashed", "bogus"},
		{"row-rule-visibility-items", "around", "bogus"},
		{"row-rule-width", "4pt", "-100pt"},
		{"rule", "3pt solid #c00", "bogus"},
		{"rule-break", advEdgeNone, "bogus"},
		{"rule-color", "#00f", "bogus"},
		{"rule-inset", "10pt / 2pt", "1pt / bogus"},
		{"rule-inset-cap", "10pt", "bogus"},
		{"rule-inset-end", "3pt", "auto"},
		{"rule-inset-junction", "overlap-join", "1pt 2pt 3pt"},
		{"rule-inset-start", "5pt", "auto"},
		{"rule-overlap", "column-over-row", "bogus"},
		{"rule-style", "dotted", "bogus"},
		{"rule-visibility-items", "between", "bogus"},
		{"rule-width", "6pt", "-100pt"},
	}

	if len(cases) != 27 {
		t.Fatalf("malformed cases = %d, want 27", len(cases))
	}

	for _, tc := range cases {
		state := layout.DefaultPrintRowRuleState(blue)
		if !layout.ApplyPrintRowRuleValue(&state, tc.prop, tc.good, 12, blue) {
			t.Fatalf("%s: good value %q not owned", tc.prop, tc.good)
		}

		before := state

		if !layout.ApplyPrintRowRuleValue(&state, tc.prop, tc.bad, 12, blue) {
			t.Errorf("%s: bad value %q not owned", tc.prop, tc.bad)
		}

		if state != before {
			t.Errorf("%s: bad %q changed state %+v, want %+v preserved",
				tc.prop, tc.bad, state, before)
		}
	}
}

func TestPrintGapRuleApplySemantics(t *testing.T) {
	t.Parallel()

	blue := [3]float64{0, 0, 1}
	red := [3]float64{0.8, 0, 0}

	// Shorthand stores all three pieces; a later shorthand that omits
	// pieces resets them to medium / none / currentColor.
	state := layout.DefaultPrintRowRuleState(blue)
	layout.ApplyPrintRowRuleValue(&state, "row-rule", "3pt solid #c00", 12, blue)

	if !gapRuleNear(state.Width, 3) || state.Style != "solid" || state.Color != red || !state.ColorSet {
		t.Errorf("row-rule shorthand = %+v, want 3pt solid %v set", state, red)
	}

	layout.ApplyPrintRowRuleValue(&state, "row-rule", "solid", 12, blue)

	if !gapRuleNear(state.Width, 2.25) || state.Style != "solid" ||
		state.Color != blue || !state.ColorSet {
		t.Errorf("row-rule:solid reset = %+v, want medium 2.25pt solid currentColor", state)
	}

	gapRuleCheckApplyLists(t, state, blue)
}

// gapRuleCheckApplyLists pins the list and auto longhand values
// applied on top of the shorthand state.
func gapRuleCheckApplyLists(t *testing.T, state layout.PrintRowRuleState, blue [3]float64) {
	t.Helper()

	// Lists keep the first item, which is the item the painter uses.
	layout.ApplyPrintRowRuleValue(&state, "row-rule-width", "3pt 6pt", 12, blue)

	if !gapRuleNear(state.Width, 3) {
		t.Errorf("width list = %.3f, want first item 3pt", state.Width)
	}

	layout.ApplyPrintRowRuleValue(&state, "row-rule-color", "auto", 12, blue)

	if state.Color != blue || !state.ColorSet {
		t.Errorf("color auto = %v set=%v, want currentColor %v set", state.Color, state.ColorSet, blue)
	}

	layout.ApplyPrintRowRuleValue(&state, "row-rule-style", "auto", 12, blue)

	if state.Style != advEdgeNone || state.Paints() {
		t.Errorf("style auto = %q paints=%v, want none not painting", state.Style, state.Paints())
	}
}

// gapRuleApplyInset applies one inset property on a default state.
func gapRuleApplyInset(blue [3]float64, prop, value string) layout.PrintRowRuleState {
	state := layout.DefaultPrintRowRuleState(blue)
	layout.ApplyPrintRowRuleValue(&state, prop, value, 12, blue)

	return state
}

func gapRuleInsetCopiedBad(s layout.PrintRowRuleState) bool {
	return !gapRuleInsetNear(s.CapStart, 10) || !gapRuleInsetNear(s.CapEnd, 4) ||
		!gapRuleInsetNear(s.JunctionStart, 10) || !gapRuleInsetNear(s.JunctionEnd, 4)
}

func gapRuleInsetBothBad(s layout.PrintRowRuleState) bool {
	return !gapRuleInsetNear(s.CapStart, 10) || !gapRuleInsetNear(s.CapEnd, 10) ||
		!gapRuleInsetNear(s.JunctionStart, 2) || !gapRuleInsetNear(s.JunctionEnd, 1)
}

func gapRuleInsetSidedBad(s layout.PrintRowRuleState) bool {
	return !gapRuleInsetNear(s.CapStart, 5) || !gapRuleInsetNear(s.JunctionStart, 5) ||
		!gapRuleInsetNear(s.CapEnd, 0) || !gapRuleInsetNear(s.JunctionEnd, 0)
}

func gapRuleInsetCapsBad(s layout.PrintRowRuleState) bool {
	return !gapRuleInsetNear(s.CapStart, 3) || !gapRuleInsetNear(s.CapEnd, 3) ||
		!gapRuleInsetNear(s.JunctionStart, 0)
}

func gapRuleInsetJoinedBad(s layout.PrintRowRuleState) bool {
	return !s.JunctionStart.OverlapJoin || !s.JunctionEnd.OverlapJoin || s.CapStart.OverlapJoin
}

func gapRuleInsetMixedBad(s layout.PrintRowRuleState) bool {
	return !gapRuleInsetNear(s.CapStart, -6) || !s.JunctionStart.Percent ||
		!gapRuleNear(s.JunctionStart.Value, 50)
}

func TestPrintGapRuleInsetCopySemantics(t *testing.T) {
	t.Parallel()

	blue := [3]float64{0, 0, 1}

	// row-rule-inset: 10pt 4pt copies each cap half to its junction half.
	copied := gapRuleApplyInset(blue, "row-rule-inset", "10pt 4pt")
	if gapRuleInsetCopiedBad(copied) {
		t.Errorf("row-rule-inset copy = %+v, want cap 10/4 copied to junction", copied.Insets())
	}

	// rule-inset: 10pt / 2pt 1pt sets the row half with distinct junction values.
	both := gapRuleApplyInset(blue, "rule-inset", "10pt / 2pt 1pt")
	if gapRuleInsetBothBad(both) {
		t.Errorf("rule-inset = %+v, want cap 10/10 junction 2/1", both.Insets())
	}

	// row-rule-inset-start sets the start cap and junction only.
	sided := gapRuleApplyInset(blue, "row-rule-inset-start", "5pt")
	if gapRuleInsetSidedBad(sided) {
		t.Errorf("row-rule-inset-start = %+v, want only start cap+junction 5pt", sided.Insets())
	}

	// row-rule-inset-cap sets only the caps.
	caps := gapRuleApplyInset(blue, "row-rule-inset-cap", "3pt")
	if gapRuleInsetCapsBad(caps) {
		t.Errorf("row-rule-inset-cap = %+v, want caps 3pt junction 0", caps.Insets())
	}

	// overlap-join and negative length / percent survive storage.
	joined := gapRuleApplyInset(blue, "rule-inset-junction", "overlap-join")
	if gapRuleInsetJoinedBad(joined) {
		t.Errorf("rule-inset-junction overlap-join = %+v, want junction halves only", joined.Insets())
	}

	mixed := gapRuleApplyInset(blue, "row-rule-inset", "-6pt / 50%")
	if gapRuleInsetMixedBad(mixed) {
		t.Errorf("row-rule-inset -6pt/50%% = %+v, want cap -6 junction 50%%", mixed.Insets())
	}
}

func TestPrintGapRuleExpansion(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		prop  string
		value string
		want  []layout.PrintGapRuleDecl
	}{
		{
			"row-rule resets omitted pieces", "row-rule", "solid",
			[]layout.PrintGapRuleDecl{
				{Prop: "row-rule-width", Val: "medium"},
				{Prop: "row-rule-style", Val: "solid"},
				{Prop: "row-rule-color", Val: "currentColor"},
			},
		},
		{
			"rule duplicates to both axes", "rule", "3pt solid #c00",
			[]layout.PrintGapRuleDecl{
				{Prop: "column-rule", Val: "3pt solid #c00"},
				{Prop: "row-rule", Val: "3pt solid #c00"},
			},
		},
		{
			"rule-width duplicates", "rule-width", "6pt",
			[]layout.PrintGapRuleDecl{
				{Prop: "column-rule-width", Val: "6pt"},
				{Prop: "row-rule-width", Val: "6pt"},
			},
		},
		{
			"row-rule-inset slash", "row-rule-inset", "10pt 4pt / 2pt",
			[]layout.PrintGapRuleDecl{
				{Prop: "row-rule-inset-cap-start", Val: "10pt"},
				{Prop: "row-rule-inset-cap-end", Val: "4pt"},
				{Prop: "row-rule-inset-junction-start", Val: "2pt"},
				{Prop: "row-rule-inset-junction-end", Val: "2pt"},
			},
		},
		{
			"rule-inset-start both axes", "rule-inset-start", "5pt",
			[]layout.PrintGapRuleDecl{
				{Prop: "row-rule-inset-cap-start", Val: "5pt"},
				{Prop: "row-rule-inset-junction-start", Val: "5pt"},
				{Prop: "column-rule-inset-cap-start", Val: "5pt"},
				{Prop: "column-rule-inset-junction-start", Val: "5pt"},
			},
		},
	} {
		got, ok := layout.ExpandPrintGapRuleDeclaration(tc.prop, tc.value)
		if !ok || !slices.Equal(got, tc.want) {
			t.Errorf("%s: Expand(%s, %q) = (%v, %v), want %v",
				tc.name, tc.prop, tc.value, got, ok, tc.want)
		}
	}

	if _, ok := layout.ExpandPrintGapRuleDeclaration("row-rule-inset", "1pt 2pt 3pt"); ok {
		t.Error("malformed row-rule-inset expanded, want ok=false")
	}
}

// A cell spanning across the row gap interrupts the rule: the segment
// under the spanning cell (x 0..100) is dropped and only the clear
// piece (120..220) paints. break none ignores the span.
func TestPrintGapRuleSegmentsSpanningCell(t *testing.T) {
	t.Parallel()

	cells := []layout.PrintGapRuleCell{
		{Row: 0, Col: 0, RowSpan: 2, ColSpan: 1},
		{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1},
		{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1},
	}

	cols := []float64{100, 100}

	junctions := layout.PrintGridRowGapJunctions(cells, cols, 20, 0, 0)
	if len(junctions) != 1 || !gapRuleNear(junctions[0].Start, 100) ||
		!gapRuleNear(junctions[0].End, 120) || junctions[0].Flanked {
		t.Fatalf("junctions %v, want one unflanked junction at 100..120", junctions)
	}

	spans := layout.PrintGridRowGapSpans(cells, cols, 20, 0, 0)
	if len(spans) != 1 || !gapRuleNear(spans[0].Start, 0) || !gapRuleNear(spans[0].End, 100) {
		t.Fatalf("spans %v, want the spanning cell at 0..100", spans)
	}

	zero := layout.PrintGapRuleInsets{}

	gapRuleWantSegments(t, "normal break interrupted",
		layout.PrintGapRuleSegments(0, 220, zero, "normal", junctions, spans, 0, 1),
		[]layout.PrintGapRuleSegment{{Start: 120, End: 220}})

	gapRuleWantSegments(t, "intersection break interrupted",
		layout.PrintGapRuleSegments(0, 220, zero, "intersection", junctions, spans, 0, 1),
		[]layout.PrintGapRuleSegment{{Start: 120, End: 220}})

	gapRuleWantSegments(t, "none break paints through the span",
		layout.PrintGapRuleSegments(0, 220, zero, advEdgeNone, junctions, spans, 0, 1),
		[]layout.PrintGapRuleSegment{{Start: 0, End: 220}})
}

// Junction priority and merging: with no spans, normal break merges
// across the junction; intersection break stops at an unflanked
// junction and applies the junction insets there; a flanked junction
// merges again under intersection.
func TestPrintGapRuleSegmentsJunctions(t *testing.T) {
	t.Parallel()

	junction := layout.PrintGapRuleJunction{Start: 100, End: 120, CrossSize: 20}
	zero := layout.PrintGapRuleInsets{}

	gapRuleWantSegments(t, "normal merges across junction",
		layout.PrintGapRuleSegments(0, 220, zero, "normal",
			[]layout.PrintGapRuleJunction{junction}, nil, 0, 1),
		[]layout.PrintGapRuleSegment{{Start: 0, End: 220}})

	gapRuleWantSegments(t, "intersection stops at unflanked junction",
		layout.PrintGapRuleSegments(0, 220, zero, "intersection",
			[]layout.PrintGapRuleJunction{junction}, nil, 0, 1),
		[]layout.PrintGapRuleSegment{{Start: 0, End: 100}, {Start: 120, End: 220}})

	flanked := junction
	flanked.Flanked = true

	gapRuleWantSegments(t, "intersection merges across flanked junction",
		layout.PrintGapRuleSegments(0, 220, zero, "intersection",
			[]layout.PrintGapRuleJunction{flanked}, nil, 0, 1),
		[]layout.PrintGapRuleSegment{{Start: 0, End: 220}})

	// Junction insets: end-side 7pt pulls the first segment back to
	// 93; start-side 5pt pushes the second to 125.
	inset := layout.PrintGapRuleInsets{
		JunctionStart: layout.PrintGapRuleInset{Value: 5},
		JunctionEnd:   layout.PrintGapRuleInset{Value: 7},
	}

	gapRuleWantSegments(t, "junction insets at the break",
		layout.PrintGapRuleSegments(0, 220, inset, "intersection",
			[]layout.PrintGapRuleJunction{junction}, nil, 0, 1),
		[]layout.PrintGapRuleSegment{{Start: 0, End: 93}, {Start: 125, End: 220}})

	// Percent junction insets resolve against the crossing gap (20pt):
	// 50% is 10pt from each junction edge.
	percent := layout.PrintGapRuleInsets{
		JunctionStart: layout.PrintGapRuleInset{Value: 50, Percent: true},
		JunctionEnd:   layout.PrintGapRuleInset{Value: 50, Percent: true},
	}

	gapRuleWantSegments(t, "percent junction insets",
		layout.PrintGapRuleSegments(0, 220, percent, "intersection",
			[]layout.PrintGapRuleJunction{junction}, nil, 0, 1),
		[]layout.PrintGapRuleSegment{{Start: 0, End: 90}, {Start: 130, End: 220}})

	// overlap-join extends both pieces into the junction by half the
	// crossing gap plus half the crossing rule width: 10 + 2 = 12pt,
	// so the pieces overlap between 108 and 112 and the paint order
	// (rule-overlap) decides the crossing.
	join := layout.PrintGapRuleInsets{
		JunctionStart: layout.PrintGapRuleInset{OverlapJoin: true},
		JunctionEnd:   layout.PrintGapRuleInset{OverlapJoin: true},
	}

	gapRuleWantSegments(t, "overlap-join extends into the junction",
		layout.PrintGapRuleSegments(0, 220, join, "intersection",
			[]layout.PrintGapRuleJunction{junction}, nil, 4, 1),
		[]layout.PrintGapRuleSegment{{Start: 0, End: 112}, {Start: 108, End: 220}})
}

// Cap insets shorten or extend the ends at the content bounds;
// percent and overlap-join at a cap resolve to zero offset (upstream
// rule). The callback form must collect the same segments as the
// slice form.
func TestPrintGapRuleSegmentsCapInsets(t *testing.T) {
	t.Parallel()

	control := layout.PrintGapRuleSegments(0, 220, layout.PrintGapRuleInsets{}, "normal", nil, nil, 0, 1)
	gapRuleWantSegments(t, "control", control, []layout.PrintGapRuleSegment{{Start: 0, End: 220}})

	short := layout.PrintGapRuleInsets{
		CapStart: layout.PrintGapRuleInset{Value: 10},
		CapEnd:   layout.PrintGapRuleInset{Value: 30},
	}

	gapRuleWantSegments(t, "cap insets shorten",
		layout.PrintGapRuleSegments(0, 220, short, "normal", nil, nil, 0, 1),
		[]layout.PrintGapRuleSegment{{Start: 10, End: 190}})

	extend := layout.PrintGapRuleInsets{
		CapStart: layout.PrintGapRuleInset{Value: -5},
		CapEnd:   layout.PrintGapRuleInset{Value: -15},
	}

	gapRuleWantSegments(t, "negative cap insets extend",
		layout.PrintGapRuleSegments(0, 220, extend, "normal", nil, nil, 0, 1),
		[]layout.PrintGapRuleSegment{{Start: -5, End: 235}})

	atCap := layout.PrintGapRuleInsets{
		CapStart: layout.PrintGapRuleInset{Value: 50, Percent: true},
		CapEnd:   layout.PrintGapRuleInset{OverlapJoin: true},
	}

	gapRuleWantSegments(t, "percent and overlap-join resolve to zero at caps",
		layout.PrintGapRuleSegments(0, 220, atCap, "normal", nil, nil, 4, 1),
		[]layout.PrintGapRuleSegment{{Start: 0, End: 220}})

	var collected []layout.PrintGapRuleSegment

	layout.ForEachPrintGapRuleSegment(0, 220, short, "normal", nil, nil, 0, 1,
		func(segment layout.PrintGapRuleSegment) {
			collected = append(collected, segment)
		})

	gapRuleWantSegments(t, "callback matches slice form", collected,
		layout.PrintGapRuleSegments(0, 220, short, "normal", nil, nil, 0, 1))

	if !layout.PrintGapRuleColumnPaintedLast("column-over-row") ||
		layout.PrintGapRuleColumnPaintedLast("row-over-column") ||
		layout.PrintGapRuleColumnPaintedLast("") {
		t.Error("rule-overlap priority: only column-over-row paints the column last")
	}

	if !layout.PrintGapRulePaintsAround("around") || !layout.PrintGapRulePaintsAround("all") ||
		layout.PrintGapRulePaintsAround("between") || layout.PrintGapRulePaintsAround("normal") {
		t.Error("visibility around/all must paint the content edges")
	}

	if !gapRuleNear(layout.PrintRowRuleCenter(30, 20), 40) {
		t.Error("row rule centerline must sit mid-gap")
	}
}

// PDF control: a wrapped grid with a spanning cell and a large row
// gap. The fills pin the gap geometry the segment math reads (spanning
// cell 80pt tall across the 20pt row gap). With break left at its
// normal default the spanning cell interrupts the rule, so only the
// clear piece beside the lower cells paints, centered in the gap.
func TestPrintGapRulePDFControlGeometry(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="a"></div><div class="b"></div><div class="c"></div></div>`

	base := ".g{display:grid;width:220pt;grid-template-columns:100pt 100pt;" +
		"grid-template-rows:30pt 30pt;column-gap:20pt;row-gap:20pt}" +
		".a{background:#f00;grid-row:span 2}.b{background:#0f0}.c{background:#00f}"

	control := gridOps(t, base, body)
	checkGridRect(t, "control spanning a", control, gridFillByColor(t, control, gridRed()), 0, 0, 100, 80)
	checkGridRect(t, "control b", control, gridFillByColor(t, control, gridGreen()), 120, 0, 100, 30)
	checkGridRect(t, "control c below row gap", control, gridFillByColor(t, control, gridBlue()), 120, 50, 100, 30)

	changed := gridOps(t, base+".g{row-rule:3pt solid #c00}", body)
	checkGridRect(t, "changed spanning a", changed, gridFillByColor(t, changed, gridRed()), 0, 0, 100, 80)
	checkGridRect(t, "changed b", changed, gridFillByColor(t, changed, gridGreen()), 120, 0, 100, 30)
	checkGridRect(t, "changed c below row gap", changed, gridFillByColor(t, changed, gridBlue()), 120, 50, 100, 30)

	if !slices.Equal(changed.Fills, control.Fills) {
		t.Errorf("row-rule changed fills %v, want identical to control %v", changed.Fills, control.Fills)
	}

	redRule := [3]float64{0.8, 0, 0}

	var redStrokes []pdf.StrokeSegment

	for _, stroke := range changed.Strokes {
		if stroke.Color == redRule {
			redStrokes = append(redStrokes, stroke)
		}
	}

	if len(redStrokes) != 1 {
		t.Fatalf("red row-rule strokes %v, want one clear piece beside the spanning cell", redStrokes)
	}

	stroke := redStrokes[0]
	wantY := changed.MediaBoxes[0][3] - 40

	if !gridNear(stroke.X1, 120) || !gridNear(stroke.X2, 220) ||
		!gridNear(stroke.Y1, wantY) || !gridNear(stroke.Y2, wantY) ||
		!gridNear(stroke.Width, 3) {
		t.Errorf("red row-rule stroke %+v, want x 120..220 at y %.2f width 3 centered in the 30..50 gap", stroke, wantY)
	}
}

// gapRuleHorizontal returns every horizontal stroke (Y1 == Y2) in ops.
func gapRuleHorizontal(ops *pdf.PageOps) []pdf.StrokeSegment {
	var found []pdf.StrokeSegment

	for _, stroke := range ops.Strokes {
		if gridNear(stroke.Y1, stroke.Y2) && !gridNear(stroke.X1, stroke.X2) {
			found = append(found, stroke)
		}
	}

	return found
}

// PDF row rule: a simple two-row grid with no spanning cell. The red
// stroke must sit centered in the row gap (layout y 30..50, center 40)
// and span the full content width. The none-style control paints no
// stroke. Visibility around/all edge painting and grid column-rule
// paint are not covered here; both remain partial (see file header).
func TestPrintGapRulePDFRowRuleCentered(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="a"></div><div class="b"></div><div class="c"></div><div class="d"></div><` +
		`/div>`

	base := ".g{display:grid;width:220pt;grid-template-columns:100pt 100pt;" +
		"grid-template-rows:30pt 30pt;column-gap:20pt;row-gap:20pt}" +
		".a{background:#f00}.b{background:#0f0}.c{background:#00f}.d{background:#ff0}"

	ops := gridOps(t, base+".g{row-rule:3pt solid #ff0000}", body)
	checkGridRect(t, "top-left a", ops, gridFillByColor(t, ops, gridRed()), 0, 0, 100, 30)
	checkGridRect(t, "bottom-left c below gap", ops, gridFillByColor(t, ops, gridBlue()), 0, 50, 100, 30)

	redRule := [3]float64{1, 0, 0}

	var found []pdf.StrokeSegment

	for _, stroke := range gapRuleHorizontal(ops) {
		if stroke.Color == redRule {
			found = append(found, stroke)
		}
	}

	if len(found) != 1 {
		t.Fatalf("red row-rule strokes %v, want one full-width stroke centered in the gap", found)
	}

	stroke := found[0]
	wantY := ops.MediaBoxes[0][3] - 40

	if !gridNear(stroke.X1, 0) || !gridNear(stroke.X2, 220) ||
		!gridNear(stroke.Y1, wantY) || !gridNear(stroke.Y2, wantY) ||
		!gridNear(stroke.Width, 3) {
		t.Errorf("red row-rule stroke %+v, want x 0..220 at y %.2f width 3 centered in the 30..50 gap", stroke, wantY)
	}

	gapRuleCheckNoneRowRule(t, base, body, redRule)
}

// gapRuleCheckNoneRowRule pins the none-style row-rule control: no stroke.
func gapRuleCheckNoneRowRule(t *testing.T, base, body string, redRule [3]float64) {
	t.Helper()

	none := gridOps(t, base+".g{row-rule:3pt none #ff0000}", body)

	for _, stroke := range gapRuleHorizontal(none) {
		if stroke.Color == redRule {
			t.Errorf("none-style row rule painted %+v, want no stroke", stroke)
		}
	}
}
