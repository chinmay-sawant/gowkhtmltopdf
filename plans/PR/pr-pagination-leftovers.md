## Summary

- Table rows keep their intended spacing across pagination.
- Tall cells and vertical text split across pages without overlap or lost borders.
- Pins a blinkless commit that fixes network stylesheet URL leaks and honours table sizes.

---

## Motivation / context

These are the limits left open by #108 and the bugs found while closing them.

- Plans: none
- Issues: see **Related issues**

---

## Changes

### Engine pin

- `github.com/chinmay-sawant/blinkless` moves to `v0.2.2-0.20261222093710-5a023d672a4d` (blinkless [#88](https://github.com/chinmay-sawant/blinkless/pull/88), [#89](https://github.com/chinmay-sawant/blinkless/pull/89)). No new blinkless release or tag.

### Fixes

- Spacer rows, tall rows with little paint and borderless `thead`/`tfoot` rows are no longer squeezed together.
- No extra space after a table with a repeating header or footer.
- Text of a tall spanning cell moves clear of the repeated header or footer.
- Vertical text taller than a page continues on the next page, including CJK text and text in table cells.
- A line just under a page edge is no longer drawn into the top margin.
- Collapsed borders stay on every page of a row taller than a page.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not measured |
| **Memory** | Not measured |
| **Behavior / correctness** | 5 of 170 test HTML files render differently from master |
| **API / CLI** | None |
| **Dependencies** | blinkless pseudo-version bump only |
| **Binary size / build time** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Table `height` and `width` settings that were ignored now apply, so rows and page breaks can move | Remove the size if the old layout was wanted |
| Bare paths in stylesheet image properties no longer load | Write `url(a.png)` |

---

## Test plan

- [x] `make test`, `make golden`, `make lint`, `make claim-scan`, `make check-versions` (without `go.work`)
- [x] Compared output with master for 170 HTML files and viewed changed pages
- [ ] Race tests (left to CI)

---

## Related issues

- Relates to #108

---

## Follow-ups (out of scope)

- Table cells default to top alignment; browsers centre them.
- A very tall spanning cell's last line can still end a few points low.
- A single long Latin word in vertical text is not split.
- Pseudo-elements are always inline.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 14 | 959 | 59 |
| `.md` | 2 | 9 | 1 |
| `.mod` | 1 | 1 | 1 |
| `.pdf` | 8 | Binary | Binary |
| `.sum` | 1 | 2 | 0 |
| **Total** | **26** | **971** | **61** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
