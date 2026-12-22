package pdf

import (
	"compress/zlib"
	"fmt"
	"math/bits"
	"sort"
	"strings"
	"sync"
)

// fontUnionKey identifies one logical font subset across pages or imported
// sub-documents, independent of the local /Fn resource name a chunk picked.
type fontUnionKey struct {
	fingerprint [32]byte
	baseName    string
	type0       bool
}

func makeFontUnionKey(face *Font, name string) fontUnionKey {
	face.ensureParsed()

	baseName := face.PostScriptName
	if baseName == "" {
		baseName = fallbackFontName
	}

	return fontUnionKey{
		fingerprint: face.fingerprint,
		baseName:    baseName,
		type0:       strings.HasSuffix(name, "_u"),
	}
}

func trailingZeros64(x uint64) int {
	return bits.TrailingZeros64(x)
}

type cachedPNGXObject struct {
	width      int
	height     int
	rgb        []byte
	mask       []byte
	hasAlpha   bool
	compressed bool
}

type sharedPNGKey struct {
	key        imageDedupKey
	compressed bool
}

// SharedImageCache lets concurrent chunk sub-documents reuse decoded and
// flate-compressed PNG XObject payloads instead of re-decoding identical
// gradients, shadows, or logos on every chunk.
type SharedImageCache struct {
	pngs sync.Map
}

// NewSharedImageCache creates an empty cross-chunk image cache.
func NewSharedImageCache() *SharedImageCache {
	return &SharedImageCache{} //nolint:exhaustruct // sync.Map starts ready at zero value
}

// SetSharedImageCache attaches a cross-chunk image cache to d.
func (d *Document) SetSharedImageCache(cache *SharedImageCache) {
	d.sharedImages = cache
}

func (c *SharedImageCache) loadPNG(key imageDedupKey, compressed bool) (cachedPNGXObject, bool) {
	var zero cachedPNGXObject
	if c == nil {
		return zero, false
	}

	rawVal, found := c.pngs.Load(sharedPNGKey{key: key, compressed: compressed})
	if !found {
		return zero, false
	}

	entry, typed := rawVal.(cachedPNGXObject)

	return entry, typed
}

func (c *SharedImageCache) storePNG(key imageDedupKey, compressed bool, entry cachedPNGXObject) {
	if c == nil {
		return
	}

	c.pngs.LoadOrStore(sharedPNGKey{key: key, compressed: compressed}, entry)
}

const (
	retainedChunkFlateCap = 12
	latin1RuneInitCap     = 64
	bitsPerUint64         = 64
)

//nolint:gochecknoglobals // bounded process-lifetime compressor pool to avoid per-run zlib allocations
var retainedChunkFlate = make(chan *FlateCompressor, retainedChunkFlateCap)

// FlateCompressor holds a reusable zlib writer for worker-local precompression
// of chunk page streams before merging into the main Document.
type FlateCompressor struct {
	state flateState
}

// AcquireFlateCompressor returns a pooled FlateCompressor or allocates one.
func AcquireFlateCompressor() *FlateCompressor {
	select {
	case comp := <-retainedChunkFlate:
		return comp
	default:
		return NewFlateCompressor()
	}
}

// Release returns the compressor to the retained pool when its buffer is small.
func (fc *FlateCompressor) Release() {
	if fc == nil || fc.state.buf.Cap() > maxRetainedFlateBufferSize {
		return
	}

	select {
	case retainedChunkFlate <- fc:
	default:
	}
}

// NewFlateCompressor creates a reusable zlib compressor at the PDF flate level.
func NewFlateCompressor() *FlateCompressor {
	comp := &FlateCompressor{} //nolint:exhaustruct // state initialized on next line
	comp.state.zw, _ = zlib.NewWriterLevel(&comp.state.buf, pdfFlateLevel)

	return comp
}

// Compress compresses raw with zlib and returns an owned slice.
func (fc *FlateCompressor) Compress(raw []byte) []byte {
	return fc.state.compress(raw)
}

// PrecompressPages compresses every page content stream in d using comp (or a
// fresh compressor when comp is nil) and releases the raw uncompressed buffers
// immediately. Callers must only precompress pages that will not receive
// further content-stream draws (for example headers/footers).
func (d *Document) PrecompressPages(comp *FlateCompressor) {
	if !d.useCompression {
		return
	}

	if comp == nil {
		comp = NewFlateCompressor()
	}

	for _, page := range d.pages {
		if page.precompressed != nil || page.content == nil {
			continue
		}

		page.precompressed = comp.Compress(page.content.Bytes())
		page.content.releaseBuffer()
	}
}

// ImportSubDocument appends all pages, font rune unions, images, transparency
// group forms, and soft masks from src into d in order. Content streams only
// reference resource names (/F1, /Im0, /Fm0), never raw indirect object IDs,
// so only page/form resource dictionaries need ref remapping.
func (d *Document) ImportSubDocument(src *Document) error {
	if d.finalized {
		return errPDFFinalized
	}

	if src == nil || len(src.pages) == 0 {
		return nil
	}

	refMap := make(map[objRef]objRef)

	d.importFontRunes(src)
	d.importGlyphText(src)
	d.importSoftMasks(src, refMap)
	d.importAllImages(src, refMap)
	d.importPendingForms(src, refMap)
	d.importPages(src, refMap)

	return nil
}

func (d *Document) importSoftMasks(src *Document, refMap map[objRef]objRef) {
	for i := range src.pendingSoftMasks {
		mask := src.pendingSoftMasks[i]
		newForm := d.newObject()
		newImg := d.newObject()
		newGray := d.newObject()
		refMap[mask.formRef] = newForm
		refMap[mask.imageRef] = newImg
		refMap[mask.grayRef] = newGray
		mask.formRef = newForm
		mask.imageRef = newImg
		mask.grayRef = newGray
		d.pendingSoftMasks = append(d.pendingSoftMasks, mask)
	}
}

func (d *Document) importAllImages(src *Document, refMap map[objRef]objRef) {
	for _, page := range src.pages {
		d.importContentImages(src, page.content, refMap)
	}

	for i := range src.pendingForms {
		d.importContentImages(src, src.pendingForms[i].content, refMap)
	}
}

func (d *Document) importPendingForms(src *Document, refMap map[objRef]objRef) {
	for i := range src.pendingForms {
		form := src.pendingForms[i]
		newRef := d.newObject()
		refMap[form.ref] = newRef
		form.ref = newRef
		form.content.doc = d
		remapContentRefs(form.content, refMap)
		d.pendingForms = append(d.pendingForms, form)
	}
}

func (d *Document) importPages(src *Document, refMap map[objRef]objRef) {
	pageMap := make(map[*Page]*Page, len(src.pages))

	for _, srcPage := range src.pages {
		page := &Page{ //nolint:exhaustruct // remaining fields stay zero
			doc:           d,
			ref:           d.newObject(),
			contentRef:    d.newObject(),
			index:         len(d.pages),
			width:         srcPage.width,
			height:        srcPage.height,
			content:       srcPage.content,
			precompressed: srcPage.precompressed,
			annots:        srcPage.annots,
		}
		page.content.doc = d
		remapContentRefs(page.content, refMap)

		for i := range page.annots {
			page.annots[i].annotRef = 0
		}

		pageMap[srcPage] = page
		d.pages = append(d.pages, page)
	}

	for _, srcPage := range src.pages {
		dstPage := pageMap[srcPage]
		for i := range dstPage.annots {
			if dstPage.annots[i].destPage != nil {
				if mapped, ok := pageMap[dstPage.annots[i].destPage]; ok {
					dstPage.annots[i].destPage = mapped
				}
			}
		}
	}
}

func (d *Document) mergeFaceRunes(face *Font, name string, latinBits *[4]uint64, extra map[rune]struct{}) {
	if face == nil {
		return
	}

	key := makeFontUnionKey(face, name)

	if latinBits != nil {
		if d.faceLatin1 == nil {
			d.faceLatin1 = make(map[fontUnionKey]*[4]uint64)
		}

		dstBits := d.faceLatin1[key]
		if dstBits == nil {
			dstBits = new([4]uint64)
			d.faceLatin1[key] = dstBits
		}

		dstBits[0] |= latinBits[0]
		dstBits[1] |= latinBits[1]
		dstBits[2] |= latinBits[2]
		dstBits[3] |= latinBits[3]
	}

	if len(extra) > 0 {
		if d.faceRuneSet == nil {
			d.faceRuneSet = make(map[fontUnionKey]map[rune]struct{})
		}

		dstSet := d.faceRuneSet[key]
		if dstSet == nil {
			dstSet = make(map[rune]struct{}, len(extra))
			d.faceRuneSet[key] = dstSet
		}

		for rVal := range extra {
			dstSet[rVal] = struct{}{}
		}
	}
}

func (d *Document) importFontRunes(src *Document) {
	seen := make(map[string]struct{}, len(src.fontLatin1)+len(src.fontRuneSet))
	for name, latinBits := range src.fontLatin1 {
		seen[name] = struct{}{}

		d.mergeFaceRunes(src.resolveFontFace(name), name, latinBits, src.fontRuneSet[name])
	}

	for name, extra := range src.fontRuneSet {
		if _, ok := seen[name]; ok {
			continue
		}

		d.mergeFaceRunes(src.resolveFontFace(name), name, nil, extra)
	}
}

func (d *Document) importContentImages(src *Document, content *Content, refMap map[objRef]objRef) {
	if content == nil || len(content.imageRefs) == 0 {
		return
	}

	for _, name := range sortedStringKeys(content.imageRefs) {
		res := content.imageRefs[name]
		if res == nil || res.ref == 0 {
			continue
		}

		if _, done := refMap[res.ref]; done {
			continue
		}

		d.importOneImage(src, res, refMap)
	}
}

func (d *Document) importOneImage(src *Document, res *imageResource, refMap map[objRef]objRef) {
	if res.hasKey && d.imageDedup != nil {
		if existing, ok := d.imageDedup[res.dedupKey]; ok && existing != nil {
			refMap[res.ref] = existing.ref

			return
		}
	}

	srcIdx := int(res.ref) - 1
	if srcIdx < 0 || srcIdx >= len(src.objects) {
		return
	}

	srcObj := src.objects[srcIdx]
	newDict, newMaskRef := d.importImageSMask(src, srcObj.dict, res.smaskRef, refMap)

	newRef := d.newObject()
	d.setDict(newRef, newDict)

	if srcObj.hasStream {
		d.setStream(newRef, srcObj.stream)
	}

	refMap[res.ref] = newRef

	if res.hasKey {
		if d.imageDedup == nil {
			d.imageDedup = make(map[imageDedupKey]*imageResource)
		}

		d.imageDedup[res.dedupKey] = &imageResource{
			ref:      newRef,
			smaskRef: newMaskRef,
			dedupKey: res.dedupKey,
			hasKey:   true,
			width:    res.width,
			height:   res.height,
		}
	}
}

func (d *Document) importImageSMask(
	src *Document,
	dictText string,
	smaskRef objRef,
	refMap map[objRef]objRef,
) (string, objRef) {
	if smaskRef == 0 {
		return dictText, 0
	}

	maskIdx := int(smaskRef) - 1
	if maskIdx < 0 || maskIdx >= len(src.objects) {
		return dictText, 0
	}

	maskObj := src.objects[maskIdx]
	newMaskRef := d.newObject()
	d.setDict(newMaskRef, maskObj.dict)

	if maskObj.hasStream {
		d.setStream(newMaskRef, maskObj.stream)
	}

	updated := strings.Replace(dictText, "/SMask "+smaskRef.String(), "/SMask "+newMaskRef.String(), 1)
	refMap[smaskRef] = newMaskRef

	return updated, newMaskRef
}

func remapContentRefs(content *Content, refMap map[objRef]objRef) {
	if content == nil || len(refMap) == 0 {
		return
	}

	remapImageRefs(content, refMap)

	for name, oldRef := range content.softMasks {
		if mapped, found := refMap[oldRef]; found {
			content.softMasks[name] = mapped
		}
	}
}

func remapImageRefs(content *Content, refMap map[objRef]objRef) {
	for name, res := range content.imageRefs {
		if res == nil {
			continue
		}

		if mapped, ok := refMap[res.ref]; ok {
			res.ref = mapped

			if content.imageUses != nil {
				content.imageUses[name] = mapped.String()
			}
		}
	}

	for name, rawRef := range content.imageUses {
		if oldRef, ok := parseRef(rawRef); ok {
			if mapped, found := refMap[oldRef]; found {
				content.imageUses[name] = mapped.String()
			}
		}
	}
}

func collectSortedRunes(latinBits *[4]uint64, extra map[rune]struct{}) []rune {
	runes := make([]rune, 0, len(extra)+latin1RuneInitCap)

	if latinBits != nil {
		for wordIdx, word := range latinBits {
			for word != 0 {
				tz := trailingZeros64(word)
				runes = append(runes, rune(wordIdx*bitsPerUint64+tz))
				word &= word - 1
			}
		}
	}

	for rVal := range extra {
		if rVal >= 0 && rVal <= maxLatin1Code && latinBits != nil {
			continue
		}

		runes = append(runes, rVal)
	}

	if len(extra) > 0 {
		sort.Slice(runes, func(i, j int) bool { return runes[i] < runes[j] })
	}

	return runes
}

// buildFaceRunes materializes face-level rune unions merged by ImportSubDocument
// alongside any direct document-level runes for the same font face.
func (d *Document) buildFaceRunes() {
	if len(d.faceLatin1) == 0 && len(d.faceRuneSet) == 0 {
		return
	}

	for name, latinBits := range d.fontLatin1 {
		d.mergeFaceRunes(d.fontFaces[name], name, latinBits, nil)
	}

	for name, extra := range d.fontRuneSet {
		d.mergeFaceRunes(d.fontFaces[name], name, nil, extra)
	}

	keys := make(map[fontUnionKey]struct{}, len(d.faceLatin1)+len(d.faceRuneSet))
	for faceKey := range d.faceLatin1 {
		keys[faceKey] = struct{}{}
	}

	for faceKey := range d.faceRuneSet {
		keys[faceKey] = struct{}{}
	}

	d.faceRunes = make(map[fontUnionKey][]rune, len(keys))
	d.faceKeys = make(map[fontUnionKey]string, len(keys))
	d.faceType0 = make(map[fontUnionKey]bool, len(keys))

	for faceKey := range keys {
		runes := collectSortedRunes(d.faceLatin1[faceKey], d.faceRuneSet[faceKey])
		d.faceRunes[faceKey] = runes

		type0 := needsType0(runes)
		d.faceType0[faceKey] = type0

		mode := 0
		if type0 {
			mode = 1
		}

		d.faceKeys[faceKey] = fmt.Sprintf("v%d|%x|%s|%s", mode, faceKey.fingerprint, faceKey.baseName, runesKey(runes))
	}
}

func (d *Document) fontRunesFor(name string, face *Font) []rune {
	if d == nil {
		return nil
	}

	if len(d.faceRunes) > 0 && face != nil {
		if runes, ok := d.faceRunes[makeFontUnionKey(face, name)]; ok {
			return runes
		}
	}

	return d.fontRunes[name]
}
