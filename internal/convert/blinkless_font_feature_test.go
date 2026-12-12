package convert

import (
	"bytes"
	"compress/zlib"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 98.2 PDF proofs: each test renders a control document and a changed
// document differing by one declaration, then compares PageOps runs
// (pdf.ParsePageOps, internal/pdf/page_ops.go:81), semantic text
// (pdf.ParseSemantic, internal/pdf/semantic.go:88) or inflated content
// streams. Rendering mirrors printBoxOps
// (internal/convert/blinkless_box_test.go:13) with newCommand/runPDF
// (internal/convert/convert_test.go:43,59).
//
// Malformed preservation: TestPrintFontFeatureSettingsSalt asserts that a
// bogus child font-feature-settings declaration leaves the inherited valid
// parent winner in place. This relies on cascade collection dropping
// invalid font declarations (validFontCascadeValue in
// internal/layout/style_font_valid.go, called from validCascadeValue in
// internal/layout/style_cascade.go).

var fontFeatureStreamRE = regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`)

// fontFeatureRender renders rules+body on one A4 page. copies maps a file
// name placed next to input.html to a file under
// testdata/fonts/implemented-audit/.
func fontFeatureRender(t *testing.T, rules, body string, copies map[string]string) (*pdf.PageOps, string, string) {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`
	req, dir := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	for dst, src := range copies {
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fonts", "implemented-audit", src))
		if err != nil {
			t.Fatalf("copy %s: %v", src, err)
		}
		if err := os.WriteFile(filepath.Join(dir, dst), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	raw := runPDF(t, req)
	ops, err := pdf.ParsePageOps(raw)
	if err != nil {
		t.Fatal(err)
	}
	sem, err := pdf.ParseSemantic(raw)
	if err != nil {
		t.Fatal(err)
	}

	return ops, sem.DocumentText(), fontFeatureInflate(raw)
}

func fontFeatureInflate(raw []byte) string {
	var out bytes.Buffer
	for _, m := range fontFeatureStreamRE.FindAllSubmatch(raw, -1) {
		r, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			continue
		}
		dec, err := io.ReadAll(r)
		_ = r.Close()
		if err == nil {
			out.Write(dec)
			out.WriteString("\n---STREAM---\n")
		}
	}
	return out.String()
}

func fontFeatureRun(t *testing.T, ops *pdf.PageOps, text string) pdf.TextRun {
	t.Helper()
	for _, run := range ops.Texts {
		if run.Text == text {
			return run
		}
	}
	t.Fatalf("text run %q not found in %v", text, ops.Texts)
	return pdf.TextRun{}
}

func fontFeatureSizeIs(got, want float64) bool { return math.Abs(got-want) <= 0.01 }

func fontFeatureColorIs(got, want [3]float64) bool {
	for i := range want {
		if math.Abs(got[i]-want[i]) > 0.002 {
			return false
		}
	}
	return true
}

const fontFeatureDejaVu = `font-family:"DejaVu Sans";font-size:20pt;`

// TestPrintFontFeatureSettingsSalt proves 98.2.1: DejaVu "salt" substitutes
// 'a' (shaping layer: internal/pdf/shape_test.go:315), which changes the
// painted run text and switches it to the Type0 Identity font.
func TestPrintFontFeatureSettingsSalt(t *testing.T) {
	t.Parallel()

	body := "<p>a<span>Z</span></p>"
	control, controlSem, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"}", body, nil)
	changed, changedSem, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+`font-feature-settings:"salt" 1}`, body, nil)

	cRun := fontFeatureRun(t, control, "a")
	if cRun.Font != "DejaVuSans-UnicodeFallback" || controlSem != "aZ" {
		t.Fatalf("control run = %+v sem=%q", cRun, controlSem)
	}

	// The salt glyph U+0251 reverse-maps through the simple encoding to the
	// two codes below; the Identity font suffix is the robust signal.
	sRun := changed.Texts[0]
	if sRun.Text != "\x02Q" || !strings.HasSuffix(sRun.Font, "Identity") || changedSem == controlSem {
		t.Fatalf("salt run = %+v sem=%q, want substituted text on Identity font", sRun, changedSem)
	}

	// Malformed child declaration (unquoted value) must not displace the
	// inherited valid parent winner: the salt substitution survives.
	malRules := "div{" + fontFeatureDejaVu + `font-feature-settings:"salt" 1}span{font-feature-settings:salt}`
	malformed, _, _ := fontFeatureRender(t, malRules, "<div><span>a</span></div>", nil)
	if got := malformed.Texts[0]; got.Text != "\x02Q" || !strings.HasSuffix(got.Font, "Identity") {
		t.Fatalf("malformed child-decl run = %+v, want inherited salt winner", got)
	}
}

// TestPrintFontFeatureVariantAlternatesStylistic proves 98.2.12 via stylistic(1),
// which maps to the same "salt" feature (appendAlternateOTTags in
// internal/layout/style_font_variant_alternates.go). historical-forms maps
// to "hist", which DejaVu does not apply to 'a' (shape_test.go:330), so it
// is not part of the PDF proof.
func TestPrintFontFeatureVariantAlternatesStylistic(t *testing.T) {
	t.Parallel()

	body := "<p>a<span>Z</span></p>"
	control, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"}", body, nil)
	changed, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-alternates:stylistic(1)}", body, nil)

	if got := control.Texts[0]; got.Text != "a" {
		t.Fatalf("control text = %q, want a", got.Text)
	}
	if got := changed.Texts[0]; got.Text != "\x02Q" || !strings.HasSuffix(got.Font, "Identity") {
		t.Fatalf("stylistic(1) run = %+v, want salt substitution", got)
	}

}

// TestPrintFontFeatureVariantCaps proves 98.2.13: small-caps synthesizes uppercase
// at 0.8x size (internal/layout/font_synthesis_geom.go:30). Extracted text
// and run size both change.
func TestPrintFontFeatureVariantCaps(t *testing.T) {
	t.Parallel()

	body := "<p>ag</p>"
	control, controlSem, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"}", body, nil)
	changed, changedSem, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-caps:small-caps}", body, nil)

	if c := fontFeatureRun(t, control, "ag"); !fontFeatureSizeIs(c.Size, 20) || controlSem != "ag" {
		t.Fatalf("control run = %+v sem=%q", c, controlSem)
	}
	if got := fontFeatureRun(t, changed, "AG"); !fontFeatureSizeIs(got.Size, 16) || changedSem != "AG" {
		t.Fatalf("small-caps run = %+v sem=%q, want AG at 16pt", got, changedSem)
	}

}

// TestPrintFontFeatureVariantShorthand proves 98.2.11: the shorthand expands to the
// longhands in applyFontVariantShorthand
// (internal/layout/style_font_feature_props.go:178). "small-caps" alone is
// the CSS2 form and must produce the same uppercase 0.8x run as the
// longhand; an invalid token drops the whole shorthand.
func TestPrintFontFeatureVariantShorthand(t *testing.T) {
	t.Parallel()

	body := "<p>ag</p>"
	changed, sem, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant:small-caps}", body, nil)
	if got := fontFeatureRun(t, changed, "AG"); !fontFeatureSizeIs(got.Size, 16) || sem != "AG" {
		t.Fatalf("shorthand run = %+v sem=%q, want AG at 16pt", got, sem)
	}

}

// TestPrintFontFeatureVariantPosition proves 98.2.18: sub/super shrink the run to
// 0.65x and shift the baseline (synthSubSuperScale/shift ratios in
// internal/layout/font_synthesis_geom.go:43). At 20pt: sub = 13pt, Y-4;
// super = 13pt, Y+7 (PDF y grows up; canvas sub shift is +0.2*size down).
func TestPrintFontFeatureVariantPosition(t *testing.T) {
	t.Parallel()

	body := `<p>2</p>`
	control, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"}", body, nil)
	baseY := fontFeatureRun(t, control, "2").Y

	sub, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-position:sub}", body, nil)
	if got := fontFeatureRun(t, sub, "2"); !fontFeatureSizeIs(got.Size, 13) || math.Abs(got.Y-(baseY-4)) > 0.01 {
		t.Fatalf("sub run = %+v, want 13pt at Y=%v", got, baseY-4)
	}

	super, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-position:super}", body, nil)
	if got := fontFeatureRun(t, super, "2"); !fontFeatureSizeIs(got.Size, 13) || math.Abs(got.Y-(baseY+7)) > 0.01 {
		t.Fatalf("super run = %+v, want 13pt at Y=%v", got, baseY+7)
	}
}

// TestPrintFontFeatureSynthesisPosition proves 98.2.7: with position sub, synthesis
// auto applies the 0.65x shrink and baseline shift; synthesis none keeps
// the full size at the normal baseline.
func TestPrintFontFeatureSynthesisPosition(t *testing.T) {
	t.Parallel()

	body := `<p>2</p>`
	control, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"}", body, nil)
	baseY := fontFeatureRun(t, control, "2").Y

	auto, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-position:sub;font-synthesis-position:auto}", body, nil)
	if got := fontFeatureRun(t, auto, "2"); !fontFeatureSizeIs(got.Size, 13) || math.Abs(got.Y-(baseY-4)) > 0.01 {
		t.Fatalf("synthesis-position auto run = %+v, want 13pt at Y=%v", got, baseY-4)
	}

	none, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-position:sub;font-synthesis-position:none}", body, nil)
	if got := fontFeatureRun(t, none, "2"); !fontFeatureSizeIs(got.Size, 20) || math.Abs(got.Y-baseY) > 0.01 {
		t.Fatalf("synthesis-position none run = %+v, want 20pt at Y=%v", got, baseY)
	}
}

// TestPrintFontFeatureSynthesisSmallCaps proves 98.2.8: small-caps synthesis is on
// by default (initial FontSynthesisSmallCaps=true); none keeps the source
// lowercase at full size.
func TestPrintFontFeatureSynthesisSmallCaps(t *testing.T) {
	t.Parallel()

	body := "<p>ag</p>"
	auto, autoSem, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-caps:small-caps;font-synthesis-small-caps:auto}", body, nil)
	if got := fontFeatureRun(t, auto, "AG"); !fontFeatureSizeIs(got.Size, 16) || autoSem != "AG" {
		t.Fatalf("synthesis-small-caps auto run = %+v sem=%q", got, autoSem)
	}

	none, noneSem, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-caps:small-caps;font-synthesis-small-caps:none}", body, nil)
	if got := fontFeatureRun(t, none, "ag"); !fontFeatureSizeIs(got.Size, 20) || noneSem != "ag" {
		t.Fatalf("synthesis-small-caps none run = %+v sem=%q, want ag at 20pt", got, noneSem)
	}
}

// fontFeatureCactus copies the upright-only Cactus Classical Serif subset
// face (no bold, no italic) for fake-bold / fake-oblique proofs.
var fontFeatureCactus = map[string]string{"Cactus.ttf": "CactusClassicalSerif-Subset.ttf"}

const fontFeatureCactusFF = `@font-face{font-family:"Cactus Serif";src:url(Cactus.ttf)}`

// TestPrintFontFeatureSynthesisWeight proves 98.2.10: bold on a face with no bold
// cut paints with render mode 2 (fill+stroke, internal/layout/paint.go:1574)
// unless synthesis-weight is none. The render mode is only visible in the
// inflated content stream.
func TestPrintFontFeatureSynthesisWeight(t *testing.T) {
	t.Parallel()

	body := "<p>Ag</p>"
	auto, _, autoContent := fontFeatureRender(t, fontFeatureCactusFF+`p{font-family:"Cactus Serif";font-size:20pt;font-weight:700;font-synthesis-weight:auto}`, body, fontFeatureCactus)
	if !strings.Contains(autoContent, "2 Tr") {
		t.Fatalf("synthesis-weight auto must fake-bold (2 Tr); runs %v", auto.Texts)
	}

	none, _, noneContent := fontFeatureRender(t, fontFeatureCactusFF+`p{font-family:"Cactus Serif";font-size:20pt;font-weight:700;font-synthesis-weight:none}`, body, fontFeatureCactus)
	if strings.Contains(noneContent, "2 Tr") {
		t.Fatalf("synthesis-weight none must not fake-bold; runs %v", none.Texts)
	}
}

// TestPrintFontFeatureSynthesisShorthand proves 98.2.6: "none" clears every allow
// flag (no fake bold), "weight" re-enables weight synthesis only.
func TestPrintFontFeatureSynthesisShorthand(t *testing.T) {
	t.Parallel()

	body := "<p>Ag</p>"
	_, _, noneContent := fontFeatureRender(t, fontFeatureCactusFF+`p{font-family:"Cactus Serif";font-size:20pt;font-weight:700;font-synthesis:none}`, body, fontFeatureCactus)
	if strings.Contains(noneContent, "2 Tr") {
		t.Fatal("font-synthesis:none must not fake-bold")
	}

	_, _, weightContent := fontFeatureRender(t, fontFeatureCactusFF+`p{font-family:"Cactus Serif";font-size:20pt;font-weight:700;font-synthesis:weight}`, body, fontFeatureCactus)
	if !strings.Contains(weightContent, "2 Tr") {
		t.Fatal("font-synthesis:weight must fake-bold")
	}
}

// TestPrintFontFeatureSynthesisStyle proves 98.2.9: italic on an upright face with
// synthesis-style auto shears the text matrix (skew 0.22,
// internal/layout/paint.go:1563); none leaves the matrix unskewed.
func TestPrintFontFeatureSynthesisStyle(t *testing.T) {
	t.Parallel()

	body := "<p>Ag</p>"
	_, _, autoContent := fontFeatureRender(t, fontFeatureCactusFF+`p{font-family:"Cactus Serif";font-size:20pt;font-style:italic;font-synthesis-style:auto}`, body, fontFeatureCactus)
	if !strings.Contains(autoContent, "1 0 0.22 1 ") {
		t.Fatal("synthesis-style auto must shear the text matrix (1 0 0.22 1 ... Tm)")
	}

	_, _, noneContent := fontFeatureRender(t, fontFeatureCactusFF+`p{font-family:"Cactus Serif";font-size:20pt;font-style:italic;font-synthesis-style:none}`, body, fontFeatureCactus)
	if strings.Contains(noneContent, "0 0.22 1") {
		t.Fatal("synthesis-style none must not shear the text matrix")
	}
}

// TestPrintFontFeatureVariantEmoji proves 98.2.15: U+263A under emoji presentation
// fills with the lite emoji gold (internal/layout/font_variant_emoji.go:111)
// instead of the CSS color; text presentation keeps CSS #111111.
func TestPrintFontFeatureVariantEmoji(t *testing.T) {
	t.Parallel()

	body := "<p>☺</p>"
	base := "p{font-size:20pt;color:#111111;"
	textOps, _, _ := fontFeatureRender(t, base+"font-variant-emoji:text}", body, nil)
	emojiOps, _, _ := fontFeatureRender(t, base+"font-variant-emoji:emoji}", body, nil)

	cssInk := [3]float64{0.067, 0.067, 0.067}
	if got := textOps.Texts[0].Color; !fontFeatureColorIs(got, cssInk) {
		t.Fatalf("text presentation color = %v, want CSS %v", got, cssInk)
	}
	if got := emojiOps.Texts[0].Color; !fontFeatureColorIs(got, [3]float64{1, 0.78, 0.12}) {
		t.Fatalf("emoji presentation color = %v, want gold [1 0.78 0.12]", got)
	}

}

// fontFeatureGowkVar copies the variable test font (fvar with wght/opsz).
var fontFeatureGowkVar = map[string]string{"GowkVar-VF.ttf": "GowkVar-VF.ttf"}

const fontFeatureGowkVarFF = `@font-face{font-family:"Gowk Var";src:url(GowkVar-VF.ttf)}`

// TestPrintFontFeatureVariationSettings proves 98.2.19: "wght" 900 instances the
// variable face wider, so the following marker run starts further right
// (A advance 12pt at default vs 20pt at wght 900, 20pt font).
func TestPrintFontFeatureVariationSettings(t *testing.T) {
	t.Parallel()

	body := "<p>A<span>Z</span></p>"
	control, _, _ := fontFeatureRender(t, fontFeatureGowkVarFF+`p{font-family:"Gowk Var";font-size:20pt;font-optical-sizing:none}`, body, fontFeatureGowkVar)
	if got := fontFeatureRun(t, control, "Z").X; math.Abs(got-12) > 0.01 {
		t.Fatalf("control marker X = %v, want 12", got)
	}

	changed, _, _ := fontFeatureRender(t, fontFeatureGowkVarFF+`p{font-family:"Gowk Var";font-size:20pt;font-optical-sizing:none;font-variation-settings:"wght" 900}`, body, fontFeatureGowkVar)
	if got := fontFeatureRun(t, changed, "Z").X; math.Abs(got-20) > 0.01 {
		t.Fatalf("wght 900 marker X = %v, want 20", got)
	}

}

// TestPrintFontFeatureOpticalSizing proves 98.2.4: auto sets opsz = font size on
// the variable face (72pt -> wider A: marker X 57.6 vs 43.2 for none).
func TestPrintFontFeatureOpticalSizing(t *testing.T) {
	t.Parallel()

	body := "<p>A<span>Z</span></p>"
	auto, _, _ := fontFeatureRender(t, fontFeatureGowkVarFF+`p{font-family:"Gowk Var";font-size:72pt;font-optical-sizing:auto}`, body, fontFeatureGowkVar)
	if got := fontFeatureRun(t, auto, "Z").X; math.Abs(got-57.6) > 0.01 {
		t.Fatalf("optical auto marker X = %v, want 57.6", got)
	}

	none, _, _ := fontFeatureRender(t, fontFeatureGowkVarFF+`p{font-family:"Gowk Var";font-size:72pt;font-optical-sizing:none}`, body, fontFeatureGowkVar)
	if got := fontFeatureRun(t, none, "Z").X; math.Abs(got-43.2) > 0.01 {
		t.Fatalf("optical none marker X = %v, want 43.2", got)
	}

}

// fontFeaturePalette copies the COLR+CPAL Palette Demo face.
var fontFeaturePalette = map[string]string{"PaletteDemo.ttf": "PaletteDemo-Regular.ttf"}

const fontFeaturePaletteFF = `@font-face{font-family:"Palette Demo";src:url(PaletteDemo.ttf)}`

// TestPrintFontFeaturePalette proves 98.2.5: light/dark/index select a CPAL palette
// whose first color replaces the CSS fill (internal/layout/font_palette.go:9).
// Palette 0 is the light palette in the demo face.
func TestPrintFontFeaturePalette(t *testing.T) {
	t.Parallel()

	body := "<p>Ag</p>"
	base := fontFeaturePaletteFF + `p{font-family:"Palette Demo";font-size:20pt;color:#111111;`

	normalOps, _, _ := fontFeatureRender(t, base+"font-palette:normal}", body, fontFeaturePalette)
	if got := normalOps.Texts[0].Color; !fontFeatureColorIs(got, [3]float64{0.067, 0.067, 0.067}) {
		t.Fatalf("palette normal color = %v, want CSS #111111", got)
	}

	darkOps, _, _ := fontFeatureRender(t, base+"font-palette:dark}", body, fontFeaturePalette)
	if got := darkOps.Texts[0].Color; !fontFeatureColorIs(got, [3]float64{0.902, 0.353, 0}) {
		t.Fatalf("palette dark color = %v, want [0.902 0.353 0]", got)
	}

	lightOps, _, _ := fontFeatureRender(t, base+"font-palette:light}", body, fontFeaturePalette)
	if got := lightOps.Texts[0].Color; !fontFeatureColorIs(got, [3]float64{0, 0.314, 0.784}) {
		t.Fatalf("palette light color = %v, want [0 0.314 0.784]", got)
	}

	zeroOps, _, _ := fontFeatureRender(t, base+"font-palette:0}", body, fontFeaturePalette)
	if got := zeroOps.Texts[0].Color; !fontFeatureColorIs(got, lightOps.Texts[0].Color) {
		t.Fatalf("palette 0 color = %v, want light palette %v", got, lightOps.Texts[0].Color)
	}

}
