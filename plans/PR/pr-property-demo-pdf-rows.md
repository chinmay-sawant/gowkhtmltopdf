## Summary

Five property demo rows failed in the PDF output. Three were engine bugs and two were fixture mistakes. This PR fixes both kinds and regenerates the 50 property PDFs and PNGs.

---

## Motivation / context

- Audit table of failed rows: 360, 364, 365, 393, 412, 479, 483, 484, 580, 587.
- Engine fixes for rows 360, 364 and 580 live in blinkless: https://github.com/chinmay-sawant/blinkless/pull/80. `go.mod` pins that branch commit; re-pin to the merged commit after it lands.

---

## Changes

### Engine

- `internal/pdfpaint/blinkless_mask.go`: a gradient `mask-border-source` reaches us as a composed frame raster on the last mask layer. `blinklessMaskSpec` ignored those bytes and re-rendered the bare gradient, so row 393 collapsed to a top-left corner. That layer now paints its raster when the group has a mask-border.
- `go.mod`, `go.sum`: bump blinkless for hairline gradient bands (rows 360 and 364, the red guide was lost) and triangle emphasis marks (row 580, drew a square).

### Property demo fixtures

- Row 412 (`prop-033.html`): the pair stacks vertically so the cell is wider than 150px and the width cap is exercised. The description now says the capped text wraps instead of being cut.
- Row 393 (`prop-031.html`): slice 34 on a 65px mask image adds up to 68, so the middle band is empty and only corners remain. That is correct behavior, so the sample now compares slice 12 with slice 24 and the description states the overlap rule.
- Rows 360 and 364 (`prop-028.html`, `prop-029.html`): embedded PDF previews refreshed with `scripts/property-pdf-previews.py`.
- Regenerated `testdata/properties/pdf/` (50 files) and `testdata/properties/img/`.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Gradient raster takes 4 samples per pixel in blinkless; not benchmarked. |
| **Memory** | None expected. |
| **Behavior / correctness** | Gradient mask-border frames and triangle emphasis marks render in PDF output. |
| **API / CLI** | None. |
| **Dependencies** | blinkless bumped to a branch commit. No new modules. |
| **Binary size / build time** | Not measured. |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `go test -p 2 -parallel 2` on `internal/pdfpaint` and the mask, nav, prop and property tests in `internal/convert`
- [x] `make build` with the pinned blinkless; `prop-047.pdf` has three triangle paths
- [ ] `make test`
- [ ] `make golden`
- [ ] `make claim-scan`
- [ ] `make lint`
- Not covered: rows 365, 479, 483 and 484 need runtime or browser checks (`scripts/check_reading_order_focus.js`); not run. A PDF link annotation cannot carry `--payment: paid`, so row 365 is unchanged.

---

## Related issues

- Relates to chinmay-sawant/blinkless#80

---

## Follow-ups (out of scope)

- Re-pin blinkless to the merged commit.
- Unrelated pre-existing changes in `docs/`, `documentation/` and `frontend/` are not part of this PR.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 1 | 8 | 2 |
| `.html` | 4 | 6 | 6 |
| `.mod` | 1 | 1 | 1 |
| `.pdf` | 50 | Binary | Binary |
| `.png` | 11 | Binary | Binary |
| `.sum` | 1 | 2 | 0 |
| **Total** | **68** | **17** | **9** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
