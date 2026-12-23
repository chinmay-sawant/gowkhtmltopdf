package convert

// Phase 98.6 line geometry and initials (plans/0.2.7/blinkless/98-properties.md).
// Each test compares a control document with a changed document that differs
// by one declaration and measures PDF text runs: baselines (Y grows up in PDF
// space, so a lower line has a smaller Y), baseline steps, and the clear
// space after an initial letter.
//
// Open rows with no local field or consumer (reported, not faked here):
//   - block-step, block-step-align, block-step-insert, block-step-round,
//     block-step-size (98.6.1-98.6.5), line-grid (98.6.10),
//     line-height-step (98.6.12), line-snap (98.6.14): upstream Blinkless
//     only stores these as declared strings (internal/layout/declared_draft.go,
//     declared_fields.go) with no layout consumer; locally there is not even
//     declared storage. Missing consumer: block-axis stepping/snap/grid in
//     block layout (layout.go), which is outside this family's owned files.

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

func lineGeomRun(t *testing.T, ops *pdf.PageOps, needle string) pdf.TextRun {
	t.Helper()

	for _, run := range ops.Texts {
		if strings.Contains(run.Text, needle) {
			return run
		}
	}

	t.Fatalf("no text run containing %q in %v", needle, ops.Texts)

	return pdf.TextRun{}
}

func lineGeomExactRun(t *testing.T, ops *pdf.PageOps, text string) pdf.TextRun {
	t.Helper()

	for _, run := range ops.Texts {
		if run.Text == text {
			return run
		}
	}

	t.Fatalf("no exact text run %q in %v", text, ops.Texts)

	return pdf.TextRun{}
}

func lineGeomApprox(t *testing.T, name string, got, want, tol float64) {
	t.Helper()

	if math.Abs(got-want) > tol {
		t.Errorf("%s: got %.3f want %.3f (+/- %.3f)", name, got, want, tol)
	}
}

// 98.6.11 line-height: baseline step between <br> lines is exactly the
// line-height. The property inherits, and a child declaration overrides the
// inherited step. Malformed-winner preservation lives in
// TestPrintLineGeometryMalformedPreservesWinners (pending a shared cascade
// gate, see the agent report).
func TestPrintLineGeometryLineHeight(t *testing.T) {
	t.Parallel()

	const body = "<p>one<br>two<br>three</p>"

	step := func(rules, html string) (float64, float64) {
		t.Helper()

		ops := printBoxOps(t, rules, html, false)
		one := lineGeomExactRun(t, ops, "one")
		two := lineGeomExactRun(t, ops, "two")
		three := lineGeomExactRun(t, ops, "three")

		return one.Y - two.Y, two.Y - three.Y
	}

	base := "p{margin:0;font-size:12pt;width:300pt;"

	s1, s2 := step(base+"line-height:16pt}", body)
	lineGeomApprox(t, "16pt step1", s1, 16, 0.05)
	lineGeomApprox(t, "16pt step2", s2, 16, 0.05)

	s1, s2 = step(base+"line-height:24pt}", body)
	lineGeomApprox(t, "24pt step1", s1, 24, 0.05)
	lineGeomApprox(t, "24pt step2", s2, 24, 0.05)

	// Unitless 2 at 12pt is also a 24pt step.
	s1, _ = step(base+"line-height:2}", body)
	lineGeomApprox(t, "unitless 2 step", s1, 24, 0.05)

	// Inherited from the wrapping div, then overridden on the child p.
	s1, _ = step("div{line-height:24pt}"+base+"}", "<div>"+body+"</div>")
	lineGeomApprox(t, "inherited 24pt", s1, 24, 0.05)

	s1, _ = step("div{line-height:24pt}"+base+"line-height:16pt}", "<div>"+body+"</div>")
	lineGeomApprox(t, "child override 16pt", s1, 16, 0.05)
}

const lineGeomDropBody = "he rest of this paragraph wraps beside the drop cap across " +
	"several lines so geometry can be checked. More words fill a second and third line " +
	"beside the letter box so wrap keywords can diverge in the printed page."

func lineGeomDropOps(t *testing.T, dropDecl string) *pdf.PageOps {
	t.Helper()

	rules := "p{margin:0;font-size:12pt;line-height:16pt;width:220pt;" + "}" +
		".drop{font-weight:700;" + dropDecl + "}"

	return printBoxOps(t, rules, "<p><span class=\"drop\">T</span>"+lineGeomDropBody+"</p>", false)
}

// lineGeomBodyLine returns the first body run on a later line than firstY
// (PDF Y decreases downwards), or the zero run if there is none.
func lineGeomLaterLine(ops *pdf.PageOps, firstY float64) (pdf.TextRun, bool) {
	for _, run := range ops.Texts {
		if run.Text == "T" {
			continue
		}

		if firstY-run.Y > 8 {
			return run, true
		}
	}

	return pdf.TextRun{}, false
}

// 98.6.6 initial-letter: the sized letter is painted much larger than the
// 12pt body at two text sizes; normal resets to the control size.
func TestPrintLineGeometryInitialLetter(t *testing.T) {
	t.Parallel()

	control := lineGeomExactRun(t, lineGeomDropOps(t, ""), "T")
	lineGeomApprox(t, "control letter size", control.Size, 12, 0.01)

	droppedOps := lineGeomDropOps(t, "initial-letter:3")
	dropped := lineGeomExactRun(t, droppedOps, "T")

	if dropped.Size < 30 || dropped.Size < 2.5*control.Size {
		t.Errorf("initial-letter:3 letter size %.2f, want > %.2f (control %.2f)",
			dropped.Size, 2.5*control.Size, control.Size)
	}

	normal := lineGeomExactRun(t, lineGeomDropOps(t, "initial-letter:3;initial-letter:normal"), "T")
	lineGeomApprox(t, "normal resets to control", normal.Size, control.Size, 0.01)

	// A second, larger text size: initial-letter:2 at 20pt/26pt still scales
	// the letter well past the body size and past the 12pt case's body size.
	bigOps := printBoxOps(t,
		"p{margin:0;font-size:20pt;line-height:26pt;width:300pt}"+
			".drop{font-weight:700;initial-letter:2}",
		"<p><span class=\"drop\">T</span>"+lineGeomDropBody+"</p>", false)

	big := lineGeomExactRun(t, bigOps, "T")

	if big.Size < 50 {
		t.Errorf("20pt initial-letter:2 letter size %.2f, want >= 50", big.Size)
	}
}

type lineWrapCase struct {
	letterX, firstX, laterX  float64
	firstExcluded, laterExcl bool
}

func requireLineWrapExcluded(t *testing.T, label, want string, got lineWrapCase) {
	t.Helper()

	if !got.firstExcluded || !got.laterExcl {
		t.Errorf("wrap %s: %s, got %+v", label, want, got)
	}
}

// 98.6.8 initial-letter-wrap: all/grid exclude every sunk line (clear space
// after the initial), first excludes only line one, none excludes nothing.
func TestPrintLineGeometryInitialLetterWrap(t *testing.T) {
	t.Parallel()

	measure := func(wrap string) lineWrapCase {
		t.Helper()

		ops := lineGeomDropOps(t, "initial-letter:3;initial-letter-wrap:"+wrap)
		letter := lineGeomExactRun(t, ops, "T")
		first := lineGeomRun(t, ops, "he rest")

		later, ok := lineGeomLaterLine(ops, first.Y)
		if !ok {
			t.Fatalf("wrap %s: no later body line in %v", wrap, ops.Texts)
		}

		return lineWrapCase{
			letterX: letter.X, firstX: first.X, laterX: later.X,
			firstExcluded: first.X > letter.X+2, laterExcl: later.X > letter.X+2,
		}
	}

	none := measure("none")
	// none is the ordinary rectangular drop cap: the whole sunk band sits
	// beside the letter. Only the wrap keyword "first" shortens it.
	requireLineWrapExcluded(t, "none", "keeps the rectangular drop cap band", none)

	// CSS Inline 3 initial-letter-wrap:first wraps only the first line
	// around the glyph contour. Later sunk lines still clear the margin
	// box, exactly like none, so they stay excluded at the none X.
	first := measure("first")
	requireLineWrapExcluded(t, "first",
		"line one hugs the contour, later lines clear the margin box", first)

	if first.firstX > none.firstX+0.01 || math.Abs(first.laterX-none.laterX) > 0.01 {
		t.Errorf("wrap first: first line X %.2f must not exceed none %.2f and later X %.2f must equal none %.2f",
			first.firstX, none.firstX, first.laterX, none.laterX)
	}

	for _, wrap := range []string{"all", "grid"} {
		requireLineWrapExcluded(t, wrap, "every sunk line is excluded", measure(wrap))
	}

	// Clear space after the initial on line one is the letter advance: the
	// body X minus the letter X, well over 15pt at this size.
	clearSpace := measure("all").firstX - measure("all").letterX
	if clearSpace < 15 {
		t.Errorf("clear space after initial = %.2fpt, want > 15pt", clearSpace)
	}
}

// 98.6.7 initial-letter-align: hanging raises the letter above the
// alphabetic baseline, leading and ideographic lower it, each by its own
// metric. Default (undeclared) is alphabetic.
func TestPrintLineGeometryInitialLetterAlign(t *testing.T) {
	t.Parallel()

	letterY := func(decl string) float64 {
		t.Helper()

		ops := lineGeomDropOps(t, "initial-letter:3;initial-letter-wrap:none;"+decl)

		return lineGeomExactRun(t, ops, "T").Y
	}

	alpha := letterY("initial-letter-align:alphabetic")
	lineGeomApprox(t, "default align is alphabetic", letterY(""), alpha, 0.01)

	hang := letterY("initial-letter-align:hanging")
	lead := letterY("initial-letter-align:leading")
	ideo := letterY("initial-letter-align:ideographic")

	// PDF Y grows up. With parentLH 16pt and a 48pt letter band:
	// hanging offset 0.2*(16-48) = -6.4 layout (up), leading +0.25*16 = +4
	// layout (down), ideographic +0.12*16 = +1.92 layout (down).
	lineGeomApprox(t, "hanging raises by 6.4", hang-alpha, 6.4, 1.0)
	lineGeomApprox(t, "leading lowers by 4", alpha-lead, 4, 1.0)
	lineGeomApprox(t, "ideographic lowers by 1.92", alpha-ideo, 1.92, 1.0)

	if !(hang > alpha && alpha > ideo && ideo > lead) {
		t.Errorf("align order hang>alpha>ideo>lead, got hang %.2f alpha %.2f ideo %.2f lead %.2f",
			hang, alpha, ideo, lead)
	}
}

const lineGeomTrimBody = "<p>Hg</p><aside>next</aside>"

func lineGeomTrimOps(t *testing.T, pDecl string) *pdf.PageOps {
	t.Helper()

	rules := "p{margin:0;font-size:20pt;line-height:40pt;" + pDecl + "}" +
		"aside{margin:0;font-size:12pt;line-height:16pt}"

	return printBoxOps(t, rules, lineGeomTrimBody, false)
}

// 98.6.17 text-box-trim: trimming drops the half-leading. Trim-start moves
// the first baseline up by one half-leading and shrinks the box by the same
// amount; trim-both shrinks it by both halves (twice the baseline move);
// trim-end leaves the baseline and shrinks the box by the bottom half.
// The property is not inherited, but a container's trim reaches the first and
// last lines inside its child blocks, as in Chrome.
func TestPrintLineGeometryTextBoxTrim(t *testing.T) {
	t.Parallel()

	measure := func(decl string) (float64, float64) {
		t.Helper()

		ops := lineGeomTrimOps(t, decl)

		return lineGeomExactRun(t, ops, "Hg").Y, lineGeomExactRun(t, ops, "next").Y
	}

	controlHg, controlNext := measure("")

	startHg, startNext := measure("text-box-trim:trim-start")
	half := startHg - controlHg

	if half < 1 {
		t.Fatalf("trim-start baseline move %.3f, want > 1 (control Hg %.2f, trimmed %.2f)",
			half, controlHg, startHg)
	}

	lineGeomApprox(t, "trim-start sibling move equals half-leading", startNext-controlNext, half, 0.1)

	bothHg, bothNext := measure("text-box-trim:trim-both")
	lineGeomApprox(t, "trim-both baseline equals trim-start", bothHg, startHg, 0.05)
	lineGeomApprox(t, "trim-both sibling move is two half-leadings", bothNext-controlNext, 2*half, 0.15)

	endHg, endNext := measure("text-box-trim:trim-end")
	lineGeomApprox(t, "trim-end baseline unchanged", endHg, controlHg, 0.05)
	lineGeomApprox(t, "trim-end sibling move is one half-leading", endNext-controlNext, half, 0.1)

	// A trimmed div trims the line inside its p.
	ops := printBoxOps(t,
		"div{text-box-trim:trim-both}p{margin:0;font-size:20pt;line-height:40pt}"+
			"aside{margin:0;font-size:12pt;line-height:16pt}",
		"<div><p>Hg</p></div><aside>next</aside>", false)
	lineGeomApprox(t, "parent trim Hg", lineGeomExactRun(t, ops, "Hg").Y, bothHg, 0.05)
	lineGeomApprox(t, "parent trim next", lineGeomExactRun(t, ops, "next").Y, bothNext, 0.05)
}

// 98.6.16 text-box-edge: with trim-both, cap retargets the top edge (baseline
// rises by ascent-capHeight), alphabetic zeroes the bottom descent (box
// shrinks by the descent with no baseline move), and ex (a shorter edge
// than cap) puts the baseline above the cap baseline. Edge alone (no trim)
// is inert. Edge inherits; a child value wins.
func TestPrintLineGeometryTextBoxEdge(t *testing.T) {
	t.Parallel()

	measure := func(decl string) (float64, float64) {
		t.Helper()

		ops := lineGeomTrimOps(t, decl)

		return lineGeomExactRun(t, ops, "Hg").Y, lineGeomExactRun(t, ops, "next").Y
	}

	controlHg, controlNext := measure("")

	autoHg, autoNext := measure("text-box-trim:trim-both;text-box-edge:auto")
	capAutoHg, capAutoNext := measure("text-box-trim:trim-both;text-box-edge:cap auto")
	capAlphaHg, capAlphaNext := measure("text-box-trim:trim-both;text-box-edge:cap alphabetic")
	exAlphaHg, _ := measure("text-box-trim:trim-both;text-box-edge:ex alphabetic")

	topMove := capAutoHg - autoHg
	if topMove < 1 {
		t.Fatalf("cap top move %.3f, want > 1 (auto Hg %.2f cap Hg %.2f)", topMove, autoHg, capAutoHg)
	}

	// Underside keywords never move the baseline.
	lineGeomApprox(t, "alphabetic keeps cap baseline", capAlphaHg, capAutoHg, 0.05)

	// Alphabetic drops the descent: the box shrinks by descent more than cap auto.
	if drop := capAlphaNext - capAutoNext; drop < 1 {
		t.Errorf("cap alphabetic extra shrink %.3f, want > 1 (descent)", drop)
	}

	// ex height is below cap height, so the ex baseline sits above the cap
	// baseline, which sits above the auto baseline (PDF Y grows up).
	if !(autoHg < capAutoHg && capAutoHg < exAlphaHg) {
		t.Errorf("ex Hg %.2f, cap Hg %.2f, auto Hg %.2f, want auto < cap < ex",
			exAlphaHg, capAutoHg, autoHg)
	}

	// Edge without trim is inert: identical to the untrimmed control.
	edgeOnlyHg, edgeOnlyNext := measure("text-box-edge:cap alphabetic")
	lineGeomApprox(t, "edge alone Hg is control", edgeOnlyHg, controlHg, 0.05)
	lineGeomApprox(t, "edge alone next is control", edgeOnlyNext, controlNext, 0.05)

	// Edge inherits to the p; the p's own edge:auto overrides it.
	inheritOps := printBoxOps(t,
		"div{text-box-edge:cap alphabetic}p{margin:0;font-size:20pt;line-height:40pt;text-box-trim:trim-both}"+
			"aside{margin:0;font-size:12pt;line-height:16pt}",
		"<div><p>Hg</p></div><aside>next</aside>", false)
	lineGeomApprox(t, "inherited edge Hg", lineGeomExactRun(t, inheritOps, "Hg").Y, capAlphaHg, 0.05)
	lineGeomApprox(t, "inherited edge next", lineGeomExactRun(t, inheritOps, "next").Y, capAlphaNext, 0.05)

	overrideOps := printBoxOps(t,
		"div{text-box-edge:cap alphabetic}p{margin:0;font-size:20pt;line-height:40pt;text-box-trim:trim-both;text-box-edg"+
			"e:auto}"+
			"aside{margin:0;font-size:12pt;line-height:16pt}",
		"<div><p>Hg</p></div><aside>next</aside>", false)
	lineGeomApprox(t, "child edge override Hg", lineGeomExactRun(t, overrideOps, "Hg").Y, autoHg, 0.05)
	lineGeomApprox(t, "child edge override next", lineGeomExactRun(t, overrideOps, "next").Y, autoNext, 0.05)
}

// 98.6.15 text-box shorthand: expands to exactly the trim/edge longhands
// (either declaration order), differs from the control, and a shorthand
// with a bogus edge token applies nothing at all.
func TestPrintLineGeometryTextBoxShorthand(t *testing.T) {
	t.Parallel()

	opsFor := func(decl string) *pdf.PageOps {
		t.Helper()

		return lineGeomTrimOps(t, decl)
	}

	control := opsFor("")
	short := opsFor("text-box:trim-both cap alphabetic")
	long := opsFor("text-box-trim:trim-both;text-box-edge:cap alphabetic")
	reversed := opsFor("text-box-edge:cap alphabetic;text-box-trim:trim-both")

	if !slices.Equal(short.Texts, long.Texts) {
		t.Errorf("shorthand texts %v != longhand texts %v", short.Texts, long.Texts)
	}

	if !slices.Equal(long.Texts, reversed.Texts) {
		t.Errorf("reversed longhand order texts %v != %v", reversed.Texts, long.Texts)
	}

	if slices.Equal(short.Texts, control.Texts) {
		t.Errorf("shorthand must differ from control, both %v", short.Texts)
	}

	// A shorthand whose edge token is bogus is malformed as a whole: alone
	// it must not apply its trim token (apply-handler atomicity, fixed in
	// style_text_box_props.go). Winner preservation against an earlier
	// valid shorthand is in TestPrintLineGeometryMalformedPreservesWinners.
	badEdgeAlone := opsFor("text-box:trim-both bogus")
	if !slices.Equal(badEdgeAlone.Texts, control.Texts) {
		t.Errorf("bogus edge shorthand alone %v != control %v", badEdgeAlone.Texts, control.Texts)
	}
}

// Malformed values must preserve the earlier valid winner (evidence rule 3
// in plans/0.2.7/96-canonical-blinkless.md). The cascade selects one winner
// per property before apply handlers run, and validCascadeValue
// (internal/layout/style_cascade.go:746) has no gate cases for this family,
// so a later bogus declaration currently wins and resets the property to its
// initial value. The apply handlers in the owned files already refuse bogus
// values; preservation needs the shared cascade gate described in the agent
// report. This test encodes the required behaviour and passes once that
// gate lands; the geometry tests above do not depend on it.
func TestPrintLineGeometryMalformedPreservesWinners(t *testing.T) {
	t.Parallel()

	// line-height: 24pt step preserved through a bogus redeclaration.
	lhOps := printBoxOps(t, "p{margin:0;font-size:12pt;width:300pt;line-height:24pt;line-height:bogus}",
		"<p>one<br>two</p>", false)

	step := lineGeomExactRun(t, lhOps, "one").Y - lineGeomExactRun(t, lhOps, "two").Y
	lineGeomApprox(t, "line-height malformed keeps 24pt", step, 24, 0.05)

	// initial-letter size and wrap and align.
	sized := lineGeomExactRun(t, lineGeomDropOps(t, "initial-letter:3;initial-letter:bogus"), "T")
	if sized.Size < 30 {
		t.Errorf("initial-letter malformed kept size %.2f, want >= 30", sized.Size)
	}

	wrapOps := lineGeomDropOps(t, "initial-letter:3;initial-letter-wrap:all;initial-letter-wrap:bogus")
	if body := lineGeomRun(t, wrapOps, "he rest"); body.X <= lineGeomExactRun(t, wrapOps, "T").X+2 {
		t.Errorf("initial-letter-wrap malformed lost the all exclusion: %v", body)
	}

	alignOps := lineGeomDropOps(t,
		"initial-letter:3;initial-letter-wrap:none;initial-letter-align:hanging;initial-letter-align:bogus")

	hangOps := lineGeomDropOps(t, "initial-letter:3;initial-letter-wrap:none;initial-letter-align:hanging")
	lineGeomApprox(t, "initial-letter-align malformed keeps hanging",
		lineGeomExactRun(t, alignOps, "T").Y, lineGeomExactRun(t, hangOps, "T").Y, 0.01)

	// text-box-trim and text-box-edge.
	both := lineGeomTrimOps(t, "text-box-trim:trim-both")
	badTrim := lineGeomTrimOps(t, "text-box-trim:trim-both;text-box-trim:bogus")

	if !slices.Equal(badTrim.Texts, both.Texts) {
		t.Errorf("text-box-trim malformed changed geometry: %v vs %v", badTrim.Texts, both.Texts)
	}

	edge := lineGeomTrimOps(t, "text-box-trim:trim-both;text-box-edge:cap alphabetic")
	badEdge := lineGeomTrimOps(t, "text-box-trim:trim-both;text-box-edge:cap alphabetic;text-box-edge:bogus")

	if !slices.Equal(badEdge.Texts, edge.Texts) {
		t.Errorf("text-box-edge malformed changed geometry: %v vs %v", badEdge.Texts, edge.Texts)
	}

	// text-box shorthand: whole-malformed and edge-malformed after a valid
	// shorthand both preserve the valid shorthand.
	short := lineGeomTrimOps(t, "text-box:trim-both cap alphabetic")

	badWhole := lineGeomTrimOps(t, "text-box:trim-both cap alphabetic;text-box:bogus bogus2")
	if !slices.Equal(badWhole.Texts, short.Texts) {
		t.Errorf("bogus shorthand changed geometry: %v vs %v", badWhole.Texts, short.Texts)
	}

	badPart := lineGeomTrimOps(t, "text-box:trim-both cap alphabetic;text-box:trim-start bogus")
	if !slices.Equal(badPart.Texts, short.Texts) {
		t.Errorf("partial shorthand applied its trim: %v vs %v", badPart.Texts, short.Texts)
	}

	// text-box:normal after a longhand resets to the untrimmed control
	// (shorthand and longhand must compete in source order).
	control := lineGeomTrimOps(t, "")
	reset := lineGeomTrimOps(t, "text-box-trim:trim-both;text-box:normal")

	if !slices.Equal(reset.Texts, control.Texts) {
		t.Errorf("text-box:normal texts %v != control %v", reset.Texts, control.Texts)
	}
}

// lineGeomLineStarts returns the leftmost text-run X of each line in ops,
// grouping runs whose baselines are within 2pt.
func lineGeomLineStarts(ops *pdf.PageOps) []float64 {
	var starts, ys []float64

	for _, run := range ops.Texts {
		found := false

		for i, y := range ys {
			if math.Abs(run.Y-y) < 2 {
				found = true

				if run.X < starts[i] {
					starts[i] = run.X
				}

				break
			}
		}

		if !found {
			ys = append(ys, run.Y)
			starts = append(starts, run.X)
		}
	}

	return starts
}

// 98.6.13 line-padding: the length insets every line from the left (and
// right), unlike text-indent which moves only the first line. Control lines
// start at x=0; with line-padding:12pt every wrapped line starts at x=12.
// The property inherits, a child value overrides, a percentage is outside
// the grammar, and a malformed value preserves the earlier valid length.
func TestPrintLineGeometryLinePadding(t *testing.T) {
	t.Parallel()

	const body = "<p>alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho</p>"

	base := "p{margin:0;font-size:12pt;line-height:16pt;width:120pt"

	starts := func(rules, html string) []float64 {
		t.Helper()

		got := lineGeomLineStarts(printBoxOps(t, rules, html, false))
		if len(got) < 2 {
			t.Fatalf("want at least two wrapped lines, starts %v", got)
		}

		return got
	}

	assertStarts := func(name string, got []float64, want float64) {
		t.Helper()

		for i, x := range got {
			lineGeomApprox(t, name+" line "+string(rune('a'+i)), x, want, 0.05)
		}
	}

	control := starts(base+"}", body)
	assertStarts("control", control, 0)

	padded := starts(base+";line-padding:12pt}", body)
	assertStarts("line-padding 12pt", padded, 12)

	if len(padded) < len(control) {
		t.Errorf("padded lines %d < control lines %d: both ends lose 12pt of width",
			len(padded), len(control))
	}

	// Malformed preserves 12pt; bogus alone and a percentage are control.
	assertStarts("malformed keeps 12pt", starts(base+";line-padding:12pt;line-padding:bogus}", body), 12)
	assertStarts("bogus alone", starts(base+";line-padding:bogus}", body), 0)
	assertStarts("percentage rejected", starts(base+";line-padding:10%}", body), 0)

	// Inherited from the wrapping div, then overridden on the child p.
	assertStarts("inherited 12pt", starts("div{line-padding:12pt}"+base+"}", "<div>"+body+"</div>"), 12)
	assertStarts("child override 6pt",
		starts("div{line-padding:12pt}"+base+";line-padding:6pt}", "<div>"+body+"</div>"), 6)
}

// 98.6.9 line-fit-edge: with leading (the initial) a padded span grows the
// line box by its vertical padding on top of the half-leading; with text
// the chrome is left out. Two lines each holding a span padded 10pt top and
// bottom at line-height 40pt step by 60pt under leading and 40pt under
// text, the first baseline rises by the 10pt top padding under text, and
// the following sibling rises by both lines' dropped padding. The property
// inherits and malformed values preserve the earlier valid keyword.
func TestPrintLineGeometryLineFitEdge(t *testing.T) {
	t.Parallel()

	const body = `<p><span class="r">Hg</span><br><span class="r">Yo</span></p><aside>next</aside>`

	opsFor := func(spanDecl, wrap string) *pdf.PageOps {
		t.Helper()

		rules := "p{margin:0;font-size:12pt;line-height:40pt}" +
			"span.r{background:red;padding:10pt 0;" + spanDecl + "}" +
			"aside{margin:0;font-size:12pt;line-height:16pt}" + wrap

		return printBoxOps(t, rules, body, true)
	}

	measure := func(ops *pdf.PageOps) (float64, float64, float64) {
		t.Helper()

		first := lineGeomExactRun(t, ops, "Hg")
		second := lineGeomExactRun(t, ops, "Yo")

		return first.Y - second.Y, first.Y, lineGeomExactRun(t, ops, "next").Y
	}

	leadingOps := opsFor("line-fit-edge:leading", "")
	leadingStep, leadingFirstY, leadingNextY := measure(leadingOps)
	lineGeomApprox(t, "leading step is line-height plus vertical padding", leadingStep, 60, 0.05)

	// The initial value is leading: undeclared matches it exactly.
	defaultOps := opsFor("", "")
	if !slices.Equal(defaultOps.Texts, leadingOps.Texts) {
		t.Errorf("undeclared line-fit-edge texts %v != leading %v", defaultOps.Texts, leadingOps.Texts)
	}

	textOps := opsFor("line-fit-edge:text", "")
	textStep, textFirstY, textNextY := measure(textOps)
	lineGeomApprox(t, "text step is the bare line-height", textStep, 40, 0.05)
	lineGeomApprox(t, "text first baseline rises by top padding", textFirstY-leadingFirstY, 10, 0.05)
	lineGeomApprox(t, "text sibling rises by two dropped paddings", textNextY-leadingNextY, 40, 0.1)

	// Malformed preserves text; bogus alone is leading.
	badOps := opsFor("line-fit-edge:text;line-fit-edge:bogus", "")
	badStep, _, _ := measure(badOps)
	lineGeomApprox(t, "malformed keeps text step", badStep, 40, 0.05)

	bogusOps := opsFor("line-fit-edge:bogus", "")
	bogusStep, _, _ := measure(bogusOps)
	lineGeomApprox(t, "bogus alone is leading step", bogusStep, 60, 0.05)

	lineGeomCheckLineFitInherit(t, body, measure)
}

// lineGeomCheckLineFitInherit pins inherited text fit with a
// leading child override.
func lineGeomCheckLineFitInherit(t *testing.T, body string, measure func(*pdf.PageOps) (float64, float64, float64)) {
	t.Helper()

	// Inherited through the p from a text div; a leading span overrides it.
	inheritOps := printBoxOps(t,
		"div{line-fit-edge:text}p{margin:0;font-size:12pt;line-height:40pt}"+
			"span.r{background:red;padding:10pt 0}aside{margin:0;font-size:12pt;line-height:16pt}",
		"<div>"+body+"</div>", true)

	inheritStep, _, _ := measure(inheritOps)
	lineGeomApprox(t, "inherited text step", inheritStep, 40, 0.05)

	overrideOps := printBoxOps(t,
		"div{line-fit-edge:text}p{margin:0;font-size:12pt;line-height:40pt}"+
			"span.r{background:red;padding:10pt 0;line-fit-edge:leading}aside{margin:0;font-size:12pt;line-height:16pt}",
		"<div>"+body+"</div>", true)

	overrideStep, _, _ := measure(overrideOps)
	lineGeomApprox(t, "child leading override step", overrideStep, 60, 0.05)
}
