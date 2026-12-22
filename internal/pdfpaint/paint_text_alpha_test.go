package pdfpaint

import (
	"math"
	"testing"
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
