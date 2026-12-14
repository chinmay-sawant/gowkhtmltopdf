package convert

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestImportStylesheet(t *testing.T) {
	t.Parallel()

	htmlDoc := `<html><head><link rel="stylesheet" href="a.css"></head>` +
		`<body><p class="from-a from-b">x</p></body></html>`

	cmd, dir := newCommand(t, htmlDoc, filepath.Join(t.TempDir(), "out.pdf"))
	cmd.Global.UseCompression = false

	writeImportCSS(t, dir, "a.css", `@import url("b.css");
.from-a { color: #ff0000 }`)
	writeImportCSS(t, dir, "b.css", `.from-b { background-color: #0000ff }`)

	data := runPDF(t, cmd)
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatal("output is not a PDF")
	}

	// Both a.css (red text) and imported b.css (blue background) must apply.
	if !bytes.Contains(data, []byte("1 0 0 rg")) {
		t.Fatal("expected red fill from a.css")
	}

	if !bytes.Contains(data, []byte("0 0 1 rg")) {
		t.Fatal("expected blue fill from imported b.css")
	}
}

func writeImportCSS(t *testing.T, dir, name, body string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}
