package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const (
	// containValidateFontSize is the font size used when a containment length
	// is only being checked, so em lengths have something to resolve against.
	containValidateFontSize = 16
	// containIntrinsicMaxEntries is how many "auto? length" entries
	// contain-intrinsic-size takes: width, then height.
	containIntrinsicMaxEntries = 2
	// lastASCIIRune is the highest code point a CSS identifier start check
	// treats as ASCII. Anything above it is a valid identifier character.
	lastASCIIRune = 127
)

// validContainCascadeValue rejects malformed containment and container
// declarations before the cascade picks a winner, so an invalid later
// declaration leaves the earlier valid one in force (CSS Syntax error
// recovery). Properties it does not own always pass. CSS-wide keywords pass
// through to the property handlers unchanged.
func validContainCascadeValue(prop, value string) bool {
	val := strings.ToLower(strings.TrimSpace(value))

	switch prop {
	case "contain", propContainIntrinsicSize, propContainIntrinsicWidth, propContainIntrinsicHeight,
		propContainIntrinsicBlock, propContainIntrinsicInl, propContentVisibility:
		return isCSSWideKeyword(val) || validContainmentLonghand(prop, val)
	case propContainerType:
		return isCSSWideKeyword(val) || validContainerType(val)
	case propContainerName:
		return isCSSWideKeyword(val) || validContainerNames(val)
	case containerKeyword:
		return isCSSWideKeyword(val) || validContainerShorthand(val)
	default:
		return true
	}
}

// validContainmentLonghand runs the real property handler on a scratch style
// and reports whether it accepted the value.
func validContainmentLonghand(prop, val string) bool {
	var scratch ResolvedStyle

	return applyContainmentProps(&scratch, prop, val, containValidateFontSize, nil, nil, false)
}

func validContainerType(val string) bool {
	_, ok := normalizeContainerType(val)

	return ok
}

// validContainerShorthand checks "<name>+ [/ <type>]".
func validContainerShorthand(val string) bool {
	namePart, typePart, hasSlash := strings.Cut(val, "/")
	if hasSlash && !validContainerType(typePart) {
		return false
	}

	return validContainerNames(namePart)
}

// validContainerNames accepts none or one or more identifiers. Each name
// must start with a letter, underscore, or hyphen, so a stray number, quote,
// or punctuation drops the declaration.
func validContainerNames(val string) bool {
	val = strings.TrimSpace(val)
	if val == "" {
		return false
	}

	if css.ParseContainerNameValue(val) == "" && !strings.EqualFold(val, "none") {
		return false
	}

	for _, tok := range strings.Fields(val) {
		if !validContainerIdent(tok) {
			return false
		}
	}

	return true
}

// validContainerIdent reports whether tok is a plain identifier: it starts
// with a letter, underscore, hyphen or non-ASCII character, and only digits
// may follow after that.
func validContainerIdent(tok string) bool {
	for pos, char := range tok {
		if isContainerIdentStart(char) {
			continue
		}

		if pos == 0 || char < '0' || char > '9' {
			return false
		}
	}

	return true
}

func isContainerIdentStart(char rune) bool {
	return char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char == '_' || char == '-' ||
		char > lastASCIIRune
}

// expandContainDeclaration expands container and contain-intrinsic-size into
// their longhands before the cascade picks winners, so a shorthand and a
// longhand compete by source order instead of by a fixed apply order. The
// container shorthand resets container-type to normal when it has no
// "/ <type>" part. CSS-wide keywords and unreadable values stay unexpanded.
func expandContainDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" || isCSSWideKeyword(val) {
		return nil, false
	}

	switch prop {
	case containerKeyword:
		namePart, typePart, hasSlash := strings.Cut(val, "/")
		typeValue := contentNormal

		if hasSlash {
			typeValue = strings.TrimSpace(typePart)
		}

		return []logicalPropDecl{
			{propContainerName, strings.TrimSpace(namePart)},
			{propContainerType, typeValue},
		}, true
	case propContainIntrinsicSize:
		entries := splitContainIntrinsicEntries(val)
		_, _, ok := parseContainIntrinsicSizes(val, containValidateFontSize, containIntrinsicMaxEntries)

		if !ok || len(entries) == 0 {
			return nil, true
		}

		first, second := entries[0], entries[0]
		if len(entries) == containIntrinsicMaxEntries {
			second = entries[1]
		}

		return []logicalPropDecl{
			{propContainIntrinsicWidth, first},
			{propContainIntrinsicHeight, second},
		}, true
	default:
		return nil, false
	}
}

// splitContainIntrinsicEntries groups tokens into "auto? value" entries.
func splitContainIntrinsicEntries(val string) []string {
	tokens := strings.Fields(val)
	entries := make([]string, 0, containIntrinsicMaxEntries)

	for idx := 0; idx < len(tokens); idx++ {
		if tokens[idx] == containIntrinsicAuto && idx+1 < len(tokens) && tokens[idx+1] != containIntrinsicAuto {
			entries = append(entries, tokens[idx]+" "+tokens[idx+1])
			idx++

			continue
		}

		entries = append(entries, tokens[idx])
	}

	return entries
}
