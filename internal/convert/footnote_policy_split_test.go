package convert

import (
	"path/filepath"
	"testing"
)

// A footnote near the foot of a 108px x 90px page with 4px margins: room is
// left for one line of its body. auto puts that line on page one and carries
// the rest; line and block move the call to page two with the whole body.
func footnotePolicyRow308PDF(t *testing.T, policy string) []byte {
	t.Helper()

	source := `<!doctype html><style>
@page { size:108px 90px; margin:4px }
body { margin:0; font:12px/15px "Liberation Sans"; color:#12263f }
.note { float:footnote; color:#bd421c }
</style><div style="height:30px">Body</div>` +
		`<div class="note" style="footnote-policy:` + policy + `;footnote-display:inline">` +
		`First<br>Second<br>Third</div>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false
	req.Global.FontPaths = []string{filepath.Join("..", "..", "testdata", "fonts", "implemented-audit")}

	return runPDF(t, req)
}

func TestFootnotePolicySplitsFirstLineAtPageBoundary(t *testing.T) {
	t.Parallel()

	cases := []struct {
		policy string
		pages  map[string]int
	}{
		{policy: "auto", pages: map[string]int{"Body": 0, "1. First": 0, "Second": 1, "Third": 1}},
		{policy: "line", pages: map[string]int{"Body": 0, "1. First": 1, "Second": 1, "Third": 1}},
		{policy: "block", pages: map[string]int{"Body": 0, "1. First": 1, "Second": 1, "Third": 1}},
	}

	for _, tc := range cases {
		t.Run(tc.policy, func(t *testing.T) {
			t.Parallel()

			ops := navOpsFrom(t, footnotePolicyRow308PDF(t, tc.policy))

			for word, wantPage := range tc.pages {
				run, ok := navFindRun(ops, word)
				if !ok {
					t.Fatalf("footnote-policy %s: run %q missing in %v", tc.policy, word, ops.Texts)
				}

				if run.Page != wantPage {
					t.Fatalf("footnote-policy %s: %q on page %d, want %d",
						tc.policy, word, run.Page+1, wantPage+1)
				}
			}
		})
	}
}
