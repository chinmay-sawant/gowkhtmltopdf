package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// BindNodesByTag rewires bridge boxes onto nodes of the locally parsed DOM.
//
// ResultFromBlinkless builds throwaway html.Node values because the Blinkless
// DOM is a different type. The outline and TOC code still keys headings by
// local *html.Node, so Result.Locations never matched them. For each tag in
// local, when the number of bridge boxes with that tag equals the number of
// local nodes, the k-th box maps to the k-th local node (both in document
// order). Box nodes stay synthetic, because pagination walks Parent chains
// that only exist inside the synthetic tree; only Result.Locations reports the
// local node. A tag whose counts disagree is left alone, which keeps the old
// behavior instead of binding to the wrong element.
func (res *Result) BindNodesByTag(local map[string][]*html.Node) {
	if res == nil || len(local) == 0 {
		return
	}

	byTag := make(map[string][]*box, len(local))

	for _, boxNode := range res.boxes {
		if boxNode == nil || boxNode.node == nil {
			continue
		}

		tag := strings.ToLower(boxNode.node.Name)
		if _, wanted := local[tag]; wanted {
			byTag[tag] = append(byTag[tag], boxNode)
		}
	}

	for tag, boxes := range byTag {
		nodes := local[tag]
		if len(nodes) != len(boxes) {
			continue
		}

		res.bindTagBoxes(boxes, nodes)
	}
}

func (res *Result) bindTagBoxes(boxes []*box, nodes []*html.Node) {
	for idx, boxNode := range boxes {
		if res.locNode == nil {
			res.locNode = make(map[*html.Node]*html.Node)
		}

		res.locNode[boxNode.node] = nodes[idx]
	}
}

// locationNode returns the local DOM node bound to a box node, or the box
// node itself when nothing was bound.
func (res *Result) locationNode(n *html.Node) *html.Node {
	if bound, ok := res.locNode[n]; ok {
		return bound
	}

	return n
}
