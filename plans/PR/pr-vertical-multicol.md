## Summary

Vertical text now stays inside its line box, and multi-column text reads in order across pages.

---

## Motivation / context

- Two problems left over from [#113](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/113).
- Depends on blinkless [#95](https://github.com/chinmay-sawant/blinkless/pull/95), merged.

---

## Changes

- Pin the newer blinkless, which holds both layout fixes.
- Overlines on vertical text now break with their words across pages (`internal/pdfpaint/paint_vertical_text.go`).
- Changelog, samples, screenshots and site build refreshed.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Vertical text moves; multi-column documents can paginate differently |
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
- [x] New overline test, and pinned and text tests for fixtures 56 and 62
- [x] Changed sample pages compared by eye
- [ ] Full suite and golden corpus (CI)

---

## Related issues

- Relates to #113

---

## Follow-ups (out of scope)

- Several paragraphs in one column box do not split.
- Inline elements beside bare text in a column box stack as separate blocks.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 2 | 65 | 4 |
| `.html` | 1 | 1 | 1 |
| `.js` | 6 | 6 | 6 |
| `.md` | 2 | 69 | 0 |
| `.mod` | 1 | 1 | 1 |
| `.pdf` | 6 | Binary | Binary |
| `.png` | 6 | Binary | Binary |
| `.sum` | 1 | 2 | 0 |
| `.webp` | 6 | Binary | Binary |
| **Total** | **31** | **144** | **12** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
