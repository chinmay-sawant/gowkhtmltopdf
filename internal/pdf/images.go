package pdf

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strconv"
)

var (
	errImageNotJPEG         = errors.New("image: not a JPEG")
	errImageNoSOF           = errors.New("image: no SOF marker found")
	errImageBadDims         = errors.New("image: bad JPEG dimensions")
	errImageMalformed       = errors.New("image: malformed JPEG")
	errImageEmptyPNG        = errors.New("image: empty PNG")
	errImageEncodedTooLarge = errors.New("image: encoded body too large")
	errImageDecodedTooLarge = errors.New("image: decoded image too large")
)

const (
	maxEmbeddedImageDimension = 16_384
	maxEmbeddedImagePixels    = 16 * 1024 * 1024
	maxEmbeddedEncodedBytes   = 32 << 20
	maxEmbeddedDecodedBytes   = 128 << 20
	decodedImageBytesPerPixel = 8 // decoder plus RGB/alpha output working set
	interpolateTrue           = 2 // /Interpolate flag value: 0 omit, 1 false, 2 true
)

func validateEmbeddedImage(dataLen, width, height int) error {
	if dataLen > maxEmbeddedEncodedBytes {
		return fmt.Errorf(
			"%w: %d bytes, limit %d",
			errImageEncodedTooLarge,
			dataLen,
			maxEmbeddedEncodedBytes,
		)
	}

	if width <= 0 || height <= 0 || width > maxEmbeddedImageDimension || height > maxEmbeddedImageDimension {
		return fmt.Errorf(
			"%w: dimensions %dx%d exceed %dx%d",
			errImageDecodedTooLarge,
			width,
			height,
			maxEmbeddedImageDimension,
			maxEmbeddedImageDimension,
		)
	}

	pixels := int64(width) * int64(height)
	if pixels > maxEmbeddedImagePixels || pixels*decodedImageBytesPerPixel > maxEmbeddedDecodedBytes {
		return fmt.Errorf("%w: %d pixels exceed budget", errImageDecodedTooLarge, pixels)
	}

	return nil
}

// jpegMarkers is the set of JPEG marker bytes that precede a length field.
func jpegLengthMarkers(buf byte) bool {
	// SOF0-SOF15 (except DHT C4, DAC CC, RST0-D7, TEM 01), SOI D8, EOI D9,
	// SOS DA, DQT DB, DRI DD, DNL DC, DHP DE, EXP DF, APP0-APP15 E0-EF,
	// COM FE, DHT C4, DAC CC - all have a 2-byte length after the marker.
	switch {
	case buf == jpegTEM, buf == jpegSOI, buf == jpegEOI:
		return false
	case buf >= 0xC0 && buf <= 0xFE:
		return true
	}

	return false
}

// isJPEG reports whether data looks like a JPEG stream.
func isJPEG(data []byte) bool {
	return len(data) > 4 && data[0] == 0xFF && data[1] == 0xD8 && data[len(data)-2] == 0xFF && data[len(data)-1] == 0xD9
}

// isSOFMarker reports whether marker byte is a start-of-frame marker that
// carries dimensions (excluding DHT 0xC4, JPG 0xC8 and DAC 0xCC).
func isSOFMarker(marker byte) bool {
	return marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC
}

// isScanMarker reports whether marker is EOI (0xD9) or SOS (0xDA).
func isScanMarker(marker byte) bool {
	return marker == 0xD9 || marker == 0xDA
}

// jpegScan scans JPEG markers once and returns the SOF dimensions and
// component count (1 = gray, 3 = YCbCr). One marker walk serves both the
// /Width//Height//ColorSpace dict and the grayscale desaturation check.
func jpegScan(data []byte) (int, int, int, error) {
	if !isJPEG(data) {
		return 0, 0, 0, errImageNotJPEG
	}

	pos := 2
	for pos+4 <= len(data) {
		if data[pos] != jpegMarkerPrefix {
			pos++

			continue
		}

		marker := data[pos+1]
		if isScanMarker(marker) { // EOI or SOS
			return 0, 0, 0, errImageNoSOF
		}

		if !jpegLengthMarkers(marker) {
			pos += 2

			continue
		}

		if pos+4 > len(data) {
			break
		}

		segLen := int(data[pos+2])<<bitsPerByte | int(data[pos+3])

		if isSOFMarker(marker) {
			if pos+9 > len(data) {
				break
			}

			height := int(data[pos+5])<<bitsPerByte | int(data[pos+6])
			width := int(data[pos+7])<<bitsPerByte | int(data[pos+8])
			components := int(data[pos+9])

			if !validJPEGDims(width, height) {
				return 0, 0, 0, errImageBadDims
			}

			return width, height, components, nil
		}

		pos += uint16Bytes + segLen
	}

	return 0, 0, 0, errImageMalformed
}

// validJPEGDims reports whether the decoded SOF dimensions make sense.
func validJPEGDims(width, height int) bool {
	return width > 0 && height > 0
}

// AddJPEGImage embeds a JPEG as a DCTDecode pass-through XObject and paints
// it into the rect. Errors are returned so the layout can fall back.
func (c *Content) AddJPEGImage(name string, posX, posY, drawW, drawH float64, data []byte) error {
	return c.addJPEGImage(name, posX, posY, drawW, drawH, data, 0)
}

// AddJPEGImageInterpolate is AddJPEGImage with an explicit /Interpolate
// flag: 0 omit, 1 false, 2 true.
func (c *Content) AddJPEGImageInterpolate(
	name string, posX, posY, drawW, drawH float64, data []byte, interpolate uint8,
) error {
	return c.addJPEGImage(name, posX, posY, drawW, drawH, data, interpolate)
}

func (c *Content) addJPEGImage(name string, posX, posY, drawW, drawH float64, data []byte, interpolate uint8) error {
	if len(data) > maxEmbeddedEncodedBytes {
		return fmt.Errorf(
			"%w: %d bytes, limit %d",
			errImageEncodedTooLarge,
			len(data),
			maxEmbeddedEncodedBytes,
		)
	}

	width, height, components, err := jpegScan(data)
	if err != nil {
		return err
	}

	if err := validateEmbeddedImage(len(data), width, height); err != nil {
		return err
	}

	data, components = c.maybeGrayJPEG(data, components)

	grayscale := c.doc != nil && c.doc.grayscale
	key := imageDedupKey{digest: sha256.Sum256(data), grayscale: grayscale, interpolate: interpolate}

	if c.drawDedupedImage(key, name, posX, posY, drawW, drawH) {
		return nil
	}

	csVal := "DeviceRGB"
	if components == 1 {
		csVal = "DeviceGray"
	}

	name = c.uniqueImageName(name)
	ref := c.doc.newObject()
	imageDict := dict{}.add("/Type", "/XObject").
		add("/Subtype", "/Image").
		add("/Width", strconv.Itoa(width)).
		add("/Height", strconv.Itoa(height)).
		add("/ColorSpace", "/"+csVal).
		add("/BitsPerComponent", "8").
		add("/Filter", "/DCTDecode").
		add("/Length", strconv.Itoa(len(data)))

	imageDict = addInterpolateFlag(imageDict, interpolate)

	c.doc.setDict(ref, imageDict.String())
	c.doc.setStream(ref, data)
	res := &imageResource{ref: ref, smaskRef: 0, dedupKey: key, hasKey: true, width: width, height: height}
	c.storeImageResource(name, key, res)
	c.Save()
	c.Transform(drawW, 0, 0, drawH, posX, posY)
	c.buf.WriteString("/")
	c.buf.WriteString(name)
	c.buf.WriteString(" Do\n")
	c.Restore()

	return nil
}

// maybeGrayJPEG desaturates at embed time in grayscale mode: decode, fold
// Rec.601 luma, re-encode as a 1-component gray JPEG. Pass-through stays
// untouched, as does a failed conversion.
func (c *Content) maybeGrayJPEG(data []byte, components int) ([]byte, int) {
	if c.doc != nil && c.doc.grayscale && components > 1 {
		if gray, err := grayJPEG(data); err == nil {
			return gray, 1
		}
	}

	return data, components
}

// addInterpolateFlag adds the /Interpolate entry for a nonzero flag:
// 1 is false, 2 (interpolateTrue) is true, 0 omits the entry.
func addInterpolateFlag(imageDict dict, interpolate uint8) dict {
	if interpolate == 0 {
		return imageDict
	}

	interpVal := "false"

	if interpolate == interpolateTrue {
		interpVal = "true"
	}

	return imageDict.add("/Interpolate", interpVal)
}

// grayJPEG decodes a JPEG and re-encodes it as a grayscale JPEG. The decode
// is a best effort: a malformed stream keeps its original bytes.
func grayJPEG(data []byte) ([]byte, error) {
	if len(data) > maxEmbeddedEncodedBytes {
		return nil, fmt.Errorf(
			"%w: %d bytes, limit %d",
			errImageEncodedTooLarge,
			len(data),
			maxEmbeddedEncodedBytes,
		)
	}

	width, height, _, err := jpegScan(data)
	if err != nil {
		return nil, err
	}

	if err := validateEmbeddedImage(len(data), width, height); err != nil {
		return nil, err
	}

	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("image: decode: %w", err)
	}

	bounds := img.Bounds()
	if err := validateEmbeddedImage(len(data), bounds.Dx(), bounds.Dy()); err != nil {
		return nil, err
	}

	gray := image.NewGray(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))

	for yy := range bounds.Dy() {
		for xx := range bounds.Dx() {
			red, green, blue, _ := img.At(bounds.Min.X+xx, bounds.Min.Y+yy).RGBA()
			gray.SetGray(xx, yy, color.Gray{
				Y: uint8(lumaR*float64(red>>bitsPerByte) + lumaG*float64(green>>bitsPerByte) + lumaB*float64(blue>>bitsPerByte)),
			})
		}
	}

	buf := limitedImageBuffer{Buffer: bytes.Buffer{}, limit: maxEmbeddedEncodedBytes}
	if err := jpeg.Encode(&buf, gray, nil); err != nil {
		return nil, fmt.Errorf("image: encode: %w", err)
	}

	return buf.Bytes(), nil
}

type limitedImageBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedImageBuffer) Write(data []byte) (int, error) {
	if len(data) > b.limit-b.Len() {
		return 0, errImageEncodedTooLarge
	}

	n, err := b.Buffer.Write(data)
	if err != nil {
		return n, fmt.Errorf("buffer write: %w", err)
	}

	return n, nil
}

// AddPNGImage decodes PNG with image/png and embeds as a Flate RGB
// XObject (alpha channel becomes a soft-mask when present).
func (c *Content) AddPNGImage(
	name string,
	posX, posY, drawWidth, drawHeight float64,
	data []byte,
) error {
	return c.addPNGImage(name, posX, posY, drawWidth, drawHeight, data, 0)
}

// AddPNGImageInterpolate is AddPNGImage with an explicit /Interpolate
// flag: 0 omit, 1 false, 2 true.
func (c *Content) AddPNGImageInterpolate(
	name string,
	posX, posY, drawWidth, drawHeight float64,
	data []byte,
	interpolate uint8,
) error {
	return c.addPNGImage(name, posX, posY, drawWidth, drawHeight, data, interpolate)
}

func (c *Content) addPNGImage(
	name string,
	posX, posY, drawWidth, drawHeight float64,
	data []byte,
	interpolate uint8,
) error {
	if len(data) > maxEmbeddedEncodedBytes {
		return fmt.Errorf(
			"%w: %d bytes, limit %d",
			errImageEncodedTooLarge,
			len(data),
			maxEmbeddedEncodedBytes,
		)
	}

	grayscale := c.doc != nil && c.doc.grayscale
	key := imageDedupKey{digest: sha256.Sum256(data), grayscale: grayscale, interpolate: interpolate}

	if c.drawDedupedImage(key, name, posX, posY, drawWidth, drawHeight) ||
		c.drawSharedPNGImage(key, name, posX, posY, drawWidth, drawHeight, interpolate) {
		return nil
	}

	img, bounds, err := decodePNGImage(data)
	if err != nil {
		return err
	}

	width, height := bounds.Dx(), bounds.Dy()
	rgba, hasAlpha := renderImagePixels(img, bounds, grayscale)

	var mask []byte // 8-bit alpha, 0 = transparent

	if hasAlpha {
		mask = renderAlphaMask(img, bounds)
	}

	name = c.uniqueImageName(name)
	res, encoded := c.emitPNGXObject(width, height, rgba, mask, hasAlpha, interpolate, key)

	if c.doc != nil && c.doc.sharedImages != nil {
		c.doc.sharedImages.storePNG(key, c.doc.useCompression, encoded)
	}

	c.storeImageResource(name, key, res)
	c.drawImageResource(name, posX, posY, drawWidth, drawHeight)

	return nil
}

func (c *Content) drawSharedPNGImage(
	key imageDedupKey,
	name string,
	posX, posY, drawWidth, drawHeight float64,
	interpolate uint8,
) bool {
	if c.doc == nil || c.doc.sharedImages == nil {
		return false
	}

	entry, ok := c.doc.sharedImages.loadPNG(key, c.doc.useCompression)
	if !ok {
		return false
	}

	name = c.uniqueImageName(name)
	res := c.emitPreencodedPNGXObject(entry, interpolate, key)
	c.storeImageResource(name, key, res)
	c.drawImageResource(name, posX, posY, drawWidth, drawHeight)

	return true
}

// decodePNGImage decodes and validates one PNG within the embedded-image
// budgets. The config dimensions and the decoded bounds are both checked
// against the same limits, config first so oversized images fail before
// the full decode.
func decodePNGImage(data []byte) (image.Image, image.Rectangle, error) {
	if len(data) > maxEmbeddedEncodedBytes {
		return nil, image.Rectangle{}, fmt.Errorf(
			"%w: %d bytes, limit %d",
			errImageEncodedTooLarge,
			len(data),
			maxEmbeddedEncodedBytes,
		)
	}

	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, image.Rectangle{}, fmt.Errorf("image: config: %w", err)
	}

	if err := validateEmbeddedImage(len(data), cfg.Width, cfg.Height); err != nil {
		return nil, image.Rectangle{}, err
	}

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, image.Rectangle{}, fmt.Errorf("image: %w", err)
	}

	bounds := img.Bounds()

	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, image.Rectangle{}, errImageEmptyPNG
	}

	if err := validateEmbeddedImage(len(data), width, height); err != nil {
		return nil, image.Rectangle{}, err
	}

	return img, bounds, nil
}

func (c *Content) storeImageResource(name string, key imageDedupKey, res *imageResource) {
	if c.imageRefs == nil {
		c.imageRefs = map[string]*imageResource{}
	}

	if c.imageUses == nil {
		c.imageUses = map[string]string{}
	}

	if c.imageDedup == nil {
		c.imageDedup = map[imageDedupKey]*imageResource{}
	}

	c.imageRefs[name] = res
	c.imageUses[name] = res.ref.String()
	c.imageDedup[key] = res

	if c.doc != nil {
		if c.doc.imageDedup == nil {
			c.doc.imageDedup = map[imageDedupKey]*imageResource{}
		}

		c.doc.imageDedup[key] = res
	}
}

// drawDedupedImage registers name as an alias of an already-embedded
// image resource and paints it when key matches a deduplicated embed.
// It reports whether the image was deduplicated (and painted).
func (c *Content) drawDedupedImage(
	key imageDedupKey, name string, posX, posY, drawWidth, drawHeight float64,
) bool {
	resource, found := c.imageDedup[key]
	if !found && c.doc != nil && c.doc.imageDedup != nil {
		resource, found = c.doc.imageDedup[key]
	}

	if !found {
		return false
	}

	name = c.uniqueImageName(name)
	c.storeImageResource(name, key, resource)
	c.drawImageResource(name, posX, posY, drawWidth, drawHeight)

	return true
}

func (c *Content) drawImageResource(name string, posX, posY, drawWidth, drawHeight float64) {
	c.Save()
	c.Transform(drawWidth, 0, 0, drawHeight, posX, posY)
	c.buf.WriteString("/")
	c.buf.WriteString(name)
	c.buf.WriteString(" Do\n")
	c.Restore()
}

// emitPNGXObject builds the Flate RGB XObject (plus alpha soft-mask) and
// returns its resource entry alongside the compressed payload for optional
// cross-chunk sharing.
func (c *Content) emitPNGXObject(
	width, height int,
	rgba, mask []byte,
	hasAlpha bool,
	interpolate uint8,
	key imageDedupKey,
) (*imageResource, cachedPNGXObject) {
	raw := rgba
	compressed := c.doc.useCompression

	if compressed {
		raw = flateBytes(raw)
	}

	var mVal []byte
	if hasAlpha {
		mVal = flateBytes(mask)
	}

	entry := cachedPNGXObject{
		width:      width,
		height:     height,
		rgb:        raw,
		mask:       mVal,
		hasAlpha:   hasAlpha,
		compressed: compressed,
	}

	return c.emitPreencodedPNGXObject(entry, interpolate, key), entry
}

func (c *Content) emitPreencodedPNGXObject(
	entry cachedPNGXObject,
	interpolate uint8,
	key imageDedupKey,
) *imageResource {
	dct := dict{}.add("/Type", "/XObject").
		add("/Subtype", "/Image").
		add("/Width", strconv.Itoa(entry.width)).
		add("/Height", strconv.Itoa(entry.height)).
		add("/ColorSpace", "/DeviceRGB").
		add("/BitsPerComponent", "8")

	dct = addInterpolateFlag(dct, interpolate)

	if entry.compressed {
		dct = dct.add("/Filter", "/FlateDecode")
	}

	var maskRef objRef

	if entry.hasAlpha {
		maskRef = c.doc.newObject()
		c.doc.setDict(maskRef, dict{}.add("/Type", "/XObject").
			add("/Subtype", "/Image").
			add("/Width", strconv.Itoa(entry.width)).
			add("/Height", strconv.Itoa(entry.height)).
			add("/ColorSpace", "/DeviceGray").
			add("/BitsPerComponent", "8").
			add("/Filter", "/FlateDecode").
			add("/Length", strconv.Itoa(len(entry.mask))).String())
		c.doc.setStream(maskRef, entry.mask)
		dct = dct.add("/SMask", maskRef.String())
	}

	dct = dct.add("/Length", strconv.Itoa(len(entry.rgb)))
	ref := c.doc.newObject()
	c.doc.setDict(ref, dct.String())
	c.doc.setStream(ref, entry.rgb)

	return &imageResource{
		ref:      ref,
		smaskRef: maskRef,
		dedupKey: key,
		hasKey:   true,
		width:    entry.width,
		height:   entry.height,
	}
}

// storeRGBAPixel folds one premultiplied 16-bit sample tuple into the RGB
// output buffer, applying the grayscale luma fold when requested. Sharing
// this math keeps the concrete fast paths bit-exact with the generic At path.
func storeRGBAPixel(out []byte, off int, red, green, blue uint32, grayscale bool) {
	if grayscale {
		v := byte(lumaR*float64(red>>bitsPerByte) + lumaG*float64(green>>bitsPerByte) + lumaB*float64(blue>>bitsPerByte))
		out[off], out[off+1], out[off+2] = v, v, v

		return
	}

	out[off] = byte(red >> bitsPerByte)
	out[off+1] = byte(green >> bitsPerByte)
	out[off+2] = byte(blue >> bitsPerByte)
}

// renderImagePixels folds the image into an RGB byte slice, returning
// whether any pixel has alpha below fully opaque. The decoded slice types
// (opaque PNGs decode to *image.RGBA, alpha PNGs to *image.NRGBA) bypass the
// boxed color.Color interface; every other image type uses the generic At
// path with identical conversion math.
func renderImagePixels(img image.Image, bounds image.Rectangle, grayscale bool) ([]byte, bool) {
	width, height := bounds.Dx(), bounds.Dy()
	rgba := make([]byte, width*height*rgbChannels)

	switch src := img.(type) {
	case *image.RGBA:
		return rgba, renderRGBAPixels(src, bounds, rgba, grayscale)
	case *image.NRGBA:
		return rgba, renderNRGBAPixels(src, bounds, rgba, grayscale)
	default:
		return rgba, renderGenericPixels(img, bounds, rgba, grayscale)
	}
}

// renderRGBAPixels folds an *image.RGBA into rgba, returning whether any pixel
// has alpha below fully opaque.
func renderRGBAPixels(src *image.RGBA, bounds image.Rectangle, rgba []byte, grayscale bool) bool {
	width, height := bounds.Dx(), bounds.Dy()
	hasAlpha := false

	for yy := range height {
		for xx := range width {
			red, green, blue, alpha := src.RGBAAt(bounds.Min.X+xx, bounds.Min.Y+yy).RGBA()
			storeStraightPixel(rgba, (yy*width+xx)*rgbChannels, red, green, blue, alpha, grayscale)

			if alpha < maxUint16Val {
				hasAlpha = true
			}
		}
	}

	return hasAlpha
}

// storeStraightPixel stores a color read through RGBA(), which is multiplied
// by its alpha. A PDF soft mask applies the alpha itself, so the color is
// divided back out.
func storeStraightPixel(rgba []byte, off int, red, green, blue, alpha uint32, grayscale bool) {
	if alpha > 0 && alpha < maxUint16Val {
		red = red * maxUint16Val / alpha
		green = green * maxUint16Val / alpha
		blue = blue * maxUint16Val / alpha
	}

	storeRGBAPixel(rgba, off, red, green, blue, grayscale)
}

// renderNRGBAPixels folds an *image.NRGBA into rgba, returning whether any
// pixel has alpha below fully opaque.
func renderNRGBAPixels(src *image.NRGBA, bounds image.Rectangle, rgba []byte, grayscale bool) bool {
	width, height := bounds.Dx(), bounds.Dy()
	hasAlpha := false

	for yy := range height {
		for xx := range width {
			red, green, blue, alpha := src.NRGBAAt(bounds.Min.X+xx, bounds.Min.Y+yy).RGBA()
			storeStraightPixel(rgba, (yy*width+xx)*rgbChannels, red, green, blue, alpha, grayscale)

			if alpha < maxUint16Val {
				hasAlpha = true
			}
		}
	}

	return hasAlpha
}

// renderGenericPixels folds any image.Image into rgba through the boxed
// color.Color interface, returning whether any pixel has alpha below fully
// opaque.
func renderGenericPixels(img image.Image, bounds image.Rectangle, rgba []byte, grayscale bool) bool {
	width, height := bounds.Dx(), bounds.Dy()
	hasAlpha := false

	for yy := range height {
		for xx := range width {
			red, green, blue, alpha := img.At(bounds.Min.X+xx, bounds.Min.Y+yy).RGBA()
			storeStraightPixel(rgba, (yy*width+xx)*rgbChannels, red, green, blue, alpha, grayscale)

			if alpha < maxUint16Val {
				hasAlpha = true
			}
		}
	}

	return hasAlpha
}

// renderAlphaMask extracts an 8-bit alpha mask (0 = transparent). The same
// concrete fast paths as renderImagePixels apply.
func renderAlphaMask(img image.Image, bounds image.Rectangle) []byte {
	width, height := bounds.Dx(), bounds.Dy()
	mask := make([]byte, width*height)

	switch src := img.(type) {
	case *image.RGBA:
		for yy := range height {
			for xx := range width {
				_, _, _, alpha := src.RGBAAt(bounds.Min.X+xx, bounds.Min.Y+yy).RGBA()
				mask[yy*width+xx] = byte(alpha >> bitsPerByte)
			}
		}
	case *image.NRGBA:
		for yy := range height {
			for xx := range width {
				_, _, _, alpha := src.NRGBAAt(bounds.Min.X+xx, bounds.Min.Y+yy).RGBA()
				mask[yy*width+xx] = byte(alpha >> bitsPerByte)
			}
		}
	default:
		for yy := range height {
			for xx := range width {
				_, _, _, alpha := img.At(bounds.Min.X+xx, bounds.Min.Y+yy).RGBA()
				mask[yy*width+xx] = byte(alpha >> bitsPerByte)
			}
		}
	}

	return mask
}

// uniqueImageName returns a page-local resource name that has not already
// been registered on this content stream. Header/footer bands and body paint
// can each start at I0; silently reusing that name makes the second image
// replace the first image in /Resources while both operators still say /I0.
// Suffixing the requested name keeps existing callers source-compatible while
// making the emitted operator and resource dictionary agree.
func (c *Content) uniqueImageName(name string) string {
	if name == "" {
		name = "I0"
	}

	if _, exists := c.imageRefs[name]; !exists {
		return name
	}

	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s_%d", name, i)
		if _, exists := c.imageRefs[candidate]; !exists {
			return candidate
		}
	}
}
