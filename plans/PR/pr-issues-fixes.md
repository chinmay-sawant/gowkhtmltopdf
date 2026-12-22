## Summary

Fixes backgrounds that stop short at page breaks, clipped text, links and underlines in vertical text, gradient text and sticky boxes. Picks up the layout fixes from blinkless [#92](https://github.com/chinmay-sawant/blinkless/pull/92) and refreshes the samples and site images.

---

## Motivation / context

- Found by rendering the golden fixtures and comparing them with Chrome.

---

## Changes

- Backgrounds: borderless boxes grow with the content pagination pushes down (`internal/pdfpaint/paint_pagination_borderless.go`).
- Clipping: the engine's text clip now reaches the PDF (`blinkless_bridge.go`, `paint.go`).
- Vertical text: link boxes and underlines carry the run's rotation and split with it (`paint_vertical_text.go`).
- Gradient text is painted through the glyphs (`blinkless_text_fill.go`).
- Sticky boxes with their own overflow use the ancestor's scrollport (`sticky.go`).
- `github.com/chinmay-sawant/blinkless` moves to `v0.2.2-0.20261222124453-076db6ca1889`. No new tag or release.
- Regenerated the samples that changed visually, the showcase images and `docs/`.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Spacing moves in many documents, mostly from the margin fix. Fixture 56 goes from 21 to 20 pages, as in Chrome. |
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
- [x] New tests, run locally
- [x] Changed sample pages compared by eye
- [ ] Full suite and golden corpus (CI)

---

## Related issues

- None filed

---

## Follow-ups (out of scope)

- Fully transparent text is painted black.
- Gradient and image backgrounds on borderless boxes are not stretched across pushed content.
- `margin-left` on a `<table>` is ignored.
- A first child's top margin still collapses through its parent only after a bottom margin.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 15 | 621 | 31 |
| `.html` | 1 | 1 | 1 |
| `.js` | 7 | 6 | 6 |
| `.md` | 2 | 89 | 0 |
| `.mod` | 1 | 1 | 1 |
| `.pdf` | 33 | Binary | Binary |
| `.png` | 547 | Binary | Binary |
| `.sum` | 1 | 2 | 0 |
| `.webp` | 489 | Binary | Binary |
| **Total** | **1096** | **720** | **39** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
