package layout

import (
	"bytes"
	"image"
	_ "image/gif"  // register GIF decoder for mask raster decode
	_ "image/jpeg" // register JPEG decoder for mask raster decode
	_ "image/png"  // register PNG decoder for mask raster decode

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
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
// Layers come from resolveMaskLayers (cached image fetches);
// each decoded pixel is pre-sampled to a gray alpha by
// maskSampleAlpha under its layer mode (un-premultiplied first,
// since color.Color RGBA values are premultiplied) and folded
// across layers by composeMaskAlphas under each layer composite.
// A missing, undecodable, or none layer samples as fully
// transparent; a gradient layer has no local rasterizer, so the
// whole mask falls back to nil and the element paints unmasked,
// exactly as before this writer landed. When no layer decodes,
// the raster is a 1x1 transparent pixel: the element is masked
// out and conversion still terminates.
func (e *engine) softMaskForStyle(style ResolvedStyle) *pdf.SoftMask {
	if !maskImageEnabled(style.MaskImage) {
		return nil
	}

	values := maskStyleValues{ //nolint:exhaustruct // longhand carrier snapshot
		MaskImage:     style.MaskImage,
		MaskMode:      style.MaskMode,
		MaskComposite: style.MaskComposite,
		MaskPosition:  style.MaskPosition,
		MaskRepeat:    style.MaskRepeat,
		MaskSize:      style.MaskSize,
		MaskOrigin:    style.MaskOrigin,
		MaskClip:      style.MaskClip,
		MaskType:      style.MaskType,
	}

	layers := e.resolveMaskLayers(values)
	if len(layers) == 0 {
		return nil
	}

	decoded := make([]image.Image, len(layers))
	width, height := 0, 0

	for idx, layer := range layers {
		if isGradientFunc(layer.Source) {
			return nil
		}

		if len(layer.Data) == 0 {
			continue
		}

		img, _, err := image.Decode(bytes.NewReader(layer.Data))
		if err != nil {
			continue
		}

		decoded[idx] = img

		if bounds := img.Bounds(); bounds.Dx() > width || bounds.Dy() > height {
			width = max(width, bounds.Dx())
			height = max(height, bounds.Dy())
		}
	}

	if width <= 0 || height <= 0 {
		width, height = 1, 1
	}

	gray := make([]byte, width*height)
	samples := make([]float64, len(layers))
	composites := make([]string, len(layers))

	for idx, layer := range layers {
		// The cascade may store a -webkit- Porter-Duff spelling
		// (source-in, source-over, ...) verbatim when the prefixed
		// property name is normalized before the handler sees it;
		// map it to the standard keyword composeMaskAlpha knows.
		if mapped, ok := maskCompositeKeyword(layer.Composite); ok {
			composites[idx] = mapped
		} else {
			composites[idx] = layer.Composite
		}
	}

	for y := range height {
		for x := range width {
			for idx := range layers {
				samples[idx] = maskLayerSample(decoded[idx], layers[idx].Mode, x, y, width, height)
			}

			composed := composeMaskAlphas(samples, composites)
			gray[y*width+x] = byte(min(255, int(clampMaskAlpha(composed)*255+0.5)))
		}
	}

	return &pdf.SoftMask{Gray: gray, Width: width, Height: height} //nolint:exhaustruct // BBox zero: group bbox placement
}

// maskLayerSample samples one decoded layer at canvas point (x, y),
// nearest-neighbour scaled from the layer's own raster. A nil image
// (missing or undecodable layer) samples fully transparent.
func maskLayerSample(img image.Image, mode string, x, y, canvasW, canvasH int) float64 {
	if img == nil {
		return 0
	}

	bounds := img.Bounds()
	srcX := bounds.Min.X + min(bounds.Dx()-1, x*bounds.Dx()/max(canvasW, 1))
	srcY := bounds.Min.Y + min(bounds.Dy()-1, y*bounds.Dy()/max(canvasH, 1))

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

	return maskSampleAlpha(mode, unpremultiply(red), unpremultiply(green), unpremultiply(blue), float64(alpha)/65535)
}
