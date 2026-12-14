package html

import (
	"fmt"

	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pubstate"
)

func registerHTMLDoc() {
	pubstate.RegisterHTMLDoc(func(doc any) *blinkhtml.Document {
		parsed, ok := doc.(*Document)
		if !ok || parsed == nil {
			return nil
		}

		return parsed.doc
	})
}

// Document is one parsed HTML tree.
// The CSS package reads it. Callers do not see the engine node.
type Document struct {
	doc *blinkhtml.Document
}

// Element is one element found by id.
type Element struct {
	Tag  string
	ID   string
	Text string
}

// Parse parses UTF-8 HTML into a document the CSS package can style.
// A nil source is an empty document.
func Parse(source []byte) (*Document, error) {
	registerHTMLDoc()

	doc, err := blinkhtml.Parse(source)
	if err != nil {
		return nil, fmt.Errorf("html: parse: %w", err)
	}

	if doc == nil {
		return nil, errEmpty
	}

	return &Document{doc: doc}, nil
}

// Find returns the element with the given id.
// The text is the element's descendant text.
func (d *Document) Find(elementID string) (Element, bool) {
	if d == nil || d.doc == nil || elementID == "" {
		return Element{}, false //nolint:exhaustruct // no element was found
	}

	elem, ok := d.doc.Find(elementID)
	if !ok {
		return Element{}, false //nolint:exhaustruct // no element was found
	}

	return Element{
		Tag:  elem.Tag,
		ID:   elem.ID,
		Text: elem.Text,
	}, true
}
