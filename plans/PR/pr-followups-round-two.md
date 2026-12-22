## Summary

Brings in the merged blinkless and skialess fixes, fixes two pagination problems, and accepts CFF and network WOFF2.

---

## Motivation / context

- Follow-ups found while doing [#111](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/111) and [#112](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/112).
- Depends on blinkless [#94](https://github.com/chinmay-sawant/blinkless/pull/94) and skialess [#6](https://github.com/chinmay-sawant/skialess/pull/6), both merged.

---

## Changes

- Pagination: bordered boxes fill to the page foot above a moved child; table backgrounds cover pushed rows; `body` colour covers every page.
- Vertical text: highlights follow their words; `sideways-lr` boxes move with their text.
- Text: translucent strokes paint in their own pass.
- Fonts: `.woff2` through `--font-path`, CFF outlines and network WOFF2.
- Fixture 43: removed a `margin-top: -27pt` rule that only looked right while floats and grid items ignored margins. Chrome overlaps the text with it.
- Docs, website text, samples, screenshots and pinned tests updated. No new tags or releases.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Layout changes on several sample pages |
| **API / CLI** | `--font-path` accepts `.woff2` |
| **Dependencies** | blinkless and skialess pins only |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Network WOFF2 is now fetched | Use the existing network policy to block remote fonts |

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

- Descenders in vertical text stick out past the column's left edge.
- A gradient or image on `body` does not cover the whole page.
- A multi-column box starting mid-page can push a line out of reading order.
- A `sideways-lr` box taller than a page is not split.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 24 | 683 | 31 |
| `.html` | 2 | 1 | 2 |
| `.js` | 6 | 8 | 8 |
| `.json` | 3 | 6 | 6 |
| `.md` | 12 | 110 | 23 |
| `.mod` | 1 | 2 | 2 |
| `.pdf` | 18 | Binary | Binary |
| `.png` | 33 | Binary | Binary |
| `.sum` | 1 | 4 | 0 |
| `.webp` | 25 | Binary | Binary |
| `.woff2` | 1 | Binary | Binary |
| **Total** | **126** | **814** | **72** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
