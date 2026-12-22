## Summary

Pins blinkless to chinmay-sawant/blinkless#99 and refreshes the samples it changes. The main fix is line breaking: lines no longer wrap a word early.

---

## Motivation / context

- Plans: none
- Issues: none

---

## Changes

- Trailing spaces hang; form controls have sizes and tracks; list numbering, column and vertical text gaps closed.
- 21 committed `output/` PDFs regenerated, with their expected positions and counts. Page counts are unchanged. Pages from fixtures 11, 37, 52 and 59 were compared by eye.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Line breaks change in many documents |
| **API / CLI** | None in this repo |
| **Dependencies** | blinkless pin only |
| **Performance, memory, binary size** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Renderings reflow where a word now fits | Regenerate any pinned outputs |

---

## Test plan

- [x] `go test ./internal/convert/fixturetests`, pinned lint, `make claim-scan size-check`
- [ ] `make test`, `make golden`, full `make lint` (left to CI)

---

## Related issues

- Relates to chinmay-sawant/blinkless#99

---

## Follow-ups (out of scope)

- `<select>` paints its options on one line; textarea placeholder is not painted.
- Ruby, right-to-left and `text-combine-upright` vertical text use the old layout.
- Nested lists get extra vertical space compared with Chrome.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 12 | 17 | 16 |
| `.md` | 1 | 5 | 0 |
| `.mod` | 1 | 1 | 1 |
| `.pdf` | 22 | Binary | Binary |
| `.sum` | 1 | 2 | 2 |
| **Total** | **37** | **25** | **19** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
