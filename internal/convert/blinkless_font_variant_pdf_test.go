package convert

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const fontVariantFFIText = "ffi"

// Phase 98.2.14/16/17 PDF proofs. Each test renders a control differing by
// one declaration from the changed document and compares PageOps run
// positions (internal/pdf/page_ops.go) and inflated content streams.
// Marker spans (<span>Z</span> after the tested run) turn shaped advances
// into absolute PDF x positions, so a dropped advance in measure or in
// the writer shows up as a wrong marker X.
//
// Face limits on bundled faces, probed through pdf.ShapeGlyphsWithFeaturesLanguage
// at 20pt on DejaVu, Liberation Sans/Serif/Mono, Cactus and the Noto KR
// subset: no face substitutes tnum/pnum/onum/lnum/zero/ordn/frac/afrc or
// jp78/jp83/jp90/jp04/smpl/trad/fwid/pwid/ruby glyphs, and every bundled
// digits row is already equal width (DejaVu 1303/2048em per digit). The
// numeric and east-asian tests therefore pin positions to the shaped
// advances computed with the property tags on the same face, plus
// malformed/inherited behavior. They do not claim a control delta that
// these faces cannot produce. Ligatures do substitute on DejaVu, so that
// test carries a real control delta.

const fontVariant72 = `font-family:"DejaVu Sans";font-size:72pt;`

// TestPrintFontVariantLigaturesAdvance proves 98.2.16: at 72pt the ffi
// ligature advance (common-ligatures) and the split advance (none) both
// place the marker, with a delta above 0.5pt. The ligature glyph itself
// paints through the reverse cmap at U+FB03 (<FB03> in the stream, gid
// 5044 on DejaVu); extraction returns the FB03 codepoint instead of ffi,
// which is the remaining glyph wall (no multi-rune ToUnicode expansion
// in internal/pdf). The none run paints f,f,i with a TJ kern adjustment.
func TestPrintFontVariantLigaturesAdvance(t *testing.T) {
	t.Parallel()

	face := fontFeatureFace(t)
	lig := fontFeatureShapedAdvance(t, face, fontVariantFFIText, `"liga" 1, "clig" 1`, "", 72)
	noLig := fontFeatureShapedAdvance(t, face, fontVariantFFIText, `"liga" 0, "clig" 0, "dlig" 0, "hlig" 0, "calt" 0`,
		"", 72)

	t.Logf("ligature advances at 72pt: common=%v none=%v delta=%v", lig, noLig, noLig-lig)

	if noLig-lig <= 0.5 {
		t.Fatalf("ffi advance delta = %v (lig %v none %v), want > 0.5", noLig-lig, lig, noLig)
	}

	body := "<p>ffi<span>Z</span></p>"
	control, controlSem, controlContent := fontFeatureRender(t, "p{"+fontVariant72+"font-variant-ligatures:common-liga"+
		"tures}", body, nil)

	changed, changedSem, changedContent := fontFeatureRender(t, "p{"+fontVariant72+"font-variant-ligatures:none}", body,
		nil)

	if got := fontFeatureRun(t, control, "Z").X; math.Abs(got-lig) > 0.1 {
		t.Fatalf("common-ligatures marker X = %v, want shaped ligature advance %v", got, lig)
	}

	if got := fontFeatureRun(t, changed, "Z").X; math.Abs(got-noLig) > 0.1 {
		t.Fatalf("ligatures none marker X = %v, want shaped advance %v", got, noLig)
	}

	// Painted glyph form: the common run is the FB03 Type0 glyph, the
	// none run is plain ffi text. Extraction of the common run stays at
	// the FB03 codepoint (see the wall note above).
	if got := control.Texts[0].Text; got != "\xfb\x03" {
		t.Fatalf("common-ligatures first run = %q, want FB03 Type0 bytes", got)
	}

	if !strings.Contains(controlContent, "<FB03>") {
		t.Fatalf("common-ligatures stream must paint <FB03>:\n%s", controlContent)
	}

	if controlSem != "\xfb\x03Z" {
		t.Fatalf("common-ligatures semantic = %q, want FB03 codepoint + Z (extraction wall)", controlSem)
	}

	fontVariantCheckLigatureNone(t, changed, changedSem, changedContent, lig, noLig)
}

// fontVariantCheckLigatureNone pins the ligatures:none run, its
// semantic text and stream form, plus the malformed-child and
// child-override marker positions.
func fontVariantCheckLigatureNone(
	t *testing.T, changed *pdf.PageOps, changedSem, changedContent string, lig, noLig float64,
) {
	t.Helper()

	if got := fontFeatureRun(t, changed, fontVariantFFIText); got.Text != fontVariantFFIText {
		t.Fatalf("ligatures none run = %+v, want ffi", got)
	}

	if changedSem != "ffiZ" {
		t.Fatalf("ligatures none semantic = %q, want ffiZ", changedSem)
	}

	// At 72pt on DejaVu the none shaped total equals the per-rune sum
	// (70.699pt), so the run paints as plain Tj and the marker position
	// above carries the advance proof.
	if !strings.Contains(changedContent, "(ffi) Tj") {
		t.Fatalf("ligatures none stream must paint (ffi) Tj:\n%s", changedContent)
	}

	// Malformed child declaration keeps the inherited valid winner.
	malRules := "div{" + fontVariant72 + "font-variant-ligatures:none}span{font-variant-ligatures:bogus}"
	malformed, _, _ := fontFeatureRender(t, malRules, "<div><span>ffi</span>Z</div>", nil)

	if got := fontFeatureRun(t, malformed, "Z").X; math.Abs(got-noLig) > 0.1 {
		t.Fatalf("malformed child marker X = %v, want inherited none %v", got, noLig)
	}

	// A valid child override beats the inherited none.
	ovrRules := "div{" + fontVariant72 + "font-variant-ligatures:none}span{font-variant-ligatures:common-ligatures}"
	override, _, _ := fontFeatureRender(t, ovrRules, "<div><span>ffi</span>Z</div>", nil)

	if got := fontFeatureRun(t, override, "Z").X; math.Abs(got-lig) > 0.1 {
		t.Fatalf("child override marker X = %v, want common ligature %v", got, lig)
	}
}

// TestPrintFontVariantNumericTabular proves 98.2.17 on the bundled faces:
// with each digit in its own inline-block span, digit starts under
// tabular-nums sit at cumulative shaped tnum advances and every step
// equals that digit's shaped advance, including the closing marker.
// Slashed-zero rides the same settings string; DejaVu has no zero glyph,
// so the 0 run stays the nominal digit (no cmap selection to observe).
// Malformed and inherited cases keep the earlier valid value.
func TestPrintFontVariantNumericTabular(t *testing.T) {
	t.Parallel()

	face := fontFeatureFace(t)

	var spans strings.Builder

	for _, d := range "0123456789" {
		spans.WriteString(`<span style="display:inline-block">`)
		spans.WriteRune(d)
		spans.WriteString("</span>")
	}

	body := "<p>" + spans.String() + `<span style="display:inline-block">Z</span></p>`

	changed, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-numeric:tabular-nums slashed-zero}", body,
		nil)

	var wantX float64

	for _, d := range "0123456789" {
		settings := `"tnum" 1, "zero" 1`
		adv := fontFeatureShapedAdvance(t, face, string(d), settings, "", 20)
		gotX := fontFeatureRun(t, changed, string(d)).X

		if math.Abs(gotX-wantX) > 0.05 {
			t.Fatalf("tabular digit %c X = %v, want cumulative shaped %v", d, gotX, wantX)
		}

		t.Logf("tabular digit %c: start=%v shapedAdvance=%v", d, gotX, adv)
		wantX += adv
	}

	if got := fontFeatureRun(t, changed, "Z").X; math.Abs(got-wantX) > 0.05 {
		t.Fatalf("tabular marker Z X = %v, want %v", got, wantX)
	}

	fontVariantCheckNumericTabularTail(t, face, body, changed, wantX)
}

// fontVariantCheckNumericTabularTail pins the control marker,
// slashed-zero run, malformed and override markers.
func fontVariantCheckNumericTabularTail(t *testing.T, face *pdf.Font, body string, changed *pdf.PageOps,
	wantX float64) {
	t.Helper()

	// Control: same spans without the property sit at per-rune advances.
	// Bundled digits are equal width by default, so the control steps
	// match the changed steps; the assertion here is that positions
	// follow the shaped advances in both documents.
	control, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"}", body, nil)

	if got := fontFeatureRun(t, control, "Z").X; math.Abs(got-wantX) > 0.05 {
		t.Fatalf("control marker Z X = %v, want digit sum %v", got, wantX)
	}

	if got := fontFeatureRun(t, changed, "0"); got.Text != "0" {
		t.Fatalf("slashed-zero 0 run = %+v, want nominal 0 on DejaVu (no zero glyph)", got)
	}

	tnum1 := fontFeatureShapedAdvance(t, face, "1", `"tnum" 1`, "", 20)

	malRules := "div{" + fontFeatureDejaVu + "font-variant-numeric:tabular-nums}span{font-variant-numeric:bogus}"
	malformed, _, _ := fontFeatureRender(t, malRules, "<div><span>1</span>Z</div>", nil)

	if got := fontFeatureRun(t, malformed, "Z").X; math.Abs(got-tnum1) > 0.05 {
		t.Fatalf("malformed child marker X = %v, want inherited tabular %v", got, tnum1)
	}

	pnum1 := fontFeatureShapedAdvance(t, face, "1", `"pnum" 1`, "", 20)
	ovrRules := "div{" + fontFeatureDejaVu + "font-variant-numeric:tabular-nums}span{font-variant-numeric:proportional" +
		"-nums}"

	override, _, _ := fontFeatureRender(t, ovrRules, "<div><span>1</span>Z</div>", nil)
	if got := fontFeatureRun(t, override, "Z").X; math.Abs(got-pnum1) > 0.05 {
		t.Fatalf("child override marker X = %v, want proportional shaped %v", got, pnum1)
	}
}

// TestPrintFontVariantEastAsianTags proves 98.2.14 wiring on bundled
// faces: full-width places the marker at the shaped fwid advance for A
// and the run text stays A, because DejaVu has no fwid substitution and
// no fullwidth A cmap entry (probed gid36 unchanged, fullwidth gid0).
// Kana on these faces is unmapped (gid0), so no advance delta exists to
// assert; positions still follow the shaped-with-tag advances.
// Malformed child input keeps the inherited full-width winner and a
// valid proportional-width child overrides it.
// fontVariantCheckEastAsianKeywords pins every east-asian keyword
// reaching the shaper with its shaped advance marker.
func fontVariantCheckEastAsianKeywords(t *testing.T, face *pdf.Font, body string, pwid float64) {
	t.Helper()

	// Every east-asian keyword reaches the shaper on this face with no
	// substitution; assert the marker follows each shaped advance.
	for kw, want := range map[string]float64{
		"jis78":              fontFeatureShapedAdvance(t, face, "A", `"jp78" 1`, "", 20),
		"jis83":              fontFeatureShapedAdvance(t, face, "A", `"jp83" 1`, "", 20),
		"jis90":              fontFeatureShapedAdvance(t, face, "A", `"jp90" 1`, "", 20),
		"jis04":              fontFeatureShapedAdvance(t, face, "A", `"jp04" 1`, "", 20),
		"simplified":         fontFeatureShapedAdvance(t, face, "A", `"smpl" 1`, "", 20),
		"traditional":        fontFeatureShapedAdvance(t, face, "A", `"trad" 1`, "", 20),
		"proportional-width": pwid,
		"ruby":               fontFeatureShapedAdvance(t, face, "A", `"ruby" 1`, "", 20),
	} {
		ops, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-east-asian:"+kw+"}", body, nil)
		if got := fontFeatureRun(t, ops, "Z").X; math.Abs(got-want) > 0.05 {
			t.Fatalf("east-asian %s marker X = %v, want shaped %v", kw, got, want)
		}
	}
}

func TestPrintFontVariantEastAsianTags(t *testing.T) {
	t.Parallel()

	face := fontFeatureFace(t)
	fwid := fontFeatureShapedAdvance(t, face, "A", `"fwid" 1`, "", 20)
	pwid := fontFeatureShapedAdvance(t, face, "A", `"pwid" 1`, "", 20)
	perRune := fontFeaturePerRune(face, "A", 20)
	shapedText := pdf.ShapeTextFontWithFeaturesLanguage("A", face, pdf.ParseFontFeatureSettings(`"fwid" 1`), "")

	t.Logf("east-asian advances at 20pt: fwid=%v pwid=%v perRune=%v shaped=%q", fwid, pwid, perRune, shapedText)

	if shapedText != "A" {
		t.Fatalf("fwid shaped text = %q, want nominal A on DejaVu", shapedText)
	}

	body := "<p>A<span>Z</span></p>"
	control, controlSem, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"}", body, nil)
	changed, _, _ := fontFeatureRender(t, "p{"+fontFeatureDejaVu+"font-variant-east-asian:full-width}", body, nil)

	if got := fontFeatureRun(t, control, "Z").X; math.Abs(got-perRune) > 0.05 {
		t.Fatalf("control marker X = %v, want per-rune %v", got, perRune)
	}

	if got := fontFeatureRun(t, changed, "Z").X; math.Abs(got-fwid) > 0.05 {
		t.Fatalf("full-width marker X = %v, want shaped fwid %v", got, fwid)
	}

	if controlSem != "AZ" {
		t.Fatalf("control semantic = %q, want AZ", controlSem)
	}

	if got := fontFeatureRun(t, changed, "A"); got.Text != "A" {
		t.Fatalf("full-width run = %+v, want nominal A run", got)
	}

	fontVariantCheckEastAsianKeywords(t, face, body, pwid)

	malRules := "div{" + fontFeatureDejaVu + "font-variant-east-asian:full-width}span{font-variant-east-asian:bogus}"
	malformed, _, _ := fontFeatureRender(t, malRules, "<div><span>A</span>Z</div>", nil)

	if got := fontFeatureRun(t, malformed, "Z").X; math.Abs(got-fwid) > 0.05 {
		t.Fatalf("malformed child marker X = %v, want inherited full-width %v", got, fwid)
	}

	ovrRules := "div{" + fontFeatureDejaVu + "font-variant-east-asian:full-width}span{font-variant-east-asian:proporti" +
		"onal-width}"

	override, _, _ := fontFeatureRender(t, ovrRules, "<div><span>A</span>Z</div>", nil)
	if got := fontFeatureRun(t, override, "Z").X; math.Abs(got-pwid) > 0.05 {
		t.Fatalf("child override marker X = %v, want proportional-width shaped %v", got, pwid)
	}
}

var fontVariantSaltTJRE = regexp.MustCompile(`\(I\)\s+(-?\d+(?:\.\d+)?)\s+\(l\)`)

// TestPrintFontVariantFallbackTJ proves the shared featured-run fallback
// in the PDF writer (internal/pdf/content.go, emitShapedAdvanceFallback):
// the DejaVu salt glyph for I (I.alt) has no reverse-cmap rune and a
// different advance, so the substituted glyph cannot paint. The source
// I paints with a TJ adjustment that widens it by the shaped delta, so
// the following l starts at the shaped position. Font-feature-settings
// is the sentinel here; font-variant-east-asian and font-variant-numeric
// substitutions on a face that provides them take this same path.
func TestPrintFontVariantFallbackTJ(t *testing.T) {
	t.Parallel()

	face := fontFeatureFace(t)
	shapedI := fontFeatureShapedAdvance(t, face, "I", `"salt" 1`, "", 20)
	perI := fontFeaturePerRune(face, "I", 20)
	delta := shapedI - perI

	t.Logf("salt I at 20pt: shaped=%v perRune=%v delta=%v", shapedI, perI, delta)

	if delta <= 0.5 {
		t.Fatalf("salt I delta = %v, want a widening above 0.5 for the fallback witness", delta)
	}

	_, _, content := fontFeatureRender(t, "p{"+fontFeatureDejaVu+`font-feature-settings:"salt" 1}`, "<p>IlZ</p>", nil)

	m := fontVariantSaltTJRE.FindStringSubmatch(content)
	if m == nil {
		t.Fatalf("salt IlZ stream must carry the fallback TJ adjustment after (I):\n%s", content)
	}

	wantAdj := (perI - shapedI) * 1000 / 20

	gotAdj, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		t.Fatal(err)
	}

	if math.Abs(gotAdj-wantAdj) > 0.01 {
		t.Fatalf("fallback TJ adjustment = %v, want %v (delta %v at 20pt)", gotAdj, wantAdj, delta)
	}
}
