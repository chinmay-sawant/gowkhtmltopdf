package pdf

import (
	"bytes"
	"strconv"
)

// SoftMask is a pre-composited CSS mask raster: sampled alpha values
// (0 transparent, 255 opaque) in row-major order, top row first, one
// DeviceGray byte per pixel. The layout layer builds it with
// maskSampleAlpha + composeMaskAlphas (internal/layout/mask_props.go),
// so luminance and mask-composite folding are already applied here;
// the PDF writer only embeds the result.
//
// BBox is the placement rectangle [x0 y0 x1 y1] in the same user
// space as the transparency group form. The zero value places the
// raster over the group bbox passed to
// EndTransparencyGroupWithSoftMask.
type SoftMask struct {
	Gray   []byte
	Width  int
	Height int
	BBox   [4]float64
}

// pendingSoftMask is one buffered soft-mask group form. Its reference
// is written into an ExtGState /SMask entry at paint time; the form,
// its white carrier image, and the DeviceGray alpha image are
// materialized at finalize (finalizeSoftMasks, called from
// finalizeForms) alongside the transparency-group forms.
type pendingSoftMask struct {
	formRef  objRef // /G form XObject referenced by the ExtGState
	imageRef objRef // white DeviceRGB carrier image painted by the form
	grayRef  objRef // DeviceGray image holding the sampled alphas
	gray     []byte
	width    int
	height   int
	bbox     [4]float64 // placement rectangle [x0 y0 x1 y1]
}

// EndTransparencyGroupWithSoftMask is EndTransparencyGroup plus a
// CSS soft mask on the composited form: the form Do is wrapped in
// q /<sm> gs ... Q where /<sm> is an ExtGState entry
// << /S /Alpha /G <formref> >> (see extGState). A nil or malformed
// mask falls back to the plain group end, so the unmasked path
// allocates nothing and emits byte-identical output.
func (c *Content) EndTransparencyGroupWithSoftMask(group *Content, blendMode string, bbox [4]float64, mask *SoftMask) error {
	if !mask.valid() {
		return c.EndTransparencyGroup(group, blendMode, bbox)
	}

	if c == nil || group == nil {
		return nil
	}

	if c.doc == nil {
		return errContentNoDocument
	}

	place := mask.BBox
	if place == [4]float64{} {
		place = bbox
	}

	if place[2] <= place[0] || place[3] <= place[1] {
		place = bbox
	}

	pending := pendingSoftMask{ //nolint:exhaustruct // refs allocated below
		gray:   mask.Gray,
		width:  mask.Width,
		height: mask.Height,
		bbox:   place,
	}
	pending.formRef = c.doc.newObject()
	pending.imageRef = c.doc.newObject()
	pending.grayRef = c.doc.newObject()
	c.doc.pendingSoftMasks = append(c.doc.pendingSoftMasks, pending)

	name := c.registerSoftMask(pending.formRef)

	return c.endTransparencyGroup(group, blendMode, bbox, name)
}

// valid reports whether mask carries a complete raster.
func (m *SoftMask) valid() bool {
	return m != nil && m.Width > 0 && m.Height > 0 && len(m.Gray) >= m.Width*m.Height
}

// registerSoftMask records the /G form reference under a fresh sm
// resource name. The registry map is allocated lazily here, on the
// first masked group of this content stream only.
func (c *Content) registerSoftMask(ref objRef) string {
	if c.softMasks == nil {
		c.softMasks = map[string]objRef{}
	}

	name := "sm" + strconv.Itoa(c.softMaskSeq)
	c.softMaskSeq++
	c.softMasks[name] = ref

	return name
}

// finalizeSoftMasks materializes every buffered soft-mask form from
// EndTransparencyGroupWithSoftMask. The /G form paints one white
// DeviceRGB image stretched over the placement rectangle; that
// image carries the DeviceGray sampled-alpha raster as its own
// /SMask, so the form group's per-pixel alpha equals the sampled
// mask alpha and the ExtGState /S /Alpha entry reads it directly.
// Both images are FlateDecode regardless of document compression,
// matching the PNG alpha-mask path in images.go: a raw alpha raster
// can legitimately contain the bytes "endstream".
func (d *Document) finalizeSoftMasks() error {
	for idx := range d.pendingSoftMasks {
		pending := &d.pendingSoftMasks[idx]

		grayRaw := flateBytes(pending.gray[:pending.width*pending.height])
		d.setDict(pending.grayRef, dict{}.add("/Type", "/XObject").
			add("/Subtype", "/Image").
			add("/Width", strconv.Itoa(pending.width)).
			add("/Height", strconv.Itoa(pending.height)).
			add("/ColorSpace", "/DeviceGray").
			add("/BitsPerComponent", "8").
			add("/Filter", "/FlateDecode").
			add("/Length", strconv.Itoa(len(grayRaw))).String())
		d.setStream(pending.grayRef, grayRaw)

		whiteRaw := flateBytes(bytes.Repeat([]byte{0xFF}, pending.width*pending.height*3))
		d.setDict(pending.imageRef, dict{}.add("/Type", "/XObject").
			add("/Subtype", "/Image").
			add("/Width", strconv.Itoa(pending.width)).
			add("/Height", strconv.Itoa(pending.height)).
			add("/ColorSpace", "/DeviceRGB").
			add("/BitsPerComponent", "8").
			add("/SMask", pending.grayRef.String()).
			add("/Filter", "/FlateDecode").
			add("/Length", strconv.Itoa(len(whiteRaw))).String())
		d.setStream(pending.imageRef, whiteRaw)

		raw := softMaskFormStream(pending)
		formDict := dict{}.add("/Type", "/XObject").
			add("/Subtype", "/Form").
			add("/FormType", "1").
			add("/BBox", formBBox(pending.bbox)).
			add("/Group", "<< /S /Transparency /CS /DeviceGray >>").
			add("/Resources", "<< /XObject << /Im0 "+pending.imageRef.String()+" >> >>")

		if d.useCompression {
			raw = flateBytes(raw)
			formDict = formDict.add("/Filter", "/FlateDecode")
		}

		formDict = formDict.add("/Length", strconv.Itoa(len(raw)))
		d.setDict(pending.formRef, formDict.String())
		d.setStream(pending.formRef, raw)
	}

	d.pendingSoftMasks = nil

	return nil
}

// softMaskFormStream builds the /G form content: the white carrier
// image stretched over the placement rectangle.
func softMaskFormStream(pending *pendingSoftMask) []byte {
	width := pending.bbox[2] - pending.bbox[0]
	height := pending.bbox[3] - pending.bbox[1]

	var buf bytes.Buffer
	buf.WriteString("q\n")
	buf.WriteString(num(width))
	buf.WriteString(" 0 0 ")
	buf.WriteString(num(height))
	buf.WriteString(" ")
	buf.WriteString(num(pending.bbox[0]))
	buf.WriteString(" ")
	buf.WriteString(num(pending.bbox[1]))
	buf.WriteString(" cm\n/Im0 Do\nQ\n")

	return buf.Bytes()
}
