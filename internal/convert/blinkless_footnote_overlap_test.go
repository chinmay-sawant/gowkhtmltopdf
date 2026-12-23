package convert

import "testing"

// A note kept on its call line sits after the line's text, never on top of it,
// and a second note sits after the first.
func TestPrintFootnoteInlineDoesNotOverlapLine(t *testing.T) {
	t.Parallel()

	const body = `<p>BodyText <span class="fn">One</span><span class="fn">Two</span> tail</p>`

	for _, display := range []string{"inline", "compact"} {
		ops := navOpsFrom(t, navPDFBytes(t, ".fn{float:footnote;footnote-display:"+display+"}", body))

		text, okText := navFindRun(ops, "BodyText tail")
		one, okOne := navFindRun(ops, "One")
		two, okTwo := navFindRun(ops, "Two")

		if !okText || !okOne || !okTwo {
			t.Fatalf("%s: runs missing in %v", display, ops.Texts)
		}

		// "BodyText tail" at 10pt is well over 40pt wide.
		if one.X < text.X+40 || two.X <= one.X+5 || one.Y != text.Y || two.Y != text.Y {
			t.Errorf("%s: text %v, notes %v and %v overlap", display, text, one, two)
		}
	}
}
