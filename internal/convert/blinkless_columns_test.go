package convert

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Multicol fixtures (99.4): container 220pt wide, gap 20pt, 10pt type on a
// 12pt line. One-line paragraphs are 12pt tall, so column offsets are plain
// arithmetic: count 2 gives 100pt columns at x 0 and 120, count 3 gives 60pt
// columns at x 0, 80 and 160. PDF Y grows up, so a line 36pt lower on the
// page has Y 36 less than the first line, whose baseline sits at 832.42pt
// on A4 with margin 0.
const mc2Base = ".mc{width:220pt;column-gap:20pt;font-size:10pt;line-height:12pt}" +
	".mc p{margin:0}.mc h2{margin:0;font-size:10pt;line-height:12pt}"

// mc2SpanBody: unequal paragraphs (1, 3, then 2, 1, 3 lines) around a heading.
const mc2SpanBody = `<div class=mc><p>A1</p><p>B1<br>B2<br>B3</p>` +
	`<h2 class=sp>SPANHEAD</h2><p>C1<br>C2</p><p>D1</p><p>E1<br>E2<br>E3</p></div>`

func mc2PDF(t *testing.T, pageSize, rules, body string) []byte {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:` + pageSize + `;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	return runPDF(t, req)
}

func mc2Ops(t *testing.T, pageSize, rules, body string) *pdf.PageOps {
	t.Helper()

	ops, err := pdf.ParsePageOps(mc2PDF(t, pageSize, rules, body))
	if err != nil {
		t.Fatal(err)
	}

	return ops
}

func mc2Ones(count int) string {
	var body strings.Builder

	body.WriteString("<div class=mc>")

	for idx := 1; idx <= count; idx++ {
		body.WriteString("<p>P")
		body.WriteString(intString(idx))
		body.WriteString("</p>")
	}

	body.WriteString("</div>")

	return body.String()
}

func intString(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}

	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

func mc2Text(t *testing.T, ops *pdf.PageOps, text string) pdf.TextRun {
	t.Helper()

	for _, run := range ops.Texts {
		if run.Text == text {
			return run
		}
	}

	t.Fatalf("text %q not painted in %v", text, ops.Texts)

	return pdf.TextRun{}
}

func mc2Near(got, want float64) bool { return math.Abs(got-want) <= 0.05 }

func mc2WantText(t *testing.T, ops *pdf.PageOps, text string, x, y float64) {
	t.Helper()

	run := mc2Text(t, ops, text)
	if !mc2Near(run.X, x) || (y != 0 && !mc2Near(run.Y, y)) {
		t.Errorf("text %q at x%.2f y%.2f, want x%.2f y%.2f", text, run.X, run.Y, x, y)
	}
}

func mc2FillWidths(t *testing.T, ops *pdf.PageOps, wantW float64) {
	t.Helper()

	const wantCount = 6

	xs := make([]float64, 0, len(ops.Fills))

	for _, fill := range ops.Fills {
		if !mc2Near(fill.W, wantW) || !mc2Near(fill.H, 12) {
			t.Errorf("fill %+v, want w%.1f h12", fill, wantW)
		}

		xs = append(xs, fill.X)
	}

	if len(xs) != wantCount {
		t.Errorf("fills %v, want %d fills", ops.Fills, wantCount)
	}
}

// TestPrintMulticolCount covers 99.4.1 (column-count). Count 2 puts P4 in
// the second column at x120 with 100pt-wide paragraph fills; count 3 puts
// P3 at x80 and P5 at x160 with 60pt fills. The control (no declaration)
// stacks every paragraph at x0.
func TestPrintMulticolCount(t *testing.T) {
	t.Parallel()

	body := mc2Ones(6)

	control := mc2Ops(t, "A4", mc2Base, body)
	if run := mc2Text(t, control, "P6"); !mc2Near(run.X, 0) ||
		!mc2Near(mc2Text(t, control, "P1").Y-run.Y, 60) {
		t.Errorf("control P6 %+v stacks below P1, want x0 and 60pt lower", run)
	}

	count2 := mc2Ops(t, "A4", mc2Base+".mc{column-count:2}.mc p{background:red}", body)
	mc2WantText(t, count2, "P3", 0, 808.42)
	mc2WantText(t, count2, "P4", 120, 832.42)
	mc2FillWidths(t, count2, 100)

	count3 := mc2Ops(t, "A4", mc2Base+".mc{column-count:3}.mc p{background:red}", body)
	mc2WantText(t, count3, "P3", 80, 832.42)
	mc2WantText(t, count3, "P5", 160, 832.42)
	mc2FillWidths(t, count3, 60)

	// The same count on the unequal spanner body: E starts the second
	// column below the heading, at the heading's own line.
	span := mc2Ops(t, "A4", mc2Base+".mc{column-count:2}.sp{column-span:all}", mc2SpanBody)
	mc2WantText(t, span, "E1", 120, 784.42)
	mc2WantText(t, span, "C1", 0, 784.42)
}

// TestPrintMulticolWidth covers 99.4.5 (column-width). Width 100pt in
// 220pt with a 20pt gap fits two columns (240/120); width 60pt fits three
// (240/80). The used width stretches to fill, so fills are 100pt and 60pt.
func TestPrintMulticolWidth(t *testing.T) {
	t.Parallel()

	body := mc2Ones(6)

	width100 := mc2Ops(t, "A4", mc2Base+".mc{column-width:100pt}.mc p{background:red}", body)
	mc2WantText(t, width100, "P4", 120, 832.42)
	mc2FillWidths(t, width100, 100)

	width60 := mc2Ops(t, "A4", mc2Base+".mc{column-width:60pt}.mc p{background:red}", body)
	mc2WantText(t, width60, "P3", 80, 832.42)
	mc2WantText(t, width60, "P5", 160, 832.42)
	mc2FillWidths(t, width60, 60)

	// Both set: the count wins as a cap. 3 x 100pt + gaps needs 340pt, so
	// the used count drops to 2 at 100pt each.
	both := mc2Ops(t, "A4", mc2Base+".mc{column-width:100pt;column-count:3}.mc p{background:red}", body)
	mc2WantText(t, both, "P4", 120, 832.42)
	mc2FillWidths(t, both, 100)

	// Explicit auto is the one-column control.
	auto := mc2Ops(t, "A4", mc2Base+".mc{column-width:auto}", body)
	if run := mc2Text(t, auto, "P6"); !mc2Near(run.X, 0) {
		t.Errorf("column-width:auto P6 %+v, want x0 stacked control", run)
	}
}

// TestPrintMulticolColumns covers 99.4.7 (columns shorthand). Each form
// gets its own case: count only, width only, both in either order, the
// count capped by the width, the Multicol-2 slash height, and the reset of
// an earlier longhand in both directions.
func TestPrintMulticolColumns(t *testing.T) {
	t.Parallel()

	body := mc2Ones(6)

	for _, testCase := range []struct{ name, decl string }{
		{"count only", ".mc{columns:2}"},
		{"width only", ".mc{columns:100pt}"},
		{"width then count", ".mc{columns:100pt 2}"},
		{"count then width", ".mc{columns:2 100pt}"},
		{"width caps count", ".mc{columns:100pt 3}"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ops := mc2Ops(t, "A4", mc2Base+testCase.decl+".mc p{background:red}", body)
			mc2WantText(t, ops, "P4", 120, 832.42)
			mc2FillWidths(t, ops, 100)
		})
	}

	// Slash height: columns:2 / 36pt with fill auto puts P7 in a second
	// row 36pt below P1, exactly like column-height:36pt does.
	ten := mc2Ops(t, "A4", mc2Base+".mc{columns:2 / 36pt;column-fill:auto}", mc2Ones(10))
	mc2WantText(t, ten, "P7", 0, 796.42)
	mc2WantText(t, ten, "P10", 120, 796.42)

	// The shorthand resets both longhands before applying its tokens.
	resetWidth := mc2Ops(t, "A4", mc2Base+".mc{column-width:60pt;columns:2}", body)
	mc2WantText(t, resetWidth, "P3", 0, 808.42)
	mc2WantText(t, resetWidth, "P4", 120, 832.42)

	resetCount := mc2Ops(t, "A4", mc2Base+".mc{column-count:3;columns:100pt}", body)
	mc2WantText(t, resetCount, "P4", 120, 832.42)

	// A longhand after the shorthand applies on top of the reset values:
	// count 3 from the shorthand, capped to 2 by the later 100pt width.
	lateWidth := mc2Ops(t, "A4", mc2Base+".mc{columns:3;column-width:100pt}", body)
	mc2WantText(t, lateWidth, "P4", 120, 832.42)
	mc2WantText(t, lateWidth, "P5", 120, 820.42)
}

// TestPrintMulticolSpan covers 99.4.4 (column-span). With span:all the
// heading fills the full 220pt and the paragraphs after it start a fresh
// balanced segment below it. Without the span the heading is one 100pt
// column item and the following paragraphs continue in the second column
// from its top.
func TestPrintMulticolSpan(t *testing.T) {
	t.Parallel()

	span := mc2Ops(t, "A4", mc2Base+".mc{column-count:2}.sp{column-span:all;background:red}", mc2SpanBody)

	if len(span.Fills) != 1 {
		t.Fatalf("span fills %v, want the single heading fill", span.Fills)
	}

	head := span.Fills[0]
	if !mc2Near(head.X, 0) || !mc2Near(head.W, 220) || !mc2Near(head.H, 12) || !mc2Near(head.Y, 793.89) {
		t.Errorf("spanner fill %+v, want x0 y793.89 w220 h12", head)
	}

	// B splits after two lines, as Chrome does: the row is three lines tall.
	mc2WantText(t, span, "B3", 120, 808.42)
	mc2WantText(t, span, "SPANHEAD", 0, 796.42)
	mc2WantText(t, span, "C1", 0, 784.42)
	mc2WantText(t, span, "E1", 120, 784.42)

	mc2CheckSpanNone(t)
}

// mc2CheckSpanNone pins the no-span and explicit column-span:none cases.
func mc2CheckSpanNone(t *testing.T) {
	t.Helper()

	none := mc2Ops(t, "A4", mc2Base+".mc{column-count:2}.sp{background:red}", mc2SpanBody)
	if len(none.Fills) != 1 || !mc2Near(none.Fills[0].W, 100) || !mc2Near(none.Fills[0].X, 0) {
		t.Errorf("column heading fills %v, want one 100pt fill at x0", none.Fills)
	}

	mc2WantText(t, none, "SPANHEAD", 0, 784.42)
	mc2WantText(t, none, "C1", 120, 832.42)
	mc2WantText(t, none, "E3", 120, 772.42)

	explicit := mc2Ops(t, "A4", mc2Base+".mc{column-count:2}.sp{column-span:none;background:red}", mc2SpanBody)
	if !slices.Equal(explicit.Texts, none.Texts) || !slices.Equal(explicit.Fills, none.Fills) {
		t.Errorf("column-span:none differs from the no-span control")
	}
}

// TestPrintMulticolFill covers 99.4.2 (column-fill). Balance splits six
// one-line paragraphs 3 and 3. Auto against a 48pt container height fills
// the first column with four before starting the second (4 and 2). Auto
// with no height fills the first column to the page bottom.
func TestPrintMulticolFill(t *testing.T) {
	t.Parallel()

	body := mc2Ones(6)

	balance := mc2Ops(t, "A4", mc2Base+".mc{column-count:2}", body)
	mc2WantText(t, balance, "P4", 120, 832.42)

	explicit := mc2Ops(t, "A4", mc2Base+".mc{column-count:2;column-fill:balance}", body)
	if !slices.Equal(explicit.Texts, balance.Texts) {
		t.Errorf("explicit balance differs from the default control")
	}

	auto := mc2Ops(t, "A4", mc2Base+".mc{column-count:2;height:48pt;column-fill:auto}", body)
	mc2WantText(t, auto, "P4", 0, 796.42)
	mc2WantText(t, auto, "P5", 120, 832.42)

	autoNoHeight := mc2Ops(t, "A4", mc2Base+".mc{column-count:2;column-fill:auto}", body)
	mc2WantText(t, autoNoHeight, "P6", 0, 772.42)

	// Auto against a definite height after a spanner: the first segment
	// and the heading use 48pt, so the following segment has one 12pt line
	// a column, and what does not fit goes to columns past the last one.
	// Chrome 143 places C1, D1 and E1 the same way.
	spannerAuto := mc2Ops(t, "A4",
		mc2Base+".mc{column-count:2;height:60pt;column-fill:auto}.sp{column-span:all}", mc2SpanBody)

	if spannerAuto.Pages != 1 {
		t.Fatalf("spanner auto-fill pages %d, want 1", spannerAuto.Pages)
	}

	mc2WantText(t, spannerAuto, "C1", 0, 784.42)
	mc2WantText(t, spannerAuto, "C2", 120, 784.42)
	mc2WantText(t, spannerAuto, "D1", 240, 784.42)
	mc2WantText(t, spannerAuto, "E1", 360, 784.42)
}

// TestPrintMulticolHeight covers 99.4.3 (column-height). A 36pt column
// holds three 12pt paragraphs per column; the next three open a second
// row 36pt below the first. The auto control stacks all ten in column one.
func TestPrintMulticolHeight(t *testing.T) {
	t.Parallel()

	body := mc2Ones(10)

	capped := mc2Ops(t, "A4", mc2Base+".mc{column-count:2;column-height:36pt;column-fill:auto}", body)
	mc2WantText(t, capped, "P4", 120, 832.42)
	mc2WantText(t, capped, "P7", 0, 796.42)
	mc2WantText(t, capped, "P10", 120, 796.42)

	auto := mc2Ops(t, "A4", mc2Base+".mc{column-count:2;column-height:auto;column-fill:auto}", body)
	mc2WantText(t, auto, "P7", 0, 760.42)
	mc2WantText(t, auto, "P10", 0, 724.42)
}

// TestPrintMulticolWrap covers 99.4.6 (column-wrap). With a 36pt column
// height, wrap and auto both open a second row for P7 to P10. Nowrap
// keeps one row only and the remaining paragraphs are not painted.
func TestPrintMulticolWrap(t *testing.T) {
	t.Parallel()

	body := mc2Ones(10)

	const rowRules = ".mc{column-count:2;column-height:36pt;column-fill:auto"

	wrapped := mc2Ops(t, "A4", mc2Base+rowRules+";column-wrap:wrap}", body)
	mc2WantText(t, wrapped, "P7", 0, 796.42)
	mc2WantText(t, wrapped, "P10", 120, 796.42)

	auto := mc2Ops(t, "A4", mc2Base+rowRules+"}", body)
	if !slices.Equal(auto.Texts, wrapped.Texts) {
		t.Errorf("column-wrap:auto with a definite column-height differs from wrap")
	}

	nowrap := mc2Ops(t, "A4", mc2Base+rowRules+";column-wrap:nowrap}", body)

	// nowrap keeps one row and adds overflow columns to the side. Widows
	// apply to the lines of one block, so P10 sits alone, as in Chrome.
	mc2WantText(t, nowrap, "P1", 0, 832.42)
	mc2WantText(t, nowrap, "P4", 120, 832.42)
	mc2WantText(t, nowrap, "P7", 240, 832.42)
	mc2WantText(t, nowrap, "P9", 240, 808.42)
	mc2WantText(t, nowrap, "P10", 360, 832.42)

	if nowrap.Pages != 1 {
		t.Errorf("nowrap pages %d, want 1", nowrap.Pages)
	}
}

// TestPrintMulticolPageOverflow pins the first overflow onto page two.
// Twenty one-line paragraphs on a 220x100pt page in two balanced columns:
// QA to QH fill column one and QI to QP column two on page one, then QQ
// to QT balance on page two, as headless Chrome prints. The text reads down each column in turn.
func TestPrintMulticolPageOverflow(t *testing.T) {
	t.Parallel()

	var body strings.Builder

	body.WriteString("<div class=mc>")

	for idx := range 20 {
		body.WriteString("<p>Q")
		body.WriteRune(rune('A' + idx))
		body.WriteString("</p>")
	}

	body.WriteString("</div>")

	data := mc2PDF(t, "220pt 100pt", mc2Base+".mc{column-count:2}", body.String())

	ops, err := pdf.ParsePageOps(data)
	if err != nil {
		t.Fatal(err)
	}

	if ops.Pages != 2 {
		t.Fatalf("pages %d, want 2; texts %v", ops.Pages, ops.Texts)
	}

	for _, label := range []string{"QA", "QH", "QI", "QP"} {
		if run := mc2Text(t, ops, label); run.Page != 0 {
			t.Errorf("%s on page %d, want page 0", label, run.Page)
		}
	}

	mc2CheckOverflowRuns(t, ops)
	mc2CheckOverflowSemantic(t, data)
}

// mc2CheckOverflowRuns pins the first overflow runs on page 2.
func mc2CheckOverflowRuns(t *testing.T, ops *pdf.PageOps) {
	t.Helper()

	first := mc2Text(t, ops, "QQ")
	if first.Page != 1 || !mc2Near(first.X, 0) || !mc2Near(first.Y, 90.533) {
		t.Errorf("first overflow QQ %+v, want page 1 at x0 y90.533", first)
	}

	if run := mc2Text(t, ops, "QS"); run.Page != 1 || !mc2Near(run.X, 120) || !mc2Near(run.Y, 90.533) {
		t.Errorf("QS %+v, want page 1 at x120 y90.533", run)
	}

	if run := mc2Text(t, ops, "QT"); run.Page != 1 || !mc2Near(run.X, 120) || !mc2Near(run.Y, 78.533) {
		t.Errorf("last overflow QT %+v, want page 1 at x120 y78.533", run)
	}
}

// mc2CheckOverflowSemantic pins the semantic page split at QQ.
func mc2CheckOverflowSemantic(t *testing.T, data []byte) {
	t.Helper()

	doc, err := pdf.ParseSemantic(data)
	if err != nil {
		t.Fatal(err)
	}

	if len(doc.Pages) != 2 || !strings.Contains(doc.Pages[0].Text, "QP") ||
		strings.Contains(doc.Pages[0].Text, "QQ") || !strings.HasPrefix(doc.Pages[1].Text, "QQ") {
		t.Fatalf("semantic pages %v, want QQ first on page two only", doc.Pages)
	}
}

// TestPrintMulticolAnonBalance covers direct anonymous text in a balanced
// auto-height multicol. Twenty-six two-letter tokens wrap to five 12pt
// lines at the 100pt column width. Balance used to drop the fifth line:
// the band cut at total/2 = 30pt fell mid-line and the anchor shift pushed
// the last line past the used-height limit. The control is the same text
// with column-fill:auto, which paints all five lines in column one.
func TestPrintMulticolAnonBalance(t *testing.T) {
	t.Parallel()

	const body = `<div class=mc>AA BB CC DD EE FF GG HH II JJ KK LL MM NN OO PP QQ RR SS TT UU VV WW XX YY ZZ.</div>`

	wantLines := []string{
		"AA BB CC DD EE FF",
		"GG HH II JJ KK LL",
		"MM NN OO PP QQ",
		"RR SS TT UU VV",
		"WW XX YY ZZ.",
	}

	balanced := mc2Ops(t, "A4", mc2Base+".mc{column-count:2}", body)

	if balanced.Pages != 1 || len(balanced.Texts) != len(wantLines) {
		t.Fatalf("balanced anon pages %d texts %v, want one page with %d lines",
			balanced.Pages, balanced.Texts, len(wantLines))
	}

	columns := map[float64]int{}

	for _, line := range wantLines {
		run := mc2Text(t, balanced, line)

		switch {
		case mc2Near(run.X, 0):
			columns[0]++
		case mc2Near(run.X, 120):
			columns[120]++
		default:
			t.Errorf("anon line %q at x%.2f, want column x0 or x120", line, run.X)
		}
	}

	if columns[0] == 0 || columns[120] == 0 {
		t.Errorf("balanced anon lines split %v across columns, want both columns used", columns)
	}

	mc2WantText(t, balanced, wantLines[0], 0, 832.42)
	mc2WantText(t, balanced, wantLines[len(wantLines)-1], 120, 0)

	mc2CheckAnonAuto(t, body, wantLines)
}

// mc2CheckAnonAuto pins the column-fill:auto control: every line in
// the first column at x0.
func mc2CheckAnonAuto(t *testing.T, body string, wantLines []string) {
	t.Helper()

	auto := mc2Ops(t, "A4", mc2Base+".mc{column-count:2;column-fill:auto}", body)

	if len(auto.Texts) != len(wantLines) {
		t.Fatalf("auto anon texts %v, want %d lines", auto.Texts, len(wantLines))
	}

	for _, line := range wantLines {
		if run := mc2Text(t, auto, line); !mc2Near(run.X, 0) {
			t.Errorf("auto anon line %q at x%.2f, want x0 control", line, run.X)
		}
	}
}

// TestPrintMulticolMalformed asserts CSS error recovery for every 99.4
// property: a bogus later value leaves the earlier valid winner in force,
// so the malformed document paints exactly like the valid control. The
// gate is validMulticolCascadeValue in style_multicol_props.go, dispatched
// from validCascadeValue in style_cascade.go.
func TestPrintMulticolMalformed(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name      string
		pageSize  string
		valid     string
		malformed string
		body      string
	}{
		{"column-count bogus", "A4", ".mc{column-count:2}", ".mc{column-count:2;column-count:bogus}", mc2Ones(6)},
		{"column-count zero", "A4", ".mc{column-count:2}", ".mc{column-count:2;column-count:0}", mc2Ones(6)},
		{"column-width bogus", "A4", ".mc{column-width:60pt}", ".mc{column-width:60pt;column-width:bogus}", mc2Ones(6)},
		{"column-width negative", "A4", ".mc{column-width:60pt}", ".mc{column-width:60pt;column-width:-5pt}", mc2Ones(6)},
		{"columns bogus", "A4", ".mc{columns:2}", ".mc{columns:2;columns:bogus}", mc2Ones(6)},
		{"column-height bogus", "A4", ".mc{column-count:2;column-height:36pt;column-fill:auto}",
			".mc{column-count:2;column-height:36pt;column-height:bogus;column-fill:auto}", mc2Ones(10)},
		{"column-fill bogus", "A4", ".mc{column-count:2;height:48pt;column-fill:auto}",
			".mc{column-count:2;height:48pt;column-fill:auto;column-fill:bogus}", mc2Ones(6)},
		{"column-span bogus", "A4", ".mc{column-count:2}.sp{column-span:all;background:red}",
			".mc{column-count:2}.sp{column-span:all;column-span:bogus;background:red}", mc2SpanBody},
		{"column-wrap bogus", "A4", ".mc{column-count:2;column-height:36pt;column-wrap:nowrap;column-fill:auto}",
			".mc{column-count:2;column-height:36pt;column-wrap:nowrap;column-wrap:bogus;column-fill:auto}", mc2Ones(10)},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			want := mc2Ops(t, testCase.pageSize, mc2Base+testCase.valid, testCase.body)
			got := mc2Ops(t, testCase.pageSize, mc2Base+testCase.malformed, testCase.body)

			if !slices.Equal(got.Texts, want.Texts) || !slices.Equal(got.Fills, want.Fills) {
				t.Errorf("malformed changed the result:\n got %v fills %v\nwant %v fills %v",
					got.Texts, got.Fills, want.Texts, want.Fills)
			}
		})
	}
}
