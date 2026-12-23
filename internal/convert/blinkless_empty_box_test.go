package convert

import (
	"encoding/base64"
	"os"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// A box with no text below the last line of the page is authored paint, not a
// row left behind by a page break, so its background and borders stay.
func TestPrintEmptyBoxBelowLastInk(t *testing.T) {
	t.Parallel()

	logo, err := os.ReadFile("../../testdata/golden/logo.png")
	if err != nil {
		t.Fatal(err)
	}

	img := `<img style="width:80pt;height:53pt" src="data:image/png;base64,` +
		base64.StdEncoding.EncodeToString(logo) + `">`
	bar := `<div style="width:160pt;height:12pt;background:#0f0"></div>`

	for name, body := range map[string]string{
		"after image": "<main>" + img + bar + "</main>",
		"after text":  "<p>text</p>" + bar,
		"nested":      "<main>" + img + "<div>" + bar + "</div></main>",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			req, _ := newCommand(t, "<!DOCTYPE html><html><body>"+body+"</body></html>", "")
			req.Global.Background = true
			req.Global.SmartShrinking = false

			ops, err := pdf.ParsePageOps(runPDF(t, req))
			if err != nil {
				t.Fatal(err)
			}

			if len(ops.Fills) != 1 || ops.Fills[0].H < 11.9 {
				t.Fatalf("fills = %v, want one 12pt bar", ops.Fills)
			}
		})
	}
}
