package pdfpaint

import (
	"bytes"
	"image"
	"math"
)

// isFlowBackground reports a background image that fragments with its box,
// like a fill: it is chrome, so it never moves content to the next page. A
// backdrop-filter raster is a picture of one place, so it is not one.
func isFlowBackground(paintOp *Op) bool {
	return paintOp.Kind == OpImage && paintOp.IsBackground && !paintOp.Fixed && !paintOp.XformSet &&
		(paintOp.opExtra == nil || !paintOp.IsBackdrop)
}

// appendImageFragments cuts a background image at each page edge it crosses, so
// every page draws its own part. An image that cannot be cropped stays whole.
func appendImageFragments(dst []Op, paintOp Op, contentH float64) []Op {
	frags := collectOpFragments(paintOp, contentH)
	source := paintOp.Image

	config, _, err := image.DecodeConfig(bytes.NewReader(source))
	if err != nil || len(frags) < 2 {
		return append(dst, paintOp)
	}

	// pixelRow is the image row drawn at height posY.
	pixelRow := func(posY float64) int {
		return int(math.Round((posY - paintOp.Y) / paintOp.H * float64(config.Height)))
	}
	out := dst

	for _, piece := range frags {
		top := min(pixelRow(piece.y), config.Height-1)
		bottom := min(max(pixelRow(piece.y+piece.h), top+1), config.Height)

		data, err := cropBorderImage(source, image.Rect(0, top, config.Width, bottom))
		if err != nil {
			return append(dst, paintOp)
		}

		fragOp := paintOp
		fragOp.opExtra = cloneOpExtra(paintOp.opExtra) // the image is per fragment
		fragOp.Y, fragOp.H = piece.y, piece.h
		fragOp.Image, fragOp.IsJPEG = data, false
		out = append(out, fragOp)
	}

	return out
}
