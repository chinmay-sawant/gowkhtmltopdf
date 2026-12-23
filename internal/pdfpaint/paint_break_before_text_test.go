package pdfpaint

import (
	"fmt"
	"testing"
)

// A line that opens a padded box and does not fit the page takes the box's
// padding with it, but not past a sibling block above it, as Chrome does.
func TestPushedTextKeepsContainerPadding(t *testing.T) {
	t.Parallel()

	const lineH = 20.0

	cases := []struct {
		name          string
		spacer        float64
		inner, styles string
		want          float64 // line box top past the page edge
	}{
		{"padded box", 70, "", "", 60},
		{"first line fits, orphans allow the split", 90, "", "", -30},
		{"two line orphans", 90, "", "orphans:2;widows:2", 60},
		{"after a sibling", 140, `<div style="height:70pt;background:red"></div>`, "", 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := imageResult(t, fmt.Sprintf(`<!DOCTYPE html><html><body style="margin:0;font:12pt/%.0fpt sans-serif">`+
				`<div style="height:%.2fpt"></div><section style="padding-top:60pt;background:#eee">%s`+
				`<p style="margin:0;orphans:1;widows:1;%s">first<br>second<br>third<br>fourth</p></section></body></html>`,
				lineH, float64(footerContentH)-tc.spacer, tc.inner, tc.styles))

			for _, paintOp := range res.Ops {
				if paintOp.Kind != OpText || paintOp.Text != "first" {
					continue
				}

				// The baseline sits inside the line box that starts at want.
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
