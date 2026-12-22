package convert

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/convert/render"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/line"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/outline"
)

// pdfPipeline adapts the PDF-specific private state to render.Pipeline. The
// render package controls lifecycle ordering; this adapter owns PDF details
// such as TOC assembly, page copies, links, and header/footer placement.
type pdfPipeline struct {
	run *runContext
}

// Compile-time check: pdfPipeline satisfies the render lifecycle seam.
var _ render.Pipeline = (*pdfPipeline)(nil)

func (p *pdfPipeline) RenderObjects(ctx context.Context) error {
	tocs, bodies, err := renderObjects(ctx, p.run, p.run.req.Objects, p.run.report)
	if err != nil {
		return err
	}

	p.run.tocs = tocs
	p.run.bodies = bodies
	p.run.headings = flatHeadings(bodies)

	return nil
}

func (p *pdfPipeline) Assemble(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("assemble: %w", err)
	}

	p.run.exclude = parseExcludeSelectors(p.run.req.Global.ExcludeFromOutline, p.run.log)

	if err := p.assembleTOC(ctx); err != nil {
		return err
	}

	if err := p.assembleOutline(ctx); err != nil {
		return err
	}

	if err := p.buildPagePlan(); err != nil {
		return err
	}

	if err := p.assembleLinks(ctx); err != nil {
		return err
	}

	if err := p.assembleDocument(ctx); err != nil {
		return err
	}

	if err := p.assembleCopies(ctx); err != nil {
		return err
	}

	return p.assembleHeadersFooters(ctx)
}

func (p *pdfPipeline) assembleTOC(ctx context.Context) error {
	run := p.run
	if len(run.tocs) == 0 {
		return nil
	}

	run.report("Building table of contents", percent(len(run.req.Objects), len(run.req.Objects)+1))

	tocOpts := outline.Options{ //nolint:exhaustruct // intentional zero-value fields
		Exclude: run.exclude,
	}

	tocTree, err := outline.BuildTreeBy(run.headings, tocOpts, outline.DocumentPage)

	if err != nil {
		return fmt.Errorf("toc tree: %w", err)
	}

	tocTotal, err := renderTOCObjects(ctx, run.font, run.doc, run.req, run.tocs, tocTree.Flatten(), run.log)
	if err != nil {
		return err
	}

	run.tocTotal = tocTotal
	order := tocFirstOrder(run.tocs, run.bodies)

	if err := run.doc.ReorderPages(order); err != nil {
		return fmt.Errorf("toc assembly: %w", err)
	}

	pos := 0

	for _, tr := range run.tocs {
		tr.start = pos
		pos += tr.tocPages
	}

	for _, bg := range run.bodies {
		bg.start = run.tocTotal + bg.offset
	}

	return nil
}

//nolint:wsl // each outline step has a cancellation checkpoint.
func (p *pdfPipeline) assembleOutline(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("outline assembly: %w", err)
	}

	run := p.run
	if !run.req.Global.Outline {
		return nil
	}

	outTree, err := outline.BuildTreeBy(run.headings, outline.Options{
		MaxDepth: run.req.Global.OutlineDepth,
		Exclude:  run.exclude,
	}, outline.DocumentPage)

	if err != nil {
		return fmt.Errorf("outline tree: %w", err)
	}

	if run.req.Global.DumpOutline {
		xml := outline.DumpOutlineXMLBy(outTree, run.tocTotal, outline.DocumentPage)
		if _, err := run.req.OutlineOutput.Write(xml); err != nil {
			return fmt.Errorf("dump outline: %w", err)
		}
	}

	root := emitOutline(run.doc, outTree, run.bodies, run.tocTotal)
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("outline assembly: %w", err)
	}

	if len(root.Children) > 0 {
		run.doc.SetOutline(root)
	}

	return nil
}

func (p *pdfPipeline) assembleLinks(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("link assembly: %w", err)
	}

	run := p.run
	warnLink := func(format string, args ...any) {
		line.Emit(run.log, line.Warn, format, args...)
	}

	if len(run.tocs) > 0 {
		if err := applyTOCLinks(ctx, run.doc, run.tocs, run.bodies, run.tocTotal, run.headings, warnLink); err != nil {
			return err
		}
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("link assembly: %w", err)
	}

	if err := applyInternalLinks(ctx, run.doc, run.bodies, run.tocTotal, warnLink); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("link assembly: %w", err)
	}

	return nil
}

// buildPagePlan builds the single page-index model before link assembly.
// Destinations are page identities resolved at write time and remapped per
// copy group during materialization, but every later pass (links, copies,
// headers/footers) reads the one plan built here.
func (p *pdfPipeline) buildPagePlan() error {
	run := p.run

	plan, err := newPagePlan(run.tocs, run.bodies, run.req.Global.Copies, run.req.Global.Collate)
	if err != nil {
		return err
	}

	run.plan = plan

	return nil
}

func (p *pdfPipeline) assembleDocument(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("document assembly: %w", err)
	}

	run := p.run
	if run.plan == nil {
		plan, err := newPagePlan(run.tocs, run.bodies, run.req.Global.Copies, run.req.Global.Collate)
		if err != nil {
			return err
		}

		run.plan = plan
	}

	if run.req.Global.Title != "" {
		run.doc.SetInfo("Title", run.req.Global.Title)
	} else if run.doc.Policy().IsPDFUA1() || run.doc.Policy().IsPDFUA2() {
		for _, b := range run.bodies {
			if b.doctitle != "" {
				run.doc.SetInfo("Title", b.doctitle)

				break
			}
		}
	}

	run.doc.SetInfo("Producer", "github.com/chinmay-sawant/gowkhtmltopdf")
	run.doc.SetCompression(run.req.Global.UseCompression)
	run.doc.SetGrayscale(run.req.Global.Grayscale)
	run.doc.SetCreationTime(run.req.now())

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("document assembly: %w", err)
	}

	return nil
}

func (p *pdfPipeline) assembleCopies(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("copy assembly: %w", err)
	}

	run := p.run
	if run.plan.copies <= 1 {
		return nil
	}

	if err := materializeCopies(ctx, run.doc, run.plan.Ranges(), run.plan.copies); err != nil {
		return err
	}

	if run.plan.collate {
		return nil
	}

	order, err := nonCollateOrder(run.plan.Ranges(), run.plan.copies)
	if err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("copy assembly: %w", err)
	}

	if err := run.doc.ReorderPages(order); err != nil {
		return fmt.Errorf("assemble copies: %w", err)
	}

	return nil
}

func (p *pdfPipeline) assembleHeadersFooters(ctx context.Context) error {
	run := p.run
	hfResult := drawHeadersFootersResult(ctx, run, run.doc, run.req, run.plan, run.headings)

	if err := hfResult.Err(); err != nil {
		return fmt.Errorf("header/footer: %w", err)
	}

	return nil
}

func (p *pdfPipeline) Finalize(ctx context.Context) error {
	run := p.run

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("finalize write: %w", err)
	}

	run.report("Done", progressComplete)

	if err := run.doc.Write(run.req.Output); err != nil {
		return fmt.Errorf("write output: %w", err)
	}

	warnUncovered(run.log, run.doc.UncoveredRunes())

	return nil
}

// maxListedRunes bounds the code points named in the missing-glyph warning.
const maxListedRunes = 8

// warnUncovered reports, once per conversion, the characters written as '?'.
func warnUncovered(log io.Writer, runes []rune) {
	if len(runes) == 0 {
		return
	}

	listed := make([]string, 0, maxListedRunes)
	for _, r := range runes[:min(len(runes), maxListedRunes)] {
		listed = append(listed, fmt.Sprintf("%U", r))
	}

	if len(runes) > maxListedRunes {
		listed = append(listed, "...")
	}

	line.Emit(log, line.Warn, "%d characters have no glyph in any font and were written as '?' (%s)",
		len(runes), strings.Join(listed, ", "))
}
