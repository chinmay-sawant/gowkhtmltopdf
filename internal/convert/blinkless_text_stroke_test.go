package convert

import (
	"bytes"
	"compress/zlib"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// 98.7.21 -webkit-text-stroke and 98.7.23 -webkit-text-stroke-width.
// Upstream handlers: blinkless internal/layout/text_stroke.go:24-41 (apply),
// :44-51 (width grammar), :70-100 (shorthand), :155-181 (op carrier).
// Local: internal/layout/text_stroke.go, paint emission in
// internal/layout/paint.go drawText (render mode 2 plus line width).
//
// PageOps carries no text render mode, so the proof reads the inflated
// content stream: the stroking color RG operator, the line width w
// operator, and "2 Tr" directly before the shown text. Glyph positions
// come from PageOps Texts and must not move between control and changed.

var (
	textStrokeStreamRE = regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`)
	textStrokePaintRE  = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?) ([0-9]+(?:\.[0-9]+)?) ([0-9]+(?:\.[0-9]+)?) RG\s+([` +
		`0-9]+(?:\.[0-9]+)?) w\s+2 Tr\b`)
)

// textStrokeRender renders rules+body on one A4 page and returns the page
// ops plus the inflated content streams, mirroring printBoxOps
// (internal/convert/blinkless_box_test.go:13).
func textStrokeRender(t *testing.T, rules, body string) (*pdf.PageOps, string) {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	raw := runPDF(t, req)

	ops, err := pdf.ParsePageOps(raw)
	if err != nil {
		t.Fatal(err)
	}

	return ops, textStrokeInflate(raw)
}

func textStrokeInflate(raw []byte) string {
	var out bytes.Buffer

	for _, m := range textStrokeStreamRE.FindAllSubmatch(raw, -1) {
		r, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			continue
		}

		dec, err := io.ReadAll(r)
		_ = r.Close()

		if err == nil {
			out.Write(dec)
			out.WriteString("\n---STREAM---\n")
		}
	}

	return out.String()
}

// textStrokePaint extracts the first (stroke color, line width) pair that
// feeds a "2 Tr" fill+stroke text run. ok is false when no run strokes.
func textStrokePaint(content string) ([3]float64, float64, bool) {
	var color [3]float64

	m := textStrokePaintRE.FindStringSubmatch(content)
	if m == nil {
		return [3]float64{}, 0, false
	}

	for i := range 3 {
		v, err := strconv.ParseFloat(m[i+1], 64)
		if err != nil {
			return [3]float64{}, 0, false
		}

		color[i] = v
	}

	width, err := strconv.ParseFloat(m[4], 64)
	if err != nil {
		return [3]float64{}, 0, false
	}

	return color, width, true
}

func textStrokeNear(a, b float64) bool { return math.Abs(a-b) <= 0.01 }

// textStrokeSpan renders one 14pt span with extra declarations and returns
// its ops and inflated content.
func textStrokeSpan(t *testing.T, decl string) (*pdf.PageOps, string) {
	t.Helper()

	return textStrokeRender(t, "span{font-size:14pt;"+decl+"}", "<span>ink</span>")
}

// textStrokeCheckWidthShorthandLoops pins keyword widths and
// shorthand width/color token order.
func textStrokeCheckWidthShorthandLoops(t *testing.T, controlOps *pdf.PageOps) {
	t.Helper()

	// Keyword widths are line widths: thin 1px, medium 3px, thick 5px,
	// each px worth 0.75pt through parseOutlineWidth.
	for decl, wantWidth := range map[string]float64{
		"-webkit-text-stroke-width:thin":   0.75,
		"-webkit-text-stroke-width:medium": 2.25,
		"-webkit-text-stroke-width:thick":  3.75,
	} {
		_, content := textStrokeSpan(t, decl)
		if _, width, ok := textStrokePaint(content); !ok || !textStrokeNear(width, wantWidth) {
			t.Errorf("%s: width ok=%v width=%v, want %v", decl, ok, width, wantWidth)
		}
	}

	textStrokeCheckShorthandLoop(t, controlOps)
}

// textStrokeCheckShorthandLoop pins shorthand width/color
// token order against the control glyphs.
func textStrokeCheckShorthandLoop(t *testing.T, controlOps *pdf.PageOps) {
	t.Helper()

	// Shorthand sets the width and carries its color token to the stroke,
	// while the fill stays black. Token order does not matter.
	for _, decl := range []string{
		"-webkit-text-stroke:3pt red",
		"-webkit-text-stroke:red 3pt",
	} {
		ops, content := textStrokeSpan(t, decl)
		color, width, ok := textStrokePaint(content)

		if !ok || !textStrokeNear(width, 3) || color != [3]float64{1, 0, 0} {
			t.Errorf("%s: paint color=%v width=%v ok=%v, want red width 3", decl, color, width, ok)
		}

		if len(ops.Texts) != 1 || ops.Texts[0].Color != [3]float64{0, 0, 0} {
			t.Errorf("%s: fill changed: %v, want black fill", decl, ops.Texts)
		}

		if !slices.Equal(controlOps.Texts, ops.Texts) {
			t.Errorf("%s: glyph positions moved: %v vs %v", decl, ops.Texts, controlOps.Texts)
		}
	}
}

func TestPrintTextStrokeWidthAndShorthand(t *testing.T) {
	t.Parallel()

	controlOps, controlContent := textStrokeSpan(t, "")
	if _, _, ok := textStrokePaint(controlContent); ok || strings.Contains(controlContent, "2 Tr") {
		t.Fatalf("control must not stroke text: %q", controlContent)
	}

	if len(controlOps.Texts) != 1 || controlOps.Texts[0].Text != "ink" {
		t.Fatalf("control texts %v, want one ink run", controlOps.Texts)
	}

	// Width longhand at two widths: render mode 2 present, line width in
	// the content stream matches the declaration, stroke color follows
	// the black fill, and glyph positions do not move.
	for decl, wantWidth := range map[string]float64{
		"-webkit-text-stroke-width:1pt": 1,
		"-webkit-text-stroke-width:3pt": 3,
	} {
		ops, content := textStrokeSpan(t, decl)
		color, width, ok := textStrokePaint(content)

		if !ok {
			t.Fatalf("%s: no RG/w/2 Tr paint in content", decl)
		}

		if !textStrokeNear(width, wantWidth) {
			t.Errorf("%s: line width %v, want %v", decl, width, wantWidth)
		}

		if color != [3]float64{0, 0, 0} {
			t.Errorf("%s: stroke color %v, want fill black", decl, color)
		}

		if !slices.Equal(controlOps.Texts, ops.Texts) {
			t.Errorf("%s: glyph positions moved: %v vs %v", decl, ops.Texts, controlOps.Texts)
		}
	}

	textStrokeCheckWidthShorthandLoops(t, controlOps)

	textStrokeCheckWidthZeroSemantic(t, controlOps)
}

// textStrokeCheckWidthZeroSemantic pins width-0/color-only
// no-stroke cases and unchanged semantic text.
func textStrokeCheckWidthZeroSemantic(t *testing.T, controlOps *pdf.PageOps) {
	t.Helper()

	// Width 0, and a shorthand with only a color, paint no stroke and
	// leave the control untouched.
	for _, decl := range []string{
		"-webkit-text-stroke-width:0",
		"-webkit-text-stroke:0 red",
		"-webkit-text-stroke:red",
	} {
		ops, content := textStrokeSpan(t, decl)
		if _, _, ok := textStrokePaint(content); ok {
			t.Errorf("%s: stroked text, want no stroke", decl)
		}

		if !slices.Equal(controlOps.Texts, ops.Texts) {
			t.Errorf("%s: glyph positions moved: %v vs %v", decl, ops.Texts, controlOps.Texts)
		}
	}

	// The words themselves stay the same under semantic extraction
	// (internal/pdf/semantic.go, via textPaintSemantic in
	// blinkless_text_paint_test.go).
	plain := textPaintSemantic(t, "span{font-size:14pt}", "<span>ink</span>")
	stroked := textPaintSemantic(t, "span{font-size:14pt;-webkit-text-stroke:2pt red}", "<span>ink</span>")

	if plain != stroked {
		t.Fatalf("semantic text changed: %q vs %q", plain, stroked)
	}
}

func TestPrintTextStrokeCascade(t *testing.T) {
	t.Parallel()

	// Longhand after shorthand wins: the shorthand sets 2pt red, then the
	// width longhand replaces the width and keeps the shorthand color.
	_, content := textStrokeSpan(t, "-webkit-text-stroke:2pt red;-webkit-text-stroke-width:5pt")
	color, width, ok := textStrokePaint(content)

	if !ok || !textStrokeNear(width, 5) || color != [3]float64{1, 0, 0} {
		t.Fatalf("longhand after shorthand: color=%v width=%v ok=%v, want red width 5", color, width, ok)
	}

	// A malformed later width preserves the earlier valid width. The
	// cascade validator (validDecorationCascadeValue cases in
	// internal/layout/style_decoration_valid.go) drops the bad
	// declaration before the winner is picked.
	for _, decl := range []string{
		"-webkit-text-stroke-width:2pt;-webkit-text-stroke-width:bogus",
		"-webkit-text-stroke-width:2pt;-webkit-text-stroke-width:-1pt",
		"-webkit-text-stroke:2pt;-webkit-text-stroke:2pt bogus",
	} {
		_, content := textStrokeSpan(t, decl)
		if _, width, ok := textStrokePaint(content); !ok || !textStrokeNear(width, 2) {
			t.Errorf("%s: width ok=%v width=%v, want preserved 2", decl, ok, width)
		}
	}

	textStrokeCheckInheritance(t)
}

// textStrokeCheckInheritance pins inherited stroke width, child
// width override, and the shorthand reset across inheritance.
func textStrokeCheckInheritance(t *testing.T) {
	t.Helper()

	// Inheritance: a child with no stroke declaration keeps the parent
	// width, and a child width longhand overrides it.
	_, content := textStrokeRender(t,
		"div{-webkit-text-stroke-width:3pt}span{font-size:14pt}",
		"<div><span>ink</span></div>")

	if _, width, ok := textStrokePaint(content); !ok || !textStrokeNear(width, 3) {
		t.Errorf("inherited width: ok=%v width=%v, want 3", ok, width)
	}

	_, content = textStrokeRender(t,
		"div{-webkit-text-stroke-width:3pt}span{font-size:14pt;-webkit-text-stroke-width:1pt}",
		"<div><span>ink</span></div>")

	if _, width, ok := textStrokePaint(content); !ok || !textStrokeNear(width, 1) {
		t.Errorf("child width override: ok=%v width=%v, want 1", ok, width)
	}

	// Shorthand after a longhand resets across the inheritance step: the
	// parent sets width 9pt red through the shorthand, the child
	// shorthand sets only a new width, so the child width is 4pt and the
	// stroke color resets to the fill (black), not the parent red.
	_, content = textStrokeRender(t,
		"div{-webkit-text-stroke:9pt red}span{font-size:14pt;-webkit-text-stroke:4pt}",
		"<div><span>ink</span></div>")

	color, width, ok := textStrokePaint(content)
	if !ok || !textStrokeNear(width, 4) || color != [3]float64{0, 0, 0} {
		t.Errorf("shorthand reset after inherited longhands: color=%v width=%v ok=%v, want black width 4", color, width, ok)
	}
}
