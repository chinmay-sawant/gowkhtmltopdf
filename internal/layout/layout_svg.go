//nolint:all // inline SVG serialize+raster path
package layout

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/svg"
	"github.com/tdewolff/canvas"
)

const cssTagSVG = "svg"

// buildInlineSVG rasterizes an inline <svg> subtree (with cascade presentation
// props baked into attributes). When paint is false, only size/imgRef are
// filled so the inline line placer can emit at the final position (same
// contract as buildImage); painting at (0,0) here left stray SVGs on the
// masthead and hid logo.png.
func (e *engine) buildInlineSVG(node *html.Node, sty ResolvedStyle, posX, posY float64, paint bool) *box {
	boxNode := &box{ //nolint:exhaustruct // intentional zero fields
		node: node, style: e.stylePtr(node), kind: boxKindReplaced, x: posX, y: posY,
	}

	data := e.serializeInlineSVG(node)
	ref := &imageRef{src: "#inline-svg"} //nolint:exhaustruct // synthetic raster
	if png, pw, ph, err := svg.Rasterize(data, 1024); err == nil && len(png) > 0 {
		ref.data, ref.w, ref.h = png, pw, ph
	}
	boxNode.img = ref

	size := e.usedInlineSVGSize(node, sty, ref)
	padL := e.scalePt(sty.PaddingLeft)
	padR := e.scalePt(sty.PaddingRight)
	padT := e.scalePt(sty.PaddingTop)
	padB := e.scalePt(sty.PaddingBottom)
	borderL := e.scalePt(borderPaint(sty.BorderLeft))
	borderR := e.scalePt(borderPaint(sty.BorderRight))
	borderT := e.scalePt(borderPaint(sty.BorderTop))
	borderB := e.scalePt(borderPaint(sty.BorderBottom))
	boxNode.w = size.w + padL + padR + borderL + borderR
	boxNode.height = size.h + padT + padB + borderT + borderB

	if paint && ref.data != nil && !e.noEmit && !hidesPaint(&sty) {
		imgX := posX + borderL + padL
		imgY := posY + borderT + padT
		opStart := len(e.ops)
		e.add((Op{ //nolint:exhaustruct // intentional zero fields
			Kind: OpImage, X: imgX, Y: imgY, W: size.w, H: size.h,
		}).withImage(ref.data, ref.w, ref.h, "").withImageRendering(sty.ImageRendering))
		e.prependChrome(opStart, boxNode, sty, posX, posY, boxNode.w, boxNode.height)
	}

	return boxNode
}

// usedInlineSVGSize prefers width/height attributes (CSS px), then the
// raster intrinsic size, then a small fallback.
func (e *engine) usedInlineSVGSize(node *html.Node, sty ResolvedStyle, ref *imageRef) imageUsedSize {
	// Attribute lengths are CSS px → pt, then zoomed like other style lengths.
	wAttr := e.scalePt(parseSVGLengthPx(node.Attribute("width")))
	hAttr := e.scalePt(parseSVGLengthPx(node.Attribute("height")))
	if sty.Width >= 0 {
		wAttr = e.scalePt(sty.Width)
	} else if sty.WidthPercent >= 0 && e.opts.Width > 0 {
		wAttr = e.opts.Width * sty.WidthPercent / 100
	}
	if sty.Height >= 0 {
		hAttr = e.scalePt(sty.Height)
	}

	intrW, intrH := 0.0, 0.0
	if ref != nil && ref.w > 0 && ref.h > 0 {
		intrW = e.scalePt(pxToPt(float64(ref.w)))
		intrH = e.scalePt(pxToPt(float64(ref.h)))
	}
	if wAttr <= 0 {
		wAttr = intrW
	}
	if hAttr <= 0 {
		hAttr = intrH
	}
	if wAttr <= 0 {
		wAttr = e.scalePt(pxToPt(64))
	}
	if hAttr <= 0 {
		hAttr = e.scalePt(pxToPt(28))
	}

	// Max constraints clamp the used size exactly like usedImageSize does for
	// <img>: a one-dimensional constraint scales the other axis by the used
	// ratio, so max-height 100pt on a 200x200 svg yields 100x100.
	size := imageUsedSize{w: wAttr, h: hAttr}
	cssW := sty.Width >= 0
	if sty.WidthPercent >= 0 && e.imageContainingWidth() > 0 {
		cssW = true
	}
	size = clampImageWidth(size, e.imageMaxWidth(sty, cssW))
	size = clampImageHeight(e, size, sty)

	return size
}

func parseSVGLengthPx(raw string) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	raw = strings.TrimSuffix(raw, "px")
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v <= 0 {
		return 0
	}

	return pxToPt(v)
}

// serializeInlineSVG emits SVG XML for canvas rasterization, baking resolved
// fill/stroke presentation props onto each element as attributes.
func (e *engine) serializeInlineSVG(node *html.Node) []byte {
	var b bytes.Buffer
	e.writeSVGNode(&b, node, 1)

	return b.Bytes()
}

// svgGeomPropNames lists the geometry properties in bake order.
var svgGeomPropNames = [7]string{"cx", "cy", "r", "rx", "ry", "x", "y"}

// Geometry override bits for svgGeomOverrides.geomSet.
const (
	svgGeomBitCx uint8 = 1 << iota
	svgGeomBitCy
	svgGeomBitR
	svgGeomBitRx
	svgGeomBitRy
	svgGeomBitX
	svgGeomBitY
)

// svgGeomOverrides carries the effective CSS geometry, marker, path-length,
// and vector-effect values read from one element inline style attribute.
// A set value is the last valid declaration for its property, so a malformed
// later declaration leaves an earlier valid one (or the presentation
// attribute) in place. dashFactor and widthFactor fold the path-length
// normalization and the non-scaling-stroke correction into the stroke and
// dash attributes the canvas rasterizer does read.
type svgGeomOverrides struct {
	cx, cy, r, rx, ry, x, y string
	geomSet                 uint8
	d                       string
	hasD                    bool
	pathLength              string
	hasPathLength           bool
	vectorEffect            string
	hasVectorEffect         bool
	markers                 [3]string
	markerSet               [3]bool
	dashFactor              float64
	widthFactor             float64
}

func svgGeomBitFor(prop string) uint8 {
	switch prop {
	case "cx":
		return svgGeomBitCx
	case "cy":
		return svgGeomBitCy
	case "r":
		return svgGeomBitR
	case "rx":
		return svgGeomBitRx
	case "ry":
		return svgGeomBitRy
	case "x":
		return svgGeomBitX
	case "y":
		return svgGeomBitY
	default:
		return 0
	}
}

// svgInlineValidValue scans one inline style attribute for prop and returns
// the canonical form of its last declaration that valid accepts. The scan
// shares the attribute backing string, so it allocates nothing.
func svgInlineValidValue(styleAttr, prop string, valid func(string) (string, bool)) (string, bool) {
	var result string

	found := false
	start := 0

	for i := 0; i <= len(styleAttr); i++ {
		if i < len(styleAttr) && styleAttr[i] != ';' {
			continue
		}

		name, value, ok := strings.Cut(styleAttr[start:i], ":")
		start = i + 1

		if !ok || !strings.EqualFold(strings.TrimSpace(name), prop) {
			continue
		}

		if v, validOK := valid(strings.TrimSpace(value)); validOK {
			result, found = v, true
		}
	}

	return result, found
}

// svgInlineMarkerValues folds marker and its three longhands in declaration
// order: the shorthand sets all three slots, a later longhand replaces its
// slot, and an invalid value changes nothing.
func svgInlineMarkerValues(styleAttr string, o *svgGeomOverrides) {
	start := 0

	for i := 0; i <= len(styleAttr); i++ {
		if i < len(styleAttr) && styleAttr[i] != ';' {
			continue
		}

		name, value, ok := strings.Cut(styleAttr[start:i], ":")
		start = i + 1

		if !ok {
			continue
		}

		v, validOK := svgMarkerValue(strings.TrimSpace(value))
		if !validOK {
			continue
		}

		switch strings.ToLower(strings.TrimSpace(name)) {
		case "marker":
			o.markers = [3]string{v, v, v}
			o.markerSet = [3]bool{true, true, true}
		case "marker-start":
			o.markers[0], o.markerSet[0] = v, true
		case "marker-mid":
			o.markers[1], o.markerSet[1] = v, true
		case "marker-end":
			o.markers[2], o.markerSet[2] = v, true
		}
	}
}

// svgMarkerValue accepts none or a url(...) reference. Only url(#id) refs
// reach the canvas marker renderer; anything else means no marker.
func svgMarkerValue(raw string) (string, bool) {
	v := strings.TrimSpace(raw)
	if strings.EqualFold(v, "none") {
		return "none", true
	}

	if strings.HasPrefix(strings.ToLower(v), "url(") && strings.HasSuffix(v, ")") {
		return v, true
	}

	return "", false
}

// svgClipPathURLValue accepts one clip-path url(#id) reference in the
// exact form the SVG clip resolver reads. The HTML clip-path cascade
// stores only basic shapes, so an inline url() declaration would
// otherwise be lost when the style attribute is dropped.
func svgClipPathURLValue(raw string) (string, bool) {
	v := strings.TrimSpace(raw)
	lower := strings.ToLower(v)

	if !strings.HasPrefix(lower, "url(#") || !strings.HasSuffix(lower, ")") {
		return "", false
	}

	id := strings.TrimSpace(v[len("url(#") : len(v)-1])
	if id == "" || strings.ContainsAny(id, " \t\"'<>&") {
		return "", false
	}

	return v, true
}

// svgClipRuleValue accepts the two clip-rule keywords a clipPath child
// may carry into the resolver.
func svgClipRuleValue(raw string) (string, bool) {
	switch v := strings.ToLower(strings.TrimSpace(raw)); v {
	case "nonzero", "evenodd":
		return v, true
	}

	return "", false
}

// svgGeomLengthValue validates a CSS geometry value for the cx/cy/x/y bake.
// Only units the canvas rasterizer resolves (plain numbers, px, pt, pc, cm,
// mm, q, in, %) pass: font and viewport units stay unbaked so a value the
// rasterizer would misread never changes pixels.
func svgGeomLengthValue(raw string) (string, bool) {
	v := strings.TrimSpace(raw)
	if v == "" || strings.ContainsAny(v, " \t\n") {
		return "", false
	}

	num, unit := svgSplitBakeUnit(v)
	if _, err := strconv.ParseFloat(num, 64); err != nil {
		return "", false
	}

	switch unit {
	case "", "px", "pt", "pc", "cm", "mm", "q", "in", "%":
		return v, true
	}

	return "", false
}

// svgGeomNonNegativeLength validates a CSS geometry value for r/rx/ry. A
// negative radius is invalid per SVG2 and is dropped.
func svgGeomNonNegativeLength(raw string) (string, bool) {
	v, ok := svgGeomLengthValue(raw)
	if !ok {
		return "", false
	}

	num, _ := svgSplitBakeUnit(v)

	f, err := strconv.ParseFloat(num, 64)
	if err != nil || f < 0 {
		return "", false
	}

	return v, true
}

// svgSplitBakeUnit splits a length into its numeric text and lowercase unit.
func svgSplitBakeUnit(v string) (string, string) {
	if strings.HasSuffix(v, "%") {
		return v[:len(v)-1], "%"
	}

	i := len(v)
	for i > 0 {
		c := v[i-1]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			i--
		} else {
			break
		}
	}

	return v[:i], strings.ToLower(v[i:])
}

// svgGeomPathData returns the path data inside path("...") or path('...').
// none and any other shape are not path data.
func svgGeomPathData(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "none") {
		return "", false
	}

	if !strings.HasPrefix(strings.ToLower(raw), "path(") || !strings.HasSuffix(raw, ")") {
		return "", false
	}

	inner := strings.TrimSpace(raw[len("path(") : len(raw)-1])
	inner = strings.Trim(inner, `"'`)
	if strings.TrimSpace(inner) == "" {
		return "", false
	}

	return inner, true
}

// svgGeomPathLengthValue accepts none, or a number that is at least 0 (a
// bare number or px length), and returns the canonical pathLength text.
func svgGeomPathLengthValue(raw string) (string, bool) {
	text := strings.ToLower(strings.TrimSpace(raw))
	if text == "none" {
		return "none", true
	}

	f, err := strconv.ParseFloat(strings.TrimSuffix(text, "px"), 64)
	if err != nil || f < 0 {
		return "", false
	}

	return strconv.FormatFloat(f, 'g', -1, 64), true
}

// svgGeomVectorEffectValue accepts the two values Chrome ships.
func svgGeomVectorEffectValue(raw string) (string, bool) {
	switch v := strings.ToLower(strings.TrimSpace(raw)); v {
	case "none", "non-scaling-stroke":
		return v, true
	}

	return "", false
}

// svgNodeAttrValue reads one attribute by exact key, falling back to the
// lowercase key the HTML parser may have stored for the two camelCase names
// this serializer looks up.
func svgNodeAttrValue(node *html.Node, name string) (string, bool) {
	if v, ok := node.Attrs[name]; ok {
		return v, true
	}

	switch name {
	case "viewBox":
		v, ok := node.Attrs["viewbox"]

		return v, ok
	case "pathLength":
		v, ok := node.Attrs["pathlength"]

		return v, ok
	default:
		return "", false
	}
}

// svgRootScale is how many device units one user unit covers at the root
// svg: the width over the viewBox width, averaged with the height ratio. It
// is 1 when either side is missing or unreadable.
func svgRootScale(node *html.Node) float64 {
	boxText, ok := svgNodeAttrValue(node, "viewBox")
	if !ok {
		return 1
	}

	box := strings.FieldsFunc(boxText, func(r rune) bool { return r == ' ' || r == ',' })
	if len(box) != 4 {
		return 1
	}

	boxW, errW := strconv.ParseFloat(box[2], 64)
	boxH, errH := strconv.ParseFloat(box[3], 64)
	if errW != nil || errH != nil || boxW <= 0 || boxH <= 0 {
		return 1
	}

	scaleX, scaleY := 1.0, 1.0

	if wRaw, ok := svgNodeAttrValue(node, "width"); ok {
		if w, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(wRaw), "px"), 64); err == nil && w > 0 {
			scaleX = w / boxW
		}
	}

	if hRaw, ok := svgNodeAttrValue(node, "height"); ok {
		if h, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(hRaw), "px"), 64); err == nil && h > 0 {
			scaleY = h / boxH
		}
	}

	return math.Sqrt(scaleX * scaleY)
}

// svgGeomNum resolves one geometry number for length measurement: the CSS
// override when set, else the presentation attribute, else 0. A value that
// does not parse as a plain number (percent, other units) measures as 0.
func svgGeomNum(node *html.Node, name, override string, hasOverride bool) float64 {
	raw := override

	if !hasOverride {
		v, ok := svgNodeAttrValue(node, name)
		if !ok {
			return 0
		}

		raw = v
	}

	f, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(raw), "px"), 64)
	if err != nil {
		return 0
	}

	return f
}

func svgGeomHas(node *html.Node, prop string, o *svgGeomOverrides) (string, bool) {
	switch prop {
	case "cx":
		return o.cx, o.geomSet&svgGeomBitCx != 0
	case "cy":
		return o.cy, o.geomSet&svgGeomBitCy != 0
	case "r":
		return o.r, o.geomSet&svgGeomBitR != 0
	case "rx":
		return o.rx, o.geomSet&svgGeomBitRx != 0
	case "ry":
		return o.ry, o.geomSet&svgGeomBitRy != 0
	case "x":
		return o.x, o.geomSet&svgGeomBitX != 0
	case "y":
		return o.y, o.geomSet&svgGeomBitY != 0
	default:
		return "", false
	}
}

// svgShapeLength measures one shape in user units for path-length dash
// normalization. Only leaf shapes with plain-number geometry measure; the
// second return is false when the shape cannot be measured.
func svgShapeLength(node *html.Node, o *svgGeomOverrides) (float64, bool) {
	switch node.Name {
	case svgShapePathTag:
		d := node.Attribute("d")
		if o.hasD {
			d = o.d
		}

		return svgPathDataLength(d)
	case namedFlowKeywordLine:
		return math.Hypot(
			svgGeomNum(node, "x2", "", false)-svgGeomNum(node, "x1", "", false),
			svgGeomNum(node, "y2", "", false)-svgGeomNum(node, "y1", "", false),
		), true
	case listStyleCircle:
		rRaw, hasR := svgGeomHas(node, "r", o)

		return 2 * math.Pi * svgGeomNum(node, "r", rRaw, hasR), true
	case shapeEllipseKeyword:
		rxRaw, hasRx := svgGeomHas(node, "rx", o)
		ryRaw, hasRy := svgGeomHas(node, "ry", o)
		rx := svgGeomNum(node, "rx", rxRaw, hasRx)
		ry := svgGeomNum(node, "ry", ryRaw, hasRy)
		if rx+ry <= 0 {
			return 0, false
		}

		h := math.Pow(rx-ry, 2) / math.Pow(rx+ry, 2)

		return math.Pi * (rx + ry) * (1 + 3*h/(10+math.Sqrt(4-3*h))), true
	case objectViewBoxRectShape:
		width := svgGeomNum(node, "width", "", false)
		height := svgGeomNum(node, "height", "", false)
		rxRaw, hasRx := svgGeomHas(node, "rx", o)
		ryRaw, hasRy := svgGeomHas(node, "ry", o)
		corner := svgGeomNum(node, "rx", rxRaw, hasRx)
		cornerY := svgGeomNum(node, "ry", ryRaw, hasRy)

		if corner == 0 {
			corner = cornerY
		}

		if cornerY == 0 {
			cornerY = corner
		}

		if corner != cornerY {
			return 0, false
		}

		corner = math.Min(corner, math.Min(width, height)/2)

		return 2*(width-2*corner) + 2*(height-2*corner) + 2*math.Pi*corner, true
	case polygonKeyword, "polyline":
		return svgPointsLength(node.Attribute("points"), node.Name == polygonKeyword)
	default:
		return 0, false
	}
}

// svgPathDataLength measures path data through the canvas parser. The
// parser can panic on malformed data, so a recover turns that into no
// measurement instead of a failed conversion.
func svgPathDataLength(d string) (length float64, ok bool) {
	defer func() {
		if recover() != nil {
			length, ok = 0, false
		}
	}()

	p, err := canvas.ParseSVGPath(d)
	if err != nil {
		return 0, false
	}

	return p.Length(), true
}

func svgPointsLength(points string, closed bool) (float64, bool) {
	fields := strings.FieldsFunc(points, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n'
	})
	if len(fields) < 4 || len(fields)%2 != 0 {
		return 0, false
	}

	coords := make([]float64, len(fields))

	for idx, field := range fields {
		num, err := strconv.ParseFloat(field, 64)
		if err != nil {
			return 0, false
		}

		coords[idx] = num
	}

	total := 0.0

	for idx := 2; idx < len(coords); idx += 2 {
		total += math.Hypot(coords[idx]-coords[idx-2], coords[idx+1]-coords[idx-1])
	}

	if closed {
		total += math.Hypot(coords[0]-coords[len(coords)-2], coords[1]-coords[len(coords)-1])
	}

	return total, true
}

// svgScaleNumberList multiplies every number in a dash list by factor. ok is
// false when a value does not parse, leaving the authored value untouched.
func svgScaleNumberList(value string, factor float64) (string, bool) {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t'
	})
	if len(fields) == 0 {
		return "", false
	}

	parts := make([]string, 0, len(fields))

	for _, field := range fields {
		num, err := strconv.ParseFloat(strings.TrimSuffix(field, "px"), 64)
		if err != nil {
			return "", false
		}

		parts = append(parts, strconv.FormatFloat(num*factor, 'g', -1, 64))
	}

	return strings.Join(parts, " "), true
}

// svgComputeOverrides reads one element inline style and folds the
// path-length and vector-effect corrections into dash and width factors.
// The canvas rasterizer implements neither property, so the serializer
// applies them to the stroke attributes it does read: path-length rescales
// dashes by actual/declared, non-scaling-stroke divides the stroke width
// by the root scale so it keeps its device size. The canvas rasterizer
// also multiplies dash lengths by the stroke width (canvas.ScaleDash), so
// written dashes are divided by the authored stroke width and land back
// on their user-unit values; the vector-effect factor cancels in that
// division because the written width carries it too.
func (e *engine) svgComputeOverrides(node *html.Node, rootScale float64) svgGeomOverrides {
	o := svgGeomOverrides{dashFactor: 1, widthFactor: 1} //nolint:exhaustruct // factor defaults

	styleAttr := node.Attrs["style"]
	if styleAttr != "" {
		if v, ok := svgInlineValidValue(styleAttr, "cx", svgGeomLengthValue); ok {
			o.cx, o.geomSet = v, o.geomSet|svgGeomBitCx
		}

		if v, ok := svgInlineValidValue(styleAttr, "cy", svgGeomLengthValue); ok {
			o.cy, o.geomSet = v, o.geomSet|svgGeomBitCy
		}

		if v, ok := svgInlineValidValue(styleAttr, "r", svgGeomNonNegativeLength); ok {
			o.r, o.geomSet = v, o.geomSet|svgGeomBitR
		}

		if v, ok := svgInlineValidValue(styleAttr, "rx", svgGeomNonNegativeLength); ok {
			o.rx, o.geomSet = v, o.geomSet|svgGeomBitRx
		}

		if v, ok := svgInlineValidValue(styleAttr, "ry", svgGeomNonNegativeLength); ok {
			o.ry, o.geomSet = v, o.geomSet|svgGeomBitRy
		}

		if v, ok := svgInlineValidValue(styleAttr, "x", svgGeomLengthValue); ok {
			o.x, o.geomSet = v, o.geomSet|svgGeomBitX
		}

		if v, ok := svgInlineValidValue(styleAttr, "y", svgGeomLengthValue); ok {
			o.y, o.geomSet = v, o.geomSet|svgGeomBitY
		}

		if node.Name == svgShapePathTag {
			o.d, o.hasD = svgInlineValidValue(styleAttr, "d", svgGeomPathData)
		}

		o.pathLength, o.hasPathLength = svgInlineValidValue(styleAttr, "path-length", svgGeomPathLengthValue)
		o.vectorEffect, o.hasVectorEffect = svgInlineValidValue(styleAttr, svgVectorEffectProperty, svgGeomVectorEffectValue)
		svgInlineMarkerValues(styleAttr, &o)
	}

	// Stylesheet declarations seed any slot the inline style did not
	// set, mirroring the cascade order (inline style wins).
	if sty := e.stylePtr(node); sty != nil {
		seedGeom := func(field string, bit uint8, dst *string) {
			if field != "" && o.geomSet&bit == 0 {
				*dst, o.geomSet = field, o.geomSet|bit
			}
		}

		seedGeom(sty.SVGCx, svgGeomBitCx, &o.cx)
		seedGeom(sty.SVGCy, svgGeomBitCy, &o.cy)
		seedGeom(sty.SVGR, svgGeomBitR, &o.r)
		seedGeom(sty.SVGRx, svgGeomBitRx, &o.rx)
		seedGeom(sty.SVGRy, svgGeomBitRy, &o.ry)
		seedGeom(sty.SVGX, svgGeomBitX, &o.x)
		seedGeom(sty.SVGY, svgGeomBitY, &o.y)

		if !o.hasD && sty.SVGD != "" {
			o.d, o.hasD = sty.SVGD, true
		}

		if !o.hasPathLength && sty.SVGPathLength != "" {
			o.pathLength, o.hasPathLength = sty.SVGPathLength, true
		}

		if !o.hasVectorEffect && sty.SVGVectorEffect != "" {
			o.vectorEffect, o.hasVectorEffect = sty.SVGVectorEffect, true
		}

		stored := [3]string{sty.SVGMarkerStart, sty.SVGMarkerMid, sty.SVGMarkerEnd}
		for i := range stored {
			if !o.markerSet[i] && stored[i] != "" {
				o.markers[i], o.markerSet[i] = stored[i], true
			}
		}
	}

	// 99.2.9 marker-side: resolve the seeded marker slots against the
	// ancestor markers for marked shapes (marker_side_resolve.go).
	e.applyMarkerSideResolution(node, &o)

	declared, hasDeclared := 0.0, false

	if o.hasPathLength {
		if o.pathLength != "none" {
			declared, _ = strconv.ParseFloat(o.pathLength, 64)
			hasDeclared = declared > 0
		}
	} else if raw, ok := svgNodeAttrValue(node, "pathLength"); ok {
		if v, validOK := svgGeomPathLengthValue(raw); validOK && v != "none" {
			declared, _ = strconv.ParseFloat(v, 64)
			hasDeclared = declared > 0
		}
	}

	effect := o.vectorEffect

	if !o.hasVectorEffect {
		if raw, ok := node.Attrs[svgVectorEffectProperty]; ok {
			effect = strings.ToLower(strings.TrimSpace(raw))
		}
	}

	if effect == "non-scaling-stroke" && rootScale > 0 && math.Abs(rootScale-1) > 1e-9 {
		o.widthFactor = 1 / rootScale
	}

	plenFactor := 1.0

	dash, hasDash := node.Attrs["stroke-dasharray"]
	hasDash = hasDash && !strings.EqualFold(strings.TrimSpace(dash), "none")

	if hasDeclared && hasDash {
		if actual, measured := svgShapeLength(node, &o); measured && actual > 0 {
			plenFactor = actual / declared
		}
	}

	if hasDash {
		if authoredWidth := e.svgAuthoredStrokeWidth(node); authoredWidth > 0 {
			o.dashFactor = plenFactor / authoredWidth
		}
	}

	return o
}

// svgAuthoredStrokeWidth resolves the stroke width the serializer writes
// for one element: the presentation attribute when present, else the
// cascaded CSS width, else the canvas default of 1. A width that does not
// parse as a plain number resolves to the default (the canvas would scale
// it against the viewport diagonal instead).
func (e *engine) svgAuthoredStrokeWidth(node *html.Node) float64 {
	if raw, ok := node.Attrs["stroke-width"]; ok {
		if w, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(raw), "px"), 64); err == nil && w > 0 {
			return w
		}
	}

	if e.hasStyle(node) {
		if st := e.stylePtr(node); st.StrokeWidthSet && st.StrokeWidth > 0 {
			return st.StrokeWidth
		}
	}

	return 1
}

func (e *engine) writeSVGNode(b *bytes.Buffer, node *html.Node, rootScale float64) {
	if node == nil {
		return
	}
	switch node.Type {
	case html.TextNode:
		b.WriteString(escapeXML(node.Text))
	case html.ElementNode:
		if node.Name == cssTagSVG {
			rootScale = svgRootScale(node)
		}

		tagStart := b.Len()
		overrides := e.svgComputeOverrides(node, rootScale)

		b.WriteByte('<')
		b.WriteString(node.Name)
		written := map[string]bool{}
		for k, v := range node.Attrs {
			if k == "style" {
				continue
			}

			// CSS geometry wins over the presentation attribute: a valid
			// inline declaration suppresses the attribute and is baked
			// below. pathLength, vector-effect, and the marker shorthand
			// are consumed by the serializer instead of reaching the
			// canvas, which has no case for any of them.
			if e.hasStyle(node) {
				stc := e.stylePtr(node)
				if (k == "fill" && stc.FillSet) ||
					(k == "fill-opacity" && stc.FillOpacitySet) ||
					(node.Name == "stop" && k == "stop-color" && stc.SVGStopColor != "") ||
					(node.Name == "stop" && k == "stop-opacity" && stc.SVGStopOpacity != "") ||
					(strings.EqualFold(node.Name, "feFlood") && k == "flood-color" && stc.SVGFloodColor != "") ||
					(strings.EqualFold(node.Name, "feFlood") && k == "flood-opacity" && stc.SVGFloodOpacity != "") ||
					(strings.HasSuffix(strings.ToLower(node.Name), "lighting") && k == "lighting-color" && stc.LightingColor != "") {
					continue
				}
			}

			if overrides.geomSet&svgGeomBitFor(k) != 0 {
				continue
			}

			if k == "d" && overrides.hasD {
				continue
			}

			if k == "pathLength" || k == "pathlength" || k == "marker" {
				continue
			}

			if idx := svgMarkerIndex(k); idx >= 0 && overrides.markerSet[idx] {
				continue
			}

			if k == "stroke-width" && overrides.widthFactor != 1 {
				if w, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "px"), 64); err == nil {
					v = strconv.FormatFloat(w*overrides.widthFactor, 'g', -1, 64)
				}
			}

			if (k == "stroke-dasharray" || k == "stroke-dashoffset") && overrides.dashFactor != 1 {
				if scaled, ok := svgScaleNumberList(v, overrides.dashFactor); ok {
					v = scaled
				}
			}

			outKey := svgSerializedAttrName(k)

			b.WriteByte(' ')
			b.WriteString(outKey)
			b.WriteString(`="`)
			b.WriteString(escapeXML(v))
			b.WriteByte('"')
			written[outKey] = true
		}
		if node.Name == cssTagSVG && !written["xmlns"] {
			b.WriteString(` xmlns="http://www.w3.org/2000/svg"`)
		}
		e.writeSVGPresentationAttrs(b, node, written, &overrides)
		e.writeSVGGeomOverrides(b, node, written, &overrides)
		if len(node.Children) == 0 {
			if splitSVGMarkerShape(b, tagStart) {
				return
			}
			b.WriteString("/>")
			return
		}
		b.WriteByte('>')
		for _, c := range node.Children {
			e.writeSVGNode(b, c, rootScale)
		}
		b.WriteString("</")
		b.WriteString(node.Name)
		b.WriteByte('>')
	}
}

// svgSerializedAttrName restores the camelCase spelling of the SVG
// attributes the canvas parser looks up by exact key. The local HTML parser
// lowercases attribute names and has no foreign-content case table, so
// refX arrives as refx and the canvas would miss it.
func svgSerializedAttrName(name string) string {
	switch name {
	case "refx":
		return "refX"
	case "refy":
		return "refY"
	case "markerwidth":
		return "markerWidth"
	case "markerheight":
		return "markerHeight"
	case "markerunits":
		return "markerUnits"
	case "viewbox":
		return "viewBox"
	default:
		return name
	}
}

func svgMarkerIndex(prop string) int {
	switch prop {
	case "marker-start":
		return 0
	case "marker-mid":
		return 1
	case "marker-end":
		return 2
	default:
		return -1
	}
}

func (e *engine) writeSVGPresentationAttrs(b *bytes.Buffer, node *html.Node, written map[string]bool, overrides *svgGeomOverrides) {
	// Inline clip-path url(#id) and clip-rule on a clipPath child reach
	// the SVG rasterizer as attributes: the HTML cascade stores neither
	// (clip-path url() is not a basic shape), and the style attribute
	// itself is never serialized. Mirrors upstream layout_svg.go
	// clip-path / clip-rule bakes.
	if !written["clip-path"] {
		if v, ok := svgInlineValidValue(node.Attrs["style"], "clip-path", svgClipPathURLValue); ok {
			fmt.Fprintf(b, ` clip-path="%s"`, escapeXML(v))
			written["clip-path"] = true
		}
	}

	if node.Parent != nil && strings.EqualFold(node.Parent.Name, "clipPath") && !written[clipRuleProp] {
		rule, ok := svgInlineValidValue(node.Attrs["style"], clipRuleProp, svgClipRuleValue)
		if !ok && e.hasStyle(node) && e.stylePtr(node).ClipRule == "evenodd" {
			rule, ok = "evenodd", true
		}

		if ok {
			fmt.Fprintf(b, ` clip-rule="%s"`, escapeXML(rule))
			written[clipRuleProp] = true
		}
	}

	if !e.hasStyle(node) {
		return
	}

	st := e.stylePtr(node)
	if st.FillSet && !written["fill"] {
		if st.FillOpacity == 0 && st.Fill == [3]float64{} {
			b.WriteString(` fill="none"`)
		} else {
			fmt.Fprintf(b, ` fill="%s"`, cssColorHex(st.Fill))
		}
	}
	if st.FillOpacity >= 0 && st.FillOpacity < 1 && !written["fill-opacity"] {
		fmt.Fprintf(b, ` fill-opacity="%g"`, st.FillOpacity)
	}
	// Upstream precedence (svg_paint_ext.go): ordinary stroke wins over
	// stroke-image, which wins over stroke-color. StrokeColorOnly tells
	// the last two apart inside the shared Stroke field.
	if st.StrokeSet && !written[strokeProperty] &&
		!(st.StrokeColorOnly && svgStrokeImageAttr(st) != "") {
		if st.StrokeOpacity == 0 && st.Stroke == [3]float64{} {
			b.WriteString(` stroke="none"`)
		} else {
			fmt.Fprintf(b, ` stroke="%s"`, cssColorHex(st.Stroke))
		}
	}
	if st.StrokeWidthSet && st.StrokeWidth > 0 && !written["stroke-width"] {
		fmt.Fprintf(b, ` stroke-width="%g"`, st.StrokeWidth*overrides.widthFactor)
	}
	if st.StrokeOpacity >= 0 && st.StrokeOpacity < 1 && !written[strokeOpacityProperty] {
		fmt.Fprintf(b, ` stroke-opacity="%g"`, st.StrokeOpacity)
	}

	if dash := svgStrokeDashArrayAttr(st); dash != "" && !written["stroke-dasharray"] {
		fmt.Fprintf(b, ` stroke-dasharray="%s"`, dash)
	}

	if st.StrokeDashOffset != 0 && !written["stroke-dashoffset"] {
		fmt.Fprintf(b, ` stroke-dashoffset="%g"`, st.StrokeDashOffset)
	}

	if st.StrokeLineCap != "" && !written["stroke-linecap"] {
		fmt.Fprintf(b, ` stroke-linecap="%s"`, escapeXML(st.StrokeLineCap))
	}

	// Canvas applies stroke-miterlimit only when it precedes
	// stroke-linejoin in the attribute list, so emit the limit first.
	if st.StrokeMiterLimit >= 1 && !written["stroke-miterlimit"] {
		fmt.Fprintf(b, ` stroke-miterlimit="%g"`, st.StrokeMiterLimit)
	}

	// The svg package applies these itself (non-scaling stroke under group
	// transforms, baseline shifts), so hand over the computed values.
	if v := strings.TrimSpace(st.SVGVectorEffect); v != "" && !strings.EqualFold(v, "none") && !written[svgVectorEffectProperty] {
		fmt.Fprintf(b, ` vector-effect="%s"`, escapeXML(v))
	}

	if v := strings.TrimSpace(st.DominantBaseline); v != "" && v != "auto" && !written["dominant-baseline"] {
		fmt.Fprintf(b, ` dominant-baseline="%s"`, escapeXML(v))
	}

	if st.StrokeLineJoin != "" && !written["stroke-linejoin"] {
		fmt.Fprintf(b, ` stroke-linejoin="%s"`, escapeXML(st.StrokeLineJoin))
	}

	if align := svgStrokeAlignmentValue(st); align != "" && !written[strokeAlignmentProperty] && !written[strokeAlignProperty] {
		fmt.Fprintf(b, ` stroke-alignment="%s"`, align)
	}

	if corner := svgStrokeDashCornerValue(st); corner != "" && !written[strokeDashCornerProperty] {
		fmt.Fprintf(b, ` stroke-dash-corner="%s"`, escapeXML(corner))
	}

	if justify := svgStrokeDashJustifyValue(st); justify != "" && !written[strokeDashJustifyProperty] {
		fmt.Fprintf(b, ` stroke-dash-justify="%s"`, escapeXML(justify))
	}

	if !written[strokeProperty] && !(st.StrokeSet && !st.StrokeColorOnly) {
		if attr := svgStrokeImageAttr(st); attr != "" {
			fmt.Fprintf(b, ` stroke="%s"`, escapeXML(attr))
		}
	}

	bake := func(name, val string) {
		if val != "" && !written[name] {
			fmt.Fprintf(b, ` %s="%s"`, name, escapeXML(val))
			written[name] = true
		}
	}

	nodeName := strings.ToLower(node.Name)
	bake(fillRuleProperty, st.FillRule)
	bake(shapeRenderingProperty, st.ShapeRendering)
	bake(colorInterpolationProperty, st.ColorInterpolation)
	// Undeclared color-interpolation-filters writes nothing, mirroring
	// upstream layout_svg.go:481-489: declared sRGB/linearRGB bake, and
	// the rasterizer reads a missing attribute as linearRGB. Baking the
	// srgb initial unconditionally flipped the undeclared default to sRGB.
	if st.ColorInterpolationFiltersSet {
		bake(colorInterpolationFiltersProperty, st.ColorInterpolationFilters)
	}
	bake("paint-order", st.SVGPaintOrder)
	bake("fill-break", st.FillBreak)
	bake("fill-origin", st.FillOrigin)
	bake("fill-position", st.FillPosition)
	bake("fill-repeat", st.FillRepeat)
	bake("fill-size", st.FillSize)
	bake(strokeOriginProperty, svgStrokeFirstLayer(svgStrokeDraftValue(st, svgStrokeOriginKey)))
	bake(strokePositionProperty, svgStrokeFirstLayer(svgStrokeDraftValue(st, svgStrokePositionKey)))
	bake(strokeRepeatProperty, svgStrokeFirstLayer(svgStrokeDraftValue(st, svgStrokeRepeatKey)))
	bake(strokeSizeProperty, svgStrokeFirstLayer(svgStrokeDraftValue(st, svgStrokeSizeKey)))

	if nodeName == "text" || nodeName == "tspan" || nodeName == "textpath" {
		bake(textAnchorProperty, st.TextAnchor)
		bake("text-rendering", svgTextRenderingAttr(st))
		bake(baselineShiftProp, svgBaselineShiftAttr(st))
		if st.FontSize > 0 {
			bake("font-size", strconv.FormatFloat(st.FontSize*96.0/72.0, 'g', -1, 64))
		}

		if len(st.FontFamily) > 0 {
			bake("font-family", strings.Join(st.FontFamily, ", "))
		}
	}

	if nodeName == "tref" {
		bake(baselineShiftProp, svgBaselineShiftAttr(st))
	}

	if svgMarkedShapeName(nodeName) {
		bake(markerSideProp, svgMarkerSideAttr(st))
	}

	if nodeName == "text" {
		bake(strokeBreakProperty, svgStrokeDraftValue(st, svgStrokeBreakKey))
	}

	if nodeName == "stop" {
		bake("stop-color", st.SVGStopColor)
		bake("stop-opacity", st.SVGStopOpacity)
	}

	if nodeName == "feflood" {
		bake("flood-color", st.SVGFloodColor)
		bake("flood-opacity", st.SVGFloodOpacity)
	}

	if strings.HasSuffix(nodeName, "lighting") {
		bake("lighting-color", st.LightingColor)
	}

	if !st.FillSet {
		if first := strings.TrimSpace(firstSVGPaintListItem(st.SVGFillImage)); strings.HasPrefix(strings.ToLower(first), "url(") {
			bake("fill", first)
		}
	}
}

// writeSVGGeomOverrides bakes the effective inline CSS geometry and marker
// values as presentation attributes, one per property the canvas reads from
// attributes only. A CSS marker of none writes nothing (the attribute was
// suppressed in the loop above). The marker shorthand attribute expands
// onto every longhand neither CSS nor an authored longhand already set,
// because the canvas has no shorthand case.
func (e *engine) writeSVGGeomOverrides(b *bytes.Buffer, node *html.Node, written map[string]bool, o *svgGeomOverrides) {
	for _, prop := range svgGeomPropNames {
		v, ok := svgGeomHas(node, prop, o)
		if !ok || written[prop] {
			continue
		}

		fmt.Fprintf(b, ` %s="%s"`, prop, escapeXML(v))
		written[prop] = true
	}

	if o.hasD && node.Name == svgShapePathTag && !written["d"] {
		fmt.Fprintf(b, ` d="%s"`, escapeXML(o.d))
		written["d"] = true
	}

	// non-scaling-stroke with no authored width keeps the canvas default
	// width of 1 in device units: 1/rootScale in user units.
	if o.widthFactor != 1 && !written["stroke-width"] {
		fmt.Fprintf(b, ` stroke-width="%g"`, o.widthFactor)
		written["stroke-width"] = true
	}

	shorthand, hasShorthand := "", false

	if raw, ok := node.Attrs["marker"]; ok {
		if v, validOK := svgMarkerValue(raw); validOK && v != "none" {
			shorthand, hasShorthand = v, true
		}
	}

	for idx, prop := range [3]string{"marker-start", "marker-mid", "marker-end"} {
		if written[prop] {
			continue
		}

		v, use := "", false

		if o.markerSet[idx] {
			v, use = o.markers[idx], o.markers[idx] != "none"
		} else if hasShorthand {
			v, use = shorthand, true
		}

		if !use {
			continue
		}

		fmt.Fprintf(b, ` %s="%s"`, prop, escapeXML(v))
		written[prop] = true
	}
}

// svgMarkerNeedles are the serialized marker longhand prefixes the split
// counts, prebuilt so the count allocates nothing.
var svgMarkerNeedles = [3][]byte{
	[]byte(" marker-start=\""),
	[]byte(" marker-mid=\""),
	[]byte(" marker-end=\""),
}

// splitSVGMarkerShape rewrites the opening tag starting at tagStart when it
// carries two or more markers. The canvas applies markers in attribute map
// order and each application takes the last drawn layer as its path, so a
// second marker lands on the first marker copy instead of the shape. The
// shape is written once per marker: the first copy keeps the paint, the
// others are paint-free clones (zero-length dash) carrying one marker each.
func splitSVGMarkerShape(b *bytes.Buffer, tagStart int) bool {
	seg := b.Bytes()[tagStart:]

	count := 0

	for _, needle := range svgMarkerNeedles {
		count += bytes.Count(seg, needle)
	}

	if count < 2 {
		return false
	}

	open := string(seg)
	markers, base := svgExtractMarkerAttrs(open)

	stroke := "#000000"

	if v, ok := svgSegAttrValue(base, strokeProperty); ok && !strings.EqualFold(v, "none") {
		stroke = v
	}

	ghost := base
	for _, name := range []string{"id", "fill", strokeProperty, "stroke-dasharray"} {
		ghost = svgStripSegAttr(ghost, name)
	}

	b.Truncate(tagStart)
	b.WriteString(base)
	b.WriteString(markers[0])
	b.WriteString("/>")

	for _, marker := range markers[1:] {
		b.WriteString(ghost)
		b.WriteString(` fill="none" stroke="`)
		b.WriteString(escapeXML(stroke))
		b.WriteString(`" stroke-dasharray="0 100000"`)
		b.WriteString(marker)
		b.WriteString("/>")
	}

	return true
}

// svgExtractMarkerAttrs removes every marker longhand attribute from one
// opening tag, returning the removed ` name="value"` texts in tag order and
// the remaining tag text. marker-side is not a marker longhand and stays
// in the base tag (mirrors the upstream split regex in
// svg_presentation_paint.go).
func svgExtractMarkerAttrs(open string) ([]string, string) {
	var markers []string

	base := open

	for {
		idx := -1

		for _, needle := range svgMarkerNeedles {
			if at := strings.Index(base, string(needle)); at >= 0 && (idx < 0 || at < idx) {
				idx = at
			}
		}

		if idx < 0 {
			break
		}

		end := strings.IndexByte(base[idx:], '"')
		if end < 0 {
			break
		}

		rest := base[idx+1+end:]
		closeIdx := strings.IndexByte(rest, '"')
		if closeIdx < 0 {
			break
		}

		total := idx + end + closeIdx + 2
		markers = append(markers, base[idx:total])
		base = base[:idx] + base[total:]
	}

	return markers, base
}

// svgSegAttrValue reads one name="value" attribute from serialized tag text.
func svgSegAttrValue(seg, name string) (string, bool) {
	needle := " " + name + `="`
	idx := strings.Index(seg, needle)
	if idx < 0 {
		return "", false
	}

	rest := seg[idx+len(needle):]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		return "", false
	}

	return rest[:end], true
}

// svgStripSegAttr removes every name="value" attribute from serialized tag
// text.
func svgStripSegAttr(seg, name string) string {
	needle := " " + name + `="`

	for {
		idx := strings.Index(seg, needle)
		if idx < 0 {
			return seg
		}

		rest := seg[idx+len(needle):]
		end := strings.IndexByte(rest, '"')
		if end < 0 {
			return seg
		}

		total := idx + len(needle) + end + 1
		seg = seg[:idx] + seg[total:]
	}
}

func cssColorHex(c [3]float64) string {
	r := int(c[0]*255 + 0.5)
	g := int(c[1]*255 + 0.5)
	bl := int(c[2]*255 + 0.5)
	if r < 0 {
		r = 0
	}
	if g < 0 {
		g = 0
	}
	if bl < 0 {
		bl = 0
	}
	if r > 255 {
		r = 255
	}
	if g > 255 {
		g = 255
	}
	if bl > 255 {
		bl = 255
	}

	var buf [7]byte

	out := append(buf[:0], '#')
	out = appendHexByte(out, byte(r))
	out = appendHexByte(out, byte(g))
	out = appendHexByte(out, byte(bl))

	return string(out)
}

// appendHexByte appends b as a zero-padded 2-digit lowercase hex number.
func appendHexByte(dst []byte, b byte) []byte {
	const hexDigits = "0123456789abcdef"

	return append(dst, hexDigits[b>>4], hexDigits[b&0x0F])
}

// xmlEscaper escapes the five predefined XML entities. It is package level
// because escapeXML runs once per serialized SVG node.
//
//nolint:gochecknoglobals // immutable escaper, safe to share
var xmlEscaper = strings.NewReplacer(
	`&`, "&amp;",
	`<`, "&lt;",
	`>`, "&gt;",
	`"`, "&quot;",
	`'`, "&apos;",
)

func escapeXML(s string) string {
	return xmlEscaper.Replace(s)
}

// collectInlineSVGItem flattens an inline <svg> into one replaced inline item.
// paint=false so emitInlineImage places the bitmap at the line position.
func (e *engine) collectInlineSVGItem(node *html.Node, sty ResolvedStyle, out *[]inlineItem) {
	svgBox := e.buildInlineSVG(node, sty, 0, 0, false)
	*out = append(*out, inlineItem{ //nolint:exhaustruct // intentional zero fields
		img: true, w: svgBox.w, h: svgBox.height, style: e.stylePtr(node),
		imgRef:  svgBox.img,
		marginL: e.scalePt(sty.MarginLeft), marginR: e.scalePt(sty.MarginRight),
	})
}
