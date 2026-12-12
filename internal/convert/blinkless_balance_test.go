package convert

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Balance and draft-storage evidence for 98.4.16 (text-wrap-style), 98.4.14
// (the text-wrap shorthand style token), 98.6.1-98.6.5 (block-step family),
// 98.6.10 (line-grid), 98.6.12 (line-height-step), 98.6.14 (line-snap),
// 98.3.2 (baseline-shift), 99.2.9 (marker-side), 97.2.5 (frame-sizing) and
// 97.2.17 (min-intrinsic-sizing).
//
// Reference breaks are the Chrome 143 widths recorded in upstream Blinkless
// internal/layout/inline_balance_test.go, scaled by 0.75 (220px = 165pt,
// 16px font = 12pt). The inline.go hook now caps the pack width per
// forced-break segment (balanceSegmentWidth or prettyLineWidth in
// internal/layout/inline_balance.go), so the balance and pretty cases
// assert the re-broken lines directly. The draft cases pin storage-only
// behavior: upstream stores those names with no layout consumer
// (declared_draft.go and declared_svg.go), so no ink may move. The one
// exception is line-height-step: lineHeightOf in inline_collect.go calls
// draftLineHeightStepped, so a 16pt line height on a 20pt step rounds to
// a 20pt pitch. That case asserts the rounded pitch instead.

const twBalanceProse = "The quick brown fox jumps over the lazy dog"

const twBalanceRules = "p{margin:0;width:165pt;font-size:12pt;line-height:16pt"

func twBalanceJoined(lines []string) string {
	return strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
}

func twBalanceEqualLines(t *testing.T, name string, got, want []string) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s lines %q, want %q", name, got, want)
	}
}

// 98.4.16 text-wrap-style: balance re-breaks the paragraph at the bisected
// width: greedy fills line 1 with "jumps", balance moves it to line 2 so
// the two lines are near even. Same two lines, same words, different break.
func TestPrintTextWrapBalanceRebreaksGreedyTail(t *testing.T) {
	t.Parallel()

	const body = "<p>" + twBalanceProse + "</p>"

	greedy := lineBreakLines(t, twBalanceRules+"}", body)
	twBalanceEqualLines(t, "greedy control", greedy, []string{
		"The quick brown fox jumps",
		"over the lazy dog",
	})

	balanced := lineBreakLines(t, twBalanceRules+";text-wrap-style:balance}", body)
	twBalanceEqualLines(t, "balance", balanced, []string{
		"The quick brown fox",
		"jumps over the lazy dog",
	})

	if twBalanceJoined(balanced) != twBalanceProse {
		t.Fatalf("balance joined %q, want prose preserved verbatim", twBalanceJoined(balanced))
	}

	// Evenness in characters: the balanced break spreads the words more
	// evenly than the greedy break (19/23 chars against 25/17).
	spread := func(lines []string) int {
		diff := len(lines[0]) - len(lines[1])

		if diff < 0 {
			return -diff
		}

		return diff
	}

	if spread(balanced) >= spread(greedy) {
		t.Fatalf("balance spread %q not tighter than greedy %q", balanced, greedy)
	}

	// A bogus later style keeps the earlier valid balance.
	bogus := lineBreakLines(t, twBalanceRules+";text-wrap-style:balance;text-wrap-style:bogus}", body)
	twBalanceEqualLines(t, "balance then bogus", bogus, balanced)
}

// 98.4.14/98.4.16: the text-wrap shorthand takes the balance token, stable
// stays greedy (upstream: stable wraps greedily like auto), and pretty
// pulls a word down when the greedy tail is a one-word orphan.
func TestPrintTextWrapBalanceShorthandStableAndPretty(t *testing.T) {
	t.Parallel()

	const body = "<p>" + twBalanceProse + "</p>"

	shorthand := lineBreakLines(t, twBalanceRules+";text-wrap:balance}", body)
	twBalanceEqualLines(t, "text-wrap: balance", shorthand, []string{
		"The quick brown fox",
		"jumps over the lazy dog",
	})

	const wideRules = "p{margin:0;width:225pt;font-size:12pt;line-height:16pt"

	stable := lineBreakLines(t, wideRules+";text-wrap-style:stable}", body)
	twBalanceEqualLines(t, "stable stays greedy", stable, []string{
		"The quick brown fox jumps over the lazy",
		"dog",
	})

	// Pretty at the same width: greedy leaves "dog" alone, so pretty
	// re-breaks narrower and the last line gains "lazy".
	pretty := lineBreakLines(t, wideRules+";text-wrap-style:pretty}", body)
	if len(pretty) != 2 {
		t.Fatalf("pretty lines %q, want 2 lines (no line added)", pretty)
	}

	if pretty[1] != "lazy dog" {
		t.Fatalf("pretty last line %q, want %q (orphan word pulled down)", pretty[1], "lazy dog")
	}

	if twBalanceJoined(pretty) != twBalanceProse {
		t.Fatalf("pretty joined %q, want prose preserved", twBalanceJoined(pretty))
	}

	// Pretty with a healthy tail (three words at 165pt) keeps greedy breaks.
	prettyHealthy := lineBreakLines(t, twBalanceRules+";text-wrap-style:pretty}", body)
	twBalanceEqualLines(t, "pretty healthy tail", prettyHealthy, []string{
		"The quick brown fox jumps",
		"over the lazy dog",
	})
}

// Balance is computed per forced-break segment. Upstream Chrome reference
// at 150px (112.5pt): the first segment balances to "The quick" /
// "brown fox jumps" and the second segment fits on one line.
func TestPrintTextWrapBalancePerForcedBreakSegment(t *testing.T) {
	t.Parallel()

	const rules = "p{margin:0;width:112.5pt;font-size:12pt;line-height:16pt;text-wrap-style:balance}"

	got := lineBreakLines(t, rules, "<p>The quick brown fox jumps<br>over the lazy dog</p>")
	twBalanceEqualLines(t, "balance per segment", got, []string{
		"The quick",
		"brown fox jumps",
		"over the lazy dog",
	})
}

// Eligibility guards: a one-line paragraph, a clamped block, and a nowrap
// block are not re-broken by balance (upstream balanceCanApply plus the
// local nowrap guard in inline_balance.go).
func TestPrintTextWrapBalanceGuards(t *testing.T) {
	t.Parallel()

	const body = "<p>" + twBalanceProse + "</p>"

	oneLine := lineBreakLines(t,
		"p{margin:0;width:400pt;font-size:12pt;line-height:16pt;text-wrap-style:balance}", body)

	if len(oneLine) != 1 || oneLine[0] != twBalanceProse {
		t.Fatalf("one-line balance %q, want the single prose line", oneLine)
	}

	clamped := lineBreakLines(t,
		"p{margin:0;width:120pt;font-size:12pt;line-height:16pt;text-wrap-style:balance;line-clamp:2}",
		"<p>"+lineBreakProse+"</p>")

	if len(clamped) != 2 {
		t.Fatalf("clamped balance %q, want exactly 2 lines", clamped)
	}

	nowrap := lineBreakLines(t, twBalanceRules+";text-wrap-style:balance;text-wrap-mode:nowrap}", body)
	if len(nowrap) != 1 || nowrap[0] != twBalanceProse {
		t.Fatalf("nowrap balance %q, want one overflowing line", nowrap)
	}
}

// Draft storage pins: every declaration in the no-move list below is
// valid (or valid then malformed) and none may move text, because
// upstream stores all of them with no layout consumer. baseline-shift
// is SVG-only upstream (svgleft_attrs bake) and marker-side is a
// write-only SVG attribute, so both stay Open for effect; the rest
// have no upstream consumer either. line-height-step is checked
// separately after the loop, because lineHeightOf consumes it locally.
func TestPrintTextWrapBalanceDraftPropsDoNotMoveInk(t *testing.T) {
	t.Parallel()

	const rules = "p{margin:0;width:120pt;font-size:12pt;line-height:16pt"

	const body = "<p>alpha beta gamma delta epsilon zeta</p>"

	control := printBoxOps(t, rules+"}", body, true)
	if len(control.Texts) == 0 {
		t.Fatal("draft control: no text runs")
	}

	for _, declaration := range []string{
		"frame-sizing:content-width",
		"frame-sizing:content-block-size",
		"min-intrinsic-sizing:zero-if-scroll",
		"min-intrinsic-sizing:zero-if-scroll zero-if-extrinsic",
		"min-intrinsic-sizing:legacy",
		"block-step:none",
		"block-step-align:center",
		"block-step-insert:padding-box",
		"block-step-round:down",
		"line-grid:create",
		"line-grid:match-parent",
		"line-snap:baseline",
		"line-snap:contain",
		"baseline-shift:super",
		"baseline-shift:2pt",
		"marker-side:match-parent",
		"marker-side:match-self",
	} {
		changed := printBoxOps(t, rules+";"+declaration+"}", body, true)
		if !reflect.DeepEqual(changed.Texts, control.Texts) {
			t.Errorf("%s moved text: got %+v, control %+v", declaration, changed.Texts, control.Texts)
		}
	}

	balanceCheckBlockStep(t, rules, body, control)
	balanceCheckLineHeightStep(t, rules, body, control)
}

// balanceCheckBlockStep pins the block-step exception: the
// stepped paragraph moves its first line up 4pt only.
func balanceCheckBlockStep(t *testing.T, rules, body string, control *pdf.PageOps) {
	t.Helper()

	// Batch 7 exception: valid block-step declarations step the
	// paragraph box (draft_stepping.go). A 32pt-tall paragraph at a
	// 20pt step moves the first line up 4pt against control, words
	// and pitch unchanged. Full stepping proof lives in
	// blinkless_draft_stepping_test.go.
	for _, declaration := range []string{"block-step:20pt center", "block-step-size:20pt"} {
		changed := printBoxOps(t, rules+";"+declaration+"}", body, true)
		if len(changed.Texts) != len(control.Texts) || len(changed.Texts) == 0 {
			t.Errorf("%s: got %d runs, want control run count %d", declaration, len(changed.Texts), len(control.Texts))

			continue
		}

		if !tableNear(changed.Texts[0].Y, control.Texts[0].Y-4) {
			t.Errorf("%s: first line Y %v, want control Y %v minus 4", declaration, changed.Texts[0].Y, control.Texts[0].Y)
		}

		if changed.Texts[0].Text != control.Texts[0].Text || changed.Texts[1].Text != control.Texts[1].Text {
			t.Errorf("%s: texts %q/%q, want control words", declaration, changed.Texts[0].Text, changed.Texts[1].Text)
		}
	}
}

// balanceCheckLineHeightStep pins the line-height-step pitch
// rounding to one whole 20pt step, words and place unchanged.
func balanceCheckLineHeightStep(t *testing.T, rules, body string, control *pdf.PageOps) {
	t.Helper()

	// line-height-step exception: the 16pt line height rounds up to one
	// whole 20pt step, so the pitch between the two lines is 20pt while
	// the control pitch stays 16pt. Words, X and size do not change. A
	// bogus later declaration is rejected, so the earlier 20pt step
	// still applies and both declarations give the same pitch.
	if len(control.Texts) != 2 {
		t.Fatalf("draft control: got %d text runs, want 2 lines: %+v", len(control.Texts), control.Texts)
	}

	controlPitch := control.Texts[0].Y - control.Texts[1].Y
	if math.Abs(controlPitch-16) > 0.05 {
		t.Fatalf("draft control pitch %.2fpt, want 16pt: %+v", controlPitch, control.Texts)
	}

	for _, declaration := range []string{
		"line-height-step:20pt",
		"line-height-step:20pt;line-height-step:bogus",
	} {
		changed := printBoxOps(t, rules+";"+declaration+"}", body, true)
		if len(changed.Texts) != len(control.Texts) {
			t.Errorf("%s: got %d text runs, want %d: got %+v, control %+v",
				declaration, len(changed.Texts), len(control.Texts), changed.Texts, control.Texts)

			continue
		}

		for i, run := range changed.Texts {
			balanceCheckRunUnchanged(t, declaration, i, run, control.Texts[i])
		}

		pitch := changed.Texts[0].Y - changed.Texts[1].Y
		if math.Abs(pitch-20) > 0.05 {
			t.Errorf("%s pitch %.2fpt, want 20pt (16pt rounded to one 20pt step): got %+v, control %+v",
				declaration, pitch, changed.Texts, control.Texts)
		}
	}
}

// balanceCheckRunUnchanged pins one run keeping its words and
// horizontal place against the control run.
func balanceCheckRunUnchanged(t *testing.T, declaration string, i int, run, controlRun pdf.TextRun) {
	t.Helper()

	if run.Text != controlRun.Text || run.X != controlRun.X || run.Size != controlRun.Size {
		t.Errorf("%s run %d changed words or horizontal place: got %+v, control %+v",
			declaration, i, run, controlRun)
	}
}
