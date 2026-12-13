package imageout

import (
	"context"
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

	const page = `<!DOCTYPE html><body style="font-family:'Gowk Features'">` +
		`<p id="a">agag</p>` +
		`<p id="b" style="font-feature-settings:'salt' 1">agag</p>` +
		`<p id="c" style="font-language-override:'TRK'">agag</p></body>`

	ctx := context.Background()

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

	var shaped []string

	for i := range display.Ops {
		if op := &display.Ops[i]; op.Kind == blinklayout.DisplayOpText && op.Text == "agag" {
			shaped = append(shaped, op.ShapedText())
		}
	}

	if len(shaped) != 3 {
		t.Fatalf("text ops = %d, want 3", len(shaped))
	}

	if shaped[0] != "agag" {
		t.Errorf("plain run was reshaped to %q", shaped[0])
	}

	if shaped[1] == "agag" || shaped[2] == "agag" || shaped[1] == shaped[2] {
		t.Errorf("salt run %q and TRK run %q should both differ from plain and from each other", shaped[1], shaped[2])
	}
}
