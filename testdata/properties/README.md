# Separate CSS property demo data

One demo per CSS property, grouped 5 properties per HTML file so each file
screenshots cleanly on a single A4 page. 625 properties, 125 files.

- Source list: `documentation/eligible-matrix.md` (625 eligible properties, in order).
- HTML data: `html/prop-001.html` to `html/prop-125.html`. File N covers global
  properties `(N-1)*5+1` to `N*5`.
- PDFs: `pdf/prop-NNN.pdf`, one per HTML file.
- Screenshots: `img/prop-NNN.png`, one per PDF page (one page per file by design).

Style follows the implemented-properties audit fixtures (`testdata/golden/fixture-60`
to `fixture-64`): masthead, blue needle pill, then an audit table with `#`,
`Property`, `What it should do`, `Effect (live)`. Each row names one property,
shows its PDF catalog and Blinkless status from the eligible matrix, explains the
effect in plain words naming the exact declaration used, and applies that
declaration live in the Effect cell.

This folder is separate from `testdata/golden/` on purpose. The golden corpus
auto-discovers every HTML file in its folder and requires a page-bound entry per
fixture, so these demo files live here instead and do not change golden results.

## Honest limits

The meta line per row is factual, taken from the PDF catalog and Blinkless
columns of the eligible matrix for these 625 properties. The count for this
data is 625 properties in 125 files. The Blinkless matrix count of 777
implemented is a different catalog scope and is not used here.
Descriptions state the expected effect of the declaration, the same approach the
audit fixtures use. Where the current engine paints a property flat or not at
all, the screenshot shows that plainly. The validation pass records those cases
instead of hiding them.

## Regenerate PDFs and screenshots

Build the CLI once, render every file, then rasterize with the project
screenshot tool:

```sh
go build -o /tmp/gowkhtmltopdf ./cmd/gowkhtmltopdf
for f in testdata/properties/html/prop-*.html; do
  n=$(basename "$f" .html)
  /tmp/gowkhtmltopdf --allow-local-files \
    --font-path testdata/fonts/implemented-audit \
    -o "testdata/properties/pdf/$n.pdf" "$f" || exit 1
done
python3 scripts/screenshot_showcase.py \
  --pdf testdata/properties/pdf/prop-001.pdf \
  --out testdata/properties/img --dpi 110
```

Repeat the screenshot command per PDF, or pass several `--pdf` flags. The
script also writes WebP thumbs under `img/thumbs/`; delete that folder if you
only want the PNGs. A file rendering to more than one page shows up as extra
PNGs (`prop-NNN-2.png`) and should be treated as a defect to fix in the demo.

## Check one file by hand

Open the HTML and its PNG side by side. Confirm: 5 rows, global numbers
consecutive, property names and statuses match `documentation/eligible-matrix.md`,
the declaration quoted in "What it should do" is the one applied in the Effect
cell, and nothing in the Effect cell is clipped or overflowing its row.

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

Still open, by design:
- Label-only rows that need a page break, a region flow or a print driver to
  show anything (for example margin-break, float-defer, widows, page,
  print-color-adjust, the row-rule family).
- Font rows that need a font with the right tables; Liberation Sans has no
  ligatures, small caps or alternates. `testdata/fonts` has a variable font
  that could replace it.
- Engine gaps: hard-stop gradients paint flat, masks and mask-border paint
  nothing, a double border side is dropped, preserve-3d drops its child, the
  logical padding properties and word-spacing are not applied, counter-set runs
  before the increment, and several overflow clips are not applied.
