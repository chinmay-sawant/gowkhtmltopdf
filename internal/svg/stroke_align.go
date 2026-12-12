package svg

import (
	"bytes"
	"math"
	"strconv"
	"strings"

	"github.com/tdewolff/canvas"
)

// Raster emulation for stroke-align and stroke-alignment (phase 101.2.2
// and 101.2.3). The canvas parser reads neither property, so a closed
// shape asking for inner or outer alignment is rewritten before parsing
// into the original shape (fill kept, stroke dropped) plus one path
// piece holding the stroke region as a fill: the shape stroked at double
// width, cut to the inside of the shape area for inner or to the outside
// for outer. That is the upstream blinkless consumer in
// internal/svg/paint_ext_emulate.go (paintExtRead lines 114-135) and
// paint_ext_emit.go (strokeRegion and strokePieces), ported here for the
// alignment pair only. The dash fitting cousins in the same upstream
// files belong to other phases and are not read here, except that a
// dashed stroke is cut into dash pieces first so alignment keeps the
// dash phase (upstream paintExtCenterline).
//
// Accepted values, mirroring upstream normalizeSvgPaintDeclared in
// internal/layout/declared_svgpaint.go lines 157-160: stroke-align takes
// center, inset or outset; stroke-alignment takes center, inner or
// outer. The two spellings are aliases of one concept: inset maps to
// inner and outset maps to outer, an explicit center in stroke-align
// wins over stroke-alignment, and any other stroke-align value falls
// back to stroke-alignment. Default (center, absent or invalid with no
// valid partner) leaves the tag untouched, the centered stroke.
//
// Limits, each leaving the shape untouched and centered, following the
// upstream limits in paint_ext_emulate.go and paint_ext_emit.go:
//   - every subpath must be closed; an open line, polyline or path has
//     no inside and keeps the centered stroke
//   - a dashed stroke needs a butt line cap, else the double width
//     stroke would grow the dash ends
//   - a clip-path or paint-order on the tag keeps the original tag
//   - url(...) and context paint strokes keep the centered stroke
//     (upstream remaps gradient bounds onto the region; this port
//     paints solid paints only)
//   - only self-closing leaf shapes rewrite; a transform attribute is
//     kept on both emitted tags and reapplies there
// Properties set on a parent group are not read at this stage; the
// layout serializer inherits CSS values onto the shape first.

const (
	strokeAlignDouble       = 2.0
	strokeAlignEpsilon      = 1e-6
	strokeAlignMaxDashes    = 20000
	strokeAlignDefaultMiter = 4.0
	strokeAlignInner        = "inner"
	strokeAlignOuter        = "outer"
	saLineTag               = "line"
	saPolylineTag           = "polyline"
)

// emulateStrokeAlign rewrites closed shapes that ask for an inner or
// outer stroke. Inputs without the stroke-align needle return unchanged.
func emulateStrokeAlign(data []byte) []byte {
	if !bytesContainsFold(data, []byte("stroke-align")) {
		return data
	}

	var out bytes.Buffer

	flush, pos, tags := 0, 0, 0
	changed := false

	for pos < len(data) {
		tags++
		if tags > maxEmulateTags101 {
			break
		}

		var done bool

		flush, pos, changed, done = saEmulateStep(data, &out, flush, pos, changed)
		if done {
			break
		}
	}

	if !changed {
		return data
	}

	out.Write(data[flush:])

	return out.Bytes()
}

func saEmulateStep(data []byte, out *bytes.Buffer, flush, pos int, changed bool) (int, int, bool, bool) {
	const growSlack = 64

	rel := bytes.IndexByte(data[pos:], '<')
	if rel < 0 {
		return flush, pos, changed, true
	}

	start := pos + rel

	end, ok := emulateTagEnd101(data, start)
	if !ok {
		return flush, pos, changed, true
	}

	rawName, attrs, selfClose, isClose := emulateParseTag101(data, start, end)
	if isClose {
		return flush, end + 1, changed, false
	}

	replacement, rewritten := strokeAlignRewriteSafe(rawName, attrs, selfClose)
	if !rewritten {
		return flush, end + 1, changed, false
	}

	if !changed {
		out.Grow(len(data) + len(data)/4 + growSlack)
	}

	out.Write(data[flush:start])
	out.WriteString(replacement)

	changed = true

	return end + 1, end + 1, changed, false
}

// strokeAlignRewriteSafe turns a canvas panic into a skipped shape.
func strokeAlignRewriteSafe(rawName string, attrs []emulateAttr, selfClose bool) (string, bool) {
	var out string

	var rewrittenOK bool

	defer func() {
		if recover() != nil {
			out, rewrittenOK = "", false
		}
	}()

	out, rewrittenOK = strokeAlignRewrite(rawName, attrs, selfClose)

	return out, rewrittenOK
}

func strokeAlignRewrite(rawName string, attrs []emulateAttr, selfClose bool) (string, bool) {
	lower, align, stroke, okGuards := saRewriteGuards(rawName, attrs, selfClose)
	if !okGuards {
		return "", false
	}

	shape, area, okArea := saSettledArea(lower, attrs, stroke)
	if !okArea {
		return "", false
	}

	region, okRegion := saAlignedRegion(shape, area, stroke, align)
	if !okRegion {
		return "", false
	}

	return strokeAlignEmit(rawName, attrs, stroke, region)
}

func saIsLeafShape(lower string) bool {
	switch lower {
	case bcRectTag, bcCircleTag, bcEllipseTag, saLineTag, saPolylineTag, bcPolygonTag, bcPathTag:
		return true
	}

	return false
}

func saRewriteGuards(rawName string, attrs []emulateAttr, selfClose bool) (string, string, strokeAlignStroke, bool) {
	var stroke strokeAlignStroke

	if !selfClose {
		return "", "", stroke, false
	}

	lower := strings.ToLower(rawName)
	if !saIsLeafShape(lower) {
		return "", "", stroke, false
	}

	if strokeAlignRaw(attrs, "clip-path") != "" || strokeAlignRaw(attrs, "paint-order") != "" {
		return "", "", stroke, false
	}

	align := strokeAlignReadAlign(attrs)
	if align == "" {
		return "", "", stroke, false
	}

	stroke = strokeAlignReadStroke(attrs)
	if !stroke.visible() {
		return "", "", stroke, false
	}

	paintLower := strings.ToLower(stroke.paint)
	if strings.HasPrefix(paintLower, "url(") || strings.HasPrefix(paintLower, "context-") {
		return "", "", stroke, false
	}

	return lower, align, stroke, true
}

func saSettledArea(lower string, attrs []emulateAttr, stroke strokeAlignStroke) (*canvas.Path, *canvas.Path, bool) {
	shape := strokeAlignShape(lower, attrs)
	if shape == nil || shape.Empty() || !strokeAlignAllClosed(shape) {
		return nil, nil, false
	}

	if len(stroke.dashes) > 0 && !stroke.butt {
		return nil, nil, false
	}

	rule := canvas.NonZero
	if strings.EqualFold(strings.TrimSpace(strokeAlignRaw(attrs, "fill-rule")), "evenodd") {
		rule = canvas.EvenOdd
	}

	area := strokeAlignSafe(func() *canvas.Path { return shape.Settle(rule) })
	if area == nil || area.Empty() {
		return nil, nil, false
	}

	return shape, area, true
}

func saAlignedRegion(shape, area *canvas.Path, stroke strokeAlignStroke, align string) (*canvas.Path, bool) {
	centerline, ok := strokeAlignCenterline(shape, stroke)
	if !ok || centerline == nil {
		return nil, false
	}

	region := strokeAlignSafe(func() *canvas.Path {
		return centerline.Stroke(stroke.width*strokeAlignDouble, stroke.capper, stroke.joiner, canvas.Tolerance)
	})
	if region == nil {
		return nil, false
	}

	switch align {
	case strokeAlignInner:
		region = strokeAlignSafe(func() *canvas.Path { return region.And(area) })
	case strokeAlignOuter:
		region = strokeAlignSafe(func() *canvas.Path { return region.Not(area) })
	}

	if region == nil {
		return nil, false
	}

	return region, true
}

// strokeAlignEmit writes the base tag (fill and markers, no stroke)
// followed by the stroke region as a filled path.
func strokeAlignEmit(rawName string, attrs []emulateAttr,
	stroke strokeAlignStroke, region *canvas.Path,
) (string, bool) {
	fillPaint := strokeAlignPaintToken(strokeAlignRaw(attrs, "fill"))
	if fillPaint == "" {
		fillPaint = "black"
	}

	fillVisible := !strings.EqualFold(fillPaint, "none")

	hasMarkers := false

	for _, name := range []string{"marker-start", "marker-mid", "marker-end"} {
		if strokeAlignRaw(attrs, name) != "" {
			hasMarkers = true

			break
		}
	}

	var out strings.Builder

	if fillVisible || hasMarkers {
		set := [][2]string{}

		if !fillVisible {
			set = append(set, [2]string{"fill", "none"})
		}

		set = append(set, [2]string{"stroke", "none"})
		out.WriteString(strokeAlignTag(rawName, attrs, []string{"stroke-align", "stroke-alignment"}, set))
	}

	if !region.Empty() {
		set := [][2]string{{"d", region.ToSVG()}, {"fill", stroke.paint}, {"stroke", "none"}}

		if stroke.opaque != "" {
			set = append(set, [2]string{"fill-opacity", stroke.opaque})
		}

		out.WriteString(strokeAlignTag(bcPathTag, attrs, strokeAlignStrokeDrop(), set))
	}

	if out.Len() == 0 {
		return "", false
	}

	return out.String(), true
}

func strokeAlignStrokeDrop() []string {
	return []string{
		"id", "pathlength", "vector-effect", "paint-order", "fill-rule",
		"marker-start", "marker-mid", "marker-end",
		"d", "points", "x", "y", "width", "height", "rx", "ry", "cx", "cy", "r", "x1", "y1", "x2", "y2",
		"stroke-align", "stroke-alignment",
		"stroke", "stroke-width", "stroke-opacity", "stroke-dasharray", "stroke-dashoffset",
		"stroke-linecap", "stroke-linejoin", "stroke-miterlimit",
		"fill", "fill-opacity",
	}
}

// strokeAlignTag writes one self-closed tag without the dropped names
// (and without them inside a style attribute), then the set pairs.
func strokeAlignTag(name string, attrs []emulateAttr, drop []string, set [][2]string) string {
	dropAll := make([]string, 0, len(drop)+len(set))
	dropAll = append(dropAll, drop...)

	for _, pair := range set {
		dropAll = append(dropAll, pair[0])
	}

	var out strings.Builder

	out.WriteByte('<')
	out.WriteString(name)

	for _, attr := range attrs {
		low := strings.ToLower(attr.name)
		if strokeAlignContains(dropAll, low) {
			continue
		}

		value := attr.value

		if low == ftailStyleName {
			value = strokeAlignStripStyle(value, dropAll)
			if value == "" {
				continue
			}
		}

		out.WriteString(" " + attr.name + `="` + value + `"`)
	}

	for _, pair := range set {
		out.WriteString(" " + pair[0] + `="` + pair[1] + `"`)
	}

	out.WriteString("/>")

	return out.String()
}

func strokeAlignStripStyle(style string, drop []string) string {
	decls := strings.Split(style, ";")
	kept := make([]string, 0, len(decls))

	for _, decl := range decls {
		name, value, ok := strings.Cut(decl, ":")
		if !ok || strokeAlignContains(drop, strings.ToLower(strings.TrimSpace(name))) {
			continue
		}

		kept = append(kept, strings.TrimSpace(name)+":"+strings.TrimSpace(value))
	}

	return strings.Join(kept, ";")
}

func strokeAlignContains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}

	return false
}

// strokeAlignReadAlign resolves the two spellings onto inner or outer,
// or "" for center. An explicit valid center in stroke-align wins over
// stroke-alignment; an absent or invalid stroke-align falls back to it.
func strokeAlignReadAlign(attrs []emulateAttr) string {
	switch strokeAlignValidProp(attrs, "stroke-align", func(value string) bool {
		switch value {
		case ftPosCenter, "inset", "outset":
			return true
		}

		return false
	}) {
	case "inset":
		return strokeAlignInner
	case "outset":
		return strokeAlignOuter
	case ftPosCenter:
		return ""
	}

	alignment := strokeAlignValidProp(attrs, "stroke-alignment", func(value string) bool {
		switch value {
		case ftPosCenter, strokeAlignInner, strokeAlignOuter:
			return true
		}

		return false
	})
	if alignment == strokeAlignInner || alignment == strokeAlignOuter {
		return alignment
	}

	return ""
}

// strokeAlignValidProp reads a property from the style attribute first
// (last valid declaration wins, so a malformed repeat keeps the earlier
// valid value), then from the attribute of the same name. It returns
// the lowercased valid value, or "".
func strokeAlignValidProp(attrs []emulateAttr, name string, valid func(string) bool) string {
	if style, ok := emulateGetAttr101(attrs, ftailStyleName); ok {
		found := ""

		for _, decl := range strings.Split(style, ";") {
			key, value, cut := strings.Cut(decl, ":")
			if !cut || !strings.EqualFold(strings.TrimSpace(key), name) {
				continue
			}

			if candidate := strings.ToLower(strings.TrimSpace(value)); valid(candidate) {
				found = candidate
			}
		}

		if found != "" {
			return found
		}
	}

	if value, ok := emulateGetAttr101(attrs, name); ok {
		if candidate := strings.ToLower(strings.TrimSpace(value)); valid(candidate) {
			return candidate
		}
	}

	return ""
}

// strokeAlignRaw reads a property from the last style declaration, then
// from the attribute of the same name.
func strokeAlignRaw(attrs []emulateAttr, name string) string {
	if style, ok := emulateGetAttr101(attrs, ftailStyleName); ok {
		found := ""

		for _, decl := range strings.Split(style, ";") {
			key, value, cut := strings.Cut(decl, ":")
			if !cut || !strings.EqualFold(strings.TrimSpace(key), name) {
				continue
			}

			found = strings.TrimSpace(value)
		}

		if found != "" {
			return found
		}
	}

	value, _ := emulateGetAttr101(attrs, name)

	return strings.TrimSpace(value)
}

// strokeAlignPaintToken returns the first paint of a paint value. An
// rgb() or rgba() function keeps its closing paren.
func strokeAlignPaintToken(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}

	lower := strings.ToLower(text)

	for _, fn := range []string{"rgba(", "rgb(", "url("} {
		if strings.HasPrefix(lower, fn) {
			if end := strings.Index(text, ")"); end >= 0 {
				return text[:end+1]
			}

			return text
		}
	}

	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}

	return fields[0]
}

// strokeAlignLength parses a CSS length in user units, as upstream
// paintExtLength does.
func strokeAlignLength(raw string) (float64, bool) {
	text := strings.ToLower(strings.TrimSpace(raw))
	factor := 1.0

	for _, unit := range []struct {
		suffix string
		factor float64
	}{
		{"px", 1}, {"pt", 96.0 / 72.0}, {"pc", 16}, {"mm", 96.0 / 25.4},
		{"cm", 96.0 / 2.54}, {"in", 96}, {"q", 96.0 / 101.6},
	} {
		if strings.HasSuffix(text, unit.suffix) {
			text = strings.TrimSuffix(text, unit.suffix)
			factor = unit.factor

			break
		}
	}

	num, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(num) || math.IsInf(num, 0) {
		return 0, false
	}

	return num * factor, true
}

// strokeAlignShape builds the shape as a canvas path in user units.
func strokeAlignShape(name string, attrs []emulateAttr) *canvas.Path {
	index := strokeAlignAttrMap(attrs)

	if name == saLineTag {
		return saLinePath(index)
	}

	if name == saPolylineTag {
		return strokeAlignPoints(index["points"], false)
	}

	if name == bcPolygonTag {
		return strokeAlignPoints(index["points"], true)
	}

	if name == bcPathTag {
		return saParsedPath(index)
	}

	if name == bcRectTag {
		return strokeAlignRectPath(index)
	}

	if name == bcCircleTag {
		return saCirclePath(index)
	}

	if name == bcEllipseTag {
		return saEllipsePath(index)
	}

	return nil
}

func saLinePath(index map[string]string) *canvas.Path {
	path := &canvas.Path{}
	path.MoveTo(strokeAlignNum(index, "x1"), strokeAlignNum(index, "y1"))
	path.LineTo(strokeAlignNum(index, "x2"), strokeAlignNum(index, "y2"))

	return path
}

func saParsedPath(index map[string]string) *canvas.Path {
	path, err := canvas.ParseSVGPath(index["d"])
	if err != nil || path == nil || path.Empty() {
		return nil
	}

	return path
}

func saCirclePath(index map[string]string) *canvas.Path {
	radius := strokeAlignNum(index, "r")
	if radius <= 0 {
		return nil
	}

	return canvas.Circle(radius).Translate(strokeAlignNum(index, "cx"), strokeAlignNum(index, "cy"))
}

func saEllipsePath(index map[string]string) *canvas.Path {
	radiusX, radiusY := strokeAlignNum(index, "rx"), strokeAlignNum(index, "ry")
	if radiusX <= 0 || radiusY <= 0 {
		return nil
	}

	return canvas.Ellipse(radiusX, radiusY).Translate(strokeAlignNum(index, "cx"), strokeAlignNum(index, "cy"))
}

func strokeAlignRectPath(index map[string]string) *canvas.Path {
	width, height := strokeAlignNum(index, "width"), strokeAlignNum(index, "height")
	if width <= 0 || height <= 0 {
		return nil
	}

	posX, posY := strokeAlignNum(index, "x"), strokeAlignNum(index, "y")
	radiusX, radiusY := strokeAlignNum(index, "rx"), strokeAlignNum(index, "ry")

	if radiusX <= 0 {
		radiusX = radiusY
	}

	if radiusX > 0 {
		radius := math.Min(radiusX, math.Min(width, height)/strokeAlignDouble)

		return canvas.RoundedRectangle(width, height, radius).Translate(posX, posY)
	}

	return canvas.Rectangle(width, height).Translate(posX, posY)
}

// strokeAlignPoints reads a points list strictly: a bad number gives nil.
func strokeAlignPoints(points string, closed bool) *canvas.Path {
	fields := saSplitPointFields(points)
	if len(fields) < 4 || len(fields)%2 != 0 {
		return nil
	}

	path := &canvas.Path{}

	for idx := 0; idx < len(fields); idx += ftPairLen {
		pointX, pointY, okPoint := saParsePoint(fields, idx)
		if !okPoint {
			return nil
		}

		if idx == 0 {
			path.MoveTo(pointX, pointY)
		} else {
			path.LineTo(pointX, pointY)
		}
	}

	if closed {
		path.Close()
	}

	return path
}

func saSplitPointFields(points string) []string {
	return strings.FieldsFunc(points, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n' || r == '\r'
	})
}

func saParsePoint(fields []string, idx int) (float64, float64, bool) {
	pointX, errX := strconv.ParseFloat(fields[idx], 64)
	pointY, errY := strconv.ParseFloat(fields[idx+1], 64)

	if errX != nil || errY != nil {
		return 0, 0, false
	}

	return pointX, pointY, true
}

func strokeAlignAllClosed(path *canvas.Path) bool {
	for _, sub := range path.Split() {
		if !sub.Closed() {
			return false
		}
	}

	return true
}

func strokeAlignAttrMap(attrs []emulateAttr) map[string]string {
	out := make(map[string]string, len(attrs))

	for _, attr := range attrs {
		out[strings.ToLower(attr.name)] = attr.value
	}

	return out
}

func strokeAlignNum(index map[string]string, key string) float64 {
	value := parseLen(index[key], 0)
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}

	return value
}

// strokeAlignSafe runs fn and turns a canvas panic into a failed call.
func strokeAlignSafe(pathFn func() *canvas.Path) *canvas.Path {
	var out *canvas.Path

	defer func() {
		if recover() != nil {
			out = nil
		}
	}()

	out = pathFn()

	return out
}

// strokeAlignStroke is the stroke of one shape, as upstream
// paintExtReadStroke reads it.
type strokeAlignStroke struct {
	paint  string
	width  float64
	opaque string
	capper canvas.Capper
	joiner canvas.Joiner
	butt   bool
	dashes []float64
	offset float64
}

func (spec strokeAlignStroke) visible() bool {
	return spec.paint != "" && !strings.EqualFold(spec.paint, "none") && spec.width > 0
}

func strokeAlignReadStroke(attrs []emulateAttr) strokeAlignStroke {
	spec := strokeAlignStroke{
		paint:  "",
		width:  1,
		opaque: "",
		capper: canvas.ButtCap,
		joiner: nil,
		butt:   true,
		dashes: nil,
		offset: 0,
	}
	spec.paint = strokeAlignPaintToken(strokeAlignRaw(attrs, "stroke"))

	if raw := strokeAlignRaw(attrs, "stroke-width"); raw != "" {
		if width, ok := strokeAlignLength(raw); ok {
			spec.width = width
		}
	}

	spec.opaque = strokeAlignRaw(attrs, "stroke-opacity")

	saApplyCapper(attrs, &spec)

	saApplyJoiner(attrs, &spec)

	spec.dashes = strokeAlignDashArray(strokeAlignRaw(attrs, "stroke-dasharray"))

	if raw := strokeAlignRaw(attrs, "stroke-dashoffset"); raw != "" {
		spec.offset, _ = strokeAlignLength(raw)
	}

	return spec
}

func saApplyCapper(attrs []emulateAttr, spec *strokeAlignStroke) {
	switch strings.ToLower(strokeAlignRaw(attrs, "stroke-linecap")) {
	case "round":
		spec.capper, spec.butt = canvas.RoundCap, false
	case "square":
		spec.capper, spec.butt = canvas.SquareCap, false
	}
}

func saReadMiterLimit(attrs []emulateAttr) float64 {
	limit := strokeAlignDefaultMiter

	if raw := strokeAlignRaw(attrs, "stroke-miterlimit"); raw != "" {
		if num, err := strconv.ParseFloat(raw, 64); err == nil && num >= 1 {
			limit = num
		}
	}

	return limit
}

func saApplyJoiner(attrs []emulateAttr, spec *strokeAlignStroke) {
	limit := saReadMiterLimit(attrs)

	switch strings.ToLower(strokeAlignRaw(attrs, "stroke-linejoin")) {
	case "round":
		spec.joiner = canvas.RoundJoin
	case "bevel":
		spec.joiner = canvas.BevelJoin
	case "arcs":
		spec.joiner = canvas.ArcsJoin
	case "miter-clip":
		spec.joiner = canvas.MiterJoiner{GapJoiner: nil, Limit: limit}
	default:
		spec.joiner = canvas.MiterJoiner{GapJoiner: canvas.BevelJoin, Limit: limit}
	}
}

func saDashFields(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t'
	})
}

// strokeAlignDashArray parses stroke-dasharray into an even-length
// list, or nil for none, a bad value, a negative entry or a zero total.
func strokeAlignDashArray(raw string) []float64 {
	if raw == "" || strings.EqualFold(raw, "none") {
		return nil
	}

	fields := saDashFields(raw)
	if len(fields) == 0 {
		return nil
	}

	list := make([]float64, 0, len(fields)*ftPairLen)
	total := 0.0

	for _, field := range fields {
		num, ok := strokeAlignLength(field)
		if !ok || num < 0 {
			return nil
		}

		list = append(list, num)
		total += num
	}

	if total <= 0 {
		return nil
	}

	if len(list)%2 == 1 {
		list = append(list, list...)
	}

	return list
}

// strokeAlignCenterline returns the shape itself, or its dash pieces
// cut out as geometry so a double width stroke keeps the dash phase.
func strokeAlignCenterline(shape *canvas.Path, stroke strokeAlignStroke) (*canvas.Path, bool) {
	if len(stroke.dashes) == 0 {
		return shape, true
	}

	out := &canvas.Path{}

	for _, sub := range shape.Split() {
		length := strokeAlignSubLength(sub)
		if length <= strokeAlignEpsilon {
			continue
		}

		spans := strokeAlignIntervals(length, stroke.dashes, stroke.offset)
		if spans == nil {
			return nil, false
		}

		out = out.Append(strokeAlignDashPath(sub, spans, length))
	}

	return out, true
}

// strokeAlignSubLength sums the segment lengths of one subpath.
func strokeAlignSubLength(sub *canvas.Path) float64 {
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

// strokeAlignIntervals lists the dash spans along a subpath, following
// upstream paintExtIntervals. It shares the sbIntervals implementation:
// the dash caps and epsilon are the same values.
func strokeAlignIntervals(length float64, dashes []float64, offset float64) [][2]float64 {
	return sbIntervals(length, dashes, offset)
}

// strokeAlignDashPath cuts the dash spans out of one subpath. A closed
// subpath whose last and first spans touch the seam gets them joined,
// like the canvas dasher does. It shares the sbDashPath implementation.
func strokeAlignDashPath(sub *canvas.Path, spans [][2]float64, length float64) *canvas.Path {
	return sbDashPath(sub, spans, length)
}
