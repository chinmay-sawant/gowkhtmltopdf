package convert

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Flex fixtures: page top is 841.89pt, so a fill's offset from the page top
// is 841.89-Y-H. Items are empty divs with fixed sizes, so every expected
// number below is plain arithmetic on the container size.
const flexPageTop = 841.89

func flexRed() [3]float64 { return [3]float64{1, 0, 0} }

func flexLime() [3]float64 { return [3]float64{0, 1, 0} }

func flexBlue() [3]float64 { return [3]float64{0, 0, 1} }

// flexItemRules sizes three items at 40x20pt in red, lime, blue.
const flexItemRules = ".a{width:40pt;height:20pt;background:red}" +
	".b{width:40pt;height:20pt;background:lime}.c{width:40pt;height:20pt;background:blue}"

const flexItems3 = `<div class="f"><i class="a"></i><b class="b"></b><u class="c"></u></div>`

const flexItems2 = `<div class="f"><i class="a"></i><b class="b"></b></div>`

func flexFills(t *testing.T, rules, body string) []pdf.FillRect {
	t.Helper()

	ops := printBoxOps(t, rules, body, true)
	if ops.Pages != 1 {
		t.Fatalf("pages %d, want 1", ops.Pages)
	}

	return ops.Fills
}

func flexByColor(t *testing.T, fills []pdf.FillRect, color [3]float64) pdf.FillRect {
	t.Helper()

	var found []pdf.FillRect

	for _, fill := range fills {
		if fill.Color == color {
			found = append(found, fill)
		}
	}

	if len(found) != 1 {
		t.Fatalf("fills %+v contain %d of color %v, want 1", fills, len(found), color)
	}

	return found[0]
}

func flexTop(fill pdf.FillRect) float64 { return flexPageTop - fill.Y - fill.H }

func flexNear(got, want float64) bool { return math.Abs(got-want) <= 0.05 }

// flexThree runs the 200x100pt three-item container with one container rule
// appended, and returns the red, lime and blue fills.
func flexThree(t *testing.T, containerDecl string) (pdf.FillRect, pdf.FillRect, pdf.FillRect) {
	t.Helper()

	fills := flexFills(t, ".f{display:flex;width:200pt;height:100pt;"+containerDecl+"}"+flexItemRules, flexItems3)

	return flexByColor(t, fills, flexRed()), flexByColor(t, fills, flexLime()), flexByColor(t, fills, flexBlue())
}

func TestPrintFlexAlignContent(t *testing.T) {
	t.Parallel()

	// Two 60pt items wrap to two 20pt lines in a 100pt tall container.
	// Free cross space is 60pt.
	const itemRules = ".a{width:60pt;height:20pt;background:red}.b{width:60pt;height:20pt;background:lime}"

	for _, testCase := range []struct {
		decl    string
		redTop  float64
		limeTop float64
	}{
		{"align-content:flex-start", 0, 20},
		{"align-content:center", 30, 50},
		{"align-content:flex-end", 60, 80},
		{"align-content:space-between", 0, 80},
	} {
		t.Run(testCase.decl, func(t *testing.T) {
			t.Parallel()

			rules := ".f{display:flex;flex-wrap:wrap;width:100pt;height:100pt;" + testCase.decl + "}" + itemRules
			fills := flexFills(t, rules, flexItems2)
			red := flexByColor(t, fills, flexRed())
			lime := flexByColor(t, fills, flexLime())

			if !flexNear(flexTop(red), testCase.redTop) || !flexNear(flexTop(lime), testCase.limeTop) {
				t.Errorf("%s tops red=%g lime=%g, want %g/%g", testCase.decl, flexTop(red), flexTop(lime), testCase.redTop,
					testCase.limeTop)
			}
		})
	}
}

func TestPrintFlexAlignItems(t *testing.T) {
	t.Parallel()

	// 20pt items in a 100pt tall single-line container.
	for _, testCase := range []struct {
		decl string
		top  float64
	}{
		{"align-items:flex-start", 0},
		{"align-items:center", 40},
		{"align-items:flex-end", 80},
	} {
		t.Run(testCase.decl, func(t *testing.T) {
			t.Parallel()

			red, lime, blue := flexThree(t, testCase.decl)
			if !flexNear(flexTop(red), testCase.top) || !flexNear(flexTop(lime), testCase.top) ||
				!flexNear(flexTop(blue), testCase.top) {
				t.Errorf("%s tops %g/%g/%g, want all %g", testCase.decl, flexTop(red), flexTop(lime), flexTop(blue), testCase.top)
			}
		})
	}

	flexAlignItemsCheckStretchBaseline(t)
}

// flexAlignItemsCheckStretchBaseline pins the stretch and baseline
// align-items cases that follow the flex-start/center/flex-end table.
func flexAlignItemsCheckStretchBaseline(t *testing.T) {
	t.Helper()

	// Stretch grows an auto-height item to the 100pt line; flex-start leaves 0.
	stretch := flexFills(t, ".f{display:flex;width:200pt;height:100pt;align-items:stretch}.a{width:40pt;background:red}",
		`<div class="f"><i class="a"></i></div>`)

	if got := stretch[0]; !flexNear(got.H, 100) || !flexNear(flexTop(got), 0) {
		t.Errorf("stretch fill %+v, want h100 top0", got)
	}

	// Baseline aligns both text runs on one baseline.
	base := printBoxOps(t, ".f{display:flex;width:200pt;align-items:baseline}"+
		".a{background:red;font-size:10pt;line-height:10pt}.b{background:lime;font-size:20pt;line-height:20pt}",
		`<div class="f"><i class="a">Ag</i><b class="b">Ag</b></div>`, true)

	start := printBoxOps(t, ".f{display:flex;width:200pt;align-items:flex-start}"+
		".a{background:red;font-size:10pt;line-height:10pt}.b{background:lime;font-size:20pt;line-height:20pt}",
		`<div class="f"><i class="a">Ag</i><b class="b">Ag</b></div>`, true)

	if len(base.Texts) != 2 || !flexNear(base.Texts[0].Y, base.Texts[1].Y) {
		t.Errorf("baseline texts %+v, want equal Y", base.Texts)
	}

	if len(start.Texts) == 2 && flexNear(start.Texts[0].Y, start.Texts[1].Y) {
		t.Errorf("flex-start control texts %+v should differ in Y", start.Texts)
	}
}

func TestPrintFlexAlignSelf(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		decl string
		top  float64
	}{
		{"", 0},
		{"align-self:center", 40},
		{"align-self:flex-end", 80},
		{"align-self:auto", 0},
	} {
		t.Run(testCase.decl, func(t *testing.T) {
			t.Parallel()

			rules := ".f{display:flex;width:200pt;height:100pt;align-items:flex-start}" +
				".a{width:40pt;height:20pt;background:red;" + testCase.decl + "}.b{width:40pt;height:20pt;background:lime}"
			fills := flexFills(t, rules, flexItems2)
			red := flexByColor(t, fills, flexRed())
			lime := flexByColor(t, fills, flexLime())

			if !flexNear(flexTop(red), testCase.top) || !flexNear(flexTop(lime), 0) {
				t.Errorf("%s tops red=%g lime=%g, want %g/0", testCase.decl, flexTop(red), flexTop(lime), testCase.top)
			}
		})
	}
}

func TestPrintFlexDirection(t *testing.T) {
	t.Parallel()

	red, lime, blue := flexThree(t, "flex-direction:column")
	if !flexNear(red.X, 0) || !flexNear(lime.X, 0) || !flexNear(blue.X, 0) ||
		!flexNear(flexTop(red), 0) || !flexNear(flexTop(lime), 20) || !flexNear(flexTop(blue), 40) {
		t.Errorf("column %+v %+v %+v", red, lime, blue)
	}

	flexCheckDirectionReverse(t)
}

// flexCheckDirectionReverse pins the row-reverse and
// column-reverse placements.
func flexCheckDirectionReverse(t *testing.T) {
	t.Helper()

	red, lime, blue := flexThree(t, "flex-direction:row-reverse")
	if !flexNear(red.X, 160) || !flexNear(lime.X, 120) || !flexNear(blue.X, 80) {
		t.Errorf("row-reverse x %g/%g/%g, want 160/120/80", red.X, lime.X, blue.X)
	}

	red, lime, blue = flexThree(t, "flex-direction:column-reverse")
	// Main start is the bottom of the 100pt container; 60pt of items pack
	// from there, so red sits at top offset 80 and blue at 40.
	if !flexNear(flexTop(red), 80) || !flexNear(flexTop(lime), 60) || !flexNear(flexTop(blue), 40) {
		t.Errorf("column-reverse tops %g/%g/%g, want 80/60/40", flexTop(red), flexTop(lime), flexTop(blue))
	}
}

func TestPrintFlexFlow(t *testing.T) {
	t.Parallel()

	red, _, _ := flexThree(t, "flex-flow:column")
	if !flexNear(red.X, 0) || !flexNear(flexTop(red), 0) {
		t.Errorf("flex-flow:column red %+v", red)
	}

	// flex-flow:wrap alone resets direction to row and wraps. Two 60pt items
	// in 100pt wrap to two lines, proving both halves took effect.
	fills := flexFills(t, ".f{display:flex;width:100pt;flex-flow:wrap}"+
		".a{width:60pt;height:20pt;background:red}.b{width:60pt;height:20pt;background:lime}", flexItems2)

	if red, lime := flexByColor(t, fills, flexRed()), flexByColor(t, fills, flexLime()); !flexNear(flexTop(red), 0) ||
		!flexNear(flexTop(lime), 20) {
		t.Errorf("flex-flow:wrap red %+v lime %+v", red, lime)
	}

	// An unknown token drops the whole declaration; the container stays a
	// row, so red and lime share a line.
	fills = flexFills(t, ".f{display:flex;width:200pt;flex-flow:column bogus}"+
		".a{width:40pt;height:20pt;background:red}.b{width:40pt;height:20pt;background:lime}", flexItems2)

	if red, lime := flexByColor(t, fills, flexRed()), flexByColor(t, fills, flexLime()); !flexNear(flexTop(red),
		flexTop(lime)) || !flexNear(lime.X, 40) {
		t.Errorf("flex-flow malformed red %+v lime %+v", red, lime)
	}
}

func TestPrintFlexWrap(t *testing.T) {
	t.Parallel()

	// flex-shrink:0 keeps 60pt widths honest. Nowrap overflows on one line;
	// wrap puts the third item on line two.
	const items = ".a{width:60pt;height:20pt;flex-shrink:0;background:red}" +
		".b{width:60pt;height:20pt;flex-shrink:0;background:lime}.c{width:60pt;height:20pt;flex-shrink:0;background:blue}"

	nowrap := flexFills(t, ".f{display:flex;width:100pt}"+items, flexItems3)
	if blue := flexByColor(t, nowrap, flexBlue()); !flexNear(blue.X, 120) || !flexNear(flexTop(blue), 0) {
		t.Errorf("nowrap blue %+v, want x120 top0", blue)
	}

	wrapped := flexFills(t, ".f{display:flex;width:100pt;flex-wrap:wrap}"+items, flexItems3)
	if blue := flexByColor(t, wrapped, flexBlue()); !flexNear(blue.X, 0) || !flexNear(flexTop(blue), 40) {
		t.Errorf("wrap blue %+v, want x0 top40", blue)
	}
}

func TestPrintFlexGrow(t *testing.T) {
	t.Parallel()

	// 100pt free space in a 200pt container over two 50pt items.
	for _, testCase := range []struct {
		name         string
		aDecl, bDecl string
		aW, bW       float64
	}{
		{"grow 0 control", "", "", 50, 50},
		{"grow 1 on a", "flex-grow:1", "", 150, 50},
		{"grow 3 against 1", "flex-grow:3", "flex-grow:1", 125, 75},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rules := ".f{display:flex;width:200pt}.a{width:50pt;height:20pt;background:red;" + testCase.aDecl +
				"}.b{width:50pt;height:20pt;background:lime;" + testCase.bDecl + "}"

			fills := flexFills(t, rules, flexItems2)
			red := flexByColor(t, fills, flexRed())
			lime := flexByColor(t, fills, flexLime())

			if !flexNear(red.W, testCase.aW) || !flexNear(lime.W, testCase.bW) || !flexNear(lime.X, testCase.aW) {
				t.Errorf("%s widths %g/%g lime x %g, want %g/%g x %g", testCase.name, red.W, lime.W, lime.X, testCase.aW,
					testCase.bW, testCase.aW)
			}
		})
	}
}

func TestPrintFlexShrink(t *testing.T) {
	t.Parallel()

	// Two 80pt items in 100pt: 60pt must go.
	for _, testCase := range []struct {
		name         string
		aDecl, bDecl string
		aW, bW       float64
	}{
		{"both shrink", "", "", 50, 50},
		{"a refuses", "flex-shrink:0", "", 80, 20},
		{"both refuse", "flex-shrink:0", "flex-shrink:0", 80, 80},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rules := ".f{display:flex;width:100pt}.a{width:80pt;height:20pt;background:red;" + testCase.aDecl +
				"}.b{width:80pt;height:20pt;background:lime;" + testCase.bDecl + "}"

			fills := flexFills(t, rules, flexItems2)
			red := flexByColor(t, fills, flexRed())
			lime := flexByColor(t, fills, flexLime())

			if !flexNear(red.W, testCase.aW) || !flexNear(lime.W, testCase.bW) || !flexNear(lime.X, testCase.aW) {
				t.Errorf("%s widths %g/%g, want %g/%g", testCase.name, red.W, lime.W, testCase.aW, testCase.bW)
			}
		})
	}
}

func TestPrintFlexBasis(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		decl string
		w    float64
	}{
		{"width:70pt;flex-basis:auto", 70},
		{"flex-basis:60pt", 60},
		{"flex-basis:50%", 100},
	} {
		t.Run(testCase.decl, func(t *testing.T) {
			t.Parallel()

			fills := flexFills(t, ".f{display:flex;width:200pt}.a{height:20pt;background:red;"+testCase.decl+"}"+
				".b{width:50pt;height:20pt;background:lime}", flexItems2)
			red := flexByColor(t, fills, flexRed())
			lime := flexByColor(t, fills, flexLime())

			if !flexNear(red.W, testCase.w) || !flexNear(lime.X, testCase.w) {
				t.Errorf("%s red w %g lime x %g, want %g", testCase.decl, red.W, lime.X, testCase.w)
			}
		})
	}
}

func TestPrintFlexShorthand(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name       string
		aDecl      string
		bDecl      string
		aW, bX, bW float64
	}{
		{"flex 1 grows from basis 0", "flex:1", "", 150, 150, 50},
		{"flex none keeps width", "width:60pt;flex:none", "flex:1", 60, 60, 140},
		{"flex 0 0 120pt", "flex:0 0 120pt", "", 120, 120, 50},
		{"flex 2 grows twice as fast", "flex:2", "flex:1", 133.333, 133.333, 66.667},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			// flex:<n> sets basis 0%, so the last case splits the full
			// 200pt between grow 2 and grow 1.
			fills := flexFills(t, ".f{display:flex;width:200pt}.a{height:20pt;background:red;"+testCase.aDecl+"}"+
				".b{height:20pt;width:50pt;background:lime;"+testCase.bDecl+"}", flexItems2)
			red := flexByColor(t, fills, flexRed())
			lime := flexByColor(t, fills, flexLime())

			if !flexNear(red.W, testCase.aW) || !flexNear(lime.X, testCase.bX) || !flexNear(lime.W, testCase.bW) {
				t.Errorf("%s red w %g lime x/w %g/%g, want %g %g/%g", testCase.name, red.W, lime.X, lime.W, testCase.aW,
					testCase.bX, testCase.bW)
			}
		})
	}
}

func TestPrintFlexOrder(t *testing.T) {
	t.Parallel()

	// DOM order is red then lime. order:-1 on lime puts lime first; order:2
	// on red does the same from the other side.
	for _, testCase := range []struct {
		name  string
		extra string
		redX  float64
		limeX float64
	}{
		{"dom order control", "", 0, 40},
		{"lime order -1", ".b{order:-1}", 40, 0},
		{"red order 2", ".a{order:2}", 40, 0},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			fills := flexFills(t, ".f{display:flex;width:200pt}"+flexItemRules+testCase.extra, flexItems2)
			red := flexByColor(t, fills, flexRed())
			lime := flexByColor(t, fills, flexLime())

			if !flexNear(red.X, testCase.redX) || !flexNear(lime.X, testCase.limeX) {
				t.Errorf("%s x red=%g lime=%g, want %g/%g", testCase.name, red.X, lime.X, testCase.redX, testCase.limeX)
			}
		})
	}
}

func TestPrintFlexJustifyContent(t *testing.T) {
	t.Parallel()

	// Three 40pt items in 200pt: 80pt free.
	for _, testCase := range []struct {
		decl        string
		redX, limeX float64
		blueX       float64
	}{
		{"justify-content:flex-start", 0, 40, 80},
		{"justify-content:center", 40, 80, 120},
		{"justify-content:flex-end", 80, 120, 160},
		{"justify-content:space-between", 0, 80, 160},
		{"justify-content:space-around", 13.333, 80, 146.667},
		{"justify-content:space-evenly", 20, 80, 140},
	} {
		t.Run(testCase.decl, func(t *testing.T) {
			t.Parallel()

			red, lime, blue := flexThree(t, testCase.decl)
			if !flexNear(red.X, testCase.redX) || !flexNear(lime.X, testCase.limeX) || !flexNear(blue.X, testCase.blueX) {
				t.Errorf("%s x %g/%g/%g, want %g/%g/%g", testCase.decl, red.X, lime.X, blue.X, testCase.redX, testCase.limeX,
					testCase.blueX)
			}
		})
	}

	// In a column container the main axis is vertical: flex-end packs the
	// two 20pt items against the bottom of the 100pt container.
	fills := flexFills(t, ".f{display:flex;flex-direction:column;width:200pt;height:100pt;justify-content:flex-end}"+
		".a{width:40pt;height:20pt;background:red}.b{width:40pt;height:20pt;background:lime}", flexItems2)

	if red, lime := flexByColor(t, fills, flexRed()), flexByColor(t, fills, flexLime()); !flexNear(flexTop(red), 60) ||
		!flexNear(flexTop(lime), 80) {
		t.Errorf("column justify-content:flex-end tops %g/%g, want 60/80", flexTop(red), flexTop(lime))
	}
}

func TestPrintFlexJustifyItems(t *testing.T) {
	t.Parallel()

	// justify-items is the grid inline-axis alignment. A 40pt item in a
	// 200pt column lands at x 0 (start, the stretch fallback for a fixed
	// width), 80 (center) or 160 (flex-end).
	for _, testCase := range []struct {
		decl string
		x    float64
	}{
		{"justify-items:stretch", 0},
		{"justify-items:center", 80},
		{"justify-items:flex-end", 160},
	} {
		t.Run(testCase.decl, func(t *testing.T) {
			t.Parallel()

			fills := flexFills(t, ".f{display:grid;grid-template-columns:200pt;width:200pt;"+testCase.decl+"}"+
				".a{width:40pt;height:20pt;background:red}", `<div class="f"><i class="a"></i></div>`)
			if red := flexByColor(t, fills, flexRed()); !flexNear(red.X, testCase.x) {
				t.Errorf("%s red x %g, want %g", testCase.decl, red.X, testCase.x)
			}
		})
	}

	// In a flex container justify-items has no consumer (upstream reads it
	// only in grid layout), so the item stays at the main-start edge.
	red, _, _ := flexThree(t, "justify-items:center")
	if !flexNear(red.X, 0) {
		t.Errorf("flex justify-items:center red x %g, want 0 (no flex consumer)", red.X)
	}
}

func TestPrintFlexJustifySelf(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name  string
		rules string
		x     float64
	}{
		{"control start", ".f{display:grid;grid-template-columns:200pt;width:200pt}", 0},
		{"self flex-end", ".f{display:grid;grid-template-columns:200pt;width:200pt}.a{justify-self:flex-end}", 160},
		{"self center", ".f{display:grid;grid-template-columns:200pt;width:200pt}.a{justify-self:center}", 80},
		{"auto uses container center", ".f{display:grid;grid-template-columns:200pt;width:200pt;justify-items:center}.a{j" +
			"ustify-self:auto}", 80},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			fills := flexFills(t, testCase.rules+".a{width:40pt;height:20pt;background:red}", `<div class="f"><i class="a"><`+
				`/i></div>`)
			if red := flexByColor(t, fills, flexRed()); !flexNear(red.X, testCase.x) {
				t.Errorf("%s red x %g, want %g", testCase.name, red.X, testCase.x)
			}
		})
	}
}

func TestPrintFlexGap(t *testing.T) {
	t.Parallel()

	// column-gap: two 40pt items in a row.
	for _, testCase := range []struct {
		name string
		decl string
		x    float64
	}{
		{"control", "", 40},
		{"column-gap 10", "column-gap:10pt", 50},
		{"gap single 10", "gap:10pt", 50},
		{"gap two values col 25", "gap:5pt 25pt", 65},
		{"gap col normal", "gap:10pt normal", 40},
		{"gap then column-gap", "gap:10pt;column-gap:30pt", 70},
		{"column-gap then gap", "column-gap:30pt;gap:10pt", 50},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			fills := flexFills(t, ".f{display:flex;width:200pt;"+testCase.decl+"}"+
				".a{width:40pt;height:20pt;background:red}.b{width:40pt;height:20pt;background:lime}", flexItems2)
			if lime := flexByColor(t, fills, flexLime()); !flexNear(lime.X, testCase.x) {
				t.Errorf("%s lime x %g, want %g", testCase.name, lime.X, testCase.x)
			}
		})
	}

	// row-gap: two 60pt items wrap to two 20pt lines in 100pt.
	for _, testCase := range []struct {
		name string
		decl string
		top  float64
	}{
		{"control", "", 20},
		{"row-gap 10", "row-gap:10pt", 30},
		{"gap single 10", "gap:10pt", 30},
		{"gap two values row 10", "gap:10pt 30pt", 30},
		{"gap then row-gap", "gap:5pt;row-gap:15pt", 35},
		{"row-gap then gap", "row-gap:15pt;gap:5pt", 25},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			fills := flexFills(t, ".f{display:flex;flex-wrap:wrap;width:100pt;"+testCase.decl+"}"+
				".a{width:60pt;height:20pt;background:red}.b{width:60pt;height:20pt;background:lime}", flexItems2)
			if lime := flexByColor(t, fills, flexLime()); !flexNear(flexTop(lime), testCase.top) {
				t.Errorf("%s lime top %g, want %g", testCase.name, flexTop(lime), testCase.top)
			}
		})
	}

	// In a column container row-gap is the main-axis gap between items.
	fills := flexFills(t, ".f{display:flex;flex-direction:column;width:200pt;row-gap:10pt}"+
		".a{width:40pt;height:20pt;background:red}.b{width:40pt;height:20pt;background:lime}", flexItems2)

	if lime := flexByColor(t, fills, flexLime()); !flexNear(flexTop(lime), 30) {
		t.Errorf("column row-gap lime top %g, want 30", flexTop(lime))
	}
}

func TestPrintFlexPlaceContent(t *testing.T) {
	t.Parallel()

	// Two 60pt items on one wrapped line in a 200x100pt container: 80pt free
	// on the main axis, 80pt free on the cross axis.
	const itemRules = ".a{width:60pt;height:20pt;background:red}.b{width:60pt;height:20pt;background:lime}"

	for _, testCase := range []struct {
		name         string
		decl         string
		redX, redTop float64
	}{
		{"longhands control", "align-content:flex-start;justify-content:flex-start", 0, 0},
		{"place-content center flex-end", "place-content:center flex-end", 80, 40},
		{"place-content center", "place-content:center", 40, 40},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rules := ".f{display:flex;flex-wrap:wrap;width:200pt;height:100pt;" + testCase.decl + "}" + itemRules
			fills := flexFills(t, rules, flexItems2)
			red := flexByColor(t, fills, flexRed())

			if !flexNear(red.X, testCase.redX) || !flexNear(flexTop(red), testCase.redTop) {
				t.Errorf("%s red x/top %g/%g, want %g/%g", testCase.name, red.X, flexTop(red), testCase.redX, testCase.redTop)
			}
		})
	}
}

func TestPrintFlexPlaceItems(t *testing.T) {
	t.Parallel()

	// Flex half: place-items sets align-items (vertical here). justify-items
	// has no flex consumer, so x stays at main-start.
	fills := flexFills(t, ".f{display:flex;width:200pt;height:100pt;place-items:center}"+
		".a{width:40pt;height:20pt;background:red}.b{width:40pt;height:20pt;background:lime}", flexItems2)

	if red := flexByColor(t, fills, flexRed()); !flexNear(flexTop(red), 40) || !flexNear(red.X, 0) {
		t.Errorf("flex place-items:center red %+v, want top40 x0", red)
	}

	// Grid half: place-items:center flex-end centers in the block axis and
	// ends in the inline axis of a 200x100pt cell.
	fills = flexFills(t, ".f{display:grid;grid-template-columns:200pt;grid-template-rows:100pt;width:200pt;height:100p"+
		"t;place-items:center flex-end}"+
		".a{width:40pt;height:20pt;background:red}", `<div class="f"><i class="a"></i></div>`)

	if red := flexByColor(t, fills, flexRed()); !flexNear(red.X, 160) || !flexNear(flexTop(red), 40) {
		t.Errorf("grid place-items red %+v, want x160 top40", red)
	}
}

func TestPrintFlexPlaceSelf(t *testing.T) {
	t.Parallel()

	// Flex half: place-self sets align-self on the item.
	fills := flexFills(t, ".f{display:flex;width:200pt;height:100pt;align-items:flex-start}"+
		".a{width:40pt;height:20pt;background:red;place-self:center}.b{width:40pt;height:20pt;background:lime}", flexItems2)

	if red := flexByColor(t, fills, flexRed()); !flexNear(flexTop(red), 40) || !flexNear(red.X, 0) {
		t.Errorf("flex place-self:center red %+v, want top40 x0", red)
	}

	// Grid half: place-self:center flex-end ends the item inline.
	fills = flexFills(t, ".f{display:grid;grid-template-columns:200pt;width:200pt}"+
		".a{width:40pt;height:20pt;background:red;place-self:center flex-end}", `<div class="f"><i class="a"></i></div>`)

	if red := flexByColor(t, fills, flexRed()); !flexNear(red.X, 160) {
		t.Errorf("grid place-self red x %g, want 160", red.X)
	}
}

// TestPrintFlexMalformed asserts CSS error recovery: a bad later value
// leaves the earlier valid winner in force. Every case here currently
// fails because validCascadeValue in style_cascade.go has no flex/gap
// cases, so the bogus declaration wins the cascade and the setter drops
// it, leaving the initial value. See the report for the proposed gate.
// flexMalformedCase is one malformed-flex row.
type flexMalformedCase struct {
	name  string
	rules string
	body  string
	check func(t *testing.T, fills []pdf.FillRect)
}

// flexMalformedCases returns the full malformed-flex table.
func flexMalformedCases() []flexMalformedCase {
	return append(flexMalformedCasesA(), flexMalformedCasesB()...)
}

// flexMalformedCasesA returns the first malformed-flex rows.
func flexMalformedCasesA() []flexMalformedCase {
	return append(flexMalformedCasesA1(), flexMalformedCasesA2()...)
}

// flexMalformedCasesA1 returns the justify/align malformed rows.
func flexMalformedCasesA1() []flexMalformedCase {
	return []flexMalformedCase{
		{
			"justify-content bogus keeps center",
			".f{display:flex;width:200pt;justify-content:center;justify-content:bogus}" + flexItemRules,
			flexItems3,
			func(t *testing.T, fills []pdf.FillRect) {
				t.Helper()

				if red := flexByColor(t, fills, flexRed()); !flexNear(red.X, 40) {
					t.Errorf("red x %g, want 40", red.X)
				}
			},
		},
		{
			"align-items bogus keeps center",
			".f{display:flex;width:200pt;height:100pt;align-items:center;align-items:bogus}" + flexItemRules,
			flexItems3,
			func(t *testing.T, fills []pdf.FillRect) {
				t.Helper()

				if red := flexByColor(t, fills, flexRed()); !flexNear(flexTop(red), 40) {
					t.Errorf("red top %g, want 40", flexTop(red))
				}
			},
		},
	}
}

// flexMalformedCasesA2 returns the grow/gap malformed rows.
func flexMalformedCasesA2() []flexMalformedCase {
	return []flexMalformedCase{
		{
			"flex-grow bogus keeps 1",
			".f{display:flex;width:200pt}.a{width:50pt;height:20pt;background:red;flex-grow:1;flex-grow:bogus}" +
				".b{width:50pt;height:20pt;background:lime}",
			flexItems2,
			func(t *testing.T, fills []pdf.FillRect) {
				t.Helper()

				if red := flexByColor(t, fills, flexRed()); !flexNear(red.W, 150) {
					t.Errorf("red w %g, want 150", red.W)
				}
			},
		},
		{
			"gap bogus keeps 10",
			".f{display:flex;width:200pt;gap:10pt;gap:bogus}.a{width:40pt;height:20pt;background:red}" +
				".b{width:40pt;height:20pt;background:lime}",
			flexItems2,
			func(t *testing.T, fills []pdf.FillRect) {
				t.Helper()

				if lime := flexByColor(t, fills, flexLime()); !flexNear(lime.X, 50) {
					t.Errorf("lime x %g, want 50", lime.X)
				}
			},
		},
		{
			"column-gap negative keeps 10",
			".f{display:flex;width:200pt;column-gap:10pt;column-gap:-5pt}.a{width:40pt;height:20pt;background:red}" +
				".b{width:40pt;height:20pt;background:lime}",
			flexItems2,
			func(t *testing.T, fills []pdf.FillRect) {
				t.Helper()

				if lime := flexByColor(t, fills, flexLime()); !flexNear(lime.X, 50) {
					t.Errorf("lime x %g, want 50", lime.X)
				}
			},
		},
	}
}

// flexMalformedCasesB returns the remaining malformed-flex rows.
func flexMalformedCasesB() []flexMalformedCase {
	return []flexMalformedCase{
		{
			"flex-flow bogus keeps column",
			".f{display:flex;width:200pt;flex-flow:column;flex-flow:bogus}" + flexItemRules,
			flexItems3,
			func(t *testing.T, fills []pdf.FillRect) {
				t.Helper()

				if lime := flexByColor(t, fills, flexLime()); !flexNear(flexTop(lime), 20) {
					t.Errorf("lime top %g, want 20", flexTop(lime))
				}
			},
		},
		{
			"order bogus keeps -1",
			".f{display:flex;width:200pt}" + flexItemRules + ".b{order:-1;order:bogus}",
			flexItems2,
			func(t *testing.T, fills []pdf.FillRect) {
				t.Helper()

				if lime := flexByColor(t, fills, flexLime()); !flexNear(lime.X, 0) {
					t.Errorf("lime x %g, want 0", lime.X)
				}
			},
		},
	}
}

func TestPrintFlexMalformed(t *testing.T) {
	t.Parallel()

	for _, testCase := range flexMalformedCases() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			testCase.check(t, flexFills(t, testCase.rules, testCase.body))
		})
	}
}

// TestPrintFlexLineCount caps wrapped lines: flex-shrink:0 keeps the 60pt
// widths, so capped items overflow the 100pt container on the last allowed
// line instead of wrapping. Values are x and top offset per item.
func TestPrintFlexLineCount(t *testing.T) {
	t.Parallel()

	const items = ".a{width:60pt;height:20pt;flex-shrink:0;background:red}" +
		".b{width:60pt;height:20pt;flex-shrink:0;background:lime}.c{width:60pt;height:20pt;flex-shrink:0;background:blue}"

	for _, testCase := range []struct {
		name           string
		decl           string
		redX, redTop   float64
		limeX, limeTop float64
		blueX, blueTop float64
	}{
		{"no cap control", "", 0, 0, 0, 20, 0, 40},
		{"cap 1 keeps one line", "flex-line-count:1", 0, 0, 60, 0, 120, 0},
		{"cap 2 keeps two lines", "flex-line-count:2", 0, 0, 0, 20, 60, 20},
		{"bogus keeps cap 1", "flex-line-count:1;flex-line-count:bogus", 0, 0, 60, 0, 120, 0},
		{"zero keeps cap 2", "flex-line-count:2;flex-line-count:0", 0, 0, 0, 20, 60, 20},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			fills := flexFills(t, ".f{display:flex;flex-wrap:wrap;width:100pt;"+testCase.decl+"}"+items, flexItems3)
			red := flexByColor(t, fills, flexRed())
			lime := flexByColor(t, fills, flexLime())
			blue := flexByColor(t, fills, flexBlue())

			if !flexNear(red.X, testCase.redX) || !flexNear(flexTop(red), testCase.redTop) ||
				!flexNear(lime.X, testCase.limeX) || !flexNear(flexTop(lime), testCase.limeTop) ||
				!flexNear(blue.X, testCase.blueX) || !flexNear(flexTop(blue), testCase.blueTop) {
				t.Errorf("%s red x/top %g/%g lime %g/%g blue %g/%g, want %g/%g %g/%g %g/%g",
					testCase.name, red.X, flexTop(red), lime.X, flexTop(lime), blue.X, flexTop(blue),
					testCase.redX, testCase.redTop, testCase.limeX, testCase.limeTop, testCase.blueX, testCase.blueTop)
			}
		})
	}
}
