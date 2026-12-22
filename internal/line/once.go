package line

import (
	"bytes"
	"fmt"
	"io"
	"sync"
)

// maxRememberedWarnings bounds the memory of OnceWarnings. Warnings beyond it
// pass through unfiltered.
const maxRememberedWarnings = 1024

type onceWriter struct {
	mu      sync.Mutex
	dst     io.Writer
	partial []byte
	seen    map[string]struct{}
}

// OnceWarnings returns a writer that forwards whole lines to dst and drops a
// warning line it has already forwarded. It is safe for concurrent use. A nil
// dst or io.Discard is returned unchanged.
func OnceWarnings(dst io.Writer) io.Writer {
	if dst == nil || dst == io.Discard {
		return dst
	}

	return &onceWriter{dst: dst, seen: map[string]struct{}{}} //nolint:exhaustruct // zero mutex, empty buffer
}

func (w *onceWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.partial = append(w.partial, data...)

	for {
		end := bytes.IndexByte(w.partial, '\n')
		if end < 0 {
			return len(data), nil
		}

		text := string(w.partial[:end+1])
		w.partial = w.partial[end+1:]

		if SeverityOf(text) == Warn {
			if _, dup := w.seen[text]; dup {
				continue
			}

			if len(w.seen) < maxRememberedWarnings {
				w.seen[text] = struct{}{}
			}
		}

		if _, err := io.WriteString(w.dst, text); err != nil {
			return len(data), fmt.Errorf("write log: %w", err)
		}
	}
}
