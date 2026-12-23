package convert

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// A paragraph whose first line alone fits at the page foot moves whole. Its
// lines keep their pitch on the next page.
func TestPrintOrphanParagraphKeepsLinePitch(t *testing.T) {
	t.Parallel()

	const lineHeight = 14.0

	for _, spacer := range []int{732, 735} {
		t.Run(strconv.Itoa(spacer), func(t *testing.T) {
			t.Parallel()

			source := `<!DOCTYPE html><style>@page{size:A4;margin:15mm}body{margin:0;font:11pt/14pt sans-serif}` +
				`p{margin:0}</style><div style="height:` + strconv.Itoa(spacer) + `pt"></div><p>` +
				strings.Repeat("One sentence of the paragraph that wraps across the page width. ", 9) + `</p>`

			req, _ := newCommand(t, source, "")
			req.Global.SmartShrinking = false

			ops, err := pdf.ParsePageOps(runPDF(t, req))
			if err != nil {
				t.Fatal(err)
			}

			var lines []float64

			for _, run := range ops.Texts {
				if len(lines) == 0 || math.Abs(run.Y-lines[len(lines)-1]) > 1 {
					lines = append(lines, run.Y)
				}
			}

			if len(lines) < 3 {
				t.Fatalf("lines = %v", lines)
			}

			for i := 1; i < len(lines); i++ {
				if gap := lines[i-1] - lines[i]; math.Abs(gap-lineHeight) > 0.5 {
					t.Fatalf("gap after line %d = %g, want %g (%v)", i, gap, lineHeight, lines)
				}
			}
		})
	}
}
