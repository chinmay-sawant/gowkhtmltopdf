package layout

import (
	"strings"
	"testing"
)

func TestAutoHyphenateSplitsLongWords(t *testing.T) {
	t.Parallel()

	style := &ResolvedStyle{Hyphens: "auto"}

	got := autoHyphenate("extraordinary", style)
	if strings.ReplaceAll(got, softHyphen, "") != "extraordinary" || strings.Count(got, softHyphen) < 3 {
		t.Fatalf("extraordinary split as %q", strings.ReplaceAll(got, softHyphen, "-"))
	}

	if short := autoHyphenate("cat", style); short != "cat" {
		t.Fatalf("short word changed: %q", short)
	}

	if manual := autoHyphenate("extraordinary", &ResolvedStyle{Hyphens: "manual"}); manual != "extraordinary" {
		t.Fatalf("manual hyphens must not insert breaks: %q", manual)
	}

	if kept := autoHyphenate("ex"+softHyphen+"tra", style); kept != "ex"+softHyphen+"tra" {
		t.Fatalf("authored soft hyphen must be kept: %q", kept)
	}
}
