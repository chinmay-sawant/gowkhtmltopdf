package pdfdom

import "strings"

// Selector is a parsed CSS selector used for --exclude-from-outline matching.
type Selector struct {
	parts []selectorPart
}

type selectorPart struct {
	combinator byte // 0 = rightmost, ' ' = descendant, '>' = child
	tag        string
	id         string
	classes    []string
	attrs      []attrMatch
}

type attrMatch struct {
	name  string
	op    string // "", "=", "~=", "^=", "$=", "*="
	value string
}

// ParseSelectors parses a comma-separated CSS selector list.
func ParseSelectors(raw string) ([]Selector, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, false
	}

	segments := strings.Split(raw, ",")
	out := make([]Selector, 0, len(segments))

	for _, seg := range segments {
		sel, ok := parseOneSelector(seg)
		if !ok {
			return nil, false
		}

		out = append(out, sel)
	}

	return out, len(out) > 0
}

// Match reports whether node matches selector sel.
func Match(sel Selector, node *Node) bool {
	if node == nil || node.Type != ElementNode || len(sel.parts) == 0 {
		return false
	}

	return matchParts(sel.parts, len(sel.parts)-1, node)
}

func matchParts(parts []selectorPart, idx int, node *Node) bool {
	if node == nil || node.Type != ElementNode || !matchCompound(parts[idx], node) {
		return false
	}

	if idx == 0 {
		return true
	}

	comb := parts[idx-1].combinator
	if comb == '>' {
		return matchParts(parts, idx-1, node.Parent)
	}

	for cur := node.Parent; cur != nil; cur = cur.Parent {
		if matchParts(parts, idx-1, cur) {
			return true
		}
	}

	return false
}

func matchCompound(part selectorPart, node *Node) bool {
	if part.tag != "" && part.tag != "*" && !strings.EqualFold(node.Name, part.tag) {
		return false
	}

	if part.id != "" && node.Attribute("id") != part.id {
		return false
	}

	for _, cls := range part.classes {
		if !node.HasClass(cls) {
			return false
		}
	}

	for _, attr := range part.attrs {
		if !matchAttr(attr, node) {
			return false
		}
	}

	return true
}

func matchAttr(attr attrMatch, node *Node) bool {
	if node == nil || node.Attrs == nil {
		return false
	}

	got, exists := node.Attrs[attr.name]
	if !exists {
		return false
	}

	return matchAttrOp(attr.op, got, attr.value)
}

func matchAttrOp(matchOp, got, want string) bool {
	switch matchOp {
	case "":
		return true
	case "=":
		return got == want
	case "~=":
		return matchAttrWord(got, want)
	default:
		return matchAttrSubstring(matchOp, got, want)
	}
}

func matchAttrSubstring(matchOp, got, want string) bool {
	if want == "" {
		return false
	}

	switch matchOp {
	case "^=":
		return strings.HasPrefix(got, want)
	case "$=":
		return strings.HasSuffix(got, want)
	case "*=":
		return strings.Contains(got, want)
	default:
		return false
	}
}

func matchAttrWord(got, want string) bool {
	for _, tok := range strings.Fields(got) {
		if tok == want {
			return true
		}
	}

	return false
}

func parseOneSelector(raw string) (Selector, bool) {
	var zero Selector

	tokens := tokenizeSelector(raw)
	if len(tokens) == 0 {
		return zero, false
	}

	parts := make([]selectorPart, 0, len(tokens))

	for idx, tok := range tokens {
		if tok == ">" {
			if len(parts) == 0 || idx+1 >= len(tokens) {
				return zero, false
			}

			parts[len(parts)-1].combinator = '>'

			continue
		}

		part, ok := parseCompound(tok)
		if !ok {
			return zero, false
		}

		if len(parts) > 0 && parts[len(parts)-1].combinator == 0 {
			parts[len(parts)-1].combinator = ' '
		}

		parts = append(parts, part)
	}

	return Selector{parts: parts}, len(parts) > 0
}

func isSelectorSpace(char byte) bool {
	return char == ' ' || char == '\t' || char == '\n' || char == '\r'
}

func tokenizeSelector(raw string) []string {
	var (
		tokens    []string
		cur       strings.Builder
		inBracket bool
	)

	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}

	for idx := range len(raw) {
		char := raw[idx]

		switch {
		case char == '[':
			inBracket = true

			cur.WriteByte(char)
		case char == ']':
			inBracket = false

			cur.WriteByte(char)
		case !inBracket && char == '>':
			flush()

			tokens = append(tokens, ">")
		case !inBracket && isSelectorSpace(char):
			flush()
		default:
			cur.WriteByte(char)
		}
	}

	flush()

	return tokens
}

func parseCompound(tok string) (selectorPart, bool) {
	var (
		part selectorPart
		zero selectorPart
	)

	idx := 0

	for idx < len(tok) {
		next, ok := parseCompoundStep(tok, idx, &part)
		if !ok {
			return zero, false
		}

		idx = next
	}

	return part, true
}

func parseCompoundStep(tok string, idx int, part *selectorPart) (int, bool) {
	switch tok[idx] {
	case '#':
		start := idx + 1

		end := scanIdent(tok, start)
		if end == start {
			return 0, false
		}

		part.id = tok[start:end]

		return end, true
	case '.':
		start := idx + 1

		end := scanIdent(tok, start)
		if end == start {
			return 0, false
		}

		part.classes = append(part.classes, tok[start:end])

		return end, true
	case '[':
		return parseCompoundAttr(tok, idx, part)
	case '*':
		part.tag = "*"

		return idx + 1, true
	default:
		end := scanIdent(tok, idx)
		if end == idx {
			return 0, false
		}

		part.tag = strings.ToLower(tok[idx:end])

		return end, true
	}
}

func parseCompoundAttr(tok string, idx int, part *selectorPart) (int, bool) {
	end := strings.IndexByte(tok[idx:], ']')
	if end < 0 {
		return 0, false
	}

	attr, ok := parseAttrExpr(tok[idx+1 : idx+end])
	if !ok {
		return 0, false
	}

	part.attrs = append(part.attrs, attr)

	return idx + end + 1, true
}

func scanIdent(src string, start int) int {
	idx := start
	for idx < len(src) {
		char := src[idx]
		if char == '#' || char == '.' || char == '[' || char == ':' || char == '*' {
			break
		}

		idx++
	}

	return idx
}

func parseAttrExpr(expr string) (attrMatch, bool) {
	var zero attrMatch

	expr = strings.TrimSpace(expr)
	if expr == "" {
		return zero, false
	}

	eqIdx := strings.IndexByte(expr, '=')
	if eqIdx < 0 {
		return attrMatch{name: strings.ToLower(expr), op: "", value: ""}, true
	}

	matchOp := "="
	nameEnd := eqIdx

	if eqIdx > 0 {
		switch expr[eqIdx-1] {
		case '~', '^', '$', '*':
			matchOp = expr[eqIdx-1 : eqIdx+1]
			nameEnd = eqIdx - 1
		}
	}

	name := strings.ToLower(strings.TrimSpace(expr[:nameEnd]))
	if name == "" {
		return zero, false
	}

	val := strings.TrimSpace(expr[eqIdx+1:])
	val = strings.Trim(val, `"'`)

	return attrMatch{name: name, op: matchOp, value: val}, true
}
