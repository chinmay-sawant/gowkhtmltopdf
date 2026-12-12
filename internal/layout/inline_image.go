package layout

// This file owns inline replaced-content (image) emission: chrome insets,
// bitmap filters, object-fit sizing, and clip-path masking.

func (e *engine) applyInlineImageBorders(item *inlineItem, leftX, top float64) (float64, float64, float64, float64) {
	imgX, imgY, imgW, imgH := leftX, top, item.w, item.h
	if item.style == nil || !inlineHasBorder(*item.style) {
		return imgX, imgY, imgW, imgH
	}

	if item.thumbImg {
		// Collapsed figure owns L/R/T; only the image/caption separator paints.
		e.emitThumbImageBottomSeparator(*item.style, leftX, top, item.w, item.h)

		return imgX, imgY, imgW, imgH
	}

	insetL := e.inlineChromeLeft(item.style)
	insetT := e.inlineChromeTop(item.style)
	insetR := e.inlineChromeRight(item.style)
	insetB := e.inlineChromeBottom(item.style)
	imgX += insetL
	imgY += insetT
	imgW -= insetL + insetR
	imgH -= insetT + insetB

	for _, op := range e.borderOps(*item.style, leftX, top, item.w, item.h) {
		e.add(op)
	}

	return imgX, imgY, imgW, imgH
}

// emitInlineImage places an image (or inline-block) item on the line and
// returns the updated x cursor. Replaced content never receives text
// underline decorations (that was the thumb hairline source).
func (e *engine) emitInlineImage(
	item *inlineItem, leftX, lineY, lineH, baseline, justifyGap float64,
	gapAfter bool, und *undRun,
) float64 {
	und.flush(e)

	top := e.alignedInlineTop(item, lineY, lineH, baseline)
	paintX := leftX + item.relDX
	paintTop := top + item.relDY
	imgX, imgY, imgW, imgH := e.applyInlineImageBorders(item, paintX, paintTop)

	e.paintInlineImageItem(item, paintX, paintTop, imgX, imgY, imgW, imgH)

	if item.href != "" {
		e.add((Op{ //nolint:exhaustruct // intentional zero fields
			Kind: OpLinkURI, X: paintX, Y: paintTop, W: item.w, H: item.h,
		}).withURI(item.href))
	}

	leftX += item.w + item.marginR
	if gapAfter && isJustifyGapAfter(*item) {
		leftX += justifyGap
	}

	return leftX
}

// paintInlineImageItem paints one inline image bitmap: filters, object-fit
// sizing, and clip-path masking, mirroring the replaced-image paint path.
//
//nolint:cyclop // paintInlineImageItem keeps its decision branches together
func (e *engine) paintInlineImageItem(item *inlineItem, leftX, top, imgX, imgY, imgW, imgH float64) {
	if item.imgRef == nil || item.imgRef.data == nil || imgW <= 0 || imgH <= 0 {
		return
	}

	imgData := item.imgRef.data
	isJPEG := item.imgRef.isJPEG
	sty := ResolvedStyle{} //nolint:exhaustruct // image paint defaults are filled conditionally

	if item.style != nil {
		sty = *item.style
	}

	if sty.Filter != "" {
		filters := parseFilterList(sty.Filter, sty.Color, sty.FontSize)
		imgData = applyImageFilterToImage(imgData, filters)
		isJPEG = false
	}

	intrinsicW, intrinsicH := replacedIntrinsicPt(e, sty, item.imgRef)
	imgData, isJPEG, pixW, pixH, fitX, fitY, fitW, fitH := objectFitCroppedPaint(
		sty, imgData, isJPEG, item.imgRef.w, item.imgRef.h, imgX, imgY, imgW, imgH, intrinsicW, intrinsicH,
	)

	if len(imgData) == 0 {
		return
	}

	if clipShape, ok := e.clipShapeForStyle(sty, item.w, item.h); ok {
		if masked := maskImageWithClipPath(
			imgData, withClipRule(clipShape, sty.ClipRule), fitX, fitY, fitW, fitH, leftX, top, item.w, item.h,
		); masked != nil {
			imgData = masked
			isJPEG = false
		}
	}

	if masked := maskObjectViewBoxShape(imgData, sty.ObjectViewBox, sty.FontSize,
		fitX, fitY, fitW, fitH, fitX, fitY, fitW, fitH); masked != nil {
		imgData, isJPEG = masked, false
	}

	e.add((Op{ //nolint:exhaustruct // intentional zero fields
		Kind: OpImage, X: fitX, Y: fitY, W: fitW, H: fitH, IsJPEG: isJPEG,
	}).withImage(imgData, pixW, pixH, item.alt).withImageRendering(sty.ImageRendering))
}
