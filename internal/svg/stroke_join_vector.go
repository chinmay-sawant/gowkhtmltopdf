package svg

import (
	"bytes"
	"image"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/tdewolff/canvas"
)

// Raster emulations for three SVG presentation properties the pinned
// canvas parser handles badly or not at all.
//
//   - stroke-miterlimit: canvas keeps its default miter joiner in a value
//     type, so the limit never reaches it. Re-stating stroke-linejoin:
//     miter after the limit builds a joiner that carries the limit.
//   - vector-effect: non-scaling-stroke: canvas ignores it, so a stroke
//     under a scaled group grows with the scale. The stroke width is
//     divided by the scale of the ancestor and own transforms so the
//     drawn width stays the authored width. The viewBox scale is not
//     compensated: the stroke stays the authored width in user units.
//   - shape-rendering: crispEdges: the raster is drawn at one pixel per
//     CSS pixel with no supersampling and every pixel is made fully
//     opaque or fully clear, so edges are hard instead of anti-aliased.
//     It applies to the whole image when any element asks for it.

const (
	sjvMaxTags    = 100000
	sjvAlphaCut   = 0x80
	sjvAlphaFull  = 0xff
	sjvLineJoin   = "stroke-linejoin"
	sjvMiterLimit = "stroke-miterlimit"
	sjvWidth      = "stroke-width"
)

var sjvCrispRE = regexp.MustCompile(`(?i)shape-rendering\s*[:=]\s*["']?\s*crispedges`) //nolint:gochecknoglobals // compiled once

// emulateSVGStrokeJoinVector applies the miter-limit and non-scaling
// stroke rewrites. Input without either needle returns unchanged.
func emulateSVGStrokeJoinVector(data []byte) []byte {
	if !bytesContainsFold(data, []byte(sjvMiterLimit)) && !bytesContainsFold(data, []byte("non-scaling-stroke")) {
		return data
	}

	var out bytes.Buffer

	flush, pos, changed := 0, 0, false
	stack := []canvas.Matrix{canvas.Identity}

	for tags := 0; pos < len(data) && tags < sjvMaxTags; tags++ {
		rel := bytes.IndexByte(data[pos:], '<')
		if rel < 0 {
			break
		}

		start := pos + rel

		end, ok := emulateTagEnd101(data, start)
		if !ok {
			break
		}

		pos = end + 1

		rawName, attrs, selfClose, isClose := emulateParseTag101(data, start, end)
		if rawName == "" && !isClose {
			continue
		}

		if isClose {
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}

			continue
		}

		matrix := stack[len(stack)-1]
		if raw, has := emulateGetAttr101(attrs, "transform"); has {
			if own, parsed := bcParseTransform(raw); parsed {
				matrix = matrix.Mul(own)
			}
		}

		if !selfClose {
			stack = append(stack, matrix)
		}

		if newAttrs, did := sjvRewriteAttrs(attrs, matrix); did {
			out.Write(data[flush:start])
			out.WriteString(emulateEmitTag101(rawName, newAttrs, selfClose))

			flush, changed = end+1, true
		}
	}

	if !changed {
		return data
	}

	out.Write(data[flush:])

	return out.Bytes()
}

func sjvRewriteAttrs(attrs []emulateAttr, matrix canvas.Matrix) ([]emulateAttr, bool) {
	changed := false

	if value, ok := emulateAttrOrStyle101(attrs, "vector-effect"); ok &&
		strings.EqualFold(strings.TrimSpace(value), "non-scaling-stroke") {
		scale := math.Sqrt(math.Abs(matrix.Det()))

		raw, has := emulateAttrOrStyle101(attrs, sjvWidth)
		width, wOK := sbLength(raw)

		if has && wOK && scale > 0 && math.Abs(scale-1) > 1e-9 {
			attrs = append(append([]emulateAttr(nil), attrs...),
				emulateAttr{name: sjvWidth, value: strconv.FormatFloat(width/scale, 'f', -1, 64)})
			changed = true
		}
	}

	if _, ok := emulateAttrOrStyle101(attrs, sjvMiterLimit); ok {
		join, _ := emulateAttrOrStyle101(attrs, sjvLineJoin)
		join = strings.ToLower(strings.TrimSpace(join))

		if join == "" || join == "miter" {
			attrs = append(append([]emulateAttr(nil), attrs...),
				emulateAttr{name: sjvLineJoin, value: "miter"})
			changed = true
		}
	}

	return attrs, changed
}

// svgWantsCrisp reports whether any element asks for crispEdges.
func svgWantsCrisp(data []byte) bool {
	return sjvCrispRE.Match(data)
}

// svgSuperSample returns the raster scale factor: crisp images draw at
// one pixel per CSS pixel, the rest use the normal supersampling.
func svgSuperSample(data []byte, targetW, targetH, maxSide int) float64 {
	if svgWantsCrisp(data) {
		return 1.0
	}

	return dpmmScaleFactor(targetW, targetH, maxSide)
}

// svgCrispen makes every pixel opaque or clear when the document asks
// for crispEdges, removing the anti-aliased fringe. Other images pass
// through untouched.
func svgCrispen(data []byte, img *image.RGBA) *image.RGBA {
	if img == nil || !svgWantsCrisp(data) {
		return img
	}

	for i := 0; i+3 < len(img.Pix); i += 4 {
		alpha := img.Pix[i+3]
		if alpha == 0 || alpha == sjvAlphaFull {
			continue
		}

		if alpha < sjvAlphaCut {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 0, 0, 0, 0

			continue
		}

		// Premultiplied pixels: scale the color back up to full alpha.
		for c := 0; c < 3; c++ {
			v := int(img.Pix[i+c]) * sjvAlphaFull / int(alpha)
			if v > sjvAlphaFull {
				v = sjvAlphaFull
			}

			img.Pix[i+c] = uint8(v)
		}

		img.Pix[i+3] = sjvAlphaFull
	}

	return img
}
