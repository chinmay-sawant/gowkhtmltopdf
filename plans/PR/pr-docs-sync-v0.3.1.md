## Summary

The README, several documentation pages and the product site still described 0.3.0 or 0.2.6. This syncs them with 0.3.1. No engine code changes.

## Changes

### README
- Status is 0.3.1, with a short "Recent releases" section for 0.3.1 and 0.3.0.
- Added `go install ...@v0.3.1` commands.
- Says the `perf/improvements` work shipped in 0.3.1 and that the benchmark capture was not re-run on the released build.
- Fixed the benchmark capture date in the documentation table.

### Documentation
- `CONTRIBUTING.md` pointed contributors at `internal/html`, `internal/css` and `internal/layout`, which 0.3.0 removed.
- Added out-of-date notes to the architecture deep dives and the compatibility matrix, which still cite those packages.
- Updated version text in `doc.go` and `RELEASE.md`, and the date in `documentation/README.md`.

### Site
- Updated the version and install commands, and the engine version on the benchmarks page.
- Rebuilt `docs/`.

## Impact

Documentation and site text only. No behavior, API, CLI or dependency changes.

## Breaking changes / migration

None.

## Test plan

- [x] `make claim-scan`
- [x] `go build ./...`
- [x] `bash scripts/check_versions.sh`
- [x] `npm --prefix frontend run lint` and `npm --prefix frontend run build`
- [ ] `make test`, `make golden`, `make lint` (not run: the only Go change is a doc comment)

## Related issues

None.

## Follow-ups (out of scope)

- Rewrite the architecture deep dives and compatibility matrix evidence paths for Blinkless and `internal/pdfpaint`.

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 1 | 3 | 3 |
| `.html` | 1 | 1 | 1 |
| `.js` | 6 | 11 | 11 |
| `.json` | 2 | 4 | 4 |
| `.jsx` | 2 | 4 | 4 |
| `.md` | 11 | 129 | 13 |
| **Total** | **23** | **152** | **36** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
