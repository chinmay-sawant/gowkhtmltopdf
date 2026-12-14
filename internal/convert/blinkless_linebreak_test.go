package convert

import (
	"sort"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const lineBreakAlphaSpaced = "alpha   beta"

const lineBreakAlphaBeta = "alpha beta"

const lineBreakHelloWorld = "hello world"

const lineBreakWholeWord = "abcdefghij"

// lineBreakLines renders body with rules and returns the painted text runs
// grouped into lines in reading order. Runs on one line share a Y origin.
func lineBreakLines(t *testing.T, rules, body string) []string {
	t.Helper()

	ops := printBoxOps(t, rules, body, true)

	byY := map[int][]string{}

	var ys []int

	for _, run := range ops.Texts {
		y := int(run.Y + 0.5)
		if _, ok := byY[y]; !ok {
			ys = append(ys, y)
		}

		byY[y] = append(byY[y], run.Text)
	}

	sort.Sort(sort.Reverse(sort.IntSlice(ys)))

	lines := make([]string, 0, len(ys))

	for _, y := range ys {
		lines = append(lines, strings.Join(byY[y], ""))
	}

	return lines
}

func lineBreakSemanticText(t *testing.T, rules, body string) string {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	doc, err := pdf.ParseSemantic(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	return doc.DocumentText()
}

const lineBreakProse = "The quick brown fox jumps over the lazy dog near the river bank while the red fox watches"

const lineBreakBase = "p{margin:0;width:120pt;font-size:12pt;line-height:16pt}"

// 98.4.7 hyphens and 98.4.2 hyphenate-character: a soft hyphen breaks and
// shows the hyphenate character under manual, never under none. A bogus
// value after manual keeps the manual behavior at PDF level (the initial
// value is manual). Upstream: css_behavior_text_test.go
// TestBehaviorHyphensNoneSuppressesSoftHyphenBreak.
func TestPrintLineBreakHyphensAndCharacter(t *testing.T) {
	t.Parallel()

	const shy = "super\u00adcalifragilistic"

	const rules = "p{margin:0;width:48pt;font-size:14pt;line-height:18pt;"

	manual := lineBreakLines(t, rules+"hyphens:manual}", "<p>"+shy+"</p>")
	if len(manual) < 2 || !strings.HasSuffix(manual[0], "-") {
		t.Fatalf("hyphens:manual lines %q, want first line ending '-'", manual)
	}

	none := lineBreakLines(t, rules+"hyphens:none}", "<p>"+shy+"</p>")
	if strings.Contains(strings.Join(none, ""), "-") {
		t.Fatalf("hyphens:none lines %q contain a hyphen at the break", none)
	}

	if strings.Join(none, "") != "supercalifragilistic" {
		t.Fatalf("hyphens:none joined %q, want the word intact with no duplicates", strings.Join(none, ""))
	}

	bogus := lineBreakLines(t, rules+"hyphens:manual;hyphens:bogus}", "<p>"+shy+"</p>")
	if len(bogus) < 2 || !strings.HasSuffix(bogus[0], "-") {
		t.Fatalf("hyphens:manual then bogus lines %q, want manual preserved", bogus)
	}

	lineBreakCheckHyphenateCharacter(t, rules, shy)
}

// lineBreakCheckHyphenateCharacter pins the hyphenate-character cases:
// a quoted character shows at the break, auto falls back to '-'.
func lineBreakCheckHyphenateCharacter(t *testing.T, rules, shy string) {
	t.Helper()

	tilde := lineBreakLines(t, rules+"hyphens:manual;hyphenate-character:'~'}", "<p>"+shy+"</p>")
	if len(tilde) < 2 || !strings.HasSuffix(tilde[0], "~") {
		t.Fatalf("hyphenate-character '~' lines %q, want first line ending '~'", tilde)
	}

	auto := lineBreakLines(t, rules+"hyphens:manual;hyphenate-character:auto}", "<p>"+shy+"</p>")
	if len(auto) < 2 || !strings.HasSuffix(auto[0], "-") {
		t.Fatalf("hyphenate-character:auto lines %q, want first line ending '-'", auto)
	}
}

// 98.4.3 hyphenate-limit-chars and 98.4.6 hyphenate-limit-zone.
// Upstream acceptance: style_value_accept.go hyphenateLimitCharsValueAccepted /
// hyphenateLimitZoneValueAccepted; consumer shyBreakIndex in
// inline_hyphenation.go.
func TestPrintLineBreakHyphenateLimitCharsAndZone(t *testing.T) {
	t.Parallel()

	const limitRules = "p{margin:0;width:40pt;font-size:14pt;hyphens:manual;" +
		"hyphenate-limit-chars:6 3 3;hyphenate-character:'~'}"

	blocked := lineBreakLines(t, limitRules, "<p>a\u00adbcdefghij</p>")
	if strings.Contains(strings.Join(blocked, ""), "~") {
		t.Fatalf("limit-chars with 1 letter before SHY: %q, want no '~' break", blocked)
	}

	allowed := lineBreakLines(t, limitRules, "<p>abc\u00addefghij</p>")
	if !strings.Contains(strings.Join(allowed, ""), "~") {
		t.Fatalf("limit-chars with 3 letters before/after: %q, want a '~' break", allowed)
	}

	const zoneWord = "abcd\u00adefghijklmnopqrst"

	const zoneBase = "p{margin:0;width:60pt;font-size:14pt;hyphens:manual;hyphenate-character:'~'"

	def := lineBreakLines(t, zoneBase+"}", "<p>"+zoneWord+"</p>")
	if len(def) == 0 || !strings.HasSuffix(def[0], "~") {
		t.Fatalf("limit-zone default %q, want SHY break ending '~'", def)
	}

	narrow := lineBreakLines(t, zoneBase+";hyphenate-limit-zone:5%}", "<p>"+zoneWord+"</p>")
	if strings.Contains(strings.Join(narrow, ""), "~") {
		t.Fatalf("limit-zone:5%% %q, want no SHY break (slack outside zone)", narrow)
	}

	wide := lineBreakLines(t, zoneBase+";hyphenate-limit-zone:90%}", "<p>"+zoneWord+"</p>")
	if len(wide) == 0 || !strings.HasSuffix(wide[0], "~") {
		t.Fatalf("limit-zone:90%% %q, want SHY break ending '~'", wide)
	}
}

// 98.4.5 hyphenate-limit-lines: 0 blocks every soft-hyphen break; 1 never
// allows two adjacent lines to both end with the hyphen character.
func TestPrintLineBreakHyphenateLimitLines(t *testing.T) {
	t.Parallel()

	const word = "super\u00adcali"

	var body strings.Builder

	for range 4 {
		body.WriteString(word + " ")
	}

	const base = "p{margin:0;width:48pt;font-size:14pt;line-height:18pt;hyphens:manual"

	def := lineBreakLines(t, base+"}", "<p>"+body.String()+"</p>")
	if !strings.Contains(strings.Join(def, ""), "-") {
		t.Fatalf("default limit lines %q, want SHY breaks with '-'", def)
	}

	zero := lineBreakLines(t, base+";hyphenate-limit-lines:0}", "<p>"+body.String()+"</p>")
	if strings.Contains(strings.Join(zero, ""), "-") {
		t.Fatalf("limit-lines:0 %q, want no SHY hyphen breaks", zero)
	}

	one := lineBreakLines(t, base+";hyphenate-limit-lines:1}", "<p>"+body.String()+"</p>")

	for i := 0; i+1 < len(one); i++ {
		if strings.HasSuffix(one[i], "-") && strings.HasSuffix(one[i+1], "-") {
			t.Fatalf("limit-lines:1 %q has adjacent hyphen-ending lines %d/%d", one, i, i+1)
		}
	}
}

// 98.4.4 hyphenate-limit-last: always suppresses hyphenation when the whole
// remaining tail fits on the last line.
func TestPrintLineBreakHyphenateLimitLast(t *testing.T) {
	t.Parallel()

	// "abcd­efghij" fits a 90pt line whole, so it is the last line at break
	// time: without the limit the SHY split fires anyway, with always the
	// word stays whole on one line.
	const body = "<p>abcd\u00adefghij</p>"

	const base = "p{margin:0;width:90pt;font-size:12pt;line-height:16pt;hyphens:manual;hyphenate-character:'~'"

	// The SHY split fires on the last line in the control (its left piece
	// carries the '~' hyphenate character into the painted text); with
	// always the split is suppressed and the word paints whole.
	// hyphens:manual breaks only at a SHY that is needed to fit. The word
	// fits whole in 90pt, so the control stays one line with no '~' (the
	// old engine split it anyway). A 40pt line forces the split.
	control := lineBreakLines(t, base+"}", body)
	if len(control) != 1 || control[0] != lineBreakWholeWord {
		t.Fatalf("limit-last control %q, want the fitting word whole", control)
	}

	narrow := lineBreakLines(t, strings.Replace(base, "width:90pt", "width:40pt", 1)+"}", body)
	if !strings.Contains(strings.Join(narrow, ""), "abcd~") {
		t.Fatalf("narrow control %q, want the '~' SHY split when the word cannot fit", narrow)
	}

	always := lineBreakLines(t, base+";hyphenate-limit-last:always}", body)
	if len(always) != 1 || always[0] != lineBreakWholeWord {
		t.Fatalf("limit-last:always %q, want one whole-word line with no '~'", always)
	}
}

// 98.4.9 line-clamp, 98.4.10 max-lines, 98.4.1 block-ellipsis. Upstream:
// style_advanced_props.go (clamp), declared_frag.go normalizeBlockEllipsis,
// frag_ellipsis.go blockEllipsisMarker consumed in inline.go.
func TestPrintLineBreakClampAndMaxLines(t *testing.T) {
	t.Parallel()

	clamped := lineBreakLines(t, lineBreakBase+"p{line-clamp:2}", "<p>"+lineBreakProse+"</p>")
	if len(clamped) != 2 {
		t.Fatalf("line-clamp:2 lines %q, want exactly 2", clamped)
	}

	maxed := lineBreakLines(t, lineBreakBase+"p{max-lines:2}", "<p>"+lineBreakProse+"</p>")
	if len(maxed) != 2 {
		t.Fatalf("max-lines:2 lines %q, want exactly 2", maxed)
	}

	none := lineBreakLines(t, lineBreakBase+"p{line-clamp:none}", "<p>"+lineBreakProse+"</p>")
	if len(none) <= 2 {
		t.Fatalf("line-clamp:none lines %q, want more than 2 unclamped lines", none)
	}

	custom := lineBreakLines(t, lineBreakBase+"p{line-clamp:2;block-ellipsis:' [more]'}", "<p>"+lineBreakProse+"</p>")
	if len(custom) != 2 || !strings.HasSuffix(custom[1], "[more]") {
		t.Fatalf("block-ellipsis custom %q, want line 2 ending '[more]'", custom)
	}

	auto := lineBreakLines(t, lineBreakBase+"p{line-clamp:2;block-ellipsis:auto}", "<p>"+lineBreakProse+"</p>")
	if len(auto) != 2 || len(clamped) != 2 || auto[1] != clamped[1] {
		t.Fatalf("block-ellipsis:auto %q, want the same marker as the default clamp %q", auto, clamped)
	}

	lineBreakCheckNoMarker(t)
}

func lineBreakCheckNoMarker(t *testing.T) {
	t.Helper()

	noMarker := lineBreakLines(t, lineBreakBase+"p{line-clamp:2;block-ellipsis:no-ellipsis}", "<p>"+lineBreakProse+"</p>")
	if len(noMarker) != 2 || noMarker[1] != "jumps over the lazy" {
		t.Fatalf("block-ellipsis:no-ellipsis %q, want plain line 2 with no marker", noMarker)
	}

	lineBreakCheckBlockEllipsisNoClamp(t)
}

// lineBreakCheckBlockEllipsisNoClamp pins block-ellipsis without a
// clamp (no marker) and the semantic single-marker extraction.
func lineBreakCheckBlockEllipsisNoClamp(t *testing.T) {
	t.Helper()

	unclamped := lineBreakLines(t, lineBreakBase+"p{block-ellipsis:' [more]'}", "<p>"+lineBreakProse+"</p>")
	if strings.Contains(strings.Join(unclamped, ""), "[more]") {
		t.Fatalf("block-ellipsis without clamp %q added a marker", unclamped)
	}

	// Semantic extraction sees the custom marker exactly once, no duplicate
	// fragments from the cut lines.
	text := lineBreakSemanticText(t, lineBreakBase+"p{line-clamp:2;block-ellipsis:' [more]'}", "<p>"+lineBreakProse+"</p>")
	if strings.Count(text, "[more]") != 1 || strings.Count(text, "The quick brown fox") != 1 {
		t.Fatalf("semantic text %q, want one '[more]' and one opening fragment", text)
	}
}

// 98.4.13 text-overflow: ellipsis truncates a nowrap line with "...", clip
// keeps the full overflowing text, and a quoted string truncates with
// that string as the marker. Upstream:
// css_behavior_interaction_test.go TestBehaviorTextOverflowEllipsisTruncatesLine.
func TestPrintLineBreakTextOverflow(t *testing.T) {
	t.Parallel()

	const wrap = "p{margin:0;width:90pt;font-size:12pt;white-space:nowrap;overflow:hidden;"

	const body = "<p>ellipsis truncation line that is far too long</p>"

	ellipsis := lineBreakLines(t, wrap+"text-overflow:ellipsis}", body)
	if len(ellipsis) != 1 || !strings.HasSuffix(ellipsis[0], "...") {
		t.Fatalf("text-overflow:ellipsis %q, want one line ending '...'", ellipsis)
	}

	clip := lineBreakLines(t, wrap+"text-overflow:clip}", body)
	if len(clip) != 1 || clip[0] != "ellipsis truncation line that is far too long" {
		t.Fatalf("text-overflow:clip %q, want the full untruncated line", clip)
	}

	t.Run("string form", func(t *testing.T) {
		t.Parallel()

		custom := lineBreakLines(t, wrap+"text-overflow:' [more]'}", body)
		if len(custom) != 1 || !strings.HasSuffix(custom[0], "[more]") {
			t.Fatalf("text-overflow:' [more]' %q, want one line ending '[more]'", custom)
		}
	})

	t.Run("fade form", func(t *testing.T) {
		t.Parallel()

		t.Skip("open: fade needs a gradient alpha mask over the run; " +
			"inline_paint.go has no per-run gradient alpha carrier for it, likely stays Partial.")
	})
}

// 98.4.14 text-wrap shorthand and 98.4.15 text-wrap-mode fold onto
// white-space: nowrap keeps one overflowing line, wrap re-wraps. Upstream:
// style_text_props.go setTextWrap/setTextWrapMode.
func TestPrintLineBreakWrapModes(t *testing.T) {
	t.Parallel()

	nowrap := lineBreakLines(t, lineBreakBase+"p{text-wrap:nowrap}", "<p>"+lineBreakProse+"</p>")
	if len(nowrap) != 1 {
		t.Fatalf("text-wrap:nowrap %q, want a single overflowing line", nowrap)
	}

	wrap := lineBreakLines(t, lineBreakBase+"p{text-wrap:nowrap;text-wrap:wrap}", "<p>"+lineBreakProse+"</p>")
	if len(wrap) <= 2 {
		t.Fatalf("text-wrap:wrap after nowrap %q, want wrapped lines", wrap)
	}

	modeNo := lineBreakLines(t, lineBreakBase+"p{text-wrap-mode:nowrap}", "<p>"+lineBreakProse+"</p>")
	if len(modeNo) != 1 {
		t.Fatalf("text-wrap-mode:nowrap %q, want a single overflowing line", modeNo)
	}

	modeWrap := lineBreakLines(t, lineBreakBase+"p{text-wrap-mode:nowrap;text-wrap-mode:wrap}", "<p>"+lineBreakProse+
		"</p>")

	if len(modeWrap) <= 2 {
		t.Fatalf("text-wrap-mode:wrap after nowrap %q, want wrapped lines", modeWrap)
	}
}

// 98.4.17 white-space: nowrap, pre, pre-line and pre-wrap against normal.
func TestPrintLineBreakWhiteSpace(t *testing.T) {
	t.Parallel()

	nowrapText := lineBreakLines(t, lineBreakBase+"p{white-space:nowrap}", "<p>"+lineBreakProse+"</p>")
	if len(nowrapText) != 1 {
		t.Fatalf("white-space:nowrap %q, want one line", nowrapText)
	}

	pre := lineBreakLines(t, "p{margin:0;width:240pt;font-size:12pt;white-space:pre}", "<p>alpha   beta\n  gamma</p>")
	if len(pre) != 2 || pre[0] != lineBreakAlphaSpaced || pre[1] != "  gamma" {
		t.Fatalf("white-space:pre %q, want preserved spaces and newline", pre)
	}

	normal := lineBreakLines(t, "p{margin:0;width:240pt;font-size:12pt}", "<p>alpha   beta\n  gamma</p>")
	if len(normal) != 1 || normal[0] != "alpha beta gamma" {
		t.Fatalf("white-space:normal %q, want collapsed single line", normal)
	}

	lineBreakCheckWhiteSpacePreLinePreWrap(t)
}

// lineBreakCheckWhiteSpacePreLinePreWrap pins the pre-line and
// pre-wrap white-space modes against the normal control above.
func lineBreakCheckWhiteSpacePreLinePreWrap(t *testing.T) {
	t.Helper()

	preLine := lineBreakLines(t, "p{margin:0;width:240pt;font-size:12pt;white-space:pre-line}", "<p>alpha   beta\ngamm"+
		"a delta</p>")

	if len(preLine) != 2 || preLine[0] != lineBreakAlphaBeta || preLine[1] != "gamma delta" {
		t.Fatalf("white-space:pre-line %q, want kept newline with collapsed spaces", preLine)
	}

	preWrap := lineBreakLines(t, "p{margin:0;width:60pt;font-size:12pt;white-space:pre-wrap}", "<p>alpha beta gamma de"+
		"lta</p>")

	if len(preWrap) < 2 {
		t.Fatalf("white-space:pre-wrap %q, want soft wrapping in a narrow box", preWrap)
	}
}

// 98.4.18 white-space-collapse: preserve keeps runs of spaces (folded onto
// white-space:pre), collapse folds them (white-space:normal). Upstream:
// css_behavior_text2_test.go TestBehaviorWhiteSpaceCollapsePreserveKeepsSpaces.
func TestPrintLineBreakWhiteSpaceCollapse(t *testing.T) {
	t.Parallel()

	preserve := lineBreakLines(t,
		"p{margin:0;width:240pt;font-size:12pt;white-space-collapse:preserve}", "<p>alpha   beta</p>")

	if len(preserve) != 1 || preserve[0] != lineBreakAlphaSpaced {
		t.Fatalf("white-space-collapse:preserve %q, want kept spaces", preserve)
	}

	collapse := lineBreakLines(t,
		"p{margin:0;width:240pt;font-size:12pt;white-space-collapse:collapse}", "<p>alpha   beta</p>")

	if len(collapse) != 1 || collapse[0] != lineBreakAlphaBeta {
		t.Fatalf("white-space-collapse:collapse %q, want one space", collapse)
	}

	lineBreakCheckWhiteSpaceCollapseBreaks(t)
}

// lineBreakCheckWhiteSpaceCollapseBreaks pins the preserve-breaks
// fold, its collapse control, and the preserve-spaces pre-wrap fold.
func lineBreakCheckWhiteSpaceCollapseBreaks(t *testing.T) {
	t.Helper()

	// preserve-breaks folds onto white-space:pre-line: the newline is kept
	// as a forced break while runs of spaces still collapse.
	preserveBreaks := lineBreakLines(t,
		"p{margin:0;width:240pt;font-size:12pt;white-space-collapse:preserve-breaks}",
		"<p>alpha   beta\ngamma delta</p>")

	if len(preserveBreaks) != 2 || preserveBreaks[0] != lineBreakAlphaBeta || preserveBreaks[1] != "gamma delta" {
		t.Fatalf("white-space-collapse:preserve-breaks %q, want pre-line fold (kept newline, collapsed spaces)",
			preserveBreaks)
	}

	collapseControl := lineBreakLines(t,
		"p{margin:0;width:240pt;font-size:12pt;white-space-collapse:collapse}",
		"<p>alpha   beta\ngamma delta</p>")

	if len(collapseControl) != 1 || collapseControl[0] != "alpha beta gamma delta" {
		t.Fatalf("white-space-collapse:collapse control %q, want single collapsed line", collapseControl)
	}

	// preserve-spaces and break-spaces fold onto white-space:pre-wrap:
	// runs of spaces are kept (unlike the collapse control above).
	for _, value := range []string{"preserve-spaces", "break-spaces"} {
		got := lineBreakLines(t,
			"p{margin:0;width:240pt;font-size:12pt;white-space-collapse:"+value+"}", "<p>alpha   beta</p>")

		if len(got) != 1 || got[0] != lineBreakAlphaSpaced {
			t.Fatalf("white-space-collapse:%s %q, want pre-wrap fold (spaces kept)", value, got)
		}
	}
}

// 98.4.8 line-break:anywhere, 98.4.11 overflow-wrap:anywhere, 98.4.20
// word-break:break-all fill the rest of the current line with a token that
// fits a full line but not the remainder; break-word/normal/keep-all move
// the whole token. Consumer: wordBreakOf in layout_measure.go.
func TestPrintLineBreakTokenBreaking(t *testing.T) {
	t.Parallel()

	const body = "<p>hello abcdefgh</p>"

	const base = "p{margin:0;width:60pt;font-size:12pt;"

	control := lineBreakLines(t, base+"}", body)
	if len(control) != 2 || control[0] != countersHello || control[1] != "abcdefgh" {
		t.Fatalf("token control %q, want whole token on line 2", control)
	}

	for _, decl := range []string{
		"line-break:anywhere",
		"overflow-wrap:anywhere",
		"word-break:break-all",
		// Legacy alias: setWordBreakValue maps break-word onto
		// overflow-wrap:anywhere, so it fills the line like anywhere.
		"word-break:break-word",
	} {
		got := lineBreakLines(t, base+decl+"}", body)
		if len(got) < 2 || !strings.HasPrefix(got[0], "hello abc") {
			t.Fatalf("%s %q, want line 1 filled with the start of the token", decl, got)
		}

		if strings.Join(got, "") != "hello abcdefgh" && strings.ReplaceAll(strings.Join(got, ""), " ",
			"") != "helloabcdefgh" {
			t.Fatalf("%s %q lost or duplicated fragments", decl, got)
		}
	}

	lineBreakCheckTokenBreakingNormal(t, base, body)
}

// lineBreakCheckTokenBreakingNormal pins the stored-but-unconsumed
// normal wrapping modes and the keep-all overflow line.
func lineBreakCheckTokenBreakingNormal(t *testing.T, base, body string) {
	t.Helper()

	// Partial (98.4.8): strict/loose/normal/auto are stored but have
	// no consumer beyond the anywhere arm in wordBreakOf
	// (layout_measure.go). The breaker has no UAX 14 break-class
	// table or kinsoku prohibition sets, so on this Latin token they
	// all behave as normal wrapping. Do not read this as proof of
	// the East Asian distinctions.
	for _, decl := range []string{
		"overflow-wrap:break-word",
		"word-break:normal",
		"line-break:auto",
		"line-break:normal",
		"line-break:strict",
		"line-break:loose",
	} {
		got := lineBreakLines(t, base+decl+"}", body)
		if len(got) != 2 || got[0] != countersHello || got[1] != "abcdefgh" {
			t.Fatalf("%s %q, want whole token wrapped to line 2", decl, got)
		}
	}

	// keep-all: a token wider than the whole line stays on one line.
	long := lineBreakLines(t, base+"word-break:keep-all}",
		"<p>abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJ</p>")

	if len(long) != 1 || long[0] != "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJ" {
		t.Fatalf("word-break:keep-all %q, want one overflowing line", long)
	}
}

// Malformed-after-valid: a bogus later declaration must leave the earlier
// valid winner in force for every gated line-breaking property. The
// cascade gate is validLineBreakCascadeValue in style_linebreak_valid.go;
// the setters guard again in style_text_props.go.
func TestPrintLineBreakMalformedKeepsEarlier(t *testing.T) {
	t.Parallel()

	const shy = "super\u00adcalifragilistic"

	lineBreakCheckMalformedHyphenate(t, shy)

	lineBreakCheckMalformedClampPins(t)

	lineBreakCheckMalformedWhiteSpace(t)
}

// lineBreakCheckMalformedHyphenate pins bogus-after-valid for
// hyphenate-character, limit-chars, zone, last and limit-lines.
func lineBreakCheckMalformedHyphenate(t *testing.T, shy string) {
	t.Helper()

	// hyphenate-character: unquoted and two-token bogus values keep '~'.
	for _, bogusDecl := range []string{
		"hyphenate-character:bogus",
		"hyphenate-character:two tokens",
	} {
		got := lineBreakLines(t,
			"p{margin:0;width:48pt;font-size:14pt;line-height:18pt;hyphens:manual;hyphenate-character:'~';"+bogusDecl+"}",
			"<p>"+shy+"</p>")

		if len(got) < 2 || !strings.HasSuffix(got[0], "~") {
			t.Fatalf("%s after '~' %q, want '~' preserved", bogusDecl, got)
		}
	}

	// hyphenate-limit-chars: 6 4 4 blocks a 3-letter before-piece; the
	// defaults (before=2) would allow it, so blocked proves preservation.
	blocked := lineBreakLines(t,
		"p{margin:0;width:40pt;font-size:14pt;hyphens:manual;hyphenate-limit-chars:6 4 4;hyphenate-limit-chars:bogus;hyph"+
			"enate-character:'~'}",
		"<p>abc\u00addefghij</p>")

	if strings.Contains(strings.Join(blocked, ""), "~") {
		t.Fatalf("limit-chars bogus after 6 4 4 %q, want blocked preserved (no '~')", blocked)
	}

	// hyphenate-limit-zone: 5% blocks the SHY break; bogus keeps that.
	zone := lineBreakLines(t,
		"p{margin:0;width:60pt;font-size:14pt;hyphens:manual;hyphenate-character:'~';hyphenate-limit-zone:5%;hyphenate-li"+
			"mit-zone:bogus}",
		"<p>abcd\u00adefghijklmnopqrst</p>")

	if strings.Contains(strings.Join(zone, ""), "~") {
		t.Fatalf("limit-zone bogus after 5%% %q, want zone preserved (no '~')", zone)
	}

	// hyphenate-limit-last: always keeps the whole word; bogus keeps that.
	last := lineBreakLines(t,
		"p{margin:0;width:90pt;font-size:12pt;line-height:16pt;hyphens:manual;hyphenate-character:'~';hyphenate-limit-las"+
			"t:always;hyphenate-limit-last:bogus}",
		"<p>abcd\u00adefghij</p>")

	if len(last) != 1 || last[0] != lineBreakWholeWord {
		t.Fatalf("limit-last bogus after always %q, want whole word preserved", last)
	}

	// hyphenate-limit-lines: 0 blocks every SHY break; bogus keeps that.
	var rep strings.Builder

	for range 4 {
		rep.WriteString("super\u00adcali ")
	}

	limitLines := lineBreakLines(t,
		"p{margin:0;width:48pt;font-size:14pt;line-height:18pt;hyphens:manual;hyphenate-limit-lines:0;hyphenate-limit-lin"+
			"es:bogus}",
		"<p>"+rep.String()+"</p>")

	if strings.Contains(strings.Join(limitLines, ""), "-") {
		t.Fatalf("limit-lines bogus after 0 %q, want limit preserved (no '-')", limitLines)
	}
}

// lineBreakCheckMalformedClampPins pins bogus-after-valid for
// line-clamp, max-lines, block-ellipsis, text-overflow and wrap.
func lineBreakCheckMalformedClampPins(t *testing.T) {
	t.Helper()

	// line-clamp and max-lines: bogus keeps the 2-line cut.
	clamped := lineBreakLines(t, lineBreakBase+"p{line-clamp:2;line-clamp:bogus}", "<p>"+lineBreakProse+"</p>")
	if len(clamped) != 2 {
		t.Fatalf("line-clamp bogus after 2 %q, want 2 lines preserved", clamped)
	}

	maxed := lineBreakLines(t, lineBreakBase+"p{max-lines:2;max-lines:bogus}", "<p>"+lineBreakProse+"</p>")
	if len(maxed) != 2 {
		t.Fatalf("max-lines bogus after 2 %q, want 2 lines preserved", maxed)
	}

	// block-ellipsis: unquoted bogus keeps the quoted custom marker.
	marker := lineBreakLines(t,
		lineBreakBase+"p{line-clamp:2;block-ellipsis:' [more]';block-ellipsis:unquoted}",
		"<p>"+lineBreakProse+"</p>")

	if len(marker) != 2 || !strings.HasSuffix(marker[1], "[more]") {
		t.Fatalf("block-ellipsis bogus after custom %q, want '[more]' preserved", marker)
	}

	// text-overflow: bogus keeps ellipsis truncation.
	overflow := lineBreakLines(t,
		"p{margin:0;width:90pt;font-size:12pt;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;text-overflow:bogus}",
		"<p>ellipsis truncation line that is far too long</p>")

	if len(overflow) != 1 || !strings.HasSuffix(overflow[0], "...") {
		t.Fatalf("text-overflow bogus after ellipsis %q, want '...' preserved", overflow)
	}

	// text-wrap and text-wrap-mode: bogus keeps nowrap.
	for _, decl := range []string{
		"text-wrap:nowrap;text-wrap:bogus",
		"text-wrap-mode:nowrap;text-wrap-mode:bogus",
	} {
		got := lineBreakLines(t, lineBreakBase+"p{"+decl+"}", "<p>"+lineBreakProse+"</p>")
		if len(got) != 1 {
			t.Fatalf("%s %q, want nowrap preserved as one line", decl, got)
		}
	}
}

// lineBreakCheckMalformedWhiteSpace pins bogus-after-valid
// white-space, white-space-collapse and token breaking.
func lineBreakCheckMalformedWhiteSpace(t *testing.T) {
	t.Helper()

	// white-space: bogus keeps pre spacing and the newline.
	pre := lineBreakLines(t,
		"p{margin:0;width:240pt;font-size:12pt;white-space:pre;white-space:bogus}",
		"<p>alpha   beta\n  gamma</p>")

	if len(pre) != 2 || pre[0] != lineBreakAlphaSpaced || pre[1] != "  gamma" {
		t.Fatalf("white-space bogus after pre %q, want pre preserved", pre)
	}

	// white-space-collapse: bogus keeps preserve.
	collapse := lineBreakLines(t,
		"p{margin:0;width:240pt;font-size:12pt;white-space-collapse:preserve;white-space-collapse:bogus}",
		"<p>alpha   beta</p>")

	if len(collapse) != 1 || collapse[0] != lineBreakAlphaSpaced {
		t.Fatalf("white-space-collapse bogus after preserve %q, want spaces preserved", collapse)
	}

	// Token breaking: bogus keeps the fill-the-line behavior.
	for _, decl := range []string{
		"overflow-wrap:anywhere;overflow-wrap:bogus",
		"word-break:break-all;word-break:bogus",
		"line-break:anywhere;line-break:bogus",
	} {
		got := lineBreakLines(t, "p{margin:0;width:60pt;font-size:12pt;"+decl+"}", "<p>hello abcdefgh</p>")
		if len(got) < 2 || !strings.HasPrefix(got[0], "hello abc") {
			t.Fatalf("%s %q, want line 1 filled (earlier valid preserved)", decl, got)
		}
	}
}

// 98.4.19 white-space-trim: discard-before drops leading spaces/tabs from
// the first ink run under white-space:pre (run text trimmed, run X at the
// line edge), discard-after the trailing edge, discard-inner both. Control
// without trim keeps the edge whitespace in the painted run. Consumer:
// applyWhiteSpaceTrim in inline.go. Upstream behavior tests:
// css_behavior_text_justify_test.go TestBehaviorWhiteSpaceTrim*.
func TestPrintLineBreakWhiteSpaceTrim(t *testing.T) {
	t.Parallel()

	const base = "p{margin:0;width:240pt;font-size:12pt;white-space:pre"

	// discard-before: leading spaces gone, first run starts at the edge.
	ops := printBoxOps(t, base+";white-space-trim:discard-before}", "<p>   hello world</p>", true)
	if len(ops.Texts) == 0 {
		t.Fatal("discard-before: no text runs")
	}

	first := ops.Texts[0]

	for _, run := range ops.Texts {
		if run.Y > first.Y {
			first = run
		}
	}

	if first.Text != lineBreakHelloWorld || first.X != 0 {
		t.Fatalf("discard-before first run %+v, want text %q at x=0", first, lineBreakHelloWorld)
	}

	control := printBoxOps(t, base+"}", "<p>   hello world</p>", true)
	if len(control.Texts) == 0 || control.Texts[0].Text != "   hello world" {
		t.Fatalf("trim control runs %+v, want leading spaces preserved", control.Texts)
	}

	lineBreakCheckWhiteSpaceTrimAfter(t, base)
}

// lineBreakCheckWhiteSpaceTrimAfter pins discard-after,
// discard-inner and the malformed-after-valid trim modes.
func lineBreakCheckWhiteSpaceTrimAfter(t *testing.T, base string) {
	t.Helper()

	// discard-after: trailing tabs gone.
	after := lineBreakLines(t, base+";white-space-trim:discard-after}", "<p>hello world\t\t</p>")
	if len(after) != 1 || after[0] != lineBreakHelloWorld {
		t.Fatalf("discard-after %q, want trailing tabs dropped", after)
	}

	// discard-inner: both edges trimmed, inner spaces kept.
	inner := lineBreakLines(t, base+";white-space-trim:discard-inner}", "<p>   a   b\t\t</p>")
	if len(inner) != 1 || inner[0] != "a   b" {
		t.Fatalf("discard-inner %q, want both edges trimmed with inner spaces kept", inner)
	}

	// Malformed after discard-before keeps the valid trim.
	bogus := lineBreakLines(t, base+";white-space-trim:discard-before;white-space-trim:bogus}", "<p>   hello world</p>")
	if len(bogus) != 1 || bogus[0] != lineBreakHelloWorld {
		t.Fatalf("trim bogus after discard-before %q, want trim preserved", bogus)
	}
}
