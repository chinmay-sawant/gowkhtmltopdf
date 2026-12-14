package pdfpaint

import (
	"bytes"
	"image"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
	"github.com/chinmay-sawant/skialess/masking"
)

const (
	maskAlphaByteMax     = 255
	maskHalfPixel        = 0.5
	maskPositionFontSize = 12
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

// declaredBorderBox derives the border-box size from definite style
// width and height, mirroring upstream maskGradientBorderBox
// (mask_paint.go:167-198 there): a content-box length gains the
// border and padding chrome. Percent sizes are indefinite here
// because the containing block is not known at pushZ time.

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
	axisX masking.TileAxis
	axisY masking.TileAxis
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
	return masking.CanvasPixels(side, maskCanvasMaxPx)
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
	repeatX, repeatY := masking.ParseRepeatShorthand(layer.repeat)

	placement := maskLayerPlacement{ //nolint:exhaustruct // source fields filled below
		mode:  layer.mode,
		clip:  clip,
		axisX: masking.ResolveTileAxis(repeatX, anchorX, origin.x, origin.w, clip.x, clip.w, tileW),
		axisY: masking.ResolveTileAxis(repeatY, anchorY, origin.y, origin.h, clip.y, clip.h, tileH),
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

	localX, okX := masking.TileLocal(ptX, placement.axisX)
	localY, okY := masking.TileLocal(ptY, placement.axisY)

	if !okX || !okY {
		return 0
	}

	srcX := min(placement.imgW-1, int(localX/placement.axisX.Size*float64(placement.imgW)))
	srcY := min(placement.imgH-1, int(localY/placement.axisY.Size*float64(placement.imgH)))

	return maskLayerSample(placement.img, placement.mode, srcX, srcY, placement.imgW, placement.imgH)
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

// maskGradientTileSize delegates gradient mask-size resolution to
// skialess/masking.GradientTileSize with the local CSS length parser.
func maskGradientTileSize(size string, originW, originH, fontSize float64) (float64, float64) {
	return masking.GradientTileSize(size, originW, originH, func(token string, originDim float64) (float64, bool) {
		return lengthBox(token, fontSize, originDim, overflowAuto)
	})
}

// maskPositionAnchor resolves a mask-position value to the tile
// anchor point (canvas coordinates) inside the origin box via
// skialess/masking.PositionAnchor.
func maskPositionAnchor(position string, origin clipRect, tileW, tileH float64) (float64, float64) {
	return masking.PositionAnchor(
		position,
		masking.RectF{X: origin.x, Y: origin.y, W: origin.w, H: origin.h},
		tileW, tileH,
		parseMaskPositionLength,
	)
}

func parseMaskPositionLength(token string) (float64, bool, bool) {
	trimmed := strings.TrimSpace(token)
	if before, ok := strings.CutSuffix(trimmed, "%"); ok {
		pct, err := strconv.ParseFloat(strings.TrimSpace(before), 64)
		if err != nil {
			return 0, false, false
		}

		return pct / oneHundred, true, true
	}

	length, ok := plainLength(trimmed, maskPositionFontSize, 0)

	return length, false, ok
}

// maskBoxRectForToken returns the border, padding or content box
// for one origin/clip token via skialess/masking.BoxRectForToken.
func maskBoxRectForToken(border clipRect, chrome maskPlaceChrome, token string) clipRect {
	rect := masking.BoxRectForToken(
		masking.RectF{X: border.x, Y: border.y, W: border.w, H: border.h},
		masking.BoxChrome{
			BorderL: chrome.borderL, BorderR: chrome.borderR,
			BorderT: chrome.borderT, BorderB: chrome.borderB,
			PadL: chrome.padL, PadR: chrome.padR,
			PadT: chrome.padT, PadB: chrome.padB,
		},
		token,
	)

	return clipRect{x: rect.X, y: rect.Y, w: rect.W, h: rect.H}
}

// placeMaskOnBox runs at popZ, when the masked element's used
// border box is known: it replaces the group's fallback mask with
// the placed raster and records the border box in canvas
// coordinates for the painter's form placement. Groups without a
// pending spec (unmasked, or already placed) are untouched.

// setGeom records the canvas-to-PDF inputs for one page fragment
// (mirroring canvasToPDF) so paint can place soft-mask forms.
// paintPages and the band path call it once per group stack.

// placedMask returns the group's mask with its form BBox set from
// the canvas border box recorded at placement time, converted to
// PDF space exactly like canvasToPDF converts op corners. Groups
// without a recorded rect keep the legacy page placement (zero
// BBox), and the returned mask is a copy so the shared group mask
// is never mutated across page fragments.
