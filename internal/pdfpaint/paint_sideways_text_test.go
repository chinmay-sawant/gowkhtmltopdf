package pdfpaint

import (
	"strings"
	"testing"
)

// TestSidewaysLRTextMovesWithItsBox: sideways-lr runs start at the foot of
// their box and read upward. A box straddling a page foot moves whole, and a
// box starting a page keeps its runs on that page.
func TestSidewaysLRTextMovesWithItsBox(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		lead string
		page int
	}{
		"fits":       {`<div style="height:100px">lead</div>`, 0},
		"mid page":   {`<div style="height:300px">lead</div>`, 1},
		"page two":   {`<div style="height:1000px">lead</div>`, 2},
		"page start": {`<div style="page-break-after:always">lead</div>`, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+tc.lead+
				`<div style="writing-mode:sideways-lr;height:300px;border:1px solid red">`+
				strings.Repeat("alpha beta gamma delta ", 12)+`</div></body></html>`)

			runs := 0

			for _, paintOp := range res.Ops {
				if paintOp.Kind != OpText || paintOp.Text == "lead" {
					continue
				}

				runs++

				if paintOp.RotateDeg != 90 {
					t.Fatalf("%q RotateDeg = %v, want 90", paintOp.Text, paintOp.RotateDeg)
				}

				top, foot := paintOp.Y-paintOp.W, paintOp.Y
				pageTop := float64(tc.page) * footerContentH

				if top < pageTop-1 || foot > pageTop+footerContentH+1 {
					t.Errorf("%q spans %.1f..%.1f, want page %d", paintOp.Text, top, foot, tc.page+1)
				}
			}

			if runs < 2 {
				t.Fatalf("got %d runs, want columns", runs)
			}
		})
	}
}
