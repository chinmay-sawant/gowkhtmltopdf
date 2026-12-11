package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const backgroundClipProperty = "background-clip"

// Reject malformed literal declarations before they displace an earlier
// winner. Variables are substituted later in applyRawToUsed.
func validBackgroundBox(prop, value string) bool {
	switch prop {
	case backgroundClipProperty, "background-origin":
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "content-box", "border-box", "padding-box":
			return true
		case "text":
			return prop == backgroundClipProperty
		default:
			return containsVarFunc(value)
		}
	case "background-size":
		if containsVarFunc(value) {
			return true
		}

		for layer := range strings.SplitSeq(value, ",") {
			if !validSizeLayer(strings.ToLower(strings.TrimSpace(layer))) {
				return false
			}
		}

		return value != ""
	default:
		return true
	}
}

func validSizeLayer(layer string) bool {
	if layer == "cover" || layer == "contain" {
		return true
	}

	parts := strings.Fields(layer)
	if len(parts) == 0 || len(parts) > 2 {
		return false
	}

	for _, part := range parts {
		if part == "auto" {
			continue
		}

		length, _, ok := css.ParseLength(part)
		if !ok || length < 0 {
			return false
		}
	}

	return true
}
