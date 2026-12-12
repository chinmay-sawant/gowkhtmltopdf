package svg

import (
	"bytes"
	"strings"

	"github.com/tdewolff/canvas"
)

// Raster emulation for stroke-image tiling (phase 101.2.12) and, for a
// standalone SVG, a plain stroke-image paint. Upstream blinkless maps
// the first stroke-image layer onto the stroke attribute in layout
// (svg_paint_ext.go writeSVGPaintExtAttrs: an image paint wins over
// stroke-color, an ordinary stroke wins over both; only a same-document
// url(#id), none or a color maps, declared_svgpaint.go
// svgPaintAttrAlpha), and its raster consumer in
// internal/svg/paint_ext_tile.go and paint_ext_emit.go tiles a
// url(#id) gradient stroke by cutting the stroke region into one piece
// per tile (stroke-origin, stroke-position, stroke-repeat, stroke-size).
//
// The local layout serializer already performs the first mapping (see
// svgStrokeImageAttr and the stroke tiling bake in layout_svg.go), so
// an untiled stroke="url(#id)" reaches the canvas directly. This file
// is the local raster consumer for the tiling longhands, plus the
// standalone case where stroke-image itself arrives as an attribute or
// style declaration and no stroke paint was written.
//
// Limits, each leaving the shape untouched (native canvas paint):
//   - shapes are self-closing leaf rect, circle, ellipse, line,
//     polyline, polygon or path with plain-number geometry
//   - a dashed stroke, a marker, a clip-path, a paint-order, or an
//     inner/outer stroke alignment keeps the authored tag (alignment
//     belongs to stroke_align.go, dashes to stroke_break.go)
//   - only a url(#id) paint naming a plain gradient defined in the
//     document can tile; a missing or external reference, a color
//     tiling request, and context-* paints keep the authored tag
//   - properties set on a parent group are not read; the layout
//     serializer inherits CSS values onto the shape first

// EmulateSVGStrokeImageTiles rewrites shapes whose stroke paint is
// tiled by stroke-origin, stroke-position, stroke-repeat or
// stroke-size, and standalone shapes that carry only a stroke-image
// paint, into a fill copy plus stroke-region pieces filled with
// gradient copies mapped onto their tiles. It returns data unchanged
// when no shape needs the rewrite.
func EmulateSVGStrokeImageTiles(data []byte) []byte {
	if !siNeedsRewrite(data) {
		return data
	}

	grads := ftCollectGradients(data)

	var out bytes.Buffer

	flush, pos, tags := 0, 0, 0
	changed := false
	next := 0

	for pos < len(data) {
		tags++
		if tags > maxEmulateTags101 {
			break
		}

		var done bool

		flush, pos, next, changed, done = siEmulateStep(data, &out, grads, flush, pos, next, changed)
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

func siNeedsRewrite(data []byte) bool {
	return bytesContainsFold(data, []byte("stroke-image")) ||
		bytesContainsFold(data, []byte("stroke-origin")) ||
		bytesContainsFold(data, []byte("stroke-position")) ||
		bytesContainsFold(data, []byte("stroke-repeat")) ||
		bytesContainsFold(data, []byte("stroke-size"))
}

func siEmulateStep(data []byte, out *bytes.Buffer, grads map[string]*ftGradient,
	flush, pos, next int, changed bool,
) (int, int, int, bool, bool) {
	const growSlack = 64

	rel := bytes.IndexByte(data[pos:], '<')
	if rel < 0 {
		return flush, pos, next, changed, true
	}

	start := pos + rel

	end, ok := emulateTagEnd101(data, start)
	if !ok {
		return flush, pos, next, changed, true
	}

	rawName, attrs, selfClose, isClose := emulateParseTag101(data, start, end)
	if isClose || !selfClose || rawName == "" {
		return flush, end + 1, next, changed, false
	}

	replacement, usedNext, rewritten := siRewriteTagSafe(rawName, attrs, grads, next)
	if !rewritten {
		return flush, end + 1, next, changed, false
	}

	next = usedNext

	if !changed {
		out.Grow(len(data) + len(data)/4 + growSlack)
	}

	out.Write(data[flush:start])
	out.WriteString(replacement)

	changed = true

	return end + 1, end + 1, next, changed, false
}

// siResolveStrokePaint resolves the effective stroke paint: the stroke
// paint itself, or the stroke-image paint when the stroke paint is
// empty or none. The second result reports the stroke-image fallback.
func siResolveStrokePaint(attrs []emulateAttr, stroke strokeAlignStroke) (string, bool, strokeAlignStroke, bool) {
	paint := stroke.paint
	fromImage := false

	if paint == "" || strings.EqualFold(paint, "none") {
		imagePaint := strokeAlignPaintToken(strokeAlignRaw(attrs, "stroke-image"))
		if imagePaint == "" || strings.EqualFold(imagePaint, "none") ||
			strings.HasPrefix(strings.ToLower(imagePaint), "context-") {
			return "", false, stroke, false
		}

		paint, fromImage = imagePaint, true
		stroke.paint = paint
	}

	if paint == "" || strings.EqualFold(paint, "none") ||
		strings.HasPrefix(strings.ToLower(paint), "context-") || stroke.width <= 0 {
		return "", false, stroke, false
	}

	return paint, fromImage, stroke, true
}

// siRewriteTagSafe rewrites one shape, turning a canvas panic into a
// skipped shape.
func siRewriteTagSafe(rawName string, attrs []emulateAttr,
	grads map[string]*ftGradient, next int,
) (string, int, bool) {
	var out string

	usedNext := next

	var rewrittenOK bool

	defer func() {
		if recover() != nil {
			out, usedNext, rewrittenOK = "", next, false
		}
	}()

	out, usedNext, rewrittenOK = siRewriteTag(rawName, attrs, grads, next)

	return out, usedNext, rewrittenOK
}

func siRewriteTag(rawName string, attrs []emulateAttr, grads map[string]*ftGradient, next int) (string, int, bool) {
	lower, okShape := siShapeGuards(rawName, attrs)
	if !okShape {
		return "", next, false
	}

	stroke := strokeAlignReadStroke(attrs)

	paint, fromImage, stroke, okPaint := siResolveStrokePaint(attrs, stroke)
	if !okPaint {
		return "", next, false
	}

	if len(stroke.dashes) > 0 {
		return "", next, false
	}

	spec := siTileSpec(attrs)
	tiled := spec.Active()

	grad := siPaintGradient(paint, grads)

	if !siPaintServerOK(paint, grad, tiled, fromImage) {
		return "", next, false
	}

	shape, region, okRegion := siStrokeRegion(lower, attrs, stroke)
	if !okRegion {
		return "", next, false
	}

	bounds := siTileRect(shape.Bounds())

	var pieces strings.Builder

	next, okPieces := siWritePieces(&pieces, tiled, attrs, stroke, region, bounds, spec, grad, paint, next)
	if !okPieces {
		return "", next, false
	}

	var text strings.Builder

	if siFillVisible(attrs) {
		text.WriteString(siBaseTag(rawName, attrs))
	}

	text.WriteString(pieces.String())

	if text.Len() == 0 {
		return "", next, false
	}

	return text.String(), next, true
}

func siShapeGuards(rawName string, attrs []emulateAttr) (string, bool) {
	lower := strings.ToLower(rawName)
	if !saIsLeafShape(lower) {
		return "", false
	}

	if strokeAlignRaw(attrs, "clip-path") != "" || strokeAlignRaw(attrs, "paint-order") != "" {
		return "", false
	}

	for _, marker := range []string{"marker-start", "marker-mid", "marker-end"} {
		if strokeAlignRaw(attrs, marker) != "" {
			return "", false
		}
	}

	if strokeAlignReadAlign(attrs) != "" {
		return "", false
	}

	return lower, true
}

func siPaintGradient(paint string, grads map[string]*ftGradient) *ftGradient {
	if id := ftPaintID(paint); id != "" {
		return grads[id]
	}

	return nil
}

func siPaintServerOK(paint string, grad *ftGradient, tiled, fromImage bool) bool {
	isURL := strings.HasPrefix(strings.ToLower(paint), "url(")

	switch {
	case isURL && grad == nil:
		// A missing or external paint server cannot tile and paints
		// nothing through the canvas either; keep the authored tag.
		return false
	case tiled && grad == nil:
		// A color has nothing to repeat.
		return false
	case !tiled && !fromImage:
		// The canvas already paints an untiled stroke paint.
		return false
	}

	return true
}

func siStrokeRegion(lower string, attrs []emulateAttr, stroke strokeAlignStroke) (*canvas.Path, *canvas.Path, bool) {
	shape := strokeAlignShape(lower, attrs)
	if shape == nil || shape.Empty() {
		return nil, nil, false
	}

	region := strokeAlignSafe(func() *canvas.Path {
		return shape.Stroke(stroke.width, stroke.capper, stroke.joiner, canvas.Tolerance)
	})
	if region == nil || region.Empty() {
		return nil, nil, false
	}

	return shape, region, true
}

func siWritePieces(pieces *strings.Builder, tiled bool, attrs []emulateAttr,
	stroke strokeAlignStroke, region *canvas.Path, bounds TileRect,
	spec FillTileSpec, grad *ftGradient, paint string, next int,
) (int, bool) {
	if tiled {
		usedNext, wrote := siTilePieces(pieces, attrs, stroke, region, bounds, spec, grad, next)
		if !wrote {
			return next, false
		}

		return usedNext, true
	}

	usedNext, wrote := siSinglePiece(pieces, attrs, stroke, region, bounds, paint, grad, next)
	if !wrote {
		return next, false
	}

	return usedNext, true
}

func siTilePieces(pieces *strings.Builder, attrs []emulateAttr, stroke strokeAlignStroke,
	region *canvas.Path, bounds TileRect, spec FillTileSpec, grad *ftGradient, next int) (int, bool) {
	originBox := siStrokeOriginBox(spec.Origin, bounds, stroke.width)
	cover := siStrokeCoverBox(bounds, stroke.width)

	rects, ok := srStrokeTileRects(spec, originBox, cover, NaturalTileSize{W: 0, H: 0})
	if !ok || len(rects) == 0 {
		return next, false
	}

	if len(rects) == 1 && ftSameRect(rects[0], bounds) {
		return next, false
	}

	wrote := false

	for _, tile := range rects {
		piece := siIntersect(region, tile)
		if piece == nil || piece.Empty() {
			continue
		}

		next++

		defs, ref, mapped := ftMapGradient(grad, tile, siTileRect(piece.FastBounds()), next)
		if !mapped {
			continue
		}

		pieces.WriteString(defs)
		pieces.WriteString(siPieceTag(attrs, stroke, piece.ToSVG(), ref))

		wrote = true
	}

	return next, wrote
}

func siSinglePiece(pieces *strings.Builder, attrs []emulateAttr, stroke strokeAlignStroke,
	region *canvas.Path, bounds TileRect, paint string, grad *ftGradient, next int) (int, bool) {
	ref := paint
	defs := ""

	if grad != nil {
		var mapped bool

		next++

		defs, ref, mapped = ftMapGradient(grad, bounds, siTileRect(region.FastBounds()), next)
		if !mapped {
			return next, false
		}
	}

	pieces.WriteString(defs)
	pieces.WriteString(siPieceTag(attrs, stroke, region.ToSVG(), ref))

	return next, true
}

func siIntersect(region *canvas.Path, tile TileRect) *canvas.Path {
	return strokeAlignSafe(func() *canvas.Path {
		return region.And(canvas.Rectangle(tile.W(), tile.H()).Translate(tile.X0, tile.Y0))
	})
}

func siFillVisible(attrs []emulateAttr) bool {
	paint := strokeAlignPaintToken(strokeAlignRaw(attrs, "fill"))
	if paint == "" {
		return true
	}

	return !strings.EqualFold(paint, "none")
}

func siTileSpec(attrs []emulateAttr) FillTileSpec {
	first := func(name string) string {
		value, _, _ := strings.Cut(strokeAlignRaw(attrs, name), ",")

		return strings.ToLower(strings.TrimSpace(value))
	}

	origin, position := siStrokeOriginPosition(attrs)

	return FillTileSpec{
		Origin:   origin,
		Repeat:   first("stroke-repeat"),
		Size:     first("stroke-size"),
		Position: position,
		Break:    "",
	}
}

func siTileRect(rect canvas.Rect) TileRect {
	return TileRect{X0: rect.X0, Y0: rect.Y0, X1: rect.X1, Y1: rect.Y1}
}

func siImageDropAttrs() []string {
	return []string{
		"stroke-image", "stroke-origin", "stroke-position", "stroke-repeat", "stroke-size",
		"stroke-align", "stroke-alignment",
	}
}

func siBaseTag(rawName string, attrs []emulateAttr) string {
	drop := siImageDropAttrs()

	return sbEmitTag(rawName, attrs, drop, drop, [][2]string{{"stroke", "none"}})
}

func siPieceTag(attrs []emulateAttr, stroke strokeAlignStroke, pathData, ref string) string {
	drop := append([]string{
		"id", "pathlength", "vector-effect", "paint-order", "fill-rule",
		"d", "points", "x", "y", "width", "height", "rx", "ry", "cx", "cy", "r", "x1", "y1", "x2", "y2",
		"stroke", "stroke-width", "stroke-opacity", "stroke-dasharray", "stroke-dashoffset",
		"stroke-linecap", "stroke-linejoin", "stroke-miterlimit",
		"fill", "fill-opacity",
	}, siImageDropAttrs()...)

	set := [][2]string{{"d", pathData}, {"fill", ref}, {"stroke", "none"}}
	if stroke.opaque != "" {
		set = append(set, [2]string{"fill-opacity", stroke.opaque})
	}

	return sbEmitTag("path", attrs, drop, drop, set)
}
