package layout

const (
	gridColumnGapHalfFactor = 0.5
)

// Shared grid gap-rule paint for the row-rule-inset and rule-inset
// families (phase 102.5.17, 102.5.19-102.5.27, 102.5.29 and 102.5.32,
// 102.5.34-102.5.39, 102.5.41). Upstream Blinkless at 12057074894d
// paints both axes from one entry point: paintGridGapRules
// (internal/layout/gap_rules.go:410) paints the column lines and the
// row lines in the order rule-overlap selects, with
// paintGridRowRules at :431 (content edges at :435 when
// rowRulePaintsAround at :187 holds) and paintGridColumnRules at
// :489. Junction and span derivation for the column axis is at
// gap_rules.go:654-744; the column content edges are
// emitColumnRuleEdges in internal/layout/shapes_column_edges.go:17.
// Store and expansion semantics live in
// internal/layout/style_gap_rules.go: applyRowRuleGroup at :24,
// expandGapRuleDeclaration at :115 (rule-visibility-items aliases to
// the row axis only at :143, both-axis inset pairs at :157-189).
//
// Locally the segment maths already lives in gap_rules.go
// (ForEachPrintGapRuleSegment) and the inter-row painter calls it.
// This file adds the missing shared-path pieces: the column-axis
// painter with its junctions and spans, the row content-edge lines
// for visibility around/all, and the rule-overlap ordering. It
// reuses the column-rule store in multicol_rule.go read-only
// (insets and visibility stamps); that file owns the multicol
// painter and is not touched here.
//
// Honest limits, matching upstream: column content edges paint the
// full top-to-bottom span with no inset shortening
// (shapes_column_edges.go:17-32), while row content edges run the
// cap-only segment maths (upstream emitRowRuleLine,
// gap_rules.go:151-174) so row cap insets shorten them and percent
// or overlap-join insets resolve to zero there. Only the standard
// grid path calls this painter; masonry and flex gap rules have no
// local call site to wire into.
func (e *engine) paintGridGapRules(
	sty ResolvedStyle, pboxes []gridPlacedBox, cols []float64,
	columnGap, rowGap, contentX, posY float64, rows, rowYs []float64,
) {
	if e == nil || e.noEmit || len(rows) == 0 || len(rowYs) != len(rows) || len(cols) == 0 {
		return
	}

	// Upstream paintGridGapRules (gap_rules.go:410-429): columns
	// first unless rule-overlap is column-over-row, in which case
	// the column lines paint last and win at crossings.
	columnLast := PrintGapRuleColumnPaintedLast(sty.RuleOverlap)

	cells := gridRuleInsetCells(pboxes)

	if !columnLast {
		e.paintGridColumnRules(sty, cells, cols, columnGap, contentX, posY, rows, rowYs)
	}

	e.paintGridRowRuleEdges(sty, cols, columnGap, contentX, posY, rows, rowYs)
	e.paintGridRowRules(sty, pboxes, cols, columnGap, rowGap, contentX, posY, rows, rowYs)

	if columnLast {
		e.paintGridColumnRules(sty, cells, cols, columnGap, contentX, posY, rows, rowYs)
	}
}

func gridRuleInsetCells(pboxes []gridPlacedBox) []PrintGapRuleCell {
	cells := make([]PrintGapRuleCell, len(pboxes))

	for idx := range pboxes {
		cells[idx] = PrintGapRuleCell{
			Row:     pboxes[idx].row,
			Col:     pboxes[idx].col,
			RowSpan: pboxes[idx].rowSpan,
			ColSpan: pboxes[idx].colSpan,
		}
	}

	return cells
}

func gridRuleInsetBoundsEnd(contentX float64, cols []float64, columnGap float64) float64 {
	boundsEnd := contentX

	for idx, colW := range cols {
		if idx > 0 {
			boundsEnd += columnGap
		}

		boundsEnd += colW
	}

	return boundsEnd
}

// paintGridRowRuleEdges paints the row rule on the top and bottom
// content edges when row-rule-visibility-items (or its rule*
// alias) is around or all. Upstream paintGridRowRules emits these
// before the inter-row gaps (gap_rules.go:435-443) through the
// cap-only emitRowRuleLine (gap_rules.go:151-174): no junctions
// exist at a content edge, so junction insets never move these
// lines and percent or overlap-join cap insets resolve to zero.
func (e *engine) paintGridRowRuleEdges(
	sty ResolvedStyle, cols []float64, columnGap, contentX, posY float64,
	rows, rowYs []float64,
) {
	if len(rows) == 0 || len(rowYs) != len(rows) {
		return
	}

	state := rowRuleStateOf(&sty)
	if !state.Paints() || !PrintGapRulePaintsAround(state.Visibility) {
		return
	}

	ruleW := e.scalePt(state.Width)
	if ruleW <= 0 {
		return
	}

	col := state.Color
	if !state.ColorSet {
		col = sty.Color
	}

	boundsEnd := gridRuleInsetBoundsEnd(contentX, cols, columnGap)
	if boundsEnd <= contentX {
		return
	}

	top := posY + rowYs[0]
	bottom := posY + rowYs[len(rows)-1] + rows[len(rows)-1]

	for _, lineY := range [2]float64{top, bottom} {
		ForEachPrintGapRuleSegment(
			contentX, boundsEnd, state.Insets(), state.Break, nil, nil, 0, e.scale,
			func(segment PrintGapRuleSegment) {
				if segment.End <= segment.Start {
					return
				}

				e.emitBorderLine(segment.Start, lineY, segment.End-segment.Start, 0, ruleW, state.Style, col[0], col[1], col[2])
			},
		)
	}
}

// paintGridColumnRules paints the column rules centered in each
// inter-column gap of a standard grid, plus the left and right
// content edges when column-rule-visibility-items asks for them.
// It mirrors upstream paintGridColumnRules (gap_rules.go:489-533):
// one segment run per column gap over the full content height,
// junctions and spans from the placement, crossRuleW from the row
// rule width for overlap-join, then emitColumnRuleEdges.
//
//nolint:cyclop,funlen // paintGridColumnRules keeps its decision branches together
func (e *engine) paintGridColumnRules(
	sty ResolvedStyle, cells []PrintGapRuleCell, cols []float64,
	columnGap, contentX, posY float64, rows, rowYs []float64,
) {
	if e == nil || e.noEmit ||
		sty.ColumnRuleStyle == "" || sty.ColumnRuleStyle == cssDisplayNone ||
		columnGap <= 0 || len(cols) < 2 || len(rows) == 0 || len(rowYs) != len(rows) {
		return
	}

	ruleW := e.scalePt(sty.ColumnRuleWidth)
	if ruleW <= 0 {
		return
	}

	top := posY + rowYs[0]
	bottom := posY + rowYs[len(rows)-1] + rows[len(rows)-1]

	if bottom <= top {
		return
	}

	var col [3]float64
	if sty.ColumnRuleColorSet {
		col = sty.ColumnRuleColor
	} else {
		col = sty.Color
	}

	insets := printGapRuleInsetsFromColumn(columnRuleInsetsFromStyle(sty))
	brk := sty.CustomProps[columnRuleBreakKey]
	crossRowW := e.scalePt(rowRuleStateOf(&sty).Width)

	cursor := contentX

	for index := range len(cols) - 1 {
		cursor += cols[index]
		center := cursor + columnGap*gridColumnGapHalfFactor
		cursor += columnGap

		junctions := printGridColumnGapJunctions(cells, rowYs, rows, posY, index)
		spans := printGridColumnGapSpans(cells, rowYs, rows, posY, index)

		ForEachPrintGapRuleSegment(
			top, bottom, insets, brk, junctions, spans, crossRowW, e.scale,
			func(segment PrintGapRuleSegment) {
				if segment.End <= segment.Start {
					return
				}

				e.emitBorderLine(center, segment.Start, 0, segment.End-segment.Start,
					ruleW, sty.ColumnRuleStyle, col[0], col[1], col[2])
			},
		)
	}

	// Upstream emitColumnRuleEdges (shapes_column_edges.go:17):
	// full-height lines at the two content edges, no inset
	// shortening, only when visibility is around or all.
	if !columnRulePaintsEdges(sty) {
		return
	}

	right := cursor + cols[len(cols)-1]

	for _, x := range [2]float64{contentX, right} {
		e.emitBorderLine(x, top, 0, bottom-top, ruleW, sty.ColumnRuleStyle, col[0], col[1], col[2])
	}
}

func printGapRuleInsetsFromColumn(insets columnRuleInsets) PrintGapRuleInsets {
	return PrintGapRuleInsets{
		CapStart: PrintGapRuleInset{
			Value: insets.capStart.value, Percent: insets.capStart.percent, OverlapJoin: insets.capStart.overlapJoin,
		},
		CapEnd: PrintGapRuleInset{
			Value: insets.capEnd.value, Percent: insets.capEnd.percent, OverlapJoin: insets.capEnd.overlapJoin,
		},
		JunctionStart: PrintGapRuleInset{
			Value: insets.junctionStart.value, Percent: insets.junctionStart.percent,
			OverlapJoin: insets.junctionStart.overlapJoin,
		},
		JunctionEnd: PrintGapRuleInset{
			Value: insets.junctionEnd.value, Percent: insets.junctionEnd.percent, OverlapJoin: insets.junctionEnd.overlapJoin,
		},
	}
}

// printGridColumnGapJunctions lists the junctions of the column gap
// between columns columnGapIndex and columnGapIndex+1. A row gap
// forms a junction when it appears in either adjacent column: no
// child spanning across the row gap covers that column. Mirrors
// upstream gridColumnGapJunctions (gap_rules.go:654-684).
func printGridColumnGapJunctions(
	cells []PrintGapRuleCell, rowYs, rows []float64, posY float64, columnGapIndex int,
) []PrintGapRuleJunction {
	var junctions []PrintGapRuleJunction

	for index := range len(rows) - 1 {
		gapTop := posY + rowYs[index] + rows[index]
		gap := posY + rowYs[index+1] - gapTop

		if gap <= 0 {
			continue
		}

		if printGridRowGapVisibleInColumn(cells, index, columnGapIndex) ||
			printGridRowGapVisibleInColumn(cells, index, columnGapIndex+1) {
			junctions = append(junctions, PrintGapRuleJunction{
				Start:     gapTop,
				End:       gapTop + gap,
				CrossSize: gap,
				Flanked:   printGridRowGapFlanked(cells, index, columnGapIndex),
			})
		}
	}

	return junctions
}

func printGridRowGapVisibleInColumn(cells []PrintGapRuleCell, rowGapIndex, columnIndex int) bool {
	for _, cell := range cells {
		if cell.Col <= columnIndex && cell.Col+cell.ColSpan-1 >= columnIndex &&
			cell.Row <= rowGapIndex && cell.Row+cell.RowSpan-1 >= rowGapIndex+1 {
			return false
		}
	}

	return true
}

// printGridRowGapFlanked reports whether children to the left and
// right of the column gap span across the row gap. Mirrors
// upstream gridRowGapFlanked (gap_rules.go:698-716).
func printGridRowGapFlanked(cells []PrintGapRuleCell, rowGapIndex, columnGapIndex int) bool {
	left := false
	right := false

	for _, cell := range cells {
		if cell.Row > rowGapIndex || cell.Row+cell.RowSpan-1 < rowGapIndex+1 {
			continue
		}

		left = left || cell.Col <= columnGapIndex && columnGapIndex <= cell.Col+cell.ColSpan-1
		right = right ||
			cell.Col <= columnGapIndex+1 && columnGapIndex+1 <= cell.Col+cell.ColSpan-1
	}

	return left && right
}

// printGridColumnGapSpans lists the children that cover the column
// gap between columns columnGapIndex and columnGapIndex+1: children
// spanning both columns. Mirrors upstream gridColumnGapSpans
// (gap_rules.go:718-743).
func printGridColumnGapSpans(
	cells []PrintGapRuleCell, rowYs, rows []float64, posY float64, columnGapIndex int,
) []PrintGapRuleSpan {
	spans := make([]PrintGapRuleSpan, 0, len(cells))

	for _, cell := range cells {
		if cell.Col > columnGapIndex || cell.Col+cell.ColSpan-1 < columnGapIndex+1 {
			continue
		}

		last := cell.Row + cell.RowSpan - 1
		if cell.Row < 0 || last < cell.Row || last >= len(rows) || last >= len(rowYs) || cell.Row >= len(rowYs) {
			continue
		}

		spans = append(spans, PrintGapRuleSpan{
			Start: posY + rowYs[cell.Row],
			End:   posY + rowYs[last] + rows[last],
		})
	}

	return spans
}
