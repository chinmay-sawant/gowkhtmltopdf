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

		replacement, rewritten := bcClippedShape(rawName, attrs, clips)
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
			if scan.open && strings.EqualFold(rawName, "clippath") {
				if scan.id != "" && scan.combined != nil && !scan.combined.Empty() {
					clips[scan.id] = &bcClipDef{
						path:         scan.combined,
						objectBox:    scan.objectBox,
						transform:    scan.defTransform,
						hasTransform: scan.hasTrans,
					}
				}

				scan = bcClipScan{}
			}

			continue
		}

		lower := strings.ToLower(rawName)

		switch {
		case lower == "clippath" && !selfClose:
			index := sbAttrIndex(attrs)
			scan = bcClipScan{open: true, id: index["id"], rule: canvas.NonZero}
			scan.rule = bcClipRuleOf(attrs, canvas.NonZero)
			scan.objectBox = strings.EqualFold(
				strings.TrimSpace(index["clippathunits"]), "objectBoundingBox")
			if m, ok := bcParseTransform(index["transform"]); ok {
				scan.defTransform, scan.hasTrans = m, true
			}
		case scan.open && bcIsClipShape(lower):
			index := sbAttrIndex(attrs)

			shape := bcShapeToPath(lower, index)
			if shape == nil || shape.Empty() {
				continue
			}

			if m, ok := bcParseTransform(index["transform"]); ok {
				shape = bcSafeTransform(shape, m)
				if shape == nil || shape.Empty() {
					continue
				}
			}

			settled := bcSafeSettle(shape, bcClipRuleOf(attrs, scan.rule))
			if settled == nil || settled.Empty() {
				continue
			}

			if scan.combined == nil {
				scan.combined = settled
			} else if merged := bcSafeOr(scan.combined, settled); merged != nil && !merged.Empty() {
				scan.combined = merged
			}
		}
	}

	return clips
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
	case "path", "rect", "circle", "ellipse", "polygon":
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

	id, ok := bcClipRefID(attrs)
	if !ok {
		return "", false
	}

	clip, found := clips[id]
	if !found || clip == nil || clip.path == nil || clip.path.Empty() {
		return "", false
	}

	index := sbAttrIndex(attrs)

	shape := bcShapeToPath(lower, index)
	if shape == nil || shape.Empty() {
		return "", false
	}

	rule := canvas.NonZero
	if emulateEvenOdd101(attrs) {
		rule = canvas.EvenOdd
	}

	settled := bcSafeSettle(shape, rule)
	if settled == nil || settled.Empty() {
		return "", false
	}

	clipPath := clip.path

	if clip.objectBox {
		bounds := settled.FastBounds()
		if bounds.W() <= 0 || bounds.H() <= 0 {
			return "", false
		}

		clipPath = bcSafeTransform(clipPath,
			canvas.Identity.Translate(bounds.X0, bounds.Y0).Scale(bounds.W(), bounds.H()))
	}

	if clip.hasTransform {
		clipPath = bcSafeTransform(clipPath, clip.transform)
	}

	if clipPath == nil || clipPath.Empty() {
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

	return sbEmitTag("path", attrs, drop, drop, [][2]string{{"d", svgD}}), true
}

// bcShapeToPath builds one clip or referencing shape as a canvas path in
// user units, or nil. This mirrors upstream emulateShapeToPath, with the
// polygon child built by sbPoints.
func bcShapeToPath(name string, index map[string]string) *canvas.Path {
	switch name {
	case "path":
		path, err := canvas.ParseSVGPath(index["d"])
		if err != nil {
			return nil
		}

		return path
	case "polygon":
		path, ok := sbPoints(index["points"], true)
		if !ok {
			return nil
		}

		return path
	case "rect":
		w, h := sbNum(index, "width"), sbNum(index, "height")
		if w <= 0 || h <= 0 {
			return nil
		}

		x, y := sbNum(index, "x"), sbNum(index, "y")
		rx, ry := sbNum(index, "rx"), sbNum(index, "ry")

		if rx <= 0 {
			rx = ry
		}

		if rx > 0 {
			r := math.Min(rx, math.Min(w, h)/2)

			return canvas.RoundedRectangle(w, h, r).Translate(x, y)
		}

		return canvas.Rectangle(w, h).Translate(x, y)
	case "circle":
		r := sbNum(index, "r")
		if r <= 0 {
			return nil
		}

		return canvas.Circle(r).Translate(sbNum(index, "cx"), sbNum(index, "cy"))
	case "ellipse":
		rx, ry := sbNum(index, "rx"), sbNum(index, "ry")
		if rx <= 0 || ry <= 0 {
			return nil
		}

		return canvas.Ellipse(rx, ry).Translate(sbNum(index, "cx"), sbNum(index, "cy"))
	}

	return nil
}

// bcParseTransform parses an SVG transform list into a canvas.Matrix,
// composing in the same order the canvas parser composes a transform
// attribute, so a clipped shape lands where the unclipped one would
// have drawn. Any malformed function rejects the whole list.
func bcParseTransform(raw string) (canvas.Matrix, bool) {
	m := canvas.Identity
	rest := raw
	found := false

	for {
		open := strings.IndexByte(rest, '(')
		if open < 0 {
			break
		}

		fn := strings.ToLower(strings.TrimSpace(rest[:open]))
		// The function name follows the previous ')' or the start.
		if idx := strings.LastIndexAny(fn, ") "); idx >= 0 {
			fn = strings.TrimSpace(fn[idx+1:])
		}

		closeIdx := strings.IndexByte(rest[open:], ')')
		if closeIdx < 0 {
			return canvas.Identity, false
		}

		nums := splitNums(rest[open+1 : open+closeIdx])

		next, ok := bcApplyTransformFn(m, fn, nums)
		if !ok {
			return canvas.Identity, false
		}

		m, found, rest = next, true, rest[open+closeIdx+1:]
	}

	return m, found
}

func bcApplyTransformFn(m canvas.Matrix, fn string, d []float64) (canvas.Matrix, bool) {
	switch fn {
	case "matrix":
		if len(d) != 6 {
			return m, false
		}

		return m.Mul(canvas.Matrix{{d[0], d[2], d[4]}, {d[1], d[3], d[5]}}), true
	case "translate":
		if len(d) == 1 {
			return m.Translate(d[0], 0), true
		}

		if len(d) == 2 {
			return m.Translate(d[0], d[1]), true
		}
	case "scale":
		if len(d) == 1 {
			return m.Scale(d[0], d[0]), true
		}

		if len(d) == 2 {
			return m.Scale(d[0], d[1]), true
		}
	case "rotate":
		if len(d) == 1 {
			return m.Rotate(d[0]), true
		}

		if len(d) == 3 {
			return m.RotateAbout(d[0], d[1], d[2]), true
		}
	case "skewx":
		if len(d) == 1 {
			return m.Shear(math.Tan(d[0]*math.Pi/180), 0), true
		}
	case "skewy":
		if len(d) == 1 {
			return m.Shear(0, math.Tan(d[0]*math.Pi/180)), true
		}
	}

	return m, false
}

// bcSafeSettle, bcSafeOr, bcSafeAnd, and bcSafeTransform recover from
// canvas path-intersection panics the way upstream emulateSafe*
// helpers do, reporting nil instead.
func bcSafeSettle(path *canvas.Path, rule canvas.FillRule) (out *canvas.Path) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()

	return path.Settle(rule)
}

func bcSafeOr(a, b *canvas.Path) (out *canvas.Path) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()

	return a.Or(b)
}

func bcSafeAnd(a, b *canvas.Path) (out *canvas.Path) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()

	return a.And(b)
}

func bcSafeTransform(path *canvas.Path, m canvas.Matrix) (out *canvas.Path) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()

	return path.Transform(m)
}
