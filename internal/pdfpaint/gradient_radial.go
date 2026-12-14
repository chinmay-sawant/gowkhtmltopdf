package pdfpaint

import (
	"math"
	"strconv"
	"strings"
)

const radialGradientFallbackFontSize = 12
const radialGradientFarthestCorner = "farthest-corner"
const radialGradientClosestCorner = "closest-corner"
const radialGradientClosestSide = "closest-side"
const radialGradientFarthestSide = "farthest-side"

// isRadialPrelude reports whether the first radial-gradient argument is the
// shape/size/position prelude rather than the first color stop.
func isRadialPrelude(low string) bool {
	if strings.HasPrefix(low, "at ") {
		return true
	}

	for _, word := range strings.Fields(low) {
		switch word {
		case "circle", "ellipse", radialGradientClosestSide, radialGradientFarthestSide, radialGradientClosestCorner,
			radialGradientFarthestCorner, "at":
			return true
		}
	}

	return false
}

// parseRadialShapeSize reads the shape keyword, size keyword or explicit radii
// from the prelude text before "at" (the position is parsed separately).
func parseRadialShapeSize(rad *radialGradientSpec, prelude string) {
	if at := strings.Index(prelude, "at "); at >= 0 {
		prelude = prelude[:at]
	} else if strings.HasPrefix(prelude, "at") {
		prelude = ""
	}

	var lengths []float64

	for _, word := range strings.Fields(prelude) {
		lengths = parseRadialPreludeWord(rad, word, lengths)
	}

	switch len(lengths) {
	case 1:
		rad.circle = true
		rad.radiusX, rad.radiusY, rad.radiusAt = lengths[0], lengths[0], true
	case 2: //nolint:mnd // ellipse takes two radii
		rad.radiusX, rad.radiusY, rad.radiusAt = lengths[0], lengths[1], true
	}
}

func parseRadialPreludeWord(rad *radialGradientSpec, word string, lengths []float64) []float64 {
	switch word {
	case "circle":
		rad.circle = true
	case "ellipse":
		rad.circle = false
	case radialGradientClosestSide, radialGradientFarthestSide, radialGradientClosestCorner, radialGradientFarthestCorner:
		rad.sizeKey = word
	default:
		if val, ok := plainLength(word, radialGradientFallbackFontSize, 0); ok {
			lengths = append(lengths, val)
		}
	}

	return lengths
}

// radialRadii resolves the gradient radii in raster pixels for a box of w by h
// pixels. scale converts points to pixels for explicit radii.
func radialRadii(rad *radialGradientSpec, width, height, scale float64) (float64, float64) {
	if rad.radiusAt {
		return math.Max(rad.radiusX*scale, 1), math.Max(rad.radiusY*scale, 1)
	}

	left, top := width*rad.cx, height*rad.cy
	right, bottom := width-left, height-top
	nearX, farX := math.Min(left, right), math.Max(left, right)
	nearY, farY := math.Min(top, bottom), math.Max(top, bottom)

	var radX, radY float64

	switch rad.sizeKey {
	case radialGradientClosestSide:
		radX, radY = nearX, nearY
		if rad.circle {
			radX = math.Min(nearX, nearY)
			radY = radX
		}
	case radialGradientFarthestSide:
		radX, radY = farX, farY
		if rad.circle {
			radX = math.Max(farX, farY)
			radY = radX
		}
	case "closest-corner":
		radX, radY = nearX*math.Sqrt2, nearY*math.Sqrt2
		if rad.circle {
			radX = math.Hypot(nearX, nearY)
			radY = radX
		}
	default: // farthest-corner
		radX, radY = farX*math.Sqrt2, farY*math.Sqrt2
		if rad.circle {
			radX = math.Hypot(farX, farY)
			radY = radX
		}
	}

	return math.Max(radX, 1), math.Max(radY, 1)
}

// rescaleLengthStops turns color stops written as lengths into fractions of the
// gradient radius so they sit on the same 0..1 scale as percentage stops.
func rescaleLengthStops(stops []gradientStop, radius, scale float64) []gradientStop {
	out := make([]gradientStop, len(stops))
	copy(out, stops)

	for idx := range out {
		if out[idx].isLen && radius > 0 {
			out[idx].pos = out[idx].pos * scale / radius
		}
	}

	return out
}

// secondStopPosition returns the second position of a color stop written with
// two positions, such as "red 10% 40%", which means a stop at each position.
// tokens come from splitOffsetTokens, so color functions stay whole.
func secondStopPosition(tokens []string) (gradientStop, bool) {
	found := 0

	for _, tok := range tokens {
		var stop gradientStop

		if strings.HasSuffix(tok, "%") {
			val, err := strconv.ParseFloat(strings.TrimSuffix(tok, "%"), 64)
			if err != nil {
				continue
			}

			stop.pos = val / oneHundred
		} else if val, ok := plainLength(tok, radialGradientFallbackFontSize, 0); ok {
			stop.pos, stop.isLen = val, true
		} else {
			continue
		}

		found++
		if found == 2 { //nolint:mnd // only the second position matters
			return stop, true
		}
	}

	var emptyStop gradientStop

	return emptyStop, false
}
