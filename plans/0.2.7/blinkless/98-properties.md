# Phase 98 - Text, fonts and inline layout

> **Parent:** [Phase 96 and the implementation sequence](../96-canonical-blinkless.md)
> **Status:** Open. Counts below describe the initial catalog.
> **Estimated effort:** XL across 7 families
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
- [ ] **98.1.1** Verify [`font`](../../../documentation/blinkless-matrix.md#L350)
- [ ] **98.1.2** Verify [`font-family`](../../../documentation/blinkless-matrix.md#L351)
- [ ] **98.1.3** Verify [`font-size`](../../../documentation/blinkless-matrix.md#L357)
- [ ] **98.1.4** Verify [`font-size-adjust`](../../../documentation/blinkless-matrix.md#L358) · wave 72.5
- [ ] **98.1.5** Verify [`font-style`](../../../documentation/blinkless-matrix.md#L359)
- [ ] **98.1.6** Verify [`font-weight`](../../../documentation/blinkless-matrix.md#L374)
- [ ] **98.1.7** Verify [`font-width`](../../../documentation/blinkless-matrix.md#L375) · wave 72.21
- [ ] Record the PDF result for the font selection and metrics control and changed cases, including the test command and observed difference.

### 98.2 OpenType and synthesis

Start at [`internal/layout/style_font_feature_props.go`](../../../internal/layout/style_font_feature_props.go).
Use a bundled font with the selected feature or axis and a second face without it. Compare glyph IDs, advances or palette ink and extracted text.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [ ] **98.2.1** Verify [`font-feature-settings`](../../../documentation/blinkless-matrix.md#L352) · wave 72.1
- [ ] **98.2.2** Verify [`font-kerning`](../../../documentation/blinkless-matrix.md#L353) · wave 72.2
- [ ] **98.2.3** Verify [`font-language-override`](../../../documentation/blinkless-matrix.md#L354)
- [ ] **98.2.4** Verify [`font-optical-sizing`](../../../documentation/blinkless-matrix.md#L355) · wave 72.3
- [ ] **98.2.5** Verify [`font-palette`](../../../documentation/blinkless-matrix.md#L356) · wave 72.4
- [ ] **98.2.6** Verify [`font-synthesis`](../../../documentation/blinkless-matrix.md#L360) · wave 72.7
- [ ] **98.2.7** Verify [`font-synthesis-position`](../../../documentation/blinkless-matrix.md#L361) · wave 72.8
- [ ] **98.2.8** Verify [`font-synthesis-small-caps`](../../../documentation/blinkless-matrix.md#L362) · wave 72.9
- [ ] **98.2.9** Verify [`font-synthesis-style`](../../../documentation/blinkless-matrix.md#L363) · wave 72.10
- [ ] **98.2.10** Verify [`font-synthesis-weight`](../../../documentation/blinkless-matrix.md#L364) · wave 72.11
- [ ] **98.2.11** Verify [`font-variant`](../../../documentation/blinkless-matrix.md#L365) · wave 72.12
- [ ] **98.2.12** Verify [`font-variant-alternates`](../../../documentation/blinkless-matrix.md#L366) · wave 72.13
- [ ] **98.2.13** Verify [`font-variant-caps`](../../../documentation/blinkless-matrix.md#L367) · wave 72.14
- [ ] **98.2.14** Verify [`font-variant-east-asian`](../../../documentation/blinkless-matrix.md#L368) · wave 72.15
- [ ] **98.2.15** Verify [`font-variant-emoji`](../../../documentation/blinkless-matrix.md#L369) · wave 72.16
- [ ] **98.2.16** Verify [`font-variant-ligatures`](../../../documentation/blinkless-matrix.md#L370) · wave 72.17
- [ ] **98.2.17** Verify [`font-variant-numeric`](../../../documentation/blinkless-matrix.md#L371) · wave 72.18
- [ ] **98.2.18** Verify [`font-variant-position`](../../../documentation/blinkless-matrix.md#L372) · wave 72.19
- [ ] **98.2.19** Verify [`font-variation-settings`](../../../documentation/blinkless-matrix.md#L373) · wave 72.20
- [ ] Record the PDF result for the opentype and synthesis control and changed cases, including the test command and observed difference.

### 98.3 Writing direction and baselines

Start at [`internal/layout/inline_vertical_writing.go`](../../../internal/layout/inline_vertical_writing.go).
Mix numbers, Arabic and vertical CJK with an inline image. Check glyph order, rotation, baseline offsets and logical extraction.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [ ] **98.3.1** Implement [`alignment-baseline`](../../../documentation/blinkless-matrix.md#L68) · wave 100.37
- [ ] **98.3.2** Implement [`baseline-shift`](../../../documentation/blinkless-matrix.md#L112) · wave 100.38
- [ ] **98.3.3** Implement [`baseline-source`](../../../documentation/blinkless-matrix.md#L113) · wave 100.7
- [ ] **98.3.4** Verify [`direction`](../../../documentation/blinkless-matrix.md#L313)
- [ ] **98.3.5** Implement [`dominant-baseline`](../../../documentation/blinkless-matrix.md#L315) · wave 100.36
- [ ] **98.3.6** Implement [`glyph-orientation-vertical`](../../../documentation/blinkless-matrix.md#L381)
- [ ] **98.3.7** Verify [`text-combine-upright`](../../../documentation/blinkless-matrix.md#L703)
- [ ] **98.3.8** Verify [`text-orientation`](../../../documentation/blinkless-matrix.md#L724)
- [ ] **98.3.9** Verify [`unicode-bidi`](../../../documentation/blinkless-matrix.md#L760)
- [ ] **98.3.10** Verify [`vertical-align`](../../../documentation/blinkless-matrix.md#L762)
- [ ] **98.3.11** Verify [`writing-mode`](../../../documentation/blinkless-matrix.md#L795)
- [ ] Record the PDF result for the writing direction and baselines control and changed cases, including the test command and observed difference.

### 98.4 Line breaking and fitting

Start at [`internal/layout/inline.go`](../../../internal/layout/inline.go).
Narrow a paragraph one glyph at a time. Compare break indices, retained spaces, visible final marker and absence of duplicate fragments.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [ ] **98.4.1** Implement [`block-ellipsis`](../../../documentation/blinkless-matrix.md#L114) · wave 100.66
- [ ] **98.4.2** Verify [`hyphenate-character`](../../../documentation/blinkless-matrix.md#L399)
- [ ] **98.4.3** Verify [`hyphenate-limit-chars`](../../../documentation/blinkless-matrix.md#L400) · wave 72.50
- [ ] **98.4.4** Verify [`hyphenate-limit-last`](../../../documentation/blinkless-matrix.md#L401) · wave 72.51
- [ ] **98.4.5** Verify [`hyphenate-limit-lines`](../../../documentation/blinkless-matrix.md#L402) · wave 72.52
- [ ] **98.4.6** Verify [`hyphenate-limit-zone`](../../../documentation/blinkless-matrix.md#L403) · wave 72.53
- [ ] **98.4.7** Verify [`hyphens`](../../../documentation/blinkless-matrix.md#L404)
- [ ] **98.4.8** Verify [`line-break`](../../../documentation/blinkless-matrix.md#L434)
- [ ] **98.4.9** Verify [`line-clamp`](../../../documentation/blinkless-matrix.md#L435)
- [ ] **98.4.10** Verify [`max-lines`](../../../documentation/blinkless-matrix.md#L488)
- [ ] **98.4.11** Verify [`overflow-wrap`](../../../documentation/blinkless-matrix.md#L534)
- [ ] **98.4.12** Implement [`text-fit`](../../../documentation/blinkless-matrix.md#L720) · wave 72.40
- [ ] **98.4.13** Verify [`text-overflow`](../../../documentation/blinkless-matrix.md#L725)
- [ ] **98.4.14** Verify [`text-wrap`](../../../documentation/blinkless-matrix.md#L734)
- [ ] **98.4.15** Verify [`text-wrap-mode`](../../../documentation/blinkless-matrix.md#L735)
- [ ] **98.4.16** Verify [`text-wrap-style`](../../../documentation/blinkless-matrix.md#L736)
- [ ] **98.4.17** Verify [`white-space`](../../../documentation/blinkless-matrix.md#L780)
- [ ] **98.4.18** Verify [`white-space-collapse`](../../../documentation/blinkless-matrix.md#L781)
- [ ] **98.4.19** Verify [`white-space-trim`](../../../documentation/blinkless-matrix.md#L782)
- [ ] **98.4.20** Verify [`word-break`](../../../documentation/blinkless-matrix.md#L787)
- [ ] Record the PDF result for the line breaking and fitting control and changed cases, including the test command and observed difference.

### 98.5 Spacing and alignment

Start at [`internal/layout/inline_text_spacing.go`](../../../internal/layout/inline_text_spacing.go).
Mix tabs, punctuation and CJK in a justified paragraph. Measure first and last glyph origins per line and the final line width.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [ ] **98.5.1** Verify [`hanging-punctuation`](../../../documentation/blinkless-matrix.md#L397) · wave 72.49
- [ ] **98.5.2** Verify [`letter-spacing`](../../../documentation/blinkless-matrix.md#L432)
- [ ] **98.5.3** Verify [`tab-size`](../../../documentation/blinkless-matrix.md#L693)
- [ ] **98.5.4** Verify [`text-align`](../../../documentation/blinkless-matrix.md#L695)
- [ ] **98.5.5** Verify [`text-align-all`](../../../documentation/blinkless-matrix.md#L696)
- [ ] **98.5.6** Verify [`text-align-last`](../../../documentation/blinkless-matrix.md#L697)
- [ ] **98.5.7** Verify [`text-autospace`](../../../documentation/blinkless-matrix.md#L699) · wave 72.36
- [ ] **98.5.8** Verify [`text-group-align`](../../../documentation/blinkless-matrix.md#L721) · wave 72.41
- [ ] **98.5.9** Verify [`text-indent`](../../../documentation/blinkless-matrix.md#L722)
- [ ] **98.5.10** Verify [`text-justify`](../../../documentation/blinkless-matrix.md#L723)
- [ ] **98.5.11** Verify [`text-spacing`](../../../documentation/blinkless-matrix.md#L729) · wave 72.42
- [ ] **98.5.12** Verify [`text-spacing-trim`](../../../documentation/blinkless-matrix.md#L730) · wave 72.43
- [ ] **98.5.13** Verify [`text-transform`](../../../documentation/blinkless-matrix.md#L731)
- [ ] **98.5.14** Implement [`word-space-transform`](../../../documentation/blinkless-matrix.md#L788) · wave 100.6
- [ ] **98.5.15** Verify [`word-spacing`](../../../documentation/blinkless-matrix.md#L789)
- [ ] Record the PDF result for the spacing and alignment control and changed cases, including the test command and observed difference.

### 98.6 Line geometry and initials

Start at [`internal/layout/inline_text_box.go`](../../../internal/layout/inline_text_box.go).
Set an oversized initial next to two text sizes. Measure line top, baseline step, trim and clear space after the initial.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [ ] **98.6.1** Implement [`block-step`](../../../documentation/blinkless-matrix.md#L116)
- [ ] **98.6.2** Implement [`block-step-align`](../../../documentation/blinkless-matrix.md#L117)
- [ ] **98.6.3** Implement [`block-step-insert`](../../../documentation/blinkless-matrix.md#L118)
- [ ] **98.6.4** Implement [`block-step-round`](../../../documentation/blinkless-matrix.md#L119)
- [ ] **98.6.5** Implement [`block-step-size`](../../../documentation/blinkless-matrix.md#L120)
- [ ] **98.6.6** Verify [`initial-letter`](../../../documentation/blinkless-matrix.md#L409) · wave 72.62
- [ ] **98.6.7** Verify [`initial-letter-align`](../../../documentation/blinkless-matrix.md#L410) · wave 72.63
- [ ] **98.6.8** Verify [`initial-letter-wrap`](../../../documentation/blinkless-matrix.md#L411) · wave 72.64
- [ ] **98.6.9** Implement [`line-fit-edge`](../../../documentation/blinkless-matrix.md#L436) · wave 100.77
- [ ] **98.6.10** Implement [`line-grid`](../../../documentation/blinkless-matrix.md#L437)
- [ ] **98.6.11** Verify [`line-height`](../../../documentation/blinkless-matrix.md#L438)
- [ ] **98.6.12** Implement [`line-height-step`](../../../documentation/blinkless-matrix.md#L439)
- [ ] **98.6.13** Implement [`line-padding`](../../../documentation/blinkless-matrix.md#L440) · wave 100.76
- [ ] **98.6.14** Implement [`line-snap`](../../../documentation/blinkless-matrix.md#L441)
- [ ] **98.6.15** Verify [`text-box`](../../../documentation/blinkless-matrix.md#L700) · wave 72.37
- [ ] **98.6.16** Verify [`text-box-edge`](../../../documentation/blinkless-matrix.md#L701) · wave 72.38
- [ ] **98.6.17** Verify [`text-box-trim`](../../../documentation/blinkless-matrix.md#L702) · wave 72.39
- [ ] Record the PDF result for the line geometry and initials control and changed cases, including the test command and observed difference.

### 98.7 Decorations and text paint

Start at [`internal/layout/inline_paint.go`](../../../internal/layout/inline_paint.go).
Underline descenders across two lines. Isolate the requested ink layer, measure color, thickness or gaps and keep the text selectable.

- [ ] Define the accepted values and expected output for this family in a table-driven test.
- [ ] **98.7.1** Verify [`text-decoration`](../../../documentation/blinkless-matrix.md#L704)
- [ ] **98.7.2** Verify [`text-decoration-color`](../../../documentation/blinkless-matrix.md#L705)
- [ ] **98.7.3** Verify [`text-decoration-inset`](../../../documentation/blinkless-matrix.md#L706)
- [ ] **98.7.4** Verify [`text-decoration-line`](../../../documentation/blinkless-matrix.md#L707)
- [ ] **98.7.5** Verify [`text-decoration-skip`](../../../documentation/blinkless-matrix.md#L708)
- [ ] **98.7.6** Verify [`text-decoration-skip-box`](../../../documentation/blinkless-matrix.md#L709)
- [ ] **98.7.7** Verify [`text-decoration-skip-ink`](../../../documentation/blinkless-matrix.md#L710)
- [ ] **98.7.8** Verify [`text-decoration-skip-self`](../../../documentation/blinkless-matrix.md#L711)
- [ ] **98.7.9** Verify [`text-decoration-skip-spaces`](../../../documentation/blinkless-matrix.md#L712)
- [ ] **98.7.10** Verify [`text-decoration-style`](../../../documentation/blinkless-matrix.md#L713)
- [ ] **98.7.11** Verify [`text-decoration-thickness`](../../../documentation/blinkless-matrix.md#L714)
- [ ] **98.7.12** Verify [`text-emphasis`](../../../documentation/blinkless-matrix.md#L715)
- [ ] **98.7.13** Verify [`text-emphasis-color`](../../../documentation/blinkless-matrix.md#L716)
- [ ] **98.7.14** Verify [`text-emphasis-position`](../../../documentation/blinkless-matrix.md#L717)
- [ ] **98.7.15** Verify [`text-emphasis-skip`](../../../documentation/blinkless-matrix.md#L718)
- [ ] **98.7.16** Verify [`text-emphasis-style`](../../../documentation/blinkless-matrix.md#L719)
- [ ] **98.7.17** Implement [`text-rendering`](../../../documentation/blinkless-matrix.md#L726) · wave 100.40
- [ ] **98.7.18** Verify [`text-shadow`](../../../documentation/blinkless-matrix.md#L727)
- [ ] **98.7.19** Verify [`text-underline-offset`](../../../documentation/blinkless-matrix.md#L732)
- [ ] **98.7.20** Verify [`text-underline-position`](../../../documentation/blinkless-matrix.md#L733)
- [ ] **98.7.21** Implement [`-webkit-text-stroke`](../../../documentation/blinkless-matrix.md#L54) · wave 100.9
- [ ] **98.7.22** Implement [`-webkit-text-stroke-color`](../../../documentation/blinkless-matrix.md#L55) · wave 100.10
- [ ] **98.7.23** Implement [`-webkit-text-stroke-width`](../../../documentation/blinkless-matrix.md#L56) · wave 100.11
- [ ] Record the PDF result for the decorations and text paint control and changed cases, including the test command and observed difference.

## Dependencies

Start after [phase 97](97-properties.md).
Use the parent [phase exit checks](../96-canonical-blinkless.md#phase-exit-checks)
for this file. Keep unresolved names open with their failing example.
