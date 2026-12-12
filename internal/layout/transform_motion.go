package layout

import (
	"math"
	"strconv"
	"strings"
)

// --- Motion path (offset-*) ---

// CSS Motion Path 1 subset: offset-path (path/ray/polygon/inset/circle/
// ellipse), offset-distance, offset-rotate, offset-anchor, offset-position
// and the offset shorthand, resolved into one Matrix2D at stamp time. Path
// coordinates resolve against a reference box (the containing block); the
// anchor resolves against the element border box. There is no local SVG path
// parser to reuse (inline SVG rasterizes externally), so path() flattens
// here with a bounded segment budget; arcs flatten to a straight chord,
// matching the upstream Blinkless motion geometry.
type offsetLen struct {
	pt    float64
	pct   float64
	isPct bool
}

func (lenVal offsetLen) at(total float64) float64 {
	if lenVal.isPct {
		return total * lenVal.pct / oneHundred
	}

	return lenVal.pt
}

type offsetAxis struct{ frac, off float64 }

func (axis offsetAxis) at(size float64) float64 { return axis.frac*size + axis.off }

type offsetPos struct{ x, y offsetAxis }

func offsetAxisFrac(frac float64) offsetAxis { return offsetAxis{frac, 0} }

func offsetAxisOff(off float64) offsetAxis { return offsetAxis{0, off} }

type offsetRotate struct {
	auto, reverse bool
	angle         float64
}

const (
	offsetShapeNone = iota
	offsetShapePath
	offsetShapeRay
	offsetShapePolygon
	offsetShapeInset
	offsetShapeCircle
	offsetShapeEllipse
)

type offsetSpec struct {
	hasPath   bool
	shape     int
	raw       string
	dist      offsetLen
	distSet   bool
	rot       offsetRotate
	rotSet    bool
	anchor    offsetPos
	anchorSet bool
	pos       offsetPos
	posSet    bool
}

const (
	maxOffsetSegments   = 2048
	maxOffsetPathBytes  = 64 << 10
	offsetCurveSteps    = 24
	offsetEllipseSteps  = 64
	offsetMaxTokens     = 8
	offsetNormBox       = 100.0
	offsetHalf          = 0.5
	offsetPathArgPair   = 2
	offsetPathArgCubic  = 6
	offsetPathArgQuad   = 4
	offsetPathArgArc    = 7
	offsetRayEpsilon    = 1e-9
	offsetReflectFactor = 2
)

func splitOffsetTokens(text string) []string {
	var out []string

	depth := 0
	var quote byte

	start := -1

	flush := func(end int) {
		if start >= 0 && end > start {
			out = append(out, text[start:end])
		}

		start = -1
	}

	for idx := range len(text) {
		char := text[idx]

		if quote != 0 {
			if char == quote {
				quote = 0
			}

			continue
		}

		switch {
		case char == '\'' || char == '"':
			quote = char

			if start < 0 {
				start = idx
			}
		case char == '(':
			depth++

			if start < 0 {
				start = idx
			}
		case char == ')':
			if depth > 0 {
				depth--
			}

			if start < 0 {
				start = idx
			}
		case (char == ' ' || char == '\t' || char == '\n') && depth == 0:
			flush(idx)
		default:
			if start < 0 {
				start = idx
			}
		}
	}

	flush(len(text))

	return out
}

func parseOffsetLen(tok string, fontSize float64) (offsetLen, bool) {
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return offsetLen{}, false
	}

	pt, pct, isPct, ok := parseTransformLength(tok, fontSize)
	if !ok {
		return offsetLen{}, false
	}

	if isPct {
		return offsetLen{pct: pct, isPct: true}, true
	}

	return offsetLen{pt: pt}, true
}

func parseOffsetAngleDeg(tok string) (float64, bool) {
	low := strings.ToLower(strings.TrimSpace(tok))
	if low == "0" {
		return 0, true
	}

	if !strings.HasSuffix(low, "deg") && !strings.HasSuffix(low, "rad") &&
		!strings.HasSuffix(low, "grad") && !strings.HasSuffix(low, "turn") {
		return 0, false
	}

	return parseAngleDeg(low)
}

func offsetLenAxis(lenVal offsetLen) offsetAxis {
	if lenVal.isPct {
		return offsetAxisFrac(lenVal.pct / oneHundred)
	}

	return offsetAxisOff(lenVal.pt)
}

func offsetKeywordFrac(tok string) (float64, bool) {
	switch tok {
	case floatLeft, cssVerticalAlignTop:
		return 0, true
	case fxCenter:
		return offsetHalf, true
	case floatRight, cssVerticalAlignBottom:
		return 1, true
	default:
		return 0, false
	}
}

func offsetTokAxis(tok string, fontSize float64) (offsetAxis, bool) {
	if frac, ok := offsetKeywordFrac(tok); ok {
		return offsetAxisFrac(frac), true
	}

	lenVal, ok := parseOffsetLen(tok, fontSize)

	return offsetLenAxis(lenVal), ok
}

func parseOffsetPositionTokens(toksIn []string, fontSize float64) (offsetPos, bool) {
	toks := make([]string, len(toksIn))
	for idx, tok := range toksIn {
		toks[idx] = strings.ToLower(strings.TrimSpace(tok))
	}

	center := offsetAxisFrac(offsetHalf)

	switch len(toks) {
	case 1:
		tok := toks[0]
		if tok == cssVerticalAlignTop || tok == cssVerticalAlignBottom {
			frac, _ := offsetKeywordFrac(tok)

			return offsetPos{center, offsetAxisFrac(frac)}, true
		}

		axis, ok := offsetTokAxis(tok, fontSize)

		return offsetPos{axis, center}, ok
	case maxTwoValueArgs:
		first, second := toks[0], toks[1]

		isVert := func(tok string) bool { return tok == cssVerticalAlignTop || tok == cssVerticalAlignBottom }
		isHoriz := func(tok string) bool { return tok == floatLeft || tok == floatRight }

		if isVert(first) || isHoriz(second) {
			first, second = second, first
		}

		if isVert(first) || isHoriz(second) {
			return offsetPos{}, false
		}

		xAxis, okX := offsetTokAxis(first, fontSize)
		yAxis, okY := offsetTokAxis(second, fontSize)

		return offsetPos{xAxis, yAxis}, okX && okY
	case maxThreeValueArgs, 4:
		return parseOffsetPositionEdges(toks, fontSize)
	default:
		return offsetPos{}, false
	}
}

func parseOffsetPositionEdges(toks []string, fontSize float64) (offsetPos, bool) {
	pos := offsetPos{offsetAxisFrac(offsetHalf), offsetAxisFrac(offsetHalf)}
	seenX, seenY := false, false

	for idx := 0; idx < len(toks); idx++ {
		kw := toks[idx]
		frac, isKw := offsetKeywordFrac(kw)
		if !isKw {
			return offsetPos{}, false
		}

		axis := offsetAxisFrac(frac)
		hasOffset := false

		if idx+1 < len(toks) {
			if _, nextIsKw := offsetKeywordFrac(toks[idx+1]); !nextIsKw {
				lenVal, ok := parseOffsetLen(toks[idx+1], fontSize)
				if !ok {
					return offsetPos{}, false
				}

				sign := 1.0
				if kw == floatRight || kw == cssVerticalAlignBottom {
					sign = -1
				}

				if lenVal.isPct {
					axis.frac += sign * lenVal.pct / oneHundred
				} else {
					axis.off = sign * lenVal.pt
				}

				hasOffset = true
				idx++
			}
		}

		switch {
		case kw == floatLeft || kw == floatRight:
			if seenX {
				return offsetPos{}, false
			}

			pos.x, seenX = axis, true
		case kw == cssVerticalAlignTop || kw == cssVerticalAlignBottom:
			if seenY {
				return offsetPos{}, false
			}

			pos.y, seenY = axis, true
		default: // center
			if hasOffset || (seenX && seenY) {
				return offsetPos{}, false
			}

			if !seenX {
				pos.x, seenX = axis, true
			} else {
				pos.y, seenY = axis, true
			}
		}
	}

	return pos, true
}

func parseOffsetRotateTokens(toks []string) (offsetRotate, bool) {
	var rot offsetRotate

	haveKind, haveAngle := false, false

	for _, tok := range toks {
		low := strings.ToLower(strings.TrimSpace(tok))

		switch {
		case (low == "auto" || low == "reverse") && !haveKind:
			rot.auto, rot.reverse, haveKind = true, low == "reverse", true
		default:
			deg, ok := parseOffsetAngleDeg(low)
			if !ok || haveAngle {
				return offsetRotate{}, false
			}

			rot.angle, haveAngle = deg, true
		}
	}

	return rot, haveKind || haveAngle
}

func parseOffsetDistanceValue(value string, fontSize float64) (offsetLen, bool) {
	toks := splitOffsetTokens(strings.TrimSpace(value))
	if len(toks) != 1 {
		return offsetLen{}, false
	}

	return parseOffsetLen(toks[0], fontSize)
}

func parseOffsetRotateValue(value string) (offsetRotate, bool) {
	toks := splitOffsetTokens(strings.TrimSpace(value))
	if len(toks) == 0 || len(toks) > 3 {
		return offsetRotate{}, false
	}

	return parseOffsetRotateTokens(toks)
}

func parseOffsetAnchorValue(value string, fontSize float64) (offsetPos, bool, bool) {
	toks := splitOffsetTokens(strings.TrimSpace(value))
	if len(toks) == 1 && strings.EqualFold(toks[0], "auto") {
		return offsetPos{}, false, true
	}

	if len(toks) == 0 || len(toks) > 4 {
		return offsetPos{}, false, false
	}

	pos, ok := parseOffsetPositionTokens(toks, fontSize)

	return pos, ok, ok
}

func parseOffsetPositionValue(value string, fontSize float64) (offsetPos, bool, bool) {
	toks := splitOffsetTokens(strings.TrimSpace(value))
	if len(toks) == 1 {
		switch strings.ToLower(toks[0]) {
		case "normal", "auto":
			return offsetPos{}, false, true
		}
	}

	if len(toks) == 0 || len(toks) > 4 {
		return offsetPos{}, false, false
	}

	pos, ok := parseOffsetPositionTokens(toks, fontSize)

	return pos, ok, ok
}

func offsetCoordBox(tok string) bool {
	switch strings.ToLower(tok) {
	case "content-box", "padding-box", "border-box", "margin-box", "fill-box", "stroke-box", "view-box":
		return true
	default:
		return false
	}
}

func offsetFuncArgs(tok, name string) (string, bool) {
	if len(tok) < len(name)+2 || !strings.EqualFold(tok[:len(name)+1], name+"(") || tok[len(tok)-1] != ')' {
		return "", false
	}

	return strings.TrimSpace(tok[len(name)+1 : len(tok)-1]), true
}

func parseOffsetPathValue(value string, fontSize float64) (offsetSpec, bool) {
	toks := splitOffsetTokens(strings.TrimSpace(value))
	if len(toks) == 0 || len(toks) > maxTwoValueArgs {
		return offsetSpec{}, false
	}

	spec, ok := parseOffsetPathTokens(toks, fontSize)

	return spec, ok
}

func parseOffsetPathTokens(toks []string, fontSize float64) (offsetSpec, bool) {
	if len(toks) == 1 && strings.EqualFold(toks[0], cssDisplayNone) {
		return offsetSpec{shape: offsetShapeNone}, true
	}

	var spec offsetSpec

	haveShape, haveBox := false, false

	for _, tok := range toks {
		switch {
		case offsetCoordBox(tok) && !haveBox:
			haveBox = true
		case !haveShape:
			shape, raw, ok := parseOffsetShapeToken(tok)
			if !ok {
				return offsetSpec{}, false
			}

			spec.shape, spec.raw, spec.hasPath, haveShape = shape, raw, true, true
		default:
			return offsetSpec{}, false
		}
	}

	if !haveShape && !haveBox {
		return offsetSpec{}, false
	}

	if haveShape {
		if _, _, _, _, _, ok := buildOffsetSegs(spec, offsetNormBox, offsetNormBox, fontSize, 0, 0); !ok {
			return offsetSpec{}, false
		}
	}

	return spec, true
}

func parseOffsetShapeToken(tok string) (int, string, bool) {
	for _, candidate := range []struct {
		name  string
		shape int
	}{
		{"path", offsetShapePath},
		{"ray", offsetShapeRay},
		{"polygon", offsetShapePolygon},
		{"inset", offsetShapeInset},
		{"circle", offsetShapeCircle},
		{"ellipse", offsetShapeEllipse},
	} {
		if raw, ok := offsetFuncArgs(tok, candidate.name); ok {
			if len(raw) > maxOffsetPathBytes {
				return offsetShapeNone, "", false
			}

			return candidate.shape, raw, true
		}
	}

	return offsetShapeNone, "", false
}

func parseOffsetShorthand(value string, fontSize float64) (offsetSpec, bool) {
	var spec offsetSpec

	head, anchorText, hasAnchor := strings.Cut(value, "/")
	if hasAnchor {
		anchor, set, ok := parseOffsetAnchorValue(anchorText, fontSize)
		if !ok {
			return spec, false
		}

		spec.anchor, spec.anchorSet = anchor, set
	}

	toks := splitOffsetTokens(strings.TrimSpace(head))
	if len(toks) == 0 || len(toks) > offsetMaxTokens {
		return spec, false
	}

	pathAt := -1

	for idx, tok := range toks {
		low := strings.ToLower(tok)
		if low == cssDisplayNone || offsetCoordBox(low) || strings.Contains(tok, "(") {
			pathAt = idx

			break
		}
	}

	posToks := toks
	if pathAt >= 0 {
		posToks = toks[:pathAt]
	}

	if len(posToks) > 0 {
		pos, set, ok := parseOffsetPositionValue(strings.Join(posToks, " "), fontSize)
		if !ok {
			return spec, false
		}

		spec.pos, spec.posSet = pos, set
	}

	if pathAt < 0 {
		return spec, len(posToks) > 0
	}

	count := 1
	if pathAt+1 < len(toks) && offsetCoordBox(toks[pathAt+1]) && !offsetCoordBox(toks[pathAt]) {
		count = maxTwoValueArgs
	}

	pathSpec, ok := parseOffsetPathTokens(toks[pathAt:pathAt+count], fontSize)
	if !ok {
		return spec, false
	}

	spec.hasPath, spec.shape, spec.raw = pathSpec.hasPath, pathSpec.shape, pathSpec.raw

	var rotToks []string

	for _, tok := range toks[pathAt+count:] {
		if lenVal, isLen := parseOffsetLen(tok, fontSize); isLen && !spec.distSet {
			spec.dist, spec.distSet = lenVal, true

			continue
		}

		rotToks = append(rotToks, tok)
	}

	if len(rotToks) > 0 {
		rot, rotOK := parseOffsetRotateTokens(rotToks)
		if !rotOK {
			return spec, false
		}

		spec.rot, spec.rotSet = rot, true
	}

	return spec, true
}

type offsetSeg struct{ x0, y0, x1, y1, length float64 }

type offsetPathBuilder struct {
	segs   []offsetSeg
	total  float64
	closed bool
	cx, cy float64
	sx, sy float64
	startX float64
	startY float64
	began  bool
	ok     bool
}

func newOffsetPathBuilder() *offsetPathBuilder {
	return &offsetPathBuilder{segs: make([]offsetSeg, 0, 64), ok: true}
}

func (b *offsetPathBuilder) moveTo(x, y float64) {
	b.cx, b.cy, b.sx, b.sy = x, y, x, y

	if !b.began {
		b.startX, b.startY = x, y
		b.began = true
	}
}

func (b *offsetPathBuilder) lineTo(x, y float64) {
	if !b.ok {
		return
	}

	if len(b.segs) >= maxOffsetSegments {
		b.ok = false

		return
	}

	length := math.Hypot(x-b.cx, y-b.cy)
	b.segs = append(b.segs, offsetSeg{b.cx, b.cy, x, y, length})
	b.total += length
	b.cx, b.cy = x, y
}

func (b *offsetPathBuilder) cubic(c1x, c1y, c2x, c2y, endX, endY float64) {
	startX, startY := b.cx, b.cy

	for step := 1; step <= offsetCurveSteps; step++ {
		t := float64(step) / offsetCurveSteps
		u := 1 - t
		b.lineTo(
			u*u*u*startX+3*u*u*t*c1x+3*u*t*t*c2x+t*t*t*endX,
			u*u*u*startY+3*u*u*t*c1y+3*u*t*t*c2y+t*t*t*endY)
	}
}

func (b *offsetPathBuilder) quad(ctrlX, ctrlY, endX, endY float64) {
	startX, startY := b.cx, b.cy

	for step := 1; step <= offsetCurveSteps; step++ {
		t := float64(step) / offsetCurveSteps
		u := 1 - t
		b.lineTo(u*u*startX+2*u*t*ctrlX+t*t*endX, u*u*startY+2*u*t*ctrlY+t*t*endY)
	}
}

func (b *offsetPathBuilder) close() {
	if b.cx != b.sx || b.cy != b.sy {
		b.lineTo(b.sx, b.sy)
	}

	b.closed = true
}

type offsetPathScanner struct {
	text string
	pos  int
}

func (scan *offsetPathScanner) skip() {
	for scan.pos < len(scan.text) {
		char := scan.text[scan.pos]
		if char != ' ' && char != ',' && char != '\t' && char != '\n' && char != '\r' {
			break
		}

		scan.pos++
	}
}

func (scan *offsetPathScanner) digits() bool {
	seen := false

	for scan.pos < len(scan.text) && scan.text[scan.pos] >= '0' && scan.text[scan.pos] <= '9' {
		scan.pos++
		seen = true
	}

	return seen
}

func (scan *offsetPathScanner) number() (float64, bool) {
	scan.skip()

	start := scan.pos

	if scan.pos < len(scan.text) && (scan.text[scan.pos] == '+' || scan.text[scan.pos] == '-') {
		scan.pos++
	}

	digits := scan.digits()

	if scan.pos < len(scan.text) && scan.text[scan.pos] == '.' {
		scan.pos++

		if scan.digits() {
			digits = true
		}
	}

	if !digits {
		scan.pos = start

		return 0, false
	}

	if scan.pos < len(scan.text) && (scan.text[scan.pos] == 'e' || scan.text[scan.pos] == 'E') {
		save := scan.pos
		scan.pos++

		if scan.pos < len(scan.text) && (scan.text[scan.pos] == '+' || scan.text[scan.pos] == '-') {
			scan.pos++
		}

		if !scan.digits() {
			scan.pos = save
		}
	}

	value, err := strconv.ParseFloat(scan.text[start:scan.pos], 64)

	return value, err == nil
}

func offsetPathArgCount(cmd byte) (int, bool) {
	switch cmd {
	case 'M', 'L', 'T':
		return offsetPathArgPair, true
	case 'H', 'V':
		return 1, true
	case 'C':
		return offsetPathArgCubic, true
	case 'S', 'Q':
		return offsetPathArgQuad, true
	case 'A':
		return offsetPathArgArc, true
	case 'Z':
		return 0, true
	default:
		return 0, false
	}
}

func buildSVGPathSegs(data string, scale float64) (*offsetPathBuilder, bool) {
	builder := newOffsetPathBuilder()
	scan := &offsetPathScanner{text: data} //nolint:exhaustruct // pos starts at 0
	var cmd byte

	ctrlX, ctrlY := 0.0, 0.0
	var lastKind byte

	seenMove := false

	for {
		scan.skip()
		if scan.pos >= len(scan.text) {
			break
		}

		char := scan.text[scan.pos]
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') {
			cmd = char
			scan.pos++
		} else if cmd == 0 || cmd == 'Z' || cmd == 'z' {
			// Numbers cannot repeat a close command.
			return nil, false
		}

		upper := cmd
		if upper >= 'a' && upper <= 'z' {
			upper -= 'a' - 'A'
		}

		count, known := offsetPathArgCount(upper)
		if !known || (!seenMove && upper != 'M') {
			return nil, false
		}

		args := make([]float64, count)

		for idx := range count {
			value, ok := scan.number()
			if !ok {
				return nil, false
			}

			args[idx] = value * scale
		}

		rel := cmd >= 'a' && cmd <= 'z'
		offX, offY := 0.0, 0.0

		if rel {
			offX, offY = builder.cx, builder.cy
		}

		switch upper {
		case 'M':
			builder.moveTo(offX+args[0], offY+args[1])
			seenMove = true

			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L':
			builder.lineTo(offX+args[0], offY+args[1])
		case 'H':
			builder.lineTo(offX+args[0], builder.cy)
		case 'V':
			builder.lineTo(builder.cx, offY+args[0])
		case 'C':
			builder.cubic(offX+args[0], offY+args[1], offX+args[2], offY+args[3], offX+args[4], offY+args[5])
			ctrlX, ctrlY, lastKind = offX+args[2], offY+args[3], 'C'
		case 'S':
			c1x, c1y := builder.cx, builder.cy
			if lastKind == 'C' {
				c1x, c1y = offsetReflectFactor*builder.cx-ctrlX, offsetReflectFactor*builder.cy-ctrlY
			}

			builder.cubic(c1x, c1y, offX+args[0], offY+args[1], offX+args[2], offY+args[3])
			ctrlX, ctrlY, lastKind = offX+args[0], offY+args[1], 'C'
		case 'Q':
			builder.quad(offX+args[0], offY+args[1], offX+args[2], offY+args[3])
			ctrlX, ctrlY, lastKind = offX+args[0], offY+args[1], 'Q'
		case 'T':
			cx2, cy2 := builder.cx, builder.cy
			if lastKind == 'Q' {
				cx2, cy2 = offsetReflectFactor*builder.cx-ctrlX, offsetReflectFactor*builder.cy-ctrlY
			}

			builder.quad(cx2, cy2, offX+args[0], offY+args[1])
			ctrlX, ctrlY, lastKind = cx2, cy2, 'Q'
		case 'A':
			// Arc endpoints only: a straight chord to the arc end point.
			builder.lineTo(offX+args[5], offY+args[6])
		case 'Z':
			builder.close()
		}

		if upper != 'C' && upper != 'S' && upper != 'Q' && upper != 'T' {
			lastKind = upper
		}
	}

	if !seenMove || !builder.ok {
		return nil, false
	}

	return builder, true
}

func offsetSegsFromPoints(pts [][2]float64, closed bool) ([]offsetSeg, float64, float64, float64, bool) {
	if len(pts) == 0 {
		return nil, 0, 0, 0, false
	}

	builder := newOffsetPathBuilder()
	builder.moveTo(pts[0][0], pts[0][1])

	for _, pt := range pts[1:] {
		builder.lineTo(pt[0], pt[1])
	}

	if closed {
		builder.close()
	}

	return builder.segs, builder.total, builder.startX, builder.startY, builder.ok
}

func offsetRaySpan(fromX, fromY, angleDeg, width, height float64) float64 {
	rad := angleDeg * math.Pi / degreesInHalfCircle
	dirX, dirY := math.Sin(rad), -math.Cos(rad)
	span := math.Inf(1)

	if dirX > offsetRayEpsilon {
		span = math.Min(span, (width-fromX)/dirX)
	} else if dirX < -offsetRayEpsilon {
		span = math.Min(span, -fromX/dirX)
	}

	if dirY > offsetRayEpsilon {
		span = math.Min(span, (height-fromY)/dirY)
	} else if dirY < -offsetRayEpsilon {
		span = math.Min(span, -fromY/dirY)
	}

	if math.IsInf(span, 1) || span < 0 {
		return math.Max(width, height)
	}

	return span
}

func buildOffsetSegs(spec offsetSpec, refW, refH, fontSize, startX, startY float64) ([]offsetSeg, float64, bool, float64, float64, bool) {
	switch spec.shape {
	case offsetShapePath:
		body := spec.raw

		if head, rest, ok := strings.Cut(body, ","); ok {
			switch strings.ToLower(strings.TrimSpace(head)) {
			case "nonzero", "evenodd":
				body = rest
			}
		}

		body = strings.TrimSpace(body)
		if len(body) < 3 || (body[0] != '\'' && body[0] != '"') || body[len(body)-1] != body[0] {
			return nil, 0, false, 0, 0, false
		}

		builder, ok := buildSVGPathSegs(body[1:len(body)-1], pxToPt(1))
		if !ok {
			return nil, 0, false, 0, 0, false
		}

		return builder.segs, builder.total, builder.closed, builder.startX, builder.startY, true
	case offsetShapeRay:
		toks := splitOffsetTokens(spec.raw)
		if len(toks) == 0 {
			return nil, 0, false, 0, 0, false
		}

		angle, ok := parseOffsetAngleDeg(toks[0])
		if !ok {
			return nil, 0, false, 0, 0, false
		}

		originX, originY := startX, startY

		for idx, tok := range toks[1:] {
			switch strings.ToLower(tok) {
			case "closest-side", "closest-corner", "farthest-side", "farthest-corner", "sides", "contain":
			case "at":
				pos, posOK := parseOffsetPositionTokens(toks[idx+2:], fontSize)
				if !posOK {
					return nil, 0, false, 0, 0, false
				}

				originX, originY = pos.x.at(refW), pos.y.at(refH)
			default:
				return nil, 0, false, 0, 0, false
			}
		}

		span := offsetRaySpan(originX, originY, angle, refW, refH)
		rad := angle * math.Pi / degreesInHalfCircle
		endX, endY := originX+math.Sin(rad)*span, originY-math.Cos(rad)*span
		length := math.Hypot(endX-originX, endY-originY)

		return []offsetSeg{{originX, originY, endX, endY, length}}, length, false, originX, originY, true
	case offsetShapePolygon:
		parts := strings.Split(spec.raw, ",")

		if len(parts) > 0 {
			switch strings.ToLower(strings.TrimSpace(parts[0])) {
			case "nonzero", "evenodd":
				parts = parts[1:]
			}
		}

		if len(parts) == 0 {
			return nil, 0, false, 0, 0, false
		}

		pts := make([][2]float64, 0, len(parts))

		for _, part := range parts {
			coords := strings.Fields(part)
			if len(coords) != maxTwoValueArgs {
				return nil, 0, false, 0, 0, false
			}

			xLen, okX := parseOffsetLen(coords[0], fontSize)
			yLen, okY := parseOffsetLen(coords[1], fontSize)
			if !okX || !okY {
				return nil, 0, false, 0, 0, false
			}

			pts = append(pts, [2]float64{xLen.at(refW), yLen.at(refH)})
		}

		segs, total, sx, sy, ok := offsetSegsFromPoints(pts, true)

		return segs, total, true, sx, sy, ok
	case offsetShapeInset:
		toks := splitOffsetTokens(spec.raw)

		for idx, tok := range toks {
			if strings.EqualFold(tok, "round") {
				toks = toks[:idx]

				break
			}
		}

		if len(toks) == 0 || len(toks) > 4 {
			return nil, 0, false, 0, 0, false
		}

		edge := func(side int, size float64) float64 {
			idx := 0

			switch side {
			case 1:
				idx = min(1, len(toks)-1)
			case 2:
				if len(toks) > 2 {
					idx = 2
				}
			case 3:
				if len(toks) > 3 {
					idx = 3
				} else {
					idx = min(1, len(toks)-1)
				}
			}

			lenVal, _ := parseOffsetLen(toks[idx], fontSize)

			return lenVal.at(size)
		}

		top, right, bottom, left := edge(0, refH), edge(1, refW), edge(2, refH), edge(3, refW)
		pts := [][2]float64{{left, top}, {refW - right, top}, {refW - right, refH - bottom}, {left, refH - bottom}}
		segs, total, sx, sy, ok := offsetSegsFromPoints(pts, true)

		return segs, total, true, sx, sy, ok
	case offsetShapeCircle, offsetShapeEllipse:
		return buildRoundOffsetSegs(spec, refW, refH, fontSize)
	default:
		return nil, 0, false, 0, 0, false
	}
}

func buildRoundOffsetSegs(spec offsetSpec, refW, refH, fontSize float64) ([]offsetSeg, float64, bool, float64, float64, bool) {
	toks := splitOffsetTokens(spec.raw)
	radiiToks := toks
	ctrX, ctrY := refW*offsetHalf, refH*offsetHalf

	for idx, tok := range toks {
		if strings.EqualFold(tok, "at") {
			radiiToks = toks[:idx]

			pos, ok := parseOffsetPositionTokens(toks[idx+1:], fontSize)
			if !ok {
				return nil, 0, false, 0, 0, false
			}

			ctrX, ctrY = pos.x.at(refW), pos.y.at(refH)

			break
		}
	}

	isEllipse := spec.shape == offsetShapeEllipse
	maxRadii := 1
	if isEllipse {
		maxRadii = maxTwoValueArgs
	}

	if len(radiiToks) > maxRadii {
		return nil, 0, false, 0, 0, false
	}

	var refs, closest, farthest [maxTwoValueArgs]float64

	if isEllipse {
		refs[0], refs[1] = refW, refH
		closest[0], closest[1] = math.Min(ctrX, refW-ctrX), math.Min(ctrY, refH-ctrY)
		farthest[0], farthest[1] = math.Max(ctrX, refW-ctrX), math.Max(ctrY, refH-ctrY)
	} else {
		refs[0] = math.Sqrt((refW*refW + refH*refH) * offsetHalf)
		closest[0] = math.Min(math.Min(ctrX, refW-ctrX), math.Min(ctrY, refH-ctrY))
		farthest[0] = math.Max(math.Max(ctrX, refW-ctrX), math.Max(ctrY, refH-ctrY))
		refs[1], closest[1], farthest[1] = refs[0], closest[0], farthest[0]
	}

	resolved := [maxTwoValueArgs]float64{closest[0], closest[1]}

	for idx, tok := range radiiToks {
		switch strings.ToLower(tok) {
		case "closest-side":
			resolved[idx] = closest[idx]
		case "farthest-side":
			resolved[idx] = farthest[idx]
		default:
			lenVal, ok := parseOffsetLen(tok, fontSize)
			if !ok || (!lenVal.isPct && lenVal.pt < 0) || (lenVal.isPct && lenVal.pct < 0) {
				return nil, 0, false, 0, 0, false
			}

			resolved[idx] = lenVal.at(refs[idx])
		}
	}

	if !isEllipse {
		resolved[1] = resolved[0]
	}

	pts := make([][2]float64, 0, offsetEllipseSteps+1)

	for idx := 0; idx <= offsetEllipseSteps; idx++ {
		angle := 2 * math.Pi * float64(idx) / offsetEllipseSteps
		pts = append(pts, [2]float64{ctrX + resolved[0]*math.Sin(angle), ctrY - resolved[1]*math.Cos(angle)})
	}

	segs, total, sx, sy, ok := offsetSegsFromPoints(pts, false)
	if !ok {
		return nil, 0, false, 0, 0, false
	}

	return segs, total, true, sx, sy, true
}

func sampleOffsetPath(segs []offsetSeg, total float64, closed bool, startX, startY, dist float64) (float64, float64, float64) {
	if len(segs) == 0 || total <= 0 {
		return startX, startY, 0
	}

	if closed {
		dist = math.Mod(dist, total)
		if dist < 0 {
			dist += total
		}
	} else {
		dist = math.Max(0, math.Min(dist, total))
	}

	for idx, seg := range segs {
		if dist <= seg.length || idx == len(segs)-1 {
			frac := 0.0
			if seg.length > 0 {
				frac = math.Min(dist/seg.length, 1)
			}

			heading := math.Atan2(seg.y1-seg.y0, seg.x1-seg.x0) * degreesInHalfCircle / math.Pi

			return seg.x0 + (seg.x1-seg.x0)*frac, seg.y0 + (seg.y1-seg.y0)*frac, heading
		}

		dist -= seg.length
	}

	return startX, startY, 0
}

// ResolveOffsetMatrix resolves the six offset properties (raw cascaded text;
// empty means unset) into the pre-bake local matrix that BakeOrigin turns
// into the paint transform: the anchor lands on the path point at
// offset-distance and turns by the offset-rotate heading. refX/refY/refW/
// refH is the reference box path coordinates live in; boxX/boxY/boxW/boxH is
// the element border box; originX/originY is its transform origin. Longhands
// override the shorthand fieldwise. ok=false means no active path (none,
// unset, or malformed) and the caller keeps its existing transform.
func ResolveOffsetMatrix(
	shorthand, pathValue, distanceValue, rotateValue, anchorValue, positionValue string,
	fontSize, refX, refY, refW, refH, boxX, boxY, boxW, boxH, originX, originY float64,
) (Matrix2D, bool) {
	var spec offsetSpec

	if strings.TrimSpace(shorthand) != "" {
		parsed, ok := parseOffsetShorthand(shorthand, fontSize)
		if !ok {
			return IdentityMatrix(), false
		}

		spec = parsed
	}

	if strings.TrimSpace(pathValue) != "" {
		parsed, ok := parseOffsetPathValue(pathValue, fontSize)
		if !ok {
			return IdentityMatrix(), false
		}

		spec.hasPath, spec.shape, spec.raw = parsed.hasPath, parsed.shape, parsed.raw
	}

	if strings.TrimSpace(distanceValue) != "" {
		lenVal, ok := parseOffsetDistanceValue(distanceValue, fontSize)
		if !ok {
			return IdentityMatrix(), false
		}

		spec.dist, spec.distSet = lenVal, true
	}

	if strings.TrimSpace(rotateValue) != "" {
		rot, ok := parseOffsetRotateValue(rotateValue)
		if !ok {
			return IdentityMatrix(), false
		}

		spec.rot, spec.rotSet = rot, true
	}

	if strings.TrimSpace(positionValue) != "" {
		pos, set, ok := parseOffsetPositionValue(positionValue, fontSize)
		if !ok {
			return IdentityMatrix(), false
		}

		spec.pos, spec.posSet = pos, set
	}

	if strings.TrimSpace(anchorValue) != "" {
		anchor, set, ok := parseOffsetAnchorValue(anchorValue, fontSize)
		if !ok {
			return IdentityMatrix(), false
		}

		spec.anchor, spec.anchorSet = anchor, set
	}

	if !spec.hasPath {
		return IdentityMatrix(), false
	}

	var startX, startY float64
	if spec.posSet {
		startX, startY = spec.pos.x.at(refW), spec.pos.y.at(refH)
	}

	segs, total, closed, segStartX, segStartY, ok := buildOffsetSegs(spec, refW, refH, fontSize, startX, startY)
	if !ok {
		return IdentityMatrix(), false
	}

	dist := 0.0
	if spec.distSet {
		dist = spec.dist.at(total)
	}

	pathX, pathY, heading := sampleOffsetPath(segs, total, closed, segStartX, segStartY, dist)

	angle := heading
	if spec.rotSet {
		angle = spec.rot.angle
		if spec.rot.auto {
			angle += heading
			if spec.rot.reverse {
				angle += degreesInHalfCircle
			}
		}
	}

	anchorX, anchorY := originX, originY
	if spec.anchorSet {
		anchorX, anchorY = boxX+spec.anchor.x.at(boxW), boxY+spec.anchor.y.at(boxH)
	}

	pointX, pointY := refX+pathX, refY+pathY

	// BakeOrigin(M, O) must equal T(P) R(angle) T(-A), so
	// M = T(P-O) R T(O-A).
	local := Translate(pointX-originX, pointY-originY).
		Mul(RotateDeg(angle)).
		Mul(Translate(originX-anchorX, originY-anchorY))

	return local, true
}

// motionLocalForBox resolves the offset properties against the box's
// reference box (see motionReferenceBox) and returns the pre-bake local
// matrix for boxTransformAccum to fold in.
func motionLocalForBox(
	sty *ResolvedStyle, boxNode, parent, positionedAncestor *box, originX, originY float64,
) (Matrix2D, bool) {
	refX, refY, refW, refH := motionReferenceBox(boxNode, parent, positionedAncestor)

	return ResolveOffsetMatrix(
		sty.Offset, sty.OffsetPath, sty.OffsetDistance, sty.OffsetRotate, sty.OffsetAnchor, sty.OffsetPosition,
		sty.FontSize, refX, refY, refW, refH, boxNode.x, boxNode.y, boxNode.w, boxNode.height, originX, originY)
}

// motionReferenceBox returns the containing block that path coordinates and
// offset-position resolve against: the padding box of the nearest positioned
// ancestor for absolute/fixed boxes, otherwise the parent content box. With
// no applicable ancestor the box's own border box stands in.
func motionReferenceBox(boxNode, parent, positionedAncestor *box) (float64, float64, float64, float64) {
	own := func() (float64, float64, float64, float64) {
		return boxNode.x, boxNode.y, boxNode.w, boxNode.height
	}

	if boxNode.style != nil &&
		(boxNode.style.Position == positionAbsolute || boxNode.style.Position == positionFixed) {
		if positionedAncestor != nil {
			return motionInsetBox(positionedAncestor, false)
		}

		return own()
	}

	if parent != nil {
		return motionInsetBox(parent, true)
	}

	return own()
}

// motionInsetBox returns the padding box (withPadding false) or content box
// (withPadding true) of one box, clamped to a non-negative size.
func motionInsetBox(anc *box, withPadding bool) (float64, float64, float64, float64) {
	sty := anc.style
	if sty == nil {
		return anc.x, anc.y, anc.w, anc.height
	}

	pad := 1.0
	if !withPadding {
		pad = 0
	}

	left := sty.BorderLeft.Width + pad*sty.PaddingLeft
	top := sty.BorderTop.Width + pad*sty.PaddingTop
	right := sty.BorderRight.Width + pad*sty.PaddingRight
	bottom := sty.BorderBottom.Width + pad*sty.PaddingBottom

	return anc.x + left, anc.y + top,
		max(anc.w-left-right, 0), max(anc.height-top-bottom, 0)
}
