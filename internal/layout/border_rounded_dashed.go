package layout

import "math"

const roundedDashArcSteps = 12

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

	return top == sty.BorderRight && top == sty.BorderBottom && top == sty.BorderLeft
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

	pts := roundedPerimeterPoints(posX, posY, width, height, radii, strokeW/2)
	if len(pts) < 2 {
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
			p0, p1 := run[i-1], run[i]
			ops = append(ops, Op{
				Kind:  OpLine,
				X:     p0.x,
				Y:     p0.y,
				W:     p1.x - p0.x,
				H:     p1.y - p0.y,
				R:     side.Color[0],
				G:     side.Color[1],
				B:     side.Color[2],
				Width: strokeW,
			})
		}
	}

	return ops
}

func roundedPerimeterPoints(posX, posY, width, height float64, radii [4]float64, inset float64) []roundedDashPoint {
	x0, y0 := posX+inset, posY+inset
	x1, y1 := posX+width-inset, posY+height-inset
	if x1 <= x0 || y1 <= y0 {
		return nil
	}

	innerW, innerH := x1-x0, y1-y0
	var r [4]float64
	for i := range 4 {
		r[i] = math.Max(0, radii[i]-inset)
	}
	scale := 1.0
	if sum := r[0] + r[1]; sum > innerW && sum > 0 {
		scale = math.Min(scale, innerW/sum)
	}
	if sum := r[3] + r[2]; sum > innerW && sum > 0 {
		scale = math.Min(scale, innerW/sum)
	}
	if sum := r[0] + r[3]; sum > innerH && sum > 0 {
		scale = math.Min(scale, innerH/sum)
	}
	if sum := r[1] + r[2]; sum > innerH && sum > 0 {
		scale = math.Min(scale, innerH/sum)
	}
	for i := range 4 {
		r[i] *= scale
	}

	pts := make([]roundedDashPoint, 0, 4*(roundedDashArcSteps+2))
	appendArc := func(cx, cy, rad, startAngle float64) {
		if rad <= 0 {
			pts = append(pts, roundedDashPoint{x: cx, y: cy})
			return
		}
		for s := 0; s <= roundedDashArcSteps; s++ {
			a := startAngle + (math.Pi/2)*float64(s)/roundedDashArcSteps
			pts = append(pts, roundedDashPoint{
				x: cx + rad*math.Cos(a),
				y: cy + rad*math.Sin(a),
			})
		}
	}

	appendArc(x1-r[1], y0+r[1], r[1], 3*math.Pi/2)
	appendArc(x1-r[2], y1-r[2], r[2], 0)
	appendArc(x0+r[3], y1-r[3], r[3], math.Pi/2)
	appendArc(x0+r[0], y0+r[0], r[0], math.Pi)
	if len(pts) > 0 {
		pts = append(pts, pts[0])
	}

	return pts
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
		p0, p1 := pts[i-1], pts[i]
		seg := math.Hypot(p1.x-p0.x, p1.y-p0.y)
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

		t0 := math.Max(0, (start-acc)/seg)
		t1 := math.Min(1, (end-acc)/seg)
		q0 := roundedDashPoint{x: p0.x + t0*(p1.x-p0.x), y: p0.y + t0*(p1.y-p0.y)}
		q1 := roundedDashPoint{x: p0.x + t1*(p1.x-p0.x), y: p0.y + t1*(p1.y-p0.y)}
		if len(out) == 0 {
			out = append(out, q0)
		}
		out = append(out, q1)
		acc = segEnd
	}

	return out
}
