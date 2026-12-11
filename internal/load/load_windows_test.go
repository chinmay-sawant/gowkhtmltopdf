//go:build windows

package load_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIssue88WindowsLocalInputWithAllowLocalFiles(t *testing.T) {
	const html = "<!doctype html><html><body>invoice</body></html>"
	dir := t.TempDir()
	input := filepath.Join(dir, "invoice.html")
	if err := os.WriteFile(input, []byte(html), 0o600); err != nil {
		t.Fatal(err)
	}

	loader := mustLoader(t)
	loader.EnableLocalFileAccess = true
	pageLoad := defaultLP()
	pageLoad.BlockLocalFileAccess = false

	tests := []struct {
		name      string
		input     string
		changeDir bool
	}{
		{name: "relative", input: "invoice.html", changeDir: true},
		{name: "absolute", input: input},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.changeDir {
				t.Chdir(dir)
			}

			resource, err := loader.Load(t.Context(), testCase.input, pageLoad)
			if err != nil {
				t.Fatalf("load local input %q with local access enabled: %v", testCase.input, err)
			}
			if string(resource.Body) != html {
				t.Fatalf("loaded body = %q, want %q", resource.Body, html)
			}
			if !strings.HasPrefix(resource.URL, "file:///") {
				t.Errorf("resource URL = %q, want an empty file host", resource.URL)
			}
			if !strings.HasPrefix(resource.Base, "file:///") {
				t.Errorf("resource base = %q, want an empty file host", resource.Base)
			}
		})
	}
}
