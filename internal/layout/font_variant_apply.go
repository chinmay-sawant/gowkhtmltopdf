package layout

// fontVariantHasShapingRequest reports whether sty carries a non-normal
// font-variant-ligatures, font-variant-numeric, or font-variant-east-asian
// value. Those keywords map to OpenType tags in appendVariantFeatureTags
// (style_font_feature_props.go: ligatures liga/clig/dlig/hlig/calt, numeric
// lnum/onum/pnum/tnum/frac/afrc/ordn/zero, east-asian jp78/jp83/jp90/jp04/
// smpl/trad/fwid/pwid/ruby). The gate keeps plain text on the allocation-free
// per-rune measure path; featured text goes through shapedSpanAdvance for
// measure and carries the same feature string on its paint op so the PDF
// writer shapes the run the same way.
func fontVariantHasShapingRequest(sty *ResolvedStyle) bool {
	if sty == nil {
		return false
	}

	if sty.FontVariantLigatures != "" && sty.FontVariantLigatures != fontVariantNormal {
		return true
	}

	if sty.FontVariantNumeric != "" && sty.FontVariantNumeric != fontVariantNormal {
		return true
	}

	return sty.FontVariantEastAsian != "" && sty.FontVariantEastAsian != fontVariantNormal
}
