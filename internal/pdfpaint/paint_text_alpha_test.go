package pdfpaint

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

func textOpNamed(t *testing.T, body, text string) *Op {
	t.Helper()

	res := paginatedResult(t, `<html><body style="margin:0;font-size:20px">`+body+`</body></html>`)

	for i := range res.Ops {
		if res.Ops[i].Text == text {
			return &res.Ops[i]
		}
	}

	t.Fatalf("no text op %q", text)

	return nil
}

// The alpha of the color reaches the text op once.
func TestTextColorAlphaBridged(t *testing.T) {
	t.Parallel()

	for style, want := range map[string]float64{
		"color:transparent":                 0,
		"color:rgba(0,0,0,.5)":              .5,
		"color:rgba(0,0,0,.5);opacity:.5":   .25,
		"-webkit-text-fill-color:#00000000": 0,
	} {
		op := textOpNamed(t, `<div style="`+style+`">hi</div>`, "hi")
		if got := op.Opacity(); math.Abs(got-want) > .01 {
			t.Errorf("%s: opacity %.3f, want %.3f", style, got, want)
		}
	}
}

// A transparent color leaves the gradient opaque and hides the run under it.
func TestGradientTextFlatAlphaBridged(t *testing.T) {
	t.Parallel()

	op := textOpNamed(t, `<div style="color:transparent;background:linear-gradient(red,blue);`+
		`-webkit-background-clip:text">GRAD</div>`, "GRAD")

	fill, ok := op.TextFillImageValue()
	if !ok {
		t.Fatal("no gradient fill")
	}

	if got := op.Opacity(); got < .99 {
		t.Errorf("gradient opacity %.3f, want 1", got)
	}

	if fill.FlatClear < .99 {
		t.Errorf("flat run transparency %.3f, want 1", fill.FlatClear)
	}

	fillAlpha, _, separate := textPaintAlphas(op)
	if !separate || fillAlpha > .01 {
		t.Errorf("underlay alpha %.3f (separate %v), want 0", fillAlpha, separate)
	}
}

// An outline keeps its own alpha under a transparent fill.
func TestTextStrokeAlphaSeparateFromFill(t *testing.T) {
	t.Parallel()

	op := textOpNamed(t, `<div style="color:transparent;-webkit-text-stroke:1px red">hollow</div>`, "hollow")

	fillAlpha, strokeAlpha, separate := textPaintAlphas(op)
	if !separate || fillAlpha > .01 || strokeAlpha < .99 {
		t.Errorf("fill %.3f stroke %.3f separate %v, want 0 and 1", fillAlpha, strokeAlpha, separate)
	}
}

// A translucent outline is painted over the fill in its own pass, so it tints
// the glyph instead of knocking the fill out.
func TestTranslucentTextStrokeHasItsOwnPass(t *testing.T) {
	t.Parallel()

	op := textOpNamed(t, `<div style="-webkit-text-stroke:2px rgba(0,128,0,.3)">over</div>`, "over")
	content := pdf.NewContent()
	drawFlatTextRun(content, op, 0, 800, PaintOptions{}, 842, "F0")

	stream := string(content.Bytes())
	fill, stroke := strings.Index(stream, "/opa1s1 gs"), strings.Index(stream, "/opa0s0_3 gs")

	if fill < 0 || stroke < fill || strings.Count(stream, "BT\n") != 2 || strings.Count(stream, "2 Tr") != 1 {
		t.Errorf("want a fill pass then a stroke pass, got:\n%s", stream)
	}
}
