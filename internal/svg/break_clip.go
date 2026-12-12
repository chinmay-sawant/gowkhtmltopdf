package svg

import (
	"bytes"
	"math"
	"strings"

	"github.com/tdewolff/canvas"
)

// clip-path url(#id) resolution (phase 101.4.2) and the stroke-break /
// fill-break record (101.2.4 / 101.3.4).
//
// Clip: the pinned canvas parser ignores <clipPath> entirely (no clip*
// handling in its svg.go), so a shape with clip-path="url(#id)" paints
// unclipped. This file follows upstream blinkless clip_emulate.go
// (emulateCollectClips :26, emulateClipPathRef :123, emulateClippedShape
// :143, called from present.go:70 and present.go:160): collect each
// <clipPath id="..."> into a settled *canvas.Path union of its child
// shapes, intersect the referencing leaf shape with it (Path.And), and
// emit a plain <path d="..."/> with clip-path removed. A missing id, an
// unparsable shape, or an empty clip leaves the authored tag untouched,
// exactly as upstream.
//
// Local additions past upstream, each bounded: a transform attribute on
// the <clipPath> element or on a clip child is honored (upstream reads
// neither, clip_emulate.go element :76 and shapeToPath :257), and
// clipPathUnits="objectBoundingBox" maps the unit square onto the
// referencing shape's bounds (upstream ignores clipPathUnits, so it
// clips in userSpaceOnUse always). Percent geometry stays unread, ids
// must have the exact url(#id) form, and only self-closing leaf shapes
// (path, rect, circle, ellipse, polygon) are rewritten. Referencing
// shapes keep their paint attributes, so the clipped outline also
// carries the stroke, upstream included.
//
// Breaks: stroke-break and fill-break place a gradient paint across the
// fragments of one broken <text> (upstream text_outline_break.go:
// readTextPaint :57, textBreakPaints :176). That needs glyph outline
// paths with per-fragment ink bounds; this package has no text outline
// path (canvas draws only direct <text> tokens, so tspan content paints
// nothing), so no break placement is wired here. The fragment math
// already exists as FillBreakPlacement (paint_tile.go) and
// StrokeBreakPlacement (stroke_break.go) for the future consumer. On
// shapes, which are single fragments, every break mode is a no-op and
// no rewrite is needed or made.

// bcClipDef is one collected <clipPath>: the settled union of its child
// shapes in clip content coordinates, plus how those coordinates map to
// the referencing shape's user space.
type bcClipDef struct {
	path         *canvas.Path
	objectBox    bool
	transform    canvas.Matrix
	hasTransform bool
}

const (
	bcPathTag        = "path"
	bcRectTag        = "rect"
	bcCircleTag      = "circle"
	bcEllipseTag     = "ellipse"
	bcPolygonTag     = "polygon"
	bcMatrixLen      = 6
	bcPairLen        = 2
	bcTripleLen      = 3
	bcDegreesDivisor = 180.0
)

// EmulateSVGClipPaths resolves clip-path url(#id) references against
// same-document <clipPath> definitions by geometric intersection, and
// returns data unchanged when nothing resolves. Call it before the
// other raster emulations, together with them: upstream gives the clip
// rewrite priority over the paint-ext rewrites on the same tag
// (present.go emulateShapeTag).
func EmulateSVGClipPaths(data []byte) []byte {
	if !bytesContainsFold(data, []byte("clippath")) {
		return data
	}

	clips := bcCollectClips(data)
	if len(clips) == 0 {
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

		flush, pos, changed, done = bcEmulateStep(data, &out, clips, flush, pos, changed)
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

func bcEmulateStep(data []byte, out *bytes.Buffer, clips map[string]*bcClipDef,
	flush, pos int, changed bool,
) (int, int, bool, bool) {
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
	if isClose || !selfClose || rawName == "" {
		return flush, end + 1, changed, false
	}

	replacement, rewritten := bcClippedShape(rawName, attrs, clips)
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

type bcClipScan struct {
	open         bool
	id           string
	objectBox    bool
	hasTrans     bool
	rule         canvas.FillRule
	combined     *canvas.Path
	defTransform canvas.Matrix
}

// bcCollectClips scans for <clipPath id="..."> elements and settles the
// union of each one's child shapes into a bcClipDef.
func bcCollectClips(data []byte) map[string]*bcClipDef {
	clips := map[string]*bcClipDef{}

	var scan bcClipScan

	pos, tags := 0, 0

	for pos < len(data) && tags < maxEmulateTags101 {
		tags++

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
		if isClose {
			bcFinishClipDef(&scan, rawName, clips)

			continue
		}

		lower := strings.ToLower(rawName)

		switch {
		case lower == "clippath" && !selfClose:
			scan = bcOpenClipScan(attrs)
		case scan.open && bcIsClipShape(lower):
			bcAddClipShape(&scan, lower, attrs)
		}
	}

	return clips
}

func bcFinishClipDef(scan *bcClipScan, rawName string, clips map[string]*bcClipDef) {
	if !scan.open || !strings.EqualFold(rawName, "clippath") {
		return
	}

	if scan.id != "" && scan.combined != nil && !scan.combined.Empty() {
		clips[scan.id] = &bcClipDef{
			path:         scan.combined,
			objectBox:    scan.objectBox,
			transform:    scan.defTransform,
			hasTransform: scan.hasTrans,
		}
	}

	*scan = bcClipScan{
		open:         false,
		id:           "",
		objectBox:    false,
		hasTrans:     false,
		rule:         canvas.NonZero,
		combined:     nil,
		defTransform: canvas.Matrix{},
	}
}

func bcOpenClipScan(attrs []emulateAttr) bcClipScan {
	index := sbAttrIndex(attrs)

	scan := bcClipScan{
		open:         true,
		id:           index["id"],
		objectBox:    strings.EqualFold(strings.TrimSpace(index["clippathunits"]), "objectBoundingBox"),
		hasTrans:     false,
		rule:         bcClipRuleOf(attrs, canvas.NonZero),
		combined:     nil,
		defTransform: canvas.Matrix{},
	}

	transform, okTrans := bcParseTransform(index["transform"])

	if okTrans {
		scan.defTransform, scan.hasTrans = transform, true
	}

	return scan
}

func bcAddClipShape(scan *bcClipScan, lower string, attrs []emulateAttr) {
	settled, okSettled := bcTransformedSettled(lower, attrs, scan.rule)
	if !okSettled {
		return
	}

	if scan.combined == nil {
		scan.combined = settled
	} else if merged := bcSafeOr(scan.combined, settled); merged != nil && !merged.Empty() {
		scan.combined = merged
	}
}

func bcTransformedSettled(lower string, attrs []emulateAttr, fallback canvas.FillRule) (*canvas.Path, bool) {
	index := sbAttrIndex(attrs)

	shape := bcShapeToPath(lower, index)
	if shape == nil || shape.Empty() {
		return nil, false
	}

	if matrix, okTrans := bcParseTransform(index["transform"]); okTrans {
		shape = bcSafeTransform(shape, matrix)
		if shape == nil || shape.Empty() {
			return nil, false
		}
	}

	settled := bcSafeSettle(shape, bcClipRuleOf(attrs, fallback))
	if settled == nil || settled.Empty() {
		return nil, false
	}

	return settled, true
}

// bcClipRuleOf reads clip-rule from the attribute first, then the style,
// upstream emulateClipRuleOf; anything else keeps the fallback.
func bcClipRuleOf(attrs []emulateAttr, fallback canvas.FillRule) canvas.FillRule {
	value, ok := emulateAttrOrStyle101(attrs, "clip-rule")
	if !ok {
		return fallback
	}

	switch {
	case strings.EqualFold(strings.TrimSpace(value), "evenodd"):
		return canvas.EvenOdd
	case strings.EqualFold(strings.TrimSpace(value), "nonzero"):
		return canvas.NonZero
	}

	return fallback
}

func bcIsClipShape(lower string) bool {
	switch lower {
	case bcPathTag, bcRectTag, bcCircleTag, bcEllipseTag, bcPolygonTag:
		return true
	}

	return false
}

// bcClipRefID reads the clip-path reference from the attribute first,
// then the style (upstream emulateClipPathRef), and returns the id of an
// exact url(#id) value.
func bcClipRefID(attrs []emulateAttr) (string, bool) {
	ref, ok := emulateAttrOrStyle101(attrs, "clip-path")
	if !ok {
		return "", false
	}

	trimmed := strings.TrimSpace(ref)
	lower := strings.ToLower(trimmed)

	if !strings.HasPrefix(lower, "url(#") || !strings.HasSuffix(lower, ")") {
		return "", false
	}

	id := strings.TrimSpace(trimmed[len("url(#") : len(trimmed)-1])
	if id == "" {
		return "", false
	}

	return id, true
}

// bcClippedShape intersects one leaf shape with its referenced clip and
// emits a settled <path d="..."/> with clip-path removed. rewritten is
// false (keep the authored tag) when the reference or the geometry does
// not resolve; a fully clipped shape rewrites to the empty string.
func bcClippedShape(rawName string, attrs []emulateAttr, clips map[string]*bcClipDef) (string, bool) {
	lower := strings.ToLower(rawName)
	if !bcIsClipShape(lower) {
		return "", false
	}

	clip, okClip := bcFindClip(attrs, clips)
	if !okClip {
		return "", false
	}

	settled, okSettled := bcSettledShape(lower, attrs)
	if !okSettled {
		return "", false
	}

	clipPath, okPath := bcMappedClipPath(clip, settled)
	if !okPath {
		return "", false
	}

	clipped := bcSafeAnd(settled, clipPath)
	if clipped == nil || clipped.Empty() {
		return "", true
	}

	svgD := clipped.ToSVG()
	if svgD == "" {
		return "", true
	}

	drop := []string{
		"clip-path", "d", "points", "x", "y", "width", "height",
		"rx", "ry", "cx", "cy", "r", "fill-rule",
	}

	return sbEmitTag(bcPathTag, attrs, drop, drop, [][2]string{{"d", svgD}}), true
}

func bcFindClip(attrs []emulateAttr, clips map[string]*bcClipDef) (*bcClipDef, bool) {
	id, ok := bcClipRefID(attrs)
	if !ok {
		return nil, false
	}

	clip, found := clips[id]
	if !found || clip == nil || clip.path == nil || clip.path.Empty() {
		return nil, false
	}

	return clip, true
}

func bcSettledShape(lower string, attrs []emulateAttr) (*canvas.Path, bool) {
	index := sbAttrIndex(attrs)

	shape := bcShapeToPath(lower, index)
	if shape == nil || shape.Empty() {
		return nil, false
	}

	rule := canvas.NonZero
	if emulateEvenOdd101(attrs) {
		rule = canvas.EvenOdd
	}

	settled := bcSafeSettle(shape, rule)
	if settled == nil || settled.Empty() {
		return nil, false
	}

	return settled, true
}

func bcMappedClipPath(clip *bcClipDef, settled *canvas.Path) (*canvas.Path, bool) {
	clipPath := clip.path

	if clip.objectBox {
		bounds := settled.FastBounds()
		if bounds.W() <= 0 || bounds.H() <= 0 {
			return nil, false
		}

		clipPath = bcSafeTransform(clipPath,
			canvas.Identity.Translate(bounds.X0, bounds.Y0).Scale(bounds.W(), bounds.H()))
	}

	if clip.hasTransform {
		clipPath = bcSafeTransform(clipPath, clip.transform)
	}

	if clipPath == nil || clipPath.Empty() {
		return nil, false
	}

	return clipPath, true
}

// bcShapeToPath builds one clip or referencing shape as a canvas path in
// user units, or nil. This mirrors upstream emulateShapeToPath, with the
// polygon child built by sbPoints.
func bcShapeToPath(name string, index map[string]string) *canvas.Path {
	if name == bcPathTag {
		path, err := canvas.ParseSVGPath(index["d"])
		if err != nil {
			return nil
		}

		return path
	}

	if name == bcPolygonTag {
		path, ok := sbPoints(index["points"], true)
		if !ok {
			return nil
		}

		return path
	}

	if name == bcRectTag {
		return bcRectPath(index)
	}

	if name == bcCircleTag {
		return bcCirclePath(index)
	}

	if name == bcEllipseTag {
		return bcEllipsePath(index)
	}

	return nil
}

func bcRectPath(index map[string]string) *canvas.Path {
	width, height := sbNum(index, "width"), sbNum(index, "height")
	if width <= 0 || height <= 0 {
		return nil
	}

	posX, posY := sbNum(index, "x"), sbNum(index, "y")
	radiusX, radiusY := sbNum(index, "rx"), sbNum(index, "ry")

	if radiusX <= 0 {
		radiusX = radiusY
	}

	if radiusX > 0 {
		radius := math.Min(radiusX, math.Min(width, height)/strokeAlignDouble)

		return canvas.RoundedRectangle(width, height, radius).Translate(posX, posY)
	}

	return canvas.Rectangle(width, height).Translate(posX, posY)
}

func bcCirclePath(index map[string]string) *canvas.Path {
	radius := sbNum(index, "r")
	if radius <= 0 {
		return nil
	}

	return canvas.Circle(radius).Translate(sbNum(index, "cx"), sbNum(index, "cy"))
}

func bcEllipsePath(index map[string]string) *canvas.Path {
	radiusX, radiusY := sbNum(index, "rx"), sbNum(index, "ry")
	if radiusX <= 0 || radiusY <= 0 {
		return nil
	}

	return canvas.Ellipse(radiusX, radiusY).Translate(sbNum(index, "cx"), sbNum(index, "cy"))
}

// bcParseTransform parses an SVG transform list into a canvas.Matrix,
// composing in the same order the canvas parser composes a transform
// attribute, so a clipped shape lands where the unclipped one would
// have drawn. Any malformed function rejects the whole list.
func bcParseTransform(raw string) (canvas.Matrix, bool) {
	combined := canvas.Identity
	rest := raw
	found := false

	for {
		open := strings.IndexByte(rest, '(')
		if open < 0 {
			break
		}

		funcName := strings.ToLower(strings.TrimSpace(rest[:open]))
		// The function name follows the previous ')' or the start.
		if idx := strings.LastIndexAny(funcName, ") "); idx >= 0 {
			funcName = strings.TrimSpace(funcName[idx+1:])
		}

		closeIdx := strings.IndexByte(rest[open:], ')')
		if closeIdx < 0 {
			return canvas.Identity, false
		}

		nums := splitNums(rest[open+1 : open+closeIdx])

		next, ok := bcApplyTransformFn(combined, funcName, nums)
		if !ok {
			return canvas.Identity, false
		}

		combined, found, rest = next, true, rest[open+closeIdx+1:]
	}

	return combined, found
}

func bcApplyTransformFn(matrix canvas.Matrix, funcName string, values []float64) (canvas.Matrix, bool) {
	switch funcName {
	case "matrix":
		return bcTransformMatrix(matrix, values)
	case "translate":
		return bcTransformTranslate(matrix, values)
	case "scale":
		return bcTransformScale(matrix, values)
	case "rotate":
		return bcTransformRotate(matrix, values)
	case "skewx":
		if len(values) == 1 {
			return matrix.Shear(math.Tan(values[0]*math.Pi/bcDegreesDivisor), 0), true
		}
	case "skewy":
		if len(values) == 1 {
			return matrix.Shear(0, math.Tan(values[0]*math.Pi/bcDegreesDivisor)), true
		}
	}

	return matrix, false
}

func bcTransformMatrix(matrix canvas.Matrix, values []float64) (canvas.Matrix, bool) {
	if len(values) != bcMatrixLen {
		return matrix, false
	}

	return matrix.Mul(canvas.Matrix{{values[0], values[2], values[4]}, {values[1], values[3], values[5]}}), true
}

func bcTransformTranslate(matrix canvas.Matrix, values []float64) (canvas.Matrix, bool) {
	if len(values) == 1 {
		return matrix.Translate(values[0], 0), true
	}

	if len(values) == bcPairLen {
		return matrix.Translate(values[0], values[1]), true
	}

	return matrix, false
}

func bcTransformScale(matrix canvas.Matrix, values []float64) (canvas.Matrix, bool) {
	if len(values) == 1 {
		return matrix.Scale(values[0], values[0]), true
	}

	if len(values) == bcPairLen {
		return matrix.Scale(values[0], values[1]), true
	}

	return matrix, false
}

func bcTransformRotate(matrix canvas.Matrix, values []float64) (canvas.Matrix, bool) {
	if len(values) == 1 {
		return matrix.Rotate(values[0]), true
	}

	if len(values) == bcTripleLen {
		return matrix.RotateAbout(values[0], values[1], values[2]), true
	}

	return matrix, false
}

// bcSafeSettle, bcSafeOr, bcSafeAnd, and bcSafeTransform recover from
// canvas path-intersection panics the way upstream emulateSafe*
// helpers do, reporting nil instead.
func bcSafeSettle(path *canvas.Path, rule canvas.FillRule) *canvas.Path {
	var out *canvas.Path

	defer func() {
		if recover() != nil {
			out = nil
		}
	}()

	out = path.Settle(rule)

	return out
}

func bcSafeOr(first, second *canvas.Path) *canvas.Path {
	var out *canvas.Path

	defer func() {
		if recover() != nil {
			out = nil
		}
	}()

	out = first.Or(second)

	return out
}

func bcSafeAnd(first, second *canvas.Path) *canvas.Path {
	var out *canvas.Path

	defer func() {
		if recover() != nil {
			out = nil
		}
	}()

	out = first.And(second)

	return out
}

func bcSafeTransform(path *canvas.Path, matrix canvas.Matrix) *canvas.Path {
	var out *canvas.Path

	defer func() {
		if recover() != nil {
			out = nil
		}
	}()

	out = path.Transform(matrix)

	return out
}
