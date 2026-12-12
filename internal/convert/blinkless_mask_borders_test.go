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
// Edges and center are opaque with distinct colors; the three corners
// TR, BL and BR carry alpha 128, 64 and 32, so corner opacity shows up
// as the first byte of each DeviceGray SMask payload while slice cuts
// show up as DeviceRGB payload dimensions (borderImageCasePayloads).
// Painted boxes show up in pdf.PageOps image placements.
//
// Status at writing: the border-image control (TestPrintMaskBorderControlCore)
// passes today and pins the shared slicing/tiling core. The mask-border
// cases expect the same exact geometry through mask-border declarations.
// They stay red until the integrator lands the reported patches (style.go
// MaskBorder* fields, cascade registration in style_cascade.go and
// style_properties.go, and the layout_chrome.go hook calling
// appendMaskBorderFrame); see the phase report. Mask-border-mode
// luminance is baked into the source alpha by appendMaskBorderFrame
// (bakeMaskLuminanceAlpha) and asserted on SMask bytes below.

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

func TestPrintMaskBorderSource(t *testing.T) {
	t.Parallel()

	t.Run("url-source-paints-frame", func(t *testing.T) {
		t.Parallel()

		ops, raw := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(),
				maskBorderCaseLonghands(t, "")))

		thick := [4]float64{12, 12, 12, 12}
		borderImageCaseAssertImages(t, ops.Images,
			maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 0))
		borderImageCaseAssertDims(t, raw, maskBorderCaseFrameDims())
		maskBorderCaseAssertAlphas(t, raw, maskBorderCaseCornerAlphas())
	})

	t.Run("none-source-paints-no-image", func(t *testing.T) {
		t.Parallel()

		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(),
				"mask-border-source:none;mask-border-slice:4;mask-border-width:12pt;"))

		if len(ops.Images) != 0 {
			t.Fatalf("none source images = %v, want none", ops.Images)
		}
	})

	t.Run("absent-source-keeps-normal-border", func(t *testing.T) {
		t.Parallel()

		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(),
				"mask-border-slice:4;mask-border-width:12pt;mask-border-outset:0;"))

		if len(ops.Images) != 0 || len(ops.Strokes)+len(ops.Fills) == 0 {
			t.Fatalf("images=%v strokes=%v fills=%v, want no images and the normal border",
				ops.Images, ops.Strokes, ops.Fills)
		}
	})
}

func TestPrintMaskBorderSlice(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name  string
		slice string
		dims  [][2]int
	}{
		{
			"slice-2", "2",
			[][2]int{{2, 2}, {2, 2}, {2, 2}, {2, 2}, {8, 2}, {8, 2}, {2, 8}, {2, 8}},
		},
		{
			"slice-pair-vertical-horizontal", "2 4",
			[][2]int{{4, 2}, {4, 2}, {4, 2}, {4, 2}, {4, 2}, {4, 2}, {4, 8}, {4, 8}},
		},
		{
			"slice-percent-25", "25%",
			[][2]int{{3, 3}, {3, 3}, {3, 3}, {3, 3}, {6, 3}, {6, 3}, {3, 6}, {3, 6}},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			decl := "mask-border-source:" + maskBorderCaseAlphaURL(t) +
				";mask-border-slice:" + testCase.slice +
				";mask-border-width:12pt;mask-border-repeat:stretch;"

			ops, raw := maskBorderCaseOps(t,
				maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))

			thick := [4]float64{12, 12, 12, 12}
			borderImageCaseAssertImages(t, ops.Images,
				maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 0))
			borderImageCaseAssertDims(t, raw, testCase.dims)
		})
	}

	t.Run("fill-paints-center", func(t *testing.T) {
		t.Parallel()

		decl := "mask-border-source:" + maskBorderCaseAlphaURL(t) +
			";mask-border-slice:4 fill;mask-border-width:12pt;mask-border-repeat:stretch;"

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

func TestPrintMaskBorderWidth(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name  string
		width string
		thick float64
	}{
		{"width-6pt", "6pt", 6},
		{"width-12pt-control", "12pt", 12},
		{"width-multiplier-half-of-12pt-border", "0.5", 6},
		{"width-auto-uses-border", "auto", 12},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			decl := "mask-border-source:" + maskBorderCaseAlphaURL(t) +
				";mask-border-slice:4;mask-border-width:" + testCase.width +
				";mask-border-repeat:stretch;"

			ops, _ := maskBorderCaseOps(t,
				maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))

			thick := [4]float64{testCase.thick, testCase.thick, testCase.thick, testCase.thick}
			borderImageCaseAssertImages(t, ops.Images,
				maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 0))
		})
	}

	t.Run("width-absent-uses-unequal-borders", func(t *testing.T) {
		t.Parallel()

		decl := "mask-border-source:" + maskBorderCaseAlphaURL(t) +
			";mask-border-slice:4;mask-border-repeat:stretch;"

		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseUnequalBorders(), decl))

		thick := [4]float64{18, 6, 12, 24}
		borderImageCaseAssertImages(t, ops.Images,
			maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 0))
	})
}

func TestPrintMaskBorderOutset(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name           string
		boxW, boxH     float64
		outset, expand float64
	}{
		{"outset-0-control-132x108", 132, 108, 0, 0},
		{"outset-6pt-132x108", 132, 108, 6, 6},
		{"outset-12pt-132x108", 132, 108, 12, 12},
		{"outset-6pt-96x84", 96, 84, 6, 6},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			decl := "mask-border-source:" + maskBorderCaseAlphaURL(t) +
				fmt.Sprintf(";mask-border-slice:4;mask-border-width:12pt;mask-border-outset:%gpt;mask-border-repeat:stretch;",
					testCase.outset)

			ops, _ := maskBorderCaseOps(t,
				maskBorderCaseRules(testCase.boxW, testCase.boxH, maskBorderCaseSolidBorders(), decl))

			thick := [4]float64{12, 12, 12, 12}
			borderImageCaseAssertImages(t, ops.Images,
				maskBorderCaseStretchWant(ops.MediaBoxes[0][3], testCase.boxW, testCase.boxH, thick, testCase.expand))
		})
	}
}

func TestPrintMaskBorderRepeat(t *testing.T) {
	t.Parallel()

	t.Run("stretch-control", func(t *testing.T) {
		t.Parallel()

		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(),
				maskBorderCaseLonghands(t, "")))

		thick := [4]float64{12, 12, 12, 12}
		borderImageCaseAssertImages(t, ops.Images,
			maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 0))
	})

	for _, repeat := range []string{"repeat", "round", "space"} {
		t.Run(repeat, func(t *testing.T) {
			t.Parallel()

			decl := "mask-border-source:" + maskBorderCaseAlphaURL(t) +
				";mask-border-slice:4;mask-border-width:12pt;mask-border-repeat:" + repeat + ";"

			ops, raw := maskBorderCaseOps(t,
				maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))

			// The shared border-image tiling core paints repeat, round
			// and space identically (borderImageCaseRepeatWant): corner
			// cells plus aspect-kept edge tiles.
			borderImageCaseAssertImages(t, ops.Images,
				borderImageCaseRepeatWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW))
			maskBorderCaseAssertAlphas(t, raw, maskBorderCaseCornerAlphas())
		})
	}
}

func TestPrintMaskBorderMode(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"alpha", "luminance"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			ops, _ := maskBorderCaseOps(t,
				maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(),
					maskBorderCaseLonghands(t, "mask-border-mode:"+mode+";")))

			thick := [4]float64{12, 12, 12, 12}
			borderImageCaseAssertImages(t, ops.Images,
				maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 0))
		})
	}

	t.Run("alpha-passes-source-alpha-through", func(t *testing.T) {
		t.Parallel()

		_, raw := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(),
				maskBorderCaseLonghands(t, "mask-border-mode:alpha;")))
		maskBorderCaseAssertAlphas(t, raw, maskBorderCaseCornerAlphas())
	})

	// Luminance bakes Rec. 709 relative luminance times alpha into every
	// pixel of the source once per frame (bakeMaskLuminanceAlpha), so the
	// painted crops carry these SMask first bytes instead of the source
	// alphas: TL red 54, top orange 146, TR yellow/128 118, left green
	// 143, right cyan 157, BL blue/64 5, bottom magenta 73, BR/32 9.
	// TR and BR sit a step off the ideal-luminance numbers (119 and 6)
	// because this generator writes premultiplied-invalid RGBA colors
	// (channel values above the alpha) and PNG unpremultiplication
	// shifts those channels before the bake reads them. The opaque
	// white center is not painted without fill.
	t.Run("luminance-bakes-rec709-into-alpha", func(t *testing.T) {
		t.Parallel()

		ops, raw := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(),
				maskBorderCaseLonghands(t, "mask-border-mode:luminance;")))

		thick := [4]float64{12, 12, 12, 12}
		borderImageCaseAssertImages(t, ops.Images,
			maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 0))
		maskBorderCaseAssertAlphas(t, raw, []byte{5, 9, 54, 73, 118, 143, 146, 157})
	})

	t.Run("mode-alone-paints-no-image", func(t *testing.T) {
		t.Parallel()

		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(),
				"mask-border-mode:luminance;"))

		if len(ops.Images) != 0 {
			t.Fatalf("mode-only images = %v, want none", ops.Images)
		}
	})
}

func TestPrintMaskBorderShorthand(t *testing.T) {
	t.Parallel()

	t.Run("shorthand-equals-split-longhands", func(t *testing.T) {
		t.Parallel()

		decl := "mask-border:" + maskBorderCaseAlphaURL(t) + " 4 / 12pt / 0 stretch;"
		ops, raw := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))

		thick := [4]float64{12, 12, 12, 12}
		borderImageCaseAssertImages(t, ops.Images,
			maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 0))
		borderImageCaseAssertDims(t, raw, maskBorderCaseFrameDims())
		maskBorderCaseAssertAlphas(t, raw, maskBorderCaseCornerAlphas())
	})

	t.Run("shorthand-outset-repeat-mode-sections", func(t *testing.T) {
		t.Parallel()

		decl := "mask-border:" + maskBorderCaseAlphaURL(t) + " 4 / 12pt / 6pt repeat alpha;"
		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))

		// Outset 6pt grows the outer box to 144x120; horizontal span 120
		// tiles in 10 steps of 12pt, vertical span 96 in 8 steps.
		if len(ops.Images) != 40 {
			t.Fatalf("shorthand outset+repeat images = %d, want 40 (4 corners + 20 + 16 tiles)", len(ops.Images))
		}

		pageH := ops.MediaBoxes[0][3]
		thick := [4]float64{12, 12, 12, 12}
		want := maskBorderCaseStretchWant(pageH, maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 6)
		first, got := want[0], ops.Images[0]

		if math.Abs(got.X-first.X) > 0.01 || math.Abs(got.Y-first.Y) > 0.01 ||
			math.Abs(got.W-first.W) > 0.01 || math.Abs(got.H-first.H) > 0.01 {
			t.Fatalf("first shorthand cell = %+v, want %+v", got, first)
		}
	})

	t.Run("shorthand-none", func(t *testing.T) {
		t.Parallel()

		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(),
				"mask-border:none;"))

		if len(ops.Images) != 0 {
			t.Fatalf("mask-border:none images = %v, want none", ops.Images)
		}
	})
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

// maskBorderCaseAssertFrame pins the stretch frame for a
// uniform thickness and outset expand.
func maskBorderCaseAssertFrame(t *testing.T, ops *pdf.PageOps, thick float64, expand float64) {
	t.Helper()

	th := [4]float64{thick, thick, thick, thick}
	borderImageCaseAssertImages(t, ops.Images,
		maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, th, expand))
}

func TestPrintMaskBorderWebkitAliases(t *testing.T) {
	t.Parallel()

	t.Run("shorthand-alias", func(t *testing.T) {
		t.Parallel()

		decl := "-webkit-mask-box-image:" + maskBorderCaseAlphaURL(t) + " 4 / 12pt / 0 stretch;"
		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))
		maskBorderCaseAssertFrame(t, ops, 12, 0)
	})

	t.Run("source-alias", func(t *testing.T) {
		t.Parallel()

		decl := maskBorderCaseBase(t, "source") + "-webkit-mask-box-image-source:" + maskBorderCaseAlphaURL(t) + ";"
		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))
		maskBorderCaseAssertFrame(t, ops, 12, 0)
	})

	t.Run("slice-alias", func(t *testing.T) {
		t.Parallel()

		decl := maskBorderCaseBase(t, "slice") + "-webkit-mask-box-image-slice:2;"
		ops, raw := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))
		maskBorderCaseAssertFrame(t, ops, 12, 0)
		borderImageCaseAssertDims(t, raw,
			[][2]int{{2, 2}, {2, 2}, {2, 2}, {2, 2}, {8, 2}, {8, 2}, {2, 8}, {2, 8}})
	})

	t.Run("width-alias", func(t *testing.T) {
		t.Parallel()

		decl := maskBorderCaseBase(t, "width") + "-webkit-mask-box-image-width:6pt;"
		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))
		maskBorderCaseAssertFrame(t, ops, 6, 0)
	})

	t.Run("outset-alias", func(t *testing.T) {
		t.Parallel()

		decl := maskBorderCaseBase(t, "outset") + "-webkit-mask-box-image-outset:6pt;"
		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))
		maskBorderCaseAssertFrame(t, ops, 12, 6)
	})

	maskBorderCaseCheckWebkitTail(t)
}

// maskBorderCaseCheckWebkitTail pins repeat alias and the
// alias/canonical later-wins orders.
func maskBorderCaseCheckWebkitTail(t *testing.T) {
	t.Helper()

	t.Run("repeat-alias", func(t *testing.T) {
		t.Parallel()

		decl := maskBorderCaseBase(t, "repeat") + "-webkit-mask-box-image-repeat:repeat;"
		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))
		borderImageCaseAssertImages(t, ops.Images,
			borderImageCaseRepeatWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW))
	})

	t.Run("alias-then-canonical-later-wins", func(t *testing.T) {
		t.Parallel()

		decl := maskBorderCaseBase(t, "width") +
			"-webkit-mask-box-image-width:6pt;mask-border-width:18pt;"

		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))
		maskBorderCaseAssertFrame(t, ops, 18, 0)
	})

	t.Run("canonical-then-alias-later-wins", func(t *testing.T) {
		t.Parallel()

		decl := maskBorderCaseBase(t, "width") +
			"mask-border-width:18pt;-webkit-mask-box-image-width:6pt;"

		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))
		maskBorderCaseAssertFrame(t, ops, 6, 0)
	})
}

// maskBorderMalformedCase is one malformed mask-border row.
type maskBorderMalformedCase struct {
	name        string
	valid       string
	bogus       string
	thick       float64
	expand      float64
	sliceDims   [][2]int
	repeatTiles bool
}

// maskBorderMalformedCases returns the malformed table.
func maskBorderMalformedCases(t *testing.T) []maskBorderMalformedCase {
	t.Helper()

	return []maskBorderMalformedCase{
		{
			name:  "slice-bogus",
			valid: "mask-border-slice:2;",
			bogus: "mask-border-slice:bogus;",
			thick: 12, expand: 0,
			sliceDims: [][2]int{{2, 2}, {2, 2}, {2, 2}, {2, 2}, {8, 2}, {8, 2}, {2, 8}, {2, 8}},
		},
		{
			name:  "width-bogus",
			valid: "mask-border-width:6pt;",
			bogus: "mask-border-width:bogus;",
			thick: 6, expand: 0,
		},
		{
			name:  "width-percent-bogus",
			valid: "mask-border-width:6pt;",
			bogus: "mask-border-width:50%;",
			thick: 6, expand: 0,
		},
		{
			name:  "outset-bogus",
			valid: "mask-border-outset:6pt;",
			bogus: "mask-border-outset:bogus;",
			thick: 12, expand: 6,
		},
		{
			name:  "repeat-bogus",
			valid: "mask-border-repeat:repeat;",
			bogus: "mask-border-repeat:bogus;",
			thick: 12, expand: 0,
			repeatTiles: true,
		},
		{
			name:  "source-bogus",
			valid: "mask-border-source:" + maskBorderCaseAlphaURL(t) + ";",
			bogus: "mask-border-source:bogus;",
			thick: 12, expand: 0,
			sliceDims: maskBorderCaseFrameDims(),
		},
	}
}

func TestPrintMaskBorderMalformed(t *testing.T) {
	t.Parallel()

	// Each case puts one bogus declaration after a valid one for the
	// same property (or shorthand). The valid geometry must survive:
	// validMaskBorderCascadeValue gates the cascade and
	// applyMaskBorderProps re-gates the apply path.
	for _, testCase := range maskBorderMalformedCases(t) {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			base := "mask-border-source:" + maskBorderCaseAlphaURL(t) +
				";mask-border-slice:4;mask-border-width:12pt;mask-border-outset:0;" +
				"mask-border-repeat:stretch;"

			if testCase.name == "source-bogus" {
				base = "mask-border-slice:4;mask-border-width:12pt;mask-border-repeat:stretch;"
			}

			ops, raw := maskBorderCaseOps(t,
				maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(),
					base+testCase.valid+testCase.bogus))

			if testCase.repeatTiles {
				borderImageCaseAssertImages(t, ops.Images,
					borderImageCaseRepeatWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW))
			} else {
				thick := [4]float64{testCase.thick, testCase.thick, testCase.thick, testCase.thick}
				borderImageCaseAssertImages(t, ops.Images,
					maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, thick, testCase.expand))
			}

			if testCase.sliceDims != nil {
				borderImageCaseAssertDims(t, raw, testCase.sliceDims)
			}
		})
	}

	t.Run("mode-bogus-keeps-frame", func(t *testing.T) {
		t.Parallel()

		decl := maskBorderCaseLonghands(t, "mask-border-mode:luminance;mask-border-mode:bogus;")
		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))

		thick := [4]float64{12, 12, 12, 12}
		borderImageCaseAssertImages(t, ops.Images,
			maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 0))
	})

	t.Run("shorthand-bogus", func(t *testing.T) {
		t.Parallel()

		decl := "mask-border:" + maskBorderCaseAlphaURL(t) + " 4 / 12pt / 0 stretch;" +
			"mask-border:bogus bogus;"

		ops, _ := maskBorderCaseOps(t,
			maskBorderCaseRules(maskBorderCaseBoxW, maskBorderCaseBoxH, maskBorderCaseSolidBorders(), decl))

		thick := [4]float64{12, 12, 12, 12}
		borderImageCaseAssertImages(t, ops.Images,
			maskBorderCaseStretchWant(ops.MediaBoxes[0][3], maskBorderCaseBoxW, maskBorderCaseBoxH, thick, 0))
	})
}
