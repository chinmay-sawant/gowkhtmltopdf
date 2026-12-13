package layout

import (
	"fmt"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

const (
	stringSetPieceCapacity = 2
)

const (
	contentNormal             = "normal"
	singleQuotedContentMinLen = 2
)

// pseudoContent cascades the CSS content property for ::before/::after on n.
// Supports string literals, attr(name), counter()/counters(), string(name)
// (named strings from string-set, collected in document order below),
// open-quote / close-quote, and none/normal (empty). Wiki hlist separators use
// li::after{content:"\a0 · "}; print external links use
// a.external::after{content:' (' attr(href) ')'}.
func contentNeedsEnv(value string) bool {
	if value == "" {
		return false
	}

	low := strings.ToLower(value)

	return strings.Contains(low, "counter(") ||
		strings.Contains(low, "counters(") ||
		strings.Contains(low, "quote")
}

func (e *engine) pseudoContent(node *html.Node, pseudoEl string) string {
	// content on regular elements (e.g. div with content:none or counter-increment)
	// intentionally has no effect – only ::before/::after generate content.
	// List markers for display:list-item are handled via OpBullet (see inline_paint.go).
	if e == nil || node == nil || (pseudoEl != pseudoBefore && pseudoEl != pseudoAfter) {
		return ""
	}

	ctx := e.pseudoStyleContext()
	best := selectContentDecl(ctx, node, pseudoEl)

	if best == nil {
		// The user-agent sheet gives <q> generated quotes: q::before is
		// open-quote and q::after is close-quote, unless an author rule says
		// otherwise.
		if node.Name == "q" {
			value := cssContentOpenQuoteKeyword
			if pseudoEl == pseudoAfter {
				value = cssContentCloseQuoteKeyword
			}

			return evalContentValueWithTable(value, node, e.contentEnvAt(node, pseudoEl), nil)
		}

		return ""
	}

	var table *namedStringTable

	if strings.Contains(strings.ToLower(best.value), "string(") {
		table = e.documentStringTable(node)
	}

	if !contentNeedsEnv(best.value) {
		return evalContentValueWithTable(best.value, node, nil, table)
	}

	return evalContentValueWithTable(best.value, node, e.contentEnvAt(node, pseudoEl), table)
}

func (e *engine) pseudoContentURL(node *html.Node, pseudoEl string) string {
	if e == nil || node == nil || (pseudoEl != pseudoBefore && pseudoEl != pseudoAfter) {
		return ""
	}

	ctx := e.pseudoStyleContext()

	best := selectContentDecl(ctx, node, pseudoEl)
	if best == nil {
		return ""
	}

	if url, ok := firstCSSUrl(best.value); ok {
		return url
	}

	return ""
}

// pseudoStyleContext is the cascade context used to re-walk sheets for
// generated content (media + @container gates). When e.styles came from a
// container pass, non-matching container content is suppressed here the same
// way colors are.
func (e *engine) pseudoStyleContext() *styleContext {
	media := e.opts.Media
	if media == "" {
		media = "print"
	}

	return &styleContext{ //nolint:exhaustruct // generated-content cascade context
		sheets:     e.opts.Sheets,
		media:      media,
		viewportW:  e.opts.Width,
		viewportH:  e.opts.Height,
		containers: e.containers,
	}
}

// pseudoStyle resolves the used style of generated content against the host
// style. Generated content inherits from its host, then applies declarations
// from the matching pseudo-element rules through the same raw-to-used
// sequence as elements, so custom properties and var() references resolve
// here too.
func (e *engine) pseudoStyle(node *html.Node, pseudoEl string, host ResolvedStyle) *ResolvedStyle {
	if e == nil || node == nil {
		return &host
	}

	ctx := e.pseudoStyleContext()
	raw := cascadePseudoRaw(ctx, node, pseudoEl)

	if len(raw) == 0 {
		return e.stylePtr(node)
	}

	var sty ResolvedStyle

	applyRawToUsed(nil, ctx, &host, &sty, raw)

	return &sty
}

// contentHit is one content: declaration with its cascade priority.
type contentHit struct {
	value          string
	a, b, c, order int
	important      bool
}

// selectContentDecl picks the winning content declaration for the pseudo
// element pe on n.
func selectContentDecl(ctx *styleContext, n *html.Node, pseudoEl string) *contentHit {
	var best *contentHit

	for _, rowH := range ctx.matchedRules(n, pseudoEl) {
		for _, d := range rowH.rule.Decls {
			if !strings.EqualFold(d.Prop, fieldSizingContent) {
				continue
			}

			h := contentHit{value: d.Value, a: rowH.a, b: rowH.b, c: rowH.c, order: rowH.rule.Order, important: d.Important}
			if betterContentHit(h, best) {
				hh := h
				best = &hh
			}
		}
	}

	return best
}

// betterContentHit reports whether candidate outranks best by importance,
// then specificity, then source order.
func betterContentHit(candidate contentHit, best *contentHit) bool {
	if best == nil {
		return true
	}

	if candidate.important != best.important {
		return candidate.important
	}

	if candidate.a != best.a {
		return candidate.a > best.a
	}

	if candidate.b != best.b {
		return candidate.b > best.b
	}

	if candidate.c != best.c {
		return candidate.c > best.c
	}

	return candidate.order >= best.order
}

// parseContentValue evaluates a CSS content list: quoted strings, attr(name),
// counter()/counters(), open-quote/close-quote, and none/normal. Unsupported
// tokens (url(), …) are skipped so we never paint the literal source text
// "attr(href)".
func parseContentValue(value string, node *html.Node) string {
	return evalContentValue(value, node, nil)
}

func evalContentValue(value string, node *html.Node, env *contentEnv) string {
	return evalContentValueWithTable(value, node, env, nil)
}

func evalContentValueWithTable(value string, node *html.Node, env *contentEnv, table *namedStringTable) string {
	value = strings.TrimSpace(value)
	low := strings.ToLower(value)

	if low == displayNone || low == contentNormal || value == "" {
		return ""
	}
	// Fast path: single quoted string.
	if content, ok := singleQuotedContent(value); ok {
		return decodeCSSString(content)
	}

	if env == nil {
		env = defaultContentEnv()
	}

	var boxNode strings.Builder

	idx := 0
	for idx < len(value) {
		next, ok := scanContentToken(value, idx, node, env, table, &boxNode)
		if !ok {
			break
		}

		idx = next
	}

	return boxNode.String()
}

// scanContentToken consumes one token of a content list at idx, appending any
// text to boxNode, and returns the index just past it. ok is false when
// scanning must stop (unbalanced quote).
func scanContentToken(
	value string, idx int, node *html.Node, env *contentEnv, table *namedStringTable, boxNode *strings.Builder,
) (int, bool) {
	idx = skipCSSWhitespace(value, idx)
	if idx >= len(value) {
		return idx, false
	}

	child := value[idx]
	if child == '"' || child == '\'' {
		if end, ok := scanQuotedContent(value, idx+1, child); ok {
			boxNode.WriteString(decodeCSSString(value[idx+1 : end]))

			return end + 1, true
		}

		return idx, false
	}

	if next, ok := scanContentFunction(value, idx, node, env, table, boxNode); ok {
		return next, true
	}

	if isIdentStart(value[idx]) {
		return scanContentIdent(value, idx, env, boxNode), true
	}

	return idx + 1, true
}

func scanContentFunction(
	value string, idx int, node *html.Node, env *contentEnv, table *namedStringTable, boxNode *strings.Builder,
) (int, bool) {
	if !isIdentStart(value[idx]) {
		return 0, false
	}

	nameEnd := skipCSSIdent(value, idx)
	paren := skipCSSWhitespace(value, nameEnd)

	if paren >= len(value) || value[paren] != '(' {
		return 0, false
	}

	name := strings.ToLower(value[idx:nameEnd])

	switch name {
	case "attr":
		val, next := parseAttrToken(value, idx, node)
		boxNode.WriteString(val)

		return next, true
	case "counters":
		text, next := evalCountersFn(value, idx, env)
		boxNode.WriteString(text)

		return next, true
	case "counter":
		text, next := evalCounterFn(value, idx, env)
		boxNode.WriteString(text)

		return next, true
	case "string":
		text, next := evalStringFunction(value, idx, table)
		boxNode.WriteString(text)

		return next, true
	case urlKeyword:
		// content:url() is an image replaced element (minimal: skip text, caller creates OpImage)
		return skipCSSFunction(value, paren+1), true
	default:
		return skipCSSFunction(value, paren+1), true
	}
}

func scanContentIdent(value string, idx int, env *contentEnv, boxNode *strings.Builder) int {
	end := skipCSSIdent(value, idx)
	ident := strings.ToLower(value[idx:end])

	switch ident {
	case cssContentOpenQuote:
		boxNode.WriteString(env.takeOpenQuote())
	case cssContentCloseQuote:
		boxNode.WriteString(env.takeCloseQuote())
	case cssContentNoOpenQuote:
		env.skipOpenQuote()
	case cssContentNoCloseQuote:
		env.skipCloseQuote()
	}

	return end
}

// singleQuotedContent returns the inner text when value is exactly one quoted
// string with no inner unescaped quote.
func singleQuotedContent(value string) (string, bool) {
	if len(value) < singleQuotedContentMinLen {
		return "", false
	}

	q := value[0]
	if (q != '"' && q != '\'') || value[len(value)-1] != q || strings.Contains(value[1:len(value)-1], string(q)) {
		return "", false
	}

	return value[1 : len(value)-1], true
}

// scanQuotedContent finds the closing quote of a string whose opening quote is
// value[open-1], honoring backslash escapes.
func scanQuotedContent(value string, open int, quote byte) (int, bool) {
	jdx := open
	for jdx < len(value) {
		if value[jdx] == '\\' && jdx+1 < len(value) {
			jdx += 2

			continue
		}

		if value[jdx] == quote {
			return jdx, true
		}

		jdx++
	}

	return 0, false
}

// parseAttrToken evaluates attr(...) starting at idx (value[idx:] begins with
// "attr("). Returns the attribute value ("" when absent) and the index just
// past the closing paren.
func parseAttrToken(value string, idx int, node *html.Node) (string, int) {
	arg, next := attrArg(value, idx)

	name := arg
	if sp := strings.IndexAny(arg, " \t,"); sp >= 0 {
		name = arg[:sp]
	}

	name = strings.Trim(name, `"'`)

	val := ""
	if node != nil && name != "" {
		val = node.Attribute(name)
	}

	if next < len(value) && value[next] == ')' {
		next++
	}

	return val, next
}

// attrArg returns the trimmed argument text of the attr(...) call starting at
// idx (value[idx:] begins with "attr(") plus the index just past the closing
// paren (len(value) when unbalanced).
func attrArg(value string, idx int) (string, int) {
	start := idx + len("attr(")

	end, depth := start, 1
	for end < len(value) && depth > 0 {
		if value[end] == '(' {
			depth++
		} else if value[end] == ')' {
			depth--
			if depth == 0 {
				break
			}
		}

		end++
	}

	return strings.TrimSpace(value[start:end]), end
}

// skipCSSFunction returns the index just past the closing paren of the
// function whose opening paren is at start (value[start-1] == '(').
func skipCSSFunction(value string, start int) int {
	depth := 1

	for start < len(value) && depth > 0 {
		switch value[start] {
		case '(':
			depth++
		case ')':
			depth--
		}

		start++
	}

	return start
}

// skipCSSIdent advances idx past a CSS identifier (one word).
func skipCSSIdent(v string, idx int) int {
	for idx < len(v) && isIdentCont(v[idx]) {
		idx++
	}

	return idx
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '-' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentCont(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

// isCSSWhitespace reports whether c is CSS whitespace.
func isCSSWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// skipCSSWhitespace advances idx past CSS whitespace.
func skipCSSWhitespace(v string, idx int) int {
	for idx < len(v) && isCSSWhitespace(v[idx]) {
		idx++
	}

	return idx
}

func decodeCSSString(value string) string {
	var boxNode strings.Builder

	for idx := 0; idx < len(value); idx++ {
		if value[idx] != '\\' || idx+1 >= len(value) {
			boxNode.WriteByte(value[idx])

			continue
		}

		idx++
		if isHex(value[idx]) {
			r, next := decodeHexEscape(value, idx)
			if r != 0 {
				boxNode.WriteRune(r)
			}

			idx = next

			continue
		}

		switch value[idx] {
		case 'n':
			boxNode.WriteByte('\n')
		case 'r':
			boxNode.WriteByte('\r')
		case 't':
			boxNode.WriteByte('\t')
		default:
			boxNode.WriteByte(value[idx])
		}
	}

	return boxNode.String()
}

// decodeHexEscape consumes up to six hex digits at value[start] (the digits
// after a backslash), honors the optional single-whitespace terminator, and
// returns the decoded rune plus the index to resume from.
func decodeHexEscape(value string, start int) (rune, int) {
	jdx := start
	for jdx < len(value) && jdx-start < 6 && isHex(value[jdx]) {
		jdx++
	}

	idx := jdx
	if idx >= len(value) || !isCSSWhitespace(value[idx]) {
		idx--
	}

	var code int

	if _, err := fmt.Sscanf(value[start:jdx], "%x", &code); err != nil {
		return 0, idx
	}

	return rune(code), idx
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// Named-string table for CSS string-set (css-content-3), ported from
// upstream internal/layout/string_set.go and the "string" case in
// upstream internal/layout/pseudo_content.go. The cascade stores the
// used value on ResolvedStyle.StringSet (style_nav_props.go); the
// collector below reads it in document order. The first assignment of a
// name wins. string-set: none clears the table. A declaration the
// strict parser rejects does not write, so a bad token leaves an
// earlier assignment in place. Quoted strings concatenate. content()
// and content(text) read the element's own text; content(before) and
// content(after) read that pseudo-element, or nothing when it has no
// content. Running headers are not painted (no page-margin box
// consumer); content:string(name) on ::before/::after is the painted
// reader here. The table is built fresh for one string() read and
// dropped after, matching upstream documentStringTable; no engine
// field holds it across reads.

// namedStringTable is a per-document named-string store. Names match
// ASCII case-insensitively.
type namedStringTable struct {
	values map[string]string
}

func newNamedStringTable() *namedStringTable {
	return &namedStringTable{values: map[string]string{}}
}

// setFirst records name=value unless name is already present.
func (table *namedStringTable) setFirst(name, value string) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return
	}

	if table.values == nil {
		table.values = map[string]string{}
	}

	if _, present := table.values[key]; present {
		return
	}

	table.values[key] = value
}

// clear drops every name. string-set: none uses this so a later
// string() read does not paint a value assigned earlier.
func (table *namedStringTable) clear() {
	table.values = map[string]string{}
}

// lookup reports the stored used value for name, or "" when absent.
func (table *namedStringTable) lookup(name string) string {
	if table == nil {
		return ""
	}

	return table.values[strings.ToLower(strings.TrimSpace(name))]
}

// stringSetAssignment is one parsed assignment: the lower-cased name
// plus its pieces. Quoted pieces already hold decoded text; content()
// pieces stay symbolic until the element is known.
type stringSetAssignment struct {
	name   string
	pieces []stringSetPiece
}

// stringSetPiece is one term after the name. fn is false for a quoted
// string. keyword is empty for content(), or text, before, after,
// first-letter, or marker.
type stringSetPiece struct {
	literal string
	keyword string
	fn      bool
}

// parseStringSetValue parses a string-set declaration value into used
// assignments in source order. It reports false for anything outside
// the supported syntax, in which case the table stays untouched. none
// and initial are valid and yield zero assignments.
func parseStringSetValue(raw string) ([]stringSetAssignment, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, false
	}

	switch strings.ToLower(trimmed) {
	case "none", resetInitial:
		return nil, true
	case "inherit", resetUnset, "default", "revert", resetRevertLayer:
		return nil, false
	}

	items := splitCommaLayers(trimmed)

	assignments := make([]stringSetAssignment, 0, len(items))

	for _, item := range items {
		assignment, ok := parseStringSetItem(strings.TrimSpace(item))
		if !ok {
			return nil, false
		}

		assignments = append(assignments, assignment)
	}

	return assignments, true
}

// parseStringSetItem parses one comma item: an identifier followed by
// one or more quoted strings or content() terms. A bare identifier
// with no term is invalid, matching upstream ParseStringSet.
//
//nolint:cyclop // parseStringSetItem keeps its decision branches together
func parseStringSetItem(item string) (stringSetAssignment, bool) {
	empty := stringSetAssignment{name: "", pieces: nil}

	nameEnd := skipCSSIdent(item, 0)
	if nameEnd == 0 {
		return empty, false
	}

	name := item[:nameEnd]
	if !isIdentStart(name[0]) || isStringSetReservedName(name) {
		return empty, false
	}

	pieces := make([]stringSetPiece, 0, stringSetPieceCapacity)

	idx := nameEnd

	for {
		idx = skipCSSWhitespace(item, idx)
		if idx >= len(item) {
			break
		}

		if item[idx] == '"' || item[idx] == '\'' {
			end, ok := scanQuotedContent(item, idx+1, item[idx])
			if !ok {
				return empty, false
			}

			pieces = append(pieces, stringSetPiece{
				literal: decodeCSSString(item[idx+1 : end]), keyword: "", fn: false,
			})
			idx = end + 1

			continue
		}

		keyword, next, isFn := scanStringSetContent(item, idx)
		if !isFn {
			return empty, false
		}

		pieces = append(pieces, stringSetPiece{literal: "", keyword: keyword, fn: true})
		idx = next
	}

	if len(pieces) == 0 {
		return empty, false
	}

	return stringSetAssignment{name: strings.ToLower(name), pieces: pieces}, true
}

// isStringSetReservedName reports CSS-wide keywords and none, which
// cannot be string-set names.
func isStringSetReservedName(name string) bool {
	switch strings.ToLower(name) {
	case "none", resetInitial, "inherit", resetUnset, "default", "revert", resetRevertLayer:
		return true
	default:
		return false
	}
}

// scanStringSetContent parses one content() term at idx. The returned
// keyword is empty for content(), which means content(text).
//
//nolint:cyclop // scanStringSetContent keeps its decision branches together
func scanStringSetContent(item string, idx int) (string, int, bool) {
	nameEnd := skipCSSIdent(item, idx)
	if nameEnd == idx || !strings.EqualFold(item[idx:nameEnd], fieldSizingContent) {
		return "", 0, false
	}

	paren := skipCSSWhitespace(item, nameEnd)
	if paren >= len(item) || item[paren] != '(' {
		return "", 0, false
	}

	end := skipCSSFunction(item, paren+1)
	if end <= paren+1 || end > len(item) || item[end-1] != ')' {
		return "", 0, false
	}

	arg := strings.TrimSpace(item[paren+1 : end-1])
	if arg == "" {
		return "", end, true
	}

	switch strings.ToLower(arg) {
	case "text", "before", "after", "first-letter", "marker":
		return strings.ToLower(arg), end, true
	default:
		return "", 0, false
	}
}

// evalStringFunction reads string(name) from the document table. An
// unknown name contributes nothing. The optional first/start/last
// keyword after a comma is accepted and ignored: this canvas keeps
// the first assignment.
func evalStringFunction(value string, idx int, table *namedStringTable) (string, int) {
	nameEnd := skipCSSIdent(value, idx)
	paren := skipCSSWhitespace(value, nameEnd)

	if paren >= len(value) || value[paren] != '(' {
		return "", idx
	}

	next := skipCSSFunction(value, paren+1)
	if next <= paren+1 || next > len(value) || value[next-1] != ')' {
		return "", next
	}

	arg := strings.TrimSpace(value[paren+1 : next-1])
	name := arg

	if comma := strings.IndexByte(arg, ','); comma >= 0 {
		name = strings.TrimSpace(arg[:comma])
	}

	if !stringSetNameOK(name) || table == nil {
		return "", next
	}

	return table.lookup(name), next
}

// stringSetNameOK reports whether name is one CSS identifier.
func stringSetNameOK(name string) bool {
	if name == "" || !isIdentStart(name[0]) {
		return false
	}

	for idx := 1; idx < len(name); idx++ {
		if !isIdentCont(name[idx]) {
			return false
		}
	}

	return true
}

// documentStringTable is the named-string table visible to a string()
// read on stop. Assignments after stop are ignored, so a later
// string-set: none does not erase a reader that already passed.
func (e *engine) documentStringTable(stop *html.Node) *namedStringTable {
	table := newNamedStringTable()
	if e == nil || stop == nil {
		return table
	}

	root := documentRoot(stop)
	root.WalkUntil(func(node *html.Node) bool {
		if node == stop {
			return false
		}

		e.applyStringSet(table, node)

		return true
	})

	return table
}

// applyStringSet records one element's cascaded string-set, if it
// declared one. The first assignment of a name wins; none clears.
// An unparsable stored value is skipped.
//
//nolint:cyclop // applyStringSet keeps its decision branches together
func (e *engine) applyStringSet(table *namedStringTable, node *html.Node) {
	if e == nil || table == nil || node == nil || node.Type != html.ElementNode {
		return
	}

	raw := e.stylePtr(node).StringSet
	if raw == "" {
		return
	}

	if strings.EqualFold(strings.TrimSpace(raw), "none") {
		table.clear()

		return
	}

	assignments, parsed := parseStringSetValue(raw)
	if !parsed {
		// The shared cascade gate accepts a bare name with no term
		// (validStringSetValue in style_nav_props.go), so the winner
		// stored on the style can be a declaration this strict parser
		// rejects. Recover the last valid declaration from the sheets
		// and inline style so malformed input keeps the earlier valid
		// value, as the cascade rules require.
		raw, parsed = e.lastValidStringSetRaw(node)
		if !parsed {
			return
		}

		if strings.EqualFold(strings.TrimSpace(raw), "none") {
			table.clear()

			return
		}

		assignments, parsed = parseStringSetValue(raw)
		if !parsed {
			return
		}
	}

	for _, assignment := range assignments {
		table.setFirst(assignment.name, e.resolveStringSetAssignment(node, assignment))
	}
}

// lastValidStringSetRaw returns the winning string-set declaration for
// node among declarations the strict parser accepts (or none), ranked
// like the cascade: importance, then specificity, then source order,
// with inline style on top. It mirrors winningPropHit and
// winningInlinePropHit in counter.go with a validity filter.
func (e *engine) lastValidStringSetRaw(node *html.Node) (string, bool) {
	ctx := e.pseudoStyleContext()

	var best *contentHit

	consider := func(hit contentHit) {
		if !strings.EqualFold(strings.TrimSpace(hit.value), "none") {
			if _, ok := parseStringSetValue(hit.value); !ok {
				return
			}
		}

		if betterContentHit(hit, best) {
			copied := hit
			best = &copied
		}
	}

	for _, rowH := range ctx.matchedRules(node, "") {
		for _, decl := range rowH.rule.Decls {
			if !strings.EqualFold(decl.Prop, "string-set") {
				continue
			}

			consider(contentHit{
				value: decl.Value, a: rowH.a, b: rowH.b, c: rowH.c,
				order: rowH.rule.Order, important: decl.Important,
			})
		}
	}

	for _, decl := range css.ParseInline(node.Attribute("style")) {
		if !strings.EqualFold(decl.Prop, "string-set") {
			continue
		}

		consider(contentHit{
			value: decl.Value, a: inlineStylePriority, b: 0, c: 0,
			order: inlineStylePriority, important: decl.Important,
		})
	}

	if best == nil {
		return "", false
	}

	return best.value, true
}

// resolveStringSetAssignment turns one parsed assignment into the text
// string() will paint. Quoted pieces are already decoded; content()
// reads the element.
func (e *engine) resolveStringSetAssignment(node *html.Node, assignment stringSetAssignment) string {
	var built strings.Builder

	for _, piece := range assignment.pieces {
		if !piece.fn {
			built.WriteString(piece.literal)

			continue
		}

		built.WriteString(e.stringSetKeywordText(node, piece.keyword))
	}

	return built.String()
}

// stringSetKeywordText resolves one content() argument. An empty
// keyword is content(), which reads the same text as content(text).
func (e *engine) stringSetKeywordText(node *html.Node, keyword string) string {
	switch keyword {
	case "", "text":
		return stringSetElementText(node)
	case "before":
		return e.stringSetPseudoText(node, pseudoBefore)
	case "after":
		return e.stringSetPseudoText(node, pseudoAfter)
	case "first-letter":
		text := stringSetElementText(node)
		if text == "" {
			return ""
		}

		return string([]rune(text)[:1])
	default:
		return ""
	}
}

// stringSetElementText returns the whitespace-collapsed text of node.
func stringSetElementText(node *html.Node) string {
	if node == nil {
		return ""
	}

	return strings.Join(strings.Fields(node.TextContent()), " ")
}

// stringSetPseudoText reads ::before or ::after for content(before)
// and content(after). A pseudo that itself calls string() contributes
// nothing, so building the table cannot recurse through the same
// reader.
func (e *engine) stringSetPseudoText(node *html.Node, pseudo string) string {
	if e == nil || node == nil {
		return ""
	}

	best := selectContentDecl(e.pseudoStyleContext(), node, pseudo)
	if best == nil || strings.Contains(strings.ToLower(best.value), "string(") {
		return ""
	}

	if contentNeedsEnv(best.value) {
		return evalContentValue(best.value, node, e.contentEnvAt(node, pseudo))
	}

	return evalContentValue(best.value, node, nil)
}

// Keywords of the built-in q::before and q::after rules.
const (
	cssContentOpenQuoteKeyword  = "open-quote"
	cssContentCloseQuoteKeyword = "close-quote"
)
