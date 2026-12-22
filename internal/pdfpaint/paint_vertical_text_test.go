package pdfpaint

import (
	"strings"
	"testing"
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
