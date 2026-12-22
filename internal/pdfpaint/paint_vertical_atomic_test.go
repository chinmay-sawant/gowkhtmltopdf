package pdfpaint

import (
	"strings"
	"testing"
)

// TestVerticalBoxWithInlineBlockMovesWhole: a vertical box near the page foot
// used to lose only its inline-block to the next page, leaving the text before
// it behind.
func TestVerticalBoxWithInlineBlockMovesWhole(t *testing.T) {
	t.Parallel()

	res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
		`<div style="height:300px">intro</div><div style="writing-mode:vertical-rl;height:300px">short `+
		`<span style="display:inline-block;background:#ccc">a box that sits low in the column and ends`+
		`</span></div></body></html>`)

	for _, paintOp := range res.Ops {
		if paintOp.Kind == OpText && strings.TrimSpace(paintOp.Text) != "intro" && paintOp.Y < footerContentH {
			t.Errorf("%q left at %.1f on page 1, its box belongs on page 2", paintOp.Text, paintOp.Y)
		}
	}
}
