package pdfpaint

import (
	"bytes"
	"slices"

	blinklayout "github.com/chinmay-sawant/blinkless/layout"
)

// repaintFunc lays one box's background-image layers out for a border box.
type repaintFunc = func(posX, posY, width, height float64) []blinklayout.DisplayOp

// repaintGrownBackgrounds lays the background images of every box that
// pagination made taller out again. Chrome paints them over the whole stitched
// box, so size, position and repeat all follow the new height; stretching the
// old operations would distort images and leave tiles missing.
func repaintGrownBackgrounds(res *Result) {
	replaced := map[int][]Op{} // by the index of the op the new layers replace

	var walk func(*box)

	walk = func(boxNode *box) {
		if boxNode.bgRepaint != nil && boxNode.height > boxNode.bgHeight+layoutCoordEpsilon {
			repaintBoxBackground(res, boxNode, replaced)
		}

		for _, child := range boxNode.children {
			walk(child)
		}
	}

	walk(res.root)
	spliceOps(res, replaced)
}

func repaintBoxBackground(res *Result, boxNode *box, replaced map[int][]Op) {
	old := convertRepaint(boxNode.bgRepaint(boxNode.x, boxNode.y, boxNode.w, boxNode.bgHeight))

	var matched []int

	forEachOwnOp(res, boxNode, func(idx int) {
		if isFlowBackground(&res.Ops[idx]) && slices.ContainsFunc(old, func(layer Op) bool {
			return samePiece(&res.Ops[idx], &layer)
		}) {
			matched = append(matched, idx)
		}
	})

	if len(matched) == 0 {
		return
	}

	layers := convertRepaint(boxNode.bgRepaint(boxNode.x, boxNode.y, boxNode.w, boxNode.height))
	boxNode.bgHeight = boxNode.height

	for _, idx := range matched {
		replaced[idx] = nil
	}

	for _, layer := range layers {
		replaced[matched[0]] = append(replaced[matched[0]], withBackgroundLayer(res.Ops[matched[0]], layer))
	}
}

// samePiece reports the same picture at the same place across the box.
// Pagination may have moved it down the page, so Y is not compared.
func samePiece(painted, layer *Op) bool {
	return nearLayout(painted.X, layer.X) && nearLayout(painted.W, layer.W) &&
		nearLayout(painted.H, layer.H) && bytes.Equal(painted.Image, layer.Image)
}

// withBackgroundLayer is painted, which carries the box's group and stacking
// state, showing the picture of layer.
func withBackgroundLayer(painted, layer Op) Op {
	painted.opExtra = cloneOpExtra(painted.opExtra)
	painted.X, painted.Y, painted.W, painted.H = layer.X, layer.Y, layer.W, layer.H
	painted.IsJPEG = layer.IsJPEG
	painted.setImage(layer.Image, layer.ImgW, layer.ImgH, painted.Alt)

	if layer.BlendMode != "" {
		painted.setBlendMode(layer.BlendMode)
	}

	return painted
}

func convertRepaint(src []blinklayout.DisplayOp) []Op {
	ops := make([]Op, len(src))
	runs, segs := 0, 0

	for i := range src {
		ops[i] = convertBlinklessOp(&src[i], nil, nil, nil, nil, nil, &runs, &segs)
	}

	return ops
}

// forEachOwnOp visits the ops of boxNode that none of its children emitted.
func forEachOwnOp(res *Result, boxNode *box, visit func(idx int)) {
	next := max(boxNode.opStart, 0)
	visitTo := func(end int) {
		for ; next < end && next < len(res.Ops); next++ {
			visit(next)
		}
	}

	for _, child := range boxNode.children {
		if child == nil || child.opEnd < child.opStart {
			continue
		}

		visitTo(child.opStart)
		next = max(next, child.opEnd+1)
	}

	visitTo(boxNode.opEnd + 1)
}

// spliceOps replaces each listed op by its ops and keeps box ranges valid.
func spliceOps(res *Result, replaced map[int][]Op) {
	if len(replaced) == 0 {
		return
	}

	spans := make([]opSpan, len(res.Ops))
	out := make([]Op, 0, len(res.Ops))

	for idx := range res.Ops {
		start := len(out)

		if ops, ok := replaced[idx]; !ok {
			out = append(out, res.Ops[idx])
		} else {
			out = append(out, ops...)
		}

		spans[idx] = opSpan{start: start, end: len(out) - 1}
	}

	res.Ops = out
	remapBoxOpRanges(res.root, spans)
}
