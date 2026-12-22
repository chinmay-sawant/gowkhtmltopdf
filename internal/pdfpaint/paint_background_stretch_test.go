package pdfpaint

import (
	"math"
	"strings"
	"testing"
)

// TestBorderlessBackgroundCoversPushedContent: a box with a background but no
// side border kept its unpaginated height, so content pushed to the next page
// hung below the background (fixture-59 pages 7 and 8).
func TestBorderlessBackgroundCoversPushedContent(t *testing.T) {
	t.Parallel()

	const pushed = `<div style="height:300px"></div>` +
		`<div style="page-break-inside:avoid;height:300px"></div>`

	for name, tc := range map[string]struct {
		body string
		want float64 // bottom of the background, pt
	}{
		"direct child":  {`<div style="background:#ccc">` + pushed + `</div>`, 625},
		"nested":        {`<div style="background:#ccc"><div>` + pushed + `</div></div>`, 625},
		"with padding":  {`<div style="background:#ccc;padding-bottom:20px">` + pushed + `</div>`, 640},
		"fixed height":  {`<div style="background:#ccc;height:100px"><div style="height:200px"></div></div>`, 75},
		"float escapes": {`<div style="background:#ccc"><div style="float:left;width:50px;height:200px"></div>a</div>`, -1},
	} {
		res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+tc.body+`</body></html>`)

		var natural float64

		for _, paintOp := range res.Ops {
			if paintOp.Kind == OpFillRect {
				natural = math.Max(natural, paintOp.Y+paintOp.H)
			}
		}

		if tc.want < 0 {
			tc.want = natural
		}

		stretchPaginatedChrome(res)
		splitCrossingRects(res, footerContentH)
		stretchPaginatedChrome(res)

		var got float64

		for _, paintOp := range res.Ops {
			if paintOp.Kind == OpFillRect {
				got = math.Max(got, paintOp.Y+paintOp.H)
			}
		}

		if math.Abs(got-tc.want) > 0.5 {
			t.Errorf("%s: background ends at %.1f, want %.1f", name, got, tc.want)
		}
	}
}

// TestTableBackgroundCoversPushedRows: a table kept its unpaginated height, so
// rows pushed down by the page breaks and repeated headers hung below its
// background.
func TestTableBackgroundCoversPushedRows(t *testing.T) {
	t.Parallel()

	res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
		`<table style="background:#ccc"><thead><tr><th>h</th></tr></thead><tbody>`+
		strings.Repeat(`<tr><td>row</td></tr>`, 120)+`</tbody></table></body></html>`)

	stretchPaginatedChrome(res)

	var fill, text float64

	for _, paintOp := range res.Ops {
		if paintOp.Kind == OpFillRect {
			fill = math.Max(fill, paintOp.Y+paintOp.H)
		}

		if paintOp.Kind == OpText {
			text = math.Max(text, paintOp.Y)
		}
	}

	if fill < text {
		t.Fatalf("table background ends at %.1f, above the last row at %.1f", fill, text)
	}
}
