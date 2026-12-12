package convert

import (
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 97.1.1 (all), 97.4.13 (z-index), 99.3.7 (reading-flow) and
// 100.1.2 (background-attachment) tail cases. Each subtest differs from
// its control by one declaration and reads the answer back from the PDF.

func miscTailText(t *testing.T, ops *pdf.PageOps, want string) pdf.TextRun {
	t.Helper()

	for _, txt := range ops.Texts {
		if txt.Text == want {
			return txt
		}
	}

	t.Fatalf("texts %v, want a run %q", ops.Texts, want)

	return pdf.TextRun{}
}

func miscTailFillIndex(t *testing.T, ops *pdf.PageOps, color [3]float64) int {
	t.Helper()

	for idx, fill := range ops.Fills {
		if fill.Color == color {
			return idx
		}
	}

	t.Fatalf("fills %v, want a fill of color %v", ops.Fills, color)

	return -1
}

func miscTailTextIndex(t *testing.T, ops *pdf.PageOps, want string) int {
	t.Helper()

	for idx, txt := range ops.Texts {
		if txt.Text == want {
			return idx
		}
	}

	t.Fatalf("texts %v, want a run %q", ops.Texts, want)

	return -1
}

// 97.1.1 all:initial resets inherited values (color to black, size to
// the 12pt initial, weight to regular) where the control inherits red
// 40pt bold. direction is not reset by all (style_reset.go
// resetsProperty), so an rtl parent still aligns start at the right in
// both the initial and inherit forms. Exact revert-layer rollback stays
// open; see the skipped subtest in TestPrintAllInherit.
func TestPrintAllCascadeMiscTail(t *testing.T) {
	t.Parallel()

	t.Run("initial resets color size and weight", func(t *testing.T) {
		t.Parallel()

		const body = "<span>inkone</span>"

		control := miscTailText(t, printBoxOps(t, "body{color:red;font-size:40pt;font-weight:bold}", body, true), "inkone")
		reset := miscTailText(t, printBoxOps(t, "body{color:red;font-size:40pt;font-weight:bold}span{all:initial}", body,
			true), "inkone")

		bogus := miscTailText(t, printBoxOps(t, "body{color:red;font-size:40pt}span{color:blue;all:bogus}", body, true),
			"inkone")

		if control.Color != [3]float64{1, 0, 0} || !tableNear(control.Size, 40) || !strings.Contains(control.Font, "Bold") {
			t.Fatalf("control = %+v, want red 40pt bold", control)
		}

		if reset.Color != [3]float64{0, 0, 0} || !tableNear(reset.Size, 12) || strings.Contains(reset.Font, "Bold") {
			t.Fatalf("all:initial = %+v, want black 12pt regular", reset)
		}

		if bogus.Color != [3]float64{0, 0, 1} || !tableNear(bogus.Size, 40) {
			t.Fatalf("all:bogus = %+v, want earlier blue 40pt kept", bogus)
		}
	})

	miscTailCheckDirectionSurvives(t)
}

// miscTailCheckDirectionSurvives pins direction surviving
// all:initial and all:inherit.
func miscTailCheckDirectionSurvives(t *testing.T) {
	t.Helper()

	t.Run("direction survives initial and inherit", func(t *testing.T) {
		t.Parallel()

		const body = `<div class="p"><div class="c">inkdir</div></div>`

		ltr := miscTailText(t, printBoxOps(t,
			".p{direction:ltr;width:200pt;font-size:10pt}.c{all:initial}", body, true), "inkdir")

		rtlInitial := miscTailText(t, printBoxOps(t,
			".p{direction:rtl;width:200pt;font-size:10pt}.c{all:initial}", body, true), "inkdir")

		rtlInherit := miscTailText(t, printBoxOps(t,
			".p{direction:rtl;width:200pt;font-size:10pt}.c{all:inherit}", body, true), "inkdir")

		if ltr.X >= 1 {
			t.Fatalf("ltr all:initial x = %.2f, want left edge", ltr.X)
		}

		if rtlInitial.X <= 150 || !tableNear(rtlInitial.Size, 12) {
			t.Fatalf("rtl all:initial = %+v, want right aligned at 12pt (direction kept)", rtlInitial)
		}

		if rtlInherit.X <= 150 || !tableNear(rtlInherit.Size, 10) {
			t.Fatalf("rtl all:inherit = %+v, want right aligned at copied 10pt (direction kept)", rtlInherit)
		}
	})
}

// 97.4.13 z-index: a negative z-index box inside a non-stacking-context
// container paints above the canvas background and below the container
// background, then in-flow and positioned siblings. Fill indices are
// stream (paint) order from pdf.ParsePageOps.
func TestPrintZIndexNegativeRootMisc(t *testing.T) {
	t.Parallel()

	white := [3]float64{1, 1, 1}
	yellow := [3]float64{1, 1, 0}
	redFill := [3]float64{1, 0, 0}
	blueFill := [3]float64{0, 0, 1}

	boxes := `<div class="c"><div class="r">red</div><div class="b">blue</div>inflow</div>`
	redRule := ".r{position:absolute;left:10pt;top:10pt;width:50pt;height:20pt;background:#ff0000}"
	blueRule := ".b{position:absolute;left:30pt;top:20pt;width:50pt;height:20pt;background:#0000ff;z-index:-1}"

	t.Run("transparent container paints above root background", func(t *testing.T) {
		t.Parallel()

		ops := printBoxOps(t,
			"body{background:#ffffff}.c{position:relative;width:200pt;height:100pt}"+redRule+blueRule,
			boxes, true)

		whiteIdx := miscTailFillIndex(t, ops, white)
		blueIdx := miscTailFillIndex(t, ops, blueFill)
		redIdx := miscTailFillIndex(t, ops, redFill)

		if !(whiteIdx < blueIdx && blueIdx < redIdx) {
			t.Fatalf("fill paint order white=%d blue=%d red=%d, want root < negative child < red; fills %v",
				whiteIdx, blueIdx, redIdx, ops.Fills)
		}

		blueText := miscTailTextIndex(t, ops, "blue")
		inflowText := miscTailTextIndex(t, ops, "inflow")
		redText := miscTailTextIndex(t, ops, "red")

		if !(blueText < inflowText && inflowText < redText) {
			t.Fatalf("text paint order blue=%d inflow=%d red=%d; texts %v", blueText, inflowText, redText, ops.Texts)
		}
	})

	miscTailCheckZIndexContainerNested(t, boxes, redRule, blueRule, white, yellow, redFill, blueFill)
}

// miscTailCheckZIndexContainerNested pins the container-background
// and nested stacking paint orders.
func miscTailCheckZIndexContainerNested(t *testing.T, boxes, redRule, blueRule string, white, yellow, redFill,
	blueFill [3]float64) {
	t.Helper()

	t.Run("container background paints above negative child", func(t *testing.T) {
		t.Parallel()

		ops := printBoxOps(t,
			"body{background:#ffffff}.c{position:relative;width:200pt;height:100pt;background:#ffff00}"+redRule+blueRule,
			boxes, true)

		whiteIdx := miscTailFillIndex(t, ops, white)
		blueIdx := miscTailFillIndex(t, ops, blueFill)
		yellowIdx := miscTailFillIndex(t, ops, yellow)
		redIdx := miscTailFillIndex(t, ops, redFill)

		if !(whiteIdx < blueIdx && blueIdx < yellowIdx && yellowIdx < redIdx) {
			t.Fatalf("fill paint order white=%d blue=%d yellow=%d red=%d, want root < negative < container < red; fills %v",
				whiteIdx, blueIdx, yellowIdx, redIdx, ops.Fills)
		}
	})

	t.Run("nested stacking contexts paint as a unit", func(t *testing.T) {
		t.Parallel()

		// Batch 7: stamp-time parent chains (cascade_contexts.go) make
		// A(z:1) holding A1(z:999) paint as one unit before B(z:2).
		// Full numeric proof lives in TestPrintNestedStackingContexts
		// (blinkless_cascade_contexts_test.go).
		ops := printBoxOps(t,
			".a{position:relative;z-index:1;background:#ff0000;width:120pt;height:60pt}"+
				".a1{position:absolute;z-index:999;left:10pt;top:10pt;width:40pt;height:40pt;background:#00ff00}"+
				".b{position:relative;z-index:2;background:#0000ff;width:120pt;height:30pt}",
			`<div class="a">A<div class="a1">A1</div></div><div class="b">B</div>`, true)

		redIdx := miscTailFillIndex(t, ops, [3]float64{1, 0, 0})
		greenIdx := miscTailFillIndex(t, ops, [3]float64{0, 1, 0})
		blueIdx := miscTailFillIndex(t, ops, [3]float64{0, 0, 1})

		if !(redIdx < greenIdx && greenIdx < blueIdx) {
			t.Fatalf("nested contexts fill order red=%d green=%d blue=%d, want A < A1 < B; fills %v",
				redIdx, greenIdx, blueIdx, ops.Fills)
		}
	})
}

// 99.3.7 reading-flow: normal reads in DOM order even when flex layout
// stored the kids in visual placement order. grid-order reads in
// order-modified DOM order (normal when no kid sets order), not by row
// geometry. Structure order is read back through the PDF/UA helpers in
// blinkless_reading_test.go; paint order must not change.
// readingFlowGrid builds the 2x2 grid fixture with optional
// order on the first item.
func readingFlowGrid(withOrder bool) (string, string) {
	order := ""

	if withOrder {
		order = ";order:1"
	}

	rules := `.c{display:grid;grid-template-columns:30pt 30pt;grid-template-rows:10pt 10pt}` +
		`.i1{grid-row:2;grid-column:2` + order + `}.i2{grid-row:1;grid-column:2}` +
		`.i3{grid-row:2;grid-column:1}.i4{grid-row:1;grid-column:1}`

	body := `<div class="c"><p class="i1">AAAPara</p><p class="i2">BBBPara</p><p class="i3">CCCPara</p><p class="i4">` +
		`DDDPara</p></div>`

	return rules, body
}

// readingFlowAssertAscending pins ascending MCIDs across
// the paragraph groups in data.
func readingFlowAssertAscending(t *testing.T, label string, data []byte) {
	t.Helper()

	t.Helper()

	flat := []int{}

	for _, group := range readingParagraphGroups(data) {
		flat = append(flat, group...)
	}

	for idx, mcid := range flat {
		if mcid != idx {
			t.Fatalf("%s P groups = %v, want ascending MCIDs", label, readingParagraphGroups(data))
		}
	}
}

func TestPrintReadingFlowNormalGridOrderMisc(t *testing.T) {
	t.Parallel()

	t.Run("normal keeps DOM order in a reversed flex row", func(t *testing.T) {
		t.Parallel()

		tokens := []string{"AAAPara", "BBBPara"}

		const body = `<div class="c"><p>AAAPara</p><p>BBBPara</p></div>`

		const container = `.c{display:flex;flex-direction:row-reverse}`

		for _, variant := range []struct{ name, flow string }{
			{"default is normal", ""},
			{"explicit normal", ".c{reading-flow:normal}"},
			{"malformed keeps normal", ".c{reading-flow:normal;reading-flow:bogus}"},
		} {
			readingWantReadingOrder(t, variant.name,
				readingUAPDF(t, container+variant.flow, body), tokens, []string{"AAAPara", "BBBPara"})
		}
	})

	// Source A B C D placed at A(2,2) order:1, B(1,2), C(2,1), D(1,1).
	// Row geometry reads D B C A. Order-modified DOM reads B C D A.
	// With no order values grid-order falls back to DOM order A B C D.
	t.Run("grid-order follows order-modified DOM order", func(t *testing.T) {
		t.Parallel()

		four := []string{"AAAPara", "BBBPara", "CCCPara", "DDDPara"}
		rules, body := readingFlowGrid(true)

		control := readingUAPDF(t, rules+`.c{reading-flow:source-order}`, body)
		readingFlowAssertAscending(t, "grid-order source control", control)

		readingWantReadingOrderRel(t, "grid-order with order:1 on first item", control,
			readingUAPDF(t, rules+`.c{reading-flow:grid-order}`, body),
			four, []string{"BBBPara", "CCCPara", "DDDPara", "AAAPara"})
	})

	t.Run("grid-order without order behaves as normal", func(t *testing.T) {
		t.Parallel()

		four := []string{"AAAPara", "BBBPara", "CCCPara", "DDDPara"}
		rules, body := readingFlowGrid(false)

		control := readingUAPDF(t, rules+`.c{reading-flow:normal}`, body)
		readingFlowAssertAscending(t, "grid-order no-order control", control)

		readingWantReadingOrderRel(t, "grid-order with no order values", control,
			readingUAPDF(t, rules+`.c{reading-flow:grid-order}`, body),
			four, []string{"AAAPara", "BBBPara", "CCCPara", "DDDPara"})
	})
}

// bgAttachPDF renders the attachment probe document for one
// background-attachment declaration and returns its page ops.
func bgAttachPDF(t *testing.T, decl string) *pdf.PageOps {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:200pt 200pt;margin:0}body{margin:0}` +
		`.s{height:200pt}.t{width:80pt;height:40pt;margin:10pt;background-image:` + bgLayerURL(t) +
		`;background-repeat:no-repeat;background-size:20pt 20pt;` + decl + `}` +
		`</style></head><body><div class="s"></div><div class="t"></div></body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	ops, err := pdf.ParsePageOps(runPDF(t, req))
	if err != nil {
		t.Fatal(err)
	}

	return ops
}

// bgCheckScrollAttachment pins the scroll tile anchoring at
// the element padding origin on page 2.
func bgCheckScrollAttachment(t *testing.T, scroll *pdf.PageOps) {
	t.Helper()

	if scroll.Pages != 2 {
		t.Fatalf("scroll pages = %d, want 2 (target alone on page 2)", scroll.Pages)
	}

	if len(scroll.Images) == 0 {
		t.Fatalf("scroll images = %v, want the page 2 tile", scroll.Images)
	}

	// Target inset 10pt from the page corner on page 2. Scroll
	// anchors the 20pt tile at the element padding origin:
	// page-local (10,10) top-down = PDF (10,170) 20x20. Fixed anchors
	// at the page origin, clipped to the element fragment:
	// PDF (10,180) 10x10. Malformed after fixed keeps fixed.
	wantScroll := scroll.Images
	if len(wantScroll) != 1 || wantScroll[0].Page != 1 || wantScroll[0].X != 10 || wantScroll[0].Y != 170 ||
		wantScroll[0].W != 20 || wantScroll[0].H != 20 {
		t.Fatalf("scroll images = %v, want page 2 tile (10,170) 20x20", wantScroll)
	}
}

// bgCheckFixedAttachment pins the fixed tile anchoring and
// clipping at the page origin on the fragment page only.
func bgCheckFixedAttachment(t *testing.T, fixed *pdf.PageOps) {
	t.Helper()

	if len(fixed.Images) != 1 || fixed.Images[0].Page != 1 || fixed.Images[0].X != 10 || fixed.Images[0].Y != 180 ||
		fixed.Images[0].W != 10 || fixed.Images[0].H != 10 {
		t.Fatalf("fixed images = %v, want page 2 tile (10,180) 10x10 clipped at the page origin", fixed.Images)
	}

	for _, img := range fixed.Images {
		if img.Page != 1 {
			t.Fatalf("fixed image %+v paints on page %d, want only the element fragment page (index 1)", img, img.Page)
		}
	}
}

// 100.1.2 background-attachment: batch 7 implements true fixed
// semantics (page-box positioning per fragment page; see
// blinkless_background_fixed_test.go). This pin keeps an offset
// geometry where fixed and scroll differ numerically.
func TestPrintBackgroundAttachmentFixedPageBoxMisc(t *testing.T) {
	t.Parallel()

	scroll := bgAttachPDF(t, "background-attachment:scroll")
	fixed := bgAttachPDF(t, "background-attachment:fixed")
	malformed := bgAttachPDF(t, "background-attachment:fixed;background-attachment:bogus")

	bgCheckScrollAttachment(t, scroll)

	bgCheckFixedAttachment(t, fixed)

	if !slices.Equal(malformed.Images, fixed.Images) {
		t.Fatalf("malformed-after-fixed images = %v, want fixed images %v", malformed.Images, fixed.Images)
	}
}
