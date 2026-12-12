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
	maxOffsetSegments    = 2048
	maxOffsetPathBytes   = 64 << 10
	offsetCurveSteps     = 24
	offsetEllipseSteps   = 64
	offsetMaxTokens      = 8
	offsetNormBox        = 100.0
	offsetHalf           = 0.5
	offsetPathArgPair    = 2
	offsetPathArgCubic   = 6
	offsetPathArgQuad    = 4
	offsetPathArgArc     = 7
	offsetRayEpsilon     = 1e-9
	offsetReflectFactor  = 2
	offsetFourValueArgs  = 4
	offsetPathBuilderCap = 64
)

func zeroOffsetLen() offsetLen {
	return offsetLen{pt: 0, pct: 0, isPct: false}
}

func zeroOffsetPos() offsetPos {
	return offsetPos{x: offsetAxis{frac: 0, off: 0}, y: offsetAxis{frac: 0, off: 0}}
}

func zeroOffsetRotate() offsetRotate {
	return offsetRotate{auto: false, reverse: false, angle: 0}
}

func zeroOffsetSpec() offsetSpec {
	return offsetSpec{
		hasPath: false, shape: 0, raw: "",
		dist: zeroOffsetLen(), distSet: false,
		rot: zeroOffsetRotate(), rotSet: false,
		anchor: zeroOffsetPos(), anchorSet: false,
		pos: zeroOffsetPos(), posSet: false,
	}
}

// offsetTokenScanner walks offset shorthand text once, splitting on
// top-level whitespace while keeping quoted and parenthesized runs whole.
type offsetTokenScanner struct {
	text  string
	out   []string
	depth int
	quote byte
	start int
}

func (scan *offsetTokenScanner) flush(end int) {
	if scan.start >= 0 && end > scan.start {
		scan.out = append(scan.out, scan.text[scan.start:end])
	}

	scan.start = -1
}

func (scan *offsetTokenScanner) markStart(idx int) {
	if scan.start < 0 {
		scan.start = idx
	}
}

func (scan *offsetTokenScanner) stepQuoted(char byte) {
	if char == scan.quote {
		scan.quote = 0
	}
}

func offsetTokenSeparator(char byte, depth int) bool {
	return (char == ' ' || char == '\t' || char == '\n') && depth == 0
}

func (scan *offsetTokenScanner) stepPlain(idx int, char byte) {
	switch {
	case char == '\'' || char == '"':
		scan.quote = char
		scan.markStart(idx)
	case char == '(':
		scan.depth++
		scan.markStart(idx)
	case char == ')':
		if scan.depth > 0 {
			scan.depth--
		}

		scan.markStart(idx)
	case offsetTokenSeparator(char, scan.depth):
		scan.flush(idx)
	default:
		scan.markStart(idx)
	}
}

func (scan *offsetTokenScanner) step(idx int) {
	char := scan.text[idx]

	if scan.quote != 0 {
		scan.stepQuoted(char)

		return
	}

	scan.stepPlain(idx, char)
}

func splitOffsetTokens(text string) []string {
	scan := &offsetTokenScanner{text: text, out: nil, depth: 0, quote: 0, start: -1}

	for idx := range len(text) {
		scan.step(idx)
	}

	scan.flush(len(text))

	return scan.out
}

func parseOffsetLen(tok string, fontSize float64) (offsetLen, bool) {
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return zeroOffsetLen(), false
	}

	lenPt, pct, isPct, ok := parseTransformLength(tok, fontSize)
	if !ok {
		return zeroOffsetLen(), false
	}

	if isPct {
		return offsetLen{pt: 0, pct: pct, isPct: true}, true
	}

	return offsetLen{pt: lenPt, pct: 0, isPct: false}, true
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

func offsetTokenIsVertical(tok string) bool {
	return tok == cssVerticalAlignTop || tok == cssVerticalAlignBottom
}

func offsetTokenIsHorizontal(tok string) bool {
	return tok == floatLeft || tok == floatRight
}

func parseOffsetPositionSingle(tok string, fontSize float64) (offsetPos, bool) {
	center := offsetAxisFrac(offsetHalf)

	if offsetTokenIsVertical(tok) {
		frac, _ := offsetKeywordFrac(tok)

		return offsetPos{x: center, y: offsetAxisFrac(frac)}, true
	}

	axis, ok := offsetTokAxis(tok, fontSize)

	return offsetPos{x: axis, y: center}, ok
}

func parseOffsetPositionPair(toks []string, fontSize float64) (offsetPos, bool) {
	first, second := toks[0], toks[1]

	if offsetTokenIsVertical(first) || offsetTokenIsHorizontal(second) {
		first, second = second, first
	}

	if offsetTokenIsVertical(first) || offsetTokenIsHorizontal(second) {
		return zeroOffsetPos(), false
	}

	xAxis, okX := offsetTokAxis(first, fontSize)
	yAxis, okY := offsetTokAxis(second, fontSize)

	return offsetPos{x: xAxis, y: yAxis}, okX && okY
}

func parseOffsetPositionTokens(toksIn []string, fontSize float64) (offsetPos, bool) {
	toks := make([]string, len(toksIn))
	for idx, tok := range toksIn {
		toks[idx] = strings.ToLower(strings.TrimSpace(tok))
	}

	switch len(toks) {
	case 1:
		return parseOffsetPositionSingle(toks[0], fontSize)
	case maxTwoValueArgs:
		return parseOffsetPositionPair(toks, fontSize)
	case maxThreeValueArgs, offsetFourValueArgs:
		return parseOffsetPositionEdges(toks, fontSize)
	default:
		return zeroOffsetPos(), false
	}
}

// offsetEdgeAxis resolves one edge keyword plus its optional following
// offset token. hasOffset reports a consumed offset token; ok is false
// when a consumed token does not parse as a length.
func offsetEdgeAxis(keyword string, toks []string, idx int, fontSize float64) (offsetAxis, bool, bool) {
	frac, _ := offsetKeywordFrac(keyword)
	axis := offsetAxisFrac(frac)

	if idx+1 >= len(toks) {
		return axis, false, true
	}

	if _, nextIsKeyword := offsetKeywordFrac(toks[idx+1]); nextIsKeyword {
		return axis, false, true
	}

	lenVal, ok := parseOffsetLen(toks[idx+1], fontSize)
	if !ok {
		return axis, false, false
	}

	sign := 1.0
	if keyword == floatRight || keyword == cssVerticalAlignBottom {
		sign = -1
	}

	if lenVal.isPct {
		axis.frac += sign * lenVal.pct / oneHundred
	} else {
		axis.off = sign * lenVal.pt
	}

	return axis, true, true
}

// setOffsetEdgeAxis stores one resolved edge axis on its side of pos.
// ok is false for a repeated side, a center carrying an offset, or a
// center arriving after both sides are set.
func setOffsetEdgeAxis(
	pos offsetPos, keyword string, axis offsetAxis, hasOffset, seenX, seenY bool,
) (offsetPos, bool, bool, bool) {
	switch {
	case keyword == floatLeft || keyword == floatRight:
		if seenX {
			return pos, false, seenX, seenY
		}

		pos.x, seenX = axis, true
	case keyword == cssVerticalAlignTop || keyword == cssVerticalAlignBottom:
		if seenY {
			return pos, false, seenX, seenY
		}

		pos.y, seenY = axis, true
	default: // center
		return setOffsetEdgeCenter(pos, axis, hasOffset, seenX, seenY)
	}

	return pos, true, seenX, seenY
}

// setOffsetEdgeCenter stores a center edge on the first unset side.
func setOffsetEdgeCenter(
	pos offsetPos, axis offsetAxis, hasOffset, seenX, seenY bool,
) (offsetPos, bool, bool, bool) {
	if hasOffset || (seenX && seenY) {
		return pos, false, seenX, seenY
	}

	if !seenX {
		pos.x, seenX = axis, true
	} else {
		pos.y, seenY = axis, true
	}

	return pos, true, seenX, seenY
}

func parseOffsetPositionEdges(toks []string, fontSize float64) (offsetPos, bool) {
	pos := offsetPos{x: offsetAxisFrac(offsetHalf), y: offsetAxisFrac(offsetHalf)}
	seenX, seenY := false, false

	for idx := 0; idx < len(toks); idx++ {
		keyword := toks[idx]

		if _, isKeyword := offsetKeywordFrac(keyword); !isKeyword {
			return zeroOffsetPos(), false
		}

		axis, hasOffset, ok := offsetEdgeAxis(keyword, toks, idx, fontSize)
		if !ok {
			return zeroOffsetPos(), false
		}

		if hasOffset {
			idx++
		}

		var applied bool

		pos, applied, seenX, seenY = setOffsetEdgeAxis(pos, keyword, axis, hasOffset, seenX, seenY)
		if !applied {
			return zeroOffsetPos(), false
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
				return zeroOffsetRotate(), false
			}

			rot.angle, haveAngle = deg, true
		}
	}

	return rot, haveKind || haveAngle
}

func parseOffsetDistanceValue(value string, fontSize float64) (offsetLen, bool) {
	toks := splitOffsetTokens(strings.TrimSpace(value))
	if len(toks) != 1 {
		return zeroOffsetLen(), false
	}

	return parseOffsetLen(toks[0], fontSize)
}

func parseOffsetRotateValue(value string) (offsetRotate, bool) {
	toks := splitOffsetTokens(strings.TrimSpace(value))
	if len(toks) == 0 || len(toks) > 3 {
		return zeroOffsetRotate(), false
	}

	return parseOffsetRotateTokens(toks)
}

func parseOffsetAnchorValue(value string, fontSize float64) (offsetPos, bool, bool) {
	toks := splitOffsetTokens(strings.TrimSpace(value))
	if len(toks) == 1 && strings.EqualFold(toks[0], "auto") {
		return zeroOffsetPos(), false, true
	}

	if len(toks) == 0 || len(toks) > 4 {
		return zeroOffsetPos(), false, false
	}

	pos, ok := parseOffsetPositionTokens(toks, fontSize)

	return pos, ok, ok
}

func parseOffsetPositionValue(value string, fontSize float64) (offsetPos, bool, bool) {
	toks := splitOffsetTokens(strings.TrimSpace(value))
	if len(toks) == 1 {
		switch strings.ToLower(toks[0]) {
		case "normal", "auto":
			return zeroOffsetPos(), false, true
		}
	}

	if len(toks) == 0 || len(toks) > 4 {
		return zeroOffsetPos(), false, false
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
		return zeroOffsetSpec(), false
	}

	spec, ok := parseOffsetPathTokens(toks, fontSize)

	return spec, ok
}

// applyOffsetPathToken folds one path-value token (a shape function or
// a coordinate box) into spec. ok is false for a second shape, a second
// box, or an unparseable shape token.
func applyOffsetPathToken(
	spec offsetSpec, tok string, haveShape, haveBox bool,
) (offsetSpec, bool, bool, bool) {
	switch {
	case offsetCoordBox(tok) && !haveBox:
		return spec, haveShape, true, true
	case !haveShape:
		shape, raw, ok := parseOffsetShapeToken(tok)
		if !ok {
			return spec, haveShape, haveBox, false
		}

		spec.shape, spec.raw, spec.hasPath, haveShape = shape, raw, true, true

		return spec, haveShape, haveBox, true
	default:
		return spec, haveShape, haveBox, false
	}
}

func parseOffsetPathTokens(toks []string, fontSize float64) (offsetSpec, bool) {
	if len(toks) == 1 && strings.EqualFold(toks[0], cssDisplayNone) {
		spec := zeroOffsetSpec()
		spec.shape = offsetShapeNone

		return spec, true
	}

	var spec offsetSpec

	haveShape, haveBox := false, false

	for _, tok := range toks {
		nextSpec, nextShape, nextBox, tokenOK := applyOffsetPathToken(spec, tok, haveShape, haveBox)
		if !tokenOK {
			return zeroOffsetSpec(), false
		}

		spec, haveShape, haveBox = nextSpec, nextShape, nextBox
	}

	if !haveShape && !haveBox {
		return zeroOffsetSpec(), false
	}

	if haveShape {
		if _, _, _, _, _, ok := buildOffsetSegs(spec, offsetNormBox, offsetNormBox, fontSize, 0, 0); !ok {
			return zeroOffsetSpec(), false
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

// parseOffsetShorthandAnchor splits the shorthand at its anchor slash
// and folds a valid anchor part into spec. ok is false for a bad anchor.
func parseOffsetShorthandAnchor(value string, fontSize float64) (offsetSpec, string, bool) {
	var spec offsetSpec

	head, anchorText, hasAnchor := strings.Cut(value, "/")
	if !hasAnchor {
		return spec, head, true
	}

	anchor, set, ok := parseOffsetAnchorValue(anchorText, fontSize)
	if !ok {
		return spec, head, false
	}

	spec.anchor, spec.anchorSet = anchor, set

	return spec, head, true
}

// offsetPathTokenIndex returns the index of the first path-shaped
// token (none, a coordinate box, or a function), or -1 when absent.
func offsetPathTokenIndex(toks []string) int {
	for idx, tok := range toks {
		low := strings.ToLower(tok)
		if low == cssDisplayNone || offsetCoordBox(low) || strings.Contains(tok, "(") {
			return idx
		}
	}

	return -1
}

// applyOffsetShorthandPosition folds leading position tokens into spec.
func applyOffsetShorthandPosition(spec *offsetSpec, posToks []string, fontSize float64) bool {
	if len(posToks) == 0 {
		return true
	}

	pos, set, ok := parseOffsetPositionValue(strings.Join(posToks, " "), fontSize)
	if !ok {
		return false
	}

	spec.pos, spec.posSet = pos, set

	return true
}

// offsetShorthandPathCount is how many tokens the path part spans: the
// path token alone, or it plus a following coordinate box when the
// path token is not itself a box.
func offsetShorthandPathCount(toks []string, pathAt int) int {
	if pathAt+1 < len(toks) && offsetCoordBox(toks[pathAt+1]) && !offsetCoordBox(toks[pathAt]) {
		return maxTwoValueArgs
	}

	return 1
}

// applyOffsetShorthandTail folds tokens after the path part into spec:
// the first length becomes the distance, the rest must parse as rotate.
func applyOffsetShorthandTail(spec *offsetSpec, tailToks []string, fontSize float64) bool {
	rotToks := make([]string, 0, len(tailToks))

	for _, tok := range tailToks {
		if lenVal, isLen := parseOffsetLen(tok, fontSize); isLen && !spec.distSet {
			spec.dist, spec.distSet = lenVal, true

			continue
		}

		rotToks = append(rotToks, tok)
	}

	if len(rotToks) == 0 {
		return true
	}

	rot, rotOK := parseOffsetRotateTokens(rotToks)
	if !rotOK {
		return false
	}

	spec.rot, spec.rotSet = rot, true

	return true
}

func parseOffsetShorthand(value string, fontSize float64) (offsetSpec, bool) {
	spec, head, ok := parseOffsetShorthandAnchor(value, fontSize)
	if !ok {
		return spec, false
	}

	toks := splitOffsetTokens(strings.TrimSpace(head))
	if len(toks) == 0 || len(toks) > offsetMaxTokens {
		return spec, false
	}

	pathAt := offsetPathTokenIndex(toks)

	posToks := toks
	if pathAt >= 0 {
		posToks = toks[:pathAt]
	}

	if !applyOffsetShorthandPosition(&spec, posToks, fontSize) {
		return spec, false
	}

	if pathAt < 0 {
		return spec, len(posToks) > 0
	}

	count := offsetShorthandPathCount(toks, pathAt)

	pathSpec, pathOK := parseOffsetPathTokens(toks[pathAt:pathAt+count], fontSize)
	if !pathOK {
		return spec, false
	}

	spec.hasPath, spec.shape, spec.raw = pathSpec.hasPath, pathSpec.shape, pathSpec.raw

	if !applyOffsetShorthandTail(&spec, toks[pathAt+count:], fontSize) {
		return spec, false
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
	return &offsetPathBuilder{
		segs: make([]offsetSeg, 0, offsetPathBuilderCap), total: 0, closed: false,
		cx: 0, cy: 0, sx: 0, sy: 0, startX: 0, startY: 0, began: false, ok: true,
	}
}

func (b *offsetPathBuilder) moveTo(pointX, pointY float64) {
	b.cx, b.cy, b.sx, b.sy = pointX, pointY, pointX, pointY

	if !b.began {
		b.startX, b.startY = pointX, pointY
		b.began = true
	}
}

func (b *offsetPathBuilder) lineTo(pointX, pointY float64) {
	if !b.ok {
		return
	}

	if len(b.segs) >= maxOffsetSegments {
		b.ok = false

		return
	}

	length := math.Hypot(pointX-b.cx, pointY-b.cy)
	b.segs = append(b.segs, offsetSeg{b.cx, b.cy, pointX, pointY, length})
	b.total += length
	b.cx, b.cy = pointX, pointY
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

// scanExponent consumes a trailing exponent when digits follow it.
// A bare 'e' rolls back to the saved position.
func (scan *offsetPathScanner) scanExponent() {
	if scan.pos >= len(scan.text) || (scan.text[scan.pos] != 'e' && scan.text[scan.pos] != 'E') {
		return
	}

	save := scan.pos
	scan.pos++

	if scan.pos < len(scan.text) && (scan.text[scan.pos] == '+' || scan.text[scan.pos] == '-') {
		scan.pos++
	}

	if !scan.digits() {
		scan.pos = save
	}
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

	scan.scanExponent()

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

// svgPathState carries the reflection bookkeeping of one SVG path
// flattening pass: the previous curve control point and command kind.
type svgPathState struct {
	builder  *offsetPathBuilder
	ctrlX    float64
	ctrlY    float64
	lastKind byte
	seenMove bool
}

// offsetCurveCommand reports whether an uppercase SVG path command
// draws a beziers curve (C, S, Q, T).
func offsetCurveCommand(upper byte) bool {
	return upper == 'C' || upper == 'S' || upper == 'Q' || upper == 'T'
}

// apply folds one parsed SVG path command into the builder. rel marks a
// lowercase command; cmd is rewritten after a moveto so following
// coordinate pairs read as lineto.
func (state *svgPathState) apply(upper byte, args []float64, rel bool, cmd *byte) {
	offX, offY := 0.0, 0.0

	if rel {
		offX, offY = state.builder.cx, state.builder.cy
	}

	if offsetCurveCommand(upper) {
		state.applyCurve(upper, args, offX, offY)
	} else {
		state.applySimple(upper, args, offX, offY, rel, cmd)
	}

	if upper != 'C' && upper != 'S' && upper != 'Q' && upper != 'T' {
		state.lastKind = upper
	}
}

// applySimple folds a moveto, lineto, hv, arc, or close command.
func (state *svgPathState) applySimple(upper byte, args []float64, offX, offY float64, rel bool, cmd *byte) {
	switch upper {
	case 'M':
		state.builder.moveTo(offX+args[0], offY+args[1])

		state.seenMove = true

		if rel {
			*cmd = 'l'
		} else {
			*cmd = 'L'
		}
	case 'L':
		state.builder.lineTo(offX+args[0], offY+args[1])
	case 'H':
		state.builder.lineTo(offX+args[0], state.builder.cy)
	case 'V':
		state.builder.lineTo(state.builder.cx, offY+args[0])
	case 'A':
		// Arc endpoints only: a straight chord to the arc end point.
		state.builder.lineTo(offX+args[5], offY+args[6])
	case 'Z':
		state.builder.close()
	}
}

// applyCurve folds a cubic or quadratic command, reflecting the
// previous control point for the smooth S and T forms.
func (state *svgPathState) applyCurve(upper byte, args []float64, offX, offY float64) {
	switch upper {
	case 'C':
		state.builder.cubic(
			offX+args[0], offY+args[1], offX+args[2], offY+args[3], offX+args[4], offY+args[5],
		)

		state.ctrlX, state.ctrlY, state.lastKind = offX+args[2], offY+args[3], 'C'
	case 'S':
		c1x, c1y := state.builder.cx, state.builder.cy
		if state.lastKind == 'C' {
			c1x, c1y = offsetReflectFactor*state.builder.cx-state.ctrlX,
				offsetReflectFactor*state.builder.cy-state.ctrlY
		}

		state.builder.cubic(c1x, c1y, offX+args[0], offY+args[1], offX+args[2], offY+args[3])
		state.ctrlX, state.ctrlY, state.lastKind = offX+args[0], offY+args[1], 'C'
	case 'Q':
		state.builder.quad(offX+args[0], offY+args[1], offX+args[2], offY+args[3])
		state.ctrlX, state.ctrlY, state.lastKind = offX+args[0], offY+args[1], 'Q'
	case 'T':
		cx2, cy2 := state.builder.cx, state.builder.cy
		if state.lastKind == 'Q' {
			cx2, cy2 = offsetReflectFactor*state.builder.cx-state.ctrlX,
				offsetReflectFactor*state.builder.cy-state.ctrlY
		}

		state.builder.quad(cx2, cy2, offX+args[0], offY+args[1])
		state.ctrlX, state.ctrlY, state.lastKind = cx2, cy2, 'Q'
	}
}

func svgPathIsLetter(char byte) bool {
	return (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z')
}

// svgPathCloseRepeat reports whether numbered arguments may not
// follow: no command yet, or a close command.
func svgPathCloseRepeat(cmd byte) bool {
	return cmd == 0 || cmd == 'Z' || cmd == 'z'
}

func svgPathUpper(cmd byte) byte {
	if cmd >= 'a' && cmd <= 'z' {
		return cmd - 'a' + 'A'
	}

	return cmd
}

// svgPathCommandCount returns the argument count for an uppercase
// command, valid only when the command is known and a moveto has been
// seen, or the command is the moveto itself.
func svgPathCommandCount(upper byte, seenMove bool) (int, bool) {
	count, known := offsetPathArgCount(upper)
	if !known || (!seenMove && upper != 'M') {
		return 0, false
	}

	return count, true
}

// readSVGPathArgs reads count scaled numbers from scan.
func readSVGPathArgs(scan *offsetPathScanner, count int, scale float64) ([]float64, bool) {
	args := make([]float64, count)

	for idx := range count {
		value, ok := scan.number()
		if !ok {
			return nil, false
		}

		args[idx] = value * scale
	}

	return args, true
}

func buildSVGPathSegs(data string, scale float64) (*offsetPathBuilder, bool) {
	builder := newOffsetPathBuilder()
	scan := &offsetPathScanner{text: data} //nolint:exhaustruct // pos starts at 0

	var cmd byte

	state := &svgPathState{builder: builder, ctrlX: 0, ctrlY: 0, lastKind: 0, seenMove: false}

	for {
		scan.skip()

		if scan.pos >= len(scan.text) {
			break
		}

		char := scan.text[scan.pos]
		if svgPathIsLetter(char) {
			cmd = char
			scan.pos++
		} else if svgPathCloseRepeat(cmd) {
			// Numbers cannot repeat a close command.
			return nil, false
		}

		upper := svgPathUpper(cmd)

		count, known := svgPathCommandCount(upper, state.seenMove)
		if !known {
			return nil, false
		}

		args, argsOK := readSVGPathArgs(scan, count, scale)
		if !argsOK {
			return nil, false
		}

		rel := cmd >= 'a' && cmd <= 'z'
		state.apply(upper, args, rel, &cmd)
	}

	if !state.seenMove || !builder.ok {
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

func buildOffsetSegs(
	spec offsetSpec, refW, refH, fontSize, startX, startY float64,
) ([]offsetSeg, float64, bool, float64, float64, bool) {
	switch spec.shape {
	case offsetShapePath:
		return buildOffsetPathShapeSegs(spec)
	case offsetShapeRay:
		return buildOffsetRaySegs(spec, refW, refH, fontSize, startX, startY)
	case offsetShapePolygon:
		return buildOffsetPolygonSegs(spec, refW, refH, fontSize)
	case offsetShapeInset:
		return buildOffsetInsetSegs(spec, refW, refH, fontSize)
	case offsetShapeCircle, offsetShapeEllipse:
		return buildRoundOffsetSegs(spec, refW, refH, fontSize)
	default:
		return nil, 0, false, 0, 0, false
	}
}

func buildOffsetPathShapeSegs(
	spec offsetSpec,
) ([]offsetSeg, float64, bool, float64, float64, bool) {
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
}

func buildOffsetRaySegs(
	spec offsetSpec, refW, refH, fontSize, startX, startY float64,
) ([]offsetSeg, float64, bool, float64, float64, bool) {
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
}

func buildOffsetPolygonSegs(
	spec offsetSpec, refW, refH, fontSize float64,
) ([]offsetSeg, float64, bool, float64, float64, bool) {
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
}

// offsetInsetEdgeIndex picks the token index for one inset side: side
// 0 uses the first token, side 1 the second (falling back to the
// first), side 2 the third when present, side 3 the fourth when
// present and otherwise the second-or-first fallback.
func offsetInsetEdgeIndex(side, count int) int {
	switch side {
	case 1:
		return min(1, count-1)
	case two:
		if count > two {
			return two
		}

		return 0
	case three:
		if count > three {
			return three
		}

		return min(1, count-1)
	default:
		return 0
	}
}

func offsetInsetEdge(toks []string, side int, size, fontSize float64) float64 {
	idx := offsetInsetEdgeIndex(side, len(toks))
	lenVal, _ := parseOffsetLen(toks[idx], fontSize)

	return lenVal.at(size)
}

func buildOffsetInsetSegs(
	spec offsetSpec, refW, refH, fontSize float64,
) ([]offsetSeg, float64, bool, float64, float64, bool) {
	toks := splitOffsetTokens(spec.raw)

	for idx, tok := range toks {
		if strings.EqualFold(tok, "round") {
			toks = toks[:idx]

			break
		}
	}

	if len(toks) == 0 || len(toks) > offsetFourValueArgs {
		return nil, 0, false, 0, 0, false
	}

	top := offsetInsetEdge(toks, 0, refH, fontSize)
	right := offsetInsetEdge(toks, 1, refW, fontSize)
	bottom := offsetInsetEdge(toks, two, refH, fontSize)
	left := offsetInsetEdge(toks, three, refW, fontSize)
	pts := [][2]float64{{left, top}, {refW - right, top}, {refW - right, refH - bottom}, {left, refH - bottom}}
	segs, total, sx, sy, ok := offsetSegsFromPoints(pts, true)

	return segs, total, true, sx, sy, ok
}

// offsetRoundCenter splits round-shape tokens at the "at" keyword and
// resolves the center position (the reference box center when absent).
func offsetRoundCenter(
	toks []string, refW, refH, fontSize float64,
) ([]string, float64, float64, bool) {
	radiiToks := toks
	ctrX, ctrY := refW*offsetHalf, refH*offsetHalf

	for idx, tok := range toks {
		if strings.EqualFold(tok, "at") {
			radiiToks = toks[:idx]

			pos, ok := parseOffsetPositionTokens(toks[idx+1:], fontSize)
			if !ok {
				return nil, 0, 0, false
			}

			ctrX, ctrY = pos.x.at(refW), pos.y.at(refH)

			break
		}
	}

	return radiiToks, ctrX, ctrY, true
}

// offsetRoundAxes returns the percentage bases and the closest and
// farthest radii for a circle or ellipse centered at (ctrX, ctrY).
func offsetRoundAxes(
	isEllipse bool, refW, refH, ctrX, ctrY float64,
) ([maxTwoValueArgs]float64, [maxTwoValueArgs]float64, [maxTwoValueArgs]float64) {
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

	return refs, closest, farthest
}

// offsetRoundRadii resolves radius tokens against the axes. ok is
// false for an unparseable or negative length token.
func offsetRoundRadii(
	radiiToks []string, refs, closest, farthest [maxTwoValueArgs]float64, fontSize float64,
) ([maxTwoValueArgs]float64, bool) {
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
				return resolved, false
			}

			resolved[idx] = lenVal.at(refs[idx])
		}
	}

	return resolved, true
}

func buildRoundOffsetSegs(
	spec offsetSpec, refW, refH, fontSize float64,
) ([]offsetSeg, float64, bool, float64, float64, bool) {
	toks := splitOffsetTokens(spec.raw)

	radiiToks, ctrX, ctrY, centerOK := offsetRoundCenter(toks, refW, refH, fontSize)
	if !centerOK {
		return nil, 0, false, 0, 0, false
	}

	isEllipse := spec.shape == offsetShapeEllipse
	maxRadii := 1

	if isEllipse {
		maxRadii = maxTwoValueArgs
	}

	if len(radiiToks) > maxRadii {
		return nil, 0, false, 0, 0, false
	}

	refs, closest, farthest := offsetRoundAxes(isEllipse, refW, refH, ctrX, ctrY)

	resolved, resolvedOK := offsetRoundRadii(radiiToks, refs, closest, farthest, fontSize)
	if !resolvedOK {
		return nil, 0, false, 0, 0, false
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

func sampleOffsetPath(
	segs []offsetSeg, total float64, closed bool, startX, startY, dist float64,
) (float64, float64, float64) {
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
// applyOffsetPathLonghands folds the offset-path and offset-distance
// longhands into spec. ok is false for a malformed non-empty value.
func applyOffsetPathLonghands(spec *offsetSpec, pathValue, distanceValue string, fontSize float64) bool {
	if strings.TrimSpace(pathValue) != "" {
		parsed, ok := parseOffsetPathValue(pathValue, fontSize)
		if !ok {
			return false
		}

		spec.hasPath, spec.shape, spec.raw = parsed.hasPath, parsed.shape, parsed.raw
	}

	if strings.TrimSpace(distanceValue) != "" {
		lenVal, ok := parseOffsetDistanceValue(distanceValue, fontSize)
		if !ok {
			return false
		}

		spec.dist, spec.distSet = lenVal, true
	}

	return true
}

// applyOffsetRotateLonghands folds the offset-rotate, offset-position
// and offset-anchor longhands into spec, in the original order.
func applyOffsetRotateLonghands(
	spec *offsetSpec, rotateValue, positionValue, anchorValue string, fontSize float64,
) bool {
	if strings.TrimSpace(rotateValue) != "" {
		rot, ok := parseOffsetRotateValue(rotateValue)
		if !ok {
			return false
		}

		spec.rot, spec.rotSet = rot, true
	}

	if strings.TrimSpace(positionValue) != "" {
		pos, set, ok := parseOffsetPositionValue(positionValue, fontSize)
		if !ok {
			return false
		}

		spec.pos, spec.posSet = pos, set
	}

	if strings.TrimSpace(anchorValue) != "" {
		anchor, set, ok := parseOffsetAnchorValue(anchorValue, fontSize)
		if !ok {
			return false
		}

		spec.anchor, spec.anchorSet = anchor, set
	}

	return true
}

// offsetMatrixAngle resolves the final heading: the path heading, or
// the rotate angle (plus heading, plus a half turn for reverse).
func offsetMatrixAngle(spec offsetSpec, heading float64) float64 {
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

	return angle
}

// offsetMatrixAnchor resolves the anchor point: the transform origin,
// or the border-box corner the anchor position lands on.
func offsetMatrixAnchor(
	spec offsetSpec, boxX, boxY, boxW, boxH, originX, originY float64,
) (float64, float64) {
	anchorX, anchorY := originX, originY
	if spec.anchorSet {
		anchorX, anchorY = boxX+spec.anchor.x.at(boxW), boxY+spec.anchor.y.at(boxH)
	}

	return anchorX, anchorY
}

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

	if !applyOffsetPathLonghands(&spec, pathValue, distanceValue, fontSize) {
		return IdentityMatrix(), false
	}

	if !applyOffsetRotateLonghands(&spec, rotateValue, positionValue, anchorValue, fontSize) {
		return IdentityMatrix(), false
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

	angle := offsetMatrixAngle(spec, heading)
	anchorX, anchorY := offsetMatrixAnchor(spec, boxX, boxY, boxW, boxH, originX, originY)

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
