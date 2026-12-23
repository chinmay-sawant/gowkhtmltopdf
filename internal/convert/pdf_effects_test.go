package convert

import (
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

func pdfEffectOps(t *testing.T, body string) *pdf.PageOps {
	t.Helper()

	req, _ := newCommand(t, "<!DOCTYPE html><html><body>"+body+"</body></html>", "")
	req.Global.Background = true

	ops, err := pdf.ParsePageOps(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	return ops
}

// A filter that only maps colors stays vector; one that moves pixels, and an
// image under 3D perspective, become pictures.
func TestPrintFilterAndPerspective(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name, body string
		images     int
	}{
		{"grayscale", `<div style="width:120px;height:40px;background:#c33;filter:grayscale(1)">text</div>`, 0},
		{"blur", `<div style="width:120px;height:40px;background:#c33;filter:blur(2px)">text</div>`, 1},
		{"drop-shadow", `<div style="width:120px;height:40px;background:#c33;filter:drop-shadow(4px 4px 1px)">t</div>`, 1},
		{"perspective", `<div style="perspective:300px"><div style="width:200px;height:120px;` +
			`transform:rotateY(50deg);background-image:linear-gradient(90deg,#c22,#22c)"></div></div>`, 1},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ops := pdfEffectOps(t, testCase.body)
			if len(ops.Images) != testCase.images {
				t.Fatalf("images = %v, want %d", ops.Images, testCase.images)
			}
		})
	}
}
