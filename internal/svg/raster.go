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

	data = EmulateSVGClipPaths(normalizeGradientBBoxUnits(data))
	data = EmulateSVGTextOutlines(data)
	data = emulateSVGPaint101(data)
	data = EmulateSVGFillTiles(EmulateSVGFillTilesTail(EmulateSVGFilters(
		EmulateSVGPointLightFalloff(EmulateSVGFilterInterpStyleFirst(data)))))
	data = EmulateSVGStrokeDashCorner(data)
	data = emulateStrokeAlign(data)
	data = EmulateSVGStrokeImageTiles(data)
	data = emulateSVGStrokeJoinVector(EmulateSVGStrokeDashJustify(data))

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
	dpmm := canvasDPMM(canvasW, canvasH, targetW, targetH) * svgSuperSample(data, targetW, targetH, maxSide)

	img := svgCrispen(data, rasterizer.Draw(svgCanvas, canvas.DPMM(dpmm), nil))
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

func parseLen(raw string, def float64) float64 { //nolint:unparam // shared helper; every caller passes 0 as def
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
	maxEmulateTags101             = 100000
	linearSteps101                = 16
	zeroDash101                   = "0 100000"
	emulateAttrCapacity101        = 8
	emulateSubPathCapacity101     = 2
	emulatePairCount101           = 2
	emulatePathGrowSlack101       = 16
	emulatePaintOrderGrow101      = 48
	emulateStopBytes101           = 48
	emulateOpaque101              = 255
	emulateHexExpand101           = 17
	emulateHexDigitOffset101      = 10
	emulateHexPairBase101         = 16
	emulateHexShortRGB101         = 3
	emulateHexShortRGBA101        = 4
	emulateHexLongRGB101          = 6
	emulateHexLongRGBA101         = 8
	emulateRGBComponentCount101   = 3
	emulateRGBAComponentCount101  = 4
	emulatePercentDiv101          = 100
	emulateSRGBLinearThreshold101 = 0.04045
	emulateSRGBLinearDivisor101   = 12.92
	emulateSRGBEncodeOffset101    = 0.055
	emulateSRGBEncodeScale101     = 1.055
	emulateSRGBEncodeExponent101  = 2.4
	emulateSRGBDecodeExponent101  = 0.41666
	emulateSRGBDecodeThreshold101 = 0.0031308
	emulateStopEpsilon101         = 1e-9
	emulateAlphaNearOne101        = 0.999
	emulateFillAttr101            = "fill"
	emulateStrokeAttr101          = "stroke"
	emulateLineTag101             = "line"
	emulatePolylineTag101         = "polyline"
	emulatePathTag101             = "path"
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

func emulateSkipTagSpaces101(data []byte, pos, end int, includeSlash bool) int {
	for pos < end {
		ch := data[pos]
		isSpace := ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r'

		if isSpace || (includeSlash && ch == '/') {
			pos++

			continue
		}

		break
	}

	return pos
}

func emulateReadAttr101(data []byte, pos, end int) (emulateAttr, int, bool) {
	emptyAttr := emulateAttr{name: "", value: ""}

	nameStart := pos

	for pos < end && emulateIsNameChar101(data[pos]) {
		pos++
	}

	if pos <= nameStart {
		return emptyAttr, pos + 1, false
	}

	name := string(data[nameStart:pos])

	pos = emulateSkipTagSpaces101(data, pos, end, false)

	if pos >= end || data[pos] != '=' {
		return emptyAttr, pos + 1, false
	}

	pos++

	pos = emulateSkipTagSpaces101(data, pos, end, false)

	if pos >= end || !emulateIsQuote101(data[pos]) {
		return emptyAttr, pos + 1, false
	}

	value, nextPos := emulateReadAttrValue101(data, pos, end)

	return emulateAttr{name: name, value: value}, nextPos, true
}

func emulateIsQuote101(ch byte) bool {
	return ch == '"' || ch == '\''
}

func emulateReadAttrValue101(data []byte, pos, end int) (string, int) {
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

	return value, pos
}

func emulateParseAttrs101(data []byte, pos, end int) []emulateAttr {
	attrs := make([]emulateAttr, 0, emulateAttrCapacity101)

	for pos < end {
		pos = emulateSkipTagSpaces101(data, pos, end, true)

		if pos >= end {
			break
		}

		attr, nextPos, attrOK := emulateReadAttr101(data, pos, end)
		pos = nextPos

		if attrOK {
			attrs = append(attrs, attr)
		}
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
	case ftLinearGradientLower:
		return "linearGradient"
	case ftRadialGradientLower:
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
	case emulateLineTag101:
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

func emulateEvenOddSettle101(d string) (string, bool) {
	return emulateEvenOddSettleInner101(d)
}

//nolint:nonamedreturns // defer-recover must override the result values
func emulateEvenOddSettleInner101(pathData string) (fixed string, ok bool) {
	defer func() {
		if recover() != nil {
			fixed, ok = "", false
		}
	}()

	path, err := canvas.ParseSVGPath(pathData)
	if err != nil || path == nil || path.Empty() {
		return "", false
	}

	settled := path.Settle(canvas.EvenOdd)
	if settled == nil || settled.Empty() {
		return "", false
	}

	out := settled.ToSVG()
	if out == "" || out == pathData {
		return "", false
	}

	return out, true
}

func emulateStraightSubs101(d string) ([][]canvas.Point, bool) {
	path, err := canvas.ParseSVGPath(d)
	if err != nil || path == nil || path.Empty() {
		return nil, false
	}

	subs := make([][]canvas.Point, 0, emulateSubPathCapacity101)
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

	return area / ftTwoF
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

	for idx := range end {
		point := sub[idx]
		pointX := strconv.FormatFloat(point.X, 'f', -1, 64)
		pointY := strconv.FormatFloat(point.Y, 'f', -1, 64)

		switch {
		case idx == 0:
			out.WriteString("M" + pointX + " " + pointY)
		default:
			out.WriteString(" L" + pointX + " " + pointY)
		}
	}

	if closed {
		out.WriteString(" Z")
	}
}

func emulateBBoxContains101(outerSub, innerSub []canvas.Point) bool {
	ominX, ominY, omaxX, omaxY := emulateBBox101(outerSub)
	iminX, iminY, imaxX, imaxY := emulateBBox101(innerSub)

	const epsilon = 1e-9

	return ominX <= iminX+epsilon && ominY <= iminY+epsilon &&
		imaxX <= omaxX+epsilon && imaxY <= omaxY+epsilon
}

func emulateReverseSub101(body []canvas.Point, closed bool) []canvas.Point {
	reversed := make([]canvas.Point, 0, len(body)+1)
	reversed = append(reversed, body[0])

	for idx := len(body) - 1; idx >= 1; idx-- {
		reversed = append(reversed, body[idx])
	}

	if closed {
		reversed = append(reversed, body[0])
	}

	return reversed
}

func emulateWriteSubs101(pathData string, subs [][]canvas.Point) string {
	var out strings.Builder

	out.Grow(len(pathData) + emulatePathGrowSlack101)

	for idx, sub := range subs {
		if idx > 0 {
			out.WriteByte(' ')
		}

		emulateWriteSub101(&out, sub)
	}

	return out.String()
}

func emulateEvenOddNestedStraight101(pathData string) (string, bool, bool) {
	subs, subsOK := emulateStraightSubs101(pathData)
	if !subsOK || len(subs) != emulatePairCount101 {
		return "", false, false
	}

	outer, inner := 0, 1
	area0 := math.Abs(emulateSignedArea101(subs[0]))
	area1 := math.Abs(emulateSignedArea101(subs[1]))

	if area1 > area0 {
		outer, inner = 1, 0
	}

	if !emulateBBoxContains101(subs[outer], subs[inner]) {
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

	if len(body) < emulatePairCount101 {
		return "", false, false
	}

	subs[inner] = emulateReverseSub101(body, closed)

	return emulateWriteSubs101(pathData, subs), true, false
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
		if (tok == emulateFillAttr101 || tok == emulateStrokeAttr101 || tok == "markers") && !contains(order[:count], tok) {
			order[count] = tok
			count++
		}
	}

	for _, tok := range [3]string{emulateFillAttr101, emulateStrokeAttr101, "markers"} {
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
func emulateIsPaintOrderShape101(lower string) bool {
	switch lower {
	case emulatePathTag101, ftailRectTag, ftailCircleTag, ftailEllipseTag,
		emulateLineTag101, emulatePolylineTag101, ftailPolygonTag:
		return true
	default:
		return false
	}
}

func emulatePaintOrderPaintsVisible101(attrs []emulateAttr) bool {
	fillValue, _ := emulateAttrOrStyle101(attrs, emulateFillAttr101)
	strokeValue, strokeOK := emulateAttrOrStyle101(attrs, emulateStrokeAttr101)

	if !strokeOK {
		return false
	}

	if strokeValue == "" {
		return false
	}

	if strings.EqualFold(strings.TrimSpace(fillValue), "none") {
		return false
	}

	if strings.EqualFold(strings.TrimSpace(strokeValue), "none") {
		return false
	}

	return true
}

func emulateHasPaintOrderMarkers101(attrs []emulateAttr) bool {
	for _, key := range []string{"marker-start", "marker-mid", "marker-end"} {
		if _, hasMarker := emulateAttrOrStyle101(attrs, key); hasMarker {
			return true
		}
	}

	return false
}

func emulateWritePaintOrderCopies101(rawName string, attrs []emulateAttr,
	order [3]string, hasMarkers bool, baseDrop []string) string {
	var out strings.Builder

	out.Grow(len(attrs) * emulatePaintOrderGrow101)

	for _, part := range order {
		switch part {
		case emulateFillAttr101:
			out.WriteString(emulateEmitCopy101(rawName, attrs, map[string]string{emulateStrokeAttr101: "none"}, baseDrop...))
		case emulateStrokeAttr101:
			out.WriteString(emulateEmitCopy101(rawName, attrs, map[string]string{emulateFillAttr101: "none"}, baseDrop...))
		case "markers":
			if hasMarkers {
				out.WriteString(emulateEmitCopy101(rawName, attrs, map[string]string{
					emulateFillAttr101: "none", "stroke-dasharray": zeroDash101,
				}, "paint-order", "id"))
			}
		}
	}

	return out.String()
}

func emulatePaintOrderSplit101(rawName, lower string, attrs []emulateAttr, selfClose bool) (string, bool) {
	if !selfClose {
		return "", false
	}

	if !emulateIsPaintOrderShape101(lower) {
		return "", false
	}

	raw, orderOK := emulateAttrOrStyle101(attrs, "paint-order")
	if !orderOK {
		return "", false
	}

	if !emulatePaintOrderPaintsVisible101(attrs) {
		return "", false
	}

	order := emulateEffectivePaintOrder101(raw)
	if order == [3]string{emulateFillAttr101, emulateStrokeAttr101, "markers"} {
		return "", false
	}

	hasMarkers := emulateHasPaintOrderMarkers101(attrs)
	baseDrop := []string{"paint-order", "id", "marker-start", "marker-mid", "marker-end"}

	return emulateWritePaintOrderCopies101(rawName, attrs, order, hasMarkers, baseDrop), true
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

		return num / emulatePercentDiv101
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
		return 0, 0, 0, emulateOpaque101, true
	}

	lower := strings.ToLower(value)

	if named, ok := namedColors101[lower]; ok {
		return named[0], named[1], named[2], named[3], true
	}

	if strings.HasPrefix(lower, "#") {
		hexRed, hexGreen, hexBlue, hexAlpha, hexOK := parseHexColor101(lower[1:])
		if hexOK {
			return hexRed, hexGreen, hexBlue, hexAlpha, true
		}

		return 0, 0, 0, 0, false
	}

	for _, fnName := range []string{"rgb(", "rgba("} {
		compRed, compGreen, compBlue, compAlpha, compOK, matched := parseRGBFunction101(lower, fnName)
		if matched {
			if compOK {
				return compRed, compGreen, compBlue, compAlpha, true
			}

			return 0, 0, 0, 0, false
		}
	}

	return 0, 0, 0, 0, false
}

func hexDigitValue101(ch byte) (uint8, bool) {
	switch {
	case ch >= '0' && ch <= '9':
		return ch - '0', true
	case ch >= 'a' && ch <= 'f':
		return ch - 'a' + emulateHexDigitOffset101, true
	default:
		return 0, false
	}
}

func hexPairValue101(hexPart string, at int) (uint8, bool) {
	hiDigit, hiOK := hexDigitValue101(hexPart[at])
	loDigit, loOK := hexDigitValue101(hexPart[at+1])

	return hiDigit*emulateHexPairBase101 + loDigit, hiOK && loOK
}

func parseShortHexColor101(hexPart string) (uint8, uint8, uint8, uint8, bool) {
	values := make([]uint8, 0, len(hexPart))

	for idx := range len(hexPart) {
		digitValue, digitOK := hexDigitValue101(hexPart[idx])
		if !digitOK {
			return 0, 0, 0, 0, false
		}

		values = append(values, digitValue*emulateHexExpand101)
	}

	alphaValue := uint8(emulateOpaque101)
	if len(values) == emulateHexShortRGBA101 {
		alphaValue = values[emulateRGBComponentCount101]
	}

	return values[0], values[1], values[2], alphaValue, true
}

func parseLongHexColor101(hexPart string) (uint8, uint8, uint8, uint8, bool) {
	values := make([]uint8, 0, len(hexPart)/emulatePairCount101)

	for at := 0; at < len(hexPart); at += emulatePairCount101 {
		pairValue, pairOK := hexPairValue101(hexPart, at)
		if !pairOK {
			return 0, 0, 0, 0, false
		}

		values = append(values, pairValue)
	}

	alphaValue := uint8(emulateOpaque101)
	if len(values) == emulateHexLongRGBA101 {
		alphaValue = values[emulateRGBComponentCount101]
	}

	return values[0], values[1], values[2], alphaValue, true
}

func parseHexColor101(hexPart string) (uint8, uint8, uint8, uint8, bool) {
	switch len(hexPart) {
	case emulateHexShortRGB101, emulateHexShortRGBA101:
		return parseShortHexColor101(hexPart)
	case emulateHexLongRGB101, emulateHexLongRGBA101:
		return parseLongHexColor101(hexPart)
	default:
		return 0, 0, 0, 0, false
	}
}

func parseRGBComponent101(part string) (uint8, bool) {
	if strings.HasSuffix(part, "%") {
		num, err := strconv.ParseFloat(part[:len(part)-1], 64)
		if err != nil {
			return 0, false
		}

		return uint8(math.Round(num * emulateOpaque101 / emulatePercentDiv101)), true
	}

	num, err := strconv.ParseFloat(part, 64)
	if err != nil {
		return 0, false
	}

	return uint8(math.Round(num)), true
}

func parseRGBFunction101(lower, fnName string) (uint8, uint8, uint8, uint8, bool, bool) {
	if !strings.HasPrefix(lower, fnName) || !strings.HasSuffix(lower, ")") {
		return 0, 0, 0, 0, false, false
	}

	parts := strings.Split(lower[len(fnName):len(lower)-1], ",")

	neededParts := emulateRGBComponentCount101
	if fnName == "rgba(" {
		neededParts = emulateRGBAComponentCount101
	}

	if len(parts) != neededParts {
		return 0, 0, 0, 0, false, true
	}

	components := make([]uint8, 0, emulateRGBComponentCount101)

	for idx := range emulateRGBComponentCount101 {
		componentValue, componentOK := parseRGBComponent101(strings.TrimSpace(parts[idx]))
		if !componentOK {
			return 0, 0, 0, 0, false, true
		}

		components = append(components, componentValue)
	}

	alphaValue := uint8(emulateOpaque101)
	if neededParts == emulateRGBAComponentCount101 {
		alphaValue = uint8(math.Round(parseNumber101(parts[emulateRGBComponentCount101]) * emulateOpaque101))
	}

	return components[0], components[1], components[2], alphaValue, true, true
}

func parseStop101(attrs []emulateAttr) gradStop101 {
	offset := 0.0

	if raw, ok := emulateGetAttr101(attrs, "offset"); ok {
		offset = parseNumber101(raw)
	}

	colorRaw, colorOK := emulateAttrOrStyle101(attrs, "stop-color")
	redChannel, greenChannel, blueChannel, alphaChannel, parsed := parseColor101(colorRaw)

	if !colorOK {
		redChannel, greenChannel, blueChannel, alphaChannel, parsed = 0, 0, 0, emulateOpaque101, true
	}

	alpha := float64(alphaChannel) / emulateOpaque101

	if raw, ok := emulateAttrOrStyle101(attrs, "stop-opacity"); ok {
		alpha *= parseNumber101(raw)
	}

	if alpha < 0 {
		alpha = 0
	} else if alpha > 1 {
		alpha = 1
	}

	return gradStop101{offset: offset, r: redChannel, g: greenChannel, b: blueChannel, alpha: alpha, bad: !parsed}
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

func collectGradientClose101(current *gradDef101, lower string, depth int,
	grads map[string]*gradDef101) (int, *gradDef101) {
	if current == nil || lower != current.lower {
		return depth, current
	}

	depth--

	if depth != 0 {
		return depth, current
	}

	current.stops = normalizeStops101(current.stops)

	if current.id != "" {
		grads[current.id] = current
	}

	return depth, nil
}

func collectGradientStart101(current *gradDef101, depth int, lower, rawName string,
	attrs []emulateAttr, selfClose bool, grads map[string]*gradDef101) (int, *gradDef101) {
	gradID, _ := emulateGetAttr101(attrs, "id")

	switch {
	case current != nil:
		if !selfClose {
			depth++
		}

		return depth, current
	case selfClose:
		if gradID != "" {
			grads[gradID] = &gradDef101{id: gradID, rawTag: canonicalTag101(rawName), lower: lower, attrs: attrs, stops: nil}
		}

		return depth, current
	default:
		return 1, &gradDef101{id: gradID, rawTag: canonicalTag101(rawName), lower: lower, attrs: attrs, stops: nil}
	}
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

		end, tagOK := emulateTagEnd101(data, start)
		if !tagOK {
			break
		}

		rawName, attrs, selfClose, isClose := emulateParseTag101(data, start, end)
		lower := strings.ToLower(rawName)

		switch {
		case isClose:
			depth, current = collectGradientClose101(current, lower, depth, grads)
		case lower == ftLinearGradientLower || lower == ftRadialGradientLower:
			depth, current = collectGradientStart101(current, depth, lower, rawName, attrs, selfClose, grads)
		case lower == ftStopTagLower && current != nil:
			current.stops = append(current.stops, parseStop101(attrs))
		}

		pos = end + 1
	}

	return grads
}

func srgbToLinear101(value float64) float64 {
	if value <= emulateSRGBLinearThreshold101 {
		return value / emulateSRGBLinearDivisor101
	}

	return math.Pow((value+emulateSRGBEncodeOffset101)/emulateSRGBEncodeScale101, emulateSRGBEncodeExponent101)
}

func linearToSRGB101(value float64) float64 {
	switch {
	case value <= 0:
		return 0
	case value < emulateSRGBDecodeThreshold101:
		return emulateSRGBLinearDivisor101 * value
	case value < 1:
		return emulateSRGBEncodeScale101*math.Pow(value, emulateSRGBDecodeExponent101) - emulateSRGBEncodeOffset101
	default:
		return 1
	}
}

func clampByte101(value float64) uint8 {
	if value < 0 {
		return 0
	}

	if value > emulateOpaque101 {
		return emulateOpaque101
	}

	return uint8(math.Round(value))
}

func lerpStopLinear101(firstStop, secondStop gradStop101, interpFactor float64) gradStop101 {
	offset := firstStop.offset + (secondStop.offset-firstStop.offset)*interpFactor
	alpha := firstStop.alpha + (secondStop.alpha-firstStop.alpha)*interpFactor

	lerpChannel := func(firstChannel, secondChannel uint8) uint8 {
		firstPremult := srgbToLinear101(float64(firstChannel)/emulateOpaque101) * firstStop.alpha
		secondPremult := srgbToLinear101(float64(secondChannel)/emulateOpaque101) * secondStop.alpha
		premult := firstPremult + (secondPremult-firstPremult)*interpFactor

		straight := 0.0

		if alpha > emulateStopEpsilon101 {
			straight = premult / alpha
		}

		return clampByte101(linearToSRGB101(straight) * emulateOpaque101)
	}

	return gradStop101{
		offset: offset,
		r:      lerpChannel(firstStop.r, secondStop.r),
		g:      lerpChannel(firstStop.g, secondStop.g),
		b:      lerpChannel(firstStop.b, secondStop.b),
		alpha:  alpha,
		bad:    false,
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

	if stop.alpha < emulateAlphaNearOne101 {
		out.WriteString(` stop-opacity="`)
		out.WriteString(strconv.FormatFloat(stop.alpha, 'f', -1, 64))
		out.WriteByte('"')
	}

	out.WriteString("/>")
}

func expandStopsLinear101(stops []gradStop101) (string, bool) {
	if len(stops) < emulatePairCount101 {
		return "", false
	}

	for _, stop := range stops {
		if stop.bad {
			return "", false
		}
	}

	var out strings.Builder

	out.Grow(len(stops) * linearSteps101 * emulateStopBytes101)
	writeStop101(&out, exactStop101(stops[0]))

	for idx := 0; idx+1 < len(stops); idx++ {
		firstStop, secondStop := stops[idx], stops[idx+1]
		if secondStop.offset <= firstStop.offset {
			continue
		}

		for step := 1; step < linearSteps101; step++ {
			writeStop101(&out, lerpStopLinear101(firstStop, secondStop, float64(step)/linearSteps101))
		}

		writeStop101(&out, exactStop101(secondStop))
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
	cloneID, cloneIDOK := gradientCloneID101(grad.id)
	if !cloneIDOK {
		return "", "", false
	}

	expanded, expandOK := expandStopsLinear101(grad.stops)
	if !expandOK {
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

	var pathBuilder strings.Builder

	pathBuilder.Grow(len(points) + emulatePathGrowSlack101)
	pathBuilder.WriteString("M" + strconv.FormatFloat(nums[0], 'f', -1, 64) + " " +
		strconv.FormatFloat(nums[1], 'f', -1, 64))

	for idx := 2; idx+1 < len(nums); idx += 2 {
		pathBuilder.WriteString("L" + strconv.FormatFloat(nums[idx], 'f', -1, 64) + " " +
			strconv.FormatFloat(nums[idx+1], 'f', -1, 64))
	}

	pathBuilder.WriteString("Z")

	return emulateEvenOddSettle101(pathBuilder.String())
}

type emulatePaint101State struct {
	data        []byte
	out         bytes.Buffer
	grads       map[string]*gradDef101
	inserted    map[string]bool
	changed     bool
	flush       int
	defsDepth   int
	pendingWrap string
}

type emulatePaint101Tag struct {
	rawName    string
	lower      string
	outName    string
	attrs      []emulateAttr
	attrs2     []emulateAttr
	selfClose  bool
	isGradient bool
	defsBefore int
	modified   bool
	prefix     string
}

func (state *emulatePaint101State) prepareGradients101() {
	if bytesContainsFold(state.data, []byte("color-interpolation")) ||
		bytesContainsFold(state.data, []byte("linearrgb")) {
		state.grads = collectGradients101(state.data)
		state.inserted = make(map[string]bool, len(state.grads))
	}
}

func (state *emulatePaint101State) markChanged(tagStart int, replacement string) {
	if !state.changed {
		state.out.Grow(len(state.data) + len(state.data)/4 + ftBufferGrowSlack)
	}

	state.out.Write(state.data[state.flush:tagStart])
	state.out.WriteString(replacement)

	state.changed = true
}

func (state *emulatePaint101State) handleCloseTag101(tagStart, tagEnd int, rawName, lower string) {
	if lower == "defs" && state.defsDepth > 0 {
		state.defsDepth--
	}

	if state.pendingWrap != "" && lower == state.pendingWrap {
		state.markChanged(tagStart, "</"+canonicalTag101(rawName)+"></defs>")

		state.flush = tagEnd + 1
		state.pendingWrap = ""

		return
	}

	if lower == ftLinearGradientLower || lower == ftRadialGradientLower {
		canonClose := "</" + canonicalTag101(rawName) + ">"

		if canonClose != string(state.data[tagStart:tagEnd+1]) {
			state.markChanged(tagStart, canonClose)

			state.flush = tagEnd + 1
		}
	}
}

func emulateShouldRebuildLinear101(state *emulatePaint101State, tag *emulatePaint101Tag) bool {
	return tag.isGradient && !tag.selfClose && state.grads != nil && emulateInterpLinear101(tag.attrs)
}

func emulateWrapGradientText101(text string, defsBefore int) string {
	if defsBefore != 0 {
		return text
	}

	return "<defs>" + text + "</defs>"
}

func (state *emulatePaint101State) rebuildLinearGradientTag101(tag *emulatePaint101Tag,
	tagEnd int) (string, int, bool) {
	if !emulateShouldRebuildLinear101(state, tag) {
		return "", 0, false
	}

	gradID, hasID := emulateGetAttr101(tag.attrs, "id")
	if !hasID {
		return "", 0, false
	}

	grad, gradFound := state.grads[gradID]
	if !gradFound {
		return "", 0, false
	}

	expanded, expandOK := expandStopsLinear101(grad.stops)
	if !expandOK {
		return "", 0, false
	}

	closeEnd, foundClose := emulateFindGradientClose101(state.data, tagEnd+1, tag.lower)
	if !foundClose {
		return "", 0, false
	}

	elementText := emulateEmitTag101(canonicalTag101(tag.rawName), tag.attrs, false) + expanded +
		"</" + canonicalTag101(tag.rawName) + ">"

	return emulateWrapGradientText101(elementText, tag.defsBefore), closeEnd, true
}

func emulateApplyStopStyle101(tag *emulatePaint101Tag) {
	if tag.lower != ftStopTagLower {
		return
	}

	styleText, hasStyle := emulateGetAttr101(tag.attrs, ftailStyleName)
	if !hasStyle {
		return
	}

	for _, prop := range []string{"stop-color", "stop-opacity"} {
		value := emulateStyleProp101(styleText, prop)
		if value == "" {
			continue
		}

		if currentValue, currentOK := emulateGetAttr101(tag.attrs2, prop); !currentOK || currentValue != value {
			tag.attrs2 = emulateSetAttr101(tag.attrs2, prop, value)
			tag.modified = true
		}
	}
}

func emulateApplyCrispSnap101(tag *emulatePaint101Tag) {
	if !emulateCrisp101(tag.attrs) {
		return
	}

	for _, attr := range tag.attrs {
		attrLower := strings.ToLower(attr.name)

		if emulateCrispAttr101(tag.lower, attrLower) {
			if snappedValue, snapOK := emulateSnapPixel101(attr.value); snapOK {
				tag.attrs2 = emulateSetAttr101(tag.attrs2, attr.name, snappedValue)
				tag.modified = true
			}
		}
	}
}

func emulateApplyEvenOddPath101(tag *emulatePaint101Tag) {
	if tag.lower != emulatePathTag101 {
		return
	}

	if !emulateEvenOdd101(tag.attrs) {
		return
	}

	pathData, hasPath := emulateGetAttr101(tag.attrs, "d")
	if !hasPath {
		return
	}

	fixedPath, fixedOK := emulateEvenOddPathD101(pathData)
	if !fixedOK {
		return
	}

	tag.attrs2 = emulateSetAttr101(tag.attrs2, "d", fixedPath)
	tag.modified = true
}

func emulateApplyEvenOddPolygon101(tag *emulatePaint101Tag) {
	if tag.lower != ftailPolygonTag || !tag.selfClose {
		return
	}

	if !emulateEvenOdd101(tag.attrs) {
		return
	}

	pointsValue, hasPoints := emulateGetAttr101(tag.attrs, "points")
	if !hasPoints {
		return
	}

	settledPath, settledOK := emulatePolygonPath101(pointsValue)
	if !settledOK {
		return
	}

	tag.outName = emulatePathTag101
	tag.attrs2 = emulateDropAttr101(tag.attrs2, "points", "fill-rule")
	tag.attrs2 = emulateSetAttr101(tag.attrs2, "d", settledPath)
	tag.modified = true
}

func (state *emulatePaint101State) applyLinearRGBClones101(tag *emulatePaint101Tag) {
	if state.grads == nil {
		return
	}

	if !emulateInterpLinear101(tag.attrs) {
		return
	}

	for _, paintAttr := range []string{emulateFillAttr101, emulateStrokeAttr101} {
		paintValue, paintOK := emulateGetAttr101(tag.attrs2, paintAttr)
		if !paintOK {
			continue
		}

		refID, isRef := parseURLRef101(paintValue)
		if !isRef {
			continue
		}

		grad, gradFound := state.grads[refID]
		if !gradFound {
			continue
		}

		cloneID, cloneText, cloneOK := linearGradientClone101(grad)
		if !cloneOK {
			continue
		}

		if !state.inserted[cloneID] {
			tag.prefix += cloneText
			state.inserted[cloneID] = true
		}

		tag.attrs2 = emulateSetAttr101(tag.attrs2, paintAttr, "url(#"+cloneID+")")
		tag.modified = true
	}
}

func emulateGradientWrapFlags101(isGradient, selfClose bool, defsBefore int) (bool, bool) {
	wrapSelf := isGradient && selfClose && defsBefore == 0
	wrapOpen := isGradient && !selfClose && defsBefore == 0

	return wrapSelf, wrapOpen
}

func emulateTagReplacementNeeded101(tag *emulatePaint101Tag, splitOK, wrapSelf, wrapOpen bool) bool {
	return splitOK || tag.modified || wrapSelf || wrapOpen || tag.prefix != ""
}

func emulateAssembleTagReplacement101(tag *emulatePaint101Tag, splitText string,
	splitOK, wrapSelf, wrapOpen bool) string {
	replacement := tag.prefix

	if wrapSelf || wrapOpen {
		replacement += "<defs>"
	}

	if splitOK {
		replacement += splitText
	} else {
		replacement += emulateEmitTag101(tag.outName, tag.attrs2, tag.selfClose)
	}

	if wrapSelf {
		replacement += "</defs>"
	}

	return replacement
}

func (state *emulatePaint101State) processOpenTag101(tagStart, tagEnd int, rawName string,
	attrs []emulateAttr, selfClose bool) int {
	lower := strings.ToLower(rawName)
	outName := canonicalTag101(rawName)

	tag := &emulatePaint101Tag{
		rawName:    rawName,
		lower:      lower,
		outName:    outName,
		attrs:      attrs,
		attrs2:     attrs,
		selfClose:  selfClose,
		isGradient: lower == ftLinearGradientLower || lower == ftRadialGradientLower,
		defsBefore: state.defsDepth,
		modified:   outName != rawName,
		prefix:     "",
	}

	// A gradient carrying linearRGB itself: rebuild the whole element
	// with expanded stops so canvas lerps dense sRGB steps that match
	// linear-light interpolation at the authored stops.
	if replacementText, closeEnd, rebuilt := state.rebuildLinearGradientTag101(tag, tagEnd); rebuilt {
		state.markChanged(tagStart, replacementText)

		state.flush = closeEnd + 1

		return state.flush
	}

	emulateApplyStopStyle101(tag)
	emulateApplyCrispSnap101(tag)
	emulateApplyEvenOddPath101(tag)
	emulateApplyEvenOddPolygon101(tag)
	state.applyLinearRGBClones101(tag)

	splitText, splitOK := emulatePaintOrderSplit101(tag.outName, strings.ToLower(tag.outName), tag.attrs2, tag.selfClose)
	wrapSelf, wrapOpen := emulateGradientWrapFlags101(tag.isGradient, tag.selfClose, tag.defsBefore)

	if emulateTagReplacementNeeded101(tag, splitOK, wrapSelf, wrapOpen) {
		state.markChanged(tagStart, emulateAssembleTagReplacement101(tag, splitText, splitOK, wrapSelf, wrapOpen))

		state.flush = tagEnd + 1
	}

	if tag.lower == "defs" && !tag.selfClose {
		state.defsDepth++
	}

	if tag.isGradient && !tag.selfClose && tag.defsBefore == 0 {
		state.pendingWrap = tag.lower
	}

	return tagEnd + 1
}

// emulateSVGPaint101 applies the subset A rewrites in one tag scan.
func emulateSVGPaint101(data []byte) []byte {
	if !svgPaint101MayRewrite(data) {
		return data
	}

	var state emulatePaint101State

	state.data = data
	state.prepareGradients101()

	pos, tags := 0, 0

	for pos < len(data) {
		tags++

		if tags > maxEmulateTags101 {
			break
		}

		start, end, tagFound := toFindNextEmulateTag(data, pos)
		if !tagFound {
			break
		}

		rawName, attrs, selfClose, isClose := emulateParseTag101(data, start, end)

		if rawName == "" {
			pos = end + 1

			continue
		}

		lower := strings.ToLower(rawName)

		if isClose {
			state.handleCloseTag101(start, end, rawName, lower)
			pos = end + 1

			continue
		}

		pos = state.processOpenTag101(start, end, rawName, attrs, selfClose)
	}

	if !state.changed {
		return data
	}

	state.out.Write(data[state.flush:])

	return state.out.Bytes()
}
