package convert

import (
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Column-rule gap decorations (102.5.1-102.5.15) measured on PDF stroke
// segments. Fixtures reuse the mc2 multicol rows from
// blinkless_columns_test.go: A4 margin 0, container 220pt wide, gap 20pt,
// 10pt type on a 12pt line. Count 2 gives 100pt columns and one rule at
// x110; six one-line paragraphs balance to a 36pt line. Count 3 gives
// 60pt columns and rules at x70 and x150. Layout offsets grow downward
// from the container top, PDF Y grows upward, so a layout span [a,b]
// reads back as PDF Y in [pageH-b, pageH-a].

// cr2Rule is the base rule declaration used by most cases: a 2pt red
// solid rule wherever the case does not override it.
const cr2Rule = ";column-rule:2pt solid #ff0000"

func cr2Ops(t *testing.T, extraRules, body string) *pdf.PageOps {
	t.Helper()

	return mc2Ops(t, "A4", mc2Base+".mc{column-count:2"+extraRules+"}", body)
}

func cr2PageH(t *testing.T, ops *pdf.PageOps) float64 {
	t.Helper()

	if len(ops.MediaBoxes) == 0 {
		t.Fatalf("no media boxes in %+v", ops)
	}

	return ops.MediaBoxes[0][3]
}

// cr2Vertical returns every vertical stroke at x within tolerance.
func cr2Vertical(ops *pdf.PageOps, x float64) []pdf.StrokeSegment {
	var found []pdf.StrokeSegment

	for _, stroke := range ops.Strokes {
		if mc2Near(stroke.X1, x) && mc2Near(stroke.X2, x) && !mc2Near(stroke.Y1, stroke.Y2) {
			found = append(found, stroke)
		}
	}

	return found
}

// cr2LayoutSpan converts PDF strokes at x to layout offsets from the
// container top: [top, bottom] per stroke, in stroke order.
func cr2LayoutSpan(t *testing.T, ops *pdf.PageOps, strokes []pdf.StrokeSegment) [][2]float64 {
	t.Helper()

	pageH := cr2PageH(t, ops)
	spans := make([][2]float64, 0, len(strokes))

	for _, stroke := range strokes {
		hi := stroke.Y1
		lo := stroke.Y2

		if lo > hi {
			lo, hi = hi, lo
		}

		spans = append(spans, [2]float64{pageH - hi, pageH - lo})
	}

	slices.SortFunc(spans, func(a, b [2]float64) int {
		switch {
		case a[0] < b[0]-0.05:
			return -1
		case a[0] > b[0]+0.05:
			return 1
		default:
			return 0
		}
	})

	return spans
}

// cr2WantRule asserts exactly one shape at x: the given layout spans
// (from the container top), each painted. Dashed and dotted runs paint
// several strokes whose union must equal one of the spans; use
// cr2WantSegments for those.
func cr2WantRule(t *testing.T, ops *pdf.PageOps, x float64, want ...[2]float64) []pdf.StrokeSegment {
	t.Helper()

	strokes := cr2Vertical(ops, x)
	got := cr2LayoutSpan(t, ops, strokes)

	if len(got) != len(want) {
		t.Fatalf("strokes at x%.0f = %v (layout spans %v), want spans %v", x, strokes, got, want)
	}

	for idx := range want {
		if !mc2Near(got[idx][0], want[idx][0]) || !mc2Near(got[idx][1], want[idx][1]) {
			t.Errorf("span %d at x%.0f = [%.2f %.2f], want [%.2f %.2f]",
				idx, x, got[idx][0], got[idx][1], want[idx][0], want[idx][1])
		}
	}

	return strokes
}

func cr2WantNoRule(t *testing.T, ops *pdf.PageOps, x float64) {
	t.Helper()

	if strokes := cr2Vertical(ops, x); len(strokes) != 0 {
		t.Errorf("strokes at x%.0f = %v, want none", x, strokes)
	}
}

// cr2WantSegmentRun asserts a dashed or dotted run at x: more than one
// segment, segments in top-to-bottom order with gaps between them, and
// the union covering [top,bottom]. It returns the segment count.
func cr2WantSegmentRun(t *testing.T, ops *pdf.PageOps, x, wantTop, wantBottom float64) int {
	t.Helper()

	strokes := cr2Vertical(ops, x)
	spans := cr2LayoutSpan(t, ops, strokes)

	if len(spans) < 2 {
		t.Fatalf("segments at x%.0f = %v, want a dashed run of 2+", x, spans)
	}

	if !mc2Near(spans[0][0], wantTop) || !mc2Near(spans[len(spans)-1][1], wantBottom) {
		t.Errorf("run at x%.0f covers [%.2f %.2f], want [%.2f %.2f]",
			x, spans[0][0], spans[len(spans)-1][1], wantTop, wantBottom)
	}

	for idx := 1; idx < len(spans); idx++ {
		if spans[idx][0] <= spans[idx-1][1]+0.05 {
			t.Errorf("run segments at x%.0f touch or overlap: %v", x, spans)
		}
	}

	return len(spans)
}

// TestPrintColumnRule covers 102.5.1 (column-rule shorthand). The
// control paints no stroke in the gap; the shorthand paints one 3pt red
// rule centered at x110 spanning the full 36pt line.
func TestPrintColumnRule(t *testing.T) {
	t.Parallel()

	body := mc2Ones(6)

	control := cr2Ops(t, "", body)
	cr2WantNoRule(t, control, 110)

	ops := cr2Ops(t, ";column-rule:3pt solid #ff0000", body)
	strokes := cr2WantRule(t, ops, 110, [2]float64{0, 36})

	if !mc2Near(strokes[0].Width, 3) {
		t.Errorf("rule width %.2f, want 3", strokes[0].Width)
	}

	if strokes[0].Color != ([3]float64{1, 0, 0}) {
		t.Errorf("rule color %v, want red", strokes[0].Color)
	}
}

// TestPrintColumnRuleWidth covers 102.5.15 (column-rule-width). Lengths
// set the stroke width directly; thin and thick order by keyword; a
// longhand after the shorthand wins, and the shorthand width wins over
// an earlier longhand in source order would need the shorthand pass, so
// only the longhand-after-shorthand direction is asserted here.
func TestPrintColumnRuleWidth(t *testing.T) {
	t.Parallel()

	body := mc2Ones(6)
	widthOf := func(extra string) float64 {
		t.Helper()

		ops := cr2Ops(t, extra, body)
		strokes := cr2WantRule(t, ops, 110, [2]float64{0, 36})

		return strokes[0].Width
	}

	if got := widthOf(";column-rule:1pt solid #f00"); !mc2Near(got, 1) {
		t.Errorf("shorthand 1pt width %.2f, want 1", got)
	}

	if got := widthOf(cr2Rule + ";column-rule-width:5pt"); !mc2Near(got, 5) {
		t.Errorf("longhand 5pt width %.2f, want 5", got)
	}

	thin := widthOf(";column-rule-width:thin;column-rule-style:solid;column-rule-color:#f00")
	thick := widthOf(";column-rule-width:thick;column-rule-style:solid;column-rule-color:#f00")

	if !(thin > 0 && thick > thin) {
		t.Errorf("keyword widths thin %.2f thick %.2f, want 0 < thin < thick", thin, thick)
	}
}

// TestPrintColumnRuleStyle covers 102.5.13 (column-rule-style). Solid
// paints one segment; dashed and dotted paint gapped runs over the same
// span, dotted with more segments than dashed at the same width; none
// paints nothing.
func TestPrintColumnRuleStyle(t *testing.T) {
	t.Parallel()

	body := mc2Ones(6)

	solid := cr2Ops(t, ";column-rule:2pt solid #f00", body)
	cr2WantRule(t, solid, 110, [2]float64{0, 36})

	dashed := cr2Ops(t, ";column-rule:2pt dashed #f00", body)
	dashedCount := cr2WantSegmentRun(t, dashed, 110, 0, 36)

	dotted := cr2Ops(t, ";column-rule:2pt dotted #f00", body)
	dottedCount := cr2WantSegmentRun(t, dotted, 110, 0, 36)

	if dottedCount <= dashedCount {
		t.Errorf("dotted segments %d, want more than dashed %d at the same width", dottedCount, dashedCount)
	}

	none := cr2Ops(t, ";column-rule:2pt none #f00", body)
	cr2WantNoRule(t, none, 110)
}

// TestPrintColumnRuleColor covers 102.5.3 (column-rule-color). With no
// rule color the rule uses the element color; an explicit rule color
// wins over it.
func TestPrintColumnRuleColor(t *testing.T) {
	t.Parallel()

	body := mc2Ones(6)

	current := cr2Ops(t, ";color:#0000ff;column-rule:2pt solid", body)
	strokes := cr2WantRule(t, current, 110, [2]float64{0, 36})

	if strokes[0].Color != ([3]float64{0, 0, 1}) {
		t.Errorf("currentColor rule %v, want blue", strokes[0].Color)
	}

	explicit := cr2Ops(t, ";color:#0000ff;column-rule:2pt solid #00ff00", body)
	strokes = cr2WantRule(t, explicit, 110, [2]float64{0, 36})

	if strokes[0].Color != ([3]float64{0, 1, 0}) {
		t.Errorf("explicit rule color %v, want green", strokes[0].Color)
	}

	longhand := cr2Ops(t, ";color:#0000ff;column-rule:2pt solid #f00;column-rule-color:#00ff00", body)
	strokes = cr2WantRule(t, longhand, 110, [2]float64{0, 36})

	if strokes[0].Color != ([3]float64{0, 1, 0}) {
		t.Errorf("longhand rule color %v, want green", strokes[0].Color)
	}
}

// TestPrintColumnRuleInsets covers 102.5.4-102.5.8 and 102.5.12: the
// cap insets that shorten a multicol rule from the top (cap-start,
// inset-start) and bottom (cap-end, inset-end), the pair and full
// shorthands, percent and overlap-join as cap no-ops, negative lengths
// extending past the line, px conversion, and collapse to nothing. A
// multicol line has no junctions, so only the cap half of each inset
// declaration moves the painted segment.
func TestPrintColumnRuleInsets(t *testing.T) {
	t.Parallel()

	body := mc2Ones(6)

	for _, testCase := range []struct {
		name  string
		decl  string
		spans [][2]float64
	}{
		{"cap-start", ";column-rule-inset-cap-start:10pt", [][2]float64{{10, 36}}},
		{"cap-end", ";column-rule-inset-cap-end:6pt", [][2]float64{{0, 30}}},
		{"cap pair", ";column-rule-inset-cap:10pt 6pt", [][2]float64{{10, 30}}},
		{"cap single fills both", ";column-rule-inset-cap:8pt", [][2]float64{{8, 28}}},
		{"inset-start cap half", ";column-rule-inset-start:12pt", [][2]float64{{12, 36}}},
		{"inset-end cap half", ";column-rule-inset-end:12pt", [][2]float64{{0, 24}}},
		{"inset shorthand", ";column-rule-inset:8pt", [][2]float64{{8, 28}}},
		{"inset shorthand junction ignored", ";column-rule-inset:6pt / 99pt", [][2]float64{{6, 30}}},
		{"percent cap is a no-op", ";column-rule-inset-cap-start:50%", [][2]float64{{0, 36}}},
		{"overlap-join cap is a no-op", ";column-rule-inset-cap-end:overlap-join", [][2]float64{{0, 36}}},
		{"negative cap-end extends", ";column-rule-inset-cap-end:-6pt", [][2]float64{{0, 42}}},
		{"px converts at 0.75", ";column-rule-inset-cap-start:10px", [][2]float64{{7.5, 36}}},
		{"collapse paints nothing", ";column-rule-inset-cap:20pt", nil},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ops := cr2Ops(t, cr2Rule+testCase.decl, body)

			if len(testCase.spans) == 0 {
				cr2WantNoRule(t, ops, 110)

				return
			}

			cr2WantRule(t, ops, 110, testCase.spans...)
		})
	}
}

// TestPrintColumnRuleJunctionInsets covers 102.5.9-102.5.11
// (column-rule-inset-junction, -junction-start, -junction-end). A
// multicol line has no crossing gap and therefore no junctions: every
// junction declaration leaves the painted segment untouched. The
// junction geometry lives in computeColumnRuleSegments for a future
// grid consumer; no PDF stroke can move in multicol today.
func TestPrintColumnRuleJunctionInsets(t *testing.T) {
	t.Parallel()

	body := mc2Ones(6)

	for _, testCase := range []struct{ name, decl string }{
		{"junction pair", ";column-rule-inset-junction:10pt"},
		{"junction-start", ";column-rule-inset-junction-start:10pt"},
		{"junction-end", ";column-rule-inset-junction-end:10pt"},
		{"junction percent", ";column-rule-inset-junction:50%"},
		{"junction overlap-join", ";column-rule-inset-junction:overlap-join"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ops := cr2Ops(t, cr2Rule+testCase.decl, body)
			cr2WantRule(t, ops, 110, [2]float64{0, 36})
		})
	}
}

// TestPrintColumnRuleBreak covers 102.5.2 (column-rule-break). In
// multicol the rule breaks at a spanner because each segment paints
// its own line: normal and none leave the heading band 48..60 bare,
// while intersection continues the rule across the band as its own
// segment (batch 6, blinkless_column_rule_inset_test.go). Without a
// spanner there are no junctions to break at, so intersection paints
// the single continuous segment.
func TestPrintColumnRuleBreak(t *testing.T) {
	t.Parallel()

	for _, breakValue := range []string{"normal", "none"} {
		ops := mc2Ops(t, "A4",
			mc2Base+".mc{column-count:2"+cr2Rule+";column-rule-break:"+breakValue+"}.sp{column-span:all}",
			mc2SpanBody)
		cr2WantRule(t, ops, 110, [2]float64{0, 48}, [2]float64{60, 96})
	}

	ops := mc2Ops(t, "A4",
		mc2Base+".mc{column-count:2"+cr2Rule+";column-rule-break:intersection}.sp{column-span:all}",
		mc2SpanBody)
	cr2WantRule(t, ops, 110, [2]float64{0, 48}, [2]float64{48, 60}, [2]float64{60, 96})

	plain := cr2Ops(t, cr2Rule+";column-rule-break:intersection", mc2Ones(6))
	cr2WantRule(t, plain, 110, [2]float64{0, 36})
}

// TestPrintColumnRuleVisibilityItems covers 102.5.14
// (column-rule-visibility-items). Outer content edges are not gaps
// and never paint (css-gaps-1 3.4). With both columns occupied every
// value paints the centre gap only. With the second column empty,
// between and normal paint no rule while around and all paint the
// centre rule.
func TestPrintColumnRuleVisibilityItems(t *testing.T) {
	t.Parallel()

	body := mc2Ones(6)

	for _, value := range []string{"around", "all", "between", "normal"} {
		ops := cr2Ops(t, cr2Rule+";column-rule-visibility-items:"+value, body)
		cr2WantRule(t, ops, 110, [2]float64{0, 36})
		cr2WantNoRule(t, ops, 0)
		cr2WantNoRule(t, ops, 220)
	}

	// Empty second column: auto fill at 36pt column height packs
	// both items into column 1, leaving column 2 empty.
	empty := cr2Rule + ";column-fill:auto;column-height:36pt"
	ops := cr2Ops(t, empty, mc2Ones(2))
	cr2WantNoRule(t, ops, 110)

	for _, value := range []string{"around", "all"} {
		ops := cr2Ops(t, empty+";column-rule-visibility-items:"+value, mc2Ones(2))
		cr2WantRule(t, ops, 110, [2]float64{0, 36})
		cr2WantNoRule(t, ops, 0)
		cr2WantNoRule(t, ops, 220)
	}

	capped := cr2Ops(t, cr2Rule+";column-rule-visibility-items:around;column-rule-inset-cap-start:10pt", body)
	cr2WantRule(t, capped, 110, [2]float64{10, 36})
	cr2WantNoRule(t, capped, 0)
	cr2WantNoRule(t, capped, 220)

	three := mc2Ops(t, "A4", mc2Base+".mc{column-count:3"+cr2Rule+";column-rule-visibility-items:around}", body)
	cr2WantRule(t, three, 70, [2]float64{0, 24})
	cr2WantRule(t, three, 150, [2]float64{0, 24})
	cr2WantNoRule(t, three, 0)
	cr2WantNoRule(t, three, 220)
}

// TestPrintColumnRuleMalformed asserts CSS error recovery: a bogus
// later declaration leaves the earlier valid winner in force, so the
// malformed document paints the same strokes as the valid control.
func TestPrintColumnRuleMalformed(t *testing.T) {
	t.Parallel()

	body := mc2Ones(6)

	for _, testCase := range []struct{ name, valid, malformed string }{
		{"width bogus", cr2Rule + ";column-rule-width:5pt", ";column-rule-width:bogus"},
		{"style bogus", cr2Rule + ";column-rule-style:dashed", ";column-rule-style:bogus"},
		{"color bogus", cr2Rule + ";column-rule-color:#00ff00", ";column-rule-color:bogus"},
		{"shorthand bogus", cr2Rule, ";column-rule:bogus"},
		{"inset-cap bogus", cr2Rule + ";column-rule-inset-cap:10pt", ";column-rule-inset-cap:bogus"},
		{"inset pair bogus token", cr2Rule + ";column-rule-inset:8pt", ";column-rule-inset:6pt bogus"},
		{"visibility bogus", cr2Rule + ";column-rule-visibility-items:around", ";column-rule-visibility-items:bogus"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			want := cr2Ops(t, testCase.valid, body)
			got := cr2Ops(t, testCase.valid+testCase.malformed, body)

			if !slices.Equal(got.Strokes, want.Strokes) {
				t.Errorf("malformed changed the strokes:\n got %v\nwant %v", got.Strokes, want.Strokes)
			}
		})
	}
}
