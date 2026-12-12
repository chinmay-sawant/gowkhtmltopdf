package convert

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

var errStampOp = errors.New("unexpected stamp operation")

// measureBlinklessStamp copies only geometry from a single rectangular fill.
// This probe cannot reconstruct the local box tree needed by the paginator.
func measureBlinklessStamp(ctx context.Context, opts layout.Options) (*layout.Result, error) {
	const source = `<style>body{margin:0} div{width:96px;height:32px;background-color:red}</style><div></div>`

	tree, err := blinkhtml.Parse([]byte(source))
	if err != nil {
		return nil, fmt.Errorf("parse stamp: %w", err)
	}

	var viewport blinkcss.Options

	viewport.Media = opts.Media
	viewport.WidthPx = int(math.Round(opts.Width * 96 / 72))
	viewport.HeightPx = int(math.Round(opts.Height * 96 / 72))

	styled, err := blinkcss.Apply(ctx, tree, viewport)
	if err != nil {
		return nil, fmt.Errorf("style stamp: %w", err)
	}

	display, err := blinklayout.DisplayList(ctx, styled)
	if err != nil {
		return nil, fmt.Errorf("place stamp: %w", err)
	}
	defer display.Release()

	var result layout.Result

	for _, index := range display.Order {
		fill := display.Ops[index]
		if fill.Kind != blinklayout.DisplayOpFillRect {
			return nil, fmt.Errorf("%w: %v", errStampOp, fill.Kind)
		}

		var rect layout.Op

		rect.Kind = layout.OpFillRect
		rect.X, rect.Y, rect.W, rect.H = fill.X, fill.Y, fill.W, fill.H
		result.Ops = append(result.Ops, rect)
	}

	return &result, nil
}

func TestBlinklessBodyMeasurement(t *testing.T) {
	t.Parallel()

	var state objectState

	state.obj = new(settings.PdfObject)
	state.geom.contentW, state.geom.contentH = 144, 288

	var render objectRenderContext

	render.zoom = 1
	render.obj = state.obj
	render.global.SmartShrinking = true

	measure := func(opts layout.Options) (*layout.Result, error) {
		return measureBlinklessStamp(t.Context(), opts)
	}

	first, _, err := layoutBody(t.Context(), &state, render, io.Discard, measure)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err = measureBlinklessStamp(ctx, state.bodyLayoutOpts(render)); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled layout: %v", err)
	}

	state.geom.contentW = 36

	second, after, err := layoutBody(t.Context(), &state, render, io.Discard, measure)
	if err != nil {
		t.Fatal(err)
	}

	if measuredWidth(first) != 72 || measuredWidth(second) != 36 || after.zoom != 1 {
		t.Fatalf("widths %v, %v, outer zoom %v", measuredWidth(first), measuredWidth(second), after.zoom)
	}
}
