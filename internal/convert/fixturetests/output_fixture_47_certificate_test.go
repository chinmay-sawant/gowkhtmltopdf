package fixturetests

import "testing"

// TestOutputFixture47Certificate checks the institute heading, certificate
// title, issue metadata, and the full-page background image.
// Measurements came from scripts/inspect_pdf_ops.py. The page renders at
// scale 1: the background is placed from the padding box, so smart shrinking
// no longer fires and the title wraps onto two lines.
func TestOutputFixture47Certificate(t *testing.T) {
	committed := readCommittedOps(t, "fixture-47-certificate.pdf")
	fresh := freshOps(t, "fixture-47-certificate.html")

	assertPageOpsMatch(t, committed, fresh)

	assertOpsTextRun(t, committed, 1, "NORTHSTAR LEARNING INSTITUTE",
		136.645, 738.600, 18.00, "LiberationSans-Bold", [3]float64{138.0 / 255, 96.0 / 255, 26.0 / 255})
	assertOpsTextRun(t, committed, 1, "Certificate of",
		176.256, 613.066, 38.00, "LiberationSans-Bold", [3]float64{36.0 / 255, 52.0 / 255, 71.0 / 255})
	assertOpsTextRun(t, committed, 1, "Amara Okafor",
		198.054, 467.646, 32.00, "LiberationSans-Regular", [3]float64{36.0 / 255, 52.0 / 255, 71.0 / 255})
	assertOpsImageBox(t, committed, 1, -68.250, -95.655, 731.543, 1035.045)

	assertFixtureOpsShape(t, committed, 1, 17, 12, 0, 1, [4]float64{0, 0, 595.28, 841.89})
}
