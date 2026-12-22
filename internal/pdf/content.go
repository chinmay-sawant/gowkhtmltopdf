package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"

	"github.com/go-text/typesetting/shaping"
)

// errContentNoDocument rejects a transparency group on a Content that was
// built without a Document: the form needs document-scoped object numbers.
var errContentNoDocument = errors.New("pdf: content has no document")

// fontState is the active-font tracking saved across a q/Q pair: Q restores
// the PDF text state, so the tracked font must be restored with it or a
// later redundant SetFont could be skipped against a stale value.
type fontState struct {
	name string
	size float64
}

// Content builds a page content stream. Every emitted operator is recorded
// as a string; fonts and images used are registered for the page /Resources.
type Content struct {
	buf         bytes.Buffer
	fontUses    map[string]string // resource name -> font object ref (allocated at finalize)
	fontFiles   map[string]*Font  // resource name -> parsed font (embedded)
	curFont     string            // active font from last SetFont
	curSize     float64           // active font size from last SetFont
	curLatin1   *[4]uint64        // cached Latin-1 rune bitset for curFont
	fontStack   []fontState       // active font before each open Save
	imageUses   map[string]string // resource name -> image or form XObject ref
	imageRefs   map[string]*imageResource
	imageDedup  map[imageDedupKey]*imageResource
	opacity     float64            // 0 disables the shared /opacity state
	alphaUses   map[string]float64 // group-buffer resource name -> /CA //ca value
	strokeUses  map[string]float64 // alphaUses names whose /CA differs from /ca
	blendUses   map[string]string  // resource name -> PDF blend mode name
	softMasks   map[string]objRef  // sm resource name -> soft-mask /G form ref (lazy)
	softMaskSeq int                // next sm resource suffix
	markedDepth int                // tracks nesting of BDC/EMC blocks
	formSeq     int                // next Fm form resource suffix
	doc         *Document
}

type imageResource struct {
	ref      objRef // indirect object ref (allocated in AddJPEGImage/AddPNGImage)
	smaskRef objRef // optional soft-mask XObject ref for alpha PNGs
	dedupKey imageDedupKey
	hasKey   bool
	width    int
	height   int
}

type imageDedupKey struct {
	digest    [32]byte
	grayscale bool
	// interpolate: 0 omit, 1 false, 2 true (image-rendering).
	interpolate uint8
}

var pdfBlendModes = map[string]string{ //nolint:gochecknoglobals // immutable CSS-to-PDF mode mapping
	"multiply":    "Multiply",
	"screen":      "Screen",
	"overlay":     "Overlay",
	"darken":      "Darken",
	"lighten":     "Lighten",
	"color-dodge": "ColorDodge",
	"color-burn":  "ColorBurn",
	"hard-light":  "HardLight",
	"soft-light":  "SoftLight",
	"difference":  "Difference",
	"exclusion":   "Exclusion",
	"hue":         "Hue",
	"saturation":  "Saturation",
	"color":       "Color",
	"luminosity":  "Luminosity",
}

const fontRuneInitialCapacity = 32

// NewContent creates an empty content stream builder. Image and blend maps
// stay nil until the first image or blend operator is emitted so text-only
// pages avoid four empty map allocations each.
func NewContent() *Content {
	return &Content{ //nolint:exhaustruct // intentional zero-value fields
		fontUses:  map[string]string{},
		fontFiles: map[string]*Font{},
	}
}

// Bytes returns the raw (uncompressed) content stream.
func (c *Content) Bytes() []byte { return c.buf.Bytes() }

// Doc returns the parent document of this content stream (nil when none).
func (c *Content) Doc() *Document { return c.doc }

// Grow reserves content-stream capacity up front so per-page buffers do not
// reallocate geometrically while a dense op list is painted.
func (c *Content) Grow(n int) { c.buf.Grow(n) }

// releaseBuffer drops the raw content-stream buffer after the page's PDF
// stream object has been materialized. Replacing the whole bytes.Buffer value
// releases the backing array; it does not zero or reuse the array, so a page
// object that aliases the raw slice (compression off) keeps its bytes. After
// release, Bytes returns an empty slice. The content was already serialized,
// so it must not be painted again; a finalize retry is refused through
// Document.finalizeErr instead of silently writing an empty stream.
func (c *Content) releaseBuffer() { c.buf = bytes.Buffer{} }

const (
	pdfNumFastScale = 1000
	pdfNumFastMax   = 1e9
	pdfNumIntLimit  = 1e15
	pdfNumHalfGuard = 0.499999
	pdfNumTens      = 10
	pdfNumHundreds  = 100
	latin1WordShift = 6
	latin1BitMask   = 63
)

func appendPDFNum(dst []byte, val float64) []byte {
	if val == float64(int(val)) && val >= -pdfNumIntLimit && val <= pdfNumIntLimit {
		return strconv.AppendInt(dst, int64(int(val)), pdfNumBase)
	}

	if fastDst, handled := appendPDFNumFast(dst, val); handled {
		return fastDst
	}

	const float64Bits = 64

	dst = strconv.AppendFloat(dst, val, 'f', pdfFloatPrec, float64Bits)
	for len(dst) > 0 && dst[len(dst)-1] == '0' {
		dst = dst[:len(dst)-1]
	}

	if len(dst) > 0 && dst[len(dst)-1] == '.' {
		dst = dst[:len(dst)-1]
	}

	return dst
}

func appendPDFNumFast(dst []byte, val float64) ([]byte, bool) {
	if val <= -pdfNumFastMax || val >= pdfNumFastMax {
		return dst, false
	}

	scaled := val * pdfNumFastScale
	rounded := math.RoundToEven(scaled)

	diff := scaled - rounded
	if diff < 0 {
		diff = -diff
	}

	// Fall back near exact half-thousandths so binary-float rounding
	// stays identical to strconv.AppendFloat.
	if diff >= pdfNumHalfGuard {
		return dst, false
	}

	return appendPDFScaledInt(dst, int64(rounded)), true
}

func appendPDFScaledInt(dst []byte, scaledVal int64) []byte {
	if scaledVal == 0 {
		return append(dst, '0')
	}

	if scaledVal < 0 {
		dst = append(dst, '-')
		scaledVal = -scaledVal
	}

	whole := scaledVal / pdfNumFastScale
	frac := scaledVal % pdfNumFastScale
	dst = strconv.AppendInt(dst, whole, pdfNumBase)

	if frac == 0 {
		return dst
	}

	dst = append(dst, '.')
	digit1 := byte('0' + frac/pdfNumHundreds)
	digit2 := byte('0' + (frac/pdfNumTens)%pdfNumTens)
	digit3 := byte('0' + frac%pdfNumTens)

	if digit3 != '0' {
		return append(dst, digit1, digit2, digit3)
	}

	if digit2 != '0' {
		return append(dst, digit1, digit2)
	}

	return append(dst, digit1)
}

// writePDFNums appends a short numeric operator directly into the content
// buffer. Keeping formatting on the stack avoids the temporary strings that
// fmt.Sprintf and num used to create for every path and text coordinate.
func (c *Content) writePDFNums(suffix string, count int, num1, num2, num3, num4, num5, num6 float64) {
	out := c.buf.AvailableBuffer()
	out = appendPDFNum(out, num1)

	if count > 1 {
		out = append(out, ' ')
		out = appendPDFNum(out, num2)
	}

	if count > pointComponents {
		out = append(out, ' ')
		out = appendPDFNum(out, num3)
	}

	if count > numArgsMin3 {
		out = append(out, ' ')
		out = appendPDFNum(out, num4)
	}

	if count > numArgsMin4 {
		out = append(out, ' ')
		out = appendPDFNum(out, num5)
	}

	if count > numArgsMin5 {
		out = append(out, ' ')
		out = appendPDFNum(out, num6)
	}

	out = append(out, suffix...)
	_, _ = c.buf.Write(out)
}

// cloneContent returns a copy of c that paints the same operators. Resource
// maps are copied rather than aliased: a duplicated page may add a resource
// after cloning and must not mutate the source page's resource dictionary.
// The parsed fonts themselves are immutable, so their pointers remain shared.
// A fresh bytes.Buffer is used because Buffer values must not be copied after
// use.
func cloneContent(cur *Content) *Content {
	imageRefs := cloneImageMap(cur.imageRefs)
	ncVal := &Content{ //nolint:exhaustruct // intentional zero-value fields
		fontUses:    cloneStringMap(cur.fontUses),
		fontFiles:   cloneFontMap(cur.fontFiles),
		curFont:     cur.curFont,
		curSize:     cur.curSize,
		fontStack:   append([]fontState(nil), cur.fontStack...),
		imageUses:   cloneStringMap(cur.imageUses),
		imageRefs:   imageRefs,
		imageDedup:  cloneImageDedupMap(cur.imageDedup, imageRefs),
		opacity:     cur.opacity,
		alphaUses:   maps.Clone(cur.alphaUses),
		strokeUses:  maps.Clone(cur.strokeUses),
		blendUses:   cloneStringMap(cur.blendUses),
		softMasks:   maps.Clone(cur.softMasks),
		softMaskSeq: cur.softMaskSeq,
		markedDepth: cur.markedDepth,
		formSeq:     cur.formSeq,
		doc:         cur.doc,
	}
	ncVal.buf.Write(cur.buf.Bytes())

	return ncVal
}

func cloneStringMap(src map[string]string) map[string]string {
	return maps.Clone(src)
}

func cloneFontMap(src map[string]*Font) map[string]*Font {
	return maps.Clone(src)
}

func cloneImageMap(src map[string]*imageResource) map[string]*imageResource {
	if len(src) == 0 {
		return nil
	}

	dst := make(map[string]*imageResource, len(src))

	for name, res := range src {
		if res == nil {
			dst[name] = nil

			continue
		}

		cloned := *res
		dst[name] = &cloned
	}

	return dst
}

func cloneImageDedupMap(
	src map[imageDedupKey]*imageResource,
	refs map[string]*imageResource,
) map[imageDedupKey]*imageResource {
	if len(src) == 0 {
		return nil
	}

	dst := make(map[imageDedupKey]*imageResource, len(src))

	for key, resource := range src {
		for _, cloned := range refs {
			if resource != nil && cloned != nil && resource.ref == cloned.ref {
				resource = cloned

				break
			}
		}

		dst[key] = resource
	}

	return dst
}

// graphics state

// Save restores the graphics state stack.
func (c *Content) Save() {
	c.fontStack = append(c.fontStack, fontState{name: c.curFont, size: c.curSize})
	c.buf.WriteString("q\n")
}

// Restore pops the graphics state stack.
func (c *Content) Restore() {
	if n := len(c.fontStack); n > 0 {
		prev := c.fontStack[n-1]
		c.fontStack = c.fontStack[:n-1]
		c.curFont = prev.name
		c.curSize = prev.size
		c.curLatin1 = nil
	}

	c.buf.WriteString("Q\n")
}

// SetFillColor sets the fill color (RGB, 0..1); grayscale is applied at this
// paint-time seam, which is what Document.SetGrayscale promises today.
func (c *Content) SetFillColor(red, green, blue float64) {
	if c.doc != nil && c.doc.grayscale {
		v := lumaR*red + lumaG*green + lumaB*blue // Rec.601 luma
		red, green, blue = v, v, v
	}

	c.writePDFNums(" rg\n", rgbComponents, red, green, blue, 0, 0, 0)
}

// SetStrokeColor sets the stroke color (RGB, 0..1); grayscale is applied at
// this paint-time seam, same fold as SetFillColor.
func (c *Content) SetStrokeColor(red, green, blue float64) {
	if c.doc != nil && c.doc.grayscale {
		v := lumaR*red + lumaG*green + lumaB*blue // Rec.601 luma
		red, green, blue = v, v, v
	}

	c.writePDFNums(" RG\n", rgbComponents, red, green, blue, 0, 0, 0)
}

// SetLineWidth sets the stroked line width in points.
func (c *Content) SetLineWidth(w float64) {
	c.writePDFNums(" w\n", 1, w, 0, 0, 0, 0, 0)
}

// SetLineCap selects the PDF stroke cap style (0 butt, 1 round, 2 square).
func (c *Content) SetLineCap(style int) {
	c.writePDFNums(" J\n", 1, float64(style), 0, 0, 0, 0, 0)
}

// SetOpacity sets the fill/stroke opacity (0..1); 0 resets to opaque.
func (c *Content) SetOpacity(opacity float64) {
	if opacity >= 1 || opacity <= 0 {
		c.opacity = 0

		return
	}

	c.opacity = opacity
	c.buf.WriteString("/opacity gs\n")
}

// SetBlendMode selects a PDF transparency blend mode for subsequent painting.
// The caller normally brackets this with Save and Restore so the mode applies
// to one display-list operation.
//
//nolint:wsl // resource initialization and registration stay adjacent
func (c *Content) SetBlendMode(mode string) {
	pdfName, ok := pdfBlendModes[strings.ToLower(strings.TrimSpace(mode))]
	if !ok || pdfName == "Normal" {
		return
	}

	resourceName := "bm" + pdfName
	if c.blendUses == nil {
		c.blendUses = map[string]string{}
	}
	c.blendUses[resourceName] = pdfName
	c.buf.WriteString("/")
	c.buf.WriteString(resourceName)
	c.buf.WriteString(" gs\n")
}

// SetGroupOpacity sets fill/stroke alpha for a transparency group buffer.
// Unlike SetOpacity, every distinct value gets its own ExtGState resource:
// one group stream paints many elements whose alphas differ, and a single
// /opacity entry would make every reference use the last value written.
func (c *Content) SetGroupOpacity(opacity float64) {
	if opacity >= 1 || opacity <= 0 {
		return
	}

	if c.alphaUses == nil {
		c.alphaUses = map[string]float64{}
	}

	resourceName := "opa" + alphaResourceSuffix(opacity)
	c.alphaUses[resourceName] = opacity
	c.buf.WriteString("/")
	c.buf.WriteString(resourceName)
	c.buf.WriteString(" gs\n")
}

// alphaResourceSuffix turns an opacity into a stable resource-name suffix:
// 0.5 becomes 0_5.
func alphaResourceSuffix(opacity float64) string {
	suffix := strings.ReplaceAll(num(opacity), ".", "_")

	return strings.ReplaceAll(suffix, "-", "n")
}

// BeginTransparencyGroup starts an isolated CSS element group. Operators
// written to the returned Content stay buffered until EndTransparencyGroup
// registers the buffer as a Form XObject and paints it once into the receiver
// (the form dict and stream are written at finalize; see pendingForm). Groups
// nest: a child group's Content becomes a resource of its parent group, so
// siblings in different groups never share a backdrop.
func (c *Content) BeginTransparencyGroup() *Content {
	child := NewContent()
	child.doc = c.doc

	return child
}

// EndTransparencyGroup finalizes group as an isolated transparency Form
// XObject and paints it into c using blendMode ("" or "normal" composites
// with source-over). bbox is the form bounding box in page points.
//
// The form's dict and stream are materialized later (Document.finalizeForms)
// because its /Resources need the document-wide font subset union. Building
// them here would embed a font from an empty rune set and render every glyph
// inside the form as .notdef; deferring also lets a form reference the same
// embedded font objects as the page.
//
// The form carries /Group /S /Transparency /I true because HTML stacking
// contexts are isolated groups (CSS Compositing 3.2); its /Resources include
// the fonts, images, nested forms, and ExtGStates the buffered operators
// actually used.
func (c *Content) EndTransparencyGroup(group *Content, blendMode string, bbox [4]float64) error {
	return c.endTransparencyGroup(group, blendMode, bbox, "")
}

// endTransparencyGroup is the shared form-end path. When softMaskName
// is non-empty it is applied with gs immediately after Save, so the
// masked variant wraps the blend-mode gs and the form Do in one
// q ... Q pair. The empty name keeps the original emission order.
func (c *Content) endTransparencyGroup(group *Content, blendMode string, bbox [4]float64, softMaskName string) error {
	if c == nil || group == nil {
		return nil
	}

	if c.doc == nil {
		return errContentNoDocument
	}

	ref := c.doc.newObject()
	c.doc.pendingForms = append(c.doc.pendingForms, pendingForm{ref: ref, content: group, bbox: bbox})

	name := c.uniqueFormName()
	c.imageUses[name] = ref.String()

	c.Save()

	if softMaskName != "" {
		c.buf.WriteString("/")
		c.buf.WriteString(softMaskName)
		c.buf.WriteString(" gs\n")
	}

	if pdfName, ok := pdfBlendModes[strings.ToLower(strings.TrimSpace(blendMode))]; ok && pdfName != "Normal" {
		c.SetBlendMode(blendMode)
	}

	c.buf.WriteString("/")
	c.buf.WriteString(name)
	c.buf.WriteString(" Do\n")
	c.Restore()

	return nil
}

// pendingForm is one buffered transparency-group Form XObject. Its reference
// and invoking Do operator are written during paint; its dict, stream, and
// /Resources wait for Document.finalizeForms, which runs after the
// document-wide font rune union exists.
type pendingForm struct {
	ref     objRef
	content *Content
	bbox    [4]float64
}

// formBBox renders a form XObject /BBox array.
func formBBox(bbox [4]float64) string {
	return "[" + num(bbox[0]) + " " + num(bbox[1]) + " " + num(bbox[2]) + " " + num(bbox[3]) + "]"
}

// uniqueFormName returns the next free Fm resource name on this content
// stream. Forms share the /XObject namespace with images.
func (c *Content) uniqueFormName() string {
	if c.imageUses == nil {
		c.imageUses = map[string]string{}
	}

	for {
		name := "Fm" + strconv.Itoa(c.formSeq)
		c.formSeq++

		if _, exists := c.imageUses[name]; !exists {
			return name
		}
	}
}

// paths

// MoveTo begins a new subpath at (x, y).
func (c *Content) MoveTo(x, y float64) {
	c.writePDFNums(" m\n", pointComponents, x, y, 0, 0, 0, 0)
}

// LineTo appends a line segment to (x, y).
func (c *Content) LineTo(x, y float64) {
	c.writePDFNums(" l\n", pointComponents, x, y, 0, 0, 0, 0)
}

// CurveTo appends a cubic Bézier segment to the current path.
func (c *Content) CurveTo(x1, y1, x2, y2, x3, y3 float64) {
	c.writePDFNums(" c\n", curveComponents, x1, y1, x2, y2, x3, y3)
}

// Rect appends a rectangle to the current path.
func (c *Content) Rect(x, y, w, h float64) {
	c.writePDFNums(" re\n", rectComponents, x, y, w, h, 0, 0)
}

// Fill paints the current path with the fill color.
func (c *Content) Fill() { c.buf.WriteString("f\n") }

// Stroke strokes the current path.
func (c *Content) Stroke() { c.buf.WriteString("S\n") }

// Clip sets the current path as the clipping region (non-zero winding).
func (c *Content) Clip() { c.buf.WriteString("W n\n") }

// coordinates

// Transform appends a 6-element matrix to the CTM.
func (c *Content) Transform(a, b, c2, d, e, f float64) {
	c.writePDFNums(" cm\n", matrixComponents, a, b, c2, d, e, f)
}

// text

// SetFont selects a registered font resource by name and size.
func (c *Content) SetFont(name string, size float64) {
	if name == c.curFont && size == c.curSize {
		return
	}

	c.curFont = name
	c.curSize = size

	if c.doc != nil {
		c.curLatin1 = c.doc.fontLatin1Bitset(name)
	} else {
		c.curLatin1 = nil
	}

	_ = c.buf.WriteByte('/')
	c.buf.WriteString(name)
	_ = c.buf.WriteByte(' ')
	c.writePDFNums(" Tf\n", 1, size, 0, 0, 0, 0, 0)
}

// UseEmbeddedFont registers a parsed TTF under a resource name. Runes drawn
// with this font are subset-embedded into the PDF.
func (c *Content) UseEmbeddedFont(name string, f *Font) {
	c.fontFiles[name] = f
	if c.doc != nil && f != nil {
		c.doc.recordFontFace(name, f)
	}

	if c.fontUses[name] == "" {
		c.fontUses[name] = ""
	}
}

// BeginText starts a text object.
func (c *Content) BeginText() { c.buf.WriteString("BT\n") }

// EndText ends a text object.
func (c *Content) EndText() { c.buf.WriteString("ET\n") }

// TextAt sets the text position.
func (c *Content) TextAt(x, y float64) {
	c.writePDFNums(" Td\n", pointComponents, x, y, 0, 0, 0, 0)
}

// TextMatrix sets the text matrix via Tm (a b c d e f).
func (c *Content) TextMatrix(a, b, cc, d, e, f float64) {
	c.writePDFNums(" Tm\n", matrixComponents, a, b, cc, d, e, f)
}

// TextLeading sets the leading for TL/T*.
func (c *Content) TextLeading(leading float64) {
	c.writePDFNums(" TL\n", 1, leading, 0, 0, 0, 0, 0)
}

// SetCharSpacing sets the character spacing for the active text object.
func (c *Content) SetCharSpacing(spacing float64) {
	c.writePDFNums(" Tc\n", 1, spacing, 0, 0, 0, 0, 0)
}

// SetWordSpacing sets the word spacing (Tw) for the active text object. PDF
// applies it to single-byte code 32 only, so composite fonts ignore it.
func (c *Content) SetWordSpacing(spacing float64) {
	c.writePDFNums(" Tw\n", 1, spacing, 0, 0, 0, 0, 0)
}

// SetHorizontalScaling sets the horizontal scaling percent for the active
// text object (Tz). 100 is the PDF default; callers that scale one run
// must restore 100 after it, since Tz is text state and persists.
func (c *Content) SetHorizontalScaling(percent float64) {
	if percent <= 0 {
		return
	}

	c.writePDFNums(" Tz\n", 1, percent, 0, 0, 0, 0, 0)
}

// TextNextLine moves to the next line (TL).
func (c *Content) TextNextLine() { c.buf.WriteString("T*\n") }

// TextRenderMode sets the text rendering mode (0 = fill, 2 = fill + stroke).
// Mode 2 with a small line width yields a fake bold.
func (c *Content) TextRenderMode(mode int) {
	c.buf.WriteString(strconv.Itoa(mode))
	c.buf.WriteString(" Tr\n")
}

// textRun is one contiguous simple-or-Type0 segment of a shown string.
type textRun struct {
	s     string
	type0 bool
}

// TextShow draws a string in the current font, recording its runes for the
// subsetter. Mixed CJK+Latin is split: Unicode glyphs the face provides go
// through Type0; Latin that the face lacks (typical for CJK fallback fonts)
// is drawn with an embedded Liberation fallback so ASCII does not become tofu.
func (c *Content) TextShow(text string) {
	c.TextShowLanguage(text, "")
}

// TextShowLanguage is TextShow with a font-language-override tag. lang is an
// OpenType language system tag such as "TRK"; "" keeps default shaping.
func (c *Content) TextShowLanguage(text, lang string) {
	c.TextShowLanguageFeatures(text, lang, "")
}

// TextShowLanguageFeatures is TextShowLanguage with a CSS font-feature-settings
// value (also used for font-variant / font-kerning OT tags). Empty features
// keep the default shaping path, including CJK halt/palt auto features.
func (c *Content) TextShowLanguageFeatures(text, lang, featureSettings string) {
	feats := ParseFontFeatureSettings(featureSettings)
	hasFeats := len(feats) > 0

	if isPureASCIIText(text, lang, hasFeats) {
		c.textShowSimple(text)

		return
	}

	fnt := c.fontFiles[c.curFont]

	if c.emitShapedText(text, fnt, feats, lang, hasFeats) {
		return
	}

	// PDF emission needs the shaped text only. ShapeRun also computes per-rune
	// advances for the raster adapter, which is unnecessary here and creates
	// two slices for every text operator.
	text = ShapeTextFontWithFeaturesLanguage(text, fnt, feats, lang)

	if fnt == nil || !c.textNeedsType0(text) {
		c.textShowSimple(text)

		return
	}

	c.emitTextRuns(splitType0Runs(text, fnt))

	base := strings.TrimSuffix(c.curFont, "_u")
	if c.curFont != base {
		c.SetFont(base, c.curSize)
	}
}

// isPureASCIIText reports whether shaping cannot change the text: pure-ASCII
// text is untouched by shaping (no RTL/combining/CJK features) and never
// needs Type0, so the caller goes straight to the simple emitter. A language
// override or explicit OpenType feature opts back in: GSUB/GPOS may rewrite
// even ASCII runs.
func isPureASCIIText(text, lang string, hasFeats bool) bool {
	if lang != "" || hasFeats {
		return false
	}

	for idx := range len(text) {
		if text[idx] > asciiMax {
			return false
		}
	}

	return true
}

// emitShapedText tries the shaped glyph paths for a featured or
// language-tagged run. Featured runs emit shaped glyphs with TJ adjustments
// so painted positions match the shaped measure advances (kern pairs,
// numeric substitutions). Glyphs that cannot round-trip (a ligature or
// substituted glyph with no reverse-cmap rune) still carry shaped advances,
// so the source forms paint with TJ adjustments and following glyphs land
// at the shaped positions instead of the default advances. It reports
// false when neither path applies, leaving the caller on the string path.
func (c *Content) emitShapedText(
	text string, fnt *Font, feats []shaping.FontFeature, lang string, hasFeats bool,
) bool {
	if !(hasFeats || lang != "") || fnt == nil {
		return false
	}

	if c.emitShapedGlyphs(text, fnt, feats, lang) {
		return true
	}

	return c.emitShapedAdvanceFallback(text, fnt, feats, lang)
}

// shapedTJAdjustmentDue reports whether a glyph adjustment is worth
// emitting in a TJ array: a final adjustment only moves something when
// another group follows in the same text object (trailing).
func shapedTJAdjustmentDue(idx, glyphCount int, trailing bool, adj float64) bool {
	return (idx+1 < glyphCount || trailing) && shapedTJWorth(adj)
}

// shapedTJWorth reports whether a TJ adjustment exceeds shaping
// quantization noise (see shapedTJMin).
func shapedTJWorth(adj float64) bool {
	return adj > shapedTJMin || adj < -shapedTJMin
}

// emitShapedGlyphGroups paints same-mode glyph groups in order. Consecutive
// glyphs with the same simple/Type0 mode form one group; trailing reports
// that another group follows, for the last glyph adjustment of the group.
func (c *Content) emitShapedGlyphGroups(glyphs []ShapedGlyph, adjs []float64, base string) {
	for start := 0; start < len(glyphs); {
		type0 := shapedGlyphType0(glyphs[start].Rune)
		end := start + 1

		for end < len(glyphs) && shapedGlyphType0(glyphs[end].Rune) == type0 {
			end++
		}

		c.emitShapedGlyphGroup(glyphs[start:end], adjs[start:end], type0, base, end < len(glyphs))
		start = end
	}
}

// shapedTJMin is the smallest TJ adjustment (PDF thousandths of an em)
// worth emitting. Smaller deltas are below shaping quantization noise.
const shapedTJMin = 0.01

// emitShapedGlyphs paints text from real shaped glyphs. Consecutive
// glyphs with the same simple/Type0 mode form one run; a run whose shaped
// advances differ from the emitted runes' default advances goes out as a
// TJ array with per-glyph adjustments, otherwise as the usual Tj string.
// It reports false when any glyph cannot round-trip through the reverse
// cmap (no Unicode for the glyph, or a rune the face lacks), leaving the
// caller on the existing string path. A multi-rune cluster whose glyph
// does have a reverse-cmap rune (the ffi ligature at U+FB03 on DejaVu)
// emits that rune, matching the string path glyph for glyph; only the
// TJ adjustments are added. The painted glyph for a substituted advance
// (tabular numerals) is the reverse-cmap glyph; the TJ adjustment
// carries the shaped advance.
func (c *Content) emitShapedGlyphs(text string, fnt *Font, feats []shaping.FontFeature, lang string) bool {
	if c.curSize <= 0 || text == "" {
		return false
	}

	glyphs, glyphsOK := ShapeGlyphsWithFeaturesLanguage(text, fnt, c.curSize, feats, lang)
	if !glyphsOK {
		return false
	}

	adjs, adjsOK := shapedGlyphAdjustments(glyphs, fnt, c.curSize)
	if !adjsOK {
		return false
	}

	base := strings.TrimSuffix(c.curFont, "_u")

	c.doc.recordSourceRunes(fnt, text, glyphs)
	c.emitShapedGlyphGroups(glyphs, adjs, base)

	if c.curFont != base {
		c.SetFont(base, c.curSize)
	}

	return true
}

// shapedGlyphAdjustments builds the per-glyph TJ adjustments for shaped
// glyphs: default advance minus shaped advance, in PDF thousandths of an
// em. It reports false when any glyph cannot round-trip through the
// reverse cmap (no Unicode, a negative advance, or a rune the face lacks).
func shapedGlyphAdjustments(glyphs []ShapedGlyph, fnt *Font, size float64) ([]float64, bool) {
	adjs := make([]float64, len(glyphs))

	for idx, glyph := range glyphs {
		if glyph.Rune == 0 || glyph.Advance < 0 || fnt.GlyphID(glyph.Rune) == 0 {
			return nil, false
		}

		adjs[idx] = (fnt.AdvanceInPoints(glyph.Rune, size) - glyph.Advance) * pdfUnitsPerEm / size
	}

	return adjs, true
}

// shapedGlyphType0 reports whether a rune needs the Type0 path, mirroring
// textNeedsType0 for a single rune.
func shapedGlyphType0(r rune) bool {
	if r > maxLatin1Code {
		r = winAnsiFold(r)
	}

	return r > maxLatin1Code
}

// syntheticSourceGlyphs builds one painted glyph per source rune at its
// default advance. Only the painted fields matter here; cluster fields
// stay zero. It reports false when a source rune is missing from the face.
func syntheticSourceGlyphs(runes []rune, fnt *Font, size float64) ([]ShapedGlyph, bool) {
	synthetic := make([]ShapedGlyph, len(runes))

	for idx, sourceRune := range runes {
		if fnt.GlyphID(sourceRune) == 0 {
			return nil, false
		}

		synthetic[idx] = ShapedGlyph{
			GlyphID:      0,
			Rune:         sourceRune,
			Advance:      fnt.AdvanceInPoints(sourceRune, size),
			ClusterStart: 0,
			ClusterLen:   0,
		}
	}

	return synthetic, true
}

// shapedClusterAdjustments builds the per-rune TJ adjustments for the
// advance fallback: each shaped glyph's adjustment lands on the last rune
// of its cluster. It reports false when the shaped glyphs do not partition
// the source runes in order, or when no adjustment is worth emitting.
func shapedClusterAdjustments(glyphs, synthetic []ShapedGlyph, size float64) ([]float64, bool) {
	adjs := make([]float64, len(synthetic))
	want := 0
	worth := false

	for _, glyph := range glyphs {
		if glyph.ClusterStart != want || glyph.ClusterLen < 1 || glyph.Advance < 0 ||
			want+glyph.ClusterLen > len(synthetic) {
			return nil, false
		}

		var clusterDefault float64

		for idx := want; idx < want+glyph.ClusterLen; idx++ {
			clusterDefault += synthetic[idx].Advance
		}

		adj := (clusterDefault - glyph.Advance) * pdfUnitsPerEm / size
		adjs[want+glyph.ClusterLen-1] = adj

		if shapedTJWorth(adj) {
			worth = true
		}

		want += glyph.ClusterLen
	}

	if want != len(synthetic) || !worth {
		return nil, false
	}

	return adjs, true
}

// emitShapedAdvanceFallback paints the source forms when a shaped glyph
// has no reverse-cmap rune (a substituted tabular or slashed-zero digit,
// a full-width kana form, or a ligature glyph the face does not encode).
// The substituted glyph form cannot reach the page through the
// reverse-cmap string path, so the source glyphs paint and a TJ
// adjustment on the last rune of each cluster carries the difference
// between the cluster default advances and the shaped glyph advance.
// Following glyphs then start at the shaped positions measure used.
// It reports false when the shaped glyphs do not partition the source
// runes in order, when a source rune is missing from the face, or when
// no adjustment is worth emitting.
func (c *Content) emitShapedAdvanceFallback(text string, fnt *Font, feats []shaping.FontFeature, lang string) bool {
	if c.curSize <= 0 || text == "" {
		return false
	}

	glyphs, glyphsOK := ShapeGlyphsWithFeaturesLanguage(text, fnt, c.curSize, feats, lang)
	if !glyphsOK {
		return false
	}

	runes := []rune(text)

	synthetic, syntheticOK := syntheticSourceGlyphs(runes, fnt, c.curSize)
	if !syntheticOK {
		return false
	}

	adjs, adjsOK := shapedClusterAdjustments(glyphs, synthetic, c.curSize)
	if !adjsOK {
		return false
	}

	base := strings.TrimSuffix(c.curFont, "_u")

	c.emitShapedGlyphGroups(synthetic, adjs, base)

	if c.curFont != base {
		c.SetFont(base, c.curSize)
	}

	return true
}

// emitShapedGlyphGroup paints one same-mode glyph group, as Tj when no
// adjustment is worth emitting and as TJ otherwise. trailing reports
// that another group follows in the same text object, so the last
// glyph adjustment shifts that group's first glyph and must emit.
func (c *Content) emitShapedGlyphGroup(glyphs []ShapedGlyph, adjs []float64, type0 bool, base string, trailing bool) {
	needsTJ := false

	for _, adj := range adjs {
		if adj > shapedTJMin || adj < -shapedTJMin {
			needsTJ = true

			break
		}
	}

	if type0 {
		if c.curFont != base && c.curFont != base+"_u" {
			c.SetFont(base, c.curSize)
		}

		if !needsTJ {
			c.textShowType0(shapedGlyphString(glyphs))

			return
		}

		c.textShowType0TJ(glyphs, adjs, trailing)

		return
	}

	name := c.runFallbackFont(base, shapedGlyphString(glyphs))

	if c.curFont != name {
		c.SetFont(name, c.curSize)
	}

	if !needsTJ {
		c.textShowSimple(shapedGlyphString(glyphs))

		return
	}

	c.textShowSimpleTJ(glyphs, adjs, trailing)
}

func shapedGlyphString(glyphs []ShapedGlyph) string {
	var out strings.Builder

	for _, g := range glyphs {
		out.WriteRune(g.Rune)
	}

	return out.String()
}

// textShowSimpleTJ paints glyphs as one TJ array on the simple font.
// A TJ number adjusts the advance of the glyph before it, so each
// glyph's adjustment follows its own string. trailing also emits the
// last glyph adjustment when another group follows in the same text
// object; a final adjustment alone would move nothing.
func (c *Content) textShowSimpleTJ(glyphs []ShapedGlyph, adjs []float64, trailing bool) {
	out := c.buf.AvailableBuffer()
	out = append(out, '[', ' ')

	for idx, glyph := range glyphs {
		encoded := glyph.Rune
		if encoded > maxLatin1Code {
			encoded = winAnsiFold(encoded)
		}

		if encoded > maxLatin1Code {
			c.doc.noteUncovered(glyph.Rune)

			encoded = '?'
		}

		c.recordFontRune(c.curFont, encoded)

		out = append(out, '(')
		out = appendPDFLiteralByte(out, byte(encoded))
		out = append(out, ')', ' ')

		if shapedTJAdjustmentDue(idx, len(glyphs), trailing, adjs[idx]) {
			out = appendPDFNum(out, adjs[idx])
			out = append(out, ' ')
		}
	}

	out = append(out, ']', ' ', 'T', 'J', '\n')
	_, _ = c.buf.Write(out)
}

// textShowType0TJ paints glyphs as one TJ array on the Type0 font.
func (c *Content) textShowType0TJ(glyphs []ShapedGlyph, adjs []float64, trailing bool) {
	base := strings.TrimSuffix(c.curFont, "_u")
	uname := base + "_u"

	if f := c.fontFiles[base]; f != nil {
		c.UseEmbeddedFont(uname, f)
	} else if f := c.fontFiles[c.curFont]; f != nil && c.curFont == uname {
		c.UseEmbeddedFont(uname, f)
	}

	if c.curFont != uname {
		c.SetFont(uname, c.curSize)
	}

	out := c.buf.AvailableBuffer()
	out = append(out, '[', ' ')

	for idx, glyph := range glyphs {
		rVal := glyph.Rune
		if rVal > maxBMPCode {
			c.doc.noteUncovered(rVal)
			rVal = '?'
		}

		c.recordFontRune(uname, rVal)

		out = append(out, '<')
		out = appendHex4(out, rVal)
		out = append(out, '>', ' ')

		if shapedTJAdjustmentDue(idx, len(glyphs), trailing, adjs[idx]) {
			out = appendPDFNum(out, adjs[idx])
			out = append(out, ' ')
		}
	}

	out = append(out, ']', ' ', 'T', 'J', '\n')
	_, _ = c.buf.Write(out)
}

// splitType0Runs breaks s into simple vs Type0 segments. Type0 is used only
// for non-Latin-1 runes the face actually provides (see TextShow). Missing
// Latin glyphs on a CJK face fall back to Liberation; missing non-Latin
// glyphs stay on the simple path (folded to '?' at show time) so Write does
// not fail building an empty Type0 cmap (fixture-61 line-break katakana on
// Liberation).
func splitType0Runs(text string, fnt *Font) []textRun {
	var runs []textRun

	var buf strings.Builder

	mode := -1 // -1 unset, 0 simple, 1 type0
	flush := func() {
		if buf.Len() == 0 {
			return
		}

		runs = append(runs, textRun{s: buf.String(), type0: mode == 1})
		buf.Reset()
	}

	for _, rVal := range text {
		has := fnt != nil && fnt.GlyphID(rVal) != 0

		next := 0

		switch {
		case rVal > maxLatin1Code && has:
			next = 1
		case rVal > maxLatin1Code:
			next = 0 // face lacks glyph → simple/'?' not empty Type0
		case !has:
			next = 0 // missing Latin on CJK face → Liberation
		}

		if mode < 0 {
			mode = next
		} else if next != mode {
			flush()

			mode = next
		}

		buf.WriteRune(rVal)
	}

	flush()

	return runs
}

// emitTextRuns paints each run, keeping the caller's face as the Type0
// source. Latin fallback may switch curFont to FL; Type0 must still subset
// the original Unicode face, not FL_u.
func (c *Content) emitTextRuns(runs []textRun) {
	base := strings.TrimSuffix(c.curFont, "_u")
	size := c.curSize

	for _, runVal := range runs {
		if runVal.type0 {
			if c.curFont != base && c.curFont != base+"_u" {
				c.SetFont(base, size)
			}

			c.textShowType0(runVal.s)

			continue
		}

		name := c.runFallbackFont(base, runVal.s)

		if c.curFont != name {
			c.SetFont(name, size)
		}

		c.textShowSimple(runVal.s)
	}
}

// runFallbackFont picks the Liberation fallback when the base face lacks a
// glyph in the run.
func (c *Content) runFallbackFont(base, s string) string {
	if face := c.fontFiles[base]; face != nil {
		for _, r := range s {
			if face.GlyphID(r) == 0 {
				return c.ensureLatinFallback()
			}
		}
	}

	return base
}

func (c *Content) ensureLatinFallback() string {
	const name = "FL"
	if c.fontFiles[name] != nil {
		return name
	}

	lf, err := DefaultFont()
	if err != nil || lf == nil {
		return c.curFont
	}

	c.UseEmbeddedFont(name, lf)

	return name
}

const (
	asciiMax    = 0x7F
	octalBase   = 8
	byteShift   = 8
	nibbleMask  = 0xf
	nibbleShift = 4
	hiByteShift = 12
)

// appendPDFLiteralByte appends cur as one PDF literal-string byte, escaping
// parens/backslashes and emitting octal escapes for control bytes.
func appendPDFLiteralByte(dst []byte, cur byte) []byte {
	switch {
	case cur == '(' || cur == ')' || cur == '\\':
		return append(dst, '\\', cur)
	case cur < 32 || cur > 126:
		return append(dst, '\\', '0'+cur/64, '0'+(cur/octalBase)%octalBase, '0'+cur%octalBase)
	default:
		return append(dst, cur)
	}
}

// appendPDFString appends s as a PDF literal string, folding code points
// above U+00FF via PDFDocEncoding (with '?' fallback).
func appendPDFString(dst []byte, s string) []byte {
	dst = append(dst, '(')

	for _, rVal := range s {
		if rVal > maxLatin1Code {
			rVal = pdfDocEncodingFold(rVal)
		}

		if rVal > maxLatin1Code {
			rVal = '?'
		}

		dst = appendPDFLiteralByte(dst, byte(rVal))
	}

	return append(dst, ')')
}

// appendHex4 appends rVal as a zero-padded 4-digit uppercase hex number.
func appendHex4(dst []byte, rVal rune) []byte {
	const hexDigits = "0123456789ABCDEF"

	return append(dst,
		hexDigits[rVal>>hiByteShift],
		hexDigits[(rVal>>byteShift)&nibbleMask],
		hexDigits[(rVal>>nibbleShift)&nibbleMask],
		hexDigits[rVal&nibbleMask],
	)
}

// appendHex2 appends b as a zero-padded 2-digit uppercase hex number.
func appendHex2(dst []byte, b byte) []byte {
	const hexDigits = "0123456789ABCDEF"

	return append(dst, hexDigits[b>>nibbleShift], hexDigits[b&nibbleMask])
}

// textShowSimple appends str as a Latin-1 literal string, folding and
// escaping in the same pass that records the used runes for subsetting.
func (c *Content) textShowSimple(str string) {
	out := c.buf.AvailableBuffer()
	out = append(out, '(')

	bits := c.curLatin1
	if bits == nil && c.doc != nil {
		bits = c.doc.fontLatin1Bitset(c.curFont)
		c.curLatin1 = bits
	}

	for _, rVal := range str {
		if rVal > maxLatin1Code {
			folded := winAnsiFold(rVal)
			if folded > maxLatin1Code {
				c.doc.noteUncovered(rVal)

				folded = '?'
			}

			rVal = folded
		}

		if bits != nil {
			code := uint(rVal)
			bits[code>>latin1WordShift] |= 1 << (code & latin1BitMask)
		}

		out = appendPDFLiteralByte(out, byte(rVal))
	}

	out = append(out, ')', ' ', 'T', 'j', '\n')
	_, _ = c.buf.Write(out)
}

func (c *Content) textNeedsType0(s string) bool {
	if _, ok := c.fontFiles[c.curFont]; !ok {
		return false
	}

	for _, r := range s {
		if r > maxLatin1Code {
			r = winAnsiFold(r)
		}

		if r > maxLatin1Code {
			return true
		}
	}

	return false
}

func (c *Content) textShowType0(str string) {
	base := strings.TrimSuffix(c.curFont, "_u")
	uname := base + "_u"

	if f := c.fontFiles[base]; f != nil {
		c.UseEmbeddedFont(uname, f)
	} else if f := c.fontFiles[c.curFont]; f != nil && c.curFont == uname {
		c.UseEmbeddedFont(uname, f)
	}

	if c.curFont != uname {
		c.SetFont(uname, c.curSize)
	}

	// Hex CIDs are the Unicode code points themselves (Identity-H), so the
	// recording pass and the hex pass can be one walk.
	out := c.buf.AvailableBuffer()
	out = append(out, '<')

	for _, rVal := range str {
		if rVal > maxBMPCode {
			c.doc.noteUncovered(rVal)
			rVal = '?'
		}

		c.recordFontRune(uname, rVal)
		out = appendHex4(out, rVal)
	}

	out = append(out, '>', ' ', 'T', 'j', '\n')
	_, _ = c.buf.Write(out)
}

func (c *Content) recordFontRune(name string, rVal rune) {
	if c.doc == nil {
		return
	}

	if rVal >= 0 && rVal <= maxLatin1Code {
		bits := c.doc.fontLatin1Bitset(name)
		code := uint(rVal)
		bits[code>>latin1WordShift] |= 1 << (code & latin1BitMask)

		return
	}

	if c.doc.fontRuneSet == nil {
		c.doc.fontRuneSet = make(map[string]map[rune]struct{})
	}

	used := c.doc.fontRuneSet[name]
	if used == nil {
		used = make(map[rune]struct{}, fontRuneInitialCapacity)
		c.doc.fontRuneSet[name] = used
	}

	used[rVal] = struct{}{}
}

// resources

// fonts returns the map of font resource name to object ref, allocating the
// font objects and their dicts lazily. Embedded fonts are subset for the
// runes used on this content. A font whose subset fails the page: text
// that names a missing /Resources entry renders invisible, so the error is
// propagated instead of dropped.
func (c *Content) fonts() (map[string]string, error) {
	for _, name := range sortedStringKeys(c.fontUses) {
		face, ok := c.fontFiles[name]
		if !ok || face == nil {
			if c.doc != nil && c.doc.policy.IsCompliant() {
				return nil, fmt.Errorf("%w: %s (required by %s)", errFontNotEmbedded, name, c.doc.policy.CanonicalProfile())
			}

			delete(c.fontUses, name)

			continue
		}

		// Subset from the document-wide rune union when the document has
		// been finalized (unionFontRunes): one subset per font, shared by
		// every page, instead of a near-identical subset per page.
		used := c.doc.fontRunesFor(name, face)

		ref, err := c.doc.ensureFont(face, name, used)
		if err != nil {
			return nil, fmt.Errorf("embed font %s: %w", name, err)
		}

		c.fontUses[name] = ref.String()
	}

	return c.fontUses, nil
}

// imageResources returns the map of image resource name to object ref.
// JPEG/PNG paths allocate the XObject eagerly in AddJPEGImage/AddPNGImage.
func (c *Content) imageResources() map[string]string {
	return c.imageUses
}

// extGStateHint is the starting capacity for one page's ExtGState dict.
const extGStateHint = 64

// extGState returns the ExtGState dict for the page resources ("" when none).
//
//nolint:wsl // resource sorting and serialization stay together for deterministic output
func (c *Content) extGState() string {
	if c.opacity <= 0 && len(c.blendUses) == 0 && len(c.alphaUses) == 0 && len(c.softMasks) == 0 {
		return ""
	}

	out := make([]byte, 0, extGStateHint)
	out = append(out, "/ExtGState << "...)
	sep := ""

	if c.opacity > 0 {
		out = append(out, sep...)
		sep = " "
		out = append(out, "/opacity << /CA "...)
		out = appendPDFNum(out, c.opacity)
		out = append(out, " /ca "...)
		out = appendPDFNum(out, c.opacity)
		out = append(out, " >>"...)
	}

	out, sep = c.appendBlendExtGStates(out, sep)

	alphaNames := sortedStringKeys(c.alphaUses)
	for _, resourceName := range alphaNames {
		alpha := c.alphaUses[resourceName]
		strokeAlpha, separate := c.strokeUses[resourceName]
		if !separate {
			strokeAlpha = alpha
		}
		out = append(out, sep...)
		sep = " "
		out = append(out, '/')
		out = append(out, resourceName...)
		out = append(out, " << /CA "...)
		out = appendPDFNum(out, strokeAlpha)
		out = append(out, " /ca "...)
		out = appendPDFNum(out, alpha)
		out = append(out, " >>"...)
	}

	softMaskNames := sortedStringKeys(c.softMasks)
	for _, resourceName := range softMaskNames {
		out = append(out, sep...)
		sep = " "
		out = append(out, '/')
		out = append(out, resourceName...)
		out = append(out, " << /Type /ExtGState /SMask << /Type /Mask /S /Alpha /G "...)
		out = append(out, c.softMasks[resourceName].String()...)
		out = append(out, " >> >>"...)
	}

	out = append(out, " >>"...)

	return string(out)
}

// appendBlendExtGStates appends the sorted blend-mode ExtGState entries
// to out, threading the separator between entries.
func (c *Content) appendBlendExtGStates(out []byte, sep string) ([]byte, string) {
	resources := sortedStringKeys(c.blendUses)

	for _, resourceName := range resources {
		out = append(out, sep...)
		sep = " "

		out = append(out, '/')
		out = append(out, resourceName...)
		out = append(out, " << /BM /"...)
		out = append(out, c.blendUses[resourceName]...)
		out = append(out, " >>"...)
	}

	return out, sep
}

// BeginMarkedContent begins a marked-content sequence with a structure tag and MCID.
func (c *Content) BeginMarkedContent(tag string, mcid int) {
	tag = strings.TrimPrefix(tag, "/")
	c.markedDepth++
	c.buf.WriteString("/")
	c.buf.WriteString(tag)
	c.buf.WriteString(" << /MCID ")
	c.buf.WriteString(strconv.Itoa(mcid))
	c.buf.WriteString(" >> BDC\n")
}

// EndMarkedContent ends the active marked-content sequence.
func (c *Content) EndMarkedContent() {
	if c.markedDepth > 0 {
		c.markedDepth--
	}

	c.buf.WriteString("EMC\n")
}

// BeginArtifact begins an artifact marked-content sequence (e.g. "Pagination").
// When artifactType is empty, a bare /Artifact BDC sequence is written.
func (c *Content) BeginArtifact(artifactType string) {
	artifactType = strings.TrimPrefix(artifactType, "/")
	c.markedDepth++

	if artifactType != "" {
		c.buf.WriteString("/Artifact << /Type /")
		c.buf.WriteString(artifactType)
		c.buf.WriteString(" >> BDC\n")
	} else {
		c.buf.WriteString("/Artifact BDC\n")
	}
}

// EndArtifact ends an artifact marked-content sequence.
func (c *Content) EndArtifact() {
	if c.markedDepth > 0 {
		c.markedDepth--
	}

	c.buf.WriteString("EMC\n")
}

// MarkedDepth returns the current nesting depth of marked-content blocks.
func (c *Content) MarkedDepth() int {
	return c.markedDepth
}
