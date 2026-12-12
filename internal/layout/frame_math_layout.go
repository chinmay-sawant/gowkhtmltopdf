// Bounded iframe box and <math> layout (rows 97.2.5 frame-sizing and
// 102.6.1-102.6.3 math-depth, math-shift, math-style).
//
// Frame-sizing stages reached here:
//
//  1. Iframe box creation. An <iframe> is a replaced box sized from CSS
//     width/height (percentages against the containing block where the
//     engine knows one), then the width/height attributes, then the
//     HTML default 300x150 CSS px. Background and borders paint through
//     the shared chrome path, so a sized iframe paints a fill where it
//     used to paint nothing.
//  3. Opted-in embedded sizing. When frame-sizing names a content axis
//     and the embedded document (srcdoc attribute, or src fetched
//     through the same resolver the image path uses, so the convert
//     layer resource policy still gates it) carries
//     <meta name="responsive-embedded-sizing">, the embedded document
//     is laid out once in a fresh engine at the frame content width
//     and content-height / content-block-size take its height (the
//     width axes take its max content edge). Scripts and linked
//     stylesheets of the embedded document are not loaded: only its
//     <style> elements and inline styles apply. A document that
//     itself contains an iframe element is never measured this way,
//     which bounds recursion to one level. Auto, a missing opt-in, a
//     failed fetch or parse, and any malformed value the cascade gate
//     already rejected keep the stage 1 size: no size is invented
//     from fallback children.
//
// Math subset reached here (bounded, deliberately smaller than
// MathML): token leaves mi, mn, mo, mtext; stacking mfrac (with a
// rule line), msup, msub, mover, munder; sequences (math, mrow, and
// every unknown container) flatten their children in order at the
// same depth. A <math> element builds one atomic box whose text runs
// paint at measured offsets, so the line box grows around the whole
// fraction or script exactly as it grows around an inline-block.
//
// Depth and compact semantics, driven by the helpers in
// ruby_props.go (MathDepthOf, MathStyleUsed, MathShiftIsCompact,
// MathScriptFontScale): the base depth is the math element computed
// math-depth, each script position (fraction parts, super/subscripts,
// over/under scripts) adds one level, and a leaf font multiplies by
// MathScriptFontScale(depth). math-style:compact multiplies operator
// leaves by 0.85 and script leaves by 0.9 and tightens stacking gaps.
// math-shift:compact multiplies script leaves by 0.85 and pulls
// super/subscript shifts to 65 percent. Leaf-level declarations of
// the three properties inside the math tree are ignored in this
// subset; the math element computed values rule every leaf.
package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// frameSizingContentHeight reports the frame-sizing values that take
// the block axis (height in horizontal writing mode) from the
// embedded document, and the width-axis counterparts.
func frameSizingAxis(value string) (bool, bool) {
	switch value {
	case "content-width", "content-inline-size":
		return true, false
	case "content-height", "content-block-size":
		return false, true
	default:
		return false, false
	}
}

// iframeDefaultWidthPx and iframeDefaultHeightPx are the HTML default
// iframe dimensions in CSS px, used when neither CSS nor attributes
// size the frame.
const (
	iframeDefaultWidthPx  = 300.0
	iframeDefaultHeightPx = 150.0
	iframeEmbeddedMaxLen  = 4 << 20
)

// buildIframeBox builds one replaced iframe box at (posX, posY). It
// paints only the box chrome (background and borders); the embedded
// document content itself is not painted in this subset, only
// measured when the document opted in and frame-sizing asks for a
// content axis.
func (e *engine) buildIframeBox(node *html.Node, sty ResolvedStyle, availW, posX, posY float64) *box {
	contentW, contentH := e.iframeContentSize(node, sty, availW)

	widthAxis, heightAxis := frameSizingAxis(draftPropValue(&sty, draftFrameSizingKey))
	contentW, contentH = e.applyFrameSizingContentSize(node, widthAxis, heightAxis, contentW, contentH)

	padL := e.scalePt(sty.PaddingLeft)
	padR := e.scalePt(sty.PaddingRight)
	padT := e.scalePt(sty.PaddingTop)
	padB := e.scalePt(sty.PaddingBottom)
	borderL := e.scalePt(borderPaint(sty.BorderLeft))
	borderR := e.scalePt(borderPaint(sty.BorderRight))
	borderT := e.scalePt(borderPaint(sty.BorderTop))
	borderB := e.scalePt(borderPaint(sty.BorderBottom))

	boxNode := &box{ //nolint:exhaustruct // intentional zero fields
		node: node, style: e.stylePtr(node), kind: boxKindReplaced, x: posX, y: posY,
		w:      contentW + padL + padR + borderL + borderR,
		height: contentH + padT + padB + borderT + borderB,
	}

	if !hidesPaint(&sty) {
		e.prependChrome(len(e.ops), boxNode, sty, posX, posY, boxNode.w, boxNode.height)
	}

	return boxNode
}

func (e *engine) applyFrameSizingContentSize(
	node *html.Node, widthAxis, heightAxis bool, contentW, contentH float64,
) (float64, float64) {
	if !widthAxis && !heightAxis {
		return contentW, contentH
	}

	embW, embH, ok := e.measureOptedInEmbedded(node, contentW)
	if !ok {
		return contentW, contentH
	}

	if widthAxis {
		contentW = embW
	}

	if heightAxis {
		contentH = embH
	}

	return contentW, contentH
}

// iframeContentSize resolves the stage 1 content size: CSS lengths
// win, then percentage sizes against the containing block, then the
// width/height attributes, then the 300x150 default. Absolute
// min/max sizes clamp last.
func (e *engine) iframeContentSize(node *html.Node, sty ResolvedStyle, availW float64) (float64, float64) {
	contentW := e.scalePt(pxToPt(iframeDefaultWidthPx))
	contentH := e.scalePt(pxToPt(iframeDefaultHeightPx))

	if attrW, attrH := e.imageAttrDims(node); attrW > 0 || attrH > 0 {
		if attrW > 0 {
			contentW = attrW
		}

		if attrH > 0 {
			contentH = attrH
		}
	}

	contentW = e.iframeCSSWidth(sty, availW, contentW)
	contentH = e.iframeCSSHeight(sty, contentH)
	contentW = clampMeasuredIframeSize(
		e, contentW, sty.MinWidth, sty.MinWidthPercent, sty.MaxWidth, sty.MaxWidthPercent,
	)
	contentH = clampMeasuredIframeSize(
		e, contentH, sty.MinHeight, sty.MinHeightPercent, sty.MaxHeight, sty.MaxHeightPercent,
	)

	return contentW, contentH
}

func (e *engine) iframeCSSWidth(sty ResolvedStyle, availW, contentW float64) float64 {
	if sty.WidthPercent >= 0 {
		if cb := e.imageContainingWidth(); cb > 0 {
			return cb * sty.WidthPercent / oneHundred
		} else if availW > 0 {
			return availW * sty.WidthPercent / oneHundred
		}

		return contentW
	} else if sty.Width >= 0 {
		return e.scalePt(sty.Width)
	}

	return contentW
}

func (e *engine) iframeCSSHeight(sty ResolvedStyle, contentH float64) float64 {
	if sty.HeightPercent >= 0 {
		if cbH := e.containingBlockHeight(); cbH >= 0 {
			return cbH * sty.HeightPercent / oneHundred
		}

		return contentH
	} else if sty.Height >= 0 {
		return e.scalePt(sty.Height)
	}

	return contentH
}

func clampMeasuredIframeSize(
	engine *engine, size, minSize, minPercent, maxSize, maxPercent float64,
) float64 {
	if minSize >= 0 && minPercent < 0 && size < engine.scalePt(minSize) {
		size = engine.scalePt(minSize)
	}

	if maxSize >= 0 && maxPercent < 0 && size > engine.scalePt(maxSize) {
		size = engine.scalePt(maxSize)
	}

	if size < 0 {
		size = 0
	}

	return size
}

// measureOptedInEmbedded loads the embedded document source and, when
// it opted in, lays it out at the frame content width to read its
// size. It reports false for every no-op case (no source, nested
// iframe content, no opt-in, fetch or parse or layout failure), so
// the caller keeps the stage 1 size.
func (e *engine) measureOptedInEmbedded(node *html.Node, contentW float64) (float64, float64, bool) {
	source, ok := e.iframeEmbeddedSource(node)
	if !ok || strings.Contains(strings.ToLower(source), "<iframe") {
		return 0, 0, false
	}

	root, err := html.Parse(source)
	if err != nil || root == nil || !embeddedSizingOptIn(root) {
		return 0, 0, false
	}

	opts := e.opts
	if contentW > 0 {
		opts.Width = contentW
	}

	opts.Height = 0
	opts.Sheets = embeddedStyleSheets(root)

	res, err := LayoutContext(e.ctx, root, opts)
	if err != nil || res == nil {
		return 0, 0, false
	}

	return res.MaxContentX, res.Height, true
}

// iframeEmbeddedSource returns the embedded document source: the
// srcdoc attribute when present, else the src fetched through the
// image resolver, which is the same gated path (local-file and
// network policy live in the convert layer resolver) every other
// resource load uses. about:blank and empty sources never load.
func (e *engine) iframeEmbeddedSource(node *html.Node) (string, bool) {
	if doc := strings.TrimSpace(node.Attribute("srcdoc")); doc != "" {
		return doc, true
	}

	src := strings.TrimSpace(node.Attribute("src"))
	if src == "" || strings.EqualFold(src, "about:blank") || e.checkContext() || !e.hasImageResolver() {
		return "", false
	}

	data, err := e.resolveImageData(src)
	if err != nil || len(data) == 0 || len(data) > iframeEmbeddedMaxLen {
		return "", false
	}

	return string(data), true
}

// embeddedSizingOptIn reports whether the tree carries
// <meta name="responsive-embedded-sizing"> anywhere.
func embeddedSizingOptIn(node *html.Node) bool {
	if node == nil {
		return false
	}

	if node.Type == html.ElementNode && node.Name == "meta" &&
		strings.EqualFold(strings.TrimSpace(node.Attribute("name")), "responsive-embedded-sizing") {
		return true
	}

	for _, child := range node.Children {
		if embeddedSizingOptIn(child) {
			return true
		}
	}

	return false
}

// embeddedStyleSheets parses the embedded document own <style>
// elements into sheets for its measure layout. Linked sheets are not
// loaded in this subset.
func embeddedStyleSheets(root *html.Node) []*css.Stylesheet {
	var sheets []*css.Stylesheet

	var walk func(node *html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Name == styleElement {
			if sheet, err := css.Parse(node.TextContent()); err == nil && sheet != nil {
				sheets = append(sheets, sheet)
			}
		}

		for _, child := range node.Children {
			walk(child)
		}
	}

	walk(root)

	return sheets
}

// --- math layout -----------------------------------------------------------

// Compact variant factors for the bounded math subset. They are the
// whole math-style and math-shift consumer: style compact shrinks
// operators and scripts, shift compact shrinks scripts and tightens
// their vertical shift.
const (
	mathStyleCompactOperatorScale = 0.85
	mathStyleCompactScriptScale   = 0.9
	mathShiftCompactScriptScale   = 0.85
	mathShiftCompactFactor        = 0.65
	mathStackGapRatio             = 0.18
	mathStackGapCompactRatio      = 0.7
	mathScriptRaiseRatio          = 0.42
	mathScriptDropRatio           = 0.28
	mathStackPadRatio             = 0.12
	mathBarWidthRatio             = 0.04
	mathBarMinWidth               = 0.5
	mathPairChildCount            = 2
	mathDoubleFactor              = 2.0
)

// mathRun is one painted leaf (or fraction rule) inside a math box,
// positioned by its baseline offset from the box content top.
type mathRun struct {
	x        float64
	baseline float64
	w        float64
	text     string
	style    *ResolvedStyle
	bar      bool
}

// mathMeasured is a measured math subtree: content size, the math
// axis offset from the top, and leaf runs in subtree coordinates.
type mathMeasured struct {
	w, h float64
	axis float64
	runs []mathRun
}

// mathContext carries the depth and compact state one math layout
// pass shares. script marks leaves reached through a script
// position, which is how the compact factors find them.
type mathContext struct {
	depth        int
	baseDepth    int
	styleCompact bool
	shiftCompact bool
	script       bool
	baseSize     float64 // scaled pt font size of the math element
}

// buildMathBox builds one atomic math box at (posX, posY) and paints
// its runs plus chrome. firstBaseline records the math axis so an
// inline placement can sit the axis on the surrounding line baseline.
func (e *engine) buildMathBox(node *html.Node, sty ResolvedStyle, _, posX, posY float64) *box {
	depthValue := MathDepthOf(&sty)
	ctx := mathContext{
		depth:        depthValue,
		baseDepth:    depthValue,
		styleCompact: MathStyleUsed(&sty) == MathStyleCompact,
		shiftCompact: MathShiftIsCompact(MathShiftUsed(&sty)),
		script:       false,
		baseSize:     e.scalePt(sty.FontSize),
	}

	measured := e.measureMath(node, ctx)
	contentW, contentH := measured.w, measured.h

	if sty.WidthPercent >= 0 {
		if cb := e.imageContainingWidth(); cb > 0 {
			contentW = cb * sty.WidthPercent / oneHundred
		}
	} else if sty.Width >= 0 {
		contentW = e.scalePt(sty.Width)
	}

	if sty.Height >= 0 {
		contentH = e.scalePt(sty.Height)
	}

	padL := e.scalePt(sty.PaddingLeft)
	padR := e.scalePt(sty.PaddingRight)
	padT := e.scalePt(sty.PaddingTop)
	padB := e.scalePt(sty.PaddingBottom)
	borderL := e.scalePt(borderPaint(sty.BorderLeft))
	borderR := e.scalePt(borderPaint(sty.BorderRight))
	borderT := e.scalePt(borderPaint(sty.BorderTop))
	borderB := e.scalePt(borderPaint(sty.BorderBottom))

	boxNode := &box{ //nolint:exhaustruct // intentional zero fields
		node: node, style: e.stylePtr(node), kind: boxKindReplaced, x: posX, y: posY,
		w:      contentW + padL + padR + borderL + borderR,
		height: contentH + padT + padB + borderT + borderB,
	}

	contentX := posX + borderL + padL
	contentY := posY + borderT + padT
	boxNode.firstBaseline = contentY + measured.axis

	start := len(e.ops)
	e.paintMathRuns(measured.runs, contentX, contentY, &sty)
	e.prependChrome(start, boxNode, sty, posX, posY, boxNode.w, boxNode.height)

	return boxNode
}

// paintMathRuns emits one OpText per leaf run and one OpLine per
// fraction rule, reusing the existing op kinds.
func (e *engine) paintMathRuns(runs []mathRun, contentX, contentY float64, sty *ResolvedStyle) {
	for idx := range runs {
		run := &runs[idx]

		if run.bar {
			e.add(Op{ //nolint:exhaustruct // intentional zero fields
				Kind: OpLine, X: contentX + run.x, Y: contentY + run.baseline, W: run.w, H: 0,
				Width: mathBarWidth(e, sty), R: sty.Color[0], G: sty.Color[1], B: sty.Color[2],
			})

			continue
		}

		face := e.faceFor(run.style)
		if face == nil || run.style == nil {
			continue
		}

		size := run.style.FontSize * e.scale

		e.add(Op{ //nolint:exhaustruct // intentional zero fields
			Kind: OpText, X: contentX + run.x, Y: contentY + run.baseline,
			W: e.measureTextFace(run.text, run.style), H: lineHeightOf(run.style) * e.scale,
			Text: run.text, Font: face, Size: size,
			InkDescent: e.fontDescentFace(face, size),
			R:          run.style.Color[0], G: run.style.Color[1], B: run.style.Color[2],
			Bold: run.style.FontWeight >= fontWeightBoldValue,
		})
	}
}

func mathBarWidth(e *engine, sty *ResolvedStyle) float64 {
	width := e.scalePt(sty.FontSize) * mathBarWidthRatio

	if width < mathBarMinWidth {
		return mathBarMinWidth
	}

	return width
}

// collectMathItem flattens a <math> element into one atomic inline
// item, mirroring collectInlineBlockItem but stamping the math axis
// as the baseline source so the line aligns on it.
func (e *engine) collectMathItem(node *html.Node, sty ResolvedStyle, out *[]inlineItem) {
	avail := e.inlineCBW
	if avail <= 0 {
		avail = e.opts.Width
	}

	opStart := len(e.ops)
	cblock := e.build(node, avail, 0, 0)
	opEnd := len(e.ops)

	if cblock == nil {
		return
	}

	item := inlineItem{ //nolint:exhaustruct // intentional zero fields
		img: true, w: cblock.w, h: cblock.height, style: e.stylePtr(node),
		blockBox: cblock, opStart: opStart, opEnd: opEnd,
		marginL: e.scalePt(sty.MarginLeft), marginR: e.scalePt(sty.MarginRight),
	}

	if cblock.firstBaseline > 0 {
		item.sourceBaseline = cblock.firstBaseline - cblock.y
		item.sourceBaselineSet = true
	}

	*out = append(*out, item)
	e.stampInlineRelative(*out, len(*out)-1, sty)
}

// measureMath measures one math subtree at the context depth. Script
// positions recurse with depth plus one and the script flag set.
func (e *engine) measureMath(node *html.Node, ctx mathContext) mathMeasured {
	if node == nil {
		return mathMeasured{} //nolint:exhaustruct // empty measure
	}

	if node.Type == html.TextNode {
		return e.measureMathLeaf(mathLeafText(node.Text), e.stylePtr(node), false, ctx)
	}

	switch node.Name {
	case "mi", "mn", "mo", "mtext":
		return e.measureMathLeaf(mathLeafText(node.TextContent()), e.stylePtr(node), node.Name == "mo", ctx)
	case "mfrac", "msup", "msub":
		if measured, ok := e.measureMathStackedPair(node, ctx); ok {
			return measured
		}
	case "mover", "munder":
		if measured, ok := e.measureMathOverUnderPair(node, ctx); ok {
			return measured
		}
	}

	// Sequences and every unknown container flatten in order at the
	// same depth, which is the documented bound for elements this
	// subset does not stack.
	return e.measureMathSequence(mathChildren(node), ctx)
}

func (e *engine) measureMathStackedPair(node *html.Node, ctx mathContext) (mathMeasured, bool) {
	kids := mathChildren(node)

	if len(kids) != mathPairChildCount {
		return mathMeasured{w: 0, h: 0, axis: 0, runs: nil}, false
	}

	switch node.Name {
	case "mfrac":
		return e.measureMathFrac(kids[0], kids[1], ctx), true
	case "msup":
		return e.measureMathScript(kids[0], kids[1], ctx, true), true
	case "msub":
		return e.measureMathScript(kids[0], kids[1], ctx, false), true
	default:
		return mathMeasured{w: 0, h: 0, axis: 0, runs: nil}, false
	}
}

func (e *engine) measureMathOverUnderPair(node *html.Node, ctx mathContext) (mathMeasured, bool) {
	kids := mathChildren(node)

	if len(kids) != mathPairChildCount {
		return mathMeasured{w: 0, h: 0, axis: 0, runs: nil}, false
	}

	switch node.Name {
	case "mover":
		return e.measureMathOverUnder(kids[0], kids[1], ctx, true), true
	case "munder":
		return e.measureMathOverUnder(kids[0], kids[1], ctx, false), true
	default:
		return mathMeasured{w: 0, h: 0, axis: 0, runs: nil}, false
	}
}

// mathChildren returns the layout children of one math container:
// element children plus text nodes with non-space ink.
func mathChildren(node *html.Node) []*html.Node {
	kids := make([]*html.Node, 0, len(node.Children))

	for _, child := range node.Children {
		if child.Type == html.TextNode && strings.TrimSpace(child.Text) == "" {
			continue
		}

		kids = append(kids, child)
	}

	return kids
}

func mathLeafScale(ctx mathContext, operator bool) float64 {
	scale := MathScriptFontScale(ctx.depth)

	if operator && ctx.styleCompact {
		scale *= mathStyleCompactOperatorScale
	}

	if ctx.script && ctx.styleCompact {
		scale *= mathStyleCompactScriptScale
	}

	if ctx.script && ctx.shiftCompact {
		scale *= mathShiftCompactScriptScale
	}

	return scale
}

// measureMathLeaf measures one token leaf at the context depth with
// the compact factors applied for operators and script positions.
func (e *engine) measureMathLeaf(text string, style *ResolvedStyle, operator bool, ctx mathContext) mathMeasured {
	if text == "" || style == nil {
		return mathMeasured{} //nolint:exhaustruct // empty measure
	}

	scale := mathLeafScale(ctx, operator)

	scaled := *style
	scaled.FontSize *= scale

	if scaled.LineHeight > 0 {
		scaled.LineHeight *= scale
	}

	ascent, descent := e.inlineFontMetrics(text, &scaled)

	if ascent+descent <= 0 {
		size := scaled.FontSize * e.scale
		ascent = size * fallbackAscentRatio
		descent = size * fallbackDescentRatio
	}

	return mathMeasured{
		w:    e.measureTextFace(text, &scaled),
		h:    ascent + descent,
		axis: ascent,
		runs: []mathRun{{x: 0, baseline: ascent, w: 0, text: text, style: &scaled, bar: false}},
	}
}

func mathLeafText(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func (ctx mathContext) scriptCtx() mathContext {
	next := ctx
	next.depth++
	next.script = true

	return next
}

func (ctx mathContext) stackGap() float64 {
	gap := mathStackGapRatio * ctx.baseSize
	if ctx.styleCompact || ctx.shiftCompact {
		gap *= mathStackGapCompactRatio
	}

	return gap
}

func (ctx mathContext) shiftFactor() float64 {
	if ctx.shiftCompact {
		return mathShiftCompactFactor
	}

	return 1
}

// offsetMathRuns returns a copy of runs shifted by (dx, dy).
func offsetMathRuns(runs []mathRun, deltaX, deltaY float64) []mathRun {
	out := make([]mathRun, len(runs))
	copy(out, runs)

	for idx := range out {
		out[idx].x += deltaX
		out[idx].baseline += deltaY
	}

	return out
}

func appendMathRuns(dst []mathRun, src []mathRun, deltaX, deltaY float64) []mathRun {
	return append(dst, offsetMathRuns(src, deltaX, deltaY)...)
}

// measureMathFrac stacks numerator over denominator around a rule
// line, each at script depth, centered on the wider part.
func (e *engine) measureMathFrac(numNode, denNode *html.Node, ctx mathContext) mathMeasured {
	script := ctx.scriptCtx()
	num := e.measureMath(numNode, script)
	den := e.measureMath(denNode, script)

	gap := ctx.stackGap()
	pad := mathStackPadRatio * ctx.baseSize
	width := num.w

	if den.w > width {
		width = den.w
	}

	width += mathDoubleFactor * pad
	barY := num.h + gap
	denTop := barY + gap

	runs := make([]mathRun, 0, len(num.runs)+len(den.runs)+1)
	runs = appendMathRuns(runs, num.runs, (width-num.w)/inlineHalfDivisor, 0)
	runs = append(runs, mathRun{x: pad, baseline: barY, w: width - mathDoubleFactor*pad, text: "", style: nil, bar: true})
	runs = appendMathRuns(runs, den.runs, (width-den.w)/inlineHalfDivisor, denTop)

	return mathMeasured{w: width, h: denTop + den.h, axis: barY, runs: runs}
}

// measureMathScript places a superscript (raise) or subscript (drop)
// beside its base at script depth.
func (e *engine) measureMathScript(baseNode, scriptNode *html.Node, ctx mathContext, super bool) mathMeasured {
	base := e.measureMath(baseNode, ctx)
	script := e.measureMath(scriptNode, ctx.scriptCtx())

	var scriptTop float64

	if super {
		raise := mathScriptRaiseRatio * ctx.baseSize * ctx.shiftFactor()
		scriptTop = base.axis - raise - script.axis
	} else {
		drop := mathScriptDropRatio * ctx.baseSize * ctx.shiftFactor()
		scriptTop = base.axis + drop - script.axis
	}

	minTop := scriptTop
	if minTop > 0 {
		minTop = 0
	}

	bottom := base.h
	if baseBottom := scriptTop + script.h; baseBottom > bottom {
		bottom = baseBottom
	}

	runs := make([]mathRun, 0, len(base.runs)+len(script.runs))
	runs = appendMathRuns(runs, base.runs, 0, -minTop)
	runs = appendMathRuns(runs, script.runs, base.w, scriptTop-minTop)

	return mathMeasured{w: base.w + script.w, h: bottom - minTop, axis: base.axis - minTop, runs: runs}
}

// measureMathOverUnder centers an over or under script (at script
// depth) above or below its base.
func (e *engine) measureMathOverUnder(baseNode, scriptNode *html.Node, ctx mathContext, over bool) mathMeasured {
	base := e.measureMath(baseNode, ctx)
	script := e.measureMath(scriptNode, ctx.scriptCtx())

	width := base.w
	if script.w > width {
		width = script.w
	}

	gap := ctx.stackGap() / inlineHalfDivisor

	var baseTop float64

	var scriptTop float64

	if over {
		scriptTop = -(script.h + gap)
	} else {
		scriptTop = base.h + gap
	}

	minTop := scriptTop
	if minTop > 0 {
		minTop = 0
	}

	bottom := baseTop + base.h
	if scriptBottom := scriptTop + script.h; scriptBottom > bottom {
		bottom = scriptBottom
	}

	runs := make([]mathRun, 0, len(base.runs)+len(script.runs))
	runs = appendMathRuns(runs, base.runs, (width-base.w)/inlineHalfDivisor, baseTop-minTop)
	runs = appendMathRuns(runs, script.runs, (width-script.w)/inlineHalfDivisor, scriptTop-minTop)

	return mathMeasured{w: width, h: bottom - minTop, axis: base.axis + baseTop - minTop, runs: runs}
}

// measureMathSequence lays children left to right on one shared axis.
func (e *engine) measureMathSequence(kids []*html.Node, ctx mathContext) mathMeasured {
	var measured mathMeasured

	parts := make([]mathMeasured, 0, len(kids))

	for _, kid := range kids {
		part := e.measureMath(kid, ctx)
		parts = append(parts, part)
		measured.w += part.w

		if part.axis > measured.axis {
			measured.axis = part.axis
		}
	}

	cursorX := 0.0

	for _, part := range parts {
		dy := measured.axis - part.axis
		measured.runs = appendMathRuns(measured.runs, part.runs, cursorX, dy)

		if bottom := dy + part.h; bottom > measured.h {
			measured.h = bottom
		}

		cursorX += part.w
	}

	return measured
}
