package convert

import (
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

func TestConvertBodyRunsThroughBlinklessPipeline(t *testing.T) {
	t.Parallel()

	source := `<!DOCTYPE html><html><head><style>
		@page { size: 300pt 300pt; margin: 20pt; }
		body { margin: 0; font-size: 12pt; }
		.card { height: 60pt; border: 3px solid #1f4b99; border-block-clip: 20pt 12pt; background: #dbeafe; }
		.next { page-break-before: always; }
	</style></head><body>
		<div class="card"><p>Unified Page One</p></div>
		<div class="next"><p>Unified Page Two</p></div>
	</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	raw := runPDF(t, req)

	sem, err := pdf.ParseSemantic(raw)
	if err != nil {
		t.Fatalf("ParseSemantic: %v", err)
	}

	if len(sem.Pages) != 2 {
		t.Fatalf("page count = %d, want 2", len(sem.Pages))
	}

	if !strings.Contains(sem.Pages[0].Text, "Unified Page One") {
		t.Errorf("page 1 text = %q, want %q", sem.Pages[0].Text, "Unified Page One")
	}

	if !strings.Contains(sem.Pages[1].Text, "Unified Page Two") {
		t.Errorf("page 2 text = %q, want %q", sem.Pages[1].Text, "Unified Page Two")
	}
}
