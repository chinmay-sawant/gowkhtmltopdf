package convert

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image/color"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Mask-border evidence (phase 101.6, rows 101.6.1-101.6.13).
//
// The source is a generated 12x12 RGBA PNG: a 3x3 grid of 4px regions.
// Edges and center are opaque; the corners TR, BL and BR carry alpha 128, 64
// and 32. The border-image control pins the shared slicing core through image
// placements. mask-border masks the element, so its cases sample the soft
// mask, which covers the border box at one pixel per point.

const (
	maskBorderCaseBoxW = 132.0
	maskBorderCaseBoxH = 108.0
)

// maskBorderCaseAlphaURL builds the nine-region alpha PNG as a CSS url(...).
func maskBorderCaseAlphaURL(t *testing.T) string {
	t.Helper()

	regions := [3][3]color.RGBA{
		{{R: 255, A: 255}, {R: 255, G: 128, A: 255}, {R: 255, G: 255, A: 128}},
		{{G: 200, A: 255}, {R: 255, G: 255, B: 255, A: 255}, {G: 200, B: 200, A: 255}},
		{{B: 255, A: 64}, {R: 255, B: 255, A: 255}, {R: 128, B: 255, A: 32}},
	}

	return borderImageCaseURLFromRegions(t, regions)
}

// maskBorderCaseRules wraps declarations for a border-box at the page
// origin with the given border setup.
func maskBorderCaseRules(boxW, boxH float64, borders, decl string) string {
	return fmt.Sprintf(
		"div{box-sizing:border-box;width:%gpt;height:%gpt;%s%s}",
		boxW, boxH, borders, decl,
	)
}

func maskBorderCaseSolidBorders() string {
	return "border:12pt solid #000;"
}

func maskBorderCaseUnequalBorders() string {
	return "border-width:18pt 6pt 12pt 24pt;border-style:solid;border-color:#000;"
}

// maskBorderCaseLonghands is the split mask-border form of the control
// frame: slice cuts at 4px, painted thickness 12pt, no outset, stretch.
func maskBorderCaseLonghands(t *testing.T, extra string) string {
	t.Helper()

	return "mask-border-source:" + maskBorderCaseAlphaURL(t) +
		";mask-border-slice:4;mask-border-width:12pt;mask-border-outset:0;" +
		"mask-border-repeat:stretch;" + extra
}

func maskBorderCaseOps(t *testing.T, rules string) (*pdf.PageOps, []byte) {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body><div></div></body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	raw := runPDF(t, req)
	ops, err := pdf.ParsePageOps(raw)

	if err != nil {
		t.Fatal(err)
	}

	if ops.Pages != 1 || math.Abs(ops.MediaBoxes[0][2]-595.28) > 0.01 {
		t.Fatalf("expected a single A4 page, got %v", ops.MediaBoxes)
	}

	return ops, raw
}

// maskBorderCaseStretchWant is the exact eight-cell frame in paint order
// (row-major, center skipped) for per-side thickness thick (top, right,
// bottom, left) and uniform outward outset expand, around the border
// box at the origin.
func maskBorderCaseStretchWant(pageH, boxW, boxH float64, thick [4]float64, expand float64) []pdf.ImageBox {
	x0, y0 := -expand, -expand
	outW, outH := boxW+2*expand, boxH+2*expand
	innerW, innerH := outW-thick[3]-thick[1], outH-thick[0]-thick[2]

	return []pdf.ImageBox{
		borderImageCaseCell(pageH, x0, y0, thick[3], thick[0]),
		borderImageCaseCell(pageH, x0+thick[3], y0, innerW, thick[0]),
		borderImageCaseCell(pageH, x0+thick[3]+innerW, y0, thick[1], thick[0]),
		borderImageCaseCell(pageH, x0, y0+thick[0], thick[3], innerH),
		borderImageCaseCell(pageH, x0+thick[3]+innerW, y0+thick[0], thick[1], innerH),
		borderImageCaseCell(pageH, x0, y0+thick[0]+innerH, thick[3], thick[2]),
		borderImageCaseCell(pageH, x0+thick[3], y0+thick[0]+innerH, innerW, thick[2]),
		borderImageCaseCell(pageH, x0+thick[3]+innerW, y0+thick[0]+innerH, thick[1], thick[2]),
	}
}

func maskBorderCaseFrameDims() [][2]int {
	return [][2]int{{4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}}
}

// maskBorderCaseAlphaByte returns the first decoded payload byte for
// a DeviceGray image dict, and whether the dict is DeviceGray at all.
func maskBorderCaseAlphaByte(t *testing.T, dict string, data []byte) (byte, bool) {
	t.Helper()

	if !strings.Contains(dict, "/DeviceGray") {
		return 0, false
	}

	if strings.Contains(dict, "/FlateDecode") {
		reader, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}

		data, err = io.ReadAll(reader)
		_ = reader.Close()

		if err != nil {
			t.Fatal(err)
		}
	}

	if len(data) == 0 {
		t.Fatal("SMask payload too short")
	}

	return data[0], true
}

// maskBorderCaseAlphas returns the sorted first bytes of every DeviceGray
// (SMask) image payload in the PDF: the alpha of each cropped slice's
// first pixel. Solid alpha regions make the byte exact.
func maskBorderCaseAlphas(t *testing.T, raw []byte) []byte {
	t.Helper()

	lengthRE := borderImageCaseLengthRE

	var out []byte

	for search := 0; ; {
		idx := bytes.Index(raw[search:], []byte("/Subtype /Image"))
		if idx < 0 {
			return out
		}

		start := search + idx
		dictEnd := bytes.Index(raw[start:], []byte(">>"))

		if dictEnd < 0 {
			t.Fatal("image dict without end")
		}

		dict := string(raw[start : start+dictEnd])

		streamMark := bytes.Index(raw[start:], []byte("\nstream\n"))
		if streamMark < 0 {
			t.Fatal("image dict without stream")
		}

		dataStart := start + streamMark + len("\nstream\n")
		match := lengthRE.FindStringSubmatch(dict)

		if match == nil {
			t.Fatalf("image dict %q lacks /Length", dict)
		}

		length, err := strconv.Atoi(match[1])
		if err != nil {
			t.Fatal(err)
		}

		data := raw[dataStart : dataStart+length]

		if alpha, ok := maskBorderCaseAlphaByte(t, dict, data); ok {
			out = append(out, alpha)
		}

		search = dataStart + length
	}
}

func maskBorderCaseAssertAlphas(t *testing.T, raw []byte, want []byte) {
	t.Helper()

	got := maskBorderCaseAlphas(t, raw)
	slices.Sort(got)
	slices.Sort(want)

	if !slices.Equal(got, want) {
		t.Fatalf("SMask first bytes = %v, want %v", got, want)
	}
}

// Corner alphas of the alpha source under slice 4: TR 128, BL 64, BR 32.
// The TL corner is opaque and emits no SMask.
func maskBorderCaseCornerAlphas() []byte {
	return []byte{32, 64, 128}
}

func TestPrintMaskBorderControlCore(t *testing.T) {
	t.Parallel()

	t.Run("unequal-borders-auto-width-alpha-corners", func(t *testing.T) {
		t.Parallel()

		decl := "border-image-source:" + maskBorderCaseAlphaURL(t) +
			";border-image-slice:4;border-image-width:auto;border-image-repeat:stretch;"

		ops, raw := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseUnequalBorders(), decl))

		thick := [4]float64{18, 6, 12, 24}
		borderImageCaseAssertImages(t, ops.Images,
			maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 0))
		borderImageCaseAssertDims(t, raw, maskBorderCaseFrameDims())
		maskBorderCaseAssertAlphas(t, raw, maskBorderCaseCornerAlphas())

		colors := borderImageCaseCornerColors(t, raw)

		for _, edge := range [][3]byte{{255, 128, 0}, {0, 200, 0}, {0, 200, 200}, {255, 0, 255}} {
			if !colors[edge] {
				t.Errorf("opaque edge color %v missing from payloads %v", edge, colors)
			}
		}
	})

	maskBorderCaseCheckControlTail(t)
}

// maskBorderCaseCheckControlTail pins outset sizes and the
// fill center painting.
func maskBorderCaseCheckControlTail(t *testing.T) {
	t.Helper()

	t.Run("outset-two-sizes", func(t *testing.T) {
		t.Parallel()

		for _, testCase := range []struct {
			name           string
			boxW, boxH     float64
			outset, expand float64
		}{
			{"132x108-outset-6pt", 132, 108, 6, 6},
			{"96x84-outset-12pt", 96, 84, 12, 12},
		} {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				decl := fmt.Sprintf(
					"border-image-source:%s;border-image-slice:4;border-image-width:12pt;border-image-outset:%gpt;border-image-rep"+
						"eat:stretch;",
					maskBorderCaseAlphaURL(t), testCase.outset)

				ops, _ := maskBorderCaseOps(t,
					maskBorderCaseRules(testCase.boxW, testCase.boxH, maskBorderCaseSolidBorders(), decl))

				thick := [4]float64{12, 12, 12, 12}
				borderImageCaseAssertImages(t, ops.Images,
					maskBorderCaseStretchWant(ops.MediaBoxes[0][3], testCase.boxW, testCase.boxH, thick, testCase.expand))
			})
		}
	})

	t.Run("fill-paints-center", func(t *testing.T) {
		t.Parallel()

		decl := "border-image-source:" + maskBorderCaseAlphaURL(t) +
			";border-image-slice:4 fill;border-image-width:12pt;border-image-repeat:stretch;"

		ops, raw := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))

		pageH := ops.MediaBoxes[0][3]

		thick := [4]float64{12, 12, 12, 12}
		want := maskBorderCaseStretchWant(pageH, maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 0)
		center := borderImageCaseCell(pageH, 12, 12, maskBorderCaseBoxW-24, maskBorderCaseBoxH-24)
		want = slices.Insert(want, 4, center)

		borderImageCaseAssertImages(t, ops.Images, want)

		if !borderImageCaseCornerColors(t, raw)[[3]byte{255, 255, 255}] {
			t.Errorf("fill did not paint the white center payload")
		}
	})
}

// maskBorderCaseMask returns the soft mask of a border box of boxW x boxH, or
// nil when the page has none.
func maskBorderCaseMask(t *testing.T, raw []byte, boxW, boxH int) []byte {
	t.Helper()

	for search := 0; ; {
		idx := bytes.Index(raw[search:], []byte("/Subtype /Image"))
		if idx < 0 {
			return nil
		}

		start := search + idx
		dict := string(raw[start : start+bytes.Index(raw[start:], []byte(">>"))])
		dataStart := start + bytes.Index(raw[start:], []byte("\nstream\n")) + len("\nstream\n")
		data := raw[dataStart : dataStart+borderImageCaseDictInt(t, dict, borderImageCaseLengthRE)]
		search = dataStart + len(data)

		if !strings.Contains(dict, "/DeviceGray") ||
			borderImageCaseDictInt(t, dict, borderImageCaseWidthRE) != boxW ||
			borderImageCaseDictInt(t, dict, borderImageCaseHeightRE) != boxH {
			continue
		}

		reader, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}

		gray, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}

		return gray
	}
}

// maskBorderCase is one declaration and the frame it must produce. thick is
// top, right, bottom, left; outset pushes the frame outwards, so thick-outset
// of each side stays inside the box. alpha lists the nine regions row by row.
type maskBorderCase struct {
	name, borders, decl string
	boxW, boxH          int
	thick               [4]int
	outset              int
	alpha               [9]byte
	// extra pins single pixels as x, y, alpha.
	extra [][3]int
}

func maskBorderCaseCheck(t *testing.T, testCase maskBorderCase) {
	t.Helper()

	boxW, boxH, borders := testCase.boxW, testCase.boxH, testCase.borders
	if boxW == 0 {
		boxW, boxH = int(maskBorderCaseBoxW), int(maskBorderCaseBoxH)
	}

	if borders == "" {
		borders = maskBorderCaseSolidBorders()
	}

	_, raw := maskBorderCaseOps(t, maskBorderCaseRules(float64(boxW), float64(boxH), borders, testCase.decl))

	gray := maskBorderCaseMask(t, raw, boxW, boxH)
	if gray == nil {
		t.Fatalf("no %dx%d soft mask", boxW, boxH)
	}

	want := func(x, y, alpha int) {
		t.Helper()

		if got := int(gray[y*boxW+x]); got < alpha-2 || got > alpha+2 {
			t.Errorf("mask at %d,%d = %d, want %d", x, y, got, alpha)
		}
	}

	top, right := testCase.thick[0]-testCase.outset, testCase.thick[1]-testCase.outset
	bottom, left := testCase.thick[2]-testCase.outset, testCase.thick[3]-testCase.outset
	xs := [3]int{left / 2, boxW / 2, boxW - 1 - right/2}
	ys := [3]int{top / 2, boxH / 2, boxH - 1 - bottom/2}

	for row := range 3 {
		for col := range 3 {
			want(xs[col], ys[row], int(testCase.alpha[row*3+col]))
		}
	}

	// The frame ends exactly where its thickness says.
	center := int(testCase.alpha[4])
	want(left-1, boxH/2, int(testCase.alpha[3]))
	want(left+1, boxH/2, center)
	want(boxW/2, top-1, int(testCase.alpha[1]))
	want(boxW/2, top+1, center)
	want(boxW-right, boxH/2, int(testCase.alpha[5]))
	want(boxW/2, boxH-bottom, int(testCase.alpha[7]))

	for _, pixel := range testCase.extra {
		want(pixel[0], pixel[1], pixel[2])
	}
}

func maskBorderCaseRun(t *testing.T, cases []maskBorderCase) {
	t.Helper()

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			maskBorderCaseCheck(t, testCase)
		})
	}
}

// Frame alphas of the source under slice 4, center not filled.
func maskBorderCaseFrame() [9]byte { return [9]byte{255, 255, 128, 255, 0, 255, 64, 255, 32} }

// Rec. 709 luminance times alpha of the same regions.
func maskBorderCaseLuminance() [9]byte { return [9]byte{54, 146, 118, 143, 0, 157, 5, 73, 9} }

func maskBorderCaseThick(n int) [4]int { return [4]int{n, n, n, n} }

func TestPrintMaskBorderGeometry(t *testing.T) {
	t.Parallel()

	frame, twelve := maskBorderCaseFrame(), maskBorderCaseThick(12)
	filled := frame
	filled[4] = 255
	source := "mask-border-source:" + maskBorderCaseAlphaURL(t)
	sliced := source + ";mask-border-width:12pt;mask-border-repeat:stretch;mask-border-slice:"
	width := source + ";mask-border-slice:4;mask-border-repeat:stretch;mask-border-width:"
	outset := maskBorderCaseLonghands(t, "mask-border-outset:6pt;")

	cases := []maskBorderCase{
		{name: "longhands", decl: maskBorderCaseLonghands(t, ""), thick: twelve, alpha: frame},
		{name: "shorthand", decl: "mask-border:" + maskBorderCaseAlphaURL(t) + " 4 / 12pt / 0 stretch;",
			thick: twelve, alpha: frame},
		// A slice narrower than a region pulls the corners into the edges.
		{name: "slice-2", decl: sliced + "2;", thick: twelve, alpha: frame, extra: [][3]int{{118, 6, 128}}},
		{name: "slice-percent", decl: sliced + "25%;", thick: twelve, alpha: frame, extra: [][3]int{{118, 6, 128}}},
		{name: "slice-pair", decl: sliced + "2 4;", thick: twelve, alpha: frame,
			extra: [][3]int{{118, 6, 255}, {6, 94, 64}}},
		{name: "slice-fill", decl: sliced + "4 fill;", thick: twelve, alpha: filled},
		{name: "width-6pt", decl: width + "6pt;", thick: maskBorderCaseThick(6), alpha: frame},
		{name: "width-multiplier", decl: width + "0.5;", thick: maskBorderCaseThick(6), alpha: frame},
		{name: "width-auto", decl: width + "auto;", thick: twelve, alpha: frame},
		{name: "width-absent-unequal-borders", borders: maskBorderCaseUnequalBorders(),
			decl:  source + ";mask-border-slice:4;mask-border-repeat:stretch;",
			thick: [4]int{18, 6, 12, 24}, alpha: frame},
		{name: "outset", decl: outset, thick: twelve, outset: 6, alpha: frame},
		{name: "outset-small-box", decl: outset, boxW: 96, boxH: 84, thick: twelve, outset: 6, alpha: frame},
		{name: "repeat", decl: maskBorderCaseLonghands(t, "mask-border-repeat:repeat;"), thick: twelve, alpha: frame},
		{name: "round", decl: maskBorderCaseLonghands(t, "mask-border-repeat:round;"), thick: twelve, alpha: frame},
		{name: "space", decl: maskBorderCaseLonghands(t, "mask-border-repeat:space;"), thick: twelve, alpha: frame},
		{name: "mode-alpha", decl: maskBorderCaseLonghands(t, "mask-border-mode:alpha;"), thick: twelve, alpha: frame},
		{name: "mode-luminance", decl: maskBorderCaseLonghands(t, "mask-border-mode:luminance;"),
			thick: twelve, alpha: maskBorderCaseLuminance()},
		{name: "mode-bogus-keeps-luminance",
			decl:  maskBorderCaseLonghands(t, "mask-border-mode:luminance;mask-border-mode:bogus;"),
			thick: twelve, alpha: maskBorderCaseLuminance()},
	}

	maskBorderCaseRun(t, cases)
}

func TestPrintMaskBorderWebkitAliases(t *testing.T) {
	t.Parallel()

	frame, twelve := maskBorderCaseFrame(), maskBorderCaseThick(12)
	url := maskBorderCaseAlphaURL(t)
	// The prefixed shorthand keeps the center without fill, as Chrome does.
	filled := frame
	filled[4] = 255

	maskBorderCaseRun(t, []maskBorderCase{
		{name: "shorthand", decl: "-webkit-mask-box-image:" + url + " 4 / 12pt / 0 stretch;",
			thick: twelve, alpha: filled},
		{name: "source", decl: maskBorderCaseBase(t, "source") + "-webkit-mask-box-image-source:" + url + ";",
			thick: twelve, alpha: frame},
		{name: "slice", decl: maskBorderCaseBase(t, "slice") + "-webkit-mask-box-image-slice:2;",
			thick: twelve, alpha: frame, extra: [][3]int{{118, 6, 128}}},
		{name: "width", decl: maskBorderCaseBase(t, "width") + "-webkit-mask-box-image-width:6pt;",
			thick: maskBorderCaseThick(6), alpha: frame},
		{name: "outset", decl: maskBorderCaseBase(t, "outset") + "-webkit-mask-box-image-outset:6pt;",
			thick: twelve, outset: 6, alpha: frame},
		{name: "repeat", decl: maskBorderCaseBase(t, "repeat") + "-webkit-mask-box-image-repeat:repeat;",
			thick: twelve, alpha: frame},
		{name: "alias-then-canonical",
			decl:  maskBorderCaseBase(t, "width") + "-webkit-mask-box-image-width:6pt;mask-border-width:18pt;",
			thick: maskBorderCaseThick(18), alpha: frame},
		{name: "canonical-then-alias",
			decl:  maskBorderCaseBase(t, "width") + "mask-border-width:18pt;-webkit-mask-box-image-width:6pt;",
			thick: maskBorderCaseThick(6), alpha: frame},
	})
}

// A bogus declaration after a valid one leaves the valid geometry standing.
func TestPrintMaskBorderMalformed(t *testing.T) {
	t.Parallel()

	frame, twelve := maskBorderCaseFrame(), maskBorderCaseThick(12)
	base := maskBorderCaseLonghands(t, "")
	url := maskBorderCaseAlphaURL(t)

	maskBorderCaseRun(t, []maskBorderCase{
		{name: "slice", decl: base + "mask-border-slice:2;mask-border-slice:bogus;",
			thick: twelve, alpha: frame, extra: [][3]int{{118, 6, 128}}},
		{name: "width", decl: base + "mask-border-width:6pt;mask-border-width:bogus;",
			thick: maskBorderCaseThick(6), alpha: frame},
		{name: "width-percent", decl: base + "mask-border-width:6pt;mask-border-width:50%;",
			thick: maskBorderCaseThick(6), alpha: frame},
		{name: "outset", decl: base + "mask-border-outset:6pt;mask-border-outset:bogus;",
			thick: twelve, outset: 6, alpha: frame},
		{name: "repeat", decl: base + "mask-border-repeat:repeat;mask-border-repeat:bogus;",
			thick: twelve, alpha: frame},
		{name: "source", decl: base + "mask-border-source:bogus;", thick: twelve, alpha: frame},
		{name: "shorthand", decl: "mask-border:" + url + " 4 / 12pt / 0 stretch;mask-border:bogus bogus;",
			thick: twelve, alpha: frame},
	})
}

func TestPrintMaskBorderWithoutSource(t *testing.T) {
	t.Parallel()

	for name, decl := range map[string]string{
		"none":      "mask-border-source:none;mask-border-slice:4;mask-border-width:12pt;",
		"shorthand": "mask-border:none;",
		"absent":    "mask-border-slice:4;mask-border-width:12pt;mask-border-outset:0;",
		"mode-only": "mask-border-mode:luminance;",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ops, _ := maskBorderCaseOps(t,
				maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))

			if len(ops.Images) != 0 || len(ops.Strokes)+len(ops.Fills) == 0 {
				t.Fatalf("images=%v strokes=%v fills=%v, want no images and the normal border",
					ops.Images, ops.Strokes, ops.Fills)
			}
		})
	}
}

// maskBorderCaseBase builds the canonical mask-border declaration
// skipping the named piece.
func maskBorderCaseBase(t *testing.T, skip string) string {
	t.Helper()

	t.Helper()

	parts := map[string]string{
		"source": "mask-border-source:" + maskBorderCaseAlphaURL(t) + ";",
		"slice":  "mask-border-slice:4;",
		"width":  "mask-border-width:12pt;",
		"outset": "mask-border-outset:0;",
		"repeat": "mask-border-repeat:stretch;",
	}

	order := []string{"source", "slice", "width", "outset", "repeat"}

	var decl strings.Builder

	for _, key := range order {
		if key != skip {
			decl.WriteString(parts[key])
		}
	}

	return decl.String()
}
