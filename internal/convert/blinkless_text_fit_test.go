package convert

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// textFitRun returns the single text run of a one-run document.
func textFitRun(t *testing.T, rules, body string) pdf.TextRun {
	t.Helper()

	ops := printBoxOps(t, rules, body, true)
	if len(ops.Texts) != 1 {
		t.Fatalf("rules %q: got %d runs %+v, want one run", rules, len(ops.Texts), ops.Texts)
	}

	return ops.Texts[0]
}

func textFitSizeIs(got, want float64) bool { return math.Abs(got-want) <= 0.01 }

// 98.4.12 text-fit: grow scales a short line up to the content width; a
// percentage caps the growth at that multiple of the base size. Upstream:
// text_fit.go (parseTextFit, textFitSize, applyTextFit) and the
// declared_shapes.go normalizeTextFit grammar.
func TestPrintTextFitGrow(t *testing.T) {
	t.Parallel()

	const body = "<p>Hi</p>"

	const base = "p{margin:0;width:120pt;font-size:12pt;line-height:16pt;"

	control := textFitRun(t, base+"}", body)
	if control.Text != "Hi" || !textFitSizeIs(control.Size, 12) {
		t.Fatalf("control run %+v, want Hi at 12pt", control)
	}

	grown := textFitRun(t, base+"text-fit:grow}", body)
	if grown.Text != "Hi" || !textFitSizeIs(grown.Size, 127.073) {
		t.Fatalf("text-fit:grow run %+v, want Hi at exactly 127.073pt (12pt grown to fill 120pt)", grown)
	}

	// 200% caps growth at exactly twice the 12pt base.
	for _, decl := range []string{
		"text-fit:grow 200%",
		"text-fit:grow consistent 200%",
		"text-fit:grow per-line 200%",
		"text-fit:grow per-line-all 200%",
	} {
		got := textFitRun(t, base+decl+"}", body)
		if got.Text != "Hi" || !textFitSizeIs(got.Size, 24) {
			t.Fatalf("%s run %+v, want Hi at exactly 24pt (12pt base capped at 200%%)", decl, got)
		}
	}

	none := textFitRun(t, base+"text-fit:none}", body)
	if !textFitSizeIs(none.Size, 12) {
		t.Fatalf("text-fit:none run %+v, want 12pt unchanged", none)
	}

	// shrink alone never grows a short line.
	shrinkOnly := textFitRun(t, base+"text-fit:shrink}", body)
	if !textFitSizeIs(shrinkOnly.Size, 12) {
		t.Fatalf("text-fit:shrink on short text run %+v, want 12pt unchanged", shrinkOnly)
	}
}

// 98.4.12 text-fit: shrink scales a wide line down to the content width; a
// percentage stops the shrink at that fraction of the base size.
func TestPrintTextFitShrink(t *testing.T) {
	t.Parallel()

	const body = "<p>abcdefghijklmnopqrst</p>"

	const base = "p{margin:0;width:60pt;font-size:12pt;line-height:16pt;"

	controlOps := printBoxOps(t, base+"}", body, true)
	if len(controlOps.Texts) == 0 {
		t.Fatal("control: no text runs")
	}

	for _, run := range controlOps.Texts {
		if !textFitSizeIs(run.Size, 12) {
			t.Fatalf("control runs %+v, want every run at 12pt", controlOps.Texts)
		}
	}

	shrunk := textFitRun(t, base+"text-fit:shrink}", body)
	if shrunk.Text != "abcdefghijklmnopqrst" || !textFitSizeIs(shrunk.Size, 6.349) {
		t.Fatalf("text-fit:shrink run %+v, want abcdefghijklmnopqrst at exactly 6.349pt (12pt shrunk to fill 60pt on one "+
			"line)", shrunk)
	}

	// grow alone never shrinks a wide line: every run stays at 12pt.
	growOps := printBoxOps(t, base+"text-fit:grow}", body, true)

	for _, run := range growOps.Texts {
		if !textFitSizeIs(run.Size, 12) {
			t.Fatalf("text-fit:grow on wide text runs %+v, want every run at 12pt unchanged", growOps.Texts)
		}
	}

	if len(growOps.Texts) == 0 {
		t.Fatal("text-fit:grow on wide text: no text runs")
	}

	textFitCheckShrinkCap(t)
}

// textFitCheckShrinkCap pins the 50% shrink cap at exactly half
// the 12pt base, with the token intact exactly once.
func textFitCheckShrinkCap(t *testing.T) {
	t.Helper()

	// 50% stops the shrink at exactly half the 12pt base (6pt), even though
	// the uncapped fit would need a smaller size.
	const longBody = "<p>abcdefghijklmnopqrst</p>"

	const narrow = "p{margin:0;width:36pt;font-size:12pt;line-height:16pt;"

	ops := printBoxOps(t, narrow+"text-fit:shrink 50%}", longBody, true)
	if len(ops.Texts) == 0 {
		t.Fatal("shrink 50%: no text runs")
	}

	var joined strings.Builder

	for _, run := range ops.Texts {
		if !textFitSizeIs(run.Size, 6) {
			t.Fatalf("shrink 50%% runs %+v, want every run at exactly 6pt", ops.Texts)
		}

		joined.WriteString(run.Text)
	}

	if joined.String() != "abcdefghijklmnopqrst" {
		t.Fatalf("shrink 50%% joined text %q, want the token intact exactly once", joined.String())
	}
}

// 98.4.12 text-fit malformed-after-valid: a bogus later declaration must
// leave the earlier grow cap in force.
func TestPrintTextFitMalformedKeepsEarlier(t *testing.T) {
	t.Parallel()

	const body = "<p>Hi</p>"

	const base = "p{margin:0;width:120pt;font-size:12pt;line-height:16pt;"

	for _, bogus := range []string{"bogus", "scale", "grow 150", "grow -10%", "grow bogus"} {
		got := textFitRun(t, base+"text-fit:grow 200%;text-fit:"+bogus+"}", body)
		if got.Text != "Hi" || !textFitSizeIs(got.Size, 24) {
			t.Fatalf("text-fit:%s after grow 200%% run %+v, want Hi at 24pt preserved", bogus, got)
		}
	}

	alone := textFitRun(t, base+"text-fit:bogus}", body)
	if !textFitSizeIs(alone.Size, 12) {
		t.Fatalf("text-fit:bogus alone run %+v, want 12pt unchanged", alone)
	}
}
