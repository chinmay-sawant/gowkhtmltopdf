package layout

import "testing"

// TestInsideListMarkerPushesFirstLine pins list-style-position: inside. The
// marker used to paint on top of the first letter because the text kept its
// start edge; now the text starts after the marker and a gap.
func TestInsideListMarkerPushesFirstLine(t *testing.T) {
	t.Parallel()

	css := sheet(t, `body { margin: 0 } ul { margin: 0; padding-left: 30pt; font-size: 12pt }`)
	res := layoutHTML(t, `<html><body><ul style="list-style: square inside"><li>Item</li></ul></body></html>`, css)

	var markerX, markerW, textX float64

	var haveMarker, haveText bool

	for _, op := range res.Ops {
		switch op.Kind {
		case OpBullet:
			markerX, haveMarker = op.X, true
			markerW = op.Size * markerHalfWidth
		case OpText:
			if !haveText {
				textX, haveText = op.X, true
			}
		case OpUnknown, OpFillRect, OpStrokeRect, OpLine, OpImage, OpLinkURI, OpGridRun, opKindNoop:
			continue
		}
	}

	if !haveMarker || !haveText {
		t.Fatalf("marker found %v, text found %v", haveMarker, haveText)
	}

	if textX < markerX+markerW {
		t.Fatalf("text starts at %.2f, marker at %.2f needs room up to %.2f",
			textX, markerX, markerX+markerW)
	}
}
