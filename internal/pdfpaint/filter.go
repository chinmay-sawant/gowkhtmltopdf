//nolint:varnamelen,funlen,cyclop,mnd,wsl,intrange,nlreturn,dupl // filter
package pdfpaint

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
)

func buildGaussianKernel(radius float64) []float64 {
	sigma := math.Max(radius*0.57735, 0.5)
	kRadius := int(math.Ceil(3 * sigma))
	if kRadius > 25 {
		kRadius = 25
	}
	if kRadius < 1 {
		kRadius = 1
	}

	size := 2*kRadius + 1
	kernel := make([]float64, size)
	twoSigmaSq := 2 * sigma * sigma
	sum := 0.0

	for i := -kRadius; i <= kRadius; i++ {
		w := math.Exp(-float64(i*i) / twoSigmaSq)
		kernel[i+kRadius] = w
		sum += w
	}

	for i := range kernel {
		kernel[i] /= sum
	}

	return kernel
}

// applyGaussianBlur performs a 2D separable Gaussian blur on an RGBA image.
func applyGaussianBlur(src *image.NRGBA, radius float64) *image.NRGBA {
	if radius <= 0 || radius > 20 || src == nil {
		return src
	}

	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 1 && h <= 1 {
		return src
	}

	kernel := buildGaussianKernel(radius)
	kRadius := (len(kernel) - 1) / 2

	// Horizontal pass
	temp := image.NewNRGBA(bounds)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var rSum, gSum, bSum, aSum float64
			for k := -kRadius; k <= kRadius; k++ {
				ix := x + k
				if ix < 0 {
					ix = 0
				} else if ix >= w {
					ix = w - 1
				}
				c := src.NRGBAAt(ix, y)
				weight := kernel[k+kRadius]
				rSum += float64(c.R) * weight
				gSum += float64(c.G) * weight
				bSum += float64(c.B) * weight
				aSum += float64(c.A) * weight
			}
			temp.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(clamp01(rSum/255.0) * 255.0)),
				G: uint8(math.Round(clamp01(gSum/255.0) * 255.0)),
				B: uint8(math.Round(clamp01(bSum/255.0) * 255.0)),
				A: uint8(math.Round(clamp01(aSum/255.0) * 255.0)),
			})
		}
	}

	// Vertical pass
	dst := image.NewNRGBA(bounds)
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			var rSum, gSum, bSum, aSum float64
			for k := -kRadius; k <= kRadius; k++ {
				iy := y + k
				if iy < 0 {
					iy = 0
				} else if iy >= h {
					iy = h - 1
				}
				c := temp.NRGBAAt(x, iy)
				weight := kernel[k+kRadius]
				rSum += float64(c.R) * weight
				gSum += float64(c.G) * weight
				bSum += float64(c.B) * weight
				aSum += float64(c.A) * weight
			}
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(clamp01(rSum/255.0) * 255.0)),
				G: uint8(math.Round(clamp01(gSum/255.0) * 255.0)),
				B: uint8(math.Round(clamp01(bSum/255.0) * 255.0)),
				A: uint8(math.Round(clamp01(aSum/255.0) * 255.0)),
			})
		}
	}

	return dst
}

func toNRGBA(img image.Image) *image.NRGBA {
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba
	}
	bounds := img.Bounds()
	nrgba := image.NewNRGBA(bounds)
	draw.Draw(nrgba, bounds, img, bounds.Min, draw.Src)
	return nrgba
}

// decodeImageBytes decodes PNG/JPEG bytes, retrying with the explicit
// decoders when the sniffed format probe fails.
func decodeImageBytes(imgBytes []byte) (image.Image, error) {
	if srcImg, _, err := image.Decode(bytes.NewReader(imgBytes)); err == nil {
		return srcImg, nil
	}

	// Try jpeg/png explicitly.
	if srcImg, err := png.Decode(bytes.NewReader(imgBytes)); err == nil {
		return srcImg, nil
	}

	decoded, err := jpeg.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		return nil, fmt.Errorf("layout: image decode: %w", err)
	}

	return decoded, nil
}
