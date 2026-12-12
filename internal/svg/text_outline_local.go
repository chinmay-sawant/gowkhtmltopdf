package svg

import (
	"bytes"
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Bounded local port of the upstream blinkless text outline pass
// (internal/svg/text_outline.go collectTextRuns/layoutTextRuns, plus
// text_outline_break.go fragment gradient remap and strip_text.go).
// Scope limits, each leaving the authored <text> element untouched:
// horizontal writing only; single-line and tspan-line runs (one x/y
// value per element, x/y/dx/dy offsets); families resolvable through
// pdf.FaceSet.ResolveFamily; no rotate, transform, textPath, tref,
// baseline-shift or letter-spacing on the text element. Gradients in
// userSpaceOnUse units or chained by href keep their authored paint
// reference on the outlined path. Everything else (solid paints,
// objectBoundingBox gradients) outlines through pdf.GlyphContours at
// the run font size, and gradient paints are cloned per fragment with
// the placement box from FillBreakPlacement / StrokeBreakPlacement.

const (
	toMaxTextTags = 100000
	toFlatSteps   = 8
	toEpsilon     = 1e-9
)

// toRun is one laid-out text run: a whitespace-collapsed chunk at a
// baseline position with its effective (inherited) paint/font spec.
type toRun struct {
	text     string
	x0       float64 // pen start, before text-anchor shift
	y        float64 // baseline
	width    float64 // total advance width in user units
	face     *pdf.Font
	size     float64
	scale    float64 // size / unitsPerEm
	spec     map[string]string
	fragIdx  int
	shift    float64
	groupKey string
}

// toCtx carries shared state for one EmulateSVGTextOutlines pass.
type toCtx struct {
	faces   *pdf.FaceSet
	grads   map[string]*ftGradient
	counter int
}

// EmulateSVGTextOutlines replaces resolvable <text> elements with glyph
// outline paths, one path per line fragment and paint group, with
// gradient paints remapped per fill-break / stroke-break. It returns
// data unchanged when no text element qualifies. Call it with the
// other raster emulations, beside the clip hook.
func EmulateSVGTextOutlines(data []byte) []byte {
	if !bytesContainsFold(data, []byte("<text")) {
		return data
	}

	faces, err := pdf.LoadDefaultFaces()
	if err != nil || faces == nil {
		return data
	}

	ctx := &toCtx{faces: faces, grads: ftCollectGradients(data)}

	var out bytes.Buffer

	flush, pos, tags := 0, 0, 0
	changed := false

	for pos < len(data) {
		tags++
		if tags > toMaxTextTags {
			break
		}

		rel := bytes.IndexByte(data[pos:], '<')
		if rel < 0 {
			break
		}

		start := pos + rel

		end, ok := emulateTagEnd101(data, start)
		if !ok {
			break
		}

		rawName, attrs, selfClose, isClose := emulateParseTag101(data, start, end)

		if isClose || selfClose || rawName == "" || !strings.EqualFold(rawName, "text") {
			pos = end + 1

			continue
		}

		closeEnd, foundClose := toFindTextClose(data, end+1)
		if !foundClose {
			break
		}

		replacement, rewritten := ctx.toRewriteText(attrs, data[end+1:closeEnd])
		if rewritten {
			if !changed {
				out.Grow(len(data) + len(data)/4 + 64)
			}

			out.Write(data[flush:start])
			out.WriteString(replacement)
			changed = true
			flush = closeEnd + 1
		}

		pos = closeEnd + 1
	}

	if !changed {
		return data
	}

	out.Write(data[flush:])

	return out.Bytes()
}

// toFindTextClose returns the index of the '>' of the matching </text>
// for a text element whose content starts at pos.
func toFindTextClose(data []byte, pos int) (int, bool) {
	depth := 1

	for pos < len(data) {
		rel := bytes.IndexByte(data[pos:], '<')
		if rel < 0 {
			return 0, false
		}

		start := pos + rel

		end, ok := emulateTagEnd101(data, start)
		if !ok {
			return 0, false
		}

		rawName, _, selfClose, isClose := emulateParseTag101(data, start, end)

		if strings.EqualFold(rawName, "text") {
			if isClose {
				depth--
				if depth == 0 {
					return start, true
				}
			} else if !selfClose {
				depth++
			}
		}

		pos = end + 1
	}

	return 0, false
}

// toRewriteText outlines one <text> element. rewritten is false (keep
// the authored element) when any scope limit or family resolution
// fails.
func (ctx *toCtx) toRewriteText(textAttrs []emulateAttr, content []byte) (string, bool) {
	textIndex := sbAttrIndex(textAttrs)

	if _, hasTransform := textIndex["transform"]; hasTransform {
		return "", false
	}

	if toBadSpec(textIndex) {
		return "", false
	}

	baseSpec := toSpecFrom(nil, textAttrs)

	state := &toTextState{
		ctx:   ctx,
		curX:  toAxisValue(textIndex, "x"),
		curY:  toAxisValue(textIndex, "y"),
		valid: true,
	}

	if state.badAxis(textIndex, "x") || state.badAxis(textIndex, "y") {
		return "", false
	}

	state.walk(content, baseSpec)

	if !state.valid || len(state.runs) == 0 {
		return "", false
	}

	return ctx.toEmitText(textAttrs, baseSpec, state.runs)
}

// toBadSpec reports spec values this subset cannot honor.
func toBadSpec(spec map[string]string) bool {
	if wm := strings.ToLower(strings.TrimSpace(spec["writing-mode"])); strings.Contains(wm, "vertical") {
		return true
	}

	if ls := strings.TrimSpace(spec["letter-spacing"]); ls != "" && ls != "0" && ls != "normal" {
		v, ok := sbLength(ls)
		if !ok || math.Abs(v) > toEpsilon {
			return true
		}
	}

	if bs := strings.ToLower(strings.TrimSpace(spec["baseline-shift"])); bs != "" && bs != "0" && bs != "baseline" {
		return true
	}

	return false
}

// toAxisValue reads the first number of an axis attribute, or 0.
func toAxisValue(index map[string]string, name string) float64 {
	nums := toNumList(index[name])
	if len(nums) == 0 {
		return 0
	}

	return nums[0]
}

// toNumList parses the numbers of a position list. A px suffix is
// dropped; other units fail to parse per field and drop out, which
// the callers treat as a bad value.
func toNumList(raw string) []float64 {
	if strings.TrimSpace(raw) == "" {
		return nil
	}

	return splitNums(strings.ReplaceAll(raw, "px", " "))
}

// toTextState walks one text element's content collecting runs.
type toTextState struct {
	ctx   *toCtx
	runs  []*toRun
	curX  float64
	curY  float64
	valid bool
}

// badAxis reports an axis attribute with several values or an
// unparseable value. state.valid is set false as a side effect.
func (s *toTextState) badAxis(index map[string]string, name string) bool {
	raw := strings.TrimSpace(index[name])
	if raw == "" {
		return false
	}

	nums := toNumList(raw)
	if len(nums) != 1 {
		s.valid = false

		return true
	}

	return false
}

// applyOffsets folds x/y/dx/dy of one tspan element into the pen.
func (s *toTextState) applyOffsets(index map[string]string) {
	if _, hasRotate := index["rotate"]; hasRotate {
		// rotate is read from the raw element attrs by the caller;
		// a merged rotate here also rejects the element.
		s.valid = false

		return
	}

	if _, hasTransform := index["transform"]; hasTransform {
		s.valid = false

		return
	}

	for _, name := range []string{"x", "y", "dx", "dy"} {
		if s.badAxis(index, name) {
			return
		}
	}

	if strings.TrimSpace(index["x"]) != "" {
		s.curX = toAxisValue(index, "x")
	}

	if strings.TrimSpace(index["y"]) != "" {
		s.curY = toAxisValue(index, "y")
	}

	if strings.TrimSpace(index["dx"]) != "" {
		s.curX += toAxisValue(index, "dx")
	}

	if strings.TrimSpace(index["dy"]) != "" {
		s.curY += toAxisValue(index, "dy")
	}
}

// walk consumes content bytes under spec, appending runs and recursing
// into tspan children. Any unsupported child element invalidates the
// whole text element.
func (s *toTextState) walk(content []byte, spec map[string]string) {
	pos := 0

	for pos < len(content) && s.valid {
		rel := bytes.IndexByte(content[pos:], '<')
		textEnd := len(content)
		if rel >= 0 {
			textEnd = pos + rel
		}

		if textEnd > pos {
			s.addText(content[pos:textEnd], spec)
		}

		if rel < 0 {
			break
		}

		start := pos + rel

		end, ok := emulateTagEnd101(content, start)
		if !ok {
			s.valid = false

			break
		}

		rawName, attrs, selfClose, isClose := emulateParseTag101(content, start, end)
		lower := strings.ToLower(rawName)

		if rawName == "" {
			pos = end + 1

			continue
		}

		if isClose {
			if lower != "tspan" {
				s.valid = false
			}

			pos = end + 1

			continue
		}

		if lower != "tspan" {
			s.valid = false

			break
		}

		elemIndex := sbAttrIndex(attrs)

		if _, hasRotate := elemIndex["rotate"]; hasRotate {
			s.valid = false

			break
		}

		childSpec := toSpecFrom(spec, attrs)

		if toBadSpec(childSpec) {
			s.valid = false

			break
		}

		s.applyOffsets(elemIndex)
		if !s.valid {
			break
		}

		if selfClose {
			pos = end + 1

			continue
		}

		innerEnd := toFindTspanClose(content, end+1)
		if innerEnd < 0 {
			s.valid = false

			break
		}

		s.walk(content[end+1:innerEnd], childSpec)
		pos = innerEnd + 1
		// innerEnd points at the '<' of </tspan>; step over its tag.
		if gt := bytes.IndexByte(content[pos:], '>'); gt >= 0 {
			pos += gt + 1
		} else {
			s.valid = false
		}
	}
}

// toFindTspanClose returns the '<' index of the matching </tspan>, or
// -1. Nested tspans count depth.
func toFindTspanClose(content []byte, pos int) int {
	depth := 1

	for pos < len(content) {
		rel := bytes.IndexByte(content[pos:], '<')
		if rel < 0 {
			return -1
		}

		start := pos + rel

		end, ok := emulateTagEnd101(content, start)
		if !ok {
			return -1
		}

		rawName, _, selfClose, isClose := emulateParseTag101(content, start, end)

		if strings.EqualFold(rawName, "tspan") {
			if isClose {
				depth--
				if depth == 0 {
					return start
				}
			} else if !selfClose {
				depth++
			}
		}

		pos = end + 1
	}

	return -1
}

// addText collapses one raw text chunk and appends its run. The pen
// advances by the run advance width.
func (s *toTextState) addText(raw []byte, spec map[string]string) {
	text := toCollapseWS(toUnescape(string(raw)))
	if text == "" {
		return
	}

	size, okSize := toFontSize(spec)
	if !okSize {
		s.valid = false

		return
	}

	face := s.ctx.toResolveFace(spec)
	if face == nil {
		s.valid = false

		return
	}

	upem := float64(face.UnitsPerEm())
	if upem <= 0 {
		s.valid = false

		return
	}

	scale := size / upem
	width := 0.0

	for _, r := range text {
		if r != ' ' && face.GlyphID(r) == 0 {
			s.valid = false

			return
		}

		width += face.Advance(r) * scale
	}

	run := &toRun{
		text:  text,
		x0:    s.curX,
		y:     s.curY,
		width: width,
		face:  face,
		size:  size,
		scale: scale,
		spec:  spec,
	}

	s.runs = append(s.runs, run)
	s.curX += width
}

// toFontSize reads font-size from a spec. A missing or unparseable
// (percent, em) value fails: the inline serializer bakes a size for
// inline text, and standalone text without one keeps canvas behavior.
func toFontSize(spec map[string]string) (float64, bool) {
	raw := strings.TrimSpace(spec["font-size"])
	if raw == "" {
		return 0, false
	}

	v, ok := sbLength(raw)
	if !ok || v <= 0 {
		return 0, false
	}

	return v, true
}

// toResolveFace picks the bundled face for one run spec, or nil when
// no named family resolves. An absent family list defaults to
// sans-serif, matching the UA default the serializer bakes.
func (ctx *toCtx) toResolveFace(spec map[string]string) *pdf.Font {
	families := toFamilyList(spec["font-family"])

	weight := toWeight(spec["font-weight"])
	italic := false

	switch strings.ToLower(strings.TrimSpace(spec["font-style"])) {
	case "italic", "oblique":
		italic = true
	}

	return ctx.faces.ResolveFamily(families, weight, italic)
}

func toFamilyList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{"sans-serif"}
	}

	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))

	for _, part := range parts {
		name := strings.Trim(strings.TrimSpace(part), `"'`)
		if name != "" {
			out = append(out, name)
		}
	}

	if len(out) == 0 {
		return []string{"sans-serif"}
	}

	return out
}

func toWeight(raw string) int {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "bold", "bolder":
		return 700
	case "light", "lighter":
		return 300
	case "normal", "":
		return 400
	}

	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 400
	}

	return int(v)
}

var toSpecProps = []string{ //nolint:gochecknoglobals // fixed property list read from style attributes
	"font-family", "font-size", "font-weight", "font-style",
	"fill", "stroke", "stroke-width", "fill-opacity", "stroke-opacity",
	"stroke-dasharray", "stroke-dashoffset", "stroke-linecap",
	"stroke-linejoin", "stroke-miterlimit",
	"fill-break", "stroke-break", "text-anchor", "opacity",
	"letter-spacing", "baseline-shift", "writing-mode",
}

// toSpecFrom merges parent spec with one element's attributes and
// style properties (style wins over presentation attributes).
func toSpecFrom(parent map[string]string, attrs []emulateAttr) map[string]string {
	out := make(map[string]string, len(parent)+len(attrs))

	for k, v := range parent {
		out[k] = v
	}

	index := sbAttrIndex(attrs)

	for k, v := range index {
		if k != "style" {
			out[k] = v
		}
	}

	if style, ok := index["style"]; ok {
		for _, prop := range toSpecProps {
			if v := emulateStyleProp101(style, prop); v != "" {
				out[prop] = v
			}
		}
	}

	return out
}

func toUnescape(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}

	var out strings.Builder

	out.Grow(len(s))

	for i := 0; i < len(s); {
		if s[i] != '&' {
			out.WriteByte(s[i])
			i++

			continue
		}

		semi := strings.IndexByte(s[i:], ';')
		if semi < 0 {
			out.WriteByte(s[i])
			i++

			continue
		}

		ent := s[i+1 : i+semi]

		switch ent {
		case "amp":
			out.WriteByte('&')
		case "lt":
			out.WriteByte('<')
		case "gt":
			out.WriteByte('>')
		case "quot":
			out.WriteByte('"')
		case "apos":
			out.WriteByte('\'')
		default:
			n, err := strconv.ParseInt(strings.TrimPrefix(ent, "#x"), 10, 32)
			if strings.HasPrefix(ent, "#x") {
				n, err = strconv.ParseInt(ent[2:], 16, 32)
			}

			if err != nil {
				out.WriteString(s[i : i+semi+1])
			} else {
				out.WriteRune(rune(n))
			}
		}

		i += semi + 1
	}

	return out.String()
}

func toCollapseWS(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// toPaintProps are the spec keys that decide one emitted path's paint
// signature and its set attributes.
var toPaintProps = []string{ //nolint:gochecknoglobals // fixed paint property list
	"fill", "stroke", "stroke-width", "fill-opacity", "stroke-opacity",
	"stroke-dasharray", "stroke-dashoffset", "stroke-linecap",
	"stroke-linejoin", "stroke-miterlimit", "opacity",
}

func toGroupKey(spec map[string]string) string {
	var b strings.Builder

	for _, prop := range toPaintProps {
		b.WriteString(spec[prop])
		b.WriteByte(0)
	}

	return b.String()
}

// toEmitText groups runs into line fragments and paint groups, writes
// one outlined path per group, and clones gradient paints per
// fragment. ok is false when no run has ink.
func (ctx *toCtx) toEmitText(textAttrs []emulateAttr, baseSpec map[string]string,
	runs []*toRun) (string, bool) {
	// Fragment = consecutive runs sharing a baseline.
	fragCount := 0

	for i, run := range runs {
		if i == 0 || math.Abs(run.y-runs[i-1].y) > toEpsilon {
			fragCount++
		}

		run.fragIdx = fragCount - 1
	}

	// text-anchor shift per fragment, from the fragment's anchor.
	for f := 0; f < fragCount; f++ {
		startX, endX := math.Inf(1), math.Inf(-1)
		anchor := "start"

		for _, run := range runs {
			if run.fragIdx != f {
				continue
			}

			startX = math.Min(startX, run.x0)
			endX = math.Max(endX, run.x0+run.width)

			if v := strings.ToLower(strings.TrimSpace(run.spec["text-anchor"])); v != "" {
				anchor = v
			}
		}

		shift := 0.0

		switch anchor {
		case "middle":
			shift = -(endX - startX) / 2
		case "end":
			shift = -(endX - startX)
		}

		for _, run := range runs {
			if run.fragIdx == f {
				run.shift = shift
			}
		}
	}

	for _, run := range runs {
		run.groupKey = toGroupKey(run.spec)
	}

	// Outline every run; collect fragment ink boxes.
	type fragData struct {
		box    TileRect
		hasInk bool
	}

	frags := make([]fragData, fragCount)
	runPaths := make([]string, len(runs))
	runBoxes := make([]TileRect, len(runs))
	runInk := make([]bool, len(runs))

	anyInk := false

	for i, run := range runs {
		d, box, ink := toOutlineRun(run)
		runPaths[i], runBoxes[i], runInk[i] = d, box, ink

		if ink {
			anyInk = true

			fd := &frags[run.fragIdx]
			if fd.hasInk {
				fd.box = UnionRect(fd.box, box)
			} else {
				fd.box, fd.hasInk = box, true
			}
		}
	}

	if !anyInk {
		return "", false
	}

	fragBoxes := make([]TileRect, fragCount)

	for i := range frags {
		fragBoxes[i] = frags[i].box
	}

	fillMode := baseSpec["fill-break"]
	strokeMode := baseSpec["stroke-break"]

	var out strings.Builder

	// Consecutive runs in one fragment with one paint signature form
	// one emitted path.
	i := 0

	for i < len(runs) {
		j := i + 1

		for j < len(runs) && runs[j].fragIdx == runs[i].fragIdx &&
			runs[j].groupKey == runs[i].groupKey {
			j++
		}

		// Union of ink boxes in [i, j).
		var piece TileRect

		hasInk := false

		for k := i; k < j; k++ {
			if runInk[k] {
				if hasInk {
					piece = UnionRect(piece, runBoxes[k])
				} else {
					piece, hasInk = runBoxes[k], true
				}
			}
		}

		if hasInk {
			var defs strings.Builder

			var d strings.Builder

			for k := i; k < j; k++ {
				d.WriteString(runPaths[k])
			}

			spec := runs[i].spec
			set := [][2]string{{"d", d.String()}}

			for _, prop := range toPaintProps {
				value, present := spec[prop]
				if !present || strings.TrimSpace(value) == "" {
					continue
				}

				if prop == "fill" || prop == "stroke" {
					mode := fillMode
					isStroke := prop == "stroke"

					if isStroke {
						mode = strokeMode
					}

					defText, ref := ctx.toPaintRef(value, mode, isStroke, fragBoxes, runs[i].fragIdx, piece)
					defs.WriteString(defText)
					value = ref
				}

				set = append(set, [2]string{prop, value})
			}

			out.WriteString(defs.String())
			out.WriteString(sbEmitTag("path", textAttrs, toDropAttrs(),
				toPaintProps, set))
		}

		i = j
	}

	if out.Len() == 0 {
		return "", false
	}

	return out.String(), true
}

// toDropAttrs lists text-element attributes that must not reach the
// emitted outline path.
func toDropAttrs() []string {
	drop := []string{
		"x", "y", "dx", "dy", "font-size", "font-family", "font-weight",
		"font-style", "fill-break", "stroke-break", "text-anchor",
		"baseline-shift", "letter-spacing", "writing-mode", "style",
		"transform", "id",
	}

	return append(drop, toPaintProps...)
}

// toOutlineRun builds the SVG path data for one run and its ink box.
func toOutlineRun(run *toRun) (string, TileRect, bool) {
	var d strings.Builder

	penX := run.x0 + run.shift

	var box TileRect

	hasInk := false

	num := func(v float64) string {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}

	for _, r := range run.text {
		adv := run.face.Advance(r) * run.scale

		if r != ' ' {
			for _, contour := range run.face.GlyphContours(r) {
				flat := pdf.FlattenContour(contour, toFlatSteps)
				if len(flat) < 2 {
					continue
				}

				for idx, pt := range flat {
					x := penX + pt.X*run.scale
					y := run.y - pt.Y*run.scale

					if !hasInk {
						box = TileRect{X0: x, Y0: y, X1: x, Y1: y}
						hasInk = true
					} else {
						box.X0 = math.Min(box.X0, x)
						box.Y0 = math.Min(box.Y0, y)
						box.X1 = math.Max(box.X1, x)
						box.Y1 = math.Max(box.Y1, y)
					}

					if idx == 0 {
						d.WriteString("M" + num(x) + " " + num(y))
					} else {
						d.WriteString(" L" + num(x) + " " + num(y))
					}
				}

				d.WriteString(" Z")
			}
		}

		penX += adv
	}

	return d.String(), box, hasInk
}

// toPaintRef maps one fill or stroke paint value for fragment fragIdx.
// A url(#id) paint naming a collected objectBoundingBox gradient gets
// a per-fragment clone whose coordinates place the gradient on the
// placement box while the emitted path bounds are piece. Any other
// paint keeps its authored value with no defs text.
func (ctx *toCtx) toPaintRef(paint, mode string, isStroke bool, frags []TileRect, fragIdx int,
	piece TileRect) (string, string) {
	fields := strings.Fields(paint)
	if len(fields) == 0 {
		return "", paint
	}

	id, isRef := parseURLRef101(fields[0])
	if !isRef {
		return "", paint
	}

	grad := ctx.grads[id]
	if grad == nil {
		return "", paint
	}

	if _, hasGT := grad.attrs["gradienttransform"]; hasGT {
		return "", paint
	}

	var place TileRect

	var ok bool

	if isStroke {
		place, ok = StrokeBreakPlacement(mode, frags, fragIdx)
	} else {
		place, ok = FillBreakPlacement(mode, frags, fragIdx)
	}

	// Both helpers treat an absent or malformed mode as
	// bounding-box (the union box), so no extra case is needed here.
	if !ok || piece.W() <= toEpsilon || piece.H() <= toEpsilon {
		return "", paint
	}

	ctx.counter++

	clone, mapped := toCloneGradient(grad, "to-grad-"+strconv.Itoa(ctx.counter), place, piece)
	if !mapped {
		return "", paint
	}

	return "<defs>" + clone + "</defs>", "url(#to-grad-" + strconv.Itoa(ctx.counter) + ")"
}

// toGradCoord reads one gradient coordinate as a fraction: a percent
// value divides by 100, a plain number is already a fraction (the
// objectBoundingBox reading).
func toGradCoord(raw string, def float64) (float64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def, true
	}

	if strings.HasSuffix(raw, "%") {
		v, err := strconv.ParseFloat(strings.TrimSpace(raw[:len(raw)-1]), 64)

		return v / 100, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
	}

	v, err := strconv.ParseFloat(raw, 64)

	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func toMapCoord(frac, place0, placeLen, piece0, pieceLen float64) string {
	pct := (place0 + frac*placeLen - piece0) / pieceLen * 100

	return strconv.FormatFloat(pct, 'g', 8, 64) + "%"
}

// toCloneGradient writes one gradient copy that paints grad's ramp
// across place while the painted path bounds are piece.
func toCloneGradient(grad *ftGradient, id string, place, piece TileRect) (string, bool) {
	if piece.W() <= toEpsilon || piece.H() <= toEpsilon {
		return "", false
	}

	spread := ""

	if v := strings.TrimSpace(grad.attrs["spreadmethod"]); v != "" {
		spread = ` spreadMethod="` + v + `"`
	}

	var head string

	if grad.radial {
		cx, ok1 := toGradCoord(grad.attrs["cx"], 0.5)
		cy, ok2 := toGradCoord(grad.attrs["cy"], 0.5)
		rad, ok3 := toGradCoord(grad.attrs["r"], 0.5)
		fx, ok4 := toGradCoord(grad.attrs["fx"], cx)
		fy, ok5 := toGradCoord(grad.attrs["fy"], cy)
		fr, ok6 := toGradCoord(grad.attrs["fr"], 0)

		if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6) {
			return "", false
		}

		placeDiag := math.Max(place.W(), place.H())
		pieceDiag := math.Max(piece.W(), piece.H())

		mapR := func(f float64) string {
			return strconv.FormatFloat(f*placeDiag/pieceDiag*100, 'g', 8, 64) + "%"
		}

		head = `<radialGradient id="` + id + `" cx="` + toMapCoord(cx, place.X0, place.W(), piece.X0, piece.W()) +
			`" cy="` + toMapCoord(cy, place.Y0, place.H(), piece.Y0, piece.H()) +
			`" r="` + mapR(rad) +
			`" fx="` + toMapCoord(fx, place.X0, place.W(), piece.X0, piece.W()) +
			`" fy="` + toMapCoord(fy, place.Y0, place.H(), piece.Y0, piece.H()) +
			`" fr="` + mapR(fr) + `"` + spread + `>`
	} else {
		x1, ok1 := toGradCoord(grad.attrs["x1"], 0)
		y1, ok2 := toGradCoord(grad.attrs["y1"], 0)
		x2, ok3 := toGradCoord(grad.attrs["x2"], 1)
		y2, ok4 := toGradCoord(grad.attrs["y2"], 0)

		if !(ok1 && ok2 && ok3 && ok4) {
			return "", false
		}

		head = `<linearGradient id="` + id + `" x1="` + toMapCoord(x1, place.X0, place.W(), piece.X0, piece.W()) +
			`" y1="` + toMapCoord(y1, place.Y0, place.H(), piece.Y0, piece.H()) +
			`" x2="` + toMapCoord(x2, place.X0, place.W(), piece.X0, piece.W()) +
			`" y2="` + toMapCoord(y2, place.Y0, place.H(), piece.Y0, piece.H()) +
			`"` + spread + `>`
	}

	tail := "</linearGradient>"
	if grad.radial {
		tail = "</radialGradient>"
	}

	return head + strings.Join(grad.stops, "") + tail, true
}
