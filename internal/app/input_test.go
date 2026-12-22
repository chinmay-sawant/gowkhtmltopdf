package app

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/cli"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/load"
)

func runCLI(t *testing.T, mode cli.Mode, stdin string, args ...string) error {
	t.Helper()

	cmd, err := cli.Parse(args, mode)
	if err != nil {
		t.Fatal(err)
	}

	cmd.Stdin = strings.NewReader(stdin)

	if mode == cli.ModeImage {
		return RunImage(t.Context(), cmd, io.Discard)
	}

	return RunPDF(t.Context(), cmd, io.Discard, nil, nil)
}

func TestRunStdinAndNamedInput(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	page := filepath.Join(dir, "page.html")

	if err := os.WriteFile(page, []byte("<p>named</p>"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, testCase := range []struct {
		mode cli.Mode
		out  string
	}{{cli.ModePDF, "out.pdf"}, {cli.ModeImage, "out.png"}} {
		out := filepath.Join(dir, testCase.out)

		if err := runCLI(t, testCase.mode, "<p>piped</p>", "-o", out, "-"); err != nil {
			t.Fatalf("stdin: %v", err)
		}

		if err := runCLI(t, testCase.mode, "", "-o", out, page); err != nil {
			t.Fatalf("named file: %v", err)
		}

		err := runCLI(t, testCase.mode, "", "-o", out, "--no-allow-local-files", page)
		if !errors.Is(err, load.ErrAccessDenied) {
			t.Fatalf("disabled access = %v, want ErrAccessDenied", err)
		}
	}
}

func TestRunEmptyStdinKeepsExistingOutput(t *testing.T) {
	t.Parallel()

	out := filepath.Join(t.TempDir(), "out.pdf")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := runCLI(t, cli.ModePDF, "", "-o", out, "-"); !errors.Is(err, cli.ErrEmptyStdin) {
		t.Fatalf("err = %v, want ErrEmptyStdin", err)
	}

	if got, err := os.ReadFile(out); err != nil || string(got) != "keep" {
		t.Fatalf("output = %q, %v", got, err)
	}
}

// TestRunNamedHeaderHTML covers --header-html on a stdin page: the typed file
// is loaded (not replaced by the stdin body), and refusing local access
// blocks it.
func TestRunNamedHeaderHTML(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	header := filepath.Join(dir, "header.html")

	if err := os.WriteFile(header, []byte("<p>head</p>"), 0o600); err != nil {
		t.Fatal(err)
	}

	args := []string{"-o", filepath.Join(dir, "out.pdf"), "--header-html", header, "-"}

	if err := runCLI(t, cli.ModePDF, "<h1>body</h1>", args...); err != nil {
		t.Fatalf("named header: %v", err)
	}

	err := runCLI(t, cli.ModePDF, "<h1>body</h1>", append([]string{"--no-allow-local-files"}, args...)...)
	if !errors.Is(err, load.ErrAccessDenied) {
		t.Fatalf("disabled access = %v, want ErrAccessDenied", err)
	}
}
