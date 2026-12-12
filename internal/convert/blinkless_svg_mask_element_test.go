package convert

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/png"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/svg"
)

// Phase 101.5.10 SVG branch: CSS mask-image sources that reference
// an inline SVG <mask> element by fragment (url(#id)), plus the
// external url(file.svg#id) form through a data URI. The mask
// element rasterizes in internal/svg (RasterizeMask, ported from
// upstream Blinkless internal/svg/mask.go) and feeds the normal
// soft-mask writer, so every case below reads the embedded
// DeviceGray raster the same way blinkless_masks_test.go does.
//
// Upstream precedence (layout resolveSVGMaskLayer in
// mask_paint.go:261-295, svgMaskMode in internal/svg/mask.go:397):
// an explicit mask-mode wins, then a CSS mask-type on the masked
// element, then the mask element own mask-type (style declaration
// over attribute), with luminance as the element default.
//
// Alpha-mode note: alpha sampling reads the pixel alpha, so an
// opaque black mask rect samples 1 (shows) under alpha and 0 under
// luminance. The halves below discriminate on that pair; a
// transparent right half is the alpha-mode hiding case.

const svgMaskTileDecl = ";mask-size:128px 64px;mask-repeat:no-repeat;"

const svgMaskHalvesWhiteBlack = `<rect x="0" y="0" width="48" height="48" fill="#ffffff"/>` +
	`<rect x="48" y="0" width="48" height="48" fill="#000000"/>`

const svgMaskHalvesWhiteClear = `<rect x="0" y="0" width="48" height="48" fill="#ffffff"/>` +
	`<rect x="48" y="0" width="48" height="48" fill="#ffffff" fill-opacity="0"/>`

const svgMaskSolidRed = `<rect x="0" y="0" width="96" height="48" fill="#ff0000"/>`

// svgMaskHalvesUnit are the same white/black halves authored in
// objectBoundingBox maskContentUnits coordinates (0..1).
const svgMaskHalvesUnit = `<rect x="0" y="0" width="0.5" height="1" fill="#ffffff"/>` +
	`<rect x="0.5" y="0" width="0.5" height="1" fill="#000000"/>`

// renderInlineSVGMask renders the red 96x48 masked div plus a
// hidden inline SVG holding one <mask id="m"> with the given
// attributes and content, under decl on div.m.
func renderInlineSVGMask(t *testing.T, decl, maskAttrs, content string) []byte {
	t.Helper()

	body := `<svg width="96" height="48" viewBox="0 0 96 48" xmlns="http://www.w3.org/2000/svg" style="display:none">` +
		`<defs><mask id="m" ` + maskAttrs + `>` + content + `</mask></defs></svg>` +
		maskLayerBody

	raw, ops := maskLayerRender(t, maskLayerBase+"div.m{"+decl+"}", body)

	foundFill := false

	for _, fill := range ops.Fills {
		if fill.Color == [3]float64{1, 0, 0} && fill.W == 96 && fill.H == 48 {
			foundFill = true
		}
	}

	if !foundFill {
		t.Fatalf("%s: red source fill missing from %v", decl, ops.Fills)
	}

	foundText := false

	for _, text := range ops.Texts {
		if text.Text == "after" {
			foundText = true
		}
	}

	if !foundText {
		t.Fatalf("%s: sibling text missing from %v", decl, ops.Texts)
	}

	return raw
}

func assertInlineSVGMaskSamples(t *testing.T, decl, maskAttrs, content string, wantLeft, wantRight float64) {
	t.Helper()

	raw := renderInlineSVGMask(t, decl, maskAttrs, content)

	if !strings.Contains(string(raw), "/SMask") {
		t.Errorf("%s (mask %s): no soft mask emitted", decl, maskAttrs)
	}

	left, right := maskGraySamples(t, raw)

	if diff := left - wantLeft; diff < -0.01 || diff > 0.01 {
		t.Errorf("%s (mask %s): left sampled alpha %.3f, want %.3f", decl, maskAttrs, left, wantLeft)
	}

	if diff := right - wantRight; diff < -0.01 || diff > 0.01 {
		t.Errorf("%s (mask %s): right sampled alpha %.3f, want %.3f", decl, maskAttrs, right, wantRight)
	}
}

// TestBlinklessSVGMaskElementModes pins the sampled alphas for the
// inline SVG mask element branch: element mask-type, CSS mask-type
// and explicit mask-mode precedence, on white/black halves and on
// opaque red (alpha 1 vs luminance 0.2126).
func TestBlinklessSVGMaskElementModes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		decl      string
		maskAttrs string
		content   string
		wantLeft  float64
		wantRight float64
	}{
		// Element default is luminance: white shows, black hides.
		{"element default luminance on halves",
			"mask-image:url(#m)" + svgMaskTileDecl, "", svgMaskHalvesWhiteBlack, 1, 0},
		// Explicit element alpha: opaque black samples its alpha, 1.
		{"element mask-type alpha on halves",
			"mask-image:url(#m)" + svgMaskTileDecl, `mask-type="alpha"`, svgMaskHalvesWhiteBlack, 1, 1},
		{"element mask-type luminance on halves",
			"mask-image:url(#m)" + svgMaskTileDecl, `mask-type="luminance"`, svgMaskHalvesWhiteBlack, 1, 0},
		// Alpha mode hides the transparent half.
		{"element mask-type alpha on transparent half",
			"mask-image:url(#m)" + svgMaskTileDecl, `mask-type="alpha"`, svgMaskHalvesWhiteClear, 1, 0},
		// CSS mask-type on the masked element replaces match-source
		// and beats the element declaration.
		{"css mask-type luminance over element alpha",
			"mask-image:url(#m);mask-type:luminance" + svgMaskTileDecl, `mask-type="alpha"`, svgMaskHalvesWhiteBlack, 1, 0},
		{"css mask-type alpha over element luminance",
			"mask-image:url(#m);mask-type:alpha" + svgMaskTileDecl, `mask-type="luminance"`, svgMaskHalvesWhiteBlack, 1, 1},
		// Explicit mask-mode beats both CSS mask-type and element.
		{"mask-mode luminance over css alpha and element alpha",
			"mask-image:url(#m);mask-type:alpha;mask-mode:luminance" + svgMaskTileDecl, `mask-type="alpha"`,
			svgMaskHalvesWhiteBlack, 1, 0},
		{"mask-mode alpha over css luminance and element luminance",
			"mask-image:url(#m);mask-type:luminance;mask-mode:alpha" + svgMaskTileDecl, `mask-type="luminance"`,
			svgMaskHalvesWhiteBlack, 1, 1},
		// Opaque red discriminates the sampling mode itself.
		{"element alpha on opaque red",
			"mask-image:url(#m)" + svgMaskTileDecl, `mask-type="alpha"`, svgMaskSolidRed, 1, 1},
		{"element default luminance on opaque red",
			"mask-image:url(#m)" + svgMaskTileDecl, "", svgMaskSolidRed, 0.2126, 0.2126},
		{"mask-mode alpha on opaque red",
			"mask-image:url(#m);mask-mode:alpha" + svgMaskTileDecl, `mask-type="luminance"`, svgMaskSolidRed, 1, 1},
		{"mask-mode luminance on opaque red",
			"mask-image:url(#m);mask-mode:luminance" + svgMaskTileDecl, `mask-type="alpha"`, svgMaskSolidRed, 0.2126, 0.2126},
		// Style declaration on the element beats the default and
		// beats the attribute (upstream svgMaskProperty order).
		{"element style mask-type alpha on opaque red",
			"mask-image:url(#m)" + svgMaskTileDecl, `style="mask-type:alpha"`, svgMaskSolidRed, 1, 1},
		{"element style alpha over attribute luminance on opaque red",
			"mask-image:url(#m)" + svgMaskTileDecl, `mask-type="luminance" style="mask-type:alpha"`, svgMaskSolidRed, 1, 1},
		{"element style luminance over attribute alpha on opaque red",
			"mask-image:url(#m)" + svgMaskTileDecl, `mask-type="alpha" style="mask-type:luminance"`, svgMaskSolidRed, 0.2126,
			0.2126},
		// maskContentUnits objectBoundingBox: content authored in
		// the unit box, element default luminance.
		{"maskContentUnits objectBoundingBox unit halves",
			"mask-image:url(#m)" + svgMaskTileDecl, `maskContentUnits="objectBoundingBox"`, svgMaskHalvesUnit, 1, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertInlineSVGMaskSamples(t, tc.decl, tc.maskAttrs, tc.content, tc.wantLeft, tc.wantRight)
		})
	}
}

// TestBlinklessSVGMaskElementMissingIDKeepsUnmasked pins the
// upstream outcome for a fragment with no matching mask element:
// resolveSVGMaskLayer leaves the layer unresolved and the group
// paints unmasked. Locally the placed raster reads 1 everywhere
// (opaque carrier), so the red source shows in full.
func TestBlinklessSVGMaskElementMissingIDKeepsUnmasked(t *testing.T) {
	t.Parallel()

	raw := renderInlineSVGMask(t, "mask-image:url(#nope)"+svgMaskTileDecl, "", svgMaskHalvesWhiteBlack)

	left, right := maskGraySamples(t, raw)
	if left < 0.99 || right < 0.99 {
		t.Errorf("missing mask id samples = %.3f, %.3f, want unmasked 1, 1", left, right)
	}
}

// TestBlinklessSVGMaskElementExternalDataURI exercises the
// non-empty resource fragment form, url(<data>.svg#m): the
// resolver fetches the data URI and RasterizeMask reads element m
// from it (luminance default on white/black halves).
func TestBlinklessSVGMaskElementExternalDataURI(t *testing.T) {
	t.Parallel()

	external := `<svg xmlns="http://www.w3.org/2000/svg" width="96" height="48" viewBox="0 0 96 48">` +
		`<defs><mask id="m">` + svgMaskHalvesWhiteBlack + `</mask></defs></svg>`

	uri := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(external))

	decl := "mask-image:url(" + uri + "#m)" + svgMaskTileDecl
	raw, _ := maskLayerRender(t, maskLayerBase+"div.m{"+decl+"}", maskLayerBody)

	if !strings.Contains(string(raw), "/SMask") {
		t.Fatalf("external svg mask emitted no soft mask")
	}

	left, right := maskGraySamples(t, raw)
	if diff := left - 1; diff < -0.01 || diff > 0.01 {
		t.Errorf("external left sampled alpha %.3f, want 1", left)
	}

	if diff := right - 0; diff < -0.01 || diff > 0.01 {
		t.Errorf("external right sampled alpha %.3f, want 0", right)
	}
}

// svgMaskAlphaAt samples the alpha byte of a decoded PNG at (x, y).
func svgMaskAlphaAt(t *testing.T, pngBytes []byte, x, y int) uint32 {
	t.Helper()

	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatal(err)
	}

	rCh, gCh, bCh, aCh := img.At(x, y).RGBA()

	_ = [3]uint32{rCh, gCh, bCh}

	return aCh >> 8
}

// svgMaskCheckSample pins the red sample at (2, 24) inside [lo, hi].
func svgMaskCheckSample(t *testing.T, pngBytes []byte, label, want string, lo, hi uint32) {
	t.Helper()

	if got := svgMaskAlphaAt(t, pngBytes, 2, 24); got < lo || got > hi {
		t.Errorf("%s red sample = %d, want %s", label, got, want)
	}
}

// TestSVGMaskRasterizeDirectModes checks the local RasterizeMask
// port directly: sampled alpha bytes for opaque red under alpha
// (255) and luminance (54, 0.2126*255), match-source resolution
// through the element mask-type, and the not-found sentinel.
func TestSVGMaskRasterizeDirectModes(t *testing.T) {
	t.Parallel()

	source := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="96" height="48" viewBox="0 0 96 48">` +
		`<defs><mask id="m" mask-type="luminance">` + svgMaskSolidRed + `</mask></defs></svg>`)

	pngBytes, w, h, err := svg.RasterizeMask(source, "m", 96, 48, "alpha")
	if err != nil {
		t.Fatal(err)
	}

	if w != 96 || h != 48 {
		t.Fatalf("alpha mode logical size = %dx%d, want 96x48", w, h)
	}

	svgMaskCheckSample(t, pngBytes, "alpha mode", "255", 255, 255)

	pngBytes, _, _, err = svg.RasterizeMask(source, "m", 96, 48, "match-source")
	if err != nil {
		t.Fatal(err)
	}

	svgMaskCheckSample(t, pngBytes, "match-source (element luminance)", "about 54", 53, 55)

	pngBytes, _, _, err = svg.RasterizeMask(source, "m", 96, 48, "luminance")
	if err != nil {
		t.Fatal(err)
	}

	svgMaskCheckSample(t, pngBytes, "luminance mode", "about 54", 53, 55)

	if _, _, _, err := svg.RasterizeMask(source, "nope", 96, 48, "alpha"); !errors.Is(err, svg.ErrMaskNotFound) {
		t.Errorf("missing id error = %v, want ErrMaskNotFound", err)
	}
}
