## Summary

Fixes translucent text and unstretched gradient or image backgrounds, and picks up the margin fixes from blinkless [#93](https://github.com/chinmay-sawant/blinkless/pull/93).

---

## Motivation / context

- Follow-ups found while doing [#111](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/111).

---

## Changes

- Text alpha reaches the PDF, with separate fill and stroke alpha (`internal/pdfpaint/text_paint_alpha.go`, `internal/pdf/content_paint_alpha.go`).
- Gradient and image backgrounds are repainted when a box grows (`internal/pdfpaint/paint_background_regrow.go`).
- blinkless moves to `v0.2.2-0.20261222133458-67eeed45ce43`. No new tag or release.
- Regenerated changed samples, showcase images and `docs/`.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Margin spacing moves on a few pages; translucent text looks lighter |
| **API / CLI** | None |
| **Dependencies** | blinkless pin only |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `make lint`
- [x] `make claim-scan`
- [x] New and updated tests, run locally
- [x] Changed sample pages compared by eye
- [ ] Full suite and golden corpus (CI)

---

## Related issues

- Relates to #111

---

## Follow-ups (out of scope)

- Image output draws hollow outlined text as solid (the fix belongs in `skialess`).
- Gradients and images on `table`, `tr` and `td` are not painted.
- Grid ignores item margins.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 23 | 448 | 25 |
| `.html` | 1 | 1 | 1 |
| `.js` | 7 | 6 | 6 |
| `.md` | 2 | 71 | 0 |
| `.mod` | 1 | 1 | 1 |
| `.pdf` | 20 | Binary | Binary |
| `.png` | 35 | Binary | Binary |
| `.sum` | 1 | 2 | 0 |
| `.webp` | 32 | Binary | Binary |
| **Total** | **122** | **529** | **33** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
