package convert

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Nine-slice border-image evidence (phase 100.2, rows 100.2.1-100.2.6).
// The source is a generated 12x12 PNG: a 3x3 grid of 4px solid regions with
// a distinct color per region (corners red/yellow/blue/purple, edges
// orange/green/cyan/magenta, center white). Slice cuts therefore show up as
// exact payload dimensions and first-pixel colors in the PDF image XObjects,
// while the painted boxes show up in pdf.PageOps image placements.

const (
	borderImageCaseBoxW     = 132.0
	borderImageCaseBoxH     = 108.0
	borderImageCaseBorderPT = 12.0
)

// borderImageCaseURL builds the nine-region 12x12 PNG as a CSS url(...).
func borderImageCaseURL(t *testing.T) string {
	t.Helper()

	regions := [3][3]color.RGBA{
		{{R: 255, A: 255}, {R: 255, G: 128, A: 255}, {R: 255, G: 255, A: 255}},
		{{G: 200, A: 255}, {R: 255, G: 255, B: 255, A: 255}, {G: 200, B: 200, A: 255}},
		{{B: 255, A: 255}, {R: 255, B: 255, A: 255}, {R: 128, B: 255, A: 255}},
	}

	return borderImageCaseURLFromRegions(t, regions)
}

// borderImageCaseURLFromRegions encodes a 3x3-region 12x12 PNG as a
// CSS url(...) data URI.
func borderImageCaseURLFromRegions(t *testing.T, regions [3][3]color.RGBA) string {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 12, 12))

	for y := range 12 {
		for x := range 12 {
			img.SetRGBA(x, y, regions[y/4][x/4])
		}
	}

	var buf bytes.Buffer

	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}

	return "url(data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()) + ")"
}

// borderImageCaseRules wraps one declaration block for the box under test:
// a 132x108pt border-box with a 12pt solid border at the page origin.
func borderImageCaseRules(decl string) string {
	return "div{box-sizing:border-box;width:132pt;height:108pt;border:12pt solid #000;" + decl + "}"
}

// borderImageCaseLonghands is the split longhand form of the control frame:
// slice cuts at 4px, painted thickness 12pt, no outset, stretch edges.
func borderImageCaseLonghands(t *testing.T, extra string) string {
	t.Helper()

	return "border-image-source:" + borderImageCaseURL(t) +
		";border-image-slice:4;border-image-width:12pt;border-image-outset:0;" +
		"border-image-repeat:stretch;" + extra
}

func borderImageCasePDF(t *testing.T, rules string) []byte {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body><div></div></body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	return runPDF(t, req)
}

func borderImageCaseOps(t *testing.T, rules string) (*pdf.PageOps, []byte) {
	t.Helper()

	raw := borderImageCasePDF(t, rules)
	ops, err := pdf.ParsePageOps(raw)

	if err != nil {
		t.Fatal(err)
	}

	if ops.Pages != 1 || math.Abs(ops.MediaBoxes[0][2]-595.28) > 0.01 {
		t.Fatalf("expected a single A4 page, got %v", ops.MediaBoxes)
	}

	return ops, raw
}

// borderImageCaseCell converts a layout-space rect (origin top-left) to a
// PDF image box (origin bottom-left).
func borderImageCaseCell(pageH, x, y, w, h float64) pdf.ImageBox {
	return pdf.ImageBox{Page: 0, X: x, Y: pageH - y - h, W: w, H: h}
}

// borderImageCaseStretchWant is the exact eight-cell frame in paint order
// (row-major) for border thickness thick and outward outset expand, around
// the 132x108 border box at the origin.
func borderImageCaseStretchWant(pageH, thick, expand float64) []pdf.ImageBox {
	x0, y0 := -expand, -expand
	boxW, boxH := borderImageCaseBoxW+2*expand, borderImageCaseBoxH+2*expand
	innerW, innerH := boxW-2*thick, boxH-2*thick

	return []pdf.ImageBox{
		borderImageCaseCell(pageH, x0, y0, thick, thick),
		borderImageCaseCell(pageH, x0+thick, y0, innerW, thick),
		borderImageCaseCell(pageH, x0+thick+innerW, y0, thick, thick),
		borderImageCaseCell(pageH, x0, y0+thick, thick, innerH),
		borderImageCaseCell(pageH, x0+thick+innerW, y0+thick, thick, innerH),
		borderImageCaseCell(pageH, x0, y0+thick+innerH, thick, thick),
		borderImageCaseCell(pageH, x0+thick, y0+thick+innerH, innerW, thick),
		borderImageCaseCell(pageH, x0+thick+innerW, y0+thick+innerH, thick, thick),
	}
}

func borderImageCaseAssertImages(t *testing.T, got, want []pdf.ImageBox) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("images = %d %v, want %d %v", len(got), got, len(want), want)
	}

	for idx := range want {
		g, w := got[idx], want[idx]

		if math.Abs(g.X-w.X) > 0.01 || math.Abs(g.Y-w.Y) > 0.01 ||
			math.Abs(g.W-w.W) > 0.01 || math.Abs(g.H-w.H) > 0.01 || g.Page != w.Page {
			t.Fatalf("image %d = %+v, want %+v", idx, g, w)
		}
	}
}

type borderImageCasePayload struct {
	width, height int
	firstPixel    [3]byte
}

var (
	borderImageCaseWidthRE  = regexp.MustCompile(`/Width\s+(\d+)`)
	borderImageCaseHeightRE = regexp.MustCompile(`/Height\s+(\d+)`)
	borderImageCaseLengthRE = regexp.MustCompile(`/Length\s+(\d+)`)
)

// borderImageCasePayloads scans the raw PDF for DeviceRGB image XObjects
// and returns each unique payload's dimensions and first pixel color. The
// nine solid regions make every slice a distinct payload, so the multiset
// of dimensions pins the source cuts exactly.
func borderImageCasePayloads(t *testing.T, raw []byte) []borderImageCasePayload {
	t.Helper()

	var out []borderImageCasePayload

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
		length := borderImageCaseDictInt(t, dict, borderImageCaseLengthRE)
		data := raw[dataStart : dataStart+length]

		if strings.Contains(dict, "/DeviceRGB") {
			out = append(out, borderImageCasePayload{
				width:      borderImageCaseDictInt(t, dict, borderImageCaseWidthRE),
				height:     borderImageCaseDictInt(t, dict, borderImageCaseHeightRE),
				firstPixel: borderImageCaseFirstPixel(t, dict, data),
			})
		}

		search = dataStart + length
	}
}

func borderImageCaseDictInt(t *testing.T, dict string, re *regexp.Regexp) int {
	t.Helper()

	match := re.FindStringSubmatch(dict)
	if match == nil {
		t.Fatalf("image dict %q lacks %s", dict, re)

		return 0
	}

	value, err := strconv.Atoi(match[1])
	if err != nil {
		t.Fatal(err)
	}

	return value
}

func borderImageCaseFirstPixel(t *testing.T, dict string, data []byte) [3]byte {
	t.Helper()

	if strings.Contains(dict, "/FlateDecode") {
		reader, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = reader.Close() }()

		data, err = io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
	}

	if len(data) < 3 {
		t.Fatalf("image payload too short: %d bytes", len(data))
	}

	return [3]byte{data[0], data[1], data[2]}
}

// borderImageCaseAssertDims compares the sorted payload dimensions.
func borderImageCaseAssertDims(t *testing.T, raw []byte, want [][2]int) {
	t.Helper()

	payloads := borderImageCasePayloads(t, raw)
	got := make([][2]int, 0, len(payloads))

	for _, payload := range payloads {
		got = append(got, [2]int{payload.width, payload.height})
	}

	slices.SortFunc(got, func(a, b [2]int) int {
		if a[0] != b[0] {
			return a[0] - b[0]
		}

		return a[1] - b[1]
	})
	slices.SortFunc(want, func(a, b [2]int) int {
		if a[0] != b[0] {
			return a[0] - b[0]
		}

		return a[1] - b[1]
	})

	if !slices.Equal(got, want) {
		t.Fatalf("payload dims = %v, want %v", got, want)
	}
}

func borderImageCaseCornerColors(t *testing.T, raw []byte) map[[3]byte]bool {
	t.Helper()

	colors := map[[3]byte]bool{}

	for _, payload := range borderImageCasePayloads(t, raw) {
		colors[payload.firstPixel] = true
	}

	return colors
}

func TestPrintBorderImageCaseSource(t *testing.T) {
	t.Parallel()

	withSource, raw := borderImageCaseOps(t, borderImageCaseRules(borderImageCaseLonghands(t, "")))
	borderImageCaseAssertImages(t, withSource.Images,
		borderImageCaseStretchWant(withSource.MediaBoxes[0][3], 12, 0))

	// Slice 4 cuts land exactly on the 4px region grid: eight solid 4x4
	// payloads, one per non-center region, with the four corner colors.
	borderImageCaseAssertDims(t, raw, [][2]int{
		{4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4},
	})

	colors := borderImageCaseCornerColors(t, raw)

	for _, corner := range [][3]byte{{255, 0, 0}, {255, 255, 0}, {0, 0, 255}, {128, 0, 255}} {
		if !colors[corner] {
			t.Errorf("corner color %v missing from payloads %v", corner, colors)
		}
	}

	if colors[[3]byte{255, 255, 255}] {
		t.Errorf("center color painted without fill: %v", colors)
	}

	t.Run("absent-source-keeps-normal-border", func(t *testing.T) {
		t.Parallel()

		decl := "border-image-slice:4;border-image-width:12pt;border-image-outset:0;border-image-repeat:stretch;"
		ops, _ := borderImageCaseOps(t, borderImageCaseRules(decl))

		if len(ops.Images) != 0 || len(ops.Strokes)+len(ops.Fills) == 0 {
			t.Fatalf("images=%v strokes=%v fills=%v, want no images and the normal border",
				ops.Images, ops.Strokes, ops.Fills)
		}
	})

	t.Run("none-source-paints-no-image", func(t *testing.T) {
		t.Parallel()

		ops, _ := borderImageCaseOps(t, borderImageCaseRules(
			"border-image-source:none;border-image-slice:4;border-image-width:12pt;"))

		if len(ops.Images) != 0 {
			t.Fatalf("none source images = %v, want none", ops.Images)
		}
	})

	t.Run("gradient-source-paints-frame", func(t *testing.T) {
		t.Parallel()

		decl := "border-image-source:linear-gradient(#c0392b,#2980b9);" +
			"border-image-slice:4;border-image-width:12pt;border-image-repeat:stretch;"

		ops, _ := borderImageCaseOps(t, borderImageCaseRules(decl))

		borderImageCaseAssertImages(t, ops.Images,
			borderImageCaseStretchWant(ops.MediaBoxes[0][3], 12, 0))
	})
}

func TestPrintBorderImageCaseSlice(t *testing.T) {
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

			decl := "border-image-source:" + borderImageCaseURL(t) +
				";border-image-slice:" + testCase.slice +
				";border-image-width:12pt;border-image-repeat:stretch;"

			ops, raw := borderImageCaseOps(t, borderImageCaseRules(decl))

			// Destination geometry is the control frame; only the source
			// cuts move, which the payload dimensions pin down.
			borderImageCaseAssertImages(t, ops.Images,
				borderImageCaseStretchWant(ops.MediaBoxes[0][3], 12, 0))
			borderImageCaseAssertDims(t, raw, testCase.dims)
		})
	}

	t.Run("fill-paints-center", func(t *testing.T) {
		t.Parallel()

		decl := "border-image-source:" + borderImageCaseURL(t) +
			";border-image-slice:4 fill;border-image-width:12pt;border-image-repeat:stretch;"

		ops, raw := borderImageCaseOps(t, borderImageCaseRules(decl))
		pageH := ops.MediaBoxes[0][3]

		want := borderImageCaseStretchWant(pageH, 12, 0)
		center := borderImageCaseCell(pageH, 12, 12,
			borderImageCaseBoxW-24, borderImageCaseBoxH-24)

		want = slices.Insert(want, 4, center)

		borderImageCaseAssertImages(t, ops.Images, want)

		if !borderImageCaseCornerColors(t, raw)[[3]byte{255, 255, 255}] {
			t.Errorf("fill did not paint the white center payload")
		}
	})
}

func TestPrintBorderImageCaseWidth(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name  string
		width string
		thick float64
	}{
		{"width-6pt", "6pt", 6},
		{"width-12pt-control", "12pt", 12},
		{"width-multiplier-half-of-12pt-border", "0.5", 6},
		// Percentages resolve against the corresponding 12pt border
		// width at paint time (row 100.2.6 task directive).
		{"width-percent-50-of-12pt-border", "50%", 6},
		{"width-percent-100-of-12pt-border", "100%", 12},
		{"width-auto-uses-border", "auto", 12},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			decl := "border-image-source:" + borderImageCaseURL(t) +
				";border-image-slice:4;border-image-width:" + testCase.width +
				";border-image-repeat:stretch;"

			ops, _ := borderImageCaseOps(t, borderImageCaseRules(decl))

			borderImageCaseAssertImages(t, ops.Images,
				borderImageCaseStretchWant(ops.MediaBoxes[0][3], testCase.thick, 0))
		})
	}

	t.Run("width-absent-uses-border", func(t *testing.T) {
		t.Parallel()

		decl := "border-image-source:" + borderImageCaseURL(t) +
			";border-image-slice:4;border-image-repeat:stretch;"

		ops, _ := borderImageCaseOps(t, borderImageCaseRules(decl))

		borderImageCaseAssertImages(t, ops.Images,
			borderImageCaseStretchWant(ops.MediaBoxes[0][3], borderImageCaseBorderPT, 0))
	})
}

func TestPrintBorderImageCaseOutset(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		outset string
		expand float64
	}{
		{"outset-6pt", "6pt", 6},
		{"outset-multiplier-half-of-12pt-width", "0.5", 6},
		// Percentages resolve against the corresponding 12pt border
		// width at paint time (row 100.2.2 task directive).
		{"outset-percent-50-of-12pt-border", "50%", 6},
		{"outset-percent-100-of-12pt-border", "100%", 12},
		{"outset-0-control", "0", 0},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			decl := "border-image-source:" + borderImageCaseURL(t) +
				";border-image-slice:4;border-image-width:12pt;border-image-outset:" + testCase.outset +
				";border-image-repeat:stretch;"

			ops, _ := borderImageCaseOps(t, borderImageCaseRules(decl))

			borderImageCaseAssertImages(t, ops.Images,
				borderImageCaseStretchWant(ops.MediaBoxes[0][3], 12, testCase.expand))
		})
	}
}

// borderImageCaseRepeatWant builds the tiled frame in paint order for a
// 12pt thickness: corners stay single cells, each edge repeats its 4x4
// middle slice at aspect-kept 12pt tiles, clipping the trailing partial.
func borderImageCaseRepeatWant(pageH, boxW float64) []pdf.ImageBox {
	const thick = 12.0

	innerW := boxW - 2*thick
	innerH := borderImageCaseBoxH - 2*thick
	tile := thick // 4x4 slice at 12pt across keeps a 12pt step along the edge

	var want []pdf.ImageBox

	want = append(want, borderImageCaseCell(pageH, 0, 0, thick, thick))

	for x := 0.0; x < innerW; x += tile {
		want = append(want, borderImageCaseCell(pageH, thick+x, 0, min(tile, innerW-x), thick))
	}

	want = append(want, borderImageCaseCell(pageH, thick+innerW, 0, thick, thick))

	for y := 0.0; y < innerH; y += tile {
		want = append(want, borderImageCaseCell(pageH, 0, thick+y, thick, min(tile, innerH-y)))
	}

	for y := 0.0; y < innerH; y += tile {
		want = append(want, borderImageCaseCell(pageH, thick+innerW, thick+y, thick, min(tile, innerH-y)))
	}

	want = append(want, borderImageCaseCell(pageH, 0, thick+innerH, thick, thick))

	for x := 0.0; x < innerW; x += tile {
		want = append(want, borderImageCaseCell(pageH, thick+x, thick+innerH, min(tile, innerW-x), thick))
	}

	want = append(want, borderImageCaseCell(pageH, thick+innerW, thick+innerH, thick, thick))

	return want
}

// borderImageCaseRoundWant builds the round frame: each edge rescales
// its natural tiles so an integer count fills the span exactly.
func borderImageCaseRoundWant(pageH, boxW, boxH, thick float64) []pdf.ImageBox {
	innerW, innerH := boxW-2*thick, boxH-2*thick
	hCount := int(math.Round(innerW / thick))
	vCount := int(math.Round(innerH / thick))
	hStep, vStep := innerW/float64(hCount), innerH/float64(vCount)

	want := make([]pdf.ImageBox, 0, 4+2*hCount+2*vCount)

	want = append(want, borderImageCaseCell(pageH, 0, 0, thick, thick))

	for i := range hCount {
		want = append(want, borderImageCaseCell(pageH, thick+float64(i)*hStep, 0, hStep, thick))
	}

	want = append(want, borderImageCaseCell(pageH, thick+innerW, 0, thick, thick))

	for i := range vCount {
		want = append(want, borderImageCaseCell(pageH, 0, thick+float64(i)*vStep, thick, vStep))
	}

	for i := range vCount {
		want = append(want, borderImageCaseCell(pageH, thick+innerW, thick+float64(i)*vStep, thick, vStep))
	}

	want = append(want, borderImageCaseCell(pageH, 0, thick+innerH, thick, thick))

	for i := range hCount {
		want = append(want, borderImageCaseCell(pageH, thick+float64(i)*hStep, thick+innerH, hStep, thick))
	}

	want = append(want, borderImageCaseCell(pageH, thick+innerW, thick+innerH, thick, thick))

	return want
}

// borderImageCaseSpaceWant builds the space frame: whole natural tiles
// with the leftover span distributed as even gaps, edges flush.
func borderImageCaseSpaceWant(pageH, boxW, boxH, thick float64) []pdf.ImageBox {
	innerW, innerH := boxW-2*thick, boxH-2*thick
	hCount := int(math.Floor(innerW / thick))
	vCount := int(math.Floor(innerH / thick))
	hGap, vGap := 0.0, 0.0

	if hCount > 1 {
		hGap = (innerW - float64(hCount)*thick) / float64(hCount-1)
	}

	if vCount > 1 {
		vGap = (innerH - float64(vCount)*thick) / float64(vCount-1)
	}

	want := make([]pdf.ImageBox, 0, 4+2*hCount+2*vCount)

	want = append(want, borderImageCaseCell(pageH, 0, 0, thick, thick))

	for i := range hCount {
		want = append(want, borderImageCaseCell(pageH, thick+float64(i)*(thick+hGap), 0, thick, thick))
	}

	want = append(want, borderImageCaseCell(pageH, thick+innerW, 0, thick, thick))

	for i := range vCount {
		want = append(want, borderImageCaseCell(pageH, 0, thick+float64(i)*(thick+vGap), thick, thick))
	}

	for i := range vCount {
		want = append(want, borderImageCaseCell(pageH, thick+innerW, thick+float64(i)*(thick+vGap), thick, thick))
	}

	want = append(want, borderImageCaseCell(pageH, 0, thick+innerH, thick, thick))

	for i := range hCount {
		want = append(want, borderImageCaseCell(pageH, thick+float64(i)*(thick+hGap), thick+innerH, thick, thick))
	}

	want = append(want, borderImageCaseCell(pageH, thick+innerW, thick+innerH, thick, thick))

	return want
}

// borderImageCaseCheckRepeatMode pins one repeat mode on the
// divisible box against the stretch frame corners.
func borderImageCaseCheckRepeatMode(t *testing.T, repeat string, pageH float64) {
	t.Helper()

	t.Run(repeat, func(t *testing.T) {
		t.Parallel()

		decl := "border-image-source:" + borderImageCaseURL(t) +
			";border-image-slice:4;border-image-width:12pt;border-image-repeat:" + repeat + ";"

		ops, _ := borderImageCaseOps(t, borderImageCaseRules(decl))

		// On this divisible box (spans 108x84, natural tile 12pt) all
		// three modes paint the same 36 tiles: 4 corners plus 9+9
		// horizontal and 7+7 vertical tiles. The non-dividing cases
		// below separate round rescaling from space distribution.
		borderImageCaseAssertImages(t, ops.Images,
			borderImageCaseRepeatWant(pageH, borderImageCaseBoxW))

		// Corners are byte-identical boxes to the stretch frame.
		for _, cornerIdx := range []int{0, 2, 5, 7} {
			want := borderImageCaseStretchWant(pageH, 12, 0)[cornerIdx]
			found := false

			for _, got := range ops.Images {
				if math.Abs(got.X-want.X) <= 0.01 && math.Abs(got.Y-want.Y) <= 0.01 &&
					math.Abs(got.W-want.W) <= 0.01 && math.Abs(got.H-want.H) <= 0.01 {
					found = true
				}
			}

			if !found {
				t.Errorf("%s: stretch corner %d %+v missing under %s", repeat, cornerIdx, want, repeat)
			}
		}
	})
}

// borderImageCaseCheckTwoValueRoundSpace pins round-space axes.
func borderImageCaseCheckTwoValueRoundSpace(t *testing.T, pageH float64) {
	t.Helper()

	t.Run("two-value-round-space-mixes-axes", func(t *testing.T) {
		t.Parallel()

		rules := "div{box-sizing:border-box;width:126pt;height:114pt;border:12pt solid #000;" +
			"border-image-source:" + borderImageCaseURL(t) +
			";border-image-slice:4;border-image-width:12pt;border-image-repeat:round space;}"

		ops, _ := borderImageCaseOps(t, rules)

		// Horizontal round: 9 tiles of 102/9pt. Vertical space: 7 whole
		// 12pt tiles. Total 4 corners + 18 + 14 = 36 images.
		if len(ops.Images) != 36 {
			t.Fatalf("round space images = %d, want 36", len(ops.Images))
		}

		firstTop := borderImageCaseCell(pageH, 12, 0, 102.0/9, 12)
		got := ops.Images[1]

		if math.Abs(got.X-firstTop.X) > 0.01 || math.Abs(got.W-firstTop.W) > 0.01 {
			t.Fatalf("first top tile = %+v, want %+v", got, firstTop)
		}

		firstLeft := borderImageCaseCell(pageH, 0, 12, 12, 12)
		got = ops.Images[11]

		if math.Abs(got.X-firstLeft.X) > 0.01 || math.Abs(got.Y-firstLeft.Y) > 0.01 ||
			math.Abs(got.W-firstLeft.W) > 0.01 || math.Abs(got.H-firstLeft.H) > 0.01 {
			t.Fatalf("first left tile = %+v, want %+v", got, firstLeft)
		}
	})
}

// borderImageCaseCheckStretchRound pins stretch-round axes.
func borderImageCaseCheckStretchRound(t *testing.T, pageH float64) {
	t.Helper()

	t.Run("two-value-stretch-round-keeps-horizontal-stretch", func(t *testing.T) {
		t.Parallel()

		rules := "div{box-sizing:border-box;width:126pt;height:114pt;border:12pt solid #000;" +
			"border-image-source:" + borderImageCaseURL(t) +
			";border-image-slice:4;border-image-width:12pt;border-image-repeat:stretch round;}"

		ops, _ := borderImageCaseOps(t, rules)

		// Top/bottom stretch as single 102pt cells; left/right round
		// in 8 tiles of 90/8pt. Total 4 corners + 2 + 16 = 22 images.
		if len(ops.Images) != 22 {
			t.Fatalf("stretch round images = %d, want 22", len(ops.Images))
		}

		topEdge := borderImageCaseCell(pageH, 12, 0, 102, 12)
		got := ops.Images[1]

		if math.Abs(got.X-topEdge.X) > 0.01 || math.Abs(got.W-topEdge.W) > 0.01 {
			t.Fatalf("stretched top edge = %+v, want %+v", got, topEdge)
		}
	})
}

func TestPrintBorderImageCaseRepeat(t *testing.T) {
	t.Parallel()

	stretch, _ := borderImageCaseOps(t, borderImageCaseRules(borderImageCaseLonghands(t, "")))
	pageH := stretch.MediaBoxes[0][3]
	borderImageCaseAssertImages(t, stretch.Images, borderImageCaseStretchWant(pageH, 12, 0))

	for _, repeat := range []string{"repeat", "round", "space"} {
		borderImageCaseCheckRepeatMode(t, repeat, pageH)
	}

	// Non-dividing spans separate the modes (126x114 box, spans 102x90,
	// natural tile 12pt): round rescales to 9x8 tiles, space fits 8x7
	// whole tiles with even gaps, repeat clips a trailing partial.
	for _, testCase := range []struct {
		name   string
		repeat string
		want   func(pageH float64) []pdf.ImageBox
	}{
		{"round-rescales", "round", func(pageH float64) []pdf.ImageBox {
			return borderImageCaseRoundWant(pageH, 126, 114, 12)
		}},
		{"space-distributes", "space", func(pageH float64) []pdf.ImageBox {
			return borderImageCaseSpaceWant(pageH, 126, 114, 12)
		}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rules := "div{box-sizing:border-box;width:126pt;height:114pt;border:12pt solid #000;" +
				"border-image-source:" + borderImageCaseURL(t) +
				";border-image-slice:4;border-image-width:12pt;border-image-repeat:" + testCase.repeat + ";}"

			ops, _ := borderImageCaseOps(t, rules)

			borderImageCaseAssertImages(t, ops.Images, testCase.want(pageH))
		})
	}

	borderImageCaseCheckTwoValueRoundSpace(t, pageH)

	borderImageCaseCheckStretchRound(t, pageH)

	borderImageCaseCheckRepeatClips(t, pageH)
}

// borderImageCaseCheckRepeatClips pins the clipped partial
// tile payloads under repeat.
func borderImageCaseCheckRepeatClips(t *testing.T, pageH float64) {
	t.Helper()

	t.Run("repeat-clips-partial-tile", func(t *testing.T) {
		t.Parallel()

		rules := "div{box-sizing:border-box;width:126pt;height:108pt;border:12pt solid #000;" +
			"border-image-source:" + borderImageCaseURL(t) +
			";border-image-slice:4;border-image-width:12pt;border-image-repeat:repeat;}"

		ops, raw := borderImageCaseOps(t, rules)

		// Horizontal span is 102pt: eight full 12pt tiles plus a 6pt
		// trailing tile clipped to the leading 2px of the 4px slice.
		borderImageCaseAssertImages(t, ops.Images, borderImageCaseRepeatWant(pageH, 126))

		clipped := 0

		for _, payload := range borderImageCasePayloads(t, raw) {
			if payload.width == 2 && payload.height == 4 {
				clipped++
			}
		}

		if clipped != 2 {
			t.Fatalf("clipped 2x4 payloads = %d, want top and bottom partial tiles", clipped)
		}
	})
}

func TestPrintBorderImageCaseShorthand(t *testing.T) {
	t.Parallel()

	longhand, _ := borderImageCaseOps(t, borderImageCaseRules(borderImageCaseLonghands(t, "")))
	pageH := longhand.MediaBoxes[0][3]

	t.Run("shorthand-equals-split-longhands", func(t *testing.T) {
		t.Parallel()

		decl := "border-image:" + borderImageCaseURL(t) + " 4 / 12pt / 0 stretch;"
		ops, raw := borderImageCaseOps(t, borderImageCaseRules(decl))

		borderImageCaseAssertImages(t, ops.Images, borderImageCaseStretchWant(pageH, 12, 0))
		borderImageCaseAssertDims(t, raw, [][2]int{
			{4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4},
		})

		if len(ops.Images) == len(longhand.Images) {
			borderImageCaseAssertImages(t, ops.Images, longhand.Images)
		}
	})

	t.Run("shorthand-outset-and-repeat-sections", func(t *testing.T) {
		t.Parallel()

		decl := "border-image:" + borderImageCaseURL(t) + " 4 / 12pt / 6pt repeat;"
		ops, _ := borderImageCaseOps(t, borderImageCaseRules(decl))

		// Outset 6pt grows the outer box to 144x120; horizontal span 120
		// tiles in 10 steps of 12pt, vertical span 96 in 8 steps.
		if len(ops.Images) != 40 {
			t.Fatalf("shorthand outset+repeat images = %d, want 40 (4 corners + 20 + 16 tiles)", len(ops.Images))
		}

		first := borderImageCaseCell(pageH, -6, -6, 12, 12)
		got := ops.Images[0]

		if math.Abs(got.X-first.X) > 0.01 || math.Abs(got.Y-first.Y) > 0.01 ||
			math.Abs(got.W-first.W) > 0.01 || math.Abs(got.H-first.H) > 0.01 {
			t.Fatalf("first shorthand cell = %+v, want %+v", got, first)
		}

		last := borderImageCaseCell(pageH, 126, 102, 12, 12)
		got = ops.Images[len(ops.Images)-1]

		if math.Abs(got.X-last.X) > 0.01 || math.Abs(got.Y-last.Y) > 0.01 {
			t.Fatalf("last shorthand cell = %+v, want at %+v", got, last)
		}
	})

	borderImageCaseCheckShorthandTail(t, pageH)
}

// borderImageCaseCheckShorthandTail pins the gradient-source and
// none shorthand cases.
func borderImageCaseCheckShorthandTail(t *testing.T, pageH float64) {
	t.Helper()

	t.Run("shorthand-gradient-source", func(t *testing.T) {
		t.Parallel()

		decl := "border-image:linear-gradient(#c0392b,#2980b9) 4 / 12pt stretch;"
		ops, _ := borderImageCaseOps(t, borderImageCaseRules(decl))

		borderImageCaseAssertImages(t, ops.Images, borderImageCaseStretchWant(pageH, 12, 0))
	})

	t.Run("shorthand-none", func(t *testing.T) {
		t.Parallel()

		ops, _ := borderImageCaseOps(t, borderImageCaseRules("border-image:none;"))

		if len(ops.Images) != 0 {
			t.Fatalf("border-image:none images = %v, want none", ops.Images)
		}
	})
}

func TestPrintBorderImageCaseMalformed(t *testing.T) {
	t.Parallel()

	// Each case puts one bogus declaration after a valid one for the same
	// property. The valid geometry must survive. These pin the missing
	// cascade gate: validCascadeValue has no border-image case, so the
	// bogus winner currently displaces the valid one before apply runs.
	for _, testCase := range []struct {
		name          string
		valid         string
		bogus         string
		thick, expand float64
		sliceDims     [][2]int
	}{
		{
			name:  "slice-bogus",
			valid: "border-image-slice:2;",
			bogus: "border-image-slice:bogus;",
			thick: 12, expand: 0,
			sliceDims: [][2]int{{2, 2}, {2, 2}, {2, 2}, {2, 2}, {8, 2}, {8, 2}, {2, 8}, {2, 8}},
		},
		{
			name:  "width-bogus",
			valid: "border-image-width:6pt;",
			bogus: "border-image-width:bogus;",
			thick: 6, expand: 0,
		},
		{
			name:  "outset-bogus",
			valid: "border-image-outset:6pt;",
			bogus: "border-image-outset:bogus;",
			thick: 12, expand: 6,
		},
		{
			name:  "source-bogus",
			valid: "border-image-source:" + borderImageCaseURL(t) + ";",
			bogus: "border-image-source:bogus;",
			thick: 12, expand: 0,
			sliceDims: [][2]int{{4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}, {4, 4}},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			base := "border-image-source:" + borderImageCaseURL(t) +
				";border-image-slice:4;border-image-width:12pt;border-image-outset:0;" +
				"border-image-repeat:stretch;"

			if testCase.name == "source-bogus" {
				base = "border-image-slice:4;border-image-width:12pt;border-image-repeat:stretch;"
			}

			ops, raw := borderImageCaseOps(t, borderImageCaseRules(base+testCase.valid+testCase.bogus))

			borderImageCaseAssertImages(t, ops.Images,
				borderImageCaseStretchWant(ops.MediaBoxes[0][3], testCase.thick, testCase.expand))

			if testCase.sliceDims != nil {
				borderImageCaseAssertDims(t, raw, testCase.sliceDims)
			}
		})
	}

	borderImageCaseCheckMalformedTail(t)
}

// borderImageCaseCheckMalformedTail pins repeat-bogus and
// shorthand-bogus preservation.
func borderImageCaseCheckMalformedTail(t *testing.T) {
	t.Helper()

	t.Run("repeat-bogus", func(t *testing.T) {
		t.Parallel()

		decl := "border-image-source:" + borderImageCaseURL(t) +
			";border-image-slice:4;border-image-width:12pt;" +
			"border-image-repeat:repeat;border-image-repeat:bogus;"

		ops, _ := borderImageCaseOps(t, borderImageCaseRules(decl))

		borderImageCaseAssertImages(t, ops.Images,
			borderImageCaseRepeatWant(ops.MediaBoxes[0][3], borderImageCaseBoxW))
	})

	t.Run("shorthand-bogus", func(t *testing.T) {
		t.Parallel()

		decl := "border-image:" + borderImageCaseURL(t) + " 4 / 12pt / 0 stretch;" +
			"border-image:bogus bogus;"

		ops, _ := borderImageCaseOps(t, borderImageCaseRules(decl))

		borderImageCaseAssertImages(t, ops.Images,
			borderImageCaseStretchWant(ops.MediaBoxes[0][3], 12, 0))
	})
}
