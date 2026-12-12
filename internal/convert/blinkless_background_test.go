package convert

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 100.1 background layers. Every case paints one div and reads the
// PDF back with pdf.ParsePageOps (printBoxOps). Coordinates below are in
// layout space (origin at the div border-box top-left, y down); the helper
// wantBgImage converts to PDF space (origin bottom-left) with the page
// height from the same output.
//
// The shared box is width:80pt;height:40pt;padding:10pt 20pt 30pt 40pt
// with a 5pt border, so the border box is 150x90 at (0,0), the padding
// box starts at (5,5) and is 140x80, and the content box starts at
// (45,15) and is 80x40. The tile image is a generated 40x20px two-color
// PNG (left half red, right half blue) served as a data URL; its
// intrinsic size is 30x15pt at 1px = 0.75pt.

// bgLayerURL builds the two-color data-URL tile used by every case.
func bgLayerURL(t *testing.T) string {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			if x < 20 {
				img.Set(x, y, color.RGBA{R: 255, A: 255})
			} else {
				img.Set(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}

	return "url(data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()) + ")"
}

const bgLayerBase = "width:80pt;height:40pt;padding:10pt 20pt 30pt 40pt;border:5pt solid #000;"

// bgLayerRules builds the shared box with a 20x20pt no-repeat tile at the
// default (padding-box) origin. extra is appended last so one-declaration
// overrides lose or win by the normal cascade rules.
func bgLayerRules(t *testing.T, extra string) string {
	t.Helper()

	return "div{" + bgLayerBase + "background-image:" + bgLayerURL(t) +
		";background-repeat:no-repeat;background-size:20pt 20pt;" + extra + "}"
}

func bgLayerOps(t *testing.T, rules string) *pdf.PageOps {
	t.Helper()

	return printBoxOps(t, rules, "<div></div>", true)
}

// bgLayerPDF returns raw PDF bytes for blend-mode checks, which PageOps
// does not expose.
func bgLayerPDF(t *testing.T, rules string) []byte {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` +
		rules + `</style></head><body><div></div></body></html>`
	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	return runPDF(t, req)
}

func nearBg(a, b float64) bool { return math.Abs(a-b) < 0.02 }

// wantBgImage fails unless some image op sits at the layout-space box.
func wantBgImage(t *testing.T, ops *pdf.PageOps, layoutX, layoutY, width, height float64) {
	t.Helper()

	pageH := ops.MediaBoxes[0][3]
	wantY := pageH - layoutY - height

	for _, img := range ops.Images {
		if nearBg(img.X, layoutX) && nearBg(img.Y, wantY) &&
			nearBg(img.W, width) && nearBg(img.H, height) {
			return
		}
	}

	t.Fatalf("no image at layout (%g,%g) %gx%g (PDF y=%g); images=%v",
		layoutX, layoutY, width, height, wantY, ops.Images)
}

func wantBgFillsAndImages(t *testing.T, rules string, fills []pdf.FillRect, imageCount int) *pdf.PageOps {
	t.Helper()

	ops := bgLayerOps(t, rules)
	if !slices.Equal(ops.Fills, fills) || len(ops.Images) != imageCount {
		t.Fatalf("fills=%v images=%v, want fills %v and %d images", ops.Fills, ops.Images, fills, imageCount)
	}

	return ops
}

func TestPrintBackgroundLayerImageColor(t *testing.T) {
	t.Parallel()

	pageH := 841.89
	redFill := pdf.FillRect{Page: 0, X: 0, Y: pageH - 90, W: 150, H: 90, Color: [3]float64{1, 0, 0}}

	t.Run("background-image none paints nothing", func(t *testing.T) {
		t.Parallel()

		wantBgFillsAndImages(t, bgLayerRules(t, "background-image:none"), nil, 0)
	})

	t.Run("background-color fills border box under image", func(t *testing.T) {
		t.Parallel()

		ops := wantBgFillsAndImages(t, bgLayerRules(t, "background-color:red"), []pdf.FillRect{redFill}, 1)
		wantBgImage(t, ops, 5, 5, 20, 20)
	})

	t.Run("background-color alone", func(t *testing.T) {
		t.Parallel()

		wantBgFillsAndImages(
			t, bgLayerRules(t, "background-color:red;background-image:none"),
			[]pdf.FillRect{redFill}, 0)
	})

	t.Run("gradient layer paints one tile", func(t *testing.T) {
		t.Parallel()

		ops := wantBgFillsAndImages(
			t, bgLayerRules(t, "background-image:linear-gradient(red,blue)"), nil, 1)
		wantBgImage(t, ops, 5, 5, 20, 20)
	})

	t.Run("malformed color preserves earlier red", func(t *testing.T) {
		t.Parallel()

		wantBgFillsAndImages(t,
			bgLayerRules(t, "background-color:red;background-color:bogus"),
			[]pdf.FillRect{redFill}, 1)
	})

	t.Run("malformed image preserves earlier url", func(t *testing.T) {
		t.Parallel()

		ops := wantBgFillsAndImages(t, bgLayerRules(t, "background-image:bogus("), nil, 1)
		wantBgImage(t, ops, 5, 5, 20, 20)
	})
}

func TestPrintBackgroundLayerShorthand(t *testing.T) {
	t.Parallel()

	url := bgLayerURL(t)
	rule := func(decls string) string { return "div{" + bgLayerBase + decls + "}" }

	longhand := rule("background-color:red;background-image:" + url +
		";background-repeat:no-repeat;background-size:20pt 20pt}")

	shorthand := rule("background:red " + url +
		";background-repeat:no-repeat;background-size:20pt 20pt}")

	t.Run("shorthand color and image match longhands", func(t *testing.T) {
		t.Parallel()

		want := bgLayerOps(t, longhand)
		got := bgLayerOps(t, shorthand)

		if !slices.Equal(got.Fills, want.Fills) || !slices.Equal(got.Images, want.Images) {
			t.Fatalf("shorthand fills=%v images=%v, longhand fills=%v images=%v",
				got.Fills, got.Images, want.Fills, want.Images)
		}
	})

	t.Run("shorthand color only resets image", func(t *testing.T) {
		t.Parallel()

		got := bgLayerOps(t, rule("background:red"))
		want := bgLayerOps(t, rule("background-color:red"))

		if !slices.Equal(got.Fills, want.Fills) || len(got.Images) != 0 {
			t.Fatalf("color-only shorthand fills=%v images=%v", got.Fills, got.Images)
		}
	})

	// A bogus shorthand after a valid one keeps the earlier color and
	// image: the bogus value expands to no longhands and the raw
	// background key applies before the color/image keys.
	t.Run("malformed shorthand preserves earlier shorthand", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerOps(t, rule("background:red "+url+
			";background-repeat:no-repeat;background-size:20pt 20pt;background:bogus"))

		fill := pdf.FillRect{Page: 0, X: 0, Y: ops.MediaBoxes[0][3] - 90, W: 150, H: 90, Color: [3]float64{1, 0, 0}}
		if !slices.Equal(ops.Fills, []pdf.FillRect{fill}) || len(ops.Images) != 1 {
			t.Fatalf("after bogus shorthand fills=%v images=%v, want red fill and one image",
				ops.Fills, ops.Images)
		}

		wantBgImage(t, ops, 5, 5, 20, 20)
	})

	// Open (Partial): repeat and position tokens inside the shorthand
	// are not parsed yet (expandBackgroundDeclaration only splits out
	// color and image), so this paints with the repeat default.
	t.Run("shorthand repeat position tokens not parsed yet", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerOps(t, rule("background:red "+url+
			" no-repeat right bottom;background-size:20pt 20pt"))

		if len(ops.Images) != 54 {
			t.Fatalf("shorthand-token images=%d, want 54 (repeat default)", len(ops.Images))
		}
	})
}

func TestPrintBackgroundLayerOriginClip(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name string
		x, y float64
	}{
		{"border-box", 0, 0},
		{"padding-box", 5, 5},
		{"content-box", 45, 15},
	} {
		t.Run("origin "+testCase.name, func(t *testing.T) {
			t.Parallel()

			ops := bgLayerOps(t, bgLayerRules(t, "background-origin:"+testCase.name))
			wantBgImage(t, ops, testCase.x, testCase.y, 20, 20)
		})
	}

	t.Run("malformed origin preserves content-box", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerOps(t, bgLayerRules(t,
			"background-origin:content-box;background-origin:bogus"))
		wantBgImage(t, ops, 45, 15, 20, 20)
	})

	// Oversize tile: 200x100 from the padding origin. Each clip value
	// cuts a different edge box.
	for _, testCase := range []struct {
		name                string
		x, y, width, height float64
	}{
		{"border-box", 5, 5, 145, 85},
		{"padding-box", 5, 5, 140, 80},
		{"content-box", 45, 15, 80, 40},
	} {
		t.Run("clip "+testCase.name, func(t *testing.T) {
			t.Parallel()

			ops := bgLayerOps(t, bgLayerRules(t,
				"background-size:200pt 100pt;background-clip:"+testCase.name))
			wantBgImage(t, ops, testCase.x, testCase.y, testCase.width, testCase.height)
		})
	}

	t.Run("clip content-box also shrinks color fill", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerOps(t, bgLayerRules(t,
			"background-color:red;background-clip:content-box"))

		fill := pdf.FillRect{Page: 0, X: 45, Y: ops.MediaBoxes[0][3] - 55, W: 80, H: 40, Color: [3]float64{1, 0, 0}}
		if !slices.Equal(ops.Fills, []pdf.FillRect{fill}) {
			t.Fatalf("content clip fills=%v, want [%v]", ops.Fills, fill)
		}
	})

	t.Run("malformed clip preserves content-box", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerOps(t, bgLayerRules(t,
			"background-size:200pt 100pt;background-clip:content-box;background-clip:bogus"))
		wantBgImage(t, ops, 45, 15, 80, 40)
	})
}

func TestPrintBackgroundLayerPosition(t *testing.T) {
	t.Parallel()

	// Padding origin is (5,5) with a 140x80 area; the tile is 20x20.
	// right/bottom therefore land at (125,65), center at (65,35).
	cases := []struct {
		name string
		decl string
		x, y float64
	}{
		{"position right bottom", "background-position:right bottom", 125, 65},
		{"position swapped bottom right", "background-position:bottom right", 125, 65},
		{"position single top", "background-position:top", 65, 5},
		{"position single center", "background-position:center", 65, 35},
		{"position lengths", "background-position:10pt 15pt", 15, 20},
		{"position percents", "background-position:50% 50%", 65, 35},
		{"position-x right", "background-position-x:right", 125, 5},
		{"position-y bottom", "background-position-y:bottom", 5, 65},
		{"position-inline right", "background-position-inline:right", 125, 5},
		{"position-block bottom", "background-position-block:bottom", 5, 65},
		{"position malformed preserves right bottom",
			"background-position:right bottom;background-position:bogus bogus", 125, 65},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ops := bgLayerOps(t, bgLayerRules(t, testCase.decl))
			wantBgImage(t, ops, testCase.x, testCase.y, 20, 20)
		})
	}
}

func TestPrintBackgroundLayerSize(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		decl          string
		width, height float64
	}{
		{"explicit two values", "background-size:30pt 10pt", 30, 10},
		// Intrinsic 40x20px keeps its 2:1 ratio for a one-value size.
		{"single value keeps ratio", "background-size:60pt", 60, 30},
		{"width auto keeps ratio", "background-size:60pt auto", 60, 30},
		{"height auto keeps ratio", "background-size:auto 30pt", 60, 30},
		// Percents resolve against the padding origin box (140x80).
		{"percents of origin box", "background-size:50% 25%", 70, 20},
		// Cover scales 30x15pt to 160x80, then the border clip cuts
		// the width to the 150pt border box (145 from x=5).
		{"cover clipped to border box", "background-size:cover", 145, 80},
		{"contain", "background-size:contain", 140, 70},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ops := bgLayerOps(t, bgLayerRules(t, testCase.decl))
			wantBgImage(t, ops, 5, 5, testCase.width, testCase.height)
		})
	}

	t.Run("malformed size preserves earlier", func(t *testing.T) {
		t.Parallel()

		for _, bogus := range []string{"-5pt", "bogus", "30pt bogus"} {
			ops := bgLayerOps(t, bgLayerRules(t,
				"background-size:30pt 10pt;background-size:"+bogus))
			wantBgImage(t, ops, 5, 5, 30, 10)
		}
	})
}

func TestPrintBackgroundLayerRepeat(t *testing.T) {
	t.Parallel()

	// 20pt tiles over the 150x90 border clip from a (5,5) anchor:
	// 9 columns by 6 rows with clipped corner tiles.
	count := func(decl string) *pdf.PageOps {
		return bgLayerOps(t, bgLayerRules(t, decl))
	}

	t.Run("no-repeat paints one tile", func(t *testing.T) {
		t.Parallel()

		ops := count("")
		if len(ops.Images) != 1 {
			t.Fatalf("tiles=%d, want 1", len(ops.Images))
		}
	})

	t.Run("repeat tiles both axes", func(t *testing.T) {
		t.Parallel()

		ops := count("background-repeat:repeat")
		if len(ops.Images) != 54 {
			t.Fatalf("tiles=%d, want 54", len(ops.Images))
		}

		wantBgImage(t, ops, 0, 0, 5, 5)
		wantBgImage(t, ops, 65, 45, 20, 20)
	})

	t.Run("repeat-x and two-value forms", func(t *testing.T) {
		t.Parallel()

		byShorthand := count("background-repeat:repeat-x")
		twoValue := count("background-repeat:repeat no-repeat")

		if len(byShorthand.Images) != 9 || !slices.Equal(byShorthand.Images, twoValue.Images) {
			t.Fatalf("repeat-x tiles=%v two-value=%v", byShorthand.Images, twoValue.Images)
		}
	})

	t.Run("repeat-y and two-value forms", func(t *testing.T) {
		t.Parallel()

		byShorthand := count("background-repeat:repeat-y")
		twoValue := count("background-repeat:no-repeat repeat")

		if len(byShorthand.Images) != 6 || !slices.Equal(byShorthand.Images, twoValue.Images) {
			t.Fatalf("repeat-y tiles=%v two-value=%v", byShorthand.Images, twoValue.Images)
		}
	})

	t.Run("axis longhands keep other axis repeating", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name string
			decl string
			want int
		}{
			{"repeat-x no-repeat", "background-repeat:repeat;background-repeat-x:no-repeat", 6},
			{"repeat-y no-repeat", "background-repeat:repeat;background-repeat-y:no-repeat", 9},
			{"repeat-inline no-repeat", "background-repeat:repeat;background-repeat-inline:no-repeat", 6},
			{"repeat-block no-repeat", "background-repeat:repeat;background-repeat-block:no-repeat", 9},
		}

		for _, testCase := range cases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				if got := len(count(testCase.decl).Images); got != testCase.want {
					t.Fatalf("tiles=%d, want %d", got, testCase.want)
				}
			})
		}
	})

	t.Run("logical longhands follow writing mode", func(t *testing.T) {
		t.Parallel()

		// vertical-rl swaps the axes: inline then drives columns of
		// tiles (one row, 9) and block drives rows (one column, 6).
		cases := []struct {
			name string
			decl string
			want int
		}{
			{"inline vertical", "writing-mode:vertical-rl;background-repeat:repeat;background-repeat-inline:no-repeat", 9},
			{"block vertical", "writing-mode:vertical-rl;background-repeat:repeat;background-repeat-block:no-repeat", 6},
		}

		for _, testCase := range cases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				if got := len(count(testCase.decl).Images); got != testCase.want {
					t.Fatalf("tiles=%d, want %d", got, testCase.want)
				}
			})
		}
	})

	t.Run("malformed axis longhand preserves shorthand", func(t *testing.T) {
		t.Parallel()

		for _, decl := range []string{
			"background-repeat:no-repeat;background-repeat-x:bogus",
			"background-repeat:no-repeat;background-repeat-y:bogus",
			"background-repeat:no-repeat;background-repeat-inline:bogus",
			"background-repeat:no-repeat;background-repeat-block:bogus",
		} {
			if got := len(count(decl).Images); got != 1 {
				t.Fatalf("%s: tiles=%d, want 1", decl, got)
			}
		}
	})

	t.Run("malformed repeat shorthand preserves earlier no-repeat", func(t *testing.T) {
		t.Parallel()

		if got := len(count("background-repeat:no-repeat;background-repeat:bogus").Images); got != 1 {
			t.Fatalf("tiles=%d, want 1", got)
		}
	})

	// Open (Partial): space and round are accepted tokens but the
	// tiler paints a single tile for them instead of distributing or
	// rescaling tiles.
	t.Run("space and round paint one tile today", func(t *testing.T) {
		t.Parallel()

		for _, value := range []string{"space", "round"} {
			ops := count("background-repeat:" + value)
			if len(ops.Images) != 1 {
				t.Fatalf("%s: tiles=%d, want 1 today", value, len(ops.Images))
			}

			wantBgImage(t, ops, 5, 5, 20, 20)
		}
	})
}

func TestPrintBackgroundLayerBlend(t *testing.T) {
	t.Parallel()

	url := bgLayerURL(t)
	rule := func(decls string) string { return "div{" + bgLayerBase + decls + "}" }

	base := "background-image:" + url + ";background-repeat:no-repeat;background-size:20pt 20pt;"

	for _, testCase := range []struct {
		name        string
		decl        string
		want, other string
	}{
		{"multiply", "background-blend-mode:multiply", "/Multiply", "/Screen"},
		{"screen", "background-blend-mode:screen", "/Screen", "/Multiply"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			data := bgLayerPDF(t, rule(base+testCase.decl))

			if !bytes.Contains(data, []byte(testCase.want)) {
				t.Errorf("%s: PDF has no %s blend state", testCase.name, testCase.want)
			}

			if bytes.Contains(data, []byte(testCase.other)) {
				t.Errorf("%s: PDF unexpectedly has %s", testCase.name, testCase.other)
			}
		})
	}

	t.Run("two layers carry their own modes", func(t *testing.T) {
		t.Parallel()

		decls := "background-image:" + url + "," + url +
			";background-repeat:no-repeat;background-size:20pt 20pt;" +
			"background-blend-mode:multiply,screen"
		data := bgLayerPDF(t, rule(decls))

		if !bytes.Contains(data, []byte("/Multiply")) || !bytes.Contains(data, []byte("/Screen")) {
			t.Fatalf("two-layer PDF missing a blend state")
		}

		ops := bgLayerOps(t, rule(decls))
		if len(ops.Images) != 2 {
			t.Fatalf("two-layer images=%d, want 2", len(ops.Images))
		}
	})

	t.Run("malformed blend preserves earlier multiply", func(t *testing.T) {
		t.Parallel()

		data := bgLayerPDF(t, rule(base+
			"background-blend-mode:multiply;background-blend-mode:bogus"))

		if !bytes.Contains(data, []byte("/Multiply")) {
			t.Fatalf("malformed blend lost the earlier /Multiply state")
		}
	})

	t.Run("normal is the control with no blend state", func(t *testing.T) {
		t.Parallel()

		data := bgLayerPDF(t, rule(base))

		if bytes.Contains(data, []byte("/Multiply")) || bytes.Contains(data, []byte("/Screen")) {
			t.Fatalf("control PDF unexpectedly has a blend state")
		}
	})
}

func TestPrintBackgroundLayerAttachment(t *testing.T) {
	t.Parallel()

	control := bgLayerOps(t, bgLayerRules(t, ""))

	// scroll and local position against the element box, as does the
	// control with no declaration. fixed also paints as scroll in
	// this paginated engine by design (see background_image.go
	// tileBackgroundRepeat comment); Blinkless upstream positions
	// fixed layers against the viewport instead.
	for _, value := range []string{"scroll", "local", "fixed"} {
		t.Run(value+" paints at the padding origin", func(t *testing.T) {
			t.Parallel()

			ops := bgLayerOps(t, bgLayerRules(t, "background-attachment:"+value))

			if !slices.Equal(ops.Images, control.Images) {
				t.Fatalf("%s images=%v, want control %v", value, ops.Images, control.Images)
			}
		})
	}
}
