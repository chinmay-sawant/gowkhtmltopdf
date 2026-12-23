package convert

import (
	"encoding/base64"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// compositingPDF renders rules+body on one uncompressed A4 page and returns
// the raw PDF bytes plus the PageOps drawing record.
func compositingPDF(t *testing.T, rules, body string) ([]byte, *pdf.PageOps) {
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

	return raw, ops
}

// The shared fixture is a two-stripe backdrop (red left, blue right), a white
// shape absolutely positioned across the center boundary at x=80pt, and a
// plain lime sibling after the backdrop. Compositing declarations go on
// .shape unless a test says otherwise.
const compositingRules = "main{width:160pt}" +
	".wrap{position:relative;width:160pt;height:48pt}" +
	".stripe{float:left;width:80pt;height:48pt}.s1{background:red}.s2{background:blue}" +
	".shape{position:absolute;left:60pt;top:12pt;width:40pt;height:24pt;background:white;"

const compositingNextRule = ".next{width:160pt;height:12pt;background:#0f0}"

const compositingBody = `<main><div class="wrap"><div class="stripe s1"></div>` +
	`<div class="stripe s2"></div><div class="shape"></div></div><div class="next"></div></main>`

func compositingFixture(t *testing.T, shapeDecl, extra string) ([]byte, *pdf.PageOps) {
	t.Helper()

	return compositingPDF(t, compositingRules+shapeDecl+"}"+extra+compositingNextRule, compositingBody)
}

// compositingForms returns the stream bodies of every Form XObject in an
// uncompressed PDF, so a test can assert which operators landed in a group
// buffer instead of the page stream.
func compositingForms(raw string) []string {
	var streams []string

	for {
		marker := strings.Index(raw, "/Subtype /Form")
		if marker < 0 {
			return streams
		}

		raw = raw[marker:]

		start := strings.Index(raw, "stream\n")
		if start < 0 {
			return streams
		}

		start += len("stream\n")

		end := strings.Index(raw[start:], "\nendstream")
		if end < 0 {
			return streams
		}

		streams = append(streams, raw[start:start+end])
		raw = raw[start+end:]
	}
}

func compositingFill(t *testing.T, ops *pdf.PageOps, color [3]float64) pdf.FillRect {
	t.Helper()

	var found []pdf.FillRect

	for _, fill := range ops.Fills {
		if fill.Color == color {
			found = append(found, fill)
		}
	}

	if len(found) != 1 {
		t.Fatalf("fills of color %v = %v, want exactly one", color, found)
	}

	return found[0]
}

// assertCompositingBase checks the center/halo geometry of the shared
// fixture: the white shape (x=60..100) crosses the stripe boundary at x=80,
// so its center sample sits over the seam and its halo reaches both stripes.
// The lime sibling after the backdrop must keep its own geometry and color.
func assertCompositingBase(t *testing.T, ops *pdf.PageOps) {
	t.Helper()

	red := compositingFill(t, ops, [3]float64{1, 0, 0})
	blue := compositingFill(t, ops, [3]float64{0, 0, 1})
	shape := compositingFill(t, ops, [3]float64{1, 1, 1})
	lime := compositingFill(t, ops, [3]float64{0, 1, 0})

	near := func(name string, got, want float64) {
		t.Helper()

		if math.Abs(got-want) > 0.01 {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}

	near("red stripe x", red.X, 0)
	near("red stripe w", red.W, 80)
	near("blue stripe x", blue.X, 80)
	near("blue stripe w", blue.W, 80)
	near("shape x", shape.X, 60)
	near("shape w", shape.W, 40)
	near("shape y", shape.Y, 805.89)
	near("shape h", shape.H, 24)
	near("lime sibling w", lime.W, 160)
	near("lime sibling h", lime.H, 12)

	if !(shape.X < 80 && shape.X+shape.W > 80) {
		t.Errorf("shape %v does not cross the stripe seam at x=80", shape)
	}
}

// assertNoLimeInForms fails when the plain lime sibling leaked into any
// transparency group buffer: it must paint in the page stream only.
func assertNoLimeInForms(t *testing.T, raw string) {
	t.Helper()

	for idx, form := range compositingForms(raw) {
		if strings.Contains(form, "0 1 0 rg") {
			t.Errorf("form %d captured the plain lime sibling: %q", idx, form)
		}
	}
}

func TestPrintCompositingOpacity(t *testing.T) {
	t.Parallel()

	controlRaw, control := compositingFixture(t, "", "")
	assertCompositingBase(t, control)

	compositingCheckOpacityControl(t, controlRaw)

	for _, testCase := range []struct {
		name       string
		decl       string
		wantCA     string
		wantGS     int
		extraRules string
	}{
		{"number", "opacity:0.5;", "/CA 0.5 /ca 0.5", 1, ""},
		{"percentage", "opacity:50%;", "/CA 0.5 /ca 0.5", 1, ""},
		{"malformed keeps earlier", "opacity:0.5;opacity:bogus;", "/CA 0.5 /ca 0.5", 1, ""},
		{"ancestor multiplies", "opacity:0.5;", "/CA 0.25 /ca 0.25", 3, ".wrap{opacity:0.5}"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			raw, ops := compositingFixture(t, testCase.decl, testCase.extraRules)
			text := string(raw)

			if !slices.Equal(ops.Fills, control.Fills) {
				t.Errorf("fills changed beyond alpha:\ngot  %v\nwant %v", ops.Fills, control.Fills)
			}

			if !strings.Contains(text, testCase.wantCA) {
				t.Errorf("PDF lacks %q", testCase.wantCA)
			}

			if got := strings.Count(text, " gs\n"); got != testCase.wantGS {
				t.Errorf("gs operators = %d, want %d", got, testCase.wantGS)
			}

			// The sibling paints before any gs in the page stream, so no
			// residual alpha can reach it.
			if lime, gs := strings.Index(text, "0 1 0 rg"), strings.Index(text, " gs\n"); lime < 0 || gs < 0 || lime > gs {
				t.Errorf("lime sibling at %d is not before first gs at %d", lime, gs)
			}

			assertNoLimeInForms(t, text)
		})
	}

	compositingCheckAncestorStripes(t)
}

// compositingCheckOpacityControl pins the no-opacity control: no
// group form and no graphics state.
func compositingCheckOpacityControl(t *testing.T, controlRaw []byte) {
	t.Helper()

	if len(compositingForms(string(controlRaw))) != 0 || strings.Contains(string(controlRaw), " gs\n") {
		t.Fatalf("control unexpectedly carries group or graphics state: %q", controlRaw)
	}
}

// compositingCheckAncestorStripes pins the ancestor opacity on the
// backdrop stripes.
func compositingCheckAncestorStripes(t *testing.T) {
	t.Helper()

	t.Run("ancestor keeps half on stripes", func(t *testing.T) {
		t.Parallel()

		raw, _ := compositingFixture(t, "opacity:0.5;", ".wrap{opacity:0.5}")
		if !strings.Contains(string(raw), "/CA 0.5 /ca 0.5") || !strings.Contains(string(raw), "q\n/opa0_5 gs\n1 0 0 rg") {
			t.Errorf("stripes do not carry the ancestor 0.5 alpha")
		}
	})
}

func TestPrintCompositingFilterOpacity(t *testing.T) {
	t.Parallel()

	_, control := compositingFixture(t, "", "")
	assertCompositingBase(t, control)

	for _, testCase := range []struct {
		name   string
		decl   string
		wantCA string
	}{
		{"filter opacity", "filter:opacity(0.5);", "/CA 0.5 /ca 0.5"},
		{"malformed keeps earlier", "filter:opacity(0.5);filter:bogus(1);", "/CA 0.5 /ca 0.5"},
		{"webkit then standard", "-webkit-filter:opacity(0.25);filter:opacity(0.5);", "/CA 0.5 /ca 0.5"},
		{"standard then webkit", "filter:opacity(0.5);-webkit-filter:opacity(0.25);", "/CA 0.25 /ca 0.25"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			raw, ops := compositingFixture(t, testCase.decl, "")
			text := string(raw)

			if !slices.Equal(ops.Fills, control.Fills) {
				t.Errorf("fills changed beyond alpha:\ngot  %v\nwant %v", ops.Fills, control.Fills)
			}

			if !strings.Contains(text, testCase.wantCA) {
				t.Errorf("PDF lacks %q", testCase.wantCA)
			}

			if strings.Contains(text, "/CA 0.125") {
				t.Errorf("both alias declarations multiplied into opacity 0.125")
			}

			assertNoLimeInForms(t, text)
		})
	}
}

// TestPrintCompositingFilterImageFunctions asserts only the filter functions
// the image consumer actually applies (blur, grayscale, invert in
// applyImageFilterToImage). The remaining parsed functions (brightness,
// contrast, sepia, saturate, hue-rotate, drop-shadow) have no apply case and
// stay partial; they are not asserted here.
func TestPrintCompositingFilterImageFunctions(t *testing.T) {
	t.Parallel()

	logo, err := os.ReadFile("../../testdata/golden/logo.png")
	if err != nil {
		t.Fatal(err)
	}

	body := `<main><img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(logo) + `">` +
		`<div class="next"></div></main>`

	rules := "img{width:80pt;height:53pt}"

	controlRaw, control := compositingPDF(t, rules+compositingNextRule, body)
	if len(control.Images) != 1 {
		t.Fatalf("control images = %v, want one logo placement", control.Images)
	}

	imageFor := func(decl string) ([]byte, *pdf.PageOps) {
		t.Helper()

		return compositingPDF(t, rules+"img{"+decl+"}"+compositingNextRule, body)
	}

	for _, decl := range []string{"filter:invert(1);", "filter:grayscale(1);"} {
		raw, ops := imageFor(decl)

		if string(raw) == string(controlRaw) {
			t.Errorf("%s left the image bytes unchanged", decl)
		}

		if !slices.Equal(ops.Images, control.Images) {
			t.Errorf("%s moved the image: %v, want %v", decl, ops.Images, control.Images)
		}

		if !slices.Equal(ops.Fills, control.Fills) {
			t.Errorf("%s changed the sibling fills: %v, want %v", decl, ops.Fills, control.Fills)
		}
	}

	t.Run("malformed keeps earlier", func(t *testing.T) {
		t.Parallel()

		invertedRaw, _ := imageFor("filter:invert(1);")
		raw, _ := imageFor("filter:invert(1);filter:bogus(1);")

		if string(raw) != string(invertedRaw) {
			t.Errorf("malformed later filter displaced the earlier invert")
		}
	})
}

// blur() reaches past the image box, so the picture grows around it.
func TestPrintCompositingFilterBlurBleeds(t *testing.T) {
	t.Parallel()

	logo, err := os.ReadFile("../../testdata/golden/logo.png")
	if err != nil {
		t.Fatal(err)
	}

	body := `<main><img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(logo) + `"></main>`
	rules := "img{width:80pt;height:53pt}"

	_, control := compositingPDF(t, rules, body)
	_, blurred := compositingPDF(t, rules+"img{filter:blur(3px)}", body)

	if len(control.Images) != 1 || len(blurred.Images) != 1 {
		t.Fatalf("images = %v and %v, want one each", control.Images, blurred.Images)
	}

	got, want := blurred.Images[0], control.Images[0]
	if got.X >= want.X || got.Y >= want.Y || got.W <= want.W || got.H <= want.H {
		t.Errorf("blurred picture %v does not cover %v", got, want)
	}
}

func TestPrintCompositingMixBlendMode(t *testing.T) {
	t.Parallel()

	controlRaw, control := compositingFixture(t, "", "")
	assertCompositingBase(t, control)

	if strings.Contains(string(controlRaw), "/BM /") || len(compositingForms(string(controlRaw))) != 0 {
		t.Fatalf("control unexpectedly carries a blend mode or form")
	}

	for _, testCase := range []struct {
		name   string
		decl   string
		wantBM string
		forms  int
	}{
		{"multiply", "mix-blend-mode:multiply;", "/BM /Multiply", 1},
		{"screen", "mix-blend-mode:screen;", "/BM /Screen", 1},
		{"normal", "mix-blend-mode:normal;", "", 0},
		{"malformed keeps earlier", "mix-blend-mode:multiply;mix-blend-mode:bogus;", "/BM /Multiply", 1},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			raw, ops := compositingFixture(t, testCase.decl, "")
			text := string(raw)

			if !slices.Equal(ops.Fills, control.Fills) {
				t.Errorf("fills changed beyond compositing:\ngot  %v\nwant %v", ops.Fills, control.Fills)
			}

			forms := compositingForms(text)
			if len(forms) != testCase.forms {
				t.Fatalf("form count = %d, want %d", len(forms), testCase.forms)
			}

			compositingCheckBlendForm(t, text, testCase.wantBM)

			assertNoLimeInForms(t, text)
		})
	}
}

// compositingCheckBlendForm pins the blend-mode form markers when
// a blend mode is expected: the /BM entry, the isolated group and
// the lime sibling painted before the blend gs.
func compositingCheckBlendForm(t *testing.T, text, wantBM string) {
	t.Helper()

	if wantBM != "" {
		if !strings.Contains(text, wantBM) {
			t.Errorf("PDF lacks %q", wantBM)
		}

		if !strings.Contains(text, "/Group << /S /Transparency /I true") {
			t.Errorf("blend form is not an isolated transparency group")
		}

		// The blend gs brackets only the form Do in the page stream;
		// the lime sibling painted earlier stays unblended.
		if lime, gs := strings.Index(text, "0 1 0 rg"), strings.Index(text, " gs\n"); lime < 0 || gs < 0 || lime > gs {
			t.Errorf("lime sibling at %d is not before blend gs at %d", lime, gs)
		}
	}
}

// compositingCheckIsolationForm pins the isolated group marking
// and blend-mode absence or presence per expectation.
func compositingCheckIsolationForm(t *testing.T, text string, forms int, bm bool) {
	t.Helper()

	if forms > 0 {
		if !strings.Contains(text, "/Group << /S /Transparency /I true") {
			t.Errorf("isolation form is not marked isolated")
		}

		if bm && !strings.Contains(text, "/BM /") || !bm && strings.Contains(text, "/BM /") {
			t.Errorf("isolation-only group must register no blend mode")
		}
	}
}

func TestPrintCompositingIsolation(t *testing.T) {
	t.Parallel()

	controlRaw, control := compositingFixture(t, "", "")
	assertCompositingBase(t, control)

	if len(compositingForms(string(controlRaw))) != 0 {
		t.Fatalf("control unexpectedly carries a form group")
	}

	for _, testCase := range []struct {
		name  string
		decl  string
		forms int
		bm    bool
	}{
		{"isolate shape", "isolation:isolate;", 1, false},
		{"auto shape", "isolation:auto;", 0, false},
		{"malformed keeps earlier", "isolation:isolate;isolation:bogus;", 1, false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			raw, ops := compositingFixture(t, testCase.decl, "")
			text := string(raw)

			if !slices.Equal(ops.Fills, control.Fills) {
				t.Errorf("fills changed beyond compositing:\ngot  %v\nwant %v", ops.Fills, control.Fills)
			}

			if got := len(compositingForms(text)); got != testCase.forms {
				t.Fatalf("form count = %d, want %d", got, testCase.forms)
			}

			compositingCheckIsolationForm(t, text, testCase.forms, testCase.bm)

			assertNoLimeInForms(t, text)
		})
	}

	compositingCheckIsolationWrapper(t, control)
}

// compositingCheckIsolationWrapper pins wrapper-nested blended
// child form counts.
func compositingCheckIsolationWrapper(t *testing.T, control *pdf.PageOps) {
	t.Helper()

	// An isolation wrapper changes where a blended child composites: the
	// multiply child form is invoked from the wrapper form (two forms), not
	// from the page (one form under isolation:auto).
	body := `<main><div class="wrap"><div class="stripe s1"></div><div class="stripe s2"></div>` +
		`<div class="shape" style="mix-blend-mode:multiply"></div></div><div class="next"></div></main>`

	for _, testCase := range []struct {
		name  string
		decl  string
		forms int
	}{
		{"isolated wrapper nests multiply child", "isolation:isolate;", 2},
		{"auto wrapper leaves multiply child on page", "isolation:auto;", 1},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			raw, ops := compositingPDF(t, compositingRules+"}"+compositingNextRule+".wrap{"+testCase.decl+"}", body)
			text := string(raw)

			if !slices.Equal(ops.Fills, control.Fills) {
				t.Errorf("fills changed beyond compositing:\ngot  %v\nwant %v", ops.Fills, control.Fills)
			}

			forms := compositingForms(text)
			if len(forms) != testCase.forms {
				t.Fatalf("form count = %d, want %d", len(forms), testCase.forms)
			}

			if testCase.forms == 2 {
				nested := false

				for _, form := range forms {
					nested = nested || strings.Contains(form, " Do\n")
				}

				if !nested {
					t.Errorf("no wrapper form invokes the child form")
				}
			}

			assertNoLimeInForms(t, text)
		})
	}
}

// TestPrintCompositingBackdropFilter covers row 100.4.1. PDF has no
// backdrop-filter operator, so layout rasterizes the backdrop ops behind
// the shape, filters that raster (blur/saturate), and splices it in as
// one background image at the shape rect, under the shape's group form.
// Vector fills and the lime sibling must stay byte-for-byte the control
// geometry and colors; only the extra image placement and the shape
// group form appear. Pixel proof lives in
// TestPrintBackdropFilterPixels (blinkless_backdrop_filter_test.go).
// Accepted values mirror upstream Blinkless backdrop_filter.go: none,
// blur, saturate, refract. brightness is outside that set and paints
// like the control.
func TestPrintCompositingBackdropFilter(t *testing.T) {
	t.Parallel()

	_, control := compositingFixture(t, "", "")
	assertCompositingBase(t, control)

	if len(control.Images) != 0 {
		t.Fatalf("control images = %v, want none", control.Images)
	}

	shapeImage := func(decl string) (*pdf.PageOps, string) {
		t.Helper()

		raw, ops := compositingFixture(t, decl, "")
		text := string(raw)

		if !slices.Equal(ops.Fills, control.Fills) {
			t.Errorf("%s changed the fills: %v, want %v", decl, ops.Fills, control.Fills)
		}

		assertNoLimeInForms(t, text)

		return ops, text
	}

	for _, decl := range []string{
		"backdrop-filter:blur(4px);",
		"backdrop-filter:blur(12px) saturate(1.25);",
		"backdrop-filter:saturate(0);",
	} {
		ops, text := shapeImage(decl)

		compositingCheckBackdropPlacement(t, decl, ops, text)
	}

	// A malformed later declaration keeps the earlier valid blur.
	blurOps, _ := shapeImage("backdrop-filter:blur(4px);")

	malformedOps, _ := shapeImage("backdrop-filter:blur(4px);backdrop-filter:blur(bogus);")

	if !slices.Equal(malformedOps.Images, blurOps.Images) {
		t.Errorf("malformed later backdrop-filter displaced the blur: %v, want %v",
			malformedOps.Images, blurOps.Images)
	}

	compositingCheckBackdropNone(t, control)
}

// compositingCheckBackdropPlacement pins the backdrop raster
// placement, group form count and absence of a blend mode.
func compositingCheckBackdropPlacement(t *testing.T, decl string, ops *pdf.PageOps, text string) {
	t.Helper()

	if len(ops.Images) != 1 {
		t.Fatalf("%s images = %v, want one backdrop raster", decl, ops.Images)
	}

	img := ops.Images[0]
	if math.Abs(img.X-60) > 0.01 || math.Abs(img.W-40) > 0.01 ||
		math.Abs(img.Y-805.89) > 0.01 || math.Abs(img.H-24) > 0.01 {
		t.Errorf("%s backdrop raster placement = %+v, want the shape rect (60,805.89,40x24)", decl, img)
	}

	if len(compositingForms(text)) != 1 {
		t.Errorf("%s forms = %d, want the shape group form only", decl, len(compositingForms(text)))
	}

	if strings.Contains(text, "/BM /") {
		t.Errorf("%s unexpectedly produced a blend mode", decl)
	}
}

// compositingCheckBackdropNone pins none and brightness backdrop
// filters painting like the control.
func compositingCheckBackdropNone(t *testing.T, control *pdf.PageOps) {
	t.Helper()

	// none and the out-of-vocabulary brightness paint like the control:
	// no group, no raster, no graphics state.
	for _, decl := range []string{
		"backdrop-filter:none;",
		"backdrop-filter:brightness(2);",
	} {
		raw, ops := compositingFixture(t, decl, "")
		text := string(raw)

		if !slices.Equal(ops.Fills, control.Fills) {
			t.Errorf("%s changed the fills: %v, want %v", decl, ops.Fills, control.Fills)
		}

		if len(ops.Images) != 0 || len(compositingForms(text)) != 0 ||
			strings.Contains(text, "/BM /") || strings.Contains(text, " gs\n") {
			t.Errorf("%s unexpectedly produced an image, group, blend mode, or graphics state", decl)
		}
	}
}
