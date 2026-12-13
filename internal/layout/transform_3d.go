package layout

import (
	"math"
	"strings"
)

// --- 3D flattening (CSS Transforms 2, flat subset) ---
//
// Row-major 4x4, column vectors, CSS handedness (+x right, +y down, +z toward
// viewer). The paint pipeline stays 2D: a 3D list flattens onto the page plane
// through flatten3D. Flat boxes flatten per level; preserve-3d boxes compose
// absolute-baked matrices in the stamp walk and flatten once (see
// bakedBox3DAbsolute in position_tail.go).

type matrix3D [16]float64

const (
	matrix3DArgCount       = 16
	rotate3DAxisPartCount  = 4
	rotate3DAxisEpsilon    = 1e-9
	perspectiveFoldEpsilon = 1e-6
	perspectiveDistEpsilon = 1e-12
)

func identity3D() matrix3D {
	return matrix3D{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

func (mat matrix3D) mul(other matrix3D) matrix3D {
	var out matrix3D

	for row := range 4 {
		for col := range 4 {
			sum := 0.0
			for k := range 4 {
				sum += mat[row*4+k] * other[k*4+col]
			}

			out[row*4+col] = sum
		}
	}

	return out
}

func rotateX3D(deg float64) matrix3D {
	rad := deg * math.Pi / degreesInHalfCircle
	cosV, sinV := math.Cos(rad), math.Sin(rad)

	return matrix3D{
		1, 0, 0, 0,
		0, cosV, -sinV, 0,
		0, sinV, cosV, 0,
		0, 0, 0, 1,
	}
}

func rotateY3D(deg float64) matrix3D {
	rad := deg * math.Pi / degreesInHalfCircle
	cosV, sinV := math.Cos(rad), math.Sin(rad)

	return matrix3D{
		cosV, 0, sinV, 0,
		0, 1, 0, 0,
		-sinV, 0, cosV, 0,
		0, 0, 0, 1,
	}
}

func rotateZ3D(deg float64) matrix3D {
	rad := deg * math.Pi / degreesInHalfCircle
	cosV, sinV := math.Cos(rad), math.Sin(rad)

	return matrix3D{
		cosV, -sinV, 0, 0,
		sinV, cosV, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

func rotate3DAxis(axisX, axisY, axisZ, deg float64) matrix3D {
	rad := deg * math.Pi / degreesInHalfCircle
	cosV, sinV := math.Cos(rad), math.Sin(rad)
	oneMinus := 1 - cosV

	return matrix3D{
		cosV + axisX*axisX*oneMinus, axisX*axisY*oneMinus - axisZ*sinV, axisX*axisZ*oneMinus + axisY*sinV, 0,
		axisY*axisX*oneMinus + axisZ*sinV, cosV + axisY*axisY*oneMinus, axisY*axisZ*oneMinus - axisX*sinV, 0,
		axisZ*axisX*oneMinus - axisY*sinV, axisZ*axisY*oneMinus + axisX*sinV, cosV + axisZ*axisZ*oneMinus, 0,
		0, 0, 0, 1,
	}
}

func translateZ3D(depth float64) matrix3D {
	return matrix3D{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, depth,
		0, 0, 0, 1,
	}
}

func scaleZ3D(factor float64) matrix3D {
	return matrix3D{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, factor, 0,
		0, 0, 0, 1,
	}
}

func perspective3D(dist float64) matrix3D {
	return matrix3D{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, -1 / dist, 1,
	}
}

func (mat matrix3D) apply3D(px, py, pz float64) (float64, float64, float64) {
	return mat[0]*px + mat[1]*py + mat[2]*pz + mat[3],
		mat[4]*px + mat[5]*py + mat[6]*pz + mat[7],
		mat[8]*px + mat[9]*py + mat[10]*pz + mat[11]
}

func finite3D(mat matrix3D) bool {
	for _, val := range mat {
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return false
		}
	}

	return true
}

// flatten3D projects the z=0 plane onto the page plane and returns the 2D
// affine plus the facing sign (transformed +z normal; negative = back face).
// dist > 0 applies the perspective divide dist/(dist-z) about the vanishing
// point; dist <= 0 is orthographic. The divide denominator is clamped so a
// point on or behind the camera stays finite (bounded singular transforms).
func (mat matrix3D) flatten3D(vanishX, vanishY, dist float64) (Matrix2D, float64) {
	return mat.flatten3DAt(0, 0, vanishX, vanishY, dist)
}

// flatten3DAt is flatten3D with the affine fitted at (refX, refY) instead of
// the page origin. A perspective divide is not linear, so a three-point
// affine fit is exact only next to its reference point and drifts in
// proportion to the distance from it. Absolute preserve-3d chains pass the
// box transform origin so the fit is tight where the box is painted; fitting
// at (0, 0) scaled and shifted boxes far down the page (a 3D card in a table
// row landed about 20 percent off its stage).
//
//nolint:cyclop // flatten3DAt keeps its decision branches together
func (mat matrix3D) flatten3DAt(refX, refY, vanishX, vanishY, dist float64) (Matrix2D, float64) {
	facing := mat[10]
	if !finite3D(mat) || math.IsNaN(vanishX) || math.IsNaN(vanishY) || math.IsInf(vanishX, 0) || math.IsInf(vanishY, 0) {
		return IdentityMatrix(), facing
	}

	project := func(px, py, pz float64) (float64, float64) {
		transX, transY, transZ := mat.apply3D(px, py, pz)
		scale := 1.0

		if dist > 0 {
			denom := dist - transZ
			if denom <= dist*perspectiveFoldEpsilon {
				denom = dist * perspectiveFoldEpsilon
			}

			scale = dist / denom
		}

		return vanishX + (transX-vanishX)*scale, vanishY + (transY-vanishY)*scale
	}

	originX, originY := project(refX, refY, 0)
	xx, xy := project(refX+1, refY, 0)
	yx, yy := project(refX, refY+1, 0)
	scaleX, shearY, shearX, scaleY := xx-originX, xy-originY, yx-originX, yy-originY
	baked := Matrix2D{
		A: scaleX, B: shearY, C: shearX, D: scaleY,
		E: originX - scaleX*refX - shearX*refY,
		F: originY - shearY*refX - scaleY*refY,
	}

	for _, val := range [6]float64{baked.A, baked.B, baked.C, baked.D, baked.E, baked.F} {
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return IdentityMatrix(), facing
		}
	}

	return baked, facing
}

// selfPerspectiveDist recovers an in-list perspective() distance from the w
// row: a lone perspective(d) leaves -1/d at [14].
func (mat matrix3D) selfPerspectiveDist() float64 {
	if mat[14] < -perspectiveDistEpsilon {
		return -1 / mat[14]
	}

	return 0
}

// parse3DFunc parses one pure-3D transform function (rotateX/Y/Z, rotate3d,
// translateZ, scaleZ, perspective(), matrix3d).
//
//nolint:gocognit,gocyclo,cyclop,funlen // parse3DFunc keeps its nested guards with the steps they protect
func parse3DFunc(name, args string, fontSize float64) (matrix3D, bool) {
	parts := splitTransformArgs(args)

	switch name {
	case "rotatex", "rotatey", "rotatez":
		if len(parts) != 1 {
			return matrix3D{}, false
		}

		deg, ok := parseAngleDeg(parts[0])
		if !ok {
			return matrix3D{}, false
		}

		switch name {
		case "rotatex":
			return rotateX3D(deg), true
		case "rotatey":
			return rotateY3D(deg), true
		default:
			return rotateZ3D(deg), true
		}
	case "rotate3d":
		if len(parts) != rotate3DAxisPartCount {
			return matrix3D{}, false
		}

		var nums [rotate3DAxisPartCount]float64

		for idx := range 3 {
			val, ok := parseUnitless(parts[idx])
			if !ok {
				return matrix3D{}, false
			}

			nums[idx] = val
		}

		deg, ok := parseAngleDeg(parts[3])
		if !ok {
			return matrix3D{}, false
		}

		axisLen := math.Sqrt(nums[0]*nums[0] + nums[1]*nums[1] + nums[2]*nums[2])
		if axisLen < rotate3DAxisEpsilon {
			return matrix3D{}, false
		}

		return rotate3DAxis(nums[0]/axisLen, nums[1]/axisLen, nums[2]/axisLen, deg), true
	case "translatez":
		if len(parts) != 1 {
			return matrix3D{}, false
		}

		lengthPt, _, isPct, ok := parseTransformLength(parts[0], fontSize)

		if !ok || isPct {
			return matrix3D{}, false
		}

		return translateZ3D(lengthPt), true
	case "scalez":
		if len(parts) != 1 {
			return matrix3D{}, false
		}

		num, ok := parseUnitless(parts[0])

		if !ok || math.IsNaN(num) || math.IsInf(num, 0) {
			return matrix3D{}, false
		}

		return scaleZ3D(num), true
	case "perspective":
		if len(parts) != 1 {
			return matrix3D{}, false
		}

		lengthPt, _, isPct, ok := parseTransformLength(parts[0], fontSize)

		if !ok || isPct || lengthPt <= 0 {
			return matrix3D{}, false
		}

		return perspective3D(lengthPt), true
	case "matrix3d":
		if len(parts) != matrix3DArgCount {
			return matrix3D{}, false
		}

		var colMajor [matrix3DArgCount]float64

		for idx, part := range parts {
			val, ok := parseUnitless(part)
			if !ok || math.IsNaN(val) || math.IsInf(val, 0) {
				return matrix3D{}, false
			}

			colMajor[idx] = val
		}

		// CSS matrix3d is column-major; storage is row-major.
		return matrix3D{
			colMajor[0], colMajor[4], colMajor[8], colMajor[12],
			colMajor[1], colMajor[5], colMajor[9], colMajor[13],
			colMajor[2], colMajor[6], colMajor[10], colMajor[14],
			colMajor[3], colMajor[7], colMajor[11], colMajor[15],
		}, true
	default:
		return matrix3D{}, false
	}
}

// parseTranslate3DFunc parses translate3d(tx, ty, tz): the plane part follows
// the 2D translate path (percentages deferred); tz rides the 3D side matrix.
func parseTranslate3DFunc(parts []string, fontSize float64) (Matrix2D, float64, float64, matrix3D, bool) {
	if len(parts) != maxThreeValueArgs {
		return Matrix2D{}, math.NaN(), math.NaN(), matrix3D{}, false //nolint:exhaustruct // intentional zero fields
	}

	plane, xPct, yPct, ok := parseTranslateFunc("translate", parts[:maxTwoValueArgs], fontSize)
	if !ok {
		return Matrix2D{}, math.NaN(), math.NaN(), matrix3D{}, false //nolint:exhaustruct // intentional zero fields
	}

	depth, _, isPct, depthOK := parseTransformLength(parts[2], fontSize)
	if !depthOK || isPct {
		return Matrix2D{}, math.NaN(), math.NaN(), matrix3D{}, false //nolint:exhaustruct // intentional zero fields
	}

	return plane, xPct, yPct, translateZ3D(depth), true
}

// parseScale3DFunc parses scale3d(sx, sy, sz).
func parseScale3DFunc(parts []string) (Matrix2D, matrix3D, bool) {
	if len(parts) != maxThreeValueArgs {
		return Matrix2D{}, matrix3D{}, false //nolint:exhaustruct // intentional zero fields
	}

	plane, ok := parseScaleFunc("scale", parts[:maxTwoValueArgs])
	if !ok {
		return Matrix2D{}, matrix3D{}, false //nolint:exhaustruct // intentional zero fields
	}

	depth, depthOK := parseUnitless(parts[2])
	if !depthOK || math.IsNaN(depth) || math.IsInf(depth, 0) {
		return Matrix2D{}, matrix3D{}, false //nolint:exhaustruct // intentional zero fields
	}

	return plane, scaleZ3D(depth), true
}

// FlattenMatrix3D projects a row-major 3D matrix onto the page plane. It is
// the stamp-time projector the perspective/backface integrator patch uses
// with an ancestor camera (vanishing point + distance in points).
func FlattenMatrix3D(mat [16]float64, vanishX, vanishY, dist float64) (Matrix2D, float64) {
	return matrix3D(mat).flatten3D(vanishX, vanishY, dist)
}

// --- perspective / transform-style / backface-visibility values ---

// ParsePerspectiveValue parses the perspective property: none clears the
// camera; a positive length stores its distance in points.
func ParsePerspectiveValue(value string, fontSize float64) (float64, bool, bool) {
	val := strings.TrimSpace(strings.ToLower(value))
	if val == "" {
		return 0, false, false
	}

	if val == cssDisplayNone {
		return 0, false, true
	}

	pt, _, isPct, ok := parseTransformLength(val, fontSize)
	if !ok || isPct || pt <= 0 {
		return 0, false, false
	}

	return pt, true, true
}

// IsValidTransformStyleValue reports whether value is flat or preserve-3d.
func IsValidTransformStyleValue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "flat", "preserve-3d":
		return true
	default:
		return false
	}
}

// IsValidBackfaceVisibilityValue reports whether value is visible or hidden.
func IsValidBackfaceVisibilityValue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case contentVisibilityVisible, "hidden":
		return true
	default:
		return false
	}
}

// BackfaceCulled reports whether a face with the given facing sign (the
// transformed +z normal from flatten3D) hides under backface-visibility.
// Only hidden culls, and only a strictly negative facing (exactly edge-on
// at 0 still paints).
func BackfaceCulled(facing float64, visibility string) bool {
	return strings.EqualFold(strings.TrimSpace(visibility), "hidden") && facing < 0
}

// perspectiveCenter returns the vanishing point for the perspective set on
// perspBox: its border-box origin shifted by perspective-origin, or the
// border-box center when no origin was declared (CSS Transforms 2 default).
func perspectiveCenter(perspBox *box) (float64, float64) {
	if perspBox == nil {
		return 0, 0
	}

	sty := perspBox.style
	if sty == nil || !sty.PerspectiveOriginSet {
		return resolveBorderBoxOrigin(defaultTransformOrigin(), perspBox)
	}

	return resolveBorderBoxOrigin(sty.PerspectiveOrigin, perspBox)
}

// perspectiveCameraForBox selects the flatten camera for one 3D box: the
// nearest ancestor perspective property when present, else an in-list
// perspective() distance with the transform origin as vanishing point, else
// orthographic (dist 0).
func perspectiveCameraForBox(perspAncestor *box, chain matrix3D, originX, originY float64) (float64, float64, float64) {
	if perspAncestor != nil && perspAncestor.style != nil && perspAncestor.style.HasPerspective {
		vanishX, vanishY := perspectiveCenter(perspAncestor)

		return perspAncestor.style.PerspectiveDist, vanishX, vanishY
	}

	if dist := chain.selfPerspectiveDist(); dist > 0 {
		return dist, originX, originY
	}

	return 0, originX, originY
}
