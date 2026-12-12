//nolint:varnamelen,mnd,cyclop,goconst,exhaustruct // clip-path url(#id) resolver
package layout

import (
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
	"github.com/tdewolff/canvas"
)

// clip-path:url(#id) resolution for HTML elements (phase 101.4 follow-up).
//
// CSSOM only stores the reference text (clip_path.go applyClipPathProps);
// the geometry settles here at mask time, where the reference box is known.
// The resolver finds the <clipPath id="..."> anywhere in the same document
// tree (inline SVG in HTML), settles each child shape (path, rect, circle,
// ellipse, polygon - the leaf set internal/svg/break_clip.go settles for
// SVG-internal shapes), and bakes the union into a clipPathShape of kind
// clipPathURLReference whose contains() the existing raster mask uses.
//
// Units follow the SVG rules break_clip.go mirrors, adapted to an HTML
// referencing element: userSpaceOnUse (the default) reads child geometry
// in the referencing element user space, i.e. CSS px from the border box
// origin, converted with pxToPt exactly like attribute lengths in
// layout_svg.go parseSVGLengthPx; objectBoundingBox maps the unit square
// onto the reference box; a transform on a child or on the <clipPath>
// element applies in clip content coordinates before that mapping, the
// composition order of bcParseTransform in break_clip.go. Percentages in
// child geometry stay unread (they measure 0, as in svgGeomNum) and path
// arcs flatten to chords through buildSVGPathSegs. A missing id, a
// non-clipPath element, an empty clip, or an external fragment resolves
// to no clip, matching upstream (missing id keeps the authored paint).
// Same-document inline SVG only: no loader fetch happens here.

const clipURLEllipseSteps = 64

// clipURLPoint is one settled point in reference-box coordinates (pt).
type clipURLPoint struct {
	x, y float64
}

// clipPathURLChild is one settled <clipPath> child: its loops in
// reference-box coordinates plus its fill rule. An empty rule inherits
// the shape fill rule (the referencing element clip-rule via withClipRule,
// else nonzero).
type clipPathURLChild struct {
	loops [][]clipURLPoint
	rule  string
}

// parseClipPathURLRef reads the exact internal reference url(#id) from a
// raw declaration value, quoted or not, preserving id case. External
// fragments, empty ids, and malformed values report false.
func parseClipPathURLRef(raw string) (string, bool) {
	value := strings.TrimSpace(raw)
	lower := strings.ToLower(value)

	if !strings.HasPrefix(lower, "url(") || !strings.HasSuffix(lower, ")") {
		return "", false
	}

	inner := strings.TrimSpace(value[len("url(") : len(value)-1])
	inner = strings.Trim(inner, `"'`)
	inner = strings.TrimSpace(inner)

	if !strings.HasPrefix(inner, "#") {
		return "", false
	}

	id := strings.TrimSpace(inner[1:])
	if id == "" || strings.ContainsAny(id, " \t\r\n\"'<>&#()") {
		return "", false
	}

	return id, true
}

// canonicalClipPathURL renders the stored form of a resolved reference.
func canonicalClipPathURL(id string) string {
	return "url(#" + id + ")"
}

// clipShapeForStyle returns the mask shape for a style: the settled
// clipPathURLReference shape when ClipPath is a url(#id) reference that
// resolves in this document, else the parsed basic shape. refW/refH are
// the reference box dimensions (pt) the objectBoundingBox mapping needs.
func (e *engine) clipShapeForStyle(sty ResolvedStyle, refW, refH float64) (clipPathShape, bool) {
	if id, ok := parseClipPathURLRef(sty.ClipPath); ok {
		shape, resolved := e.resolveClipPathURL(id, refW, refH)
		if !resolved {
			return clipPathShape{}, false
		}

		return withClipRule(shape, sty.ClipRule), true
	}

	return parseClipPathShape(sty.ClipPath, sty.FontSize)
}

// resolveClipPathURL settles the <clipPath id="id"> in this document into
// reference-box coordinates. ok is false when no usable clipPath resolves.
func (e *engine) resolveClipPathURL(id string, refW, refH float64) (clipPathShape, bool) {
	root := e.documentRoot()
	if root == nil {
		return clipPathShape{}, false
	}

	clipNode := findClipPathByID(root, id)
	if clipNode == nil {
		return clipPathShape{}, false
	}

	objectBox := strings.EqualFold(strings.TrimSpace(clipNode.Attribute("clipPathUnits")), "objectBoundingBox")
	defRule := clipURLRuleOf(clipNode, "")
	defTransform, hasDefTransform := clipURLParseTransform(clipNode.Attribute(transformProperty))

	var nodes []*html.Node

	collectClipURLShapeNodes(clipNode, &nodes)

	children := make([]clipPathURLChild, 0, len(nodes))

	for _, node := range nodes {
		loops := clipURLShapeLoops(node)
		if len(loops) == 0 {
			continue
		}

		if m, ok := clipURLParseTransform(node.Attribute(transformProperty)); ok {
			loops = clipURLTransformLoops(loops, m)
		}

		if hasDefTransform {
			loops = clipURLTransformLoops(loops, defTransform)
		}

		children = append(children, clipPathURLChild{loops: loops, rule: clipURLRuleOf(node, defRule)})
	}

	if len(children) == 0 {
		return clipPathShape{}, false
	}

	mapping, ok := e.clipURLUnitsMatrix(objectBox, refW, refH)
	if !ok {
		return clipPathShape{}, false
	}

	for i := range children {
		children[i].loops = clipURLTransformLoops(children[i].loops, mapping)
	}

	return clipPathShape{kind: clipPathURLReference, urlChildren: children}, true
}

// clipURLUnitsMatrix maps clip content coordinates to reference-box pt:
// the unit square onto the reference box for objectBoundingBox, else CSS
// px to pt (zoom included) for userSpaceOnUse.
func (e *engine) clipURLUnitsMatrix(objectBox bool, refW, refH float64) (canvas.Matrix, bool) {
	if objectBox {
		if refW <= 0 || refH <= 0 {
			return canvas.Identity, false
		}

		return canvas.Identity.Scale(refW, refH), true
	}

	scale := e.scalePt(pxToPt(1))
	if scale == 0 {
		scale = pxToPt(1)
	}

	return canvas.Identity.Scale(scale, scale), true
}

// documentRoot climbs from any styled node to the tree root. Styles are
// resolved for the whole document before layout builds, so any key works.
func (e *engine) documentRoot() *html.Node {
	for node := range e.styles {
		return clipURLTopNode(node)
	}

	for node := range e.syntheticStyles {
		return clipURLTopNode(node)
	}

	return nil
}

func clipURLTopNode(node *html.Node) *html.Node {
	for node != nil && node.Parent != nil {
		node = node.Parent
	}

	return node
}

// findClipPathByID returns the first <clipPath id="id"> in document order.
func findClipPathByID(root *html.Node, id string) *html.Node {
	var found *html.Node

	root.WalkUntil(func(node *html.Node) bool {
		if node.Type == html.ElementNode && strings.EqualFold(node.Name, "clipPath") &&
			node.Attribute("id") == id {
			found = node

			return false
		}

		return true
	})

	return found
}

// collectClipURLShapeNodes gathers descendant leaf shapes in document
// order, descending through groups but not into a nested clipPath.
func collectClipURLShapeNodes(node *html.Node, out *[]*html.Node) {
	for _, child := range node.Children {
		if child.Type != html.ElementNode {
			continue
		}

		switch {
		case strings.EqualFold(child.Name, "clipPath"):
			continue
		case clipURLIsShape(child.Name):
			*out = append(*out, child)
		default:
			collectClipURLShapeNodes(child, out)
		}
	}
}

func clipURLIsShape(name string) bool {
	switch strings.ToLower(name) {
	case svgShapePathTag, objectViewBoxRectShape, listStyleCircle, shapeEllipseKeyword, polygonKeyword:
		return true
	}

	return false
}

// clipURLRuleOf reads clip-rule from the attribute first, then the style
// attribute, falling back when neither names a valid rule. Mirrors
// bcClipRuleOf in internal/svg/break_clip.go.
func clipURLRuleOf(node *html.Node, fallback string) string {
	if rule := clipURLRuleValue(node.Attribute(clipRuleProp)); rule != "" {
		return rule
	}

	for _, decl := range strings.Split(node.Attribute("style"), ";") {
		prop, value, found := strings.Cut(decl, ":")
		if found && strings.EqualFold(strings.TrimSpace(prop), clipRuleProp) {
			if rule := clipURLRuleValue(value); rule != "" {
				return rule
			}
		}
	}

	return fallback
}

func clipURLRuleValue(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case clipPathEvenOdd:
		return clipPathEvenOdd
	case clipPathNonZero:
		return clipPathNonZero
	}

	return ""
}

// clipURLShapeLoops settles one child shape into loops in clip content
// coordinates (user units), or nil when the geometry does not read.
func clipURLShapeLoops(node *html.Node) [][]clipURLPoint {
	switch strings.ToLower(node.Name) {
	case svgShapePathTag:
		return clipURLPathLoops(node.Attribute("d"))
	case polygonKeyword:
		points, ok := clipURLPoints(node.Attribute("points"))
		if !ok {
			return nil
		}

		return [][]clipURLPoint{points}
	case objectViewBoxRectShape:
		return clipURLRectLoops(node)
	case listStyleCircle:
		r := svgGeomNum(node, "r", "", false)
		if r <= 0 {
			return nil
		}

		return [][]clipURLPoint{clipURLEllipsePoints(
			svgGeomNum(node, "cx", "", false), svgGeomNum(node, "cy", "", false), r, r)}
	case shapeEllipseKeyword:
		rx := svgGeomNum(node, "rx", "", false)
		ry := svgGeomNum(node, "ry", "", false)

		if rx <= 0 || ry <= 0 {
			return nil
		}

		return [][]clipURLPoint{clipURLEllipsePoints(
			svgGeomNum(node, "cx", "", false), svgGeomNum(node, "cy", "", false), rx, ry)}
	}

	return nil
}

// clipURLPathLoops flattens path data through buildSVGPathSegs (curves are
// subdivided there, arcs become chords) and splits segments on move jumps.
func clipURLPathLoops(d string) [][]clipURLPoint {
	builder, ok := buildSVGPathSegs(d, 1)
	if !ok || len(builder.segs) == 0 {
		return nil
	}

	loops := make([][]clipURLPoint, 0, len(builder.segs))

	current := make([]clipURLPoint, 0, len(builder.segs))

	// A moveTo starts a new loop at its segment start.
	for _, seg := range builder.segs {
		start := clipURLPoint{seg.x0, seg.y0}
		end := clipURLPoint{seg.x1, seg.y1}

		if len(current) == 0 || current[len(current)-1] != start {
			if len(current) > 0 {
				loops = append(loops, current)
			}

			current = []clipURLPoint{start}
		}

		current = append(current, end)
	}

	if len(current) > 0 {
		loops = append(loops, current)
	}

	return loops
}

// clipURLPoints parses a polygon points list into one loop.
func clipURLPoints(raw string) ([]clipURLPoint, bool) {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n' || r == '\r'
	})
	if len(fields) < 6 || len(fields)%2 != 0 {
		return nil, false
	}

	points := make([]clipURLPoint, 0, len(fields)/2)

	for idx := 0; idx < len(fields); idx += 2 {
		x, errX := strconv.ParseFloat(fields[idx], 64)
		y, errY := strconv.ParseFloat(fields[idx+1], 64)

		if errX != nil || errY != nil {
			return nil, false
		}

		points = append(points, clipURLPoint{x, y})
	}

	return points, true
}

func clipURLEllipsePoints(cx, cy, rx, ry float64) []clipURLPoint {
	points := make([]clipURLPoint, 0, clipURLEllipseSteps)

	for step := range clipURLEllipseSteps {
		angle := float64(step) * 2 * math.Pi / clipURLEllipseSteps
		points = append(points, clipURLPoint{cx + rx*math.Cos(angle), cy + ry*math.Sin(angle)})
	}

	return points
}

func clipURLRectLoops(node *html.Node) [][]clipURLPoint {
	w := svgGeomNum(node, "width", "", false)
	h := svgGeomNum(node, "height", "", false)

	if w <= 0 || h <= 0 {
		return nil
	}

	x := svgGeomNum(node, "x", "", false)
	y := svgGeomNum(node, "y", "", false)
	rx := svgGeomNum(node, "rx", "", false)
	ry := svgGeomNum(node, "ry", "", false)

	if rx <= 0 {
		rx = ry
	}

	if rx <= 0 {
		return [][]clipURLPoint{{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}}
	}

	r := math.Min(rx, math.Min(w, h)/2)

	return [][]clipURLPoint{clipURLRoundedRectPoints(x, y, w, h, r)}
}

func clipURLRoundedRectPoints(x, y, w, h, r float64) []clipURLPoint {
	corners := [][4]float64{
		{x + w - r, y + r, -math.Pi / 2, 0},
		{x + w - r, y + h - r, 0, math.Pi / 2},
		{x + r, y + h - r, math.Pi / 2, math.Pi},
		{x + r, y + r, math.Pi, 3 * math.Pi / 2},
	}
	points := make([]clipURLPoint, 0, 36)

	for _, corner := range corners {
		for step := range 9 {
			angle := corner[2] + (corner[3]-corner[2])*float64(step)/8
			points = append(points, clipURLPoint{corner[0] + r*math.Cos(angle), corner[1] + r*math.Sin(angle)})
		}
	}

	return points
}

func clipURLTransformLoops(loops [][]clipURLPoint, m canvas.Matrix) [][]clipURLPoint {
	out := make([][]clipURLPoint, len(loops))

	for i, loop := range loops {
		mapped := make([]clipURLPoint, len(loop))

		for j, point := range loop {
			dot := m.Dot(canvas.Point{X: point.x, Y: point.y})
			mapped[j] = clipURLPoint{dot.X, dot.Y}
		}

		out[i] = mapped
	}

	return out
}

// clipURLParseTransform parses an SVG transform list, composing in the
// same order bcParseTransform (internal/svg/break_clip.go) composes for
// the canvas parser. Any malformed function rejects the whole list.
func clipURLParseTransform(raw string) (canvas.Matrix, bool) {
	m := canvas.Identity
	rest := raw
	found := false

	for {
		open := strings.IndexByte(rest, '(')
		if open < 0 {
			break
		}

		fn := strings.ToLower(strings.TrimSpace(rest[:open]))
		if idx := strings.LastIndexAny(fn, ") "); idx >= 0 {
			fn = strings.TrimSpace(fn[idx+1:])
		}

		closeIdx := strings.IndexByte(rest[open:], ')')
		if closeIdx < 0 {
			return canvas.Identity, false
		}

		nums, ok := clipURLSplitNums(rest[open+1 : open+closeIdx])
		if !ok {
			return canvas.Identity, false
		}

		next, ok := clipURLApplyTransformFn(m, fn, nums)
		if !ok {
			return canvas.Identity, false
		}

		m, found, rest = next, true, rest[open+closeIdx+1:]
	}

	return m, found
}

func clipURLApplyTransformFn(m canvas.Matrix, fn string, d []float64) (canvas.Matrix, bool) {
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

func clipURLSplitNums(raw string) ([]float64, bool) {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n' || r == '\r'
	})
	nums := make([]float64, 0, len(fields))

	for _, field := range fields {
		num, err := strconv.ParseFloat(field, 64)
		if err != nil {
			return nil, false
		}

		nums = append(nums, num)
	}

	return nums, true
}

// containsClipPathURL reports whether a reference-box point lies inside
// the settled union: inside any child under that child fill rule. The
// rule falls back to the shape rule, then nonzero.
func (s clipPathShape) containsClipPathURL(x, y float64) bool {
	for _, child := range s.urlChildren {
		if clipURLChildContains(child, s.fillRule, x, y) {
			return true
		}
	}

	return false
}

func clipURLChildContains(child clipPathURLChild, shapeRule string, x, y float64) bool {
	rule := child.rule
	if rule == "" {
		rule = shapeRule
	}

	winding := 0
	crossings := 0

	for _, loop := range child.loops {
		prev := len(loop) - 1

		for i := range loop {
			xi, yi := loop[i].x, loop[i].y
			xj, yj := loop[prev].x, loop[prev].y

			if (yi > y) != (yj > y) {
				cross := xi + (y-yi)*(xj-xi)/(yj-yi)
				if x < cross {
					crossings++

					if yj > yi {
						winding++
					} else {
						winding--
					}
				}
			}

			prev = i
		}
	}

	if rule == clipPathEvenOdd {
		return crossings%2 != 0
	}

	return winding != 0
}
