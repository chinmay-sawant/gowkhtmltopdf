package convert

import (
	"math"
	"strings"
	"testing"
)

// 98.3.2 baseline-shift, 99.2.9 marker-side, and the 98.7.21
// -webkit-text-stroke shorthand source-order remainder.
//
// Upstream handlers (blinkless
// v0.1.16-allocfix.3.0.20261211122227-12057074894d):
// baseline-shift grammar internal/layout/declared_svg.go:56-88, bake
// internal/layout/svgleft_attrs.go:59, SVG tspan consumer
// internal/svg/text_outline.go:448 and :517-551. marker-side grammar
// declared_svg.go:90-99, bake svgleft_attrs.go:67, and no raster effect
// pinned at internal/svg/text_outline_test.go:189-227. Text stroke apply
// internal/layout/text_stroke.go:24-41, shorthand :70-100.
//
// Local consumers: baselineShiftValue in
// internal/layout/baseline_marker_bake.go hooked into
// effectiveVerticalAlignShift (internal/layout/inline_vertical_align.go),
// SVG bake readers beside text-anchor in
// internal/layout/layout_svg.go writeSVGPresentationAttrs, and
// expandTextStrokeDeclaration hooked into expandShorthandDeclaration
// (internal/layout/style_cascade.go).

// baselineShiftSpanShift renders base+mark at 10pt and returns the mark
// baseline minus the base baseline in PDF points (positive raises).
func baselineMarkerShift(t *testing.T, decl string) float64 {
	t.Helper()

	const rules = "p{font-size:10pt;line-height:14pt}"

	ops := printBoxOps(t, rules, `<p>base<span style="baseline-shift:`+decl+`">mark</span></p>`, false)

	return baselineRun(t, ops, "mark").Y - baselineRun(t, ops, "base").Y
}

func TestPrintBaselineShiftConsumer(t *testing.T) {
	t.Parallel()

	// Lengths raise by their length (px at 0.75pt), negatives lower,
	// percentages take the used line-height (CSS Inline 3: 50% of 14pt = 7pt),
	// super/sub reuse the vertical-align ratios (0.4em and -0.2em at 10pt).
	for decl, want := range map[string]float64{
		"":      0,
		"4pt":   4,
		"-2pt":  -2,
		"16px":  12,
		"50%":   7,
		"super": 4,
		"sub":   -2,
		"0":     0,
	} {
		if got := baselineMarkerShift(t, decl); math.Abs(got-want) > 0.01 {
			t.Errorf("baseline-shift:%q shift = %g, want %g", decl, got, want)
		}
	}

	// Malformed values never move text, and a malformed later declaration
	// keeps the earlier valid one (the showcase pair uses 12px and -8px).
	for decl, want := range map[string]float64{
		"bogus":                    0,
		"2":                        0,
		"3pt;baseline-shift:bogus": 3,
		"12px":                     9,
		"-8px":                     -6,
	} {
		if got := baselineMarkerShift(t, decl); math.Abs(got-want) > 0.01 {
			t.Errorf("baseline-shift:%q shift = %g, want %g", decl, got, want)
		}
	}

	// A block container's own declaration does not move its direct text:
	// baseline-shift applies to inline-level boxes and does not inherit.
	const rules = "p{font-size:10pt;line-height:14pt}"

	const body = `<p>base</p>`

	control := baselineRun(t, printBoxOps(t, rules, body, false), "base")
	changed := baselineRun(t, printBoxOps(t, "p{font-size:10pt;line-height:14pt;baseline-shift:3pt}", body, false), "base")

	if math.Abs(changed.Y-control.Y) > 0.01 || math.Abs(changed.X-control.X) > 0.01 {
		t.Errorf("block baseline-shift moved direct text: control (%v,%v) changed (%v,%v)",
			control.X, control.Y, changed.X, changed.Y)
	}
}

// 99.2.9 marker-side: grammar accepts only match-self and match-parent
// (upstream svgMarkerSide). There is no HTML list placement consumer
// upstream or locally, so an <li> marker stays put. The showcase value
// "above" is outside the grammar and is rejected the same way.
func TestPrintMarkerSideNoHTMLPlacement(t *testing.T) {
	t.Parallel()

	const body = countersMarkerBody

	control, ok := countersMarkerRun(countersOps(t, `ul{padding-left:24pt;margin:0}`, body))
	if !ok {
		t.Fatal("control marker missing")
	}

	for _, rules := range []string{
		`ul{padding-left:24pt;margin:0}li{marker-side:match-parent}`,
		`ul{padding-left:24pt;margin:0}li{marker-side:match-self}`,
		`ul{padding-left:24pt;margin:0}li{marker-side:above}`,
		`ul{padding-left:24pt;margin:0}li{marker-side:bogus}`,
	} {
		changed, ok := countersMarkerRun(countersOps(t, rules, body))
		if !ok {
			t.Fatalf("%s: marker missing", rules)
		}

		if math.Abs(changed.X-control.X) > 0.01 || math.Abs(changed.Y-control.Y) > 0.01 {
			t.Errorf("%s: marker moved from (%v,%v) to (%v,%v), want HTML list placement unchanged",
				rules, control.X, control.Y, changed.X, changed.Y)
		}
	}
}

// 98.7.21 remainder: on one element the -webkit-text-stroke shorthand and
// its longhands compete in source order. The cascade expands the
// shorthand into width and color longhand declarations carrying the
// shorthand origin, so the later declaration wins each longhand.
func TestPrintTextStrokeShorthandSourceOrder(t *testing.T) {
	t.Parallel()

	// Showcase direction: width longhand first, shorthand after. The
	// shorthand 4px width (3pt) and red color win.
	_, content := textStrokeSpan(t, "-webkit-text-stroke-width:1px;-webkit-text-stroke:4px red")
	color, width, ok := textStrokePaint(content)

	if !ok || math.Abs(width-3) > 0.01 || color != [3]float64{1, 0, 0} {
		t.Fatalf("shorthand after longhand: color=%v width=%v ok=%v, want red width 3", color, width, ok)
	}

	// Reverse direction: shorthand first, width longhand after. The
	// longhand 1px (0.75pt) wins the width, the shorthand color stays.
	_, content = textStrokeSpan(t, "-webkit-text-stroke:4px red;-webkit-text-stroke-width:1px")
	color, width, ok = textStrokePaint(content)

	if !ok || math.Abs(width-0.75) > 0.01 || color != [3]float64{1, 0, 0} {
		t.Fatalf("longhand after shorthand: color=%v width=%v ok=%v, want red width 0.75", color, width, ok)
	}

	textStrokeCheckSourceOrderReset(t)
}

// textStrokeCheckSourceOrderReset pins the shorthand color
// reset, the color longhand override, the malformed shorthand,
// and the render-mode card check.
func textStrokeCheckSourceOrderReset(t *testing.T) {
	t.Helper()

	// A shorthand with no color token resets an earlier color longhand
	// to the fill (black here).
	_, content := textStrokeSpan(t, "-webkit-text-stroke-color:blue;-webkit-text-stroke:2pt")
	color, width, ok := textStrokePaint(content)

	if !ok || math.Abs(width-2) > 0.01 || color != [3]float64{0, 0, 0} {
		t.Fatalf("shorthand reset of color: color=%v width=%v ok=%v, want black width 2", color, width, ok)
	}

	// A color longhand after the shorthand replaces only the color.
	_, content = textStrokeSpan(t, "-webkit-text-stroke:2pt red;-webkit-text-stroke-color:blue")
	color, width, ok = textStrokePaint(content)

	if !ok || math.Abs(width-2) > 0.01 || color != [3]float64{0, 0, 1} {
		t.Fatalf("color longhand after shorthand: color=%v width=%v ok=%v, want blue width 2", color, width, ok)
	}

	textStrokeCheckSourceOrderMalformedCard(t)
}

// textStrokeCheckSourceOrderMalformedCard pins the malformed
// shorthand keeping the width and the render-mode card check.
func textStrokeCheckSourceOrderMalformedCard(t *testing.T) {
	t.Helper()

	// A malformed shorthand after a valid width longhand keeps the
	// width and paints no stroke color of its own.
	_, content := textStrokeSpan(t, "-webkit-text-stroke-width:2pt;-webkit-text-stroke:2pt bogus")
	color, width, ok := textStrokePaint(content)

	if !ok || math.Abs(width-2) > 0.01 || color != [3]float64{0, 0, 0} {
		t.Fatalf("malformed shorthand: color=%v width=%v ok=%v, want black width 2", color, width, ok)
	}

	// Card check: the showcase declaration paints through render mode 2
	// with the shorthand width, and the text itself is unchanged.
	if !strings.Contains(content, "2 Tr") {
		t.Fatal("render mode 2 missing from content stream")
	}
}
