# Separate CSS property demo data

One demo per CSS property, grouped 12 to 13 properties per HTML file on a tall
single-column page (210mm by 580mm) so each file screenshots cleanly on a single
page. 625 properties, 50 files, plus `html/prop-051.html` (rows 626 to 632: `appearance`,
`caret-color`, `cursor`, `pointer-events`, `resize`, `touch-action`, `user-select`).
That extra sheet is a host-export check: it shows the value the engine exported for each
property, because a drawing list has no pointer, caret or form chrome to paint.

- Source list: `documentation/eligible-matrix.md` (625 eligible properties, in order).
- HTML data: `html/prop-001.html` to `html/prop-050.html`. Files 1 to 25 hold 13
  properties each (rows 1 to 325); files 26 to 50 hold 12 properties each (rows
  326 to 625).
- PDFs: `pdf/prop-NNN.pdf`, one per HTML file.
- Screenshots: `img/prop-NNN.png`, one per file, rendered by `gowkhtmltoimage` (see below).

Style follows the implemented-properties audit fixtures (`testdata/golden/fixture-60`
to `fixture-64`): masthead, blue needle pill, then an audit table with `#`,
`Property`, `What it should do`, and an effect or check. Each row names one property,
explains the declaration and applies it in the Effect cell. The line below the
property name gives either catalog data or an observation about the sample.

This folder is separate from `testdata/golden/` on purpose. The golden corpus
auto-discovers every HTML file in its folder and requires a page-bound entry per
fixture, so these demo files live here instead and do not change golden results.

## Honest limits

The [eligible matrix](../../documentation/eligible-matrix.md) records engine
status. A catalog entry covers a property across the engine. A sample can
exercise a narrower path, such as a gradient inside an SVG. When a badge
would misdescribe the pictured result, the row reports what the PNG and PDF
show or names the setting needed to test it.

### Reading the comparisons

Row 331 uses an 86px box. At 82px the whole word could not fit on the next
line with the audit font. The wider box leaves room for “determination” but
too little for “A determination” (see `html/prop-026.html:162`).

| Rows | What to check |
|---|---|
| 261, 262, 276, 277, 383 to 385 | Compare the SVG cutout, tile size, flood color, opacity and arrowheads in both formats. |
| 269, 273, 280 | Look for C on the first row, F in the last column and B moving below A in the masonry grid. |
| 278, 279, 485 | Follow the source text into its target. In 485, compare a split paragraph with one moved intact. |
| 159 to 161, 207 | Compare actual PDF pages. Rows 159 and 160 show forced page breaks vs auto; row 161 shows a split card vs `break-inside: avoid`; row 207 shows the title copy in the blue `flow-from` region. |
| 168, 480 | The PDF previews render with `--no-background` to show the `exact` fill beside the empty `economy` box (yellow for `color-adjust`, orange for `print-color-adjust`). |
| 307, 308, 375 | Compare actual PDF pages. Row 307 shows the note and separator on page 1. Row 308 shows both pages and where the note splits. Row 375 shows the 32px margin at the top of page 2. |
| 309 | Compare the two live frames around the 60px document: `auto` keeps the 100px maximum width, while `content-width` shrinks to 60px plus the border. |
| 311, 336, 603 | The PNG shows glyph rotation, image smoothing and reversed letters. The PDF preview lacks those contrasts. |
| 357, 362, 363 | Compare the first word split, the distance between lines and the inset of the highlighted text. |
| 360, 364 | Both sheets embed PDF previews. The right baseline drops to the red guide. This demonstrates the PDF engine only. |
| 365 | Compare the two SVG swatches: the right one turns orange through `link-parameters: param(--tone: #e4572e)`. Automated tests also check the anchor metadata and preserved `#payment` href. |
| 483, 484 | `TestPrintNavReadingFlow` checks the PDF structure order for 483. Tab through the focusable items in the HTML, or run `node scripts/check_reading_order_focus.js` to check the focus order in Chrome: 1, 2, 3 and A, C, B. |
| 406 | Compare the top of the 2 with the fixed red guide. |
| 440 to 450 | Compare the orange strip at 0px and 12px on the specified edge. |
| 479 | The PNG shows the initial visible state. `TestProp038PositionVisibilityAnchorVisibleOffPage` checks that `position-visibility: anchor-visible` hides the target when the anchor moves off page. |
| 528 | Both the PNG renderer and the PDF raster path honour `crispEdges`: the left triangle has no blended pixels. |
| 580, 587, 539 | `property_demo_pixels_test.go` checks that triangle marks differ from circle marks, that the two `text-rendering` hints change pixels, and that `stroke-dash-justify: stretch` changes the dash pattern. |
| 589, 590 | With `normal`, the `」「` pair closes up by half an em in both the PNG and the PDF. `trim-both` also hangs a bracket at a line edge. |
| 617, 619 | The 48px exclusion reserves 16px beyond the 32px blue box. Only the `none` sample deliberately overlaps it. |

## Refresh the embedded PDF previews

Rows 159, 160, 161, 168, 207, 307, 308, 360, 364, 375 and 480 use small
documents rendered by the PDF CLI. The labels identify the source page. The
PNG renderer displays those page images without running pagination itself. To
refresh them after a PDF change, run `make build` and
`python3 scripts/property-pdf-previews.py` with PyMuPDF available, then
regenerate the sheets below. Pass specific row numbers as arguments to refresh
only those rows. The script checks page counts, page content, fill colors,
separator placement and the minimum vertical shift before writing the HTML.

For the browser checks, open sheet 38 to see the initial visible state of row
479; `TestProp038PositionVisibilityAnchorVisibleOffPage` verifies the hidden
state when the anchor leaves the page. Row 480 embeds previews rendered with
backgrounds off, showing `exact` keeping the orange fill and `economy` losing
it. In sheet 39, run `node scripts/check_reading_order_focus.js` to open the
HTML in headless Chrome and send real Tab presses. The expected sequences are
1, 2, 3 for row 483 and A, C, B for row 484. Sheet 24 needs a browser with
responsive frame sizing to verify row 309.

## Regenerate PDFs and screenshots

The screenshots in `img/` come from the image CLI, which renders through
Blinkless and skialess. Build once, then render every file:

```sh
make build
for f in testdata/properties/html/prop-*.html; do
  n=$(basename "$f" .html)
  bin/gowkhtmltoimage --allow-local-files \
    --font-path testdata/fonts/implemented-audit --width 794 \
    -o "testdata/properties/img/$n.png" "$f" || exit 1
done
```

The PDFs in `pdf/` come from the PDF CLI, which uses a separate layout engine
and does not show every effect the PNGs show (for example gradient text under
`background-clip: text`, 3D perspective and `mask-box-image`):

```sh
for f in testdata/properties/html/prop-*.html; do
  n=$(basename "$f" .html)
  bin/gowkhtmltopdf --allow-local-files \
    --font-path testdata/fonts/implemented-audit \
    -o "testdata/properties/pdf/$n.pdf" "$f" || exit 1
done
```

A page taller than one screenshot is not expected: each file is one image
`prop-NNN.png`.

## Check one file by hand

Open the HTML and its PNG side by side. Confirm: 13 rows in files 1 to 25 (12
rows in files 26 to 50), global numbers consecutive, property names and any catalog badges
match `documentation/eligible-matrix.md`, demo notes match the rendered output, the declaration quoted in "What it
should do" is the one applied in the Effect cell, and nothing in the Effect cell
is clipped or overflowing its row.

## Validation record

Two review passes cover all 625 rows.

Pass 1 (structure, scripted): names, order and statuses match
`documentation/eligible-matrix.md`; every file renders to one page.

Pass 2 (visual, three reviewers, one per file range 1-42, 43-84, 85-125): each
row's Effect cell was compared with its description and with what real CSS
paints. Result before fixes: 279 rows fine, 26 description wrong, 221 weak or
broken demo, 93 engine gap, 6 unsure.

Fixed in the HTML after that pass: descriptions that contradicted the PNG,
invalid declarations (container shorthand, border-right-radius, border-top-clip,
box-shadow-position, bookmark levels), demos that could not differ in real CSS
(background size for position rows, narrow caps, overflow-clip-margin chips,
text-justify, text-rendering), clipped column boxes, and the corner-shape rows,
which now use a 16px radius so the bevel, scoop and notch shapes show.

Second review pass (same three reviewers, one per file range, all 125 PNGs
re-read after the first round of fixes). Result for all 625 rows: 347 OK, 125
demo still weak, 111 engine gap, 36 label only, 4 description wrong, 2 unsure.
The first pass had 279 OK. This pass then fixed rows 24, 54, 59, 98, 173,
180-186, 211, 224, 241, 252, 278, 289, 329-334, 340, 450, 451, 453, 508-510,
522, 528, 547, 549-552, 558 and 595. Those fixes were checked by rendering
them, not by a third review.

Engine fix found by this review: the PDF writer wrote each soft-mask
ExtGState as `<< /S /Alpha /G n 0 R >>` instead of nesting it under `/SMask`
(`internal/pdf/content.go`), so no viewer applied any CSS mask. Fixed, with a
test in `internal/pdf/content_blend_test.go`. `mask`, `mask-image`, `mask-clip`,
`mask-composite`, `mask-mode`, `mask-origin`, `mask-position`, `mask-repeat`,
`mask-size` and the `-webkit-mask-*` rows now fade or clip their boxes. Masks
from hard-stop gradients still paint flat, so the demos use soft gradients or
small PNG tiles. `mask-border` and `-webkit-mask-box-image` are parsed but not
painted by the engine (see the comment above `maskBorderShorthandProperty` in
`internal/layout/border_image.go`), and `mask-type` on SVG masks is not applied.

Third round of demo fixes after that: the `row-rule` and `rule` families
(rows 489-503, 508-510, 514, 516, 518) now use a two-row grid, which the engine
paints; the font rows 286, 287, 291, 294, 295, 304 and 306 use the test fonts
Gowk Var and Palette Demo; rows 4, 18, 421 and 422 use PNG pictures with a
real aspect ratio; rows 350, 412, 562 and others now show their effect.

Known cause of weak demos that are left: the font rows need a font with the
right tables (`testdata/fonts` has `GowkVar-VF.ttf` and `PaletteDemo-Regular.ttf`
for the font-optical-sizing, font-palette, font-variation-settings and
font-width rows), the mask rows need sources with transparent parts, the
position-try, row-rule, wrap-flow and ruby rows need a layout this table cell
cannot hold, and several rows need CJK or bidi text.

Still open, by design:
- Label-only rows that need a page break, a region flow or a print driver to
  show anything (for example margin-break, float-defer, widows, page, the
  row-rule family).
- Font rows that need a font with the right tables; Liberation Sans has no
  ligatures, small caps or alternates. `testdata/fonts` has a variable font
  that could replace it.
- Engine gaps: hard-stop gradients paint flat, mask-border paints nothing,
  preserve-3d drops its child, the logical padding properties and word-spacing
  are not applied, counter-set runs before the increment, and several overflow
  clips are not applied.

### Fourth round: weak demos

Engine fixes made while repairing demos:

- preserve-3d projection is fitted at the box transform origin, so a 3D card inside a table row no longer drifts off its stage (rows 23 and 24).
- Perspective reaches a grandchild only through a preserve-3d chain, so a flat wrapper keeps its card at natural size (row 601).
- `fill-color` colors HTML text (row 255).
- `transform-box: fill-box` uses the content box for CSS layout boxes (row 599).
- `overflow: hidden` cuts text that straddles the box edge instead of letting it spill (rows 586 and others).
- `list-style-position: inside` starts the first line after the marker instead of under it (row 366).

Test font: `Gowk Features` (`scripts/build_gowk_features_font.py`) adds `liga`, `salt`, `zero`, `fwid`, a Turkish-only `locl` rule, and hollow squares and full-width brackets standing in for CJK. It makes rows 285, 297, 299, 301, 302 and 560 show a real difference.

Reworked so the pair can differ: 6, 8, 9, 10, 23, 24, 28, 57, 58, 60, 61, 166, 255, 256, 269, 276, 277, 285, 292, 297, 299, 300, 301, 302, 309, 311, 327, 335, 337, 366, 387, 405, 428, 523, 543, 549, 550, 552, 560, 571, 572, 586, 589, 590, 596, 599, 601 and 603.

Valid demos the engine still cannot paint, with descriptions that say so: the mask-border rows 6, 8, 9, 10; 28, 256, 269, 300, 309, 311, 405, 504 to 506, 523, 527, 549 to 552, 571, 572, 589, 590, 596 and 386 (`marker-side` is not a real property). 

### Fourth review pass

Three read-only reviewers viewed all 625 rows against the regenerated PNGs. Combined result: OK 423, ENGINE_GAP 131, LABEL_ONLY 57, DEMO_BAD 7, DESC_WRONG 6, UNSURE 1 (third pass: 403, 125, 52, 44, 0, 1). After the pass, descriptions for rows 166, 339, 368, 451, 453 and 596 were corrected, rows 7, 11 and 406 got valid demos. Still open: DEMO_BAD rows 153 (`box-shadow-inset` is not a real property), 168 (`color-adjust` only matters to a printer), 504 and 527; the LABEL_ONLY rows, which need a page break, a PDF outline or an SVG-only context to show anything; and the ENGINE_GAP rows, which need new engine features.

### Engine gap check

After the fourth review, a probe of the ENGINE_GAP rows found four that were engine bugs rather than missing features, and fixed them:

- `word-spacing` was measured but never painted; it is now emitted as the PDF `Tw` operator (row 614).
- Tabs in preformatted text were measured but painted as zero-width glyphs, so text overlapped; they now expand to `tab-size` spaces (row 554).
- `<q>` had no default quote marks; it now gets generated open and close quotes, honouring `quotes` (row 481).
- A grid with a definite height left its auto row at content height, so `align-items`, `place-items` and `place-self` could not center vertically; auto rows now stretch and `align-content` moves the row group (rows 470 to 472).

Left alone on purpose: a fixed `height` only grows a box, never shrinks it, so `overflow` rows 438, 439 and 454 cannot show a clip. Print output keeps content from spilling over the next block. Still gaps: horizontal `justify-content` on grids, `box-shadow-*` draft longhands, mask-border, stroke-image, ruby, and the others listed above.

Second engine pass: grid `justify-content` now moves or spaces columns that do not fill the container (row 470 uses a 50px column so it has free space). Checked and left alone: the draft `box-shadow-*` longhands (rows 151 to 156) are ignored after a shorthand on purpose, because Chrome ignores them and `TestBoxShadowPositionLonghandDoesNotOverrideShorthandRaw` pins that. `perspective` (rows 19, 20, 468, 469) works but PDF transforms are affine, so it narrows a turned box without the trapezoid a browser draws.

### Engine pass three

Fixed in the engine, with tests: radial gradients (circle vs ellipse, size keywords, pixel stops, two-position stops), `border-style: double` (and the 3D styles draw solid instead of vanishing), `counter-set` now runs after `counter-increment`, `background-position-block/inline: start|end`, and the modern `image-rendering` keywords. Demo fixes: motion-path rows used `path('M 6px ...')`, which is invalid SVG path data, so they now use unitless coordinates; the `direction` demo uses a fixed width so right alignment shows.

Known limit, left alone: the engine does not track declaration order between a physical and a logical property, so `padding: 5px; padding-block: 12px` on one element keeps the physical sides. Fixing it moves fixtures 56 to 58, so the six padding-logical demos set only the physical sides the logical property leaves alone.

### Demo pass four

Demos rebuilt so the pair differs in print:

- Row 153: `box-shadow-inset` is not a real property, so the pair now shows the real `box-shadow: inset` keyword against a normal shadow.
- Row 168: `color-adjust` (old name of `print-color-adjust`) compares `exact` with `economy` in embedded previews rendered with `--no-background`, so the exact fill shows and the economy box stays empty.
- Row 189: pair of default against `column-rule-visibility-items: all`; the engine adds rules on the outer edges.
- Row 504: `ruby-align: start` against `center`, with a larger font; the note moves.
- Row 362: `line-height-step: 30px` against a plain 14px line height.
- Row 382: `margin-trim: block` against no trim, on a bordered box; the child margins are cut.
- Row 582: `text-group-align: center` against the default.

Descriptions rewritten with a "Print note:" sentence (the demo cannot show a difference in a PDF, or the engine does not apply the property): rows 30, 31, 62 to 64, 134, 158 to 161, 169, 170, 175, 177, 193, 206, 207, 218, 254, 273, 275, 280, 307, 308, 356, 357, 359, 360, 363, 364, 365, 375, 432, 479, 480, 483 to 485, 529, 532, 610, 613, 615 to 619, 625 and 527. Rows 183 and 187 were mislabelled: the inset rule really is shorter, and the text now says so.

Rows 375, 432 and 610 still need a real page edge. The engine did not break boxes inside multi-column boxes in a probe (`break-inside`, `break-before: column` made oversized or unchanged columns), so no in-cell demo was possible. Orphans and widows are parsed but not applied. Rows 159 to 161 and 207 now embed PDF page previews.

### 50-page visual validation pass

All 50 repackaged PNGs (all 625 rows) were inspected side by side against their property names and descriptions, and 34 discrepancies across 19 files were fixed:

- Updated stale descriptions from before radial-gradient and `border-boundary` engine fixes (rows 3, 33, 36, 38, 42, 45 to 52, 91, 99, 258 to 260, 395, 523, 527).
- Fixed swapped `flow-into` / `flow-from` wording (row 279) and added print notes where print differs from browser output (rows 153, 367).
- Fixed visual overlap, clipping, and framing defects: `block-ellipsis` right padding (row 55), `bookmark-label` / `font-variant-numeric` / `ruby-merge` description wrapping (rows 62, 302, 505), `box-shadow-inset` caption clearance (row 153), `column-rule-visibility-items` stacked layout and padding (row 189), `mask-border-outset` top clearance (row 391), `object-fit` frame width (row 421), `offset-position` horizontal padding (row 428), `tab-size` sample length (row 554), and `text-wrap-mode` overflow visibility (row 595).

### Batch 4 visual validation pass: rows 386 to 505

Engine fixes and demo changes made after the sheet 31 to 40 review:

- Row 387 `marker-start`: emulated `orient="auto-start-reverse"` before the canvas SVG parser, which adds 180 radians to every marker slot instead of reversing only the start marker. Start arrows now point outward and end arrows stay forward; the fixture markers were enlarged for readability.
- Row 398 `mask-image`: the declaration now matches the description, `linear-gradient(90deg, #000, transparent 65%)`, so the mask reaches fully transparent at 65%.
- Rows 402 and 403 `mask-repeat` and `mask-size`: the mask dot helper uses a solid blue background with no competing radial-gradient tile, so the 20px, 12px and 26px mask tiles show clean dots instead of fragmented crescents.
- Row 422 `object-position`: block-flow replaced images now resolve percentage width and height against the immediate containing block, so `object-fit: cover` crops the left and right frames differently as intended.
- Rows 424 to 427 and 429 motion paths: each dashed reference SVG maps 1:1 to the stage padding box and matches its `offset-path` coordinates. Row 425 anchor corners now land on the exact 50% path midpoint.
- Rows 471 and 472 `place-items` and `place-self`: definite-height grids with default `align-content` stretch auto rows before applying item alignment, so both axes center vertically.
- Row 478 `position-try-order`: the demo compares `normal` against `most-width` with two fallback candidates, placing the target right of the anchor normally and below it when `most-width` wins.
- Row 479 `position-visibility`: uses the spec keyword `anchor-visible` and adds `TestProp038PositionVisibilityAnchorVisibleOffPage` for the hidden state when the anchor leaves the page.
- Row 480 `print-color-adjust`: embeds `--no-background` PDF previews generated by `scripts/property-pdf-previews.py`, showing `exact` keeping its orange fill and `economy` losing it.
- Rows 483 and 484 `reading-flow` and `reading-order`: `scripts/check_reading_order_focus.js` opens the sheet in Chrome 143 and verifies Tab focus order 1, 2, 3 and A, C, B. Engine tagging for `reading-flow: flex-flow` now follows flex order-modified document order instead of geometric position.
- Row 505 `ruby-merge`: replaces the single unmerged example with side-by-side `separate` and `merge` boxes using annotations of different widths and a marker showing the merged group is narrower.
- Corrected description and declaration accuracy in rows 452, 457, 458, 459, 461, 462, 463, 464, 465 and 467 (padding growth over base padding, single-edge wording, and `path-length` on SVG lines).
