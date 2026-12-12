package convert

import (
	"math"
	"slices"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Page origin helpers: the A4 page is 841.89pt tall, a block at the top edge
// with body margin 0 puts its first 12pt baseline at 830.53.
const (
	containPageTop   = 841.89
	containFirstBase = 830.53
)

func containTexts(ops *pdf.PageOps) []string {
	out := make([]string, 0, len(ops.Texts))

	for _, run := range ops.Texts {
		out = append(out, run.Text)
	}

	return out
}

func containNear(a, b float64) bool { return math.Abs(a-b) < 0.01 }

// printContainCard lays out a red box holding a 60pt blue child, followed by
// a text line. rules style the box (div) and may add more selectors.
func printContainCard(t *testing.T, rules string) *pdf.PageOps {
	t.Helper()

	return printBoxOps(t, "div{background:red;width:100pt}p{background:blue;height:60pt;margin:0}"+rules,
		"<div><p>inner</p></div><aside>next</aside>", true)
}

func TestPrintContentVisibility(t *testing.T) {
	t.Parallel()

	const rules = "div{background:red;"

	for _, testCase := range []struct {
		decl   string
		texts  []string
		height float64
	}{
		{"content-visibility:visible", []string{"inner", "next"}, 26.4},
		{"content-visibility:auto", []string{"inner", "next"}, 26.4},
		{"content-visibility:hidden", []string{"next"}, 0},
		{"content-visibility:hidden;content-visibility:visible", []string{"inner", "next"}, 26.4},
		{"content-visibility:visible;content-visibility:hidden", []string{"next"}, 0},
		// A malformed value keeps the earlier valid one.
		{"content-visibility:hidden;content-visibility:bogus", []string{"next"}, 0},
		{"content-visibility:hidden;content-visibility:hidden auto", []string{"next"}, 0},
		{"content-visibility:hidden;contain-intrinsic-size:50pt", []string{"next"}, 50},
		{"content-visibility:visible;contain-intrinsic-size:50pt", []string{"inner", "next"}, 26.4},
	} {
		t.Run(testCase.decl, func(t *testing.T) {
			t.Parallel()

			ops := printBoxOps(t, rules+testCase.decl+"}",
				"<div><p>inner</p></div><aside>next</aside>", true)
			if !slices.Equal(containTexts(ops), testCase.texts) || len(ops.Fills) != 1 ||
				!containNear(ops.Fills[0].H, testCase.height) {
				t.Fatalf("texts %v fills %+v, want %v height %g", containTexts(ops), ops.Fills, testCase.texts, testCase.height)
			}

			next := ops.Texts[len(ops.Texts)-1]
			if testCase.height == 0 && !containNear(next.Y, containFirstBase) {
				t.Errorf("next at %g, want %g (hidden box takes no height)", next.Y, containFirstBase)
			}

			if testCase.height == 50 && !containNear(next.Y, containFirstBase-50) {
				t.Errorf("next at %g, want %g", next.Y, containFirstBase-50)
			}
		})
	}
}

func TestPrintContainIntrinsicBlock(t *testing.T) {
	t.Parallel()

	// An empty box with content-visibility:hidden takes its block size from
	// contain-intrinsic-*: the height axis, the block axis in horizontal text.
	const rules = "div{background:red;content-visibility:hidden;"

	for _, testCase := range []struct {
		decl   string
		height float64
	}{
		{"", 0},
		{"contain-intrinsic-size:50pt", 50},
		{"contain-intrinsic-size:60pt 30pt", 30},
		{"contain-intrinsic-size:auto 45pt", 45},
		{"contain-intrinsic-size:auto 60pt auto 35pt", 35},
		{"contain-intrinsic-height:25pt", 25},
		{"contain-intrinsic-height:auto 28pt", 28},
		{"contain-intrinsic-block-size:35pt", 35},
		{"contain-intrinsic-block-size:auto 36pt", 36},
		{"contain-intrinsic-inline-size:70pt", 0},
		{"contain-intrinsic-width:70pt", 0},
		// Physical longhands beat logical ones in either source order.
		{"contain-intrinsic-block-size:35pt;contain-intrinsic-height:25pt", 25},
		{"contain-intrinsic-height:25pt;contain-intrinsic-block-size:35pt", 25},
		// The shorthand and a later longhand compete per axis.
		{"contain-intrinsic-size:50pt;contain-intrinsic-height:20pt", 20},
		{"contain-intrinsic-height:20pt;contain-intrinsic-size:50pt", 50},
		{"contain-intrinsic-height:none", 0},
		{"contain-intrinsic-height:25pt;contain-intrinsic-height:none", 0},
		// Malformed values keep the earlier valid value.
		{"contain-intrinsic-height:25pt;contain-intrinsic-height:-5pt", 25},
		{"contain-intrinsic-height:25pt;contain-intrinsic-height:bogus", 25},
		{"contain-intrinsic-size:50pt;contain-intrinsic-size:1pt 2pt 3pt", 50},
		{"contain-intrinsic-size:50pt;contain-intrinsic-size:bogus", 50},
		{"contain-intrinsic-block-size:35pt;contain-intrinsic-block-size:1pt 2pt", 35},
	} {
		t.Run(testCase.decl, func(t *testing.T) {
			t.Parallel()

			ops := printBoxOps(t, rules+testCase.decl+"}", "<div></div><aside>next</aside>", true)
			if len(ops.Fills) != 1 || !containNear(ops.Fills[0].H, testCase.height) ||
				!containNear(ops.Texts[0].Y, containFirstBase-testCase.height) {
				t.Fatalf("fills %+v texts %+v, want height %g", ops.Fills, ops.Texts, testCase.height)
			}
		})
	}
}

func TestPrintContainIntrinsicInline(t *testing.T) {
	t.Parallel()

	// An inline-block shrink-wraps to contain-intrinsic-*: the width axis, the
	// inline axis in horizontal text. With no value it collapses to 1pt.
	const rules = "div{display:inline-block;background:red;content-visibility:hidden;"

	for _, testCase := range []struct {
		decl          string
		width, height float64
	}{
		{"", 1, 0},
		{"contain-intrinsic-size:60pt 40pt", 60, 40},
		{"contain-intrinsic-size:auto 60pt auto 40pt", 60, 40},
		{"contain-intrinsic-size:55pt", 55, 55},
		{"contain-intrinsic-width:70pt", 70, 0},
		{"contain-intrinsic-width:auto 71pt", 71, 0},
		{"contain-intrinsic-inline-size:80pt", 80, 0},
		{"contain-intrinsic-inline-size:auto 81pt", 81, 0},
		{"contain-intrinsic-block-size:35pt", 1, 35},
		{"contain-intrinsic-inline-size:80pt;contain-intrinsic-width:70pt", 70, 0},
		{"contain-intrinsic-width:70pt;contain-intrinsic-inline-size:80pt", 70, 0},
		{"contain-intrinsic-width:70pt;contain-intrinsic-width:-1pt", 70, 0},
		{"contain-intrinsic-width:70pt;contain-intrinsic-width:bogus", 70, 0},
		{"contain-intrinsic-inline-size:80pt;contain-intrinsic-inline-size:bogus", 80, 0},
		{"contain-intrinsic-size:60pt 40pt;contain-intrinsic-size:60pt 40pt 9pt", 60, 40},
	} {
		t.Run(testCase.decl, func(t *testing.T) {
			t.Parallel()

			ops := printBoxOps(t, rules+testCase.decl+"}", "<div></div>", true)
			if len(ops.Fills) != 1 || !containNear(ops.Fills[0].W, testCase.width) ||
				!containNear(ops.Fills[0].H, testCase.height) {
				t.Fatalf("fills %+v, want %gx%g", ops.Fills, testCase.width, testCase.height)
			}
		})
	}
}

func TestPrintContainSize(t *testing.T) {
	t.Parallel()

	// A 60pt blue child sits in a red box. Size containment sizes the box as
	// if empty, so the child paints past it and the next line moves up.
	for _, testCase := range []struct {
		decl    string
		boxH    float64
		blueH   float64
		nextGap float64
	}{
		{"", 60, 60, 60},
		{"contain:none", 60, 60, 60},
		{"contain:size", 0, 60, 0},
		{"contain:strict", 0, 60, 0},
		{"contain:size layout", 0, 60, 0},
		{"contain:layout size paint style", 0, 60, 0},
		{"contain:content", 60, 60, 60},
		{"contain:layout", 60, 60, 60},
		{"contain:paint", 60, 60, 60},
		{"contain:style", 60, 60, 60},
		{"contain:size;contain-intrinsic-height:30pt", 30, 60, 30},
		{"contain:size;contain-intrinsic-block-size:35pt", 35, 60, 35},
		{"contain:size;contain-intrinsic-size:20pt 40pt", 40, 60, 40},
		{"contain:size;contain-intrinsic-height:auto 22pt", 22, 60, 22},
		{"contain:none;contain-intrinsic-height:30pt", 60, 60, 60},
		// Malformed values keep the earlier valid one.
		{"contain:size;contain:bogus", 0, 60, 0},
		{"contain:size;contain:size size", 0, 60, 0},
		{"contain:size;contain:strict content", 0, 60, 0},
		{"contain:size;contain:", 0, 60, 0},
		{"contain:content;contain:bogus", 60, 60, 60},
	} {
		t.Run(testCase.decl, func(t *testing.T) {
			t.Parallel()

			ops := printContainCard(t, "div{"+testCase.decl+"}")
			if len(ops.Fills) != 2 || !containNear(ops.Fills[0].H, testCase.boxH) ||
				!containNear(ops.Fills[1].H, testCase.blueH) {
				t.Fatalf("fills %+v, want box %g child %g", ops.Fills, testCase.boxH, testCase.blueH)
			}

			if next := ops.Texts[len(ops.Texts)-1]; !containNear(next.Y, containFirstBase-testCase.nextGap) {
				t.Errorf("next at %g, want %g", next.Y, containFirstBase-testCase.nextGap)
			}
		})
	}
}

func TestPrintContainInlineSize(t *testing.T) {
	t.Parallel()

	// Inline-block width: contain:size ignores the text width and takes the
	// contain-intrinsic width; without it the text sets the width.
	for _, testCase := range []struct {
		decl          string
		width, height float64
	}{
		{"", 74.707, 14.4},
		{"contain:size;contain-intrinsic-size:50pt 30pt", 50, 30},
		{"contain:strict;contain-intrinsic-width:50pt;contain-intrinsic-height:30pt", 50, 30},
		{"contain:size;contain-intrinsic-inline-size:52pt;contain-intrinsic-block-size:31pt", 52, 31},
		{"contain:content;contain-intrinsic-size:50pt 30pt", 74.707, 14.4},
	} {
		t.Run(testCase.decl, func(t *testing.T) {
			t.Parallel()

			ops := printBoxOps(t, "div{display:inline-block;background:red;"+testCase.decl+"}",
				"<div>wide text here</div>", true)
			if len(ops.Fills) != 1 || math.Abs(ops.Fills[0].W-testCase.width) > 0.01 ||
				!containNear(ops.Fills[0].H, testCase.height) {
				t.Fatalf("fills %+v, want %gx%g", ops.Fills, testCase.width, testCase.height)
			}
		})
	}
}

func TestPrintContainPaint(t *testing.T) {
	t.Parallel()

	// max-height caps the box at 20pt while the blue child is 60pt tall.
	// Paint containment clips descendants to the box, as overflow:clip would.
	for _, testCase := range []struct {
		decl  string
		blueH float64
	}{
		{"", 60},
		{"overflow:hidden", 20},
		{"contain:paint", 20},
		{"contain:content", 20},
		{"contain:layout paint", 20},
		{"contain:paint;contain:bogus", 20},
		{"contain:none", 60},
		{"contain:layout", 60},
		{"contain:style", 60},
		{"contain:paint;contain:none", 60},
	} {
		t.Run(testCase.decl, func(t *testing.T) {
			t.Parallel()

			ops := printContainCard(t, "div{max-height:20pt;"+testCase.decl+"}")
			if len(ops.Fills) != 2 || !containNear(ops.Fills[0].H, 20) ||
				!containNear(ops.Fills[1].H, testCase.blueH) {
				t.Fatalf("fills %+v, want box 20 child %g", ops.Fills, testCase.blueH)
			}
		})
	}
}

func TestPrintContainLayout(t *testing.T) {
	t.Parallel()

	// A float child (60pt tall) does not stretch an ordinary box, but layout
	// containment gives the box its own formatting context so it encloses the
	// float and the next line clears it.
	floatRules := "p{float:left;width:30pt}"

	for _, testCase := range []struct {
		decl  string
		boxH  float64
		nextX float64
	}{
		{"", 0, 30},
		{"contain:layout", 60, 0},
		{"contain:content", 60, 0},
		{"contain:layout;contain:bogus", 60, 0},
		{"contain:style", 0, 30},
		{"contain:paint", 0, 30},
	} {
		t.Run("float "+testCase.decl, func(t *testing.T) {
			t.Parallel()

			ops := printBoxOps(t, "div{background:red;width:100pt;"+testCase.decl+"}"+
				floatRules+"p{background:blue;height:60pt;margin:0}",
				"<div><p></p></div><aside>next</aside>", true)
			next := ops.Texts[len(ops.Texts)-1]

			if !containNear(ops.Fills[0].H, testCase.boxH) || !containNear(next.X, testCase.nextX) {
				t.Fatalf("fills %+v next %+v, want box %g nextX %g", ops.Fills, next, testCase.boxH, testCase.nextX)
			}
		})
	}

	// Layout and paint containment make the box the containing block for
	// absolute descendants. The box sits 40pt right and 30pt down with 10pt
	// padding, so a contained child lands at left 40+5 and 30+3 below the
	// page top, whatever anchor an uncontained child falls back to.
	for _, testCase := range []struct {
		decl      string
		contained bool
	}{
		{"", false},
		{"contain:layout", true},
		{"contain:paint", true},
		{"contain:content", true},
		{"contain:strict", true},
		{"contain:style", false},
		{"contain:none", false},
		{"contain:layout;contain:bogus", true},
	} {
		t.Run("abs "+testCase.decl, func(t *testing.T) {
			t.Parallel()

			ops := printBoxOps(t, "div{background:red;margin:30pt 0 0 40pt;padding:10pt;width:100pt;height:10pt;"+
				testCase.decl+"}p{position:absolute;left:5pt;top:3pt;background:blue;height:6pt;width:30pt;margin:0}",
				"<div><p></p></div>", true)
			blue := ops.Fills[1]

			if testCase.contained && (!containNear(blue.X, 45) || !containNear(blue.Y, containPageTop-33-6)) {
				t.Fatalf("contained blue %+v, want x 45 y %g", blue, containPageTop-33-6)
			}

			if !testCase.contained && containNear(blue.X, 45) {
				t.Fatalf("uncontained blue %+v should not anchor at the box", blue)
			}
		})
	}
}

// cardQuery is a named container query. box200 and inlineBox open a 200pt wide
// rule, with and without an inline-size container type. Test cases append the
// rest of the declarations.
const (
	cardQuery  = "card (min-width:150pt)"
	box200     = ".c{width:200pt;"
	inlineBox  = box200 + "container-type:inline-size;"
	cardInline = box200 + "container:card / inline-size;"
)

func TestPrintContainerQueries(t *testing.T) {
	t.Parallel()

	const (
		red  = "red"
		blue = "blue"
	)

	for _, testCase := range []struct {
		name, rules, query, want string
	}{
		{"inline-size wide", ".c{width:200pt;container-type:inline-size}", "(min-width:150pt)", blue},
		{"inline-size narrow", ".c{width:100pt;container-type:inline-size}", "(min-width:150pt)", red},
		{"threshold equal", ".c{width:150pt;container-type:inline-size}", "(min-width:150pt)", blue},
		{"threshold below", ".c{width:149pt;container-type:inline-size}", "(min-width:150pt)", red},
		{"max-width", ".c{width:100pt;container-type:inline-size}", "(max-width:120pt)", blue},
		{"content box not border box", ".c{width:200pt;padding:20pt;container-type:inline-size}", "(min-width:210pt)", red},
		{"content box exact", ".c{width:200pt;padding:20pt;container-type:inline-size}", "(min-width:200pt)", blue},
		{"size type width", ".c{width:200pt;container-type:size}", "(min-width:150pt)", blue},
		{"normal is no container", ".c{width:200pt;container-type:normal}", "(min-width:150pt)", red},
		{"no type is no container", ".c{width:200pt}", "(min-width:150pt)", red},
		{"later type none wins", inlineBox + "container-type:normal}", "(min-width:150pt)", red},
		{"malformed type keeps earlier", inlineBox + "container-type:bogus}", "(min-width:150pt)", blue},
		{"malformed type alone", ".c{width:200pt;container-type:bogus}", "(min-width:150pt)", red},
		{"name matches", inlineBox + "container-name:card}", cardQuery, blue},
		{"name differs", inlineBox + "container-name:other}", cardQuery, red},
		{"name needs type", ".c{width:200pt;container-name:card}", cardQuery, red},
		{"name in list", inlineBox + "container-name:a card b}", cardQuery, blue},
		{"unnamed query uses named container", inlineBox + "container-name:card}", "(min-width:150pt)", blue},
		{"malformed name keeps earlier", inlineBox + "container-name:card;container-name:3bad}", cardQuery, blue},
		{"shorthand name and type", ".c{width:200pt;container:card / inline-size}", cardQuery, blue},
		{"shorthand narrow", ".c{width:100pt;container:card / inline-size}", cardQuery, red},
		{"shorthand other name", ".c{width:200pt;container:other / inline-size}", cardQuery, red},
		{"shorthand size", ".c{width:200pt;container:card / size}", cardQuery, blue},
		{"shorthand name only", ".c{width:200pt;container:card}", cardQuery, red},
		{"shorthand beats earlier longhand", inlineBox + "container:card}", cardQuery, red},
		{"longhand after shorthand", box200 + "container:card;container-type:inline-size}", cardQuery, blue},
		{"malformed shorthand keeps earlier", cardInline + "container:card / bogus}", cardQuery, blue},
		{"malformed shorthand name", cardInline + "container:9x / size}", cardQuery, blue},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ops := printBoxOps(t, testCase.rules+"p{background:red;height:10pt;margin:0}@container "+
				testCase.query+"{p{background:blue}}", "<div class=c><p></p></div>", true)
			colors := map[string][3]float64{red: {1, 0, 0}, blue: {0, 0, 1}}

			if len(ops.Fills) != 1 || ops.Fills[0].Color != colors[testCase.want] {
				t.Fatalf("fills %+v, want %s", ops.Fills, testCase.want)
			}
		})
	}
}

func TestPrintContainerNesting(t *testing.T) {
	t.Parallel()

	// A named query skips an inner container with another name and measures the
	// outer one: outer 300pt wide, inner 100pt wide.
	rules := ".o{width:300pt;container:outer / inline-size}.i{width:100pt;container:inner / inline-size}" +
		"p{background:red;height:10pt;margin:0}"

	body := "<div class=o><div class=i><p></p></div></div>"

	for _, testCase := range []struct {
		query string
		blue  bool
	}{
		{"outer (min-width:250pt)", true},
		{"inner (min-width:250pt)", false},
		{"inner (max-width:150pt)", true},
		{"(min-width:250pt)", false},
	} {
		ops := printBoxOps(t, rules+"@container "+testCase.query+"{p{background:blue}}", body, true)
		if len(ops.Fills) != 1 || (ops.Fills[0].Color == [3]float64{0, 0, 1}) != testCase.blue {
			t.Errorf("%s: fills %+v, want blue=%v", testCase.query, ops.Fills, testCase.blue)
		}
	}
}

// Height and block-size container queries answer against the container
// block size (P3: sizeContainer.blockSize measured in container.go
// contentBlockSize, and the gate calls MatchesWithSize). The container
// below is 200pt by 100pt content-box, so height queries answer against
// 100pt. An inline-size container has no block axis, so height queries
// never match it.
func TestPrintContainerSizeHeightQueries(t *testing.T) {
	t.Parallel()

	const (
		sizeBox   = ".c{width:200pt;height:100pt;container-type:size}"
		inlineBox = ".c{width:200pt;height:100pt;container-type:inline-size}"
	)

	for _, testCase := range []struct {
		name, rules, query string
		blue               bool
	}{
		{"size min-height met", sizeBox, "(min-height:80pt)", true},
		{"size min-height missed", sizeBox, "(min-height:120pt)", false},
		{"size min-block-size met", sizeBox, "(min-block-size:80pt)", true},
		{"size max-height met", sizeBox, "(max-height:120pt)", true},
		{"size max-height missed", sizeBox, "(max-height:80pt)", false},
		{"size height range", sizeBox, "(height > 80pt)", true},
		{"size flipped block-size range", sizeBox, "(80pt < block-size)", true},
		{"size width and height", sizeBox, "(min-width:150pt) and (min-height:80pt)", true},
		{"size width met height missed", sizeBox, "(min-width:150pt) and (min-height:120pt)", false},
		{"inline-size has no block axis", inlineBox, "(min-height:80pt)", false},
		{"malformed height query drops rule", sizeBox, "(min-height:bogus)", false},
		{"shorthand size height", ".c{width:200pt;height:100pt;container:card / size}", "card (min-height:80pt)", true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ops := printBoxOps(t, testCase.rules+"p{background:red;height:10pt;margin:0}@container "+
				testCase.query+"{p{background:blue}}", "<div class=c><p></p></div>", true)
			blue := [3]float64{0, 0, 1}

			if len(ops.Fills) != 1 || (ops.Fills[0].Color == blue) != testCase.blue {
				t.Fatalf("fills %+v, want blue=%v", ops.Fills, testCase.blue)
			}
		})
	}
}
