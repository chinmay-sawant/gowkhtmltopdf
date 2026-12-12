package convert

import (
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Spanner junctions for column rules (102.5.2, 102.5.4, 102.5.8 to
// 102.5.12), measured on PDF stroke segments at the rules from
// blinkless_column_rules_test.go. The mc2SpanBody fixture with
// column-count:2 gives a rule at x110 in three layout spans from the
// container top: the row above the spanner [0 48], the spanner band
// [48 60] (a 12pt heading line), and the row below [60 96]. The band
// edges are junction endpoints: junction-end insets the bottom of the
// upper segment, junction-start insets the top of the lower segment,
// and column-rule-break:intersection paints a band segment between
// them. PDF Y grows upward, so cr2LayoutSpan converts back to these
// layout offsets.

func crSpannerOps(t *testing.T, extra string) *pdf.PageOps {
	t.Helper()

	return mc2Ops(t, "A4",
		mc2Base+".mc{column-count:2"+cr2Rule+extra+"}.sp{column-span:all}",
		mc2SpanBody)
}

// TestPrintColumnRuleBreakSpannerContinuation covers 102.5.2
// (column-rule-break). The control, the explicit normal value, none,
// and a bogus value alone all paint the two row segments with no rule
// in the spanner band. Intersection continues the rule across the
// band, and junction insets then shorten the band segment at both
// band edges as well as the facing row ends.
func TestPrintColumnRuleBreakSpannerContinuation(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name  string
		extra string
		spans [][2]float64
	}{
		{"control", "", [][2]float64{{0, 48}, {60, 96}}},
		{"normal equals control", ";column-rule-break:normal", [][2]float64{{0, 48}, {60, 96}}},
		{"none paints no band segment", ";column-rule-break:none", [][2]float64{{0, 48}, {60, 96}}},
		{"intersection crosses the band", ";column-rule-break:intersection", [][2]float64{{0, 48}, {48, 60}, {60, 96}}},
		{"intersection with junction insets", ";column-rule-break:intersection;column-rule-inset-junction:3pt",
			[][2]float64{{0, 45}, {51, 57}, {63, 96}}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cr2WantRule(t, crSpannerOps(t, testCase.extra), 110, testCase.spans...)
		})
	}
}

// TestPrintColumnRuleInsetJunctionSpanner covers 102.5.9
// (column-rule-inset-junction), 102.5.10 (-junction-end) and 102.5.11
// (-junction-start). Without a spanner these stay inert (pinned in
// TestPrintColumnRuleJunctionInsets). At a spanner band, end insets
// pull the upper segment end up from 48, start insets push the lower
// segment start down from 60, percentages resolve against the 12pt
// band height, and overlap-join extends the upper end 6pt into the
// band (half the band height, no crossing rule width in multicol).
func TestPrintColumnRuleInsetJunctionSpanner(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name  string
		extra string
		spans [][2]float64
	}{
		{"control", "", [][2]float64{{0, 48}, {60, 96}}},
		{"junction-end 8pt", ";column-rule-inset-junction-end:8pt", [][2]float64{{0, 40}, {60, 96}}},
		{"junction-start 8pt", ";column-rule-inset-junction-start:8pt", [][2]float64{{0, 48}, {68, 96}}},
		{"junction pair fills both", ";column-rule-inset-junction:8pt", [][2]float64{{0, 40}, {68, 96}}},
		{"junction pair start end", ";column-rule-inset-junction:8pt 4pt", [][2]float64{{0, 44}, {68, 96}}},
		{"junction-end percent of band", ";column-rule-inset-junction-end:50%", [][2]float64{{0, 42}, {60, 96}}},
		{"junction-start percent of band", ";column-rule-inset-junction-start:50%", [][2]float64{{0, 48}, {66, 96}}},
		{"junction-end overlap-join extends", ";column-rule-inset-junction-end:overlap-join", [][2]float64{{0, 54}, {60,
			96}}},
		{"junction zero equals control", ";column-rule-inset-junction:0pt", [][2]float64{{0, 48}, {60, 96}}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cr2WantRule(t, crSpannerOps(t, testCase.extra), 110, testCase.spans...)
		})
	}

	// Spanner first: the band is [0 12] and the only row below it is
	// [12 48], so junction-start alone moves its top end.
	body := `<div class=mc><h2 class=sp>SPANHEAD</h2>` +
		`<p>P1</p><p>P2</p><p>P3</p><p>P4</p><p>P5</p><p>P6</p></div>`

	rules := mc2Base + ".mc{column-count:2" + cr2Rule + "}.sp{column-span:all}"

	cr2WantRule(t, mc2Ops(t, "A4", rules, body), 110, [2]float64{12, 48})

	rulesStart := mc2Base + ".mc{column-count:2" + cr2Rule +
		";column-rule-inset-junction-start:8pt}.sp{column-span:all}"
	cr2WantRule(t, mc2Ops(t, "A4", rulesStart, body), 110, [2]float64{20, 48})
}

// TestPrintColumnRuleInsetSpannerSides covers 102.5.4
// (column-rule-inset), 102.5.8 (column-rule-inset-end) and 102.5.12
// (column-rule-inset-start) at a spanner. Each side shorthand sets
// the cap inset at the container edge and the junction inset at the
// spanner band on that side. The full shorthand without a slash
// copies its cap values into the junction values.
func TestPrintColumnRuleInsetSpannerSides(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name  string
		extra string
		spans [][2]float64
	}{
		{"inset-start cap and junction", ";column-rule-inset-start:12pt", [][2]float64{{12, 48}, {72, 96}}},
		{"inset-end cap and junction", ";column-rule-inset-end:12pt", [][2]float64{{0, 36}, {60, 84}}},
		{"inset shorthand copies cap to junction", ";column-rule-inset:14pt", [][2]float64{{14, 34}, {74, 82}}},
		{"inset shorthand slash split", ";column-rule-inset:6pt / 10pt", [][2]float64{{6, 38}, {70, 90}}},
		{"inset zero equals control", ";column-rule-inset:0pt", [][2]float64{{0, 48}, {60, 96}}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cr2WantRule(t, crSpannerOps(t, testCase.extra), 110, testCase.spans...)
		})
	}
}

// TestPrintColumnRuleInsetSpannerMalformed asserts CSS error
// recovery at the spanner: a bogus later declaration leaves the
// earlier valid winner in force, so the malformed document paints
// the same strokes as the valid control.
func TestPrintColumnRuleInsetSpannerMalformed(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct{ name, valid, malformed string }{
		{"break bogus", ";column-rule-break:intersection", ";column-rule-break:bogus"},
		{"junction-end bogus", ";column-rule-inset-junction-end:8pt", ";column-rule-inset-junction-end:bogus"},
		{"junction pair bogus token", ";column-rule-inset-junction:8pt 4pt", ";column-rule-inset-junction:6pt bogus"},
		{"inset-start bogus", ";column-rule-inset-start:12pt", ";column-rule-inset-start:bogus"},
		{"inset-end bogus", ";column-rule-inset-end:12pt", ";column-rule-inset-end:bogus"},
		{"inset shorthand bogus token", ";column-rule-inset:14pt", ";column-rule-inset:6pt bogus"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			want := crSpannerOps(t, testCase.valid)
			got := crSpannerOps(t, testCase.valid+testCase.malformed)

			if !slices.Equal(got.Strokes, want.Strokes) {
				t.Errorf("malformed changed the strokes:\n got %v\nwant %v", got.Strokes, want.Strokes)
			}
		})
	}
}
