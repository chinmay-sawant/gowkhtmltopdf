package convert

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
)

const namedFlowStory = "story"

// Phase 102.7 named flows and wrapping (rows 102.7.1 to 102.7.12).
// Upstream Blinkless at 12057074894d has real consumers for flow-from,
// flow-into, region-fragment (named_flow.go), wrap-before, wrap-after
// and wrap-inside (wrap_break.go), wrap-flow and wrap-through
// (exclusion.go), flow-tolerance (masonry_tolerance.go) and continue
// (continue_clamp.go). box-snap is upstream storage only
// (declared_fields.go, declared_draft.go) and copy-into is upstream
// storage plus an outline export (frag_outline.go), not a flow layout
// consumer. Locally none of the 12 names has a style field, cascade
// route or layout consumer yet, so no declaration here changes a PDF:
// the planner tests pin fragment order, deliberate copies, overflow
// termination and cycle recovery in the reference layer
// internal/layout/named_flows.go, and the PDF test pins the current
// no-effect invariant. Every row stays Open until the integrator
// wires the store, gate, apply and layout hooks listed in that file.

func namedFlowNumberedBlocks(heights ...float64) []layout.NamedFlowBlock {
	blocks := make([]layout.NamedFlowBlock, 0, len(heights))

	for idx, height := range heights {
		blocks = append(blocks, layout.NamedFlowBlock{
			ID:     string(rune('1' + idx)),
			Flow:   namedFlowStory,
			Height: height,
		})
	}

	return blocks
}

func namedFlowCheckFragments(t *testing.T, got, want []layout.NamedFlowFragment) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("fragments = %v, want %v", got, want)
	}

	for idx := range want {
		gotFrag, wantFrag := got[idx], want[idx]
		if gotFrag.Block != wantFrag.Block || gotFrag.Piece != wantFrag.Piece ||
			gotFrag.Region != wantFrag.Region || math.Abs(gotFrag.Height-wantFrag.Height) > 1e-9 {
			t.Errorf("fragment %d = %+v, want %+v", idx, gotFrag, wantFrag)
		}
	}
}

// All 12 names (102.7.1 to 102.7.12): one valid value and malformed
// values per name against the cascade gate. A false return means the
// declaration cannot win, so a malformed later value preserves the
// earlier valid winner once the gate is wired in.
func TestPrintNamedFlowValidatorsAll12(t *testing.T) {
	t.Parallel()

	cases := []struct {
		prop string
		good string
		bad  []string
	}{
		{"box-snap", "center", []string{"middle", "", "block", "center baseline"}},
		{"continue", "discard", []string{"scroll", "auto", "", "discard collapse"}},
		{"copy-into", "title content, id attr(data-x)", []string{
			"title", "title bogus", "none content", "2bad content", "title attr()",
			"title content,", "a content, b content, c content, d content, " +
				"e content, f content, g content, h content, i content",
		}},
		{"flow-from", namedFlowStory, []string{"2bad", "story element", "", "none story", "default"}},
		{"flow-into", "story element", []string{"story bogus", "story element content", "default", "none element", ""}},
		{"flow-tolerance", "8px", []string{"-8px", "8%", "8px 9px", "wide", ""}},
		{"region-fragment", "break", []string{"split", "auto break", ""}},
		{"wrap-after", "avoid-line", []string{"often", "avoid line", ""}},
		{"wrap-before", "line", []string{"banana", "line flex", ""}},
		{"wrap-flow", "both", []string{"around", "both start", ""}},
		{"wrap-inside", "avoid", []string{"inside", "often", ""}},
		{"wrap-through", "none", []string{"through", "wrap none", ""}},
	}

	if len(cases) != 12 {
		t.Fatalf("validator table has %d rows, want 12", len(cases))
	}

	for _, tc := range cases {
		if !layout.ValidNamedFlowCascadeValue(tc.prop, tc.good) {
			t.Errorf("%s: valid value %q rejected", tc.prop, tc.good)
		}

		for _, bad := range tc.bad {
			if layout.ValidNamedFlowCascadeValue(tc.prop, bad) {
				t.Errorf("%s: malformed value %q accepted, want rejected so the earlier winner stands",
					tc.prop, bad)
			}
		}
	}

	for _, value := range []string{"var(--flow)", "initial", "inherit", "unset"} {
		if !layout.ValidNamedFlowCascadeValue("flow-into", value) {
			t.Errorf("flow-into: %q should pass the gate", value)
		}
	}

	if !layout.ValidNamedFlowCascadeValue("not-a-flow-prop", "bogus") {
		t.Error("unknown property should pass the named-flow gate")
	}
}

// namedFlowParseCase is one parser table row.
type namedFlowParseCase struct {
	parse func(string) (string, bool)
	value string
	want  string
	ok    bool
}

// namedFlowCheckParseIntoLoops pins the reset and rejected
// ParseFlowIntoValue inputs.
func namedFlowCheckParseIntoLoops(t *testing.T) {
	t.Helper()

	for _, value := range []string{"none", "initial"} {
		if ident, element, ok := layout.ParseFlowIntoValue(value); !ok || ident != "" || element {
			t.Errorf("ParseFlowIntoValue(%q) = %q/%v/%v, want empty reset ok", value, ident, element, ok)
		}
	}

	for _, value := range []string{"2bad", "default", "story element extra", ""} {
		if _, _, ok := layout.ParseFlowIntoValue(value); ok {
			t.Errorf("ParseFlowIntoValue(%q) accepted, want rejected", value)
		}
	}
}

// namedFlowCheckParseFrom pins the ParseFlowFromValue cases.
func namedFlowCheckParseFrom(t *testing.T) {
	t.Helper()

	if ident, ok := layout.ParseFlowFromValue(" region-a "); !ok || ident != "region-a" {
		t.Errorf("ParseFlowFromValue(region-a) = %q/%v, want region-a/true", ident, ok)
	}

	for _, value := range []string{"none", "inherit"} {
		if ident, ok := layout.ParseFlowFromValue(value); !ok || ident != "" {
			t.Errorf("ParseFlowFromValue(%q) = %q/%v, want empty reset ok", value, ident, ok)
		}
	}

	if _, ok := layout.ParseFlowFromValue("a b"); ok {
		t.Error("ParseFlowFromValue with two idents accepted, want rejected")
	}
}

// namedFlowCheckParseTable pins one generic parser table.
func namedFlowCheckParseTable(t *testing.T, cases []namedFlowParseCase) {
	t.Helper()

	for _, tc := range cases {
		got, ok := tc.parse(tc.value)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("parse(%q) = %q/%v, want %q/%v", tc.value, got, ok, tc.want, tc.ok)
		}
	}
}

func TestPrintNamedFlowParsers(t *testing.T) {
	t.Parallel()

	if ident, element, ok := layout.ParseFlowIntoValue("story element"); !ok || ident != namedFlowStory || !element {
		t.Errorf("ParseFlowIntoValue(story element) = %q/%v/%v, want story/true/true", ident, element, ok)
	}

	if ident, element, ok := layout.ParseFlowIntoValue("Story CONTENT"); !ok || ident != "Story" || element {
		t.Errorf("ParseFlowIntoValue(Story CONTENT) = %q/%v/%v, want Story/false/true", ident, element, ok)
	}

	namedFlowCheckParseIntoLoops(t)

	namedFlowCheckParseFrom(t)

	cases := []namedFlowParseCase{
		{layout.ParseRegionFragmentValue, "auto", "", true},
		{layout.ParseRegionFragmentValue, "BREAK", "break", true},
		{layout.ParseRegionFragmentValue, "bogus", "", false},
		{layout.ParseBoxSnapValue, "LAST-BASELINE", "last-baseline", true},
		{layout.ParseBoxSnapValue, "none", "none", true},
		{layout.ParseBoxSnapValue, "middle", "", false},
		{layout.ParseContinueValue, "-webkit-legacy", "-webkit-legacy", true},
		{layout.ParseContinueValue, "DISCARD", "discard", true},
		{layout.ParseContinueValue, "initial", "", true},
		{layout.ParseContinueValue, "scroll", "", false},
		{layout.ParseCopyIntoValue, "none", "none", true},
		{layout.ParseCopyIntoValue, "title text", "title text", true},
		{layout.ParseCopyIntoValue, "title attr(data-x)", "title attr(data-x)", true},
		{layout.ParseCopyIntoValue, "title bogus", "", false},
		{layout.ParseFlowToleranceValue, "normal", "normal", true},
		{layout.ParseFlowToleranceValue, "infinite", "infinite", true},
		{layout.ParseFlowToleranceValue, "8px", "8px", true},
		{layout.ParseFlowToleranceValue, "0", "0", true},
		// Bare numbers are pixels: upstream css.ParseLength defaults a
		// unitless value to px and upstream parseFlowTolerance
		// (masonry_tolerance.go) adds no unitless rejection, and the
		// wired masonryToleranceOf in flow_wrap_wire.go resolves the
		// stored token through the same ParseLength. So "8" is 8px.
		{layout.ParseFlowToleranceValue, "8", "8", true},
		{layout.ParseFlowToleranceValue, "-1px", "", false},
		{layout.ParseFlowToleranceValue, "10%", "", false},
		{layout.ParseWrapBreakValue, "auto", "", true},
		{layout.ParseWrapBreakValue, "LINE", "line", true},
		{layout.ParseWrapBreakValue, "avoid-flex", "avoid-flex", true},
		{layout.ParseWrapBreakValue, "bogus", "", false},
		{layout.ParseWrapFlowValue, "auto", "", true},
		{layout.ParseWrapFlowValue, "MAXIMUM", "maximum", true},
		{layout.ParseWrapFlowValue, "clear", "clear", true},
		{layout.ParseWrapFlowValue, "bogus", "", false},
		{layout.ParseWrapThroughValue, "wrap", "", true},
		{layout.ParseWrapThroughValue, "none", "none", true},
		{layout.ParseWrapThroughValue, "both", "", false},
	}

	namedFlowCheckParseTable(t, cases)
}

// namedFlowApplyStep is one apply-preserves-malformed row.
type namedFlowApplyStep struct {
	prop  string
	value string
	check func(*layout.NamedFlowStyle) bool
	desc  string
}

// namedFlowApplySteps returns the apply-preserves table.
// namedFlowApplySteps returns the full apply-preserves table.
func namedFlowApplySteps() []namedFlowApplyStep {
	return append(namedFlowApplyStepsA(), namedFlowApplyStepsB()...)
}

// namedFlowApplyStepsA returns the first apply-preserves rows.
func namedFlowApplyStepsA1() []namedFlowApplyStep {
	return []namedFlowApplyStep{
		{"flow-into", "story element", func(s *layout.NamedFlowStyle) bool {
			return namedFlowIntoIs(s, namedFlowStory, "element")
		}, "flow-into element stored"},
		{"flow-into", "story bogus", func(s *layout.NamedFlowStyle) bool {
			return namedFlowIntoIs(s, namedFlowStory, "element")
		}, "malformed flow-into preserves element"},
		{"flow-from", namedFlowStory, func(s *layout.NamedFlowStyle) bool {
			return s.FlowFrom == namedFlowStory
		}, "flow-from stored"},
		{"flow-from", "2bad!", func(s *layout.NamedFlowStyle) bool {
			return s.FlowFrom == namedFlowStory
		}, "malformed flow-from preserved"},
		{"box-snap", "center", func(s *layout.NamedFlowStyle) bool {
			return s.BoxSnap == "center"
		}, "box-snap stored"},
		{"box-snap", "middle", func(s *layout.NamedFlowStyle) bool {
			return s.BoxSnap == "center"
		}, "malformed box-snap preserved"},
	}
}

// namedFlowApplyStepsA returns the first apply-preserves rows.
func namedFlowApplyStepsA() []namedFlowApplyStep {
	return append(namedFlowApplyStepsA1(), namedFlowApplyStepsA2()...)
}

// namedFlowApplyStepsA2 returns the continue/copy-into rows.
func namedFlowApplyStepsA2() []namedFlowApplyStep {
	return []namedFlowApplyStep{
		{"continue", "discard", func(s *layout.NamedFlowStyle) bool {
			return s.Continue == "discard"
		}, "continue stored"},
		{"continue", "scroll", func(s *layout.NamedFlowStyle) bool {
			return s.Continue == "discard"
		}, "malformed continue preserved"},
		{"copy-into", "title content", func(s *layout.NamedFlowStyle) bool {
			return s.CopyInto == "title content"
		}, "copy-into stored"},
		{"copy-into", "title", func(s *layout.NamedFlowStyle) bool {
			return s.CopyInto == "title content"
		}, "malformed copy-into preserved"},
		{"flow-tolerance", "8px", func(s *layout.NamedFlowStyle) bool {
			return s.FlowTolerance == "8px"
		}, "flow-tolerance stored"},
		{"flow-tolerance", "-8px", func(s *layout.NamedFlowStyle) bool {
			return s.FlowTolerance == "8px"
		}, "malformed flow-tolerance preserved"},
		{"region-fragment", "break", func(s *layout.NamedFlowStyle) bool {
			return s.RegionFragment == "break"
		}, "region-fragment stored"},
		{"region-fragment", "bogus", func(s *layout.NamedFlowStyle) bool {
			return s.RegionFragment == "break"
		}, "malformed region-fragment preserved"},
		{"region-fragment", "auto", func(s *layout.NamedFlowStyle) bool {
			return s.RegionFragment == ""
		}, "region-fragment auto resets"},
		{"wrap-before", "line", func(s *layout.NamedFlowStyle) bool {
			return s.WrapBefore == "line"
		}, "wrap-before stored"},
		{"wrap-before", "banana", func(s *layout.NamedFlowStyle) bool {
			return s.WrapBefore == "line"
		}, "malformed wrap-before preserved"},
		{"wrap-after", "avoid-line", func(s *layout.NamedFlowStyle) bool {
			return s.WrapAfter == "avoid-line"
		}, "wrap-after stored"},
		{"wrap-after", "often", func(s *layout.NamedFlowStyle) bool {
			return s.WrapAfter == "avoid-line"
		}, "malformed wrap-after preserved"},
		{"wrap-inside", "avoid", func(s *layout.NamedFlowStyle) bool {
			return s.WrapInside == "avoid"
		}, "wrap-inside stored"},
		{"wrap-inside", "often", func(s *layout.NamedFlowStyle) bool {
			return s.WrapInside == "avoid"
		}, "malformed wrap-inside preserved"},
	}
}

// namedFlowApplyStepsB returns the remaining rows.
func namedFlowApplyStepsB() []namedFlowApplyStep {
	return []namedFlowApplyStep{
		{"wrap-flow", "both", func(s *layout.NamedFlowStyle) bool {
			return s.WrapFlow == "both"
		}, "wrap-flow stored"},
		{"wrap-flow", "around", func(s *layout.NamedFlowStyle) bool {
			return s.WrapFlow == "both"
		}, "malformed wrap-flow preserved"},
		{"wrap-through", "none", func(s *layout.NamedFlowStyle) bool {
			return s.WrapThrough == "none"
		}, "wrap-through stored"},
		{"wrap-through", "through", func(s *layout.NamedFlowStyle) bool {
			return s.WrapThrough == "none"
		}, "malformed wrap-through preserved"},
		{"flow-into", "other content", func(s *layout.NamedFlowStyle) bool {
			return namedFlowIntoIs(s, "other", "")
		}, "flow-into content clears element kind"},
		{"flow-into", "none", func(s *layout.NamedFlowStyle) bool {
			return namedFlowIntoIs(s, "", "")
		}, "flow-into none resets"},
	}
}

// Apply dispatch into the string store: valid values store, malformed
// values preserve the earlier winner, wide keywords reset, unknown
// names report not owned and a nil store validates without panicking.
// namedFlowIntoIs reports whether the store holds the given
// flow-into name and kind.
func namedFlowIntoIs(s *layout.NamedFlowStyle, wantInto, wantKind string) bool {
	return s.FlowInto == wantInto && s.FlowIntoKind == wantKind
}

func TestPrintNamedFlowApplyPreservesMalformed(t *testing.T) {
	t.Parallel()

	store := layout.NamedFlowStyle{}

	steps := namedFlowApplySteps()

	for _, step := range steps {
		if !layout.ApplyNamedFlowProps(&store, step.prop, step.value) {
			t.Errorf("%s: apply reported not owned", step.prop)
		}

		if !step.check(&store) {
			t.Errorf("%s: %s failed for value %q, store %+v", step.prop, step.desc, step.value, store)
		}
	}

	if layout.ApplyNamedFlowProps(&store, "not-a-flow-prop", "x") {
		t.Error("unknown property reported owned")
	}

	if !layout.ApplyNamedFlowProps(nil, "flow-from", namedFlowStory) {
		t.Error("nil store should still validate an owned property")
	}

	if layout.ApplyNamedFlowProps(nil, "not-a-flow-prop", "x") {
		t.Error("nil store reported an unknown property owned")
	}
}

// Numbered blocks through two regions, fragment auto: block 2 splits
// across the boundary and blocks 3 to 5 continue in region two in
// order, exactly exhausting it.
func TestPrintNamedFlowTwoRegionsFragmentOrder(t *testing.T) {
	t.Parallel()

	regions := []layout.NamedFlowRegion{
		{Name: "R1", Flow: namedFlowStory, Height: 50},
		{Name: "R2", Flow: namedFlowStory, Height: 100},
	}

	blocks := namedFlowNumberedBlocks(30, 30, 30, 30, 30)
	scratch := make([]float64, len(regions))

	got, plan := layout.PlanNamedFlows(nil, scratch, blocks, regions)

	namedFlowCheckFragments(t, got, []layout.NamedFlowFragment{
		{Block: "1", Piece: 0, Region: "R1", Height: 30},
		{Block: "2", Piece: 0, Region: "R1", Height: 20},
		{Block: "2", Piece: 1, Region: "R2", Height: 10},
		{Block: "3", Piece: 0, Region: "R2", Height: 30},
		{Block: "4", Piece: 0, Region: "R2", Height: 30},
		{Block: "5", Piece: 0, Region: "R2", Height: 30},
	})

	if plan.Dropped != 0 || plan.Cyclic {
		t.Errorf("plan = %+v, want no drops and no cycle", plan)
	}
}

// region-fragment break on the first region: a straddling block moves
// whole to region two instead of splitting, and the last block loses
// its remainder when space runs out with no successor.
func TestPrintNamedFlowRegionFragmentBreak(t *testing.T) {
	t.Parallel()

	regions := []layout.NamedFlowRegion{
		{Name: "R1", Flow: namedFlowStory, Height: 50, Fragment: "break"},
		{Name: "R2", Flow: namedFlowStory, Height: 100},
	}

	blocks := namedFlowNumberedBlocks(30, 30, 30, 30, 30)
	scratch := make([]float64, len(regions))

	got, plan := layout.PlanNamedFlows(nil, scratch, blocks, regions)

	namedFlowCheckFragments(t, got, []layout.NamedFlowFragment{
		{Block: "1", Piece: 0, Region: "R1", Height: 30},
		{Block: "2", Piece: 0, Region: "R2", Height: 30},
		{Block: "3", Piece: 0, Region: "R2", Height: 30},
		{Block: "4", Piece: 0, Region: "R2", Height: 30},
		{Block: "5", Piece: 0, Region: "R2", Height: 10},
	})

	if plan.Dropped != 1 || plan.Cyclic {
		t.Errorf("plan = %+v, want 1 dropped block (remainder of 5) and no cycle", plan)
	}
}

// Exhausting both regions terminates: placed height never exceeds the
// total space, the oversized and late blocks are dropped, and zero,
// negative and NaN heights are skipped without consuming space.
func TestPrintNamedFlowOverflowTerminates(t *testing.T) {
	t.Parallel()

	regions := []layout.NamedFlowRegion{
		{Name: "R1", Flow: namedFlowStory, Height: 40},
		{Name: "R2", Flow: namedFlowStory, Height: 40},
	}

	blocks := namedFlowNumberedBlocks(30, 30, 30, 1000, 30)
	blocks = append(blocks,
		layout.NamedFlowBlock{ID: "z1", Flow: namedFlowStory, Height: 0},
		layout.NamedFlowBlock{ID: "z2", Flow: namedFlowStory, Height: -5},
		layout.NamedFlowBlock{ID: "z3", Flow: namedFlowStory, Height: math.NaN()},
	)

	scratch := make([]float64, len(regions))

	got, plan := layout.PlanNamedFlows(nil, scratch, blocks, regions)

	namedFlowCheckFragments(t, got, []layout.NamedFlowFragment{
		{Block: "1", Piece: 0, Region: "R1", Height: 30},
		{Block: "2", Piece: 0, Region: "R1", Height: 10},
		{Block: "2", Piece: 1, Region: "R2", Height: 20},
		{Block: "3", Piece: 0, Region: "R2", Height: 20},
	})

	total := 0.0

	for _, frag := range got {
		total += frag.Height
	}

	if math.Abs(total-80) > 1e-9 {
		t.Errorf("placed height = %g, want exactly the 80pt of region space", total)
	}

	if plan.Dropped != 3 || plan.Cyclic {
		t.Errorf("plan = %+v, want 3 dropped blocks (3 remainder, 4, 5) and no cycle", plan)
	}
}

// Explicit successor links that cycle must terminate: the walk stops
// after one step per region, reports the cycle and drops the
// remainder instead of looping. Covers a two region cycle and a
// self cycle.
func TestPrintNamedFlowCycleRecovery(t *testing.T) {
	t.Parallel()

	regions := []layout.NamedFlowRegion{
		{Name: "A", Flow: namedFlowStory, Height: 10, Next: "B"},
		{Name: "B", Flow: namedFlowStory, Height: 10, Next: "A"},
	}

	blocks := namedFlowNumberedBlocks(100, 5)
	scratch := make([]float64, len(regions))

	got, plan := layout.PlanNamedFlows(nil, scratch, blocks, regions)

	namedFlowCheckFragments(t, got, []layout.NamedFlowFragment{
		{Block: "1", Piece: 0, Region: "A", Height: 10},
		{Block: "1", Piece: 1, Region: "B", Height: 10},
	})

	if !plan.Cyclic || plan.Dropped != 2 {
		t.Errorf("plan = %+v, want cyclic with both blocks dropped", plan)
	}

	selfRegions := []layout.NamedFlowRegion{
		{Name: "S", Flow: namedFlowStory, Height: 10, Next: "S"},
	}

	selfScratch := make([]float64, len(selfRegions))

	selfGot, selfPlan := layout.PlanNamedFlows(
		nil, selfScratch, namedFlowNumberedBlocks(100), selfRegions)

	namedFlowCheckFragments(t, selfGot, []layout.NamedFlowFragment{
		{Block: "1", Piece: 0, Region: "S", Height: 10},
	})

	if !selfPlan.Cyclic || selfPlan.Dropped != 1 {
		t.Errorf("self cycle plan = %+v, want cyclic with 1 dropped block", selfPlan)
	}
}

// Deliberate copies: copy-into entries are enumerated in order, none
// and malformed values add nothing, and copies consume no flow space,
// so the source blocks still flow normally.
func TestPrintNamedFlowDeliberateCopies(t *testing.T) {
	t.Parallel()

	blocks := []layout.NamedFlowBlock{
		{ID: "1", Flow: namedFlowStory, Height: 10},
		{ID: "2", Flow: namedFlowStory, Height: 10, CopyInto: "title content"},
		{ID: "3", Flow: namedFlowStory, Height: 10, CopyInto: "id attr(data-x), chap element"},
		{ID: "4", Flow: namedFlowStory, Height: 10, CopyInto: "none"},
		{ID: "5", Flow: namedFlowStory, Height: 10, CopyInto: "title boguslevel"},
		{ID: "6", Flow: namedFlowStory, Height: 10, CopyInto: "initial"},
	}

	copies := layout.AppendNamedFlowCopies(nil, blocks)
	want := []layout.NamedFlowCopy{
		{Block: "2", Name: "title", Level: "content"},
		{Block: "3", Name: "id", Level: "attr(data-x)"},
		{Block: "3", Name: "chap", Level: "element"},
	}

	if len(copies) != len(want) {
		t.Fatalf("copies = %v, want %v", copies, want)
	}

	for idx := range want {
		if copies[idx] != want[idx] {
			t.Errorf("copy %d = %+v, want %+v", idx, copies[idx], want[idx])
		}
	}

	regions := []layout.NamedFlowRegion{{Name: "R1", Flow: namedFlowStory, Height: 100}}
	scratch := make([]float64, len(regions))

	got, plan := layout.PlanNamedFlows(nil, scratch, blocks, regions)

	if len(got) != 6 || plan.Dropped != 0 || plan.Cyclic {
		t.Fatalf("flow with copies: fragments=%v plan=%+v, want 6 fragments and no drops", got, plan)
	}

	total := 0.0

	for _, frag := range got {
		total += frag.Height
	}

	if math.Abs(total-60) > 1e-9 {
		t.Errorf("placed height with copies = %g, want 60 (copies consume no flow space)", total)
	}
}

// PDF control: numbered source blocks plus two region boxes carrying
// all 12 declarations. Batch 7 wired the named-flow begin/finish
// consumers (flow_wrap_wire.go): the source paragraphs now paint
// inside the flow-from regions, replacing the regions' own text, so
// the declared semantic text is the source words only. Full geometry
// proof lives in blinkless_flow_wrap_wire_test.go.
func TestPrintNamedFlowPDFControls(t *testing.T) {
	t.Parallel()

	body := `<div class="src"><p>Alpha</p><p>Bravo</p><p>Charlie</p><p>Delta</p><p>Echo</p></div>` +
		`<div class="reg">RegionOne</div><div class="reg">RegionTwo</div>`

	control := lineBreakSemanticText(t, "p{margin:0}.reg{height:40pt}", body)
	declared := lineBreakSemanticText(t,
		"p{margin:0}.reg{height:40pt;flow-from:story;region-fragment:break;"+
			"flow-tolerance:8px;wrap-flow:both;wrap-through:none}"+
			".src{flow-into:story}"+
			".src p{box-snap:center;continue:discard;copy-into:title content;"+
			"wrap-before:line;wrap-after:avoid-line;wrap-inside:avoid}",
		body)

	if declared != "AlphaBravoCharlieDeltaEcho" {
		t.Errorf("declared text %q, want source words only %q (regions replaced by flow content); control was %q",
			declared, "AlphaBravoCharlieDeltaEcho", control)
	}

	last := -1

	for _, word := range []string{"Alpha", "Bravo", "Charlie", "Delta", "Echo"} {
		idx := strings.Index(declared, word)
		if idx < 0 {
			t.Fatalf("declared text %q missing %q", declared, word)
		}

		if idx <= last {
			t.Errorf("declared text %q: %q out of order", declared, word)
		}

		last = idx
	}
}
