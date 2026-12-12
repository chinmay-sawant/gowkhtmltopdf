package convert

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 102.7.3 copy-into wiring tests (internal/layout/copy_into_wire.go).
// Upstream Blinkless only exports named copies for a host to place
// (frag_outline.go CopiedFragments); locally a copy additionally
// paints inside the named flow-from region while the original stays
// in place. Text runs and fills are in PDF page space (origin
// bottom-left), so a later canvas line has a smaller Y. The region
// box carries a blue fill band (#a9c8f5); the source box carries a
// red fill and its paragraph a green fill so each content level can
// be told apart by which chrome copies land in the band.

const copyIntoRules = "p{margin:0;font-size:12pt;line-height:14pt}" +
	".src{width:200pt}.sp{height:50pt}" +
	".reg{width:200pt;height:40pt;margin-left:60pt;padding-left:10pt;background:#a9c8f5;flow-from:regions}"

const copyIntoRegionBandR = 0.663
const copyIntoRegionBandG = 0.784
const copyIntoRegionBandB = 0.961

func copyIntoRuns(ops *pdf.PageOps, needle string) []pdf.TextRun {
	var runs []pdf.TextRun

	for _, run := range ops.Texts {
		if strings.Contains(run.Text, needle) {
			runs = append(runs, run)
		}
	}

	return runs
}

func copyIntoFillsNear(ops *pdf.PageOps, r, g, b float64) []pdf.FillRect {
	var fills []pdf.FillRect

	for _, fill := range ops.Fills {
		if math.Abs(fill.Color[0]-r) < 0.05 && math.Abs(fill.Color[1]-g) < 0.05 && math.Abs(fill.Color[2]-b) < 0.05 {
			fills = append(fills, fill)
		}
	}

	return fills
}

func copyIntoFillOverlapsBand(fill, band pdf.FillRect) bool {
	return fill.Y < band.Y+band.H-0.5 && fill.Y+fill.H > band.Y+0.5
}

func copyIntoBandRun(t *testing.T, ops *pdf.PageOps, band pdf.FillRect, needle string) pdf.TextRun {
	t.Helper()

	for _, run := range copyIntoRuns(ops, needle) {
		if flowWrapInBand(run, band) {
			return run
		}
	}

	t.Fatalf("no %q run inside region band %+v: %+v", needle, band, ops.Texts)

	return pdf.TextRun{} //nolint:exhaustruct // unreachable after Fatalf
}

// TestPrintCopyIntoRegionContent pins the main shape (102.7.3): the
// source paints at its own position above the spacer, and a second
// copy of its content paints inside the flow-from region band at the
// region content x (60pt margin + 10pt padding).
func TestPrintCopyIntoRegionContent(t *testing.T) {
	t.Parallel()

	const body = `<div class="src"><p>AlphaCopy</p></div><div class="sp"></div><div class="reg">RegionHolder</div>`

	control := printBoxOps(t, copyIntoRules, body, true)
	controlRun := flowWrapRun(t, control, "AlphaCopy")

	changed := printBoxOps(t, copyIntoRules+".src{copy-into:regions content}", body, true)
	band := flowWrapFill(t, changed, copyIntoRegionBandR, copyIntoRegionBandG, copyIntoRegionBandB)
	runs := copyIntoRuns(changed, "AlphaCopy")

	if len(runs) != 2 {
		t.Fatalf("copy-into paints %d AlphaCopy runs, want original plus copy: %+v", len(runs), changed.Texts)
	}

	copyRun := copyIntoBandRun(t, changed, band, "AlphaCopy")

	if math.Abs(copyRun.X-70) > 3 {
		t.Errorf("copy x %g, want region content x near 70 (60 margin + 10 padding)", copyRun.X)
	}

	original := runs[0]
	if flowWrapInBand(original, band) {
		t.Errorf("first AlphaCopy run %+v sits in the band, want the original above the spacer", original)
	}

	if original.Y <= band.Y+band.H {
		t.Errorf("original y %g, want above band top %g", original.Y, band.Y+band.H)
	}

	if math.Abs(original.X-controlRun.X) > 2 || math.Abs(original.Y-controlRun.Y) > 2 {
		t.Errorf("original moved from control (%+v) to %+v, want it painted in place", controlRun, original)
	}

	if controlRun.Y-copyRun.Y < 40 {
		t.Errorf("copy landed only %gpt below the source, want past the 50pt spacer (control y %g, copy y %g)",
			controlRun.Y-copyRun.Y, controlRun.Y, copyRun.Y)
	}

	for _, run := range changed.Texts {
		if strings.Contains(run.Text, "RegionHolder") {
			t.Errorf("raw region child painted %+v, want copies instead", run)
		}
	}

	t.Logf("copy-into evidence: original (%g,%g) copy (%g,%g) band %+v",
		original.X, original.Y, copyRun.X, copyRun.Y, band)
}

// TestPrintCopyIntoTwoCopiesOrder pins stacking: two sources copy in
// document order, the first source's copy higher in the region (PDF
// Y larger) than the second one's.
func TestPrintCopyIntoTwoCopiesOrder(t *testing.T) {
	t.Parallel()

	const body = `<div class="src"><p>AlphaOne</p></div><div class="src"><p>BravoTwo</p></div>` +
		`<div class="sp"></div><div class="reg"></div>`

	changed := printBoxOps(t, copyIntoRules+".src{copy-into:regions content}", body, true)
	band := flowWrapFill(t, changed, copyIntoRegionBandR, copyIntoRegionBandG, copyIntoRegionBandB)

	alphaCopy := copyIntoBandRun(t, changed, band, "AlphaOne")
	bravoCopy := copyIntoBandRun(t, changed, band, "BravoTwo")

	if len(copyIntoRuns(changed, "AlphaOne")) != 2 || len(copyIntoRuns(changed, "BravoTwo")) != 2 {
		t.Fatalf("want original plus copy per source: %+v", changed.Texts)
	}

	if alphaCopy.Y-bravoCopy.Y < 8 {
		t.Errorf("copy order wrong: AlphaOne y %g, BravoTwo y %g, want first source stacked above",
			alphaCopy.Y, bravoCopy.Y)
	}

	t.Logf("copy-into order evidence: AlphaOne copy y %g, BravoTwo copy y %g, band %+v",
		alphaCopy.Y, bravoCopy.Y, band)
}

// TestPrintCopyIntoMissingRegionAndNone pins the no-region and none
// controls: the original paints alone, at the control position.
func TestPrintCopyIntoMissingRegionAndNone(t *testing.T) {
	t.Parallel()

	const body = `<div class="src"><p>AlphaCopy</p></div><div class="sp"></div><div class="reg"></div>`

	control := printBoxOps(t, copyIntoRules, body, true)
	controlRun := flowWrapRun(t, control, "AlphaCopy")

	for _, decl := range []string{"nowhere content", "none"} {
		changed := printBoxOps(t, copyIntoRules+".src{copy-into:"+decl+"}", body, true)
		runs := copyIntoRuns(changed, "AlphaCopy")

		if len(runs) != 1 {
			t.Fatalf("copy-into:%s paints %d runs, want the original only: %+v", decl, len(runs), changed.Texts)
		}

		if math.Abs(runs[0].X-controlRun.X) > 2 || math.Abs(runs[0].Y-controlRun.Y) > 2 {
			t.Errorf("copy-into:%s moved the original: got %+v, control %+v", decl, runs[0], controlRun)
		}
	}
}

// TestPrintCopyIntoMalformedKeepsValid pins the cascade gate: a
// malformed later copy-into cannot override an earlier valid one,
// and a malformed-only declaration copies nothing.
func TestPrintCopyIntoMalformedKeepsValid(t *testing.T) {
	t.Parallel()

	const body = `<div class="src"><p>AlphaCopy</p></div><div class="sp"></div><div class="reg"></div>`

	changed := printBoxOps(t, copyIntoRules+".src{copy-into:regions content;copy-into:boguslevel}", body, true)
	band := flowWrapFill(t, changed, copyIntoRegionBandR, copyIntoRegionBandG, copyIntoRegionBandB)
	copyIntoBandRun(t, changed, band, "AlphaCopy")

	if len(copyIntoRuns(changed, "AlphaCopy")) != 2 {
		t.Fatalf("valid-then-malformed paints %d runs, want original plus copy: %+v",
			len(copyIntoRuns(changed, "AlphaCopy")), changed.Texts)
	}

	malformed := printBoxOps(t, copyIntoRules+".src{copy-into:boguslevel}", body, true)
	if len(copyIntoRuns(malformed, "AlphaCopy")) != 1 {
		t.Fatalf("malformed-only paints %d runs, want the original only: %+v",
			len(copyIntoRuns(malformed, "AlphaCopy")), malformed.Texts)
	}
}

// TestPrintCopyIntoLevels pins the four upstream content levels
// (declared_frag.go copyIntoLevel): element copies the source chrome,
// content copies descendant chrome only, text copies neither, and
// attr(name) paints the attribute value instead of the source text.
func TestPrintCopyIntoLevels(t *testing.T) {
	t.Parallel()

	const srcOpen = `<div class="src" data-label="AttrWord" ` +
		`style="background:#f3b8b8;border:2pt solid #333;padding:6pt 8pt;copy-into:regions %s">` +
		`<p style="background:#b5dfae">AlphaCopy</p></div><div class="sp"></div><div class="reg"></div>`

	for _, testCase := range []struct {
		level     string
		wantOwn   bool // source red chrome copies
		wantInner bool // descendant green chrome copies
		wantText  string
	}{
		{"element", true, true, "AlphaCopy"},
		{"content", false, true, "AlphaCopy"},
		{"text", false, false, "AlphaCopy"},
		{"attr(data-label)", false, false, "AttrWord"},
	} {
		changed := printBoxOps(t, copyIntoRules, strings.Replace(srcOpen, "%s", testCase.level, 1), true)
		band := flowWrapFill(t, changed, copyIntoRegionBandR, copyIntoRegionBandG, copyIntoRegionBandB)
		copyRun := copyIntoBandRun(t, changed, band, testCase.wantText)

		ownInBand, innerInBand := false, false

		for _, fill := range copyIntoFillsNear(changed, 0.953, 0.722, 0.722) {
			if copyIntoFillOverlapsBand(fill, band) {
				ownInBand = true
			}
		}

		for _, fill := range copyIntoFillsNear(changed, 0.710, 0.875, 0.682) {
			if copyIntoFillOverlapsBand(fill, band) {
				innerInBand = true
			}
		}

		if ownInBand != testCase.wantOwn {
			t.Errorf("level %s: source chrome in band %v, want %v (copy run %+v)", testCase.level, ownInBand, testCase.wantOwn, copyRun)
		}

		if innerInBand != testCase.wantInner {
			t.Errorf("level %s: descendant chrome in band %v, want %v (copy run %+v)", testCase.level, innerInBand, testCase.wantInner, copyRun)
		}

		if testCase.level == "attr(data-label)" && len(copyIntoRuns(changed, "AlphaCopy")) != 1 {
			t.Errorf("attr level painted the source text too: %+v", changed.Texts)
		}

		t.Logf("level %s evidence: copy (%g,%g) ownChromeInBand=%v innerChromeInBand=%v band %+v",
			testCase.level, copyRun.X, copyRun.Y, ownInBand, innerInBand, band)
	}
}

// TestPrintCopyIntoDefiniteHeightClip pins the region cut: with a
// 16pt-high region the first 14pt copy fits and the second copy,
// stacked below the cut, drops. Both originals still paint.
func TestPrintCopyIntoDefiniteHeightClip(t *testing.T) {
	t.Parallel()

	const rules = "p{margin:0;font-size:12pt;line-height:14pt}" +
		".src{width:200pt}.sp{height:50pt}" +
		".reg{width:200pt;height:16pt;margin-left:60pt;padding-left:10pt;background:#a9c8f5;flow-from:regions}"
	const body = `<div class="src"><p>AlphaOne</p></div><div class="src"><p>BravoTwo</p></div>` +
		`<div class="sp"></div><div class="reg"></div>`

	changed := printBoxOps(t, rules+".src{copy-into:regions content}", body, true)
	band := flowWrapFill(t, changed, copyIntoRegionBandR, copyIntoRegionBandG, copyIntoRegionBandB)
	copyIntoBandRun(t, changed, band, "AlphaOne")

	if len(copyIntoRuns(changed, "AlphaOne")) != 2 {
		t.Fatalf("AlphaOne paints %d runs, want original plus clipped-in copy: %+v",
			len(copyIntoRuns(changed, "AlphaOne")), changed.Texts)
	}

	if len(copyIntoRuns(changed, "BravoTwo")) != 1 {
		t.Fatalf("BravoTwo paints %d runs, want the original only past the cut: %+v",
			len(copyIntoRuns(changed, "BravoTwo")), changed.Texts)
	}
}
