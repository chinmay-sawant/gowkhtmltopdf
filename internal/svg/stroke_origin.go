package svg

import "strings"

// Stroke origin and position semantics (phase 101.2.17
// stroke-origin, 101.2.18 stroke-position).
//
// Upstream grammar (blinkless internal/layout/declared_svgpaint.go):
// the origin box list at line 138 - match-parent, fill-box,
// stroke-box, content-box, padding-box, border-box - dispatched at
// lines 149-150 as one keyword; stroke-position at lines 151-152 is
// a comma list whose items svgPaintPosition (lines 284-297) accepts
// as one to four tokens: left, right, top, bottom, center, a length
// or a percentage. There is no margin-box value upstream. The local
// layout port (internal/layout/svg_strokes.go,
// normalizeSVGStrokeDraft) accepts the same values and bakes the
// first layer onto the shape; a malformed value never reaches here
// through HTML.
//
// Upstream consumer for plain shapes (blinkless
// internal/svg/paint_ext_tile.go:52-60 paintExtOriginBox, used at
// paint_ext_emit.go:157; cover box at paint_ext_emit.go:268):
//   - stroke-box and border-box grow the fill box by half the
//     stroke width on every side, so tile starts and percentage or
//     auto tile sizes measure from the stroke edge.
//   - fill-box, content-box, padding-box, match-parent, the empty
//     initial value and any unknown value give the fill box itself.
//     A bare SVG shape has no CSS content or padding box and no
//     parent box is available at raster time, so those values move
//     nothing, upstream and here. They are no-ops, not distinct
//     boxes this engine cannot compute.
//   - the cover box tiles must reach is the stroke box at double
//     width: the fill box grown by the full stroke width per side.
//
// Position resolution (free space = origin box minus tile, keyword
// and edge-offset forms, percentages of free space) is the shared
// tilelayout.Position math ported in stroke_repeat.go
// (srTilePosition) with lengths converted through srStrokeLength
// (px, pt, pc, in, cm, mm, q), matching upstream paintExtLength.
// This file owns the origin box choice and the first-layer reads.

// siStrokeOriginBox is the box stroke tiles are placed in for one
// stroke-origin value: siStrokeOriginBox mirrors upstream
// paintExtOriginBox for plain shapes.
func siStrokeOriginBox(origin string, bounds TileRect, strokeWidth float64) TileRect {
	switch strings.ToLower(strings.TrimSpace(origin)) {
	case "stroke-box", "border-box":
		half := strokeWidth / strokeAlignDouble

		return TileRect{X0: bounds.X0 - half, Y0: bounds.Y0 - half, X1: bounds.X1 + half, Y1: bounds.Y1 + half}
	default:
		return bounds
	}
}

// siStrokeCoverBox is the area stroke tiles must reach: the stroke
// box at double width (upstream paint_ext_emit.go:268).
func siStrokeCoverBox(bounds TileRect, strokeWidth float64) TileRect {
	return siStrokeOriginBox("stroke-box", bounds, strokeWidth*strokeAlignDouble)
}

// siStrokeOriginPosition reads the first comma layer of
// stroke-origin and stroke-position from the shape attributes
// (style declaration first, then attribute), lower-cased. Upstream
// paintExtReadTile (paint_ext_tile.go:36-46) reads the same first
// layer.
func siStrokeOriginPosition(attrs []emulateAttr) (string, string) {
	first := func(name string) string {
		value, _, _ := strings.Cut(strokeAlignRaw(attrs, name), ",")

		return strings.ToLower(strings.TrimSpace(value))
	}

	return first("stroke-origin"), first("stroke-position")
}
