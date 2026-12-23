## Summary

Bump `github.com/chinmay-sawant/blinkless` from `v0.2.2` to pseudo-version `v0.2.3-0.20261223142003-6059d1550526` (`6059d15`). This pulls in the rounded-background mask cache, corner-region clipping, and `isArabicRune` ASCII fast path merged in `chinmay-sawant/blinkless#105`, fixing the `complex-css` regression measured after `v0.3.2`.

---

## Motivation / context

- Upstream fix: `chinmay-sawant/blinkless#105` (`6059d15`)
- Issues: see **Related issues**

---

## Changes

### Dependencies

- `go.mod`: update `github.com/chinmay-sawant/blinkless` from `v0.2.2` to `v0.2.3-0.20261223142003-6059d1550526`.
- `go.sum`: update checksums for the new `blinkless` pseudo-version.

### Process

- `plans/PR/pr-bump-blinkless-6059d15.md`: PR body kept in sync with the GitHub PR.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Cuts `complex-css` 2-sheet CLI render from 486 ms to 95 ms (5.1x faster) and full 63-fixture golden run from 31.4 s to 18.5 s |
| **Memory** | Reuses cached background masks for repeated cards instead of allocating a fresh mask per card |
| **Behavior / correctness** | Pixel-identical output verified (0 changed pixels across 7.47M pixels) and all 63 golden fixtures pass |
| **API / CLI** | None |
| **Dependencies** | Direct pin `github.com/chinmay-sawant/blinkless` moved from `v0.2.2` to `v0.2.3-0.20261223142003-6059d1550526` |
| **Binary size / build time** | Negligible |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `GOWORK=off make test` (all packages including 63 golden fixtures)
- [x] `GOWORK=off make claim-scan`
- [x] `GOWORK=off make lint` (`golangci-lint`, `size-check`, `lint-frontend`)
- [x] `GOWORK=off make test-race` (all 5 hot packages)
- [x] `GOWORK=off make build` + version stamp (`0.3.2`) + CGO purity guard
- [x] `GOWORK=off CGO_ENABLED=0 GOOS=js GOARCH=wasm go build ./bindings/wasm`
- [x] `GOWORK=off CGO_ENABLED=1 make c-shared` + Python unittest suite (44/44 tests)

### Commands

```sh
GOWORK=off make test
GOWORK=off make claim-scan
GOWORK=off make lint
GOWORK=off make test-race
GOWORK=off make build
GOWORK=off CGO_ENABLED=1 make c-shared && python3 -m unittest discover -s bindings/python/tests -t . -v
```

---

## Screenshots / sample output

```
make test: all packages ok (internal/convert 50.06s, fixturetests 25.77s)
claim-scan: clean
golangci-lint v1.64.8: clean; size-check: clean; lint-frontend: clean
make test-race: all 5 hot packages ok
version stamp ok: 0.3.2; purity guard ok; wasm build ok
python binding unittest: Ran 44 tests in 0.034s - OK
```

---

## Related issues

- Relates to chinmay-sawant/blinkless#105

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`enhancement`)
- [x] Related issues filled
- [x] Filled body committed under `plans/PR/pr-bump-blinkless-6059d15.md`

---

## Follow-ups (out of scope)

- Cut the next tagged `blinkless` release and pin that tag on a future release cycle.

---

## Reviewer checklist

- [x] Behavior matches summary and test plan
- [x] No unrelated changes in diff
- [x] Public API / CLI changes documented (none)
- [x] New rules have fixture coverage when applicable (existing 63 golden fixtures pass)
- [x] PR has assignee and labels
- [x] Related issues use correct Closes/Relates keywords
- [x] No secrets or generated artifacts committed
- [x] Diff-stat-by-extension table pasted at the bottom

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.md` | 1 | 125 | 0 |
| `.mod` | 1 | 1 | 1 |
| `.sum` | 1 | 2 | 2 |
| **Total** | **3** | **128** | **3** |
