package convert

import (
	"strconv"
	"strings"
	"testing"
)

// 98.7.22 -webkit-text-stroke-color (wave 100.10).
//
// Two-color case: fill red, stroke blue. The stroke color must reach
// the PDF content stream as the stroking color (RG operator) with
// text render mode 2 (fill + stroke, Tr) and a positive line width
// (w), while the fill stays red (rg operator and PageOps text color).
// The width comes from the companion -webkit-text-stroke-width
// handler (internal/layout/text_stroke.go); the color resolution is
// resolvedTextStrokeColor in internal/layout/text_stroke_color.go,
// called by withTextStroke at text_stroke.go:157. The layout-level
// resolution proof is TestTextStrokeColorResolution in
// internal/layout/text_stroke_color_test.go.
//
// strokeColorContent renders decls on one span and returns the
// inflated content stream plus the page ops for the same rules.
func strokeColorContent(t *testing.T, decl string) string {
	t.Helper()

	const rules = "span{font-size:14pt;"

	content := fontSelContent(t, rules+decl+"}", "<span>ink</span>")

	ops := textPaintOps(t, decl, "ink")
	if len(ops.Texts) != 1 {
		t.Fatalf("%s: want one text run, got %v", decl, ops.Texts)
	}

	return content
}

// strokeWidthNearTr parses the numeric width token in the stream
// segment between the stroking-color operator at rgIdx and the
// following "2 Tr" render-mode operator.
func strokeSegment(t *testing.T, content string) (string, float64) {
	t.Helper()

	idx := strings.Index(content, " RG\n")
	if idx < 0 {
		t.Fatalf("no stroking color (RG) in content stream:\n%s", content)
	}

	seg := content[idx:]
	if end := strings.Index(seg, "2 Tr\n"); end >= 0 {
		seg = seg[:end]
	} else {
		t.Fatalf("no 2 Tr render mode after RG in content stream:\n%s", content)
	}

	wIdx := strings.LastIndex(seg, " w\n")
	if wIdx < 0 {
		t.Fatalf("no line width (w) between RG and 2 Tr:\n%s", seg)
	}

	fields := strings.Fields(seg[:wIdx])
	if len(fields) == 0 {
		t.Fatalf("no width number before w in %q", seg)
	}

	width, err := strconv.ParseFloat(fields[len(fields)-1], 64)
	if err != nil {
		t.Fatalf("width token %q is not a number: %v", fields[len(fields)-1], err)
	}

	return seg, width
}

func TestPrintTextStrokeColorPaint(t *testing.T) {
	t.Parallel()

	// Two-color case: red fill, blue stroke at 2pt.
	content := strokeColorContent(t, "color:red;-webkit-text-stroke-width:2pt;-webkit-text-stroke-color:blue")

	if !strings.Contains(content, "1 0 0 rg") {
		t.Fatalf("fill red rg missing from content stream:\n%s", content)
	}

	if !strings.Contains(content, "0 0 1 RG") {
		t.Fatalf("stroke blue RG missing from content stream:\n%s", content)
	}

	seg, width := strokeSegment(t, content)
	if width <= 0 {
		t.Fatalf("stroke width = %v, want positive (segment %q)", width, seg)
	}

	t.Logf("stroke segment RG..2Tr = %q width=%v", seg, width)

	// Fill-only control under the same rules minus the stroke
	// declarations: no stroking color and no stroke render mode.
	control := strokeColorContent(t, "color:red")

	if strings.Contains(control, " RG\n") || strings.Contains(control, "2 Tr\n") {
		t.Fatalf("fill-only control carries stroke paint:\n%s", control)
	}

	// Width with no stroke color: the stroke follows the fill
	// (currentcolor initial), so the stroking color is red too.
	follow := strokeColorContent(t, "color:red;-webkit-text-stroke-width:2pt")

	if !strings.Contains(follow, "1 0 0 RG") {
		t.Fatalf("currentcolor stroke must follow red fill:\n%s", follow)
	}
}

// Malformed stroke color preserves the earlier valid declaration at
// PDF level: blue then bogus still paints a blue stroke.
func TestPrintTextStrokeColorMalformed(t *testing.T) {
	t.Parallel()

	content := strokeColorContent(t,
		"color:red;-webkit-text-stroke-width:2pt;-webkit-text-stroke-color:blue;-webkit-text-stroke-color:bogus")

	if !strings.Contains(content, "0 0 1 RG") {
		t.Fatalf("malformed later color displaced blue stroke:\n%s", content)
	}

	if !strings.Contains(content, "2 Tr\n") {
		t.Fatalf("stroke render mode missing after malformed value:\n%s", content)
	}
}
