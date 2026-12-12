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
// Mirrors upstream backdropFilterValueAccepted (backdrop_filter.go:32).
func backdropFilterValueAccepted(value string) bool {
	_, ok := parseBackdropFilterFuncs(value, 16)

	return ok
}

// parseBackdropFilterFuncs parses a backdrop-filter value into its
// function list. ok is false for empty input and for any token outside
// the blur/saturate/refract vocabulary or with a bad argument.
func parseBackdropFilterFuncs(value string, fsize float64) ([]backdropFunc, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, false
	}

	if strings.EqualFold(trimmed, cssDisplayNone) {
		return nil, true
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
	case "blur", "refract":
		amount, ok := plainLength(args, fsize, 0)
		if !ok || amount < 0 {
			return backdropFunc{}, false
		}

		return backdropFunc{name: name, val: amount}, true
	case "saturate":
		amount, ok := backdropSaturateAmount(args)
		if !ok {
			return backdropFunc{}, false
		}

		return backdropFunc{name: name, val: amount}, true
	default:
		return backdropFunc{}, false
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

		return number / 100, true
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

	var targets []*box

	var walk func(b *box)

	walk = func(b *box) {
		if b == nil {
			return
		}

		if b.style != nil && hasBackdropFilter(b.style.BackdropFilter) &&
			b.opEnd >= b.opStart && b.w > 0 && b.height > 0 {
			targets = append(targets, b)
		}

		for _, child := range b.children {
			walk(child)
		}
	}

	walk(root)

	sort.SliceStable(targets, func(i, j int) bool {
		return targets[i].opStart > targets[j].opStart
	})

	for _, target := range targets {
		e.spliceBackdropRaster(root, target)
	}
}

// spliceBackdropRaster builds the filtered backdrop raster for one box
// and inserts it at the box's first op index, shifting box op ranges at
// or after the insertion point by one (the target box keeps its start,
// so the raster lands inside its range).
func (e *engine) spliceBackdropRaster(root, target *box) {
	op, ok := e.backdropRasterOp(target)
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
	e.ops[idx] = op

	var walk func(b *box)

	walk = func(b *box) {
		if b == nil {
			return
		}

		if b.opStart > idx {
			b.opStart++
		}

		if b.opEnd >= idx {
			b.opEnd++
		}

		for _, child := range b.children {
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

	funcs, ok := parseBackdropFilterFuncs(target.style.BackdropFilter, target.style.FontSize)
	if !ok || len(funcs) == 0 {
		return empty, false
	}

	rect := clipRect{x: target.x, y: target.y, w: target.w, h: target.height}
	region, scale := backdropRasterRegion(rect, funcs)

	img, ok := e.rasterizeBackdropOps(region, scale, target.opStart)
	if !ok {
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

	op := Op{ //nolint:exhaustruct // stamp fields copied below
		Kind:         OpImage,
		X:            target.x,
		Y:            target.y,
		W:            target.w,
		H:            target.height,
		Alpha:        1,
		IsBackground: true,
	}
	op.setImage(buf.Bytes(), cropped.Bounds().Dx(), cropped.Bounds().Dy(), "")

	e.nextOpID++
	op.ID = e.nextOpID

	if target.opStart >= 0 && target.opStart < len(e.ops) {
		first := &e.ops[target.opStart]
		op.ZIndex = first.ZIndex
		op.ZIndexSet = first.ZIndexSet
		op.Positioned = first.Positioned
		op.PositionedSeq = first.PositionedSeq
		op.StickyID = first.StickyID
		op.Fixed = first.Fixed
		op.Pinned = first.Pinned
	}

	return op, true
}

// backdropRasterRegion returns the raster sample region (the border box
// inflated enough that blur can pull color from just outside the box)
// and the raster scale in pixels per point.
func backdropRasterRegion(rect clipRect, funcs []backdropFunc) (clipRect, float64) {
	blurPt := 0.0

	for _, fn := range funcs {
		if fn.name == "blur" && fn.val > blurPt {
			blurPt = fn.val
		}
	}

	inflate := 2*blurPt + 0.5
	region := clipRect{
		x: rect.x - inflate, y: rect.y - inflate,
		w: rect.w + 2*inflate, h: rect.h + 2*inflate,
	}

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

	return region, scale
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

	for i := 0; i < limit; i++ {
		op := &e.ops[i]
		if op.Kind == opKindNoop || op.Kind == OpUnknown || op.Kind == OpLinkURI {
			continue
		}

		if !opOverlapsRect(op, region) {
			continue
		}

		if op.Fixed {
			return nil, false
		}

		switch op.Kind {
		case OpFillRect:
			if op.Radius != 0 || op.RadiusTopLeft != 0 || op.RadiusTopRight != 0 ||
				op.RadiusBottomRight != 0 || op.RadiusBottomLeft != 0 ||
				op.RadiusY != 0 || op.RadiusTopLeftY != 0 || op.RadiusTopRightY != 0 ||
				op.RadiusBottomRightY != 0 || op.RadiusBottomLeftY != 0 {
				return nil, false
			}

			compositeBackdropFill(img, region, scale, op)
			found = true
		case OpImage:
			if op.XformSet || !compositeBackdropImage(img, region, scale, op) {
				return nil, false
			}

			found = true
		default:
			return nil, false
		}
	}

	return img, found
}

func opOverlapsRect(op *Op, rect clipRect) bool {
	x2 := math.Min(op.X+op.W, rect.x+rect.w)
	y2 := math.Min(op.Y+op.H, rect.y+rect.h)

	return x2 > math.Max(op.X, rect.x) && y2 > math.Max(op.Y, rect.y)
}

// backdropPixelRect converts a point-space intersection of an op with
// the sample region into raster pixel bounds.
func backdropPixelRect(img *image.NRGBA, region clipRect, scale float64, op *Op) (image.Rectangle, bool) {
	x0 := math.Max(op.X, region.x)
	y0 := math.Max(op.Y, region.y)
	x1 := math.Min(op.X+op.W, region.x+region.w)
	y1 := math.Min(op.Y+op.H, region.y+region.h)
	if x1 <= x0 || y1 <= y0 {
		return image.Rectangle{}, false
	}

	px0 := int(math.Floor((x0 - region.x) * scale))
	py0 := int(math.Floor((y0 - region.y) * scale))
	px1 := int(math.Ceil((x1 - region.x) * scale))
	py1 := int(math.Ceil((y1 - region.y) * scale))

	rect := image.Rectangle{
		Min: image.Point{X: max(px0, 0), Y: max(py0, 0)},
		Max: image.Point{X: min(px1, img.Bounds().Dx()), Y: min(py1, img.Bounds().Dy())},
	}

	return rect, !rect.Empty()
}

// overBackdrop composites one straight-alpha source pixel over the
// raster pixel at (x, y).
func overBackdrop(img *image.NRGBA, x, y int, r, g, b, a float64) {
	if a <= 0 {
		return
	}

	dst := img.NRGBAAt(x, y)
	da := float64(dst.A) / 255
	outA := a + da*(1-a)
	if outA <= 0 {
		img.SetNRGBA(x, y, color.NRGBA{})

		return
	}

	blend := func(src float64, dstCh uint8) uint8 {
		d := float64(dstCh) / 255
		out := (src*a + d*da*(1-a)) / outA

		return uint8(math.Round(clamp01(out) * 255))
	}

	img.SetNRGBA(x, y, color.NRGBA{
		R: blend(r, dst.R),
		G: blend(g, dst.G),
		B: blend(b, dst.B),
		A: uint8(math.Round(clamp01(outA) * 255)),
	})
}

func compositeBackdropFill(img *image.NRGBA, region clipRect, scale float64, op *Op) {
	rect, ok := backdropPixelRect(img, region, scale, op)
	if !ok {
		return
	}

	alpha := pdfPaintOpacity(op, true)

	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			overBackdrop(img, x, y, op.R, op.G, op.B, alpha)
		}
	}
}

func compositeBackdropImage(img *image.NRGBA, region clipRect, scale float64, op *Op) bool {
	if len(op.Image) == 0 || op.W <= 0 || op.H <= 0 {
		return false
	}

	srcImg, err := decodeImageBytes(op.Image)
	if err != nil {
		return false
	}

	src := toNRGBA(srcImg)
	bounds := src.Bounds()
	if bounds.Dx() < 1 || bounds.Dy() < 1 {
		return false
	}

	rect, ok := backdropPixelRect(img, region, scale, op)
	if !ok {
		return true
	}

	elementAlpha := pdfPaintOpacity(op, false)

	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		dstPtY := region.y + float64(y)/scale
		sy := int((dstPtY - op.Y) / op.H * float64(bounds.Dy()))

		for x := rect.Min.X; x < rect.Max.X; x++ {
			dstPtX := region.x + float64(x)/scale
			sx := int((dstPtX - op.X) / op.W * float64(bounds.Dx()))

			if sx < 0 || sy < 0 || sx >= bounds.Dx() || sy >= bounds.Dy() {
				continue
			}

			c := src.NRGBAAt(bounds.Min.X+sx, bounds.Min.Y+sy)
			overBackdrop(img, x, y,
				float64(c.R)/255, float64(c.G)/255, float64(c.B)/255,
				float64(c.A)/255*elementAlpha)
		}
	}

	return true
}

// applyBackdropFuncs runs the parsed function list over the backdrop
// raster in author order. blur reuses the image filter Gaussian blur;
// saturate is the CSS filter saturate matrix; refract has no local
// painter and is a no-op (stored and grouped, pixel effect still open).
func applyBackdropFuncs(img *image.NRGBA, funcs []backdropFunc, scale float64) *image.NRGBA {
	for _, fn := range funcs {
		switch fn.name {
		case "blur":
			img = applyGaussianBlur(img, fn.val*scale)
		case "saturate":
			img = applyBackdropSaturate(img, fn.val)
		case "refract":
			// Host extension with no local painter; see file comment.
		}
	}

	return img
}

func applyBackdropSaturate(img *image.NRGBA, amount float64) *image.NRGBA {
	bounds := img.Bounds()
	s := amount

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			r := float64(c.R) / 255
			g := float64(c.G) / 255
			b := float64(c.B) / 255

			nr := (0.213+0.787*s)*r + (0.715-0.715*s)*g + (0.072-0.072*s)*b
			ng := (0.213-0.213*s)*r + (0.715+0.285*s)*g + (0.072-0.072*s)*b
			nb := (0.213-0.213*s)*r + (0.715-0.715*s)*g + (0.072+0.928*s)*b

			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(clamp01(nr) * 255)),
				G: uint8(math.Round(clamp01(ng) * 255)),
				B: uint8(math.Round(clamp01(nb) * 255)),
				A: c.A,
			})
		}
	}

	return img
}

// cropBackdropRaster cuts the border-box rectangle out of the inflated
// sample region raster.
func cropBackdropRaster(img *image.NRGBA, rect, region clipRect, scale float64) *image.NRGBA {
	x0 := int(math.Round((rect.x - region.x) * scale))
	y0 := int(math.Round((rect.y - region.y) * scale))
	w := int(math.Round(rect.w * scale))
	h := int(math.Round(rect.h * scale))

	bounds := img.Bounds()
	if x0 < 0 || y0 < 0 || w < 1 || h < 1 || x0+w > bounds.Dx() || y0+h > bounds.Dy() {
		return nil
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.SetNRGBA(x, y, img.NRGBAAt(bounds.Min.X+x0+x, bounds.Min.Y+y0+y))
		}
	}

	return out
}
