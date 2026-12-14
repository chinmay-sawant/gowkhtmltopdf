package convert

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
)

// advEdgeNone is the CSS keyword for a suppressed display value. Border
// tests share it as their expected none keyword.
const advEdgeNone = "none"

// bindOutlineNodes points the bridge boxes of res at the locally parsed DOM
// for every tag that can become an outline entry (h1..h6 and any element the
// cascade gave a bookmark-level). outline.Lookup matches headings by node
// pointer, and the bridge only owns throwaway nodes, so without this step the
// outline, TOC and heading links come out empty. Elements the cascade hides
// are skipped because Blinkless emits no box for them.
func bindOutlineNodes(root *html.Node, res *layout.Result, styles map[*html.Node]*layout.ResolvedStyle) {
	if root == nil || res == nil {
		return
	}

	wanted := outlineWantedTags(styles)

	local := make(map[string][]*html.Node, len(wanted))

	root.Walk(func(node *html.Node) {
		if node.Type != html.ElementNode {
			return
		}

		tag := strings.ToLower(node.Name)
		if !wanted[tag] || hiddenByCascade(node, styles) {
			return
		}

		local[tag] = append(local[tag], node)
	})

	res.BindNodesByTag(local)
}

func outlineWantedTags(styles map[*html.Node]*layout.ResolvedStyle) map[string]bool {
	wanted := map[string]bool{"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true}

	for node, sty := range styles {
		if sty != nil && sty.BookmarkLevel >= 0 && node != nil && node.Type == html.ElementNode {
			wanted[strings.ToLower(node.Name)] = true
		}
	}

	return wanted
}

func hiddenByCascade(node *html.Node, styles map[*html.Node]*layout.ResolvedStyle) bool {
	for current := node; current != nil; current = current.Parent {
		if sty := styles[current]; sty != nil && sty.Display == advEdgeNone {
			return true
		}
	}

	return false
}
