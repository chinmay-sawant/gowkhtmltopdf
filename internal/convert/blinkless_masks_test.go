package convert

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const maskAfterText = "after"

// Phase 101.5 (rows 101.5.1-101.5.18): CSS mask properties.
//
// Status: HTML element masks now paint end to end. A masked element
// creates a blend group carrying a pre-composited DeviceGray raster
// (internal/layout/blend_group.go softMaskForStyle, built from
// resolveMaskLayers + maskSampleAlpha + composeMaskAlphas in
// mask_props.go), and the PDF painter emits it as an ExtGState
// /SMask << /S /Alpha /G ... >> wrapping the group form Do (the
// soft-mask writer in internal/pdf/soft_mask.go). The tests below
// sample the embedded DeviceGray raster directly and assert the
// alphas recorded here.
//
// Sampled-alpha expectations for the two-layer fixture. Mask A is
// opaque white on the left half and transparent on the right. Mask B
// is transparent on the left and white at alpha 128/255 (~0.502) on
// the right. Overlap and disjoint areas under mask-composite:
//
//	add (source-over):       left 1, right 0.502
//	subtract (A minus B):    left 1, right 0
//	intersect:               left 0, right 0
//	exclude:                 left 1, right 0.502
//
// Luminance mode with a solid red (255,0,0,255) image instead:
// alpha mode samples 1, luminance samples 0.2126 (upstream
// svg maskPixelAlpha coefficients, maskSampleAlpha).
//
// Placement (phase 101.5.1/.2/.6/.7/.8/.9) landed in
// internal/layout/mask_place.go: the geometry longhands now move
// the raster, and blinkless_mask_placement_test.go pins each one
// with coordinate probes. The contain case below is the visible
// flip: a centered 48pt tile on the 96pt box leaves both edge
// samples transparent. Remaining limits the assertions do not
// hide: inline-element masks create no group (pushInlineBlend
// ignores mask), the image rasterizer ignores group masks, and
// the SVG <mask> baseline at the bottom is unchanged.

// maskLayerPNG encodes an 8 by 8 image whose left half is left and
// right half is right, as a base64 data URI.
func maskLayerPNG(t *testing.T, left, right color.NRGBA) string {
	t.Helper()

	const w, h = 8, 8

	img := image.NewNRGBA(image.Rect(0, 0, w, h))

	for y := range h {
		for x := range w {
			if x < w/2 {
				img.SetNRGBA(x, y, left)
			} else {
				img.SetNRGBA(x, y, right)
			}
		}
	}

	var buf bytes.Buffer

	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}

	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// maskLayerRender renders rules+body on one uncompressed A4 page and
// returns the raw PDF bytes plus the PageOps record.
func maskLayerRender(t *testing.T, rules, body string) ([]byte, *pdf.PageOps) {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false
	req.Global.UseCompression = false

	raw := runPDF(t, req)
	ops, err := pdf.ParsePageOps(raw)

	if err != nil {
		t.Fatal(err)
	}

	if ops.Pages != 1 {
		t.Fatalf("expected one page, got %d", ops.Pages)
	}

	return raw, ops
}

const maskLayerBody = `<div class="m"></div><div>after</div>`

const maskLayerBase = ".m{width:96pt;height:48pt;background:red}"

// maskLayerControl renders the unmasked fixture and pins its shape:
// one red 96x48 fill at the origin, the "after" sibling text, and
// no soft mask anywhere.
func maskLayerControl(t *testing.T) *pdf.PageOps {
	t.Helper()

	raw, ops := maskLayerRender(t, maskLayerBase, maskLayerBody)
	if len(ops.Fills) != 1 || ops.Fills[0].Color != [3]float64{1, 0, 0} ||
		ops.Fills[0].W != 96 || ops.Fills[0].H != 48 {
		t.Fatalf("control fills = %v, want one red 96x48 fill", ops.Fills)
	}

	if len(ops.Texts) != 1 || ops.Texts[0].Text != maskAfterText {
		t.Fatalf("control texts = %v, want the after sibling", ops.Texts)
	}

	if strings.Contains(string(raw), "/SMask") {
		t.Fatalf("unmasked control carries a soft mask: %q", raw)
	}

	return ops
}

var (
	maskGrayImageRE = regexp.MustCompile(`/Width (\d+) /Height (\d+) /ColorSpace /DeviceGray`)
	maskLengthRE    = regexp.MustCompile(`/Length (\d+)`)
	maskGSWrapRE    = regexp.MustCompile(`/sm\d+ gs`)
)

// maskGrayParseDims parses the mask image width, height and stream
// length from its dictionary match indices.
func maskGrayParseDims(t *testing.T, text string, match []int) (int, int, int) {
	t.Helper()

	width, err := strconv.Atoi(text[match[2]:match[3]])
	if err != nil {
		t.Fatal(err)
	}

	height, err := strconv.Atoi(text[match[4]:match[5]])
	if err != nil {
		t.Fatal(err)
	}

	lengthMatch := maskLengthRE.FindStringSubmatchIndex(text[match[1]:])
	if lengthMatch == nil {
		t.Fatalf("mask image has no /Length: %q", text[match[0]:match[0]+200])
	}

	length, err := strconv.Atoi(text[match[1]+lengthMatch[2] : match[1]+lengthMatch[3]])
	if err != nil {
		t.Fatal(err)
	}

	return width, height, length
}

// maskGraySamples extracts the unique DeviceGray image raster from
// the PDF (the soft-mask alpha carrier) and returns the sampled
// alpha (0..1) just inside the left and right halves of its middle
// row.
func maskGraySamples(t *testing.T, raw []byte) (float64, float64) {
	t.Helper()

	text := string(raw)
	matches := maskGrayImageRE.FindAllStringSubmatchIndex(text, -1)

	if len(matches) != 1 {
		t.Fatalf("want exactly one DeviceGray mask image, got %d", len(matches))
	}

	match := matches[0]

	width, height, length := maskGrayParseDims(t, text, match)

	streamAt := bytes.Index(raw[match[1]:], []byte("\nstream\n"))
	if streamAt < 0 {
		t.Fatalf("mask image stream not found")
	}

	start := match[1] + streamAt + len("\nstream\n")
	if start+length > len(raw) {
		t.Fatalf("mask stream of %d bytes runs past EOF", length)
	}

	reader, err := zlib.NewReader(bytes.NewReader(raw[start : start+length]))
	if err != nil {
		t.Fatal(err)
	}

	gray, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}

	if len(gray) != width*height {
		t.Fatalf("mask raster = %d bytes, want %d (%dx%d)", len(gray), width*height, width, height)
	}

	row := height / 2
	leftX, rightX := 1, width-2

	if width == 1 {
		leftX, rightX = 0, 0
	}

	left := float64(gray[row*width+leftX]) / 255
	right := float64(gray[row*width+rightX]) / 255

	return left, right
}

// assertMaskLayerHard checks one masked declaration end to end: the
// fill and sibling match the control, a soft mask wraps the group
// form, and the sampled left/right alphas land on the expectations.
func assertMaskLayerHard(
	t *testing.T, decl, maskA, maskB, maskRed string, control *pdf.PageOps, wantLeft, wantRight float64,
) {
	t.Helper()

	decl = strings.NewReplacer("$Red", maskRed, "$A", maskA, "$B", maskB).Replace(decl)
	raw, ops := maskLayerRender(t, maskLayerBase+"div.m{"+decl+"}", maskLayerBody)

	if !slices.Equal(ops.Fills, control.Fills) {
		t.Errorf("%s: fills %v differ from control %v", decl, ops.Fills, control.Fills)
	}

	if len(ops.Texts) != 1 || ops.Texts[0].Text != maskAfterText || ops.Texts[0].Y != control.Texts[0].Y {
		t.Errorf("%s: sibling text %v, want after at %v", decl, ops.Texts, control.Texts)
	}

	if !strings.Contains(string(raw), "/SMask") || !strings.Contains(string(raw), "/S /Alpha") {
		t.Errorf("%s: PDF carries no /S /Alpha soft mask", decl)
	}

	if !maskGSWrapRE.Match(raw) {
		t.Errorf("%s: no soft-mask gs wraps the group form", decl)
	}

	assertMaskLayerSamples(t, decl, raw, wantLeft, wantRight)
}

// assertMaskLayerSamples pins the sampled left/right alphas from
// the soft-mask raster against the expectations.
func assertMaskLayerSamples(t *testing.T, decl string, raw []byte, wantLeft, wantRight float64) {
	t.Helper()

	left, right := maskGraySamples(t, raw)

	if diff := left - wantLeft; diff < -0.01 || diff > 0.01 {
		t.Errorf("%s: left sampled alpha %.3f, want %.3f", decl, left, wantLeft)
	}

	if diff := right - wantRight; diff < -0.01 || diff > 0.01 {
		t.Errorf("%s: right sampled alpha %.3f, want %.3f", decl, right, wantRight)
	}
}

// TestPrintMaskLayerOpenRows asserts every 101.5 row spelling
// against the sampled-alpha expectations (name retained from the
// Open pin phase; the rows are no longer Open). Mask A/B are
// partially transparent data-URI PNGs: left 1 / right 0 for A,
// left 0 / right 0.502 for B.
func TestPrintMaskLayerOpenRows(t *testing.T) {
	t.Parallel()

	maskA := maskLayerPNG(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 0})

	maskB := maskLayerPNG(t, color.NRGBA{R: 255, G: 255, B: 255, A: 0},
		color.NRGBA{R: 255, G: 255, B: 255, A: 128})

	maskRed := maskLayerPNG(t, color.NRGBA{R: 255, A: 255},
		color.NRGBA{R: 255, A: 255})

	control := maskLayerControl(t)

	const half = 128.0 / 255.0 // B right half alpha

	cases := []struct {
		decl      string
		wantLeft  float64
		wantRight float64
	}{
		// 101.5.4 mask-image, two partially transparent layers
		// (default add + match-source raster alpha).
		{"mask-image:url($A),url($B);", 1, half},
		// 101.5.11 / 101.5.14 -webkit-mask shorthand and image alias.
		{"-webkit-mask-image:url($A),url($B);", 1, half},
		{"-webkit-mask:url($A) alpha;", 1, 0},
		// 101.5.1 mask shorthand with position, size, repeat, mode.
		{"mask:url($A) 0 0 / cover no-repeat alpha;", 1, 0},
		// 101.5.5 mask-mode alpha (sample A then B), 101.5.10 mask-type.
		// White A: luminance and alpha coincide (1, 0) either way.
		{"mask-image:url($A),url($B);mask-mode:alpha,alpha;", 1, half},
		{"mask-image:url($A);mask-type:luminance;", 1, 0},
		// Luminance vs alpha on the solid red image: alpha keeps 1,
		// luminance drops both halves to 0.2126.
		{"mask-image:url($Red);mask-mode:luminance;", 0.2126, 0.2126},
		{"mask-image:url($Red);mask-mode:alpha;", 1, 1},
		// 101.5.3 mask-composite and 101.5.13 -webkit-mask-composite.
		{"mask-image:url($A),url($B);mask-composite:add;", 1, half},
		{"mask-image:url($A),url($B);mask-composite:subtract;", 1, 0},
		{"mask-image:url($A),url($B);mask-composite:intersect;", 0, 0},
		{"mask-image:url($A),url($B);mask-composite:exclude;", 1, half},
		{"mask-image:url($A),url($B);-webkit-mask-composite:source-over;", 1, half},
		{"mask-image:url($A),url($B);-webkit-mask-composite:source-in;", 0, 0},
		// 101.5.7 mask-position, 101.5.8 mask-repeat, 101.5.9 mask-size:
		// placement applied. Contain scales the 8x8 A raster to a
		// 48x48pt tile and 50% 50% centers it at x=24..72 on the
		// 96pt box, so both edge samples fall outside the tile.
		{"mask-image:url($A);mask-position:50% 50%;mask-repeat:no-repeat;mask-size:contain;", 0, 0},
		// 101.5.6/101.5.2 origin/clip with no border or padding on
		// the box: padding-box and content-box equal border-box,
		// so the unmoved A raster (1, 0) still holds. The chrome
		// cases that separate the boxes live in the placement tests.
		{"mask-image:url($A);mask-origin:padding-box;mask-clip:content-box;", 1, 0},
		// 101.5.12, .15, .16, .17, .18 -webkit- longhand aliases.
		{"-webkit-mask-image:url($A);-webkit-mask-clip:border-box;" +
			"-webkit-mask-origin:border-box;-webkit-mask-position:0 0;" +
			"-webkit-mask-repeat:repeat;-webkit-mask-size:auto;", 1, 0},
		// Alias order: the later declaration wins in both directions.
		{"mask-image:url($A);-webkit-mask-image:url($B);", 0, half},
		{"-webkit-mask-image:url($B);mask-image:url($A);", 1, 0},
		// Malformed values preserve the earlier winner.
		{"mask-image:url($A);mask-image:not-an-image();", 1, 0},
		{"mask-image:url($A),url($B);mask-mode:alpha;mask-mode:bogus;", 1, half},
		{"mask-image:url($A),url($B);mask-composite:add;mask-composite:source-over-bogus;", 1, half},
		{"mask:url($A) alpha;mask:totally-bogus;", 1, 0},
	}

	for _, tc := range cases {
		assertMaskLayerHard(t, tc.decl, maskA, maskB, maskRed, control, tc.wantLeft, tc.wantRight)
	}
}

// TestPrintMaskLayerMissingResourceTerminates checks the 101.5
// missing-resource case: a mask layer that cannot be fetched
// resolves to a fully transparent layer. The conversion completes,
// the fill op and the following sibling are intact in the stream,
// a transparent soft mask is emitted, and nothing hangs.
func TestPrintMaskLayerMissingResourceTerminates(t *testing.T) {
	t.Parallel()

	control := maskLayerControl(t)

	for _, decl := range []string{
		"mask-image:url(no-such-mask.png);",
		"mask-image:url(no-such-mask.png),url(also-missing.png);mask-mode:luminance;",
		"-webkit-mask-image:url(no-such-mask.png);",
		"mask:url(no-such-mask.png) luminance;",
		"mask-image:url(mask.svg#missing);",
	} {
		raw, ops := maskLayerRender(t, maskLayerBase+"div.m{"+decl+"}", maskLayerBody)

		if !slices.Equal(ops.Fills, control.Fills) {
			t.Errorf("%s: fills %v differ from control %v", decl, ops.Fills, control.Fills)
		}

		if len(ops.Texts) != 1 || ops.Texts[0].Text != maskAfterText || ops.Texts[0].Y != control.Texts[0].Y {
			t.Errorf("%s: sibling text %v, want after at %v", decl, ops.Texts, control.Texts)
		}

		if !strings.Contains(string(raw), "/SMask") {
			t.Errorf("%s: missing mask resource emitted no soft mask", decl)

			continue
		}

		left, right := maskGraySamples(t, raw)
		if left > 0.01 || right > 0.01 {
			t.Errorf("%s: missing-resource samples = %.3f, %.3f, want transparent", decl, left, right)
		}
	}
}

// TestPrintMaskLayerSVGMaskBaseline pins the masked-svg.html baseline
// from plans/0.2.7/96-canonical-blinkless.md: the SVG <mask> keeps
// the right half of the green rect visible (both halves green)
// because the local SVG painter ignores mask references. Text order
// around the SVG is unaffected. Row 101.5.10 (mask-type on the SVG
// mask element) stays Open with this example.
func TestPrintMaskLayerSVGMaskBaseline(t *testing.T) {
	t.Parallel()

	body := `<div>Mask start</div>` +
		`<svg width="96" height="48" viewBox="0 0 96 48" xmlns="http://www.w3.org/2000/svg">` +
		`<defs><mask id="left"><rect width="48" height="48" fill="white"/></mask></defs>` +
		`<rect width="96" height="48" fill="#008040" mask="url(#left)"/></svg>` +
		`<div>Mask end</div>`

	rules := "body{font:12pt sans-serif}"

	raw, ops := maskLayerRender(t, rules, body)

	if len(ops.Texts) != 2 || ops.Texts[0].Text != "Mask start" || ops.Texts[1].Text != "Mask end" {
		t.Fatalf("texts = %v, want Mask start then Mask end", ops.Texts)
	}

	// Inline SVG never emits fill ops: buildInlineSVG serializes the
	// subtree and rasterizes it to one OpImage
	// (internal/layout/layout_svg.go buildInlineSVG), so the green
	// rect has no FillRect to find - the earlier fill-based pin
	// could never pass on this path. The used size is the 96x48
	// attribute size converted at 0.75pt per CSS px (72x36), and
	// the image covers it whole: the SVG mask reference produces
	// no clip and no soft mask, which is the Open pin below.
	if len(ops.Fills) != 0 {
		t.Fatalf("inline svg emitted fill ops %v, want raster image only", ops.Fills)
	}

	found := false

	for _, img := range ops.Images {
		if img.W == 72 && img.H == 36 {
			found = true
		}
	}

	if !found {
		t.Fatalf("inline svg image 72x36 missing from %v", ops.Images)
	}

	// Flipped baseline (plans/0.2.7/99-svg-test-decisions.md): the SVG mask
	// element is rasterized into the inline SVG image, so the half the mask
	// hides becomes transparent pixels and the image carries an /SMask.
	if !strings.Contains(string(raw), "/SMask") {
		t.Errorf("SVG mask raster carries no /SMask; the masked half should be transparent")
	}
}
