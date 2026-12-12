package convert

import "testing"

// Phase 101.3 tail tests: fill-image tiling on non-plain shapes
// (101.3.6), fill-origin match-parent bound (101.3.8), point-light
// falloff for lighting-color (101.3.15), and color-interpolation-filters
// through a filter primitive (101.3.2). All pixel probes go through the
// full PDF path (ftPDF/ftPixel from blinkless_svg_filters_test.go), so
// they exercise layout bake, the raster rewrites in Rasterize, and the
// PDF image writer together. SVG bodies are 60x60 unless noted, and
// probe fractions are of the SVG raster.

// svgFillTailAssertTiledFlips pins the untiled control blue-dominant
// and the tiled result red-dominant at the probe.
func svgFillTailAssertTiledFlips(t *testing.T, controlBody, tiledBody, rules string, fracX, fracY float64,
	what string) {
	t.Helper()

	control, _ := ftPixel(t, ftPDF(t, "", controlBody), fracX, fracY)
	if int(control[2]) <= int(control[0]) {
		t.Fatalf("%s control: got %v, want blue-dominant", what, control)
	}

	tiled, _ := ftPixel(t, ftPDF(t, rules, tiledBody), fracX, fracY)
	if int(tiled[0]) <= int(tiled[2]) {
		t.Errorf("%s tiled: got %v, want red-dominant", what, tiled)
	}
}

func TestPrintSVGFillTailFillImageShapes(t *testing.T) {
	t.Parallel()

	t.Run("circle tiling via CSS fill-image", func(t *testing.T) {
		t.Parallel()

		shape := `<circle cx="30" cy="30" r="28" fill="url(#g)"/>`
		controlBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs + shape + `</svg>`
		tiledBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs + shape + `</svg>`

		// Probe x=47: untiled fraction 45/56 (blue), tile local
		// fraction 5/20 in the tile starting at x=42 (red).
		svgFillTailAssertTiledFlips(t, controlBody, tiledBody,
			"circle{fill-image:url(#g);fill-size:20px 60px;fill-repeat:repeat}",
			0.783, 0.5, "circle")
	})

	t.Run("ellipse tiling", func(t *testing.T) {
		t.Parallel()

		controlBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<ellipse cx="30" cy="30" rx="28" ry="18" fill="url(#g)"/></svg>`

		tiledBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<ellipse cx="30" cy="30" rx="28" ry="18" fill="url(#g)" fill-size="20px 36px" fill-repeat="repeat"/></svg>`

		svgFillTailAssertTiledFlips(t, controlBody, tiledBody, "", 0.783, 0.5, "ellipse")
	})

	t.Run("polygon tiling", func(t *testing.T) {
		t.Parallel()

		controlBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<polygon points="30,4 56,52 4,52" fill="url(#g)"/></svg>`

		tiledBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<polygon points="30,4 56,52 4,52" fill="url(#g)" fill-size="16px 48px" fill-repeat="repeat"/></svg>`

		// Probe (41,37) is inside the triangle. Untiled fraction
		// 37/52 (blue); tile starting at x=36 gives local 5/16 (red).
		svgFillTailAssertTiledFlips(t, controlBody, tiledBody, "", 0.683, 0.617, "polygon")
	})

	svgFillTailCheckShapesTail(t)
}

// svgFillTailCheckShapesTail pins rounded-rect, stroked-rect and
// malformed fill-image tiling.
func svgFillTailCheckShapesTail(t *testing.T) {
	t.Helper()

	t.Run("rounded rect tiling", func(t *testing.T) {
		t.Parallel()

		controlBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<rect x="6" y="10" width="48" height="40" rx="10" ry="10" fill="url(#g)"/></svg>`

		tiledBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<rect x="6" y="10" width="48" height="40" rx="10" ry="10" fill="url(#g)" fill-size="16px 40px" fill-repeat="rep` +
			`eat"/></svg>`

		// Probe (44,30): untiled 38/48 (blue), tile from x=38 local
		// 6/16 red-dominant, away from the rounded corners.
		svgFillTailAssertTiledFlips(t, controlBody, tiledBody, "", 0.733, 0.5, "rounded rect")
	})

	t.Run("stroked rect tiling keeps the stroke", func(t *testing.T) {
		t.Parallel()

		controlBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<rect x="10" y="10" width="40" height="40" fill="url(#g)" stroke="#000000" stroke-width="6"/></svg>`

		tiledBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<rect x="10" y="10" width="40" height="40" fill="url(#g)" stroke="#000000" stroke-width="6" fill-size="20px 40p` +
			`x" fill-repeat="repeat" fill-origin="fill-box"/></svg>`

		// Probe (37,30): untiled 27/40 (blue), tile from x=30 local
		// 7/20 (red).
		svgFillTailAssertTiledFlips(t, controlBody, tiledBody, "", 0.617, 0.5, "stroked rect")

		// The left stroke band at (11,30) repainted over the tiles
		// stays near black.
		strokePx, _ := ftPixel(t, ftPDF(t, "", tiledBody), 0.183, 0.5)
		if int(strokePx[0]) > 60 || int(strokePx[1]) > 60 || int(strokePx[2]) > 60 {
			t.Errorf("stroked rect band: got %v, want near black", strokePx)
		}
	})

	svgFillTailCheckShapesMalformed(t)
}

// svgFillTailCheckShapesMalformed pins malformed and default
// fill-image cases keeping the authored paint.
func svgFillTailCheckShapesMalformed(t *testing.T) {
	t.Helper()

	t.Run("malformed and default cases keep the authored paint", func(t *testing.T) {
		t.Parallel()

		controlBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<circle cx="30" cy="30" r="28" fill="url(#g)"/></svg>`

		control, _ := ftPixel(t, ftPDF(t, "", controlBody), 0.783, 0.5)

		bogusBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<circle cx="30" cy="30" r="28" fill="url(#g)" fill-size="bogus" fill-repeat="repeat"/></svg>`

		bogus, _ := ftPixel(t, ftPDF(t, "", bogusBody), 0.783, 0.5)
		if bogus != control {
			t.Errorf("bogus fill-size: got %v, want control %v", bogus, control)
		}

		missingBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<circle cx="30" cy="30" r="28" fill="url(#nope)" fill-size="20px 60px" fill-repeat="repeat"/></svg>`

		missingControlBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<circle cx="30" cy="30" r="28" fill="url(#nope)"/></svg>`

		missing, _ := ftPixel(t, ftPDF(t, "", missingBody), 0.5, 0.5)
		missingControl, _ := ftPixel(t, ftPDF(t, "", missingControlBody), 0.5, 0.5)

		if missing != missingControl {
			t.Errorf("missing gradient: got %v, want control %v", missing, missingControl)
		}

		colorBody := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<circle cx="30" cy="30" r="28" fill="#ff0000" fill-size="20px 60px" fill-repeat="repeat"/></svg>`

		colored, _ := ftPixel(t, ftPDF(t, "", colorBody), 0.5, 0.5)
		if !ftNear(colored, [3]byte{255, 0, 0}, 10) {
			t.Errorf("color fill with tiling props: got %v, want red", colored)
		}
	})
}

func TestPrintSVGFillTailFillOriginMatchParent(t *testing.T) {
	t.Parallel()

	// Honest bound, matching upstream paintExtOriginBox: only
	// stroke-box and border-box grow the origin box. match-parent,
	// fill-box, content-box, padding-box and unknown values all give
	// the fill box because no parent box is modeled at rewrite time.
	// The writeSVGNode serializer threads no parent geometry either
	// (layout_svg.go writeSVGNode takes node and rootScale), and the
	// fill-origin value does reach the rasterizer as an attribute, so
	// no layout bake change is made.
	body := func(origin string) string {
		return `<svg width="100" height="100" viewBox="0 0 100 100">` + ftGradDefs +
			`<rect x="20" y="0" width="60" height="100" fill="url(#g)" stroke="#000000" stroke-width="20" ` +
			`fill-size="20px 100px" fill-repeat="repeat" fill-position="0 0" fill-origin="` + origin + `"/></svg>`
	}

	// Probe x=35, past the left stroke band (10 to 30). Fill-box
	// tiles start at 20, so x=35 is local 15/20 (blue); stroke-box
	// tiles start at 10, so x=35 is local 5/20 in the 30 to 50 tile
	// (red).
	fillBox, _ := ftPixel(t, ftPDF(t, "", body("fill-box")), 0.35, 0.5)
	if int(fillBox[2]) <= int(fillBox[0]) {
		t.Fatalf("fill-box at x=35: got %v, want blue-dominant", fillBox)
	}

	strokeBox, _ := ftPixel(t, ftPDF(t, "", body("stroke-box")), 0.35, 0.5)
	if int(strokeBox[0]) <= int(strokeBox[2]) {
		t.Fatalf("stroke-box at x=35: got %v, want red-dominant", strokeBox)
	}

	matchParent, _ := ftPixel(t, ftPDF(t, "", body("match-parent")), 0.35, 0.5)
	if matchParent != fillBox {
		t.Errorf("match-parent: got %v, want fill-box %v (documented degradation)", matchParent, fillBox)
	}

	bogus, _ := ftPixel(t, ftPDF(t, "", body("bogus-box")), 0.35, 0.5)
	if bogus != fillBox {
		t.Errorf("unknown origin: got %v, want fill-box %v", bogus, fillBox)
	}

	// A child declaration beats a value inherited from the svg
	// parent: stroke-box on svg, fill-box on rect stays blue at
	// x=35 (the fill-box phase).
	noOriginBody := `<svg width="100" height="100" viewBox="0 0 100 100">` + ftGradDefs +
		`<rect x="20" y="0" width="60" height="100" fill="url(#g)" stroke="#000000" stroke-width="20" ` +
		`fill-size="20px 100px" fill-repeat="repeat" fill-position="0 0"/></svg>`

	inherited, _ := ftPixel(t, ftPDF(t,
		"svg{fill-origin:stroke-box}rect{fill-origin:fill-box}", noOriginBody), 0.35, 0.5)

	if int(inherited[2]) <= int(inherited[0]) {
		t.Errorf("child fill-origin override: got %v, want blue-dominant fill-box", inherited)
	}
}

func TestPrintSVGFillTailPointLightFalloff(t *testing.T) {
	t.Parallel()

	pointBody := func(lightAttrs string) string {
		return `<svg width="60" height="60" viewBox="0 0 60 60">` +
			`<filter id="f"><feDiffuseLighting lighting-color="#ffffff" diffuseConstant="1">` +
			`<fePointLight ` + lightAttrs + `/></feDiffuseLighting></filter>` +
			`<rect width="60" height="60" fill="#ffffff" filter="url(#f)"/></svg>`
	}

	// Light above (12,12) at z=18. Near probe (12,12) sits almost
	// under the light (dot near 1, near white); far probe (48,48)
	// has dot about 0.32 (mid grey in linear blending).
	near, _ := ftPixel(t, ftPDF(t, "", pointBody(`x="12" y="12" z="18"`)), 0.2, 0.2)
	far, _ := ftPixel(t, ftPDF(t, "", pointBody(`x="12" y="12" z="18"`)), 0.8, 0.8)

	if int(near[0]) < 240 {
		t.Errorf("point light near probe: got %v, want near white", near)
	}

	if int(near[0]) < int(far[0])+40 {
		t.Errorf("point light falloff: near %v should sit well above far %v", near, far)
	}

	// Distant control is flat: near and far probes agree.
	distantBody := `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<filter id="f"><feDiffuseLighting lighting-color="#ffffff" diffuseConstant="1">` +
		`<feDistantLight azimuth="45" elevation="60"/></feDiffuseLighting></filter>` +
		`<rect width="60" height="60" fill="#ffffff" filter="url(#f)"/></svg>`

	dNear, _ := ftPixel(t, ftPDF(t, "", distantBody), 0.2, 0.2)
	dFar, _ := ftPixel(t, ftPDF(t, "", distantBody), 0.8, 0.8)

	diff := int(dNear[0]) - int(dFar[0])
	if diff < 0 {
		diff = -diff
	}

	if diff > 8 {
		t.Errorf("distant control should be flat: near %v far %v", dNear, dFar)
	}

	// Default and malformed light coordinates fall back to 0 in
	// ftLightNumber: z=0 makes the flat interior black.
	dark, _ := ftPixel(t, ftPDF(t, "", pointBody(`x="bogus" y="12" z="bogus"`)), 0.5, 0.5)
	if int(dark[0]) > 30 || int(dark[1]) > 30 || int(dark[2]) > 30 {
		t.Errorf("point light with bogus coordinates: got %v, want near black center", dark)
	}
}

func TestPrintSVGFillTailColorInterpolationFilters(t *testing.T) {
	t.Parallel()

	// One feDiffuseLighting primitive, distant light at elevation
	// 45, lighting-color #c0392b, diffuseConstant 1. Flat interior:
	// sRGB blending gives about (136,40,30); linearRGB blending
	// gives about (165,48,34). The red channel separates them.
	body := `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<filter id="f"><feDiffuseLighting lighting-color="#c0392b" diffuseConstant="1">` +
		`<feDistantLight azimuth="45" elevation="45"/></feDiffuseLighting></filter>` +
		`<rect width="60" height="60" fill="#ffffff" filter="url(#f)"/></svg>`

	srgbPx, _ := ftPixel(t, ftPDF(t, "feDiffuseLighting{color-interpolation-filters:sRGB}", body), 0.5, 0.5)
	if !ftNear(srgbPx, [3]byte{136, 40, 30}, 18) {
		t.Errorf("primitive sRGB: got %v, want about (136,40,30)", srgbPx)
	}

	linearPx, _ := ftPixel(t, ftPDF(t, "feDiffuseLighting{color-interpolation-filters:linearRGB}", body), 0.5, 0.5)
	if !ftNear(linearPx, [3]byte{165, 48, 34}, 18) {
		t.Errorf("primitive linearRGB: got %v, want about (165,48,34)", linearPx)
	}

	if int(linearPx[0]) < int(srgbPx[0])+12 {
		t.Errorf("linearRGB midpoint %v should sit well above sRGB %v", linearPx, srgbPx)
	}

	// No declaration: upstream leaves the attribute unwritten and
	// the raster default is linearRGB. Batch 7 landed declaration
	// provenance (ColorInterpolationFiltersSet in
	// internal/layout/style.go, bake gated in layout_svg.go), so
	// the undeclared PDF default now reads linear, matching the
	// explicit linearRGB case above.
	defPx, _ := ftPixel(t, ftPDF(t, "", body), 0.5, 0.5)
	if !ftNear(defPx, linearPx, 6) {
		t.Errorf("default interpolation: got %v, want linear default %v", defPx, linearPx)
	}

	svgFillTailCheckColorFallback(t, body, srgbPx, linearPx)
}

// svgFillTailCheckColorFallback pins filter-element fallback,
// primitive precedence, malformed preservation and the
// authored-attribute and standalone raster paths.
func svgFillTailCheckColorFallback(t *testing.T, body string, srgbPx, linearPx [3]byte) {
	t.Helper()

	// Filter-element fallback, then primitive wins over filter.
	filterSRGB, _ := ftPixel(t, ftPDF(t, "filter{color-interpolation-filters:sRGB}", body), 0.5, 0.5)
	if !ftNear(filterSRGB, srgbPx, 6) {
		t.Errorf("filter-element sRGB fallback: got %v, want sRGB %v", filterSRGB, srgbPx)
	}

	primWins, _ := ftPixel(t, ftPDF(t,
		"filter{color-interpolation-filters:sRGB}feDiffuseLighting{color-interpolation-filters:linearRGB}",
		body), 0.5, 0.5)

	if !ftNear(primWins, linearPx, 6) {
		t.Errorf("primitive over filter: got %v, want linear %v", primWins, linearPx)
	}

	// Malformed second declaration must not replace the valid one.
	malformed, _ := ftPixel(t, ftPDF(t,
		"feDiffuseLighting{color-interpolation-filters:linearRGB;color-interpolation-filters:bogus}",
		body), 0.5, 0.5)

	if !ftNear(malformed, linearPx, 6) {
		t.Errorf("malformed interpolation: got %v, want linear %v", malformed, linearPx)
	}

	// Authored attribute on the primitive, no CSS.
	attrBody := `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<filter id="f"><feDiffuseLighting lighting-color="#c0392b" diffuseConstant="1" color-interpolation-filters="sRGB">` +
		`<feDistantLight azimuth="45" elevation="45"/></feDiffuseLighting></filter>` +
		`<rect width="60" height="60" fill="#ffffff" filter="url(#f)"/></svg>`

	attrPx, _ := ftPixel(t, ftPDF(t, "", attrBody), 0.5, 0.5)
	if !ftNear(attrPx, srgbPx, 6) {
		t.Errorf("authored sRGB attribute: got %v, want sRGB %v", attrPx, srgbPx)
	}

	// Standalone raster path: upstream interpolationOf reads the
	// style declaration before the attribute on the same primitive.
	// Direct Rasterize keeps the style attribute the HTML serializer
	// would have dropped.
	styleFirst := `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<filter id="f"><feDiffuseLighting lighting-color="#c0392b" diffuseConstant="1" ` +
		`color-interpolation-filters="sRGB" style="color-interpolation-filters:linearRGB">` +
		`<feDistantLight azimuth="45" elevation="45"/></feDiffuseLighting></filter>` +
		`<rect width="60" height="60" fill="#ffffff" filter="url(#f)"/></svg>`

	directPx, _ := ftPNGPixel(t, []byte(styleFirst), 0.5, 0.5)
	if int(directPx[0]) < int(srgbPx[0])+12 {
		t.Errorf("style-before-attribute: got %v, want linear well above sRGB %v", directPx, srgbPx)
	}
}
