package convert

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 102.1.6/102.1.8 and 102.2.6/102.2.10/102.2.12/102.2.13/102.2.14 at
// PDF level. Harnesses reused: posOps (anchor geometry, #cb padding box
// x 10..220, top 20..130, anchor flow top-left x 15 top 25),
// ancestorPerspRun/ancestorPerspectiveMap (ancestor perspective camera),
// planarCheck (parent translate(20pt,10pt), label flow box 8,8..48,28,
// parent content box origin flow (8,8)).

func tailRed() [3]float64 { return [3]float64{1, 0, 0} }

// 102.2.12: -webkit-perspective alone must tilt the rotateY child exactly
// like the standard perspective property (ancestor camera dist 500pt,
// default vanishing point at the parent border-box center (108,58)).
func TestPrintPositionTailWebkitPerspectiveAlias(t *testing.T) {
	t.Parallel()

	lbl := "transform:rotateY(60deg)"

	stdOps, _ := ancestorPerspRun(t, "perspective:500pt;", lbl)
	stdFill := planarFill(t, stdOps, tailRed())

	webkitOps, _ := ancestorPerspRun(t, "-webkit-perspective:500pt;", lbl)
	webkitFill := planarFill(t, webkitOps, tailRed())

	if !samePlanarFill(webkitFill, stdFill, 0.1) {
		t.Errorf("-webkit-perspective fill %+v, want standard fill %+v", webkitFill, stdFill)
	}

	// Numeric anchor: the fill is the spec projection bbox for dist 500.
	baseOps, _ := ancestorPerspRun(t, "", "")
	baseFill := planarFill(t, baseOps, tailRed())
	flowBox := planarBox{baseFill.X, planarPageH - baseFill.Y - baseFill.H, baseFill.X + baseFill.W,
		planarPageH - baseFill.Y}.shifted(-20, -10)

	wantFill := planarPDF(flowToChanged(flowBox, ancestorPerspectiveMap(108, 58)).shifted(20, 10))

	if !samePlanarFill(webkitFill, wantFill, 0.1) {
		t.Errorf("-webkit-perspective fill %+v, want camera-projection fill %+v", webkitFill, wantFill)
	}

	// Orthographic control (no perspective property) must differ.
	ctlOps, _ := ancestorPerspRun(t, "", lbl)

	if samePlanarFill(webkitFill, planarFill(t, ctlOps, tailRed()), 0.1) {
		t.Errorf("-webkit-perspective fill unchanged from orthographic control %+v", webkitFill)
	}

	// Declaration order: the later spelling wins, both directions.
	lateWebkit, _ := ancestorPerspRun(t, "perspective:900pt;-webkit-perspective:500pt;", lbl)
	if !samePlanarFill(planarFill(t, lateWebkit, tailRed()), stdFill, 0.1) {
		t.Errorf("late -webkit-perspective should win at 500pt: %+v", planarFill(t, lateWebkit, tailRed()))
	}

	lateStd, _ := ancestorPerspRun(t, "-webkit-perspective:500pt;perspective:900pt;", lbl)
	if samePlanarFill(planarFill(t, lateStd, tailRed()), stdFill, 0.1) {
		t.Errorf("late standard perspective (900pt) should displace the 500pt alias: %+v", planarFill(t, lateStd, tailRed()))
	}

	// Malformed later alias keeps the earlier valid camera; a bogus-only
	// alias leaves the orthographic control.
	badLate, _ := ancestorPerspRun(t, "-webkit-perspective:500pt;-webkit-perspective:-5pt;", lbl)
	if !samePlanarFill(planarFill(t, badLate, tailRed()), stdFill, 0.1) {
		t.Errorf("malformed -webkit-perspective should keep 500pt: %+v", planarFill(t, badLate, tailRed()))
	}

	bogusOnly, _ := ancestorPerspRun(t, "-webkit-perspective:bogus;", lbl)
	if !samePlanarFill(planarFill(t, bogusOnly, tailRed()), planarFill(t, ctlOps, tailRed()), 0.1) {
		t.Errorf("bogus-only -webkit-perspective should paint the orthographic control: %+v", planarFill(t, bogusOnly,
			tailRed()))
	}
}

// 102.2.13: -webkit-perspective-origin moves the vanishing point exactly
// like perspective-origin (0 0 puts it at the parent top-left).
func TestPrintPositionTailWebkitPerspectiveOriginAlias(t *testing.T) {
	t.Parallel()

	lbl := "transform:rotateY(60deg)"

	stdOps, _ := ancestorPerspRun(t, "perspective:500pt;perspective-origin:0 0;", lbl)
	stdFill := planarFill(t, stdOps, tailRed())

	webkitOps, _ := ancestorPerspRun(t, "-webkit-perspective:500pt;-webkit-perspective-origin:0 0;", lbl)
	webkitFill := planarFill(t, webkitOps, tailRed())

	if !samePlanarFill(webkitFill, stdFill, 0.1) {
		t.Errorf("-webkit-perspective-origin fill %+v, want standard fill %+v", webkitFill, stdFill)
	}

	// Numeric anchor: vanishing point at (0,0), dist 500pt.
	baseOps, _ := ancestorPerspRun(t, "", "")
	baseFill := planarFill(t, baseOps, tailRed())
	flowBox := planarBox{baseFill.X, planarPageH - baseFill.Y - baseFill.H, baseFill.X + baseFill.W,
		planarPageH - baseFill.Y}.shifted(-20, -10)

	wantFill := planarPDF(flowToChanged(flowBox, ancestorPerspectiveMap(0, 0)).shifted(20, 10))

	if !samePlanarFill(webkitFill, wantFill, 0.1) {
		t.Errorf("-webkit-perspective-origin fill %+v, want origin-shifted projection %+v", webkitFill, wantFill)
	}

	// The shifted origin must differ from the default center origin.
	centerOps, _ := ancestorPerspRun(t, "-webkit-perspective:500pt;", lbl)
	if samePlanarFill(webkitFill, planarFill(t, centerOps, tailRed()), 0.1) {
		t.Errorf("-webkit-perspective-origin did not move the vanishing point: %+v", webkitFill)
	}

	// Order reversal and malformed-later behavior mirror the standard name.
	lateWebkit, _ := ancestorPerspRun(t, "perspective:500pt;perspective-origin:50% 50%;-webkit-perspective-origin:0 0;",
		lbl)

	if !samePlanarFill(planarFill(t, lateWebkit, tailRed()), stdFill, 0.1) {
		t.Errorf("late -webkit-perspective-origin should win: %+v", planarFill(t, lateWebkit, tailRed()))
	}

	lateStd, _ := ancestorPerspRun(t, "-webkit-perspective:500pt;-webkit-perspective-origin:0 0;perspective-origin:50%"+
		" 50%;", lbl)

	if samePlanarFill(planarFill(t, lateStd, tailRed()), stdFill, 0.1) {
		t.Errorf("late standard perspective-origin should displace the alias: %+v", planarFill(t, lateStd, tailRed()))
	}

	badLate, _ := ancestorPerspRun(t, "-webkit-perspective:500pt;-webkit-perspective-origin:0 0;-webkit-perspective-or"+
		"igin:bogus bogus;", lbl)

	if !samePlanarFill(planarFill(t, badLate, tailRed()), stdFill, 0.1) {
		t.Errorf("malformed -webkit-perspective-origin should keep 0 0: %+v", planarFill(t, badLate, tailRed()))
	}
}

// tailPreserveRun renders outer (100x100 at flow 0,0) with one inner box
// (also 100x100, so both border-box centers sit at (50,50)) and returns
// the page ops. Counter-rotated children make composition observable:
// preserve-3d nets rotateY(60) over rotateY(-60) to identity, flat
// foreshortens twice (composed A = 0.25 about (50,50)).
func tailPreserveRun(t *testing.T, outerDecl string) *pdf.PageOps {
	t.Helper()

	const innerDecl = "transform:rotateY(-60deg)"

	rules := "#outer{width:100pt;height:100pt;" + outerDecl + "}" +
		"#inner{width:100pt;height:100pt;background:red;" + innerDecl + "}"

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}html,body{margin:0}` + rules +
		`</style></head><body><div id="outer"><div id="inner"></div></div></body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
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

func TestPrintPositionTailTransformStylePreserve3D(t *testing.T) {
	t.Parallel()

	preserveFill := planarFill(t, tailPreserveRun(t, "transform:rotateY(60deg);transform-style:preserve-3d"), tailRed())
	flatFill := planarFill(t, tailPreserveRun(t, "transform:rotateY(60deg);transform-style:flat"), tailRed())
	defaultFill := planarFill(t, tailPreserveRun(t, "transform:rotateY(60deg)"), tailRed())

	// Preserved: identity composition, the full 100x100 box at (0,0).
	wantPreserve := pdf.FillRect{X: 0, Y: planarPageH - 100, W: 100, H: 100, Color: tailRed()}
	if !samePlanarFill(preserveFill, wantPreserve, 0.6) {
		t.Errorf("preserve-3d fill %+v, want identity fill %+v", preserveFill, wantPreserve)
	}

	// Flat (explicit or initial): A = cos(60)*cos(60) = 0.25 about (50,50),
	// so x spans 50-12.5=37.5 .. 62.5.
	wantFlat := pdf.FillRect{X: 37.5, Y: planarPageH - 100, W: 25, H: 100, Color: tailRed()}
	if !samePlanarFill(flatFill, wantFlat, 0.6) {
		t.Errorf("flat fill %+v, want double-foreshortened fill %+v", flatFill, wantFlat)
	}

	if !samePlanarFill(defaultFill, flatFill, 0.1) {
		t.Errorf("initial transform-style should flatten like explicit flat: %+v vs %+v", defaultFill, flatFill)
	}

	if samePlanarFill(preserveFill, flatFill, 0.6) {
		t.Errorf("preserve-3d must differ from flat: %+v", preserveFill)
	}

	// Malformed later value keeps the earlier preserve-3d winner.
	badLate := planarFill(t, tailPreserveRun(t, "transform:rotateY(60deg);transform-style:preserve-3d;transform-style:"+
		"bogus"), tailRed())

	if !samePlanarFill(badLate, preserveFill, 0.1) {
		t.Errorf("malformed transform-style should keep preserve-3d: %+v", badLate)
	}
}

// 102.2.14: -webkit-transform-style must compose exactly like the
// standard name, including declaration order against it.
func TestPrintPositionTailWebkitTransformStyleAlias(t *testing.T) {
	t.Parallel()

	preserveFill := planarFill(t, tailPreserveRun(t, "transform:rotateY(60deg);transform-style:preserve-3d"), tailRed())
	flatFill := planarFill(t, tailPreserveRun(t, "transform:rotateY(60deg);transform-style:flat"), tailRed())

	webkitFill := planarFill(t, tailPreserveRun(t, "transform:rotateY(60deg);-webkit-transform-style:preserve-3d"),
		tailRed())

	if !samePlanarFill(webkitFill, preserveFill, 0.1) {
		t.Errorf("-webkit-transform-style fill %+v, want preserved fill %+v", webkitFill, preserveFill)
	}

	// Later alias overrides earlier standard flat, and vice versa.
	lateAlias := planarFill(t, tailPreserveRun(t, "transform:rotateY(60deg);transform-style:flat;-webkit-transform-sty"+
		"le:preserve-3d"), tailRed())

	if !samePlanarFill(lateAlias, preserveFill, 0.1) {
		t.Errorf("late -webkit-transform-style should preserve: %+v", lateAlias)
	}

	lateStd := planarFill(t, tailPreserveRun(t, "transform:rotateY(60deg);-webkit-transform-style:preserve-3d;transfor"+
		"m-style:flat"), tailRed())

	if !samePlanarFill(lateStd, flatFill, 0.1) {
		t.Errorf("late standard transform-style should flatten: %+v", lateStd)
	}

	bogus := planarFill(t, tailPreserveRun(t, "transform:rotateY(60deg);-webkit-transform-style:preserve-3d;-webkit-tr"+
		"ansform-style:bogus"), tailRed())

	if !samePlanarFill(bogus, preserveFill, 0.1) {
		t.Errorf("malformed -webkit-transform-style should keep preserve-3d: %+v", bogus)
	}
}

// --- independent 3D spec math for the showcase geometry ---

type tailMat4 [16]float64

func tailMul4(a, b tailMat4) tailMat4 {
	var out tailMat4

	for row := range 4 {
		for col := range 4 {
			sum := 0.0

			for k := range 4 {
				sum += a[row*4+k] * b[k*4+col]
			}

			out[row*4+col] = sum
		}
	}

	return out
}

func tailTrans4(x, y float64) tailMat4 {
	return tailMat4{1, 0, 0, x, 0, 1, 0, y, 0, 0, 1, 0, 0, 0, 0, 1}
}

func tailRotX4(deg float64) tailMat4 {
	rad := deg * math.Pi / 180
	c, s := math.Cos(rad), math.Sin(rad)

	return tailMat4{1, 0, 0, 0, 0, c, -s, 0, 0, s, c, 0, 0, 0, 0, 1}
}

func tailRotY4(deg float64) tailMat4 {
	rad := deg * math.Pi / 180
	c, s := math.Cos(rad), math.Sin(rad)

	return tailMat4{c, 0, s, 0, 0, 1, 0, 0, -s, 0, c, 0, 0, 0, 0, 1}
}

func tailApply4(m tailMat4, x, y float64) (float64, float64) {
	return m[0]*x + m[1]*y + m[3], m[4]*x + m[5]*y + m[7]
}

// 102.2.10 under the showcase geometry: outer content-box 200x110 with
// 30pt padding (border box 260x170 at (0,0), origin center (130,85),
// rotateX(38deg)); inner 120x54 at (30,30), origin center (90,57),
// rotateY(24deg). Preserved composition flattens Mo*Mi once,
// orthographically; flat composes the two per-level 2D bakes.
// posTailShowcaseRun renders the preserve-3d showcase document
// for one transform-style and returns the inner fill.
func posTailShowcaseRun(t *testing.T, style string) pdf.FillRect {
	t.Helper()

	rules := "#outer{width:200pt;height:110pt;padding:30pt;transform:rotateX(38deg);transform-style:" + style + "}" +
		"#inner{width:120pt;height:54pt;background:red;transform:rotateY(24deg)}"

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}html,body{margin:0}` + rules +
		`</style></head><body><div id="outer"><div id="inner"></div></div></body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	ops, err := pdf.ParsePageOps(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	return planarFill(t, ops, tailRed())
}

// posTailShowcaseBBox returns the flow bbox under mapFn over
// the showcase corners.
func posTailShowcaseBBox(corners [4][2]float64, mapFn func(x, y float64) (float64, float64)) pdf.FillRect {
	x1, y1, x2, y2 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)

	for _, pt := range corners {
		mx, my := mapFn(pt[0], pt[1])
		x1, y1 = math.Min(x1, mx), math.Min(y1, my)
		x2, y2 = math.Max(x2, mx), math.Max(y2, my)
	}

	return pdf.FillRect{X: x1, Y: planarPageH - y2, W: x2 - x1, H: y2 - y1, Color: tailRed()}
}

func TestPrintPositionTailPreserve3DShowcaseGeometry(t *testing.T) {
	t.Parallel()

	corners := [4][2]float64{{30, 30}, {150, 30}, {30, 84}, {150, 84}}

	mo := tailMul4(tailTrans4(130, 85), tailMul4(tailRotX4(38), tailTrans4(-130, -85)))
	mi := tailMul4(tailTrans4(90, 57), tailMul4(tailRotY4(24), tailTrans4(-90, -57)))
	preserved := tailMul4(mo, mi)

	wantPreserve := posTailShowcaseBBox(corners, func(x, y float64) (float64, float64) {
		return tailApply4(preserved, x,
			y)
	})

	cos24, cos38 := math.Cos(24*math.Pi/180), math.Cos(38*math.Pi/180)
	wantFlat := posTailShowcaseBBox(corners, func(x, y float64) (float64, float64) {
		ix, iy := 90+cos24*(x-90), y

		return ix, 85 + cos38*(iy-85)
	})

	gotPreserve := posTailShowcaseRun(t, "preserve-3d")
	gotFlat := posTailShowcaseRun(t, "flat")

	if !samePlanarFill(gotPreserve, wantPreserve, 0.6) {
		t.Errorf("preserve-3d showcase fill %+v, want composed 3D bbox %+v", gotPreserve, wantPreserve)
	}

	if !samePlanarFill(gotFlat, wantFlat, 0.6) {
		t.Errorf("flat showcase fill %+v, want per-level bake bbox %+v", gotFlat, wantFlat)
	}

	// rotateX(38) over rotateY(24) shows up in the vertical extent:
	// preserved H is about 72.6pt against the flat 42.6pt.
	if samePlanarFill(gotPreserve, gotFlat, 0.6) {
		t.Errorf("preserve-3d showcase matches flat: preserve %+v flat %+v", gotPreserve, gotFlat)
	}
}

// 102.2.6 at PDF level: offset-position moves the ray origin inside the
// reference box (parent content box at flow (8,8)). Ray(90deg) from
// (20px,10px) = (15pt,7.5pt) in ref space, distance 30px = 22.5pt east,
// anchor left top pinned there: the box shifts by (37.5,7.5)pt. Without
// offset-position the ray starts at the ref origin: shift (22.5,0).
func TestPrintPositionTailOffsetPositionPDF(t *testing.T) {
	t.Parallel()

	planarCheck(t, planarBase,
		"offset-path:ray(90deg);offset-distance:30px;offset-rotate:0deg;offset-anchor:left top",
		planarTranslateBy(22.5, 0), false)

	planarCheck(t, planarBase,
		"offset-path:ray(90deg);offset-position:20px 10px;offset-distance:30px;offset-rotate:0deg;offset-anchor:left top",
		planarTranslateBy(37.5, 7.5), false)

	// auto resolves to the same start as the absent declaration.
	planarCheck(t, planarBase,
		"offset-path:ray(90deg);offset-position:auto;offset-distance:30px;offset-rotate:0deg;offset-anchor:left top",
		planarTranslateBy(22.5, 0), false)

	// Malformed later offset-position keeps the earlier valid one.
	planarCheck(t, planarBase,
		"offset-path:ray(90deg);offset-position:20px 10px;offset-position:10px 10px 10px 10px 10px;offset-distance:30px;o"+
			"ffset-rotate:0deg;offset-anchor:left top",
		planarTranslateBy(37.5, 7.5), false)

	// A bogus-only offset-position is dropped at the cascade, so the
	// property keeps its initial auto value and the ray starts at the
	// reference origin, like the absent declaration.
	planarCheck(t, planarBase,
		"offset-path:ray(90deg);offset-position:10px 10px 10px 10px 10px;offset-distance:30px;offset-rotate:0deg;offset-a"+
			"nchor:left top",
		planarTranslateBy(22.5, 0), false)
}

// 102.1.6: dashed-ident entries resolve through the @position-try store.
func TestPrintPositionTailTryFallbacksDashedIdent(t *testing.T) {
	t.Parallel()

	tryRules := "@position-try --below{position-area:bottom}"
	fallback := anchorTargetRun(t, anchorRules+tryRules+anchorTargetRule(";position-anchor:--a;position-area:top;posit"+
		"ion-try-fallbacks:--below"), anchorBody)
	checkAnchorRect(t, "dashed --below resolves to bottom", fallback, anchorRect(20, 55, anchorRed()))

	// Ident plus tactic: --above resolves to top, flip-block turns it to
	// bottom, which fits.
	tryAbove := "@position-try --above{position-area:top}"
	tactic := anchorTargetRun(t, anchorRules+tryAbove+anchorTargetRule(";position-anchor:--a;position-area:top;positio"+
		"n-try-fallbacks:--above flip-block"), anchorBody)
	checkAnchorRect(t, "--above flip-block resolves then flips", tactic, anchorRect(20, 55, anchorRed()))

	// Same ident plus flip-block on --below resolves to top, which does
	// not fit, so the clamped base stands.
	flipped := anchorTargetRun(t, anchorRules+tryRules+anchorTargetRule(";position-anchor:--a;position-area:top;positi"+
		"on-try-fallbacks:--below flip-block"), anchorBody)
	checkAnchorRect(t, "--below flip-block keeps clamped base", flipped, anchorRect(20, 20, anchorRed()))

	// Later same-name rule wins.
	twice := "@position-try --pos{position-area:top}@position-try --pos{position-area:bottom}"
	later := anchorTargetRun(t, anchorRules+twice+anchorTargetRule(";position-anchor:--a;position-area:top;position-tr"+
		"y-fallbacks:--pos"), anchorBody)
	checkAnchorRect(t, "later @position-try rule wins", later, anchorRect(20, 55, anchorRed()))

	// Unknown idents are skipped and a following area entry still wins.
	mixed := anchorTargetRun(t, anchorRules+tryRules+anchorTargetRule(";position-anchor:--a;position-area:top;position"+
		"-try-fallbacks:--missing,bottom"), anchorBody)
	checkAnchorRect(t, "unknown ident skipped, area entry wins", mixed, anchorRect(20, 55, anchorRed()))

	// An empty @position-try block stores no area: the entry is skipped.
	empty := anchorTargetRun(t, anchorRules+"@position-try --empty{}"+anchorTargetRule(";position-anchor:--a;position-"+
		"area:top;position-try-fallbacks:--empty"), anchorBody)
	checkAnchorRect(t, "empty @position-try block skipped", empty, anchorRect(20, 20, anchorRed()))

	// Malformed later fallback declaration keeps the earlier winner.
	badLate := anchorTargetRun(t, anchorRules+tryRules+anchorTargetRule(";position-anchor:--a;position-area:top;positi"+
		"on-try-fallbacks:--below;position-try-fallbacks:bogus-entry"), anchorBody)
	checkAnchorRect(t, "malformed later fallbacks keep winner", badLate, anchorRect(20, 55, anchorRed()))
}

// The css store itself: parsed rules, last-wins lookup, malformed preludes
// dropped without storing.
func TestPrintPositionTailPositionTryStore(t *testing.T) {
	t.Parallel()

	sheet, err := css.Parse("@position-try --below { position-area: bottom; top: 5px; }\n" +
		"@position-try --above { position-area: top; }\n" +
		"@position-try below { position-area: bottom; }\n" +
		"@position-try --junk extra { position-area: bottom; }\n")

	if err != nil {
		t.Fatal(err)
	}

	below := sheet.PositionTry("--below")
	if below == nil || below.Area != "bottom" || below.Top != "5px" {
		t.Fatalf("--below = %+v, want area bottom top 5px", below)
	}

	if above := sheet.PositionTry("--above"); above == nil || above.Area != "top" {
		t.Fatalf("--above = %+v, want area top", above)
	}

	positionTryCheckDropped(t, sheet)
}

// positionTryCheckDropped pins the dropped @position-try preludes:
// missing, non-dashed and two-token names store nothing.
func positionTryCheckDropped(t *testing.T, sheet *css.Stylesheet) {
	t.Helper()

	if sheet.PositionTry("--missing") != nil {
		t.Fatal("--missing found, want nil")
	}

	if sheet.PositionTry("below") != nil {
		t.Fatal("non-dashed prelude stored, want dropped")
	}

	if sheet.PositionTry("--junk") != nil {
		t.Fatal("two-token prelude stored, want dropped")
	}

	if len(sheet.PositionTries) != 2 {
		t.Fatalf("stored rules = %d, want 2 (%v)", len(sheet.PositionTries), sheet.PositionTries)
	}
}

// 102.1.8 bounded anchor-visible: the anchor sits on page 2 (after an
// 860pt spacer, A4 content height 841.89pt) while the containing block
// clamps the placed target onto page 1, so anchor-visible hides it.
// anchor-valid and the no-visibility control paint the clamped rect;
// the same-band control (anchor on page 1) also paints.
func TestPrintPositionTailAnchorVisible(t *testing.T) {
	t.Parallel()

	const spacer = "#spacer{height:860pt}"

	const target = "#t{position:absolute;top:0pt;left:0pt;width:30pt;height:20pt;background:red;position-anchor:--a;po" +
		"sition-area:bottom;position-visibility:"

	const anchorRule = "#a{anchor-name:--a;width:40pt;height:30pt;background:blue}"

	body := `<div id="cb"><div id="t"></div></div><div id="spacer"></div><div id="a"></div>`

	// Page-2 anchor: hidden under anchor-visible only.
	hidden := anchorTargetRunPages(t, anchorRule+spacer+target+"anchor-visible}", body, 2)
	if len(hidden) != 0 {
		t.Errorf("anchor-visible page-2 anchor: red fills %v, want none", hidden)
	}

	// The anchor sits at flow x 0 outside #cb, so the bottom candidate
	// centers at x 5 and clamps into the #cb padding box at x 10, top 110.
	valid := anchorTargetRunPages(t, anchorRule+spacer+target+"anchor-valid}", body, 2)
	checkAnchorRect(t, "anchor-valid page-2 anchor paints clamped", valid, anchorRect(10, 110, anchorRed()))

	plain := anchorTargetRunPages(t, anchorRule+spacer+"#t{position:absolute;top:0pt;left:0pt;width:30pt;height:20pt;b"+
		"ackground:red;position-anchor:--a;position-area:bottom}", body, 2)
	checkAnchorRect(t, "no visibility page-2 anchor paints clamped", plain, anchorRect(10, 110, anchorRed()))

	// Same-band control: no spacer, anchor right after #cb on page 1.
	sameBand := anchorTargetRunPages(t, anchorRule+target+"anchor-visible}",
		`<div id="cb"><div id="t"></div></div><div id="a"></div>`, 1)
	checkAnchorRect(t, "anchor-visible same page paints", sameBand, anchorRect(10, 110, anchorRed()))

	// Missing anchor: anchor-visible hides like anchor-valid.
	missingDoc := `<div id="cb"><div id="t"></div></div>`
	missingRules := "#t{position:absolute;top:0pt;left:0pt;width:30pt;height:20pt;background:red;position-anchor:--mis" +
		"sing;position-area:bottom;position-visibility:anchor-visible}"

	missingHidden := anchorTargetRunPages(t, missingRules, missingDoc, 1)
	if len(missingHidden) != 0 {
		t.Errorf("anchor-visible missing anchor: red fills %v, want none", missingHidden)
	}

	// Malformed later visibility keeps the anchor-visible winner.
	badLate := anchorTargetRunPages(t, anchorRule+spacer+target+"anchor-visible;position-visibility:bogus}", body, 2)
	if len(badLate) != 0 {
		t.Errorf("malformed later visibility should keep anchor-visible: red fills %v", badLate)
	}
}

// anchorTargetRunPages is anchorTargetRun with an explicit page count.
func anchorTargetRunPages(t *testing.T, rules, body string, pages int) []pdf.FillRect {
	t.Helper()

	ops := posOps(t, rules, body, pages)

	return anchorFillsOf(ops, anchorRed())
}
