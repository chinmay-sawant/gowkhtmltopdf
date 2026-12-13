package layout

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/skialess/backdrop"
)

// backdrop-filter storage, validation and paint emulation.
//
// Storage follows upstream Blinkless internal/layout/backdrop_filter.go:10
// (setBackdropFilterValue keeps a valid author string unchanged, a bad
// token leaves the earlier valid list in place) and its accepted-value
// gate (backdrop_filter.go:32): `none`, or a list of blur(<length>),
// saturate(<number>|<percentage>) and refract(<length>) functions with
// non-negative arguments. refract is a host extension upstream; locally
// it stays stored and grouped but has no pixel effect (named partial
// below).
//
// Paint: PDF has no backdrop-filter operator and the page stream cannot
// be sampled after the fact, so the local consumer rasterizes the
// already-emitted backdrop ops that overlap the element border box,
// applies blur/saturate to that raster in author order, crops it to the
// border box, and splices it into the display list as one background
// image op just before the element's own ops. The element group (created
// in enterBlendIsolation, field BlendGroup.BackdropFilter) still owns the
// element paint; the raster itself belongs to no group, so it paints in
// the parent stream under the group form, and following siblings are
// untouched. Backdrops containing text, lines, strokes, rounded fills or
// transformed images bail out whole (no raster, element paints as
// before): that is the honest subset boundary, proven for solid fill and
// image backdrops with blur and saturate.

const (
	backdropRasterPxPerPt   = 4.0
	backdropRasterMaxPx     = 1024.0
	backdropBlurMaxRasterPx = 18.0

	backdropSkialessMaxBlurPx       = 64.0
	backdropSkialessMaxSaturation   = 3.0
	backdropSkialessMaxRefractionPx = 16.0

	backdropFilterFontSize    = 16
	backdropBlurInflateFactor = 2

	backdropFuncBlur     = "blur"
	backdropFuncSaturate = "saturate"
	backdropFuncRefract  = "refract"
)

const (
	backdropSaturateWeightR     = 0.213
	backdropSaturateWeightG     = 0.715
	backdropSaturateWeightB     = 0.072
	backdropSaturateComplementR = 0.787
	backdropSaturateComplementG = 0.285
	backdropSaturateComplementB = 0.928
)

// backdropFunc is one parsed backdrop-filter function. val is points for
// blur/refract and a plain amount for saturate (1 = unchanged, a
// percentage already divided by 100).
type backdropFunc struct {
	name string
	val  float64
}

// setBackdropFilterValue stores a valid author string unchanged. A bad
// token is ignored so an earlier valid list stays in place.
func setBackdropFilterValue(style *ResolvedStyle, value string) {
	trimmed := strings.TrimSpace(value)
	if !backdropFilterValueAccepted(trimmed) {
		return
	}

	style.BackdropFilter = trimmed
}

// backdropFilterValueAccepted reports whether value is none or a list of
// blur/saturate/refract functions with non-negative arguments, in order.
// Mirrors upstream backdropFilterValueAccepted (backdrop_filter.go:32) and
// delegates standard px/number/percent lists to skialess/backdrop.Parse.
func backdropFilterValueAccepted(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}

	if strings.EqualFold(trimmed, cssDisplayNone) {
		return true
	}

	if _, ok := backdrop.Parse(trimmed); ok {
		return true
	}

	_, accepted := parseBackdropFilterFuncs(trimmed, backdropFilterFontSize)

	return accepted
}

// parseBackdropFilterFuncs parses a backdrop-filter value into its
// function list. Standard px/number/percent single-instance lists are
// decoded via skialess/backdrop.Parse; non-px CSS lengths, repeated
// functions, or unclamped values fall back to the local CSS length parser.
// ok is false for empty input and for any token outside the
// blur/saturate/refract vocabulary or with a bad argument.
func parseBackdropFilterFuncs(value string, fsize float64) ([]backdropFunc, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, false
	}

	if strings.EqualFold(trimmed, cssDisplayNone) {
		return nil, true
	}

	if parsed, ok := backdrop.Parse(trimmed); ok &&
		parsed.BlurPx < backdropSkialessMaxBlurPx &&
		parsed.Saturation < backdropSkialessMaxSaturation &&
		parsed.RefractionPx < backdropSkialessMaxRefractionPx {
		var funcs []backdropFunc
		if parsed.BlurPx > 0 {
			funcs = append(funcs, backdropFunc{name: backdropFuncBlur, val: pxToPt(parsed.BlurPx)})
		}

		if parsed.Saturation != 1 {
			funcs = append(funcs, backdropFunc{name: backdropFuncSaturate, val: parsed.Saturation})
		}

		if parsed.RefractionPx > 0 {
			funcs = append(funcs, backdropFunc{name: backdropFuncRefract, val: pxToPt(parsed.RefractionPx)})
		}

		return funcs, len(funcs) > 0
	}

	var funcs []backdropFunc

	rest := trimmed

	for rest != "" {
		name, args, next, ok := splitTransformFunc(rest)
		if !ok {
			return nil, false
		}

		fn, valid := backdropFuncAccepted(strings.ToLower(name), strings.TrimSpace(args), fsize)
		if !valid {
			return nil, false
		}

		funcs = append(funcs, fn)
		rest = next
	}

	return funcs, len(funcs) > 0
}

func backdropFuncAccepted(name, args string, fsize float64) (backdropFunc, bool) {
	switch name {
	case backdropFuncBlur, backdropFuncRefract:
		amount, ok := plainLength(args, fsize, 0)
		if !ok || amount < 0 {
			return backdropFunc{name: "", val: 0}, false
		}

		return backdropFunc{name: name, val: amount}, true
	case backdropFuncSaturate:
		amount, ok := backdropSaturateAmount(args)
		if !ok {
			return backdropFunc{name: "", val: 0}, false
		}

		return backdropFunc{name: name, val: amount}, true
	default:
		return backdropFunc{name: "", val: 0}, false
	}
}

func backdropSaturateAmount(args string) (float64, bool) {
	token := strings.TrimSpace(args)
	if token == "" {
		return 0, false
	}

	if before, found := strings.CutSuffix(token, "%"); found {
		number, err := strconv.ParseFloat(strings.TrimSpace(before), 64)
		if err != nil || number < 0 {
			return 0, false
		}

		return number / oneHundred, true
	}

	number, err := strconv.ParseFloat(token, 64)

	return number, err == nil && number >= 0
}

// hasBackdropFilter reports whether a backdrop-filter value creates a
// group. Empty and "none" paint directly. Mirrors upstream
// hasBackdropFilter (blend_group.go:164).
func hasBackdropFilter(value string) bool {
	trimmed := strings.TrimSpace(value)

	return trimmed != "" && !strings.EqualFold(trimmed, cssDisplayNone)
}

// applyBackdropFilters splices one filtered backdrop raster per
// backdrop-filter box into e.ops, just before that box's own ops. Called
// from finalizeChrome after deferred chrome ranges are final and before
// overflow clips, so clips also cut the raster. Boxes are processed from
// the highest op index down so an insertion never shifts the backdrop
// ops or the insert point of a box processed later.
func (e *engine) applyBackdropFilters(root *box) {
	if e == nil || root == nil {
		return
	}

	targets := backdropTargets(root)

	sort.SliceStable(targets, func(i, j int) bool {
		return targets[i].opStart > targets[j].opStart
	})

	for _, target := range targets {
		e.spliceBackdropRaster(root, target)
	}
}

// backdropTargets collects every box carrying a backdrop filter and a
// recorded op range, in tree order.
func backdropTargets(root *box) []*box {
	var targets []*box

	var walk func(boxNode *box)

	walk = func(boxNode *box) {
		if boxNode == nil {
			return
		}

		if boxNode.style != nil && hasBackdropFilter(boxNode.style.BackdropFilter) &&
			boxNode.opEnd >= boxNode.opStart && boxNode.w > 0 && boxNode.height > 0 {
			targets = append(targets, boxNode)
		}

		for _, child := range boxNode.children {
			walk(child)
		}
	}

	walk(root)

	return targets
}

// spliceBackdropRaster builds the filtered backdrop raster for one box
// and inserts it at the box's first op index, shifting box op ranges at
// or after the insertion point by one (the target box keeps its start,
// so the raster lands inside its range).
func (e *engine) spliceBackdropRaster(root, target *box) {
	rasterOp, ok := e.backdropRasterOp(target)
	if !ok {
		return
	}

	idx := target.opStart
	if idx < 0 {
		idx = 0
	}

	if idx > len(e.ops) {
		idx = len(e.ops)
	}

	e.ops = append(e.ops, Op{}) //nolint:exhaustruct // placeholder shifted below
	copy(e.ops[idx+1:], e.ops[idx:])
	e.ops[idx] = rasterOp

	var walk func(boxNode *box)

	walk = func(boxNode *box) {
		if boxNode == nil {
			return
		}

		if boxNode.opStart > idx {
			boxNode.opStart++
		}

		if boxNode.opEnd >= idx {
			boxNode.opEnd++
		}

		for _, child := range boxNode.children {
			walk(child)
		}
	}

	walk(root)
}

// backdropRasterOp rasterizes every paint op before the target box that
// overlaps the (blur-inflated) border box, filters the result, crops it
// to the border box and returns it as one background image op stamped
// like the box's first op. ok is false when there is no usable backdrop
// or an overlapping op kind the rasterizer does not model.
func (e *engine) backdropRasterOp(target *box) (Op, bool) {
	var empty Op

	funcs, parsed := parseBackdropFilterFuncs(target.style.BackdropFilter, target.style.FontSize)
	if !parsed || len(funcs) == 0 {
		return empty, false
	}

	rect := clipRect{x: target.x, y: target.y, w: target.w, h: target.height}
	region, scale := backdropRasterRegion(rect, funcs)

	img, paintedOK := e.rasterizeBackdropOps(region, scale, target.opStart)
	if !paintedOK {
		return empty, false
	}

	filtered := applyBackdropFuncs(img, funcs, scale)
	cropped := cropBackdropRaster(filtered, rect, region, scale)

	if cropped == nil {
		return empty, false
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, cropped); err != nil {
		return empty, false
	}

	rasterOp := Op{ //nolint:exhaustruct // stamp fields copied below
		Kind:         OpImage,
		X:            target.x,
		Y:            target.y,
		W:            target.w,
		H:            target.height,
		Alpha:        1,
		IsBackground: true,
	}
	rasterOp.setImage(buf.Bytes(), cropped.Bounds().Dx(), cropped.Bounds().Dy(), "")

	e.nextOpID++
	rasterOp.ID = e.nextOpID

	if target.opStart >= 0 && target.opStart < len(e.ops) {
		first := &e.ops[target.opStart]
		rasterOp.ZIndex = first.ZIndex
		rasterOp.ZIndexSet = first.ZIndexSet
		rasterOp.Positioned = first.Positioned
		rasterOp.PositionedSeq = first.PositionedSeq
		rasterOp.StickyID = first.StickyID
		rasterOp.Fixed = first.Fixed
		rasterOp.Pinned = first.Pinned
	}

	return rasterOp, true
}

// backdropRasterRegion returns the raster sample region (the border box
// inflated enough that blur can pull color from just outside the box)
// and the raster scale in pixels per point.
func backdropRasterRegion(rect clipRect, funcs []backdropFunc) (clipRect, float64) {
	blurPt := 0.0

	for _, fn := range funcs {
		if fn.name == backdropFuncBlur && fn.val > blurPt {
			blurPt = fn.val
		}
	}

	inflate := backdropBlurInflateFactor*blurPt + offsetHalf
	region := clipRect{
		x: rect.x - inflate, y: rect.y - inflate,
		w: rect.w + backdropBlurInflateFactor*inflate, h: rect.h + backdropBlurInflateFactor*inflate,
	}

	return region, backdropRasterScale(region, blurPt)
}

// backdropRasterScale picks the raster scale in pixels per point: the
// nominal scale, reduced so blur radius and dimensions fit their caps.
func backdropRasterScale(region clipRect, blurPt float64) float64 {
	scale := backdropRasterPxPerPt

	if blurPt > 0 {
		if byBlur := backdropBlurMaxRasterPx / blurPt; byBlur < scale {
			scale = byBlur
		}
	}

	if region.w > 0 {
		if byWidth := backdropRasterMaxPx / region.w; byWidth < scale {
			scale = byWidth
		}
	}

	if region.h > 0 {
		if byHeight := backdropRasterMaxPx / region.h; byHeight < scale {
			scale = byHeight
		}
	}

	if scale <= 0 {
		scale = 1
	}

	return scale
}

// rasterizeBackdropOps paints every op before index `before` that
// overlaps region into a fresh raster at the given scale, in display
// order. Only solid fills and images are modeled; any other overlapping
// paint op (text, line, stroke, grid) or a rounded/transformed shape
// rejects the whole raster.
func (e *engine) rasterizeBackdropOps(region clipRect, scale float64, before int) (*image.NRGBA, bool) {
	wPx := int(math.Ceil(region.w * scale))
	hPx := int(math.Ceil(region.h * scale))

	if wPx < 1 || hPx < 1 {
		return nil, false
	}

	img := image.NewNRGBA(image.Rect(0, 0, wPx, hPx))
	found := false
	limit := min(before, len(e.ops))

	for i := range limit {
		paintOp := &e.ops[i]
		if backdropOpSkipped(paintOp.Kind) {
			continue
		}

		if !opOverlapsRect(paintOp, region) {
			continue
		}

		if paintOp.Fixed {
			return nil, false
		}

		painted, reject := e.paintBackdropOp(img, region, scale, paintOp)
		if reject {
			return nil, false
		}

		found = found || painted
	}

	return img, found
}

// backdropOpSkipped reports whether an op kind never paints into the
// backdrop raster: markers and link annotations carry no pixels.
func backdropOpSkipped(kind OpKind) bool {
	return kind == opKindNoop || kind == OpUnknown || kind == OpLinkURI
}

// paintBackdropOp composites one overlapping op into the raster. It
// reports painted for a modeled fill or image, and reject for any op
// kind or shape the rasterizer does not model, which fails the raster.
func (e *engine) paintBackdropOp(img *image.NRGBA, region clipRect, scale float64, paintOp *Op) (bool, bool) {
	switch paintOp.Kind {
	case OpFillRect:
		if backdropOpHasRadius(paintOp) {
			return false, true
		}

		compositeBackdropFill(img, region, scale, paintOp)

		return true, false
	case OpImage:
		if paintOp.XformSet || !compositeBackdropImage(img, region, scale, paintOp) {
			return false, true
		}

		return true, false
	case OpUnknown, OpStrokeRect, OpLine, OpText, OpLinkURI, OpBullet, OpGridRun, opKindNoop:
		return false, true
	default:
		return false, true
	}
}

// backdropOpHasRadius reports whether a fill op carries any corner
// radius, which the rasterizer does not model.
func backdropOpHasRadius(paintOp *Op) bool {
	radii := [10]float64{
		paintOp.Radius, paintOp.RadiusTopLeft, paintOp.RadiusTopRight,
		paintOp.RadiusBottomRight, paintOp.RadiusBottomLeft,
		paintOp.RadiusY, paintOp.RadiusTopLeftY, paintOp.RadiusTopRightY,
		paintOp.RadiusBottomRightY, paintOp.RadiusBottomLeftY,
	}

	for _, radius := range radii {
		if radius != 0 {
			return true
		}
	}

	return false
}

func opOverlapsRect(paintOp *Op, rect clipRect) bool {
	x2 := math.Min(paintOp.X+paintOp.W, rect.x+rect.w)
	y2 := math.Min(paintOp.Y+paintOp.H, rect.y+rect.h)

	return x2 > math.Max(paintOp.X, rect.x) && y2 > math.Max(paintOp.Y, rect.y)
}

// backdropPixelRect converts a point-space intersection of an op with
// the sample region into raster pixel bounds.
func backdropPixelRect(img *image.NRGBA, region clipRect, scale float64, paintOp *Op) (image.Rectangle, bool) {
	minX := math.Max(paintOp.X, region.x)
	minY := math.Max(paintOp.Y, region.y)
	maxX := math.Min(paintOp.X+paintOp.W, region.x+region.w)
	maxY := math.Min(paintOp.Y+paintOp.H, region.y+region.h)

	if maxX <= minX || maxY <= minY {
		return image.Rectangle{Min: image.Point{X: 0, Y: 0}, Max: image.Point{X: 0, Y: 0}}, false
	}

	px0 := int(math.Floor((minX - region.x) * scale))
	py0 := int(math.Floor((minY - region.y) * scale))
	px1 := int(math.Ceil((maxX - region.x) * scale))
	py1 := int(math.Ceil((maxY - region.y) * scale))

	rect := image.Rectangle{
		Min: image.Point{X: max(px0, 0), Y: max(py0, 0)},
		Max: image.Point{X: min(px1, img.Bounds().Dx()), Y: min(py1, img.Bounds().Dy())},
	}

	return rect, !rect.Empty()
}

// overBackdrop composites one straight-alpha source pixel over the
// raster pixel at (x, y).
func overBackdrop(img *image.NRGBA, pixX, pixY int, srcR, srcG, srcB, srcA float64) {
	if srcA <= 0 {
		return
	}

	dst := img.NRGBAAt(pixX, pixY)
	dstAlpha := float64(dst.A) / maxRGBFloat
	outA := srcA + dstAlpha*(1-srcA)

	if outA <= 0 {
		img.SetNRGBA(pixX, pixY, color.NRGBA{R: 0, G: 0, B: 0, A: 0})

		return
	}

	blend := func(src float64, dstCh uint8) uint8 {
		d := float64(dstCh) / maxRGBFloat
		out := (src*srcA + d*dstAlpha*(1-srcA)) / outA

		return uint8(math.Round(clamp01(out) * maxRGBFloat))
	}

	img.SetNRGBA(pixX, pixY, color.NRGBA{
		R: blend(srcR, dst.R),
		G: blend(srcG, dst.G),
		B: blend(srcB, dst.B),
		A: uint8(math.Round(clamp01(outA) * maxRGBFloat)),
	})
}

func compositeBackdropFill(img *image.NRGBA, region clipRect, scale float64, paintOp *Op) {
	rect, ok := backdropPixelRect(img, region, scale, paintOp)
	if !ok {
		return
	}

	alpha := pdfPaintOpacity(paintOp, true)

	for pixY := rect.Min.Y; pixY < rect.Max.Y; pixY++ {
		for pixX := rect.Min.X; pixX < rect.Max.X; pixX++ {
			overBackdrop(img, pixX, pixY, paintOp.R, paintOp.G, paintOp.B, alpha)
		}
	}
}

func compositeBackdropImage(img *image.NRGBA, region clipRect, scale float64, paintOp *Op) bool {
	if len(paintOp.Image) == 0 || paintOp.W <= 0 || paintOp.H <= 0 {
		return false
	}

	srcImg, err := decodeImageBytes(paintOp.Image)
	if err != nil {
		return false
	}

	src := toNRGBA(srcImg)
	bounds := src.Bounds()

	if bounds.Dx() < 1 || bounds.Dy() < 1 {
		return false
	}

	rect, ok := backdropPixelRect(img, region, scale, paintOp)
	if !ok {
		return true
	}

	elementAlpha := pdfPaintOpacity(paintOp, false)

	compositeBackdropImagePixels(img, region, scale, paintOp, src, bounds, rect, elementAlpha)

	return true
}

// compositeBackdropImagePixels maps each raster pixel of an image op
// nearest-neighbor into the source image and composites it.
func compositeBackdropImagePixels(
	img *image.NRGBA, region clipRect, scale float64, paintOp *Op,
	src *image.NRGBA, bounds image.Rectangle, rect image.Rectangle, elementAlpha float64,
) {
	for pixY := rect.Min.Y; pixY < rect.Max.Y; pixY++ {
		dstPtY := region.y + float64(pixY)/scale
		srcPixY := int((dstPtY - paintOp.Y) / paintOp.H * float64(bounds.Dy()))

		for pixX := rect.Min.X; pixX < rect.Max.X; pixX++ {
			dstPtX := region.x + float64(pixX)/scale
			srcPixX := int((dstPtX - paintOp.X) / paintOp.W * float64(bounds.Dx()))

			if srcPixX < 0 || srcPixY < 0 || srcPixX >= bounds.Dx() || srcPixY >= bounds.Dy() {
				continue
			}

			srcPixel := src.NRGBAAt(bounds.Min.X+srcPixX, bounds.Min.Y+srcPixY)
			overBackdrop(img, pixX, pixY,
				float64(srcPixel.R)/maxRGBFloat, float64(srcPixel.G)/maxRGBFloat, float64(srcPixel.B)/maxRGBFloat,
				float64(srcPixel.A)/maxRGBFloat*elementAlpha)
		}
	}
}

// applyBackdropFuncs runs the parsed function list over the backdrop
// raster in author order. blur reuses the image filter Gaussian blur;
// saturate is the CSS filter saturate matrix; refract has no local
// painter and is a no-op (stored and grouped, pixel effect still open).
func applyBackdropFuncs(img *image.NRGBA, funcs []backdropFunc, scale float64) *image.NRGBA {
	for _, fn := range funcs {
		switch fn.name {
		case backdropFuncBlur:
			img = applyGaussianBlur(img, fn.val*scale)
		case backdropFuncSaturate:
			img = applyBackdropSaturate(img, fn.val)
		}
	}

	return img
}

func applyBackdropSaturate(img *image.NRGBA, amount float64) *image.NRGBA {
	bounds := img.Bounds()

	coefRR := backdropSaturateWeightR + backdropSaturateComplementR*amount
	coefRG := backdropSaturateWeightG - backdropSaturateWeightG*amount
	coefRB := backdropSaturateWeightB - backdropSaturateWeightB*amount
	coefGR := backdropSaturateWeightR - backdropSaturateWeightR*amount
	coefGG := backdropSaturateWeightG + backdropSaturateComplementG*amount
	coefGB := backdropSaturateWeightB - backdropSaturateWeightB*amount
	coefBR := backdropSaturateWeightR - backdropSaturateWeightR*amount
	coefBG := backdropSaturateWeightG - backdropSaturateWeightG*amount
	coefBB := backdropSaturateWeightB + backdropSaturateComplementB*amount

	for pixY := bounds.Min.Y; pixY < bounds.Max.Y; pixY++ {
		for pixX := bounds.Min.X; pixX < bounds.Max.X; pixX++ {
			pixel := img.NRGBAAt(pixX, pixY)
			redVal := float64(pixel.R) / maxRGBFloat
			greenVal := float64(pixel.G) / maxRGBFloat
			blueVal := float64(pixel.B) / maxRGBFloat

			nr := coefRR*redVal + coefRG*greenVal + coefRB*blueVal
			ng := coefGR*redVal + coefGG*greenVal + coefGB*blueVal
			nb := coefBR*redVal + coefBG*greenVal + coefBB*blueVal

			img.SetNRGBA(pixX, pixY, color.NRGBA{
				R: uint8(math.Round(clamp01(nr) * maxRGBFloat)),
				G: uint8(math.Round(clamp01(ng) * maxRGBFloat)),
				B: uint8(math.Round(clamp01(nb) * maxRGBFloat)),
				A: pixel.A,
			})
		}
	}

	return img
}

// cropBackdropRaster cuts the border-box rectangle out of the inflated
// sample region raster.
func cropBackdropRaster(img *image.NRGBA, rect, region clipRect, scale float64) *image.NRGBA {
	minX := int(math.Round((rect.x - region.x) * scale))
	minY := int(math.Round((rect.y - region.y) * scale))
	cropW := int(math.Round(rect.w * scale))
	cropH := int(math.Round(rect.h * scale))

	bounds := img.Bounds()
	if minX < 0 || minY < 0 || cropW < 1 || cropH < 1 || minX+cropW > bounds.Dx() || minY+cropH > bounds.Dy() {
		return nil
	}

	out := image.NewNRGBA(image.Rect(0, 0, cropW, cropH))

	for pixY := range cropH {
		for pixX := range cropW {
			out.SetNRGBA(pixX, pixY, img.NRGBAAt(bounds.Min.X+minX+pixX, bounds.Min.Y+minY+pixY))
		}
	}

	return out
}
