package convert

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Phase 101.2 SVG stroke tests. Inline SVG reaches the PDF as one raster
// image, so cases compare pinned-time PDF bytes: a changed declaration
// must change the raster, and a malformed repeat must not. Markup
// presentation attributes exercise the rasterizer today; CSS dash, cap
// and join declarations need the layout_svg.go attribute-emission patch
// (pending-integrator-patch P3 in the 101.2 report).

func printSVGStrokeCase(t *testing.T, rules, body string) []byte {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:A4;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false
	req.Now = func() time.Time { return time.Unix(1700000000, 0).UTC() }

	data := runPDF(t, req)

	ops, err := pdf.ParsePageOps(data)
	if err != nil || len(ops.Images) == 0 {
		t.Fatalf("svg stroke case produced no image: ops=%+v err=%v", ops, err)
	}

	return data
}

func svgStrokeDigest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))[:16]
}

func svgStrokeDiffer(t *testing.T, label string, a, b []byte) {
	t.Helper()

	if svgStrokeDigest(a) == svgStrokeDigest(b) {
		t.Errorf("%s: PDFs identical (%s), want a visible difference", label, svgStrokeDigest(a))
	}
}

func svgStrokeSame(t *testing.T, label string, a, b []byte) {
	t.Helper()

	if svgStrokeDigest(a) != svgStrokeDigest(b) {
		t.Errorf("%s: PDFs differ (%s vs %s), want identical", label, svgStrokeDigest(a), svgStrokeDigest(b))
	}
}

const svgStrokeLineBody = `<svg width="120" height="40" viewBox="0 0 120 40">` +
	`<line id="p" x1="5" y1="20" x2="115" y2="20"/></svg>`

const svgStrokeOpenBody = `<svg width="120" height="40" viewBox="0 0 120 40">` +
	`<polyline id="p" points="8,34 60,6 112,34" fill="none"/></svg>`

const svgStrokeClosedBody = `<svg width="120" height="40" viewBox="0 0 120 40">` +
	`<polygon id="p" points="8,34 60,6 112,34" fill="none"/></svg>`

// TestPrintSVGStrokePaint covers the Verify rows (101.2.1 stroke,
// 101.2.16 stroke-opacity, 101.2.21 stroke-width) on the wired path.
func TestPrintSVGStrokePaint(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{}", svgStrokeLineBody)
	red := printSVGStrokeCase(t, "#p{stroke:red;stroke-width:6pt}", svgStrokeLineBody)
	svgStrokeDiffer(t, "stroke:red", control, red)

	widths := map[string][]byte{"2pt": red}

	for _, decl := range []string{"0.75pt", "14pt"} {
		widths[decl] = printSVGStrokeCase(t, "#p{stroke:red;stroke-width:"+decl+"}", svgStrokeLineBody)
	}

	svgStrokeDiffer(t, "width 6pt vs 0.75pt", red, widths["0.75pt"])
	svgStrokeDiffer(t, "width 14pt vs 6pt", red, widths["14pt"])

	faint := printSVGStrokeCase(t, "#p{stroke:red;stroke-width:6pt;stroke-opacity:0.3}", svgStrokeLineBody)
	svgStrokeDiffer(t, "stroke-opacity 0.3 vs 1", red, faint)

	groupBody := `<svg width="120" height="40" viewBox="0 0 120 40">` +
		`<g id="g"><line x1="5" y1="20" x2="115" y2="20"/></g></svg>`

	inherited := printSVGStrokeCase(t, "#g{stroke:blue;stroke-width:6pt}", groupBody)
	svgStrokeDiffer(t, "inherited stroke from g", control, inherited)
}

// TestPrintSVGStrokePaintMalformed: a bogus repeat must keep the earlier
// valid winner. Pending the validSVGStrokeCascadeValue wiring (P2); the
// cascade gate does not reject these values yet.
func TestPrintSVGStrokePaintMalformed(t *testing.T) {
	t.Parallel()

	good := printSVGStrokeCase(t, "#p{stroke:red;stroke-width:6pt;stroke-opacity:0.3}", svgStrokeLineBody)
	bogus := printSVGStrokeCase(t,
		"#p{stroke:red;stroke-width:6pt;stroke-opacity:0.3;stroke-width:bogus}",
		svgStrokeLineBody)
	svgStrokeSame(t, "stroke-width:bogus keeps 6pt", good, bogus)

	bogus = printSVGStrokeCase(t,
		"#p{stroke:red;stroke-width:6pt;stroke-opacity:0.3;stroke-opacity:bogus}",
		svgStrokeLineBody)
	svgStrokeSame(t, "stroke-opacity:bogus keeps 0.3", good, bogus)

	bogus = printSVGStrokeCase(t,
		"#p{stroke:red;stroke-width:6pt;stroke-opacity:0.3;stroke:bogus}",
		svgStrokeLineBody)
	svgStrokeSame(t, "stroke:bogus keeps red", good, bogus)
}

// TestPrintSVGStrokeDashAttr covers dasharray, dashoffset and linecap
// through markup attributes, which the rasterizer reads today.
func TestPrintSVGStrokeDashAttr(t *testing.T) {
	t.Parallel()

	attr := func(extra string) string {
		return `<svg width="120" height="40" viewBox="0 0 120 40">` +
			`<line x1="5" y1="20" x2="115" y2="20" stroke="red" stroke-width="6" ` + extra + `/></svg>`
	}

	solid := printSVGStrokeCase(t, "", attr(""))
	dashed := printSVGStrokeCase(t, "", attr(`stroke-dasharray="10 6"`))
	svgStrokeDiffer(t, "dasharray vs solid", solid, dashed)

	shifted := printSVGStrokeCase(t, "", attr(`stroke-dasharray="10 6" stroke-dashoffset="4"`))
	svgStrokeDiffer(t, "dashoffset 4 vs 0", dashed, shifted)

	wrapped := printSVGStrokeCase(t, "", attr(`stroke-dasharray="10 6" stroke-dashoffset="16"`))
	svgStrokeSame(t, "dashoffset 16 wraps one period", dashed, wrapped)

	butt := printSVGStrokeCase(t, "", attr(`stroke-dasharray="10 6" stroke-linecap="butt"`))
	round := printSVGStrokeCase(t, "", attr(`stroke-dasharray="10 6" stroke-linecap="round"`))
	square := printSVGStrokeCase(t, "", attr(`stroke-dasharray="10 6" stroke-linecap="square"`))
	svgStrokeDiffer(t, "linecap round vs butt", butt, round)
	svgStrokeDiffer(t, "linecap square vs butt", butt, square)
	svgStrokeDiffer(t, "linecap round vs square", round, square)
}

// TestPrintSVGStrokeDashCSS is pending-integrator-patch P3: CSS dash
// declarations are stored but never serialized onto the shape yet, so
// these cases equal the solid control until layout_svg.go emits them.
func TestPrintSVGStrokeDashCSS(t *testing.T) {
	t.Parallel()

	solid := printSVGStrokeCase(t, "#p{stroke:red;stroke-width:6pt}", svgStrokeLineBody)
	dashed := printSVGStrokeCase(t, "#p{stroke:red;stroke-width:6pt;stroke-dasharray:12 6}", svgStrokeLineBody)
	svgStrokeDiffer(t, "CSS dasharray vs solid", solid, dashed)

	shifted := printSVGStrokeCase(t,
		"#p{stroke:red;stroke-width:6pt;stroke-dasharray:12 6;stroke-dashoffset:4}",
		svgStrokeLineBody)
	svgStrokeDiffer(t, "CSS dashoffset 4 vs 0", dashed, shifted)

	round := printSVGStrokeCase(t,
		"#p{stroke:red;stroke-width:6pt;stroke-dasharray:12 6;stroke-linecap:round}",
		svgStrokeLineBody)
	svgStrokeDiffer(t, "CSS linecap round vs butt", dashed, round)

	bogus := printSVGStrokeCase(t,
		"#p{stroke:red;stroke-width:6pt;stroke-dasharray:12 6;stroke-dasharray:bogus tokens}",
		svgStrokeLineBody)
	svgStrokeSame(t, "CSS stroke-dasharray:bogus keeps list", dashed, bogus)
}

// TestPrintSVGStrokeJoinAttr covers linejoin and miterlimit through
// markup attributes, plus the closed-polygon seam under scaling.
func TestPrintSVGStrokeJoinAttr(t *testing.T) {
	t.Parallel()

	attr := func(shape, extra string) string {
		return `<svg width="120" height="40" viewBox="0 0 120 40">` +
			`<` + shape + ` points="8,34 60,6 112,34" fill="none" stroke="red" stroke-width="8" ` +
			extra + `/></svg>`
	}

	miter := printSVGStrokeCase(t, "", attr("polyline", `stroke-linejoin="miter"`))
	bevel := printSVGStrokeCase(t, "", attr("polyline", `stroke-linejoin="bevel"`))
	round := printSVGStrokeCase(t, "", attr("polyline", `stroke-linejoin="round"`))
	svgStrokeDiffer(t, "linejoin bevel vs miter", miter, bevel)
	svgStrokeDiffer(t, "linejoin round vs miter", miter, round)

	// No markup-attr miterlimit assert here: the serializer emits attrs in
	// map order and the canvas only honors stroke-miterlimit when it
	// precedes stroke-linejoin, so that path is nondeterministic. The CSS
	// case below covers miterlimit deterministically.

	closed := printSVGStrokeCase(t, "", attr("polygon", `stroke-linejoin="miter"`))
	svgStrokeDiffer(t, "closed polygon seam vs open polyline", miter, closed)
}

// TestPrintSVGStrokeJoinCSS is pending-integrator-patch P3, like the CSS
// dash cases.
func TestPrintSVGStrokeJoinCSS(t *testing.T) {
	t.Parallel()

	miter := printSVGStrokeCase(t, "#p{stroke:red;stroke-width:8pt;stroke-linejoin:miter}", svgStrokeOpenBody)
	bevel := printSVGStrokeCase(t, "#p{stroke:red;stroke-width:8pt;stroke-linejoin:bevel}", svgStrokeOpenBody)
	svgStrokeDiffer(t, "CSS linejoin bevel vs miter", miter, bevel)

	limited := printSVGStrokeCase(t,
		"#p{stroke:red;stroke-width:8pt;stroke-linejoin:miter;stroke-miterlimit:1}",
		svgStrokeOpenBody)

	free := printSVGStrokeCase(t,
		"#p{stroke:red;stroke-width:8pt;stroke-linejoin:miter;stroke-miterlimit:100}",
		svgStrokeOpenBody)
	svgStrokeDiffer(t, "CSS miterlimit 1 vs 100", limited, free)
	svgStrokeSame(t, "CSS miterlimit 1 falls back to bevel", limited, bevel)
	svgStrokeSame(t, "CSS miterlimit 100 equals plain miter", free, miter)

	closed := printSVGStrokeCase(t, "#p{stroke:red;stroke-width:8pt;stroke-linejoin:miter}", svgStrokeClosedBody)
	svgStrokeDiffer(t, "CSS closed seam vs open", miter, closed)
}

// TestPrintSVGStrokeColorLonghand is pending-integrator-patch P1 (handler
// registration) and P2 (cascade gate): stroke-color has no handler yet.
func TestPrintSVGStrokeColorLonghand(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{stroke-width:6pt}", svgStrokeLineBody)
	red := printSVGStrokeCase(t, "#p{stroke-color:red;stroke-width:6pt}", svgStrokeLineBody)
	svgStrokeDiffer(t, "stroke-color red vs none", control, red)

	layered := printSVGStrokeCase(t, "#p{stroke-color:red, blue;stroke-width:6pt}", svgStrokeLineBody)
	svgStrokeSame(t, "stroke-color first layer wins", red, layered)

	bogus := printSVGStrokeCase(t, "#p{stroke-color:red;stroke-color:red,,blue;stroke-width:6pt}", svgStrokeLineBody)
	svgStrokeSame(t, "stroke-color malformed list keeps red", red, bogus)
}

// TestPrintSVGStrokeDraftNoRaster pins the Open draft rows: storage and
// validation exist upstream, but no local raster effect is claimed, so a
// valid or malformed draft declaration leaves the control PDF unchanged.
func TestPrintSVGStrokeDraftNoRaster(t *testing.T) {
	t.Parallel()

	control := printSVGStrokeCase(t, "#p{stroke:red;stroke-width:6pt}", svgStrokeLineBody)

	for _, decl := range []string{
		"stroke-align:inset",
		"stroke-alignment:outer",
		"stroke-break:slice",
		"stroke-dash-corner:4px",
		"stroke-dash-justify:stretch dashes",
		"stroke-dashadjust:compress gaps",
		"stroke-dashcorner:2px",
		"stroke-image:url(#nope)",
		"stroke-origin:stroke-box",
		"stroke-position:center",
		"stroke-repeat:repeat",
		"stroke-size:10px auto",
		// Malformed values must also leave the picture alone.
		"stroke-align:outer",
		"stroke-alignment:outset",
		"stroke-break:fill",
		"stroke-dash-corner:10%",
		"stroke-dash-justify:stretch compress",
		"stroke-dashadjust:dashes",
		"stroke-image:url(#a",
		"stroke-origin:nowhere",
		"stroke-position:left bogus",
		"stroke-repeat:repeat-x repeat",
		"stroke-size:-5px",
	} {
		got := printSVGStrokeCase(t, "#p{stroke:red;stroke-width:6pt;"+decl+"}", svgStrokeLineBody)
		svgStrokeSame(t, decl, control, got)
	}
}
