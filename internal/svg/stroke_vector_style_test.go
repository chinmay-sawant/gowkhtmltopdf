package svg

import (
	"strings"
	"testing"
)

// An inline style beats a presentation attribute, so the non-scaling
// width must land in the style when the authored width lives there.
func TestNonScalingStrokeBeatsInlineStyleWidth(t *testing.T) {
	t.Parallel()

	in := `<svg viewBox="0 0 90 32"><g transform="scale(2)"><line x1="2" y1="8" x2="42" y2="8" ` +
		`style="vector-effect: non-scaling-stroke; stroke-width: 3;"/></g></svg>`

	got := string(emulateSVGStrokeJoinVector([]byte(in)))

	if !strings.Contains(got, "stroke-width:1.5") || strings.Contains(got, `stroke-width="1.5"`) {
		t.Fatalf("want width 1.5 appended to the style, got %s", got)
	}
}
