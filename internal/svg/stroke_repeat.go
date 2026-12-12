package svg

import (
	"math"
	"strconv"
	"strings"
)

// Stroke repeat and size semantics (phase 101.2.19 stroke-repeat and
// 101.2.20 stroke-size). Upstream grammar: blinkless
// internal/layout/declared_svgpaint.go normalizeSvgPaintDeclared
// (stroke-repeat and stroke-size dispatch to the shared svgPaintRepeat
// and svgPaintSize validators). svgPaintRepeat accepts one keyword
// (repeat-x, repeat-y, repeat, space, round, no-repeat) or two of
// repeat, space, round, no-repeat. svgPaintSize accepts cover, contain,
// or one or two of auto, a non-negative length (px, pt, pc, in, cm, mm,
// q, em, rem, or a bare 0) and a non-negative percentage. The local
// layout port of that grammar lives in internal/layout/svg_strokes.go
// (normalizeSVGStrokeRepeat, normalizeSVGStrokeSize) and bakes the
// first layer onto the shape; a malformed value never reaches here
// through HTML, and a malformed standalone attribute fails the tile
// layout below so the authored tag paints untiled, like upstream.
//
// Upstream tile math: blinkless internal/svg/paint_ext_tile.go
// paintExtReadTile (first layer, lower-cased) and paintExtTileRects,
// which delegate to internal/tilelayout Rects, TileSize, RepeatModes,
// AxisStarts and Position. Lengths convert through paintExtLength in
// internal/svg/paint_ext_emulate.go. This file ports that math for the
// stroke path. The shared fill path in paint_tile.go keeps its px/pt
// only length reader; the stroke path needs the full unit table
// because the grammar above admits pc, in, cm, mm and q, and upstream
// tiles those sizes instead of dropping them.
//
// Size basis: percentages and auto resolve against the origin box
// (the fill box, or the stroke box for stroke-origin stroke-box or
// border-box), never the cover box. A gradient has no intrinsic size,
// so cover, contain and auto give the origin box. Round rescales the
// tile so a whole number of tiles spans the origin box. Space keeps
// the tile size and spreads the starts so the first tile sits at the
// box edge and the last ends flush at the far edge.

func srStrokeLength(raw string) (float64, bool) {
	text := strings.ToLower(strings.TrimSpace(raw))
	factor := 1.0

	for _, unit := range []struct {
		suffix string
		factor float64
	}{
		{"px", 1}, {"pt", 96.0 / 72.0}, {"pc", 16}, {"mm", 96.0 / 25.4},
		{"cm", 96.0 / 2.54}, {"in", 96}, {"q", 96.0 / 101.6},
	} {
		if strings.HasSuffix(text, unit.suffix) {
			text = strings.TrimSuffix(text, unit.suffix)
			factor = unit.factor

			break
		}
	}

	num, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(num) || math.IsInf(num, 0) {
		return 0, false
	}

	return num * factor, true
}

// srStrokeTileRects lays the stroke tiles out. box is the origin box
// and cover the area the paint has to reach. ok is false for a value
// the layout cannot honor or for more than ftMaxTiles tiles.
func srStrokeTileRects(spec FillTileSpec, box, cover TileRect, nat NaturalTileSize) ([]TileRect, bool) {
	boxW, boxH := box.W(), box.H()
	if boxW <= ftTileEpsilon || boxH <= ftTileEpsilon {
		return nil, false
	}

	tileW, tileH, sizeOK := srTileSize(spec.Size, boxW, boxH, nat)
	if !sizeOK {
		return nil, false
	}

	modeX, modeY, modesOK := srRepeatModes(spec.Repeat)
	if !modesOK {
		return nil, false
	}

	tileW = srRoundTileSize(modeX, boxW, tileW)
	tileH = srRoundTileSize(modeY, boxH, tileH)

	posX, posY, positionOK := srTilePosition(spec.Position, boxW-tileW, boxH-tileH)
	if !positionOK {
		return nil, false
	}

	startsX := srAxisStarts(modeX, box.X0, boxW, tileW, box.X0+posX, cover.X0, cover.X1)
	startsY := srAxisStarts(modeY, box.Y0, boxH, tileH, box.Y0+posY, cover.Y0, cover.Y1)

	if len(startsX) == 0 || len(startsY) == 0 || len(startsX)*len(startsY) > ftMaxTiles {
		return nil, false
	}

	return srTileGridRects(startsX, startsY, tileW, tileH), true
}

func srRoundTileSize(mode string, boxLen, tileLen float64) float64 {
	if mode != ftRepeatRound {
		return tileLen
	}

	return boxLen / math.Max(1, math.Round(boxLen/tileLen))
}

func srTileGridRects(startsX, startsY []float64, tileW, tileH float64) []TileRect {
	rects := make([]TileRect, 0, len(startsX)*len(startsY))

	for _, startY := range startsY {
		for _, startX := range startsX {
			rects = append(rects, TileRect{X0: startX, Y0: startY, X1: startX + tileW, Y1: startY + tileH})
		}
	}

	return rects
}

// srTileSize reads a stroke-size value. Without an intrinsic size auto
// is the origin box, and so are cover and contain.
func srTileSize(raw string, boxW, boxH float64, nat NaturalTileSize) (float64, float64, bool) {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	hasNat := nat.W > ftTileEpsilon && nat.H > ftTileEpsilon

	if len(fields) == 0 {
		return srEmptyTileSize(boxW, boxH, nat, hasNat)
	}

	if fields[0] == ftSizeCover || fields[0] == ftSizeContain {
		return srCoverTileSize(fields[0], len(fields), boxW, boxH, nat, hasNat)
	}

	return srAutoTileSize(fields, boxW, boxH, nat, hasNat)
}

func srAutoTileSize(fields []string, boxW, boxH float64, nat NaturalTileSize, hasNat bool) (float64, float64, bool) {
	if len(fields) > ftPairLen {
		return 0, 0, false
	}

	width, autoW, okW := srTileDim(fields[0], boxW)

	height, autoH, okH := 0.0, true, true
	if len(fields) == ftPairLen {
		height, autoH, okH = srTileDim(fields[1], boxH)
	}

	if !okW || !okH {
		return 0, 0, false
	}

	width, height = srResolveAutoTile(width, height, autoW, autoH, boxW, boxH, nat, hasNat)

	return width, height, srTileSizeValid(width, height)
}

func srEmptyTileSize(boxW, boxH float64, nat NaturalTileSize, hasNat bool) (float64, float64, bool) {
	if hasNat {
		return nat.W, nat.H, true
	}

	return boxW, boxH, true
}

func srTileDim(token string, full float64) (float64, bool, bool) {
	if token == "auto" {
		return 0, true, true
	}

	if strings.HasSuffix(token, "%") {
		pct, err := strconv.ParseFloat(strings.TrimSuffix(token, "%"), 64)

		return full * pct / ftPercentDiv, false, err == nil && ftFinite(pct) && pct >= 0
	}

	size, sizeOK := srStrokeLength(token)

	return size, false, sizeOK && ftFinite(size) && size >= 0
}

func srTileSizeValid(width, height float64) bool {
	return ftFinite(width) && ftFinite(height) && width > ftTileEpsilon && height > ftTileEpsilon
}

func srCoverTileSize(mode string, fieldCount int, boxW, boxH float64,
	nat NaturalTileSize, hasNat bool,
) (float64, float64, bool) {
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

func srResolveAutoTile(width, height float64, autoW, autoH bool,
	boxW, boxH float64, nat NaturalTileSize, hasNat bool,
) (float64, float64) {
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

// srRepeatModes reads a stroke-repeat value into one mode per axis:
// repeat, space, round or no-repeat. Empty is repeat on both axes.
func srRepeatModes(raw string) (string, string, bool) {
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

// srAxisStarts lists where the tiles start along one axis. start is
// where the positioned tile begins, boxLo and boxLen the origin box,
// coverLo and coverHi the span the paint has to reach. Space ignores
// start and the cover: it fits floor(boxLen/tile) whole tiles between
// the box edges, or the single positioned tile when fewer than two
// fit. Round reaches here already rescaled to a whole tile count, so
// it tiles like repeat. Nil means more than ftMaxTiles on the axis.
func srAxisStarts(mode string, boxLo, boxLen, tile, start, coverLo, coverHi float64) []float64 {
	switch mode {
	case ftNoRepeatMode:
		return []float64{start}
	case ftRepeatSpace:
		return srSpaceStarts(boxLo, boxLen, tile, start)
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

func srSpaceStarts(boxLo, boxLen, tile, start float64) []float64 {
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

type srPosItem struct {
	keyword string
	offset  string
}

// srTilePosition resolves a stroke-position value against the free
// space of each axis (origin box minus tile).
func srTilePosition(raw string, freeX, freeY float64) (float64, float64, bool) {
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	if len(tokens) == 0 {
		return 0, 0, true
	}

	var items []srPosItem

	for idx := 0; idx < len(tokens); idx++ {
		item := srPosItem{keyword: "", offset: ""}

		if srPosKeyword(tokens[idx]) {
			item.keyword = tokens[idx]

			if idx+1 < len(tokens) && !srPosKeyword(tokens[idx+1]) {
				item.offset = tokens[idx+1]
				idx++
			}
		} else {
			item.offset = tokens[idx]
		}

		items = append(items, item)
	}

	xItem, yItem := srPosAxes(items)
	if xItem == nil || yItem == nil {
		return 0, 0, false
	}

	posX, okX := srPosResolve(*xItem, freeX, ftPosLeft, ftPosRight)
	posY, okY := srPosResolve(*yItem, freeY, ftPosTop, ftPosBottom)

	return posX, posY, okX && okY
}

func srPosKeyword(token string) bool {
	switch token {
	case ftPosLeft, ftPosRight, ftPosTop, ftPosBottom, ftPosCenter:
		return true
	}

	return false
}

func srPosAxes(items []srPosItem) (*srPosItem, *srPosItem) {
	centered := &srPosItem{keyword: ftPosCenter, offset: ""}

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

func srPosAmount(item srPosItem) (float64, bool, bool) {
	if item.offset == "" {
		return 0, false, true
	}

	if strings.HasSuffix(item.offset, "%") {
		pct, err := strconv.ParseFloat(strings.TrimSuffix(item.offset, "%"), 64)

		return pct / ftPercentDiv, true, err == nil && ftFinite(pct)
	}

	length, lengthOK := srStrokeLength(item.offset)

	return length, false, lengthOK && ftFinite(length)
}

func srPosResolve(item srPosItem, free float64, near, far string) (float64, bool) {
	value, percent, amountOK := srPosAmount(item)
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
