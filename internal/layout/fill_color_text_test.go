package layout

import "testing"

// TestFillColorDrivesTextColor checks that fill-color colors HTML text the
// same way plain color does, so the property is not SVG-only.
func TestFillColorDrivesTextColor(t *testing.T) {
	t.Parallel()

	want := styleForDecl(t, "color: #e4572e").Color
	got := styleForDecl(t, "fill-color: #e4572e").Color
	plain := styleForDecl(t, "").Color

	if got != want {
		t.Fatalf("fill-color text color = %v, want %v", got, want)
	}

	if got == plain {
		t.Fatalf("fill-color left the text color at the default %v", plain)
	}
}

// TestTransformBoxFillBoxUsesContentBox pins the CSS Transforms rule that a
// CSS layout box resolves fill-box to its content box, while view-box stays
// on the border box.
func TestTransformBoxFillBoxUsesContentBox(t *testing.T) {
	t.Parallel()

	boxNode := &box{
		x: 10, y: 20, w: 140, height: 60,
		style: &ResolvedStyle{PaddingLeft: 40, PaddingRight: 0},
	}
	spec := transformOriginSpec{X: 0, Y: 0, XPercent: true, YPercent: true}

	spec.Box = "fill-box"
	fillX, _ := resolveTransformOrigin(spec, boxNode)

	spec.Box = "view-box"
	viewX, _ := resolveTransformOrigin(spec, boxNode)

	if viewX != 10 || fillX != 50 {
		t.Fatalf("origin x: view-box = %v (want 10), fill-box = %v (want 50)", viewX, fillX)
	}
}
