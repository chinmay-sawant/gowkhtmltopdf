package layout

import (
	"image/color"
	"math"
	"strings"
)

// appendMaskBorderRef paints the mask-border frame. A mask contributes only
// transparency: the element's own border shows through it. So a gradient
// source is tinted with the border color and keeps its alpha (or its luminance in
// luminance mode). If the tinted copy cannot be built, the luminance-baked
// copy and then the plain source paint the frame instead.
func (e *engine) appendMaskBorderRef(
	dst []Op, frame ResolvedStyle, source string, posX, posY, w, h float64,
) []Op {
	if isGradientFunc(strings.TrimSpace(source)) {
		if ref := e.maskBorderTintedRef(frame, source, posX, posY, w, h); ref != nil {
			return e.appendBorderImageWithRef(dst, frame, posX, posY, w, h, ref)
		}
	}

	if strings.EqualFold(strings.TrimSpace(frame.MaskBorderMode), maskBorderModeLuminance) {
		if ref := e.maskBorderLuminanceRef(source); ref != nil {
			return e.appendBorderImageWithRef(dst, frame, posX, posY, w, h, ref)
		}
	}

	return e.appendBorderImage(dst, frame, posX, posY, w, h)
}

// maskBorderTintedRef resolves the mask-border source at the frame's outer
// size and returns a copy whose color is the element's border color and whose
// alpha is the mask value. Nil means the source cannot be resolved or decoded.
func (e *engine) maskBorderTintedRef(
	frame ResolvedStyle, source string, posX, posY, width, height float64,
) *imageRef {
	src := backgroundImageSrc(source)
	if src == "" {
		src = source
	}

	borderWidths := borderWidthsOf(frame)
	outsetSpec := parseBorderImageDimensionFour(frame.BorderImageOutset, frame.FontSize)
	thick := borderImageThickness(parseBorderImageDimensionFour(frame.BorderImageWidth, frame.FontSize), borderWidths)
	outset := borderImageOutset(outsetSpec, thick, borderWidths)

	_, _, outerW, outerH := borderImageOuterBounds(e, posX, posY, width, height, outset)
	if outerW <= 0 || outerH <= 0 {
		return nil
	}

	orig := e.borderImageRef(src, outerW, outerH, frame, nil)
	if orig == nil || len(orig.data) == 0 {
		return nil
	}

	decoded, err := decodeImageBytes(orig.data)
	if err != nil {
		return nil
	}

	tint := frame.Color
	if frame.BorderTop.Width > 0 && frame.BorderTop.Style != cssDisplayNone && !frame.BorderTop.Transparent {
		tint = frame.BorderTop.Color
	}

	luminance := strings.EqualFold(strings.TrimSpace(frame.MaskBorderMode), maskBorderModeLuminance)
	nrgba := toNRGBA(decoded)
	bounds := nrgba.Bounds()

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pix := nrgba.NRGBAAt(x, y)
			alpha := float64(pix.A) / maxRGBFloat

			if luminance {
				alpha = maskSampleAlpha(maskModeLuminance,
					float64(pix.R)/maxRGBFloat, float64(pix.G)/maxRGBFloat, float64(pix.B)/maxRGBFloat, alpha)
			}

			nrgba.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(tint[0] * maxRGBFloat)),
				G: uint8(math.Round(tint[1] * maxRGBFloat)),
				B: uint8(math.Round(tint[2] * maxRGBFloat)),
				A: uint8(math.Round(alpha * maxRGBFloat)),
			})
		}
	}

	data, err := encodePNGImage(nrgba)
	if err != nil {
		return nil
	}

	return &imageRef{ //nolint:exhaustruct // paint-only tinted copy, no crop cache
		src: orig.src, data: data, w: orig.w, h: orig.h,
	}
}
