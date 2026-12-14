package pdfpaint

import (
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdfdom"
	"github.com/chinmay-sawant/skialess/masking"
)

const (
	maskCompositeAdd       = "add"
	maskCompositeSubtract  = "subtract"
	maskCompositeIntersect = "intersect"
	maskCompositeExclude   = "exclude"
)

func maskCompositeKeyword(layer string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(layer)) {
	case "source-over":
		return maskCompositeAdd, true
	case "source-out":
		return maskCompositeSubtract, true
	case "source-in":
		return maskCompositeIntersect, true
	case "xor":
		return maskCompositeExclude, true
	case maskCompositeAdd, maskCompositeSubtract, maskCompositeIntersect, maskCompositeExclude,
		"source-atop", "destination-over", "destination-in", "destination-out",
		"destination-atop", "clear", "copy":
		return strings.ToLower(strings.TrimSpace(layer)), true
	default:
		return "", false
	}
}

func composeMaskAlphas(samples []float64, composites []string) float64 {
	if len(samples) == 0 {
		return 0
	}

	acc := clampMaskAlpha(samples[0])

	for idx := 1; idx < len(samples); idx++ {
		composite := maskCompositeAdd
		if idx < len(composites) {
			composite = composites[idx]
		}

		acc = masking.CombineAlpha(acc, samples[idx], composite)
	}

	return acc
}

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

	unpremultiply := func(channel uint32) float64 {
		return clampMaskAlpha(float64(channel) / float64(alpha))
	}

	const maxU16 = 65535.0

	return maskSampleAlpha(mode, unpremultiply(red), unpremultiply(green),
		unpremultiply(blue), float64(alpha)/maxU16)
}

func resolveBackgroundSize(sizeSpec string, originW, originH, imgW, imgH float64) (float64, float64) {
	trimmed := strings.ToLower(strings.TrimSpace(sizeSpec))
	if trimmed == "" || trimmed == "auto" {
		if imgW > 0 && imgH > 0 {
			return imgW, imgH
		}

		return originW, originH
	}

	if trimmed == "cover" || trimmed == "contain" {
		return resolveBackgroundKeywordSize(trimmed, originW, originH, imgW, imgH)
	}

	return resolveBackgroundExplicitSize(trimmed, originW, originH, imgW, imgH)
}

func resolveBackgroundKeywordSize(keyword string, originW, originH, imgW, imgH float64) (float64, float64) {
	if imgW <= 0 || imgH <= 0 || originW <= 0 || originH <= 0 {
		return originW, originH
	}

	scaleX := originW / imgW
	scaleY := originH / imgH
	scale := math.Min(scaleX, scaleY)

	if keyword == "cover" {
		scale = math.Max(scaleX, scaleY)
	}

	return imgW * scale, imgH * scale
}

func resolveBackgroundExplicitSize(trimmed string, originW, originH, imgW, imgH float64) (float64, float64) {
	fields := strings.Fields(trimmed)
	widthVal, wAuto := parseBGSizeToken(fields[0], originW)
	heightVal, hAuto := 0.0, true

	if len(fields) > 1 {
		heightVal, hAuto = parseBGSizeToken(fields[1], originH)
	}

	if !wAuto && !hAuto {
		return widthVal, heightVal
	}

	if imgW <= 0 || imgH <= 0 {
		return originW, originH
	}

	if !wAuto {
		return widthVal, widthVal * imgH / imgW
	}

	if !hAuto {
		return heightVal * imgW / imgH, heightVal
	}

	return originW, originH
}

func parseBGSizeToken(tok string, base float64) (float64, bool) {
	if tok == "" || tok == "auto" {
		return 0, true
	}

	if val, ok := plainLength(tok, maskPositionFontSize, base); ok {
		return val, false
	}

	return 0, true
}

func lengthBox(raw string, base, fsize float64, _ string) (float64, bool) {
	return plainLength(raw, fsize, base)
}

func parseCSSColor(raw string) (float64, float64, float64, float64, bool) {
	rgba, ok := parseCSSColorRGBA(raw)

	return rgba[0], rgba[1], rgba[2], rgba[3], ok
}

func parseCSSColorRGBA(raw string) ([4]float64, bool) {
	spec := strings.ToLower(strings.TrimSpace(raw))
	switch spec {
	case "transparent":
		return [4]float64{0, 0, 0, 0}, true
	case "black":
		return [4]float64{0, 0, 0, 1}, true
	case "white":
		return [4]float64{1, 1, 1, 1}, true
	}

	if strings.HasPrefix(spec, "#") {
		return parseHexColor(spec[1:])
	}

	if strings.HasPrefix(spec, "rgb(") || strings.HasPrefix(spec, "rgba(") {
		return parseRGBColor(spec)
	}

	return [4]float64{}, false
}

const (
	hexLenRGB      = 3
	hexLenRGBA     = 4
	hexLenRRGGBB   = 6
	hexLenRRGGBBAA = 8
	rgbMinFields   = 3
	rgbAlphaFields = 4
	percentDivisor = 100.0
)

func parseHexColor(hexStr string) ([4]float64, bool) {
	switch len(hexStr) {
	case hexLenRGB, hexLenRGBA:
		var out [4]float64

		out[3] = 1

		for idx := range len(hexStr) {
			parsed, err := strconv.ParseUint(string([]byte{hexStr[idx], hexStr[idx]}), 16, 8)
			if err != nil {
				return [4]float64{}, false
			}

			out[idx] = float64(parsed) / maxRGBFloat
		}

		return out, true
	case hexLenRRGGBB, hexLenRRGGBBAA:
		var out [4]float64

		out[3] = 1

		for idx := range len(hexStr) / 2 {
			parsed, err := strconv.ParseUint(hexStr[idx*2:idx*2+2], 16, 8)
			if err != nil {
				return [4]float64{}, false
			}

			out[idx] = float64(parsed) / maxRGBFloat
		}

		return out, true
	default:
		return [4]float64{}, false
	}
}

func parseRGBColor(spec string) ([4]float64, bool) {
	openIdx := strings.IndexByte(spec, '(')

	closeIdx := strings.LastIndexByte(spec, ')')
	if openIdx < 0 || closeIdx <= openIdx {
		return [4]float64{}, false
	}

	inner := strings.ReplaceAll(spec[openIdx+1:closeIdx], "/", " ")
	inner = strings.ReplaceAll(inner, ",", " ")

	fields := strings.Fields(inner)
	if len(fields) < rgbMinFields {
		return [4]float64{}, false
	}

	var out [4]float64

	out[3] = 1

	for idx := range rgbMinFields {
		num, err := strconv.ParseFloat(strings.TrimSuffix(fields[idx], "%"), 64)
		if err != nil {
			return [4]float64{}, false
		}

		if strings.HasSuffix(fields[idx], "%") {
			out[idx] = clamp01(num / percentDivisor)
		} else {
			out[idx] = clamp01(num / maxRGBFloat)
		}
	}

	if len(fields) >= rgbAlphaFields {
		alphaVal, err := strconv.ParseFloat(strings.TrimSuffix(fields[3], "%"), 64)
		if err != nil {
			return [4]float64{}, false
		}

		if strings.HasSuffix(fields[3], "%") {
			out[3] = clamp01(alphaVal / percentDivisor)
		} else {
			out[3] = clamp01(alphaVal)
		}
	}

	return out, true
}

var _ = pdfdom.ParseLength
