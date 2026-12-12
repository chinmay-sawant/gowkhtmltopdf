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
	toMaxTextTags  = 100000
	toFlatSteps    = 8
	toEpsilon      = 1e-9
	toHalf         = 0.5
	toWeightBold   = 700
	toWeightLight  = 300
	toWeightNormal = 400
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
func toTextOutlineSetup(data []byte) (*toCtx, bool) {
	if !bytesContainsFold(data, []byte("<text")) {
		return nil, false
	}

	faces, err := pdf.LoadDefaultFaces()
	if err != nil || faces == nil {
		return nil, false
	}

	return &toCtx{faces: faces, grads: ftCollectGradients(data), counter: 0}, true
}

func toIsSkippableTextTag(rawName string, selfClose, isClose bool) bool {
	return isClose || selfClose || rawName == "" || !strings.EqualFold(rawName, "text")
}

func toFindNextEmulateTag(data []byte, pos int) (int, int, bool) {
	rel := bytes.IndexByte(data[pos:], '<')
	if rel < 0 {
		return 0, 0, false
	}

	foundStart := pos + rel

	foundEnd, tagOK := emulateTagEnd101(data, foundStart)
	if !tagOK {
		return 0, 0, false
	}

	return foundStart, foundEnd, true
}

func (ctx *toCtx) toRewriteTextAt(data []byte, attrs []emulateAttr, tagStart, tagEnd, flushPos int,
	buffer *bytes.Buffer, changedFlag bool) (int, int, bool, bool) {
	closeEnd, foundClose := toFindTextClose(data, tagEnd+1)
	if !foundClose {
		return flushPos, flushPos, changedFlag, true
	}

	replacement, rewritten := ctx.toRewriteText(attrs, data[tagEnd+1:closeEnd])
	if rewritten {
		if !changedFlag {
			buffer.Grow(len(data) + len(data)/4 + ftBufferGrowSlack)
		}

		buffer.Write(data[flushPos:tagStart])
		buffer.WriteString(replacement)

		changedFlag = true
		flushPos = closeEnd + 1
	}

	return closeEnd + 1, flushPos, changedFlag, false
}

func EmulateSVGTextOutlines(data []byte) []byte {
	ctx, setupOK := toTextOutlineSetup(data)
	if !setupOK {
		return data
	}

	var out bytes.Buffer

	flush, pos, tags := 0, 0, 0
	changed := false

	for pos < len(data) {
		tags++
		if tags > toMaxTextTags {
			break
		}

		start, end, tagFound := toFindNextEmulateTag(data, pos)
		if !tagFound {
			break
		}

		rawName, attrs, selfClose, isClose := emulateParseTag101(data, start, end)

		if toIsSkippableTextTag(rawName, selfClose, isClose) {
			pos = end + 1

			continue
		}

		var stopLoop bool

		pos, flush, changed, stopLoop = ctx.toRewriteTextAt(data, attrs, start, end, flush, &out, changed)

		if stopLoop {
			break
		}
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
		runs:  nil,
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
		step := s.walkNextTag(content, pos, spec)
		if step.stop {
			break
		}

		if step.rawName == "" {
			pos = step.tagEnd + 1

			continue
		}

		lower := strings.ToLower(step.rawName)

		if step.isClose {
			if lower != "tspan" {
				s.valid = false
			}

			pos = step.tagEnd + 1

			continue
		}

		if lower != "tspan" {
			s.valid = false

			break
		}

		nextPos, stopWalk := s.walkTspan(content, step.tagEnd, step.attrs, step.selfClose, spec)
		pos = nextPos

		if stopWalk {
			break
		}
	}
}

type toWalkStep struct {
	tagEnd    int
	rawName   string
	attrs     []emulateAttr
	selfClose bool
	isClose   bool
	stop      bool
}

func (s *toTextState) walkNextTag(content []byte, pos int, spec map[string]string) toWalkStep {
	rel := bytes.IndexByte(content[pos:], '<')
	textEnd := len(content)

	if rel >= 0 {
		textEnd = pos + rel
	}

	if textEnd > pos {
		s.addText(content[pos:textEnd], spec)
	}

	if rel < 0 {
		return toWalkStep{tagEnd: 0, rawName: "", attrs: nil, selfClose: false, isClose: false, stop: true}
	}

	start := pos + rel

	end, tagOK := emulateTagEnd101(content, start)
	if !tagOK {
		s.valid = false

		return toWalkStep{tagEnd: 0, rawName: "", attrs: nil, selfClose: false, isClose: false, stop: true}
	}

	rawName, attrs, selfClose, isClose := emulateParseTag101(content, start, end)

	return toWalkStep{tagEnd: end, rawName: rawName, attrs: attrs, selfClose: selfClose, isClose: isClose, stop: false}
}

func (s *toTextState) walkTspan(content []byte, tagEnd int, attrs []emulateAttr,
	selfClose bool, spec map[string]string) (int, bool) {
	elemIndex := sbAttrIndex(attrs)

	if _, hasRotate := elemIndex["rotate"]; hasRotate {
		s.valid = false

		return tagEnd + 1, true
	}

	childSpec := toSpecFrom(spec, attrs)

	if toBadSpec(childSpec) {
		s.valid = false

		return tagEnd + 1, true
	}

	s.applyOffsets(elemIndex)

	if !s.valid {
		return tagEnd + 1, true
	}

	if selfClose {
		return tagEnd + 1, false
	}

	innerEnd := toFindTspanClose(content, tagEnd+1)
	if innerEnd < 0 {
		s.valid = false

		return tagEnd + 1, true
	}

	s.walk(content[tagEnd+1:innerEnd], childSpec)
	nextPos := innerEnd + 1
	// innerEnd points at the '<' of </tspan>; step over its tag.
	if gt := bytes.IndexByte(content[nextPos:], '>'); gt >= 0 {
		nextPos += gt + 1
	} else {
		s.valid = false
	}

	return nextPos, false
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

	for _, textRune := range text {
		if textRune != ' ' && face.GlyphID(textRune) == 0 {
			s.valid = false

			return
		}

		width += face.Advance(textRune) * scale
	}

	run := &toRun{
		text:     text,
		x0:       s.curX,
		y:        s.curY + toRunBaselineShift(spec, face, size),
		width:    width,
		face:     face,
		size:     size,
		scale:    scale,
		spec:     spec,
		fragIdx:  0,
		shift:    0,
		groupKey: "",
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
		return toWeightBold
	case "light", "lighter":
		return toWeightLight
	case "normal", "":
		return toWeightNormal
	}

	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return toWeightNormal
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
	"dominant-baseline", "alignment-baseline",
}

// toSpecFrom merges parent spec with one element's attributes and
// style properties (style wins over presentation attributes).
func toSpecFrom(parent map[string]string, attrs []emulateAttr) map[string]string {
	out := make(map[string]string, len(parent)+len(attrs))

	for k, v := range parent {
		out[k] = v
	}

	// alignment-baseline is not inherited: it moves only its own element.
	delete(out, "alignment-baseline")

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

func toDecodeEntityRune(entity string) (rune, bool) {
	switch entity {
	case "amp":
		return '&', true
	case "lt":
		return '<', true
	case "gt":
		return '>', true
	case "quot":
		return '"', true
	case "apos":
		return '\'', true
	}

	codePoint, err := strconv.ParseInt(strings.TrimPrefix(entity, "#x"), 10, 32)
	if strings.HasPrefix(entity, "#x") {
		codePoint, err = strconv.ParseInt(entity[2:], 16, 32)
	}

	if err != nil {
		return 0, false
	}

	return rune(codePoint), true
}

func toUnescape(rawText string) string {
	if !strings.Contains(rawText, "&") {
		return rawText
	}

	var out strings.Builder

	out.Grow(len(rawText))

	for idx := 0; idx < len(rawText); {
		if rawText[idx] != '&' {
			out.WriteByte(rawText[idx])

			idx++

			continue
		}

		semi := strings.IndexByte(rawText[idx:], ';')
		if semi < 0 {
			out.WriteByte(rawText[idx])

			idx++

			continue
		}

		entity := rawText[idx+1 : idx+semi]

		if decodedRune, decodedOK := toDecodeEntityRune(entity); decodedOK {
			out.WriteRune(decodedRune)
		} else {
			out.WriteString(rawText[idx : idx+semi+1])
		}

		idx += semi + 1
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
	var builder strings.Builder

	for _, prop := range toPaintProps {
		builder.WriteString(spec[prop])
		builder.WriteByte(0)
	}

	return builder.String()
}

// toEmitText groups runs into line fragments and paint groups, writes
// one outlined path per group, and clones gradient paints per
// fragment. ok is false when no run has ink.
func (ctx *toCtx) toEmitText(textAttrs []emulateAttr, baseSpec map[string]string,
	runs []*toRun) (string, bool) {
	// Fragment = consecutive runs sharing a baseline.
	fragCount := toAssignFragmentIndices(runs)

	// text-anchor shift per fragment, from the fragment's anchor.
	toApplyAnchorShifts(runs, fragCount)

	for _, run := range runs {
		run.groupKey = toGroupKey(run.spec)
	}

	// Outline every run; collect fragment ink boxes.
	frags, runPaths, runBoxes, runInk, anyInk := toOutlineRuns(runs)

	if !anyInk {
		return "", false
	}

	fragBoxes := make([]TileRect, fragCount)

	for fragIdx := range frags {
		fragBoxes[fragIdx] = frags[fragIdx].box
	}

	fillMode := baseSpec["fill-break"]
	strokeMode := baseSpec["stroke-break"]

	var out strings.Builder

	// Consecutive runs in one fragment with one paint signature form
	// one emitted path.
	startIdx := 0

	for startIdx < len(runs) {
		endIdx := startIdx + 1

		for endIdx < len(runs) && runs[endIdx].fragIdx == runs[startIdx].fragIdx &&
			runs[endIdx].groupKey == runs[startIdx].groupKey {
			endIdx++
		}

		out.WriteString(ctx.toEmitRunGroup(textAttrs, runs, runPaths, runBoxes, runInk,
			fragBoxes, fillMode, strokeMode, startIdx, endIdx))

		startIdx = endIdx
	}

	if out.Len() == 0 {
		return "", false
	}

	return out.String(), true
}

func toAssignFragmentIndices(runs []*toRun) int {
	fragCount := 0

	for runIdx, run := range runs {
		if runIdx == 0 || math.Abs(run.y-runs[runIdx-1].y) > toEpsilon {
			fragCount++
		}

		run.fragIdx = fragCount - 1
	}

	return fragCount
}

func toApplyAnchorShifts(runs []*toRun, fragCount int) {
	for fragIdx := range fragCount {
		startX, endX := math.Inf(1), math.Inf(-1)
		anchor := "start"

		for _, run := range runs {
			if run.fragIdx != fragIdx {
				continue
			}

			startX = math.Min(startX, run.x0)
			endX = math.Max(endX, run.x0+run.width)

			if anchorValue := strings.ToLower(strings.TrimSpace(run.spec["text-anchor"])); anchorValue != "" {
				anchor = anchorValue
			}
		}

		shift := 0.0

		switch anchor {
		case "middle":
			shift = -(endX - startX) / ftTwoF
		case "end":
			shift = -(endX - startX)
		}

		for _, run := range runs {
			if run.fragIdx == fragIdx {
				run.shift = shift
			}
		}
	}
}

type toFragData struct {
	box    TileRect
	hasInk bool
}

func toOutlineRuns(runs []*toRun) ([]toFragData, []string, []TileRect, []bool, bool) {
	fragCount := 0

	for _, run := range runs {
		if run.fragIdx+1 > fragCount {
			fragCount = run.fragIdx + 1
		}
	}

	frags := make([]toFragData, fragCount)
	runPaths := make([]string, len(runs))
	runBoxes := make([]TileRect, len(runs))
	runInk := make([]bool, len(runs))

	anyInk := false

	for runIdx, run := range runs {
		pathData, box, ink := toOutlineRun(run)
		runPaths[runIdx], runBoxes[runIdx], runInk[runIdx] = pathData, box, ink

		if ink {
			anyInk = true

			frag := &frags[run.fragIdx]
			if frag.hasInk {
				frag.box = UnionRect(frag.box, box)
			} else {
				frag.box, frag.hasInk = box, true
			}
		}
	}

	return frags, runPaths, runBoxes, runInk, anyInk
}

func (ctx *toCtx) toResolvePaintProp(prop, value, fillMode, strokeMode string,
	fragBoxes []TileRect, fragIdx int, piece TileRect) (string, string) {
	if prop != "fill" && prop != "stroke" {
		return "", value
	}

	mode := fillMode
	isStroke := prop == "stroke"

	if isStroke {
		mode = strokeMode
	}

	return ctx.toPaintRef(value, mode, isStroke, fragBoxes, fragIdx, piece)
}

func (ctx *toCtx) toEmitRunGroup(textAttrs []emulateAttr, runs []*toRun, runPaths []string,
	runBoxes []TileRect, runInk []bool, fragBoxes []TileRect, fillMode, strokeMode string,
	startIdx, endIdx int) string {
	// Union of ink boxes in [startIdx, endIdx).
	var piece TileRect

	hasInk := false

	for runIdx := startIdx; runIdx < endIdx; runIdx++ {
		if !runInk[runIdx] {
			continue
		}

		if hasInk {
			piece = UnionRect(piece, runBoxes[runIdx])
		} else {
			piece, hasInk = runBoxes[runIdx], true
		}
	}

	if !hasInk {
		return ""
	}

	var defs strings.Builder

	var pathBuilder strings.Builder

	for runIdx := startIdx; runIdx < endIdx; runIdx++ {
		pathBuilder.WriteString(runPaths[runIdx])
	}

	spec := runs[startIdx].spec
	set := [][2]string{{"d", pathBuilder.String()}}

	for _, prop := range toPaintProps {
		value, present := spec[prop]
		if !present || strings.TrimSpace(value) == "" {
			continue
		}

		defText, resolvedValue := ctx.toResolvePaintProp(prop, value, fillMode, strokeMode,
			fragBoxes, runs[startIdx].fragIdx, piece)
		defs.WriteString(defText)

		set = append(set, [2]string{prop, resolvedValue})
	}

	return defs.String() + sbEmitTag("path", textAttrs, toDropAttrs(), toPaintProps, set)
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
	var pathBuilder strings.Builder

	penX := run.x0 + run.shift

	var box TileRect

	hasInk := false

	num := func(value float64) string {
		return strconv.FormatFloat(value, 'f', -1, 64)
	}

	for _, glyphRune := range run.text {
		advanceWidth := run.face.Advance(glyphRune) * run.scale

		if glyphRune == ' ' {
			penX += advanceWidth

			continue
		}

		for _, contour := range run.face.GlyphContours(glyphRune) {
			flat := pdf.FlattenContour(contour, toFlatSteps)
			if len(flat) < ftPairLen {
				continue
			}

			for contourIdx, contourPoint := range flat {
				pointX := penX + contourPoint.X*run.scale
				pointY := run.y - contourPoint.Y*run.scale

				if !hasInk {
					box = TileRect{X0: pointX, Y0: pointY, X1: pointX, Y1: pointY}
					hasInk = true
				} else {
					box.X0 = math.Min(box.X0, pointX)
					box.Y0 = math.Min(box.Y0, pointY)
					box.X1 = math.Max(box.X1, pointX)
					box.Y1 = math.Max(box.Y1, pointY)
				}

				if contourIdx == 0 {
					pathBuilder.WriteString("M" + num(pointX) + " " + num(pointY))
				} else {
					pathBuilder.WriteString(" L" + num(pointX) + " " + num(pointY))
				}
			}

			pathBuilder.WriteString(" Z")
		}

		penX += advanceWidth
	}

	return pathBuilder.String(), box, hasInk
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

	var placementOK bool

	if isStroke {
		place, placementOK = StrokeBreakPlacement(mode, frags, fragIdx)
	} else {
		place, placementOK = FillBreakPlacement(mode, frags, fragIdx)
	}

	// Both helpers treat an absent or malformed mode as
	// bounding-box (the union box), so no extra case is needed here.
	if !placementOK || piece.W() <= toEpsilon || piece.H() <= toEpsilon {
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
		parsedValue, err := strconv.ParseFloat(strings.TrimSpace(raw[:len(raw)-1]), 64)

		return parsedValue / ftPercentDiv, err == nil && !math.IsNaN(parsedValue) && !math.IsInf(parsedValue, 0)
	}

	parsedValue, err := strconv.ParseFloat(raw, 64)

	return parsedValue, err == nil && !math.IsNaN(parsedValue) && !math.IsInf(parsedValue, 0)
}

func toMapCoord(frac, place0, placeLen, piece0, pieceLen float64) string {
	pct := (place0 + frac*placeLen - piece0) / pieceLen * ftPercentDiv

	return strconv.FormatFloat(pct, 'g', 8, 64) + "%"
}

func toRadialCloneHead(grad *ftGradient, gradientID string, place, piece TileRect, spread string) (string, bool) {
	centerX, centerOK := toGradCoord(grad.attrs["cx"], toHalf)
	if !centerOK {
		return "", false
	}

	centerY, centerYOK := toGradCoord(grad.attrs["cy"], toHalf)
	if !centerYOK {
		return "", false
	}

	radius, radiusOK := toGradCoord(grad.attrs["r"], toHalf)
	if !radiusOK {
		return "", false
	}

	focalX, focalXOK := toGradCoord(grad.attrs["fx"], centerX)
	if !focalXOK {
		return "", false
	}

	focalY, focalYOK := toGradCoord(grad.attrs["fy"], centerY)
	if !focalYOK {
		return "", false
	}

	focalRadius, focalRadiusOK := toGradCoord(grad.attrs["fr"], 0)
	if !focalRadiusOK {
		return "", false
	}

	placeDiag := math.Max(place.W(), place.H())
	pieceDiag := math.Max(piece.W(), piece.H())

	mapR := func(fraction float64) string {
		percent := fraction * placeDiag / pieceDiag * ftPercentDiv

		return strconv.FormatFloat(percent, 'g', 8, 64) + "%"
	}

	head := `<radialGradient id="` + gradientID +
		`" cx="` + toMapCoord(centerX, place.X0, place.W(), piece.X0, piece.W()) +
		`" cy="` + toMapCoord(centerY, place.Y0, place.H(), piece.Y0, piece.H()) +
		`" r="` + mapR(radius) +
		`" fx="` + toMapCoord(focalX, place.X0, place.W(), piece.X0, piece.W()) +
		`" fy="` + toMapCoord(focalY, place.Y0, place.H(), piece.Y0, piece.H()) +
		`" fr="` + mapR(focalRadius) + `"` + spread + `>`

	return head, true
}

func toLinearCloneHead(grad *ftGradient, gradientID string, place, piece TileRect, spread string) (string, bool) {
	startX, startXOK := toGradCoord(grad.attrs["x1"], 0)
	if !startXOK {
		return "", false
	}

	startY, startYOK := toGradCoord(grad.attrs["y1"], 0)
	if !startYOK {
		return "", false
	}

	endX, endXOK := toGradCoord(grad.attrs["x2"], 1)
	if !endXOK {
		return "", false
	}

	endY, endYOK := toGradCoord(grad.attrs["y2"], 0)
	if !endYOK {
		return "", false
	}

	head := `<linearGradient id="` + gradientID + `" x1="` + toMapCoord(startX, place.X0, place.W(), piece.X0, piece.W()) +
		`" y1="` + toMapCoord(startY, place.Y0, place.H(), piece.Y0, piece.H()) +
		`" x2="` + toMapCoord(endX, place.X0, place.W(), piece.X0, piece.W()) +
		`" y2="` + toMapCoord(endY, place.Y0, place.H(), piece.Y0, piece.H()) +
		`"` + spread + `>`

	return head, true
}

// toCloneGradient writes one gradient copy that paints grad's ramp
// across place while the painted path bounds are piece.
func toCloneGradient(grad *ftGradient, gradientID string, place, piece TileRect) (string, bool) {
	if piece.W() <= toEpsilon || piece.H() <= toEpsilon {
		return "", false
	}

	spread := ""

	if v := strings.TrimSpace(grad.attrs["spreadmethod"]); v != "" {
		spread = ` spreadMethod="` + v + `"`
	}

	var head string

	if grad.radial {
		radialHead, headOK := toRadialCloneHead(grad, gradientID, place, piece, spread)
		if !headOK {
			return "", false
		}

		head = radialHead
	} else {
		linearHead, headOK := toLinearCloneHead(grad, gradientID, place, piece, spread)
		if !headOK {
			return "", false
		}

		head = linearHead
	}

	tail := "</linearGradient>"
	if grad.radial {
		tail = "</radialGradient>"
	}

	return head + strings.Join(grad.stops, "") + tail, true
}
