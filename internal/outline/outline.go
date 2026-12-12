// Package outline builds the document outline (PDF bookmarks) from heading
// elements and their layout locations: collection, location lookup, sorting,
// level-stack tree construction, and the wkhtmltopdf-compatible --dump-outline
// XML. It is pure tree construction - converting canvas coordinates into PDF
// page space and wiring page object refs is the caller's job (internal/convert
// does it where the page geometry is known).
package outline

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// Location is the small neutral projection of layout geometry needed by the
// outline builder. Keeping this value type here avoids making outline depend
// on the layout package's Result and ElementLocation implementation types.
type Location struct {
	Node       *html.Node
	Page       int
	X, Y, W, H float64
}

// LocationReader is implemented by layout metadata and by tests or other
// callers that already have a compatible location value.
type LocationReader interface {
	NodeRef() *html.Node
	PageIndex() int
	Bounds() (float64, float64, float64, float64)
}

// Compile-time checks: Location satisfies the location reader seam.
var _ LocationReader = Location{} //nolint:exhaustruct // zero value proves the seam only

// NodeRef returns the associated HTML node.
func (l Location) NodeRef() *html.Node { return l.Node }

// PageIndex returns the location's zero-based page.
func (l Location) PageIndex() int { return l.Page }

// Bounds returns the canvas rectangle.
func (l Location) Bounds() (float64, float64, float64, float64) {
	return l.X, l.Y, l.W, l.H
}

// Heading is one outline entry: an h1..h6 element plus its layout location.
// X/Y/W/H are canvas coordinates (y grows downward from the top of the page
// content area) filled from a Location projection. Page stays object-local
// forever; DocPage is set exactly once during assembly and never mutated
// afterwards.
type Heading struct {
	Node    *html.Node
	Title   string
	Level   int // 1..6
	Page    int // 0-based page within the calling object's layout
	DocPage int // document-global page, filled once during assembly, never mutated afterwards
	X, Y    float64
	W, H    float64
	Anchor  string // synthetic __WKANCHOR_<base36>, stable across runs
	// Open is the used bookmark-state: true shows children by
	// default. CollectHeadings sets it from bookmark-state (inline
	// style or resolved props); a zero Heading is treated as open
	// only when built by collection.
	Open bool
}

// BookmarkProps carries resolved bookmark-* values for one heading
// node into collection. Set flags distinguish declared values from
// initial ones.
type BookmarkProps struct {
	Level    int
	LevelSet bool
	Label    string
	LabelSet bool
	Open     bool
	OpenSet  bool
}

// PageOf is the explicit ordering contract used when headings from more than
// one page-producing scope are combined. It returns the page number used for
// ordering, section lookup, and outline serialization; it does not mutate the
// heading. Use LocalPage for an object's local layout or DocumentPage for a
// flattened document view.
type PageOf func(*Heading) int

// LocalPage orders a heading by the page in its object's layout.
func LocalPage(h *Heading) int {
	if h == nil {
		return 0
	}

	return h.Page
}

// DocumentPage orders a heading by the page assigned during document
// assembly. Unlike the old Page/DocPage view convention, this accessor keeps
// the object-local Page field unchanged.
func DocumentPage(h *Heading) int {
	if h == nil {
		return 0
	}

	return h.DocPage
}

const (
	headingLevelH2 = 2
	headingLevelH3 = 3
	headingLevelH4 = 4
	headingLevelH5 = 5
	headingLevelH6 = 6
)

// headingLevel maps an element name to its outline level, 0 when it is not a
// heading. h1..h6 are accepted (h7..h9 are not part of the HTML vocabulary).
func headingLevel(name string) int {
	switch name {
	case "h1":
		return 1
	case "h2":
		return headingLevelH2
	case "h3":
		return headingLevelH3
	case "h4":
		return headingLevelH4
	case "h5":
		return headingLevelH5
	case "h6":
		return headingLevelH6
	}

	return 0
}

// parseBookmarkStyle reads bookmark-level, bookmark-label and
// bookmark-state from an inline style string.
//
//nolint:mnd // split limit and length count
func parseBookmarkStyle(styleAttr string, baseLevel int) (int, string, bool) {
	if styleAttr == "" {
		return baseLevel, "", true
	}

	lvl := baseLevel
	title := ""
	open := true

	for _, decl := range strings.Split(styleAttr, ";") {
		parts := strings.SplitN(decl, ":", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.ToLower(strings.TrimSpace(parts[0]))
		val := strings.TrimSpace(parts[1])
		lvl, title, open = applyBookmarkDecl(key, val, lvl, title, open)
	}

	return lvl, title, open
}

// applyBookmarkDecl applies one bookmark-* declaration to the running
// level, label, and open state from the inline style.
func applyBookmarkDecl(key, val string, lvl int, title string, open bool) (int, string, bool) {
	switch key {
	case "bookmark-level":
		if val == "none" {
			lvl = 0
		} else if n, err := strconv.Atoi(val); err == nil && n >= 0 {
			lvl = n
		}
	case "bookmark-label":
		title = strings.Trim(val, "'\"")
	case "bookmark-state":
		if strings.EqualFold(val, "closed") {
			open = false
		} else if strings.EqualFold(val, "open") {
			open = true
		}
	}

	return lvl, title, open
}

// unquoteBookmarkLabel reduces a resolved bookmark-label value to a
// plain title: a quoted string unwraps, none falls back to element
// text.
func unquoteBookmarkLabel(label string) string {
	trimmed := strings.TrimSpace(label)
	if trimmed == "" || strings.EqualFold(trimmed, "none") {
		return ""
	}

	if len(trimmed) >= 2 && (trimmed[0] == '"' || trimmed[0] == '\'') &&
		trimmed[len(trimmed)-1] == trimmed[0] {
		return trimmed[1 : len(trimmed)-1]
	}

	if strings.ContainsAny(trimmed, " \t\"'()") {
		return ""
	}

	return trimmed
}

// CollectHeadings walks root in document order and returns one Heading per
// h1..h6 element with its whitespace-collapsed text title. Location fields
// are zero until Lookup runs.
func CollectHeadings(root *html.Node) []*Heading {
	return CollectHeadingsWithProps(root, nil)
}

// CollectHeadingsWithProps is CollectHeadings with resolved
// bookmark-* values from the cascade. Declared resolved values win
// over the inline style attribute; unset resolved values fall back
// to it.
func CollectHeadingsWithProps(root *html.Node, propsFor func(*html.Node) BookmarkProps) []*Heading {
	if root == nil {
		return nil
	}

	var out []*Heading

	root.Walk(func(node *html.Node) {
		if node.Type != html.ElementNode {
			return
		}

		lvl, title, open := parseBookmarkStyle(node.Attribute("style"), headingLevel(node.Name))

		lvl, title, open = applyBookmarkProps(node, propsFor, lvl, title, open)

		if lvl <= 0 {
			return
		}

		if title == "" {
			title = CollapseWS(node.TextContent())
		}

		out = append(out, &Heading{ //nolint:exhaustruct // intentional zero/partial fields
			Node:  node,
			Title: title,
			Level: lvl,
			Open:  open,
		})
	})

	return out
}

// applyBookmarkProps overlays resolved bookmark-* cascade values on the
// inline-style level, label, and open state. A nil propsFor keeps the
// inline values unchanged.
func applyBookmarkProps(
	node *html.Node, propsFor func(*html.Node) BookmarkProps, lvl int, title string, open bool,
) (int, string, bool) {
	if propsFor == nil {
		return lvl, title, open
	}

	props := propsFor(node)

	if props.LevelSet {
		lvl = props.Level
	}

	if props.LabelSet {
		if label := unquoteBookmarkLabel(props.Label); label != "" {
			title = label
		}
	}

	if props.OpenSet {
		open = props.Open
	}

	return lvl, title, open
}

// Lookup fills Page/X/Y/W/H of each heading whose node appears in locs
// (matched by node pointer) and returns the headings that have a location.
// Headings without a location are skipped: they were laid out as display:none
// or never emitted a box.
func Lookup[T LocationReader](headings []*Heading, locs []T) []*Heading {
	byNode := make(map[*html.Node]Location, len(locs))

	for _, l := range locs {
		x, y, w, h := l.Bounds()
		node := l.NodeRef()
		byNode[node] = Location{
			Node: node, Page: l.PageIndex(), X: x, Y: y, W: w, H: h,
		}
	}

	out := make([]*Heading, 0, len(headings))

	for _, heading := range headings {
		l, ok := byNode[heading.Node]
		if !ok {
			continue
		}

		heading.Page, heading.X, heading.Y, heading.W, heading.H = l.Page, l.X, l.Y, l.W, l.H
		out = append(out, heading)
	}

	return out
}

// AssignAnchors gives every heading a stable synthetic anchor of the form
// __WKANCHOR_<base36 index> in document order. The TOC uses these anchors for
// its forward links, so they must not depend on the outline depth or on any
// page-numbering iteration.
func AssignAnchors(headings []*Heading) {
	for i, h := range headings {
		h.Anchor = "__WKANCHOR_" + strconv.FormatInt(int64(i), 36)
	}
}

// Node is one node of the built outline tree.
type Node struct {
	Heading  *Heading
	Children []*Node
}

// Options controls tree construction.
type Options struct {
	// MaxDepth is the deepest heading level kept; headings (after clamping)
	// deeper than MaxDepth are dropped from the tree. 0 keeps everything.
	MaxDepth int
	// Exclude drops headings whose node matches any selector (css.Match).
	// Callers pass --exclude-from-outline selectors here; object-level
	// gates (UseOutline / IncludeInOutline) filter before CollectHeadings.
	Exclude []css.Selector
}

// errNegativeMaxDepth is the static base for negative MaxDepth rejections.
var errNegativeMaxDepth = errors.New("outline: MaxDepth must be non-negative")

// Validate rejects option values that would silently change tree
// construction. A negative MaxDepth would be treated as "keep everything"
// (only positive values gate depth), so it fails fast instead.
func (o Options) Validate() error {
	if o.MaxDepth < 0 {
		return fmt.Errorf("%w, got %d", errNegativeMaxDepth, o.MaxDepth)
	}

	return nil
}

// SortHeadings brings headings into the order used by the tree, the TOC and
// the section lookup: page, y-down within a page, then x.
func SortHeadings(hs []*Heading) {
	SortHeadingsBy(hs, LocalPage)
}

// SortHeadingsBy sorts headings using pageOf without changing any Heading
// fields. This is the preferred API for flattened multi-object outlines.
func SortHeadingsBy(hs []*Heading, pageOf PageOf) {
	pageOf = normalizePageOf(pageOf)

	sort.SliceStable(hs, func(i, j int) bool {
		leftH, rightH := hs[i], hs[j]
		leftPage, rightPage := pageOf(leftH), pageOf(rightH)

		if leftPage != rightPage {
			return leftPage < rightPage
		}

		leftY, rightY := headingY(leftH), headingY(rightH)
		if leftY != rightY {
			return leftY < rightY
		}

		return headingX(leftH) < headingX(rightH)
	})
}

// headingY returns the heading's Y coordinate, 0 for a nil heading.
func headingY(h *Heading) float64 {
	if h == nil {
		return 0
	}

	return h.Y
}

// headingX returns the heading's X coordinate, 0 for a nil heading.
func headingX(h *Heading) float64 {
	if h == nil {
		return 0
	}

	return h.X
}

// SectionOf mirrors the wkhtmltopdf outline cache: section = first heading at
// or before page, subsection = last. Headings must be in SortHeadings order.
func SectionOf(hs []*Heading, page int) (string, string) {
	return SectionOfBy(hs, page, LocalPage)
}

// SectionOfBy returns the section/subsection for page using the supplied
// explicit ordering accessor. The input must already be sorted with the same
// accessor.
func SectionOfBy(headings []*Heading, page int, pageOf PageOf) (string, string) {
	pageOf = normalizePageOf(pageOf)

	lastIndex := sort.Search(len(headings), func(index int) bool {
		return pageOf(headings[index]) > page
	})
	if lastIndex == 0 {
		return "", ""
	}

	first, last := headings[0], headings[lastIndex-1]

	if first != nil && last != nil {
		return first.Title, last.Title
	}

	if first != nil {
		return first.Title, ""
	}

	if last != nil {
		return "", last.Title
	}

	return "", ""
}

// BuildTree sorts headings by (page, y, x) - within a page, y-down order so a
// heading higher on the page comes first - and assembles them into a
// level-stack tree whose root children are the top-level headings.
//
// Heuristic for non-monotonic sequences: a heading at level L becomes a child
// of the nearest previous heading with level < L; when the level jumps up by
// more than one (e.g. an h4 directly under an h2, with no h3 in between) the
// heading's depth is clamped to previous+1 so the tree stays connected and
// never skips levels. Titles, anchors and sort order are unaffected by the
// clamp.
func BuildTree(headings []*Heading, opts Options) (*Node, error) {
	return BuildTreeBy(headings, opts, LocalPage)
}

// BuildTreeBy builds an outline tree using pageOf for ordering. The accessor
// is carried explicitly instead of requiring callers to copy document-global
// pages into Heading.Page.
func BuildTreeBy(headings []*Heading, opts Options, pageOf PageOf) (*Node, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}

	pageOf = normalizePageOf(pageOf)
	sel := make([]*Heading, 0, len(headings))

	for _, heading := range headings {
		if matchAny(opts.Exclude, heading.Node) {
			continue
		}

		sel = append(sel, heading)
	}

	SortHeadingsBy(sel, pageOf)

	root := &Node{} //nolint:exhaustruct // intentional zero/partial fields
	stack := []*Node{root}
	stackLevel := []int{0}

	for _, heading := range sel {
		lvl := heading.Level
		if lvl > stackLevel[len(stackLevel)-1]+1 {
			lvl = stackLevel[len(stackLevel)-1] + 1 // clamp non-monotonic jump
		}

		if opts.MaxDepth > 0 && lvl > opts.MaxDepth {
			continue
		}

		for stackLevel[len(stackLevel)-1] >= lvl {
			stack = stack[:len(stack)-1]
			stackLevel = stackLevel[:len(stackLevel)-1]
		}

		child := &Node{Heading: heading} //nolint:exhaustruct // intentional zero/partial fields
		stack[len(stack)-1].Children = append(stack[len(stack)-1].Children, child)
		stack = append(stack, child)
		stackLevel = append(stackLevel, lvl)
	}

	return root, nil
}

// Flatten returns the tree's nodes in depth-first document order - the order
// the TOC lists its entries in, with each node's clamped level.
func (n *Node) Flatten() []*Node {
	var out []*Node

	var walk func(n *Node)
	walk = func(n *Node) {
		out = append(out, n)

		for _, child := range n.Children {
			walk(child)
		}
	}
	walk(n)

	return out
}

// DumpOutlineXML renders the tree in the wkhtmltopdf --dump-outline XML
// format, namespace http://wkhtmltopdf.org/outline. Pages are 1-based; link
// and backLink attributes carry the heading's synthetic anchor. Valid XML,
// no CDATA.
func DumpOutlineXML(root *Node) []byte {
	return DumpOutlineXMLBy(root, 0, LocalPage)
}

// DumpOutlineXMLOffset is DumpOutlineXML with a page offset (e.g. TOC page
// count) added to every item's page number so dump matches final PDF pages.
func DumpOutlineXMLOffset(root *Node, pageOffset int) []byte {
	return DumpOutlineXMLBy(root, pageOffset, LocalPage)
}

// DumpOutlineXMLBy serializes an outline using pageOf for the 1-based page
// attribute. It is the explicit counterpart to the legacy local-page helper.
func DumpOutlineXMLBy(root *Node, pageOffset int, pageOf PageOf) []byte {
	pageOf = normalizePageOf(pageOf)

	var buf bytes.Buffer

	buf.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	buf.WriteString("<outline xmlns=\"http://wkhtmltopdf.org/outline\">\n")
	dumpNode(root, &buf, 1, pageOffset, pageOf)
	buf.WriteString("</outline>\n")

	return append([]byte(nil), buf.Bytes()...)
}

func dumpNode(node *Node, buf *bytes.Buffer, depth, pageOffset int, pageOf PageOf) {
	pad := strings.Repeat("  ", depth)

	for _, child := range node.Children {
		heading := child.Heading
		if heading == nil {
			continue
		}

		buf.WriteString(pad)
		buf.WriteString("<item title=\"")
		buf.WriteString(xmlEscape(heading.Title))
		buf.WriteString("\" page=\"")
		buf.WriteString(strconv.Itoa(pageOf(heading) + 1 + pageOffset))
		buf.WriteString("\" link=\"")
		buf.WriteString(heading.Anchor)
		buf.WriteString("\" backLink=\"")
		buf.WriteString(heading.Anchor)

		if len(child.Children) == 0 {
			buf.WriteString("\"/>\n")

			continue
		}

		buf.WriteString("\">\n")
		dumpNode(child, buf, depth+1, pageOffset, pageOf)
		buf.WriteString(pad)
		buf.WriteString("</item>\n")
	}
}

func normalizePageOf(pageOf PageOf) PageOf {
	if pageOf == nil {
		return LocalPage
	}

	return pageOf
}

func matchAny(sels []css.Selector, n *html.Node) bool {
	for _, s := range sels {
		if css.Match(s, n) {
			return true
		}
	}

	return false
}

// CollapseWS collapses whitespace runs (space, tab, newline, CR, form feed)
// to a single space and trims leading/trailing spaces. Shared by outline
// title collection; convert may reuse for document titles and similar.
func CollapseWS(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// xmlEscape escapes the five XML special characters.
func xmlEscape(text string) string {
	var buf strings.Builder

	for _, runeVal := range text {
		switch runeVal {
		case '&':
			buf.WriteString("&amp;")
		case '<':
			buf.WriteString("&lt;")
		case '>':
			buf.WriteString("&gt;")
		case '"':
			buf.WriteString("&quot;")
		case '\'':
			buf.WriteString("&apos;")
		default:
			buf.WriteRune(runeVal)
		}
	}

	return buf.String()
}
