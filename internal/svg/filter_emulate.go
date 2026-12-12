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
	ftMaxTags       = 100000
	ftDefaultSpan   = 1.2
	ftPercentDiv    = 100
	ftTwoF          = 2.0
	ftLightBandPx   = 2 // outline band width, in device pixels (upstream lightBand)
	ftDegToRad      = math.Pi / 180
	ftSRGBLimit     = 0.0031308
	ftSRGBSlope     = 12.92
	ftSRGBOffset    = 0.055
	ftSRGBScale     = 1.055
	ftSRGBGamma     = 2.4
	ftChannelMax    = 255.0
	ftZeroSnap      = 1e-9
	ftRGBParts      = 3
	ftRGBAParts     = 4
	ftHexShortLen   = 3
	ftHexLongLen    = 6
	ftViewBoxParts  = 4
	ftCompositeTag  = "fecomposite"
	ftPointLightTag = "fepointlight"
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
		deltaX, deltaY, deltaZ := l.PointX-sampleX, l.PointY-sampleY, l.PointZ
		length := math.Sqrt(deltaX*deltaX + deltaY*deltaY + deltaZ*deltaZ)

		if length <= ftZeroSnap {
			return [3]byte{}
		}

		lightX, lightY, lightZ = deltaX/length, deltaY/length, deltaZ/length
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
	if value <= srgbLinearThreshold {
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
	open           bool
	id             string
	prims          []string
	compositeAttrs []map[string]string // feComposite attrs, parallel to trailing prims
	flood          map[string]string
	diffuse        map[string]string
	light          map[string]string
	lightTag       string
	filterAt       map[string]string
	region         FilterFlood
}

func (s *ftFilterScan) begin(attrs []ftAttr) {
	index := ftAttrMap(attrs)
	s.open, s.id, s.prims, s.compositeAttrs = true, index["id"], nil, nil
	s.flood, s.diffuse, s.light, s.lightTag = nil, nil, nil, ""
	s.filterAt = index
	s.region = FilterFlood{
		Color: "", Opacity: "",
		X: ftFraction(index["x"], -0.1), Y: ftFraction(index["y"], -0.1),
		W: ftFraction(index["width"], ftDefaultSpan), H: ftFraction(index["height"], ftDefaultSpan),
		Light: nil,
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
		case "fedistantlight", ftPointLightTag:
			s.light, s.lightTag = index, name
		case ftCompositeTag:
			s.compositeAttrs = append(s.compositeAttrs, index)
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
	zeroFlood := FilterFlood{Color: "", Opacity: "", X: 0, Y: 0, W: 0, H: 0, Light: nil}

	prims, okStrip := s.stripTrailingComposites()
	if !okStrip {
		return zeroFlood, false
	}

	if s.hasMisplacedComposite(prims) {
		return zeroFlood, false
	}

	region := s.region

	if floodRegion, okFlood := s.floodRegion(region, prims); okFlood {
		return floodRegion, true
	}

	if lightRegion, okLight := s.lightingRegion(region, prims); okLight {
		return lightRegion, true
	}

	return zeroFlood, false
}

func (s *ftFilterScan) stripTrailingComposites() ([]string, bool) {
	prims := s.prims

	for len(prims) > 0 && prims[len(prims)-1] == ftCompositeTag {
		if len(s.compositeAttrs) == 0 || !ftCompositeInSourceGraphic(s.compositeAttrs[len(s.compositeAttrs)-1]) {
			return nil, false
		}

		s.compositeAttrs = s.compositeAttrs[:len(s.compositeAttrs)-1]
		prims = prims[:len(prims)-1]
	}

	return prims, true
}

func (s *ftFilterScan) hasMisplacedComposite(prims []string) bool {
	if len(prims) == len(s.prims)-countComposites(s.prims) && len(s.compositeAttrs) == 0 {
		return false
	}

	// A composite sat somewhere other than the tail.
	return len(prims) < len(s.prims) && hasNonTrailingComposite(s.prims, len(prims))
}

func (s *ftFilterScan) floodRegion(region FilterFlood, prims []string) (FilterFlood, bool) {
	if len(prims) == 1 && prims[0] == "feflood" && s.flood != nil {
		region.Color = ftFirstOf(s.flood, "flood-color")
		region.Opacity = ftFirstOf(s.flood, "flood-opacity")

		return region, true
	}

	return region, false
}

func (s *ftFilterScan) lightingRegion(region FilterFlood, prims []string) (FilterFlood, bool) {
	if len(prims) != 2 || prims[0] != "fediffuselighting" {
		return region, false
	}

	if prims[1] != "fedistantlight" && prims[1] != ftPointLightTag {
		return region, false
	}

	if s.diffuse == nil || s.light == nil {
		return region, false
	}

	light, ok := ftLightingOf(s.filterAt, s.diffuse, s.light, s.lightTag == ftPointLightTag)
	if !ok {
		return region, false
	}

	region.Light = &light

	return region, true
}

func countComposites(prims []string) int {
	count := 0

	for _, prim := range prims {
		if prim == ftCompositeTag {
			count++
		}
	}

	return count
}

func hasNonTrailingComposite(prims []string, coreLen int) bool {
	for _, prim := range prims[:coreLen] {
		if prim == ftCompositeTag {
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

	return strings.TrimSpace(ftStyleDecls(attrs[ftailStyleName])[name])
}

func ftLightingOf(filterAttrs, diffuse, lightAttrs map[string]string, point bool) (EmulatedLighting, bool) {
	zeroLighting := EmulatedLighting{
		SurfaceScale: 0, Diffuse: 0, Azimuth: 0, Elevation: 0, Point: false,
		PointX: 0, PointY: 0, PointZ: 0, Color: [3]float64{}, Linear: false,
	}

	colorText := ftFirstOf(diffuse, "lighting-color")
	if colorText == "" {
		colorText = "white"
	}

	color, ok := ftParseColor(colorText)
	if !ok {
		return zeroLighting, false
	}

	out := EmulatedLighting{
		SurfaceScale: ftLightNumber(diffuse["surfacescale"], 1),
		Diffuse:      ftLightNumber(diffuse["diffuseconstant"], 1),
		Azimuth:      0,
		Elevation:    0,
		Point:        point,
		PointX:       0,
		PointY:       0,
		PointZ:       0,
		Color:        color,
		Linear:       !strings.EqualFold(ftInterpolationOf(diffuse, filterAttrs), "srgb"),
	}

	if out.Diffuse < 0 || out.SurfaceScale < 0 {
		return zeroLighting, false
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

		end, tagOK := ftTagEnd(data, start)
		if !tagOK {
			break
		}

		name, attrs, selfClose := ftParseTag(data, start, end)

		if name == ftailSVGTag && rootScale == 0 {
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

	if parts := splitNums(index["viewbox"]); len(parts) >= ftViewBoxParts {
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
	case ftailRectTag, ftailCircleTag, ftailEllipseTag:
	default:
		return "", false
	}

	index := ftAttrMap(attrs)

	ref := strings.TrimSpace(index["filter"])
	if ref == "" {
		ref = strings.TrimSpace(ftStyleDecls(index[ftailStyleName])["filter"])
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
	case ftailRectTag:
		boxX, boxY = ftNum(index, "x"), ftNum(index, "y")
		boxW, boxH = ftNum(index, "width"), ftNum(index, "height")
	case ftailCircleTag:
		radius := ftNum(index, "r")
		boxX, boxY = ftNum(index, "cx")-radius, ftNum(index, "cy")-radius
		boxW, boxH = ftTwoF*radius, ftTwoF*radius
	case ftailEllipseTag:
		radX, radY := ftNum(index, "rx"), ftNum(index, "ry")
		boxX, boxY = ftNum(index, "cx")-radX, ftNum(index, "cy")-radY
		boxW, boxH = ftTwoF*radX, ftTwoF*radY
	}

	return boxX, boxY, boxW, boxH, boxW > 0 && boxH > 0
}

func ftFloodRect(flood FilterFlood, index map[string]string, posX, posY, width, height float64) string {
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

	var builder strings.Builder

	builder.WriteString(`<rect x="`)
	builder.WriteString(ftNumText(posX))
	builder.WriteString(`" y="`)
	builder.WriteString(ftNumText(posY))
	builder.WriteString(`" width="`)
	builder.WriteString(ftNumText(width))
	builder.WriteString(`" height="`)
	builder.WriteString(ftNumText(height))
	builder.WriteString(`" fill="`)
	builder.WriteString(color)
	builder.WriteByte('"')

	if flood.Opacity != "" && ftOpacityOK(flood.Opacity) {
		builder.WriteString(` fill-opacity="`)
		builder.WriteString(strings.TrimSpace(flood.Opacity))
		builder.WriteByte('"')
	}

	if transform := index["transform"]; transform != "" {
		builder.WriteString(` transform="`)
		builder.WriteString(transform)
		builder.WriteByte('"')
	}

	builder.WriteString("/>")

	return builder.String()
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
	centerX, centerY := boxX+boxW/ftTwoF, boxY+boxH/ftTwoF
	interior := light.ShadeAt(0, 0, centerX, centerY)

	var builder strings.Builder

	ftWriteLitRect(&builder, index, regionX, regionY, regionW, regionH, interior)

	if name != ftailRectTag || unit <= 0 {
		return builder.String()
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
		return builder.String()
	}

	band := ftLightBandPx * unit
	ftWriteLitRect(&builder, index, left, top+band, band, spanY-unit, bandLight.ShadeAt(1, 0, centerX, centerY))
	ftWriteLitRect(&builder, index, right, top+band, band, spanY-unit, bandLight.ShadeAt(-1, 0, centerX, centerY))
	ftWriteLitRect(&builder, index, left+band, top, spanX-unit, band, bandLight.ShadeAt(0, 1, centerX, centerY))
	ftWriteLitRect(&builder, index, left+band, bottom, spanX-unit, band, bandLight.ShadeAt(0, -1, centerX, centerY))

	return builder.String()
}

func ftWriteLitRect(builder *strings.Builder, index map[string]string, posX, posY, width, height float64, rgb [3]byte) {
	builder.WriteString(`<rect x="`)
	builder.WriteString(ftNumText(posX))
	builder.WriteString(`" y="`)
	builder.WriteString(ftNumText(posY))
	builder.WriteString(`" width="`)
	builder.WriteString(ftNumText(width))
	builder.WriteString(`" height="`)
	builder.WriteString(ftNumText(height))
	builder.WriteString(`" fill="`)
	builder.WriteString(ftRGBString(rgb))
	builder.WriteByte('"')

	if transform := index["transform"]; transform != "" {
		builder.WriteString(` transform="`)
		builder.WriteString(transform)
		builder.WriteByte('"')
	}

	builder.WriteString("/>")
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
		chr := data[idx]

		if quote != 0 {
			if chr == quote {
				quote = 0
			}

			continue
		}

		switch chr {
		case '"', '\'':
			quote = chr
		case '>':
			return idx, true
		}
	}

	return 0, false
}

func ftParseTag(data []byte, start, end int) (string, []ftAttr, bool) {
	name, idx, selfClose, okName := ftParseTagName(data, start, end)
	if !okName {
		return "", nil, false
	}

	var attrs []ftAttr

	for idx < end {
		idx = ftSkipSpaces(data, idx, end)

		if idx >= end || data[idx] == '/' || data[idx] == '>' {
			break
		}

		attr, nextIdx := ftParseAttr(data, idx, end)
		idx = nextIdx

		if attr.name != "" {
			attrs = append(attrs, attr)
		}
	}

	return name, attrs, selfClose
}

func ftParseTagName(data []byte, start, end int) (string, int, bool, bool) {
	idx := start + 1

	if idx < len(data) && data[idx] == '/' {
		return "", idx, false, false
	}

	nameStart := idx

	for idx < end && !ftSpace(data[idx]) && data[idx] != '/' && data[idx] != '>' {
		idx++
	}

	name := strings.ToLower(string(data[nameStart:idx]))
	selfClose := idx < end && data[end-1] == '/'
	// The '/' of "/>" sits before '>'; attr parsing stops at it either way.

	return name, idx, selfClose, true
}

func ftSkipSpaces(data []byte, idx, end int) int {
	for idx < end && ftSpace(data[idx]) {
		idx++
	}

	return idx
}

func ftParseAttr(data []byte, idx, end int) (ftAttr, int) {
	keyStart := idx

	for idx < end && data[idx] != '=' && !ftSpace(data[idx]) && data[idx] != '/' {
		idx++
	}

	key := strings.ToLower(string(data[keyStart:idx]))

	idx = ftSkipSpaces(data, idx, end)

	value, nextIdx := ftParseAttrValue(data, idx, end)

	return ftAttr{name: key, value: value}, nextIdx
}

func ftParseAttrValue(data []byte, idx, end int) (string, int) {
	if idx >= end || data[idx] != '=' {
		return "", idx
	}

	idx++

	idx = ftSkipSpaces(data, idx, end)

	if idx < end && (data[idx] == '"' || data[idx] == '\'') {
		return ftParseQuotedAttrValue(data, idx, end)
	}

	return ftParseUnquotedAttrValue(data, idx, end)
}

func ftParseQuotedAttrValue(data []byte, idx, end int) (string, int) {
	quote := data[idx]
	idx++

	valStart := idx

	for idx < end && data[idx] != quote {
		idx++
	}

	value := string(data[valStart:idx])

	if idx < end {
		idx++
	}

	return value, idx
}

func ftParseUnquotedAttrValue(data []byte, idx, end int) (string, int) {
	valStart := idx

	for idx < end && !ftSpace(data[idx]) && data[idx] != '/' && data[idx] != '>' {
		idx++
	}

	return string(data[valStart:idx]), idx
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

	if value := ftStyleDecls(index[ftailStyleName])[name]; value != "" {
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

// ftParseRGBColor handles the rgb(...) form. handled is false when raw
// is not that form, so the caller can try the next form.
func ftParseRGBColor(raw string) ([3]float64, bool, bool) {
	body, ok := strings.CutPrefix(raw, "rgb(")
	if !ok || !strings.HasSuffix(body, ")") {
		return [3]float64{}, false, false
	}

	parts := strings.Split(strings.TrimSuffix(body, ")"), ",")

	if len(parts) != ftRGBParts {
		// rgba() with a fourth alpha part: read the first three.
		if len(parts) == ftRGBAParts && strings.HasPrefix(raw, "rgba(") {
			parts = parts[:ftRGBParts]
		} else {
			return [3]float64{}, false, true
		}
	}

	color, okParse := ftParseColorParts(parts)

	return color, okParse, true
}

func ftParseRGBAColor(raw string) ([3]float64, bool, bool) {
	body, ok := strings.CutPrefix(raw, "rgba(")
	if !ok || !strings.HasSuffix(body, ")") {
		return [3]float64{}, false, false
	}

	parts := strings.Split(strings.TrimSuffix(body, ")"), ",")

	if len(parts) != ftRGBAParts {
		return [3]float64{}, false, true
	}

	color, okParse := ftParseColorParts(parts[:ftRGBParts])

	return color, okParse, true
}

func ftParseColorParts(parts []string) ([3]float64, bool) {
	var out [3]float64

	for idx := range ftRGBParts {
		value, err := strconv.ParseFloat(strings.TrimSpace(parts[idx]), 64)
		if err != nil {
			return [3]float64{}, false
		}

		out[idx] = math.Min(math.Max(value, 0), ftChannelMax) / ftChannelMax
	}

	return out, true
}

// ftParseColor reads #rgb, #rrggbb, rgb(r,g,b) and a short name list.
// A switch keeps this allocation-free; no map is built per call.
func ftParseColor(raw string) ([3]float64, bool) {
	raw = strings.ToLower(strings.TrimSpace(raw))

	if strings.HasPrefix(raw, "#") {
		return ftParseHexColor(raw[1:])
	}

	if color, handled, ok := ftParseRGBColor(raw); handled {
		return color, ok
	}

	if color, handled, ok := ftParseRGBAColor(raw); handled {
		return color, ok
	}

	return ftParseNamedColor(raw)
}

func ftParseNamedColor(raw string) ([3]float64, bool) {
	if raw == "" {
		return [3]float64{}, false
	}

	switch raw[0] {
	case 'a', 'b', 'c':
		return ftParseNamedColorABC(raw)
	case 'f', 'g', 'l':
		return ftParseNamedColorFGL(raw)
	case 'm', 'n', 'o', 'p':
		return ftParseNamedColorMNOP(raw)
	case 'r', 's', 't', 'w', 'y':
		return ftParseNamedColorRSTWY(raw)
	}

	return [3]float64{}, false
}

func ftParseNamedColorABC(raw string) ([3]float64, bool) {
	switch raw {
	case "black":
		return [3]float64{0, 0, 0}, true
	case "blue":
		return [3]float64{0, 0, 1}, true
	case "cyan", "aqua":
		return [3]float64{0, 1, 1}, true
	}

	return [3]float64{}, false
}

func ftParseNamedColorFGL(raw string) ([3]float64, bool) {
	switch raw {
	case "fuchsia":
		return [3]float64{1, 0, 1}, true
	case "gray", "grey":
		return [3]float64{0.5, 0.5, 0.5}, true
	case "green":
		return [3]float64{0, 128.0 / ftChannelMax, 0}, true
	case "lime":
		return [3]float64{0, 1, 0}, true
	}

	return [3]float64{}, false
}

func ftParseNamedColorMNOP(raw string) ([3]float64, bool) {
	switch raw {
	case "magenta":
		return [3]float64{1, 0, 1}, true
	case "maroon":
		return [3]float64{128.0 / ftChannelMax, 0, 0}, true
	case "navy":
		return [3]float64{0, 0, 128.0 / ftChannelMax}, true
	case "olive":
		return [3]float64{128.0 / ftChannelMax, 128.0 / ftChannelMax, 0}, true
	case "orange":
		return [3]float64{1, 165.0 / ftChannelMax, 0}, true
	case "pink":
		return [3]float64{1, 192.0 / ftChannelMax, 203.0 / ftChannelMax}, true
	case "purple":
		return [3]float64{128.0 / ftChannelMax, 0, 128.0 / ftChannelMax}, true
	}

	return [3]float64{}, false
}

func ftParseNamedColorRSTWY(raw string) ([3]float64, bool) {
	switch raw {
	case "red":
		return [3]float64{1, 0, 0}, true
	case "silver":
		return [3]float64{192.0 / ftChannelMax, 192.0 / ftChannelMax, 192.0 / ftChannelMax}, true
	case "teal":
		return [3]float64{0, 128.0 / ftChannelMax, 128.0 / ftChannelMax}, true
	case "white":
		return [3]float64{1, 1, 1}, true
	case "yellow":
		return [3]float64{1, 1, 0}, true
	}

	return [3]float64{}, false
}

func ftParseHexColor(hexColor string) ([3]float64, bool) {
	if len(hexColor) == ftHexShortLen {
		hexColor = string([]byte{hexColor[0], hexColor[0], hexColor[1], hexColor[1], hexColor[2], hexColor[2]})
	}

	if len(hexColor) != ftHexLongLen {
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
