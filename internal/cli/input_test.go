package cli

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestParseStdinInput(t *testing.T) {
	t.Parallel()

	cmd, err := Parse([]string{"-o", "-", "--cover", "cover.html", "--toc", "-"}, ModePDF)
	if err != nil {
		t.Fatal(err)
	}

	if cmd.Output != "-" || cmd.Stdin != nil {
		t.Fatalf("output = %q, stdin = %v", cmd.Output, cmd.Stdin)
	}

	if err := cmd.ResolveStdin(t.Context(), 64); !errors.Is(err, ErrNoStdin) {
		t.Fatalf("nil Stdin error = %v, want ErrNoStdin", err)
	}

	cmd.Stdin = strings.NewReader("<p>hi</p>")
	if err := cmd.ResolveStdin(t.Context(), 64); err != nil {
		t.Fatal(err)
	}

	body := cmd.Objects[2].Load
	if string(body.InlineHTML) != "<p>hi</p>" || body.InlineBase != "" || body.NamedInputs != nil {
		t.Fatalf("stdin object load = %+v", body)
	}

	if !slices.Equal(cmd.Objects[0].Load.NamedInputs, []string{"cover.html"}) {
		t.Fatalf("cover grant = %q", cmd.Objects[0].Load.NamedInputs)
	}
}

func TestParseStdinTwiceFails(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"-o", "x.pdf", "-", "-"},
		{"-o", "x.pdf", "--cover", "-", "-"},
	} {
		if _, err := Parse(args, ModePDF); !errors.Is(err, ErrDuplicateStdin) {
			t.Errorf("Parse(%v) = %v, want ErrDuplicateStdin", args, err)
		}
	}
}

func TestResolveStdinLimits(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		input string
		want  error
	}{
		{"", ErrEmptyStdin},
		{"12345", ErrStdinTooLarge},
		{"1234", nil},
	} {
		cmd, err := Parse([]string{"-o", "x.pdf", "-"}, ModePDF)
		if err != nil {
			t.Fatal(err)
		}

		cmd.Stdin = strings.NewReader(testCase.input)
		if err := cmd.ResolveStdin(t.Context(), 4); !errors.Is(err, testCase.want) {
			t.Errorf("ResolveStdin(%q) = %v, want %v", testCase.input, err, testCase.want)
		}
	}
}

func TestResolveStdinHonoursCancel(t *testing.T) {
	t.Parallel()

	cmd, err := Parse([]string{"-o", "x.pdf", "-"}, ModePDF)
	if err != nil {
		t.Fatal(err)
	}

	reader, writer := io.Pipe()
	defer writer.Close()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	cmd.Stdin = reader
	if err := cmd.ResolveStdin(ctx, 4); !errors.Is(err, context.Canceled) {
		t.Fatalf("ResolveStdin = %v, want context.Canceled", err)
	}
}

func TestParseNamedInputGrant(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		args []string
		want string
	}{
		{[]string{"page.html"}, "page.html"},
		{[]string{"--url", "page.html"}, ""},
		{[]string{"--header-html", "h.html", "--footer-html", "f.html", "page.html"}, "page.html h.html f.html"},
		{[]string{"--header-html", "h.html", "--no-allow-local-files", "page.html"}, ""},
		{[]string{"--html", "<p></p>"}, ""},
		{[]string{"--no-allow-local-files", "page.html"}, ""},
		{[]string{"page.html", "--allow-local-files=false"}, ""},
		{[]string{"--no-allow-local-files", "--allow-local-files", "page.html"}, "page.html"},
	} {
		cmd, err := Parse(append([]string{"-o", "x.pdf"}, testCase.args...), ModePDF)
		if err != nil {
			t.Fatal(err)
		}

		if got := strings.Join(cmd.Objects[0].Load.NamedInputs, " "); got != testCase.want {
			t.Errorf("%v: NamedInputs = %q, want %q", testCase.args, got, testCase.want)
		}
	}
}
