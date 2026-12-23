package convert

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// The last line or row of page one is Chrome's for A4 with 36pt margins:
// line-height:normal comes from the face metrics, collapsed rows share their
// borders, and a row of a table without a thead moves whole past the page foot.
func TestPageFootMatchesChrome(t *testing.T) {
	t.Parallel()

	var lines, rows strings.Builder

	for i := range 70 {
		fmt.Fprintf(&lines, "<p>n%02d</p>", i)
		fmt.Fprintf(&rows, "<tr><td>n%02d</td></tr>", i)
	}

	table := "<table>" + rows.String() + "</table>"

	for name, tc := range map[string]struct {
		css, body, last, next string
	}{
		"serif 12pt":      {"body{font:12pt serif}", lines.String(), "n56", "n57"},
		"collapsed table": {"body{font:12pt serif}table{border-collapse:collapse}", table, "n47", "n48"},
		"separate table":  {"body{font:12pt serif}", table, "n41", "n42"},
	} {
		source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:36pt}body{margin:0}p{margin:0}` +
			`td{border:1px solid;padding:1px}` + tc.css + `</style></head><body>` + tc.body + `</body></html>`
		req, _ := newCommand(t, source, "")
		req.Global.SmartShrinking = false

		ops, err := pdf.ParsePageOps(runPDF(t, req))
		if err != nil {
			t.Fatal(err)
		}

		pages := breakPageTexts(ops)
		if len(pages) < 2 {
			t.Fatalf("%s: pages = %q, want at least 2", name, pages)
		}

		first := strings.Split(pages[0], "|")
		if !slices.Contains(first, tc.last) || slices.Contains(first, tc.next) {
			t.Errorf("%s: page 1 = %q, want it to end at %s", name, pages[0], tc.last)
		}
	}
}
