package pdf

import (
	"strings"
	"testing"
)

// TestTypedBulletAndQuotesKeepTheirCharacter covers U+2022 and curly quotes,
// which WinAnsi has: they must not come out as a middle dot or ASCII quotes.
func TestTypedBulletAndQuotesKeepTheirCharacter(t *testing.T) {
	t.Parallel()

	const text = "a \u2022 \u2018b\u2019 \u201Cc\u201D"

	face, err := DefaultFont()
	if err != nil {
		t.Fatalf("DefaultFont: %v", err)
	}

	for _, embedded := range []bool{true, false} {
		doc := NewDocument()
		page := doc.AddPage(200, 200)
		content := page.Content()

		if embedded {
			content.UseEmbeddedFont("F1", face)
		}

		content.BeginText()
		content.SetFont("F1", 12)
		content.TextAt(10, 100)
		content.TextShow(text)
		content.EndText()

		if !embedded {
			want := "(a \\225 \\221b\\222 \\223c\\224) Tj"
			if got := content.buf.String(); !strings.Contains(got, want) {
				t.Errorf("unembedded stream = %q, want %q", got, want)
			}

			continue
		}

		got := content.buf.String()
		for _, code := range []string{"2022", "2018", "2019", "201C", "201D"} {
			if !strings.Contains(got, code) {
				t.Errorf("embedded stream lacks Type0 code %s: %q", code, got)
			}
		}
	}
}
