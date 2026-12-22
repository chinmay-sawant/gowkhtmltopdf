package convert

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

func readWOFF2Fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "woff2-cff", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	return data
}

// CFF-flavored WOFF2 embeds as a TrueType subset, from a local file and from
// the network.
func TestFontFaceWOFF2CFFAndNetwork(t *testing.T) {
	t.Parallel()

	cff := readWOFF2Fixture(t, "blinkless-fixture-cff.woff2")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad.woff2" {
			_, _ = w.Write(cff[:100])

			return
		}

		_, _ = w.Write(cff)
	}))
	t.Cleanup(server.Close)

	for name, tc := range map[string]struct {
		src    string
		embeds bool
	}{
		"local cff":   {"Custom.woff2", true},
		"network cff": {server.URL + "/face.woff2", true},
		"network bad": {server.URL + "/bad.woff2", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cmd, dir := newCommand(t, fontFaceHTML(tc.src), filepath.Join(t.TempDir(), "out.pdf"))
			if err := os.WriteFile(filepath.Join(dir, "Custom.woff2"), cff, 0o600); err != nil {
				t.Fatalf("write woff2: %v", err)
			}

			var log bytes.Buffer

			data := runPDFWithLog(t, cmd, &log)

			if got := bytes.Contains(data, []byte("/BaseFont /Custom")); got != tc.embeds {
				t.Errorf("embeds Custom = %v, want %v; log=%q", got, tc.embeds, log.String())
			}

			if !bytes.Contains(data, []byte("/FontFile2")) {
				t.Error("expected a TrueType font program")
			}
		})
	}
}

// --font-path indexes WOFF2 files for the layout engine and for the writer's
// own registry (headers, footers, images).
func TestFontPathWOFF2(t *testing.T) {
	t.Parallel()

	fontDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(fontDir, "face.woff2"),
		readWOFF2Fixture(t, "blinkless-fixture-cff.woff2"), 0o600); err != nil {
		t.Fatal(err)
	}

	if pdf.ScanFontDirs([]string{fontDir}).Lookup([]string{"Blinkless CFF"}, 400, false) == nil {
		t.Error("writer registry did not index the WOFF2 face")
	}

	html := `<html><body style="font-family:'Blinkless CFF'"><p>Hello CustomFace</p></body></html>`
	cmd, _ := newCommand(t, html, filepath.Join(t.TempDir(), "out.pdf"))
	cmd.Global.FontPaths = []string{fontDir}

	var log bytes.Buffer

	data := runPDFWithLog(t, cmd, &log)

	// --font-path faces are named after their file, like .ttf ones.
	if !bytes.Contains(data, []byte("/BaseFont /face")) {
		t.Errorf("expected /BaseFont /face from --font-path; log=%q", log.String())
	}
}
