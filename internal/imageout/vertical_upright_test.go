package imageout

import "testing"

// TestVerticalCJKStandsUprightInImage: 一 is a flat bar when upright and a
// tall one when turned with the line.
func TestVerticalCJKStandsUprightInImage(t *testing.T) {
	t.Parallel()

	img, err := RenderHTML(t.Context(), []byte(`<!DOCTYPE html><meta charset="utf-8">`+
		`<body style="margin:0;font-size:64px;color:#000"><div style="writing-mode:vertical-rl;width:100px">一</div>`),
		RenderOptions{Width: 100, Height: 100, Background: true})
	if err != nil {
		t.Fatal(err)
	}

	bounds := img.Bounds()
	minX, minY, maxX, maxY := bounds.Max.X, bounds.Max.Y, -1, -1

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if r, _, _, _ := img.At(x, y).RGBA(); r < 0x8000 {
				minX, minY = min(minX, x), min(minY, y)
				maxX, maxY = max(maxX, x), max(maxY, y)
			}
		}
	}

	if maxX < 0 || maxX-minX <= 3*(maxY-minY) {
		t.Errorf("ink %dx%d, want a flat bar", maxX-minX+1, maxY-minY+1)
	}
}
