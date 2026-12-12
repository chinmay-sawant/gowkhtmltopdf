package css

import "strings"

// PositionTryRule is one @position-try block. Name includes the leading --
// (for example "--above"). Area is the raw position-area value stored on the
// block, lowercased ("", when absent). Top, Right, Bottom, and Left keep raw
// inset overrides from the same block ("", when absent). Only position-area
// and inset overrides are stored; every other descriptor is ignored.
//
// Pinned spec: css-anchor-position-1, @position-try rule
// (https://drafts.csswg.org/css-anchor-position-1/#fallback-rule).
type PositionTryRule struct {
	Name   string
	Area   string
	Top    string
	Right  string
	Bottom string
	Left   string
}

// PositionTry returns the last @position-try rule with the given dashed-ident
// name, or nil when no rule declares it. Later rules win, matching the
// cascade order of same-name registrations.
func (s *Stylesheet) PositionTry(name string) *PositionTryRule {
	if s == nil {
		return nil
	}

	var found *PositionTryRule

	for i := range s.PositionTries {
		if s.PositionTries[i].Name == name {
			found = &s.PositionTries[i]
		}
	}

	return found
}

// parsePositionTryRule consumes one @position-try block and stores its
// position-area or inset overrides. A prelude that is not a single
// dashed-ident drops the block without storing. An unbalanced block returns
// the parse error from takeBlock.
func parsePositionTryRule(src string, str *Stylesheet) (string, error) {
	open := strings.IndexByte(src, '{')
	if open < 0 {
		return skipAtRule(src)
	}

	prelude := strings.TrimSpace(src[len("@position-try"):open])
	fields := strings.Fields(prelude)

	if len(fields) != 1 || !isPositionTryDashedIdent(fields[0]) {
		_, rest, err := takeBlock(src, open)
		if err != nil {
			return "", err
		}

		return rest, nil
	}

	name := strings.ToLower(fields[0])

	block, rest, err := takeBlock(src, open)
	if err != nil {
		return "", err
	}

	rule := PositionTryRule{
		Name:   name,
		Area:   "",
		Top:    "",
		Right:  "",
		Bottom: "",
		Left:   "",
	}

	for _, decl := range parseDeclarations(block) {
		applyPositionTryDecl(&rule, decl)
	}

	str.PositionTries = append(str.PositionTries, rule)

	return rest, nil
}

// applyPositionTryDecl stores one declaration from a @position-try block
// on the rule. position-area and the inset sides are stored; every other
// descriptor is ignored.
func applyPositionTryDecl(rule *PositionTryRule, decl Declaration) {
	switch decl.Prop {
	case "position-area":
		if v := strings.ToLower(strings.TrimSpace(decl.Value)); v != "" {
			rule.Area = v
		}
	case "top":
		rule.Top = strings.TrimSpace(decl.Value)
	case "right":
		rule.Right = strings.TrimSpace(decl.Value)
	case "bottom":
		rule.Bottom = strings.TrimSpace(decl.Value)
	case "left":
		rule.Left = strings.TrimSpace(decl.Value)
	case "inset":
		applyPositionTryInset(rule, decl.Value)
	}
}

const (
	positionTryInsetTwo   = 2
	positionTryInsetThree = 3
	positionTryInsetFour  = 4
)

// applyPositionTryInset expands the inset shorthand into the rule's side
// overrides. One value sets all sides, two set vertical then horizontal,
// three set top, horizontal, then bottom, and four set each side clockwise
// from the top. Garbage keeps the sides it had.
func applyPositionTryInset(rule *PositionTryRule, value string) {
	fields := strings.Fields(strings.TrimSpace(value))

	switch len(fields) {
	case 1:
		rule.Top, rule.Right, rule.Bottom, rule.Left = fields[0], fields[0], fields[0], fields[0]
	case positionTryInsetTwo:
		rule.Top, rule.Right, rule.Bottom, rule.Left = fields[0], fields[1], fields[0], fields[1]
	case positionTryInsetThree:
		rule.Top, rule.Right, rule.Bottom, rule.Left = fields[0], fields[1], fields[2], fields[1]
	case positionTryInsetFour:
		rule.Top, rule.Right, rule.Bottom, rule.Left = fields[0], fields[1], fields[2], fields[3]
	}
}

// isPositionTryDashedIdent reports whether ident is a single dashed-ident
// token: it starts with --, is longer than the prefix, carries no value
// separators, and the first name character is not a digit.
func isPositionTryDashedIdent(ident string) bool {
	if !strings.HasPrefix(ident, "--") || len(ident) <= 2 {
		return false
	}

	if c := ident[2]; c >= '0' && c <= '9' {
		return false
	}

	return !strings.ContainsAny(ident, " \t\r\n,;{}()")
}
