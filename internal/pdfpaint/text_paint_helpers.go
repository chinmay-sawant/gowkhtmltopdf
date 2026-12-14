package pdfpaint

import "strings"

const autospaceGapEm = 0.125

// TextStroke returns the text-stroke width, RGB color, and whether stroke is
// active on op.
func (op Op) TextStroke() (float64, [3]float64, bool) {
	if op.opExtra == nil || op.opExtra.TextStrokeWidth <= 0 {
		return 0, [3]float64{}, false
	}

	return op.opExtra.TextStrokeWidth, op.opExtra.TextStrokeColor, true
}

// TextAutospaceGap returns the extra spacing in points inserted between CJK
// ideographs and Latin alphanumerics when text-autospace is active.
func (op Op) TextAutospaceGap() float64 {
	raw := strings.ToLower(strings.TrimSpace(op.TextAutospace()))
	if raw == "" || raw == textAutospaceNone || raw == "no-autospace" || op.Size <= 0 {
		return 0
	}

	if strings.Contains(raw, "ideograph-alpha") || raw == "normal" {
		return op.Size * autospaceGapEm
	}

	return 0
}
