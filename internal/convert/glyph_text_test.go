package convert

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// A localized glyph that the face only encodes at a private-use code must still
// copy and search as the authored character.
func TestLocalizedGlyphMapsToAuthoredRune(t *testing.T) {
	t.Parallel()

	cmd, _ := newCommand(t, `<!DOCTYPE html><html><body>`+
		`<p style="font-family:'DejaVu Sans';font-language-override:'SRB'">б</p></body></html>`,
		filepath.Join(t.TempDir(), "out.pdf"))
	cmd.Global.UseCompression = false

	data := runPDF(t, cmd)

	if !bytes.Contains(data, []byte("<F6C5> <0431>")) {
		t.Fatal("ToUnicode does not map the localized glyph U+F6C5 to U+0431")
	}
}

// Characters that no font covers are written as '?' and reported once.
func TestUncoveredCharactersWarnOnce(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		body string
		want int
	}{
		"uncovered": {body: "<p>a \U0010FFFD b \U0010FFFC</p><p>\U0010FFFD</p>", want: 1},
		"covered":   {body: "<p>plain text? б</p>", want: 0},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cmd, _ := newCommand(t, "<!DOCTYPE html><html><body>"+tc.body+"</body></html>",
				filepath.Join(t.TempDir(), "out.pdf"))

			var log strings.Builder

			runPDFWithLog(t, cmd, &log)

			if got := strings.Count(log.String(), "no glyph"); got != tc.want {
				t.Fatalf("got %d missing-glyph warnings, want %d; log:\n%s", got, tc.want, log.String())
			}

			if tc.want == 1 && !strings.Contains(log.String(), "warning: 2 characters have no glyph") {
				t.Fatalf("warning does not count the distinct characters; log:\n%s", log.String())
			}
		})
	}
}
