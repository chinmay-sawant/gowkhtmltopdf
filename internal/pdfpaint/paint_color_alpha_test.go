package pdfpaint

import "testing"

// A color's own alpha must reach the PDF once, and element opacity multiplies
// with it once.
func TestColorAlphaAppliedOnce(t *testing.T) {
	t.Parallel()

	res := paginatedResult(t, `<html><body style="margin:0">`+
		`<div style="height:20px;background:rgba(255,0,0,.5)"></div>`+
		`<div style="height:20px;background:rgba(0,255,0,.5);opacity:.5"></div>`+
		`<div style="height:20px;background:#00f;opacity:.5"></div></body></html>`)
	want := map[[3]float64]float64{{1, 0, 0}: .5, {0, 1, 0}: .25, {0, 0, 1}: .5}
	seen := 0

	for _, op := range res.Ops {
		opacity, ok := want[[3]float64{op.R, op.G, op.B}]
		if !ok {
			continue
		}

		seen++

		if got := op.Opacity(); got != opacity {
			t.Errorf("color (%v, %v, %v) opacity = %v, want %v", op.R, op.G, op.B, got, opacity)
		}
	}

	if seen != len(want) {
		t.Errorf("background ops = %d, want %d", seen, len(want))
	}
}
