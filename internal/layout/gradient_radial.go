package layout

import (
	"math"
	"strconv"
	"strings"
)

// isRadialPrelude reports whether the first radial-gradient argument is the
// shape/size/position prelude rather than the first color stop.
func isRadialPrelude(low string) bool {
	if strings.HasPrefix(low, "at ") {
		return true
	}

	for _, word := range strings.Fields(low) {
		switch word {
		case "circle", "ellipse", "closest-side", "farthest-side", "closest-corner", "farthest-corner", "at":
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
		switch word {
		case "circle":
			rad.circle = true
		case "ellipse":
			rad.circle = false
		case "closest-side", "farthest-side", "closest-corner", "farthest-corner":
			rad.sizeKey = word
		default:
			if val, ok := plainLength(word, 12, 0); ok {
				lengths = append(lengths, val)
			}
		}
	}

	switch len(lengths) {
	case 1:
		rad.circle = true
		rad.radiusX, rad.radiusY, rad.radiusAt = lengths[0], lengths[0], true
	case 2: //nolint:mnd // ellipse takes two radii
		rad.radiusX, rad.radiusY, rad.radiusAt = lengths[0], lengths[1], true
	}
}

// radialRadii resolves the gradient radii in raster pixels for a box of w by h
// pixels. scale converts points to pixels for explicit radii.
func radialRadii(rad *radialGradientSpec, w, h, scale float64) (float64, float64) {
	if rad.radiusAt {
		return math.Max(rad.radiusX*scale, 1), math.Max(rad.radiusY*scale, 1)
	}

	left, top := w*rad.cx, h*rad.cy
	right, bottom := w-left, h-top
	nearX, farX := math.Min(left, right), math.Max(left, right)
	nearY, farY := math.Min(top, bottom), math.Max(top, bottom)

	var radX, radY float64

	switch rad.sizeKey {
	case "closest-side":
		radX, radY = nearX, nearY
		if rad.circle {
			radX = math.Min(nearX, nearY)
			radY = radX
		}
	case "farthest-side":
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
		} else if val, ok := plainLength(tok, 12, 0); ok {
			stop.pos, stop.isLen = val, true
		} else {
			continue
		}

		found++
		if found == 2 { //nolint:mnd // only the second position matters
			return stop, true
		}
	}

	return gradientStop{}, false
}
