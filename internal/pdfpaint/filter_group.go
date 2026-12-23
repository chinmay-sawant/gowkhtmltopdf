package pdfpaint

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"

	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/bitmap"
)

// CSS filter on a group, with Skialess doing the pixel math. A list that only
// maps colors (brightness, grayscale, ...) is applied to each op's colors, so
// text stays text. blur() and drop-shadow() move pixels, so the whole group is
// painted by Skialess and placed as one image, with its text written invisibly
// on top so it can still be selected and searched.

const (
	// filterLayerZoom is the raster resolution in pixels per CSS px (288 dpi).
	filterLayerZoom = 3
	// filterTextAscent and filterTextHeight bound a text op around its
	// baseline, in font sizes.
	filterTextAscent = 1.2
	filterTextHeight = 1.6
)

func applyBlinklessFilters(
	res *Result, display *blinklayout.Display, groups map[*blinklayout.DisplayGroup]*BlendGroup,
) {
	rasterized := make(map[*blinklayout.DisplayGroup]bool)
	replaced := make(map[int][]Op)

	for index := range display.Ops {
		var spatial *blinklayout.DisplayGroup

		// The outermost moving filter wins: its raster holds the inner ones.
		for group := display.Ops[index].Group(); group != nil; group = group.Parent {
			if _, moves, ok := bitmap.FilterInfo(group.Filter); ok && moves {
				spatial = group
			}
		}

		_, projected := display.Ops[index].ProjectiveTransformValue()

		switch {
		case spatial == nil && projected && display.Ops[index].Kind == blinklayout.DisplayOpImage:
			rasterizeProjectedImage(res, display, index, groups)
		case spatial == nil:
			filterOpColors(&res.Ops[index], display.Ops[index].Group())
		case !rasterized[spatial]:
			rasterized[spatial] = true

			rasterizeFilterGroup(res, display, spatial, groups[spatial], replaced)
		}
	}

	spliceOps(res, replaced)
}

// filterOpColors runs every filter enclosing op over its colors and pictures,
// innermost first.
func filterOpColors(paintOp *Op, group *blinklayout.DisplayGroup) {
	for ; group != nil; group = group.Parent {
		if _, _, ok := bitmap.FilterInfo(group.Filter); !ok {
			continue
		}

		value := group.Filter
		paintOp.R, paintOp.G, paintOp.B = filterColor(value, paintOp.R, paintOp.G, paintOp.B)

		if paintOp.Grid != nil {
			for i := range paintOp.Grid.Segs {
				seg := &paintOp.Grid.Segs[i]
				seg.R, seg.G, seg.B = filterColor(value, seg.R, seg.G, seg.B)
			}
		}

		if paintOp.opExtra != nil {
			filterOpExtra(paintOp, value)
		}
	}
}

func filterOpExtra(paintOp *Op, value string) {
	extra := paintOp.detachExtra()
	if extra.TextStrokeWidth > 0 {
		rgb := extra.TextStrokeColor
		rgb[0], rgb[1], rgb[2] = filterColor(value, rgb[0], rgb[1], rgb[2])
		extra.TextStrokeColor = rgb
	}

	if len(extra.Image) > 0 {
		if data, ok := filterPicture(value, extra.Image); ok {
			extra.Image, paintOp.IsJPEG = data, false
		}
	}

	if extra.TextFill != nil {
		fill := *extra.TextFill
		if data, ok := filterPicture(value, fill.Image); ok {
			fill.Image = data
			extra.TextFill = &fill
		}
	}
}

func filterColor(value string, r, g, b float64) (float64, float64, float64) {
	pixel := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	channel := func(v float64) uint8 { return uint8(math.Round(min(max(v, 0), 1) * maskAlphaByteMax)) }
	pixel.SetNRGBA(0, 0, color.NRGBA{R: channel(r), G: channel(g), B: channel(b), A: maskAlphaByteMax})
	bitmap.ApplyFilter(pixel, value)
	out := pixel.NRGBAAt(0, 0)

	return float64(out.R) / maskAlphaByteMax, float64(out.G) / maskAlphaByteMax, float64(out.B) / maskAlphaByteMax
}

func filterPicture(value string, data []byte) ([]byte, bool) {
	decoded, err := decodeImageBytes(data)
	if err != nil {
		return nil, false
	}

	pixels := toNRGBA(decoded)
	bitmap.ApplyFilter(pixels, value)

	var out bytes.Buffer
	if err := png.Encode(&out, pixels); err != nil {
		return nil, false
	}

	return out.Bytes(), true
}

// rasterizeFilterGroup replaces the content of a group with its Skialess
// painting. The first content op becomes the image and the rest are
// deactivated, so box op ranges stay valid. Links keep working.
func rasterizeFilterGroup(
	res *Result, display *blinklayout.Display, root *blinklayout.DisplayGroup, mapped *BlendGroup,
	replaced map[int][]Op,
) {
	ops, members, bounds := filterGroupOps(display, root)
	if len(members) == 0 || bounds.Empty() {
		return
	}

	spread, _, _ := bitmap.FilterInfo(root.Filter)

	// Painted on its own, the group must not repeat its parents' effects.
	parent := root.Parent
	root.Parent = nil
	picture, ok := rasterPicture(res, display, ops, members[0], bounds.Inset(-spread-1))
	root.Parent = parent

	if !ok {
		return
	}

	picture.setBlendGroup(mapped)
	// The filters above this group still apply, now to the picture.
	filterOpColors(&picture, parent)

	for _, index := range members {
		if isTextOp(&res.Ops[index]) {
			hideText(&res.Ops[index])
		} else {
			res.Ops[index].Kind = convertBlinklessKind(blinklayout.DisplayOpNoop)
		}
	}

	// The picture takes the first slot; hidden text there stays above it.
	replaced[members[0]] = []Op{picture}
	if first := res.Ops[members[0]]; isTextOp(&first) {
		replaced[members[0]] = append(replaced[members[0]], first)
	}
}

func isTextOp(op *Op) bool { return op.Kind == OpText || op.Kind == OpBullet }

// hideText makes a text op paint nothing while its glyphs stay in the page.
func hideText(op *Op) {
	extra := op.detachExtra()
	extra.invisible, extra.TextStrokeWidth, extra.TextFill = true, 0, nil
	op.Bold = false
}

// filterGroupOps returns the ops of root and its descendants, which of them
// paint content, and a box around those.
func filterGroupOps(
	display *blinklayout.Display, root *blinklayout.DisplayGroup,
) ([]blinklayout.DisplayOp, []int, image.Rectangle) {
	var (
		members []int
		bounds  image.Rectangle
	)

	ops := make([]blinklayout.DisplayOp, 0, len(display.Ops))

	for index := range display.Ops {
		src := &display.Ops[index]
		if !inGroup(src, root) {
			continue
		}

		ops = append(ops, *src)

		if src.GroupBoundary() == 0 && src.LinkURI() == "" && src.Kind != blinklayout.DisplayOpNoop {
			members = append(members, index)
			bounds = bounds.Union(filterOpBounds(src, 1/display.PointsPerPixel))
		}
	}

	return ops, members, bounds
}

func inGroup(op *blinklayout.DisplayOp, root *blinklayout.DisplayGroup) bool {
	for group := op.Group(); group != nil; group = group.Parent {
		if group == root {
			return true
		}
	}

	return false
}

// rasterizeProjectedImage replaces an image under a 3D projection, which PDF
// image placement cannot express, with Skialess's painting of it.
func rasterizeProjectedImage(
	res *Result, display *blinklayout.Display, index int, groups map[*blinklayout.DisplayGroup]*BlendGroup,
) {
	src := &display.Ops[index]

	// The PDF applies the groups' effects itself.
	var restore []func()

	for group := src.Group(); group != nil; group = group.Parent {
		filter, mask, owner := group.Filter, group.Mask, group
		group.Filter, group.Mask = "", nil

		restore = append(restore, func() { owner.Filter, owner.Mask = filter, mask })
	}

	picture, painted := rasterPicture(res, display, []blinklayout.DisplayOp{*src}, index,
		filterOpBounds(src, 1/display.PointsPerPixel))

	for _, undo := range restore {
		undo()
	}

	if !painted {
		return
	}

	if group := src.Group(); group != nil {
		picture.setBlendGroup(mapBlinklessGroup(group, groups))
		filterOpColors(&picture, group)
	}

	res.Ops[index] = picture
}

// rasterPicture paints ops over bounds (canvas pixels) and returns an image op
// that takes the place, order and identity of res.Ops[target].
func rasterPicture(
	res *Result, display *blinklayout.Display, ops []blinklayout.DisplayOp, target int, bounds image.Rectangle,
) (Op, bool) {
	view := *display
	view.Ops = ops

	painted, err := bitmap.Layer(&view, bounds, filterLayerZoom)
	if err != nil || painted == nil {
		return Op{}, false //nolint:exhaustruct // unused
	}

	var data bytes.Buffer
	if err := png.Encode(&data, painted); err != nil {
		return Op{}, false //nolint:exhaustruct // unused
	}

	toPt := display.PointsPerPixel
	first := res.Ops[target]
	picture := newBorderImageOp(
		float64(bounds.Min.X)*toPt, float64(bounds.Min.Y)*toPt,
		float64(bounds.Dx())*toPt, float64(bounds.Dy())*toPt,
		data.Bytes(), painted.Bounds().Dx(), painted.Bounds().Dy(), false,
	)
	picture.ID, picture.Fixed, picture.Pinned, picture.StickyID = first.ID, first.Fixed, first.Pinned, first.StickyID
	picture.ZIndex, picture.ZIndexSet = first.ZIndex, first.ZIndexSet
	picture.Positioned, picture.PositionedSeq = first.Positioned, first.PositionedSeq

	if first.opExtra != nil && first.StackCtxID != 0 {
		extra := picture.detachExtra()
		extra.StackCtxID, extra.StackCtxParentID = first.StackCtxID, first.StackCtxParentID
	}

	return picture, true
}

// filterOpBounds is a generous canvas-pixel box around one op.
func filterOpBounds(source *blinklayout.DisplayOp, pxPerPt float64) image.Rectangle {
	left, top, right, bottom := source.X, source.Y, source.X+source.W, source.Y+source.H

	if p, ok := source.ProjectiveTransformValue(); ok && source.Kind == blinklayout.DisplayOpImage {
		ax, ay := p.Apply(left, top)
		bx, by := p.Apply(right, top)
		cx, cy := p.Apply(left, bottom)
		dx, dy := p.Apply(right, bottom)

		return pixelBounds(min(ax, bx, cx, dx), min(ay, by, cy, dy), max(ax, bx, cx, dx), max(ay, by, cy, dy), pxPerPt)
	}

	if source.Size > 0 && source.Text != "" {
		top = source.Y - source.Size*filterTextAscent
		bottom = top + source.Size*filterTextHeight
		right = source.X + max(source.W, source.Size)
	}

	grow := source.Width
	left, top, right, bottom = left-grow, top-grow, right+grow, bottom+grow

	if source.XformSet {
		matrix := source.Transform()
		cornerX := []float64{
			matrix.A*left + matrix.C*top + matrix.E,
			matrix.A*right + matrix.C*top + matrix.E,
			matrix.A*left + matrix.C*bottom + matrix.E,
			matrix.A*right + matrix.C*bottom + matrix.E,
		}
		cornerY := []float64{
			matrix.B*left + matrix.D*top + matrix.F,
			matrix.B*right + matrix.D*top + matrix.F,
			matrix.B*left + matrix.D*bottom + matrix.F,
			matrix.B*right + matrix.D*bottom + matrix.F,
		}
		left, right = min(cornerX[0], cornerX[1], cornerX[2], cornerX[3]), max(cornerX[0], cornerX[1], cornerX[2], cornerX[3])
		top, bottom = min(cornerY[0], cornerY[1], cornerY[2], cornerY[3]), max(cornerY[0], cornerY[1], cornerY[2], cornerY[3])
	}

	return pixelBounds(left, top, right, bottom, pxPerPt)
}

func pixelBounds(x0, y0, x1, y1, pxPerPt float64) image.Rectangle {
	return image.Rect(
		int(math.Floor(x0*pxPerPt)), int(math.Floor(y0*pxPerPt)),
		int(math.Ceil(x1*pxPerPt)), int(math.Ceil(y1*pxPerPt)),
	)
}
