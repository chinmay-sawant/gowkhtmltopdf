// Package pdfdom provides the minimal element-node, CSS length, and outline
// selector helpers shared by internal/outline, internal/pdfpaint, and
// internal/convert after removing the legacy local HTML/CSS engine.
package pdfdom

import "strings"

// NodeType classifies a lightweight DOM node carried across the Blinkless
// pagination bridge and outline builder.
type NodeType uint8

const (
	NodeUnknown NodeType = iota
	ElementNode
	TextNode
	CommentNode
	DoctypeNode
)

// Node is a minimal DOM element or text node carried on bridged layout boxes
// for PDF/UA tagging, internal link targets, and outline/TOC assembly.
type Node struct {
	Type     NodeType
	Name     string
	Attrs    map[string]string
	Text     string
	Parent   *Node
	Children []*Node
}

// Attribute returns the named attribute value, or "" when absent.
func (n *Node) Attribute(name string) string {
	if n == nil || len(n.Attrs) == 0 {
		return ""
	}

	return n.Attrs[name]
}

// HasClass reports whether className appears in the node's space-separated
// class attribute.
func (n *Node) HasClass(className string) bool {
	if n == nil || className == "" {
		return false
	}

	for _, tok := range strings.Fields(n.Attribute("class")) {
		if tok == className {
			return true
		}
	}

	return false
}

// TextContent returns the concatenated text of n and all descendants.
func (n *Node) TextContent() string {
	if n == nil {
		return ""
	}

	if n.Type == TextNode {
		return n.Text
	}

	var buf strings.Builder

	var walk func(*Node)
	walk = func(cur *Node) {
		if cur == nil {
			return
		}

		if cur.Type == TextNode {
			buf.WriteString(cur.Text)

			return
		}

		for _, child := range cur.Children {
			walk(child)
		}
	}

	walk(n)

	return buf.String()
}

// Walk visits n and its descendants in document preorder.
func (n *Node) Walk(visit func(*Node)) {
	if n == nil || visit == nil {
		return
	}

	visit(n)

	for _, child := range n.Children {
		child.Walk(visit)
	}
}
