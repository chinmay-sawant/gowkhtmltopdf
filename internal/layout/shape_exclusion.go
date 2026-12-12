//nolint:cyclop,exhaustruct,mnd,varnamelen // CSS shape-outside float exclusion geometry
package layout

import (
	"math"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

// shapeExclusion is one float's shape-outside contour in canvas coordinates.
// lineBounds / floatState.exclusion consult it for per-line intervals.
type shapeExclusion struct {
	kind shapeKind
	// ellipse / circle center and radii (radii already include shape-margin).
	cx, cy, rx, ry float64
	// inset rectangle edges (already expanded by shape-margin).
	x0, y0, x1, y1 float64
	// polygon vertices in canvas coordinates, resolved once at build time.
	// shape-margin widens each scanline sideways only (polygonMargin),
	// mirroring the upstream image-mask lite rule.
	points        []shapePoint
	polygonMargin float64
	// rows holds the url() image mask: one covered x interval per scanline
	// between y0 and y1, already in canvas coordinates. Built once at float
	// placement time (buildShapeImageMask); per-line queries only index it.
	rows []shapeMaskRow
}

// shapeMaskRow is the covered stretch of one mask scanline.
type shapeMaskRow struct {
	left, right float64
	ok          bool
}

type shapePoint struct{ x, y float64 }

type shapeKind uint8

const (
	shapeKindNone    shapeKind = iota
	shapeKindEllipse           // circle is an ellipse with rx==ry
	shapeKindInset
	shapeKindPolygon
	shapeKindMask
	shapeEllipseKeyword      = "ellipse"
	shapeClosestSideKeyword  = "closest-side"
	shapeFarthestSideKeyword = "farthest-side"
	shapePolygonMinPoints    = 3
)

// rightEdgeAt returns the rightmost x of the shape at canvas y, if the
// horizontal ray intersects the contour.
func (s *shapeExclusion) rightEdgeAt(y float64) (float64, bool) {
	left, right, ok := s.intervalAt(y)
	if !ok {
		return 0, false
	}

	_ = left

	return right, true
}

// leftEdgeAt returns the leftmost x of the shape at canvas y.
func (s *shapeExclusion) leftEdgeAt(y float64) (float64, bool) {
	left, right, ok := s.intervalAt(y)
	if !ok {
		return 0, false
	}

	_ = right

	return left, true
}

func (s *shapeExclusion) intervalAt(y float64) (float64, float64, bool) {
	if s == nil {
		return 0, 0, false
	}

	switch s.kind {
	case shapeKindNone:
		return 0, 0, false
	case shapeKindEllipse:
		return ellipseInterval(s.cx, s.cy, s.rx, s.ry, y)
	case shapeKindInset:
		if y < s.y0 || y > s.y1 {
			return 0, 0, false
		}

		return s.x0, s.x1, true
	case shapeKindPolygon:
		return polygonInterval(s.points, s.polygonMargin, y)
	case shapeKindMask:
		return s.maskInterval(y)
	default:
		return 0, 0, false
	}
}

// polygonInterval returns the outer span of the polygon at canvas y, widened
// sideways by margin. Edge crossings use the half-open y rule so a scanline
// through a vertex counts each crossing once. A concave notch inside the
// outer span stays excluded (lite); convex shapes such as triangles are
// exact. Runs with no allocation: crossings only track min/max x.
func polygonInterval(points []shapePoint, margin, y float64) (float64, float64, bool) {
	lo, hi := math.MaxFloat64, -math.MaxFloat64
	found := false

	for i := range points {
		a := points[i]
		b := points[(i+1)%len(points)]

		if (a.y <= y) == (b.y <= y) {
			continue
		}

		x := a.x + (y-a.y)*(b.x-a.x)/(b.y-a.y)
		lo = minY(lo, x)
		hi = maxY(hi, x)
		found = true
	}

	if !found {
		return 0, 0, false
	}

	return lo - margin, hi + margin, true
}

func ellipseInterval(cx, cy, rx, ry, y float64) (float64, float64, bool) {
	if rx <= 0 || ry <= 0 {
		return 0, 0, false
	}

	dy := y - cy
	if math.Abs(dy) > ry {
		return 0, 0, false
	}

	// x = cx ± rx * sqrt(1 - (dy/ry)^2)
	half := rx * math.Sqrt(math.Max(0, 1-(dy*dy)/(ry*ry)))

	return cx - half, cx + half, true
}

// buildShapeExclusion resolves sty.ShapeOutside against the float's margin box.
// Returns nil when shape-outside is none / unsupported / unresolvable so the
// caller keeps rectangular exclusion.
func buildShapeExclusion(
	sty ResolvedStyle, fbox *box, margL, margR, scale float64,
) *shapeExclusion {
	raw := strings.TrimSpace(sty.ShapeOutside)
	if raw == "" || raw == shapeOutsideNone {
		return nil
	}

	shape, _, ok := splitShapeOutsideParts(normalizeCSSValue(raw))
	if !ok {
		// Canonical form without a box keyword is the whole string.
		shape = normalizeCSSValue(raw)
	}

	name, args, ok := splitShapeFunction(shape)
	if !ok {
		return nil
	}

	refX := fbox.x - margL
	refY := fbox.y
	refW := fbox.w + margL + margR
	refH := fbox.height

	if refW <= 0 || refH <= 0 {
		return nil
	}

	margin := resolveShapeMargin(sty, refW, refH, scale)

	switch name {
	case listStyleCircle:
		return resolveCircleExclusion(args, refX, refY, refW, refH, margin, sty.FontSize, scale)
	case shapeEllipseKeyword:
		return resolveEllipseExclusion(args, refX, refY, refW, refH, margin, sty.FontSize, scale)
	case "inset":
		return resolveInsetExclusion(args, refX, refY, refW, refH, margin, sty.FontSize, scale)
	case polygonKeyword:
		return resolvePolygonExclusion(args, refX, refY, refW, refH, margin, sty.FontSize, scale)
	default:
		return nil
	}
}

// resolvePolygonExclusion resolves polygon points against the reference box.
// The fill-rule keyword, when present, is accepted and ignored: scanline
// intervals use the outer span either way (lite).
func resolvePolygonExclusion(
	args string, refX, refY, refW, refH, margin, fsize, scale float64,
) *shapeExclusion {
	segments := strings.Split(args, ",")
	points := make([]shapePoint, 0, len(segments))

	for _, segment := range segments {
		fields := strings.Fields(strings.TrimSpace(segment))
		if len(fields) == 1 && (fields[0] == "nonzero" || fields[0] == "evenodd") {
			continue
		}

		if len(fields) != 2 {
			return nil
		}

		px, okX := resolveShapeLength(fields[0], refW, fsize, scale)
		py, okY := resolveShapeLength(fields[1], refH, fsize, scale)

		if !okX || !okY {
			return nil
		}

		points = append(points, shapePoint{x: refX + px, y: refY + py})
	}

	if len(points) < shapePolygonMinPoints {
		return nil
	}

	return &shapeExclusion{kind: shapeKindPolygon, points: points, polygonMargin: margin}
}

func resolveShapeMargin(sty ResolvedStyle, refW, refH, scale float64) float64 {
	if sty.ShapeMarginPercent >= 0 {
		return sty.ShapeMarginPercent / 100 * shapeReferenceDiagonal(refW, refH)
	}

	return sty.ShapeMargin * scale
}

func resolveCircleExclusion(
	args string, refX, refY, refW, refH, margin, fsize, scale float64,
) *shapeExclusion {
	radii, position, ok := splitShapeRadiusPosition(args, 1)
	if !ok {
		return nil
	}

	cx, cy := resolveShapeCenter(position, refX, refY, refW, refH, fsize, scale)
	r := closestSideRadius(cx, cy, refX, refY, refW, refH)

	if len(radii) == 1 {
		switch radii[0] {
		case shapeClosestSideKeyword:
			// keep default
		case shapeFarthestSideKeyword:
			r = farthestSideRadius(cx, cy, refX, refY, refW, refH)
		default:
			v, ok := resolveShapeRadius(radii[0], refW, refH, fsize, scale, true)
			if !ok {
				return nil
			}

			r = v
		}
	}

	r += margin
	if r <= 0 {
		return nil
	}

	return &shapeExclusion{kind: shapeKindEllipse, cx: cx, cy: cy, rx: r, ry: r}
}

func resolveEllipseExclusion(
	args string, refX, refY, refW, refH, margin, fsize, scale float64,
) *shapeExclusion {
	radii, position, ok := splitShapeRadiusPosition(args, 2)
	if !ok {
		return nil
	}

	cx, cy := resolveShapeCenter(position, refX, refY, refW, refH, fsize, scale)
	// closest-side defaults: distance to nearest horizontal / vertical edge.
	rx := minY(cx-refX, refX+refW-cx)
	ry := minY(cy-refY, refY+refH-cy)

	switch len(radii) {
	case 0:
		// defaults already set
	case 2:
		if radii[0] != shapeClosestSideKeyword && radii[0] != shapeFarthestSideKeyword {
			if v, ok := resolveShapeRadius(radii[0], refW, refH, fsize, scale, false); ok {
				rx = v
			} else {
				return nil
			}
		}

		if radii[1] != shapeClosestSideKeyword && radii[1] != shapeFarthestSideKeyword {
			if v, ok := resolveShapeRadius(radii[1], refH, refW, fsize, scale, false); ok {
				ry = v
			} else {
				return nil
			}
		}
	default:
		return nil
	}

	rx += margin
	ry += margin

	if rx <= 0 || ry <= 0 {
		return nil
	}

	return &shapeExclusion{kind: shapeKindEllipse, cx: cx, cy: cy, rx: rx, ry: ry}
}

func resolveInsetExclusion(
	args string, refX, refY, refW, refH, margin, fsize, scale float64,
) *shapeExclusion {
	main, _ := splitViewBoxRound(args)
	parts := strings.Fields(main)

	top, right, bottom, left, ok := viewBoxInsetParts(parts)
	if !ok {
		return nil
	}

	t, okT := resolveShapeInsetEdge(top, refH, fsize, scale)
	r, okR := resolveShapeInsetEdge(right, refW, fsize, scale)
	b, okB := resolveShapeInsetEdge(bottom, refH, fsize, scale)
	l, okL := resolveShapeInsetEdge(left, refW, fsize, scale)

	if !okT || !okR || !okB || !okL {
		return nil
	}

	x0 := refX + l - margin
	y0 := refY + t - margin
	x1 := refX + refW - r + margin
	y1 := refY + refH - b + margin

	if x1 <= x0 || y1 <= y0 {
		return nil
	}

	return &shapeExclusion{kind: shapeKindInset, x0: x0, y0: y0, x1: x1, y1: y1}
}

func resolveShapeCenter(
	position string, refX, refY, refW, refH, fsize, scale float64,
) (float64, float64) {
	cx := refX + refW/2
	cy := refY + refH/2

	if position == "" {
		return cx, cy
	}

	fields := strings.Fields(position)
	// Lite: 1-2 length/keyword tokens → (x,y); keywords map to edges/center.
	switch len(fields) {
	case 1:
		cx = resolveShapePos1D(fields[0], refX, refW, fsize, scale, true)
	case 2:
		cx = resolveShapePos1D(fields[0], refX, refW, fsize, scale, true)
		cy = resolveShapePos1D(fields[1], refY, refH, fsize, scale, false)
	}

	return cx, cy
}

func resolveShapePos1D(token string, origin, size, fsize, scale float64, horizontal bool) float64 {
	switch token {
	case "center":
		return origin + size/2
	case "left", "top":
		if horizontal && token == "top" {
			return origin + size/2
		}

		if !horizontal && token == "left" {
			return origin + size/2
		}

		return origin
	case "right", "bottom":
		if horizontal && token == "bottom" {
			return origin + size/2
		}

		if !horizontal && token == "right" {
			return origin + size/2
		}

		return origin + size
	}

	if v, ok := resolveShapeLength(token, size, fsize, scale); ok {
		return origin + v
	}

	return origin + size/2
}

func resolveShapeRadius(
	token string, primary, secondary, fsize, scale float64, circle bool,
) (float64, bool) {
	val, unit, ok := css.ParseLength(token)
	if !ok {
		return 0, false
	}

	if unit == "%" {
		if circle {
			return val / 100 * shapeReferenceDiagonal(primary, secondary), true
		}

		return primary * val / 100, true
	}

	pt, converted := lengthToPt(val, unit, fsize)
	if !converted {
		return 0, false
	}

	return pt * scale, true
}

func resolveShapeLength(token string, basis, fsize, scale float64) (float64, bool) {
	val, unit, ok := css.ParseLength(token)
	if !ok {
		return 0, false
	}

	if unit == "%" {
		return basis * val / 100, true
	}

	pt, converted := lengthToPt(val, unit, fsize)
	if !converted {
		return 0, false
	}

	return pt * scale, true
}

func resolveShapeInsetEdge(token string, basis, fsize, scale float64) (float64, bool) {
	return resolveShapeLength(token, basis, fsize, scale)
}

func closestSideRadius(cx, cy, refX, refY, refW, refH float64) float64 {
	r := math.MaxFloat64
	if refW > 0 {
		r = minY(r, minY(cx-refX, refX+refW-cx))
	}

	if refH > 0 {
		r = minY(r, minY(cy-refY, refY+refH-cy))
	}

	if r == math.MaxFloat64 || r < 0 {
		return 0
	}

	return r
}

func farthestSideRadius(cx, cy, refX, refY, refW, refH float64) float64 {
	return maxY(
		maxY(cx-refX, refX+refW-cx),
		maxY(cy-refY, refY+refH-cy),
	)
}

// --- shape-inside (own-content narrowing) ---
// Port of upstream shape_inside.go buildShapeInside + inline narrowing,
// adapted to the flat ResolvedStyle. The outside hook above carves a hole
// out of lines BESIDE a float; this builds the contour that narrows the
// element's OWN line boxes. All interval math here is arithmetic on the
// cached contour params: no allocation or parsing per line.

const (
	shapeInsideAuto         = "auto"
	shapeInsideOutsideShape = "outside-shape"
)

// buildShapeInside resolves sty.ShapeInside (or, for outside-shape, the
// element's own ShapeOutside) against the element's own reference box.
// boxNode is the element's border box; contentX/contentW is the content
// box the caller lays lines into. Returns nil when there is no usable
// inside contour: auto, a rejected token, outside-shape without a
// shape-outside, a box without a definite content height, or a
// zero-size box.
//
// A non-nil contour always applies. intervalAt(y) is the span the
// element's lines may use at canvas y, already shrunk by shape-padding;
// a missing interval at a y means an empty span there (the caller keeps
// the line at its Y with width 0), never a full-width line.
//
// A definite content height is required because the contour anchors to
// the content box, and during line layout an auto-height box has no
// final height yet. Lite rule: shape-inside is a no-op on auto-height
// boxes instead of guessing a height.
func (e *engine) buildShapeInside(
	sty ResolvedStyle, boxNode *box, contentX, contentW float64,
) *shapeExclusion {
	if boxNode == nil {
		return nil
	}

	source := sty.ShapeInside

	if sty.ShapeInsideOutside {
		source = sty.ShapeOutside
	}

	if source == "" || source == shapeOutsideNone || source == shapeInsideAuto {
		return nil
	}

	contentH, ok := e.definiteContentHeight(sty)
	if !ok || contentH <= 0 || contentW <= 0 {
		return nil
	}

	contentTop := boxNode.y + e.scalePt(sty.PaddingTop) +
		e.scalePt(borderLayoutWidth(&sty, sty.BorderTop))

	refX, refY, refW, refH := e.insideReferenceBox(sty, contentX, contentW, contentTop, contentH)

	shape := resolveInsideShape(sty, source, refX, refY, refW, refH, e.scale)
	if shape == nil {
		return nil
	}

	shrinkInsideShape(shape, resolveShapePadding(sty, refW, refH, e.scale))

	return shape
}

// resolveInsideShape runs the circle/ellipse/inset/polygon math from this
// file against the inside reference rectangle. Margin stays 0 (the
// outside-only shape-margin slot); shape-padding shrinks the contour
// after it resolves.
func resolveInsideShape(
	sty ResolvedStyle, source string, refX, refY, refW, refH, scale float64,
) *shapeExclusion {
	if refW <= 0 || refH <= 0 {
		return nil
	}

	name, args, ok := insideShapeParts(source)
	if !ok {
		return nil
	}

	switch name {
	case listStyleCircle:
		return resolveCircleExclusion(args, refX, refY, refW, refH, 0, sty.FontSize, scale)
	case shapeEllipseKeyword:
		return resolveEllipseExclusion(args, refX, refY, refW, refH, 0, sty.FontSize, scale)
	case "inset":
		return resolveInsetExclusion(args, refX, refY, refW, refH, 0, sty.FontSize, scale)
	case polygonKeyword:
		return resolvePolygonExclusion(args, refX, refY, refW, refH, 0, sty.FontSize, scale)
	default:
		return nil
	}
}

// insideShapeParts splits a stored shape string into function name and
// args. ShapeInside is canonical (no box keyword); ShapeOutside may
// carry one, so a failed box split falls back to the whole string,
// mirroring buildShapeExclusion.
func insideShapeParts(raw string) (string, string, bool) {
	value := normalizeCSSValue(raw)

	shape, _, ok := splitShapeOutsideParts(value)
	if !ok {
		shape = value
	}

	return splitShapeFunction(shape)
}

// insideReferenceBox returns the canvas rectangle the ShapeInsideBox
// keyword names: the content box by default, expanded by padding,
// border, or margins. Auto margins read as 0 (their stored length)
// here. The expansion uses the same border widths as contentBox
// (layout_flow.go) so a border-image box measures the same in both.
func (e *engine) insideReferenceBox(
	sty ResolvedStyle, contentX, contentW, contentTop, contentH float64,
) (float64, float64, float64, float64) {
	padL := e.scalePt(sty.PaddingLeft)
	padR := e.scalePt(sty.PaddingRight)
	padT := e.scalePt(sty.PaddingTop)
	padB := e.scalePt(sty.PaddingBottom)
	bordL := e.scalePt(borderLayoutWidth(&sty, sty.BorderLeft))
	bordR := e.scalePt(borderLayoutWidth(&sty, sty.BorderRight))
	bordT := e.scalePt(borderLayoutWidth(&sty, sty.BorderTop))
	bordB := e.scalePt(borderLayoutWidth(&sty, sty.BorderBottom))

	var left, right, top, bottom float64

	switch sty.ShapeInsideBox {
	case shapeBoxPadding:
		left, right, top, bottom = padL, padR, padT, padB
	case shapeBoxBorder:
		left, right, top, bottom = padL+bordL, padR+bordR, padT+bordT, padB+bordB
	case shapeBoxMargin:
		left = padL + bordL + e.scalePt(sty.MarginLeft)
		right = padR + bordR + e.scalePt(sty.MarginRight)
		top = padT + bordT + e.scalePt(sty.MarginTop)
		bottom = padB + bordB + e.scalePt(sty.MarginBottom)
	default: // missing keyword and content-box both name the content box
	}

	return contentX - left, contentTop - top, contentW + left + right, contentH + top + bottom
}

// resolveShapePadding resolves shape-padding the way resolveShapeMargin
// resolves shape-margin: a percentage against the reference diagonal
// sqrt(w^2+h^2)/sqrt(2), a length scaled to canvas points.
func resolveShapePadding(sty ResolvedStyle, refW, refH, scale float64) float64 {
	if sty.ShapePaddingPercent >= 0 {
		return sty.ShapePaddingPercent / 100 * shapeReferenceDiagonal(refW, refH)
	}

	return sty.ShapePadding * scale
}

// shrinkInsideShape insets the contour by pad: an ellipse loses the
// padding from both radii, an inset rectangle moves all four edges
// inward, a polygon narrows sideways by the same signed-margin slot
// the outside path widens with. A fully consumed shape stays non-nil
// and reports an empty interval at query time.
func shrinkInsideShape(shape *shapeExclusion, pad float64) {
	if shape == nil || pad == 0 {
		return
	}

	switch shape.kind {
	case shapeKindEllipse:
		shape.rx -= pad
		shape.ry -= pad
	case shapeKindInset:
		shape.x0 += pad
		shape.x1 -= pad
		shape.y0 += pad
		shape.y1 -= pad
	case shapeKindPolygon:
		shape.polygonMargin = -pad
	// No inside geometry to inset for mask/none; keep as-is.
	case shapeKindMask, shapeKindNone:
	}
}

// insideSpanAt returns the span the inside contour allows at canvas y.
// inside == nil keeps the full content width. A y outside the contour
// (or a contour consumed by shape-padding) yields a zero-width span at
// contentX. The span is not clamped to the content box: a
// padding/border/margin-box reference intentionally lets lines reach
// into that box.
func insideSpanAt(inside *shapeExclusion, contentX, contentW, y float64) (float64, float64) {
	if inside == nil {
		return contentX, contentW
	}

	left, right, ok := inside.intervalAt(y)
	if !ok || right <= left {
		return contentX, 0
	}

	return left, right - left
}

// intersectSpans returns the overlap of two horizontal spans. A
// disjoint pair collapses to a zero-width span at the later start.
func intersectSpans(x1, w1, x2, w2 float64) (float64, float64) {
	start := maxY(x1, x2)
	end := minY(x1+w1, x2+w2)

	if end < start {
		end = start
	}

	return start, end - start
}

// --- shape-image-threshold (url() shape-outside mask) ---
// Port of upstream shape_image.go. The mask is sampled once at float
// build time into cached rows; per-line queries only index the row
// array (maskInterval). Reachability: placeFloat must call
// buildShapeOutside instead of buildShapeExclusion directly; that
// one-line hook lives in layout_flow.go and is reported, not edited
// here (see the 99.5.6 report).

// shapeMaskRowCap bounds how many scanlines one image mask keeps. A
// taller image is sampled down to this many rows.
const shapeMaskRowCap = 256

// shapeAlphaFunc reports the alpha (0..1) of one mask pixel. It is the
// seam between the threshold interval math and the image decoder: the
// math never touches image types, and sampling happens only while the
// rows are built, never per line.
type shapeAlphaFunc func(col, row int) float64

// buildShapeOutside resolves a float's shape-outside. A url() shape is
// read from the image's alpha channel; every other shape goes through
// buildShapeExclusion.
func (e *engine) buildShapeOutside(
	sty ResolvedStyle, fbox *box, margL, margR float64,
) *shapeExclusion {
	raw := strings.TrimSpace(sty.ShapeOutside)
	if !strings.HasPrefix(raw, "url(") {
		return buildShapeExclusion(sty, fbox, margL, margR, e.scale)
	}

	return e.buildShapeImageMask(sty, fbox, margL, margR, raw)
}

// shapeImageThresholdValue clamps the declared shape-image-threshold
// (stored 0..1 by the handler) to the valid opacity range.
func shapeImageThresholdValue(sty ResolvedStyle) float64 {
	return math.Min(math.Max(sty.ShapeImageThreshold, 0), 1)
}

// shapeURLSource pulls the address out of `url(...)`, with an optional
// box keyword after it, and removes the quotes.
func shapeURLSource(raw string) string {
	end := strings.LastIndexByte(raw, ')')
	if !strings.HasPrefix(raw, "url(") || end < 0 {
		return ""
	}

	return strings.Trim(strings.TrimSpace(raw[len("url("):end]), `"'`)
}

// buildShapeMaskRows is the threshold interval math: for each sampled
// row, the leftmost and rightmost column whose alpha is strictly above
// threshold, mapped onto the reference box and widened sideways by
// margin. A pixel is inside the shape when its alpha is above the
// threshold, so threshold 0 counts every faint pixel and threshold 1
// counts nothing. Rows keep at most shapeMaskRowCap scanlines.
func buildShapeMaskRows(
	alpha shapeAlphaFunc, cols, srcRows int, refX, refW, margin, threshold float64,
) []shapeMaskRow {
	if alpha == nil || cols <= 0 || srcRows <= 0 || refW <= 0 {
		return nil
	}

	rowCount := min(srcRows, shapeMaskRowCap)
	rows := make([]shapeMaskRow, rowCount)

	for row := range rowCount {
		srcY := row * srcRows / rowCount
		first, last := -1, -1

		for col := range cols {
			if alpha(col, srcY) <= threshold {
				continue
			}

			if first < 0 {
				first = col
			}

			last = col
		}

		if first < 0 {
			continue
		}

		rows[row] = shapeMaskRow{ //nolint:exhaustruct // ok set below is exhaustive
			left:  refX + refW*float64(first)/float64(cols) - margin,
			right: refX + refW*float64(last+1)/float64(cols) + margin,
			ok:    true,
		}
	}

	return rows
}

// buildShapeImageMask scans the image's alpha through the threshold
// math. The image is stretched over the float's margin box.
// shape-margin widens each scanline sideways; it does not grow the
// shape up or down. Nil keeps the rectangular exclusion.
func (e *engine) buildShapeImageMask(
	sty ResolvedStyle, fbox *box, margL, margR float64, raw string,
) *shapeExclusion {
	src := shapeURLSource(raw)
	if src == "" || !e.hasImageResolver() {
		return nil
	}

	ref := e.resolveImage(src)
	if ref == nil {
		return nil
	}

	img, err := decodeImageBytes(ref.data)
	if err != nil || img == nil {
		return nil
	}

	refX := fbox.x - margL
	refW := fbox.w + margL + margR
	refH := fbox.height
	bounds := img.Bounds()

	if refW <= 0 || refH <= 0 || bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return nil
	}

	threshold := shapeImageThresholdValue(sty)
	margin := resolveShapeMargin(sty, refW, refH, e.scale)
	alpha := func(col, row int) float64 {
		_, _, _, a := img.At(bounds.Min.X+col, bounds.Min.Y+row).RGBA()

		return float64(a) / 0xffff //nolint:mnd // alpha is a 16-bit channel
	}

	rows := buildShapeMaskRows(alpha, bounds.Dx(), bounds.Dy(), refX, refW, margin, threshold)
	if len(rows) == 0 {
		return nil
	}

	return &shapeExclusion{ //nolint:exhaustruct // mask rows carry y0/y1 only
		kind: shapeKindMask, y0: fbox.y, y1: fbox.y + refH, rows: rows,
	}
}

// maskInterval returns the covered stretch of the scanline at canvas y.
func (s *shapeExclusion) maskInterval(y float64) (float64, float64, bool) {
	if len(s.rows) == 0 || y < s.y0 || y >= s.y1 || s.y1 <= s.y0 {
		return 0, 0, false
	}

	row := int((y - s.y0) / (s.y1 - s.y0) * float64(len(s.rows)))
	row = min(max(row, 0), len(s.rows)-1)

	if !s.rows[row].ok {
		return 0, 0, false
	}

	return s.rows[row].left, s.rows[row].right, true
}
