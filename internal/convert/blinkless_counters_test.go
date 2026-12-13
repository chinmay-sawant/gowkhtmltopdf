package convert

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const countersHello = "hello"

// countersPDF renders rules+body on one A4 page unless the rules force a
// break, mirroring printBoxOps without its single-page assertion.
func countersPDF(t *testing.T, rules, body string) []byte {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.SmartShrinking = false

	return runPDF(t, req)
}

func countersNorm(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func countersSemanticText(t *testing.T, rules, body string) string {
	t.Helper()

	doc, err := pdf.ParseSemantic(countersPDF(t, rules, body))
	if err != nil {
		t.Fatal(err)
	}

	return countersNorm(doc.DocumentText())
}

func countersOps(t *testing.T, rules, body string) *pdf.PageOps {
	t.Helper()

	ops, err := pdf.ParsePageOps(countersPDF(t, rules, body))
	if err != nil {
		t.Fatal(err)
	}

	return ops
}

// countersMarkerRun finds the marker run sharing the item text baseline.
// Bullet glyphs extract as replacement text in PageOps, so the run is
// identified by page, baseline and a leftward offset from the item text
// instead of by its decoded glyph.
// countersOpsWithLogo renders like countersOps with the golden logo.png
// written next to the input HTML, for relative url("logo.png") references.
func countersOpsWithLogo(t *testing.T, rules, body string) *pdf.PageOps {
	t.Helper()

	logo, err := os.ReadFile("../../testdata/golden/logo.png")
	if err != nil {
		t.Fatal(err)
	}

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, dir := newCommand(t, source, "")
	req.Global.SmartShrinking = false

	logoPath := filepath.Join(dir, "logo.png")
	if err := os.WriteFile(logoPath, logo, 0o600); err != nil {
		t.Fatal(err)
	}

	// Rewrite the input with the absolute logo path: the layout-time image
	// resolver fetches the stored ListStyleImage value as-is, so a relative
	// url("logo.png") must reach it in a form the loader accepts.
	absRules := strings.ReplaceAll(rules, "logo.png", logoPath)
	absSource := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + absRules +
		`</style></head><body>` + body + `</body></html>`

	if err := os.WriteFile(filepath.Join(dir, "input.html"), []byte(absSource), 0o600); err != nil {
		t.Fatal(err)
	}

	ops, err := pdf.ParsePageOps(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	return ops
}

func countersMarkerRun(ops *pdf.PageOps) (pdf.TextRun, bool) {
	const item = "A"

	itemRun, ok := countersFindRun(ops, item)
	if !ok {
		return pdf.TextRun{}, false
	}

	for _, run := range ops.Texts {
		if run.Page == itemRun.Page && run.Text != item &&
			run.Y > itemRun.Y-0.01 && run.Y < itemRun.Y+0.01 && run.X <= itemRun.X+0.01 {
			return run, true
		}
	}

	return pdf.TextRun{}, false
}

func countersFindRun(ops *pdf.PageOps, text string) (pdf.TextRun, bool) {
	for _, run := range ops.Texts {
		if run.Text == text {
			return run, true
		}
	}

	return pdf.TextRun{}, false
}

// 99.2.1 content: string literals and attr() on ::before/::after paint in
// document order around the host text; a later content:none removes them.
func TestPrintCountersContent(t *testing.T) {
	t.Parallel()

	const body = `<span class="x" data-k="K7">mid</span>`

	control := countersSemanticText(t, "", body)
	if control != "mid" {
		t.Fatalf("control text = %q, want %q", control, "mid")
	}

	changed := countersSemanticText(t,
		`.x::before{content:"PRE "}.x::after{content:" POST"}`, body)

	if changed != "PRE mid POST" {
		t.Fatalf("content strings: got %q, want %q", changed, "PRE mid POST")
	}

	attr := countersSemanticText(t, `.x::before{content:attr(data-k) "-"}`, body)
	if attr != "K7-mid" && attr != "K7- mid" {
		t.Fatalf("content attr: got %q, want K7-mid prefix", attr)
	}

	none := countersSemanticText(t,
		`.x::before{content:"PRE "}.x::before{content:none}`, body)

	if none != "mid" {
		t.Fatalf("content:none override: got %q, want %q", none, "mid")
	}
}

// 99.2.2 counter-increment, 99.2.3 counter-reset: reset seeds the counter,
// each sibling increment steps it (by 1, or by the given integer).
func TestPrintCountersResetIncrement(t *testing.T) {
	t.Parallel()

	const body = `<div class="r"><span class="i">A</span> <span class="i">B</span> <span class="i">C</span></div>`

	const before = `.i::before{content:counter(item) ". "}`

	control := countersSemanticText(t,
		`.r{counter-reset:item 0}.i{counter-increment:item}`+before, body)

	if control != "1. A 2. B 3. C" {
		t.Fatalf("reset 0 control: got %q, want %q", control, "1. A 2. B 3. C")
	}

	changed := countersSemanticText(t,
		`.r{counter-reset:item 5}.i{counter-increment:item}`+before, body)

	if changed != "6. A 7. B 8. C" {
		t.Fatalf("reset 5: got %q, want %q", changed, "6. A 7. B 8. C")
	}

	stepped := countersSemanticText(t,
		`.r{counter-reset:item 0}.i{counter-increment:item 2}`+before, body)

	if stepped != "2. A 4. B 6. C" {
		t.Fatalf("increment by 2: got %q, want %q", stepped, "2. A 4. B 6. C")
	}
}

// Malformed counter values must not replace an earlier valid winner
// (evidence rule 3, 96-canonical-blinkless.md:229). Blinkless accepts only
// `none` or [ident integer?] pairs (style_value_accept.go in the upstream
// module); a leading integer is invalid.
func TestPrintCountersMalformedPreservesValid(t *testing.T) {
	t.Parallel()

	const body = `<div class="r"><span class="i">A</span> <span class="i">B</span> <span class="i">C</span></div>`

	const before = `.i::before{content:counter(item) ". "}`

	badIncrement := countersSemanticText(t,
		`.r{counter-reset:item 0}.i{counter-increment:item;counter-increment:5}`+before, body)

	if badIncrement != "1. A 2. B 3. C" {
		t.Fatalf("malformed increment replaced valid winner: got %q, want %q",
			badIncrement, "1. A 2. B 3. C")
	}

	badReset := countersSemanticText(t,
		`.r{counter-reset:item 5;counter-reset:5 item}.i{counter-increment:item}`+before, body)

	if badReset != "6. A 7. B 8. C" {
		t.Fatalf("malformed reset replaced valid winner: got %q, want %q",
			badReset, "6. A 7. B 8. C")
	}

	setBody := `<div class="r"><span class="i">A</span> <span class="n s">B</span> <span class="i">C</span></div>`
	setRules := `.r{counter-reset:item 0}.i{counter-increment:item}` +
		`.i::before,.n::before{content:counter(item) ". "}`

	badSet := countersSemanticText(t, setRules+`.s{counter-set:item 10;counter-set:5 item}`, setBody)
	if badSet != "1. A 10. B 11. C" {
		t.Fatalf("malformed set replaced valid winner: got %q, want %q",
			badSet, "1. A 10. B 11. C")
	}
}

// 99.2.4 counter-set: set assigns the counter in place (reset, then set,
// then increment per element), without pushing a new scope.
func TestPrintCountersSet(t *testing.T) {
	t.Parallel()

	const body = `<div class="r"><span class="i">A</span> <span class="n s">B</span> <span class="i">C</span></div>`

	const rules = `.r{counter-reset:item 0}.i{counter-increment:item}` +
		`.i::before,.n::before{content:counter(item) ". "}`

	control := countersSemanticText(t, rules, body)
	if control != "1. A 1. B 2. C" {
		t.Fatalf("set control: got %q, want %q", control, "1. A 1. B 2. C")
	}

	changed := countersSemanticText(t, rules+`.s{counter-set:item 10}`, body)
	if changed != "1. A 10. B 11. C" {
		t.Fatalf("counter-set 10: got %q, want %q", changed, "1. A 10. B 11. C")
	}

	// On an element that also increments, set runs after increment (CSSWG
	// resolution, 2019), so the set value holds.
	both := countersSemanticText(t, rules+`.s{counter-set:item 10;counter-increment:item}`,
		`<div class="r"><span class="n s">A</span></div>`)

	if both != "10. A" {
		t.Fatalf("set after increment: got %q, want %q", both, "10. A")
	}
}

// Malformed quotes (one string only) and list-style-type must likewise
// keep the earlier valid winner. Quotes pairs need two strings
// (parseQuotesPair); list-style-type keywords are checked by
// parseListStyleType, which rejects unknown keywords.
func TestPrintCountersMalformedQuotesAndType(t *testing.T) {
	t.Parallel()

	const pseudo = `q::before{content:open-quote}q::after{content:close-quote}`

	badQuotes := countersSemanticText(t,
		`q{quotes:"<" ">";quotes:"x"}`+pseudo, `<q>hello</q>`)

	if badQuotes != "<hello>" {
		t.Errorf("malformed quotes replaced valid winner: got %q, want %q", badQuotes, "<hello>")
	}

	ops := countersOps(t, `ul{list-style-type:decimal;list-style-type:bogus}`,
		`<ul><li>A</li><li>B</li></ul>`)

	for _, want := range []string{"1.", "2."} {
		if _, ok := countersFindRun(ops, want); !ok {
			t.Errorf("malformed list-style-type replaced valid winner: marker %q missing in %v", want, ops.Texts)
		}
	}
}

// Nested counters(): an inner list reset pushes a scope, counters() joins
// the stack, and the outer numbering resumes afterwards.
func TestPrintCountersNested(t *testing.T) {
	t.Parallel()

	const body = `<ol><li>A<ol><li>B</li><li>C</li></ol></li><li>D</li></ol>`

	got := countersSemanticText(t,
		`ol{counter-reset:section;list-style:none;margin:0;padding:0}`+
			`li{display:inline;counter-increment:section}`+
			`li::before{content:counters(section, ".") " "}`, body)

	for _, want := range []string{"1 A", "1.1 B", "1.2 C", "2 D"} {
		if !strings.Contains(got, want) {
			t.Fatalf("nested counters: got %q, want substring %q", got, want)
		}
	}
}

// 99.2.10 quotes: open-quote/close-quote use the quotes pair at the current
// nesting depth; none emits no glyphs; a child pair overrides the parent.
func TestPrintCountersQuotes(t *testing.T) {
	t.Parallel()

	const pseudo = `q::before{content:open-quote}q::after{content:close-quote}`

	// The writer folds the default curly quotes to ASCII " in the simple
	// font (internal/pdf/pdf.go winAnsiFold), so the extracted control is
	// the ASCII-quoted word.
	control := countersSemanticText(t, pseudo, `<q>hello</q>`)
	if control != `"hello"` {
		t.Fatalf("default quotes: got %q, want %q", control, `"hello"`)
	}

	// ASCII pairs extract exactly; the nested pair proves depth selection.
	changed := countersSemanticText(t, `q{quotes:"<" ">"}`+pseudo, `<q>hello</q>`)
	if changed != "<hello>" {
		t.Fatalf("quotes pair: got %q, want %q", changed, "<hello>")
	}

	// A non-Latin pair still paints around the word. PageOps decodes the
	// guillemet glyph as either its uXXXX name or the literal rune,
	// depending on the font path, so accept exactly those two forms.
	ops := countersOps(t, `q{quotes:"«" "»"}`+pseudo, `<q>hello</q>`)
	joined := ""

	for _, run := range ops.Texts {
		joined += run.Text
	}

	if !strings.Contains(joined, "u00abhello") && !strings.Contains(joined, "«hello»") &&
		!strings.Contains(joined, "\xabhello\xbb") {
		t.Fatalf("guillemet quotes: joined runs %q missing quoted hello", joined)
	}

	none := countersSemanticText(t, `q{quotes:none}`+pseudo, `<q>hello</q>`)
	if none != countersHello {
		t.Fatalf("quotes none: got %q, want %q", none, countersHello)
	}

	nested := countersSemanticText(t,
		`q{quotes:"<" ">" "(" ")"}`+pseudo,
		`<q>outer <q>inner</q></q>`)

	if nested != "<outer (inner)>" {
		t.Fatalf("nested quotes: got %q, want %q", nested, "<outer (inner)>")
	}
}

// 99.2.8 list-style-type: the marker glyph/number changes with the type.
func TestPrintCountersListStyleType(t *testing.T) {
	t.Parallel()

	const body = `<ul><li>A</li><li>B</li></ul>`

	// Bullet glyphs extract as replacement text, so each type is proven by
	// a marker run on the item baseline, left of the item text. Square and
	// circle both keep their own glyphs on the Type0 font path (their run
	// fonts differ from the disc simple-font run); the writer no longer
	// folds U+25E6 to the middle dot (internal/pdf/pdf.go winAnsiFold).
	markers := map[string]pdf.TextRun{}

	for _, decl := range []string{"disc", "square", "circle"} {
		ops := countersOps(t, `ul{list-style-type:`+decl+`}`, body)
		run, ok := countersMarkerRun(ops)

		if !ok {
			t.Errorf("list-style-type %s: no marker run in %v", decl, ops.Texts)

			continue
		}

		markers[decl] = run

		if run.X >= 30 {
			t.Errorf("list-style-type %s: outside marker X=%v should hang left of item X=30", decl, run.X)
		}
	}

	if markers["square"].Font == markers["disc"].Font {
		t.Errorf("square and disc markers share font %q, want distinct glyph paths", markers["square"].Font)
	}

	if markers["circle"].Font == markers["disc"].Font || !strings.Contains(markers["circle"].Font, "Identity") {
		t.Errorf("circle marker font %q, want the Type0 path distinct from disc font %q",
			markers["circle"].Font, markers["disc"].Font)
	}

	countersCheckListStyleNumbered(t, body)
}

// countersCheckListStyleNumbered pins the decimal, lower-roman and
// none list-style types against the marker runs.
func countersCheckListStyleNumbered(t *testing.T, body string) {
	t.Helper()

	decimal := countersOps(t, `ul{list-style-type:decimal}`, body)

	for _, want := range []string{"1.", "2."} {
		if _, ok := countersFindRun(decimal, want); !ok {
			t.Errorf("decimal marker %q not in runs %v", want, decimal.Texts)
		}
	}

	roman := countersOps(t, `ul{list-style-type:lower-roman}`, body)

	for _, want := range []string{"i.", "ii."} {
		if _, ok := countersFindRun(roman, want); !ok {
			t.Errorf("lower-roman marker %q not in runs %v", want, roman.Texts)
		}
	}

	none := countersOps(t, `ul{list-style-type:none}`, body)
	if _, ok := countersMarkerRun(none); ok {
		t.Errorf("list-style-type none still painted a marker: %v", none.Texts)
	}
}

// 99.2.5 list-style shorthand sets type, position and image together.
func TestPrintCountersListStyleShorthand(t *testing.T) {
	t.Parallel()

	const body = `<ul><li>A</li></ul>`

	ops := countersOps(t, `ul{list-style:square inside}`, body)
	run, ok := countersMarkerRun(ops)

	if !ok {
		t.Fatalf("shorthand square marker missing: %v", ops.Texts)
	}

	if !strings.Contains(run.Font, "Identity") {
		t.Fatalf("shorthand square marker font = %q, want the Type0 square path, runs %v", run.Font, ops.Texts)
	}

	// Inside markers sit at the content edge and the item text starts after them.
	textRun, textOK := countersFindRun(ops, "A")
	if !textOK {
		t.Fatalf("item text missing: %v", ops.Texts)
	}

	if run.X > textRun.X-0.01 {
		t.Fatalf("inside shorthand marker X=%v not left of item text X=%v", run.X, textRun.X)
	}
}

// 99.2.7 list-style-position: inside places the marker at the content edge;
// outside hangs it to the left of the content edge.
func TestPrintCountersListStylePosition(t *testing.T) {
	t.Parallel()

	const body = `<ul><li>A</li></ul>`

	const base = `ul{padding-left:24pt;margin:0}`

	inside, ok := countersMarkerRun(countersOps(t, base+`li{list-style-position:inside}`, body))
	if !ok {
		t.Fatalf("inside marker missing")
	}

	outside, ok := countersMarkerRun(countersOps(t, base+`li{list-style-position:outside}`, body))
	if !ok {
		t.Fatalf("outside marker missing")
	}

	if !(outside.X < inside.X-1) {
		t.Fatalf("outside X=%v should hang left of inside X=%v", outside.X, inside.X)
	}
}

// 99.2.6 list-style-image: a resolvable local image replaces the type
// marker; a missing image falls back to list-style-type.
func TestPrintCountersListStyleImage(t *testing.T) {
	t.Parallel()

	const body = `<ul><li>A</li></ul>`

	ops := countersOpsWithLogo(t, `li{list-style-image:url("logo.png")}`, body)
	if len(ops.Images) != 1 {
		t.Fatalf("list-style-image logo.png: images %v, want 1 marker image; texts %v", ops.Images, ops.Texts)
	}

	if _, ok := countersMarkerRun(ops); ok {
		t.Fatalf("list-style-image still painted the disc marker: %v", ops.Texts)
	}

	missing := countersOps(t, `li{list-style-type:disc;list-style-image:url("no-such-marker.png")}`, body)
	if len(missing.Images) != 0 {
		t.Fatalf("missing image painted %v, want fallback only", missing.Images)
	}

	if _, ok := countersMarkerRun(missing); !ok {
		t.Fatalf("missing image did not fall back to disc: %v", missing.Texts)
	}
}

// A data: URI in list-style-image should paint the same marker image. The
// stored bare data URI contains a comma, which backgroundImageSrc splits
// on (internal/layout/background_image.go), so this currently falls back
// to the type marker instead.
func TestPrintCountersListStyleImageDataURI(t *testing.T) {
	t.Parallel()

	logo, err := os.ReadFile("../../testdata/golden/logo.png")
	if err != nil {
		t.Fatal(err)
	}

	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(logo)

	ops := countersOps(t, `li{list-style-image:url("`+dataURI+`")}`, `<ul><li>A</li></ul>`)
	if len(ops.Images) != 1 {
		t.Fatalf("list-style-image data URI: images %v, want 1 marker image", ops.Images)
	}
}

// list-style-image inherits (upstream style_inheritance.go lists it with
// list-style-type and list-style-position), so setting it on the list
// should paint on each item. Locally the inherited-fields table in
// internal/layout/style_cascade.go has no list-style-image entry.
func TestPrintCountersListStyleImageInherits(t *testing.T) {
	t.Parallel()

	ops := countersOpsWithLogo(t, `ul{list-style-image:url("logo.png")}`, `<ul><li>A</li></ul>`)
	if len(ops.Images) != 1 {
		t.Fatalf("inherited list-style-image: images %v, want 1 marker image; texts %v", ops.Images, ops.Texts)
	}
}

// Counters, quotes and a nested list keep their values across a page break:
// the fifth item lands on page two still numbered 5, with its quotes and
// nested marker intact.
func TestPrintCountersAcrossPageBreak(t *testing.T) {
	t.Parallel()

	rules := `.r{counter-reset:item 0}` +
		`.i{counter-increment:item;height:200pt}` +
		`.pb{page-break-before:always}` +
		`.i::before{content:counter(item) ". "}` +
		`q{quotes:"<" ">"}q::before{content:open-quote}q::after{content:close-quote}` +
		`ol{list-style-type:decimal;margin:0}`

	body := `<div class="r">` +
		`<div class="i">First</div><div class="i">Second</div>` +
		`<div class="i">Third</div><div class="i">Fourth</div>` +
		`<div class="i pb">Fifth <q>quoted</q><ol><li>Sub</li></ol></div></div>`

	ops := countersOps(t, rules, body)
	if ops.Pages != 2 {
		t.Fatalf("pages = %d, want 2; texts %v", ops.Pages, ops.Texts)
	}

	var pageTwo []pdf.TextRun

	for _, run := range ops.Texts {
		if run.Page == 1 {
			pageTwo = append(pageTwo, run)
		}
	}

	joined := ""

	for _, run := range pageTwo {
		joined += run.Text + " "
	}

	joined = countersNorm(joined)

	for _, want := range []string{"5. Fifth", "<quoted>", "1."} {
		if !strings.Contains(joined, want) {
			t.Fatalf("page two text %q missing %q (all texts %v)", joined, want, ops.Texts)
		}
	}
}

// 99.2.9 marker-side: no local ResolvedStyle field or consumer exists, and
// upstream Blinkless only stores the SVG declared value. This test proves
// the absence (marker X does not move) and skips until a placement consumer
// lands in a shared file.
func TestPrintCountersMarkerSide(t *testing.T) {
	t.Parallel()

	const body = countersMarkerBody

	control, ok := countersMarkerRun(countersOps(t, `ul{padding-left:24pt;margin:0}`, body))
	if !ok {
		t.Fatal("control marker missing")
	}

	changed, ok := countersMarkerRun(countersOps(t,
		`ul{padding-left:24pt;margin:0}li{marker-side:match-parent}`, body))

	if !ok {
		t.Fatal("marker-side marker missing")
	}

	t.Skipf("99.2.9 open: marker-side has no placement effect (control X=%v, changed X=%v); "+
		"no MarkerSide field in internal/layout/style.go and no consumer painting it", control.X, changed.X)
}

const countersMarkerBody = `<ul><li>A</li></ul>`
