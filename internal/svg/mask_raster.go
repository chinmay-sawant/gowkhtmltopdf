package svg

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"
)

// SVG <mask> element rasterization for CSS mask-image sources of the
// form url(...#id) (phase 101.5.10 SVG branch). Port of the upstream
// Blinkless internal/svg/mask.go (12057074894d), adapted to the local
// Rasterize entry point which carries no context:
//
//   - RasterizeMask (mask.go:75 upstream): find one <mask> by id,
//     build a raster source from the document root plus the mask
//     children wrapped in a <g>, rasterize via Rasterize, then convert
//     pixels to an alpha-carrier PNG (white RGB, sampled alpha).
//   - maskRasterSource (mask.go:289-293 upstream): maskContentUnits
//     objectBoundingBox rewrites the root viewBox to "0 0 1 1". The
//     mask-region attributes (x/y/width/height, maskUnits) are
//     stripped from the group and never applied as bounds; upstream
//     states the same bound at mask.go:72-74.
//   - svgMaskMode (mask.go:397-413 upstream): match-source resolves
//     through the mask element mask-type property, where the style
//     declaration overrides the attribute (svgMaskProperty,
//     mask.go:424-436), defaulting to luminance.
//   - svgMaskColorSpace (mask.go:415-422 upstream): a
//     color-interpolation of linearRGB switches the luminance math
//     to linear-light channels.
//   - maskPixelAlpha (mask.go:467-485 upstream): luminance is
//     Rec.709 (0.2126 R + 0.7152 G + 0.0722 B) times pixel alpha;
//     alpha mode is the pixel alpha alone.
//
// Attribute name lookup folds case. Upstream matches the exact XML
// spelling; the local same-document path feeds this package bytes
// serialized from the HTML tree, which lowercases camelCase names
// such as maskContentUnits, so an exact match would miss them.

const (
	svgMaskModeAlpha      = "alpha"
	svgMaskModeLuminance  = "luminance"
	svgMaskModeMatch      = "match-source"
	svgMaskMaxSide        = 4096
	svgMaskDefsTag        = "defs"
	svgMaskLinearRGB      = "linearrgb"
	svgMaskChannelMax     = 255.0
	svgMaskOpaqueChannel  = 255
	luminanceCoefficientR = 0.2126
	luminanceCoefficientG = 0.7152
	luminanceCoefficientB = 0.0722
	srgbLinearThreshold   = 0.04045
	srgbLinearDivisor     = 12.92
	srgbEncodeOffset      = 0.055
	srgbEncodeScale       = 1.055
	srgbEncodeExponent    = 2.4
	maxSVGMaskDepth       = 1024
)

var (
	errSVGMaskNotSVG       = errors.New("svg mask: not an SVG document")
	errSVGMaskTooLarge     = errors.New("svg mask: input exceeds byte limit")
	errSVGMaskEmptyID      = errors.New("svg mask: empty id")
	errSVGMaskBadSize      = errors.New("svg mask: output dimensions must both be zero or positive")
	errSVGMaskBadMode      = errors.New("svg mask: mode must be alpha, luminance, or match-source")
	errSVGMaskBadStructure = errors.New("svg mask: malformed SVG document")
	errSVGMaskBadPixel     = errors.New("svg mask: decoded pixel is not NRGBA")

	// ErrMaskNotFound reports that no <mask> element carries the
	// requested id. Callers match it with errors.Is to tell a missing
	// mask reference apart from a rasterization failure.
	ErrMaskNotFound = errors.New("svg mask: id not found")
)

type svgMaskPart struct {
	element *svgMaskElement
	token   xml.Token
}

type svgMaskElement struct {
	start    xml.StartElement
	children []svgMaskPart
}

type svgMaskRasterInput struct {
	source     []byte
	mode       string
	colorSpace string
	width      int
	height     int
}

// RasterizeMask extracts one SVG <mask> by id, paints its child
// graphics, and converts the pixels to a white carrier PNG whose
// alpha channel carries the sampled mask alpha. width and height
// are the requested logical pixel dimensions; pass both as zero to
// use the SVG intrinsic dimensions. mode is alpha, luminance, or
// match-source; match-source uses mask-type on the selected <mask>
// (style over attribute), whose default is luminance.
//
// The helper uses the SVG rasterizer supported shape and paint
// subset. It does not apply SVG mask-region bounds (x/y/width/
// height or maskUnits), external stylesheet cascade, filters,
// animation, or nested mask references, matching upstream.
func RasterizeMask(data []byte, id string, width, height int, mode string) ([]byte, int, int, error) {
	prepared, err := prepareSVGMaskRaster(data, id, width, height, mode)
	if err != nil {
		return nil, 0, 0, err
	}

	maxSide := prepared.width
	if prepared.height > maxSide {
		maxSide = prepared.height
	}

	rasterPNG, rasterW, rasterH, err := Rasterize(prepared.source, maxSide)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("svg mask: rasterize contents: %w", err)
	}

	if rasterW <= 0 || rasterH <= 0 {
		return nil, 0, 0, errCanvasZeroPixel
	}

	raster, err := png.Decode(bytes.NewReader(rasterPNG))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("svg mask: decode raster: %w", err)
	}

	maskPNG, err := svgAlphaMaskPNG(raster, prepared.mode, prepared.colorSpace)
	if err != nil {
		return nil, 0, 0, err
	}

	return maskPNG, rasterW, rasterH, nil
}

func prepareSVGMaskRaster(data []byte, maskID string, width, height int, mode string) (svgMaskRasterInput, error) {
	if err := validateSVGMaskInput(data, maskID, width, height); err != nil {
		return svgMaskRasterInput{}, err
	}

	root, mask, err := findSVGMaskInDocument(data, maskID)
	if err != nil {
		return svgMaskRasterInput{}, err
	}

	width, height, err = resolveSVGMaskDimensions(data, width, height)
	if err != nil {
		return svgMaskRasterInput{}, err
	}

	effectiveMode, err := svgMaskMode(mask, mode)
	if err != nil {
		return svgMaskRasterInput{}, err
	}

	rasterSource, err := svgMaskRasterSource(root, mask, width, height)
	if err != nil {
		return svgMaskRasterInput{}, err
	}

	return svgMaskRasterInput{
		source:     rasterSource,
		mode:       effectiveMode,
		colorSpace: svgMaskColorSpace(mask),
		width:      width,
		height:     height,
	}, nil
}

func validateSVGMaskInput(data []byte, maskID string, width, height int) error {
	if len(data) > maxSVGBytes {
		return fmt.Errorf("%w: limit %d", errSVGMaskTooLarge, maxSVGBytes)
	}

	if maskID == "" {
		return errSVGMaskEmptyID
	}

	if width < 0 || height < 0 || (width == 0) != (height == 0) {
		return errSVGMaskBadSize
	}

	return nil
}

func findSVGMaskInDocument(data []byte, maskID string) (*svgMaskElement, *svgMaskElement, error) {
	root, err := parseSVGMaskDocument(data)
	if err != nil {
		return nil, nil, err
	}

	if root.start.Name.Local != "svg" {
		return nil, nil, errSVGMaskNotSVG
	}

	mask := findSVGMaskElement(root, maskID)
	if mask == nil {
		return nil, nil, fmt.Errorf("%w: %q", ErrMaskNotFound, maskID)
	}

	return root, mask, nil
}

func resolveSVGMaskDimensions(data []byte, width, height int) (int, int, error) {
	if width == 0 {
		width, height = svgCSSPixelSize(data, svgMaskMaxSide)
	}

	if width <= 0 || height <= 0 {
		return 0, 0, errSVGMaskBadSize
	}

	return width, height, nil
}

// parseSVGMaskDocument reads the first element tree of the document
// with the strict XML decoder, as upstream does. Depth is capped so
// adversarial nesting cannot drive unbounded recursion.
func parseSVGMaskDocument(data []byte) (*svgMaskElement, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))

	for {
		token, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errSVGMaskBadStructure, err)
		}

		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}

		return readSVGMaskElement(decoder, start, 0)
	}
}

func readSVGMaskElement(decoder *xml.Decoder, start xml.StartElement, depth int) (*svgMaskElement, error) {
	if depth > maxSVGMaskDepth {
		return nil, errSVGMaskBadStructure
	}

	element := &svgMaskElement{
		start:    start,
		children: []svgMaskPart{},
	}

	for {
		token, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errSVGMaskBadStructure, err)
		}

		switch item := token.(type) {
		case xml.StartElement:
			child, err := readSVGMaskElement(decoder, item, depth+1)
			if err != nil {
				return nil, err
			}

			element.children = append(element.children, svgMaskPart{element: child, token: nil})
		case xml.EndElement:
			if item.Name != start.Name {
				return nil, errSVGMaskBadStructure
			}

			return element, nil
		default:
			element.children = append(element.children, svgMaskPart{element: nil, token: token})
		}
	}
}

func findSVGMaskElement(element *svgMaskElement, maskID string) *svgMaskElement {
	if element.start.Name.Local == "mask" && svgMaskAttribute(element, "id") == maskID {
		return element
	}

	for _, part := range element.children {
		if part.element == nil {
			continue
		}

		if mask := findSVGMaskElement(part.element, maskID); mask != nil {
			return mask
		}
	}

	return nil
}

// svgMaskRasterSource builds the standalone SVG painted for the
// mask: the document root sized to the requested dimensions, its
// defs and style children (so gradients and fonts referenced by the
// mask content still resolve), and the mask children in a group.
func svgMaskRasterSource(root, mask *svgMaskElement, width, height int) ([]byte, error) {
	rootCopy := &svgMaskElement{
		start: xml.StartElement{
			Name: root.start.Name,
			Attr: append([]xml.Attr{}, root.start.Attr...),
		},
		children: []svgMaskPart{},
	}
	setSVGMaskAttribute(&rootCopy.start, "width", strconv.Itoa(width))
	setSVGMaskAttribute(&rootCopy.start, "height", strconv.Itoa(height))

	if strings.EqualFold(strings.TrimSpace(svgMaskAttribute(mask, "maskContentUnits")), "objectBoundingBox") {
		setSVGMaskAttribute(&rootCopy.start, "viewBox", "0 0 1 1")
	}

	for _, part := range root.children {
		if part.element == nil {
			continue
		}

		switch part.element.start.Name.Local {
		case svgMaskDefsTag, ftailStyleName:
			rootCopy.children = append(rootCopy.children, part)
		}
	}

	rootCopy.children = append(rootCopy.children, svgMaskPart{element: svgMaskGroup(mask), token: nil})

	var output bytes.Buffer

	encoder := xml.NewEncoder(&output)
	if err := writeSVGMaskElement(encoder, rootCopy); err != nil {
		return nil, fmt.Errorf("svg mask: encode raster source: %w", err)
	}

	if err := encoder.Flush(); err != nil {
		return nil, fmt.Errorf("svg mask: encode raster source: %w", err)
	}

	return output.Bytes(), nil
}

// svgMaskGroup wraps the mask children in a <g> carrying every mask
// attribute except the region and mode ones upstream drops: id, x,
// y, width, height, maskUnits, maskContentUnits, mask-type.
func svgMaskGroup(mask *svgMaskElement) *svgMaskElement {
	group := &svgMaskElement{
		start: xml.StartElement{
			Name: xml.Name{Space: mask.start.Name.Space, Local: "g"},
			Attr: []xml.Attr{},
		},
		children: append([]svgMaskPart{}, mask.children...),
	}

	for _, attr := range mask.start.Attr {
		switch strings.ToLower(attr.Name.Local) {
		case "id", "x", "y", "width", "height", "maskunits", "maskcontentunits", "mask-type":
			continue
		}

		group.start.Attr = append(group.start.Attr, attr)
	}

	return group
}

func writeSVGMaskElement(encoder *xml.Encoder, element *svgMaskElement) error {
	if err := encoder.EncodeToken(element.start); err != nil {
		return fmt.Errorf("svg mask: encode start element: %w", err)
	}

	for _, part := range element.children {
		if part.element != nil {
			if err := writeSVGMaskElement(encoder, part.element); err != nil {
				return err
			}

			continue
		}

		if err := encoder.EncodeToken(part.token); err != nil {
			return fmt.Errorf("svg mask: encode token: %w", err)
		}
	}

	if err := encoder.EncodeToken(element.start.End()); err != nil {
		return fmt.Errorf("svg mask: encode end element: %w", err)
	}

	return nil
}

func svgMaskAttribute(element *svgMaskElement, name string) string {
	for _, attr := range element.start.Attr {
		if attr.Name.Space == "" && strings.EqualFold(attr.Name.Local, name) {
			return attr.Value
		}
	}

	return ""
}

func setSVGMaskAttribute(element *xml.StartElement, name, value string) {
	for idx := range element.Attr {
		if element.Attr[idx].Name.Space == "" && strings.EqualFold(element.Attr[idx].Name.Local, name) {
			element.Attr[idx].Value = value

			return
		}
	}

	element.Attr = append(element.Attr, xml.Attr{
		Name:  xml.Name{Space: "", Local: name},
		Value: value,
	})
}

func svgMaskMode(mask *svgMaskElement, requested string) (string, error) {
	requested = strings.ToLower(strings.TrimSpace(requested))
	if requested == "" {
		requested = svgMaskModeMatch
	}

	if requested == svgMaskModeMatch {
		requested = strings.ToLower(strings.TrimSpace(svgMaskProperty(mask, "mask-type")))
		if requested != svgMaskModeAlpha && requested != svgMaskModeLuminance {
			requested = svgMaskModeLuminance
		}
	} else if requested != svgMaskModeAlpha && requested != svgMaskModeLuminance {
		return "", errSVGMaskBadMode
	}

	return requested, nil
}

func svgMaskColorSpace(mask *svgMaskElement) string {
	if strings.EqualFold(strings.TrimSpace(svgMaskProperty(mask, "color-interpolation")), svgMaskLinearRGB) {
		return svgMaskLinearRGB
	}

	return "srgb"
}

// svgMaskProperty reads one presentation property from a mask
// element: the style attribute declaration wins over the plain
// attribute of the same name.
func svgMaskProperty(mask *svgMaskElement, property string) string {
	value := svgMaskAttribute(mask, property)

	for _, declaration := range strings.Split(svgMaskAttribute(mask, ftailStyleName), ";") {
		name, item, ok := strings.Cut(declaration, ":")
		if ok && strings.EqualFold(strings.TrimSpace(name), property) {
			value = strings.TrimSpace(item)
		}
	}

	return value
}

func svgAlphaMaskPNG(source image.Image, mode, colorSpace string) ([]byte, error) {
	bounds := source.Bounds()
	mask := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))

	for pixelY := range bounds.Dy() {
		for pixelX := range bounds.Dx() {
			pixel, ok := color.NRGBAModel.Convert(source.At(bounds.Min.X+pixelX, bounds.Min.Y+pixelY)).(color.NRGBA)
			if !ok {
				return nil, errSVGMaskBadPixel
			}

			mask.SetNRGBA(pixelX, pixelY, color.NRGBA{
				R: svgMaskOpaqueChannel,
				G: svgMaskOpaqueChannel,
				B: svgMaskOpaqueChannel,
				A: svgMaskPixelAlpha(pixel, mode, colorSpace),
			})
		}
	}

	var output bytes.Buffer
	if err := png.Encode(&output, mask); err != nil {
		return nil, fmt.Errorf("svg mask: encode alpha image: %w", err)
	}

	return output.Bytes(), nil
}

// svgMaskPixelAlpha converts one decoded pixel to a mask alpha.
// Alpha mode returns the pixel alpha. Luminance mode returns
// relative luminance (Rec.709 coefficients) times pixel alpha, in
// linear light when colorSpace is linearrgb.
func svgMaskPixelAlpha(pixel color.NRGBA, mode, colorSpace string) uint8 {
	if mode != svgMaskModeLuminance {
		return pixel.A
	}

	red := float64(pixel.R) / svgMaskChannelMax
	green := float64(pixel.G) / svgMaskChannelMax
	blue := float64(pixel.B) / svgMaskChannelMax

	if colorSpace == svgMaskLinearRGB {
		red = svgSrgbToLinear(red)
		green = svgSrgbToLinear(green)
		blue = svgSrgbToLinear(blue)
	}

	luminance := luminanceCoefficientR*red + luminanceCoefficientG*green + luminanceCoefficientB*blue

	return uint8(math.Round(luminance * float64(pixel.A)))
}

func svgSrgbToLinear(value float64) float64 {
	if value <= srgbLinearThreshold {
		return value / srgbLinearDivisor
	}

	return math.Pow((value+srgbEncodeOffset)/srgbEncodeScale, srgbEncodeExponent)
}
