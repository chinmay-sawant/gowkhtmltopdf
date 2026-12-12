package convert

import (
	"io"
	"sort"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/convert/prepare"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/line"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/outline"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

// objectPlacement holds document page indices filled after paint / TOC
// assembly. Load-time fields stay on objectState; these mutate as the
// pipeline places the object into the final page set.
//
// Lifecycle:
//   - pages, offset: set in renderObject after body paint (pre-TOC reorder)
//   - start: set after TOC reorder (tocs: assembly positions; bodies: tocTotal+offset)
//   - TOC objects use tocPages for count; start is set at paint then rewritten
//     when TOC pages move to the front.
type objectPlacement struct {
	pages  int // body: number of painted pages
	offset int // body: body-global index of the first page (pre-TOC reorder)
	start  int // final document page index of the first page (post-reorder)
}

// objectState is the per-object state gathered during the loading loop and
// consumed by the TOC, outline, link and header/footer passes. Body objects
// carry headings/layout; TOC objects carry their effective TOC settings and
// the generated page layout.
//
// Fields are grouped by lifecycle:
//   - identity / settings: obj, idx, isTOC, header, footer, repl, toc, media, …
//   - load-time resources: registry, base, lp, imagesFn, geom, headerHTML/footerHTML
//   - body content: navigation, headings
//   - TOC content: tocPages, tocRoot, tocRes
//   - placement (post-paint): embedded objectPlacement (pages, offset, start)
type objectState struct {
	obj   *settings.PdfObject
	idx   int // 0-based object index (messages use idx+1)
	isTOC bool

	geom   hfGeom
	header settings.HeaderFooter
	footer settings.HeaderFooter
	repl   map[string]string // merged --replace map (header+footer)
	toc    settings.TableOfContent

	headerHTML *htmlHFLayout
	footerHTML *htmlHFLayout

	// registry is the opt-in font registry (--font-path / body @font-face)
	// shared with nested HTML HF layout so HF can resolve the same faces.
	// effectiveMargins returns the HF-extended registry; callers assign it
	// explicitly (see renderObject handshake).
	registry      *pdf.Registry
	resources     prepare.ResourceContext
	imagesEnabled bool

	base     string
	lp       settings.LoadPage
	media    string // layout CSS media ("print", "screen", …)
	imagesFn func(src string) ([]byte, error)
	doctitle string // <title> of the object document

	// body objects. navigation is the post-paint projection needed by later
	// link passes; it intentionally does not retain the full layout result.
	navigation bodyNavigation
	headings   []*outline.Heading

	// TOC objects:
	tocPages int
	tocRoot  *html.Node
	tocRes   *layout.Result

	// Document placement (pages/offset/start); see objectPlacement.
	objectPlacement
}

// docTitle extracts the <title> element text of a document, or "".
func docTitle(root *html.Node) string {
	if root == nil {
		return ""
	}

	if t := root.TextContentOf("title"); t != "" {
		return outline.CollapseWS(t)
	}

	return ""
}

// docLang extracts the lang attribute from the html root element, or "".
func docLang(root *html.Node) string {
	if root == nil {
		return ""
	}

	if root.Type == html.ElementNode {
		if l := root.Attribute("lang"); l != "" {
			return l
		}

		if l := root.Attribute("xml:lang"); l != "" {
			return l
		}
	}

	for _, child := range root.Children {
		if child.Type == html.ElementNode && child.Name == "html" {
			if l := child.Attribute("lang"); l != "" {
				return l
			}

			if l := child.Attribute("xml:lang"); l != "" {
				return l
			}
		}
	}

	return ""
}

// collectObjectHeadings gathers the h1..h6 elements of one painted object and
// matches them against the layout locations. Page stays object-local (from
// Lookup); DocPage is filled once in flatHeadings. Objects opted out of the
// outline (UseOutline/IncludeInOutline false) are dropped here.
func collectObjectHeadings(
	root *html.Node, res *layout.Result, obj settings.PdfObject, styles map[*html.Node]*layout.ResolvedStyle,
) []*outline.Heading {
	if !obj.UseOutline || !obj.IncludeInOutline {
		return nil
	}

	hsVal := outline.CollectHeadingsWithProps(root, func(node *html.Node) outline.BookmarkProps {
		resolvedStyle := styles[node]
		if resolvedStyle == nil {
			return outline.BookmarkProps{} //nolint:exhaustruct // unset sentinel
		}

		props := outline.BookmarkProps{ //nolint:exhaustruct // OpenSet resolved below
			Label:    resolvedStyle.BookmarkLabel,
			LabelSet: resolvedStyle.BookmarkLabel != "",
			Open:     resolvedStyle.BookmarkState != "closed",
			OpenSet:  true,
		}
		if resolvedStyle.BookmarkLevel >= 0 {
			props.Level = resolvedStyle.BookmarkLevel
			props.LevelSet = true
		}

		return props
	})

	hsVal = outline.Lookup(hsVal, res.Locations)

	if len(hsVal) == 0 {
		return nil
	}

	return hsVal
}

// parseExcludeSelectors parses --exclude-from-outline selector strings into
// css.Selector values for outline.Options.Exclude (matching lives in outline).
func parseExcludeSelectors(specs []string, log io.Writer) []css.Selector {
	var out []css.Selector

	for _, s := range specs {
		sels, ok := css.ParseSelectors(s)
		if !ok || len(sels) == 0 {
			line.Emit(log, line.Warn, "ignoring invalid --exclude-from-outline selector %q", s)

			continue
		}

		out = append(out, sels...)
	}

	return out
}

// flatHeadings concatenates the per-object heading lists in object order,
// sets DocPage once (body-global), assigns stable synthetic anchors, and
// sorts by document page order.
func flatHeadings(bodies []*objectState) []*outline.Heading {
	var all []*outline.Heading

	for _, st := range bodies {
		for _, h := range st.headings {
			h.DocPage = st.offset + h.Page
			all = append(all, h)
		}
	}

	outline.AssignAnchors(all)
	// Document order by the explicit DocPage field. The object-local Page field
	// remains unchanged for page-local layout and header/footer semantics.
	sort.SliceStable(all, func(i, j int) bool {
		flag, buf := all[i], all[j]
		if flag.DocPage != buf.DocPage {
			return flag.DocPage < buf.DocPage
		}

		if flag.Y != buf.Y {
			return flag.Y < buf.Y
		}

		return flag.X < buf.X
	})

	return all
}

// bodyStateFor returns the body object whose page span contains the body
// page index (body-global / DocPage), or nil.
func bodyStateFor(bodies []*objectState, page int) *objectState {
	for _, st := range bodies {
		if page >= st.offset && page < st.offset+st.pages {
			return st
		}
	}

	return nil
}

// headingStructIdentity maps collected outline headings to the document's
// heading structure elements. The two lists diverge when objects opt out of
// the outline (a cover h1 defaults IncludeInOutline=false) while layout tags
// every painted h1-h6, so equal-length lists align positionally and unequal
// lists align by page identity. Outline items and TOC link structure
// destinations share this one rule.
func headingStructIdentity(doc *pdf.Document, bodies []*objectState,
	tocTotal int) map[*outline.Heading]*pdf.StructElem {
	if doc == nil {
		return nil
	}

	allHeadings := flatHeadings(bodies)
	if len(allHeadings) == 0 {
		return nil
	}

	headingElems := doc.HeadingStructElems()
	if len(headingElems) == 0 {
		return nil
	}

	if len(allHeadings) == len(headingElems) {
		return headingIdentityByIndex(allHeadings, headingElems)
	}

	return headingIdentityByPage(doc, allHeadings, headingElems, tocTotal)
}

// headingIdentityByIndex pairs headings with structure elements positionally
// when the two lists are the same length.
func headingIdentityByIndex(headings []*outline.Heading, elems []*pdf.StructElem) map[*outline.Heading]*pdf.StructElem {
	out := make(map[*outline.Heading]*pdf.StructElem, len(headings))

	for i, heading := range headings {
		out[heading] = elems[i]
	}

	return out
}

// headingIdentityByPage aligns headings to structure elements when the lists
// have different lengths. Counts diverge when objects opt out of the outline,
// so both sides walk document page order: skip elements on earlier pages (an
// excluded cover h1), match on the heading's page, and leave later-page
// elements for the headings that own them.
func headingIdentityByPage(
	doc *pdf.Document, headings []*outline.Heading, elems []*pdf.StructElem, tocTotal int,
) map[*outline.Heading]*pdf.StructElem {
	pageOrder := make(map[*pdf.Page]int, doc.PageCount())

	for i := range doc.PageCount() {
		pageOrder[doc.PageAt(i)] = i
	}

	out := make(map[*outline.Heading]*pdf.StructElem, len(headings))
	elemIdx := 0

	for _, heading := range headings {
		targetPos, ok := pageOrder[doc.PageAt(tocTotal+heading.DocPage)]
		if !ok {
			continue
		}

		elem, next := nextHeadingStructElem(elems, elemIdx, targetPos, pageOrder)
		if elem != nil {
			out[heading] = elem
		}

		elemIdx = next
	}

	return out
}

// nextHeadingStructElem walks elements forward from start to find the one on
// targetPos. It returns nil when the next element is on a later page (the
// caller retries with the following heading) or when the list is exhausted,
// plus the index to resume from.
func nextHeadingStructElem(
	elems []*pdf.StructElem, start, targetPos int, pageOrder map[*pdf.Page]int,
) (*pdf.StructElem, int) {
	for idx := start; idx < len(elems); idx++ {
		pos, ok := pageOrder[elems[idx].Page]
		if !ok {
			continue
		}

		if pos < targetPos {
			continue
		}

		if pos == targetPos {
			return elems[idx], idx + 1
		}

		return nil, idx
	}

	return nil, len(elems)
}

// emitOutline converts the outline tree (canvas coordinates) into pdf.Outline
// nodes with final page refs and PDF (y-up) coordinates. The root is a
// container for the top-level headings, as pdf.Document.SetOutline expects.
// Tree headings retain object-local Page and carry document-global DocPage.
// For PDF/UA-2, heading StructElems are matched in document order so outline
// items can carry /SD (structure destination) references.
func emitOutline(doc *pdf.Document, tree *outline.Node, bodies []*objectState, tocTotal int) *pdf.Outline {
	root := &pdf.Outline{} //nolint:exhaustruct // intentional zero-value fields

	headingMap := headingStructIdentity(doc, bodies, tocTotal)

	var conv func(n *outline.Node) *pdf.Outline

	conv = func(num *outline.Node) *pdf.Outline {
		hVal := num.Heading
		obj := &pdf.Outline{Title: hVal.Title, Closed: !hVal.Open} //nolint:exhaustruct // intentional zero-value fields

		docPage := hVal.DocPage
		if stVal := bodyStateFor(bodies, docPage); stVal != nil {
			locPage := docPage - stVal.offset
			obj.PageRef = doc.PageRef(tocTotal + docPage)
			loc := layout.ElementLocation{ //nolint:exhaustruct // intentional zero-value fields
				Page: locPage, X: hVal.X, Y: hVal.Y, W: hVal.W, H: hVal.H,
			}

			obj.X, obj.Y = stVal.geom.pdfXY(loc)
		}

		if elem, ok := headingMap[hVal]; ok {
			obj.StructElem = elem
		}

		for _, c := range num.Children {
			obj.Children = append(obj.Children, conv(c))
		}

		return obj
	}

	for _, c := range tree.Children {
		root.Children = append(root.Children, conv(c))
	}

	return root
}
