//nolint:all // inline SVG bake probes for baseline-shift and marker-side
package layout

import (
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// serializeSVGForTest resolves styles for src and serializes its first
// <svg> subtree the way buildInlineSVG does.
func serializeSVGForTest(t *testing.T, src, sheetSrc string) string {
	t.Helper()

	root := mustParse(t, src)
	sheets := []*css.Stylesheet{sheet(t, sheetSrc)}
	styles := resolveStyles(root, sheets, "print", 500, 800)
	eng := &engine{styles: styles, scale: 1}

	var svgNode *html.Node

	root.Walk(func(node *html.Node) {
		if svgNode == nil && node.Type == html.ElementNode && node.Name == "svg" {
			svgNode = node
		}
	})

	if svgNode == nil {
		t.Fatal("svg missing")
	}

	return string(eng.serializeInlineSVG(svgNode))
}

// 98.3.2 baseline-shift and 99.2.9 marker-side: cascaded values bake onto
// SVG text and marked-shape elements as presentation attributes, beside
// the text-anchor bake in writeSVGPresentationAttrs. This mirrors
// upstream writeSVGLeftoverAttrs (blinkless internal/layout/
// svgleft_attrs.go:59 and :67). The pinned canvas rasterizer has no case
// for either attribute, so the effect is in the serialized SVG only.
func TestSVGBaselineMarkerBake(t *testing.T) {
	t.Parallel()

	inline := serializeSVGForTest(t, `<html><body>
<svg width="300" height="60"><text x="5" y="40" style="baseline-shift:super">a<tspan style="baseline-shift:-2px">b</tspan></text>
<path d="M10 20 L150 20" style="marker-side:match-parent"/></svg>
</body></html>`, `body{margin:0}`)

	for _, want := range []string{`baseline-shift="super"`, `baseline-shift="-2px"`, `marker-side="match-parent"`} {
		if !strings.Contains(inline, want) {
			t.Errorf("inline bake missing %s in %s", want, inline)
		}
	}

	sheetBaked := serializeSVGForTest(t, `<html><body>
<svg width="300" height="60"><text x="5" y="40">a</text><rect x="10" y="10" width="20" height="20"/></svg>
</body></html>`, `body{margin:0}text{baseline-shift:3pt}rect{marker-side:match-self}`)

	for _, want := range []string{`baseline-shift="3pt"`, `marker-side="match-self"`} {
		if !strings.Contains(sheetBaked, want) {
			t.Errorf("stylesheet bake missing %s in %s", want, sheetBaked)
		}
	}

	// Invalid values never bake: above/below are outside the grammar.
	invalid := serializeSVGForTest(t, `<html><body>
<svg width="300" height="60"><text x="5" y="40" style="baseline-shift:bogus">a</text>
<path d="M10 20 L150 20" style="marker-side:above"/></svg>
</body></html>`, `body{margin:0}`)

	if strings.Contains(invalid, "baseline-shift=") || strings.Contains(invalid, "marker-side=") {
		t.Errorf("invalid values baked an attribute: %s", invalid)
	}
}
