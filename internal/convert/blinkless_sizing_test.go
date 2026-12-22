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
		{"keyword normal resets", "zoom:2;zoom:normal", zoomBox{0, 40, 20, 0, 12}},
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

// field-sizing:content on a text input sizes the auto width to the value
// text the widget paints (UA form-control size, placeholder when the value
// is empty). Fixed keeps the default control width, 147.75pt as in Chrome. A specified
// width wins in both modes. The height is pinned so only width moves.
func TestPrintSizingFieldSizingInput(t *testing.T) {
	t.Parallel()

	const rules = "input{display:inline-block;background:red;border:0;padding:0;height:10pt;"

	for _, testCase := range []struct {
		name, decl, body string
		width            float64
	}{
		{"control fixed default", "}", `<input value="hello">`, 147.75},
		{"fixed", "field-sizing:fixed}", `<input value="hello">`, 147.75},
		{"content hello", "field-sizing:content}", `<input value="hello">`, 21.128},
		{"content ignores size attribute", "field-sizing:content}", `<input size="30" value="hi">`, 7.783},
		{"content placeholder", "field-sizing:content}", `<input placeholder="hello">`, 21.128},
		{"malformed keeps content", "field-sizing:content;field-sizing:bogus}", `<input value="hello">`, 21.128},
		{"fixed after content", "field-sizing:content;field-sizing:fixed}", `<input value="hello">`, 147.75},
		{"specified width wins", "field-sizing:content;width:50pt}", `<input value="hello">`, 50},
	} {
		ops := printBoxOps(t, rules+testCase.decl, testCase.body, true)
		if len(ops.Fills) != 1 || !tableNear(ops.Fills[0].W, testCase.width) {
			t.Errorf("%s: fills %v texts %v, want width %.2f", testCase.name, ops.Fills, ops.Texts, testCase.width)
		}
	}

	long := printBoxOps(t, rules+"field-sizing:content}", `<input value="hello world hello">`, true)
	short := printBoxOps(t, rules+"field-sizing:content}", `<input value="hi">`, true)

	if len(long.Fills) != 1 || len(short.Fills) != 1 || !(long.Fills[0].W > short.Fills[0].W) {
		t.Errorf("content width does not grow with value: long %v short %v", long.Fills, short.Fills)
	}
}

// all:revert rolls author declarations back to the UA origin. This engine
// has no separate user origin, so properties with no UA value fall back to
// unset behavior: color inherits red instead of staying blue. A stronger
// later declaration still wins, and a malformed keyword changes nothing.
func TestPrintAllRevert(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name, decl string
		ink        [3]float64
	}{
		{"revert inherits like unset", "all:revert", [3]float64{1, 0, 0}},
		{"revert-layer unlayered", "all:revert-layer", [3]float64{1, 0, 0}},
		{"malformed keeps blue", "all:bogus", [3]float64{0, 0, 1}},
		{"later color beats revert", "all:revert;color:blue", [3]float64{0, 0, 1}},
	} {
		ops := printBoxOps(t, "body{color:red}span{color:blue;"+testCase.decl+"}", "<span>ink</span>", true)
		if len(ops.Texts) != 1 || ops.Texts[0].Color != testCase.ink {
			t.Errorf("%s: texts %v, want ink %v", testCase.name, ops.Texts, testCase.ink)
		}
	}

	// A UA value the author never declared survives the rollback: p keeps
	// its UA margin and block display, so the fill lands exactly where the
	// no-reset control lands.
	uaControl := printBoxOps(t, "p{background:red;height:10pt}", "<p></p>", true)
	reverted := printBoxOps(t, "p{all:revert;background:red;height:10pt}", "<p></p>", true)

	if len(uaControl.Fills) != 1 || len(reverted.Fills) != 1 || reverted.Fills[0] != uaControl.Fills[0] {
		t.Errorf("UA rollback: reverted %v, control %v", reverted.Fills, uaControl.Fills)
	}
}

// all:inherit copies the parent computed values (P1: applyAllInherit is
// called from applyRawToUsed in style.go). Exact revert-layer rollback
// landed in batch 7 (bounded loser retention in cascade_contexts.go);
// the exact-rollback subtest below runs unskipped.
// allInheritCheckRevert pins all:revert rolling an author margin
// back to the p UA margin (1em), not to the initial 0.
func allInheritCheckRevert(t *testing.T) {
	t.Helper()

	// revert after an author margin declaration rolls back to the p UA
	// margin (1em), not to the initial 0.
	uaControl := printBoxOps(t, "p{background:red;height:10pt}", "<p></p>", true)
	reverted := printBoxOps(t, "p{margin:20pt;background:red;height:10pt;all:revert;background:red;height:10pt}",
		"<p></p>", true)

	if len(uaControl.Fills) != 1 || len(reverted.Fills) != 1 || reverted.Fills[0].Y != uaControl.Fills[0].Y {
		t.Errorf("revert UA margin after author margin: reverted %v, control %v", reverted.Fills, uaControl.Fills)
	}
}

func TestPrintAllInherit(t *testing.T) {
	t.Parallel()

	// Parent is border-box 100pt wide (content 80pt) with 10pt padding
	// and a 30pt left margin. all:inherit copies width, box-sizing,
	// padding and margin-left, so the child border box is 100pt wide and
	// starts at 30 (parent margin) + 10 (parent padding) + 30 (inherited
	// child margin) = 70. Without the copy the child fills the 80pt
	// content box at x 40.
	ops := printBoxOps(t,
		"#p{box-sizing:border-box;width:100pt;padding:10pt;margin-left:30pt;background:lime}"+
			"#c{all:inherit;height:10pt;background:red}",
		`<div id="p"><div id="c"></div></div>`, true)

	found := false

	for _, fill := range ops.Fills {
		if fill.Color == [3]float64{1, 0, 0} {
			found = true

			if !tableNear(fill.X, 70) || !tableNear(fill.W, 100) {
				t.Errorf("all:inherit red child %+v, want x 70 width 100", fill)
			}
		}
	}

	if !found {
		t.Errorf("all:inherit fills %v, want a red child fill", ops.Fills)
	}

	allInheritCheckRevert(t)

	t.Run("revert-layer exact rollback", func(t *testing.T) {
		t.Parallel()

		// Batch 7: bounded loser retention in cascadeRaw
		// (internal/layout/cascade_contexts.go) retains the lower-layer
		// loser when all:revert-layer wins, so rollback is exact.
		// revert-layer rolls back to the previous layer's value.
		layered := printBoxOps(t,
			"body{color:red}@layer a{span{color:lime}}@layer b{span{color:blue;all:revert-layer}}",
			"<span>ink</span>", true)

		if len(layered.Texts) != 1 || layered.Texts[0].Color != [3]float64{0, 1, 0} {
			t.Errorf("revert-layer to lower layer: texts %v, want lime", layered.Texts)
		}
	})
}

// Zoom descends to descendants (P2: ResolvedStyle carries the own and
// effective zoom factors, and applyRawToUsed passes the parent factors
// to applyZoomScaled in style_zoom.go). Nested zooms multiply,
// zoom:inherit copies the parent own factor, zoom:initial resets to 1,
// and percentages stay unscaled.
func TestPrintSizingZoomDescendants(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name, rules string
		want        zoomBox
	}{
		// Child fill plus its text run. Only the child paints a fill.
		{"descendant scales by ancestor", ".p{zoom:2}.c{background:red;width:40pt;height:20pt}", zoomBox{0, 80, 40, 0, 24}},
		{"nested zooms multiply", ".p{zoom:2}.c{background:red;zoom:2;width:40pt;height:20pt}", zoomBox{0, 160, 80, 0, 48}},
		{"inherit copies parent factor", ".p{zoom:2}.c{background:red;zoom:inherit;width:40pt;height:20pt}", zoomBox{0, 160,
			80, 0, 48}},
		{"initial resets to ancestor only", ".p{zoom:2}.c{background:red;zoom:initial;width:40pt;height:20pt}", zoomBox{0,
			80, 40, 0, 24}},
		{"percent width unscaled height scaled", ".p{zoom:2}.c{background:red;width:50%;height:20pt}", zoomBox{0, 297.64,
			40, 0, 24}},
		{"malformed descendant keeps ancestor", ".p{zoom:2}.c{background:red;zoom:bogus;width:40pt;height:20pt}", zoomBox{0,
			80, 40, 0, 24}},
	} {
		ops := printBoxOps(t, testCase.rules, `<div class="p"><div class="c">t</div></div>`, true)
		if len(ops.Fills) != 1 || len(ops.Texts) != 1 {
			t.Fatalf("%s: fills %v texts %v", testCase.name, ops.Fills, ops.Texts)
		}

		fill, text := ops.Fills[0], ops.Texts[0]
		got := zoomBox{fill.X, fill.W, fill.H, text.X, text.Size}

		if !tableNear(got.x, testCase.want.x) || !tableNear(got.w, testCase.want.w) ||
			!tableNear(got.h, testCase.want.h) || !tableNear(got.textX, testCase.want.textX) ||
			!tableNear(got.fontSize, testCase.want.fontSize) {
			t.Errorf("%s: got %+v want %+v", testCase.name, got, testCase.want)
		}
	}
}
