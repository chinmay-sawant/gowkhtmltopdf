package layout

import (
	"image"
	"math"
	"strings"
)

const (
	objectFitFill      = "fill"
	objectFitScaleDown = "scale-down"
)

func replacedIntrinsicPt(eng *engine, sty ResolvedStyle, ref *imageRef) (float64, float64) {
	if ref == nil || ref.w <= 0 || ref.h <= 0 {
		return 0, 0
	}

	scale := imageResolutionScale(sty, ref)
	width := pxToPt(float64(ref.w) * scale)
	height := pxToPt(float64(ref.h) * scale)

	if eng != nil {
		return eng.scalePt(width), eng.scalePt(height)
	}

	return width, height
}

// objectFitPaintRect sizes and positions the replaced image inside its content
// box per object-fit / object-position. Returns the paint rect and whether the
// image must be clipped to the content box (cover / none / scale-down overflow).
func objectFitPaintRect(
	fit string, posX, posY string,
	boxX, boxY, boxW, boxH, intrinsicW, intrinsicH float64,
) (float64, float64, float64, float64, bool) {
	fit = strings.ToLower(strings.TrimSpace(fit))
	if fit == "" {
		fit = objectFitFill
	}

	imgW, imgH := objectFitSize(fit, boxW, boxH, intrinsicW, intrinsicH)
	imgX, imgY := resolveBackgroundPosition(posX, posY, boxX, boxY, boxW, boxH, imgW, imgH)
	clip := fit == "cover" || fit == "none" || fit == objectFitScaleDown

	return imgX, imgY, imgW, imgH, clip && (imgW > boxW+0.01 || imgH > boxH+0.01 ||
		imgX < boxX-0.01 || imgY < boxY-0.01 ||
		imgX+imgW > boxX+boxW+0.01 || imgY+imgH > boxY+boxH+0.01)
}

//nolint:cyclop // object-fit has separate contain, cover, none, and scale-down rules
func objectFitSize(fit string, boxW, boxH, intrinsicW, intrinsicH float64) (float64, float64) {
	switch fit {
	case "contain":
		return objectFitScale(boxW, boxH, intrinsicW, intrinsicH, false)
	case "cover":
		return objectFitScale(boxW, boxH, intrinsicW, intrinsicH, true)
	case "none":
		if intrinsicW > 0 && intrinsicH > 0 {
			return intrinsicW, intrinsicH
		}

		return boxW, boxH
	case objectFitScaleDown:
		noneW, noneH := intrinsicW, intrinsicH
		if noneW <= 0 || noneH <= 0 {
			return boxW, boxH
		}

		contW, contH := objectFitScale(boxW, boxH, intrinsicW, intrinsicH, false)
		if noneW <= contW && noneH <= contH {
			return noneW, noneH
		}

		return contW, contH
	default: // fill
		return boxW, boxH
	}
}

// objectFitCroppedPaint sizes one replaced bitmap per object-fit /
// object-position. When the fitted rect overflows the content box (cover, or
// none / scale-down pushed outside by object-position), the source pixels of
// the visible sub-rect are cropped and re-encoded so the emitted op is exactly
// the painted region: the display list carries no clip entry for an image, so
// an unclipped fitted rect would spill over sibling content in the PDF.
// A fully hidden image comes back with nil data and a zero-size rect; the
// caller then emits no image op. An undecodable payload keeps its fitted
// rect. This mirrors upstream Blinkless objectFitImagePaint.
func objectFitCroppedPaint(
	sty ResolvedStyle, data []byte, isJPEG bool, pixW, pixH int,
	boxX, boxY, boxW, boxH, intrinsicW, intrinsicH float64,
) ([]byte, bool, int, int, float64, float64, float64, float64) {
	fitX, fitY, fitW, fitH, clip := objectFitPaintRect(
		sty.ObjectFit, sty.ObjectPositionX, sty.ObjectPositionY,
		boxX, boxY, boxW, boxH, intrinsicW, intrinsicH,
	)
	if !clip || pixW <= 0 || pixH <= 0 || fitW <= 0 || fitH <= 0 {
		return data, isJPEG, pixW, pixH, fitX, fitY, fitW, fitH
	}

	vx0 := math.Max(fitX, boxX)
	vy0 := math.Max(fitY, boxY)
	vx1 := math.Min(fitX+fitW, boxX+boxW)
	vy1 := math.Min(fitY+fitH, boxY+boxH)

	if vx1-vx0 <= 0.01 || vy1-vy0 <= 0.01 {
		return nil, false, 0, 0, vx0, vy0, 0, 0
	}

	// The fitted rect maps the whole bitmap onto (fitX, fitY, fitW, fitH), so
	// each visible canvas point maps back by the pixel-to-point ratio.
	src := image.Rect(
		int(math.Round((vx0-fitX)*float64(pixW)/fitW)),
		int(math.Round((vy0-fitY)*float64(pixH)/fitH)),
		int(math.Round((vx1-fitX)*float64(pixW)/fitW)),
		int(math.Round((vy1-fitY)*float64(pixH)/fitH)),
	).Intersect(image.Rect(0, 0, pixW, pixH))
	if src.Empty() {
		return data, isJPEG, pixW, pixH, fitX, fitY, fitW, fitH
	}

	cropped, err := cropBorderImage(data, src)
	if err != nil {
		return data, isJPEG, pixW, pixH, fitX, fitY, fitW, fitH
	}

	return cropped, false, src.Dx(), src.Dy(), vx0, vy0, vx1 - vx0, vy1 - vy0
}

// applyObjectFitToPaint adjusts a content-box paint rect for object-fit /
// object-position given the image's CSS-px intrinsic size already scaled to pt.
func applyObjectFitToPaint(
	sty ResolvedStyle, boxX, boxY, boxW, boxH, intrinsicW, intrinsicH float64,
) (float64, float64, float64, float64) {
	fitX, fitY, fitW, fitH, _ := objectFitPaintRect(
		sty.ObjectFit, sty.ObjectPositionX, sty.ObjectPositionY,
		boxX, boxY, boxW, boxH, intrinsicW, intrinsicH,
	)

	return fitX, fitY, fitW, fitH
}

func objectFitScale(boxW, boxH, intrinsicW, intrinsicH float64, cover bool) (float64, float64) {
	if intrinsicW <= 0 || intrinsicH <= 0 || boxW <= 0 || boxH <= 0 {
		return boxW, boxH
	}

	scaleX := boxW / intrinsicW
	scaleY := boxH / intrinsicH
	scale := scaleX

	if cover {
		if scaleY > scaleX {
			scale = scaleY
		}
	} else if scaleY < scaleX {
		scale = scaleY
	}

	return intrinsicW * scale, intrinsicH * scale
}
