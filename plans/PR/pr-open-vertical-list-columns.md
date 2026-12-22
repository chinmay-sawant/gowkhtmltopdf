## Summary

Pins blinkless to chinmay-sawant/blinkless#98 and paints its vertical glyph forms. This brings list numbering attributes, paragraph splitting in fixed-height and image-output columns, vertical text beside floats and form controls, and vertical punctuation.

---

## Motivation / context

- Plans: none
- Issues: none

---

## Changes

### Painting
- Upright vertical text passes the font's vertical-form information to the PDF and image painters.

### Engine pin
- blinkless moves to the merge commit of #98 (pseudo-version, no tag).
- The column spanner case in `TestPrintMulticolFill` now expects Chrome's positions.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not measured |
| **Memory** | Not measured |
| **Behavior / correctness** | `<ol start>`, `reversed`, `li value`; fixed-height and image columns split paragraphs; vertical text beside floats and controls; `vert` glyphs |
| **API / CLI** | None in this repo |
| **Dependencies** | blinkless pin only |
| **Binary size / build time** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] Targeted `go test -run` on the tests covering each change
- [x] Pinned golangci-lint on the touched packages, `make size-check`, `make claim-scan`
- [ ] `make test`, `make golden`, full `make lint` (left to CI)

---

## Related issues

- Relates to chinmay-sawant/blinkless#98

---

## Follow-ups (out of scope)

- `counter(list-item)` in generated content, `li` wrapped in a `div`, `decimal-leading-zero`.
- `column-height` / `column-wrap` rows and `max-height` without `height` still do not split the same way.
- Vertical text: unsized form controls have no intrinsic size, turned controls turn their padding and borders, some columns wrap a word early, `shape-outside` is ignored.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 5 | 222 | 7 |
| `.md` | 1 | 4 | 0 |
| `.mod` | 1 | 1 | 1 |
| `.sum` | 1 | 2 | 28 |
| **Total** | **8** | **229** | **36** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
