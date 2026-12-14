package convert

import (
	"math"
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// printBreaksOps renders rules+body on a short 120pt x 100pt page and
// returns the drawing record. The 10pt/10pt type scale makes one wrapped
// line per 30pt-wide token in the orphans/widows cases below.
func printBreaksOps(t *testing.T, rules, body string) *pdf.PageOps {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:120pt 100pt;margin:0}body{margin:0;font-size:10pt;line-hei` +
		`ght:10pt}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	ops, err := pdf.ParsePageOps(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	return ops
}

// breakPageTexts joins the text runs painted on each page, in paint order,
// one "|" per run, so tests assert exact first/last lines per page.
func breakPageTexts(ops *pdf.PageOps) []string {
	pages := make([]string, ops.Pages)

	for _, run := range ops.Texts {
		if run.Page >= 0 && run.Page < len(pages) {
			pages[run.Page] += run.Text + "|"
		}
	}

	return pages
}

func wantBreakPages(t *testing.T, ops *pdf.PageOps, want []string) {
	t.Helper()

	if ops.Pages != len(want) {
		t.Fatalf("pages = %d (%q), want %d %q", ops.Pages, breakPageTexts(ops), len(want), want)
	}

	if got := breakPageTexts(ops); !slices.Equal(got, want) {
		t.Fatalf("page texts = %q, want %q", got, want)
	}
}

func breakTextY(t *testing.T, ops *pdf.PageOps) float64 {
	t.Helper()

	const text = "BBBB"

	for _, run := range ops.Texts {
		if run.Text == text {
			return run.Y
		}
	}

	t.Fatalf("text %q not painted in %q", text, breakPageTexts(ops))

	return 0
}

// TestPrintBreaksBeforeAfter covers 99.1.2 (break-after) and 99.1.3
// (break-before): "always" forces a page, the page-break-* spellings are
// aliases for the same fields, and a malformed later value keeps the
// earlier valid winner. "avoid" is stored by Blinkless but its page
// consumer only honors "always" upstream (internal/layout/pagebreaks.go),
// so the avoid subcase pins that parity: same split as the control.
func TestPrintBreaksBeforeAfter(t *testing.T) {
	t.Parallel()

	const body = "<div>AAAA</div><div class=x>BBBB</div>"

	for _, testCase := range []struct {
		name  string
		rules string
		want  []string
	}{
		{"control", "div{margin:0}", []string{"AAAA|BBBB|"}},
		{"break-before-always", "div{margin:0}.x{break-before:always}", []string{"AAAA|", "BBBB|"}},
		{"page-break-before-always", "div{margin:0}.x{page-break-before:always}", []string{"AAAA|", "BBBB|"}},
		{"break-before-malformed-keeps-always", "div{margin:0}.x{break-before:always;break-before:bogus}", []string{"AAAA|",
			"BBBB|"}},
		{"alias-reverse-malformed-keeps-always", "div{margin:0}.x{break-before:always;page-break-before:auto}",
			[]string{"AAAA|", "BBBB|"}},
		{"break-after-always", "div{margin:0}div:first-child{break-after:always}", []string{"AAAA|", "BBBB|"}},
		{"page-break-after-always", "div{margin:0}div:first-child{page-break-after:always}", []string{"AAAA|", "BBBB|"}},
		{"break-after-malformed-keeps-always", "div{margin:0}div:first-child{break-after:always;break-after:bogus}",
			[]string{"AAAA|", "BBBB|"}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			wantBreakPages(t, printBreaksOps(t, testCase.rules, body), testCase.want)
		})
	}

	// break-after:avoid parity: HEAD fits page 1, NEXT wraps to page 2 in
	// both the control and the avoid document (Blinkless stores "avoid"
	// but PageBreaks never keeps on it).
	const avoidBody = "<div class=pad></div><div>HEAD</div><div>NEXT</div>"

	wantBreakPages(t, printBreaksOps(t, ".pad{height:75pt}div{margin:0}", avoidBody),
		[]string{"HEAD|", "NEXT|"})
	wantBreakPages(t, printBreaksOps(t, ".pad{height:75pt}div{margin:0}div:nth-child(2){break-after:avoid}", avoidBody),
		[]string{"HEAD|", "NEXT|"})
}

// TestPrintBreaksInside covers 99.1.4 (break-inside). The avoid box is six
// lines starting 50pt down the 100pt page: the control splits 3|3, avoid
// and avoid-page move the whole box to page 2. avoid-column is a
// Blinkless-stored column-only value that must not keep on pages, and it
// replaces an earlier avoid (upstream style_properties.go stores
// "avoid-column" distinctly). Malformed values keep the earlier winner.
func TestPrintBreaksInside(t *testing.T) {
	t.Parallel()

	const body = "<div class=pad></div><div class=keep>K1<br>K2<br>K3<br>K4<br>K5<br>K6</div>"

	const split = "K1|K2|K3|"

	whole := []string{"", "K1|K2|K3|K4|K5|K6|"}

	for _, testCase := range []struct {
		name string
		decl string
		want []string
	}{
		{"control", "", []string{split, "K4|K5|K6|"}},
		{"avoid", "break-inside:avoid", whole},
		{"avoid-page", "break-inside:avoid-page", whole},
		{"page-break-inside-avoid", "page-break-inside:avoid", whole},
		{"malformed-keeps-avoid", "break-inside:avoid;break-inside:bogus", whole},
		{"avoid-column-alone-splits", "break-inside:avoid-column", []string{split, "K4|K5|K6|"}},
		{"avoid-column-replaces-avoid", "break-inside:avoid;break-inside:avoid-column", []string{split, "K4|K5|K6|"}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rules := ".pad{height:55pt}.keep{margin:0"
			if testCase.decl != "" {
				rules += ";" + testCase.decl
			}

			wantBreakPages(t, printBreaksOps(t, rules+"}", body), testCase.want)
		})
	}
}

// TestPrintBreaksMarginBreak covers 99.1.5 (margin-break). A forced break
// drops the margin at the top of page 2 for auto/discard; keep puts the
// 20pt margin-top back, measured as the BBBB baseline dropping 20pt.
func TestPrintBreaksMarginBreak(t *testing.T) {
	t.Parallel()

	const body = "<div>AAAA</div><div class=x>BBBB</div>"

	const base = "div{margin:0}.x{break-before:always;margin-top:20pt"

	discard := printBreaksOps(t, base+";margin-break:discard}", body)
	keep := printBreaksOps(t, base+";margin-break:keep}", body)
	auto := printBreaksOps(t, base+"}", body)
	malformed := printBreaksOps(t, base+";margin-break:keep;margin-break:bogus}", body)

	wantBreakPages(t, discard, []string{"AAAA|", "BBBB|"})
	wantBreakPages(t, keep, []string{"AAAA|", "BBBB|"})

	discardY := breakTextY(t, discard)
	keepY := breakTextY(t, keep)
	autoY := breakTextY(t, auto)
	malformedY := breakTextY(t, malformed)

	if got := discardY - keepY; math.Abs(got-20) > 0.01 {
		t.Errorf("keep margin offset = %v, want 20 (discard Y %v, keep Y %v)", got, discardY, keepY)
	}

	if autoY != discardY {
		t.Errorf("auto Y = %v, want discard Y %v", autoY, discardY)
	}

	if malformedY != keepY {
		t.Errorf("malformed-after-keep Y = %v, want keep Y %v", malformedY, keepY)
	}
}

// TestPrintBreaksOrphansWidows covers 99.1.6 (orphans) and 99.1.9
// (widows). Each token wraps onto its own line. Orphans geometry splits
// 2|3 under the control minima and moves whole under orphans:3; widows
// geometry splits 3|2 and moves whole under widows:3. Values below 1 and
// non-integers are dropped: they keep an earlier valid winner, or the
// initial 2 when alone.
func TestPrintBreaksOrphansWidows(t *testing.T) {
	t.Parallel()

	const para = "<p>L1AA L2BB L3CC L4DD L5EE</p>"

	for _, testCase := range []struct {
		name string
		pad  string
		decl string
		want []string
	}{
		{"orphans-control-2-3", "68pt", "orphans:1;widows:1", []string{"L1AA|L2BB|", "L3CC|L4DD|L5EE|"}},
		{"orphans3-moves-whole", "68pt", "orphans:3;widows:1", []string{"", "L1AA|L2BB|L3CC|L4DD|L5EE|"}},
		{"orphans0-keeps-earlier-3", "68pt", "orphans:3;orphans:0;widows:1", []string{"", "L1AA|L2BB|L3CC|L4DD|L5EE|"}},
		{"orphans0-alone-initial2", "68pt", "orphans:0;widows:1", []string{"L1AA|L2BB|", "L3CC|L4DD|L5EE|"}},
		{"orphans-fraction-keeps-earlier-3", "68pt", "orphans:3;orphans:1.5;widows:1", []string{"", "L1AA|L2BB|L3CC|L4DD|" +
			"L5EE|"}},
		{"widows-control-3-2", "55pt", "orphans:1;widows:1", []string{"L1AA|L2BB|L3CC|", "L4DD|L5EE|"}},
		{"widows3-moves-whole", "55pt", "orphans:1;widows:3", []string{"", "L1AA|L2BB|L3CC|L4DD|L5EE|"}},
		{"widows-negative-keeps-earlier-3", "55pt", "orphans:1;widows:3;widows:-1", []string{"",
			"L1AA|L2BB|L3CC|L4DD|L5EE|"}},
		{"widows0-alone-initial2", "55pt", "orphans:1;widows:0", []string{"L1AA|L2BB|L3CC|", "L4DD|L5EE|"}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rules := ".pad{height:" + testCase.pad + "}p{margin:0;width:30pt;" + testCase.decl + "}"
			wantBreakPages(t, printBreaksOps(t, rules, "<div class=pad></div>"+para), testCase.want)
		})
	}

	// Inherited: orphans/widows inherit, so body orphans:3 moves the
	// paragraph whole even though the paragraph declares neither.
	rules := ".pad{height:68pt}body{orphans:3}p{margin:0;width:30pt}"
	wantBreakPages(t, printBreaksOps(t, rules, "<div class=pad></div>"+para),
		[]string{"", "L1AA|L2BB|L3CC|L4DD|L5EE|"})
}

// TestPrintBreaksBoxDecorationBreak covers 99.1.1 (box-decoration-break)
// for a wrapping inline, the scope Blinkless implements upstream
// (inline_decoration_break.go): slice paints one background per line,
// clone paints one per wrapped line, each wider than its glyphs
// by the padding and border.
func TestPrintBreaksBoxDecorationBreak(t *testing.T) {
	t.Parallel()

	const body = "<p><span>wordone wordtwo wordthree wordfour</span></p>"

	const base = "p{margin:0;width:60pt}span{background:red;padding:2pt;border:1pt solid blue"

	redFills := func(decl string) []pdf.FillRect {
		ops := printBreaksOps(t, base+decl+"}", body)
		wantBreakPages(t, ops, []string{"wordone|wordtwo|wordthree|wordfour|"})

		var fills []pdf.FillRect

		for _, fill := range ops.Fills {
			if fill.Color == [3]float64{1, 0, 0} {
				fills = append(fills, fill)
			}
		}

		return fills
	}

	// slice (initial, declared or not): one fill per line.
	for _, decl := range []string{"", ";box-decoration-break:slice"} {
		fills := redFills(decl)
		if len(fills) != 4 {
			t.Errorf("slice decl %q: red fills = %d %v, want 4 (one per line)", decl, len(fills), fills)
		}
	}

	// clone (and its -webkit- alias): one fill per line, each shorter
	// than the slice bar and wider than its glyphs.
	for _, decl := range []string{";box-decoration-break:clone", ";-webkit-box-decoration-break:clone"} {
		fills := redFills(decl)
		if len(fills) != 4 {
			t.Errorf("clone decl %q: red fills = %d %v, want 4 (one per line)", decl, len(fills), fills)
		}
	}
}

// TestPrintBreaksBoxDecorationBreakSliceNoBleed checks that a wrapping
// slice span paints one fill per line at the fragment x, never a union
// box rewound over the preceding word on the first line.
func TestPrintBreaksBoxDecorationBreakSliceNoBleed(t *testing.T) {
	t.Parallel()

	const base = "p{margin:0;width:60pt}span{background:red;padding:2pt;border:1pt solid blue}"

	ops := printBreaksOps(t, base, "<p>pre <span>wordone wordtwo</span></p>")

	var fills []pdf.FillRect

	for _, fill := range ops.Fills {
		if fill.Color == [3]float64{1, 0, 0} {
			fills = append(fills, fill)
		}
	}

	if len(fills) != 2 {
		t.Fatalf("slice fills = %d %v, want 2 (one per line)", len(fills), fills)
	}

	for _, fill := range fills {
		if fill.H > 20 {
			t.Errorf("slice fill %v is taller than one line, want per-line fills", fill)
		}
	}
}
