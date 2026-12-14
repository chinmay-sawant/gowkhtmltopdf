package pdfpaint

import (
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdfdom"
)

type headingBookmarkMeta struct {
	tag      string
	text     string
	level    int
	levelSet bool
	label    string
	labelSet bool
	open     bool
}

// OutlineHeading is one heading or bookmark-level element carried across the
// Blinkless bridge with its final paginated location.
type OutlineHeading struct {
	Node       *pdfdom.Node
	Tag        string
	Text       string
	Level      int
	LevelSet   bool
	Label      string
	LabelSet   bool
	Open       bool
	Page       int
	X, Y, W, H float64
}

func recordBlinklessHeadingMeta(res *Result, meta *blinklayout.PaginationMeta) {
	if res == nil || meta == nil || len(meta.Boxes) != len(res.boxes) {
		return
	}

	for idx := range meta.Boxes {
		pageBox := &meta.Boxes[idx]
		if !isBlinklessHeadingBox(pageBox) {
			continue
		}

		boxNode := res.boxes[idx]
		if boxNode == nil || boxNode.node == nil {
			continue
		}

		if res.headingMeta == nil {
			res.headingMeta = make(map[*pdfdom.Node]headingBookmarkMeta)
		}

		res.headingMeta[boxNode.node] = headingBookmarkMeta{
			tag:      pageBox.Tag,
			text:     pageBox.HeadingText,
			level:    pageBox.BookmarkLevel,
			levelSet: pageBox.BookmarkLevelSet,
			label:    pageBox.BookmarkLabel,
			labelSet: pageBox.BookmarkLabelSet,
			open:     !pageBox.BookmarkStateClosed,
		}
	}
}

func isBlinklessHeadingBox(pageBox *blinklayout.PrintBox) bool {
	if pageBox.BookmarkLevelSet {
		return true
	}

	switch pageBox.Tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	default:
		return false
	}
}

// OutlineHeadings returns the document's heading and CSS bookmark entries in
// paginated location order, populated directly from Blinkless PrintBox metadata.
func (res *Result) OutlineHeadings() []OutlineHeading {
	if res == nil || len(res.headingMeta) == 0 || len(res.Locations) == 0 {
		return nil
	}

	out := make([]OutlineHeading, 0, len(res.headingMeta))

	for _, loc := range res.Locations {
		meta, ok := res.headingMeta[loc.Node]
		if !ok {
			continue
		}

		out = append(out, OutlineHeading{
			Node:     loc.Node,
			Tag:      meta.tag,
			Text:     meta.text,
			Level:    meta.level,
			LevelSet: meta.levelSet,
			Label:    meta.label,
			LabelSet: meta.labelSet,
			Open:     meta.open,
			Page:     loc.Page,
			X:        loc.X,
			Y:        loc.Y,
			W:        loc.W,
			H:        loc.H,
		})
	}

	return out
}
