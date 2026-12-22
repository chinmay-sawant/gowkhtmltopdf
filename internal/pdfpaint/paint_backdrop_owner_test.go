package pdfpaint

import "testing"

const firstParagraph = "FIRST"

// TestBackdropFilterBelongsToItsOwnBox: a wrapper starting with a
// backdrop-filter header was filtered too, so a raster as tall as the document
// pushed all content to page 2.
func TestBackdropFilterBelongsToItsOwnBox(t *testing.T) {
	t.Parallel()

	res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px;background:#223">`+
		`<div><div style="backdrop-filter:blur(4px);background:rgba(0,0,0,0.5);height:50px">HEAD</div>`+
		`<p>FIRST</p><div style="height:900px"></div><p>LAST</p></div></body></html>`)

	rasters := 0

	for _, paintOp := range res.Ops {
		if paintOp.Kind == OpImage {
			rasters++

			// The header is 50px, 37.5pt.
			if paintOp.H > 40 {
				t.Errorf("raster is %.1f tall, want the header only", paintOp.H)
			}
		}

		if paintOp.Kind == OpText && paintOp.Text == firstParagraph && paintOp.Y > footerContentH {
			t.Errorf("FIRST was pushed to %.1f, page 2", paintOp.Y)
		}
	}

	if rasters != 1 {
		t.Errorf("%d rasters, want 1", rasters)
	}
}
