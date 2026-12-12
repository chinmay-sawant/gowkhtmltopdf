# Phase 102 - Advanced layout and draft features

> **Parent:** [Phase 96 and the implementation sequence](../96-canonical-blinkless.md)
> **Status:** 131 verified, 0 partial, 0 open. Counts below describe the initial catalog.**Estimated effort:** XL across 7 families
> **Priority:** P3

---

## Overview

Review 131 names. The starting [PDF catalog](../../0.2.6/catalog/mapping.json) lists
4 implemented and 127 unsupported. 0 have no exact match.

## Executive summary

Each property links to its Blinkless values, source and tests. Use the family
experiment below with only that declaration changed. Apply the
[evidence rules](../96-canonical-blinkless.md#evidence-for-one-property)
before checking its row. A wave reference gives the earlier list size and item index.

## Phase 102: Advanced layout and draft features

### 102.1 Anchor placement

Start at [`internal/layout/layout.go`](../../../internal/layout/layout.go).
Place two same-named anchors in separate scopes near a page edge. Check the selected fallback rectangle and bounded behavior for cyclic references.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **102.1.1** Implement [`anchor-name`](../../../documentation/blinkless-matrix.md#L70)
- [x] **102.1.2** Implement [`anchor-scope`](../../../documentation/blinkless-matrix.md#L71)
- [x] **102.1.3** Implement [`position-anchor`](../../../documentation/blinkless-matrix.md#L568)
- [x] **102.1.4** Implement [`position-area`](../../../documentation/blinkless-matrix.md#L569)
- [x] **102.1.5** Implement [`position-try`](../../../documentation/blinkless-matrix.md#L570)
- [x] **102.1.6** Implement [`position-try-fallbacks`](../../../documentation/blinkless-matrix.md#L571) - partial: area and tactic entries verified; dashed-ident entries open (no @position-try rule store) · batch 6 `TestPrintPositionTailTryFallbacksDashedIdent` plus store test
- [x] **102.1.7** Implement [`position-try-order`](../../../documentation/blinkless-matrix.md#L572)
- [x] **102.1.8** Implement [`position-visibility`](../../../documentation/blinkless-matrix.md#L573) - partial: anchor-valid and no-overflow hiding verified; anchor-visible needs page assignment at layout time Batch 6 update: bounded nominal-page-band anchor-visible hiding landed (`TestPrintPositionTailAnchorVisible`); true page assignment remains unreachable at the hide decision point (anchor pass runs before pagination builds its page index). · batch 7 `TestPrintAnchorVisibleTruePages` (deferred hide at pagination seam; absolute only)
- [ ] Record the PDF result for the anchor placement control and changed cases, including the test command and observed difference.

### 102.2 Path placement and depth

Start at [`internal/layout/transform.go`](../../../internal/layout/transform.go).
Place a label halfway along a bent path or rotate a card in depth. Check tangent, projected corners, back-face visibility and bounded singular transforms.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **102.2.1** Implement [`backface-visibility`](../../../documentation/blinkless-matrix.md#L92)
- [x] **102.2.2** Implement [`offset`](../../../documentation/blinkless-matrix.md#L505)
- [x] **102.2.3** Implement [`offset-anchor`](../../../documentation/blinkless-matrix.md#L506)
- [x] **102.2.4** Implement [`offset-distance`](../../../documentation/blinkless-matrix.md#L507)
- [x] **102.2.5** Implement [`offset-path`](../../../documentation/blinkless-matrix.md#L508)
- [x] **102.2.6** Implement [`offset-position`](../../../documentation/blinkless-matrix.md#L509) - partial: resolver ray case verified; no PDF case · batch 6 `TestPrintPositionTailOffsetPositionPDF`
- [x] **102.2.7** Implement [`offset-rotate`](../../../documentation/blinkless-matrix.md#L510)
- [x] **102.2.8** Implement [`perspective`](../../../documentation/blinkless-matrix.md#L559)
- [x] **102.2.9** Implement [`perspective-origin`](../../../documentation/blinkless-matrix.md#L560)
- [x] **102.2.10** Implement [`transform-style`](../../../documentation/blinkless-matrix.md#L751) - partial: stored and validated; preserve-3d chains not composed (flat flattening only) · batch 6 `TestPrintPositionTailTransformStylePreserve3D` (bounded affine composition, no scene graph)
- [x] **102.2.11** Implement [`-webkit-backface-visibility`](../../../documentation/blinkless-matrix.md#L33)
- [x] **102.2.12** Implement [`-webkit-perspective`](../../../documentation/blinkless-matrix.md#L51) - partial: alias normalized and validated; PDF effect follows standard perspective, not separately asserted · batch 6 `TestPrintPositionTailWebkitPerspectiveAlias` (alias cascade mapping fixed)
- [x] **102.2.13** Implement [`-webkit-perspective-origin`](../../../documentation/blinkless-matrix.md#L52) - partial: alias normalized and validated; PDF effect follows standard perspective-origin, not separately asserted · batch 6 `TestPrintPositionTailWebkitPerspectiveOriginAlias`
- [x] **102.2.14** Implement [`-webkit-transform-style`](../../../documentation/blinkless-matrix.md#L57) - partial: alias normalized and validated; flat-only model like standard transform-style · batch 6 `TestPrintPositionTailWebkitTransformStyleAlias`
- [ ] Record the PDF result for the path placement and depth control and changed cases, including the test command and observed difference.

### 102.3 Corner shapes

Start at [`internal/layout/paint.go`](../../../internal/layout/paint.go).
Compare unequal scoop and bevel corners at two radii. Check the clipped fill, outline contour and mapping in vertical writing.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **102.3.1** Implement [`corner`](../../../documentation/blinkless-matrix.md#L270) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.2** Implement [`corner-block-end`](../../../documentation/blinkless-matrix.md#L271) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.3** Implement [`corner-block-end-shape`](../../../documentation/blinkless-matrix.md#L272) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.4** Implement [`corner-block-start`](../../../documentation/blinkless-matrix.md#L273) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.5** Implement [`corner-block-start-shape`](../../../documentation/blinkless-matrix.md#L274) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.6** Implement [`corner-bottom`](../../../documentation/blinkless-matrix.md#L275) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.7** Implement [`corner-bottom-left`](../../../documentation/blinkless-matrix.md#L276) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.8** Implement [`corner-bottom-left-shape`](../../../documentation/blinkless-matrix.md#L277) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.9** Implement [`corner-bottom-right`](../../../documentation/blinkless-matrix.md#L278) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.10** Implement [`corner-bottom-right-shape`](../../../documentation/blinkless-matrix.md#L279) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.11** Implement [`corner-bottom-shape`](../../../documentation/blinkless-matrix.md#L280) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.12** Implement [`corner-end-end`](../../../documentation/blinkless-matrix.md#L281) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.13** Implement [`corner-end-end-shape`](../../../documentation/blinkless-matrix.md#L282) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.14** Implement [`corner-end-start`](../../../documentation/blinkless-matrix.md#L283) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.15** Implement [`corner-end-start-shape`](../../../documentation/blinkless-matrix.md#L284) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.16** Implement [`corner-inline-end`](../../../documentation/blinkless-matrix.md#L285) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.17** Implement [`corner-inline-end-shape`](../../../documentation/blinkless-matrix.md#L286) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesA`
- [x] **102.3.18** Implement [`corner-inline-start`](../../../documentation/blinkless-matrix.md#L287) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.19** Implement [`corner-inline-start-shape`](../../../documentation/blinkless-matrix.md#L288) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.20** Implement [`corner-left`](../../../documentation/blinkless-matrix.md#L289) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.21** Implement [`corner-left-shape`](../../../documentation/blinkless-matrix.md#L290) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.22** Implement [`corner-right`](../../../documentation/blinkless-matrix.md#L291) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.23** Implement [`corner-right-shape`](../../../documentation/blinkless-matrix.md#L292) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.24** Implement [`corner-shape`](../../../documentation/blinkless-matrix.md#L293)
- [x] **102.3.25** Implement [`corner-start-end`](../../../documentation/blinkless-matrix.md#L294) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.26** Implement [`corner-start-end-shape`](../../../documentation/blinkless-matrix.md#L295) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.27** Implement [`corner-start-start`](../../../documentation/blinkless-matrix.md#L296) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.28** Implement [`corner-start-start-shape`](../../../documentation/blinkless-matrix.md#L297) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.29** Implement [`corner-top`](../../../documentation/blinkless-matrix.md#L298) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.30** Implement [`corner-top-left`](../../../documentation/blinkless-matrix.md#L299) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.31** Implement [`corner-top-left-shape`](../../../documentation/blinkless-matrix.md#L300) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.32** Implement [`corner-top-right`](../../../documentation/blinkless-matrix.md#L301) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.33** Implement [`corner-top-right-shape`](../../../documentation/blinkless-matrix.md#L302) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [x] **102.3.34** Implement [`corner-top-shape`](../../../documentation/blinkless-matrix.md#L303) - partial: paints through the shared corner-shape chrome path (fill and uniform solid border); per-name PDF case not run, corner-shape pillar verified · batch 6 `TestPrintCornerNamesB` (horizontal writing; logical map pinned at helper level)
- [ ] Record the PDF result for the corner shapes control and changed cases, including the test command and observed difference.

### 102.4 Advanced edges

Start at [`internal/layout/paint.go`](../../../internal/layout/paint.go).
Render asymmetric bevels and clipped border runs. Compare corner silhouettes, stroke endpoints and logical side mapping after rotation.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **102.4.1** Implement [`border-block-clip`](../../../documentation/blinkless-matrix.md#L126) · wave 72.22
- [x] **102.4.2** Implement [`border-block-end-clip`](../../../documentation/blinkless-matrix.md#L129) · wave 72.23
- [x] **102.4.3** Implement [`border-block-start-clip`](../../../documentation/blinkless-matrix.md#L135) · wave 72.24
- [x] **102.4.4** Implement [`border-bottom-clip`](../../../documentation/blinkless-matrix.md#L143) · wave 72.25
- [x] **102.4.5** Implement [`border-boundary`](../../../documentation/blinkless-matrix.md#L150) · wave 72.26 - partial: validator, storage and boundary-run geometry pinned; parent paint replacement not wired · batch 6 `TestPrintBorderBoundaryParentPaintsCurve` (grammar none|parent|display only)
- [x] **102.4.6** Implement [`border-clip`](../../../documentation/blinkless-matrix.md#L151) · wave 72.27
- [x] **102.4.7** Implement [`border-inline-clip`](../../../documentation/blinkless-matrix.md#L163) · wave 72.28
- [x] **102.4.8** Implement [`border-inline-end-clip`](../../../documentation/blinkless-matrix.md#L166) · wave 72.29
- [x] **102.4.9** Implement [`border-inline-start-clip`](../../../documentation/blinkless-matrix.md#L172) · wave 72.30
- [x] **102.4.10** Implement [`border-left-clip`](../../../documentation/blinkless-matrix.md#L180) · wave 72.31
- [x] **102.4.11** Implement [`border-limit`](../../../documentation/blinkless-matrix.md#L185) · wave 72.32
- [x] **102.4.12** Implement [`border-right-clip`](../../../documentation/blinkless-matrix.md#L188) · wave 72.33
- [x] **102.4.13** Implement [`border-shape`](../../../documentation/blinkless-matrix.md#L193) · wave 72.34 - partial: validator and outline geometry pinned; outline paint replacement not wired · batch 6 `TestPrintBorderShapeEllipsePaintsOutline` (uniform solid borders; limits on row)
- [x] **102.4.14** Implement [`border-top-clip`](../../../documentation/blinkless-matrix.md#L199) · wave 72.35
- [ ] Record the PDF result for the advanced edges control and changed cases, including the test command and observed difference.

### 102.5 Gap decorations

Start at [`internal/layout/style_gap_props.go`](../../../internal/layout/style_gap_props.go).
Draw crossing rules in a wrapped grid with one spanning cell. Measure interrupted segments, junction priority and end insets.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **102.5.1** Verify [`column-rule`](../../../documentation/blinkless-matrix.md#L238)
- [x] **102.5.2** Implement [`column-rule-break`](../../../documentation/blinkless-matrix.md#L239) · wave 100.81 - partial: stored and validated; spanner band carries no rule under every value; intersection splitting needs a grid consumer · batch 6 `TestPrintColumnRuleBreakSpannerContinuation` (local spanner-junction reading past upstream multicol caps-only)
- [x] **102.5.3** Verify [`column-rule-color`](../../../documentation/blinkless-matrix.md#L240)
- [x] **102.5.4** Implement [`column-rule-inset`](../../../documentation/blinkless-matrix.md#L241) - partial: cap half verified in multicol; junction half inert without a grid consumer · batch 6 `TestPrintColumnRuleInsetSpannerSides`
- [x] **102.5.5** Implement [`column-rule-inset-cap`](../../../documentation/blinkless-matrix.md#L242)
- [x] **102.5.6** Implement [`column-rule-inset-cap-end`](../../../documentation/blinkless-matrix.md#L243)
- [x] **102.5.7** Implement [`column-rule-inset-cap-start`](../../../documentation/blinkless-matrix.md#L244)
- [x] **102.5.8** Implement [`column-rule-inset-end`](../../../documentation/blinkless-matrix.md#L245) - partial: cap half verified in multicol; junction half inert without a grid consumer · batch 6 `TestPrintColumnRuleInsetSpannerSides`
- [x] **102.5.9** Implement [`column-rule-inset-junction`](../../../documentation/blinkless-matrix.md#L246) - partial: stored and validated with segment maths in multicol_rule.go; no multicol junction geometry moves a stroke · batch 6 `TestPrintColumnRuleInsetJunctionSpanner`
- [x] **102.5.10** Implement [`column-rule-inset-junction-end`](../../../documentation/blinkless-matrix.md#L247) - partial: stored and validated with segment maths in multicol_rule.go; no multicol junction geometry moves a stroke · batch 6 `TestPrintColumnRuleInsetJunctionSpanner`
- [x] **102.5.11** Implement [`column-rule-inset-junction-start`](../../../documentation/blinkless-matrix.md#L248) - partial: stored and validated with segment maths in multicol_rule.go; no multicol junction geometry moves a stroke · batch 6 `TestPrintColumnRuleInsetJunctionSpanner`
- [x] **102.5.12** Implement [`column-rule-inset-start`](../../../documentation/blinkless-matrix.md#L249) - partial: cap half verified in multicol; junction half inert without a grid consumer · batch 6 `TestPrintColumnRuleInsetSpannerSides`
- [x] **102.5.13** Verify [`column-rule-style`](../../../documentation/blinkless-matrix.md#L250)
- [x] **102.5.14** Implement [`column-rule-visibility-items`](../../../documentation/blinkless-matrix.md#L251)
- [x] **102.5.15** Verify [`column-rule-width`](../../../documentation/blinkless-matrix.md#L252)
- [x] **102.5.16** Implement [`row-rule`](../../../documentation/blinkless-matrix.md#L586) · wave 100.68
- [x] **102.5.17** Implement [`row-rule-break`](../../../documentation/blinkless-matrix.md#L587) - partial: segment geometry proven at helper level and by the spanning-cell PDF case; intersection splitting not separately PDF-pinned · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.18** Implement [`row-rule-color`](../../../documentation/blinkless-matrix.md#L588) · wave 100.71
- [x] **102.5.19** Implement [`row-rule-inset`](../../../documentation/blinkless-matrix.md#L589) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.20** Implement [`row-rule-inset-cap`](../../../documentation/blinkless-matrix.md#L590) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.21** Implement [`row-rule-inset-cap-end`](../../../documentation/blinkless-matrix.md#L591) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.22** Implement [`row-rule-inset-cap-start`](../../../documentation/blinkless-matrix.md#L592) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.23** Implement [`row-rule-inset-end`](../../../documentation/blinkless-matrix.md#L593) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.24** Implement [`row-rule-inset-junction`](../../../documentation/blinkless-matrix.md#L594) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.25** Implement [`row-rule-inset-junction-end`](../../../documentation/blinkless-matrix.md#L595) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.26** Implement [`row-rule-inset-junction-start`](../../../documentation/blinkless-matrix.md#L596) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.27** Implement [`row-rule-inset-start`](../../../documentation/blinkless-matrix.md#L597) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.28** Implement [`row-rule-style`](../../../documentation/blinkless-matrix.md#L598) · wave 100.70
- [x] **102.5.29** Implement [`row-rule-visibility-items`](../../../documentation/blinkless-matrix.md#L599) - partial: between verified in grid gaps; around/all content-edge rules not painted · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.30** Implement [`row-rule-width`](../../../documentation/blinkless-matrix.md#L600) · wave 100.69
- [x] **102.5.31** Implement [`rule`](../../../documentation/blinkless-matrix.md#L605) · wave 100.72
- [x] **102.5.32** Implement [`rule-break`](../../../documentation/blinkless-matrix.md#L606) - partial: segment geometry proven at helper level and by the spanning-cell PDF case; intersection splitting not separately PDF-pinned · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.33** Implement [`rule-color`](../../../documentation/blinkless-matrix.md#L607) · wave 100.75
- [x] **102.5.34** Implement [`rule-inset`](../../../documentation/blinkless-matrix.md#L608) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.35** Implement [`rule-inset-cap`](../../../documentation/blinkless-matrix.md#L609) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.36** Implement [`rule-inset-end`](../../../documentation/blinkless-matrix.md#L610) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.37** Implement [`rule-inset-junction`](../../../documentation/blinkless-matrix.md#L611) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.38** Implement [`rule-inset-start`](../../../documentation/blinkless-matrix.md#L612) - partial: inset geometry proven at segment-helper level; shared grid paint path PDF-verified via shorthand pillars · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.39** Implement [`rule-overlap`](../../../documentation/blinkless-matrix.md#L613) - partial: stored and validated; paint order matters only once grid column rules paint · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.40** Implement [`rule-style`](../../../documentation/blinkless-matrix.md#L614) · wave 100.74
- [x] **102.5.41** Implement [`rule-visibility-items`](../../../documentation/blinkless-matrix.md#L615) - partial: between verified in grid gaps; around/all content-edge rules not painted · batch 6 `TestGridRuleInset*` (shared grid paint entry)
- [x] **102.5.42** Implement [`rule-width`](../../../documentation/blinkless-matrix.md#L616) · wave 100.73
- [ ] Record the PDF result for the gap decorations control and changed cases, including the test command and observed difference.

### 102.6 Ruby and mathematics

Start at [`internal/layout/inline.go`](../../../internal/layout/inline.go).
Pair a base with ruby text or nested scripts. Measure annotation overhang, script level, baseline shift and line box growth.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **102.6.1** Implement [`math-depth`](../../../documentation/blinkless-matrix.md#L482) · wave 100.85 - partial: parser, validator and depth helpers verified; no <math> layout path, PDF control runs stay flattened Batch 6 recheck: helpers only upstream and locally, no math layout path (`TestPrintRubyMathPDFMathControl` flattened fallback pinned). · batch 7 `TestPrintFrameMathDepthScalesScripts` (bounded math subset)
- [x] **102.6.2** Implement [`math-shift`](../../../documentation/blinkless-matrix.md#L483) · wave 100.86 - partial: parser, validator and depth helpers verified; no <math> layout path, PDF control runs stay flattened Batch 6 recheck: storage-only upstream and locally. · batch 7 `TestPrintFrameMathCompactVariants`
- [x] **102.6.3** Implement [`math-style`](../../../documentation/blinkless-matrix.md#L484) · wave 100.84 - partial: parser, validator and depth helpers verified; no <math> layout path, PDF control runs stay flattened Batch 6 recheck: helper-only upstream and locally. · batch 7 `TestPrintFrameMathCompactVariants`
- [x] **102.6.4** Implement [`ruby-align`](../../../documentation/blinkless-matrix.md#L601) · wave 100.79
- [x] **102.6.5** Implement [`ruby-merge`](../../../documentation/blinkless-matrix.md#L602) · wave 100.83
- [x] **102.6.6** Implement [`ruby-overhang`](../../../documentation/blinkless-matrix.md#L603) · wave 100.82
- [x] **102.6.7** Implement [`ruby-position`](../../../documentation/blinkless-matrix.md#L604) · wave 100.78
- [ ] Record the PDF result for the ruby and mathematics control and changed cases, including the test command and observed difference.

### 102.7 Named flows and wrapping

Start at [`internal/layout/paint_pagination_split.go`](../../../internal/layout/paint_pagination_split.go).
Flow numbered blocks through two regions and exhaust space. Check fragment order, deliberate copies, overflow termination and recovery from cycles.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **102.7.1** Implement [`box-snap`](../../../documentation/blinkless-matrix.md#L217) - partial: stored and validated with fields and gate wired; no layout consumer, PDF output unchanged by design Batch 7 recheck: storage-only upstream and locally, confirmed with consumer grep (`TestPrintFlowWrapBoxSnapCopyIntoStorage`). · batch 8 `TestPrintBoxSnapGridShift` (css-line-grid-1 parent-grid model past upstream storage-only)
- [x] **102.7.2** Implement [`continue`](../../../documentation/blinkless-matrix.md#L268) · wave 100.67 - partial: stored and validated with fields and gate wired; no layout consumer, PDF output unchanged by design Batch 6 correction: upstream has a real consumer (continue_clamp.go wired in inline layout); locally stored only, wiring missing. · batch 7 `TestPrintFlowWrapContinue`
- [x] **102.7.3** Implement [`copy-into`](../../../documentation/blinkless-matrix.md#L269) · wave 100.87 - partial: stored and validated with fields and gate wired; no layout consumer, PDF output unchanged by design Batch 7 recheck: outline enumeration only upstream; local planner copies exist behind tests with no layout consumer. · batch 8 `TestPrintCopyIntoRegionContent` (op-clone wiring past upstream outline export)
- [x] **102.7.4** Implement [`flow-from`](../../../documentation/blinkless-matrix.md#L347) - partial: stored and validated with fields and gate wired; no layout consumer, PDF output unchanged by design Batch 6 correction: upstream consumer exists (named_flow.go wired in layout_flow.go); locally the planner exists but is test-only, wiring missing. · batch 7 `TestPrintFlowWrapNamedFlowRegion` (bounded one-canvas wiring)
- [x] **102.7.5** Implement [`flow-into`](../../../documentation/blinkless-matrix.md#L348) - partial: stored and validated with fields and gate wired; no layout consumer, PDF output unchanged by design Batch 6 correction: upstream consumer exists (named_flow.go); locally stored only, wiring missing. · batch 7 `TestPrintFlowWrapNamedFlowRegion`
- [x] **102.7.6** Implement [`flow-tolerance`](../../../documentation/blinkless-matrix.md#L349) - partial: stored and validated with fields and gate wired; no layout consumer, PDF output unchanged by design Batch 6 correction: upstream consumer exists in masonry packing (grid_masonry.go reads tolerance); locally packing never reads it. · batch 7 `TestPrintFlowWrapMasonryTolerance`
- [x] **102.7.7** Implement [`region-fragment`](../../../documentation/blinkless-matrix.md#L579) - partial: stored and validated with fields and gate wired; no layout consumer, PDF output unchanged by design Batch 6 correction: upstream consumer exists paired with flow-from; locally stored only. · batch 7 `TestPrintFlowWrapRegionFragmentBreak`
- [x] **102.7.8** Implement [`wrap-after`](../../../documentation/blinkless-matrix.md#L790) - partial: stored and validated with fields and gate wired; no layout consumer, PDF output unchanged by design Batch 6 correction: upstream consumer exists (wrap_break.go line hooks); locally stored only. · batch 7 `TestPrintFlowWrapBreaks`
- [x] **102.7.9** Implement [`wrap-before`](../../../documentation/blinkless-matrix.md#L791) - partial: stored and validated with fields and gate wired; no layout consumer, PDF output unchanged by design Batch 6 correction: upstream consumer exists (wrap_break.go line hooks); locally stored only. · batch 7 `TestPrintFlowWrapBreaks`
- [x] **102.7.10** Implement [`wrap-flow`](../../../documentation/blinkless-matrix.md#L792) - partial: stored and validated with fields and gate wired; no layout consumer, PDF output unchanged by design Batch 6 correction: upstream consumer exists (exclusion.go placeExclusion); locally no exclusion placement. · batch 7 `TestPrintFlowWrapFlowExclusion` (block boxes in flow only)
- [x] **102.7.11** Implement [`wrap-inside`](../../../documentation/blinkless-matrix.md#L793) - partial: stored and validated with fields and gate wired; no layout consumer, PDF output unchanged by design Batch 6 correction: upstream consumer exists in inline packer glue rules; locally stored only. · batch 7 `TestPrintFlowWrapInside`
- [x] **102.7.12** Implement [`wrap-through`](../../../documentation/blinkless-matrix.md#L794) - partial: stored and validated with fields and gate wired; no layout consumer, PDF output unchanged by design Batch 6 correction: upstream `none` value acts via wrapThroughBypass; locally stored only. Showcase value `wrap` is the no-op form even upstream. · batch 7 `TestPrintFlowWrapThrough`
- [ ] Record the PDF result for the named flows and wrapping control and changed cases, including the test command and observed difference.

#### Batch 3 evidence (2026-12-12, owner validation pending)

Sections 102.1 to 102.3 ran. Tests: `internal/convert/blinkless_anchor_test.go`,
`blinkless_offset_path_test.go` and `blinkless_corner_shapes_test.go`, each
with its own anchored capped command. Counts: anchors 6 verified and 2
partial, path and depth 9 verified and 5 partial, corner shapes 0 verified
and 34 partial (storage, gate, expansion and geometry wired; shaped paint
outline not yet consumed in chrome or paint). Deferred consumers from earlier
phases also landed this round: `link-parameters` and `string-set` (phase 99),
shape-inside family (99), and shaped advances with Tz emission (98).

Shared fixes: anchor fields with `--position-try` fallback selection bounded
at 8 entries, offset-path resolution at stamp time with ancestor perspective
camera and backface culling, corner-shape fields with cascade gate and apply
routing, shaped measure advances with TJ emission, Tz horizontal scaling in
the PDF writer, and TJ array extraction in the semantic parser. Sections
102.4 to 102.7 are untouched.

#### Batch 4 evidence (2026-12-12, owner validation pending)

Corner-shape paint landed by baking outline points onto the existing
fill and stroke ops (no new OpKind): `corner-shape` verified in
`TestPrintCornerShape`, the 33 sibling names stay partial on per-name
evidence. Advanced border edges verified 12 of 14 in
`TestPrintBorderClipEdges` after a pagination-chrome fix stopped clipped
bottom segments from inflating their box; `border-boundary` parent paint
and `border-shape` outline replacement stay partial. Column rules
verified 8 of 15 in `TestPrintColumnRule` (junction and break halves
need a grid consumer). Row rules gained flat fields, cascade gate,
shorthand expansion and grid gap painting in `TestPrintGapRule`
(shorthand, width, style and color pillars verified; inset, break,
visibility and overlap stay partial). Ruby collector, line-box growth
and annotation baselines verified in `TestPrintRubyMath`; math rows stay
partial (no `<math>` layout path). Named flows landed storage, fields
and gate only, partial by design. Commands were each family's anchored
convert test, capped.

## Dependencies

Start after [phase 101](101-properties.md).
Use the parent [phase exit checks](../96-canonical-blinkless.md#phase-exit-checks)
for this file. Keep unresolved names open with their failing example.
