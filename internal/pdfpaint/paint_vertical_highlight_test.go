package pdfpaint

import (
	"fmt"
	"strings"
	"testing"
)

// TestVerticalHighlightsFollowTheirText: the fill behind a highlighted vertical
// run has to break where the run does, and be painted before each piece.
func TestVerticalHighlightsFollowTheirText(t *testing.T) {
	t.Parallel()

	var words strings.Builder
	for idx := range 360 {
		fmt.Fprintf(&words, "w%03d ", idx)
	}

	for name, box := range map[string]struct{ lead, height string }{
		"taller than a page": {"300px", "1200px"},
		"moved whole":        {"600px", "800px"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:14px">`+
				`<div style="height:`+box.lead+`"></div><div style="writing-mode:vertical-rl;height:`+box.height+
				`"><span style="background:#ff0">`+words.String()+`</span></div></body></html>`)
			splitCrossingRects(res, footerContentH)

			checkVerticalHighlights(t, res.Ops)
		})
	}
}

// checkVerticalHighlights requires one highlight painted before each run.
func checkVerticalHighlights(t *testing.T, ops []Op) {
	t.Helper()

	var fills []Op

	runs := 0

	for _, paintOp := range ops {
		if paintOp.Kind == OpFillRect && paintOp.H > 0 {
			fills = append(fills, paintOp)
		}

		if paintOp.Kind != OpText {
			continue
		}

		runs++

		if found := countUnder(fills, paintOp); found != 1 {
			t.Errorf("run %.9q at y %.1f length %.1f has %d highlights under it",
				paintOp.Text, paintOp.Y, paintOp.W, found)
		}
	}

	if len(fills) != runs {
		t.Errorf("%d highlights for %d runs", len(fills), runs)
	}
}

func countUnder(fills []Op, run Op) int {
	found := 0

	for _, fill := range fills {
		if nearLayout(fill.Y, run.Y) && nearLayout(fill.H, run.W) && fill.X < run.X && fill.X+fill.W > run.X {
			found++
		}
	}

	return found
}
