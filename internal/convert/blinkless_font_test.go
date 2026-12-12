package convert

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const fontAgqx = "Agqx"

const fontLiberationSans = "LiberationSans"

// fontSelOps renders one A4 page through the sibling printBoxOps helper.
func fontSelOps(t *testing.T, rules, body string) *pdf.PageOps {
	t.Helper()

	return printBoxOps(t, rules, body, false)
}

// fontSelRun returns the single text run of a one-run document.
func fontSelRun(t *testing.T, ops *pdf.PageOps) pdf.TextRun {
	t.Helper()

	if len(ops.Texts) != 1 {
		t.Fatalf("expected one text run, got %+v", ops.Texts)
	}

	return ops.Texts[0]
}

// fontSelCheck asserts the exact embedded face, Tf size and shown text.
func fontSelCheck(t *testing.T, rules, body, wantFont string, wantSize float64) {
	t.Helper()

	run := fontSelRun(t, fontSelOps(t, rules, body))
	if run.Text != fontAgqx || run.Font != wantFont || run.Size != wantSize {
		t.Fatalf("rules %q: got text=%q font=%q size=%v, want Agqx %s %v",
			rules, run.Text, run.Font, run.Size, wantFont, wantSize)
	}
}

// fontSelSemantic returns the exact extracted text of one rendered page.
func fontSelSemantic(t *testing.T, rules, body string) string {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.SmartShrinking = false

	sem, err := pdf.ParseSemantic(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	if sem.PageCount() != 1 {
		t.Fatalf("expected one page, got %d", sem.PageCount())
	}

	return sem.DocumentText()
}

// fontSelContent renders one page and returns its inflated content streams.
func fontSelContent(t *testing.T, rules, body string) string {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.SmartShrinking = false

	return fontFeatureInflate(runPDF(t, req))
}

func fontSelLineCount(ops *pdf.PageOps) int {
	lines := map[float64]bool{}

	for _, run := range ops.Texts {
		lines[math.Round(run.Y*10)/10] = true
	}

	return len(lines)
}

func fontSelJoined(ops *pdf.PageOps) string {
	parts := make([]string, 0, len(ops.Texts))

	for _, run := range ops.Texts {
		parts = append(parts, run.Text)
	}

	return strings.Join(parts, " ")
}

const fontSelBody = "<span>Agqx</span>"

func TestPrintFontSelectionShorthand(t *testing.T) {
	t.Parallel()

	fontSelCheck(t, "span{font-size:12pt}", fontSelBody, fontLiberationSans, 12)

	// One shorthand sets style, weight, size, line-height and family at once.
	fontSelCheck(t, "span{font:italic bold 20pt/24pt serif}", fontSelBody, "LiberationSerif-BoldItalic", 20)
	fontSelCheck(t, "span{font:14pt monospace}", fontSelBody, "LiberationMono", 14)

	// A longhand after the shorthand wins its own component only.
	fontSelCheck(t, "span{font:italic bold 20pt/24pt serif;font-size:12pt}", fontSelBody, "LiberationSerif-BoldItalic", 12)

	if got := fontSelSemantic(t, "span{font:italic bold 20pt/24pt serif}", fontSelBody); got != fontAgqx {
		t.Fatalf("semantic text = %q, want Agqx", got)
	}
}

func TestPrintFontSelectionFamily(t *testing.T) {
	t.Parallel()

	fontSelCheck(t, "span{font-size:12pt;font-family:serif}", fontSelBody, "LiberationSerif", 12)
	fontSelCheck(t, "span{font-size:12pt;font-family:monospace}", fontSelBody, "LiberationMono", 12)
	fontSelCheck(t, "span{font-size:12pt;font-family:sans-serif}", fontSelBody, fontLiberationSans, 12)

	// Fallback: a missing preferred face drops to the next list entry.
	fontSelCheck(t, "span{font-size:12pt;font-family:NoSuchFaceXYZ, serif}", fontSelBody, "LiberationSerif", 12)

	// Fallback with no usable entry: the bundled sans face paints the text.
	fontSelCheck(t, "span{font-size:12pt;font-family:NoSuchFaceXYZ}", fontSelBody, fontLiberationSans, 12)
}

func TestPrintFontSelectionSize(t *testing.T) {
	t.Parallel()

	fontSelCheck(t, "span{font-size:10pt}", fontSelBody, fontLiberationSans, 10)
	fontSelCheck(t, "span{font-size:20pt}", fontSelBody, fontLiberationSans, 20)

	const body = "<div><span>aaaa bbbb cccc</span></div>"

	small := fontSelOps(t, "div{width:60pt}span{font-size:10pt}", body)
	large := fontSelOps(t, "div{width:60pt}span{font-size:20pt}", body)

	if got := fontSelLineCount(small); got != 2 {
		t.Fatalf("10pt line count = %d, want 2 (runs %+v)", got, small.Texts)
	}

	if got := fontSelLineCount(large); got != 3 {
		t.Fatalf("20pt line count = %d, want 3 (runs %+v)", got, large.Texts)
	}

	if got := fontSelJoined(small); got != "aaaa bbbb cccc" {
		t.Fatalf("10pt text = %q", got)
	}

	if got := fontSelJoined(large); got != "aaaa bbbb cccc" {
		t.Fatalf("20pt text = %q", got)
	}
}

func TestPrintFontSelectionSizeAdjust(t *testing.T) {
	t.Parallel()

	faces, err := pdf.LoadDefaultFaces()
	if err != nil {
		t.Fatal(err)
	}

	aspect := faces.Regular.XHeightAspect()
	if aspect <= 0 {
		t.Fatal("Liberation Sans must expose an x-height aspect")
	}

	fontSelCheck(t, "span{font-size:12pt}", fontSelBody, fontLiberationSans, 12)
	fontSelCheck(t, "span{font-size:12pt;font-size-adjust:none}", fontSelBody, fontLiberationSans, 12)

	adjusted := fontSelRun(t, fontSelOps(t, "span{font-size:12pt;font-size-adjust:0.25}", fontSelBody))

	want := 12 * (0.25 / aspect)
	if adjusted.Font != fontLiberationSans || adjusted.Text != fontAgqx || math.Abs(adjusted.Size-want) > 0.05 {
		t.Fatalf("adjusted run = %+v, want size %v from aspect %v", adjusted, want, aspect)
	}

	// The ex-height prefixed form means the same adjust number.
	exHeight := fontSelRun(t, fontSelOps(t, "span{font-size:12pt;font-size-adjust:ex-height 0.25}", fontSelBody))
	if exHeight.Font != fontLiberationSans || exHeight.Text != fontAgqx || math.Abs(exHeight.Size-want) > 0.05 {
		t.Fatalf("ex-height run = %+v, want size %v", exHeight, want)
	}

	// from-font keeps the specified size as the used size.
	fontSelCheck(t, "span{font-size:12pt;font-size-adjust:from-font}", fontSelBody, fontLiberationSans, 12)

	fontSelCheckSizeAdjustWrap(t)
}

// fontSelCheckSizeAdjustWrap pins the wrap-point shift from the
// smaller adjusted size in a narrow box.
func fontSelCheckSizeAdjustWrap(t *testing.T) {
	t.Helper()

	// The smaller used size also moves the wrap point in a narrow box.
	const body = "<div><span>aaaa bbbb cccc</span></div>"

	plain := fontSelOps(t, "div{width:60pt}span{font-size:12pt}", body)
	shrunk := fontSelOps(t, "div{width:60pt}span{font-size:12pt;font-size-adjust:0.25}", body)

	if got := fontSelLineCount(plain); got != 2 {
		t.Fatalf("plain line count = %d, want 2 (runs %+v)", got, plain.Texts)
	}

	if got := fontSelLineCount(shrunk); got != 1 {
		t.Fatalf("adjusted line count = %d, want 1 (runs %+v)", got, shrunk.Texts)
	}
}

func TestPrintFontSelectionStyle(t *testing.T) {
	t.Parallel()

	fontSelCheck(t, "span{font-size:12pt;font-style:normal}", fontSelBody, fontLiberationSans, 12)
	fontSelCheck(t, "span{font-size:12pt;font-style:italic}", fontSelBody, "LiberationSans-Italic", 12)
	fontSelCheck(t, "span{font-size:12pt;font-style:oblique}", fontSelBody, "LiberationSans-Italic", 12)
	fontSelCheck(t, "span{font-size:12pt;font-style:italic;font-weight:700}", fontSelBody, "LiberationSans-BoldItalic", 12)
}

func TestPrintFontSelectionWeight(t *testing.T) {
	t.Parallel()

	fontSelCheck(t, "span{font-size:12pt;font-weight:normal}", fontSelBody, fontLiberationSans, 12)
	fontSelCheck(t, "span{font-size:12pt;font-weight:400}", fontSelBody, fontLiberationSans, 12)
	fontSelCheck(t, "span{font-size:12pt;font-weight:bold}", fontSelBody, "LiberationSans-Bold", 12)
	fontSelCheck(t, "span{font-size:12pt;font-weight:700}", fontSelBody, "LiberationSans-Bold", 12)
	fontSelCheck(t, "span{font-size:12pt;font-weight:100}", fontSelBody, fontLiberationSans, 12)

	// Inherited bold reaches the child; a child declaration overrides it.
	fontSelCheck(t, "div{font-weight:700}span{font-size:12pt}", "<div><span>Agqx</span></div>", "LiberationSans-Bold", 12)
	fontSelCheck(t, "div{font-weight:700}span{font-size:12pt;font-weight:400}", "<div><span>Agqx</span></div>",
		fontLiberationSans, 12)
}

func TestPrintFontSelectionWidth(t *testing.T) {
	t.Parallel()

	const body = "<div><span>MMMM</span></div>"

	const base = "div{width:160pt;text-align:right}span{font-size:16pt"

	normal := fontSelRun(t, fontSelOps(t, base+"}", body))
	normalW := 160 - normal.X

	for _, testCase := range []struct {
		decl  string
		scale float64
	}{
		{";font-width:condensed", 0.75},
		{";font-width:50%", 0.5},
		{";font-width:200%", 2},
	} {
		run := fontSelRun(t, fontSelOps(t, base+testCase.decl+"}", body))
		width := 160 - run.X

		if run.Text != "MMMM" || run.Font != fontLiberationSans || run.Size != 16 {
			t.Fatalf("%s: run = %+v", testCase.decl, run)
		}

		if math.Abs(width-testCase.scale*normalW) > 0.6 {
			t.Errorf("%s: width = %v, want %v x normal %v", testCase.decl, width, testCase.scale, normalW)
		}
	}

	fontSelCheckWidthWrap(t, base, body, normalW)
}

// fontSelCheckWidthWrap pins the wrap-point shift and the painted
// Tz scaling for condensed and expanded widths.
func fontSelCheckWidthWrap(t *testing.T, base, body string, normalW float64) {
	t.Helper()

	// The scaled measure also moves the wrap point: at 90pt the normal
	// text takes two lines and the condensed text fits on one.
	const wrapBody = "<div><span>MMMM MMMM</span></div>"

	normalWrap := fontSelOps(t, "div{width:90pt}span{font-size:16pt}", wrapBody)
	condensedWrap := fontSelOps(t, "div{width:90pt}span{font-size:16pt;font-width:condensed}", wrapBody)

	if got := fontSelLineCount(normalWrap); got != 2 {
		t.Fatalf("normal wrap line count = %d, want 2 (runs %+v)", got, normalWrap.Texts)
	}

	if got := fontSelLineCount(condensedWrap); got != 1 {
		t.Fatalf("condensed wrap line count = %d, want 1 (runs %+v)", got, condensedWrap.Texts)
	}

	if got := fontSelJoined(condensedWrap); got != "MMMM MMMM" {
		t.Fatalf("condensed wrap text = %q", got)
	}

	// Painted glyphs must scale with the measure: condensed carries
	// 75 Tz in the content stream and unscaled text carries none.
	condensedContent := fontSelContent(t, base+";font-width:condensed}", body)
	if !strings.Contains(condensedContent, "75 Tz") {
		t.Fatalf("condensed stream must carry 75 Tz (normalW=%v):\n%s", normalW, condensedContent)
	}

	if got := fontSelContent(t, base+"}", body); strings.Contains(got, " Tz") {
		t.Fatalf("normal-width stream must not carry Tz:\n%s", got)
	}

	expandedContent := fontSelContent(t, base+";font-width:200%}", body)
	if !strings.Contains(expandedContent, "200 Tz") {
		t.Fatalf("200%% width stream must carry 200 Tz:\n%s", expandedContent)
	}
}

func TestPrintFontSelectionMalformed(t *testing.T) {
	t.Parallel()

	// An empty font-family value is dropped at parse time, so the earlier
	// valid serif winner still paints the text.
	fontSelCheck(t, "span{font-size:12pt;font-family:serif}", fontSelBody, "LiberationSerif", 12)
	fontSelCheck(t, "span{font-size:12pt;font-family:serif;font-family:}", fontSelBody, "LiberationSerif", 12)

	// A bogus later value is gated out before the cascade, so the earlier
	// valid winner still paints the text.
	fontSelCheck(t, "span{font-size:20pt;font-size:bogus}", fontSelBody, fontLiberationSans, 20)
	fontSelCheck(t, "span{font-size:12pt;font-style:italic;font-style:bogus}", fontSelBody, "LiberationSans-Italic", 12)
	fontSelCheck(t, "span{font-size:12pt;font-weight:700;font-weight:bogus}", fontSelBody, "LiberationSans-Bold", 12)

	// A font shorthand with no size token is invalid and applies nothing.
	fontSelCheck(t, "span{font-size:12pt;font:italic bold}", fontSelBody, fontLiberationSans, 12)
}
