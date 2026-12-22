package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

// stdinToken is the page or cover argument that means "read HTML from stdin".
const stdinToken = "-"

var (
	// ErrDuplicateStdin reports more than one "-" input; stdin reads once.
	ErrDuplicateStdin = errors.New("stdin input '-' may be specified only once")
	// ErrNoStdin reports a "-" input on a command with no Stdin reader.
	ErrNoStdin = errors.New("stdin input '-' requested but no stdin is available")
	// ErrEmptyStdin reports a "-" input that produced no bytes.
	ErrEmptyStdin = errors.New("stdin input is empty")
	// ErrStdinTooLarge reports stdin over the document body cap.
	ErrStdinTooLarge = errors.New("stdin input exceeds the size limit")
)

func checkSingleStdin(coverSet bool, cover string, pages []string) error {
	count := 0
	if coverSet && cover == stdinToken {
		count++
	}

	for _, page := range pages {
		if page == stdinToken {
			count++
		}
	}

	if count > 1 {
		return ErrDuplicateStdin
	}

	return nil
}

// nameInput handles a page or cover argument the user typed: "-" marks the
// object for stdin (which has no base URL and gets no file grant), anything
// else may be read if it is a local file, unless local access was refused.
func (c *Command) nameInput(obj *settings.PdfObject, index int) {
	if obj.Page == stdinToken {
		c.stdinWanted = true
		c.stdinObject = index

		return
	}

	if !c.localDenied {
		obj.Load.NamedInputs = []string{obj.Page}
	}
}

// nameHeaderFooterFiles grants each object the header and footer HTML files
// given on the command line, unless local access was refused.
func (c *Command) nameHeaderFooterFiles() {
	if c.localDenied {
		return
	}

	for i := range c.Objects {
		obj := &c.Objects[i]
		for _, url := range []string{obj.HeaderFor(c.Global).HTMLURL, obj.FooterFor(c.Global).HTMLURL} {
			if url != "" {
				obj.Load.NamedInputs = append(obj.Load.NamedInputs, url)
			}
		}
	}
}

// ResolveStdin reads the "-" input, if any, into its object as inline HTML.
// At most maxBytes are accepted. It does nothing when no input asked for stdin.
func (c *Command) ResolveStdin(ctx context.Context, maxBytes int64) error {
	if !c.stdinWanted {
		return nil
	}

	if c.Stdin == nil {
		return ErrNoStdin
	}

	body, err := readStdin(ctx, c.Stdin, maxBytes)
	if err != nil {
		return err
	}

	c.Objects[c.stdinObject].Load.InlineHTML = body
	c.stdinWanted = false

	return nil
}

func readStdin(ctx context.Context, src io.Reader, maxBytes int64) ([]byte, error) {
	type result struct {
		body []byte
		err  error
	}

	done := make(chan result, 1)

	// A blocked read ignores ctx, and the mains trap SIGINT, so wait on both.
	// On cancel the goroutine is abandoned; the process is about to exit.
	go func() {
		// One probe byte tells "at the limit" from "over it".
		body, err := io.ReadAll(io.LimitReader(src, maxBytes+1))
		done <- result{body: body, err: err}
	}()

	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("read stdin: %w", ctx.Err())
	case got := <-done:
		switch {
		case got.err != nil:
			return nil, fmt.Errorf("read stdin: %w", got.err)
		case len(got.body) == 0:
			return nil, ErrEmptyStdin
		case int64(len(got.body)) > maxBytes:
			return nil, fmt.Errorf("%w of %d bytes", ErrStdinTooLarge, maxBytes)
		}

		return got.body, nil
	}
}
