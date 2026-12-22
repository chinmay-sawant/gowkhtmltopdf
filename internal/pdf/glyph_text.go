package pdf

import (
	"maps"
	"slices"
)

// Glyph codes in page content are Unicode code points. This file keeps the two
// places where that is not enough: shaper substitutions that only have a
// private-use code, and characters no font covers.

const (
	privateUseFirst = 0xE000
	privateUseLast  = 0xF8FF
)

func isPrivateUse(r rune) bool { return r >= privateUseFirst && r <= privateUseLast }

// recordSourceRunes remembers the authored character behind every shaped glyph
// that paints as a private-use code, so ToUnicode can give the character back.
// Only one-to-one substitutions qualify.
func (d *Document) recordSourceRunes(fnt *Font, text string, glyphs []ShapedGlyph) {
	if d == nil || !slices.ContainsFunc(glyphs, func(g ShapedGlyph) bool { return isPrivateUse(g.Rune) }) {
		return
	}

	fnt.ensureParsed()

	runes := []rune(text)
	perCluster := map[int]int{}

	for _, glyph := range glyphs {
		perCluster[glyph.ClusterStart]++
	}

	for _, glyph := range glyphs {
		if perCluster[glyph.ClusterStart] != 1 {
			continue
		}

		if source, ok := substitutedSource(glyph, runes); ok {
			d.setSourceRune(fnt.fingerprint, glyph.Rune, source)
		}
	}
}

// substitutedSource returns the single authored rune that a private-use glyph
// replaced.
func substitutedSource(glyph ShapedGlyph, runes []rune) (rune, bool) {
	if !isPrivateUse(glyph.Rune) || glyph.ClusterLen != 1 ||
		glyph.ClusterStart < 0 || glyph.ClusterStart >= len(runes) {
		return 0, false
	}

	source := runes[glyph.ClusterStart]

	return source, !isPrivateUse(source)
}

func (d *Document) setSourceRune(face [32]byte, code, source rune) {
	if d.sourceRunes == nil {
		d.sourceRunes = map[[32]byte]map[rune]rune{}
	}

	if d.sourceRunes[face] == nil {
		d.sourceRunes[face] = map[rune]rune{}
	}

	d.sourceRunes[face][code] = source
}

// noteUncovered records a character that is about to be written as '?'.
func (d *Document) noteUncovered(missing rune) {
	if d == nil {
		return
	}

	if d.uncovered == nil {
		d.uncovered = map[rune]struct{}{}
	}

	d.uncovered[missing] = struct{}{}
}

// UncoveredRunes returns the distinct characters written as '?' because no
// font had a glyph for them, in code point order.
func (d *Document) UncoveredRunes() []rune {
	return slices.Sorted(maps.Keys(d.uncovered))
}

func (d *Document) importGlyphText(src *Document) {
	for face, runes := range src.sourceRunes {
		for code, source := range runes {
			d.setSourceRune(face, code, source)
		}
	}

	for r := range src.uncovered {
		d.noteUncovered(r)
	}
}
