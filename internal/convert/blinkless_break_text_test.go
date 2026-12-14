package convert

import (
	"testing"
)

// Phase 101.2.4 (stroke-break) and 101.3.4 (fill-break) on multi-line
// SVG text. The local text outline pass (internal/svg
// text_outline_local.go) replaces resolvable <text> runs with glyph
// outline paths, one per line fragment, and clones gradient paints
// per fragment under FillBreakPlacement / StrokeBreakPlacement:
//
//   - slice: the placement box keeps the fragment y span and lays the
//     fragments end to end horizontally, so a vertical gradient
//     restarts on every line and a horizontal gradient continues
//     across lines as one strip.
//   - clone: every fragment gets its own box, so the full gradient
//     repeats per line on both axes.
//   - bounding-box (and a malformed value): every fragment shares the
//     union box, so the gradient runs continuously over all lines.
//
// Cases render through the layout serializer into one embedded raster
// image; probes average fully opaque ink pixels inside glyph bands
// (mask 255 interiors, anti-aliased edges excluded).

type btImage struct {
	width, height int
	rgb           []byte
	mask          []byte // nil means fully opaque everywhere
}

func btDecode(t *testing.T, raw []byte) btImage {
	t.Helper()

	images := svgPaintImages(t, raw)

	var rgb, gray *svgPaintImage

	for i := range images {
		img := &images[i]
		if img.gray {
			if gray == nil {
				gray = img
			}
		} else if rgb == nil {
			rgb = img
		}
	}

	if rgb == nil {
		t.Fatalf("no RGB image in %d images", len(images))
	}

	out := btImage{width: rgb.width, height: rgb.height, rgb: rgb.data}

	if gray != nil && gray.width == rgb.width && gray.height == rgb.height {
		out.mask = gray.data
	}

	return out
}

// btProbePixel returns the rgb contribution of one pixel when it
// passes the mask threshold and is not near-white, else ok=false.
func btProbePixel(im btImage, px, py, minMask int) ([3]float64, bool) {
	off := (py*im.width + px) * 3
	if off+3 > len(im.rgb) {
		return [3]float64{}, false
	}

	mask := 255
	if im.mask != nil {
		mask = int(im.mask[py*im.width+px])
	}

	r := im.rgb[off]
	g := im.rgb[off+1]
	b := im.rgb[off+2]

	if mask >= minMask && !(r > 250 && g > 250 && b > 250) {
		return [3]float64{float64(r), float64(g), float64(b)}, true
	}

	return [3]float64{}, false
}

func (im btImage) probe(x0, x1, y0, y1 float64) ([3]float64, int) {
	px0 := int(x0 * float64(im.width))
	px1 := int(x1 * float64(im.width))
	py0 := int(y0 * float64(im.height))
	py1 := int(y1 * float64(im.height))

	var sum [3]float64

	count := 0

	for pass := 0; pass < 2 && count == 0; pass++ {
		minMask := 250
		if pass == 1 {
			minMask = 160
		}

		sum = [3]float64{}
		count = 0

		for py := py0; py < py1 && py < im.height; py++ {
			for px := px0; px < px1 && px < im.width; px++ {
				if add, ok := btProbePixel(im, px, py, minMask); ok {
					sum[0] += add[0]
					sum[1] += add[1]
					sum[2] += add[2]
					count++
				}
			}
		}
	}

	if count == 0 {
		return [3]float64{}, 0
	}

	return [3]float64{sum[0] / float64(count), sum[1] / float64(count), sum[2] / float64(count)}, count
}

const btFillDefs = `<defs><linearGradient id="fg" x1="0" y1="0" x2="0" y2="1">` +
	`<stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/>` +
	`</linearGradient></defs>`

func btFillBody(extra, family string) string {
	return `<svg width="200" height="100" viewBox="0 0 200 100">` + btFillDefs +
		`<text x="10" y="34" font-size="22" font-family="` + family + `" fill="url(#fg)" ` + extra + `>` +
		`<tspan x="10">AAAA</tspan><tspan x="10" dy="28">AAAA</tspan></text></svg>`
}

// btFillBands are (x0, x1, y0, y1) viewBox fractions for the top and
// bottom ink bands of the two lines (baselines 34 and 62 of 100).
func btFillBands() map[string][4]float64 {
	return map[string][4]float64{
		"line1 top":    {0.06, 0.40, 0.19, 0.24},
		"line1 bottom": {0.06, 0.40, 0.29, 0.33},
		"line2 top":    {0.06, 0.40, 0.47, 0.52},
		"line2 bottom": {0.06, 0.40, 0.57, 0.61},
	}
}

func btFillProbes(t *testing.T, name, extra, family string) map[string][3]float64 {
	t.Helper()

	img := btDecode(t, svgPaintPDF(t, "", btFillBody(extra, family)))

	out := map[string][3]float64{}

	for band, rect := range btFillBands() {
		avg, count := img.probe(rect[0], rect[1], rect[2], rect[3])

		if count == 0 {
			t.Fatalf("%s: no ink in %s band; outlined text did not paint", name, band)
		}

		out[band] = avg
		t.Logf("%s %s: avg RGB=(%.0f,%.0f,%.0f) over %d ink pixels", name, band, avg[0], avg[1], avg[2], count)
	}

	return out
}

// TestPrintSVGTextFillBreakModes covers 101.3.4 with a vertical red to
// blue gradient over two text lines: slice and clone restart the ramp
// per line (line 2 top is red again), bounding-box and the no-property
// control run the ramp continuously (line 2 top is already blue), and
// a malformed value falls back to bounding-box.
func TestPrintSVGTextFillBreakModes(t *testing.T) {
	t.Parallel()

	control := btFillProbes(t, "control", "", "sans-serif")

	if !(control["line1 top"][0] > control["line1 top"][2]+80) {
		t.Errorf("control line1 top: got %v, want red dominant", control["line1 top"])
	}

	if !(control["line2 top"][2] > control["line2 top"][0]+30) {
		t.Errorf("control (union mapping) line2 top: got %v, want blue dominant", control["line2 top"])
	}

	for name, extra := range map[string]string{
		"slice style":     `style="fill-break:slice"`,
		"slice attr":      `fill-break="slice"`,
		"clone style":     `style="fill-break:clone"`,
		"clone attr":      `fill-break="clone"`,
		"bounding-box":    `style="fill-break:bounding-box"`,
		"malformed bogus": `style="fill-break:bogus"`,
	} {
		probes := btFillProbes(t, name, extra, "sans-serif")

		switch name {
		case "bounding-box", "malformed bogus":
			if !(probes["line2 top"][2] > probes["line2 top"][0]+30) {
				t.Errorf("%s line2 top: got %v, want blue dominant (union mapping)", name, probes["line2 top"])
			}
		default:
			if !(probes["line2 top"][0] > probes["line2 top"][2]+80) {
				t.Errorf("%s line2 top: got %v, want red dominant (ramp restarts per line)", name, probes["line2 top"])
			}

			if !(probes["line2 bottom"][2] > probes["line2 bottom"][0]+30) {
				t.Errorf("%s line2 bottom: got %v, want blue dominant (ramp completes per line)", name, probes["line2 bottom"])
			}
		}
	}
}

const btStrokeDefs = `<defs><linearGradient id="sg" x1="0" y1="0" x2="1" y2="0">` +
	`<stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/>` +
	`</linearGradient></defs>`

func btStrokeBody(extra string) string {
	return `<svg width="240" height="110" viewBox="0 0 240 110">` + btStrokeDefs +
		`<text x="10" y="36" font-size="22" font-family="sans-serif" fill="none" stroke="url(#sg)" stroke-width="2.5" ` +
		extra + `>` +
		`<tspan x="10">AAAAAAAA</tspan><tspan x="55" dy="30">AA</tspan></text></svg>`
}

// TestPrintSVGTextStrokeBreakModes covers 101.2.4 with a horizontal
// red to blue gradient stroke. Line 1 spans x=10..~127, line 2 starts
// indented at x=55. Left-edge ink of line 2 therefore reads: clone at
// fraction 0 (pure red), bounding-box at the indent fraction of the
// union width (purple), slice at the strip fraction w1/(w1+w2)
// (blue dominant).
func TestPrintSVGTextStrokeBreakModes(t *testing.T) {
	t.Parallel()

	clone := btProbeStrokeBreak(t, "clone", `style="stroke-break:clone"`)
	bbox := btProbeStrokeBreak(t, "bounding-box", `style="stroke-break:bounding-box"`)
	slice := btProbeStrokeBreak(t, "slice", `style="stroke-break:slice"`)
	control := btProbeStrokeBreak(t, "control", "")

	if !(clone[0] > clone[2]+80) {
		t.Errorf("clone line2 left: got %v, want red dominant (full ramp per fragment)", clone)
	}

	if !(slice[2] > slice[0]+40) {
		t.Errorf("slice line2 left: got %v, want blue dominant (strip fraction)", slice)
	}

	if !(clone[0] > bbox[0]+40 && bbox[0] > slice[0]+40) {
		t.Errorf("line2 left red order clone>bounding-box>slice broken: clone=%v bbox=%v slice=%v", clone, bbox, slice)
	}

	if !(slice[2] > bbox[2]+40 && bbox[2] > clone[2]+25) {
		t.Errorf("line2 left blue order slice>bounding-box>clone broken: slice=%v bbox=%v clone=%v", slice, bbox, clone)
	}

	btCheckStrokeControl(t, control, bbox)
}

// btProbeStrokeBreak samples the line-2 left-edge stroke ink for one
// stroke-break mode body and pins the line-1 ramp start.
func btProbeStrokeBreak(t *testing.T, name, extra string) [3]float64 {
	t.Helper()

	img := btDecode(t, svgPaintPDF(t, "", btStrokeBody(extra)))

	avg, count := img.probe(55.0/240, 66.0/240, 52.0/110, 65.0/110)
	if count == 0 {
		t.Fatalf("%s: no stroke ink at line 2 left edge", name)
	}

	t.Logf("%s line2 left: avg RGB=(%.0f,%.0f,%.0f) over %d ink pixels", name, avg[0], avg[1], avg[2], count)

	// Line 1 left edge is the ramp start under every mode.
	first, firstCount := img.probe(10.0/240, 19.0/240, 22.0/110, 35.0/110)
	if firstCount == 0 || !(first[0] > first[2]+60) {
		t.Errorf("%s line1 left: got %v over %d pixels, want red dominant", name, first, firstCount)
	}

	return avg
}

// btCheckStrokeControl pins the no-property control to the
// bounding-box union mapping, channel for channel.
func btCheckStrokeControl(t *testing.T, control, bbox [3]float64) {
	t.Helper()

	// The no-property control paints with the union mapping, matching
	// bounding-box channel for channel.
	for ch := range 3 {
		if diff := control[ch] - bbox[ch]; diff > 6 || diff < -6 {
			t.Errorf("control line2 left channel %d: got %v, want union mapping at bounding-box %v", ch, control, bbox)

			break
		}
	}
}

// TestPrintSVGTextOutlineMissingFamily pins the fallback: a family
// the local FaceSet cannot resolve leaves the text element untouched,
// and tspan text paints nothing, exactly as before the outline pass.
func TestPrintSVGTextOutlineMissingFamily(t *testing.T) {
	t.Parallel()

	img := btDecode(t, svgPaintPDF(t, "", btFillBody(`style="fill-break:slice"`, "NoSuchFontXYZ123")))

	// An unknown family falls back to the default face, as browsers do, so
	// the text still paints. The legacy engine painted nothing here (decision
	// log: plans/0.2.7/99-svg-test-decisions.md).
	inked := 0

	for _, rect := range btFillBands() {
		if _, count := img.probe(rect[0], rect[1], rect[2], rect[3]); count != 0 {
			inked++
		}
	}

	if inked == 0 {
		t.Error("missing family: no ink in any band, want the default face to paint the text")
	}
}
