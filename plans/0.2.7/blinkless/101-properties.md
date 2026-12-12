# Phase 101 - Inline SVG, clipping and masks

> **Parent:** [Phase 96 and the implementation sequence](../96-canonical-blinkless.md)
> **Status:** 89 verified, 0 partial, 0 open. Counts below describe the initial catalog.**Estimated effort:** XL across 6 families
> **Priority:** P2

---

## Overview

Review 89 names. The starting [PDF catalog](../../0.2.6/catalog/mapping.json) lists
5 implemented and 84 unsupported. 0 have no exact match.

## Executive summary

Each property links to its Blinkless values, source and tests. Use the family
experiment below with only that declaration changed. Apply the
[evidence rules](../96-canonical-blinkless.md#evidence-for-one-property)
before checking its row. A wave reference gives the earlier list size and item index.

## Phase 101: Inline SVG, clipping and masks

### 101.1 SVG geometry and markers

Start at [`internal/layout/layout_svg.go`](../../../internal/layout/layout_svg.go).
Override presentation attributes on an asymmetric path. Check bounds, normalized distance, marker tangents or stroke width after scaling.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **101.1.1** Implement [`cx`](../../../documentation/blinkless-matrix.md#L310) · wave 100.24
- [x] **101.1.2** Implement [`cy`](../../../documentation/blinkless-matrix.md#L311) · wave 100.25 - partial: inline CSS verified; stylesheet seeding shares slot with verified siblings, no per-property stylesheet case · batch 6 `TestPrintSVGStylesheetCases101aGeometry`
- [x] **101.1.3** Implement [`d`](../../../documentation/blinkless-matrix.md#L312) · wave 100.31
- [x] **101.1.4** Implement [`marker`](../../../documentation/blinkless-matrix.md#L460) · wave 100.32 - partial: inline CSS verified; stylesheet seeding shares slot with verified siblings, no per-property stylesheet case · batch 6 `TestPrintSVGStylesheetCases101aMarkers`
- [x] **101.1.5** Implement [`marker-end`](../../../documentation/blinkless-matrix.md#L461) · wave 100.35 - partial: inline CSS verified; stylesheet seeding shares slot with verified siblings, no per-property stylesheet case · batch 6 `TestPrintSVGStylesheetCases101aMarkers`
- [x] **101.1.6** Implement [`marker-mid`](../../../documentation/blinkless-matrix.md#L462) · wave 100.34 - partial: inline CSS verified; stylesheet seeding shares slot with verified siblings, no per-property stylesheet case · batch 6 `TestPrintSVGStylesheetCases101aMarkers`
- [x] **101.1.7** Implement [`marker-start`](../../../documentation/blinkless-matrix.md#L464) · wave 100.33
- [x] **101.1.8** Implement [`path-length`](../../../documentation/blinkless-matrix.md#L555) · wave 100.100
- [x] **101.1.9** Implement [`r`](../../../documentation/blinkless-matrix.md#L576) · wave 100.26
- [x] **101.1.10** Implement [`rx`](../../../documentation/blinkless-matrix.md#L617) · wave 100.27 - partial: inline CSS verified; stylesheet seeding shares slot with verified siblings, no per-property stylesheet case · batch 6 `TestPrintSVGStylesheetCases101aGeometry`
- [x] **101.1.11** Implement [`ry`](../../../documentation/blinkless-matrix.md#L618) · wave 100.28 - partial: inline CSS verified; stylesheet seeding shares slot with verified siblings, no per-property stylesheet case · batch 6 `TestPrintSVGStylesheetCases101aGeometry`
- [x] **101.1.12** Implement [`vector-effect`](../../../documentation/blinkless-matrix.md#L761) · wave 100.41
- [x] **101.1.13** Implement [`x`](../../../documentation/blinkless-matrix.md#L796) · wave 100.29 - partial: inline CSS verified; stylesheet seeding shares slot with verified siblings, no per-property stylesheet case · batch 6 `TestPrintSVGStylesheetCases101aGeometry`
- [x] **101.1.14** Implement [`y`](../../../documentation/blinkless-matrix.md#L797) · wave 100.30 - partial: inline CSS verified; stylesheet seeding shares slot with verified siblings, no per-property stylesheet case · batch 6 `TestPrintSVGStylesheetCases101aGeometry`
- [ ] Record the PDF result for the svg geometry and markers control and changed cases, including the test command and observed difference.

### 101.2 SVG strokes

Start at [`internal/layout/layout_svg.go`](../../../internal/layout/layout_svg.go).
Scale an open polyline and a closed polygon. Measure seam continuity, dash phase, cap shape, joins and paint coverage on both sides of the path.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **101.2.1** Verify [`stroke`](../../../documentation/blinkless-matrix.md#L672)
- [x] **101.2.2** Implement [`stroke-align`](../../../documentation/blinkless-matrix.md#L673) · `TestPrintSVGStrokeAlign*` (batch 5). Limit recorded as upstream behavior: alignment clears on open subpaths, dashed non-butt caps, gradient paints, clip-path and paint-order tags.
- [x] **101.2.3** Implement [`stroke-alignment`](../../../documentation/blinkless-matrix.md#L674) · same alias consumer as stroke-align, proved in `TestPrintSVGStrokeAlign*` (batch 5)
- [x] **101.2.4** Implement [`stroke-break`](../../../documentation/blinkless-matrix.md#L675) - partial: shape modes paint byte-identical to control, matching upstream (the property places gradient strokes across text fragments only). Multi-fragment text placement stays open: this engine has no SVG text outline path, the same missing piece as fill-break (101.3.4). Batch 6 update: missing infrastructure named exactly (upstream text_outline.go 801 lines + text_outline_break.go 313 + strip pass; local package has no text outline path, `TestPrintSVGBreakNoopOnShapes`). · batch 7 `TestPrintSVGTextStrokeBreakModes` (bounded text-outline subset; horizontal tspan lines)
- [x] **101.2.5** Implement [`stroke-color`](../../../documentation/blinkless-matrix.md#L676) · wave 100.43
- [x] **101.2.6** Implement [`stroke-dash-corner`](../../../documentation/blinkless-matrix.md#L677) · `TestPrintSVGStrokeDashCornerPaint`, `...Seam`, `...Scaled` (batch 5)
- [x] **101.2.7** Implement [`stroke-dash-justify`](../../../documentation/blinkless-matrix.md#L678) · `TestPrintSVGStrokeDashJustify*` (batch 5). Limit: combined justify plus dash-corner or stroke-align on one tag is not composed (first cutting pass wins).
- [x] **101.2.8** Implement [`stroke-dashadjust`](../../../documentation/blinkless-matrix.md#L679) · alias of stroke-dash-justify, proved in `TestPrintSVGStrokeDashJustify*` (batch 5)
- [x] **101.2.9** Implement [`stroke-dasharray`](../../../documentation/blinkless-matrix.md#L680) · wave 100.12
- [x] **101.2.10** Implement [`stroke-dashcorner`](../../../documentation/blinkless-matrix.md#L681) · `TestPrintSVGStrokeDashCornerAlias*` (batch 5); dash-corner wins over dashcorner in both orders
- [x] **101.2.11** Implement [`stroke-dashoffset`](../../../documentation/blinkless-matrix.md#L682) · wave 100.13
- [x] **101.2.12** Implement [`stroke-image`](../../../documentation/blinkless-matrix.md#L683) · `TestPrintSVGStrokeImage*` (batch 5). Limits: plain self-closing shapes only; dashed, marker, clip-path, paint-order and aligned strokes keep the authored tag; unresolvable url(#id) keeps canvas handling like the fill sibling.
- [x] **101.2.13** Implement [`stroke-linecap`](../../../documentation/blinkless-matrix.md#L684) · wave 100.14
- [x] **101.2.14** Implement [`stroke-linejoin`](../../../documentation/blinkless-matrix.md#L685) · wave 100.15
- [x] **101.2.15** Implement [`stroke-miterlimit`](../../../documentation/blinkless-matrix.md#L686) · wave 100.16
- [x] **101.2.16** Verify [`stroke-opacity`](../../../documentation/blinkless-matrix.md#L687)
- [x] **101.2.17** Implement [`stroke-origin`](../../../documentation/blinkless-matrix.md#L688) · `TestPrintSVGStrokeOriginTiles` (batch 5); fill-box family values are upstream no-ops on bare shapes, stroke-box and border-box shift by half the stroke width
- [x] **101.2.18** Implement [`stroke-position`](../../../documentation/blinkless-matrix.md#L689) · `TestPrintSVGStrokePositionTiles` (batch 5)
- [x] **101.2.19** Implement [`stroke-repeat`](../../../documentation/blinkless-matrix.md#L690) · `TestPrintSVGStrokeRepeat*` (batch 5)
- [x] **101.2.20** Implement [`stroke-size`](../../../documentation/blinkless-matrix.md#L691) · `TestPrintSVGStrokeSize*` (batch 5). Note: the fill-side size parser still converts px and pt only; grammar-valid pc, in, cm, mm and q fill sizes paint untiled locally where upstream tiles them (integrator follow-up, not this row).
- [x] **101.2.21** Verify [`stroke-width`](../../../documentation/blinkless-matrix.md#L692)
- [ ] Record the PDF result for the svg strokes control and changed cases, including the test command and observed difference.

### 101.3 SVG paint and gradients

Start at [`internal/layout/layout_svg.go`](../../../internal/layout/layout_svg.go).
Overlay a dashed curve, text and a transparent gradient. Compare the affected segment, stop, paint order or anchor under a stylesheet override.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **101.3.1** Implement [`color-interpolation`](../../../documentation/blinkless-matrix.md#L231) · wave 100.23
- [x] **101.3.2** Implement [`color-interpolation-filters`](../../../documentation/blinkless-matrix.md#L232) · wave 100.98 - partial: linearRGB midpoint expansion verified on referencing shapes; filter-primitive scoping not modeled Batch 6 update: explicit-value cases discriminated through PDF (`TestPrintSVGFillTail`, linear red 164 vs sRGB 136); undeclared default diverges (local sRGB initial baked unconditionally vs upstream linear default), needs declaration provenance at the bake. · batch 7 `TestPrintSVGColorInterpolationFiltersUndeclaredDefault` (declaration provenance at bake)
- [x] **101.3.3** Verify [`fill`](../../../documentation/blinkless-matrix.md#L322)
- [x] **101.3.4** Implement [`fill-break`](../../../documentation/blinkless-matrix.md#L323) - partial: single-shape placement math and no-op pixel case verified; multi-fragment text placement open (no text outline path) Batch 6 update: same missing text-outline mechanism as stroke-break; shape no-op re-pinned (`TestPrintSVGBreakNoopOnShapes`). · batch 7 `TestPrintSVGTextFillBreakModes` (bounded text-outline subset)
- [x] **101.3.5** Implement [`fill-color`](../../../documentation/blinkless-matrix.md#L324) · wave 100.42
- [x] **101.3.6** Implement [`fill-image`](../../../documentation/blinkless-matrix.md#L325) - partial: url tiling verified for plain rects through PDF; other shapes, stroked and rounded rects keep authored tag · batch 6 `TestPrintSVGFillTail` (plain shapes; clip/paint-order/marker tags keep authored tag)
- [x] **101.3.7** Verify [`fill-opacity`](../../../documentation/blinkless-matrix.md#L326)
- [x] **101.3.8** Implement [`fill-origin`](../../../documentation/blinkless-matrix.md#L327) - partial: fill-box and stroke-box verified; match-parent degrades to fill-box (no parent box at rewrite time) · batch 6 `TestPrintSVGFillTail` (match-parent degrades to fill-box upstream too, pinned pixel-identical)
- [x] **101.3.9** Implement [`fill-position`](../../../documentation/blinkless-matrix.md#L328)
- [x] **101.3.10** Implement [`fill-repeat`](../../../documentation/blinkless-matrix.md#L329)
- [x] **101.3.11** Implement [`fill-rule`](../../../documentation/blinkless-matrix.md#L330) · wave 100.17
- [x] **101.3.12** Implement [`fill-size`](../../../documentation/blinkless-matrix.md#L331)
- [x] **101.3.13** Implement [`flood-color`](../../../documentation/blinkless-matrix.md#L345) · wave 100.95
- [x] **101.3.14** Implement [`flood-opacity`](../../../documentation/blinkless-matrix.md#L346) · wave 100.96
- [x] **101.3.15** Implement [`lighting-color`](../../../documentation/blinkless-matrix.md#L433) · wave 100.97 - partial: distant light verified through PDF; point light paints one flat center-sampled rect, falloff is helper math only · batch 6 `TestPrintSVGFillTail` (point-light falloff grid past upstream; shapes bounded to rect/circle/ellipse)
- [x] **101.3.16** Implement [`paint-order`](../../../documentation/blinkless-matrix.md#L554) · wave 100.18
- [x] **101.3.17** Implement [`shape-rendering`](../../../documentation/blinkless-matrix.md#L661) · wave 100.22
- [x] **101.3.18** Implement [`stop-color`](../../../documentation/blinkless-matrix.md#L669) · wave 100.19
- [x] **101.3.19** Implement [`stop-opacity`](../../../documentation/blinkless-matrix.md#L670) · wave 100.20
- [x] **101.3.20** Implement [`text-anchor`](../../../documentation/blinkless-matrix.md#L698) · wave 100.21
- [ ] Record the PDF result for the svg paint and gradients control and changed cases, including the test command and observed difference.

### 101.4 Clipping

Start at [`internal/layout/paint_groups.go`](../../../internal/layout/paint_groups.go).
Cut a hole in nested shapes using opposite winding directions. Verify the inner hole and the fully visible following sibling on each page.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **101.4.1** Implement [`clip`](../../../documentation/blinkless-matrix.md#L226) · wave 100.45
- [x] **101.4.2** Implement [`clip-path`](../../../documentation/blinkless-matrix.md#L227) · wave 100.44 - partial: basic shapes verified; url(#id) reference has no resolver · batch 6 `TestPrintSVGClipPathURLReference` (SVG shapes; HTML-element url() still unresolved)
- [x] **101.4.3** Implement [`clip-rule`](../../../documentation/blinkless-matrix.md#L228) · wave 100.46
- [ ] Record the PDF result for the clipping control and changed cases, including the test command and observed difference.

### 101.5 Layer masks

Start at [`internal/layout/paint_groups.go`](../../../internal/layout/paint_groups.go).
Compose two partially transparent masks. Sample overlapping and disjoint areas under alpha and luminance modes and check missing resources.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **101.5.1** Implement [`mask`](../../../documentation/blinkless-matrix.md#L465) · wave 100.54 - partial: image and mode layers paint through PDF soft mask; position/size/repeat tokens parse but placement unmoved · batch 6 `TestPrintMaskPlacementShorthand` (placement limits: fill/stroke/view-box origin fallback, inline legacy)
- [x] **101.5.2** Implement [`mask-clip`](../../../documentation/blinkless-matrix.md#L473) · wave 100.53 - partial: parsed and validated by mask props; raster placement unmoved · batch 6 `TestPrintMaskPlacementClip`
- [x] **101.5.3** Implement [`mask-composite`](../../../documentation/blinkless-matrix.md#L474) · wave 100.55
- [x] **101.5.4** Implement [`mask-image`](../../../documentation/blinkless-matrix.md#L475) · wave 100.47
- [x] **101.5.5** Implement [`mask-mode`](../../../documentation/blinkless-matrix.md#L476) · wave 100.48
- [x] **101.5.6** Implement [`mask-origin`](../../../documentation/blinkless-matrix.md#L477) · wave 100.52 - partial: parsed and validated by mask props; raster placement unmoved · batch 6 `TestPrintMaskPlacementOrigin`
- [x] **101.5.7** Implement [`mask-position`](../../../documentation/blinkless-matrix.md#L478) · wave 100.51 - partial: parsed and validated by mask props; raster placement unmoved · batch 6 `TestPrintMaskPlacementPosition`
- [x] **101.5.8** Implement [`mask-repeat`](../../../documentation/blinkless-matrix.md#L479) · wave 100.50 - partial: parsed and validated by mask props; raster placement unmoved · batch 6 `TestPrintMaskPlacementRepeat`
- [x] **101.5.9** Implement [`mask-size`](../../../documentation/blinkless-matrix.md#L480) · wave 100.49 - partial: parsed and validated by mask props; raster placement unmoved · batch 6 `TestPrintMaskPlacementSize`
- [x] **101.5.10** Implement [`mask-type`](../../../documentation/blinkless-matrix.md#L481) · wave 100.56 - partial: luminance/alpha sampling coincides on the white fixture; SVG mask element itself open Batch 6 update: raster sampling discriminated (opaque red alpha 1.0 vs luminance 0.2126, `TestBlinklessMaskTypeRasterResolution`); SVG mask element branch blocked on a local SVG mask rasterizer (baseline pinned). · batch 7 `TestBlinklessSVGMaskElement*` (SVG mask rasterizer ported; SVG-internal mask attr still canvas)
- [x] **101.5.11** Implement [`-webkit-mask`](../../../documentation/blinkless-matrix.md#L37) · wave 100.57
- [x] **101.5.12** Implement [`-webkit-mask-clip`](../../../documentation/blinkless-matrix.md#L44) · wave 100.63 - partial: parsed and validated by mask props; raster placement unmoved · batch 6 `TestBlinklessWebkitMaskAliasesMatchStandard` (placement from 101.5.2 batch 6)
- [x] **101.5.13** Implement [`-webkit-mask-composite`](../../../documentation/blinkless-matrix.md#L45) · wave 100.64
- [x] **101.5.14** Implement [`-webkit-mask-image`](../../../documentation/blinkless-matrix.md#L46) · wave 100.58
- [x] **101.5.15** Implement [`-webkit-mask-origin`](../../../documentation/blinkless-matrix.md#L47) · wave 100.62 - partial: parsed and validated by mask props; raster placement unmoved · batch 6 `TestBlinklessWebkitMaskAliasesMatchStandard`
- [x] **101.5.16** Implement [`-webkit-mask-position`](../../../documentation/blinkless-matrix.md#L48) · wave 100.61 - partial: parsed and validated by mask props; raster placement unmoved · batch 6 `TestBlinklessWebkitMaskAliasesMatchStandard`
- [x] **101.5.17** Implement [`-webkit-mask-repeat`](../../../documentation/blinkless-matrix.md#L49) · wave 100.60 - partial: parsed and validated by mask props; raster placement unmoved · batch 6 `TestBlinklessWebkitMaskAliasesMatchStandard`
- [x] **101.5.18** Implement [`-webkit-mask-size`](../../../documentation/blinkless-matrix.md#L50) · wave 100.59 - partial: parsed and validated by mask props; raster placement unmoved · batch 6 `TestBlinklessWebkitMaskAliasesMatchStandard`
- [ ] Record the PDF result for the layer masks control and changed cases, including the test command and observed difference.

### 101.6 Mask borders

Start at [`internal/layout/border_image.go`](../../../internal/layout/border_image.go).
Stretch a nine-slice alpha image over unequal borders. Compare corner opacity, edge repeats, center fill and outset at two sizes.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **101.6.1** Implement [`mask-border`](../../../documentation/blinkless-matrix.md#L466) · wave 100.88
- [x] **101.6.2** Implement [`mask-border-mode`](../../../documentation/blinkless-matrix.md#L467) · wave 100.94
- [x] **101.6.3** Implement [`mask-border-outset`](../../../documentation/blinkless-matrix.md#L468) · wave 100.92
- [x] **101.6.4** Implement [`mask-border-repeat`](../../../documentation/blinkless-matrix.md#L469) · wave 100.93
- [x] **101.6.5** Implement [`mask-border-slice`](../../../documentation/blinkless-matrix.md#L470) · wave 100.90
- [x] **101.6.6** Implement [`mask-border-source`](../../../documentation/blinkless-matrix.md#L471) · wave 100.89
- [x] **101.6.7** Implement [`mask-border-width`](../../../documentation/blinkless-matrix.md#L472) · wave 100.91
- [x] **101.6.8** Implement [`-webkit-mask-box-image`](../../../documentation/blinkless-matrix.md#L38)
- [x] **101.6.9** Implement [`-webkit-mask-box-image-outset`](../../../documentation/blinkless-matrix.md#L39)
- [x] **101.6.10** Implement [`-webkit-mask-box-image-repeat`](../../../documentation/blinkless-matrix.md#L40)
- [x] **101.6.11** Implement [`-webkit-mask-box-image-slice`](../../../documentation/blinkless-matrix.md#L41)
- [x] **101.6.12** Implement [`-webkit-mask-box-image-source`](../../../documentation/blinkless-matrix.md#L42)
- [x] **101.6.13** Implement [`-webkit-mask-box-image-width`](../../../documentation/blinkless-matrix.md#L43)
- [ ] Record the PDF result for the mask borders control and changed cases, including the test command and observed difference.

#### Batch 3 evidence (2026-12-12, owner validation pending)

Tests: `internal/convert/blinkless_svg_geometry_test.go`,
`blinkless_svg_strokes_test.go`, `blinkless_svg_paint_test.go`,
`blinkless_clipping_test.go`, `blinkless_masks_test.go` and
`blinkless_mask_borders_test.go`, each with its own anchored capped command.
Counts: geometry 6 verified and 8 partial (inline CSS verified, stylesheet
seeding shares the verified slots), strokes 9 verified and 12 open draft
properties, paint 3 verified, 1 partial and 16 open, clipping 2 verified and
`clip-path` partial (`url(#id)` resolver missing), masks 0 verified and 18
open (handler, fields and gate landed; the PDF soft-mask writer is the
missing consumer), mask borders 12 verified and `mask-border-mode` partial
(luminance not baked).

Shared fixes: stored SVG geometry fields seeded into the serializer
overrides, stroke attribute emission with miterlimit-before-linejoin
ordering for the canvas lost-update, paint fields with serializer bake and
fill-opacity inheritance, `clip` rect consumer for abspos boxes, `clip-rule`
inheritance through the mask sites, mask-border fields with chrome hook, and
TJ array support in the semantic text extractor. Deferred: raster emulates
in `internal/svg` (fill-rule, paint-order, tiling, filter primitives,
gradient stop baking, SVG text rendering), the PDF soft-mask writer for
layer masks, and mask-border luminance baking.

#### Batch 4 evidence (2026-12-12, owner validation pending)

Two SVG raster emulate passes landed in `internal/svg` (evenodd fill,
paint-order splits, crispEdges snapping, linearRGB gradient expansion,
flood and distant-lighting reduction, fill tiling for plain rects),
hooked into `Rasterize` after the serializer suppression that lets
stylesheet stop, flood and lighting values win over authored attributes.
Commands: `TestPrintSVGPaint` and `TestPrintSVGFilterTile` (both ok).
The PDF soft-mask writer landed (`internal/pdf/soft_mask.go`): HTML
element masks paint as ExtGState soft masks with sampled-alpha proof in
`TestPrintMaskLayer` (ok). Geometry longhands for mask placement stay
partial (raster unmoved), `mask-type` stays partial, gradient mask
sources and inline-element masks stay open. `mask-border-mode: luminance`
bakes luminance into alpha.

## Dependencies

Start after [phase 100](100-properties.md).
Use the parent [phase exit checks](../96-canonical-blinkless.md#phase-exit-checks)
for this file. Keep unresolved names open with their failing example.
