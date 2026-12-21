## Summary

- Moves the blinkless pin in `go.mod` from the pseudo-version `v0.2.1-0.20261220202829-cbf66f4af102` to the tagged release `v0.2.1`.
- The tag is the same line of work the pseudo-version pointed at, plus the batched ancestor text change. A tag lets the next gowkhtmltopdf release depend on a published version instead of a commit hash.

## Changes

- `go.mod`: blinkless `v0.2.1`.
- `go.sum`: the matching hashes.
- This body file, `plans/PR/pr-bump-blinkless-v0.2.1.md`, is the only other file and is not in the table below.

## Test plan

- [x] `go build ./...` exits 0.
- [x] `make test-quick` exits 0, no failing package.
- [x] `make claim-scan` prints `claim-scan: clean`.
- [ ] CI green before merge.

## Related issues

None. Follow-up to #103 and #104.

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.md` | 1 | 27 | 0 |
| `.mod` | 1 | 1 | 1 |
| `.sum` | 1 | 2 | 2 |
| **Total** | **3** | **30** | **3** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
