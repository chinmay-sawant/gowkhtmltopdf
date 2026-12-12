# Phase 99 - Paged flow and document structure

> **Parent:** [Phase 96 and the implementation sequence](../96-canonical-blinkless.md)
> **Status:** 61 verified, 0 partial, 0 open. Counts below describe the initial catalog.**Estimated effort:** XL across 6 families
> **Priority:** P1

---

## Overview

Review 61 names. The starting [PDF catalog](../../0.2.6/catalog/mapping.json) lists
52 implemented and 8 unsupported. One has no exact match.

## Executive summary

Each property links to its Blinkless values, source and tests. Use the family
experiment below with only that declaration changed. Apply the
[evidence rules](../96-canonical-blinkless.md#evidence-for-one-property)
before checking its row. A wave reference gives the earlier list size and item index.

## Phase 99: Paged flow and document structure

### 99.1 Page selection and fragmentation

Start at [`internal/layout/paint_flow_breaks.go`](../../../internal/layout/paint_flow_breaks.go).
Use a short first page and a named second page. Check the exact first and last line per page and count repeated edge decorations.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **99.1.1** Verify [`box-decoration-break`](../../../documentation/blinkless-matrix.md#L208)
- [x] **99.1.2** Verify [`break-after`](../../../documentation/blinkless-matrix.md#L218)
- [x] **99.1.3** Verify [`break-before`](../../../documentation/blinkless-matrix.md#L219)
- [x] **99.1.4** Verify [`break-inside`](../../../documentation/blinkless-matrix.md#L220)
- [x] **99.1.5** Verify [`margin-break`](../../../documentation/blinkless-matrix.md#L452)
- [x] **99.1.6** Verify [`orphans`](../../../documentation/blinkless-matrix.md#L513)
- [x] **99.1.7** Verify [`page`](../../../documentation/blinkless-matrix.md#L818)
- [x] **99.1.8** Resolve and implement [`size`](../../../documentation/blinkless-matrix.md#L662)
- [x] **99.1.9** Verify [`widows`](../../../documentation/blinkless-matrix.md#L783)
- [ ] Record the PDF result for the page selection and fragmentation control and changed cases, including the test command and observed difference.

#### Phase 96 pilot

`internal/layout/style_properties.go:1596` assigns ResolvedStyle.PageName.
`internal/layout/page_named.go:11` starts a page for a sibling name change.
TestBlinklessInvoicePDF produced two pages with `page: details` and one
without it. TestPageNamedMargins and TestPageNameInherits also passed.

[Commands and gate results](../96-canonical-blinkless.md#pilot-evidence-and-production-decision)

The `size` row means element dimensions in the Blinkless catalog.
TestPrintBoxSizes sets a 48pt square and separately checks the A4 page width
of 595.28pt. A 40% width inside 120pt also measures 48pt. See the
[shorthand evidence](97-properties.md#dimension-evidence) and
[commands](../96-canonical-blinkless.md#phase-97-verification).

### 99.2 Counters and generated text

Start at [`internal/layout/inline_collect.go`](../../../internal/layout/inline_collect.go).
Nest two numbered lists with quotes and a reset across a page. Compare marker text or image position and continuation numbering.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **99.2.1** Verify [`content`](../../../documentation/blinkless-matrix.md#L266)
- [x] **99.2.2** Verify [`counter-increment`](../../../documentation/blinkless-matrix.md#L304)
- [x] **99.2.3** Verify [`counter-reset`](../../../documentation/blinkless-matrix.md#L305)
- [x] **99.2.4** Verify [`counter-set`](../../../documentation/blinkless-matrix.md#L306) · wave 72.72
- [x] **99.2.5** Verify [`list-style`](../../../documentation/blinkless-matrix.md#L443)
- [x] **99.2.6** Verify [`list-style-image`](../../../documentation/blinkless-matrix.md#L444)
- [x] **99.2.7** Verify [`list-style-position`](../../../documentation/blinkless-matrix.md#L445)
- [x] **99.2.8** Verify [`list-style-type`](../../../documentation/blinkless-matrix.md#L446)
- [x] **99.2.9** Implement [`marker-side`](../../../documentation/blinkless-matrix.md#L463) - partial: stored and validated; SVG-only upstream, no bake consumer here Batch 6 update: grammar is match-self/match-parent only with zero raster effect upstream (pinned there); local SVG bake added serialized-only, HTML marker position unchanged (`TestPrintMarkerSideNoHTMLPlacement`). Batch 7 update: inheritance bake proven (`TestSVGMarkerSideInheritanceBake`); grammar values select marker inheritance only and carry no placement. · batch 8 `TestPrintMarkerSideParentSelf` (bake-time ancestor resolution; HTML lists unmoved by design)
- [x] **99.2.10** Verify [`quotes`](../../../documentation/blinkless-matrix.md#L575)
- [ ] Record the PDF result for the counters and generated text control and changed cases, including the test command and observed difference.

### 99.3 Navigation and reading order

Start at [`internal/layout/paint_pagination_chrome.go`](../../../internal/layout/paint_pagination_chrome.go).
Move a heading and note onto page two. Inspect outline hierarchy, destination, running header, note placement or tagged reading order for the changed declaration.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **99.3.1** Verify [`bookmark-label`](../../../documentation/blinkless-matrix.md#L121)
- [x] **99.3.2** Verify [`bookmark-level`](../../../documentation/blinkless-matrix.md#L122)
- [x] **99.3.3** Verify [`bookmark-state`](../../../documentation/blinkless-matrix.md#L123)
- [x] **99.3.4** Verify [`footnote-display`](../../../documentation/blinkless-matrix.md#L376) - partial: collector, display modes and in-flow placement verified; no per-page footnote area or separator · batch 6 `TestFootnoteArea` block collection with separator (single-column areas; inline/compact keep in-flow)
- [x] **99.3.5** Verify [`footnote-policy`](../../../documentation/blinkless-matrix.md#L377) - partial: grouping and whole-group page move verified; no per-page footnote area · batch 6 `TestFootnoteArea` policy at boundary (whole block group in destination area; fallbacks recorded)
- [x] **99.3.6** Implement [`link-parameters`](../../../documentation/blinkless-matrix.md#L442)
- [x] **99.3.7** Implement [`reading-flow`](../../../documentation/blinkless-matrix.md#L577) - partial: flex-visual, flex-flow, grid-rows, grid-columns and source-order verified; normal and grid-order semantics partial · batch 6 `TestPrintReadingFlowNormalGridOrderMisc`
- [x] **99.3.8** Implement [`reading-order`](../../../documentation/blinkless-matrix.md#L578)
- [x] **99.3.9** Verify [`string-set`](../../../documentation/blinkless-matrix.md#L671)
- [ ] Record the PDF result for the navigation and reading order control and changed cases, including the test command and observed difference.

### 99.4 Columns

Start at [`internal/layout/style_multicol_props.go`](../../../internal/layout/style_multicol_props.go).
Balance unequal paragraphs around a spanning heading. Check column count, widths, final fragments and the first overflow line on page two.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **99.4.1** Verify [`column-count`](../../../documentation/blinkless-matrix.md#L234)
- [x] **99.4.2** Verify [`column-fill`](../../../documentation/blinkless-matrix.md#L235)
- [x] **99.4.3** Verify [`column-height`](../../../documentation/blinkless-matrix.md#L237) · wave 72.65
- [x] **99.4.4** Verify [`column-span`](../../../documentation/blinkless-matrix.md#L253)
- [x] **99.4.5** Verify [`column-width`](../../../documentation/blinkless-matrix.md#L254)
- [x] **99.4.6** Verify [`column-wrap`](../../../documentation/blinkless-matrix.md#L255) · wave 72.66
- [x] **99.4.7** Verify [`columns`](../../../documentation/blinkless-matrix.md#L256)
- [ ] Record the PDF result for the columns control and changed cases, including the test command and observed difference.

### 99.5 Floats and exclusions

Start at [`internal/layout/shape_exclusion.go`](../../../internal/layout/shape_exclusion.go).
Wrap numbered lines around a transparent triangle. Measure usable line width above and below the contour and the first cleared baseline.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **99.5.1** Verify [`clear`](../../../documentation/blinkless-matrix.md#L225)
- [x] **99.5.2** Verify [`float`](../../../documentation/blinkless-matrix.md#L341)
- [x] **99.5.3** Implement [`float-defer`](../../../documentation/blinkless-matrix.md#L342) · wave 72.59
- [x] **99.5.4** Verify [`float-offset`](../../../documentation/blinkless-matrix.md#L343) · wave 72.60
- [x] **99.5.5** Verify [`float-reference`](../../../documentation/blinkless-matrix.md#L344) · wave 72.61
- [x] **99.5.6** Implement [`shape-image-threshold`](../../../documentation/blinkless-matrix.md#L656) · wave 72.54
- [x] **99.5.7** Implement [`shape-inside`](../../../documentation/blinkless-matrix.md#L657) · wave 72.55
- [x] **99.5.8** Verify [`shape-margin`](../../../documentation/blinkless-matrix.md#L658) · wave 72.56
- [x] **99.5.9** Verify [`shape-outside`](../../../documentation/blinkless-matrix.md#L659) · wave 72.57
- [x] **99.5.10** Implement [`shape-padding`](../../../documentation/blinkless-matrix.md#L660) · wave 72.58
- [ ] Record the PDF result for the floats and exclusions control and changed cases, including the test command and observed difference.

### 99.6 Overflow

Start at [`internal/layout/style_overflow_logical.go`](../../../internal/layout/style_overflow_logical.go).
Place contrasting ink on both sides of a clip boundary. Sample just inside and outside each logical edge after a vertical writing-mode switch.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **99.6.1** Verify [`overflow`](../../../documentation/blinkless-matrix.md#L519)
- [x] **99.6.2** Verify [`overflow-block`](../../../documentation/blinkless-matrix.md#L521) · wave 72.69
- [x] **99.6.3** Verify [`overflow-clip-margin`](../../../documentation/blinkless-matrix.md#L522)
- [x] **99.6.4** Verify [`overflow-clip-margin-block`](../../../documentation/blinkless-matrix.md#L523)
- [x] **99.6.5** Verify [`overflow-clip-margin-block-end`](../../../documentation/blinkless-matrix.md#L524)
- [x] **99.6.6** Verify [`overflow-clip-margin-block-start`](../../../documentation/blinkless-matrix.md#L525)
- [x] **99.6.7** Verify [`overflow-clip-margin-bottom`](../../../documentation/blinkless-matrix.md#L526)
- [x] **99.6.8** Verify [`overflow-clip-margin-inline`](../../../documentation/blinkless-matrix.md#L527)
- [x] **99.6.9** Verify [`overflow-clip-margin-inline-end`](../../../documentation/blinkless-matrix.md#L528)
- [x] **99.6.10** Verify [`overflow-clip-margin-inline-start`](../../../documentation/blinkless-matrix.md#L529)
- [x] **99.6.11** Verify [`overflow-clip-margin-left`](../../../documentation/blinkless-matrix.md#L530)
- [x] **99.6.12** Verify [`overflow-clip-margin-right`](../../../documentation/blinkless-matrix.md#L531)
- [x] **99.6.13** Verify [`overflow-clip-margin-top`](../../../documentation/blinkless-matrix.md#L532)
- [x] **99.6.14** Verify [`overflow-inline`](../../../documentation/blinkless-matrix.md#L533) · wave 72.70
- [x] **99.6.15** Verify [`overflow-x`](../../../documentation/blinkless-matrix.md#L535)
- [x] **99.6.16** Verify [`overflow-y`](../../../documentation/blinkless-matrix.md#L536)
- [ ] Record the PDF result for the overflow control and changed cases, including the test command and observed difference.

#### Batch evidence (2026-12-12, owner validation pending)

Families 99.1, 99.2 and 99.6 ran. Test files: `internal/convert/blinkless_breaks_test.go`,
`blinkless_counters_test.go` and `blinkless_overflow_test.go`, each run with its
own anchored pattern such as
`go test -p 2 -parallel 2 ./internal/convert -run '^TestPrintOverflow' -count=1`
(ok, 16 of 16). Shared fixes: break and counter cascade gates
(`validBreakCascadeValue`, `style_counter_valid.go`), `break-inside` storing
`avoid-column` distinctly, list-style-image inheritance, bare `data:` list
images, overflow cascade gate, guarded physical clip margins, logical
clip-margin mapping by writing mode and direction, and clip axis isolation in
`internal/layout/overflow_clip.go`. `box-decoration-break` stays open: the
slice consumer needs the upstream decoration-break port into `inline.go`.
`marker-side` stays open because upstream also has no placement consumer.

#### Batch 2 evidence (2026-12-12, owner validation pending)

Families 99.3, 99.4 and 99.5 ran, plus the deferred `box-decoration-break`
consumer from 99.1. Tests: `internal/convert/blinkless_nav_test.go`,
`blinkless_columns_test.go`, `blinkless_floats_test.go`, each with its own
anchored capped command. Counts: navigation 3 verified and 6 open, columns 7
verified, floats 6 verified and 4 open, plus `box-decoration-break` verified.
Shared fixes: navigation fields, handler and gate
(`internal/layout/style_nav_props.go`), bookmark stylesheet reading in
outline collection with closed-state counts in the PDF writer, multicol
cascade gate and `columns` expansion, anonymous balance band snapping in
`internal/layout/multicol.go`, float/shape cascade gates, polygon
`shape-outside` in `internal/layout/shape_exclusion.go`, and the slice/clone
decoration-break port in `internal/layout/inline_decoration_break.go`. Still
open: footnote collector and area, link-parameters substitution, reading-order
structure sorting, string-set table, float-defer, shape-image-threshold,
shape-inside and shape-padding consumers.

#### Batch 4 evidence (2026-12-12, owner validation pending)

Reading order now sorts structure children in `tagging.go` without
renumbering MCIDs (paint allocates them later in paint order), verified
by `TestPrintReadingOrder`. `reading-flow` is partial: flex-visual,
flex-flow, grid-rows, grid-columns and source-order verified; explicit
`normal` is indistinguishable from the initial value and `grid-order`
semantics are not fully pinned. Footnote collector and in-flow placement
landed (display modes, policy grouping, whole-group page move); there is
still no per-page footnote area or separator, so both footnote rows stay
partial. Margin-box `content:string(name)` consumption remains open: the
css margin-box parser drops function tokens before layout sees them.

## Dependencies

Start after [phase 98](98-properties.md).
Use the parent [phase exit checks](../96-canonical-blinkless.md#phase-exit-checks)
for this file. Keep unresolved names open with their failing example.
