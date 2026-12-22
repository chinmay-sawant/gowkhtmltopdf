package pdfpaint

import (
	"math"
	"testing"
)

const regrowPushed = `<div style="height:300px"></div>` +
	`<div style="page-break-inside:avoid;height:300px"></div>`

// paginateBackgrounds runs the box repair the way Paint does.
func paginateBackgrounds(t *testing.T, body string) *Result {
	t.Helper()

	res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+body+`</body></html>`)

	stretchPaginatedChrome(res)
	splitCrossingRects(res, footerContentH)
	stretchPaginatedChrome(res)

	return res
}

// paintedSpan is the vertical extent of the ops of one kind and the area they cover.
func paintedSpan(res *Result, kind OpKind) (float64, float64, float64) {
	top, bottom, area := math.Inf(1), math.Inf(-1), 0.0

	for _, paintOp := range res.Ops {
		if paintOp.Kind == kind {
			top = math.Min(top, paintOp.Y)
			bottom = math.Max(bottom, paintOp.Y+paintOp.H)
			area += paintOp.W * paintOp.H
		}
	}

	return top, bottom, area
}

// TestBackgroundImageFollowsGrownBox: gradient layers of a box that pagination
// made taller are laid out again over the new height, as Chrome paints them.
func TestBackgroundImageFollowsGrownBox(t *testing.T) {
	t.Parallel()

	const red = `linear-gradient(red,blue)`

	// The page is 600px (450pt) wide and the grown box 625pt tall.
	for name, tc := range map[string]struct {
		style       string
		top, bottom float64
		area        float64
	}{
		"gradient":         {"background:" + red, 0, 625, 450 * 625},
		"side border":      {"border-left:4px solid;background:" + red, 0, 625, 450 * 625},
		"no-repeat bottom": {"background:" + red + " no-repeat bottom / 40px 40px", 595, 625, 30 * 30},
		"repeat":           {"background:" + red + " 0 0 / 100% 100px", 0, 625, 450 * 625},
		"percent size":     {"background:" + red + " no-repeat 0 0 / 100% 50%", 0, 312.5, 450 * 312.5},
	} {
		res := paginateBackgrounds(t, `<div style="`+tc.style+`">`+regrowPushed+`</div>`)
		top, bottom, area := paintedSpan(res, OpImage)

		if math.Abs(top-tc.top) > 0.5 || math.Abs(bottom-tc.bottom) > 0.5 || math.Abs(area-tc.area) > 500 {
			t.Errorf("%s: images span %.1f..%.1f area %.0f, want %.1f..%.1f area %.0f",
				name, top, bottom, area, tc.top, tc.bottom, tc.area)
		}
	}
}

// TestPushedEscapingFloatKeepsParentHeight: a float that already hangs below
// its parent does not make the parent grow when it moves to a later page.
func TestPushedEscapingFloatKeepsParentHeight(t *testing.T) {
	t.Parallel()

	for name, border := range map[string]string{"borderless": "", "bordered": "border-left:4px solid;"} {
		res := paginateBackgrounds(t, `<div style="`+border+`background:#ccc"><div style="height:900px"></div>`+
			`<div style="float:left;width:50px;height:300px;page-break-inside:avoid">f<br>g</div></div>`)

		if _, bottom, _ := paintedSpan(res, OpFillRect); math.Abs(bottom-675) > 0.5 {
			t.Errorf("%s: background ends at %.1f, want 675", name, bottom)
		}
	}
}
