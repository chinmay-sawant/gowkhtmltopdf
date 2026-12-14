package convert

import "testing"

// color-interpolation-filters declaration provenance through the PDF path
// (101.3.2 remaining divergence). Geometry matches
// TestPrintSVGFillTailColorInterpolationFilters in
// blinkless_svg_fill_tail_test.go: one feDiffuseLighting primitive,
// distant light at azimuth 45 elevation 45, lighting-color #c0392b. Flat
// interior reads about (136,40,30) in sRGB and about (165,48,34) in
// linearRGB, so the red channel separates the two. Undeclared elements
// used to bake the srgb initial unconditionally and read sRGB. They now
// write no attribute, and the rasterizer default (linear unless the
// attribute says sRGB) applies, matching upstream layout_svg.go:481-489.

func TestPrintSVGColorInterpolationFiltersUndeclaredDefault(t *testing.T) {
	t.Parallel()

	body := `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<filter id="f"><feDiffuseLighting lighting-color="#c0392b" diffuseConstant="1">` +
		`<feDistantLight azimuth="45" elevation="45"/></feDiffuseLighting></filter>` +
		`<rect width="60" height="60" fill="#ffffff" filter="url(#f)"/></svg>`

	srgbPx, _ := ftPixel(t, ftPDF(t, "feDiffuseLighting{color-interpolation-filters:sRGB}", body), 0.5, 0.5)
	if !ftNear(srgbPx, [3]byte{136, 40, 30}, 18) {
		t.Errorf("explicit primitive sRGB: got %v, want about (136,40,30)", srgbPx)
	}

	linearPx, _ := ftPixel(t, ftPDF(t, "feDiffuseLighting{color-interpolation-filters:linearRGB}", body), 0.5, 0.5)
	if !ftNear(linearPx, [3]byte{165, 48, 34}, 18) {
		t.Errorf("explicit primitive linearRGB: got %v, want about (165,48,34)", linearPx)
	}

	if int(linearPx[0]) < int(srgbPx[0])+12 {
		t.Fatalf("geometry stopped discriminating: linear %v sRGB %v", linearPx, srgbPx)
	}

	// The fix: no declaration anywhere reads linear, not the srgb
	// initial the resolved style used to bake onto every element.
	defPx, _ := ftPixel(t, ftPDF(t, "", body), 0.5, 0.5)
	if !ftNear(defPx, linearPx, 6) {
		t.Errorf("undeclared default: got %v, want linear %v", defPx, linearPx)
	}

	if ftNear(defPx, srgbPx, 6) {
		t.Errorf("undeclared default: got %v, still reads sRGB %v", defPx, srgbPx)
	}

	// Inherited from a declaring parent: the filter element declares
	// sRGB, the primitive declares nothing. Provenance travels with
	// inheritance, so the primitive still reads sRGB.
	inheritedPx, _ := ftPixel(t, ftPDF(t, "filter{color-interpolation-filters:sRGB}", body), 0.5, 0.5)
	if !ftNear(inheritedPx, srgbPx, 6) {
		t.Errorf("inherited sRGB from filter parent: got %v, want sRGB %v", inheritedPx, srgbPx)
	}

	// Child override in both directions.
	overrideUpPx, _ := ftPixel(t, ftPDF(t,
		"filter{color-interpolation-filters:linearRGB}feDiffuseLighting{color-interpolation-filters:sRGB}",
		body), 0.5, 0.5)

	if !ftNear(overrideUpPx, srgbPx, 6) {
		t.Errorf("child sRGB over parent linearRGB: got %v, want sRGB %v", overrideUpPx, srgbPx)
	}

	overrideDownPx, _ := ftPixel(t, ftPDF(t,
		"filter{color-interpolation-filters:sRGB}feDiffuseLighting{color-interpolation-filters:linearRGB}",
		body), 0.5, 0.5)

	if !ftNear(overrideDownPx, linearPx, 6) {
		t.Errorf("child linearRGB over parent sRGB: got %v, want linear %v", overrideDownPx, linearPx)
	}

	colorInterpCheckMalformedWideKeywords(t, body, srgbPx, linearPx)
}

// colorInterpCheckMalformedWideKeywords pins malformed-after-valid
// preservation, wide-keyword declaration counting, and the
// standalone Rasterize path.
func colorInterpCheckMalformedWideKeywords(t *testing.T, body string, srgbPx, linearPx [3]byte) {
	t.Helper()

	// Malformed keeps the earlier valid declaration, flag included.
	// sRGB then bogus must stay sRGB. A bogus value alone never counts
	// as declared, so the default stays linear.
	malformedPx, _ := ftPixel(t, ftPDF(t,
		"feDiffuseLighting{color-interpolation-filters:sRGB;color-interpolation-filters:bogus}",
		body), 0.5, 0.5)

	if !ftNear(malformedPx, srgbPx, 6) {
		t.Errorf("malformed after valid sRGB: got %v, want sRGB %v", malformedPx, srgbPx)
	}

	bogusOnlyPx, _ := ftPixel(t, ftPDF(t,
		"feDiffuseLighting{color-interpolation-filters:bogus}", body), 0.5, 0.5)

	if !ftNear(bogusOnlyPx, linearPx, 6) {
		t.Errorf("bogus alone: got %v, want linear default %v", bogusOnlyPx, linearPx)
	}

	colorInterpCheckWideKeywords(t, body, srgbPx, linearPx)
}

// colorInterpCheckWideKeywords pins wide-keyword declaration
// counting and the standalone rasterize path.
func colorInterpCheckWideKeywords(t *testing.T, body string, srgbPx, linearPx [3]byte) {
	t.Helper()

	// Wide keywords count as declared on the element. initial resets to
	// the srgb initial even under a linearRGB parent. inherit takes the
	// parent value and marks the property declared, so sRGB from the
	// parent still bakes instead of falling through to the linear
	// default.
	initialPx, _ := ftPixel(t, ftPDF(t,
		"filter{color-interpolation-filters:linearRGB}feDiffuseLighting{color-interpolation-filters:initial}",
		body), 0.5, 0.5)

	if !ftNear(initialPx, srgbPx, 6) {
		t.Errorf("initial keyword over parent linearRGB: got %v, want sRGB %v", initialPx, srgbPx)
	}

	inheritPx, _ := ftPixel(t, ftPDF(t,
		"filter{color-interpolation-filters:sRGB}feDiffuseLighting{color-interpolation-filters:inherit}",
		body), 0.5, 0.5)

	if !ftNear(inheritPx, srgbPx, 6) {
		t.Errorf("inherit keyword from sRGB parent: got %v, want sRGB %v", inheritPx, srgbPx)
	}

	// inherit and unset under a never-declared parent still count as
	// declared on the primitive (upstream checks the declaration text,
	// not the resolved value), so both bake the srgb they resolve to.
	inheritBarePx, _ := ftPixel(t, ftPDF(t,
		"feDiffuseLighting{color-interpolation-filters:inherit}", body), 0.5, 0.5)

	// The initial value of color-interpolation-filters is linearRGB, so inherit
	// from a parent that never declared it resolves to linear, and unset on an
	// inherited property behaves like inherit. The old expectation (sRGB) came
	// from the legacy engine baking the keyword text. See
	// plans/0.2.7/99-svg-test-decisions.md.
	if !ftNear(inheritBarePx, linearPx, 6) {
		t.Errorf("inherit keyword, undeclared parent: got %v, want linear %v", inheritBarePx, linearPx)
	}

	unsetBarePx, _ := ftPixel(t, ftPDF(t,
		"feDiffuseLighting{color-interpolation-filters:unset}", body), 0.5, 0.5)

	if !ftNear(unsetBarePx, linearPx, 6) {
		t.Errorf("unset keyword, undeclared parent: got %v, want linear %v", unsetBarePx, linearPx)
	}

	// Standalone Rasterize path is untouched by the bake change. No
	// attribute and no style reads linear. A style declaration still
	// wins over the presentation attribute on the same primitive
	// (EmulateSVGFilterInterpStyleFirst).
	directBody := `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<filter id="f"><feDiffuseLighting lighting-color="#c0392b" diffuseConstant="1">` +
		`<feDistantLight azimuth="45" elevation="45"/></feDiffuseLighting></filter>` +
		`<rect width="60" height="60" fill="#ffffff" filter="url(#f)"/></svg>`

	directPx, _ := ftPNGPixel(t, []byte(directBody), 0.5, 0.5)
	if !ftNear(directPx, linearPx, 18) {
		t.Errorf("standalone rasterize undeclared: got %v, want about linear %v", directPx, linearPx)
	}

	styleFirstBody := `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<filter id="f"><feDiffuseLighting lighting-color="#c0392b" diffuseConstant="1" ` +
		`color-interpolation-filters="linearRGB" style="color-interpolation-filters:sRGB">` +
		`<feDistantLight azimuth="45" elevation="45"/></feDiffuseLighting></filter>` +
		`<rect width="60" height="60" fill="#ffffff" filter="url(#f)"/></svg>`

	styleFirstPx, _ := ftPNGPixel(t, []byte(styleFirstBody), 0.5, 0.5)
	if !ftNear(styleFirstPx, srgbPx, 18) {
		t.Errorf("standalone rasterize style over attribute: got %v, want about sRGB %v", styleFirstPx, srgbPx)
	}
}
