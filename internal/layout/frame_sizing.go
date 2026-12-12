// frame-sizing and min-intrinsic-sizing (CSS Sizing 4 drafts, rows
// 97.2.5 and 97.2.17).
//
// Upstream Blinkless stores both names with no layout consumer:
// internal/layout/declared_draft.go:23-24 (names), :134-137 (fields in
// declared_fields.go:151-154), :180-185 and :359-390 (validators). The
// only draft consumers upstream are flex-line-count and the math
// properties (internal/layout/draft_layout.go), so neither property has
// an upstream layout effect to port.
//
// frame-sizing: the spec applies it to replaced elements, and in HTML
// only an iframe whose embedded document opted in with
// <meta name="responsive-embedded-sizing"> has an internal layout
// intrinsic size to expose (css-sizing-4 section 5.3). This engine
// never loads an embedded document for an iframe and creates no iframe
// box at all, so there is no honest PDF-visible consumer: any effect
// invented here (sizing from fallback children or attribute guesses)
// would paint a size no embedded layout produced. Storage and
// validation already live in draft_props.go (normalizeDraftPropDeclared
// frame-sizing arm) and style_cascade.go (validDraftCascadeValue gate);
// this file only keeps its non-inherited storage key from leaking to
// children through the CustomProps merge.
//
// min-intrinsic-sizing: this file adds the bounded consumer the local
// engine can support honestly. Per css-sizing-4 section 5.5 the
// property compresses a box min-content contribution when
// zero-if-scroll (the box is a scroll container in that axis) or
// zero-if-extrinsic (the box has an extrinsic preferred or maximum
// size), computed by pretending the box were empty except for explicit
// content-based sizing values. measureCellMinMax measures inline-axis
// (width) contributions, so the compression here is inline-axis only
// and horizontal-writing-mode only: overflow in the physical inline
// axis decides scroll-container status, exactly the axis the measured
// width represents. Block-axis compression would need a block-axis
// intrinsic measure this engine does not have, so it stays open (see
// the task report). Absolute sizes only: percentage preferred or
// maximum sizes need a definite containing block that intrinsic
// measurement does not receive, so they never trigger compression.
package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// draftNonInheritingProp maps a non-inheriting draft CustomProps key to
// its property name, for the mergeCustomProps strip in
// style_cascade.go. frame-sizing and min-intrinsic-sizing are both
// Inherited: no in css-sizing-4, but CustomProps merge carries every
// draft key from the parent (draft_props.go header note). The strip
// drops the key from a child that did not declare the property, the
// same treatment __column_rule_ stamps already get there. The
// block-step family is Inherited: no in css-rhythm-1, so its five
// keys strip the same way; a declared block-step shorthand rewrites
// all five at apply time.
func draftNonInheritingProp(key string) (string, bool) {
	switch key {
	case draftFrameSizingKey:
		return frameSizingProp, true
	case draftMinIntrinsicSizingKey:
		return minIntrinsicSizingProp, true
	case draftBlockStepKey:
		return blockStepProp, true
	case draftBlockStepSizeKey:
		return blockStepSizeProp, true
	case draftBlockStepInsertKey:
		return blockStepInsertProp, true
	case draftBlockStepAlignKey:
		return blockStepAlignProp, true
	case draftBlockStepRoundKey:
		return blockStepRoundProp, true
	default:
		return "", false
	}
}

// draftKeyNeedsStrip reports whether a non-inheriting draft key in a
// merged CustomProps map must be dropped for this child: the child did
// not declare the property and did not ask for all:inherit, which
// copies every parent value including non-inherited ones.
func draftKeyNeedsStrip(key string, raw map[string]string) bool {
	prop, ok := draftNonInheritingProp(key)
	if !ok || raw[allProperty] == resetInherit {
		return false
	}

	_, declared := raw[prop]

	return !declared
}

// minIntrinsicCompressed reports whether style min-intrinsic-sizing
// compresses this box inline min-content contribution: zero-if-scroll
// on an inline-axis scroll container, or zero-if-extrinsic on a box
// with an absolute extrinsic preferred or maximum size. Legacy, an
// absent value, inline boxes (the property does not apply to them),
// explicit content-based widths, and vertical writing modes (where
// this width measure is not the inline axis) never compress.
//
//nolint:cyclop // minIntrinsicCompressed keeps its decision branches together
func minIntrinsicCompressed(style ResolvedStyle) bool {
	if style.Display == cssDisplayInline {
		return false
	}

	if isVerticalWritingMode(style.WritingMode) {
		return false
	}

	if isIntrinsicWidth(style.Width) {
		return false
	}

	text := draftPropValue(&style, draftMinIntrinsicSizingKey)
	if text == "" || text == legacyDraftKeyword {
		return false
	}

	for _, token := range strings.Fields(text) {
		switch token {
		case zeroIfScrollValue:
			if flexAutoMinSizeIsZero(style.OverflowX) {
				return true
			}
		case zeroIfExtrinsicValue:
			if style.Width >= 0 || style.MaxWidth >= 0 {
				return true
			}
		}
	}

	return false
}

// compressedMinContentWidth returns the compressed inline min-content
// border-box width of a root box measured by measureCellMinMax, or
// normalMin unchanged when the box does not compress. The empty-box
// contribution is the horizontal chrome; a definite preferred width
// keeps its border-box size (the same specified-size suggestion the
// flex automatic minimum uses), and an absolute min-width floors the
// result. Compression never grows the normal contribution.
func (e *engine) compressedMinContentWidth(style ResolvedStyle, normalMin float64) float64 {
	if !minIntrinsicCompressed(style) {
		return normalMin
	}

	chrome := e.scalePt(style.PaddingLeft) + e.scalePt(style.PaddingRight) +
		e.scalePt(style.BorderLeft.Width) + e.scalePt(style.BorderRight.Width)

	width := chrome

	if style.Width >= 0 {
		width = e.flexBoxSized(style, e.scalePt(style.Width), chrome)
	}

	if style.MinWidthSet && style.MinWidthPercent < 0 && style.MinWidth > 0 {
		if floor := e.flexBoxSized(style, e.scalePt(style.MinWidth), chrome); width < floor {
			width = floor
		}
	}

	if width > normalMin {
		width = normalMin
	}

	return width
}

// measureCompressedMinIntrinsic folds a nested compressed box into the
// current cellMeasure: its min-content contribution is the empty-box
// outer width (chrome, plus margins, plus a definite preferred width
// or min-width floor when present) while its children still walk the
// line, so max-content contribution is unchanged. It reports false
// for boxes that do not compress, and for the measure root itself,
// whose min-content measureCellMinMax compresses at the tail via
// compressedMinContentWidth. Definite-width block and inline-block
// boxes never reach here: measureElement counts those through its
// specified-width arms first, which already contribute the specified
// size rather than descendant content.
func (m *cellMeasure) measureCompressedMinIntrinsic(nodeN *html.Node, childCS ResolvedStyle, nowrap bool) bool {
	if nodeN == m.root || !minIntrinsicCompressed(childCS) {
		return false
	}

	eng := m.engine
	chrome := eng.scalePt(childCS.PaddingLeft) + eng.scalePt(childCS.PaddingRight) +
		eng.scalePt(childCS.BorderLeft.Width) + eng.scalePt(childCS.BorderRight.Width)

	width := chrome

	if childCS.Width >= 0 {
		width = eng.flexBoxSized(childCS, eng.scalePt(childCS.Width), chrome)
	}

	if childCS.MinWidthSet && childCS.MinWidthPercent < 0 && childCS.MinWidth > 0 {
		if floor := eng.flexBoxSized(childCS, eng.scalePt(childCS.MinWidth), chrome); width < floor {
			width = floor
		}
	}

	width += eng.scalePt(childCS.MarginLeft) + eng.scalePt(childCS.MarginRight)

	blockish := isCellBlockish(childCS.Display)
	saved := m.longestWord

	m.walkBlockChildren(nodeN, childCS, nowrap, blockish)

	if width > saved {
		m.longestWord = width
	} else {
		m.longestWord = saved
	}

	return true
}
