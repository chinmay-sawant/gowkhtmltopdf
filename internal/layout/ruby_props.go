// Ruby annotation properties (CSS Ruby 1) and math script properties
// (MathML Core drafts), phase 102.6 rows 102.6.1-102.6.7.
//
// This file is the parse, validate, apply, geometry, and collect layer only.
// It does not paint. The local inline path has no ruby formatting context
// yet: <ruby>, <rb>, <rt>, <rtc>, and <rp> collect as ordinary inline nodes
// (fixture 56 pins that flattened output), and there is no <math> layout
// path at all. Wiring therefore needs hooks in shared files owned by other
// agents, listed again in the phase report:
//
//  1. validCascadeValue (style_cascade.go) routes the seven names to
//     ValidRubyMathCascadeValue, so a malformed later declaration never wins
//     over an earlier valid one.
//  2. styleGroups (style_cascade.go) gains applyRubyMathProps. The older
//     drop path (style_paint_props.go forwards the four ruby names to
//     applyLeftoversProps, which returns false) is harmless: dispatch tries
//     it first, it declines, and this group claims the property later.
//  3. collectInlineElement (inline_collect.go) calls collectRubyElement for
//     node.Name == "ruby" before the display:inline arm.
//  4. lineMetrics and emitLineItems (inline.go) read the annotation stamp
//     written by stampRubyAnnot (see rubyAnnotStamp and rubyAnnotBaseline
//     below) to grow the line box and shift the annotation baseline.
//
// Storage needs no new ResolvedStyle fields. Canonical used values live in
// CustomProps under __ruby_align, __ruby_merge, __ruby_overhang,
// __ruby_position, __math_depth, __math_shift, and __math_style, following
// the text-emphasis precedent in style_text_props.go. CustomProps is already
// inherited through mergeCustomProps and interned through the string-map
// hash, so no style_intern_gen.go regeneration is needed. An absent key is
// the initial value. If the integrator prefers typed fields instead, the
// alternative is RubyAlign, RubyMerge, RubyOverhang, RubyPosition,
// MathShift, and MathStyle strings plus a MathDepth string holding the
// computed bare integer, all empty meaning initial, with inheritance handled
// in the apply pass and style_intern_gen.go regenerated.
//
// Upstream Blinkless at 12057074894d already does all four steps:
// internal/layout/ruby.go (parse, geometry, CustomProps storage, and the
// collectRubyElement collector) and internal/layout/draft_layout.go plus
// declared_draft.go (math-depth computation). The parser and geometry here
// follow that implementation, with three deliberate differences:
//
//   - Keyword matching uses EqualFold on subslices instead of
//     strings.ToLower copies, so parsing allocates nothing.
//   - A malformed value stores nothing at apply time (the earlier valid
//     winner stands), matching the local batch convention; the cascade gate
//     is what rejects the declaration at winner selection.
//   - The annotation stamp rides on a cloned style CustomProps map instead
//     of inlineItem bool fields, because inline.go is owned by another
//     agent this round. The stamp is written at collect time only, once per
//     annotation run, never per glyph.
package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

const (
	rubyAnnotStampKeyCount = 2
)

const (
	rubyAlignProp    = "ruby-align"
	rubyMergeProp    = "ruby-merge"
	rubyOverhangProp = "ruby-overhang"
	rubyPositionProp = "ruby-position"
	mathDepthProp    = "math-depth"
	mathShiftProp    = "math-shift"
	mathStyleProp    = "math-style"
)

// Canonical used values. Initials: ruby-align space-around, ruby-merge
// separate, ruby-overhang auto, ruby-position alternate, math-shift normal,
// math-style normal. Returning these constants never allocates.
const (
	RubyAlignStart        = "start"
	RubyAlignCenter       = "center"
	RubyAlignSpaceBetween = "space-between"
	RubyAlignSpaceAround  = "space-around"

	RubyMergeSeparate = "separate"
	RubyMergeMerge    = "merge"
	RubyMergeAuto     = "auto"

	RubyOverhangAuto   = "auto"
	RubyOverhangSpaces = "spaces"

	RubyPositionOver           = "over"
	RubyPositionUnder          = "under"
	RubyPositionAlternate      = "alternate"
	RubyPositionInterCharacter = "inter-character"

	MathShiftNormal  = "normal"
	MathShiftCompact = "compact"
	MathStyleNormal  = "normal"
	MathStyleCompact = "compact"

	mathDepthAutoAdd = "auto-add"
)

// RubyAnnotationScale shrinks annotation text to half the base size. Chrome
// 143.0.7499.40 paints <rt> smaller than its base by default; upstream
// ruby.go uses the same ratio.
const RubyAnnotationScale = 0.5

// CustomProps keys for the seven properties. Absent means initial.
const (
	rubyAlignCustomKey    = "__ruby_align"
	rubyMergeCustomKey    = "__ruby_merge"
	rubyOverhangCustomKey = "__ruby_overhang"
	rubyPositionCustomKey = "__ruby_position"
	mathShiftCustomKey    = "__math_shift"
	mathStyleCustomKey    = "__math_style"
	mathDepthCustomKey    = "__math_depth"

	// Annotation stamp keys written on cloned annotation styles at collect
	// time. The inline owner reads them in lineMetrics and emitLineItems.
	rubyAnnotCustomKey   = "__ruby_annot"
	rubyAnnotUnderKey    = "__ruby_under"
	rubyAnnotStampValue  = "1"
	rubyAnnotUnderValue  = "1"
	rubyAnnotOverValue   = "0"
	rubyElementName      = "ruby"
	rubyRTName           = "rt"
	rubyRTCName          = "rtc"
	rubyRPName           = "rp"
	mathDepthAddPrefix   = "add("
	mathScriptLevelScale = 0.7071067811865476 // sqrt(1/2), MathML Core scriptlevel ratio
	rubyPositionTokenMax = 2
	rubyCenterDivisor    = 2
)

// ParseRubyAlignValue normalizes a ruby-align value to its canonical used
// value. Unknown values return false.
func ParseRubyAlignValue(value string) (string, bool) {
	switch {
	case strings.EqualFold(strings.TrimSpace(value), RubyAlignStart):
		return RubyAlignStart, true
	case strings.EqualFold(strings.TrimSpace(value), RubyAlignCenter):
		return RubyAlignCenter, true
	case strings.EqualFold(strings.TrimSpace(value), RubyAlignSpaceBetween):
		return RubyAlignSpaceBetween, true
	case strings.EqualFold(strings.TrimSpace(value), RubyAlignSpaceAround):
		return RubyAlignSpaceAround, true
	default:
		return "", false
	}
}

// ParseRubyMergeValue normalizes a ruby-merge value. Only the spec trio is
// accepted; the old draft word collapse is rejected.
func ParseRubyMergeValue(value string) (string, bool) {
	switch {
	case strings.EqualFold(strings.TrimSpace(value), RubyMergeSeparate):
		return RubyMergeSeparate, true
	case strings.EqualFold(strings.TrimSpace(value), RubyMergeMerge):
		return RubyMergeMerge, true
	case strings.EqualFold(strings.TrimSpace(value), RubyMergeAuto):
		return RubyMergeAuto, true
	default:
		return "", false
	}
}

// ParseRubyOverhangValue normalizes a ruby-overhang value. The legacy alias
// none maps to spaces per the spec grammar in the Blinkless matrix.
func ParseRubyOverhangValue(value string) (string, bool) {
	switch {
	case strings.EqualFold(strings.TrimSpace(value), RubyOverhangAuto):
		return RubyOverhangAuto, true
	case strings.EqualFold(strings.TrimSpace(value), RubyOverhangSpaces):
		return RubyOverhangSpaces, true
	case strings.EqualFold(strings.TrimSpace(value), cssDisplayNone):
		return RubyOverhangSpaces, true
	default:
		return "", false
	}
}

// ParseRubyPositionValue normalizes a ruby-position value to one of over,
// under, alternate, or inter-character. The grammar is
// [ alternate || [ over | under ] ] | inter-character: inter-character is
// exclusive, alternate may combine with at most one side, and a pair
// canonicalizes to its side. At most two tokens are scanned, as subslices
// of the trimmed input, so parsing allocates nothing.
func ParseRubyPositionValue(value string) (string, bool) {
	var toks [rubyPositionTokenMax]string

	count := splitRubyPositionTokens(value, toks[:])
	if count == 0 || count > rubyPositionTokenMax {
		return "", false
	}

	if count == 1 {
		return parseRubyPositionSingle(toks[0])
	}

	return parseRubyPositionPair(toks[0], toks[1])
}

// splitRubyPositionTokens splits value on ASCII whitespace into subslices of
// the trimmed input. It returns the token count, which may exceed the buffer
// length so the caller can reject overlong values.
func splitRubyPositionTokens(value string, toks []string) int {
	trimmed := strings.TrimSpace(value)
	count := 0

	for start := 0; start < len(trimmed); {
		for start < len(trimmed) && isRubyPositionSpace(trimmed[start]) {
			start++
		}

		if start >= len(trimmed) {
			break
		}

		end := start
		for end < len(trimmed) && !isRubyPositionSpace(trimmed[end]) {
			end++
		}

		if count < len(toks) {
			toks[count] = trimmed[start:end]
		}

		count++
		start = end
	}

	return count
}

func isRubyPositionSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func parseRubyPositionSingle(token string) (string, bool) {
	switch {
	case strings.EqualFold(token, RubyPositionOver):
		return RubyPositionOver, true
	case strings.EqualFold(token, RubyPositionUnder):
		return RubyPositionUnder, true
	case strings.EqualFold(token, RubyPositionAlternate):
		return RubyPositionAlternate, true
	case strings.EqualFold(token, RubyPositionInterCharacter):
		return RubyPositionInterCharacter, true
	default:
		return "", false
	}
}

// parseRubyPositionPair normalizes "alternate over|under" in either order,
// rejecting repeats and bare side pairs such as "over under".
//
//nolint:cyclop // parseRubyPositionPair keeps its decision branches together
func parseRubyPositionPair(first, second string) (string, bool) {
	var alternate, side string

	for _, token := range [rubyPositionTokenMax]string{first, second} {
		switch {
		case strings.EqualFold(token, RubyPositionAlternate):
			if alternate != "" {
				return "", false
			}

			alternate = RubyPositionAlternate
		case strings.EqualFold(token, RubyPositionOver):
			if side != "" {
				return "", false
			}

			side = RubyPositionOver
		case strings.EqualFold(token, RubyPositionUnder):
			if side != "" {
				return "", false
			}

			side = RubyPositionUnder
		default:
			return "", false
		}
	}

	if alternate == "" || side == "" {
		return "", false
	}

	return side, true
}

// ParseMathDepthValue normalizes a math-depth value to its canonical
// uncomputed text: auto-add, add(<integer>), or a bare integer. The add form
// is rebuilt from the parsed integer, so it allocates once at cascade time.
func ParseMathDepthValue(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if strings.EqualFold(trimmed, mathDepthAutoAdd) {
		return mathDepthAutoAdd, true
	}

	if len(trimmed) > len(mathDepthAddPrefix) &&
		strings.EqualFold(trimmed[:len(mathDepthAddPrefix)], mathDepthAddPrefix) &&
		trimmed[len(trimmed)-1] == ')' {
		inner := strings.TrimSpace(trimmed[len(mathDepthAddPrefix) : len(trimmed)-1])

		n, err := strconv.Atoi(inner)
		if err != nil {
			return "", false
		}

		return mathDepthAddPrefix + strconv.Itoa(n) + ")", true
	}

	n, err := strconv.Atoi(trimmed)
	if err != nil {
		return "", false
	}

	return strconv.Itoa(n), true
}

// ParseMathShiftValue normalizes a math-shift value: normal or compact.
func ParseMathShiftValue(value string) (string, bool) {
	switch {
	case strings.EqualFold(strings.TrimSpace(value), MathShiftNormal):
		return MathShiftNormal, true
	case strings.EqualFold(strings.TrimSpace(value), MathShiftCompact):
		return MathShiftCompact, true
	default:
		return "", false
	}
}

// ParseMathStyleValue normalizes a math-style value: normal or compact.
func ParseMathStyleValue(value string) (string, bool) {
	switch {
	case strings.EqualFold(strings.TrimSpace(value), MathStyleNormal):
		return MathStyleNormal, true
	case strings.EqualFold(strings.TrimSpace(value), MathStyleCompact):
		return MathStyleCompact, true
	default:
		return "", false
	}
}

func parseRubyMathValue(prop, value string) (string, bool) {
	switch prop {
	case rubyAlignProp:
		return ParseRubyAlignValue(value)
	case rubyMergeProp:
		return ParseRubyMergeValue(value)
	case rubyOverhangProp:
		return ParseRubyOverhangValue(value)
	case rubyPositionProp:
		return ParseRubyPositionValue(value)
	case mathDepthProp:
		return ParseMathDepthValue(value)
	case mathShiftProp:
		return ParseMathShiftValue(value)
	case mathStyleProp:
		return ParseMathStyleValue(value)
	default:
		return "", false
	}
}

func rubyMathOwned(prop string) bool {
	switch prop {
	case rubyAlignProp, rubyMergeProp, rubyOverhangProp, rubyPositionProp,
		mathDepthProp, mathShiftProp, mathStyleProp:
		return true
	default:
		return false
	}
}

// ValidRubyMathCascadeValue is the cascade gate for the seven names. Wire it
// into validCascadeValue (style_cascade.go): a false return rejects the
// declaration before it can win, so a malformed later value preserves the
// earlier valid winner. var() and CSS-wide keywords pass, matching the
// border gate. Unknown properties also pass.
func ValidRubyMathCascadeValue(prop, value string) bool {
	if !rubyMathOwned(prop) {
		return true
	}

	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	_, ok := parseRubyMathValue(prop, value)

	return ok
}

// RubyMathSetter stores one canonical used value for one owned property.
// The canonical empty string resets the property to its initial. A nil
// setter validates and drops the value. CSS-wide inherit never reaches the
// setter: it keeps whatever the cascade already inherited.
type RubyMathSetter func(style *ResolvedStyle, prop, canonical string)

// ApplyRubyMathProps handles all seven properties. It reports true for owned
// names even when the value is malformed; a malformed value stores nothing,
// so the previous declaration stays. math-depth is resolved to its computed
// bare integer here, counting from the parent style: a bare integer is the
// number itself, add(n) adds to the parent depth, and auto-add adds one
// only when the parent math-style is compact (MathML Core, section 3.1.3,
// upstream draft_layout.go resolveMathDepthText).
func ApplyRubyMathProps(
	style *ResolvedStyle, prop, value string, parent *ResolvedStyle, set RubyMathSetter,
) bool {
	if !rubyMathOwned(prop) || style == nil {
		return false
	}

	text := strings.ToLower(strings.TrimSpace(value))
	if tableWideKeyword(text) {
		if text != inheritKeyword && set != nil {
			set(style, prop, "")
		}

		return true
	}

	if containsVarFunc(value) {
		return true
	}

	parsed, ok := parseRubyMathValue(prop, value)
	if !ok {
		return true
	}

	if set == nil {
		return true
	}

	if prop == mathDepthProp {
		parsed = strconv.Itoa(MathDepthComputedValue(parsed, MathDepthOf(parent),
			MathStyleUsed(parent) == MathStyleCompact))
	}

	set(style, prop, parsed)

	return true
}

// applyRubyMathProps is the styleGroups adapter. Register it in styleGroups
// (style_cascade.go) beside applyHyphenationProps.
func applyRubyMathProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext,
	parent *ResolvedStyle, _ bool,
) bool {
	return ApplyRubyMathProps(style, prop, value, parent, RubyMathCustomSetter)
}

// RubyMathCustomSetter stores canonical values in CustomProps under the
// __ruby_ and __math_ keys. The map is cloned on write so a shared parent
// map is never mutated (the style_hyphenation_props.go precedent). An empty
// canonical deletes the key, returning the property to its initial.
func RubyMathCustomSetter(style *ResolvedStyle, prop, canonical string) {
	key := rubyMathCustomKey(prop)
	if key == "" || style == nil {
		return
	}

	props := make(map[string]string, len(style.CustomProps)+1)
	for existingKey, existingValue := range style.CustomProps {
		props[existingKey] = existingValue
	}

	if canonical == "" {
		delete(props, key)
	} else {
		props[key] = canonical
	}

	style.CustomProps = props
}

func rubyMathCustomKey(prop string) string {
	switch prop {
	case rubyAlignProp:
		return rubyAlignCustomKey
	case rubyMergeProp:
		return rubyMergeCustomKey
	case rubyOverhangProp:
		return rubyOverhangCustomKey
	case rubyPositionProp:
		return rubyPositionCustomKey
	case mathShiftProp:
		return mathShiftCustomKey
	case mathStyleProp:
		return mathStyleCustomKey
	case mathDepthProp:
		return mathDepthCustomKey
	default:
		return ""
	}
}

func rubyCustomOr(style *ResolvedStyle, key, initial string) string {
	if style == nil || style.CustomProps == nil {
		return initial
	}

	if value := style.CustomProps[key]; value != "" {
		return value
	}

	return initial
}

// RubyAlignUsed returns the used ruby-align (initial space-around).
func RubyAlignUsed(style *ResolvedStyle) string {
	return rubyCustomOr(style, rubyAlignCustomKey, RubyAlignSpaceAround)
}

// RubyMergeUsed returns the used ruby-merge (initial separate).
func RubyMergeUsed(style *ResolvedStyle) string {
	return rubyCustomOr(style, rubyMergeCustomKey, RubyMergeSeparate)
}

// RubyOverhangUsed returns the used ruby-overhang (initial auto).
func RubyOverhangUsed(style *ResolvedStyle) string {
	return rubyCustomOr(style, rubyOverhangCustomKey, RubyOverhangAuto)
}

// RubyPositionUsed returns the used ruby-position (initial alternate).
func RubyPositionUsed(style *ResolvedStyle) string {
	return rubyCustomOr(style, rubyPositionCustomKey, RubyPositionAlternate)
}

// MathShiftUsed returns the used math-shift (initial normal).
func MathShiftUsed(style *ResolvedStyle) string {
	return rubyCustomOr(style, mathShiftCustomKey, MathShiftNormal)
}

// MathStyleUsed returns the used math-style (initial normal).
func MathStyleUsed(style *ResolvedStyle) string {
	return rubyCustomOr(style, mathStyleCustomKey, MathStyleNormal)
}

// MathDepthOf returns the computed math-depth of a style. A style that
// declares none sits at depth 0. The stored form is the computed bare
// integer written by ApplyRubyMathProps; an uncomputed form stored by hand
// resolves against a zero normal parent.
func MathDepthOf(style *ResolvedStyle) int {
	if style == nil || style.CustomProps == nil {
		return 0
	}

	return MathDepthComputedValue(style.CustomProps[mathDepthCustomKey], 0, false)
}

// MathDepthComputedValue turns a normalized math-depth into the computed
// integer, counting from the parent: a bare integer is itself, add(n) is
// parent depth plus n, and auto-add is parent depth plus one when the parent
// math-style is compact, else the parent depth. Unknown text reads as the
// parent depth.
func MathDepthComputedValue(text string, parentDepth int, parentCompact bool) int {
	switch {
	case text == "":
		return parentDepth
	case strings.EqualFold(text, mathDepthAutoAdd):
		if parentCompact {
			return parentDepth + 1
		}

		return parentDepth
	case len(text) > len(mathDepthAddPrefix) &&
		strings.EqualFold(text[:len(mathDepthAddPrefix)], mathDepthAddPrefix) &&
		text[len(text)-1] == ')':
		n, err := strconv.Atoi(strings.TrimSpace(text[len(mathDepthAddPrefix) : len(text)-1]))
		if err != nil {
			return parentDepth
		}

		return parentDepth + n
	default:
		n, err := strconv.Atoi(text)
		if err != nil {
			return parentDepth
		}

		return n
	}
}

// RubyPositionIsUnder reports whether an interlinear annotation stacks below
// the base. Alternate alone behaves as over for the first level, so only a
// used value carrying under counts.
func RubyPositionIsUnder(position string) bool {
	return strings.EqualFold(strings.TrimSpace(position), RubyPositionUnder)
}

// RubyPositionIsInterCharacter reports side placement: the annotation sits
// beside the base, not stacked above or below.
func RubyPositionIsInterCharacter(position string) bool {
	return strings.EqualFold(strings.TrimSpace(position), RubyPositionInterCharacter)
}

// MathShiftIsCompact reports the compact math-shift used value, which pulls
// script shifts closer to the base in MathML layout.
func MathShiftIsCompact(value string) bool {
	return strings.EqualFold(strings.TrimSpace(value), MathShiftCompact)
}

// MathScriptFontScale returns the font-size multiplier for a math script
// depth: each level multiplies by sqrt(1/2), the MathML Core scriptlevel
// ratio. Depth below zero reads as zero. No local math layout consumes this
// yet; it is the geometry layer a future <math> consumer scales scripts by.
func MathScriptFontScale(depth int) float64 {
	if depth < 0 {
		depth = 0
	}

	scale := 1.0
	for range depth {
		scale *= mathScriptLevelScale
	}

	return scale
}

// RubyAlignOffset returns the inline-axis offset of an annotation within its
// ruby column, in points. The narrower side gets extra space distributed by
// ruby-align. When the annotation fills or overflows the column there is no
// extra space and every value returns 0. Start pins to the start edge;
// center and the two distribute values center a lone narrow annotation.
func RubyAlignOffset(baseW, annotW float64, align string) float64 {
	if annotW >= baseW {
		return 0
	}

	if strings.EqualFold(strings.TrimSpace(align), RubyAlignStart) {
		return 0
	}

	return (baseW - annotW) / rubyCenterDivisor
}

// RubyAnnotationStackOffset returns the block-axis offset from the base
// container top edge to the annotation container top edge, in points.
// Containers stack outward with no intervening space: over and alternate sit
// directly above (-annotH), under sits directly below (+baseH), and
// inter-character sits beside the base (0 vertical offset).
func RubyAnnotationStackOffset(baseH, annotH float64, position string) float64 {
	if RubyPositionIsInterCharacter(position) {
		return 0
	}

	if RubyPositionIsUnder(position) {
		return baseH
	}

	return -annotH
}

// RubyOverhangExpand returns how much wider (in points) a ruby segment must
// grow to avoid overlapping adjacent text. Auto (and the empty initial)
// allows overhang so nothing grows; spaces forbids it so the base side grows
// to fit a wider annotation. The legacy spelling none also forbids overhang.
func RubyOverhangExpand(baseW, annotW float64, overhang string) float64 {
	trimmed := strings.TrimSpace(overhang)
	if trimmed == "" || strings.EqualFold(trimmed, RubyOverhangAuto) {
		return 0
	}

	if annotW > baseW {
		return annotW - baseW
	}

	return 0
}

// RubyColumnWidth returns the inline size one separate ruby column advances:
// the base plus overhang growth, sized to the annotation when a destitute
// orphan annotation has no base at all.
func RubyColumnWidth(baseW, annotW float64, overhang string) float64 {
	columnW := baseW + RubyOverhangExpand(baseW, annotW, overhang)
	if columnW <= 0 && annotW > 0 {
		return annotW
	}

	return columnW
}

// RubyLineBoxGrowth returns how much taller (in points) the line box grows
// for one stacked annotation: the annotation height for over and under (the
// line box reserves room above or below the base), and zero for
// inter-character side placement.
func RubyLineBoxGrowth(baseH, annotH float64, position string) float64 {
	_ = baseH

	if RubyPositionIsInterCharacter(position) {
		return 0
	}

	if annotH < 0 {
		return 0
	}

	return annotH
}

// RubyMergeSegmentWidth returns the total inline size of one ruby segment
// in points. Separate sizes each column to its widest member and sums them.
// Merge concatenates all annotations into one span, so the segment fits the
// wider of the whole base run and the whole annotation run. Auto renders as
// separate when every annotation fits its base and as merge otherwise.
func RubyMergeSegmentWidth(baseWs, annotWs []float64, merge string) float64 {
	switch {
	case strings.EqualFold(strings.TrimSpace(merge), RubyMergeMerge):
		return RubyMergedSpanWidth(baseWs, annotWs)
	case strings.EqualFold(strings.TrimSpace(merge), RubyMergeAuto):
		if RubyAnnotationsFitBases(baseWs, annotWs) {
			return RubySeparateSegmentWidth(baseWs, annotWs)
		}

		return RubyMergedSpanWidth(baseWs, annotWs)
	default:
		return RubySeparateSegmentWidth(baseWs, annotWs)
	}
}

// RubySeparateSegmentWidth sums per-column maxima.
func RubySeparateSegmentWidth(baseWs, annotWs []float64) float64 {
	total := 0.0
	count := len(baseWs)

	if len(annotWs) < count {
		count = len(annotWs)
	}

	for idx := range count {
		if annotWs[idx] > baseWs[idx] {
			total += annotWs[idx]
		} else {
			total += baseWs[idx]
		}
	}

	return total
}

// RubyMergedSpanWidth fits the wider of the summed base and annotation runs.
func RubyMergedSpanWidth(baseWs, annotWs []float64) float64 {
	baseTotal, annotTotal := 0.0, 0.0

	for _, w := range baseWs {
		baseTotal += w
	}

	for _, w := range annotWs {
		annotTotal += w
	}

	if annotTotal > baseTotal {
		return annotTotal
	}

	return baseTotal
}

// RubyAnnotationsFitBases reports whether every annotation fits its base.
func RubyAnnotationsFitBases(baseWs, annotWs []float64) bool {
	count := len(baseWs)
	if len(annotWs) < count {
		count = len(annotWs)
	}

	for idx := range count {
		if annotWs[idx] > baseWs[idx] {
			return false
		}
	}

	return true
}

// rubySegment is one base run plus the annotation run that stacks over it.
type rubySegment struct {
	base  []*html.Node
	annot []*html.Node
}

// rubyMeasured is one segment collected into inline items with content
// widths in scaled points.
type rubyMeasured struct {
	baseItems  []inlineItem
	annotItems []inlineItem
	baseW      float64
	annotW     float64
}

func isRubyAnnotNode(node *html.Node) bool {
	if node == nil || node.Type != html.ElementNode {
		return false
	}

	return node.Name == rubyRTName || node.Name == rubyRTCName
}

// isRubySkippedNode reports direct <ruby> children that never become items:
// rp fallback parentheses plus inter-element whitespace. Whitespace inside
// rb or rt survives because it is collected through its own element.
func isRubySkippedNode(node *html.Node) bool {
	if node == nil {
		return true
	}

	if node.Type == html.ElementNode {
		return node.Name == rubyRPName
	}

	if node.Type == html.TextNode {
		return strings.TrimSpace(node.Text) == ""
	}

	return true
}

// rubySegments pairs each annotation run with the base run before it. A base
// run after an annotation starts a new segment; an annotation with no base
// opens an empty-base segment. Returns nil when no segment carries annotation
// text, so the caller keeps the legacy flat path byte for byte.
func rubySegments(node *html.Node) []rubySegment {
	if node == nil {
		return nil
	}

	var segments []rubySegment

	current := -1

	for _, child := range node.Children {
		if isRubySkippedNode(child) {
			continue
		}

		current = appendRubyChild(&segments, current, child)
	}

	hasAnnot := false

	for _, segment := range segments {
		if len(segment.annot) > 0 {
			hasAnnot = true

			break
		}
	}

	if !hasAnnot {
		return nil
	}

	return segments
}

func appendRubyChild(segments *[]rubySegment, current int, child *html.Node) int {
	if isRubyAnnotNode(child) {
		if current < 0 {
			*segments = append(*segments, rubySegment{base: nil, annot: nil})
			current = len(*segments) - 1
		}

		(*segments)[current].annot = append((*segments)[current].annot, child)

		return current
	}

	if current < 0 || len((*segments)[current].annot) > 0 {
		*segments = append(*segments, rubySegment{base: nil, annot: nil})
		current = len(*segments) - 1
	}

	(*segments)[current].base = append((*segments)[current].base, child)

	return current
}

// collectRubyElement lays out one <ruby> element at collect time: base runs
// stay inline while each annotation run stacks above (or below for
// ruby-position:under) at half size. Annotation items pull back over their
// base with negative leading margins, so the pair advances one column width
// instead of two run widths. Inter-character annotations paint inline at
// half size after the base instead of beside it (documented approximation,
// matching upstream ruby.go). rp fallback text is dropped when annotations
// exist; with no annotation the legacy flat span path runs unchanged.
func (e *engine) collectRubyElement(node *html.Node, sty ResolvedStyle, out *[]inlineItem) {
	segments := rubySegments(node)
	if len(segments) == 0 {
		e.collectInlineSpan(node, sty, out)

		return
	}

	measured := make([]rubyMeasured, 0, len(segments))

	for _, segment := range segments {
		measured = append(measured, e.measureRubySegment(segment))
	}

	if rubyMerges(measured, &sty) {
		e.appendMergedRuby(measured, &sty, out)

		return
	}

	for idx := range measured {
		e.appendSeparateRuby(&measured[idx], &sty, out)
	}
}

func (e *engine) measureRubySegment(segment rubySegment) rubyMeasured {
	var measured rubyMeasured

	for _, child := range segment.base {
		e.collectInlineNode(child, &measured.baseItems)
	}

	for _, child := range segment.annot {
		e.collectInlineNode(child, &measured.annotItems)
	}

	measured.annotItems = e.scaleRubyAnnotItems(measured.annotItems)
	measured.baseW = rubyItemsWidth(measured.baseItems)
	measured.annotW = rubyItemsWidth(measured.annotItems)

	return measured
}

// rubyItemsWidth sums content widths in scaled points. Item margins stay
// out: the overlay math assigns the annotation margins.
func rubyItemsWidth(items []inlineItem) float64 {
	total := 0.0

	for idx := range items {
		total += items[idx].w
	}

	return total
}

// scaleRubyAnnotItems clones each annotation text item at half font size and
// re-measures it. Clones stay transient: they live only in this inline
// formatting context and never enter the interned style store. Non-text
// items (breaks, replaced content) pass through untouched.
func (e *engine) scaleRubyAnnotItems(items []inlineItem) []inlineItem {
	for idx := range items {
		item := &items[idx]
		if item.style == nil || item.text == "" || item.img || item.blockBox != nil || item.forceBreak {
			continue
		}

		scaled := *item.style
		scaled.FontSize *= RubyAnnotationScale

		if scaled.LineHeight > 0 {
			scaled.LineHeight *= RubyAnnotationScale
		}

		item.style = &scaled
		item.w = e.measureTextFace(item.text, &scaled)

		if item.chrome {
			item.w += e.inlineChromeLeft(&scaled) + e.inlineChromeRight(&scaled)
		}

		item.h = lineHeightOf(&scaled) * e.scale
		item.noSplit = true
	}

	return items
}

// rubyMerges reports whether a <ruby> lays out as one group segment.
// ruby-merge:merge always merges; auto merges when any annotation overflows
// its base; separate never merges.
func rubyMerges(measured []rubyMeasured, sty *ResolvedStyle) bool {
	baseWs := make([]float64, 0, len(measured))
	annotWs := make([]float64, 0, len(measured))

	for idx := range measured {
		baseWs = append(baseWs, measured[idx].baseW)
		annotWs = append(annotWs, measured[idx].annotW)
	}

	merge := RubyMergeUsed(sty)
	// Keep the width helper wired to the layout path even on the separate
	// branch, matching upstream ruby.go.
	_ = RubyMergeSegmentWidth(baseWs, annotWs, merge)

	return merge == RubyMergeMerge ||
		(merge == RubyMergeAuto && !RubyAnnotationsFitBases(baseWs, annotWs))
}

func (e *engine) appendSeparateRuby(measured *rubyMeasured, sty *ResolvedStyle, out *[]inlineItem) {
	*out = append(*out, measured.baseItems...)

	if len(measured.annotItems) == 0 {
		return
	}

	position := rubySegmentPosition(measured, sty)
	if RubyPositionIsInterCharacter(position) {
		*out = append(*out, measured.annotItems...)

		return
	}

	columnW := RubyColumnWidth(measured.baseW, measured.annotW, RubyOverhangUsed(sty))
	offset := RubyAlignOffset(measured.baseW, measured.annotW, RubyAlignUsed(sty))
	e.stampRubyAnnot(measured.annotItems, measured.baseW, measured.annotW, columnW, offset, position)
	*out = append(*out, measured.annotItems...)
}

func (e *engine) appendMergedRuby(measured []rubyMeasured, sty *ResolvedStyle, out *[]inlineItem) {
	baseW, annotW := 0.0, 0.0
	baseWs := make([]float64, 0, len(measured))
	annotWs := make([]float64, 0, len(measured))

	var annotItems []inlineItem

	for idx := range measured {
		*out = append(*out, measured[idx].baseItems...)
		annotItems = append(annotItems, measured[idx].annotItems...)
		baseW += measured[idx].baseW
		annotW += measured[idx].annotW
		baseWs = append(baseWs, measured[idx].baseW)
		annotWs = append(annotWs, measured[idx].annotW)
	}

	if len(annotItems) == 0 {
		return
	}

	position := RubyPositionUsed(sty)
	if RubyPositionIsInterCharacter(position) {
		*out = append(*out, annotItems...)

		return
	}

	mergedW := RubyMergeSegmentWidth(baseWs, annotWs, RubyMergeUsed(sty))
	if grown := baseW + RubyOverhangExpand(baseW, annotW, RubyOverhangUsed(sty)); grown > mergedW {
		mergedW = grown
	}

	offset := RubyAlignOffset(baseW, annotW, RubyAlignUsed(sty))
	e.stampRubyAnnot(annotItems, baseW, annotW, mergedW, offset, position)
	*out = append(*out, annotItems...)
}

// rubySegmentPosition reads the annotation position for one segment from its
// first annotation item style, so an rt-level ruby-position wins while an
// unset rt inherits the container through CustomProps.
func rubySegmentPosition(measured *rubyMeasured, sty *ResolvedStyle) string {
	for idx := range measured.annotItems {
		if measured.annotItems[idx].style != nil {
			return RubyPositionUsed(measured.annotItems[idx].style)
		}
	}

	return RubyPositionUsed(sty)
}

// stampRubyAnnot marks annotation items stacked and assigns the overlay
// margins: the first item pulls back over the base plus the align offset,
// the last pads the column remainder. The pair then advances columnW in
// total. The stack stamp rides on each item style CustomProps map, cloned
// on write so a shared interned map is never mutated; this runs once per
// annotation run at collect time.
func (e *engine) stampRubyAnnot(
	items []inlineItem, baseW, annotW, columnW, offset float64, position string,
) {
	_ = e

	under := RubyPositionIsUnder(position)
	items[0].marginL += -baseW + offset
	items[len(items)-1].marginR += columnW - offset - annotW

	for idx := range items {
		stampRubyAnnotStyle(items[idx].style, under)
	}
}

func stampRubyAnnotStyle(style *ResolvedStyle, under bool) {
	if style == nil {
		return
	}

	props := make(map[string]string, len(style.CustomProps)+rubyAnnotStampKeyCount)
	for key, value := range style.CustomProps {
		props[key] = value
	}

	props[rubyAnnotCustomKey] = rubyAnnotStampValue

	if under {
		props[rubyAnnotUnderKey] = rubyAnnotUnderValue
	} else {
		props[rubyAnnotUnderKey] = rubyAnnotOverValue
	}

	style.CustomProps = props
}

// rubyAnnotStamp reports whether an item style carries the collect-time
// annotation stamp, and whether it stacks under the base. The inline owner
// reads this in lineMetrics (grow the line box by the annotation height on
// the under or over side) and in emitLineItems (shift the baseline).
func rubyAnnotStamp(style *ResolvedStyle) (bool, bool) {
	if style == nil || style.CustomProps == nil {
		return false, false
	}

	return style.CustomProps[rubyAnnotCustomKey] == rubyAnnotStampValue,
		style.CustomProps[rubyAnnotUnderKey] == rubyAnnotUnderValue
}

// rubyAnnotBaseline returns the baseline an annotation paints on: the top of
// the line box for over or alternate, the bottom for under. Containers stack
// with no gap (see RubyAnnotationStackOffset); the line box reserves the
// annotation height in lineMetrics, so top or bottom placement lands
// adjacent to the base.
func (e *engine) rubyAnnotBaseline(item *inlineItem, lineY, lineH float64) float64 {
	_, under := rubyAnnotStamp(item.style)
	ascent, descent := e.inlineFontMetrics(item.text, item.style)

	if ascent+descent <= 0 && item.style != nil {
		size := item.style.FontSize * e.scale
		ascent = size * fallbackAscentRatio
		descent = size * fallbackDescentRatio
	}

	if under {
		return lineY + lineH - descent
	}

	return lineY + ascent
}
