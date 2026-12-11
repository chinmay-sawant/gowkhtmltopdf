# Phase 97 - Cascade, boxes and layout

> **Parent:** [Phase 96 and the implementation sequence](../96-canonical-blinkless.md)
> **Status:** 46 verified, one partial, 68 open. Counts below describe the initial catalog.
> **Estimated effort:** L across 8 families
> **Priority:** P1

---

## Overview

Review 115 names. The starting [PDF catalog](../../0.2.6/catalog/mapping.json) lists
106 implemented and 7 unsupported. 2 have no exact match.

## Executive summary

Each property links to its Blinkless values, source and tests. Use the family
experiment below with only that declaration changed. Apply the
[evidence rules](../96-canonical-blinkless.md#evidence-for-one-property)
before checking its row. A wave reference gives the earlier list size and item index.

## Phase 97: Cascade, boxes and layout

### 97.1 Cascade and visibility

Start at [`internal/layout/style_cascade.go`](../../../internal/layout/style_cascade.go).
Override a parent color inside a hidden block, then reset the child. Compare reserved space, painted ink and the winning print declaration.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [~] **97.1.1** Implement [`all`](../../../documentation/blinkless-matrix.md#L69) · wave 100.1
- [x] **97.1.2** Verify [`color`](../../../documentation/blinkless-matrix.md#L229)
- [x] **97.1.3** Verify [`color-adjust`](../../../documentation/blinkless-matrix.md#L230)
- [x] **97.1.4** Verify [`color-scheme`](../../../documentation/blinkless-matrix.md#L233)
- [x] **97.1.5** Verify [`display`](../../../documentation/blinkless-matrix.md#L314)
- [x] **97.1.6** Verify [`print-color-adjust`](../../../documentation/blinkless-matrix.md#L574)
- [x] **97.1.7** Verify [`visibility`](../../../documentation/blinkless-matrix.md#L771)
- [ ] Record the PDF result for the cascade and visibility control and changed cases, including the test command and observed difference.

#### Phase 96 pilot

The `all` row is partial. `internal/layout/style_reset.go:41` drops weaker
winners for literal `initial` and `unset`. Inheritance at `internal/layout/style.go:925`
sets ResolvedStyle.Color, read by `internal/layout/inline_paint.go:136`.
TestAllResetCascade and TestInvoicePaintControls passed. The total changed
from red to #164a80. The layout package still needs inheritance of explicit
non-inherited fields for `all: inherit` and rollback tests for revert keywords.

[Commands and gate results](../96-canonical-blinkless.md#pilot-evidence-and-production-decision)

#### Color and visibility evidence

[PDF test commands](../96-canonical-blinkless.md#phase-97-verification)
use [blinkless_box_test.go](../../../internal/convert/blinkless_box_test.go#L213).

- TestPrintColorPolicy checks both aliases under disabled background printing.
  Exact prints one red fill and economy prints none. Both names enter the same
  cascade at `internal/layout/style_cascade.go:734`. Invalid values preserve the
  earlier winner. `background_image.go:27` reads ColorAdjust.
- TestPrintCascadeInk checks inherited red, child blue, dark root canvas and
  text channels of 0.91. See `style_properties.go:1226` and `paint.go:182`.
- TestPrintVisibility checks that hidden keeps 32pt before the next line
  and none removes that space. TestPrintHiddenContent checks block, table,
  image and SVG paint while a visible descendant still prints. The background
  gate at `layout_chrome.go:430` runs after descendant clipping.

### 97.2 Dimensions and intrinsic sizes

Start at [`internal/layout/style_logical_box.go`](../../../internal/layout/style_logical_box.go).
Fit a 96px square in a constrained cell. Compare used width and height, intrinsic fallback and the page scale with smart shrinking on and off.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **97.2.1** Verify [`aspect-ratio`](../../../documentation/blinkless-matrix.md#L90) · wave 72.71
- [x] **97.2.2** Verify [`block-size`](../../../documentation/blinkless-matrix.md#L115)
- [x] **97.2.3** Verify [`box-sizing`](../../../documentation/blinkless-matrix.md#L216)
- [ ] **97.2.4** Implement [`field-sizing`](../../../documentation/blinkless-matrix.md#L321)
- [ ] **97.2.5** Implement [`frame-sizing`](../../../documentation/blinkless-matrix.md#L379)
- [x] **97.2.6** Verify [`height`](../../../documentation/blinkless-matrix.md#L398)
- [x] **97.2.7** Verify [`inline-size`](../../../documentation/blinkless-matrix.md#L412)
- [x] **97.2.8** Implement [`inline-sizing`](../../../documentation/blinkless-matrix.md#L413) · wave 100.8
- [x] **97.2.9** Verify [`max-block-size`](../../../documentation/blinkless-matrix.md#L485)
- [x] **97.2.10** Verify [`max-height`](../../../documentation/blinkless-matrix.md#L486)
- [x] **97.2.11** Verify [`max-inline-size`](../../../documentation/blinkless-matrix.md#L487)
- [x] **97.2.12** Resolve and implement [`max-size`](../../../documentation/blinkless-matrix.md#L489)
- [x] **97.2.13** Verify [`max-width`](../../../documentation/blinkless-matrix.md#L490)
- [x] **97.2.14** Verify [`min-block-size`](../../../documentation/blinkless-matrix.md#L491)
- [x] **97.2.15** Verify [`min-height`](../../../documentation/blinkless-matrix.md#L492)
- [x] **97.2.16** Verify [`min-inline-size`](../../../documentation/blinkless-matrix.md#L493)
- [ ] **97.2.17** Implement [`min-intrinsic-sizing`](../../../documentation/blinkless-matrix.md#L494) · wave 100.80
- [x] **97.2.18** Resolve and implement [`min-size`](../../../documentation/blinkless-matrix.md#L495)
- [x] **97.2.19** Verify [`min-width`](../../../documentation/blinkless-matrix.md#L496)
- [x] **97.2.20** Verify [`width`](../../../documentation/blinkless-matrix.md#L784)
- [ ] **97.2.21** Implement [`zoom`](../../../documentation/blinkless-matrix.md#L799) · wave 100.65
- [ ] Record the PDF result for the dimensions and intrinsic sizes control and changed cases, including the test command and observed difference.

#### Dimension evidence

[TestPrintBoxSizes](../../../internal/convert/blinkless_box_test.go#L46)
compares each declaration with an unchanged control on A4. The 96px
border box measures 72pt. A 2:1 box at that width measures 36pt high.
`style_properties.go:857` maps logical dimensions onto the physical setters.

- `internal/layout/style_size_shorthand.go:24` chooses the physical axes.
  `style_cascade.go:800` expands a valid pair before winner selection.
  TestPhysicalSizeShorthands compares both writing modes and malformed pairs.
  The minimum changed 24 × 20pt to 48 × 32pt. The maximum changed
  96 × 64pt to 48 × 32pt. TestPrintImageMaxSize found widths of 60pt and
  30pt in opposite orders. The 3:2 image kept its ratio under both limits.
- `style_properties.go:177` writes ResolvedStyle.InlineSizing.
  `style_cascade.go:312` inherits it and `inline_paint.go:1942` computes the
  decoration rectangle. TestPrintInlineSizing measured a 14pt normal fill
  and 32pt stretch fill in a 40pt line with 3pt and 5pt margins. Text and
  baseline matched. The [matrix](../../../documentation/compatibility-matrix.md#21-box-model)
  and [mapping](../../0.2.6/catalog/mapping.json) record the supported values.

[Commands and results](../96-canonical-blinkless.md#phase-97-verification)

### 97.3 Logical edges

Start at [`internal/layout/style_logical_box.go`](../../../internal/layout/style_logical_box.go).
Label all four edges of an asymmetric block. Reverse writing direction and compare the physical content rectangle and adjoining margins.

- [x] Define the accepted values and expected output for this family in a table-driven test.
- [x] **97.3.1** Verify [`margin`](../../../documentation/blinkless-matrix.md#L447)
- [x] **97.3.2** Verify [`margin-block`](../../../documentation/blinkless-matrix.md#L448)
- [x] **97.3.3** Verify [`margin-block-end`](../../../documentation/blinkless-matrix.md#L449)
- [x] **97.3.4** Verify [`margin-block-start`](../../../documentation/blinkless-matrix.md#L450)
- [x] **97.3.5** Verify [`margin-bottom`](../../../documentation/blinkless-matrix.md#L451)
- [x] **97.3.6** Verify [`margin-inline`](../../../documentation/blinkless-matrix.md#L453)
- [x] **97.3.7** Verify [`margin-inline-end`](../../../documentation/blinkless-matrix.md#L454)
- [x] **97.3.8** Verify [`margin-inline-start`](../../../documentation/blinkless-matrix.md#L455)
- [x] **97.3.9** Verify [`margin-left`](../../../documentation/blinkless-matrix.md#L456)
- [x] **97.3.10** Verify [`margin-right`](../../../documentation/blinkless-matrix.md#L457)
- [x] **97.3.11** Verify [`margin-top`](../../../documentation/blinkless-matrix.md#L458)
- [x] **97.3.12** Verify [`margin-trim`](../../../documentation/blinkless-matrix.md#L459)
- [x] **97.3.13** Verify [`padding`](../../../documentation/blinkless-matrix.md#L543)
- [x] **97.3.14** Verify [`padding-block`](../../../documentation/blinkless-matrix.md#L544)
- [x] **97.3.15** Verify [`padding-block-end`](../../../documentation/blinkless-matrix.md#L545)
- [x] **97.3.16** Verify [`padding-block-start`](../../../documentation/blinkless-matrix.md#L546)
- [x] **97.3.17** Verify [`padding-bottom`](../../../documentation/blinkless-matrix.md#L547)
- [x] **97.3.18** Verify [`padding-inline`](../../../documentation/blinkless-matrix.md#L548)
- [x] **97.3.19** Verify [`padding-inline-end`](../../../documentation/blinkless-matrix.md#L549)
- [x] **97.3.20** Verify [`padding-inline-start`](../../../documentation/blinkless-matrix.md#L550)
- [x] **97.3.21** Verify [`padding-left`](../../../documentation/blinkless-matrix.md#L551)
- [x] **97.3.22** Verify [`padding-right`](../../../documentation/blinkless-matrix.md#L552)
- [x] **97.3.23** Verify [`padding-top`](../../../documentation/blinkless-matrix.md#L553)
- [x] Record the PDF result for the logical edges control and changed cases, including the test command and observed difference.

[TestPrintBoxEdges](../../../internal/convert/blinkless_box_test.go#L110)
checks 22 spellings with and without each declaration in both directions.
The four physical edges measured 2, 3, 4 and 5pt clockwise from the top.
Logical inline start and end reversed in RTL. The control measured zero on
every side. See `internal/layout/style_logical_axes.go:3` and `:30`.
TestPrintMarginTrim removed the first 5pt top margin while keeping the
20pt block height via `internal/layout/layout_flow.go:676`.
[Commands and results](../96-canonical-blinkless.md#phase-97-verification)

### 97.4 Position and stacking

Start at [`internal/layout/paint_order.go`](../../../internal/layout/paint_order.go).
Overlap two labelled positioned siblings in a padded containing block. Check offsets, visible top color and link bounds after a page break.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [ ] **97.4.1** Verify [`bottom`](../../../documentation/blinkless-matrix.md#L207)
- [ ] **97.4.2** Verify [`inset`](../../../documentation/blinkless-matrix.md#L415)
- [ ] **97.4.3** Verify [`inset-block`](../../../documentation/blinkless-matrix.md#L416)
- [ ] **97.4.4** Verify [`inset-block-end`](../../../documentation/blinkless-matrix.md#L417)
- [ ] **97.4.5** Verify [`inset-block-start`](../../../documentation/blinkless-matrix.md#L418)
- [ ] **97.4.6** Verify [`inset-inline`](../../../documentation/blinkless-matrix.md#L419)
- [ ] **97.4.7** Verify [`inset-inline-end`](../../../documentation/blinkless-matrix.md#L420)
- [ ] **97.4.8** Verify [`inset-inline-start`](../../../documentation/blinkless-matrix.md#L421)
- [ ] **97.4.9** Verify [`left`](../../../documentation/blinkless-matrix.md#L431)
- [ ] **97.4.10** Verify [`position`](../../../documentation/blinkless-matrix.md#L567)
- [ ] **97.4.11** Verify [`right`](../../../documentation/blinkless-matrix.md#L583)
- [ ] **97.4.12** Verify [`top`](../../../documentation/blinkless-matrix.md#L747)
- [ ] **97.4.13** Verify [`z-index`](../../../documentation/blinkless-matrix.md#L798)
- [ ] Record the PDF result for the position and stacking control and changed cases, including the test command and observed difference.

### 97.5 Containment

Start at [`internal/layout/style_containment_props.go`](../../../internal/layout/style_containment_props.go).
Grow an inner paragraph across a query threshold. Check outer dimensions, query selection and whether skipped descendants emit text.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [ ] **97.5.1** Verify [`contain`](../../../documentation/blinkless-matrix.md#L257)
- [ ] **97.5.2** Verify [`contain-intrinsic-block-size`](../../../documentation/blinkless-matrix.md#L258)
- [ ] **97.5.3** Verify [`contain-intrinsic-height`](../../../documentation/blinkless-matrix.md#L259)
- [ ] **97.5.4** Verify [`contain-intrinsic-inline-size`](../../../documentation/blinkless-matrix.md#L260)
- [ ] **97.5.5** Verify [`contain-intrinsic-size`](../../../documentation/blinkless-matrix.md#L261)
- [ ] **97.5.6** Verify [`contain-intrinsic-width`](../../../documentation/blinkless-matrix.md#L262)
- [ ] **97.5.7** Verify [`container`](../../../documentation/blinkless-matrix.md#L263)
- [ ] **97.5.8** Verify [`container-name`](../../../documentation/blinkless-matrix.md#L264)
- [ ] **97.5.9** Verify [`container-type`](../../../documentation/blinkless-matrix.md#L265)
- [ ] **97.5.10** Verify [`content-visibility`](../../../documentation/blinkless-matrix.md#L267)
- [ ] Record the PDF result for the containment control and changed cases, including the test command and observed difference.

### 97.6 Flex and alignment

Start at [`internal/layout/flex.go`](../../../internal/layout/flex.go).
Fit unequal children into two rows with one fixed item. Measure residual space, baseline positions and wrap order in both directions.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [ ] **97.6.1** Verify [`align-content`](../../../documentation/blinkless-matrix.md#L65)
- [ ] **97.6.2** Verify [`align-items`](../../../documentation/blinkless-matrix.md#L66)
- [ ] **97.6.3** Verify [`align-self`](../../../documentation/blinkless-matrix.md#L67)
- [ ] **97.6.4** Verify [`column-gap`](../../../documentation/blinkless-matrix.md#L236)
- [ ] **97.6.5** Verify [`flex`](../../../documentation/blinkless-matrix.md#L333)
- [ ] **97.6.6** Verify [`flex-basis`](../../../documentation/blinkless-matrix.md#L334)
- [ ] **97.6.7** Verify [`flex-direction`](../../../documentation/blinkless-matrix.md#L335)
- [ ] **97.6.8** Verify [`flex-flow`](../../../documentation/blinkless-matrix.md#L336)
- [ ] **97.6.9** Verify [`flex-grow`](../../../documentation/blinkless-matrix.md#L337)
- [ ] **97.6.10** Implement [`flex-line-count`](../../../documentation/blinkless-matrix.md#L338)
- [ ] **97.6.11** Verify [`flex-shrink`](../../../documentation/blinkless-matrix.md#L339)
- [ ] **97.6.12** Verify [`flex-wrap`](../../../documentation/blinkless-matrix.md#L340)
- [ ] **97.6.13** Verify [`gap`](../../../documentation/blinkless-matrix.md#L380)
- [ ] **97.6.14** Verify [`justify-content`](../../../documentation/blinkless-matrix.md#L428)
- [ ] **97.6.15** Verify [`justify-items`](../../../documentation/blinkless-matrix.md#L429)
- [ ] **97.6.16** Verify [`justify-self`](../../../documentation/blinkless-matrix.md#L430)
- [ ] **97.6.17** Verify [`order`](../../../documentation/blinkless-matrix.md#L512)
- [ ] **97.6.18** Verify [`place-content`](../../../documentation/blinkless-matrix.md#L561)
- [ ] **97.6.19** Verify [`place-items`](../../../documentation/blinkless-matrix.md#L562)
- [ ] **97.6.20** Verify [`place-self`](../../../documentation/blinkless-matrix.md#L563)
- [ ] **97.6.21** Verify [`row-gap`](../../../documentation/blinkless-matrix.md#L585)
- [ ] Record the PDF result for the flex and alignment control and changed cases, including the test command and observed difference.

### 97.7 Grid tracks

Start at [`internal/layout/grid_tracks.go`](../../../internal/layout/grid_tracks.go).
Place a spanning cell beside an auto-placed cell. Check track edges and the row selected for the next item when the width shrinks.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [ ] **97.7.1** Verify [`grid`](../../../documentation/blinkless-matrix.md#L382)
- [ ] **97.7.2** Verify [`grid-area`](../../../documentation/blinkless-matrix.md#L383)
- [ ] **97.7.3** Verify [`grid-auto-columns`](../../../documentation/blinkless-matrix.md#L384) · wave 72.44
- [ ] **97.7.4** Verify [`grid-auto-flow`](../../../documentation/blinkless-matrix.md#L385)
- [ ] **97.7.5** Verify [`grid-auto-rows`](../../../documentation/blinkless-matrix.md#L386) · wave 72.45
- [ ] **97.7.6** Verify [`grid-column`](../../../documentation/blinkless-matrix.md#L387)
- [ ] **97.7.7** Verify [`grid-column-end`](../../../documentation/blinkless-matrix.md#L388)
- [ ] **97.7.8** Verify [`grid-column-start`](../../../documentation/blinkless-matrix.md#L389)
- [ ] **97.7.9** Verify [`grid-row`](../../../documentation/blinkless-matrix.md#L390)
- [ ] **97.7.10** Verify [`grid-row-end`](../../../documentation/blinkless-matrix.md#L391)
- [ ] **97.7.11** Verify [`grid-row-start`](../../../documentation/blinkless-matrix.md#L392)
- [ ] **97.7.12** Verify [`grid-template`](../../../documentation/blinkless-matrix.md#L393)
- [ ] **97.7.13** Verify [`grid-template-areas`](../../../documentation/blinkless-matrix.md#L394)
- [ ] **97.7.14** Verify [`grid-template-columns`](../../../documentation/blinkless-matrix.md#L395)
- [ ] **97.7.15** Verify [`grid-template-rows`](../../../documentation/blinkless-matrix.md#L396)
- [ ] Record the PDF result for the grid tracks control and changed cases, including the test command and observed difference.

### 97.8 Tables

Start at [`internal/layout/layout_tables.go`](../../../internal/layout/layout_tables.go).
Repeat a header across a page with an empty cell and a spanning row. Measure shared rules, caption position and cell widths.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [ ] **97.8.1** Verify [`border-collapse`](../../../documentation/blinkless-matrix.md#L152)
- [ ] **97.8.2** Verify [`border-spacing`](../../../documentation/blinkless-matrix.md#L194)
- [ ] **97.8.3** Verify [`caption-side`](../../../documentation/blinkless-matrix.md#L221)
- [ ] **97.8.4** Verify [`empty-cells`](../../../documentation/blinkless-matrix.md#L317)
- [ ] **97.8.5** Verify [`table-layout`](../../../documentation/blinkless-matrix.md#L694)
- [ ] Record the PDF result for the tables control and changed cases, including the test command and observed difference.

## Dependencies

Start after [phase 96](../96-canonical-blinkless.md#phase-96-contract-and-baseline).
Use the parent [phase exit checks](../96-canonical-blinkless.md#phase-exit-checks)
for this file. Keep unresolved names open with their failing example.
