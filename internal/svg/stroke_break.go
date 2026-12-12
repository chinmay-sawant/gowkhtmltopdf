package svg

import (
	"bytes"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/tdewolff/canvas"
)

// stroke-break and stroke-dash-corner (phase 101.2.4 and 101.2.6), ported
// from Blinkless internal/svg/paint_ext_emulate.go (dash corner) and
// internal/svg/text_outline_break.go (stroke-break), plus the layout
// grammar in internal/layout/declared_svgpaint.go.
//
// stroke-dash-corner is a length: a dash that ends within reach of a bare
// corner (a join where no dash passes through) is stretched over the
// corner by half the stroke width. The stroke-dashcorner spelling
// (phase 101.2.10) is an alias read in the same handler: upstream
// paintExtRead reads stroke-dash-corner first, then stroke-dashcorner
// (paint_ext_emulate.go reader.get), and the layout serializer writes
// one stroke-dash-corner attribute from firstNonEmpty(dash-corner,
// dashcorner). The reader below follows that order.
//
// The dash intervals are computed in effective user units: the canvas
// rasterizer scales stroke-dasharray and stroke-dashoffset by the stroke
// width at draw time (canvas.ScaleDash in the rasterizer), so the written
// dash list is multiplied by the written stroke width before cutting.
// That keeps every non-corner dash in phase with the control render,
// which is what makes a one-declaration control meaningful. Upstream
// cuts at the written lengths, which only agrees with its own native
// dashes when the stroke width is 1.
//
// Limits, each leaving the shape untouched: only plain rect (no rx or
// ry), polyline, polygon and path shapes with plain-number geometry;
// self-closing tags only; a clip-path, a paint-order or any marker on
// the tag keeps the authored tag (layout already splits several markers,
// but a single marker plus dash-corner stays native); properties set on
// a parent group are not read. Lengths are parsed with the upstream
// CSS-length table (paintExtLength), so plain-number values written by
// the layout serializer are exact; exotic unit widths on a standalone
// SVG keep the upstream approximation.
//
// stroke-break says how a gradient stroke paint spreads over the
// fragments of one broken element (bounding-box, slice, clone). A shape
// is one fragment, so every mode places the paint on the shape box
// itself and nothing changes on screen: upstream writes the attribute
// for <text> elements only and keeps it off shapes (svg_paint_ext.go in
// blinkless internal/layout). This package has no text outline path, so
// the multi-fragment text placement stays open, exactly as fill-break
// is recorded in phase 101.3.4. StrokeBreakPlacement carries the same
// fragment math as FillBreakPlacement for that future consumer; it is
// not wired to a raster rewrite today because there is no fragment
// geometry to place.

const (
	sbCornerAngle = 0.17 // radians, about 10 degrees: upstream paintExtCornerAngle
	sbEpsilon     = 1e-6
	sbMaxDashes   = 20000
	sbNone        = "none"
)

// StrokeBreakValue normalizes one stroke-break value. bounding-box is
// the default and also the result for anything unrecognized, matching
// upstream textBreakValue and the layout grammar (bounding-box, slice
// or clone are the only accepted declarations).
func StrokeBreakValue(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "slice", "clone":
		return strings.ToLower(strings.TrimSpace(raw))
	}

	return "bounding-box"
}

// StrokeBreakPlacement returns the gradient box for fragment index
// under a stroke-break mode. It is the stroke twin of
// FillBreakPlacement: bounding-box gives every fragment the union box,
// clone gives the fragment its own box, and slice lays the fragments
// end to end in one strip. A single shape is one fragment, so all
// three modes return its own box there.
func StrokeBreakPlacement(mode string, fragments []TileRect, index int) (TileRect, bool) {
	return FillBreakPlacement(StrokeBreakValue(mode), fragments, index)
}

// EmulateSVGStrokeDashCorner rewrites dashed shapes that carry a
// stroke-dash-corner length into a fill copy plus a stroke copy whose
// dashes are cut as real geometry. It returns data unchanged when no
// shape needs a corner stretched. Call it before parsing, together
// with the other emulations.
func EmulateSVGStrokeDashCorner(data []byte) []byte {
	if !bytesContainsFold(data, []byte("stroke-dash-corner")) && !bytesContainsFold(data, []byte("stroke-dashcorner")) {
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

		replacement, rewritten := sbRewriteTagSafe(rawName, attrs)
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

func sbRewriteTagSafe(rawName string, attrs []emulateAttr) (out string, ok bool) {
	defer func() {
		if recover() != nil {
			out, ok = "", false
		}
	}()

	return sbRewriteTag(rawName, attrs)
}

func sbRewriteTag(rawName string, attrs []emulateAttr) (string, bool) {
	lower := strings.ToLower(rawName)

	switch lower {
	case "rect", "polyline", "polygon", "path":
	default:
		return "", false
	}

	index := sbAttrIndex(attrs)

	if sbStyleOrAttr(index, "clip-path") != "" || sbStyleOrAttr(index, "paint-order") != "" {
		return "", false
	}

	for _, marker := range []string{"marker-start", "marker-mid", "marker-end"} {
		if sbStyleOrAttr(index, marker) != "" {
			return "", false
		}
	}

	cornerRaw := sbStyleOrAttr(index, "stroke-dash-corner")
	if cornerRaw == "" {
		cornerRaw = sbStyleOrAttr(index, "stroke-dashcorner")
	}
	if cornerRaw == "" || strings.EqualFold(strings.TrimSpace(cornerRaw), sbNone) {
		return "", false
	}

	reach, ok := sbLength(cornerRaw)
	if !ok || reach <= 0 {
		return "", false
	}

	strokePaint := sbFirstField(sbStyleOrAttr(index, "stroke"))
	if strokePaint == "" || strings.EqualFold(strokePaint, sbNone) {
		return "", false
	}

	width := 1.0

	if raw := sbStyleOrAttr(index, "stroke-width"); raw != "" {
		if parsed, parsedOK := sbLength(raw); parsedOK && parsed > 0 {
			width = parsed
		}
	}

	dashes := sbDashArray(sbStyleOrAttr(index, "stroke-dasharray"), width)
	if len(dashes) == 0 {
		return "", false
	}

	offset := 0.0

	if raw := sbStyleOrAttr(index, "stroke-dashoffset"); raw != "" {
		if parsed, parsedOK := sbLength(raw); parsedOK {
			offset = parsed * width
		}
	}

	shape, shapeOK := sbShape(lower, index)
	if !shapeOK || shape == nil || shape.Empty() {
		return "", false
	}

	cut, changed := sbCenterline(shape, dashes, offset, reach, width)
	if !changed || cut == nil || cut.Empty() {
		return "", false
	}

	base := sbEmitTag(rawName, attrs,
		[]string{"stroke-dash-corner", "stroke-dasharray", "stroke-dashoffset", "stroke"},
		[]string{"stroke-dash-corner", "stroke-dasharray", "stroke-dashoffset", "stroke"},
		[][2]string{{"stroke", sbNone}})

	strokeCopy := sbEmitTag("path", attrs,
		[]string{"stroke-dash-corner", "stroke-dasharray", "stroke-dashoffset", "id",
			"d", "points", "x", "y", "width", "height", "rx", "ry", "cx", "cy", "r",
			"x1", "y1", "x2", "y2", "fill", "fill-opacity"},
		[]string{"stroke-dash-corner", "stroke-dasharray", "stroke-dashoffset"},
		[][2]string{{"d", cut.ToSVG()}, {"fill", sbNone}, {"stroke-dasharray", sbNone}})

	return base + strokeCopy, true
}

// sbCenterline cuts the dash spans of shape, stretching the dash nearest
// each bare corner over it. changed is false when no span moves, which
// keeps the native dash rendering byte for byte.
func sbCenterline(shape *canvas.Path, dashes []float64, offset, reach, width float64) (*canvas.Path, bool) {
	out := &canvas.Path{}
	changed := false

	for _, sub := range shape.Split() {
		corners, length, wrap := sbCorners(sub)
		if length <= sbEpsilon {
			continue
		}

		spans := sbIntervals(length, dashes, offset)
		if spans == nil {
			return nil, false
		}

		extended := sbExtendCorners(spans, corners, length, wrap && sub.Closed(), reach, width/2)
		if !sbSpansEqual(spans, extended) {
			changed = true
		}

		out = out.Append(sbDashPath(sub, extended, length))
	}

	if !changed {
		return nil, false
	}

	return out, true
}

func sbSpansEqual(a, b [][2]float64) bool {
	if len(a) != len(b) {
		return false
	}

	for idx := range a {
		if math.Abs(a[idx][0]-b[idx][0]) > sbEpsilon || math.Abs(a[idx][1]-b[idx][1]) > sbEpsilon {
			return false
		}
	}

	return true
}

// sbIntervals lists the dash spans along a subpath of the given length.
// The dash list and offset are already in effective user units.
func sbIntervals(length float64, dashes []float64, offset float64) [][2]float64 {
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
		if steps > sbMaxDashes {
			return nil
		}

		end := pos + dashes[idx]

		if idx%2 == 0 {
			lo, hi := math.Max(pos, 0), math.Min(end, length)
			if hi-lo > sbEpsilon {
				spans = append(spans, [2]float64{lo, hi})
			}
		}

		pos = end
		idx = (idx + 1) % len(dashes)
	}

	return spans
}

// sbCorners returns the arc length of every corner of one subpath, the
// subpath length, and whether the wrap-around of a closed subpath is a
// corner.
func sbCorners(sub *canvas.Path) ([]float64, float64, bool) {
	var (
		corners         []float64
		total           float64
		prevDir, first  canvas.Point
		havePrev, wrapC bool
	)

	scan := sub.Scanner()

	for scan.Scan() {
		seg := sbSegment(scan)
		if seg == nil {
			continue
		}

		length := seg.Length()
		if length < sbEpsilon {
			continue
		}

		start, end := sbSegmentDirs(seg)

		if havePrev {
			if sbTurn(prevDir, start) > sbCornerAngle {
				corners = append(corners, total)
			}
		} else {
			first = start
		}

		prevDir, havePrev = end, true
		total += length
	}

	if sub.Closed() && havePrev {
		wrapC = sbTurn(prevDir, first) > sbCornerAngle
	}

	return corners, total, wrapC
}

func sbSegment(scan *canvas.PathScanner) *canvas.Path {
	switch scan.Cmd() {
	case canvas.MoveToCmd:
		return nil
	case canvas.CloseCmd:
		seg := &canvas.Path{}
		seg.MoveTo(scan.Start().X, scan.Start().Y)
		seg.LineTo(scan.End().X, scan.End().Y)

		return seg
	}

	return scan.Path()
}

func sbSegmentDirs(seg *canvas.Path) (canvas.Point, canvas.Point) {
	pts := seg.Flatten(canvas.Tolerance).Coords()
	if len(pts) < 2 {
		return canvas.Point{}, canvas.Point{}
	}

	var start, end canvas.Point

	for idx := 1; idx < len(pts); idx++ {
		if dir := pts[idx].Sub(pts[idx-1]); dir.Length() > sbEpsilon {
			start = dir.Norm(1)

			break
		}
	}

	for idx := len(pts) - 1; idx >= 1; idx-- {
		if dir := pts[idx].Sub(pts[idx-1]); dir.Length() > sbEpsilon {
			end = dir.Norm(1)

			break
		}
	}

	return start, end
}

func sbTurn(a, b canvas.Point) float64 {
	dot := a.X*b.X + a.Y*b.Y
	if dot > 1 {
		dot = 1
	} else if dot < -1 {
		dot = -1
	}

	return math.Acos(dot)
}

// sbExtendCorners stretches the dash nearest to each bare corner over
// it, upstream paintExtExtendCorners with the pad set by the caller.
func sbExtendCorners(spans [][2]float64, corners []float64, length float64, wrap bool, reach, pad float64) [][2]float64 {
	if len(spans) == 0 {
		return spans
	}

	out := make([][2]float64, len(spans))
	copy(out, spans)
	spans = out

	for _, corner := range corners {
		spans = sbCoverCorner(spans, corner, reach, pad, length)
	}

	if wrap {
		if spans[0][0] <= reach+sbEpsilon {
			spans[0][0] = 0
		}

		if last := len(spans) - 1; length-spans[last][1] <= reach+sbEpsilon {
			spans[last][1] = length
		}
	}

	return sbMergeSpans(spans)
}

func sbCoverCorner(spans [][2]float64, corner, reach, pad, length float64) [][2]float64 {
	bestIdx, bestGap, bestPrev := -1, math.MaxFloat64, false

	for idx, span := range spans {
		if span[0] < corner-sbEpsilon && corner+sbEpsilon < span[1] {
			return spans
		}

		if gap := corner - span[1]; gap >= -sbEpsilon && gap < bestGap {
			bestIdx, bestGap, bestPrev = idx, gap, true
		}

		if gap := span[0] - corner; gap >= -sbEpsilon && gap < bestGap {
			bestIdx, bestGap, bestPrev = idx, gap, false
		}
	}

	if bestIdx < 0 || bestGap > reach {
		return spans
	}

	if bestPrev {
		spans[bestIdx][1] = math.Min(corner+pad, length)
	} else {
		spans[bestIdx][0] = math.Max(corner-pad, 0)
	}

	return spans
}

func sbMergeSpans(spans [][2]float64) [][2]float64 {
	sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })

	out := spans[:0:0]

	for _, span := range spans {
		if n := len(out); n > 0 && span[0] <= out[n-1][1]+sbEpsilon {
			out[n-1][1] = math.Max(out[n-1][1], span[1])

			continue
		}

		out = append(out, span)
	}

	return out
}

// sbDashPath cuts the dash spans out of one subpath. A closed subpath
// whose last and first spans touch the seam gets them joined.
func sbDashPath(sub *canvas.Path, spans [][2]float64, length float64) *canvas.Path {
	if len(spans) == 0 {
		return &canvas.Path{}
	}

	if len(spans) == 1 && spans[0][0] <= sbEpsilon && spans[0][1] >= length-sbEpsilon {
		return sub
	}

	var cuts []float64

	for _, span := range spans {
		if span[0] > sbEpsilon {
			cuts = append(cuts, span[0])
		}

		if span[1] < length-sbEpsilon {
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

// sbShape builds the shape as a canvas path in user units, or false.
func sbShape(name string, index map[string]string) (*canvas.Path, bool) {
	switch name {
	case "rect":
		if sbNum(index, "rx") != 0 || sbNum(index, "ry") != 0 {
			return nil, false
		}

		x, y := sbNum(index, "x"), sbNum(index, "y")
		w, h := sbNum(index, "width"), sbNum(index, "height")
		if w <= 0 || h <= 0 {
			return nil, false
		}

		path := &canvas.Path{}
		path.MoveTo(x, y)
		path.LineTo(x+w, y)
		path.LineTo(x+w, y+h)
		path.LineTo(x, y+h)
		path.Close()

		return path, true
	case "polyline":
		path, ok := sbPoints(index["points"], false)

		return path, ok
	case "polygon":
		path, ok := sbPoints(index["points"], true)

		return path, ok
	case "path":
		d := strings.TrimSpace(index["d"])
		if d == "" {
			return nil, false
		}

		path, err := canvas.ParseSVGPath(d)
		if err != nil || path == nil || path.Empty() {
			return nil, false
		}

		return path, true
	}

	return nil, false
}

func sbPoints(points string, closed bool) (*canvas.Path, bool) {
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

// sbAttrIndex indexes parsed attributes by lowercase name.
func sbAttrIndex(attrs []emulateAttr) map[string]string {
	index := make(map[string]string, len(attrs))

	for _, attr := range attrs {
		index[strings.ToLower(attr.name)] = attr.value
	}

	return index
}

// sbStyleOrAttr reads a property from the style attribute first, then
// the attribute of the same name, upstream paintExtReader.get for one
// name.
func sbStyleOrAttr(index map[string]string, name string) string {
	if style, ok := index["style"]; ok && style != "" {
		if value := strings.TrimSpace(emulateStyleProp101(style, name)); value != "" {
			return value
		}
	}

	return strings.TrimSpace(index[name])
}

func sbFirstField(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}

	return fields[0]
}

// sbLength parses a CSS length in user units. Unitless numbers and px
// are the same here, upstream paintExtLength. A percentage fails.
func sbLength(raw string) (float64, bool) {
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

// sbDashArray parses a written stroke-dasharray into effective user
// lengths (written value times the stroke width, matching the canvas
// rasterizer dash scaling), or nil for none, a bad value, a negative
// entry or a zero total.
func sbDashArray(raw string, width float64) []float64 {
	if raw == "" || strings.EqualFold(strings.TrimSpace(raw), sbNone) {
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
		num, ok := sbLength(field)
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

func sbNum(index map[string]string, name string) float64 {
	value, _ := sbNumOK(index, name)

	return value
}

func sbNumOK(index map[string]string, name string) (float64, bool) {
	raw, present := index[name]
	if !present {
		return 0, false
	}

	num, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(raw), "px"), 64)

	return num, err == nil
}

// sbStripStyle removes the named properties from one style attribute.
func sbStripStyle(styleAttr string, drop []string) string {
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

// sbEmitTag writes one self-closed tag copied from attrs, dropping the
// named attributes (and the named style properties), then the set
// pairs in order.
func sbEmitTag(name string, attrs []emulateAttr, dropAttrs, dropStyle []string, set [][2]string) string {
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
			value = sbStripStyle(value, dropStyle)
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
