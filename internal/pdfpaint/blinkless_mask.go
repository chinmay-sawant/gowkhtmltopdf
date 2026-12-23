package pdfpaint

import (
	"bytes"
	"image"
	"strings"

	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Blinkless hands the bridge a MaskDescriptor per masked group: the CSS
// layer tokens (position, size, repeat, origin, clip, mode, composite), the
// encoded layer bytes, and the border and padding insets. Its own Raster is
// one stretched picture of the whole mask, which loses placement. The local
// placement code (mask_place.go placedMask) already turns layer tokens plus
// the used border box into a placed soft mask, so the bridge rebuilds the
// maskPlacementSpec from the descriptor and lets that code run once the
// rebuilt box tree gives it the border box.

// applyBlinklessMasks replaces the stretched Blinkless mask raster of each
// masked group with a placed raster, and records the border box so the PDF
// painter can position the soft-mask form. A group whose owning box is not
// found keeps the stretched raster set by mapBlinklessGroup.
func applyBlinklessMasks(res *Result, groups map[*blinklayout.DisplayGroup]*BlendGroup) {
	if res == nil || len(groups) == 0 || len(res.boxes) == 0 {
		return
	}

	owners := blinklessMaskOwners(res)

	eng := &engine{scale: 1} //nolint:exhaustruct // scratch engine, only scale is read

	for src, dst := range groups {
		applyBlinklessMaskGroup(eng, src, dst, owners[dst])
	}
}

func blinklessMaskOwners(res *Result) map[*BlendGroup]*box {
	owners := make(map[*BlendGroup]*box)

	for _, boxNode := range res.boxes {
		if boxNode == nil || boxNode.opStart < 0 || boxNode.opStart >= len(res.Ops) {
			continue
		}

		operation := &res.Ops[boxNode.opStart]
		// Ancestors that open on the same op come earlier in preorder, so
		// the last box wins and is the innermost (the masked element).
		if group := operation.Group(); group != nil && operation.IsGroupBegin() {
			owners[group] = boxNode
		}
	}

	return owners
}

func applyBlinklessMaskGroup(
	eng *engine,
	src *blinklayout.DisplayGroup,
	dst *BlendGroup,
	owner *box,
) {
	if src == nil || src.Mask == nil || len(src.Mask.Layers) == 0 {
		return
	}

	if owner == nil || owner.w <= 0 || owner.height <= 0 {
		return
	}

	if src.MaskBorder != nil && src.Mask.Raster != nil {
		applyBlinklessMaskBorder(src, dst, owner)

		return
	}

	if allUnresolvedFragments(src.Mask.Layers) {
		applyBlinklessUnresolvedMask(dst, owner)

		return
	}

	applyBlinklessPlacedMask(eng, src, dst, owner)
}

func applyBlinklessUnresolvedMask(dst *BlendGroup, owner *box) {
	// A url(#id) naming no resolvable mask paints unmasked: an opaque
	// carrier, as the local engine did.
	if owner == nil || owner.w <= 0 || owner.height <= 0 {
		return
	}

	dst.Mask = &pdf.SoftMask{Gray: []byte{maskAlphaByteMax}, Width: 1, Height: 1} //nolint:exhaustruct // BBox below
	dst.maskRect = [4]float64{owner.x, owner.y, owner.x + owner.w, owner.y + owner.height}
}

func applyBlinklessPlacedMask(
	eng *engine,
	src *blinklayout.DisplayGroup,
	dst *BlendGroup,
	owner *box,
) {
	spec := blinklessMaskSpec(src.Mask, src.MaskBorder != nil)
	if spec == nil {
		return
	}

	mask, rect := eng.placedMask(spec, clipRect{x: owner.x, y: owner.y, w: owner.w, h: owner.height})
	if mask != nil {
		dst.Mask = mask
		dst.maskRect = rect
	}
}

// blinklessMaskSpec rebuilds the placement spec from a Blinkless descriptor.
func blinklessMaskSpec(desc *blinklayout.MaskDescriptor, hasBorder bool) *maskPlacementSpec {
	spec := &maskPlacementSpec{ //nolint:exhaustruct // declared size unused after layout
		fontSize:  maskPositionFontSize,
		declaredW: -1,
		declaredH: -1,
		chrome: maskPlaceChrome{
			borderT: desc.BorderInsets[0], borderR: desc.BorderInsets[1],
			borderB: desc.BorderInsets[2], borderL: desc.BorderInsets[3],
			padT: desc.PaddingInsets[0], padR: desc.PaddingInsets[1],
			padB: desc.PaddingInsets[2], padL: desc.PaddingInsets[3],
		},
	}

	for idx := range desc.Layers {
		src := &desc.Layers[idx]

		layer := maskPlaceLayer{ //nolint:exhaustruct // image filled on decode
			source:    src.Source,
			mode:      src.Mode,
			composite: src.Composite,
			position:  src.Position,
			size:      src.Size,
			repeat:    src.Repeat,
			origin:    src.Origin,
			clip:      src.Clip,
			gradient:  isGradientFunc(src.Source),
		}

		// Blinkless appends the composed mask-border frame as the last
		// layer; paint its raster bytes, not the bare gradient source.
		if hasBorder && idx == len(desc.Layers)-1 && len(src.ImageBytes) > 0 {
			layer.gradient = false
		}

		if src.Preprocessed {
			layer.mode = maskModeAlpha
		}

		if !layer.gradient && len(src.ImageBytes) > 0 {
			if img, _, err := image.Decode(bytes.NewReader(src.ImageBytes)); err == nil {
				bounds := img.Bounds()
				layer.image = img
				layer.intrW = pxToPt(float64(bounds.Dx()))
				layer.intrH = pxToPt(float64(bounds.Dy()))
			}
		}

		if strings.TrimSpace(layer.mode) == "" {
			layer.mode = maskModeAlpha
		}

		spec.layers = append(spec.layers, layer)
	}

	return spec
}

// allUnresolvedFragments reports whether every layer is a same-document
// url(#id) reference that Blinkless could not turn into mask bytes.
func allUnresolvedFragments(layers []blinklayout.MaskLayer) bool {
	for i := range layers {
		src := strings.ReplaceAll(strings.ToLower(layers[i].Source), " ", "")
		src = strings.NewReplacer("\"", "", "'", "").Replace(src)

		if len(layers[i].ImageBytes) > 0 || !strings.HasPrefix(src, "url(#") {
			return false
		}
	}

	return len(layers) > 0
}

// applyBlinklessMaskBorder places the frame Blinkless composed for a
// mask-border: one raster covering the border box, the same one image output
// masks with.
func applyBlinklessMaskBorder(src *blinklayout.DisplayGroup, dst *BlendGroup, owner *box) {
	if strings.EqualFold(strings.TrimSpace(src.MaskBorder.Mode), maskBorderModeLuminance) {
		if data, err := bakeMaskLuminanceAlpha(src.Mask.Raster.ImageBytes); err == nil {
			dst.Mask = blinklessSoftMask(&blinklayout.MaskDescriptor{ //nolint:exhaustruct // raster only
				Raster: &blinklayout.MaskRaster{ImageBytes: data}, //nolint:exhaustruct // size is read from the bytes
			})
		}
	}

	if dst.Mask != nil {
		dst.maskRect = [4]float64{owner.x, owner.y, owner.x + owner.w, owner.y + owner.height}
	}
}
