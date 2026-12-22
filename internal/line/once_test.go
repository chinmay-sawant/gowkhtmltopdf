package line

import (
	"io"
	"strings"
	"testing"
)

func TestOnceWarnings(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	log := OnceWarnings(&out)

	for range 3 {
		Emit(log, Warn, "font %q missing", "x")
		Emit(log, Info, "Done")
	}

	Emit(log, Warn, "font %q missing", "y")

	want := "warning: font \"x\" missing\ninfo: Done\ninfo: Done\ninfo: Done\nwarning: font \"y\" missing\n"
	if out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}

	if OnceWarnings(nil) != nil || OnceWarnings(io.Discard) != io.Discard {
		t.Error("nil and io.Discard must pass through")
	}
}
