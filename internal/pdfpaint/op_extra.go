package pdfpaint

import "github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"

// emptyExtra is the shared zero extra for ops that never set a rare payload.
// Writers must detach before mutating so the singleton stays zero.
var emptyExtra = &opExtra{} //nolint:exhaustruct,gochecknoglobals // immutable zero singleton shared by all ops

// opExtra holds display-list payloads that are empty on the report fixture
// (no images, URIs, transforms, or structure tags on typical fill/text/grid
// ops). Embedding it keeps field names (op.URI, op.Image) while the hot Op
// record stays at 256 bytes.
type opExtra struct {
	// FootnoteCall numbers the footnote this text op is the call of, and
	// FootnoteRise is its baseline height below its line top (footnote.go).
	FootnoteCall  int
	FootnoteRise  float64
	URI           string
	Image         []byte
	ImgW, ImgH    int
	Alt           string
	Xform         Matrix2D
	BlendMode     string
	PaintOpacity  float64
	StructElem    *pdf.StructElem
	TextTransform string
	TextLanguage  string
	TextAutospace string
	// FontFeatures is the canonical OpenType feature list string built from
	// font-feature-settings / font-kerning / font-variant-* for the shaper.
	FontFeatures string
	// FontWidth is the CSS font-width percent (100 is normal, 0 means
	// unset and reads as normal). The PDF painter emits it as the Tz
	// horizontal scaling operator so painted glyphs match the scaled
	// measure widths.
	FontWidth  float64
	NoFakeBold bool
	// UprightText marks a vertical run whose glyphs stand upright
	// (paint_upright_text.go).
	UprightText bool
	// VerticalForm reports a rune of an upright run that Font draws with its
	// vertical glyph; nil for other runs.
	VerticalForm func(rune) bool
	// TextStrokeWidth and TextStrokeColor carry the -webkit-text-stroke
	// glyph outline of a text op: width in points, color already resolved
	// against the fill at emit time (text_stroke.go withTextStroke). Zero
	// width means no stroke. The PDF painter emits render mode 2 with
	// this width and a stroking color set to TextStrokeColor.
	TextStrokeWidth float64
	TextStrokeColor [3]float64
	// TextStrokeClear is 1 minus the outline alpha, so 0 is opaque.
	TextStrokeClear float64
	// TextFill carries a fill-image gradient painted through the glyphs of
	// a text op (text_fill_image.go). Nil on ordinary text ops.
	TextFill *TextFill
	// TextClipDX, DY, W, H bound a text op that straddles an overflow clip
	// edge (canvas points, relative to the op so flow shifts carry it).
	// TextClipSet marks them valid; the painter wraps the text in a PDF clip
	// so only the part inside the box shows.
	// TextWordSpacing is the CSS word-spacing in points added after each
	// space; the painter emits it as the PDF Tw operator.
	TextWordSpacing        float64
	TextClipDX, TextClipDY float64
	TextClipW, TextClipH   float64
	TextClipSet            bool
	// ImageRendering is the CSS image-rendering keyword carried on an
	// image op: auto (default, not stored), optimizeQuality, or
	// optimizeSpeed.
	ImageRendering string
	// IsOutline marks CSS outline operations, which paint above descendant
	// content even though ordinary backgrounds and borders paint below it.
	IsOutline bool
	// IsCanvasBackground marks background ops propagated to the canvas
	// from the root element (or the body when the root has none). They
	// paint below negative z-index content, unlike ordinary ancestor
	// backgrounds, which paint above it.
	IsCanvasBackground bool
	// CanvasFill marks the canvas background color, which paint extends over
	// every page (paint_canvas_fill.go).
	CanvasFill bool
	// IsBackdrop marks a backdrop-filter raster.
	IsBackdrop bool
	// BlendGroup is the owning CSS element group (mix-blend-mode or
	// isolation: isolate). GroupMark flags begin/end boundary markers that
	// carry the group without painting.
	BlendGroup *BlendGroup
	GroupMark  uint8
	// StackCtxID and StackCtxParentID stamp the innermost stacking
	// context owning the op and its parent context (0 at page level),
	// set at emit time in cascade_contexts.go. Paint order compares the
	// parent chains so a nested context sorts as a unit under its root.
	StackCtxID       int32
	StackCtxParentID int32
	// PathPoints holds the baked corner-shape outline for a shaped
	// OpFillRect or OpStrokeRect: canvas points (y down, clockwise from
	// the top edge, closed implicitly) tracing the shaped outer edge in
	// place of the radii ellipse. Nil on every round op, which keeps the
	// existing radii path byte-identical. Points are absolute canvas
	// coordinates inside the op rect; pagination fragments and overflow
	// clipping truncate the op rect, and painters clip the outline to
	// that rect when the rect no longer matches the outline bounds.
	PathPoints []CornerShapePoint
	// pathAnchor and glyphBasis carry 3D projection (projection.go).
	pathAnchor *[2]float64
	glyphBasis *[4]float64
	// invisible text is selectable and searchable but paints nothing: it sits
	// over the picture of a filtered group (filter_group.go).
	invisible bool
	// bgFixed carries the background-attachment: fixed template data for
	// one background image op (see background_fixed.go). Nil on every
	// other op; Paint expansion clears it on the per-page clones.
	bgFixed *bgFixedInfo
}

func (op *Op) detachExtra() *opExtra {
	if op.opExtra == nil || op.opExtra == emptyExtra {
		extra := new(opExtra)
		op.opExtra = extra

		return extra
	}

	return op.opExtra
}

func (op Op) detachedExtraCopy() *opExtra {
	if op.opExtra == nil || op.opExtra == emptyExtra {
		return new(opExtra)
	}

	cp := *op.opExtra
	cp.Image = append([]byte(nil), cp.Image...)
	cp.PathPoints = append([]CornerShapePoint(nil), cp.PathPoints...)

	return &cp
}

// setPathPoints stores a baked corner-shape outline on the op, taking
// ownership of points (callers build a fresh pre-sized slice per shaped
// box, or share one immutable outline between the fill and border ops of
// the same box). An empty list clears the payload so the op paints round.
func (op *Op) setPathPoints(points []CornerShapePoint) {
	extra := op.detachExtra()
	if len(points) == 0 {
		extra.PathPoints = nil

		return
	}

	extra.PathPoints = points
}

// PathPointsValue returns the baked corner-shape outline for a shaped
// fill/stroke op, if any. The returned list belongs to the display list
// and must not be modified.
func (op Op) PathPointsValue() ([]CornerShapePoint, bool) {
	if op.opExtra == nil || len(op.opExtra.PathPoints) == 0 {
		return nil, false
	}

	return op.opExtra.PathPoints, true
}

func (op *Op) bindEmptyExtra() {
	if op.opExtra == nil {
		op.opExtra = emptyExtra
	}
}

func (op *Op) setOutline() {
	op.detachExtra().IsOutline = true
}

func (op *Op) isOutline() bool {
	return op != nil && op.opExtra != nil && op.opExtra.IsOutline
}

// BindEmptyExtra points a nil extra at the shared zero extra so readers in
// other packages can load BlendMode, Xform, and Image without panicking.
//
//nolint:stylecheck // Op methods already mix op/paintOp receivers
func (op *Op) BindEmptyExtra() { op.bindEmptyExtra() }

func (op *Op) setURI(uri string) {
	if uri == "" {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().URI = ""

		return
	}

	op.detachExtra().URI = uri
}

// SetURI writes the link target, allocating a unique extra if needed.
func (op *Op) SetURI(uri string) { op.setURI(uri) }

// SetBlendMode writes the CSS blend mode, allocating a unique extra if needed.
func (op *Op) SetBlendMode(mode string) { op.setBlendMode(mode) }

// SetXform writes the baked CSS transform and marks it set.
func (op *Op) SetXform(matrix Matrix2D) {
	op.setXform(matrix)
	op.XformSet = true
}

// SetTextTransform writes the CSS text-transform, allocating a unique extra if needed.
func (op *Op) SetTextTransform(value string) { op.setTextTransform(value) }

// SetTextLanguage writes the CSS font-language-override tag, allocating a
// unique extra if needed. Empty and "normal" mean no shaping override.
func (op *Op) SetTextLanguage(value string) { op.setTextLanguage(value) }

// TextLanguage returns the op's OpenType language override, or "" when the op
// carries none. Ops that never bound an extra read as no override.
func (op Op) TextLanguage() string {
	if op.opExtra == nil {
		return ""
	}

	return op.opExtra.TextLanguage
}

// SetFontFeatures writes the OpenType feature list string for shaping.
func (op *Op) SetFontFeatures(value string) { op.setFontFeatures(value) }

// FontFeatures returns the op's OpenType feature settings string, or "" when
// the op carries none.
func (op Op) FontFeatures() string {
	if op.opExtra == nil {
		return ""
	}

	return op.opExtra.FontFeatures
}

// FontWidthPercent returns the CSS font-width percent carried by a text
// op. Ops that never set it read as 100 (normal width).
func (op Op) FontWidthPercent() float64 {
	if op.opExtra == nil || op.opExtra.FontWidth <= 0 {
		return percentScaleFactor
	}

	return op.opExtra.FontWidth
}

// SetFontWidthPercent writes the CSS font-width percent, allocating a
// unique extra if needed. Values at or below zero and 100 clear the field.
func (op *Op) SetFontWidthPercent(value float64) { op.setFontWidthPercent(value) }

// TextAutospace returns the text-autospace value carried by a text op.
func (op Op) TextAutospace() string {
	if op.opExtra == nil {
		return ""
	}

	return op.opExtra.TextAutospace
}

// SetPaintOpacity writes element opacity, allocating a unique extra if needed.
func (op *Op) SetPaintOpacity(value float64) { op.setPaintOpacity(value) }

// Clone returns a copy whose extra payload does not alias op.
func (op Op) Clone() Op {
	op.opExtra = op.detachedExtraCopy()

	return op
}

func (op *Op) setImage(data []byte, width, height int, alt string) {
	extra := op.detachExtra()
	extra.Image = data
	extra.ImgW = width
	extra.ImgH = height
	extra.Alt = alt
}

func (op *Op) setBlendMode(mode string) {
	if mode == "" || mode == blendNormal {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().BlendMode = mode

		return
	}

	op.detachExtra().BlendMode = mode
}

func (op *Op) setTextTransform(value string) {
	if value == "" || value == textTransformNone {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().TextTransform = value

		return
	}

	op.detachExtra().TextTransform = value
}

func (op *Op) setTextLanguage(value string) {
	if value == fontVariantNormal {
		value = ""
	}

	if value == "" {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().TextLanguage = ""

		return
	}

	op.detachExtra().TextLanguage = value
}

func (op *Op) setFontFeatures(value string) {
	if value == "" {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().FontFeatures = ""

		return
	}

	op.detachExtra().FontFeatures = value
}

func (op *Op) setFontWidthPercent(value float64) {
	if value <= 0 || value == 100 {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().FontWidth = 0

		return
	}

	op.detachExtra().FontWidth = value
}

func (op *Op) setPaintOpacity(value float64) {
	if value <= 0 || value >= 1 {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().PaintOpacity = 0

		return
	}

	op.detachExtra().PaintOpacity = value
}

func (op *Op) setXform(matrix Matrix2D) {
	op.detachExtra().Xform = matrix
}

func (op *Op) setStructElem(elem *pdf.StructElem) {
	if elem == nil {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().StructElem = nil

		return
	}

	op.detachExtra().StructElem = elem
}

// withImageRendering records the image-rendering keyword on an image
// op. auto is the default and is not stored.
func (op Op) withImageRendering(keyword string) Op {
	if keyword == "" || keyword == imageRenderingAuto {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.ImageRendering = keyword
	op.opExtra = extra

	return op
}

// ImageRendering returns the image-rendering keyword of an image op:
// auto, optimizeQuality, or optimizeSpeed.
func (op Op) ImageRendering() string {
	if op.opExtra == nil || op.opExtra.ImageRendering == "" {
		return imageRenderingAuto
	}

	return op.opExtra.ImageRendering
}

func (op Op) withImage(data []byte, width, height int, alt string) Op {
	extra := op.detachedExtraCopy()
	extra.Image = data
	extra.ImgW = width
	extra.ImgH = height
	extra.Alt = alt
	op.opExtra = extra

	return op
}

func (op Op) withTextAutospace(value string) Op {
	if value == "" || value == textAutospaceNone {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.TextAutospace = value
	op.opExtra = extra

	return op
}

// decorateTextOp attaches language, OpenType features, and synthesis gates
// shared by every OpText emit site.

func cloneOpExtra(src *opExtra) *opExtra {
	if src == nil || src == emptyExtra {
		return src
	}

	cp := *src
	cp.Image = append([]byte(nil), src.Image...)
	cp.PathPoints = append([]CornerShapePoint(nil), src.PathPoints...)
	cp.StructElem = nil

	return &cp
}

// textClip returns the canvas rectangle a text op is cut to, if one is set.
func (op Op) textClip() (float64, float64, float64, float64, bool) {
	if op.opExtra == nil || !op.opExtra.TextClipSet {
		return 0, 0, 0, 0, false
	}

	return op.X + op.opExtra.TextClipDX, op.Y + op.opExtra.TextClipDY, op.opExtra.TextClipW, op.opExtra.TextClipH, true
}

func (op Op) withWordSpacing(points float64) Op {
	if points == 0 {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.TextWordSpacing = points
	op.opExtra = extra

	return op
}

// textWordSpacing returns the op's word spacing in points, 0 when unset.
func (op Op) textWordSpacing() float64 {
	if op.opExtra == nil {
		return 0
	}

	return op.opExtra.TextWordSpacing
}

func (op *Op) footnoteCall() (int, float64) {
	if op.opExtra == nil {
		return 0, 0
	}

	return op.opExtra.FootnoteCall, op.opExtra.FootnoteRise
}
