# 98 - internal/convert test triage after the Blinkless body switch

Source: `go test ./internal/convert -count=1 -p 1 -parallel 2`, 321 top-level
failures (scratchpad run `convert.out`). Nothing was deleted or skipped.
Each test was placed by its first failure message plus its test file, so a
few rows are best guesses. Counts add up to 321.

How to read "owner": the repo where the fix has to land. This session owns
only `internal/convert/**`, so every row below that needs a fix elsewhere is
reported, not patched.

## Summary table

| Bucket | Count | Kind | Owner of fix | Example tests | Why |
|--------|------:|------|--------------|---------------|-----|
| S. Skipped, other agents | 6 | real regression | internal/layout agents | TestBoldFaceInInvoicePDF, TestFontFaceWOFFEmbed, TestConvertDualProfileGoldenNeedles | Fonts, bold, @font-face, PDF/UA TH. Not triaged. |
| F. Font and shaping | 15 | real regression | fonts agent (internal/layout) | TestPrintFontSelection* (serif, italic, bold come out as plain LiberationSans), TestPrintFontFeature*, TestPrintTextRendering* | `font-family:serif`, `italic`, `bold` all paint LiberationSans regular; ligature and kerning advances (70.70 vs 69.61) show no shaping. Same family as bucket S, likely fixed by the same change. |
| R1. Page-count blowup (RESOLVED) | 2 | not a real regression | Blinkless or bridge, needs a look | TestGoldenCorpusAllFixtures (4 fixtures: fixture-57/58 give 83 pages, want 9; fixture-55 gives 23, want 3; architecture-diagram 45, want 1-12), TestHeaderFooterBenchmarkPageCounts (21 vs 2) | Real user-visible: documents grow 5x to 9x in page count. Resolved: the numbers came from an intermediate tree during this session (an early node-rebind attempt broke pagination). `make golden` is 63/63 and both tests pass on the final tree. |
| R2. Parent transform dropped | 16 | real regression | Blinkless or bridge | TestPrintPathDepth* (8), TestPrintPlanarTransform* (7), TestPrintOffsetPath* | `#parent{transform:translate(20pt,10pt)}` emits no translation at all. The content stream draws the child at x 8, top 8 (the untransformed place). The tests report "geometry drift" only because their own guard subtracts the missing (20,10). Not a test problem. |
| D. Abs-pos containing block | 27 | real regression | Blinkless | TestPrintPositionAbsolute* family in blinkless_position_test.go (top:7pt;left:9pt lands at x 24, want 19), TestPrintAnchorPlacement* (x 15, want 10), position_tail anchor tests | The fixture box has `padding:5pt`. Absolute offsets are measured from the content box (x 15, top 25) instead of the padding box (x 10, top 20). One cause, always exactly 5pt in x and 5pt in y. Static position (15, 25) is correct, so this is not a margin or origin problem in the bridge or test helper. |
| C. Malformed declaration wins | 61 | legacy-behavior test, but a real CSS bug | Blinkless | TestPrintNavLinkParameters, TestPrintTextPaint* (10), TestPrintTextSpacing* (9), TestPrintShapeFloat*, image props, SVG "bogus keeps value" | The cascade keeps one winner per property (last declaration) and only then parses it. When the winner is invalid, the earlier valid declaration is already gone. See the next section. |
| I. Image, mask, soft-mask and form ops | 60 | missing feature in bridge | bridge (internal/layout/blinkless_bridge.go) | TestPrintMaskBorder* (10), TestPrintBorderImageCase*, TestPrintCorner*102B (17 "contents object 2 is missing"), TestPrintBackgroundLayer*, TestPrintBackgroundAttachmentFixed*, TestPrintCompositing*, TestPrintMaskPlacement* | The bridge only maps fill, stroke, line, text, image, link, bullet and grid ops. Soft masks (/SMask), blend modes (/CA /ca, form XObjects), tiled and nine-slice images, and fixed backgrounds on later pages have no op to carry them. The corner tests parse a PDF whose page contents stream is missing, which also suggests an empty or malformed content object for those pages. |
| V. SVG feature gaps | 24 | missing feature | Blinkless svg, bridge | TestPrintSVGPaint* (fill-color alias, flood-color, text-anchor), TestPrintSVGStroke* (stroke-image, dash-corner), TestBlinklessSVGMaskElementModes (16 subtests, no DeviceGray mask emitted), TestPrintMarkerSide* | SVG rasterization reads mostly CSS properties the old cascade resolved. Several results are all black (stroke-image probe [0 0 0], linearRGB midpoints equal sRGB), so the SVG style path is not seeing these properties. |
| L. Line-height and metric drift | 14 | test geometry drift | decide per test | TestPrintContain* (9), TestPrintTableBorderSpacing, TestPrintTableCaptionSide, TestPrintMinIntrinsicSizingBlockAxisColumnFlex | Shared cause: `line-height:normal` for a 12pt line is 13.5 here and 14.4 in the old engine (0.9pt off per line, so table pitch is 19 not 19.9, 15 not 15.9, caption 830.98 vs 830.53). A second small drift: page width is 595.5, the old tests expect 595.28. Update the expected numbers, or fix the metric, once, not 14 times. |
| E. Engine feature missing or different | 96 | legacy-engine behavior | mixed | See the table below | Tests written against the old cascade or layout code where Blinkless lacks the feature or differs on purpose. |
| Total | 321 | | | | |

## Shared causes found

1. Abs-pos containing block uses the content box, not the padding box (27
   tests, bucket D). Fix in Blinkless.
2. Cascade winner is chosen before the value is validated (61 tests, bucket
   C, plus some in E). Fix in Blinkless.
3. Transform on a container is not emitted (16 tests, bucket R2). Check
   Blinkless first (it bakes planar transforms into ops), then the bridge.
4. `line-height:normal` and A4 width constants (14 tests, bucket L).
5. Bucket R1 (page-count blowup) was a transient from an intermediate tree and is resolved.
6. Bridge has no op kinds for masks, blends and tiled images (bucket I).

No single page-margin or origin offset explains the "5pt" drift. The 5pt in
the position and anchor tests is the fixture's own padding (cause 1). The
"8..48 at y 8" guard failures are cause 3.

## Bucket E by test file (96 tests)

| Area (test file) | Count | Note |
|------------------|------:|------|
| box | 7 | box-shadow layers, max-size, print-color-adjust, hidden content, box sizes |
| sizing | 6 | zoom, all:inherit, revert, field-sizing |
| frame_math, frame_sizing | 7 | iframe and math frame features not implemented |
| copy_into, footnote_area | 7 | copy-into, footnote area policy: features missing |
| columns, column_rules, column_rule_inset | 10 | multicol fill and rules differ |
| border, border_logical, border_shape | 10 | per-side offsets, logical sides in vertical writing modes, border-shape |
| position_tail | 4 | perspective and preserve-3d projection not done |
| breaks, text_lines_tail, floats, linebreak, line_geometry | 11 | break-before/after, orphans, shape-outside details |
| cascade_contexts, cascade_misc, reading | 8 | revert-layer, stacking order, reading-order with flex |
| overflow, min_intrinsic_*, flex, counters, others | remaining | one to three each |

## TestPrintNavLinkParameters (blinkless_nav_test.go:530)

Cause is not in internal/convert, so nothing was edited there.

Probe results (valid first, then a second declaration in the same rule):

| Rule | Image stream |
|------|--------------|
| `link-parameters:none` | 31 bytes (control) |
| `param(--color: #ff0000)` | 34 bytes (recolored) |
| valid then `param(bogus)` | 31 bytes, equals control |
| valid then `bogus` | 31 bytes, equals control |
| valid then `param(--x)` | 31 bytes, equals control |
| valid then another valid green | 34 bytes, green wins |

So any later invalid declaration wipes the earlier valid one. Reason, in
`blinkless/internal/layout/style_cascade.go`, `applyCascadeWin` (about line
1108): it stores one winner per property name by source order without
checking validity. `applyLinkParams` in `style_link_params.go` then refuses
the bad value and leaves the style at its default, but the earlier valid
declaration was already discarded. The comment in that file ("the previous
value stays") only holds for values applied in order, which is not how the
winner map works.

Needed change (Blinkless repo): validate a declaration before it can replace
a winner, either with a per-property validity hook called in
`applyCascadeWin`, or by keeping a per-property stack of candidates and
falling back to the next one when `apply*` returns "rejected". This one fix
should clear most of bucket C.

## Suggested order

1. R1 page-count blowup: resolved, nothing to do.
2. D and R2 (27 + 16 tests, two small, clear causes).
3. C cascade validity (61 tests, one change).
4. I bridge op kinds (60 tests, new work).
5. L drift: pick one line-height and page-width answer, then update numbers.
6. E and V: review per area, decide keep, port or retire with the owner.
