package convert

import (
	"bytes"
	"strings"
	"testing"
)

// Phase 101.2.2 (stroke-align) and 101.2.3 (stroke-alignment) PDF proof.
// Inline SVG rasterizes to one PNG image, so these sample the embedded
// image XObject pixels, following blinkless_svg_paint_test.go. The
// declarations under test differ from the control by one stroke-align
// or stroke-alignment declaration on a shape whose stroke paint and
// width are authored markup attributes, so user units in the probes
// below are viewBox units.
//
// Upstream blinkless (internal/svg/paint_ext_emulate.go and
// paint_ext_emit.go) aligns a stroke only on a shape whose subpaths are
// all closed; an open line or polyline keeps the centered stroke. The
// open polyline case pins that limit instead of inventing an offset.

type strokeAlignCanvas struct {
	width, height int
	rgb           []byte
	gray          []byte
}

func strokeAlignSample(t *testing.T, raw []byte) strokeAlignCanvas {
	t.Helper()

	images := svgPaintImages(t, raw)

	out := strokeAlignCanvas{rgb: []byte{}}

	for i := range images {
		img := &images[i]

		if img.gray {
			if out.gray == nil {
				out.gray = img.data
			}
		} else if len(out.rgb) == 0 {
			out.rgb = img.data
			out.width, out.height = img.width, img.height
		}
	}

	if out.width == 0 {
		t.Fatal("no RGB image in PDF")
	}

	return out
}

// painted reports whether the pixel nearest the viewBox point is inked.
// Ink means mask over half, or any color channel when no mask exists.
func (c strokeAlignCanvas) painted(x, y, viewW, viewH float64) bool {
	px := int(x/viewW*float64(c.width-1) + 0.5)
	py := int(y/viewH*float64(c.height-1) + 0.5)

	if px < 0 || py < 0 || px >= c.width || py >= c.height {
		return false
	}

	if c.gray != nil && len(c.gray) == c.width*c.height {
		return int(c.gray[py*c.width+px]) > 128
	}

	off := (py*c.width + px) * 3

	return c.rgb[off] > 0 || c.rgb[off+1] > 0 || c.rgb[off+2] > 0
}

// coverage returns the painted fraction of the pixels whose centers fall
// in the viewBox rectangle x0..x1, y0..y1.
func (c strokeAlignCanvas) coverage(viewW, viewH, x0, x1, y0, y1 float64) float64 {
	painted, total := 0, 0

	for py := range c.height {
		userY := (float64(py) + 0.5) / float64(c.height) * viewH
		if userY < y0 || userY > y1 {
			continue
		}

		for px := range c.width {
			userX := (float64(px) + 0.5) / float64(c.width) * viewW
			if userX < x0 || userX > x1 {
				continue
			}

			total++

			if c.painted(userX, userY, viewW, viewH) {
				painted++
			}
		}
	}

	if total == 0 {
		return 0
	}

	return float64(painted) / float64(total)
}

func strokeAlignProbe(t *testing.T, label string, canvas strokeAlignCanvas, viewW, viewH, x, y float64, want bool) {
	t.Helper()

	if got := canvas.painted(x, y, viewW, viewH); got != want {
		t.Errorf("%s at (%g,%g): painted = %v, want %v", label, x, y, got, want)
	}
}

func strokeAlignBand(t *testing.T, label string, canvas strokeAlignCanvas, viewW, viewH, x0, x1, y0, y1, lo, hi float64) {
	t.Helper()

	got := canvas.coverage(viewW, viewH, x0, x1, y0, y1)
	if got < lo || got > hi {
		t.Errorf("%s band x[%g,%g] y[%g,%g]: coverage %.3f, want %.2f..%.2f", label, x0, x1, y0, y1, got, lo, hi)
	}
}

// strokeAlignRectBody is a 60x40 rect at (20,20) in a 100x80 viewBox
// with a 12 unit stroke. Center reaches 6 units each side of the edge,
// inner reaches 12 inside, outer reaches 12 outside.
const strokeAlignRectBody = `<svg width="100" height="80" viewBox="0 0 100 80">` +
	`<rect id="p" x="20" y="20" width="60" height="40" fill="none" stroke="#cc0000" stroke-width="12"/></svg>`

// strokeAlignRectProbes checks the four bands around the left edge:
// 9 outside, 3 outside, 3 inside and 9 inside, plus the empty middle.
func strokeAlignRectProbes(t *testing.T, label string, canvas strokeAlignCanvas, outside9, outside3, inside3, inside9 bool) {
	t.Helper()

	strokeAlignProbe(t, label, canvas, 100, 80, 11, 40, outside9)
	strokeAlignProbe(t, label, canvas, 100, 80, 17, 40, outside3)
	strokeAlignProbe(t, label, canvas, 100, 80, 23, 40, inside3)
	strokeAlignProbe(t, label, canvas, 100, 80, 29, 40, inside9)
	strokeAlignProbe(t, label, canvas, 100, 80, 50, 40, false)
}

func TestPrintSVGStrokeAlignClosedPolygon(t *testing.T) {
	t.Parallel()

	const body = `<svg width="120" height="80" viewBox="0 0 120 80">` +
		`<polygon id="p" points="60,10 100,70 20,70" fill="none" stroke="#cc0000" stroke-width="12"/></svg>`

	control := strokeAlignSample(t, svgPaintPDF(t, "", body))
	inner := strokeAlignSample(t, svgPaintPDF(t, "#p{stroke-alignment:inner}", body))
	outer := strokeAlignSample(t, svgPaintPDF(t, "#p{stroke-alignment:outer}", body))

	// Seam at the apex (60,10), where the closing segment joins the
	// first point. Four units above the apex is outside at the seam,
	// four units below is inside the triangle near the apex.
	for _, tc := range []struct {
		label  string
		canvas strokeAlignCanvas
		above  bool
		below  bool
	}{
		{"center", control, true, true},
		{"inner", inner, false, true},
		{"outer", outer, true, false},
	} {
		strokeAlignProbe(t, tc.label+" seam above", tc.canvas, 120, 80, 60, 6, tc.above)
		strokeAlignProbe(t, tc.label+" seam below", tc.canvas, 120, 80, 60, 14, tc.below)
		strokeAlignProbe(t, tc.label+" middle", tc.canvas, 120, 80, 60, 50, false)
	}

	// Base edge y=70. Below the base (outside) a centered stroke
	// covers y 71..76 of 71..82 (about half, plus antialiased edge
	// pixels); inner covers none of it and outer covers all of it.
	// Above the base inside the triangle the pattern reverses.
	strokeAlignBand(t, "center below base", control, 120, 80, 40, 80, 71, 82, 0.35, 0.60)
	strokeAlignBand(t, "inner below base", inner, 120, 80, 40, 80, 71, 82, 0, 0.03)
	strokeAlignBand(t, "outer below base", outer, 120, 80, 40, 80, 71, 82, 0.95, 1)
	strokeAlignBand(t, "center above base", control, 120, 80, 40, 80, 58, 69, 0.35, 0.60)
	strokeAlignBand(t, "inner above base", inner, 120, 80, 40, 80, 58, 69, 0.95, 1)
	strokeAlignBand(t, "outer above base", outer, 120, 80, 40, 80, 58, 69, 0, 0.03)

	t.Run("child override beats inherited alignment", func(t *testing.T) {
		t.Parallel()

		groupBody := `<svg width="120" height="80" viewBox="0 0 120 80">` +
			`<g id="g"><polygon id="p" points="60,10 100,70 20,70" fill="none" stroke="#cc0000" stroke-width="12"/></g></svg>`
		child := strokeAlignSample(t, svgPaintPDF(t, "#g{stroke-alignment:outer}#p{stroke-alignment:inner}", groupBody))

		strokeAlignProbe(t, "child inner below base", child, 120, 80, 60, 74, false)
		strokeAlignProbe(t, "child inner above base", child, 120, 80, 60, 66, true)
	})
}

func TestPrintSVGStrokeAlignAliasesRect(t *testing.T) {
	t.Parallel()

	render := func(rules string) strokeAlignCanvas {
		t.Helper()

		return strokeAlignSample(t, svgPaintPDF(t, rules, strokeAlignRectBody))
	}

	control := render("")
	strokeAlignRectProbes(t, "control center", control, false, true, true, false)
	strokeAlignBand(t, "control outside band", control, 100, 80, 8, 19, 32, 48, 0.35, 0.55)
	strokeAlignBand(t, "control inside band", control, 100, 80, 21, 32, 32, 48, 0.35, 0.55)

	inner := render("#p{stroke-alignment:inner}")
	strokeAlignRectProbes(t, "inner", inner, false, false, true, true)
	strokeAlignBand(t, "inner outside band", inner, 100, 80, 8, 19, 32, 48, 0, 0.03)
	strokeAlignBand(t, "inner inside band", inner, 100, 80, 21, 32, 32, 48, 0.95, 1)

	outer := render("#p{stroke-alignment:outer}")
	strokeAlignRectProbes(t, "outer", outer, true, true, false, false)
	strokeAlignBand(t, "outer outside band", outer, 100, 80, 8, 19, 32, 48, 0.95, 1)
	strokeAlignBand(t, "outer inside band", outer, 100, 80, 21, 32, 32, 48, 0, 0.03)

	// The other spelling: inset is inner and outset is outer.
	strokeAlignRectProbes(t, "stroke-align inset", render("#p{stroke-align:inset}"), false, false, true, true)
	strokeAlignRectProbes(t, "stroke-align outset", render("#p{stroke-align:outset}"), true, true, false, false)

	// Stroke-align wins over stroke-alignment in both declaration
	// orders (upstream writeSVGPaintExtShaping precedence), it is
	// not source order.
	for _, rules := range []string{
		"#p{stroke-align:inset;stroke-alignment:outer}",
		"#p{stroke-alignment:outer;stroke-align:inset}",
	} {
		strokeAlignRectProbes(t, rules, render(rules), false, false, true, true)
	}

	// An explicit center in stroke-align cancels stroke-alignment.
	for _, rules := range []string{
		"#p{stroke-align:center;stroke-alignment:inner}",
		"#p{stroke-alignment:inner;stroke-align:center}",
	} {
		strokeAlignRectProbes(t, rules, render(rules), false, true, true, false)
	}

	// Default and explicit center paint the control picture.
	for _, rules := range []string{"#p{stroke-alignment:center}", "#p{stroke-align:center}"} {
		got := render(rules)
		if !bytes.Equal(got.rgb, control.rgb) || !bytes.Equal(got.gray, control.gray) {
			t.Errorf("%s: raster differs from the no-declaration control", rules)
		}
	}

	// A malformed value with no earlier valid value paints as the
	// control: outset is not a stroke-alignment value and outer is
	// not a stroke-align value.
	for _, rules := range []string{"#p{stroke-alignment:inset}", "#p{stroke-align:outer}", "#p{stroke-alignment:bogus}"} {
		got := render(rules)
		if !bytes.Equal(got.rgb, control.rgb) || !bytes.Equal(got.gray, control.gray) {
			t.Errorf("%s: malformed-only raster differs from control", rules)
		}
	}

	// A malformed repeat keeps the earlier valid value.
	strokeAlignRectProbes(t, "malformed stroke-align repeat",
		render("#p{stroke-align:inset;stroke-align:outer}"), false, false, true, true)
	strokeAlignRectProbes(t, "malformed stroke-alignment repeat",
		render("#p{stroke-alignment:outer;stroke-alignment:outset}"), true, true, false, false)
}

func TestPrintSVGStrokeAlignOpenPolylineUnchanged(t *testing.T) {
	t.Parallel()

	// Upstream leaves what it cannot align: an open polyline has no
	// inside, so inner and outer keep the centered stroke and the
	// raster equals the control on both sides of the path.
	const body = `<svg width="100" height="60" viewBox="0 0 100 60">` +
		`<polyline id="p" points="10,10 50,50 90,10" fill="none" stroke="#cc0000" stroke-width="12"/></svg>`

	controlRaw := svgPaintPDF(t, "", body)
	control := strokeAlignSample(t, controlRaw)

	// Positive control: the centered stroke paints on both sides of
	// the first segment, 3 units each side of its midpoint (30,30).
	strokeAlignProbe(t, "control above segment", control, 100, 60, 27, 27, true)
	strokeAlignProbe(t, "control below segment", control, 100, 60, 33, 33, true)

	for _, rules := range []string{
		"#p{stroke-alignment:inner}",
		"#p{stroke-alignment:outer}",
		"#p{stroke-align:inset}",
		"#p{stroke-align:outset}",
	} {
		got := strokeAlignSample(t, svgPaintPDF(t, rules, body))
		if !bytes.Equal(got.rgb, control.rgb) || !bytes.Equal(got.gray, control.gray) {
			t.Errorf("%s: open polyline raster differs from centered control", rules)
		}
	}
}

func TestPrintSVGStrokeAlignDashButt(t *testing.T) {
	t.Parallel()

	// Dash 24 gap 8 along the top edge: a 32 unit wide band is one
	// full period, so a dashed aligned stroke covers 24/32 = 75
	// percent of the aligned band whatever corner the dash starts
	// at. The band height is the full 12 unit aligned depth.
	const body = `<svg width="100" height="80" viewBox="0 0 100 80">` +
		`<rect id="p" x="20" y="20" width="60" height="40" fill="none" stroke="#cc0000" stroke-width="12" ` +
		`stroke-dasharray="24 8"/></svg>`

	control := strokeAlignSample(t, svgPaintPDF(t, "", body))
	inner := strokeAlignSample(t, svgPaintPDF(t, "#p{stroke-alignment:inner}", body))
	outer := strokeAlignSample(t, svgPaintPDF(t, "#p{stroke-alignment:outer}", body))

	// Inside band below the top edge, x 24..56 is one dash period.
	strokeAlignBand(t, "dashed center inside", control, 100, 80, 24, 56, 21, 32, 0.30, 0.45)
	strokeAlignBand(t, "dashed inner inside", inner, 100, 80, 24, 56, 21, 32, 0.65, 0.85)
	strokeAlignBand(t, "dashed outer inside", outer, 100, 80, 24, 56, 21, 32, 0, 0.03)

	// Outside band above the top edge reverses inner and outer.
	strokeAlignBand(t, "dashed center outside", control, 100, 80, 24, 56, 8, 19, 0.30, 0.45)
	strokeAlignBand(t, "dashed inner outside", inner, 100, 80, 24, 56, 8, 19, 0, 0.03)
	strokeAlignBand(t, "dashed outer outside", outer, 100, 80, 24, 56, 8, 19, 0.65, 0.85)

	t.Run("round cap dashed keeps centered stroke", func(t *testing.T) {
		t.Parallel()

		roundBody := strings.Replace(body, `stroke-dasharray="24 8"`,
			`stroke-dasharray="24 8" stroke-linecap="round"`, 1)
		roundControl := strokeAlignSample(t, svgPaintPDF(t, "", roundBody))
		roundInner := strokeAlignSample(t, svgPaintPDF(t, "#p{stroke-alignment:inner}", roundBody))

		if !bytes.Equal(roundInner.rgb, roundControl.rgb) || !bytes.Equal(roundInner.gray, roundControl.gray) {
			t.Error("round capped dashed inner stroke was rewritten; upstream keeps it centered")
		}
	})
}
