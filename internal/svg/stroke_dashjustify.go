package svg

import (
	"math"
	"strconv"
	"strings"

	"github.com/tdewolff/canvas"
)

// Raster emulation for stroke-dash-justify and stroke-dashadjust
// (phase 101.2.7 and 101.2.8), ported from Blinkless
// internal/svg/paint_ext_emulate.go (paintExtRead, paintExtFitDashes,
// paintExtCenterline) and paint_ext_emit.go (dashedCenter), plus the
// layout grammars in internal/layout/declared_svgpaint.go
// (svgDashJustify, svgDashAdjust) and the bake alias in
// internal/layout/svg_paint_ext.go (writeSVGPaintExtShaping names
// stroke-dashadjust as stroke-dash-justify, justify first).
//
// The fit stretches or compresses the dash list so a whole number of
// periods fits one subpath: a closed subpath fits n periods exactly,
// an open one fits n periods plus a final dash, so it starts and ends
// on a dash. The target picks what scales: dashes, gaps, or both
// together when no target is given. Fitting resets the dash offset
// to zero, as upstream paintExtCenterline does. The fitted dashes
// are cut out of the shape as real geometry (the stroke_break.go
// dash-span precedent) and the canvas strokes the finished pieces
// centered, with no dash array involved.
//
// The dash intervals are computed in effective user units: the canvas
// rasterizer scales stroke-dasharray and stroke-dashoffset by the
// stroke width at draw time (canvas.ScaleDash), so the written dash
// list is multiplied by the written stroke width before cutting.
// That keeps every unfitted dash in phase with the control render,
// which is what makes a one-declaration control meaningful. Upstream
// cuts at the written lengths, which only agrees with its own native
// dashes when the stroke width is 1.
//
// Accepted values, mirroring the upstream layout grammars:
// stroke-dash-justify takes none, or stretch or compress and dashes
// or gaps in either order, each at most once; stroke-dashadjust
// takes none, or stretch or compress with an optional dashes or
// gaps after the mode. The two spellings are aliases of one fit: a
// valid stroke-dash-justify (none included) wins over
// stroke-dashadjust. Default, absent, invalid (with no valid
// partner), or none leaves the tag untouched.
//
// Limits, each leaving the shape untouched: only self-closing leaf
// shapes (line, polyline, polygon, path, rect, circle, ellipse) with
// plain-number geometry; a clip-path, a paint-order or any marker on
// the tag keeps the authored tag (the stroke_break.go limits);
// properties set on a parent group are not read here, the layout
// serializer inherits CSS values onto the shape first. A fit that
// cannot be made (subpath shorter than one dash, a zero scaled sum,
// or a dash count over the cap) keeps the native dash list, with the
// offset still reset when a justify mode was given, as upstream
// does. Combining justify with dash-corner or stroke alignment in
// one tag is not modeled: the first pass that cuts the dashes wins.

const (
	sdjEpsilon   = 1e-6
	sdjMaxDashes = 20000
	sdjNone      = "none"
	sdjStretch   = "stretch"
	sdjCompress  = "compress"
	sdjDashes    = "dashes"
	sdjGaps      = "gaps"
)

// EmulateSVGStrokeDashJustify rewrites dashed shapes that carry a
// stroke-dash-justify or stroke-dashadjust fit into a fill copy plus
// a stroke copy whose fitted dashes are cut as real geometry. It
// returns data unchanged when no shape needs a fit. Call it before
// parsing, together with the other emulations.
func EmulateSVGStrokeDashJustify(data []byte) []byte {
	if !bytesContainsFold(data, []byte("stroke-dash-justify")) &&
		!bytesContainsFold(data, []byte("stroke-dashadjust")) {
		return data
	}

	return sbEmulateLoop(data, sdjRewriteTagSafe)
}

func sdjRewriteTagSafe(rawName string, attrs []emulateAttr) (string, bool) {
	var out string

	var rewrittenOK bool

	defer func() {
		if recover() != nil {
			out, rewrittenOK = "", false
		}
	}()

	out, rewrittenOK = sdjRewriteTag(rawName, attrs)

	return out, rewrittenOK
}

func sdjRewriteTag(rawName string, attrs []emulateAttr) (string, bool) {
	lower := strings.ToLower(rawName)
	if !saIsLeafShape(lower) {
		return "", false
	}

	index := sdjAttrIndex(attrs)
	if sbBlockedTag(index) {
		return "", false
	}

	mode, target, justifyOK := sdjReadJustify(attrs)
	if !justifyOK {
		return "", false
	}

	dashes, offset, okParams := sdjStrokeParams(index)
	if !okParams {
		return "", false
	}

	shape := sdjShape(lower, index)
	if shape == nil || shape.Empty() {
		return "", false
	}

	cut, changed := sdjCenterline(shape, dashes, offset, mode, target)
	if !changed || cut == nil || cut.Empty() {
		return "", false
	}

	dropJustify := []string{"stroke-dash-justify", "stroke-dashadjust", "stroke-dasharray", "stroke-dashoffset"}

	base := sdjEmitTag(rawName, attrs,
		append(append([]string{}, dropJustify...), "stroke"),
		append(append([]string{}, dropJustify...), "stroke"),
		[][2]string{{"stroke", sdjNone}})

	strokeCopy := sdjEmitTag(bcPathTag, attrs,
		[]string{"stroke-dash-justify", "stroke-dashadjust", "stroke-dasharray", "stroke-dashoffset", "id",
			"d", "points", "x", "y", "width", "height", "rx", "ry", "cx", "cy", "r",
			"x1", "y1", "x2", "y2", "fill", "fill-opacity"},
		dropJustify,
		[][2]string{{"d", cut.ToSVG()}, {"fill", sdjNone}, {"stroke-dasharray", sdjNone}})

	return base + strokeCopy, true
}

func sdjStrokeParams(index map[string]string) ([]float64, float64, bool) {
	strokePaint := sdjFirstField(sdjStyleOrAttr(index, "stroke"))
	if strokePaint == "" || strings.EqualFold(strokePaint, sdjNone) {
		return nil, 0, false
	}

	width := sbStrokeWidth(index)

	dashes := sdjDashArray(sdjStyleOrAttr(index, "stroke-dasharray"), width)
	if len(dashes) == 0 {
		return nil, 0, false
	}

	return dashes, sbDashOffset(index, width), true
}

// sdjCenterline cuts the fitted dash spans of shape out as geometry.
// changed is false when every fitted span equals the native span
// (original dashes at the original offset), which keeps the native
// dash rendering byte for byte.
func sdjCenterline(shape *canvas.Path, dashes []float64, offset float64, mode, target string) (*canvas.Path, bool) {
	out := &canvas.Path{}
	changed := false

	for _, sub := range shape.Split() {
		length := sdjSubLength(sub)
		if length <= sdjEpsilon {
			continue
		}

		native := sdjIntervals(length, dashes, offset)
		if native == nil {
			return nil, false
		}

		fitted := sdjFitDashes(dashes, length, sub.Closed(), mode, target)
		spans := sdjIntervals(length, fitted, 0)

		if spans == nil {
			return nil, false
		}

		if !sdjSpansEqual(native, spans) {
			changed = true
		}

		out = out.Append(sdjDashPath(sub, spans, length))
	}

	if !changed {
		return nil, false
	}

	return out, true
}

func sdjSpansEqual(first, other [][2]float64) bool {
	return sbSpansEqual(first, other)
}

// sdjReadJustify resolves the two spellings onto a fit mode and
// target. A valid stroke-dash-justify wins over stroke-dashadjust,
// none included. ok is false for absent, none, or invalid values.
func sdjReadJustify(attrs []emulateAttr) (string, string, bool) {
	raw := sdjValidProp(attrs, "stroke-dash-justify", sdjGrammarJustify)
	if raw == "" {
		raw = sdjValidProp(attrs, "stroke-dashadjust", sdjGrammarAdjust)
	}

	if raw == "" || raw == sdjNone {
		return "", "", false
	}

	var mode, target string

	for _, token := range strings.Fields(raw) {
		switch token {
		case sdjStretch, sdjCompress:
			mode = token
		case sdjDashes, sdjGaps:
			target = token
		}
	}

	if mode == "" {
		return "", "", false
	}

	return mode, target, true
}

// sdjValidProp reads a property from the style attribute first (last
// valid declaration wins, so a malformed repeat keeps the earlier
// valid value), then from the attribute of the same name. It returns
// the canonical valid value, or "".
func sdjValidProp(attrs []emulateAttr, name string, valid func(string) (string, bool)) string {
	if style, ok := emulateGetAttr101(attrs, ftailStyleName); ok {
		found := ""

		for _, decl := range strings.Split(style, ";") {
			key, value, cut := strings.Cut(decl, ":")
			if !cut || !strings.EqualFold(strings.TrimSpace(key), name) {
				continue
			}

			if candidate, validOK := valid(strings.TrimSpace(value)); validOK {
				found = candidate
			}
		}

		if found != "" {
			return found
		}
	}

	if value, ok := emulateGetAttr101(attrs, name); ok {
		if candidate, validOK := valid(value); validOK {
			return candidate
		}
	}

	return ""
}

// sdjGrammarJustify accepts none, or stretch or compress and dashes
// or gaps in either order, each at most once. Canonical order is
// mode first. Mirrors the upstream layout grammar svgDashJustify.
func sdjGrammarJustify(raw string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == sdjNone {
		return lower, true
	}

	var mode, target string

	for _, token := range strings.Fields(lower) {
		if !sdjApplyJustifyToken(token, &mode, &target) {
			return "", false
		}
	}

	parts := make([]string, 0, ftPairLen)

	for _, part := range []string{mode, target} {
		if part != "" {
			parts = append(parts, part)
		}
	}

	return strings.Join(parts, " "), len(parts) > 0
}

func sdjApplyJustifyToken(token string, mode, target *string) bool {
	switch {
	case (token == sdjStretch || token == sdjCompress) && *mode == "":
		*mode = token

		return true
	case (token == sdjDashes || token == sdjGaps) && *target == "":
		*target = token

		return true
	default:
		return false
	}
}

// sdjGrammarAdjust accepts none, or stretch or compress with an
// optional dashes or gaps after the mode. Mirrors the upstream
// layout grammar svgDashAdjust.
func sdjGrammarAdjust(raw string) (string, bool) {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))

	switch {
	case len(fields) == 1 && (fields[0] == sdjNone || fields[0] == sdjStretch || fields[0] == sdjCompress):
		return fields[0], true
	case len(fields) == 2 && (fields[0] == sdjStretch || fields[0] == sdjCompress) &&
		(fields[1] == sdjDashes || fields[1] == sdjGaps):
		return fields[0] + " " + fields[1], true
	}

	return "", false
}

// sdjFitDashes stretches or compresses the dash list so a whole
// number of periods fits the subpath. A closed subpath fits n
// periods exactly. An open one fits n periods and a final dash, so
// it starts and ends on a dash. The list stays as it was when the
// fit is not possible. Ported from upstream paintExtFitDashes.
func sdjFitDashes(dashes []float64, length float64, closed bool, mode, target string) []float64 {
	factor, okFactor := sdjFitFactor(dashes, length, closed, mode, target)
	if !okFactor {
		return dashes
	}

	return sdjScaleDashes(dashes, target, factor)
}

func sdjDashGapSums(dashes []float64) (float64, float64) {
	var dashSum, gapSum float64

	for idx, value := range dashes {
		if idx%ftPairLen == 0 {
			dashSum += value
		} else {
			gapSum += value
		}
	}

	return dashSum, gapSum
}

func sdjTargetSums(dashSum, gapSum float64, target string) (float64, float64, bool) {
	switch target {
	case sdjDashes:
		return dashSum, gapSum, true
	case sdjGaps:
		return gapSum, dashSum, false
	default:
		return dashSum + gapSum, 0, true
	}
}

func sdjFitSpan(dashes []float64, length float64, closed bool) (float64, float64) {
	if !closed {
		return length - dashes[0], dashes[0]
	}

	return length, 0
}

func sdjFitCount(span, period float64, mode string) float64 {
	if mode == sdjCompress {
		return math.Ceil(span / period)
	}

	return math.Floor(span / period)
}

func sdjAdjustFitTerms(num, den, tail float64, dashScales bool) (float64, float64) {
	if tail <= 0 {
		return num, den
	}

	if dashScales {
		return num, den + tail
	}

	return num - tail, den
}

func sdjFitFactor(dashes []float64, length float64, closed bool, mode, target string) (float64, bool) {
	if mode == "" || length <= 0 {
		return 0, false
	}

	dashSum, gapSum := sdjDashGapSums(dashes)
	period := dashSum + gapSum

	scaled, other, dashScales := sdjTargetSums(dashSum, gapSum, target)
	if scaled <= 0 || period <= 0 {
		return 0, false
	}

	span, tail := sdjFitSpan(dashes, length, closed)
	if span <= 0 {
		return 0, false
	}

	count := sdjFitCount(span, period, mode)
	if count < 1 {
		return 0, false
	}

	// count * (other + s*scaled) + tail', with tail' = tail * s when
	// the first dash scales and tail otherwise, equals length.
	num, den := sdjAdjustFitTerms(length-count*other, count*scaled, tail, dashScales)

	if den <= 0 || num <= 0 {
		return 0, false
	}

	return num / den, true
}

func sdjDashScales(target string, isDash bool) bool {
	return target == "" || (target == sdjDashes && isDash) || (target == sdjGaps && !isDash)
}

func sdjScaleDashes(dashes []float64, target string, factor float64) []float64 {
	out := make([]float64, len(dashes))

	for idx, value := range dashes {
		if sdjDashScales(target, idx%ftPairLen == 0) {
			value *= factor
		}

		out[idx] = value
	}

	return out
}

// sdjSubLength sums the segment lengths of one subpath.
func sdjSubLength(sub *canvas.Path) float64 {
	total := 0.0
	scan := sub.Scanner()

	for scan.Scan() {
		switch scan.Cmd() {
		case canvas.MoveToCmd:
			continue
		case canvas.CloseCmd:
			seg := &canvas.Path{}
			seg.MoveTo(scan.Start().X, scan.Start().Y)
			seg.LineTo(scan.End().X, scan.End().Y)
			total += seg.Length()
		default:
			total += scan.Path().Length()
		}
	}

	return total
}

// sdjIntervals lists the dash spans along a subpath of the given
// length. The dash list and offset are already in effective user
// units. It shares the sbIntervals implementation.
func sdjIntervals(length float64, dashes []float64, offset float64) [][2]float64 {
	return sbIntervals(length, dashes, offset)
}

// sdjDashPath cuts the dash spans out of one subpath. A closed
// subpath whose last and first spans touch the seam gets them
// joined. It shares the sbDashPath implementation.
func sdjDashPath(sub *canvas.Path, spans [][2]float64, length float64) *canvas.Path {
	return sbDashPath(sub, spans, length)
}

// sdjShape builds the shape as a canvas path in user units, or nil.
func sdjShape(name string, index map[string]string) *canvas.Path {
	if name == saLineTag {
		return sdjLinePath(index)
	}

	if name == saPolylineTag {
		path, ok := sdjPoints(index["points"], false)
		if !ok {
			return nil
		}

		return path
	}

	if name == bcPolygonTag {
		path, ok := sdjPoints(index["points"], true)
		if !ok {
			return nil
		}

		return path
	}

	if name == bcPathTag {
		return sdjParsedPath(index)
	}

	if name == bcRectTag {
		return sdjRectPath(index)
	}

	if name == bcCircleTag {
		return sdjCirclePath(index)
	}

	if name == bcEllipseTag {
		return sdjEllipsePath(index)
	}

	return nil
}

func sdjLinePath(index map[string]string) *canvas.Path {
	path := &canvas.Path{}
	path.MoveTo(sdjNum(index, "x1"), sdjNum(index, "y1"))
	path.LineTo(sdjNum(index, "x2"), sdjNum(index, "y2"))

	return path
}

func sdjParsedPath(index map[string]string) *canvas.Path {
	d := strings.TrimSpace(index["d"])
	if d == "" {
		return nil
	}

	path, err := canvas.ParseSVGPath(d)
	if err != nil || path == nil || path.Empty() {
		return nil
	}

	return path
}

func sdjCirclePath(index map[string]string) *canvas.Path {
	radius := sdjNum(index, "r")
	if radius <= 0 {
		return nil
	}

	return canvas.Circle(radius).Translate(sdjNum(index, "cx"), sdjNum(index, "cy"))
}

func sdjEllipsePath(index map[string]string) *canvas.Path {
	radiusX, radiusY := sdjNum(index, "rx"), sdjNum(index, "ry")
	if radiusX <= 0 || radiusY <= 0 {
		return nil
	}

	return canvas.Ellipse(radiusX, radiusY).Translate(sdjNum(index, "cx"), sdjNum(index, "cy"))
}

func sdjRectPath(index map[string]string) *canvas.Path {
	width, height := sdjNum(index, "width"), sdjNum(index, "height")
	if width <= 0 || height <= 0 {
		return nil
	}

	posX, posY := sdjNum(index, "x"), sdjNum(index, "y")
	radiusX, radiusY := sdjNum(index, "rx"), sdjNum(index, "ry")

	if radiusX <= 0 {
		radiusX = radiusY
	}

	if radiusX > 0 {
		radius := math.Min(radiusX, math.Min(width, height)/strokeAlignDouble)

		return canvas.RoundedRectangle(width, height, radius).Translate(posX, posY)
	}

	return canvas.Rectangle(width, height).Translate(posX, posY)
}

func sdjPoints(points string, closed bool) (*canvas.Path, bool) {
	return sbPoints(points, closed)
}

// sdjAttrIndex indexes parsed attributes by lowercase name.
func sdjAttrIndex(attrs []emulateAttr) map[string]string {
	return sbAttrIndex(attrs)
}

// sdjStyleOrAttr reads a property from the style attribute first,
// then the attribute of the same name.
func sdjStyleOrAttr(index map[string]string, name string) string {
	return sbStyleOrAttr(index, name)
}

func sdjFirstField(raw string) string {
	return sbFirstField(raw)
}

// sdjDashArray parses a written stroke-dasharray into effective user
// lengths (written value times the stroke width, matching the canvas
// rasterizer dash scaling), or nil for none, a bad value, a negative
// entry or a zero total.
func sdjDashArray(raw string, width float64) []float64 {
	return sbDashArray(raw, width)
}

func sdjNum(index map[string]string, name string) float64 {
	raw, present := index[name]
	if !present {
		return 0
	}

	num, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(raw), "px"), 64)
	if err != nil || math.IsNaN(num) || math.IsInf(num, 0) {
		return 0
	}

	return num
}

// sdjEmitTag writes one self-closed tag copied from attrs, dropping
// the named attributes (and the named style properties), then the
// set pairs in order.
func sdjEmitTag(name string, attrs []emulateAttr, dropAttrs, dropStyle []string, set [][2]string) string {
	return sbEmitTag(name, attrs, dropAttrs, dropStyle, set)
}
