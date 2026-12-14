package convert

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 101.5.10 (mask-type), 101.5.12 (-webkit-mask-clip),
// 101.5.15 (-webkit-mask-origin), 101.5.16 (-webkit-mask-position),
// 101.5.17 (-webkit-mask-repeat), 101.5.18 (-webkit-mask-size).
//
// Alias verdict: every -webkit- longhand above normalizes onto the
// same ResolvedStyle field as its standard twin (cascadeProperty
// and normalizeVendorPrefix in internal/layout/style_cascade.go,
// canonicalMaskProperty in internal/layout/mask_webkit.go), so the
// two spellings paint through one path. The tests below assert
// alias-equals-standard observable behavior (fills, sibling text,
// sampled soft-mask alphas); the stored-field and reverse-order
// proof lives in internal/layout/mask_webkit_test.go.
//
// Placement honesty: the parallel placement work in
// internal/layout/mask_place.go landed during this session and the
// geometry longhands now move the raster (mask-position flips the
// sampled halves; clip to content-box zeroes the left sample). The
// absolute placed values belong to that workstream, so the alias
// tests below assert spelling equality and malformed-vs-valid
// equality instead of pinning absolute samples for geometry cases.
//
// mask-type verdict: for raster sources mask-type never changes
// sampling upstream (match-source resolves to alpha; only an SVG
// fragment source consults mask-type, and an explicit mask-mode
// wins over both). The discriminating pair is therefore mask-mode
// on a colored half-transparent pixel. Half-transparent white does
// not discriminate: upstream luminance is lum*alpha and lum(white)
// is 1, so both modes sample the alpha. The SVG <mask> element
// rasterizer does not exist locally yet (no RasterizeMask in
// internal/svg), so the element case stays a blocked baseline pin.

// maskWebkitUniformPNG encodes a solid-color mask layer (both
// halves the same pixel).
func maskWebkitUniformPNG(t *testing.T, c color.NRGBA) string {
	t.Helper()

	return maskLayerPNG(t, c, c)
}

// maskWebkitSamplesOf renders one declaration and returns the
// observable digest tuple: sampled alphas and page ops.
func maskWebkitSamplesOf(t *testing.T, maskRed, maskA, maskB, decl string) (float64, float64, *pdf.PageOps) {
	t.Helper()

	decl = strings.NewReplacer("$Red", maskRed, "$A", maskA, "$B", maskB).Replace(decl)
	raw, pageOps := maskLayerRender(t, maskLayerBase+"div.m{"+decl+"}", maskLayerBody)

	if !strings.Contains(string(raw), "/SMask") {
		t.Fatalf("%s: no soft mask emitted", decl)
	}

	left, right := maskGraySamples(t, raw)

	return left, right, pageOps
}

// maskWebkitAliasCase is one webkit-alias match row.
type maskWebkitAliasCase struct {
	name     string
	standard string
	webkit   string
	shared   string // declarations identical in both spellings
}

// maskWebkitAliasCases returns the webkit-alias match table.
func maskWebkitAliasCases() []maskWebkitAliasCase {
	return []maskWebkitAliasCase{
		{
			name:     "101.5.12 mask-clip",
			standard: "mask-clip:padding-box;",
			webkit:   "-webkit-mask-clip:padding-box;",
			shared:   "mask-image:url($A);",
		},
		{
			name:     "101.5.15 mask-origin",
			standard: "mask-origin:content-box;",
			webkit:   "-webkit-mask-origin:content-box;",
			shared:   "mask-image:url($A);",
		},
		{
			name:     "101.5.16 mask-position",
			standard: "mask-position:120px 0;",
			webkit:   "-webkit-mask-position:120px 0;",
			shared:   "mask-image:url($A);mask-size:120px 86px;mask-repeat:no-repeat;",
		},
		{
			name:     "101.5.17 mask-repeat",
			standard: "mask-repeat:no-repeat;",
			webkit:   "-webkit-mask-repeat:no-repeat;",
			shared:   "mask-image:url($A);mask-size:70px 86px;",
		},
		{
			name:     "101.5.18 mask-size",
			standard: "mask-size:60px 40px;",
			webkit:   "-webkit-mask-size:60px 40px;",
			shared:   "mask-image:url($A);mask-repeat:no-repeat;",
		}}
}

func TestBlinklessWebkitMaskAliasesMatchStandard(t *testing.T) {
	t.Parallel()

	maskA := maskLayerPNG(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 0})

	maskB := maskLayerPNG(t, color.NRGBA{R: 255, G: 255, B: 255, A: 0},
		color.NRGBA{R: 255, G: 255, B: 255, A: 128})

	maskRed := maskWebkitUniformPNG(t, color.NRGBA{R: 255, A: 255})

	control := maskLayerControl(t)

	cases := maskWebkitAliasCases()

	for _, tc := range cases {
		stdL, stdR, stdOps := maskWebkitSamplesOf(t, maskRed, maskA, maskB, tc.shared+tc.standard)
		webL, webR, webOps := maskWebkitSamplesOf(t, maskRed, maskA, maskB, tc.shared+tc.webkit)

		if stdL != webL || stdR != webR {
			t.Errorf("%s: standard samples %.3f,%.3f != webkit %.3f,%.3f",
				tc.name, stdL, stdR, webL, webR)
		}

		if !slices.Equal(stdOps.Fills, webOps.Fills) || !slices.Equal(stdOps.Fills, control.Fills) {
			t.Errorf("%s: fills differ: standard %v webkit %v control %v",
				tc.name, stdOps.Fills, webOps.Fills, control.Fills)
		}

		if len(webOps.Texts) != 1 || len(stdOps.Texts) != 1 ||
			webOps.Texts[0].Text != stdOps.Texts[0].Text || webOps.Texts[0].Y != stdOps.Texts[0].Y {
			t.Errorf("%s: sibling text differs: standard %v webkit %v", tc.name, stdOps.Texts, webOps.Texts)
		}
	}
}

// Reverse declaration order at the PDF level: standard-then-webkit
// and webkit-then-standard (both ending on the same value) must
// sample identically under the landed placement; the stored-field
// order proof is in the layout tests.
func TestBlinklessWebkitMaskAliasReverseOrderAgrees(t *testing.T) {
	t.Parallel()

	maskA := maskLayerPNG(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 0})

	maskB := maskLayerPNG(t, color.NRGBA{R: 255, G: 255, B: 255, A: 0},
		color.NRGBA{R: 255, G: 255, B: 255, A: 128})

	maskRed := maskWebkitUniformPNG(t, color.NRGBA{R: 255, A: 255})

	control := maskLayerControl(t)

	pairs := []struct {
		name    string
		forward string
		reverse string
	}{
		{
			name:    "clip padding-box then webkit content-box",
			forward: "mask-clip:padding-box;-webkit-mask-clip:content-box;",
			reverse: "-webkit-mask-clip:padding-box;mask-clip:content-box;",
		},
		{
			name:    "size 60px then webkit contain",
			forward: "mask-size:60px 40px;-webkit-mask-size:contain;",
			reverse: "-webkit-mask-size:60px 40px;mask-size:contain;",
		},
	}

	samplesOf := func(decl string) (float64, float64) {
		t.Helper()

		decl = strings.NewReplacer("$Red", maskRed, "$A", maskA, "$B", maskB).Replace(decl)
		raw, _ := maskLayerRender(t, maskLayerBase+"div.m{"+decl+"}", maskLayerBody)

		return maskGraySamples(t, raw)
	}

	for _, tc := range pairs {
		base := "mask-image:url($A);mask-repeat:no-repeat;"

		fL, fR := samplesOf(base + tc.forward)
		rL, rR := samplesOf(base + tc.reverse)

		if fL != rL || fR != rR {
			t.Errorf("%s: forward %.3f,%.3f != reverse-order %.3f,%.3f", tc.name, fL, fR, rL, rR)
		}
	}

	_ = control
}

// Malformed values through either spelling preserve the earlier
// winner: each malformed declaration must sample exactly like the
// valid prefix alone, whatever placement does with that prefix.
func TestBlinklessWebkitMaskMalformedPreservesWinner(t *testing.T) {
	t.Parallel()

	maskA := maskLayerPNG(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 0})

	maskB := maskLayerPNG(t, color.NRGBA{R: 255, G: 255, B: 255, A: 0},
		color.NRGBA{R: 255, G: 255, B: 255, A: 128})

	maskRed := maskWebkitUniformPNG(t, color.NRGBA{R: 255, A: 255})

	cases := []struct {
		validPlusBad string
		validOnly    string
	}{
		{"mask-image:url($A);-webkit-mask-clip:padding-box;-webkit-mask-clip:bogus;",
			"mask-image:url($A);-webkit-mask-clip:padding-box;"},
		{"mask-image:url($A);-webkit-mask-clip:padding-box;-webkit-mask-clip:fill-box;",
			"mask-image:url($A);-webkit-mask-clip:padding-box;"},
		{"mask-image:url($A);mask-clip:padding-box;-webkit-mask-clip:no-clip;",
			"mask-image:url($A);mask-clip:padding-box;"},
		{"mask-image:url($A);-webkit-mask-origin:content-box;-webkit-mask-origin:view-box;",
			"mask-image:url($A);-webkit-mask-origin:content-box;"},
		{"mask-image:url($A);-webkit-mask-position:10px 20px;-webkit-mask-position:bogus;",
			"mask-image:url($A);-webkit-mask-position:10px 20px;"},
		{"mask-image:url($A);mask-position:10px 20px;-webkit-mask-position:1px 2px 3px 4px 5px;",
			"mask-image:url($A);mask-position:10px 20px;"},
		{"mask-image:url($A);-webkit-mask-repeat:no-repeat;-webkit-mask-repeat:repeat-x space;",
			"mask-image:url($A);-webkit-mask-repeat:no-repeat;"},
		{"mask-image:url($A);-webkit-mask-size:60px 40px;-webkit-mask-size:-5px;",
			"mask-image:url($A);-webkit-mask-size:60px 40px;"},
		{"mask-image:url($A);mask-size:60px 40px;-webkit-mask-size:cover contain;",
			"mask-image:url($A);mask-size:60px 40px;"},
	}

	samplesOf := func(decl string) (float64, float64) {
		t.Helper()

		decl = strings.NewReplacer("$Red", maskRed, "$A", maskA, "$B", maskB).Replace(decl)
		raw, _ := maskLayerRender(t, maskLayerBase+"div.m{"+decl+"}", maskLayerBody)

		if !strings.Contains(string(raw), "/SMask") {
			t.Fatalf("%s: no soft mask emitted", decl)
		}

		return maskGraySamples(t, raw)
	}

	for _, tc := range cases {
		bL, bR := samplesOf(tc.validPlusBad)
		vL, vR := samplesOf(tc.validOnly)

		if bL != vL || bR != vR {
			t.Errorf("%s: malformed samples %.3f,%.3f != valid-only %.3f,%.3f", tc.validPlusBad, bL, bR, vL, vR)
		}
	}
}

// 101.5.10 mask-type on raster sources. Upstream resolution
// (mask_paint.go): raster match-source is alpha, mask-type applies
// only to SVG fragment sources, and an explicit mask-mode wins.
// Opaque red discriminates mask-mode (alpha 1 vs luminance 0.2126);
// half-transparent red discriminates at half strength (0.502 vs
// 0.106); half-transparent white coincides (both 0.502).
func TestBlinklessMaskTypeRasterResolution(t *testing.T) {
	t.Parallel()

	redHalf := maskWebkitUniformPNG(t, color.NRGBA{R: 255, A: 128})
	whiteHalf := maskWebkitUniformPNG(t, color.NRGBA{R: 255, G: 255, B: 255, A: 128})
	maskA := maskLayerPNG(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 0})

	maskB := maskLayerPNG(t, color.NRGBA{R: 255, G: 255, B: 255, A: 128},
		color.NRGBA{R: 255, G: 255, B: 255, A: 128})

	redOpaque := maskWebkitUniformPNG(t, color.NRGBA{R: 255, A: 255})

	control := maskLayerControl(t)

	const half = 128.0 / 255.0

	// Opaque red through the $Red slot.
	assertMaskLayerHard(t, "mask-image:url($Red);mask-type:luminance;", maskA, maskB, redOpaque, control, 1, 1)
	assertMaskLayerHard(t, "mask-image:url($Red);mask-type:alpha;", maskA, maskB, redOpaque, control, 1, 1)
	assertMaskLayerHard(t, "mask-image:url($Red);mask-mode:luminance;", maskA, maskB, redOpaque, control, 0.2126, 0.2126)
	assertMaskLayerHard(t, "mask-image:url($Red);mask-mode:alpha;mask-type:luminance;", maskA, maskB, redOpaque, control,
		1, 1)
	assertMaskLayerHard(t, "mask-image:url($Red);mask-mode:luminance;mask-type:alpha;", maskA, maskB, redOpaque, control,
		0.2126, 0.2126)
	// Malformed mask-type stores nothing: raster stays alpha.
	assertMaskLayerHard(t, "mask-image:url($Red);mask-type:bogus;", maskA, maskB, redOpaque, control, 1, 1)
	assertMaskLayerHard(t, "mask-image:url($Red);mask-type:match-source;", maskA, maskB, redOpaque, control, 1, 1)
	// There is no -webkit-mask-type spelling: dropped, raster alpha.
	assertMaskLayerHard(t, "mask-image:url($Red);-webkit-mask-type:luminance;", maskA, maskB, redOpaque, control, 1, 1)

	// Half-transparent red discriminates alpha from luminance.
	assertMaskLayerHard(t, "mask-image:url($Red);mask-mode:alpha;", maskA, maskB, redHalf, control, half, half)
	assertMaskLayerHard(t, "mask-image:url($Red);mask-mode:luminance;", maskA, maskB, redHalf, control, 0.2126*half,
		0.2126*half)

	// Half-transparent white coincides under both modes.
	assertMaskLayerHard(t, "mask-image:url($Red);mask-mode:alpha;", maskA, maskB, whiteHalf, control, half, half)
	assertMaskLayerHard(t, "mask-image:url($Red);mask-mode:luminance;", maskA, maskB, whiteHalf, control, half, half)
}

// Baseline pin, flipped: the inline SVG <mask> element (attribute form and
// style form of mask-type) is applied by the SVG rasterizer, so the half the
// mask hides is transparent and the image carries an /SMask.
func TestBlinklessSVGMaskTypeElementBaseline(t *testing.T) {
	t.Parallel()

	for _, maskOpen := range []string{
		`<mask id="m" mask-type="alpha">`,
		`<mask id="m" mask-type="luminance">`,
		`<mask id="m" style="mask-type:alpha">`,
		`<mask id="m" style="mask-type:luminance">`,
		`<mask id="m">`,
	} {
		body := `<div>Mask start</div>` +
			`<svg width="96" height="48" viewBox="0 0 96 48" xmlns="http://www.w3.org/2000/svg">` +
			`<defs>` + maskOpen + `<rect width="48" height="48" fill="white"/></mask></defs>` +
			`<rect width="96" height="48" fill="#008040" mask="url(#m)"/></svg>` +
			`<div>Mask end</div>`

		rules := "body{font:12pt sans-serif}"

		raw, ops := maskLayerRender(t, rules, body)

		if len(ops.Texts) != 2 || ops.Texts[0].Text != "Mask start" || ops.Texts[1].Text != "Mask end" {
			t.Fatalf("%s: texts = %v, want Mask start then Mask end", maskOpen, ops.Texts)
		}

		// Flipped baseline (plans/0.2.7/99-svg-test-decisions.md): the mask
		// element is applied in the inline SVG raster, so the image has
		// transparent pixels and the PDF writes an /SMask for it.
		if !strings.Contains(string(raw), "/SMask") {
			t.Errorf("%s: SVG mask element raster carries no /SMask", maskOpen)
		}
	}
}
