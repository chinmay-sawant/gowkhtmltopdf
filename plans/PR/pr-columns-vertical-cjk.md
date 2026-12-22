## Summary

Brings in the column, column rule, vertical text and CJK fixes, and paints upright and column-rule output correctly.

---

## Motivation / context

- Problems left over from [#114](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/114).
- Depends on blinkless [#96](https://github.com/chinmay-sawant/blinkless/pull/96) and [#97](https://github.com/chinmay-sawant/blinkless/pull/97), both merged.

---

## Changes

- Pin the newer blinkless.
- Draw upright CJK in vertical PDF and image output, and keep marks with their text across pages.
- Keep a vertical box whole across a page foot; end column and row rules on their path.
- Docs, changelog, samples, screenshots and pinned tests updated.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Column, vertical and CJK documents can lay out differently |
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
- [x] Targeted and updated tests, run locally
- [x] Changed sample pages compared by eye
- [ ] Full suite and golden corpus (CI)

---

## Related issues

- Relates to #114

---

## Follow-ups (out of scope)

- Column boxes with a fixed height, and image output, keep paragraphs whole.
- Vertical text beside floats or form controls still uses the old path.
- `<ol start>` is not honoured.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 16 | 394 | 66 |
| `.html` | 1 | 1 | 1 |
| `.js` | 7 | 7 | 7 |
| `.json` | 1 | 1 | 1 |
| `.md` | 6 | 79 | 6 |
| `.mod` | 1 | 1 | 1 |
| `.pdf` | 9 | Binary | Binary |
| `.png` | 30 | Binary | Binary |
| `.sum` | 1 | 4 | 0 |
| `.webp` | 32 | Binary | Binary |
| **Total** | **104** | **487** | **82** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
