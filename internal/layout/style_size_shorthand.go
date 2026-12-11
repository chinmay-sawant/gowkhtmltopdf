package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const (
	widthProperty        = "width"
	minHeightProperty    = "min-height"
	maxWidthProperty     = "max-width"
	inlineStretchValue   = "stretch"
	inlineSizingProperty = "inline-sizing"
	maxSizeProperty      = "max-size"
	heightProperty       = "height"
	minWidthProperty     = "min-width"
	maxHeightProperty    = "max-height"
)

func validInlineSizing(value string) bool {
	return strings.EqualFold(value, contentNormal) || strings.EqualFold(value, inlineStretchValue) ||
		containsVarFunc(value)
}

// Element sizes use physical axes. The @page size descriptor is parsed separately.
func sizeAxes(prop string) (string, string) {
	switch prop {
	case containKeywordSize:
		return widthProperty, heightProperty
	case "min-size":
		return minWidthProperty, minHeightProperty
	case maxSizeProperty:
		return maxWidthProperty, maxHeightProperty
	default:
		return "", ""
	}
}

// Check both values before either longhand enters the cascade.
func sizePair(prop, value string) (string, string, bool) {
	parts := strings.Fields(strings.ToLower(value))
	if len(parts) == 0 || len(parts) > 2 {
		return "", "", false
	}

	for _, part := range parts {
		if prop == maxSizeProperty && part == cssDisplayNone || prop != maxSizeProperty && part == overflowAuto {
			continue
		}

		length, _, ok := css.ParseLength(part)
		if !ok || length < 0 {
			return "", "", false
		}
	}

	return parts[0], parts[len(parts)-1], true
}
