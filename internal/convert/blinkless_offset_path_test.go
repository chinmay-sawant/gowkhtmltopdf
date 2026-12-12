package convert

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

const offsetPathRotateY60 = "transform:rotateY(60deg)"

// Phase 102.2 path placement and depth. PDF cases reuse the planar harness
// from blinkless_transform_props_test.go: the label border box sits at flow
// (8,8)..(48,28) under a parent translate(20,10), so mapFn works in flow
// space and planarCheck adds the parent translate. The parent content box
// starts at flow (8,8), which is the offset reference box. Resolver and
// validator cases call the exported layout helpers directly.

func pathDepthRotateY60(t *testing.T) func(x, y float64) (float64, float64) {
	t.Helper()

	return func(x, y float64) (float64, float64) {
		return 28 + math.Cos(math.Pi/3)*(x-28), y
	}
}

// 102.2.1/102.2.8 mechanics via the transform list: rotateY foreshortens the
// box about the default center origin (28,18); rotateX foreshortens height.
func TestPrintPathDepthRotateYForeshortens(t *testing.T) {
	t.Parallel()

	planarCheck(t, planarBase, offsetPathRotateY60, pathDepthRotateY60(t), false)
	planarCheck(t, planarBase, "transform:rotateX(60deg)", func(x, y float64) (float64, float64) {
		return x, 18 + math.Cos(math.Pi/3)*(y-18)
	}, false)
	planarCheck(t, planarBase, "transform:rotate3d(0, 0, 1, 90deg)", planarRot90Center(), false)
	planarCheck(t, planarBase, "-webkit-transform:rotateY(60deg)", pathDepthRotateY60(t), false)
}

// matrix3d (column-major rotateZ 90), translate3d and scale3d plane parts
// flatten to their 2D equivalents orthographically.
func TestPrintPathDepthMatrix3DFunctions(t *testing.T) {
	t.Parallel()

	planarCheck(t, planarBase, "transform:matrix3d(0,1,0,0,-1,0,0,0,0,0,1,0,0,0,0,1)", planarRot90Center(), false)
	planarCheck(t, planarBase, "transform:translate3d(15pt,5pt,30pt)", planarTranslateBy(15, 5), false)
	planarCheck(t, planarBase, "transform:scale3d(2,2,5)", planarScaleAbout(2), false)
}

// perspective(600pt) translateZ(300pt): the plane sits halfway to the camera,
// so the projection doubles the box about the vanishing point (the center).
func TestPrintPathDepthPerspectiveTranslateZDoubles(t *testing.T) {
	t.Parallel()

	planarCheck(t, planarBase, "transform:perspective(600pt) translateZ(300pt)", planarScaleAbout(2), false)
}

// perspective() composed with rotateY(45deg): expected corners come from the
// spec projection of the unit square (independent 4x4 math below), flattened
// to the affine the paint pipeline can carry, then baked about the center.
func TestPrintPathDepthPerspectiveRotateYCorners(t *testing.T) {
	t.Parallel()

	planarCheck(t, planarBase, "transform:perspective(600pt) rotateY(45deg)", pathDepthPerspectiveMap(600, 45), false)
}

// pathDepthMatMul returns the row-major 4x4 matrix product a*b.
func pathDepthMatMul(a, b [16]float64) [16]float64 {
	var mat [16]float64

	for row := range 4 {
		for col := range 4 {
			sum := 0.0

			for k := range 4 {
				sum += a[row*4+k] * b[k*4+col]
			}

			mat[row*4+col] = sum
		}
	}

	return mat
}

func pathDepthPerspectiveMap(distPt, deg float64) func(x, y float64) (float64, float64) {
	rad := deg * math.Pi / 180
	cosV, sinV := math.Cos(rad), math.Sin(rad)

	// M = Perspective(dist) * RotateY(deg), row-major.
	persp := [16]float64{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, -1 / distPt, 1,
	}

	rotY := [16]float64{
		cosV, 0, sinV, 0,
		0, 1, 0, 0,
		-sinV, 0, cosV, 0,
		0, 0, 0, 1,
	}

	mat := pathDepthMatMul(persp, rotY)

	camera := 0.0
	if mat[14] < -1e-12 {
		camera = -1 / mat[14]
	}

	project := func(px, py float64) (float64, float64) {
		tx := mat[0]*px + mat[1]*py
		ty := mat[4]*px + mat[5]*py
		tz := mat[8]*px + mat[9]*py

		scale := 1.0

		if camera > 0 {
			denom := camera - tz
			if denom <= camera*1e-6 {
				denom = camera * 1e-6
			}

			scale = camera / denom
		}

		return tx * scale, ty * scale
	}

	ox, oy := project(0, 0)
	xx, xy := project(1, 0)
	yx, yy := project(0, 1)
	affA, affB, affC, affD := xx-ox, xy-oy, yx-ox, yy-oy

	return func(x, y float64) (float64, float64) {
		dx, dy := x-28, y-18

		return 28 + affA*dx + affC*dy + ox, 18 + affB*dx + affD*dy + oy
	}
}

// ancestorPerspRun mirrors planarRun but lets the parent carry declarations
// (the perspective property lives on the ancestor, not the label). The parent
// has an explicit content size (200x100) plus 8pt padding, so its border box
// is 216x116 at flow (0,0) and resolves deterministically.
func ancestorPerspRun(t *testing.T, parentDecl, lblDecl string) (*pdf.PageOps, []byte) {
	t.Helper()

	rules := "#parent{width:200pt;height:100pt;padding:8pt;transform:translate(20pt,10pt);" + parentDecl + "}" +
		"#lbl{display:block;background:red;font-size:10pt;width:40pt;height:20pt;" + lblDecl + "}" +
		"#sib{display:block;width:10pt;height:20pt;background:blue}"

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body><div id="parent"><div id="lbl"><a href="https://example.test/planar">LINK</a></div><div id=` +
		`"sib"></div></div></body></html>`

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

// ancestorPerspectiveMap builds the expected flow-space map for a rotateY
// child under an ancestor camera: vanish is the vanishing point in flow
// coordinates, dist the ancestor perspective distance in pt. Corners come
// from the spec projection of the unit square about vanish-relative origin,
// flattened to an affine, then baked about the label center (28,18).
func ancestorPerspectiveMap(vanishX, vanishY float64) func(x, y float64) (float64, float64) {
	const distPt, deg = 500.0, 60.0

	rad := deg * math.Pi / 180
	cosV, sinV := math.Cos(rad), math.Sin(rad)

	relX, relY := vanishX-28, vanishY-18

	project := func(px, py float64) (float64, float64) {
		tx, ty, tz := cosV*px, py, -sinV*px

		scale := 1.0

		if distPt > 0 {
			denom := distPt - tz
			if denom <= distPt*1e-6 {
				denom = distPt * 1e-6
			}

			scale = distPt / denom
		}

		return relX + (tx-relX)*scale, relY + (ty-relY)*scale
	}

	ox, oy := project(0, 0)
	xx, xy := project(1, 0)
	yx, yy := project(0, 1)
	affA, affB, affC, affD := xx-ox, xy-oy, yx-ox, yy-oy

	return func(x, y float64) (float64, float64) {
		dx, dy := x-28, y-18

		return 28 + affA*dx + affC*dy + ox, 18 + affB*dx + affD*dy + oy
	}
}

// 102.2.8/102.2.9 property form: perspective on the parent projects the
// rotateY(60deg) child through the ancestor camera (default vanishing point
// is the parent border-box center (108,58)); perspective-origin:0 0 moves
// the vanishing point to the parent top-left and changes the projection.
// The control (no perspective property) is the orthographic foreshorten.
func TestPrintPathDepthAncestorPerspectiveProperty(t *testing.T) {
	t.Parallel()

	lbl := offsetPathRotateY60
	red := [3]float64{1, 0, 0}
	blue := [3]float64{0, 0, 1}

	// Flow geometry comes from a no-transform run; the orthographic control
	// (rotateY only) is the comparison the camera cases must differ from.
	baseOps, baseData := ancestorPerspRun(t, "", "")
	baseFill := planarFill(t, baseOps, red)
	baseCanvas := planarBox{baseFill.X, planarPageH - baseFill.Y - baseFill.H, baseFill.X + baseFill.W,
		planarPageH - baseFill.Y}

	flowBox := baseCanvas.shifted(-20, -10)
	baseLink := planarLinkBox(t, baseData)

	if math.Abs(flowBox.x1-8) > 0.1 || math.Abs(flowBox.y1-8) > 0.1 || math.Abs(flowBox.x2-48) > 0.1 {
		t.Fatalf("base fill %+v gives flow box %+v, want x 8..48 at y 8 (geometry drift)", baseFill, flowBox)
	}

	ctlOps, _ := ancestorPerspRun(t, "", lbl)
	ctlFill := planarFill(t, ctlOps, red)
	ctlSib := planarFill(t, ctlOps, blue)

	orthoWant := planarPDF(flowToChanged(flowBox, pathDepthRotateY60(t)).shifted(20, 10))
	if !samePlanarFill(ctlFill, orthoWant, 0.1) {
		t.Fatalf("orthographic control fill %+v, want %+v (geometry drift)", ctlFill, orthoWant)
	}

	cases := []struct {
		name       string
		parentDecl string
		mapFn      func(x, y float64) (float64, float64)
	}{
		{"center-origin", "perspective:500pt;", ancestorPerspectiveMap(108, 58)},
		{"top-left-origin", "perspective:500pt;perspective-origin:0 0;", ancestorPerspectiveMap(0, 0)},
	}

	var prevFill *pdf.FillRect

	for _, tc := range cases {
		ops, data := ancestorPerspRun(t, tc.parentDecl, lbl)
		fill := planarFill(t, ops, red)
		sib := planarFill(t, ops, blue)
		link := planarLinkBox(t, data)

		wantFill := planarPDF(flowToChanged(flowBox, tc.mapFn).shifted(20, 10))
		wantLink := flowToChanged(baseLink.shifted(-20, -10), tc.mapFn).shifted(20, 10)

		if !samePlanarFill(fill, wantFill, 0.1) {
			t.Errorf("%s: fill %+v, want %+v", tc.name, fill, wantFill)
		}

		if !samePlanarBox(link, wantLink, 0.6) {
			t.Errorf("%s: link rect %+v, want %+v", tc.name, link, wantLink)
		}

		pathDepthCheckAncestorUnchanged(t, tc.name, fill, sib, ctlFill, ctlSib, prevFill)

		f := fill
		prevFill = &f
	}
}

// pathDepthCheckAncestorUnchanged pins the sibling place and that
// each ancestor-perspective case differs from the orthographic
// control and from the previous origin case.
func pathDepthCheckAncestorUnchanged(
	t *testing.T, name string, fill, sib, ctlFill, ctlSib pdf.FillRect, prevFill *pdf.FillRect,
) {
	t.Helper()

	if !samePlanarFill(sib, ctlSib, 0.1) {
		t.Errorf("%s: sibling moved to %+v, control %+v", name, sib, ctlSib)
	}

	if samePlanarFill(fill, ctlFill, 0.1) {
		t.Errorf("%s: fill unchanged from orthographic control %+v", name, ctlFill)
	}

	if prevFill != nil && samePlanarFill(fill, *prevFill, 0.1) {
		t.Errorf("%s: fill matches previous origin case %+v, want a distinct projection", name, *prevFill)
	}
}

// A camera-side corner clamps instead of producing infinite coordinates:
// perspective(0.5pt) rotateY(-45deg) puts a unit corner at tz == dist, so
// the divide clamps to 1e6 and the PDF stays finite on one page.
func TestPrintPathDepthSingularPerspectiveBounded(t *testing.T) {
	t.Parallel()

	ops, _ := planarRun(t, planarBase, "transform:perspective(0.5pt) rotateY(-45deg)")

	if ops.Pages != 1 {
		t.Fatalf("pages = %d, want 1", ops.Pages)
	}

	if len(ops.Fills) == 0 {
		t.Fatal("no fills parsed")
	}

	// Every painted fill coordinate stays finite (a raw byte scan would false
	// positive on compressed font streams, so assert on parsed geometry).
	for _, fill := range ops.Fills {
		for _, val := range [4]float64{fill.X, fill.Y, fill.W, fill.H} {
			if math.IsNaN(val) || math.IsInf(val, 0) {
				t.Fatalf("fill %+v has non-finite coordinate %v (unbounded singular transform)", fill, val)
			}
		}
	}
}

// rotateY(180deg) mirrors the box and still paints under the default
// backface-visibility:visible. Under hidden (either spelling) the box's own
// fill is culled at stamp time; the sibling keeps its place. Child content
// is not asserted: culling zeroes only the box's exclusive ops.
func TestPrintPathDepthBackface180Culled(t *testing.T) {
	t.Parallel()

	mirror := func(x, y float64) (float64, float64) {
		return 16 - x, y
	}

	planarCheck(t, planarBase, "transform:rotateY(180deg);transform-origin:0 0", mirror, false)

	red := [3]float64{1, 0, 0}
	blue := [3]float64{0, 0, 1}

	for _, decl := range []string{"backface-visibility:hidden", "-webkit-backface-visibility:hidden"} {
		ops, _ := planarRun(t, planarBase, "transform:rotateY(180deg);transform-origin:0 0;"+decl)

		planarFill(t, ops, blue) // sibling still paints (fails if missing)

		for _, fill := range ops.Fills {
			if fill.Color == red {
				t.Errorf("%s: hidden back face painted fill %+v, want culled", decl, fill)
			}
		}
	}
}

// Malformed later transform declarations keep the earlier valid winner,
// including for 3D functions; a bogus-only list paints the control box.
func TestPrintPathDepthMalformedPreservesWinner(t *testing.T) {
	t.Parallel()

	planarCheck(t, planarBase, "transform:rotateY(60deg);transform:rotateY(bogus)", pathDepthRotateY60(t), false)
	planarCheck(t, planarBase, "transform:rotateY(bogus)", planarTranslateBy(0, 0), true)
	planarCheck(t, planarBase, "transform:perspective(-5pt) rotateY(60deg)", planarTranslateBy(0, 0), true)
}

// 102.2.2-102.2.7 at PDF level. Reference box = parent content box at flow
// (8,8); the label anchor defaults to its center (28,18).
// Bent path, 75% along (200px = 150pt): point (75,37.5) in ref space, i.e.
// (83,45.5) flow, heading down the vertical leg (auto rotate 90deg), so the
// box turns with the tangent: (dx,dy) -> (-dy,dx) about the anchor.
func TestPrintPathDepthOffsetPathPDFEffect(t *testing.T) {
	t.Parallel()

	bent := func(x, y float64) (float64, float64) {
		return 83 - (y - 18), 45.5 + (x - 28)
	}

	decl := "offset-path:path('M 0 0 L 100 0 L 100 100');offset-distance:75%;offset-rotate:auto"
	planarCheck(t, planarBase, decl, bent, false)

	// Shorthand: 50% of the 75pt horizontal path is 37.5pt from the ref
	// origin, i.e. anchor moves by (45.5-28, 8-18) = (+17.5,-10).
	planarCheck(t, planarBase, "offset:path('M 0 0 L 100 0') 50%", planarTranslateBy(17.5, -10), false)

	// Anchor left top pinned to the same halfway point: pure +37.5pt shift.
	anchorDecl := "offset-path:path('M 0 0 L 100 0');offset-distance:50%;offset-rotate:0deg;offset-anchor:left top"
	planarCheck(t, planarBase, anchorDecl, planarTranslateBy(37.5, 0), false)
}

// Halfway along a bent path: 75% of M0 0 L100 0 L100 100 (200px = 150pt) lands
// 37.5pt down the vertical leg at (75, 37.5), heading down (+y). The anchor
// (default: transform origin, the box center (20,10)) lands on that point.
func TestPrintPathDepthOffsetResolveBentHalfway(t *testing.T) {
	t.Parallel()

	local, ok := layout.ResolveOffsetMatrix(
		"", "path('M 0 0 L 100 0 L 100 100')", "75%", "auto", "", "",
		12, 0, 0, 300, 300, 0, 0, 40, 20, 20, 10)

	if !ok {
		t.Fatal("bent path did not resolve")
	}

	baked := layout.BakeOrigin(local, 20, 10)

	ax, ay := baked.Apply(20, 10)
	if math.Abs(ax-75) > 1e-6 || math.Abs(ay-37.5) > 1e-6 {
		t.Fatalf("anchor lands at (%v,%v), want (75,37.5)", ax, ay)
	}

	// Tangent: one point east of the anchor maps one point south of P.
	ex, ey := baked.Apply(21, 10)
	if math.Abs(ex-75) > 1e-6 || math.Abs(ey-38.5) > 1e-6 {
		t.Fatalf("tangent east maps to (%v,%v), want (75,38.5)", ex, ey)
	}
}

// offset-rotate modes on a downward path (heading 90deg in y-down space).
func TestPrintPathDepthOffsetRotateModes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		rotate string
		dx, dy float64
	}{
		{"auto", 0, 1},
		{"reverse", 0, -1},
		{"0deg", 1, 0},
		{"auto 90deg", -1, 0},
		{"90deg", 0, 1},
	}

	for _, tc := range cases {
		local, ok := layout.ResolveOffsetMatrix(
			"", "path('M 0 0 L 0 100')", "7.5pt", tc.rotate, "left top", "",
			12, 0, 0, 300, 300, 0, 0, 40, 20, 0, 0)

		if !ok {
			t.Fatalf("%s: did not resolve", tc.rotate)
		}

		// Anchor (0,0) at P=(0,7.5); east step shows the heading direction.
		ex, ey := local.Apply(1, 0)
		if math.Abs(ex-tc.dx) > 1e-6 || math.Abs(ey-(7.5+tc.dy)) > 1e-6 {
			t.Errorf("%s: east step -> (%v,%v), want (%v,%v)", tc.rotate, ex, ey, tc.dx, 7.5+tc.dy)
		}
	}
}

// offset-anchor pins a named box point to the path; offset-position starts a
// ray; the shorthand carries path + distance + anchor.
func TestPrintPathDepthOffsetAnchorPositionShorthand(t *testing.T) {
	t.Parallel()

	apply := func(local layout.Matrix2D, x, y float64) (float64, float64) {
		return local.Apply(x, y)
	}

	// Anchor left top, distance 0: the box top-left lands on (20px,10px) in pt.
	local, ok := layout.ResolveOffsetMatrix(
		"", "path('M 20 10 L 100 10')", "0px", "0deg", "left top", "",
		12, 0, 0, 300, 300, 5, 5, 40, 20, 25, 15)

	if !ok {
		t.Fatal("anchor case did not resolve")
	}

	baked := layout.BakeOrigin(local, 25, 15)

	if x, y := apply(baked, 5, 5); math.Abs(x-15) > 1e-6 || math.Abs(y-7.5) > 1e-6 {
		t.Fatalf("box top-left lands at (%v,%v), want (15,7.5)", x, y)
	}

	// Ray from offset-position (20px,10px) heading 90deg (east), 30px along.
	local, ok = layout.ResolveOffsetMatrix(
		"", "ray(90deg)", "30px", "0deg", "left top", "20px 10px",
		12, 0, 0, 300, 300, 0, 0, 40, 20, 0, 0)

	if !ok {
		t.Fatal("ray case did not resolve")
	}

	if x, y := apply(local, 0, 0); math.Abs(x-37.5) > 1e-6 || math.Abs(y-7.5) > 1e-6 {
		t.Fatalf("ray anchor lands at (%v,%v), want (37.5,7.5)", x, y)
	}

	// Shorthand: path + 50% distance + / anchor. 50% of 75pt is 37.5pt east.
	local, ok = layout.ResolveOffsetMatrix(
		"path('M 0 0 L 100 0') 50% / left top", "", "", "", "", "",
		12, 0, 0, 300, 300, 0, 0, 40, 20, 0, 0)

	if !ok {
		t.Fatal("shorthand case did not resolve")
	}

	if x, y := apply(local, 0, 0); math.Abs(x-37.5) > 1e-6 || math.Abs(y) > 1e-6 {
		t.Fatalf("shorthand anchor lands at (%v,%v), want (37.5,0)", x, y)
	}
}

// Malformed offset values fail resolution (and the cascade validator), so an
// earlier valid declaration would survive once the gate routes these names.
func TestPrintPathDepthOffsetMalformed(t *testing.T) {
	t.Parallel()

	bad := []struct {
		name                                      string
		shorthand, path, distance, rotate, anchor string
		position                                  string
	}{
		{"unquoted-path", "", "path(M 0 0 L 10 0)", "", "", "", ""},
		{"bad-distance", "", "path('M 0 0 L 10 0')", "fast", "", "", ""},
		{"two-kinds", "", "path('M 0 0 L 10 0')", "", "auto reverse", "", ""},
		{"bad-anchor", "", "path('M 0 0 L 10 0')", "", "", "left right", ""},
		{"bad-position", "", "ray(90deg)", "", "", "", "10px 10px 10px 10px 10px"},
		{"bad-shorthand-rotate", "path('M 0 0 L 10 0') auto reverse", "", "", "", "", ""},
	}

	for _, tc := range bad {
		if _, ok := layout.ResolveOffsetMatrix(
			tc.shorthand, tc.path, tc.distance, tc.rotate, tc.anchor, tc.position,
			12, 0, 0, 300, 300, 0, 0, 40, 20, 20, 10); ok {
			t.Errorf("%s: malformed offset resolved", tc.name)
		}
	}
}

// Cascade validators for every name in the family plus the four -webkit-
// aliases, valid and malformed values.
func TestPrintPathDepthCascadeValidators(t *testing.T) {
	t.Parallel()

	cases := []struct {
		prop, value string
		want        bool
	}{
		{"backface-visibility", "hidden", true},
		{"backface-visibility", "visible", true},
		{"backface-visibility", "gone", false},
		{"-webkit-backface-visibility", "hidden", true},
		{"-webkit-backface-visibility", "gone", false},
		{"transform-style", "flat", true},
		{"transform-style", "preserve-3d", true},
		{"transform-style", "preserve3d", false},
		{"-webkit-transform-style", "preserve-3d", true},
		{"perspective", "500px", true},
		{"perspective", "none", true},
		{"perspective", "-500px", false},
		{"perspective", "50%", false},
		{"-webkit-perspective", "500px", true},
		{"perspective-origin", "25% 75%", true},
		{"perspective-origin", "left top", true},
		{"perspective-origin", "bogus bogus", false},
		{"-webkit-perspective-origin", "25% 75%", true},
		{"offset-path", "path('M 0 0 L 100 0')", true},
		{"offset-path", "none", true},
		{"offset-path", "path(M 0 0)", false},
		{"offset-path", "url(#x)", false},
		{"offset-distance", "50%", true},
		{"offset-distance", "10px", true},
		{"offset-distance", "fast", false},
		{"offset-rotate", "auto", true},
		{"offset-rotate", "reverse 45deg", true},
		{"offset-rotate", "auto 90deg", true},
		{"offset-rotate", "auto reverse", false},
		{"offset-rotate", "90", false},
		{"offset-anchor", "auto", true},
		{"offset-anchor", "right 10px bottom 20%", true},
		{"offset-anchor", "left right", false},
		{"offset-position", "auto", true},
		{"offset-position", "10px 10px", true},
		{"offset-position", "10px 10px 10px 10px 10px", false},
		{"offset", "path('M 0 0 L 100 0') 50% auto", true},
		{"offset", "path('M 0 0 L 100 0') 50% / left top", true},
		{"offset", "path(M 0 0)", false},
	}

	for _, tc := range cases {
		if got := layout.ValidTransformCascadeValue(tc.prop, tc.value); got != tc.want {
			t.Errorf("ValidTransformCascadeValue(%q, %q) = %v, want %v", tc.prop, tc.value, got, tc.want)
		}
	}
}

// Backface cull rule and the 180-degree facing sign from the projector.
func TestPrintPathDepthBackfaceFacing(t *testing.T) {
	t.Parallel()

	if !layout.BackfaceCulled(-1, "hidden") {
		t.Error("facing -1 under hidden must cull")
	}

	if layout.BackfaceCulled(1, "hidden") {
		t.Error("facing 1 must not cull")
	}

	if layout.BackfaceCulled(-1, "visible") {
		t.Error("visible must not cull")
	}

	if layout.BackfaceCulled(0, "hidden") {
		t.Error("edge-on (0) must not cull")
	}

	// rotateY(180deg) as a raw row-major matrix: facing is m[10] = cos(180).
	rotY180 := [16]float64{
		-1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, -1, 0,
		0, 0, 0, 1,
	}

	_, facing := layout.FlattenMatrix3D(rotY180, 0, 0, 0)
	if facing >= 0 {
		t.Errorf("rotateY(180) facing = %v, want negative", facing)
	}

	// A plain 2D rotation (rotateZ) keeps facing +1 and never culls.
	if layout.BackfaceCulled(1, "hidden") {
		t.Error("2D rotateZ(180) facing must stay front")
	}
}
