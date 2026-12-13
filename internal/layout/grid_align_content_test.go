package layout

import "testing"

// gridItemTopInStage lays out a 60pt tall grid with one 20pt item and returns
// the item's fill top relative to the container top.
func gridItemTopInStage(t *testing.T, containerCSS string) float64 {
	t.Helper()

	css := sheet(t, `
body { margin: 0 }
.s { display: grid; width: 100pt; height: 60pt; `+containerCSS+` }
.c { width: 30pt; height: 20pt; background: #cc0000 }
`)
	res := layoutHTML(t, `<html><body><div class="s"><div class="c"></div></div></body></html>`, css)

	for _, op := range res.Ops {
		if op.Kind == OpFillRect && op.R > 0.7 && op.G < 0.2 {
			return op.Y
		}
	}

	t.Fatal("grid item fill not found")

	return 0
}

// TestGridBlockAxisAlignment checks that a grid with a definite height
// stretches its auto row, so align-items can place an item inside the free
// space, and that align-content moves the row group.
func TestGridBlockAxisAlignment(t *testing.T) {
	t.Parallel()

	start := gridItemTopInStage(t, "")
	center := gridItemTopInStage(t, "align-items: center")
	end := gridItemTopInStage(t, "align-items: end")
	content := gridItemTopInStage(t, "align-content: center")

	if center-start < 19 || center-start > 21 {
		t.Fatalf("align-items:center moved the item by %.2f, want about 20", center-start)
	}

	if end-start < 39 || end-start > 41 {
		t.Fatalf("align-items:end moved the item by %.2f, want about 40", end-start)
	}

	if content-start < 19 || content-start > 21 {
		t.Fatalf("align-content:center moved the item by %.2f, want about 20", content-start)
	}
}

// TestGridJustifyContentCenter checks that justify-content moves a grid whose
// tracks do not fill the container.
func TestGridJustifyContentCenter(t *testing.T) {
	t.Parallel()

	left := gridItemLeft(t, "")
	mid := gridItemLeft(t, "justify-content: center")

	if mid-left < 34 || mid-left > 36 {
		t.Fatalf("justify-content:center moved the item by %.2f, want about 35", mid-left)
	}
}

func gridItemLeft(t *testing.T, containerCSS string) float64 {
	t.Helper()

	css := sheet(t, `
body { margin: 0 }
.s { display: grid; grid-template-columns: 30pt; width: 100pt; `+containerCSS+` }
.c { height: 20pt; background: #cc0000 }
`)
	res := layoutHTML(t, `<html><body><div class="s"><div class="c"></div></div></body></html>`, css)

	for _, op := range res.Ops {
		if op.Kind == OpFillRect && op.R > 0.7 && op.G < 0.2 {
			return op.X
		}
	}

	t.Fatal("grid item fill not found")

	return 0
}
