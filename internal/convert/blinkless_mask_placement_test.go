package convert

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Phase 101.5 placement rows (101.5.1 mask shorthand tokens,
// 101.5.2 mask-clip, 101.5.6 mask-origin, 101.5.7 mask-position,
// 101.5.8 mask-repeat, 101.5.9 mask-size): each test renders a red
// box under an alpha-fading white gradient mask, then probes the
// embedded DeviceGray soft-mask raster at stated canvas points
// (1 pixel per point on these fixtures) and the soft-mask form
// BBox placement in the PDF. Control and changed differ by one
// declaration. Gradient alpha runs 1 to 0 across the tile width,
// sampled at pixel centers, so alpha(x) inside a tile starting at
// X with width W is 1 - (x - X + 0.5) / W within 0.03.

const maskPlaceGradient = "linear-gradient(to right, rgba(255,255,255,1), rgba(255,255,255,0))"

const maskPlaceGradientDown = "linear-gradient(to bottom, rgba(255,255,255,1), rgba(255,255,255,0))"

const maskPlaceChromeBase = ".m{width:96pt;height:48pt;background:red;border:12pt solid black;padding:12pt}"

// maskPlaceGrayDims parses the mask image width, height and stream
// length from its dictionary match indices.
func maskPlaceGrayDims(t *testing.T, text string, match []int) (int, int, int) {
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
		t.Fatalf("mask image has no /Length")
	}

	length, err := strconv.Atoi(text[match[1]+lengthMatch[2] : match[1]+lengthMatch[3]])
	if err != nil {
		t.Fatal(err)
	}

	return width, height, length
}

// maskPlaceGray extracts the unique DeviceGray soft-mask raster.
func maskPlaceGray(t *testing.T, raw []byte) (int, int, []byte) {
	t.Helper()

	var (
		width, height int
		gray          []byte
	)

	text := string(raw)
	matches := maskGrayImageRE.FindAllStringSubmatchIndex(text, -1)

	if len(matches) != 1 {
		t.Fatalf("want exactly one DeviceGray mask image, got %d", len(matches))
	}

	match := matches[0]

	width, height, length := maskPlaceGrayDims(t, text, match)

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

	gray, err = io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}

	if len(gray) != width*height {
		t.Fatalf("mask raster = %d bytes, want %d (%dx%d)", len(gray), width*height, width, height)
	}

	return width, height, gray
}

// maskAlphaAt probes the placed raster at canvas point (x, y) in
// points. The fixtures keep 1 pixel per point, so the point is
// also the pixel index.
func maskAlphaAt(t *testing.T, width, height int, gray []byte, x, y int) float64 {
	t.Helper()

	if x < 0 || x >= width || y < 0 || y >= height {
		t.Fatalf("probe (%d,%d) outside mask raster %dx%d", x, y, width, height)
	}

	return float64(gray[y*width+x]) / 255
}

func assertMaskAlpha(t *testing.T, label string, got, want float64) {
	t.Helper()

	if diff := got - want; diff < -0.03 || diff > 0.03 {
		t.Errorf("%s: alpha %.3f, want %.3f", label, got, want)
	}
}

var (
	maskFormBBoxRE = regexp.MustCompile(`/BBox \[([-\d.]+) ([-\d.]+) ([-\d.]+) ([-\d.]+)\] /Group << /S /Transparency ` +
		`/CS /DeviceGray >>`)
	maskFormCMRE = regexp.MustCompile(`([\d.]+) 0 0 ([\d.]+) ([-\d.]+) ([-\d.]+) cm\n/Im0 Do`)
)

// maskPlaceFormBBox returns the soft-mask form BBox and its image
// cm matrix as printed in the PDF streams.
func maskPlaceFormBBox(t *testing.T, raw []byte) ([4]float64, [4]float64) {
	t.Helper()

	var bbox, cm [4]float64

	text := string(raw)
	match := maskFormBBoxRE.FindStringSubmatch(text)

	if match == nil {
		t.Fatalf("soft-mask form BBox not found")
	}

	for idx := range 4 {
		value, err := strconv.ParseFloat(match[idx+1], 64)
		if err != nil {
			t.Fatal(err)
		}

		bbox[idx] = value
	}

	cmMatch := maskFormCMRE.FindStringSubmatch(text)
	if cmMatch == nil {
		t.Fatalf("soft-mask form cm not found")
	}

	for idx := range 4 {
		value, err := strconv.ParseFloat(cmMatch[idx+1], 64)
		if err != nil {
			t.Fatal(err)
		}

		cm[idx] = value
	}

	return bbox, cm
}

// assertMaskFormPlace pins the soft-mask form placement: BBox
// width/height and the image cm scale match the element border
// box, and BBox x0 is the canvas x0 (fixtures sit at the origin
// with zero page margins, so PDF x equals canvas x).
func assertMaskFormPlace(t *testing.T, label string, raw []byte, wantW, wantH float64) {
	t.Helper()

	bbox, cm := maskPlaceFormBBox(t, raw)

	if diff := bbox[2] - bbox[0] - wantW; diff < -0.01 || diff > 0.01 {
		t.Errorf("%s: form BBox width %.2f, want %.2f (%v)", label, bbox[2]-bbox[0], wantW, bbox)
	}

	if diff := bbox[3] - bbox[1] - wantH; diff < -0.01 || diff > 0.01 {
		t.Errorf("%s: form BBox height %.2f, want %.2f (%v)", label, bbox[3]-bbox[1], wantH, bbox)
	}

	if bbox[0] != 0 {
		t.Errorf("%s: form BBox x0 = %v, want 0 at the canvas origin", label, bbox[0])
	}

	assertMaskFormCM(t, label, bbox, cm, wantW, wantH)
}

// assertMaskFormCM pins the form cm scale and x against the BBox.
func assertMaskFormCM(t *testing.T, label string, bbox, cm [4]float64, wantW, wantH float64) {
	t.Helper()

	if diff := cm[0] - wantW; diff < -0.01 || diff > 0.01 {
		t.Errorf("%s: form cm width %.2f, want %.2f", label, cm[0], wantW)
	}

	if diff := cm[1] - wantH; diff < -0.01 || diff > 0.01 {
		t.Errorf("%s: form cm height %.2f, want %.2f", label, cm[1], wantH)
	}

	if cm[2] != bbox[0] {
		t.Errorf("%s: form cm x %.2f differs from BBox x0 %.2f", label, cm[2], bbox[0])
	}
}

// maskPlaceRender renders base+decl on the red box fixture and
// returns the PDF plus a probe closure over its mask raster.
func maskPlaceRender(t *testing.T, base, decl string) ([]byte, func(x, y int) float64) {
	t.Helper()

	raw, ops := maskLayerRender(t, base+"div.m{"+decl+"}", maskLayerBody)

	foundRed := false

	for _, fill := range ops.Fills {
		if fill.Color == [3]float64{1, 0, 0} {
			foundRed = true
		}
	}

	if !foundRed {
		t.Fatalf("%s: no red fill under the mask in %v", decl, ops.Fills)
	}

	if !strings.Contains(string(raw), "/S /Alpha") {
		t.Fatalf("%s: PDF carries no /S /Alpha soft mask", decl)
	}

	width, height, gray := maskPlaceGray(t, raw)

	return raw, func(x, y int) float64 {
		return maskAlphaAt(t, width, height, gray, x, y)
	}
}

// TestPrintMaskPlacementSize pins 101.5.9: mask-size scales the
// gradient tile. Auto (gradient) fills the 96pt origin box; a
// 48pt tile fades twice as fast and ends at x=48 under no-repeat.
func TestPrintMaskPlacementSize(t *testing.T) {
	t.Parallel()

	controlRaw, control := maskPlaceRender(t, maskLayerBase,
		"mask-image:"+maskPlaceGradient+";mask-repeat:no-repeat;")
	assertMaskAlpha(t, "control x=10", control(10, 24), 1-10.5/96)
	assertMaskAlpha(t, "control x=60", control(60, 24), 1-60.5/96)
	assertMaskFormPlace(t, "control", controlRaw, 96, 48)

	_, changed := maskPlaceRender(t, maskLayerBase,
		"mask-image:"+maskPlaceGradient+";mask-repeat:no-repeat;mask-size:48pt 48pt;")
	assertMaskAlpha(t, "size x=10", changed(10, 24), 1-10.5/48)
	assertMaskAlpha(t, "size x=60 outside tile", changed(60, 24), 0)

	_, explicitAuto := maskPlaceRender(t, maskLayerBase,
		"mask-image:"+maskPlaceGradient+";mask-repeat:no-repeat;mask-size:auto;")
	assertMaskAlpha(t, "auto x=60 equals control", explicitAuto(60, 24), 1-60.5/96)

	_, malformed := maskPlaceRender(t, maskLayerBase,
		"mask-image:"+maskPlaceGradient+";mask-repeat:no-repeat;mask-size:48pt 48pt;mask-size:bogus!!;")
	assertMaskAlpha(t, "malformed size keeps 48pt x=60", malformed(60, 24), 0)
	assertMaskAlpha(t, "malformed size keeps 48pt x=10", malformed(10, 24), 1-10.5/48)
}

// TestPrintMaskPlacementPosition pins 101.5.7: mask-position
// offsets the tile inside the origin box. 100% lands where 48pt
// lands because the free space is 96-48=48pt.
func TestPrintMaskPlacementPosition(t *testing.T) {
	t.Parallel()

	base := "mask-image:" + maskPlaceGradient + ";mask-repeat:no-repeat;mask-size:48pt 48pt;"

	_, control := maskPlaceRender(t, maskLayerBase, base+"mask-position:0% 0%;")
	assertMaskAlpha(t, "control x=10", control(10, 24), 1-10.5/48)
	assertMaskAlpha(t, "control x=58 outside tile", control(58, 24), 0)

	_, changed := maskPlaceRender(t, maskLayerBase, base+"mask-position:48pt 0;")
	assertMaskAlpha(t, "moved x=10 outside tile", changed(10, 24), 0)
	assertMaskAlpha(t, "moved x=58", changed(58, 24), 1-10.5/48)

	_, percent := maskPlaceRender(t, maskLayerBase, base+"mask-position:100% 0;")
	assertMaskAlpha(t, "percent x=58 equals 48pt", percent(58, 24), 1-10.5/48)

	_, malformed := maskPlaceRender(t, maskLayerBase, base+"mask-position:48pt 0;mask-position:bogus!!;")
	assertMaskAlpha(t, "malformed position keeps x=58", malformed(58, 24), 1-10.5/48)
}

// TestPrintMaskPlacementRepeat pins 101.5.8: repeat tiles the
// positioned tile across the clip box, no-repeat keeps one tile,
// and repeat-x/repeat-y tile on one axis only.
func TestPrintMaskPlacementRepeat(t *testing.T) {
	t.Parallel()

	base := "mask-image:" + maskPlaceGradient + ";mask-size:48pt 48pt;"

	_, control := maskPlaceRender(t, maskLayerBase, base+"mask-repeat:repeat;")
	assertMaskAlpha(t, "repeat x=60 second tile", control(60, 24), 1-12.5/48)

	_, noRepeat := maskPlaceRender(t, maskLayerBase, base+"mask-repeat:no-repeat;")
	assertMaskAlpha(t, "no-repeat x=60 outside tile", noRepeat(60, 24), 0)

	_, malformed := maskPlaceRender(t, maskLayerBase, base+"mask-repeat:no-repeat;mask-repeat:bogus;")
	assertMaskAlpha(t, "malformed repeat keeps no-repeat x=60", malformed(60, 24), 0)

	downBase := "mask-image:" + maskPlaceGradientDown + ";mask-size:48pt 24pt;"

	_, downRepeat := maskPlaceRender(t, maskLayerBase, downBase+"mask-repeat:repeat;")
	assertMaskAlpha(t, "repeat y=30 second tile", downRepeat(10, 30), 1-6.5/24)

	_, repeatY := maskPlaceRender(t, maskLayerBase, downBase+"mask-repeat:repeat-y;")
	assertMaskAlpha(t, "repeat-y y=30", repeatY(10, 30), 1-6.5/24)
	assertMaskAlpha(t, "repeat-y x=60 outside tile column", repeatY(60, 30), 0)

	_, repeatX := maskPlaceRender(t, maskLayerBase, downBase+"mask-repeat:repeat-x;")
	assertMaskAlpha(t, "repeat-x y=30 outside tile row", repeatX(10, 30), 0)
}

// TestPrintMaskPlacementOrigin pins 101.5.6: mask-origin selects
// the positioning box. The chrome fixture's border box is 144pt
// wide (96 content + 24 padding + 24 border), padding box 120pt
// at x=12, content box 96pt at x=24.
func TestPrintMaskPlacementOrigin(t *testing.T) {
	t.Parallel()

	base := "mask-image:" + maskPlaceGradient + ";mask-repeat:no-repeat;"

	controlRaw, control := maskPlaceRender(t, maskPlaceChromeBase, base)
	assertMaskAlpha(t, "border-box x=10", control(10, 48), 1-10.5/144)
	assertMaskAlpha(t, "border-box x=130", control(130, 48), 1-130.5/144)
	assertMaskFormPlace(t, "chrome control", controlRaw, 144, 96)

	_, content := maskPlaceRender(t, maskPlaceChromeBase, base+"mask-origin:content-box;")
	assertMaskAlpha(t, "content-box x=10 outside tile", content(10, 48), 0)
	assertMaskAlpha(t, "content-box x=34", content(34, 48), 1-10.5/96)

	_, padding := maskPlaceRender(t, maskPlaceChromeBase, base+"mask-origin:padding-box;")
	assertMaskAlpha(t, "padding-box x=10 outside tile", padding(10, 48), 0)
	assertMaskAlpha(t, "padding-box x=22", padding(22, 48), 1-10.5/120)

	_, explicit := maskPlaceRender(t, maskPlaceChromeBase, base+"mask-origin:border-box;")
	assertMaskAlpha(t, "explicit border-box x=130 equals control", explicit(130, 48), 1-130.5/144)

	_, malformed := maskPlaceRender(t, maskPlaceChromeBase, base+"mask-origin:content-box;mask-origin:bogus-box;")
	assertMaskAlpha(t, "malformed origin keeps content-box x=34", malformed(34, 48), 1-10.5/96)
}

// TestPrintMaskPlacementClip pins 101.5.2: mask-clip restricts
// painting to the clip box while the tile stays anchored in the
// border-box origin. At x=34 the content clip probes 0.760 where
// the content origin probed 0.891, so clip and origin separate.
func TestPrintMaskPlacementClip(t *testing.T) {
	t.Parallel()

	base := "mask-image:" + maskPlaceGradient + ";mask-repeat:no-repeat;"

	_, control := maskPlaceRender(t, maskPlaceChromeBase, base)
	assertMaskAlpha(t, "border-box clip x=10", control(10, 48), 1-10.5/144)

	_, content := maskPlaceRender(t, maskPlaceChromeBase, base+"mask-clip:content-box;")
	assertMaskAlpha(t, "content clip x=10 outside clip", content(10, 48), 0)
	assertMaskAlpha(t, "content clip x=34", content(34, 48), 1-34.5/144)

	_, padding := maskPlaceRender(t, maskPlaceChromeBase, base+"mask-clip:padding-box;")
	assertMaskAlpha(t, "padding clip x=10 outside clip", padding(10, 48), 0)
	assertMaskAlpha(t, "padding clip x=22", padding(22, 48), 1-22.5/144)

	_, explicit := maskPlaceRender(t, maskPlaceChromeBase, base+"mask-clip:border-box;")
	assertMaskAlpha(t, "explicit border-box clip x=10 equals control", explicit(10, 48), 1-10.5/144)

	_, malformed := maskPlaceRender(t, maskPlaceChromeBase, base+"mask-clip:content-box;mask-clip:bogus-box;")
	assertMaskAlpha(t, "malformed clip keeps content-box x=10", malformed(10, 48), 0)
	assertMaskAlpha(t, "malformed clip keeps content-box x=34", malformed(34, 48), 1-34.5/144)
}

// TestPrintMaskPlacementShorthand pins 101.5.1: the mask shorthand
// placement tokens (position, slash size, repeat, mode) land
// exactly like the longhands, and a malformed shorthand leaves
// the earlier valid longhands standing.
func TestPrintMaskPlacementShorthand(t *testing.T) {
	t.Parallel()

	longhand := "mask-image:" + maskPlaceGradient +
		";mask-position:48pt 0;mask-size:48pt 48pt;mask-repeat:no-repeat;mask-mode:alpha;"

	_, control := maskPlaceRender(t, maskLayerBase, longhand)
	assertMaskAlpha(t, "longhand x=10 outside tile", control(10, 24), 0)
	assertMaskAlpha(t, "longhand x=58", control(58, 24), 1-10.5/48)

	shorthand := "mask:" + maskPlaceGradient + " 48pt 0 / 48pt 48pt no-repeat alpha;"
	_, changed := maskPlaceRender(t, maskLayerBase, shorthand)
	assertMaskAlpha(t, "shorthand x=10 outside tile", changed(10, 24), 0)
	assertMaskAlpha(t, "shorthand x=58", changed(58, 24), 1-10.5/48)

	_, malformed := maskPlaceRender(t, maskLayerBase, longhand+"mask:totally-bogus;")
	assertMaskAlpha(t, "malformed shorthand keeps longhand x=58", malformed(58, 24), 1-10.5/48)

	_, malformedSize := maskPlaceRender(t, maskLayerBase,
		"mask-image:"+maskPlaceGradient+";mask-repeat:no-repeat;mask-size:48pt 48pt;mask:totally-bogus;")
	assertMaskAlpha(t, "malformed shorthand keeps size x=60", malformedSize(60, 24), 0)
	assertMaskAlpha(t, "malformed shorthand keeps size x=10", malformedSize(10, 24), 1-10.5/48)
}
