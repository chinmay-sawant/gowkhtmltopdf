## Summary

- Promotes `gowkhtmltopdf` to `0.3.2` across `VERSION`, CLI default version, C ABI header, Python package, browser WASM binary, `CHANGELOG.md`, user documentation, and the built `docs/` site.
- Adds GitHub Release notes at `plans/0.3.2/PR/release-v0.3.2.md` covering all 16 merged PRs (#107 through #122) since `v0.3.1`, including `blinkless v0.2.2` and `skialess v0.2.0`.

## Motivation / context

- Plans: `plans/0.3.2/PR/release-v0.3.2.md`, `plans/README.md`
- Issues: None

## Changes

### Version sources and bindings

- `VERSION`: `0.3.1` -> `0.3.2`.
- `internal/cli/help.go`: default `var Version = "0.3.2"`.
- `bindings/c/include/gowkhtmltopdf.h`: `GOWKHTMLTOPDF_VERSION "0.3.2"` (`GOWKHTMLTOPDF_ABI_VERSION` stays `1`, `GOWKHTMLTOPDF_LIBRARY_VERSION` stays `"0.12.7-dev"`).
- `bindings/python/pyproject.toml`, `bindings/python/src/gowkhtmltopdf/__init__.py`, and `bindings/python/tests/test_binding.py`: `0.3.2` (`library_version` stays `"0.12.7-dev"`).
- `frontend/public/wasm/gowkhtmltopdf.wasm` and `docs/wasm/gowkhtmltopdf.wasm`: rebuilt with `wasmVersion=0.3.2`.

### Changelog, release notes, docs, and site

- `CHANGELOG.md`: promoted `## Unreleased` into `## 0.3.2 (2026-12-23)` covering PRs #107 through #122 (reconciling WOFF2 bullets, adding PR #119-#122 and missing PR #118/#110/#109 items, and leaving an empty `## Unreleased` heading on top).
- `plans/0.3.2/PR/release-v0.3.2.md` and `plans/README.md`: added `v0.3.2` release notes and index entry.
- `doc.go`, `README.md`, `documentation/{overview,getting-started,cli,library-api,python}.md`: updated current version references to `0.3.2`.
- `frontend/src/components/CommandPalette.jsx` and `frontend/src/data/content/{page-about,page-getting-started,page-library-api}.json`: updated site copy to `v0.3.2` and rebuilt `docs/` via `npm --prefix frontend run build`.

## Impact

| Area | Impact |
|------|--------|
| **Performance** | No engine runtime change. |
| **Memory** | No engine runtime change. |
| **Behavior / correctness** | Version stamps, release notes, docs, WASM binary, and site match `0.3.2`. |
| **API / CLI** | `gowkhtmltopdf --version`, `gowkhtmltopdf_version()`, and `gowkhtmltopdf.__version__` report `0.3.2`. `LibraryVersion` stays `0.12.7-dev`. |
| **Dependencies** | No change (`blinkless v0.2.2` and `skialess v0.2.0` already merged in PR #122). |
| **Binary size / build time** | Rebuilt `gowkhtmltopdf.wasm` and `docs/` bundle. |

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None in this release-prep PR | Full `0.3.2` security and migration notes are in `CHANGELOG.md` and `plans/0.3.2/PR/release-v0.3.2.md`. |

## Test plan

- [x] `GOWORK=off make check-versions` (`versions aligned: 0.3.2`)
- [x] `GOWORK=off make build` + `--version` stamp check (`0.3.2`) + `GOWORK=off CGO_ENABLED=0 go build ./...`
- [x] `GOWORK=off CGO_ENABLED=1 make c-shared` + `make python-binding-test` (44 tests ok)
- [x] `GOWORK=off make wasm` + `bash scripts/check-wasm-contract.sh` + `npm --prefix frontend run build` + `npm --prefix frontend test`
- [x] `GOWORK=off go test -count=1 ./internal/cli ./bindings/c ./bindings/wasm`
- [x] `GOWORK=off make claim-scan` (`claim-scan: clean`)
- [x] `GOWORK=off make lint` (`golangci-lint`, `size-check`, `lint-frontend` clean)

### Commands

```sh
GOWORK=off make check-versions
GOWORK=off make build
GOWORK=off CGO_ENABLED=0 go build ./...
GOWORK=off CGO_ENABLED=1 make c-shared
make python-binding-test
GOWORK=off make wasm
bash scripts/check-wasm-contract.sh
npm --prefix frontend run build
npm --prefix frontend test
GOWORK=off make claim-scan
GOWORK=off make lint
```

## Screenshots / sample output

No PDF layout output changed in this release-prep PR. All 7 CI jobs on PR #122 (identical engine code) passed, and all local version, build, Python, WASM contract, frontend build/smoke, claim-scan, and lint gates exited 0.

## Related issues

- None

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`documentation`, `enhancement`)
- [x] Related issues checked (none)
- [x] Filled body committed under `plans/PR/pr-release-0.3.2.md`

## Follow-ups (out of scope)

- After merge: push tag `v0.3.2`, verify `.github/workflows/release.yml` and `.github/workflows/publish-pypi.yml`, and publish `plans/0.3.2/PR/release-v0.3.2.md` to the GitHub Release.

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
| `.go` | 2 | 4 | 4 |
| `.h` | 1 | 1 | 1 |
| `.html` | 1 | 1 | 1 |
| `.js` | 6 | 12 | 12 |
| `.json` | 3 | 5 | 5 |
| `.jsx` | 1 | 3 | 3 |
| `.md` | 10 | 194 | 91 |
| `.py` | 2 | 2 | 2 |
| `.toml` | 1 | 1 | 1 |
| `.wasm` | 2 | Binary | Binary |
| No extension | 1 | 1 | 1 |
| **Total** | **30** | **224** | **121** |
