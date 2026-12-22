package pdfpaint

import "github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"

// The background color that propagates to the canvas (the root's, or the
// body's when the root has none) covers the whole page content box of every
// page, not only the box it came from (CSS Backgrounds 3, 2.11). Layout marks
// that fill; here it is taken out of the flow and painted under each page. The
// op itself stays in the result so pagination still counts its height.

type canvasFill struct {
	r, g, b, alpha float64
}

func (op *Op) isCanvasFill() bool {
	return op.Kind == OpFillRect && op.opExtra != nil && op.opExtra.CanvasFill
}

// canvasFills returns the colors of the marked ops, one per color. A fill that
// pagination split into fragments counts once.
func canvasFills(ops []Op) []canvasFill {
	var fills []canvasFill

	seen := map[canvasFill]bool{}

	for i := range ops {
		if !ops[i].isCanvasFill() {
			continue
		}

		fill := canvasFill{ops[i].R, ops[i].G, ops[i].B, pdfPaintOpacity(&ops[i], true)}
		if !seen[fill] {
			seen[fill] = true

			fills = append(fills, fill)
		}
	}

	return fills
}

// dropCanvasFills removes the marked ops from one page's paint list.
func dropCanvasFills(ops []Op, idxs []int) []int {
	kept := idxs[:0]

	for _, idx := range idxs {
		if !ops[idx].isCanvasFill() {
			kept = append(kept, idx)
		}
	}

	return kept
}

func paintCanvasFills(content *pdf.Content, fills []canvasFill, opts PaintOptions, page *pdf.Page, isUA bool) {
	for _, fill := range fills {
		if isUA {
			content.BeginArtifact("Background")
		}

		content.Save()
		content.SetPaintAlpha(fill.alpha, fill.alpha)
		content.SetFillColor(fill.r, fill.g, fill.b)
		content.Rect(opts.MarginLeft, opts.MarginBottom,
			page.Width()-opts.MarginLeft-opts.MarginRight, page.Height()-opts.MarginTop-opts.MarginBottom)
		content.Fill()
		content.Restore()

		if isUA {
			content.EndArtifact()
		}
	}
}
