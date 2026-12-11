package convert

import (
	"testing"
)

// zoomBox is the red div fill plus the text run it contains.
type zoomBox struct{ x, w, h, textX, fontSize float64 }

func zoomOf(t *testing.T, rules string) zoomBox {
	t.Helper()

	ops := printBoxOps(t, "div{background:red;width:40pt;height:20pt;"+rules+"}", "<div>t</div>", true)
	if len(ops.Fills) != 1 || len(ops.Texts) != 1 {
		t.Fatalf("%s: fills %v texts %v", rules, ops.Fills, ops.Texts)
	}

	fill, text := ops.Fills[0], ops.Texts[0]

	return zoomBox{fill.X, fill.W, fill.H, text.X, text.Size}
}

func TestPrintSizingZoom(t *testing.T) {
	t.Parallel()

	const spaced = "padding:4pt;margin:6pt;border:2pt solid #000;"

	for _, testCase := range []struct {
		name, rules string
		want        zoomBox
	}{
		{"control", "", zoomBox{0, 40, 20, 0, 12}},
		{"number 2", "zoom:2", zoomBox{0, 80, 40, 0, 24}},
		{"percent 200", "zoom:200%", zoomBox{0, 80, 40, 0, 24}},
		{"shrink 0.5", "zoom:0.5", zoomBox{0, 20, 10, 0, 6}},
		{"zero is normal", "zoom:2;zoom:0", zoomBox{0, 40, 20, 0, 12}},
		{"malformed keeps earlier", "zoom:2;zoom:bogus", zoomBox{0, 80, 40, 0, 24}},
		{"negative keeps earlier", "zoom:2;zoom:-1", zoomBox{0, 80, 40, 0, 24}},
		{"two tokens keep earlier", "zoom:2;zoom:1 2", zoomBox{0, 80, 40, 0, 24}},
		{"percent width is not scaled", "width:50%;zoom:2", zoomBox{0, 297.64, 40, 0, 24}},
		// Margin, padding and border all scale: control box is 52 by 32 at
		// x 6 with text at 6+4+2, half zoom gives 26 by 16 at x 3.
		{"spacing control", spaced, zoomBox{6, 52, 32, 12, 12}},
		{"spacing at half zoom", spaced + "zoom:0.5", zoomBox{3, 26, 16, 6, 6}},
		{"spacing at double zoom", spaced + "zoom:2", zoomBox{12, 104, 64, 24, 24}},
	} {
		got := zoomOf(t, testCase.rules)
		if !tableNear(got.x, testCase.want.x) || !tableNear(got.w, testCase.want.w) ||
			!tableNear(got.h, testCase.want.h) || !tableNear(got.textX, testCase.want.textX) ||
			!tableNear(got.fontSize, testCase.want.fontSize) {
			t.Errorf("%s: got %+v want %+v", testCase.name, got, testCase.want)
		}
	}
}

func TestPrintSizingFieldSizingTextarea(t *testing.T) {
	t.Parallel()

	const (
		short = "<textarea>hi</textarea>"
		rows  = `<textarea rows="4">hi</textarea>`
		long  = "<textarea>l1\nl2\nl3\nl4</textarea>"
		rules = "textarea{background:red;border:0;padding:0;"
	)

	// Fixed keeps the rows attribute (default 2): 28.8pt is two 14.4pt lines.
	// Content sizes the box to the text: one 14.4pt line.
	for _, testCase := range []struct {
		name, rules, body string
		height            float64
	}{
		{"control default rows", rules + "}", short, 28.8},
		{"fixed", rules + "field-sizing:fixed}", short, 28.8},
		{"content", rules + "field-sizing:content}", short, 14.4},
		{"control rows 4", rules + "}", rows, 57.6},
		{"content ignores rows", rules + "field-sizing:content}", rows, 14.4},
		{"content grows with text", rules + "field-sizing:content}", long, 57.6},
		{"malformed keeps content", rules + "field-sizing:content;field-sizing:bogus}", short, 14.4},
		{"fixed after content", rules + "field-sizing:content;field-sizing:fixed}", short, 28.8},
	} {
		ops := printBoxOps(t, testCase.rules, testCase.body, true)
		if len(ops.Fills) != 1 || !tableNear(ops.Fills[0].H, testCase.height) {
			t.Errorf("%s: fills %v want height %.1f", testCase.name, ops.Fills, testCase.height)
		}
	}
}

// frame-sizing and min-intrinsic-sizing are CSS Sizing 4 drafts. The first
// only changes an iframe that reports an inner layout size and the second
// changes the automatic minimum of scroll containers in flex and grid. No
// shipped browser implements either, and this engine has neither iframes nor
// the scroll-container minimum, so the declarations must not move any ink.
func TestPrintSizingDraftNamesDoNotMoveInk(t *testing.T) {
	t.Parallel()

	const body = `<div class="f"><p>aaaa bbbb</p><p>cccc</p></div>`

	const base = ".f{display:flex;width:200pt}.f p{margin:0;background:red;overflow-y:scroll;height:30pt}"

	control := printBoxOps(t, base, body, true)
	if len(control.Fills) != 2 {
		t.Fatalf("control fills %v", control.Fills)
	}

	for _, declaration := range []string{
		".f p{min-intrinsic-sizing:zero-if-scroll}",
		".f p{min-intrinsic-sizing:zero-if-extrinsic}",
		".f p{min-intrinsic-sizing:legacy}",
		".f{frame-sizing:content-height}",
		".f{frame-sizing:content-width}",
	} {
		changed := printBoxOps(t, base+declaration, body, true)
		if len(changed.Fills) != len(control.Fills) {
			t.Fatalf("%s: fills %v, control %v", declaration, changed.Fills, control.Fills)
		}

		for index := range control.Fills {
			if changed.Fills[index] != control.Fills[index] {
				t.Errorf("%s: fill %d %+v, control %+v", declaration, index, changed.Fills[index], control.Fills[index])
			}
		}
	}
}
