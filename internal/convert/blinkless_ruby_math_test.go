package convert

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 102.6 ruby and mathematics (rows 102.6.1-102.6.7). Upstream Blinkless
// at 12057074894d implements the full ruby stack in internal/layout/ruby.go
// (parsers, CustomProps storage, geometry helpers, and the
// collectRubyElement collector) and the math-depth computation in
// draft_layout.go plus declared_draft.go. The local tree now collects ruby
// through collectRubyElement, grows the line box in lineMetrics for items
// stamped by rubyAnnotStamp, and paints stamped items at
// rubyAnnotBaseline in emitLineItems. There is still no <math> layout path,
// so math-depth/math-shift/math-style have no script consumer. These tests
// pin the local helper layer in internal/layout/ruby_props.go (parsers for
// all seven grammars, the cascade validator, the apply dispatch with a
// recording setter and with the CustomProps setter, annotation geometry at
// the upstream numbers, and math-depth arithmetic) plus the stacked PDF
// geometry for ruby. The PDF math test still pins flattened control runs.

func rubyMathClose(got, want float64) bool { return math.Abs(got-want) <= 0.01 }

func rubyMathRun(t *testing.T, ops *pdf.PageOps, substr string) pdf.TextRun {
	t.Helper()

	for _, run := range ops.Texts {
		if strings.Contains(run.Text, substr) {
			return run
		}
	}

	t.Fatalf("no text run containing %q in %v", substr, ops.Texts)

	return pdf.TextRun{}
}

func rubyMathOps(t *testing.T, body string) *pdf.PageOps {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.SmartShrinking = false

	ops, err := pdf.ParsePageOps(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	if ops.Pages != 1 {
		t.Fatalf("pages = %d, want 1", ops.Pages)
	}

	return ops
}

// rubyMathParserCase is one parser table row.
type rubyMathParserCase struct {
	value string
	want  string
	ok    bool
}

// rubyMathCheckParserTable pins one parser over its table.
// rubyMathAlignCases returns the align parser table.
func rubyMathAlignCases() []rubyMathParserCase {
	return []rubyMathParserCase{
		{"start", "start", true},
		{" CENTER ", "center", true},
		{"space-between", "space-between", true},
		{"Space-Around", "space-around", true},
		{"bogus", "", false},
		{"start center", "", false},
		{"", "", false}}
}

// rubyMathMergeCases returns the merge parser table.
func rubyMathMergeCases() []rubyMathParserCase {
	return []rubyMathParserCase{
		{"separate", "separate", true},
		{"Merge", "merge", true},
		{" auto ", "auto", true},
		{"collapse", "", false},
		{"merge merge", "", false},
		{"", "", false}}
}

// rubyMathOverhangCases returns the overhang parser table.
func rubyMathOverhangCases() []rubyMathParserCase {
	return []rubyMathParserCase{
		{"auto", "auto", true},
		{"spaces", "spaces", true},
		{"none", "spaces", true},
		{"NONE", "spaces", true},
		{"bogus", "", false},
		{"", "", false}}
}

// rubyMathPositionCases returns the position parser table.
func rubyMathPositionCases() []rubyMathParserCase {
	return []rubyMathParserCase{
		{"over", "over", true},
		{"under", "under", true},
		{"alternate", "alternate", true},
		{"inter-character", "inter-character", true},
		{"alternate under", "under", true},
		{"under alternate", "under", true},
		{"ALTERNATE OVER", "over", true},
		{"  alternate\tunder  ", "under", true},
		{"over under", "", false},
		{"alternate alternate", "", false},
		{"over over", "", false},
		{"inter-character over", "", false},
		{"alternate over under", "", false},
		{"bogus", "", false},
		{"", "", false}}
}

// rubyMathDepthCases returns the depth parser table.
func rubyMathDepthCases() []rubyMathParserCase {
	return []rubyMathParserCase{
		{"auto-add", "auto-add", true},
		{"AUTO-ADD", "auto-add", true},
		{"add(2)", "add(2)", true},
		{"add( 02 )", "add(2)", true},
		{"Add(-1)", "add(-1)", true},
		{"3", "3", true},
		{"-2", "-2", true},
		{"007", "7", true},
		{"+2", "2", true},
		{"1.5", "", false},
		{"2px", "", false},
		{"add()", "", false},
		{"add(1.5)", "", false},
		{"add(2", "", false},
		{"", "", false}}
}

func rubyMathCheckParserTable(t *testing.T, name string, parse func(string) (string, bool),
	cases []rubyMathParserCase) {
	t.Helper()

	for _, tc := range cases {
		got, ok := parse(tc.value)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s(%q) = (%q, %v), want (%q, %v)", name, tc.value, got, ok, tc.want, tc.ok)
		}
	}
}

// Parsers for all seven grammars: spec keywords, case and space tolerance,
// the legacy overhang alias, position pairs, and rejected neighbors.
func TestPrintRubyMathParsers(t *testing.T) {
	t.Parallel()

	align := rubyMathAlignCases()

	rubyMathCheckParserTable(t, "ParseRubyAlignValue", layout.ParseRubyAlignValue, align)

	merge := rubyMathMergeCases()

	rubyMathCheckParserTable(t, "ParseRubyMergeValue", layout.ParseRubyMergeValue, merge)

	overhang := rubyMathOverhangCases()

	rubyMathCheckParserTable(t, "ParseRubyOverhangValue", layout.ParseRubyOverhangValue, overhang)

	position := rubyMathPositionCases()

	rubyMathCheckParserTable(t, "ParseRubyPositionValue", layout.ParseRubyPositionValue, position)

	depth := rubyMathDepthCases()

	rubyMathCheckParserTable(t, "ParseMathDepthValue", layout.ParseMathDepthValue, depth)

	for _, tc := range []struct {
		value string
		want  string
		ok    bool
	}{
		{"normal", "normal", true},
		{"Compact", "compact", true},
		{"up", "", false},
		{"", "", false},
	} {
		if got, ok := layout.ParseMathShiftValue(tc.value); ok != tc.ok || got != tc.want {
			t.Errorf("ParseMathShiftValue(%q) = (%q, %v), want (%q, %v)", tc.value, got, ok, tc.want, tc.ok)
		}

		if got, ok := layout.ParseMathStyleValue(tc.value); ok != tc.ok || got != tc.want {
			t.Errorf("ParseMathStyleValue(%q) = (%q, %v), want (%q, %v)", tc.value, got, ok, tc.want, tc.ok)
		}
	}
}

// Cascade gate for all seven names: valid values pass, malformed values are
// rejected so an earlier valid winner stands, and var() plus CSS-wide
// keywords pass like the border gate. Unknown properties pass untouched.
func TestPrintRubyMathValidators(t *testing.T) {
	t.Parallel()

	cases := []struct {
		prop string
		good string
		bad  []string
	}{
		{"ruby-align", "center", []string{"bogus", "", "start center"}},
		{"ruby-merge", "merge", []string{"collapse", "merge merge"}},
		{"ruby-overhang", "spaces", []string{"bogus", "auto spaces"}},
		{"ruby-position", "alternate under", []string{"over under", "inter-character over", "bogus"}},
		{"math-depth", "add(2)", []string{"1.5", "add()", "2px"}},
		{"math-shift", "compact", []string{"up", "normal compact"}},
		{"math-style", "compact", []string{"up", ""}},
	}

	for _, tc := range cases {
		if !layout.ValidRubyMathCascadeValue(tc.prop, tc.good) {
			t.Errorf("%s: valid value %q rejected", tc.prop, tc.good)
		}

		for _, bad := range tc.bad {
			if layout.ValidRubyMathCascadeValue(tc.prop, bad) {
				t.Errorf("%s: malformed value %q accepted, want rejected so the earlier winner stands", tc.prop, bad)
			}
		}
	}

	for _, value := range []string{"var(--x)", "initial", "inherit", "unset"} {
		if !layout.ValidRubyMathCascadeValue("ruby-position", value) {
			t.Errorf("ruby-position: %q should pass the gate", value)
		}
	}

	if !layout.ValidRubyMathCascadeValue("not-a-ruby-prop", "bogus") {
		t.Error("unknown property should pass the ruby-math gate")
	}
}

// rubyMathStore records setter calls for the apply test.
type rubyMathStore struct {
	stored [7]string
	calls  int
}

func (s *rubyMathStore) set(_ *layout.ResolvedStyle, prop, canonical string) {
	s.calls++

	switch prop {
	case "ruby-align":
		s.stored[0] = canonical
	case "ruby-merge":
		s.stored[1] = canonical
	case "ruby-overhang":
		s.stored[2] = canonical
	case "ruby-position":
		s.stored[3] = canonical
	case "math-depth":
		s.stored[4] = canonical
	case "math-shift":
		s.stored[5] = canonical
	case "math-style":
		s.stored[6] = canonical
	}
}

// Apply dispatch with a recording setter: canonical values store, a
// malformed later declaration stores nothing (earlier winner preserved),
// a nil setter validates and drops, CSS-wide inherit stores nothing, and
// other wide keywords reset through an empty canonical.
func TestPrintRubyMathApplyAndMalformedPreserves(t *testing.T) {
	t.Parallel()

	store := &rubyMathStore{}

	setter := store.set

	style := &layout.ResolvedStyle{}

	for _, tc := range []struct{ prop, value string }{
		{"ruby-align", " Center "},
		{"ruby-merge", "merge"},
		{"ruby-overhang", "none"},
		{"ruby-position", "alternate under"},
		{"math-shift", "compact"},
		{"math-style", "normal"},
	} {
		if !layout.ApplyRubyMathProps(style, tc.prop, tc.value, nil, setter) {
			t.Fatalf("%s: apply reported not owned", tc.prop)
		}
	}

	want := [7]string{"center", "merge", "spaces", "under", "", "compact", "normal"}
	if store.stored != want {
		t.Errorf("stored canonicals = %v, want %v", store.stored, want)
	}

	rubyMathCheckMalformedPreserves(t, style, store, setter)
	rubyMathCheckNilInheritInitial(t, style, store)
}

// rubyMathCheckMalformedPreserves pins malformed values storing
// nothing over the earlier winners.
func rubyMathCheckMalformedPreserves(t *testing.T, style *layout.ResolvedStyle, store *rubyMathStore,
	setter layout.RubyMathSetter) {
	t.Helper()

	// Malformed values store nothing, so the earlier winners above stand.
	before := store.calls
	store.stored[0] = "sentinel"

	for _, tc := range []struct{ prop, value string }{
		{"ruby-align", "bogus"},
		{"ruby-merge", "collapse"},
		{"ruby-overhang", "bogus"},
		{"ruby-position", "over under"},
		{"math-depth", "1.5"},
		{"math-shift", "up"},
		{"math-style", "up"},
	} {
		if !layout.ApplyRubyMathProps(style, tc.prop, tc.value, nil, setter) {
			t.Errorf("%s: malformed apply reported not owned", tc.prop)
		}
	}

	if store.calls != before || store.stored[0] != "sentinel" {
		t.Errorf("malformed values stored: calls %d -> %d, stored %v", before, store.calls, store.stored)
	}
}

// rubyMathCheckNilInheritInitial pins the nil setter, inherit
// storing nothing, initial resetting, and unknown props.
func rubyMathCheckNilInheritInitial(t *testing.T, style *layout.ResolvedStyle, store *rubyMathStore) {
	t.Helper()

	// Nil setter: owned and validated, but nothing can store.
	if !layout.ApplyRubyMathProps(style, "ruby-align", "start", nil, nil) {
		t.Error("nil setter: ruby-align reported not owned")
	}

	// inherit stores nothing; initial resets through the empty canonical.
	before := store.calls
	layout.ApplyRubyMathProps(style, "ruby-align", "inherit", nil, store.set)

	if store.calls != before {
		t.Errorf("inherit stored %d times, want no store", store.calls-before)
	}

	layout.ApplyRubyMathProps(style, "ruby-align", "initial", nil, store.set)

	if store.calls != before+1 || store.stored[0] != "" {
		t.Errorf("initial: calls=%d stored[0]=%q, want one reset store", store.calls, store.stored[0])
	}

	if layout.ApplyRubyMathProps(style, "color", "red", nil, store.set) {
		t.Error("unknown property reported owned")
	}
}

// rubyMathApplyCustom applies one ruby/math custom property,
// failing the test when the setter reports the prop not owned.
func rubyMathApplyCustom(t *testing.T, style *layout.ResolvedStyle, prop, value string, parent *layout.ResolvedStyle) {
	t.Helper()

	if !layout.ApplyRubyMathProps(style, prop, value, parent, layout.RubyMathCustomSetter) {
		t.Fatalf("%s:%s reported not owned", prop, value)
	}
}

// rubyMathChildOf returns a fresh style cloning the parent custom
// props map the way mergeCustomProps does.
func rubyMathChildOf(parent *layout.ResolvedStyle) *layout.ResolvedStyle {
	child := &layout.ResolvedStyle{}

	if parent != nil && parent.CustomProps != nil {
		child.CustomProps = make(map[string]string, len(parent.CustomProps))
		for key, value := range parent.CustomProps {
			child.CustomProps[key] = value
		}
	}

	return child
}

// CustomProps storage with the shipped setter: readers return initials for
// an empty style, canonical values after apply, computed math-depth counting
// from the parent, clone-on-write isolation from the parent map, and a
// malformed later value preserving the stored winner. Inheritance is
// emulated the way mergeCustomProps does it: the child starts from a copy
// of the parent map.
func TestPrintRubyMathCustomStorageAndDepth(t *testing.T) {
	t.Parallel()

	empty := &layout.ResolvedStyle{}
	if got := layout.RubyAlignUsed(empty); got != "space-around" {
		t.Errorf("initial ruby-align = %q, want space-around", got)
	}

	if got := layout.RubyPositionUsed(nil); got != "alternate" {
		t.Errorf("initial ruby-position = %q, want alternate", got)
	}

	if layout.MathDepthOf(empty) != 0 {
		t.Errorf("initial math-depth = %d, want 0", layout.MathDepthOf(empty))
	}

	// Upstream TestMathDepthComputed chain (draft_properties_test.go:68):
	// compact parent makes auto-add count one, add(n) adds on top.
	parent := &layout.ResolvedStyle{}
	rubyMathApplyCustom(t, parent, "math-style", "compact", nil)

	nested := rubyMathChildOf(parent)
	rubyMathApplyCustom(t, nested, "math-depth", "auto-add", parent)

	if got := layout.MathDepthOf(nested); got != 1 {
		t.Errorf("auto-add under compact parent: depth = %d, want 1", got)
	}

	deeper := rubyMathChildOf(nested)
	rubyMathApplyCustom(t, deeper, "math-depth", "add(2)", nested)

	if got := layout.MathDepthOf(deeper); got != 3 {
		t.Errorf("add(2) under depth 1: depth = %d, want 3", got)
	}

	compactChild := rubyMathChildOf(deeper)
	rubyMathApplyCustom(t, compactChild, "math-style", "compact", deeper)

	leaf := rubyMathChildOf(compactChild)
	rubyMathApplyCustom(t, leaf, "math-depth", "auto-add", compactChild)

	if got := layout.MathDepthOf(leaf); got != 4 {
		t.Errorf("auto-add under compact depth 3: depth = %d, want 4", got)
	}

	rubyMathCheckCloneWrite(t, leaf, compactChild)
}

// rubyMathCheckCloneWrite pins clone-on-write isolation and
// the bare negative depth and shift/style readers on the leaf.
func rubyMathCheckCloneWrite(t *testing.T, leaf, compactChild *layout.ResolvedStyle) {
	t.Helper()

	// Clone-on-write: writing the child never mutates the parent map.
	rubyMathApplyCustom(t, leaf, "ruby-position", "under", compactChild)

	if got := layout.RubyPositionUsed(compactChild); got != "alternate" {
		t.Errorf("parent ruby-position after child write = %q, want alternate (initial)", got)
	}

	if got := layout.RubyPositionUsed(leaf); got != "under" {
		t.Errorf("child ruby-position = %q, want under", got)
	}

	// A malformed later declaration preserves the stored winner.
	rubyMathApplyCustom(t, leaf, "ruby-position", "bogus", compactChild)

	if got := layout.RubyPositionUsed(leaf); got != "under" {
		t.Errorf("ruby-position after bogus = %q, want under preserved", got)
	}

	// Bare negative depth and shift/style readers.
	rubyMathApplyCustom(t, leaf, "math-depth", "-1", compactChild)
	rubyMathApplyCustom(t, leaf, "math-shift", "compact", compactChild)

	if got := layout.MathDepthOf(leaf); got != -1 {
		t.Errorf("bare math-depth -1: depth = %d, want -1", got)
	}

	if got := layout.MathShiftUsed(leaf); got != "compact" || !layout.MathShiftIsCompact(got) {
		t.Errorf("math-shift = %q, want compact", got)
	}

	if got := layout.MathStyleUsed(leaf); got != "compact" {
		t.Errorf("inherited math-style = %q, want compact", got)
	}
}

// Annotation geometry at the upstream numbers (css_behavior_ruby_test.go):
// align offsets, stack offsets and predicates, overhang growth, merge
// widths, column width, line-box growth, plus math-depth resolution and
// script scale.
// rubyMathCheckGeometryPositions pins position predicates,
// line-box growth, overhang and column width.
func rubyMathCheckGeometryPositions(t *testing.T, baseH, annotH float64) {
	t.Helper()

	if !layout.RubyPositionIsUnder("under") || layout.RubyPositionIsUnder("over") ||
		layout.RubyPositionIsUnder("alternate") {
		t.Error("RubyPositionIsUnder must match under alone")
	}

	if !layout.RubyPositionIsInterCharacter("inter-character") ||
		layout.RubyPositionIsInterCharacter("over") {
		t.Error("RubyPositionIsInterCharacter must match inter-character alone")
	}

	for _, pos := range []string{"over", "alternate", "under"} {
		if got := layout.RubyLineBoxGrowth(baseH, annotH, pos); !rubyMathClose(got, annotH) {
			t.Errorf("line-box growth for %s = %g, want %g", pos, got, annotH)
		}
	}

	if got := layout.RubyLineBoxGrowth(baseH, annotH, "inter-character"); !rubyMathClose(got, 0) {
		t.Errorf("line-box growth for inter-character = %g, want 0", got)
	}

	rubyMathCheckGeometryOverhangColumn(t)
}

// rubyMathCheckGeometryOverhangColumn pins overhang expansion
// and column widths.
func rubyMathCheckGeometryOverhangColumn(t *testing.T) {
	t.Helper()

	// ruby-overhang: auto spills, spaces (and legacy none) grows the column.
	if got := layout.RubyOverhangExpand(20, 30, "auto"); !rubyMathClose(got, 0) {
		t.Errorf("ruby-overhang:auto expand = %g, want 0", got)
	}

	for _, overhang := range []string{"spaces", "none"} {
		if got := layout.RubyOverhangExpand(20, 30, overhang); !rubyMathClose(got, 10) {
			t.Errorf("ruby-overhang:%s expand = %g, want 10", overhang, got)
		}
	}

	if got := layout.RubyOverhangExpand(20, 10, "spaces"); !rubyMathClose(got, 0) {
		t.Errorf("ruby-overhang:spaces narrow expand = %g, want 0", got)
	}

	if got := layout.RubyColumnWidth(0, 30, "auto"); !rubyMathClose(got, 30) {
		t.Errorf("orphan annotation column width = %g, want 30", got)
	}

	if got := layout.RubyColumnWidth(20, 30, "spaces"); !rubyMathClose(got, 30) {
		t.Errorf("spaces column width = %g, want 30", got)
	}
}

// rubyMathCheckGeometryAlign pins ruby-align offsets for
// narrow and wide annotations.
func rubyMathCheckGeometryAlign(t *testing.T) {
	t.Helper()

	// ruby-align: narrow annotation centers except under start; a wide
	// annotation has no extra space under any value.
	if got := layout.RubyAlignOffset(40, 20, "start"); !rubyMathClose(got, 0) {
		t.Errorf("ruby-align:start offset = %g, want 0", got)
	}

	for _, align := range []string{"center", "space-around", "space-between", ""} {
		if got := layout.RubyAlignOffset(40, 20, align); !rubyMathClose(got, 10) {
			t.Errorf("ruby-align:%q offset = %g, want 10", align, got)
		}
	}

	for _, align := range []string{"start", "center", "space-between", "space-around"} {
		if got := layout.RubyAlignOffset(20, 30, align); !rubyMathClose(got, 0) {
			t.Errorf("ruby-align:%s wide offset = %g, want 0", align, got)
		}
	}
}

func TestPrintRubyMathGeometry(t *testing.T) {
	t.Parallel()

	rubyMathCheckGeometryAlign(t)

	// ruby-position: over and alternate stack at -annotH, under at +baseH,
	// inter-character at 0; the line box grows by the annotation height for
	// stacked placement only.
	const baseH, annotH = 13.5, 6.75

	if got := layout.RubyAnnotationStackOffset(baseH, annotH, "over"); !rubyMathClose(got, -annotH) {
		t.Errorf("ruby-position:over offset = %g, want %g", got, -annotH)
	}

	if got := layout.RubyAnnotationStackOffset(baseH, annotH, "alternate"); !rubyMathClose(got, -annotH) {
		t.Errorf("ruby-position:alternate offset = %g, want %g", got, -annotH)
	}

	if got := layout.RubyAnnotationStackOffset(20, 10, "under"); !rubyMathClose(got, 20) {
		t.Errorf("ruby-position:under offset = %g, want 20", got)
	}

	if got := layout.RubyAnnotationStackOffset(baseH, annotH, "inter-character"); !rubyMathClose(got, 0) {
		t.Errorf("ruby-position:inter-character offset = %g, want 0", got)
	}

	rubyMathCheckGeometryPositions(t, baseH, annotH)

	// ruby-merge: separate = max(20,30)+max(20,10) = 50; merge = max(40,40)
	// = 40; auto follows merge when an annotation overflows, separate when
	// everything fits.
	baseWs := []float64{20, 20}
	wideAnnots := []float64{30, 10}
	fitAnnots := []float64{10, 10}

	rubyMathCheckGeometryMergeDepth(t, baseWs, wideAnnots, fitAnnots)
}

// rubyMathCheckGeometryMergeDepth pins merge widths, annotation
// fitting, computed math depth and script scales.
func rubyMathCheckGeometryMergeDepth(t *testing.T, baseWs, wideAnnots, fitAnnots []float64) {
	t.Helper()

	if got := layout.RubyMergeSegmentWidth(baseWs, wideAnnots, "separate"); !rubyMathClose(got, 50) {
		t.Errorf("ruby-merge:separate width = %g, want 50", got)
	}

	if got := layout.RubyMergeSegmentWidth(baseWs, wideAnnots, "merge"); !rubyMathClose(got, 40) {
		t.Errorf("ruby-merge:merge width = %g, want 40", got)
	}

	if got := layout.RubyMergeSegmentWidth(baseWs, wideAnnots, "auto"); !rubyMathClose(got, 40) {
		t.Errorf("ruby-merge:auto wide width = %g, want merged 40", got)
	}

	if got := layout.RubyMergeSegmentWidth(baseWs, fitAnnots, "auto"); !rubyMathClose(got, 40) {
		t.Errorf("ruby-merge:auto fit width = %g, want separate 40", got)
	}

	if layout.RubyAnnotationsFitBases(baseWs, wideAnnots) {
		t.Error("wide annotations must not fit their bases")
	}

	if !layout.RubyAnnotationsFitBases(baseWs, fitAnnots) {
		t.Error("fit annotations must fit their bases")
	}

	// math-depth resolution and script scale.
	rubyMathCheckGeometryDepthScale(t)
}

// rubyMathCheckGeometryDepthScale pins computed math depth
// and script font scales.
func rubyMathCheckGeometryDepthScale(t *testing.T) {
	t.Helper()

	if got := layout.MathDepthComputedValue("auto-add", 2, true); got != 3 {
		t.Errorf("auto-add compact parent depth 2 = %d, want 3", got)
	}

	if got := layout.MathDepthComputedValue("auto-add", 2, false); got != 2 {
		t.Errorf("auto-add normal parent depth 2 = %d, want 2", got)
	}

	if got := layout.MathDepthComputedValue("add(-1)", 2, false); got != 1 {
		t.Errorf("add(-1) parent depth 2 = %d, want 1", got)
	}

	if got := layout.MathDepthComputedValue("5", 2, true); got != 5 {
		t.Errorf("bare depth 5 = %d, want 5", got)
	}

	if got := layout.MathScriptFontScale(0); !rubyMathClose(got, 1) {
		t.Errorf("script scale depth 0 = %g, want 1", got)
	}

	if got := layout.MathScriptFontScale(1); !rubyMathClose(got, 0.7071067811865476) {
		t.Errorf("script scale depth 1 = %g, want 0.7071067811865476", got)
	}

	if got := layout.MathScriptFontScale(2); !rubyMathClose(got, 0.5) {
		t.Errorf("script scale depth 2 = %g, want 0.5", got)
	}

	if got := layout.MathScriptFontScale(-3); !rubyMathClose(got, 1) {
		t.Errorf("script scale negative depth = %g, want 1 (clamped)", got)
	}
}

// PDF controls: a ruby pair with a following marker. The control and every
// changed case paint one page with base, annotation, and marker runs
// present. TextRun Y is PDF user-space Y, which grows up (see
// internal/pdf/page_ops.go), so a stacked-over annotation lands at a
// larger Y than the base and a stacked-under annotation at a smaller Y.
// Actual output for the default control is base Y 823.33 with annotation
// Y 836.458 at size 6 against base size 12. Inter-character keeps the
// annotation on the base baseline and adds no line-box growth, so its
// next line sits above the stacked next line (816.13 against 808.93).
// rubyMathPDFControlCase is one ruby PDF control row.
type rubyMathPDFControlCase struct {
	name  string
	attr  string
	under bool
	inter bool
	start bool
}

// rubyMathCheckPDFControlCase pins one ruby PDF control case
// against the stacked-over control runs.
// rubyMathCheckPDFControlAnno pins the annotation position per
// ruby-position and ruby-align case.
// rubyMathCheckPDFControlAnnoDefault pins the default stacked
// annotation position per case.
func rubyMathCheckPDFControlAnnoDefault(t *testing.T, tc rubyMathPDFControlCase, gotAnno, gotBase, anno pdf.TextRun) {
	t.Helper()

	if !(gotAnno.Y > gotBase.Y) {
		t.Errorf("%s: annotation Y = %g, want above base Y %g in PDF Y-up space", tc.name, gotAnno.Y, gotBase.Y)
	}

	if !rubyMathClose(gotAnno.Y, anno.Y) {
		t.Errorf("%s: annotation Y = %g, want control annotation Y %g", tc.name, gotAnno.Y, anno.Y)
	}

	if tc.start {
		if !rubyMathClose(gotAnno.X, gotBase.X) {
			t.Errorf("%s: annotation X = %g, want at base X %g for ruby-align:start", tc.name, gotAnno.X, gotBase.X)
		}
	} else if !rubyMathClose(gotAnno.X, anno.X) {
		t.Errorf("%s: annotation X = %g, want control annotation X %g", tc.name, gotAnno.X, anno.X)
	}
}

func rubyMathCheckPDFControlAnno(t *testing.T, tc rubyMathPDFControlCase, gotAnno, gotBase, anno pdf.TextRun) {
	t.Helper()

	switch {
	case tc.inter:
		if !rubyMathClose(gotAnno.Y, gotBase.Y) {
			t.Errorf("%s: annotation Y = %g, want on the base baseline %g for inter-character", tc.name, gotAnno.Y, gotBase.Y)
		}

		if gotAnno.X <= gotBase.X {
			t.Errorf("%s: annotation X = %g, want inline after base X %g", tc.name, gotAnno.X, gotBase.X)
		}
	case tc.under:
		if !(gotAnno.Y < gotBase.Y) {
			t.Errorf("%s: annotation Y = %g, want below base Y %g in PDF Y-up space", tc.name, gotAnno.Y, gotBase.Y)
		}

		if !rubyMathClose(gotAnno.X, anno.X) {
			t.Errorf("%s: annotation X = %g, want control annotation X %g", tc.name, gotAnno.X, anno.X)
		}
	default:
		rubyMathCheckPDFControlAnnoDefault(t, tc, gotAnno, gotBase, anno)
	}
}

func rubyMathCheckPDFControlCase(t *testing.T, tc rubyMathPDFControlCase, body string, base, anno, marker,
	next pdf.TextRun) {
	t.Helper()

	ops := rubyMathOps(t, strings.Replace(body, "%s", tc.attr, 1))
	gotBase := rubyMathRun(t, ops, "base")
	gotAnno := rubyMathRun(t, ops, "anno")
	gotMarker := rubyMathRun(t, ops, "Y")
	gotNext := rubyMathRun(t, ops, "next")

	if !rubyMathClose(gotBase.X, base.X) {
		t.Errorf("%s: base X = %g, want control %g", tc.name, gotBase.X, base.X)
	}

	if tc.under || tc.inter {
		// Neither position grows the ascent side, so the base baseline
		// sits above the stacked-over control base baseline in PDF Y.
		if !(gotBase.Y > base.Y) {
			t.Errorf("%s: base Y = %g, want above control base Y %g", tc.name, gotBase.Y, base.Y)
		}
	} else if !rubyMathClose(gotBase.Y, base.Y) {
		t.Errorf("%s: base Y = %g, want control %g", tc.name, gotBase.Y, base.Y)
	}

	if !rubyMathClose(gotAnno.Size, gotBase.Size/2) {
		t.Errorf("%s: annotation size = %g, want half base size %g", tc.name, gotAnno.Size, gotBase.Size/2)
	}

	rubyMathCheckPDFControlAnno(t, tc, gotAnno, gotBase, anno)

	rubyMathCheckPDFControlMarkerNext(t, tc, gotMarker, gotAnno, gotBase, marker, gotNext, next)
}

// rubyMathCheckPDFControlMarkerNext pins marker and next-line
// positions per case.
func rubyMathCheckPDFControlMarkerNext(t *testing.T, tc rubyMathPDFControlCase, gotMarker, gotAnno, gotBase, marker,
	gotNext, next pdf.TextRun) {
	t.Helper()

	if gotMarker.X <= gotAnno.X || gotMarker.X <= gotBase.X {
		t.Errorf("%s: marker X = %g, want after the annotation at %g and base at %g", tc.name, gotMarker.X, gotAnno.X,
			gotBase.X)
	}

	if tc.inter {
		if !(gotMarker.X > marker.X) {
			t.Errorf("%s: marker X = %g, want right of control marker X %g because the inline annotation advances the line",
				tc.name, gotMarker.X, marker.X)
		}
	} else if !rubyMathClose(gotMarker.X, marker.X) {
		t.Errorf("%s: marker X = %g, want control marker X %g for the unchanged ruby column", tc.name, gotMarker.X, marker.X)
	}

	if tc.inter {
		if !(gotNext.Y > next.Y) {
			t.Errorf("%s: next line Y = %g, want above stacked control next Y %g because inter-character adds no line-box g"+
				"rowth", tc.name, gotNext.Y, next.Y)
		}
	} else if !rubyMathClose(gotNext.Y, next.Y) {
		t.Errorf("%s: next line Y = %g, want control %g with the line-box growth applied", tc.name, gotNext.Y, next.Y)
	}
}

func TestPrintRubyMathPDFControls(t *testing.T) {
	t.Parallel()

	const body = `<p style="margin:0;font-size:12pt"><ruby%s>base<rt>anno</rt></ruby><span>Y</span></p>` +
		`<p style="margin:0;font-size:12pt">next</p>`

	control := rubyMathOps(t, strings.Replace(body, "%s", "", 1))
	base := rubyMathRun(t, control, "base")
	anno := rubyMathRun(t, control, "anno")
	marker := rubyMathRun(t, control, "Y")
	next := rubyMathRun(t, control, "next")

	if !rubyMathClose(base.Size, 12) {
		t.Fatalf("control base size = %g, want 12", base.Size)
	}

	// Stacked over by default (ruby-position initial is alternate): the
	// annotation paints at half base size above the base baseline, the
	// narrow annotation is offset right of the base start edge, and the
	// marker follows the ruby column rather than the inline annotation.
	if !rubyMathClose(anno.Size, base.Size/2) {
		t.Errorf("control annotation size = %g, want half base size %g", anno.Size, base.Size/2)
	}

	if !(anno.Y > base.Y) {
		t.Errorf("control annotation Y = %g, want above base Y %g in PDF Y-up space", anno.Y, base.Y)
	}

	if anno.X <= base.X {
		t.Errorf("control annotation X = %g, want right of base X %g for the centered narrow annotation", anno.X, base.X)
	}

	if marker.X <= anno.X || marker.X <= base.X {
		t.Errorf("control marker X = %g, want after the ruby column past annotation X %g and base X %g", marker.X, anno.X,
			base.X)
	}

	cases := []rubyMathPDFControlCase{
		{"position under", ` style="ruby-position:under"`, true, false, false},
		{"position inter-character", ` style="ruby-position:inter-character"`, false, true, false},
		{"align center", ` style="ruby-align:center"`, false, false, false},
		{"align start", ` style="ruby-align:start"`, false, false, true},
		{"overhang spaces", ` style="ruby-overhang:spaces"`, false, false, false},
		{"merge merge", ` style="ruby-merge:merge"`, false, false, false},
		{"malformed preserves under", ` style="ruby-position:under;ruby-position:bogus"`, true, false, false},
	}

	for _, tc := range cases {
		rubyMathCheckPDFControlCase(t, tc, body, base, anno, marker, next)
	}
}

// PDF math control: nested script-like content inside <math> with the three
// math properties. Batch 7 landed bounded math layout
// (internal/layout/frame_math_layout.go): math-depth scales script size
// (depth 2 halves the 12pt base to 6pt and raises the baseline), while
// shift/style compact do not move a depth-0 leaf. Full stacking proof
// lives in blinkless_frame_math_test.go.
func TestPrintRubyMathPDFMathControl(t *testing.T) {
	t.Parallel()

	body := func(style string) string {
		return `<p style="margin:0;font-size:12pt"><math style="` + style + `">` +
			`<mi>x</mi><msup><mi>two</mi></msup></math></p>`
	}

	control := rubyMathOps(t, body(""))
	x := rubyMathRun(t, control, "x")

	if !rubyMathClose(x.Size, 12) {
		t.Fatalf("control math size = %g, want 12", x.Size)
	}

	for _, tc := range []struct {
		name  string
		style string
		depth bool
	}{
		{"depth add", "math-depth:add(2)", true},
		{"depth bare", "math-depth:2", true},
		{"shift compact", "math-shift:compact", false},
		{"style compact", "math-style:compact", false},
		{"malformed depth", "math-depth:1.5", false},
	} {
		ops := rubyMathOps(t, body(tc.style))
		got := rubyMathRun(t, ops, "x")
		rubyMathRun(t, ops, "two")

		if tc.depth {
			// Depth 2 on the math element puts the leaf at depth 2:
			// 12pt * (sqrt(1/2))^2 = 6pt. MathML Core 3.1.3 makes math-depth
			// change only font-size (via font-size:math); the baseline stays
			// on the control Y. The old engine's own math layout raised the
			// leaf as a script, which Blinkless does not do for a bare leaf.
			if !rubyMathClose(got.Size, 6) || !rubyMathClose(got.X, x.X) || !rubyMathClose(got.Y, x.Y) {
				t.Errorf("%s: math run (%g,%g,size %g), want size 6 on control Y %g",
					tc.name, got.X, got.Y, got.Size, x.Y)
			}

			continue
		}

		if !rubyMathClose(got.X, x.X) || !rubyMathClose(got.Y, x.Y) || !rubyMathClose(got.Size, x.Size) {
			t.Errorf("%s: math run (%g,%g,size %g), want control (%g,%g,size %g)",
				tc.name, got.X, got.Y, got.Size, x.X, x.Y, x.Size)
		}
	}
}
