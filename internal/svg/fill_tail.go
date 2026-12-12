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
	ftailPointCells = 16
	ftailGradPrefix = "ft-tail-"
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
func EmulateSVGFilterInterpStyleFirst(data []byte) []byte {
	if !bytesContainsFold(data, []byte("color-interpolation-filters")) {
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
		if isClose || rawName == "" {
			pos = end + 1

			continue
		}

		replacement, rewritten := ftailInterpStyleTag(rawName, attrs, selfClose)
		if !rewritten {
			pos = end + 1

			continue
		}

		if !changed {
			out.Grow(len(data) + 64)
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

func ftailInterpStyleTag(rawName string, attrs []emulateAttr, selfClose bool) (string, bool) {
	lower := strings.ToLower(rawName)
	if lower != "filter" && !strings.HasPrefix(lower, "fe") {
		return "", false
	}

	styleText, hasStyle := emulateGetAttr101(attrs, "style")
	if !hasStyle {
		return "", false
	}

	styleValue := strings.TrimSpace(emulateStyleProp101(styleText, "color-interpolation-filters"))
	if styleValue == "" {
		return "", false
	}

	if strings.HasSuffix(strings.ToLower(styleValue), "!important") {
		styleValue = strings.TrimSpace(styleValue[:len(styleValue)-len("!important")])
	}

	attrValue, hasAttr := emulateGetAttr101(attrs, "color-interpolation-filters")
	if !hasAttr || strings.EqualFold(strings.TrimSpace(attrValue), styleValue) {
		// No attribute to override: ftFirstOf already falls
		// through to the style declaration.
		return "", false
	}

	var b strings.Builder

	b.WriteByte('<')
	b.WriteString(rawName)

	for _, attr := range attrs {
		low := strings.ToLower(attr.name)

		if low == "color-interpolation-filters" {
			continue
		}

		value := attr.value

		if low == "style" {
			value = sbStripStyle(value, []string{"color-interpolation-filters"})
			if value == "" {
				continue
			}
		}

		b.WriteString(" " + attr.name + "=\"" + strings.ReplaceAll(value, "\"", "&quot;") + "\"")
	}

	b.WriteString(" color-interpolation-filters=\"" + strings.ReplaceAll(styleValue, "\"", "&quot;") + "\"")

	if selfClose {
		b.WriteString("/>")
	} else {
		b.WriteByte('>')
	}

	return b.String(), true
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

		end, ok := ftTagEnd(data, start)
		if !ok {
			break
		}

		name, attrs, selfClose := ftParseTag(data, start, end)

		if name == "svg" && rootScale == 0 {
			rootScale = ftRootScale(ftAttrMap(attrs))
		}

		replaced, ok := ftailPointShape(name, attrs, selfClose, floods, rootScale)
		if !ok {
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

func ftailPointShape(name string, attrs []ftAttr, selfClose bool,
	floods map[string]FilterFlood, rootScale float64) (string, bool) {
	if !selfClose {
		return "", false
	}

	switch name {
	case "rect", "circle", "ellipse":
	default:
		return "", false
	}

	index := ftAttrMap(attrs)

	ref := strings.TrimSpace(index["filter"])
	if ref == "" {
		ref = strings.TrimSpace(ftStyleDecls(index["style"])["filter"])
	}

	id := ftPaintID(ref)
	if id == "" {
		return "", false
	}

	flood, found := floods[id]
	if !found || flood.Light == nil || !flood.Light.Point {
		return "", false
	}

	boxX, boxY, boxW, boxH, boxOK := ftFloodBox(name, index)
	if !boxOK {
		return "", false
	}

	regionX, regionY := boxX+flood.X*boxW, boxY+flood.Y*boxH
	regionW, regionH := flood.W*boxW, flood.H*boxH
	if regionW <= 0 || regionH <= 0 {
		return "", false
	}

	light := *flood.Light

	var b strings.Builder

	cellW := regionW / ftailPointCells
	cellH := regionH / ftailPointCells

	for row := range ftailPointCells {
		for col := range ftailPointCells {
			x := regionX + float64(col)*cellW
			y := regionY + float64(row)*cellH
			shade := light.ShadeAt(0, 0, x+cellW/2, y+cellH/2)
			ftWriteLitRect(&b, index, x, y, cellW, cellH, shade)
		}
	}

	// Rect outline bands: same center-based distant equivalent as
	// ftLitShape in filter_emulate.go, painted over the grid edges.
	unit := 1.0
	if rootScale > 0 {
		unit = 1 / rootScale
	}

	if name == "rect" && unit > 0 {
		centerX, centerY := boxX+boxW/2, boxY+boxH/2
		bandLight := light
		dx, dy := light.PointX-centerX, light.PointY-centerY
		bandLight.Point = false
		bandLight.Azimuth = math.Atan2(dy, dx) / ftDegToRad
		bandLight.Elevation = math.Atan2(light.PointZ, math.Hypot(dx, dy)) / ftDegToRad

		left, right := boxX-unit, boxX+boxW-unit
		top, bottom := boxY-unit, boxY+boxH-unit
		spanX, spanY := boxW-unit, boxH-unit

		if spanX > 0 && spanY > 0 {
			band := ftLightBandPx * unit
			ftWriteLitRect(&b, index, left, top+band, band, spanY-unit, bandLight.ShadeAt(1, 0, centerX, centerY))
			ftWriteLitRect(&b, index, right, top+band, band, spanY-unit, bandLight.ShadeAt(-1, 0, centerX, centerY))
			ftWriteLitRect(&b, index, left+band, top, spanX-unit, band, bandLight.ShadeAt(0, 1, centerX, centerY))
			ftWriteLitRect(&b, index, left+band, bottom, spanX-unit, band, bandLight.ShadeAt(0, -1, centerX, centerY))
		}
	}

	return b.String(), true
}

// EmulateSVGFillTilesTail rewrites circle, ellipse and polygon shapes
// and rounded or stroked rects whose fill paint is tiled by fill-origin,
// fill-position, fill-repeat or fill-size into one settled-area piece
// per tile. Plain rects stay with EmulateSVGFillTiles. It returns data
// unchanged when no shape qualifies.
func EmulateSVGFillTilesTail(data []byte) []byte {
	if !bytesContainsFold(data, []byte("fill-repeat")) && !bytesContainsFold(data, []byte("fill-size")) &&
		!bytesContainsFold(data, []byte("fill-position")) && !bytesContainsFold(data, []byte("fill-origin")) {
		return data
	}

	grads := ftCollectGradients(data)
	if len(grads) == 0 {
		return data
	}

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
		if isClose || !selfClose || rawName == "" {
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

// ftailRewriteSafe rewrites one tail shape, turning a canvas panic
// into a skipped shape.
func ftailRewriteSafe(rawName string, attrs []emulateAttr,
	grads map[string]*ftGradient, next int) (out string, usedNext int, ok bool) {
	defer func() {
		if recover() != nil {
			out, usedNext, ok = "", next, false
		}
	}()

	lower := strings.ToLower(rawName)

	switch lower {
	case "rect", "circle", "ellipse", "polygon":
	default:
		return "", next, false
	}

	if strokeAlignRaw(attrs, "clip-path") != "" || strokeAlignRaw(attrs, "paint-order") != "" {
		return "", next, false
	}

	for _, marker := range []string{"marker-start", "marker-mid", "marker-end"} {
		if strokeAlignRaw(attrs, marker) != "" {
			return "", next, false
		}
	}

	index := strokeAlignAttrMap(attrs)
	stroke := strokeAlignReadStroke(attrs)

	if lower == "rect" {
		rounded := strokeAlignNum(index, "rx") != 0 || strokeAlignNum(index, "ry") != 0
		if !rounded && !stroke.visible() {
			// A plain unstroked rect is EmulateSVGFillTiles' case.
			return "", next, false
		}
	}

	spec := ftailTileSpec(attrs)
	if !spec.Active() {
		return "", next, false
	}

	paint := strokeAlignPaintToken(strokeAlignRaw(attrs, "fill"))
	if paint == "" || strings.EqualFold(paint, "none") {
		paint = strokeAlignPaintToken(strokeAlignRaw(attrs, "fill-image"))
	}

	if paint == "" || strings.EqualFold(paint, "none") ||
		strings.HasPrefix(strings.ToLower(paint), "context-") {
		return "", next, false
	}

	id := ftPaintID(paint)
	if id == "" {
		return "", next, false
	}

	grad := grads[id]
	if grad == nil || len(grad.stops) == 0 {
		return "", next, false
	}

	shape := strokeAlignShape(lower, attrs)
	if shape == nil || shape.Empty() {
		return "", next, false
	}

	rule := canvas.NonZero
	if emulateEvenOdd101(attrs) {
		rule = canvas.EvenOdd
	}

	area := strokeAlignSafe(func() *canvas.Path { return shape.Settle(rule) })
	if area == nil || area.Empty() {
		return "", next, false
	}

	bounds := ftailTileRectOf(shape.Bounds())
	if bounds.W() <= ftTileEpsilon || bounds.H() <= ftTileEpsilon {
		return "", next, false
	}

	placeBox, okPlace := FillBreakPlacement(spec.Break, []TileRect{bounds}, 0)
	if !okPlace {
		return "", next, false
	}

	originBox := FillOriginBox(spec.Origin, placeBox, stroke.width)

	rects, okTiles := TileRects(spec, originBox, bounds, NaturalTileSize{})
	if !okTiles || len(rects) == 0 {
		return "", next, false
	}

	if len(rects) == 1 && ftSameRect(rects[0], bounds) {
		return "", next, false
	}

	fillOpacity := strokeAlignRaw(attrs, "fill-opacity")

	var pieces strings.Builder

	wrote := false

	for _, tile := range rects {
		tile := tile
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

	var text strings.Builder

	text.WriteString(pieces.String())

	if stroke.visible() {
		// Repaint the outline over the tiled fill: the authored tag
		// without its fill paint or tiling properties.
		text.WriteString(sbEmitTag(rawName, attrs, ftailBaseDrop(), ftailBaseDrop(),
			[][2]string{{"fill", "none"}}))
	}

	return text.String(), next, true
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

func ftailPieceTag(attrs []emulateAttr, d, ref, fillOpacity string) string {
	drop := []string{
		"id", "pathlength", "vector-effect", "paint-order", "fill-rule",
		"d", "points", "x", "y", "width", "height", "rx", "ry", "cx", "cy", "r",
		"stroke", "stroke-width", "stroke-opacity", "stroke-dasharray", "stroke-dashoffset",
		"stroke-linecap", "stroke-linejoin", "stroke-miterlimit",
		"fill", "fill-opacity", "fill-image",
		"fill-origin", "fill-position", "fill-repeat", "fill-size", "fill-break",
		"marker-start", "marker-mid", "marker-end",
	}

	set := [][2]string{{"d", d}, {"fill", ref}, {"stroke", "none"}}
	if fillOpacity != "" {
		set = append(set, [2]string{"fill-opacity", fillOpacity})
	}

	return sbEmitTag("path", attrs, drop, drop, set)
}

// ftailMapGradient is ftMapGradient from paint_tile.go with this
// file's own id prefix, so tail copies never collide with plain-rect
// tile copies in the same document. Coordinates convert tile
// fractions to piece fractions exactly as upstream mapGradient does
// (paint_ext_tile.go:205-218).
func ftailMapGradient(grad *ftGradient, tile, piece TileRect, next int) (string, string, bool) {
	if piece.W() <= ftTileEpsilon || piece.H() <= ftTileEpsilon {
		return "", "", false
	}

	pctX := func(f float64) string {
		return strconv.FormatFloat((tile.X0+f*tile.W()-piece.X0)/piece.W()*100, 'g', 8, 64) + "%"
	}
	pctY := func(f float64) string {
		return strconv.FormatFloat((tile.Y0+f*tile.H()-piece.Y0)/piece.H()*100, 'g', 8, 64) + "%"
	}
	pctR := func(f float64) string {
		return strconv.FormatFloat(f*math.Max(tile.W(), tile.H())/math.Max(piece.W(), piece.H())*100, 'g', 8, 64) + "%"
	}

	id := ftailGradPrefix + strconv.Itoa(next)

	var head, tail string

	if grad.radial {
		cx, okCx := ftPercentCoord(grad.attrs["cx"], 0.5)
		cy, okCy := ftPercentCoord(grad.attrs["cy"], 0.5)
		rad, okR := ftPercentCoord(grad.attrs["r"], 0.5)
		fx, okFx := ftPercentCoord(grad.attrs["fx"], cx)
		fy, okFy := ftPercentCoord(grad.attrs["fy"], cy)
		fr, okFr := ftPercentCoord(grad.attrs["fr"], 0)

		if !(okCx && okCy && okR && okFx && okFy && okFr) {
			return "", "", false
		}

		head = `<radialGradient id="` + id + `" cx="` + pctX(cx) + `" cy="` + pctY(cy) + `" r="` + pctR(rad) +
			`" fx="` + pctX(fx) + `" fy="` + pctY(fy) + `" fr="` + pctR(fr) + `">`
		tail = "</radialGradient>"
	} else {
		x1, ok1 := ftPercentCoord(grad.attrs["x1"], 0)
		y1, ok2 := ftPercentCoord(grad.attrs["y1"], 0)
		x2, ok3 := ftPercentCoord(grad.attrs["x2"], 1)
		y2, ok4 := ftPercentCoord(grad.attrs["y2"], 0)

		if !(ok1 && ok2 && ok3 && ok4) {
			return "", "", false
		}

		head = `<linearGradient id="` + id + `" x1="` + pctX(x1) + `" y1="` + pctY(y1) +
			`" x2="` + pctX(x2) + `" y2="` + pctY(y2) + `">`
		tail = "</linearGradient>"
	}

	return "<defs>" + head + strings.Join(grad.stops, "") + tail + "</defs>", "url(#" + id + ")", true
}
