package layout

import "testing"

// 98.7.17 text-rendering. Upstream blinkless: accepted values and
// canonical camelCase at internal/layout/layout_svg.go:792-805
// (svgBakeTextRendering), storage on declaredStyle.TextRendering at
// declared_fields.go:95-96, inherited at declared_fields.go:525-527
// and declared_svg.go:18-19. No upstream consumer toggles kerning,
// ligatures, or layout quality: the only upstream consumer bakes the
// value into serialized SVG (layout_svg.go:598-602), and upstream
// pins identical raster bytes for the non-auto values
// (internal/svg/text_outline_test.go:188-224). These tests therefore
// pin storage, validation, inheritance, and malformed handling only;
// the PDF no-effect proof lives in
// internal/convert/blinkless_text_rendering_test.go.
func TestTextRenderingGrammar(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		value string
		want  string
	}{
		{"auto", textRenderingAuto},
		{"AUTO", textRenderingAuto},
		{" optimizeSpeed ", textRenderingOptimizeSpeed},
		{"OPTIMIZESPEED", textRenderingOptimizeSpeed},
		{"optimizeLegibility", textRenderingOptimizeLegibility},
		{"OptimizeLegibility", textRenderingOptimizeLegibility},
		{"geometricPrecision", textRenderingGeometricPrecision},
		{"GEOMETRICPRECISION", textRenderingGeometricPrecision},
	} {
		got, ok := parseTextRenderingValue(tc.value)

		if !ok || got != tc.want {
			t.Errorf("parseTextRenderingValue(%q) = %q, %v; want %q, true", tc.value, got, ok, tc.want)
		}
	}

	for _, bad := range []string{"", "bogus", "optimize-speed", "legibility", "auto speed"} {
		if _, ok := parseTextRenderingValue(bad); ok {
			t.Errorf("parseTextRenderingValue(%q) accepted, want rejected", bad)
		}
	}

	if got := initialStyle().TextRendering; got != textRenderingAuto {
		t.Errorf("initial TextRendering = %q, want %q", got, textRenderingAuto)
	}
}

func TestTextRenderingMalformedPreservesValid(t *testing.T) {
	t.Parallel()

	style := initialStyle()

	if !applyTextRenderingProps(&style, textRenderingProperty, "optimizeLegibility", 12, nil, nil, false) {
		t.Fatal("text-rendering group did not claim the property")
	}

	if style.TextRendering != textRenderingOptimizeLegibility {
		t.Fatalf("stored = %q, want %q", style.TextRendering, textRenderingOptimizeLegibility)
	}

	for _, bad := range []string{"bogus", "", "optimize-speed"} {
		applyTextRenderingProps(&style, textRenderingProperty, bad, 12, nil, nil, false)

		if style.TextRendering != textRenderingOptimizeLegibility {
			t.Errorf("after %q: stored = %q, want earlier %q kept", bad, style.TextRendering, textRenderingOptimizeLegibility)
		}
	}

	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"auto", true},
		{"optimizeSpeed", true},
		{"optimizeLegibility", true},
		{"geometricPrecision", true},
		{"inherit", true},
		{"var(--tr)", true},
		{"bogus", false},
		{"", false},
	} {
		if got := validTextRenderingCascadeValue(tc.value); got != tc.want {
			t.Errorf("validTextRenderingCascadeValue(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}

	if applyTextRenderingProps(&style, "color", "red", 12, nil, nil, false) {
		t.Error("text-rendering group claimed the color property")
	}
}

func TestTextRenderingInheritAndCascade(t *testing.T) {
	t.Parallel()

	parent := initialStyle()
	applyTextRenderingProps(&parent, textRenderingProperty, "geometricPrecision", 12, nil, nil, false)

	child := initialStyle()
	inheritProps(&child, &parent, map[string]string{})

	if child.TextRendering != textRenderingGeometricPrecision {
		t.Fatalf("inherited = %q, want %q", child.TextRendering, textRenderingGeometricPrecision)
	}

	// Child override wins over the inherited copy.
	applyTextRenderingProps(&child, textRenderingProperty, "optimizeSpeed", 12, nil, &parent, true)

	if child.TextRendering != textRenderingOptimizeSpeed {
		t.Errorf("child override = %q, want %q", child.TextRendering, textRenderingOptimizeSpeed)
	}

	// CSS-wide keywords: inherit and unset take the parent, initial
	// and revert take auto.
	for _, kw := range []string{"inherit", resetUnset} {
		applyTextRenderingProps(&child, textRenderingProperty, kw, 12, nil, &parent, true)

		if child.TextRendering != textRenderingGeometricPrecision {
			t.Errorf("%s = %q, want parent %q", kw, child.TextRendering, textRenderingGeometricPrecision)
		}
	}

	for _, kw := range []string{resetInitial, "revert"} {
		applyTextRenderingProps(&child, textRenderingProperty, kw, 12, nil, &parent, true)

		if child.TextRendering != textRenderingAuto {
			t.Errorf("%s = %q, want initial %q", kw, child.TextRendering, textRenderingAuto)
		}
	}

	// Real dispatch through applyRestProps, valid and malformed.
	ctx := &styleContext{ctx: t.Context(), viewportW: 800}

	cascaded := initialStyle()
	applyRestProps(&cascaded, map[string]string{textRenderingProperty: "OPTIMIZELEGIBILITY"}, ctx, nil)

	if cascaded.TextRendering != textRenderingOptimizeLegibility {
		t.Errorf("cascade stored = %q, want canonical %q", cascaded.TextRendering, textRenderingOptimizeLegibility)
	}

	// validCascadeValue is the gate that keeps a malformed later
	// declaration from replacing the earlier valid winner.
	if validCascadeValue(textRenderingProperty, "bogus") {
		t.Error("validCascadeValue accepted bogus text-rendering")
	}

	if validCascadeValue(textStrokeColorProperty, "bogus") {
		t.Error("validCascadeValue accepted bogus -webkit-text-stroke-color")
	}
}
