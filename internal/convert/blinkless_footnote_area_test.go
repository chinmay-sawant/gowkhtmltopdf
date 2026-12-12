package convert

import (
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 99.3 footnote area (99.3.4 footnote-display, 99.3.5
// footnote-policy). Upstream blinkless has no footnote area, no
// separator and no page splitter (module cache
// internal/layout/footnote.go:11-30,306-371): notes stay in flow and
// policy only groups them. Locally internal/layout/footnote_area.go
// collects block-display notes at the bottom of their call page
// (above the bottom margin) under a separator line, reserving the
// area by shifting body ops at or below the area top down by the
// reserved height. Inline notes keep the in-flow placement with no
// separator. All Y values below are pdf.TextRun page space (origin
// bottom-left, y grows up), page height 100pt from navPDFBytes.

func fnAreaSeparator(ops *pdf.PageOps, page int) (pdf.StrokeSegment, bool) {
	for _, seg := range ops.Strokes {
		if seg.Page != page {
			continue
		}

		dy := seg.Y2 - seg.Y1
		if dy < 0 {
			dy = -dy
		}

		dx := seg.X2 - seg.X1
		if dx < 0 {
			dx = -dx
		}

		if dy < 0.01 && dx > 50 && seg.Width > 0.4 && seg.Width < 0.6 {
			return seg, true
		}
	}

	return pdf.StrokeSegment{}, false
}

func fnAreaRun(t *testing.T, ops *pdf.PageOps, text string) pdf.TextRun {
	t.Helper()

	run, ok := navFindRun(ops, text)
	if !ok {
		t.Fatalf("run %q missing in %v", text, ops.Texts)
	}

	return run
}

const fnAreaBody = `<p>CallLine <span class="fn">AreaNote</span></p>` +
	`<div style="height:55pt"></div><p>LowerBody</p>` +
	`<div style="height:100pt"></div><p>PageTwoLine</p>`

// Block display: the note collects at the foot of page one under a
// separator; body lines below the reserved zone shift down by the
// reserved height (16pt here), with no overlap against the call line.
func TestFootnoteAreaBlockCollectsAtPageBottom(t *testing.T) {
	t.Parallel()

	rules := ".fn{float:footnote;footnote-display:block}"

	blockOps := navOpsFrom(t, navPDFBytes(t, rules, fnAreaBody))
	note := fnAreaRun(t, blockOps, "AreaNote")
	call := fnAreaRun(t, blockOps, "CallLine")

	if note.Page != 0 {
		t.Fatalf("block note page = %d, want 0 (call page)", note.Page)
	}

	// Page-space Y grows up: note at the foot, separator above it,
	// call line above the separator. Measured: note 10.00,
	// separator 14.00, call line 80.95.
	if !(note.Y < 20) {
		t.Fatalf("block note Y = %.2f, want < 20 (page bottom area)", note.Y)
	}

	sep, ok := fnAreaSeparator(blockOps, 0)
	if !ok {
		t.Fatalf("block note: separator stroke on page 0 missing in %v", blockOps.Strokes)
	}

	if !(note.Y < sep.Y1 && sep.Y1 < call.Y) {
		t.Fatalf("page 0 order noteY=%.2f sepY=%.2f callY=%.2f, want note < sep < call (no overlap)",
			note.Y, sep.Y1, call.Y)
	}

	fnAreaCheckSemanticPages(t, rules)
	fnAreaCheckReservation(t, blockOps)
}

// fnAreaCheckSemanticPages pins AreaNote collection onto semantic
// page one only.
func fnAreaCheckSemanticPages(t *testing.T, rules string) {
	t.Helper()

	pages := navSemanticPages(t, navPDFBytes(t, rules, fnAreaBody))
	if len(pages) == 0 || !strings.Contains(pages[0], "AreaNote") {
		t.Fatalf("semantic page 0 = %q, want AreaNote collected on page one", pages)
	}

	for idx := 1; idx < len(pages); idx++ {
		if strings.Contains(pages[idx], "AreaNote") {
			t.Fatalf("semantic page %d contains AreaNote: %q", idx, pages)
		}
	}
}

// fnAreaCheckReservation pins the reserved-height shift of later
// body lines against the inline control.
func fnAreaCheckReservation(t *testing.T, blockOps *pdf.PageOps) {
	t.Helper()

	// Reservation proof: against the inline control (no area), every
	// later body line shifts down in flow by the reserved height,
	// which is 16pt on this 100pt page (PDF Y drops by the same 16).
	inlineOps := navOpsFrom(t, navPDFBytes(t, ".fn{float:footnote;footnote-display:inline}", fnAreaBody))

	for _, text := range []string{"LowerBody", "PageTwoLine"} {
		blockRun := fnAreaRun(t, blockOps, text)
		inlineRun := fnAreaRun(t, inlineOps, text)

		if delta := inlineRun.Y - blockRun.Y; delta < 15 || delta > 17 {
			t.Fatalf("%s block/inline Y delta = %.2f, want reserved-height shift ~16 (block %.2f inline %.2f)",
				text, delta, blockRun.Y, inlineRun.Y)
		}
	}
}

// Inline display: no area and no separator; the note keeps its
// in-flow floated position below the call line.
func TestFootnoteAreaInlineHasNoSeparator(t *testing.T) {
	t.Parallel()

	ops := navOpsFrom(t, navPDFBytes(t, ".fn{float:footnote;footnote-display:inline}", fnAreaBody))
	note := fnAreaRun(t, ops, "AreaNote")

	if _, ok := fnAreaSeparator(ops, 0); ok {
		t.Fatalf("inline note: separator stroke present in %v", ops.Strokes)
	}

	// Measured in-flow Y is 69.78 on this page, far above the block
	// area foot (10.00).
	if !(note.Y > 40) {
		t.Fatalf("inline note Y = %.2f, want > 40 (in-flow, no bottom area)", note.Y)
	}
}

// Malformed footnote-display keeps the earlier valid winner: bogus
// after inline stays inline (no separator), bogus after block stays
// block (separator and collected note unchanged).
func TestFootnoteAreaMalformedDisplayKeepsValid(t *testing.T) {
	t.Parallel()

	inlineOps := navOpsFrom(t, navPDFBytes(t, ".fn{float:footnote;footnote-display:inline}", fnAreaBody))
	bogusInline := navOpsFrom(t, navPDFBytes(t,
		".fn{float:footnote;footnote-display:inline;footnote-display:bogus}", fnAreaBody))

	if _, ok := fnAreaSeparator(bogusInline, 0); ok {
		t.Fatalf("malformed after inline: separator present, earlier inline winner lost")
	}

	if delta := fnAreaRun(t, bogusInline, "AreaNote").Y - fnAreaRun(t, inlineOps, "AreaNote").Y; delta < -1 || delta > 1 {
		t.Fatalf("malformed after inline: note Y delta = %.2f, want ~0 (inline kept)", delta)
	}

	blockOps := navOpsFrom(t, navPDFBytes(t, ".fn{float:footnote;footnote-display:block}", fnAreaBody))
	bogusBlock := navOpsFrom(t, navPDFBytes(t,
		".fn{float:footnote;footnote-display:block;footnote-display:bogus}", fnAreaBody))

	if _, ok := fnAreaSeparator(bogusBlock, 0); !ok {
		t.Fatalf("malformed after block: separator missing, earlier block winner lost")
	}

	if delta := fnAreaRun(t, bogusBlock, "AreaNote").Y - fnAreaRun(t, blockOps, "AreaNote").Y; delta < -1 || delta > 1 {
		t.Fatalf("malformed after block: note Y delta = %.2f, want ~0 (block kept)", delta)
	}
}

// Policy keep at a page boundary: the note call sits at the foot of
// page one (EdgeLine baseline Y 10.95) and its two lines straddle
// into page two. Block policy moves the whole group into page two's
// footnote area under a separator there; auto leaves the lines at
// their in-flow floated positions with no separator. A malformed
// later policy value keeps the earlier valid one in both cases.
func TestFootnoteAreaPolicyKeepAtBoundary(t *testing.T) {
	t.Parallel()

	const body = `<div style="height:70pt"></div><p>EdgeLine</p>` +
		`<span class="fn">KeepOne<br>KeepTwo</span>` +
		`<div style="height:160pt"></div><p>EndLine</p>`

	rules := func(decl string) string {
		return ".fn{float:footnote;footnote-policy:" + decl + "}"
	}

	blockOps := navOpsFrom(t, navPDFBytes(t, rules("block"), body))
	keepOne := fnAreaRun(t, blockOps, "KeepOne")
	keepTwo := fnAreaRun(t, blockOps, "KeepTwo")

	// Measured: KeepOne page 1 Y 21.17, KeepTwo page 1 Y 10.00,
	// separator page 1 Y 25.17.
	if keepOne.Page != 1 || keepTwo.Page != 1 {
		t.Fatalf("block policy pages = %d/%d, want 1/1 (whole group kept together)", keepOne.Page, keepTwo.Page)
	}

	if !(keepTwo.Y < keepOne.Y && keepOne.Y < 40) {
		t.Fatalf("block policy Ys = %.2f/%.2f, want stacked at page foot (<40)", keepOne.Y, keepTwo.Y)
	}

	sep, ok := fnAreaSeparator(blockOps, 1)
	if !ok {
		t.Fatalf("block policy: separator on destination page 1 missing in %v", blockOps.Strokes)
	}

	if !(keepOne.Y < sep.Y1) {
		t.Fatalf("block policy separator Y %.2f not above KeepOne Y %.2f", sep.Y1, keepOne.Y)
	}

	if _, ok := fnAreaSeparator(blockOps, 0); ok {
		t.Fatalf("block policy: separator leaked onto call page 0")
	}

	fnAreaCheckPolicyAutoBogus(t, body, rules)
}

// fnAreaCheckPolicyAutoBogus pins the auto policy in-flow placement
// and the malformed-after-valid policy preservations.
func fnAreaCheckPolicyAutoBogus(t *testing.T, body string, rules func(decl string) string) {
	t.Helper()

	autoOps := navOpsFrom(t, navPDFBytes(t, rules("auto"), body))
	autoOne := fnAreaRun(t, autoOps, "KeepOne")

	// Measured: auto KeepOne page 1 Y 90.95 (in-flow float position).
	if !(autoOne.Y > 80) {
		t.Fatalf("auto policy KeepOne Y = %.2f, want > 80 (in-flow, no area)", autoOne.Y)
	}

	for page := range autoOps.Pages {
		if _, ok := fnAreaSeparator(autoOps, page); ok {
			t.Fatalf("auto policy: separator on page %d, want none (call line in reserved zone fallback)", page)
		}
	}

	bogusBlock := navOpsFrom(t, navPDFBytes(t, rules("block;footnote-policy:bogus"), body))
	if run := fnAreaRun(t, bogusBlock, "KeepOne"); run.Page != 1 || run.Y > 40 {
		t.Fatalf("malformed after block policy: KeepOne = page %d Y %.2f, want page 1 bottom area kept",
			run.Page, run.Y)
	}

	if _, ok := fnAreaSeparator(bogusBlock, 1); !ok {
		t.Fatalf("malformed after block policy: separator missing on page 1")
	}

	bogusAuto := navOpsFrom(t, navPDFBytes(t, rules("auto;footnote-policy:bogus"), body))
	if run := fnAreaRun(t, bogusAuto, "KeepOne"); run.Y < 80 {
		t.Fatalf("malformed after auto policy: KeepOne Y = %.2f, want > 80 (auto kept)", run.Y)
	}
}
