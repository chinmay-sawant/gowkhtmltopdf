# 0.2.7 - Blinkless CSS for static PDFs

> **Parent:** [0.2.7 plans](README.md)
> **Status:** Planned. All 625 output checks are open.
> **Estimated effort:** XL. Six implementation phases covering 40 families, plus integration and final validation. Re-estimate after the pilot.

---

## Overview

Start with the [625 eligible names](../../documentation/eligible-matrix.md) at
[Blinkless 12057074894d](https://github.com/chinmay-sawant/blinkless/tree/12057074894d).
The last release was [v0.2.6](https://github.com/chinmay-sawant/gowkhtmltopdf/releases/tag/v0.2.6).
The counts below describe this branch at 2004069. They do not measure the release.

A property earns credit when a real HTML document produces the intended PDF
effect. For example, moving a heading to a named page must change the page
that contains its text. The existing [parser check](../../internal/css/blinkless_test.go#L12)
only feeds each name with the value `initial` to two parsers.

## Executive summary

P0 establishes how Blinkless feeds the PDF pipeline. P1 protects page content,
text and geometry. P2 adds paint effects and SVG. P3 covers draft features
and complex placement. All priorities count toward the same 625-name target.

| Phase | Priority | Names | Verify | Implement | Resolve first |
|---|---|---:|---:|---:|---:|
| [97 · Cascade, boxes and layout](blinkless/97-properties.md) | P1 | 115 | 106 | 7 | 2 |
| [98 · Text, fonts and inline layout](blinkless/98-properties.md) | P1 | 112 | 90 | 22 | 0 |
| [99 · Paged flow and document structure](blinkless/99-properties.md) | P1 | 61 | 52 | 8 | 1 |
| [100 · Page paint and image composition](blinkless/100-properties.md) | P2 | 117 | 111 | 5 | 1 |
| [101 · Inline SVG, clipping and masks](blinkless/101-properties.md) | P2 | 89 | 5 | 84 | 0 |
| [102 · Advanced layout and draft features](blinkless/102-properties.md) | P3 | 131 | 4 | 127 | 0 |
| **Total** | | **625** | **368** | **253** | **4** |

- **Verify** means trace the current code, run a positive PDF example and repair any failure. Preserve working implementations.
- **Implement** means find the first missing step from declaration to output. Reuse working code if the catalog is stale.
- **Resolve first** means settle spelling and context before adding a handler. The four names are absent from the exact-name comparison.
- L means several related changes in an existing pipeline. XL includes coordination across layout, pagination, fonts or paint.

## Phase 96: Contract and baseline

### 96.1 Freeze the inputs

- [ ] Run `GOWORK=off go list -m -json github.com/chinmay-sawant/blinkless` and record the revision, Go version and absence of a local replacement.
- [ ] Rebuild the inventory with `python3 scripts/blinkless-pdf.py` and compare names and statuses with the branch snapshot. Review additions or removals individually.
- [ ] Reconcile the existing Brotli import at `internal/fonts/woff2.go:10` with the dependency policy before changing its designation. Record the outcome of `go mod tidy -diff`.
- [ ] Capture pre-integration output for a two-page invoice, a multilingual paragraph and a masked SVG. Record font files, media, page size, margins, zoom, inputs and expected text order.
- [ ] Record a pre-change timing sample using the phase 103 command on the same machine that will run the comparison.

### 96.2 Protect input handling

- [ ] Route linked sheets, images, masks, SVG references and fonts through the existing resource policy at `internal/convert/prepare/prepare.go:92`. Reject disallowed references before a fetch.
- [ ] Test a denied nested URL and a permitted relative asset from the same document. Count fetches and assert no second loader bypasses the restriction.
- [ ] Bound recursive references and off-screen image allocation. Prove a cyclic SVG and an oversized mask terminate without corrupting the next page.
- [ ] Cancel a conversion during layout and verify that resources are released and the next conversion starts with independent state.

### 96.3 Prove the integration path

The local [body layout](../../internal/convert/convert.go#L654) returns a local
layout result. [PaintContext](../../internal/layout/paint.go#L288) consumes it.
Blinkless exposes [display operations](https://github.com/chinmay-sawant/blinkless/blob/12057074894d/layout/displaylist.go#L104)
and a [display list](https://github.com/chinmay-sawant/blinkless/blob/12057074894d/layout/displaylist.go#L329).
A flat drawing can lose paragraph boundaries needed to move lines between pages.

- [ ] Trace one invoice through both engines with fixed print media. Record which public fields carry boxes, glyphs, links, clips, groups and break opportunities.
- [ ] Map document units once. Prove 96 CSS pixels become 72 PDF points at unit scale and that the second smart-shrink pass applies the scale once.
- [ ] Prototype a narrow adapter at the body layout boundary. Translate only public Blinkless types. Preserve local block and line data wherever the upstream list lacks pagination information.
- [ ] Give each stage one owner. Record which engine resolves a declaration, measures a line and paints an operation. Reject a design that renders a full second document on every conversion.
- [ ] Exercise list ownership through cancellation and repeated conversion. Copy retained data before [Display.Release](https://github.com/chinmay-sawant/blinkless/blob/12057074894d/layout/displaylist.go#L291) where necessary.
- [ ] Pilot `all`, `-webkit-background-clip` and `page` in one two-page document. Compare the reset color, clipped pixels and destination page independently. Attach results to their individual rows.
- [ ] Decide the production boundary from the pilot. If an upstream field is missing, document the exact missing information and keep the local consumer until the public API can carry it.
- [ ] Run the pilot through the library and a freshly built CLI. Verify selectable text, embedded fonts, link rectangles and the same page count.
- [ ] Confirm the shared image path at `internal/imageout/frame.go:52` still renders the control image with the expected dimensions and colors.

### 96.4 Resolve catalog ambiguities

- [ ] Compare `min-size` with per-axis minimums in horizontal and vertical writing. Record whether the name expands to existing declarations.
- [ ] Compare `max-size` with per-axis maximums using a constrained image and conflicting declarations in both orders.
- [ ] Separate the `@page` size descriptor from a style declaration named `size`. Test both contexts and document which one the upstream row means.
- [ ] Compare `box-shadow-inset` with the inset keyword on two shadow layers. Check layer matching and shorthand reset order.
- [ ] Record each decision beside its linked property. A descriptor, alias or draft without a demonstrable effect stays open.

## Phases 97 to 102

The six linked files above form the property checklist. Work through one
family at a time. Use the source links as starting points for inspection.
For large families, land the physical longhands before logical forms, then
shorthands and vendor aliases. Each spelling needs its own positive case.

### Evidence for one property

Use the [existing evidence requirements](../0.2.6/HONESTY-GATES.md#required-flip-packet-paste-into-the-phase-proof).
For each row record the following alongside its checkbox or link to a named test and proof.

1. Give the row ID, valid values under test, unsupported values and expected effect. Select a control that differs by one declaration.
2. Trace the winning declaration through the resolved field to the consumer. Cite the pinned upstream handler and local adapter when Blinkless owns the calculation.
3. Assert that malformed input preserves the earlier valid value. For inherited fields test a child override. For aliases reverse the declaration order.
4. Compare the control and changed PDFs. Use [semantic extraction](../../internal/pdf/semantic.go#L88) for text and order, page operations for coordinates, and a fixed rasterizer for visible ink. State expected numbers or pixel regions and justify any tolerance.
5. Record the exact command, test name, exit status and observed result. A parser pass, stored field, unchanged picture or skipped test leaves the row open.
6. Update the [PDF contract](../../documentation/compatibility-matrix.md) and local catalog only after the case passes. Preserve the original inventory counts above as the starting point.

Use `[ ]` for unproven work, `[x]` for proven output and `[~]` for a partial
result with the missing behavior, responsible package and next test. A partial
result cannot count toward 625. Never count a shorthand as proof of its members.

### Phase exit checks

- [ ] For each family, run its focused package tests. Record the actual package and test pattern beside its results.
- [ ] For new golden fixtures, include a naming comment and DOCTYPE. Register page bounds, ordered text and applicable image or URI expectations in `internal/convert/golden_test.go`.
- [ ] Run `python3 scripts/css-catalog-map.py --check` after local handler changes. Investigate mapping drift before refreshing the eligibility tables.
- [ ] Reconcile checked IDs with the candidate names. Report verified, partial and open totals per phase and the first failing example.
- [ ] At each implementation phase close, record `make test` and `make lint` results in that phase file. Run `make golden` for layout, pagination or paint changes.

## Phase 103: Final verification

### 103.1 Regression and compatibility

- [ ] Compare the six files with the 625-name snapshot. Require 625 unique proven names, zero duplicates, zero unproven rows and zero excluded names.
- [ ] Run `make test` with the default concurrency caps and record the exit code.
- [ ] Run `make golden` and record fixture counts and unexpected page changes.
- [ ] Run `GOWKHTMLTOPDF_VISUAL_GS="$PINNED_GS" go test -p 1 -parallel 2 ./internal/convert/fixturetests -run '^TestVisualGoldenFixtureCorpus$' -count=1 -v` with the approved renderer. Confirm the test ran. An unset path [skips it](../../internal/convert/fixturetests/pixel_regression_corpus_test.go#L80).
- [ ] Inspect changed pages against phase 94 operation checks and phase 95 references. Keep existing approved files untouched during comparison.
- [ ] Run `make test-race` and record any shared style, font or display-list lifetime failures.
- [ ] Run `CGO_ENABLED=0 make build` and check both stamped binaries against VERSION.
- [ ] Exercise headers, footers, TOC, outlines and links after reflow. Compare destinations with the page plan at `internal/convert/pdf_pipeline.go:180`.

### 103.2 Cost and publication

- [ ] Compare the baseline and candidate with `GOWORK=off go test -p 1 -parallel 1 ./internal/convert -run '^$' -bench '^BenchmarkPDFPages$' -benchmem -count=5`. Use the same Go toolchain, CPU settings and warm build cache. Record each mode and page count from `internal/convert/benchmarks_test.go:397`, ns/op, B/op and allocs/op.
- [ ] Time the first CLI conversion of the same invoice in a fresh process separately. State filesystem cache conditions, peak memory and output bytes. Investigate regressions before claiming improvement.
- [ ] Regenerate the three matrices and reconcile the PDF catalog, reference docs and frontend compatibility content. Preserve the distinction between eligible names and tested values.
- [ ] Run `make claim-scan` and record the result.
- [ ] Run `make lint` with the repository version and record the result.
- [ ] Record remaining limitations and link evidence in the version index. Leave release approval and version stamping to [RELEASE.md](../../RELEASE.md).

## Dependencies

- [Next 72](next-72-properties.json) supplies 68 prior examples. The other four spellings are `font-stretch`, `grid-gap`, `grid-row-gap` and `grid-column-gap`.
- [Next 100](88-canonical-0.2.7-next-100.md) covers 99 shared names. Its `-webkit-line-clamp` remains outside this inventory. Use phase 88 for its local implementation tasks and fixture 66. Link those results here for PDF acceptance instead of implementing a second handler.
- [Phase 89](89-canonical-0.2.7-selectors-functions-atrules.md) owns selector, function and at-rule gaps. Link any blocked declaration to its prerequisite.
- [Phase 94](validator-test/94-canonical-output-position-tests.md) and [phase 95](validator-test/95-canonical-pixel-regression-tests.md) own visual regression infrastructure. A structural golden pass alone cannot prove clipping or color.
