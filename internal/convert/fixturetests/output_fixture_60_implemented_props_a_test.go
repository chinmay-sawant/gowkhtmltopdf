package fixturetests

import "testing"

// TestOutputFixture60ImplementedPropsA checks the masthead, the fixture
// needle, the final page gallery label, and the first local image placement.
// Measurements came from scripts/inspect_pdf_ops.py.
func TestOutputFixture60ImplementedPropsA(t *testing.T) {
	committed := readCommittedOps(t, "fixture-60-implemented-props-a.pdf")
	fresh := freshOps(t, "fixture-60-implemented-props-a.html")

	assertPageOpsMatch(t, committed, fresh)

	blue := [3]float64{31.0 / 255, 75.0 / 255, 153.0 / 255}
	assertOpsTextRun(t, committed, 1, "Implemented CSS audit A",
		201.770, 790.840, 15.965, "LiberationSans-Bold", blue)
	assertOpsTextRun(t, committed, 1, "IMPLEMENTED-PROPS-A",
		40.007, 737.521, 9.48, "LiberationSans-Regular", [3]float64{1, 1, 1})
	assertOpsTextRun(t, committed, 8, "network images",
		34.016, 638.604, 7.982, "LiberationSans-Regular", [3]float64{85.0 / 255, 85.0 / 255, 102.0 / 255})
	assertOpsImageBox(t, committed, 1, 34.016, 776.420, 89.868, 26.960)

	assertFixtureOpsShape(t, committed, 8, 849, 1830, 473, 120, [4]float64{0, 0, 595.28, 841.89})
}
