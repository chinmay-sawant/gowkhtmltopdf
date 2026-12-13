package layout

import "testing"

// textFillPayloads collects the gradient fill payloads attached to text ops.
func textFillPayloads(res *Result) []*TextFill {
	var fills []*TextFill

	for _, op := range res.Ops {
		if op.Kind != OpText {
			continue
		}

		if fill, ok := op.TextFillImageValue(); ok {
			fills = append(fills, fill)
		}
	}

	return fills
}

func checkTextFillPayload(t *testing.T, fill *TextFill) {
	t.Helper()

	if fill.ImgW <= 0 || fill.ImgH <= 0 || len(fill.Image) == 0 {
		t.Errorf("gradient payload = %dx%d (%d bytes), want a raster", fill.ImgW, fill.ImgH, len(fill.Image))
	}

	if fill.X != 0 || fill.W <= 0 || fill.H <= 0 || fill.Y >= 0 {
		t.Errorf("gradient rect = (%v,%v,%v,%v), want glyph box from the baseline up", fill.X, fill.Y, fill.W, fill.H)
	}
}

// TestFillImageGradientAttachesToTextOp checks that a gradient fill-image
// on inline text rides on the run's text op (text_fill_image.go), and a
// plain run carries none.
func TestFillImageGradientAttachesToTextOp(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><div style="font-size:20px">Text with `+
		`<span style="font-weight:bold;fill-image:linear-gradient(90deg,#f2b705,#e4572e)">fill</span>`+
		` end</div></body></html>`, sheet(t, `body{margin:0}`))

	fills := textFillPayloads(res)
	if len(fills) == 0 {
		t.Fatal("gradient fill-image attached to no text op")
	}

	for _, fill := range fills {
		checkTextFillPayload(t, fill)
	}

	plain := layoutHTML(t, `<html><body><div style="font-size:20px">Text with `+
		`<span style="font-weight:bold">fill</span> end</div></body></html>`, sheet(t, `body{margin:0}`))

	if got := textFillPayloads(plain); len(got) != 0 {
		t.Fatalf("plain text ops carry %d gradient fills, want none", len(got))
	}
}
