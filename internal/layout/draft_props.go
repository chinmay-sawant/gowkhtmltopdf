// Draft property storage (Sizing 4, CSS Rhythm, Line Grid).
//
// Twelve names store normalized text in CustomProps under "__draft_" keys:
// frame-sizing, min-intrinsic-sizing, the block-step family (the shorthand
// plus its four longhands), line-grid, line-height-step, line-snap and the
// two SVG-only names baseline-shift and marker-side. There are no
// ResolvedStyle fields for them, and CustomProps is cloned on write so a
// shared parent map is never mutated (the block-ellipsis and SVG stroke
// draft precedent in style_hyphenation_props.go and svg_strokes.go).
//
// Grammars are ported from Blinkless internal/layout/declared_draft.go
// (normalizeDraftDeclared, draftBlockStep, draftMinIntrinsicSizing) and
// internal/layout/declared_svg.go (svgBaselineShift, svgMarkerSide).
// Upstream these properties are storage-only: they live in the declared
// store and no layout consumer reads them (flex-line-count and the math
// properties are the only draft consumers upstream, in draft_layout.go).
// This file therefore claims no PDF effect for any of them. The one
// bounded local consumer is line-height-step rounding, whose call site
// (lineHeightOf in inline_collect.go) is shared code owned elsewhere; the
// helper draftLineHeightStepped is ready here and the exact patch is in
// the task report. baseline-shift and marker-side are SVG-only upstream
// (declared store plus the writeSVGLeftoverAttrs bake in svgleft_attrs.go),
// so they stay Open here too.
//
// Inheritance note: CustomProps merge (mergeCustomProps in
// style_cascade.go) carries every "__draft_" key from the parent, which
// matches upstream for line-height-step, line-grid and line-snap (the
// inheriting three in declaredDraftInheritedNames). The other nine
// over-inherit through the map. No consumer reads them, so nothing paints
// differently; exact upstream inheritance would need the non-inheriting
// keys dropped after merge in applyRawToUsed (style.go), which is outside
// this file's ownership.
package layout

import (
	"math"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

// CustomProps keys for the draft names with no ResolvedStyle field.
// Internal keys never collide with author custom properties (--*).
const (
	draftFrameSizingKey        = "__draft_frame_sizing"
	draftMinIntrinsicSizingKey = "__draft_min_intrinsic_sizing"
	draftBlockStepKey          = "__draft_block_step"
	draftBlockStepAlignKey     = "__draft_block_step_align"
	draftBlockStepInsertKey    = "__draft_block_step_insert"
	draftBlockStepRoundKey     = "__draft_block_step_round"
	draftBlockStepSizeKey      = "__draft_block_step_size"
	draftLineGridKey           = "__draft_line_grid"
	draftLineHeightStepKey     = "__draft_line_height_step"
	draftLineSnapKey           = "__draft_line_snap"
	draftBaselineShiftKey      = "__draft_baseline_shift"
	draftMarkerSideKey         = "__draft_marker_side"
)

// applyDraftProps owns every draft declaration in this file. Registered on
// styleGroups (registration patch in the task report). A malformed value
// returns true without writing, so an earlier valid winner stays.
func applyDraftProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext,
	_ *ResolvedStyle, _ bool,
) bool {
	switch prop {
	case "frame-sizing", "min-intrinsic-sizing",
		"block-step", "block-step-align", "block-step-insert", "block-step-round", "block-step-size",
		"line-grid", "line-height-step", "line-snap",
		"baseline-shift", "marker-side":
	default:
		return false
	}

	if keyword := strings.ToLower(strings.TrimSpace(value)); draftPropWideKeyword(keyword) {
		applyDraftPropWideKeyword(style, prop, keyword)

		return true
	}

	if prop == "block-step" {
		applyDraftBlockStepShorthand(style, value)

		return true
	}

	normalized, ok := normalizeDraftPropDeclared(prop, value)
	if !ok {
		return true
	}

	setDraftProp(style, draftPropKey(prop), normalized)

	return true
}

func draftPropWideKeyword(keyword string) bool {
	switch keyword {
	case inheritKeyword, cssKeywordInitial, cssKeywordUnset, cssKeywordRevert, "revert-layer":
		return true
	default:
		return false
	}
}

// applyDraftPropWideKeyword resolves CSS-wide keywords for one draft name.
// inherit (and unset on an inheriting name) keeps the merged parent value.
// initial, unset on a non-inheriting name, and revert clear the key; the
// local engine has no cascade layers, so revert-layer is treated as
// initial. The block-step shorthand clears or keeps all five keys together.
func applyDraftPropWideKeyword(style *ResolvedStyle, prop, keyword string) {
	if keyword == inheritKeyword || (keyword == cssKeywordUnset && draftPropInherits(prop)) {
		return
	}

	if prop == "block-step" {
		for _, key := range []string{
			draftBlockStepKey, draftBlockStepSizeKey, draftBlockStepInsertKey,
			draftBlockStepAlignKey, draftBlockStepRoundKey,
		} {
			clearDraftProp(style, key)
		}

		return
	}

	clearDraftProp(style, draftPropKey(prop))
}

// draftPropInherits reports whether a draft name inherits by default,
// mirroring declaredDraftInheritedNames upstream.
func draftPropInherits(prop string) bool {
	switch prop {
	case "line-height-step", "line-grid", "line-snap":
		return true
	default:
		return false
	}
}

func draftPropKey(prop string) string {
	switch prop {
	case "frame-sizing":
		return draftFrameSizingKey
	case "min-intrinsic-sizing":
		return draftMinIntrinsicSizingKey
	case "block-step":
		return draftBlockStepKey
	case "block-step-align":
		return draftBlockStepAlignKey
	case "block-step-insert":
		return draftBlockStepInsertKey
	case "block-step-round":
		return draftBlockStepRoundKey
	case "block-step-size":
		return draftBlockStepSizeKey
	case "line-grid":
		return draftLineGridKey
	case "line-height-step":
		return draftLineHeightStepKey
	case "line-snap":
		return draftLineSnapKey
	case "baseline-shift":
		return draftBaselineShiftKey
	case "marker-side":
		return draftMarkerSideKey
	default:
		return ""
	}
}

// setDraftProp clones CustomProps before writing so a shared parent map is
// never mutated. One clone per declaring declaration; the block-step
// shorthand clones once for all five keys.
func setDraftProp(style *ResolvedStyle, key, normalized string) {
	if key == "" {
		return
	}

	props := make(map[string]string, len(style.CustomProps)+1)
	for existingKey, existingValue := range style.CustomProps {
		props[existingKey] = existingValue
	}

	props[key] = normalized
	style.CustomProps = props
}

// clearDraftProp deletes one key, cloning first only when the key is
// present so clearing an absent key allocates nothing.
func clearDraftProp(style *ResolvedStyle, key string) {
	if key == "" || style.CustomProps == nil {
		return
	}

	if _, present := style.CustomProps[key]; !present {
		return
	}

	props := make(map[string]string, len(style.CustomProps))
	for existingKey, existingValue := range style.CustomProps {
		if existingKey != key {
			props[existingKey] = existingValue
		}
	}

	style.CustomProps = props
}

// draftPropValue reads one stored draft value, or "".
func draftPropValue(style *ResolvedStyle, key string) string {
	if style == nil || style.CustomProps == nil {
		return ""
	}

	return style.CustomProps[key]
}

// draftLineHeightStepped rounds a used line height up to a whole multiple
// of the element's line-height-step, when one is stored. It is the ready
// consumer for the reported lineHeightOf patch; nothing calls it until
// that patch lands. Upstream stores line-height-step without consuming
// it, so this rounding is a proposed local effect, not an upstream port.
func draftLineHeightStepped(style *ResolvedStyle, height float64) float64 {
	if style == nil || height <= 0 {
		return height
	}

	text := draftPropValue(style, draftLineHeightStepKey)
	if text == "" {
		return height
	}

	step, ok := plainLength(text, style.FontSize, 0)
	if !ok || step <= 0 {
		return height
	}

	return math.Ceil(height/step-1e-9) * step
}

// --- cascade gate ---------------------------------------------------------

// validDraftCascadeValue rejects malformed draft declarations before they
// displace an earlier winner. Wire it into validCascadeValue beside the
// other per-family gates (registration patch in the task report). var()
// and CSS-wide keywords pass through unchanged.
func validDraftCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.TrimSpace(value)
	if val == "" {
		return false
	}

	switch prop {
	case "frame-sizing", "min-intrinsic-sizing",
		"block-step", "block-step-align", "block-step-insert", "block-step-round", "block-step-size",
		"line-grid", "line-height-step", "line-snap",
		"baseline-shift", "marker-side":
		_, ok := normalizeDraftPropDeclared(prop, val)

		return ok
	default:
		return true
	}
}

// --- validators (upstream normalizeDraftDeclared ports) -------------------

func normalizeDraftPropDeclared(prop, value string) (string, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", false
	}

	switch prop {
	case "block-step":
		return draftPropBlockStepText(text)
	case "block-step-align":
		return draftPropOneKeyword(text, []string{"auto", "center", "start", "end"})
	case "block-step-insert":
		return draftPropOneKeyword(text, []string{"margin-box", "padding-box", "content-box"})
	case "block-step-round":
		return draftPropOneKeyword(text, []string{"up", "down", "nearest"})
	case "block-step-size":
		return draftPropNoneOrLength(text)
	case "line-height-step":
		return draftPropLength(text)
	case "line-grid":
		return draftPropOneKeyword(text, []string{"match-parent", "create"})
	case "line-snap":
		return draftPropOneKeyword(text, []string{"none", "baseline", "contain"})
	case "frame-sizing":
		return draftPropOneKeyword(text, []string{
			"auto", "content-width", "content-height", "content-block-size", "content-inline-size",
		})
	case "min-intrinsic-sizing":
		return draftPropMinIntrinsicSizing(text)
	case "baseline-shift":
		return draftPropBaselineShift(text)
	case "marker-side":
		switch strings.ToLower(text) {
		case "match-self":
			return "match-self", true
		case "match-parent":
			return "match-parent", true
		default:
			return "", false
		}
	default:
		return "", false
	}
}

func draftPropOneKeyword(text string, set []string) (string, bool) {
	lower := strings.ToLower(text)
	for _, keyword := range set {
		if lower == keyword {
			return keyword, true
		}
	}

	return "", false
}

// draftPropLength accepts one non-negative length. A percentage is not a
// length, and a bare unitless value must be exactly 0 (stored as "0").
func draftPropLength(text string) (string, bool) {
	if strings.ContainsAny(text, " \t") {
		return "", false
	}

	number, unit, ok := css.ParseLength(text)
	if !ok || number < 0 || unit == "%" {
		return "", false
	}

	if unit == "" {
		return "0", number == 0
	}

	if !draftPropLengthUnit(unit) {
		return "", false
	}

	return strings.ToLower(text), true
}

// draftPropNoneOrLength accepts none or one non-negative length.
func draftPropNoneOrLength(text string) (string, bool) {
	if strings.EqualFold(text, "none") {
		return "none", true
	}

	return draftPropLength(text)
}

func draftPropLengthUnit(unit string) bool {
	switch strings.ToLower(unit) {
	case "px", "pt", "pc", "in", "cm", "mm", "q", "rem", "em":
		return true
	default:
		return false
	}
}

// draftPropMinIntrinsicSizing accepts legacy, or zero-if-scroll and
// zero-if-extrinsic in either order, each at most once.
func draftPropMinIntrinsicSizing(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 1 && fields[0] == "legacy" {
		return "legacy", true
	}

	var scroll, extrinsic bool

	for _, token := range fields {
		switch {
		case token == "zero-if-scroll" && !scroll:
			scroll = true
		case token == "zero-if-extrinsic" && !extrinsic: //nolint:gosec // CSS keyword, not a credential
			extrinsic = true
		default:
			return "", false
		}
	}

	switch {
	case scroll && extrinsic:
		return "zero-if-scroll zero-if-extrinsic", true
	case scroll:
		return "zero-if-scroll", true
	case extrinsic:
		return "zero-if-extrinsic", true
	default:
		return "", false
	}
}

// draftPropBaselineShift accepts a keyword, a bare 0, or a
// length-percentage (upstream svgBaselineShift in declared_svg.go).
func draftPropBaselineShift(text string) (string, bool) {
	word := strings.ToLower(strings.TrimSpace(text))
	switch word {
	case "sub", "super", "top", "center", "bottom":
		return word, true
	}

	if strings.ContainsAny(word, " \t") {
		return "", false
	}

	// css.ParseLength defaults a bare number to px, so a unitless value
	// must be caught before it: only a bare 0 is valid (upstream
	// svgBaselineShift rejects a unitless nonzero at declared_svg.go:74).
	if number, bare := css.ParseNumber(word); bare {
		return "0", number == 0
	}

	_, unit, ok := css.ParseLength(word)
	if !ok {
		return "", false
	}

	if unit == "%" || draftPropLengthUnit(unit) {
		return word, true
	}

	return "", false
}

// draftPropBlockStepParts splits the block-step shorthand into its four
// longhand values (size, insert, align, round), returning empty strings
// for omitted parts.
func draftPropBlockStepParts(text string) (string, string, string, string, bool) {
	var size, insert, align, round string

	for _, token := range strings.Fields(text) {
		lower := strings.ToLower(token)

		switch {
		case draftPropOneOf(lower, "margin-box", "padding-box", "content-box"):
			if insert != "" {
				return "", "", "", "", false
			}

			insert = lower
		case draftPropOneOf(lower, "center", "start", "end"):
			if align != "" {
				return "", "", "", "", false
			}

			align = lower
		case draftPropOneOf(lower, "up", "down", "nearest"):
			if round != "" {
				return "", "", "", "", false
			}

			round = lower
		case lower == "auto":
			if align != "" {
				return "", "", "", "", false
			}

			align = lower
		default:
			if size != "" {
				return "", "", "", "", false
			}

			part, ok := draftPropNoneOrLength(lower)
			if !ok {
				return "", "", "", "", false
			}

			size = part
		}
	}

	if size == "" && insert == "" && align == "" && round == "" {
		return "", "", "", "", false
	}

	return size, insert, align, round, true
}

func draftPropOneOf(word string, options ...string) bool {
	for _, option := range options {
		if word == option {
			return true
		}
	}

	return false
}

// draftPropBlockStepText reads the block-step shorthand: each of size,
// insert, align and round at most once, in any order. The stored text
// lists them in the order size, insert, align, round.
func draftPropBlockStepText(text string) (string, bool) {
	size, insert, align, round, ok := draftPropBlockStepParts(text)
	if !ok {
		return "", false
	}

	parts := make([]string, 0, 4)
	for _, part := range []string{size, insert, align, round} {
		if part != "" {
			parts = append(parts, part)
		}
	}

	return strings.Join(parts, " "), len(parts) > 0
}

// applyDraftBlockStepShorthand expands block-step into its four longhands
// plus the shorthand text itself, in one CustomProps clone. Omitted parts
// reset to their CSS Rhythm initial values (none, margin-box, auto, up),
// mirroring upstream applyDraftShorthand.
func applyDraftBlockStepShorthand(style *ResolvedStyle, value string) {
	size, insert, align, round, ok := draftPropBlockStepParts(strings.TrimSpace(value))
	if !ok {
		return
	}

	// Stored shorthand text lists only the parts the author wrote, in
	// size, insert, align, round order.
	parts := make([]string, 0, 4)
	for _, part := range []string{size, insert, align, round} {
		if part != "" {
			parts = append(parts, part)
		}
	}

	shorthand := strings.Join(parts, " ")

	if size == "" {
		size = "none"
	}

	if insert == "" {
		insert = "margin-box"
	}

	if align == "" {
		align = "auto"
	}

	if round == "" {
		round = "up"
	}

	props := make(map[string]string, len(style.CustomProps)+5)
	for existingKey, existingValue := range style.CustomProps {
		props[existingKey] = existingValue
	}

	props[draftBlockStepKey] = shorthand
	props[draftBlockStepSizeKey] = size
	props[draftBlockStepInsertKey] = insert
	props[draftBlockStepAlignKey] = align
	props[draftBlockStepRoundKey] = round
	style.CustomProps = props
}
