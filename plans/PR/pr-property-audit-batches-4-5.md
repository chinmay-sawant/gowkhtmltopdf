# fix(properties): repair CSS property demos and prove the last audit rows

## Summary

- The 625-property demo sheets in `testdata/properties/` had four wrong demos and nine rows that a screenshot could not prove. This PR fixes the demos, adds tests for the rows that need numbers, and regenerates all 50 PNGs and 50 PDFs.
- One real engine bug is fixed: `vector-effect: non-scaling-stroke` did nothing when the stroke width came from an inline `style`.
- Five rows flip to implemented after the matching Blinkless PR (`chinmay-sawant/blinkless`): 528, 589, 590, 483, 625.

---

## Motivation / context

- Plans: `plans/0.3.0/` audit ledger for the property demos.
- The audit listed 4 visual failures (538, 542, 604, 605) and 9 rows to verify (479, 483, 484, 528, 539, 580, 587, 589, 590).
- Issues: see **Related issues**.

---

## Changes

### Engine

- `internal/svg/stroke_join_vector.go`: the non-scaling width was added as an attribute, but an inline `style="stroke-width:3"` beats an attribute, so it never applied. It now goes into the style (`sjvSetWidth`). Regression test: `internal/svg/stroke_vector_style_test.go`.

### Demo sheets (`testdata/properties/html/`)

- 538, 542 (`stroke-dash-corner`): the closed rect started its first dash on the corner, so the "default" sample already looked joined. Both samples are now an open polyline whose last dash stops 2px short of the corner.
- 604 (`vector-effect`): viewBox scale 2 with a 3-unit stroke, so the plain stroke is 6px and the non-scaling one is 3px.
- 605 (`vertical-align`): the chip is now an empty 22px box, so `baseline` and `middle` end at different heights.
- 528, 560, 580, 589, 590: larger glyphs and shapes. 589 and 590 now use `normal`, which the engine implements through Blinkless.
- 529 (`size`) and 625 (`page`): real PDF previews (A4 portrait against landscape, default page against `@page cover`), built by `scripts/property-pdf-previews.py`, which asserts the page shapes and text positions.
- 532 (`string-set`): demo uses `::before { content: string(chapter) }`. A page-margin running header built on `string()` is still not painted.
- All 50 files in `testdata/properties/img/` and `testdata/properties/pdf/` regenerated.

### Tests

- `property_demo_pixels_test.go`: pixel checks for 528 (also at zoom 0.5, 1, 1.5, 2, 3), 539, 580, 587, 589, 590.
- `internal/convert/blinkless_text_spacing_test.go`: `TestPrintTextSpacingTrimNormalAdjacent` reads glyph positions from the PDF.
- `internal/convert/blinkless_nav_test.go`: `TestPrintNavReadingFlow` was skipping on a wrong assumption. MCIDs are allocated in paint order, so under `row-reverse` correct source order reads `[1 0]`. It now asserts and passes.

### Docs

- `documentation/eligible-matrix.md`, `documentation/blinkless-matrix.md`, `documentation/blinkless-pdf.md`: `page` is implemented in Blinkless (778 implemented, 7 intentionally ignored).
- `testdata/properties/README.md`: notes for the rows above.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | None measured. No hot path changed here. |
| **Memory** | None. |
| **Behavior / correctness** | Non-scaling strokes with an inline `style` width now render at the authored width. Image and layout behavior changes come from the Blinkless PR. |
| **API / CLI** | None. |
| **Dependencies** | `go.mod` still carries `replace` lines pointing at `../blinkless` and `../skialess` (added earlier in `51f42d6a`). CI needs those siblings checked out, or the lines removed, before this can build outside the author's machine. This PR needs the Blinkless PR merged first. |
| **Binary size / build time** | None. |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `make test` (exit 0)
- [x] `make lint` / `go vet` (exit 0)
- [x] `make build`
- [ ] `make run` wall time vs baseline (not run, no hot path changed)
- [ ] `make reference-metrics` (not run, detector surface unchanged)
- [x] `make golden` (exit 0)
- [x] `make claim-scan`, `make size-check` (clean)
- [x] `node scripts/check_reading_order_focus.js` (Chrome Tab order 1,2,3 and A,C,B)

### Commands

```sh
make test
make golden
make lint
python3 scripts/property-pdf-previews.py
```

---

## Screenshots / sample output

Open these to check by eye: `testdata/properties/img/prop-042.png` (528), `prop-047.png` (589), `prop-048.png` (590), `prop-050.png` (625), `prop-043.png` and `prop-044.png` (538, 542), `prop-049.png` (604, 605).

---

## Related issues

- None filed.

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied
- [x] Related issues filled (none exist)
- [x] Filled body committed under `plans/PR/pr-property-audit-batches-4-5.md`

---

## Follow-ups (out of scope)

- Running headers from `string-set` in a page margin box are not painted.
- Native keyboard focus traversal for 483 and 484 is checked only in Chrome, not in the engine.
- The PDF path embeds the 1x `crispEdges` raster, so a PDF viewer may smooth it when zoomed.

---

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] Public API / CLI changes documented
- [ ] New rules have fixture coverage when applicable
- [ ] PR has assignee and labels
- [ ] Related issues use correct Closes/Relates keywords
- [ ] No secrets or generated artifacts committed beyond the regenerated demo PNGs and PDFs
- [ ] Diff-stat-by-extension table pasted at the bottom

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 16 | 716 | 39 |
| `.html` | 29 | 327 | 128 |
| `.js` | 1 | 180 | 0 |
| `.md` | 6 | 205 | 31 |
| `.mod` | 1 | 5 | 0 |
| `.pdf` | 54 | Binary | Binary |
| `.png` | 37 | Binary | Binary |
| `.py` | 1 | 200 | 38 |
| `.yml` | 1 | 6 | 0 |
| **Total** | **146** | **1639** | **236** |
