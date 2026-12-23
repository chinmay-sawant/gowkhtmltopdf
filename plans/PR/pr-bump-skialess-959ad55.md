## Summary

Bump `github.com/chinmay-sawant/skialess` from `v0.2.0` to `master` pseudo-version `v0.2.1-0.20261223145230-959ad55baa19` (`959ad55`). This aligns every `github.com/chinmay-sawant/*` dependency on its `master` pseudo-version and pulls in the `blinkless` `6059d15` bump plus identity-transform stroke snapping and rounded masked border fixes from `chinmay-sawant/skialess#9` and `#10`.

---

## Motivation / context

- Upstream PRs: `chinmay-sawant/skialess#9`, `chinmay-sawant/skialess#10`
- Issues: see **Related issues**

---

## Changes

### Dependencies

- `go.mod`: update `github.com/chinmay-sawant/skialess` from `v0.2.0` to `v0.2.1-0.20261223145230-959ad55baa19`.
- `go.sum`: update checksums for the new `skialess` pseudo-version.

### Process

- `plans/PR/pr-bump-skialess-959ad55.md`: PR body kept in sync with the GitHub PR.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Unchanged |
| **Memory** | Unchanged |
| **Behavior / correctness** | Identity-transformed strokes snap identically to untransformed strokes; all 63 golden fixtures pass |
| **API / CLI** | None |
| **Dependencies** | Direct pin `github.com/chinmay-sawant/skialess` moved from `v0.2.0` to `v0.2.1-0.20261223145230-959ad55baa19` |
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
make test: all packages ok (internal/convert 47.40s, fixturetests 24.35s)
claim-scan: clean
golangci-lint v1.64.8: clean; size-check: clean; lint-frontend: clean
make test-race: all 5 hot packages ok
version stamp ok: 0.3.2; purity guard ok; wasm build ok
python binding unittest: Ran 44 tests - OK
```

---

## Related issues

- Relates to chinmay-sawant/skialess#9
- Relates to chinmay-sawant/skialess#10

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`enhancement`)
- [x] Related issues filled
- [x] Filled body committed under `plans/PR/pr-bump-skialess-959ad55.md`

---

## Follow-ups (out of scope)

- Cut tagged `blinkless` and `skialess` releases on the next release cycle.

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
| `.md` | 1 | 126 | 0 |
| `.mod` | 1 | 1 | 1 |
| `.sum` | 1 | 2 | 2 |
| **Total** | **3** | **129** | **3** |
