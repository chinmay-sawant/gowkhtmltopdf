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

var sjvCrispRE = regexp.MustCompile(`(?i)shape-rendering\s*[:=]\s*["']?\s*crispedges`)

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
		start, end, ok := sjvNextTag(data, pos)
		if !ok {
			break
		}

		pos = end + 1

		var replacement string

		stack, replacement = sjvProcessTag(data, start, end, stack)
		if replacement != "" {
			out.Write(data[flush:start])
			out.WriteString(replacement)

			flush, changed = end+1, true
		}
	}

	if !changed {
		return data
	}

	out.Write(data[flush:])

	return out.Bytes()
}

func sjvNextTag(data []byte, pos int) (int, int, bool) {
	rel := bytes.IndexByte(data[pos:], '<')
	if rel < 0 {
		return 0, 0, false
	}

	start := pos + rel
	end, ok := emulateTagEnd101(data, start)

	return start, end, ok
}

func sjvProcessTag(data []byte, start, end int, stack []canvas.Matrix) ([]canvas.Matrix, string) {
	rawName, attrs, selfClose, isClose := emulateParseTag101(data, start, end)
	if isClose {
		if len(stack) > 1 {
			stack = stack[:len(stack)-1]
		}

		return stack, ""
	}

	if rawName == "" {
		return stack, ""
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

	if updated, changed := sjvRewriteAttrs(attrs, matrix); changed {
		return stack, emulateEmitTag101(rawName, updated, selfClose)
	}

	return stack, ""
}

func sjvRewriteAttrs(attrs []emulateAttr, matrix canvas.Matrix) ([]emulateAttr, bool) {
	changed := false

	if value, ok := emulateAttrOrStyle101(attrs, "vector-effect"); ok &&
		strings.EqualFold(strings.TrimSpace(value), "non-scaling-stroke") {
		scale := math.Sqrt(math.Abs(matrix.Det()))

		raw, has := emulateAttrOrStyle101(attrs, sjvWidth)
		width, wOK := sbLength(raw)

		if has && wOK && scale > 0 && math.Abs(scale-1) > 1e-9 {
			attrs = sjvSetWidth(attrs, strconv.FormatFloat(width/scale, 'f', -1, 64))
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

// sjvSetWidth states the stroke width so it wins over an authored one. An
// inline style beats a presentation attribute, so the value is appended
// to the style attribute when one exists.
func sjvSetWidth(attrs []emulateAttr, value string) []emulateAttr {
	out := append([]emulateAttr(nil), attrs...)

	for i := range out {
		if strings.EqualFold(out[i].name, sjvWidth) {
			out[i].value = value
		}
	}

	for i := range out {
		if strings.EqualFold(out[i].name, "style") {
			out[i].value = strings.TrimRight(strings.TrimSpace(out[i].value), ";") + ";" + sjvWidth + ":" + value

			return out
		}
	}

	for i := range out {
		if strings.EqualFold(out[i].name, sjvWidth) {
			return out
		}
	}

	return append(out, emulateAttr{name: sjvWidth, value: value})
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

	for offset := 0; offset+3 < len(img.Pix); offset += 4 {
		alpha := img.Pix[offset+3]
		if alpha == 0 || alpha == sjvAlphaFull {
			continue
		}

		if alpha < sjvAlphaCut {
			img.Pix[offset], img.Pix[offset+1], img.Pix[offset+2], img.Pix[offset+3] = 0, 0, 0, 0

			continue
		}

		// Premultiplied pixels: scale the color back up to full alpha.
		for channel := range 3 {
			value := uint16(img.Pix[offset+channel]) * sjvAlphaFull / uint16(alpha)
			if value <= sjvAlphaFull {
				img.Pix[offset+channel] = uint8(value)
			} else {
				img.Pix[offset+channel] = sjvAlphaFull
			}
		}

		img.Pix[offset+3] = sjvAlphaFull
	}

	return img
}
