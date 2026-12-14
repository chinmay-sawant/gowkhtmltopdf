package convert

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/convert/render"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

func TestRunRequiresExplicitOutputSink(t *testing.T) {
	t.Parallel()

	req := &Request{Global: settings.DefaultPdfGlobal()}

	err := Run(t.Context(), req, io.Discard, nil)
	if !errors.Is(err, ErrMissingOutput) {
		t.Fatalf("Run error = %v, want %v", err, ErrMissingOutput)
	}
}

func TestRunValidatesRenderableObjectsBeforeContext(t *testing.T) {
	t.Parallel()

	req := &Request{
		Global: settings.DefaultPdfGlobal(),
		Output: &bytes.Buffer{},
	}

	err := Run(t.Context(), req, io.Discard, nil)
	if !errors.Is(err, ErrNoRenderableObjects) {
		t.Fatalf("Run error = %v, want errors.Is(..., %v)", err, ErrNoRenderableObjects)
	}
}

func TestRunRequiresDedicatedOutlineSink(t *testing.T) {
	t.Parallel()

	global := settings.DefaultPdfGlobal()
	global.DumpOutline = true
	req := &Request{Global: global, Output: &bytes.Buffer{}}

	err := Run(t.Context(), req, io.Discard, nil)
	if !errors.Is(err, ErrMissingOutlineOutput) {
		t.Fatalf("Run error = %v, want %v", err, ErrMissingOutlineOutput)
	}
}

func TestMaterializeCopiesStopsBeforeWorkWhenCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := materializeCopies(ctx, nil, []render.Range{{Start: 0, Count: 1}}, 2)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("materializeCopies error = %v, want context.Canceled", err)
	}
}

type failingWriter struct{}

var errSinkFailed = errors.New("sink failed")

func (failingWriter) Write([]byte) (int, error) {
	return 0, errSinkFailed
}

func TestRunPropagatesDocumentWriterError(t *testing.T) {
	t.Parallel()

	req := NewPDFRequest(
		settings.DefaultPdfGlobal(),
		[]settings.PdfObject{{
			Page: "inline:<html><body><p>writer failure</p></body></html>",
		}},
		failingWriter{},
		&bytes.Buffer{},
	)

	err := Run(t.Context(), req, io.Discard, nil)
	if err == nil || !strings.Contains(err.Error(), "write output") {
		t.Fatalf("Run error = %v, want wrapped output-sink error", err)
	}
}

func TestModeSpecificRequestConstructors(t *testing.T) {
	t.Parallel()

	global := settings.DefaultPdfGlobal()
	objects := []settings.PdfObject{{
		Page: "inline:<html><body>test</body></html>",
	}}

	pdfReq := NewPDFRequest(global, objects, &bytes.Buffer{}, &bytes.Buffer{})
	if err := pdfReq.Validate(); err != nil {
		t.Fatalf("PDF request validation: %v", err)
	}

	var out bytes.Buffer

	req := &Request{
		Global:  global,
		Objects: objects,
		Output:  &out,
	}

	if err := Run(t.Context(), req, io.Discard, nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
}
