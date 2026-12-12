package layout

import (
	"math"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

const (
	cornerBottomShapeProp   = "corner-bottom-shape"
	cornerBottomKeyword     = "corner-bottom"
	cornerInlineEndKeyword  = "corner-inline-end"
	cornerBottomLeftKeyword = "corner-bottom-left"
	cornerEndStartKeyword   = "corner-end-start"
)

const (
	cornerTopShapeProp       = "corner-top-shape"
	cornerTopKeyword         = "corner-top"
	cornerInlineStartKeyword = "corner-inline-start"
	cornerTopRightKeyword    = "corner-top-right"
	cornerStartStartKeyword  = "corner-start-start"
)

const (
	cornerTopLeftShapeProp     = "corner-top-left-shape"
	cornerBottomRightShapeProp = "corner-bottom-right-shape"
	cornerStartStartShapeProp  = "corner-start-start-shape"
	cornerEndEndShapeProp      = "corner-end-end-shape"
	cornerRightShapeProp       = "corner-right-shape"
	cornerBlockStartShapeProp  = "corner-block-start-shape"
	cornerInlineStartShapeProp = "corner-inline-start-shape"
	cornerLeftKeyword          = "corner-left"
	cornerBlockStartKeyword    = "corner-block-start"
	cornerTopLeftKeyword       = "corner-top-left"
	cornerStartEndKeyword      = "corner-start-end"
)

const (
	cornerCurveTwo = 2
)

const (
	cornerTopRightShapeProp   = "corner-top-right-shape"
	cornerBottomLeftShapeProp = "corner-bottom-left-shape"
	cornerStartEndShapeProp   = "corner-start-end-shape"
	cornerEndStartShapeProp   = "corner-end-start-shape"
	cornerLeftShapeProp       = "corner-left-shape"
	cornerBlockEndShapeProp   = "corner-block-end-shape"
	cornerInlineEndShapeProp  = "corner-inline-end-shape"
	cornerRightKeyword        = "corner-right"
	cornerBlockEndKeyword     = "corner-block-end"
	cornerBottomRightKeyword  = "corner-bottom-right"
	cornerEndEndKeyword       = "corner-end-end"
)

// Corner shapes (CSS Borders 4 draft, phase 102.3): corner-shape plus its
// per-corner, pair, side, and single-corner longhands and shorthands.
//
// This file is the parse, validate, map, and geometry layer only. It does
// not paint. The local paint path (layout_chrome.go prependChrome and
// paint.go roundedRectPathCorners) still emits rounded rectangles from the
// BorderRadius fields and has no corner-shape consumer, and ResolvedStyle
// has no per-corner shape fields yet. Wiring therefore needs three hooks in
// shared files, listed again in the phase report:
//
//  1. validCascadeValue (style_cascade.go) routes the 34 corner* names to
//     ValidCornerShapeCascadeValue, so a malformed later declaration never
//     wins over an earlier valid one.
//  2. applyBorderGroup (style_properties.go) routes the same names to
//     ApplyCornerShapeProps with a setter that stores K plus keyword on the
//     style. Until the style fields exist the setter may be nil: radius
//     pieces of the shorthands then still apply through the existing
//     radius setters, and shape pieces are validated and dropped.
//  3. prependChrome (layout_chrome.go) plus drawFill/drawStroke (paint.go)
//     consume AppendCornerShapeOutline when CornerShapeIsRound is false.
//
// Upstream Blinkless at 12057074894d already does all three steps:
// style_corner_shape.go (store), style_corner_shape_pairs.go,
// style_corner_shape_side.go, style_corner_shape_corners.go,
// style_corner_shape_shorthand.go (parse and expand), and
// corner_shape_paint.go plus corner_path.go (paint). The K map and curve
// math here follow that implementation. One deliberate difference: upstream
// resolves logical corners through a fixed horizontal left-to-right map,
// while CornerShapeLogicalIndex reuses the local writing-mode and direction
// map (logicalBlockStartEdge and logicalInlineStartEdge in
// style_logical_border.go), the same map logicalRadiusCorner uses for
// border radii.
//
// Corner indices everywhere in this file are physical: 0 top-left,
// 1 top-right, 2 bottom-right, 3 bottom-left, the order usedBorderRadiiXY
// uses (border_radius.go:194).

// CornerShapeRoundK is the superellipse exponent for `round`, the initial
// shape. Keyword map (CSS Borders 4): round 1, squircle 2, square +Inf,
// bevel 0, scoop -1, notch -Inf. superellipse() takes any number, infinity,
// or -infinity.
const CornerShapeRoundK float64 = 1

const (
	cornerShapeSquircleK float64 = 2
	cornerShapeBevelK    float64 = 0
	cornerShapeScoopK    float64 = -1
)

// Shape keywords. Named keywords canonicalize to these interned constants,
// so storing a keyword never allocates. superellipse(<number>) returns the
// declared token as a subslice of the input instead of a rebuilt canonical
// string, for the same reason.
const (
	cornerShapeKeywordRound    = "round"
	cornerShapeKeywordScoop    = "scoop"
	cornerShapeKeywordBevel    = "bevel"
	cornerShapeKeywordNotch    = "notch"
	cornerShapeKeywordSquare   = "square"
	cornerShapeKeywordSquircle = "squircle"

	cornerShapeSuperellipsePrefix = "superellipse("
	cornerShapeInfinityKeyword    = "infinity"
	cornerShapeNegInfKeyword      = "-infinity"
)

const (
	cornerShapeSegments  = 8
	cornerShapePairCount = 2
	cornerShapeQuadCount = 4
)

// ParseCornerShapeValue parses one <corner-shape-value> into its superellipse
// K and keyword. ok is false for anything else, including lengths, so a
// radius token never passes as a shape. The match is case insensitive and
// never allocates: EqualFold compares without building a lowered copy, and
// the superellipse branch returns a subslice of the trimmed input.
func ParseCornerShapeValue(raw string) (float64, string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, "", false
	}

	switch {
	case strings.EqualFold(trimmed, cornerShapeKeywordRound):
		return CornerShapeRoundK, cornerShapeKeywordRound, true
	case strings.EqualFold(trimmed, cornerShapeKeywordSquircle):
		return cornerShapeSquircleK, cornerShapeKeywordSquircle, true
	case strings.EqualFold(trimmed, cornerShapeKeywordSquare):
		return math.Inf(1), cornerShapeKeywordSquare, true
	case strings.EqualFold(trimmed, cornerShapeKeywordBevel):
		return cornerShapeBevelK, cornerShapeKeywordBevel, true
	case strings.EqualFold(trimmed, cornerShapeKeywordScoop):
		return cornerShapeScoopK, cornerShapeKeywordScoop, true
	case strings.EqualFold(trimmed, cornerShapeKeywordNotch):
		return math.Inf(-1), cornerShapeKeywordNotch, true
	}

	return parseCornerShapeSuperellipse(trimmed)
}

// parseCornerShapeSuperellipse parses superellipse(<number> | infinity |
// -infinity). A leading + on infinity is tolerated. NaN and bare inf
// spellings are rejected; only the infinity keywords produce an infinite K.
//
//nolint:cyclop // parseCornerShapeSuperellipse keeps its decision branches together
func parseCornerShapeSuperellipse(token string) (float64, string, bool) {
	prefixLen := len(cornerShapeSuperellipsePrefix)
	if len(token) <= prefixLen || token[len(token)-1] != ')' ||
		!strings.EqualFold(token[:prefixLen], cornerShapeSuperellipsePrefix) {
		return 0, "", false
	}

	inner := strings.TrimSpace(token[prefixLen : len(token)-1])
	if inner == "" || strings.ContainsAny(inner, ",()") {
		return 0, "", false
	}

	if strings.EqualFold(strings.TrimPrefix(inner, "+"), cornerShapeInfinityKeyword) {
		return math.Inf(1), token, true
	}

	if strings.EqualFold(inner, cornerShapeNegInfKeyword) {
		return math.Inf(-1), token, true
	}

	number, parsed := css.ParseNumber(inner)
	if !parsed || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, "", false
	}

	return number, token, true
}

// cornerShapeKind classifies one of the 34 owned property names.
type cornerShapeKind int

const (
	cornerShapeKindSingleShape     cornerShapeKind = iota // one corner, shape only
	cornerShapeKindPairShape                              // two corners, shape only
	cornerShapeKindSides                                  // corner-shape: 1-4 shapes
	cornerShapeKindSideShorthand                          // corner-<side>: radius || 1-2 shapes
	cornerShapeKindSingleShorthand                        // corner-<corner>: radius || 1 shape
	cornerShapeKindTopShorthand                           // corner: border-radius || 1-4 shapes
)

func cornerShapeKindOf(prop string) (cornerShapeKind, bool) {
	switch prop {
	case cornerTopLeftShapeProp, cornerTopRightShapeProp,
		cornerBottomRightShapeProp, cornerBottomLeftShapeProp,
		cornerStartStartShapeProp, cornerStartEndShapeProp,
		cornerEndStartShapeProp, cornerEndEndShapeProp:
		return cornerShapeKindSingleShape, true
	case cornerTopShapeProp, cornerBottomShapeProp, cornerLeftShapeProp, cornerRightShapeProp,
		cornerBlockStartShapeProp, cornerBlockEndShapeProp,
		cornerInlineStartShapeProp, cornerInlineEndShapeProp:
		return cornerShapeKindPairShape, true
	case "corner-shape":
		return cornerShapeKindSides, true
	case cornerTopKeyword, cornerRightKeyword, cornerBottomKeyword, cornerLeftKeyword,
		cornerBlockStartKeyword, cornerBlockEndKeyword, cornerInlineStartKeyword, cornerInlineEndKeyword:
		return cornerShapeKindSideShorthand, true
	case cornerTopLeftKeyword, cornerTopRightKeyword, cornerBottomRightKeyword, cornerBottomLeftKeyword,
		cornerStartStartKeyword, cornerStartEndKeyword, cornerEndStartKeyword, cornerEndEndKeyword:
		return cornerShapeKindSingleShorthand, true
	case "corner":
		return cornerShapeKindTopShorthand, true
	default:
		return 0, false
	}
}

// CornerShapePhysicalIndex maps a physical corner name to its index:
// top-left 0, top-right 1, bottom-right 2, bottom-left 3.
func CornerShapePhysicalIndex(name string) (int, bool) {
	switch name {
	case "top-left":
		return 0, true
	case "top-right":
		return 1, true
	case "bottom-right":
		return cornerShapePairCount, true
	case "bottom-left":
		return cornerShapeQuadCount - 1, true
	default:
		return 0, false
	}
}

// CornerShapeLogicalIndex maps a logical corner ("start-start",
// "start-end", "end-start", "end-end") to a physical corner index through
// the local writing-mode and direction map, the same conventions
// logicalRadiusCorner uses for border radii (style_logical_border.go:57).
// A nil style reads as horizontal left-to-right.
//
//nolint:cyclop // CornerShapeLogicalIndex keeps its decision branches together
func CornerShapeLogicalIndex(style *ResolvedStyle, logical string) (int, bool) {
	if style == nil {
		style = new(ResolvedStyle)
	}

	blockStart := logicalBlockStartEdge(style)
	inlineStart := logicalInlineStartEdge(style)

	var blockEdge, inlineEdge string

	switch logical {
	case "start-start":
		blockEdge, inlineEdge = blockStart, inlineStart
	case "start-end":
		blockEdge, inlineEdge = blockStart, logicalOppositeEdge(inlineStart)
	case "end-start":
		blockEdge, inlineEdge = logicalOppositeEdge(blockStart), inlineStart
	case "end-end":
		blockEdge, inlineEdge = logicalOppositeEdge(blockStart), logicalOppositeEdge(inlineStart)
	default:
		return 0, false
	}

	switch {
	case blockEdge == "top" && inlineEdge == "left", blockEdge == "left" && inlineEdge == "top":
		return 0, true
	case blockEdge == "top" && inlineEdge == "right", blockEdge == "right" && inlineEdge == "top":
		return 1, true
	case blockEdge == "bottom" && inlineEdge == "right", blockEdge == "right" && inlineEdge == "bottom":
		return cornerShapePairCount, true
	case blockEdge == "bottom" && inlineEdge == "left", blockEdge == "left" && inlineEdge == "bottom":
		return cornerShapeQuadCount - 1, true
	default:
		return 0, false
	}
}

// CornerShapePropCorners returns the physical corner indices, in declaration
// order, for a single-corner or pair shape property, its side shorthand, or
// its single-corner shorthand. count is 1 for single corners and 2 for
// pairs and sides. ok is false for corner, corner-shape, and unknown names.
//
//nolint:cyclop,funlen // CornerShapePropCorners keeps its decision branches together
func CornerShapePropCorners(style *ResolvedStyle, prop string) ([cornerShapePairCount]int, int, bool) {
	var corners [cornerShapePairCount]int

	physical := func(names ...string) ([cornerShapePairCount]int, int, bool) {
		for idx, name := range names {
			corner, ok := CornerShapePhysicalIndex(name)
			if !ok {
				return corners, 0, false
			}

			corners[idx] = corner
		}

		return corners, len(names), true
	}

	logical := func(names ...string) ([cornerShapePairCount]int, int, bool) {
		for idx, name := range names {
			corner, ok := CornerShapeLogicalIndex(style, name)
			if !ok {
				return corners, 0, false
			}

			corners[idx] = corner
		}

		return corners, len(names), true
	}

	switch prop {
	case cornerTopLeftShapeProp, cornerTopLeftKeyword:
		return physical("top-left")
	case cornerTopRightShapeProp, cornerTopRightKeyword:
		return physical("top-right")
	case cornerBottomRightShapeProp, cornerBottomRightKeyword:
		return physical("bottom-right")
	case cornerBottomLeftShapeProp, cornerBottomLeftKeyword:
		return physical("bottom-left")
	case cornerStartStartShapeProp, cornerStartStartKeyword:
		return logical("start-start")
	case cornerStartEndShapeProp, cornerStartEndKeyword:
		return logical("start-end")
	case cornerEndStartShapeProp, cornerEndStartKeyword:
		return logical("end-start")
	case cornerEndEndShapeProp, cornerEndEndKeyword:
		return logical("end-end")
	case cornerTopShapeProp, cornerTopKeyword:
		return physical("top-left", "top-right")
	case cornerBottomShapeProp, cornerBottomKeyword:
		return physical("bottom-left", "bottom-right")
	case cornerLeftShapeProp, cornerLeftKeyword:
		return physical("top-left", "bottom-left")
	case cornerRightShapeProp, cornerRightKeyword:
		return physical("top-right", "bottom-right")
	case cornerBlockStartShapeProp, cornerBlockStartKeyword:
		return logical("start-start", "start-end")
	case cornerBlockEndShapeProp, cornerBlockEndKeyword:
		return logical("end-start", "end-end")
	case cornerInlineStartShapeProp, cornerInlineStartKeyword:
		return logical("start-start", "end-start")
	case cornerInlineEndShapeProp, cornerInlineEndKeyword:
		return logical("start-end", "end-end")
	default:
		return corners, 0, false
	}
}

// cornerPieces is one shorthand value split into its radius tokens (kept in
// order, including a slash token) and its shape tokens. The fixed arrays
// keep the split allocation free; the joined radius string is built only on
// the apply path.
type cornerPieces struct {
	radiusToks  [9]string // radius tokens plus at most one "/" token
	radiusCount int       // count excluding "/"
	slashCount  int
	shapeKs     [cornerShapeQuadCount]float64
	shapeKws    [cornerShapeQuadCount]string
	shapeCount  int
	tokenCount  int
}

// splitCornerPieces partitions value tokens: a token that parses as a shape
// value goes to the shape piece, "/" and everything else goes to the radius
// piece, so radius validation rejects junk as a whole. A slash attached to
// its neighbouring radii (`16pt/8pt`) expands into three tokens. The boolean
// is false when the token count overflows the fixed buffers.
//
//nolint:gocognit,cyclop,funlen // splitCornerPieces keeps its nested guards with the steps they protect
func splitCornerPieces(value string) (cornerPieces, bool) {
	var pieces cornerPieces

	var raw [16]string

	rawCount := splitSpaceTokens(value, raw[:])
	if rawCount > len(raw) {
		pieces.tokenCount = rawCount

		return pieces, false
	}

	var toks [20]string

	count := 0

	for idx := 0; idx < rawCount && idx < len(raw); idx++ {
		token := raw[idx]
		if !strings.Contains(token, "/") {
			if count < len(toks) {
				toks[count] = token
			}

			count++

			continue
		}

		for partIdx, part := range strings.Split(token, "/") {
			if partIdx > 0 {
				if count < len(toks) {
					toks[count] = "/"
				}

				count++
			}

			if part == "" {
				continue
			}

			if count < len(toks) {
				toks[count] = part
			}

			count++
		}
	}

	pieces.tokenCount = count

	if count == 0 || count > len(toks) {
		return pieces, false
	}

	radiusIdx := 0

	for idx := range count {
		token := toks[idx]

		if kValue, keyword, ok := ParseCornerShapeValue(token); ok {
			if pieces.shapeCount < len(pieces.shapeKs) {
				pieces.shapeKs[pieces.shapeCount] = kValue
				pieces.shapeKws[pieces.shapeCount] = keyword
			}

			pieces.shapeCount++

			continue
		}

		if token == "/" {
			pieces.slashCount++
		} else {
			pieces.radiusCount++
		}

		if radiusIdx < len(pieces.radiusToks) {
			pieces.radiusToks[radiusIdx] = token
			radiusIdx++
		}
	}

	return pieces, true
}

// radiusPieceText rejoins the radius tokens, slash included, in order.
func (pieces cornerPieces) radiusPieceText() string {
	joined := ""

	for idx := 0; idx < pieces.radiusCount+pieces.slashCount && idx < len(pieces.radiusToks); idx++ {
		if joined != "" {
			joined += " "
		}

		joined += pieces.radiusToks[idx]
	}

	return joined
}

// validCornerRadiusPieceTokens mirrors validBorderRadiusTokens for one
// shorthand radius piece: every non-slash token is a non-negative length or
// percentage, at most one slash, and at most maxPerAxis tokens per axis.
func validCornerRadiusPieceTokens(pieces cornerPieces, maxPerAxis int) bool {
	if pieces.slashCount > 1 {
		return false
	}

	beforeSlash, afterSlash := 0, 0
	seenSlash := false

	for idx := 0; idx < pieces.radiusCount+pieces.slashCount && idx < len(pieces.radiusToks); idx++ {
		token := pieces.radiusToks[idx]
		if token == "/" {
			seenSlash = true

			continue
		}

		length, _, ok := css.ParseLength(token)
		if !ok || length < 0 {
			return false
		}

		if seenSlash {
			afterSlash++
		} else {
			beforeSlash++
		}
	}

	return beforeSlash <= maxPerAxis && afterSlash <= maxPerAxis
}

// ValidCornerShapeCascadeValue is the cascade gate for the 34 corner*
// names. Wire it into validCascadeValue (style_cascade.go) beside the
// border gate: a false return rejects the declaration before it can win,
// so a malformed later value preserves the earlier valid winner. var() and
// CSS-wide keywords pass, matching validBorderCascadeValue. Unknown
// properties also pass.
//
//nolint:cyclop // ValidCornerShapeCascadeValue keeps its decision branches together
func ValidCornerShapeCascadeValue(prop, value string) bool {
	kind, owned := cornerShapeKindOf(prop)
	if !owned {
		return true
	}

	text := strings.ToLower(strings.TrimSpace(value))
	if containsVarFunc(value) || tableWideKeyword(text) {
		return true
	}

	pieces, ok := splitCornerPieces(value)
	if !ok {
		return false
	}

	switch kind {
	case cornerShapeKindSingleShape:
		return pieces.shapeCount == 1 && pieces.radiusCount == 0 && pieces.slashCount == 0
	case cornerShapeKindPairShape:
		return pieces.shapeCount >= 1 && pieces.shapeCount <= cornerShapePairCount &&
			pieces.radiusCount == 0 && pieces.slashCount == 0
	case cornerShapeKindSides:
		return pieces.shapeCount >= 1 && pieces.shapeCount <= cornerShapeQuadCount &&
			pieces.radiusCount == 0 && pieces.slashCount == 0
	case cornerShapeKindSideShorthand:
		if pieces.shapeCount > cornerShapePairCount {
			return false
		}

		if pieces.radiusCount == 0 {
			return pieces.shapeCount >= 1 && pieces.slashCount == 0
		}

		return validCornerRadiusPieceTokens(pieces, cornerShapePairCount)
	case cornerShapeKindSingleShorthand:
		if pieces.shapeCount > 1 {
			return false
		}

		if pieces.radiusCount == 0 {
			return pieces.shapeCount == 1 && pieces.slashCount == 0
		}

		return validCornerRadiusPieceTokens(pieces, cornerShapePairCount)
	case cornerShapeKindTopShorthand:
		if pieces.shapeCount > cornerShapeQuadCount {
			return false
		}

		if pieces.radiusCount == 0 {
			return pieces.shapeCount >= 1 && pieces.slashCount == 0
		}

		return validCornerRadiusPieceTokens(pieces, cornerShapeQuadCount)
	default:
		return false
	}
}

// ExpandCornerShapeValue parses a corner-shape value (one to four shape
// tokens) into per-corner K values and keywords in top-left, top-right,
// bottom-right, bottom-left order, with the border-radius copy rules: one
// value sets all four, two values set top-left and bottom-right then
// top-right and bottom-left, three values set top-left, top-right and
// bottom-left, then bottom-right. ok is false for zero tokens, more than
// four, or any non-shape token.
func ExpandCornerShapeValue(value string) ([cornerShapeQuadCount]float64, [cornerShapeQuadCount]string, bool) {
	var kValues [cornerShapeQuadCount]float64

	var keywords [cornerShapeQuadCount]string

	pieces, ok := splitCornerPieces(value)
	if !ok || pieces.radiusCount > 0 || pieces.slashCount > 0 ||
		pieces.shapeCount == 0 || pieces.shapeCount > cornerShapeQuadCount {
		return kValues, keywords, false
	}

	for idx := range kValues {
		kValues[idx], keywords[idx] = expandCornerShapePiece(pieces, idx)
	}

	return kValues, keywords, true
}

// ParseCornerShapePair parses a one-or-two-value pair shape declaration.
// One value sets both corners, so the second return repeats the first.
func ParseCornerShapePair(value string) (float64, float64, string, string, bool) {
	pieces, ok := splitCornerPieces(value)
	if !ok || pieces.radiusCount > 0 || pieces.slashCount > 0 ||
		pieces.shapeCount == 0 || pieces.shapeCount > cornerShapePairCount {
		return 0, 0, "", "", false
	}

	firstK, firstKeyword := pieces.shapeKs[0], pieces.shapeKws[0]
	if pieces.shapeCount == 1 {
		return firstK, firstK, firstKeyword, firstKeyword, true
	}

	return firstK, pieces.shapeKs[1], firstKeyword, pieces.shapeKws[1], true
}

// CornerShapeSetter stores one parsed corner shape. corner is a physical
// index (0 top-left, 1 top-right, 2 bottom-right, 3 bottom-left), kValue is
// the superellipse K, and keyword is the canonical declared form. A nil
// setter validates and applies radius pieces only; shape pieces drop.
type CornerShapeSetter func(style *ResolvedStyle, corner int, kValue float64, keyword string)

// ApplyCornerShapeProps handles all 34 corner* properties. Wire it into
// applyBorderGroup (style_properties.go) with the real setter once the
// style store exists. It reports true for owned names even when the value
// is malformed; a malformed value stores nothing, so the previous
// declaration stays. Radius pieces go through the existing setters
// (setCornerRadius, setBorderRadius) on the existing BorderRadius fields;
// a missing radius piece resets the radius to 0 and a missing shape piece
// resets the shape to round, the way border shorthands reset omitted parts.
//
//nolint:cyclop // ApplyCornerShapeProps keeps its decision branches together
func ApplyCornerShapeProps(style *ResolvedStyle, prop, value string, fsize float64, set CornerShapeSetter) bool {
	kind, owned := cornerShapeKindOf(prop)
	if !owned || style == nil {
		return false
	}

	if !ValidCornerShapeCascadeValue(prop, value) {
		return true
	}

	// var() and CSS-wide keywords pass the gate but carry no literal pieces
	// here; the cascade resolves custom properties before apply, and wide
	// keywords need per-property reset handling in the integrator's store.
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	switch kind {
	case cornerShapeKindSingleShape:
		kValue, keyword, ok := ParseCornerShapeValue(value)
		if !ok {
			return true
		}

		corners, count, cok := CornerShapePropCorners(style, prop)
		if cok && count == 1 {
			storeCornerShape(style, corners[0], kValue, keyword, set)
		}
	case cornerShapeKindPairShape:
		firstK, secondK, firstKeyword, secondKeyword, ok := ParseCornerShapePair(value)
		if !ok {
			return true
		}

		corners, count, cok := CornerShapePropCorners(style, prop)
		if cok && count == cornerShapePairCount {
			storeCornerShape(style, corners[0], firstK, firstKeyword, set)
			storeCornerShape(style, corners[1], secondK, secondKeyword, set)
		}
	case cornerShapeKindSides:
		kValues, keywords, ok := ExpandCornerShapeValue(value)
		if !ok {
			return true
		}

		for idx := range kValues {
			storeCornerShape(style, idx, kValues[idx], keywords[idx], set)
		}
	case cornerShapeKindSideShorthand:
		applyCornerSideShorthand(style, prop, value, fsize, set)
	case cornerShapeKindSingleShorthand:
		applyCornerSingleShorthand(style, prop, value, fsize, set)
	case cornerShapeKindTopShorthand:
		applyCornerTopShorthand(style, value, fsize, set)
	}

	return true
}

func storeCornerShape(style *ResolvedStyle, corner int, kValue float64, keyword string, set CornerShapeSetter) {
	if set != nil {
		set(style, corner, kValue, keyword)
	}
}

// physicalRadiusFieldPointers returns the X and Y radius fields for one
// physical corner index, mirroring physicalRadiusCorner by index.
func physicalRadiusFieldPointers(style *ResolvedStyle, corner int) (*float64, *float64, bool) {
	switch corner {
	case 0:
		return &style.BorderRadiusTopLeft, &style.BorderRadiusTopLeftY, true
	case 1:
		return &style.BorderRadiusTopRight, &style.BorderRadiusTopRightY, true
	case cornerShapePairCount:
		return &style.BorderRadiusBottomRight, &style.BorderRadiusBottomRightY, true
	case cornerShapeQuadCount - 1:
		return &style.BorderRadiusBottomLeft, &style.BorderRadiusBottomLeftY, true
	default:
		return nil, nil, false
	}
}

func applyCornerRadiusPiece(
	style *ResolvedStyle, corners [cornerShapePairCount]int, count int, pieces cornerPieces, fsize float64,
) {
	piece := "0"
	if pieces.radiusCount > 0 {
		piece = pieces.radiusPieceText()
	}

	for idx := range count {
		destX, destY, ok := physicalRadiusFieldPointers(style, corners[idx])
		if ok {
			setCornerRadius(style, destX, destY, piece, fsize)
		}
	}
}

func applyCornerSideShapes(
	style *ResolvedStyle, corners [cornerShapePairCount]int, count int, pieces cornerPieces, set CornerShapeSetter,
) {
	switch pieces.shapeCount {
	case 0:
		for idx := range count {
			storeCornerShape(style, corners[idx], CornerShapeRoundK, cornerShapeKeywordRound, set)
		}
	case 1:
		for idx := range count {
			storeCornerShape(style, corners[idx], pieces.shapeKs[0], pieces.shapeKws[0], set)
		}
	default:
		for idx := range count {
			storeCornerShape(style, corners[idx], pieces.shapeKs[idx], pieces.shapeKws[idx], set)
		}
	}
}

func applyCornerSideShorthand(style *ResolvedStyle, prop, value string, fsize float64, set CornerShapeSetter) {
	corners, count, ok := CornerShapePropCorners(style, prop)
	if !ok || count != cornerShapePairCount {
		return
	}

	pieces, splitOK := splitCornerPieces(value)
	if !splitOK {
		return
	}

	applyCornerRadiusPiece(style, corners, count, pieces, fsize)
	applyCornerSideShapes(style, corners, count, pieces, set)
}

func applyCornerSingleShorthand(style *ResolvedStyle, prop, value string, fsize float64, set CornerShapeSetter) {
	corners, count, ok := CornerShapePropCorners(style, prop)
	if !ok || count != 1 {
		return
	}

	pieces, splitOK := splitCornerPieces(value)
	if !splitOK {
		return
	}

	applyCornerRadiusPiece(style, corners, count, pieces, fsize)

	if pieces.shapeCount == 1 {
		storeCornerShape(style, corners[0], pieces.shapeKs[0], pieces.shapeKws[0], set)
	} else {
		storeCornerShape(style, corners[0], CornerShapeRoundK, cornerShapeKeywordRound, set)
	}
}

func applyCornerTopShorthand(style *ResolvedStyle, value string, fsize float64, set CornerShapeSetter) {
	pieces, splitOK := splitCornerPieces(value)
	if !splitOK {
		return
	}

	if pieces.radiusCount == 0 {
		setBorderRadius(style, "0", fsize)
	} else {
		setBorderRadius(style, pieces.radiusPieceText(), fsize)
	}

	if pieces.shapeCount == 0 {
		for idx := range cornerShapeQuadCount {
			storeCornerShape(style, idx, CornerShapeRoundK, cornerShapeKeywordRound, set)
		}

		return
	}

	for idx := range cornerShapeQuadCount {
		kValue, keyword := expandCornerShapePiece(pieces, idx)
		storeCornerShape(style, idx, kValue, keyword, set)
	}
}

// expandCornerShapePiece applies the border-radius copy rules to an already
// split shape piece: index order is top-left, top-right, bottom-right,
// bottom-left.
func expandCornerShapePiece(pieces cornerPieces, corner int) (float64, string) {
	switch corner {
	case 0:
		return pieces.shapeKs[0], pieces.shapeKws[0]
	case 1:
		if pieces.shapeCount > 1 {
			return pieces.shapeKs[1], pieces.shapeKws[1]
		}

		return pieces.shapeKs[0], pieces.shapeKws[0]
	case cornerShapePairCount:
		// Bottom-right copies the third value when present, else the first.
		if pieces.shapeCount > cornerShapePairCount {
			return pieces.shapeKs[cornerShapePairCount], pieces.shapeKws[cornerShapePairCount]
		}

		return pieces.shapeKs[0], pieces.shapeKws[0]
	default:
		// Bottom-left copies the fourth value when present, else the
		// second value (three-value form), else the first.
		if pieces.shapeCount > cornerShapeQuadCount-1 {
			return pieces.shapeKs[cornerShapeQuadCount-1], pieces.shapeKws[cornerShapeQuadCount-1]
		}

		if pieces.shapeCount > 1 {
			return pieces.shapeKs[1], pieces.shapeKws[1]
		}

		return pieces.shapeKs[0], pieces.shapeKws[0]
	}
}

// CornerShapeIsRound reports whether every corner is round (K == 1). NaN
// reads as round so an unknown corner never diverts paint to a shaped path.
func CornerShapeIsRound(shapeK [cornerShapeQuadCount]float64) bool {
	for _, kValue := range shapeK {
		if math.IsNaN(kValue) {
			continue
		}

		if kValue != CornerShapeRoundK {
			return false
		}
	}

	return true
}

// CornerShapeUsedRadii resolves the used corner radii for a style and box,
// delegating to usedBorderRadiiXY (border_radius.go:194): percent radii,
// circular-corner Y copying, and the CSS overlap scale all apply before any
// shape curve is traced inside the corner box.
func CornerShapeUsedRadii(
	style ResolvedStyle, width, height float64,
) ([cornerShapeQuadCount]float64, [cornerShapeQuadCount]float64) {
	return usedBorderRadiiXY(style, width, height)
}

// CornerShapeCurvePoint returns the offset from a corner's outer point
// toward its inner corner at parameter t, for a finite K. t is 0 at the
// horizontal edge point (offset rx, 0) and 1 at the vertical edge point
// (offset 0, ry), for a corner whose inner direction is positive x and
// positive y (top-left in layout coordinates). The curve is the superellipse
// |u-1|^p + |v-1|^p = 1 with p = |K|+1, reflected across the bevel line for
// K < 0, matching upstream corner_shape_paint.go: so superellipse(1) is the
// round ellipse, superellipse(0) is the bevel line, and superellipse(-1) is
// the concave scoop. Square (+Inf) returns the outer point and notch (-Inf)
// the inner point for interior t; AppendCornerShapeOutline handles both as
// straight segments through those points. NaN K reads as round. Negative
// radii read as 0 and t clamps to [0, 1].
//
//nolint:cyclop // CornerShapeCurvePoint keeps its decision branches together
func CornerShapeCurvePoint(kValue, radiusX, radiusY, curveParam float64) (float64, float64) {
	if radiusX < 0 || math.IsNaN(radiusX) {
		radiusX = 0
	}

	if radiusY < 0 || math.IsNaN(radiusY) {
		radiusY = 0
	}

	if curveParam < 0 || math.IsNaN(curveParam) {
		curveParam = 0
	}

	if curveParam > 1 {
		curveParam = 1
	}

	if curveParam == 0 {
		return radiusX, 0
	}

	if curveParam == 1 {
		return 0, radiusY
	}

	if math.IsNaN(kValue) {
		kValue = CornerShapeRoundK
	}

	if math.IsInf(kValue, 1) {
		return 0, 0
	}

	if math.IsInf(kValue, -1) {
		return radiusX, radiusY
	}

	exponent := cornerCurveTwo / (math.Abs(kValue) + 1)
	angle := (1 - curveParam) * math.Pi / cornerCurveTwo
	curveX := 1 - math.Pow(math.Abs(math.Cos(angle)), exponent)
	curveY := 1 - math.Pow(math.Abs(math.Sin(angle)), exponent)

	offsetX, offsetY := curveX, curveY
	if kValue < 0 {
		offsetX, offsetY = 1-curveY, 1-curveX
	}

	return offsetX * radiusX, offsetY * radiusY
}

// CornerShapePoint is one outline point in layout coordinates (y down).
type CornerShapePoint struct {
	X, Y float64
}

// AppendCornerShapeOutline appends the closed outer outline of a shaped box
// to dst, clockwise from the top edge in layout coordinates. Each corner
// contributes its two edge points plus its interior: the outer corner point
// for square, the inner corner point for notch, nothing for bevel, and
// cornerShapeSegments-1 sampled points for other finite K. Radii are
// clamped per corner into the box; a zero-radius corner contributes only
// its outer point. The caller owns dst capacity: passing a slice with spare
// capacity covering 4*(cornerShapeSegments+1) points keeps the call
// allocation free. Round corners (K == 1) still emit sampled points; paint
// callers that want the existing ellipse path should gate on
// CornerShapeIsRound first.
func AppendCornerShapeOutline(
	dst []CornerShapePoint, originX, originY, width, height float64,
	radii, radiiY [cornerShapeQuadCount]float64, shapeK [cornerShapeQuadCount]float64,
) []CornerShapePoint {
	if !(width > 0 && height > 0) {
		return dst
	}

	clampedX, clampedY := radii, radiiY

	for idx := range clampedX {
		if !(clampedX[idx] > 0) {
			clampedX[idx] = 0
		}

		if clampedX[idx] > width {
			clampedX[idx] = width
		}

		if !(clampedY[idx] > 0) {
			clampedY[idx] = 0
		}

		if clampedY[idx] > height {
			clampedY[idx] = height
		}
	}

	// Clockwise from the top edge: top-right, bottom-right, bottom-left,
	// top-left. delta is the signed offset from the outer corner to the
	// inner corner; reverse runs the corner from its vertical edge point to
	// its horizontal edge point.
	type cornerTrace struct {
		corner  int
		outerX  float64
		outerY  float64
		deltaX  float64
		deltaY  float64
		reverse bool
	}

	traces := [cornerShapeQuadCount]cornerTrace{
		{
			corner: 1, outerX: originX + width, outerY: originY, deltaX: -clampedX[1], deltaY: clampedY[1], reverse: false,
		},
		{
			corner: cornerShapePairCount, outerX: originX + width, outerY: originY + height,
			deltaX: -clampedX[cornerShapePairCount], deltaY: -clampedY[cornerShapePairCount], reverse: true,
		},
		{
			corner: cornerShapeQuadCount - 1, outerX: originX, outerY: originY + height,
			deltaX: clampedX[cornerShapeQuadCount-1], deltaY: -clampedY[cornerShapeQuadCount-1], reverse: false,
		},
		{
			corner: 0, outerX: originX, outerY: originY, deltaX: clampedX[0], deltaY: clampedY[0], reverse: true,
		},
	}

	for _, trace := range traces {
		dst = appendCornerShapeTrace(dst, trace.outerX, trace.outerY, trace.deltaX,
			trace.deltaY, shapeK[trace.corner], trace.reverse)
	}

	return dst
}

//nolint:cyclop // appendCornerShapeTrace keeps its decision branches together
func appendCornerShapeTrace(
	dst []CornerShapePoint, outerX, outerY, deltaX, deltaY, kValue float64, reverse bool,
) []CornerShapePoint {
	horizontalEdge := CornerShapePoint{X: outerX + deltaX, Y: outerY}
	verticalEdge := CornerShapePoint{X: outerX, Y: outerY + deltaY}

	start, end := horizontalEdge, verticalEdge
	if reverse {
		start, end = verticalEdge, horizontalEdge
	}

	if deltaX == 0 || deltaY == 0 {
		return append(dst, CornerShapePoint{X: outerX, Y: outerY})
	}

	dst = append(dst, start)

	if math.IsNaN(kValue) {
		kValue = CornerShapeRoundK
	}

	switch {
	case math.IsInf(kValue, 1):
		dst = append(dst, CornerShapePoint{X: outerX, Y: outerY})
	case math.IsInf(kValue, -1):
		dst = append(dst, CornerShapePoint{X: outerX + deltaX, Y: outerY + deltaY})
	case kValue == cornerShapeBevelK:
		// Straight chamfer: start to end is the whole outline.
	default:
		signX, signY := 1.0, 1.0
		if deltaX < 0 {
			signX = -1
		}

		if deltaY < 0 {
			signY = -1
		}

		absX, absY := math.Abs(deltaX), math.Abs(deltaY)

		for step := 1; step < cornerShapeSegments; step++ {
			t := float64(step) / cornerShapeSegments
			if reverse {
				t = 1 - t
			}

			offsetX, offsetY := CornerShapeCurvePoint(kValue, absX, absY, t)
			dst = append(dst, CornerShapePoint{X: outerX + signX*offsetX, Y: outerY + signY*offsetY})
		}
	}

	return append(dst, end)
}
