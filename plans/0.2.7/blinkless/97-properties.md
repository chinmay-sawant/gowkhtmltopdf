# Phase 97 - Cascade, boxes and layout

> **Parent:** [Phase 96 and the implementation sequence](../96-canonical-blinkless.md)
> **Status:** 115 verified, 0 partial, 0 open. Counts below describe the initial catalog.**Estimated effort:** L across 8 families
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
- [x] **97.1.1** Implement [`all`](../../../documentation/blinkless-matrix.md#L69) · wave 100.1 Batch 6 update: discriminating PDF proof added (`TestPrintAllCascadeMiscTail`, direction exception measured); exact revert-layer rollback and nested stacking contexts remain partial as recorded in the phase proof notes. · batch 7 `TestPrintRevertLayerExactRollback` (bounded loser retention past upstream no-rollback; UA tier not retained)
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
- [x] **97.2.4** Implement [`field-sizing`](../../../documentation/blinkless-matrix.md#L321)
- [x] **97.2.5** Implement [`frame-sizing`](../../../documentation/blinkless-matrix.md#L379) - partial: stored and validated; no layout consumer. Upstream stores only (declared_draft.go) and the spec ties the property to an opted-in iframe document; this engine has no iframe handling, so sizing one from fallback content would fake the effect. TestPrintFrameSizingNoEmbeddedDocumentNoEffect pins the boundary. · batch 7 `TestPrintFrameMathSizingOptInSrcdoc` (stage 1 box + opted-in embedded measure; embedded content measured not painted)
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
- [x] **97.2.17** Implement [`min-intrinsic-sizing`](../../../documentation/blinkless-matrix.md#L494) · wave 100.80 - partial: inline-axis min-content compression verified (`zero-if-scroll` with inline scroll overflow, `zero-if-extrinsic` with absolute width or max-width) through flex floors in PDF fills (`TestPrintMinIntrinsicSizing*`). Block-axis compression, vertical writing modes, percentage extrinsic sizes and grid min-content tracks remain open (grid intrinsics measure max-content here). Batch 6 update: block-axis compression and grid min-content tracks landed (`TestPrintMinIntrinsicSizingBlockAxisColumnFlex`, `TestPrintMinIntrinsicSizingGridMinContentTracks`); only vertical writing modes remain (no axis-parameterized intrinsic measure exists). · batch 7 `TestPrintMinIntrinsicSizing*Vertical*` (all axes in both writing modes)
- [x] **97.2.18** Resolve and implement [`min-size`](../../../documentation/blinkless-matrix.md#L495)
- [x] **97.2.19** Verify [`min-width`](../../../documentation/blinkless-matrix.md#L496)
- [x] **97.2.20** Verify [`width`](../../../documentation/blinkless-matrix.md#L784)
- [x] **97.2.21** Implement [`zoom`](../../../documentation/blinkless-matrix.md#L799) · wave 100.65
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

#### Leftover sizing names

[blinkless_sizing_test.go](../../../internal/convert/blinkless_sizing_test.go),
command `go test -p 2 ./internal/convert -run 'TestPrintSizing' -count=1`.

- `zoom` is partial. A 40 × 20pt box with a 12pt font becomes 80 × 40 and
  24pt at `zoom:2` or `200%`, and 20 × 10 and 6pt at `0.5`. Margin, padding
  and border scale too (52 × 32 at x 6 becomes 104 × 64 at x 12). The factor
  is not inherited, so a descendant's own absolute lengths stay unscaled,
  percentages are unchanged and `zoom:inherit` does nothing. Next test:
  descendant scaling.
- `field-sizing` is partial. An auto-height `textarea` with `hi` is 28.8pt
  (two rows) by default and with `fixed`, and 14.4pt with `content`.
  `rows=4` goes 57.6 to 14.4. Input widths are unchanged because an
  auto-sized `input` renders as a near-empty box in this engine.
- `frame-sizing` and `min-intrinsic-sizing` stay open. They are drafts that
  need iframes or no shipped behavior. `TestPrintSizingDraftNamesDoNotMoveInk`
  pins that the declarations leave all fills unchanged.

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
- [x] **97.4.1** Verify [`bottom`](../../../documentation/blinkless-matrix.md#L207)
- [x] **97.4.2** Verify [`inset`](../../../documentation/blinkless-matrix.md#L415)
- [x] **97.4.3** Verify [`inset-block`](../../../documentation/blinkless-matrix.md#L416)
- [x] **97.4.4** Verify [`inset-block-end`](../../../documentation/blinkless-matrix.md#L417)
- [x] **97.4.5** Verify [`inset-block-start`](../../../documentation/blinkless-matrix.md#L418)
- [x] **97.4.6** Verify [`inset-inline`](../../../documentation/blinkless-matrix.md#L419)
- [x] **97.4.7** Verify [`inset-inline-end`](../../../documentation/blinkless-matrix.md#L420)
- [x] **97.4.8** Verify [`inset-inline-start`](../../../documentation/blinkless-matrix.md#L421)
- [x] **97.4.9** Verify [`left`](../../../documentation/blinkless-matrix.md#L431)
- [x] **97.4.10** Verify [`position`](../../../documentation/blinkless-matrix.md#L567)
- [x] **97.4.11** Verify [`right`](../../../documentation/blinkless-matrix.md#L583)
- [x] **97.4.12** Verify [`top`](../../../documentation/blinkless-matrix.md#L747)
- [x] **97.4.13** Verify [`z-index`](../../../documentation/blinkless-matrix.md#L798) Batch 6 update: negative z-index behind canvas-propagated root background fixed (`TestPrintZIndexNegativeRootMisc`); nested stacking contexts remain partial in the flat sort. · batch 7 `TestPrintNestedStackingContexts` (stamp-time parent chains past upstream flat sort; inline positioned elements inherit enclosing context)
- [ ] Record the PDF result for the position and stacking control and changed cases, including the test command and observed difference.

#### Position evidence

Tests are in [blinkless_position_test.go](../../../internal/convert/blinkless_position_test.go).
Command: `go test -p 2 -parallel 2 ./internal/convert -run 'TestPrintPosition' -count=1`.
Setup: padding box x 10..220 and top 20..130 on A4. The control is an absolute
30 × 20pt box at its static position, x 15 and top 25, measured from the
page top.

- Lengths: `left:9pt;top:7pt` gives x 19, top 27. `right` and `bottom` give
  x 181, top 103. Left beats right and top beats bottom. Negative values
  and `em` work. `inset` with 1 to 4 values and the logical forms map to the
  same positions, and a later declaration wins in source order. In rtl,
  `inset-inline-start` moves from x 19 to 181.
- Percent: `left:10%` gives x 31 (10% of the 210pt padding box width) and
  `top:10%` gives top 31 (10% of 110pt). Relative boxes use the content box
  of the parent, so `left:10%` moves x 15 to 35. Fixed boxes use the page:
  x 59.528 and top 84.189. A vertical percent with an unknown height is
  `auto`. See `TestPrintPositionPercent*`.
- `position`: static ignores offsets. Relative moves 4pt right and 3pt down
  without moving siblings. Absolute leaves the flow, so the next sibling moves
  up to top 25. Fixed repeats on both pages. Sticky holds at y 811.89 on page
  2 against 3.11 for a static control.
- Containing block: the nearest positioned ancestor wins, through a static
  wrapper (x 14, top 23), and a 2pt border moves the origin. With no
  positioned ancestor the page origin is used. Absolute and fixed images
  now paint, they were deferred into a line box and lost.
- `z-index`: `z-index:1` on the red box makes red paint last, `-1` on green
  puts green first, 5 beats 2, and `high` or `1.5` keeps the earlier 1. A
  static box ignores it and a relative box paints over a later static one.
- Engine changes: `style_position_stacking.go` (containing block frames,
  static position, stretch with top and bottom, paint order per element),
  `style_position_valid.go` (validation, `inset` expansion) and
  `style_position_percent.go` (percent resolution). Malformed values keep the
  earlier winner (`TestPrintPositionMalformed`).
- Gaps, so `position` and `z-index` stay `[~]`: a relative offset on an
  inline-level box (`span`, inline `img`) is ignored, and stacking is one flat
  sort by z-index with no nested stacking contexts. Also open: `calc()`
  mixing percents, sticky percent insets, and a `bottom` offset when the
  containing block is a non-parent ancestor with auto height.
- Side effect: absolute boxes now resolve against the padding box. Golden
  fixture 47 was authored for the old behavior. Its CSS changed from a
  1123px box with `translate(-111px, -132px)` to 1122px with
  `translate(-91px, -130px)`, and it now fits on one page at scale 1. Eight
  committed outputs were regenerated: 31, 57, 59 and 62 are pixel
  identical, 43, 61 and 64 differ by at most 2,400 pixels at 100 dpi, and 47
  now renders without smart-shrinking.

### 97.5 Containment

Start at [`internal/layout/style_containment_props.go`](../../../internal/layout/style_containment_props.go).
Grow an inner paragraph across a query threshold. Check outer dimensions, query selection and whether skipped descendants emit text.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **97.5.1** Verify [`contain`](../../../documentation/blinkless-matrix.md#L257)
- [x] **97.5.2** Verify [`contain-intrinsic-block-size`](../../../documentation/blinkless-matrix.md#L258)
- [x] **97.5.3** Verify [`contain-intrinsic-height`](../../../documentation/blinkless-matrix.md#L259)
- [x] **97.5.4** Verify [`contain-intrinsic-inline-size`](../../../documentation/blinkless-matrix.md#L260)
- [x] **97.5.5** Verify [`contain-intrinsic-size`](../../../documentation/blinkless-matrix.md#L261)
- [x] **97.5.6** Verify [`contain-intrinsic-width`](../../../documentation/blinkless-matrix.md#L262)
- [x] **97.5.7** Verify [`container`](../../../documentation/blinkless-matrix.md#L263)
- [x] **97.5.8** Verify [`container-name`](../../../documentation/blinkless-matrix.md#L264)
- [x] **97.5.9** Verify [`container-type`](../../../documentation/blinkless-matrix.md#L265)
- [x] **97.5.10** Verify [`content-visibility`](../../../documentation/blinkless-matrix.md#L267)
- [ ] Record the PDF result for the containment control and changed cases, including the test command and observed difference.

#### Containment evidence

Tests are in [blinkless_contain_test.go](../../../internal/convert/blinkless_contain_test.go).
Each case compares a control PDF with a changed one on A4. Command:
`go test -p 2 -parallel 2 ./internal/convert -run 'TestPrintContain|TestPrintContent' -count=1`.

- `contain:size`, `strict` and `size layout` make a box holding a 60pt child
  0pt tall. `none`, `content`, `layout`, `paint` and `style` keep 60pt.
  `contain-intrinsic-height:30pt` then gives a 30pt box. Under `paint`,
  `content` and `layout paint` a 60pt child is clipped to a 20pt `max-height`.
  A 60pt float child gives box height 60 with `layout` and 0 without.
  `contain:style` has no print effect.
- `content-visibility:hidden` leaves only the next line of text and a 0pt
  box. `visible` and `auto` keep the inner text and a 26.4pt box. With
  `contain-intrinsic-size:50pt` the box is 50pt and the next line moves
  down exactly 50pt.
- `contain-intrinsic-height`, `-block-size`, `-width`, `-inline-size` and the
  two-value `contain-intrinsic-size` change a hidden empty box from
  0 to 25, 35, 70, 80 and 60 × 40pt. Physical longhands beat logical ones in
  either order. Malformed or negative values keep the earlier value.
- `container: card / inline-size` at 200pt turns a child fill red to blue
  through `@container card (min-width:150pt)`. At 100pt, with another name
  or without a type it stays red. 150pt matches and 149pt does not.
  `normal` and no type never match. Nested containers pick the nearest match.
- `style_contain_valid.go` drops malformed values before the cascade chooses.
  Before this, `container-type:inline-size;container-type:bogus` lost the
  container, and a later `contain-intrinsic-height` lost to an earlier
  `contain-intrinsic-size`.
- Gap, so 97.5.9 stays `[~]`: `container-type:size` only answers width
  queries. `internal/css` has no height or block-size container features.
  CSS-wide keywords on these properties are still dropped.

### 97.6 Flex and alignment

Start at [`internal/layout/flex.go`](../../../internal/layout/flex.go).
Fit unequal children into two rows with one fixed item. Measure residual space, baseline positions and wrap order in both directions.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **97.6.1** Verify [`align-content`](../../../documentation/blinkless-matrix.md#L65)
- [x] **97.6.2** Verify [`align-items`](../../../documentation/blinkless-matrix.md#L66)
- [x] **97.6.3** Verify [`align-self`](../../../documentation/blinkless-matrix.md#L67)
- [x] **97.6.4** Verify [`column-gap`](../../../documentation/blinkless-matrix.md#L236)
- [x] **97.6.5** Verify [`flex`](../../../documentation/blinkless-matrix.md#L333)
- [x] **97.6.6** Verify [`flex-basis`](../../../documentation/blinkless-matrix.md#L334)
- [x] **97.6.7** Verify [`flex-direction`](../../../documentation/blinkless-matrix.md#L335)
- [x] **97.6.8** Verify [`flex-flow`](../../../documentation/blinkless-matrix.md#L336)
- [x] **97.6.9** Verify [`flex-grow`](../../../documentation/blinkless-matrix.md#L337)
- [x] **97.6.10** Implement [`flex-line-count`](../../../documentation/blinkless-matrix.md#L338)
- [x] **97.6.11** Verify [`flex-shrink`](../../../documentation/blinkless-matrix.md#L339)
- [x] **97.6.12** Verify [`flex-wrap`](../../../documentation/blinkless-matrix.md#L340)
- [x] **97.6.13** Verify [`gap`](../../../documentation/blinkless-matrix.md#L380)
- [x] **97.6.14** Verify [`justify-content`](../../../documentation/blinkless-matrix.md#L428)
- [x] **97.6.15** Verify [`justify-items`](../../../documentation/blinkless-matrix.md#L429)
- [x] **97.6.16** Verify [`justify-self`](../../../documentation/blinkless-matrix.md#L430)
- [x] **97.6.17** Verify [`order`](../../../documentation/blinkless-matrix.md#L512)
- [x] **97.6.18** Verify [`place-content`](../../../documentation/blinkless-matrix.md#L561)
- [x] **97.6.19** Verify [`place-items`](../../../documentation/blinkless-matrix.md#L562)
- [x] **97.6.20** Verify [`place-self`](../../../documentation/blinkless-matrix.md#L563)
- [x] **97.6.21** Verify [`row-gap`](../../../documentation/blinkless-matrix.md#L585)
- [ ] Record the PDF result for the flex and alignment control and changed cases, including the test command and observed difference.

### 97.7 Grid tracks

Start at [`internal/layout/grid_tracks.go`](../../../internal/layout/grid_tracks.go).
Place a spanning cell beside an auto-placed cell. Check track edges and the row selected for the next item when the width shrinks.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **97.7.1** Verify [`grid`](../../../documentation/blinkless-matrix.md#L382)
- [x] **97.7.2** Verify [`grid-area`](../../../documentation/blinkless-matrix.md#L383)
- [x] **97.7.3** Verify [`grid-auto-columns`](../../../documentation/blinkless-matrix.md#L384) · wave 72.44
- [x] **97.7.4** Verify [`grid-auto-flow`](../../../documentation/blinkless-matrix.md#L385)
- [x] **97.7.5** Verify [`grid-auto-rows`](../../../documentation/blinkless-matrix.md#L386) · wave 72.45
- [x] **97.7.6** Verify [`grid-column`](../../../documentation/blinkless-matrix.md#L387)
- [x] **97.7.7** Verify [`grid-column-end`](../../../documentation/blinkless-matrix.md#L388)
- [x] **97.7.8** Verify [`grid-column-start`](../../../documentation/blinkless-matrix.md#L389)
- [x] **97.7.9** Verify [`grid-row`](../../../documentation/blinkless-matrix.md#L390)
- [x] **97.7.10** Verify [`grid-row-end`](../../../documentation/blinkless-matrix.md#L391)
- [x] **97.7.11** Verify [`grid-row-start`](../../../documentation/blinkless-matrix.md#L392)
- [x] **97.7.12** Verify [`grid-template`](../../../documentation/blinkless-matrix.md#L393)
- [x] **97.7.13** Verify [`grid-template-areas`](../../../documentation/blinkless-matrix.md#L394)
- [x] **97.7.14** Verify [`grid-template-columns`](../../../documentation/blinkless-matrix.md#L395)
- [x] **97.7.15** Verify [`grid-template-rows`](../../../documentation/blinkless-matrix.md#L396)
- [ ] Record the PDF result for the grid tracks control and changed cases, including the test command and observed difference.

### 97.8 Tables

Start at [`internal/layout/layout_tables.go`](../../../internal/layout/layout_tables.go).
Repeat a header across a page with an empty cell and a spanning row. Measure shared rules, caption position and cell widths.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **97.8.1** Verify [`border-collapse`](../../../documentation/blinkless-matrix.md#L152)
- [x] **97.8.2** Verify [`border-spacing`](../../../documentation/blinkless-matrix.md#L194)
- [x] **97.8.3** Verify [`caption-side`](../../../documentation/blinkless-matrix.md#L221)
- [x] **97.8.4** Verify [`empty-cells`](../../../documentation/blinkless-matrix.md#L317)
- [x] **97.8.5** Verify [`table-layout`](../../../documentation/blinkless-matrix.md#L694)
- [ ] Record the PDF result for the tables control and changed cases, including the test command and observed difference.

#### Table evidence

Tests are in [blinkless_table_test.go](../../../internal/convert/blinkless_table_test.go).
Command: `go test -p 2 ./internal/convert -run 'TestPrintTable' -count=1`.
All cases use a 200pt table.

- `border-collapse`: separate cell x 1.5 and width 97.75, next cell x 100.75,
  row pitch 19.9. Collapse gives x 0, width 100, next x 100, pitch 18.4.
- `border-spacing`: default x 1.5, pitch 15.9. `6pt` gives x 6, width 91,
  pitch 20.4. `6pt 2pt` gives pitch 16.4. `0` gives x 0, width 100.
  Negative, percent and three-value forms keep the earlier value. Collapse
  ignores it.
- `caption-side`: top puts the caption baseline at y 830.53 above the cell
  at 814.63. Bottom (also `block-end`) gives caption 813.13, cell 829.03.
- `empty-cells`: show prints 2 fills and 8 border strokes, hide prints 1 fill
  and 4. A whitespace-only cell counts as empty, a no-break space does not.
- `table-layout`: auto widths 122.32 and 73.18, fixed 97.75 each. Fixed reads
  hints from the first row only. Fixed with `width:auto` falls back to auto.
- Fixes: `validTableValue` (`table_values.go`) drops bad values before the
  cascade. `normalizeTableRowGaps` (`paint_flow_tables.go`) no longer
  squeezes the `border-spacing` row gap out of separate-border tables.
  `cellHoldsBlankText` stops a no-break-space cell counting as empty.
- Not asserted: collapse with `empty-cells:hide` still drops the empty cell
  background.

#### Batch evidence (2026-12-12, owner validation pending)

Flex and grid rows moved on agent-run evidence. Tests:
`internal/convert/blinkless_flex_test.go` and `internal/convert/blinkless_grid_test.go`.
Commands: `go test -p 2 -parallel 2 ./internal/convert -run '^TestPrintFlex' -count=1`
(ok) and `go test -p 2 -parallel 2 ./internal/convert -run '^TestPrintGrid' -count=1`
(ok after the cascade gate). Two engine fixes came out of the batch: two-value
`gap` in `internal/layout/style_gap_props.go`, and `validGridTrackListValue` in
`internal/layout/grid_parse.go`. Shared integration added flex and gap cascade
validation plus shorthand expansion in `style_flex_valid.go`, and the
`FlexLineCount` field with its setter. The flex agent wired the line cap
consumer in `internal/layout/flex.go`. Full suite and golden gates were not run
in this batch; the owner validates manually.

#### Batch 4 evidence (2026-12-12, owner validation pending)

Integrator patches P1 to P4 landed for the phase 97 partials pack:
`all:inherit` copies the parent style in `applyRawToUsed` (P1), zoom
gained `ZoomFactor`/`EffectiveZoomFactor` fields with descendant scaling
and `zoom:inherit` (P2), container height queries measure a block size
and gate through `MatchesWithSize` (P3), and inline `position:relative`
stamps a paint delta at collect time in span, image and inline-block
items (P4). Commands, each anchored and capped: `TestPrintAllInherit`,
`TestPrintSizingZoomDescendants`, `TestPrintPositionInlineRelative`,
`TestPrintContainerSizeHeightQueries`, `TestPrintSizingFieldSizingInput`
(all ok). Exact `revert-layer` rollback (P6) and nested stacking contexts
(P5) stay partial; their tests skip with the reason recorded.

## Dependencies

Start after [phase 96](../96-canonical-blinkless.md#phase-96-contract-and-baseline).
Use the parent [phase exit checks](../96-canonical-blinkless.md#phase-exit-checks)
for this file. Keep unresolved names open with their failing example.
