package pdfpaint

import (
	"math"
	"strings"
	"testing"
)

// TestSpacerRowKeepsItsPlace: an empty row with a height has no cells, so its
// space looked like a stale gap and moved to the bottom of the table.
func TestSpacerRowKeepsItsPlace(t *testing.T) {
	t.Parallel()

	for name, table := range map[string]string{
		"th": `<table><tr><th>A</th></tr><tr><td>B</td></tr>SPACER<tr><td>C</td></tr></table>`,
		"thead": `<table><thead><tr><th>A</th></tr></thead>` +
			`<tbody><tr><td>B</td></tr>SPACER<tr><td>C</td></tr></tbody></table>`,
		"tfoot": `<table><tbody><tr><td>A</td></tr><tr><td>B</td></tr>SPACER<tr><td>C</td></tr></tbody>` +
			`<tfoot><tr><td>F</td></tr></tfoot></table>`,
		"long": `<table><thead><tr><th>H</th></tr></thead><tbody>` + strings.Repeat(`<tr><td>x</td></tr>`, 40) +
			`<tr><td>B</td></tr>SPACER<tr><td>C</td></tr></tbody></table>`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			distance := func(spacer string) float64 {
				got, _ := paginatedText(t, `<!DOCTYPE html><html><body style="margin:0;font-size:12px">`+
					strings.Replace(table, "SPACER", spacer, 1)+`</body></html>`)

				return got["C"][0].y - got["B"][0].y
			}

			// 40px is 30pt on this canvas.
			if extra := distance(`<tr style="height:40px"></tr>`) - distance(""); math.Abs(extra-30) > 2 {
				t.Errorf("the spacer row adds %.1f between its neighbours, want 30", extra)
			}
		})
	}
}
