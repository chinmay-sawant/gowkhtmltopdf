package convert

import (
	"encoding/base64"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

func printBoxOps(t *testing.T, rules, body string, background bool) *pdf.PageOps {
	t.Helper()

	// The geometry these tests assert uses a 1.2 line height, not the font's.
	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0;line-height:1.2}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = background
	req.Global.SmartShrinking = false

	ops, err := pdf.ParsePageOps(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	if ops.Pages != 1 || math.Abs(ops.MediaBoxes[0][2]-595.28) > 0.01 {
		t.Fatalf("expected a single A4 page, got %v", ops.MediaBoxes)
	}

	return ops
}

func boxFill(t *testing.T, rules string) pdf.FillRect {
	t.Helper()

	ops := printBoxOps(t, "main{width:120pt;padding:1pt}div{background:red}"+rules,
		"<main><div></div></main>", true)

	if len(ops.Fills) != 1 {
		t.Fatalf("%s: fills %v", rules, ops.Fills)
	}

	return ops.Fills[0]
}

func TestPrintBoxSizes(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		declaration, base string
		width, height     float64
	}{
		{"width:48pt", "width:24pt;height:20pt", 48, 20},
		{"height:48pt", "width:24pt;height:20pt", 24, 48},
		{"inline-size:48pt", "height:20pt", 48, 20},
		{"block-size:48pt", "width:24pt;min-height:1pt", 24, 48},
		{"size:48pt", "width:24pt;height:20pt", 48, 48},
		{"size:40% 20pt", "height:5pt", 48, 20},
		{"min-size:48pt 32pt", "width:24pt;height:20pt", 48, 32},
		{"max-size:48pt 32pt", "width:96pt;height:64pt", 48, 32},
		{"min-width:48pt", "width:24pt;height:20pt", 48, 20},
		{"min-height:48pt", "width:24pt;height:20pt", 24, 48},
		{"max-width:48pt", "width:96pt;height:20pt", 48, 20},
		{"max-height:48pt", "width:24pt;height:96pt", 24, 48},
		{"min-inline-size:48pt", "width:24pt;height:20pt", 48, 20},
		{"min-block-size:48pt", "width:24pt;height:20pt", 24, 48},
		{"max-inline-size:48pt", "width:96pt;height:20pt", 48, 20},
		{"max-block-size:48pt", "width:24pt;height:96pt", 24, 48},
		{"aspect-ratio:2 / 1", "width:96px;min-height:1pt", 72, 36},
		{"box-sizing:border-box", "width:96px;height:96px;padding:6pt", 72, 72},
	} {
		t.Run(testCase.declaration, func(t *testing.T) {
			t.Parallel()

			control := boxFill(t, "div{"+testCase.base+"}")
			got := boxFill(t, "div{"+testCase.base+";"+testCase.declaration+"}")

			if got.W != testCase.width || got.H != testCase.height || got == control {
				t.Errorf("got %+v, want %gx%g, control %+v", got, testCase.width, testCase.height, control)
			}
		})
	}
}

func TestPrintImageMaxSize(t *testing.T) {
	t.Parallel()

	logo, err := os.ReadFile("../../testdata/golden/logo.png")
	if err != nil {
		t.Fatal(err)
	}

	body := `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(logo) + `">`

	// width and height are both definite here, so max-width and max-height
	// clamp the axes independently. The ratio-keeping table of CSS 2 10.4
	// only applies when both are auto. The legacy engine kept the ratio and
	// gave 30x20 for the last two rows (decision log:
	// plans/0.2.7/99-svg-test-decisions.md).
	for _, testCase := range []struct {
		decl          string
		width, height float64
	}{
		{"max-width:30pt;max-size:60pt 40pt", 60, 40},
		{"max-size:60pt 40pt;max-width:30pt", 30, 40},
		{"max-width:30pt!important;max-size:60pt 40pt", 30, 40},
	} {
		ops := printBoxOps(t, "img{width:120pt;height:80pt;"+testCase.decl+"}", body, true)
		if len(ops.Images) != 1 || ops.Images[0].W != testCase.width || ops.Images[0].H != testCase.height {
			t.Errorf("%s: images %+v, want %gx%g", testCase.decl, ops.Images, testCase.width, testCase.height)
		}
	}
}

func TestPrintBoxEdges(t *testing.T) {
	t.Parallel()

	for _, kind := range []string{"margin", "padding"} {
		for _, edge := range []struct {
			name, value              string
			top, right, bottom, left float64
		}{
			{"", "2pt 3pt 4pt 5pt", 2, 3, 4, 5},
			{"-left", "5pt", 0, 0, 0, 5},
			{"-top", "2pt", 2, 0, 0, 0},
			{"-bottom", "4pt", 0, 0, 4, 0},
			{"-right", "3pt", 0, 3, 0, 0},
			{"-block", "2pt 4pt", 2, 0, 4, 0},
			{"-block-start", "2pt", 2, 0, 0, 0},
			{"-block-end", "4pt", 0, 0, 4, 0},
			{"-inline", "5pt 3pt", 0, 3, 0, 5},
			{"-inline-start", "5pt", 0, 0, 0, 5},
			{"-inline-end", "3pt", 0, 3, 0, 0},
		} {
			prop := kind + edge.name
			t.Run(prop, func(t *testing.T) {
				t.Parallel()

				for _, dir := range []string{"ltr", "rtl"} {
					left, right := edge.left, edge.right
					if dir == "rtl" && (edge.name == "-inline" || edge.name == "-inline-start" || edge.name == "-inline-end") {
						left, right = right, left
					}

					base := "section{direction:" + dir + ";background:blue}div{height:20pt;background:red}"
					got := printEdgeRects(t, base+"section{"+prop+":"+edge.value+"}")
					control := printEdgeRects(t, base)
					want := [4]float64{edge.top, right, edge.bottom, left}

					if got != want || control != [4]float64{} {
						t.Errorf("%s: edges %v want %v, control %v", dir, got, want, control)
					}
				}
			})
		}
	}
}

func printEdgeRects(t *testing.T, rules string) [4]float64 {
	t.Helper()

	ops := printBoxOps(t, "main{width:120pt;padding:1pt}aside{height:10pt;background:green}"+rules,
		"<main><section><div></div></section><aside></aside></main>", true)

	var inner, next pdf.FillRect

	for _, fill := range ops.Fills {
		if fill.Color[0] == 1 {
			inner = fill
		}

		if fill.Color[1] > 0 {
			next = fill
		}
	}

	top := ops.MediaBoxes[0][3] - inner.Y - inner.H - 1

	return [4]float64{math.Round(top), 121 - inner.X - inner.W, math.Round(inner.Y - next.Y - next.H), inner.X - 1}
}

func TestPrintInlineSizing(t *testing.T) {
	t.Parallel()

	const body = "<div><span>mark</span></div>"

	const rules = "div{line-height:40pt}span{background:red;line-height:14pt;margin-top:3pt;margin-bottom:5pt;"

	normal := printBoxOps(t, rules+"inline-sizing:normal}", body, true)
	stretch := printBoxOps(t, rules+"inline-sizing:stretch;inline-sizing:bogus}", body, true)

	if len(normal.Fills) != 1 || len(stretch.Fills) != 1 ||
		normal.Fills[0].H < 12 || normal.Fills[0].H > 15 || stretch.Fills[0].H != 32 {
		t.Fatalf("normal=%v stretch=%v", normal.Fills, stretch.Fills)
	}

	inherited := printBoxOps(t, rules+"}div{inline-sizing:stretch}", body, true)
	if !slices.Equal(inherited.Fills, stretch.Fills) {
		t.Errorf("inherited stretch: %v", inherited.Fills)
	}

	if len(normal.Texts) != 1 || len(stretch.Texts) != 1 || normal.Texts[0] != stretch.Texts[0] {
		t.Fatalf("unexpected text shift: %v to %v", normal.Texts, stretch.Texts)
	}
}

func TestPrintMarginTrim(t *testing.T) {
	t.Parallel()

	const base = "main{width:120pt;padding:1pt}div{height:20pt;margin:5pt 0 7pt;background:red}"

	control := boxFill(t, base)
	trimmed := boxFill(t, base+"main{margin-trim:block}")

	if control.Y+5 != trimmed.Y || trimmed.H != 20 {
		t.Fatalf("before=%v trimmed=%v", control, trimmed)
	}
}

func TestPrintColorPolicy(t *testing.T) {
	t.Parallel()

	const body = "<div>ink</div>"

	const rules = "div{background:red;"

	for _, testCase := range []struct {
		decl  string
		fills int
	}{
		{"color-adjust:economy", 0},
		{"color-adjust:exact", 1},
		{"print-color-adjust:economy", 0},
		{"print-color-adjust:exact", 1},
		{"print-color-adjust:economy;color-adjust:exact", 1},
		{"color-adjust:exact;print-color-adjust:economy", 0},
		{"color-adjust:exact!important;print-color-adjust:economy", 1},
		{"print-color-adjust:exact;print-color-adjust:bad", 1},
	} {
		ops := printBoxOps(t, rules+testCase.decl+"}", body, false)
		if len(ops.Fills) != testCase.fills || testCase.fills == 1 && ops.Fills[0].Color != [3]float64{1, 0, 0} {
			t.Errorf("%s: fills %v", testCase.decl, ops.Fills)
		}
	}
}

func TestPrintCascadeInk(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		rules string
		ink   [3]float64
		fills int
	}{
		{"html{color-scheme:light}", [3]float64{}, 0},
		{"html{color-scheme:dark;color-scheme:invalid}", [3]float64{0.91, 0.91, 0.91}, 1},
		{"body{color:red}", [3]float64{1, 0, 0}, 0},
		{"body{color:red}span{color:blue}", [3]float64{0, 0, 1}, 0},
		{"body{color:red}span{color:blue;all:unset}", [3]float64{1, 0, 0}, 0},
		{"body{color:red}span{color:blue;all:initial}", [3]float64{}, 0},
	} {
		ops := printBoxOps(t, testCase.rules, "<span>ink</span>", true)
		if len(ops.Texts) != 1 || ops.Texts[0].Color != testCase.ink || len(ops.Fills) != testCase.fills {
			t.Errorf("%s: text %v fills %v", testCase.rules, ops.Texts, ops.Fills)
		}
	}
}

func TestPrintVisibility(t *testing.T) {
	t.Parallel()

	const body = "<div>hidden</div><aside>next</aside>"

	const rules = "div{height:32pt;background:red;"

	for _, testCase := range []struct {
		decl   string
		paints bool
		offset float64
	}{
		{"display:block", true, 32},
		{"display:none", false, 0},
		{"visibility:hidden", false, 32},
		{"visibility:visible", true, 32},
	} {
		ops := printBoxOps(t, rules+testCase.decl+"}", body, true)
		if len(ops.Texts) == 0 || (len(ops.Texts) == 2) != testCase.paints || (len(ops.Fills) == 1) != testCase.paints {
			t.Fatalf("%s: text %v fills %v", testCase.decl, ops.Texts, ops.Fills)
		}

		last := ops.Texts[len(ops.Texts)-1]
		control := printBoxOps(t, "", "<aside>next</aside>", true)

		if last.Text != "next" || math.Abs(control.Texts[0].Y-last.Y-testCase.offset) > 0.01 {
			t.Errorf("%s: next at %v vs %v", testCase.decl, last, control.Texts)
		}
	}
}

func TestPrintHiddenContent(t *testing.T) {
	t.Parallel()

	logo, err := os.ReadFile("../../testdata/golden/logo.png")
	if err != nil {
		t.Fatal(err)
	}

	body := `<div><span>visible</span></div><table><tr><td>cell</td></tr></table>
 <img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(logo) + `">
 <svg width="20" height="20"><rect width="20" height="20" fill="blue"/></svg>`

	const rules = "div,table,td,img,svg{background:red;border:1pt solid blue}" +
		"img,svg{display:block}span{visibility:visible}"

	control := printBoxOps(t, rules, body, true)
	if len(control.Images) != 2 || len(control.Strokes) == 0 || len(control.Fills) == 0 {
		t.Fatalf("control images %d strokes %d fills %d", len(control.Images), len(control.Strokes), len(control.Fills))
	}

	hidden := printBoxOps(t, rules+"body{visibility:hidden}", body, true)
	if len(hidden.Images)+len(hidden.Fills)+len(hidden.Strokes) != 0 ||
		len(hidden.Texts) != 1 || hidden.Texts[0].Text != "visible" {
		t.Fatalf("hidden content: %+v", hidden)
	}
}

func TestPrintShadowPlacement(t *testing.T) {
	t.Parallel()

	const base = "div{width:80pt;height:40pt;background:white;box-shadow-offset:4pt 4pt;box-shadow-color:red;"

	const body = "<div></div>"

	outer := printBoxOps(t, base+"}", body, true)
	if len(outer.Fills) != 2 || outer.Fills[0].X != 4 || outer.Fills[0].Color != [3]float64{1, 0, 0} {
		t.Fatalf("outer shadow: %v", outer.Fills)
	}

	for _, prop := range []string{"box-shadow-inset", "box-shadow-position"} {
		inner := printBoxOps(t, base+prop+":inset}", body, true)
		if len(inner.Fills) < 2 || inner.Fills[0].Color != [3]float64{1, 1, 1} {
			t.Fatalf("%s: expected background before rim, got %v", prop, inner.Fills)
		}

		checkInnerShadow(t, prop, inner.Fills[1:])
	}
}

func checkInnerShadow(t *testing.T, prop string, fills []pdf.FillRect) {
	t.Helper()

	for _, fill := range fills {
		if fill.Color != [3]float64{1, 0, 0} || fill.X < 0 || fill.X+fill.W > 80 || fill.W >= 80 && fill.H >= 40 {
			t.Fatalf("%s: unexpected inner shadow %v", prop, fill)
		}
	}
}

func TestPrintShadowLayers(t *testing.T) {
	t.Parallel()

	const base = "div{width:80pt;height:40pt;background:white;"

	const layers = "box-shadow:4pt 4pt red,inset 3pt 3pt blue;"

	const body = "<div></div>"

	const override = "box-shadow-inset:inset;"

	control := printBoxOps(t, base+layers+"}", body, true)
	if len(control.Fills) < 3 || control.Fills[0].Color != [3]float64{1, 0, 0} ||
		control.Fills[2].Color != [3]float64{0, 0, 1} {
		t.Fatalf("expected red outside, blue inside: %v", control.Fills)
	}

	// CSS Borders 4: box-shadow-inset:inset overrides layer 0's position
	// to inset, so the red layer becomes an inner rim alongside the blue
	// inset layer (no outset fill left before the white background).
	for _, decl := range []string{override + layers, layers + override} {
		ops := printBoxOps(t, base+decl+"}", body, true)
		if len(ops.Fills) < 3 || ops.Fills[0].Color != [3]float64{1, 1, 1} {
			t.Errorf("%s: expected white background first (all layers inset), got %v", decl, ops.Fills)
		}
	}
}

func TestPrintOuterShadow(t *testing.T) {
	t.Parallel()

	const base = "div{width:80pt;height:40pt;background:white;box-shadow-offset:4pt 4pt;box-shadow-color:red;"

	const body = "<div></div>"

	for _, testCase := range []struct {
		declaration string
		left, width float64
		color       [3]float64
	}{
		{"", 4, 80, [3]float64{1, 0, 0}},
		{"box-shadow-offset:8pt 4pt", 8, 80, [3]float64{1, 0, 0}},
		{"box-shadow-color:blue", 4, 80, [3]float64{0, 0, 1}},
		{"box-shadow-spread:2pt", 2, 84, [3]float64{1, 0, 0}},
		{"box-shadow-blur:3pt", 1, 86, [3]float64{1, 0, 0}},
	} {
		ops := printBoxOps(t, base+testCase.declaration+"}", body, true)
		if len(ops.Fills) < 2 {
			t.Fatalf("%s: missing shadow", testCase.declaration)
		}

		shadow := ops.Fills[0]
		shadowMismatch := math.Abs(shadow.X-testCase.left) > 0.35 ||
			math.Abs(shadow.W-testCase.width) > 0.65 || shadow.Color != testCase.color

		if shadowMismatch {
			t.Errorf("%s: outermost shadow %+v", testCase.declaration, shadow)
		}
	}
}
