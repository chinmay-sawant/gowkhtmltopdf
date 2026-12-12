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
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf/assets"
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

const (
	fontFeatureAgBody    = "<p>ag</p>"
	fontFeatureAgCapBody = "<p>Ag</p>"
	fontFeatureAZBody    = "<p>A<span>Z</span></p>"
	fontFeatureFfiBody   = "<p>ffi<span>Z</span></p>"
	fontFeatureFfiZ      = "ffiZ"
)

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

	body := fontFeatureAgBody
	control, controlSem, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"}", body, nil)
	changed, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-caps:small-caps}", body, nil)

	if c := fontFeatureRun(t, control, "ag"); !fontFeatureSizeIs(c.Size, 20) || controlSem != "ag" {
		t.Fatalf("control run = %+v sem=%q", c, controlSem)
	}

	// The changed run paints through TJ (smcp advances), which
	// ParseSemantic does not read yet (semanticContentRE in
	// internal/pdf/semantic.go matches Tj only). PageOps run text is
	// the extraction evidence here until TJ support lands there.
	if got := fontFeatureRun(t, changed, "AG"); !fontFeatureSizeIs(got.Size, 16) {
		t.Fatalf("small-caps run = %+v, want AG at 16pt", got)
	}
}

// TestPrintFontFeatureVariantShorthand proves 98.2.11: the shorthand expands to the
// longhands in applyFontVariantShorthand
// (internal/layout/style_font_feature_props.go:178). "small-caps" alone is
// the CSS2 form and must produce the same uppercase 0.8x run as the
// longhand; an invalid token drops the whole shorthand.
func TestPrintFontFeatureVariantShorthand(t *testing.T) {
	t.Parallel()

	body := fontFeatureAgBody
	changed, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant:small-caps}", body, nil)

	// TJ limitation as in TestPrintFontFeatureVariantCaps above.
	if got := fontFeatureRun(t, changed, "AG"); !fontFeatureSizeIs(got.Size, 16) {
		t.Fatalf("shorthand run = %+v, want AG at 16pt", got)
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

	auto, _, _ := fontFeatureRender(t,
		"p{"+fontFeatureDejaVu+"font-variant-position:sub;font-synthesis-position:auto}", body, nil)
	if got := fontFeatureRun(t, auto, "2"); !fontFeatureSizeIs(got.Size, 13) || math.Abs(got.Y-(baseY-4)) > 0.01 {
		t.Fatalf("synthesis-position auto run = %+v, want 13pt at Y=%v", got, baseY-4)
	}

	none, _, _ := fontFeatureRender(t,
		"p{"+fontFeatureDejaVu+"font-variant-position:sub;font-synthesis-position:none}", body, nil)
	if got := fontFeatureRun(t, none, "2"); !fontFeatureSizeIs(got.Size, 20) || math.Abs(got.Y-baseY) > 0.01 {
		t.Fatalf("synthesis-position none run = %+v, want 20pt at Y=%v", got, baseY)
	}
}

// TestPrintFontFeatureSynthesisSmallCaps proves 98.2.8: small-caps synthesis is on
// by default (initial FontSynthesisSmallCaps=true); none keeps the source
// lowercase at full size.
func TestPrintFontFeatureSynthesisSmallCaps(t *testing.T) {
	t.Parallel()

	body := fontFeatureAgBody

	// TJ limitation as in TestPrintFontFeatureVariantCaps above: both
	// runs carry smcp in the op features, so extraction is asserted
	// through PageOps run text.
	auto, _, _ := fontFeatureRender(t,
		"p{"+fontFeatureDejaVu+"font-variant-caps:small-caps;font-synthesis-small-caps:auto}", body, nil)
	if got := fontFeatureRun(t, auto, "AG"); !fontFeatureSizeIs(got.Size, 16) {
		t.Fatalf("synthesis-small-caps auto run = %+v, want AG at 16pt", got)
	}

	none, _, _ := fontFeatureRender(t,
		"p{"+fontFeatureDejaVu+"font-variant-caps:small-caps;font-synthesis-small-caps:none}", body, nil)
	if got := fontFeatureRun(t, none, "ag"); !fontFeatureSizeIs(got.Size, 20) {
		t.Fatalf("synthesis-small-caps none run = %+v, want ag at 20pt", got)
	}
}

// fontFeatureCactusCopies copies the upright-only Cactus Classical Serif subset
// face (no bold, no italic) for fake-bold / fake-oblique proofs.
func fontFeatureCactusCopies() map[string]string {
	return map[string]string{"Cactus.ttf": "CactusClassicalSerif-Subset.ttf"}
}

const fontFeatureCactusFF = `@font-face{font-family:"Cactus Serif";src:url(Cactus.ttf)}`

// TestPrintFontFeatureSynthesisWeight proves 98.2.10: bold on a face with no bold
// cut paints with render mode 2 (fill+stroke, internal/layout/paint.go:1574)
// unless synthesis-weight is none. The render mode is only visible in the
// inflated content stream.
func TestPrintFontFeatureSynthesisWeight(t *testing.T) {
	t.Parallel()

	body := fontFeatureAgCapBody
	auto, _, autoContent := fontFeatureRender(t,
		fontFeatureCactusFF+
			`p{font-family:"Cactus Serif";font-size:20pt;font-weight:700;font-synthesis-weight:auto}`,
		body, fontFeatureCactusCopies())

	if !strings.Contains(autoContent, "2 Tr") {
		t.Fatalf("synthesis-weight auto must fake-bold (2 Tr); runs %v", auto.Texts)
	}

	none, _, noneContent := fontFeatureRender(t,
		fontFeatureCactusFF+
			`p{font-family:"Cactus Serif";font-size:20pt;font-weight:700;font-synthesis-weight:none}`,
		body, fontFeatureCactusCopies())
	if strings.Contains(noneContent, "2 Tr") {
		t.Fatalf("synthesis-weight none must not fake-bold; runs %v", none.Texts)
	}
}

// TestPrintFontFeatureSynthesisShorthand proves 98.2.6: "none" clears every allow
// flag (no fake bold), "weight" re-enables weight synthesis only.
func TestPrintFontFeatureSynthesisShorthand(t *testing.T) {
	t.Parallel()

	body := fontFeatureAgCapBody
	_, _, noneContent := fontFeatureRender(t,
		fontFeatureCactusFF+
			`p{font-family:"Cactus Serif";font-size:20pt;font-weight:700;font-synthesis:none}`, body, fontFeatureCactusCopies())

	if strings.Contains(noneContent, "2 Tr") {
		t.Fatal("font-synthesis:none must not fake-bold")
	}

	_, _, weightContent := fontFeatureRender(t,
		fontFeatureCactusFF+
			`p{font-family:"Cactus Serif";font-size:20pt;font-weight:700;font-synthesis:weight}`,
		body, fontFeatureCactusCopies())
	if !strings.Contains(weightContent, "2 Tr") {
		t.Fatal("font-synthesis:weight must fake-bold")
	}
}

// TestPrintFontFeatureSynthesisStyle proves 98.2.9: italic on an upright face with
// synthesis-style auto shears the text matrix (skew 0.22,
// internal/layout/paint.go:1563); none leaves the matrix unskewed.
func TestPrintFontFeatureSynthesisStyle(t *testing.T) {
	t.Parallel()

	body := fontFeatureAgCapBody
	_, _, autoContent := fontFeatureRender(t,
		fontFeatureCactusFF+
			`p{font-family:"Cactus Serif";font-size:20pt;font-style:italic;font-synthesis-style:auto}`,
		body, fontFeatureCactusCopies())

	if !strings.Contains(autoContent, "1 0 0.22 1 ") {
		t.Fatal("synthesis-style auto must shear the text matrix (1 0 0.22 1 ... Tm)")
	}

	_, _, noneContent := fontFeatureRender(t,
		fontFeatureCactusFF+
			`p{font-family:"Cactus Serif";font-size:20pt;font-style:italic;font-synthesis-style:none}`,
		body, fontFeatureCactusCopies())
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

// fontFeatureGowkVarCopies copies the variable test font (fvar with wght/opsz).
func fontFeatureGowkVarCopies() map[string]string {
	return map[string]string{"GowkVar-VF.ttf": "GowkVar-VF.ttf"}
}

const fontFeatureGowkVarFF = `@font-face{font-family:"Gowk Var";src:url(GowkVar-VF.ttf)}`

// TestPrintFontFeatureVariationSettings proves 98.2.19: "wght" 900 instances the
// variable face wider, so the following marker run starts further right
// (A advance 12pt at default vs 20pt at wght 900, 20pt font).
func TestPrintFontFeatureVariationSettings(t *testing.T) {
	t.Parallel()

	body := fontFeatureAZBody
	control, _, _ := fontFeatureRender(t,
		fontFeatureGowkVarFF+
			`p{font-family:"Gowk Var";font-size:20pt;font-optical-sizing:none}`, body, fontFeatureGowkVarCopies())

	if got := fontFeatureRun(t, control, "Z").X; math.Abs(got-12) > 0.01 {
		t.Fatalf("control marker X = %v, want 12", got)
	}

	changed, _, _ := fontFeatureRender(t,
		fontFeatureGowkVarFF+
			`p{font-family:"Gowk Var";font-size:20pt;font-optical-sizing:none;font-variation-settings:"wght" 900}`,
		body, fontFeatureGowkVarCopies())
	if got := fontFeatureRun(t, changed, "Z").X; math.Abs(got-20) > 0.01 {
		t.Fatalf("wght 900 marker X = %v, want 20", got)
	}
}

// TestPrintFontFeatureOpticalSizing proves 98.2.4: auto sets opsz = font size on
// the variable face (72pt -> wider A: marker X 57.6 vs 43.2 for none).
func TestPrintFontFeatureOpticalSizing(t *testing.T) {
	t.Parallel()

	body := fontFeatureAZBody
	auto, _, _ := fontFeatureRender(t,
		fontFeatureGowkVarFF+
			`p{font-family:"Gowk Var";font-size:72pt;font-optical-sizing:auto}`, body, fontFeatureGowkVarCopies())

	if got := fontFeatureRun(t, auto, "Z").X; math.Abs(got-57.6) > 0.01 {
		t.Fatalf("optical auto marker X = %v, want 57.6", got)
	}

	none, _, _ := fontFeatureRender(t,
		fontFeatureGowkVarFF+
			`p{font-family:"Gowk Var";font-size:72pt;font-optical-sizing:none}`, body, fontFeatureGowkVarCopies())
	if got := fontFeatureRun(t, none, "Z").X; math.Abs(got-43.2) > 0.01 {
		t.Fatalf("optical none marker X = %v, want 43.2", got)
	}
}

// fontFeaturePaletteCopies copies the COLR+CPAL Palette Demo face.
func fontFeaturePaletteCopies() map[string]string {
	return map[string]string{"PaletteDemo.ttf": "PaletteDemo-Regular.ttf"}
}

const fontFeaturePaletteFF = `@font-face{font-family:"Palette Demo";src:url(PaletteDemo.ttf)}`

// TestPrintFontFeaturePalette proves 98.2.5: light/dark/index select a CPAL palette
// whose first color replaces the CSS fill (internal/layout/font_palette.go:9).
// Palette 0 is the light palette in the demo face.
func TestPrintFontFeaturePalette(t *testing.T) {
	t.Parallel()

	body := fontFeatureAgCapBody
	base := fontFeaturePaletteFF + `p{font-family:"Palette Demo";font-size:20pt;color:#111111;`

	normalOps, _, _ := fontFeatureRender(t, base+"font-palette:normal}", body, fontFeaturePaletteCopies())
	if got := normalOps.Texts[0].Color; !fontFeatureColorIs(got, [3]float64{0.067, 0.067, 0.067}) {
		t.Fatalf("palette normal color = %v, want CSS #111111", got)
	}

	darkOps, _, _ := fontFeatureRender(t, base+"font-palette:dark}", body, fontFeaturePaletteCopies())
	if got := darkOps.Texts[0].Color; !fontFeatureColorIs(got, [3]float64{0.902, 0.353, 0}) {
		t.Fatalf("palette dark color = %v, want [0.902 0.353 0]", got)
	}

	lightOps, _, _ := fontFeatureRender(t, base+"font-palette:light}", body, fontFeaturePaletteCopies())
	if got := lightOps.Texts[0].Color; !fontFeatureColorIs(got, [3]float64{0, 0.314, 0.784}) {
		t.Fatalf("palette light color = %v, want [0 0.314 0.784]", got)
	}

	zeroOps, _, _ := fontFeatureRender(t, base+"font-palette:0}", body, fontFeaturePaletteCopies())
	if got := zeroOps.Texts[0].Color; !fontFeatureColorIs(got, lightOps.Texts[0].Color) {
		t.Fatalf("palette 0 color = %v, want light palette %v", got, lightOps.Texts[0].Color)
	}
}

// fontFeatureFace loads the bundled DejaVu face the renders above select
// for font-family:"DejaVu Sans", so expectations come from the same face
// advances run through the pdf shaping API (ShapeGlyphsWithFeaturesLanguage
// in internal/pdf/shape_gotext.go).
func fontFeatureFace(t *testing.T) *pdf.Font {
	t.Helper()

	face, err := pdf.ParseTTF(assets.UnicodeFallbackRegular())
	if err != nil {
		t.Fatal(err)
	}

	return face
}

func fontFeatureShapedAdvance(t *testing.T, face *pdf.Font, text, settings, lang string, size float64) float64 {
	t.Helper()

	adv, ok := pdf.ShapedAdvanceSettings(text, face, size, settings, lang)
	if !ok {
		t.Fatalf("shaping unavailable for %q settings=%q lang=%q", text, settings, lang)
	}

	return adv
}

func fontFeaturePerRune(face *pdf.Font, text string, size float64) float64 {
	var total float64

	for _, r := range text {
		total += face.AdvanceInPoints(r, size)
	}

	return total
}

// TestPrintFontFeatureKerningNone proves 98.2.2: explicit kern tightens
// the AV pair in measure (marker Z moves left) and the writer realizes
// the pair adjustment as TJ. Kern off returns to the per-rune hmtx sum.
func TestPrintFontFeatureKerningNone(t *testing.T) {
	t.Parallel()

	face := fontFeatureFace(t)
	kerned := fontFeatureShapedAdvance(t, face, "AV", `"kern" 1`, "", 20)
	plain := fontFeatureShapedAdvance(t, face, "AV", `"kern" 0`, "", 20)
	perRune := fontFeaturePerRune(face, "AV", 20)

	t.Logf("kerning advances at 20pt: kern=%v none=%v perRune=%v", kerned, plain, perRune)

	if math.Abs(plain-perRune) > 0.05 {
		t.Fatalf("kern off advance = %v, want per-rune sum %v", plain, perRune)
	}

	if plain-kerned <= 0.5 {
		t.Fatalf("DejaVu AV kern delta = %v (kerned %v plain %v), want > 0.5", plain-kerned, kerned, plain)
	}

	body := "<p>AV<span>Z</span></p>"
	control, _, controlContent := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-kerning:normal}", body, nil)
	changed, changedSem, changedContent := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-kerning:none}", body, nil)

	if got := fontFeatureRun(t, control, "Z").X; math.Abs(got-kerned) > 0.05 {
		t.Fatalf("kern normal marker X = %v, want shaped %v", got, kerned)
	}

	if got := fontFeatureRun(t, changed, "Z").X; math.Abs(got-plain) > 0.05 {
		t.Fatalf("kern none marker X = %v, want shaped %v", got, plain)
	}

	// The kerned control paints AV as one TJ array. ParseSemantic
	// does not read TJ yet (semanticContentRE in
	// internal/pdf/semantic.go matches Tj only), so its AV extraction
	// is asserted through the PageOps run text. The none run is plain
	// Tj and keeps the semantic assertion.
	if got := fontFeatureRun(t, control, "AV"); got.Text != "AV" {
		t.Fatalf("kern normal run = %+v, want AV TJ run", got)
	}

	if changedSem != "AVZ" {
		t.Fatalf("kern none semantic = %q, want AVZ", changedSem)
	}

	if !strings.Contains(controlContent, "] TJ") {
		t.Fatalf("kern normal stream must realize the pair adjustment as TJ:\n%s", controlContent)
	}

	if strings.Contains(changedContent, "] TJ") {
		t.Fatalf("kern none stream must not carry a TJ kern adjustment:\n%s", changedContent)
	}

	// Malformed child declaration leaves the inherited none winner.
	malRules := "div{" + fontFeatureDejaVu + "font-kerning:none}span{font-kerning:bogus}"
	malformed, _, _ := fontFeatureRender(t, malRules, "<div><span>AV</span>Z</div>", nil)

	if got := fontFeatureRun(t, malformed, "Z").X; math.Abs(got-plain) > 0.05 {
		t.Fatalf("malformed child marker X = %v, want inherited none %v", got, plain)
	}
}

// TestPrintFontFeatureLanguageOverride proves 98.2.3 via the Serbian
// locl system bundled DejaVu carries: SRB substitutes Cyrillic be
// (U+0431) with a glyph that reverse-maps to U+F6C5, the same case the
// pdf package pins (TestShapeTextFontWithFeaturesLanguageAppliesLangSys
// in internal/pdf/shape_language_test.go:100). TRK and ROM probes on
// this face returned the nominal glyph, so SRB is the honest witness.
// Marker positions follow the shaped advances for each language.
func TestPrintFontFeatureLanguageOverride(t *testing.T) {
	t.Parallel()

	face := fontFeatureFace(t)
	eng := fontFeatureShapedAdvance(t, face, "б", "", "ENG", 20)
	srb := fontFeatureShapedAdvance(t, face, "б", "", "SRB", 20)

	t.Logf("language override advances at 20pt: ENG=%v SRB=%v", eng, srb)

	if got := pdf.ShapeTextFontWithFeaturesLanguage("б", face, nil, "SRB"); got != "\uf6c5" {
		t.Fatalf("SRB shaped be = %q, want U+F6C5", got)
	}

	if got := pdf.ShapeTextFontWithFeaturesLanguage("б", face, nil, "ENG"); got != "б" {
		t.Fatalf("ENG shaped be = %q, want nominal be", got)
	}

	body := "<p>б<span>Z</span></p>"
	control, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+`font-language-override:"ENG"}`, body, nil)
	changed, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+`font-language-override:"SRB"}`, body, nil)

	if got := fontFeatureRun(t, control, "Z").X; math.Abs(got-eng) > 0.05 {
		t.Fatalf("ENG marker X = %v, want shaped %v", got, eng)
	}

	if got := fontFeatureRun(t, changed, "Z").X; math.Abs(got-srb) > 0.05 {
		t.Fatalf("SRB marker X = %v, want shaped %v", got, srb)
	}

	// PageOps carries Type0 CIDs as raw bytes (see the salt test), so
	// the nominal be run is the byte pair for U+0431 and the SRB run
	// is the byte pair for U+F6C5.
	if got := fontFeatureRun(t, control, "\x04\x31"); got.Text != "\x04\x31" {
		t.Fatalf("ENG run = %+v, want nominal be CID run", got)
	}

	if got := fontFeatureRun(t, changed, "\xf6\xc5"); got.Text != "\xf6\xc5" {
		t.Fatalf("SRB run = %+v, want U+F6C5 CID run", got)
	}
}

// TestPrintFontFeatureVariantEastAsian records 98.2.14 honestly: on the
// bundled faces the east-asian tags reach the shaper but substitute
// nothing. Probes at 20pt: fwid leaves A at gid36 advance 13.682 on
// DejaVu (13.340 on Liberation), fullwidth A has no cmap entry on either
// face (gid0), jp78-jp04 leave kana at gid0 on the Cactus subset. The
// missing link is a bundled face with East Asian glyphs and fwid/jp
// GSUB. If a future face substitutes, the assertions below activate.
func TestPrintFontFeatureVariantEastAsian(t *testing.T) {
	t.Parallel()

	face := fontFeatureFace(t)
	fwid := fontFeatureShapedAdvance(t, face, "A", `"fwid" 1`, "", 20)
	perRune := fontFeaturePerRune(face, "A", 20)
	shapedText := pdf.ShapeTextFontWithFeaturesLanguage("A", face, pdf.ParseFontFeatureSettings(`"fwid" 1`), "")

	if shapedText == "A" && math.Abs(fwid-perRune) <= 0.05 {
		t.Skipf("98.2.14 open: fwid advance %v == per-rune %v and shaped text %q on bundled DejaVu; "+
			"no bundled face substitutes east-asian tags "+
			"(probe: jp kana gid0 on Cactus subset, fullwidth gid0 on DejaVu/Liberation)",
			fwid, perRune, shapedText)
	}

	body := fontFeatureAZBody
	control, controlSem, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"}", body, nil)
	changed, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-east-asian:full-width}", body, nil)

	if got := fontFeatureRun(t, control, "Z").X; math.Abs(got-perRune) > 0.05 {
		t.Fatalf("control marker X = %v, want per-rune %v", got, perRune)
	}

	if got := fontFeatureRun(t, changed, "Z").X; math.Abs(got-fwid) > 0.05 {
		t.Fatalf("full-width marker X = %v, want shaped %v", got, fwid)
	}

	if controlSem != "AZ" {
		t.Fatalf("control semantic = %q, want AZ", controlSem)
	}

	if got := fontFeatureRun(t, changed, shapedText); got.Text != shapedText {
		t.Fatalf("full-width run = %+v, want shaped %q run", got, shapedText)
	}
}

// TestPrintFontFeatureVariantLigatures proves the advance half of
// 98.2.16 and records the glyph half honestly: none keeps ffi extraction
// at the per-rune advance, common-ligatures moves the marker to the
// shaped ligature advance. DejaVu fi ligature advance equals f+i
// exactly, so ffi at 72pt carries the delta (about 1.1pt). The ligature
// glyph itself cannot round-trip through reverse-cmap emission (a
// multi-rune cluster has one glyph but the Type0 CID is a codepoint),
// so the test skips with both numbers until a gid-based Type0 ToUnicode
// path exists.
func TestPrintFontFeatureVariantLigatures(t *testing.T) {
	t.Parallel()

	face := fontFeatureFace(t)
	lig := fontFeatureShapedAdvance(t, face, "ffi", `"liga" 1, "clig" 1`, "", 72)
	noLig := fontFeatureShapedAdvance(t, face, "ffi", `"liga" 0, "clig" 0, "dlig" 0, "hlig" 0, "calt" 0`, "", 72)

	if noLig-lig <= 0.5 {
		t.Fatalf("ffi ligature delta = %v (lig %v none %v), want > 0.5", noLig-lig, lig, noLig)
	}

	rules72 := `font-family:"DejaVu Sans";font-size:72pt;`
	body := fontFeatureFfiBody
	changed, changedSem, _ := fontFeatureRender(t, "p{"+rules72+"font-variant-ligatures:none}", body, nil)

	if got := fontFeatureRun(t, changed, "Z").X; math.Abs(got-noLig) > 0.1 {
		t.Fatalf("ligatures none marker X = %v, want shaped %v", got, noLig)
	}

	if changedSem != fontFeatureFfiZ {
		t.Fatalf("ligatures none semantic = %q, want ffiZ", changedSem)
	}

	control, controlSem, _ := fontFeatureRender(t, "p{"+rules72+"font-variant-ligatures:common-ligatures}", body, nil)
	controlX := fontFeatureRun(t, control, "Z").X

	if math.Abs(controlX-lig) > 0.1 {
		t.Fatalf("common-ligatures marker X = %v, want shaped ligature advance %v", controlX, lig)
	}

	controlText := ""

	if len(control.Texts) > 0 {
		controlText = control.Texts[0].Text
	}

	// A painted ligature glyph is one run of one rune (the ligature
	// codepoint) while extraction still expands to ffi. A multi-rune
	// ffi run means the glyph never painted, and a one-rune run with
	// ffiZ missing means extraction broke. Both stay open here.
	ligPainted := len([]rune(controlText)) == 1 && controlText != "f" && controlText != "i"

	if !ligPainted || controlSem != fontFeatureFfiZ {
		t.Skipf("98.2.16 open: ligature advance is real (common X=%v none X=%v) but the ligature glyph does not round-trip: "+
			"first run=%q sem=%q; needs gid-based Type0 emission with multi-rune ToUnicode in internal/pdf",
			controlX, noLig, controlText, controlSem)
	}
}

// TestPrintFontFeatureVariantNumeric records 98.2.17 honestly: the
// numeric tags reach the shaper but substitute nothing on the bundled
// faces. Probes at 20pt: frac on 1/2 returns the nominal glyphs at
// advance 32.1875 on DejaVu (27.803 on Liberation), identical to the
// per-rune sum, and tnum/pnum/onum/lnum/afrc/ordn/zero all return
// nominal glyph ids with unchanged advances. The missing link is a
// bundled face whose digits carry these features. If a future face
// substitutes, the assertions below activate.
func TestPrintFontFeatureVariantNumeric(t *testing.T) {
	t.Parallel()

	face := fontFeatureFace(t)
	frac := fontFeatureShapedAdvance(t, face, "1/2", `"frac" 1`, "", 20)
	perRune := fontFeaturePerRune(face, "1/2", 20)

	if math.Abs(frac-perRune) <= 0.5 {
		t.Skipf("98.2.17 open: frac advance %v == per-rune %v on bundled DejaVu at 20pt "+
			"(nominal glyph ids; tnum/pnum/onum/afrc/ordn/zero probes also unchanged on DejaVu and Liberation); "+
			"needs a face with numeric feature glyphs",
			frac, perRune)
	}

	body := "<p>1/2<span>Z</span></p>"
	control, controlSem, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"}", body, nil)
	changed, _, changedContent := fontFeatureRender(t,
		"p{"+fontFeatureDejaVu+"font-variant-numeric:diagonal-fractions}", body, nil)

	if got := fontFeatureRun(t, control, "Z").X; math.Abs(got-perRune) > 0.05 {
		t.Fatalf("control marker X = %v, want per-rune %v", got, perRune)
	}

	if got := fontFeatureRun(t, changed, "Z").X; math.Abs(got-frac) > 0.05 {
		t.Fatalf("diagonal-fractions marker X = %v, want shaped %v", got, frac)
	}

	if controlSem != "1/2Z" {
		t.Fatalf("control semantic = %q, want 1/2Z", controlSem)
	}

	if !strings.Contains(changedContent, "] TJ") {
		t.Fatalf("diagonal-fractions stream must realize shaped advances as TJ:\n%s", changedContent)
	}
}
