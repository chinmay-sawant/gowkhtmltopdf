package layout

import (
	"bytes"
	"image"
	"math"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const (
	maskAlphaByteMax      = 255
	maskHalfPixel         = 0.5
	maskGradientPairCount = 2
)

// Mask placement (phase 101.5.1, 101.5.2, 101.5.6, 101.5.7, 101.5.8,
// 101.5.9): turns the parsed mask longhands into a placed DeviceGray
// raster for the PDF soft-mask writer (internal/pdf/soft_mask.go).
//
// Upstream Blinkless (pinned 12057074894d) carries the placement
// tokens on each mask layer (mask_paint.go:67-71 in
// github.com/chinmay-sawant/blinkless .../internal/layout/) and uses
// size plus origin to size a gradient raster
// (maskGradientPaintSize, mask_paint.go:142-215 there). Position,
// repeat and clip have no upstream paint consumer in that module, so
// this file follows the local background placement instead
// (background_image.go: resolveBackgroundSize,
// resolveBackgroundPosition, backgroundTileAxis,
// backgroundBoxForKeyword), which upstream mirrors for backgrounds.
//
// Placement model, per layer, in canvas points (y down, border box
// at the element's used-box top-left):
//
//   - origin selects the positioning box: border-box (initial),
//     padding-box or content-box, inset from the border box by the
//     border and padding widths. fill-box, stroke-box and view-box
//     have no local geometry and fall back to the border box.
//   - size scales the tile inside the origin box. Raster layers use
//     resolveBackgroundSize (auto = intrinsic size, one length keeps
//     the aspect ratio, cover/contain scale to the origin box).
//     Gradient layers have no intrinsic size and follow upstream
//     maskGradientLayerSize: auto, cover and contain all mean the
//     origin box; one length sets the width and keeps the origin
//     height; two lengths set width then height, percentages over
//     the origin box.
//   - position offsets the tile inside the origin box through
//     ParseBackgroundPosition plus resolveBackgroundPosition, so
//     keywords, percentages (over origin minus tile) and lengths
//     behave exactly like background-position.
//   - repeat tiles the positioned tile with backgroundTileAxis
//     (repeat, repeat-x, repeat-y, no-repeat, space and round).
//     Space and round distribute over the origin box, like
//     background tiling anchored on the positioned tile.
//   - clip restricts the layer to its clip box (border-box initial,
//     padding-box, content-box, no-clip treated as border-box): a
//     canvas point outside the clip box samples that layer as
//     transparent before mask-composite folding.
//
// The raster canvas is the element border box at 1 pixel per point,
// capped at 512 pixels per side (the cap renderGradientPNG already
// uses), so a placed mask keeps element-relative coordinates in its
// Gray bytes. The element border box in canvas coordinates rides on
// the blend group and paint_groups.go converts it to PDF space for
// the soft-mask form BBox, mirroring canvasToPDF.
//
// Limits, stated plainly. Inline elements get no mask group today
// (pushInlineBlend in inline.go ignores mask), so inline masks keep
// the legacy fallback. An element split across pages repeats the
// whole mask on each fragment, matching the existing per-fragment
// group semantics. The rasterizer (internal/imageout) ignores group
// masks entirely, so placement is visible only in PDF output.

// maskCanvasMaxPx caps each side of a placed mask raster.
const maskCanvasMaxPx = 512

// maskPlaceChrome holds the scaled border and padding widths that
// turn the border box into the padding and content boxes.
type maskPlaceChrome struct {
	borderL, borderR, borderT, borderB float64
	padL, padR, padT, padB             float64
}

// maskPlaceLayer is one mask layer with its placement tokens and its
// decoded source raster. image stays nil for gradient layers (they
// rasterize at tile size during placement), none layers and missing
// or undecodable resources; those sample as transparent.
type maskPlaceLayer struct {
	source    string
	mode      string
	composite string
	position  string
	size      string
	repeat    string
	origin    string
	clip      string
	gradient  bool
	image     image.Image
	intrW     float64 // intrinsic tile size in pt (scaled); raster layers only
	intrH     float64
}

// maskPlacementSpec is the deferred placement state for one masked
// element. softMaskForStyle builds it and decodes raster layers once;
// placeMaskOnBox consumes it when the used border box is known.
type maskPlacementSpec struct {
	layers []maskPlaceLayer
	color  [3]float64
	// fontSize resolves em lengths in gradient sizes (upstream
	// maskGradientLength passes style.FontSize to lengthBox).
	fontSize float64
	chrome   maskPlaceChrome
	// declaredW/declaredH are the border-box size from the style's
	// definite width and height, or -1 when either is indefinite.
	// They only feed the pre-layout fallback mask; popZ placement
	// uses the used border box instead.
	declaredW float64
	declaredH float64
}

// maskSpecForStyle snapshots one style's mask layers with decoded
// raster images, or nil when the style carries no usable mask. It
// decodes through the shared image cache (resolveImage) exactly like
// resolveMaskLayers did, but keeps the placement tokens that
// resolveMaskLayers drops.
//
//nolint:funlen // maskSpecForStyle keeps its ordered steps together
func (e *engine) maskSpecForStyle(style ResolvedStyle) *maskPlacementSpec {
	if !maskImageEnabled(style.MaskImage) {
		return nil
	}

	values := maskStyleValues{
		MaskImage:     style.MaskImage,
		MaskMode:      style.MaskMode,
		MaskComposite: style.MaskComposite,
		MaskPosition:  style.MaskPosition,
		MaskRepeat:    style.MaskRepeat,
		MaskSize:      style.MaskSize,
		MaskOrigin:    style.MaskOrigin,
		MaskClip:      style.MaskClip,
		MaskType:      style.MaskType,
	}

	tokens := maskLayersFromValues(values)
	if len(tokens) == 0 {
		return nil
	}

	// resolveMaskLayers fetches each raster layer through the image
	// cache; the placement tokens above ride along by index.
	resolved := e.resolveMaskLayers(values)

	spec := &maskPlacementSpec{ //nolint:exhaustruct // declared size filled below
		color:     style.Color,
		fontSize:  style.FontSize,
		declaredW: -1,
		declaredH: -1,
		chrome: maskPlaceChrome{
			borderL: e.scalePt(style.BorderLeft.Width),
			borderR: e.scalePt(style.BorderRight.Width),
			borderT: e.scalePt(style.BorderTop.Width),
			borderB: e.scalePt(style.BorderBottom.Width),
			padL:    e.scalePt(style.PaddingLeft),
			padR:    e.scalePt(style.PaddingRight),
			padT:    e.scalePt(style.PaddingTop),
			padB:    e.scalePt(style.PaddingBottom),
		},
	}

	spec.declaredW, spec.declaredH = spec.declaredBorderBox(style)
	if spec.declaredW > 0 {
		spec.declaredW = e.scalePt(spec.declaredW)
	}

	if spec.declaredH > 0 {
		spec.declaredH = e.scalePt(spec.declaredH)
	}

	for idx, token := range tokens {
		layer := maskPlaceLayer{ //nolint:exhaustruct // image filled on decode
			source:    token.Source,
			mode:      token.Mode,
			composite: token.Composite,
			position:  token.Position,
			size:      token.Size,
			repeat:    token.Repeat,
			origin:    token.Origin,
			clip:      token.Clip,
			gradient:  isGradientFunc(token.Source),
		}

		if !layer.gradient && idx < len(resolved) {
			e.decodeMaskData(&layer, resolved[idx].Data)
		}

		spec.layers = append(spec.layers, layer)
	}

	return spec
}

// declaredBorderBox derives the border-box size from definite style
// width and height, mirroring upstream maskGradientBorderBox
// (mask_paint.go:167-198 there): a content-box length gains the
// border and padding chrome. Percent sizes are indefinite here
// because the containing block is not known at pushZ time.
func (spec *maskPlacementSpec) declaredBorderBox(style ResolvedStyle) (float64, float64) {
	if style.Width <= 0 || style.WidthPercent >= 0 || style.Height <= 0 || style.HeightPercent >= 0 {
		return -1, -1
	}

	width, height := style.Width, style.Height

	if style.BoxSizing != borderBox {
		width += style.BorderLeft.Width + style.BorderRight.Width +
			style.PaddingLeft + style.PaddingRight
		height += style.BorderTop.Width + style.BorderBottom.Width +
			style.PaddingTop + style.PaddingBottom
	}

	return width, height
}

// decodeMaskData decodes one fetched raster layer. A missing or
// undecodable layer keeps a nil image and samples as transparent,
// exactly as the legacy path did.
func (e *engine) decodeMaskData(layer *maskPlaceLayer, data []byte) {
	if len(data) == 0 {
		return
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return
	}

	bounds := img.Bounds()
	layer.image = img
	layer.intrW = e.scalePt(pxToPt(float64(bounds.Dx())))
	layer.intrH = e.scalePt(pxToPt(float64(bounds.Dy())))
}

// maskFallback builds the mask available before the used border box
// exists (at pushZ time). A definite declared size gets a fully
// placed raster; anything else keeps the legacy intrinsic-stretch
// raster, and a gradient layer without a definite size keeps the
// legacy nil fallback (paint unmasked) until popZ placement.
func (e *engine) maskFallback(spec *maskPlacementSpec) *pdf.SoftMask {
	if spec.declaredW > 0 && spec.declaredH > 0 {
		mask, _ := e.placedMask(spec, clipRect{x: 0, y: 0, w: spec.declaredW, h: spec.declaredH})

		return mask
	}

	return e.legacyMask(spec)
}

// legacyMask is the pre-placement raster: decoded layers sampled
// nearest-neighbour over the largest intrinsic size, gradients
// excluded (any gradient layer makes the whole mask nil, as
// softMaskForStyle did before placement landed). The 1x1
// transparent raster for no decoded layer masks the element out
// while keeping conversion terminating.
func (e *engine) legacyMask(spec *maskPlacementSpec) *pdf.SoftMask {
	width, height := 0, 0

	for idx := range spec.layers {
		if spec.layers[idx].gradient {
			return nil
		}

		if spec.layers[idx].image != nil {
			bounds := spec.layers[idx].image.Bounds()
			width = max(width, bounds.Dx())
			height = max(height, bounds.Dy())
		}
	}

	if width <= 0 || height <= 0 {
		width, height = 1, 1
	}

	gray := make([]byte, width*height)
	samples := make([]float64, len(spec.layers))
	composites := maskComposites(spec)

	for rowY := range height {
		for colX := range width {
			for idx := range spec.layers {
				samples[idx] = maskLayerSample(spec.layers[idx].image, spec.layers[idx].mode, colX, rowY, width, height)
			}

			composed := composeMaskAlphas(samples, composites)
			gray[rowY*width+colX] = byte(min(maskAlphaByteMax, int(clampMaskAlpha(composed)*maskAlphaByteMax+maskHalfPixel)))
		}
	}

	return &pdf.SoftMask{Gray: gray, Width: width, Height: height} //nolint:exhaustruct // BBox zero: legacy placement
}

// maskComposites maps each layer composite to the standard keyword
// composeMaskAlpha knows, as the legacy sampler did.
func maskComposites(spec *maskPlacementSpec) []string {
	composites := make([]string, len(spec.layers))

	for idx, layer := range spec.layers {
		if mapped, ok := maskCompositeKeyword(layer.composite); ok {
			composites[idx] = mapped
		} else {
			composites[idx] = layer.composite
		}
	}

	return composites
}

// maskLayerPlacement is one layer resolved against a concrete
// border box: its origin and clip rects, tile size, tile axes and
// source raster (decoded image, or a gradient rendered at tile
// size). ok is false when the layer has no paintable source.
type maskLayerPlacement struct {
	mode  string
	clip  clipRect
	axisX bgTileAxis
	axisY bgTileAxis
	img   image.Image
	imgW  int
	imgH  int
	ok    bool
}

// placedMask builds the placed raster for one border box and also
// returns the border box in canvas coordinates [x0 y0 x1 y1], which
// the painter converts to the soft-mask form placement. The canvas
// is the border box; each layer still clips itself to its own clip
// box inside the canvas.
func (e *engine) placedMask(spec *maskPlacementSpec, border clipRect) (*pdf.SoftMask, [4]float64) {
	canvasRect := [4]float64{border.x, border.y, border.x + border.w, border.y + border.h}
	if border.w <= 0 || border.h <= 0 {
		return &pdf.SoftMask{Gray: []byte{0}, Width: 1, Height: 1}, canvasRect //nolint:exhaustruct // BBox zero
	}

	placements := make([]maskLayerPlacement, len(spec.layers))
	for idx := range spec.layers {
		placements[idx] = e.placeMaskLayer(spec, &spec.layers[idx], border)
	}

	canvasW := maskCanvasPx(border.w)
	canvasH := maskCanvasPx(border.h)
	stepX := border.w / float64(canvasW)
	stepY := border.h / float64(canvasH)
	composites := maskComposites(spec)
	samples := make([]float64, len(spec.layers))
	gray := make([]byte, canvasW*canvasH)

	for pixelRow := range canvasH {
		ptY := border.y + (float64(pixelRow)+maskHalfPixel)*stepY

		for pixelCol := range canvasW {
			ptX := border.x + (float64(pixelCol)+maskHalfPixel)*stepX

			for idx := range placements {
				samples[idx] = placements[idx].sample(ptX, ptY)
			}

			composed := composeMaskAlphas(samples, composites)
			gray[pixelRow*canvasW+pixelCol] = byte(min(maskAlphaByteMax,
				int(clampMaskAlpha(composed)*maskAlphaByteMax+maskHalfPixel)))
		}
	}

	return &pdf.SoftMask{ //nolint:exhaustruct // BBox set by painter
		Gray: gray, Width: canvasW, Height: canvasH,
	}, canvasRect
}

// maskCanvasPx converts a canvas side in points to raster pixels:
// 1 pixel per point, at least 1, capped at maskCanvasMaxPx.
func maskCanvasPx(side float64) int {
	pixelCount := int(math.Ceil(side))
	if pixelCount < 1 {
		pixelCount = 1
	}

	if pixelCount > maskCanvasMaxPx {
		pixelCount = maskCanvasMaxPx
	}

	return pixelCount
}

// placeMaskLayer resolves one layer's origin, clip, tile size,
// position anchor and repeat axes against the border box, and
// rasterizes a gradient source at its tile size.
func (e *engine) placeMaskLayer(spec *maskPlacementSpec, layer *maskPlaceLayer, border clipRect) maskLayerPlacement {
	origin := maskBoxRectForToken(border, spec.chrome, layer.origin)
	if origin.w <= 0 || origin.h <= 0 {
		origin = border
	}

	clip := maskBoxRectForToken(border, spec.chrome, layer.clip)
	if clip.w <= 0 || clip.h <= 0 {
		clip = border
	}

	tileW, tileH := e.maskTileSize(spec, layer, origin)
	anchorX, anchorY := maskPositionAnchor(layer.position, origin, tileW, tileH)
	repeatX, repeatY := parseBackgroundRepeatShorthand(layer.repeat)

	placement := maskLayerPlacement{ //nolint:exhaustruct // source fields filled below
		mode:  layer.mode,
		clip:  clip,
		axisX: backgroundTileAxis(repeatX, anchorX, origin.x, origin.w, clip.x, clip.w, tileW),
		axisY: backgroundTileAxis(repeatY, anchorY, origin.y, origin.h, clip.y, clip.h, tileH),
	}

	switch {
	case layer.gradient:
		placement.setGradientImage(layer.source, tileW, tileH, spec.color)
	case layer.image != nil:
		placement.img = layer.image
		placement.imgW = layer.image.Bounds().Dx()
		placement.imgH = layer.image.Bounds().Dy()
		placement.ok = placement.imgW > 0 && placement.imgH > 0
	}

	return placement
}

// setGradientImage rasterizes one gradient layer at its tile size
// and decodes the PNG for sampling. A gradient the local rasterizer
// cannot parse leaves the layer transparent (ok stays false).
func (placement *maskLayerPlacement) setGradientImage(source string, tileW, tileH float64, color [3]float64) {
	if tileW <= 0 || tileH <= 0 {
		return
	}

	pngData, _, _, rendered := renderGradientPNG(source, tileW, tileH, color)
	if !rendered || len(pngData) == 0 {
		return
	}

	img, _, err := image.Decode(bytes.NewReader(pngData))
	if err != nil {
		return
	}

	placement.img = img
	placement.imgW = img.Bounds().Dx()
	placement.imgH = img.Bounds().Dy()
	placement.ok = placement.imgW > 0 && placement.imgH > 0
}

// sample resolves one canvas point to a layer alpha: transparent
// outside the clip box and in repeat gaps, otherwise the source
// pixel under the tile that covers the point.
func (placement *maskLayerPlacement) sample(ptX, ptY float64) float64 {
	if !placement.ok {
		return 0
	}

	if ptX < placement.clip.x || ptX >= placement.clip.x+placement.clip.w ||
		ptY < placement.clip.y || ptY >= placement.clip.y+placement.clip.h {
		return 0
	}

	localX, okX := maskTileLocal(ptX, placement.axisX)
	localY, okY := maskTileLocal(ptY, placement.axisY)

	if !okX || !okY {
		return 0
	}

	srcX := min(placement.imgW-1, int(localX/placement.axisX.size*float64(placement.imgW)))
	srcY := min(placement.imgH-1, int(localY/placement.axisY.size*float64(placement.imgH)))

	return maskLayerSample(placement.img, placement.mode, srcX, srcY, placement.imgW, placement.imgH)
}

// maskTileLocal returns the offset inside the tile covering pt, or
// false when pt falls in a gap (space mode) or past the last tile.
func maskTileLocal(pt float64, axis bgTileAxis) (float64, bool) {
	if axis.size <= 0 || axis.step <= 0 || axis.count < 1 {
		return 0, false
	}

	rel := pt - axis.first
	if rel < 0 {
		return 0, false
	}

	index := math.Floor(rel / axis.step)
	if index >= float64(axis.count) {
		return 0, false
	}

	local := rel - index*axis.step
	if local < 0 || local >= axis.size {
		return 0, false
	}

	return local, true
}

// maskTileSize resolves one layer's tile size in points. Gradient
// layers follow upstream maskGradientLayerSize; raster layers
// follow resolveBackgroundSize against their intrinsic size.
func (e *engine) maskTileSize(spec *maskPlacementSpec, layer *maskPlaceLayer, origin clipRect) (float64, float64) {
	if layer.gradient {
		return maskGradientTileSize(layer.size, origin.w, origin.h, spec.fontSize)
	}

	if layer.intrW <= 0 || layer.intrH <= 0 {
		return origin.w, origin.h
	}

	return resolveBackgroundSize(layer.size, origin.w, origin.h, layer.intrW, layer.intrH)
}

// maskGradientTileSize mirrors upstream maskGradientLayerSize
// (mask_paint.go:200-215 there): one keyword token (auto, cover or
// contain) means the origin box, one length sets the width and
// keeps the origin height, two lengths set width then height.
func maskGradientTileSize(size string, originW, originH, fontSize float64) (float64, float64) {
	parts := strings.Fields(strings.ToLower(strings.TrimSpace(size)))

	switch len(parts) {
	case 1:
		if maskGradientSizeKeyword(parts[0]) {
			return originW, originH
		}

		return maskGradientLength(parts[0], originW, fontSize), originH
	case maskGradientPairCount:
		return maskGradientLength(parts[0], originW, fontSize),
			maskGradientLength(parts[1], originH, fontSize)
	default:
		return originW, originH
	}
}

func maskGradientSizeKeyword(token string) bool {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case overflowAuto, "cover", "contain":
		return true
	default:
		return false
	}
}

// maskGradientLength resolves one gradient size length against its
// origin dimension; auto and unparseable values mean the full
// origin dimension (upstream maskGradientLength).
func maskGradientLength(token string, originDim, fontSize float64) float64 {
	length, ok := lengthBox(token, fontSize, originDim, overflowAuto)
	if !ok || length <= 0 {
		return originDim
	}

	return length
}

// maskPositionAnchor resolves a mask-position value to the tile
// anchor point (canvas coordinates) inside the origin box, through
// the same parser the background path uses.
func maskPositionAnchor(position string, origin clipRect, tileW, tileH float64) (float64, float64) {
	specX, specY, ok := ParseBackgroundPosition(position)
	if !ok {
		specX, specY = "0%", "0%"
	}

	return resolveBackgroundPosition(specX, specY, origin.x, origin.y, origin.w, origin.h, tileW, tileH)
}

// maskBoxRectForToken returns the border, padding or content box
// for one origin/clip token. no-clip, fill-box, stroke-box and
// view-box (valid mask tokens with no local geometry) fall back to
// the border box, as does empty or unknown input.
func maskBoxRectForToken(border clipRect, chrome maskPlaceChrome, token string) clipRect {
	inset := func(left, top, right, bottom float64) clipRect {
		boxW := border.w - left - right
		boxH := border.h - top - bottom

		if boxW < 0 {
			boxW = 0
		}

		if boxH < 0 {
			boxH = 0
		}

		return clipRect{x: border.x + left, y: border.y + top, w: boxW, h: boxH}
	}

	switch strings.ToLower(strings.TrimSpace(token)) {
	case "padding-box":
		return inset(chrome.borderL, chrome.borderT, chrome.borderR, chrome.borderB)
	case "content-box":
		return inset(chrome.borderL+chrome.padL, chrome.borderT+chrome.padT,
			chrome.borderR+chrome.padR, chrome.borderB+chrome.padB)
	default:
		return border
	}
}

// placeMaskOnBox runs at popZ, when the masked element's used
// border box is known: it replaces the group's fallback mask with
// the placed raster and records the border box in canvas
// coordinates for the painter's form placement. Groups without a
// pending spec (unmasked, or already placed) are untouched.
func (e *engine) placeMaskOnBox(boxNode *box) {
	group := e.blendGroup
	if group == nil || group.maskSpec == nil || boxNode == nil {
		return
	}

	spec := group.maskSpec
	group.maskSpec = nil

	if boxNode.w <= 0 || boxNode.height <= 0 {
		return
	}

	mask, rect := e.placedMask(spec, clipRect{
		x: boxNode.x, y: boxNode.y, w: boxNode.w, h: boxNode.height,
	})
	if mask != nil {
		group.Mask = mask
		group.maskRect = rect
	}
}

// setGeom records the canvas-to-PDF inputs for one page fragment
// (mirroring canvasToPDF) so paint can place soft-mask forms.
// paintPages and the band path call it once per group stack.
func (s *groupStack) setGeom(pageIdx int, contentH, marginLeft, marginTop, pageH float64) {
	s.geomPageIdx = pageIdx
	s.geomContentH = contentH
	s.geomMarginL = marginLeft
	s.geomMarginT = marginTop
	s.geomPageH = pageH
	s.geomSet = true
}

// placedMask returns the group's mask with its form BBox set from
// the canvas border box recorded at placement time, converted to
// PDF space exactly like canvasToPDF converts op corners. Groups
// without a recorded rect keep the legacy page placement (zero
// BBox), and the returned mask is a copy so the shared group mask
// is never mutated across page fragments.
func (s *groupStack) placedMask(group *BlendGroup) *pdf.SoftMask {
	mask := group.Mask
	if mask == nil || !s.geomSet || group.maskRect == [4]float64{} {
		return mask
	}

	x0, y0, x1, y1 := group.maskRect[0], group.maskRect[1], group.maskRect[2], group.maskRect[3]
	rect := [4]float64{
		s.geomMarginL + x0,
		s.geomPageH - s.geomMarginT - y1 + float64(s.geomPageIdx)*s.geomContentH,
		s.geomMarginL + x1,
		s.geomPageH - s.geomMarginT - y0 + float64(s.geomPageIdx)*s.geomContentH,
	}

	if rect[2] <= rect[0] || rect[3] <= rect[1] {
		return mask
	}

	placed := *mask
	placed.BBox = rect

	return &placed
}
