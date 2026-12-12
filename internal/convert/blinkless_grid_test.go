package convert

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// gridNear compares PDF coordinates. The writer rounds numbers when it
// serializes them, so exact float equality would be brittle; 0.011pt is
// just above the rounding step and far below any track difference here.
func gridNear(got, want float64) bool {
	return math.Abs(got-want) < 0.011
}

func gridFillByColor(t *testing.T, ops *pdf.PageOps, color [3]float64) pdf.FillRect {
	t.Helper()

	var found []pdf.FillRect

	for _, fill := range ops.Fills {
		if fill.Color == color {
			found = append(found, fill)
		}
	}

	if len(found) != 1 {
		t.Fatalf("want one fill of color %v, got %v in %v", color, found, ops.Fills)
	}

	return found[0]
}

// checkGridRect asserts x, offset from the page top, width and height.
// top is measured the same way printEdgeRects measures it, because PDF
// y grows upward from the bottom of an A4 page.
func checkGridRect(t *testing.T, name string, ops *pdf.PageOps, fill pdf.FillRect,
	wantX, wantTop, wantW, wantH float64) {
	t.Helper()

	top := ops.MediaBoxes[0][3] - fill.Y - fill.H

	if !gridNear(fill.X, wantX) || !gridNear(top, wantTop) ||
		!gridNear(fill.W, wantW) || !gridNear(fill.H, wantH) {
		t.Errorf("%s: got x=%.2f top=%.2f w=%.2f h=%.2f, want x=%.2f top=%.2f w=%.2f h=%.2f (fill %+v)",
			name, fill.X, top, fill.W, fill.H, wantX, wantTop, wantW, wantH, fill)
	}
}

var (
	gridRed    = [3]float64{1, 0, 0}
	gridGreen  = [3]float64{0, 1, 0}
	gridBlue   = [3]float64{0, 0, 1}
	gridYellow = [3]float64{1, 1, 0}
)

const gridItems = ".a{background:#f00}.b{background:#0f0}.c{background:#00f}.d{background:#ff0}"

func gridOps(t *testing.T, rules, body string) *pdf.PageOps {
	t.Helper()

	return printBoxOps(t, rules, body, true)
}

// 97.7.14 grid-template-columns. Control and changed differ only in the
// track list, so the second cell moves from x=100,w=100 to x=60,w=40.
func TestPrintGridTemplateColumns(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="a" style="height:10pt"></div><div class="b" style="height:10pt"></div></div>`

	for _, testCase := range []struct {
		name   string
		tracks string
		bX, bW float64
	}{
		{"control 100pt 100pt", "100pt 100pt", 100, 100},
		{"changed 60pt 40pt", "60pt 40pt", 60, 40},
	} {
		ops := gridOps(t, ".g{display:grid;width:200pt;gap:0;grid-template-columns:"+testCase.tracks+"}"+gridItems, body)
		checkGridRect(t, testCase.name+" a", ops, gridFillByColor(t, ops, gridRed), 0, 0, testCase.bX, 10)
		checkGridRect(t, testCase.name+" b", ops, gridFillByColor(t, ops, gridGreen), testCase.bX, 0, testCase.bW, 10)
	}
}

// A bad track list must leave the earlier valid declaration in effect.
func TestPrintGridTemplateColumnsMalformed(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="a" style="height:10pt"></div><div class="b" style="height:10pt"></div></div>`

	ops := gridOps(t,
		".g{display:grid;width:200pt;gap:0;grid-template-columns:60pt 40pt;grid-template-columns:bogus}"+gridItems, body)
	checkGridRect(t, "malformed keeps 60pt 40pt a", ops, gridFillByColor(t, ops, gridRed), 0, 0, 60, 10)
	checkGridRect(t, "malformed keeps 60pt 40pt b", ops, gridFillByColor(t, ops, gridGreen), 60, 0, 40, 10)
}

// 97.7.15 grid-template-rows. Items have no height of their own, so the
// stretch default makes each fill as tall as its row track.
func TestPrintGridTemplateRows(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="a"></div><div class="b"></div><div class="c"></div><div class="d"></div></div>`

	for _, testCase := range []struct {
		name              string
		rows              string
		firstH, secondTop float64
	}{
		{"control 30pt 30pt", "30pt 30pt", 30, 30},
		{"changed 40pt 30pt", "40pt 30pt", 40, 40},
	} {
		ops := gridOps(t,
			".g{display:grid;width:200pt;gap:0;grid-template-columns:100pt 100pt;grid-template-rows:"+testCase.rows+"}"+gridItems,
			body)
		checkGridRect(t, testCase.name+" a", ops, gridFillByColor(t, ops, gridRed), 0, 0, 100, testCase.firstH)
		checkGridRect(t, testCase.name+" c", ops, gridFillByColor(t, ops, gridBlue), 0, testCase.secondTop, 100, 30)
	}
}

// 97.7.12 grid-template shorthand, its own case separate from the longhands.
func TestPrintGridTemplate(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="a"></div><div class="b"></div><div class="c"></div><div class="d"></div></div>`

	for _, testCase := range []struct {
		name                     string
		value                    string
		aW, bW, aH, bX, cTop, cH float64
	}{
		{"control", "30pt 30pt / 100pt 100pt", 100, 100, 30, 100, 30, 30},
		{"changed", "40pt 20pt / 60pt 40pt", 60, 40, 40, 60, 40, 20},
	} {
		ops := gridOps(t, ".g{display:grid;width:200pt;gap:0;grid-template:"+testCase.value+"}"+gridItems, body)
		checkGridRect(t, testCase.name+" a", ops, gridFillByColor(t, ops, gridRed), 0, 0, testCase.aW, testCase.aH)
		checkGridRect(t, testCase.name+" b", ops, gridFillByColor(t, ops, gridGreen), testCase.bX, 0, testCase.bW, testCase.aH)
		checkGridRect(t, testCase.name+" c", ops, gridFillByColor(t, ops, gridBlue), 0, testCase.cTop, testCase.aW, testCase.cH)
	}
}

// 97.7.1 grid shorthand, its own case separate from grid-template.
func TestPrintGridShorthand(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="a"></div><div class="b"></div><div class="c"></div><div class="d"></div></div>`

	for _, testCase := range []struct {
		name                     string
		value                    string
		aW, bW, aH, bX, cTop, cH float64
	}{
		{"control", "30pt 30pt / 100pt 100pt", 100, 100, 30, 100, 30, 30},
		{"changed", "40pt 20pt / 60pt 40pt", 60, 40, 40, 60, 40, 20},
	} {
		ops := gridOps(t, ".g{display:grid;width:200pt;gap:0;grid:"+testCase.value+"}"+gridItems, body)
		checkGridRect(t, testCase.name+" a", ops, gridFillByColor(t, ops, gridRed), 0, 0, testCase.aW, testCase.aH)
		checkGridRect(t, testCase.name+" b", ops, gridFillByColor(t, ops, gridGreen), testCase.bX, 0, testCase.bW, testCase.aH)
		checkGridRect(t, testCase.name+" c", ops, gridFillByColor(t, ops, gridBlue), 0, testCase.cTop, testCase.aW, testCase.cH)
	}
}

// 97.7.13 grid-template-areas. Without the declaration the container has
// one column and the second item wraps below; with "a b" it has two
// flexible columns and the second item sits beside the first.
func TestPrintGridTemplateAreas(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="a" style="height:10pt"></div><div class="b" style="height:10pt"></div></div>`

	control := gridOps(t, ".g{display:grid;width:200pt;gap:0}"+gridItems, body)
	checkGridRect(t, "control a", control, gridFillByColor(t, control, gridRed), 0, 0, 200, 10)
	checkGridRect(t, "control b below", control, gridFillByColor(t, control, gridGreen), 0, 10, 200, 10)

	changed := gridOps(t, `.g{display:grid;width:200pt;gap:0;grid-template-areas:"a b"}`+gridItems, body)
	checkGridRect(t, "areas a", changed, gridFillByColor(t, changed, gridRed), 0, 0, 100, 10)
	checkGridRect(t, "areas b beside", changed, gridFillByColor(t, changed, gridGreen), 100, 0, 100, 10)
}

// 97.7.2 grid-area. The red item is first in the document but lands in
// the named cell, proven by its top offset and width.
func TestPrintGridArea(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="x"></div><div class="b" style="height:10pt"></div></div>`

	const base = ".g{display:grid;width:200pt;gap:0;grid-template-columns:60pt 40pt;" +
		`grid-template-rows:30pt 50pt;grid-template-areas:"a b" "c d"}` + gridItems +
		".x{background:#f00}"

	for _, testCase := range []struct {
		name                         string
		decl                         string
		wantX, wantTop, wantW, wantH float64
	}{
		{"control area a", "grid-area:a", 0, 0, 60, 30},
		{"changed area d", "grid-area:d", 60, 30, 40, 50},
		{"row and column lines 2/2/3/3", "grid-area:2 / 2 / 3 / 3", 60, 30, 40, 50},
	} {
		ops := gridOps(t, base+".x{"+testCase.decl+"}", body)
		checkGridRect(t, testCase.name, ops, gridFillByColor(t, ops, gridRed),
			testCase.wantX, testCase.wantTop, testCase.wantW, testCase.wantH)
	}
}

// 97.7.3 grid-auto-columns sizes the implicit second column that an
// item pinned with grid-column-start:2 lands in.
func TestPrintGridAutoColumns(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="a" style="height:10pt"></div><div class="b" style="height:10pt"></div></div>`

	const base = ".g{display:grid;width:200pt;gap:0;grid-template-columns:60pt}" + gridItems +
		".b{grid-column-start:2}"

	for _, testCase := range []struct {
		name  string
		value string
		bW    float64
	}{
		{"control 1fr fills the rest", "1fr", 140},
		{"changed 40pt", "40pt", 40},
	} {
		ops := gridOps(t, base+".g{grid-auto-columns:"+testCase.value+"}", body)
		checkGridRect(t, testCase.name, ops, gridFillByColor(t, ops, gridGreen), 60, 0, testCase.bW, 10)
	}
}

// 97.7.5 grid-auto-rows sizes implicit rows past the one template row.
func TestPrintGridAutoRows(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="a"></div><div class="b"></div><div class="c"></div></div>`

	const base = ".g{display:grid;width:100pt;gap:0;grid-template-columns:100pt;grid-template-rows:30pt}" + gridItems

	for _, testCase := range []struct {
		name           string
		value          string
		bTop, bH, cTop float64
	}{
		{"control 15pt", "15pt", 30, 15, 45},
		{"changed 25pt", "25pt", 30, 25, 55},
	} {
		ops := gridOps(t, base+".g{grid-auto-rows:"+testCase.value+"}", body)
		checkGridRect(t, testCase.name+" a keeps template row", ops, gridFillByColor(t, ops, gridRed), 0, 0, 100, 30)
		checkGridRect(t, testCase.name+" b implicit", ops, gridFillByColor(t, ops, gridGreen), 0, testCase.bTop, 100, testCase.bH)
		checkGridRect(t, testCase.name+" c implicit", ops, gridFillByColor(t, ops, gridBlue), 0, testCase.cTop, 100, testCase.bH)
	}
}

// 97.7.4 grid-auto-flow. Column flow sends the second item down the
// first column instead of across the first row, and dense packing
// backfills the hole a spanning pair leaves.
func TestPrintGridAutoFlow(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="a" style="height:10pt"></div><div class="b" style="height:10pt"></div><div class="c" style="height:10pt"></div></div>`

	const base = ".g{display:grid;width:200pt;gap:0;grid-template-columns:100pt 100pt;grid-template-rows:20pt 20pt}" + gridItems

	control := gridOps(t, base+".g{grid-auto-flow:row}", body)
	checkGridRect(t, "control row b across", control, gridFillByColor(t, control, gridGreen), 100, 0, 100, 10)
	checkGridRect(t, "control row c wraps", control, gridFillByColor(t, control, gridBlue), 0, 20, 100, 10)

	changed := gridOps(t, base+".g{grid-auto-flow:column}", body)
	checkGridRect(t, "changed column b down", changed, gridFillByColor(t, changed, gridGreen), 0, 20, 100, 10)
	checkGridRect(t, "changed column c next column", changed, gridFillByColor(t, changed, gridBlue), 100, 0, 100, 10)

	spanBody := `<div class="g"><div class="a" style="height:10pt"></div><div class="b" style="height:10pt"></div><div class="c" style="height:10pt"></div></div>`

	const spanBase = ".g{display:grid;width:150pt;gap:0;grid-template-columns:50pt 50pt 50pt}" + gridItems +
		".a{grid-column:span 2}.b{grid-column:span 2}"

	sparse := gridOps(t, spanBase+".g{grid-auto-flow:row}", spanBody)
	checkGridRect(t, "sparse c stays after b", sparse, gridFillByColor(t, sparse, gridBlue), 100, 10, 50, 10)

	dense := gridOps(t, spanBase+".g{grid-auto-flow:row dense}", spanBody)
	checkGridRect(t, "dense c backfills first row", dense, gridFillByColor(t, dense, gridBlue), 100, 0, 50, 10)
}

// 97.7.6 grid-column shorthand, its own case separate from the longhands.
func TestPrintGridColumn(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="x" style="height:10pt"></div></div>`

	const base = ".g{display:grid;width:200pt;gap:0;grid-template-columns:50pt 50pt 50pt}" + gridItems +
		".x{background:#f00}"

	for _, testCase := range []struct {
		name         string
		decl         string
		wantX, wantW float64
	}{
		{"control 1 / 2", "grid-column:1 / 2", 0, 50},
		{"changed 2 / 4 spans two tracks", "grid-column:2 / 4", 50, 100},
	} {
		ops := gridOps(t, base+".x{"+testCase.decl+"}", body)
		checkGridRect(t, testCase.name, ops, gridFillByColor(t, ops, gridRed), testCase.wantX, 0, testCase.wantW, 10)
	}

	// A span beside an auto-placed cell: the plain cell takes column 1
	// and the spanning cell takes columns 2 and 3 on the same row.
	spanBody := `<div class="g"><div class="b" style="height:10pt"></div><div class="x" style="height:10pt"></div></div>`
	ops := gridOps(t, base+".x{grid-column:span 2}", spanBody)
	checkGridRect(t, "auto cell before span", ops, gridFillByColor(t, ops, gridGreen), 0, 0, 50, 10)
	checkGridRect(t, "span 2 beside auto cell", ops, gridFillByColor(t, ops, gridRed), 50, 0, 100, 10)
}

// 97.7.8 grid-column-start.
func TestPrintGridColumnStart(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="x" style="height:10pt"></div></div>`

	const base = ".g{display:grid;width:200pt;gap:0;grid-template-columns:50pt 50pt 50pt}" + gridItems +
		".x{background:#f00}"

	for _, testCase := range []struct {
		name         string
		value        string
		wantX, wantW float64
	}{
		{"control start 1", "1", 0, 50},
		{"changed start 3", "3", 100, 50},
	} {
		ops := gridOps(t, base+".x{grid-column-start:"+testCase.value+"}", body)
		checkGridRect(t, testCase.name, ops, gridFillByColor(t, ops, gridRed), testCase.wantX, 0, testCase.wantW, 10)
	}
}

// 97.7.7 grid-column-end. With a start it sets the span; on its own it
// pins the cell so its end line is the declared line.
func TestPrintGridColumnEnd(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="x" style="height:10pt"></div></div>`

	const base = ".g{display:grid;width:200pt;gap:0;grid-template-columns:50pt 50pt 50pt}" + gridItems +
		".x{background:#f00}"

	for _, testCase := range []struct {
		name         string
		decl         string
		wantX, wantW float64
	}{
		{"control end 2", "grid-column-start:1;grid-column-end:2", 0, 50},
		{"changed end 3 spans two tracks", "grid-column-start:1;grid-column-end:3", 0, 100},
		{"end 3 alone ends at line 3", "grid-column-end:3", 50, 50},
	} {
		ops := gridOps(t, base+".x{"+testCase.decl+"}", body)
		checkGridRect(t, testCase.name, ops, gridFillByColor(t, ops, gridRed), testCase.wantX, 0, testCase.wantW, 10)
	}
}

// 97.7.9 grid-row shorthand, its own case separate from the longhands.
func TestPrintGridRow(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="x"></div></div>`

	const base = ".g{display:grid;width:100pt;gap:0;grid-template-columns:100pt;" +
		"grid-template-rows:20pt 20pt 20pt}" + gridItems + ".x{background:#f00}"

	for _, testCase := range []struct {
		name           string
		decl           string
		wantTop, wantH float64
	}{
		{"control 1 / 2", "grid-row:1 / 2", 0, 20},
		{"changed 2 / 4 spans two rows", "grid-row:2 / 4", 20, 40},
	} {
		ops := gridOps(t, base+".x{"+testCase.decl+"}", body)
		checkGridRect(t, testCase.name, ops, gridFillByColor(t, ops, gridRed), 0, testCase.wantTop, 100, testCase.wantH)
	}
}

// 97.7.11 grid-row-start.
func TestPrintGridRowStart(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="x"></div></div>`

	const base = ".g{display:grid;width:100pt;gap:0;grid-template-columns:100pt;" +
		"grid-template-rows:20pt 20pt 20pt}" + gridItems + ".x{background:#f00}"

	for _, testCase := range []struct {
		name           string
		value          string
		wantTop, wantH float64
	}{
		{"control row start 1", "1", 0, 20},
		{"changed row start 3", "3", 40, 20},
	} {
		ops := gridOps(t, base+".x{grid-row-start:"+testCase.value+"}", body)
		checkGridRect(t, testCase.name, ops, gridFillByColor(t, ops, gridRed), 0, testCase.wantTop, 100, testCase.wantH)
	}
}

// 97.7.10 grid-row-end.
func TestPrintGridRowEnd(t *testing.T) {
	t.Parallel()

	const body = `<div class="g"><div class="x"></div></div>`

	const base = ".g{display:grid;width:100pt;gap:0;grid-template-columns:100pt;" +
		"grid-template-rows:20pt 20pt 20pt}" + gridItems + ".x{background:#f00}"

	for _, testCase := range []struct {
		name           string
		decl           string
		wantTop, wantH float64
	}{
		{"control end 2", "grid-row-start:1;grid-row-end:2", 0, 20},
		{"changed end 3 spans two rows", "grid-row-start:1;grid-row-end:3", 0, 40},
		{"end 3 alone ends at line 3", "grid-row-end:3", 20, 20},
	} {
		ops := gridOps(t, base+".x{"+testCase.decl+"}", body)
		checkGridRect(t, testCase.name, ops, gridFillByColor(t, ops, gridRed), 0, testCase.wantTop, 100, testCase.wantH)
	}
}
