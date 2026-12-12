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
	ftMaxTiles            = 400
	ftTileEpsilon         = 1e-6
	ftPTToUser            = 96.0 / 72.0
	ftPairLen             = 2
	ftHalf                = 0.5
	ftBufferGrowSlack     = 64
	ftRepeatRound         = "round"
	ftRepeatSpace         = "space"
	ftSizeCover           = "cover"
	ftSizeContain         = "contain"
	ftPosTop              = "top"
	ftPosBottom           = "bottom"
	ftPosLeft             = "left"
	ftPosRight            = "right"
	ftPosCenter           = "center"
	ftRepeatMode          = "repeat"
	ftNoRepeatMode        = "no-repeat"
	ftLinearGradientLower = "lineargradient"
	ftRadialGradientLower = "radialgradient"
	ftStopTagLower        = "stop"
	ftRadialCloseTag      = "</radialGradient>"
	ftLinearCloseTag      = "</linearGradient>"
	ftTileCompareEpsilon  = ftTileEpsilon * 1000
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

	half := strokeWidth / ftTwoF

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
		return TileRect{X0: 0, Y0: 0, X1: 0, Y1: 0}, false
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
func ftTileAxisStarts(modes [ftPairLen]string, boxDims, tileDims, positions, boxStarts [ftPairLen]float64,
	coverSpans [ftPairLen][ftPairLen]float64) [][]float64 {
	startsAxes := make([][]float64, 0, ftPairLen)

	for axisIdx := range ftPairLen {
		axisStarts := ftAxisStarts(modes[axisIdx], boxStarts[axisIdx], boxDims[axisIdx],
			tileDims[axisIdx], boxStarts[axisIdx]+positions[axisIdx],
			coverSpans[axisIdx][0], coverSpans[axisIdx][1])
		startsAxes = append(startsAxes, axisStarts)
	}

	return startsAxes
}

func ftTileCountsOK(startsAxes [][]float64) bool {
	return len(startsAxes[0]) != 0 && len(startsAxes[1]) != 0 &&
		len(startsAxes[0])*len(startsAxes[1]) <= ftMaxTiles
}

func TileRects(spec FillTileSpec, box, cover TileRect, nat NaturalTileSize) ([]TileRect, bool) {
	boxDims := [ftPairLen]float64{box.W(), box.H()}
	if boxDims[0] <= ftTileEpsilon || boxDims[1] <= ftTileEpsilon {
		return nil, false
	}

	sizeW, sizeH, sizeOK := ftTileSize(spec.Size, boxDims[0], boxDims[1], nat)
	if !sizeOK {
		return nil, false
	}

	modeX, modeY, modesOK := ftRepeatModes(spec.Repeat)
	if !modesOK {
		return nil, false
	}

	var tileDims [ftPairLen]float64

	var modes [ftPairLen]string

	var positions [ftPairLen]float64

	tileDims[0], tileDims[1] = sizeW, sizeH
	modes[0], modes[1] = modeX, modeY

	for axisIdx := range ftPairLen {
		tileDims[axisIdx] = ftRoundTileSize(modes[axisIdx], boxDims[axisIdx], tileDims[axisIdx])
	}

	posX, posY, positionOK := ftTilePosition(spec.Position, boxDims[0]-tileDims[0], boxDims[1]-tileDims[1])
	if !positionOK {
		return nil, false
	}

	positions[0], positions[1] = posX, posY

	boxStarts := [ftPairLen]float64{box.X0, box.Y0}
	coverSpans := [ftPairLen][ftPairLen]float64{{cover.X0, cover.X1}, {cover.Y0, cover.Y1}}

	startsAxes := ftTileAxisStarts(modes, boxDims, tileDims, positions, boxStarts, coverSpans)

	if !ftTileCountsOK(startsAxes) {
		return nil, false
	}

	return ftTileGridRects(startsAxes[0], startsAxes[1], tileDims[0], tileDims[1]), true
}

func ftRoundTileSize(mode string, boxLen, tileLen float64) float64 {
	if mode != ftRepeatRound {
		return tileLen
	}

	return boxLen / math.Max(1, math.Round(boxLen/tileLen))
}

func ftTileGridRects(startsX, startsY []float64, tileW, tileH float64) []TileRect {
	rects := make([]TileRect, 0, len(startsX)*len(startsY))

	for _, startY := range startsY {
		for _, startX := range startsX {
			rects = append(rects, TileRect{X0: startX, Y0: startY, X1: startX + tileW, Y1: startY + tileH})
		}
	}

	return rects
}

func ftTileSize(raw string, boxW, boxH float64, nat NaturalTileSize) (float64, float64, bool) {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	hasNat := nat.W > ftTileEpsilon && nat.H > ftTileEpsilon

	if len(fields) == 0 {
		return ftEmptyTileSize(boxW, boxH, nat, hasNat)
	}

	if fields[0] == ftSizeCover || fields[0] == ftSizeContain {
		return ftCoverTileSize(fields[0], len(fields), boxW, boxH, nat, hasNat)
	}

	if len(fields) > ftPairLen {
		return 0, 0, false
	}

	boxDims := [ftPairLen]float64{boxW, boxH}

	var parsedDims [ftPairLen]float64

	var autoFlags [ftPairLen]bool

	var dimOKs [ftPairLen]bool

	autoFlags[1] = true
	dimOKs[1] = true

	for idx, token := range fields {
		parsedDims[idx], autoFlags[idx], dimOKs[idx] = ftTileDim(token, boxDims[idx])
	}

	if !dimOKs[0] || !dimOKs[1] {
		return 0, 0, false
	}

	width, height := ftResolveAutoTile(parsedDims[0], parsedDims[1], autoFlags[0], autoFlags[1], boxW, boxH, nat, hasNat)

	return width, height, ftTileSizeValid(width, height)
}

func ftEmptyTileSize(boxW, boxH float64, nat NaturalTileSize, hasNat bool) (float64, float64, bool) {
	if hasNat {
		return nat.W, nat.H, true
	}

	return boxW, boxH, true
}

func ftTileDim(token string, full float64) (float64, bool, bool) {
	if token == "auto" {
		return 0, true, true
	}

	if strings.HasSuffix(token, "%") {
		pct, err := strconv.ParseFloat(strings.TrimSuffix(token, "%"), 64)

		return full * pct / ftPercentDiv, false, err == nil && ftFinite(pct) && pct >= 0
	}

	size, sizeOK := ftLength(token)

	return size, false, sizeOK && ftFinite(size) && size >= 0
}

func ftTileSizeValid(width, height float64) bool {
	return ftFinite(width) && ftFinite(height) && width > ftTileEpsilon && height > ftTileEpsilon
}

func ftCoverTileSize(mode string, fieldCount int, boxW, boxH float64,
	nat NaturalTileSize, hasNat bool) (float64, float64, bool) {
	if fieldCount != 1 {
		return 0, 0, false
	}

	if !hasNat {
		return boxW, boxH, true
	}

	scale := math.Min(boxW/nat.W, boxH/nat.H)
	if mode == ftSizeCover {
		scale = math.Max(boxW/nat.W, boxH/nat.H)
	}

	return nat.W * scale, nat.H * scale, true
}

func ftResolveAutoTile(width, height float64, autoW, autoH bool,
	boxW, boxH float64, nat NaturalTileSize, hasNat bool) (float64, float64) {
	switch {
	case autoW && autoH:
		if hasNat {
			return nat.W, nat.H
		}

		return boxW, boxH
	case autoW:
		if hasNat {
			return height * nat.W / nat.H, height
		}

		return boxW, height
	case autoH:
		if hasNat {
			return width, width * nat.H / nat.W
		}

		return width, boxH
	default:
		return width, height
	}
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
		return mode == ftRepeatMode || mode == ftRepeatSpace || mode == ftRepeatRound || mode == ftNoRepeatMode
	}

	switch len(fields) {
	case 0:
		return ftRepeatMode, ftRepeatMode, true
	case 1:
		switch fields[0] {
		case "repeat-x":
			return ftRepeatMode, ftNoRepeatMode, true
		case "repeat-y":
			return ftNoRepeatMode, ftRepeatMode, true
		}

		return fields[0], fields[0], valid(fields[0])
	case ftPairLen:
		return fields[0], fields[1], valid(fields[0]) && valid(fields[1])
	}

	return "", "", false
}

func ftAxisSpaceStarts(boxLo, boxLen, tile, start float64) []float64 {
	count := math.Floor(boxLen/tile + ftTileEpsilon)
	if count < ftPairLen {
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

func ftAxisRepeatStarts(tile, start, coverLo, coverHi float64) []float64 {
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

func ftAxisStarts(mode string, boxLo, boxLen, tile, start, coverLo, coverHi float64) []float64 {
	switch mode {
	case ftNoRepeatMode:
		return []float64{start}
	case ftRepeatSpace:
		return ftAxisSpaceStarts(boxLo, boxLen, tile, start)
	default:
		return ftAxisRepeatStarts(tile, start, coverLo, coverHi)
	}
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

	items := []ftPosItem{}

	for idx := 0; idx < len(tokens); {
		token := tokens[idx]
		idx++

		item := ftPosItem{keyword: "", offset: ""}

		if ftPosKeyword(token) {
			item.keyword = token

			if idx < len(tokens) && !ftPosKeyword(tokens[idx]) {
				item.offset = tokens[idx]
				idx++
			}
		} else {
			item.offset = token
		}

		items = append(items, item)
	}

	xItem, yItem := ftPosAxes(items)
	if xItem == nil || yItem == nil {
		return 0, 0, false
	}

	posX, okX := ftPosResolve(*xItem, freeX, ftPosLeft, ftPosRight)
	posY, okY := ftPosResolve(*yItem, freeY, ftPosTop, ftPosBottom)

	return posX, posY, okX && okY
}

func ftPosKeyword(token string) bool {
	switch token {
	case ftPosLeft, ftPosRight, ftPosTop, ftPosBottom, ftPosCenter:
		return true
	}

	return false
}

func ftPosAxes(items []ftPosItem) (*ftPosItem, *ftPosItem) {
	centered := &ftPosItem{keyword: ftPosCenter, offset: ""}

	switch len(items) {
	case 1:
		item := &items[0]

		switch item.keyword {
		case ftPosTop, ftPosBottom:
			return centered, item
		case ftPosCenter:
			return centered, centered
		}

		return item, centered
	case ftPairLen:
		first, second := &items[0], &items[1]

		if first.keyword == ftPosTop || first.keyword == ftPosBottom ||
			second.keyword == ftPosLeft || second.keyword == ftPosRight {
			first, second = second, first
		}

		return first, second
	}

	return nil, nil
}

func ftPosAmount(item ftPosItem) (float64, bool, bool) {
	if item.offset == "" {
		return 0, false, true
	}

	if strings.HasSuffix(item.offset, "%") {
		pct, err := strconv.ParseFloat(strings.TrimSuffix(item.offset, "%"), 64)

		return pct / ftPercentDiv, true, err == nil && ftFinite(pct)
	}

	value, lengthOK := ftLength(item.offset)

	return value, false, lengthOK && ftFinite(value)
}

func ftPosResolve(item ftPosItem, free float64, near, far string) (float64, bool) {
	value, percent, amountOK := ftPosAmount(item)
	if !amountOK {
		return 0, false
	}

	switch item.keyword {
	case ftPosCenter:
		return free / ftTwoF, true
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

		end, tagOK := ftTagEnd(data, start)
		if !tagOK {
			break
		}

		pos = end + 1

		if bytes.HasPrefix(data[start:], []byte("</")) {
			open, openName = ftCloseCollectedGradient(open, openName, data, start, end)

			continue
		}

		name, attrs, selfClose := ftParseTag(data, start, end)
		open, openName = ftNoteCollectedTag(name, attrs, selfClose, data, start, end, open, openName, grads)
	}

	return grads
}

func ftCloseCollectedGradient(open *ftGradient, openName string,
	data []byte, start, end int) (*ftGradient, string) {
	if open != nil && strings.EqualFold(strings.TrimSpace(string(data[start+2:end])), openName) {
		return nil, openName
	}

	return open, openName
}

func ftNoteCollectedTag(name string, attrs []ftAttr, selfClose bool,
	data []byte, start, end int, open *ftGradient, openName string,
	grads map[string]*ftGradient) (*ftGradient, string) {
	switch {
	case (name == ftLinearGradientLower || name == ftRadialGradientLower) && !selfClose:
		index := ftAttrMap(attrs)
		open, openName = nil, ""

		if gradID, openable := ftOpenableGradientID(index); openable {
			open = &ftGradient{radial: name == ftRadialGradientLower, attrs: index, stops: nil}
			openName = name
			grads[gradID] = open
		}
	case open != nil && name == ftStopTagLower:
		open.stops = append(open.stops, string(data[start:end+1]))
	}

	return open, openName
}

func ftOpenableGradientID(index map[string]string) (string, bool) {
	gradID := index["id"]
	if gradID == "" {
		return "", false
	}

	if index["href"] != "" || index["xlink:href"] != "" {
		return "", false
	}

	if strings.EqualFold(strings.TrimSpace(index["gradientunits"]), "userspaceonuse") {
		return "", false
	}

	return gradID, true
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
	return ftMapGradientWithID(grad, tile, piece, "ft-tile-"+strconv.Itoa(next))
}

func ftMapGradientWithID(grad *ftGradient, tile, piece TileRect, gradientID string) (string, string, bool) {
	if piece.W() <= ftTileEpsilon || piece.H() <= ftTileEpsilon {
		return "", "", false
	}

	pctX := func(fraction float64) string {
		percent := (tile.X0 + fraction*tile.W() - piece.X0) / piece.W() * ftPercentDiv

		return strconv.FormatFloat(percent, 'g', 8, 64) + "%"
	}
	pctY := func(fraction float64) string {
		percent := (tile.Y0 + fraction*tile.H() - piece.Y0) / piece.H() * ftPercentDiv

		return strconv.FormatFloat(percent, 'g', 8, 64) + "%"
	}
	pctR := func(fraction float64) string {
		percent := fraction * math.Max(tile.W(), tile.H()) / math.Max(piece.W(), piece.H()) * ftPercentDiv

		return strconv.FormatFloat(percent, 'g', 8, 64) + "%"
	}

	var head, tail string

	if grad.radial {
		radialHead, headOK := ftRadialGradientHead(grad, gradientID, pctX, pctY, pctR)
		if !headOK {
			return "", "", false
		}

		head, tail = radialHead, ftRadialCloseTag
	} else {
		linearHead, headOK := ftLinearGradientHead(grad, gradientID, pctX, pctY)
		if !headOK {
			return "", "", false
		}

		head, tail = linearHead, ftLinearCloseTag
	}

	return "<defs>" + head + strings.Join(grad.stops, "") + tail + "</defs>", "url(#" + gradientID + ")", true
}

func ftRadialGradientHead(grad *ftGradient, gradientID string,
	pctX, pctY, pctR func(float64) string) (string, bool) {
	centerX, centerOK := ftPercentCoord(grad.attrs["cx"], ftHalf)
	if !centerOK {
		return "", false
	}

	centerY, centerYOK := ftPercentCoord(grad.attrs["cy"], ftHalf)
	if !centerYOK {
		return "", false
	}

	radius, radiusOK := ftPercentCoord(grad.attrs["r"], ftHalf)
	if !radiusOK {
		return "", false
	}

	focalX, focalXOK := ftPercentCoord(grad.attrs["fx"], centerX)
	if !focalXOK {
		return "", false
	}

	focalY, focalYOK := ftPercentCoord(grad.attrs["fy"], centerY)
	if !focalYOK {
		return "", false
	}

	focalRadius, focalRadiusOK := ftPercentCoord(grad.attrs["fr"], 0)
	if !focalRadiusOK {
		return "", false
	}

	head := `<radialGradient id="` + gradientID + `" cx="` + pctX(centerX) + `" cy="` + pctY(centerY) +
		`" r="` + pctR(radius) +
		`" fx="` + pctX(focalX) + `" fy="` + pctY(focalY) + `" fr="` + pctR(focalRadius) + `">`

	return head, true
}

func ftLinearGradientHead(grad *ftGradient, gradientID string,
	pctX, pctY func(float64) string) (string, bool) {
	startX, startXOK := ftPercentCoord(grad.attrs["x1"], 0)
	if !startXOK {
		return "", false
	}

	startY, startYOK := ftPercentCoord(grad.attrs["y1"], 0)
	if !startYOK {
		return "", false
	}

	endX, endXOK := ftPercentCoord(grad.attrs["x2"], 1)
	if !endXOK {
		return "", false
	}

	endY, endYOK := ftPercentCoord(grad.attrs["y2"], 0)
	if !endYOK {
		return "", false
	}

	head := `<linearGradient id="` + gradientID + `" x1="` + pctX(startX) + `" y1="` + pctY(startY) +
		`" x2="` + pctX(endX) + `" y2="` + pctY(endY) + `">`

	return head, true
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
func ftFillTilesMayRewrite(data []byte) bool {
	return bytesContainsFold(data, []byte("fill-repeat")) || bytesContainsFold(data, []byte("fill-size")) ||
		bytesContainsFold(data, []byte("fill-position")) || bytesContainsFold(data, []byte("fill-origin"))
}

func EmulateSVGFillTiles(data []byte) []byte {
	if !ftFillTilesMayRewrite(data) {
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

		end, tagOK := ftTagEnd(data, start)
		if !tagOK {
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
	if !selfClose || name != ftailRectTag {
		return "", next, false
	}

	index := ftAttrMap(attrs)

	grad, spec, baseOK := ftTileRectBase(index, grads)
	if !baseOK {
		return "", next, false
	}

	boxX, boxY := ftNum(index, "x"), ftNum(index, "y")
	boxW, boxH := ftNum(index, "width"), ftNum(index, "height")

	if boxW <= 0 || boxH <= 0 {
		return "", next, false
	}

	rectBox := TileRect{X0: boxX, Y0: boxY, X1: boxX + boxW, Y1: boxY + boxH}

	rects, rectsOK := ftTileRectsForRect(spec, rectBox, index)
	if !rectsOK {
		return "", next, false
	}

	var builder strings.Builder

	next = ftWriteTileRectPieces(&builder, rectBox, grad, rects, index, next)

	if builder.Len() == 0 {
		return "", next, false
	}

	return builder.String(), next, true
}

func ftTileRectsForRect(spec FillTileSpec, rectBox TileRect, index map[string]string) ([]TileRect, bool) {
	// One shape is one fragment, so every fill-break mode places the
	// paint on the shape box itself; the call keeps that rule in one
	// place for a future multi-fragment path.
	placeBox, placementOK := FillBreakPlacement(spec.Break, []TileRect{rectBox}, 0)
	if !placementOK {
		return nil, false
	}

	strokeWidth := ftStrokeWidthOf(index)
	originBox := FillOriginBox(spec.Origin, placeBox, strokeWidth)

	rects, tilesOK := TileRects(spec, originBox, rectBox, NaturalTileSize{W: 0, H: 0})
	if !tilesOK {
		return nil, false
	}

	if len(rects) == 1 && ftSameRect(rects[0], rectBox) {
		return nil, false
	}

	return rects, true
}

func ftWriteTileRectPieces(builder *strings.Builder, rectBox TileRect, grad *ftGradient,
	rects []TileRect, index map[string]string, next int) int {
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

		builder.WriteString(defs)
		ftWriteTileRectPiece(builder, piece, ref, index)
	}

	return next
}

func ftTileRectBase(index map[string]string,
	grads map[string]*ftGradient) (*ftGradient, FillTileSpec, bool) {
	emptySpec := FillTileSpec{Origin: "", Repeat: "", Size: "", Position: "", Break: ""}

	// Rounded corners and a visible stroke keep the authored tag: pieces
	// are sharp rects without stroke here.
	if ftNum(index, "rx") != 0 || ftNum(index, "ry") != 0 {
		return nil, emptySpec, false
	}

	if stroke := strings.TrimSpace(ftFirstStyleOrAttr(index, "stroke")); stroke != "" &&
		!strings.EqualFold(stroke, "none") {
		return nil, emptySpec, false
	}

	spec := ftTileSpecOf(index)
	if !spec.Active() {
		return nil, emptySpec, false
	}

	paint := ftFirstStyleOrAttr(index, "fill")
	if paint == "" {
		paint = ftFirstStyleOrAttr(index, "fill-image")
	}

	fields := strings.Fields(paint)
	if len(fields) == 0 {
		return nil, emptySpec, false
	}

	grad := grads[ftPaintID(fields[0])]
	if grad == nil || len(grad.stops) == 0 {
		return nil, emptySpec, false
	}

	return grad, spec, true
}

func ftWriteTileRectPiece(builder *strings.Builder, piece TileRect, ref string, index map[string]string) {
	builder.WriteString(`<rect x="`)
	builder.WriteString(ftNumText(piece.X0))
	builder.WriteString(`" y="`)
	builder.WriteString(ftNumText(piece.Y0))
	builder.WriteString(`" width="`)
	builder.WriteString(ftNumText(piece.W()))
	builder.WriteString(`" height="`)
	builder.WriteString(ftNumText(piece.H()))
	builder.WriteString(`" fill="`)
	builder.WriteString(ref)
	builder.WriteByte('"')

	if opacity := strings.TrimSpace(index["fill-opacity"]); opacity != "" {
		builder.WriteString(` fill-opacity="`)
		builder.WriteString(opacity)
		builder.WriteByte('"')
	}

	if transform := index["transform"]; transform != "" {
		builder.WriteString(` transform="`)
		builder.WriteString(transform)
		builder.WriteByte('"')
	}

	builder.WriteString("/>")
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
	return math.Abs(a.X0-b.X0) < ftTileCompareEpsilon && math.Abs(a.Y0-b.Y0) < ftTileCompareEpsilon &&
		math.Abs(a.X1-b.X1) < ftTileCompareEpsilon && math.Abs(a.Y1-b.Y1) < ftTileCompareEpsilon
}
