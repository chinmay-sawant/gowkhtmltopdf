package css

import (
	"os"
	"regexp"
	"testing"

	blinkless "github.com/chinmay-sawant/blinkless/css"
)

// Parsing a declaration does not establish layout or paint support.
func TestBlinklessMatrixDeclarationSyntax(t *testing.T) {
	t.Parallel()

	matrix, err := os.ReadFile("../../documentation/blinkless-matrix.md")
	if err != nil {
		t.Fatal(err)
	}

	names := regexp.MustCompile("(?m)^\\| `([-a-z0-9]+)` \\|").FindAllSubmatch(matrix, -1)

	if len(names) != 785 {
		t.Fatalf("got %d property rows, want 785", len(names))
	}

	for _, name := range names {
		source := "p { " + string(name[1]) + ": initial }"
		if _, err := blinkless.Parse(source); err != nil {
			t.Errorf("Blinkless parsing %q: %v", source, err)
		}

		if _, err := Parse(source); err != nil {
			t.Errorf("PDF engine parsing %q: %v", source, err)
		}
	}
}
