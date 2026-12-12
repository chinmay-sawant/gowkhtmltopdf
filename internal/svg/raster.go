// Package svg provides SVG-as-image rasterization for <img src="*.svg">.
// Sole path: github.com/tdewolff/canvas (ParseSVG + rasterizer), which
// handles complex wiki logos (gradients, groups, clipPaths, arcs).
// On canvas failure, Rasterize returns a non-nil error and empty PNG
// (nil bytes, zero size); there is no in-tree fallback rasterizer and
// no ImageMagick/convert shell path.
//
// ponytail: canvas is sole SVG raster path; no second in-tree rasterizer.
package svg

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image/png"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"
)

const (
	cssDPI           = 96.0
	mmPerInch        = 25.4
	viewBoxNumParts  = 4
	maxSVGBytes      = 32 << 20
	maxSVGProbeBytes = 4096
)

// Static errors returned by Rasterize; callers can match with errors.Is.
var (
	errNotSVG          = errors.New("svg: not SVG")
	errCanvasEmptySize = errors.New("svg canvas: empty size")
	errCanvasPanic     = errors.New("svg canvas: panic")
	errCanvasZeroPixel = errors.New("svg canvas: zero pixel size")
	errSVGTooLarge     = errors.New("svg: input exceeds byte limit")

	// canvasMu serializes calls to tdewolff/canvas, which uses mutable package-level
	// globals in its path intersection algorithms (bentleyOttmann in path_intersection.go).
	canvasMu sync.Mutex //nolint:gochecknoglobals // guards non-thread-safe tdewolff/canvas package globals
)

// Rasterize decodes SVG XML into a PNG image via tdewolff/canvas only. The
// returned width and height are logical CSS-pixel dimensions. The PNG may
// contain more pixels because small SVGs are supersampled before encoding.
// maxSide caps the longer edge in pixels (default 512).
// On failure (not SVG, parse/draw error, empty size, or canvas panic),
// returns err with nil pngBytes and zero w/h - callers must treat error
// as "no image". There is no second rasterizer or shell fallback.
func Rasterize(data []byte, maxSide int) ([]byte, int, int, error) {
	if len(data) > maxSVGBytes {
		return nil, 0, 0, fmt.Errorf("%w: %d bytes, limit %d", errSVGTooLarge, len(data), maxSVGBytes)
	}

	if maxSide <= 0 {
		maxSide = 512
	}

	if !looksLikeSVG(data) {
		return nil, 0, 0, errNotSVG
	}

	return rasterizeCanvas(data, maxSide)
}

// rasterizeCanvas uses tdewolff/canvas to parse SVG and rasterize to PNG.
// Canvas stores sizes in millimeters (unitless root width/height may be
// treated as mm). We pick resolution so the longer edge is the SVG's
// viewBox/width/height in CSS pixels (capped by maxSide), matching layout's
// 96dpi intrinsic-size model.
//
// Canvas can panic on some malformed paths; recover turns that into a
// clean error so <img src="bad.svg"> does not crash the converter.
const (
	printSuperSample  = 4.0
	minSuperSampleDim = 256
)

func dpmmScaleFactor(targetW, targetH, maxSide int) float64 {
	maxDim := math.Max(float64(targetW), float64(targetH))
	if maxDim <= 0 || maxDim >= minSuperSampleDim {
		return 1.0
	}

	scale := math.Min(printSuperSample, float64(maxSide)/maxDim)
	if scale < 1.0 {
		return 1.0
	}

	return scale
}

//nolint:nonamedreturns,cyclop // defer-recover must override the result values; SVG raster has inherent branches
func rasterizeCanvas(data []byte, maxSide int) (pngBytes []byte, w, h int, err error) {
	canvasMu.Lock()
	defer canvasMu.Unlock()

	defer func() {
		if r := recover(); r != nil {
			pngBytes, w, h = nil, 0, 0
			err = fmt.Errorf("%w: %v", errCanvasPanic, r)
		}
	}()

	data = EmulateSVGClipPaths(data)
	data = EmulateSVGTextOutlines(data)
	data = emulateSVGPaint101(data)
	data = EmulateSVGFillTiles(EmulateSVGFillTilesTail(EmulateSVGFilters(EmulateSVGPointLightFalloff(EmulateSVGFilterInterpStyleFirst(data)))))
	data = EmulateSVGStrokeDashCorner(data)
	data = emulateStrokeAlign(data)
	data = EmulateSVGStrokeImageTiles(data)
	data = EmulateSVGStrokeDashJustify(data)

	svgCanvas, err := canvas.ParseSVG(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("svg canvas: %w", err)
	}

	canvasW, canvasH := svgCanvas.Size()
	// NaN fails <= 0, so both non-finite and non-positive sizes must be
	// rejected explicitly before they reach the rasterizer.
	if canvasW <= 0 || canvasH <= 0 ||
		math.IsNaN(canvasW) || math.IsNaN(canvasH) ||
		math.IsInf(canvasW, 0) || math.IsInf(canvasH, 0) {
		return nil, 0, 0, errCanvasEmptySize
	}

	// Intrinsic CSS-pixel size from viewBox / width / height attributes.
	targetW, targetH := svgCSSPixelSize(data, maxSide)
	dpmm := canvasDPMM(canvasW, canvasH, targetW, targetH) * dpmmScaleFactor(targetW, targetH, maxSide)

	img := rasterizer.Draw(svgCanvas, canvas.DPMM(dpmm), nil)
	bounds := img.Bounds()

	pixW, pixH := bounds.Dx(), bounds.Dy()
	if pixW < 1 || pixH < 1 {
		return nil, 0, 0, errCanvasZeroPixel
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, 0, 0, fmt.Errorf("svg canvas: encode: %w", err)
	}

	return buf.Bytes(), targetW, targetH, nil
}

// canvasDPMM maps the canvas mm size to the target CSS-pixel size: it picks
// the resolution that keeps the longer edge within target, defaulting to CSS
// 96dpi when the mapping is degenerate.
func canvasDPMM(canvasW, canvasH float64, targetW, targetH int) float64 {
	dpmm := float64(targetW) / canvasW
	if alt := float64(targetH) / canvasH; alt > 0 && (dpmm <= 0 || math.Abs(alt-dpmm) > 1e-6) {
		// Prefer the resolution that keeps the longer edge within target.
		if float64(targetW) >= float64(targetH) {
			dpmm = float64(targetW) / canvasW
		} else {
			dpmm = float64(targetH) / canvasH
		}
	}

	if dpmm <= 0 {
		dpmm = cssDPI / mmPerInch
	}

	return dpmm
}

// svgCSSPixelSize returns the target raster size in CSS pixels (capped by
// maxSide), derived from the root SVG viewBox or width/height attributes.
// Only the root element is scanned; no shape parsing.
//
//nolint:cyclop,mnd // pixel size scaling with bounds check
func svgCSSPixelSize(data []byte, maxSide int) (int, int) {
	viewW, viewH := rootSVGSize(data)
	if math.IsNaN(viewW) || math.IsInf(viewW, 0) || viewW <= 0 {
		viewW = 100
	}

	if math.IsNaN(viewH) || math.IsInf(viewH, 0) || viewH <= 0 {
		viewH = 100
	}

	if maxSide <= 0 {
		maxSide = 512
	} else if maxSide > 4096 {
		maxSide = 4096
	}

	scale := 1.0
	if viewW > float64(maxSide) || viewH > float64(maxSide) {
		scale = float64(maxSide) / math.Max(viewW, viewH)
	}

	pixW := int(math.Ceil(viewW * scale))
	pixH := int(math.Ceil(viewH * scale))

	if pixW < 1 {
		pixW = 1
	} else if pixW > maxSide {
		pixW = maxSide
	}

	if pixH < 1 {
		pixH = 1
	} else if pixH > maxSide {
		pixH = maxSide
	}

	return pixW, pixH
}

// rootSVGSize reads viewBox / width / height from the first <svg> start tag.
func rootSVGSize(data []byte) (float64, float64) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return 0, 0
		}

		elem, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}

		if strings.ToLower(elem.Name.Local) != "svg" {
			continue
		}

		return svgSizeAttrs(elem)
	}

	return 0, 0
}

// svgSizeAttrs derives the intrinsic size from one root SVG element: the
// viewBox wins, falling back to width/height attributes (in CSS pixels).
func svgSizeAttrs(elem xml.StartElement) (float64, float64) {
	attrs := map[string]string{}
	for _, a := range elem.Attr {
		attrs[strings.ToLower(a.Name.Local)] = a.Value
	}

	width := parseLen(attrs["width"], 0)
	height := parseLen(attrs["height"], 0)

	sizeW, sizeH := width, height

	if vb := attrs["viewbox"]; vb != "" {
		parts := splitNums(vb)
		if len(parts) >= viewBoxNumParts {
			sizeW, sizeH = parts[2], parts[3]
		}
	}

	if sizeW <= 0 {
		sizeW = width
	}

	if sizeH <= 0 {
		sizeH = height
	}

	return sizeW, sizeH
}

func looksLikeSVG(data []byte) bool {
	if len(data) > maxSVGProbeBytes {
		data = data[:maxSVGProbeBytes]
	}

	data = bytes.TrimSpace(data)
	if bytes.HasPrefix(data, []byte("\xef\xbb\xbf")) {
		data = bytes.TrimSpace(data[3:])
	}

	if len(data) >= 5 && bytes.EqualFold(data[:5], []byte("<?xml")) {
		return true
	}

	return bytesContainsFold(data, []byte("<svg"))
}

func bytesContainsFold(data, needle []byte) bool {
	if len(needle) == 0 {
		return true
	}

	for idx := 0; idx+len(needle) <= len(data); idx++ {
		if bytes.EqualFold(data[idx:idx+len(needle)], needle) {
			return true
		}
	}

	return false
}

func parseLen(raw string, def float64) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def
	}

	raw = strings.TrimSuffix(raw, "px")
	raw = strings.TrimSuffix(raw, "pt")

	f, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return def
	}

	return f
}

func splitNums(s string) []float64 {
	s = strings.ReplaceAll(s, ",", " ")

	var out []float64

	for _, p := range strings.Fields(s) {
		f, err := strconv.ParseFloat(p, 64)
		if err == nil {
			out = append(out, f)
		}
	}

	return out
}

// Phase 101.3 subset A raster emulates. The pinned canvas parser drops
// fill-rule, shape-rendering, paint-order and color-interpolation, parses
// gradient stops only inside <defs>, and reads stop-color/stop-opacity only
// as attributes. emulateSVGPaint101 rewrites those cases in the SVG bytes
// before ParseSVG. Inputs without any trigger needle return unchanged, so
// pure-default documents stay byte-identical. Upstream references:
// blinkless internal/svg/raster.go emulateDroppedPresentation and its
// evenodd rewrite, present.go paint-order split, canvas svg.go parseDefs.

const (
	maxEmulateTags101 = 100000
	linearSteps101    = 16
	zeroDash101       = "0 100000"
)

func svgPaint101MayRewrite(data []byte) bool {
	for _, needle := range []string{
		"fill-rule", "shape-rendering", "paint-order", "lineargradient",
		"radialgradient", "color-interpolation", "linearrgb", "stop-color", "stop-opacity",
	} {
		if bytesContainsFold(data, []byte(needle)) {
			return true
		}
	}

	return false
}

type emulateAttr struct {
	name  string
	value string
}

func emulateTagEnd101(data []byte, start int) (int, bool) {
	var quote byte

	for idx := start + 1; idx < len(data); idx++ {
		chr := data[idx]

		if quote != 0 {
			if chr == quote {
				quote = 0
			}

			continue
		}

		if chr == '"' || chr == '\'' {
			quote = chr

			continue
		}

		if chr == '>' {
			return idx, true
		}
	}

	return 0, false
}

func emulateScanTagName101(inner []byte) int {
	for idx, ch := range inner {
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '/' {
			return idx
		}
	}

	return len(inner)
}

func emulateParseTag101(data []byte, start, end int) (string, []emulateAttr, bool, bool) {
	inner := data[start+1 : end]
	if len(inner) == 0 || inner[0] == '!' || inner[0] == '?' {
		return "", nil, false, false
	}

	if inner[0] == '/' {
		rest := inner[1:]
		nameEnd := emulateScanTagName101(rest)

		return string(rest[:nameEnd]), nil, false, true
	}

	trimmed := bytes.TrimRight(inner, " \t\n\r")
	selfClose := len(trimmed) > 0 && trimmed[len(trimmed)-1] == '/'
	nameEnd := emulateScanTagName101(inner)
	rawName := string(inner[:nameEnd])
	pos := start + 1 + nameEnd
	attrs := emulateParseAttrs101(data, pos, end)

	return rawName, attrs, selfClose, false
}

func emulateParseAttrs101(data []byte, pos, end int) []emulateAttr {
	attrs := make([]emulateAttr, 0, 8)

	for pos < end {
		for pos < end {
			ch := data[pos]
			if ch != ' ' && ch != '\t' && ch != '\n' && ch != '\r' && ch != '/' {
				break
			}

			pos++
		}

		if pos >= end {
			break
		}

		nameStart := pos

		for pos < end && emulateIsNameChar101(data[pos]) {
			pos++
		}

		if pos <= nameStart {
			pos++

			continue
		}

		name := string(data[nameStart:pos])

		for pos < end && (data[pos] == ' ' || data[pos] == '\t' || data[pos] == '\n' || data[pos] == '\r') {
			pos++
		}

		if pos >= end || data[pos] != '=' {
			pos++

			continue
		}

		pos++

		for pos < end && (data[pos] == ' ' || data[pos] == '\t' || data[pos] == '\n' || data[pos] == '\r') {
			pos++
		}

		if pos >= end || (data[pos] != '"' && data[pos] != '\'') {
			pos++

			continue
		}

		quote := data[pos]
		pos++
		valStart := pos

		for pos < end && data[pos] != quote {
			pos++
		}

		value := string(data[valStart:pos])

		if pos < end {
			pos++
		}

		attrs = append(attrs, emulateAttr{name: name, value: value})
	}

	return attrs
}

func emulateIsNameChar101(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' ||
		ch >= '0' && ch <= '9' || ch == '-' || ch == '_' || ch == ':' || ch == '.'
}

func emulateGetAttr101(attrs []emulateAttr, name string) (string, bool) {
	for _, attr := range attrs {
		if strings.EqualFold(attr.name, name) {
			return attr.value, true
		}
	}

	return "", false
}

func emulateSetAttr101(attrs []emulateAttr, name, value string) []emulateAttr {
	for idx := range attrs {
		if strings.EqualFold(attrs[idx].name, name) {
			attrs[idx].value = value

			return attrs
		}
	}

	return append(attrs, emulateAttr{name: name, value: value})
}

func emulateDropAttr101(attrs []emulateAttr, names ...string) []emulateAttr {
	out := attrs[:0]

	for _, attr := range attrs {
		drop := false

		for _, name := range names {
			if strings.EqualFold(attr.name, name) {
				drop = true

				break
			}
		}

		if !drop {
			out = append(out, attr)
		}
	}

	return out
}

func emulateStyleProp101(styleAttr, prop string) string {
	for _, decl := range strings.Split(styleAttr, ";") {
		name, value, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}

		if strings.EqualFold(strings.TrimSpace(name), prop) {
			return strings.TrimSpace(value)
		}
	}

	return ""
}

func emulateAttrOrStyle101(attrs []emulateAttr, name string) (string, bool) {
	if value, ok := emulateGetAttr101(attrs, name); ok {
		return value, true
	}

	if style, ok := emulateGetAttr101(attrs, "style"); ok {
		if value := emulateStyleProp101(style, name); value != "" {
			return value, true
		}
	}

	return "", false
}

func emulateEmitTag101(rawName string, attrs []emulateAttr, selfClose bool) string {
	var out strings.Builder

	out.Grow(2 + len(rawName) + len(attrs)*16)
	out.WriteByte('<')
	out.WriteString(rawName)

	for _, attr := range attrs {
		out.WriteByte(' ')
		out.WriteString(attr.name)
		out.WriteString("=\"")
		out.WriteString(attr.value)
		out.WriteByte('"')
	}

	if selfClose {
		out.WriteString("/>")
	} else {
		out.WriteByte('>')
	}

	return out.String()
}

func isLinearRGB101(value string) bool {
	normalized := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(value)), "-", "")
	normalized = strings.ReplaceAll(normalized, "_", "")
	normalized = strings.ReplaceAll(normalized, " ", "")

	return normalized == "linearrgb"
}

// canonicalTag101 restores the camelCase spelling the canvas parser looks
// up by exact key. The HTML parser lowercases tag names, so a serialized
// linearGradient arrives as lineargradient and canvas misses it.
func canonicalTag101(rawName string) string {
	switch strings.ToLower(rawName) {
	case "lineargradient":
		return "linearGradient"
	case "radialgradient":
		return "radialGradient"
	default:
		return rawName
	}
}

func emulateInterpLinear101(attrs []emulateAttr) bool {
	for _, prop := range []string{"color-interpolation", "color-interpolation-filters"} {
		if value, ok := emulateAttrOrStyle101(attrs, prop); ok && isLinearRGB101(value) {
			return true
		}
	}

	return false
}

func emulateEvenOdd101(attrs []emulateAttr) bool {
	value, ok := emulateAttrOrStyle101(attrs, "fill-rule")

	return ok && strings.EqualFold(strings.TrimSpace(value), "evenodd")
}

func emulateCrisp101(attrs []emulateAttr) bool {
	value, ok := emulateAttrOrStyle101(attrs, "shape-rendering")

	return ok && strings.EqualFold(strings.TrimSpace(value), "crispedges")
}

func emulateCrispAttr101(tagName, lower string) bool {
	inList := func(names ...string) bool {
		for _, name := range names {
			if lower == name {
				return true
			}
		}

		return false
	}

	switch tagName {
	case "rect":
		return inList("x", "y", "width", "height", "rx", "ry")
	case "circle":
		return inList("cx", "cy", "r")
	case "ellipse":
		return inList("cx", "cy", "rx", "ry")
	case "line":
		return inList("x1", "y1", "x2", "y2")
	default:
		return false
	}
}

func emulateSnapPixel101(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}

	num, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return "", false
	}

	rounded := math.Round(num)
	if rounded == num {
		return "", false
	}

	return strconv.FormatFloat(rounded, 'f', -1, 64), true
}

// emulateEvenOddPathD101 rewrites an evenodd path so the parser's fixed
// nonzero winding paints the same fill. Nested straight subpaths flip the
// inner winding; everything else settles via canvas Path.Settle(EvenOdd),
// as in upstream raster.go emulateEvenOddPathD.
func emulateEvenOddPathD101(d string) (string, bool) {
	if fixed, ok, noop := emulateEvenOddNestedStraight101(d); ok || noop {
		return fixed, ok
	}

	return emulateEvenOddSettle101(d)
}

func emulateEvenOddSettle101(d string) (fixed string, ok bool) {
	defer func() {
		if recover() != nil {
			fixed, ok = "", false
		}
	}()

	path, err := canvas.ParseSVGPath(d)
	if err != nil || path == nil || path.Empty() {
		return "", false
	}

	settled := path.Settle(canvas.EvenOdd)
	if settled == nil || settled.Empty() {
		return "", false
	}

	out := settled.ToSVG()
	if out == "" || out == d {
		return "", false
	}

	return out, true
}

func emulateStraightSubs101(d string) ([][]canvas.Point, bool) {
	path, err := canvas.ParseSVGPath(d)
	if err != nil || path == nil || path.Empty() {
		return nil, false
	}

	subs := make([][]canvas.Point, 0, 2)
	scan := path.Scanner()

	for scan.Scan() {
		switch scan.Cmd() {
		case canvas.MoveToCmd:
			subs = append(subs, []canvas.Point{scan.End()})
		case canvas.LineToCmd, canvas.CloseCmd:
			if len(subs) == 0 {
				return nil, false
			}

			subs[len(subs)-1] = append(subs[len(subs)-1], scan.End())
		default:
			return nil, false
		}
	}

	if len(subs) == 0 {
		return nil, false
	}

	return subs, true
}

func emulateSignedArea101(sub []canvas.Point) float64 {
	area := 0.0

	for idx := 0; idx+1 < len(sub); idx++ {
		area += sub[idx].X*sub[idx+1].Y - sub[idx+1].X*sub[idx].Y
	}

	return area / 2
}

func emulateBBox101(sub []canvas.Point) (float64, float64, float64, float64) {
	minX, minY := sub[0].X, sub[0].Y
	maxX, maxY := sub[0].X, sub[0].Y

	for _, point := range sub[1:] {
		minX = math.Min(minX, point.X)
		minY = math.Min(minY, point.Y)
		maxX = math.Max(maxX, point.X)
		maxY = math.Max(maxY, point.Y)
	}

	return minX, minY, maxX, maxY
}

func emulateWriteSub101(out *strings.Builder, sub []canvas.Point) {
	closed := len(sub) > 1 && sub[0] == sub[len(sub)-1]
	end := len(sub)

	if closed {
		end--
	}

	for idx := 0; idx < end; idx++ {
		point := sub[idx]
		x := strconv.FormatFloat(point.X, 'f', -1, 64)
		y := strconv.FormatFloat(point.Y, 'f', -1, 64)

		switch {
		case idx == 0:
			out.WriteString("M" + x + " " + y)
		default:
			out.WriteString(" L" + x + " " + y)
		}
	}

	if closed {
		out.WriteString(" Z")
	}
}

func emulateEvenOddNestedStraight101(d string) (string, bool, bool) {
	subs, ok := emulateStraightSubs101(d)
	if !ok || len(subs) != 2 {
		return "", false, false
	}

	outer, inner := 0, 1
	area0 := math.Abs(emulateSignedArea101(subs[0]))
	area1 := math.Abs(emulateSignedArea101(subs[1]))

	if area1 > area0 {
		outer, inner = 1, 0
	}

	ominX, ominY, omaxX, omaxY := emulateBBox101(subs[outer])
	iminX, iminY, imaxX, imaxY := emulateBBox101(subs[inner])

	const epsilon = 1e-9

	contains := ominX <= iminX+epsilon && ominY <= iminY+epsilon &&
		imaxX <= omaxX+epsilon && imaxY <= omaxY+epsilon
	if !contains {
		return "", false, false
	}

	signProd := emulateSignedArea101(subs[outer]) * emulateSignedArea101(subs[inner])
	if signProd == 0 {
		return "", false, false
	}

	if signProd < 0 {
		// Opposite windings already hole out under nonzero.
		return "", false, true
	}

	innerSub := subs[inner]
	closed := len(innerSub) > 1 && innerSub[0] == innerSub[len(innerSub)-1]
	body := innerSub

	if closed {
		body = innerSub[:len(innerSub)-1]
	}

	if len(body) < 2 {
		return "", false, false
	}

	reversed := make([]canvas.Point, 0, len(body)+1)
	reversed = append(reversed, body[0])

	for idx := len(body) - 1; idx >= 1; idx-- {
		reversed = append(reversed, body[idx])
	}

	if closed {
		reversed = append(reversed, body[0])
	}

	subs[inner] = reversed

	var out strings.Builder

	out.Grow(len(d) + 16)

	for idx, sub := range subs {
		if idx > 0 {
			out.WriteByte(' ')
		}

		emulateWriteSub101(&out, sub)
	}

	return out.String(), true, false
}

func emulateEffectivePaintOrder101(raw string) [3]string {
	var order [3]string

	count := 0

	contains := func(list []string, want string) bool {
		for _, item := range list {
			if item == want {
				return true
			}
		}

		return false
	}

	for _, tok := range strings.Fields(strings.ToLower(raw)) {
		if (tok == "fill" || tok == "stroke" || tok == "markers") && !contains(order[:count], tok) {
			order[count] = tok
			count++
		}
	}

	for _, tok := range [3]string{"fill", "stroke", "markers"} {
		if !contains(order[:count], tok) {
			order[count] = tok
			count++
		}
	}

	return order
}

func emulateEmitCopy101(rawName string, attrs []emulateAttr, set map[string]string, drop ...string) string {
	var out strings.Builder

	out.Grow(2 + len(rawName) + len(attrs)*16)
	out.WriteByte('<')
	out.WriteString(rawName)

	written := make(map[string]bool, len(attrs)+len(set))

	for _, attr := range attrs {
		low := strings.ToLower(attr.name)
		dropped := false

		for _, name := range drop {
			if low == name {
				dropped = true

				break
			}
		}

		if dropped {
			continue
		}

		value := attr.value

		if replaced, ok := set[low]; ok {
			value = replaced
		}

		written[low] = true
		out.WriteString(" " + attr.name + "=\"" + value + "\"")
	}

	for key, value := range set {
		if !written[key] {
			out.WriteString(" " + key + "=\"" + value + "\"")
		}
	}

	out.WriteString("/>")

	return out.String()
}

// emulatePaintOrderSplit101 writes one copy per painted part in the
// requested order, as in upstream present.go emulateSplitPaintOrder. It
// only fires when the effective order differs from the default
// fill/stroke/markers and the shape has a visible fill and stroke.
func emulatePaintOrderSplit101(rawName, lower string, attrs []emulateAttr, selfClose bool) (string, bool) {
	if !selfClose {
		return "", false
	}

	switch lower {
	case "path", "rect", "circle", "ellipse", "line", "polyline", "polygon":
	default:
		return "", false
	}

	raw, ok := emulateAttrOrStyle101(attrs, "paint-order")
	if !ok {
		return "", false
	}

	fill, _ := emulateAttrOrStyle101(attrs, "fill")
	stroke, strokeOK := emulateAttrOrStyle101(attrs, "stroke")

	if strings.EqualFold(strings.TrimSpace(fill), "none") || !strokeOK ||
		stroke == "" || strings.EqualFold(strings.TrimSpace(stroke), "none") {
		return "", false
	}

	order := emulateEffectivePaintOrder101(raw)
	if order == [3]string{"fill", "stroke", "markers"} {
		return "", false
	}

	hasMarkers := false

	for _, key := range []string{"marker-start", "marker-mid", "marker-end"} {
		if _, ok := emulateAttrOrStyle101(attrs, key); ok {
			hasMarkers = true
		}
	}

	baseDrop := []string{"paint-order", "id", "marker-start", "marker-mid", "marker-end"}

	var out strings.Builder

	out.Grow(len(attrs) * 48)

	for _, part := range order {
		switch part {
		case "fill":
			out.WriteString(emulateEmitCopy101(rawName, attrs, map[string]string{"stroke": "none"}, baseDrop...))
		case "stroke":
			out.WriteString(emulateEmitCopy101(rawName, attrs, map[string]string{"fill": "none"}, baseDrop...))
		case "markers":
			if hasMarkers {
				out.WriteString(emulateEmitCopy101(rawName, attrs, map[string]string{
					"fill": "none", "stroke-dasharray": zeroDash101,
				}, "paint-order", "id"))
			}
		}
	}

	return out.String(), true
}

// Gradient stops for linearRGB expansion and stop style injection. The
// canvas parser reads stop-color and stop-opacity attributes only, inside
// defs, so a bare gradient or a styled stop renders black today.

type gradStop101 struct {
	offset float64
	r      uint8
	g      uint8
	b      uint8
	alpha  float64
	bad    bool
}

type gradDef101 struct {
	id     string
	rawTag string
	lower  string
	attrs  []emulateAttr
	stops  []gradStop101
}

func parseNumber101(raw string) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}

	if strings.HasSuffix(raw, "%") {
		num, err := strconv.ParseFloat(strings.TrimSpace(raw[:len(raw)-1]), 64)
		if err != nil {
			return 0
		}

		return num / 100
	}

	num, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0
	}

	return num
}

var namedColors101 = map[string][4]uint8{ //nolint:gochecknoglobals // fixed CSS keyword table for stop parsing
	"black": {0, 0, 0, 255}, "white": {255, 255, 255, 255},
	"red": {255, 0, 0, 255}, "green": {0, 128, 0, 255},
	"blue": {0, 0, 255, 255}, "yellow": {255, 255, 0, 255},
	"cyan": {0, 255, 255, 255}, "aqua": {0, 255, 255, 255},
	"magenta": {255, 0, 255, 255}, "fuchsia": {255, 0, 255, 255},
	"gray": {128, 128, 128, 255}, "grey": {128, 128, 128, 255},
	"silver": {192, 192, 192, 255}, "maroon": {128, 0, 0, 255},
	"olive": {128, 128, 0, 255}, "lime": {0, 255, 0, 255},
	"navy": {0, 0, 128, 255}, "purple": {128, 0, 128, 255},
	"teal": {0, 128, 128, 255}, "orange": {255, 165, 0, 255},
	"pink": {255, 192, 203, 255}, "brown": {165, 42, 42, 255},
	"transparent": {0, 0, 0, 0},
}

func parseColor101(raw string) (uint8, uint8, uint8, uint8, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return 0, 0, 0, 255, true
	}

	lower := strings.ToLower(value)

	if named, ok := namedColors101[lower]; ok {
		return named[0], named[1], named[2], named[3], true
	}

	if strings.HasPrefix(lower, "#") {
		hexPart := lower[1:]

		digit := func(ch byte) (uint8, bool) {
			switch {
			case ch >= '0' && ch <= '9':
				return ch - '0', true
			case ch >= 'a' && ch <= 'f':
				return ch - 'a' + 10, true
			default:
				return 0, false
			}
		}

		pair := func(at int) (uint8, bool) {
			hi, ok1 := digit(hexPart[at])
			lo, ok2 := digit(hexPart[at+1])

			return hi*16 + lo, ok1 && ok2
		}

		switch len(hexPart) {
		case 3:
			r, ok1 := digit(hexPart[0])
			g, ok2 := digit(hexPart[1])
			b, ok3 := digit(hexPart[2])
			if ok1 && ok2 && ok3 {
				return r * 17, g * 17, b * 17, 255, true
			}
		case 4:
			r, ok1 := digit(hexPart[0])
			g, ok2 := digit(hexPart[1])
			b, ok3 := digit(hexPart[2])
			a, ok4 := digit(hexPart[3])

			if ok1 && ok2 && ok3 && ok4 {
				return r * 17, g * 17, b * 17, a * 17, true
			}
		case 6:
			r, ok1 := pair(0)
			g, ok2 := pair(2)
			b, ok3 := pair(4)

			if ok1 && ok2 && ok3 {
				return r, g, b, 255, true
			}
		case 8:
			r, ok1 := pair(0)
			g, ok2 := pair(2)
			b, ok3 := pair(4)
			a, ok4 := pair(6)

			if ok1 && ok2 && ok3 && ok4 {
				return r, g, b, a, true
			}
		}

		return 0, 0, 0, 0, false
	}

	for _, fn := range []string{"rgb(", "rgba("} {
		if strings.HasPrefix(lower, fn) && strings.HasSuffix(lower, ")") {
			parts := strings.Split(lower[len(fn):len(lower)-1], ",")
			need := 3
			if fn == "rgba(" {
				need = 4
			}

			if len(parts) != need {
				return 0, 0, 0, 0, false
			}

			comps := make([]uint8, 0, 3)

			for idx := 0; idx < 3; idx++ {
				part := strings.TrimSpace(parts[idx])

				if strings.HasSuffix(part, "%") {
					num, err := strconv.ParseFloat(part[:len(part)-1], 64)
					if err != nil {
						return 0, 0, 0, 0, false
					}

					comps = append(comps, uint8(math.Round(num*255/100)))
				} else {
					num, err := strconv.ParseFloat(part, 64)
					if err != nil {
						return 0, 0, 0, 0, false
					}

					comps = append(comps, uint8(math.Round(num)))
				}
			}

			alpha := uint8(255)

			if need == 4 {
				alpha = uint8(math.Round(parseNumber101(parts[3]) * 255))
			}

			return comps[0], comps[1], comps[2], alpha, true
		}
	}

	return 0, 0, 0, 0, false
}

func parseStop101(attrs []emulateAttr) gradStop101 {
	offset := 0.0

	if raw, ok := emulateGetAttr101(attrs, "offset"); ok {
		offset = parseNumber101(raw)
	}

	colorRaw, colorOK := emulateAttrOrStyle101(attrs, "stop-color")
	r, g, b, a, parsed := parseColor101(colorRaw)
	if !colorOK {
		r, g, b, a, parsed = 0, 0, 0, 255, true
	}

	alpha := float64(a) / 255

	if raw, ok := emulateAttrOrStyle101(attrs, "stop-opacity"); ok {
		alpha *= parseNumber101(raw)
	}

	if alpha < 0 {
		alpha = 0
	} else if alpha > 1 {
		alpha = 1
	}

	return gradStop101{offset: offset, r: r, g: g, b: b, alpha: alpha, bad: !parsed}
}

func normalizeStops101(stops []gradStop101) []gradStop101 {
	sort.SliceStable(stops, func(i, j int) bool { return stops[i].offset < stops[j].offset })

	out := make([]gradStop101, 0, len(stops))

	for _, stop := range stops {
		if len(out) > 0 && out[len(out)-1].offset == stop.offset {
			out[len(out)-1] = stop

			continue
		}

		out = append(out, stop)
	}

	return out
}

func collectGradients101(data []byte) map[string]*gradDef101 {
	grads := map[string]*gradDef101{}
	var current *gradDef101

	depth := 0
	pos := 0
	tags := 0

	for pos < len(data) {
		tags++
		if tags > maxEmulateTags101 {
			return grads
		}

		rel := bytes.IndexByte(data[pos:], '<')
		if rel < 0 {
			break
		}

		start := pos + rel

		end, ok := emulateTagEnd101(data, start)
		if !ok {
			break
		}

		rawName, attrs, selfClose, isClose := emulateParseTag101(data, start, end)
		lower := strings.ToLower(rawName)

		switch {
		case isClose:
			if current != nil && lower == current.lower {
				depth--
				if depth == 0 {
					current.stops = normalizeStops101(current.stops)
					if current.id != "" {
						grads[current.id] = current
					}

					current = nil
				}
			}
		case lower == "lineargradient" || lower == "radialgradient":
			id, _ := emulateGetAttr101(attrs, "id")

			if current != nil {
				if !selfClose {
					depth++
				}
			} else if selfClose {
				if id != "" {
					grads[id] = &gradDef101{id: id, rawTag: canonicalTag101(rawName), lower: lower, attrs: attrs}
				}
			} else {
				current = &gradDef101{id: id, rawTag: canonicalTag101(rawName), lower: lower, attrs: attrs}
				depth = 1
			}
		case lower == "stop" && current != nil:
			current.stops = append(current.stops, parseStop101(attrs))
		}

		pos = end + 1
	}

	return grads
}

func srgbToLinear101(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}

	return math.Pow((c+0.055)/1.055, 2.4)
}

func linearToSRGB101(c float64) float64 {
	switch {
	case c <= 0:
		return 0
	case c < 0.0031308:
		return 12.92 * c
	case c < 1:
		return 1.055*math.Pow(c, 0.41666) - 0.055
	default:
		return 1
	}
}

func clampByte101(v float64) uint8 {
	if v < 0 {
		return 0
	}

	if v > 255 {
		return 255
	}

	return uint8(math.Round(v))
}

func lerpStopLinear101(a, b gradStop101, t float64) gradStop101 {
	offset := a.offset + (b.offset-a.offset)*t
	alpha := a.alpha + (b.alpha-a.alpha)*t

	lerpChannel := func(ca, cb uint8) uint8 {
		pa := srgbToLinear101(float64(ca)/255) * a.alpha
		pb := srgbToLinear101(float64(cb)/255) * b.alpha
		premult := pa + (pb-pa)*t

		straight := 0.0

		if alpha > 1e-9 {
			straight = premult / alpha
		}

		return clampByte101(linearToSRGB101(straight) * 255)
	}

	return gradStop101{
		offset: offset,
		r:      lerpChannel(a.r, b.r),
		g:      lerpChannel(a.g, b.g),
		b:      lerpChannel(a.b, b.b),
		alpha:  alpha,
	}
}

func exactStop101(stop gradStop101) gradStop101 {
	return stop
}

func writeStop101(out *strings.Builder, stop gradStop101) {
	out.WriteString(`<stop offset="`)
	out.WriteString(strconv.FormatFloat(stop.offset, 'f', -1, 64))
	out.WriteString(`" stop-color="#`)

	const hexDigits = "0123456789abcdef"

	for _, ch := range []uint8{stop.r, stop.g, stop.b} {
		out.WriteByte(hexDigits[ch>>4])
		out.WriteByte(hexDigits[ch&0x0f])
	}

	out.WriteByte('"')

	if stop.alpha < 0.999 {
		out.WriteString(` stop-opacity="`)
		out.WriteString(strconv.FormatFloat(stop.alpha, 'f', -1, 64))
		out.WriteByte('"')
	}

	out.WriteString("/>")
}

func expandStopsLinear101(stops []gradStop101) (string, bool) {
	if len(stops) < 2 {
		return "", false
	}

	for _, stop := range stops {
		if stop.bad {
			return "", false
		}
	}

	var out strings.Builder

	out.Grow(len(stops) * linearSteps101 * 48)
	writeStop101(&out, exactStop101(stops[0]))

	for idx := 0; idx+1 < len(stops); idx++ {
		a, b := stops[idx], stops[idx+1]
		if b.offset <= a.offset {
			continue
		}

		for step := 1; step < linearSteps101; step++ {
			writeStop101(&out, lerpStopLinear101(a, b, float64(step)/linearSteps101))
		}

		writeStop101(&out, exactStop101(b))
	}

	return out.String(), true
}

func gradientCloneID101(id string) (string, bool) {
	if id == "" || strings.ContainsAny(id, "\"'<> \t\r\n&") {
		return "", false
	}

	return id + "__linrgb101", true
}

func linearGradientClone101(grad *gradDef101) (string, string, bool) {
	cloneID, ok := gradientCloneID101(grad.id)
	if !ok {
		return "", "", false
	}

	expanded, ok := expandStopsLinear101(grad.stops)
	if !ok {
		return "", "", false
	}

	attrs := make([]emulateAttr, 0, len(grad.attrs))
	attrs = append(attrs, emulateAttr{name: "id", value: cloneID})

	for _, attr := range grad.attrs {
		low := strings.ToLower(attr.name)
		if low == "id" || low == "color-interpolation" || low == "color-interpolation-filters" {
			continue
		}

		attrs = append(attrs, attr)
	}

	text := "<defs>" + emulateEmitTag101(grad.rawTag, attrs, false) + expanded +
		"</" + grad.rawTag + "></defs>"

	return cloneID, text, true
}

func parseURLRef101(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if !strings.HasPrefix(trimmed, "url(") {
		return "", false
	}

	inner := strings.TrimSpace(trimmed[4:])
	if strings.HasSuffix(inner, ")") {
		inner = strings.TrimSpace(inner[:len(inner)-1])
	}

	inner = strings.Trim(inner, "\"'")

	if !strings.HasPrefix(inner, "#") || len(inner) < 2 {
		return "", false
	}

	return inner[1:], true
}

func emulateFindGradientClose101(data []byte, pos int, lower string) (int, bool) {
	depth := 1

	for pos < len(data) {
		rel := bytes.IndexByte(data[pos:], '<')
		if rel < 0 {
			return 0, false
		}

		start := pos + rel

		end, ok := emulateTagEnd101(data, start)
		if !ok {
			return 0, false
		}

		rawName, _, selfClose, isClose := emulateParseTag101(data, start, end)

		if strings.EqualFold(rawName, lower) {
			if isClose {
				depth--
				if depth == 0 {
					return end, true
				}
			} else if !selfClose {
				depth++
			}
		}

		pos = end + 1
	}

	return 0, false
}

func emulatePolygonPath101(points string) (string, bool) {
	nums := splitNums(points)
	if len(nums) < 6 || len(nums)%2 != 0 {
		return "", false
	}

	var d strings.Builder

	d.Grow(len(points) + 16)
	d.WriteString("M" + strconv.FormatFloat(nums[0], 'f', -1, 64) + " " +
		strconv.FormatFloat(nums[1], 'f', -1, 64))

	for idx := 2; idx+1 < len(nums); idx += 2 {
		d.WriteString("L" + strconv.FormatFloat(nums[idx], 'f', -1, 64) + " " +
			strconv.FormatFloat(nums[idx+1], 'f', -1, 64))
	}

	d.WriteString("Z")

	return emulateEvenOddSettle101(d.String())
}

// emulateSVGPaint101 applies the subset A rewrites in one tag scan.
func emulateSVGPaint101(data []byte) []byte {
	if !svgPaint101MayRewrite(data) {
		return data
	}

	var grads map[string]*gradDef101

	var inserted map[string]bool

	if bytesContainsFold(data, []byte("color-interpolation")) ||
		bytesContainsFold(data, []byte("linearrgb")) {
		grads = collectGradients101(data)
		inserted = make(map[string]bool, len(grads))
	}

	var out bytes.Buffer

	changed := false
	flush := 0
	pos := 0
	tags := 0
	defsDepth := 0
	pendingWrap := ""
	markChanged := func(tagStart int, replacement string) {
		if !changed {
			out.Grow(len(data) + len(data)/4 + 64)
		}

		out.Write(data[flush:tagStart])
		out.WriteString(replacement)
		changed = true
	}

	for pos < len(data) {
		tags++
		if tags > maxEmulateTags101 {
			break
		}

		rel := bytes.IndexByte(data[pos:], '<')
		if rel < 0 {
			break
		}

		start := pos + rel

		end, ok := emulateTagEnd101(data, start)
		if !ok {
			break
		}

		rawName, attrs, selfClose, isClose := emulateParseTag101(data, start, end)
		lower := strings.ToLower(rawName)

		if rawName == "" {
			pos = end + 1

			continue
		}

		if isClose {
			if lower == "defs" && defsDepth > 0 {
				defsDepth--
			}

			if pendingWrap != "" && lower == pendingWrap {
				markChanged(start, "</"+canonicalTag101(rawName)+"></defs>")
				flush = end + 1
				pendingWrap = ""
			} else if lower == "lineargradient" || lower == "radialgradient" {
				canonClose := "</" + canonicalTag101(rawName) + ">"

				if canonClose != string(data[start:end+1]) {
					markChanged(start, canonClose)
					flush = end + 1
				}
			}

			pos = end + 1

			continue
		}

		isGradient := lower == "lineargradient" || lower == "radialgradient"
		defsBefore := defsDepth

		// A gradient carrying linearRGB itself: rebuild the whole element
		// with expanded stops so canvas lerps dense sRGB steps that match
		// linear-light interpolation at the authored stops.
		if isGradient && !selfClose && grads != nil && emulateInterpLinear101(attrs) {
			if id, hasID := emulateGetAttr101(attrs, "id"); hasID {
				if grad, found := grads[id]; found {
					if expanded, okExpand := expandStopsLinear101(grad.stops); okExpand {
						if closeEnd, foundClose := emulateFindGradientClose101(data, end+1, lower); foundClose {
							replacement := ""

							if defsBefore == 0 {
								replacement += "<defs>"
							}

							replacement += emulateEmitTag101(canonicalTag101(rawName), attrs, false)
							replacement += expanded
							replacement += "</" + canonicalTag101(rawName) + ">"

							if defsBefore == 0 {
								replacement += "</defs>"
							}

							markChanged(start, replacement)
							flush = closeEnd + 1
							pos = flush

							continue
						}
					}
				}
			}
		}

		attrs2 := attrs
		outName := canonicalTag101(rawName)
		modified := outName != rawName

		if lower == "stop" {
			if style, okStyle := emulateGetAttr101(attrs, "style"); okStyle {
				for _, prop := range []string{"stop-color", "stop-opacity"} {
					if value := emulateStyleProp101(style, prop); value != "" {
						if current, okCur := emulateGetAttr101(attrs2, prop); !okCur || current != value {
							attrs2 = emulateSetAttr101(attrs2, prop, value)
							modified = true
						}
					}
				}
			}
		}

		if emulateCrisp101(attrs) {
			for _, attr := range attrs {
				attrLower := strings.ToLower(attr.name)

				if emulateCrispAttr101(lower, attrLower) {
					if snapped, snappedOK := emulateSnapPixel101(attr.value); snappedOK {
						attrs2 = emulateSetAttr101(attrs2, attr.name, snapped)
						modified = true
					}
				}
			}
		}

		if emulateEvenOdd101(attrs) && lower == "path" {
			if dValue, okD := emulateGetAttr101(attrs, "d"); okD {
				if fixed, okFixed := emulateEvenOddPathD101(dValue); okFixed {
					attrs2 = emulateSetAttr101(attrs2, "d", fixed)
					modified = true
				}
			}
		}

		if emulateEvenOdd101(attrs) && lower == "polygon" && selfClose {
			if points, okPoints := emulateGetAttr101(attrs, "points"); okPoints {
				if settled, okSettled := emulatePolygonPath101(points); okSettled {
					outName = "path"
					attrs2 = emulateDropAttr101(attrs2, "points", "fill-rule")
					attrs2 = emulateSetAttr101(attrs2, "d", settled)
					modified = true
				}
			}
		}

		prefix := ""

		if grads != nil && emulateInterpLinear101(attrs) {
			for _, paintAttr := range []string{"fill", "stroke"} {
				paintValue, okPaint := emulateGetAttr101(attrs2, paintAttr)
				if !okPaint {
					continue
				}

				refID, isRef := parseURLRef101(paintValue)
				if !isRef {
					continue
				}

				grad, found := grads[refID]
				if !found {
					continue
				}

				cloneID, cloneText, okClone := linearGradientClone101(grad)
				if !okClone {
					continue
				}

				if !inserted[cloneID] {
					prefix += cloneText
					inserted[cloneID] = true
				}

				attrs2 = emulateSetAttr101(attrs2, paintAttr, "url(#"+cloneID+")")
				modified = true
			}
		}

		splitText, splitOK := emulatePaintOrderSplit101(outName, strings.ToLower(outName), attrs2, selfClose)
		wrapSelf := isGradient && selfClose && defsBefore == 0
		wrapOpen := isGradient && !selfClose && defsBefore == 0

		if splitOK || modified || wrapSelf || wrapOpen || prefix != "" {
			replacement := prefix

			if wrapSelf || wrapOpen {
				replacement += "<defs>"
			}

			if splitOK {
				replacement += splitText
			} else {
				replacement += emulateEmitTag101(outName, attrs2, selfClose)
			}

			if wrapSelf {
				replacement += "</defs>"
			}

			markChanged(start, replacement)
			flush = end + 1
		}

		if lower == "defs" && !selfClose {
			defsDepth++
		}

		if isGradient && !selfClose && defsBefore == 0 {
			pendingWrap = lower
		}

		pos = end + 1
	}

	if !changed {
		return data
	}

	out.Write(data[flush:])

	return out.Bytes()
}
