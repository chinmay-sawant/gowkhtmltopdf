package layout

import (
	"context"
	"fmt"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

const (
	displayNone         = "none"
	borderBox           = "border-box"
	containerSize       = "size"
	containerInlineSize = "inline-size"
)

// findSizeContainer walks ancestors of n for the nearest size query container
// matching name (empty name = any size container). Elements without
// container-type size|inline-size are never registered, so size queries
// against name-only ancestors are rejected (no layout cycles).
func findSizeContainer(n *html.Node, name string, containers map[*html.Node]sizeContainer) (sizeContainer, bool) {
	for p := n.Parent; p != nil; p = p.Parent {
		info, ok := containers[p]
		if !ok {
			continue
		}

		if name == "" {
			return info, true
		}

		for _, nm := range strings.Fields(info.names) {
			if nm == name {
				return info, true
			}
		}
	}

	return sizeContainer{}, false //nolint:exhaustruct // intentional zero fields
}

// measureSizeContainers walks the tree top-down and records used content-box
// inline sizes for elements with container-type: inline-size|size. Widths are
// computed without children (size containment / as-if-empty for intrinsic
// contribution), matching buildBlock's definite-width rules.
//
//nolint:cyclop,wsl // recursive container measurement keeps the cancellation gate local.
func measureSizeContainersContext(
	ctx context.Context, root *html.Node, styles map[*html.Node]*ResolvedStyle, viewportW float64,
) (map[*html.Node]sizeContainer, error) {
	out := map[*html.Node]sizeContainer{}
	visited := 0

	var walk func(n *html.Node, availW float64) error
	walk = func(node *html.Node, availW float64) error {
		visited++
		if visited&63 == 0 && ctx != nil {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("layout: container measurement: %w", err)
			}
		}

		if node.Type != html.ElementNode {
			return nil
		}

		sty := styles[node]
		if sty == nil || sty.Display == displayNone {
			return nil
		}

		borderW := contentInlineSize(*sty, availW)
		if sty.ContainerType == containerInlineSize || sty.ContainerType == containerSize {
			block := -1.0

			if sty.ContainerType == containerSize {
				block = contentBlockSize(*sty)
			}

			out[node] = sizeContainer{
				inlineSize: borderW,
				blockSize:  block,
				fontSize:   sty.FontSize,
				names:      sty.ContainerName,
			}
		}

		childAvail := borderW
		for _, c := range node.Children {
			if err := walk(c, childAvail); err != nil {
				return err
			}
		}

		return nil
	}
	if root == nil {
		return out, nil
	}
	if err := walk(root, viewportW); err != nil {
		return nil, err
	}

	return out, nil
}

// contentInlineSize returns the used content-box inline size (pt) for a block
// given containing-block availW, mirroring buildBlock without laying out
// children. Size-contained boxes use this definite width for @container.
//
// PT-GO-19 parked: contentInlineSize/contentBaseInlineSize intentionally
// duplicate the width-resolution logic in layout.go:resolveBlockWidth /
// resolveDefiniteWidth. Container measurement runs on unscaled style lengths
// (pt as authored) for @container, while layout.go applies engine.scalePt
// zoom scaling and resolves auto margins. Sharing a single helper would
// either couple container measurement to engine state or silently drop
// scaling, so the duplication is kept and documented here.
func contentInlineSize(sty ResolvedStyle, availW float64) float64 {
	width, definite := contentBaseInlineSize(sty, availW)
	if definite && sty.BoxSizing != borderBox {
		width += sty.HorizChrome()
	}

	if sty.MinWidth > 0 && width < sty.MinWidth {
		width = sty.MinWidth
	}

	if sty.MaxWidth >= 0 && width > sty.MaxWidth {
		width = sty.MaxWidth
	}

	contentW := width - sty.HorizChrome()
	if contentW < 0 {
		contentW = 0
	}

	return contentW
}

// contentBlockSize returns the used content-box block size (pt, unscaled)
// for a container-type:size box, or a negative value when the block size is
// unknown at measure time. A definite authored height resolves directly
// (border-box heights lose vertical padding and border, absolute min/max
// clamp first). Auto and percentage heights fall back to the intrinsic
// sizes when set, then 0 for a size-contained box (container-type:size
// contains both axes), else unknown.
//
//nolint:cyclop // contentBlockSize keeps its decision branches together
func contentBlockSize(sty ResolvedStyle) float64 {
	//nolint:nestif // the nested guard belongs with the block it protects
	if sty.HeightPercent < 0 && sty.Height >= 0 {
		height := sty.Height

		if sty.MinHeight > 0 && height < sty.MinHeight {
			height = sty.MinHeight
		}

		if sty.MaxHeight >= 0 && height > sty.MaxHeight {
			height = sty.MaxHeight
		}

		if sty.BoxSizing == borderBox {
			height -= sty.PaddingTop + sty.PaddingBottom +
				sty.BorderTop.Width + sty.BorderBottom.Width
			if height < 0 {
				height = 0
			}
		}

		return height
	}

	if sty.ContainIntrinsicBlockSize >= 0 {
		return sty.ContainIntrinsicBlockSize
	}

	if sty.ContainIntrinsicHeight >= 0 {
		return sty.ContainIntrinsicHeight
	}

	if sty.ContainerType == containerSize {
		return 0
	}

	return -1
}

// contentBaseInlineSize resolves the specified width (auto → containing-block
// width minus margins) and whether the width is definite.
func contentBaseInlineSize(sty ResolvedStyle, availW float64) (float64, bool) {
	margL, margR := sty.MarginLeft, sty.MarginRight
	if sty.MarginLeftAuto {
		margL = 0
	}

	if sty.MarginRightAuto {
		margR = 0
	}

	width := availW - margL - margR
	if width < 0 {
		width = 0
	}

	switch {
	case sty.WidthPercent >= 0:
		if availW > 0 && availW < 1e12 {
			return availW * sty.WidthPercent / oneHundred, true
		}
	case sty.Width >= 0:
		return sty.Width, true
	}

	return width, false
}

// isSizeContainer reports whether the style establishes a size query container.
func isSizeContainer(st ResolvedStyle) bool {
	return st.ContainerType == containerInlineSize || st.ContainerType == containerSize
}
