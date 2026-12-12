//nolint:all // draft stepping plan probes and SVG bake serialization checks
package layout

import (
	"math"
	"strings"
	"testing"
)

// blockStepPlan unit probes: 24px is 18pt at scale 1, so a 10pt box
// rounds up to 18pt (delta 8), a 20pt box rounds down or nearest to
// 18pt (delta -2), and a 30pt box rounds nearest up to 36pt.
func TestBlockStepPlan(t *testing.T) {
	t.Parallel()

	eng := &engine{scale: 1}

	cases := []struct {
		name               string
		style              *ResolvedStyle
		boxH, chrome       float64
		wantBefore, wantAf float64
		wantGrowth         float64
		wantInside, wantOK bool
	}{
		{
			name:  "up margin center default",
			style: styleWithBlockStep("block-step-size:24px"),
			boxH:  10, chrome: 0,
			wantBefore: 4, wantAf: 4, wantOK: true,
		},
		{
			name:  "up margin start",
			style: styleWithBlockStep("block-step-size:24px;block-step-align:start"),
			boxH:  10, chrome: 0,
			wantBefore: 0, wantAf: 8, wantOK: true,
		},
		{
			name:  "up margin end",
			style: styleWithBlockStep("block-step-size:24px;block-step-align:end"),
			boxH:  10, chrome: 0,
			wantBefore: 8, wantAf: 0, wantOK: true,
		},
		{
			name:  "down margin start shrinks",
			style: styleWithBlockStep("block-step-size:24px;block-step-align:start;block-step-round:down"),
			boxH:  20, chrome: 0,
			wantBefore: 0, wantAf: -2, wantOK: true,
		},
		{
			name:  "nearest down side",
			style: styleWithBlockStep("block-step-size:24px;block-step-align:start;block-step-round:nearest"),
			boxH:  20, chrome: 0,
			wantBefore: 0, wantAf: -2, wantOK: true,
		},
		{
			name:  "nearest up side",
			style: styleWithBlockStep("block-step-size:24px;block-step-align:start;block-step-round:nearest"),
			boxH:  30, chrome: 0,
			wantBefore: 0, wantAf: 6, wantOK: true,
		},
		{
			name:  "nearest tie goes up",
			style: styleWithBlockStep("block-step-size:24px;block-step-align:start;block-step-round:nearest"),
			boxH:  27, chrome: 0,
			wantBefore: 0, wantAf: 9, wantOK: true,
		},
		{
			name:  "padding insert grows box",
			style: styleWithBlockStep("block-step-size:24px;block-step-insert:padding-box;block-step-align:start"),
			boxH:  10, chrome: 0,
			wantBefore: 0, wantAf: 8, wantGrowth: 8, wantInside: true, wantOK: true,
		},
		{
			name:  "shrink clamps at chrome",
			style: styleWithBlockStep("block-step-size:24px;block-step-insert:padding-box;block-step-align:start;block-step-round:down"),
			boxH:  20, chrome: 19,
			wantBefore: 0, wantAf: -1, wantGrowth: -1, wantInside: true, wantOK: true,
		},
		{
			name:  "none size",
			style: styleWithBlockStep("block-step-size:none"),
			boxH:  10,
		},
		{
			name:  "zero size",
			style: styleWithBlockStep("block-step-size:0"),
			boxH:  10,
		},
		{
			name:  "no declarations",
			style: &ResolvedStyle{FontSize: 12},
			boxH:  10,
		},
		{
			name:  "already on a multiple",
			style: styleWithBlockStep("block-step-size:24px"),
			boxH:  36, chrome: 0,
			wantBefore: 0, wantAf: 0,
		},
		{
			name:  "auto align follows align-self start for margin-box",
			style: styleWithBlockStepAlignSelf("block-step-size:24px", RubyAlignStart),
			boxH:  10, chrome: 0,
			wantBefore: 0, wantAf: 8, wantOK: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			before, after, growth, inside, ok := eng.blockStepPlan(tc.style, tc.boxH, tc.boxH, tc.chrome)
			if ok != tc.wantOK || inside != tc.wantInside {
				t.Fatalf("ok=%v inside=%v, want ok=%v inside=%v", ok, inside, tc.wantOK, tc.wantInside)
			}

			if math.Abs(before-tc.wantBefore) > 0.01 || math.Abs(after-tc.wantAf) > 0.01 ||
				math.Abs(growth-tc.wantGrowth) > 0.01 {
				t.Errorf("before=%v after=%v growth=%v, want %v/%v/%v",
					before, after, growth, tc.wantBefore, tc.wantAf, tc.wantGrowth)
			}
		})
	}
}

func styleWithBlockStep(decls string) *ResolvedStyle {
	style := &ResolvedStyle{FontSize: 12}

	for _, decl := range strings.Split(decls, ";") {
		kv := strings.SplitN(decl, ":", 2)
		applyDraftProps(style, strings.TrimSpace(kv[0]), strings.TrimSpace(kv[1]), 12, nil, nil, false)
	}

	return style
}

func styleWithBlockStepAlignSelf(decls, alignSelf string) *ResolvedStyle {
	style := styleWithBlockStep(decls)
	style.AlignSelf = alignSelf

	return style
}

// 98.7.17 text-rendering: non-auto values bake onto SVG text content
// elements in canonical camelCase; auto and bogus values bake
// nothing. An authored presentation attribute wins over the bake.
func TestSVGTextRenderingBake(t *testing.T) {
	t.Parallel()

	for value, want := range map[string]string{
		"optimizeSpeed":      `text-rendering="optimizeSpeed"`,
		"optimizeLegibility": `text-rendering="optimizeLegibility"`,
		"geometricPrecision": `text-rendering="geometricPrecision"`,
		"OPTIMIZELEGIBILITY": `text-rendering="optimizeLegibility"`,
	} {
		out := serializeSVGForTest(t, `<html><body>
<svg width="200" height="40"><text x="5" y="30" style="text-rendering:`+value+`">a</text></svg>
</body></html>`, `body{margin:0}`)

		if !strings.Contains(out, want) {
			t.Errorf("text-rendering:%s bake missing %s in %s", value, want, out)
		}
	}

	// Inheritance: the typed field inherits from an SVG ancestor and
	// from a stylesheet rule; tspan and textpath bake too.
	inherited := serializeSVGForTest(t, `<html><body>
<svg width="200" height="40" style="text-rendering:geometricPrecision"><text x="5" y="30">a<tspan>b</tspan></text></svg>
</body></html>`, `body{margin:0}`)

	if strings.Count(inherited, `text-rendering="geometricPrecision"`) < 2 {
		t.Errorf("inherited text-rendering bake missing on text/tspan: %s", inherited)
	}

	// Auto and bogus bake nothing.
	none := serializeSVGForTest(t, `<html><body>
<svg width="200" height="40"><text x="5" y="30" style="text-rendering:auto">a</text>
<text x="5" y="30" style="text-rendering:bogus">b</text></svg>
</body></html>`, `body{margin:0}`)

	if strings.Contains(none, "text-rendering=") {
		t.Errorf("auto/bogus text-rendering baked an attribute: %s", none)
	}

	// An authored attribute wins over the cascaded bake.
	authored := serializeSVGForTest(t, `<html><body>
<svg width="200" height="40"><text x="5" y="30" text-rendering="optimizeSpeed" style="text-rendering:geometricPrecision">a</text></svg>
</body></html>`, `body{margin:0}`)

	if !strings.Contains(authored, `text-rendering="optimizeSpeed"`) ||
		strings.Contains(authored, `text-rendering="geometricPrecision"`) {
		t.Errorf("authored text-rendering should win: %s", authored)
	}
}

// 99.2.9 marker-side: grammar is match-self and match-parent only.
// Both bake verbatim on marked shapes; a shape inherits the value
// from an SVG ancestor (match-parent) unless it declares its own
// (match-self). The canvas ignores the attribute, so this pins the
// serialization level only. The existing bake test in
// baseline_marker_bake_test.go pins direct declarations and the
// rejected above value; this test adds the inheritance arm.
func TestSVGMarkerSideInheritanceBake(t *testing.T) {
	t.Parallel()

	out := serializeSVGForTest(t, `<html><body>
<svg width="200" height="60"><g style="marker-side:match-parent"><rect x="5" y="5" width="20" height="20"/><path d="M10 40 L60 40" style="marker-side:match-self"/></g></svg>
</body></html>`, `body{margin:0}`)

	if !strings.Contains(out, `marker-side="match-parent"`) {
		t.Errorf("inherited marker-side match-parent missing: %s", out)
	}

	if !strings.Contains(out, `marker-side="match-self"`) {
		t.Errorf("own marker-side match-self missing: %s", out)
	}

	// A non-shape element does not take the bake even with a valid
	// value, and an invalid value never bakes on a shape.
	plain := serializeSVGForTest(t, `<html><body>
<svg width="200" height="60"><text x="5" y="30" style="marker-side:match-parent">a</text><rect x="5" y="5" width="20" height="20" style="marker-side:above"/></svg>
</body></html>`, `body{margin:0}`)

	if strings.Contains(plain, "marker-side=") {
		t.Errorf("marker-side baked where it must not: %s", plain)
	}
}
