package convert

import (
	"math"
	"testing"
)

// A padded, bordered box must end all four edges at the same height. The right
// border width once never reached the painter, so the right rail was counted
// as content and the other edges grew by the bottom padding.
func TestPrintBorderRailsShareBottom(t *testing.T) {
	t.Parallel()

	ops := printBoxOps(t, "div{border:1pt solid red;padding:20pt;width:200pt}", "<div>x</div>", true)

	var sideBottom, ruleBottom float64

	sides := 0

	for _, line := range ops.Strokes {
		if math.Abs(line.X1-line.X2) < 0.01 {
			bottom := math.Min(line.Y1, line.Y2)
			if sides > 0 && math.Abs(bottom-sideBottom) > 0.01 {
				t.Fatalf("side rails end at %g and %g", sideBottom, bottom)
			}

			sideBottom = bottom
			sides++

			continue
		}

		if ruleBottom == 0 || line.Y1 < ruleBottom {
			ruleBottom = line.Y1
		}
	}

	if sides != 2 || math.Abs(sideBottom-ruleBottom) > 0.01 {
		t.Fatalf("lines %+v: %d sides ending %g, bottom rule %g", ops.Strokes, sides, sideBottom, ruleBottom)
	}
}
