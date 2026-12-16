package convert

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// TestPropertyDemoBookmarkOutline checks the bookmark demo rows in prop-005:
// the visible heading differs from the outline label, level 2 nests under its
// level 1 parent, and bookmark-state:closed writes a negative /Count on the
// parent with its child still present.
func TestPropertyDemoBookmarkOutline(t *testing.T) {
	t.Parallel()

	source, err := os.ReadFile(filepath.Join("..", "..", "testdata", "properties", "html", "prop-005.html"))
	if err != nil {
		t.Fatal(err)
	}

	req, _ := newCommand(t, string(source), "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	data := runPDF(t, req)
	for _, needle := range []string{
		"/Title (Chapter One)",
		"/Title (Chapter Two)",
		"/Title (Section 2.1)",
		"/Title (Chapter Three)",
		"/Title (Section 3.1)",
		"/Count -1",
	} {
		if !bytes.Contains(data, []byte(needle)) {
			t.Errorf("PDF outline missing %q", needle)
		}
	}

	if bytes.Contains(data, []byte("/Title (Visible heading)")) {
		t.Error("bookmark-label leaked into the PDF outline title")
	}

	ops, err := pdf.ParsePageOps(data)
	if err != nil {
		t.Fatal(err)
	}

	texts := make([]string, 0, len(ops.Texts))
	for _, run := range ops.Texts {
		texts = append(texts, run.Text)
	}

	if !strings.Contains(strings.Join(texts, " "), "Visible heading") {
		t.Errorf("painted heading text missing: %v", texts)
	}
}

// TestPropertyDemoLinkParameters checks prop-029 row 365 end to end: the
// anchor keeps its fragment href through layout into a PDF GoTo annotation,
// the rendered text carries the canonical parameter label, and the source
// declaration uses the valid param(--payment: paid) form.
func TestPropertyDemoLinkParameters(t *testing.T) {
	t.Parallel()

	source, err := os.ReadFile(filepath.Join("..", "..", "testdata", "properties", "html", "prop-029.html"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(source), `href="#payment"`) ||
		!strings.Contains(string(source), `link-parameters:param(--payment:paid);`) {
		t.Fatal("prop-029 row 365 is missing the #payment anchor or valid param() declaration")
	}

	req, _ := newCommand(t, string(source), "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	data := runPDF(t, req)

	doc, err := pdf.ParseSemantic(data)
	if err != nil {
		t.Fatal(err)
	}

	if doc.PageCount() != 1 {
		t.Fatalf("prop-029 pages = %d, want 1", doc.PageCount())
	}

	if !doc.HasInternalDest() {
		t.Error("prop-029 PDF is missing the #payment GoTo link annotation")
	}

	text := doc.DocumentText()
	if !strings.Contains(text, "Payment link") || !strings.Contains(text, "param(--payment: paid)") {
		t.Errorf("prop-029 link-parameter text missing: %q", text)
	}
}
