package layout

import "testing"

// TestWordSpacingReachesTextOps checks that word-spacing is carried on the
// text op for the painter (Tw), not only used for measuring.
func TestWordSpacingReachesTextOps(t *testing.T) {
	t.Parallel()

	css := sheet(t, `body { margin: 0 } p { word-spacing: 12pt }`)
	res := layoutHTML(t, `<html><body><p>one two three</p></body></html>`, css)

	for _, op := range res.Ops {
		if op.Kind == OpText && op.textWordSpacing() == 12 {
			return
		}
	}

	t.Fatal("no text op carries word-spacing: 12pt")
}

func TestExpandTabsUsesTabSize(t *testing.T) {
	t.Parallel()

	if got := expandTabs("a\tb\tc", 4); got != "a    b    c" {
		t.Fatalf("tab-size 4: %q", got)
	}

	if got := expandTabs("a\tb", 8); got != "a        b" {
		t.Fatalf("tab-size 8: %q", got)
	}

	if got := expandTabs("plain", 8); got != "plain" {
		t.Fatalf("no tabs: %q", got)
	}
}
