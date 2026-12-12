package layout

import "testing"

// Phase 101.5.12/.15/.16/.17/.18 webkit longhand aliases and
// 101.5.10 mask-type, at the stored-field level. Placement of the
// geometry longhands is owned by the mask placement work; these
// tests prove the alias mapping, the shared field, malformed-value
// preservation and mask-type resolution today.

func TestCanonicalMaskPropertyWebkitAliases(t *testing.T) {
	t.Parallel()

	cases := []struct {
		prop  string
		want  string
		found bool
	}{
		{"-webkit-mask-clip", "mask-clip", true},
		{"-webkit-mask-origin", "mask-origin", true},
		{"-webkit-mask-position", "mask-position", true},
		{"-webkit-mask-repeat", "mask-repeat", true},
		{"-webkit-mask-size", "mask-size", true},
		{"-webkit-mask", "mask", true},
		{"-webkit-mask-image", "mask-image", true},
		{"-webkit-mask-composite", "mask-composite", true},
		{"mask-clip", "mask-clip", true},
		{"mask-origin", "mask-origin", true},
		{"mask-position", "mask-position", true},
		{"mask-repeat", "mask-repeat", true},
		{"mask-size", "mask-size", true},
		{"mask-type", "mask-type", true},
		// No webkit spelling exists upstream for mask-type/mask-mode.
		{"-webkit-mask-type", "", false},
		{"-webkit-mask-mode", "", false},
		{"-webkit-mask-bogus", "", false},
		{"color", "", false},
	}

	for _, tc := range cases {
		got, found := canonicalMaskProperty(tc.prop)
		if got != tc.want || found != tc.found {
			t.Errorf("canonicalMaskProperty(%q) = %q, %v; want %q, %v", tc.prop, got, found, tc.want, tc.found)
		}

		if isMaskProperty(tc.prop) != tc.found {
			t.Errorf("isMaskProperty(%q) = %v, want %v", tc.prop, isMaskProperty(tc.prop), tc.found)
		}
	}
}

func TestCascadePropertyWebkitMaskAliases(t *testing.T) {
	t.Parallel()

	for _, prop := range []string{
		"-webkit-mask-clip", "-webkit-mask-origin", "-webkit-mask-position",
		"-webkit-mask-repeat", "-webkit-mask-size",
	} {
		standard := prop[len("-webkit-"):]
		if got := cascadeProperty(prop); got != standard {
			t.Errorf("cascadeProperty(%q) = %q, want shared canonical %q", prop, got, standard)
		}

		if got := normalizeVendorPrefix(prop); got != standard {
			t.Errorf("normalizeVendorPrefix(%q) = %q, want %q", prop, got, standard)
		}
	}
}

// Each webkit longhand writes the same field as its standard twin,
// and the later declaration wins in both orders.
func TestWebkitMaskAliasSharesStandardField(t *testing.T) {
	t.Parallel()

	cases := []struct {
		standardProp string
		webkitProp   string
		first        string
		second       string
	}{
		{"mask-clip", "-webkit-mask-clip", "padding-box", "content-box"},
		{"mask-origin", "-webkit-mask-origin", "padding-box", "content-box"},
		{"mask-position", "-webkit-mask-position", "10px 20px", "30% 40%"},
		{"mask-repeat", "-webkit-mask-repeat", "no-repeat", "repeat-x"},
		{"mask-size", "-webkit-mask-size", "60px 40px", "contain"},
	}

	fieldOf := func(dst *maskStyleValues, prop string) string {
		base, _ := canonicalMaskProperty(prop)

		return *maskStyleField(dst, base)
	}

	for _, tc := range cases {
		// Standard first, webkit second: webkit value wins.
		dst := defaultMaskStyleValues()
		applyMaskValues(&dst, nil, tc.standardProp, tc.first, false)
		applyMaskValues(&dst, nil, tc.webkitProp, tc.second, false)

		if got := fieldOf(&dst, tc.standardProp); got != tc.second {
			t.Errorf("%s then %s: field = %q, want %q", tc.standardProp, tc.webkitProp, got, tc.second)
		}

		// Webkit first, standard second: standard value wins.
		dst = defaultMaskStyleValues()
		applyMaskValues(&dst, nil, tc.webkitProp, tc.first, false)
		applyMaskValues(&dst, nil, tc.standardProp, tc.second, false)

		if got := fieldOf(&dst, tc.standardProp); got != tc.second {
			t.Errorf("%s then %s: field = %q, want %q", tc.webkitProp, tc.standardProp, got, tc.second)
		}
	}
}

// Malformed values never evict an earlier winner, through either
// spelling, and the cascade gate rejects them before competition.
func TestWebkitMaskMalformedPreservesEarlierWinner(t *testing.T) {
	t.Parallel()

	cases := []struct {
		prop      string
		valid     string
		malformed []string
	}{
		{"mask-clip", "padding-box", []string{"bogus"}},
		{"-webkit-mask-clip", "padding-box", []string{"bogus", "fill-box", "no-clip", "view-box"}},
		{"mask-origin", "padding-box", []string{"bogus"}},
		{"-webkit-mask-origin", "padding-box", []string{"bogus", "view-box", "fill-box"}},
		{"mask-position", "10px 20px", []string{"bogus", "1px 2px 3px 4px 5px"}},
		{"-webkit-mask-position", "10px 20px", []string{"bogus", "1px 2px 3px 4px 5px"}},
		{"mask-repeat", "no-repeat", []string{"bogus", "repeat-x space"}},
		{"-webkit-mask-repeat", "no-repeat", []string{"bogus", "repeat-x space"}},
		{"mask-size", "60px 40px", []string{"bogus", "-5px", "cover contain"}},
		{"-webkit-mask-size", "60px 40px", []string{"bogus", "-5px", "cover contain"}},
	}

	for _, tc := range cases {
		if !validMaskCascadeValue(tc.prop, tc.valid) {
			t.Errorf("validMaskCascadeValue(%q, %q) = false, want true", tc.prop, tc.valid)
		}

		base, _ := canonicalMaskProperty(tc.prop)

		for _, bad := range tc.malformed {
			if validMaskCascadeValue(tc.prop, bad) {
				t.Errorf("validMaskCascadeValue(%q, %q) = true, want false", tc.prop, bad)
			}

			dst := defaultMaskStyleValues()
			applyMaskValues(&dst, nil, tc.prop, tc.valid, false)
			applyMaskValues(&dst, nil, tc.prop, bad, false)

			if got := *maskStyleField(&dst, base); got != tc.valid {
				t.Errorf("%s: %q then %q left %q, want preserved %q", tc.prop, tc.valid, bad, got, tc.valid)
			}
		}
	}

	// Cross-spelling: a malformed standard value after a valid
	// webkit value (and the reverse) keeps the webkit winner.
	dst := defaultMaskStyleValues()
	applyMaskValues(&dst, nil, "-webkit-mask-clip", "content-box", false)
	applyMaskValues(&dst, nil, "mask-clip", "bogus", false)

	if dst.MaskClip != "content-box" {
		t.Errorf("cross-spelling malformed left MaskClip = %q, want content-box", dst.MaskClip)
	}

	dst = defaultMaskStyleValues()
	applyMaskValues(&dst, nil, "mask-clip", "content-box", false)
	applyMaskValues(&dst, nil, "-webkit-mask-clip", "fill-box", false)

	if dst.MaskClip != "content-box" {
		t.Errorf("cross-spelling webkit-only value left MaskClip = %q, want content-box", dst.MaskClip)
	}
}

// The legacy webkit box grammar rejects fill-box/stroke-box/view-box
// and no-clip where the standard longhands accept them (upstream
// style_value_accept_test.go:195-205); content-box passes both.
func TestWebkitMaskBoxGrammarDiffersBySpelling(t *testing.T) {
	t.Parallel()

	for _, prop := range []string{"mask-clip", "mask-origin"} {
		for _, value := range []string{"fill-box", "stroke-box", "view-box"} {
			if !validMaskCascadeValue(prop, value) {
				t.Errorf("validMaskCascadeValue(%q, %q) = false, want true", prop, value)
			}
		}
	}

	if !validMaskCascadeValue("mask-clip", "no-clip") {
		t.Error("standard mask-clip no-clip rejected, want accepted")
	}

	for _, prop := range []string{"-webkit-mask-clip", "-webkit-mask-origin"} {
		for _, value := range []string{"fill-box", "stroke-box", "view-box", "no-clip"} {
			if validMaskCascadeValue(prop, value) {
				t.Errorf("validMaskCascadeValue(%q, %q) = true, want false (legacy grammar)", prop, value)
			}
		}

		if !validMaskCascadeValue(prop, "content-box") {
			t.Errorf("validMaskCascadeValue(%q, content-box) = false, want true", prop)
		}
	}
}

func TestMaskTypeResolutionAndWideInitial(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"alpha", "luminance", " ALPHA ", "Luminance"} {
		if !maskTypeValueAccepted(value) || !validMaskCascadeValue("mask-type", value) {
			t.Errorf("mask-type %q rejected, want accepted", value)
		}
	}

	for _, value := range []string{"match-source", "bogus", "", "alpha luminance"} {
		if maskTypeValueAccepted(value) || validMaskCascadeValue("mask-type", value) {
			t.Errorf("mask-type %q accepted, want rejected", value)
		}
	}

	// Untouched field stays empty; the CSS-wide initial is luminance.
	dst := defaultMaskStyleValues()
	if dst.MaskType != "" {
		t.Errorf("default MaskType = %q, want empty", dst.MaskType)
	}

	applyMaskValues(&dst, nil, "mask-type", "initial", false)
	if dst.MaskType != maskModeLuminance {
		t.Errorf("mask-type:initial stored %q, want luminance", dst.MaskType)
	}

	// Malformed preserves the earlier winner.
	dst = defaultMaskStyleValues()
	applyMaskValues(&dst, nil, "mask-type", "alpha", false)
	applyMaskValues(&dst, nil, "mask-type", "bogus", false)

	if dst.MaskType != maskModeAlpha {
		t.Errorf("mask-type bogus overwrite left %q, want alpha", dst.MaskType)
	}

	// inherit copies the parent value.
	parent := defaultMaskStyleValues()
	parent.MaskType = maskModeLuminance
	dst = defaultMaskStyleValues()
	applyMaskValues(&dst, &parent, "mask-type", "inherit", true)

	if dst.MaskType != maskModeLuminance {
		t.Errorf("mask-type:inherit stored %q, want luminance", dst.MaskType)
	}

	// There is no -webkit-mask-type spelling: unclaimed, unwritten.
	dst = defaultMaskStyleValues()
	if applyMaskValues(&dst, nil, "-webkit-mask-type", "alpha", false) {
		t.Error("-webkit-mask-type claimed, want unclaimed")
	}

	if dst.MaskType != "" {
		t.Errorf("-webkit-mask-type stored %q, want empty", dst.MaskType)
	}
}

func TestEffectiveMaskSampleModeTable(t *testing.T) {
	t.Parallel()

	cases := []struct {
		layerMode string
		maskType  string
		svg       bool
		want      string
	}{
		// Explicit mask-mode wins over mask-type.
		{"alpha", "luminance", true, "alpha"},
		{"luminance", "alpha", true, "luminance"},
		{"alpha", "luminance", false, "alpha"},
		{"luminance", "alpha", false, "luminance"},
		// SVG source: mask-type replaces match-source.
		{"match-source", "alpha", true, "alpha"},
		{"match-source", "luminance", true, "luminance"},
		// SVG source without mask-type: element decides downstream.
		{"match-source", "", true, "match-source"},
		{"match-source", "bogus", true, "match-source"},
		// Raster source: mask-type never applies; match-source is alpha.
		{"match-source", "luminance", false, "alpha"},
		{"match-source", "alpha", false, "alpha"},
		{"", "luminance", false, "alpha"},
		{"", "", false, "alpha"},
	}

	for _, tc := range cases {
		if got := effectiveMaskSampleMode(tc.layerMode, tc.maskType, tc.svg); got != tc.want {
			t.Errorf("effectiveMaskSampleMode(%q, %q, %v) = %q, want %q",
				tc.layerMode, tc.maskType, tc.svg, got, tc.want)
		}
	}
}

func TestMaskSourceHasFragment(t *testing.T) {
	t.Parallel()

	cases := []struct {
		source string
		want   bool
	}{
		{"url(mask.svg#shape)", true},
		{"url(mask.png)", false},
		{"url(mask.svg#)", false},
		{"url(data:image/png;base64,AAAA)", false},
		{"none", false},
		{"linear-gradient(to right, black, white)", false},
	}

	for _, tc := range cases {
		if got := maskSourceHasFragment(tc.source); got != tc.want {
			t.Errorf("maskSourceHasFragment(%q) = %v, want %v", tc.source, got, tc.want)
		}
	}
}

// Sampling core: half-transparent white coincides under both modes
// (luminance of white is 1, and upstream luminance is lum times
// alpha); half-transparent red discriminates them.
func TestMaskSampleAlphaHalfTransparentDiscriminator(t *testing.T) {
	t.Parallel()

	whiteAlpha := maskSampleAlpha(maskModeAlpha, 1, 1, 1, 0.5)
	whiteLum := maskSampleAlpha(maskModeLuminance, 1, 1, 1, 0.5)

	if whiteAlpha != 0.5 || whiteLum != 0.5 {
		t.Errorf("half-transparent white: alpha=%v luminance=%v, want both 0.5", whiteAlpha, whiteLum)
	}

	redAlpha := maskSampleAlpha(maskModeAlpha, 1, 0, 0, 0.5)
	redLum := maskSampleAlpha(maskModeLuminance, 1, 0, 0, 0.5)

	if redAlpha != 0.5 {
		t.Errorf("half-transparent red alpha mode = %v, want 0.5", redAlpha)
	}

	if diff := redLum - 0.1063; diff < -0.001 || diff > 0.001 {
		t.Errorf("half-transparent red luminance = %v, want 0.2126*0.5", redLum)
	}
}
