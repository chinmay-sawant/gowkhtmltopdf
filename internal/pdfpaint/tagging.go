package pdfpaint

import (
	"fmt"
	"sort"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdfdom"
)

// structureContext tracks sequential document structure state during layout box walking.
type structureContext struct {
	lastHeadingLevel int
}

func isSemanticOp(kind OpKind) bool {
	return kind == OpText || kind == OpBullet || kind == OpImage
}

const (
	scopeColumn = "Column"
	scopeRow    = "Row"
	scopeBoth   = "Both"
)

// buildStructureTree creates the PDF/UA logical structure tree from the
// laid-out box tree and assigns StructElems directly onto display-list ops.
// Returns an error if a compliance rule is violated (e.g. <img> missing alt).
func buildStructureTree(doc *pdf.Document, res *Result) error {
	if doc == nil || !doc.IsUA() || res == nil {
		return nil
	}

	rootElem := doc.CreateStructTreeRoot()
	if rootElem == nil {
		return nil
	}

	var docElem *pdf.StructElem
	if len(rootElem.Children) > 0 && rootElem.Children[0].Tag == pdf.StructDocument {
		docElem = rootElem.Children[0]
	} else {
		docElem = rootElem.NewChild(pdf.StructDocument)
	}

	sctx := &structureContext{lastHeadingLevel: 0}

	if res.root != nil {
		if err := walkBoxForStructure(res.root, docElem, res.Ops, doc, sctx); err != nil {
			return err
		}
	}

	// The ops now carry document-owned structure elements. A later non-UA
	// repaint must clear them before reuse.
	res.hasStructElems = true

	return associateUnmappedOps(doc, res.Ops, docElem)
}

// clearStructureElements removes document-owned tags before a result is
// painted into another document. Paint rebuilds the tree for each destination.
func clearStructureElements(ops []Op) {
	for idx := range ops {
		ops[idx].setStructElem(nil)
	}
}

// associateUnmappedOps associates any display ops that were not mapped by the
// DOM box walk with appropriate semantic structure elements (e.g. Link, Figure, P).
func associateUnmappedOps(doc *pdf.Document, ops []Op, docElem *pdf.StructElem) error {
	var currentP *pdf.StructElem

	for idx := range ops {
		oper := &ops[idx]

		switch {
		case oper.Kind == OpLinkURI && oper.URI != "":
			associateUnmappedLink(ops, idx, docElem, currentP)

			currentP = nil
		case oper.Kind == OpImage:
			if err := associateUnmappedImage(doc, oper, docElem, currentP); err != nil {
				return err
			}

			currentP = nil
		case oper.Kind == OpText || oper.Kind == OpBullet:
			currentP = associateUnmappedText(oper, docElem, currentP)
		default:
			currentP = nil
		}
	}

	return nil
}

//nolint:cyclop // sequential fallback matching for unmapped link structure elements
func associateUnmappedLink(ops []Op, idx int, docElem, currentP *pdf.StructElem) {
	oper := &ops[idx]

	if oper.StructElem != nil && oper.StructElem.Tag == pdf.StructLink {
		if idx > 0 && ops[idx-1].Kind == OpText && ops[idx-1].StructElem != oper.StructElem {
			ops[idx-1].setStructElem(oper.StructElem)
		}

		return
	}

	if oper.StructElem != nil {
		linkElem := newLinkChild(oper.StructElem)
		oper.setStructElem(linkElem)

		if idx > 0 && ops[idx-1].Kind == OpText {
			ops[idx-1].setStructElem(linkElem)
		}

		return
	}

	if idx > 0 && ops[idx-1].Kind == OpText && ops[idx-1].StructElem != nil {
		if ops[idx-1].StructElem.Tag == pdf.StructLink {
			oper.setStructElem(ops[idx-1].StructElem)

			return
		}

		linkElem := newLinkChild(ops[idx-1].StructElem)
		ops[idx-1].setStructElem(linkElem)
		oper.setStructElem(linkElem)

		return
	}

	parent := docElem
	if currentP != nil {
		parent = currentP
	}

	linkElem := newLinkChild(parent)
	oper.setStructElem(linkElem)

	if idx > 0 && ops[idx-1].Kind == OpText && ops[idx-1].StructElem == nil {
		ops[idx-1].setStructElem(linkElem)
	}

	if idx+1 < len(ops) && ops[idx+1].Kind == OpText && ops[idx+1].StructElem == nil {
		ops[idx+1].setStructElem(linkElem)
	}
}

func associateUnmappedImage(doc *pdf.Document, oper *Op, docElem, currentP *pdf.StructElem) error {
	if oper.StructElem != nil {
		return nil
	}

	if oper.Alt == "" && doc.IsUA() {
		return pdf.ErrPDFUAMissingAlt
	}

	parent := currentP
	if parent == nil {
		parent = docElem
	}

	figElem := parent.NewChild(pdf.StructFigure)
	figElem.SetAlt(oper.Alt)
	oper.setStructElem(figElem)

	return nil
}

func associateUnmappedText(oper *Op, docElem, currentP *pdf.StructElem) *pdf.StructElem {
	if oper.StructElem == nil {
		if currentP == nil {
			currentP = docElem.NewChild(pdf.StructP)
		}

		oper.setStructElem(currentP)

		return currentP
	}

	return nil
}

// resolveTableScope extracts the scope attribute or derives the scope for a TH element.
func resolveTableScope(node *pdfdom.Node) string {
	if node == nil {
		return scopeColumn
	}

	sAttr := strings.ToLower(node.Attribute("scope"))
	switch sAttr {
	case "row", "rowgroup":
		return scopeRow
	case "both":
		return scopeBoth
	case "col", "colgroup":
		return scopeColumn
	default:
		return scopeColumn
	}
}

func clampHeadingLevel(level, lastLevel int) int {
	const (
		minHeadingLevel = 1
		maxHeadingLevel = 6
	)

	if lastLevel == 0 {
		if level > minHeadingLevel {
			return minHeadingLevel
		}

		return level
	}

	if level > lastLevel+1 {
		level = lastLevel + 1
	}

	if level < minHeadingLevel {
		return minHeadingLevel
	}

	if level > maxHeadingLevel {
		return maxHeadingLevel
	}

	return level
}

// resolveHeadingTag resolves sequential heading level ensuring no skipped levels per PDF/UA-1 §7.4.2.
func resolveHeadingTag(name string, sctx *structureContext) pdf.StructType {
	rawLevel := 1
	if len(name) >= 2 && name[1] >= '1' && name[1] <= '6' {
		rawLevel = int(name[1] - '0')
	}

	level := rawLevel
	if sctx != nil {
		level = clampHeadingLevel(rawLevel, sctx.lastHeadingLevel)
		sctx.lastHeadingLevel = level
	}

	return pdf.StructType(fmt.Sprintf("H%d", level))
}

func isTableGroupTag(tag pdf.StructType) bool {
	return tag == pdf.StructTable || tag == pdf.StructTHead || tag == pdf.StructTBody || tag == pdf.StructTFoot
}

func isTableDirectChild(name string) bool {
	return name == "tr" || name == htmlCaption || name == htmlThead || name == htmlTbody || name == htmlTfoot
}

func isStructuralContainer(tag pdf.StructType) bool {
	return tag == pdf.StructL || tag == pdf.StructTable || tag == pdf.StructTR || tag == pdf.StructDocument
}

// ensureInlineParent returns a structure parent that may legally contain
// inline content such as Link or Figure. ISO 32000-1 / ISO 32005 list
// nesting allows only LI, L, or Caption under L, and only Lbl, LBody, or
// L under LI.
//
//nolint:exhaustive // only list and table parents need inline wrapper elements
func ensureInlineParent(parent *pdf.StructElem) *pdf.StructElem {
	if parent == nil {
		return nil
	}

	switch parent.Tag {
	case pdf.StructL:
		return parent.NewChild(pdf.StructLI).NewChild(pdf.StructLBody)
	case pdf.StructLI:
		return parent.NewChild(pdf.StructLBody)
	case pdf.StructTable:
		return parent.NewChild(pdf.StructTR).NewChild(pdf.StructTD)
	case pdf.StructTR:
		return parent.NewChild(pdf.StructTD)
	default:
		return parent
	}
}

func newLinkChild(parent *pdf.StructElem) *pdf.StructElem {
	parent = ensureInlineParent(parent)
	if parent == nil {
		return nil
	}

	return parent.NewChild(pdf.StructLink)
}

// tagHeading handles heading element creation (H1..H6).
func tagHeading(name string, parent *pdf.StructElem, sctx *structureContext) *pdf.StructElem {
	tag := resolveHeadingTag(name, sctx)

	return parent.NewChild(tag)
}

// tagTable handles table structure creation (Table, TR, TH, TD, Caption).
//
//nolint:cyclop,gocognit,varnamelen,wsl // table and grid structure hierarchy mapping
func tagTable(
	b *box, parent *pdf.StructElem, ops []Op, doc *pdf.Document, sctx *structureContext,
) (*pdf.StructElem, error) {
	tableElem := parent.NewChild(pdf.StructTable)

	for _, child := range b.children {
		if child.node != nil && strings.EqualFold(child.node.Name, "caption") {
			captionElem := tableElem.NewChild(pdf.StructCaption)
			mapSemanticOps(child, captionElem, ops)

			for _, c := range child.children {
				if err := walkBoxForStructure(c, captionElem, ops, doc, sctx); err != nil {
					return nil, err
				}
			}
		}
	}

	if len(b.rows) > 0 {
		for _, row := range b.rows {
			trElem := tableElem.NewChild(pdf.StructTR)
			for _, cell := range row {
				cellTag := pdf.StructTD
				if cell.node != nil && strings.EqualFold(cell.node.Name, "th") {
					cellTag = pdf.StructTH
				}

				cellElem := trElem.NewChild(cellTag)
				if cellTag == pdf.StructTH {
					cellElem.SetTableScope(resolveTableScope(cell.node))
				}

				mapSemanticOps(cell, cellElem, ops)

				for _, child := range cell.children {
					if err := walkBoxForStructure(child, cellElem, ops, doc, sctx); err != nil {
						return nil, err
					}
				}
			}
		}
	}

	return tableElem, nil
}

// tagListItem handles list item structure creation (LI, Lbl, LBody).
//
//nolint:cyclop,varnamelen,wsl // list item structure hierarchy mapping
func tagListItem(b *box, parent *pdf.StructElem, ops []Op, doc *pdf.Document, sctx *structureContext) error {
	if parent.Tag != pdf.StructL {
		parent = parent.NewChild(pdf.StructL)
		parent.SetListNumbering("Disc")
	}

	liElem := parent.NewChild(pdf.StructLI)
	var lblElem *pdf.StructElem

	if b.opStart >= 0 && b.opEnd >= b.opStart {
		for i := b.opStart; i <= b.opEnd; i++ {
			if i < len(ops) && ops[i].Kind == OpBullet {
				if lblElem == nil {
					lblElem = liElem.NewChild(pdf.StructLbl)
				}
				ops[i].setStructElem(lblElem)
			}
		}
	}

	lbodyElem := liElem.NewChild(pdf.StructLBody)

	if b.opStart >= 0 && b.opEnd >= b.opStart {
		for i := b.opStart; i <= b.opEnd; i++ {
			if i >= len(ops) || ops[i].StructElem != nil {
				continue
			}

			isBodyText := isSemanticOp(ops[i].Kind) && ops[i].Kind != OpBullet
			if isBodyText || ops[i].Kind == OpLinkURI {
				ops[i].setStructElem(lbodyElem)
			}
		}
	}

	for _, child := range orderedStructureChildren(b) {
		if err := walkBoxForStructure(child, lbodyElem, ops, doc, sctx); err != nil {
			return err
		}
	}

	return nil
}

// mapSemanticOps maps display list ops belonging to box b to targetElem if not already mapped.
//
//nolint:varnamelen // b is conventional layout box receiver/param across layout package
func mapSemanticOps(b *box, targetElem *pdf.StructElem, ops []Op) {
	if targetElem == nil || isStructuralContainer(targetElem.Tag) {
		return
	}

	if b.opStart < 0 || b.opEnd < b.opStart {
		return
	}

	for i := b.opStart; i <= b.opEnd; i++ {
		if i < len(ops) && (isSemanticOp(ops[i].Kind) || ops[i].Kind == OpLinkURI) {
			if ops[i].StructElem == nil {
				ops[i].setStructElem(targetElem)
			}
		}
	}
}

// readingFlowVisual reports whether a reading-flow value orders a
// container's kids by visual placement instead of source order.
// flex-flow is not visual: it follows the flex layout order, which is the
// order-modified document order, not the geometric position of the items.
func readingFlowVisual(flow string) bool {
	switch flow {
	case flexVisualKeyword, "grid-rows", gridColumnsKeyword, gridOrderKeyword:
		return true
	default:
		return false
	}
}

// readingCoordCmp compares two layout coordinates with the same tolerance
// nearLayout uses, so boxes on one visual line tie on that axis.
func readingCoordCmp(coordA, coordB float64) int {
	const epsilon = 0.01

	if coordA < coordB-epsilon {
		return -1
	}

	if coordA > coordB+epsilon {
		return 1
	}

	return 0
}

func readingOrderValue(child *box) int {
	if child == nil || child.style == nil {
		return 0
	}

	return child.style.ReadingOrder
}

func readingFlexOrderValue(child *box) int {
	if child == nil || child.style == nil {
		return 0
	}

	return child.style.FlexOrder
}

// readingVisualLess orders two kids by placed geometry for a visual
// reading-flow value. Rows read top to bottom, then along the inline
// axis; columns read left to right (right to left under rtl), then top
// to bottom. grid-order puts the order-modified value first, then DOM
// source order, so it behaves as normal when no kid sets order.
//
//nolint:cyclop // readingVisualLess keeps its decision branches together
func readingVisualLess(container, childA, childB *box, flow string) bool {
	if childA == nil || childB == nil {
		return false
	}

	rtl := container != nil && container.style != nil && container.style.Direction == cssDirectionRTL

	inlineCmp := func() int {
		cmp := readingCoordCmp(childA.x, childB.x)
		if rtl {
			return -cmp
		}

		return cmp
	}

	switch flow {
	case flexVisualKeyword:
		if container != nil && container.style != nil &&
			(container.style.FlexDirection == fxCol || container.style.FlexDirection == fxColRev) {
			if cmp := inlineCmp(); cmp != 0 {
				return cmp < 0
			}

			return readingCoordCmp(childA.y, childB.y) < 0
		}

		if cmp := readingCoordCmp(childA.y, childB.y); cmp != 0 {
			return cmp < 0
		}

		return inlineCmp() < 0
	case gridColumnsKeyword:
		if cmp := inlineCmp(); cmp != 0 {
			return cmp < 0
		}

		return readingCoordCmp(childA.y, childB.y) < 0
	case gridOrderKeyword:
		if oa, ob := readingFlexOrderValue(childA), readingFlexOrderValue(childB); oa != ob {
			return oa < ob
		}

		return readingSourceLess(childA, childB)
	default: // grid-rows
		if cmp := readingCoordCmp(childA.y, childB.y); cmp != 0 {
			return cmp < 0
		}

		return inlineCmp() < 0
	}
}

// domSiblingIndex returns the node's index among its DOM siblings.
// Flex layout stores kids in visual placement order, so box-tree order
// alone cannot recover source order for reading-flow:source-order.
func domSiblingIndex(child *box) (int, bool) {
	if child == nil || child.node == nil || child.node.Parent == nil {
		return 0, false
	}

	for idx, sibling := range child.node.Parent.Children {
		if sibling == child.node {
			return idx, true
		}
	}

	return 0, false
}

func readingSourceLess(a, b *box) bool {
	ai, aok := domSiblingIndex(a)
	bi, bok := domSiblingIndex(b)

	if aok && bok && ai != bi {
		return ai < bi
	}

	return false
}

func readingChildLess(container, childA, childB *box, flow string, useOrder bool) bool {
	if useOrder {
		if oa, ob := readingOrderValue(childA), readingOrderValue(childB); oa != ob {
			return oa < ob
		}
	}

	switch {
	case flow == sourceOrderKeyword || flow == fontVariantNormal:
		return readingSourceLess(childA, childB)
	case flow == flexFlowProperty:
		if oa, ob := readingFlexOrderValue(childA), readingFlexOrderValue(childB); oa != ob {
			return oa < ob
		}

		return readingSourceLess(childA, childB)
	case readingFlowVisual(flow):
		return readingVisualLess(container, childA, childB, flow)
	default:
		return false
	}
}

// readingTreeIsDOMOrder reports whether kids already appear in DOM
// sibling order. Flex and grid layout store kids in placement order, so
// tree order alone cannot prove DOM order for them.
//
//nolint:cyclop // readingTreeIsDOMOrder keeps its decision branches together
func readingTreeIsDOMOrder(children []*box) bool {
	if len(children) == 0 {
		return true
	}

	first := children[0]
	if first == nil || first.node == nil || first.node.Parent == nil {
		return false
	}

	parent := first.node.Parent
	siblings := parent.Children
	pos := 0

	for _, child := range children {
		if child == nil || child.node == nil || child.node.Parent != parent {
			return false
		}

		found := false

		for ; pos < len(siblings); pos++ {
			if siblings[pos] == child.node {
				found = true
				pos++

				break
			}
		}

		if !found {
			return false
		}
	}

	return true
}

// orderedStructureChildren returns b's kids in reading order: by child
// reading-order ordinal first (unset counts as 0), then by the container's
// reading-flow. The sort is stable. normal and source-order break ties by
// DOM sibling index: normal is the initial value and reads in DOM order,
// which a flex or grid tree does not keep.
//
// No slice is allocated unless a direct kid sets reading-order, the
// container declares a visual reading-flow, or a normal or source-order
// container's tree order differs from DOM order.
//
// Reordering the walk only changes the order StructElems are created in.
// MCIDs do not exist yet at walk time: paint allocates them later in op
// order and records each on the op's StructElem (paint.go AllocMCID), so
// ParentTree and content ranges stay bound to the right element while
// the structure /K order carries the reading order.
//
//nolint:cyclop // orderedStructureChildren keeps its decision branches together
func orderedStructureChildren(boxNode *box) []*box {
	if boxNode == nil {
		return nil
	}

	if len(boxNode.children) < 2 { //nolint:mnd // one kid needs no order
		return boxNode.children
	}

	flow := ""
	if boxNode.style != nil {
		flow = boxNode.style.ReadingFlow
	}

	hasOrder := false

	for _, child := range boxNode.children {
		if child != nil && child.style != nil && child.style.ReadingOrderSet {
			hasOrder = true

			break
		}
	}

	if !hasOrder && flow != sourceOrderKeyword && flow != fontVariantNormal &&
		flow != flexFlowProperty && !readingFlowVisual(flow) {
		return boxNode.children
	}

	if !hasOrder && (flow == sourceOrderKeyword || flow == "normal" || flow == flexFlowProperty) &&
		readingTreeIsDOMOrder(boxNode.children) {
		return boxNode.children
	}

	ordered := make([]*box, len(boxNode.children))
	copy(ordered, boxNode.children)
	sort.SliceStable(ordered, func(i, j int) bool {
		return readingChildLess(boxNode, ordered[i], ordered[j], flow, hasOrder)
	})

	return ordered
}

// walkBoxForStructure recursively traverses the box hierarchy and constructs
// ISO 32000-1 structure elements (H1..H6, P, Table, TR, TH, TD, L, LI, Lbl, LBody, Figure, Link).
//
//nolint:cyclop,gocyclo,funlen,gocognit,nestif,varnamelen,wsl // recursive layout box walker for PDF structure
func walkBoxForStructure(
	b *box, parent *pdf.StructElem,
	ops []Op, doc *pdf.Document, sctx *structureContext,
) error {
	if b == nil {
		return nil
	}

	currentParent := parent
	var createdElem *pdf.StructElem

	if b.node != nil && b.node.Type == pdfdom.ElementNode {
		name := strings.ToLower(b.node.Name)

		if parent.Tag == pdf.StructL && name != "li" && name != "caption" {
			parent = parent.NewChild(pdf.StructLI).NewChild(pdf.StructLBody)
			currentParent = parent
		} else if parent.Tag == pdf.StructTable && !isTableDirectChild(name) {
			parent = parent.NewChild(pdf.StructTR).NewChild(pdf.StructTD)
			currentParent = parent
		}

		switch name {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			createdElem = tagHeading(name, parent, sctx)
			currentParent = createdElem
		case "p":
			createdElem = parent.NewChild(pdf.StructP)
			currentParent = createdElem
		case "table":
			tb := b
			if len(b.rows) == 0 {
				if rows, ok := bridgeCellRows(b); ok {
					clone := *b
					clone.rows = rows
					tb = &clone
				}
			}
			tblElem, err := tagTable(tb, parent, ops, doc, sctx)
			if err != nil {
				return err
			}
			currentParent = tblElem
			if len(tb.rows) > 0 {
				return nil
			}
		case "tr":
			if !isTableGroupTag(parent.Tag) {
				parent = parent.NewChild(pdf.StructTable)
			}
			createdElem = parent.NewChild(pdf.StructTR)
			currentParent = createdElem
		case "th":
			if parent.Tag == pdf.StructTH || parent.Tag == pdf.StructTD {
				createdElem = parent
			} else {
				if parent.Tag != pdf.StructTR {
					if !isTableGroupTag(parent.Tag) {
						parent = parent.NewChild(pdf.StructTable)
					}
					parent = parent.NewChild(pdf.StructTR)
				}
				createdElem = parent.NewChild(pdf.StructTH)
				createdElem.SetTableScope(resolveTableScope(b.node))
			}
			currentParent = createdElem
		case "td":
			if parent.Tag == pdf.StructTD || parent.Tag == pdf.StructTH {
				createdElem = parent
			} else {
				if parent.Tag != pdf.StructTR {
					if !isTableGroupTag(parent.Tag) {
						parent = parent.NewChild(pdf.StructTable)
					}
					parent = parent.NewChild(pdf.StructTR)
				}
				createdElem = parent.NewChild(pdf.StructTD)
			}
			currentParent = createdElem
		case "ul", "ol":
			if parent.Tag == pdf.StructL {
				parent = parent.NewChild(pdf.StructLI).NewChild(pdf.StructLBody)
			}
			createdElem = parent.NewChild(pdf.StructL)
			if name == "ol" {
				createdElem.SetListNumbering("Decimal")
			} else {
				createdElem.SetListNumbering("Disc")
			}
			currentParent = createdElem
		case "li":
			return tagListItem(b, parent, ops, doc, sctx)
		case cssTagImg:
			alt := b.node.Attribute("alt")
			if alt == "" && doc.IsUA() {
				return pdf.ErrPDFUAMissingAlt
			}
			createdElem = parent.NewChild(pdf.StructFigure)
			createdElem.SetAlt(alt)
			currentParent = createdElem
		case "a":
			createdElem = newLinkChild(parent)
			currentParent = createdElem
		}
	} else if parent.Tag == pdf.StructL {
		parent = parent.NewChild(pdf.StructLI).NewChild(pdf.StructLBody)
		currentParent = parent
	}

	for _, child := range orderedStructureChildren(b) {
		if err := walkBoxForStructure(child, currentParent, ops, doc, sctx); err != nil {
			return err
		}
	}

	targetElem := createdElem
	if targetElem == nil && currentParent != nil && !isStructuralContainer(currentParent.Tag) {
		targetElem = currentParent
	}

	mapSemanticOps(b, targetElem, ops)

	return nil
}
