package svg

import (
	"bytes"
	"math"
	"strconv"
	"strings"

	"github.com/tdewolff/canvas"
)

// Phase 101.3 tail consumers: fill-image tiling for non-plain shapes and
// point-light falloff for feDiffuseLighting.
//
// Fill-image (101.3.6): upstream blinkless tiles a url(#id) gradient fill
// by cutting the settled shape area (or stroke outline) into one piece
// per tile and mapping a gradient copy onto each piece
// (internal/svg/paint_ext_tile.go:48-60 origin box, :67-84 tile layout,
// :205-264 mapGradient; internal/svg/paint_ext_emit.go:153-187 tile
// pieces, :202-226 fill pieces). The settled area comes from
// paintExtShape (internal/svg/paint_ext_emulate.go:244-267: rect, circle,
// ellipse, line, polyline, polygon, path). Locally EmulateSVGFillTiles
// (paint_tile.go) covers only a plain rect with no stroke and no rounded
// corners. This file is the same cut for circle, ellipse, polygon,
// rounded rects and stroked rects, reusing strokeAlignShape (the local
// paintExtShape twin in stroke_align.go) and TileRects/FillOriginBox
// from paint_tile.go. A stroked shape re-emits its outline tag with
// fill="none" after the pieces so the stroke still paints over the
// tiled fill. Limits, each leaving the authored tag: clip-path,
// paint-order or a marker on the tag; a non-url paint or a missing,
// href-chain or userSpaceOnUse gradient; an inactive or malformed
// tiling spec (TileRects refuses); more than ftMaxTiles tiles; a shape
// strokeAlignShape cannot build (bad points, non-positive radii).
// Rounded rects use one circular radius (strokeAlignRectPath), so a
// rect with rx != ry is approximated. match-parent has no parent box
// at this stage and degrades to the fill box, exactly like upstream
// paintExtOriginBox (paint_ext_tile.go:52-55): only stroke-box and
// border-box grow the box.
//
// Lighting-color (101.3.15): upstream blinkless does not paint point
// lights at all (internal/svg/lighting_emulate.go:21-24 covered list,
// :44-47 distant only). Locally EmulateSVGFilters already extends that
// with one center sample (filter_emulate.go ShadeAt). This file
// replaces that flat sample for point lights with a bounded grid over
// the filter region: each cell is shaded with ShadeAt(0, 0, cellX,
// cellY), the flat-interior normal (0,0,1) against the per-point light
// direction, which is the spec diffuse term and gives real falloff
// across the region. Distant lights and floods keep the existing
// EmulateSVGFilters path. Rect outline bands keep the center-based
// distant equivalent ftLitShape already used. The grid is 16 by 16
// cells per shape at most; a zero or negative region leaves the shape
// to EmulateSVGFilters.

const (
	ftailPointCells  = 16
	ftailGradPrefix  = "ft-tail-"
	ftailStyleName   = "style"
	ftailFilterName  = "filter"
	ftailSVGTag      = "svg"
	ftailCIFAttr     = "color-interpolation-filters"
	ftailImportant   = "!important"
	ftailRectTag     = "rect"
	ftailCircleTag   = "circle"
	ftailEllipseTag  = "ellipse"
	ftailPolygonTag  = "polygon"
	ftailFillAttr    = "fill"
	ftailFillNone    = "none"
	ftailStrokeAttr  = "stroke"
	ftailFillOpacity = "fill-opacity"
)

// EmulateSVGFilterInterpStyleFirst restores upstream
// color-interpolation-filters precedence on filter elements and
// primitives: the style declaration wins over the presentation
// attribute on the same element (upstream interpolationOf,
// internal/svg/lighting_emulate.go:82-96). Locally ftFirstOf in
// filter_emulate.go reads the attribute first, which only matters
// for a standalone SVG that reaches Rasterize without the layout
// serializer resolving style into one attribute (the serializer
// drops style attributes and bakes the resolved winner, so the PDF
// path already sees a single value). When both are present and
// differ, the attribute is rewritten to the style value and the
// style declaration is dropped. Primitive-over-filter fallback
// already matches upstream in ftInterpolationOf. Call this before
// EmulateSVGFilters and EmulateSVGPointLightFalloff.
func ftailInterpTagSkippable(rawName string, isClose bool) bool {
	return isClose || rawName == ""
}

func EmulateSVGFilterInterpStyleFirst(data []byte) []byte {
	if !bytesContainsFold(data, []byte(ftailCIFAttr)) {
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
		if ftailInterpTagSkippable(rawName, isClose) {
			pos = end + 1

			continue
		}

		replacement, rewritten := ftailInterpStyleTag(rawName, attrs, selfClose)
		if !rewritten {
			pos = end + 1

			continue
		}

		if !changed {
			out.Grow(len(data) + ftBufferGrowSlack)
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

func ftailStripImportant(value string) string {
	if !strings.HasSuffix(strings.ToLower(value), ftailImportant) {
		return value
	}

	return strings.TrimSpace(value[:len(value)-len(ftailImportant)])
}

func ftailBuildInterpTag(rawName string, attrs []emulateAttr, styleValue string, selfClose bool) string {
	var builder strings.Builder

	builder.WriteByte('<')
	builder.WriteString(rawName)

	for _, attr := range attrs {
		attrLower := strings.ToLower(attr.name)

		if attrLower == ftailCIFAttr {
			continue
		}

		attrValue := attr.value

		if attrLower == ftailStyleName {
			attrValue = sbStripStyle(attrValue, []string{ftailCIFAttr})
			if attrValue == "" {
				continue
			}
		}

		builder.WriteString(" " + attr.name + "=\"" + strings.ReplaceAll(attrValue, "\"", "&quot;") + "\"")
	}

	builder.WriteString(" " + ftailCIFAttr + "=\"" + strings.ReplaceAll(styleValue, "\"", "&quot;") + "\"")

	if selfClose {
		builder.WriteString("/>")
	} else {
		builder.WriteByte('>')
	}

	return builder.String()
}

func ftailInterpStyleTag(rawName string, attrs []emulateAttr, selfClose bool) (string, bool) {
	lower := strings.ToLower(rawName)
	if lower != ftailFilterName && !strings.HasPrefix(lower, "fe") {
		return "", false
	}

	styleText, hasStyle := emulateGetAttr101(attrs, ftailStyleName)
	if !hasStyle {
		return "", false
	}

	styleValue := strings.TrimSpace(emulateStyleProp101(styleText, ftailCIFAttr))
	if styleValue == "" {
		return "", false
	}

	styleValue = ftailStripImportant(styleValue)

	attrValue, hasAttr := emulateGetAttr101(attrs, ftailCIFAttr)
	if !hasAttr || strings.EqualFold(strings.TrimSpace(attrValue), styleValue) {
		// No attribute to override: ftFirstOf already falls
		// through to the style declaration.
		return "", false
	}

	return ftailBuildInterpTag(rawName, attrs, styleValue, selfClose), true
}

// EmulateSVGPointLightFalloff rewrites rect, circle and ellipse shapes
// whose filter is one feDiffuseLighting with one fePointLight into a
// grid of flat rects shaded per cell center. It returns data unchanged
// when no point-light filter is present; call it before
// EmulateSVGFilters so distant and flood filters keep their existing
// rewrite.
func EmulateSVGPointLightFalloff(data []byte) []byte {
	if !bytesContainsFold(data, []byte("fepointlight")) {
		return data
	}

	floods := CollectFilterFloods(data)
	if len(floods) == 0 {
		return data
	}

	var out bytes.Buffer

	flush, pos, tags := 0, 0, 0
	changed := false
	rootScale := 0.0

	for pos < len(data) {
		tags++
		if tags > ftMaxTags {
			return data
		}

		rel := bytes.IndexByte(data[pos:], '<')
		if rel < 0 {
			break
		}

		start := pos + rel

		end, tagOK := ftTagEnd(data, start)
		if !tagOK {
			break
		}

		name, attrs, selfClose := ftParseTag(data, start, end)

		rootScale = ftailUpdateRootScale(name, attrs, rootScale)

		replaced, shapeOK := ftailPointShape(name, attrs, selfClose, floods, rootScale)
		if !shapeOK {
			pos = end + 1

			continue
		}

		changed = true

		out.Write(data[flush:start])
		out.WriteString(replaced)

		flush = end + 1
		pos = flush
	}

	if !changed {
		return data
	}

	out.Write(data[flush:])

	return out.Bytes()
}

func ftailUpdateRootScale(name string, attrs []ftAttr, rootScale float64) float64 {
	if name != ftailSVGTag || rootScale != 0 {
		return rootScale
	}

	return ftRootScale(ftAttrMap(attrs))
}

type ftailPointInput struct {
	index map[string]string
	flood FilterFlood
	boxX  float64
	boxY  float64
	boxW  float64
	boxH  float64
}

func ftailResolvePointLight(name string, attrs []ftAttr,
	floods map[string]FilterFlood) (ftailPointInput, bool) {
	var emptyInput ftailPointInput

	switch name {
	case ftailRectTag, ftailCircleTag, ftailEllipseTag:
	default:
		return emptyInput, false
	}

	index := ftAttrMap(attrs)

	ref := strings.TrimSpace(index[ftailFilterName])
	if ref == "" {
		ref = strings.TrimSpace(ftStyleDecls(index[ftailStyleName])[ftailFilterName])
	}

	paintID := ftPaintID(ref)
	if paintID == "" {
		return emptyInput, false
	}

	flood, found := floods[paintID]
	if !found || flood.Light == nil || !flood.Light.Point {
		return emptyInput, false
	}

	boxX, boxY, boxW, boxH, boxOK := ftFloodBox(name, index)
	if !boxOK {
		return emptyInput, false
	}

	return ftailPointInput{index: index, flood: flood, boxX: boxX, boxY: boxY, boxW: boxW, boxH: boxH}, true
}

func ftailWritePointGrid(builder *strings.Builder, light EmulatedLighting,
	index map[string]string, regionX, regionY, regionW, regionH float64) {
	cellW := regionW / ftailPointCells
	cellH := regionH / ftailPointCells

	for row := range ftailPointCells {
		for col := range ftailPointCells {
			cellX := regionX + float64(col)*cellW
			cellY := regionY + float64(row)*cellH
			shade := light.ShadeAt(0, 0, cellX+cellW/ftTwoF, cellY+cellH/ftTwoF)
			ftWriteLitRect(builder, index, cellX, cellY, cellW, cellH, shade)
		}
	}
}

func ftailWritePointBands(builder *strings.Builder, name string, light EmulatedLighting,
	index map[string]string, input ftailPointInput, unit float64) {
	if name != ftailRectTag || unit <= 0 {
		return
	}

	centerX, centerY := input.boxX+input.boxW/ftTwoF, input.boxY+input.boxH/ftTwoF
	bandLight := light
	dx, dy := light.PointX-centerX, light.PointY-centerY
	bandLight.Point = false
	bandLight.Azimuth = math.Atan2(dy, dx) / ftDegToRad
	bandLight.Elevation = math.Atan2(light.PointZ, math.Hypot(dx, dy)) / ftDegToRad

	left, right := input.boxX-unit, input.boxX+input.boxW-unit
	top, bottom := input.boxY-unit, input.boxY+input.boxH-unit
	spanX, spanY := input.boxW-unit, input.boxH-unit

	if spanX > 0 && spanY > 0 {
		band := ftLightBandPx * unit
		ftWriteLitRect(builder, index, left, top+band, band, spanY-unit, bandLight.ShadeAt(1, 0, centerX, centerY))
		ftWriteLitRect(builder, index, right, top+band, band, spanY-unit, bandLight.ShadeAt(-1, 0, centerX, centerY))
		ftWriteLitRect(builder, index, left+band, top, spanX-unit, band, bandLight.ShadeAt(0, 1, centerX, centerY))
		ftWriteLitRect(builder, index, left+band, bottom, spanX-unit, band, bandLight.ShadeAt(0, -1, centerX, centerY))
	}
}

func ftailPointShape(name string, attrs []ftAttr, selfClose bool,
	floods map[string]FilterFlood, rootScale float64) (string, bool) {
	if !selfClose {
		return "", false
	}

	input, resolvedOK := ftailResolvePointLight(name, attrs, floods)
	if !resolvedOK {
		return "", false
	}

	regionX, regionY := input.boxX+input.flood.X*input.boxW, input.boxY+input.flood.Y*input.boxH
	regionW, regionH := input.flood.W*input.boxW, input.flood.H*input.boxH

	if regionW <= 0 || regionH <= 0 {
		return "", false
	}

	light := *input.flood.Light

	var builder strings.Builder

	ftailWritePointGrid(&builder, light, input.index, regionX, regionY, regionW, regionH)

	// Rect outline bands: same center-based distant equivalent as
	// ftLitShape in filter_emulate.go, painted over the grid edges.
	unit := 1.0
	if rootScale > 0 {
		unit = 1 / rootScale
	}

	ftailWritePointBands(&builder, name, light, input.index, input, unit)

	return builder.String(), true
}

// EmulateSVGFillTilesTail rewrites circle, ellipse and polygon shapes
// and rounded or stroked rects whose fill paint is tiled by fill-origin,
// fill-position, fill-repeat or fill-size into one settled-area piece
// per tile. Plain rects stay with EmulateSVGFillTiles. It returns data
// unchanged when no shape qualifies.
func ftailTailGradients(data []byte) (map[string]*ftGradient, bool) {
	if !ftFillTilesMayRewrite(data) {
		return nil, false
	}

	grads := ftCollectGradients(data)
	if len(grads) == 0 {
		return nil, false
	}

	return grads, true
}

func ftailTailTagSkippable(rawName string, selfClose, isClose bool) bool {
	return isClose || !selfClose || rawName == ""
}

func EmulateSVGFillTilesTail(data []byte) []byte {
	grads, setupOK := ftailTailGradients(data)
	if !setupOK {
		return data
	}

	return ftailFillTilesTailLoop(data, grads)
}

func ftailFillTilesTailLoop(data []byte, grads map[string]*ftGradient) []byte {
	var out bytes.Buffer

	flush, pos, tags := 0, 0, 0
	changed := false
	next := 0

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
		if ftailTailTagSkippable(rawName, selfClose, isClose) {
			pos = end + 1

			continue
		}

		replacement, usedNext, rewritten := ftailRewriteSafe(rawName, attrs, grads, next)
		if !rewritten {
			pos = end + 1

			continue
		}

		next = usedNext

		if !changed {
			out.Grow(len(data) + len(data)/4 + ftBufferGrowSlack)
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

func ftailIsTailShape(lower string) bool {
	switch lower {
	case ftailRectTag, ftailCircleTag, ftailEllipseTag, ftailPolygonTag:
		return true
	default:
		return false
	}
}

func ftailHasClipOrPaintOrder(attrs []emulateAttr) bool {
	return strokeAlignRaw(attrs, "clip-path") != "" || strokeAlignRaw(attrs, "paint-order") != ""
}

// ftailRewriteSafe rewrites one tail shape, turning a canvas panic
// into a skipped shape.
func ftailRewriteSafe(rawName string, attrs []emulateAttr,
	grads map[string]*ftGradient, next int) (string, int, bool) {
	return ftailRewriteSafeInner(rawName, attrs, grads, next)
}

//nolint:nonamedreturns // defer-recover must override the result values
func ftailRewriteSafeInner(rawName string, attrs []emulateAttr,
	grads map[string]*ftGradient, next int) (out string, usedNext int, ok bool) {
	defer func() {
		if recover() != nil {
			out, usedNext, ok = "", next, false
		}
	}()

	lower := strings.ToLower(rawName)

	if !ftailIsTailShape(lower) {
		return "", next, false
	}

	if ftailHasClipOrPaintOrder(attrs) {
		return "", next, false
	}

	if ftailHasMarkerAttrs(attrs) {
		return "", next, false
	}

	index := strokeAlignAttrMap(attrs)
	stroke := strokeAlignReadStroke(attrs)

	if ftailIsPlainRect(lower, index, stroke) {
		// A plain unstroked rect is EmulateSVGFillTiles' case.
		return "", next, false
	}

	spec, grad, specGradOK := ftailResolveTailSpecAndGradient(attrs, grads)
	if !specGradOK {
		return "", next, false
	}

	area, rects, rectsOK := ftailTileRectsForShape(lower, attrs, spec, stroke.width)
	if !rectsOK {
		return "", next, false
	}

	fillOpacity := strokeAlignRaw(attrs, ftailFillOpacity)

	piecesText, usedNext, wrote := ftailWriteTilePieces(attrs, grad, area, rects, fillOpacity, next)
	next = usedNext

	if !wrote {
		return "", next, false
	}

	var text strings.Builder

	text.WriteString(piecesText)

	if stroke.visible() {
		// Repaint the outline over the tiled fill: the authored tag
		// without its fill paint or tiling properties.
		text.WriteString(sbEmitTag(rawName, attrs, ftailBaseDrop(), ftailBaseDrop(),
			[][2]string{{ftailFillAttr, ftailFillNone}}))
	}

	return text.String(), next, true
}

func ftailHasMarkerAttrs(attrs []emulateAttr) bool {
	for _, marker := range []string{"marker-start", "marker-mid", "marker-end"} {
		if strokeAlignRaw(attrs, marker) != "" {
			return true
		}
	}

	return false
}

func ftailIsPlainRect(lower string, index map[string]string, stroke strokeAlignStroke) bool {
	if lower != ftailRectTag {
		return false
	}

	rounded := strokeAlignNum(index, "rx") != 0 || strokeAlignNum(index, "ry") != 0

	return !rounded && !stroke.visible()
}

func ftailResolveTailSpecAndGradient(attrs []emulateAttr,
	grads map[string]*ftGradient) (FillTileSpec, *ftGradient, bool) {
	emptySpec := FillTileSpec{Origin: "", Repeat: "", Size: "", Position: "", Break: ""}

	spec := ftailTileSpec(attrs)
	if !spec.Active() {
		return emptySpec, nil, false
	}

	grad, gradOK := ftailResolveTileGradient(attrs, grads)
	if !gradOK {
		return emptySpec, nil, false
	}

	return spec, grad, true
}

func ftailResolveTileGradient(attrs []emulateAttr,
	grads map[string]*ftGradient) (*ftGradient, bool) {
	paint := strokeAlignPaintToken(strokeAlignRaw(attrs, ftailFillAttr))
	if paint == "" || strings.EqualFold(paint, ftailFillNone) {
		paint = strokeAlignPaintToken(strokeAlignRaw(attrs, "fill-image"))
	}

	if paint == "" || strings.EqualFold(paint, ftailFillNone) ||
		strings.HasPrefix(strings.ToLower(paint), "context-") {
		return nil, false
	}

	paintID := ftPaintID(paint)
	if paintID == "" {
		return nil, false
	}

	grad := grads[paintID]
	if grad == nil || len(grad.stops) == 0 {
		return nil, false
	}

	return grad, true
}

func ftailSettledTileArea(lower string, attrs []emulateAttr) (*canvas.Path, *canvas.Path, bool) {
	shape := strokeAlignShape(lower, attrs)
	if shape == nil || shape.Empty() {
		return nil, nil, false
	}

	rule := canvas.NonZero
	if emulateEvenOdd101(attrs) {
		rule = canvas.EvenOdd
	}

	area := strokeAlignSafe(func() *canvas.Path { return shape.Settle(rule) })
	if area == nil || area.Empty() {
		return nil, nil, false
	}

	return shape, area, true
}

func ftailTileRectsForShape(lower string, attrs []emulateAttr,
	spec FillTileSpec, strokeWidth float64) (*canvas.Path, []TileRect, bool) {
	shape, area, settledOK := ftailSettledTileArea(lower, attrs)
	if !settledOK {
		return nil, nil, false
	}

	bounds := ftailTileRectOf(shape.Bounds())
	if bounds.W() <= ftTileEpsilon || bounds.H() <= ftTileEpsilon {
		return nil, nil, false
	}

	placeBox, placementOK := FillBreakPlacement(spec.Break, []TileRect{bounds}, 0)
	if !placementOK {
		return nil, nil, false
	}

	originBox := FillOriginBox(spec.Origin, placeBox, strokeWidth)

	rects, tilesOK := TileRects(spec, originBox, bounds, NaturalTileSize{W: 0, H: 0})
	if !tilesOK || len(rects) == 0 {
		return nil, nil, false
	}

	if len(rects) == 1 && ftSameRect(rects[0], bounds) {
		return nil, nil, false
	}

	return area, rects, true
}

func ftailWriteTilePieces(attrs []emulateAttr, grad *ftGradient, area *canvas.Path,
	rects []TileRect, fillOpacity string, next int) (string, int, bool) {
	var pieces strings.Builder

	wrote := false

	for _, tile := range rects {
		piece := strokeAlignSafe(func() *canvas.Path {
			return area.And(canvas.Rectangle(tile.W(), tile.H()).Translate(tile.X0, tile.Y0))
		})

		if piece == nil || piece.Empty() {
			continue
		}

		next++

		defs, ref, mapped := ftailMapGradient(grad, tile, ftailTileRectOf(piece.FastBounds()), next)

		if !mapped {
			continue
		}

		pieces.WriteString(defs)
		pieces.WriteString(ftailPieceTag(attrs, piece.ToSVG(), ref, fillOpacity))

		wrote = true
	}

	if !wrote {
		return "", next, false
	}

	return pieces.String(), next, true
}

func ftailTileSpec(attrs []emulateAttr) FillTileSpec {
	first := func(name string) string {
		value, _, _ := strings.Cut(strokeAlignRaw(attrs, name), ",")

		return strings.ToLower(strings.TrimSpace(value))
	}

	return FillTileSpec{
		Origin:   first("fill-origin"),
		Repeat:   first("fill-repeat"),
		Size:     first("fill-size"),
		Position: first("fill-position"),
		Break:    first("fill-break"),
	}
}

func ftailTileRectOf(rect canvas.Rect) TileRect {
	return TileRect{X0: rect.X0, Y0: rect.Y0, X1: rect.X1, Y1: rect.Y1}
}

func ftailBaseDrop() []string {
	return []string{
		"fill", "fill-image", "fill-origin", "fill-position",
		"fill-repeat", "fill-size", "fill-break",
	}
}

func ftailPieceTag(attrs []emulateAttr, pathData, ref, fillOpacity string) string {
	drop := []string{
		"id", "pathlength", "vector-effect", "paint-order", "fill-rule",
		"d", "points", "x", "y", "width", "height", "rx", "ry", "cx", "cy", "r",
		"stroke", "stroke-width", "stroke-opacity", "stroke-dasharray", "stroke-dashoffset",
		"stroke-linecap", "stroke-linejoin", "stroke-miterlimit",
		"fill", "fill-opacity", "fill-image",
		"fill-origin", "fill-position", "fill-repeat", "fill-size", "fill-break",
		"marker-start", "marker-mid", "marker-end",
	}

	set := [][2]string{{"d", pathData}, {ftailFillAttr, ref}, {ftailStrokeAttr, ftailFillNone}}
	if fillOpacity != "" {
		set = append(set, [2]string{ftailFillOpacity, fillOpacity})
	}

	return sbEmitTag("path", attrs, drop, drop, set)
}

// ftailMapGradient is ftMapGradient from paint_tile.go with this
// file's own id prefix, so tail copies never collide with plain-rect
// tile copies in the same document. Coordinates convert tile
// fractions to piece fractions exactly as upstream mapGradient does
// (paint_ext_tile.go:205-218).
func ftailMapGradient(grad *ftGradient, tile, piece TileRect, next int) (string, string, bool) {
	return ftMapGradientWithID(grad, tile, piece, ftailGradPrefix+strconv.Itoa(next))
}
