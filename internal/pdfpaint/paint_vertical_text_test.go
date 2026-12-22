package pdfpaint

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// TestVerticalTextMovesWithItsBox starts a vertical box three quarters down a
// page. Its runs read downward, so they used to run off the page foot.
func TestVerticalTextMovesWithItsBox(t *testing.T) {
	t.Parallel()

	for name, css := range map[string]string{
		"vertical-rl": "writing-mode:vertical-rl;height:300px;border:1px solid red",
		"vertical-lr": "writing-mode:vertical-lr;height:300px",
		"auto height": "writing-mode:vertical-rl",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, _ := paginatedText(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
				`<div style="height:300px">lead</div><div style="`+css+`">`+
				strings.Repeat("alpha beta gamma delta ", 12)+`</div></body></html>`)

			for text, hits := range got {
				if text != "lead" && (hits[0].page != 1 || hits[0].y > footerContentH+2) {
					t.Errorf("%q starts on page %d at %.1f, want the top of page 2", text, hits[0].page+1, hits[0].y)
				}
			}
		})
	}
}

// TestVerticalTextTallerThanPageSplits: a vertical box that cannot fit one page
// used to be cut at the page foot. Its runs now continue on the next page.
func TestVerticalTextTallerThanPageSplits(t *testing.T) {
	t.Parallel()

	const words = 120

	var text strings.Builder
	for idx := range words {
		fmt.Fprintf(&text, "w%03d ", idx)
	}

	for name, lead := range map[string]string{"mid page": "300px", "page top": "0px"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
				`<div style="height:`+lead+`"></div>`+
				`<div style="writing-mode:vertical-rl;height:1200px">`+text.String()+`</div><p>AFTER</p></body></html>`)

			var painted []string

			lowest, after := 0.0, 0.0

			for _, paintOp := range res.Ops {
				if paintOp.Kind != OpText {
					continue
				}

				if paintOp.Text == afterMarker {
					after = paintOp.Y

					continue
				}

				lowest = max(lowest, paintOp.Y+paintOp.W)
				page := int((paintOp.Y + layoutEpsilon) / footerContentH)

				end := float64(page+1) * footerContentH
				if paintOp.Y+paintOp.W > end+1 {
					t.Errorf("run at y %.1f, length %.1f, crosses the page end %.0f", paintOp.Y, paintOp.W, end)
				}

				painted = append(painted, strings.Fields(paintOp.Text)...)
			}

			if after <= lowest {
				t.Errorf("text after the box at %.1f overlaps the box text ending at %.1f", after, lowest)
			}

			slices.Sort(painted)

			if len(painted) != words || len(slices.Compact(painted)) != words {
				t.Errorf("painted %d words, want %d distinct", len(painted), words)
			}
		})
	}
}

// TestVerticalCJKTextTallerThanPageSplits: CJK text has no spaces to break at.
func TestVerticalCJKTextTallerThanPageSplits(t *testing.T) {
	t.Parallel()

	text := strings.Repeat("漢字仮名交じり文。", 20)
	res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
		`<div style="writing-mode:vertical-rl;height:1200px">`+text+`</div></body></html>`)

	painted := 0

	for _, paintOp := range res.Ops {
		if paintOp.Kind != OpText {
			continue
		}

		assertRunOnPage(t, paintOp)

		painted += utf8.RuneCountInString(paintOp.Text)

		if strings.HasPrefix(paintOp.Text, "。") {
			t.Errorf("a column starts with a full stop at y %.1f", paintOp.Y)
		}
	}

	if want := utf8.RuneCountInString(text); painted != want {
		t.Errorf("painted %d characters, want %d", painted, want)
	}
}

// TestVerticalTextInTallTableRowSplits: a table row taller than a page stays
// where it is, so its vertical text has to split like any other.
func TestVerticalTextInTallTableRowSplits(t *testing.T) {
	t.Parallel()

	res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
		`<table style="border-collapse:collapse"><tr><td style="border:1px solid black">`+
		`<div style="writing-mode:vertical-rl;height:900px">`+strings.Repeat("alpha beta gamma delta ", 12)+
		`</div></td><td style="border:1px solid black">side</td></tr><tr><td>next</td></tr></table>`+
		`<p>AFTER</p></body></html>`)

	words, lowest, rule := 0, 0.0, 0.0
	after := map[string]float64{}

	for _, paintOp := range res.Ops {
		paintOp.forEachLine(func(line Op) {
			if line.Kind == OpLine {
				rule = max(rule, line.Y+line.H)
			}
		})

		switch {
		case paintOp.Kind != OpText:
		case paintOp.RotateDeg == verticalRunDeg:
			assertRunOnPage(t, paintOp)

			words += len(strings.Fields(paintOp.Text))
			lowest = max(lowest, paintOp.Y+paintOp.W)
		default:
			after[paintOp.Text] = paintOp.Y
		}
	}

	if words != 48 || after["next"] <= lowest || after[afterMarker] <= after["next"] || rule < lowest {
		t.Errorf("words %d, text ends %.1f, border %.1f, next %.1f, after %.1f",
			words, lowest, rule, after["next"], after[afterMarker])
	}
}

func assertRunOnPage(t *testing.T, paintOp Op) {
	t.Helper()

	page := int((paintOp.Y + layoutEpsilon) / footerContentH)
	if end := float64(page+1) * footerContentH; paintOp.Y+paintOp.W > end+1 {
		t.Errorf("run at y %.1f, length %.1f, crosses the page end %.0f", paintOp.Y, paintOp.W, end)
	}
}

// TestVerticalCellTallerThanPageSplits puts the writing mode on the cell itself.
func TestVerticalCellTallerThanPageSplits(t *testing.T) {
	t.Parallel()

	var text strings.Builder
	for idx := range 400 {
		fmt.Fprintf(&text, "w%03d ", idx)
	}

	res := paginatedResult(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px"><table>`+
		`<thead><tr><th>HEAD</th></tr></thead><tbody><tr><td style="writing-mode:vertical-rl;height:2400px">`+
		text.String()+`</td></tr><tr><td>next</td></tr></tbody></table></body></html>`)

	words, lowest, next := 0, 0.0, 0.0

	for _, paintOp := range res.Ops {
		switch {
		case paintOp.Kind != OpText:
		case paintOp.RotateDeg == verticalRunDeg:
			assertRunOnPage(t, paintOp)

			words += len(strings.Fields(paintOp.Text))
			lowest = max(lowest, paintOp.Y+paintOp.W)
		case paintOp.Text == "next":
			next = paintOp.Y
		}
	}

	if words != 400 || next <= lowest {
		t.Errorf("painted %d words, text ends %.1f, next row at %.1f", words, lowest, next)
	}
}

// afterMarker is the text of the paragraph that follows a vertical box.
const afterMarker = "AFTER"

// TestVerticalLongWordSplitsBetweenCharacters: a word longer than a page has
// no break point, so it used to be cut at the page foot. It now breaks between
// grapheme clusters, never leaving a mark without its letter.
func TestVerticalLongWordSplitsBetweenCharacters(t *testing.T) {
	t.Parallel()

	for name, text := range map[string]string{
		"latin":             strings.Repeat("abcdefghij", 40),
		"after other words": "one two " + strings.Repeat("abcdefghij", 40) + " three",
		"combining kana":    strings.Repeat("か\u3099", 150),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// The lead heights move the page edge across different characters.
			for lead := 100; lead < 112; lead++ {
				checkLongWordColumns(t, text, lead)
			}
		})
	}
}

func checkLongWordColumns(t *testing.T, text string, lead int) {
	t.Helper()

	res := paginatedResult(t, fmt.Sprintf(`<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
		`<div style="height:%dpx"></div><div style="writing-mode:vertical-rl;height:1200px">%s</div>`+
		`<p>AFTER</p></body></html>`,
		lead, text))

	var painted strings.Builder

	lowest, after := 0.0, 0.0

	for _, paintOp := range res.Ops {
		if paintOp.Kind != OpText {
			continue
		}

		if paintOp.Text == afterMarker {
			after = paintOp.Y

			continue
		}

		lowest = max(lowest, paintOp.Y+paintOp.W)

		assertRunOnPage(t, paintOp)
		painted.WriteString(strings.ReplaceAll(paintOp.Text, " ", ""))

		if first, _ := utf8.DecodeRuneInString(paintOp.Text); unicode.Is(unicode.Mn, first) {
			t.Errorf("a column starts with the combining mark %U", first)
		}
	}

	if after <= lowest {
		t.Errorf("lead %d: text after the box at %.1f overlaps the word ending %.1f", lead, after, lowest)
	}

	if want := strings.ReplaceAll(text, " ", ""); painted.Len() != len(want) {
		t.Errorf("painted %d bytes, want %d", painted.Len(), len(want))
	}
}

// TestVerticalColumnOfSeveralRuns: bold words, fallback fonts and combining
// accents cut a column into several runs. They must stay in order across a page
// break, and an accent must stay on its letter.
func TestVerticalColumnOfSeveralRuns(t *testing.T) {
	t.Parallel()

	for name, text := range map[string]string{
		"bold":         strings.Repeat("plain <b>bold words here</b> ", 80),
		"mixed fonts":  strings.Repeat("word 漢字 ", 150),
		"long accents": strings.Repeat("e\u0301", 400),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for lead := 100; lead < 112; lead++ {
				checkColumnRuns(t, text, lead)
			}
		})
	}
}

func checkColumnRuns(t *testing.T, text string, lead int) {
	t.Helper()

	res := paginatedResult(t, fmt.Sprintf(`<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
		`<div style="height:%dpx"></div><div style="writing-mode:vertical-rl;height:1200px">%s</div>`+
		`<p>AFTER</p></body></html>`, lead, text))

	var (
		columns [][]Op
		after   float64
	)

	for _, paintOp := range res.Ops {
		switch {
		case paintOp.Kind != OpText || paintOp.Text == "":
			continue
		case paintOp.Text == afterMarker:
			after = paintOp.Y
		default:
			assertRunOnPage(t, paintOp)

			columns = addToColumn(columns, paintOp)
		}
	}

	for _, runs := range columns {
		if lowest := checkColumnOrder(t, runs, lead); after <= lowest {
			t.Errorf("lead %d: text after the box at %.1f overlaps text ending %.1f", lead, after, lowest)
		}
	}
}

// addToColumn groups runs by x: fonts differ by a little within a column.
func addToColumn(columns [][]Op, run Op) [][]Op {
	for i := range columns {
		if math.Abs(columns[i][0].X-run.X) < run.Size/2 {
			columns[i] = append(columns[i], run)

			return columns
		}
	}

	return append(columns, []Op{run})
}

// checkColumnOrder reads one column downward and returns where it ends. An
// accent has no length, so it sits exactly where its letter ends.
func checkColumnOrder(t *testing.T, runs []Op, lead int) float64 {
	t.Helper()

	slices.SortFunc(runs, func(left, right Op) int {
		return cmp.Or(cmp.Compare(left.Y, right.Y), cmp.Compare(left.W, right.W))
	})

	end := 0.0

	for _, run := range runs {
		if run.W == 0 && math.Abs(run.Y-end) > layoutCoordEpsilon {
			t.Fatalf("lead %d: accent at %.1f, its letter ends at %.1f", lead, run.Y, end)
		}

		if run.W > 0 && run.Y < end-1 {
			t.Fatalf("lead %d: %q at %.1f overlaps the run ending %.1f", lead, run.Text, run.Y, end)
		}

		end = max(end, run.Y+run.W)
	}

	return end
}
