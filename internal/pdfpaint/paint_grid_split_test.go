package pdfpaint

import (
	"strings"
	"testing"
)

// TestCollapsedBordersContinueAcrossPages: a row taller than a page lost its
// collapsed borders after the first page, because a grid run was not split.
func TestCollapsedBordersContinueAcrossPages(t *testing.T) {
	t.Parallel()

	res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
		`<table style="border-collapse:collapse"><tr><td style="border:1px solid black">`+
		strings.Repeat("line<br>", 90)+`</td></tr></table></body></html>`)
	splitCrossingRects(res, footerContentH)

	ruled := map[int]bool{}

	for _, paintOp := range res.Ops {
		paintOp.forEachLine(func(line Op) {
			if line.Kind == OpLine && line.H > 0 {
				ruled[int((line.Y+layoutEpsilon)/footerContentH)] = true
			}
		})
	}

	if !ruled[0] || !ruled[1] || !ruled[2] {
		t.Errorf("side borders on pages %v, want 1 to 3", ruled)
	}
}
