package layout

import (
	"math"
	"strings"
)

const (
	backgroundAttachmentLocal = "local"
)

const (
	fixedOpSlackCount = 16
)

// Bounded model for background-attachment: fixed in this paginated engine
// (row 100.1.2, reversing the earlier fixed-paints-as-scroll decision):
//
//   - The positioning area is the page content box, not the element box.
//     background-origin does not apply to a fixed layer, matching the CSS
//     Backgrounds rule that fixed positions against the viewport; here the
//     viewport of a printed page is its content box.
//   - background-size and background-position percentages resolve against
//     that page box (layout Options Width and Height).
//   - The layer paints only on pages where the element itself has a
//     fragment (its background-clip box intersects the page). It does not
//     stamp onto pages with no part of the element.
//   - On each such page the layer sits at the same page-relative anchor
//     and is clipped to the element fragment on that page, so a tall
//     element shows the identical page-relative layer on every page it
//     fragments across while its content flows on.
//   - scroll and local keep the element-box positioning area unchanged.
//
// Layout emits one template op per fixed layer instead of the final tiles.
// The template rect is the positioned tile clipped to the element clip box
// and to the anchor page band (or a sliver at the clip corner when the tile
// misses the element on that page), so consumers that never paginate (the
// single-canvas image rasterizer, header and footer bands) paint a sane
// in-element fallback. Paint expands templates into per-page tiles after
// pagination settles, in expandFixedBackgroundLayers.
//
// Known bounds: the page box is the uniform layout page (named-page margin
// variation at paint time does not re-resolve sizes), a clip-path shape on
// the same element keeps scroll behavior for its layers, and template
// tracking assumes pagination shifts move the template together with the
// element chrome, which the box-range shifts do.

type bgFixedInfo struct {
	// AnchorX and AnchorY are the page-relative positioned tile origin:
	// AnchorX is a canvas X (pages share the content-left origin) and
	// AnchorY is measured from the page content top.
	AnchorX, AnchorY float64
	TileW, TileH     float64
	// PageW and PageH are the layout page content box the size and
	// position percentages resolved against.
	PageW, PageH float64
	// ClipDX and ClipDY are the clip box origin minus the template rect
	// origin at layout time. Uniform pagination shifts move both by the
	// same delta, so the offset recovers the final clip box at paint time.
	ClipDX, ClipDY float64
	ClipW, ClipH   float64
	RepeatX        string
	RepeatY        string
}

func (op *Op) bgFixed() *bgFixedInfo {
	if op == nil || op.opExtra == nil {
		return nil
	}

	return op.opExtra.bgFixed
}

func (op *Op) setBgFixed(info *bgFixedInfo) {
	op.detachExtra().bgFixed = info
}

// bgAttachmentForLayer resolves the background-attachment token for one
// layer index. A comma list cycles per layer like background-size; unknown
// or empty tokens read as scroll (the cascade gate has already rejected a
// malformed longhand winner, so an earlier valid fixed survives to here).
func bgAttachmentForLayer(value string, layerIndex int) string {
	parts := splitCommaLayers(value)
	if len(parts) == 0 {
		return overflowScroll
	}

	if layerIndex < 0 {
		layerIndex = 0
	}

	switch strings.ToLower(strings.TrimSpace(parts[layerIndex%len(parts)])) {
	case fieldSizingFixed, backgroundAttachmentLocal:
		return strings.ToLower(strings.TrimSpace(parts[layerIndex%len(parts)]))
	default:
		return overflowScroll
	}
}

// fixedPageOrigin returns the page content box, in document canvas
// coordinates, of the page holding posY. ok is false when the layout page
// geometry is unknown (Options Height unset), in which case fixed layers
// keep scroll behavior.
func fixedPageOrigin(e *engine, posY float64) (float64, float64, float64, float64, bool) {
	pageW, pageH := e.opts.Width, e.opts.Height
	if pageW <= 0 || pageH <= 0 {
		return 0, 0, 0, 0, false
	}

	page, bounded := checkedFlowPageOfY(posY, pageH)
	if !bounded {
		return 0, 0, 0, 0, false
	}

	pageStart := float64(page) * pageH

	return pageStart, pageW, pageH, pageStart, true
}

func intersectClipRects(a, b clipRect) clipRect {
	x1 := math.Max(a.x, b.x)
	y1 := math.Max(a.y, b.y)
	x2 := math.Min(a.x+a.w, b.x+b.w)
	y2 := math.Min(a.y+a.h, b.y+b.h)

	return clipRect{x: x1, y: y1, w: math.Max(0, x2-x1), h: math.Max(0, y2-y1)}
}

// appendFixedTemplate emits the single template op for one fixed layer.
// destX and destY are document coordinates on the anchor page (the page
// holding the element top at layout time); pageStart is that page top.
//
//nolint:cyclop // appendFixedTemplate keeps its decision branches together
func appendFixedTemplate(
	dst []Op, baseOp Op, clip clipRect,
	destX, destY, destW, destH, pageStart, pageW, pageH float64,
	repeatX, repeatY string,
) []Op {
	if destW <= 0 || destH <= 0 || clip.w <= 0 || clip.h <= 0 {
		return dst
	}

	tile := clipRect{x: destX, y: destY, w: destW, h: destH}
	band := clipRect{x: 0, y: pageStart, w: pageW, h: pageH}
	rect := intersectClipRects(intersectClipRects(tile, clip), band)

	template := baseOp
	if rect.w > clipPointTolerance && rect.h > clipPointTolerance {
		template.X, template.Y, template.W, template.H = rect.x, rect.y, rect.w, rect.h
	} else {
		// The tile misses the element on the anchor page. Keep a sliver
		// inside the first fragment so generic clipping and pagination
		// passes retain the op; the stored clip offset still recovers
		// the element clip box, and expansion may paint the tile on a
		// later page where the fragment reaches it.
		frag := intersectClipRects(clip, band)
		if frag.w <= clipPointTolerance || frag.h <= clipPointTolerance {
			frag = clip
		}

		template.X, template.Y = frag.x, frag.y
		template.W = math.Min(1, frag.w)
		template.H = math.Min(1, frag.h)

		if template.W <= clipPointTolerance {
			template.W = frag.w
		}

		if template.H <= clipPointTolerance {
			template.H = frag.h
		}
	}

	template.setBgFixed(&bgFixedInfo{
		AnchorX: destX, AnchorY: destY - pageStart,
		TileW: destW, TileH: destH,
		PageW: pageW, PageH: pageH,
		ClipDX: clip.x - template.X, ClipDY: clip.y - template.Y,
		ClipW: clip.w, ClipH: clip.h,
		RepeatX: repeatX, RepeatY: repeatY,
	})

	return append(dst, template)
}

// expandFixedBackgroundLayers replaces each fixed-layer template op with
// one set of tiles per page its recovered clip box fragments across. It
// runs in Paint after every pagination shift and split has settled, so the
// clip box recovered from the template position is final, and before page
// buckets are rebuilt. Clones keep the template op ID, like split
// fragments, and box op ranges are remapped over the rewritten slice.
//
//nolint:cyclop // expandFixedBackgroundLayers keeps its decision branches together
func expandFixedBackgroundLayers(res *Result, contentH float64) {
	if res == nil || contentH <= 0 {
		return
	}

	found := false

	for i := range res.Ops {
		if res.Ops[i].Kind == OpImage && res.Ops[i].bgFixed() != nil {
			found = true

			break
		}
	}

	if !found {
		return
	}

	spans := make([]opSpan, len(res.Ops))
	out := make([]Op, 0, len(res.Ops)+fixedOpSlackCount)

	for idx := range res.Ops {
		paintOp := res.Ops[idx]
		start := len(out)
		info := paintOp.bgFixed()

		if paintOp.Kind != OpImage || info == nil {
			out = append(out, paintOp)
			spans[idx] = opSpan{start: start, end: len(out) - 1}

			continue
		}

		out = appendFixedPageClones(out, paintOp, info, contentH)
		if len(out) > start {
			spans[idx] = opSpan{start: start, end: len(out) - 1}
		} else {
			spans[idx] = opSpan{start: start, end: start - 1}
		}
	}

	res.Ops = out
	remapBoxOpRanges(res.root, spans)
}

func appendFixedPageClones(dst []Op, template Op, info *bgFixedInfo, contentH float64) []Op {
	clipDoc := clipRect{
		x: template.X + info.ClipDX, y: template.Y + info.ClipDY,
		w: info.ClipW, h: info.ClipH,
	}
	if clipDoc.w <= 0 || clipDoc.h <= 0 {
		return dst
	}

	firstPage, bounded := checkedFlowPageOfY(clipDoc.y+layoutCoordEpsilon, contentH)
	if !bounded {
		return append(dst, template)
	}

	lastPage, bounded := checkedFlowPageOfY(clipDoc.y+clipDoc.h-layoutCoordEpsilon, contentH)
	if !bounded || lastPage < firstPage {
		lastPage = firstPage
	}

	baseOp := template
	baseOp.opExtra = template.detachedExtraCopy()
	baseOp.opExtra.bgFixed = nil

	for page := firstPage; page <= lastPage; page++ {
		pageTop := float64(page) * contentH
		frag := intersectClipRects(clipDoc, clipRect{x: clipDoc.x, y: pageTop, w: clipDoc.w, h: contentH})

		if frag.w <= 0 || frag.h <= 0 {
			continue
		}

		origin := clipRect{x: 0, y: pageTop, w: info.PageW, h: info.PageH}
		dst = tileBackgroundRepeat(
			dst, baseOp, info.RepeatX, info.RepeatY, frag, origin,
			info.AnchorX, pageTop+info.AnchorY, info.TileW, info.TileH,
		)
	}

	return dst
}
