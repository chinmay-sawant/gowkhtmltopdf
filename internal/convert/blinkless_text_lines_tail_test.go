package convert

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Phase 98 tail evidence for the five text-line properties:
// 98.4.14 text-wrap (shorthand tokens after the balance/style batch),
// 98.5.1 hanging-punctuation force-end packing, 98.5.12
// text-spacing-trim leading trim-all, 98.4.8 line-break tiers, and
// 98.4.13 text-overflow fade. Consumers live in
// internal/layout/text_lines_tail.go behind one-line hooks in
// inline.go (packInlineLine, splitTextToWidth), inline_text_spacing.go
// (textSpacingTrimLeading), and inline_paint.go (emitInlineText).
// Upstream Blinkless handlers: style_value_accept.go:598-632
// (shorthand accepts auto/balance/stable only), inline_balance.go
// (balance/pretty/avoid-short consumers), inline_hyphenation.go:222
// (first only; trailing hang and force-end packing are local),
// inline_text_spacing.go (trim-start/trim-both leading only), and
// style_advanced_props.go (no fade arm upstream).

// 98.4.14: every style token the upstream shorthand grammar allows
// (auto, balance, stable) drives the same PDF line breaks as its
// longhand. Pretty and avoid-short-last-line are longhand-only
// upstream, so the shorthand drops them and keeps an earlier valid
// shorthand winner.
func TestPrintTextWrapShorthandTokensTail(t *testing.T) {
	t.Parallel()

	const body = "<p>" + twBalanceProse + "</p>"

	const wideRules = "p{margin:0;width:225pt;font-size:12pt;line-height:16pt"

	greedy := lineBreakLines(t, twBalanceRules+"}", body)
	twBalanceEqualLines(t, "greedy control", greedy, []string{
		"The quick brown fox jumps",
		"over the lazy dog",
	})

	balanced := []string{"The quick brown fox", "jumps over the lazy dog"}

	// Balance through the shorthand, alone and with the wrap mode.
	for _, decl := range []string{"text-wrap:balance}", "text-wrap:wrap balance}", "text-wrap:balance wrap}"} {
		got := lineBreakLines(t, twBalanceRules+";"+decl, body)
		twBalanceEqualLines(t, decl, got, balanced)
	}

	// Stable through the shorthand wraps greedily at the wide width,
	// exactly like text-wrap-style:stable.
	stableWant := []string{"The quick brown fox jumps over the lazy", "dog"}
	stable := lineBreakLines(t, wideRules+";text-wrap:stable}", body)
	twBalanceEqualLines(t, "text-wrap:stable", stable, stableWant)

	// Auto through the shorthand (the token the local validator used
	// to drop) wraps greedily like the control, alone and with wrap.
	for _, decl := range []string{"text-wrap:auto}", "text-wrap:wrap auto}", "text-wrap:auto wrap}"} {
		got := lineBreakLines(t, twBalanceRules+";"+decl, body)
		twBalanceEqualLines(t, decl, got, greedy)
	}

	// Pretty is longhand-only in the shorthand grammar: at the wide
	// width the shorthand form keeps greedy breaks (the longhand
	// pretty would re-break to end "lazy dog").
	prettyShort := lineBreakLines(t, wideRules+";text-wrap:pretty}", body)
	twBalanceEqualLines(t, "text-wrap:pretty rejected", prettyShort, stableWant)

	// Avoid-short through the shorthand drops the same way.
	avoidShort := lineBreakLines(t, wideRules+";text-wrap:avoid-short-last-line}", body)
	twBalanceEqualLines(t, "text-wrap:avoid-short rejected", avoidShort, stableWant)

	// Malformed shorthand values keep the earlier valid winner:
	// pretty and bogus after balance leave the balance breaks.
	for _, decl := range []string{
		"text-wrap:balance;text-wrap:pretty}",
		"text-wrap:balance;text-wrap:bogus}",
		"text-wrap:balance;text-wrap:wrap nowrap balance}",
	} {
		got := lineBreakLines(t, twBalanceRules+";"+decl, body)
		twBalanceEqualLines(t, decl, got, balanced)
	}
}

// 98.5.1 force-end packing: when a word plus its closing punctuation
// overflows the line by no more than the punctuation advance, and the
// word would end the line, force-end keeps the word on the line with
// the mark hanging outside. Allow-end counts the mark at full
// advance during packing, so the word wraps whole. Control (none)
// wraps too. At 60pt the alpha+beta. pair overflows by less than the
// dot advance while nothing fits at 56pt, which pins the window.
func TestPrintHangingPunctuationForceEndPacking(t *testing.T) {
	t.Parallel()

	const base = "p{margin:0;width:60pt;font-size:12pt;line-height:16pt"

	const body = "<p>alpha beta. gamma delta</p>"

	wrapped := lineBreakLines(t, base+";hanging-punctuation:none}", body)
	twBalanceEqualLines(t, "none wraps the word", wrapped, []string{
		"alpha", "beta.", "gamma", "delta",
	})

	allowEnd := lineBreakLines(t, base+";hanging-punctuation:allow-end}", body)
	twBalanceEqualLines(t, "allow-end wraps the word", allowEnd, wrapped)

	forced := lineBreakLines(t, base+";hanging-punctuation:force-end}", body)
	twBalanceEqualLines(t, "force-end keeps the word hanging", forced, []string{
		"alpha beta.", "gamma", "delta",
	})

	// Malformed after force-end keeps the packing credit.
	bogus := lineBreakLines(t, base+";hanging-punctuation:force-end;hanging-punctuation:bogus}", body)
	twBalanceEqualLines(t, "force-end then bogus", bogus, forced)
}

// 98.5.12 leading trim: trim-all now trims the line-start side like
// trim-start and trim-both (half the leading fullwidth open mark
// advance, read back as the first run X). The trailing side keeps
// its existing trim-both/trim-all behavior (covered in
// blinkless_text_spacing_test.go).
func TestPrintTextSpacingTrimLeadingTrimAll(t *testing.T) {
	t.Parallel()

	const body = "<p>「hello</p>"

	const base = "p{margin:0;font-size:16pt}"

	plain := firstLineX(t, spacingOps(t, base+"p{text-spacing-trim:space-all}", body))
	trimStart := firstLineX(t, spacingOps(t, base+"p{text-spacing-trim:trim-start}", body))

	if plain != 0 || trimStart >= -1 {
		t.Fatalf("trim-start X=%v plain=%v, want trim left of 0 by over 1pt", trimStart, plain)
	}

	for _, kw := range []string{"trim-all", "trim-both"} {
		got := firstLineX(t, spacingOps(t, base+"p{text-spacing-trim:"+kw+"}", body))
		if !nearX(got, trimStart, 0.1) {
			t.Errorf("text-spacing-trim:%s leading X=%v, want trim-start %v", kw, got, trimStart)
		}
	}

	// space-first keeps the leading space: no trim at the start.
	spaceFirst := firstLineX(t, spacingOps(t, base+"p{text-spacing-trim:space-first}", body))
	if !nearX(spaceFirst, plain, 0.1) {
		t.Errorf("text-spacing-trim:space-first X=%v, want plain %v", spaceFirst, plain)
	}

	// Malformed after trim-all keeps the leading trim.
	bogus := firstLineX(t, spacingOps(t, base+"p{text-spacing-trim:trim-all;text-spacing-trim:bogus}", body))
	if !nearX(bogus, trimStart, 0.1) {
		t.Errorf("trim-all then bogus X=%v, want trim-start %v", bogus, trimStart)
	}

	// Inherited: the trim hangs a leading mark in a child span too.
	child := firstLineX(t, spacingOps(t, "div{text-spacing-trim:trim-all}"+base,
		"<div><p>「hello</p></div>"))

	if !nearX(child, trimStart, 0.1) {
		t.Errorf("inherited trim-all X=%v, want trim-start %v", child, trimStart)
	}

	// Leading ideographic space under preserved whitespace: trim-all
	// hangs half its advance at the line start as well.
	const spaceBase = "p{margin:0;font-size:16pt;white-space:pre}"

	const spaceBody = "<p>　hello</p>"

	spacePlain := firstLineX(t, spacingOps(t, spaceBase+"p{text-spacing-trim:space-all}", spaceBody))
	spaceTrim := firstLineX(t, spacingOps(t, spaceBase+"p{text-spacing-trim:trim-all}", spaceBody))

	if !(spaceTrim < spacePlain-0.5) {
		t.Errorf("leading U+3000 trim-all X=%v plain=%v, want trim left by over 0.5pt", spaceTrim, spacePlain)
	}
}

// 98.4.8 line-break tiers on overflow splits of a token wider than
// the line. The bounded table in text_lines_tail.go forbids a chunk
// break before nonstarters (small kana) under strict/normal/auto but
// allows it under loose, and forbids a break before closing
// punctuation under every tier. Anywhere stays unconditional.
func TestPrintLineBreakTiersTail(t *testing.T) {
	t.Parallel()

	// Anywhere-arm regression: fills line 1 with the token start,
	// exactly as before this batch (wordBreakOf breakAll arm).
	const base = "p{margin:0;width:60pt;font-size:12pt;"

	const latin = "<p>hello abcdefgh</p>"

	anywhere := lineBreakLines(t, base+"line-break:anywhere}", latin)
	if len(anywhere) < 2 || !strings.HasPrefix(anywhere[0], "hello abc") {
		t.Fatalf("line-break:anywhere %q, want line 1 filled with token start", anywhere)
	}

	// Kana run on the system CJK fallback face and advance a full 12pt at
	// 12pt, so a 96pt line holds eight kana. Extracted CJK text reads
	// back as one placeholder rune per glyph, so assertions count
	// runes per chunk instead of comparing glyphs. Each body puts
	// the mark under test at position 9, the first glyph of chunk 2
	// when the break lands after eight kana.
	const kanaBase = "p{margin:0;width:96pt;font-size:12pt;line-height:16pt"

	firstChunk := func(rules, body string) int {
		t.Helper()

		lines := lineBreakLines(t, rules, body)
		if len(lines) < 2 {
			t.Fatalf("lines %q, want an overflow split into at least 2 chunks", lines)
		}

		// The system CJK face is a Type0 Identity font: each glyph reads
		// back as two runes (code 0x3042 -> "0B"), so halve the count.
		return len([]rune(lines[0])) / 2
	}

	// Small kana (nonstarter): loose and anywhere let it start
	// chunk 2 (eight kana on line 1); normal, strict and auto break
	// one earlier (seven).
	const smallBody = "<p>ああああああああぁああああ</p>"

	for kw, want := range map[string]int{
		"loose": 8, "anywhere": 8, "normal": 7, "strict": 7, "auto": 7,
	} {
		if got := firstChunk(kanaBase+";line-break:"+kw+"}", smallBody); got != want {
			t.Errorf("small-kana line-break:%s first chunk %d, want %d", kw, got, want)
		}
	}

	// Prolonged sound mark: only strict forbids the break before it.
	const prolongedBody = "<p>ああああああああーああああ</p>"

	for kw, want := range map[string]int{
		"strict": 7, "normal": 8, "loose": 8, "anywhere": 8, "auto": 8,
	} {
		if got := firstChunk(kanaBase+";line-break:"+kw+"}", prolongedBody); got != want {
			t.Errorf("prolonged line-break:%s first chunk %d, want %d", kw, got, want)
		}
	}

	// Closing punctuation: every tier forbids starting a chunk with
	// the full stop (seven), while anywhere fills the line (eight).
	const closeBody = "<p>ああああああああ。ああああ</p>"

	for kw, want := range map[string]int{
		"strict": 7, "normal": 7, "loose": 7, "auto": 7, "anywhere": 8,
	} {
		if got := firstChunk(kanaBase+";line-break:"+kw+"}", closeBody); got != want {
			t.Errorf("close-punct line-break:%s first chunk %d, want %d", kw, got, want)
		}
	}

	// Malformed after loose keeps the loose small-kana break.
	looseLines := lineBreakLines(t, kanaBase+";line-break:loose}", smallBody)
	bogus := lineBreakLines(t, kanaBase+";line-break:loose;line-break:bogus}", smallBody)
	twBalanceEqualLines(t, "loose then bogus", bogus, looseLines)
}

var fadeAlphaPattern = regexp.MustCompile(`/ca ([0-9.]+)`)

// fadeAlphas extracts the distinct non-opaque constant alpha values
// the PDF ExtGState resources carry, sorted ascending.
func fadeAlphas(t *testing.T, raw []byte) []float64 {
	t.Helper()

	seen := map[float64]bool{}

	for _, match := range fadeAlphaPattern.FindAllStringSubmatch(string(raw), -1) {
		value, err := strconv.ParseFloat(match[1], 64)
		if err != nil {
			continue
		}

		if value > 0 && value < 1 {
			seen[value] = true
		}
	}

	values := make([]float64, 0, len(seen))

	for value := range seen {
		values = append(values, value)
	}

	sort.Float64s(values)

	return values
}

// 98.4.13 text-overflow fade: the overflowing nowrap line truncates
// at the box edge with no marker, and the glyphs inside the last em
// paint with a decreasing constant-alpha ramp (/CA /ca ExtGState
// entries in the PDF). Ellipsis keeps its marker; clip (and a bogus
// value alone) keep the full overflowing text.
func TestPrintTextOverflowFadeTail(t *testing.T) {
	t.Parallel()

	const wrap = "p{margin:0;width:90pt;font-size:12pt;white-space:nowrap;overflow:hidden;"

	const body = "<p>ellipsis truncation line that is far too long</p>"

	const fullText = "ellipsis truncation line that is far too long"

	fadedRaw := spacingPDF(t, wrap+"text-overflow:fade}", body)
	faded := lineBreakLines(t, wrap+"text-overflow:fade}", body)

	if len(faded) != 1 {
		t.Fatalf("fade lines %q, want one nowrap line", faded)
	}

	if strings.HasSuffix(faded[0], "...") {
		t.Fatalf("fade %q carries the ellipsis marker", faded)
	}

	if faded[0] == fullText || !strings.HasPrefix(fullText, faded[0]) {
		t.Fatalf("fade %q, want a proper prefix of the full text (truncated at the edge)", faded)
	}

	alphas := fadeAlphas(t, fadedRaw)
	t.Logf("fade alphas %v", alphas)

	if len(alphas) < 3 {
		t.Fatalf("fade alphas %v, want a ramp of at least three distinct values below 1", alphas)
	}

	if alphas[0] <= 0 || math.Abs(alphas[len(alphas)-1]-alphas[0]) < 0.3 {
		t.Errorf("fade alphas %v, want a spread of at least 0.3 across the zone", alphas)
	}

	textOverflowFadeCheckOrder(t, wrap, body, fullText, faded)
}

// textOverflowFadeCheckOrder pins declaration order against fade:
// ellipsis after fade wins, malformed after fade keeps the ramp,
// bogus alone clips, and fitting text paints with no ramp.
func textOverflowFadeCheckOrder(t *testing.T, wrap, body, fullText string, faded []string) {
	t.Helper()

	// Ellipsis after fade wins as the later valid declaration, and
	// fade after ellipsis does the same in reverse order.
	ellipsis := lineBreakLines(t, wrap+"text-overflow:fade;text-overflow:ellipsis}", body)
	if len(ellipsis) != 1 || !strings.HasSuffix(ellipsis[0], "...") {
		t.Errorf("fade then ellipsis %q, want ellipsis marker", ellipsis)
	}

	// Malformed after fade keeps the fade truncation and ramp.
	bogusRaw := spacingPDF(t, wrap+"text-overflow:fade;text-overflow:bogus}", body)
	bogus := lineBreakLines(t, wrap+"text-overflow:fade;text-overflow:bogus}", body)
	twBalanceEqualLines(t, "fade then bogus", bogus, faded)

	if got := fadeAlphas(t, bogusRaw); len(got) < 3 {
		t.Errorf("fade then bogus alphas %v, want the ramp preserved", got)
	}

	// Bogus alone leaves the initial clip behavior: full text.
	bogusOnly := lineBreakLines(t, wrap+"text-overflow:bogus}", body)
	if len(bogusOnly) != 1 || bogusOnly[0] != fullText {
		t.Errorf("bogus alone %q, want full clip text", bogusOnly)
	}

	// Fitting text under fade paints normally with no alpha ramp.
	shortRaw := spacingPDF(t, wrap+"text-overflow:fade}", "<p>short</p>")
	if got := fadeAlphas(t, shortRaw); len(got) != 0 {
		t.Errorf("fitting fade alphas %v, want none", got)
	}
}
