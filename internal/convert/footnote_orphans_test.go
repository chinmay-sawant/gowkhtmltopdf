package convert

import (
	"path/filepath"
	"testing"
)

// The footnote area shortens the page, so the break it causes has to honour
// orphans and widows like any other, and a note has to follow its call over.
func TestFootnotesKeepOrphansAndWidows(t *testing.T) {
	t.Parallel()

	const note = `<span style="float:footnote">`

	cases := []struct {
		name, height, body string
		pages              map[string]int
	}{
		{
			name: "orphan", height: "90px",
			body: `<p>Body` + note + `Alpha</span></p><p>One` + note + `Beta</span><br>Two<br>Three</p>`,
			pages: map[string]int{
				"Body": 0, "1. Alpha": 0, "One": 1, "Two": 1, "Three": 1, "2. Beta": 1,
			},
		},
		{
			name: "widow", height: "103px",
			body:  `<p>Body` + note + `Alpha</span></p><p>One<br>Two<br>Three<br>Four</p>`,
			pages: map[string]int{"Body": 0, "1. Alpha": 0, "One": 0, "Two": 0, "Three": 1, "Four": 1},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			source := `<!doctype html><style>@page{size:108px ` + testCase.height + `;margin:4px}` +
				`body{margin:0;font:12px/15px "Liberation Sans"}p{margin:0}</style>` + testCase.body
			req, _ := newCommand(t, source, "")
			req.Global.SmartShrinking = false
			req.Global.FontPaths = []string{filepath.Join("..", "..", "testdata", "fonts", "implemented-audit")}
			ops := navOpsFrom(t, runPDF(t, req))

			for word, wantPage := range testCase.pages {
				run, ok := navFindRun(ops, word)
				if !ok {
					t.Fatalf("run %q missing in %v", word, ops.Texts)
				}

				if run.Page != wantPage {
					t.Errorf("%q on page %d, want %d", word, run.Page+1, wantPage+1)
				}
			}
		})
	}
}
