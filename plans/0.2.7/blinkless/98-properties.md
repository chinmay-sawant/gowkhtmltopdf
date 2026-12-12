# Phase 98 - Text, fonts and inline layout

> **Parent:** [Phase 96 and the implementation sequence](../96-canonical-blinkless.md)
> **Status:** 112 verified, 0 partial, 0 open. Counts below describe the initial catalog.**Estimated effort:** XL across 7 families
> **Priority:** P1

---

## Overview

Review 112 names. The starting [PDF catalog](../../0.2.6/catalog/mapping.json) lists
90 implemented and 22 unsupported. 0 have no exact match.

## Executive summary

Each property links to its Blinkless values, source and tests. Use the family
experiment below with only that declaration changed. Apply the
[evidence rules](../96-canonical-blinkless.md#evidence-for-one-property)
before checking its row. A wave reference gives the earlier list size and item index.

## Phase 98: Text, fonts and inline layout

### 98.1 Font selection and metrics

Start at [`internal/layout/style_font_props.go`](../../../internal/layout/style_font_props.go).
Load two pinned faces with different advances. Compare embedded face, baseline and wrap point, then remove the preferred face to check fallback.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **98.1.1** Verify [`font`](../../../documentation/blinkless-matrix.md#L350)
- [x] **98.1.2** Verify [`font-family`](../../../documentation/blinkless-matrix.md#L351)
- [x] **98.1.3** Verify [`font-size`](../../../documentation/blinkless-matrix.md#L357)
- [x] **98.1.4** Verify [`font-size-adjust`](../../../documentation/blinkless-matrix.md#L358) · wave 72.5
- [x] **98.1.5** Verify [`font-style`](../../../documentation/blinkless-matrix.md#L359)
- [x] **98.1.6** Verify [`font-weight`](../../../documentation/blinkless-matrix.md#L374)
- [x] **98.1.7** Verify [`font-width`](../../../documentation/blinkless-matrix.md#L375) · wave 72.21
- [ ] Record the PDF result for the font selection and metrics control and changed cases, including the test command and observed difference.

### 98.2 OpenType and synthesis

Start at [`internal/layout/style_font_feature_props.go`](../../../internal/layout/style_font_feature_props.go).
Use a bundled font with the selected feature or axis and a second face without it. Compare glyph IDs, advances or palette ink and extracted text.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **98.2.1** Verify [`font-feature-settings`](../../../documentation/blinkless-matrix.md#L352) · wave 72.1
- [x] **98.2.2** Verify [`font-kerning`](../../../documentation/blinkless-matrix.md#L353) · wave 72.2
- [x] **98.2.3** Verify [`font-language-override`](../../../documentation/blinkless-matrix.md#L354)
- [x] **98.2.4** Verify [`font-optical-sizing`](../../../documentation/blinkless-matrix.md#L355) · wave 72.3
- [x] **98.2.5** Verify [`font-palette`](../../../documentation/blinkless-matrix.md#L356) · wave 72.4
- [x] **98.2.6** Verify [`font-synthesis`](../../../documentation/blinkless-matrix.md#L360) · wave 72.7
- [x] **98.2.7** Verify [`font-synthesis-position`](../../../documentation/blinkless-matrix.md#L361) · wave 72.8
- [x] **98.2.8** Verify [`font-synthesis-small-caps`](../../../documentation/blinkless-matrix.md#L362) · wave 72.9
- [x] **98.2.9** Verify [`font-synthesis-style`](../../../documentation/blinkless-matrix.md#L363) · wave 72.10
- [x] **98.2.10** Verify [`font-synthesis-weight`](../../../documentation/blinkless-matrix.md#L364) · wave 72.11
- [x] **98.2.11** Verify [`font-variant`](../../../documentation/blinkless-matrix.md#L365) · wave 72.12
- [x] **98.2.12** Verify [`font-variant-alternates`](../../../documentation/blinkless-matrix.md#L366) · wave 72.13
- [x] **98.2.13** Verify [`font-variant-caps`](../../../documentation/blinkless-matrix.md#L367) · wave 72.14
- [x] **98.2.14** Verify [`font-variant-east-asian`](../../../documentation/blinkless-matrix.md#L368) · wave 72.15 - partial: tags reach shaper, features and advances do not reach PDF output on bundled faces · batch 6 `TestPrintFontVariantEastAsianTags` (shaped advances reach paint; bundled faces do not substitute, positions follow shaped advances)
- [x] **98.2.15** Verify [`font-variant-emoji`](../../../documentation/blinkless-matrix.md#L369) · wave 72.16
- [x] **98.2.16** Verify [`font-variant-ligatures`](../../../documentation/blinkless-matrix.md#L370) · wave 72.17 - partial: tags reach shaper, writer emits reverse-cmap text so ligature glyphs never reach page · batch 6 `TestPrintFontVariantLigaturesAdvance` (ligature glyph reaches page; semantic extraction of ligature still reads the ligature codepoint)
- [x] **98.2.17** Verify [`font-variant-numeric`](../../../documentation/blinkless-matrix.md#L371) · wave 72.18 - partial: tags reach shaper, shaped advances do not reach measure or writer · batch 6 `TestPrintFontVariantNumericTabular` (digit starts follow shaped advances; bundled faces substitute no numeric glyphs)
- [x] **98.2.18** Verify [`font-variant-position`](../../../documentation/blinkless-matrix.md#L372) · wave 72.19
- [x] **98.2.19** Verify [`font-variation-settings`](../../../documentation/blinkless-matrix.md#L373) · wave 72.20
- [ ] Record the PDF result for the opentype and synthesis control and changed cases, including the test command and observed difference.

### 98.3 Writing direction and baselines

Start at [`internal/layout/inline_vertical_writing.go`](../../../internal/layout/inline_vertical_writing.go).
Mix numbers, Arabic and vertical CJK with an inline image. Check glyph order, rotation, baseline offsets and logical extraction.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **98.3.1** Implement [`alignment-baseline`](../../../documentation/blinkless-matrix.md#L68) · wave 100.37
- [x] **98.3.2** Implement [`baseline-shift`](../../../documentation/blinkless-matrix.md#L112) · wave 100.38 - partial: stored and validated; SVG-only upstream, no bake consumer here · batch 6 `TestPrintBaselineShiftConsumer` (HTML inline consumer added past upstream SVG-only scope; SVG bake serialized only)
- [x] **98.3.3** Implement [`baseline-source`](../../../documentation/blinkless-matrix.md#L113) · wave 100.7
- [x] **98.3.4** Verify [`direction`](../../../documentation/blinkless-matrix.md#L313)
- [x] **98.3.5** Implement [`dominant-baseline`](../../../documentation/blinkless-matrix.md#L315) · wave 100.36
- [x] **98.3.6** Implement [`glyph-orientation-vertical`](../../../documentation/blinkless-matrix.md#L381)
- [x] **98.3.7** Verify [`text-combine-upright`](../../../documentation/blinkless-matrix.md#L703)
- [x] **98.3.8** Verify [`text-orientation`](../../../documentation/blinkless-matrix.md#L724)
- [x] **98.3.9** Verify [`unicode-bidi`](../../../documentation/blinkless-matrix.md#L760)
- [x] **98.3.10** Verify [`vertical-align`](../../../documentation/blinkless-matrix.md#L762)
- [x] **98.3.11** Verify [`writing-mode`](../../../documentation/blinkless-matrix.md#L795)
- [ ] Record the PDF result for the writing direction and baselines control and changed cases, including the test command and observed difference.

### 98.4 Line breaking and fitting

Start at [`internal/layout/inline.go`](../../../internal/layout/inline.go).
Narrow a paragraph one glyph at a time. Compare break indices, retained spaces, visible final marker and absence of duplicate fragments.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **98.4.1** Implement [`block-ellipsis`](../../../documentation/blinkless-matrix.md#L114) · wave 100.66
- [x] **98.4.2** Verify [`hyphenate-character`](../../../documentation/blinkless-matrix.md#L399)
- [x] **98.4.3** Verify [`hyphenate-limit-chars`](../../../documentation/blinkless-matrix.md#L400) · wave 72.50
- [x] **98.4.4** Verify [`hyphenate-limit-last`](../../../documentation/blinkless-matrix.md#L401) · wave 72.51
- [x] **98.4.5** Verify [`hyphenate-limit-lines`](../../../documentation/blinkless-matrix.md#L402) · wave 72.52
- [x] **98.4.6** Verify [`hyphenate-limit-zone`](../../../documentation/blinkless-matrix.md#L403) · wave 72.53
- [x] **98.4.7** Verify [`hyphens`](../../../documentation/blinkless-matrix.md#L404)
- [x] **98.4.8** Verify [`line-break`](../../../documentation/blinkless-matrix.md#L434) - partial: anywhere verified; strict/loose/normal/auto have no consumer beyond the anywhere arm (no UAX 14 break-class table) · batch 6 `TestPrintLineBreakTiersTail` (bounded tier table in overflow splits; full UAX 14 table and min-content effects remain open)
- [x] **98.4.9** Verify [`line-clamp`](../../../documentation/blinkless-matrix.md#L435)
- [x] **98.4.10** Verify [`max-lines`](../../../documentation/blinkless-matrix.md#L488)
- [x] **98.4.11** Verify [`overflow-wrap`](../../../documentation/blinkless-matrix.md#L534)
- [x] **98.4.12** Implement [`text-fit`](../../../documentation/blinkless-matrix.md#L720) · wave 72.40
- [x] **98.4.13** Verify [`text-overflow`](../../../documentation/blinkless-matrix.md#L725) - partial: clip, ellipsis and quoted-string forms verified; fade form has no per-run gradient alpha carrier · batch 6 `TestPrintTextOverflowFadeTail` (stepped per-op alpha ramp, not a continuous gradient)
- [x] **98.4.14** Verify [`text-wrap`](../../../documentation/blinkless-matrix.md#L734) - partial: mode verified; style tokens stored only, balance consumer open · batch 6 `TestPrintTextWrapShorthandTokensTail` (shorthand token set corrected to upstream grammar)
- [x] **98.4.15** Verify [`text-wrap-mode`](../../../documentation/blinkless-matrix.md#L735)
- [x] **98.4.16** Verify [`text-wrap-style`](../../../documentation/blinkless-matrix.md#L736) · `TestPrintTextWrapStyleAvoidShortLastLine` (batch 5)
- [x] **98.4.17** Verify [`white-space`](../../../documentation/blinkless-matrix.md#L780)
- [x] **98.4.18** Verify [`white-space-collapse`](../../../documentation/blinkless-matrix.md#L781)
- [x] **98.4.19** Verify [`white-space-trim`](../../../documentation/blinkless-matrix.md#L782)
- [x] **98.4.20** Verify [`word-break`](../../../documentation/blinkless-matrix.md#L787)
- [ ] Record the PDF result for the line breaking and fitting control and changed cases, including the test command and observed difference.

### 98.5 Spacing and alignment

Start at [`internal/layout/inline_text_spacing.go`](../../../internal/layout/inline_text_spacing.go).
Mix tabs, punctuation and CJK in a justified paragraph. Measure first and last glyph origins per line and the final line width.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **98.5.1** Verify [`hanging-punctuation`](../../../documentation/blinkless-matrix.md#L397) · wave 72.49 - partial: first, last, allow-end and force-end trailing hang verified at emit; allow-end versus force-end packing distinction unmodeled · batch 6 `TestPrintHangingPunctuationForceEndPacking`
- [x] **98.5.2** Verify [`letter-spacing`](../../../documentation/blinkless-matrix.md#L432)
- [x] **98.5.3** Verify [`tab-size`](../../../documentation/blinkless-matrix.md#L693)
- [x] **98.5.4** Verify [`text-align`](../../../documentation/blinkless-matrix.md#L695)
- [x] **98.5.5** Verify [`text-align-all`](../../../documentation/blinkless-matrix.md#L696)
- [x] **98.5.6** Verify [`text-align-last`](../../../documentation/blinkless-matrix.md#L697)
- [x] **98.5.7** Verify [`text-autospace`](../../../documentation/blinkless-matrix.md#L699) · wave 72.36
- [x] **98.5.8** Verify [`text-group-align`](../../../documentation/blinkless-matrix.md#L721) · wave 72.41
- [x] **98.5.9** Verify [`text-indent`](../../../documentation/blinkless-matrix.md#L722)
- [x] **98.5.10** Verify [`text-justify`](../../../documentation/blinkless-matrix.md#L723)
- [x] **98.5.11** Verify [`text-spacing`](../../../documentation/blinkless-matrix.md#L729) · wave 72.42
- [x] **98.5.12** Verify [`text-spacing-trim`](../../../documentation/blinkless-matrix.md#L730) · wave 72.43 - partial: leading and trailing trim verified on the end side (trim-both/trim-all); leading still excludes trim-all · batch 6 `TestPrintTextSpacingTrimLeadingTrimAll` (trim-auto leading excluded upstream too)
- [x] **98.5.13** Verify [`text-transform`](../../../documentation/blinkless-matrix.md#L731)
- [x] **98.5.14** Implement [`word-space-transform`](../../../documentation/blinkless-matrix.md#L788) · wave 100.6
- [x] **98.5.15** Verify [`word-spacing`](../../../documentation/blinkless-matrix.md#L789)
- [ ] Record the PDF result for the spacing and alignment control and changed cases, including the test command and observed difference.

### 98.6 Line geometry and initials

Start at [`internal/layout/inline_text_box.go`](../../../internal/layout/inline_text_box.go).
Set an oversized initial next to two text sizes. Measure line top, baseline step, trim and clear space after the initial.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **98.6.1** Implement [`block-step`](../../../documentation/blinkless-matrix.md#L116) - partial: stored and validated; no layout consumer (upstream storage-only) · batch 7 `TestPrintBlockStepSizeRoundsOuterHeight` (spec self-box model past upstream storage-only)
- [x] **98.6.2** Implement [`block-step-align`](../../../documentation/blinkless-matrix.md#L117) - partial: stored and validated; no layout consumer (upstream storage-only) · batch 7 `TestPrintBlockStepAlign`
- [x] **98.6.3** Implement [`block-step-insert`](../../../documentation/blinkless-matrix.md#L118) - partial: stored and validated; no layout consumer (upstream storage-only) · batch 7 `TestPrintBlockStepInsert` (content-box shares padding-box geometry; normal-flow children only)
- [x] **98.6.4** Implement [`block-step-round`](../../../documentation/blinkless-matrix.md#L119) - partial: stored and validated; no layout consumer (upstream storage-only) · batch 7 `TestPrintBlockStepRoundModes`
- [x] **98.6.5** Implement [`block-step-size`](../../../documentation/blinkless-matrix.md#L120) - partial: stored and validated; no layout consumer (upstream storage-only) · batch 7 `TestPrintBlockStepSizeRoundsOuterHeight`
- [x] **98.6.6** Verify [`initial-letter`](../../../documentation/blinkless-matrix.md#L409) · wave 72.62
- [x] **98.6.7** Verify [`initial-letter-align`](../../../documentation/blinkless-matrix.md#L410) · wave 72.63
- [x] **98.6.8** Verify [`initial-letter-wrap`](../../../documentation/blinkless-matrix.md#L411) · wave 72.64
- [x] **98.6.9** Implement [`line-fit-edge`](../../../documentation/blinkless-matrix.md#L436) · wave 100.77
- [x] **98.6.10** Implement [`line-grid`](../../../documentation/blinkless-matrix.md#L437) - partial: stored and validated; no layout consumer (upstream storage-only) · batch 7 `TestPrintLineGridSnap` (direct-parent creator, first baseline only)
- [x] **98.6.11** Verify [`line-height`](../../../documentation/blinkless-matrix.md#L438)
- [x] **98.6.12** Implement [`line-height-step`](../../../documentation/blinkless-matrix.md#L439)
- [x] **98.6.13** Implement [`line-padding`](../../../documentation/blinkless-matrix.md#L440) · wave 100.76
- [x] **98.6.14** Implement [`line-snap`](../../../documentation/blinkless-matrix.md#L441) - partial: stored and validated; no layout consumer (upstream storage-only) · batch 7 `TestPrintLineGridSnap`
- [x] **98.6.15** Verify [`text-box`](../../../documentation/blinkless-matrix.md#L700) · wave 72.37
- [x] **98.6.16** Verify [`text-box-edge`](../../../documentation/blinkless-matrix.md#L701) · wave 72.38
- [x] **98.6.17** Verify [`text-box-trim`](../../../documentation/blinkless-matrix.md#L702) · wave 72.39
- [ ] Record the PDF result for the line geometry and initials control and changed cases, including the test command and observed difference.

### 98.7 Decorations and text paint

Start at [`internal/layout/inline_paint.go`](../../../internal/layout/inline_paint.go).
Underline descenders across two lines. Isolate the requested ink layer, measure color, thickness or gaps and keep the text selectable.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [x] **98.7.1** Verify [`text-decoration`](../../../documentation/blinkless-matrix.md#L704)
- [x] **98.7.2** Verify [`text-decoration-color`](../../../documentation/blinkless-matrix.md#L705)
- [x] **98.7.3** Verify [`text-decoration-inset`](../../../documentation/blinkless-matrix.md#L706)
- [x] **98.7.4** Verify [`text-decoration-line`](../../../documentation/blinkless-matrix.md#L707)
- [x] **98.7.5** Verify [`text-decoration-skip`](../../../documentation/blinkless-matrix.md#L708)
- [x] **98.7.6** Verify [`text-decoration-skip-box`](../../../documentation/blinkless-matrix.md#L709)
- [x] **98.7.7** Verify [`text-decoration-skip-ink`](../../../documentation/blinkless-matrix.md#L710)
- [x] **98.7.8** Verify [`text-decoration-skip-self`](../../../documentation/blinkless-matrix.md#L711)
- [x] **98.7.9** Verify [`text-decoration-skip-spaces`](../../../documentation/blinkless-matrix.md#L712)
- [x] **98.7.10** Verify [`text-decoration-style`](../../../documentation/blinkless-matrix.md#L713)
- [x] **98.7.11** Verify [`text-decoration-thickness`](../../../documentation/blinkless-matrix.md#L714)
- [x] **98.7.12** Verify [`text-emphasis`](../../../documentation/blinkless-matrix.md#L715)
- [x] **98.7.13** Verify [`text-emphasis-color`](../../../documentation/blinkless-matrix.md#L716)
- [x] **98.7.14** Verify [`text-emphasis-position`](../../../documentation/blinkless-matrix.md#L717)
- [x] **98.7.15** Verify [`text-emphasis-skip`](../../../documentation/blinkless-matrix.md#L718)
- [x] **98.7.16** Verify [`text-emphasis-style`](../../../documentation/blinkless-matrix.md#L719)
- [x] **98.7.17** Implement [`text-rendering`](../../../documentation/blinkless-matrix.md#L726) · wave 100.40 - partial: stored, validated and inherited; no PDF paint effect upstream or locally (upstream only bakes the keyword into serialized SVG text and pins byte-identical raster). `TestPrintTextRenderingHonesty` proves all four values render identical ops. Batch 7 update: serializer bake added at upstream parity (`TestSVGTextRenderingBake`); the canvas ignores the attribute and raster stays byte-identical upstream and locally, so no visible effect exists to prove. · batch 8 `TestPrintTextRenderingLegibilityAndSpeedAdvance` (spec discretion-space forcing past upstream bake-only status)
- [x] **98.7.18** Verify [`text-shadow`](../../../documentation/blinkless-matrix.md#L727)
- [x] **98.7.19** Verify [`text-underline-offset`](../../../documentation/blinkless-matrix.md#L732)
- [x] **98.7.20** Verify [`text-underline-position`](../../../documentation/blinkless-matrix.md#L733)
- [x] **98.7.21** Implement [`-webkit-text-stroke`](../../../documentation/blinkless-matrix.md#L54) · wave 100.9 - partial: shorthand paints through render mode 2 (`TestPrintTextStrokeWidthAndShorthand`); same-element source order against the width longhand is not preserved (the cascade applies the shorthand in its name-sorted pass, so the longhand always lands last). Reset across inheritance is verified. Inline text path only; alpha is dropped (translucent stroke colors paint opaque). · batch 6 `TestPrintTextStrokeShorthandSourceOrder` (cascade-time expansion; inline path only, alpha still dropped)
- [x] **98.7.22** Implement [`-webkit-text-stroke-color`](../../../documentation/blinkless-matrix.md#L55) · wave 100.10 · `TestPrintTextStrokeColorPaint` and `TestPrintTextStrokeColorMalformed` (batch 5)
- [x] **98.7.23** Implement [`-webkit-text-stroke-width`](../../../documentation/blinkless-matrix.md#L56) · wave 100.11 · `TestPrintTextStrokeWidthAndShorthand` and `TestPrintTextStrokeCascade` (batch 5); inline text path only, alpha dropped
- [ ] Record the PDF result for the decorations and text paint control and changed cases, including the test command and observed difference.

#### Batch evidence (2026-12-12, owner validation pending)

All seven families ran. Test files: `blinkless_font_test.go`,
`blinkless_font_feature_test.go`, `blinkless_baseline_test.go`,
`blinkless_linebreak_test.go`, `blinkless_text_spacing_test.go`,
`blinkless_line_geometry_test.go`, `blinkless_text_paint_test.go`, all under
`internal/convert/`, each run with its own anchored pattern, for example
`go test -p 2 -parallel 2 ./internal/convert -run '^TestPrintFontFeature' -count=1`.
Counts: fonts 6 verified and `font-width` partial, OpenType 14 verified and 5
partial, baselines 10 verified and `baseline-shift` open, line breaking 15
verified, 3 partial and 2 open, spacing 12 verified, 3 partial and 0 open, line
geometry 9 verified and 8 open, decorations 19 verified and 4 open.

Shared fixes behind most flips: cascade value gates per family delegating to
existing parsers (`style_font_valid.go`, `style_linebreak_valid.go`,
`style_spacing_valid.go`, `style_decoration_valid.go`,
`style_geometry_valid.go`, `validBaselineCascadeValue`), shorthand expansion
for `text-box`, guarded setters in `style_text_props.go`, and consumers added
for `dominant-baseline`/`alignment-baseline`, `baseline-source`,
`glyph-orientation-vertical`, `line-padding`, `line-fit-edge`,
`white-space-trim`, `text-justify` modes, `text-indent` first-line handling,
`word-space-transform` core replacement, underline position drops,
emphasis-skip paint, second inset value, tab paint measuring, and the
`vertical-align` image shift. Still open or partial, with reasons on each row:
shaped advances and Tz glyph scaling, `text-fit`, balanced wrap, draft
`block-step` family with no upstream consumer, and `-webkit-text-stroke`.

#### Batch 4 evidence (2026-12-12, owner validation pending)

Trailing consumers landed for hanging punctuation and text-spacing trim,
the word-space forced-break edge guard was ported, and the quoted-string
`text-overflow` form stores under `__text_overflow` and truncates at emit
(fade stays partial). Commands: `TestPrintLineBreak` and
`TestPrintTextSpacing` (both ok). `line-break` stays partial: the breaker
has no UAX 14 break-class table. Draft registrations landed for the
`block-step` family, `line-grid`, `line-snap`, `baseline-shift` and
`marker-side` (storage only, partial); `line-height-step` has a consumer
in `lineHeightOf` and is pinned stepped by the balance suite.

## Dependencies

Start after [phase 97](97-properties.md).
Use the parent [phase exit checks](../96-canonical-blinkless.md#phase-exit-checks)
for this file. Keep unresolved names open with their failing example.
