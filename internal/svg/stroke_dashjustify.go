package svg

import (
	"bytes"
	"math"
	"sort"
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

	var out bytes.Buffer

	flush, pos, tags := 0, 0, 0
	changed := false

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

		if isClose || !selfClose || rawName == "" {
			pos = end + 1

			continue
		}

		replacement, rewritten := sdjRewriteTagSafe(rawName, attrs)
		if !rewritten {
			pos = end + 1

			continue
		}

		if !changed {
			out.Grow(len(data) + len(data)/4 + 64)
		}

		out.Write(data[flush:start])
		out.WriteString(replacement)
		changed = true
		flush = end + 1
		pos = flush
	}

	if !changed {
		return data
	}

	out.Write(data[flush:])

	return out.Bytes()
}

func sdjRewriteTagSafe(rawName string, attrs []emulateAttr) (out string, ok bool) {
	defer func() {
		if recover() != nil {
			out, ok = "", false
		}
	}()

	return sdjRewriteTag(rawName, attrs)
}

func sdjRewriteTag(rawName string, attrs []emulateAttr) (string, bool) {
	lower := strings.ToLower(rawName)

	switch lower {
	case "rect", "circle", "ellipse", "line", "polyline", "polygon", "path":
	default:
		return "", false
	}

	index := sdjAttrIndex(attrs)

	if sdjStyleOrAttr(index, "clip-path") != "" || sdjStyleOrAttr(index, "paint-order") != "" {
		return "", false
	}

	for _, marker := range []string{"marker-start", "marker-mid", "marker-end"} {
		if sdjStyleOrAttr(index, marker) != "" {
			return "", false
		}
	}

	mode, target, justifyOK := sdjReadJustify(attrs)
	if !justifyOK {
		return "", false
	}

	strokePaint := sdjFirstField(sdjStyleOrAttr(index, "stroke"))
	if strokePaint == "" || strings.EqualFold(strokePaint, sdjNone) {
		return "", false
	}

	width := 1.0

	if raw := sdjStyleOrAttr(index, "stroke-width"); raw != "" {
		if parsed, parsedOK := sdjLength(raw); parsedOK && parsed > 0 {
			width = parsed
		}
	}

	dashes := sdjDashArray(sdjStyleOrAttr(index, "stroke-dasharray"), width)
	if len(dashes) == 0 {
		return "", false
	}

	offset := 0.0

	if raw := sdjStyleOrAttr(index, "stroke-dashoffset"); raw != "" {
		if parsed, parsedOK := sdjLength(raw); parsedOK {
			offset = parsed * width
		}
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

	strokeCopy := sdjEmitTag("path", attrs,
		[]string{"stroke-dash-justify", "stroke-dashadjust", "stroke-dasharray", "stroke-dashoffset", "id",
			"d", "points", "x", "y", "width", "height", "rx", "ry", "cx", "cy", "r",
			"x1", "y1", "x2", "y2", "fill", "fill-opacity"},
		dropJustify,
		[][2]string{{"d", cut.ToSVG()}, {"fill", sdjNone}, {"stroke-dasharray", sdjNone}})

	return base + strokeCopy, true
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

func sdjSpansEqual(a, b [][2]float64) bool {
	if len(a) != len(b) {
		return false
	}

	for idx := range a {
		if math.Abs(a[idx][0]-b[idx][0]) > sdjEpsilon || math.Abs(a[idx][1]-b[idx][1]) > sdjEpsilon {
			return false
		}
	}

	return true
}

// sdjReadJustify resolves the two spellings onto a fit mode and
// target. A valid stroke-dash-justify wins over stroke-dashadjust,
// none included. ok is false for absent, none, or invalid values.
func sdjReadJustify(attrs []emulateAttr) (mode, target string, ok bool) {
	raw := sdjValidProp(attrs, "stroke-dash-justify", sdjGrammarJustify)
	if raw == "" {
		raw = sdjValidProp(attrs, "stroke-dashadjust", sdjGrammarAdjust)
	}

	if raw == "" || raw == sdjNone {
		return "", "", false
	}

	for _, token := range strings.Fields(raw) {
		switch token {
		case "stretch", "compress":
			mode = token
		case "dashes", "gaps":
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
	if style, ok := emulateGetAttr101(attrs, "style"); ok {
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
		switch {
		case (token == "stretch" || token == "compress") && mode == "":
			mode = token
		case (token == "dashes" || token == "gaps") && target == "":
			target = token
		default:
			return "", false
		}
	}

	parts := make([]string, 0, 2)
	for _, part := range []string{mode, target} {
		if part != "" {
			parts = append(parts, part)
		}
	}

	return strings.Join(parts, " "), len(parts) > 0
}

// sdjGrammarAdjust accepts none, or stretch or compress with an
// optional dashes or gaps after the mode. Mirrors the upstream
// layout grammar svgDashAdjust.
func sdjGrammarAdjust(raw string) (string, bool) {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	switch {
	case len(fields) == 1 && (fields[0] == sdjNone || fields[0] == "stretch" || fields[0] == "compress"):
		return fields[0], true
	case len(fields) == 2 && (fields[0] == "stretch" || fields[0] == "compress") &&
		(fields[1] == "dashes" || fields[1] == "gaps"):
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
	if mode == "" || length <= 0 {
		return dashes
	}

	var dashSum, gapSum float64

	for idx, value := range dashes {
		if idx%2 == 0 {
			dashSum += value
		} else {
			gapSum += value
		}
	}

	period := dashSum + gapSum
	scaled, other := period, 0.0 // sum of what scales, sum of what stays
	dashScales := true

	switch target {
	case "dashes":
		scaled, other = dashSum, gapSum
	case "gaps":
		scaled, other, dashScales = gapSum, dashSum, false
	}

	if scaled <= 0 || period <= 0 {
		return dashes
	}

	span, tail := length, 0.0

	if !closed {
		span, tail = length-dashes[0], dashes[0]
	}

	if span <= 0 {
		return dashes
	}

	count := math.Floor(span / period)
	if mode == "compress" {
		count = math.Ceil(span / period)
	}

	if count < 1 {
		return dashes
	}

	// count * (other + s*scaled) + tail', with tail' = tail * s when
	// the first dash scales and tail otherwise, equals length.
	num := length - count*other
	den := count * scaled

	if tail > 0 {
		if dashScales {
			den += tail
		} else {
			num -= tail
		}
	}

	if den <= 0 || num <= 0 {
		return dashes
	}

	factor := num / den
	out := make([]float64, len(dashes))

	for idx, value := range dashes {
		isDash := idx%2 == 0
		if target == "" || (target == "dashes" && isDash) || (target == "gaps" && !isDash) {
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
// units.
func sdjIntervals(length float64, dashes []float64, offset float64) [][2]float64 {
	period := 0.0
	for _, value := range dashes {
		period += value
	}

	if period <= 0 || length <= 0 {
		return nil
	}

	off := math.Mod(offset, period)
	if off < 0 {
		off += period
	}

	idx := 0

	for off >= dashes[idx] && off > 0 {
		off -= dashes[idx]
		idx = (idx + 1) % len(dashes)
	}

	pos := -off

	var spans [][2]float64

	for steps := 0; pos < length; steps++ {
		if steps > sdjMaxDashes {
			return nil
		}

		end := pos + dashes[idx]

		if idx%2 == 0 {
			lo, hi := math.Max(pos, 0), math.Min(end, length)
			if hi-lo > sdjEpsilon {
				spans = append(spans, [2]float64{lo, hi})
			}
		}

		pos = end
		idx = (idx + 1) % len(dashes)
	}

	return spans
}

// sdjDashPath cuts the dash spans out of one subpath. A closed
// subpath whose last and first spans touch the seam gets them
// joined.
func sdjDashPath(sub *canvas.Path, spans [][2]float64, length float64) *canvas.Path {
	if len(spans) == 0 {
		return &canvas.Path{}
	}

	if len(spans) == 1 && spans[0][0] <= sdjEpsilon && spans[0][1] >= length-sdjEpsilon {
		return sub
	}

	var cuts []float64

	for _, span := range spans {
		if span[0] > sdjEpsilon {
			cuts = append(cuts, span[0])
		}

		if span[1] < length-sdjEpsilon {
			cuts = append(cuts, span[1])
		}
	}

	sort.Float64s(cuts)

	edges := append(append([]float64{0}, cuts...), length)
	pieces := sub.SplitAt(cuts...)
	isDash := make([]bool, len(pieces))

	for idx := range pieces {
		if idx+1 >= len(edges) {
			break
		}

		mid := (edges[idx] + edges[idx+1]) / 2
		for _, span := range spans {
			if span[0] <= mid && mid <= span[1] {
				isDash[idx] = true

				break
			}
		}
	}

	out := &canvas.Path{}
	last := len(pieces) - 1
	join := sub.Closed() && last > 0 && isDash[0] && isDash[last]

	for idx, piece := range pieces {
		if !isDash[idx] || (join && (idx == 0 || idx == last)) {
			continue
		}

		out = out.Append(piece)
	}

	if join {
		out = out.Append(pieces[last].Join(pieces[0]))
	}

	return out
}

// sdjShape builds the shape as a canvas path in user units, or nil.
func sdjShape(name string, index map[string]string) *canvas.Path {
	switch name {
	case "line":
		path := &canvas.Path{}
		path.MoveTo(sdjNum(index, "x1"), sdjNum(index, "y1"))
		path.LineTo(sdjNum(index, "x2"), sdjNum(index, "y2"))

		return path
	case "polyline":
		path, ok := sdjPoints(index["points"], false)

		if !ok {
			return nil
		}

		return path
	case "polygon":
		path, ok := sdjPoints(index["points"], true)

		if !ok {
			return nil
		}

		return path
	case "path":
		d := strings.TrimSpace(index["d"])
		if d == "" {
			return nil
		}

		path, err := canvas.ParseSVGPath(d)
		if err != nil || path == nil || path.Empty() {
			return nil
		}

		return path
	case "rect":
		return sdjRectPath(index)
	case "circle":
		radius := sdjNum(index, "r")
		if radius <= 0 {
			return nil
		}

		return canvas.Circle(radius).Translate(sdjNum(index, "cx"), sdjNum(index, "cy"))
	case "ellipse":
		rx, ry := sdjNum(index, "rx"), sdjNum(index, "ry")
		if rx <= 0 || ry <= 0 {
			return nil
		}

		return canvas.Ellipse(rx, ry).Translate(sdjNum(index, "cx"), sdjNum(index, "cy"))
	}

	return nil
}

func sdjRectPath(index map[string]string) *canvas.Path {
	width, height := sdjNum(index, "width"), sdjNum(index, "height")
	if width <= 0 || height <= 0 {
		return nil
	}

	x, y := sdjNum(index, "x"), sdjNum(index, "y")
	rx, ry := sdjNum(index, "rx"), sdjNum(index, "ry")

	if rx <= 0 {
		rx = ry
	}

	if rx > 0 {
		radius := math.Min(rx, math.Min(width, height)/2)

		return canvas.RoundedRectangle(width, height, radius).Translate(x, y)
	}

	return canvas.Rectangle(width, height).Translate(x, y)
}

func sdjPoints(points string, closed bool) (*canvas.Path, bool) {
	fields := strings.FieldsFunc(points, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n' || r == '\r'
	})
	if len(fields) < 4 || len(fields)%2 != 0 {
		return nil, false
	}

	path := &canvas.Path{}

	for idx := 0; idx < len(fields); idx += 2 {
		x, errX := strconv.ParseFloat(fields[idx], 64)
		y, errY := strconv.ParseFloat(fields[idx+1], 64)
		if errX != nil || errY != nil {
			return nil, false
		}

		if idx == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}

	if closed {
		path.Close()
	}

	return path, true
}

// sdjAttrIndex indexes parsed attributes by lowercase name.
func sdjAttrIndex(attrs []emulateAttr) map[string]string {
	index := make(map[string]string, len(attrs))

	for _, attr := range attrs {
		index[strings.ToLower(attr.name)] = attr.value
	}

	return index
}

// sdjStyleOrAttr reads a property from the style attribute first,
// then the attribute of the same name.
func sdjStyleOrAttr(index map[string]string, name string) string {
	if style, ok := index["style"]; ok && style != "" {
		if value := strings.TrimSpace(emulateStyleProp101(style, name)); value != "" {
			return value
		}
	}

	return strings.TrimSpace(index[name])
}

func sdjFirstField(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}

	return fields[0]
}

// sdjLength parses a CSS length in user units. Unitless numbers and
// px are the same here, upstream paintExtLength. A percentage fails
// here because the dasharray parser reports it as a bad value, as
// the stroke_break precedent does.
func sdjLength(raw string) (float64, bool) {
	text := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasSuffix(text, "%") {
		return 0, false
	}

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

// sdjDashArray parses a written stroke-dasharray into effective user
// lengths (written value times the stroke width, matching the canvas
// rasterizer dash scaling), or nil for none, a bad value, a negative
// entry or a zero total.
func sdjDashArray(raw string, width float64) []float64 {
	if raw == "" || strings.EqualFold(strings.TrimSpace(raw), sdjNone) {
		return nil
	}

	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n' || r == '\r'
	})
	if len(fields) == 0 {
		return nil
	}

	list := make([]float64, 0, len(fields)*2)
	total := 0.0

	for _, field := range fields {
		num, ok := sdjLength(field)
		if !ok || num < 0 {
			return nil
		}

		list = append(list, num*width)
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

// sdjStripStyle removes the named properties from one style
// attribute.
func sdjStripStyle(styleAttr string, drop []string) string {
	var kept []string

	for _, decl := range strings.Split(styleAttr, ";") {
		name, _, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}

		dropped := false

		for _, prop := range drop {
			if strings.EqualFold(strings.TrimSpace(name), prop) {
				dropped = true

				break
			}
		}

		if dropped {
			continue
		}

		if trimmed := strings.TrimSpace(decl); trimmed != "" {
			kept = append(kept, trimmed)
		}
	}

	return strings.Join(kept, ";")
}

// sdjEmitTag writes one self-closed tag copied from attrs, dropping
// the named attributes (and the named style properties), then the
// set pairs in order.
func sdjEmitTag(name string, attrs []emulateAttr, dropAttrs, dropStyle []string, set [][2]string) string {
	drop := func(list []string, candidate string) bool {
		for _, item := range list {
			if strings.EqualFold(item, candidate) {
				return true
			}
		}

		return false
	}

	// A set pair replaces any attribute of the same name.
	effectiveDrop := append([]string{}, dropAttrs...)

	for _, pair := range set {
		effectiveDrop = append(effectiveDrop, pair[0])
	}

	var out strings.Builder

	out.WriteByte('<')
	out.WriteString(name)

	for _, attr := range attrs {
		low := strings.ToLower(attr.name)
		if drop(effectiveDrop, low) {
			continue
		}

		value := attr.value

		if low == "style" {
			value = sdjStripStyle(value, dropStyle)
			if value == "" {
				continue
			}
		}

		out.WriteString(" " + attr.name + "=\"" + strings.ReplaceAll(value, "\"", "&quot;") + "\"")
	}

	for _, pair := range set {
		out.WriteString(" " + pair[0] + "=\"" + strings.ReplaceAll(pair[1], "\"", "&quot;") + "\"")
	}

	out.WriteString("/>")

	return out.String()
}
