package convert

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Planar transform geometry (canvas space, y down from the page top-left).
// The parent has 8pt padding and transform:translate(20pt,10pt). The label
// border box sits at flow (8,8)..(48,28), a 40x20 box centered at (28,18).
// The percent-free 90 degree cases below rotate about that center, the
// top-left corner, or a padding/border inset content corner.
const planarPageH = 841.89

type planarBox struct{ x1, y1, x2, y2 float64 }

const (
	planarBase    = "width:40pt;height:20pt"
	planarBoxBase = "width:28pt;height:8pt;padding:4pt;border:2pt solid #000"
)

var planarLinkRect = regexp.MustCompile(`/Rect \[([-\d.]+) ([-\d.]+) ([-\d.]+) ([-\d.]+)\]`)

func planarRun(t *testing.T, base, decl string) (*pdf.PageOps, []byte) {
	t.Helper()

	rules := "#parent{padding:8pt;transform:translate(20pt,10pt)}" +
		"#lbl{display:block;background:red;font-size:10pt;" + base +
		";" + decl + "}" +
		"#sib{display:block;width:10pt;height:20pt;background:blue}"

	body := `<div id="parent"><div id="lbl"><a href="https://example.test/planar">LINK</a></div><div id="sib"></div></div>`
	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	data := runPDF(t, req)

	ops, err := pdf.ParsePageOps(data)
	if err != nil {
		t.Fatal(err)
	}

	if ops.Pages != 1 {
		t.Fatalf("pages = %d, want 1", ops.Pages)
	}

	return ops, data
}

func planarFill(t *testing.T, ops *pdf.PageOps, color [3]float64) pdf.FillRect {
	t.Helper()

	var found []pdf.FillRect

	for _, fill := range ops.Fills {
		if fill.Color == color {
			found = append(found, fill)
		}
	}

	if len(found) != 1 {
		t.Fatalf("fills of color %v: %v", color, ops.Fills)
	}

	return found[0]
}

func planarLinkBox(t *testing.T, data []byte) planarBox {
	t.Helper()

	match := planarLinkRect.FindSubmatch(data)
	if match == nil {
		t.Fatalf("no /Rect in PDF output")
	}

	vals := make([]float64, 4)

	for idx := range 4 {
		val, err := strconv.ParseFloat(string(match[idx+1]), 64)
		if err != nil {
			t.Fatalf("parse rect %q: %v", match[idx+1], err)
		}

		vals[idx] = val
	}

	// PDF rect is [llx lly urx ury] with y up; canvas y runs down.
	return planarBox{vals[0], planarPageH - vals[3], vals[2], planarPageH - vals[1]}
}

func (b planarBox) mapped(fn func(x, y float64) (float64, float64)) planarBox {
	pts := [4][2]float64{{b.x1, b.y1}, {b.x2, b.y1}, {b.x1, b.y2}, {b.x2, b.y2}}
	out := planarBox{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}

	for _, pt := range pts {
		x, y := fn(pt[0], pt[1])
		out.x1 = math.Min(out.x1, x)
		out.y1 = math.Min(out.y1, y)
		out.x2 = math.Max(out.x2, x)
		out.y2 = math.Max(out.y2, y)
	}

	return out
}

func (b planarBox) shifted(dx, dy float64) planarBox {
	return planarBox{b.x1 + dx, b.y1 + dy, b.x2 + dx, b.y2 + dy}
}

func planarPDF(b planarBox) pdf.FillRect {
	return pdf.FillRect{X: b.x1, Y: planarPageH - b.y2, W: b.x2 - b.x1, H: b.y2 - b.y1, Color: [3]float64{1, 0, 0}}
}

func samePlanarFill(got, want pdf.FillRect, tol float64) bool {
	return got.Page == want.Page && got.Color == want.Color &&
		math.Abs(got.X-want.X) <= tol && math.Abs(got.Y-want.Y) <= tol &&
		math.Abs(got.W-want.W) <= tol && math.Abs(got.H-want.H) <= tol
}

func samePlanarBox(got, want planarBox, tol float64) bool {
	return math.Abs(got.x1-want.x1) <= tol && math.Abs(got.y1-want.y1) <= tol &&
		math.Abs(got.x2-want.x2) <= tol && math.Abs(got.y2-want.y2) <= tol
}

// planarCheck runs the control (parent translate only) and the changed case,
// then asserts the painted label fill, the clickable link rectangle, and the
// unchanged flow sibling. mapFn maps a flow-space point through the child
// declaration; the parent translate is applied around it.
func planarCheck(t *testing.T, base, decl string, mapFn func(x, y float64) (float64, float64), sameAsControl bool) {
	t.Helper()

	ctlOps, ctlData := planarRun(t, base, "")
	ctlFill := planarFill(t, ctlOps, [3]float64{1, 0, 0})
	ctlSib := planarFill(t, ctlOps, [3]float64{0, 0, 1})
	ctlLink := planarLinkBox(t, ctlData)

	// Geometry guard: undoing the parent translate (20,10) on the control
	// fill gives the flow border box. Its top-left and width are fixed by
	// the fixture; the height comes from the control (the box variant's
	// content height is floored by the line box in this engine).
	ctlCanvas := planarBox{ctlFill.X, planarPageH - ctlFill.Y - ctlFill.H, ctlFill.X + ctlFill.W, planarPageH - ctlFill.Y}
	flowBox := ctlCanvas.shifted(-20, -10)

	if math.Abs(flowBox.x1-8) > 0.1 || math.Abs(flowBox.y1-8) > 0.1 || math.Abs(flowBox.x2-48) > 0.1 {
		t.Fatalf("control fill %+v gives flow box %+v, want x 8..48 at y 8 (geometry drift)", ctlFill, flowBox)
	}

	ops, data := planarRun(t, base, decl)
	fill := planarFill(t, ops, [3]float64{1, 0, 0})
	sib := planarFill(t, ops, [3]float64{0, 0, 1})
	link := planarLinkBox(t, data)

	wantFill := planarPDF(flowToChanged(flowBox, mapFn).shifted(20, 10))
	wantLink := flowToChanged(ctlLink.shifted(-20, -10), mapFn).shifted(20, 10)

	if !samePlanarFill(fill, wantFill, 0.1) {
		t.Errorf("%s: fill %+v, want %+v", decl, fill, wantFill)
	}

	if !samePlanarBox(link, wantLink, 0.6) {
		t.Errorf("%s: link rect %+v, want %+v (control link %+v)", decl, link, wantLink, ctlLink)
	}

	planarCheckSiblingSame(t, decl, sib, ctlSib, fill, ctlFill, sameAsControl)
}

// planarCheckSiblingSame pins the unchanged sibling and the
// same-as-control expectation for the label fill.
func planarCheckSiblingSame(
	t *testing.T, decl string, sib, ctlSib, fill, ctlFill pdf.FillRect, sameAsControl bool,
) {
	t.Helper()

	// Transforms do not affect flow: the sibling keeps its control place.
	if !samePlanarFill(sib, ctlSib, 0.1) {
		t.Errorf("%s: sibling moved to %+v, control %+v", decl, sib, ctlSib)
	}

	same := samePlanarFill(fill, ctlFill, 0.1)
	if sameAsControl && !same {
		t.Errorf("%s: fill %+v, want control %+v", decl, fill, ctlFill)
	}

	if !sameAsControl && same {
		t.Errorf("%s: fill unchanged from control %+v", decl, fill)
	}
}

func flowToChanged(b planarBox, mapFn func(x, y float64) (float64, float64)) planarBox {
	return b.mapped(mapFn)
}

func planarRot90About(ox, oy float64) func(x, y float64) (float64, float64) {
	return func(x, y float64) (float64, float64) {
		dx, dy := x-ox, y-oy

		return ox - dy, oy + dx
	}
}

func planarScaleAbout(sx float64) func(x, y float64) (float64, float64) {
	const cx, cy, sy = 28.0, 18.0, 2.0

	return func(x, y float64) (float64, float64) {
		return cx + sx*(x-cx), cy + sy*(y-cy)
	}
}

func planarTranslateBy(dx, dy float64) func(x, y float64) (float64, float64) {
	return func(x, y float64) (float64, float64) {
		return x + dx, y + dy
	}
}

func planarRot90Center() func(x, y float64) (float64, float64) {
	return planarRot90About(28, 18)
}

func planarRot90Origin() func(x, y float64) (float64, float64) {
	return planarRot90About(8, 8)
}

func planarRot90Inset() func(x, y float64) (float64, float64) {
	return planarRot90About(14, 14)
}

func planarText(t *testing.T, ops *pdf.PageOps) pdf.TextRun {
	t.Helper()

	for _, run := range ops.Texts {
		if strings.Contains(run.Text, "LINK") {
			return run
		}
	}

	t.Fatalf("LINK text missing in %v", ops.Texts)

	return pdf.TextRun{}
}

// 100.6.1 rotate: 90 degrees about the default center origin. The z-axis and
// turn spellings paint the same box as the bare angle.
func TestPrintPlanarTransformRotate(t *testing.T) {
	t.Parallel()

	for _, decl := range []string{"rotate:90deg", "rotate:z 90deg", "rotate:0.25turn"} {
		planarCheck(t, planarBase, decl, planarRot90Center(), false)
	}
}

// 100.6.2 scale: uniform doubling and per-axis scaling about the center.
func TestPrintPlanarTransformScale(t *testing.T) {
	t.Parallel()

	planarCheck(t, planarBase, "scale:2", planarScaleAbout(2), false)
	planarCheck(t, planarBase, "scale:1 2", planarScaleAbout(1), false)
}

// 100.6.6 translate: length and percentage forms. Percentages resolve
// against the label border box (50% of 40x20 is 20x10).
func TestPrintPlanarTransformTranslate(t *testing.T) {
	t.Parallel()

	planarCheck(t, planarBase, "translate:15pt 5pt", planarTranslateBy(15, 5), false)
	planarCheck(t, planarBase, "translate:50% 50%", planarTranslateBy(20, 10), false)

	ctlOps, _ := planarRun(t, planarBase, "")
	ops, _ := planarRun(t, planarBase, "translate:15pt 5pt")
	ctlText, gotText := planarText(t, ctlOps), planarText(t, ops)

	if dx := gotText.X - ctlText.X; math.Abs(dx-15) > 0.6 {
		t.Errorf("translate text dx = %g, want 15", dx)
	}

	if dy := gotText.Y - ctlText.Y; math.Abs(dy+5) > 0.6 {
		t.Errorf("translate text dy = %g, want -5 in PDF y-up space", dy)
	}
}

// 100.6.3 transform: a function list composes left to right, so
// translate then rotate shifts the rotated box by (10,5).
func TestPrintPlanarTransformList(t *testing.T) {
	t.Parallel()

	listMap := func(x, y float64) (float64, float64) {
		rx, ry := planarRot90Center()(x, y)

		return rx + 10, ry + 5
	}

	planarCheck(t, planarBase, "transform:translate(10pt,5pt) rotate(90deg)", listMap, false)
	planarCheck(t, planarBase, "transform:rotate(90deg)", planarRot90Center(), false)
	planarCheck(t, planarBase, "transform:none", planarTranslateBy(0, 0), true)
}

// 100.6.5 transform-origin: rotating about the top-left corner (0 0, also
// spelled left top) lands in a different place than the center default.
func TestPrintPlanarTransformOrigin(t *testing.T) {
	t.Parallel()

	planarCheck(t, planarBase, "transform:rotate(90deg);transform-origin:0 0", planarRot90Origin(), false)
	planarCheck(t, planarBase, "transform:rotate(90deg);transform-origin:left top", planarRot90Origin(), false)
	planarCheck(t, planarBase, "transform:rotate(90deg);transform-origin:50% 50%", planarRot90Center(), false)
}

// 100.6.4 transform-box: on a plain HTML box, border-box, fill-box,
// stroke-box, and view-box (no SVG viewport) all resolve the origin against
// the border box. Content-box insets the origin by border plus padding, so
// 0 0 sits at (14,14) instead of (8,8) and the rotated box lands elsewhere.
func TestPrintPlanarTransformBox(t *testing.T) {
	t.Parallel()

	const rot = "transform:rotate(90deg);transform-origin:0 0"

	for _, box := range []string{"border-box", "stroke-box", "view-box"} {
		planarCheck(t, planarBoxBase, "transform-box:"+box+";"+rot, planarRot90Origin(), false)
	}

	// A CSS layout box resolves content-box and fill-box to its content box.
	for _, box := range []string{"content-box", "fill-box"} {
		planarCheck(t, planarBoxBase, "transform-box:"+box+";"+rot, planarRot90Inset(), false)
	}

	planarCheck(t, planarBoxBase, rot, planarRot90Origin(), false)
}

// Malformed later declarations keep the earlier valid winner for every
// property in the family. A bogus value alone paints the control box, and a
// later valid value still wins over an earlier one.
func TestPrintPlanarTransformMalformed(t *testing.T) {
	t.Parallel()

	cases := []struct {
		base, decl string
		mapFn      func(x, y float64) (float64, float64)
		same       bool
	}{
		{planarBase, "rotate:90deg;rotate:bogus", planarRot90Center(), false},
		{planarBase, "scale:2;scale:wide", planarScaleAbout(2), false},
		{planarBase, "translate:15pt 5pt;translate:bogus", planarTranslateBy(15, 5), false},
		{planarBase, "transform:rotate(90deg);transform:rotate(bogus)", planarRot90Center(), false},
		{planarBase, "transform:rotate(90deg);transform-origin:0 0;transform-origin:bogus bogus", planarRot90Origin(), false},
		{planarBoxBase, "transform:rotate(90deg);transform-origin:0 0;transform-box:content-box;transform-box:bogus",
			planarRot90Inset(), false},
		{planarBase, "rotate:bogus", planarTranslateBy(0, 0), true},
		{planarBase, "transform:rotate(bogus)", planarTranslateBy(0, 0), true},
		{planarBase, "rotate:45deg;rotate:90deg", planarRot90Center(), false},
	}

	for _, testCase := range cases {
		planarCheck(t, testCase.base, testCase.decl, testCase.mapFn, testCase.same)
	}
}
