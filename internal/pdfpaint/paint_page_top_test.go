package pdfpaint

import (
	"fmt"
	"testing"
)

// TestLineJustUnderPageEdgeIsNotDrawnAboveIt walks a line across a page edge.
// A baseline a little below the edge used to leave the glyphs in the margin of
// the page, because only a line's bottom was checked.
func TestLineJustUnderPageEdgeIsNotDrawnAboveIt(t *testing.T) {
	t.Parallel()

	for px := 500; px < 560; px++ {
		res := paginatedResult(t, fmt.Sprintf(`<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
			`<div style="height:%dpx"></div><p style="margin:0">X</p><p style="margin:0">Y</p></body></html>`, px))

		for _, paintOp := range res.Ops {
			if paintOp.Kind != OpText {
				continue
			}

			page := int((paintOp.Y + layoutEpsilon) / footerContentH)
			off := paintOp.Y - float64(page)*footerContentH

			if page > 0 && off < paintOp.Size*snapAscenderRatio {
				t.Errorf("height %dpx: %q baseline is %.1f below the top of page %d", px, paintOp.Text, off, page+1)
			}
		}
	}
}

// TestTextAfterTableIsNotDrawnAbovePage is the same after a repeating table.
func TestTextAfterTableIsNotDrawnAbovePage(t *testing.T) {
	t.Parallel()

	for rows := 40; rows < 200; rows++ {
		got, _ := paginatedText(t, footerDoc(true, rows, plainRow))
		after := got["AFTERTABLE"][0]

		// 6.75 is the ascent share of the 9pt font.
		if off := after.y - float64(after.page)*footerContentH; after.page > 0 && off < 6.75 {
			t.Errorf("rows=%d: text after the table is %.1f below the page top", rows, off)
		}
	}
}
