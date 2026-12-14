package convert

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
	"github.com/chinmay-sawant/skialess/bitmap"
)

// Phase 101.4 clipping evidence (clip, clip-path, clip-rule).
//
// clip-path basic shapes and clip-rule mask raster layers: PageOps only
// carries image boxes, so those cases render through imageout and sample
// exact pixels (star center vs arm vs corner). The deprecated clip rect
// truncates fill rects, which PageOps reports exactly, so those cases use
// pdf.ParsePageOps like blinkless_overflow_test.go.
//
// Coordinates for the raster cases: a 40x40px box at the origin, so the
// star center is pixel (20,20), a top-arm interior point is (20,8), and
// the corner (1,1) sits outside every shape below. PDF cases use layout
// coordinates (origin top-left of the page, y down) converted back from
// PageOps PDF space with the same page's media box height.

// clipStarPolygon is a self-intersecting pentagram (upstream Blinkless
// behaviorClipStarPolygon, css_behavior_clip_rule_test.go:16): its center
// is inside the twice-wound inner pentagon, so nonzero keeps it painted
// and evenodd cuts it out.
const clipStarPolygon = "polygon(50% 10%, 73.5% 82.4%, 12% 37.6%, 88% 37.6%, 26.5% 82.4%)"

func clipRed() [3]float64 { return [3]float64{1, 0, 0} }

func clipLime() [3]float64 { return [3]float64{0, 1, 0} }

func clipRedPx() color.NRGBA { return color.NRGBA{R: 255, A: 255} }

func clipNear(a, b float64) bool { return math.Abs(a-b) <= 0.02 }

// printClipOps renders one document and returns its page ops without a
// page-count assertion (the two-page sibling case needs two pages).
func printClipOps(t *testing.T, rules, body string) *pdf.PageOps {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body style="margin:0">` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	ops, err := pdf.ParsePageOps(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	return ops
}

// clipLayoutRect is a fill in layout coordinates (x, y from the page top-left).
type clipLayoutRect struct {
	page       int
	x, y, w, h float64
}

func clipFindFill(t *testing.T, ops *pdf.PageOps, want [3]float64) (clipLayoutRect, bool) {
	t.Helper()

	for _, fill := range ops.Fills {
		if fill.Color == want {
			pageH := ops.MediaBoxes[fill.Page][3]

			return clipLayoutRect{
				page: fill.Page, x: fill.X, w: fill.W, h: fill.H,
				y: pageH - fill.Y - fill.H,
			}, true
		}
	}

	return clipLayoutRect{}, false
}

func clipWantFill(t *testing.T, name string, ops *pdf.PageOps, want [3]float64, wantRect clipLayoutRect) {
	t.Helper()

	got, ok := clipFindFill(t, ops, want)
	if !ok {
		t.Fatalf("%s: no fill with color %v, fills=%v", name, want, ops.Fills)
	}

	if got.page != wantRect.page || !clipNear(got.x, wantRect.x) || !clipNear(got.y, wantRect.y) ||
		!clipNear(got.w, wantRect.w) || !clipNear(got.h, wantRect.h) {
		t.Errorf("%s: fill %+v, want %+v", name, got, wantRect)
	}
}

// clipRedDataURI builds a solid opaque red 40x40 PNG as a data URI.
func clipRedDataURI(t *testing.T) string {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, 40, 40))

	for y := range 40 {
		for x := range 40 {
			img.SetNRGBA(x, y, clipRedPx())
		}
	}

	var buf bytes.Buffer

	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}

	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

var errClipNotDataURI = errors.New("not a base64 data URL")

// clipDataURIImages is a RenderOptions.Images that decodes data: URLs the
// way internal/imageout/imageout_test.go dataURIImages does.
func clipDataURIImages(src string) ([]byte, error) {
	if !strings.HasPrefix(src, "data:") {
		return nil, errClipNotDataURI
	}

	rest := src[len("data:"):]

	comma := strings.IndexByte(rest, ',')
	if comma < 0 {
		return nil, errClipNotDataURI
	}

	if !strings.Contains(rest[:comma], "base64") {
		return nil, errClipNotDataURI
	}

	data, err := base64.StdEncoding.DecodeString(rest[comma+1:])
	if err != nil {
		return nil, fmt.Errorf("decode base64 data URI: %w", err)
	}

	return data, nil
}

// clipRenderImage rasterizes one HTML document through blinkless + skialess/bitmap.
func clipRenderImage(t *testing.T, source string) image.Image {
	t.Helper()

	ctx := t.Context()

	doc, err := blinkhtml.Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := blinkcss.Apply(ctx, doc, blinkcss.Options{
		WidthPx:  200,
		HeightPx: 200,
		Media:    "screen",
	})
	if err != nil {
		t.Fatalf("css: %v", err)
	}

	display, err := blinklayout.DisplayListOptions(ctx, styled, blinklayout.Options{
		Images: clipDataURIImages,
	})
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	defer display.Release()

	img, err := bitmap.PaintWithOptions(ctx, display, bitmap.PaintOptions{})
	if err != nil {
		t.Fatalf("paint: %v", err)
	}

	return img
}

// clipLayoutOpImage extracts the masked OpImage emitted by internal/layout
// (used by clip-path:url(#id) tests that exercise internal/layout/clip_path_url.go)
// onto a 200x200 white canvas without invoking any local CPU rasterizer.
func clipLayoutOpImage(t *testing.T, source string) image.Image {
	t.Helper()

	root, err := html.Parse(source)
	if err != nil {
		t.Fatal(err)
	}

	font, err := pdf.DefaultFont()
	if err != nil {
		t.Fatalf("default font: %v", err)
	}

	res, err := layout.LayoutContext(t.Context(), root, layout.Options{
		Width: 200 * 72.0 / 96.0, Height: 200 * 72.0 / 96.0, Font: font,
		Background: true, Images: clipDataURIImages,
	})
	if err != nil {
		t.Fatalf("layout: %v", err)
	}

	canvas := image.NewNRGBA(image.Rect(0, 0, 200, 200))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)

	for i := range res.Ops {
		op := &res.Ops[i]
		if op.Kind != layout.OpImage {
			continue
		}

		data, _, _ := op.ImageBytes()
		decoded, err := png.Decode(bytes.NewReader(data))

		if err != nil {
			t.Fatalf("decode OpImage PNG: %v", err)
		}

		drawClipLayoutOpImage(canvas, op, decoded)
	}

	return canvas
}

func drawClipLayoutOpImage(canvas *image.NRGBA, operation *layout.Op, decoded image.Image) {
	const ptToPx = 96.0 / 72.0

	dstX := int(math.Round(operation.X * ptToPx))
	dstY := int(math.Round(operation.Y * ptToPx))
	dstW := int(math.Round(operation.W * ptToPx))
	dstH := int(math.Round(operation.H * ptToPx))
	srcB := decoded.Bounds()

	for y := range dstH {
		sy := srcB.Min.Y + y*srcB.Dy()/dstH

		for x := range dstW {
			sx := srcB.Min.X + x*srcB.Dx()/dstW
			c, ok := color.NRGBAModel.Convert(decoded.At(sx, sy)).(color.NRGBA)

			if ok && c.A > 0 {
				canvas.SetNRGBA(dstX+x, dstY+y, c)
			}
		}
	}
}

func clipPixel(t *testing.T, img image.Image, x, y int) color.NRGBA {
	t.Helper()

	c, ok := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	if !ok {
		t.Fatalf("pixel (%d,%d) is not NRGBA", x, y)
	}

	return c
}

// clipImgStarRed renders the star-clipped img with the given extra style
// and reports whether the star center pixel (20,20) stays red.
func clipImgStarRed(t *testing.T, style string) bool {
	t.Helper()

	src := clipRedDataURI(t)
	source := `<html><head><style>body{margin:0}</style></head><body style="margin:0">` +
		`<img src="` + src + `" style="display:block;width:40px;height:40px;` + style + `"></body></html>`

	img := clipLayoutOpImage(t, source)

	return clipPixel(t, img, 20, 20) == clipRedPx()
}

func TestPrintClipPathBasicShapes(t *testing.T) {
	t.Parallel()

	src := clipRedDataURI(t)

	cases := []struct {
		name      string
		style     string
		centerRed bool
		cornerRed bool
	}{
		{"no clip control", "", true, true},
		{"inset cuts corners", "clip-path:inset(25%)", true, false},
		{"circle cuts corners", "clip-path:circle(30% at 50% 50%)", true, false},
		{"ellipse cuts corners", "clip-path:ellipse(25% 10% at 50% 50%)", true, false},
		{"triangle cuts top corner", "clip-path:polygon(50% 0%, 100% 100%, 0% 100%)", true, false},
		{"polygon inline nonzero keeps star center", "clip-path:" + clipStarPolygon, true, false},
		{"url missing leaves image unchanged", "clip-path:url(#missing)", true, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			source := `<html><head><style>body{margin:0}</style></head><body style="margin:0">` +
				`<img src="` + src + `" style="display:block;width:40px;height:40px;` + tc.style + `"></body></html>`
			img := clipRenderImage(t, source)

			// The triangle case keeps (20,35) painted instead of the center.
			centerX, centerY := 20, 20
			if tc.name == "triangle cuts top corner" {
				centerY = 35
			}

			if got := clipPixel(t, img, centerX, centerY) == clipRedPx(); got != tc.centerRed {
				t.Errorf("inside point (%d,%d) red=%v, want %v", centerX, centerY, got, tc.centerRed)
			}

			if got := clipPixel(t, img, 1, 1) == clipRedPx(); got != tc.cornerRed {
				t.Errorf("corner (1,1) red=%v, want %v", got, tc.cornerRed)
			}
		})
	}
}

func TestPrintClipRuleStar(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		style     string
		centerRed bool
	}{
		{"default nonzero keeps center", "clip-path:" + clipStarPolygon, true},
		{"clip-rule nonzero keeps center", "clip-path:" + clipStarPolygon + ";clip-rule:nonzero", true},
		{"clip-rule evenodd cuts center", "clip-path:" + clipStarPolygon + ";clip-rule:evenodd", false},
		{"inline evenodd wins over clip-rule nonzero",
			"clip-path:polygon(evenodd, 50% 10%, 73.5% 82.4%, 12% 37.6%, 88% 37.6%, 26.5% 82.4%);clip-rule:nonzero", false},
		{"clip-rule alone has no paint effect", "clip-rule:evenodd", true},
		{"malformed clip-rule keeps earlier evenodd",
			"clip-path:" + clipStarPolygon + ";clip-rule:evenodd;clip-rule:bogus", false},
		{"malformed clip-rule alone keeps nonzero default",
			"clip-path:" + clipStarPolygon + ";clip-rule:bogus", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := clipImgStarRed(t, tc.style); got != tc.centerRed {
				t.Errorf("star center red=%v, want %v", got, tc.centerRed)
			}
		})
	}

	t.Run("evenodd keeps the top arm painted", func(t *testing.T) {
		t.Parallel()

		src := clipRedDataURI(t)
		source := `<html><head><style>body{margin:0}</style></head><body style="margin:0">` +
			`<img src="` + src + `" style="display:block;width:40px;height:40px;clip-path:` +
			clipStarPolygon + `;clip-rule:evenodd"></body></html>`
		img := clipRenderImage(t, source)

		if got := clipPixel(t, img, 20, 8); got != clipRedPx() {
			t.Errorf("top arm pixel (20,8) = %v, want red", got)
		}
	})

	t.Run("clip-rule inherits from parent", func(t *testing.T) {
		t.Parallel()

		src := clipRedDataURI(t)
		source := `<html><head><style>body{margin:0}</style></head><body style="margin:0">` +
			`<div style="clip-rule:evenodd"><img src="` + src +
			`" style="display:block;width:40px;height:40px;clip-path:` + clipStarPolygon + `"></div></body></html>`
		img := clipRenderImage(t, source)

		if got := clipPixel(t, img, 20, 20); got == clipRedPx() {
			t.Errorf("inherited evenodd kept star center %v painted, want hole", got)
		}
	})
}

func TestPrintClipRuleBackground(t *testing.T) {
	t.Parallel()

	src := clipRedDataURI(t)

	for _, tc := range []struct {
		name      string
		rule      string
		centerRed bool
	}{
		{"nonzero keeps background star center", "nonzero", true},
		{"evenodd cuts background star center", "evenodd", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			style := "width:40px;height:40px;background-image:url(" + src +
				");background-size:40px 40px;clip-path:" + clipStarPolygon + ";clip-rule:" + tc.rule
			source := `<html><head><style>body{margin:0}</style></head><body style="margin:0"><div style="` + style +
				`"></div></body></html>`
			img := clipRenderImage(t, source)

			if got := clipPixel(t, img, 20, 20) == clipRedPx(); got != tc.centerRed {
				t.Errorf("background star center red=%v, want %v", got, tc.centerRed)
			}
		})
	}
}

func TestPrintClipPathURLReference(t *testing.T) {
	t.Parallel()

	// clip-path:url(#id) naming an SVG <clipPath> in the same document clips
	// the img to the polygon, resolved by internal/layout/clip_path_url.go.
	// The polygon carries no clip-rule, so the SVG default applies: nonzero
	// (break_clip.go bcCollectClips initializes canvas.NonZero; pinned by
	// TestSVGClipPathRasterRules nonzero star centre painted). The
	// double-wound pentagram centre therefore stays painted, exactly like
	// the basic-shape star case above, and the bare corner proves the clip
	// applied. The earlier hole expectation here contradicted that pinned
	// nonzero behaviour and is corrected accordingly.
	src := clipRedDataURI(t)
	// The svg defs come after the img so their (zero-size) box cannot shift
	// the sampled pixels; a url(#id) resolver must find the clipPath
	// anywhere in the document.
	source := `<html><head><style>body{margin:0}</style></head><body style="margin:0">` +
		`<img src="` + src + `" style="display:block;width:40px;height:40px;clip-path:url(#star)">` +
		`<svg width="0" height="0"><defs><clipPath id="star">` +
		`<polygon points="20,4 29.4,33 4.8,15 35.2,15 10.6,33"/></clipPath></defs></svg></body></html>`

	img := clipLayoutOpImage(t, source)

	if got := clipPixel(t, img, 20, 20); got != clipRedPx() {
		t.Errorf("url(#star) star center = %v, want red (nonzero default keeps the double-wound centre)", got)
	}

	if got := clipPixel(t, img, 1, 1); got == clipRedPx() {
		t.Errorf("url(#star) kept corner %v painted, want clipped bare", got)
	}

	if got := clipPixel(t, img, 20, 8); got != clipRedPx() {
		t.Errorf("url(#star) top arm (20,8) = %v, want red", got)
	}
}

func TestPrintClipRectAbspos(t *testing.T) {
	t.Parallel()

	body := `<div class="box"></div><aside class="next"></aside>`
	sibling := clipLayoutRect{page: 0, x: 0, y: 0, w: 30, h: 20}

	cases := []struct {
		name    string
		decl    string
		want    clipLayoutRect
		wantRed bool
	}{
		{"control without clip", "", clipLayoutRect{page: 0, x: 20, y: 20, w: 80, h: 60}, true},
		{"rect truncates all edges", "clip:rect(10pt, 50pt, 40pt, 15pt)",
			clipLayoutRect{page: 0, x: 35, y: 30, w: 35, h: 30}, true},
		{"rect auto edges keep border box sides", "clip:rect(auto, 50pt, auto, auto)",
			clipLayoutRect{page: 0, x: 20, y: 20, w: 50, h: 60}, true},
		{"rect percent edges resolve on border box", "clip:rect(10%, 50%, 50%, 25%)",
			clipLayoutRect{page: 0, x: 40, y: 26, w: 20, h: 24}, true},
		{"clip auto keeps full box", "clip:auto", clipLayoutRect{page: 0, x: 20, y: 20, w: 80, h: 60}, true},
		{"empty rect hides the box", "clip:rect(40pt, 50pt, 10pt, 15pt)", clipLayoutRect{}, false},
		{"lone malformed rect keeps full box", "clip:rect(bogus, 50pt, 40pt, 15pt)",
			clipLayoutRect{page: 0, x: 20, y: 20, w: 80, h: 60}, true},
		{"malformed rect keeps earlier valid rect",
			"clip:rect(10pt, 50pt, 40pt, 15pt);clip:rect(bogus, 50pt, 40pt, 15pt)",
			clipLayoutRect{page: 0, x: 35, y: 30, w: 35, h: 30}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ops := printClipOps(t, clipBoxRulesWithDecl(tc.decl), body)

			if tc.wantRed {
				clipWantFill(t, tc.name, ops, clipRed(), tc.want)
			} else if _, found := clipFindFill(t, ops, clipRed()); found {
				t.Errorf("%s: red fill survived an empty rect, fills=%v", tc.name, ops.Fills)
			}

			// The following sibling stays fully visible in every case.
			clipWantFill(t, tc.name+" sibling", ops, clipLime(), sibling)
		})
	}
}

func clipBoxRulesWithDecl(decl string) string {
	rules := ".box{position:absolute;left:20pt;top:20pt;width:80pt;height:60pt;background:red"
	if decl != "" {
		rules += ";" + decl
	}

	return rules + "}.next{width:30pt;height:20pt;background:lime}"
}

func TestPrintClipRectIgnoredWhenNotAbspos(t *testing.T) {
	t.Parallel()

	// CSS 2.1: clip applies only to absolutely positioned boxes. Static and
	// relative boxes keep their paint (upstream clipDeprecatedRect).
	for _, position := range []string{"static", "relative"} {
		t.Run(position, func(t *testing.T) {
			t.Parallel()

			body := `<div class="box"></div><aside class="next"></aside>`
			base := func(decl string) *pdf.PageOps {
				rules := ".box{position:" + position + ";width:80pt;height:60pt;background:red"
				if decl != "" {
					rules += ";" + decl
				}

				return printClipOps(t, rules+"}.next{width:30pt;height:20pt;background:lime}", body)
			}

			control, ok := clipFindFill(t, base(""), clipRed())
			if !ok {
				t.Fatalf("%s control: red fill missing", position)
			}

			got, ok := clipFindFill(t, base("clip:rect(10pt, 50pt, 40pt, 15pt)"), clipRed())
			if !ok || got != control {
				t.Errorf("%s: clipped fill %+v (found=%v), want control %+v", position, got, ok, control)
			}
		})
	}
}

func TestPrintClipSiblingSecondPage(t *testing.T) {
	t.Parallel()

	body := `<div class="box"></div><div class="spacer"></div><aside class="next"></aside>`
	base := "position:absolute;left:20pt;top:20pt;width:80pt;height:60pt;background:red;"

	for _, tc := range []struct {
		name string
		decl string
		want clipLayoutRect
	}{
		{"control", "", clipLayoutRect{page: 0, x: 20, y: 20, w: 80, h: 60}},
		{"clipped on page one", "clip:rect(10pt, 50pt, 40pt, 15pt);",
			clipLayoutRect{page: 0, x: 35, y: 30, w: 35, h: 30}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rules := ".box{" + base + tc.decl + "}" +
				".spacer{height:850pt}.next{width:30pt;height:20pt;background:lime}"
			ops := printClipOps(t, rules, body)

			if ops.Pages != 2 {
				t.Fatalf("pages = %d, want 2; fills=%v", ops.Pages, ops.Fills)
			}

			clipWantFill(t, tc.name, ops, clipRed(), tc.want)

			next, ok := clipFindFill(t, ops, clipLime())
			if !ok || next.page != 1 || !clipNear(next.w, 30) || !clipNear(next.h, 20) {
				t.Errorf("%s: following sibling on page two = %+v (found=%v), want page 1 at 30x20",
					tc.name, next, ok)
			}
		})
	}
}
