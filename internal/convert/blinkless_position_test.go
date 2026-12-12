package convert

import (
	"encoding/base64"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Page geometry shared by the position tests. The containing block #cb has a
// 10pt left margin, a 20pt top margin, a 200pt by 100pt content box and 5pt of
// padding, so its padding box spans x 10..220 and top 20..130 (A4 is 841.89pt
// tall). The probe #r is 30pt by 20pt. Without offsets #r sits at its static
// position x 15, top 25.
const (
	posPageH  = 841.89
	posBoxW   = 30.0
	posBoxH   = 20.0
	posRules  = "#cb{position:relative;margin:20pt 0 0 10pt;width:200pt;height:100pt;padding:5pt}"
	posRedBox = "#cb #r{width:30pt;height:20pt;background:red}"
)

// posPlace is where a 30pt by 20pt red box lands: left edge x and top edge
// measured down from the page top.
type posPlace struct{ x, top float64 }

func (p posPlace) rect() pdf.FillRect {
	return pdf.FillRect{X: p.x, Y: posPageH - p.top - posBoxH, W: posBoxW, H: posBoxH, Color: [3]float64{1, 0, 0}}
}

func samePosFill(got, want pdf.FillRect) bool {
	return got.Page == want.Page && got.Color == want.Color &&
		math.Abs(got.X-want.X) < 0.01 && math.Abs(got.Y-want.Y) < 0.01 &&
		math.Abs(got.W-want.W) < 0.01 && math.Abs(got.H-want.H) < 0.01
}

// posOps converts a document with the shared containing block rules.
func posOps(t *testing.T, rules, body string, pages int) *pdf.PageOps {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + posRules + posRedBox +
		rules + `</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	ops, err := pdf.ParsePageOps(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	if ops.Pages != pages {
		t.Fatalf("pages = %d, want %d", ops.Pages, pages)
	}

	return ops
}

// posRed places #r (declarations decl added to its rule) inside #cb and
// returns the single red fill.
func posRed(t *testing.T, decl string) pdf.FillRect {
	t.Helper()

	ops := posOps(t, "#cb #r{"+decl+"}", `<div id="cb"><div id="r"></div></div>`, 1)
	if len(ops.Fills) != 1 {
		t.Fatalf("%s: fills %v", decl, ops.Fills)
	}

	return ops.Fills[0]
}

// checkPosCase compares the changed declaration list against the control
// (the same box without the property under test) and the expected numbers.
func checkPosCase(t *testing.T, control, changed string, want posPlace) {
	t.Helper()

	base := posRed(t, control)
	got := posRed(t, changed)

	if !samePosFill(got, want.rect()) {
		t.Errorf("%s: got %+v, want x=%g top=%g (%+v)", changed, got, want.x, want.top, want.rect())
	}

	if samePosFill(got, base) {
		t.Errorf("%s: same as control %+v", changed, base)
	}
}

func TestPrintPositionOffsets(t *testing.T) {
	t.Parallel()

	const abs = "position:absolute;"

	for _, testCase := range []struct {
		name, decl string
		want       posPlace
	}{
		// 97.4.12 top, 97.4.9 left: padding box origin x 10, top 20.
		{"top and left", "top:7pt;left:9pt", posPlace{19, 27}},
		{"negative top and left", "top:-4pt;left:-6pt", posPlace{4, 16}},
		{"em offsets", "top:2em;left:1em", posPlace{22, 44}},
		// 97.4.1 bottom, 97.4.11 right: padding box edge x 220, top 130.
		{"bottom and right", "bottom:7pt;right:9pt", posPlace{181, 103}},
		{"top beats bottom", "top:7pt;bottom:50pt;left:9pt", posPlace{19, 27}},
		{"left beats right", "left:9pt;right:50pt;top:7pt", posPlace{19, 27}},
		// 97.4.2 inset with 1 to 4 values.
		{"inset one value", "inset:7pt", posPlace{17, 27}},
		{"inset two values", "inset:auto 9pt", posPlace{19, 25}},
		{"inset three values", "inset:auto 9pt 11pt", posPlace{19, 99}},
		{"inset three values left mirrors right", "inset:7pt auto 11pt 13pt", posPlace{23, 27}},
		{"inset four values", "inset:1pt 9pt 3pt auto", posPlace{181, 21}},
		{"inset four values left", "inset:auto 9pt 11pt 13pt", posPlace{23, 99}},
		{"later inset beats earlier longhand", "top:3pt;left:5pt;inset:10pt", posPlace{20, 30}},
		{"later longhand beats earlier inset", "inset:10pt;top:3pt;left:5pt", posPlace{15, 23}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			checkPosCase(t, abs, abs+testCase.decl, testCase.want)
		})
	}
}

func TestPrintPositionStretch(t *testing.T) {
	t.Parallel()

	const abs = "position:absolute;left:0;"

	// left plus right, top plus bottom and an auto size fill the containing
	// block: 210 - 10 - 20 wide and 110 - 10 - 20 tall.
	ops := posOps(t, "#cb #r{position:absolute;width:auto;height:auto;left:10pt;right:20pt;top:10pt;bottom:20pt}",
		`<div id="cb"><div id="r"></div></div>`, 1)

	want := pdf.FillRect{X: 20, Y: posPageH - 30 - 80, W: 180, H: 80, Color: [3]float64{1, 0, 0}}
	if len(ops.Fills) != 1 || !samePosFill(ops.Fills[0], want) {
		t.Errorf("stretch fills %v, want %+v", ops.Fills, want)
	}

	control := posRed(t, abs+"height:auto;width:auto")
	if control.H != 0 || control.W == 180 {
		t.Errorf("control %+v should not stretch", control)
	}
}

func TestPrintPositionLogical(t *testing.T) {
	t.Parallel()

	const abs = "position:absolute;"

	for _, testCase := range []struct {
		name, decl string
		want       posPlace
	}{
		// 97.4.5 and 97.4.4: block start and end are top and bottom.
		{"inset-block-start", "inset-block-start:7pt;left:9pt", posPlace{19, 27}},
		{"inset-block-end", "inset-block-end:7pt;left:9pt", posPlace{19, 103}},
		// 97.4.8 and 97.4.7: inline start and end are left and right in ltr.
		{"inset-inline-start", "inset-inline-start:9pt;top:7pt", posPlace{19, 27}},
		{"inset-inline-end", "inset-inline-end:9pt;top:7pt", posPlace{181, 27}},
		// 97.4.3: block shorthand sets top then bottom.
		{"inset-block start only", "inset-block:7pt 11pt;left:9pt", posPlace{19, 27}},
		{"inset-block end only", "inset-block:auto 11pt;left:9pt", posPlace{19, 99}},
		// 97.4.6: inline shorthand sets left then right.
		{"inset-inline start only", "inset-inline:9pt 50pt;top:7pt", posPlace{19, 27}},
		{"inset-inline end only", "inset-inline:auto 9pt;top:7pt", posPlace{181, 27}},
		{"inset-inline one value", "inset-inline:9pt;top:7pt", posPlace{19, 27}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			checkPosCase(t, abs+"top:7pt;left:3pt", abs+testCase.decl, testCase.want)
		})
	}
}

func TestPrintPositionRTL(t *testing.T) {
	t.Parallel()

	const abs = "position:absolute;top:7pt;"

	for _, testCase := range []struct {
		decl     string
		ltr, rtl posPlace
	}{
		{"inset-inline-start:9pt", posPlace{19, 27}, posPlace{181, 27}},
		{"inset-inline-end:9pt", posPlace{181, 27}, posPlace{19, 27}},
		{"inset-inline:9pt 50pt", posPlace{19, 27}, posPlace{181, 27}},
		{"inset-inline:auto 9pt", posPlace{181, 27}, posPlace{19, 27}},
	} {
		ltr := posOps(t, "#cb #r{"+abs+testCase.decl+"}", `<div id="cb"><div id="r"></div></div>`, 1)
		rtl := posOps(t, "#cb{direction:rtl}#cb #r{"+abs+testCase.decl+"}", `<div id="cb"><div id="r"></div></div>`, 1)

		if len(ltr.Fills) != 1 || len(rtl.Fills) != 1 ||
			!samePosFill(ltr.Fills[0], testCase.ltr.rect()) || !samePosFill(rtl.Fills[0], testCase.rtl.rect()) {
			t.Errorf("%s: ltr %v want %+v, rtl %v want %+v",
				testCase.decl, ltr.Fills, testCase.ltr, rtl.Fills, testCase.rtl)
		}
	}
}

func TestPrintPositionMalformed(t *testing.T) {
	t.Parallel()

	const abs = "position:absolute;"

	// A malformed later declaration is dropped, so the earlier valid one
	// still decides the geometry.
	for _, testCase := range []struct {
		valid, broken string
		want          posPlace
	}{
		{"top:7pt;left:9pt", "top:bogus", posPlace{19, 27}},
		{"top:7pt;left:9pt", "left:7pt 8pt", posPlace{19, 27}},
		{"bottom:7pt;right:9pt", "bottom:nope;right:wide", posPlace{181, 103}},
		{"inset:7pt", "inset:1pt 2pt 3pt 4pt 5pt", posPlace{17, 27}},
		{"inset:7pt", "inset:", posPlace{17, 27}},
		{"inset-block-start:7pt;left:9pt", "inset-block-start:oops", posPlace{19, 27}},
		{"inset-inline-start:9pt;top:7pt", "inset-inline-start:1pt 2pt", posPlace{19, 27}},
		{"inset-inline:9pt 50pt;top:7pt", "inset-inline:1pt 2pt 3pt", posPlace{19, 27}},
		{"inset-block:7pt 50pt;left:9pt", "inset-block:x", posPlace{19, 27}},
	} {
		control := posRed(t, abs)
		valid := posRed(t, abs+testCase.valid)
		got := posRed(t, abs+testCase.valid+";"+testCase.broken)

		if !samePosFill(got, valid) || !samePosFill(got, testCase.want.rect()) || samePosFill(got, control) {
			t.Errorf("%s then %s: got %+v, valid-only %+v, want %+v, control %+v",
				testCase.valid, testCase.broken, got, valid, testCase.want.rect(), control)
		}
	}

	// An invalid position keeps the earlier keyword; offsets still apply.
	for _, rule := range []string{
		"position:absolute;position:bogus;top:7pt;left:9pt",
		"position:absolute;top:7pt;left:9pt;position:fixed absolute",
	} {
		got := posRed(t, rule)
		if !samePosFill(got, posPlace{19, 27}.rect()) {
			t.Errorf("%s: got %+v", rule, got)
		}
	}

	// A later valid declaration overrides the earlier one.
	if got := posRed(t, abs+"top:7pt;left:9pt;top:11pt"); !samePosFill(got, posPlace{19, 31}.rect()) {
		t.Errorf("later valid top: got %+v", got)
	}
}

func TestPrintPositionStaticIgnoresOffsets(t *testing.T) {
	t.Parallel()

	control := posRed(t, "")
	offset := posRed(t, "position:static;top:7pt;left:9pt;bottom:3pt;right:4pt;inset:5pt")

	if !samePosFill(control, offset) || !samePosFill(control, posPlace{15, 25}.rect()) {
		t.Errorf("static %+v offset %+v, want %+v", control, offset, posPlace{15, 25}.rect())
	}

	moved := posRed(t, "position:relative;top:7pt;left:9pt")
	if samePosFill(control, moved) {
		t.Errorf("relative did not move: %+v", moved)
	}
}

func TestPrintPositionRelative(t *testing.T) {
	t.Parallel()

	const body = `<div id="cb"><div id="r">T</div><div id="s"></div></div>`

	const rules = "#cb #s{width:30pt;height:20pt;background:blue}"

	control := posOps(t, rules, body, 1)

	for _, testCase := range []struct {
		decl string
		want posPlace
	}{
		{"position:relative;top:3pt;left:4pt", posPlace{19, 28}},
		{"position:relative;bottom:3pt;right:4pt", posPlace{11, 22}},
		{"position:relative;top:3pt;bottom:10pt;left:4pt;right:10pt", posPlace{19, 28}},
	} {
		ops := posOps(t, rules+"#cb #r{"+testCase.decl+"}", body, 1)
		if len(ops.Fills) != 2 || len(ops.Texts) != 1 || len(control.Texts) != 1 {
			t.Fatalf("%s: fills %v texts %v", testCase.decl, ops.Fills, ops.Texts)
		}

		// Fills paint in order: the flow sibling (blue) first, then the
		// relative box, which is positioned.
		red, blue := ops.Fills[1], ops.Fills[0]
		if !samePosFill(red, testCase.want.rect()) {
			t.Errorf("%s: red %+v, want %+v", testCase.decl, red, testCase.want.rect())
		}

		// The flow does not change: the sibling stays below the unmoved box.
		if blue != control.Fills[1] {
			t.Errorf("%s: sibling moved to %+v, control %+v", testCase.decl, blue, control.Fills[1])
		}

		// The text moves with the box by the same delta.
		dx := red.X - control.Fills[0].X
		dy := red.Y - control.Fills[0].Y

		gotText, ctlText := ops.Texts[0], control.Texts[0]
		if math.Abs(gotText.X-ctlText.X-dx) > 0.01 || math.Abs(gotText.Y-ctlText.Y-dy) > 0.01 {
			t.Errorf("%s: text %+v control %+v, box delta %g,%g", testCase.decl, gotText, ctlText, dx, dy)
		}
	}
}

func TestPrintPositionAbsolute(t *testing.T) {
	t.Parallel()

	const body = `<div id="cb"><div id="r"></div><div id="s"></div></div>`

	const rules = "#cb #s{width:30pt;height:20pt;background:blue}"

	control := posOps(t, rules, body, 1)
	if control.Fills[1].Y != posPageH-45-posBoxH {
		t.Fatalf("control sibling %+v", control.Fills[1])
	}

	// An absolute box leaves the flow: the sibling moves up to top 25 and
	// the box paints above it.
	ops := posOps(t, rules+"#cb #r{position:absolute;top:7pt;left:9pt}", body, 1)
	if len(ops.Fills) != 2 || ops.Fills[0].Color != [3]float64{0, 0, 1} ||
		math.Abs(ops.Fills[0].Y-(posPageH-25-posBoxH)) > 0.01 {
		t.Errorf("sibling after absolute: %v", ops.Fills)
	}

	if !samePosFill(ops.Fills[1], posPlace{19, 27}.rect()) {
		t.Errorf("absolute box: %+v", ops.Fills[1])
	}

	// With no offsets the box keeps its static position (below #p).
	staticOps := posOps(t, "#cb #p{height:30pt}#cb #r{position:absolute}",
		`<div id="cb"><div id="p"></div><div id="r"></div></div>`, 1)

	if len(staticOps.Fills) != 1 || !samePosFill(staticOps.Fills[0], posPlace{15, 55}.rect()) {
		t.Errorf("static position: %v", staticOps.Fills)
	}
}

func TestPrintPositionContainingBlock(t *testing.T) {
	t.Parallel()

	const decl = "position:absolute;top:3pt;left:4pt"

	nested := `<div id="cb"><div style="margin:10pt;padding:6pt"><div id="r"></div></div></div>`

	// Nearest positioned ancestor, through a static wrapper: padding box x 10.
	ops := posOps(t, "#cb #r{"+decl+"}", nested, 1)
	if len(ops.Fills) != 1 || !samePosFill(ops.Fills[0], posPlace{14, 23}.rect()) {
		t.Errorf("through static wrapper: %v", ops.Fills)
	}

	// The box is the CB of its own absolute child.
	own := posOps(t, "#cb #w{position:relative;margin:10pt;padding:6pt;width:100pt;height:50pt}#cb #r{"+decl+"}",
		`<div id="cb"><div id="w"><div id="r"></div></div></div>`, 1)

	if len(own.Fills) != 1 || !samePosFill(own.Fills[0], posPlace{29, 38}.rect()) {
		t.Errorf("own relative parent: %v", own.Fills)
	}

	// No positioned ancestor: the initial containing block, the page origin.
	icb := posOps(t, "#cb{position:static}#cb #r{"+decl+"}", `<div id="cb"><div id="r"></div></div>`, 1)
	if len(icb.Fills) != 1 || !samePosFill(icb.Fills[0], posPlace{4, 3}.rect()) {
		t.Errorf("initial containing block: %v", icb.Fills)
	}

	// A border moves the padding box inward: padding box starts at x 12.
	border := posOps(t, "#cb{border:2pt solid #000}#cb #r{"+decl+"}", `<div id="cb"><div id="r"></div></div>`, 1)
	if len(border.Fills) != 1 || !samePosFill(border.Fills[0], posPlace{16, 25}.rect()) {
		t.Errorf("border: %v", border.Fills)
	}
}

func TestPrintPositionFixed(t *testing.T) {
	t.Parallel()

	const body = `<div id="cb"><div id="r"></div></div><div style="page-break-before:always">two</div>`

	// Fixed boxes ignore the containing block and repeat on every page.
	ops := posOps(t, "#cb #r{position:fixed;top:3pt;left:4pt}", body, 2)
	if len(ops.Fills) != 2 {
		t.Fatalf("fixed fills %v", ops.Fills)
	}

	for page, fill := range ops.Fills {
		want := posPlace{4, 3}.rect()
		want.Page = page

		if !samePosFill(fill, want) {
			t.Errorf("page %d: %+v, want %+v", page, fill, want)
		}
	}

	bottom := posOps(t, "#cb #r{position:fixed;bottom:3pt;right:4pt}", body, 2)
	if len(bottom.Fills) != 2 || math.Abs(bottom.Fills[1].Y-3) > 0.01 ||
		math.Abs(bottom.Fills[1].X-(595.28-4-posBoxW)) > 0.01 {
		t.Errorf("fixed bottom right: %v", bottom.Fills)
	}

	// The same box as absolute appears once.
	abs := posOps(t, "#cb #r{position:absolute;top:3pt;left:4pt}", body, 2)
	if len(abs.Fills) != 1 {
		t.Errorf("absolute fills %v", abs.Fills)
	}
}

func TestPrintPositionSticky(t *testing.T) {
	t.Parallel()

	rules := "#r{position:sticky;top:10pt;width:30pt;height:20pt;background:red}"

	// Natural position 300pt down: far from the page edge, so top:10pt
	// changes nothing and the box stays at its flow position.
	far := posOps(t, rules, `<div style="height:300pt"></div><div id="r"></div>`, 1)

	// Natural position 845pt: 3.11pt into page two, closer to the page top
	// than the 10pt inset, so the box slides down to 10pt from the page top.
	near := posOps(t, rules,
		`<div style="height:845pt"></div><div id="r"></div><div style="page-break-before:always">end</div>`, 3)

	plain := posOps(t, "#r{width:30pt;height:20pt;background:red}",
		`<div style="height:845pt"></div><div id="r"></div><div style="page-break-before:always">end</div>`, 3)

	if len(far.Fills) != 1 || math.Abs(far.Fills[0].Y-(posPageH-300-posBoxH)) > 0.01 {
		t.Errorf("sticky far: %v", far.Fills)
	}

	if len(near.Fills) != 1 || len(plain.Fills) != 1 {
		t.Fatalf("sticky near %v plain %v", near.Fills, plain.Fills)
	}

	if near.Fills[0].Page != 1 || math.Abs(near.Fills[0].Y-(posPageH-10-posBoxH)) > 0.01 {
		t.Errorf("sticky near: %+v", near.Fills[0])
	}

	// The control (static) sits 3.11pt below the page top, not at 10pt.
	if math.Abs(plain.Fills[0].Y-(posPageH-(845-posPageH)-posBoxH)) > 0.01 || samePosFill(plain.Fills[0], near.Fills[0]) {
		t.Errorf("static control: %+v", plain.Fills[0])
	}
}

func posFillColors(fills []pdf.FillRect) string {
	names := map[[3]float64]string{{1, 0, 0}: "r", {0, 1, 0}: "g", {0, 0, 1}: "b"}

	var out strings.Builder

	for _, fill := range fills {
		out.WriteString(names[fill.Color])
	}

	return out.String()
}

func TestPrintPositionZIndex(t *testing.T) {
	t.Parallel()

	const body = `<div id="cb"><div id="r"></div><div id="g"></div></div>`

	const rules = "#cb div{width:30pt;height:20pt}#cb #r{background:red}#cb #g{background:lime}"

	// Fill paint order, first to last, for each declaration set.
	for _, testCase := range []struct {
		name, css, want string
	}{
		{"source order", "#r,#g{position:absolute;top:0}", "rg"},
		{"raised first box", "#r,#g{position:absolute;top:0}#r{z-index:1}", "gr"},
		{"raised second box", "#r,#g{position:absolute;top:0}#g{z-index:1}", "rg"},
		{"lowered second box", "#r,#g{position:absolute;top:0}#g{z-index:-1}", "gr"},
		{"higher wins over order", "#r,#g{position:absolute;top:0}#r{z-index:5}#g{z-index:2}", "gr"},
		{"zero is auto level", "#r,#g{position:absolute;top:0}#r{z-index:0}", "rg"},
		{"auto resets", "#r,#g{position:absolute;top:0}#r{z-index:5;z-index:auto}", "rg"},
		{"malformed z-index", "#r,#g{position:absolute;top:0}#r{z-index:1;z-index:1.5}", "gr"},
		{"malformed text z-index", "#r,#g{position:absolute;top:0}#r{z-index:1;z-index:high}", "gr"},
		{"plus sign", "#r,#g{position:absolute;top:0}#r{z-index:+3}", "gr"},
		{"relative boxes", "#r,#g{position:relative}#g{margin-top:-20pt}#r{z-index:1}", "gr"},
	} {
		ops := posOps(t, rules+testCase.css, body, 1)
		if got := posFillColors(ops.Fills); got != testCase.want {
			t.Errorf("%s: paint order %q, want %q", testCase.name, got, testCase.want)
		}
	}
}

func TestPrintPositionStackingLevels(t *testing.T) {
	t.Parallel()

	const rules = "#cb div{width:30pt;height:20pt}#cb #r{background:red}#cb #g{background:lime}"

	// z-index does nothing on a static box: both orders match source order.
	static := posOps(t, rules+"#cb #r{z-index:1}#cb #g{margin-top:-20pt}",
		`<div id="cb"><div id="r"></div><div id="g"></div></div>`, 1)

	if got := posFillColors(static.Fills); got != "rg" {
		t.Errorf("static z-index changed order: %q", got)
	}

	// A positioned box paints above a later in-flow box even at z-index auto.
	plain := posOps(t, rules+"#cb #g{margin-top:-20pt}",
		`<div id="cb"><div id="r"></div><div id="g"></div></div>`, 1)

	rel := posOps(t, rules+"#cb #r{position:relative}#cb #g{margin-top:-20pt}",
		`<div id="cb"><div id="r"></div><div id="g"></div></div>`, 1)

	if posFillColors(plain.Fills) != "rg" || posFillColors(rel.Fills) != "gr" {
		t.Errorf("relative over static: plain %q, relative %q", posFillColors(plain.Fills), posFillColors(rel.Fills))
	}

	// A flex item takes part in z-index without being positioned.
	flexRules := "#f{display:flex}#f div{width:30pt;height:20pt;margin-right:-30pt}#r{background:red}#g{background:lime}"
	flexBody := `<div id="f"><div id="r"></div><div id="g"></div></div>`

	flexPlain := posOps(t, flexRules, flexBody, 1)
	flexRaised := posOps(t, flexRules+"#r{z-index:1}", flexBody, 1)

	if posFillColors(flexPlain.Fills) != "rg" || posFillColors(flexRaised.Fills) != "gr" {
		t.Errorf("flex item z-index: plain %q, raised %q",
			posFillColors(flexPlain.Fills), posFillColors(flexRaised.Fills))
	}

	// Text follows the same order as the boxes that carry it.
	labelled := `<div id="cb"><div id="r">A</div><div id="g">B</div></div>`
	textRules := rules + "#r,#g{position:absolute;top:0}"

	order := func(ops *pdf.PageOps) string {
		var out strings.Builder

		for _, run := range ops.Texts {
			out.WriteString(run.Text)
		}

		return out.String()
	}

	if got := order(posOps(t, textRules, labelled, 1)); got != "AB" {
		t.Errorf("text order %q", got)
	}

	if got := order(posOps(t, textRules+"#r{z-index:1}", labelled, 1)); got != "BA" {
		t.Errorf("raised text order %q", got)
	}
}

func TestPrintPositionAbsoluteImage(t *testing.T) {
	t.Parallel()

	logo, err := os.ReadFile("../../testdata/golden/logo.png")
	if err != nil {
		t.Fatal(err)
	}

	image := `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(logo) + `">`
	body := `<div id="cb">` + image + `</div>`

	for _, testCase := range []struct {
		decl string
		want pdf.ImageBox
	}{
		{"position:absolute;top:7pt;left:9pt", pdf.ImageBox{X: 19, Y: posPageH - 27 - 20, W: 30, H: 20}},
		{"position:absolute;bottom:7pt;right:9pt", pdf.ImageBox{X: 181, Y: posPageH - 103 - 20, W: 30, H: 20}},
		{"position:fixed;top:3pt;left:4pt", pdf.ImageBox{X: 4, Y: posPageH - 3 - 20, W: 30, H: 20}},
	} {
		ops := posOps(t, "#cb img{width:30pt;height:20pt;"+testCase.decl+"}", body, 1)
		if len(ops.Images) != 1 {
			t.Errorf("%s: images %v", testCase.decl, ops.Images)

			continue
		}

		got := ops.Images[0]
		if math.Abs(got.X-testCase.want.X) > 0.01 || math.Abs(got.Y-testCase.want.Y) > 0.01 ||
			math.Abs(got.W-testCase.want.W) > 0.01 || math.Abs(got.H-testCase.want.H) > 0.01 {
			t.Errorf("%s: got %+v, want %+v", testCase.decl, got, testCase.want)
		}
	}
}

// Percentage offsets resolve against the containing block: left and right use
// its width, top and bottom its height. The shared #cb padding box is 210pt
// wide and 110pt tall (x 10..220, top 20..130), so 10% is 21pt across and 11pt
// down. The probe box is 30pt by 20pt.
const (
	posAbs       = "position:absolute;"
	posPageW     = 595.28
	posFixedLeft = posPageW * 0.1
	posFixedTop  = posPageH * 0.1
)

func TestPrintPositionPercentAbsolute(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name, decl string
		want       posPlace
	}{
		// left and right use the width: 10 + 21, and 220 - 30 - 21.
		{"left", "left:10%;top:7pt", posPlace{31, 27}},
		{"left negative", "left:-10%;top:7pt", posPlace{-11, 27}},
		{"right", "right:10%;top:7pt", posPlace{169, 27}},
		// top and bottom use the height: 20 + 11, and 130 - 20 - 11.
		{"top", "top:10%;left:9pt", posPlace{19, 31}},
		{"bottom", "bottom:10%;left:9pt", posPlace{19, 99}},
		{"top and left", "top:10%;left:10%", posPlace{31, 31}},
		// The inset shorthand with one to four values.
		{"inset one value", "inset:10%", posPlace{31, 31}},
		{"inset two values", "inset:10% 20%", posPlace{52, 31}},
		{"inset three values", "inset:5% 10% 15%", posPlace{31, 25.5}},
		{"inset four values right bottom", "inset:auto 10% 10% auto", posPlace{169, 99}},
		{"inset four values bottom left", "inset:auto auto 10% 20%", posPlace{52, 99}},
		// Logical forms map to the physical sides in ltr.
		{"inset-inline-start", "inset-inline-start:10%;top:7pt", posPlace{31, 27}},
		{"inset-inline-end", "inset-inline-end:10%;top:7pt", posPlace{169, 27}},
		{"inset-block-start", "inset-block-start:10%;left:9pt", posPlace{19, 31}},
		{"inset-block-end", "inset-block-end:10%;left:9pt", posPlace{19, 99}},
		{"inset-inline start", "inset-inline:10% 5%;top:7pt", posPlace{31, 27}},
		{"inset-inline end", "inset-inline:auto 10%;top:7pt", posPlace{169, 27}},
		{"inset-block start", "inset-block:10% 5%;left:9pt", posPlace{19, 31}},
		{"inset-block end", "inset-block:auto 10%;left:9pt", posPlace{19, 99}},
		// Lengths and percentages mix, also inside one shorthand.
		{"percent top length left", "top:10%;left:9pt", posPlace{19, 31}},
		{"percent right length bottom", "right:10%;bottom:7pt", posPlace{169, 103}},
		{"inset mixed", "inset:10% 9pt 7pt 20%", posPlace{52, 31}},
		{"inset mixed right bottom", "inset:auto 9pt 10% auto", posPlace{181, 99}},
		// The later declaration wins whichever unit it uses.
		{"length after percent", "left:10%;top:7pt;left:9pt", posPlace{19, 27}},
		{"percent after length", "left:9pt;top:7pt;left:10%", posPlace{31, 27}},
		{"inset after longhand", "left:9pt;top:7pt;inset:10%", posPlace{31, 31}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			checkPosCase(t, posAbs+"top:7pt;left:3pt", posAbs+testCase.decl, testCase.want)
		})
	}
}

func TestPrintPositionPercentRTL(t *testing.T) {
	t.Parallel()

	const body = `<div id="cb"><div id="r"></div></div>`

	for _, testCase := range []struct {
		decl     string
		ltr, rtl posPlace
	}{
		// Inline start and end swap sides, the percentage base stays the width.
		{"inset-inline-start:10%", posPlace{31, 27}, posPlace{169, 27}},
		{"inset-inline-end:10%", posPlace{169, 27}, posPlace{31, 27}},
		{"inset-inline:10% 5%", posPlace{31, 27}, posPlace{169, 27}},
		{"inset-inline:auto 10%", posPlace{169, 27}, posPlace{31, 27}},
		// Physical sides do not depend on direction.
		{"left:10%", posPlace{31, 27}, posPlace{31, 27}},
		{"right:10%", posPlace{169, 27}, posPlace{169, 27}},
	} {
		ltr := posOps(t, "#cb #r{"+posAbs+"top:7pt;"+testCase.decl+"}", body, 1)
		rtl := posOps(t, "#cb{direction:rtl}#cb #r{"+posAbs+"top:7pt;"+testCase.decl+"}", body, 1)

		if len(ltr.Fills) != 1 || len(rtl.Fills) != 1 ||
			!samePosFill(ltr.Fills[0], testCase.ltr.rect()) || !samePosFill(rtl.Fills[0], testCase.rtl.rect()) {
			t.Errorf("%s: ltr %v want %+v, rtl %v want %+v",
				testCase.decl, ltr.Fills, testCase.ltr, rtl.Fills, testCase.rtl)
		}
	}
}

func TestPrintPositionPercentRelative(t *testing.T) {
	t.Parallel()

	// The containing block content box is 200pt by 100pt, so 10% is 20pt
	// across and 10pt down. The static position is x 15, top 25.
	for _, testCase := range []struct {
		name, decl string
		want       posPlace
	}{
		{"left", "left:10%", posPlace{35, 25}},
		{"right", "right:10%", posPlace{-5, 25}},
		{"top", "top:10%", posPlace{15, 35}},
		{"bottom", "bottom:10%", posPlace{15, 15}},
		{"left and top", "left:10%;top:10%", posPlace{35, 35}},
		{"inset", "inset:10%", posPlace{35, 35}},
		{"inset-inline-start and block-start", "inset-inline-start:10%;inset-block-start:10%", posPlace{35, 35}},
		{"mixed length and percent", "left:9pt;top:10%", posPlace{24, 35}},
		{"top beats bottom", "top:10%;bottom:50%", posPlace{15, 35}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			checkPosCase(t, "position:relative", "position:relative;"+testCase.decl, testCase.want)
		})
	}

	// A relative box with a vertical percentage and an indefinite parent
	// height ignores top and bottom, but left still resolves against the width.
	auto := posOps(t, "#cb{height:auto}#cb #r{position:relative;top:10%;bottom:20%;left:10%}",
		`<div id="cb"><div id="r"></div></div>`, 1)

	if len(auto.Fills) != 1 || !samePosFill(auto.Fills[0], posPlace{35, 25}.rect()) {
		t.Errorf("relative with auto height parent: %v, want %+v", auto.Fills, posPlace{35, 25}.rect())
	}
}

func TestPrintPositionPercentFixed(t *testing.T) {
	t.Parallel()

	// Fixed boxes resolve against the page box, not the shared #cb.
	for _, testCase := range []struct {
		name, decl string
		want       posPlace
	}{
		{"left", "left:10%;top:7pt", posPlace{posFixedLeft, 7}},
		{"right", "right:10%;top:7pt", posPlace{posPageW - posBoxW - posFixedLeft, 7}},
		{"top", "top:10%;left:9pt", posPlace{9, posFixedTop}},
		{"bottom", "bottom:10%;left:9pt", posPlace{9, posPageH - posBoxH - posFixedTop}},
		{"inset", "inset:10%", posPlace{posFixedLeft, posFixedTop}},
		{"inset-inline-start and block-start", "inset-inline-start:10%;inset-block-start:10%",
			posPlace{posFixedLeft, posFixedTop}},
		{"mixed length and percent", "right:9pt;bottom:10%",
			posPlace{posPageW - posBoxW - 9, posPageH - posBoxH - posFixedTop}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			checkPosCase(t, "position:fixed;top:7pt;left:3pt", "position:fixed;"+testCase.decl, testCase.want)
		})
	}
}

// A non-parent containing block with a plain length height is known when the
// box is placed.
func TestPrintPositionPercentContainingBlockHeight(t *testing.T) {
	t.Parallel()

	const nested = `<div id="cb"><div style="margin:10pt;padding:6pt"><div id="r"></div></div></div>`

	// Parent is not the containing block, but #cb has height:100pt: the
	// padding box is 110pt tall, the same numbers as the direct child.
	for _, testCase := range []struct {
		name, decl string
		want       posPlace
	}{
		{"top", "top:10%;left:9pt", posPlace{19, 31}},
		{"bottom percent", "bottom:10%;left:9pt", posPlace{19, 99}},
		{"bottom length", "bottom:7pt;left:9pt", posPlace{19, 103}},
		{"inset", "inset:10%", posPlace{31, 31}},
	} {
		got := posOps(t, "#cb #r{"+posAbs+testCase.decl+"}", nested, 1)
		control := posOps(t, "#cb #r{"+posAbs+"top:7pt;left:3pt}", nested, 1)

		if len(got.Fills) != 1 || !samePosFill(got.Fills[0], testCase.want.rect()) ||
			samePosFill(got.Fills[0], control.Fills[0]) {
			t.Errorf("non-parent %s: %v, want %+v, control %v", testCase.name, got.Fills, testCase.want, control.Fills)
		}
	}
}

// An auto-height parent that is the containing block is measured after its
// children are laid out.
func TestPrintPositionPercentOwnHeight(t *testing.T) {
	t.Parallel()

	// The used height is 70pt (5pt padding both sides and a 60pt spacer), so
	// the padding box is top 20..90 and 10% is 7pt.
	const own = `<div id="cb"><div style="height:60pt"></div><div id="r"></div></div>`

	for _, testCase := range []struct {
		decl string
		want posPlace
	}{
		{"top:10%;left:9pt", posPlace{19, 27}},
		{"bottom:10%;left:9pt", posPlace{19, 63}},
	} {
		got := posOps(t, "#cb{height:auto}#cb #r{"+posAbs+testCase.decl+"}", own, 1)
		if len(got.Fills) != 1 || !samePosFill(got.Fills[0], testCase.want.rect()) {
			t.Errorf("auto-height parent %s: %v, want %+v", testCase.decl, got.Fills, testCase.want)
		}
	}
}

// With no positioned ancestor the containing block is the initial one, which
// is the page.
func TestPrintPositionPercentInitialBlock(t *testing.T) {
	t.Parallel()

	// 10% is 84.189pt down and bottom:10% leaves 84.189pt above the page bottom.
	icb := posOps(t, "#cb{position:static}#cb #r{"+posAbs+"top:10%;left:10%}",
		`<div id="cb"><div id="r"></div></div>`, 1)

	if len(icb.Fills) != 1 || !samePosFill(icb.Fills[0], posPlace{posFixedLeft, posFixedTop}.rect()) {
		t.Errorf("initial containing block top and left: %v", icb.Fills)
	}

	icbBottom := posOps(t, "#cb{position:static}#cb #r{"+posAbs+"bottom:10%;left:9pt}",
		`<div id="cb"><div id="r"></div></div>`, 1)

	if len(icbBottom.Fills) != 1 ||
		!samePosFill(icbBottom.Fills[0], posPlace{9, posPageH - posBoxH - posFixedTop}.rect()) {
		t.Errorf("initial containing block bottom: %v", icbBottom.Fills)
	}
}

// With an auto-height containing block that is not the parent, the height is
// unknown when the box is placed. A vertical percentage then counts as auto
// (the static position applies) instead of resolving against the page.
func TestPrintPositionPercentUnknownHeight(t *testing.T) {
	t.Parallel()

	const nested = `<div id="cb"><div style="margin:10pt;padding:6pt"><div id="r"></div></div></div>`

	got := posOps(t, "#cb{height:auto}#cb #r{"+posAbs+"top:10%;left:10%}", nested, 1)
	if len(got.Fills) != 1 {
		t.Fatalf("fills %v", got.Fills)
	}

	// left resolves (10% of the 210pt width), top falls back to the static
	// position: 20 + 5 + 10 margin + 6 padding.
	if want := (posPlace{31, 41}); !samePosFill(got.Fills[0], want.rect()) {
		t.Errorf("unknown height: %+v, want %+v", got.Fills[0], want.rect())
	}
}

// Inline relative offsets move the item without moving the cursor (P4:
// relDX/relDY stamped at collect time, applied at emit time; see
// relativeInsetDelta in style_position_stacking.go). Block relatives pass
// TestPrintPositionRelative. A relative span moves its text but not the
// following text, an inline image moves by its offsets from its static
// line position, and an inline-block keeps its offset on the line.
func TestPrintPositionInlineRelative(t *testing.T) {
	t.Parallel()

	// Span: its text baseline moves with the box, the following block's
	// text stays put. Separate blocks keep the runs unmerged.
	const spanRules = "span{position:relative;left:10pt;top:5pt}"

	const spanBody = "<div><span>ink</span></div><div>tail</div>"

	control := printBoxOps(t, "span{position:static}", spanBody, true)
	moved := printBoxOps(t, spanRules, spanBody, true)

	if len(control.Texts) != 2 || len(moved.Texts) != 2 {
		t.Fatalf("span texts control %v moved %v", control.Texts, moved.Texts)
	}

	if dx := moved.Texts[0].X - control.Texts[0].X; math.Abs(dx-10) > 0.01 {
		t.Errorf("span text dx %g, want 10 (%+v vs %+v)", dx, moved.Texts[0], control.Texts[0])
	}

	if dy := control.Texts[0].Y - moved.Texts[0].Y; math.Abs(dy-5) > 0.01 {
		t.Errorf("span text dy %g, want 5 down (%+v vs %+v)", dy, moved.Texts[0], control.Texts[0])
	}

	if moved.Texts[1].X != control.Texts[1].X || moved.Texts[1].Y != control.Texts[1].Y {
		t.Errorf("tail text moved: %+v vs control %+v", moved.Texts[1], control.Texts[1])
	}

	posCheckInlineImage(t)
	posCheckInlineBlock(t)
}

// posCheckInlineImage pins the relative inline image box.
func posCheckInlineImage(t *testing.T) {
	t.Helper()

	// Inline image inside #cb: static position x 15, top 25, so the
	// relative offsets land at x 24, top 32.
	logo, err := os.ReadFile("../../testdata/golden/logo.png")
	if err != nil {
		t.Fatal(err)
	}

	image := `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(logo) + `">`
	imgOps := posOps(t, "#cb img{width:30pt;height:20pt;position:relative;left:9pt;top:7pt}",
		`<div id="cb">`+image+`</div>`, 1)

	wantImg := pdf.ImageBox{X: 24, Y: posPageH - 32 - 20, W: 30, H: 20}
	if len(imgOps.Images) != 1 || math.Abs(imgOps.Images[0].X-wantImg.X) > 0.01 ||
		math.Abs(imgOps.Images[0].Y-wantImg.Y) > 0.01 {
		t.Errorf("inline relative image: %v, want %+v", imgOps.Images, wantImg)
	}
}

// posCheckInlineBlock pins the relative inline-block fill and
// the following line staying put.
func posCheckInlineBlock(t *testing.T) {
	t.Helper()

	// Inline-block: fill moves 9pt right and 7pt down from its line spot
	// at the content origin, the following line does not move.
	ibControl := printBoxOps(t, ".ib{display:inline-block;width:30pt;height:20pt;background:red}",
		`<div><div class="ib"></div></div><aside>next</aside>`, true)

	ibMoved := printBoxOps(t, ".ib{display:inline-block;width:30pt;height:20pt;background:red;position:relative;left:9"+
		"pt;top:7pt}",
		`<div><div class="ib"></div></div><aside>next</aside>`, true)

	if len(ibControl.Fills) != 1 || len(ibMoved.Fills) != 1 {
		t.Fatalf("inline-block fills control %v moved %v", ibControl.Fills, ibMoved.Fills)
	}

	if dx := ibMoved.Fills[0].X - ibControl.Fills[0].X; math.Abs(dx-9) > 0.01 {
		t.Errorf("inline-block dx %g, want 9 (%+v vs %+v)", dx, ibMoved.Fills[0], ibControl.Fills[0])
	}

	if dy := ibControl.Fills[0].Y - ibMoved.Fills[0].Y; math.Abs(dy-7) > 0.01 {
		t.Errorf("inline-block dy %g, want 7 (%+v vs %+v)", dy, ibMoved.Fills[0], ibControl.Fills[0])
	}

	if len(ibControl.Texts) != 1 || len(ibMoved.Texts) != 1 || ibMoved.Texts[0] != ibControl.Texts[0] {
		t.Errorf("next line moved: %v vs control %v", ibMoved.Texts, ibControl.Texts)
	}
}

// Skipped until P5 lands: stacking contexts stamp their parent chain
// (see the paintOrderBefore blocker note in paint_order.go). A child
// stacking context paints inside its parent context: A1 at z-index 9999
// (or -5) still paints between A and the sibling B at z-index 2. The
// flat sort stamps A1 with its own z-index and orders it outside A.
func TestPrintPositionNestedStackingDeferred(t *testing.T) {
	t.Parallel()

	t.Skip("P5 not landed: op carries only innermost context (flat sort stamps " +
		"the child context with its own z-index); needs stamp-time context parent ids")

	const body = `<div id="a"><div id="a1"></div></div><div id="b"></div>`

	const rules = "#a{position:absolute;z-index:1;width:30pt;height:20pt;background:red}" +
		"#b{position:absolute;z-index:2;width:30pt;height:20pt;background:blue}" +
		"#a1{position:absolute;width:30pt;height:20pt;background:lime}"

	for _, testCase := range []struct{ name, a1z string }{
		{"child high z stays inside parent", "z-index:9999"},
		{"child negative z stays inside parent", "z-index:-5"},
	} {
		ops := printBoxOps(t, rules+"#a1{"+testCase.a1z+"}", body, true)
		if got := posFillColors(ops.Fills); got != "rgb" {
			t.Errorf("%s: paint order %q, want %q (fills %v)", testCase.name, got, "rgb", ops.Fills)
		}
	}
}
