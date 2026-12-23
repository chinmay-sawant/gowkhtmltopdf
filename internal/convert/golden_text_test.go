package convert

import (
	"encoding/binary"
	"encoding/hex"
	"html"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

// Text survival: every word a golden fixture authors in its markup must reach
// the PDF text at least as many times as it was written. This catches content
// that layout drops while page counts and structure still look right.
//
// The test decodes the content streams itself because pdf.ParseSemantic returns
// raw string bytes, which are unreadable for non-ASCII and Type0 text.
//
// Both sides are lowercased (text-transform changes case) and stripped of
// whitespace, hyphens and soft hyphens (line wrapping and hyphenation). The
// check does not look at order, position or CSS-generated content, and a short
// word such as "1" can be satisfied by an unrelated occurrence.

var (
	// Elements whose text is never painted as document text. SVG <text> is
	// rasterized or outlined, so it is not expected in the text layer.
	// <meter> and <progress> content is fallback for old browsers.
	invisibleBlockRE = regexp.MustCompile(`(?is)<!--.*?-->|<head\b.*?</head>|<script\b.*?</script>|` +
		`<style\b.*?</style>|<template\b.*?</template>|<svg\b.*?</svg>|<!DOCTYPE[^>]*>|` +
		`<meter\b.*?</meter>|<progress\b.*?</progress>`)
	// A <details> without "open" paints only its <summary>.
	closedDetailsRE = regexp.MustCompile(`(?is)<details(?:\s+(?:class|id)="[^"]*")*\s*>` +
		`\s*(<summary\b.*?</summary>).*?</details>`)
	htmlTagRE    = regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9-]*)((?:"[^"]*"|'[^']*'|[^'">])*)>`)
	classAttrRE  = regexp.MustCompile(`(?i)\bclass\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	hiddenAttrRE = regexp.MustCompile(`(?i)(?:^|\s)hidden(?:\s|=|/|$)|display\s*:\s*none|visibility\s*:\s*hidden`)
	textFoldRE   = regexp.MustCompile(`[\s\x{00a0}\x{00ad}\x{200b}\x{2010}-]+`)
)

// hiddenByStylesheet names the classes each fixture's stylesheet hides in print
// output. Markup-level hiding (hidden attribute, inline style) needs no entry.
var hiddenByStylesheet = map[string][]string{ //nolint:gochecknoglobals // immutable test data
	"fixture-42-container-inline-size.html":      {"meta"},        // .meta { display: none }
	"fixture-43-complex-dossier.html":            {"screen-note"}, // hidden in @media print
	"fixture-57-vanguard-telemetry-audit.html":   {"spacer-cell"}, // visibility: hidden
	"fixture-58-unsupported-worklist-audit.html": {"spacer-cell"}, // visibility: hidden
	"fixture-59-apex-digital-landing.html":       {"nav-links"},   // @media (max-width: 768px)
}

// textExemption lists words of one fixture that are allowed to be missing. A
// listed word that does reach the PDF fails the test, so entries cannot go
// stale.
type textExemption struct {
	reason string
	words  []string
}

var textExemptions = map[string][]textExemption{ //nolint:gochecknoglobals // immutable test data
	"complex-css.html": {{
		reason: "clipped on purpose: -webkit-line-clamp synopses and tabs past an overflow-x:auto nav",
		words: []string{"pure", "(13)", "mystery", "(12)", "oceans.", "england.", "island.",
			"pawnbroker.", "monster.", "standard", "html/css.", "long"},
	}},
	"fixture-62-implemented-props-c.html": {{
		reason: "bidi-override under rtl paints the characters reversed, as Chrome does",
		words:  []string{"abc"},
	}},
	"fixture-61-implemented-props-b.html": {
		{
			reason: "clipped on purpose: fixed-height overflow:hidden boxes and line-clamp demos",
			words:  []string{"clamped", "away"},
		},
	},
	"fixture-64-next-72-props.html": {
		{
			reason: "clipped on purpose: overflow-block:hidden demo (LINE2 to LINE4)",
			words:  []string{"line2", "hide", "line3", "line4"},
		},
	},
	"font-examples.html": {{
		reason: "environment: no Hangul face for these Korean family names; the glyphs are written as '?'",
		words: []string{"감자꽃마을", "개구쟁이", "대한민국독도", "나눔고딕코딩", "흑백사진", "하이멜로디", "서툰이야기",
			"구기", "나눔손글씨", "펜", "검은고딕", "독도", "붓", "귀여운", "폰트"},
	}},
}

// standInFold mirrors the WinAnsi stand-ins the PDF writer substitutes in
// simple-font runs (winAnsiFold in internal/pdf/pdf.go).
var standInFold = strings.NewReplacer( //nolint:gochecknoglobals // immutable
	"\u2018", "'", "\u2019", "'", "\u201c", `"`, "\u201d", `"`,
	"\u2022", "\u00b7", "\u2023", "\u00b7", "\u2043", "\u00b7",
	"\u00d7", "x", "\u2715", "x", "\u2716", "x", "\u00f7", "/",
	"\u2009", "", "\u200a", "", "\u2008", "", "\u2002", "", "\u2003", "",
)

func foldText(s string) string {
	return textFoldRE.ReplaceAllString(standInFold.Replace(strings.ToLower(s)), "")
}

var (
	pdfStreamRE = regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`)
	// A font selection, a literal string, or a hex string.
	textTokenRE = regexp.MustCompile(`(?s)/(\S+)\s+[\d.]+\s+Tf\b|\(((?:\\.|[^\\()])*)\)|<([0-9A-Fa-f]*)>`)
	escapeRE    = regexp.MustCompile(`(?s)\\([0-7]{1,3}|.)`)
)

// paintedText decodes the text of an uncompressed PDF. Simple fonts use one
// byte per rune; Type0 fonts (resource names ending in "_u") use two bytes per
// code unit, with code equal to the rune, except private-use codes, which read
// back through the ToUnicode CMaps.
func paintedText(data []byte) string {
	var out strings.Builder

	for _, stream := range pdfStreamRE.FindAllSubmatch(data, -1) {
		body := string(stream[1])
		if strings.Contains(body, " Tf") && (strings.Contains(body, "Tj") || strings.Contains(body, "TJ")) {
			writeStreamText(&out, body)
		}
	}

	return privateUseText(data).Replace(out.String())
}

// bfcharRE matches one ToUnicode entry whose code is in the private use area.
var bfcharRE = regexp.MustCompile(`(?m)^<([EF][0-9A-F]{3})> <([0-9A-F]{4})>$`)

// privateUseText maps private-use codes to the characters their ToUnicode
// entries declare, as copy and search do.
func privateUseText(data []byte) *strings.Replacer {
	var pairs []string

	for _, entry := range bfcharRE.FindAllSubmatch(data, -1) {
		code, codeErr := strconv.ParseUint(string(entry[1]), 16, 16)
		text, textErr := strconv.ParseUint(string(entry[2]), 16, 16)

		if codeErr == nil && textErr == nil && code <= 0xF8FF {
			pairs = append(pairs, string(rune(code)), string(rune(text)))
		}
	}

	return strings.NewReplacer(pairs...)
}

func writeStreamText(out *strings.Builder, body string) {
	wide := false

	for _, token := range textTokenRE.FindAllStringSubmatch(body, -1) {
		switch {
		case token[1] != "":
			wide = strings.HasSuffix(token[1], "_u")
		case strings.HasPrefix(token[0], "("):
			writeCodes(out, unescapeLiteral(token[2]), wide)
		default:
			raw, _ := hex.DecodeString(token[3])
			writeCodes(out, raw, wide)
		}
	}
}

func writeCodes(out *strings.Builder, raw []byte, wide bool) {
	if !wide {
		for _, b := range raw {
			out.WriteRune(rune(b))
		}

		return
	}

	units := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		units = append(units, binary.BigEndian.Uint16(raw[i:]))
	}

	out.WriteString(string(utf16.Decode(units)))
}

// unescapeLiteral decodes the body of a PDF literal string: octal codes and
// backslash-quoted characters. The writer emits no other escapes in page text.
func unescapeLiteral(s string) []byte {
	return escapeRE.ReplaceAllFunc([]byte(s), func(match []byte) []byte {
		if code, err := strconv.ParseUint(string(match[1:]), 8, 8); err == nil {
			return []byte{byte(code)}
		}

		if i := strings.IndexByte("nrt", match[1]); i >= 0 {
			return []byte{"\n\r\t"[i]}
		}

		return match[1:]
	})
}

// wordWalker collects the words of painted text nodes while tracking which
// open element hides its content.
type wordWalker struct {
	hiddenClasses []string
	words         []string
	open          []string // open element names
	hidden        int      // len(open) at the outermost hidden element, 0 if none
}

// visibleWords returns the folded words of source's painted text nodes.
func visibleWords(source string, hiddenClasses []string) []string {
	source = invisibleBlockRE.ReplaceAllString(source, " ")
	source = closedDetailsRE.ReplaceAllString(source, "$1")

	walker := wordWalker{hiddenClasses: hiddenClasses}
	last := 0

	for _, match := range htmlTagRE.FindAllStringSubmatchIndex(source, -1) {
		walker.text(source[last:match[0]])
		last = match[1]

		name := strings.ToLower(source[match[4]:match[5]])
		if match[2] != match[3] {
			walker.close(name)
		} else {
			walker.start(name, source[match[6]:match[7]])
		}
	}

	walker.text(source[last:])

	return walker.words
}

func (w *wordWalker) text(text string) {
	if w.hidden != 0 {
		return
	}

	for _, word := range strings.Fields(html.UnescapeString(text)) {
		if folded := foldText(word); folded != "" {
			w.words = append(w.words, folded)
		}
	}
}

func (w *wordWalker) start(name, attrs string) {
	if isVoidElement(name) || strings.HasSuffix(attrs, "/") {
		return
	}

	w.open = append(w.open, name)

	if w.hidden == 0 && isHidden(attrs, w.hiddenClasses) {
		w.hidden = len(w.open)
	}
}

func (w *wordWalker) close(name string) {
	for i := len(w.open) - 1; i >= 0; i-- {
		if w.open[i] == name {
			w.open = w.open[:i]

			break
		}
	}

	if len(w.open) < w.hidden {
		w.hidden = 0
	}
}

func isVoidElement(name string) bool {
	switch name {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "source", "track", "wbr":
		return true
	}

	return false
}

func isHidden(attrs string, hiddenClasses []string) bool {
	if hiddenAttrRE.MatchString(attrs) {
		return true
	}

	class := classAttrRE.FindStringSubmatch(attrs)
	if class == nil {
		return false
	}

	return slices.ContainsFunc(strings.Fields(class[1]+class[2]), func(name string) bool {
		return slices.Contains(hiddenClasses, name)
	})
}

// missingWords reports each word that occurs fewer times in got than in want.
func missingWords(want []string, got string) []string {
	counts := map[string]int{}
	for _, word := range want {
		counts[word]++
	}

	var missing []string

	for _, word := range want {
		if n := counts[word]; n > 0 && strings.Count(got, word) < n {
			missing = append(missing, word)
			counts[word] = 0
		}
	}

	return missing
}

func TestGoldenTextSurvives(t *testing.T) {
	t.Parallel()

	for file := range fixturePageBounds {
		t.Run(file, func(t *testing.T) {
			t.Parallel()

			source, err := os.ReadFile(goldenPath(file))
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}

			req := requestForFixture(t, file)
			req.Global.UseCompression = false
			data := runPDF(t, req)

			want := visibleWords(string(source), hiddenByStylesheet[file])
			if len(want) == 0 {
				t.Fatal("no visible words extracted from fixture")
			}

			missing := missingWords(want, foldText(paintedText(data)))

			for _, exemption := range textExemptions[file] {
				for _, word := range exemption.words {
					i := slices.Index(missing, word)
					if i < 0 {
						t.Errorf("stale exemption %q (%s): the word is in the PDF", word, exemption.reason)

						continue
					}

					missing = slices.Delete(missing, i, i+1)
				}
			}

			if len(missing) > 0 {
				t.Errorf("%d words missing from PDF text: %q", len(missing), missing)
			}
		})
	}
}
