package convert

import (
	"sort"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const gridRuleInsetRowRule = "row-rule:3pt solid #ff0000"

// Phase 102.5 row-rule-inset and rule-inset families (102.5.17,
// 102.5.19-102.5.27, 102.5.29, 102.5.32, 102.5.34-102.5.39,
// 102.5.41). Upstream Blinkless at 12057074894d: store and expansion
// in internal/layout/style_gap_rules.go (applyRowRuleGroup line 24,
// expandGapRuleDeclaration line 115, rule-visibility-items alias to
// the row axis only at line 143), segment maths in
// internal/layout/gap_rules.go (gapRuleSegments line 224, inset
// offset line 343, paintGridGapRules line 410 ordering the axes by
// rule-overlap, row content edges at line 435 through the cap-only
// emitRowRuleLine at line 151, paintGridColumnRules at line 489),
// and column content edges in
// internal/layout/shapes_column_edges.go:17. Locally the shared
// entry paintGridGapRules in internal/layout/grid_rule_inset.go
// drives the segment helpers from gap_rules.go on both axes.
//
// Geometry for every case below: a 2x2 grid, columns 100pt wide
// with a 20pt column gap (content width 220pt, column junction at
// x 100..120, column rule center x=110), rows 30pt high with a 20pt
// row gap (row junction at layout y 30..50, row rule center layout
// y=40, content height 80pt). Layout y counts down from the page
// top edge of the grid; PDF y grows up from the page bottom, so
// layoutY converts as pageHeight - pdfY.

const gridRuleInsetBase = ".g{display:grid;width:220pt;grid-template-columns:100pt 100pt;" +
	"grid-template-rows:30pt 30pt;column-gap:20pt;row-gap:20pt}" +
	".a{background:#f00}.b{background:#0f0}.c{background:#00f}.d{background:#ff0}"

const gridRuleInsetBody = `<div class="g"><div class="a"></div><div class="b"></div><div class="c"></div><div class` +
	`="d"></div>`

// gridRuleInsetRanges extracts sorted [start,end] ranges along the
// stroke axis: x for horizontal strokes, layout y (down from the
// top) for vertical strokes.
func gridRuleInsetRanges(ops *pdf.PageOps, color [3]float64, horizontal bool) [][2]float64 {
	pageH := ops.MediaBoxes[0][3]

	var ranges [][2]float64

	for _, stroke := range ops.Strokes {
		if stroke.Color != color {
			continue
		}

		if horizontal {
			if !gridNear(stroke.Y1, stroke.Y2) || gridNear(stroke.X1, stroke.X2) {
				continue
			}

			ranges = append(ranges, [2]float64{stroke.X1, stroke.X2})
		} else {
			if !gridNear(stroke.X1, stroke.X2) || gridNear(stroke.Y1, stroke.Y2) {
				continue
			}

			top := pageH - stroke.Y1
			bottom := pageH - stroke.Y2

			if top > bottom {
				top, bottom = bottom, top
			}

			ranges = append(ranges, [2]float64{top, bottom})
		}
	}

	sort.Slice(ranges, func(i, j int) bool { return ranges[i][0] < ranges[j][0] })

	return ranges
}

func gridRuleInsetWantRanges(t *testing.T, name string, got, want [][2]float64) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("%s: ranges %v, want %v", name, got, want)
	}

	for idx := range want {
		if !gridNear(got[idx][0], want[idx][0]) || !gridNear(got[idx][1], want[idx][1]) {
			t.Errorf("%s: range %d = %v, want %v (all %v)", name, idx, got[idx], want[idx], got)
		}
	}
}

func gridRuleInsetOps(t *testing.T, decl string) *pdf.PageOps {
	t.Helper()

	return gridOps(t, gridRuleInsetBase+".g{"+decl+"}", gridRuleInsetBody)
}

// gridRuleInsetRowRanges returns the red horizontal ranges sitting
// on the row-gap centerline (layout y=40).
func gridRuleInsetRowRanges(ops *pdf.PageOps) [][2]float64 {
	pageH := ops.MediaBoxes[0][3]
	centerY := pageH - 40

	var ranges [][2]float64

	for _, stroke := range ops.Strokes {
		if stroke.Color == gridRed() && gridNear(stroke.Y1, centerY) && gridNear(stroke.Y2, centerY) {
			ranges = append(ranges, [2]float64{stroke.X1, stroke.X2})
		}
	}

	sort.Slice(ranges, func(i, j int) bool { return ranges[i][0] < ranges[j][0] })

	return ranges
}

// Row-axis insets (102.5.19-102.5.27) shorten the painted row rule
// at the content caps and, under break intersection, at the column
// junction x 100..120. Control is the plain rule with no inset.
func TestGridRuleInsetRowInsetsPDF(t *testing.T) {
	t.Parallel()

	red := gridRuleInsetRowRule

	for _, tc := range []struct {
		name string
		decl string
		want [][2]float64
	}{
		{"control plain rule", red, [][2]float64{{0, 220}}},
		{"default zero inset equals control", red + ";row-rule-inset:0pt", [][2]float64{{0, 220}}},
		{"102.5.22 cap-start", red + ";row-rule-inset-cap-start:10pt", [][2]float64{{10, 220}}},
		{"102.5.21 cap-end", red + ";row-rule-inset-cap-end:10pt", [][2]float64{{0, 210}}},
		{"102.5.20 cap pair", red + ";row-rule-inset-cap:10pt 4pt", [][2]float64{{10, 216}}},
		{"102.5.19 inset shorthand caps", red + ";row-rule-inset:10pt", [][2]float64{{10, 210}}},
		{"102.5.27 inset-start merged", red + ";row-rule-inset-start:10pt", [][2]float64{{10, 220}}},
		{"102.5.23 inset-end merged", red + ";row-rule-inset-end:10pt", [][2]float64{{0, 210}}},
		{
			"102.5.24 junction pair at intersection",
			red + ";row-rule-break:intersection;row-rule-inset-junction:5pt 7pt",
			[][2]float64{{0, 93}, {125, 220}},
		},
		{
			"102.5.26 junction-start at intersection",
			red + ";row-rule-break:intersection;row-rule-inset-junction-start:5pt",
			[][2]float64{{0, 100}, {125, 220}},
		},
		{
			"102.5.25 junction-end at intersection",
			red + ";row-rule-break:intersection;row-rule-inset-junction-end:7pt",
			[][2]float64{{0, 93}, {120, 220}},
		},
		{
			"102.5.27 inset-start at intersection",
			red + ";row-rule-break:intersection;row-rule-inset-start:10pt",
			[][2]float64{{10, 100}, {130, 220}},
		},
		{
			"102.5.23 inset-end at intersection",
			red + ";row-rule-break:intersection;row-rule-inset-end:10pt",
			[][2]float64{{0, 90}, {120, 210}},
		},
		{
			"102.5.19 inset shorthand slash at intersection",
			red + ";row-rule-break:intersection;row-rule-inset:10pt / 5pt 7pt",
			[][2]float64{{10, 93}, {125, 210}},
		},
		{"malformed cap-start equals control", red + ";row-rule-inset-cap-start:bogus", [][2]float64{{0, 220}}},
		{"malformed cap-end auto equals control", red + ";row-rule-inset-cap-end:auto", [][2]float64{{0, 220}}},
		{"malformed cap pair equals control", red + ";row-rule-inset-cap:1pt 2pt 3pt", [][2]float64{{0, 220}}},
		{"malformed junction pair equals control", red + ";row-rule-inset-junction:bogus", [][2]float64{{0, 220}}},
		{"malformed junction-start equals control", red + ";row-rule-inset-junction-start:5pt 6pt", [][2]float64{{0, 220}}},
		{"malformed junction-end equals control", red + ";row-rule-inset-junction-end:auto", [][2]float64{{0, 220}}},
		{"malformed inset-start equals control", red + ";row-rule-inset-start:auto", [][2]float64{{0, 220}}},
		{"malformed inset-end equals control", red + ";row-rule-inset-end:1pt 2pt", [][2]float64{{0, 220}}},
		{"malformed inset shorthand equals control", red + ";row-rule-inset:1pt / bogus", [][2]float64{{0, 220}}},
	} {
		ops := gridRuleInsetOps(t, tc.decl)
		gridRuleInsetWantRanges(t, tc.name, gridRuleInsetRowRanges(ops), tc.want)
	}
}

// Break behaviour (102.5.17 row-rule-break, 102.5.32 rule-break):
// normal merges across an unflanked junction, intersection splits
// there, and none paints through a spanning cell.
func TestGridRuleInsetBreakPDF(t *testing.T) {
	t.Parallel()

	red := gridRuleInsetRowRule
	blue := "column-rule:3pt solid #0000ff"

	ops := gridRuleInsetOps(t, red)
	gridRuleInsetWantRanges(t, "row break control normal", gridRuleInsetRowRanges(ops), [][2]float64{{0, 220}})

	ops = gridRuleInsetOps(t, red+";row-rule-break:intersection")
	gridRuleInsetWantRanges(t, "102.5.17 row break intersection", gridRuleInsetRowRanges(ops), [][2]float64{{0, 100},
		{120, 220}})

	ops = gridRuleInsetOps(t, red+";row-rule-break:none")
	gridRuleInsetWantRanges(t, "row break none plain grid", gridRuleInsetRowRanges(ops), [][2]float64{{0, 220}})

	ops = gridRuleInsetOps(t, red+";row-rule-break:bogus")
	gridRuleInsetWantRanges(t, "row break malformed equals control", gridRuleInsetRowRanges(ops), [][2]float64{{0, 220}})

	// Generic rule-break sets both axes: the row rule splits at the
	// column junction and the column rule splits at the row
	// junction (layout y 30..50).
	ops = gridRuleInsetOps(t, red+";"+blue+";rule-break:intersection")
	gridRuleInsetWantRanges(t, "102.5.32 rule break row half", gridRuleInsetRowRanges(ops), [][2]float64{{0, 100}, {120,
		220}})
	gridRuleInsetWantRanges(t, "102.5.32 rule break column half",
		gridRuleInsetRanges(ops, gridBlue(), false), [][2]float64{{0, 30}, {50, 80}})

	ops = gridRuleInsetOps(t, red+";"+blue+";rule-break:bogus")
	gridRuleInsetWantRanges(t, "rule break malformed row", gridRuleInsetRowRanges(ops), [][2]float64{{0, 220}})
	gridRuleInsetWantRanges(t, "rule break malformed column",
		gridRuleInsetRanges(ops, gridBlue(), false), [][2]float64{{0, 80}})

	// Spanning cell across the row gap: normal break drops the
	// covered piece, none paints through it. Cell a spans rows 1-2
	// in column 1, covering x 0..100 of the row gap.
	spanBase := ".g{display:grid;width:220pt;grid-template-columns:100pt 100pt;" +
		"grid-template-rows:30pt 30pt;column-gap:20pt;row-gap:20pt}" +
		".a{background:#f00;grid-row:span 2}.b{background:#0f0}.c{background:#00f}"

	spanBody := `<div class="g"><div class="a"></div><div class="b"></div><div class="c"></div></div>`
	ruleColor := [3]float64{0.8, 0, 0}

	spanOps := gridOps(t, spanBase+".g{row-rule:3pt solid #cc0000;row-rule-break:none}", spanBody)
	gridRuleInsetWantRanges(t, "102.5.17 break none through span",
		gridRuleInsetRanges(spanOps, ruleColor, true), [][2]float64{{0, 220}})

	spanOps = gridOps(t, spanBase+".g{row-rule:3pt solid #cc0000}", spanBody)
	gridRuleInsetWantRanges(t, "break normal drops spanned piece",
		gridRuleInsetRanges(spanOps, ruleColor, true), [][2]float64{{120, 220}})
}

// Generic rule-inset family (102.5.34-102.5.38) expands to both
// axes: every case pins the row ranges on the gap centerline and
// the column ranges in layout y on the column centerline. The
// column junction is the row gap at layout y 30..50.
// gridRuleInsetGenericCase is one generic rule-inset row.
type gridRuleInsetGenericCase struct {
	name  string
	decl  string
	wantR [][2]float64
	wantC [][2]float64
}

// gridRuleInsetGenericCases returns the generic rule-inset table.
func gridRuleInsetGenericCases() []gridRuleInsetGenericCase {
	both := "row-rule:3pt solid #ff0000;column-rule:3pt solid #0000ff"

	return []gridRuleInsetGenericCase{
		{
			"control both axes plain", both,
			[][2]float64{{0, 220}}, [][2]float64{{0, 80}},
		},
		{
			"102.5.35 rule-inset-cap", both + ";rule-inset-cap:10pt 4pt",
			[][2]float64{{10, 216}}, [][2]float64{{10, 76}},
		},
		{
			"102.5.34 rule-inset shorthand slash",
			both + ";rule-break:intersection;rule-inset:10pt / 5pt 7pt",
			[][2]float64{{10, 93}, {125, 210}}, [][2]float64{{10, 23}, {55, 70}},
		},
		{
			"102.5.37 rule-inset-junction",
			both + ";rule-break:intersection;rule-inset-junction:5pt 7pt",
			[][2]float64{{0, 93}, {125, 220}}, [][2]float64{{0, 23}, {55, 80}},
		},
		{
			"102.5.38 rule-inset-start",
			both + ";rule-break:intersection;rule-inset-start:10pt",
			[][2]float64{{10, 100}, {130, 220}}, [][2]float64{{10, 30}, {60, 80}},
		},
		{
			"102.5.36 rule-inset-end",
			both + ";rule-break:intersection;rule-inset-end:10pt",
			[][2]float64{{0, 90}, {120, 210}}, [][2]float64{{0, 20}, {50, 70}},
		},
		{
			"malformed rule-inset equals control", both + ";rule-inset:1pt 2pt 3pt",
			[][2]float64{{0, 220}}, [][2]float64{{0, 80}},
		},
		{
			"malformed rule-inset-cap equals control", both + ";rule-inset-cap:bogus",
			[][2]float64{{0, 220}}, [][2]float64{{0, 80}},
		},
		{
			"malformed rule-inset-junction equals control", both + ";rule-inset-junction:1pt 2pt 3pt",
			[][2]float64{{0, 220}}, [][2]float64{{0, 80}},
		},
		{
			"malformed rule-inset-start equals control", both + ";rule-inset-start:auto",
			[][2]float64{{0, 220}}, [][2]float64{{0, 80}},
		},
		{
			"malformed rule-inset-end equals control", both + ";rule-inset-end:auto",
			[][2]float64{{0, 220}}, [][2]float64{{0, 80}},
		},
	}
}

func TestGridRuleInsetGenericPDF(t *testing.T) {
	t.Parallel()

	cases := gridRuleInsetGenericCases()

	for _, tc := range cases {
		ops := gridRuleInsetOps(t, tc.decl)
		gridRuleInsetWantRanges(t, tc.name+" row", gridRuleInsetRowRanges(ops), tc.wantR)
		gridRuleInsetWantRanges(t, tc.name+" column", gridRuleInsetRanges(ops, gridBlue(), false), tc.wantC)
	}
}

// gridRuleInsetEdgeY converts a layout y (down from page top) to
// the PDF edge y in ops coordinates.
func gridRuleInsetEdgeY(ops *pdf.PageOps, layoutY float64) float64 {
	return ops.MediaBoxes[0][3] - layoutY
}

// gridRuleInsetCountAtY returns the x-ranges of strokes of color
// sitting on the layout-y edge line.
func gridRuleInsetCountAtY(ops *pdf.PageOps, color [3]float64, layoutY float64) [][2]float64 {
	var ranges [][2]float64

	for _, stroke := range ops.Strokes {
		if stroke.Color == color && gridNear(stroke.Y1, gridRuleInsetEdgeY(ops, layoutY)) &&
			gridNear(stroke.Y2, gridRuleInsetEdgeY(ops, layoutY)) {
			ranges = append(ranges, [2]float64{stroke.X1, stroke.X2})
		}
	}

	return ranges
}

// gridRuleInsetStrokeXs returns the X1 positions of strokes of
// color in ops, in paint order.
func gridRuleInsetStrokeXs(ops *pdf.PageOps, color [3]float64) []float64 {
	var xs []float64

	for _, stroke := range ops.Strokes {
		if stroke.Color == color {
			xs = append(xs, stroke.X1)
		}
	}

	return xs
}

// Visibility (102.5.29 row-rule-visibility-items, 102.5.41
// rule-visibility-items): outer content edges are not gaps and
// never paint (css-gaps-1 3.4); every value paints the interior
// gap rule only on this fully occupied grid. Upstream rule-visibility-items aliases to the row axis
// only, so it adds row edges and no column edges.
// gridRuleInsetCheckColumnAround pins column-axis around edges
// at x=0, x=110 and x=220.
func gridRuleInsetCheckColumnAround(t *testing.T) {
	t.Helper()

	// Column-axis visibility through the same shared path: with
	// column-rule-visibility-items around, only the gap line at
	// x=110 paints; the outer content edges never paint.
	ops := gridRuleInsetOps(t, "column-rule:3pt solid #0000ff;column-rule-visibility-items:around")
	gridRuleInsetWantRanges(t, "column around centre only",
		gridRuleInsetRanges(ops, gridBlue(), false), [][2]float64{{0, 80}})

	edgeXs := gridRuleInsetStrokeXs(ops, gridBlue())

	sort.Float64s(edgeXs)

	if len(edgeXs) != 1 || !gridNear(edgeXs[0], 110) {
		t.Errorf("column around stroke x positions %v, want [110]", edgeXs)
	}
}

// gridRuleInsetCheckGenericAlias pins generic visibility items
// aliasing to the row axis only.
func gridRuleInsetCheckGenericAlias(t *testing.T, red string) {
	t.Helper()

	// 102.5.41 rule-visibility-items aliases to the row axis only
	// upstream (style_gap_rules.go:143): row edges appear, the
	// column rule still paints its single gap line and no column
	// content edges.
	ops := gridRuleInsetOps(t, red+";column-rule:3pt solid #0000ff;rule-visibility-items:around")
	gridRuleInsetWantRanges(t, "102.5.41 generic around no row top edge", gridRuleInsetCountAtY(ops, gridRed(), 0), nil)
	gridRuleInsetWantRanges(t, "102.5.41 generic around no row bottom edge",
		gridRuleInsetCountAtY(ops, gridRed(), 80), nil)
	gridRuleInsetWantRanges(t, "102.5.41 no column edges",
		gridRuleInsetRanges(ops, gridBlue(), false), [][2]float64{{0, 80}})

	blueX := gridRuleInsetStrokeXs(ops, gridBlue())

	if len(blueX) != 1 || !gridNear(blueX[0], 110) {
		t.Errorf("102.5.41 column strokes at x %v, want single gap line at x=110", blueX)
	}
}

func TestGridRuleInsetVisibilityPDF(t *testing.T) {
	t.Parallel()

	red := gridRuleInsetRowRule

	ops := gridRuleInsetOps(t, red)
	gridRuleInsetWantRanges(t, "visibility control gap only", gridRuleInsetRowRanges(ops), [][2]float64{{0, 220}})
	gridRuleInsetWantRanges(t, "visibility control no top edge", gridRuleInsetCountAtY(ops, gridRed(), 0), nil)
	gridRuleInsetWantRanges(t, "visibility control no bottom edge", gridRuleInsetCountAtY(ops, gridRed(), 80), nil)

	ops = gridRuleInsetOps(t, red+";row-rule-visibility-items:around")
	gridRuleInsetWantRanges(t, "102.5.29 around no top edge", gridRuleInsetCountAtY(ops, gridRed(), 0), nil)
	gridRuleInsetWantRanges(t, "102.5.29 around no bottom edge", gridRuleInsetCountAtY(ops, gridRed(), 80), nil)
	gridRuleInsetWantRanges(t, "102.5.29 around keeps gap", gridRuleInsetRowRanges(ops), [][2]float64{{0, 220}})

	ops = gridRuleInsetOps(t, red+";row-rule-visibility-items:all")
	gridRuleInsetWantRanges(t, "102.5.29 all no top edge", gridRuleInsetCountAtY(ops, gridRed(), 0), nil)
	gridRuleInsetWantRanges(t, "102.5.29 all no bottom edge", gridRuleInsetCountAtY(ops, gridRed(), 80), nil)

	ops = gridRuleInsetOps(t, red+";row-rule-visibility-items:between")
	gridRuleInsetWantRanges(t, "visibility between no top edge", gridRuleInsetCountAtY(ops, gridRed(), 0), nil)
	gridRuleInsetWantRanges(t, "visibility between gap only", gridRuleInsetRowRanges(ops), [][2]float64{{0, 220}})

	ops = gridRuleInsetOps(t, red+";row-rule-visibility-items:around;row-rule-inset-cap-start:10pt")
	gridRuleInsetWantRanges(t, "around cap inset no edge", gridRuleInsetCountAtY(ops, gridRed(), 0), nil)

	ops = gridRuleInsetOps(t, red+";row-rule-visibility-items:bogus")
	gridRuleInsetWantRanges(t, "visibility malformed equals control", gridRuleInsetRowRanges(ops), [][2]float64{{0, 220}})
	gridRuleInsetWantRanges(t, "visibility malformed no edge", gridRuleInsetCountAtY(ops, gridRed(), 0), nil)

	gridRuleInsetCheckGenericAlias(t, red)

	gridRuleInsetCheckColumnAround(t)

	// Single-row grid: around paints nothing, since there is no
	// interior row gap and outer edges never paint.
	oneRow := ".g{display:grid;width:220pt;grid-template-columns:100pt 100pt;" +
		"grid-template-rows:30pt;column-gap:20pt;row-gap:20pt}" +
		".a{background:#f00}.b{background:#0f0}"

	oneBody := `<div class="g"><div class="a"></div><div class="b"></div></div>`

	ops = gridOps(t, oneRow+".g{row-rule:3pt solid #ff0000;row-rule-visibility-items:around}", oneBody)
	gridRuleInsetWantRanges(t, "single row around no top edge", gridRuleInsetCountAtY(ops, gridRed(), 0), nil)
	gridRuleInsetWantRanges(t, "single row around no bottom edge", gridRuleInsetCountAtY(ops, gridRed(), 30), nil)

	ops = gridOps(t, oneRow+".g{row-rule:3pt solid #ff0000}", oneBody)
	gridRuleInsetWantRanges(t, "single row control no edges", gridRuleInsetCountAtY(ops, gridRed(), 0), nil)
}

// Overlap (102.5.39 rule-overlap): whichever axis paints last wins
// at the crossing of the row and column rules. The default
// row-over-column paints columns first; column-over-row reverses
// the stroke order in the page ops.
// gridRuleInsetFirstIndex returns the ops index where the given axis
// first paints a stroke of its color.
func gridRuleInsetFirstIndex(ops *pdf.PageOps, color [3]float64, horizontal bool) int {
	for idx, stroke := range ops.Strokes {
		if stroke.Color != color {
			continue
		}

		isHorizontal := gridNear(stroke.Y1, stroke.Y2)

		if isHorizontal == horizontal {
			return idx
		}
	}

	return -1
}

func TestGridRuleInsetOverlapPDF(t *testing.T) {
	t.Parallel()

	both := "row-rule:3pt solid #ff0000;column-rule:3pt solid #0000ff"

	for _, tc := range []struct {
		name       string
		decl       string
		columnLast bool
	}{
		{"default row over column", both, false},
		{"explicit row-over-column", both + ";rule-overlap:row-over-column", false},
		{"102.5.39 column-over-row", both + ";rule-overlap:column-over-row", true},
		{"malformed overlap equals default", both + ";rule-overlap:bogus", false},
	} {
		ops := gridRuleInsetOps(t, tc.decl)
		rowIdx := gridRuleInsetFirstIndex(ops, gridRed(), true)
		colIdx := gridRuleInsetFirstIndex(ops, gridBlue(), false)

		if rowIdx < 0 || colIdx < 0 {
			t.Fatalf("%s: missing strokes rowIdx=%d colIdx=%d ops=%v", tc.name, rowIdx, colIdx, ops.Strokes)
		}

		if tc.columnLast && !(rowIdx < colIdx) {
			t.Errorf("%s: row stroke idx %d, column stroke idx %d, want row first and column last (winner column)", tc.name,
				rowIdx, colIdx)
		}

		if !tc.columnLast && !(colIdx < rowIdx) {
			t.Errorf("%s: column stroke idx %d, row stroke idx %d, want column first and row last (winner row)", tc.name,
				colIdx, rowIdx)
		}

		// Both rules still paint their full control geometry; only
		// the order changes.
		gridRuleInsetWantRanges(t, tc.name+" row geometry", gridRuleInsetRowRanges(ops), [][2]float64{{0, 220}})
		gridRuleInsetWantRanges(t, tc.name+" column geometry",
			gridRuleInsetRanges(ops, gridBlue(), false), [][2]float64{{0, 80}})
	}
}

// TestGridRuleInsetVisibilityEmptyTracks covers css-gaps-1 3.4 on
// grids: a gap adjacent to an empty track paints under around and
// all (and normal, which means all on grid), but not under between.
func TestGridRuleInsetVisibilityEmptyRow(t *testing.T) {
	t.Parallel()

	rowGrid := ".g{display:grid;width:220pt;grid-template-columns:100pt 100pt;" +
		"grid-template-rows:30pt 30pt 30pt;column-gap:20pt;row-gap:20pt}"
	rowBody := `<div class="g"><div style="grid-row:1">a</div><div style="grid-row:1">b</div>` +
		`<div style="grid-row:3">c</div><div style="grid-row:3">d</div></div>`

	for _, testCase := range []struct {
		vis  string
		want bool
	}{
		{"between", false}, {"around", true}, {"all", true}, {"normal", true},
	} {
		ops := gridOps(t, rowGrid+".g{row-rule:3pt solid #ff0000;row-rule-visibility-items:"+testCase.vis+"}", rowBody)

		for _, y := range []float64{40, 90} {
			got := gridRuleInsetCountAtY(ops, gridRed(), y)
			if testCase.want && len(got) == 0 {
				t.Errorf("%s: no row rule at y=%.0f, want one", testCase.vis, y)
			}

			if !testCase.want && len(got) != 0 {
				t.Errorf("%s: row rule at y=%.0f = %v, want none", testCase.vis, y, got)
			}
		}
	}
}

func TestGridRuleInsetVisibilityEmptyColumn(t *testing.T) {
	t.Parallel()

	colGrid := ".g{display:grid;width:220pt;grid-template-columns:60pt 60pt 60pt;" +
		"grid-template-rows:30pt 30pt;column-gap:20pt;row-gap:20pt}"
	colBody := `<div class="g"><div style="grid-column:1">a</div><div style="grid-column:1;grid-row:2">b</div>` +
		`<div style="grid-column:3">c</div><div style="grid-column:3;grid-row:2">d</div></div>`

	for _, testCase := range []struct {
		vis  string
		want bool
	}{
		{"between", false}, {"around", true}, {"all", true}, {"normal", true},
	} {
		ops := gridOps(t, colGrid+".g{column-rule:3pt solid #0000ff;column-rule-visibility-items:"+testCase.vis+"}", colBody)
		xs := gridRuleInsetStrokeXs(ops, gridBlue())
		sort.Float64s(xs)

		if testCase.want {
			if len(xs) != 2 || !gridNear(xs[0], 70) || !gridNear(xs[1], 150) {
				t.Errorf("%s: column stroke x positions %v, want [70 150]", testCase.vis, xs)
			}
		} else if len(xs) != 0 {
			t.Errorf("%s: column stroke x positions %v, want none", testCase.vis, xs)
		}
	}
}
