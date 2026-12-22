package pdfpaint

import (
	"fmt"
	"math"
	"testing"
)

// TestBackgroundImageDoesNotMoveItsBox: a gradient behind a grid or flex box
// that crossed a page edge was snapped like a picture, taking the whole box to
// the next page and leaving the current one empty.
func TestBackgroundImageDoesNotMoveItsBox(t *testing.T) {
	t.Parallel()

	for _, display := range []string{"grid", "flex;flex-direction:column", "block"} {
		src := fmt.Sprintf(`<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
			`<div style="height:300px"></div><div style="display:%s;background:linear-gradient(red,blue)">`+
			`<p>FIRST</p><div style="height:400px"></div><p>LAST</p></div></body></html>`, display)

		res := paginatedResult(t, src)
		stretchPaginatedChrome(res)
		splitCrossingRects(res, footerContentH)

		var covered float64

		for _, paintOp := range res.Ops {
			if paintOp.Kind == OpText && paintOp.Text == "FIRST" && paintOp.Y > footerContentH {
				t.Errorf("%s: the box moved to page 2", display)
			}

			if paintOp.Kind == OpImage {
				covered += paintOp.H

				if math.Floor(paintOp.Y/footerContentH) != math.Floor((paintOp.Y+paintOp.H-layoutCoordEpsilon)/footerContentH) {
					t.Errorf("%s: background at %.1f, height %.1f, is drawn over a page edge", display, paintOp.Y, paintOp.H)
				}
			}
		}

		if covered < 300 {
			t.Errorf("%s: background covers %.1f, want the whole box", display, covered)
		}
	}
}

// TestAvoidBoxWithBackgroundImageStillMoves keeps break-inside: avoid.
func TestAvoidBoxWithBackgroundImageStillMoves(t *testing.T) {
	t.Parallel()

	res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
		`<div style="height:300px"></div><div style="display:grid;break-inside:avoid;`+
		`background:linear-gradient(red,blue)"><p>FIRST</p><div style="height:300px"></div></div></body></html>`)

	for _, paintOp := range res.Ops {
		if paintOp.Kind == OpText && paintOp.Text == "FIRST" && paintOp.Y < footerContentH {
			t.Errorf("FIRST stayed at %.1f on page 1", paintOp.Y)
		}
	}
}
