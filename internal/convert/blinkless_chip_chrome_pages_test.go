package convert

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// chipChromeCSS mirrors the probe chip rules in the gallery fixtures:
// fixture 57 and 58 lines for .probe-page, .probe-grid, .probe and .badge.
const chipChromeCSS = `
.probe-page{position:relative;width:100%;padding-block:6mm 8mm;padding-inline:3mm;background-color:hsl(0, 0%, 100%)` +
	`;page-break-after:always}
.probe-page:last-of-type{page-break-after:auto}
.probe-grid{display:flex;flex-flow:row wrap;gap:3pt;align-items:stretch}
.probe{flex:0 0 auto;min-width:88pt;max-width:120pt;padding:3pt 4pt;border:0.5pt solid hsl(210, 20%, 82%);border-ra` +
	`dius:2pt;background:hsl(210, 40%, 98%);font-size:6.5pt;line-height:1.25}
.probe code{display:block;font-family:"Courier New",Courier,monospace;color:hsl(222, 50%, 25%);word-break:break-all}
.probe .badge{display:inline-block;margin-block-start:1pt;font-size:5.5pt;text-transform:uppercase;letter-spacing:0` +
	`.04em;padding:0 3pt;border-radius:2pt}
.badge.impl{background:hsl(150, 45%, 88%);color:hsl(150, 50%, 25%)}
.v-maskbox{-webkit-mask-box-image:initial}
.v-maskboxsrc{-webkit-mask-box-image-source:initial}
.v-masknone{mask-border-source:none}
.v-binone{border-image-source:none}
`

func chipChromeProbeFill() [3]float64 { return [3]float64{0.973, 0.98, 0.988} }

func chipChromeBadgeFill() [3]float64 { return [3]float64{0.827, 0.933, 0.878} }

func chipChromeBorderTone() [3]float64 { return [3]float64{0.784, 0.82, 0.855} }

func chipChromeColorClose(got, want [3]float64) bool {
	for i := range 3 {
		diff := got[i] - want[i]
		if diff < -0.01 || diff > 0.01 {
			return false
		}
	}

	return true
}

// chipChromePageCounts returns probe fills, badge fills and border strokes
// on one 0-based page.
func chipChromePageCounts(ops *pdf.PageOps, page int) (int, int, int) {
	var probeFills, badgeFills, borderStrokes int

	for _, fill := range ops.Fills {
		if fill.Page != page {
			continue
		}

		if chipChromeColorClose(fill.Color, chipChromeProbeFill()) {
			probeFills++
		}

		if chipChromeColorClose(fill.Color, chipChromeBadgeFill()) {
			badgeFills++
		}
	}

	for _, stroke := range ops.Strokes {
		if stroke.Page == page && chipChromeColorClose(stroke.Color, chipChromeBorderTone()) {
			borderStrokes++
		}
	}

	return probeFills, badgeFills, borderStrokes
}

func chipChromeGrid(chips int, variant func(index int) string) string {
	var body strings.Builder

	body.WriteString(`<div class="probe-grid">`)

	for i := range chips {
		extra := ""

		if variant != nil {
			extra = variant(i)
		}

		fmt.Fprintf(&body, `<div class="probe%s"><code>prop-%d</code><span class="badge impl">implemented</span></div>`,
			extra, i)
	}

	body.WriteString(`</div>`)

	return body.String()
}

// TestChipChromeOnLaterPages lays two probe-page sections out over two
// pages. The second section starts with chips whose variant classes set a
// mask-border or border-image source to none or to a wide keyword. Those
// declarations mean no image source, so the normal chip border must paint
// on page 2 as well as page 1.
func TestChipChromeOnLaterPages(t *testing.T) {
	t.Parallel()

	variants := []string{" v-maskbox", " v-maskboxsrc", " v-masknone", " v-binone"}

	second := chipChromeGrid(59, func(index int) string {
		if index < len(variants) {
			return variants[index]
		}

		return ""
	})

	body := `<div class="probe-page"><h2>Gallery one</h2>` + chipChromeGrid(59, nil) + `</div>` +
		`<div class="probe-page"><h2>Gallery two</h2>` + second + `</div>`

	ops := countersOps(t, chipChromeCSS, body)

	if ops.Pages < 2 {
		t.Fatalf("pages = %d, want at least 2", ops.Pages)
	}

	for page := range ops.Pages {
		probeFills, badgeFills, borderStrokes := chipChromePageCounts(ops, page)

		if probeFills != 59 || badgeFills != 59 || borderStrokes != 59*8 {
			t.Errorf("page %d: probe fills=%d badge fills=%d border strokes=%d, want 59/59/%d",
				page+1, probeFills, badgeFills, borderStrokes, 59*8)
		}
	}
}

// TestChipChromeNoneSourceKeepsBorder paints one chip per source
// declaration. A none or wide-keyword source is no source, so the normal
// border paints exactly as it does with no such declaration.
func TestChipChromeNoneSourceKeepsBorder(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		extra string
	}{
		{"base", ""},
		{"webkit-mask-box-image-initial", ".x{-webkit-mask-box-image:initial}"},
		{"webkit-mask-box-image-source-initial", ".x{-webkit-mask-box-image-source:initial}"},
		{"mask-border-initial", ".x{mask-border:initial}"},
		{"mask-border-source-initial", ".x{mask-border-source:initial}"},
		{"mask-border-source-none", ".x{mask-border-source:none}"},
		{"border-image-source-none", ".x{border-image-source:none}"},
		{"border-image-source-initial", ".x{border-image-source:initial}"},
	}

	base := ".probe{width:100pt;height:30pt;padding:3pt 4pt;" +
		"border:0.5pt solid hsl(210, 20%, 82%);border-radius:2pt;" +
		"background:hsl(210, 40%, 98%);font-size:6.5pt}"

	for _, testCase := range cases {
		ops := countersOps(t, base+testCase.extra, `<div class="probe x"><code>prop</code></div>`)

		probeFills, _, borderStrokes := chipChromePageCounts(ops, 0)

		if probeFills != 1 || borderStrokes != 8 {
			t.Errorf("%s: probe fills=%d border strokes=%d, want 1/8", testCase.name, probeFills, borderStrokes)
		}
	}
}
