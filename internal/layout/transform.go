package layout

import (
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const (
	transformFuncTranslatex = "translatex"
	transformFuncScalex     = "scalex"
	transformFuncSkewx      = "skewx"
)

const (
	degreesInHalfCircle   = 180
	transformOriginMiddle = 50
	matrixFuncArgCount    = 6
	matrixTranslateStart  = 4
	gradToDegFactor       = 0.9
	fullTurnDegrees       = 360
	maxTwoValueArgs       = 2
	maxThreeValueArgs     = 3
)

// Matrix2D is a CSS/SVG-style 2D affine transform:
//
//	x' = A*x + C*y + E
//	y' = B*x + D*y + F
type Matrix2D struct {
	A, B, C, D, E, F float64
}

// IdentityMatrix returns the identity transform.
func IdentityMatrix() Matrix2D {
	return Matrix2D{A: 1, D: 1} //nolint:exhaustruct // intentional zero fields
}

// IsIdentity reports whether m is the identity (within a small epsilon).
func (m Matrix2D) IsIdentity() bool {
	const eps = 1e-9

	return math.Abs(m.A-1) < eps && math.Abs(m.D-1) < eps &&
		math.Abs(m.B) < eps && math.Abs(m.C) < eps &&
		math.Abs(m.E) < eps && math.Abs(m.F) < eps
}

// Mul returns m * n (apply n first, then m) for column vectors.
func (m Matrix2D) Mul(node Matrix2D) Matrix2D {
	return Matrix2D{
		A: m.A*node.A + m.C*node.B,
		B: m.B*node.A + m.D*node.B,
		C: m.A*node.C + m.C*node.D,
		D: m.B*node.C + m.D*node.D,
		E: m.A*node.E + m.C*node.F + m.E,
		F: m.B*node.E + m.D*node.F + m.F,
	}
}

// Translate returns a pure translation matrix.
func Translate(tx, ty float64) Matrix2D {
	return Matrix2D{A: 1, D: 1, E: tx, F: ty} //nolint:exhaustruct // intentional zero fields
}

// Scale returns a pure scale matrix about the origin.
func Scale(sx, sy float64) Matrix2D {
	return Matrix2D{A: sx, D: sy} //nolint:exhaustruct // intentional zero fields
}

// RotateDeg returns a rotation by deg degrees about the origin (CSS y-down).
func RotateDeg(deg float64) Matrix2D {
	rad := deg * math.Pi / degreesInHalfCircle
	c, s := math.Cos(rad), math.Sin(rad)

	return Matrix2D{A: c, B: s, C: -s, D: c} //nolint:exhaustruct // intentional zero fields
}

// SkewXDeg returns a skewX matrix (CSS degrees).
func SkewXDeg(deg float64) Matrix2D {
	t := math.Tan(deg * math.Pi / degreesInHalfCircle)

	return Matrix2D{A: 1, D: 1, C: t} //nolint:exhaustruct // intentional zero fields
}

// SkewYDeg returns a skewY matrix (CSS degrees).
func SkewYDeg(deg float64) Matrix2D {
	t := math.Tan(deg * math.Pi / degreesInHalfCircle)

	return Matrix2D{A: 1, D: 1, B: t} //nolint:exhaustruct // intentional zero fields
}

// BakeOrigin returns T(ox,oy) * m * T(-ox,-oy).
func BakeOrigin(m Matrix2D, ox, oy float64) Matrix2D {
	return Translate(ox, oy).Mul(m).Mul(Translate(-ox, -oy))
}

// Apply maps (x,y) through m.
func (m Matrix2D) Apply(x, y float64) (float64, float64) {
	return m.A*x + m.C*y + m.E, m.B*x + m.D*y + m.F
}

// transformOriginSpec stores unresolved transform-origin components.
// Percentages are 0–100 against the reference box named by Box; lengths are
// absolute pt. Box is the transform-box keyword. For CSS layout boxes
// content-box and fill-box both name the content box; border-box, stroke-box
// and view-box (without an SVG ancestor) name the border box.
type transformOriginSpec struct {
	X, Y     float64
	XPercent bool
	YPercent bool
	Box      string
}

const (
	transformBoxContent = "content-box"
	transformBoxBorder  = "border-box"
	transformBoxFill    = "fill-box"
)

func defaultTransformOrigin() transformOriginSpec {
	return transformOriginSpec{
		X: transformOriginMiddle, Y: transformOriginMiddle, XPercent: true, YPercent: true, Box: transformBoxBorder,
	}
}

// ApplyTransformBox implements the CSS `transform-box` longhand. Only the
// five spec boxes are stored; anything else leaves the style unchanged.
func ApplyTransformBox(style *ResolvedStyle, value string) bool {
	if style == nil {
		return false
	}

	switch normalized := strings.ToLower(strings.TrimSpace(value)); normalized {
	case transformBoxContent, transformBoxBorder, "fill-box", "stroke-box", "view-box":
		style.TransformOrigin.Box = normalized

		return true
	default:
		return false
	}
}

func resolveTransformOrigin(spec transformOriginSpec, boxNode *box) (float64, float64) {
	if boxNode == nil {
		return 0, 0
	}

	if spec.Box == transformBoxContent || spec.Box == transformBoxFill {
		return resolveContentBoxOrigin(spec, boxNode)
	}

	return resolveBorderBoxOrigin(spec, boxNode)
}

func resolveBorderBoxOrigin(spec transformOriginSpec, boxNode *box) (float64, float64) {
	var originX, originY float64

	if spec.XPercent {
		originX = boxNode.x + boxNode.w*spec.X/oneHundred
	} else {
		originX = boxNode.x + spec.X
	}

	if spec.YPercent {
		originY = boxNode.y + boxNode.height*spec.Y/oneHundred
	} else {
		originY = boxNode.y + spec.Y
	}

	return originX, originY
}

// validTransformFontSize is a positive stand-in font size for cascade
// validation: parser validity does not depend on the resolved length.
const validTransformFontSize = 12

// ValidTransformCascadeValue reports whether value is a declaration the
// transform handlers in this file would accept, so a malformed later
// declaration cannot displace an earlier valid winner in the cascade.
// It mirrors ApplyRotate, ApplyScale, ApplyTranslate, ApplyTransformBox,
// parseTransformList, and parseTransformOrigin acceptance.
//
//nolint:cyclop,funlen // ValidTransformCascadeValue keeps its decision branches together
func ValidTransformCascadeValue(prop, value string) bool {
	// Vendor aliases share the standard handlers (the cascade normalizes
	// -webkit-perspective etc. the same way when the integrator routes them).
	switch prop {
	case "-webkit-backface-visibility":
		prop = "backface-visibility"
	case "-webkit-perspective":
		prop = "perspective"
	case "-webkit-perspective-origin":
		prop = "perspective-origin"
	case "-webkit-transform-style":
		prop = "transform-style"
	}

	switch prop {
	case transformProperty:
		_, _, ok := parseTransformList(value)

		return ok
	case "rotate":
		_, ok := parseRotateAngle(value)

		return ok
	case "scale":
		return validScaleCascadeValue(value)
	case "translate":
		return validTranslateCascadeValue(value)
	case "transform-origin":
		_, ok := parseTransformOrigin(value, validTransformFontSize)

		return ok
	case "transform-box":
		switch strings.ToLower(strings.TrimSpace(value)) {
		case transformBoxContent, transformBoxBorder, "fill-box", "stroke-box", "view-box":
			return true
		default:
			return false
		}
	case "backface-visibility":
		return IsValidBackfaceVisibilityValue(value)
	case "transform-style":
		return IsValidTransformStyleValue(value)
	case "perspective":
		_, _, ok := ParsePerspectiveValue(value, validTransformFontSize)

		return ok
	case "perspective-origin":
		_, ok := parseTransformOrigin(value, validTransformFontSize)

		return ok
	case "offset":
		_, ok := parseOffsetShorthand(value, validTransformFontSize)

		return ok
	case "offset-path":
		_, ok := parseOffsetPathValue(value, validTransformFontSize)

		return ok
	case "offset-distance":
		_, ok := parseOffsetDistanceValue(value, validTransformFontSize)

		return ok
	case "offset-rotate":
		_, ok := parseOffsetRotateValue(value)

		return ok
	case "offset-anchor":
		_, _, ok := parseOffsetAnchorValue(value, validTransformFontSize)

		return ok
	case "offset-position":
		_, _, ok := parseOffsetPositionValue(value, validTransformFontSize)

		return ok
	default:
		return true
	}
}

func validScaleCascadeValue(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.EqualFold(trimmed, cssDisplayNone) || strings.EqualFold(trimmed, resetInitial) {
		return false
	}

	parts := strings.Fields(strings.ReplaceAll(trimmed, ",", " "))
	if len(parts) == 0 || len(parts) > maxThreeValueArgs {
		return false
	}

	if _, ok := parseUnitless(parts[0]); !ok {
		return false
	}

	if len(parts) >= maxTwoValueArgs {
		_, ok := parseUnitless(parts[1])

		return ok
	}

	return true
}

func validTranslateCascadeValue(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.EqualFold(trimmed, cssDisplayNone) || strings.EqualFold(trimmed, resetInitial) {
		return false
	}

	parts := strings.Fields(strings.ReplaceAll(trimmed, ",", " "))
	if len(parts) == 0 || len(parts) > maxThreeValueArgs {
		return false
	}

	if _, _, _, ok := parseTransformLength(parts[0], validTransformFontSize); !ok {
		return false
	}

	if len(parts) >= maxTwoValueArgs {
		_, _, _, ok := parseTransformLength(parts[1], validTransformFontSize)

		return ok
	}

	return true
}

// resolveContentBoxOrigin resolves transform-origin against the content
// box: percentages scale the content size and lengths offset from the
// content origin (border plus padding inset from the border box).
func resolveContentBoxOrigin(spec transformOriginSpec, boxNode *box) (float64, float64) {
	var padL, padR, padT, padB, borderL, borderR, borderT, borderB float64

	if sty := boxNode.style; sty != nil {
		padL, padR, padT, padB = sty.PaddingLeft, sty.PaddingRight, sty.PaddingTop, sty.PaddingBottom
		borderL = sty.BorderLeft.Width
		borderR = sty.BorderRight.Width
		borderT = sty.BorderTop.Width
		borderB = sty.BorderBottom.Width
	}

	contentX := boxNode.x + borderL + padL
	contentY := boxNode.y + borderT + padT
	contentW := max(boxNode.w-borderL-borderR-padL-padR, 0)
	contentH := max(boxNode.height-borderT-borderB-padT-padB, 0)

	var originX, originY float64

	if spec.XPercent {
		originX = contentX + contentW*spec.X/oneHundred
	} else {
		originX = contentX + spec.X
	}

	if spec.YPercent {
		originY = contentY + contentH*spec.Y/oneHundred
	} else {
		originY = contentY + spec.Y
	}

	return originX, originY
}

// parseTransformList parses a CSS transform function list into a single matrix.
// Returns ok=false for unrecognized input (caller keeps prior/initial).
// "none" yields identity with ok=true and has=false.
// Percentage translates are deferred (NaN = none) and resolved at stamp time
// against the border box, matching the `translate:` longhand path.
// mergePercentAccum folds one deferred translate percent into its accumulator.
// NaN means "none", so a NaN delta leaves the accumulator unchanged and a NaN
// accumulator adopts the first real delta.
func mergePercentAccum(accum, delta float64) float64 {
	if math.IsNaN(delta) {
		return accum
	}

	if math.IsNaN(accum) {
		return delta
	}

	return accum + delta
}

// parseTransformList parses a transform list into its 2D bake. 3D functions
// flatten once at the end (the flat transform-style model) with only an
// in-list perspective() camera; BakeOrigin at stamp time makes
// Bake(2D)*Bake(proj) equal Bake(2D*proj), so this fold matches the
// stamp-time flatten in boxTransformAccum when no ancestor camera applies.
// Callers that also store the side matrix use parseTransformList3D instead.
func parseTransformList(value string) (Matrix2D, bool, bool) {
	matrix, _, _, has, parsed, accum3D, has3D := parseTransformList3D(value, validTransformFontSize)
	if parsed && has3D {
		flat, _ := accum3D.flatten3D(0, 0, accum3D.selfPerspectiveDist())

		matrix = matrix.Mul(flat)
	}

	return matrix, has, parsed
}

// parseTransformList3D additionally returns the accumulated 3D side matrix
// (identity when no 3D function parsed). The 2D bake then excludes the pure
// 3D projection; boxTransformAccum flattens the side matrix at stamp time
// with the nearest ancestor perspective camera when one applies.
func parseTransformList3D(value string, fontSize float64) (Matrix2D, float64, float64, bool, bool, matrix3D, bool) {
	var zero3D matrix3D

	value = strings.TrimSpace(value)
	if value == "" {
		return IdentityMatrix(), math.NaN(), math.NaN(), false, false,
			zero3D, false
	}

	if strings.EqualFold(value, cssDisplayNone) {
		return IdentityMatrix(), math.NaN(), math.NaN(), false, true,
			zero3D, false
	}

	matrix := IdentityMatrix()
	has := false
	accXPct, accYPct := math.NaN(), math.NaN()
	rest := value
	accum3D := identity3D()
	has3D := false

	for {
		rest = strings.TrimSpace(rest)
		if rest == "" {
			break
		}

		name, args, next, pok := splitTransformFunc(rest)
		if !pok {
			return IdentityMatrix(), math.NaN(), math.NaN(), false, false,
				zero3D, false
		}

		funcMatrix, xPctVal, yPctVal, func3D, funcHas3D, funcOK := parseOneTransformFunc(name, args, fontSize)
		if !funcOK {
			return IdentityMatrix(), math.NaN(), math.NaN(), false, false,
				zero3D, false
		}

		// Left-to-right post-multiply: M = M * Fi
		matrix = matrix.Mul(funcMatrix)

		if funcHas3D {
			accum3D = accum3D.mul(func3D)
			has3D = true
		}

		accXPct = mergePercentAccum(accXPct, xPctVal)
		accYPct = mergePercentAccum(accYPct, yPctVal)
		has = true
		rest = next
	}

	return matrix, accXPct, accYPct, has, true, accum3D, has3D
}

func splitTransformFunc(s string) (string, string, string, bool) {
	text := strings.TrimSpace(s)
	idx := scanTransformFuncName(text)

	if idx == 0 {
		return "", "", "", false
	}

	name := strings.ToLower(text[:idx])

	body := strings.TrimSpace(text[idx:])
	if len(body) == 0 || body[0] != '(' {
		return "", "", "", false
	}

	args, rest, ok := scanTransformParens(body)

	return name, args, rest, ok
}

// scanTransformFuncName returns the length of the leading identifier of a
// transform function name (letters, digits, and hyphens: rotate3d and
// matrix3d carry digits).
func scanTransformFuncName(text string) int {
	idx := 0

	for idx < len(text) && ((text[idx] >= 'a' && text[idx] <= 'z') ||
		(text[idx] >= 'A' && text[idx] <= 'Z') || text[idx] == '-' ||
		(text[idx] >= '0' && text[idx] <= '9')) {
		idx++
	}

	return idx
}

// scanTransformParens extracts the content of the top-level (...) group from
// text (which must start with '(') and returns it plus the trimmed remainder.
func scanTransformParens(text string) (string, string, bool) {
	depth := 0

	for jdx := range len(text) {
		switch text[jdx] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return strings.TrimSpace(text[1:jdx]), strings.TrimSpace(text[jdx+1:]), true
			}
		}
	}

	return "", "", false
}

func parseOneTransformFunc(name, args string, fontSize float64) (Matrix2D, float64, float64, matrix3D, bool, bool) {
	parts := splitTransformArgs(args)

	switch name {
	case "matrix":
		m, ok := parseMatrixFunc(parts)

		return m, math.NaN(), math.NaN(), matrix3D{}, false, ok
	case "translate", transformFuncTranslatex, "translatey":
		m, xPct, yPct, ok := parseTranslateFunc(name, parts, fontSize)

		return m, xPct, yPct, matrix3D{}, false, ok
	case "translate3d":
		m, xPct, yPct, side, ok := parseTranslate3DFunc(parts, fontSize)

		return m, xPct, yPct, side, ok, ok
	case "scale", transformFuncScalex, "scaley":
		m, ok := parseScaleFunc(name, parts)

		return m, math.NaN(), math.NaN(), matrix3D{}, false, ok
	case "scale3d":
		m, side, ok := parseScale3DFunc(parts)

		return m, math.NaN(), math.NaN(), side, ok, ok
	case "rotate":
		m, ok := parseRotateFunc(parts)

		return m, math.NaN(), math.NaN(), matrix3D{}, false, ok
	case "skew", transformFuncSkewx, "skewy":
		m, ok := parseSkewFunc(name, parts)

		return m, math.NaN(), math.NaN(), matrix3D{}, false, ok
	default:
		if m3, ok := parse3DFunc(name, args, fontSize); ok {
			return IdentityMatrix(), math.NaN(), math.NaN(), m3, true, true
		}

		return Matrix2D{}, math.NaN(), math.NaN(), matrix3D{}, false, false //nolint:exhaustruct // intentional zero fields
	}
}

// parseMatrixFunc parses matrix(a,b,c,d,e,f) coefficients.
func parseMatrixFunc(parts []string) (Matrix2D, bool) {
	if len(parts) != matrixFuncArgCount {
		return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
	}

	vals := make([]float64, matrixFuncArgCount)

	for idx, p := range parts {
		// CSS matrix() takes six <number>s (user units ≈ px at 96dpi).
		val, ok := parseUnitless(p)
		if !ok {
			return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
		}

		if idx >= matrixTranslateStart {
			// e,f: translate in px → pt for our canvas.
			vals[idx] = pxToPt(val)
		} else {
			vals[idx] = val
		}
	}
	// CSS matrix(a,b,c,d,e,f): x'=ax+cy+e, y'=bx+dy+f
	return Matrix2D{A: vals[0], B: vals[1], C: vals[2], D: vals[3], E: vals[4], F: vals[5]}, true
}

// parseTranslateFunc parses translate(tx[, ty]) and its translatex/translatey
// one-axis variants. Percentage components are deferred (NaN = none).
func parseTranslateFunc(name string, parts []string, fontSize float64) (Matrix2D, float64, float64, bool) {
	if name == transformFuncTranslatex || name == "translatey" {
		return parseSingleAxisTranslate(name, parts, fontSize)
	}

	return parseTwoArgTranslate(parts, fontSize)
}

// parseSingleAxisTranslate parses translatex(tx) / translatey(ty).
func parseSingleAxisTranslate(name string, parts []string, fontSize float64) (Matrix2D, float64, float64, bool) {
	if len(parts) != 1 {
		return Matrix2D{}, math.NaN(), math.NaN(), false //nolint:exhaustruct // intentional zero fields
	}

	axisLen, pctVal, isPct, isOK := parseTransformLength(parts[0], fontSize)
	if !isOK {
		return Matrix2D{}, math.NaN(), math.NaN(), false //nolint:exhaustruct // intentional zero fields
	}

	xPct, yPct := math.NaN(), math.NaN()

	if isPct {
		axisLen = 0

		if name == transformFuncTranslatex {
			xPct = pctVal
		} else {
			yPct = pctVal
		}
	}

	if name == transformFuncTranslatex {
		return Translate(axisLen, 0), xPct, yPct, true
	}

	return Translate(0, axisLen), xPct, yPct, true
}

// parseTwoArgTranslate parses translate(tx[, ty]).
func parseTwoArgTranslate(parts []string, fontSize float64) (Matrix2D, float64, float64, bool) {
	if len(parts) < 1 || len(parts) > maxTwoValueArgs {
		return Matrix2D{}, math.NaN(), math.NaN(), false //nolint:exhaustruct // intentional zero fields
	}

	xLen, xPctVal, xIsPct, isOK := parseTransformLength(parts[0], fontSize)
	if !isOK {
		return Matrix2D{}, math.NaN(), math.NaN(), false //nolint:exhaustruct // intentional zero fields
	}

	xPct, yPct := math.NaN(), math.NaN()

	if xIsPct {
		xPct = xPctVal
		xLen = 0
	}

	yLen := 0.0

	if len(parts) == maxTwoValueArgs {
		yLenTmp, yPctVal, yIsPct, ok2 := parseTransformLength(parts[1], fontSize)
		if !ok2 {
			return Matrix2D{}, math.NaN(), math.NaN(), false //nolint:exhaustruct // intentional zero fields
		}

		if yIsPct {
			yPct = yPctVal
			yLenTmp = 0
		}

		yLen = yLenTmp
	}

	return Translate(xLen, yLen), xPct, yPct, true
}

// parseScaleFunc parses scale(sx[, sy]) and its scalex/scaley one-axis
// variants.
func parseScaleFunc(name string, parts []string) (Matrix2D, bool) {
	if name == transformFuncScalex || name == "scaley" {
		return parseSingleAxisScale(name, parts)
	}

	return parseTwoArgScale(parts)
}

// parseSingleAxisScale parses scalex(sx) / scaley(sy).
func parseSingleAxisScale(name string, parts []string) (Matrix2D, bool) {
	if len(parts) != 1 {
		return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
	}

	axisScale, isOK := parseUnitless(parts[0])
	if !isOK {
		return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
	}

	if name == transformFuncScalex {
		return Scale(axisScale, 1), true
	}

	return Scale(1, axisScale), true
}

// parseTwoArgScale parses scale(sx[, sy]).
func parseTwoArgScale(parts []string) (Matrix2D, bool) {
	if len(parts) < 1 || len(parts) > maxTwoValueArgs {
		return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
	}

	xScale, isOK := parseUnitless(parts[0])
	if !isOK {
		return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
	}

	yScale := xScale
	if len(parts) == maxTwoValueArgs {
		yScale, isOK = parseUnitless(parts[1])
		if !isOK {
			return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
		}
	}

	return Scale(xScale, yScale), true
}

// parseRotateFunc parses rotate(deg).
func parseRotateFunc(parts []string) (Matrix2D, bool) {
	if len(parts) != 1 {
		return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
	}

	deg, ok := parseAngleDeg(parts[0])
	if !ok {
		return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
	}

	return RotateDeg(deg), true
}

// parseSkewFunc parses skew(ax[, ay]) and its skewx/skewy one-axis variants.
func parseSkewFunc(name string, parts []string) (Matrix2D, bool) {
	if name == transformFuncSkewx || name == "skewy" {
		return parseSingleAxisSkew(name, parts)
	}

	return parseTwoArgSkew(parts)
}

// parseSingleAxisSkew parses skewx(deg) / skewy(deg).
func parseSingleAxisSkew(name string, parts []string) (Matrix2D, bool) {
	if len(parts) != 1 {
		return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
	}

	deg, isOK := parseAngleDeg(parts[0])
	if !isOK {
		return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
	}

	if name == transformFuncSkewx {
		return SkewXDeg(deg), true
	}

	return SkewYDeg(deg), true
}

// parseTwoArgSkew parses skew(ax[, ay]).
func parseTwoArgSkew(parts []string) (Matrix2D, bool) {
	if len(parts) < 1 || len(parts) > maxTwoValueArgs {
		return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
	}

	xDeg, isOK := parseAngleDeg(parts[0])
	if !isOK {
		return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
	}

	yDeg := 0.0
	if len(parts) == maxTwoValueArgs {
		yDeg, isOK = parseAngleDeg(parts[1])
		if !isOK {
			return Matrix2D{}, false //nolint:exhaustruct // intentional zero fields
		}
	}

	return SkewXDeg(xDeg).Mul(SkewYDeg(yDeg)), true
}

func splitTransformArgs(args string) []string {
	if strings.TrimSpace(args) == "" {
		return nil
	}

	// Most transform functions take at most 4 args (translate/scale/rotate/
	// skew/matrix6). The stack array avoids a heap slice per function; a 5th
	// append grows onto the heap exactly like the old nil-slice append did.
	var buf [4]string
	parts := buf[:0]

	start := 0
	depth := 0

	for idx := range len(args) {
		switch args[idx] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(args[start:idx]))
				start = idx + 1
			}
		}
	}

	parts = append(parts, strings.TrimSpace(args[start:]))

	return parts
}

func parseUnitless(s string) (float64, bool) {
	s = strings.TrimSpace(s)

	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}

	return f, true
}

func parseAngleDeg(cssSheet string) (float64, bool) {
	cssSheet = strings.TrimSpace(strings.ToLower(cssSheet))
	if cssSheet == "" {
		return 0, false
	}

	switch {
	case strings.HasSuffix(cssSheet, "deg"):
		v, err := strconv.ParseFloat(strings.TrimSpace(cssSheet[:len(cssSheet)-3]), 64)

		return v, err == nil
	case strings.HasSuffix(cssSheet, "rad"):
		v, err := strconv.ParseFloat(strings.TrimSpace(cssSheet[:len(cssSheet)-3]), 64)
		if err != nil {
			return 0, false
		}

		return v * degreesInHalfCircle / math.Pi, true
	case strings.HasSuffix(cssSheet, "grad"):
		v, err := strconv.ParseFloat(strings.TrimSpace(cssSheet[:len(cssSheet)-4]), 64)
		if err != nil {
			return 0, false
		}

		return v * gradToDegFactor, true
	case strings.HasSuffix(cssSheet, "turn"):
		v, err := strconv.ParseFloat(strings.TrimSpace(cssSheet[:len(cssSheet)-4]), 64)
		if err != nil {
			return 0, false
		}

		return v * fullTurnDegrees, true
	default:
		// Unitless angles are invalid in modern CSS; accept bare numbers as deg
		// for authoring convenience in fixtures.
		v, err := strconv.ParseFloat(cssSheet, 64)

		return v, err == nil
	}
}

// parseTransformLength parses a translate length (px/pt/em/%).
// For percentages it returns pct=value and isPct=true so callers can defer
// resolution against the border box at layout time (spec: % of border-box).
// Absolute lengths return pt and isPct=false. em uses font-size.
func parseTransformLength(cssS string, fontSize float64) (float64, float64, bool, bool) {
	cssS = strings.TrimSpace(cssS)
	if cssS == "0" {
		return 0, 0, false, true
	}

	val, unit, ok := css.ParseLength(cssS)
	if !ok {
		// bare number = px per CSS Transforms for matrix e/f; for translate too historically
		if f, err := strconv.ParseFloat(cssS, 64); err == nil {
			return pxToPt(f), 0, false, true
		}

		return 0, 0, false, false
	}

	if unit == "%" {
		return 0, val, true, true
	}

	if unit == remUnit {
		return pxToPt(16) * val, 0, false, true //nolint:mnd // cssPxRoot 16 inlined
	}

	if pt, ok := lengthToPt(val, unit, fontSize); ok {
		return pt, 0, false, true
	}

	return 0, 0, false, false
}

// parseTransformOrigin parses CSS transform-origin (1–3 values; z ignored).
func parseTransformOrigin(value string, fontSize float64) (transformOriginSpec, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return transformOriginSpec{}, false //nolint:exhaustruct // intentional zero fields
	}

	parts := strings.Fields(value)
	if len(parts) == 0 || len(parts) > maxThreeValueArgs {
		return transformOriginSpec{}, false //nolint:exhaustruct // intentional zero fields
	}

	spec := defaultTransformOrigin()

	switch len(parts) {
	case 1:
		val, pct, ok := parseTransformOriginToken(parts[0], fontSize)
		if !ok {
			return transformOriginSpec{}, false //nolint:exhaustruct // intentional zero fields
		}

		tok := strings.ToLower(parts[0])
		if tok == cssVerticalAlignTop || tok == cssVerticalAlignBottom {
			spec.Y, spec.YPercent = val, pct
			spec.X, spec.XPercent = transformOriginMiddle, true
		} else {
			spec.X, spec.XPercent = val, pct
			spec.Y, spec.YPercent = transformOriginMiddle, true
		}
	case maxTwoValueArgs, maxThreeValueArgs:
		// Optional third value (z) ignored for 2D print.
		if !applyTransformOriginPair(&spec, parts[0], parts[1], fontSize) {
			return transformOriginSpec{}, false //nolint:exhaustruct // intentional zero fields
		}
	}

	return spec, true
}

// parseTransformOriginToken parses one transform-origin value into its value
// and whether it is a percentage.
func parseTransformOriginToken(tok string, fontSize float64) (float64, bool, bool) {
	tok = strings.ToLower(strings.TrimSpace(tok))
	switch tok {
	case floatLeft, cssVerticalAlignTop:
		return 0, true, true
	case fxCenter:
		return transformOriginMiddle, true, true
	case floatRight, cssVerticalAlignBottom:
		return oneHundred, true, true
	}

	if lv, unit, lok := css.ParseLength(tok); lok && unit == "%" {
		return lv, true, true
	}

	if pt, _, isPct, lok := parseTransformLength(tok, fontSize); lok && !isPct {
		return pt, false, true
	}

	return 0, false, false
}

// applyTransformOriginPair resolves a two-value horizontal/vertical origin
// pair, swapping axes when the values come in vertical-first order.
func applyTransformOriginPair(spec *transformOriginSpec, first, second string, fontSize float64) bool {
	firstTok, secondTok := strings.ToLower(first), strings.ToLower(second)
	firstIsY := firstTok == cssVerticalAlignTop || firstTok == cssVerticalAlignBottom
	secondIsY := secondTok == cssVerticalAlignTop || secondTok == cssVerticalAlignBottom
	secondIsX := secondTok == floatLeft || secondTok == floatRight

	valA, pageA, oka := parseTransformOriginToken(first, fontSize)
	valB, pbox, okb := parseTransformOriginToken(second, fontSize)

	if !oka || !okb {
		return false
	}

	if firstIsY && (secondIsX || !secondIsY) {
		// vertical horizontal → swap
		spec.Y, spec.YPercent = valA, pageA
		spec.X, spec.XPercent = valB, pbox
	} else {
		spec.X, spec.XPercent = valA, pageA
		spec.Y, spec.YPercent = valB, pbox
	}

	return true
}

// parseOpacityValue parses CSS opacity (number 0..1 or percentage).
func parseOpacityValue(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 1, false
	}

	if strings.HasSuffix(value, "%") {
		v, err := strconv.ParseFloat(strings.TrimSpace(value[:len(value)-1]), 64)
		if err != nil {
			return 1, false
		}

		return clamp01(v / oneHundred), true
	}

	v, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 1, false
	}

	return clamp01(v), true
}

// parseFilterOpacity extracts opacity() from a filter list; other functions
// are ignored (blur/drop-shadow are permanent print-engine non-goals).
func parseFilterOpacity(value string) (float64, bool) {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" || value == cssDisplayNone {
		return 1, false
	}

	found := false
	acc := 1.0
	rest := value

	for {
		rest = strings.TrimSpace(rest)
		if rest == "" {
			break
		}

		name, args, next, ok := splitTransformFunc(rest)
		if !ok {
			break
		}

		if name == "opacity" {
			if v, pok := parseOpacityValue(args); pok {
				acc *= v
				found = true
			}
		}
		// blur, brightness, etc. ignored
		rest = next
	}

	return acc, found
}

func clamp01(val float64) float64 {
	if val < 0 {
		return 0
	}

	if val > 1 {
		return 1
	}

	return val
}

// isRotateAxisToken reports whether tok is a bare rotate axis name.
func isRotateAxisToken(tok string) bool {
	axis := strings.ToLower(tok)

	return axis == "x" || axis == "y" || axis == "z"
}

// rotateAngleToken extracts the 2D angle token from a CSS rotate value.
// CSS rotate may be "<angle>" or "z <angle>" or "<axis> <angle>" (3d ignored);
// for 2D print the last angle token wins unless it is a bare axis name.
func rotateAngleToken(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" || strings.EqualFold(trimmed, cssDisplayNone) || strings.EqualFold(trimmed, resetInitial) {
		return "", false
	}

	fields := strings.Fields(trimmed)

	if len(fields) == 0 {
		return "", false
	}

	angleTok := fields[len(fields)-1]

	if len(fields) > 1 && isRotateAxisToken(angleTok) {
		// e.g. "rotate: z 12deg" weird order – fall back to first angle
		angleTok = fields[0]
	}

	return angleTok, true
}

// parseRotateAngle parses one CSS rotate angle into degrees.
func parseRotateAngle(value string) (float64, bool) {
	angleTok, ok := rotateAngleToken(value)
	if !ok {
		return 0, false
	}

	if deg, degOK := parseAngleDeg(angleTok); degOK {
		return deg, true
	}

	// Try legacy bare numbers that parseAngleDeg already handles; second
	// fallback via ParseFloat (treat as deg) for author convenience.
	if deg, err := strconv.ParseFloat(strings.TrimSpace(angleTok), 64); err == nil {
		return deg, true
	}

	return 0, false
}

// ApplyRotate implements the CSS `rotate` longhand (CSS Transforms Level 2).
// It parses a single angle (deg/rad/grad/turn or bare number as deg) and
// composes it into style.Transform / style.HasTransform. On invalid input the
// style is unchanged and false is returned. The composition uses post-multiply
// (style.Transform = style.Transform * RotateDeg) to match parseTransformList
// ordering and to allow successive individual properties to accumulate.
func ApplyRotate(style *ResolvedStyle, value string) bool {
	if style == nil {
		return false
	}

	deg, angleOK := parseRotateAngle(value)
	if !angleOK {
		return false
	}

	rot := RotateDeg(deg)
	style.Transform = style.Transform.Mul(rot)
	style.HasTransform = true

	return true
}

// ApplyScale implements the CSS `scale` longhand. It parses one or two
// unitless numbers (sx [sy]); a single number yields uniform scale.
// Invalid input leaves style unchanged. Composition is post-multiply like
// parseTransformList.
func ApplyScale(style *ResolvedStyle, value string) bool {
	if style == nil {
		return false
	}

	trimmed := strings.TrimSpace(value)

	if trimmed == "" || strings.EqualFold(trimmed, cssDisplayNone) || strings.EqualFold(trimmed, resetInitial) {
		return false
	}

	// scale may be comma-separated in some authoring; normalize to spaces.
	normalized := strings.ReplaceAll(trimmed, ",", " ")
	parts := strings.Fields(normalized)

	if len(parts) == 0 || len(parts) > maxThreeValueArgs {
		return false
	}

	scaleX, scaleOK := parseUnitless(parts[0])
	if !scaleOK {
		return false
	}

	scaleY := scaleX

	if len(parts) >= maxTwoValueArgs {
		second, secondOK := parseUnitless(parts[1])

		if !secondOK {
			return false
		}

		scaleY = second
	}

	// Third value (z) ignored for 2D print.
	scaled := Scale(scaleX, scaleY)
	style.Transform = style.Transform.Mul(scaled)
	style.HasTransform = true

	return true
}

// parseTranslateValues parses one or two translate lengths from already-split
// fields. The third (z) value is ignored by the caller for 2D print.
func parseTranslateValues(parts []string, fsize float64) (float64, float64, float64, float64, bool, bool, bool) {
	xLen, xPctVal, xPctSet, xOK := parseTransformLength(parts[0], fsize)
	if !xOK {
		return 0, 0, 0, 0, false, false, false
	}

	if len(parts) < maxTwoValueArgs {
		return xLen, 0, xPctVal, math.NaN(), xPctSet, false, true
	}

	yLen, yPctVal, yPctSet, yOK := parseTransformLength(parts[1], fsize)
	if !yOK {
		return 0, 0, 0, 0, false, false, false
	}

	return xLen, yLen, xPctVal, yPctVal, xPctSet, yPctSet, true
}

// ApplyTranslate implements the CSS `translate` longhand (CSS Transforms Level 2).
// It parses one or two lengths (tx [ty]); percentages are deferred and resolved
// against the border box at layout time, bare numbers are treated as px. The
// absolute part is post-multiplied into style.Transform and the percent part
// is stored in TranslateX/YPercent for resolution in stampBoxTransforms.
func ApplyTranslate(style *ResolvedStyle, value string, fsize float64) bool {
	if style == nil {
		return false
	}

	trimmed := strings.TrimSpace(value)

	if trimmed == "" || strings.EqualFold(trimmed, cssDisplayNone) || strings.EqualFold(trimmed, resetInitial) {
		return false
	}

	normalized := strings.ReplaceAll(trimmed, ",", " ")
	parts := strings.Fields(normalized)

	if len(parts) == 0 || len(parts) > maxThreeValueArgs {
		return false
	}

	transX, transY, xPct, yPct, xIsPct, yIsPct, parseOK := parseTranslateValues(parts, fsize)
	if !parseOK {
		return false
	}

	// Third value (z) ignored for 2D print.
	formed := Translate(transX, transY)
	style.Transform = style.Transform.Mul(formed)

	if xIsPct {
		style.TranslateXPercent = xPct
		style.TranslateXPercentSet = true
	}

	if yIsPct {
		style.TranslateYPercent = yPct
		style.TranslateYPercentSet = true
	}

	style.HasTransform = true

	return true
}

// stampBoxTransforms walks the laid-out tree and stamps composed 2D
// transform matrices (origin baked) onto display-list ops. Parent transforms
// compose around children; sibling flow geometry is unchanged.
//
// A single []bool covered bitmap replaces per-node map[int]struct{} sets —
// multi-page tables allocate tens of thousands of boxes and the map path was
// a top alloc_space hotspot.
func stampBoxTransforms(boxNode *box, parentAccum Matrix2D, ops []Op) {
	if boxNode == nil || len(ops) == 0 {
		return
	}

	covered := make([]bool, len(ops))
	stampBoxTransformsRec(boxNode, parentAccum, nil, nil, nil, identity3D(), false, IdentityMatrix(), ops, covered)
}

// restampBoxTransforms rebases already-stamped transforms after pagination or
// another flow pass has moved the owning boxes. The transform origin is stored
// in document coordinates, so retaining the old matrix would move transformed
// inline chrome away from its box when that box crosses a page boundary.
func restampBoxTransforms(boxNode *box, ops []Op) {
	// A tree with no transform styles (Blinkless pagination boxes) cannot
	// rebuild the matrices; keep the ones already baked onto the ops.
	if !boxTreeCarriesTransform(boxNode) {
		return
	}

	needsStamp := false

	for idx := range ops {
		if !ops[idx].XformSet {
			continue
		}

		needsStamp = true

		ops[idx].setXform(IdentityMatrix())
		ops[idx].XformSet = false
	}

	if needsStamp {
		for idx := range ops {
			ops[idx].setPaintOpacity(0)
		}

		stampBoxTransforms(boxNode, IdentityMatrix(), ops)
	}
}

// withPercentTranslate folds deferred translate percents into the box transform.
func withPercentTranslate(sty *ResolvedStyle, boxNode *box) Matrix2D {
	tform := sty.Transform

	if !sty.TranslateXPercentSet && !sty.TranslateYPercentSet {
		return tform
	}

	var transX, transY float64

	if sty.TranslateXPercentSet {
		transX = sty.TranslateXPercent / oneHundred * boxNode.w
	}

	if sty.TranslateYPercentSet {
		transY = sty.TranslateYPercent / oneHundred * boxNode.height
	}

	return tform.Mul(Translate(transX, transY))
}

// boxTransformAccum composes one box's baked transform onto its parent.
// parent is the tree parent (motion reference), perspAncestor the nearest
// ancestor carrying the perspective property, and positionedAncestor the
// nearest positioned ancestor; the stamp walk threads all three down because
// boxes carry no parent pointer. The motion-path local matrix folds in
// before the origin bake (Bake(local*tform) == Bake(local)*Bake(tform)), and
// a stored 3D side matrix flattens after the 2D bake under the ancestor
// camera, mirroring the upstream flat model.
//
//nolint:cyclop // boxTransformAccum keeps its decision branches together
func boxTransformAccum(boxNode *box, parentAccum Matrix2D, parent, perspAncestor, positionedAncestor *box) Matrix2D {
	sty := boxNode.style

	if sty == nil {
		return parentAccum
	}

	hasMotion := sty.Offset != "" || sty.OffsetPath != "" || sty.OffsetDistance != "" ||
		sty.OffsetRotate != "" || sty.OffsetAnchor != "" || sty.OffsetPosition != ""

	if !sty.HasTransform && !sty.HasTransform3D && !hasMotion {
		return parentAccum
	}

	tform := IdentityMatrix()
	if sty.HasTransform {
		tform = withPercentTranslate(sty, boxNode)
	}

	originX, originY := resolveTransformOrigin(sty.TransformOrigin, boxNode)

	if hasMotion {
		if local, ok := motionLocalForBox(sty, boxNode, parent, positionedAncestor, originX, originY); ok {
			tform = local.Mul(tform)
		}
	}

	baked := BakeOrigin(tform, originX, originY)

	if sty.HasTransform3D {
		chain := matrix3D(sty.Transform3D)
		dist, vanishX, vanishY := perspectiveCameraForBox(perspAncestor, chain, originX, originY)
		proj, _ := chain.flatten3D(vanishX-originX, vanishY-originY, dist)
		baked = baked.Mul(BakeOrigin(proj, originX, originY))
	}

	return parentAccum.Mul(baked)
}

//nolint:cyclop,funlen // stampBoxTransformsRec keeps its decision branches together
func stampBoxTransformsRec(
	boxNode *box, parentAccum Matrix2D, parent, perspAncestor, positionedAncestor *box,
	chain matrix3D, chainActive bool, chainBase Matrix2D, ops []Op, covered []bool,
) {
	if boxNode == nil {
		return
	}

	accum := boxTransformAccum(boxNode, parentAccum, parent, perspAncestor, positionedAncestor)

	childPersp, childPositioned := perspAncestor, positionedAncestor
	childParentAccum := accum
	childChain := identity3D()
	childActive := false
	childBase := IdentityMatrix()

	var chainFacing float64

	useChainFacing := false

	if sty := boxNode.style; sty != nil {
		if sty.HasPerspective {
			childPersp = boxNode
		}

		if sty.Position != "" && sty.Position != positionStatic {
			childPositioned = boxNode
		}

		// preserve-3d (102.2.10): compose this box into the active 3D
		// chain in absolute coordinates and flatten once, instead of
		// flattening per level. Flat boxes end the chain at their own
		// boundary (the grown chain flattens for their exclusive ops,
		// children restart flat). Motion-path boxes end the chain too:
		// their local matrix is 2D-only, so composition through them is
		// the flat bake on top of the flattened chain. Helpers live in
		// position_tail.go.
		isPreserve := sty.TransformStyle == "preserve-3d"
		hasMotion := boxHasMotionTransform(sty)

		switch {
		case isPreserve && !chainActive && !hasMotion:
			originX, originY := resolveTransformOrigin(sty.TransformOrigin, boxNode)
			own := bakedBox3DAbsolute(boxNode, originX, originY)
			accum = parentAccum.Mul(flattenAbsoluteChain(own, perspAncestor, originX, originY))
			childParentAccum, childChain, childActive, childBase = parentAccum, own, true, parentAccum
			chainFacing, useChainFacing = own[10], sty.HasTransform3D
		case chainActive && isPreserve && !hasMotion:
			originX, originY := resolveTransformOrigin(sty.TransformOrigin, boxNode)
			grown := chain.mul(bakedBox3DAbsolute(boxNode, originX, originY))
			accum = chainBase.Mul(flattenAbsoluteChain(grown, perspAncestor, originX, originY))
			childParentAccum, childChain, childActive, childBase = chainBase, grown, true, chainBase
			chainFacing, useChainFacing = grown[10], sty.HasTransform3D
		case chainActive && !hasMotion:
			originX, originY := resolveTransformOrigin(sty.TransformOrigin, boxNode)
			grown := chain.mul(bakedBox3DAbsolute(boxNode, originX, originY))
			accum = chainBase.Mul(flattenAbsoluteChain(grown, perspAncestor, originX, originY))
			childParentAccum = accum
			chainFacing, useChainFacing = grown[10], sty.HasTransform3D
		case chainActive && hasMotion:
			flat := chainBase.Mul(flattenAbsoluteChain(chain, perspAncestor, 0, 0))
			accum = boxTransformAccum(boxNode, flat, parent, perspAncestor, positionedAncestor)
			childParentAccum = accum
		}

		// perspective reaches only the direct children of the element that
		// carries it, and deeper descendants only through a preserve-3d
		// chain. A flat box ends the camera for everything below it.
		if !sty.HasPerspective && !childActive {
			childPersp = nil
		}
	}

	for _, c := range boxNode.children {
		stampBoxTransformsRec(c, childParentAccum, boxNode, childPersp, childPositioned,
			childChain, childActive, childBase, ops, covered)
	}

	// Mark child-owned ranges, stamp exclusive ops, then clear for siblings.
	for _, c := range boxNode.children {
		markBoxOpsCovered(c, ops, covered, true)
	}

	if preserveBackfaceCulledWithFacing(boxNode, chainFacing, useChainFacing) {
		zeroExclusiveBackfaceOps(boxNode, ops, covered)
	} else {
		stampExclusiveTransformOps(boxNode, accum, ops, covered)
	}

	stampExclusiveOpacityOps(boxNode, ops, covered)
	stampCoveredOpacityOps(boxNode, ops, covered)

	for _, c := range boxNode.children {
		markBoxOpsCovered(c, ops, covered, false)
	}
}

// backfaceCulledForBox reports whether the box's own face turns away from the
// viewer under backface-visibility:hidden. Facing comes from the stored 3D
// side matrix; 2D content (no side matrix) never culls.
func backfaceCulledForBox(boxNode *box) bool {
	sty := boxNode.style
	if sty == nil || !sty.HasTransform3D || !boxOwnsOps(boxNode) {
		return false
	}

	_, facing := matrix3D(sty.Transform3D).flatten3D(0, 0, 0)

	return BackfaceCulled(facing, sty.BackfaceVisibility)
}

// zeroExclusiveBackfaceOps hides one box's exclusive ops by deactivating them
// (Kind = OpKindNoop, skipped by paint) so no ink or text reaches the PDF.
// Child-owned ops keep their own visibility.
func zeroExclusiveBackfaceOps(boxNode *box, ops []Op, covered []bool) {
	end := boxNode.opEnd
	if end >= len(ops) {
		end = len(ops) - 1
	}

	for idx := boxNode.opStart; idx <= end; idx++ {
		if covered[idx] {
			continue
		}

		ops[idx].Kind = OpKindNoop
		ops[idx].W, ops[idx].H = 0, 0
		ops[idx].setXform(IdentityMatrix())
		ops[idx].XformSet = false
		ops[idx].setPaintOpacity(0)
	}
}

// markBoxOpsCovered records or clears the display-list ops owned by child boxNode.
func markBoxOpsCovered(boxNode *box, ops []Op, covered []bool, record bool) {
	if !boxOwnsOps(boxNode) {
		return
	}

	end := boxNode.opEnd
	if end >= len(ops) {
		end = len(ops) - 1
	}

	for idx := boxNode.opStart; idx <= end; idx++ {
		covered[idx] = record
	}
}

// boxOwnsOps reports whether boxNode has a non-empty range of exclusive ops.
func boxOwnsOps(boxNode *box) bool {
	return boxNode.opEnd >= boxNode.opStart && boxNode.opStart >= 0
}

// stampExclusiveTransformOps applies the accumulated transform to ops owned
// exclusively by boxNode; child-owned ops keep the child's own transform.
func stampExclusiveTransformOps(boxNode *box, accum Matrix2D, ops []Op, covered []bool) {
	if accum.IsIdentity() || !boxOwnsOps(boxNode) {
		return
	}

	end := boxNode.opEnd
	if end >= len(ops) {
		end = len(ops) - 1
	}

	for idx := boxNode.opStart; idx <= end; idx++ {
		if covered[idx] {
			continue
		}

		ops[idx].setXform(accum)
		ops[idx].XformSet = true
	}
}

// stampExclusiveOpacityOps multiplies boxNode's opacity onto its exclusive ops.
func stampExclusiveOpacityOps(boxNode *box, ops []Op, covered []bool) {
	if boxNode.style == nil || boxNode.style.Opacity >= 1 || !boxOwnsOps(boxNode) {
		return
	}

	end := boxNode.opEnd
	if end >= len(ops) {
		end = len(ops) - 1
	}

	opacityBase := boxNode.style.Opacity

	for idx := boxNode.opStart; idx <= end; idx++ {
		if covered[idx] {
			continue
		}

		opacity := opacityBase
		if ops[idx].PaintOpacity > 0 && ops[idx].PaintOpacity < 1 {
			opacity *= ops[idx].PaintOpacity
		}

		ops[idx].setPaintOpacity(opacity)
	}
}

// stampCoveredOpacityOps composes boxNode's ancestor opacity through
// child-owned ops (opacity composites through descendants).
func stampCoveredOpacityOps(boxNode *box, ops []Op, covered []bool) {
	if boxNode.style == nil || boxNode.style.Opacity >= 1 || !boxOwnsOps(boxNode) {
		return
	}

	end := boxNode.opEnd
	if end >= len(ops) {
		end = len(ops) - 1
	}

	opacityBase := boxNode.style.Opacity

	for idx := boxNode.opStart; idx <= end; idx++ {
		if !covered[idx] {
			continue
		}

		if ops[idx].PaintOpacity > 0 && ops[idx].PaintOpacity < 1 {
			ops[idx].setPaintOpacity(opacityBase * ops[idx].PaintOpacity)
		} else {
			ops[idx].setPaintOpacity(opacityBase)
		}
	}
}

// pdfCTMFromCSS returns the PDF cm matrix equivalent to applying cssXform in
// canvas space (y-down) given canvas→PDF map C(x,y)=(ml+x, K-y).
//
//	CTM = C ∘ cssXform ∘ C⁻¹
func pdfCTMFromCSS(
	matrix Matrix2D, pageIdx int, contentH float64, opts PaintOptions, pageH float64,
) (float64, float64, float64, float64, float64, float64) {
	margL := opts.MarginLeft
	keyK := pageH - opts.MarginTop + float64(pageIdx)*contentH
	coeffA := matrix.A
	coeffB := -matrix.B
	coeffC := -matrix.C
	coeffD := matrix.D
	offsetE := (1-matrix.A)*margL + matrix.C*keyK + matrix.E
	offsetF := keyK*(1-matrix.D) + matrix.B*margL - matrix.F

	return coeffA, coeffB, coeffC, coeffD, offsetE, offsetF
}
