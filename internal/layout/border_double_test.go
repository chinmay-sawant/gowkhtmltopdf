package layout

import "testing"

// TestDoubleBorderPaintsTwoLinesPerEdge checks border-style: double, which was
// rejected by the shorthand validator and so painted nothing.
func TestDoubleBorderPaintsTwoLinesPerEdge(t *testing.T) {
	t.Parallel()

	count := func(decl string) int {
		res := layoutHTML(t, `<html><body><div style="`+decl+`;width:90pt;height:40pt">x</div></body></html>`,
			sheet(t, `body{margin:0}`))
		lines := 0

		for _, op := range res.Ops {
			if op.Kind == OpLine {
				lines++
			}
		}

		return lines
	}

	if solid, double := count("border:6pt solid #1f4b99"), count("border:6pt double #1f4b99"); double != 2*solid {
		t.Fatalf("double border drew %d lines, want %d (two per edge)", double, 2*solid)
	}

	if got := count("border:6pt solid #000;border-top-style:double"); got != 5 {
		t.Fatalf("top-only double drew %d lines, want 5", got)
	}
}
