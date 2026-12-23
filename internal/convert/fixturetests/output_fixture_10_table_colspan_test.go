package fixturetests

import "testing"

// TestOutputFixture10TableColspan checks the full-width colspan headers, the
// nested-table text, and the optional-items table against a fresh conversion.
//
// Ground truth measured with scripts/inspect_pdf_ops.py (PyMuPDF 1.27.1):
//
//	title    "Quotation Q-2024-081" #1a3d6d at (28.346, 799.725), 15pt bold
//	header   "Position summary" #1a3d6d at (33.590, 761.697), 9pt bold
//	nested   "Wall mount kit" #222222 at (79.613, 686.724), 9pt regular
//	optional "Optional line items" #1a3d6d at (33.590, 605.023), 9pt bold
//	colspan  #e8eef5 at (28.721, 756.192), 537.838x17.242
//	optional fill #e8eef5 at (28.721, 599.519), 537.838x17.242
//	rule     #999999, 1pt, (28.721, 773.434) to (71.748, 773.434)
//	1 page, A4, 41 text runs, 440 strokes, 9 fills, no images
func TestOutputFixture10TableColspan(t *testing.T) {
	committed := readCommittedOps(t, "fixture-10-table-colspan.pdf")
	fresh := freshOps(t, "fixture-10-table-colspan.html")

	assertPageOpsMatch(t, committed, fresh)

	headingBlue := [3]float64{26.0 / 255, 61.0 / 255, 109.0 / 255}
	bodyColor := [3]float64{34.0 / 255, 34.0 / 255, 34.0 / 255}
	tableFill := [3]float64{232.0 / 255, 238.0 / 255, 245.0 / 255}
	border := [3]float64{153.0 / 255, 153.0 / 255, 153.0 / 255}

	assertOpsTextRun(t, committed, 1, "Quotation Q-2024-081",
		28.346, 799.725, 15, "LiberationSans-Bold", headingBlue)
	assertOpsTextRun(t, committed, 1, "Position summary",
		33.590, 761.697, 9, "LiberationSans-Bold", headingBlue)
	assertOpsTextRun(t, committed, 1, "Wall mount kit",
		79.613, 686.724, 9, "LiberationSans-Regular", bodyColor)
	assertOpsTextRun(t, committed, 1, "Optional line items",
		33.590, 605.023, 9, "LiberationSans-Bold", headingBlue)

	assertOpsFillRect(t, committed, 1, 28.721, 756.192, 537.838, 17.242, tableFill)
	assertOpsFillRect(t, committed, 1, 28.721, 599.519, 537.838, 17.242, tableFill)
	assertOpsStrokeSegment(t, committed, 1,
		28.721, 773.434, 71.748, 773.434, border, 0.749)

	if committed.Pages != 1 || len(committed.MediaBoxes) != 1 {
		t.Errorf("pages = %d, mediaboxes = %d, want 1", committed.Pages, len(committed.MediaBoxes))
	}

	if len(committed.Texts) != 41 {
		t.Errorf("text runs = %d, want 41", len(committed.Texts))
	}

	if len(committed.Strokes) != 440 {
		t.Errorf("strokes = %d, want 440", len(committed.Strokes))
	}

	if len(committed.Fills) != 9 {
		t.Errorf("fills = %d, want 9", len(committed.Fills))
	}

	if len(committed.Images) != 0 {
		t.Errorf("images = %d, want 0", len(committed.Images))
	}
}
