package pdfpaint

import "testing"

// TestFramedBoxFillsPageAboveMovedAvoidChild: the orphan pass cut a bordered
// box's background and rail back to the last text when a
// page-break-inside:avoid child moved to the next page. Chrome fills the page.
func TestFramedBoxFillsPageAboveMovedAvoidChild(t *testing.T) {
	t.Parallel()

	res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:14px">`+
		`<div style="background:#ccc;border-left:4px solid"><div style="height:400px">top</div>`+
		`<div style="height:200px;page-break-inside:avoid">f</div></div></body></html>`)
	stretchPaginatedChrome(res)
	splitCrossingRects(res, footerContentH)
	stripOrphanRowChrome(res, footerContentH)

	for _, paintOp := range res.Ops {
		if (paintOp.Kind == OpFillRect || paintOp.Kind == OpLine && paintOp.W == 0) && paintOp.Y == 0 &&
			!nearLayout(paintOp.H, footerContentH) {
			t.Errorf("first fragment (kind %d) is %.1f tall, want %.1f", paintOp.Kind, paintOp.H, float64(footerContentH))
		}
	}
}
