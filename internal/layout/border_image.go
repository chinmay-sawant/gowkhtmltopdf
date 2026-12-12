//nolint:varnamelen // border-image parsing and painting
package layout

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"  // Register GIF decoder for cropBorderImage via image.Decode.
	_ "image/jpeg" // Register JPEG decoder for cropBorderImage via image.Decode.
	"image/png"
	"math"
	"strconv"
	"strings"
)

// storedBorderSource normalizes a border-image or mask-border source for
// storage. Empty, none, and wide keywords (initial, inherit, unset,
// revert) all mean no source and store as "", so paint falls back to the
// normal border instead of treating "none" as an active source that
// replaces it and paints nothing.
func storedBorderSource(value string) string {
	trimmed := strings.TrimSpace(value)
	low := strings.ToLower(trimmed)

	if trimmed == "" || low == cssDisplayNone || tableWideKeyword(low) {
		return ""
	}

	return trimmed
}

// applyBorderImageProps handles border-image and its longhands.
func applyBorderImageProps(style *ResolvedStyle, prop, value string) bool {
	if !validBorderImageCascadeValue(prop, value) {
		return false
	}

	switch prop {
	case borderImageProp:
		parseBorderImageShorthand(style, value)
	case borderImageSourceProp:
		style.BorderImageSource = storedBorderSource(value)
	case borderImageSliceProp:
		style.BorderImageSlice = strings.TrimSpace(value)
	case borderImageWidthProp:
		style.BorderImageWidth = strings.TrimSpace(value)
	case borderImageOutsetProp:
		style.BorderImageOutset = strings.TrimSpace(value)
	case borderImageRepeatProp:
		style.BorderImageRepeat = strings.TrimSpace(value)
	default:
		return false
	}

	return true
}

// validBorderImageCascadeValue is the acceptance rule for the border-image
// family. It mirrors the parsers below, so an invalid declaration neither
// wins the cascade nor overwrites an earlier valid value in the apply path.
// Wire it into validCascadeValue (style_cascade.go) beside the other
// per-family gates; unknown properties pass.
func validBorderImageCascadeValue(prop, value string) bool {
	text := strings.ToLower(strings.TrimSpace(value))

	if containsVarFunc(value) || tableWideKeyword(text) {
		return true
	}

	switch prop {
	case borderImageProp:
		return validBorderImageShorthandValue(value)
	case borderImageSourceProp:
		return validBorderImageSourceValue(value)
	case borderImageSliceProp:
		return validBorderImageSliceValue(value)
	case borderImageWidthProp:
		return validBorderImageDimensionValue(value, true)
	case borderImageOutsetProp:
		return validBorderImageDimensionValue(value, false)
	case borderImageRepeatProp:
		return validBorderImageRepeatValue(value)
	default:
		return true
	}
}

func validBorderImageSourceValue(value string) bool {
	trimmed := strings.TrimSpace(value)

	if strings.EqualFold(trimmed, cssDisplayNone) {
		return true
	}

	if isGradientFunc(trimmed) {
		return strings.HasSuffix(trimmed, ")")
	}

	if strings.HasPrefix(strings.ToLower(trimmed), "data:") {
		return true
	}

	_, ok := firstCSSUrl(trimmed)

	return ok
}

func validBorderImageSliceValue(value string) bool {
	withoutFill, _ := stripBorderImageFill(strings.TrimSpace(value))
	tokens := strings.Fields(withoutFill)

	if len(tokens) == 0 || len(tokens) > borderImageFullCount {
		return false
	}

	for _, token := range tokens {
		if !validBorderImageSliceToken(token) {
			return false
		}
	}

	return true
}

func validBorderImageSliceToken(token string) bool {
	if percent, ok := strings.CutSuffix(token, "%"); ok {
		number, err := strconv.ParseFloat(percent, 64)

		return err == nil && number >= 0
	}

	number, err := strconv.ParseFloat(token, 64)

	return err == nil && number >= 0
}

func validBorderImageDimensionValue(value string, allowAuto bool) bool {
	tokens := strings.Fields(strings.ReplaceAll(value, "/", " "))

	if len(tokens) == 0 || len(tokens) > borderImageFullCount {
		return false
	}

	for _, token := range tokens {
		if allowAuto && strings.EqualFold(token, "auto") {
			continue
		}

		if !validBorderImageDimensionToken(token) {
			return false
		}
	}

	return true
}

func validBorderImageDimensionToken(token string) bool {
	if percent, ok := strings.CutSuffix(token, "%"); ok {
		number, err := strconv.ParseFloat(percent, 64)

		return err == nil && number >= 0
	}

	if number, err := strconv.ParseFloat(token, 64); err == nil {
		return number >= 0
	}

	length, ok := plainLength(token, 0, 0)

	return ok && length >= 0
}

func validBorderImageRepeatValue(value string) bool {
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(value)))

	if len(tokens) == 0 || len(tokens) > maxBorderImageRepeatTokens {
		return false
	}

	for _, token := range tokens {
		if !isBorderImageRepeatToken(token) {
			return false
		}
	}

	return true
}

// validBorderImageShorthandValue parses into a scratch style with the same
// parser the shorthand applies through, then checks each expanded section,
// so an accepted value always expands the same way it validates.
func validBorderImageShorthandValue(value string) bool {
	trimmed := strings.TrimSpace(value)

	if strings.EqualFold(trimmed, cssDisplayNone) {
		return true
	}

	var scratch ResolvedStyle

	parseBorderImageShorthand(&scratch, value)

	if !borderImageShorthandSectionsValid(scratch) {
		return false
	}

	return borderImageShorthandAnySet(scratch)
}

// borderImageShorthandSectionsValid checks each expanded section of
// a parsed shorthand against its longhand rule.
func borderImageShorthandSectionsValid(scratch ResolvedStyle) bool {
	if scratch.BorderImageSlice != "" && !validBorderImageSliceValue(scratch.BorderImageSlice) {
		return false
	}

	if scratch.BorderImageWidth != "" && !validBorderImageDimensionValue(scratch.BorderImageWidth, true) {
		return false
	}

	if scratch.BorderImageOutset != "" && !validBorderImageDimensionValue(scratch.BorderImageOutset, false) {
		return false
	}

	if scratch.BorderImageRepeat != "" && !validBorderImageRepeatValue(scratch.BorderImageRepeat) {
		return false
	}

	return true
}

// borderImageShorthandAnySet reports whether the parser stored any
// section. A set source counts without rechecking: the shorthand
// parser stores the extracted url() target, not the raw url() form,
// so the longhand source validator would reject it here; a set
// source came from that extraction or from a gradient.
func borderImageShorthandAnySet(scratch ResolvedStyle) bool {
	return scratch.BorderImageSource != "" || scratch.BorderImageSlice != "" ||
		scratch.BorderImageWidth != "" || scratch.BorderImageOutset != "" ||
		scratch.BorderImageRepeat != ""
}

// Border-image property names dispatched by the apply and cascade
// entry points.
const (
	borderImageProp       = "border-image"
	borderImageSourceProp = "border-image-source"
	borderImageSliceProp  = "border-image-slice"
	borderImageWidthProp  = "border-image-width"
	borderImageOutsetProp = "border-image-outset"
	borderImageRepeatProp = "border-image-repeat"
)

const (
	maxBorderImageRepeatTokens = 2
	borderRepeatRound          = "round"
	borderRepeatRepeat         = "repeat"
	borderRepeatSpace          = "space"

	borderImageFullCount   = 4
	borderImagePairCount   = 2
	borderImageTripleCount = 3

	borderImageSliceSection  = 0
	borderImageWidthSection  = 1
	borderImageOutsetSection = 2

	borderImageTopEdge    = 0
	borderImageBottomEdge = 2

	borderImagePercentDivisor      = 100
	fallbackBorderImageThicknessPx = 6

	// minBorderImageTile is the smallest repeat step that still advances the
	// float cursor. A smaller tile is painted as one stretched slice.
	minBorderImageTile  = 0.5
	maxBorderImageTiles = 1024
)

func parseBorderImageShorthand(style *ResolvedStyle, value string) {
	trimmed := strings.TrimSpace(value)
	style.BorderImageSource = ""
	style.BorderImageSlice = ""
	style.BorderImageWidth = ""
	style.BorderImageOutset = ""
	style.BorderImageRepeat = ""

	if trimmed == "" || strings.EqualFold(trimmed, "none") {
		return
	}

	source, nonURL := borderImageSourceAndRemainder(trimmed)
	style.BorderImageSource = source

	normalized := strings.ReplaceAll(nonURL, "/", " / ")
	cleanedSections, repeatTokens := splitBorderImageSections(normalized)

	if len(cleanedSections) > borderImageSliceSection {
		style.BorderImageSlice = strings.TrimSpace(cleanedSections[borderImageSliceSection])
	}

	if len(cleanedSections) > borderImageWidthSection {
		style.BorderImageWidth = strings.TrimSpace(cleanedSections[borderImageWidthSection])
	}

	if len(cleanedSections) > borderImageOutsetSection {
		style.BorderImageOutset = strings.TrimSpace(cleanedSections[borderImageOutsetSection])
	}

	if len(repeatTokens) > 0 {
		style.BorderImageRepeat = strings.Join(repeatTokens, " ")
	}
}

// borderImageSourceAndRemainder extracts the border-image-source URL or CSS
// gradient function and the remaining shorthand text without that token.
func borderImageSourceAndRemainder(trimmed string) (string, string) {
	source := ""

	if url, ok := firstCSSUrl(trimmed); ok {
		source = url
	} else if strings.HasPrefix(trimmed, "url(") {
		source = urlFunctionTarget(trimmed)
	}

	nonURL := trimmed
	lower := strings.ToLower(trimmed)

	if start := strings.Index(lower, "url("); start >= 0 {
		end := strings.Index(trimmed[start:], ")")

		if end >= 0 {
			nonURL = trimmed[:start] + " " + trimmed[start+end+1:]
		}

		return source, nonURL
	}

	if grad, rest, ok := extractBorderImageGradient(trimmed, lower); ok {
		return grad, rest
	}

	return source, nonURL
}

// findParenFunctionStart returns the earliest index where lower
// contains any of prefixes, or -1 when none match.
func findParenFunctionStart(lower string, prefixes []string) int {
	start := -1

	for _, prefix := range prefixes {
		if idx := strings.Index(lower, prefix); idx >= 0 && (start < 0 || idx < start) {
			start = idx
		}
	}

	return start
}

// scanBalancedParenEnd returns the index where the parenthesis opened
// at start closes, or -1 when it never closes.
func scanBalancedParenEnd(text string, start int) int {
	depth := 0
	end := -1

	for idx := start; idx < len(text); idx++ {
		switch text[idx] {
		case '(':
			depth++
		case ')':
			depth--

			if depth == 0 {
				end = idx
			}
		}

		if end >= 0 {
			break
		}
	}

	return end
}

func extractBorderImageGradient(trimmed, lower string) (string, string, bool) {
	prefixes := []string{
		"repeating-linear-gradient(",
		"linear-gradient(",
		"repeating-radial-gradient(",
		"radial-gradient(",
		"repeating-conic-gradient(",
		"conic-gradient(",
	}

	start := findParenFunctionStart(lower, prefixes)
	if start < 0 {
		return "", trimmed, false
	}

	end := scanBalancedParenEnd(trimmed, start)
	if end < 0 {
		return "", trimmed, false
	}

	grad := strings.TrimSpace(trimmed[start : end+1])
	rest := trimmed[:start] + " " + trimmed[end+1:]

	return grad, rest, true
}

// splitBorderImageSections splits slash-separated slice/width/outset sections
// and pulls repeat keywords into repeatTokens.
func splitBorderImageSections(normalized string) ([]string, []string) {
	sections := strings.Split(normalized, "/")
	cleanedSections := make([]string, 0, len(sections))
	repeatTokens := make([]string, 0, maxBorderImageRepeatTokens)

	for _, section := range sections {
		cleaned, updated := extractBorderImageRepeats(section, repeatTokens)
		repeatTokens = updated

		cleanedSections = append(cleanedSections, cleaned)
	}

	return cleanedSections, repeatTokens
}

// extractBorderImageRepeats separates one section into its kept content and
// the repeat keywords it contains.
func extractBorderImageRepeats(section string, repeatTokens []string) (string, []string) {
	fields := strings.Fields(section)
	kept := make([]string, 0, len(fields))

	for _, tok := range fields {
		cleaned := strings.Trim(tok, ",")
		lowered := strings.ToLower(cleaned)

		if isBorderImageRepeatToken(lowered) {
			repeatTokens = appendBorderImageRepeat(repeatTokens, lowered)

			continue
		}

		kept = append(kept, cleaned)
	}

	return strings.Join(kept, " "), repeatTokens
}

// appendBorderImageRepeat records one repeat keyword up to the two-token cap.
func appendBorderImageRepeat(repeatTokens []string, token string) []string {
	if len(repeatTokens) >= maxBorderImageRepeatTokens {
		return repeatTokens
	}

	return append(repeatTokens, token)
}

// isBorderImageRepeatToken reports whether a lowercased token is a
// border-image repeat keyword rather than slice/width/outset content.
func isBorderImageRepeatToken(token string) bool {
	switch token {
	case fxStretch, borderRepeatRepeat, borderRepeatRound, borderRepeatSpace:
		return true
	default:
		return false
	}
}

type borderImageDimension struct {
	value      float64
	set        bool
	multiplier bool
	auto       bool
	// percent marks a percentage token: value is the number before "%"
	// and resolution happens at paint time against the corresponding
	// border width (see borderImageThickness and borderImageOutset).
	percent bool
}

// appendBorderImage renders border-image when BorderImageSource is set and resolvable.
// Implements basic 9-slice: outset expands bounds, slice determines corner/edge
// geometry, width determines border thickness, repeat controls stretch vs tiled edges.
func (e *engine) appendBorderImage(
	dst []Op, sty ResolvedStyle, posX, posY, width, height float64,
) []Op {
	return e.appendBorderImageWithRef(dst, sty, posX, posY, width, height, nil)
}

// borderImageRef resolves the source image for one border image: a
// caller override wins, then a rendered gradient, then image lookup.
func (e *engine) borderImageRef(
	src string, ow, oh float64, sty ResolvedStyle, refOverride *imageRef,
) *imageRef {
	switch {
	case refOverride != nil:
		return refOverride
	default:
		if data, gw, gh, ok := renderGradientPNG(src, ow, oh, sty.Color); ok && len(data) > 0 {
			return &imageRef{data: data, w: gw, h: gh} //nolint:exhaustruct // paint-only gradient ref
		}

		return e.resolveImage(src)
	}
}

// appendBorderImageWithRef is appendBorderImage with a caller-supplied
// source image. A non-nil override replaces the gradient/url resolution:
// the mask-border luminance path passes a ref whose alpha already carries
// the baked luminance, so every slice crop encodes from those pixels.
func (e *engine) appendBorderImageWithRef(
	dst []Op, sty ResolvedStyle, posX, posY, width, height float64, refOverride *imageRef,
) []Op {
	if sty.BorderImageSource == "" || width <= 0 || height <= 0 {
		return dst
	}

	src := backgroundImageSrc(sty.BorderImageSource)

	if src == "" {
		src = sty.BorderImageSource
	}

	outsetSpec := parseBorderImageDimensionFour(sty.BorderImageOutset, sty.FontSize)
	widthSpec := parseBorderImageDimensionFour(sty.BorderImageWidth, sty.FontSize)
	repeat := strings.ToLower(strings.TrimSpace(sty.BorderImageRepeat))

	borderWidths := borderWidthsOf(sty)
	thick := borderImageThickness(widthSpec, borderWidths)
	outset := borderImageOutset(outsetSpec, thick, borderWidths)
	ox, oy, ow, oh := borderImageOuterBounds(e, posX, posY, width, height, outset)

	if ow <= 0 || oh <= 0 {
		return dst
	}

	ref := e.borderImageRef(src, ow, oh, sty, refOverride)

	if ref == nil || ref.data == nil {
		return dst
	}

	sliceFracs, hasSlice, hasFill := parseBorderImageSliceFracs(sty.BorderImageSlice, ref.w, ref.h)
	scaled := scaleBorderImageThickness(e, thick, ow, oh)

	if !hasSlice {
		return append(dst, newBorderImageOp(ox, oy, ow, oh, ref.data, ref.w, ref.h, ref.isJPEG))
	}

	return appendBorderImageByRepeat(dst, ref, ox, oy, ow, oh, scaled, sliceFracs, repeat, hasFill)
}

// borderWidthsOf reads the painted widths of the four borders in top, right,
// bottom, left order.
func borderWidthsOf(sty ResolvedStyle) [4]float64 {
	return [4]float64{
		borderPaint(sty.BorderTop), borderPaint(sty.BorderRight),
		borderPaint(sty.BorderBottom), borderPaint(sty.BorderLeft),
	}
}

// borderImageThickness resolves the border-image-width spec against the painted
// border widths, keeping the historical 6px fallback when all are unusable.
// A percentage resolves against the corresponding border width at paint
// time (task directive for row 100.2.6; plainLength with a zero container
// used to resolve every percentage to 0). Note the spec text differs:
// CSS Backgrounds/Borders resolves border-image-width percentages against
// the border-image area, so the integrator should confirm this base.
// borderImageSpecThickness resolves one width spec against its
// painted border width.
func borderImageSpecThickness(spec borderImageDimension, borderWidth float64) float64 {
	switch {
	case !spec.set || spec.auto:
		return borderWidth
	case spec.percent:
		return borderWidth * spec.value / borderImagePercentDivisor
	case spec.multiplier:
		return borderWidth * spec.value
	default:
		return spec.value
	}
}

func borderImageThickness(widthSpec [4]borderImageDimension, borderWidths [4]float64) [4]float64 {
	var thick [4]float64

	for idx, spec := range widthSpec {
		thick[idx] = borderImageSpecThickness(spec, borderWidths[idx])
	}

	if thick[0] <= 0 && thick[1] <= 0 && thick[2] <= 0 && thick[3] <= 0 {
		def := pxToPt(fallbackBorderImageThicknessPx)
		thick = [4]float64{def, def, def, def}
	}

	return thick
}

// borderImageOutset resolves the border-image-outset spec: numbers are
// multipliers of the used border-image thickness, percentages resolve
// against the corresponding border width at paint time (task directive
// for row 100.2.2; formerly every percentage resolved to 0). Borders 4
// gives outset no percentage form, so the integrator should confirm the
// percentage base before closing the row.
func borderImageOutset(
	outsetSpec [4]borderImageDimension, thick, borderWidths [4]float64,
) [4]float64 {
	var outset [4]float64

	for idx, spec := range outsetSpec {
		if !spec.set {
			continue
		}

		switch {
		case spec.percent:
			outset[idx] = borderWidths[idx] * spec.value / borderImagePercentDivisor
		case spec.multiplier:
			outset[idx] = spec.value * thick[idx]
		default:
			outset[idx] = spec.value
		}
	}

	return outset
}

// borderImageOuterBounds expands the border box by the outset on each side.
func borderImageOuterBounds(
	e *engine, posX, posY, width, height float64, outset [4]float64,
) (float64, float64, float64, float64) {
	ox := posX - e.scalePt(outset[3])
	oy := posY - e.scalePt(outset[0])
	ow := width + e.scalePt(outset[1]+outset[3])
	oh := height + e.scalePt(outset[0]+outset[2])

	return ox, oy, ow, oh
}

// scaleBorderImageThickness converts thickness to device units and clamps it
// to non-negative values within half the outer box to avoid overlap.
func scaleBorderImageThickness(e *engine, thick [4]float64, ow, oh float64) [4]float64 {
	scaled := [4]float64{
		e.scalePt(thick[0]), e.scalePt(thick[1]),
		e.scalePt(thick[2]), e.scalePt(thick[3]),
	}

	for idx := range scaled {
		if scaled[idx] < 0 {
			scaled[idx] = 0
		}
	}

	if scaled[3]+scaled[1] > ow && ow > 0 {
		scale := ow / (scaled[3] + scaled[1])
		scaled[3] *= scale
		scaled[1] *= scale
	}

	if scaled[0]+scaled[2] > oh && oh > 0 {
		scale := oh / (scaled[0] + scaled[2])
		scaled[0] *= scale
		scaled[2] *= scale
	}

	return scaled
}

// appendBorderImageByRepeat dispatches tiled repeat modes to the repeated
// painter and everything else to the stretched painter. The repeat value
// carries one mode for both axes or two (horizontal, then vertical); an
// axis set to stretch keeps its stretched edges under the repeated painter.
func appendBorderImageByRepeat(
	dst []Op,
	ref *imageRef,
	ox, oy, ow, oh float64,
	thick [4]float64,
	sliceFracs [4]float64,
	repeat string,
	hasFill bool,
) []Op {
	hMode, vMode := borderImageRepeatModes(repeat)

	if hMode != fxStretch || vMode != fxStretch {
		return appendBorderImageRepeated(dst, ref, ox, oy, ow, oh, thick, sliceFracs, hMode, vMode, hasFill)
	}

	return appendBorderImageStretched(dst, ref, ox, oy, ow, oh, thick, sliceFracs, hasFill)
}

// borderImageRepeatModes splits the repeat value into its horizontal
// (top/bottom edges) and vertical (left/right edges) modes. One token
// applies to both axes; a missing or unrecognized value is stretch.
func borderImageRepeatModes(repeat string) (string, string) {
	var modes []string

	for _, tok := range strings.Fields(strings.ToLower(strings.TrimSpace(repeat))) {
		if isBorderImageRepeatToken(tok) {
			modes = append(modes, tok)
		}

		if len(modes) == maxBorderImageRepeatTokens {
			break
		}
	}

	switch len(modes) {
	case 0:
		return fxStretch, fxStretch
	case 1:
		return modes[0], modes[0]
	default:
		return modes[0], modes[1]
	}
}

func newBorderImageOp(x, y, w, h float64, data []byte, imgW, imgH int, isJPEG bool) Op {
	return (Op{ //nolint:exhaustruct // intentional zero fields
		Kind:         OpImage,
		X:            x,
		Y:            y,
		W:            w,
		H:            h,
		IsJPEG:       isJPEG,
		IsBackground: true,
	}).withImage(data, imgW, imgH, "")
}

// appendBorderImageStretched paints the 3x3 slice grid with each source slice
// mapped to one destination corner or edge, leaving the center transparent
// unless fill was requested. This is the supported mode used by fixture 60.
func appendBorderImageStretched(
	dst []Op,
	ref *imageRef,
	ox, oy, ow, oh float64,
	thick [4]float64,
	sliceFracs [4]float64,
	hasFill bool,
) []Op {
	slice := borderImageSlicePixels(sliceFracs, ref.w, ref.h)
	innerW, innerH := clampBorderImageInner(ow, oh, thick)
	srcX, srcY, srcW, srcH := borderImageSourceGrid(ref, slice)
	dstX, dstY, dstW, dstH := borderImageDestGrid(ox, oy, ow, oh, thick, innerW, innerH)

	for row := range 3 {
		for col := range 3 {
			dst = appendBorderImageCell(
				dst, ref, srcX, srcY, srcW, srcH, dstX, dstY, dstW, dstH, row, col, hasFill,
			)
		}
	}

	return dst
}

// clampBorderImageInner derives the center-cell size, floored at zero.
func clampBorderImageInner(ow, oh float64, thick [4]float64) (float64, float64) {
	innerW := ow - thick[3] - thick[1]
	innerH := oh - thick[0] - thick[2]

	if innerW < 0 {
		innerW = 0
	}

	if innerH < 0 {
		innerH = 0
	}

	return innerW, innerH
}

// borderImageSourceGrid maps slice pixels to source column/row origins and sizes.
func borderImageSourceGrid(ref *imageRef, slice [4]int) ([3]int, [3]int, [3]int, [3]int) {
	srcTop, srcRight, srcBottom, srcLeft := slice[0], slice[1], slice[2], slice[3]

	srcX := [3]int{0, srcLeft, ref.w - srcRight}
	srcY := [3]int{0, srcTop, ref.h - srcBottom}
	srcW := [3]int{srcLeft, ref.w - srcLeft - srcRight, srcRight}
	srcH := [3]int{srcTop, ref.h - srcTop - srcBottom, srcBottom}

	return srcX, srcY, srcW, srcH
}

// borderImageDestGrid maps thickness and inner size to destination origins and sizes.
func borderImageDestGrid(
	ox, oy, ow, oh float64, thick [4]float64, innerW, innerH float64,
) ([3]float64, [3]float64, [3]float64, [3]float64) {
	dstX := [3]float64{ox, ox + thick[3], ox + ow - thick[1]}
	dstY := [3]float64{oy, oy + thick[0], oy + oh - thick[2]}
	dstW := [3]float64{thick[3], innerW, thick[1]}
	dstH := [3]float64{thick[0], innerH, thick[2]}

	return dstX, dstY, dstW, dstH
}

// appendBorderImageCell paints one of the nine stretched grid cells, skipping
// the transparent center unless fill was requested and any empty slice.
func appendBorderImageCell(
	dst []Op,
	ref *imageRef,
	srcX, srcY, srcW, srcH [3]int,
	dstX, dstY, dstW, dstH [3]float64,
	row, col int,
	hasFill bool,
) []Op {
	if row == 1 && col == 1 && !hasFill {
		return dst
	}

	if srcW[col] <= 0 || srcH[row] <= 0 || dstW[col] <= 0 || dstH[row] <= 0 {
		return dst
	}

	srcRect := image.Rect(srcX[col], srcY[row], srcX[col]+srcW[col], srcY[row]+srcH[row])

	return appendBorderImagePart(dst, ref, srcRect, dstX[col], dstY[row], dstW[col], dstH[row])
}

func appendBorderImageRepeated(
	dst []Op,
	ref *imageRef,
	ox, oy, ow, oh float64,
	thick [4]float64,
	sliceFracs [4]float64,
	hMode, vMode string,
	hasFill bool,
) []Op {
	// Repeat-like values tile the middle slice of each edge instead of
	// stretching one slice across the whole edge. Corners and the optional
	// fill center keep the stretched single-cell geometry, so they stay
	// identical to the stretch frame. Traversal stays row-major like the
	// stretched painter.
	slice := borderImageSlicePixels(sliceFracs, ref.w, ref.h)
	innerW, innerH := clampBorderImageInner(ow, oh, thick)
	srcX, srcY, srcW, srcH := borderImageSourceGrid(ref, slice)
	dstX, dstY, dstW, dstH := borderImageDestGrid(ox, oy, ow, oh, thick, innerW, innerH)

	for row := range 3 {
		for col := range 3 {
			switch {
			case row == 1 && col == 1:
				dst = appendBorderImageCell(
					dst, ref, srcX, srcY, srcW, srcH, dstX, dstY, dstW, dstH, row, col, hasFill,
				)
			case row == 1 || col == 1:
				mode := hMode
				if row == 1 {
					mode = vMode
				}

				if mode == fxStretch {
					dst = appendBorderImageCell(
						dst, ref, srcX, srcY, srcW, srcH, dstX, dstY, dstW, dstH, row, col, hasFill,
					)
				} else {
					dst = appendBorderImageTiledEdge(
						dst, ref, borderImageEdgeSource(srcX, srcY, srcW, srcH, row, col),
						dstX[col], dstY[row], dstW[col], dstH[row], row != 1, mode,
					)
				}
			default:
				dst = appendBorderImageCell(
					dst, ref, srcX, srcY, srcW, srcH, dstX, dstY, dstW, dstH, row, col, hasFill,
				)
			}
		}
	}

	return dst
}

// borderImageEdgeSource returns the middle source slice for one edge cell of
// the 3x3 grid: the middle column slice for top/bottom rows, the middle row
// slice for left/right columns.
func borderImageEdgeSource(
	srcX, srcY, srcW, srcH [3]int, row, col int,
) image.Rectangle {
	if row != 1 {
		return image.Rect(srcX[1], srcY[row], srcX[1]+srcW[1], srcY[row]+srcH[row])
	}

	return image.Rect(srcX[col], srcY[1], srcX[col]+srcW[col], srcY[1]+srcH[1])
}

// appendBorderImageTiledEdge paints one edge region along the edge in the
// requested mode. horizontal selects top/bottom edges (tiles run along x)
// versus left/right edges (tiles run along y). Every tile spans the border
// thickness across the edge; the natural tile length along the edge keeps
// the slice aspect ratio. repeat clips a trailing partial tile (the Chrome
// 143.0.7499.40 shape the existing tests pin). round rescales the tile so
// an integer count fills the span exactly, with no partial tile. space
// keeps the natural tile size, fits as many whole tiles as the span
// allows, and distributes the leftover as even gaps between them, first
// and last tiles flush with the edge ends; a span holding less than one
// tile paints one clipped tile. All modes reuse the crop cache in
// borderImageSliceBytes, so each distinct source rect encodes once.
// borderImageTileGeometry returns the source dimensions along and
// across the edge, the destination thickness across it, and the
// span along it, swapped for vertical edges.
func borderImageTileGeometry(
	src image.Rectangle, w, h float64, horizontal bool,
) (int, int, float64, float64) {
	along, across, cross := src.Dx(), src.Dy(), h
	span := w

	if !horizontal {
		along, across, cross = src.Dy(), src.Dx(), w
		span = h
	}

	return along, across, cross, span
}

func appendBorderImageTiledEdge(
	dst []Op,
	ref *imageRef,
	src image.Rectangle,
	x, y, w, h float64,
	horizontal bool,
	mode string,
) []Op {
	if w <= 0 || h <= 0 || src.Dx() <= 0 || src.Dy() <= 0 {
		return dst
	}

	along, across, cross, span := borderImageTileGeometry(src, w, h, horizontal)

	tile := cross * float64(along) / float64(across)

	// A tiny tile stops the cursor (pos += tile stays put) and would spin.
	// One stretched slice covers the edge. A legal tile is still capped.
	if !(tile >= minBorderImageTile) {
		return appendBorderImagePart(dst, ref, src, x, y, w, h)
	}

	paintTile := func(pos, used float64) {
		if horizontal {
			dst = appendBorderImageTile(dst, ref, src, x+pos, y, used, h, used/tile, true)
		} else {
			dst = appendBorderImageTile(dst, ref, src, x, y+pos, w, used, used/tile, false)
		}
	}

	switch mode {
	case borderRepeatRound:
		appendBorderImageRoundTiles(span, tile, paintTile)
	case borderRepeatSpace:
		appendBorderImageSpaceTiles(span, tile, paintTile)
	default: // repeat
		appendBorderImageRepeatTiles(span, tile, paintTile)
	}

	return dst
}

// appendBorderImageRoundTiles paints an integer count of tiles at a
// rescaled size so they fill the span exactly.
func appendBorderImageRoundTiles(span, tile float64, paintTile func(pos, used float64)) {
	count := int(math.Round(span / tile))
	if count < 1 {
		count = 1
	}

	if count > maxBorderImageTiles {
		count = maxBorderImageTiles
	}

	step := span / float64(count)

	for i := range count {
		paintTile(float64(i)*step, step)
	}
}

// appendBorderImageSpaceTiles paints whole natural-size tiles with
// the leftover distributed as even gaps between them.
func appendBorderImageSpaceTiles(span, tile float64, paintTile func(pos, used float64)) {
	count := int(math.Floor(span / tile))
	if count < 1 {
		paintTile(0, min(tile, span))

		return
	}

	if count > maxBorderImageTiles {
		count = maxBorderImageTiles
	}

	gap := 0.0
	if count > 1 {
		gap = (span - float64(count)*tile) / float64(count-1)
	}

	for i := range count {
		paintTile(float64(i)*(tile+gap), tile)
	}
}

// appendBorderImageRepeatTiles paints natural-size tiles along the
// span, clipping a trailing partial tile.
func appendBorderImageRepeatTiles(span, tile float64, paintTile func(pos, used float64)) {
	for pos, n := 0.0, 0; pos < span && n < maxBorderImageTiles; n++ {
		used := min(tile, span-pos)

		if !(used > 0) {
			break
		}

		paintTile(pos, used)

		next := pos + used

		if !(next > pos) {
			break
		}

		pos = next
	}
}

// appendBorderImageTile paints one repeat tile of an edge, clipping the
// source slice in proportion to a partial tile so the cut edge shows the
// leading slice pixels rather than a squeezed full slice.
func appendBorderImageTile(
	dst []Op,
	ref *imageRef,
	src image.Rectangle,
	x, y, w, h, frac float64,
	horizontal bool,
) []Op {
	part := src

	if horizontal {
		width := int(math.Round(float64(src.Dx()) * frac))
		part.Max.X = part.Min.X + clampBorderImagePixel(max(width, 1), src.Dx())
	} else {
		height := int(math.Round(float64(src.Dy()) * frac))
		part.Max.Y = part.Min.Y + clampBorderImagePixel(max(height, 1), src.Dy())
	}

	if part.Empty() {
		return dst
	}

	return appendBorderImagePart(dst, ref, part, x, y, w, h)
}

func appendBorderImagePart(
	dst []Op,
	ref *imageRef,
	src image.Rectangle,
	x, y, w, h float64,
) []Op {
	data, err := borderImageSliceBytes(ref, src)
	if err != nil {
		return dst
	}

	return append(dst, newBorderImageOp(x, y, w, h, data, src.Dx(), src.Dy(), false))
}

// borderImageSliceBytes returns the encoded PNG for one source slice of ref,
// encoding each distinct source rect once per ref. Bytes are reused as-is.
func borderImageSliceBytes(ref *imageRef, src image.Rectangle) ([]byte, error) {
	if data, ok := ref.crops[src]; ok {
		return data, nil
	}

	data, err := cropBorderImage(ref.data, src)
	if err != nil {
		return nil, err
	}

	if ref.crops == nil {
		ref.crops = map[image.Rectangle][]byte{}
	}

	ref.crops[src] = data

	return data, nil
}

func cropBorderImage(data []byte, src image.Rectangle) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode border image: %w", err)
	}

	src = src.Intersect(img.Bounds())

	if src.Empty() {
		return nil, image.ErrFormat
	}

	cropped := image.NewRGBA(image.Rect(0, 0, src.Dx(), src.Dy()))
	draw.Draw(cropped, cropped.Bounds(), img, src.Min, draw.Src)

	var out bytes.Buffer
	if err := png.Encode(&out, cropped); err != nil {
		return nil, fmt.Errorf("encode border image slice: %w", err)
	}

	return out.Bytes(), nil
}

func borderImageSlicePixels(fracs [4]float64, imgW, imgH int) [4]int {
	var pixels [4]int
	pixels[0] = clampBorderImagePixel(int(math.Round(fracs[0]*float64(imgH))), imgH)
	pixels[1] = clampBorderImagePixel(int(math.Round(fracs[1]*float64(imgW))), imgW)
	pixels[2] = clampBorderImagePixel(int(math.Round(fracs[2]*float64(imgH))), imgH)
	pixels[3] = clampBorderImagePixel(int(math.Round(fracs[3]*float64(imgW))), imgW)

	if pixels[0]+pixels[2] > imgH {
		scale := float64(imgH) / float64(pixels[0]+pixels[2])
		pixels[0] = int(math.Round(float64(pixels[0]) * scale))
		pixels[2] = imgH - pixels[0]
	}

	if pixels[1]+pixels[3] > imgW {
		scale := float64(imgW) / float64(pixels[1]+pixels[3])
		pixels[1] = int(math.Round(float64(pixels[1]) * scale))
		pixels[3] = imgW - pixels[1]
	}

	return pixels
}

func clampBorderImagePixel(value, limit int) int {
	if value < 0 {
		return 0
	}

	if value > limit {
		return limit
	}

	return value
}

func parseBorderImageSliceFracs(s string, imgW, imgH int) ([4]float64, bool, bool) {
	trimmed := strings.TrimSpace(s)

	if trimmed == "" {
		return [4]float64{}, false, false
	}

	withoutFill, hasFill := stripBorderImageFill(trimmed)
	toks := strings.Fields(withoutFill)

	if len(toks) == 0 {
		return [4]float64{}, false, hasFill
	}

	vals, isPct := parseBorderImageSliceValues(toks)

	if len(vals) == 0 {
		return [4]float64{}, false, hasFill
	}

	exp, expPct := expandBorderImageSliceValues(vals, isPct)

	return sliceFracsFromExpanded(exp, expPct, imgW, imgH), true, hasFill
}

// stripBorderImageFill removes fill keywords and slash separators, reporting
// whether the fill keyword was present.
func stripBorderImageFill(trimmed string) (string, bool) {
	hasFill := strings.Contains(strings.ToLower(trimmed), "fill")
	withoutFill := strings.ReplaceAll(trimmed, "fill", " ")
	withoutFill = strings.ReplaceAll(withoutFill, "Fill", " ")
	withoutFill = strings.ReplaceAll(withoutFill, "FILL", " ")
	// Remove slash separators.
	withoutFill = strings.ReplaceAll(withoutFill, "/", " ")

	return withoutFill, hasFill
}

// parseBorderImageSliceValues reads up to four numeric slice tokens,
// tracking which were percentages.
func parseBorderImageSliceValues(toks []string) ([]float64, []bool) {
	vals := make([]float64, 0, borderImageFullCount)
	isPct := make([]bool, 0, borderImageFullCount)

	for _, tok := range toks {
		if tok == "" {
			continue
		}

		vals, isPct = appendBorderImageSliceValue(vals, isPct, tok)

		if len(vals) >= borderImageFullCount {
			break
		}
	}

	return vals, isPct
}

// appendBorderImageSliceValue parses one slice token as a percent or a bare
// number, appending it to vals when valid.
func appendBorderImageSliceValue(
	vals []float64, isPct []bool, tok string,
) ([]float64, []bool) {
	if strings.HasSuffix(tok, "%") {
		numStr := strings.TrimSuffix(tok, "%")
		value, err := strconv.ParseFloat(numStr, 64)

		if err == nil {
			vals = append(vals, value)
			isPct = append(isPct, true)
		}

		return vals, isPct
	}

	value, err := strconv.ParseFloat(tok, 64)

	if err == nil {
		vals = append(vals, value)
		isPct = append(isPct, false)
	}

	return vals, isPct
}

// expandBorderImageSliceValues expands one to four values to clockwise order.
func expandBorderImageSliceValues(vals []float64, isPct []bool) ([4]float64, [4]bool) {
	var (
		exp    [4]float64
		expPct [4]bool
	)

	switch len(vals) {
	case 1:
		exp = [4]float64{vals[0], vals[0], vals[0], vals[0]}
		expPct = [4]bool{isPct[0], isPct[0], isPct[0], isPct[0]}
	case borderImagePairCount:
		exp = [4]float64{vals[0], vals[1], vals[0], vals[1]}
		expPct = [4]bool{isPct[0], isPct[1], isPct[0], isPct[1]}
	case borderImageTripleCount:
		exp = [4]float64{vals[0], vals[1], vals[2], vals[1]}
		expPct = [4]bool{isPct[0], isPct[1], isPct[2], isPct[1]}
	default:
		exp = [4]float64{vals[0], vals[1], vals[2], vals[3]}
		expPct = [4]bool{isPct[0], isPct[1], isPct[2], isPct[3]}
	}

	return exp, expPct
}

// sliceFracsFromExpanded converts expanded slice values to fractions,
// resolving bare numbers against the image dimensions.
func sliceFracsFromExpanded(
	exp [4]float64, expPct [4]bool, imgW, imgH int,
) [4]float64 {
	var frac [4]float64

	for idx := range borderImageFullCount {
		if expPct[idx] {
			frac[idx] = exp[idx] / borderImagePercentDivisor
		} else {
			frac[idx] = numericBorderImageFrac(exp[idx], idx, imgW, imgH)
		}

		if frac[idx] < 0 {
			frac[idx] = 0
		}

		if frac[idx] > 1 {
			frac[idx] = 1
		}
	}

	return frac
}

// numericBorderImageFrac resolves a bare slice number against the relevant
// image dimension, falling back to percent semantics when unknown.
func numericBorderImageFrac(value float64, idx, imgW, imgH int) float64 {
	dim := imgW

	if idx == borderImageTopEdge || idx == borderImageBottomEdge {
		dim = imgH
	}

	if dim > 0 {
		return value / float64(dim)
	}

	return value / borderImagePercentDivisor
}

func parseBorderImageDimensionFour(s string, fsize float64) [4]borderImageDimension {
	toks := strings.Fields(strings.ReplaceAll(s, "/", " "))

	if len(toks) == 0 {
		return [4]borderImageDimension{}
	}

	values := make([]borderImageDimension, 0, borderImageFullCount)

	for _, tok := range toks {
		if value, ok := parseBorderImageDimension(tok, fsize); ok {
			values = append(values, value)
		}

		if len(values) >= borderImageFullCount {
			break
		}
	}

	return expandBorderImageDimensions(values)
}

func parseBorderImageDimension(tok string, fsize float64) (borderImageDimension, bool) {
	tok = strings.TrimSpace(tok)

	if tok == "" {
		return borderImageDimension{value: 0, set: false, multiplier: false, auto: false, percent: false}, false
	}

	if strings.EqualFold(tok, "auto") {
		return borderImageDimension{value: 0, set: true, multiplier: false, auto: true, percent: false}, true
	}

	if value, err := strconv.ParseFloat(tok, 64); err == nil {
		return borderImageDimension{value: value, set: true, multiplier: true, auto: false, percent: false}, true
	}

	if pct, ok := strings.CutSuffix(tok, "%"); ok {
		value, err := strconv.ParseFloat(pct, 64)
		if err != nil || value < 0 {
			return borderImageDimension{value: 0, set: false, multiplier: false, auto: false, percent: false}, false
		}

		return borderImageDimension{value: value, set: true, multiplier: false, auto: false, percent: true}, true
	}

	if v, ok := plainLength(tok, fsize, 0); ok {
		return borderImageDimension{value: v, set: true, multiplier: false, auto: false, percent: false}, true
	}

	return borderImageDimension{value: 0, set: false, multiplier: false, auto: false, percent: false}, false
}

func expandBorderImageDimensions(values []borderImageDimension) [4]borderImageDimension {
	if len(values) == 0 {
		return [4]borderImageDimension{}
	}

	if len(values) == 1 {
		return [4]borderImageDimension{values[0], values[0], values[0], values[0]}
	}

	if len(values) == borderImagePairCount {
		return [4]borderImageDimension{values[0], values[1], values[0], values[1]}
	}

	if len(values) == borderImageTripleCount {
		return [4]borderImageDimension{values[0], values[1], values[2], values[1]}
	}

	return [4]borderImageDimension{values[0], values[1], values[2], values[3]}
}

// Mask-border family (phase 101.6, rows 101.6.1-101.6.13).
//
// The validators and the shorthand parser below mirror the upstream
// Blinkless mask-border handlers (internal/layout/mask_border.go in the
// pinned module): the -webkit-mask-box-image* aliases normalize onto the
// mask-border longhands, width and outset reject percentages, a gradient
// source is rejected until the mask-source ledger accepts it, and the
// shorthand resets omitted pieces to the longhand initials. Unlike
// border-image, malformed values must preserve the earlier valid winner,
// so every entry point here gates on the validators first.
//
// ResolvedStyle gains no MaskBorder* fields in this change (style.go is
// owned by the integrator): the proposed fields are the six strings
// MaskBorderSource, MaskBorderSlice, MaskBorderWidth, MaskBorderOutset,
// MaskBorderRepeat and MaskBorderMode, stored by an applyMaskBorderProps
// beside applyBorderImageProps once the fields land. Until the cascade
// registration and the layout_chrome.go paint hook are wired, nothing in
// this section reaches a PDF page; appendMaskBorderFrame is the paint
// helper the hook calls, taking the longhand strings explicitly so it
// compiles and runs before the fields exist.

const (
	maskBorderShorthandProperty = "mask-border"
	maskBorderSourceProperty    = "mask-border-source"
	maskBorderSliceProperty     = "mask-border-slice"
	maskBorderWidthProperty     = "mask-border-width"
	maskBorderOutsetProperty    = "mask-border-outset"
	maskBorderRepeatProperty    = "mask-border-repeat"
	maskBorderModeProperty      = "mask-border-mode"

	maskBorderModeAlpha     = "alpha"
	maskBorderModeLuminance = "luminance"

	maskBorderInitialSlice  = "0"
	maskBorderInitialOutset = "0"
)

// maskBorderCanonicalProperty maps a mask-border property, or one of its
// -webkit-mask-box-image* aliases, onto the canonical longhand name. The
// shorthand maps to itself. The second result is false for names outside
// the family.
func maskBorderCanonicalProperty(prop string) (string, bool) {
	switch prop {
	case maskBorderShorthandProperty, maskBorderSourceProperty, maskBorderSliceProperty,
		maskBorderWidthProperty, maskBorderOutsetProperty, maskBorderRepeatProperty,
		maskBorderModeProperty:
		return prop, true
	case "-webkit-mask-box-image":
		return maskBorderShorthandProperty, true
	case "-webkit-mask-box-image-outset":
		return maskBorderOutsetProperty, true
	case "-webkit-mask-box-image-repeat":
		return maskBorderRepeatProperty, true
	case "-webkit-mask-box-image-slice":
		return maskBorderSliceProperty, true
	case "-webkit-mask-box-image-source":
		return maskBorderSourceProperty, true
	case "-webkit-mask-box-image-width":
		return maskBorderWidthProperty, true
	default:
		return prop, false
	}
}

// validMaskBorderCascadeValue is the acceptance rule for the mask-border
// family. It mirrors the longhand readers so an invalid declaration
// neither wins the cascade nor overwrites an earlier valid value. Wire
// it into validCascadeValue (style_cascade.go) for the seven canonical
// names and the six -webkit-mask-box-image* aliases; unknown properties
// pass, beside the border-image gate.
func validMaskBorderCascadeValue(prop, value string) bool {
	canonical, known := maskBorderCanonicalProperty(prop)
	if !known {
		return true
	}

	text := strings.ToLower(strings.TrimSpace(value))

	if containsVarFunc(value) || tableWideKeyword(text) {
		return true
	}

	if handled, valid := validMaskBorderDelegatedValue(canonical, value); handled {
		return valid
	}

	switch canonical {
	case maskBorderShorthandProperty:
		return validMaskBorderShorthandValue(value)
	case maskBorderSourceProperty:
		return validMaskBorderSourceValue(value)
	case maskBorderModeProperty:
		return validMaskBorderModeValue(value)
	default:
		return true
	}
}

// validMaskBorderDelegatedValue validates the longhands this family
// shares with border-image or with its own dimension rule.
func validMaskBorderDelegatedValue(canonical, value string) (bool, bool) {
	switch canonical {
	case maskBorderSliceProperty:
		return true, validBorderImageSliceValue(value)
	case maskBorderWidthProperty:
		return true, validMaskBorderDimensionValue(value, true)
	case maskBorderOutsetProperty:
		return true, validMaskBorderDimensionValue(value, false)
	case maskBorderRepeatProperty:
		return true, validBorderImageRepeatValue(value)
	default:
		return false, false
	}
}

// validMaskBorderSourceValue mirrors the upstream descriptor reader:
// none, a url(), or an image-set() whose chosen candidate is a url().
// Gradients are rejected, so a gradient cannot replace an earlier
// resolvable source.
func validMaskBorderSourceValue(value string) bool {
	trimmed := strings.TrimSpace(value)

	if strings.EqualFold(trimmed, cssDisplayNone) {
		return true
	}

	if isGradientFunc(trimmed) {
		return false
	}

	lower := strings.ToLower(trimmed)

	if strings.HasPrefix(lower, "image-set(") || strings.HasPrefix(lower, "-webkit-image-set(") {
		_, ok := firstCSSUrl(trimmed)

		return ok
	}

	if !strings.HasPrefix(lower, "url(") {
		return false
	}

	_, ok := firstCSSUrl(trimmed)

	return ok
}

// validMaskBorderDimensionValue takes one to four values. Width also
// takes auto. Percentages are rejected: the frame is resolved before
// the element box exists, so a percentage would store a wrong thickness
// or outset instead of keeping an earlier valid declaration.
func validMaskBorderDimensionValue(value string, allowAuto bool) bool {
	tokens := strings.Fields(strings.TrimSpace(value))

	if len(tokens) == 0 || len(tokens) > borderImageFullCount {
		return false
	}

	for _, token := range tokens {
		if allowAuto && strings.EqualFold(token, overflowAuto) {
			continue
		}

		if !validMaskBorderDimensionToken(token) {
			return false
		}
	}

	return true
}

func validMaskBorderDimensionToken(token string) bool {
	if number, err := strconv.ParseFloat(token, 64); err == nil {
		return number >= 0
	}

	if strings.Contains(token, "%") {
		return false
	}

	length, ok := plainLength(token, 0, 0)

	return ok && length >= 0
}

func validMaskBorderModeValue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case maskBorderModeAlpha, maskBorderModeLuminance:
		return true
	default:
		return false
	}
}

// maskBorderValues is one parsed mask-border shorthand in longhand form.
// Every component is present; omitted pieces carry the initial value
// (source none, slice 0, width auto, outset 0, repeat stretch, mode
// alpha), matching the upstream initial values.
type maskBorderValues struct {
	source string
	slice  string
	width  string
	outset string
	repeat string
	mode   string
}

func maskBorderInitialValues() maskBorderValues {
	return maskBorderValues{
		source: cssDisplayNone,
		slice:  maskBorderInitialSlice,
		width:  overflowAuto,
		outset: maskBorderInitialOutset,
		repeat: fxStretch,
		mode:   maskBorderModeAlpha,
	}
}

// validMaskBorderShorthandValue reports whether the shorthand parses.
// The acceptance rule and the expander share one parser, so an accepted
// value always expands into the same longhands.
func validMaskBorderShorthandValue(value string) bool {
	_, ok := parseMaskBorderShorthandValues(value)

	return ok
}

// parseMaskBorderShorthandValues reads the mask-border shorthand: an
// optional source, the slice with its fill flag, optional / width,
// optional / outset, and the repeat and mode keywords, which may sit on
// either side of the slashes. At least one component must be present,
// and a slash group requires the component before it. On failure the
// initial values come back with false, so a caller that gates on the
// result keeps the earlier valid declaration untouched.
func parseMaskBorderShorthandValues(value string) (maskBorderValues, bool) {
	initial := maskBorderInitialValues()
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		return initial, false
	}

	source, rest := maskBorderSourceAndRemainder(trimmed)
	parse := maskBorderParseState{values: initial, source: source} //nolint:exhaustruct // token accumulators start empty

	for _, token := range strings.Fields(strings.ReplaceAll(rest, "/", " / ")) {
		if !parse.addToken(token) {
			return initial, false
		}
	}

	return parse.resolve()
}

// maskBorderSourceAndRemainder extracts the shorthand source token and
// the remaining text without it. Url and gradient sources reuse the
// border-image extractor; an image-set() source is cut out by balanced
// parentheses because it may contain spaces and commas.
func maskBorderSourceAndRemainder(trimmed string) (string, string) {
	if source, rest, ok := extractMaskBorderImageSet(trimmed); ok {
		return source, rest
	}

	source, rest := borderImageSourceAndRemainder(trimmed)
	if source != "" && !isGradientFunc(source) &&
		!strings.HasPrefix(strings.ToLower(source), "url(") {
		source = "url(" + source + ")"
	}

	return source, rest
}

func extractMaskBorderImageSet(trimmed string) (string, string, bool) {
	lower := strings.ToLower(trimmed)
	prefixes := []string{"-webkit-image-set(", "image-set("}

	start := findParenFunctionStart(lower, prefixes)
	if start < 0 {
		return "", trimmed, false
	}

	end := scanBalancedParenEnd(trimmed, start)
	if end < 0 {
		return "", trimmed, false
	}

	return strings.TrimSpace(trimmed[start : end+1]), trimmed[:start] + " " + trimmed[end+1:], true
}

// maskBorderParseState accumulates shorthand components while its tokens
// are scanned. Components are recognized by kind, so repeat and mode
// keywords may sit on either side of the slice/width/outset slashes.
type maskBorderParseState struct {
	values   maskBorderValues
	source   string
	slice    []string
	width    []string
	outset   []string
	repeats  []string
	modes    []string
	section  int
	fillSeen bool
}

func (parse *maskBorderParseState) addToken(token string) bool {
	switch {
	case token == "/":
		return parse.addSlash()
	case strings.EqualFold(token, "fill"):
		return parse.addFill()
	case validMaskBorderModeValue(token):
		return appendMaskBorderOnce(&parse.modes, strings.ToLower(token))
	case isBorderImageRepeatToken(strings.ToLower(token)):
		return parse.addRepeat(strings.ToLower(token))
	default:
		return parse.addDimension(token)
	}
}

func (parse *maskBorderParseState) addSlash() bool {
	if parse.section >= borderImageOutsetSection {
		return false
	}

	parse.section++

	return true
}

func (parse *maskBorderParseState) addFill() bool {
	if parse.fillSeen || parse.section != borderImageSliceSection {
		return false
	}

	parse.fillSeen = true

	return true
}

func (parse *maskBorderParseState) addRepeat(token string) bool {
	if len(parse.repeats) >= maxBorderImageRepeatTokens {
		return false
	}

	parse.repeats = append(parse.repeats, token)

	return true
}

func (parse *maskBorderParseState) addDimension(token string) bool {
	switch parse.section {
	case borderImageSliceSection:
		return appendMaskBorderToken(&parse.slice, token, validBorderImageSliceToken(token))
	case borderImageWidthSection:
		return appendMaskBorderToken(&parse.width, token, validMaskBorderWidthToken(token))
	default:
		return appendMaskBorderToken(&parse.outset, token, validMaskBorderDimensionToken(token))
	}
}

func validMaskBorderWidthToken(token string) bool {
	if strings.EqualFold(token, overflowAuto) {
		return true
	}

	return validMaskBorderDimensionToken(token)
}

func appendMaskBorderToken(dst *[]string, token string, accepted bool) bool {
	if len(*dst) >= borderImageFullCount || !accepted {
		return false
	}

	*dst = append(*dst, token)

	return true
}

func appendMaskBorderOnce(dst *[]string, value string) bool {
	if len(*dst) > 0 {
		return false
	}

	*dst = append(*dst, value)

	return true
}

// resolve assembles the longhand values. Omitted pieces keep the
// initial value, and every assembled component is checked against its
// longhand rule before the shorthand is accepted.
func (parse *maskBorderParseState) resolve() (maskBorderValues, bool) {
	if !parse.anyComponent() || !parse.sectionsComplete() {
		return parse.values, false
	}

	values := parse.values
	values.slice = maskBorderSliceValue(parse.slice, parse.fillSeen, values.slice)
	values.width = maskBorderJoined(parse.width, values.width)
	values.outset = maskBorderJoined(parse.outset, values.outset)
	values.repeat = maskBorderJoined(parse.repeats, values.repeat)
	values.mode = maskBorderJoined(parse.modes, values.mode)

	if parse.source != "" {
		values.source = parse.source
	}

	if !maskBorderValuesAccepted(values) {
		return parse.values, false
	}

	return values, true
}

func maskBorderValuesAccepted(values maskBorderValues) bool {
	return validMaskBorderSourceValue(values.source) &&
		validBorderImageSliceValue(values.slice) &&
		validMaskBorderDimensionValue(values.width, true) &&
		validMaskBorderDimensionValue(values.outset, false) &&
		validBorderImageRepeatValue(values.repeat) &&
		validMaskBorderModeValue(values.mode)
}

func (parse *maskBorderParseState) anyComponent() bool {
	return parse.source != "" || len(parse.modes) > 0 || parse.fillSeen ||
		len(parse.slice) > 0 || len(parse.width) > 0 ||
		len(parse.outset) > 0 || len(parse.repeats) > 0
}

// sectionsComplete reports whether every slash group carries the
// component before it, so "30 / 10px" is valid but "url(a.png) / 10px"
// and "30 / / 10px" are not.
func (parse *maskBorderParseState) sectionsComplete() bool {
	if parse.section > borderImageSliceSection && len(parse.slice) == 0 {
		return false
	}

	if parse.section > borderImageWidthSection && len(parse.width) == 0 {
		return false
	}

	return true
}

func maskBorderJoined(tokens []string, fallback string) string {
	if len(tokens) == 0 {
		return fallback
	}

	return strings.Join(tokens, " ")
}

// maskBorderSliceValue joins the slice tokens and appends fill when
// set. A lone fill is not a valid slice, so it stays bare for the
// acceptance check to reject.
func maskBorderSliceValue(tokens []string, fill bool, fallback string) string {
	if len(tokens) == 0 && !fill {
		return fallback
	}

	value := strings.Join(tokens, " ")
	if !fill {
		return value
	}

	return strings.TrimSpace(value + " fill")
}

// appendMaskBorderFrame paints one mask-border frame through the
// border-image slicing and tiling core: outset expands the bounds,
// slice cuts the nine regions, width sets the per-side thickness
// against the painted border widths, and repeat tiles the edges.
// Crops come from the shared imageRef cache, so repeated tiles and
// corners encode each source rect once, exactly like border-image.
// sty supplies font size, color, border widths and MaskBorderMode; the
// frame strings are explicit so the helper runs before ResolvedStyle
// gains MaskBorder* fields. The layout_chrome.go hook passes those
// fields here. Mode luminance is baked into the source alpha here (see
// bakeMaskLuminanceAlpha): the frame then paints through the ordinary
// border-image core, so every slice crop's SMask carries luminance
// times alpha. Alpha mode passes crops through unchanged.
// applyMaskBorderProps handles mask-border and its longhands (plus
// the -webkit-mask-box-image* aliases). Invalid values leave the
// style untouched; wide keywords reset to initials.
// resetMaskBorderStyle stores the initial values on every field.
func resetMaskBorderStyle(style *ResolvedStyle, initials maskBorderValues) {
	style.MaskBorderSource = storedBorderSource(initials.source)
	style.MaskBorderSlice = initials.slice
	style.MaskBorderWidth = initials.width
	style.MaskBorderOutset = initials.outset
	style.MaskBorderRepeat = initials.repeat
	style.MaskBorderMode = initials.mode
}

// storeMaskBorderValues stores parsed shorthand values on the style.
func storeMaskBorderValues(style *ResolvedStyle, values maskBorderValues) {
	style.MaskBorderSource = storedBorderSource(values.source)
	style.MaskBorderSlice = values.slice
	style.MaskBorderWidth = values.width
	style.MaskBorderOutset = values.outset
	style.MaskBorderRepeat = values.repeat
	style.MaskBorderMode = values.mode
}

// applyMaskBorderShorthandProps handles the mask-border shorthand:
// wide keywords reset, malformed values store nothing.
func applyMaskBorderShorthandProps(style *ResolvedStyle, trimmed string, initials maskBorderValues) bool {
	if tableWideKeyword(strings.ToLower(trimmed)) {
		resetMaskBorderStyle(style, initials)

		return true
	}

	values, parsed := parseMaskBorderShorthandValues(trimmed)
	if !parsed {
		return true
	}

	storeMaskBorderValues(style, values)

	return true
}

// applyMaskBorderWideLonghand resets one longhand to its initial.
func applyMaskBorderWideLonghand(style *ResolvedStyle, canonical string, initials maskBorderValues) {
	switch canonical {
	case maskBorderSourceProperty:
		style.MaskBorderSource = storedBorderSource(initials.source)
	case maskBorderSliceProperty:
		style.MaskBorderSlice = initials.slice
	case maskBorderWidthProperty:
		style.MaskBorderWidth = initials.width
	case maskBorderOutsetProperty:
		style.MaskBorderOutset = initials.outset
	case maskBorderRepeatProperty:
		style.MaskBorderRepeat = initials.repeat
	case maskBorderModeProperty:
		style.MaskBorderMode = initials.mode
	}
}

// storeMaskBorderLonghand stores one validated longhand value.
func storeMaskBorderLonghand(style *ResolvedStyle, canonical, trimmed, low string) {
	switch canonical {
	case maskBorderSourceProperty:
		style.MaskBorderSource = storedBorderSource(trimmed)
	case maskBorderSliceProperty:
		style.MaskBorderSlice = trimmed
	case maskBorderWidthProperty:
		style.MaskBorderWidth = trimmed
	case maskBorderOutsetProperty:
		style.MaskBorderOutset = trimmed
	case maskBorderRepeatProperty:
		style.MaskBorderRepeat = trimmed
	case maskBorderModeProperty:
		style.MaskBorderMode = low
	}
}

func applyMaskBorderProps(style *ResolvedStyle, prop, value string) bool {
	canonical, ok := maskBorderCanonicalProperty(prop)
	if !ok {
		return false
	}

	if !validMaskBorderCascadeValue(prop, value) {
		return true
	}

	trimmed := strings.TrimSpace(value)
	low := strings.ToLower(trimmed)
	initials := maskBorderInitialValues()

	if canonical == maskBorderShorthandProperty {
		return applyMaskBorderShorthandProps(style, trimmed, initials)
	}

	if tableWideKeyword(low) {
		applyMaskBorderWideLonghand(style, canonical, initials)

		return true
	}

	storeMaskBorderLonghand(style, canonical, trimmed, low)

	return true
}

func (e *engine) appendMaskBorderFrame(
	dst []Op, sty ResolvedStyle,
	source, slice, width, outset, repeat string,
	posX, posY, w, h float64,
) []Op {
	source = strings.TrimSpace(source)

	if source == "" || strings.EqualFold(source, cssDisplayNone) {
		return dst
	}

	if strings.HasPrefix(strings.ToLower(source), "image-set(") ||
		strings.HasPrefix(strings.ToLower(source), "-webkit-image-set(") {
		if chosen, ok := firstCSSUrl(source); ok {
			source = chosen
		}
	}

	frame := sty
	frame.BorderImageSource = source
	frame.BorderImageSlice = strings.TrimSpace(slice)
	frame.BorderImageWidth = strings.TrimSpace(width)
	frame.BorderImageOutset = strings.TrimSpace(outset)
	frame.BorderImageRepeat = strings.TrimSpace(repeat)

	if strings.EqualFold(strings.TrimSpace(sty.MaskBorderMode), maskBorderModeLuminance) {
		if ref := e.maskBorderLuminanceRef(source); ref != nil {
			return e.appendBorderImageWithRef(dst, frame, posX, posY, w, h, ref)
		}
	}

	return e.appendBorderImage(dst, frame, posX, posY, w, h)
}

// maskBorderLuminanceRef resolves the mask-border source and returns a
// paint ref whose pixels carry luminance baked into alpha. The decode,
// transform, and re-encode happen once per mask frame; the shared
// resolved ref is never mutated. Nil means the source cannot be resolved
// or decoded, and the caller falls back to the ordinary frame path.
func (e *engine) maskBorderLuminanceRef(source string) *imageRef {
	src := backgroundImageSrc(source)
	if src == "" {
		src = source
	}

	orig := e.resolveImage(src)
	if orig == nil || len(orig.data) == 0 {
		return nil
	}

	data, err := bakeMaskLuminanceAlpha(orig.data)
	if err != nil {
		return nil
	}

	return &imageRef{ //nolint:exhaustruct // paint-only copy, no crop cache
		src: orig.src, data: data, w: orig.w, h: orig.h,
	}
}

// bakeMaskLuminanceAlpha rewrites one image's alpha channel to relative
// luminance (Rec. 709) times alpha, following maskSampleAlpha in
// mask_props.go. RGB channels pass through so the frame paint geometry
// and colors stay identical to alpha mode; only opacity changes.
func bakeMaskLuminanceAlpha(data []byte) ([]byte, error) {
	decoded, err := decodeImageBytes(data)
	if err != nil {
		return nil, err
	}

	nrgba := toNRGBA(decoded)
	bounds := nrgba.Bounds()

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c := nrgba.NRGBAAt(x, y)
			alpha := maskSampleAlpha(maskModeLuminance,
				float64(c.R)/maxRGBFloat, float64(c.G)/maxRGBFloat, float64(c.B)/maxRGBFloat, float64(c.A)/maxRGBFloat)
			c.A = uint8(math.Round(alpha * maxRGBFloat))
			nrgba.SetNRGBA(x, y, c)
		}
	}

	return encodePNGImage(nrgba)
}

// maskObjectViewBoxShape masks image bytes to a circle, ellipse, or
// polygon object-view-box shape (row 100.5.6). Rect-like view boxes
// (inset/xywh/rect) already crop in adjustedPaintImage and return nil
// here so they are never cropped twice. Nil also means the shape did
// not parse or the mask failed; callers keep the original bytes.
// Wiring patch for the integrator: call this from
// layout_images.go paintReplacedImage next to applyPaintClipPathMask
// and from inline_image.go paintInlineImageItem next to its clip-path
// mask, with the fitted rect as both drawn rect and reference box:
//
//	if masked := maskObjectViewBoxShape(imgData, sty.ObjectViewBox, sty.FontSize,
//		fitX, fitY, fitW, fitH, fitX, fitY, fitW, fitH); masked != nil {
//		imgData, isJPEG = masked, false
//	}
func maskObjectViewBoxShape(
	data []byte, value string, fsize float64,
	drawnX, drawnY, drawnW, drawnH, refX, refY, refW, refH float64,
) []byte {
	shape, ok := parseClipPathShape(value, fsize)
	if !ok {
		return nil
	}

	switch shape.kind {
	case clipPathCircle, clipPathEllipse, clipPathPolygon:
		return maskImageWithClipPath(
			data, withClipRule(shape, ""), drawnX, drawnY, drawnW, drawnH, refX, refY, refW, refH,
		)
	case clipPathInset, clipPathURLReference:
		return nil
	default:
		return nil
	}
}
