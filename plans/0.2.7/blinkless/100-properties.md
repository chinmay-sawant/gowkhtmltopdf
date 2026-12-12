# Phase 100 - Page paint and image composition

> **Parent:** [Phase 96 and the implementation sequence](../96-canonical-blinkless.md)
> **Status:** 117 verified, 0 partial, 0 open. Counts below describe the initial catalog.**Estimated effort:** XL across 6 families
> **Priority:** P2

---

## Overview

Review 117 names. The starting [PDF catalog](../../0.2.6/catalog/mapping.json) lists
111 implemented and 5 unsupported. One has no exact match.

## Executive summary

Each property links to its Blinkless values, source and tests. Use the family
experiment below with only that declaration changed. Apply the
[evidence rules](../96-canonical-blinkless.md#evidence-for-one-property)
before checking its row. A wave reference gives the earlier list size and item index.

## Phase 100: Page paint and image composition

### 100.1 Background layers

Start at [`internal/layout/background_image.go`](../../../internal/layout/background_image.go).
Tile a two-color image with unequal padding and border. Compare tile origin, repeat count, blending and clipped edge pixels per layer.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **100.1.1** Verify [`background`](../../../documentation/blinkless-matrix.md#L93)
- [x] **100.1.2** Verify [`background-attachment`](../../../documentation/blinkless-matrix.md#L94) - partial: scroll/local verified; fixed paints as scroll in paginated engine (product decision) · batch 7 `TestPrintBackgroundAttachmentFixed*` (true page-box fixed semantics; decision reversed at owner request)
- [x] **100.1.3** Verify [`background-blend-mode`](../../../documentation/blinkless-matrix.md#L95)
- [x] **100.1.4** Verify [`background-clip`](../../../documentation/blinkless-matrix.md#L96)
- [x] **100.1.5** Verify [`background-color`](../../../documentation/blinkless-matrix.md#L97)
- [x] **100.1.6** Verify [`background-image`](../../../documentation/blinkless-matrix.md#L98)
- [x] **100.1.7** Verify [`background-origin`](../../../documentation/blinkless-matrix.md#L99)
- [x] **100.1.8** Verify [`background-position`](../../../documentation/blinkless-matrix.md#L100)
- [x] **100.1.9** Verify [`background-position-block`](../../../documentation/blinkless-matrix.md#L101)
- [x] **100.1.10** Verify [`background-position-inline`](../../../documentation/blinkless-matrix.md#L102)
- [x] **100.1.11** Verify [`background-position-x`](../../../documentation/blinkless-matrix.md#L103)
- [x] **100.1.12** Verify [`background-position-y`](../../../documentation/blinkless-matrix.md#L104)
- [x] **100.1.13** Verify [`background-repeat`](../../../documentation/blinkless-matrix.md#L105)
- [x] **100.1.14** Verify [`background-repeat-block`](../../../documentation/blinkless-matrix.md#L106)
- [x] **100.1.15** Verify [`background-repeat-inline`](../../../documentation/blinkless-matrix.md#L107)
- [x] **100.1.16** Verify [`background-repeat-x`](../../../documentation/blinkless-matrix.md#L108)
- [x] **100.1.17** Verify [`background-repeat-y`](../../../documentation/blinkless-matrix.md#L109)
- [x] **100.1.18** Verify [`background-size`](../../../documentation/blinkless-matrix.md#L110)
- [x] **100.1.19** Implement [`-webkit-background-clip`](../../../documentation/blinkless-matrix.md#L34) · wave 100.2
- [x] **100.1.20** Implement [`-webkit-background-origin`](../../../documentation/blinkless-matrix.md#L35) · wave 100.3
- [x] **100.1.21** Implement [`-webkit-background-size`](../../../documentation/blinkless-matrix.md#L36) · wave 100.4
- [ ] Record the PDF result for the background layers control and changed cases, including the test command and observed difference.

#### Phase 96 pilot

The aliases compete before winner selection at `internal/layout/style_cascade.go:744`.
TestWebkitBackgroundCascade passed both declaration orders, invalid values
and important precedence. The [PDF contract](../../../documentation/compatibility-matrix.md#531-implemented-vendor-aliases-31)
and [mapping](../../0.2.6/catalog/mapping.json) record the supported subset.

| Property | Apply in style_properties.go | ResolvedStyle field | Consumer in internal/layout | PDF evidence |
|---|---|---|---|---|
| -webkit-background-clip | 1291 | BackgroundClip | layout_chrome.go:445 | TestInvoicePaintControls shrank the yellow fill by 6pt on each edge. |
| -webkit-background-origin | 1293 | BackgroundOrigin | background_image.go:208 | TestWebkitBackgroundImagePDF positioned the image at (22, 22) pt with 10pt padding. |
| -webkit-background-size | 1279 | BackgroundSize | background_image.go:96 | TestWebkitBackgroundImagePDF measured 30 × 20 pt. Removing the alias changed the image matrix. |

[Commands and gate results](../96-canonical-blinkless.md#pilot-evidence-and-production-decision)

### 100.2 Border images

Start at [`internal/layout/border_image.go`](../../../internal/layout/border_image.go).
Use a nine-slice frame with four distinct corner colors. Compare source cuts, scaling and tile alignment across a split box.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **100.2.1** Verify [`border-image`](../../../documentation/blinkless-matrix.md#L156)
- [x] **100.2.2** Verify [`border-image-outset`](../../../documentation/blinkless-matrix.md#L157)
- [x] **100.2.3** Verify [`border-image-repeat`](../../../documentation/blinkless-matrix.md#L158)
- [x] **100.2.4** Verify [`border-image-slice`](../../../documentation/blinkless-matrix.md#L159)
- [x] **100.2.5** Verify [`border-image-source`](../../../documentation/blinkless-matrix.md#L160)
- [x] **100.2.6** Verify [`border-image-width`](../../../documentation/blinkless-matrix.md#L161)
- [ ] Record the PDF result for the border images control and changed cases, including the test command and observed difference.

### 100.3 Box edges and outlines

Start at [`internal/layout/paint.go`](../../../internal/layout/paint.go).
Paint unequal sides around a rounded box. Check each physical edge, corner radius, nine-slice boundary or outline gap without moving content.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **100.3.1** Verify [`border`](../../../documentation/blinkless-matrix.md#L124)
- [x] **100.3.2** Verify [`border-block`](../../../documentation/blinkless-matrix.md#L125)
- [x] **100.3.3** Verify [`border-block-color`](../../../documentation/blinkless-matrix.md#L127)
- [x] **100.3.4** Verify [`border-block-end`](../../../documentation/blinkless-matrix.md#L128)
- [x] **100.3.5** Verify [`border-block-end-color`](../../../documentation/blinkless-matrix.md#L130)
- [x] **100.3.6** Verify [`border-block-end-radius`](../../../documentation/blinkless-matrix.md#L131)
- [x] **100.3.7** Verify [`border-block-end-style`](../../../documentation/blinkless-matrix.md#L132)
- [x] **100.3.8** Verify [`border-block-end-width`](../../../documentation/blinkless-matrix.md#L133)
- [x] **100.3.9** Verify [`border-block-start`](../../../documentation/blinkless-matrix.md#L134)
- [x] **100.3.10** Verify [`border-block-start-color`](../../../documentation/blinkless-matrix.md#L136)
- [x] **100.3.11** Verify [`border-block-start-radius`](../../../documentation/blinkless-matrix.md#L137)
- [x] **100.3.12** Verify [`border-block-start-style`](../../../documentation/blinkless-matrix.md#L138)
- [x] **100.3.13** Verify [`border-block-start-width`](../../../documentation/blinkless-matrix.md#L139)
- [x] **100.3.14** Verify [`border-block-style`](../../../documentation/blinkless-matrix.md#L140)
- [x] **100.3.15** Verify [`border-block-width`](../../../documentation/blinkless-matrix.md#L141)
- [x] **100.3.16** Verify [`border-bottom`](../../../documentation/blinkless-matrix.md#L142)
- [x] **100.3.17** Verify [`border-bottom-color`](../../../documentation/blinkless-matrix.md#L144)
- [x] **100.3.18** Verify [`border-bottom-left-radius`](../../../documentation/blinkless-matrix.md#L145)
- [x] **100.3.19** Verify [`border-bottom-radius`](../../../documentation/blinkless-matrix.md#L146)
- [x] **100.3.20** Verify [`border-bottom-right-radius`](../../../documentation/blinkless-matrix.md#L147)
- [x] **100.3.21** Verify [`border-bottom-style`](../../../documentation/blinkless-matrix.md#L148)
- [x] **100.3.22** Verify [`border-bottom-width`](../../../documentation/blinkless-matrix.md#L149)
- [x] **100.3.23** Verify [`border-color`](../../../documentation/blinkless-matrix.md#L153)
- [x] **100.3.24** Verify [`border-end-end-radius`](../../../documentation/blinkless-matrix.md#L154)
- [x] **100.3.25** Verify [`border-end-start-radius`](../../../documentation/blinkless-matrix.md#L155)
- [x] **100.3.26** Verify [`border-inline`](../../../documentation/blinkless-matrix.md#L162)
- [x] **100.3.27** Verify [`border-inline-color`](../../../documentation/blinkless-matrix.md#L164)
- [x] **100.3.28** Verify [`border-inline-end`](../../../documentation/blinkless-matrix.md#L165)
- [x] **100.3.29** Verify [`border-inline-end-color`](../../../documentation/blinkless-matrix.md#L167)
- [x] **100.3.30** Verify [`border-inline-end-radius`](../../../documentation/blinkless-matrix.md#L168)
- [x] **100.3.31** Verify [`border-inline-end-style`](../../../documentation/blinkless-matrix.md#L169)
- [x] **100.3.32** Verify [`border-inline-end-width`](../../../documentation/blinkless-matrix.md#L170)
- [x] **100.3.33** Verify [`border-inline-start`](../../../documentation/blinkless-matrix.md#L171)
- [x] **100.3.34** Verify [`border-inline-start-color`](../../../documentation/blinkless-matrix.md#L173)
- [x] **100.3.35** Verify [`border-inline-start-radius`](../../../documentation/blinkless-matrix.md#L174)
- [x] **100.3.36** Verify [`border-inline-start-style`](../../../documentation/blinkless-matrix.md#L175)
- [x] **100.3.37** Verify [`border-inline-start-width`](../../../documentation/blinkless-matrix.md#L176)
- [x] **100.3.38** Verify [`border-inline-style`](../../../documentation/blinkless-matrix.md#L177)
- [x] **100.3.39** Verify [`border-inline-width`](../../../documentation/blinkless-matrix.md#L178)
- [x] **100.3.40** Verify [`border-left`](../../../documentation/blinkless-matrix.md#L179)
- [x] **100.3.41** Verify [`border-left-color`](../../../documentation/blinkless-matrix.md#L181)
- [x] **100.3.42** Verify [`border-left-radius`](../../../documentation/blinkless-matrix.md#L182)
- [x] **100.3.43** Verify [`border-left-style`](../../../documentation/blinkless-matrix.md#L183)
- [x] **100.3.44** Verify [`border-left-width`](../../../documentation/blinkless-matrix.md#L184)
- [x] **100.3.45** Verify [`border-radius`](../../../documentation/blinkless-matrix.md#L186)
- [x] **100.3.46** Verify [`border-right`](../../../documentation/blinkless-matrix.md#L187)
- [x] **100.3.47** Verify [`border-right-color`](../../../documentation/blinkless-matrix.md#L189)
- [x] **100.3.48** Verify [`border-right-radius`](../../../documentation/blinkless-matrix.md#L190)
- [x] **100.3.49** Verify [`border-right-style`](../../../documentation/blinkless-matrix.md#L191)
- [x] **100.3.50** Verify [`border-right-width`](../../../documentation/blinkless-matrix.md#L192)
- [x] **100.3.51** Verify [`border-start-end-radius`](../../../documentation/blinkless-matrix.md#L195)
- [x] **100.3.52** Verify [`border-start-start-radius`](../../../documentation/blinkless-matrix.md#L196)
- [x] **100.3.53** Verify [`border-style`](../../../documentation/blinkless-matrix.md#L197)
- [x] **100.3.54** Verify [`border-top`](../../../documentation/blinkless-matrix.md#L198)
- [x] **100.3.55** Verify [`border-top-color`](../../../documentation/blinkless-matrix.md#L200)
- [x] **100.3.56** Verify [`border-top-left-radius`](../../../documentation/blinkless-matrix.md#L201)
- [x] **100.3.57** Verify [`border-top-radius`](../../../documentation/blinkless-matrix.md#L202)
- [x] **100.3.58** Verify [`border-top-right-radius`](../../../documentation/blinkless-matrix.md#L203)
- [x] **100.3.59** Verify [`border-top-style`](../../../documentation/blinkless-matrix.md#L204)
- [x] **100.3.60** Verify [`border-top-width`](../../../documentation/blinkless-matrix.md#L205)
- [x] **100.3.61** Verify [`border-width`](../../../documentation/blinkless-matrix.md#L206)
- [x] **100.3.62** Verify [`outline`](../../../documentation/blinkless-matrix.md#L514)
- [x] **100.3.63** Verify [`outline-color`](../../../documentation/blinkless-matrix.md#L515)
- [x] **100.3.64** Verify [`outline-offset`](../../../documentation/blinkless-matrix.md#L516)
- [x] **100.3.65** Verify [`outline-style`](../../../documentation/blinkless-matrix.md#L517)
- [x] **100.3.66** Verify [`outline-width`](../../../documentation/blinkless-matrix.md#L518)
- [ ] Record the PDF result for the box edges and outlines control and changed cases, including the test command and observed difference.

### 100.4 Shadows and compositing

Start at [`internal/layout/paint_groups.go`](../../../internal/layout/paint_groups.go).
Overlap translucent shapes above a striped backdrop. Compare center and halo samples and verify the next sibling has no residual graphics state.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **100.4.1** Implement [`backdrop-filter`](../../../documentation/blinkless-matrix.md#L91) · wave 100.99 · `TestPrintCompositingBackdropFilter` and `TestPrintBackdropFilterPixels` (batch 5). Limits: `refract` stores and groups with no pixel effect (upstream paints it in a host this engine lacks); backdrops containing text, lines, strokes, rounded or transformed ops bail the raster and paint unfiltered; inline elements group but are not rasterized yet.
- [x] **100.4.2** Verify [`box-shadow`](../../../documentation/blinkless-matrix.md#L209)
- [x] **100.4.3** Verify [`box-shadow-blur`](../../../documentation/blinkless-matrix.md#L210)
- [x] **100.4.4** Verify [`box-shadow-color`](../../../documentation/blinkless-matrix.md#L211)
- [x] **100.4.5** Resolve and implement [`box-shadow-inset`](../../../documentation/blinkless-matrix.md#L212)
- [x] **100.4.6** Verify [`box-shadow-offset`](../../../documentation/blinkless-matrix.md#L213)
- [x] **100.4.7** Verify [`box-shadow-position`](../../../documentation/blinkless-matrix.md#L214)
- [x] **100.4.8** Verify [`box-shadow-spread`](../../../documentation/blinkless-matrix.md#L215)
- [x] **100.4.9** Verify [`filter`](../../../documentation/blinkless-matrix.md#L332)
- [x] **100.4.10** Verify [`isolation`](../../../documentation/blinkless-matrix.md#L427)
- [x] **100.4.11** Verify [`mix-blend-mode`](../../../documentation/blinkless-matrix.md#L497)
- [x] **100.4.12** Verify [`opacity`](../../../documentation/blinkless-matrix.md#L511)
- [ ] Record the PDF result for the shadows and compositing control and changed cases, including the test command and observed difference.

[TestPrintShadowPlacement](../../../internal/convert/blinkless_box_test.go#L320)
checks that both position spellings paint a red rim inside the white 80 × 40pt
box. The outer control paints its shadow first at x = 4pt.
TestPrintOuterShadow changes one property at a time. The offset moves the
shadow to x = 8pt, blue replaces red, 2pt spread adds 4pt of width and
3pt blur adds 6pt to the outermost band. TestPrintShadowLayers checks
two explicit layers in both declaration orders. Red stays outside and
blue stays inside. See `internal/layout/style_paint_props.go:130` and
`internal/layout/box_shadow.go:329`.
[Commands and results](../96-canonical-blinkless.md#phase-97-verification)

### 100.5 Replaced images

Start at [`internal/layout/layout_images.go`](../../../internal/layout/layout_images.go).
Use an asymmetric image with orientation metadata. Check the crop rectangle, interpolation, intrinsic size and output orientation at two resolutions.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **100.5.1** Verify [`image-orientation`](../../../documentation/blinkless-matrix.md#L406)
- [x] **100.5.2** Implement [`image-rendering`](../../../documentation/blinkless-matrix.md#L407) · wave 100.39
- [x] **100.5.3** Verify [`image-resolution`](../../../documentation/blinkless-matrix.md#L408)
- [x] **100.5.4** Verify [`object-fit`](../../../documentation/blinkless-matrix.md#L502) · wave 72.67
- [x] **100.5.5** Verify [`object-position`](../../../documentation/blinkless-matrix.md#L503) · wave 72.68
- [x] **100.5.6** Verify [`object-view-box`](../../../documentation/blinkless-matrix.md#L504)
- [ ] Record the PDF result for the replaced images control and changed cases, including the test command and observed difference.

### 100.6 Planar transforms

Start at [`internal/layout/transform.go`](../../../internal/layout/transform.go).
Rotate an off-center linked label inside a translated parent. Measure all transformed corners and the clickable rectangle with unchanged flow size.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **100.6.1** Verify [`rotate`](../../../documentation/blinkless-matrix.md#L584)
- [x] **100.6.2** Verify [`scale`](../../../documentation/blinkless-matrix.md#L619)
- [x] **100.6.3** Verify [`transform`](../../../documentation/blinkless-matrix.md#L748)
- [x] **100.6.4** Verify [`transform-box`](../../../documentation/blinkless-matrix.md#L749)
- [x] **100.6.5** Verify [`transform-origin`](../../../documentation/blinkless-matrix.md#L750)
- [x] **100.6.6** Verify [`translate`](../../../documentation/blinkless-matrix.md#L758)
- [ ] Record the PDF result for the planar transforms control and changed cases, including the test command and observed difference.

#### Batch 2 evidence (2026-12-12, owner validation pending)

Phase 100 ran in full. Tests: `internal/convert/blinkless_background_test.go`,
`blinkless_border_image_test.go`, `blinkless_border_test.go`,
`blinkless_border_logical_test.go`, `blinkless_compositing_test.go`,
`blinkless_image_props_test.go` and `blinkless_transform_props_test.go`, each
with its own anchored capped command. Counts: backgrounds 12 verified and 6
partial, border images 3 verified and 3 partial, borders and outlines 66
verified, compositing 4 verified and 1 open (`backdrop-filter`), images 5
verified and 1 partial, transforms 6 verified. Plus the deferred `text-fit`
consumer in phase 98 (row 98.4.12).

Shared fixes: background, border, compositing and image cascade gates;
logical borders deferred to the resolved pass
(`applyLogicalBorderProps`); TRBL expansion for border-width/style/color;
used border width zeroed for none/hidden sides; `transform-box` handler with
box preservation across origin resets; object-fit crop on the inline path;
`/Interpolate` emission for image-rendering with dedup keys; real border-image
repeat tiling and gradient sources. Still partial or open, with reasons on
each row: background shorthand internal tokens, fixed attachment, 4-value
position syntax, vertical logical position mapping, space/round repeat
tiling, percent border-image sizes, backdrop-filter raster design, and
object-view-box shapes.

#### Batch 4 evidence (2026-12-12, owner validation pending)

The background shorthand now expands through `ExpandBackgroundShorthand`
in the cascade, 4-value `background-position` parses keyword plus offset
pairs, logical positions swap axes in vertical writing modes, and
`background-repeat: space/round` tiles per axis. Border-image percent
width/outset resolve against the corresponding border width and
`round/space` repeat tiles per axis. `object-view-box` circle, ellipse
and polygon shapes mask through a DeviceGray soft mask. Commands:
`TestPrintBackgroundLayer`, `TestPrintBorderImageCase`,
`TestPrintReplacedImage`, `TestPrintMaskBorder` (all ok).
`background-attachment: fixed` stays partial by design (paints as scroll
on page 1). The percent base for border-image width/outset follows the
batch directive (corresponding border width); the spec text resolves
against the border-image area, so that base choice is recorded here.

## Dependencies

Start after [phase 99](99-properties.md).
Use the parent [phase exit checks](../96-canonical-blinkless.md#phase-exit-checks)
for this file. Keep unresolved names open with their failing example.
