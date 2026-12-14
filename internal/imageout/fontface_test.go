package imageout

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/cli"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

func copyTestdataTTF(t *testing.T, dir string) {
	t.Helper()

	src := filepath.Join("..", "pdf", "assets", "LiberationSans-Regular.ttf")

	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read testdata font: %v", err)
	}

	dst := filepath.Join(dir, "Custom.ttf")
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		t.Fatalf("write Custom.ttf: %v", err)
	}
}

func fontFaceHTML(srcURL string) string {
	return `<!doctype html><html><head><style>
@font-face {
  font-family: "Custom";
  src: url("` + srcURL + `");
}
body { font-family: "Custom"; font-size: 16px; }
</style></head><body><p>Hello Custom</p></body></html>`
}

// TestFontFaceLocalUsesCustom proves ACL-allowed local @font-face renders a
// valid PNG through the unified Blinkless imageout pipeline.
func TestFontFaceLocalUsesCustom(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	copyTestdataTTF(t, dir)

	htmlPath := filepath.Join(dir, "input.html")
	if err := os.WriteFile(htmlPath, []byte(fontFaceHTML("Custom.ttf")), 0o600); err != nil {
		t.Fatalf("write html: %v", err)
	}

	pngOut := filepath.Join(dir, "out.png")
	cmd := runCommand(t, "--width", "200", "--format", "png", "-o", pngOut, htmlPath)

	var log bytes.Buffer

	var out bytes.Buffer

	req := NewRequest(cmd.Global, cmd.Image, cmd.Objects, &out)
	if err := RunRequest(t.Context(), req, &log); err != nil {
		t.Fatalf("RunRequest: %v\nlog: %s", err, log.String())
	}

	if _, err := png.Decode(bytes.NewReader(out.Bytes())); err != nil {
		t.Fatalf("decode png: %v", err)
	}
}

// TestFontFaceACLDeny ensures a denied @font-face src logs a warning and falls
// back cleanly without panic.
func TestFontFaceACLDeny(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	pageDir := filepath.Join(root, "page")
	fontDir := filepath.Join(root, "fonts")

	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(fontDir, 0o755); err != nil {
		t.Fatal(err)
	}

	copyTestdataTTF(t, fontDir)

	htmlPath := filepath.Join(pageDir, "input.html")
	if err := os.WriteFile(htmlPath, []byte(fontFaceHTML("../fonts/Custom.ttf")), 0o600); err != nil {
		t.Fatalf("write html: %v", err)
	}

	pngOut := filepath.Join(t.TempDir(), "out.png")
	cmd := &cli.Command{
		Global: settings.DefaultPdfGlobal(),
		Image:  settings.DefaultImageGlobal(),
		Objects: []settings.PdfObject{
			{Page: htmlPath, Load: settings.DefaultLoadPage()},
		},
		Output: pngOut,
	}
	cmd.Global.Load.EnableLocalFileAccess = false
	cmd.Global.Load.Allow = []string{pageDir}
	cmd.Image.Width = 200
	cmd.Image.Format = "png"

	var log bytes.Buffer

	var out bytes.Buffer

	req := NewRequest(cmd.Global, cmd.Image, cmd.Objects, &out)
	if err := RunRequest(t.Context(), req, &log); err != nil {
		t.Fatalf("RunRequest: %v\nlog: %s", err, log.String())
	}

	warn := log.String()
	if !strings.Contains(warn, "warning:") || !strings.Contains(warn, "Custom.ttf") {
		t.Errorf("expected @font-face ACL warning; log=%q", warn)
	}

	if _, err := png.Decode(bytes.NewReader(out.Bytes())); err != nil {
		t.Fatalf("decode png: %v", err)
	}
}
