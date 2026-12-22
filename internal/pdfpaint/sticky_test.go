package pdfpaint

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// A sticky box that scrolls its own overflow is not its own scrollport: its
// top inset must not push it down over the content after it.
func TestStickyWithOwnOverflowStaysInFlow(t *testing.T) {
	t.Parallel()

	res := paginatedResult(t, `<html><body style="margin:0"><div style="height:200px">hero</div>`+
		`<nav style="position:sticky;top:74px;overflow-x:auto">NAV</nav>`+
		`<div>CARDS</div></body></html>`)

	// Sticky is applied while painting.
	opts := PaintOptions{PageWidth: 500, PageHeight: 600}
	if err := PaintContext(t.Context(), pdf.NewDocument(), res, opts); err != nil {
		t.Fatalf("paint: %v", err)
	}

	baseline := func(text string) float64 {
		t.Helper()

		for _, op := range res.Ops {
			if op.Text == text {
				return op.Y
			}
		}

		t.Fatalf("no %q text op", text)

		return 0
	}

	// One line apart, as laid out.
	if gap := baseline("CARDS") - baseline("NAV"); math.Abs(gap) > 20 || gap <= 0 {
		t.Errorf("CARDS is %.1fpt below NAV, want one line", gap)
	}
}
