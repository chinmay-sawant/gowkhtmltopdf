## Summary

Keeps typed bullets and curly quotes in PDF text and fixes a lone line above footnotes. Pins the matching blinkless and Skialess.

---

## Motivation / context

- Plans: none
- Issues: none

---

## Changes

- Stop folding the bullet and curly quotes.
- Keep orphans and widows when footnotes shorten a page.
- Regenerate changed samples and their expected values.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | PDF text bytes and footnote page breaks change |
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

- Relates to chinmay-sawant/blinkless#102

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 13 | 301 | 53 |
| `.md` | 2 | 59 | 1 |
| `.mod` | 1 | 2 | 2 |
| `.pdf` | 16 | Binary | Binary |
| `.png` | 1 | Binary | Binary |
| `.sum` | 1 | 4 | 0 |
| **Total** | **34** | **366** | **56** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
