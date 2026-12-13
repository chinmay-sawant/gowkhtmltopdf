package layout

import (
	"image"
	"math"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Mask-border as a group soft mask, mirroring upstream Blinkless
// (mask_border.go records the frame on the blend group;
// mask_border_raster.go composes the nine-slice alpha raster at group pop
// and the host applies it as a soft mask over the whole element). The local
// frame-cell painter (appendMaskBorderFrame) instead paints tinted border
// strips in place of the border, which cannot fade the element interior:
// with fill its center tile covers the interior with the border color.
// When the group model applies, chrome keeps the ordinary border ops and
// popZ attaches the composed raster to the group, so border, background,
// and content fade together like mask-image. Boxes that never create a
// group, or whose raster cannot be composed, keep the frame-cell paint.
//
// Scope: gradient sources take the group model today. Raster image
// sources keep the frame-cell paint, whose nine-slice placement geometry
// the convert tests pin; migrating those to the raster model is a
// separate test-suite change.

const maskBorderGroupMaxDim = 4096

// maskBorderGroupSpec is the deferred mask-border group state built at
// pushZ time. It snapshots the style only; the raster is composed at popZ
// when the used border box is known.
type maskBorderGroupSpec struct {
	style ResolvedStyle
}

// maskBorderGroupApplies reports whether the style takes the group
// soft-mask model: a usable gradient mask-border source, no mask-image
// (which owns the group mask when present), and no border-image source
// (which wins the chrome branch over mask-border, as before). Raster
// image sources keep the frame-cell paint (see the scope note above).
func maskBorderGroupApplies(style ResolvedStyle) bool {
	source := strings.TrimSpace(style.MaskBorderSource)

	return source != "" && !strings.EqualFold(source, cssDisplayNone) &&
		style.BorderImageSource == "" && !maskImageEnabled(style.MaskImage) && isGradientFunc(source)
}

func (e *engine) maskBorderGroupSpecForStyle(style ResolvedStyle) *maskBorderGroupSpec {
	if !maskBorderGroupApplies(style) {
		return nil
	}

	return &maskBorderGroupSpec{style: style}
}

// placeMaskBorderOnBox runs at popZ, when the element's used border box is
// known: it composes the mask-border raster and records the outer frame
// rect in canvas coordinates for the painter's form placement. Groups
// without a pending spec are untouched. Measure builds compose nothing.
func (e *engine) placeMaskBorderOnBox(boxNode *box) {
	group := e.blendGroup
	if group == nil || group.maskBorderSpec == nil || boxNode == nil {
		return
	}

	spec := group.maskBorderSpec
	group.maskBorderSpec = nil

	if e.noEmit || boxNode.w <= 0 || boxNode.height <= 0 {
		return
	}

	mask, rect := e.composeMaskBorder(spec, boxNode)
	if mask != nil {
		group.Mask = mask
		group.maskRect = rect
	}
}

// composeMaskBorder builds the nine-slice alpha raster for one mask-border
// element at its outer frame size, reusing the border-image geometry
// resolvers (thickness, outset, slice grid, repeat modes) the frame-cell
// painter uses. Nil means the source cannot be resolved or decoded.
func (e *engine) composeMaskBorder(spec *maskBorderGroupSpec, boxNode *box) (*pdf.SoftMask, [4]float64) {
	frame := spec.style
	frame.BorderImageSource = spec.style.MaskBorderSource
	frame.BorderImageSlice = strings.TrimSpace(spec.style.MaskBorderSlice)
	frame.BorderImageWidth = strings.TrimSpace(spec.style.MaskBorderWidth)
	frame.BorderImageOutset = strings.TrimSpace(spec.style.MaskBorderOutset)
	frame.BorderImageRepeat = strings.TrimSpace(spec.style.MaskBorderRepeat)

	src := backgroundImageSrc(frame.BorderImageSource)
	if src == "" {
		src = frame.BorderImageSource
	}

	borderWidths := borderWidthsOf(frame)
	widthSpec := parseBorderImageDimensionFour(frame.BorderImageWidth, frame.FontSize)
	outsetSpec := parseBorderImageDimensionFour(frame.BorderImageOutset, frame.FontSize)
	thick := borderImageThickness(widthSpec, borderWidths)
	outset := borderImageOutset(outsetSpec, thick, borderWidths)
	outerX, outerY, outerW, outerH := borderImageOuterBounds(e, boxNode.x, boxNode.y, boxNode.w, boxNode.height, outset)

	canvasW := int(math.Round(outerW))
	canvasH := int(math.Round(outerH))

	if canvasW <= 0 || canvasH <= 0 || canvasW > maskBorderGroupMaxDim || canvasH > maskBorderGroupMaxDim {
		return nil, [4]float64{}
	}

	img, ref := e.maskBorderRasterImage(frame, src, outerW, outerH)
	if img == nil {
		return nil, [4]float64{}
	}

	luminance := strings.EqualFold(strings.TrimSpace(frame.MaskBorderMode), maskBorderModeLuminance)
	gray := make([]byte, canvasW*canvasH)
	rect := [4]float64{outerX, outerY, outerX + outerW, outerY + outerH}

	sliceFracs, hasSlice, hasFill := parseBorderImageSliceFracs(frame.BorderImageSlice, ref.w, ref.h)
	if !hasSlice {
		drawMaskBorderStretch(gray, canvasW, img, img.Bounds(), 0, 0, canvasW, canvasH, luminance)

		mask := &pdf.SoftMask{Gray: gray, Width: canvasW, Height: canvasH} //nolint:exhaustruct // BBox set by painter

		return mask, rect
	}

	e.paintMaskBorderCells(gray, canvasW, canvasH, img, ref, frame, thick, sliceFracs, hasFill, luminance)

	mask := &pdf.SoftMask{Gray: gray, Width: canvasW, Height: canvasH} //nolint:exhaustruct // BBox set by painter

	return mask, rect
}

// maskBorderRasterImage resolves and decodes the mask-border source at the
// outer frame size. Nil means unresolvable or undecodable.
func (e *engine) maskBorderRasterImage(
	frame ResolvedStyle, src string, outerW, outerH float64,
) (*image.NRGBA, *imageRef) {
	ref := e.borderImageRef(src, outerW, outerH, frame, nil)
	if ref == nil || len(ref.data) == 0 {
		return nil, nil
	}

	decoded, err := decodeImageBytes(ref.data)
	if err != nil {
		return nil, nil
	}

	return toNRGBA(decoded), ref
}

func (e *engine) paintMaskBorderCells(
	gray []byte, canvasW, canvasH int, img *image.NRGBA, ref *imageRef,
	frame ResolvedStyle, thick [4]float64, sliceFracs [4]float64, hasFill, luminance bool,
) {
	slice := borderImageSlicePixels(sliceFracs, ref.w, ref.h)
	scaled := scaleBorderImageThickness(e, thick, float64(canvasW), float64(canvasH))
	innerW, innerH := clampBorderImageInner(float64(canvasW), float64(canvasH), scaled)
	srcX, srcY, srcW, srcH := borderImageSourceGrid(ref, slice)
	dstX, dstY, dstW, dstH := borderImageDestGrid(0, 0, float64(canvasW), float64(canvasH), scaled, innerW, innerH)
	hMode, vMode := borderImageRepeatModes(frame.BorderImageRepeat)

	for row := range 3 {
		for col := range 3 {
			e.paintMaskBorderCell(gray, canvasW, canvasH, img,
				srcX, srcY, srcW, srcH, dstX, dstY, dstW, dstH, row, col, hMode, vMode, hasFill, luminance)
		}
	}
}

func (e *engine) paintMaskBorderCell(
	gray []byte, canvasW, canvasH int, img *image.NRGBA,
	srcX, srcY, srcW, srcH [3]int, dstX, dstY, dstW, dstH [3]float64,
	row, col int, hMode, vMode string, hasFill, luminance bool,
) {
	if row == 1 && col == 1 && !hasFill {
		return
	}

	if srcW[col] <= 0 || srcH[row] <= 0 || dstW[col] <= 0 || dstH[row] <= 0 {
		return
	}

	if paintMaskBorderEdge(gray, canvasW, canvasH, img,
		srcX, srcY, srcW, srcH, dstX, dstY, dstW, dstH, row, col, hMode, vMode, luminance) {
		return
	}

	srcRect := image.Rect(srcX[col], srcY[row], srcX[col]+srcW[col], srcY[row]+srcH[row])
	destX0, destY0, destX1, destY1 := maskBorderDestInts(
		dstX[col], dstY[row], dstX[col]+dstW[col], dstY[row]+dstH[row], canvasW, canvasH)

	drawMaskBorderStretch(gray, canvasW, img, srcRect, destX0, destY0, destX1, destY1, luminance)
}

// paintMaskBorderEdge paints one edge cell in a repeat mode. It reports
// false when the cell takes the stretched paint (a corner, the center, or
// a stretch-mode edge).
func paintMaskBorderEdge(
	gray []byte, canvasW, canvasH int, img *image.NRGBA,
	srcX, srcY, srcW, srcH [3]int, dstX, dstY, dstW, dstH [3]float64,
	row, col int, hMode, vMode string, luminance bool,
) bool {
	if row != 1 && col != 1 {
		return false
	}

	mode := hMode
	if row == 1 {
		mode = vMode
	}

	if mode == fxStretch {
		return false
	}

	drawMaskBorderTiledEdge(gray, canvasW, canvasH, img,
		borderImageEdgeSource(srcX, srcY, srcW, srcH, row, col),
		dstX[col], dstY[row], dstW[col], dstH[row], row != 1, mode, luminance)

	return true
}

func maskBorderDestInts(x0, y0, x1, y1 float64, canvasW, canvasH int) (int, int, int, int) {
	clampX := func(v float64) int { return min(canvasW, max(0, int(math.Round(v)))) }
	clampY := func(v float64) int { return min(canvasH, max(0, int(math.Round(v)))) }

	return clampX(x0), clampY(y0), clampX(x1), clampY(y1)
}

// drawMaskBorderStretch samples one source rect stretched over one
// destination rect into the gray raster, nearest neighbour.
func drawMaskBorderStretch(
	gray []byte, canvasW int, img *image.NRGBA, src image.Rectangle,
	destX0, destY0, destX1, destY1 int, luminance bool,
) {
	if destX1 <= destX0 || destY1 <= destY0 || src.Dx() <= 0 || src.Dy() <= 0 {
		return
	}

	for destY := destY0; destY < destY1; destY++ {
		srcY := src.Min.Y + (destY-destY0)*src.Dy()/(destY1-destY0)

		for destX := destX0; destX < destX1; destX++ {
			srcX := src.Min.X + (destX-destX0)*src.Dx()/(destX1-destX0)
			gray[destY*canvasW+destX] = maskBorderSampleAlpha(img, srcX, srcY, luminance)
		}
	}
}

// drawMaskBorderTiledEdge paints one repeat-mode edge cell into the raster,
// mirroring appendBorderImageTiledEdge tile geometry and modes.
func drawMaskBorderTiledEdge(
	gray []byte, canvasW, canvasH int, img *image.NRGBA, src image.Rectangle,
	destX, destY, destW, destH float64, horizontal bool, mode string, luminance bool,
) {
	if destW <= 0 || destH <= 0 || src.Dx() <= 0 || src.Dy() <= 0 {
		return
	}

	along, across, cross, span := borderImageTileGeometry(src, destW, destH, horizontal)
	tile := cross * float64(along) / float64(across)

	paintStretch := func(part image.Rectangle, tileX0, tileY0, tileX1, tileY1 float64) {
		intX0, intY0, intX1, intY1 := maskBorderDestInts(tileX0, tileY0, tileX1, tileY1, canvasW, canvasH)
		drawMaskBorderStretch(gray, canvasW, img, part, intX0, intY0, intX1, intY1, luminance)
	}

	if !(tile >= minBorderImageTile) {
		paintStretch(src, destX, destY, destX+destW, destY+destH)

		return
	}

	paintTile := func(pos, used float64) {
		part := src

		if horizontal {
			width := int(math.Round(float64(src.Dx()) * (used / tile)))
			part.Max.X = part.Min.X + clampBorderImagePixel(max(width, 1), src.Dx())
			paintStretch(part, destX+pos, destY, destX+pos+used, destY+destH)
		} else {
			height := int(math.Round(float64(src.Dy()) * (used / tile)))
			part.Max.Y = part.Min.Y + clampBorderImagePixel(max(height, 1), src.Dy())
			paintStretch(part, destX, destY+pos, destX+destW, destY+pos+used)
		}
	}

	switch mode {
	case borderRepeatRound:
		appendBorderImageRoundTiles(span, tile, paintTile)
	case borderRepeatSpace:
		appendBorderImageSpaceTiles(span, tile, paintTile)
	default:
		appendBorderImageRepeatTiles(span, tile, paintTile)
	}
}

func maskBorderSampleAlpha(img *image.NRGBA, sx, sy int, luminance bool) byte {
	bounds := img.Bounds()
	sx = min(bounds.Max.X-1, max(bounds.Min.X, sx))
	sy = min(bounds.Max.Y-1, max(bounds.Min.Y, sy))
	pix := img.NRGBAAt(sx, sy)
	alpha := float64(pix.A) / float64(maskAlphaByteMax)

	if luminance {
		alpha = maskSampleAlpha(maskModeLuminance,
			float64(pix.R)/float64(maskAlphaByteMax), float64(pix.G)/float64(maskAlphaByteMax),
			float64(pix.B)/float64(maskAlphaByteMax), alpha)
	}

	return byte(min(maskAlphaByteMax, int(clampMaskAlpha(alpha)*maskAlphaByteMax+maskHalfPixel)))
}
