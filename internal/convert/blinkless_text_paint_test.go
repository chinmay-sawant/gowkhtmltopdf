package convert

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const textPaintInk = "ink"

// textPaintOps renders one underlined span at 14pt with extra declarations.
func textPaintOps(t *testing.T, decl, text string) *pdf.PageOps {
	t.Helper()

	return printBoxOps(t, "span{font-size:14pt;"+decl+"}", "<span>"+text+"</span>", true)
}

// textPaintSemantic extracts the semantic text for the same rendering
// printBoxOps builds, so tests can prove the words stay unchanged.
func textPaintSemantic(t *testing.T, rules, body string) string {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	doc, err := pdf.ParseSemantic(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	texts := make([]string, 0, len(doc.Pages))

	for _, page := range doc.Pages {
		texts = append(texts, page.Text)
	}

	return strings.Join(texts, "\n")
}

func nearTextPaint(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// Malformed values: validDecorationCascadeValue in
// internal/layout/style_decoration_valid.go drops invalid declarations
// at cascade merge time, so a later malformed duplicate leaves the
// earlier valid winner in force. The same-block pairs below assert
// that contract at PDF level.

// 98.7.1 text-decoration shorthand and 98.7.4 text-decoration-line.
// The shorthand expands line, style, color and thickness tokens onto
// the longhands and drops the whole declaration on any invalid token
// (internal/layout/style_properties.go applyTextDecorationProps).
func TestPrintTextPaintDecoration(t *testing.T) {
	t.Parallel()

	none := textPaintOps(t, "text-decoration:none", textPaintInk)
	if len(none.Strokes) != 0 || len(none.Texts) != 1 {
		t.Fatalf("none: strokes %v texts %v", none.Strokes, none.Texts)
	}

	under := textPaintOps(t, "text-decoration:underline", textPaintInk)
	if len(under.Strokes) != 1 {
		t.Fatalf("underline shorthand: strokes %v", under.Strokes)
	}

	if !slices.Equal(under.Texts, none.Texts) {
		t.Fatalf("text moved between none and underline: %v vs %v", under.Texts, none.Texts)
	}

	rule := "span{font-size:14pt;text-decoration:underline}"
	if got := textPaintSemantic(t, rule, "<span>ink</span>"); got != textPaintSemantic(t, "span{font-size:14pt}",
		"<span>ink</span>") {
		t.Fatalf("semantic text changed with underline: %q", got)
	}

	strike := textPaintOps(t, "text-decoration-line:line-through", textPaintInk)
	if len(strike.Strokes) != 1 || strike.Strokes[0].Y1 <= under.Strokes[0].Y1+2 {
		t.Fatalf("line-through: strokes %v underline Y %v", strike.Strokes, under.Strokes[0].Y1)
	}

	textPaintCheckDecorationOverBoth(t, strike)
	textPaintCheckDecorationComposite(t)
}

// textPaintCheckDecorationOverBoth pins overline ordering
// against line-through and the underline line-through group.
func textPaintCheckDecorationOverBoth(t *testing.T, strike *pdf.PageOps) {
	t.Helper()

	over := textPaintOps(t, "text-decoration-line:overline", textPaintInk)
	if len(over.Strokes) != 1 || over.Strokes[0].Y1 <= strike.Strokes[0].Y1+2 {
		t.Fatalf("overline: strokes %v strike Y %v", over.Strokes, strike.Strokes[0].Y1)
	}

	both := textPaintOps(t, "text-decoration-line:underline line-through", textPaintInk)
	if len(both.Strokes) != 2 {
		t.Fatalf("underline line-through: strokes %v", both.Strokes)
	}

	kept := textPaintOps(t, "text-decoration-line:underline;text-decoration-line:bogus", textPaintInk)
	if len(kept.Strokes) != 1 {
		t.Fatalf("malformed line must keep underline: strokes %v", kept.Strokes)
	}
}

// textPaintCheckDecorationComposite pins the composite shorthand,
// the full dashed shorthand segments, and invalid-token dropping.
func textPaintCheckDecorationComposite(t *testing.T) {
	t.Helper()

	composite := textPaintOps(t, "text-decoration:underline line-through", textPaintInk)
	if len(composite.Strokes) != 2 {
		t.Fatalf("composite shorthand lines must paint both: strokes %v", composite.Strokes)
	}

	full := textPaintOps(t, "text-decoration:underline dashed red 3pt", "abcdefgh")
	if len(full.Strokes) < 3 {
		t.Fatalf("full shorthand must paint dashed segments: strokes %v", full.Strokes)
	}

	for _, stroke := range full.Strokes {
		if stroke.Color != [3]float64{1, 0, 0} || !nearTextPaint(stroke.Width, 3, 0.01) {
			t.Fatalf("full shorthand segment %v, want red width 3", stroke)
		}
	}

	keptShort := textPaintOps(t, "text-decoration:underline;text-decoration:underline bogus", textPaintInk)
	if len(keptShort.Strokes) != 1 {
		t.Fatalf("invalid shorthand token must drop the whole later declaration: strokes %v", keptShort.Strokes)
	}
}

// 98.7.2 text-decoration-color paints the stroke, not the glyphs.
func TestPrintTextPaintDecorationColor(t *testing.T) {
	t.Parallel()

	red := textPaintOps(t, "text-decoration:underline;text-decoration-color:red", textPaintInk)
	if len(red.Strokes) != 1 || red.Strokes[0].Color != [3]float64{1, 0, 0} {
		t.Fatalf("red decoration: strokes %v", red.Strokes)
	}

	if len(red.Texts) != 1 || red.Texts[0].Color != [3]float64{0, 0, 0} {
		t.Fatalf("glyph color must stay black: texts %v", red.Texts)
	}

	kept := textPaintOps(t, "text-decoration:underline;text-decoration-color:red;text-decoration-color:boguscolor",
		textPaintInk)

	if len(kept.Strokes) != 1 || kept.Strokes[0].Color != [3]float64{1, 0, 0} {
		t.Fatalf("malformed color must keep red: strokes %v", kept.Strokes)
	}

	control := textPaintSemantic(t, "span{font-size:14pt;text-decoration:underline}", "<span>ink</span>")
	changed := textPaintSemantic(t, "span{font-size:14pt;text-decoration:underline;text-decoration-color:red}",
		"<span>ink</span>")

	if control != changed {
		t.Fatalf("semantic text changed: %q vs %q", control, changed)
	}
}

// 98.7.3 text-decoration-inset trims both stroke ends. One length applies
// to both ends; two lengths trim the start and end independently.
func TestPrintTextPaintDecorationInset(t *testing.T) {
	t.Parallel()

	plain := textPaintOps(t, "text-decoration:underline", "abcdef")
	inset := textPaintOps(t, "text-decoration:underline;text-decoration-inset:3pt", "abcdef")

	if len(plain.Strokes) != 1 || len(inset.Strokes) != 1 {
		t.Fatalf("strokes plain %v inset %v", plain.Strokes, inset.Strokes)
	}

	if d := inset.Strokes[0].X1 - plain.Strokes[0].X1; !nearTextPaint(d, 3, 0.6) {
		t.Errorf("inset start shift %v, want 3pt", d)
	}

	if d := plain.Strokes[0].X2 - inset.Strokes[0].X2; !nearTextPaint(d, 3, 0.6) {
		t.Errorf("inset end shift %v, want 3pt", d)
	}

	two := textPaintOps(t, "text-decoration:underline;text-decoration-inset:3pt 6pt", "abcdef")
	if len(two.Strokes) != 1 {
		t.Fatalf("two-length inset: strokes %v", two.Strokes)
	}

	if d := two.Strokes[0].X1 - plain.Strokes[0].X1; !nearTextPaint(d, 3, 0.6) {
		t.Fatalf("two-length inset start trim %v, want 3pt", d)
	}

	if d := plain.Strokes[0].X2 - two.Strokes[0].X2; !nearTextPaint(d, 6, 0.6) {
		t.Fatalf("two-length inset end trim %v, want 6pt", d)
	}

	kept := textPaintOps(t, "text-decoration:underline;text-decoration-inset:3pt;text-decoration-inset:bogus", "abcdef")
	if len(kept.Strokes) != 1 {
		t.Fatalf("malformed inset strokes: %v", kept.Strokes)
	}

	if d := kept.Strokes[0].X1 - plain.Strokes[0].X1; !nearTextPaint(d, 3, 0.6) {
		t.Fatalf("malformed inset must keep the 3pt trim, start shift %v", d)
	}
}

// 98.7.5 text-decoration-skip shorthand: none paints one continuous
// stroke, spaces splits per word.
func TestPrintTextPaintSkipShorthand(t *testing.T) {
	t.Parallel()

	decl := func(extra string) *pdf.PageOps {
		return printBoxOps(t, "span{font-size:14pt;white-space:nowrap;text-decoration:underline;"+extra+"}",
			"<span>alpha beta</span>", true)
	}

	none := decl("text-decoration-skip:none")
	if len(none.Strokes) != 1 {
		t.Fatalf("skip none: strokes %v", none.Strokes)
	}

	spaces := decl("text-decoration-skip:spaces")
	if len(spaces.Strokes) != 2 {
		t.Fatalf("skip spaces: strokes %v", spaces.Strokes)
	}

	kept := decl("text-decoration-skip:spaces;text-decoration-skip:bogus")
	if len(kept.Strokes) != 2 {
		t.Fatalf("malformed skip must keep spaces split: strokes %v", kept.Strokes)
	}
}

// 98.7.6 text-decoration-skip-box:all breaks the stroke at a padded item.
func TestPrintTextPaintSkipBox(t *testing.T) {
	t.Parallel()

	page := func(middle string) *pdf.PageOps {
		body := `<p><span style="text-decoration:underline">ab</span>` +
			`<span style="text-decoration:underline;padding:0 6pt;` + middle + `">cd</span>` +
			`<span style="text-decoration:underline">ef</span></p>`

		return printBoxOps(t, "p{font-size:14pt;margin:0}", body, true)
	}

	if got := page(""); len(got.Strokes) != 1 {
		t.Fatalf("continuous run: strokes %v", got.Strokes)
	}

	if got := page("text-decoration-skip-box:all"); len(got.Strokes) != 2 {
		t.Fatalf("skip-box all: strokes %v", got.Strokes)
	}

	if got := page("text-decoration-skip-box:all;text-decoration-skip-box:bogus"); len(got.Strokes) != 2 {
		t.Fatalf("malformed skip-box must keep all: strokes %v", got.Strokes)
	}
}

// 98.7.7 text-decoration-skip-ink:auto gaps the stroke at descenders.
func TestPrintTextPaintSkipInk(t *testing.T) {
	t.Parallel()

	none := textPaintOps(t, "text-decoration:underline;text-decoration-skip-ink:none", "paying")
	if len(none.Strokes) != 1 {
		t.Fatalf("skip-ink none: strokes %v", none.Strokes)
	}

	auto := textPaintOps(t, "text-decoration:underline;text-decoration-skip-ink:auto", "paying")
	if len(auto.Strokes) < 2 {
		t.Fatalf("skip-ink auto must split at descenders: strokes %v", auto.Strokes)
	}

	for _, stroke := range auto.Strokes {
		if stroke.X2-stroke.X1 >= none.Strokes[0].X2-none.Strokes[0].X1 {
			t.Fatalf("auto segment %v must be shorter than the none span %v", stroke, none.Strokes[0])
		}
	}

	kept := textPaintOps(t, "text-decoration:underline;text-decoration-skip-ink:auto;text-decoration-skip-ink:bogus",
		"paying")

	if len(kept.Strokes) < 2 {
		t.Fatalf("malformed skip-ink must keep auto gaps: strokes %v", kept.Strokes)
	}
}

// 98.7.8 text-decoration-skip-self: skip-all suppresses the stroke and
// no-skip turns space skipping back off.
func TestPrintTextPaintSkipSelf(t *testing.T) {
	t.Parallel()

	suppressed := textPaintOps(t, "text-decoration:underline;text-decoration-skip-self:skip-all", textPaintInk)
	if len(suppressed.Strokes) != 0 || len(suppressed.Texts) != 1 {
		t.Fatalf("skip-self skip-all: strokes %v texts %v", suppressed.Strokes, suppressed.Texts)
	}

	decl := func(extra string) *pdf.PageOps {
		return printBoxOps(t, "span{font-size:14pt;white-space:nowrap;text-decoration:underline;"+extra+"}",
			"<span>alpha beta</span>", true)
	}

	spaces := decl("text-decoration-skip-spaces:all")
	if len(spaces.Strokes) != 2 {
		t.Fatalf("skip-spaces all baseline: strokes %v", spaces.Strokes)
	}

	noSkip := decl("text-decoration-skip-spaces:all;text-decoration-skip-self:no-skip")
	if len(noSkip.Strokes) != 1 {
		t.Fatalf("skip-self no-skip must restore one stroke: strokes %v", noSkip.Strokes)
	}

	kept := textPaintOps(t, "text-decoration:underline;text-decoration-skip-self:skip-all;text-decoration-skip-self:sk"+
		"ip-all skip-all", textPaintInk)

	if len(kept.Strokes) != 0 {
		t.Fatalf("malformed skip-self must keep skip-all: strokes %v", kept.Strokes)
	}
}

// 98.7.9 text-decoration-skip-spaces: all splits per word, none is solid.
func TestPrintTextPaintSkipSpaces(t *testing.T) {
	t.Parallel()

	decl := func(extra string) *pdf.PageOps {
		return printBoxOps(t, "span{font-size:14pt;white-space:nowrap;text-decoration:underline;"+extra+"}",
			"<span>alpha beta</span>", true)
	}

	all := decl("text-decoration-skip-spaces:all")
	if len(all.Strokes) != 2 {
		t.Fatalf("skip-spaces all: strokes %v", all.Strokes)
	}

	none := decl("text-decoration-skip-spaces:none")
	if len(none.Strokes) != 1 {
		t.Fatalf("skip-spaces none: strokes %v", none.Strokes)
	}

	if none.Strokes[0].X2-none.Strokes[0].X1 <= all.Strokes[0].X2-all.Strokes[0].X1 {
		t.Fatalf("none span must cover the space gap: none %v all %v", none.Strokes[0], all.Strokes[0])
	}

	kept := decl("text-decoration-skip-spaces:all;text-decoration-skip-spaces:start start")
	if len(kept.Strokes) != 2 {
		t.Fatalf("malformed skip-spaces must keep all: strokes %v", kept.Strokes)
	}
}

// 98.7.10 text-decoration-style: dashed breaks the stroke, double paints
// two parallel strokes.
func TestPrintTextPaintDecorationStyle(t *testing.T) {
	t.Parallel()

	solid := textPaintOps(t, "text-decoration:underline;text-decoration-style:solid", "abcdefgh")
	if len(solid.Strokes) != 1 {
		t.Fatalf("solid: strokes %v", solid.Strokes)
	}

	dashed := textPaintOps(t, "text-decoration:underline;text-decoration-style:dashed", "abcdefgh")
	if len(dashed.Strokes) < 3 {
		t.Fatalf("dashed must break into segments: strokes %v", dashed.Strokes)
	}

	for _, stroke := range dashed.Strokes {
		if stroke.X2-stroke.X1 >= solid.Strokes[0].X2-solid.Strokes[0].X1 {
			t.Fatalf("dash segment %v must be shorter than the solid span", stroke)
		}
	}

	double := textPaintOps(t, "text-decoration:underline;text-decoration-style:double", "abcdefgh")
	if len(double.Strokes) != 2 || double.Strokes[0].Y1 == double.Strokes[1].Y1 {
		t.Fatalf("double must paint two offset strokes: strokes %v", double.Strokes)
	}

	kept := textPaintOps(t, "text-decoration:underline;text-decoration-style:dashed;text-decoration-style:bogus",
		"abcdefgh")

	if len(kept.Strokes) < 3 {
		t.Fatalf("malformed style must keep dashed: strokes %v", kept.Strokes)
	}
}

// 98.7.11 text-decoration-thickness sets the stroke width in points.
func TestPrintTextPaintThickness(t *testing.T) {
	t.Parallel()

	plain := textPaintOps(t, "text-decoration:underline", textPaintInk)
	thick := textPaintOps(t, "text-decoration:underline;text-decoration-thickness:3pt", textPaintInk)

	if len(plain.Strokes) != 1 || len(thick.Strokes) != 1 {
		t.Fatalf("strokes plain %v thick %v", plain.Strokes, thick.Strokes)
	}

	if !nearTextPaint(thick.Strokes[0].Width, 3, 0.01) {
		t.Fatalf("thickness 3pt: stroke width %v", thick.Strokes[0].Width)
	}

	if plain.Strokes[0].Width >= thick.Strokes[0].Width {
		t.Fatalf("default width %v must be thinner than 3pt", plain.Strokes[0].Width)
	}

	kept := textPaintOps(t, "text-decoration:underline;text-decoration-thickness:3pt;text-decoration-thickness:bogus",
		textPaintInk)

	if len(kept.Strokes) != 1 || !nearTextPaint(kept.Strokes[0].Width, 3, 0.01) {
		t.Fatalf("malformed thickness must keep 3pt: strokes %v", kept.Strokes)
	}

	auto := textPaintOps(t, "text-decoration:underline;text-decoration-thickness:3pt;text-decoration-thickness:auto",
		textPaintInk)

	if len(auto.Strokes) != 1 || auto.Strokes[0].Width == thick.Strokes[0].Width {
		t.Fatalf("thickness auto must reset to the default width: strokes %v", auto.Strokes)
	}
}

// 98.7.12, 98.7.13, 98.7.14, 98.7.16 text-emphasis marks: filled marks are
// small fills, open marks are stroked boxes, position moves them across
// the text, and color longhands recolor them.
func TestPrintTextPaintEmphasis(t *testing.T) {
	t.Parallel()

	textPaintCheckEmphasisShorthand(t)
	textPaintCheckEmphasisColorOpen(t)
	textPaintCheckEmphasisPosition(t)
	textPaintCheckEmphasisInherited(t)
}

// textPaintCheckEmphasisShorthand pins the control and the
// shorthand mark color and size.
func textPaintCheckEmphasisShorthand(t *testing.T) {
	t.Helper()

	control := textPaintOps(t, "", "ABCDE")
	if len(control.Fills) != 0 {
		t.Fatalf("control without emphasis: fills %v", control.Fills)
	}

	shorthand := textPaintOps(t, "text-emphasis:filled dot #c00", "ABCDE")
	if len(shorthand.Fills) != 5 {
		t.Fatalf("emphasis shorthand marks: fills %v", shorthand.Fills)
	}

	for _, fill := range shorthand.Fills {
		if !nearTextPaint(fill.Color[0], 0.8, 0.01) || fill.Color[1] != 0 || fill.Color[2] != 0 {
			t.Fatalf("emphasis mark color %v, want #c00", fill.Color)
		}

		if fill.W > 6 || fill.H > 6 {
			t.Fatalf("emphasis mark too large: %v", fill)
		}
	}
}

// textPaintCheckEmphasisColorOpen pins blue, kept-color and
// open emphasis marks.
func textPaintCheckEmphasisColorOpen(t *testing.T) {
	t.Helper()

	blue := printBoxOps(t, "span{font-size:14pt;text-emphasis-style:dot;text-emphasis-color:#00f}", "<span>AB</span>",
		true)

	if len(blue.Fills) != 2 || blue.Fills[0].Color != [3]float64{0, 0, 1} {
		t.Fatalf("emphasis color blue: fills %v", blue.Fills)
	}

	keptColor := textPaintOps(t, "text-emphasis-style:dot;text-emphasis-color:red;text-emphasis-color:boguscolor", "AB")
	if len(keptColor.Fills) != 2 || keptColor.Fills[0].Color != [3]float64{1, 0, 0} {
		t.Fatalf("malformed emphasis color must keep red: fills %v", keptColor.Fills)
	}

	open := textPaintOps(t, "text-emphasis-style:open sesame", "AB")
	if len(open.Fills) != 0 || len(open.Strokes) < 4 {
		t.Fatalf("open emphasis must stroke boxes: fills %v strokes %v", open.Fills, open.Strokes)
	}
}

// textPaintCheckEmphasisPosition pins over/under positions
// and the malformed-kept position, style and shorthand.
func textPaintCheckEmphasisPosition(t *testing.T) {
	t.Helper()

	over := textPaintOps(t, "text-emphasis-style:dot;text-emphasis-position:over", "AB")
	under := textPaintOps(t, "text-emphasis-style:dot;text-emphasis-position:under", "AB")

	if len(over.Fills) != 2 || len(under.Fills) != 2 {
		t.Fatalf("position marks: over %v under %v", over.Fills, under.Fills)
	}

	if d := over.Fills[0].Y - under.Fills[0].Y; d < 10 {
		t.Fatalf("under marks must sit below over marks in PDF space by 10pt+, got %v", d)
	}

	keptStyle := textPaintOps(t, "text-emphasis-style:dot;text-emphasis-style:bogusstyle", "AB")
	if len(keptStyle.Fills) != 2 {
		t.Fatalf("malformed emphasis style must keep dot marks: fills %v", keptStyle.Fills)
	}

	keptShorthand := textPaintOps(t, "text-emphasis:dot red;text-emphasis:bogus", "AB")
	if len(keptShorthand.Fills) != 2 || keptShorthand.Fills[0].Color != [3]float64{1, 0, 0} {
		t.Fatalf("malformed emphasis shorthand must keep red marks: fills %v", keptShorthand.Fills)
	}

	keptPos := textPaintOps(t, "text-emphasis-style:dot;text-emphasis-position:under;text-emphasis-position:bogusposit"+
		"ion", "AB")

	if len(keptPos.Fills) != 2 {
		t.Fatalf("malformed emphasis position fills: %v", keptPos.Fills)
	}

	if d := keptPos.Fills[0].Y - under.Fills[0].Y; !nearTextPaint(d, 0, 0.6) {
		t.Fatalf("malformed emphasis position must keep under, Y shift %v", d)
	}
}

// textPaintCheckEmphasisInherited pins inherited marks and
// the child color override.
func textPaintCheckEmphasisInherited(t *testing.T) {
	t.Helper()

	// Inherited marks: the parent rule reaches the span text (CustomProps
	// inherit), and a child color longhand wins over the parent color.
	inherited := printBoxOps(t, "div{font-size:14pt;text-emphasis-style:dot;text-emphasis-color:#00f}", "<div>AB</div>",
		true)

	if len(inherited.Fills) != 2 || inherited.Fills[0].Color != [3]float64{0, 0, 1} {
		t.Fatalf("inherited emphasis: fills %v", inherited.Fills)
	}

	override := printBoxOps(t,
		"div{font-size:14pt;text-emphasis-style:dot;text-emphasis-color:#00f}span{text-emphasis-color:#0f0}",
		"<div><span>AB</span></div>", true)

	if len(override.Fills) != 2 || override.Fills[0].Color != [3]float64{0, 1, 0} {
		t.Fatalf("child override emphasis color: fills %v", override.Fills)
	}
}

// 98.7.15 text-emphasis-skip. paintEmphasis skips runes per
// emphasisSkipModes: explicit spaces skips only the space (4 marks on
// "a b,c"), spaces punctuation also skips the comma (3 marks), and an
// undeclared skip uses the initial spaces punctuation (3 marks).
func TestPrintTextPaintEmphasisSkip(t *testing.T) {
	t.Parallel()

	ops := func(decl string) *pdf.PageOps {
		return printBoxOps(t, "p{font-size:12pt;margin:0;text-emphasis-style:dot;"+decl+"}", "<p>a b,c</p>", true)
	}

	spaces := ops("text-emphasis-skip:spaces")
	if len(spaces.Fills) != 4 {
		t.Fatalf("skip spaces marks: fills %v", spaces.Fills)
	}

	punct := ops("text-emphasis-skip:spaces punctuation")
	if len(punct.Fills) != 3 {
		t.Fatalf("skip spaces punctuation must drop the comma mark: fills %v", punct.Fills)
	}

	initial := ops("")
	if len(initial.Fills) != 3 {
		t.Fatalf("undeclared skip must use the initial spaces punctuation: fills %v", initial.Fills)
	}

	rules := "p{font-size:12pt;margin:0;text-emphasis-style:dot;text-emphasis-skip:spaces}"
	if got := textPaintSemantic(t, rules, "<p>a b,c</p>"); !strings.Contains(got, "a b,c") {
		t.Fatalf("semantic text must stay selectable: %q", got)
	}
}

// 98.7.18 text-shadow paints an offset colored copy of the text run.
func TestPrintTextPaintShadow(t *testing.T) {
	t.Parallel()

	control := textPaintOps(t, "", textPaintInk)
	if len(control.Texts) != 1 {
		t.Fatalf("control texts: %v", control.Texts)
	}

	changed := textPaintOps(t, "text-shadow:3pt 0pt 0pt red", textPaintInk)
	if len(changed.Texts) != 2 {
		t.Fatalf("shadow texts: %v", changed.Texts)
	}

	var shadow, main pdf.TextRun

	for _, run := range changed.Texts {
		if run.Color == [3]float64{1, 0, 0} {
			shadow = run
		} else {
			main = run
		}
	}

	if shadow.Text != textPaintInk || main.Text != textPaintInk || !nearTextPaint(shadow.X-main.X, 3, 0.6) {
		t.Fatalf("shadow %v main %v, want red copy 3pt right of ink", shadow, main)
	}

	if !nearTextPaint(shadow.Y, main.Y, 0.01) {
		t.Fatalf("zero-y shadow must share the baseline: %v vs %v", shadow, main)
	}

	textPaintCheckShadowColorThird(t)
	textPaintCheckShadowKeptNone(t, main)
}

// textPaintCheckShadowColorThird pins the color-as-third-token
// shadow form painting a red copy.
func textPaintCheckShadowColorThird(t *testing.T) {
	t.Helper()

	colorThird := textPaintOps(t, "text-shadow:3pt 0pt red", textPaintInk)
	foundRed := false

	for _, run := range colorThird.Texts {
		if run.Color == [3]float64{1, 0, 0} {
			foundRed = true
		}
	}

	if !foundRed {
		t.Fatalf("color as third token must paint a red shadow: texts %v", colorThird.Texts)
	}
}

// textPaintCheckShadowKeptNone pins the malformed-kept shadow
// copy and the none clearing it.
func textPaintCheckShadowKeptNone(t *testing.T, main pdf.TextRun) {
	t.Helper()

	kept := textPaintOps(t, "text-shadow:3pt 0pt 0pt red;text-shadow:bogus", textPaintInk)
	if len(kept.Texts) != 2 {
		t.Fatalf("malformed shadow must keep the red copy: texts %v", kept.Texts)
	}

	keptRed := false

	for _, run := range kept.Texts {
		if run.Color == [3]float64{1, 0, 0} && nearTextPaint(run.X-main.X, 3, 0.6) {
			keptRed = true
		}
	}

	if !keptRed {
		t.Fatalf("malformed shadow must keep the offset red copy: texts %v", kept.Texts)
	}

	none := textPaintOps(t, "text-shadow:3pt 0pt 0pt red;text-shadow:none", textPaintInk)
	if len(none.Texts) != 1 {
		t.Fatalf("shadow none must clear the copy: texts %v", none.Texts)
	}
}

// 98.7.19 text-underline-offset moves the stroke only.
func TestPrintTextPaintUnderlineOffset(t *testing.T) {
	t.Parallel()

	plain := textPaintOps(t, "text-decoration:underline", textPaintInk)
	moved := textPaintOps(t, "text-decoration:underline;text-underline-offset:4pt", textPaintInk)

	if len(plain.Strokes) != 1 || len(moved.Strokes) != 1 {
		t.Fatalf("strokes plain %v moved %v", plain.Strokes, moved.Strokes)
	}

	if d := plain.Strokes[0].Y1 - moved.Strokes[0].Y1; !nearTextPaint(d, 4, 0.6) {
		t.Errorf("offset stroke drop %v, want 4pt", d)
	}

	if !slices.Equal(plain.Texts, moved.Texts) {
		t.Fatalf("offset must not move text: %v vs %v", plain.Texts, moved.Texts)
	}

	kept := textPaintOps(t, "text-decoration:underline;text-underline-offset:4pt;text-underline-offset:bogus",
		textPaintInk)

	if len(kept.Strokes) != 1 {
		t.Fatalf("malformed offset strokes: %v", kept.Strokes)
	}

	if d := plain.Strokes[0].Y1 - kept.Strokes[0].Y1; !nearTextPaint(d, 4, 0.6) {
		t.Fatalf("malformed offset must keep the 4pt drop, got %v", d)
	}
}

// 98.7.20 text-underline-position. paintDecoration adds
// underlinePositionShift to underY: under drops by
// max(descent*0.4, size*0.15), left and right by the smaller
// max(descent*0.25, size*0.10). Canvas Y grows down, so each drop is a
// smaller PDF Y. At 14pt the size floors alone are 2.1pt and 1.4pt.
func TestPrintTextPaintUnderlinePosition(t *testing.T) {
	t.Parallel()

	plain := textPaintOps(t, "text-decoration:underline", "acemnorstu")
	under := textPaintOps(t, "text-decoration:underline;text-underline-position:under", "acemnorstu")
	left := textPaintOps(t, "text-decoration:underline;text-underline-position:left", "acemnorstu")
	right := textPaintOps(t, "text-decoration:underline;text-underline-position:right", "acemnorstu")

	for name, ops := range map[string]*pdf.PageOps{"under": under, "left": left, "right": right} {
		if len(ops.Strokes) != 1 {
			t.Fatalf("%s: strokes %v", name, ops.Strokes)
		}
	}

	if len(plain.Strokes) != 1 {
		t.Fatalf("plain: strokes %v", plain.Strokes)
	}

	// PDF Y is flipped canvas Y: a positive drop means under sits lower.
	underDrop := plain.Strokes[0].Y1 - under.Strokes[0].Y1
	if underDrop < 1.8 {
		t.Fatalf("under drop %v, want at least the 2.1pt size floor at 14pt", underDrop)
	}

	for name, ops := range map[string]*pdf.PageOps{"left": left, "right": right} {
		drop := plain.Strokes[0].Y1 - ops.Strokes[0].Y1
		if drop < 1 {
			t.Errorf("%s drop %v, want at least the 1.4pt size floor at 14pt", name, drop)
		}

		if drop >= underDrop {
			t.Errorf("%s drop %v must stay smaller than the under drop %v", name, drop, underDrop)
		}
	}
}

// 98.7.17 text-rendering is stored and validated locally
// (internal/layout/text_rendering.go) but has no paint effect in this
// engine, and upstream only bakes it into SVG text. Identical operations
// document the no-effect verdict; no effect is invented. Full value and
// malformed coverage lives in blinkless_text_rendering_test.go.
func TestPrintTextPaintRendering(t *testing.T) {
	t.Parallel()

	control := textPaintOps(t, "", textPaintInk)
	legible := textPaintOps(t, "text-rendering:optimizeLegibility", textPaintInk)

	if !slices.Equal(control.Texts, legible.Texts) ||
		!slices.Equal(control.Strokes, legible.Strokes) ||
		!slices.Equal(control.Fills, legible.Fills) {
		t.Fatalf("text-rendering changed ops unexpectedly: %v vs %v", control, legible)
	}
}

// 98.7.21-98.7.23 -webkit-text-stroke now paints through the native PDF
// path (stroking color, line width, render mode 2; see
// internal/layout/text_stroke.go). pdf.PageOps records none of those
// operators, so equality here pins only that glyph positions, fills, and
// stroke paths do not move. Stream-level stroke proof lives in
// blinkless_text_stroke_test.go and blinkless_text_stroke_color_test.go.
func TestPrintTextPaintStroke(t *testing.T) {
	t.Parallel()

	control := textPaintOps(t, "", textPaintInk)

	for _, decl := range []string{
		"-webkit-text-stroke:2pt red",
		"-webkit-text-stroke-width:2pt",
		"-webkit-text-stroke-color:red",
		"-webkit-text-stroke-width:2pt;-webkit-text-stroke-color:red",
	} {
		ops := textPaintOps(t, decl, textPaintInk)
		if !slices.Equal(control.Texts, ops.Texts) ||
			!slices.Equal(control.Strokes, ops.Strokes) ||
			!slices.Equal(control.Fills, ops.Fills) {
			t.Fatalf("%s changed ops unexpectedly: %v vs %v", decl, control, ops)
		}
	}
}
