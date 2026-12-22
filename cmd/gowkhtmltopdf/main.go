// Command gowkhtmltopdf converts HTML to PDF.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/app"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/cli"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(argv []string) int {
	cmd, err := cli.Parse(argv, cli.ModePDF)
	if err != nil {
		switch {
		case errors.Is(err, cli.ErrHelp), errors.Is(err, cli.ErrExtHelp):
			cli.PrintHelp(os.Stdout, cli.ModePDF)

			return cli.ExitOK
		case errors.Is(err, cli.ErrVersion):
			cli.PrintVersion(os.Stdout)

			return cli.ExitOK
		case errors.Is(err, cli.ErrLicense):
			cli.PrintLicense(os.Stdout)

			return cli.ExitOK
		case errors.Is(err, cli.ErrMissingOutput):
			fmt.Fprintln(os.Stderr, "gowkhtmltopdf: no output file specified (use '-' for stdout)")

			return cli.ExitError
		}

		fmt.Fprintf(os.Stderr, "gowkhtmltopdf: %v\n", err)

		return cli.ExitError
	}

	// Sole dump home for --dump-default-toc-xsl: Global.DumpDefaultTOCXSL
	// (CLI appliers write Global now). --dump-outline is convert's job.
	if cmd.Global.DumpDefaultTOCXSL {
		fmt.Fprint(os.Stdout, app.DefaultTOCXSL())

		return cli.ExitOK
	}

	// --quiet suppresses progress/info/warning output but never errors, which
	// are always printed to stderr below.
	logw := io.Writer(os.Stderr)
	if cmd.Global.Quiet {
		logw = io.Discard
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	outline := io.Writer(nil)
	if cmd.Global.DumpOutline {
		outline = os.Stdout
	}

	cmd.Stdin = os.Stdin

	runErr := app.RunPDF(ctx, cmd, logw, nil, outline)
	if runErr != nil {
		fmt.Fprintf(os.Stderr, "gowkhtmltopdf: %v\n", runErr)

		return cli.ExitCode(runErr)
	}

	return cli.ExitOK
}
