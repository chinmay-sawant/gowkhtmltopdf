//nolint:cyclop,lll,wsl,usetesting // targeted unit tests for Phase 80
package layout

import (
	"context"
	"testing"
)

func TestTextPropsWave3(t *testing.T) {
	t.Parallel()

	ctx := &styleContext{
		ctx:       context.Background(),
		err:       nil,
		work:      0,
		sheets:    nil,
		viewportW: 800,
	}

	s := initialStyle()
	raw := map[string]string{
		textAlignLastProperty:      "center",
		"tab-size":                 "4",
		textWrapModeProperty:       "nowrap",
		textWrapStyleProperty:      balanceKeyword,
		whiteSpaceCollapseProperty: whiteSpacePreserveValue,
		whiteSpaceTrimProperty:     "discard-inner",
		hyphensProperty:            hyphenationManual,
		hyphenateCharacterProperty: "~",
		textJustifyProperty:        interWordKeyword,
		lineBreakProperty:          containValueStrict,
	}
	applyRestProps(&s, raw, ctx, nil)

	if s.TextAlignLast != "center" {
		t.Errorf("expected TextAlignLast 'center', got %q", s.TextAlignLast)
	}
	if s.TabSize != 4 {
		t.Errorf("expected TabSize 4, got %v", s.TabSize)
	}
	if s.TextWrapMode != "nowrap" || s.TextWrapStyle != balanceKeyword {
		t.Errorf("expected text-wrap mode/style nowrap/balance, got mode=%q, style=%q", s.TextWrapMode, s.TextWrapStyle)
	}
	if s.WhiteSpaceCollapse != whiteSpacePreserveValue || s.WhiteSpaceTrim != "discard-inner" {
		t.Errorf("expected white-space collapse/trim preserve/discard-inner, got %q, %q", s.WhiteSpaceCollapse, s.WhiteSpaceTrim)
	}
	if s.Hyphens != hyphenationManual || s.HyphenateCharacter != "~" {
		t.Errorf("expected hyphens manual/~, got %q, %q", s.Hyphens, s.HyphenateCharacter)
	}
	if s.TextJustify != interWordKeyword || s.LineBreak != containValueStrict {
		t.Errorf("expected text-justify inter-word / line-break strict, got %q, %q", s.TextJustify, s.LineBreak)
	}
}

func TestTextDecorationPropsWave3(t *testing.T) {
	t.Parallel()

	ctx := &styleContext{
		ctx:       context.Background(),
		err:       nil,
		work:      0,
		sheets:    nil,
		viewportW: 800,
	}

	s := initialStyle()
	raw := map[string]string{
		textDecorationLineProperty:      cssTextDecorationUnderline,
		textDecorationColorProperty:     "red",
		textDecorationStyleProperty:     "dashed",
		textDecorationThicknessProperty: "2pt",
		textUnderlineOffsetProperty:     "3pt",
		textUnderlinePositionProperty:   RubyPositionUnder,
		"text-shadow":                   "1pt 2pt 3pt blue",
	}
	applyRestProps(&s, raw, ctx, nil)

	if s.TextDecorationLine != cssTextDecorationUnderline || s.TextDecoration != cssTextDecorationUnderline {
		t.Errorf("mismatch on decoration line: line=%q, dec=%q", s.TextDecorationLine, s.TextDecoration)
	}
	if s.TextDecorationColor != [3]float64{1, 0, 0} || !s.TextDecorationColorSet {
		t.Errorf("mismatch on decoration color: color=%v, set=%v", s.TextDecorationColor, s.TextDecorationColorSet)
	}
	if s.TextDecorationStyle != "dashed" || s.TextDecorationThickness != 2 {
		t.Errorf("mismatch on decoration style/thickness: style=%q, th=%v", s.TextDecorationStyle, s.TextDecorationThickness)
	}
	if s.TextUnderlineOffset != 3 || s.TextUnderlinePosition != RubyPositionUnder {
		t.Errorf("mismatch on underline offset/pos: off=%v, pos=%q", s.TextUnderlineOffset, s.TextUnderlinePosition)
	}
	if !s.TextShadowSet || s.TextShadowX != 1 || s.TextShadowY != 2 || s.TextShadowBlur != 3 ||
		s.TextShadowColor != [3]float64{0, 0, 1} {
		t.Errorf("mismatch on text shadow: set=%v, x=%v, y=%v, blur=%v, color=%v",
			s.TextShadowSet, s.TextShadowX, s.TextShadowY, s.TextShadowBlur, s.TextShadowColor)
	}
}

func TestTextEmphasisPropsReachWave3(t *testing.T) {
	t.Parallel()

	ctx := &styleContext{
		ctx:       context.Background(),
		err:       nil,
		work:      0,
		sheets:    nil,
		viewportW: 800,
	}

	s := initialStyle()
	raw := map[string]string{
		"text-emphasis":          "filled dot",
		"text-emphasis-style":    "open sesame",
		"text-emphasis-color":    "#c00",
		"text-emphasis-position": RubyPositionUnder,
		"text-emphasis-skip":     RubyOverhangSpaces,
	}
	applyRestProps(&s, raw, ctx, nil)

	if s.CustomProps["__emph_style"] != "open sesame" {
		t.Errorf("expected __emph_style open sesame, got %q", s.CustomProps["__emph_style"])
	}
	if s.CustomProps["__emph_color"] != "#c00" {
		t.Errorf("expected __emph_color #c00, got %q", s.CustomProps["__emph_color"])
	}
	if s.CustomProps["__emph_position"] != RubyPositionUnder {
		t.Errorf("expected __emph_position under, got %q", s.CustomProps["__emph_position"])
	}
	if s.CustomProps["__emph_skip"] != RubyOverhangSpaces {
		t.Errorf("expected __emph_skip spaces, got %q", s.CustomProps["__emph_skip"])
	}
}
