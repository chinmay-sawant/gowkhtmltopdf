package pdfpaint

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// TestVerticalLinksAndUnderlinesFollowTheirText: the link rectangle of a
// vertical run used to be snapped like a horizontal box, which pushed the flow
// down page after page, and underlines stayed behind when a run broke.
func TestVerticalLinksAndUnderlinesFollowTheirText(t *testing.T) {
	t.Parallel()

	words := func(from, to int) string {
		var out strings.Builder
		for idx := from; idx < to; idx++ {
			fmt.Fprintf(&out, "w%03d ", idx)
		}

		return out.String()
	}

	for name, box := range map[string]struct{ lead, height string }{
		"taller than a page": {"300px", "1200px"},
		"moved whole":        {"600px", "800px"},
		"page top":           {"0px", "1200px"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:14px">`+
				`<div style="height:`+box.lead+`"></div>`+
				`<div style="writing-mode:vertical-rl;height:`+box.height+`;border:1px solid red">`+
				`<a href="https://example.com/a">`+words(0, 200)+`</a><u>`+words(200, 360)+`</u></div><p>AFTER</p></body></html>`)

			checkVerticalMarks(t, res)
		})
	}
}

// An overline sits a whole ascent from the baseline, farther than the
// underline, and must break with its run too.
func TestVerticalOverlinesFollowTheirText(t *testing.T) {
	t.Parallel()

	// At line-height 1 a neighbor column's overline is within reach of a run.
	for _, lineHeight := range []string{"1", "1.5"} {
		t.Run(lineHeight, func(t *testing.T) {
			t.Parallel()

			checkVerticalOverlines(t, lineHeight)
		})
	}
}

func checkVerticalOverlines(t *testing.T, lineHeight string) {
	t.Helper()

	res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font:14px DejaVu Sans">`+
		`<div style="height:300px"></div><div style="writing-mode:vertical-rl;height:1600px;line-height:`+lineHeight+`">`+
		`<span style="text-decoration:overline">`+strings.Repeat("word ", 300)+`</span></div></body></html>`)

	marks, runs := collectVerticalMarks(t, res)
	if len(runs) < 4 || len(marks[OpLine]) != len(runs) {
		t.Fatalf("%d overlines for %d runs", len(marks[OpLine]), len(runs))
	}

	for _, run := range runs {
		found := 0

		for _, line := range marks[OpLine] {
			if math.Abs(line.Y-run.Y) < 0.5 && math.Abs(line.H-run.W) < 0.5 &&
				line.X > run.X && line.X-run.X < 1.2*run.Size {
				found++
			}
		}

		if found != 1 {
			t.Errorf("run %.9q at x %.1f y %.1f length %.1f has %d overlines", run.Text, run.X, run.Y, run.W, found)
		}
	}
}

// checkVerticalMarks requires every link and underline to cover exactly one
// run, and every run of the linked or underlined words to have one.
func checkVerticalMarks(t *testing.T, res *Result) {
	t.Helper()

	marks, runs := collectVerticalMarks(t, res)

	linked := 0

	for _, run := range runs {
		// Every run is underlined, by <u> or as a link.
		want := map[OpKind]int{OpLine: 1, OpLinkURI: 0}
		if run.Text < "w200" {
			want[OpLinkURI] = 1
			linked++
		}

		for kind, count := range want {
			if found := countCovering(marks[kind], run); found != count {
				t.Errorf("run %.9q at y %.1f length %.1f has %d marks of kind %d, want %d",
					run.Text, run.Y, run.W, found, kind, count)
			}
		}
	}

	if links, lines := len(marks[OpLinkURI]), len(marks[OpLine]); links != linked || lines != len(runs) {
		t.Errorf("%d links and %d underlines for %d linked of %d runs", links, lines, linked, len(runs))
	}
}

// collectVerticalMarks sorts out the links, lines and word runs of res.
func collectVerticalMarks(t *testing.T, res *Result) (map[OpKind][]Op, []Op) {
	t.Helper()

	marks := map[OpKind][]Op{}

	var runs []Op

	for _, paintOp := range res.Ops {
		switch {
		case paintOp.Kind == OpLinkURI, paintOp.Kind == OpLine && paintOp.W == 0 && paintOp.R == 0:
			marks[paintOp.Kind] = append(marks[paintOp.Kind], paintOp)
		case paintOp.Kind == OpText && strings.HasPrefix(paintOp.Text, "w"):
			runs = append(runs, paintOp)
		}

		if paintOp.Kind == OpText && paintOp.Text == afterMarker && paintOp.Y > 3*footerContentH {
			t.Errorf("following text at y %.0f, want it within three pages", paintOp.Y)
		}
	}

	return marks, runs
}

// countCovering counts the marks lying over the whole of run.
func countCovering(marks []Op, run Op) int {
	found := 0

	for _, mark := range marks {
		if math.Abs(mark.Y-run.Y) < 0.5 && math.Abs(mark.H-run.W) < 0.5 && math.Abs(mark.X-run.X) < run.Size/2 {
			found++
		}
	}

	return found
}
