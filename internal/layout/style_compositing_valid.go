package layout

import (
	"strconv"
	"strings"
)

// validCompositingCascadeValue rejects malformed opacity, filter,
// mix-blend-mode and isolation declarations before the cascade picks a
// winner. Accepted sets mirror parseOpacityValue, normalizeBlendMode
// and the filter parser in filter.go.
//
//nolint:cyclop // validCompositingCascadeValue keeps its decision branches together
func validCompositingCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case "opacity":
		_, ok := parseOpacityValue(value)

		return ok
	case "mix-blend-mode":
		_, ok := normalizeBlendMode(val)

		return ok
	case "isolation":
		return val == overflowAuto || val == "isolate"
	case "filter", "-webkit-filter":
		return validFilterCascadeValue(val)
	case "backdrop-filter":
		return backdropFilterValueAccepted(value)
	default:
		return true
	}
}

// validFilterCascadeValue accepts none or a function list where every
// function name is in the parseFilterList vocabulary with parseable
// arguments.
func validFilterCascadeValue(val string) bool {
	if val == cssDisplayNone {
		return true
	}

	rest := val
	count := 0

	for {
		rest = strings.TrimSpace(rest)
		if rest == "" {
			break
		}

		name, args, next, ok := splitTransformFunc(rest)
		if !ok {
			return false
		}

		if !validFilterFunction(strings.ToLower(name), strings.TrimSpace(args)) {
			return false
		}

		count++
		rest = next
	}

	return count > 0
}

func validFilterFunction(name, args string) bool {
	switch name {
	case "blur":
		length, ok := plainLength(args, containValidateFontSize, 0)

		return ok && length >= 0
	case "opacity":
		_, ok := parseOpacityValue(args)

		return ok
	case "drop-shadow":
		_, ok := parseBoxShadowLayer(args, [3]float64{}, containValidateFontSize)

		return ok
	case "grayscale", "brightness", "contrast", "invert", "sepia", "saturate":
		return validFilterAmount(args)
	case "hue-rotate":
		_, ok := parseAngleDeg(args)

		return ok
	default:
		return false
	}
}

func validFilterAmount(args string) bool {
	if args == "" {
		return false
	}

	text := strings.TrimSuffix(args, "%")
	number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)

	return err == nil && number >= 0
}
