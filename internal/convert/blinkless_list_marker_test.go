package convert

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// disc and square markers are drawn at Chrome's size: 5px at a 16px font.
func TestPrintListMarkerShapes(t *testing.T) {
	t.Parallel()

	req, _ := newCommand(t, `<!DOCTYPE html><html><head><style>body{margin:0;font:16px sans-serif}</style></head>`+
		`<body><ul><li style="list-style:square">square</li></ul></body></html>`, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	ops, err := pdf.ParsePageOps(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	if len(ops.Fills) != 1 || math.Abs(ops.Fills[0].W-3.75) > 0.01 || math.Abs(ops.Fills[0].H-3.75) > 0.01 {
		t.Fatalf("fills = %v, want one 3.75pt square", ops.Fills)
	}
}
