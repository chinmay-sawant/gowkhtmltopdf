package fixturetests

import "testing"

// TestOutputFixture45PurchaseOrder checks the purchase-order heading, the
// delivery note, and the approval signature.
// Measurements came from scripts/inspect_pdf_ops.py.
func TestOutputFixture45PurchaseOrder(t *testing.T) {
	committed := readCommittedOps(t, "fixture-45-purchase-order.pdf")
	fresh := freshOps(t, "fixture-45-purchase-order.html")

	assertPageOpsMatch(t, committed, fresh)

	textColor := [3]float64{32.0 / 255, 43.0 / 255, 54.0 / 255}

	assertOpsTextRun(t, committed, 1, "Purchase Order PO-2025-0045",
		28.346, 796.090, 19, "LiberationSans-Bold", [3]float64{23.0 / 255, 74.0 / 255, 115.0 / 255})
	assertOpsTextRun(t, committed, 1, "Reference: LAB-DOCK-02",
		304.007, 699.295, 9.5, "LiberationSans-Regular", textColor)
	assertOpsTextRun(t, committed, 1, "Approved by: Daniel Weber",
		298.389, 490.948, 9.5, "LiberationSans-Regular", textColor)
	assertOpsStrokeSegment(t, committed, 1,
		29.470, 766.687, 565.810, 766.687,
		[3]float64{23.0 / 255, 74.0 / 255, 115.0 / 255}, 2.25)

	assertFixtureOpsShape(t, committed, 1, 43, 78, 6, 0, [4]float64{0, 0, 595.28, 841.89})
}
