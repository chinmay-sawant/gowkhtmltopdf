package convert

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 101.5 (rows 101.5.1-101.5.18): CSS mask properties.
//
// Honest status: every row is Open. The local engine has no CSS mask
// handling at all - no ResolvedStyle mask fields, no cascade gate, no
// blend-group mask carrier, and internal/pdf has no ExtGState /SMask
// API for transparency groups (its /SMask is image-only). The new
// internal/layout/mask_props.go carries the handlers, validators,
// shorthand parser and layer compositing math, but neither it nor a
// PDF soft-mask writer is wired into the shared pipeline yet (exact
// patches are in the phase 101.5 report). These tests therefore lock
// the current, safe behavior: a masked element paints exactly like
// the control, a missing mask resource terminates the conversion
// cleanly, and the following sibling keeps its geometry and text.
// When the integrator wires the writer patch, flip each case to the
// sampled-alpha expectations recorded in the comments below (they
// are the failing examples for the Open rows).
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
// Luminance mode with a solid red (255,0,0,255) right half instead of
// B: alpha mode samples 1 on the right, luminance samples
// 0.2126 * 1 * 1 = 0.213 (upstream svg maskPixelAlpha coefficients).

// maskLayerPNG encodes a w by h image whose left half is left and
// right half is right, as a base64 data URI.
func maskLayerPNG(t *testing.T, w, h int, left, right color.NRGBA) string {
	t.Helper()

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
// one red 96x48 fill at the origin and the "after" sibling text.
func maskLayerControl(t *testing.T) *pdf.PageOps {
	t.Helper()

	_, ops := maskLayerRender(t, maskLayerBase, maskLayerBody)
	if len(ops.Fills) != 1 || ops.Fills[0].Color != [3]float64{1, 0, 0} ||
		ops.Fills[0].W != 96 || ops.Fills[0].H != 48 {
		t.Fatalf("control fills = %v, want one red 96x48 fill", ops.Fills)
	}

	if len(ops.Texts) != 1 || ops.Texts[0].Text != "after" {
		t.Fatalf("control texts = %v, want the after sibling", ops.Texts)
	}

	return ops
}

// assertMaskLayerOpen checks the current Open behavior for one
// declaration block: conversion succeeds, the fill and sibling match
// the control exactly, and no soft mask reaches the PDF.
func assertMaskLayerOpen(t *testing.T, decl, maskA, maskB string, control *pdf.PageOps) {
	t.Helper()

	decl = strings.NewReplacer("$A", maskA, "$B", maskB).Replace(decl)
	raw, ops := maskLayerRender(t, maskLayerBase+"div.m{"+decl+"}", maskLayerBody)

	if !slices.Equal(ops.Fills, control.Fills) {
		t.Errorf("%s: fills %v differ from control %v (mask already paints)", decl, ops.Fills, control.Fills)
	}

	if len(ops.Texts) != 1 || ops.Texts[0].Text != "after" || ops.Texts[0].Y != control.Texts[0].Y {
		t.Errorf("%s: sibling text %v, want after at %v", decl, ops.Texts, control.Texts)
	}

	if strings.Contains(string(raw), "/SMask") {
		t.Errorf("%s: PDF already carries a soft mask; flip this test to the sampled-alpha expectations", decl)
	}
}

// TestPrintMaskLayerOpenRows locks every 101.5 row spelling to the
// current no-effect behavior, one declaration at a time against the
// same control. Mask A/B are partially transparent data-URI PNGs, so
// alpha, luminance, composite, position, repeat, size, origin and
// clip each have a distinct expected sample once the writer lands.
func TestPrintMaskLayerOpenRows(t *testing.T) {
	t.Parallel()

	maskA := maskLayerPNG(t, 8, 8, color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 0})
	maskB := maskLayerPNG(t, 8, 8, color.NRGBA{R: 255, G: 255, B: 255, A: 0},
		color.NRGBA{R: 255, G: 255, B: 255, A: 128})
	maskRed := maskLayerPNG(t, 8, 8, color.NRGBA{R: 255, A: 255},
		color.NRGBA{R: 255, A: 255})

	control := maskLayerControl(t)

	for _, decl := range []string{
		// 101.5.4 mask-image, two partially transparent layers.
		"mask-image:url($A),url($B);",
		// 101.5.11 / 101.5.14 -webkit-mask shorthand and image alias.
		"-webkit-mask-image:url($A),url($B);",
		"-webkit-mask:url($A) alpha;",
		// 101.5.1 mask shorthand with position, size, repeat, mode.
		"mask:url($A) 0 0 / cover no-repeat alpha;",
		// 101.5.5 mask-mode alpha (sample A then B), 101.5.10 mask-type.
		"mask-image:url($A),url($B);mask-mode:alpha,alpha;",
		"mask-image:url($A);mask-type:luminance;",
		// Luminance vs alpha on the solid red right half: alpha mode
		// would keep the right half at 1, luminance drops it to 0.213.
		"mask-image:url($Red);mask-mode:luminance;",
		"mask-image:url($Red);mask-mode:alpha;",
		// 101.5.3 mask-composite and 101.5.13 -webkit-mask-composite:
		// add keeps both disjoint halves, intersect empties both,
		// subtract keeps only A, exclude matches add on this fixture.
		"mask-image:url($A),url($B);mask-composite:add;",
		"mask-image:url($A),url($B);mask-composite:subtract;",
		"mask-image:url($A),url($B);mask-composite:intersect;",
		"mask-image:url($A),url($B);mask-composite:exclude;",
		"mask-image:url($A),url($B);-webkit-mask-composite:source-over;",
		"mask-image:url($A),url($B);-webkit-mask-composite:source-in;",
		// 101.5.7 mask-position, 101.5.8 mask-repeat, 101.5.9 mask-size.
		"mask-image:url($A);mask-position:50% 50%;mask-repeat:no-repeat;mask-size:contain;",
		// 101.5.6 mask-origin and 101.5.2 mask-clip (no border or
		// padding on the fixture, so every box is the same 96x48).
		"mask-image:url($A);mask-origin:padding-box;mask-clip:content-box;",
		// 101.5.12, .15, .16, .17, .18 -webkit- longhand aliases.
		"-webkit-mask-image:url($A);-webkit-mask-clip:border-box;" +
			"-webkit-mask-origin:border-box;-webkit-mask-position:0 0;" +
			"-webkit-mask-repeat:repeat;-webkit-mask-size:auto;",
		// Alias order: the later declaration wins in both directions.
		"mask-image:url($A);-webkit-mask-image:url($B);",
		"-webkit-mask-image:url($B);mask-image:url($A);",
		// Malformed values must preserve the earlier winner (here the
		// control, until the handlers are wired).
		"mask-image:url($A);mask-image:not-an-image();",
		"mask-image:url($A);mask-mode:alpha;mask-mode:bogus;",
		"mask-image:url($A),url($B);mask-composite:add;mask-composite:source-over-bogus;",
		"mask:url($A) alpha;mask:totally-bogus;",
	} {
		decl := strings.NewReplacer("$Red", maskRed).Replace(decl)
		// $A/$B expand inside assertMaskLayerOpen.
		assertMaskLayerOpen(t, decl, maskA, maskB, control)
	}
}

// TestPrintMaskLayerMissingResourceTerminates checks the 101.5
// missing-resource case: a mask-image that cannot be fetched must
// not hang or corrupt the page. The conversion completes, the fill
// and the following sibling are intact, and no soft mask is emitted.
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
		assertMaskLayerOpen(t, decl, "", "", control)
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

	// #008040 as normalized device RGB. A working SVG mask would
	// still emit this same fill op (the mask is paint-time), so the
	// Open pin is the absent soft mask in the raw PDF.
	found := false

	for _, fill := range ops.Fills {
		if fill.W == 96 && fill.H == 48 && fill.Color[1] > 0.49 && fill.Color[1] < 0.52 {
			found = true
		}
	}

	if !found {
		t.Fatalf("green rect fill missing from %v", ops.Fills)
	}

	if strings.Contains(string(raw), "/SMask") {
		t.Errorf("SVG mask already emits a soft mask; flip the baseline expectation")
	}
}
