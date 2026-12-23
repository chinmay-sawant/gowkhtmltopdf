package convert

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

func semanticText(t *testing.T, raw []byte) string {
	t.Helper()

	doc, err := pdf.ParseSemantic(raw)
	if err != nil {
		t.Fatal(err)
	}

	return doc.DocumentText()
}

// Text under blur() or drop-shadow() is painted as a picture, with the same
// words written invisibly over it so they can still be selected and searched.
func TestPrintFilteredTextStaysSelectable(t *testing.T) {
	t.Parallel()

	for _, filter := range []string{"blur(2px)", "drop-shadow(4px 4px 1px black)"} {
		t.Run(filter, func(t *testing.T) {
			t.Parallel()

			for _, box := range []string{"background:#eee;", ""} {
				raw, ops := compositingPDF(t, "div{"+box+"filter:"+filter+"}",
					"<p>before</p><div>hidden words</div><p>after</p>")

				text := semanticText(t, raw)
				for _, want := range []string{"before", "hidden words", "after"} {
					if strings.Count(text, want) != 1 {
						t.Errorf("box %q: text = %q, want %q once", box, text, want)
					}
				}

				if len(ops.Images) != 1 || !strings.Contains(string(raw), "3 Tr") {
					t.Errorf("box %q: images = %v, want one picture under invisible text", box, ops.Images)
				}
			}
		})
	}
}

// Under a 3D transform the background is a projected outline, not a rectangle,
// and the text leans with the plane while staying text.
func TestPrintPerspectiveTextAndFills(t *testing.T) {
	t.Parallel()

	raw, ops := compositingPDF(t,
		".stage{perspective:300px;width:220px}"+
			".plane{width:180px;height:110px;transform:rotateY(45deg);background:#fd8}",
		`<div class="stage"><div class="plane">leaning words</div></div>`)

	// The plane is 110px (82.5pt) tall; leaning towards the viewer makes its
	// near edge taller than that.
	if len(ops.Fills) != 1 || ops.Fills[0].H < 90 {
		t.Errorf("fills = %v, want the projected outline", ops.Fills)
	}

	if text := semanticText(t, raw); !strings.Contains(text, "leaning words") {
		t.Errorf("text = %q", text)
	}

	leaning := false

	for _, match := range regexp.MustCompile(`(?m)^\S+ (\S+) \S+ \S+ \S+ \S+ cm$`).FindAllStringSubmatch(string(raw), -1) {
		if shear, err := strconv.ParseFloat(match[1], 64); err == nil && shear != 0 {
			leaning = true
		}
	}

	if !leaning {
		t.Error("no sheared transform for the text")
	}
}
