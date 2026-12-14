package imageout

import (
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
)

// A text op that carries font-feature-settings or a language override hands
// the painter its text after OpenType substitution, so the bitmap painter,
// which has no shaper, draws the alternate glyphs of the test font.
func TestTextOpShapedTextAppliesFeatures(t *testing.T) {
	t.Parallel()

	const (
		plainText = "agag"
		page      = `<!DOCTYPE html><body style="font-family:'Gowk Features'">` +
			`<p id="a">` + plainText + `</p>` +
			`<p id="b" style="font-feature-settings:'salt' 1">` + plainText + `</p>` +
			`<p id="c" style="font-language-override:'TRK'">` + plainText + `</p></body>`
	)

	ctx := t.Context()

	doc, err := blinkhtml.Parse([]byte(page))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := blinkcss.Apply(ctx, doc, blinkcss.Options{
		WidthPx: 400, HeightPx: 200, Media: "screen",
		FontPaths: []string{"../../testdata/fonts/implemented-audit"},
	})
	if err != nil {
		t.Fatal(err)
	}

	display, err := blinklayout.DisplayListOptions(ctx, styled, blinklayout.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer display.Release()

	shaped := shapedRuns(display, plainText)

	if len(shaped) != 3 {
		t.Fatalf("text ops = %d, want 3", len(shaped))
	}

	if shaped[0] != plainText {
		t.Errorf("plain run was reshaped to %q", shaped[0])
	}

	if shaped[1] == plainText || shaped[2] == plainText || shaped[1] == shaped[2] {
		t.Errorf("salt run %q and TRK run %q should both differ from plain and from each other", shaped[1], shaped[2])
	}
}

func shapedRuns(display *blinklayout.Display, text string) []string {
	var shaped []string

	for i := range display.Ops {
		operation := &display.Ops[i]
		if operation.Kind == blinklayout.DisplayOpText && operation.Text == text {
			shaped = append(shaped, operation.ShapedText())
		}
	}

	return shaped
}
