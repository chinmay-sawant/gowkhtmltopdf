# Blinkless properties for static PDFs

**625 of 785 names (79.6%)** are candidates for static PDF output.
Of those, 624 are marked implemented in the [Blinkless matrix](blinkless-matrix.md).
The [PDF catalog](../plans/0.2.6/catalog/mapping.json) lists 372 as implemented,
1 as partial and 248 as unsupported. The [PDF engine](compatibility-matrix.md#21-box-model)
also implements 4 names outside that catalog.

Count each upstream spelling once, including aliases and shorthands. Include properties
that could change printed layout, ink, SVG, page breaks or document structure.
Keep draft features for review. Exclude browser controls, live interaction,
audio and motion. Assume static templates without native form widgets or scrollbars.
For example, `transform` can rotate a printed label, while `transition-duration`
needs time to pass. Blinkless ignores `page`, but the PDF engine uses it for
[named page breaks](../internal/layout/page_named.go#L7).

This is a scope estimate. An exact name match says nothing about which values
work. A missing name may have an alias. The PDF column records catalog status
without retesting each property. Run `python3 scripts/blinkless-pdf.py` after
updating the module to refresh these tables and the [eligible properties](eligible-matrix.md).

| Excluded from static output | Names |
|---|---:|
| Motion and timing | 62 |
| Scrolling | 42 |
| Speech and audio | 19 |
| Interactive controls and navigation | 30 |
| Screen and browser controls | 6 |
| Placeholder | 1 |
| **Total excluded** | **160** |

| Property | PDF scope | Blinkless | PDF catalog |
|---|---|---|---|
| `-webkit-animation` | Motion and timing | implemented | unsupported |
| `-webkit-animation-delay` | Motion and timing | implemented | unsupported |
| `-webkit-animation-direction` | Motion and timing | implemented | unsupported |
| `-webkit-animation-duration` | Motion and timing | implemented | unsupported |
| `-webkit-animation-fill-mode` | Motion and timing | implemented | unsupported |
| `-webkit-animation-iteration-count` | Motion and timing | implemented | unsupported |
| `-webkit-animation-name` | Motion and timing | implemented | unsupported |
| `-webkit-animation-play-state` | Motion and timing | implemented | unsupported |
| `-webkit-animation-timing-function` | Motion and timing | implemented | unsupported |
| `-webkit-appearance` | Interactive controls and navigation | implemented | unsupported |
| `-webkit-backface-visibility` | Candidate | implemented | unsupported |
| `-webkit-background-clip` | Candidate | implemented | implemented |
| `-webkit-background-origin` | Candidate | implemented | implemented |
| `-webkit-background-size` | Candidate | implemented | implemented |
| `-webkit-mask` | Candidate | implemented | unsupported |
| `-webkit-mask-box-image` | Candidate | implemented | unsupported |
| `-webkit-mask-box-image-outset` | Candidate | implemented | unsupported |
| `-webkit-mask-box-image-repeat` | Candidate | implemented | unsupported |
| `-webkit-mask-box-image-slice` | Candidate | implemented | unsupported |
| `-webkit-mask-box-image-source` | Candidate | implemented | unsupported |
| `-webkit-mask-box-image-width` | Candidate | implemented | unsupported |
| `-webkit-mask-clip` | Candidate | implemented | unsupported |
| `-webkit-mask-composite` | Candidate | implemented | unsupported |
| `-webkit-mask-image` | Candidate | implemented | unsupported |
| `-webkit-mask-origin` | Candidate | implemented | unsupported |
| `-webkit-mask-position` | Candidate | implemented | unsupported |
| `-webkit-mask-repeat` | Candidate | implemented | unsupported |
| `-webkit-mask-size` | Candidate | implemented | unsupported |
| `-webkit-perspective` | Candidate | implemented | unsupported |
| `-webkit-perspective-origin` | Candidate | implemented | unsupported |
| `-webkit-text-size-adjust` | Screen and browser controls | implemented | unsupported |
| `-webkit-text-stroke` | Candidate | implemented | unsupported |
| `-webkit-text-stroke-color` | Candidate | implemented | unsupported |
| `-webkit-text-stroke-width` | Candidate | implemented | unsupported |
| `-webkit-transform-style` | Candidate | implemented | unsupported |
| `-webkit-transition` | Motion and timing | implemented | unsupported |
| `-webkit-transition-delay` | Motion and timing | implemented | unsupported |
| `-webkit-transition-duration` | Motion and timing | implemented | unsupported |
| `-webkit-transition-property` | Motion and timing | implemented | unsupported |
| `-webkit-transition-timing-function` | Motion and timing | implemented | unsupported |
| `-webkit-user-select` | Interactive controls and navigation | implemented | unsupported |
| `accent-color` | Interactive controls and navigation | implemented | implemented |
| `align-content` | Candidate | implemented | implemented |
| `align-items` | Candidate | implemented | implemented |
| `align-self` | Candidate | implemented | implemented |
| `alignment-baseline` | Candidate | implemented | unsupported |
| `all` | Candidate | implemented | partial |
| `anchor-name` | Candidate | implemented | unsupported |
| `anchor-scope` | Candidate | implemented | unsupported |
| `animation` | Motion and timing | implemented | unsupported |
| `animation-composition` | Motion and timing | implemented | unsupported |
| `animation-delay` | Motion and timing | implemented | unsupported |
| `animation-delay-end` | Motion and timing | implemented | unsupported |
| `animation-delay-start` | Motion and timing | implemented | unsupported |
| `animation-direction` | Motion and timing | implemented | unsupported |
| `animation-duration` | Motion and timing | implemented | unsupported |
| `animation-fill-mode` | Motion and timing | implemented | unsupported |
| `animation-iteration-count` | Motion and timing | implemented | unsupported |
| `animation-name` | Motion and timing | implemented | unsupported |
| `animation-play-state` | Motion and timing | implemented | unsupported |
| `animation-range` | Motion and timing | implemented | unsupported |
| `animation-range-center` | Motion and timing | implemented | unsupported |
| `animation-range-end` | Motion and timing | implemented | unsupported |
| `animation-range-start` | Motion and timing | implemented | unsupported |
| `animation-timeline` | Motion and timing | implemented | unsupported |
| `animation-timing-function` | Motion and timing | implemented | unsupported |
| `animation-trigger` | Motion and timing | implemented | unsupported |
| `aspect-ratio` | Candidate | implemented | implemented |
| `backdrop-filter` | Candidate | implemented | unsupported |
| `backface-visibility` | Candidate | implemented | unsupported |
| `background` | Candidate | implemented | implemented |
| `background-attachment` | Candidate | implemented | implemented |
| `background-blend-mode` | Candidate | implemented | implemented |
| `background-clip` | Candidate | implemented | implemented |
| `background-color` | Candidate | implemented | implemented |
| `background-image` | Candidate | implemented | implemented |
| `background-origin` | Candidate | implemented | implemented |
| `background-position` | Candidate | implemented | implemented |
| `background-position-block` | Candidate | implemented | implemented |
| `background-position-inline` | Candidate | implemented | implemented |
| `background-position-x` | Candidate | implemented | implemented |
| `background-position-y` | Candidate | implemented | implemented |
| `background-repeat` | Candidate | implemented | implemented |
| `background-repeat-block` | Candidate | implemented | implemented |
| `background-repeat-inline` | Candidate | implemented | implemented |
| `background-repeat-x` | Candidate | implemented | implemented |
| `background-repeat-y` | Candidate | implemented | implemented |
| `background-size` | Candidate | implemented | implemented |
| `background-tbd` | Placeholder | implemented | unsupported |
| `baseline-shift` | Candidate | implemented | unsupported |
| `baseline-source` | Candidate | implemented | unsupported |
| `block-ellipsis` | Candidate | implemented | unsupported |
| `block-size` | Candidate | implemented | implemented |
| `block-step` | Candidate | implemented | unsupported |
| `block-step-align` | Candidate | implemented | unsupported |
| `block-step-insert` | Candidate | implemented | unsupported |
| `block-step-round` | Candidate | implemented | unsupported |
| `block-step-size` | Candidate | implemented | unsupported |
| `bookmark-label` | Candidate | implemented | implemented |
| `bookmark-level` | Candidate | implemented | implemented |
| `bookmark-state` | Candidate | implemented | implemented |
| `border` | Candidate | implemented | implemented |
| `border-block` | Candidate | implemented | implemented |
| `border-block-clip` | Candidate | implemented | unsupported |
| `border-block-color` | Candidate | implemented | implemented |
| `border-block-end` | Candidate | implemented | implemented |
| `border-block-end-clip` | Candidate | implemented | unsupported |
| `border-block-end-color` | Candidate | implemented | implemented |
| `border-block-end-radius` | Candidate | implemented | implemented |
| `border-block-end-style` | Candidate | implemented | implemented |
| `border-block-end-width` | Candidate | implemented | implemented |
| `border-block-start` | Candidate | implemented | implemented |
| `border-block-start-clip` | Candidate | implemented | unsupported |
| `border-block-start-color` | Candidate | implemented | implemented |
| `border-block-start-radius` | Candidate | implemented | implemented |
| `border-block-start-style` | Candidate | implemented | implemented |
| `border-block-start-width` | Candidate | implemented | implemented |
| `border-block-style` | Candidate | implemented | implemented |
| `border-block-width` | Candidate | implemented | implemented |
| `border-bottom` | Candidate | implemented | implemented |
| `border-bottom-clip` | Candidate | implemented | unsupported |
| `border-bottom-color` | Candidate | implemented | implemented |
| `border-bottom-left-radius` | Candidate | implemented | implemented |
| `border-bottom-radius` | Candidate | implemented | implemented |
| `border-bottom-right-radius` | Candidate | implemented | implemented |
| `border-bottom-style` | Candidate | implemented | implemented |
| `border-bottom-width` | Candidate | implemented | implemented |
| `border-boundary` | Candidate | implemented | unsupported |
| `border-clip` | Candidate | implemented | unsupported |
| `border-collapse` | Candidate | implemented | implemented |
| `border-color` | Candidate | implemented | implemented |
| `border-end-end-radius` | Candidate | implemented | implemented |
| `border-end-start-radius` | Candidate | implemented | implemented |
| `border-image` | Candidate | implemented | implemented |
| `border-image-outset` | Candidate | implemented | implemented |
| `border-image-repeat` | Candidate | implemented | implemented |
| `border-image-slice` | Candidate | implemented | implemented |
| `border-image-source` | Candidate | implemented | implemented |
| `border-image-width` | Candidate | implemented | implemented |
| `border-inline` | Candidate | implemented | implemented |
| `border-inline-clip` | Candidate | implemented | unsupported |
| `border-inline-color` | Candidate | implemented | implemented |
| `border-inline-end` | Candidate | implemented | implemented |
| `border-inline-end-clip` | Candidate | implemented | unsupported |
| `border-inline-end-color` | Candidate | implemented | implemented |
| `border-inline-end-radius` | Candidate | implemented | implemented |
| `border-inline-end-style` | Candidate | implemented | implemented |
| `border-inline-end-width` | Candidate | implemented | implemented |
| `border-inline-start` | Candidate | implemented | implemented |
| `border-inline-start-clip` | Candidate | implemented | unsupported |
| `border-inline-start-color` | Candidate | implemented | implemented |
| `border-inline-start-radius` | Candidate | implemented | implemented |
| `border-inline-start-style` | Candidate | implemented | implemented |
| `border-inline-start-width` | Candidate | implemented | implemented |
| `border-inline-style` | Candidate | implemented | implemented |
| `border-inline-width` | Candidate | implemented | implemented |
| `border-left` | Candidate | implemented | implemented |
| `border-left-clip` | Candidate | implemented | unsupported |
| `border-left-color` | Candidate | implemented | implemented |
| `border-left-radius` | Candidate | implemented | implemented |
| `border-left-style` | Candidate | implemented | implemented |
| `border-left-width` | Candidate | implemented | implemented |
| `border-limit` | Candidate | implemented | unsupported |
| `border-radius` | Candidate | implemented | implemented |
| `border-right` | Candidate | implemented | implemented |
| `border-right-clip` | Candidate | implemented | unsupported |
| `border-right-color` | Candidate | implemented | implemented |
| `border-right-radius` | Candidate | implemented | implemented |
| `border-right-style` | Candidate | implemented | implemented |
| `border-right-width` | Candidate | implemented | implemented |
| `border-shape` | Candidate | implemented | unsupported |
| `border-spacing` | Candidate | implemented | implemented |
| `border-start-end-radius` | Candidate | implemented | implemented |
| `border-start-start-radius` | Candidate | implemented | implemented |
| `border-style` | Candidate | implemented | implemented |
| `border-top` | Candidate | implemented | implemented |
| `border-top-clip` | Candidate | implemented | unsupported |
| `border-top-color` | Candidate | implemented | implemented |
| `border-top-left-radius` | Candidate | implemented | implemented |
| `border-top-radius` | Candidate | implemented | implemented |
| `border-top-right-radius` | Candidate | implemented | implemented |
| `border-top-style` | Candidate | implemented | implemented |
| `border-top-width` | Candidate | implemented | implemented |
| `border-width` | Candidate | implemented | implemented |
| `bottom` | Candidate | implemented | implemented |
| `box-decoration-break` | Candidate | implemented | implemented |
| `box-shadow` | Candidate | implemented | implemented |
| `box-shadow-blur` | Candidate | implemented | implemented |
| `box-shadow-color` | Candidate | implemented | implemented |
| `box-shadow-inset` | Candidate | implemented | implemented (extension) |
| `box-shadow-offset` | Candidate | implemented | implemented |
| `box-shadow-position` | Candidate | implemented | implemented |
| `box-shadow-spread` | Candidate | implemented | implemented |
| `box-sizing` | Candidate | implemented | implemented |
| `box-snap` | Candidate | implemented | unsupported |
| `break-after` | Candidate | implemented | implemented |
| `break-before` | Candidate | implemented | implemented |
| `break-inside` | Candidate | implemented | implemented |
| `caption-side` | Candidate | implemented | implemented |
| `caret` | Interactive controls and navigation | implemented | unsupported |
| `caret-animation` | Interactive controls and navigation | implemented | unsupported |
| `caret-shape` | Interactive controls and navigation | implemented | unsupported |
| `clear` | Candidate | implemented | implemented |
| `clip` | Candidate | implemented | unsupported |
| `clip-path` | Candidate | implemented | unsupported |
| `clip-rule` | Candidate | implemented | unsupported |
| `color` | Candidate | implemented | implemented |
| `color-adjust` | Candidate | implemented | implemented |
| `color-interpolation` | Candidate | implemented | unsupported |
| `color-interpolation-filters` | Candidate | implemented | unsupported |
| `color-scheme` | Candidate | implemented | implemented |
| `column-count` | Candidate | implemented | implemented |
| `column-fill` | Candidate | implemented | implemented |
| `column-gap` | Candidate | implemented | implemented |
| `column-height` | Candidate | implemented | implemented |
| `column-rule` | Candidate | implemented | implemented |
| `column-rule-break` | Candidate | implemented | unsupported |
| `column-rule-color` | Candidate | implemented | implemented |
| `column-rule-inset` | Candidate | implemented | unsupported |
| `column-rule-inset-cap` | Candidate | implemented | unsupported |
| `column-rule-inset-cap-end` | Candidate | implemented | unsupported |
| `column-rule-inset-cap-start` | Candidate | implemented | unsupported |
| `column-rule-inset-end` | Candidate | implemented | unsupported |
| `column-rule-inset-junction` | Candidate | implemented | unsupported |
| `column-rule-inset-junction-end` | Candidate | implemented | unsupported |
| `column-rule-inset-junction-start` | Candidate | implemented | unsupported |
| `column-rule-inset-start` | Candidate | implemented | unsupported |
| `column-rule-style` | Candidate | implemented | implemented |
| `column-rule-visibility-items` | Candidate | implemented | unsupported |
| `column-rule-width` | Candidate | implemented | implemented |
| `column-span` | Candidate | implemented | implemented |
| `column-width` | Candidate | implemented | implemented |
| `column-wrap` | Candidate | implemented | implemented |
| `columns` | Candidate | implemented | implemented |
| `contain` | Candidate | implemented | implemented |
| `contain-intrinsic-block-size` | Candidate | implemented | implemented |
| `contain-intrinsic-height` | Candidate | implemented | implemented |
| `contain-intrinsic-inline-size` | Candidate | implemented | implemented |
| `contain-intrinsic-size` | Candidate | implemented | implemented |
| `contain-intrinsic-width` | Candidate | implemented | implemented |
| `container` | Candidate | implemented | implemented |
| `container-name` | Candidate | implemented | implemented |
| `container-type` | Candidate | implemented | implemented |
| `content` | Candidate | implemented | implemented |
| `content-visibility` | Candidate | implemented | implemented |
| `continue` | Candidate | implemented | unsupported |
| `copy-into` | Candidate | implemented | unsupported |
| `corner` | Candidate | implemented | unsupported |
| `corner-block-end` | Candidate | implemented | unsupported |
| `corner-block-end-shape` | Candidate | implemented | unsupported |
| `corner-block-start` | Candidate | implemented | unsupported |
| `corner-block-start-shape` | Candidate | implemented | unsupported |
| `corner-bottom` | Candidate | implemented | unsupported |
| `corner-bottom-left` | Candidate | implemented | unsupported |
| `corner-bottom-left-shape` | Candidate | implemented | unsupported |
| `corner-bottom-right` | Candidate | implemented | unsupported |
| `corner-bottom-right-shape` | Candidate | implemented | unsupported |
| `corner-bottom-shape` | Candidate | implemented | unsupported |
| `corner-end-end` | Candidate | implemented | unsupported |
| `corner-end-end-shape` | Candidate | implemented | unsupported |
| `corner-end-start` | Candidate | implemented | unsupported |
| `corner-end-start-shape` | Candidate | implemented | unsupported |
| `corner-inline-end` | Candidate | implemented | unsupported |
| `corner-inline-end-shape` | Candidate | implemented | unsupported |
| `corner-inline-start` | Candidate | implemented | unsupported |
| `corner-inline-start-shape` | Candidate | implemented | unsupported |
| `corner-left` | Candidate | implemented | unsupported |
| `corner-left-shape` | Candidate | implemented | unsupported |
| `corner-right` | Candidate | implemented | unsupported |
| `corner-right-shape` | Candidate | implemented | unsupported |
| `corner-shape` | Candidate | implemented | unsupported |
| `corner-start-end` | Candidate | implemented | unsupported |
| `corner-start-end-shape` | Candidate | implemented | unsupported |
| `corner-start-start` | Candidate | implemented | unsupported |
| `corner-start-start-shape` | Candidate | implemented | unsupported |
| `corner-top` | Candidate | implemented | unsupported |
| `corner-top-left` | Candidate | implemented | unsupported |
| `corner-top-left-shape` | Candidate | implemented | unsupported |
| `corner-top-right` | Candidate | implemented | unsupported |
| `corner-top-right-shape` | Candidate | implemented | unsupported |
| `corner-top-shape` | Candidate | implemented | unsupported |
| `counter-increment` | Candidate | implemented | implemented |
| `counter-reset` | Candidate | implemented | implemented |
| `counter-set` | Candidate | implemented | implemented |
| `cue` | Speech and audio | implemented | unsupported |
| `cue-after` | Speech and audio | implemented | unsupported |
| `cue-before` | Speech and audio | implemented | unsupported |
| `cx` | Candidate | implemented | unsupported |
| `cy` | Candidate | implemented | unsupported |
| `d` | Candidate | implemented | unsupported |
| `direction` | Candidate | implemented | implemented |
| `display` | Candidate | implemented | implemented |
| `dominant-baseline` | Candidate | implemented | unsupported |
| `dynamic-range-limit` | Screen and browser controls | implemented | implemented |
| `empty-cells` | Candidate | implemented | implemented |
| `event-trigger` | Motion and timing | implemented | unsupported |
| `event-trigger-name` | Motion and timing | implemented | unsupported |
| `event-trigger-source` | Motion and timing | implemented | unsupported |
| `field-sizing` | Candidate | implemented | unsupported |
| `fill` | Candidate | implemented | implemented |
| `fill-break` | Candidate | implemented | unsupported |
| `fill-color` | Candidate | implemented | unsupported |
| `fill-image` | Candidate | implemented | unsupported |
| `fill-opacity` | Candidate | implemented | implemented |
| `fill-origin` | Candidate | implemented | unsupported |
| `fill-position` | Candidate | implemented | unsupported |
| `fill-repeat` | Candidate | implemented | unsupported |
| `fill-rule` | Candidate | implemented | unsupported |
| `fill-size` | Candidate | implemented | unsupported |
| `filter` | Candidate | implemented | implemented |
| `flex` | Candidate | implemented | implemented |
| `flex-basis` | Candidate | implemented | implemented |
| `flex-direction` | Candidate | implemented | implemented |
| `flex-flow` | Candidate | implemented | implemented |
| `flex-grow` | Candidate | implemented | implemented |
| `flex-line-count` | Candidate | implemented | unsupported |
| `flex-shrink` | Candidate | implemented | implemented |
| `flex-wrap` | Candidate | implemented | implemented |
| `float` | Candidate | implemented | implemented |
| `float-defer` | Candidate | implemented | unsupported |
| `float-offset` | Candidate | implemented | implemented |
| `float-reference` | Candidate | implemented | implemented |
| `flood-color` | Candidate | implemented | unsupported |
| `flood-opacity` | Candidate | implemented | unsupported |
| `flow-from` | Candidate | implemented | unsupported |
| `flow-into` | Candidate | implemented | unsupported |
| `flow-tolerance` | Candidate | implemented | unsupported |
| `font` | Candidate | implemented | implemented |
| `font-family` | Candidate | implemented | implemented |
| `font-feature-settings` | Candidate | implemented | implemented |
| `font-kerning` | Candidate | implemented | implemented |
| `font-language-override` | Candidate | implemented | implemented |
| `font-optical-sizing` | Candidate | implemented | implemented |
| `font-palette` | Candidate | implemented | implemented |
| `font-size` | Candidate | implemented | implemented |
| `font-size-adjust` | Candidate | implemented | implemented |
| `font-style` | Candidate | implemented | implemented |
| `font-synthesis` | Candidate | implemented | implemented |
| `font-synthesis-position` | Candidate | implemented | implemented |
| `font-synthesis-small-caps` | Candidate | implemented | implemented |
| `font-synthesis-style` | Candidate | implemented | implemented |
| `font-synthesis-weight` | Candidate | implemented | implemented |
| `font-variant` | Candidate | implemented | implemented |
| `font-variant-alternates` | Candidate | implemented | implemented |
| `font-variant-caps` | Candidate | implemented | implemented |
| `font-variant-east-asian` | Candidate | implemented | implemented |
| `font-variant-emoji` | Candidate | implemented | implemented |
| `font-variant-ligatures` | Candidate | implemented | implemented |
| `font-variant-numeric` | Candidate | implemented | implemented |
| `font-variant-position` | Candidate | implemented | implemented |
| `font-variation-settings` | Candidate | implemented | implemented |
| `font-weight` | Candidate | implemented | implemented |
| `font-width` | Candidate | implemented | implemented |
| `footnote-display` | Candidate | implemented | implemented |
| `footnote-policy` | Candidate | implemented | implemented |
| `forced-color-adjust` | Screen and browser controls | implemented | implemented |
| `frame-sizing` | Candidate | implemented | unsupported |
| `gap` | Candidate | implemented | implemented |
| `glyph-orientation-vertical` | Candidate | implemented | unsupported |
| `grid` | Candidate | implemented | implemented |
| `grid-area` | Candidate | implemented | implemented |
| `grid-auto-columns` | Candidate | implemented | implemented |
| `grid-auto-flow` | Candidate | implemented | implemented |
| `grid-auto-rows` | Candidate | implemented | implemented |
| `grid-column` | Candidate | implemented | implemented |
| `grid-column-end` | Candidate | implemented | implemented |
| `grid-column-start` | Candidate | implemented | implemented |
| `grid-row` | Candidate | implemented | implemented |
| `grid-row-end` | Candidate | implemented | implemented |
| `grid-row-start` | Candidate | implemented | implemented |
| `grid-template` | Candidate | implemented | implemented |
| `grid-template-areas` | Candidate | implemented | implemented |
| `grid-template-columns` | Candidate | implemented | implemented |
| `grid-template-rows` | Candidate | implemented | implemented |
| `hanging-punctuation` | Candidate | implemented | implemented |
| `height` | Candidate | implemented | implemented |
| `hyphenate-character` | Candidate | implemented | implemented |
| `hyphenate-limit-chars` | Candidate | implemented | implemented |
| `hyphenate-limit-last` | Candidate | implemented | implemented |
| `hyphenate-limit-lines` | Candidate | implemented | implemented |
| `hyphenate-limit-zone` | Candidate | implemented | implemented |
| `hyphens` | Candidate | implemented | implemented |
| `image-animation` | Motion and timing | implemented | unsupported |
| `image-orientation` | Candidate | implemented | implemented |
| `image-rendering` | Candidate | implemented | unsupported |
| `image-resolution` | Candidate | implemented | implemented |
| `initial-letter` | Candidate | implemented | implemented |
| `initial-letter-align` | Candidate | implemented | implemented |
| `initial-letter-wrap` | Candidate | implemented | implemented |
| `inline-size` | Candidate | implemented | implemented |
| `inline-sizing` | Candidate | implemented | implemented |
| `input-security` | Interactive controls and navigation | implemented | unsupported |
| `inset` | Candidate | implemented | implemented |
| `inset-block` | Candidate | implemented | implemented |
| `inset-block-end` | Candidate | implemented | implemented |
| `inset-block-start` | Candidate | implemented | implemented |
| `inset-inline` | Candidate | implemented | implemented |
| `inset-inline-end` | Candidate | implemented | implemented |
| `inset-inline-start` | Candidate | implemented | implemented |
| `interactivity` | Interactive controls and navigation | implemented | unsupported |
| `interest-delay` | Interactive controls and navigation | implemented | unsupported |
| `interest-delay-end` | Interactive controls and navigation | implemented | unsupported |
| `interest-delay-start` | Interactive controls and navigation | implemented | unsupported |
| `interpolate-size` | Motion and timing | implemented | unsupported |
| `isolation` | Candidate | implemented | implemented |
| `justify-content` | Candidate | implemented | implemented |
| `justify-items` | Candidate | implemented | implemented |
| `justify-self` | Candidate | implemented | implemented |
| `left` | Candidate | implemented | implemented |
| `letter-spacing` | Candidate | implemented | implemented |
| `lighting-color` | Candidate | implemented | unsupported |
| `line-break` | Candidate | implemented | implemented |
| `line-clamp` | Candidate | implemented | implemented |
| `line-fit-edge` | Candidate | implemented | unsupported |
| `line-grid` | Candidate | implemented | unsupported |
| `line-height` | Candidate | implemented | implemented |
| `line-height-step` | Candidate | implemented | unsupported |
| `line-padding` | Candidate | implemented | unsupported |
| `line-snap` | Candidate | implemented | unsupported |
| `link-parameters` | Candidate | implemented | unsupported |
| `list-style` | Candidate | implemented | implemented |
| `list-style-image` | Candidate | implemented | implemented |
| `list-style-position` | Candidate | implemented | implemented |
| `list-style-type` | Candidate | implemented | implemented |
| `margin` | Candidate | implemented | implemented |
| `margin-block` | Candidate | implemented | implemented |
| `margin-block-end` | Candidate | implemented | implemented |
| `margin-block-start` | Candidate | implemented | implemented |
| `margin-bottom` | Candidate | implemented | implemented |
| `margin-break` | Candidate | implemented | implemented |
| `margin-inline` | Candidate | implemented | implemented |
| `margin-inline-end` | Candidate | implemented | implemented |
| `margin-inline-start` | Candidate | implemented | implemented |
| `margin-left` | Candidate | implemented | implemented |
| `margin-right` | Candidate | implemented | implemented |
| `margin-top` | Candidate | implemented | implemented |
| `margin-trim` | Candidate | implemented | implemented |
| `marker` | Candidate | implemented | unsupported |
| `marker-end` | Candidate | implemented | unsupported |
| `marker-mid` | Candidate | implemented | unsupported |
| `marker-side` | Candidate | implemented | unsupported |
| `marker-start` | Candidate | implemented | unsupported |
| `mask` | Candidate | implemented | unsupported |
| `mask-border` | Candidate | implemented | unsupported |
| `mask-border-mode` | Candidate | implemented | unsupported |
| `mask-border-outset` | Candidate | implemented | unsupported |
| `mask-border-repeat` | Candidate | implemented | unsupported |
| `mask-border-slice` | Candidate | implemented | unsupported |
| `mask-border-source` | Candidate | implemented | unsupported |
| `mask-border-width` | Candidate | implemented | unsupported |
| `mask-clip` | Candidate | implemented | unsupported |
| `mask-composite` | Candidate | implemented | unsupported |
| `mask-image` | Candidate | implemented | unsupported |
| `mask-mode` | Candidate | implemented | unsupported |
| `mask-origin` | Candidate | implemented | unsupported |
| `mask-position` | Candidate | implemented | unsupported |
| `mask-repeat` | Candidate | implemented | unsupported |
| `mask-size` | Candidate | implemented | unsupported |
| `mask-type` | Candidate | implemented | unsupported |
| `math-depth` | Candidate | implemented | unsupported |
| `math-shift` | Candidate | implemented | unsupported |
| `math-style` | Candidate | implemented | unsupported |
| `max-block-size` | Candidate | implemented | implemented |
| `max-height` | Candidate | implemented | implemented |
| `max-inline-size` | Candidate | implemented | implemented |
| `max-lines` | Candidate | implemented | implemented |
| `max-size` | Candidate | implemented | implemented (extension) |
| `max-width` | Candidate | implemented | implemented |
| `min-block-size` | Candidate | implemented | implemented |
| `min-height` | Candidate | implemented | implemented |
| `min-inline-size` | Candidate | implemented | implemented |
| `min-intrinsic-sizing` | Candidate | implemented | unsupported |
| `min-size` | Candidate | implemented | implemented (extension) |
| `min-width` | Candidate | implemented | implemented |
| `mix-blend-mode` | Candidate | implemented | implemented |
| `nav-down` | Interactive controls and navigation | implemented | unsupported |
| `nav-left` | Interactive controls and navigation | implemented | unsupported |
| `nav-right` | Interactive controls and navigation | implemented | unsupported |
| `nav-up` | Interactive controls and navigation | implemented | unsupported |
| `object-fit` | Candidate | implemented | implemented |
| `object-position` | Candidate | implemented | implemented |
| `object-view-box` | Candidate | implemented | implemented |
| `offset` | Candidate | implemented | unsupported |
| `offset-anchor` | Candidate | implemented | unsupported |
| `offset-distance` | Candidate | implemented | unsupported |
| `offset-path` | Candidate | implemented | unsupported |
| `offset-position` | Candidate | implemented | unsupported |
| `offset-rotate` | Candidate | implemented | unsupported |
| `opacity` | Candidate | implemented | implemented |
| `order` | Candidate | implemented | implemented |
| `orphans` | Candidate | implemented | implemented |
| `outline` | Candidate | implemented | implemented |
| `outline-color` | Candidate | implemented | implemented |
| `outline-offset` | Candidate | implemented | implemented |
| `outline-style` | Candidate | implemented | implemented |
| `outline-width` | Candidate | implemented | implemented |
| `overflow` | Candidate | implemented | implemented |
| `overflow-anchor` | Scrolling | implemented | unsupported |
| `overflow-block` | Candidate | implemented | implemented |
| `overflow-clip-margin` | Candidate | implemented | implemented |
| `overflow-clip-margin-block` | Candidate | implemented | implemented |
| `overflow-clip-margin-block-end` | Candidate | implemented | implemented |
| `overflow-clip-margin-block-start` | Candidate | implemented | implemented |
| `overflow-clip-margin-bottom` | Candidate | implemented | implemented |
| `overflow-clip-margin-inline` | Candidate | implemented | implemented |
| `overflow-clip-margin-inline-end` | Candidate | implemented | implemented |
| `overflow-clip-margin-inline-start` | Candidate | implemented | implemented |
| `overflow-clip-margin-left` | Candidate | implemented | implemented |
| `overflow-clip-margin-right` | Candidate | implemented | implemented |
| `overflow-clip-margin-top` | Candidate | implemented | implemented |
| `overflow-inline` | Candidate | implemented | implemented |
| `overflow-wrap` | Candidate | implemented | implemented |
| `overflow-x` | Candidate | implemented | implemented |
| `overflow-y` | Candidate | implemented | implemented |
| `overlay` | Screen and browser controls | implemented | unsupported |
| `overscroll-behavior` | Scrolling | implemented | unsupported |
| `overscroll-behavior-block` | Scrolling | implemented | unsupported |
| `overscroll-behavior-inline` | Scrolling | implemented | unsupported |
| `overscroll-behavior-x` | Scrolling | implemented | unsupported |
| `overscroll-behavior-y` | Scrolling | implemented | unsupported |
| `padding` | Candidate | implemented | implemented |
| `padding-block` | Candidate | implemented | implemented |
| `padding-block-end` | Candidate | implemented | implemented |
| `padding-block-start` | Candidate | implemented | implemented |
| `padding-bottom` | Candidate | implemented | implemented |
| `padding-inline` | Candidate | implemented | implemented |
| `padding-inline-end` | Candidate | implemented | implemented |
| `padding-inline-start` | Candidate | implemented | implemented |
| `padding-left` | Candidate | implemented | implemented |
| `padding-right` | Candidate | implemented | implemented |
| `padding-top` | Candidate | implemented | implemented |
| `paint-order` | Candidate | implemented | unsupported |
| `path-length` | Candidate | implemented | unsupported |
| `pause` | Speech and audio | implemented | unsupported |
| `pause-after` | Speech and audio | implemented | unsupported |
| `pause-before` | Speech and audio | implemented | unsupported |
| `perspective` | Candidate | implemented | unsupported |
| `perspective-origin` | Candidate | implemented | unsupported |
| `place-content` | Candidate | implemented | implemented |
| `place-items` | Candidate | implemented | implemented |
| `place-self` | Candidate | implemented | implemented |
| `pointer-timeline` | Interactive controls and navigation | implemented | unsupported |
| `pointer-timeline-axis` | Interactive controls and navigation | implemented | unsupported |
| `pointer-timeline-name` | Interactive controls and navigation | implemented | unsupported |
| `position` | Candidate | implemented | implemented |
| `position-anchor` | Candidate | implemented | unsupported |
| `position-area` | Candidate | implemented | unsupported |
| `position-try` | Candidate | implemented | unsupported |
| `position-try-fallbacks` | Candidate | implemented | unsupported |
| `position-try-order` | Candidate | implemented | unsupported |
| `position-visibility` | Candidate | implemented | unsupported |
| `print-color-adjust` | Candidate | implemented | implemented |
| `quotes` | Candidate | implemented | implemented |
| `r` | Candidate | implemented | unsupported |
| `reading-flow` | Candidate | implemented | unsupported |
| `reading-order` | Candidate | implemented | unsupported |
| `region-fragment` | Candidate | implemented | unsupported |
| `rest` | Speech and audio | implemented | unsupported |
| `rest-after` | Speech and audio | implemented | unsupported |
| `rest-before` | Speech and audio | implemented | unsupported |
| `right` | Candidate | implemented | implemented |
| `rotate` | Candidate | implemented | implemented |
| `row-gap` | Candidate | implemented | implemented |
| `row-rule` | Candidate | implemented | unsupported |
| `row-rule-break` | Candidate | implemented | unsupported |
| `row-rule-color` | Candidate | implemented | unsupported |
| `row-rule-inset` | Candidate | implemented | unsupported |
| `row-rule-inset-cap` | Candidate | implemented | unsupported |
| `row-rule-inset-cap-end` | Candidate | implemented | unsupported |
| `row-rule-inset-cap-start` | Candidate | implemented | unsupported |
| `row-rule-inset-end` | Candidate | implemented | unsupported |
| `row-rule-inset-junction` | Candidate | implemented | unsupported |
| `row-rule-inset-junction-end` | Candidate | implemented | unsupported |
| `row-rule-inset-junction-start` | Candidate | implemented | unsupported |
| `row-rule-inset-start` | Candidate | implemented | unsupported |
| `row-rule-style` | Candidate | implemented | unsupported |
| `row-rule-visibility-items` | Candidate | implemented | unsupported |
| `row-rule-width` | Candidate | implemented | unsupported |
| `ruby-align` | Candidate | implemented | unsupported |
| `ruby-merge` | Candidate | implemented | unsupported |
| `ruby-overhang` | Candidate | implemented | unsupported |
| `ruby-position` | Candidate | implemented | unsupported |
| `rule` | Candidate | implemented | unsupported |
| `rule-break` | Candidate | implemented | unsupported |
| `rule-color` | Candidate | implemented | unsupported |
| `rule-inset` | Candidate | implemented | unsupported |
| `rule-inset-cap` | Candidate | implemented | unsupported |
| `rule-inset-end` | Candidate | implemented | unsupported |
| `rule-inset-junction` | Candidate | implemented | unsupported |
| `rule-inset-start` | Candidate | implemented | unsupported |
| `rule-overlap` | Candidate | implemented | unsupported |
| `rule-style` | Candidate | implemented | unsupported |
| `rule-visibility-items` | Candidate | implemented | unsupported |
| `rule-width` | Candidate | implemented | unsupported |
| `rx` | Candidate | implemented | unsupported |
| `ry` | Candidate | implemented | unsupported |
| `scale` | Candidate | implemented | implemented |
| `scroll-axis-lock` | Scrolling | implemented | unsupported |
| `scroll-behavior` | Scrolling | implemented | unsupported |
| `scroll-initial-target` | Scrolling | implemented | unsupported |
| `scroll-margin` | Scrolling | implemented | unsupported |
| `scroll-margin-block` | Scrolling | implemented | unsupported |
| `scroll-margin-block-end` | Scrolling | implemented | unsupported |
| `scroll-margin-block-start` | Scrolling | implemented | unsupported |
| `scroll-margin-bottom` | Scrolling | implemented | unsupported |
| `scroll-margin-inline` | Scrolling | implemented | unsupported |
| `scroll-margin-inline-end` | Scrolling | implemented | unsupported |
| `scroll-margin-inline-start` | Scrolling | implemented | unsupported |
| `scroll-margin-left` | Scrolling | implemented | unsupported |
| `scroll-margin-right` | Scrolling | implemented | unsupported |
| `scroll-margin-top` | Scrolling | implemented | unsupported |
| `scroll-marker-group` | Scrolling | implemented | unsupported |
| `scroll-padding` | Scrolling | implemented | unsupported |
| `scroll-padding-block` | Scrolling | implemented | unsupported |
| `scroll-padding-block-end` | Scrolling | implemented | unsupported |
| `scroll-padding-block-start` | Scrolling | implemented | unsupported |
| `scroll-padding-bottom` | Scrolling | implemented | unsupported |
| `scroll-padding-inline` | Scrolling | implemented | unsupported |
| `scroll-padding-inline-end` | Scrolling | implemented | unsupported |
| `scroll-padding-inline-start` | Scrolling | implemented | unsupported |
| `scroll-padding-left` | Scrolling | implemented | unsupported |
| `scroll-padding-right` | Scrolling | implemented | unsupported |
| `scroll-padding-top` | Scrolling | implemented | unsupported |
| `scroll-snap-align` | Scrolling | implemented | unsupported |
| `scroll-snap-stop` | Scrolling | implemented | unsupported |
| `scroll-snap-type` | Scrolling | implemented | unsupported |
| `scroll-target-group` | Scrolling | implemented | unsupported |
| `scroll-timeline` | Scrolling | implemented | unsupported |
| `scroll-timeline-axis` | Scrolling | implemented | unsupported |
| `scroll-timeline-name` | Scrolling | implemented | unsupported |
| `scrollbar-color` | Scrolling | implemented | unsupported |
| `scrollbar-gutter` | Scrolling | implemented | unsupported |
| `scrollbar-width` | Scrolling | implemented | unsupported |
| `shape-image-threshold` | Candidate | implemented | unsupported |
| `shape-inside` | Candidate | implemented | unsupported |
| `shape-margin` | Candidate | implemented | implemented |
| `shape-outside` | Candidate | implemented | implemented |
| `shape-padding` | Candidate | implemented | unsupported |
| `shape-rendering` | Candidate | implemented | unsupported |
| `size` | Candidate | implemented | implemented (extension) |
| `slider-orientation` | Interactive controls and navigation | implemented | unsupported |
| `spatial-navigation-action` | Interactive controls and navigation | implemented | unsupported |
| `spatial-navigation-contain` | Interactive controls and navigation | implemented | unsupported |
| `spatial-navigation-function` | Interactive controls and navigation | implemented | unsupported |
| `speak` | Speech and audio | implemented | unsupported |
| `speak-as` | Speech and audio | implemented | unsupported |
| `stop-color` | Candidate | implemented | unsupported |
| `stop-opacity` | Candidate | implemented | unsupported |
| `string-set` | Candidate | implemented | implemented |
| `stroke` | Candidate | implemented | implemented |
| `stroke-align` | Candidate | implemented | unsupported |
| `stroke-alignment` | Candidate | implemented | unsupported |
| `stroke-break` | Candidate | implemented | unsupported |
| `stroke-color` | Candidate | implemented | unsupported |
| `stroke-dash-corner` | Candidate | implemented | unsupported |
| `stroke-dash-justify` | Candidate | implemented | unsupported |
| `stroke-dashadjust` | Candidate | implemented | unsupported |
| `stroke-dasharray` | Candidate | implemented | unsupported |
| `stroke-dashcorner` | Candidate | implemented | unsupported |
| `stroke-dashoffset` | Candidate | implemented | unsupported |
| `stroke-image` | Candidate | implemented | unsupported |
| `stroke-linecap` | Candidate | implemented | unsupported |
| `stroke-linejoin` | Candidate | implemented | unsupported |
| `stroke-miterlimit` | Candidate | implemented | unsupported |
| `stroke-opacity` | Candidate | implemented | implemented |
| `stroke-origin` | Candidate | implemented | unsupported |
| `stroke-position` | Candidate | implemented | unsupported |
| `stroke-repeat` | Candidate | implemented | unsupported |
| `stroke-size` | Candidate | implemented | unsupported |
| `stroke-width` | Candidate | implemented | implemented |
| `tab-size` | Candidate | implemented | implemented |
| `table-layout` | Candidate | implemented | implemented |
| `text-align` | Candidate | implemented | implemented |
| `text-align-all` | Candidate | implemented | implemented |
| `text-align-last` | Candidate | implemented | implemented |
| `text-anchor` | Candidate | implemented | unsupported |
| `text-autospace` | Candidate | implemented | implemented |
| `text-box` | Candidate | implemented | implemented |
| `text-box-edge` | Candidate | implemented | implemented |
| `text-box-trim` | Candidate | implemented | implemented |
| `text-combine-upright` | Candidate | implemented | implemented |
| `text-decoration` | Candidate | implemented | implemented |
| `text-decoration-color` | Candidate | implemented | implemented |
| `text-decoration-inset` | Candidate | implemented | implemented |
| `text-decoration-line` | Candidate | implemented | implemented |
| `text-decoration-skip` | Candidate | implemented | implemented |
| `text-decoration-skip-box` | Candidate | implemented | implemented |
| `text-decoration-skip-ink` | Candidate | implemented | implemented |
| `text-decoration-skip-self` | Candidate | implemented | implemented |
| `text-decoration-skip-spaces` | Candidate | implemented | implemented |
| `text-decoration-style` | Candidate | implemented | implemented |
| `text-decoration-thickness` | Candidate | implemented | implemented |
| `text-emphasis` | Candidate | implemented | implemented |
| `text-emphasis-color` | Candidate | implemented | implemented |
| `text-emphasis-position` | Candidate | implemented | implemented |
| `text-emphasis-skip` | Candidate | implemented | implemented |
| `text-emphasis-style` | Candidate | implemented | implemented |
| `text-fit` | Candidate | implemented | unsupported |
| `text-group-align` | Candidate | implemented | implemented |
| `text-indent` | Candidate | implemented | implemented |
| `text-justify` | Candidate | implemented | implemented |
| `text-orientation` | Candidate | implemented | implemented |
| `text-overflow` | Candidate | implemented | implemented |
| `text-rendering` | Candidate | implemented | unsupported |
| `text-shadow` | Candidate | implemented | implemented |
| `text-size-adjust` | Screen and browser controls | implemented | unsupported |
| `text-spacing` | Candidate | implemented | implemented |
| `text-spacing-trim` | Candidate | implemented | implemented |
| `text-transform` | Candidate | implemented | implemented |
| `text-underline-offset` | Candidate | implemented | implemented |
| `text-underline-position` | Candidate | implemented | implemented |
| `text-wrap` | Candidate | implemented | implemented |
| `text-wrap-mode` | Candidate | implemented | implemented |
| `text-wrap-style` | Candidate | implemented | implemented |
| `timeline-scope` | Motion and timing | implemented | unsupported |
| `timeline-trigger` | Motion and timing | implemented | unsupported |
| `timeline-trigger-activation-range` | Motion and timing | implemented | unsupported |
| `timeline-trigger-activation-range-end` | Motion and timing | implemented | unsupported |
| `timeline-trigger-activation-range-start` | Motion and timing | implemented | unsupported |
| `timeline-trigger-active-range` | Motion and timing | implemented | unsupported |
| `timeline-trigger-active-range-end` | Motion and timing | implemented | unsupported |
| `timeline-trigger-active-range-start` | Motion and timing | implemented | unsupported |
| `timeline-trigger-name` | Motion and timing | implemented | unsupported |
| `timeline-trigger-source` | Motion and timing | implemented | unsupported |
| `top` | Candidate | implemented | implemented |
| `transform` | Candidate | implemented | implemented |
| `transform-box` | Candidate | implemented | implemented |
| `transform-origin` | Candidate | implemented | implemented |
| `transform-style` | Candidate | implemented | unsupported |
| `transition` | Motion and timing | implemented | unsupported |
| `transition-behavior` | Motion and timing | implemented | unsupported |
| `transition-delay` | Motion and timing | implemented | unsupported |
| `transition-duration` | Motion and timing | implemented | unsupported |
| `transition-property` | Motion and timing | implemented | unsupported |
| `transition-timing-function` | Motion and timing | implemented | unsupported |
| `translate` | Candidate | implemented | implemented |
| `trigger-scope` | Motion and timing | implemented | unsupported |
| `unicode-bidi` | Candidate | implemented | implemented |
| `vector-effect` | Candidate | implemented | unsupported |
| `vertical-align` | Candidate | implemented | implemented |
| `view-timeline` | Motion and timing | implemented | unsupported |
| `view-timeline-axis` | Motion and timing | implemented | unsupported |
| `view-timeline-inset` | Motion and timing | implemented | unsupported |
| `view-timeline-name` | Motion and timing | implemented | unsupported |
| `view-transition-class` | Motion and timing | implemented | unsupported |
| `view-transition-group` | Motion and timing | implemented | unsupported |
| `view-transition-name` | Motion and timing | implemented | unsupported |
| `view-transition-scope` | Motion and timing | implemented | unsupported |
| `visibility` | Candidate | implemented | implemented |
| `voice-balance` | Speech and audio | implemented | unsupported |
| `voice-duration` | Speech and audio | implemented | unsupported |
| `voice-family` | Speech and audio | implemented | unsupported |
| `voice-pitch` | Speech and audio | implemented | unsupported |
| `voice-range` | Speech and audio | implemented | unsupported |
| `voice-rate` | Speech and audio | implemented | unsupported |
| `voice-stress` | Speech and audio | implemented | unsupported |
| `voice-volume` | Speech and audio | implemented | unsupported |
| `white-space` | Candidate | implemented | implemented |
| `white-space-collapse` | Candidate | implemented | implemented |
| `white-space-trim` | Candidate | implemented | implemented |
| `widows` | Candidate | implemented | implemented |
| `width` | Candidate | implemented | implemented |
| `will-change` | Screen and browser controls | implemented | unsupported |
| `window-drag` | Interactive controls and navigation | implemented | unsupported |
| `word-break` | Candidate | implemented | implemented |
| `word-space-transform` | Candidate | implemented | unsupported |
| `word-spacing` | Candidate | implemented | implemented |
| `wrap-after` | Candidate | implemented | unsupported |
| `wrap-before` | Candidate | implemented | unsupported |
| `wrap-flow` | Candidate | implemented | unsupported |
| `wrap-inside` | Candidate | implemented | unsupported |
| `wrap-through` | Candidate | implemented | unsupported |
| `writing-mode` | Candidate | implemented | implemented |
| `x` | Candidate | implemented | unsupported |
| `y` | Candidate | implemented | unsupported |
| `z-index` | Candidate | implemented | implemented |
| `zoom` | Candidate | implemented | unsupported |
| `appearance` | Interactive controls and navigation | intentionally ignored | unsupported |
| `caret-color` | Interactive controls and navigation | intentionally ignored | unsupported |
| `cursor` | Interactive controls and navigation | intentionally ignored | unsupported |
| `page` | Candidate | intentionally ignored | implemented |
| `pointer-events` | Interactive controls and navigation | intentionally ignored | unsupported |
| `resize` | Interactive controls and navigation | intentionally ignored | unsupported |
| `touch-action` | Interactive controls and navigation | intentionally ignored | unsupported |
| `user-select` | Interactive controls and navigation | intentionally ignored | unsupported |
