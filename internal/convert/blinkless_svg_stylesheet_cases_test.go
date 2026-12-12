package convert

import (
	"fmt"
	"testing"
)

// Phase 101.1 stylesheet cases for cy (101.1.2), marker (101.1.4),
// marker-end (101.1.5), marker-mid (101.1.6), rx (101.1.10), ry (101.1.11),
// x (101.1.13) and y (101.1.14). Inline style is already proven in
// blinkless_svg_geometry_test.go; every case here drives the property from
// a <style> rule only (never an inline style) against an attribute-only
// control with the same shape. Geometry evidence is numeric: red-pixel
// bounds in device pixels for shapes, red-pixel counts in a window at each
// path vertex for markers. Each property also gets a specificity check
// (an #id rule written first must beat a later element rule) and malformed
// stylesheet values (bogus alone keeps the control geometry; bogus after a
// valid declaration keeps the valid geometry).

type svgSheet101aBounds struct {
	minX, minY, maxX, maxY, count int
}

func (b svgSheet101aBounds) String() string {
	return fmt.Sprintf("x[%d,%d] y[%d,%d] redpx=%d", b.minX, b.maxX, b.minY, b.maxY, b.count)
}

func svgSheet101aRedBounds(r svgGeomRaster) svgSheet101aBounds {
	b := svgSheet101aBounds{minX: r.w, minY: r.h, maxX: -1, maxY: -1}

	for y := range r.h {
		for x := range r.w {
			off := (y*r.w + x) * 3
			alpha := 255

			if r.alpha != nil {
				alpha = int(r.alpha[y*r.w+x])
			}

			if alpha <= 128 || !svgGeomIsRed(int(r.rgb[off]), int(r.rgb[off+1]), int(r.rgb[off+2])) {
				continue
			}

			b.count++

			if x < b.minX {
				b.minX = x
			}

			if x > b.maxX {
				b.maxX = x
			}

			if y < b.minY {
				b.minY = y
			}

			if y > b.maxY {
				b.maxY = y
			}
		}
	}

	return b
}

// svgSheet101aCheckBounds compares device-pixel bounds against expected
// bounds in viewBox units (minX,minY are the first painted unit, maxX,maxY
// the last), scaled by the raster size, with a 2px tolerance per edge for
// antialiased rims.
func svgSheet101aCheckBounds(t *testing.T, label string, got svgSheet101aBounds, r svgGeomRaster, want [4]int) {
	t.Helper()

	scaleX := float64(r.w) / 100.0
	scaleY := float64(r.h) / 60.0

	wantPx := [4]int{
		int(float64(want[0]) * scaleX),
		int(float64(want[1]) * scaleY),
		int(float64(want[2]+1)*scaleX) - 1,
		int(float64(want[3]+1)*scaleY) - 1,
	}

	gotArr := [4]int{got.minX, got.minY, got.maxX, got.maxY}
	names := [4]string{"minX", "minY", "maxX", "maxY"}

	for i := range gotArr {
		diff := gotArr[i] - wantPx[i]
		if diff < 0 {
			diff = -diff
		}

		if diff > 2 {
			t.Errorf("%s: %s edge %d, want %d (bounds %s, want units [%d,%d,%d,%d] = px %v, tolerance 2px)",
				label, names[i], gotArr[i], wantPx[i], got, want[0], want[1], want[2], want[3], wantPx)

			return
		}
	}
}

func svgSheet101aCheckSameBounds(t *testing.T, label string, got, want svgSheet101aBounds) {
	t.Helper()

	if got != want {
		t.Errorf("%s: bounds %s, want exactly %s", label, got, want)
	}
}

// svgSheet101aCountNear counts pixels matching pred in a window of about
// 12 viewBox units centred on the fractional point (the SVG here is
// 100x60 units, so the window is 6 units to each side).
func svgSheet101aCountNear(r svgGeomRaster, fx, fy float64, pred func(int, int, int) bool) int {
	cx := int(fx * float64(r.w))
	cy := int(fy * float64(r.h))
	rx := max(int(0.06*float64(r.w)), 3)
	ry := max(int(0.10*float64(r.h)), 3)
	count := 0

	for y := max(cy-ry, 0); y <= min(cy+ry, r.h-1); y++ {
		for x := max(cx-rx, 0); x <= min(cx+rx, r.w-1); x++ {
			off := (y*r.w + x) * 3
			alpha := 255

			if r.alpha != nil {
				alpha = int(r.alpha[y*r.w+x])
			}

			if alpha > 128 && pred(int(r.rgb[off]), int(r.rgb[off+1]), int(r.rgb[off+2])) {
				count++
			}
		}
	}

	return count
}

// svgSheet101aGeometryCase is one stylesheet-geometry row.
type svgSheet101aGeometryCase struct {
	name            string
	shape           string
	elem            string
	prop            string
	valid           string
	attrVal         string
	attrPoint       [2]float64
	movedPoint      [2]float64
	attrPointRedHit bool // false for pure moves; true for resizes where the centre stays painted
	wantControl     [4]int
	wantStyled      [4]int
}

// svgSheet101aGeometryCases returns the geometry table.
// svgSheet101aGeometryCases returns the full geometry table.
func svgSheet101aGeometryCases() []svgSheet101aGeometryCase {
	return append(svgSheet101aGeometryCasesA(), svgSheet101aGeometryCasesB()...)
}

// svgSheet101aGeometryCasesA returns the first geometry rows.
func svgSheet101aGeometryCasesA() []svgSheet101aGeometryCase {
	return []svgSheet101aGeometryCase{
		{
			name:        "cy",
			shape:       `<circle id="s" cx="50" cy="15" r="10" fill="#ff0000"/>`,
			elem:        "circle",
			prop:        "cy",
			valid:       "45",
			attrVal:     "15",
			attrPoint:   [2]float64{0.50, 0.25},
			movedPoint:  [2]float64{0.50, 0.75},
			wantControl: [4]int{40, 5, 59, 24},
			wantStyled:  [4]int{40, 35, 59, 54},
		},
		{
			name:            "rx",
			shape:           `<ellipse id="s" cx="50" cy="30" rx="10" ry="20" fill="#ff0000"/>`,
			elem:            "ellipse",
			prop:            "rx",
			valid:           "35",
			attrVal:         "10",
			attrPoint:       [2]float64{0.50, 0.50},
			movedPoint:      [2]float64{0.80, 0.50},
			attrPointRedHit: true,
			wantControl:     [4]int{40, 10, 59, 49},
			wantStyled:      [4]int{15, 10, 84, 49},
		},
		{
			name:            "ry",
			shape:           `<ellipse id="s" cx="50" cy="30" rx="35" ry="8" fill="#ff0000"/>`,
			elem:            "ellipse",
			prop:            "ry",
			valid:           "22",
			attrVal:         "8",
			attrPoint:       [2]float64{0.50, 0.50},
			movedPoint:      [2]float64{0.50, 0.83},
			attrPointRedHit: true,
			wantControl:     [4]int{15, 22, 84, 37},
			wantStyled:      [4]int{15, 8, 84, 51},
		},
	}
}

// svgSheet101aGeometryCasesB returns the remaining geometry rows.
func svgSheet101aGeometryCasesB() []svgSheet101aGeometryCase {
	return []svgSheet101aGeometryCase{
		{
			name:        "x",
			shape:       `<rect id="s" x="10" y="18" width="30" height="24" fill="#ff0000"/>`,
			elem:        "rect",
			prop:        "x",
			valid:       "60",
			attrVal:     "10",
			attrPoint:   [2]float64{0.25, 0.50},
			movedPoint:  [2]float64{0.75, 0.50},
			wantControl: [4]int{10, 18, 39, 41},
			wantStyled:  [4]int{60, 18, 89, 41},
		},
		{
			name:        "y",
			shape:       `<rect id="s" x="35" y="5" width="30" height="20" fill="#ff0000"/>`,
			elem:        "rect",
			prop:        "y",
			valid:       "35",
			attrVal:     "5",
			attrPoint:   [2]float64{0.50, 0.25},
			movedPoint:  [2]float64{0.50, 0.75},
			wantControl: [4]int{35, 5, 64, 24},
			wantStyled:  [4]int{35, 35, 64, 54},
		},
	}
}

// svgSheet101aCheckGeometryCase runs one geometry case as a subtest.
func svgSheet101aCheckGeometryCase(t *testing.T, testCase svgSheet101aGeometryCase) {
	t.Helper()

	t.Run(testCase.name, func(t *testing.T) {
		t.Parallel()

		body := svgGeomSVG(testCase.shape)
		styledRule := testCase.elem + "{" + testCase.prop + ":" + testCase.valid + "}"

		control, _ := svgGeomRasterizeRules(t, "", body)
		styled, _ := svgGeomRasterizeRules(t, styledRule, body)

		controlBounds := svgSheet101aRedBounds(control)
		styledBounds := svgSheet101aRedBounds(styled)

		t.Logf("%s control bounds %s; stylesheet %s bounds %s (raster %dx%d)",
			testCase.name, controlBounds, styledRule, styledBounds, control.w, control.h)

		svgSheet101aCheckBounds(t, testCase.name+" control", controlBounds, control, testCase.wantControl)
		svgSheet101aCheckBounds(t, testCase.name+" stylesheet", styledBounds, styled, testCase.wantStyled)

		checkGeomPoint(t, testCase.name+" control at attr", control, testCase.attrPoint[0], testCase.attrPoint[1],
			svgGeomIsRed, true)
		checkGeomPoint(t, testCase.name+" control at css", control, testCase.movedPoint[0], testCase.movedPoint[1],
			svgGeomIsRed, false)
		checkGeomPoint(t, testCase.name+" stylesheet at attr", styled, testCase.attrPoint[0], testCase.attrPoint[1],
			svgGeomIsRed, testCase.attrPointRedHit)
		checkGeomPoint(t, testCase.name+" stylesheet at css", styled, testCase.movedPoint[0], testCase.movedPoint[1],
			svgGeomIsRed, true)

		// Specificity: the #id rule is written first and the element
		// rule carrying the attribute value second; the #id value
		// must still win, so bounds match the styled render exactly.
		specRules := "#s{" + testCase.prop + ":" + testCase.valid + "} " +
			testCase.elem + "{" + testCase.prop + ":" + testCase.attrVal + "}"
		spec, _ := svgGeomRasterizeRules(t, specRules, body)
		specBounds := svgSheet101aRedBounds(spec)

		t.Logf("%s specificity bounds %s (want styled %s)", testCase.name, specBounds, styledBounds)
		svgSheet101aCheckSameBounds(t, testCase.name+" specificity #id beats later element rule", specBounds, styledBounds)

		// Malformed alone keeps the attribute control geometry.
		bogusAlone, _ := svgGeomRasterizeRules(t,
			testCase.elem+"{"+testCase.prop+":bogus}", body)
		svgSheet101aCheckSameBounds(t, testCase.name+" malformed alone keeps control",
			svgSheet101aRedBounds(bogusAlone), controlBounds)

		// Malformed after a valid declaration keeps the valid value.
		bogusAfter, _ := svgGeomRasterizeRules(t,
			testCase.elem+"{"+testCase.prop+":"+testCase.valid+";"+testCase.prop+":bogus}", body)
		svgSheet101aCheckSameBounds(t, testCase.name+" malformed after valid keeps valid",
			svgSheet101aRedBounds(bogusAfter), styledBounds)
	})
}

func TestPrintSVGStylesheetCases101aGeometry(t *testing.T) {
	t.Parallel()

	for _, testCase := range svgSheet101aGeometryCases() {
		svgSheet101aCheckGeometryCase(t, testCase)
	}
}

// svgSheet101aMarkerCase is one marker stylesheet row.
type svgSheet101aMarkerCase struct {
	name      string // CSS property under test
	styledRed [3]bool
}

// svgSheet101aCheckMarkerCase runs one marker case as a subtest.
func svgSheet101aCheckMarkerCase(t *testing.T, testCase svgSheet101aMarkerCase, vertices [3][2]float64,
	vertexNames [3]string) {
	t.Helper()

	t.Run(testCase.name, func(t *testing.T) {
		t.Parallel()

		const shape = `<path id="p" d="M8 45 L50 15 L92 45" fill="none" stroke="#000000" stroke-width="2"/>`
		body := svgGeomSVG(svgGeomMarkerDefs + shape)

		control, _ := svgGeomRasterizeRules(t, "", body)
		styled, _ := svgGeomRasterizeRules(t,
			"path{"+testCase.name+":url(#dotr)}", body)

		for i, v := range vertices {
			gotControl := svgSheet101aCountNear(control, v[0], v[1], svgGeomIsRed)
			gotStyled := svgSheet101aCountNear(styled, v[0], v[1], svgGeomIsRed)

			t.Logf("%s vertex %s control redpx=%d stylesheet redpx=%d (raster %dx%d)",
				testCase.name, vertexNames[i], gotControl, gotStyled, control.w, control.h)

			if gotControl != 0 {
				t.Errorf("%s control at %s: %d red px, want 0", testCase.name, vertexNames[i], gotControl)
			}

			if testCase.styledRed[i] && gotStyled == 0 {
				t.Errorf("%s stylesheet at %s: 0 red px, want marker dot painted", testCase.name, vertexNames[i])
			}

			if !testCase.styledRed[i] && gotStyled != 0 {
				t.Errorf("%s stylesheet at %s: %d red px, want 0 (no marker on this vertex)", testCase.name, vertexNames[i],
					gotStyled)
			}
		}

		svgSheet101aCheckMarkerMalformed(t, testCase, body, vertices, vertexNames)
	})
}

// svgSheet101aCheckMarkerMalformed pins specificity and
// malformed marker vertices for one case.
// svgSheet101aCheckMarkerBogusAfter pins malformed-after-valid
// marker vertices keeping the valid marker.
func svgSheet101aCheckMarkerBogusAfter(t *testing.T, testCase svgSheet101aMarkerCase, body string,
	vertices [3][2]float64, vertexNames [3]string) {
	t.Helper()

	// Malformed after a valid declaration keeps the valid marker.
	bogusAfter, _ := svgGeomRasterizeRules(t,
		"path{"+testCase.name+":url(#dotr);"+testCase.name+":bogus}", body)

	for i, v := range vertices {
		got := svgSheet101aCountNear(bogusAfter, v[0], v[1], svgGeomIsRed)

		if testCase.styledRed[i] && got == 0 {
			t.Errorf("%s malformed after valid at %s: 0 red px, want valid marker kept", testCase.name, vertexNames[i])
		}

		if !testCase.styledRed[i] && got != 0 {
			t.Errorf("%s malformed after valid at %s: %d red px, want 0", testCase.name, vertexNames[i], got)
		}
	}
}

func svgSheet101aCheckMarkerMalformed(t *testing.T, testCase svgSheet101aMarkerCase, body string,
	vertices [3][2]float64, vertexNames [3]string) {
	t.Helper()

	// Specificity: #id red rule first, element blue rule second.
	// Red must win on exactly the styled vertices, blue nowhere.
	spec, _ := svgGeomRasterizeRules(t,
		"#p{"+testCase.name+":url(#dotr)} path{"+testCase.name+":url(#dotb)}", body)

	for i, v := range vertices {
		red := svgSheet101aCountNear(spec, v[0], v[1], svgGeomIsRed)
		blue := svgSheet101aCountNear(spec, v[0], v[1], svgGeomIsBlue)

		if testCase.styledRed[i] && red == 0 {
			t.Errorf("%s specificity at %s: 0 red px, want #id rule to beat later element rule", testCase.name, vertexNames[i])
		}

		if !testCase.styledRed[i] && red != 0 {
			t.Errorf("%s specificity at %s: %d red px, want 0", testCase.name, vertexNames[i], red)
		}

		if blue != 0 {
			t.Errorf("%s specificity at %s: %d blue px, want 0 (later element rule must lose)", testCase.name,
				vertexNames[i], blue)
		}
	}

	// Malformed alone keeps the no-marker control.
	bogusAlone, _ := svgGeomRasterizeRules(t,
		"path{"+testCase.name+":bogus}", body)

	for i, v := range vertices {
		if got := svgSheet101aCountNear(bogusAlone, v[0], v[1], svgGeomIsRed); got != 0 {
			t.Errorf("%s malformed alone at %s: %d red px, want 0 (control kept)", testCase.name, vertexNames[i], got)
		}
	}

	svgSheet101aCheckMarkerBogusAfter(t, testCase, body, vertices, vertexNames)
}

func TestPrintSVGStylesheetCases101aMarkers(t *testing.T) {
	t.Parallel()

	// Elbow path; vertices in viewBox units are start (8,45), mid (50,15),
	// end (92,45), i.e. fractions (0.08,0.75), (0.50,0.25), (0.92,0.75) of
	// the 100x60 raster.
	vertices := [3][2]float64{{0.08, 0.75}, {0.50, 0.25}, {0.92, 0.75}}
	vertexNames := [3]string{"start", "mid", "end"}

	for _, testCase := range []svgSheet101aMarkerCase{
		{"marker", [3]bool{true, true, true}},
		{"marker-end", [3]bool{false, false, true}},
		{"marker-mid", [3]bool{false, true, false}},
	} {
		svgSheet101aCheckMarkerCase(t, testCase, vertices, vertexNames)
	}
}
