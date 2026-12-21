package pdf

import (
	"bytes"
	"strings"
	"sync"
	"unicode"

	"github.com/go-text/typesetting/di"
	gtfont "github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
)

// gotextFace parses the go-text face once per Font (see Font.gotOnce); the
// package-level sync.Map is gone so derived data lives on and dies with the
// Font it derives from.
//
// ponytail: go-text OT shaping when GSUB available; manual Arabic/RTL fallback otherwise.
var (
	shaperPool = sync.Pool{ //nolint:gochecknoglobals // pooled shapers are immutable after init
		New: func() any { return &shaping.HarfbuzzShaper{} },
	}
	segmenterPool = sync.Pool{ //nolint:gochecknoglobals // pooled segmenters are immutable after init
		New: func() any { return &shaping.Segmenter{} },
	}
)

// shapedRun is the internal result of OpenType shaping for reverse-cmap text.
type shapedRun struct {
	text string // reverse-cmap Unicode when fully mapped; else ""
}

// ShapedRun is the canonical text result consumed by layout-independent
// emitters. Text is shaped once, then Runes and Advances describe that exact
// shaped sequence. Keeping the advance calculation next to shaping prevents
// PDF and raster output from independently walking the pre-shaped source
// string and drifting on ligatures or presentation forms.
type ShapedRun struct {
	Text     string
	Runes    []rune
	Advances []float64 // points at the requested font size, one per Rune
}

// ShapeRun shapes s and computes advances for the resulting run. The returned
// slices are owned by the result and may be retained by the caller.
func ShapeRun(s string, fnt *Font, size float64) ShapedRun {
	return ShapeRunLanguage(s, fnt, size, "")
}

// ShapeRunLanguage is ShapeRun with a font-language-override tag so raster
// output selects the same language-system glyphs as PDF emission.
func ShapeRunLanguage(s string, fnt *Font, size float64, lang string) ShapedRun {
	return ShapeRunWithFeaturesLanguage(s, fnt, size, nil, lang)
}

// ShapeRunWithFeaturesLanguage is ShapeRunLanguage with explicit OpenType
// features (CSS font-feature-settings / font-variant / font-kerning).
func ShapeRunWithFeaturesLanguage(
	s string, fnt *Font, size float64, features []shaping.FontFeature, lang string,
) ShapedRun {
	text := ShapeTextFontWithFeaturesLanguage(s, fnt, features, lang)
	runes := []rune(text)
	advances := make([]float64, len(runes))

	if fnt != nil {
		for i, r := range runes {
			advances[i] = fnt.AdvanceInPoints(r, size)
		}
	}

	return ShapedRun{Text: text, Runes: runes, Advances: advances}
}

// ShapedGlyph is one glyph from OpenType shaping: the glyph id the shaper
// picked, the Unicode the reverse cmap assigns to it (0 when none), the
// shaped advance in points at the requested size, and the rune cluster in
// the source text this glyph came from.
type ShapedGlyph struct {
	GlyphID      uint16
	Rune         rune
	Advance      float64
	ClusterStart int
	ClusterLen   int
}

// shapedMeasureSize is the fixed-point size (64pt in 26.6) glyph advances
// are read at. Reading at one size and scaling keeps subpixel kern and
// ligature deltas that a 1em read would round away. This mirrors the
// Blinkless upstream KerningAdjustment (internal/fonts/kerning.go:42).
const shapedMeasureSize = 64 * 64

// maxShapeRunBytes bounds one shaping run for measure. Longer runs return
// false so callers keep their per-rune advances.
const maxShapeRunBytes = 1 << 20

// ShapeGlyphsWithFeaturesLanguage shapes text on one face and returns the
// shaped glyphs with real shaper advances (GPOS kern, ligature glyph
// advances, substituted glyph advances), not per-rune hmtx advances of the
// reverse-cmap text. False when the face cannot shape or the run is out of
// bounds. Callers gate this to runs with explicit features or a language
// override so plain text keeps the per-rune fast path.
func ShapeGlyphsWithFeaturesLanguage(
	text string, fnt *Font, size float64, features []shaping.FontFeature, lang string,
) ([]ShapedGlyph, bool) {
	feats := mergeFontFeatures(text, features)
	langOverride := shapingLanguageOverride(lang)

	if !canShapeGlyphRun(text, fnt, feats, langOverride) {
		return nil, false
	}

	face, faceOK := fnt.gotextFace()
	if !faceOK {
		return nil, false
	}

	// go-text lazily fills a per-face cmap cache while shaping, so two
	// goroutines shaping with one shared Font race. Serialize per Font.
	fnt.shapeMu.Lock()
	defer fnt.shapeMu.Unlock()

	seg, segOK := segmenterPool.Get().(*shaping.Segmenter)
	if !segOK {
		return nil, false
	}

	defer segmenterPool.Put(seg)

	shaper, shaperOK := shaperPool.Get().(*shaping.HarfbuzzShaper)
	if !shaperOK {
		return nil, false
	}

	defer shaperPool.Put(shaper)

	input := shapingInput([]rune(text), face, feats, langOverride)
	input.Size = shapedMeasureSize
	inputs := seg.Split(input, singleFaceMap{face})
	rev := fnt.reverseCmap()
	glyphs := shapeGlyphsFromInputs(shaper, inputs, face, feats, rev, size, len(text))

	if len(glyphs) == 0 {
		return nil, false
	}

	return glyphs, true
}

// canShapeGlyphRun reports whether the run is in bounds and shaping can
// change it: the face has GSUB/GPOS, explicit features were requested, or a
// language override applies.
func canShapeGlyphRun(
	text string, fnt *Font, feats []shaping.FontFeature, langOverride language.Language,
) bool {
	if text == "" || fnt == nil || len(text) > maxShapeRunBytes {
		return false
	}

	return fnt.hasGSUB() || fnt.hasGPOS() || len(feats) != 0 || langOverride != ""
}

// shapeGlyphsFromInputs shapes every segment input and collects the
// non-empty glyphs with reverse-cmap runes and scaled advances.
func shapeGlyphsFromInputs(
	shaper *shaping.HarfbuzzShaper, inputs []shaping.Input, face *gtfont.Face,
	feats []shaping.FontFeature, rev map[uint16]rune, size float64, textLen int,
) []ShapedGlyph {
	glyphs := make([]ShapedGlyph, 0, textLen)

	for _, inVal := range inputs {
		if inVal.Face == nil {
			inVal.Face = face
		}

		inVal.FontFeatures = feats
		out := shaper.Shape(inVal)

		for _, glyph := range out.Glyphs {
			if glyph.GlyphID == gtfont.EmptyGlyph {
				continue
			}

			gid := uint16(glyph.GlyphID) //nolint:gosec // font cmap ids are uint16; wider ids cannot reverse-map
			glyphs = append(glyphs, ShapedGlyph{
				GlyphID:      gid,
				Rune:         rev[gid],
				Advance:      float64(glyph.Advance) / shapedMeasureSize * size,
				ClusterStart: glyph.TextIndex(),
				ClusterLen:   glyph.RunesCount(),
			})
		}
	}

	return glyphs
}

// ShapedAdvanceWithFeaturesLanguage returns the total shaped advance of
// text on fnt at size, or false when shaping is unavailable.
func ShapedAdvanceWithFeaturesLanguage(
	text string, fnt *Font, size float64, features []shaping.FontFeature, lang string,
) (float64, bool) {
	glyphs, ok := ShapeGlyphsWithFeaturesLanguage(text, fnt, size, features, lang)
	if !ok {
		return 0, false
	}

	var total float64

	for _, g := range glyphs {
		total += g.Advance
	}

	return total, true
}

// ShapedAdvanceSettings is ShapedAdvanceWithFeaturesLanguage with a CSS
// feature-settings string, for layout callers that carry the canonical
// settings string on the style and op.
func ShapedAdvanceSettings(text string, fnt *Font, size float64, featureSettings, lang string) (float64, bool) {
	return ShapedAdvanceWithFeaturesLanguage(
		text, fnt, size, ParseFontFeatureSettings(featureSettings), lang)
}

// ShapeTextFont shapes s for PDF/image emission using OpenType when f has a
// GSUB table and reverse-cmap can map every shaped glyph to Unicode. Otherwise
// it falls back to presentation-form ShapeText.
//
// ponytail: go-text OT shaping when GSUB available; manual Arabic/RTL fallback otherwise.
//
// For CJK / East-Asian punctuation runs, optional OpenType features halt and
// palt are requested via typesetting FontFeatures when the face provides them.
// CSS font-feature-settings can also be passed via ShapeTextFontWithFeatures.
func ShapeTextFont(s string, f *Font) string {
	return ShapeTextFontWithFeatures(s, f, nil)
}

// ShapeTextFontWithFeatures is ShapeTextFont with explicit OpenType feature
// tags. A nil/empty features slice still enables halt/palt for CJK text.
func ShapeTextFontWithFeatures(text string, fnt *Font, features []shaping.FontFeature) string {
	return ShapeTextFontWithFeaturesLanguage(text, fnt, features, "")
}

// ShapeTextFontWithFeaturesLanguage is ShapeTextFontWithFeatures with a CSS
// font-language-override tag. lang is an OpenType language system tag such as
// "TRK"; "" and "normal" keep default shaping. The tag is mapped to BCP47
// before shaping.Input.Language (see shapingLanguageOverride), and a non-empty
// override alone is enough to run the OpenType path.
func ShapeTextFontWithFeaturesLanguage(text string, fnt *Font, features []shaping.FontFeature, lang string) string {
	if text == "" {
		return text
	}

	langOverride := shapingLanguageOverride(lang)
	feats := mergeFontFeatures(text, features)

	needShape := ShapeNeeded(text) || len(feats) > 0 || langOverride != ""
	if !needShape {
		return text
	}

	if run, ok := tryShapeOpenType(text, fnt, feats, langOverride); ok && run.text != "" {
		return run.text
	}

	if ShapeNeeded(text) {
		return ShapeText(text)
	}

	return text
}

// otLanguageTags maps OpenType language system tags to BCP47. go-text picks a
// font's language system from BCP47 (harfbuzz/ot_language_table.go), and
// several raw tags collide with unrelated BCP47 codes when simply lowercased:
// "trk" is Turkic [collection] with no OpenType tag, "rom" is Romany, "csy"
// is Siyin Chin, and "plk", "sky", "srb" are other languages. Mapping first
// selects the intended language system; other tags still flow through
// language.NewLanguage, which lowercases and strips invalid bytes.
var otLanguageTags = map[string]string{ //nolint:gochecknoglobals // immutable tag table
	"TRK": "tr", // Turkish
	"SRB": "sr", // Serbian
	"AZE": "az", // Azerbaijani
	"ROM": "ro", // Romanian
	"HUN": "hu", // Hungarian
	"POL": "pl", // Polish (legacy tag; PLK is the current registry tag)
	"PLK": "pl", // Polish
	"CES": "cs", // Czech (legacy tag; CSY is the current registry tag)
	"CSY": "cs", // Czech
	"SLV": "sl", // Slovenian
	"SKY": "sk", // Slovak
}

// shapingLanguageOverride converts a CSS font-language-override tag into the
// BCP47 language go-text expects. "" and "normal" mean no override; known
// OpenType tags map to their BCP47 language; anything else is canonicalized
// by language.NewLanguage so unknown tags leave language-system selection at
// the font default, matching CSS "unknown language tags have no effect".
func shapingLanguageOverride(tag string) language.Language {
	tag = strings.TrimSpace(tag)
	if tag == "" || strings.EqualFold(tag, "normal") {
		return ""
	}

	if bcp47, ok := otLanguageTags[strings.ToUpper(tag)]; ok {
		return language.NewLanguage(bcp47)
	}

	return language.NewLanguage(tag)
}

func tryShapeOpenType(str string, fnt *Font, features []shaping.FontFeature, lang language.Language) (shapedRun, bool) {
	if fnt == nil {
		return shapedRun{}, false //nolint:exhaustruct // intentional zero-value fields
	}
	// GSUB covers Arabic ligation; halt/palt live in GPOS and are requested via
	// FontFeatures, so allow the OT path when either applies.
	if !fnt.hasGSUB() && len(features) == 0 {
		return shapedRun{}, false //nolint:exhaustruct // intentional zero-value fields
	}

	face, faceOK := fnt.gotextFace()
	if !faceOK {
		return shapedRun{}, false //nolint:exhaustruct // intentional zero-value fields
	}

	rev := fnt.reverseCmap()
	text := []rune(str)

	// go-text lazily fills a per-face cmap cache while shaping, so two
	// goroutines shaping with one shared Font race. Serialize per Font.
	fnt.shapeMu.Lock()
	defer fnt.shapeMu.Unlock()

	seg, segOK := segmenterPool.Get().(*shaping.Segmenter)
	if !segOK {
		return shapedRun{}, false //nolint:exhaustruct // intentional zero-value fields
	}

	defer segmenterPool.Put(seg)

	shaper, shaperOK := shaperPool.Get().(*shaping.HarfbuzzShaper)
	if !shaperOK {
		return shapedRun{}, false //nolint:exhaustruct // intentional zero-value fields
	}

	defer shaperPool.Put(shaper)

	// Size left at zero so we do not import golang.org/x/image. Keep
	// typesetting within the allowlisted direct modules. Glyph IDs are
	// still correct; advances come from our Font hmtx below.
	inputs := seg.Split(shapingInput(text, face, features, lang), singleFaceMap{face})

	outRunes, ok := collectShapedRunes(shaper, inputs, face, features, rev)
	if !ok {
		return shapedRun{}, false //nolint:exhaustruct // intentional zero-value fields
	}

	return shapedRun{text: string(outRunes)}, true
}

// shapingInput builds the segmenter input for one run. Language stays at its
// zero value unless an override was requested, so default shaping is
// unchanged. The segmenter resolves script-appropriate languages afterwards.
func shapingInput(
	text []rune, face *gtfont.Face, features []shaping.FontFeature, lang language.Language,
) shaping.Input {
	input := shaping.Input{ //nolint:exhaustruct // intentional zero-value fields
		Text:         text,
		RunStart:     0,
		RunEnd:       len(text),
		Direction:    di.DirectionLTR,
		Face:         face,
		FontFeatures: features,
	}

	if lang != "" {
		input.Language = lang
	}

	return input
}

// collectShapedRunes shapes the inputs and maps the resulting glyphs back
// to Unicode via the reverse cmap; false when a glyph cannot be mapped.
func collectShapedRunes(
	shaper *shaping.HarfbuzzShaper,
	inputs []shaping.Input,
	face *gtfont.Face,
	features []shaping.FontFeature,
	rev map[uint16]rune,
) ([]rune, bool) {
	totalGlyphsHint := 0
	for _, inVal := range inputs {
		totalGlyphsHint += len(inVal.Text)
	}

	outRunes := make([]rune, 0, totalGlyphsHint)

	for _, inVal := range inputs {
		if inVal.Face == nil {
			inVal.Face = face
		}

		inVal.FontFeatures = features

		out := shaper.Shape(inVal)
		for _, g := range out.Glyphs {
			if g.GlyphID == gtfont.EmptyGlyph {
				continue
			}

			gid := uint16(g.GlyphID) //nolint:gosec // font cmap is uint16; larger ids cannot reverse-map

			r, ok := rev[gid]
			if !ok {
				return nil, false
			}

			outRunes = append(outRunes, r)
		}
	}

	return outRunes, true
}

// ParseFontFeatureSettings parses a CSS font-feature-settings value into
// typesetting FontFeature tags. Only 4-letter OpenType tags are recognized
// (e.g. `"halt" 1, "palt" on`). Unknown junk is skipped.
func ParseFontFeatureSettings(v string) []shaping.FontFeature {
	out := []shaping.FontFeature{}

	for _, part := range splitCSSList(v) {
		part = trimSpace(part)
		if part == "" {
			continue
		}

		tag, val, ok := parseOneFontFeature(part)
		if !ok {
			continue
		}

		out = append(out, shaping.FontFeature{Tag: tag, Value: val})
	}

	return out
}

func mergeFontFeatures(s string, requested []shaping.FontFeature) []shaping.FontFeature {
	if len(requested) > 0 {
		return requested
	}

	return cjkPunctFontFeatures(s)
}

// cjkPunctThreshold is the lowest codepoint of the CJK punctuation/script
// ranges halt/palt targets; runes below it are never CJK.
const cjkPunctThreshold = 0x3000

// cjkPunctFeatures is the shared halt/palt feature list returned by
// cjkPunctFontFeatures; consumers only read it.
var cjkPunctFeatures = []shaping.FontFeature{ //nolint:gochecknoglobals // immutable feature list, never mutated
	{Tag: ot.MustNewTag("halt"), Value: 1},
	{Tag: ot.MustNewTag("palt"), Value: 1},
}

// cjkPunctFontFeatures enables halt/palt for runs that include CJK or
// East-Asian punctuation when CSS did not request features explicitly.
func cjkPunctFontFeatures(s string) []shaping.FontFeature {
	if !textNeedsCJKFeatures(s) {
		return nil
	}

	return cjkPunctFeatures
}

func textNeedsCJKFeatures(s string) bool {
	for _, rVal := range s {
		if rVal < cjkPunctThreshold {
			continue // all CJK/EA-punct ranges start at or above U+3000
		}

		if unicode.In(rVal, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana) {
			return true
		}
		// CJK punctuation / fullwidth forms often targeted by halt/palt.
		if rVal >= 0x3000 && rVal <= 0x303F {
			return true
		}

		if rVal >= 0xFF00 && rVal <= 0xFFEF {
			return true
		}
	}

	return false
}

func splitCSSList(val string) []string {
	var parts []string

	cur := make([]byte, 0, len(val))

	inQ := byte(0)

	for i := range len(val) {
		cnt := val[i]
		if inQ != 0 {
			cur = append(cur, cnt)

			if cnt == inQ {
				inQ = 0
			}

			continue
		}

		if cnt == '"' || cnt == '\'' {
			inQ = cnt
			cur = append(cur, cnt)

			continue
		}

		if cnt == ',' {
			parts = append(parts, string(cur))
			cur = cur[:0]

			continue
		}

		cur = append(cur, cnt)
	}

	if len(cur) > 0 {
		parts = append(parts, string(cur))
	}

	return parts
}

func trimSpace(s string) string {
	return strings.TrimSpace(s)
}

// parseFeatureTag splits an optional quoted tag from the trailing value
// part, mirroring CSS font-feature-settings syntax.
func parseFeatureTag(part string) (string, string, bool) {
	if part[0] == '"' || part[0] == '\'' {
		q := part[0]
		end := -1

		for i := 1; i < len(part); i++ {
			if part[i] == q {
				end = i

				break
			}
		}
		// Quoted 4-letter tag: `"halt"` → indices 0 and 5.
		if end != featureEndTagIdx {
			return "", "", false
		}

		return part[1:end], trimSpace(part[end+1:]), true
	}

	if len(part) < featureTagLen {
		return "", "", false
	}

	return part[:4], trimSpace(part[4:]), true
}

// parseFeatureCount parses a decimal feature value, bounded to uint16 per
// the OpenType feature-value width.
func parseFeatureCount(rest string) (uint32, bool) {
	count := 0

	for _, c := range rest {
		if c < '0' || c > '9' {
			return 0, false
		}

		count = count*decimalBase + int(c-'0')
		if count > maxUint16Val {
			return 0, false
		}
	}

	return uint32(count), true //nolint:gosec // count bounded by maxUint16Val above
}

func parseOneFontFeature(part string) (ot.Tag, uint32, bool) {
	part = trimSpace(part)
	if part == "" {
		return 0, 0, false
	}

	tagStr, rest, ok := parseFeatureTag(part)
	if !ok {
		return 0, 0, false
	}

	val := uint32(1)

	if rest != "" {
		switch rest {
		case "on", "On", "ON":
			val = 1
		case "off", "Off", "OFF":
			val = 0
		default:
			count, ok := parseFeatureCount(rest)
			if !ok {
				return 0, 0, false
			}

			val = count
		}
	}

	return ot.MustNewTag(tagStr), val, true
}

type singleFaceMap struct{ face *gtfont.Face }

func (m singleFaceMap) ResolveFace(rune) *gtfont.Face { return m.face }

func (f *Font) hasGSUB() bool {
	if f == nil {
		return false
	}

	f.ensureParsed()

	_, ok := f.tables["GSUB"]

	return ok
}

func (f *Font) hasGPOS() bool {
	if f == nil {
		return false
	}

	f.ensureParsed()

	_, ok := f.tables["GPOS"]

	return ok
}

// gotextFace parses the go-text face once per Font (see Font.gotOnce); the
// package-level sync.Map is gone so derived data lives on and dies with the
// Font it derives from.
func (f *Font) gotextFace() (*gtfont.Face, bool) {
	if f == nil {
		return nil, false
	}

	f.ensureParsed()

	if len(f.data) == 0 {
		return nil, false
	}

	f.gotOnce.Do(func() {
		if face, err := gtfont.ParseTTF(bytes.NewReader(f.data)); err == nil && face != nil {
			f.gotFace = face
		}
	})

	return f.gotFace, f.gotFace != nil
}

// reverseCmap maps glyph id → preferred Unicode (presentation forms win, and
// equal-priority aliases choose the lowest code point).
// The map is built once from f.cmap (immutable after parse) and cached on
// the Font.
func (f *Font) reverseCmap() map[uint16]rune {
	f.ensureParsed()

	f.revOnce.Do(func() {
		out := make(map[uint16]rune, len(f.cmap))

		for cp, gid := range f.cmap {
			if gid == 0 {
				continue
			}

			rVal := rune(cp)
			if prev, ok := out[gid]; ok {
				rValScore, prevScore := cmapRuneScore(rVal), cmapRuneScore(prev)
				if rValScore < prevScore || (rValScore == prevScore && rVal >= prev) {
					continue
				}
			}

			out[gid] = rVal
		}

		f.rev = out
	})

	return f.rev
}

func cmapRuneScore(r rune) int {
	switch {
	case r >= 0xFE70 && r <= 0xFEFF:
		return arabicFormsB // Arabic presentation forms-B
	case r >= 0xFB50 && r <= 0xFDFF:
		return arabicFormsA // Arabic presentation forms-A
	default:
		return 1
	}
}
