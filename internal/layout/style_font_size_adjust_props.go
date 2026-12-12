package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// applyFontSizeAdjustProps owns font-size-adjust (ex-height number form).
func applyFontSizeAdjustProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext,
	_ *ResolvedStyle, _ bool,
) bool {
	if prop != "font-size-adjust" {
		return false
	}

	if adjust, set, fromFont, ok := parseFontSizeAdjustValue(value); ok {
		style.FontSizeAdjust = adjust
		style.FontSizeAdjustSet = set
		style.FontSizeAdjustFromFont = fromFont
	}

	return true
}

// parseFontSizeAdjustValue accepts none, from-font, a plain ex-height
// number, or the two-token ex-height form. from-font reports set=false
// with fromFont=true: the used size stays the specified size.
//
//nolint:cyclop // parseFontSizeAdjustValue keeps its decision branches together
func parseFontSizeAdjustValue(raw string) (float64, bool, bool, bool) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return 0, false, false, false
	}

	switch value {
	case cssDisplayNone:
		return 0, false, false, true
	case underlinePositionFromFont:
		return 0, false, true, true
	}

	fields := strings.Fields(value)
	if len(fields) == 2 && fields[0] == "ex-height" {
		n, err := strconv.ParseFloat(fields[1], 64)
		if err != nil || n < 0 {
			return 0, false, false, false
		}

		return n, true, false, true
	}

	if len(fields) != 1 {
		return 0, false, false, false
	}

	n, err := strconv.ParseFloat(value, 64)
	if err != nil || n < 0 {
		return 0, false, false, false
	}

	return n, true, false, true
}

// usedFontSize returns the font size after font-size-adjust. When the face has
// no usable x-height aspect, the specified size is returned unchanged.
func usedFontSize(sty *ResolvedStyle, face *pdf.Font) float64 {
	if sty == nil {
		return 0
	}

	size := sty.FontSize
	if sty.FontSizeAdjustFromFont || !sty.FontSizeAdjustSet || face == nil {
		return size
	}

	aspect := face.XHeightAspect()
	if aspect <= 0 {
		return size
	}

	return size * (sty.FontSizeAdjust / aspect)
}
