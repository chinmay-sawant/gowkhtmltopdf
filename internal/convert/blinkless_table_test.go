package convert

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const tableRules = "table{width:200pt;background:#00f}td{background:red;padding:0;border:0}"

const tableGrid = "<table><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table>"

func tableNear(got, want float64) bool {
	return math.Abs(got-want) < 0.011
}

// tableRun renders body on A4 with the shared table rules and returns the
// page ops plus the red cell fills in document order (row by row).
func tableRun(t *testing.T, rules, body string) (*pdf.PageOps, []pdf.FillRect) {
	t.Helper()

	ops := printBoxOps(t, tableRules+rules, body, true)

	var cells []pdf.FillRect

	for _, fill := range ops.Fills {
		if fill.Color == [3]float64{1, 0, 0} {
			cells = append(cells, fill)
		}
	}

	return ops, cells
}

func tableText(ops *pdf.PageOps, text string) (pdf.TextRun, bool) {
	for _, run := range ops.Texts {
		if run.Text == text {
			return run, true
		}
	}

	return pdf.TextRun{}, false
}

// gridGeometry is what the 2 by 2 grid tests compare: the first cell x and
// width, the second cell x, and the vertical distance between the two rows.
type gridGeometry struct{ x, width, nextX, pitch float64 }

func checkGrid(t *testing.T, name, rules, body string, want gridGeometry) {
	t.Helper()

	_, cells := tableRun(t, rules, body)
	if len(cells) != 4 {
		t.Fatalf("%s: want 4 cells, got %v", name, cells)
	}

	got := gridGeometry{cells[0].X, cells[0].W, cells[1].X, cells[0].Y - cells[2].Y}
	if !tableNear(got.x, want.x) || !tableNear(got.width, want.width) ||
		!tableNear(got.nextX, want.nextX) || !tableNear(got.pitch, want.pitch) {
		t.Errorf("%s: got %+v want %+v", name, got, want)
	}
}

func TestPrintTableBorderCollapse(t *testing.T) {
	t.Parallel()

	const border = "td{border:2pt solid #0f0}"

	// Separate model: 1.5pt spacing around and between 18.4pt tall cells.
	separate := gridGeometry{1.5, 97.75, 100.75, 19.9}
	// Collapsed model: the cells touch, the spacing is gone and half of the
	// outer border sits inside the table on each side.
	collapsed := gridGeometry{1, 99, 100, 16.4}

	for _, testCase := range []struct {
		name, rules, body string
		want              gridGeometry
	}{
		{"control", border, tableGrid, separate},
		{"collapse", border + "table{border-collapse:collapse}", tableGrid, collapsed},
		{"collapse then separate", border + "table{border-collapse:collapse;border-collapse:separate}", tableGrid, separate},
		{"malformed keeps collapse", border + "table{border-collapse:collapse;border-collapse:bogus}", tableGrid, collapsed},
		{"malformed keeps separate", border + "table{border-collapse:bogus}", tableGrid, separate},
		{"inherited from a wrapper", border + "div{border-collapse:collapse}", "<div>" + tableGrid + "</div>", collapsed},
	} {
		checkGrid(t, testCase.name, testCase.rules, testCase.body, testCase.want)
	}
}

func TestPrintTableBorderSpacing(t *testing.T) {
	t.Parallel()

	// With no borders each row is 14.4pt tall, so pitch is 14.4 plus the gap.
	for _, testCase := range []struct {
		name, rules string
		want        gridGeometry
	}{
		{"control", "", gridGeometry{1.5, 97.75, 100.75, 15.9}},
		{"6pt", "table{border-spacing:6pt}", gridGeometry{6, 91, 103, 20.4}},
		{"two values", "table{border-spacing:6pt 2pt}", gridGeometry{6, 91, 103, 16.4}},
		{"zero", "table{border-spacing:0}", gridGeometry{0, 100, 100, 14.4}},
		{"px unit", "table{border-spacing:8px}", gridGeometry{6, 91, 103, 20.4}},
		{"malformed keeps value", "table{border-spacing:6pt;border-spacing:bogus}", gridGeometry{6, 91, 103, 20.4}},
		{"negative keeps value", "table{border-spacing:6pt;border-spacing:-3pt}", gridGeometry{6, 91, 103, 20.4}},
		{"percent keeps value", "table{border-spacing:6pt;border-spacing:5%}", gridGeometry{6, 91, 103, 20.4}},
		{"three values keep value", "table{border-spacing:6pt;border-spacing:1pt 2pt 3pt}", gridGeometry{6, 91, 103, 20.4}},
		{"malformed keeps default", "table{border-spacing:bogus}", gridGeometry{1.5, 97.75, 100.75, 15.9}},
		{"ignored when collapsed", "table{border-collapse:collapse;border-spacing:10pt}", gridGeometry{0, 100, 100, 14.4}},
	} {
		checkGrid(t, testCase.name, testCase.rules, tableGrid, testCase.want)
	}
}

func TestPrintTableBorderSpacingKeepsRowGap(t *testing.T) {
	t.Parallel()

	// A bordered separate table once lost its row gap in pagination cleanup.
	for _, testCase := range []struct {
		name, rules string
		want        gridGeometry
	}{
		{"default spacing", "td{border:2pt solid #0f0}", gridGeometry{1.5, 97.75, 100.75, 19.9}},
		{"6pt spacing", "td{border:2pt solid #0f0}table{border-spacing:6pt}", gridGeometry{6, 91, 103, 24.4}},
		{"left border only", "td{border-left:2pt solid #0f0}", gridGeometry{1.5, 97.75, 100.75, 15.9}},
	} {
		checkGrid(t, testCase.name, testCase.rules, tableGrid, testCase.want)
	}
}

func TestPrintTableCaptionSide(t *testing.T) {
	t.Parallel()

	const body = "<table><caption>CAP</caption><tr><td>a</td></tr></table>"

	for _, testCase := range []struct {
		name, rules          string
		capY, cellY, tableBG float64
	}{
		// Above: the caption baseline sits over the cell and the table box
		// starts one caption height (14.4pt) below the page top.
		{"control", "", 830.53, 814.63, 810.09},
		{"top", "table{caption-side:top}", 830.53, 814.63, 810.09},
		{"bottom on table", "table{caption-side:bottom}", 813.13, 829.03, 824.49},
		{"bottom on caption", "caption{caption-side:bottom}", 813.13, 829.03, 824.49},
		{"block-end", "table{caption-side:block-end}", 813.13, 829.03, 824.49},
		{"bottom then top", "table{caption-side:bottom;caption-side:top}", 830.53, 814.63, 810.09},
		{"malformed keeps bottom", "table{caption-side:bottom;caption-side:bogus}", 813.13, 829.03, 824.49},
		{"malformed keeps top", "table{caption-side:bogus}", 830.53, 814.63, 810.09},
	} {
		ops, _ := tableRun(t, testCase.rules, body)

		caption, capOK := tableText(ops, "CAP")
		cell, cellOK := tableText(ops, "a")

		var tableBG float64

		for _, fill := range ops.Fills {
			if fill.Color == [3]float64{0, 0, 1} {
				tableBG = fill.Y
			}
		}

		if !capOK || !cellOK || !tableNear(caption.Y, testCase.capY) ||
			!tableNear(cell.Y, testCase.cellY) || !tableNear(tableBG, testCase.tableBG) {
			t.Errorf("%s: caption %v cell %v tableBG %.2f want %.2f %.2f %.2f",
				testCase.name, caption, cell, tableBG, testCase.capY, testCase.cellY, testCase.tableBG)
		}
	}
}

func TestPrintTableEmptyCells(t *testing.T) {
	t.Parallel()

	const (
		empty  = "<table><tr><td>a</td><td></td></tr></table>"
		blank  = "<table><tr><td>a</td><td>  </td></tr></table>"
		nbsp   = "<table><tr><td>a</td><td>&nbsp;</td></tr></table>"
		border = "td{border:2pt solid #0f0}"
	)

	for _, testCase := range []struct {
		name, rules, body string
		cells, strokes    int
	}{
		{"control shows the empty cell", "", empty, 2, 0},
		{"hide", "table{empty-cells:hide}", empty, 1, 0},
		{"show", "table{empty-cells:show}", empty, 2, 0},
		{"hide with borders", border + "table{empty-cells:hide}", empty, 1, 4},
		{"show with borders", border, empty, 2, 8},
		{"whitespace only counts as empty", "table{empty-cells:hide}", blank, 1, 0},
		{"no-break space is content", "table{empty-cells:hide}", nbsp, 2, 0},
		{"cell overrides the table", "table{empty-cells:hide}td{empty-cells:show}", empty, 2, 0},
		{"hide then show", "table{empty-cells:hide;empty-cells:show}", empty, 2, 0},
		{"malformed keeps hide", "table{empty-cells:hide;empty-cells:bogus}", empty, 1, 0},
		{"malformed keeps show", "table{empty-cells:bogus}", empty, 2, 0},
	} {
		ops, cells := tableRun(t, testCase.rules, testCase.body)

		if len(cells) != testCase.cells || len(ops.Strokes) != testCase.strokes {
			t.Errorf("%s: cells %d strokes %d, want %d and %d",
				testCase.name, len(cells), len(ops.Strokes), testCase.cells, testCase.strokes)

			continue
		}

		if !tableNear(cells[0].X, 1.5) {
			t.Errorf("%s: first cell x %.2f", testCase.name, cells[0].X)
		}
	}
}

func TestPrintTableLayout(t *testing.T) {
	t.Parallel()

	const body = `<table><tr><td>a</td><td>longer text here</td></tr>` +
		`<tr><td class="w">aaaa ` + `aaaa ` + `aaaa ` + `aaaa ` + `aaaa</td><td>x</td></tr></table>`

	type columns struct{ x0, w0, x1, w1 float64 }

	autoColumns := columns{1.5, 122.317, 125.317, 73.183}
	fixedColumns := columns{1.5, 97.75, 100.75, 97.75}

	for _, testCase := range []struct {
		name, rules string
		want        columns
	}{
		// Auto sizes columns from the widest text in each one.
		{"control auto", "", autoColumns},
		// Fixed ignores the text and splits the table width evenly.
		{"fixed", "table{table-layout:fixed}", fixedColumns},
		{"auto then fixed", "table{table-layout:auto;table-layout:fixed}", fixedColumns},
		{"fixed then auto", "table{table-layout:fixed;table-layout:auto}", autoColumns},
		{"malformed keeps fixed", "table{table-layout:fixed;table-layout:bogus}", fixedColumns},
		{"malformed keeps auto", "table{table-layout:bogus}", autoColumns},
		// Fixed reads only the first row for width hints.
		{"fixed ignores later row hints", "table{table-layout:fixed}td.w{width:50pt}", fixedColumns},
		{"auto honors later row hints", "td.w{width:50pt}", columns{1.5, 50, 53, 145.5}},
		// Fixed needs a definite table width; width:auto falls back to auto.
		{"fixed with auto width", "table{table-layout:fixed;width:auto}", columns{1.5, 146.812, 149.812, 83.385}},
	} {
		_, cells := tableRun(t, testCase.rules, body)
		if len(cells) < 2 {
			t.Fatalf("%s: cells %v", testCase.name, cells)
		}

		got := columns{cells[0].X, cells[0].W, cells[1].X, cells[1].W}

		if !tableNear(got.x0, testCase.want.x0) || !tableNear(got.w0, testCase.want.w0) ||
			!tableNear(got.x1, testCase.want.x1) || !tableNear(got.w1, testCase.want.w1) {
			t.Errorf("%s: got %+v want %+v", testCase.name, got, testCase.want)
		}
	}
}
