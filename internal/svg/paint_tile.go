package svg

import (
	"bytes"
	"math"
	"strconv"
	"strings"
)

// Tiling of a url(#id) gradient paint: fill-origin, fill-position,
// fill-repeat, fill-size and fill-break (the stroke twins are out of
// scope here). The canvas paints one gradient across the bounding box of
// the path it fills, so a tiled rect is cut into one piece per tile and
// each piece gets a copy of the gradient mapped onto its tile. This
// follows upstream blinkless internal/svg/paint_ext_tile.go and
// internal/tilelayout, reimplemented in this package because gowkhtmltopdf
// has no tilelayout package to import.
//
// Scope bound: only a plain <rect> with no stroke and no rounded corners
// is rewritten. Other shapes, href-inheriting gradients and
// userSpaceOnUse gradients keep their authored tag. Tile layout is
// arithmetic only and bounded by ftMaxTiles; the gradient stop text is
// copied per piece, which is bounded by tiles times stops. Decoded image
// bytes are not involved: a gradient paint has no decoded tile image.

const (
	ftMaxTiles    = 400
	ftTileEpsilon = 1e-6
	ftPTToUser    = 96.0 / 72.0
)

// TileRect is an axis-aligned rectangle in SVG user units.
type TileRect struct {
	X0 float64
	Y0 float64
	X1 float64
	Y1 float64
}

// W is the width of r.
func (r TileRect) W() float64 { return r.X1 - r.X0 }

// H is the height of r.
func (r TileRect) H() float64 { return r.Y1 - r.Y0 }

// Intersect returns the overlap of r and o, or false when it is empty.
func (r TileRect) Intersect(o TileRect) (TileRect, bool) {
	out := TileRect{
		X0: math.Max(r.X0, o.X0), Y0: math.Max(r.Y0, o.Y0),
		X1: math.Min(r.X1, o.X1), Y1: math.Min(r.Y1, o.Y1),
	}

	return out, out.W() > ftTileEpsilon && out.H() > ftTileEpsilon
}

// UnionRect returns the smallest rect holding both a and b.
func UnionRect(a, b TileRect) TileRect {
	return TileRect{
		X0: math.Min(a.X0, b.X0), Y0: math.Min(a.Y0, b.Y0),
		X1: math.Max(a.X1, b.X1), Y1: math.Max(a.Y1, b.Y1),
	}
}

// NaturalTileSize is the intrinsic size of the paint being tiled. A zero
// or negative edge means no intrinsic size, as for a gradient: auto,
// cover and contain then give the origin box.
type NaturalTileSize struct {
	W float64
	H float64
}

// FillTileSpec is the first layer of a shape's tiling properties. An
// empty field is the initial value.
type FillTileSpec struct {
	Origin   string
	Repeat   string
	Size     string
	Position string
	Break    string
}

// Active reports whether any property that tiles a single shape is set.
// Break alone does not tile one shape; it places the paint across
// fragments (see FillBreakPlacement).
func (s FillTileSpec) Active() bool {
	return s.Origin != "" || s.Repeat != "" || s.Size != "" || s.Position != ""
}

// FillOriginBox is the box tiles are placed in. stroke-box and border-box
// grow the fill box by half the stroke width on every side. fill-box,
// content-box, padding-box, match-parent and unknown values give the fill
// box itself: a bare SVG shape has no CSS content or padding box, and at
// this rewrite stage no parent box is available for match-parent.
func FillOriginBox(origin string, fillBox TileRect, strokeWidth float64) TileRect {
	if origin != "stroke-box" && origin != "border-box" {
		return fillBox
	}

	half := strokeWidth / 2

	return TileRect{X0: fillBox.X0 - half, Y0: fillBox.Y0 - half, X1: fillBox.X1 + half, Y1: fillBox.Y1 + half}
}

// FillBreakPlacement returns the gradient box for fragment index under a
// fill-break mode. bounding-box (and unknown values) give every fragment
// the union box. clone gives the fragment its own box. slice lays the
// fragments end to end in one horizontal strip: the box keeps the
// fragment's y span and full strip width, shifted left by the widths of
// the fragments before it. That matches upstream text_break_boxes for
// text lines. A single shape is one fragment, so all three modes return
// its own box there.
func FillBreakPlacement(mode string, fragments []TileRect, index int) (TileRect, bool) {
	if index < 0 || index >= len(fragments) {
		return TileRect{}, false
	}

	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "clone":
		return fragments[index], true
	case "slice":
		total, offset := 0.0, 0.0

		for i, frag := range fragments {
			total += frag.W()
			if i < index {
				offset += frag.W()
			}
		}

		frag := fragments[index]

		return TileRect{X0: frag.X0 - offset, Y0: frag.Y0, X1: frag.X0 - offset + total, Y1: frag.Y1}, true
	default:
		whole := fragments[0]

		for _, frag := range fragments[1:] {
			whole = UnionRect(whole, frag)
		}

		return whole, true
	}
}

// TileRects lays the tiles out. box is the origin box and cover the area
// the paint has to reach. ok is false for a value it cannot honor or for
// a layout of more than ftMaxTiles tiles.
func TileRects(spec FillTileSpec, box, cover TileRect, nat NaturalTileSize) ([]TileRect, bool) {
	boxW, boxH := box.W(), box.H()
	if boxW <= ftTileEpsilon || boxH <= ftTileEpsilon {
		return nil, false
	}

	tileW, tileH, ok := ftTileSize(spec.Size, boxW, boxH, nat)
	if !ok {
		return nil, false
	}

	modeX, modeY, ok := ftRepeatModes(spec.Repeat)
	if !ok {
		return nil, false
	}

	if modeX == "round" {
		tileW = boxW / math.Max(1, math.Round(boxW/tileW))
	}

	if modeY == "round" {
		tileH = boxH / math.Max(1, math.Round(boxH/tileH))
	}

	posX, posY, ok := ftTilePosition(spec.Position, boxW-tileW, boxH-tileH)
	if !ok {
		return nil, false
	}

	xs := ftAxisStarts(modeX, box.X0, boxW, tileW, box.X0+posX, cover.X0, cover.X1)
	ys := ftAxisStarts(modeY, box.Y0, boxH, tileH, box.Y0+posY, cover.Y0, cover.Y1)

	if len(xs) == 0 || len(ys) == 0 || len(xs)*len(ys) > ftMaxTiles {
		return nil, false
	}

	rects := make([]TileRect, 0, len(xs)*len(ys))

	for _, y := range ys {
		for _, x := range xs {
			rects = append(rects, TileRect{X0: x, Y0: y, X1: x + tileW, Y1: y + tileH})
		}
	}

	return rects, true
}

func ftTileSize(raw string, boxW, boxH float64, nat NaturalTileSize) (float64, float64, bool) {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	hasNat := nat.W > ftTileEpsilon && nat.H > ftTileEpsilon

	if len(fields) == 0 {
		if hasNat {
			return nat.W, nat.H, true
		}

		return boxW, boxH, true
	}

	if fields[0] == "cover" || fields[0] == "contain" {
		if len(fields) != 1 {
			return 0, 0, false
		}

		if !hasNat {
			return boxW, boxH, true
		}

		scale := math.Min(boxW/nat.W, boxH/nat.H)
		if fields[0] == "cover" {
			scale = math.Max(boxW/nat.W, boxH/nat.H)
		}

		return nat.W * scale, nat.H * scale, true
	}

	if len(fields) > 2 {
		return 0, 0, false
	}

	dim := func(token string, full float64) (float64, bool, bool) {
		if token == "auto" {
			return 0, true, true
		}

		if strings.HasSuffix(token, "%") {
			pct, err := strconv.ParseFloat(strings.TrimSuffix(token, "%"), 64)

			return full * pct / ftPercentDiv, false, err == nil && ftFinite(pct) && pct >= 0
		}

		size, ok := ftLength(token)

		return size, false, ok && ftFinite(size) && size >= 0
	}

	width, autoW, okW := dim(fields[0], boxW)

	height, autoH, okH := 0.0, true, true
	if len(fields) == 2 {
		height, autoH, okH = dim(fields[1], boxH)
	}

	if !okW || !okH {
		return 0, 0, false
	}

	switch {
	case autoW && autoH:
		if hasNat {
			width, height = nat.W, nat.H
		} else {
			width, height = boxW, boxH
		}
	case autoW:
		if hasNat {
			width = height * nat.W / nat.H
		} else {
			width = boxW
		}
	case autoH:
		if hasNat {
			height = width * nat.H / nat.W
		} else {
			height = boxH
		}
	}

	return width, height, ftFinite(width) && ftFinite(height) && width > ftTileEpsilon && height > ftTileEpsilon
}

func ftFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// ftLength reads a CSS length token in user units: unitless and px are
// user units, pt converts at 96/72. Percentages are the caller's job and
// other units (em, rem, vw) have no context at raster time, so they fail.
func ftLength(token string) (float64, bool) {
	token = strings.TrimSpace(strings.ToLower(token))

	scale := 1.0

	switch {
	case strings.HasSuffix(token, "px"):
		token = strings.TrimSuffix(token, "px")
	case strings.HasSuffix(token, "pt"):
		token = strings.TrimSuffix(token, "pt")
		scale = ftPTToUser
	}

	value, err := strconv.ParseFloat(strings.TrimSpace(token), 64)
	if err != nil || !ftFinite(value) {
		return 0, false
	}

	return value * scale, true
}

func ftRepeatModes(raw string) (string, string, bool) {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	valid := func(mode string) bool {
		return mode == "repeat" || mode == "space" || mode == "round" || mode == "no-repeat"
	}

	switch len(fields) {
	case 0:
		return "repeat", "repeat", true
	case 1:
		switch fields[0] {
		case "repeat-x":
			return "repeat", "no-repeat", true
		case "repeat-y":
			return "no-repeat", "repeat", true
		}

		return fields[0], fields[0], valid(fields[0])
	case 2:
		return fields[0], fields[1], valid(fields[0]) && valid(fields[1])
	}

	return "", "", false
}

func ftAxisStarts(mode string, boxLo, boxLen, tile, start, coverLo, coverHi float64) []float64 {
	switch mode {
	case "no-repeat":
		return []float64{start}
	case "space":
		count := math.Floor(boxLen/tile + ftTileEpsilon)
		if count < 2 {
			return []float64{start}
		}

		if count > ftMaxTiles {
			return nil
		}

		gap := (boxLen - count*tile) / (count - 1)
		out := make([]float64, 0, int(count))

		for idx := 0.0; idx < count; idx++ {
			out = append(out, boxLo+idx*(tile+gap))
		}

		return out
	}

	first := math.Floor((coverLo - start) / tile)
	last := math.Ceil((coverHi - start) / tile)

	if !ftFinite(first) || !ftFinite(last) || last-first > ftMaxTiles {
		return nil
	}

	var out []float64

	for idx := first; idx < last; idx++ {
		out = append(out, start+idx*tile)
	}

	return out
}

type ftPosItem struct {
	keyword string
	offset  string
}

func ftTilePosition(raw string, freeX, freeY float64) (float64, float64, bool) {
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	if len(tokens) == 0 {
		return 0, 0, true
	}

	var items []ftPosItem

	for idx := 0; idx < len(tokens); idx++ {
		item := ftPosItem{}

		if ftPosKeyword(tokens[idx]) {
			item.keyword = tokens[idx]

			if idx+1 < len(tokens) && !ftPosKeyword(tokens[idx+1]) {
				item.offset = tokens[idx+1]
				idx++
			}
		} else {
			item.offset = tokens[idx]
		}

		items = append(items, item)
	}

	xItem, yItem := ftPosAxes(items)
	if xItem == nil || yItem == nil {
		return 0, 0, false
	}

	posX, okX := ftPosResolve(*xItem, freeX, "left", "right")
	posY, okY := ftPosResolve(*yItem, freeY, "top", "bottom")

	return posX, posY, okX && okY
}

func ftPosKeyword(token string) bool {
	switch token {
	case "left", "right", "top", "bottom", "center":
		return true
	}

	return false
}

func ftPosAxes(items []ftPosItem) (*ftPosItem, *ftPosItem) {
	centered := &ftPosItem{keyword: "center"}

	switch len(items) {
	case 1:
		item := &items[0]

		switch item.keyword {
		case "top", "bottom":
			return centered, item
		case "center":
			return centered, centered
		}

		return item, centered
	case 2:
		first, second := &items[0], &items[1]

		if first.keyword == "top" || first.keyword == "bottom" ||
			second.keyword == "left" || second.keyword == "right" {
			first, second = second, first
		}

		return first, second
	}

	return nil, nil
}

func ftPosResolve(item ftPosItem, free float64, near, far string) (float64, bool) {
	amount := func() (float64, bool, bool) {
		if item.offset == "" {
			return 0, false, true
		}

		if strings.HasSuffix(item.offset, "%") {
			pct, err := strconv.ParseFloat(strings.TrimSuffix(item.offset, "%"), 64)

			return pct / ftPercentDiv, true, err == nil && ftFinite(pct)
		}

		value, ok := ftLength(item.offset)

		return value, false, ok && ftFinite(value)
	}

	value, percent, ok := amount()
	if !ok {
		return 0, false
	}

	switch item.keyword {
	case "center":
		return free / 2, true
	case far:
		switch {
		case item.offset == "":
			return free, true
		case percent:
			return (1 - value) * free, true
		}

		return free - value, true
	case near, "":
		if percent {
			return value * free, true
		}

		return value, true
	}

	return 0, false
}

// Gradient collection for the tile rewrite. Only plain gradients in
// objectBoundingBox units with no href chain can be copied per tile; the
// canvas reads a percentage coordinate as a fraction of the bounds of
// the path being filled, so each copy is remapped from tile fractions
// to piece fractions.

type ftGradient struct {
	radial bool
	attrs  map[string]string
	stops  []string
}

func ftCollectGradients(data []byte) map[string]*ftGradient {
	grads := map[string]*ftGradient{}

	var open *ftGradient

	openName := ""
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
			if open != nil && strings.EqualFold(strings.TrimSpace(string(data[start+2:end])), openName) {
				open = nil
			}

			continue
		}

		name, attrs, selfClose := ftParseTag(data, start, end)

		switch {
		case (name == "lineargradient" || name == "radialgradient") && !selfClose:
			index := ftAttrMap(attrs)
			open, openName = nil, ""

			if id := index["id"]; id != "" && index["href"] == "" && index["xlink:href"] == "" &&
				!strings.EqualFold(strings.TrimSpace(index["gradientunits"]), "userspaceonuse") {
				open = &ftGradient{radial: name == "radialgradient", attrs: index}
				openName = name
				grads[id] = open
			}
		case open != nil && name == "stop":
			open.stops = append(open.stops, string(data[start:end+1]))
		}
	}

	return grads
}

func ftPercentCoord(raw string, def float64) (float64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def, true
	}

	if !strings.HasSuffix(raw, "%") {
		return 0, false
	}

	pct, err := strconv.ParseFloat(strings.TrimSuffix(raw, "%"), 64)

	return pct / ftPercentDiv, err == nil && ftFinite(pct)
}

// ftMapGradient writes a copy of grad that places the gradient on tile
// while the piece it paints has bounds piece. next is the copy counter
// owned by the EmulateSVGFillTiles call.
func ftMapGradient(grad *ftGradient, tile, piece TileRect, next int) (string, string, bool) {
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

	id := "ft-tile-" + strconv.Itoa(next)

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

func ftTileSpecOf(index map[string]string) FillTileSpec {
	first := func(name string) string {
		value, _, _ := strings.Cut(ftFirstStyleOrAttr(index, name), ",")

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

// EmulateSVGFillTiles rewrites a plain rect whose fill names a tileable
// gradient and whose fill tiling properties are active, into one rect
// piece per tile, each with its own gradient copy. It returns data
// unchanged when nothing rewrites. This is the raster hook entry point
// for tiling; call it together with EmulateSVGFilters before parsing.
func EmulateSVGFillTiles(data []byte) []byte {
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

		replaced, usedNext, did := ftTileRectTag(name, attrs, selfClose, grads, next)
		if !did {
			pos = end + 1

			continue
		}

		next = usedNext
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

func ftTileRectTag(name string, attrs []ftAttr, selfClose bool,
	grads map[string]*ftGradient, next int) (string, int, bool) {
	if !selfClose || name != "rect" {
		return "", next, false
	}

	index := ftAttrMap(attrs)

	// Rounded corners and a visible stroke keep the authored tag: pieces
	// are sharp rects without stroke here.
	if ftNum(index, "rx") != 0 || ftNum(index, "ry") != 0 {
		return "", next, false
	}

	if stroke := strings.TrimSpace(ftFirstStyleOrAttr(index, "stroke")); stroke != "" &&
		!strings.EqualFold(stroke, "none") {
		return "", next, false
	}

	spec := ftTileSpecOf(index)
	if !spec.Active() {
		return "", next, false
	}

	paint := ftFirstStyleOrAttr(index, "fill")
	if paint == "" {
		paint = ftFirstStyleOrAttr(index, "fill-image")
	}

	fields := strings.Fields(paint)
	if len(fields) == 0 {
		return "", next, false
	}

	grad := grads[ftPaintID(fields[0])]
	if grad == nil || len(grad.stops) == 0 {
		return "", next, false
	}

	boxX, boxY := ftNum(index, "x"), ftNum(index, "y")
	boxW, boxH := ftNum(index, "width"), ftNum(index, "height")
	if boxW <= 0 || boxH <= 0 {
		return "", next, false
	}

	rectBox := TileRect{X0: boxX, Y0: boxY, X1: boxX + boxW, Y1: boxY + boxH}

	// One shape is one fragment, so every fill-break mode places the
	// paint on the shape box itself; the call keeps that rule in one
	// place for a future multi-fragment path.
	placeBox, ok := FillBreakPlacement(spec.Break, []TileRect{rectBox}, 0)
	if !ok {
		return "", next, false
	}

	strokeWidth := ftStrokeWidthOf(index)
	originBox := FillOriginBox(spec.Origin, placeBox, strokeWidth)

	rects, ok := TileRects(spec, originBox, rectBox, NaturalTileSize{})
	if !ok {
		return "", next, false
	}

	if len(rects) == 1 && ftSameRect(rects[0], rectBox) {
		return "", next, false
	}

	var b strings.Builder

	for _, tile := range rects {
		piece, hit := rectBox.Intersect(tile)
		if !hit {
			continue
		}

		next++

		defs, ref, mapped := ftMapGradient(grad, tile, piece, next)
		if !mapped {
			continue
		}

		b.WriteString(defs)
		b.WriteString(`<rect x="`)
		b.WriteString(ftNumText(piece.X0))
		b.WriteString(`" y="`)
		b.WriteString(ftNumText(piece.Y0))
		b.WriteString(`" width="`)
		b.WriteString(ftNumText(piece.W()))
		b.WriteString(`" height="`)
		b.WriteString(ftNumText(piece.H()))
		b.WriteString(`" fill="`)
		b.WriteString(ref)
		b.WriteByte('"')

		if opacity := strings.TrimSpace(index["fill-opacity"]); opacity != "" {
			b.WriteString(` fill-opacity="`)
			b.WriteString(opacity)
			b.WriteByte('"')
		}

		if transform := index["transform"]; transform != "" {
			b.WriteString(` transform="`)
			b.WriteString(transform)
			b.WriteByte('"')
		}

		b.WriteString("/>")
	}

	if b.Len() == 0 {
		return "", next, false
	}

	return b.String(), next, true
}

func ftStrokeWidthOf(index map[string]string) float64 {
	raw := ftFirstStyleOrAttr(index, "stroke-width")
	if raw == "" {
		return 0
	}

	if value, ok := ftLength(strings.Fields(raw)[0]); ok && value > 0 {
		return value
	}

	return 0
}

func ftSameRect(a, b TileRect) bool {
	eps := ftTileEpsilon * 1000

	return math.Abs(a.X0-b.X0) < eps && math.Abs(a.Y0-b.Y0) < eps &&
		math.Abs(a.X1-b.X1) < eps && math.Abs(a.Y1-b.Y1) < eps
}
