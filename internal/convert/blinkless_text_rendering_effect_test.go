package convert

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 98.7.17 text-rendering shaping effect (past upstream storage).
//
// Upstream Blinkless stores the keyword and bakes it into serialized
// SVG text only (internal/layout/text_rendering.go:5-22 mirrors
// upstream svgBakeTextRendering), and pins byte-identical raster for
// the non-auto values (upstream internal/svg/
// text_outline_test.go:188-224), so upstream proves no shaping effect
// either way. The local model implemented in
// internal/layout/text_rendering_apply.go follows the tradeoff reading
// in SVG 2 section 13.10.2 as made concrete by Gecko and WebKit
// behavior recorded on MDN: optimizeLegibility enables kerning and
// common ligatures, optimizeSpeed disables kerning and ligatures.
// Precedence (Fonts 4 sections 6.3, 6.4, and 7.2): explicit
// font-kerning and font-variant-ligatures values win over
// text-rendering, text-rendering fills the auto and normal discretion
// space, and font-feature-settings wins over both because the builder
// applies it last. auto and geometricPrecision force nothing and stay
// equal to the no-declaration control; letter-spacing is untouched
// under every value. Marker spans (<span>Z</span>) turn shaped
// advances into absolute PDF x positions, tolerance 0.1pt as in
// blinkless_font_variant_pdf_test.go. All runs are neutral
// (font-kerning auto, font-variant-ligatures normal) unless a case
// says otherwise, on DejaVu Sans at 72pt.

const (
	textRenderingLegibilitySettings = `"kern" 1, "liga" 1, "clig" 1`
	textRenderingSpeedSettings      = `"kern" 0, "liga" 0, "clig" 0, "calt" 0`
)

// TestPrintTextRenderingLegibilityAndSpeedAdvance proves the two
// forcing values on neutral runs: the VA kern pair tightens under
// optimizeLegibility and stays per-rune under optimizeSpeed, and the
// ffi ligature (inside the word office) paints as the ligature glyph
// under optimizeLegibility and as split letters under optimizeSpeed.
// Batch 6 numbers for ffi at 72pt on DejaVu: ligature on 69.609pt,
// off 70.699pt (blinkless_font_variant_pdf_test.go:40-63).
func TestPrintTextRenderingLegibilityAndSpeedAdvance(t *testing.T) {
	t.Parallel()

	face := fontFeatureFace(t)

	kernOn := fontFeatureShapedAdvance(t, face, "VA", textRenderingLegibilitySettings, "", 72)
	kernOff := fontFeatureShapedAdvance(t, face, "VA", textRenderingSpeedSettings, "", 72)
	perRuneVA := fontFeaturePerRune(face, "VA", 72)

	ligFFI := fontFeatureShapedAdvance(t, face, fontVariantFFIText, textRenderingLegibilitySettings, "", 72)
	noLigFFI := fontFeatureShapedAdvance(t, face, fontVariantFFIText, textRenderingSpeedSettings, "", 72)

	ligOffice := fontFeatureShapedAdvance(t, face, "office", textRenderingLegibilitySettings, "", 72)
	noLigOffice := fontFeatureShapedAdvance(t, face, "office", textRenderingSpeedSettings, "", 72)

	t.Logf("advances at 72pt: VA kernOn=%v kernOff=%v perRune=%v; ffi lig=%v noLig=%v; office lig=%v noLig=%v",
		kernOn, kernOff, perRuneVA, ligFFI, noLigFFI, ligOffice, noLigOffice)

	if kernOff-kernOn <= 0.5 {
		t.Fatalf("VA kern delta = %v (on %v off %v), want > 0.5", kernOff-kernOn, kernOn, kernOff)
	}

	if noLigFFI-ligFFI <= 0.5 {
		t.Fatalf("ffi ligature delta = %v (lig %v none %v), want > 0.5", noLigFFI-ligFFI, ligFFI, noLigFFI)
	}

	if noLigOffice-ligOffice <= 0.5 {
		t.Fatalf("office ligature delta = %v (lig %v none %v), want > 0.5", noLigOffice-ligOffice, ligOffice, noLigOffice)
	}

	if math.Abs(kernOff-perRuneVA) > 0.1 {
		t.Fatalf("VA kern off = %v, want per-rune sum %v", kernOff, perRuneVA)
	}

	cases := []textRenderingAdvanceCase{
		{"legibility VA", "text-rendering:optimizeLegibility", "VA", kernOn},
		{"speed VA", "text-rendering:optimizeSpeed", "VA", kernOff},
		{"legibility ffi", "text-rendering:optimizeLegibility", fontVariantFFIText, ligFFI},
		{"speed ffi", "text-rendering:optimizeSpeed", fontVariantFFIText, noLigFFI},
		{"legibility office", "text-rendering:optimizeLegibility", "office", ligOffice},
		{"speed office", "text-rendering:optimizeSpeed", "office", noLigOffice},
	}

	textRenderingCheckAdvanceCases(t, cases)
}

// textRenderingAdvanceCase is one advance-check row.
type textRenderingAdvanceCase struct {
	name string
	decl string
	text string
	want float64
}

// textRenderingCheckAdvanceCases pins marker advances and the
// ffi glyph-form checks per case.
// textRenderingCheckAdvanceLegibilityFFI pins the legibility
// ffi glyph form checks for one case.
func textRenderingCheckAdvanceLegibilityFFI(t *testing.T, ops *pdf.PageOps, sem, content string) {
	t.Helper()

	if got := ops.Texts[0].Text; got != "\xfb\x03" {
		t.Errorf("legibility ffi first run = %q, want FB03 Type0 bytes", got)
	}

	if !strings.Contains(content, "<FB03>") {
		t.Errorf("legibility ffi stream must paint <FB03>:\n%s", content)
	}

	if sem != "\xfb\x03Z" {
		t.Errorf("legibility ffi semantic = %q, want FB03 codepoint + Z (extraction wall, as in batch 6)", sem)
	}
}

// textRenderingCheckAdvanceSpeedFFI pins the speed ffi
// plain-text checks for one case.
func textRenderingCheckAdvanceSpeedFFI(t *testing.T, ops *pdf.PageOps, sem, content string) {
	t.Helper()

	if got := fontFeatureRun(t, ops, fontVariantFFIText); got.Text != fontVariantFFIText {
		t.Errorf("speed ffi run = %+v, want ffi", got)
	}

	if sem != "ffiZ" {
		t.Errorf("speed ffi semantic = %q, want ffiZ", sem)
	}

	if !strings.Contains(content, "(ffi) Tj") {
		t.Errorf("speed ffi stream must paint (ffi) Tj:\n%s", content)
	}
}

func textRenderingCheckAdvanceCases(t *testing.T, cases []textRenderingAdvanceCase) {
	t.Helper()

	for _, tc := range cases {
		ops, sem, content := fontFeatureRender(t, "p{"+fontVariant72+tc.decl+"}", "<p>"+tc.text+"<span>Z</span></p>", nil)
		if got := fontFeatureRun(t, ops, "Z").X; math.Abs(got-tc.want) > 0.1 {
			t.Errorf("%s marker X = %v, want shaped advance %v", tc.name, got, tc.want)
		}

		if tc.text == fontVariantFFIText && strings.HasPrefix(tc.decl, "text-rendering:optimizeLegibility") {
			textRenderingCheckAdvanceLegibilityFFI(t, ops, sem, content)
		}

		if tc.text == fontVariantFFIText && strings.HasPrefix(tc.decl, "text-rendering:optimizeSpeed") {
			textRenderingCheckAdvanceSpeedFFI(t, ops, sem, content)
		}
	}
}

// TestPrintTextRenderingAutoGeometricControl proves the two
// non-forcing values: auto, geometricPrecision, and no declaration at
// all place the marker at the same per-rune advance on neutral runs.
func TestPrintTextRenderingAutoGeometricControl(t *testing.T) {
	t.Parallel()

	face := fontFeatureFace(t)
	perRuneFFI := fontFeaturePerRune(face, fontVariantFFIText, 72)
	perRuneVA := fontFeaturePerRune(face, "VA", 72)

	for _, tc := range []struct {
		name string
		decl string
		text string
		want float64
	}{
		{"control ffi", "", fontVariantFFIText, perRuneFFI},
		{"auto ffi", "text-rendering:auto", fontVariantFFIText, perRuneFFI},
		{"geometric ffi", "text-rendering:geometricPrecision", fontVariantFFIText, perRuneFFI},
		{"control VA", "", "VA", perRuneVA},
		{"auto VA", "text-rendering:auto", "VA", perRuneVA},
		{"geometric VA", "text-rendering:geometricPrecision", "VA", perRuneVA},
	} {
		ops, _, _ := fontFeatureRender(t, "p{"+fontVariant72+tc.decl+"}", "<p>"+tc.text+"<span>Z</span></p>", nil)
		if got := fontFeatureRun(t, ops, "Z").X; math.Abs(got-tc.want) > 0.1 {
			t.Errorf("%s marker X = %v, want per-rune advance %v", tc.name, got, tc.want)
		}
	}
}

// TestPrintTextRenderingPrecedence proves the chosen order: explicit
// font-kerning and font-variant-ligatures win over text-rendering in
// both directions, font-feature-settings wins over text-rendering,
// optimizeSpeed still disables ligatures when an unrelated
// font-feature-settings value opens the shaping path, inheritance
// carries the value until a child overrides it, and a malformed
// declaration keeps the earlier valid winner (cascade gate in
// validTextRenderingCascadeValue, text_rendering.go:77-85).
// textRenderingPrecedenceCase is one precedence row.
type textRenderingPrecedenceCase struct {
	name  string
	rules string
	body  string
	want  float64
}

// textRenderingPrecedenceCases returns the precedence table.
func textRenderingPrecedenceCases(kernOn, kernOff, ligFFI, noLigFFI float64, vaBody,
	ffiBody string) []textRenderingPrecedenceCase {
	return []textRenderingPrecedenceCase{
		{
			"explicit kern none beats legibility",
			"p{" + fontVariant72 + "font-kerning:none;text-rendering:optimizeLegibility}",
			vaBody, kernOff,
		},
		{
			"explicit kern normal beats speed",
			"p{" + fontVariant72 + "font-kerning:normal;text-rendering:optimizeSpeed}",
			vaBody, kernOn,
		},
		{
			"explicit ligatures none beats legibility",
			"p{" + fontVariant72 + "font-variant-ligatures:none;text-rendering:optimizeLegibility}",
			ffiBody, noLigFFI,
		},
		{
			"explicit common-ligatures beats speed",
			"p{" + fontVariant72 + "font-variant-ligatures:common-ligatures;text-rendering:optimizeSpeed}",
			ffiBody, ligFFI,
		},
		{
			"font-feature-settings kern 0 beats legibility",
			"p{" + fontVariant72 + `font-feature-settings:"kern" 0` + ";text-rendering:optimizeLegibility}",
			vaBody, kernOff,
		},
		{
			"speed disables ligatures beside a salt feature",
			"p{" + fontVariant72 + `font-feature-settings:"salt" 1` + ";text-rendering:optimizeSpeed}",
			ffiBody, noLigFFI,
		},
		{
			"malformed later value keeps legibility",
			"p{" + fontVariant72 + "text-rendering:optimizeLegibility;text-rendering:bogus}",
			ffiBody, ligFFI,
		}}
}

func TestPrintTextRenderingPrecedence(t *testing.T) {
	t.Parallel()

	face := fontFeatureFace(t)

	kernOn := fontFeatureShapedAdvance(t, face, "VA", textRenderingLegibilitySettings, "", 72)
	kernOff := fontFeatureShapedAdvance(t, face, "VA", textRenderingSpeedSettings, "", 72)
	ligFFI := fontFeatureShapedAdvance(t, face, fontVariantFFIText, textRenderingLegibilitySettings, "", 72)
	noLigFFI := fontFeatureShapedAdvance(t, face, fontVariantFFIText, textRenderingSpeedSettings, "", 72)

	vaBody := "<p>VA<span>Z</span></p>"
	ffiBody := "<p>ffi<span>Z</span></p>"

	cases := textRenderingPrecedenceCases(kernOn, kernOff, ligFFI, noLigFFI, vaBody, ffiBody)

	for _, tc := range cases {
		ops, _, content := fontFeatureRender(t, tc.rules, tc.body, nil)
		if got := fontFeatureRun(t, ops, "Z").X; math.Abs(got-tc.want) > 0.1 {
			t.Errorf("%s marker X = %v, want shaped advance %v", tc.name, got, tc.want)
		}

		if tc.name == "speed disables ligatures beside a salt feature" && strings.Contains(content, "<FB03>") {
			t.Errorf("%s must not paint the ffi ligature glyph:\n%s", tc.name, content)
		}
	}

	textRenderingCheckPrecedenceInherit(t, ligFFI, noLigFFI)
}

// textRenderingCheckPrecedenceInherit pins inherited, overridden
// and malformed child text-rendering values.
func textRenderingCheckPrecedenceInherit(t *testing.T, ligFFI, noLigFFI float64) {
	t.Helper()

	// Inheritance: the child span inherits the parent value, a valid
	// child override replaces it, and a malformed child declaration
	// keeps the inherited winner.
	inheritRules := "div{" + fontVariant72 + "text-rendering:optimizeLegibility}"
	inheritOps, _, _ := fontFeatureRender(t, inheritRules, "<div><span>ffi</span>Z</div>", nil)

	if got := fontFeatureRun(t, inheritOps, "Z").X; math.Abs(got-ligFFI) > 0.1 {
		t.Errorf("inherited legibility marker X = %v, want ligature %v", got, ligFFI)
	}

	overrideRules := inheritRules + "span{text-rendering:optimizeSpeed}"
	overrideOps, _, _ := fontFeatureRender(t, overrideRules, "<div><span>ffi</span>Z</div>", nil)

	if got := fontFeatureRun(t, overrideOps, "Z").X; math.Abs(got-noLigFFI) > 0.1 {
		t.Errorf("child speed override marker X = %v, want no-ligature %v", got, noLigFFI)
	}

	malRules := inheritRules + "span{text-rendering:bogus}"
	malOps, _, _ := fontFeatureRender(t, malRules, "<div><span>ffi</span>Z</div>", nil)

	if got := fontFeatureRun(t, malOps, "Z").X; math.Abs(got-ligFFI) > 0.1 {
		t.Errorf("malformed child marker X = %v, want inherited legibility %v", got, ligFFI)
	}
}
