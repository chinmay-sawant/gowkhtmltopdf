## Summary

Fixes PDF metadata characters, sharpens 1px borders in image output and gives the CI race job a longer timeout.

---

## Motivation / context

- Plans: none
- Issues: none

---

## Changes

- Write dashes and other marks with their PDFDocEncoding bytes.
- Image and screen output paint borders inside the box.
- make test-race runs with a 25 minute timeout; internal/convert passed 10 minutes on a slow runner.
- Regenerate three PNG samples.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Metadata bytes and image borders change |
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

- [x] go test on root, internal/pdf, internal/pdfpaint, internal/convert/..., internal/imageout, layout, screen; make golden and lint
- [ ] Full suite (CI)

---

## Related issues

- Relates to chinmay-sawant/blinkless#103

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 10 | 125 | 48 |
| `.md` | 1 | 59 | 0 |
| `.mod` | 1 | 2 | 2 |
| `.png` | 3 | Binary | Binary |
| `.sum` | 1 | 4 | 0 |
| No extension | 1 | 2 | 1 |
| **Total** | **17** | **192** | **51** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
