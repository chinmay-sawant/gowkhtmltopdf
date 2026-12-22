package gowkhtmltopdf

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// gsubVert is a GSUB table whose vert feature replaces glyphs[i] with
// forms[i]. glyphs must be in increasing order.
func gsubVert(glyphs, forms []uint16) []byte {
	words := func(values ...uint16) []byte {
		var out []byte
		for _, v := range values {
			out = binary.BigEndian.AppendUint16(out, v)
		}

		return out
	}

	// Header, an empty script list, one feature and one single-substitution
	// lookup.
	out := words(1, 0, 10, 12, 26)
	out = append(out, words(0)...)
	out = append(append(out, words(1)...), "vert"...)
	out = append(out, words(8, 0, 1, 0)...)
	out = append(out, words(1, 4, 1, 0, 1, 8)...)
	out = append(out, words(2, uint16(6+2*len(forms)), uint16(len(forms)))...) //nolint:gosec // tiny synthetic table
	out = append(out, words(forms...)...)
	out = append(out, words(1, uint16(len(glyphs)))...) //nolint:gosec // tiny synthetic table

	return append(out, words(glyphs...)...)
}

// withTable returns the sfnt data with table in place of its tag table.
func withTable(data []byte, tag string, table []byte) []byte {
	be := binary.BigEndian
	count := int(be.Uint16(data[4:6]))
	out := slices.Clone(data)

	for len(out)%4 != 0 {
		out = append(out, 0)
	}

	for i := range count {
		rec := out[12+16*i : 28+16*i]
		if string(rec[0:4]) == tag {
			be.PutUint32(rec[8:12], uint32(len(out)))    //nolint:gosec // tiny synthetic table
			be.PutUint32(rec[12:16], uint32(len(table))) //nolint:gosec // tiny synthetic table

			return append(out, table...)
		}
	}

	return nil
}

// vertFontDir writes the Hangul test face with a vert feature drawing 。 as
// the syllable 한, a form that cannot be mistaken for the stop.
func vertFontDir(t *testing.T) (string, *pdf.Font) {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "fonts", "NotoSansKR-HangulSubset.ttf"))
	if err != nil {
		t.Fatal(err)
	}

	base, err := pdf.ParseTTF(data)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	gsub := gsubVert([]uint16{base.GlyphID('。')}, []uint16{base.GlyphID('한')})

	if err := os.WriteFile(filepath.Join(dir, "vert.ttf"), withTable(data, "GSUB", gsub), 0o600); err != nil {
		t.Fatal(err)
	}

	return dir, base
}

const vertFormsHTML = `<!DOCTYPE html><meta charset="utf-8">` +
	`<body style="margin:0;font-family:'Noto Sans KR';font-size:64px;color:#000">` +
	`<div style="writing-mode:vertical-rl;width:100px;height:100px">。</div>`

// subsetDrawsStopAt reports whether an embedded subset gives 。 the advance want.
func subsetDrawsStopAt(t *testing.T, data []byte, want float64) bool {
	t.Helper()

	embedded := false
	programs := regexp.MustCompile(`(?s)/Length1 \d+.*?stream\r?\n(.*?)endstream`)

	for _, match := range programs.FindAllSubmatch(data, -1) {
		reader, err := zlib.NewReader(bytes.NewReader(match[1]))
		if err != nil {
			t.Fatal(err)
		}

		program, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}

		subset, err := pdf.ParseTTF(program)
		if err == nil && subset.GlyphID('。') != 0 {
			embedded = subset.AdvanceInPoints('。', 100) == want
		}
	}

	return embedded
}

// Upright vertical text embeds the face's vert glyph and still extracts as
// the authored character.
func TestVerticalGlyphFormsInPDF(t *testing.T) {
	t.Parallel()

	dir, base := vertFontDir(t)
	doc := NewDocument(Page{Source: HTML([]byte(vertFormsHTML))})
	doc.FontPaths = []string{dir}

	data, err := doc.PDF(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	semantic, err := pdf.ParseSemantic(data)
	if err != nil {
		t.Fatal(err)
	}

	// The extractor returns the two-byte codes, which ToUnicode maps to
	// themselves: the authored character, not the glyph's own.
	if text := semantic.DocumentText(); text != "\x30\x02" || !bytes.Contains(data, []byte("<3002> <3002>")) {
		t.Errorf("codes %q, want U+3002", text)
	}

	want := base.AdvanceInPoints('한', 100)
	if want == base.AdvanceInPoints('。', 100) {
		t.Fatal("the two glyphs need different advances")
	}

	if !subsetDrawsStopAt(t, data, want) {
		t.Error("the embedded subset does not draw 。 with its vert glyph")
	}
}

// Image output draws the vert glyph too: a syllable where the small stop was.
func TestVerticalGlyphFormsInImage(t *testing.T) {
	t.Parallel()

	dir, _ := vertFontDir(t)
	doc := &ImageDocument{
		Source: HTML([]byte(vertFormsHTML)), Width: 100, Height: 100,
		Format: "png", FontPaths: []string{dir},
	}

	data, err := doc.Image(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	ink := 0

	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			if r, _, _, _ := img.At(x, y).RGBA(); r < 0x8000 {
				ink++
			}
		}
	}

	// 。 at 64px covers about 150 pixels, 한 several times that.
	if ink < 500 {
		t.Errorf("ink = %d pixels, want the substituted syllable", ink)
	}
}
