package convert

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// TestVerticalCJKStandsUpright: under text-orientation: mixed each CJK glyph
// is drawn upright, one below the next, and reads in column order.
func TestVerticalCJKStandsUpright(t *testing.T) {
	t.Parallel()

	req, _ := newCommand(t, `<!DOCTYPE html><html><head><meta charset="utf-8"></head>`+
		`<body style="margin:0;font-size:20px"><div style="writing-mode:vertical-rl;height:400px">`+
		`漢字abcかな</div></body></html>`, "")

	data := runPDF(t, req)

	ops, err := pdf.ParsePageOps(data)
	if err != nil {
		t.Fatal(err)
	}

	if len(ops.Texts) != 5 {
		t.Fatalf("text shows = %d, want one per upright glyph and one for abc", len(ops.Texts))
	}

	// The same words set horizontally extract to the same string.
	flat, _ := newCommand(t, `<!DOCTYPE html><html><head><meta charset="utf-8"></head>`+
		`<body style="margin:0;font-size:20px">漢字abcかな</body></html>`, "")
	if got, want := pageText(t, data), pageText(t, runPDF(t, flat)); got != want {
		t.Errorf("extracted text = %q, want %q as set horizontally", got, want)
	}

	first, second := ops.Texts[0], ops.Texts[1]
	// 20px is a 15pt em; PDF y grows upward.
	if math.Abs(first.X-second.X) > 0.05 || math.Abs(first.Y-second.Y-15) > 0.05 {
		t.Errorf("glyph origins = %v,%v then %v,%v, want one em straight down", first.X, first.Y, second.X, second.Y)
	}
}

// pageText is the first page's extracted text without whitespace.
func pageText(t *testing.T, data []byte) string {
	t.Helper()

	doc, err := pdf.ParseSemantic(data)
	if err != nil {
		t.Fatal(err)
	}

	return strings.Join(strings.Fields(doc.Pages[0].Text), "")
}
