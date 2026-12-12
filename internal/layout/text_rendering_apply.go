package layout

import "strings"

// Feature forcing for text-rendering (98.7.17), past the storage-only
// posture recorded in text_rendering.go:5-22. Upstream stores the
// keyword, bakes it into serialized SVG text only (layout_svg.go:1067
// here, svgTextRenderingAttr in draft_stepping.go:297-306), and pins
// byte-identical raster for the non-auto values (upstream
// TestSVGPropertiesWithNoRenderingEffect, internal/svg/
// text_outline_test.go:188-224). That pin proves only that the pinned
// canvas has no text-rendering consumer; it is not spec evidence that
// shaping must not change, because SVG 2 section 13.10.2 defines the
// property as a hint about tradeoffs (auto balances with legibility
// weighted first, optimizeSpeed emphasizes speed, optimizeLegibility
// emphasizes legibility, geometricPrecision emphasizes geometry and
// usually suspends hinting) and never forbids a shaping effect. The
// concrete shaping reading comes from the implemented behavior MDN
// records from Gecko and WebKit: optimizeSpeed disables kerning and
// ligatures, optimizeLegibility enables kerning and optional
// ligatures, geometricPrecision is applied precisely by WebKit and
// treated like optimizeLegibility by Gecko, and auto leaves the choice
// to the user agent.
//
// Precedence, stated once here and pinned by PDF tests in
// internal/convert/blinkless_text_rendering_effect_test.go:
//
//   - Explicit font settings win. font-kerning normal or none, and any
//     non-normal font-variant-ligatures token, already state a feature
//     must-result (CSS Fonts 4 section 6.3: normal means kerning is
//     applied, none means it is not applied; section 6.4 normal means
//     that property changes nothing). A hint does not override a
//     must-result, so text-rendering forcing skips a feature an
//     explicit font setting already decided.
//   - text-rendering fills the discretion space. font-kerning auto
//     means the user agent decides based on size, script, and speed
//     factors (Fonts 4 section 6.3), and font-variant-ligatures normal
//     leaves earlier steps in place (section 6.4). optimizeLegibility
//     spends that discretion on kern 1 plus liga 1 and clig 1.
//     optimizeSpeed spends it on kern 0, liga 0, clig 0, and calt 0.
//     calt needs no legibility forcing because contextual forms are on
//     by default in the shaper (Fonts 4 sections 7.1 and 6.4).
//   - font-feature-settings wins over both. Fonts 4 section 7.2 puts
//     font-variant and font-kerning at step 10 and the low-level
//     font-feature-settings at step 13, last value wins. The builder
//     in fontShapingFeatureSettings already applies font-feature
//     settings after this hook, so an explicit tag there overrides
//     the text-rendering value for that tag.
//   - auto and geometricPrecision force nothing. auto is the initial
//     value and keeps this engine baseline (per-rune measure when no
//     other shaping request exists). geometricPrecision has no
//     hinting analogue in this engine, since PDF paints outlines;
//     its choice here is no shaping forcing at all, which makes it
//     equal to the auto control on neutral runs. Letter-spacing is
//     untouched under every value: it is an explicit length property,
//     not hint space, and the hint does not override it.
//
// Discretionary and historical ligatures (dlig, hlig) are never forced
// here; neither value is decided by this property.

// textRenderingHasShapingRequest reports whether text-rendering alone
// is enough to route a run through the shaper. Legibility and speed
// both change the feature set on a neutral run, so both count as a
// shaping request even when every explicit font setting would let the
// per-rune fast path run. Auto, geometricPrecision, and unset never
// count.
func textRenderingHasShapingRequest(sty *ResolvedStyle) bool {
	if sty == nil {
		return false
	}

	switch sty.TextRendering {
	case textRenderingOptimizeLegibility, textRenderingOptimizeSpeed:
		return true
	default:
		return false
	}
}

// applyTextRenderingFeatures contributes the text-rendering feature
// values through the builder put callback. It runs after the variant
// tags and before font-feature-settings in
// fontShapingFeatureSettings, which is what makes the precedence in
// the file comment hold for duplicate tags.
//
//nolint:cyclop // applyTextRenderingFeatures keeps its decision branches together
func applyTextRenderingFeatures(sty *ResolvedStyle, put func(string, uint32)) {
	if sty == nil {
		return
	}

	kerningIsDiscretion := sty.FontKerning == "" || sty.FontKerning == fontKerningAuto
	ligaSet, cligSet, caltSet := textRenderingExplicitLigatureTags(sty)

	switch sty.TextRendering {
	case textRenderingOptimizeLegibility:
		if kerningIsDiscretion {
			put("kern", 1)
		}

		if !ligaSet {
			put("liga", 1)
		}

		if !cligSet {
			put("clig", 1)
		}
	case textRenderingOptimizeSpeed:
		if kerningIsDiscretion {
			put("kern", 0)
		}

		if !ligaSet {
			put("liga", 0)
		}

		if !cligSet {
			put("clig", 0)
		}

		if !caltSet {
			put("calt", 0)
		}
	}
}

// textRenderingExplicitLigatureTags reports which of liga, clig, and
// calt an explicit font-variant-ligatures value already decided. The
// none token decides all three, matching appendVariantFeatureTags.
func textRenderingExplicitLigatureTags(sty *ResolvedStyle) (bool, bool, bool) {
	var ligaSet, cligSet, caltSet bool

	for _, tok := range strings.Fields(sty.FontVariantLigatures) {
		switch tok {
		case fontKerningNone:
			return true, true, true
		case commonLigaturesKeyword, noCommonLigaturesKeyword:
			ligaSet, cligSet = true, true
		case contextualKeyword, noContextualKeyword:
			caltSet = true
		}
	}

	return ligaSet, cligSet, caltSet
}
