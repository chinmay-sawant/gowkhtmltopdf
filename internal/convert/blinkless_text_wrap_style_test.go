package convert

import (
	"testing"
)

// Row 98.4.16, the avoid-short-last-line token. Upstream Blinkless
// accepts it as a text-wrap-style longhand value
// (style_value_accept.go:382, keyword set auto/balance/stable/pretty/
// avoid-short-last-line) but not inside the text-wrap shorthand
// (style_value_accept.go textWrapShorthandValueAccepted takes only
// auto/balance/stable), and its consumer is avoidShortCanApply plus
// avoidShortLineWidth (inline_balance.go:241,266): same orphan fix as
// pretty, rewrapped at the widest narrower width that keeps the line
// count with at least two words on the last line. Balance, stable and
// pretty cases live in blinkless_balance_test.go; this file pins the
// avoid-short token, the shorthand rejection, and malformed-value
// preservation. Widths are the Chrome 143 references from that file
// scaled by 0.75 (225pt = 300px at 12pt = 16px font).

const twAvoidRules = "p{margin:0;width:225pt;font-size:12pt;line-height:16pt"

func TestPrintTextWrapStyleAvoidShortLastLine(t *testing.T) {
	t.Parallel()

	const body = "<p>" + twBalanceProse + "</p>"

	control := lineBreakLines(t, twAvoidRules+"}", body)
	twBalanceEqualLines(t, "greedy control", control, []string{
		"The quick brown fox jumps over the lazy",
		"dog",
	})

	// avoid-short-last-line pulls "lazy" down: same two lines, no line
	// added, last line gains the orphan word.
	avoid := lineBreakLines(t, twAvoidRules+";text-wrap-style:avoid-short-last-line}", body)
	twBalanceEqualLines(t, "avoid-short-last-line", avoid, []string{
		"The quick brown fox jumps over the",
		"lazy dog",
	})

	if twBalanceJoined(avoid) != twBalanceProse {
		t.Fatalf("avoid-short joined %q, want prose preserved verbatim", twBalanceJoined(avoid))
	}

	// auto is the initial value and wraps greedily like the control.
	auto := lineBreakLines(t, twAvoidRules+";text-wrap-style:auto}", body)
	twBalanceEqualLines(t, "auto equals control", auto, control)

	// A bogus later style keeps the earlier valid avoid-short-last-line.
	bogusTail := lineBreakLines(t,
		twAvoidRules+";text-wrap-style:avoid-short-last-line;text-wrap-style:bogus}", body)
	twBalanceEqualLines(t, "avoid-short then bogus", bogusTail, avoid)

	// Bogus alone leaves the greedy control in force.
	bogusOnly := lineBreakLines(t, twAvoidRules+";text-wrap-style:bogus}", body)
	twBalanceEqualLines(t, "bogus alone", bogusOnly, control)

	// The shorthand rejects avoid-short-last-line upstream, so the whole
	// declaration drops and greedy wrapping stands.
	shorthand := lineBreakLines(t, twAvoidRules+";text-wrap:avoid-short-last-line}", body)
	twBalanceEqualLines(t, "shorthand avoid-short rejected", shorthand, control)

	// Healthy tail (three words at 165pt): avoid-short keeps greedy.
	healthy := lineBreakLines(t, twBalanceRules+";text-wrap-style:avoid-short-last-line}", body)
	twBalanceEqualLines(t, "avoid-short healthy tail", healthy, []string{
		"The quick brown fox jumps",
		"over the lazy dog",
	})
}
