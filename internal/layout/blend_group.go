package layout

import (
	"image"
	_ "image/gif"  // register GIF decoder for mask raster decode
	_ "image/jpeg" // register JPEG decoder for mask raster decode
	_ "image/png"  // register PNG decoder for mask raster decode

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const (
	alpha16MaxValue = 65535
)

// GroupMark values flag display-list operations that only delimit a blend
// group. A position:sticky or pagination pass may deactivate a marker's Kind,
// so painters must test the mark, not the op kind.
const (
	// groupMarkBegin precedes the first operation of a grouped element.
	groupMarkBegin uint8 = 1
	// groupMarkEnd follows the last operation of a grouped element.
	groupMarkEnd uint8 = 2
)

// BlendGroup describes one element compositing group created by
// mix-blend-mode or isolation: isolate. Every operation painted inside the
// group carries a pointer to it. PDF and PNG painters buffer those operations
// and composite the group once, which is the element-group semantics the CSS
// compositing model requires.
//
// Parent chains nested groups: an inner group's operations are buffered
// inside the enclosing group's buffer, so siblings in different groups never
// blend with each other's backdrop.
type BlendGroup struct {
	// ID is the stable creation-order identity of the group. Nested groups
	// have increasing IDs; tests use it to check nesting.
	ID int
	// Mode is the CSS mix-blend-mode, "" or "normal" when the element only
	// declared isolation: isolate.
	Mode string
	// Isolate marks a group whose initial backdrop is transparent. HTML
	// stacking contexts are always isolated groups (CSS Compositing 3.2), so
	// engine-created groups set this true.
	Isolate bool
	// Parent is the enclosing group, nil at the page root.
	Parent *BlendGroup
	// BackdropFilter is the computed CSS backdrop-filter list the host
	// applies to the backdrop behind the group (upstream Blinkless
	// blend_group.go:32). Empty or "none" means no backdrop effect. The
	// local painter proves blur/saturate through a filtered backdrop
	// raster op (backdrop_filter.go), not through this field alone.
	BackdropFilter string
	// Mask is the element's pre-composited CSS mask raster
	// (phase 101.5), or nil when the element declared no usable
	// mask. The PDF painter applies it as an ExtGState /SMask on
	// the composited group form; nil keeps the plain group end.
	// Mirrors the Mask carrier on Blinkless blend groups
	// (upstream mask_paint.go maskDescriptor/resolveMaskLayer).
	Mask *pdf.SoftMask
	// maskSpec is the deferred placement state built at pushZ time
	// (mask_place.go). popZ consumes it with the used border box
	// and clears it; nil means placement already happened or the
	// element carries no mask.
	maskSpec *maskPlacementSpec
	// maskBorderSpec is the deferred mask-border group state built at
	// pushZ time (mask_border_group.go). popZ consumes it the same way;
	// nil means the element takes the frame-cell mask-border paint.
	maskBorderSpec *maskBorderGroupSpec
	// maskRect is the element border box in canvas coordinates
	// [x0 y0 x1 y1], recorded when the mask was placed. The zero
	// value keeps the legacy page placement in the soft-mask
	// writer; a placed group converts it to PDF space at paint.
	maskRect [4]float64
}

// IsGroupBegin reports whether the operation opens a blend group.
func (op *Op) IsGroupBegin() bool {
	return op.GroupBoundary() == groupMarkBegin
}

// IsGroupEnd reports whether the operation closes a blend group.
func (op *Op) IsGroupEnd() bool {
	return op.GroupBoundary() == groupMarkEnd
}

// Group returns the operation's owning blend group, nil when the operation
// carries no payload or belongs to no group. Nil-safe: hand-built display
// lists never bound the shared empty extra.
func (op *Op) Group() *BlendGroup {
	if op == nil || op.opExtra == nil {
		return nil
	}

	return op.opExtra.BlendGroup
}

// GroupBoundary returns groupMarkBegin or groupMarkEnd for a group marker and
// 0 for paint operations. Nil-safe like Group.
func (op *Op) GroupBoundary() uint8 {
	if op == nil || op.opExtra == nil {
		return 0
	}

	return op.opExtra.GroupMark
}

// SetBlendGroup points the operation at the element group that owns it.
// Operations outside any group keep a nil group and paint directly.
func (op *Op) SetBlendGroup(group *BlendGroup) {
	if group == nil {
		return
	}

	op.setBlendGroup(group)
}

func (op *Op) setBlendGroup(group *BlendGroup) {
	if group == nil {
		return
	}

	if op.opExtra != nil && op.opExtra != emptyExtra && op.opExtra.BlendGroup == group {
		return
	}

	op.detachExtra().BlendGroup = group
}

func (op *Op) setGroupMark(group *BlendGroup, mark uint8) {
	extra := op.detachExtra()
	extra.BlendGroup = group
	extra.GroupMark = mark
}

// softMaskForStyle builds the group's CSS mask raster from the
// element style, or nil when the style carries no usable mask.
// The empty/none fast path returns before any layer split, map
// lookup, or decode work, so unmasked elements allocate nothing
// here (maskImageEnabled mirrors that guard internally too).
//
// It also returns the deferred placement spec (mask_place.go):
// pushZ runs before the used border box exists, so the returned
// mask is the fallback raster (placed when the style size is
// definite, legacy intrinsic-stretch otherwise) and popZ replaces
// it with the placed raster once the border box is known. Each
// decoded pixel is pre-sampled to a gray alpha by maskSampleAlpha
// under its layer mode (un-premultiplied first, since color.Color
// RGBA values are premultiplied) and folded across layers by
// composeMaskAlphas under each layer composite. A missing,
// undecodable, or none layer samples as fully transparent.
func (e *engine) softMaskForStyle(style ResolvedStyle) (*pdf.SoftMask, *maskPlacementSpec) {
	spec := e.maskSpecForStyle(style)
	if spec == nil {
		return nil, nil
	}

	return e.maskFallback(spec), spec
}

// maskLayerSample samples one decoded layer at canvas point (x, y),
// nearest-neighbour scaled from the layer's own raster. A nil image
// (missing or undecodable layer) samples fully transparent.
func maskLayerSample(img image.Image, mode string, posX, posY, canvasW, canvasH int) float64 {
	if img == nil {
		return 0
	}

	bounds := img.Bounds()
	srcX := bounds.Min.X + min(bounds.Dx()-1, posX*bounds.Dx()/max(canvasW, 1))
	srcY := bounds.Min.Y + min(bounds.Dy()-1, posY*bounds.Dy()/max(canvasH, 1))

	red, green, blue, alpha := img.At(srcX, srcY).RGBA()
	if alpha == 0 {
		return 0
	}

	// RGBA() values are alpha-premultiplied; divide the alpha back
	// out so maskSampleAlpha sees straight 0..1 channels (it
	// re-applies alpha in the luminance branch).
	unpremultiply := func(channel uint32) float64 {
		return clampMaskAlpha(float64(channel) / float64(alpha))
	}

	return maskSampleAlpha(mode, unpremultiply(red), unpremultiply(green),
		unpremultiply(blue), float64(alpha)/alpha16MaxValue)
}
