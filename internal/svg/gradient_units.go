package svg

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	gradientOpenTag = regexp.MustCompile(`(?is)<(?:linearGradient|radialGradient)\b[^>]*>`)
	gradientUnits   = regexp.MustCompile(`(?i)\bgradientUnits\s*=\s*["']\s*userSpaceOnUse\s*["']`)
	// gradientCoordAttr matches the geometry attributes that take a fraction
	// of the object's bounding box when gradientUnits is objectBoundingBox.
	gradientCoordAttr = regexp.MustCompile(
		`(?i)(\b(?:x1|y1|x2|y2|cx|cy|r|fx|fy))(\s*=\s*)(["'])\s*(-?[0-9]*\.?[0-9]+(?:[eE][-+]?[0-9]+)?)\s*(["'])`)
)

// normalizeGradientBBoxUnits rewrites unitless gradient coordinates to
// percentages when the gradient uses the default objectBoundingBox units. In
// SVG a bare 1 there means the full box, but the canvas parser reads it as one
// user unit, which collapses the gradient to its last stop color. Gradients
// with gradientUnits="userSpaceOnUse" and values that already carry a unit are
// left alone.
func normalizeGradientBBoxUnits(data []byte) []byte {
	lower := strings.ToLower(string(data))
	if !strings.Contains(lower, "lineargradient") && !strings.Contains(lower, "radialgradient") {
		return data
	}

	changed := false

	out := gradientOpenTag.ReplaceAllStringFunc(string(data), func(tag string) string {
		if gradientUnits.MatchString(tag) {
			return tag
		}

		fixed := gradientCoordAttr.ReplaceAllStringFunc(tag, func(attr string) string {
			sub := gradientCoordAttr.FindStringSubmatch(attr)

			val, err := strconv.ParseFloat(sub[4], 64)
			if err != nil {
				return attr
			}

			changed = true

			return sub[1] + sub[2] + sub[3] + strconv.FormatFloat(val*100, 'f', -1, 64) + "%" + sub[5]
		})

		return fixed
	})

	if !changed {
		return data
	}

	return []byte(out)
}
