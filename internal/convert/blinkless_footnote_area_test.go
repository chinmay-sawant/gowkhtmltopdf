package convert

import (
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// float: footnote (CSS GCPM section 2): a call stays in the text, and the
// body, led by a marker, goes to the foot of the call's page under a
// separator. All Y values are pdf.TextRun page space (origin bottom-left, y
// grows up), page height 100pt from navPDFBytes.

func fnAreaSeparator(ops *pdf.PageOps, page int) (pdf.StrokeSegment, bool) {
	for _, seg := range ops.Strokes {
		if seg.Page != page {
			continue
		}

		dy := seg.Y2 - seg.Y1
		if dy < 0 {
			dy = -dy
		}

		dx := seg.X2 - seg.X1
		if dx < 0 {
			dx = -dx
		}

		if dy < 0.01 && dx > 50 && seg.Width > 0.4 && seg.Width < 0.6 {
			return seg, true
		}
	}

	return pdf.StrokeSegment{}, false
}

func fnAreaRun(t *testing.T, ops *pdf.PageOps, text string) pdf.TextRun {
	t.Helper()

	run, ok := navFindRun(ops, text)
	if !ok {
		t.Fatalf("run %q missing in %v", text, ops.Texts)
	}

	return run
}

const fnAreaBody = `<p>CallLine <span class="fn">AreaNote</span></p>` +
	`<div style="height:55pt"></div><p>LowerBody</p>` +
	`<div style="height:100pt"></div><p>PageTwoLine</p>`

func TestFootnoteAreaBodyAtPageBottom(t *testing.T) {
	t.Parallel()

	for _, display := range []string{"block", "inline", "compact", "block;footnote-display:bogus"} {
		ops := navOpsFrom(t, navPDFBytes(t, ".fn{float:footnote;footnote-display:"+display+"}", fnAreaBody))
		note := fnAreaRun(t, ops, "1. AreaNote")
		call := fnAreaRun(t, ops, "1")

		if note.Page != 0 || call.Page != 0 || !(note.Y < 20) {
			t.Fatalf("%s: note %v call %v, want both on page one with the note at its foot", display, note, call)
		}

		fnAreaCheckPage(t, display, ops)
	}
}

// fnAreaCheckPage pins the superscript call, the separator and the body text
// kept clear of the area on page one.
func fnAreaCheckPage(t *testing.T, display string, ops *pdf.PageOps) {
	t.Helper()

	note := fnAreaRun(t, ops, "1. AreaNote")
	call := fnAreaRun(t, ops, "1")
	line := fnAreaRun(t, ops, "CallLine ")

	if call.Y <= line.Y || call.Size >= line.Size {
		t.Errorf("%s: call %v is not a superscript of %v", display, call, line)
	}

	sep, ok := fnAreaSeparator(ops, 0)
	if !ok || note.Y >= sep.Y1 || sep.Y1 >= line.Y {
		t.Fatalf("%s: want note < separator < call line, strokes %v", display, ops.Strokes)
	}

	if lower := fnAreaRun(t, ops, "LowerBody"); lower.Page == 0 && lower.Y < sep.Y1 {
		t.Errorf("%s: body text %v runs into the area", display, lower)
	}
}

// Inline and compact bodies share a line in the area; block bodies stack.
func TestFootnoteAreaDisplayArrangesBodies(t *testing.T) {
	t.Parallel()

	const body = `<p>BodyText <span class="fn">One</span><span class="fn">Two</span> tail</p>`

	for display, shared := range map[string]bool{"block": false, "inline": true, "compact": true} {
		ops := navOpsFrom(t, navPDFBytes(t, ".fn{float:footnote;footnote-display:"+display+"}", body))
		one := fnAreaRun(t, ops, "1. One")
		two := fnAreaRun(t, ops, "2. Two")

		if shared && (one.Y != two.Y || two.X <= one.X+20) {
			t.Errorf("%s: bodies %v and %v do not share a line", display, one, two)
		}

		if !shared && !(two.Y < one.Y && two.X == one.X) {
			t.Errorf("%s: bodies %v and %v do not stack", display, one, two)
		}
	}
}

// A body too tall for its page carries on at the foot of the next ones.
func TestFootnoteAreaLongBodyCarries(t *testing.T) {
	t.Parallel()

	var lines []string
	for idx := 1; idx <= 25; idx++ {
		lines = append(lines, "C"+strconv.Itoa(idx))
	}

	ops := navOpsFrom(t, navPDFBytes(t, ".fn{float:footnote}",
		`<p>Call<span class="fn">`+strings.Join(lines, "<br>")+`</span></p><p>After</p>`))

	page := 0

	for idx, text := range lines {
		if idx == 0 {
			text = "1. C1"
		}

		run := fnAreaRun(t, ops, text)
		if run.Page < page || run.Page > page+1 {
			t.Fatalf("line %s on page %d after page %d: %v", text, run.Page, page, ops.Texts)
		}

		page = run.Page
	}

	if page == 0 {
		t.Fatalf("long body did not carry: %v", ops.Texts)
	}
}

// A forced break after text that moved off the area still starts a new page.
func TestFootnoteAreaKeepsForcedBreak(t *testing.T) {
	t.Parallel()

	ops := navOpsFrom(t, navPDFBytes(t, "p{margin:0}.fn{float:footnote}",
		`<p>Call<span class="fn">Fn</span></p><p>x1<br>x2<br>x3<br>x4<br>x5<br>x6<br>x7<br>x8</p>`+
			`<p style="break-before:page">Forced</p>`))

	last := fnAreaRun(t, ops, "x8")
	forced := fnAreaRun(t, ops, "Forced")

	if forced.Page <= last.Page {
		t.Fatalf("forced paragraph on page %d, x8 on page %d", forced.Page, last.Page)
	}
}
