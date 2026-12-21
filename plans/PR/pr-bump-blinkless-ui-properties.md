## Summary

- Bumps the blinkless pin in `go.mod` from `v0.2.1-0.20261216203911-eff4dbbe4e5c` to `v0.2.1-0.20261220202829-cbf66f4af102`, the current blinkless `master`.
- Demo sheet 51 (PR #102) shows values read from `Box.Declared`, which the old pin does not export. The sheet was rendered against a local blinkless, so a fresh clone could not reproduce it. The pin now matches what the sheet needs.

## Changes

- `go.mod`: new blinkless pseudo-version.
- `go.sum`: the new blinkless hashes replace three stale ones (`e3c90686a92c`, `9cc6e805d268`, `eff4dbbe4e5c`).
- This body file, `plans/PR/pr-bump-blinkless-ui-properties.md`, is the only other file and is not in the table below.

## Test plan

- [x] `go build ./...` exits 0.
- [x] `make test-quick` exits 0, no failing package.
- [x] Rendered `testdata/properties/html/prop-051.html` with the bumped build, using the README command (`gowkhtmltoimage --allow-local-files --font-path testdata/fonts/implemented-audit --width 794`). The output is byte-identical to the committed `testdata/properties/img/prop-051.png` (sha256 `7c129238a1f7daa633374468f6eb945b6ac60677d165e6241a60d349bf696e55`).
- [ ] CI green before merge.

## Related issues

None. Follow-up to #102.

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.mod` | 1 | 1 | 1 |
| `.sum` | 1 | 2 | 6 |
| **Total** | **2** | **3** | **7** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
