package imageout

import (
	"context"
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
)

// A nowrap flex row inside overflow:hidden has children wider than the
// viewport, but they paint nothing past the clip. The smart-width probe must
// not read them as overflow, or the canvas jumps to the 4096 px cap.
func TestDisplayContentWidthIgnoresClippedOverflow(t *testing.T) {
	t.Parallel()

	const page = `<!DOCTYPE html><body style="margin:0"><div style="display:flex;width:300px;overflow:hidden">` +
		`<div style="flex:0 0 46%;min-width:600px;height:20px;background:#00f"></div>` +
		`<div style="flex:0 0 600px;height:20px;background:#f00"></div></div></body>`

	ctx := context.Background()

	doc, err := blinkhtml.Parse([]byte(page))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := blinkcss.Apply(ctx, doc, blinkcss.Options{WidthPx: 794, HeightPx: 600, Media: "screen"})
	if err != nil {
		t.Fatal(err)
	}

	display, err := blinklayout.DisplayListOptions(ctx, styled, blinklayout.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer display.Release()

	if got := displayContentWidthPx(display); got > 794.5 {
		t.Fatalf("displayContentWidthPx = %v, want <= 794 for clipped overflow", got)
	}
}
