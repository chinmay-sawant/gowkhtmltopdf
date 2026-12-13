package svg

import (
	"math"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Baseline alignment for outlined SVG text (alignment-baseline and
// dominant-baseline). The text outline pass places every run with its
// alphabetic baseline on the authored y. For any other baseline name the
// run is moved down (or up) so that the named baseline of the font lands
// on y instead. The offsets come from the face metrics:
//
//   - text-before-edge / text-top: the ascent line
//   - hanging: 0.8 of the ascent, the usual fallback for fonts without a
//     hanging baseline table
//   - central: halfway between the ascent and descent lines
//   - middle: half the x-height
//   - mathematical: half the ascent
//   - ideographic / text-after-edge / text-bottom: the descent line
//   - baseline, alphabetic, auto and anything else: no shift
//
// alignment-baseline moves one run relative to its parent, so it adds on
// top of the dominant-baseline shift that every run of the text shares.

const (
	tbHangingRatio = 0.8
	tbHalf         = 0.5
	tbMiddleXRatio = 0.25 // x-height fallback of 0.5 em, halved
)

// toBaselineShift returns how far to move the baseline down, in user
// units, so the baseline named by value sits on the authored y.
func toBaselineShift(value string, face *pdf.Font, size float64) float64 {
	upem := float64(face.UnitsPerEm())
	if upem <= 0 {
		return 0
	}

	scale := size / upem
	ascent := float64(face.Ascent()) * scale
	descent := math.Abs(float64(face.Descent())) * scale

	switch strings.ToLower(strings.TrimSpace(value)) {
	case "text-before-edge", "text-top", "before-edge":
		return ascent
	case "hanging":
		return ascent * tbHangingRatio
	case "central":
		return (ascent - descent) * tbHalf
	case "middle":
		if xh := float64(face.XHeight()) * scale; xh > 0 {
			return xh * tbHalf
		}

		return size * tbMiddleXRatio
	case "mathematical":
		return ascent * tbHalf
	case "ideographic", "text-after-edge", "text-bottom", "after-edge":
		return -descent
	default:
		return 0
	}
}

// toRunBaselineShift sums the dominant-baseline and alignment-baseline
// shifts that apply to one run's spec.
func toRunBaselineShift(spec map[string]string, face *pdf.Font, size float64) float64 {
	return toBaselineShift(spec["dominant-baseline"], face, size) +
		toBaselineShift(spec["alignment-baseline"], face, size)
}
