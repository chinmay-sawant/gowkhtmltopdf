package convert

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 98.5 spacing and alignment evidence. Each case compares a control
// document against the same document with one declaration changed, and reads
// glyph origins back from the PDF with pdf.ParsePageOps. Widths come from a
// trailing probe span: its X origin is the layout advance of the line content
// before it. Text-transform cases read extracted text with pdf.ParseSemantic.

func spacingPDF(t *testing.T, rules, body string) []byte {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`
	req, _ := newCommand(t, source, "")
	req.Global.Background = false
	req.Global.SmartShrinking = false

	return runPDF(t, req)
}

func spacingOps(t *testing.T, rules, body string) *pdf.PageOps {
	t.Helper()

	ops, err := pdf.ParsePageOps(spacingPDF(t, rules, body))
	if err != nil {
		t.Fatal(err)
	}

	if ops.Pages != 1 {
		t.Fatalf("expected one page, got %d", ops.Pages)
	}

	return ops
}

const probeSpan = `<span>Zz</span>`

// probeRules paint the probe span red so it never coalesces with the run
// before it; its X is then the measured advance of that run.
const probeRules = "span{color:red}"

// probeX returns the X origin of the trailing probe span.
func probeX(t *testing.T, rules, body string) float64 {
	t.Helper()

	for _, run := range spacingOps(t, rules, body).Texts {
		if run.Text == "Zz" {
			return run.X
		}
	}

	t.Fatalf("no probe run for %q / %q", rules, body)

	return 0
}

// lineRuns groups text runs by baseline in paint order.
func lineRuns(ops *pdf.PageOps) [][]pdf.TextRun {
	var lines [][]pdf.TextRun

	for _, run := range ops.Texts {
		if len(lines) == 0 || math.Abs(run.Y-lines[len(lines)-1][0].Y) > 1 {
			lines = append(lines, nil)
		}

		last := len(lines) - 1
		lines[last] = append(lines[last], run)
	}

	return lines
}

func firstLineX(t *testing.T, ops *pdf.PageOps) float64 {
	t.Helper()

	if len(ops.Texts) == 0 {
		t.Fatal("no text runs")
	}

	return ops.Texts[0].X
}

func nearX(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// spanWords wraps each word in its own span, alternating color so adjacent
// words never coalesce into one run. Justify compares word origins directly.
func spanWords(words []string) string {
	var b strings.Builder

	for i, word := range words {
		if i%2 == 1 {
			b.WriteString(`<span style="color:red">`)
		} else {
			b.WriteString(`<span>`)
		}

		b.WriteString(word)
		b.WriteString(" </span>")
	}

	return b.String()
}

func justifyWordList() []string {
	return []string{
		"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf",
		"hotel", "india", "juliet", "kilo", "lorem", "ipsum",
	}
}

// 98.5.2 letter-spacing. Consumer: measureTextFace adds LetterSpacing once
// per rune (internal/layout/inline_paint.go:1520).
func TestPrintTextSpacingLetterSpacing(t *testing.T) {
	t.Parallel()

	const body = "<p>hello" + probeSpan + "</p>"

	const base = "p{margin:0;font-size:12pt;white-space:nowrap}" + probeRules

	plain := probeX(t, base, body)
	wide := probeX(t, base+"p{letter-spacing:3pt}", body)

	// 5 runes at 3pt each.
	if delta := wide - plain; !nearX(delta, 15, 0.1) {
		t.Errorf("letter-spacing:3pt delta = %v, want 15", delta)
	}

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogus := probeX(t, base+"p{letter-spacing:3pt;letter-spacing:bogus}", body)

		if !nearX(bogus, wide, 0.1) {
			t.Errorf("letter-spacing bogus X=%v, want wide %v", bogus, wide)
		}
	})
}

// 98.5.15 word-spacing. Consumer: measureTextFace adds WordSpacing once per
// space (internal/layout/inline_paint.go:1524).
func TestPrintTextSpacingWordSpacing(t *testing.T) {
	t.Parallel()

	const body = "<p>hello world" + probeSpan + "</p>"

	const base = "p{margin:0;font-size:12pt;white-space:nowrap}" + probeRules

	plain := probeX(t, base, body)
	wide := probeX(t, base+"p{word-spacing:4pt}", body)

	if delta := wide - plain; !nearX(delta, 4, 0.1) {
		t.Errorf("word-spacing:4pt one-space delta = %v, want 4", delta)
	}

	reset := probeX(t, base+"p{word-spacing:4pt;word-spacing:normal}", body)
	if !nearX(reset, plain, 0.1) {
		t.Errorf("word-spacing:normal X=%v, want plain %v", reset, plain)
	}

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogus := probeX(t, base+"p{word-spacing:4pt;word-spacing:bogus}", body)

		if !nearX(bogus, wide, 0.1) {
			t.Errorf("word-spacing bogus X=%v, want wide %v", bogus, wide)
		}
	})
}

// 98.5.3 tab-size. Consumer: tabStopAdvance and the tab arm of
// measureRuneFace (internal/layout/inline_paint.go:1585,1616).
func TestPrintTextSpacingTabSize(t *testing.T) {
	t.Parallel()

	const base = "pre{margin:0;font-size:12pt;white-space:pre}" + probeRules

	t.Run("tab advances by tab-size", func(t *testing.T) {
		t.Parallel()
		spaceW := probeX(t, base, "<pre>a b"+probeSpan+"</pre>") -
			probeX(t, base, "<pre>ab"+probeSpan+"</pre>")

		tab2 := probeX(t, base+"pre{tab-size:2}", "<pre>a\tb"+probeSpan+"</pre>")
		tab8 := probeX(t, base+"pre{tab-size:8}", "<pre>a\tb"+probeSpan+"</pre>")
		tabLen := probeX(t, base+"pre{tab-size:24pt}", "<pre>a\tb"+probeSpan+"</pre>")

		if delta := tab8 - tab2; !nearX(delta, 6*spaceW, 0.6) {
			t.Errorf("tab-size 8 vs 2 delta = %v, want 6*spaceW=%v", delta, 6*spaceW)
		}

		if delta := tabLen - tab2; !nearX(delta, 24-2*spaceW, 0.6) {
			t.Errorf("tab-size:24pt vs tab-size:2 delta = %v, want %v", delta, 24-2*spaceW)
		}
	})

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		want := probeX(t, base+"pre{tab-size:2}", "<pre>a\tb"+probeSpan+"</pre>")
		bogus := probeX(t, base+"pre{tab-size:2;tab-size:bogus}", "<pre>a\tb"+probeSpan+"</pre>")

		if !nearX(bogus, want, 0.1) {
			t.Errorf("tab-size bogus X=%v, want tab-size:2 %v", bogus, want)
		}
	})
}

// 98.5.4 text-align. Consumer: emitLine + lineOriginAndGap
// (internal/layout/inline.go:966,1294); justify gap from justifyGapOf
// (internal/layout/inline.go:1317).
func TestPrintTextSpacingTextAlign(t *testing.T) {
	t.Parallel()

	const body = "<p>hello</p>"

	const base = "p{margin:0;width:200pt;font-size:12pt}"

	left := firstLineX(t, spacingOps(t, base+"p{text-align:left}", body))
	center := firstLineX(t, spacingOps(t, base+"p{text-align:center}", body))
	right := firstLineX(t, spacingOps(t, base+"p{text-align:right}", body))

	if left != 0 || !nearX(center, right/2, 0.6) || right <= 100 {
		t.Errorf("align origins left=%v center=%v right=%v, want 0, right/2, >100", left, center, right)
	}

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogus := firstLineX(t, spacingOps(t, base+"p{text-align:center;text-align:bogus}", body))

		if !nearX(bogus, center, 0.1) {
			t.Errorf("text-align bogus X=%v, want center %v", bogus, center)
		}
	})

	// Justify stretches a wrapped (non-last) first line: each word after the
	// first sits further right than in the left-aligned twin at width 220pt.
	const jbase = "p{margin:0;width:220pt;font-size:12pt}"

	jbody := "<p>" + spanWords(justifyWordList()) + "</p>"

	leftLine := lineRuns(spacingOps(t, jbase+"p{text-align:left}", jbody))[0]
	justLine := lineRuns(spacingOps(t, jbase+"p{text-align:justify}", jbody))[0]

	if len(leftLine) < 2 || len(justLine) != len(leftLine) {
		t.Fatalf("first line runs left=%d justified=%d, want equal word runs", len(leftLine), len(justLine))
	}

	if got := justLine[1].X - leftLine[1].X; got < 0.5 {
		t.Errorf("justify gap after first word = %v, want >0.5", got)
	}

	if got := justLine[2].X - leftLine[2].X; got < 1 {
		t.Errorf("justify gap after second word = %v, want >1 (accumulates)", got)
	}
}

// 98.5.5 text-align-all. Handler maps the value onto TextAlign and
// TextAlignLast (internal/layout/style_text_props.go:16).
func TestPrintTextSpacingTextAlignAll(t *testing.T) {
	t.Parallel()

	const body = "<p>hello</p>"

	const base = "p{margin:0;width:200pt;font-size:12pt}"

	center := firstLineX(t, spacingOps(t, base+"p{text-align:center}", body))
	all := firstLineX(t, spacingOps(t, base+"p{text-align-all:center}", body))

	if !nearX(all, center, 0.1) || all == 0 {
		t.Errorf("text-align-all:center X=%v, want text-align center %v", all, center)
	}

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogus := firstLineX(t, spacingOps(t, base+"p{text-align-all:center;text-align-all:bogus}", body))

		if !nearX(bogus, all, 0.1) {
			t.Errorf("text-align-all bogus X=%v, want %v", bogus, all)
		}
	})
}

// 98.5.6 text-align-last. Consumer: emitLine last-line override
// (internal/layout/inline.go:971).
func TestPrintTextSpacingTextAlignLast(t *testing.T) {
	t.Parallel()

	const prose = "The quick brown fox jumps over the lazy dog"

	const body = "<p>" + prose + "</p>"

	const base = "p{margin:0;width:112.5pt;font-size:12pt;text-align:left}"

	control := lineRuns(spacingOps(t, base, body))
	changed := lineRuns(spacingOps(t, base+"p{text-align-last:center}", body))

	if len(control) < 2 || len(changed) != len(control) {
		t.Fatalf("want >=2 matching lines, control=%d changed=%d", len(control), len(changed))
	}

	if !nearX(changed[0][0].X, control[0][0].X, 0.1) {
		t.Errorf("first line moved: %v -> %v", control[0][0].X, changed[0][0].X)
	}

	lastC := control[len(control)-1][0].X
	lastCh := changed[len(changed)-1][0].X

	if lastCh <= lastC+1 {
		t.Errorf("last line did not center: %v -> %v", lastC, lastCh)
	}

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogus := lineRuns(spacingOps(t, base+"p{text-align-last:center;text-align-last:bogus}", body))

		if len(bogus) != len(changed) || !nearX(bogus[len(bogus)-1][0].X, lastCh, 0.1) {
			t.Errorf("text-align-last bogus clobbered centered last line")
		}
	})
}

// 98.5.7 text-autospace. Consumer: textAutospaceGap
// (internal/layout/inline_text_spacing.go:20); gap is 0.125em per
// ideograph/alpha boundary.
func TestPrintTextSpacingTextAutospace(t *testing.T) {
	t.Parallel()

	const body = "<p>漢A" + probeSpan + "</p>"

	const base = "p{margin:0;font-size:16pt;white-space:nowrap}" + probeRules

	plain := probeX(t, base+"p{text-autospace:no-autospace}", body)
	spaced := probeX(t, base+"p{text-autospace:ideograph-alpha}", body)

	if delta := spaced - plain; !nearX(delta, 2, 0.6) {
		t.Errorf("ideograph-alpha delta = %v, want 2 (0.125em at 16pt)", delta)
	}

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogus := probeX(t, base+"p{text-autospace:ideograph-alpha;text-autospace:bogus}", body)

		if !nearX(bogus, spaced, 0.1) {
			t.Errorf("text-autospace bogus X=%v, want spaced %v", bogus, spaced)
		}
	})

	kid := probeX(t, "div{text-autospace:ideograph-alpha}"+base, "<div><p>漢A"+probeSpan+"</p></div>")
	if delta := kid - plain; !nearX(delta, 2, 0.6) {
		t.Errorf("inherited ideograph-alpha delta = %v, want 2", delta)
	}
}

// 98.5.8 text-group-align. Consumer: resolveTextGroupAlign
// (internal/layout/inline_text_spacing.go:131) via emitLine.
func TestPrintTextSpacingTextGroupAlign(t *testing.T) {
	t.Parallel()

	const body = "<p>Hi</p>"

	const base = "p{margin:0;width:200pt;font-size:12pt}"

	center := firstLineX(t, spacingOps(t, base+"p{text-align:center}", body))
	groupC := firstLineX(t, spacingOps(t, base+"p{text-group-align:center}", body))
	right := firstLineX(t, spacingOps(t, base+"p{text-align:right}", body))
	groupE := firstLineX(t, spacingOps(t, base+"p{text-group-align:end}", body))

	if !nearX(groupC, center, 0.1) {
		t.Errorf("text-group-align:center X=%v, want center %v", groupC, center)
	}

	if !nearX(groupE, right, 0.1) {
		t.Errorf("text-group-align:end X=%v, want right %v", groupE, right)
	}

	// Group align only applies where text-align left the line at start.
	groupOver := firstLineX(t, spacingOps(t, base+"p{text-align:right;text-group-align:center}", body))
	if !nearX(groupOver, right, 0.1) {
		t.Errorf("explicit text-align should win: X=%v, want right %v", groupOver, right)
	}

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogus := firstLineX(t, spacingOps(t, base+"p{text-group-align:center;text-group-align:bogus}", body))

		if !nearX(bogus, groupC, 0.1) {
			t.Errorf("text-group-align bogus X=%v, want %v", bogus, groupC)
		}
	})
}

// 98.5.9 text-indent. Consumer: first-line indent in inline collection
// (internal/layout/inline.go:219).
func TestPrintTextSpacingTextIndent(t *testing.T) {
	t.Parallel()

	const body = "<p>hello<br>world</p>"

	const base = "p{margin:0;font-size:12pt}"

	control := lineRuns(spacingOps(t, base, body))
	indented := lineRuns(spacingOps(t, base+"p{text-indent:24pt}", body))

	if len(control) != 2 || len(indented) != 2 {
		t.Fatalf("want 2 lines, control=%d indented=%d", len(control), len(indented))
	}

	if !nearX(indented[0][0].X, 24, 0.1) {
		t.Errorf("first line X=%v, want indent 24", indented[0][0].X)
	}

	if !nearX(control[0][0].X, 0, 0.1) || !nearX(control[1][0].X, 0, 0.1) {
		t.Errorf("control lines X=%v,%v, want 0,0", control[0][0].X, control[1][0].X)
	}

	t.Run("second line back to edge", func(t *testing.T) {
		t.Parallel()

		if !nearX(indented[1][0].X, 0, 0.1) {
			t.Errorf("second line X=%v, want 0 (indent is first-line only)", indented[1][0].X)
		}
	})

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogus := lineRuns(spacingOps(t, base+"p{text-indent:24pt;text-indent:bogus}", body))

		if len(bogus) != 2 || !nearX(bogus[0][0].X, 24, 0.1) {
			t.Errorf("text-indent bogus clobbered winner: lines=%v", bogus)
		}
	})
}

func spacingCheckTrailingTrim(t *testing.T) {
	t.Helper()

	// textSpacingTrimTrailing (inline_text_spacing.go) hangs a
	// trailing fullwidth closing mark by half its advance. On a
	// right-aligned line the mark's origin moves right by that
	// half advance: trim-both trims the end, trim-start does not.
	const trailBase = "p{margin:0;width:120pt;font-size:16pt;text-align:right}"

	const trailBody = `<p>hello<span style="color:red">」</span></p>`

	closeX := func(rules string) float64 {
		t.Helper()

		// The fullwidth mark may not extract back to U+300D, so
		// take the last run of the line (the red span) by place.
		lines := lineRuns(spacingOps(t, rules, trailBody))
		if len(lines) != 1 || len(lines[0]) == 0 {
			t.Fatalf("want one line with runs for %q, got %v", rules, lines)
		}

		return lines[0][len(lines[0])-1].X
	}

	control := closeX(trailBase + "p{text-spacing-trim:space-all}")
	trimmed := closeX(trailBase + "p{text-spacing-trim:trim-both}")
	startOnly := closeX(trailBase + "p{text-spacing-trim:trim-start}")

	adv := 120 - control
	if adv <= 1 {
		t.Fatalf("control closing mark X=%v, want a fullwidth advance inside 120pt", control)
	}

	if delta := trimmed - control; !nearX(delta, adv/2, 1.5) {
		t.Errorf("trim-both trailing delta = %v, want half advance %v", delta, adv/2)
	}

	if !nearX(startOnly, control, 0.1) {
		t.Errorf("trim-start should not trim the end: X=%v, want control %v", startOnly, control)
	}

	bogus := closeX(trailBase + "p{text-spacing-trim:trim-both;text-spacing-trim:bogus}")
	if !nearX(bogus, trimmed, 0.1) {
		t.Errorf("text-spacing-trim bogus X=%v, want trim-both %v", bogus, trimmed)
	}
}

// 98.5.12 text-spacing-trim. Consumer: textSpacingTrimLeading
// (internal/layout/inline_text_spacing.go:96) hangs leading fullwidth open
// punctuation by half its advance.
func TestPrintTextSpacingTextSpacingTrim(t *testing.T) {
	t.Parallel()

	const body = "<p>「hello</p>"

	const base = "p{margin:0;font-size:16pt}"

	plain := firstLineX(t, spacingOps(t, base+"p{text-spacing-trim:space-all}", body))
	trim := firstLineX(t, spacingOps(t, base+"p{text-spacing-trim:trim-start}", body))

	if plain != 0 || trim >= -1 {
		t.Errorf("trim-start X=%v plain=%v, want trim left of 0", trim, plain)
	}

	both := firstLineX(t, spacingOps(t, base+"p{text-spacing-trim:trim-both}", body))
	if !nearX(both, trim, 0.1) {
		t.Errorf("trim-both leading X=%v, want trim-start %v", both, trim)
	}

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogus := firstLineX(t, spacingOps(t, base+"p{text-spacing-trim:trim-start;text-spacing-trim:bogus}", body))

		if !nearX(bogus, trim, 0.1) {
			t.Errorf("text-spacing-trim bogus X=%v, want trim-start %v", bogus, trim)
		}
	})

	t.Run("trailing trim", func(t *testing.T) {
		t.Parallel()

		spacingCheckTrailingTrim(t)
	})
}

// 98.5.11 text-spacing. Handler mirrors trim keywords onto TextSpacingTrim
// (internal/layout/style_text_spacing_props.go:45), which the trim consumer
// above reads. Values without a trim keyword keep the previous trim.
func TestPrintTextSpacingTextSpacing(t *testing.T) {
	t.Parallel()

	const body = "<p>「hello</p>"

	const base = "p{margin:0;font-size:16pt}"

	viaTrim := firstLineX(t, spacingOps(t, base+"p{text-spacing-trim:trim-start}", body))
	viaShort := firstLineX(t, spacingOps(t, base+"p{text-spacing:trim-start}", body))

	if !nearX(viaShort, viaTrim, 0.1) || viaShort >= -1 {
		t.Errorf("text-spacing:trim-start X=%v, want trim-start %v", viaShort, viaTrim)
	}

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogus := firstLineX(t, spacingOps(t, base+"p{text-spacing:trim-start;text-spacing:bogus}", body))

		if !nearX(bogus, viaShort, 0.1) {
			t.Errorf("text-spacing bogus X=%v, want trim-start %v", bogus, viaShort)
		}
	})
}

func spacingCheckHangingTrailing(t *testing.T) {
	t.Helper()

	// hangingPunctuationTrailingWidth (inline_hyphenation.go)
	// subtracts the trailing mark advance from the aligned
	// width. On a right-aligned line the closing quote in its
	// own span then starts where the line used to end.
	const trailBase = "p{margin:0;width:120pt;font-size:14pt;text-align:right}"

	const trailBody = `<p>Hi<span style="color:red">"</span></p>`

	quoteX := func(rules string) float64 {
		t.Helper()

		for _, run := range spacingOps(t, rules, trailBody).Texts {
			if run.Text == `"` {
				return run.X
			}
		}

		t.Fatalf("no quote run for %q", rules)

		return 0
	}

	control := quoteX(trailBase + "p{hanging-punctuation:none}")
	adv := 120 - control

	if adv <= 0.5 {
		t.Fatalf("control quote X=%v, want quote advance inside 120pt", control)
	}

	for _, kw := range []string{"last", "allow-end", "force-end"} {
		got := quoteX(trailBase + "p{hanging-punctuation:" + kw + "}")
		if delta := got - control; !nearX(delta, adv, 0.6) {
			t.Errorf("hanging-punctuation:%s delta = %v, want quote advance %v", kw, delta, adv)
		}
	}

	firstOnly := quoteX(trailBase + "p{hanging-punctuation:first}")
	if !nearX(firstOnly, control, 0.1) {
		t.Errorf("hanging-punctuation:first should not hang the end: X=%v, want control %v", firstOnly, control)
	}

	bogus := quoteX(trailBase + "p{hanging-punctuation:last;hanging-punctuation:bogus}")
	if delta := bogus - control; !nearX(delta, adv, 0.6) {
		t.Errorf("hanging-punctuation bogus delta = %v, want last preserved %v", delta, adv)
	}
}

// 98.5.1 hanging-punctuation. Consumer: hangingPunctuationFirstWidth for the
// `first` keyword (internal/layout/inline_hyphenation.go:220) via emitLine.
func TestPrintTextSpacingHangingPunctuation(t *testing.T) {
	t.Parallel()

	const body = `<p>"Hi</p>`

	const base = "p{margin:0;width:120pt;font-size:14pt}"

	plain := firstLineX(t, spacingOps(t, base+"p{hanging-punctuation:none}", body))
	hang := firstLineX(t, spacingOps(t, base+"p{hanging-punctuation:first}", body))

	if plain != 0 || hang >= -0.5 {
		t.Errorf("hanging first X=%v plain=%v, want first left of 0", hang, plain)
	}

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogus := firstLineX(t, spacingOps(t, base+"p{hanging-punctuation:first;hanging-punctuation:bogus}", body))

		if !nearX(bogus, hang, 0.1) {
			t.Errorf("hanging-punctuation bogus X=%v, want first %v", bogus, hang)
		}
	})

	t.Run("last and allow-end", func(t *testing.T) {
		t.Parallel()

		spacingCheckHangingTrailing(t)
	})
}

// 98.5.13 text-transform. Consumer: transformInlineText
// (internal/layout/inline_collect.go:873) in measure and paint.
func TestPrintTextSpacingTextTransform(t *testing.T) {
	t.Parallel()

	const base = "p{margin:0;font-size:12pt}"

	cases := []struct {
		decl, body, want string
	}{
		{"text-transform:uppercase", "<p>hello</p>", "HELLO"},
		{"text-transform:lowercase", "<p>HeLLo</p>", "hello"},
		{"text-transform:capitalize", "<p>hello world</p>", "Hello World"},
		{"text-transform:none", "<p>Hello</p>", "Hello"},
	}

	for _, tc := range cases {
		doc, err := pdf.ParseSemantic(spacingPDF(t, base+"p{"+tc.decl+"}", tc.body))
		if err != nil {
			t.Fatal(err)
		}

		if got := doc.DocumentText(); !strings.Contains(got, tc.want) {
			t.Errorf("%s: extracted %q, want contains %q", tc.decl, got, tc.want)
		}
	}

	doc, err := pdf.ParseSemantic(spacingPDF(t, "div{text-transform:uppercase}"+base, "<div><p>hello</p></div>"))
	if err != nil {
		t.Fatal(err)
	}

	if got := doc.DocumentText(); !strings.Contains(got, "HELLO") {
		t.Errorf("inherited uppercase: extracted %q, want HELLO", got)
	}

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogusDoc, err := pdf.ParseSemantic(
			spacingPDF(t, base+"p{text-transform:uppercase;text-transform:bogus}", "<p>hello</p>"))

		if err != nil {
			t.Fatal(err)
		}

		if got := bogusDoc.DocumentText(); !strings.Contains(got, "HELLO") {
			t.Errorf("text-transform bogus extracted %q, want HELLO kept", got)
		}
	})
}

// 98.5.10 text-justify. Stored in ResolvedStyle.TextJustify
// (internal/layout/style_text_props.go:35) but no consumer reads it:
// justifyGapOf (internal/layout/inline.go:1317) never checks the field, so
// none/inter-word/inter-character all justify identically today.
func TestPrintTextSpacingTextJustify(t *testing.T) {
	t.Parallel()

	const jbase = "p{margin:0;width:220pt;font-size:12pt;text-align:justify}"

	words := spanWords(justifyWordList())
	def := lineRuns(spacingOps(t, jbase, "<p>"+words+"</p>"))[0]
	iw := lineRuns(spacingOps(t, jbase+"p{text-justify:inter-word}", "<p>"+words+"</p>"))[0]

	if len(def) < 2 || len(iw) != len(def) {
		t.Fatalf("first line runs default=%d inter-word=%d", len(def), len(iw))
	}

	// Default justification stretches (same evidence as text-align:justify).
	if got := def[2].X - iw[2].X; !nearX(got, 0, 0.1) {
		t.Errorf("inter-word should match default justify: word3 dx=%v", got)
	}

	t.Run("none disables justification", func(t *testing.T) {
		t.Parallel()
		left := lineRuns(spacingOps(t, "p{margin:0;width:220pt;font-size:12pt;text-align:left}", "<p>"+words+"</p>"))[0]
		none := lineRuns(spacingOps(t, jbase+"p{text-justify:none}", "<p>"+words+"</p>"))[0]

		if len(none) != len(left) || len(none) < 3 {
			t.Fatalf("first line runs none=%d left=%d", len(none), len(left))
		}

		if !nearX(none[2].X, left[2].X, 0.1) {
			t.Errorf("text-justify:none word3 X=%v, want left-aligned %v", none[2].X, left[2].X)
		}

		if def[2].X <= none[2].X+1 {
			t.Errorf("default justify word3 X=%v should sit right of none %v", def[2].X, none[2].X)
		}
	})

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogusLine := lineRuns(spacingOps(t, jbase+"p{text-justify:inter-word;text-justify:bogus}", "<p>"+words+"</p>"))[0]

		if len(bogusLine) != len(def) || !nearX(bogusLine[2].X, def[2].X, 0.1) {
			t.Errorf("text-justify bogus changed justified word origins")
		}
	})
}

func spacingCheckSeparatorBesideBreak(t *testing.T) {
	t.Helper()

	// guardWordSpaceItems (inline_text_spacing.go) keeps an edge
	// separator against a forced break as U+200B instead of
	// expanding it. Right alignment makes the kept width
	// observable: the guarded first line starts where the none
	// twin starts, one space width right of an expanded line.
	const edgeBase = "p{margin:0;width:120pt;font-size:16pt;white-space:nowrap;text-align:right}"

	const edgeBody = "<p>A\u200b<br>B</p>"

	firstLine := func(rules, body string) (string, float64) {
		t.Helper()

		lines := lineRuns(spacingOps(t, rules, body))
		if len(lines) != 2 {
			t.Fatalf("want 2 lines, got %d for %q / %q", len(lines), rules, body)
		}

		var text strings.Builder

		for _, run := range lines[0] {
			text.WriteString(run.Text)
		}

		return text.String(), lines[0][0].X
	}

	spaceText, guardX := firstLine(edgeBase+"p{word-space-transform:space}", edgeBody)
	noneText, noneX := firstLine(edgeBase+"p{word-space-transform:none}", edgeBody)

	if spaceText == "A " {
		t.Errorf("guarded first line text %q expanded the edge separator", spaceText)
	}

	if noneText != "A\u200b" {
		t.Logf("none twin first line %q (extraction may drop U+200B)", noneText)
	}

	if !nearX(guardX, noneX, 0.6) {
		t.Errorf("guarded first line X=%v, want none twin %v (separator kept, not expanded)", guardX, noneX)
	}

	// Lead edge after a break: U+200B extraction is unreliable
	// (see the none twin above), so compare the second line
	// start against the none twin on a right-aligned line. An
	// expanded separator would sit one space width left of it.
	leadX := func(rules string) float64 {
		t.Helper()

		lines := lineRuns(spacingOps(t, rules, "<p>A<br>\u200bB</p>"))
		if len(lines) != 2 {
			t.Fatalf("lead edge lines = %d, want 2 for %q", len(lines), rules)
		}

		return lines[1][0].X
	}

	leadGuardX := leadX(edgeBase + "p{word-space-transform:space}")
	leadNoneX := leadX(edgeBase + "p{word-space-transform:none}")

	if !nearX(leadGuardX, leadNoneX, 0.6) {
		t.Errorf("lead edge second line X=%v, want none twin %v (separator kept)", leadGuardX, leadNoneX)
	}
}

func spacingCheckSpaceText(t *testing.T, got, what, want string) {
	t.Helper()

	if !strings.ContainsRune(got, ' ') || strings.ContainsRune(got, '\u200b') {
		t.Errorf("%s text = %q, want %s", what, got, want)
	}
}

func spacingWordSpaceProbe(t *testing.T, base, zwspBody string, joined func(string, string) string) float64 {
	t.Helper()

	spaceW := probeX(t, base, "<p>A B"+probeSpan+"</p>") -
		probeX(t, base, "<p>AB"+probeSpan+"</p>")

	noneX := probeX(t, base+"p{word-space-transform:none}", zwspBody)
	spaceX := probeX(t, base+"p{word-space-transform:space}", zwspBody)
	ideoX := probeX(t, base+"p{word-space-transform:ideographic-space}", zwspBody)

	if delta := spaceX - noneX; !nearX(delta, spaceW, 0.6) {
		t.Errorf("word-space-transform:space delta = %v, want one space width %v", delta, spaceW)
	}

	spacingCheckSpaceText(t, joined(base+"p{word-space-transform:space}", zwspBody), "space", "U+0020 and no U+200B")

	if ideoX <= noneX+spaceW {
		t.Errorf("ideographic-space probe X=%v, want wider than space probe %v", ideoX, spaceX)
	}

	// Extraction caveat: in this font/extractor the ideographic space reads
	// back as U+0020 ("A BZz"), so the discriminating evidence for this
	// keyword is the wider probe above plus no surviving U+200B.
	// Blinkless borrows an installed CJK face for U+3000 when the primary
	// face lacks it (layout_faces.go registryGlyphFallback). That face is a
	// Type0 Identity font, whose 2-byte glyph code 0x3000 the raw run decoder
	// reads back as "0" plus NUL, not as U+0020. The text must still hold no
	// U+200B and must have grown the line by the wide-space advance (above).
	if got := joined(base+"p{word-space-transform:ideographic-space}", zwspBody); strings.ContainsRune(got, '\u200b') ||
		!(strings.ContainsRune(got, ' ') || strings.Contains(got, "A0\x00B")) {
		t.Errorf("ideographic-space text = %q, want a space or the Identity-coded U+3000 and no U+200B", got)
	}

	// wbr behaves like the zero-width separator under space.
	const wbrBody = "<p>A<wbr>B" + probeSpan + "</p>"

	wbrNone := probeX(t, base+"p{word-space-transform:none}", wbrBody)
	wbrSpace := probeX(t, base+"p{word-space-transform:space}", wbrBody)

	if delta := wbrSpace - wbrNone; !nearX(delta, spaceW, 0.6) {
		t.Errorf("wbr under space delta = %v, want one space width %v", delta, spaceW)
	}

	return spaceX
}

// 98.5.14 word-space-transform. Consumer: transformWordSpaceText in textItem
// (internal/layout/inline_word_space.go, inline_collect.go) plus collectWbr.
// Known subset gap: a separator at a text edge against a forced break still
// expands (upstream wordSpaceKept guard not ported), so this row is Partial.
func TestPrintTextSpacingWordSpaceTransform(t *testing.T) {
	t.Parallel()

	const base = "p{margin:0;font-size:16pt;white-space:nowrap}" + probeRules

	const zwspBody = "<p>A\u200bB" + probeSpan + "</p>"

	joined := func(rules, body string) string {
		var b strings.Builder

		for _, run := range spacingOps(t, rules, body).Texts {
			b.WriteString(run.Text)
		}

		return b.String()
	}

	spaceX := spacingWordSpaceProbe(t, base, zwspBody, joined)

	t.Run("malformed preserves winner", func(t *testing.T) {
		t.Parallel()
		bogus := probeX(t, base+"p{word-space-transform:space;word-space-transform:bogus}", zwspBody)

		if !nearX(bogus, spaceX, 0.1) {
			t.Errorf("word-space-transform bogus X=%v, want space %v", bogus, spaceX)
		}
	})

	t.Run("inherited", func(t *testing.T) {
		t.Parallel()
		kid := probeX(t, "div{word-space-transform:space}"+base, "<div><p>A\u200bB"+probeSpan+"</p></div>")

		if !nearX(kid, spaceX, 0.1) {
			t.Errorf("inherited space X=%v, want %v", kid, spaceX)
		}
	})

	t.Run("separator beside forced break stays", func(t *testing.T) {
		t.Parallel()

		spacingCheckSeparatorBesideBreak(t)
	})
}

// text-spacing-trim: normal closes up two adjacent fullwidth marks in the
// PDF as well: the probe after a 」「 pair sits half an em further left than
// under space-all, and the text-spacing shorthand gives the same result.
func TestPrintTextSpacingTrimNormalAdjacent(t *testing.T) {
	t.Parallel()

	const base = "p{margin:0;font-size:16pt}" + probeRules

	const body = `<p>「a」「b」` + probeSpan + `</p>`

	spaced := probeX(t, base+"p{text-spacing-trim:space-all}", body)
	normal := probeX(t, base+"p{text-spacing-trim:normal}", body)
	short := probeX(t, base+"p{text-spacing:normal}", body)

	if d := spaced - normal; math.Abs(d-8) > 0.5 {
		t.Errorf("normal trimmed %.2fpt, want about 8pt (half of 16pt)", d)
	}

	if math.Abs(short-normal) > 0.01 {
		t.Errorf("text-spacing:normal X=%.2f, want %.2f", short, normal)
	}
}
