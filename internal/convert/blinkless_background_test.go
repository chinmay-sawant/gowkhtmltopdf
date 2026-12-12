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

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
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

	for y := range 20 {
		for x := range 40 {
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

	bgCheckShorthandRepeatPosition(t, rule, url)
}

// bgCheckShorthandRepeatPosition pins shorthand repeat/position
// tokens moving the tile.
func bgCheckShorthandRepeatPosition(t *testing.T, rule func(decls string) string, url string) {
	t.Helper()

	// Repeat and position tokens inside the shorthand are parsed by
	// ExpandBackgroundShorthand (style_cascade.go) and applied by
	// applyBackgroundShorthand (style_paint_props.go): no-repeat keeps
	// one tile and right bottom moves it to (125,65) in the padding box.
	t.Run("shorthand repeat position tokens move the tile", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerOps(t, rule("background:red "+url+
			" no-repeat right bottom;background-size:20pt 20pt"))

		if len(ops.Images) != 1 {
			t.Fatalf("shorthand-token images=%d, want 1 (no-repeat)", len(ops.Images))
		}

		wantBgImage(t, ops, 125, 65, 20, 20)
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

	bgCheckLayerClip(t)
}

// bgCheckLayerClip pins oversize tile clipping per clip value
// and the malformed clip preservation.
func bgCheckLayerClip(t *testing.T) {
	t.Helper()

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
		// Edge-offset pairs on the per-axis longhands: right 10pt lands
		// 10pt in from the right edge of the 140pt padding origin.
		{"position-x right offset", "background-position-x:right 10pt", 115, 5},
		{"position-y bottom offset", "background-position-y:bottom 12pt", 5, 53},
		{"position-x left percent offset", "background-position-x:left 10%", 17, 5},
		// Vertical writing swaps the shared inline/block fields at
		// resolve time: inline drives physical Y, block drives X.
		{"position-inline bottom in vertical-rl", "writing-mode:vertical-rl;background-position-inline:bottom", 5, 65},
		{"position-block right in vertical-rl", "writing-mode:vertical-rl;background-position-block:right", 125, 5},
		{"position-inline length in vertical-rl", "writing-mode:vertical-rl;background-position-inline:10pt", 5, 15},
		{"position-block length in vertical-rl", "writing-mode:vertical-rl;background-position-block:10pt", 15, 5},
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

	// The 4-value form splits into keyword+offset pairs via
	// ParseBackgroundPosition (style_properties.go): right 10pt lands
	// 10pt in from the right edge (x=115) and bottom 12pt lands 12pt
	// up from the bottom edge (y=53) of the 140x80 padding box.
	t.Run("position four-value edge offsets", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerOps(t, bgLayerRules(t, "background-position:right 10pt bottom 12pt"))
		wantBgImage(t, ops, 115, 53, 20, 20)
	})
}

func TestPrintBackgroundLayerShorthandParser(t *testing.T) {
	t.Parallel()

	parsed, ok := layout.ParseBackgroundShorthand(
		`red url("x.png") no-repeat right bottom / 20pt 20pt fixed content-box multiply`)

	if !ok {
		t.Fatal("shorthand did not parse")
	}

	if parsed.Color != "red" || len(parsed.Layers) != 1 {
		t.Fatalf("parsed = %+v, want red color and one layer", parsed)
	}

	layer := parsed.Layers[0]

	want := layout.BackgroundShorthandLayer{
		Image:      `url("x.png")`,
		Position:   "right bottom",
		Size:       "20pt 20pt",
		Repeat:     "no-repeat",
		Attachment: "fixed",
		Origin:     "content-box",
		Clip:       "content-box",
		Blend:      "multiply",
	}

	if layer != want {
		t.Fatalf("layer = %+v, want %+v", layer, want)
	}

	backgroundCheckShorthandLayers(t)
	backgroundCheckPositionSplit(t)
}

// backgroundCheckShorthandLayers pins the two-layer shorthand
// expansion joined per property.
func backgroundCheckShorthandLayers(t *testing.T) {
	t.Helper()

	decls, ok := layout.ExpandBackgroundShorthand(
		`linear-gradient(red, blue) round center / cover, url("b.png") space 10pt 20%`)

	if !ok {
		t.Fatal("two-layer shorthand did not parse")
	}

	byProp := map[string]string{}

	for _, decl := range decls {
		byProp[decl.Prop] = decl.Val
	}

	if byProp["background-repeat"] != "round, space" ||
		byProp["background-size"] != "cover, auto" ||
		byProp["background-position"] != "center, 10pt 20%" {
		t.Fatalf("decls = %v", byProp)
	}
}

// backgroundCheckPositionSplit pins the four-value position split
// and bogus shorthand token rejection.
func backgroundCheckPositionSplit(t *testing.T) {
	t.Helper()

	if _, _, ok := layout.ParseBackgroundPosition("right 10pt bottom 12pt"); !ok {
		t.Fatal("four-value position did not parse")
	}

	if x, y, ok := layout.ParseBackgroundPosition("right 10pt bottom 12pt"); !ok || x != "right 10pt" ||
		y != "bottom 12pt" {
		t.Fatalf("four-value split = %q %q %v, want right/bottom pairs", x, y, ok)
	}

	if _, ok := layout.ParseBackgroundShorthand("red bogus-token"); ok {
		t.Fatal("bogus shorthand token parsed, want rejection")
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

// bgLayerCount renders one background-repeat declaration.
func bgLayerCount(t *testing.T, decl string) *pdf.PageOps {
	t.Helper()

	return bgLayerOps(t, bgLayerRules(t, decl))
}

func TestPrintBackgroundLayerRepeat(t *testing.T) {
	t.Parallel()

	// 20pt tiles over the 150x90 border clip from a (5,5) anchor:
	// 9 columns by 6 rows with clipped corner tiles.

	t.Run("no-repeat paints one tile", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerCount(t, "")
		if len(ops.Images) != 1 {
			t.Fatalf("tiles=%d, want 1", len(ops.Images))
		}
	})

	t.Run("repeat tiles both axes", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerCount(t, "background-repeat:repeat")
		if len(ops.Images) != 54 {
			t.Fatalf("tiles=%d, want 54", len(ops.Images))
		}

		wantBgImage(t, ops, 0, 0, 5, 5)
		wantBgImage(t, ops, 65, 45, 20, 20)
	})

	t.Run("repeat-x and two-value forms", func(t *testing.T) {
		t.Parallel()

		byShorthand := bgLayerCount(t, "background-repeat:repeat-x")
		twoValue := bgLayerCount(t, "background-repeat:repeat no-repeat")

		if len(byShorthand.Images) != 9 || !slices.Equal(byShorthand.Images, twoValue.Images) {
			t.Fatalf("repeat-x tiles=%v two-value=%v", byShorthand.Images, twoValue.Images)
		}
	})

	bgCheckRepeatTail(t)
}

// bgCheckRepeatTail pins repeat-y forms and axis longhands.
func bgCheckRepeatTail(t *testing.T) {
	t.Helper()

	t.Run("repeat-y and two-value forms", func(t *testing.T) {
		t.Parallel()

		byShorthand := bgLayerCount(t, "background-repeat:repeat-y")
		twoValue := bgLayerCount(t, "background-repeat:no-repeat repeat")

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

				if got := len(bgLayerCount(t, testCase.decl).Images); got != testCase.want {
					t.Fatalf("tiles=%d, want %d", got, testCase.want)
				}
			})
		}
	})

	bgCheckRepeatLogicalOversize(t)
}

// bgCheckRepeatLogicalOversize pins logical longhands under
// vertical writing mode and oversize tile anchoring.
func bgCheckRepeatLogicalOversize(t *testing.T) {
	t.Helper()

	bgCheckRepeatLogical(t)
	bgCheckRepeatSpaceRound(t)
	bgCheckRepeatSpaceGapsOversize(t)
}

// bgCheckRepeatLogical pins logical longhands and malformed
// axis/repeat preservation.
func bgCheckRepeatLogical(t *testing.T) {
	t.Helper()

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

				if got := len(bgLayerCount(t, testCase.decl).Images); got != testCase.want {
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
			if got := len(bgLayerCount(t, decl).Images); got != 1 {
				t.Fatalf("%s: tiles=%d, want 1", decl, got)
			}
		}
	})

	t.Run("malformed repeat shorthand preserves earlier no-repeat", func(t *testing.T) {
		t.Parallel()

		if got := len(bgLayerCount(t, "background-repeat:no-repeat;background-repeat:bogus").Images); got != 1 {
			t.Fatalf("tiles=%d, want 1", got)
		}
	})
}

// bgCheckRepeatSpaceRound pins space distribution and round
// rescaling.
func bgCheckRepeatSpaceRound(t *testing.T) {
	t.Helper()

	// Space distributes whole natural-size tiles over the padding-box
	// positioning area (140x80 at (5,5)): 7 across and 4 down of 20pt
	// tiles fill it exactly, so no gap or rescale shows yet. Round
	// rescales to an integer count and coincides here.
	t.Run("space distributes whole tiles", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerCount(t, "background-repeat:space")
		if len(ops.Images) != 28 {
			t.Fatalf("space: tiles=%d, want 28 (7x4)", len(ops.Images))
		}

		wantBgImage(t, ops, 5, 5, 20, 20)
		wantBgImage(t, ops, 125, 65, 20, 20)
	})

	t.Run("round rescales tiles to integer count", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerCount(t, "background-repeat:round")
		if len(ops.Images) != 28 {
			t.Fatalf("round: tiles=%d, want 28 (7x4)", len(ops.Images))
		}

		wantBgImage(t, ops, 5, 5, 20, 20)
		wantBgImage(t, ops, 125, 65, 20, 20)
	})

	// Non-dividing 30pt tiles over the 140pt area separate the modes:
	// round fits 5 tiles of 140/5=28pt, space fits 4 whole 30pt tiles
	// with (140-120)/3pt gaps, last tile flush at x=115.
	t.Run("round rescales 30pt tiles to 28pt", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerCount(t, "background-size:30pt 20pt;background-repeat:round")
		if len(ops.Images) != 20 {
			t.Fatalf("round 30pt: tiles=%d, want 20 (5x4)", len(ops.Images))
		}

		wantBgImage(t, ops, 5, 5, 28, 20)
		wantBgImage(t, ops, 117, 5, 28, 20)
	})
}

// bgCheckRepeatSpaceGapsOversize pins space gaps and oversize
// tile anchoring.
func bgCheckRepeatSpaceGapsOversize(t *testing.T) {
	t.Helper()

	t.Run("space gaps 30pt tiles edge to edge", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerCount(t, "background-size:30pt 20pt;background-repeat:space")
		if len(ops.Images) != 16 {
			t.Fatalf("space 30pt: tiles=%d, want 16 (4x4)", len(ops.Images))
		}

		wantBgImage(t, ops, 5, 5, 30, 20)
		wantBgImage(t, ops, 115, 5, 30, 20)
	})

	// A tile wider than the positioning area: space keeps one anchored
	// tile clipped to the border box, round rescales one tile to the
	// 140pt area width.
	t.Run("oversize tile space anchors and round rescales", func(t *testing.T) {
		t.Parallel()

		space := bgLayerCount(t, "background-size:200pt 20pt;background-repeat:space")
		if len(space.Images) != 4 {
			t.Fatalf("space oversize: tiles=%d, want 4 (1x4)", len(space.Images))
		}

		wantBgImage(t, space, 5, 5, 145, 20)

		round := bgLayerCount(t, "background-size:200pt 20pt;background-repeat:round")
		if len(round.Images) != 4 {
			t.Fatalf("round oversize: tiles=%d, want 4 (1x4)", len(round.Images))
		}

		wantBgImage(t, round, 5, 5, 140, 20)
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

	bgCheckBlendMalformedNormal(t, rule, base)
}

// bgCheckBlendMalformedNormal pins malformed blend preservation
// and the normal control carrying no blend state.
func bgCheckBlendMalformedNormal(t *testing.T, rule func(decls string) string, base string) {
	t.Helper()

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
	// control with no declaration. Batch 7: fixed positions against
	// the page content box instead (background_fixed.go), asserted
	// separately below.
	for _, value := range []string{"scroll", "local"} {
		t.Run(value+" paints at the padding origin", func(t *testing.T) {
			t.Parallel()

			ops := bgLayerOps(t, bgLayerRules(t, "background-attachment:"+value))

			if !slices.Equal(ops.Images, control.Images) {
				t.Fatalf("%s images=%v, want control %v", value, ops.Images, control.Images)
			}
		})
	}

	// Fixed anchors at the page content origin (layout 0,0): on this
	// A4 box the 20x20 tile lands at PDF (0, 821.89), not at the
	// control padding-box position.
	t.Run("fixed paints at the page origin", func(t *testing.T) {
		t.Parallel()

		ops := bgLayerOps(t, bgLayerRules(t, "background-attachment:fixed"))

		if len(ops.Images) != 1 {
			t.Fatalf("fixed images=%v, want one page-origin tile", ops.Images)
		}

		img := ops.Images[0]
		if img.Page != 0 || img.X != 0 || math.Abs(img.Y-821.89) > 0.01 || img.W != 20 || img.H != 20 {
			t.Fatalf("fixed image=%+v, want page 0 at (0,821.89) sized 20x20", img)
		}
	})
}
