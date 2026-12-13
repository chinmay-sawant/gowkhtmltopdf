package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

const (
	cssTagA                      = "a"
	cssTagBR                     = "br"
	cssTagImg                    = "img"
	cssDisplayInline             = floatRefInline
	cssDisplayInlineBlock        = "inline-block"
	cssDisplayNone               = "none"
	cssWhiteSpaceNowrap          = "nowrap"
	cssWhiteSpacePre             = "pre"
	cssWhiteSpacePreWrap         = "pre-wrap"
	cssWhiteSpacePreLine         = "pre-line"
	writingModeHorizontalTB      = "horizontal-tb"
	cssTextAlignJustify          = "justify"
	cssVerticalAlignBottom       = "bottom"
	cssVerticalAlignMiddle       = "middle"
	cssVerticalAlignTop          = "top"
	cssTextDecorationLineThrough = "line-through"
	cssTextDecorationUnderline   = "underline"
	cssTextDecorationOverline    = "overline"
	writingModeVerticalRL        = "vertical-rl"
	writingModeVerticalLR        = "vertical-lr"
	nonASCIIStart                = 0x80

	minInlinePairLen    = 2
	glueBaseEmFactor    = 2.5
	glueNowrapEmFactor  = 8
	inlineFitEpsilon    = 0.01
	floatClearEpsilon   = 0.5
	tailGapBaseFactor   = 2.5
	tailGapNarrowFactor = 3.5
	inlineHalfDivisor   = 2
)

// inlineItem is one atomic piece of inline content.
type inlineItem struct {
	text     string
	style    *ResolvedStyle
	w, h     float64 // text: run width + line height; image: placed size
	marginL  float64 // leading horizontal margin (e.g. span margin-left)
	marginR  float64 // trailing horizontal margin
	img      bool
	thumbImg bool // img inside a collapsed wiki figure; outer frame owns L/R/T
	chrome   bool // text belongs to an inline element with its own decoration
	decorID  int  // owning inline element for box-decoration-break; 0 paints alone
	noSplit  bool // vertical writing-mode run must remain one rotated line
	// bidiScoped marks an item owned by a unicode-bidi scope (embed, isolate,
	// override, plaintext). The run-order heuristic and reverseInlineRange
	// leave scoped runs alone; the scope owner already ordered them.
	bidiScoped bool
	imgRef     *imageRef
	alt        string
	href       string
	forceBreak bool
	// sourceBaseline is the distance from the border-box top to the
	// baseline-source alignment point. Used only when
	// sourceBaselineSet is true.
	sourceBaseline    float64
	sourceBaselineSet bool
	// block-in-inline: a laid-out block box whose ops live in
	// e.ops[opStart:opEnd] and need relocating when placed on a line.
	blockBox *box
	opStart  int
	opEnd    int
	// relDX/relDY is the position:relative paint offset stamped at
	// collect time. Paint shifts by it; the line cursor never moves.
	relDX float64
	relDY float64
	// wrap-break glue flags (flow_wrap_wire.go): avoidBefore/avoidAfter
	// mark an avoid boundary at this item, avoidInside glues soft wraps
	// inside one wrap-inside: avoid group.
	avoidBefore bool
	avoidAfter  bool
	avoidInside bool
}

func (e *engine) collectAndPrepareInlineItems(
	nodes []*html.Node, contentW float64, blockStyle *ResolvedStyle,
) []inlineItem {
	items := e.acquireInlineItems()

	oldMax := e.imgMaxW
	oldCB := e.inlineCBW

	if contentW > 0 {
		e.imgMaxW = contentW
		e.inlineCBW = contentW
	}

	e.collectInline(nodes, &items, blockStyle)
	e.imgMaxW = oldMax
	e.inlineCBW = oldCB

	if len(items) >= minInlinePairLen {
		items = squeezeInlineSpaces(items)
	}

	e.applyTextFit(items, blockStyle, contentW)

	items = e.applyWhiteSpaceTrim(items, blockStyle)

	leadBreak, trailBreak := e.wordSpaceRunEdgeBreaks(nodes)
	e.guardWordSpaceItems(items, leadBreak, trailBreak)

	return items
}

func whiteSpaceTrimHas(trim, tok string) bool {
	for _, field := range strings.Fields(strings.ToLower(trim)) {
		if field == tok {
			return true
		}
	}

	return false
}

// applyWhiteSpaceTrim discards block-edge whitespace for
// white-space-trim. discard-before trims the start, discard-after the
// end, discard-inner both (block-container subset). Leading and
// trailing force breaks and whitespace-only runs are dropped; a
// surviving edge run keeps its ink but loses its edge spaces and tabs,
// with measured width refreshed. No trim value returns items untouched.
func (e *engine) applyWhiteSpaceTrim(items []inlineItem, blockStyle *ResolvedStyle) []inlineItem {
	if len(items) == 0 || blockStyle == nil {
		return items
	}

	trim := blockStyle.WhiteSpaceTrim
	if trim == "" {
		return items
	}

	wantBefore := whiteSpaceTrimHas(trim, "discard-before") || whiteSpaceTrimHas(trim, "discard-inner")
	wantAfter := whiteSpaceTrimHas(trim, "discard-after") || whiteSpaceTrimHas(trim, "discard-inner")

	if !wantBefore && !wantAfter {
		return items
	}

	if wantBefore {
		items = trimInlineLeading(items, e)
	}

	if wantAfter {
		items = trimInlineTrailing(items, e)
	}

	return items
}

// trimInlineLeading drops leading blank breaks and whitespace-only
// runs, then strips leading spaces and tabs from the first ink run.
func trimInlineLeading(items []inlineItem, eng *engine) []inlineItem {
	for len(items) > 0 {
		first := &items[0]
		if first.forceBreak {
			items = items[1:]

			continue
		}

		if first.img || first.blockBox != nil || first.style == nil {
			return items
		}

		if strings.TrimSpace(first.text) == "" {
			items = items[1:]

			continue
		}

		trimmed := strings.TrimLeft(first.text, " \t")
		if trimmed != first.text {
			first.text = trimmed
			first.w = eng.inlineTextWidth(trimmed, first.style, first.chrome)
		}

		return items
	}

	return items
}

// trimInlineTrailing drops trailing blank breaks and whitespace-only
// runs, then strips trailing spaces and tabs from the last ink run.
func trimInlineTrailing(items []inlineItem, eng *engine) []inlineItem {
	for len(items) > 0 {
		last := &items[len(items)-1]
		if last.forceBreak {
			items = items[:len(items)-1]

			continue
		}

		if last.img || last.blockBox != nil || last.style == nil {
			return items
		}

		if strings.TrimSpace(last.text) == "" {
			items = items[:len(items)-1]

			continue
		}

		trimmed := strings.TrimRight(last.text, " \t")
		if trimmed != last.text {
			last.text = trimmed
			last.w = eng.inlineTextWidth(trimmed, last.style, last.chrome)
		}

		return items
	}

	return items
}

func (e *engine) injectBlockPseudos(boxNode *box, items []inlineItem) []inlineItem {
	if boxNode == nil || boxNode.node == nil || boxNode.style == nil || boxNode.kind != boxKindBlock {
		return items
	}

	if item, ok := e.makeInflowPseudoItem(boxNode.node, pseudoBefore, *boxNode.style); ok {
		items = append([]inlineItem{item}, items...)
	}

	if item, ok := e.makeInflowPseudoItem(boxNode.node, pseudoAfter, *boxNode.style); ok {
		items = append(items, item)
	}

	return items
}

func (e *engine) makeInflowPseudoItem(
	node *html.Node, pseudoEl string, host ResolvedStyle,
) (inlineItem, bool) {
	if src := e.pseudoContentURL(node, pseudoEl); src != "" {
		if ref := e.resolveImageWith(src, host.LinkParameters); ref != nil && ref.data != nil {
			return e.inflowPseudoImage(node, pseudoEl, host, ref)
		}
	}

	txt := e.pseudoContent(node, pseudoEl)

	if txt == "" {
		return inlineItem{}, false //nolint:exhaustruct
	}

	pstyle := e.pseudoStyle(node, pseudoEl, host)
	if pstyle.Position == positionAbsolute || pstyle.Position == positionFixed {
		return inlineItem{}, false //nolint:exhaustruct
	}

	item := e.textItem(txt, pstyle)
	e.enableInlineChrome(&item)

	return item, true
}

func (e *engine) inflowPseudoImage(
	node *html.Node, pseudoEl string, host ResolvedStyle, ref *imageRef,
) (inlineItem, bool) {
	pstyle := e.pseudoStyle(node, pseudoEl, host)
	if pstyle.Position == positionAbsolute || pstyle.Position == positionFixed {
		return inlineItem{}, false //nolint:exhaustruct
	}

	imgW := e.scalePt(pxToPt(float64(ref.w)))
	imgH := e.scalePt(pxToPt(float64(ref.h)))

	if imgW <= 0 {
		imgW = e.scalePt(pstyle.FontSize)
	}

	if imgH <= 0 {
		imgH = e.scalePt(pstyle.FontSize)
	}

	return inlineItem{img: true, imgRef: ref, w: imgW, h: imgH, style: pstyle}, true //nolint:exhaustruct
}

// layoutInlineFloats lays out inline content into line boxes and emits
// text/image ops. It returns the consumed height and records the first line's
// baseline on the box. When floats is non-nil, each line re-queries exclusion
// at its canvas Y so text widens again after a float ends mid-paragraph.
//
//nolint:cyclop,gocognit,gocyclo,funlen,wsl,maintidx // hot path: per-line wrap against float exclusion zones
func (e *engine) layoutInlineFloats(
	boxNode *box, nodes []*html.Node, contentW, contentX, lineY float64,
	floats *floatState, firstRun bool,
) float64 {
	e.pushInlineDecorationBreak()
	defer e.popInlineDecorationBreak()

	var blockStyle *ResolvedStyle
	if boxNode != nil {
		blockStyle = boxNode.style
	}

	items := e.collectAndPrepareInlineItems(nodes, contentW, blockStyle)
	defer e.releaseInlineItems(items)

	items = e.injectBlockPseudos(boxNode, items)
	items = e.applyFirstLetter(boxNode, items)

	if len(items) == 0 {
		return 0
	}

	leftY := lineY
	lineCount := 0
	clampLimit := 0

	if boxNode != nil && boxNode.style != nil {
		if boxNode.style.LineClamp > 0 {
			clampLimit = boxNode.style.LineClamp
		} else if boxNode.style.MaxLines > 0 {
			clampLimit = boxNode.style.MaxLines
		} else if limit := e.blockEllipsisLineLimit(boxNode); limit > 0 {
			clampLimit = limit
		}
	}

	// continue: collapse and discard stop the line loop at the last
	// line that fits the height (flow_wrap_wire.go). They hide the
	// rest, so no ellipsis is added for a continue-only clamp.
	explicitClamp := clampLimit

	if limit := e.continueLineLimit(boxNode); limit > 0 && (clampLimit == 0 || limit < clampLimit) {
		clampLimit = limit
	}

	// Drop-cap: size leading initial-letter run, paint it, exclude beside it.
	var localFloats floatState
	if letter, rest, hasIL := e.prepareInitialLetter(items, blockStyle); hasIL {
		if floats == nil {
			localFloats = newFloatState(contentX, contentW)
			floats = &localFloats
		}

		parentLH := surroundingLineHeight(blockStyle, letter[0].style) * e.scale
		e.placeInitialLetter(boxNode, letter, contentX, leftY, parentLH, bodyFontPoints(blockStyle, e.scale), floats)
		items = rest
		if len(items) == 0 {
			sink := initialLetterSinkLines(letter[0].style)
			if sink < 1 {
				sink = 1
			}

			return parentLH * float64(sink)
		}
	}

	// shape-inside lite: the element's own content narrows to the inside
	// contour at each line Y before float exclusion runs
	// (shape_exclusion.go). nil when the element declared no usable
	// shape: auto, a rejected token, or a box without a definite
	// content height.
	var inside *shapeExclusion

	if blockStyle != nil {
		inside = e.buildShapeInside(*blockStyle, boxNode, contentX, contentW)
	}

	idx := 0
	consecHyphenLines := 0
	segEnd := -1
	segW := 0.0

	for idx < len(items) {
		lineX, lineW := e.lineBounds(floats, inside, contentX, contentW, leftY)

		if firstRun && idx == 0 && boxNode != nil && boxNode.style != nil && boxNode.style.TextIndent != 0 {
			indent := e.scalePt(boxNode.style.TextIndent)
			lineX += indent
			lineW -= indent

			if lineW < 0 {
				lineW = 0
			}
		}

		lineX, lineW = e.linePaddingInset(boxNode, lineX, lineW)

		// Short remaining tail beside a float: if it fits as one full-width
		// line under the float, drop there instead of leaving an orphan in
		// the narrow column (e.g. wiki "big time."[71] left of a thumb).
		leftY, lineX, lineW = e.preferClearForTail(items, idx, lineX, lineW, contentX, contentW, leftY, floats)
		// Pack one line under current exclusion width.
		start := idx
		tailW, _ := tailRemaining(items, start)
		limitLast := hyphenateLimitLastBlocks(blockStyle)

		blockHyphen := true

		if blockStyle != nil {
			if limitLast && tailW <= lineW+1e-6 {
				blockHyphen = false
			}

			if blockStyle.HyphenateLimitLines >= 0 &&
				consecHyphenLines >= blockStyle.HyphenateLimitLines {
				blockHyphen = false
			}
		}

		// text-wrap-style balance/pretty: cap the pack width for this
		// forced-break segment. Alignment keeps the full line width.
		fullLineW := lineW
		capped := false

		if balanceCanApply(floats, clampLimit, blockStyle) || prettyCanApply(floats, clampLimit, blockStyle) ||
			avoidShortCanApply(floats, clampLimit, blockStyle) {
			if idx >= segEnd {
				segEnd = inlineSegmentEnd(items, idx)

				switch {
				case balanceCanApply(floats, clampLimit, blockStyle):
					segW = e.balanceSegmentWidth(items, idx, lineW)
				case prettyCanApply(floats, clampLimit, blockStyle):
					segW = prettyLineWidth(items[idx:segEnd], lineW, pxToPt(1)*e.scale)
				default:
					segW = avoidShortLineWidth(items[idx:segEnd], lineW, pxToPt(1)*e.scale)
				}
			}

			if segW > 0 && segW < lineW {
				lineW = segW
				capped = true
			}
		}

		idx, lineX, lineW, leftY = e.packInlineLine(
			&items, start, lineX, lineW, leftY, contentX, contentW, floats, blockHyphen, limitLast,
		)

		if capped {
			lineW = fullLineW
		}

		end := idx

		if idx < len(items) && items[idx].forceBreak {
			idx++ // consume br
		}

		if end == start {
			// Single unbreakable item wider than line — still emit it.
			if idx < len(items) && !items[idx].forceBreak {
				idx++
				end = idx
			} else {
				continue
			}
		}

		lineCount++
		lastLine := idx >= len(items) || (clampLimit > 0 && lineCount >= clampLimit)
		firstLine := lineCount == 1

		if explicitClamp > 0 && lineCount >= clampLimit && idx < len(items) {
			if end > start && items[end-1].text != "" {
				// The marker attaches to the last word, not to the space after it.
				last := &items[end-1]
				if trimmed := strings.TrimRight(last.text, " "); trimmed != "" && trimmed != last.text {
					last.w -= float64(len(last.text)-len(trimmed)) * e.measureRuneFace(' ', last.style)
					last.text = trimmed
				}

				last.text += "…"
			}
		}

		if lineEndsWithHyphen(items[start:end]) {
			consecHyphenLines++
		} else {
			consecHyphenLines = 0
		}

		leftY += e.emitLine(boxNode, items, start, end, lineW, lineX, leftY, lastLine, firstLine)

		if clampLimit > 0 && lineCount >= clampLimit {
			break
		}
	}

	return leftY - lineY
}

const maxPooledInlineItems = 256

// acquireInlineItems returns a reusable temporary item slice for one inline
// formatting context. Nested contexts consume separate entries from the same
// engine-local stack.
const initialInlineItemCapacity = 32

func (e *engine) acquireInlineItems() []inlineItem {
	if n := len(e.inlineItemPool); n > 0 {
		items := e.inlineItemPool[n-1]
		e.inlineItemPool = e.inlineItemPool[:n-1]

		return items[:0]
	}

	return make([]inlineItem, 0, initialInlineItemCapacity)
}

// releaseInlineItems returns a temporary item slice to the engine-local pool.
// Very large contexts are left for GC so one pathological line cannot pin a
// large backing array for the rest of the document.
func (e *engine) releaseInlineItems(items []inlineItem) {
	if cap(items) == 0 || cap(items) > maxPooledInlineItems {
		return
	}

	clear(items)
	e.inlineItemPool = append(e.inlineItemPool, items[:0])
}

// packInlineLine advances idx over the items that fit on one line under the
// current float exclusion, splitting overlong tokens as needed. It returns
// the next index and the updated line geometry (items may be replaced by the
// split, hence the pointer).
//
//nolint:cyclop,gocognit,nestif,funlen // line packing has separate split, fit, and float paths
func (e *engine) packInlineLine(
	items *[]inlineItem, start int, lineX, lineW, leftY float64,
	contentX, contentW float64, floats *floatState, allowHyphen, limitLast bool,
) (int, float64, float64, float64) {
	idx := start
	lineAdv := 0.0

	for idx < len(*items) {
		item := &(*items)[idx]
		if item.forceBreak {
			break
		}
		// Prefer an authored soft-hyphen break before emergency mid-word
		// overflow splits when the token does not fit the remaining width.
		remain := lineW - lineAdv
		if remain < 0 {
			remain = 0
		}

		canHyphen := allowHyphen
		if canHyphen && limitLast && item.w > remain {
			// Keep the final word whole when the remaining text fits on the next line.
			_, nextW := e.lineBounds(floats, nil, contentX, contentW, leftY+maxY(item.h, 1))
			tailW, _ := tailRemaining(*items, idx)
			canHyphen = tailW > nextW+layoutEpsilon
		}

		if canHyphen {
			if parts := e.maybeSplitHyphen(*item, remain, lineW); len(parts) > 1 {
				e.spliceInlineParts(items, idx, parts)
				item = &(*items)[idx]
			} else if parts := e.maybeSplitOverflow(*item, lineW, lineAdv, contentW); len(parts) > 1 {
				// Split long unbreakable runs (URLs, paths, base64) that would
				// overflow the line. Honors overflow-wrap / word-break; also
				// emergency-breaks when a token is wider than the line so text
				// does not paint past the page edge (print PDF).
				e.spliceInlineParts(items, idx, parts)
				item = &(*items)[idx]
			}
		} else if parts := e.maybeSplitOverflow(*item, lineW, lineAdv, contentW); len(parts) > 1 {
			e.spliceInlineParts(items, idx, parts)
			item = &(*items)[idx]
		}

		adv := item.marginL + item.w + item.marginR
		// Always wrap to the next line when the next item does not fit.
		// white-space:nowrap must not glue an unbreakable span onto a line
		// that already has content and overflow into a float (wiki .IPA).
		// Exception: never break before attaching punctuation / mid-cite
		// (")[37]" → ")\n[" or "[\n37]" or "saying.[\n7]").
		if lineAdv > 0 && lineAdv+adv > lineW+1e-6 {
			// Hanging-punctuation force-end (text_lines_tail.go): the
			// trailing mark may hang outside the line, so its advance
			// does not force this item to wrap. Allow-end gets no
			// packing credit and wraps here at full advance.
			if e.forceEndPackCredit(*items, idx, lineAdv, adv, lineW) > 0 {
				lineAdv += adv
				idx++

				continue
			}

			// wrap-break glue (flow_wrap_wire.go): an avoid boundary
			// within one em of slack, or a soft wrap inside a
			// wrap-inside: avoid group, keeps this item on the line.
			if idx > start && e.wrapBreakGluesPair((*items)[idx-1], *item, adv) {
				lineAdv += adv
				idx++

				continue
			}

			// Last chance: SHY-split the current item into the remaining room.
			if canHyphen {
				if parts := e.maybeSplitHyphen(*item, remain, lineW); len(parts) > 1 {
					e.spliceInlineParts(items, idx, parts)
					item = &(*items)[idx]
					adv = item.marginL + item.w + item.marginR

					if lineAdv+adv <= lineW+1e-6 {
						lineAdv += adv
						idx++

						continue
					}
				}
			}

			idx, _ = e.glueStickyTail(*items, idx, start, adv)

			break
		}
		// Empty line beside a float too narrow for this item: CSS2.1 §9.5
		// pushes the line box below the float and recomputes width.
		if lineAdv == 0 {
			nY, nX, nW, retry := e.clearFloatBelow(lineX, lineW, leftY, adv, contentX, contentW, floats)
			leftY, lineX, lineW = nY, nX, nW

			if retry {
				continue
			}
		}

		lineAdv += adv
		idx++
	}

	return idx, lineX, lineW, leftY
}

// spliceInlineParts replaces items[idx] with parts in place (grows the slice
// when needed). Shared by soft-hyphen and overflow mid-token splits.
func (e *engine) spliceInlineParts(items *[]inlineItem, idx int, parts []inlineItem) {
	oldLen := len(*items)
	extra := len(parts) - 1

	if oldLen+extra > cap(*items) {
		grown := make([]inlineItem, oldLen+extra)
		copy(grown, *items)
		*items = grown
	} else {
		*items = (*items)[:oldLen+extra]
	}

	copy((*items)[idx+len(parts):], (*items)[idx+1:oldLen])
	copy((*items)[idx:idx+len(parts)], parts)
}

// lineBounds returns the line origin and width under the inside contour
// and float exclusion at y. The element's own shape-inside interval
// (inside, shape_exclusion.go) narrows the line first; active floats
// then narrow it further, and a float with a shape-outside contour uses
// that contour's per-line interval instead of the rectangular margin
// box. The tail/clear probes below pass inside == nil (lite): they
// recompute bounds at a dropped Y for fit checks only.
//
// floatState.exclusion reports the untouched content box when no float
// intrudes at y, so the intersection runs only when a float actually
// narrows the line. That keeps an inside span free to reach into its
// padding/border/margin reference box on float-free lines and keeps
// this path mathematically identical to plain float exclusion when
// inside is nil.
func (e *engine) lineBounds(
	floats *floatState, inside *shapeExclusion, contentX, contentW, lineY float64,
) (float64, float64) {
	if floats == nil && inside == nil {
		return contentX, contentW
	}

	lineX, lineW := insideSpanAt(inside, contentX, contentW, lineY)

	if floats != nil {
		exX, exW := floats.exclusion(contentX, contentW, 0, lineY)
		if exX != contentX || exW != contentW {
			lineX, lineW = intersectSpans(lineX, lineW, exX, exW)
		}
	}

	if lineW < 0 {
		lineW = 0
	}

	return lineX, lineW
}

// preferClearForTail drops the current line below active floats when the
// remaining tail fits one full-width line (see preferFloatClearForTail).
// Returns (lineY, lineX, lineW) to match the call site assignment order.
func (e *engine) preferClearForTail(
	items []inlineItem, idx int, lineX, lineW, contentX, contentW, lineY float64,
	floats *floatState,
) (float64, float64, float64) {
	if floats == nil || lineW >= contentW-0.5 {
		return lineY, lineX, lineW
	}

	if next, ok := e.preferFloatClearForTail(items, idx, contentW, lineW, lineY, floats); ok {
		nextX, nextW := e.lineBounds(floats, nil, contentX, contentW, next)

		return next, nextX, nextW
	}

	return lineY, lineX, lineW
}

// maybeSplitOverflow splits an unbreakable text item that would overflow the
// current line; returns the replacement items, or nil when no split applies.
func (e *engine) maybeSplitOverflow(item inlineItem, lineW, lineAdv, contentW float64) []inlineItem {
	if item.img || item.blockBox != nil || item.text == "" {
		return nil
	}

	if item.noSplit {
		return nil
	}

	room := lineW - lineAdv
	if room < 0 {
		room = 0
	}

	restW := contentW
	if restW < lineW {
		restW = lineW
	}

	return e.breakOverflowItem(item, room, lineW, restW, lineAdv == 0)
}

// glueStickyTail advances idx across consecutive no-break items (cite
// clusters, IPA fragments) that may stick to the current line even when they
// overflow slightly; returns the new idx and accumulated line advance.
func (e *engine) glueStickyTail(items []inlineItem, idx, start int, adv float64) (int, float64) {
	if idx <= start || !noBreakBefore(items[idx-1], items[idx]) {
		return idx, adv
	}
	// Keep short sticky tails (cite ")", "[37]", commas) even if
	// they overflow slightly. Do NOT glue multi-em tokens
	// (bare URLs after "(") onto the line — that painted past
	// the page edge on reference lists.
	//
	// Nowrap-to-nowrap chains (wiki Ref cells "[127][128]") must
	// stay on one line even when the cell is a hair narrower
	// than the cluster; stacking at the same X was worse.
	emSize := items[idx].style.FontSize * e.scale
	if emSize < 1 {
		emSize = 10
	}

	if adv > glueLimit(items[idx-1], items[idx], emSize) {
		return idx, adv
	}

	return stickChain(items, idx+1, emSize, adv)
}

// glueLimit returns the max advance that may stick to the current line for
// the item pair: nowrap clusters (multi-cite / IPA fragments) may glue more.
func glueLimit(prev, cur inlineItem, emSize float64) float64 {
	limit := emSize * glueBaseEmFactor

	if isNowrapCluster(prev, cur) {
		limit = emSize * glueNowrapEmFactor // multi-cite / IPA fragments
	}

	return limit
}

// stickChain advances idx across consecutive no-break items whose advance
// stays within the pair's glue limit.
func stickChain(items []inlineItem, idx int, emSize, lineAdv float64) (int, float64) {
	for idx < len(items) && !items[idx].forceBreak && noBreakBefore(items[idx-1], items[idx]) {
		acc := items[idx].marginL + items[idx].w + items[idx].marginR
		if acc > glueLimit(items[idx-1], items[idx], emSize) {
			break
		}

		lineAdv += acc
		idx++
	}

	return idx, lineAdv
}

// isNowrapCluster reports that both items are white-space:nowrap runs that
// must stay together on one line.
func isNowrapCluster(a, b inlineItem) bool {
	return a.style.WhiteSpace == cssWhiteSpaceNowrap && b.style.WhiteSpace == cssWhiteSpaceNowrap
}

// clearFloatBelow drops the current (empty) line below active floats when it
// is too narrow for the next item; returns (lineY, lineX, lineW, retry) to
// match the call site assignment order.
func (e *engine) clearFloatBelow(
	lineX, lineW, lineY, adv, contentX, contentW float64,
	floats *floatState,
) (float64, float64, float64, bool) {
	if floats == nil || adv <= lineW || lineW >= contentW-0.5 {
		return lineY, lineX, lineW, false
	}

	next := floats.clearY(lineY)
	if next <= lineY+0.5 {
		return lineY, lineX, lineW, false
	}

	nextX, nextW := e.lineBounds(floats, nil, contentX, contentW, next)
	// Retry this item at the new Y (do not advance i).
	if nextW >= contentW-0.5 || adv <= nextW {
		return next, nextX, nextW, true
	}

	// Still too narrow (e.g. both sides floated) — emit anyway.
	return next, nextX, nextW, false
}

// breakOverflowItem splits a text item that cannot fit in remainW on the
// current line (or in fullLineW alone). Returns nil when no split is needed
// or allowed; otherwise a sequence of items that replace the original.
// restLineW is the width used for chunks after the first (typically the BFC
// content width so fragments reflow full-width after a float ends).
//
// Policy (generic, not site-specific):
//   - word-break:break-all / overflow-wrap:anywhere → fill remainW, any grapheme
//   - overflow-wrap:break-word → soft then grapheme, but only when the token is
//     wider than a full line (CSS: do not mid-break a word that fits the next line)
//   - white-space:nowrap → never split
//   - otherwise emergency-split when the token alone exceeds fullLineW so
//     paint cannot run past the content box (print engines commonly do this)
func (e *engine) breakOverflowItem(
	item inlineItem, remainW, fullLineW, restLineW float64,
	aloneOnLine bool,
) []inlineItem {
	if item.img || item.blockBox != nil || item.forceBreak || item.text == "" {
		return nil
	}

	pol := wordBreakOf(*item.style)
	if pol == breakNever {
		return nil
	}

	adv := item.marginL + item.w + item.marginR
	// Nothing to do when the whole item fits on this line.
	if adv <= remainW+inlineFitEpsilon {
		return nil
	}

	if !allowMidTokenBreak(pol, adv, fullLineW+inlineFitEpsilon, aloneOnLine) {
		return nil
	}

	firstRoom, restRoom, ok := breakRooms(remainW, fullLineW, restLineW, item.marginL, item.marginR, aloneOnLine)
	if !ok {
		return nil
	}

	chunks := e.breakToken(item.text, *item.style, firstRoom, restRoom)
	if len(chunks) <= 1 {
		return nil
	}

	return e.chunkParts(item, chunks)
}

// allowMidTokenBreak applies the CSS wrapping policy to decide whether the
// token may be split mid-word on the current line instead of wrapping whole.
func allowMidTokenBreak(pol wordBreakPolicy, adv, fullLineW float64, aloneOnLine bool) bool {
	if pol == breakKeepAll {
		return false
	}

	tokenExceedsLine := adv > fullLineW
	// Mid-line: a normal / break-word token that fits a full next line must
	// wrap whole — not mid-break into a tight remainW (captions: "International").
	if pol != breakAll && !tokenExceedsLine {
		return false
	}
	// Emergency path (overflow-wrap:normal): only when alone on the line and
	// the token is wider than that line.
	if pol == breakNormal {
		return aloneOnLine && tokenExceedsLine
	}

	return true
}

// breakRooms computes the usable widths for the first and subsequent chunks
// of a split token, or reports that splitting is not viable.
func breakRooms(
	remainW, fullLineW, restLineW, marginL, marginR float64,
	aloneOnLine bool,
) (float64, float64, bool) {
	// Width available for the first chunk of text (exclude leading margin once).
	firstRoom := remainW - marginL
	if firstRoom < 1 {
		// No room on this line — let the outer packer wrap to the next line
		// unless we are already alone (then force a progressive split).
		if !aloneOnLine {
			return 0, 0, false
		}

		firstRoom = fullLineW - marginL - marginR
	}

	if firstRoom < 1 {
		firstRoom = fullLineW
	}

	if firstRoom < 1 {
		return 0, 0, false
	}

	if restLineW < fullLineW {
		restLineW = fullLineW
	}

	restRoom := restLineW - marginL - marginR
	if restRoom < 1 {
		restRoom = restLineW
	}

	if restRoom < 1 {
		return 0, 0, false
	}

	return firstRoom, restRoom, true
}

// chunkParts builds the replacement items for a split token, zeroing the
// margins on fragments that are not at the token's outer edge.
func (e *engine) chunkParts(item inlineItem, chunks []string) []inlineItem {
	out := make([]inlineItem, 0, len(chunks))

	for idx, chunk := range chunks {
		part := item
		part.text = chunk
		part.w = e.inlineTextWidth(chunk, item.style, item.chrome)

		if idx > 0 {
			part.marginL = 0
		}

		if idx < len(chunks)-1 {
			part.marginR = 0
		}

		out = append(out, part)
	}

	return out
}

// breakToken splits s into chunks that each fit firstMax (first piece) then
// restMax under wordBreakOf(st). Shared by inline overflow packing; soft-mode
// selection lives only here (and softModeOf) so measure and pack cannot drift.
func (e *engine) breakToken(cssSheet string, sty ResolvedStyle, firstMax, restMax float64) []string {
	if cssSheet == "" {
		return nil
	}

	pol := wordBreakOf(sty)
	if pol == breakNever {
		return []string{cssSheet}
	}

	return e.splitTextToWidth(cssSheet, &sty, firstMax, restMax, softModeOf(pol))
}

// preferFloatClearForTail reports whether remaining inline content from i
// should drop below active floats so the last line(s) use full content width
// instead of sitting as a short orphan beside the float.
func (e *engine) preferFloatClearForTail(
	items []inlineItem, idx int, contentW, lineW, lineY float64,
	floats *floatState,
) (float64, bool) {
	if floats == nil || idx >= len(items) {
		return lineY, false
	}
	// First line of the IFC: keep short content beside the float (CSS2.1 /
	// Chrome). Orphan-tail reclaim only applies after earlier lines already
	// packed beside the float (wiki "big time."[71]).
	if idx == 0 {
		return lineY, false
	}

	next := floats.clearY(lineY)

	if next-lineY <= floatClearEpsilon {
		return lineY, false
	}

	rem, estLH := tailRemaining(items, idx)
	if rem <= 0 {
		return lineY, false
	}

	if estLH < 1 {
		estLH = 12
	}
	// Only when the whole remaining tail fits one full-width line (true
	// short ending), not when a long paragraph still has room to wrap
	// usefully beside the float.
	if rem > contentW+1 {
		return lineY, false
	}
	// Near the float bottom, pull the last full-width-fitting chunk under the
	// float so we do not leave "…destined for the" beside + orphan
	// "big time."[71] under. Allow a slightly larger jump when the tail would
	// need multiple narrow lines but only one full-width line.
	maxGap := estLH * tailGapBaseFactor
	if rem > lineW+inlineFitEpsilon {
		maxGap = estLH * tailGapNarrowFactor
	}

	if next-lineY <= maxGap {
		return next, true
	}

	return lineY, false
}

// tailRemaining sums the advance of items[i:] up to the next hard break and
// estimates the line height of the tail.
func tailRemaining(items []inlineItem, i int) (float64, float64) {
	rem := 0.0
	estLH := 0.0

	for j := i; j < len(items); j++ {
		item := items[j]
		if item.forceBreak {
			// Hard break ends the tail we consider for a single-line clear.
			break
		}

		rem += item.marginL + item.w + item.marginR

		if estLH <= 0 && item.h > 0 {
			estLH = item.h
		}
	}

	return rem, estLH
}

// softBreakMode selects where splitTextToWidth may insert breaks inside a token.
//
// Intent: softBreakNone is intentionally the zero value. It is the narrowest
// mode (grapheme-only splits), so an uninitialized mode never introduces
// emergency URL/hyphen breaks a caller did not ask for; the only producer
// (softModeOf) returns an explicit member.
type softBreakMode int

const (
	softBreakNone softBreakMode = iota // grapheme only (word-break:break-all)
	softBreakURL                       // emergency: / ? & = # % : etc. (not hyphen)
	softBreakWord                      // overflow-wrap:break-word: URL + hyphen + underscore
)

// splitTextToWidth breaks s into substrings that each fit max widths.
// firstMax is for the first chunk (remaining space on the current line);
// restMax is for subsequent chunks (full line content width).
//
//nolint:cyclop // multi-chunk text width splitting
func (e *engine) splitTextToWidth(
	text string, style *ResolvedStyle, firstMax, restMax float64, mode softBreakMode,
) []string {
	if text == "" || style == nil {
		return nil
	}

	runes := []rune(text)

	var chunks []string

	for len(runes) > 0 {
		limit := restMax
		if len(chunks) == 0 && firstMax > 0 {
			limit = firstMax
		}

		if limit < 1 {
			limit = restMax
		}
		// Find the longest prefix that fits limit.
		node := e.fittingPrefix(runes, limit, style)
		// Prefer a soft wrap opportunity near the end of the fitting prefix
		// so URLs break after "/" etc. rather than mid-token when possible.
		if mode != softBreakNone && node < len(runes) && node > 1 {
			if soft := lastSoftBreak(runes[:node], mode); soft > 0 {
				node = soft
			}

			// Line-break strict/loose/normal/auto (text_lines_tail.go):
			// keep the chunk end off a forbidden break. The grapheme
			// path above (softBreakNone) is break-all/anywhere and
			// stays unconditional.
			node = lineBreakAdjustChunk(style, runes, node)
		}

		chunks = append(chunks, string(runes[:node]))
		runes = runes[node:]
	}

	return chunks
}

// fittingPrefix returns the rune count of the longest prefix of runes that
// fits within limit using the style's font-size. Takes at least 1 rune so
// we always make progress.
func (e *engine) fittingPrefix(runes []rune, limit float64, style *ResolvedStyle) int {
	if style == nil {
		return 1
	}

	node := 0
	width := 0.0

	for node < len(runes) {
		// measureRuneFace avoids per-rune string(r) allocations.
		rowW := e.measureRuneFace(runes[node], style)
		if node > 0 && width+rowW > limit+0.01 {
			break
		}
		// Always take at least one rune so we make progress.
		if node == 0 && rowW > limit+0.01 {
			return 1
		}

		width += rowW
		node++
	}

	if node <= 0 {
		return 1
	}

	return node
}

// lastSoftBreak returns a split index after a soft-wrap character near the
// end of runes, or 0 if none is suitable (keep at least 1 rune on each side).
func lastSoftBreak(runes []rune, mode softBreakMode) int {
	for i := len(runes) - 1; i >= 1; i-- {
		if isSoftWrapRune(runes[i-1], mode) {
			return i
		}
	}

	return 0
}

func isSoftWrapRune(r rune, mode softBreakMode) bool {
	switch r {
	case '/', '\\', '?', '&', '=', '%', '#', ':', ';', ',', '+', '~', '@',
		'!', '*', '(', ')', '[', ']', '{', '}':
		return true
	case '-', '_', '.':
		// Hyphen/underscore/dot: only for overflow-wrap soft breaks, not pure
		// emergency (keeps "inner-a" / file names intact when slightly tight).
		return mode == softBreakWord
	}

	return false
}

func hidesPaint(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	switch style.Visibility {
	case overflowHidden, borderCollapseValue:
		return true
	default:
		return false
	}
}

// emitLine renders items[start:end) as one line and returns its height.
// lastLine is true for the final line of the inline formatting context (used
// so text-align:justify leaves the last line start-aligned). firstLine gates
// text-box-trim on the block's first line box.
//
//nolint:cyclop,funlen,gocognit,gocyclo // line emission and alignment dispatch
func (e *engine) emitLine(
	boxNode *box, items []inlineItem, start, end int,
	availW, startX, lineY float64, lastLine, firstLine bool,
) float64 {
	line := items[start:end]
	if len(line) == 0 {
		return 0
	}

	// A wrapped line must not begin with the collapsible space that
	// separated it from the previous word (CSS Text 3 white-space
	// processing: spaces at the start of a line are removed).
	if !firstLine {
		e.trimLeadingSpace(line)
	}

	// trim trailing whitespace of the last run
	e.trimTrailingSpace(line)

	var blockStyle *ResolvedStyle
	if boxNode != nil {
		blockStyle = boxNode.style
	}

	textAlign := floatLeft

	if blockStyle != nil {
		if blockStyle.Direction == cssDirectionRTL {
			textAlign = "right"
		}

		if blockStyle.TextAlign != "" {
			textAlign = blockStyle.TextAlign
		}
	}

	if lastLine && blockStyle != nil &&
		blockStyle.TextAlignLast != "" && blockStyle.TextAlignLast != "auto" {
		textAlign = blockStyle.TextAlignLast
	}

	textAlign = resolveTextGroupAlign(blockStyle, textAlign)

	// text-justify:none disables justification even when text-align asks
	// for it; the line start-aligns instead.
	if textAlign == cssTextAlignJustify && textJustifyMode(blockStyle) == textJustifyNone {
		if blockStyle != nil && blockStyle.Direction == cssDirectionRTL {
			textAlign = floatRight
		} else {
			textAlign = floatLeft
		}
	}

	// A vertical-rl block advances columns right-to-left, so a single column
	// anchors at the content box's right edge. text-align along the vertical
	// axis is not implemented; justify keeps the shared path.
	if blockStyle != nil &&
		blockStyle.WritingMode == writingModeVerticalRL && textAlign != cssTextAlignJustify {
		textAlign = floatRight
	}

	// Coalesce adjacent same-style text runs into one op so PDF/image paint
	// advances match layout (avoids word-by-word Tj gaps). Skip when
	// justifying — gaps are distributed between word items. Legacy
	// -webkit-box keeps items separate so pack backgrounds stay distinct.
	if textAlign != cssTextAlignJustify && (blockStyle == nil || !blockStyle.IsWebkitBox) {
		line = e.coalesceTextItems(line)
	}

	overflowTruncated := e.applyTextOverflowMarker(line, availW)

	trimStart, trimEnd := textBoxTrimFlags(blockStyle, firstLine, lastLine)
	lineH, baseline := e.lineMetrics(line, lineY, blockStyle, trimStart, trimEnd)

	totalW := 0.0
	for i := range line {
		totalW += line[i].marginL + line[i].w + line[i].marginR
	}

	// text-justify:inter-character distributes slack between every
	// character as extra letter spacing.
	if textAlign == cssTextAlignJustify && textJustifyMode(blockStyle) == textJustifyInterCharacter {
		totalW = e.applyInterCharJustify(line, availW, totalW, lastLine, blockStyle)
	}

	hang := 0.0
	trimLead := 0.0

	if len(line) > 0 && line[0].style != nil && line[0].text != "" {
		hang = e.hangingPunctuationFirstWidth(line[0].style, line[0].text)
		trimLead = e.textSpacingTrimLeading(line[0].style, line[0].text)
	}

	hangTrail := 0.0
	trimTrail := 0.0

	if !overflowTruncated && len(line) > 0 {
		last := &line[len(line)-1]
		if last.style != nil && last.text != "" && !last.img && last.blockBox == nil {
			hangTrail = e.hangingPunctuationTrailingWidth(last.style, last.text, lastLine)
			trimTrail = e.textSpacingTrimTrailing(last.style, last.text)
		}
	}

	alignW := totalW - hang - trimLead - hangTrail - trimTrail
	if alignW < 0 {
		alignW = 0
	}

	leftX, justifyGap := e.lineOriginAndGap(textAlign, startX, availW, alignW, line, lastLine, blockStyle)
	leftX -= hang + trimLead

	e.emitLineItems(boxNode, line, leftX, baseline, lineH, lineY, justifyGap)

	if boxNode != nil && boxNode.firstBaseline == 0 {
		boxNode.firstBaseline = baseline
	}

	return lineH
}

// emitLineItems paints each item of a line at the given baseline, flushing
// the accumulated underline run when the styling changes.
//
//nolint:cyclop,wsl // blend scope restoration belongs immediately after item emission
func (e *engine) emitLineItems(boxNode *box, line []inlineItem, leftX, baseline, lineH, lineY, justifyGap float64) {
	var und undRun

	for idx := range line {
		item := &line[idx]
		if item.forceBreak || item.style == nil {
			continue
		}

		leftX += item.marginL

		if hidesPaint(item.style) {
			und.flush(e)

			leftX += item.w + item.marginR

			if idx < len(line)-1 && isJustifyGapAfter(*item) {
				leftX += justifyGap
			}

			continue
		}

		itemX := leftX
		blendScope := e.pushInlineBlend(item.style)
		switch {
		case item.blockBox != nil:
			leftX = e.emitInlineBlock(
				boxNode, item, leftX, lineY, lineH, baseline, justifyGap, idx < len(line)-1, &und,
			)
		case item.img:
			leftX = e.emitInlineImage(item, leftX, lineY, lineH, baseline, justifyGap, idx < len(line)-1, &und)
		default:
			itemBaseline := baseline

			if annot, _ := rubyAnnotStamp(item.style); annot {
				itemBaseline = e.rubyAnnotBaseline(item, lineY, lineH)
			}

			leftX = e.emitInlineText(boxNode, item, leftX, lineY, lineH, itemBaseline, justifyGap, idx < len(line)-1, &und)
		}
		e.popInlineBlend(&blendScope)

		if blendScope.markStart >= 0 {
			e.patchGroupMark(blendScope.markStart, itemX, lineY, item.w, lineH)
			e.patchGroupMark(blendScope.endMark, itemX, lineY, item.w, lineH)
		}
	}

	und.flush(e)
}

// inlineBlendScope captures one inline item's enclosing compositing state.
type inlineBlendScope struct {
	prevBlend string
	prevGroup *BlendGroup
	prevOwner *ResolvedStyle
	markStart int
	endMark   int
}

// pushInlineBlend enters the compositing scope of one inline item. Inline
// items do not get their own box-layout pushZ call, so isolation and
// mix-blend-mode must be scoped while their text and decorations are emitted.
// popInlineBlend restores the previous blend mode, group, and owner.
//
//nolint:goconst,cyclop // CSS isolation keyword and scope assignment are explicit
func (e *engine) pushInlineBlend(style *ResolvedStyle) inlineBlendScope {
	scope := inlineBlendScope{
		prevBlend: e.blendMode,
		prevGroup: e.blendGroup,
		prevOwner: e.blendGroupOwner,
		markStart: -1,
		endMark:   -1,
	}
	if style == nil {
		return scope
	}

	// The block's own group already owns its inherited inline runs; opening a
	// second group for the same element would emit a duplicate nested form.
	if e.blendGroup != nil && e.blendGroupOwner == style {
		return scope
	}

	mode := ""
	if style.MixBlendMode != "" && style.MixBlendMode != blendNormal {
		mode = style.MixBlendMode
	}

	if mode == "" && style.Isolation != "isolate" && !hasBackdropFilter(style.BackdropFilter) {
		return scope
	}

	e.nextGroupID++
	e.blendGroup = &BlendGroup{
		ID: e.nextGroupID, Mode: mode, Isolate: true, Parent: e.blendGroup,
		BackdropFilter: style.BackdropFilter, Mask: nil, maskSpec: nil, maskBorderSpec: nil, maskRect: [4]float64{},
	}
	e.blendGroupOwner = style

	if style.Isolation == "isolate" {
		e.blendMode = ""
	}

	if mode != "" {
		e.blendMode = mode
	}

	scope.markStart = e.addGroupMark(e.blendGroup, groupMarkBegin)

	return scope
}

// popInlineBlend closes the inline item's group (balanced markers) and
// restores the enclosing scope.
func (e *engine) popInlineBlend(scope *inlineBlendScope) {
	if scope.markStart >= 0 {
		scope.endMark = e.addGroupMark(e.blendGroup, groupMarkEnd)
	}

	e.blendMode = scope.prevBlend
	e.blendGroup = scope.prevGroup
	e.blendGroupOwner = scope.prevOwner
}

// trimTrailingSpace drops trailing whitespace from the last run of a line.
// Only ASCII spaces are trimmed; each one contributes exactly its per-rune
// measured width (advance + letter-spacing), so the width is adjusted by
// subtraction instead of re-measuring the whole run.
func (e *engine) trimTrailingSpace(line []inlineItem) {
	if len(line) == 0 || line[len(line)-1].img {
		return
	}

	last := &line[len(line)-1]
	trimmed := strings.TrimRight(last.text, " ")

	if trimmed != last.text {
		spaceCount := len(last.text) - len(trimmed)
		last.text = trimmed
		last.w -= float64(spaceCount) * e.measureRuneFace(' ', last.style)
	}
}

// trimLeadingSpace drops collapsible leading spaces from the first run of a
// wrapped line. Runs under white-space: pre or pre-wrap keep their spaces.
func (e *engine) trimLeadingSpace(line []inlineItem) {
	if len(line) == 0 || line[0].img || line[0].blockBox != nil || line[0].style == nil {
		return
	}

	first := &line[0]
	if ws := first.style.WhiteSpace; ws == "pre" || ws == "pre-wrap" || ws == "break-spaces" {
		return
	}

	trimmed := strings.TrimLeft(first.text, " ")
	if trimmed != first.text {
		spaceCount := len(first.text) - len(trimmed)
		first.text = trimmed
		first.w -= float64(spaceCount) * e.measureRuneFace(' ', first.style)
	}
}

func hasInlineSizing(line []inlineItem) bool {
	for i := range line {
		if line[i].style != nil && line[i].style.InlineSizing != "" {
			return true
		}
	}

	return false
}

// lineMetrics returns the height of a line and the Y of its baseline.
// block + trimStart/trimEnd apply CSS text-box-trim / text-box-edge on the
// first and last line of a block container.
//
//nolint:cyclop,funlen,gocognit // line metrics combine inline item classes and chrome
func (e *engine) lineMetrics(
	line []inlineItem, lineY float64, block *ResolvedStyle, trimStart, trimEnd bool,
) (float64, float64) {
	maxAscent, maxDescent := 0.0, 0.0
	annotOverH, annotUnderH := 0.0, 0.0
	edgeStyle := block

	// Explicit inline sizing needs the parent's line box even when every
	// child uses a smaller line height. Keep existing runs on their fast path.
	if block != nil && hasInlineSizing(line) {
		ascent, descent := e.inlineFontMetrics("", block)
		extra := (lineHeightOf(block)*e.scale - ascent - descent) / inlineHalfDivisor
		maxAscent, maxDescent = e.adjustTextBoxMetrics(block, e.faceFor(block), block.FontSize*e.scale,
			ascent, descent, extra, trimStart, trimEnd)
	}

	for i := range line {
		item := &line[i]
		if item.forceBreak || item.style == nil {
			continue
		}

		if item.img || item.blockBox != nil {
			ascent, descent := e.atomicInlineAlign(item)
			if ascent > maxAscent {
				maxAscent = ascent
			}

			if descent > maxDescent {
				maxDescent = descent
			}

			continue
		}

		ascent, descent := e.inlineFontMetrics(item.text, item.style)
		lh := lineHeightOf(item.style) * e.scale

		extra := (lh - ascent - descent) / inlineHalfDivisor
		if extra < 0 {
			extra = 0
		}

		face := e.faceFor(item.style)
		metricStyle := item.style

		if edgeStyle != nil && metricStyle.TextBoxEdgeOver == "auto" &&
			metricStyle.TextBoxEdgeUnder == "auto" {
			// Inherit edge from the block when the inline kept initials.
			metricStyle = edgeStyle
		}

		itemAscent, itemDescent := e.adjustTextBoxMetrics(
			metricStyle, face, item.style.FontSize*e.scale,
			ascent, descent, extra, trimStart, trimEnd,
		)

		itemAscent, itemDescent = e.lineFitEdgeContribution(item, itemAscent, itemDescent)

		if annot, under := rubyAnnotStamp(item.style); annot {
			annotH := itemAscent + itemDescent

			if under {
				if annotH > annotUnderH {
					annotUnderH = annotH
				}
			} else if annotH > annotOverH {
				annotOverH = annotH
			}
		}

		if itemAscent > maxAscent {
			maxAscent = itemAscent
		}

		if itemDescent > maxDescent {
			maxDescent = itemDescent
		}
	}

	// Ruby annotations stack outside the base ascent/descent: the line box
	// reserves the full annotation height above (over) or below (under),
	// matching RubyLineBoxGrowth in ruby_props.go.
	maxAscent += annotOverH
	maxDescent += annotUnderH

	lineH := maxAscent + maxDescent
	if lineH <= 0 {
		lineH = 1
	}

	return lineH, lineY + maxAscent
}

// atomicInlineAlign is the ascent/descent a replaced or inline-block item
// contributes to the line. A length vertical-align raises (positive) or
// lowers (negative) the box relative to the baseline.
func (e *engine) atomicInlineAlign(item *inlineItem) (float64, float64) {
	if item.style != nil {
		switch item.style.VerticalAlign {
		case cssVerticalAlignTop, cssVerticalAlignMiddle, cssVerticalAlignBottom:
			return item.h, 0
		}
	}

	shift := 0.0
	if item.style != nil {
		// Use the effective shift (keywords, percents, baseline
		// selectors) like the paint placement path. The raw stored
		// VerticalAlignShift has the opposite sign for sub/super, which
		// double-counted atomic items against text.
		shift = e.scalePt(e.effectiveVerticalAlignShift(item.style))
	}

	ascent, descent := applyBaselineSourceEdges(item, item.h, 0)
	ascent += shift
	descent -= shift

	if ascent < 0 {
		descent -= ascent
		ascent = 0
	}

	if descent < 0 {
		ascent -= descent
		descent = 0
	}

	return ascent, descent
}

// lineOriginAndGap returns the x where the line content starts and the extra
// inter-word space added by text-align:justify (0 unless justifying).
func (e *engine) lineOriginAndGap(
	textAlign string, originX, availW, totalW float64,
	line []inlineItem, lastLine bool, blockStyle *ResolvedStyle,
) (float64, float64) {
	switch textAlign {
	case floatRight:
		return originX + availW - totalW, 0
	case fxCenter:
		return originX + (availW-totalW)/2, 0
	case cssTextAlignJustify:
		return originX, e.justifyGapOf(line, availW, totalW, lastLine, blockStyle)
	default:
		return originX, 0
	}
}

// justifyGapOf computes the extra space added after each inter-word gap when
// text-align:justify stretches a non-last line.
// CSS justify expands inter-word spaces only — not every inline box
// boundary. Expanding after every item put rivers before commas, cites
// ("word [1]"), and apostrophes ("Roth 's") on wiki print pages.
//
//nolint:cyclop // text justification spacing
func (e *engine) justifyGapOf(
	line []inlineItem, availW, totalW float64, lastLine bool, blockStyle *ResolvedStyle,
) float64 {
	mode := textJustifyMode(blockStyle)
	if mode == textJustifyNone || mode == textJustifyInterCharacter {
		return 0
	}

	allowLastLine := lastLine && len(line) > 0 &&
		line[0].style != nil && line[0].style.TextAlignLast == cssTextAlignJustify
	if (lastLine && !allowLastLine) || availW <= totalW || len(line) <= 1 {
		return 0
	}

	gaps := 0

	for i := range len(line) - 1 {
		if isJustifyGapAfter(line[i]) {
			gaps++
		}
	}

	if gaps == 0 {
		return 0
	}

	raw := (availW - totalW) / float64(gaps)

	maxGap := e.justifyMaxGap(line)

	if raw > maxGap*2 {
		return 0
	}

	if raw > maxGap {
		return maxGap // soft-cap rivers without abandoning justify
	}

	return raw
}

// applyInterCharJustify spreads slack between every character of a
// justified line as extra letter spacing. It clones each counted item
// style so shared resolved styles are never mutated. Returns the new
// total width.
func (e *engine) applyInterCharJustify(
	line []inlineItem, availW, totalW float64, lastLine bool, blockStyle *ResolvedStyle,
) float64 {
	if !justifyLineEligible(lastLine, line, blockStyle) || availW <= totalW || len(line) == 0 {
		return totalW
	}

	counts, totalRunes := countLineSpacingRunes(line)
	if totalRunes == 0 {
		return totalW
	}

	perChar, ok := capInterCharGap(availW-totalW, totalRunes, e.justifyMaxGap(line))
	if !ok {
		return totalW
	}

	delta := perChar
	if e.scale > 0 {
		delta = perChar / e.scale
	}

	spreadInterCharSpacing(line, counts, perChar, delta)

	return totalW + perChar*float64(totalRunes)
}

// justifyLineEligible reports whether a line may justify: non-last
// lines always, last lines only with text-align-last:justify.
func justifyLineEligible(lastLine bool, line []inlineItem, blockStyle *ResolvedStyle) bool {
	allowLastLine := lastLine && len(line) > 0 &&
		line[0].style != nil && line[0].style.TextAlignLast == cssTextAlignJustify

	if blockStyle != nil && blockStyle.TextAlignLast == cssTextAlignJustify {
		allowLastLine = allowLastLine || lastLine
	}

	return !lastLine || allowLastLine
}

func capInterCharGap(slack float64, totalRunes int, maxGap float64) (float64, bool) {
	perChar := slack / float64(totalRunes)
	if perChar > maxGap*2 || perChar <= 0 {
		return 0, false
	}

	if perChar > maxGap {
		perChar = maxGap
	}

	return perChar, true
}

// countLineSpacingRunes counts spacing runes per item, skipping
// breaks, images, boxes and empty text.
func countLineSpacingRunes(line []inlineItem) ([]int, int) {
	counts := make([]int, len(line))
	totalRunes := 0

	for idx := range line {
		item := &line[idx]
		if item.forceBreak || item.img || item.blockBox != nil || item.style == nil || item.text == "" {
			continue
		}

		n := countSpacingRunes(item.text)
		counts[idx] = n
		totalRunes += n
	}

	return counts, totalRunes
}

// spreadInterCharSpacing adds per-character letter spacing to every
// counted item by cloning its style.
func spreadInterCharSpacing(line []inlineItem, counts []int, perChar, delta float64) {
	for idx := range line {
		if counts[idx] == 0 {
			continue
		}

		cloned := *line[idx].style
		cloned.LetterSpacing += delta
		line[idx].style = &cloned
		line[idx].w += perChar * float64(counts[idx])
	}
}

// countSpacingRunes counts runes that carry letter spacing: every
// rune except soft hyphens and variation selectors, matching
// measureTextFace.
func countSpacingRunes(text string) int {
	count := 0

	for _, r := range text {
		if r == softHyphenRune || isVariationSelector(r) {
			continue
		}

		count++
	}

	return count
}

// justifyMaxGap returns the largest inter-word gap allowed for the line,
// up to 1em of the largest font size present.
func (e *engine) justifyMaxGap(line []inlineItem) float64 {
	maxGap := 6.0 // pt

	for i := range line {
		if fs := line[i].style.FontSize * e.scale; fs > maxGap {
			maxGap = fs // up to 1em extra between words
		}
	}

	return maxGap
}

// bodyFontPoints is the block's font size in device points, for estimating its
// first baseline.
const bodyFontFallbackPt = 12

func bodyFontPoints(blockStyle *ResolvedStyle, scale float64) float64 {
	if blockStyle == nil {
		return bodyFontFallbackPt * scale
	}

	return blockStyle.FontSize * scale
}
