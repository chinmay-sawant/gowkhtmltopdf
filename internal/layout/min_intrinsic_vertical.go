// Vertical-writing min-intrinsic-sizing (css-sizing-4 section 5.5,
// row 97.2.17, the vertical half left open by frame_sizing.go and
// min_intrinsic_block.go).
//
// Both earlier halves gate vertical writing modes out, for a recorded
// reason: measureCellMinMax (layout_measure.go) returns physical
// widths only, with a one-glyph-column vertical branch, and neither
// layoutCell nor flexMinCrossMainSize takes an axis parameter. The
// flex dispatch in flex.go is what makes a bounded vertical path
// honest without an axis parameter:
//
//   - flex-direction row in vertical writing goes through
//     flowFlexVerticalRow (flex_logical_axes.go), which sizes items
//     with flexColumnHeights. The physical height there is the
//     logical inline size, and flexMinCrossMainSize floors it with
//     layoutCell at indefinite width. In vertical writing that
//     layoutCell height already is the inline measure: block
//     children stack down the inline axis in this engine and a
//     block child box contributes its rotated text advance along
//     the column, so no axis swap is needed at the measure entry
//     point for block-stacked content.
//   - flex-direction column in vertical writing goes through
//     flowFlexVerticalColumn with flexLineWidths, whose automatic
//     minimum is flexMinMainSize over measureCellMinMax. The
//     physical width there is the logical block size, and the same
//     width measure serves it.
//
// Logical overflow has already been resolved to physical fields by
// style_overflow_logical.go: in vertical writing overflow-inline
// maps to OverflowY and overflow-block maps to OverflowX. So the
// vertical inline predicate checks OverflowY and the physical
// Height/MaxHeight extrinsic fields, and the vertical block
// predicate checks OverflowX and Width/MaxWidth. Written the other
// way in CSS, overflow-inline:scroll compresses the height measure
// and overflow-block:scroll does not; the reverse holds for width.
//
// Bounded scope, mirroring min_intrinsic_block.go. The height walk
// only folds compressed descendants along plain vertical block
// ancestors (block, list-item, flow-root) with no absolute
// height/min-height/max-height on the spine node itself, no
// percentage heights, floats, out-of-flow boxes, multicol, or
// containment. Savings are subtracted from the normal layoutCell
// height instead of restating inline runs: in vertical writing an
// inline run extent is its text advance, not the line height the
// horizontal spine restates, and the normal measure already holds
// the correct run heights. A compressed child with direct inline
// text also falls back, because layoutCell and the parent build
// disagree on direct text heights in vertical writing. Anything
// else outside the spine falls back to the unchanged normal
// height. Percentage extrinsic sizes never trigger compression,
// matching frame_sizing.go.
package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// minIntrinsicCompressedVerticalInline reports whether style
// min-intrinsic-sizing compresses this box inline-axis contribution
// in vertical writing, where the inline axis is the physical height:
// zero-if-scroll on an inline-axis scroll container (OverflowY after
// logical mapping), or zero-if-extrinsic on a box with an absolute
// preferred or maximum height. Inline boxes and explicit
// content-based heights never compress.
//
//nolint:cyclop // minIntrinsicCompressedVerticalInline keeps its decision branches together
func minIntrinsicCompressedVerticalInline(style ResolvedStyle) bool {
	if style.Display == cssDisplayInline {
		return false
	}

	if !isVerticalWritingMode(style.WritingMode) {
		return false
	}

	if isIntrinsicWidth(style.Height) {
		return false
	}

	text := draftPropValue(&style, draftMinIntrinsicSizingKey)
	if text == "" || text == legacyDraftKeyword {
		return false
	}

	for _, token := range strings.Fields(text) {
		switch token {
		case zeroIfScrollValue:
			if flexAutoMinSizeIsZero(style.OverflowY) {
				return true
			}
		case zeroIfExtrinsicValue:
			if style.Height >= 0 || style.MaxHeight >= 0 {
				return true
			}
		}
	}

	return false
}

// minIntrinsicCompressedVerticalBlock reports whether style
// min-intrinsic-sizing compresses this box block-axis contribution
// in vertical writing, where the block axis is the physical width:
// zero-if-scroll on a block-axis scroll container (OverflowX after
// logical mapping), or zero-if-extrinsic on a box with an absolute
// preferred or maximum width.
//
//nolint:cyclop // minIntrinsicCompressedVerticalBlock keeps its decision branches together
func minIntrinsicCompressedVerticalBlock(style ResolvedStyle) bool {
	if style.Display == cssDisplayInline {
		return false
	}

	if !isVerticalWritingMode(style.WritingMode) {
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

// compressedMinContentWidthVertical is the vertical block-axis
// analogue of compressedMinContentWidth (frame_sizing.go): the
// empty-box physical width (horizontal chrome, replaced by a
// definite preferred width, floored by an absolute min-width),
// never above the normal contribution.
func (e *engine) compressedMinContentWidthVertical(style ResolvedStyle, normalMin float64) float64 {
	if !minIntrinsicCompressedVerticalBlock(style) {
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

// measureCompressedMinIntrinsicVertical folds a nested vertical
// block-axis compressed box into the current cellMeasure, mirroring
// measureCompressedMinIntrinsic (frame_sizing.go) with the vertical
// predicate: min-content contribution is the empty-box outer width
// while children still walk for max-content. It reports false for
// boxes that do not compress on the vertical block axis, and for
// the measure root.
func (m *cellMeasure) measureCompressedMinIntrinsicVertical(nodeN *html.Node, childCS ResolvedStyle, nowrap bool) bool {
	if nodeN == m.root || !minIntrinsicCompressedVerticalBlock(childCS) {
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

	m.longestWord = saved

	if width > m.longestWord {
		m.longestWord = width
	}

	return true
}

// compressedMinContentHeightVertical returns the compressed inline
// (physical height) border-box height of a vertical root box, or
// normal unchanged. The empty-box height reuses
// compressedBlockChromeHeight: vertical chrome, a definite
// preferred height, an absolute min-height floor, and an absolute
// max-height cap are the same physical fields on this axis.
func (e *engine) compressedMinContentHeightVertical(style ResolvedStyle, normal float64) float64 {
	if !minIntrinsicCompressedVerticalInline(style) {
		return normal
	}

	height := e.compressedBlockChromeHeight(style)
	if height > normal {
		height = normal
	}

	return height
}

// minIntrinsicVerticalContentHeight is the vertical counterpart of
// minIntrinsicBlockContentHeight, hooked from flexMinCrossMainSize
// for vertical items. Callers hold the noEmit measurement state
// exactly as the old direct layoutCell call required.
func (e *engine) minIntrinsicVerticalContentHeight(node *html.Node, style ResolvedStyle) float64 {
	normal := e.layoutCell(node, style, indefiniteContentCap)

	if minIntrinsicCompressedVerticalInline(style) {
		return e.compressedMinContentHeightVertical(style, normal)
	}

	if !e.containsCompressedVerticalInline(node) {
		return normal
	}

	height, ok := e.verticalCompressedHeight(node, style)
	if !ok || height > normal || height < 0 {
		return normal
	}

	return height
}

// containsCompressedVerticalInline reports whether any descendant
// element compresses on the vertical inline axis. Display-none
// subtrees are skipped.
func (e *engine) containsCompressedVerticalInline(node *html.Node) bool {
	for _, child := range node.Children {
		if child.Type != html.ElementNode {
			continue
		}

		childStyle := e.stylePtr(child)
		if childStyle.Display == cssDisplayNone {
			continue
		}

		if minIntrinsicCompressedVerticalInline(*childStyle) || e.containsCompressedVerticalInline(child) {
			return true
		}
	}

	return false
}

// verticalCompressedHeight returns the border-box height of node
// under vertical inline compression, in the same terms as
// layoutCell at indefinite width. ok is false when a compressed
// descendant sits behind a non-spine ancestor, where this walk
// cannot restate the normal stacking and the caller keeps the
// normal height.
func (e *engine) verticalCompressedHeight(node *html.Node, style ResolvedStyle) (float64, bool) {
	if minIntrinsicCompressedVerticalInline(style) {
		height := e.compressedBlockChromeHeight(style)
		if normal := e.verticalChildNormalHeight(node, style); height > normal {
			height = normal
		}

		return height, true
	}

	if !e.containsCompressedVerticalInline(node) {
		height := e.layoutCell(node, style, indefiniteContentCap)

		return e.blockAxisHeightAdjusted(style, height), true
	}

	if !isVerticalInlineSpineStyle(style) {
		return 0, false
	}

	savings, ok := e.verticalSpineSavings(node)
	if !ok {
		return 0, false
	}

	height := e.layoutCell(node, style, indefiniteContentCap) - savings
	if height < 0 {
		return 0, false
	}

	return height, true
}

// isVerticalInlineSpineStyle reports whether style is a plain
// vertical block ancestor this walk may subtract savings through:
// vertical writing, block-level display, no percentage or absolute
// heights (an absolute height on the spine node is already clamped
// into layoutCell, so subtracting a descendant saving from it
// would distort the result), floats, out-of-flow positioning,
// multicol, or size containment.
//
//nolint:cyclop // isVerticalInlineSpineStyle keeps its decision branches together
func isVerticalInlineSpineStyle(style ResolvedStyle) bool {
	if !isVerticalWritingMode(style.WritingMode) {
		return false
	}

	switch style.Display {
	case displayBlock, displayListItem, displayFlowRoot:
	default:
		return false
	}

	if style.HeightPercent >= 0 || style.MinHeightPercent >= 0 || style.MaxHeightPercent >= 0 {
		return false
	}

	if style.Height >= 0 || style.MaxHeight >= 0 {
		return false
	}

	if style.MinHeightPercent < 0 && style.MinHeight > 0 {
		return false
	}

	if style.Float != "" && style.Float != cssDisplayNone {
		return false
	}

	if style.Position == positionAbsolute || style.Position == positionFixed {
		return false
	}

	if containsSize(style) || style.ContentVisibility == contentVisibilityHidden || isMulticol(style) {
		return false
	}

	return true
}

// verticalSpineSavings sums, over the topmost compressed block
// children of node, each child normal contribution height minus
// its compressed height. Inline-level children keep their normal
// height untouched; a compressed box inside an inline run bails
// out, because its height interacts with the surrounding run.
// Vertical margins on a block child bail out, because margin
// collapsing between stacked boxes is flow state a subtraction
// cannot restate.
//
//nolint:cyclop // verticalSpineSavings keeps its decision branches together
func (e *engine) verticalSpineSavings(node *html.Node) (float64, bool) {
	savings := 0.0

	for _, kid := range node.Children {
		if kid.Type != html.ElementNode {
			continue
		}

		childStyle := e.stylePtr(kid)
		if childStyle.Display == cssDisplayNone {
			continue
		}

		if !isBlockAxisBlockChild(kid, *childStyle) {
			if minIntrinsicCompressedVerticalInline(*childStyle) || e.containsCompressedVerticalInline(kid) {
				return 0, false
			}

			continue
		}

		if childStyle.MarginTop != 0 || childStyle.MarginBottom != 0 ||
			childStyle.MarginTopAuto || childStyle.MarginBottomAuto {
			return 0, false
		}

		if childStyle.Float != "" && childStyle.Float != cssDisplayNone {
			return 0, false
		}

		if childStyle.Position == positionAbsolute || childStyle.Position == positionFixed {
			return 0, false
		}

		// A compressed child whose content is direct inline text
		// bails out: layoutCell measures such a child by line
		// height while the parent build measures its rotated
		// advance, so the saving would not match the contribution
		// inside the parent normal height. Block-only compressed
		// children measure identically both ways.
		if minIntrinsicCompressedVerticalInline(*childStyle) && !e.verticalBlockOnlyContent(kid) {
			return 0, false
		}

		childH, ok := e.verticalCompressedHeight(kid, *childStyle)
		if !ok {
			return 0, false
		}

		childNormal := e.verticalChildNormalHeight(kid, *childStyle)
		if childH > childNormal {
			childH = childNormal
		}

		savings += childNormal - childH
	}

	return savings, true
}

// verticalChildNormalHeight returns the height a block child
// contributes inside its parent normal measure: layoutCell at
// indefinite width with the absolute min-height floor and
// max-height cap applied, the two adjustments layoutCell alone
// misses and the parent build applies. A definite preferred
// height is deliberately not substituted: in vertical writing
// the parent build measures such a child at its content height,
// so substituting the specified height here would erase the
// saving against that contribution (the compressed height still
// carries the specified size via compressedBlockChromeHeight).
func (e *engine) verticalChildNormalHeight(node *html.Node, style ResolvedStyle) float64 {
	height := e.layoutCell(node, style, indefiniteContentCap)
	chrome := e.scalePt(style.PaddingTop) + e.scalePt(style.PaddingBottom) +
		e.scalePt(style.BorderTop.Width) + e.scalePt(style.BorderBottom.Width)

	if style.MinHeightPercent < 0 && style.MinHeight > 0 {
		if floor := e.flexBoxSized(style, e.scalePt(style.MinHeight), chrome); height < floor {
			height = floor
		}
	}

	if style.MaxHeight >= 0 {
		if limit := e.flexBoxSized(style, e.scalePt(style.MaxHeight), chrome); height > limit {
			height = limit
		}
	}

	return height
}

// verticalBlockOnlyContent reports whether node children are only
// whitespace text and block-level elements, with no direct inline
// ink. Display-none subtrees are ignored.
func (e *engine) verticalBlockOnlyContent(node *html.Node) bool {
	for _, kid := range node.Children {
		switch kid.Type {
		case html.TextNode:
			if hasNonHTMLSpace(kid.Text) {
				return false
			}
		case html.ElementNode:
			childStyle := e.stylePtr(kid)
			if childStyle.Display == cssDisplayNone {
				continue
			}

			if !isBlockAxisBlockChild(kid, *childStyle) {
				return false
			}
		case html.NodeUnknown, html.CommentNode, html.DoctypeNode:
			continue
		default:
			continue
		}
	}

	return true
}
