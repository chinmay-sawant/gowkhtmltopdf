package imageout

import (
	"math"
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
)

// TestRenderZoom proves RenderOptions.Zoom reaches blinkless layout options:
// the same text op is twice as wide at zoom 2.
func TestRenderZoom(t *testing.T) {
	t.Parallel()

	doc, err := blinkhtml.Parse([]byte(`<html><body><p style="font-size:20px">zoom</p></body></html>`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	cssOpts := blinkcss.Options{WidthPx: 400, HeightPx: 400}

	plain, err := layoutBlinkDisplay(t.Context(), doc, cssOpts, blinklayout.Options{}, false, 0)
	if err != nil {
		t.Fatalf("plain layout: %v", err)
	}
	defer plain.Release()

	zoomed, err := layoutBlinkDisplay(t.Context(), doc, cssOpts, blinklayout.Options{Zoom: 2}, false, 0)
	if err != nil {
		t.Fatalf("zoomed layout: %v", err)
	}
	defer zoomed.Release()

	plainW := firstDisplayTextWidth(t, plain)
	zoomedW := firstDisplayTextWidth(t, zoomed)

	if math.Abs(zoomedW-2*plainW) > 1e-6 {
		t.Fatalf("text op width at zoom 2 = %g, want %g (2 x %g)", zoomedW, 2*plainW, plainW)
	}
}

func TestRenderOptionsValidateZoom(t *testing.T) {
	t.Parallel()

	for _, zoom := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1} {
		if err := (RenderOptions{Zoom: zoom}).Validate(); err == nil {
			t.Errorf("RenderOptions{Zoom: %v}.Validate() = nil, want error", zoom)
		}
	}

	if err := (RenderOptions{Zoom: 0}).Validate(); err != nil {
		t.Errorf("Zoom 0 must keep the layout default: %v", err)
	}

	if err := (RenderOptions{Zoom: 0.5}).Validate(); err != nil {
		t.Errorf("Zoom 0.5 must validate: %v", err)
	}
}

// firstDisplayTextWidth returns the width of the first text op in display.
func firstDisplayTextWidth(t *testing.T, display *blinklayout.Display) float64 {
	t.Helper()

	for i := range display.Ops {
		if display.Ops[i].Kind == blinklayout.DisplayOpText {
			return display.Ops[i].W
		}
	}

	t.Fatal("no text op in display list")

	return 0
}
