package pdfpaint

import (
	"bytes"
	"fmt"
	"image"
	"sort"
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

	framed := applyBlinklessMaskBorders(res, eng, groups, owners)

	for src, dst := range groups {
		applyBlinklessMaskGroup(eng, src, dst, owners[dst], framed[dst])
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
	framed bool,
) {
	if src == nil || src.Mask == nil || len(src.Mask.Layers) == 0 || framed {
		return
	}

	if owner == nil || owner.w <= 0 || owner.height <= 0 {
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

// applyBlinklessMaskBorders paints the mask-border frame of each group as
// nine-slice image cells. Blinkless records the frame (source bytes, slice,
// resolved width, outset, repeat, mode) on the group and emits no cells, so
// the bridge feeds those numbers to the local border-image painter, whose
// geometry the convert tests pin. Gradient sources carry no bytes and are
// skipped. Cells land right after the group's begin marker, below the
// element content.
func applyBlinklessMaskBorders(
	res *Result, eng *engine,
	groups map[*blinklayout.DisplayGroup]*BlendGroup, owners map[*BlendGroup]*box,
) map[*BlendGroup]bool {
	framed := make(map[*BlendGroup]bool)

	type job struct {
		at    int
		owner *box
		ops   []Op
	}

	var jobs []job

	for src, dst := range groups {
		maskBorder := src.MaskBorder
		if maskBorder == nil || len(maskBorder.ImageBytes) == 0 {
			continue
		}

		owner := owners[dst]
		if owner == nil || owner.w <= 0 || owner.height <= 0 {
			continue
		}

		ops := eng.maskBorderOps(maskBorder, owner)
		if len(ops) > 0 {
			// The frame cells replace the stretched mask-border raster
			// Blinkless attached to the group soft mask.
			dst.Mask = nil
			framed[dst] = true

			jobs = append(jobs, job{at: owner.opStart + 1, owner: owner, ops: ops})
		}
	}

	// Insert from the back so earlier insertion points stay valid.
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].at > jobs[j].at })

	for _, j := range jobs {
		res.spliceOps(j.at, j.ops)
	}

	return framed
}

func (e *engine) maskBorderOps(maskBorder *blinklayout.MaskBorder, owner *box) []Op {
	data := maskBorder.ImageBytes
	if strings.EqualFold(strings.TrimSpace(maskBorder.Mode), maskBorderModeLuminance) {
		if baked, err := bakeMaskLuminanceAlpha(data); err == nil {
			data = baked
		}
	}

	four := func(v [4]float64) string {
		return fmt.Sprintf("%gpt %gpt %gpt %gpt", v[0], v[1], v[2], v[3])
	}

	slice := fmt.Sprintf("%g %g %g %g", maskBorder.Slice[0], maskBorder.Slice[1], maskBorder.Slice[2], maskBorder.Slice[3])
	if maskBorder.SliceFill {
		slice += " fill"
	}

	var frame ResolvedStyle

	frame.FontSize = maskPositionFontSize
	frame.BorderImageSource = "url(blinkless-mask-border)"
	frame.BorderImageSlice = slice
	frame.BorderImageWidth = four(maskBorder.Width)
	frame.BorderImageOutset = four(maskBorder.Outset)
	frame.BorderImageRepeat = strings.TrimSpace(maskBorder.Repeat)

	ref := &imageRef{ //nolint:exhaustruct // paint-only ref
		data: data,
		w:    maskBorder.PixelWidth,
		h:    maskBorder.PixelHeight,
	}

	return e.appendBorderImageWithRef(nil, frame, owner.x, owner.y, owner.w, owner.height, ref)
}

// spliceOps inserts ops at index at and shifts the recorded op ranges of
// every box at or after the insertion point.
func (res *Result) spliceOps(insertAt int, ops []Op) {
	insertAt = min(max(insertAt, 0), len(res.Ops))
	insertCount := len(ops)

	res.Ops = append(res.Ops, make([]Op, insertCount)...)
	copy(res.Ops[insertAt+insertCount:], res.Ops[insertAt:len(res.Ops)-insertCount])
	copy(res.Ops[insertAt:], ops)

	for _, boxNode := range res.boxes {
		if boxNode == nil {
			continue
		}

		if boxNode.opStart >= insertAt {
			boxNode.opStart += insertCount
		}

		if boxNode.opEnd >= insertAt {
			boxNode.opEnd += insertCount
		}
	}
}
