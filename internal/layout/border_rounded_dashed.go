package layout

import "math"

const roundedDashArcSteps = 12
const roundedDashHalf = 2
const roundedDashArcPointExtra = 2
const roundedDashThreeQuarterTurn = 3

type roundedDashPoint struct {
	x, y float64
}

// uniformRoundedDashedBorder reports whether all four sides share one visible
// dashed or dotted border (same width, color, and style).
func uniformRoundedDashedBorder(sty ResolvedStyle) bool {
	top := sty.BorderTop
	if top.Transparent || borderPaint(top) <= 0 {
		return false
	}

	if top.Style != borderStyleDashed && top.Style != borderStyleDotted {
		return false
	}

	return top == sty.BorderRight && sty.BorderRight == sty.BorderBottom && sty.BorderBottom == sty.BorderLeft
}

// roundedDashedBorderOps strokes a uniform dashed or dotted rounded rectangle
// by walking the inset rounded perimeter in arc-length steps and emitting
// OpLine segments for each dash.
func (e *engine) roundedDashedBorderOps(
	sty ResolvedStyle, posX, posY, width, height float64, radii [4]float64,
) []Op {
	side := sty.BorderTop
	strokeW := e.scalePt(borderPaint(side))

	if strokeW <= 0 || width <= 0 || height <= 0 {
		return nil
	}

	pts := roundedPerimeterPoints(posX, posY, width, height, radii, strokeW/roundedDashHalf)
	if len(pts) < roundedDashHalf {
		return nil
	}

	totalLen := roundedPolylineLength(pts)
	if totalLen <= 0 {
		return nil
	}

	drawLen, gap, _ := dashedSegmentMetrics(totalLen, strokeW, side.Style == borderStyleDotted)
	if drawLen <= 0 {
		return nil
	}

	step := drawLen + gap
	if step <= 0 {
		step = drawLen
	}

	var ops []Op

	for start := 0.0; start < totalLen; start += step {
		end := math.Min(start+drawLen, totalLen)

		run := sliceRoundedPolyline(pts, start, end)

		for i := 1; i < len(run); i++ {
			startPoint, endPoint := run[i-1], run[i]

			var lineOp Op
			lineOp.Kind = OpLine
			lineOp.X, lineOp.Y = startPoint.x, startPoint.y
			lineOp.W, lineOp.H = endPoint.x-startPoint.x, endPoint.y-startPoint.y
			lineOp.R, lineOp.G, lineOp.B = side.Color[0], side.Color[1], side.Color[2]
			lineOp.Width = strokeW
			ops = append(ops, lineOp)
		}
	}

	return ops
}

func roundedPerimeterPoints(posX, posY, width, height float64, radii [4]float64, inset float64) []roundedDashPoint {
	minX, minY := posX+inset, posY+inset
	maxX, maxY := posX+width-inset, posY+height-inset

	if maxX <= minX || maxY <= minY {
		return nil
	}

	innerW, innerH := maxX-minX, maxY-minY
	innerRadii := clampRoundedDashRadii(radii, inset, innerW, innerH)
	pts := make([]roundedDashPoint, 0, len(radii)*(roundedDashArcSteps+roundedDashArcPointExtra))
	quarterTurn := math.Pi / roundedDashHalf
	halfTurn := math.Pi

	appendRoundedDashArc(&pts, maxX-innerRadii[1], minY+innerRadii[1], innerRadii[1],
		roundedDashThreeQuarterTurn*quarterTurn)
	appendRoundedDashArc(&pts, maxX-innerRadii[2], maxY-innerRadii[2], innerRadii[2], 0)
	appendRoundedDashArc(&pts, minX+innerRadii[3], maxY-innerRadii[3], innerRadii[3], quarterTurn)
	appendRoundedDashArc(&pts, minX+innerRadii[0], minY+innerRadii[0], innerRadii[0], halfTurn)

	if len(pts) > 0 {
		pts = append(pts, pts[0])
	}

	return pts
}

func clampRoundedDashRadii(radii [4]float64, inset, innerW, innerH float64) [4]float64 {
	innerRadii := radii
	for idx := range innerRadii {
		innerRadii[idx] = math.Max(0, innerRadii[idx]-inset)
	}

	scale := 1.0

	for _, pair := range [][3]float64{
		{innerRadii[0], innerRadii[1], innerW},
		{innerRadii[3], innerRadii[2], innerW},
		{innerRadii[0], innerRadii[3], innerH},
		{innerRadii[1], innerRadii[2], innerH},
	} {
		sum := pair[0] + pair[1]
		if sum > pair[2] && sum > 0 {
			scale = math.Min(scale, pair[2]/sum)
		}
	}

	for idx := range innerRadii {
		innerRadii[idx] *= scale
	}

	return innerRadii
}

func appendRoundedDashArc(points *[]roundedDashPoint, centerX, centerY, radius, startAngle float64) {
	if radius <= 0 {
		*points = append(*points, roundedDashPoint{x: centerX, y: centerY})

		return
	}

	for step := 0; step <= roundedDashArcSteps; step++ {
		angle := startAngle + (math.Pi/roundedDashHalf)*float64(step)/roundedDashArcSteps
		*points = append(*points, roundedDashPoint{
			x: centerX + radius*math.Cos(angle),
			y: centerY + radius*math.Sin(angle),
		})
	}
}

func roundedPolylineLength(pts []roundedDashPoint) float64 {
	total := 0.0
	for i := 1; i < len(pts); i++ {
		total += math.Hypot(pts[i].x-pts[i-1].x, pts[i].y-pts[i-1].y)
	}

	return total
}

func sliceRoundedPolyline(pts []roundedDashPoint, start, end float64) []roundedDashPoint {
	if end <= start || len(pts) < 2 {
		return nil
	}

	var out []roundedDashPoint

	acc := 0.0

	for i := 1; i < len(pts); i++ {
		startPoint, endPoint := pts[i-1], pts[i]
		seg := math.Hypot(endPoint.x-startPoint.x, endPoint.y-startPoint.y)

		if seg <= 0 {
			continue
		}

		segEnd := acc + seg

		if segEnd < start {
			acc = segEnd

			continue
		}

		if acc > end {
			break
		}

		startFraction := math.Max(0, (start-acc)/seg)
		endFraction := math.Min(1, (end-acc)/seg)

		if len(out) == 0 {
			out = append(out, roundedDashPoint{
				x: startPoint.x + startFraction*(endPoint.x-startPoint.x),
				y: startPoint.y + startFraction*(endPoint.y-startPoint.y),
			})
		}

		out = append(out, roundedDashPoint{
			x: startPoint.x + endFraction*(endPoint.x-startPoint.x),
			y: startPoint.y + endFraction*(endPoint.y-startPoint.y),
		})
		acc = segEnd
	}

	return out
}
