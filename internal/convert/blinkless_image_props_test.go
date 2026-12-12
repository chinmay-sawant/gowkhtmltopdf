package convert

import (
	"bytes"
	"encoding/base64"
	"math"
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 100.5 replaced images: image-orientation, image-rendering,
// image-resolution, object-fit, object-position, object-view-box.
// The logo fixture is 160x48px, so at the 96dpi default it paints
// 120x36pt and every expected size below is exact, not fitted.

func replacedLogoBody(t *testing.T) string {
	t.Helper()

	logo, err := os.ReadFile("../../testdata/golden/logo.png")
	if err != nil {
		t.Fatal(err)
	}

	return `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(logo) + `">`
}

func printReplacedImagePDF(t *testing.T, rules, body string) (*pdf.PageOps, []byte) {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	raw := runPDF(t, req)
	ops, err := pdf.ParsePageOps(raw)

	if err != nil {
		t.Fatal(err)
	}

	if ops.Pages != 1 {
		t.Fatalf("expected a single page, got %v", ops.MediaBoxes)
	}

	return ops, raw
}

func replacedOneImage(t *testing.T, ops *pdf.PageOps) pdf.ImageBox {
	t.Helper()

	if len(ops.Images) != 1 {
		t.Fatalf("images %+v, want exactly one", ops.Images)
	}

	return ops.Images[0]
}

// replacedTopLeft converts a PDF bottom-left image box to layout
// coordinates: x from the left edge, top from the top edge of the page.
func replacedTopLeft(ops *pdf.PageOps, img pdf.ImageBox) (float64, float64) {
	return img.X, ops.MediaBoxes[0][3] - img.Y - img.H
}

func replacedNear(a, b float64) bool { return math.Abs(a-b) <= 0.06 }

func replacedCheckBox(t *testing.T, label string, ops *pdf.PageOps, wantW, wantH, wantX, wantTop float64) {
	t.Helper()

	img := replacedOneImage(t, ops)
	x, top := replacedTopLeft(ops, img)

	if !replacedNear(img.W, wantW) || !replacedNear(img.H, wantH) ||
		!replacedNear(x, wantX) || !replacedNear(top, wantTop) {
		t.Errorf("%s: image %.2fx%.2f at (%.2f,%.2f), want %.2fx%.2f at (%.2f,%.2f)",
			label, img.W, img.H, x, top, wantW, wantH, wantX, wantTop)
	}
}

var replacedPayloadRe = regexp.MustCompile(`/Subtype /Image /Width (\d+) /Height (\d+)`)

func replacedPayloadSize(t *testing.T, raw []byte) [2]int {
	t.Helper()

	var size [2]int

	for _, match := range replacedPayloadRe.FindAllSubmatch(raw, -1) {
		w, _ := strconv.Atoi(string(match[1]))
		h, _ := strconv.Atoi(string(match[2]))

		if size == [2]int{} {
			size = [2]int{w, h}
		} else if size != [2]int{w, h} {
			t.Fatalf("image dicts disagree on payload size: %v vs %dx%d", size, w, h)
		}
	}

	if size == [2]int{} {
		t.Fatal("no image XObject Width/Height found in PDF")
	}

	return size
}

func TestPrintReplacedImageOrientation(t *testing.T) {
	t.Parallel()

	body := replacedLogoBody(t)

	for _, testCase := range []struct {
		label        string
		decl         string
		wantW, wantH float64
		wantPayload  [2]int
		checkPayload bool
	}{
		{"none keeps landscape axes", "image-orientation:none", 120, 36, [2]int{160, 48}, true},
		{"90deg swaps axes", "image-orientation:90deg", 36, 120, [2]int{48, 160}, true},
		{"90deg at 48dpi", "image-orientation:90deg;image-resolution:48dpi", 72, 240, [2]int{}, false},
		{"90deg at 192dpi", "image-orientation:90deg;image-resolution:192dpi", 18, 60, [2]int{}, false},
	} {
		t.Run(testCase.label, func(t *testing.T) {
			t.Parallel()

			ops, raw := printReplacedImagePDF(t, "img{"+testCase.decl+"}", body)
			replacedCheckBox(t, testCase.label, ops, testCase.wantW, testCase.wantH, 0, 0)

			if testCase.checkPayload {
				if got := replacedPayloadSize(t, raw); got != testCase.wantPayload {
					t.Errorf("%s: payload %v, want %v", testCase.label, got, testCase.wantPayload)
				}
			}
		})
	}

	t.Run("malformed preserves earlier winner", func(t *testing.T) {
		t.Parallel()

		ops, _ := printReplacedImagePDF(t, "img{image-orientation:90deg;image-orientation:bogus}", body)
		img := replacedOneImage(t, ops)

		if !replacedNear(img.W, 36) || !replacedNear(img.H, 120) {
			t.Errorf("bogus declaration displaced the earlier 90deg winner; got %.2fx%.2f, want 36x120", img.W, img.H)
		}
	})

	t.Run("inherits from parent", func(t *testing.T) {
		t.Parallel()

		ops, _ := printReplacedImagePDF(t, "div{image-orientation:90deg}", "<div>"+body+"</div>")
		replacedCheckBox(t, "inherited 90deg", ops, 36, 120, 0, 0)
	})
}

func TestPrintReplacedImageResolution(t *testing.T) {
	t.Parallel()

	body := replacedLogoBody(t)

	for _, testCase := range []struct {
		label        string
		decl         string
		wantW, wantH float64
	}{
		{"unset uses the 96dpi default", "", 120, 36},
		{"48dpi doubles the intrinsic size", "image-resolution:48dpi", 240, 72},
		{"192dpi halves the intrinsic size", "image-resolution:192dpi", 60, 18},
		{"2dppx is 192dpi", "image-resolution:2dppx", 60, 18},
	} {
		t.Run(testCase.label, func(t *testing.T) {
			t.Parallel()

			rules := ""
			if testCase.decl != "" {
				rules = "img{" + testCase.decl + "}"
			}

			ops, _ := printReplacedImagePDF(t, rules, body)
			replacedCheckBox(t, testCase.label, ops, testCase.wantW, testCase.wantH, 0, 0)
		})
	}

	t.Run("malformed preserves earlier winner", func(t *testing.T) {
		t.Parallel()

		ops, _ := printReplacedImagePDF(t, "img{image-resolution:48dpi;image-resolution:bogus}", body)
		img := replacedOneImage(t, ops)

		if !replacedNear(img.W, 240) || !replacedNear(img.H, 72) {
			t.Errorf("bogus declaration displaced the earlier 48dpi winner; got %.2fx%.2f, want 240x72", img.W, img.H)
		}
	})

	t.Run("inherits from parent", func(t *testing.T) {
		t.Parallel()

		ops, _ := printReplacedImagePDF(t, "div{image-resolution:48dpi}", "<div>"+body+"</div>")
		replacedCheckBox(t, "inherited 48dpi", ops, 240, 72, 0, 0)
	})
}

func TestPrintReplacedImageObjectFit(t *testing.T) {
	t.Parallel()

	body := replacedLogoBody(t)

	const box = "img{display:block;width:240pt;height:144pt;"

	for _, testCase := range []struct {
		label                        string
		decl                         string
		wantW, wantH, wantX, wantTop float64
		wantPayload                  [2]int
	}{
		{"fill stretches to the box", "object-fit:fill", 240, 144, 0, 0, [2]int{160, 48}},
		{"contain letterboxes", "object-fit:contain", 240, 72, 0, 36, [2]int{160, 48}},
		{"cover crops to the box", "object-fit:cover", 240, 144, 0, 0, [2]int{80, 48}},
		{"none keeps the intrinsic size", "object-fit:none", 120, 36, 60, 54, [2]int{160, 48}},
		{"scale-down picks none here", "object-fit:scale-down", 120, 36, 60, 54, [2]int{160, 48}},
	} {
		t.Run(testCase.label, func(t *testing.T) {
			t.Parallel()

			ops, raw := printReplacedImagePDF(t, box+testCase.decl+"}", body)
			replacedCheckBox(t, testCase.label, ops, testCase.wantW, testCase.wantH, testCase.wantX, testCase.wantTop)

			if got := replacedPayloadSize(t, raw); got != testCase.wantPayload {
				t.Errorf("%s: payload %v, want %v", testCase.label, got, testCase.wantPayload)
			}
		})
	}

	t.Run("scale-down picks contain in a small box", func(t *testing.T) {
		t.Parallel()

		ops, _ := printReplacedImagePDF(t,
			"img{display:block;width:60pt;height:36pt;object-fit:scale-down}", body)
		replacedCheckBox(t, "scale-down small box", ops, 60, 18, 0, 9)
	})

	t.Run("malformed preserves earlier winner", func(t *testing.T) {
		t.Parallel()

		ops, _ := printReplacedImagePDF(t, box+"object-fit:contain;object-fit:bogus}", body)
		img := replacedOneImage(t, ops)

		if !replacedNear(img.W, 240) || !replacedNear(img.H, 72) {
			t.Errorf("bogus declaration displaced the earlier contain winner; got %.2fx%.2f, want 240x72", img.W, img.H)
		}
	})

	replacedCheckObjectFitInline(t, body)
}

// replacedCheckObjectFitInline pins the inline (non-replaced element)
// object-fit cases: contain sizes the paint rect, cover clips to the box.
func replacedCheckObjectFitInline(t *testing.T, body string) {
	t.Helper()

	t.Run("inline contain sizes the paint rect", func(t *testing.T) {
		t.Parallel()

		ops, _ := printReplacedImagePDF(t,
			"img{width:240pt;height:144pt;object-fit:contain}", body)

		img := replacedOneImage(t, ops)

		if !replacedNear(img.W, 240) || !replacedNear(img.H, 72) {
			t.Errorf("inline contain: image %.2fx%.2f, want 240x72", img.W, img.H)
		}
	})

	t.Run("inline cover clips to the box", func(t *testing.T) {
		t.Parallel()

		ops, raw := printReplacedImagePDF(t,
			"img{width:240pt;height:144pt;object-fit:cover}", body)

		img := replacedOneImage(t, ops)

		if !replacedNear(img.W, 240) || !replacedNear(img.H, 144) || !replacedNear(img.X, 0) {
			t.Errorf("inline cover: image %.2fx%.2f at x=%.2f, want 240x144 at x=0", img.W, img.H, img.X)
		}

		if got := replacedPayloadSize(t, raw); got != [2]int{80, 48} {
			t.Errorf("inline cover: payload %v, want [80 48] (cropped, not the full frame)", got)
		}
	})
}

func TestPrintReplacedImageObjectPosition(t *testing.T) {
	t.Parallel()

	body := replacedLogoBody(t)

	const base = "img{display:block;width:240pt;height:144pt;object-fit:none;"

	for _, testCase := range []struct {
		label          string
		decl           string
		wantX, wantTop float64
	}{
		{"left top", "object-position:left top", 0, 0},
		{"right bottom", "object-position:right bottom", 120, 108},
		{"center", "object-position:center", 60, 54},
		{"100% 100% equals right bottom", "object-position:100% 100%", 120, 108},
		{"0% 0% equals left top", "object-position:0% 0%", 0, 0},
	} {
		t.Run(testCase.label, func(t *testing.T) {
			t.Parallel()

			ops, _ := printReplacedImagePDF(t, base+testCase.decl+"}", body)
			replacedCheckBox(t, testCase.label, ops, 120, 36, testCase.wantX, testCase.wantTop)
		})
	}

	t.Run("position applies under contain", func(t *testing.T) {
		t.Parallel()

		ops, _ := printReplacedImagePDF(t,
			"img{display:block;width:240pt;height:144pt;object-fit:contain;object-position:left top}", body)
		replacedCheckBox(t, "contain left top", ops, 240, 72, 0, 0)
	})

	t.Run("malformed preserves earlier winner", func(t *testing.T) {
		t.Parallel()

		ops, _ := printReplacedImagePDF(t, base+"object-position:right bottom;object-position:bogus}", body)
		img := replacedOneImage(t, ops)
		_, top := replacedTopLeft(ops, img)

		if !replacedNear(img.X, 120) || !replacedNear(top, 108) {
			t.Errorf("bogus declaration displaced the earlier right bottom winner; got x=%.2f top=%.2f, want 120/108", img.X,
				top)
		}
	})
}

func TestPrintReplacedImageObjectViewBox(t *testing.T) {
	t.Parallel()

	body := replacedLogoBody(t)

	for _, testCase := range []struct {
		label       string
		decl        string
		wantPayload [2]int
	}{
		{"none keeps the full image", "object-view-box:none", [2]int{160, 48}},
		{"xywh crops the right half", "object-view-box:xywh(50% 0% 50% 100%)", [2]int{80, 48}},
		{"inset crops every edge", "object-view-box:inset(25%)", [2]int{80, 24}},
		{"rect crops by edges", "object-view-box:rect(25% 25% 25% 25%)", [2]int{80, 24}},
	} {
		t.Run(testCase.label, func(t *testing.T) {
			t.Parallel()

			ops, raw := printReplacedImagePDF(t, "img{"+testCase.decl+"}", body)

			// The element box keeps the full intrinsic size; the crop
			// scales into it, so only the XObject payload dims move.
			replacedCheckBox(t, testCase.label, ops, 120, 36, 0, 0)

			if got := replacedPayloadSize(t, raw); got != testCase.wantPayload {
				t.Errorf("%s: payload %v, want %v", testCase.label, got, testCase.wantPayload)
			}
		})
	}

	t.Run("malformed preserves earlier winner", func(t *testing.T) {
		t.Parallel()

		_, raw := printReplacedImagePDF(t,
			"img{object-view-box:xywh(50% 0% 50% 100%);object-view-box:bogus}", body)

		if got := replacedPayloadSize(t, raw); got != [2]int{80, 48} {
			t.Errorf("bogus declaration displaced the earlier xywh winner; payload %v, want 80x48", got)
		}
	})

	// Shape view boxes mask pixels outside the shape instead of cropping
	// dimensions, so the payload stays 160x48 either way. The logo is
	// opaque RGB, so a masked shape is the only way a DeviceGray SMask
	// reaches the PDF: maskObjectViewBoxShape (internal/layout/
	// border_image.go) is wired after clip-path masking in
	// layout_images.go paintReplacedImage and inline_image.go
	// paintInlineImageItem.
	for _, testCase := range []struct {
		label string
		decl  string
	}{
		{"circle", "object-view-box:circle(50% at 50% 50%)"},
		{"ellipse", "object-view-box:ellipse(50% 50% at 50% 50%)"},
		{"polygon", "object-view-box:polygon(0% 0%, 100% 0%, 50% 100%)"},
	} {
		t.Run(testCase.label+" shape applies", func(t *testing.T) {
			t.Parallel()

			_, raw := printReplacedImagePDF(t, "img{"+testCase.decl+"}", body)

			if !bytes.Contains(raw, []byte("/DeviceGray")) || !bytes.Contains(raw, []byte("/SMask")) {
				t.Errorf("%s: PDF has no /DeviceGray SMask for the masked shape", testCase.label)
			}

			if got := replacedPayloadSize(t, raw); got != [2]int{160, 48} {
				t.Errorf("%s: payload %v, want 160x48 (masked, not cropped)", testCase.label, got)
			}
		})
	}
}

var replacedInterpolateRe = regexp.MustCompile(`/Interpolate (true|false)`)

// replacedCheckRenderingPDFEffect pins the /Interpolate entry
// per image-rendering declaration.
func replacedCheckRenderingPDFEffect(t *testing.T, box, body string) {
	t.Helper()

	t.Run("pdf effect", func(t *testing.T) {
		t.Parallel()

		// Empty want means the image dict carries no /Interpolate entry.
		for _, testCase := range []struct {
			label string
			rules string
			body  string
			want  string
		}{
			{"unset omits Interpolate", box + "}", body, ""},
			{"auto omits Interpolate", box + "image-rendering:auto;}", body, ""},
			{"optimizeQuality sets Interpolate true", box + "image-rendering:optimizeQuality;}", body, "true"},
			{"optimizeSpeed sets Interpolate false", box + "image-rendering:optimizeSpeed;}", body, "false"},
			{"lowercase optimizespeed sets Interpolate false", box + "image-rendering:optimizespeed;}", body, "false"},
			{"pixelated is refused and omits Interpolate", box + "image-rendering:pixelated;}", body, ""},
			{"malformed preserves earlier optimizeSpeed", box + "image-rendering:optimizeSpeed;image-rendering:bogus;}", body,
				"false"},
		} {
			t.Run(testCase.label, func(t *testing.T) {
				t.Parallel()

				_, raw := printReplacedImagePDF(t, testCase.rules, testCase.body)
				matches := replacedInterpolateRe.FindAllSubmatch(raw, -1)

				got := ""
				if len(matches) > 0 {
					got = string(matches[0][1])
				}

				if got != testCase.want {
					t.Errorf("%s: /Interpolate = %q (%d entries), want %q", testCase.label, got, len(matches), testCase.want)
				}
			})
		}
	})
}

func TestPrintReplacedImageRendering(t *testing.T) {
	t.Parallel()

	body := replacedLogoBody(t)

	const box = "img{width:60pt;height:60pt;"

	for _, decl := range []string{"", "image-rendering:auto;", "image-rendering:optimizeQuality;",
		"image-rendering:optimizeSpeed;", "image-rendering:pixelated;"} {
		ops, _ := printReplacedImagePDF(t, box+decl+"}", body)
		img := replacedOneImage(t, ops)

		if !replacedNear(img.W, 60) || !replacedNear(img.H, 60) {
			t.Errorf("decl %q: image %.2fx%.2f, want 60x60", decl, img.W, img.H)
		}
	}

	replacedCheckRenderingPDFEffect(t, box, body)

	t.Run("inherits optimizeSpeed from parent", func(t *testing.T) {
		t.Parallel()

		_, raw := printReplacedImagePDF(t, "div{image-rendering:optimizeSpeed}"+box+"}", "<div>"+body+"</div>")
		match := replacedInterpolateRe.FindSubmatch(raw)

		got := ""
		if match != nil {
			got = string(match[1])
		}

		if got != "false" {
			t.Errorf("inherited optimizeSpeed lost: /Interpolate = %q, want false", got)
		}
	})
}
