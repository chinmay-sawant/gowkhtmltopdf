//nolint:varnamelen // image cropping
package pdfpaint

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"  // Register GIF decoder for cropBorderImage via image.Decode.
	_ "image/jpeg" // Register JPEG decoder for cropBorderImage via image.Decode.
	"image/png"
)

const (
	maxBorderImageRepeatTokens = 2
	borderRepeatRound          = "round"
	borderRepeatRepeat         = "repeat"
	borderRepeatSpace          = "space"
)

func newBorderImageOp(x, y, w, h float64, data []byte, imgW, imgH int, isJPEG bool) Op {
	return (Op{ //nolint:exhaustruct // intentional zero fields
		Kind:         OpImage,
		X:            x,
		Y:            y,
		W:            w,
		H:            h,
		IsJPEG:       isJPEG,
		IsBackground: true,
	}).withImage(data, imgW, imgH, "")
}

func cropBorderImage(data []byte, src image.Rectangle) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode border image: %w", err)
	}

	src = src.Intersect(img.Bounds())

	if src.Empty() {
		return nil, image.ErrFormat
	}

	cropped := image.NewRGBA(image.Rect(0, 0, src.Dx(), src.Dy()))
	draw.Draw(cropped, cropped.Bounds(), img, src.Min, draw.Src)

	var out bytes.Buffer
	if err := png.Encode(&out, cropped); err != nil {
		return nil, fmt.Errorf("encode border image slice: %w", err)
	}

	return out.Bytes(), nil
}

const (
	maskBorderModeAlpha     = "alpha"
	maskBorderModeLuminance = "luminance"
)
