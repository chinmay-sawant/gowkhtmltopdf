package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

// Named flows and wrapping (phase 102.7, rows 102.7.1 to 102.7.12):
// box-snap, continue, copy-into, flow-from, flow-into, flow-tolerance,
// region-fragment, wrap-after, wrap-before, wrap-flow, wrap-inside and
// wrap-through.
//
// This file is the storage, validation and planning layer. The layout
// consumers live in flow_wrap_wire.go: the continue line clamp in the
// inline packer, the wrap-before / wrap-after line hooks and the
// wrap-inside glue in inline collection, exclusion placement for
// wrap-flow and the wrap-through bypass in block flow, the
// flow-tolerance read in masonry packing, and the named-flow
// begin/finish relocation for flow-into, flow-from and
// region-fragment in flowChildren. box-snap grid snapping lives in
// box_snap_apply.go and copy-into op cloning in copy_into_wire.go
// (both batch 8, past upstream storage-only status).
//
// Upstream Blinkless at 12057074894d (module
// github.com/chinmay-sawant/blinkless) already has real consumers for
// most of the family: named_flow.go (flow-into, flow-from,
// region-fragment), wrap_break.go plus inline_collect.go and
// flex_lines.go (wrap-before, wrap-after, wrap-inside), exclusion.go
// (wrap-flow, wrap-through), masonry_tolerance.go plus grid_masonry.go
// (flow-tolerance) and continue_clamp.go (continue). Two names are
// storage only upstream: box-snap lives in declared_fields.go and
// declared_draft.go with no consumer in draft_layout.go or elsewhere,
// and copy-into is stored in declared_fields.go and exported as named
// copies by frag_outline.go (CopiedFragments), which is an outline
// export, not a flow layout consumer. The grammars below follow the
// upstream parsers named_flow.go, wrap_break.go, exclusion.go,
// masonry_tolerance.go, continue_clamp.go, declared_draft.go and
// declared_frag.go, with two allocation differences: keyword matches use
// EqualFold and return interned constants instead of a lowered copy,
// and custom idents are returned as subslices of the declared value.
//
// Wiring that landed after this layer:
//  1. style.go carries the 12 named-flow fields on ResolvedStyle.
//  2. style_cascade.go routes the 12 names to
//     ValidNamedFlowCascadeValue, so a malformed later declaration
//     cannot win over an earlier valid one.
//  3. style_properties.go routes the 12 names to ApplyNamedFlowProps.
//  4. Layout consumers in flow_wrap_wire.go: a named-flow relocation
//     pass modelled on upstream named_flow.go, wrap-break hooks in
//     inline collection, exclusion sides in float placement, masonry
//     slack in grid placement, and the continue line clamp.
//     PlanNamedFlows below is the reference semantics for the fragment
//     order the relocation pass follows at op granularity.
//
// Allocation rules for this file: validators scan the value in place and
// store interned keywords or subslices, never a rebuilt string. The
// planner appends fragments to a caller owned slice and region space to
// a caller owned scratch slice, so a caller with spare capacity pays no
// heap cost per fragment. Nothing here runs in a pagination hot path.

// Property names owned by this file.
const (
	namedFlowBoxSnapProp        = "box-snap"
	namedFlowContinueProp       = "continue"
	namedFlowCopyIntoProp       = "copy-into"
	namedFlowFlowFromProp       = "flow-from"
	namedFlowFlowIntoProp       = "flow-into"
	namedFlowFlowToleranceProp  = "flow-tolerance"
	namedFlowRegionFragmentProp = "region-fragment"
	namedFlowWrapAfterProp      = "wrap-after"
	namedFlowWrapBeforeProp     = "wrap-before"
	namedFlowWrapFlowProp       = "wrap-flow"
	namedFlowWrapInsideProp     = "wrap-inside"
	namedFlowWrapThroughProp    = "wrap-through"
)

// Keyword constants. Parsers return these interned values for keyword
// input, so storing a keyword never allocates.
const (
	namedFlowKeywordNone         = "none"
	namedFlowKeywordBlockStart   = "block-start"
	namedFlowKeywordBlockEnd     = "block-end"
	namedFlowKeywordCenter       = "center"
	namedFlowKeywordBaseline     = "baseline"
	namedFlowKeywordLastBaseline = "last-baseline"
	namedFlowKeywordNormal       = "normal"
	namedFlowKeywordDiscard      = "discard"
	namedFlowKeywordCollapse     = "collapse"
	namedFlowKeywordWebkitLegacy = "-webkit-legacy"
	namedFlowKeywordInfinite     = "infinite"
	namedFlowKeywordBreak        = "break"
	namedFlowKeywordElement      = "element"
	namedFlowKeywordContent      = "content"
	namedFlowKeywordText         = "text"
	namedFlowKeywordLine         = "line"
	namedFlowKeywordAvoid        = "avoid"
	namedFlowKeywordAvoidLine    = "avoid-line"
	namedFlowKeywordFlex         = "flex"
	namedFlowKeywordAvoidFlex    = "avoid-flex"
	namedFlowKeywordBoth         = "both"
	namedFlowKeywordStart        = "start"
	namedFlowKeywordEnd          = "end"
	namedFlowKeywordMinimum      = "minimum"
	namedFlowKeywordMaximum      = "maximum"
	namedFlowKeywordClear        = "clear"
	namedFlowKeywordWrap         = "wrap"
	namedFlowKeywordAttrPrefix   = "attr("
	namedFlowKeywordDefault      = "default"
	namedFlowMaxCopyIntoEntries  = 8
	namedFlowMaxFlowIntoTokens   = 2
	namedFlowEpsilon             = 1e-9
)

// NamedFlowStyle is the proposed string only store for the 12 names.
// Empty means the initial value for every field except box-snap,
// continue, copy-into and flow-tolerance, whose parsers keep the
// canonical keyword ("none", "normal") so an explicit initial keyword
// stays visible in the store. FlowIntoKind is "element" or empty:
// content and none both store empty, matching the upstream boolean.
type NamedFlowStyle struct {
	BoxSnap        string
	Continue       string
	CopyInto       string
	FlowTolerance  string
	RegionFragment string
	WrapAfter      string
	WrapBefore     string
	WrapFlow       string
	WrapInside     string
	WrapThrough    string
	FlowInto       string
	FlowIntoKind   string
	FlowFrom       string
}

// namedFlowIsWide reports whether term is a CSS-wide keyword, compared
// without building a lowered copy.
func namedFlowIsWide(term string) bool {
	switch {
	case strings.EqualFold(term, "initial"), strings.EqualFold(term, "inherit"),
		strings.EqualFold(term, "unset"), strings.EqualFold(term, "revert"),
		strings.EqualFold(term, "revert-layer"):
		return true
	default:
		return false
	}
}

func namedFlowIsSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

// namedFlowTokens splits value into whitespace separated subslices
// stored in toks and returns the full token count, which may exceed
// len(toks). It never allocates.
func namedFlowTokens(value string, toks []string) int {
	count := 0
	idx := 0

	for idx < len(value) {
		for idx < len(value) && namedFlowIsSpace(value[idx]) {
			idx++
		}

		if idx >= len(value) {
			break
		}

		start := idx

		for idx < len(value) && !namedFlowIsSpace(value[idx]) {
			idx++
		}

		if count < len(toks) {
			toks[count] = value[start:idx]
		}

		count++
	}

	return count
}

// namedFlowIdentUsable reports whether ident is a flow custom ident:
// a valid CSS ident that is not none, default or a wide keyword,
// following upstream flowIdentUsable in named_flow.go.
func namedFlowIdentUsable(ident string) bool {
	if !css.IsIdentToken(ident) {
		return false
	}

	if strings.EqualFold(ident, namedFlowKeywordNone) ||
		strings.EqualFold(ident, namedFlowKeywordDefault) {
		return false
	}

	return !namedFlowIsWide(ident)
}

// ParseBoxSnapValue parses box-snap: none | block-start | block-end |
// center | baseline | last-baseline. A wide keyword parses to the
// empty reset sentinel. Upstream storage is declared_draft.go
// (normalizeDraftDeclared); upstream has no layout consumer for it.
func ParseBoxSnapValue(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		return "", false
	}

	if namedFlowIsWide(trimmed) {
		return "", true
	}

	switch {
	case strings.EqualFold(trimmed, namedFlowKeywordNone):
		return namedFlowKeywordNone, true
	case strings.EqualFold(trimmed, namedFlowKeywordBlockStart):
		return namedFlowKeywordBlockStart, true
	case strings.EqualFold(trimmed, namedFlowKeywordBlockEnd):
		return namedFlowKeywordBlockEnd, true
	case strings.EqualFold(trimmed, namedFlowKeywordCenter):
		return namedFlowKeywordCenter, true
	case strings.EqualFold(trimmed, namedFlowKeywordBaseline):
		return namedFlowKeywordBaseline, true
	case strings.EqualFold(trimmed, namedFlowKeywordLastBaseline):
		return namedFlowKeywordLastBaseline, true
	default:
		return "", false
	}
}

// ParseContinueValue parses continue: normal | discard | collapse |
// -webkit-legacy. A wide keyword parses to the empty reset sentinel.
// Upstream applyContinueProps in continue_clamp.go stores these tokens
// and clamps lines only for collapse, discard and the webkit legacy
// vertical box case.
func ParseContinueValue(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		return "", false
	}

	if namedFlowIsWide(trimmed) {
		return "", true
	}

	switch {
	case strings.EqualFold(trimmed, namedFlowKeywordNormal):
		return namedFlowKeywordNormal, true
	case strings.EqualFold(trimmed, namedFlowKeywordDiscard):
		return namedFlowKeywordDiscard, true
	case strings.EqualFold(trimmed, namedFlowKeywordCollapse):
		return namedFlowKeywordCollapse, true
	case strings.EqualFold(trimmed, namedFlowKeywordWebkitLegacy):
		return namedFlowKeywordWebkitLegacy, true
	default:
		return "", false
	}
}

// namedFlowCopyEntries scans a copy-into comma list into name and level
// subslices, at most namedFlowMaxCopyIntoEntries entries. Each entry is
// one custom ident and one level: element, content, text or
// attr(ident) with no space inside the parentheses. ok is false for an
// empty entry, a bad ident, a bad level or too many entries. The value
// must already be trimmed and must not be none or a wide keyword.
func namedFlowCopyEntries(value string, entries *[namedFlowMaxCopyIntoEntries][2]string) (int, bool) {
	count := 0
	rest := value

	for {
		item := rest
		more := false

		if comma := strings.IndexByte(rest, ','); comma >= 0 {
			item, rest, more = rest[:comma], rest[comma+1:], true
		}

		var toks [2]string

		if namedFlowTokens(item, toks[:]) != 2 || !namedFlowCopyNameUsable(toks[0]) ||
			!namedFlowCopyLevelOK(toks[1]) {
			return 0, false
		}

		if count >= len(entries) {
			return 0, false
		}

		entries[count] = toks
		count++

		if !more {
			break
		}
	}

	return count, count > 0
}

// namedFlowCopyNameUsable mirrors upstream isCSSIdent in
// declared_frag.go: a valid ident that is not none or wide.
func namedFlowCopyNameUsable(ident string) bool {
	if !css.IsIdentToken(ident) || strings.EqualFold(ident, namedFlowKeywordNone) {
		return false
	}

	return !namedFlowIsWide(ident)
}

func namedFlowCopyLevelOK(token string) bool {
	switch {
	case strings.EqualFold(token, namedFlowKeywordElement),
		strings.EqualFold(token, namedFlowKeywordContent),
		strings.EqualFold(token, namedFlowKeywordText):
		return true
	}

	prefix := len(namedFlowKeywordAttrPrefix)
	if len(token) <= prefix || token[len(token)-1] != ')' ||
		!strings.EqualFold(token[:prefix], namedFlowKeywordAttrPrefix) {
		return false
	}

	return namedFlowCopyNameUsable(token[prefix : len(token)-1])
}

// ParseCopyIntoValue parses copy-into: none | <ident> <level> [, ...]
// with at most 8 entries, following upstream normalizeCopyInto in
// declared_frag.go. The stored form is the trimmed declared value as a
// subslice; upstream rebuilds a joined canonical string, which this
// layer avoids for allocation reasons. A wide keyword parses to the
// empty reset sentinel.
func ParseCopyIntoValue(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		return "", false
	}

	if namedFlowIsWide(trimmed) {
		return "", true
	}

	if strings.EqualFold(trimmed, namedFlowKeywordNone) {
		return namedFlowKeywordNone, true
	}

	var entries [namedFlowMaxCopyIntoEntries][2]string

	if _, ok := namedFlowCopyEntries(trimmed, &entries); !ok {
		return "", false
	}

	return trimmed, true
}

// ParseFlowIntoValue parses flow-into: none | <custom-ident>
// [element | content]? following upstream parseFlowInto in
// named_flow.go. none and wide keywords parse to an empty ident that
// still reports ok. element reports true only for the element
// keyword; the second keyword defaults to content.
func ParseFlowIntoValue(value string) (string, bool, bool) {
	var toks [2]string

	count := namedFlowTokens(value, toks[:])
	if count == 0 || count > namedFlowMaxFlowIntoTokens {
		return "", false, false
	}

	if count == 1 && (namedFlowIsWide(toks[0]) ||
		strings.EqualFold(toks[0], namedFlowKeywordNone)) {
		return "", false, true
	}

	if !namedFlowIdentUsable(toks[0]) {
		return "", false, false
	}

	element, validKind := namedFlowIntoElement(count, toks[1])
	if !validKind {
		return "", false, false
	}

	return toks[0], element, true
}

func namedFlowIntoElement(count int, token string) (bool, bool) {
	if count != namedFlowMaxFlowIntoTokens {
		return false, true
	}

	switch {
	case strings.EqualFold(token, namedFlowKeywordElement):
		return true, true
	case strings.EqualFold(token, namedFlowKeywordContent):
		return false, true
	default:
		return false, false
	}
}

// ParseFlowFromValue parses the flow-from value none |
// <custom-ident>. none and wide keywords parse to an empty
// ident that still reports ok, following upstream parseFlowFrom in
// named_flow.go.
func ParseFlowFromValue(value string) (string, bool) {
	var toks [1]string

	count := namedFlowTokens(value, toks[:])
	if count != 1 {
		return "", false
	}

	if namedFlowIsWide(toks[0]) || strings.EqualFold(toks[0], namedFlowKeywordNone) {
		return "", true
	}

	if !namedFlowIdentUsable(toks[0]) {
		return "", false
	}

	return toks[0], true
}

// ParseRegionFragmentValue parses region-fragment: auto | break. auto
// and wide keywords store empty, following upstream
// parseRegionFragment in named_flow.go.
func ParseRegionFragmentValue(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		return "", false
	}

	if namedFlowIsWide(trimmed) || strings.EqualFold(trimmed, "auto") {
		return "", true
	}

	if strings.EqualFold(trimmed, namedFlowKeywordBreak) {
		return namedFlowKeywordBreak, true
	}

	return "", false
}

// ParseFlowToleranceValue parses flow-tolerance: normal |
// <length [0,inf]> | infinite, following upstream parseFlowTolerance
// in masonry_tolerance.go. normal and wide keywords store "normal" so
// an explicit initial value stays visible. A percentage is not a
// length here. The stored length is the trimmed declared token. Bare
// numbers are pixels: css.ParseLength defaults a unitless value to
// px, matching upstream ParseLength and the wired masonryToleranceOf
// resolution in flow_wrap_wire.go.
func ParseFlowToleranceValue(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		return "", false
	}

	if namedFlowIsWide(trimmed) || strings.EqualFold(trimmed, namedFlowKeywordNormal) {
		return namedFlowKeywordNormal, true
	}

	if strings.EqualFold(trimmed, namedFlowKeywordInfinite) {
		return namedFlowKeywordInfinite, true
	}

	length, unit, ok := css.ParseLength(trimmed)
	if !ok || length < 0 || unit == "%" {
		return "", false
	}

	return trimmed, true
}

// ParseWrapBreakValue parses the shared wrap-break grammar used by
// wrap-before and wrap-after: auto | line | avoid | avoid-line |
// flex | avoid-flex. auto and wide keywords store empty, following
// upstream parseWrapBreak in wrap_break.go.
func ParseWrapBreakValue(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		return "", false
	}

	if namedFlowIsWide(trimmed) || strings.EqualFold(trimmed, "auto") {
		return "", true
	}

	switch {
	case strings.EqualFold(trimmed, namedFlowKeywordLine):
		return namedFlowKeywordLine, true
	case strings.EqualFold(trimmed, namedFlowKeywordAvoid):
		return namedFlowKeywordAvoid, true
	case strings.EqualFold(trimmed, namedFlowKeywordAvoidLine):
		return namedFlowKeywordAvoidLine, true
	case strings.EqualFold(trimmed, namedFlowKeywordFlex):
		return namedFlowKeywordFlex, true
	case strings.EqualFold(trimmed, namedFlowKeywordAvoidFlex):
		return namedFlowKeywordAvoidFlex, true
	default:
		return "", false
	}
}

// ParseWrapFlowValue parses wrap-flow: auto | both | start | end |
// minimum | maximum | clear. auto and wide keywords store empty,
// following upstream parseWrapFlow in exclusion.go.
func ParseWrapFlowValue(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		return "", false
	}

	if namedFlowIsWide(trimmed) || strings.EqualFold(trimmed, "auto") {
		return "", true
	}

	return namedFlowWrapFlowKeyword(trimmed)
}

func namedFlowWrapFlowKeyword(trimmed string) (string, bool) {
	switch {
	case strings.EqualFold(trimmed, namedFlowKeywordBoth):
		return namedFlowKeywordBoth, true
	case strings.EqualFold(trimmed, namedFlowKeywordStart):
		return namedFlowKeywordStart, true
	case strings.EqualFold(trimmed, namedFlowKeywordEnd):
		return namedFlowKeywordEnd, true
	case strings.EqualFold(trimmed, namedFlowKeywordMinimum):
		return namedFlowKeywordMinimum, true
	case strings.EqualFold(trimmed, namedFlowKeywordMaximum):
		return namedFlowKeywordMaximum, true
	case strings.EqualFold(trimmed, namedFlowKeywordClear):
		return namedFlowKeywordClear, true
	default:
		return "", false
	}
}

// ParseWrapThroughValue parses wrap-through: wrap | none. wrap and
// wide keywords store empty, following upstream parseWrapThrough in
// exclusion.go.
func ParseWrapThroughValue(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		return "", false
	}

	if namedFlowIsWide(trimmed) || strings.EqualFold(trimmed, namedFlowKeywordWrap) {
		return "", true
	}

	if strings.EqualFold(trimmed, namedFlowKeywordNone) {
		return namedFlowKeywordNone, true
	}

	return "", false
}

// ValidNamedFlowCascadeValue is the cascade gate for the 12 names. Wire
// it into validCascadeValue (style_cascade.go): a false return rejects
// the declaration before it can win, so a malformed later value
// preserves the earlier valid winner. var() values and CSS-wide
// keywords pass, matching the other family gates. Unknown properties
// also pass.
func ValidNamedFlowCascadeValue(prop, value string) bool {
	if matched, valid := validNamedFlowCascadePrimary(prop, value); matched {
		return valid
	}

	if matched, valid := validNamedFlowCascadeSecondary(prop, value); matched {
		return valid
	}

	if matched, valid := validNamedFlowCascadeWrap(prop, value); matched {
		return valid
	}

	return true
}

func namedFlowCascadeValid(ok bool, value string) bool {
	return ok || containsVarFunc(value)
}

func validNamedFlowCascadePrimary(prop, value string) (bool, bool) {
	switch prop {
	case namedFlowBoxSnapProp:
		_, ok := ParseBoxSnapValue(value)

		return true, namedFlowCascadeValid(ok, value)
	case namedFlowContinueProp:
		_, ok := ParseContinueValue(value)

		return true, namedFlowCascadeValid(ok, value)
	case namedFlowCopyIntoProp:
		_, ok := ParseCopyIntoValue(value)

		return true, namedFlowCascadeValid(ok, value)
	case namedFlowFlowFromProp:
		_, ok := ParseFlowFromValue(value)

		return true, namedFlowCascadeValid(ok, value)
	default:
		return false, false
	}
}

func validNamedFlowCascadeSecondary(prop, value string) (bool, bool) {
	switch prop {
	case namedFlowFlowIntoProp:
		_, _, ok := ParseFlowIntoValue(value)

		return true, namedFlowCascadeValid(ok, value)
	case namedFlowFlowToleranceProp:
		_, ok := ParseFlowToleranceValue(value)

		return true, namedFlowCascadeValid(ok, value)
	case namedFlowRegionFragmentProp:
		_, ok := ParseRegionFragmentValue(value)

		return true, namedFlowCascadeValid(ok, value)
	case namedFlowWrapAfterProp, namedFlowWrapBeforeProp, namedFlowWrapInsideProp:
		_, ok := ParseWrapBreakValue(value)

		return true, namedFlowCascadeValid(ok, value)
	default:
		return false, false
	}
}

func validNamedFlowCascadeWrap(prop, value string) (bool, bool) {
	switch prop {
	case namedFlowWrapFlowProp:
		_, ok := ParseWrapFlowValue(value)

		return true, namedFlowCascadeValid(ok, value)
	case namedFlowWrapThroughProp:
		_, ok := ParseWrapThroughValue(value)

		return true, namedFlowCascadeValid(ok, value)
	default:
		return false, false
	}
}

// ApplyNamedFlowProps stores one of the 12 properties into store and
// reports whether the property is owned here. A malformed value stores
// nothing, so the previous declaration stays. A wide keyword stores
// the parser reset sentinel. A nil store still validates and drops the
// value, for callers that probe before the style fields land. Wire it
// into the apply dispatch in style_properties.go once the fields in
// step 1 of the header exist. wrap-inside shares the wrap-break
// grammar here, matching upstream wrap_break.go; only its avoid values
// have a consumer upstream.
// applyNamedFlowProps adapts the store-based dispatch to the
// style-group signature used by the integrator registration.
func applyNamedFlowProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	store := NamedFlowStyle{
		BoxSnap: style.BoxSnap, Continue: style.Continue, CopyInto: style.CopyInto,
		FlowFrom: style.FlowFrom, FlowInto: style.FlowInto, FlowIntoKind: style.FlowIntoKind,
		FlowTolerance: style.FlowTolerance, RegionFragment: style.RegionFragment,
		WrapAfter: style.WrapAfter, WrapBefore: style.WrapBefore, WrapFlow: style.WrapFlow,
		WrapInside: style.WrapInside, WrapThrough: style.WrapThrough,
	}

	if !ApplyNamedFlowProps(&store, prop, value) {
		return false
	}

	style.BoxSnap, style.Continue, style.CopyInto = store.BoxSnap, store.Continue, store.CopyInto
	style.FlowFrom, style.FlowInto, style.FlowIntoKind = store.FlowFrom, store.FlowInto, store.FlowIntoKind
	style.FlowTolerance, style.RegionFragment = store.FlowTolerance, store.RegionFragment
	style.WrapAfter, style.WrapBefore, style.WrapFlow = store.WrapAfter, store.WrapBefore, store.WrapFlow
	style.WrapInside, style.WrapThrough = store.WrapInside, store.WrapThrough

	return true
}

func ApplyNamedFlowProps(store *NamedFlowStyle, prop, value string) bool {
	if applyNamedFlowPropsPrimary(store, prop, value) {
		return true
	}

	return applyNamedFlowPropsSecondary(store, prop, value)
}

func applyNamedFlowPropsPrimary(store *NamedFlowStyle, prop, value string) bool {
	switch prop {
	case namedFlowBoxSnapProp:
		return applyStringNamedFlow(
			store, ParseBoxSnapValue, value,
			func(target *NamedFlowStyle, used string) { target.BoxSnap = used },
		)
	case namedFlowContinueProp:
		return applyStringNamedFlow(
			store, ParseContinueValue, value,
			func(target *NamedFlowStyle, used string) { target.Continue = used },
		)
	case namedFlowCopyIntoProp:
		return applyStringNamedFlow(
			store, ParseCopyIntoValue, value,
			func(target *NamedFlowStyle, used string) { target.CopyInto = used },
		)
	case namedFlowFlowFromProp:
		return applyStringNamedFlow(
			store, ParseFlowFromValue, value,
			func(target *NamedFlowStyle, used string) { target.FlowFrom = used },
		)
	case namedFlowFlowIntoProp:
		return applyFlowIntoNamedFlow(store, value)
	default:
		return false
	}
}

func applyNamedFlowPropsSecondary(store *NamedFlowStyle, prop, value string) bool {
	switch prop {
	case namedFlowFlowToleranceProp:
		return applyStringNamedFlow(
			store, ParseFlowToleranceValue, value,
			func(target *NamedFlowStyle, used string) { target.FlowTolerance = used },
		)
	case namedFlowRegionFragmentProp:
		return applyStringNamedFlow(
			store, ParseRegionFragmentValue, value,
			func(target *NamedFlowStyle, used string) { target.RegionFragment = used },
		)
	case namedFlowWrapAfterProp:
		return applyStringNamedFlow(
			store, ParseWrapBreakValue, value,
			func(target *NamedFlowStyle, used string) { target.WrapAfter = used },
		)
	case namedFlowWrapBeforeProp:
		return applyStringNamedFlow(
			store, ParseWrapBreakValue, value,
			func(target *NamedFlowStyle, used string) { target.WrapBefore = used },
		)
	case namedFlowWrapInsideProp:
		return applyStringNamedFlow(
			store, ParseWrapBreakValue, value,
			func(target *NamedFlowStyle, used string) { target.WrapInside = used },
		)
	case namedFlowWrapFlowProp:
		return applyStringNamedFlow(
			store, ParseWrapFlowValue, value,
			func(target *NamedFlowStyle, used string) { target.WrapFlow = used },
		)
	case namedFlowWrapThroughProp:
		return applyStringNamedFlow(
			store, ParseWrapThroughValue, value,
			func(target *NamedFlowStyle, used string) { target.WrapThrough = used },
		)
	default:
		return false
	}
}

func applyStringNamedFlow(
	store *NamedFlowStyle,
	parseNamedFlow func(string) (string, bool),
	value string,
	assignNamedFlow func(*NamedFlowStyle, string),
) bool {
	used, ok := parseNamedFlow(value)

	if !ok {
		return true
	}

	if store != nil {
		assignNamedFlow(store, used)
	}

	return true
}

func applyFlowIntoNamedFlow(store *NamedFlowStyle, value string) bool {
	ident, element, ok := ParseFlowIntoValue(value)

	if !ok {
		return true
	}

	if store != nil {
		store.FlowInto = ident
		store.FlowIntoKind = ""

		if element {
			store.FlowIntoKind = namedFlowKeywordElement
		}
	}

	return true
}

// NamedFlowBlock is one numbered source block for the planner. Flow is
// its flow-into ident; empty blocks stay out of every named flow.
// CopyInto is its declared copy-into value: copies are enumerated by
// AppendNamedFlowCopies and never consume flow space.
type NamedFlowBlock struct {
	ID       string
	Flow     string
	Height   float64
	CopyInto string
}

// NamedFlowRegion is one region for the planner. Flow is its
// flow-from ident, Height its content height, and Fragment its
// region-fragment value (empty for auto, "break" to move a straddling
// remainder whole). Next optionally names an explicit successor
// region; empty means the next region in slice order with the same
// flow. An explicit Next may point at any region, including backwards,
// which is how the cycle recovery path is exercised.
type NamedFlowRegion struct {
	Name     string
	Flow     string
	Height   float64
	Fragment string
	Next     string
}

// NamedFlowFragment is one placed piece: block ID, zero based piece
// index within that block, region name and piece height.
type NamedFlowFragment struct {
	Block  string
	Piece  int
	Region string
	Height float64
}

// NamedFlowCopy is one deliberate copy-into entry: the source block
// ID, the copy name and its declared level token.
type NamedFlowCopy struct {
	Block string
	Name  string
	Level string
}

// NamedFlowPlan reports planner outcomes that are not fragments.
// Dropped counts blocks whose content was not fully placed because
// space ran out or the region chain cycled. Cyclic reports that a
// chain walk revisited regions and the remainder was dropped instead
// of looping.
type NamedFlowPlan struct {
	Dropped int
	Cyclic  bool
}

// AppendNamedFlowCopies appends every deliberate copy made by the
// blocks CopyInto declarations, in block order and declaration order
// within a block. none, wide keywords and malformed values add
// nothing. The caller owns dst capacity; passing a slice with spare
// capacity covering the copy count keeps the call allocation free.
func AppendNamedFlowCopies(dst []NamedFlowCopy, blocks []NamedFlowBlock) []NamedFlowCopy {
	for _, block := range blocks {
		trimmed := strings.TrimSpace(block.CopyInto)
		if trimmed == "" || namedFlowIsWide(trimmed) ||
			strings.EqualFold(trimmed, namedFlowKeywordNone) {
			continue
		}

		var entries [namedFlowMaxCopyIntoEntries][2]string

		count, ok := namedFlowCopyEntries(trimmed, &entries)
		if !ok {
			continue
		}

		for idx := range count {
			dst = append(dst, NamedFlowCopy{
				Block: block.ID, Name: entries[idx][0], Level: entries[idx][1],
			})
		}
	}

	return dst
}

// PlanNamedFlows assigns numbered blocks to regions in document
// order. Blocks flow in slice order; each block starts at the first
// region whose flow-from matches its flow-into (case insensitive,
// matching the upstream lowered store) and continues through the
// region chain. With region-fragment auto a block splits at a region
// boundary. With region-fragment break the whole remainder moves to
// the next region instead of splitting, unless no successor exists,
// in which case the fitting piece is placed and the rest is dropped.
//
// Termination is structural: each step either places a piece, moves
// to a successor, or drops the remainder, and a block walk may take at
// most one step per region before the planner rules it cyclic and
// drops the remainder. Overflow with no successor drops the remainder
// and counts it in the plan. Zero, negative and NaN block heights are
// skipped without consuming space. Region heights that are not
// positive read as zero space. Only the first len(scratch) regions
// are usable, so a short scratch shrinks the chain instead of
// panicking.
//
// scratch holds remaining region space and is overwritten. dst is
// appended to; give it spare capacity to keep the call allocation
// free. The layout hook in flow_wrap_wire.go performs the same chain
// walk at op granularity during flowChildren, so this planner stays a
// pure reference the tests pin fragment order against.
func PlanNamedFlows(
	dst []NamedFlowFragment, scratch []float64, blocks []NamedFlowBlock, regions []NamedFlowRegion,
) ([]NamedFlowFragment, NamedFlowPlan) {
	var plan NamedFlowPlan

	usable := len(regions)
	if len(scratch) < usable {
		usable = len(scratch)
	}

	for idx := range usable {
		if regions[idx].Height > 0 {
			scratch[idx] = regions[idx].Height
		} else {
			scratch[idx] = 0
		}
	}

	for _, block := range blocks {
		dst = planNamedFlowBlock(dst, scratch, regions, usable, block, &plan)
	}

	return dst, plan
}

func planNamedFlowBlock(
	dst []NamedFlowFragment, scratch []float64, regions []NamedFlowRegion,
	usable int, block NamedFlowBlock, plan *NamedFlowPlan,
) []NamedFlowFragment {
	if block.Flow == "" || !(block.Height > 0) {
		return dst
	}

	walker := namedFlowBlockWalker{
		dst:     dst,
		scratch: scratch,
		regions: regions,
		usable:  usable,
		block:   block,
		plan:    plan,
		cur:     namedFlowFirstRegion(regions, usable, block.Flow),
		piece:   0,
		remain:  block.Height,
		steps:   0,
		done:    false,
	}

	if walker.cur < 0 {
		plan.Dropped++

		return dst
	}

	for !walker.done {
		walker.step()
	}

	return walker.dst
}

type namedFlowBlockWalker struct {
	dst     []NamedFlowFragment
	scratch []float64
	regions []NamedFlowRegion
	usable  int
	block   NamedFlowBlock
	plan    *NamedFlowPlan
	cur     int
	piece   int
	remain  float64
	steps   int
	done    bool
}

func namedFlowFirstRegion(regions []NamedFlowRegion, usable int, flow string) int {
	for idx := range usable {
		if strings.EqualFold(regions[idx].Flow, flow) {
			return idx
		}
	}

	return -1
}

func (walker *namedFlowBlockWalker) step() {
	// Completion must be checked before the cycle budget: the
	// final return after placing the last piece is not a step, so
	// exhausting the last visited region must not read as a cycle.
	if walker.remain <= namedFlowEpsilon {
		walker.done = true

		return
	}

	walker.steps++

	if walker.steps > walker.usable {
		walker.plan.Cyclic = true
		walker.plan.Dropped++
		walker.done = true

		return
	}

	space := walker.scratch[walker.cur]

	if !(space > 0) {
		walker.advanceOrDrop()

		return
	}

	if walker.moveWholeNext(space) {
		return
	}

	walker.placePiece(space)

	if walker.remain > namedFlowEpsilon {
		walker.advanceOrDrop()
	}
}

func (walker *namedFlowBlockWalker) advanceOrDrop() {
	nextIdx := namedFlowSuccessor(walker.regions, walker.usable, walker.cur)

	if nextIdx < 0 {
		walker.plan.Dropped++
		walker.done = true

		return
	}

	walker.cur = nextIdx
}

func (walker *namedFlowBlockWalker) moveWholeNext(space float64) bool {
	movesWhole := strings.EqualFold(walker.regions[walker.cur].Fragment, namedFlowKeywordBreak) &&
		walker.remain > space+namedFlowEpsilon

	if !movesWhole {
		return false
	}

	nextIdx := namedFlowSuccessor(walker.regions, walker.usable, walker.cur)

	if nextIdx < 0 {
		return false
	}

	walker.cur = nextIdx

	return true
}

func (walker *namedFlowBlockWalker) placePiece(space float64) {
	pieceHeight := walker.remain

	if space < pieceHeight {
		pieceHeight = space
	}

	walker.dst = append(walker.dst, NamedFlowFragment{
		Block: walker.block.ID, Piece: walker.piece, Region: walker.regions[walker.cur].Name, Height: pieceHeight,
	})
	walker.piece++
	walker.scratch[walker.cur] -= pieceHeight
	walker.remain -= pieceHeight
}

// namedFlowSuccessor returns the next region index after cur: the
// explicit Next target when set and found, else the next usable region
// with the same flow in slice order, else -1.
func namedFlowSuccessor(regions []NamedFlowRegion, usable, cur int) int {
	if regions[cur].Next != "" {
		for idx := range usable {
			if strings.EqualFold(regions[idx].Name, regions[cur].Next) {
				return idx
			}
		}

		return -1
	}

	for idx := cur + 1; idx < usable; idx++ {
		if strings.EqualFold(regions[idx].Flow, regions[cur].Flow) {
			return idx
		}
	}

	return -1
}
