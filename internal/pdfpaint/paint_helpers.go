package pdfpaint

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // register JPEG decoder for luminance masks
	"image/png"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdfdom"
)

// clipRect is an axis-aligned clip rectangle in canvas points.
type clipRect struct {
	x, y, w, h float64
}

// imageRef is a minimal paint-time image carrier used by Blinkless mask-border
// 9-slice rasterization.
type imageRef struct {
	data   []byte
	w, h   int
	isJPEG bool
	crops  map[image.Rectangle][]byte
}

// engine is the minimal scratch state used by Blinkless bridge helpers
// (backdrop-filter splice, mask placement, and 9-slice mask-border ops).
type engine struct {
	ops      []Op
	nextOpID uint64
	scale    float64
}

func (e *engine) scalePt(v float64) float64 {
	if e == nil || e.scale <= 0 {
		return v
	}

	return v * e.scale
}

// CornerShapePoint is one vertex on a shaped corner-shape polygon outline in
// canvas points (y down).
type CornerShapePoint struct {
	X, Y float64
}

// DeactivateOp marks an op so every painter (Paint, PaintBand) and every
// pagination helper ignores it while keeping its slot in Ops.
const opKindNoop OpKind = 255

// OpKindNoop is opKindNoop under an exported name.
const OpKindNoop OpKind = opKindNoop

// DeactivateOp turns paintOp into a no-op without removing it from Ops.
func DeactivateOp(paintOp *Op) {
	if paintOp == nil {
		return
	}

	paintOp.Kind = opKindNoop
	paintOp.setURI("")
}

// Shared CSS keyword and numeric constants used by PDF pagination and painting.
const (
	cssDisplayNone                   = "none"
	cssKeywordInitial                = "initial"
	cssTagImg                        = "img"
	cssVerticalAlignBottom           = "bottom"
	cssVerticalAlignTop              = "top"
	colorSchemeDark                  = "dark"
	colorSchemeLight                 = "light"
	contentVisibilityVisible         = "visible"
	dynamicRangeLimitStandard        = "standard"
	dynamicRangeLimitConstrainedHigh = "constrained-high"
	fieldSizingFixed                 = "fixed"
	flexFlowProperty                 = "flex-flow"
	floatLeft                        = "left"
	floatRight                       = "right"
	floatRefInline                   = "inline"
	fontVariantNormal                = "normal"
	forcedColorAdjustNone            = "none"
	fxCenter                         = "center"
	fxCol                            = "column"
	fxColRev                         = "column-reverse"
	fxStretch                        = "stretch"
	fxWrap                           = "wrap"
	fxWrapRev                        = "wrap-reverse"
	htmlRootName                     = "html"
	imageRenderingAuto               = "auto"
	imageRenderingQuality            = "optimizeQuality"
	imageRenderingSpeed              = "optimizeSpeed"
	listStyleCircle                  = "circle"
	maskModeAlpha                    = "alpha"
	maskModeLuminance                = "luminance"
	maskLuminanceRed                 = 0.2126
	maskLuminanceGreen               = 0.7152
	maskLuminanceBlue                = 0.0722
	maskRepeatRepeat                 = "repeat"
	maskRepeatNoRepeat               = "no-repeat"
	writingModeVerticalRL            = "vertical-rl"
	writingModeVerticalLR            = "vertical-lr"
	gradToDegFactor                  = 0.9
	fullTurnDegrees                  = 360.0
	maxBackgroundTiles               = 4096
	namedFlowMaxCopyIntoEntries      = 8
	offsetHalf                       = 0.5
	overflowAuto                     = "auto"
	overflowClip                     = "clip"
	overflowHidden                   = "hidden"
	overflowScroll                   = "scroll"
	polygonKeyword                   = "polygon"
	pxToPtVal                        = 72.0 / 96.0
	shapeEllipseKeyword              = "ellipse"
	sourceOrderKeyword               = "source-order"
	flexVisualKeyword                = "flex-visual"
	gridColumnsKeyword               = "grid-columns"
	gridOrderKeyword                 = "grid-order"
	tableWideKeyword                 = "table"
	textAutospaceNone                = "none"
	synthObliqueSkew                 = 0.22
	blockStepEpsilon                 = 1e-6

	namedFlowKeywordAttrPrefix = "attr("
	namedFlowKeywordCollapse   = "collapse"
	namedFlowKeywordContent    = "content"
	namedFlowKeywordElement    = "element"
	namedFlowKeywordLine       = "line"
	namedFlowKeywordNone       = "none"
	namedFlowKeywordText       = "text"
)

func pxToPt(px float64) float64 {
	return px * pxToPtVal
}

func flattenBoxes(boxNode *box, out *[]*box) {
	if boxNode == nil {
		return
	}

	*out = append(*out, boxNode)
	for _, child := range boxNode.children {
		flattenBoxes(child, out)
	}
}

func shiftBoxGeometry(boxNode *box, deltaX, deltaY float64) {
	if boxNode == nil {
		return
	}

	boxNode.x += deltaX
	boxNode.y += deltaY

	for _, child := range boxNode.children {
		shiftBoxGeometry(child, deltaX, deltaY)
	}
}

func copyIntoTextExtentWire(paintOp Op) (float64, float64) {
	top := paintOp.Y - paintOp.H
	bottom := paintOp.Y + paintOp.InkDescent

	if paintOp.InkDescent <= 0 {
		bottom = paintOp.Y
	}

	return top, bottom
}

func transformInlineText(text, transform string) string {
	switch transform {
	case textTransformUppercase:
		return strings.ToUpper(text)
	case textTransformLowercase:
		return strings.ToLower(text)
	case textTransformCapitalize:
		return capitalizeInlineText(text)
	default:
		return text
	}
}

func capitalizeInlineText(text string) string {
	var out strings.Builder

	out.Grow(len(text))

	upperNext := true

	for _, char := range text {
		if unicode.IsLetter(char) {
			if upperNext {
				out.WriteString(strings.ToUpper(string(char)))
			} else {
				out.WriteRune(char)
			}

			upperNext = false

			continue
		}

		out.WriteRune(char)

		if unicode.IsSpace(char) || char == '-' {
			upperNext = true
		}
	}

	return out.String()
}

func maskSampleAlpha(mode string, red, green, blue, alpha float64) float64 {
	if strings.EqualFold(strings.TrimSpace(mode), maskModeLuminance) {
		lum := maskLuminanceRed*red + maskLuminanceGreen*green + maskLuminanceBlue*blue

		return clampMaskAlpha(lum * alpha)
	}

	return clampMaskAlpha(alpha)
}

func clampMaskAlpha(alpha float64) float64 {
	if alpha < 0 {
		return 0
	}

	if alpha > 1 {
		return 1
	}

	return alpha
}

func bakeMaskLuminanceAlpha(data []byte) ([]byte, error) {
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode mask image: %w", err)
	}

	bounds := decoded.Bounds()
	nrgba := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(nrgba, nrgba.Bounds(), decoded, bounds.Min, draw.Src)

	for rowY := range bounds.Dy() {
		for colX := range bounds.Dx() {
			pixel := nrgba.NRGBAAt(colX, rowY)
			alpha := maskSampleAlpha(maskModeLuminance,
				float64(pixel.R)/maxRGBFloat, float64(pixel.G)/maxRGBFloat,
				float64(pixel.B)/maxRGBFloat, float64(pixel.A)/maxRGBFloat)
			pixel.A = uint8(math.Round(alpha * maxRGBFloat))
			nrgba.SetNRGBA(colX, rowY, pixel)
		}
	}

	return encodePNGImage(nrgba)
}

func encodePNGImage(img image.Image) ([]byte, error) {
	var out bytes.Buffer

	if err := png.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}

	return out.Bytes(), nil
}

func overflowCreatesStickyScrollport(overflow string) bool {
	switch overflow {
	case overflowAuto, overflowScroll, overflowHidden, overflowClip:
		return true
	default:
		return false
	}
}

func splitCommaLayers(raw string) []string {
	var out []string

	depth := 0
	start := 0

	for idx := range len(raw) {
		switch raw[idx] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(raw[start:idx]))
				start = idx + 1
			}
		}
	}

	out = append(out, strings.TrimSpace(raw[start:]))

	return out
}

func isTokenSpace(char byte) bool {
	return char == ' ' || char == '\t' || char == '\n' || char == '\r'
}

func splitSpaceTokens(value string, tokens []string) int {
	count := 0
	depth := 0
	start := -1

	emit := func(end int) {
		if start < 0 {
			return
		}

		if count < len(tokens) {
			tokens[count] = value[start:end]
		}

		count++
		start = -1
	}

	for idx := range len(value) {
		char := value[idx]
		if isTokenSpace(char) && depth == 0 {
			emit(idx)

			continue
		}

		if start < 0 {
			start = idx
		}

		depth = adjustParenDepth(depth, char)
	}

	emit(len(value))

	return count
}

func adjustParenDepth(depth int, char byte) int {
	if char == '(' {
		return depth + 1
	}

	if char == ')' && depth > 0 {
		return depth - 1
	}

	return depth
}

func borderPaint(side border) float64 {
	if side.PaintWidth > 0 {
		return side.PaintWidth
	}

	return side.Width
}

func clamp01(val float64) float64 {
	if val < 0 {
		return 0
	}

	if val > 1 {
		return 1
	}

	return val
}

func (op *Op) stackCtx() (int32, int32) {
	if op == nil || op.opExtra == nil {
		return 0, 0
	}

	return op.opExtra.StackCtxID, op.opExtra.StackCtxParentID
}

func (op *Op) isCanvasBackground() bool {
	return op != nil && op.opExtra != nil && op.opExtra.IsCanvasBackground
}

func (op *Op) setCanvasBackground() {
	op.detachExtra().IsCanvasBackground = true
}

func opRadiiY(paintOp *Op) [4]float64 {
	if paintOp.RadiusTopLeftY == 0 && paintOp.RadiusTopRightY == 0 &&
		paintOp.RadiusBottomRightY == 0 && paintOp.RadiusBottomLeftY == 0 {
		if paintOp.RadiusY > 0 {
			return [4]float64{paintOp.RadiusY, paintOp.RadiusY, paintOp.RadiusY, paintOp.RadiusY}
		}

		return [4]float64{}
	}

	return [4]float64{
		paintOp.RadiusTopLeftY, paintOp.RadiusTopRightY,
		paintOp.RadiusBottomRightY, paintOp.RadiusBottomLeftY,
	}
}

// OpRadiiXY returns the 4 corner x and y radii for paintOp.
func OpRadiiXY(paintOp *Op) ([4]float64, [4]float64) {
	radiusX := opRadii(paintOp)
	radiusY := opRadiiY(paintOp)

	for idx := range radiusX {
		if radiusX[idx] <= 0 {
			radiusY[idx] = 0

			continue
		}

		if radiusY[idx] <= 0 {
			radiusY[idx] = radiusX[idx]
		}
	}

	return radiusX, radiusY
}

// BorderClipStyle holds border-clip state for pagination chrome helpers.
type BorderClipStyle struct{}

func (BorderClipStyle) Any() bool    { return false }
func (BorderClipStyle) Active() bool { return false }

func BorderClipStyleOf(_ *ResolvedStyle) BorderClipStyle {
	return BorderClipStyle{}
}

func parseAngleDeg(raw string) (float64, bool) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return 0, false
	}

	switch {
	case strings.HasSuffix(raw, "deg"):
		v, err := strconv.ParseFloat(strings.TrimSpace(raw[:len(raw)-3]), 64)

		return v, err == nil
	case strings.HasSuffix(raw, "rad"):
		v, err := strconv.ParseFloat(strings.TrimSpace(raw[:len(raw)-3]), 64)
		if err != nil {
			return 0, false
		}

		return v * degreesInHalfCircle / math.Pi, true
	case strings.HasSuffix(raw, "grad"):
		v, err := strconv.ParseFloat(strings.TrimSpace(raw[:len(raw)-4]), 64)
		if err != nil {
			return 0, false
		}

		return v * gradToDegFactor, true
	case strings.HasSuffix(raw, "turn"):
		v, err := strconv.ParseFloat(strings.TrimSpace(raw[:len(raw)-4]), 64)
		if err != nil {
			return 0, false
		}

		return v * fullTurnDegrees, true
	default:
		v, err := strconv.ParseFloat(raw, 64)

		return v, err == nil
	}
}

func isTransformNameByte(char byte) bool {
	return (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
		(char >= '0' && char <= '9') || char == '-'
}

func splitTransformFunc(raw string) (string, string, string, bool) {
	text := strings.TrimSpace(raw)
	idx := 0

	for idx < len(text) && isTransformNameByte(text[idx]) {
		idx++
	}

	if idx == 0 {
		return "", "", "", false
	}

	name := strings.ToLower(text[:idx])
	body := strings.TrimSpace(text[idx:])

	if len(body) == 0 || body[0] != '(' {
		return "", "", "", false
	}

	depth := 0

	for pos := range len(body) {
		switch body[pos] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return name, body[1:pos], strings.TrimSpace(body[pos+1:]), true
			}
		}
	}

	return "", "", "", false
}

func splitParenArgs(raw string, sep byte) []string {
	var out []string

	depth := 0
	start := 0

	for idx := range len(raw) {
		switch raw[idx] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case sep:
			if depth == 0 {
				out = append(out, strings.TrimSpace(raw[start:idx]))
				start = idx + 1
			}
		}
	}

	out = append(out, strings.TrimSpace(raw[start:]))

	return out
}

func splitOffsetTokens(raw string) []string {
	var tokens [16]string

	count := splitSpaceTokens(raw, tokens[:])
	if count > len(tokens) {
		count = len(tokens)
	}

	return append([]string(nil), tokens[:count]...)
}

func isCurrentColor(raw string) bool {
	return strings.EqualFold(strings.TrimSpace(raw), "currentcolor")
}

type bgTileAxis struct {
	first float64
	step  float64
	size  float64
	count int
}

func tileCoverStart(anchor, clipStart, tile float64) float64 {
	if tile <= 0 {
		return anchor
	}

	return anchor + math.Floor((clipStart-anchor)/tile)*tile
}

func backgroundTileAxis(
	mode string, anchor, areaStart, areaLen, clipStart, clipLen, tile float64,
) bgTileAxis {
	switch mode {
	case maskRepeatRepeat:
		first := tileCoverStart(anchor, clipStart, tile)

		count := int(math.Ceil((clipStart + clipLen - first) / tile))
		if count < 1 {
			count = 1
		}

		return bgTileAxis{first: first, step: tile, size: tile, count: count}
	case borderRepeatSpace:
		count := int(math.Floor(areaLen / tile))
		if count <= 1 {
			return bgTileAxis{first: anchor, step: tile, size: tile, count: 1}
		}

		gap := (areaLen - float64(count)*tile) / float64(count-1)

		return bgTileAxis{first: areaStart, step: tile + gap, size: tile, count: count}
	case borderRepeatRound:
		count := int(math.Round(areaLen / tile))
		if count < 1 {
			count = 1
		}

		size := areaLen / float64(count)

		return bgTileAxis{first: areaStart, step: size, size: size, count: count}
	default:
		return bgTileAxis{first: anchor, step: tile, size: tile, count: 1}
	}
}

func copyIntoEntriesWire(value string) ([namedFlowMaxCopyIntoEntries][2]string, bool) {
	var entries [namedFlowMaxCopyIntoEntries][2]string

	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.EqualFold(trimmed, namedFlowKeywordNone) {
		return entries, false
	}

	parts := splitCommaLayers(trimmed)
	count := 0

	for _, part := range parts {
		if count >= namedFlowMaxCopyIntoEntries {
			break
		}

		fields := strings.Fields(part)
		if len(fields) == 0 {
			continue
		}

		name := fields[0]

		level := namedFlowKeywordContent
		if len(fields) > 1 {
			level = strings.Join(fields[1:], " ")
		}

		entries[count] = [2]string{name, level}
		count++
	}

	return entries, count > 0
}

func tileBackgroundRepeat(
	dst []Op, baseOp Op, repeatX, repeatY string,
	clip, origin clipRect, destX, destY, destW, destH float64,
) []Op {
	if destW <= 0 || destH <= 0 {
		return append(dst, baseOp)
	}

	axisX := backgroundTileAxis(repeatX, destX, origin.x, origin.w, clip.x, clip.w, destW)
	axisY := backgroundTileAxis(repeatY, destY, origin.y, origin.h, clip.y, clip.h, destH)
	emitted := 0

	for rowIdx := range axisY.count {
		for colIdx := range axisX.count {
			if emitted >= maxBackgroundTiles {
				return dst
			}

			tileOp := baseOp
			tileOp.X = axisX.first + float64(colIdx)*axisX.step
			tileOp.W = axisX.size
			tileOp.Y = axisY.first + float64(rowIdx)*axisY.step
			tileOp.H = axisY.size
			clipOpToPaintArea(&tileOp, clip)

			if tileOp.W > 0 && tileOp.H > 0 {
				dst = append(dst, tileOp)
				emitted++
			}
		}
	}

	return dst
}

func clipOpToPaintArea(tileOp *Op, clip clipRect) {
	left := max(tileOp.X, clip.x)
	top := max(tileOp.Y, clip.y)
	right := min(tileOp.X+tileOp.W, clip.x+clip.w)
	bottom := min(tileOp.Y+tileOp.H, clip.y+clip.h)

	tileOp.X = left
	tileOp.Y = top
	tileOp.W = max(0, right-left)
	tileOp.H = max(0, bottom-top)
}

func plainLength(raw string, fsize, base float64) (float64, bool) {
	val, unit, ok := pdfdom.ParseLength(raw)
	if !ok {
		return 0, false
	}

	if unit == "%" {
		return val / 100.0 * base, true
	}

	return pdfdom.LengthToPt(val, unit, fsize)
}
