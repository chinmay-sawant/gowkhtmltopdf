package convert

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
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

	lines := make([]shapeLine, 0, len(runs))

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

func shapeFloatTextY(t *testing.T, ops *pdf.PageOps) float64 {
	t.Helper()

	const needle = "MARKBELOW"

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

		return shapeFloatTextY(t, printBoxOps(t, rules, bodyC, true))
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

	noneY := shapeFloatTextY(t, opsFor("none"))
	leftY := shapeFloatTextY(t, opsFor("left"))

	if drop := leftY - noneY; drop < 70 || drop > 90 {
		t.Errorf("in-flow text drop under float:none = %.2f, want ~80 (left %v none %v)", drop, leftY, noneY)
	}

	// Malformed float keyword preserves the earlier side: the following
	// text stays beside the float (left) instead of dropping below it.
	bogus := printBoxOps(t, fmt.Sprintf(shapeFloatBase, "left;float:bogus", ""), body, true)

	if bogusY := shapeFloatTextY(t, bogus); math.Abs(bogusY-leftY) > 0.01 {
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

	shapeFloatCheckTriangle(t, rectLow)
	shapeFloatCheckRightTriangle(t)
}

// shapeFloatCheckTriangle pins the left-float triangle exclusion
// and the malformed-polygon preservation against the rect control.
func shapeFloatCheckTriangle(t *testing.T, rectLow float64) {
	t.Helper()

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
}

// shapeFloatCheckRightTriangle pins the right-float mirrored
// triangle: the top line is full width and lower lines narrow.
func shapeFloatCheckRightTriangle(t *testing.T) {
	t.Helper()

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

// 99.5.3 float-defer: in a three-column box (320pt wide, 10pt gap, so
// 100pt columns), defer 1 moves the float one column (110pt) right,
// `last` and an overshoot count pin it to the third column, none and
// malformed values leave it in the first. Upstream:
// float_defer.go deferFloatsToColumns.
func TestPrintShapeFloatDefer(t *testing.T) {
	t.Parallel()

	const rules = "main{width:320pt;column-count:3;column-gap:10pt}" +
		".f{float:left;width:20pt;height:20pt;background:red;%s}" +
		"p{margin:0;font-size:10pt;line-height:12pt}"

	fillFor := func(decl string) pdf.FillRect {
		ops := printBoxOps(t, fmt.Sprintf(rules, decl),
			`<main><div class="f"></div><p>one two three four five six</p></main>`, true)

		return shapeFloatFill(t, ops, 20)
	}

	base := fillFor("")

	if math.Abs(base.X) > 1 {
		t.Fatalf("float-defer control fill x = %v, want ~0", base.X)
	}

	for decl, want := range map[string]float64{
		"float-defer:none": 0, "float-defer:1": 110, "float-defer:last": 220, "float-defer:5": 220,
	} {
		if got := fillFor(decl); math.Abs(got.X-base.X-want) > 1 {
			t.Errorf("%s fill x = %v, want base %v + %v", decl, got.X, base.X, want)
		}
	}

	if got := fillFor("float-defer:1;float-defer:bogus"); math.Abs(got.X-fillFor("float-defer:1").X) > 0.01 {
		t.Errorf("malformed float-defer changed fill x to %v", got.X)
	}
}

// shapeInsideFloatLines lays numbered words directly inside a
// definite-height 240x96pt box carrying decl, and groups them into
// lines (first entry is the top line).
func shapeInsideFloatLines(t *testing.T, decl string) []shapeLine {
	t.Helper()

	rules := "main{width:240pt;height:96pt;font-size:10pt;line-height:12pt;" + decl + "}"
	// 40 words: plain layout wraps to 6+ lines, and the zero-width
	// lines below a contour still fit on the single page.
	body := `<main>` + shapeFloatWords(40) + `</main>`

	lines := shapeFloatLines(printBoxOps(t, rules, body, true), "word")
	if len(lines) < 6 {
		t.Fatalf("%s: lines = %d, want >= 6", decl, len(lines))
	}

	return lines
}

// 99.5.7 shape-inside: an ellipse narrows the upper lines of the
// element's own content (middle lines stay full width), an inset
// rectangle indents every line; malformed shapes preserve the earlier
// contour. Upstream: shape_inside.go buildShapeInside.
func TestPrintShapeFloatInside(t *testing.T) {
	t.Parallel()

	control := shapeInsideFloatLines(t, "")

	if control[1].x > 5 {
		t.Fatalf("control second line start = %v, want ~0", control[1].x)
	}

	ellipse := shapeInsideFloatLines(t, "shape-inside:ellipse(50% 50%);")

	// Lines sample the ellipse at their top Y: the second line sits
	// about a third down the chord taper, the fifth near the center.
	if ellipse[1].x < control[1].x+8 {
		t.Errorf("ellipse second line start = %v, want > control %v +8 (chord narrows near the top)",
			ellipse[1].x, control[1].x)
	}

	if ellipse[4].x > 15 {
		t.Errorf("ellipse middle line start = %v, want <15 (full width at the center)", ellipse[4].x)
	}

	if ellipse[1].x < ellipse[4].x+8 {
		t.Errorf("ellipse taper weak: second %v vs middle %v", ellipse[1].x, ellipse[4].x)
	}

	inset := shapeInsideFloatLines(t, "shape-inside:inset(0 25%);")

	if inset[1].x < 50 || inset[4].x < 50 {
		t.Errorf("inset line starts = %v / %v, want both >50 (25%% of 240pt)", inset[1].x, inset[4].x)
	}

	kept := shapeInsideFloatLines(t, "shape-inside:ellipse(50% 50%);shape-inside:bogus(")
	if math.Abs(kept[1].x-ellipse[1].x) > 0.01 {
		t.Errorf("malformed shape-inside changed second start: %v vs %v", kept[1].x, ellipse[1].x)
	}

	keptPoly := shapeInsideFloatLines(t, "shape-inside:ellipse(50% 50%);shape-inside:polygon(0 0, 100% 0);")
	if math.Abs(keptPoly[1].x-ellipse[1].x) > 0.01 {
		t.Errorf("two-point polygon changed second start: %v vs %v", keptPoly[1].x, ellipse[1].x)
	}
}

// 99.5.10 shape-padding: shrinks the inside ellipse by the padding on
// every side (middle line starts ~padding in), 0 paints like no
// padding, percentages resolve against the reference diagonal, and
// padding alone (no shape-inside) does nothing. Upstream:
// style_shape_inside.go parseShapePadding + shrinkInsideShape.
func TestPrintShapeFloatPadding(t *testing.T) {
	t.Parallel()

	const ellipseDecl = "shape-inside:ellipse(50% 50%);"

	midX := func(decl string) float64 {
		return shapeInsideFloatLines(t, ellipseDecl+decl)[4].x
	}

	plain := midX("")
	zero := midX("shape-padding:0pt;")

	if math.Abs(zero-plain) > 0.01 {
		t.Errorf("shape-padding:0 middle start = %v, want plain %v", zero, plain)
	}

	if padded := midX("shape-padding:10pt;"); padded < plain+5 {
		t.Errorf("shape-padding:10pt middle start = %v, want > plain %v +5", padded, plain)
	}

	if percent := midX("shape-padding:5%;"); percent < plain+4 {
		t.Errorf("shape-padding:5%% middle start = %v, want > plain %v +4", percent, plain)
	}

	if kept := midX("shape-padding:10pt;shape-padding:-4pt;"); math.Abs(kept-midX("shape-padding:10pt;")) > 0.01 {
		t.Errorf("negative shape-padding changed middle start to %v", kept)
	}

	alone := shapeInsideFloatLines(t, "shape-padding:100pt;")
	control := shapeInsideFloatLines(t, "")

	if math.Abs(alone[1].x-control[1].x) > 0.01 || math.Abs(alone[4].x-control[4].x) > 0.01 {
		t.Errorf("shape-padding alone changed starts: %v/%v vs control %v/%v",
			alone[1].x, alone[4].x, control[1].x, control[4].x)
	}
}

// shapeMaskPNGBytes is a 20x20 RGBA mask: the left half is opaque,
// the right half has alpha 0.3 (77/255), mirroring the upstream
// shape-image threshold fixture.
func shapeMaskPNGBytes(t *testing.T) []byte {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, 20, 20))

	for y := range 20 {
		for x := range 20 {
			alpha := uint8(255)
			if x >= 10 {
				alpha = 77
			}

			img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 128, B: 0, A: alpha})
		}
	}

	var buf bytes.Buffer

	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

// 99.5.6 shape-image-threshold: a faint right half counts as shape at
// threshold 0% (text starts at the float's right edge, 80pt) and drops
// out at 50% (text starts at the opaque half's edge, 40pt); the bare
// number form 0.5 must match 50%. Upstream: shape_image.go
// buildShapeImageMask.
func TestPrintShapeFloatImageThreshold(t *testing.T) {
	t.Parallel()

	url := "data:image/png;base64," + base64.StdEncoding.EncodeToString(shapeMaskPNGBytes(t))

	firstX := func(decl string) float64 {
		rules := "main{width:240pt}" +
			".f{float:left;width:80pt;height:80pt;background:red;shape-outside:url(" + url + ");" + decl + "}" +
			"p{margin:0;font-size:10pt;line-height:12pt}"

		ops := printBoxOps(t, rules, `<main><div class="f"></div><p>Text beside the float</p></main>`, true)
		lines := shapeFloatLines(ops, "Text")

		if len(lines) == 0 {
			t.Fatalf("%s: no text lines in %v", decl, ops.Texts)
		}

		return lines[0].x
	}

	low := firstX("shape-image-threshold:0%;")
	high := firstX("shape-image-threshold:50%;")

	if low < 70 {
		t.Errorf("threshold 0%% first line start = %v, want >70 (full 80pt mask)", low)
	}

	if high > 55 {
		t.Errorf("threshold 50%% first line start = %v, want <55 (opaque half only)", high)
	}

	if low-high < 25 {
		t.Errorf("threshold gap = %v, want >25", low-high)
	}

	if bare := firstX("shape-image-threshold:0.5;"); math.Abs(bare-high) > 0.01 {
		t.Errorf("bare-number threshold 0.5 start = %v, want 50%% start %v", bare, high)
	}

	if kept := firstX("shape-image-threshold:50%;shape-image-threshold:red;"); math.Abs(kept-high) > 0.01 {
		t.Errorf("malformed shape-image-threshold changed start to %v, want %v", kept, high)
	}
}
