package svg

import (
	"strings"
	"testing"
)

func TestNormalizeGradientBBoxUnits(t *testing.T) {
	t.Parallel()

	in := `<svg><defs><linearGradient id="a" x1="0" y1="0" x2="1" y2="0"><stop offset="0"/></linearGradient>` +
		`<linearGradient id="b" gradientUnits="userSpaceOnUse" x1="0" x2="200"/>` +
		`<radialGradient id="c" cx="0.5" cy="50%" r="0.5"/></defs></svg>`

	got := string(normalizeGradientBBoxUnits([]byte(in)))

	for _, want := range []string{`x2="100%"`, `x1="0%"`, `cx="50%"`, `r="50%"`, `cy="50%"`, `x2="200"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}

	if strings.Contains(got, `x2="20000%"`) {
		t.Errorf("userSpaceOnUse gradient was rewritten: %s", got)
	}
}
