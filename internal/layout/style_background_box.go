package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const (
	backgroundPositionXProp = "background-position-x"
	backgroundRepeatProp    = "background-repeat"
)

const (
	backgroundPositionYProp     = "background-position-y"
	backgroundPositionBlockProp = "background-position-block"
	backgroundRepeatXProp       = "background-repeat-x"
	backgroundRepeatInlineProp  = "background-repeat-inline"
)

const (
	backgroundColorProp          = "background-color"
	backgroundImageProp          = "background-image"
	backgroundAttachmentProp     = "background-attachment"
	backgroundPositionProp       = "background-position"
	backgroundPositionInlineProp = "background-position-inline"
	backgroundRepeatYProp        = "background-repeat-y"
	backgroundRepeatBlockProp    = "background-repeat-block"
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

// validBackgroundCascadeValue rejects malformed background longhand
// declarations before the cascade picks a winner. Accepted sets mirror
// the appliers in style_properties.go and background_repeat.go.
//
//nolint:cyclop // validBackgroundCascadeValue keeps its decision branches together
func validBackgroundCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case backgroundColorProp:
		_, ok := parseUsedColor(value, [3]float64{})

		return ok
	case backgroundImageProp:
		for _, layer := range splitCommaLayers(val) {
			if !hasBackgroundImage(strings.TrimSpace(layer)) {
				return false
			}
		}

		return true
	case "background-blend-mode":
		for _, layer := range strings.Split(val, ",") {
			if _, ok := normalizeBlendMode(strings.TrimSpace(layer)); !ok {
				return false
			}
		}

		return true
	case backgroundAttachmentProp:
		return val == overflowScroll || val == backgroundAttachmentLocal || val == fieldSizingFixed
	case backgroundPositionProp, backgroundPositionXProp, backgroundPositionYProp:
		return validBackgroundPositionValue(val)
	case backgroundPositionBlockProp, backgroundPositionInlineProp:
		// The logical longhands also accept the flow-relative start and end.
		return validBackgroundPositionValue(strings.NewReplacer("start", "left", "end", "right").Replace(val))
	case backgroundRepeatProp, backgroundRepeatXProp, backgroundRepeatYProp,
		backgroundRepeatBlockProp, backgroundRepeatInlineProp:
		return validBackgroundRepeatValue(prop, val)
	default:
		return true
	}
}

func validBackgroundPositionValue(val string) bool {
	tokens := strings.Fields(val)
	if len(tokens) == 0 || len(tokens) > 4 {
		return false
	}

	for _, tok := range tokens {
		switch tok {
		case "left", "right", "center", "top", "bottom":
			continue
		}

		if _, _, ok := css.ParseLength(tok); !ok {
			return false
		}
	}

	return true
}

func validBackgroundRepeatValue(prop, val string) bool {
	tokens := strings.Fields(val)
	maxTokens := 2

	if prop != backgroundRepeatProp {
		maxTokens = 1
	}

	if len(tokens) == 0 || len(tokens) > maxTokens {
		return false
	}

	for _, tok := range tokens {
		switch tok {
		case backgroundRepeatRepeat, backgroundRepeatNoRepeat, "space", borderRepeatRound:
		case "repeat-x", "repeat-y", "repeat-block", "repeat-inline":
			if prop != backgroundRepeatProp || len(tokens) != 1 {
				return false
			}
		default:
			return false
		}
	}

	return true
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
