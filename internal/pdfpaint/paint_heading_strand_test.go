package pdfpaint

import (
	"fmt"
	"strings"
	"testing"
)

// A heading ending just above the page foot moves over when its subtitle
// starts on the next page by plain flow, not only when both share a page.
func TestHeadingMovesWithSubtitlePastPageFoot(t *testing.T) {
	t.Parallel()

	res := paginatedResult(t, fmt.Sprintf(`<!DOCTYPE html><html><body style="margin:0;font-size:12pt">`+
		`<div style="height:%.2fpt"></div><h2 style="margin:0;height:40pt">Head</h2>`+
		`<p style="margin:10pt 0 0">Subtitle</p></body></html>`, float64(footerContentH)-41))

	for _, paintOp := range res.Ops {
		if strings.Contains(paintOp.Text, "Head") && paintOp.Y < float64(footerContentH) {
			t.Fatalf("heading stranded at y=%.2f, page height %.2f", paintOp.Y, float64(footerContentH))
		}
	}
}
