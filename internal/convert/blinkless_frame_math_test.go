package convert

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Rows 97.2.5 (frame-sizing) and 102.6.1-102.6.3 (math-depth,
// math-shift, math-style).
//
// Stage 1 for frames: a sized iframe paints a fill at its stated
// size. Stage 3: an opted-in srcdoc document (meta
// responsive-embedded-sizing) with a known 80pt content height sizes
// the frame under frame-sizing:content-height; a non-opted document
// and a malformed value alone keep the stated 50pt height, and a
// malformed value after a valid one keeps the valid winner through
// the cascade gate.
//
// Math: the bounded subset in internal/layout/frame_math_layout.go.
// A fraction stacks numerator over denominator around its rule, and
// the operator run sits between them on the math axis. PDF text Y
// grows up, so the numerator run lands at a larger Y than the
// denominator run. Depth 2 on the container halves every script run
// compared with depth 0 (one more sqrt(1/2) level per step, checked
// as a size ratio). math-style:compact shrinks operator runs and
// math-shift:compact shrinks script runs and pulls their raise in.

func frameMathNear(got, want, tol float64) bool {
	return math.Abs(got-want) <= tol
}

func frameMathIframeFill(t *testing.T, rules, body string) (float64, float64) {
	t.Helper()

	ops := printBoxOps(t, rules, body, true)
	if len(ops.Fills) != 1 {
		t.Fatalf("fills %v, want the single iframe fill", ops.Fills)
	}

	return ops.Fills[0].W, ops.Fills[0].H
}

func TestPrintFrameMathIframeBoxSizedControl(t *testing.T) {
	t.Parallel()

	// CSS size wins and paints at the stated size.
	w, h := frameMathIframeFill(t,
		"iframe{width:100pt;height:50pt;background:red}",
		`<iframe src="about:blank"></iframe>`)

	if !tableNear(w, 100) || !tableNear(h, 50) {
		t.Errorf("CSS sized iframe = %gx%g, want 100x50", w, h)
	}

	// Attributes size the frame when CSS does not: 200x100 px is
	// 150x75 pt.
	w, h = frameMathIframeFill(t,
		"iframe{background:red}",
		`<iframe width="200" height="100"></iframe>`)

	if !tableNear(w, 150) || !tableNear(h, 75) {
		t.Errorf("attribute sized iframe = %gx%g, want 150x75", w, h)
	}

	// No size anywhere: the 300x150 px default is 225x112.5 pt.
	w, h = frameMathIframeFill(t,
		"iframe{background:red}",
		`<iframe></iframe>`)

	if !tableNear(w, 225) || !tableNear(h, 112.5) {
		t.Errorf("default sized iframe = %gx%g, want 225x112.5", w, h)
	}
}

func TestPrintFrameMathSizingOptInSrcdoc(t *testing.T) {
	t.Parallel()

	optedIn := `<html><head><meta name="responsive-embedded-sizing"></head>` +
		`<body style="margin:0"><div style="height:80pt"></div></body></html>`

	notOpted := `<html><head></head><body style="margin:0"><div style="height:80pt"></div></body></html>`

	body := func(srcdoc, _ string) string {
		return `<iframe srcdoc='` + srcdoc + `' style="background:red"></iframe>`
	}

	rules := func(decl string) string {
		return "iframe{width:100pt;height:50pt;" + decl + "}"
	}

	// Control: no frame-sizing, stated size stands.
	if _, h := frameMathIframeFill(t, rules(""), body(optedIn, "")); !tableNear(h, 50) {
		t.Errorf("control height = %g, want stated 50", h)
	}

	// Opted-in document under content-height: height follows the
	// embedded 80pt content, not the stated 50pt.
	if _, h := frameMathIframeFill(t, rules("frame-sizing:content-height"), body(optedIn, "")); !tableNear(h, 80) {
		t.Errorf("opted-in content-height height = %g, want embedded 80", h)
	}

	// Same document without the opt-in meta: unchanged.
	if _, h := frameMathIframeFill(t, rules("frame-sizing:content-height"), body(notOpted, "")); !tableNear(h, 50) {
		t.Errorf("non-opted content-height height = %g, want stated 50", h)
	}

	// Malformed value alone keeps auto (the stated size).
	if _, h := frameMathIframeFill(t, rules("frame-sizing:bogus"), body(optedIn, "")); !tableNear(h, 50) {
		t.Errorf("malformed frame-sizing height = %g, want stated 50", h)
	}

	// Malformed after valid: the cascade gate keeps the valid
	// winner, so the opted-in height still applies.
	if _, h := frameMathIframeFill(t,
		rules("frame-sizing:content-height;frame-sizing:bogus"), body(optedIn, "")); !tableNear(h, 80) {
		t.Errorf("valid-then-malformed height = %g, want embedded 80", h)
	}

	// Auto with an opted-in document is a no-op.
	if _, h := frameMathIframeFill(t, rules("frame-sizing:auto"), body(optedIn, "")); !tableNear(h, 50) {
		t.Errorf("auto height = %g, want stated 50", h)
	}
}

func TestPrintFrameMathFracStacks(t *testing.T) {
	t.Parallel()

	ops := rubyMathOps(t, `<p style="margin:0;font-size:24pt"><math>`+
		`<mfrac><mi>x</mi><mi>y</mi></mfrac><mo>+</mo><mn>2</mn></math></p>`)

	num := rubyMathRun(t, ops, "x")
	den := rubyMathRun(t, ops, "y")
	plus := rubyMathRun(t, ops, "+")
	two := rubyMathRun(t, ops, "2")

	// Stacked, not flattened: numerator above the operator axis,
	// denominator below it, each by a clear margin in PDF Y-up
	// space. The flattened control this replaces painted all four
	// runs on one baseline.
	if !(num.Y > plus.Y+2) {
		t.Errorf("numerator Y = %g, want above operator Y %g by over 2pt", num.Y, plus.Y)
	}

	if !(den.Y < plus.Y-2) {
		t.Errorf("denominator Y = %g, want below operator Y %g by over 2pt", den.Y, plus.Y)
	}

	if !(num.Y > den.Y+4) {
		t.Errorf("numerator-denominator Y gap = %g, want over 4pt stacked", num.Y-den.Y)
	}

	// Fraction parts paint at script depth 1: 24 * sqrt(1/2).
	scriptSize := 24 * 0.7071067811865476
	if !frameMathNear(num.Size, scriptSize, 0.1) || !frameMathNear(den.Size, scriptSize, 0.1) {
		t.Errorf("fraction sizes num %g den %g, want script size %g", num.Size, den.Size, scriptSize)
	}

	if !frameMathNear(plus.Size, 24, 0.1) || !frameMathNear(two.Size, 24, 0.1) {
		t.Errorf("operator and operand sizes %g and %g, want 24", plus.Size, two.Size)
	}

	if len(ops.Strokes) == 0 {
		t.Error("fraction rule strokes = 0, want the mfrac rule line")
	}
}

func TestPrintFrameMathDepthScalesScripts(t *testing.T) {
	t.Parallel()

	// MathML Core UA stylesheet resets math { math-depth: 0; font-size: inherit },
	// so author math-depth scaling applies on <math> with font-size: math.
	body := func(style string) string {
		mathAttr := ""
		if style != "" {
			mathAttr = ` style="font-size:math` + style + `"`
		}

		return `<p style="margin:0;font-size:24pt"><math` + mathAttr + `>` +
			`<msup><mi>base</mi><mi>sup</mi></msup></math></p>`
	}

	control := rubyMathOps(t, body(""))
	controlBase := rubyMathRun(t, control, "base")
	controlSup := rubyMathRun(t, control, "sup")

	if !frameMathNear(controlBase.Size, 24, 0.1) {
		t.Fatalf("control base size = %g, want 24", controlBase.Size)
	}

	if !frameMathNear(controlSup.Size, 24*0.7071067811865476, 0.1) {
		t.Fatalf("control sup size = %g, want script size %g", controlSup.Size, 24*0.7071067811865476)
	}

	// Raised, not flattened: the superscript baseline sits above
	// the base baseline in PDF Y-up space.
	if !(controlSup.Y > controlBase.Y+2) {
		t.Errorf("control sup Y = %g, want raised over base Y %g", controlSup.Y, controlBase.Y)
	}

	for _, tc := range []struct {
		name       string
		style      string
		wantRatio  float64 // sup size ratio against control
		wantBaseOK bool
	}{
		{"depth 2 halves script", ";math-depth:2", 0.5, true},
		{"malformed keeps control", ";math-depth:1.5", 1, true},
	} {
		ops := rubyMathOps(t, body(tc.style))
		base := rubyMathRun(t, ops, "base")
		sup := rubyMathRun(t, ops, "sup")

		ratio := sup.Size / controlSup.Size
		if !frameMathNear(ratio, tc.wantRatio, 0.03) {
			t.Errorf("%s: sup size ratio = %g, want %g (sup %g control %g)",
				tc.name, ratio, tc.wantRatio, sup.Size, controlSup.Size)
		}

		if tc.wantRatio != 1 && !(base.Size < controlBase.Size) {
			t.Errorf("%s: base size = %g, want smaller than control %g", tc.name, base.Size, controlBase.Size)
		}
	}
}

func TestPrintFrameMathCompactVariants(t *testing.T) {
	t.Parallel()

	// MathML Core: math-style:compact causes mfrac > * (math-depth: auto-add)
	// to increment depth and shrink to script size (~0.71x), whereas
	// math-style:normal keeps fraction children at base size (1.0x).
	normalFrac := rubyMathOps(t, `<p style="margin:0;font-size:24pt"><math style="math-style:normal">`+
		`<mfrac><mi>x</mi><mi>y</mi></mfrac></math></p>`)
	compactFrac := rubyMathOps(t, `<p style="margin:0;font-size:24pt"><math style="math-style:compact">`+
		`<mfrac><mi>x</mi><mi>y</mi></mfrac></math></p>`)

	normalNum := rubyMathRun(t, normalFrac, "x")
	compactNum := rubyMathRun(t, compactFrac, "x")

	if !frameMathNear(normalNum.Size, 24, 0.1) {
		t.Fatalf("math-style normal fraction numerator size = %g, want 24", normalNum.Size)
	}

	if ratio := compactNum.Size / normalNum.Size; !frameMathNear(ratio, 0.71, 0.03) {
		t.Errorf("math-style compact fraction ratio = %g, want 0.71 (size %g normal %g)",
			ratio, compactNum.Size, normalNum.Size)
	}

	// MathML Core: math-shift:compact lowers the superscript raise to the
	// cramped shift (under 80 percent of normal raise) without altering font size.
	body := func(mathStyle string) string {
		attr := ""
		if mathStyle != "" {
			attr = ` style="` + mathStyle + `"`
		}

		return `<p style="margin:0;font-size:24pt"><math` + attr + `>` +
			`<mo>+</mo><msup><mi>b</mi><mi>s</mi></msup></math></p>`
	}

	control := rubyMathOps(t, body(""))
	controlBase := rubyMathRun(t, control, "b")
	controlScript := rubyMathRun(t, control, "s")
	controlRaise := controlScript.Y - controlBase.Y

	shiftOps := rubyMathOps(t, body("math-shift:compact"))
	shiftBase := rubyMathRun(t, shiftOps, "b")
	shiftScript := rubyMathRun(t, shiftOps, "s")

	if !frameMathNear(shiftScript.Size, controlScript.Size, 0.1) {
		t.Errorf("math-shift compact script size = %g, want unchanged control %g",
			shiftScript.Size, controlScript.Size)
	}

	shiftRaise := shiftScript.Y - shiftBase.Y

	if !(shiftRaise < controlRaise*0.8) {
		t.Errorf("math-shift compact raise = %g, want under 80 percent of control raise %g",
			shiftRaise, controlRaise)
	}
}

func rubyMathRun(t *testing.T, ops *pdf.PageOps, substr string) pdf.TextRun {
	t.Helper()

	for _, run := range ops.Texts {
		if strings.Contains(run.Text, substr) {
			return run
		}
	}

	t.Fatalf("no text run containing %q in %v", substr, ops.Texts)

	return pdf.TextRun{}
}

func rubyMathOps(t *testing.T, body string) *pdf.PageOps {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.SmartShrinking = false

	ops, err := pdf.ParsePageOps(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	if ops.Pages != 1 {
		t.Fatalf("pages = %d, want 1", ops.Pages)
	}

	return ops
}

// TestPrintFrameSizingContentWidth60px proves frame-sizing:content-width on
// an opted-in 60px embedded document shrinks the frame from the 100px
// max-width auto box to 60px plus the 1px border, in the PDF pipeline.
func TestPrintFrameSizingContentWidth60px(t *testing.T) {
	t.Parallel()

	optedIn := `<meta name="responsive-embedded-sizing"><body style="margin:0">` +
		`<div style="width:60px;background:#dbeafe">60px</div>`
	body := func(srcdoc, decl string) string {
		return `<iframe srcdoc='` + srcdoc + `' style="width:auto;max-width:100px;height:36px;` +
			`border:1px solid #1f4b99;background:red;` + decl + `"></iframe>`
	}

	wAuto, hAuto := frameMathIframeFill(t, "",
		body(optedIn, "frame-sizing:auto"))
	wContent, hContent := frameMathIframeFill(t, "",
		body(optedIn, "frame-sizing:content-width"))
	wUnopted, _ := frameMathIframeFill(t, "",
		body(`<body style="margin:0"><div style="width:60px">60px</div>`, "frame-sizing:content-width"))

	if !tableNear(wAuto, 76.5) || !tableNear(hAuto, 28.5) {
		t.Errorf("auto frame = %gx%g, want 76.5x28.5 (100px max-width plus border)", wAuto, hAuto)
	}

	if !tableNear(wContent, 46.5) || !tableNear(hContent, 28.5) {
		t.Errorf("content-width frame = %gx%g, want 46.5x28.5 (60px content plus border)", wContent, hContent)
	}

	if !tableNear(wUnopted, 76.5) {
		t.Errorf("non-opted content-width frame width = %g, want auto 76.5", wUnopted)
	}
}
