package convert

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 99.5 floats and exclusions. Shared geometry: a 240pt container at the
// page top-left, a transparent-ish 80pt square float, and numbered words so
// each wrapped line can be located. Line starts are grouped by baseline Y;
// for a left float the first line start is the intrusion edge at that line.
func shapeFloatWords(count int) string {
	var b strings.Builder

	for i := 1; i <= count; i++ {
		fmt.Fprintf(&b, "%02d word ", i)
	}

	return b.String()
}

type shapeLine struct {
	y     float64
	x     float64
	count int
	text  string
}

func shapeFloatLines(ops *pdf.PageOps, needle string) []shapeLine {
	var runs []pdf.TextRun

	for _, run := range ops.Texts {
		if strings.Contains(run.Text, needle) {
			runs = append(runs, run)
		}
	}

	sort.Slice(runs, func(i, j int) bool { return runs[i].Y > runs[j].Y })

	var lines []shapeLine

	for _, run := range runs {
		if n := len(lines); n > 0 && math.Abs(lines[n-1].y-run.Y) < 1 {
			lines[n-1].count++
			lines[n-1].text += " " + run.Text

			if run.X < lines[n-1].x {
				lines[n-1].x = run.X
			}

			continue
		}

		lines = append(lines, shapeLine{y: run.Y, x: run.X, count: 1, text: run.Text})
	}

	return lines
}

func shapeFloatTextY(t *testing.T, ops *pdf.PageOps, needle string) float64 {
	t.Helper()

	for _, run := range ops.Texts {
		if strings.Contains(run.Text, needle) {
			return run.Y
		}
	}

	t.Fatalf("text %q not found in %v", needle, ops.Texts)

	return 0
}

func shapeFloatFill(t *testing.T, ops *pdf.PageOps, height float64) pdf.FillRect {
	t.Helper()

	for _, fill := range ops.Fills {
		if math.Abs(fill.H-height) < 0.01 {
			return fill
		}
	}

	t.Fatalf("no fill of height %v in %v", height, ops.Fills)

	return pdf.FillRect{}
}

const shapeFloatBase = "main{width:240pt}" +
	".f{float:%s;width:80pt;height:80pt;background:red;%s}" +
	"p{margin:0;font-size:10pt;line-height:12pt}"

func shapeFloatWrapOps(t *testing.T, shapeDecl string) *pdf.PageOps {
	t.Helper()

	rules := fmt.Sprintf(shapeFloatBase, "left", shapeDecl)
	body := `<main><div class="f"></div><p>` + shapeFloatWords(60) + `</p></main>`

	return printBoxOps(t, rules, body, true)
}

// 99.5.1 clear: left and both drop below a left float, right and none do not.
func TestPrintShapeFloatClear(t *testing.T) {
	t.Parallel()

	body := `<main><div class="f"></div><p>MARKBELOW</p></main>`

	yFor := func(clearDecl string) float64 {
		rules := fmt.Sprintf(shapeFloatBase, "left", "") + "#c{clear:" + clearDecl + "}"
		bodyC := strings.ReplaceAll(body, "<p>", `<p id="c">`)

		return shapeFloatTextY(t, printBoxOps(t, rules, bodyC, true), "MARKBELOW")
	}

	noneY := yFor("none")
	leftY := yFor("left")
	rightY := yFor("right")
	bothY := yFor("both")

	// PDF Y grows upward: a cleared line sits about one float height lower.
	if drop := noneY - leftY; drop < 70 || drop > 90 {
		t.Errorf("clear:left drop = %.2f, want ~80", drop)
	}

	if math.Abs(noneY-bothY-(noneY-leftY)) > 0.01 {
		t.Errorf("clear:both %v differs from clear:left %v (none %v)", bothY, leftY, noneY)
	}

	if math.Abs(rightY-noneY) > 0.01 {
		t.Errorf("clear:right %v should match clear:none %v for a left float", rightY, noneY)
	}

	// Malformed later declaration preserves the earlier winner.
	if bogusY := yFor("left;clear:bogus"); math.Abs(bogusY-leftY) > 0.01 {
		t.Errorf("clear:left;clear:bogus = %v, want preserved %v", bogusY, leftY)
	}
}

// 99.5.2 float: left pins to the left content edge, right to the right edge,
// and none keeps the box in flow above the text.
func TestPrintShapeFloatSide(t *testing.T) {
	t.Parallel()

	body := `<main><div class="f"></div><p>MARKBELOW</p></main>`

	opsFor := func(side string) *pdf.PageOps {
		rules := fmt.Sprintf(shapeFloatBase, side, "")

		return printBoxOps(t, rules, body, true)
	}

	leftFill := shapeFloatFill(t, opsFor("left"), 80)
	rightFill := shapeFloatFill(t, opsFor("right"), 80)
	noneFill := shapeFloatFill(t, opsFor("none"), 80)

	if math.Abs(leftFill.X) > 0.01 {
		t.Errorf("float:left fill x = %v, want 0", leftFill.X)
	}

	if math.Abs(rightFill.X+rightFill.W-240) > 0.01 {
		t.Errorf("float:right fill right edge = %v, want 240", rightFill.X+rightFill.W)
	}

	// The .f rule fixes width:80pt, so in flow the box keeps 80pt at x=0
	// and pushes the following text below it instead of beside it.
	if math.Abs(noneFill.X) > 0.01 || math.Abs(noneFill.W-80) > 0.01 {
		t.Errorf("float:none fill = %+v, want 80pt-wide in-flow box at x=0", noneFill)
	}

	noneY := shapeFloatTextY(t, opsFor("none"), "MARKBELOW")
	leftY := shapeFloatTextY(t, opsFor("left"), "MARKBELOW")

	if drop := leftY - noneY; drop < 70 || drop > 90 {
		t.Errorf("in-flow text drop under float:none = %.2f, want ~80 (left %v none %v)", drop, leftY, noneY)
	}

	// Malformed float keyword preserves the earlier side: the following
	// text stays beside the float (left) instead of dropping below it.
	bogus := printBoxOps(t, fmt.Sprintf(shapeFloatBase, "left;float:bogus", ""), body, true)

	if bogusY := shapeFloatTextY(t, bogus, "MARKBELOW"); math.Abs(bogusY-leftY) > 0.01 {
		t.Errorf("float:left;float:bogus text y = %v, want preserved beside-float %v", bogusY, leftY)
	}
}

// 99.5.4 float-offset: length and percent nudge along the block axis;
// negative values nudge up; malformed preserves the earlier offset.
func TestPrintShapeFloatOffset(t *testing.T) {
	t.Parallel()

	const rules = "main{width:240pt}.f{float:left;width:36pt;height:40pt;background:red;%s}"

	fillFor := func(decl string) pdf.FillRect {
		ops := printBoxOps(t, fmt.Sprintf(rules, decl), `<main><div class="f"></div></main>`, true)

		return shapeFloatFill(t, ops, 40)
	}

	base := fillFor("")

	if got := fillFor("float-offset:12pt"); math.Abs(base.Y-got.Y-12) > 0.01 {
		t.Errorf("float-offset:12pt fill y = %v, want %v (12 below base %v)", got.Y, base.Y-12, base.Y)
	}

	if got := fillFor("float-offset:50%"); math.Abs(base.Y-got.Y-20) > 0.01 {
		t.Errorf("float-offset:50%% of 40pt fill y = %v, want %v", got.Y, base.Y-20)
	}

	if got := fillFor("float-offset:-6pt"); math.Abs(got.Y-base.Y-6) > 0.01 {
		t.Errorf("float-offset:-6pt fill y = %v, want %v", got.Y, base.Y+6)
	}

	if got := fillFor("float-offset:12pt;float-offset:bogus"); got != fillFor("float-offset:12pt") {
		t.Errorf("malformed float-offset changed fill to %+v", got)
	}

	if got := fillFor("float-offset:12pt"); math.Abs(got.X-base.X) > 0.01 {
		t.Errorf("float-offset moved x: base %+v got %+v", base, got)
	}
}

// 99.5.5 float-reference: page pins a right float to the page edge, inline
// (and region, and column outside multicol) keep the nested container edge.
func TestPrintShapeFloatReference(t *testing.T) {
	t.Parallel()

	const rules = "main{width:240pt;margin-left:60pt}" +
		".f{float:right;width:40pt;height:20pt;background:red;float-reference:%s}"

	fillFor := func(ref string) pdf.FillRect {
		ops := printBoxOps(t, fmt.Sprintf(rules, ref), `<main><div class="f"></div></main>`, true)

		return shapeFloatFill(t, ops, 20)
	}

	inline := fillFor("inline")

	if math.Abs(inline.X+inline.W-300) > 0.01 {
		t.Errorf("float-reference:inline right edge = %v, want 300 (60+240)", inline.X+inline.W)
	}

	page := fillFor("page")

	if math.Abs(page.X+page.W-595.28) > 0.01 {
		t.Errorf("float-reference:page right edge = %v, want 595.28", page.X+page.W)
	}

	if got := fillFor("region"); math.Abs(got.X-inline.X) > 0.01 {
		t.Errorf("float-reference:region x = %v, want inline x %v", got.X, inline.X)
	}

	if got := fillFor("column"); math.Abs(got.X-inline.X) > 0.01 {
		t.Errorf("float-reference:column (no multicol) x = %v, want inline x %v", got.X, inline.X)
	}

	if got := fillFor("page;float-reference:bogus"); got != page {
		t.Errorf("malformed float-reference changed fill to %+v, want page %+v", got, page)
	}
}

// 99.5.9 shape-outside: none keeps the rectangle; circle narrows the top and
// bottom chords; a polygon triangle widens the usable line downward.
func TestPrintShapeFloatOutside(t *testing.T) {
	t.Parallel()

	rectLines := shapeFloatLines(shapeFloatWrapOps(t, ""), "word")
	if len(rectLines) < 5 {
		t.Fatalf("rect control lines = %d", len(rectLines))
	}

	rectFirst, rectLow := rectLines[0].x, rectLines[5].x

	if math.Abs(rectFirst-80) > 1 || math.Abs(rectLow-80) > 1 {
		t.Fatalf("rect control starts = %v / %v, want ~80/80", rectFirst, rectLow)
	}

	circleLines := shapeFloatLines(shapeFloatWrapOps(t, "shape-outside:circle(50%);"), "word")
	if len(circleLines) < 6 {
		t.Fatalf("circle lines = %d", len(circleLines))
	}

	if circleLines[3].x <= circleLines[0].x+10 {
		t.Errorf("circle mid start %v should exceed top start %v by >10", circleLines[3].x, circleLines[0].x)
	}

	triangleDecl := "shape-outside:polygon(0 0, 100% 0, 0 100%);"
	triangleLines := shapeFloatLines(shapeFloatWrapOps(t, triangleDecl), "word")
	if len(triangleLines) < 6 {
		t.Fatalf("triangle lines = %d", len(triangleLines))
	}

	if triangleLines[0].x < 55 {
		t.Errorf("triangle top start %v, want >55 (hypotenuse near full width)", triangleLines[0].x)
	}

	if triangleLines[5].x > 40 {
		t.Errorf("triangle low start %v, want <40 (hypotenuse narrows)", triangleLines[5].x)
	}

	if math.Abs(triangleLines[5].x-rectLow) < 30 {
		t.Errorf("triangle low start %v should differ from rect %v by >30", triangleLines[5].x, rectLow)
	}

	// Malformed polygon (two points) preserves the earlier triangle.
	brokenLines := shapeFloatLines(shapeFloatWrapOps(t,
		triangleDecl+"shape-outside:polygon(0 0, 100% 0);"), "word")
	if len(brokenLines) < 6 || math.Abs(brokenLines[5].x-triangleLines[5].x) > 0.01 {
		t.Errorf("malformed polygon changed low start: %v vs %v", brokenLines, triangleLines)
	}

	// Right float with the mirrored triangle: the hypotenuse is its left
	// edge, so the top line is full width and lower lines narrow.
	rightShape := "shape-outside:polygon(100% 0, 100% 100%, 0 100%);"
	rightRules := fmt.Sprintf(shapeFloatBase, "right", rightShape)
	rightLines := shapeFloatLines(printBoxOps(t, rightRules,
		`<main><div class="f"></div><p>`+shapeFloatWords(60)+`</p></main>`, true), "word")
	if len(rightLines) < 6 {
		t.Fatalf("right triangle lines = %d", len(rightLines))
	}

	topWords := len(strings.Fields(rightLines[0].text))
	lowWords := len(strings.Fields(rightLines[5].text))

	if topWords <= lowWords {
		t.Errorf("right triangle top line holds %d words (%q), low line %d (%q); top should hold more",
			topWords, rightLines[0].text, lowWords, rightLines[5].text)
	}
}

// 99.5.8 shape-margin: grows the circle exclusion; a percentage grows it by
// the reference diagonal; negative and malformed values preserve the earlier.
func TestPrintShapeFloatMargin(t *testing.T) {
	t.Parallel()

	midX := func(decl string) float64 {
		lines := shapeFloatLines(shapeFloatWrapOps(t, "shape-outside:circle(50%);"+decl), "word")
		if len(lines) < 4 {
			t.Fatalf("%s: lines %d", decl, len(lines))
		}

		return lines[3].x
	}

	base := midX("")

	if grown := midX("shape-margin:10pt;"); grown < base+5 {
		t.Errorf("shape-margin:10pt mid start %v, want > base %v +5", grown, base)
	}

	if grown := midX("shape-margin:10%;"); grown < base+3 {
		t.Errorf("shape-margin:10%% mid start %v, want > base %v +3", grown, base)
	}

	if kept := midX("shape-margin:10pt;shape-margin:-4pt;"); math.Abs(kept-midX("shape-margin:10pt;")) > 0.01 {
		t.Errorf("negative shape-margin changed mid start to %v", kept)
	}

	if kept := midX("shape-margin:10pt;shape-margin:bogus;"); math.Abs(kept-midX("shape-margin:10pt;")) > 0.01 {
		t.Errorf("malformed shape-margin changed mid start to %v", kept)
	}
}
