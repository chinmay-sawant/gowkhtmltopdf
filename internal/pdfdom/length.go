package pdfdom

import (
	"strconv"
	"strings"
)

const (
	ptPerInch      = 72.0
	pxPerInch      = 96.0
	pxToPt         = ptPerInch / pxPerInch
	cmPerInch      = 2.54
	mmPerInch      = 25.4
	ptPerPica      = 12.0
	qPerInch       = 101.6
	rootFontSizePx = 16.0
	exChToEmFactor = 0.5
)

// ParseLength parses a CSS length token (e.g. "12pt", "10mm", "1.5em", "0")
// into its numeric value and lowercase unit. Bare numbers default to "px".
func ParseLength(val string) (float64, string, bool) {
	val = strings.TrimSpace(val)
	if val == "" {
		return 0, "", false
	}

	idx := scanLengthNumber(val)
	if idx == 0 {
		return 0, "", false
	}

	num, err := strconv.ParseFloat(val[:idx], 64)
	if err != nil {
		return 0, "", false
	}

	unit := strings.ToLower(strings.TrimSpace(val[idx:]))
	if unit == "" {
		unit = "px"
	}

	if !isLengthUnit(unit) {
		return 0, "", false
	}

	return num, unit, true
}

// LengthToPt converts a parsed CSS length into PostScript points using basePt
// for em/ex/ch units.
func LengthToPt(val float64, unit string, basePt float64) (float64, bool) {
	low := strings.ToLower(unit)
	if pt, ok := absoluteLengthToPt(val, low); ok {
		return pt, true
	}

	switch low {
	case "em":
		return val * basePt, true
	case "rem":
		return val * rootFontSizePx * pxToPt, true
	case "ex", "ch":
		return val * basePt * exChToEmFactor, true
	default:
		return 0, false
	}
}

func absoluteLengthToPt(val float64, unit string) (float64, bool) {
	switch unit {
	case "px":
		return val * pxToPt, true
	case "pt":
		return val, true
	case "in":
		return val * ptPerInch, true
	case "cm":
		return val * ptPerInch / cmPerInch, true
	case "mm":
		return val * ptPerInch / mmPerInch, true
	case "pc":
		return val * ptPerPica, true
	case "q":
		return val * ptPerInch / qPerInch, true
	default:
		return 0, false
	}
}

func scanLengthNumber(val string) int {
	idx := 0
	if val[0] == '+' || val[0] == '-' {
		idx++
	}

	digits := 0
	seenDot := false

	for idx < len(val) {
		char := val[idx]
		if char >= '0' && char <= '9' {
			digits++
			idx++

			continue
		}

		if char == '.' && !seenDot {
			seenDot = true
			idx++

			continue
		}

		break
	}

	if digits == 0 {
		return 0
	}

	return idx
}

func isLengthUnit(unit string) bool {
	switch unit {
	case "px", "pt", "in", "cm", "mm", "pc", "q", "em", "rem", "ex", "ch", "%", "vw", "vh", "vmin", "vmax":
		return true
	default:
		return false
	}
}
