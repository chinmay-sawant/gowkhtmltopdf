// Block-axis min-intrinsic-sizing (css-sizing-4 section 5.5, row
// 97.2.17, the block-axis half left open by frame_sizing.go).
//
// A block-axis measure does exist here: flexMinCrossMainSize
// (flex.go) floors a column flex item by layoutCell at indefinite
// width, which stacks block children and sums their heights. That
// stacked height is the contribution a nested scroll container
// inflates, so the inline-axis compression in frame_sizing.go has a
// block-axis analogue: a compressed descendant contributes its
// empty-box border-box height (vertical chrome, plus a definite
// preferred or minimum height when present) instead of its content
// height, while the normal layoutCell height stays the cap so
// compression never grows the contribution.
//
// Bounded scope, by construction. The walk only folds compressed
// boxes along plain block ancestors (block, list-item, flow-root in
// horizontal writing mode) with no vertical margins, floats,
// out-of-flow boxes, percentage heights, multicol, or containment.
// Any subtree outside that spine falls back to the unchanged
// layoutCell measure, so non-compressed layouts keep their exact
// prior sizes. Percentage extrinsic heights never trigger
// compression: they are stored apart from the absolute fields
// (style_properties.go setHeightValue and setMaxHeightValue), and
// intrinsic measurement receives no containing block to resolve
// them against, mirroring the inline axis in frame_sizing.go.
//
// Vertical writing modes stay excluded. Physical height is the
// inline axis there, block children stack along the physical cross
// axis instead of summing heights, and neither layoutCell
// (layout_measure.go) nor flexMinCrossMainSize (flex.go) takes an
// axis parameter. Stating inline equals vertical correctly needs an
// axis-parameterized intrinsic measure plus the vertical flex paths
// in flex_logical_axes.go, which this change does not own.
package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

const (
	preserveBreaksKeyword = "preserve-breaks"
)

const (
	breakSpacesKeyword = "break-spaces"
)

// minIntrinsicCompressedBlock reports whether style
// min-intrinsic-sizing compresses this box block-axis (physical
// height, horizontal writing mode) min-content contribution:
// zero-if-scroll on a block-axis scroll container, or
// zero-if-extrinsic on a box with an absolute extrinsic preferred
// or maximum height. It mirrors minIntrinsicCompressed in
// frame_sizing.go with the axis fields swapped: inline boxes,
// explicit content-based heights, and vertical writing modes never
// compress. Percentage heights sit in the percent fields, so they
// never satisfy the absolute extrinsic check.
//
//nolint:cyclop // minIntrinsicCompressedBlock keeps its decision branches together
func minIntrinsicCompressedBlock(style ResolvedStyle) bool {
	if style.Display == cssDisplayInline {
		return false
	}

	if isVerticalWritingMode(style.WritingMode) {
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

// compressedBlockChromeHeight returns the empty-box block-axis
// contribution: vertical chrome, replaced by a definite preferred
// height, floored by an absolute min-height, and capped by an
// absolute max-height.
func (e *engine) compressedBlockChromeHeight(style ResolvedStyle) float64 {
	chrome := e.scalePt(style.PaddingTop) + e.scalePt(style.PaddingBottom) +
		e.scalePt(style.BorderTop.Width) + e.scalePt(style.BorderBottom.Width)

	height := chrome

	if style.Height >= 0 {
		height = e.flexBoxSized(style, e.scalePt(style.Height), chrome)
	}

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

// compressedMinContentHeight returns the compressed block-axis
// border-box height of a root box, or normal unchanged when the box
// does not compress. Compression never grows the normal height.
func (e *engine) compressedMinContentHeight(style ResolvedStyle, normal float64) float64 {
	if !minIntrinsicCompressedBlock(style) {
		return normal
	}

	height := e.compressedBlockChromeHeight(style)
	if height > normal {
		height = normal
	}

	return height
}

// minIntrinsicBlockContentHeight is the flexMinCrossMainSize hook:
// the layoutCell height at indefinite width, with compressed
// descendants folded to their empty-box contribution along a plain
// block spine. Callers hold the noEmit measurement state exactly as
// the old direct layoutCell call required. Subtrees with no
// compressed descendant, and spines outside the bounded scope,
// return the normal height unchanged.
func (e *engine) minIntrinsicBlockContentHeight(node *html.Node, style ResolvedStyle) float64 {
	normal := e.layoutCell(node, style, indefiniteContentCap)

	if minIntrinsicCompressedBlock(style) {
		return e.compressedMinContentHeight(style, normal)
	}

	if !e.containsCompressedBlock(node) {
		return normal
	}

	height, ok := e.blockCompressedHeight(node, style)
	if !ok || height > normal {
		return normal
	}

	return height
}

// containsCompressedBlock reports whether any descendant element
// compresses on the block axis. Display-none subtrees are skipped.
func (e *engine) containsCompressedBlock(node *html.Node) bool {
	for _, child := range node.Children {
		if child.Type != html.ElementNode {
			continue
		}

		childStyle := e.stylePtr(child)
		if childStyle.Display == cssDisplayNone {
			continue
		}

		if minIntrinsicCompressedBlock(*childStyle) || e.containsCompressedBlock(child) {
			return true
		}
	}

	return false
}

// blockCompressedHeight returns the border-box height of node under
// block-axis min-intrinsic compression, in the same terms as
// layoutCell at indefinite width. ok is false when a compressed
// descendant sits behind a non-spine ancestor (flex, grid, table,
// inline-block and the like), where this walk cannot restate the
// normal stacking and the caller keeps the normal height.
func (e *engine) blockCompressedHeight(node *html.Node, style ResolvedStyle) (float64, bool) {
	if minIntrinsicCompressedBlock(style) {
		height := e.compressedBlockChromeHeight(style)
		if normal := e.layoutCell(node, style, indefiniteContentCap); height > normal {
			height = normal
		}

		return height, true
	}

	if !e.containsCompressedBlock(node) {
		height := e.layoutCell(node, style, indefiniteContentCap)

		return e.blockAxisHeightAdjusted(style, height), true
	}

	if !isBlockAxisSpineStyle(style) {
		return 0, false
	}

	contentH, ok := e.blockSpineChildrenHeight(node, style)
	if !ok {
		return 0, false
	}

	chrome := e.scalePt(style.PaddingTop) + e.scalePt(style.PaddingBottom) +
		e.scalePt(style.BorderTop.Width) + e.scalePt(style.BorderBottom.Width)
	height := e.blockAxisHeightAdjusted(style, chrome+contentH)

	return height, true
}

// blockAxisHeightAdjusted applies a definite preferred height, an
// absolute min-height floor, and an absolute max-height cap to a
// measured border-box height, mirroring the order flexClampColumnHeights
// and applyHeightConstraintsWithCB use for block boxes. Percentage
// heights are left to the caller measure, which has no containing
// block for them here.
func (e *engine) blockAxisHeightAdjusted(style ResolvedStyle, height float64) float64 {
	chrome := e.scalePt(style.PaddingTop) + e.scalePt(style.PaddingBottom) +
		e.scalePt(style.BorderTop.Width) + e.scalePt(style.BorderBottom.Width)

	if style.Height >= 0 {
		height = e.flexBoxSized(style, e.scalePt(style.Height), chrome)
	}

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

// isBlockAxisSpineStyle reports whether style is a plain block
// ancestor this walk may sum children through: horizontal writing,
// block-level display, no percentage heights, floats, out-of-flow
// positioning, multicol, or size containment.
//
//nolint:cyclop // isBlockAxisSpineStyle keeps its decision branches together
func isBlockAxisSpineStyle(style ResolvedStyle) bool {
	if isVerticalWritingMode(style.WritingMode) {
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

// isBlockAxisBlockChild reports whether a child stacks as its own
// block-level unit in the spine sum. Inline-level children (text,
// inline boxes, inline-blocks, replaced elements, br) join the
// surrounding inline run instead.
func isBlockAxisBlockChild(node *html.Node, style ResolvedStyle) bool {
	if node.Type != html.ElementNode || node.Name == "br" {
		return false
	}

	switch style.Display {
	case cssDisplayInline, cssDisplayInlineBlock:
		return false
	default:
		return true
	}
}

// blockSpineChildrenHeight sums child contributions for a spine
// node at indefinite width: block children by their compressed
// measure, inline runs by line height (one line per br-separated
// segment). Vertical margins on a block child bail out, because
// margin collapsing between blocks is flow state this sum cannot
// restate.
//
//nolint:cyclop // blockSpineChildrenHeight keeps its decision branches together
func (e *engine) blockSpineChildrenHeight(node *html.Node, style ResolvedStyle) (float64, bool) {
	contentH := 0.0
	kids := node.Children

	for idx := 0; idx < len(kids); {
		kid := kids[idx]

		//nolint:nestif // the nested guard belongs with the block it protects
		if kid.Type == html.ElementNode {
			childStyle := e.stylePtr(kid)
			if childStyle.Display == cssDisplayNone {
				idx++

				continue
			}

			if isBlockAxisBlockChild(kid, *childStyle) {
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

				height, ok := e.blockCompressedHeight(kid, *childStyle)
				if !ok {
					return 0, false
				}

				contentH += height
				idx++

				continue
			}
		}

		runH, next, ok := e.blockAxisInlineRunHeight(kids, idx, style)
		if !ok {
			return 0, false
		}

		contentH += runH
		idx = next
	}

	return contentH, true
}

type blockAxisRunItem struct {
	node  *html.Node
	style ResolvedStyle
}

// blockAxisInlineRunHeight measures one inline run starting at
// kids[start]: consecutive text and inline-level nodes up to the
// next block child. Each br-separated segment with ink takes the
// tallest line height in it, raised to the parent strut; empty
// segments between breaks take the parent line height. It returns
// the index just past the run.
//
//nolint:cyclop,funlen // blockAxisInlineRunHeight keeps its decision branches together
func (e *engine) blockAxisInlineRunHeight(
	kids []*html.Node, start int, parentStyle ResolvedStyle,
) (float64, int, bool) {
	segments := [][]blockAxisRunItem{{}}
	endedWithBreak := false

	idx := start

	for idx < len(kids) {
		kid := kids[idx]

		if kid.Type == html.ElementNode {
			childStyle := e.stylePtr(kid)
			if childStyle.Display == cssDisplayNone {
				idx++

				continue
			}

			if isBlockAxisBlockChild(kid, *childStyle) {
				break
			}

			if kid.Name == "br" {
				segments = append(segments, nil)
				endedWithBreak = true
				idx++

				continue
			}

			segments[len(segments)-1] = append(segments[len(segments)-1], blockAxisRunItem{node: kid, style: *childStyle})
			endedWithBreak = false
			idx++

			continue
		}

		if kid.Type == html.TextNode {
			segments[len(segments)-1] = append(segments[len(segments)-1],
				blockAxisRunItem{node: kid, style: parentStyle})
			endedWithBreak = false
		}

		idx++
	}

	if len(segments) == 1 && len(segments[0]) == 0 {
		return 0, idx, true
	}

	parentLine := e.scalePt(lineHeightOf(&parentStyle))
	total := 0.0

	for segIdx, segment := range segments {
		if segIdx == len(segments)-1 && len(segment) == 0 && endedWithBreak {
			continue
		}

		lineH, ink, ok := e.blockAxisSegmentLineHeight(segment)
		if !ok {
			return 0, idx, false
		}

		switch {
		case !ink && len(segments) > 1:
			total += parentLine
		case ink:
			if lineH < parentLine {
				lineH = parentLine
			}

			total += lineH
		}
	}

	return total, idx, true
}

// blockAxisSegmentLineHeight returns the tallest line height and
// ink presence for one br-free inline segment. Only pure inline
// boxes and text are restated here; replaced elements, atomic
// inline-blocks, nested breaks, and preserved-break text bail out
// to the normal measure.
func (e *engine) blockAxisSegmentLineHeight(segment []blockAxisRunItem) (float64, bool, bool) {
	lineH := 0.0
	ink := false

	for _, item := range segment {
		itemH, itemInk, ok := e.blockAxisInlineItemMeasure(item.node, item.style)
		if !ok {
			return 0, false, false
		}

		if itemH > lineH {
			lineH = itemH
		}

		ink = ink || itemInk
	}

	return lineH, ink, true
}

//nolint:cyclop // blockAxisInlineItemMeasure keeps its decision branches together
func (e *engine) blockAxisInlineItemMeasure(node *html.Node, style ResolvedStyle) (float64, bool, bool) {
	switch node.Type {
	case html.TextNode:
		if strings.ContainsRune(node.Text, '\n') && blockAxisPreservesBreaks(style) {
			return 0, false, false
		}

		if !hasNonHTMLSpace(node.Text) {
			return 0, false, true
		}

		return e.scalePt(lineHeightOf(&style)), true, true
	case html.ElementNode:
		if style.Display == cssDisplayNone {
			return 0, false, true
		}

		if style.Display != cssDisplayInline || node.Name == "br" {
			return 0, false, false
		}

		switch node.Name {
		case cssTagImg, cssTagSVG, "video", "canvas", "input", iframeElementName:
			return 0, false, false
		}

		lineH := 0.0
		ink := false

		for _, child := range node.Children {
			childStyle := style
			if child.Type == html.ElementNode {
				childStyle = *e.stylePtr(child)
			}

			childH, childInk, ok := e.blockAxisInlineItemMeasure(child, childStyle)
			if !ok {
				return 0, false, false
			}

			if childH > lineH {
				lineH = childH
			}

			ink = ink || childInk
		}

		if ink {
			if own := e.scalePt(lineHeightOf(&style)); own > lineH {
				lineH = own
			}
		}

		return lineH, ink, true
	case html.NodeUnknown, html.CommentNode, html.DoctypeNode:
		return 0, false, true
	default:
		return 0, false, true
	}
}

func blockAxisPreservesBreaks(style ResolvedStyle) bool {
	switch style.WhiteSpace {
	case cssWhiteSpacePre, cssWhiteSpacePreWrap, cssWhiteSpacePreLine:
		return true
	}

	switch style.WhiteSpaceCollapse {
	case preserveBreaksKeyword, breakSpacesKeyword:
		return true
	default:
		return false
	}
}
