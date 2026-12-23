## Summary

Draws list markers as shapes, adds perspective for text and borders, keeps filtered text searchable and fixes a page-top line gap. Pins the matching blinkless and Skialess.

---

## Motivation / context

- Plans: none
- Issues: none

---

## Changes

- disc, circle and square markers are drawn as shapes, with the glyph kept as invisible text.
- Text, fills and borders follow 3D perspective.
- Text under blur() or drop-shadow() is written invisibly over the picture.
- Orphans apply at the first page crossing, so a paragraph moves once.
- Samples that changed are regenerated and their expected values updated.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Page layout changes in many documents |
| **API / CLI** | None |
| **Dependencies** | blinkless and Skialess pins only |
| **Performance, memory, binary size** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Renderings reflow | Regenerate pinned outputs |

---

## Test plan

- [x] go test on root, internal/pdf, internal/pdfpaint, internal/convert/..., internal/imageout, layout, screen; make golden, lint and claim-scan
- [ ] Full suite (CI)

---

## Related issues

- Relates to chinmay-sawant/blinkless#101

---

## Diff stat by extension

DIFFSTAT

🤖 Generated with [Claude Code](https://claude.com/claude-code)
