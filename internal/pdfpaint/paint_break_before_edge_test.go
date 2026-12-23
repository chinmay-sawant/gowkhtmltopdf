package pdfpaint

import (
	"fmt"
	"testing"
)

// A top border or padding that does not fit the page moves with its box, even
// though the first line would already land on the next page, as Chrome does.
func TestStraddlingTopEdgeMovesWithBox(t *testing.T) {
	t.Parallel()

	const lineH = 20.0

	cases := []struct {
		name         string
		room         float64 // space left on the page where the box starts
		style, inner string
		want         float64 // first line box top past the page edge
	}{
		{"padding crosses", 30, "padding-top:80pt", "", 80},
		{"padding fills the page", 80, "padding-top:80pt", "", 80},
		{"border crosses", 30, "border-top:60pt solid red", "", 60},
		{"nested padding", 30, "padding-top:40pt", `<div style="padding-top:40pt">`, 80},
		{"only inner padding crosses", 60, "padding-top:40pt", `<div style="padding-top:40pt">`, 80},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := imageResult(t, fmt.Sprintf(`<!DOCTYPE html><html><body style="margin:0;font:12pt/%.0fpt sans-serif">`+
				`<div style="height:%.2fpt"></div><section style="%s;background:#eee">%s`+
				`<p style="margin:0">first<br>second<br>third<br>fourth</p></section></body></html>`,
				lineH, float64(footerContentH)-tc.room, tc.style, tc.inner))

			for _, paintOp := range res.Ops {
				if paintOp.Kind != OpText || paintOp.Text != "first" {
					continue
				}

				top := float64(footerContentH) + tc.want
				if paintOp.Y < top-0.5 || paintOp.Y > top+lineH {
					t.Fatalf("baseline at y=%.2f, want within a line below %.2f", paintOp.Y, top)
				}

				return
			}

			t.Fatal("no first line")
		})
	}
}
