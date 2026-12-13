package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

// Row gap rules (CSS Gaps 1 draft, phase 102.5.16-102.5.42): row-rule and
// its longhands, plus the rule* shorthands that set the row axis.
//
// Integrator wiring (landed): style.go carries flat row-rule fields,
// validCascadeValue routes the 27 row-rule and rule* names to
// ValidPrintGapRuleCascadeValue, expandShorthandDeclaration routes the
// shorthands through ExpandPrintGapRuleDeclaration, applyRowRuleProps
// (below) is the styleGroups adapter reached from the multicol group,
// and layoutStandardGrid calls paintGridGapRules (grid_rule_inset.go)
// after emitGridBoxes. That shared entry paints the inter-row rules
// through paintGridRowRules below, adds the visibility around/all
// content-edge lines and the grid column rules, and applies the
// rule-overlap ordering.
//
// Upstream Blinkless at 12057074894d already does all three steps:
// style_gap_rules.go (store, expand, validate) and gap_rules.go
// (gapRuleSegments at line 216, paintGridGapRules at line 410, junction
// and span derivation at lines 554-744). The segment algorithm, inset
// copy rules, and flanked/span tests here follow that implementation,
// flattened to plain values so the proposed style fields stay
// strings and floats.

// Property names of the row-rule and rule* families, plus the keyword
// values the validators and painters compare against.
const (
	printGapRowRuleProp           = "row-rule"
	printGapRuleProp              = "rule"
	printGapRowRuleWidthProp      = "row-rule-width"
	printGapRuleWidthProp         = "rule-width"
	printGapRowRuleStyleProp      = "row-rule-style"
	printGapRuleStyleProp         = "rule-style"
	printGapRowRuleColorProp      = "row-rule-color"
	printGapRuleColorProp         = "rule-color"
	printGapRowRuleBreakProp      = "row-rule-break"
	printGapRuleBreakProp         = "rule-break"
	printGapRowRuleVisibilityProp = "row-rule-visibility-items"
	printGapRuleVisibilityProp    = "rule-visibility-items"
	printGapRuleOverlapProp       = "rule-overlap"

	printGapColumnRuleProp      = "column-rule"
	printGapColumnRuleWidthProp = "column-rule-width"
	printGapColumnRuleStyleProp = "column-rule-style"
	printGapColumnRuleColorProp = "column-rule-color"
	printGapColumnRuleBreakProp = "column-rule-break"
	printGapColumnRuleInsetProp = "column-rule-inset"

	printGapRowRuleInsetProp              = "row-rule-inset"
	printGapRuleInsetProp                 = "rule-inset"
	printGapRowRuleInsetStartProp         = "row-rule-inset-start"
	printGapRowRuleInsetEndProp           = "row-rule-inset-end"
	printGapRuleInsetStartProp            = "rule-inset-start"
	printGapRuleInsetEndProp              = "rule-inset-end"
	printGapRowRuleInsetCapProp           = "row-rule-inset-cap"
	printGapRowRuleInsetJunctionProp      = "row-rule-inset-junction"
	printGapRuleInsetCapProp              = "rule-inset-cap"
	printGapRuleInsetJunctionProp         = "rule-inset-junction"
	printGapRowRuleInsetCapStartProp      = "row-rule-inset-cap-start"
	printGapRowRuleInsetCapEndProp        = "row-rule-inset-cap-end"
	printGapRowRuleInsetJunctionStartProp = "row-rule-inset-junction-start"
	printGapRowRuleInsetJunctionEndProp   = "row-rule-inset-junction-end"

	printGapRowOverColumn     = "row-over-column"
	printGapColumnOverRow     = "column-over-row"
	printGapBreakIntersection = "intersection"
	printGapVisibilityAround  = "around"
	printGapVisibilityBetween = "between"

	printGapRowAxis    = "row"
	printGapColumnAxis = "column"

	printGapRuleFontSize = 16
)

// zeroPrintGapRuleInset is the initial inset value.
func zeroPrintGapRuleInset() PrintGapRuleInset {
	return PrintGapRuleInset{Value: 0, Percent: false, OverlapJoin: false}
}

// PrintGapRuleInset is one parsed <inset-value>. Percent holds a
// percentage number, OverlapJoin marks the overlap-join keyword, and
// otherwise Value is a length in points (negative lengths are legal
// offsets). The zero value is the initial inset.
type PrintGapRuleInset struct {
	Value       float64
	Percent     bool
	OverlapJoin bool
}

// PrintGapRuleInsets is the four inset values that apply to one
// decorated axis.
type PrintGapRuleInsets struct {
	CapStart      PrintGapRuleInset
	CapEnd        PrintGapRuleInset
	JunctionStart PrintGapRuleInset
	JunctionEnd   PrintGapRuleInset
}

// PrintRowRuleState is the flat row-rule store: one width, style, and
// color (the first item of each upstream list, which is the item the
// upstream painter uses), the break and visibility keywords, the
// rule-overlap keyword, and the four insets. It mirrors the fields
// proposed for ResolvedStyle so the integrator can move the apply
// logic onto the style without changing semantics.
type PrintRowRuleState struct {
	Width      float64
	Style      string
	Color      [3]float64
	ColorSet   bool
	Break      string
	Visibility string
	Overlap    string
	CapStart   PrintGapRuleInset
	CapEnd     PrintGapRuleInset

	JunctionStart PrintGapRuleInset
	JunctionEnd   PrintGapRuleInset
}

// DefaultPrintRowRuleState returns the initial row-rule values: medium
// width, none style, current color, normal break and visibility, and
// row-over-column overlap (the upstream painter paints columns first
// unless rule-overlap says column-over-row).
func DefaultPrintRowRuleState(current [3]float64) PrintRowRuleState {
	return PrintRowRuleState{
		Width:         borderWidth(mediumKeyword, 0),
		Style:         cssDisplayNone,
		Color:         current,
		ColorSet:      false,
		Break:         contentNormal,
		Visibility:    contentNormal,
		Overlap:       printGapRowOverColumn,
		CapStart:      zeroPrintGapRuleInset(),
		CapEnd:        zeroPrintGapRuleInset(),
		JunctionStart: zeroPrintGapRuleInset(),
		JunctionEnd:   zeroPrintGapRuleInset(),
	}
}

// Insets returns the four insets of the state.
func (s PrintRowRuleState) Insets() PrintGapRuleInsets {
	return PrintGapRuleInsets{
		CapStart:      s.CapStart,
		CapEnd:        s.CapEnd,
		JunctionStart: s.JunctionStart,
		JunctionEnd:   s.JunctionEnd,
	}
}

// Paints reports whether the state would paint a stroke: a style other
// than none with a positive width.
func (s PrintRowRuleState) Paints() bool {
	return s.Style != "" && s.Style != cssDisplayNone && s.Width > 0
}

// ParsePrintGapRuleInset parses one <inset-value>: overlap-join, a
// percentage number, or a length. auto, inherit, and initial are not
// inset values. A value that does not parse returns ok false so the
// caller keeps the inset already stored.
func ParsePrintGapRuleInset(raw string, fsize float64) (PrintGapRuleInset, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return zeroPrintGapRuleInset(), false
	}

	if strings.EqualFold(trimmed, "overlap-join") {
		return PrintGapRuleInset{Value: 0, Percent: false, OverlapJoin: true}, true
	}

	if percent, unit, ok := css.ParseLength(trimmed); ok && unit == "%" {
		return PrintGapRuleInset{Value: percent, Percent: true, OverlapJoin: false}, true
	}

	if strings.EqualFold(trimmed, overflowAuto) || strings.EqualFold(trimmed, inheritKeyword) ||
		strings.EqualFold(trimmed, cssKeywordInitial) {
		return zeroPrintGapRuleInset(), false
	}

	length, ok := lengthBox(trimmed, fsize, 0, overflowAuto)
	if !ok {
		return zeroPrintGapRuleInset(), false
	}

	return PrintGapRuleInset{Value: length, Percent: false, OverlapJoin: false}, true
}

func printGapRuleInsetTokenAccepted(token string) bool {
	_, ok := ParsePrintGapRuleInset(token, 0)

	return ok
}

func printGapRuleWidthToken(token string, fsize float64) (float64, bool) {
	if strings.EqualFold(token, overflowAuto) {
		return borderWidth(mediumKeyword, fsize), true
	}

	if _, unit, ok := css.ParseLength(token); ok && unit == "%" {
		return 0, false
	}

	width, ok := parseOutlineWidth(token, fsize)

	return width, ok && width >= 0
}

func printGapRuleStyleToken(token string) (string, bool) {
	if strings.EqualFold(token, overflowAuto) {
		return cssDisplayNone, true
	}

	return parseOutlineStyle(token)
}

func printGapRuleColorToken(token string, current [3]float64) ([3]float64, bool) {
	if strings.EqualFold(token, overflowAuto) {
		return current, true
	}

	return parseUsedColor(token, current)
}

// printGapRuleTokenList reports whether every space-separated token of
// value (parentheses stay inside one token) is accepted, and at least
// one token is present.
func printGapRuleTokenList(value string, accept func(string) bool) bool {
	seen := false

	for start := 0; ; {
		token, next, ok := nextSpaceToken(value, start)
		if !ok {
			break
		}

		if !accept(token) {
			return false
		}

		seen = true
		start = next
	}

	return seen
}

func printGapRuleKeyword(value string, keywords ...string) (string, bool) {
	lowered := strings.ToLower(strings.TrimSpace(value))
	for _, keyword := range keywords {
		if lowered == keyword {
			return lowered, true
		}
	}

	return "", false
}

// printGapRuleShorthandAccepted reports whether value is one
// gap-rule: at most one width, one style, and one color token, each
// token classified, and at least one token present.
func printGapRuleShorthandAccepted(value string) bool {
	seenWidth, seenStyle, seenColor := false, false, false
	seen := false

	for start := 0; ; {
		token, next, ok := nextSpaceToken(value, start)
		if !ok {
			break
		}

		seen = true

		switch {
		case printGapRuleClassifyShorthandToken(token, &seenWidth, &seenStyle, &seenColor):
		default:
			return false
		}

		start = next
	}

	return seen
}

func printGapRuleClassifyShorthandToken(
	token string, seenWidth, seenStyle, seenColor *bool,
) bool {
	if _, ok := printGapRuleStyleToken(token); ok {
		if *seenStyle {
			return false
		}

		*seenStyle = true

		return true
	}

	if _, ok := printGapRuleWidthToken(token, printGapRuleFontSize); ok {
		if *seenWidth {
			return false
		}

		*seenWidth = true

		return true
	}

	if _, ok := printGapRuleColorToken(token, [3]float64{}); ok {
		if *seenColor {
			return false
		}

		*seenColor = true

		return true
	}

	return false
}

func printGapRuleInsetPairAccepted(value string) bool {
	fields := strings.Fields(value)
	if len(fields) == 0 || len(fields) > two {
		return false
	}

	for _, field := range fields {
		if !printGapRuleInsetTokenAccepted(field) {
			return false
		}
	}

	return true
}

func printGapRuleInsetAccepted(value string) bool {
	capPart, junctionPart, hasJunction := strings.Cut(value, "/")
	if strings.Contains(junctionPart, "/") {
		return false
	}

	if !printGapRuleInsetPairAccepted(capPart) {
		return false
	}

	return !hasJunction || printGapRuleInsetPairAccepted(junctionPart)
}

// ValidPrintGapRuleCascadeValue is the cascade gate for the 27
// row-rule and rule* names (phase 102.5.16-102.5.42). It returns false
// for a malformed value so the declaration cannot win and an earlier
// valid value stays in force. var() and CSS-wide keywords pass
// through, matching the other family gates. Names outside this family
// (including every column-rule* longhand, owned by the column family)
// pass through unchanged.
// validPrintGapRuleListValue validates the width, style, and color
// list longhands. handled is false outside those names.
func validPrintGapRuleListValue(prop, value string) (bool, bool) {
	switch prop {
	case printGapRowRuleWidthProp, printGapRuleWidthProp:
		return true, printGapRuleTokenList(value, func(token string) bool {
			_, ok := printGapRuleWidthToken(token, printGapRuleFontSize)

			return ok
		})
	case printGapRowRuleStyleProp, printGapRuleStyleProp:
		return true, printGapRuleTokenList(value, func(token string) bool {
			_, ok := printGapRuleStyleToken(token)

			return ok
		})
	case printGapRowRuleColorProp, printGapRuleColorProp:
		return true, printGapRuleTokenList(value, func(token string) bool {
			_, ok := printGapRuleColorToken(token, [3]float64{})

			return ok
		})
	default:
		return false, false
	}
}

// validPrintGapRuleKeywordValue validates the break, visibility, and
// overlap keyword longhands.
func validPrintGapRuleKeywordValue(prop, value string) (bool, bool) {
	switch prop {
	case printGapRowRuleBreakProp, printGapRuleBreakProp:
		_, ok := printGapRuleKeyword(value, cssDisplayNone, contentNormal, printGapBreakIntersection)

		return true, ok
	case printGapRowRuleVisibilityProp, printGapRuleVisibilityProp:
		_, ok := printGapRuleKeyword(
			value, allProperty, printGapVisibilityAround, printGapVisibilityBetween, contentNormal,
		)

		return true, ok
	case printGapRuleOverlapProp:
		_, ok := printGapRuleKeyword(value, printGapRowOverColumn, printGapColumnOverRow)

		return true, ok
	default:
		return false, false
	}
}

// validPrintGapRuleInsetValue validates the inset longhands and
// shorthands of this family.
func validPrintGapRuleInsetValue(prop, value string) (bool, bool) {
	switch prop {
	case printGapRowRuleInsetCapStartProp, printGapRowRuleInsetCapEndProp,
		printGapRowRuleInsetJunctionStartProp, printGapRowRuleInsetJunctionEndProp,
		printGapRowRuleInsetStartProp, printGapRowRuleInsetEndProp,
		printGapRuleInsetStartProp, printGapRuleInsetEndProp:
		return true, printGapRuleTokenList(value, printGapRuleInsetTokenAccepted) &&
			len(strings.Fields(value)) == 1
	case printGapRowRuleInsetCapProp, printGapRowRuleInsetJunctionProp,
		printGapRuleInsetCapProp, printGapRuleInsetJunctionProp:
		return true, printGapRuleInsetPairAccepted(value)
	case printGapRowRuleInsetProp, printGapRuleInsetProp:
		return true, printGapRuleInsetAccepted(value)
	default:
		return false, false
	}
}

func ValidPrintGapRuleCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	if strings.TrimSpace(value) == "" {
		return false
	}

	switch prop {
	case printGapRowRuleProp, printGapRuleProp:
		return printGapRuleShorthandAccepted(value)
	default:
		if handled, valid := validPrintGapRuleListValue(prop, value); handled {
			return valid
		}

		if handled, valid := validPrintGapRuleKeywordValue(prop, value); handled {
			return valid
		}

		if handled, valid := validPrintGapRuleInsetValue(prop, value); handled {
			return valid
		}

		return true
	}
}

// applyPrintRowRuleInsetSidesProp handles the single-side inset names.
// handled is false outside those names.
func applyPrintRowRuleInsetSidesProp(state *PrintRowRuleState, prop, value string, fsize float64) bool {
	switch prop {
	case printGapRowRuleInsetCapStartProp:
		applyPrintGapRuleInsetSide(value, fsize, &state.CapStart)
	case printGapRowRuleInsetCapEndProp:
		applyPrintGapRuleInsetSide(value, fsize, &state.CapEnd)
	case printGapRowRuleInsetJunctionStartProp:
		applyPrintGapRuleInsetSide(value, fsize, &state.JunctionStart)
	case printGapRowRuleInsetJunctionEndProp:
		applyPrintGapRuleInsetSide(value, fsize, &state.JunctionEnd)
	case printGapRowRuleInsetStartProp, printGapRuleInsetStartProp:
		applyPrintGapRuleInsetSides(state, value, fsize, true)
	case printGapRowRuleInsetEndProp, printGapRuleInsetEndProp:
		applyPrintGapRuleInsetSides(state, value, fsize, false)
	default:
		return false
	}

	return true
}

// applyPrintRowRuleInsetPairsProp handles the pair and full inset
// shorthand names.
func applyPrintRowRuleInsetPairsProp(state *PrintRowRuleState, prop, value string, fsize float64) bool {
	switch prop {
	case printGapRowRuleInsetCapProp, printGapRuleInsetCapProp:
		applyPrintGapRuleInsetPair(value, fsize, &state.CapStart, &state.CapEnd)
	case printGapRowRuleInsetJunctionProp, printGapRuleInsetJunctionProp:
		applyPrintGapRuleInsetPair(value, fsize, &state.JunctionStart, &state.JunctionEnd)
	case printGapRowRuleInsetProp, printGapRuleInsetProp:
		applyPrintGapRuleInsetFull(state, value, fsize)
	default:
		return false
	}

	return true
}

// ApplyPrintRowRuleValue stores one row-rule or rule* declaration in
// state. The rule* names set the row half here; the column half is the
// column family's fields. It returns true for every owned name, even
// when the value is malformed: a malformed value parses fully before
// any field moves, so the earlier valid winner stays intact.
// applyPrintRowRuleShorthandProp handles the row-rule and rule
// shorthand names.
func applyPrintRowRuleShorthandProp(
	state *PrintRowRuleState, prop, value string, fsize float64, current [3]float64,
) bool {
	if prop != printGapRowRuleProp && prop != printGapRuleProp {
		return false
	}

	if !printGapRuleShorthandAccepted(value) {
		return true
	}

	width, ruleStyle, color, ok := parseRuleShorthand(value, fsize, current)
	if !ok {
		return true
	}

	state.Width = width
	state.Style = ruleStyle
	state.Color = color
	state.ColorSet = true

	return true
}

// applyPrintRowRuleCoreValue handles the width, style, and color list
// names. handled is false outside those names.
func applyPrintRowRuleCoreValue(
	state *PrintRowRuleState, prop, value string, fsize float64, current [3]float64,
) bool {
	switch prop {
	case printGapRowRuleWidthProp, printGapRuleWidthProp:
		if width, ok := printGapRuleFirstWidth(value, fsize); ok {
			state.Width = width
		}
	case printGapRowRuleStyleProp, printGapRuleStyleProp:
		if ruleStyle, ok := printGapRuleFirstStyle(value); ok {
			state.Style = ruleStyle
		}
	case printGapRowRuleColorProp, printGapRuleColorProp:
		if color, ok := printGapRuleFirstColor(value, current); ok {
			state.Color = color
			state.ColorSet = true
		}
	default:
		return false
	}

	return true
}

// applyPrintRowRuleKeywordValue handles the break, visibility, and
// overlap keyword names.
func applyPrintRowRuleKeywordValue(state *PrintRowRuleState, prop, value string) bool {
	switch prop {
	case printGapRowRuleBreakProp, printGapRuleBreakProp:
		if keyword, ok := printGapRuleKeyword(
			value, cssDisplayNone, contentNormal, printGapBreakIntersection,
		); ok {
			state.Break = keyword
		}
	case printGapRowRuleVisibilityProp, printGapRuleVisibilityProp:
		if keyword, ok := printGapRuleKeyword(
			value, allProperty, printGapVisibilityAround, printGapVisibilityBetween, contentNormal,
		); ok {
			state.Visibility = keyword
		}
	case printGapRuleOverlapProp:
		if keyword, ok := printGapRuleKeyword(value, printGapRowOverColumn, printGapColumnOverRow); ok {
			state.Overlap = keyword
		}
	default:
		return false
	}

	return true
}

func ApplyPrintRowRuleValue(
	state *PrintRowRuleState, prop, value string, fsize float64, current [3]float64,
) bool {
	if applyPrintRowRuleShorthandProp(state, prop, value, fsize, current) {
		return true
	}

	if applyPrintRowRuleCoreValue(state, prop, value, fsize, current) {
		return true
	}

	if applyPrintRowRuleKeywordValue(state, prop, value) {
		return true
	}

	if applyPrintRowRuleInsetSidesProp(state, prop, value, fsize) {
		return true
	}

	if applyPrintRowRuleInsetPairsProp(state, prop, value, fsize) {
		return true
	}

	return false
}

func printGapRuleFirstWidth(value string, fsize float64) (float64, bool) {
	var first float64

	seen := false
	tokenListOK := printGapRuleTokenList(value, func(token string) bool {
		width, parsed := printGapRuleWidthToken(token, fsize)
		if !parsed {
			return false
		}

		if !seen {
			first, seen = width, true
		}

		return true
	})

	return first, tokenListOK && seen
}

func printGapRuleFirstStyle(value string) (string, bool) {
	var first string

	seen := false
	tokenListOK := printGapRuleTokenList(value, func(token string) bool {
		ruleStyle, parsed := printGapRuleStyleToken(token)
		if !parsed {
			return false
		}

		if !seen {
			first, seen = ruleStyle, true
		}

		return true
	})

	return first, tokenListOK && seen
}

func printGapRuleFirstColor(value string, current [3]float64) ([3]float64, bool) {
	var first [3]float64

	seen := false
	tokenListOK := printGapRuleTokenList(value, func(token string) bool {
		color, parsed := printGapRuleColorToken(token, current)
		if !parsed {
			return false
		}

		if !seen {
			first, seen = color, true
		}

		return true
	})

	return first, tokenListOK && seen
}

func applyPrintGapRuleInsetSide(
	value string, fsize float64, dest *PrintGapRuleInset,
) {
	if inset, ok := ParsePrintGapRuleInset(value, fsize); ok {
		*dest = inset
	}
}

func applyPrintGapRuleInsetSides(state *PrintRowRuleState, value string, fsize float64, start bool) {
	inset, ok := ParsePrintGapRuleInset(value, fsize)
	if !ok {
		return
	}

	if start {
		state.CapStart = inset
		state.JunctionStart = inset
	} else {
		state.CapEnd = inset
		state.JunctionEnd = inset
	}
}

func printGapRuleInsetPairValues(value string, fsize float64) (PrintGapRuleInset, PrintGapRuleInset, bool) {
	fields := strings.Fields(value)
	if len(fields) == 0 || len(fields) > two {
		return zeroPrintGapRuleInset(), zeroPrintGapRuleInset(), false
	}

	start, parsedOK := ParsePrintGapRuleInset(fields[0], fsize)
	if !parsedOK {
		return zeroPrintGapRuleInset(), zeroPrintGapRuleInset(), false
	}

	end := start

	if len(fields) == two {
		if end, parsedOK = ParsePrintGapRuleInset(fields[1], fsize); !parsedOK {
			return zeroPrintGapRuleInset(), zeroPrintGapRuleInset(), false
		}
	}

	return start, end, true
}

func applyPrintGapRuleInsetPair(
	value string, fsize float64,
	startDest, endDest *PrintGapRuleInset,
) {
	start, end, ok := printGapRuleInsetPairValues(value, fsize)
	if !ok {
		return
	}

	*startDest = start
	*endDest = end
}

func applyPrintGapRuleInsetFull(state *PrintRowRuleState, value string, fsize float64) {
	capPart, junctionPart, hasJunction := strings.Cut(value, "/")
	capStart, capEnd, ok := printGapRuleInsetPairValues(capPart, fsize)

	if !ok {
		return
	}

	junctionValue := capPart
	if hasJunction {
		junctionValue = junctionPart
	}

	junctionStart, junctionEnd, junctionOK := printGapRuleInsetPairValues(junctionValue, fsize)
	if !junctionOK {
		return
	}

	state.CapStart = capStart
	state.CapEnd = capEnd
	state.JunctionStart = junctionStart
	state.JunctionEnd = junctionEnd
}

// PrintGapRuleDecl is one expanded declaration. The integrator maps it
// to logicalPropDecl at the cascade dispatch.
type PrintGapRuleDecl struct {
	Prop string
	Val  string
}

// ExpandPrintGapRuleDeclaration expands the row shorthands and the
// rule* names into longhands so each part competes by source order.
// Omitted shorthand pieces reset to the initials (medium, none,
// currentColor). An unreadable value returns ok false. Expansion is
// cascade-time work only, like the other expanders; it never runs per
// cell.
// expandPrintGapRuleLonghandDeclaration duplicates one rule-*
// longhand onto its column and row forms.
func expandPrintGapRuleLonghandDeclaration(prop, value string) ([]PrintGapRuleDecl, bool) {
	switch prop {
	case printGapRuleWidthProp:
		return duplicatePrintGapLonghand(
			value, printGapColumnRuleWidthProp, printGapRowRuleWidthProp, validPrintGapRuleWidthList,
		)
	case printGapRuleStyleProp:
		return duplicatePrintGapLonghand(
			value, printGapColumnRuleStyleProp, printGapRowRuleStyleProp, validPrintGapRuleStyleList,
		)
	case printGapRuleColorProp:
		return duplicatePrintGapLonghand(
			value, printGapColumnRuleColorProp, printGapRowRuleColorProp, validPrintGapRuleColorList,
		)
	default:
		return duplicatePrintGapLonghand(
			value, printGapColumnRuleBreakProp, printGapRowRuleBreakProp, validPrintGapRuleBreakValue,
		)
	}
}

// expandPrintGapRulePairDeclaration expands the inset pair and full
// inset shorthands.
func expandPrintGapRulePairDeclaration(prop, value string) ([]PrintGapRuleDecl, bool) {
	switch prop {
	case printGapRowRuleInsetCapProp:
		return expandPrintGapInsetPair(value, printGapRowRuleInsetCapStartProp, printGapRowRuleInsetCapEndProp)
	case printGapRowRuleInsetJunctionProp:
		return expandPrintGapInsetPair(
			value, printGapRowRuleInsetJunctionStartProp, printGapRowRuleInsetJunctionEndProp,
		)
	case printGapRuleInsetCapProp:
		return expandPrintBothAxisPair(value, "-rule-inset-cap-start", "-rule-inset-cap-end")
	case printGapRuleInsetJunctionProp:
		return expandPrintBothAxisPair(
			value, "-rule-inset-junction-start", "-rule-inset-junction-end",
		)
	case printGapRowRuleInsetProp:
		return expandPrintPrefixedInset(value, printGapRowRuleInsetProp)
	default:
		return expandPrintBothAxisInset(value)
	}
}

// expandPrintGapRuleInsetDeclaration expands every inset name of this
// family: single-side names here, pair and full names in the pair
// helper.
func expandPrintGapRuleInsetDeclaration(prop, value string) ([]PrintGapRuleDecl, bool) {
	switch prop {
	case printGapRowRuleInsetStartProp:
		return expandPrintInsetSide(value, printGapRowRuleInsetProp, "start")
	case printGapRowRuleInsetEndProp:
		return expandPrintInsetSide(value, printGapRowRuleInsetProp, "end")
	case printGapRuleInsetStartProp:
		return expandPrintInsetSide(value, namedFlowKeywordBoth, "start")
	case printGapRuleInsetEndProp:
		return expandPrintInsetSide(value, namedFlowKeywordBoth, "end")
	default:
		return expandPrintGapRulePairDeclaration(prop, value)
	}
}

func ExpandPrintGapRuleDeclaration(prop, value string) ([]PrintGapRuleDecl, bool) {
	switch prop {
	case printGapRowRuleProp:
		return expandPrintRowRuleShorthand(value)
	case printGapRuleProp:
		if !printGapRuleShorthandAccepted(value) {
			return nil, false
		}

		return []PrintGapRuleDecl{
			{Prop: printGapColumnRuleProp, Val: value},
			{Prop: printGapRowRuleProp, Val: value},
		}, true
	case printGapRuleWidthProp, printGapRuleStyleProp, printGapRuleColorProp, printGapRuleBreakProp:
		return expandPrintGapRuleLonghandDeclaration(prop, value)
	case printGapRuleVisibilityProp:
		if !ValidPrintGapRuleCascadeValue(prop, value) {
			return nil, false
		}

		return []PrintGapRuleDecl{
			{Prop: printGapRowRuleVisibilityProp, Val: strings.TrimSpace(value)},
		}, true
	case printGapRowRuleInsetCapProp, printGapRowRuleInsetJunctionProp,
		printGapRuleInsetCapProp, printGapRuleInsetJunctionProp,
		printGapRowRuleInsetProp, printGapRuleInsetProp,
		printGapRowRuleInsetStartProp, printGapRowRuleInsetEndProp,
		printGapRuleInsetStartProp, printGapRuleInsetEndProp:
		return expandPrintGapRuleInsetDeclaration(prop, value)
	default:
		return nil, false
	}
}

func validPrintGapRuleWidthList(value string) bool {
	return ValidPrintGapRuleCascadeValue(printGapRowRuleWidthProp, value)
}

func validPrintGapRuleStyleList(value string) bool {
	return ValidPrintGapRuleCascadeValue(printGapRowRuleStyleProp, value)
}

func validPrintGapRuleColorList(value string) bool {
	return ValidPrintGapRuleCascadeValue(printGapRowRuleColorProp, value)
}

func validPrintGapRuleBreakValue(value string) bool {
	return ValidPrintGapRuleCascadeValue(printGapRowRuleBreakProp, value)
}

func duplicatePrintGapLonghand(
	value string, columnProp, rowProp string, accept func(string) bool,
) ([]PrintGapRuleDecl, bool) {
	if !accept(value) {
		return nil, false
	}

	return []PrintGapRuleDecl{
		{Prop: columnProp, Val: value},
		{Prop: rowProp, Val: value},
	}, true
}

func expandPrintRowRuleShorthand(value string) ([]PrintGapRuleDecl, bool) {
	if !printGapRuleShorthandAccepted(value) {
		return nil, false
	}

	width, ruleStyle, color := mediumKeyword, cssDisplayNone, "currentColor"

	for start := 0; ; {
		token, next, ok := nextSpaceToken(value, start)
		if !ok {
			break
		}

		switch {
		case isPrintGapRuleStyleToken(token):
			ruleStyle = token
		case isPrintGapRuleWidthToken(token):
			width = token
		default:
			color = token
		}

		start = next
	}

	return []PrintGapRuleDecl{
		{Prop: printGapRowRuleWidthProp, Val: width},
		{Prop: printGapRowRuleStyleProp, Val: ruleStyle},
		{Prop: printGapRowRuleColorProp, Val: color},
	}, true
}

func isPrintGapRuleStyleToken(token string) bool {
	_, ok := printGapRuleStyleToken(token)

	return ok
}

func isPrintGapRuleWidthToken(token string) bool {
	_, ok := printGapRuleWidthToken(token, printGapRuleFontSize)

	return ok
}

func expandPrintGapInsetPair(value, startProp, endProp string) ([]PrintGapRuleDecl, bool) {
	fields := strings.Fields(value)
	if len(fields) == 0 || len(fields) > two {
		return nil, false
	}

	for _, field := range fields {
		if !printGapRuleInsetTokenAccepted(field) {
			return nil, false
		}
	}

	end := fields[0]
	if len(fields) == two {
		end = fields[1]
	}

	return []PrintGapRuleDecl{
		{Prop: startProp, Val: fields[0]},
		{Prop: endProp, Val: end},
	}, true
}

func expandPrintBothAxisPair(value, startSuffix, endSuffix string) ([]PrintGapRuleDecl, bool) {
	row, ok := expandPrintGapInsetPair(value, printGapRowAxis+startSuffix, printGapRowAxis+endSuffix)
	if !ok {
		return nil, false
	}

	column, columnOK := expandPrintGapInsetPair(value, printGapColumnAxis+startSuffix, printGapColumnAxis+endSuffix)
	if !columnOK {
		return nil, false
	}

	return append(row, column...), true
}

func expandPrintPrefixedInset(value, prefix string) ([]PrintGapRuleDecl, bool) {
	capPart, junctionPart, hasJunction := strings.Cut(value, "/")
	capDecls, parsed := expandPrintGapInsetPair(capPart, prefix+"-cap-start", prefix+"-cap-end")

	if !parsed {
		return nil, false
	}

	junctionValue := capPart
	if hasJunction {
		junctionValue = junctionPart
	}

	junction, junctionOK := expandPrintGapInsetPair(
		junctionValue, prefix+"-junction-start", prefix+"-junction-end",
	)
	if !junctionOK {
		return nil, false
	}

	return append(capDecls, junction...), true
}

func expandPrintBothAxisInset(value string) ([]PrintGapRuleDecl, bool) {
	row, ok := expandPrintPrefixedInset(value, printGapRowRuleInsetProp)
	if !ok {
		return nil, false
	}

	column, columnOK := expandPrintPrefixedInset(value, printGapColumnRuleInsetProp)
	if !columnOK {
		return nil, false
	}

	return append(row, column...), true
}

func expandPrintInsetSide(value, axes, side string) ([]PrintGapRuleDecl, bool) {
	if len(strings.Fields(value)) != 1 || !printGapRuleInsetTokenAccepted(value) {
		return nil, false
	}

	trimmed := strings.TrimSpace(value)

	var decls []PrintGapRuleDecl

	add := func(axis string) {
		decls = append(decls,
			PrintGapRuleDecl{Prop: axis + "-rule-inset-cap-" + side, Val: trimmed},
			PrintGapRuleDecl{Prop: axis + "-rule-inset-junction-" + side, Val: trimmed},
		)
	}

	if axes == namedFlowKeywordBoth || axes == printGapRowRuleInsetProp {
		add(printGapRowAxis)
	}

	if axes == namedFlowKeywordBoth {
		add(printGapColumnAxis)
	}

	return decls, true
}

// PrintGapRuleJunction is one crossing-gap interval along a decorated
// row gap.
type PrintGapRuleJunction struct {
	Start, End float64
	CrossSize  float64
	Flanked    bool
}

// PrintGapRuleSpan is one child item interval covering the decorated
// row gap.
type PrintGapRuleSpan struct {
	Start, End float64
}

// PrintGapRuleSegment is one painted piece of a row rule, in the same
// coordinate space as the bounds passed to the segment functions.
type PrintGapRuleSegment struct {
	Start, End float64
}

// PrintGapRuleCell is the placement of one grid item. It mirrors the
// unexported gridCell fields the junctions and spans derivation reads,
// in plain values so tests can build placements directly. The paint
// hook converts []gridCell once per grid container.
type PrintGapRuleCell struct {
	Row, Col         int
	RowSpan, ColSpan int
}

// gridGapPaints reports whether a grid gap paints under a
// rule-visibility-items value: all and normal (the grid initial)
// always paint, around when either adjacent track is occupied,
// between only when both are. Outer content edges are not gaps
// and never reach this filter (css-gaps-1 section 3.4).
func gridGapPaints(vis string, before, after bool) bool {
	switch strings.ToLower(strings.TrimSpace(vis)) {
	case allProperty, initialLetterNormal, "":
		return true
	case "around":
		return before || after
	default:
		return before && after
	}
}

// gridOccupiedTracks reports which row (or column) tracks hold any
// placed cell, span-aware and bounds-guarded.
func gridOccupiedTracks(cells []PrintGapRuleCell, tracks int, rowAxis bool) []bool {
	occupied := make([]bool, tracks)

	for _, cell := range cells {
		start, span := cell.Col, cell.ColSpan
		if rowAxis {
			start, span = cell.Row, cell.RowSpan
		}

		for track := start; track < start+span && track < tracks; track++ {
			if track >= 0 {
				occupied[track] = true
			}
		}
	}

	return occupied
}

// PrintGapRuleColumnPaintedLast reports the crossing priority from
// rule-overlap: column-over-row paints the column rule last, so it
// wins at junctions. Every other value (including the initial
// row-over-column) paints the row rule last.
func PrintGapRuleColumnPaintedLast(overlap string) bool {
	return overlap == printGapColumnOverRow
}

// PrintRowRuleCenter returns the centerline y of a row gap that starts
// at gapTop and is gap tall.
func PrintRowRuleCenter(gapTop, gap float64) float64 {
	return gapTop + gap*0.5
}

type printGapRuleEndpoint struct {
	pos       float64
	start     bool
	junction  bool
	crossSize float64
}

func printGapRuleEndpointAt(
	boundsStart, boundsEnd float64, junctions []PrintGapRuleJunction, idx int,
) printGapRuleEndpoint {
	count := len(junctions)

	switch {
	case idx == 0:
		return printGapRuleEndpoint{pos: boundsStart, start: true, junction: false, crossSize: 0}
	case idx == 2*count+1:
		return printGapRuleEndpoint{pos: boundsEnd, start: false, junction: false, crossSize: 0}
	case idx%2 == 1:
		junction := junctions[(idx-1)/2]

		return printGapRuleEndpoint{
			pos: junction.Start, start: false, junction: true, crossSize: junction.CrossSize,
		}
	default:
		junction := junctions[idx/2-1]

		return printGapRuleEndpoint{
			pos: junction.End, start: true, junction: true, crossSize: junction.CrossSize,
		}
	}
}

func printGapRuleDiscontiguous(spans []PrintGapRuleSpan, start, end float64) bool {
	for _, span := range spans {
		if span.Start < end && span.End > start {
			return true
		}
	}

	return false
}

func printGapRuleFlanked(junctions []PrintGapRuleJunction, start, end float64) bool {
	for _, junction := range junctions {
		if start < junction.Start && junction.End < end && !junction.Flanked {
			return false
		}
	}

	return true
}

func printGapRuleInsetOffset(
	insets PrintGapRuleInsets, endpoint printGapRuleEndpoint, isStart bool,
	crossRuleW, scale float64,
) float64 {
	inset := insets.CapStart
	if !isStart {
		inset = insets.CapEnd
	}

	if endpoint.junction {
		if isStart {
			inset = insets.JunctionStart
		} else {
			inset = insets.JunctionEnd
		}
	}

	switch {
	case inset.OverlapJoin:
		if !endpoint.junction {
			return 0
		}

		return -(endpoint.crossSize/2 + crossRuleW/2)
	case inset.Percent:
		if !endpoint.junction {
			return 0
		}

		return endpoint.crossSize * inset.Value / oneHundred
	default:
		return inset.Value * scale
	}
}

func printGapRuleOffsetSegment(
	insets PrintGapRuleInsets, first, last printGapRuleEndpoint, crossRuleW, scale float64,
) PrintGapRuleSegment {
	return PrintGapRuleSegment{
		Start: first.pos + printGapRuleInsetOffset(insets, first, true, crossRuleW, scale),
		End:   last.pos - printGapRuleInsetOffset(insets, last, false, crossRuleW, scale),
	}
}

// ForEachPrintGapRuleSegment computes the painted segments of one row
// rule (css-gaps-1: determine gap decoration segments) and calls emit
// for each, in order. Endpoints run from boundsStart to boundsEnd with
// an end endpoint entering and a start endpoint exiting each junction.
// A candidate pair is dropped when its band intersects a span (a child
// covering the row gap); pairs merge while the merged candidate stays
// clear of spans and, for break intersection, stays flanked by spanning
// items at every junction strictly between its endpoints. break none
// paints one segment across the whole bounds.
//
// Segments are the raw offset pairs: a segment whose End is not past
// its Start paints nothing, and the caller skips it, as the upstream
// emitter does. Length insets scale by scale (the engine scalePt
// factor); junction positions, cross sizes, and crossRuleW are already
// in the bounds coordinate space. The walk is index arithmetic over
// the existing junctions and spans slices: it allocates nothing.
func ForEachPrintGapRuleSegment(
	boundsStart, boundsEnd float64, insets PrintGapRuleInsets, brk string,
	junctions []PrintGapRuleJunction, spans []PrintGapRuleSpan,
	crossRuleW, scale float64, emit func(PrintGapRuleSegment),
) {
	if emit == nil {
		return
	}

	total := two + two*len(junctions)
	if total < two {
		return
	}

	if brk == cssDisplayNone {
		first := printGapRuleEndpointAt(boundsStart, boundsEnd, junctions, 0)
		last := printGapRuleEndpointAt(boundsStart, boundsEnd, junctions, total-1)
		emit(printGapRuleOffsetSegment(insets, first, last, crossRuleW, scale))

		return
	}

	for idx := 0; idx+1 < total; {
		first := printGapRuleEndpointAt(boundsStart, boundsEnd, junctions, idx)
		last := printGapRuleEndpointAt(boundsStart, boundsEnd, junctions, idx+1)
		next := idx + two

		if printGapRuleDiscontiguous(spans, first.pos, last.pos) {
			idx = next

			continue
		}

		for next+1 < total {
			candidate := printGapRuleEndpointAt(boundsStart, boundsEnd, junctions, next+1)
			if printGapRuleDiscontiguous(spans, first.pos, candidate.pos) {
				break
			}

			if brk == printGapBreakIntersection && !printGapRuleFlanked(junctions, first.pos, candidate.pos) {
				break
			}

			last = candidate
			next += two
		}

		emit(printGapRuleOffsetSegment(insets, first, last, crossRuleW, scale))

		idx = next
	}
}

// PrintGapRuleSegments is ForEachPrintGapRuleSegment collected into a
// slice. The slice is the only allocation; the computation itself
// allocates nothing.
func PrintGapRuleSegments(
	boundsStart, boundsEnd float64, insets PrintGapRuleInsets, brk string,
	junctions []PrintGapRuleJunction, spans []PrintGapRuleSpan,
	crossRuleW, scale float64,
) []PrintGapRuleSegment {
	var segments []PrintGapRuleSegment

	ForEachPrintGapRuleSegment(
		boundsStart, boundsEnd, insets, brk, junctions, spans, crossRuleW, scale,
		func(segment PrintGapRuleSegment) {
			segments = append(segments, segment)
		},
	)

	return segments
}

// PrintGridRowGapJunctions lists the junctions of the row gap between
// grid rows gapIndex and gapIndex+1. A column gap forms a junction
// when it appears in either adjacent row: no child in that row spans
// across the column gap. It reads placement only and mirrors the
// upstream derivation.
func PrintGridRowGapJunctions(
	cells []PrintGapRuleCell, cols []float64, columnGap, contentX float64, gapIndex int,
) []PrintGapRuleJunction {
	if columnGap <= 0 || len(cols) < 2 {
		return nil
	}

	var junctions []PrintGapRuleJunction

	cursor := contentX

	for index := range len(cols) - 1 {
		cursor += cols[index]
		start := cursor
		end := cursor + columnGap
		cursor += columnGap

		if printGridColumnGapVisibleInRow(cells, index, gapIndex) ||
			printGridColumnGapVisibleInRow(cells, index, gapIndex+1) {
			junctions = append(junctions, PrintGapRuleJunction{
				Start:     start,
				End:       end,
				CrossSize: columnGap,
				Flanked:   printGridColumnGapFlanked(cells, index, gapIndex),
			})
		}
	}

	return junctions
}

func printGridColumnGapVisibleInRow(cells []PrintGapRuleCell, columnGapIndex, rowIndex int) bool {
	for _, cell := range cells {
		if cell.Row <= rowIndex && cell.Row+cell.RowSpan-1 >= rowIndex &&
			cell.Col <= columnGapIndex && cell.Col+cell.ColSpan-1 >= columnGapIndex+1 {
			return false
		}
	}

	return true
}

func printGridColumnGapFlanked(cells []PrintGapRuleCell, columnGapIndex, rowIndex int) bool {
	above := false
	below := false

	for _, cell := range cells {
		if cell.Col > columnGapIndex || cell.Col+cell.ColSpan-1 < columnGapIndex+1 {
			continue
		}

		if cell.Row <= rowIndex && rowIndex <= cell.Row+cell.RowSpan-1 {
			above = true
		}

		if cell.Row <= rowIndex+1 && rowIndex+1 <= cell.Row+cell.RowSpan-1 {
			below = true
		}
	}

	return above && below
}

// PrintGridRowGapSpans lists the children that cover the row gap
// between rows gapIndex and gapIndex+1: children whose row range
// includes both rows.
func PrintGridRowGapSpans(
	cells []PrintGapRuleCell, cols []float64, columnGap, contentX float64, gapIndex int,
) []PrintGapRuleSpan {
	spans := make([]PrintGapRuleSpan, 0, len(cells))

	for _, cell := range cells {
		if cell.Row > gapIndex || cell.Row+cell.RowSpan-1 < gapIndex+1 {
			continue
		}

		start := printGridColumnTrackStart(contentX, cols, columnGap, cell.Col)
		last := cell.Col + cell.ColSpan - 1
		end := printGridColumnTrackStart(contentX, cols, columnGap, last) + cols[last]

		spans = append(spans, PrintGapRuleSpan{Start: start, End: end})
	}

	if len(spans) == 0 {
		return nil
	}

	return spans
}

// rowRuleStateOf reads the flat row-rule fields off a resolved style.
// An unset color reads as the style's current color.
func rowRuleStateOf(style *ResolvedStyle) PrintRowRuleState {
	if style == nil {
		return DefaultPrintRowRuleState([3]float64{})
	}

	color := style.Color
	if style.RowRuleColorSet {
		color = style.RowRuleColor
	}

	return PrintRowRuleState{
		Width:      style.RowRuleWidth,
		Style:      style.RowRuleStyle,
		Color:      color,
		ColorSet:   style.RowRuleColorSet,
		Break:      style.RowRuleBreak,
		Visibility: style.RowRuleVisibilityItems,
		Overlap:    style.RuleOverlap,
		CapStart: PrintGapRuleInset{
			Value:       style.RowRuleInsetCapStartVal,
			Percent:     style.RowRuleInsetCapStartPct,
			OverlapJoin: style.RowRuleInsetCapStartJoin,
		},
		CapEnd: PrintGapRuleInset{
			Value:       style.RowRuleInsetCapEndVal,
			Percent:     style.RowRuleInsetCapEndPct,
			OverlapJoin: style.RowRuleInsetCapEndJoin,
		},
		JunctionStart: PrintGapRuleInset{
			Value:       style.RowRuleInsetJunctionStartVal,
			Percent:     style.RowRuleInsetJunctionStartPct,
			OverlapJoin: style.RowRuleInsetJunctionStartJoin,
		},
		JunctionEnd: PrintGapRuleInset{
			Value:       style.RowRuleInsetJunctionEndVal,
			Percent:     style.RowRuleInsetJunctionEndPct,
			OverlapJoin: style.RowRuleInsetJunctionEndJoin,
		},
	}
}

// storeRowRuleState writes a row-rule state back onto the flat fields.
func storeRowRuleState(style *ResolvedStyle, state PrintRowRuleState) {
	style.RowRuleWidth = state.Width
	style.RowRuleStyle = state.Style
	style.RowRuleColor = state.Color
	style.RowRuleColorSet = state.ColorSet
	style.RowRuleBreak = state.Break
	style.RowRuleVisibilityItems = state.Visibility
	style.RuleOverlap = state.Overlap
	style.RowRuleInsetCapStartVal, style.RowRuleInsetCapStartPct, style.RowRuleInsetCapStartJoin =
		state.CapStart.Value, state.CapStart.Percent, state.CapStart.OverlapJoin
	style.RowRuleInsetCapEndVal, style.RowRuleInsetCapEndPct, style.RowRuleInsetCapEndJoin =
		state.CapEnd.Value, state.CapEnd.Percent, state.CapEnd.OverlapJoin
	style.RowRuleInsetJunctionStartVal, style.RowRuleInsetJunctionStartPct, style.RowRuleInsetJunctionStartJoin =
		state.JunctionStart.Value, state.JunctionStart.Percent, state.JunctionStart.OverlapJoin
	style.RowRuleInsetJunctionEndVal, style.RowRuleInsetJunctionEndPct, style.RowRuleInsetJunctionEndJoin =
		state.JunctionEnd.Value, state.JunctionEnd.Percent, state.JunctionEnd.OverlapJoin
}

// applyRowRuleProps is the apply-pass adapter for the row-rule and rule*
// names, reached from the multicol group. The rule* names set the row
// half here; expansion has already duplicated them onto the column
// longhands for the column half.
func applyRowRuleProps(style *ResolvedStyle, prop, value string, fsize float64) bool {
	state := rowRuleStateOf(style)

	if !ApplyPrintRowRuleValue(&state, prop, value, fsize, style.Color) {
		return false
	}

	storeRowRuleState(style, state)

	return true
}

// paintGridRowRules paints the container's row rules centered in each
// inter-row gap of a standard grid, after the items are emitted. The
// placement conversion allocates once per painting container; grids
// without a painting row rule return before any work. This painter
// covers inter-row gaps only; the visibility around/all content-edge
// lines are painted by paintGridRowRules below.
// printGapRuleCells converts placed grid boxes to plain placements.
func printGapRuleCells(pboxes []gridPlacedBox) []PrintGapRuleCell {
	cells := make([]PrintGapRuleCell, len(pboxes))

	for idx := range pboxes {
		cells[idx] = PrintGapRuleCell{
			Row:     pboxes[idx].row,
			Col:     pboxes[idx].col,
			RowSpan: pboxes[idx].rowSpan,
			ColSpan: pboxes[idx].colSpan,
		}
	}

	return cells
}

// printGridContentBoundsEnd is the right content edge after the last
// column track and its preceding gaps.
func printGridContentBoundsEnd(contentX float64, cols []float64, columnGap float64) float64 {
	boundsEnd := contentX

	for idx, colW := range cols {
		if idx > 0 {
			boundsEnd += columnGap
		}

		boundsEnd += colW
	}

	return boundsEnd
}

// printGridRowRulePaintParams resolves the scaled rule width, the
// paint color, and the crossing column rule width. ok is false when
// the scaled width is not positive.
func (e *engine) printGridRowRulePaintParams(
	sty ResolvedStyle, state PrintRowRuleState,
) ([3]float64, float64, float64, bool) {
	ruleW := e.scalePt(state.Width)
	if ruleW <= 0 {
		return [3]float64{}, 0, 0, false
	}

	col := state.Color
	if !state.ColorSet {
		col = sty.Color
	}

	crossW := 0.0
	if sty.ColumnRuleStyle != "" && sty.ColumnRuleStyle != cssDisplayNone {
		crossW = e.scalePt(sty.ColumnRuleWidth)
	}

	return col, ruleW, crossW, true
}

func (e *engine) paintGridRowRules(
	sty ResolvedStyle, pboxes []gridPlacedBox, cols []float64,
	columnGap, rowGap, contentX, posY float64, rows, rowYs []float64,
) {
	if e == nil || e.noEmit || rowGap <= 0 || len(rows) < 2 {
		return
	}

	state := rowRuleStateOf(&sty)
	if !state.Paints() {
		return
	}

	col, ruleW, crossW, ok := e.printGridRowRulePaintParams(sty, state)
	if !ok {
		return
	}

	cells := printGapRuleCells(pboxes)
	occupiedRows := gridOccupiedTracks(cells, len(rows), true)
	boundsEnd := printGridContentBoundsEnd(contentX, cols, columnGap)

	for gapIndex := range len(rows) - 1 {
		if !gridGapPaints(state.Visibility, occupiedRows[gapIndex], occupiedRows[gapIndex+1]) {
			continue
		}

		gapTop := posY + rowYs[gapIndex] + rows[gapIndex]
		centerY := PrintRowRuleCenter(gapTop, rowGap)
		junctions := PrintGridRowGapJunctions(cells, cols, columnGap, contentX, gapIndex)
		spans := PrintGridRowGapSpans(cells, cols, columnGap, contentX, gapIndex)

		ForEachPrintGapRuleSegment(
			contentX, boundsEnd, state.Insets(), state.Break, junctions, spans, crossW, e.scale,
			func(segment PrintGapRuleSegment) {
				if segment.End <= segment.Start {
					return
				}

				e.emitBorderLine(segment.Start, centerY, segment.End-segment.Start, 0, ruleW, state.Style, col[0], col[1], col[2])
			},
		)
	}
}

func printGridColumnTrackStart(contentX float64, cols []float64, columnGap float64, col int) float64 {
	start := contentX

	for index := range col {
		start += cols[index] + columnGap
	}

	return start
}
