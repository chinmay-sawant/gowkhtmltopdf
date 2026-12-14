// Package pubstate lets the public html, css, and layout packages share
// one parsed Blinkless tree without putting Blinkless types in their exported
// signatures. Each public package registers a reader from init/entry. The other
// packages call the reader. There is no map, so a document can be
// garbage-collected.
package pubstate

import (
	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
)

// Styled is the cascade result the layout package reads.
type Styled struct {
	Doc      *blinkcss.Document
	Media    string
	WidthPx  int
	HeightPx int
	Focus    string
	Hover    string
	Active   string
}

// The readers are package state because html, css, and layout cannot share
// unexported fields without an import cycle, and an exported field would
// leak the engine document type. Parse and Apply replace them with the same
// functions. After that they are only read.
//
//nolint:gochecknoglobals // registration point for the public engine packages
var (
	readHTMLDoc func(any) *blinkhtml.Document
	readStyled  func(any) (Styled, bool)
)

// RegisterHTMLDoc stores the reader for a public HTML document.
func RegisterHTMLDoc(fn func(any) *blinkhtml.Document) {
	readHTMLDoc = fn
}

// HTMLDoc returns the Blinkless HTML document for a public HTML document.
// A nil document or a missing reader returns nil.
func HTMLDoc(doc any) *blinkhtml.Document {
	if doc == nil || readHTMLDoc == nil {
		return nil
	}

	return readHTMLDoc(doc)
}

// RegisterStyled stores the reader for a public CSS document.
func RegisterStyled(fn func(any) (Styled, bool)) {
	readStyled = fn
}

// StyledOf returns the cascade result for a public CSS document.
func StyledOf(doc any) (Styled, bool) {
	if doc == nil || readStyled == nil {
		return Styled{}, false //nolint:exhaustruct // no styled document is registered
	}

	return readStyled(doc)
}
