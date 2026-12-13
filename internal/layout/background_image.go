//nolint:varnamelen,cyclop,wsl,nlreturn,funlen,mnd,goconst,gocognit // background layers
package layout

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const (
	backgroundURLPrefix = "url("
	gradientFuncMark    = "gradient("
	maxBackgroundTiles  = 1024
)

// backgroundPaintEnabled reports whether one element's background color and
// background-image layers may paint. Options.Background is the document-wide
// print setting (economy mode: backgrounds stay off unless requested);
// print-color-adjust: exact (or legacy color-adjust: exact) opts a single
// element out of that economy and forces its own backgrounds to paint.
//
// The background-color gates in inline_paint.go, layout_chrome.go, and
// layout_tables.go still read e.opts.Background directly and must call this
// helper instead to honor exact for fills.
func (e *engine) backgroundPaintEnabled(sty *ResolvedStyle) bool {
	if e.opts.Background {
		return true
	}

	return sty != nil && sty.ColorAdjust == colorAdjustExact
}

// appendBackgroundImage paints all background-image layers (gradients, images)
// with position, size, repeat, origin, and clip.
//
//nolint:gocyclo // appendBackgroundImage keeps its decision branches together
func (e *engine) appendBackgroundImage(
	dst []Op, sty ResolvedStyle, posX, posY, width, height float64,
) []Op {
	if !e.backgroundPaintEnabled(&sty) || width <= 0 || height <= 0 || sty.BackgroundImage == "" {
		return dst
	}

	layers := splitCommaLayers(sty.BackgroundImage)
	if len(layers) == 0 {
		return dst
	}
	repeatX, repeatY := backgroundRepeatAxes(sty)

	originX, originY, originW, originH := resolveBackgroundOriginBox(sty, posX, posY, width, height)
	if originW <= 0 || originH <= 0 {
		originX, originY, originW, originH = posX, posY, width, height
	}
	// Backgrounds always paint inside the background-clip box (CSS Backgrounds).
	clipX, clipY, clipW, clipH := resolveBackgroundClipBox(sty, posX, posY, width, height)
	if clipW <= 0 || clipH <= 0 {
		clipX, clipY, clipW, clipH = posX, posY, width, height
	}
	clip := clipRect{x: clipX, y: clipY, w: clipW, h: clipH}

	// Fixed layers position against the page content box (see
	// background_fixed.go for the bounded model). A clip-path shape on
	// the same element keeps scroll behavior: its mask is baked against
	// the element box at layout time and cannot follow a page anchor.
	_, hasClipPathShape := e.clipShapeForStyle(sty, width, height)
	pageOriginY, pageW, pageH, pageStart, pageKnown := fixedPageOrigin(e, posY)

	layerStart := len(dst)
	for i := len(layers) - 1; i >= 0; i-- {
		layer := strings.TrimSpace(layers[i])
		if layer == "" || strings.EqualFold(layer, cssDisplayNone) {
			continue
		}

		layerOriginX, layerOriginY, layerOriginW, layerOriginH := originX, originY, originW, originH
		layerFixed := bgAttachmentForLayer(sty.BackgroundAttachment, i) == fieldSizingFixed &&
			pageKnown && !hasClipPathShape

		if layerFixed {
			layerOriginX, layerOriginY, layerOriginW, layerOriginH = 0, pageOriginY, pageW, pageH
		}

		if isGradientFunc(layer) {
			dst = e.appendGradientLayer(
				dst, sty, layer, i, layerOriginX, layerOriginY, layerOriginW, layerOriginH,
				repeatX, repeatY, clip, layerFixed,
			)

			continue
		}

		src := backgroundImageSrc(layer)
		if src == "" {
			continue
		}

		ref := e.resolveImageWith(src, sty.LinkParameters)
		if ref == nil || ref.data == nil {
			continue
		}

		// Bitmap pixels are CSS px; match <img> / inline image sizing (pxToPt).
		imgW := e.scalePt(pxToPt(float64(ref.w)))
		imgH := e.scalePt(pxToPt(float64(ref.h)))
		if imgW <= 0 {
			imgW = layerOriginW
		}
		if imgH <= 0 {
			imgH = layerOriginH
		}

		sizeSpec := backgroundSizeForLayer(sty.BackgroundSize, i)
		destW, destH := resolveBackgroundSize(sizeSpec, layerOriginW, layerOriginH, imgW, imgH)
		if (sizeSpec == "" || strings.EqualFold(sizeSpec, "auto")) &&
			(strings.EqualFold(repeatX, backgroundRepeatRepeat) ||
				strings.EqualFold(repeatY, backgroundRepeatRepeat)) {
			if imgW > 0 && imgH > 0 {
				destW, destH = imgW, imgH
			}
		}
		destX, destY := resolveBackgroundPositionForStyle(
			sty, layerOriginX, layerOriginY, layerOriginW, layerOriginH, destW, destH,
		)

		baseOp := (Op{ //nolint:exhaustruct // intentional zero fields
			Kind:         OpImage,
			X:            destX,
			Y:            destY,
			W:            destW,
			H:            destH,
			IsJPEG:       ref.isJPEG,
			IsBackground: true,
		}).withImage(ref.data, ref.w, ref.h, "").withBlendMode(
			backgroundBlendModeForLayer(sty.BackgroundBlendMode, i),
		)
		if sty.Filter != "" {
			filters := parseFilterList(sty.Filter, sty.Color, sty.FontSize)
			baseOp.setImage(applyImageFilterToImage(baseOp.Image, filters), ref.w, ref.h, "")
		}

		if layerFixed && destW > 0 && destH > 0 {
			dst = appendFixedTemplate(
				dst, baseOp, clip, destX, destY, destW, destH,
				pageStart, pageW, pageH, repeatX, repeatY,
			)

			continue
		}

		dst = tileBackgroundRepeat(
			dst, baseOp, repeatX, repeatY, clip,
			clipRect{x: layerOriginX, y: layerOriginY, w: layerOriginW, h: layerOriginH}, destX, destY, destW, destH,
		)
	}
	// Clip every layer (including no-repeat / cover overflow) to background-clip.
	clipOpsSlice(dst[layerStart:], clip)

	// clip-path basic shapes and settled url(#id) references mask the raster
	// layers of this element. Unsupported or invalid values parse to no
	// shape and leave the ops untouched.
	if clipShape, ok := e.clipShapeForStyle(sty, width, height); ok {
		maskClipPathOps(dst[layerStart:], withClipRule(clipShape, sty.ClipRule), posX, posY, width, height)
	}

	return dst
}

// appendGradientLayer renders one gradient background layer, applies the
// element filter, and tiles it across the clip box.
func (e *engine) appendGradientLayer(
	dst []Op, sty ResolvedStyle, layer string, layerIndex int,
	originX, originY, originW, originH float64,
	repeatX, repeatY string, clip clipRect, layerFixed bool,
) []Op {
	sizeSpec := backgroundSizeForLayer(sty.BackgroundSize, layerIndex)
	destW, destH := resolveBackgroundSize(sizeSpec, originW, originH, originW, originH)
	if sizeSpec == "" || strings.EqualFold(sizeSpec, "auto") {
		destW, destH = originW, originH
	}

	destX, destY := resolveBackgroundPositionForStyle(
		sty, originX, originY, originW, originH, destW, destH,
	)
	pngData, imgW, imgH, ok := renderGradientPNG(layer, destW, destH, sty.Color)
	if !ok {
		return dst
	}

	baseOp := (Op{ //nolint:exhaustruct // intentional zero fields
		Kind:         OpImage,
		X:            destX,
		Y:            destY,
		W:            destW,
		H:            destH,
		IsJPEG:       false,
		IsBackground: true,
	}).withImage(pngData, imgW, imgH, "").withBlendMode(
		backgroundBlendModeForLayer(sty.BackgroundBlendMode, layerIndex),
	)
	if sty.Filter != "" {
		filters := parseFilterList(sty.Filter, sty.Color, sty.FontSize)
		baseOp.setImage(applyImageFilterToImage(baseOp.Image, filters), imgW, imgH, "")
	}

	if layerFixed && destW > 0 && destH > 0 {
		// A fixed origin starts at the anchor page top, so originY is
		// the page start the template anchor is measured from.
		return appendFixedTemplate(
			dst, baseOp, clip, destX, destY, destW, destH,
			originY, originW, originH, repeatX, repeatY,
		)
	}

	return tileBackgroundRepeat(
		dst, baseOp, repeatX, repeatY, clip,
		clipRect{x: originX, y: originY, w: originW, h: originH}, destX, destY, destW, destH,
	)
}

// backgroundSizeForLayer picks the comma-separated background-size token for
// layer index (0 = first declared layer, topmost, per CSS Backgrounds).
func backgroundSizeForLayer(sizeSpec string, layerIndex int) string {
	parts := splitCommaLayers(sizeSpec)
	if len(parts) == 0 {
		return sizeSpec
	}
	if len(parts) == 1 {
		return strings.TrimSpace(parts[0])
	}
	if layerIndex < 0 {
		layerIndex = 0
	}
	return strings.TrimSpace(parts[layerIndex%len(parts)])
}

func resolveBackgroundClipBox(
	sty ResolvedStyle, posX, posY, width, height float64,
) (float64, float64, float64, float64) {
	keyword := strings.ToLower(strings.TrimSpace(sty.BackgroundClip))
	if keyword == "" || keyword == "border-box" {
		return posX, posY, width, height
	}

	return backgroundBoxForKeyword(keyword, sty, posX, posY, width, height)
}

func resolveBackgroundOriginBox(
	sty ResolvedStyle, posX, posY, width, height float64,
) (float64, float64, float64, float64) {
	keyword := strings.ToLower(strings.TrimSpace(sty.BackgroundOrigin))

	return backgroundBoxForKeyword(keyword, sty, posX, posY, width, height)
}

func backgroundBoxForKeyword(
	keyword string, sty ResolvedStyle, posX, posY, width, height float64,
) (float64, float64, float64, float64) {
	switch keyword {
	case "content-box":
		x := posX + sty.BorderLeft.Width + sty.PaddingLeft
		y := posY + sty.BorderTop.Width + sty.PaddingTop
		w := width - sty.BorderLeft.Width - sty.BorderRight.Width - sty.PaddingLeft - sty.PaddingRight
		h := height - sty.BorderTop.Width - sty.BorderBottom.Width - sty.PaddingTop - sty.PaddingBottom

		return x, y, math.Max(0, w), math.Max(0, h)
	case "border-box":
		return posX, posY, width, height
	case "text":
		// background-clip:text clips to glyph bounds; PDF path requires vector
		// text clip which we approximate as content-box (conservative) since
		// no glyph vector clipping is implemented. Treat as content-box.
		x := posX + sty.BorderLeft.Width + sty.PaddingLeft
		y := posY + sty.BorderTop.Width + sty.PaddingTop
		w := width - sty.BorderLeft.Width - sty.BorderRight.Width - sty.PaddingLeft - sty.PaddingRight
		h := height - sty.BorderTop.Width - sty.BorderBottom.Width - sty.PaddingTop - sty.PaddingBottom

		return x, y, math.Max(0, w), math.Max(0, h)
	default: // padding-box (also the background-origin initial value)
		x := posX + sty.BorderLeft.Width
		y := posY + sty.BorderTop.Width
		w := width - sty.BorderLeft.Width - sty.BorderRight.Width
		h := height - sty.BorderTop.Width - sty.BorderBottom.Width

		return x, y, math.Max(0, w), math.Max(0, h)
	}
}

func resolveBackgroundSize(sizeSpec string, originW, originH, imgW, imgH float64) (float64, float64) {
	spec := strings.ToLower(strings.TrimSpace(sizeSpec))
	switch spec {
	case "cover":
		scale := math.Max(originW/imgW, originH/imgH)
		return imgW * scale, imgH * scale
	case "contain":
		scale := math.Min(originW/imgW, originH/imgH)
		return imgW * scale, imgH * scale
	case "", "auto":
		return imgW, imgH
	}

	parts := strings.Fields(spec)
	if len(parts) == 1 {
		w := parseBgDim(parts[0], originW, imgW)
		h := imgH * (w / imgW)
		return w, h
	}
	if len(parts) >= 2 {
		widthAuto := parts[0] == "auto"
		heightAuto := parts[1] == "auto"

		switch {
		case widthAuto && heightAuto:
			return imgW, imgH
		case widthAuto:
			h := parseBgDim(parts[1], originH, imgH)
			if imgH > 0 {
				return imgW * (h / imgH), h
			}

			return imgW, h
		case heightAuto:
			w := parseBgDim(parts[0], originW, imgW)
			if imgW > 0 {
				return w, imgH * (w / imgW)
			}

			return w, imgH
		default:
			w := parseBgDim(parts[0], originW, imgW)
			h := parseBgDim(parts[1], originH, imgH)

			return w, h
		}
	}

	return originW, originH
}

func parseBgDim(token string, containerDim, fallback float64) float64 {
	token = strings.TrimSpace(token)
	if token == "auto" || token == "" {
		return fallback
	}
	if strings.HasSuffix(token, "%") {
		if val, err := strconv.ParseFloat(strings.TrimSuffix(token, "%"), 64); err == nil {
			return containerDim * val / 100.0
		}
	}
	if val, unit, ok := css.ParseLength(token); ok {
		if pt, converted := lengthToPt(val, unit, 12); converted {
			return pt
		}
		return val
	}
	return fallback
}

// resolveBackgroundPositionForStyle resolves the background position for one
// element. background-position-block/inline share BackgroundPosX/Y with the
// physical longhands (style_properties.go maps inline to X and block to Y),
// so in a vertical writing mode the stored pair is swapped at resolve time:
// the inline axis is physical Y and the block axis is physical X there.
// Trade-off: physical x/y positions in vertical writing swap too, because
// the shared fields cannot tell the two spellings apart. The exact fix is
// separate logical fields in style.go plus a writing-mode-aware applier in
// style_properties.go; until that lands, the swap covers the logical
// longhands this row is about.
func resolveBackgroundPositionForStyle(
	sty ResolvedStyle, originX, originY, originW, originH, destW, destH float64,
) (float64, float64) {
	specX, specY := sty.BackgroundPosX, sty.BackgroundPosY

	if backgroundRepeatIsVerticalWritingMode(sty.WritingMode) {
		specX, specY = specY, specX
	}

	return resolveBackgroundPosition(
		specX, specY, originX, originY, originW, originH, destW, destH,
	)
}

func resolveBackgroundPosition(
	posSpecX, posSpecY string, originX, originY, originW, originH, destW, destH float64,
) (float64, float64) {
	specX := strings.ToLower(strings.TrimSpace(posSpecX))
	specY := strings.ToLower(strings.TrimSpace(posSpecY))

	// A combined 3- or 4-token position stored in one field (the form the
	// style_properties.go split patch will produce from
	// "right 10pt bottom 12pt") is split into per-axis specs here. The
	// current applier keeps only the first two tokens, so this path is
	// reached today only through the per-axis longhands.
	if len(strings.Fields(specX)) >= 3 {
		if x, y, ok := ParseBackgroundPosition(specX); ok {
			specX, specY = x, y
		}
	} else if len(strings.Fields(specY)) >= 3 {
		if x, y, ok := ParseBackgroundPosition(specY); ok {
			specX, specY = x, y
		}
	}

	// Two-value keyword order may put the vertical keyword first
	// ("bottom right"), and a lone vertical keyword ("top") leaves the
	// implied center in the Y slot. Normalize the pair before the axis
	// switches so those forms land on the intended axes.
	if (specX == "top" || specX == "bottom") &&
		(specY == "left" || specY == "right" || specY == "center" || specY == "") {
		specX, specY = specY, specX
	}

	offX := backgroundAxisOffset(specX, originW, destW, true)
	offY := backgroundAxisOffset(specY, originH, destH, false)

	return originX + offX, originY + offY
}

// backgroundAxisOffset resolves one axis spec. A spec is a single token
// (keyword, percentage, or length) or a keyword plus offset pair such as
// "right 10pt" from the edge-offset position syntax: the offset moves the
// tile inward from the named edge, with percentages taken over the free
// space (area minus tile size), matching the plain percentage form.
func backgroundAxisOffset(spec string, originDim, destDim float64, horizontal bool) float64 {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(spec)))
	free := originDim - destDim

	if len(fields) == 2 {
		if offset, ok := backgroundPairOffset(fields[1], free); ok {
			switch fields[0] {
			case backgroundStartKeyword(horizontal):
				return offset
			case backgroundEndKeyword(horizontal):
				return free - offset
			case "center":
				return free/2.0 + offset
			}
		}

		fields = fields[:1]
	}

	if len(fields) == 0 {
		return 0
	}

	switch fields[0] {
	case "center", "50%":
		return free / 2.0
	case backgroundEndKeyword(horizontal), "100%", "end":
		return free
	case backgroundStartKeyword(horizontal), "0%", "", "start":
		return 0
	default:
		if strings.HasSuffix(fields[0], "%") {
			if val, err := strconv.ParseFloat(strings.TrimSuffix(fields[0], "%"), 64); err == nil {
				return free * val / 100.0
			}

			return 0
		}

		if val, unit, ok := css.ParseLength(fields[0]); ok {
			if pt, converted := lengthToPt(val, unit, 12); converted {
				return pt
			}
		}

		return 0
	}
}

func backgroundStartKeyword(horizontal bool) string {
	if horizontal {
		return "left"
	}

	return "top"
}

func backgroundEndKeyword(horizontal bool) string {
	if horizontal {
		return "right"
	}

	return "bottom"
}

// backgroundPairOffset resolves the offset token of an edge-offset pair.
// Percentages are over the free space on that axis.
func backgroundPairOffset(token string, free float64) (float64, bool) {
	if strings.HasSuffix(token, "%") {
		val, err := strconv.ParseFloat(strings.TrimSuffix(token, "%"), 64)
		if err != nil {
			return 0, false
		}

		return free * val / 100.0, true
	}

	val, unit, ok := css.ParseLength(token)
	if !ok {
		return 0, false
	}

	pt, converted := lengthToPt(val, unit, 12)

	return pt, converted
}

// ParseBackgroundPosition splits a 1- to 4-token background-position value
// into per-axis specs understood by resolveBackgroundPosition: a plain axis
// token, or a keyword plus offset pair ("right 10pt"). It reports false for
// values outside the position grammar the cascade gate accepts
// (validBackgroundPositionValue). Exported for the style_properties.go
// applier patch: that applier currently keeps only the first two tokens of
// "right 10pt bottom 12pt", dropping the vertical pair entirely.
func ParseBackgroundPosition(value string) (string, string, bool) {
	toks := strings.Fields(strings.ToLower(strings.TrimSpace(value)))

	switch len(toks) {
	case 0:
		return "", "", false
	case 1:
		return toks[0], "center", true
	case 2:
		return toks[0], toks[1], true
	case 3:
		return parseBackgroundPositionTriple(toks)
	case 4:
		return parseBackgroundPositionQuad(toks)
	default:
		return "", "", false
	}
}

func backgroundKeywordAxis(token string) byte {
	switch token {
	case "left", "right":
		return 'x'
	case "top", "bottom":
		return 'y'
	case "center":
		return 'c'
	default:
		return 0
	}
}

func parseBackgroundPositionTriple(toks []string) (string, string, bool) {
	first, second, third := toks[0], toks[1], toks[2]
	firstAxis, secondAxis, thirdAxis := backgroundKeywordAxis(first),
		backgroundKeywordAxis(second), backgroundKeywordAxis(third)

	// "left 10pt top" and "10pt bottom 12pt": the offset pairs with the
	// keyword next to it and the lone keyword owns the other axis.
	if firstAxis == 'x' && secondAxis == 0 && thirdAxis == 'y' {
		return first + " " + second, third, true
	}

	if firstAxis == 0 && secondAxis == 'y' && thirdAxis == 0 {
		return first, second + " " + third, true
	}

	if firstAxis == 'y' && secondAxis == 0 && thirdAxis == 'x' {
		return third, first + " " + second, true
	}

	// "left top 10pt": the trailing offset pairs with the vertical keyword.
	if firstAxis == 'x' && secondAxis == 'y' && thirdAxis == 0 {
		return first, second + " " + third, true
	}

	if firstAxis == 'y' && secondAxis == 'x' && thirdAxis == 0 {
		return second + " " + third, first, true
	}

	return "", "", false
}

func parseBackgroundPositionQuad(toks []string) (string, string, bool) {
	pairA := toks[0] + " " + toks[1]
	pairB := toks[2] + " " + toks[3]
	axisA := backgroundKeywordAxis(toks[0])
	axisB := backgroundKeywordAxis(toks[2])

	// Both offset tokens must be lengths or percentages, not keywords.
	if backgroundKeywordAxis(toks[1]) != 0 || backgroundKeywordAxis(toks[3]) != 0 {
		return "", "", false
	}

	switch {
	case axisA == 'x' && axisB == 'y':
		return pairA, pairB, true
	case axisA == 'y' && axisB == 'x':
		return pairB, pairA, true
	case axisA == 'c' && axisB == 'y':
		return pairA, pairB, true
	case axisA == 'c' && axisB == 'x':
		return pairB, pairA, true
	case axisA == 'y' && axisB == 'c':
		return pairB, pairA, true
	case axisA == 'x' && axisB == 'c':
		return pairA, pairB, true
	default:
		return "", "", false
	}
}

// background-attachment:fixed positions against the page content box and
// repaints per fragment page (bounded model in background_fixed.go, row
// 100.1.2). Layout emits one template op per fixed layer there; Paint
// expands it into per-page tiles with this tiling math. Scroll and local
// layers tile here directly against the element origin box.
//
// Tiling is anchored on the positioned tile (destX/destY, resolved against
// the background-origin positioning area) and covers the background-clip
// painting area. The origin box is never a clip bound: a no-repeat image may
// overflow the positioning area and paint out to the clip edge. The space
// and round modes distribute over the positioning area (origin), per CSS
// Backgrounds: space keeps the natural tile size and spreads whole tiles
// edge to edge, round rescales tiles so an integer count fills the area.
func tileBackgroundRepeat(
	dst []Op, baseOp Op, repeatX, repeatY string,
	clip, origin clipRect, destX, destY, destW, destH float64,
) []Op {
	if destW <= 0 || destH <= 0 {
		return append(dst, baseOp)
	}

	axisX := backgroundTileAxis(repeatX, destX, origin.x, origin.w, clip.x, clip.w, destW)
	axisY := backgroundTileAxis(repeatY, destY, origin.y, origin.h, clip.y, clip.h, destH)
	emitted := 0

	for yi := range axisY.count {
		for xi := range axisX.count {
			if emitted >= maxBackgroundTiles {
				return dst
			}

			op := baseOp
			op.X = axisX.first + float64(xi)*axisX.step
			op.W = axisX.size
			op.Y = axisY.first + float64(yi)*axisY.step
			op.H = axisY.size
			clipOpToPaintArea(&op, clip)

			if op.W > 0 && op.H > 0 {
				dst = append(dst, op)
				emitted++
			}
		}
	}

	return dst
}

// bgTileAxis lays out the tiles on one axis: first tile origin, step between
// tile origins, tile size, and tile count. Arithmetic only; no allocation.
type bgTileAxis struct {
	first float64
	step  float64
	size  float64
	count int
}

func backgroundTileAxis(
	mode string, anchor, areaStart, areaLen, clipStart, clipLen, tile float64,
) bgTileAxis {
	switch mode {
	case backgroundRepeatRepeat:
		first := tileCoverStart(anchor, clipStart, tile)
		count := int(math.Ceil((clipStart + clipLen - first) / tile))

		if count < 1 {
			count = 1
		}

		return bgTileAxis{first: first, step: tile, size: tile, count: count}
	case "space":
		count := int(math.Floor(areaLen / tile))

		if count <= 1 {
			// One tile at most fits whole: it keeps the positioned
			// anchor and the clip cuts any overflow.
			return bgTileAxis{first: anchor, step: tile, size: tile, count: 1}
		}

		gap := (areaLen - float64(count)*tile) / float64(count-1)

		return bgTileAxis{first: areaStart, step: tile + gap, size: tile, count: count}
	case borderRepeatRound:
		count := int(math.Round(areaLen / tile))

		if count < 1 {
			count = 1
		}

		size := areaLen / float64(count)

		return bgTileAxis{first: areaStart, step: size, size: size, count: count}
	default: // no-repeat and unrecognized modes paint the one positioned tile
		return bgTileAxis{first: anchor, step: tile, size: tile, count: 1}
	}
}

// tileCoverStart returns the first tile position at or before coverStart on
// the grid fixed by the positioned tile at pos, so repeat runs fill the
// painting area on both sides of the positioned tile.
func tileCoverStart(pos, coverStart, tile float64) float64 {
	return pos - math.Ceil((pos-coverStart)/tile)*tile
}

func clipOpToPaintArea(op *Op, clip clipRect) {
	origX, origY, origW, origH := op.X, op.Y, op.W, op.H

	if op.X < clip.x {
		op.W -= clip.x - op.X
		op.X = clip.x
	}

	if op.Y < clip.y {
		op.H -= clip.y - op.Y
		op.Y = clip.y
	}

	if op.X+op.W > clip.x+clip.w {
		op.W = clip.x + clip.w - op.X
	}

	if op.Y+op.H > clip.y+clip.h {
		op.H = clip.y + clip.h - op.Y
	}

	if op.Kind != OpImage || len(op.Image) == 0 || op.W <= 0 || op.H <= 0 || origW <= 0 || origH <= 0 {
		return
	}

	if op.X == origX && op.Y == origY && op.W == origW && op.H == origH {
		return
	}

	cropBackgroundImageOp(op, origX, origY, origW, origH)
}

func cropBackgroundImageOp(op *Op, origX, origY, origW, origH float64) {
	srcImg, err := decodeImageBytes(op.Image)
	if err != nil {
		return
	}

	src := toNRGBA(srcImg)
	bounds := src.Bounds()
	imgW, imgH := bounds.Dx(), bounds.Dy()
	if imgW < 1 || imgH < 1 {
		return
	}

	u0 := clamp01((op.X - origX) / origW)
	v0 := clamp01((op.Y - origY) / origH)
	u1 := clamp01((op.X + op.W - origX) / origW)
	v1 := clamp01((op.Y + op.H - origY) / origH)

	px0 := int(math.Round(u0 * float64(imgW)))
	py0 := int(math.Round(v0 * float64(imgH)))
	px1 := int(math.Round(u1 * float64(imgW)))
	py1 := int(math.Round(v1 * float64(imgH)))

	if px1 <= px0 {
		if px0 < imgW {
			px1 = px0 + 1
		} else {
			px0 = imgW - 1
			px1 = imgW
		}
	}

	if py1 <= py0 {
		if py0 < imgH {
			py1 = py0 + 1
		} else {
			py0 = imgH - 1
			py1 = imgH
		}
	}

	if px0 == 0 && py0 == 0 && px1 == imgW && py1 == imgH {
		return
	}

	cropW, cropH := px1-px0, py1-py0
	out := image.NewNRGBA(image.Rect(0, 0, cropW, cropH))
	for y := range cropH {
		srcOff := src.PixOffset(bounds.Min.X+px0, bounds.Min.Y+py0+y)
		dstOff := out.PixOffset(0, y)
		copy(out.Pix[dstOff:dstOff+cropW*4], src.Pix[srcOff:srcOff+cropW*4])
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return
	}

	op.IsJPEG = false
	op.setImage(buf.Bytes(), cropW, cropH, "")
}

// backgroundImageSrc returns the fetch target for a layer. Accepts url("x"),
// url('x'), url(x), or a bare path. empty / none / gradients yield "".
func backgroundImageSrc(layer string) string {
	if trimmed := strings.TrimSpace(layer); strings.HasPrefix(strings.ToLower(trimmed), "data:") {
		return strings.Trim(trimmed, `"'`)
	}

	layers := splitCommaLayers(layer)
	if len(layers) > 1 {
		layer = layers[0]
	}
	layer = strings.TrimSpace(layer)
	if layer == "" || strings.EqualFold(layer, cssDisplayNone) {
		return ""
	}

	lower := strings.ToLower(layer)
	if idx := strings.Index(lower, backgroundURLPrefix); idx >= 0 {
		return urlFunctionTarget(layer[idx:])
	}

	if strings.Contains(layer, "(") {
		return ""
	}

	switch lower {
	case inheritKeyword, cssKeywordInitial, cssKeywordUnset, cssKeywordRevert:
		return ""
	}

	return strings.Trim(layer, `"'`)
}

// splitCommaLayers splits raw by top-level commas, not splitting commas inside
// quotes or parentheses. Delegates to splitParenArgs helper.
func splitCommaLayers(raw string) []string {
	return splitParenArgs(raw, ',')
}

func urlFunctionTarget(layer string) string {
	start := len(backgroundURLPrefix)
	if len(layer) < start {
		return ""
	}

	inQuote := byte(0)

	for idx := start; idx < len(layer); idx++ {
		char := layer[idx]
		if inQuote != 0 {
			if char == inQuote {
				inQuote = 0
			}

			continue
		}

		switch char {
		case '"', '\'':
			inQuote = char
		case ')':
			inner := strings.TrimSpace(layer[start:idx])

			return strings.Trim(inner, `"'`)
		}
	}

	return ""
}

// BackgroundShorthandLayer is one comma-separated layer of a background
// shorthand value, with the tokens the cascade expansion does not read
// today broken out per longhand. Empty fields mean the shorthand did not
// name that component.
type BackgroundShorthandLayer struct {
	Image      string
	Position   string
	Size       string
	Repeat     string
	Attachment string
	Origin     string
	Clip       string
	Blend      string
}

// BackgroundShorthand is a parsed background shorthand: its layers plus the
// color, which only the final layer may carry.
type BackgroundShorthand struct {
	Layers []BackgroundShorthandLayer
	Color  string
}

// BackgroundShorthandDecl is one longhand declaration in property/value
// form, ready for the cascade expansion in style_cascade.go to map onto
// its logicalPropDecl entries.
type BackgroundShorthandDecl struct {
	Prop string
	Val  string
}

// ParseBackgroundShorthand reads the background shorthand grammar: per
// layer an optional image, a position with an optional "/ size", repeat
// keywords, an attachment keyword, one or two box keywords (origin then
// clip; one box sets both), and a blend keyword, plus a color on the final
// layer. A token the grammar does not recognize, or a wide keyword,
// reports false so the caller keeps the raw declaration untouched. This
// parser is the deliverable for row 100.1.1: the cascade expansion in
// style_cascade.go (expandBackgroundDeclaration) still splits out only
// color and image, so no shorthand token beyond those reaches paint yet.
func ParseBackgroundShorthand(value string) (BackgroundShorthand, bool) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" || tableWideKeyword(strings.ToLower(trimmed)) {
		return BackgroundShorthand{Layers: nil, Color: ""}, false
	}

	layers := splitCommaLayers(trimmed)
	out := BackgroundShorthand{Layers: make([]BackgroundShorthandLayer, 0, len(layers)), Color: ""}

	for idx, raw := range layers {
		layer, color, ok := parseBackgroundShorthandLayer(raw)
		if !ok {
			return BackgroundShorthand{Layers: nil, Color: ""}, false
		}

		out.Layers = append(out.Layers, layer)

		if color != "" {
			if idx != len(layers)-1 {
				return BackgroundShorthand{Layers: nil, Color: ""}, false
			}

			out.Color = color
		}
	}

	if len(out.Layers) == 0 {
		return BackgroundShorthand{Layers: nil, Color: ""}, false
	}

	return out, true
}

// ExpandBackgroundShorthand turns a parsed background shorthand into the
// longhand declarations the painter reads. Components the shorthand names
// expand per layer (comma-joined, missing layers take the longhand
// initial); components it does not name emit nothing, matching the
// present-only expansion expandBackgroundDeclaration already does for
// color and image. The integrator patch replaces the body of
// expandBackgroundDeclaration with a call to this parser (see report).
func ExpandBackgroundShorthand(value string) ([]BackgroundShorthandDecl, bool) {
	parsed, ok := ParseBackgroundShorthand(value)
	if !ok {
		return nil, false
	}

	decls := make([]BackgroundShorthandDecl, 0, 8)

	if parsed.Color != "" {
		decls = append(decls, BackgroundShorthandDecl{Prop: backgroundColorProp, Val: parsed.Color})
	}

	decls = appendBackgroundShorthandList(decls, parsed, backgroundImageProp, "none",
		func(layer BackgroundShorthandLayer) string { return layer.Image })
	decls = appendBackgroundShorthandList(decls, parsed, backgroundPositionProp, "0% 0%",
		func(layer BackgroundShorthandLayer) string { return layer.Position })
	decls = appendBackgroundShorthandList(decls, parsed, "background-size", "auto",
		func(layer BackgroundShorthandLayer) string { return layer.Size })
	decls = appendBackgroundShorthandList(decls, parsed, backgroundRepeatProp, backgroundRepeatRepeat,
		func(layer BackgroundShorthandLayer) string { return layer.Repeat })
	decls = appendBackgroundShorthandList(decls, parsed, backgroundAttachmentProp, overflowScroll,
		func(layer BackgroundShorthandLayer) string { return layer.Attachment })
	decls = appendBackgroundShorthandList(decls, parsed, "background-origin", "padding-box",
		func(layer BackgroundShorthandLayer) string { return layer.Origin })
	decls = appendBackgroundShorthandList(decls, parsed, "background-clip", "border-box",
		func(layer BackgroundShorthandLayer) string { return layer.Clip })
	decls = appendBackgroundShorthandList(decls, parsed, "background-blend-mode", "normal",
		func(layer BackgroundShorthandLayer) string { return layer.Blend })

	return decls, true
}

func appendBackgroundShorthandList(
	decls []BackgroundShorthandDecl, parsed BackgroundShorthand,
	prop, initial string, pick func(BackgroundShorthandLayer) string,
) []BackgroundShorthandDecl {
	anySet := false

	for _, layer := range parsed.Layers {
		if pick(layer) != "" {
			anySet = true

			break
		}
	}

	if !anySet {
		return decls
	}

	parts := make([]string, 0, len(parsed.Layers))

	for _, layer := range parsed.Layers {
		value := pick(layer)
		if value == "" {
			value = initial
		}

		parts = append(parts, value)
	}

	return append(decls, BackgroundShorthandDecl{Prop: prop, Val: strings.Join(parts, ", ")})
}

//nolint:gocyclo // parseBackgroundShorthandLayer keeps its decision branches together
func parseBackgroundShorthandLayer(raw string) (BackgroundShorthandLayer, string, bool) {
	var layer BackgroundShorthandLayer

	var (
		color    string
		position []string
		size     []string
		repeat   []string
		boxes    []string
		inSize   bool
		sizeDone bool
	)
	tokens := expandBackgroundSlashTokens(splitBackgroundShorthandTokens(raw))

	for _, tok := range tokens {
		lower := strings.ToLower(tok)

		if tok == "/" {
			if inSize || len(position) == 0 {
				return layer, "", false
			}

			inSize = true

			continue
		}

		if inSize && !sizeDone {
			if len(size) == 0 && isBackgroundSizeToken(lower) ||
				len(size) == 1 && isBackgroundSizeToken(lower) && !isBackgroundSizeComplete(size[0]) {
				size = append(size, tok)

				if isBackgroundSizeComplete(tok) && len(size) == 1 {
					sizeDone = true
				}

				continue
			}

			inSize = false
			sizeDone = true
		}

		switch {
		case backgroundShorthandImageToken(lower):
			if layer.Image != "" {
				return layer, "", false
			}

			layer.Image = tok
		case backgroundShorthandBlendToken(lower):
			if layer.Blend != "" {
				return layer, "", false
			}

			layer.Blend = lower
		case isBackgroundAttachmentToken(lower):
			if layer.Attachment != "" {
				return layer, "", false
			}

			layer.Attachment = lower
		case isBackgroundBoxToken(lower):
			boxes = append(boxes, lower)
		case isBackgroundRepeatShorthandToken(lower):
			if len(repeat) >= 2 {
				return layer, "", false
			}

			repeat = append(repeat, lower)
		case isBackgroundPositionToken(lower):
			position = append(position, tok)
		case backgroundShorthandColorToken(tok) != "":
			if color != "" {
				return layer, "", false
			}

			color = tok
		default:
			return layer, "", false
		}
	}

	if len(position) > 4 || len(boxes) > 2 {
		return layer, "", false
	}

	if len(position) > 0 {
		if _, _, ok := ParseBackgroundPosition(strings.Join(position, " ")); !ok && len(position) > 2 {
			return layer, "", false
		}

		layer.Position = strings.Join(position, " ")
	}

	layer.Size = strings.Join(size, " ")
	layer.Repeat = strings.Join(repeat, " ")

	switch len(boxes) {
	case 1:
		layer.Origin = boxes[0]
		layer.Clip = boxes[0]
	case 2:
		layer.Origin = boxes[0]
		layer.Clip = boxes[1]
	}

	var emptyLayer BackgroundShorthandLayer

	if layer == emptyLayer && color == "" {
		return layer, "", false
	}

	return layer, color, true
}

func backgroundShorthandImageToken(lower string) bool {
	if strings.HasPrefix(lower, "url(") || strings.Contains(lower, "gradient(") {
		return true
	}

	return lower == "none"
}

func backgroundShorthandBlendToken(lower string) bool {
	switch lower {
	case "multiply", "screen", "overlay", "darken", "lighten", "color-dodge", "color-burn",
		"hard-light", "soft-light", "difference", "exclusion", "hue", "saturation", "color", "luminosity":
		return true
	default:
		return false
	}
}

func backgroundShorthandColorToken(tok string) string {
	if _, _, _, _, ok := css.ParseColor(tok); ok {
		return tok
	}

	return ""
}

func isBackgroundAttachmentToken(lower string) bool {
	switch lower {
	case overflowScroll, fieldSizingFixed, backgroundAttachmentLocal:
		return true
	default:
		return false
	}
}

func isBackgroundBoxToken(lower string) bool {
	switch lower {
	case "border-box", "padding-box", "content-box", "text":
		return true
	default:
		return false
	}
}

func isBackgroundRepeatShorthandToken(lower string) bool {
	switch lower {
	case backgroundRepeatRepeat, backgroundRepeatNoRepeat, "space", borderRepeatRound,
		"repeat-x", "repeat-y", "repeat-block", "repeat-inline":
		return true
	default:
		return false
	}
}

func isBackgroundPositionToken(lower string) bool {
	if backgroundKeywordAxis(lower) != 0 {
		return true
	}

	_, _, ok := css.ParseLength(lower)

	return ok
}

func isBackgroundSizeToken(lower string) bool {
	if lower == "cover" || lower == "contain" || lower == "auto" {
		return true
	}

	_, _, ok := css.ParseLength(lower)

	return ok
}

func isBackgroundSizeComplete(tok string) bool {
	lower := strings.ToLower(tok)

	return lower == "cover" || lower == "contain"
}

// splitBackgroundShorthandTokens splits one layer on top-level whitespace,
// keeping parenthesized functions such as url(...) and gradients whole even
// when they contain spaces or commas.
func splitBackgroundShorthandTokens(layer string) []string {
	toks := make([]string, 0, 4)
	start := -1
	depth := 0

	var quote byte

	for idx := range len(layer) {
		char := layer[idx]

		if quote != 0 {
			if char == quote {
				quote = 0
			}

			continue
		}

		switch char {
		case '"', '\'':
			quote = char

			if start < 0 {
				start = idx
			}
		case '(':
			depth++

			if start < 0 {
				start = idx
			}
		case ')':
			depth--
		case ' ', '\t', '\n', '\r':
			if depth == 0 && start >= 0 {
				toks = append(toks, layer[start:idx])
				start = -1
			}
		default:
			if start < 0 {
				start = idx
			}
		}
	}

	if start >= 0 {
		toks = append(toks, layer[start:])
	}

	return toks
}

// expandBackgroundSlashTokens turns "center/cover" and "10pt/20pt" into
// separate tokens with an explicit "/" marker. Url and gradient functions
// keep their slashes: they carry parentheses.
func expandBackgroundSlashTokens(toks []string) []string {
	out := make([]string, 0, len(toks))

	for _, tok := range toks {
		if !strings.Contains(tok, "/") || strings.Contains(tok, "(") {
			out = append(out, tok)

			continue
		}

		for idx, part := range strings.Split(tok, "/") {
			if idx > 0 {
				out = append(out, "/")
			}

			if part != "" {
				out = append(out, part)
			}
		}
	}

	return out
}
