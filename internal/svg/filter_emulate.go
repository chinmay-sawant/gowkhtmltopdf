package svg

import (
	"bytes"
	"math"
	"strconv"
	"strings"
)

// Emulation for single-primitive SVG filters that tdewolff/canvas cannot
// paint: one feFlood, and one feDiffuseLighting with a distant or point
// light. The canvas parser has no filter graph, so a shape that references
// such a filter is rewritten before parsing into flat rects: the filter
// region filled with the flood color, or with the lit color for the shape
// center plus, for a distant light on a rect, the one-pixel outline bands
// where the surface normal tilts. This follows upstream blinkless
// internal/svg/present.go (flood handling) and lighting_emulate.go, with
// two bounded extensions: a trailing feComposite operator="in" against
// SourceGraphic still reduces, and fePointLight gets the center-sample
// color (upstream leaves point and spot lights unpainted).
//
// Not covered: feSpecularLighting, spot lights, filters with any other
// primitive, shapes other than rect, circle and ellipse, and groups.
// Filter work is bounded by the collected regions and ftMaxTags; no
// per-pixel maps are built.

const (
	ftMaxTags     = 100000
	ftDefaultSpan = 1.2
	ftPercentDiv  = 100
	ftTwoF        = 2.0
	ftLightBandPx = 2 // outline band width, in device pixels (upstream lightBand)
	ftDegToRad    = math.Pi / 180
	ftSRGBLimit   = 0.0031308
	ftSRGBSlope   = 12.92
	ftSRGBOffset  = 0.055
	ftSRGBScale   = 1.055
	ftSRGBGamma   = 2.4
	ftChannelMax  = 255.0
	ftZeroSnap    = 1e-9
)

// EmulatedLighting is one feDiffuseLighting with its light, in the units
// the spec formulas read. Color holds lighting-color as sRGB fractions.
type EmulatedLighting struct {
	SurfaceScale float64
	Diffuse      float64
	Azimuth      float64 // degrees, distant light only
	Elevation    float64 // degrees, distant light only
	Point        bool
	PointX       float64
	PointY       float64
	PointZ       float64
	Color        [3]float64
	Linear       bool
}

// ShadeAt returns the lit color at a point whose alpha gradient is
// (gradX, gradY) pixels per user unit. (0, 0) is the flat interior. A point
// light is sampled from (sampleX, sampleY) in filter primitive
// coordinates, so callers pass the shape center there; a distant light
// ignores the sample point.
func (l EmulatedLighting) ShadeAt(gradX, gradY, sampleX, sampleY float64) [3]byte {
	var lightX, lightY, lightZ float64

	if l.Point {
		dx, dy, dz := l.PointX-sampleX, l.PointY-sampleY, l.PointZ
		length := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if length <= ftZeroSnap {
			return [3]byte{}
		}

		lightX, lightY, lightZ = dx/length, dy/length, dz/length
	} else {
		azimuth, elevation := l.Azimuth*ftDegToRad, l.Elevation*ftDegToRad
		flat := math.Cos(elevation)
		lightX, lightY, lightZ = math.Cos(azimuth)*flat, math.Sin(azimuth)*flat, math.Sin(elevation)
	}

	normX, normY := -l.SurfaceScale*gradX, -l.SurfaceScale*gradY
	length := math.Sqrt(normX*normX + normY*normY + 1)

	dot := math.Max((normX*lightX+normY*lightY+lightZ)/length, 0) * l.Diffuse

	var out [3]byte

	for channel, value := range l.Color {
		if l.Linear {
			value = ftSRGBToLinear(value)
		}

		value = math.Min(value*dot, 1)
		if l.Linear {
			value = ftLinearToSRGB(value)
		}

		out[channel] = byte(math.Round(value * ftChannelMax))
	}

	return out
}

func ftSRGBToLinear(value float64) float64 {
	if value <= 0.04045 {
		return value / ftSRGBSlope
	}

	return math.Pow((value+ftSRGBOffset)/ftSRGBScale, ftSRGBGamma)
}

func ftLinearToSRGB(value float64) float64 {
	if value <= ftSRGBLimit {
		return value * ftSRGBSlope
	}

	return ftSRGBScale*math.Pow(value, 1/ftSRGBGamma) - ftSRGBOffset
}

// FilterFlood is a filter that reduces to one flood fill or one lighting
// chain. X, Y, W and H are fractions of the referenced shape box; the
// defaults follow the spec region (-10%, -10%, 120%, 120%). Light is set
// for the lighting form, Color and Opacity for the flood form.
type FilterFlood struct {
	Color   string
	Opacity string
	X       float64
	Y       float64
	W       float64
	H       float64
	Light   *EmulatedLighting
}

// CollectFilterFloods indexes every filter in data that reduces to a
// single feFlood or a single feDiffuseLighting chain by filter id. Other
// filters are left alone; the canvas ignores them and the shape keeps its
// own paint.
func CollectFilterFloods(data []byte) map[string]FilterFlood {
	if !bytesContainsFold(data, []byte("feflood")) &&
		!bytesContainsFold(data, []byte("fediffuselighting")) {
		return nil
	}

	floods := map[string]FilterFlood{}

	var scan ftFilterScan

	pos, tags := 0, 0

	for pos < len(data) && tags < ftMaxTags {
		tags++

		rel := bytes.IndexByte(data[pos:], '<')
		if rel < 0 {
			break
		}

		start := pos + rel

		end, ok := ftTagEnd(data, start)
		if !ok {
			break
		}

		pos = end + 1

		if bytes.HasPrefix(data[start:], []byte("</")) {
			if scan.open && strings.EqualFold(strings.TrimSpace(string(data[start+2:end])), "filter") {
				scan.close(floods)
			}

			continue
		}

		name, attrs, selfClose := ftParseTag(data, start, end)
		scan.element(name, attrs, selfClose)
	}

	return floods
}

type ftFilterScan struct {
	open     bool
	id       string
	prims    []string
	composit []map[string]string // feComposite attrs, parallel to trailing prims
	flood    map[string]string
	diffuse  map[string]string
	light    map[string]string
	lightTag string
	filterAt map[string]string
	region   FilterFlood
}

func (s *ftFilterScan) begin(attrs []ftAttr) {
	index := ftAttrMap(attrs)
	s.open, s.id, s.prims, s.composit = true, index["id"], nil, nil
	s.flood, s.diffuse, s.light, s.lightTag = nil, nil, nil, ""
	s.filterAt = index
	s.region = FilterFlood{
		X: ftFraction(index["x"], -0.1), Y: ftFraction(index["y"], -0.1),
		W: ftFraction(index["width"], ftDefaultSpan), H: ftFraction(index["height"], ftDefaultSpan),
	}
}

func (s *ftFilterScan) element(name string, attrs []ftAttr, selfClose bool) {
	switch {
	case name == "filter" && !selfClose:
		s.begin(attrs)
	case s.open && strings.HasPrefix(name, "fe"):
		s.prims = append(s.prims, name)

		index := ftAttrMap(attrs)

		switch name {
		case "feflood":
			s.flood = index
		case "fediffuselighting":
			s.diffuse = index
		case "fedistantlight", "fepointlight":
			s.light, s.lightTag = index, name
		case "fecomposite":
			s.composit = append(s.composit, index)
		}
	}
}

func (s *ftFilterScan) close(floods map[string]FilterFlood) {
	if s.id != "" {
		if flood, ok := s.reduced(); ok {
			floods[s.id] = flood
		}
	}

	s.open = false
}

// reduced returns the flood a filter reduces to. Trailing feComposite
// primitives that composite against SourceGraphic (the shape the paint
// tests use) are accepted and dropped: the replacement rect already
// covers the region, so compositing against the source shape changes
// only the edges outside the shape, which the flat replacement does not
// model anyway.
func (s *ftFilterScan) reduced() (FilterFlood, bool) {
	prims := s.prims

	for len(prims) > 0 && prims[len(prims)-1] == "fecomposite" {
		if len(s.composit) == 0 || !ftCompositeInSourceGraphic(s.composit[len(s.composit)-1]) {
			return FilterFlood{}, false
		}

		s.composit = s.composit[:len(s.composit)-1]
		prims = prims[:len(prims)-1]
	}

	if len(prims) != len(s.prims)-countComposites(s.prims) || len(s.composit) != 0 {
		// A composite sat somewhere other than the tail.
		if len(prims) < len(s.prims) && hasNonTrailingComposite(s.prims, len(prims)) {
			return FilterFlood{}, false
		}
	}

	region := s.region

	if len(prims) == 1 && prims[0] == "feflood" && s.flood != nil {
		region.Color = ftFirstOf(s.flood, "flood-color")
		region.Opacity = ftFirstOf(s.flood, "flood-opacity")

		return region, true
	}

	if len(prims) == 2 && prims[0] == "fediffuselighting" &&
		(prims[1] == "fedistantlight" || prims[1] == "fepointlight") &&
		s.diffuse != nil && s.light != nil {
		light, ok := ftLightingOf(s.filterAt, s.diffuse, s.light, s.lightTag == "fepointlight")
		if !ok {
			return FilterFlood{}, false
		}

		region.Light = &light

		return region, true
	}

	return FilterFlood{}, false
}

func countComposites(prims []string) int {
	count := 0

	for _, prim := range prims {
		if prim == "fecomposite" {
			count++
		}
	}

	return count
}

func hasNonTrailingComposite(prims []string, coreLen int) bool {
	for _, prim := range prims[:coreLen] {
		if prim == "fecomposite" {
			return true
		}
	}

	return false
}

func ftCompositeInSourceGraphic(attrs map[string]string) bool {
	operator := strings.ToLower(strings.TrimSpace(attrs["operator"]))

	in := strings.ToLower(strings.TrimSpace(attrs["in"]))
	in2 := strings.ToLower(strings.TrimSpace(attrs["in2"]))

	if in == "sourcegraphic" {
		return operator == "" || operator == "in"
	}

	return in2 == "sourcegraphic" && (operator == "in" || operator == "")
}

// ftFirstOf reads an attribute first, then the same name in style.
func ftFirstOf(attrs map[string]string, name string) string {
	if value := strings.TrimSpace(attrs[name]); value != "" {
		return value
	}

	return strings.TrimSpace(ftStyleDecls(attrs["style"])[name])
}

func ftLightingOf(filterAttrs, diffuse, lightAttrs map[string]string, point bool) (EmulatedLighting, bool) {
	colorText := ftFirstOf(diffuse, "lighting-color")
	if colorText == "" {
		colorText = "white"
	}

	color, ok := ftParseColor(colorText)
	if !ok {
		return EmulatedLighting{}, false
	}

	out := EmulatedLighting{
		SurfaceScale: ftLightNumber(diffuse["surfacescale"], 1),
		Diffuse:      ftLightNumber(diffuse["diffuseconstant"], 1),
		Color:        color,
		Linear:       !strings.EqualFold(ftInterpolationOf(diffuse, filterAttrs), "srgb"),
		Point:        point,
	}

	if out.Diffuse < 0 || out.SurfaceScale < 0 {
		return EmulatedLighting{}, false
	}

	if point {
		out.PointX = ftLightNumber(lightAttrs["x"], 0)
		out.PointY = ftLightNumber(lightAttrs["y"], 0)
		out.PointZ = ftLightNumber(lightAttrs["z"], 0)
	} else {
		out.Azimuth = ftLightNumber(lightAttrs["azimuth"], 0)
		out.Elevation = ftLightNumber(lightAttrs["elevation"], 0)
	}

	return out, true
}

func ftInterpolationOf(primitive, filter map[string]string) string {
	if value := ftFirstOf(primitive, "color-interpolation-filters"); value != "" {
		return value
	}

	return ftFirstOf(filter, "color-interpolation-filters")
}

func ftLightNumber(raw string, fallback float64) float64 {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return fallback
	}

	return value
}

// EmulateSVGFilters rewrites shapes whose filter reduces to one flood or
// lighting chain (see CollectFilterFloods) into flat rects. It returns
// data unchanged when nothing rewrites, so callers keep the input slice.
// This is the raster hook entry point: pass its result to canvas.ParseSVG.
func EmulateSVGFilters(data []byte) []byte {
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

		replaced, ok := ftFloodShape(name, attrs, selfClose, floods, rootScale)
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

func ftRootScale(index map[string]string) float64 {
	width := parseLen(index["width"], 0)

	viewW := 0.0

	if parts := splitNums(index["viewbox"]); len(parts) >= 4 {
		viewW = parts[2]
	}

	if width > 0 && viewW > 0 {
		return width / viewW
	}

	return 1
}

func ftFloodShape(name string, attrs []ftAttr, selfClose bool,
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
	if !found {
		return "", false
	}

	boxX, boxY, boxW, boxH, boxOK := ftFloodBox(name, index)
	if !boxOK {
		return "", false
	}

	regionX, regionY := boxX+flood.X*boxW, boxY+flood.Y*boxH
	regionW, regionH := flood.W*boxW, flood.H*boxH

	if flood.Light != nil {
		unit := 1.0
		if rootScale > 0 {
			unit = 1 / rootScale
		}

		return ftLitShape(name, index, *flood.Light, regionX, regionY, regionW, regionH,
			boxX, boxY, boxW, boxH, unit), true
	}

	return ftFloodRect(flood, index, regionX, regionY, regionW, regionH), true
}

func ftFloodBox(name string, index map[string]string) (float64, float64, float64, float64, bool) {
	var boxX, boxY, boxW, boxH float64

	switch name {
	case "rect":
		boxX, boxY = ftNum(index, "x"), ftNum(index, "y")
		boxW, boxH = ftNum(index, "width"), ftNum(index, "height")
	case "circle":
		radius := ftNum(index, "r")
		boxX, boxY = ftNum(index, "cx")-radius, ftNum(index, "cy")-radius
		boxW, boxH = ftTwoF*radius, ftTwoF*radius
	case "ellipse":
		radX, radY := ftNum(index, "rx"), ftNum(index, "ry")
		boxX, boxY = ftNum(index, "cx")-radX, ftNum(index, "cy")-radY
		boxW, boxH = ftTwoF*radX, ftTwoF*radY
	}

	return boxX, boxY, boxW, boxH, boxW > 0 && boxH > 0
}

func ftFloodRect(flood FilterFlood, index map[string]string, x, y, w, h float64) string {
	color := flood.Color
	if color == "" {
		color = "#000000"
	}

	if rgb, ok := ftParseColor(color); ok {
		color = ftRGBString([3]byte{
			byte(math.Round(rgb[0] * ftChannelMax)),
			byte(math.Round(rgb[1] * ftChannelMax)),
			byte(math.Round(rgb[2] * ftChannelMax)),
		})
	}

	var b strings.Builder

	b.WriteString(`<rect x="`)
	b.WriteString(ftNumText(x))
	b.WriteString(`" y="`)
	b.WriteString(ftNumText(y))
	b.WriteString(`" width="`)
	b.WriteString(ftNumText(w))
	b.WriteString(`" height="`)
	b.WriteString(ftNumText(h))
	b.WriteString(`" fill="`)
	b.WriteString(color)
	b.WriteByte('"')

	if flood.Opacity != "" && ftOpacityOK(flood.Opacity) {
		b.WriteString(` fill-opacity="`)
		b.WriteString(strings.TrimSpace(flood.Opacity))
		b.WriteByte('"')
	}

	if transform := index["transform"]; transform != "" {
		b.WriteString(` transform="`)
		b.WriteString(transform)
		b.WriteByte('"')
	}

	b.WriteString("/>")

	return b.String()
}

func ftOpacityOK(raw string) bool {
	text := strings.TrimSpace(raw)

	if strings.HasSuffix(text, "%") {
		value, err := strconv.ParseFloat(strings.TrimSpace(text[:len(text)-1]), 64)

		return err == nil && value >= 0 && value <= ftPercentDiv
	}

	value, err := strconv.ParseFloat(text, 64)

	return err == nil && value >= 0 && value <= 1
}

func ftLitShape(name string, index map[string]string, light EmulatedLighting,
	regionX, regionY, regionW, regionH, boxX, boxY, boxW, boxH, unit float64) string {
	centerX, centerY := boxX+boxW/2, boxY+boxH/2
	interior := light.ShadeAt(0, 0, centerX, centerY)

	var b strings.Builder

	ftWriteLitRect(&b, index, regionX, regionY, regionW, regionH, interior)

	if name != "rect" || unit <= 0 {
		return b.String()
	}

	// Outline bands for a distant light (or the distant equivalent of a
	// point light at the center): one pixel on each side of the outline.
	bandLight := light
	if light.Point {
		dx, dy := light.PointX-centerX, light.PointY-centerY
		bandLight.Point = false
		bandLight.Azimuth = math.Atan2(dy, dx) / ftDegToRad
		bandLight.Elevation = math.Atan2(light.PointZ, math.Hypot(dx, dy)) / ftDegToRad
	}

	left, right := boxX-unit, boxX+boxW-unit
	top, bottom := boxY-unit, boxY+boxH-unit
	spanX, spanY := boxW-unit, boxH-unit

	if spanX <= 0 || spanY <= 0 {
		return b.String()
	}

	band := ftLightBandPx * unit
	ftWriteLitRect(&b, index, left, top+band, band, spanY-unit, bandLight.ShadeAt(1, 0, centerX, centerY))
	ftWriteLitRect(&b, index, right, top+band, band, spanY-unit, bandLight.ShadeAt(-1, 0, centerX, centerY))
	ftWriteLitRect(&b, index, left+band, top, spanX-unit, band, bandLight.ShadeAt(0, 1, centerX, centerY))
	ftWriteLitRect(&b, index, left+band, bottom, spanX-unit, band, bandLight.ShadeAt(0, -1, centerX, centerY))

	return b.String()
}

func ftWriteLitRect(b *strings.Builder, index map[string]string, x, y, w, h float64, rgb [3]byte) {
	b.WriteString(`<rect x="`)
	b.WriteString(ftNumText(x))
	b.WriteString(`" y="`)
	b.WriteString(ftNumText(y))
	b.WriteString(`" width="`)
	b.WriteString(ftNumText(w))
	b.WriteString(`" height="`)
	b.WriteString(ftNumText(h))
	b.WriteString(`" fill="`)
	b.WriteString(ftRGBString(rgb))
	b.WriteByte('"')

	if transform := index["transform"]; transform != "" {
		b.WriteString(` transform="`)
		b.WriteString(transform)
		b.WriteByte('"')
	}

	b.WriteString("/>")
}

func ftRGBString(rgb [3]byte) string {
	return "rgb(" + strconv.Itoa(int(rgb[0])) + "," + strconv.Itoa(int(rgb[1])) + "," + strconv.Itoa(int(rgb[2])) + ")"
}

// Shared tag scanning for both new files. The raster.go owner may already
// have equivalents under other names; the ft prefix keeps this file
// independent of that choice.

type ftAttr struct {
	name  string
	value string
}

func ftTagEnd(data []byte, start int) (int, bool) {
	var quote byte

	for idx := start + 1; idx < len(data); idx++ {
		c := data[idx]

		if quote != 0 {
			if c == quote {
				quote = 0
			}

			continue
		}

		switch c {
		case '"', '\'':
			quote = c
		case '>':
			return idx, true
		}
	}

	return 0, false
}

func ftParseTag(data []byte, start, end int) (string, []ftAttr, bool) {
	idx := start + 1

	if idx < len(data) && data[idx] == '/' {
		return "", nil, false
	}

	nameStart := idx

	for idx < end && !ftSpace(data[idx]) && data[idx] != '/' && data[idx] != '>' {
		idx++
	}

	name := strings.ToLower(string(data[nameStart:idx]))
	selfClose := idx < end && data[end-1] == '/'
	// The '/' of "/>" sits before '>'; attr parsing stops at it either way.

	var attrs []ftAttr

	for idx < end {
		for idx < end && ftSpace(data[idx]) {
			idx++
		}

		if idx >= end || data[idx] == '/' || data[idx] == '>' {
			break
		}

		keyStart := idx

		for idx < end && data[idx] != '=' && !ftSpace(data[idx]) && data[idx] != '/' {
			idx++
		}

		key := strings.ToLower(string(data[keyStart:idx]))

		for idx < end && ftSpace(data[idx]) {
			idx++
		}

		value := ""

		if idx < end && data[idx] == '=' {
			idx++

			for idx < end && ftSpace(data[idx]) {
				idx++
			}

			if idx < end && (data[idx] == '"' || data[idx] == '\'') {
				quote := data[idx]
				idx++
				valStart := idx

				for idx < end && data[idx] != quote {
					idx++
				}

				value = string(data[valStart:idx])

				if idx < end {
					idx++
				}
			} else {
				valStart := idx

				for idx < end && !ftSpace(data[idx]) && data[idx] != '/' && data[idx] != '>' {
					idx++
				}

				value = string(data[valStart:idx])
			}
		}

		if key != "" {
			attrs = append(attrs, ftAttr{name: key, value: value})
		}
	}

	return name, attrs, selfClose
}

func ftSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

func ftAttrMap(attrs []ftAttr) map[string]string {
	out := make(map[string]string, len(attrs))

	for _, attr := range attrs {
		out[attr.name] = attr.value
	}

	return out
}

func ftStyleDecls(style string) map[string]string {
	out := map[string]string{}

	for _, decl := range strings.Split(style, ";") {
		key, value, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}

		key = strings.ToLower(strings.TrimSpace(key))
		if key != "" {
			out[key] = strings.TrimSpace(value)
		}
	}

	return out
}

func ftFirstStyleOrAttr(index map[string]string, name string) string {
	if value := strings.TrimSpace(index[name]); value != "" {
		return value
	}

	if value := ftStyleDecls(index["style"])[name]; value != "" {
		return strings.TrimSpace(value)
	}

	return ""
}

func ftNum(index map[string]string, key string) float64 {
	return parseLen(index[key], 0)
}

func ftNumText(value float64) string {
	return strconv.FormatFloat(value, 'g', -1, 64)
}

func ftFraction(raw string, fallback float64) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}

	if strings.HasSuffix(raw, "%") {
		num, err := strconv.ParseFloat(strings.TrimSuffix(raw, "%"), 64)
		if err != nil {
			return fallback
		}

		return num / ftPercentDiv
	}

	num, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return fallback
	}

	return num
}

func ftPaintID(paint string) string {
	if !strings.HasPrefix(paint, "url(#") || !strings.HasSuffix(paint, ")") {
		return ""
	}

	return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(paint, "url(#"), ")"))
}

// ftParseColor reads #rgb, #rrggbb, rgb(r,g,b) and a short name list.
// A switch keeps this allocation-free; no map is built per call.
func ftParseColor(raw string) ([3]float64, bool) {
	raw = strings.ToLower(strings.TrimSpace(raw))

	if strings.HasPrefix(raw, "#") {
		return ftParseHexColor(raw[1:])
	}

	if body, ok := strings.CutPrefix(raw, "rgb("); ok && strings.HasSuffix(body, ")") {
		parts := strings.Split(strings.TrimSuffix(body, ")"), ",")

		if len(parts) != 3 {
			// rgba() with a fourth alpha part: read the first three.
			if len(parts) == 4 && strings.HasPrefix(raw, "rgba(") {
				parts = parts[:3]
			} else {
				return [3]float64{}, false
			}
		}

		var out [3]float64

		for idx, part := range parts {
			value, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
			if err != nil {
				return [3]float64{}, false
			}

			out[idx] = math.Min(math.Max(value, 0), ftChannelMax) / ftChannelMax
		}

		return out, true
	}

	if body, ok := strings.CutPrefix(raw, "rgba("); ok && strings.HasSuffix(body, ")") {
		parts := strings.Split(strings.TrimSuffix(body, ")"), ",")

		if len(parts) != 4 {
			return [3]float64{}, false
		}

		var out [3]float64

		for idx := 0; idx < 3; idx++ {
			value, err := strconv.ParseFloat(strings.TrimSpace(parts[idx]), 64)
			if err != nil {
				return [3]float64{}, false
			}

			out[idx] = math.Min(math.Max(value, 0), ftChannelMax) / ftChannelMax
		}

		return out, true
	}

	switch raw {
	case "white":
		return [3]float64{1, 1, 1}, true
	case "black":
		return [3]float64{0, 0, 0}, true
	case "red":
		return [3]float64{1, 0, 0}, true
	case "green":
		return [3]float64{0, 128.0 / ftChannelMax, 0}, true
	case "lime":
		return [3]float64{0, 1, 0}, true
	case "blue":
		return [3]float64{0, 0, 1}, true
	case "yellow":
		return [3]float64{1, 1, 0}, true
	case "cyan", "aqua":
		return [3]float64{0, 1, 1}, true
	case "magenta", "fuchsia":
		return [3]float64{1, 0, 1}, true
	case "gray", "grey":
		return [3]float64{0.5, 0.5, 0.5}, true
	case "silver":
		return [3]float64{192.0 / ftChannelMax, 192.0 / ftChannelMax, 192.0 / ftChannelMax}, true
	case "maroon":
		return [3]float64{128.0 / ftChannelMax, 0, 0}, true
	case "olive":
		return [3]float64{128.0 / ftChannelMax, 128.0 / ftChannelMax, 0}, true
	case "navy":
		return [3]float64{0, 0, 128.0 / ftChannelMax}, true
	case "purple":
		return [3]float64{128.0 / ftChannelMax, 0, 128.0 / ftChannelMax}, true
	case "teal":
		return [3]float64{0, 128.0 / ftChannelMax, 128.0 / ftChannelMax}, true
	case "orange":
		return [3]float64{1, 165.0 / ftChannelMax, 0}, true
	case "pink":
		return [3]float64{1, 192.0 / ftChannelMax, 203.0 / ftChannelMax}, true
	}

	return [3]float64{}, false
}

func ftParseHexColor(hexColor string) ([3]float64, bool) {
	if len(hexColor) == 3 {
		hexColor = string([]byte{hexColor[0], hexColor[0], hexColor[1], hexColor[1], hexColor[2], hexColor[2]})
	}

	if len(hexColor) != 6 {
		return [3]float64{}, false
	}

	var out [3]float64

	for idx := range out {
		value, err := strconv.ParseUint(hexColor[idx*2:idx*2+2], 16, 8)
		if err != nil {
			return [3]float64{}, false
		}

		out[idx] = float64(value) / ftChannelMax
	}

	return out, true
}
