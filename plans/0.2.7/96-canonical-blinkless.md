# 0.2.7 - Blinkless CSS for static PDFs

> **Parent:** [0.2.7 plans](README.md)
> **Status:** Phase 96 in progress. 625 property checks passed, none partial and none open. Owner manual validation of the 2026-12-12 batches is pending.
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

- [x] Run `GOWORK=off go list -m -json github.com/chinmay-sawant/blinkless` and record the revision, Go version and absence of a local replacement.
- [x] Rebuild the inventory with `python3 scripts/blinkless-pdf.py` and compare names and statuses with the branch snapshot. Review additions or removals individually.
- [ ] Reconcile the existing Brotli import at `internal/fonts/woff2.go:10` with the dependency policy before changing its designation. Record the outcome of `go mod tidy -diff`.
- [x] Capture pre-integration output for a two-page invoice, a multilingual paragraph and a masked SVG. Record font files, media, page size, margins, zoom, inputs and expected text order.
- [x] Record a pre-change timing sample using the phase 103 command on the same machine that will run the comparison.

#### Baseline evidence from 8f448f9

`GOWORK=off go list -m -json github.com/chinmay-sawant/blinkless` returned
`v0.1.16-allocfix.3.0.20261211122227-12057074894d` with no Replace field on
Go 1.26.12. The inventory rebuild left all three tables unchanged before
the pilot. `go mod tidy -diff` proposed moving Brotli to direct dependencies.
That policy decision stays open. No dependency changed during this pilot.

Build with `make build` and use the following command on each HTML input in
[testdata/blinkless](../../testdata/blinkless). Both binaries used the same
print options, A4 portrait paper, 12pt margins and the bundled
`internal/pdf/assets/LiberationSans-Regular.ttf`.

```sh
bin/gowkhtmltopdf --allow-local-files --print-media-type --disable-smart-shrinking --zoom 1 -o "$output" "$input"
```

| Input | Pre-change observation | Result after the pilot |
|---|---|---|
| invoice.html | Page 1 reads Invoice 96 then Total 42 in red. Page 2 reads Details 96 then Receipt. | Same order. Total inherits blue and the fill shrinks from 84 × 36 to 72 × 24 pt. |
| multilingual.html | One page reads Invoice Καλημέρα Привет café. | Extracted text and page pixels match. |
| masked-svg.html | Mask start, green rectangle, Mask end. Both halves are green. | Same pixels. The right half should be white. Keep masking open in phase 101. |

Pre-change medians for five runs of `BenchmarkPDFPages/generic` on Linux amd64,
i7-13700HX, 24 logical CPUs, warm Go build cache. The benchmark uses
`report.html.tmpl` at `internal/convert/benchmarks_test.go:397`.
Command exited 0. These are baseline measurements only.

```sh
GOWORK=off go test -p 1 -parallel 1 ./internal/convert -run '^$' -bench '^BenchmarkPDFPages$' -benchmem -count=5
```

| Pages | ns/op | Output bytes | B/op | Allocs/op |
|---:|---:|---:|---:|---:|
| 2 | 7407134 | 34210 | 3602595 | 15089 |
| 5 | 15702414 | 42795 | 8078454 | 36151 |
| 10 | 29265659 | 57239 | 15560138 | 71228 |
| 20 | 57447677 | 84680 | 30464109 | 141323 |
| 50 | 140430089 | 167525 | 75158513 | 351978 |
| 100 | 282728878 | 306321 | 149778438 | 703118 |
| 200 | 583110972 | 583670 | 299403020 | 1405716 |
| 250 | 693331458 | 722322 | 374584420 | 1757101 |
| 500 | 1600882636 | 1420537 | 750648040 | 3513721 |

### 96.2 Protect input handling

- [ ] Route linked sheets, images, masks, SVG references and fonts through the existing resource policy at `internal/convert/prepare/prepare.go:92`. Reject disallowed references before a fetch.
- [x] Test a denied nested URL and a permitted relative asset from the same document. Count fetches and assert no second loader bypasses the restriction.
- [ ] Bound recursive references and off-screen image allocation. Prove a cyclic SVG and an oversized mask terminate without corrupting the next page.
- [ ] Cancel a conversion during layout and verify that resources are released and the next conversion starts with independent state.

`go test ./internal/convert/prepare -run TestNestedImportsKeepResourcePolicy -count=1`
passed. The server saw one request each for the main and relative CSS files
and zero for the denied nested sheet. The warning identified the blocked
host. See `internal/convert/prepare/import_test.go:228`. This covers imports
only. The other resource and cancellation cases remain open.

### 96.3 Prove the integration path

The local [body layout](../../internal/convert/convert.go#L654) returns a local
layout result. [PaintContext](../../internal/layout/paint.go#L288) consumes it.
Blinkless exposes [display operations](https://github.com/chinmay-sawant/blinkless/blob/12057074894d/layout/displaylist.go#L104)
and a [display list](https://github.com/chinmay-sawant/blinkless/blob/12057074894d/layout/displaylist.go#L329).
A flat drawing can lose paragraph boundaries needed to move lines between pages.

- [x] Trace one invoice through both engines with fixed print media. Record which public fields carry boxes, glyphs, links, clips, groups and break opportunities.
- [x] Map document units once. Prove 96 CSS pixels become 72 PDF points at unit scale and that the second smart-shrink pass applies the scale once.
- [x] Prototype a narrow adapter at the body layout boundary. Translate only public Blinkless types. Preserve local block and line data wherever the upstream list lacks pagination information.
- [x] Give each stage one owner. Record which engine resolves a declaration, measures a line and paints an operation. Reject a design that renders a full second document on every conversion.
- [x] Exercise list ownership through cancellation and repeated conversion. Copy retained data before [Display.Release](https://github.com/chinmay-sawant/blinkless/blob/12057074894d/layout/displaylist.go#L291) where necessary.
- [x] Pilot `all`, `-webkit-background-clip` and `page` in one two-page document. Compare the reset color, clipped pixels and destination page independently. Attach results to their individual rows.
- [x] Decide the production boundary from the pilot. If an upstream field is missing, document the exact missing information and keep the local consumer until the public API can carry it.
- [x] Run the pilot through the library and a freshly built CLI. Verify selectable text, embedded fonts, link rectangles and the same page count.
- [x] Confirm the shared image path at `internal/imageout/frame.go:52` still renders the control image with the expected dimensions and colors.

#### Pilot evidence and production decision

Keep one production layout pass plus the existing optional smart-shrink retry.
Local CSS selects winners, local layout measures lines and selects pages, and
`internal/layout/paint.go:288` paints them. Blinkless runs in separate tests.
Its [public display](https://github.com/chinmay-sawant/blinkless/blob/12057074894d/layout/displaylist.go#L199)
provides Boxes in pixels, Ops in points, OpOwners, Order, ForcedBreaks and
KeepTogether. Text runs carry glyph placement, link operations expose LinkURI,
boxes carry OverflowClip, and group boundaries use DisplayOpUnknown.
The invoice returned six boxes, a link and no forced breaks or keep ranges.
The named page still needs the local box tree at `internal/layout/page_named.go:11`.

- `go test ./internal/convert -run 'Test(BlinklessBodyMeasurement|LayoutBodyKeepsSmartShrink|PageNamedMargins)' -count=1` passed.
  The test adapter at `internal/convert/blinkless_adapter_test.go:22` copies
  rectangle coordinates before Release. After cancellation and a narrower
  layout, the first width remains 72pt. Blinkless fits the next one into
  36pt with outer zoom 1. The local 200pt to 100pt test observes zoom 1 then 0.5.
  The adapter is limited to measuring a fill. It cannot paginate arbitrary documents.
- `go test . -run 'Test(BlinklessInvoice|InvoicePaintControls|InvoiceImageClip|WebkitBackgroundImagePDF)' -count=1` passed.
  Removing the named page reduced the invoice to one page. The two-page CLI
  PDF has embedded fonts and an external link overlapping Receipt at
  (12, 26.897) to (52.688, 40.303) pt from the top left. PyMuPDF found white
  padding at (14, 14) and yellow content at (26, 39). The PNG test found
  white padding and yellow content in a 320 × 240 image.
- `go test ./internal/layout -run 'Test(AllResetCascade|WebkitBackgroundCascade|PageName)' -count=1` passed.
  See the individual evidence in [97](blinkless/97-properties.md),
  [99](blinkless/99-properties.md) and [100](blinkless/100-properties.md).
- `make test`, `make golden` (68 fixtures), `make lint` (v1.64.8),
  `make claim-scan` and `python3 scripts/css-catalog-map.py --check` exited 0.
  Fixture 58 initially differed in 12,309 page operations. Moving the live
  reset before its card rules left one font difference. Restoring the card
  font after the reset removed it. The original PDF and assertions stayed unchanged.

### 96.4 Resolve catalog ambiguities

- [x] Compare `min-size` with per-axis minimums in horizontal and vertical writing. Record whether the name expands to existing declarations.
- [x] Compare `max-size` with per-axis maximums using a constrained image and conflicting declarations in both orders.
- [x] Separate the `@page` size descriptor from a style declaration named `size`. Test both contexts and document which one the upstream row means.
- [x] Compare `box-shadow-inset` with the inset keyword on two shadow layers. Check layer matching and shorthand reset order.
- [x] Record each decision beside its linked property. A descriptor, alias or draft without a demonstrable effect stays open.

#### Phase 97 verification

The three element shorthands expand to width and height declarations before
the cascade chooses winners. One value applies twice. Two values set physical
width and height even in vertical writing. `@page size` still sets paper size.
The [size cases](blinkless/97-properties.md#972-dimensions-and-intrinsic-sizes)
and [page case](blinkless/99-properties.md#991-page-selection-and-fragmentation)
exercise both meanings. [Shadow controls](blinkless/100-properties.md#1004-shadows-and-compositing)
show that `box-shadow-inset` selects the inner rim for longhand shadows.
Explicit shorthand layers keep their individual positions in either order.

The [eligible matrix](../../documentation/eligible-matrix.md) now reports these
four extensions separately from the 818-entry catalog. The 376 implemented
names in that matrix include earlier catalog claims. Only 83 names have
passed the current PDF checklist.

The following commands exited 0 on the implementation branch.

- `go test ./internal/layout -run 'TestPhysicalSizeShorthands|TestColorAdjust' -count=1`
- `go test ./internal/convert -run '^TestPrint' -count=1`
- `go build -p 2 ./...`, `make test`, `make golden` (68 fixtures) and `make lint` (v1.64.8)
- `python3 scripts/css-catalog-map.py --check`, `python3 scripts/blinkless-pdf.py` and `make claim-scan`

#### Phase 97 second batch

Position, containment, table and two sizing names moved from open to proven:
25 verified, plus `position`, `z-index`, `container-type`, `zoom` and
`field-sizing` as partial (the missing behavior is written beside each row in
[97](blinkless/97-properties.md)). `frame-sizing` and `min-intrinsic-sizing`
stay open.

Absolute boxes now resolve against the padding box, as CSS says. Fixture 47
was authored around the old behavior, so its CSS and its test measurements
changed with approval from the owner. Eight committed `output/` PDFs were
regenerated with the Makefile's flags. Four are pixel identical to the old
render, three differ by small shifts and 47 now fits one page without
smart-shrinking.

These commands exited 0 on the working tree:

- `make test`, `make golden` (68 fixtures), `make claim-scan`
- `make lint` with golangci-lint v1.64.8 (chains `size-check` and the frontend lint)
- `python3 scripts/css-catalog-map.py --check` and `python3 scripts/blinkless-pdf.py`

`internal/layout/layout.go` shrank from 2365 to 2332 lines when the textarea
helper moved to `layout_widgets.go`, and its allowlist entry follows.

#### Batch of 2026-12-12 (phases 97.6 to 99.6, owner validation pending)

Twelve family agents ran in parallel, one family and one new
`internal/convert/blinkless_*_test.go` file each, with disjoint layout files.
Shared cascade files stayed with the integrator. Every family used only its
own anchored capped test command, for example
`go test -p 2 -parallel 2 ./internal/convert -run '^TestPrintGrid' -count=1`.
No full gate ran in this batch.

Result: 152 of the 181 batch names verified, 12 partial, 17 open. With the
earlier pilot and phase 97 batches, totals stand at 235 verified, 18 partial
and 372 open of 625. Phase 97 is closed except `frame-sizing` and
`min-intrinsic-sizing` (drafts with no shipped behavior). Phase 98 has 85
verified, 12 partial and 15 open. Phase 99 sections 99.1, 99.2 and 99.6 are
done; 99.3 to 99.5 are untouched.

The one shared root cause across families was cascade validation: a bogus
later declaration won the winner map and erased the earlier valid value before
any handler ran. The batch added per-family gates in `validCascadeValue`
delegating to existing parsers, shorthand expansion for `gap`, `flex`,
`place-*` and `text-box`, and consumers for the deferred inline list
( baselines, line padding and fit edge, white-space trim, text-justify modes,
first-line indent, tab paint measuring, word-space core replacement,
underline position, emphasis skip, second inset value, image vertical-align).
New style fields are value types only: `FlexLineCount`, `DominantBaseline`,
`AlignmentBaseline`, `BaselineSource`, `GlyphOrientationVertical`,
`FontSizeAdjustFromFont`, `TextDecorationInsetEnd`, `WordSpaceTransform`,
`LinePadding`, `LineFitEdge`.

Deferred to later batches, each with its failing test already written:
`box-decoration-break` slice port, `text-fit`, balanced wrap, Tz glyph
scaling, shaped advances in measure and writer, `-webkit-text-stroke`,
`baseline-shift` (no upstream HTML consumer), the `block-step` draft family
(no upstream consumer), and `marker-side` (no upstream consumer).

#### Batch 2 of 2026-12-12 (phases 99.3 to 100.6, owner validation pending)

Twelve agents again, one family each, same anchored capped test practice.
Result: 114 of the 135 batch names verified, 10 partial, 11 open. Totals now
stand at 349 verified, 28 partial and 248 open of 625. Phase 99 has 50
verified with 11 open (navigation consumers and floats). Phase 100 has 106
verified, 10 partial and 1 open (`backdrop-filter`). The deferred
`box-decoration-break` and `text-fit` consumers from batch 1 also landed.

Shared integration this round: border, float, shape, compositing, image,
background and multicol cascade gates, logical border deferral to the
resolved pass, TRBL border shorthand expansion, used-width zeroing for
none/hidden border styles, object-fit cropping on the inline path,
`/Interpolate` emission for image-rendering, navigation fields with bookmark
stylesheet reading and closed outline counts, polygon `shape-outside`, real
border-image repeat tiling, and anonymous multicol balance band snapping.
Full gates were not run; the owner validates manually.

#### Batch 3 of 2026-12-12 (phase 101, 102.1 to 102.3, deferred consumers)

Twelve agents again. Batch 3 verified 56 names across this batch's scope and
converted 3 earlier partials (`font-width`, `font-kerning`,
`font-language-override`). Totals now stand at 405 verified, 77 partial and
143 open of 625. Phase 101 has 32 verified, 11 partial and 46 open. Phase 102
sections 102.1 to 102.3 have 15 verified and 41 partial; sections 102.4 to
102.7 (75 names) are untouched. Deferred consumers landed for footnotes'
neighbours (link-parameters, string-set), the shape-inside family, and shaped
text advances with Tz emission.

Deferred to the final batch: PDF soft-mask writer for layer masks, raster
emulates in `internal/svg`, shaped paint outline for corner shapes, footnote
collector and page area, reading-order structure sorting, balanced wrap,
`-webkit-text-stroke`, ligature glyph emission, and the draft families with
no upstream consumer. Full gates were not run; the owner validates manually.

#### Batch 4 of 2026-12-12 (phases 102.4 to 102.7 plus partial and open closures)

Fifteen agents. Batch 4 verified 68 names net and converted most
remaining opens to partials. Totals now stand at 473 verified, 132
partial and 20 open of 625. Phase 97 has 111 verified, 2 partial and 2
open. Phase 98 has 91 verified, 16 partial and 5 open. Phase 99 has 57
verified, 4 partial and 0 open. Phase 100 has 115 verified, 1 partial
and 1 open. Phase 101 has 51 verified, 26 partial and 12 open. Phase 102
has 48 verified, 83 partial and 0 open.

Landed this batch: advanced border edges (12 of 14), column rules in
multicol (8 of 15), row rules in grid gap painting, corner-shape paint,
ruby collector with line-box growth, SVG raster emulates (fill-rule,
paint-order, shape-rendering, color-interpolation, flood, distant
lighting, rect tiling), the PDF soft-mask writer, balanced and pretty
text wrapping, reading-order structure sorting, background shorthand and
position parsing, border-image percent and round/space tiling, and the
phase 97 integrator patches (all inherit, zoom descendants, container
height queries, inline relative). Full gates were not run; the owner
validates manually.

Still honestly open or partial after batch 4: nested stacking contexts
and exact revert-layer rollback (stamp-time and cascade-winner design),
the UAX 14 line-break classifier, text-overflow fade, margin-box
`string()` consumption, footnote area placement, grid column-rule paint
and junction geometry in grids, content-edge gap rules, the `<math>`
layout path, border-boundary parent paint, border-shape outline
replacement, SVG text outline placement, and the draft families with no
upstream consumer.

Deferred past batch 4: `-webkit-text-stroke` and backdrop-filter were
not in this batch scope, and ligature glyph emission is unchanged.

#### Batch 5 of 2026-12-12 (the 20 remaining opens, owner validation pending)

Ten agents, two properties each, in waves with disjoint file ownership
on one tree. Integrator verified every wave with anchored runs before
the next launched. Result: 15 verified, 5 partial and 0 open. Totals
now stand at 488 verified, 137 partial and 0 open of 625. Phase 97 has
111 verified, 4 partial and 0 open. Phase 98 has 94 verified, 18 partial
and 0 open. Phase 100 has 116 verified, 1 partial and 0 open. Phase 101
has 62 verified, 27 partial and 0 open.

Landed: `min-intrinsic-sizing` inline-axis compression (partial),
`text-wrap-style` avoid-short-last-line, the `-webkit-text-stroke`
family through native PDF render mode 2, `backdrop-filter` backdrop
raster for blur and saturate, and the full SVG stroke tail
(`stroke-align` and `stroke-alignment`, `stroke-dash-corner` and
`stroke-dashcorner`, `stroke-dash-justify` and `stroke-dashadjust`,
`stroke-image` tiling with origin, position, repeat and size, and
`stroke-break` proven a shape no-op like upstream).

Still honestly partial, with reasons on each row: `frame-sizing` (no
iframe handling exists to size), `text-rendering` (no paint effect
upstream or locally), `stroke-break` text placement (no SVG text
outline path), the text-stroke shorthand same-element source order
(cascade name-sorted pass), and `min-intrinsic-sizing` block axis.

Integrator fixes in this batch: the stroke bake precedence split
(ordinary stroke, then stroke-image, then stroke-color) through a new
`StrokeColorOnly` field, alias `none`-blocking in the dash-justify and
dash-corner bake helpers matching upstream firstNonEmpty, and the two
stale text-stroke comments in the older paint test. Two reds already
present at 53840c1 stay open business for a later session:
`TestInheritablePropBitsComplete` (71 inheritable entries against a
64-bit mask) and `TestTextPropsWave3` (hyphenate-character). The fill
tile length parser also still converts px and pt only, where the new
stroke tile path converts the full upstream unit table.

#### Batch 6 of 2026-12-12 (the 137 partials, owner validation pending)

Eighteen agents in parallel on one tree, two to nineteen properties
each by family, working from a generated showcase
(`testdata/partials/partial-*.html`, exported with
`bin/gowkhtmltoimage`, generator at `scripts/gen-partials-html.py`).
Result: 103 verified, 34 partial and 0 open. Totals now stand at 591
verified, 34 partial and 0 open of 625. Phase 97 has 111 verified and
4 partial. Phase 98 has 104 verified and 8 partial. Phase 99 has 60
verified and 1 partial. Phase 100 has 116 verified and 1 partial.
Phase 101 has 85 verified and 4 partial. Phase 102 has 115 verified
and 16 partial.

Landed this batch: all 33 corner spellings by per-name PDF proof
(test-only), the 8 SVG stylesheet geometry and marker cases
(test-only), grid row and generic rules through a shared paint entry,
column-rule spanner junctions, mask placement (size, position, repeat,
origin, clip) with the five webkit aliases sharing fields,
`clip-path:url(#id)` resolution for SVG shapes, fill-image tiling past
plain rects, point-light falloff, `@position-try` dashed-ident
resolution, preserve-3d transform composition, the three webkit 3D
aliases (with a cascade alias-mapping fix), baseline-shift HTML
painting, text-stroke shorthand source order through cascade-time
expansion, font-variant shaped advances reaching PDF placement, the
text-lines tail (wrap shorthand tokens, force-end packing, leading
trim, bounded line-break tiers, stepped fade), border-shape outline
replacement and border-boundary parent runs, the per-page footnote
area with separator, negative z-index behind canvas backgrounds,
reading-flow normal and grid-order sorting, and min-intrinsic-sizing
block axis plus grid min-content tracks.

Still partial, 34 rows with reasons on each: `all` (revert-layer
rollback and nested stacking contexts), `frame-sizing` (no iframe
handling), `min-intrinsic-sizing` in vertical writing only, `z-index`
nested contexts, the block-step family plus `line-grid` and `line-snap`
(storage-only upstream and locally), `text-rendering` (no paint effect
anywhere), `marker-side` (bake only, grammar has no placement),
`background-attachment:fixed` (product decision, paints as scroll),
`stroke-break` and `fill-break` text placement (no SVG text outline
path), `color-interpolation-filters` undeclared default divergence,
`mask-type` SVG element branch (no SVG mask rasterizer),
`position-visibility` true page assignment, the three math rows (no
math layout), and the twelve region and flow drafts. Correction
recorded in batch 6: most region and flow drafts have real upstream
consumers; they stay partial because local wiring is missing, which is
a follow-up implementation job, not an upstream gap. The local
named-flow planner already exists behind tests.

Tree-to-tree failure comparison against 8f32331 after integration:
layout set identical (9 pre-existing reds), convert identical except
`TestPrintBaselineBaselineShift` now passes, svg and css green.
Golden fixture 56 still fails at 20 pages against [21, 21] exactly as
at the parent commit. Size allowlist counts moved for three files by
deliberate review (batch 6 hook lines). The pinned linter still
cannot load under this Go version, identically on the parent tree.

#### Batch 7 of 2026-12-12 (the last 34 partials, owner validation pending)

Ten agents in parallel on one tree, working from the regenerated
34-card showcase validated by the integrator in rendered images first.
Result: 30 verified and 4 partial. Totals now stand at 621 verified,
4 partial and 0 open of 625. Phase 97 is fully verified at 115.
Phase 98 has 111 verified and 1 partial (`text-rendering`). Phase 99
has 60 verified and 1 partial (`marker-side`). Phase 100 is fully
verified at 117. Phase 101 is fully verified at 89. Phase 102 has 129
verified and 2 partial (`box-snap`, `copy-into`).

Landed this batch: exact `revert-layer` rollback and nested stacking
contexts (both past upstream, which implements neither), min-intrinsic
vertical writing, iframe boxes with opted-in embedded sizing, bounded
`<math>` layout, the block-step family under its self-box spec model,
line-grid baseline snapping, true `background-attachment:fixed` page
semantics (reversing the earlier product decision at owner request),
SVG text outline with `stroke-break` and `fill-break` fragment
remapping, declaration provenance for the undeclared
`color-interpolation-filters` default, the SVG `<mask>` rasterizer,
true anchor-visible page assignment at the pagination seam, and the
flow/wrap wiring set (`continue`, named flows, region fragments,
masonry tolerance, wrap breaks, exclusions).

Still partial, four rows: `text-rendering` (bake parity landed; no
visible effect exists upstream or locally to prove), `marker-side`
(grammar values select inheritance only, no placement exists),
`box-snap` and `copy-into` (storage-only upstream and locally,
confirmed by consumer grep). Eight stale test pins were updated at
integration to the new wired behavior. Tree-to-tree comparison
against 14ca724: layout identical except `TestContainerCSSWideKeywords`
now passes, convert identical, golden shows only the pre-existing
fixture 56 failure. Size allowlist counts moved for three files
including a new entry for flex.go, by deliberate review.

#### Batch 8 of 2026-12-12 (the final 4 partials, owner validation pending)

Four agents in parallel, one property each, images validated by the
integrator before launch and every suite re-run by the integrator
before flips. All four verified. The ledger is complete: 625 verified,
0 partial and 0 open. Every phase is fully verified (97: 115, 98: 112,
99: 61, 100: 117, 101: 89, 102: 131).

`text-rendering` now forces shaping in discretion space only
(explicit font settings still win): the VA kern pair moves 4.606pt
between optimizeLegibility and optimizeSpeed, and the ffi advance
matches the batch 6 ligature numbers. `marker-side` resolves marker
inheritance at bake time (match-parent takes the ancestor marker,
match-self suppresses the inherited slot), proven by red/blue vertex
probes. `box-snap` implements the css-line-grid-1 parent-grid model
(downward shifts under one pitch, all five values measured; the
container-edge reading in the original brief was corrected against
the draft text). `copy-into` clones settled ops into named regions
at the named-flow finish point, all four levels proven, originals
painting in place.

Tree-to-tree comparison against e15703a7: layout and convert failure
sets identical, golden shows only the pre-existing fixture 56
failure. The showcase generator now emits no cards; the generated
partial files are removed and the generator stays for reuse. Phase
103 final verification gates remain as recorded below.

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
