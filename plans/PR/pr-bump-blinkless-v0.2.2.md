## Summary

- Replaces the pseudo-version pins in `go.mod` for both `github.com/chinmay-sawant/blinkless` (`v0.2.2-0.20261223115204-78178e270125` -> `v0.2.2`) and `github.com/chinmay-sawant/skialess` (`v0.1.1-0.20261223115301-0e7f4d91fa52` -> `v0.2.0`).
- Lets downstream users and `gowkhtmltopdf v0.3.2` depend on published tagged releases for both dependencies instead of commit pseudo-versions.

## Motivation / context

- Plans: None
- Issues: see **Related issues**

## Changes

### Dependencies

- `go.mod`: require `github.com/chinmay-sawant/blinkless v0.2.2` and `github.com/chinmay-sawant/skialess v0.2.0`.
- `go.sum`: update hashes for `blinkless v0.2.2` and `skialess v0.2.0` and remove stale pseudo-version entries.
- `plans/PR/pr-bump-blinkless-v0.2.2.md`: PR body file.

## Impact

| Area | Impact |
|------|--------|
| **Performance** | No runtime change (`blinkless v0.2.2` and `skialess v0.2.0` match the code previously pinned via pseudo-versions, plus release docs). |
| **Memory** | No change. |
| **Behavior / correctness** | No change. |
| **API / CLI** | No change. |
| **Dependencies** | Pins `github.com/chinmay-sawant/blinkless` to `v0.2.2` and `github.com/chinmay-sawant/skialess` to `v0.2.0`. |
| **Binary size / build time** | No change. |

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

## Test plan

- [x] `GOWORK=off CGO_ENABLED=0 go build ./...`
- [x] `GOWORK=off make test-quick`
- [x] `GOWORK=off make golden`
- [x] `GOWORK=off make claim-scan`
- [x] `GOWORK=off make lint`

### Commands

```sh
GOWORK=off CGO_ENABLED=0 go build ./...
GOWORK=off make test-quick
GOWORK=off make golden
GOWORK=off make claim-scan
GOWORK=off make lint
```

## Screenshots / sample output

No visual output changed. All golden corpus fixtures passed (`ok github.com/chinmay-sawant/gowkhtmltopdf/internal/convert 31.444s`).

## Related issues

- None

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`enhancement`)
- [x] Related issues checked (none)
- [x] Filled body committed under `plans/PR/pr-bump-blinkless-v0.2.2.md`

## Follow-ups (out of scope)

- Cut `gowkhtmltopdf v0.3.2` after merge.

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] Public API / CLI changes documented
- [ ] New rules have fixture coverage when applicable
- [ ] PR has assignee and labels
- [ ] Related issues use correct Closes/Relates keywords
- [ ] No secrets or generated artifacts committed
- [x] Diff-stat-by-extension table pasted at the bottom

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.md` | 1 | 86 | 0 |
| `.mod` | 1 | 2 | 2 |
| `.sum` | 1 | 4 | 20 |
| **Total** | **3** | **92** | **22** |
