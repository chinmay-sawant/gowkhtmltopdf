package layout

import "testing"

// A positioned box paints as one unit: its background and its text come
// before the next overlapping positioned box. Sorting every background below
// every text would let the first box's label show through the second box.
func TestPositionedBoxesPaintAtomically(t *testing.T) {
	t.Parallel()

	cssSheet := sheet(t, `
.wrap { position:relative; height:40pt }
.a, .b { position:absolute; top:0; left:0; width:40pt; height:20pt }
.a { background:#f00 }
.b { background:#00f }
`)
	res := layoutHTML(t, `<html><body>
<div class="wrap"><div class="a">A</div><div class="b">B</div></div>
</body></html>`, cssSheet)

	var order []string

	for _, idx := range PaintOrder(res.Ops) {
		if label := paintOrderLabel(res.Ops[idx]); label != "" {
			order = append(order, label)
		}
	}

	want := []string{"fillA", "textA", "fillB", "textB"}
	if len(order) != len(want) {
		t.Fatalf("paint order %v, want %v", order, want)
	}

	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("paint order %v, want %v", order, want)
		}
	}
}

// paintOrderLabel names the red and blue fills and the A and B labels, and
// returns "" for every other op.
func paintOrderLabel(item Op) string {
	switch {
	case item.Kind == OpFillRect && item.R > 0.9:
		return "fillA"
	case item.Kind == OpFillRect && item.B > 0.9:
		return "fillB"
	case item.Kind == OpText && item.Text == "A":
		return "textA"
	case item.Kind == OpText && item.Text == "B":
		return "textB"
	default:
		return ""
	}
}
