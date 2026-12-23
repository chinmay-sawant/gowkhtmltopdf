package fixturetests

import "testing"

// TestOutputFixture16InvoiceWithCSS checks the invoice letterhead, line-item
// table header, and the footer below the totals.
//
// Ground truth measured with scripts/inspect_pdf_ops.py (PyMuPDF 1.27.1):
//
//	title page 1, "Nordwind Industries GmbH" #1a3d6d at (28.346, 797.907), 17pt bold
//	line-item header fill page 1, #1a3d6d at (28.346, 642.644), 32.270x17.242
//	footer page 1, "Payment terms: net 30 days from issue date. Late payment
//	interest: 2 % per month. Please quote the invoice number with every payment.
//	Goods" #666666 at (28.346, 137.121), 8pt regular
//	footer rule page 1, #aab7c4, 0.75pt, (28.721, 157.250) to (566.559, 157.250)
//	1 page, A4, 170 text runs, 333 strokes, 78 fills, no images
func TestOutputFixture16InvoiceWithCSS(t *testing.T) {
	committed := readCommittedOps(t, "fixture-16-invoice-with-css.pdf")
	fresh := freshOps(t, "fixture-16-invoice-with-css.html")

	assertPageOpsMatch(t, committed, fresh)

	headingBlue := [3]float64{26.0 / 255, 61.0 / 255, 109.0 / 255}
	white := [3]float64{1, 1, 1}
	footerColor := [3]float64{102.0 / 255, 102.0 / 255, 102.0 / 255}
	border := [3]float64{170.0 / 255, 183.0 / 255, 196.0 / 255}

	assertOpsTextRun(t, committed, 1, "Nordwind Industries GmbH",
		28.346, 797.907, 17, "LiberationSans-Bold", headingBlue)
	assertOpsTextRun(t, committed, 1, "#",
		33.590, 656.760, 9, "LiberationSans-Bold", white)
	assertOpsTextRun(t, committed, 1,
		"Payment terms: net 30 days from issue date. Late payment interest: 2 % per month. "+
			"Please quote the invoice number with every payment. Goods",
		28.346, 137.121, 8, "LiberationSans-Regular", footerColor)
	assertOpsFillRect(t, committed, 1,
		28.721, 651.256, 32.270, 17.242, headingBlue)
	assertOpsStrokeSegment(t, committed, 1,
		28.721, 157.250, 566.559, 157.250, border, 0.75)

	if committed.Pages != 1 || len(committed.MediaBoxes) != 1 {
		t.Errorf("pages = %d, mediaboxes = %d, want 1 page and 1 mediabox",
			committed.Pages, len(committed.MediaBoxes))
	}

	if len(committed.Texts) != 170 {
		t.Errorf("text runs = %d, want 170", len(committed.Texts))
	}

	if len(committed.Strokes) != 333 {
		t.Errorf("strokes = %d, want 333", len(committed.Strokes))
	}

	if len(committed.Fills) != 78 {
		t.Errorf("fills = %d, want 78", len(committed.Fills))
	}

	if len(committed.Images) != 0 {
		t.Errorf("images = %d, want 0", len(committed.Images))
	}
}
