package pdfpaint

import (
	"fmt"
	"strings"
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
)

const footerContentH = 400.0

// textY is the page and top Y of every painted copy of each text run.
type textY map[string][]struct {
	page int
	y    float64
}

// paginatedResult lays src out and paginates it to footerContentH pages.
func paginatedResult(t *testing.T, src string) *Result {
	t.Helper()

	doc, err := blinkhtml.Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	styled, err := blinkcss.Apply(t.Context(), doc, blinkcss.Options{WidthPx: 600, HeightPx: 533, Media: "print"})
	if err != nil {
		t.Fatalf("css: %v", err)
	}

	collector := NewBlinklessCollector()

	display, err := blinklayout.DisplayListOptions(t.Context(), styled, blinklayout.Options{
		IncludePagination: true, SkipBoxes: true, PaginationVisitor: collector.Visit,
	})
	if err != nil {
		t.Fatalf("display: %v", err)
	}

	t.Cleanup(display.Release)

	res, err := ResultFromBlinklessCollected(display, collector)
	if err != nil {
		t.Fatalf("bridge: %v", err)
	}

	if err := paginateOps(t.Context(), res, footerContentH); err != nil {
		t.Fatalf("paginate: %v", err)
	}

	return res
}

func paginatedText(t *testing.T, src string) (textY, int) {
	t.Helper()

	res := paginatedResult(t, src)
	out := textY{}
	pages := 0

	for _, paintOp := range res.Ops {
		if paintOp.Kind != OpText {
			continue
		}

		page := int((paintOp.Y + layoutEpsilon) / footerContentH)
		key := strings.TrimSpace(paintOp.Text)

		if key != "AFTERTABLE" {
			pages = max(pages, page+1) // pages the table covers
		}

		out[key] = append(out[key], struct {
			page int
			y    float64
		}{page, paintOp.Y})
	}

	return out, pages
}

func footerDoc(head bool, rows int, row func(int) string) string {
	var out strings.Builder

	out.WriteString(`<!DOCTYPE html><html><head><style>body{margin:0;font-size:12px}
table{width:100%;border-collapse:collapse}td,th{border:1px solid black;padding:4px}
tbody tr{break-inside:avoid}</style></head><body><table>`)

	if head {
		out.WriteString(`<thead><tr><th>HEADCELL</th><th>h</th></tr></thead>`)
	}

	out.WriteString(`<tfoot><tr><td>FOOTCELL</td><td>f</td></tr></tfoot>`)

	out.WriteString(`<tbody>`)

	for idx := range rows {
		out.WriteString(row(idx))
	}

	out.WriteString(`</tbody></table><p>AFTERTABLE</p></body></html>`)

	return out.String()
}

func plainRow(idx int) string {
	// Every seventh row is taller, so page breaks fall at varied offsets.
	if idx%7 == 3 {
		return fmt.Sprintf("<tr><td>row%03d</td><td>a<br>b<br>c</td></tr>", idx)
	}

	return fmt.Sprintf("<tr><td>row%03d</td><td>v</td></tr>", idx)
}

func spanRow(idx int) string {
	if idx%5 == 0 {
		return fmt.Sprintf(`<tr><td>row%03d</td><td rowspan="3">span</td></tr>`, idx)
	}

	if idx%5 < 3 {
		return fmt.Sprintf("<tr><td>row%03d</td></tr>", idx)
	}

	return plainRow(idx)
}

// assertRepeat checks that every page holding rows has the footer (and header)
// exactly once, and every row appears once, between the two.
func assertRepeat(t *testing.T, got textY, pages, rows int, head bool) {
	t.Helper()

	if pages < 3 {
		t.Fatalf("fixture only reached %d pages", pages)
	}

	foot, header := oncePerPage(t, got, "FOOTCELL"), oncePerPage(t, got, "HEADCELL")
	if len(foot) != pages {
		t.Errorf("footer on %d of %d pages: %v", len(foot), pages, foot)
	}

	if head && len(header) != pages {
		t.Errorf("header on %d of %d pages: %v", len(header), pages, header)
	}

	for idx := range rows {
		assertRowBetween(t, got, fmt.Sprintf("row%03d", idx), foot, header, head)
	}

	for page, footY := range foot {
		if bottom := float64(page+1) * footerContentH; footY+5 > bottom {
			t.Errorf("footer on page %d crosses the page end: %.1f", page+1, footY)
		}
	}
}

// oncePerPage maps each page to the Y of one text, failing on a double paint.
func oncePerPage(t *testing.T, got textY, key string) map[int]float64 {
	t.Helper()

	out := map[int]float64{}

	for _, hit := range got[key] {
		if _, dup := out[hit.page]; dup {
			t.Errorf("%s painted twice on page %d", key, hit.page+1)
		}

		out[hit.page] = hit.y
	}

	return out
}

func assertRowBetween(t *testing.T, got textY, key string, foot, header map[int]float64, head bool) {
	t.Helper()

	if len(got[key]) != 1 {
		t.Errorf("%s painted %d times", key, len(got[key]))

		return
	}

	hit := got[key][0]
	if footY, ok := foot[hit.page]; !ok || hit.y >= footY {
		t.Errorf("%s (page %d, y %.1f) is not above the footer (%.1f)", key, hit.page+1, hit.y, footY)
	}

	if headY, ok := header[hit.page]; head && (!ok || hit.y <= headY+12) {
		t.Errorf("%s (page %d, y %.1f) is not below the header (%.1f)", key, hit.page+1, hit.y, headY)
	}
}

func TestTableFooterRepeats(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		head bool
		row  func(int) string
	}{
		"header and footer": {true, plainRow},
		"footer only":       {false, plainRow},
		"rowspan":           {true, spanRow},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, pages := paginatedText(t, footerDoc(tc.head, 100, tc.row))
			assertRepeat(t, got, pages, 100, tc.head)
		})
	}
}

// TestTableFooterRepeatsAtEveryBreakOffset walks the row count so the last page
// break lands on every position relative to the footer.
func TestTableFooterRepeatsAtEveryBreakOffset(t *testing.T) {
	t.Parallel()

	for rows := 40; rows < 75; rows++ {
		got, pages := paginatedText(t, footerDoc(true, rows, plainRow))
		if pages < 2 {
			continue
		}

		if len(got["FOOTCELL"]) != pages || len(got["HEADCELL"]) != pages {
			t.Errorf("rows=%d pages=%d footers=%d headers=%d",
				rows, pages, len(got["FOOTCELL"]), len(got["HEADCELL"]))
		}
	}
}

func TestTableFooterNotRepeated(t *testing.T) {
	t.Parallel()

	single, _ := paginatedText(t, footerDoc(true, 3, plainRow))
	if len(single["FOOTCELL"]) != 1 {
		t.Errorf("single-page table: %d footers", len(single["FOOTCELL"]))
	}

	// A footer over a quarter of the page stays where it was laid out.
	tall := strings.Replace(footerDoc(true, 60, plainRow),
		"<td>f</td></tr></tfoot>", "<td>f"+strings.Repeat("<br>f", 12)+"</td></tr></tfoot>", 1)

	got, pages := paginatedText(t, tall)
	if len(got["FOOTCELL"]) != 1 || len(got["HEADCELL"]) != pages {
		t.Errorf("tall footer: %d footers, %d headers on %d pages",
			len(got["FOOTCELL"]), len(got["HEADCELL"]), pages)
	}
}

// TestTableFooterSitsUnderLastRow checks that no blank band opens between a
// footer and the last row above it, and that following text stays below.
func TestTableFooterSitsUnderLastRow(t *testing.T) {
	t.Parallel()

	uniform := func(idx int) string {
		if idx%10 == 4 {
			return fmt.Sprintf(`<tr><td>row%03d</td><td rowspan="3">span</td></tr>`, idx)
		}

		if idx%10 == 5 || idx%10 == 6 {
			return fmt.Sprintf("<tr><td>row%03d</td></tr>", idx)
		}

		return fmt.Sprintf("<tr><td>row%03d</td><td>v</td></tr>", idx)
	}

	for rows := 40; rows < 100; rows++ {
		got, pages := paginatedText(t, footerDoc(true, rows, uniform))
		assertNoBandAboveFooter(t, got, rows, pages)

		end := got["FOOTCELL"][len(got["FOOTCELL"])-1]
		if after := got["AFTERTABLE"]; len(after) != 1 || after[0].y <= end.y {
			t.Errorf("rows=%d: text after the table %v, last footer %v", rows, after, end)
		}
	}
}

func assertNoBandAboveFooter(t *testing.T, got textY, rows, pages int) {
	t.Helper()

	last := map[int]float64{}

	for idx := range rows {
		for _, hit := range got[fmt.Sprintf("row%03d", idx)] {
			last[hit.page] = max(last[hit.page], hit.y)
		}
	}

	for _, foot := range got["FOOTCELL"] {
		if rowY, ok := last[foot.page]; ok && foot.y-rowY > 22 {
			t.Errorf("rows=%d page %d/%d: footer %.1f is %.1f below the last row",
				rows, foot.page+1, pages, foot.y, foot.y-rowY)
		}
	}
}

// TestTextAfterRepeatedFooterStaysClose checks that closing row gaps inside a
// table pulls the following text up too. It was left behind, sometimes alone
// on a new page.
func TestTextAfterRepeatedFooterStaysClose(t *testing.T) {
	t.Parallel()

	// One footer row plus the paragraph margin is about 35; 45 leaves slack.
	const maxGap = 45.0

	for name, row := range map[string]func(int) string{"plain": plainRow, "rowspan": spanRow} {
		for rows := 40; rows < 130; rows++ {
			got, _ := paginatedText(t, footerDoc(true, rows, row))

			last := 0.0
			for _, hit := range got["FOOTCELL"] {
				last = max(last, hit.y)
			}

			if gap := got["AFTERTABLE"][0].y - last; gap <= 0 || gap > maxGap {
				t.Errorf("%s rows=%d: text after the table is %.1f below the last footer", name, rows, gap)
			}
		}
	}
}

// tallDoc builds a 60-row table where row 10 spans span rows and its cell
// holds lines text lines, so the group or the row is taller than one page.
func tallDoc(head, foot bool, span, lines int) string {
	var text strings.Builder
	for idx := range lines {
		fmt.Fprintf(&text, "s%03d<br>", idx)
	}

	src := footerDoc(head, 60, func(idx int) string {
		switch {
		case idx == 10:
			return fmt.Sprintf(`<tr><td>row%03d</td><td rowspan="%d">x<br>%s</td></tr>`, idx, span, text.String())
		case idx > 10 && idx < 10+span:
			return fmt.Sprintf("<tr><td>row%03d</td></tr>", idx)
		default:
			return plainRow(idx)
		}
	})

	if !foot {
		src = strings.Replace(src, `<tfoot><tr><td>FOOTCELL</td><td>f</td></tr></tfoot>`, "", 1)
	}

	return src
}

// TestTableTallerThanPageCells covers rowspan groups and rows too tall for one
// page. They used to push every following row ten pages down, and with only a
// thead the pagination index panicked.
func TestTableTallerThanPageCells(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ span, lines int }{
		"rowspan group":       {30, 0},
		"rowspan tall text":   {30, 50},
		"rowspan longer text": {40, 60},
		"single tall row":     {1, 40},
	} {
		for _, bands := range [][2]bool{{true, true}, {true, false}, {false, true}} {
			head, foot := bands[0], bands[1]

			t.Run(fmt.Sprintf("%s head=%v foot=%v", name, head, foot), func(t *testing.T) {
				t.Parallel()

				got, pages := paginatedText(t, tallDoc(head, foot, tc.span, tc.lines))
				if pages > 7 {
					t.Errorf("table spread over %d pages", pages)
				}

				for idx := range 60 {
					if key := fmt.Sprintf("row%03d", idx); len(got[key]) != 1 {
						t.Errorf("%s painted %d times", key, len(got[key]))
					}
				}

				for idx := range tc.lines {
					if key := fmt.Sprintf("s%03d", idx); len(got[key]) != 1 {
						t.Errorf("%s painted %d times", key, len(got[key]))
					}
				}

				oncePerPage(t, got, "HEADCELL")
				oncePerPage(t, got, "FOOTCELL")
			})
		}
	}
}

// gapAfterTable is the distance from the table's lowest row or footer to the
// following text, and whether both sit on one page.
func gapAfterTable(t *testing.T, src string) (float64, bool) {
	t.Helper()

	got, _ := paginatedText(t, src)
	last, page := 0.0, 0

	for key, hits := range got {
		if key != "FOOTCELL" && !strings.HasPrefix(key, "row") {
			continue
		}

		for _, hit := range hits {
			if hit.y > last {
				last, page = hit.y, hit.page
			}
		}
	}

	after := got["AFTERTABLE"][0]

	return after.y - last, after.page == page
}

// TestTextAfterRepeatedHeaderStaysClose: the distance from the last row or
// footer to the following text must match a single-page table that ends in the
// same row shape. A line that had crossed a page edge before the rows moved
// used to keep that snap, leaving up to 15pt of extra space.
func TestTextAfterRepeatedHeaderStaysClose(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		head, foot bool
		row        func(int) string
		period     int
	}{
		"head plain":   {true, false, plainRow, 7},
		"head rowspan": {true, false, spanRow, 35},
		"foot plain":   {false, true, plainRow, 7},
		"foot rowspan": {false, true, spanRow, 35},
		"both plain":   {true, true, plainRow, 7},
		"both rowspan": {true, true, spanRow, 35},
	} {
		gap := func(rows int) (float64, bool) {
			src := footerDoc(tc.head, rows, tc.row)
			if !tc.foot {
				src = strings.Replace(src, `<tfoot><tr><td>FOOTCELL</td><td>f</td></tr></tfoot>`, "", 1)
			}

			return gapAfterTable(t, src)
		}

		for rows := 40; rows < 200; rows++ {
			// Under one page: the natural distance for this last-row shape.
			natural, _ := gap(rows%tc.period + tc.period)
			if got, samePage := gap(rows); samePage && got > natural+1 {
				t.Errorf("%s rows=%d: text after the table is %.1f below the last row, want %.1f",
					name, rows, got, natural)
			}
		}
	}
}

// TestTallCellTextClearOfRepeatedBands: the lines of a cell that runs past its
// first row used to print over the repeated header or footer at a page edge.
func TestTallCellTextClearOfRepeatedBands(t *testing.T) {
	t.Parallel()

	for _, tc := range [][2]int{{3, 40}, {30, 50}, {40, 60}, {1, 40}, {20, 25}} {
		for _, bands := range [][2]bool{{true, true}, {true, false}, {false, true}} {
			head, foot := bands[0], bands[1]
			got, _ := paginatedText(t, tallDoc(head, foot, tc[0], tc[1]))
			heads, foots := oncePerPage(t, got, "HEADCELL"), oncePerPage(t, got, "FOOTCELL")

			for idx := range tc[1] {
				for _, line := range got[fmt.Sprintf("s%03d", idx)] {
					pageTop := float64(line.page) * footerContentH
					headY, hasHead := heads[line.page]
					footY, hasFoot := foots[line.page]

					// 14 and 8 clear the neighbour row's padding and border.
					if line.y-pageTop < 6 || hasHead && line.y < headY+14 || hasFoot && line.y > footY-8 {
						t.Errorf("span=%d lines=%d head=%v foot=%v: s%03d page %d y %.1f (header %.1f footer %.1f)",
							tc[0], tc[1], head, foot, idx, line.page+1, line.y, headY, footY)
					}
				}
			}
		}
	}
}
