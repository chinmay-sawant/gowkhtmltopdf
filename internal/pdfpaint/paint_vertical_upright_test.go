package pdfpaint

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestVerticalUprightMarksFollowSplit: the underline, highlight and link of
// upright CJK text break with their run across pages.
func TestVerticalUprightMarksFollowSplit(t *testing.T) {
	t.Parallel()

	text := strings.Repeat("漢字仮名交文", 30)
	res := paginatedResult(t, `<!DOCTYPE html><html><head><meta charset="utf-8"></head>`+
		`<body style="margin:0;font-size:12px"><div style="writing-mode:vertical-rl;height:1800px">`+
		`<a href="http://example.test"><u><mark>`+text+`</mark></u></a></div></body></html>`)

	painted, runs := uprightRunsOnPages(t, res)

	if painted != utf8.RuneCountInString(text) || len(runs) < 2 {
		t.Fatalf("painted %d characters in %d runs, want all over two pages or more", painted, len(runs))
	}

	assertMarksFollow(t, res, runs)
}

// assertMarksFollow fails unless each run has its line, highlight and link.
func assertMarksFollow(t *testing.T, res *Result, runs map[float64]float64) {
	t.Helper()

	kinds := map[OpKind]int{}

	for _, paintOp := range res.Ops {
		if paintOp.Kind != OpLine && paintOp.Kind != OpFillRect && paintOp.Kind != OpLinkURI {
			continue
		}

		if length, ok := runs[math.Round(paintOp.Y)]; ok && math.Abs(paintOp.H-length) < 0.1 {
			kinds[paintOp.Kind]++
		}
	}

	for _, kind := range []OpKind{OpLine, OpFillRect, OpLinkURI} {
		if kinds[kind] < len(runs) {
			t.Errorf("kind %v follows %d of %d runs", kind, kinds[kind], len(runs))
		}
	}
}

// uprightRunsOnPages counts the characters painted and maps each run's top to
// its length, failing on a run that is turned or crosses a page.
func uprightRunsOnPages(t *testing.T, res *Result) (int, map[float64]float64) {
	t.Helper()

	painted, runs := 0, map[float64]float64{}

	for _, paintOp := range res.Ops {
		if paintOp.Kind != OpText {
			continue
		}

		if !paintOp.uprightText() {
			t.Fatalf("run %q is not upright", paintOp.Text)
		}

		assertRunOnPage(t, paintOp)

		painted += utf8.RuneCountInString(paintOp.Text)
		runs[math.Round(paintOp.Y)] = paintOp.W
	}

	return painted, runs
}
