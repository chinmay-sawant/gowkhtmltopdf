## Summary

- Table cells are centred by default, `::before` and `::after` make real boxes, and block bottom margins are kept.
- Fixes blank and near-empty pages, semi-transparent colours and several tall-cell and vertical-text problems.

---

## Motivation / context

These close the findings left open by #109.

- Plans: none
- Issues: see **Related issues**

---

## Changes

### Engine pin

- `github.com/chinmay-sawant/blinkless` moves to `v0.2.2-0.20261222111229-093294afe968` (blinkless [#90](https://github.com/chinmay-sawant/blinkless/pull/90), [#91](https://github.com/chinmay-sawant/blinkless/pull/91)). No new blinkless release or tag.

### Fixes

- `rgba()` alpha is applied once. A 50% colour painted as 25%.
- A box with a background image or gradient now splits across pages instead of moving whole.
- `backdrop-filter` applies only to its own box, which fixes a blank first page.
- Text of a very tall cell ends above the next row, and a cell sliced by a page break keeps its bottom rule.
- A long word in vertical text splits between characters, and multi-run vertical columns stay together across pages.

### Samples

- Regenerated `output/` and property samples, and updated pinned fixture positions after checking each shift.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not measured |
| **Memory** | Not measured |
| **Behavior / correctness** | Many documents lay out differently |
| **API / CLI** | None |
| **Dependencies** | blinkless pseudo-version bump only |
| **Binary size / build time** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Cell text is centred vertically | `td, th { vertical-align: top }` |
| Kept bottom margins make pages taller and can move content to another page | Reduce the margin |
| Semi-transparent colours paint stronger than before | Lower the alpha |

---

## Test plan

- [x] `make test`, `make golden`, `make lint`, `make claim-scan`, `make check-versions` (without `go.work`)
- [x] Compared output with master and checked changed pages
- [ ] Race tests (left to CI)

---

## Related issues

- Relates to #109

---

## Follow-ups (out of scope)

- Boxes without side borders are not stretched when pagination pushes their content down, which leaves a short background on some pages (`isBoxChromeEligible`).
- Text beside a float can drop below it a line or two early.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 27 | 989 | 153 |
| `.md` | 2 | 9 | 1 |
| `.mod` | 1 | 1 | 1 |
| `.pdf` | 96 | Binary | Binary |
| `.png` | 53 | Binary | Binary |
| `.sum` | 1 | 2 | 0 |
| **Total** | **180** | **1001** | **155** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
