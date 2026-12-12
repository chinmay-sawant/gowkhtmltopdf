package layout

import "testing"

// 98.7.22 -webkit-text-stroke-color. Upstream grammar and storage:
// blinkless internal/layout/text_stroke.go:32-33 (longhand arm),
// :53-66 (setTextStrokeColor: currentcolor clears, <color> stores,
// anything else leaves the previous value). The paint resolution hook
// resolvedTextStrokeColor mirrors upstream withTextStroke at
// text_stroke.go:162-166: a stored color wins, unset follows the fill.
func TestTextStrokeColorResolution(t *testing.T) {
	t.Parallel()

	style := initialStyle()
	style.Color = [3]float64{1, 0, 0} // fill red

	if !applyTextStrokeColorProps(&style, textStrokeColorProperty, "#0000ff", 12, nil, nil, false) {
		t.Fatal("color group did not claim -webkit-text-stroke-color")
	}

	if !style.TextStrokeColorSet || style.TextStrokeColor != [3]float64{0, 0, 1} {
		t.Fatalf("stored stroke color = %v set=%v, want blue set", style.TextStrokeColor, style.TextStrokeColorSet)
	}

	// Two-color case: fill red stays red, stroke resolves blue.
	if got := resolvedTextStrokeColor(&style, style.Color); got != [3]float64{0, 0, 1} {
		t.Errorf("resolved stroke = %v, want blue [0 0 1]", got)
	}

	if style.Color != [3]float64{1, 0, 0} {
		t.Errorf("fill changed: %v, want red [1 0 0]", style.Color)
	}

	// currentcolor clears the stored color so the stroke follows the fill.
	applyTextStrokeColorProps(&style, textStrokeColorProperty, "currentColor", 12, nil, nil, false)

	if style.TextStrokeColorSet {
		t.Fatalf("currentcolor must clear TextStrokeColorSet")
	}

	if got := resolvedTextStrokeColor(&style, style.Color); got != [3]float64{1, 0, 0} {
		t.Errorf("currentcolor resolved = %v, want fill red [1 0 0]", got)
	}
}

// Malformed values preserve the earlier valid declaration, both at the
// apply arm and at the cascade-valid gate that picks the winner.
func TestTextStrokeColorMalformedPreservesValid(t *testing.T) {
	t.Parallel()

	style := initialStyle()
	applyTextStrokeColorProps(&style, textStrokeColorProperty, "blue", 12, nil, nil, false)

	for _, bad := range []string{"bogus", "red blue", "1px", "", "0 0 1"} {
		applyTextStrokeColorProps(&style, textStrokeColorProperty, bad, 12, nil, nil, false)

		if !style.TextStrokeColorSet || style.TextStrokeColor != [3]float64{0, 0, 1} {
			t.Errorf("after %q: stroke = %v set=%v, want earlier blue kept",
				bad, style.TextStrokeColor, style.TextStrokeColorSet)
		}
	}

	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"blue", true},
		{"#00f", true},
		{"rgb(0, 0, 255)", true},
		{"currentcolor", true},
		{"inherit", true},
		{"var(--stroke)", true},
		{"bogus", false},
		{"red blue", false},
		{"1px", false},
		{"", false},
	} {
		if got := validTextStrokeColorCascadeValue(tc.value); got != tc.want {
			t.Errorf("validTextStrokeColorCascadeValue(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}

	if applyTextStrokeColorProps(&style, "color", "red", 12, nil, nil, false) {
		t.Error("stroke color group claimed the color property")
	}
}

// Inheritance and CSS-wide keywords, plus the real cascade dispatch
// through applyRestProps with a red fill and a blue stroke.
func TestTextStrokeColorInheritAndCascade(t *testing.T) {
	t.Parallel()

	parent := initialStyle()
	applyTextStrokeColorProps(&parent, textStrokeColorProperty, "#0000ff", 12, nil, nil, false)

	child := initialStyle()
	inheritProps(&child, &parent, map[string]string{})

	if !child.TextStrokeColorSet || child.TextStrokeColor != [3]float64{0, 0, 1} {
		t.Fatalf("inherited stroke = %v set=%v, want parent blue", child.TextStrokeColor, child.TextStrokeColorSet)
	}

	// Child override wins over the inherited copy.
	applyTextStrokeColorProps(&child, textStrokeColorProperty, "#00ff00", 12, nil, &parent, true)

	if child.TextStrokeColor != [3]float64{0, 1, 0} {
		t.Errorf("child override = %v, want green [0 1 0]", child.TextStrokeColor)
	}

	// Explicit inherit copies the parent; initial clears to currentcolor.
	applyTextStrokeColorProps(&child, textStrokeColorProperty, "inherit", 12, nil, &parent, true)

	if child.TextStrokeColor != [3]float64{0, 0, 1} || !child.TextStrokeColorSet {
		t.Errorf("inherit = %v set=%v, want parent blue", child.TextStrokeColor, child.TextStrokeColorSet)
	}

	applyTextStrokeColorProps(&child, textStrokeColorProperty, resetInitial, 12, nil, &parent, true)

	if child.TextStrokeColorSet {
		t.Errorf("initial must clear TextStrokeColorSet, got %v", child.TextStrokeColor)
	}

	// Real dispatch: red fill, blue stroke, both in one declaration block.
	ctx := &styleContext{ctx: t.Context(), viewportW: 800}
	cascaded := initialStyle()
	applyRestProps(&cascaded, map[string]string{
		"color":                     "#ff0000",
		textStrokeColorProperty:     "#0000ff",
		"-webkit-text-stroke":       "bogus tokens here",
		"-webkit-text-stroke-width": "2pt",
	}, ctx, nil)

	if cascaded.Color != [3]float64{1, 0, 0} {
		t.Errorf("cascade fill = %v, want red [1 0 0]", cascaded.Color)
	}

	if got := resolvedTextStrokeColor(&cascaded, cascaded.Color); got != [3]float64{0, 0, 1} {
		t.Errorf("cascade resolved stroke = %v, want blue [0 0 1]", got)
	}

	if cascaded.TextStrokeWidth != 2 {
		t.Errorf("cascade stroke width = %v, want 2pt kept after bogus shorthand", cascaded.TextStrokeWidth)
	}
}
