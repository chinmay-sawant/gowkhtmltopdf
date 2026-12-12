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

	tileW, tileH, ok := srTileSize(spec.Size, boxW, boxH, nat)
	if !ok {
		return nil, false
	}

	modeX, modeY, ok := srRepeatModes(spec.Repeat)
	if !ok {
		return nil, false
	}

	if modeX == "round" {
		tileW = boxW / math.Max(1, math.Round(boxW/tileW))
	}

	if modeY == "round" {
		tileH = boxH / math.Max(1, math.Round(boxH/tileH))
	}

	posX, posY, ok := srTilePosition(spec.Position, boxW-tileW, boxH-tileH)
	if !ok {
		return nil, false
	}

	xs := srAxisStarts(modeX, box.X0, boxW, tileW, box.X0+posX, cover.X0, cover.X1)
	ys := srAxisStarts(modeY, box.Y0, boxH, tileH, box.Y0+posY, cover.Y0, cover.Y1)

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

// srTileSize reads a stroke-size value. Without an intrinsic size auto
// is the origin box, and so are cover and contain.
func srTileSize(raw string, boxW, boxH float64, nat NaturalTileSize) (float64, float64, bool) {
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

			return full * pct / 100, false, err == nil && ftFinite(pct) && pct >= 0
		}

		size, ok := srStrokeLength(token)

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

// srRepeatModes reads a stroke-repeat value into one mode per axis:
// repeat, space, round or no-repeat. Empty is repeat on both axes.
func srRepeatModes(raw string) (string, string, bool) {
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

// srAxisStarts lists where the tiles start along one axis. start is
// where the positioned tile begins, boxLo and boxLen the origin box,
// coverLo and coverHi the span the paint has to reach. Space ignores
// start and the cover: it fits floor(boxLen/tile) whole tiles between
// the box edges, or the single positioned tile when fewer than two
// fit. Round reaches here already rescaled to a whole tile count, so
// it tiles like repeat. Nil means more than ftMaxTiles on the axis.
func srAxisStarts(mode string, boxLo, boxLen, tile, start, coverLo, coverHi float64) []float64 {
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
		item := srPosItem{}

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

	posX, okX := srPosResolve(*xItem, freeX, "left", "right")
	posY, okY := srPosResolve(*yItem, freeY, "top", "bottom")

	return posX, posY, okX && okY
}

func srPosKeyword(token string) bool {
	switch token {
	case "left", "right", "top", "bottom", "center":
		return true
	}

	return false
}

func srPosAxes(items []srPosItem) (*srPosItem, *srPosItem) {
	centered := &srPosItem{keyword: "center"}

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

func srPosResolve(item srPosItem, free float64, near, far string) (float64, bool) {
	value, percent, ok := 0.0, false, true

	if item.offset != "" {
		if strings.HasSuffix(item.offset, "%") {
			pct, err := strconv.ParseFloat(strings.TrimSuffix(item.offset, "%"), 64)

			value, percent, ok = pct/100, true, err == nil && ftFinite(pct)
		} else {
			length, okLength := srStrokeLength(item.offset)

			value, ok = length, okLength && ftFinite(length)
		}
	}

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
