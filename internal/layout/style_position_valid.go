package layout

import (
	"regexp"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const maxInsetTokens = 4

var zIndexIntegerRE = regexp.MustCompile(`^[+-]?[0-9]+$`)

// validPositionCascadeValue accepts the grammar of position, z-index and the
// inset family. Anything else is dropped like any invalid declaration.
func validPositionCascadeValue(prop, value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	if isCSSWideKeyword(value) {
		return true
	}

	switch prop {
	case propPosition:
		switch value {
		case "static", "relative", "absolute", positionFixed, "sticky":
			return true
		}

		return false
	case propZIndex:
		return value == overflowAuto || zIndexIntegerRE.MatchString(value)
	case insetKeyword:
		return validInsetList(value, maxInsetTokens)
	case cssPropInsetBlock, cssPropInsetInline:
		return validInsetList(value, 2) //nolint:mnd // start and end
	default:
		return validInsetList(value, 1)
	}
}

func validInsetList(value string, maxCount int) bool {
	var tokens [maxInsetTokens + 1]string

	count := splitSpaceTokens(value, tokens[:])
	if count == 0 || count > maxCount {
		return false
	}

	for _, token := range tokens[:count] {
		if !validInsetToken(token) {
			return false
		}
	}

	return true
}

func validInsetToken(token string) bool {
	if token == overflowAuto {
		return true
	}

	for _, fn := range []string{"calc(", "min(", "max(", "clamp(", "var(", "env("} {
		if strings.HasPrefix(token, fn) {
			return true
		}
	}

	_, _, parsed := css.ParseLength(token)

	return parsed
}

// expandInsetShorthand maps inset onto top, right, bottom and left so the
// shorthand and the longhands compete by source order like margin does. One to
// four values follow the margin shorthand pattern.
func expandInsetShorthand(value string) ([]logicalPropDecl, bool) {
	var tokens [maxInsetTokens]string

	count := splitSpaceTokens(value, tokens[:])
	if count == 0 || count > maxInsetTokens {
		return nil, false
	}

	top, right, bottom, left := tokens[0], tokens[0], tokens[0], tokens[0]

	switch count {
	case 2: //nolint:mnd // vertical horizontal
		right, bottom, left = tokens[1], tokens[0], tokens[1]
	case 3: //nolint:mnd // top horizontal bottom
		right, bottom, left = tokens[1], tokens[2], tokens[1]
	case maxInsetTokens:
		right, bottom, left = tokens[1], tokens[2], tokens[3]
	}

	return []logicalPropDecl{{"top", top}, {"right", right}, {"bottom", bottom}, {"left", left}}, true
}
