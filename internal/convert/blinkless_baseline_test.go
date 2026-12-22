package convert

import (
	"encoding/base64"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// baselineBytes converts a one-page A4 document and returns the PDF bytes,
// for tests that need semantic extraction in addition to page ops.
func baselineBytes(t *testing.T, rules, body string) []byte {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.SmartShrinking = false

	data := runPDF(t, req)
	if pageCount(data) != 1 {
		t.Fatalf("expected one page, got %d", pageCount(data))
	}

	return data
}

// baselineRun returns the run with exactly this text.
func baselineRun(t *testing.T, ops *pdf.PageOps, text string) pdf.TextRun {
	t.Helper()

	for _, run := range ops.Texts {
		if run.Text == text {
			return run
		}
	}

	t.Fatalf("no text run %q in %v", text, ops.Texts)

	return pdf.TextRun{}
}

// baselineRuns returns every run with exactly this text.
func baselineRuns(ops *pdf.PageOps, text string) []pdf.TextRun {
	var runs []pdf.TextRun

	for _, run := range ops.Texts {
		if run.Text == text {
			runs = append(runs, run)
		}
	}

	return runs
}

// baselineJoinedText concatenates run texts in paint (stream) order.
func baselineJoinedText(ops *pdf.PageOps) string {
	var out strings.Builder

	for _, run := range ops.Texts {
		out.WriteString(run.Text)
	}

	return out.String()
}

// 98.3.10 vertical-align: super raises by 0.4em, sub lowers by 0.2em, a length
// raises by that length, a percentage takes line-height. A malformed
// lower-specificity declaration does not override the valid inline winner.
func TestPrintBaselineVerticalAlign(t *testing.T) {
	t.Parallel()

	const rules = "p{font-size:10pt;line-height:14pt}"

	const body = `<p>base<span style="vertical-align:%s">mark</span></p>`

	shift := func(decl, extra string) float64 {
		ops := printBoxOps(t, rules+extra, strings.Replace(body, "%s", decl, 1), false)

		base := baselineRun(t, ops, "base")
		mark := baselineRun(t, ops, "mark")

		return mark.Y - base.Y
	}

	if got := shift("baseline", ""); math.Abs(got) > 0.01 {
		t.Fatalf("baseline control shift = %g, want 0", got)
	}

	for _, testCase := range []struct {
		decl, extra string
		want        float64
	}{
		{"super", "", 4},
		{"sub", "", -2},
		{"3pt", "", 3},
		{"-1pt", "", -1},
		{"50%", "", 7},
		{"super", "span{vertical-align:bogus}", 4},
		{"3pt", "span{vertical-align:sideways}", 3},
	} {
		if got := shift(testCase.decl, testCase.extra); math.Abs(got-testCase.want) > 0.01 {
			t.Errorf("vertical-align:%s extra:%q shift = %g, want %g", testCase.decl, testCase.extra, got, testCase.want)
		}
	}

	baselineCheckVerticalAlignAtomic(t)
}

// baselineCheckVerticalAlignAtomic pins atomic inline image
// rise for baseline and super vertical-align.
func baselineCheckVerticalAlignAtomic(t *testing.T) {
	t.Helper()

	// Atomic inline boxes use the same effective shift through
	// alignedInlineTop and atomicInlineAlign. The rise is measured within
	// the document, image bottom edge against the shared text baseline:
	// super lifts the bottom edge 4pt above the baseline (0.4em at 10pt),
	// the same shift text gets. A cross-document top delta cannot show
	// this because the image defines the line top in both documents.
	logo, err := os.ReadFile("../../testdata/golden/logo.png")
	if err != nil {
		t.Fatal(err)
	}

	img := `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(logo) + `" style="vertical-align:%s">`
	imgRise := func(decl, extra string) float64 {
		imgRules := "p{font-size:10pt;line-height:14pt}img{width:20pt;height:20pt}" + extra
		ops := printBoxOps(t, imgRules, "<p>x"+strings.Replace(img, "%s", decl, 1)+"</p>", false)

		if len(ops.Images) != 1 {
			t.Fatalf("images %v", ops.Images)
		}

		return ops.Images[0].Y - baselineRun(t, ops, "x").Y
	}

	if delta := imgRise("baseline", ""); math.Abs(delta) > 0.01 {
		t.Fatalf("image baseline rise = %g, want 0", delta)
	}

	if delta := imgRise("super", ""); math.Abs(delta-4) > 0.01 {
		t.Errorf("image super rise = %g, want 4", delta)
	}

	if delta := imgRise("super", "img{vertical-align:bogus}"); math.Abs(delta-4) > 0.01 {
		t.Errorf("image malformed super rise = %g, want 4", delta)
	}
}

// 98.3.4 direction: rtl moves the start-aligned line to the right edge.
// A malformed lower-specificity declaration keeps the valid winner.
func TestPrintBaselineDirection(t *testing.T) {
	t.Parallel()

	const body = `<div style="direction:%s">mark</div>`

	const rules = "div{width:200pt;font-size:10pt}"

	x := func(decl, extra string) float64 {
		ops := printBoxOps(t, rules+extra, strings.Replace(body, "%s", decl, 1), false)

		return baselineRun(t, ops, "mark").X
	}

	ltr, rtl := x("ltr", ""), x("rtl", "")

	if ltr > 1 {
		t.Errorf("ltr mark X = %g, want near 0", ltr)
	}

	if rtl < 150 {
		t.Errorf("rtl mark X = %g, want near the 200pt right edge", rtl)
	}

	if got := x("rtl", "div{direction:bogus}"); math.Abs(got-rtl) > 0.01 {
		t.Errorf("malformed direction X = %g, want rtl %g", got, rtl)
	}

	if got := x("ltr", "div{direction:sideways}"); math.Abs(got-ltr) > 0.01 {
		t.Errorf("malformed ltr X = %g, want %g", got, ltr)
	}
}

// 98.3.9 unicode-bidi: bidi-override under rtl reverses run order in the PDF
// stream and in semantic extraction. RTL with unicode-bidi:normal keeps
// logical order. A malformed lower-specificity declaration keeps the override.
func TestPrintBaselineUnicodeBidi(t *testing.T) {
	t.Parallel()

	const rules = "p{font-size:12pt}"

	const body = `<p><span style="direction:rtl;unicode-bidi:%s">ABC 123</span></p>`

	text := func(decl, extra string) string {
		doc := strings.Replace(body, "%s", decl, 1)
		ops := printBoxOps(t, rules+extra, doc, false)
		joined := baselineJoinedText(ops)

		semantic, err := pdf.ParseSemantic(baselineBytes(t, rules+extra, doc))
		if err != nil {
			t.Fatal(err)
		}

		if semantic.DocumentText() != joined {
			t.Fatalf("%s: semantic %q != ops %q", decl, semantic.DocumentText(), joined)
		}

		return joined
	}

	if got := text("normal", ""); !strings.Contains(got, "ABC 123") {
		t.Errorf("unicode-bidi:normal text = %q, want ABC 123", got)
	}

	override := text("bidi-override", "")
	if !strings.Contains(override, "123 ABC") {
		t.Errorf("unicode-bidi:bidi-override text = %q, want 123 ABC", override)
	}

	if got := text("bidi-override", "span{unicode-bidi:bogus}"); got != override {
		t.Errorf("malformed unicode-bidi text = %q, want %q", got, override)
	}

	if got := text("isolate-override", ""); got != override {
		t.Errorf("unicode-bidi:isolate-override text = %q, want %q", got, override)
	}
}

// 98.3.11 writing-mode: vertical-rl with upright orientation stacks one glyph
// per step down a column anchored at the block's right edge. Horizontal-tb
// keeps one run on one baseline. A malformed lower-specificity declaration
// keeps the valid mode.
func TestPrintBaselineWritingMode(t *testing.T) {
	t.Parallel()

	const body = `<div style="width:200pt;font-size:10pt;text-orientation:upright%s">AB</div>`

	opsFor := func(extraStyle, extraRules string) *pdf.PageOps {
		doc := strings.Replace(body, "%s", extraStyle, 1)

		return printBoxOps(t, extraRules, doc, false)
	}

	horizontal := opsFor("", "")
	if runs := baselineRuns(horizontal, "AB"); len(runs) != 1 {
		t.Fatalf("horizontal runs = %v, want one AB run", horizontal.Texts)
	}

	if got := baselineRun(t, horizontal, "AB"); got.X > 1 {
		t.Errorf("horizontal AB X = %g, want near 0", got.X)
	}

	vertical := opsFor(`;writing-mode:vertical-rl`, "")
	a, b := baselineRun(t, vertical, "A"), baselineRun(t, vertical, "B")

	if math.Abs(a.X-b.X) > 0.01 {
		t.Errorf("vertical upright A.X=%g B.X=%g, want one column", a.X, b.X)
	}

	if a.X < 150 {
		t.Errorf("vertical upright A.X=%g, want near the 200pt block right edge", a.X)
	}

	if b.Y >= a.Y {
		t.Errorf("vertical upright A.Y=%g B.Y=%g, want B below A in PDF space", a.Y, b.Y)
	}

	bogus := opsFor(`;writing-mode:vertical-rl`, "div{writing-mode:bogus}")
	if got := baselineRun(t, bogus, "A"); math.Abs(got.Y-a.Y) > 0.01 || math.Abs(got.X-a.X) > 0.01 {
		t.Errorf("malformed writing-mode A = %+v, want %+v", got, a)
	}

	// Inline-level writing-mode on the span itself stacks the same way.
	spanOps := printBoxOps(t, "span{font-size:10pt}",
		`<p><span style="writing-mode:vertical-rl;text-orientation:upright">AB</span></p>`, false)

	sa, sb := baselineRun(t, spanOps, "A"), baselineRun(t, spanOps, "B")

	if math.Abs(sa.X-sb.X) > 0.01 || sb.Y >= sa.Y {
		t.Errorf("span vertical upright A=%+v B=%+v, want same column, B below A", sa, sb)
	}
}

// 98.3.8 text-orientation: upright stacks glyphs unrotated (one run per
// glyph); mixed and sideways keep one rotated run. A malformed
// lower-specificity declaration keeps the upright winner.
func TestPrintBaselineTextOrientation(t *testing.T) {
	t.Parallel()

	const body = `<div style="width:200pt;font-size:10pt;writing-mode:vertical-rl%s">AB</div>`

	opsFor := func(extraStyle, extraRules string) *pdf.PageOps {
		doc := strings.Replace(body, "%s", extraStyle, 1)

		return printBoxOps(t, extraRules, doc, false)
	}

	upright := opsFor(`;text-orientation:upright`, "")
	a, b := baselineRun(t, upright, "A"), baselineRun(t, upright, "B")

	if math.Abs(a.X-b.X) > 0.01 || b.Y >= a.Y {
		t.Errorf("upright A=%+v B=%+v, want same column, B below A", a, b)
	}

	if a.X < 150 {
		t.Errorf("upright A.X=%g, want near the 200pt right edge", a.X)
	}

	for _, decl := range []string{"", ";text-orientation:mixed", ";text-orientation:sideways"} {
		ops := opsFor(decl, "")
		if runs := baselineRuns(ops, "AB"); len(runs) != 1 {
			t.Errorf("text-orientation:%q runs = %v, want one rotated AB run", decl, ops.Texts)
		}
	}

	bogus := opsFor(`;text-orientation:upright`, "div{text-orientation:bogus}")
	if got := baselineRun(t, bogus, "A"); math.Abs(got.Y-a.Y) > 0.01 || math.Abs(got.X-a.X) > 0.01 {
		t.Errorf("malformed text-orientation A = %+v, want %+v", got, a)
	}
}

// 98.3.7 text-combine-upright: a digit run within the cap paints as one
// upright cell. As in Chrome, the text's ascent and descent are centred in the
// 1em cell, so its PDF origin sits 11.854pt below the rotated control's origin
// (the top of the column). Over-cap runs stay rotated. A malformed
// lower-specificity declaration keeps the valid combine winner.
func TestPrintBaselineTextCombineUpright(t *testing.T) {
	t.Parallel()

	const body = `<div style="width:200pt;font-size:14pt;writing-mode:vertical-rl%s">2026</div>`

	y := func(extraStyle, extraRules, text string) float64 {
		doc := strings.Replace(body, "%s", extraStyle, 1)
		doc = strings.Replace(doc, "2026", text, 1)
		ops := printBoxOps(t, extraRules, doc, false)

		return baselineRun(t, ops, text).Y
	}

	rotated := y("", "", "2026")
	combined := y(`;text-combine-upright:digits 4`, "", "2026")

	if delta := rotated - combined; math.Abs(delta-11.854) > 0.6 {
		t.Errorf("combined origin is %gpt above rotated, want the centred baseline (11.854pt)", delta)
	}

	rotatedLong := y("", "", "20260")
	if got := y(`;text-combine-upright:digits 4`, "", "20260"); math.Abs(got-rotatedLong) > 0.01 {
		t.Errorf("over-cap Y=%g, want rotated %g", got, rotatedLong)
	}

	if got := y(`;text-combine-upright:digits 4`, "div{text-combine-upright:bogus}",
		"2026"); math.Abs(got-combined) > 0.01 {
		t.Errorf("malformed combine Y=%g, want %g", got, combined)
	}

	if got := y(`;text-combine-upright:all`, "", "2026"); math.Abs(got-combined) > 0.01 {
		t.Errorf("combine all Y=%g, want %g", got, combined)
	}
}

// 98.3.5 dominant-baseline: hanging raises the run by 0.3125em above
// alphabetic (5pt at 16pt). Control: no declaration (alphabetic). A malformed
// lower-specificity declaration keeps the hanging winner.
func TestPrintBaselineDominantBaseline(t *testing.T) {
	t.Parallel()

	const rules = "p{font-size:16pt;line-height:20pt}"

	const body = `<p>base<span style="dominant-baseline:%s">mark</span></p>`

	shift := func(decl, extra string) float64 {
		ops := printBoxOps(t, rules+extra, strings.Replace(body, "%s", decl, 1), false)

		return baselineRun(t, ops, "mark").Y - baselineRun(t, ops, "base").Y
	}

	if got := shift("alphabetic", ""); math.Abs(got) > 0.01 {
		t.Fatalf("alphabetic control shift = %g, want 0", got)
	}

	if got := shift("hanging", ""); math.Abs(got-5) > 0.01 {
		t.Errorf("dominant-baseline:hanging shift = %g, want 5", got)
	}

	if got := shift("hanging", "span{dominant-baseline:bogus}"); math.Abs(got-5) > 0.01 {
		t.Errorf("malformed dominant-baseline shift = %g, want 5", got)
	}
}

// 98.3.1 alignment-baseline: hanging aligns the run's hanging baseline
// with the parent's, so a same-size run does not move (shift 0) and a
// smaller run lifts by 0.8 * (parent ascent - child ascent). Control:
// auto (alphabetic). A malformed lower-specificity declaration keeps the
// hanging winner.
func TestPrintBaselineAlignmentBaseline(t *testing.T) {
	t.Parallel()

	const rules = "p{font-size:16pt;line-height:20pt}"

	const body = `<p>base<span style="alignment-baseline:%s">mark</span></p>`

	shift := func(decl, extra string) float64 {
		ops := printBoxOps(t, rules+extra, strings.Replace(body, "%s", decl, 1), false)

		return baselineRun(t, ops, "mark").Y - baselineRun(t, ops, "base").Y
	}

	if got := shift("auto", ""); math.Abs(got) > 0.01 {
		t.Fatalf("auto control shift = %g, want 0", got)
	}

	if got := shift("hanging", ""); math.Abs(got) > 0.01 {
		t.Errorf("same-size alignment-baseline:hanging shift = %g, want 0", got)
	}

	if got := shift("hanging", "span{alignment-baseline:bogus}"); math.Abs(got) > 0.01 {
		t.Errorf("malformed alignment-baseline shift = %g, want 0", got)
	}

	if got := shift("hanging", "span{font-size:8pt}"); got < 4 {
		t.Errorf("smaller-child hanging shift = %g, want at least 4", got)
	}
}

// 98.3.2 baseline-shift: a length raises by that length; super and sub use
// the vertical-align proportional shifts (0.4em and -0.2em at 10pt). Control:
// no declaration. A malformed lower-specificity declaration keeps the
// earlier valid length.
func TestPrintBaselineBaselineShift(t *testing.T) {
	t.Parallel()

	const rules = "p{font-size:10pt;line-height:14pt}"

	const body = `<p>base<span style="baseline-shift:%s">mark</span></p>`

	shift := func(decl, extra string) float64 {
		ops := printBoxOps(t, rules+extra, strings.Replace(body, "%s", decl, 1), false)

		return baselineRun(t, ops, "mark").Y - baselineRun(t, ops, "base").Y
	}

	for _, testCase := range []struct {
		decl, extra string
		want        float64
	}{
		{"3pt", "", 3},
		{"super", "", 4},
		{"sub", "", -2},
		{"3pt", "span{baseline-shift:2}", 3},
	} {
		if got := shift(testCase.decl, testCase.extra); math.Abs(got-testCase.want) > 0.01 {
			t.Errorf("baseline-shift:%s extra:%q shift = %g, want %g", testCase.decl, testCase.extra, got, testCase.want)
		}
	}
}

// 98.3.3 baseline-source: first aligns an inline-block's first text baseline
// with the parent line baseline; last (the inline-block auto choice) aligns
// its last baseline, one line-height higher in PDF space. A malformed
// lower-specificity declaration keeps the first winner.
func TestPrintBaselineBaselineSource(t *testing.T) {
	t.Parallel()

	const rules = "p{font-size:10pt;line-height:14pt}"

	const body = `<p>base<span style="display:inline-block;baseline-source:%s">one<br>two</span></p>`

	offset := func(decl, extra string) float64 {
		ops := printBoxOps(t, rules+extra, strings.Replace(body, "%s", decl, 1), false)

		return baselineRun(t, ops, "one").Y - baselineRun(t, ops, "base").Y
	}

	if got := offset("last", ""); math.Abs(got-14) > 0.01 {
		t.Errorf("baseline-source:last first-line offset = %g, want 14", got)
	}

	if got := offset("first", ""); math.Abs(got) > 0.01 {
		t.Errorf("baseline-source:first first-line offset = %g, want 0", got)
	}

	if got := offset("first", "span{baseline-source:bogus}"); math.Abs(got) > 0.01 {
		t.Errorf("malformed baseline-source offset = %g, want 0", got)
	}
}

// 98.3.6 glyph-orientation-vertical: 0deg stacks glyphs upright down the
// column; 90deg keeps one rotated run. Control: 90deg. A malformed
// lower-specificity declaration keeps the 0deg winner.
func TestPrintBaselineGlyphOrientationVertical(t *testing.T) {
	t.Parallel()

	const body = `<div style="width:200pt;font-size:10pt;writing-mode:vertical-rl;glyph-orientation-vertical:%s">AB</div>`

	opsFor := func(decl, extra string) *pdf.PageOps {
		return printBoxOps(t, extra, strings.Replace(body, "%s", decl, 1), false)
	}

	rotated := opsFor("90deg", "")
	if runs := baselineRuns(rotated, "AB"); len(runs) != 1 {
		t.Fatalf("glyph-orientation-vertical:90deg runs = %v, want one rotated AB run", rotated.Texts)
	}

	upright := opsFor("0deg", "")
	a, b := baselineRun(t, upright, "A"), baselineRun(t, upright, "B")

	if math.Abs(a.X-b.X) > 0.01 || b.Y >= a.Y {
		t.Errorf("glyph-orientation-vertical:0deg A=%+v B=%+v, want same column, B below A", a, b)
	}

	bogus := opsFor("0deg", "div{glyph-orientation-vertical:sideways}")
	if got := baselineRun(t, bogus, "A"); math.Abs(got.Y-a.Y) > 0.01 || math.Abs(got.X-a.X) > 0.01 {
		t.Errorf("malformed glyph-orientation A = %+v, want %+v", got, a)
	}
}
