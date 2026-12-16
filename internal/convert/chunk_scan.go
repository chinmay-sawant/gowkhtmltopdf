package convert

import (
	"bytes"
	"strings"
)

const (
	chunkMinSections   = 4
	chunkMinHTMLBytes  = 4096
	htmlCommentOpenLen = 4 // len("<!--")
	htmlCommentEndLen  = 3 // len("-->")
	htmlClosePrefixLen = 2 // len("</")
	cssCommentDelimLen = 2 // len("/*") and len("*/")
	specClassWeight    = 100
	specIDWeight       = 10000

	htmlTagBody  = "body"
	htmlTagHTML  = "html"
	htmlTagBase  = "base"
	htmlTagLink  = "link"
	htmlTagTitle = "title"
	cssValPage   = "page"
)

type htmlSectionSpan struct {
	start   int
	end     int
	tag     string
	id      string
	classes []string
	style   string
}

type scannedChunkDoc struct {
	headPrefix []byte // bytes before <body...>
	bodyOpen   []byte // exact <body...> opening tag
	cssText    string // concatenated <style> blocks inside <head>
	sections   []htmlSectionSpan
}

// scanChunkableDocument performs a fast, single-pass scan over raw HTML to
// locate <head>, inline <style> blocks, <body>, and direct child elements of
// <body> without constructing a full DOM tree. It fails closed (ok=false) on
// external stylesheets, <base>, <style> inside <body>, bare body text, or
// malformed nesting.
func scanChunkableDocument(raw []byte) (scannedChunkDoc, bool) {
	var zero scannedChunkDoc

	if len(raw) < chunkMinHTMLBytes {
		return zero, false
	}

	bodyStart, bodyEnd, cssText, headOK := scanHeadUntilBody(raw)
	if !headOK {
		return zero, false
	}

	sections, bodyOK := scanBodyDirectChildren(raw, bodyEnd)
	if !bodyOK || len(sections) < chunkMinSections {
		return zero, false
	}

	return scannedChunkDoc{
		headPrefix: raw[:bodyStart],
		bodyOpen:   raw[bodyStart:bodyEnd],
		cssText:    cssText,
		sections:   sections,
	}, true
}

//nolint:cyclop,funlen,gocognit // streaming HTML head scanner up to <body>
func scanHeadUntilBody(raw []byte) (int, int, string, bool) {
	var (
		cssBuf strings.Builder
		pos    int
	)

	for pos < len(raw) {
		ltOff := bytes.IndexByte(raw[pos:], '<')
		if ltOff < 0 {
			return 0, 0, "", false
		}

		pos += ltOff

		if nextPos, skipped, ok := skipHTMLCommentOrDecl(raw, pos); skipped {
			if !ok {
				return 0, 0, "", false
			}

			pos = nextPos

			continue
		}

		tagEnd, ok := findTagEnd(raw, pos)
		if !ok {
			return 0, 0, "", false
		}

		tagName, closing, selfClosing, attrBytes := parseTagHeader(raw[pos+1 : tagEnd])
		if tagName == "" {
			return 0, 0, "", false
		}

		switch tagName {
		case htmlTagBase:
			return 0, 0, "", false
		case htmlTagLink:
			if !closing && linkLooksLikeStylesheet(attrBytes) {
				return 0, 0, "", false
			}
		case "style":
			if !closing && !selfClosing {
				nextPos, content, found := consumeRawTextTag(raw, tagEnd+1, "style")
				if !found {
					return 0, 0, "", false
				}

				if cssBuf.Len() > 0 {
					cssBuf.WriteByte('\n')
				}

				cssBuf.Write(content)

				pos = nextPos

				continue
			}
		case "script":
			if !closing && !selfClosing {
				nextPos, _, found := consumeRawTextTag(raw, tagEnd+1, "script")
				if !found {
					return 0, 0, "", false
				}

				pos = nextPos

				continue
			}
		case htmlTagBody:
			if closing {
				return 0, 0, "", false
			}

			if bodyStyle := extractAttrCI(attrBytes, "style"); bodyStyle != "" {
				if hasForbiddenBodyDecl(bodyStyle) {
					return 0, 0, "", false
				}
			}

			return pos, tagEnd + 1, cssBuf.String(), true
		}

		pos = tagEnd + 1
	}

	return 0, 0, "", false
}

func skipHTMLCommentOrDecl(raw []byte, pos int) (int, bool, bool) {
	if bytes.HasPrefix(raw[pos:], []byte("<!--")) {
		end := bytes.Index(raw[pos+htmlCommentOpenLen:], []byte("-->"))
		if end < 0 {
			return 0, true, false
		}

		return pos + htmlCommentOpenLen + end + htmlCommentEndLen, true, true
	}

	if bytes.HasPrefix(raw[pos:], []byte("<!")) || bytes.HasPrefix(raw[pos:], []byte("<?")) {
		gtIdx := bytes.IndexByte(raw[pos:], '>')
		if gtIdx < 0 {
			return 0, true, false
		}

		return pos + gtIdx + 1, true, true
	}

	return pos, false, true
}

func consumeRawTextTag(raw []byte, start int, tag string) (int, []byte, bool) {
	closeIdx := indexClosingTagCI(raw, start, tag)
	if closeIdx < 0 {
		return 0, nil, false
	}

	closeGT := bytes.IndexByte(raw[closeIdx:], '>')
	if closeGT < 0 {
		return 0, nil, false
	}

	return closeIdx + closeGT + 1, raw[start:closeIdx], true
}

//nolint:cyclop,funlen,gocognit // streaming direct-child element scanner inside <body>
func scanBodyDirectChildren(raw []byte, pos int) ([]htmlSectionSpan, bool) {
	var (
		sections []htmlSectionSpan
		stack    []string
		cur      htmlSectionSpan
	)

	for pos < len(raw) {
		ltOff := bytes.IndexByte(raw[pos:], '<')
		if ltOff < 0 {
			return sections, len(stack) == 0 && len(bytes.TrimSpace(raw[pos:])) == 0
		}

		if len(stack) == 0 && len(bytes.TrimSpace(raw[pos:pos+ltOff])) > 0 {
			return nil, false
		}

		pos += ltOff

		if nextPos, skipped, ok := skipHTMLCommentOrDecl(raw, pos); skipped {
			if !ok {
				return nil, false
			}

			pos = nextPos

			continue
		}

		tagEnd, ok := findTagEnd(raw, pos)
		if !ok {
			return nil, false
		}

		tagName, closing, selfClosing, attrBytes := parseTagHeader(raw[pos+1 : tagEnd])
		if tagName == "" {
			return nil, false
		}

		if closing {
			done, valid := handleBodyClosingTag(tagName, tagEnd+1, &stack, &cur, &sections)
			if !valid {
				return nil, false
			}

			if done {
				return sections, true
			}

			pos = tagEnd + 1

			continue
		}

		if tagName == "style" || tagName == htmlTagLink || tagName == htmlTagBase || tagName == "script" {
			return nil, false
		}

		if (tagName == "textarea" || tagName == htmlTagTitle) && !selfClosing {
			nextPos, _, found := consumeRawTextTag(raw, tagEnd+1, tagName)
			if !found {
				return nil, false
			}

			pos = nextPos

			continue
		}

		isVoid := selfClosing || isHTMLVoidTag(tagName)

		if len(stack) == 0 {
			cur = htmlSectionSpan{
				start:   pos,
				end:     tagEnd + 1,
				tag:     tagName,
				id:      extractAttrCI(attrBytes, "id"),
				classes: strings.Fields(extractAttrCI(attrBytes, "class")),
				style:   extractAttrCI(attrBytes, "style"),
			}

			if isVoid {
				sections = append(sections, cur)
			} else {
				stack = append(stack, tagName)
			}
		} else if !isVoid {
			stack = append(stack, tagName)
		}

		pos = tagEnd + 1
	}

	return sections, len(stack) == 0
}

func handleBodyClosingTag(
	tagName string,
	afterTag int,
	stack *[]string,
	cur *htmlSectionSpan,
	sections *[]htmlSectionSpan,
) (bool, bool) {
	if tagName == htmlTagBody || tagName == htmlTagHTML {
		return true, len(*stack) == 0
	}

	if len(*stack) == 0 {
		return false, false
	}

	matchIdx := -1

	for idx := len(*stack) - 1; idx >= 0; idx-- {
		if (*stack)[idx] == tagName {
			matchIdx = idx

			break
		}
	}

	if matchIdx < 0 {
		return false, false
	}

	*stack = (*stack)[:matchIdx]
	if len(*stack) == 0 {
		cur.end = afterTag
		*sections = append(*sections, *cur)
	}

	return false, true
}

func findTagEnd(raw []byte, start int) (int, bool) {
	var quote byte

	for idx := start + 1; idx < len(raw); idx++ {
		curByte := raw[idx]
		if quote != 0 {
			if curByte == quote {
				quote = 0
			}

			continue
		}

		if curByte == '"' || curByte == '\'' {
			quote = curByte

			continue
		}

		if curByte == '>' {
			return idx, true
		}
	}

	return -1, false
}

func parseTagHeader(inner []byte) (string, bool, bool, []byte) {
	trimmed := bytes.TrimSpace(inner)
	if len(trimmed) == 0 {
		return "", false, false, nil
	}

	closing := false
	if trimmed[0] == '/' {
		closing = true
		trimmed = bytes.TrimSpace(trimmed[1:])
	}

	selfClosing := false
	if !closing && len(trimmed) > 0 && trimmed[len(trimmed)-1] == '/' {
		selfClosing = true
		trimmed = bytes.TrimSpace(trimmed[:len(trimmed)-1])
	}

	nameEnd := 0
	for nameEnd < len(trimmed) && !isASCIIWS(trimmed[nameEnd]) && trimmed[nameEnd] != '/' {
		nameEnd++
	}

	if nameEnd == 0 {
		return "", false, false, nil
	}

	return strings.ToLower(string(trimmed[:nameEnd])), closing, selfClosing, trimmed[nameEnd:]
}

func indexClosingTagCI(raw []byte, start int, tag string) int {
	needleLen := len(tag) + htmlClosePrefixLen

	for idx := start; idx+needleLen <= len(raw); idx++ {
		if raw[idx] != '<' || raw[idx+1] != '/' {
			continue
		}

		if !equalFoldASCII(raw[idx+htmlClosePrefixLen:idx+needleLen], tag) {
			continue
		}

		if idx+needleLen < len(raw) {
			next := raw[idx+needleLen]
			if next != '>' && !isASCIIWS(next) {
				continue
			}
		}

		return idx
	}

	return -1
}

func equalFoldASCII(raw []byte, lower string) bool {
	if len(raw) != len(lower) {
		return false
	}

	for idx := range raw {
		curByte := raw[idx]
		if curByte >= 'A' && curByte <= 'Z' {
			curByte += 'a' - 'A'
		}

		if curByte != lower[idx] {
			return false
		}
	}

	return true
}

func isHTMLVoidTag(tag string) bool {
	switch tag {
	case "area", htmlTagBase, "br", "col", "embed", "hr", "img", "input",
		htmlTagLink, "meta", "param", "source", "track", "wbr":
		return true
	default:
		return false
	}
}

func linkLooksLikeStylesheet(attrs []byte) bool {
	rel := strings.ToLower(extractAttrCI(attrs, "rel"))

	return strings.Contains(rel, "stylesheet")
}

func extractAttrCI(attrs []byte, name string) string {
	pos := 0
	for pos < len(attrs) {
		pos = skipASCIIWS(attrs, pos)
		if pos >= len(attrs) {
			break
		}

		keyStart := pos

		for pos < len(attrs) && attrs[pos] != '=' && !isASCIIWS(attrs[pos]) && attrs[pos] != '/' {
			pos++
		}

		key := attrs[keyStart:pos]
		pos = skipASCIIWS(attrs, pos)

		var val []byte

		if pos < len(attrs) && attrs[pos] == '=' {
			val, pos = readAttrValue(attrs, pos+1)
		}

		if equalFoldASCII(key, name) {
			return string(val)
		}
	}

	return ""
}

func skipASCIIWS(buf []byte, pos int) int {
	for pos < len(buf) && isASCIIWS(buf[pos]) {
		pos++
	}

	return pos
}

func readAttrValue(attrs []byte, pos int) ([]byte, int) {
	pos = skipASCIIWS(attrs, pos)
	if pos >= len(attrs) {
		return nil, pos
	}

	if attrs[pos] == '"' || attrs[pos] == '\'' {
		quote := attrs[pos]
		pos++
		valStart := pos

		for pos < len(attrs) && attrs[pos] != quote {
			pos++
		}

		val := attrs[valStart:pos]

		if pos < len(attrs) {
			pos++
		}

		return val, pos
	}

	valStart := pos

	for pos < len(attrs) && !isASCIIWS(attrs[pos]) {
		pos++
	}

	return attrs[valStart:pos], pos
}

func isASCIIWS(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\f'
}

// --- CSS safety & hard page-break verification ---

type simpleSectionSelector struct {
	tag     string
	id      string
	classes []string
	spec    int
}

type sectionBreakRule struct {
	sel         simpleSectionSelector
	breakBefore string
	breakAfter  string
	order       int
}

// verifyChunkSafety checks that the stylesheet has no cross-chunk dependencies
// and that every adjacent pair of top-level body sections is separated by a
// guaranteed hard page break.
//
//nolint:cyclop,funlen // fail-closed CSS rule safety audit
func verifyChunkSafety(doc scannedChunkDoc) bool {
	css := stripCSSComments(doc.cssText)
	lowerCSS := strings.ToLower(css)

	// Reject any cross-chunk / document-global CSS features.
	forbiddenTokens := []string{
		"@import",
		"running(",
		"string-set",
		"flow-from",
		"copy-into",
		"footnote",
		"background-attachment",
		"anchor-name",
		"position-anchor",
		"counter-reset",
		"counter-increment",
		"counter-set",
		"counter(",
		"counters(",
		"target-counter",
	}
	for _, tok := range forbiddenTokens {
		if strings.Contains(lowerCSS, tok) {
			return false
		}
	}

	// Build a fast set of section tags/classes/ids so positional selectors can
	// be verified not to target direct children of <body>.
	secTags := make(map[string]bool)
	secClasses := make(map[string]bool)
	secIDs := make(map[string]bool)

	for i := range doc.sections {
		sec := &doc.sections[i]
		secTags[sec.tag] = true

		if sec.id != "" {
			secIDs[sec.id] = true
		}

		for _, cls := range sec.classes {
			secClasses[cls] = true
		}

		if sec.style != "" && hasForbiddenInlineStyle(sec.style) {
			return false
		}
	}

	var breakRules []sectionBreakRule

	ruleOrder := 0
	if !walkCSSRules(css, secTags, secClasses, secIDs, &breakRules, &ruleOrder) {
		return false
	}

	// Verify guaranteed hard page break at every boundary i (between i-1 and i).
	for i := 1; i < len(doc.sections); i++ {
		before := effectiveSectionBreak(&doc.sections[i], breakRules, true)
		after := effectiveSectionBreak(&doc.sections[i-1], breakRules, false)

		if !isHardPageBreak(before) && !isHardPageBreak(after) {
			return false
		}
	}

	return true
}

func stripCSSComments(css string) string {
	var out strings.Builder

	out.Grow(len(css))

	for idx := 0; idx < len(css); {
		if idx+1 < len(css) && css[idx] == '/' && css[idx+1] == '*' {
			end := strings.Index(css[idx+cssCommentDelimLen:], "*/")
			if end < 0 {
				break
			}

			idx += cssCommentDelimLen + end + cssCommentDelimLen

			continue
		}

		out.WriteByte(css[idx])

		idx++
	}

	return out.String()
}

//nolint:cyclop // CSS block parser for safety checks
func walkCSSRules(
	css string,
	secTags, secClasses, secIDs map[string]bool,
	breakRules *[]sectionBreakRule,
	order *int,
) bool {
	pos := 0
	for pos < len(css) {
		for pos < len(css) && (isASCIIWS(css[pos]) || css[pos] == ';') {
			pos++
		}

		if pos >= len(css) {
			break
		}

		openBrace, semi := findNextCSSDelimiter(css, pos)
		if semi >= 0 {
			pos = semi + 1

			continue
		}

		if openBrace < 0 {
			break
		}

		closeBrace := findMatchingBrace(css, openBrace)
		if closeBrace < 0 {
			return false
		}

		prelude := strings.TrimSpace(css[pos:openBrace])
		body := css[openBrace+1 : closeBrace]
		pos = closeBrace + 1

		lowerPrelude := strings.ToLower(prelude)
		if strings.HasPrefix(lowerPrelude, "@") {
			if !walkCSSAtRule(lowerPrelude, body, secTags, secClasses, secIDs, breakRules, order) {
				return false
			}

			continue
		}

		if !inspectStyleRule(prelude, body, secTags, secClasses, secIDs, breakRules, order) {
			return false
		}
	}

	return true
}

func findNextCSSDelimiter(css string, start int) (int, int) {
	for idx := start; idx < len(css); idx++ {
		if css[idx] == '{' {
			return idx, -1
		}

		if css[idx] == ';' {
			return -1, idx
		}
	}

	return -1, -1
}

func walkCSSAtRule(
	lowerPrelude, body string,
	secTags, secClasses, secIDs map[string]bool,
	breakRules *[]sectionBreakRule,
	order *int,
) bool {
	if strings.HasPrefix(lowerPrelude, "@page") {
		pageSel := strings.TrimSpace(lowerPrelude[len("@page"):])

		return pageSel == ""
	}

	if strings.HasPrefix(lowerPrelude, "@font-face") || strings.HasPrefix(lowerPrelude, "@keyframes") {
		return true
	}

	if strings.HasPrefix(lowerPrelude, "@media") ||
		strings.HasPrefix(lowerPrelude, "@supports") ||
		strings.HasPrefix(lowerPrelude, "@layer") {
		return walkCSSRules(body, secTags, secClasses, secIDs, breakRules, order)
	}

	return false
}

//nolint:cyclop // quote-aware brace matcher
func findMatchingBrace(css string, open int) int {
	depth := 0

	var quote byte

	for idx := open; idx < len(css); idx++ {
		curByte := css[idx]
		if quote != 0 {
			if curByte == '\\' && idx+1 < len(css) {
				idx++

				continue
			}

			if curByte == quote {
				quote = 0
			}

			continue
		}

		if curByte == '"' || curByte == '\'' {
			quote = curByte

			continue
		}

		if curByte == '{' {
			depth++
		} else if curByte == '}' {
			depth--
			if depth == 0 {
				return idx
			}
		}
	}

	return -1
}

//nolint:cyclop // inspects one CSS rule for safety and page-break declarations
func inspectStyleRule(
	prelude, body string,
	secTags, secClasses, secIDs map[string]bool,
	breakRules *[]sectionBreakRule,
	order *int,
) bool {
	decls := parseSimpleDecls(body)
	for prop, val := range decls {
		if prop == "position" && strings.Contains(val, "fixed") {
			return false
		}

		if prop == cssValPage && val != "auto" && val != "" {
			return false
		}
	}

	bBefore := firstNonEmpty(decls["break-before"], decls["page-break-before"])
	bAfter := firstNonEmpty(decls["break-after"], decls["page-break-after"])

	for _, rawSel := range splitTopLevelCommas(prelude) {
		sel := strings.TrimSpace(rawSel)
		if sel == "" {
			continue
		}

		lowerSel := strings.ToLower(sel)

		// Reject rules that style body/html with document-height-dependent chrome
		// or non-block layout modes.
		if selectorTargetsRootOrBody(lowerSel) && hasForbiddenBodyDeclsMap(decls) {
			return false
		}

		// Reject sibling/positional selectors that could inspect direct children of <body>.
		if selectorHasCrossChunkDependency(lowerSel, secTags, secClasses, secIDs) {
			return false
		}

		if bBefore != "" || bAfter != "" {
			parsed, ok := parseSimpleSectionSelector(sel)
			if !ok {
				// Fail closed if a complex selector clears a section break.
				if !isHardPageBreak(bBefore) && !isHardPageBreak(bAfter) {
					return false
				}

				continue
			}

			*order++
			*breakRules = append(*breakRules, sectionBreakRule{
				sel:         parsed,
				breakBefore: bBefore,
				breakAfter:  bAfter,
				order:       *order,
			})
		}
	}

	return true
}

func selectorTargetsRootOrBody(lowerSel string) bool {
	for _, part := range strings.Fields(strings.NewReplacer(">", " ", "+", " ", "~", " ").Replace(lowerSel)) {
		base := part
		if idx := strings.IndexAny(base, ".#:["); idx >= 0 {
			base = base[:idx]
		}

		if base == htmlTagBody || base == htmlTagHTML {
			return true
		}
	}

	return false
}

func hasForbiddenBodyDeclsMap(decls map[string]string) bool {
	for prop, val := range decls {
		switch prop {
		case "display":
			if val != "block" && val != "" {
				return true
			}
		case "column-count", "columns", "border", "border-top", "border-bottom",
			"border-left", "border-right", "box-shadow", "background-image",
			"height", "min-height", "max-height", "writing-mode":
			return true
		case "background":
			if strings.Contains(val, "gradient") || strings.Contains(val, "url(") {
				return true
			}
		}
	}

	return false
}

func hasForbiddenBodyDecl(inlineStyle string) bool {
	return hasForbiddenBodyDeclsMap(parseSimpleDecls(inlineStyle))
}

func hasForbiddenInlineStyle(inlineStyle string) bool {
	lower := strings.ToLower(inlineStyle)
	forbidden := []string{
		"fixed", "running(", "counter-", "counter(",
		"footnote", "anchor-name", "flow-from", "copy-into",
	}

	for _, tok := range forbidden {
		if strings.Contains(lower, tok) {
			return true
		}
	}

	return false
}

func tokenHasPositionalPseudo(tok string) bool {
	return tok == "+" || tok == "~" ||
		strings.Contains(tok, ":nth-") ||
		strings.Contains(tok, ":first-child") ||
		strings.Contains(tok, ":last-child") ||
		strings.Contains(tok, ":only-child") ||
		strings.Contains(tok, ":first-of-type") ||
		strings.Contains(tok, ":last-of-type") ||
		strings.Contains(tok, ":only-of-type")
}

// selectorHasCrossChunkDependency reports whether a selector uses sibling or
// child-index matching on a compound that could match a top-level <body> child.
//
//nolint:cyclop // handles sibling combinators and positional pseudos
func selectorHasCrossChunkDependency(lowerSel string, secTags, secClasses, secIDs map[string]bool) bool {
	if !strings.ContainsAny(lowerSel, "+~") && !tokenHasPositionalPseudo(lowerSel) {
		return false
	}

	tokens := splitSelectorCompounds(lowerSel)
	for idx, tok := range tokens {
		if !tokenHasPositionalPseudo(tok) {
			continue
		}

		if idx == 0 || prevTokenIsBodyOrHTML(tokens, idx) {
			return true
		}

		if tok == "+" || tok == "~" {
			if idx+1 >= len(tokens) ||
				compoundMayMatchSection(tokens[idx-1], secTags, secClasses, secIDs) ||
				compoundMayMatchSection(tokens[idx+1], secTags, secClasses, secIDs) {
				return true
			}

			continue
		}

		if compoundMayMatchSection(tok, secTags, secClasses, secIDs) {
			return true
		}
	}

	return false
}

func prevTokenIsBodyOrHTML(tokens []string, idx int) bool {
	prev := tokens[idx-1]
	if prev == htmlTagBody || prev == htmlTagHTML {
		return true
	}

	return prev == ">" && idx >= 2 && (tokens[idx-2] == htmlTagBody || tokens[idx-2] == htmlTagHTML)
}

//nolint:cyclop // tracks paren/bracket depth while splitting selector compounds
func splitSelectorCompounds(sel string) []string {
	var (
		out   []string
		cur   strings.Builder
		depth int
	)

	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}

	for idx := range len(sel) {
		curByte := sel[idx]
		if curByte == '(' || curByte == '[' {
			depth++

			cur.WriteByte(curByte)

			continue
		}

		if curByte == ')' || curByte == ']' {
			if depth > 0 {
				depth--
			}

			cur.WriteByte(curByte)

			continue
		}

		if depth == 0 && (isASCIIWS(curByte) || curByte == '>' || curByte == '+' || curByte == '~') {
			flush()

			if !isASCIIWS(curByte) {
				out = append(out, string(curByte))
			}

			continue
		}

		cur.WriteByte(curByte)
	}

	flush()

	return out
}

//nolint:cyclop // checks tag, id, and class intersection against body sections
func compoundMayMatchSection(compound string, secTags, secClasses, secIDs map[string]bool) bool {
	base := compound
	if idx := strings.IndexByte(base, ':'); idx >= 0 {
		base = base[:idx]
	}

	if idx := strings.IndexByte(base, '['); idx >= 0 {
		base = base[:idx]
	}

	if base == "" || base == "*" {
		return true
	}

	parsed, ok := parseSimpleSectionSelector(base)
	if !ok {
		return true
	}

	if (parsed.tag != "" && !secTags[parsed.tag]) || (parsed.id != "" && !secIDs[parsed.id]) {
		return false
	}

	for _, cls := range parsed.classes {
		if !secClasses[cls] {
			return false
		}
	}

	return true
}

func splitTopLevelCommas(raw string) []string {
	var (
		out   []string
		start int
		depth int
	)

	for idx := range len(raw) {
		switch raw[idx] {
		case '(', '[':
			depth++
		case ')', ']':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				out = append(out, raw[start:idx])
				start = idx + 1
			}
		}
	}

	out = append(out, raw[start:])

	return out
}

func parseSimpleDecls(body string) map[string]string {
	decls := make(map[string]string)

	for _, item := range strings.Split(body, ";") {
		colon := strings.IndexByte(item, ':')
		if colon < 0 {
			continue
		}

		prop := strings.ToLower(strings.TrimSpace(item[:colon]))
		val := strings.ToLower(strings.TrimSpace(item[colon+1:]))
		val = strings.TrimSpace(strings.TrimSuffix(val, "!important"))

		if prop != "" {
			decls[prop] = val
		}
	}

	return decls
}

func stripBodyPrefix(sel string) string {
	sel = strings.TrimSpace(sel)
	lower := strings.ToLower(sel)

	if strings.HasPrefix(lower, "body>") {
		return strings.TrimSpace(sel[len("body>"):])
	}

	if strings.HasPrefix(lower, "body ") {
		rest := strings.TrimSpace(sel[len("body "):])

		return strings.TrimSpace(strings.TrimPrefix(rest, ">"))
	}

	return sel
}

//nolint:cyclop // parses simple tag/class/id compound selector
func parseSimpleSectionSelector(sel string) (simpleSectionSelector, bool) {
	var zero simpleSectionSelector

	sel = stripBodyPrefix(sel)
	if sel == "" || strings.ContainsAny(sel, " \t\n\r>+~[:") {
		return zero, false
	}

	var out simpleSectionSelector

	idx := 0
	for idx < len(sel) {
		prefix := sel[idx]
		if prefix == '.' || prefix == '#' {
			idx++
		}

		start := idx

		for idx < len(sel) && sel[idx] != '.' && sel[idx] != '#' {
			idx++
		}

		if idx == start {
			return zero, false
		}

		part := sel[start:idx]

		switch prefix {
		case '.':
			out.classes = append(out.classes, part)
			out.spec += specClassWeight
		case '#':
			out.id = part
			out.spec += specIDWeight
		default:
			tag := strings.ToLower(part)
			if tag != "*" {
				out.tag = tag
				out.spec++
			}
		}
	}

	return out, true
}

func (s simpleSectionSelector) matches(sec *htmlSectionSpan) bool {
	if s.tag != "" && s.tag != sec.tag {
		return false
	}

	if s.id != "" && s.id != sec.id {
		return false
	}

	for _, want := range s.classes {
		found := false

		for _, have := range sec.classes {
			if have == want {
				found = true

				break
			}
		}

		if !found {
			return false
		}
	}

	return true
}

func effectiveSectionBreak(sec *htmlSectionSpan, rules []sectionBreakRule, before bool) string {
	bestSpec := -1
	bestOrder := -1
	bestVal := ""

	for _, rule := range rules {
		val := rule.breakAfter
		if before {
			val = rule.breakBefore
		}

		if val == "" || !rule.sel.matches(sec) {
			continue
		}

		if rule.sel.spec > bestSpec || (rule.sel.spec == bestSpec && rule.order > bestOrder) {
			bestSpec = rule.sel.spec
			bestOrder = rule.order
			bestVal = val
		}
	}

	if inlineVal := inlineSectionBreak(sec.style, before); inlineVal != "" {
		return inlineVal
	}

	return bestVal
}

func inlineSectionBreak(style string, before bool) string {
	if style == "" {
		return ""
	}

	decls := parseSimpleDecls(style)
	if before {
		return firstNonEmpty(decls["break-before"], decls["page-break-before"])
	}

	return firstNonEmpty(decls["break-after"], decls["page-break-after"])
}

func isHardPageBreak(val string) bool {
	return val == "always" || val == cssValPage
}
