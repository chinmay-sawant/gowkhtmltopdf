## Summary

Bump all release version sources from `0.2.6` to `0.3.0` (`VERSION`, `internal/cli/help.go`, `bindings/c/include/gowkhtmltopdf.h`, `bindings/python/pyproject.toml`, `bindings/python/src/gowkhtmltopdf/__init__.py`, and `bindings/python/tests/test_binding.py`), update `CHANGELOG.md` with the `0.3.0 (2026-12-15)` release summary, rebuild the version-stamped browser WASM asset (`0.3.0`), and add the GitHub Release notes at `plans/0.3.0/PR/release-v0.3.0.md`. `LibraryVersion` (`0.12.7-dev`) is intentionally unchanged.

---

## Motivation / context

- Release checklist: `RELEASE.md`
- Release notes body: `plans/0.3.0/PR/release-v0.3.0.md`
- Issues and PRs shipped since `v0.2.6`: PRs #74, #76, #77, #78, #79, #81, #83, #84, #85, #87, #89, #90, #91, #92, #93, #94, #95, #96 (closes #88 via #89).

---

## Changes

### Version sources

- Bumped `VERSION` to `0.3.0`.
- Bumped `internal/cli/help.go` default `Version` to `0.3.0`.
- Bumped `bindings/c/include/gowkhtmltopdf.h` `GOWKHTMLTOPDF_VERSION` to `0.3.0` (kept `GOWKHTMLTOPDF_ABI_VERSION 1` and `GOWKHTMLTOPDF_LIBRARY_VERSION "0.12.7-dev"`).
- Bumped `bindings/python/pyproject.toml` (`version`), `bindings/python/src/gowkhtmltopdf/__init__.py` (`__version__`), and `bindings/python/tests/test_binding.py` assertion to `0.3.0`.

### Changelog, release notes, and WASM asset

- Moved `CHANGELOG.md` `## Unreleased` content into `## 0.3.0 (2026-12-15)` with the full summary of changes since `0.2.6`, leaving an empty `## Unreleased` heading at the top.
- Added `plans/0.3.0/PR/release-v0.3.0.md` for the GitHub Release body.
- Rebuilt `frontend/public/wasm/gowkhtmltopdf.wasm` and synced `docs/wasm/gowkhtmltopdf.wasm` with `wasmVersion=0.3.0` so the frontend production build stays clean.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | No runtime behavior change in this bump PR |
| **Memory** | No runtime behavior change in this bump PR |
| **Behavior / correctness** | `--version`, C ABI `gowkhtmltopdf_version()`, Python `gowkhtmltopdf.__version__`, and WASM `wasmVersion` report `0.3.0` |
| **API / CLI** | No API or flag changes; `LibraryVersion` stays `0.12.7-dev` and C ABI stays v1 |
| **Dependencies** | None added or changed |
| **Binary size / build time** | Rebuilt `docs/wasm/gowkhtmltopdf.wasm` and `frontend/public/wasm/gowkhtmltopdf.wasm` (44 MiB) for `0.3.0` |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `make check-versions` (exit 0: `versions aligned: 0.3.0`)
- [x] `make test` (exit 0: all packages green)
- [x] `make golden` (exit 0: all 63 golden fixtures pass)
- [x] `make claim-scan` (exit 0: `claim-scan: clean`)
- [x] `make lint` (exit 0: golangci-lint v1.64.8, `size-check`, and `lint-frontend` clean)
- [x] `make build` + `./bin/gowkhtmltopdf --version` (exit 0: `Version: 0.3.0`)
- [x] `CGO_ENABLED=0 go build ./...` (exit 0)
- [x] `CGO_ENABLED=1 make c-shared && make python-binding-test` (exit 0: 44/44 Python binding tests pass)
- [ ] `make wasm-test` (partial in sandbox: `check-wasm-contract.sh` passed, `make wasm` built `0.3.0`, `frontend` lint/build/smoke-test all passed; `test:live-demo` failed only because Puppeteer Chromium cannot start `chrome_crashpad_handler` inside the sandbox; full browser test runs in CI `wasm` job)

### Commands

```sh
make check-versions      # exit 0
make test                # exit 0
make golden              # exit 0
make claim-scan          # exit 0
make lint                # exit 0
make build               # exit 0 (./bin/gowkhtmltopdf --version -> Version: 0.3.0)
CGO_ENABLED=0 go build ./... # exit 0
CGO_ENABLED=1 make c-shared && make python-binding-test # exit 0 (44 tests OK)
```

---

## Screenshots / sample output

```
$ ./bin/gowkhtmltopdf --version
Name: gowkhtmltopdf
Version: 0.3.0

$ make check-versions
bash scripts/check_versions.sh
versions aligned: 0.3.0

$ make claim-scan
claim-scan: clean
```

---

## Related issues

- Relates to #88 (fixed in #89, included in v0.3.0)

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`documentation`, `enhancement`)
- [x] Related issues filled with real ticket IDs
- [x] Filled body committed under `plans/0.3.0/PR/pr-release-0.3.0.md`

---

## Follow-ups (out of scope)

- After CI is green and this PR is merged to `master`, tag `v0.3.0` and push the tag on explicit user approval, then publish the GitHub Release using `plans/0.3.0/PR/release-v0.3.0.md`.

---

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] Public API / CLI changes documented
- [ ] New rules have fixture coverage when applicable
- [ ] PR has assignee and labels
- [ ] Related issues use correct Closes/Relates keywords
- [ ] No secrets or generated artifacts committed
- [ ] Diff-stat-by-extension table pasted at the bottom

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 1 | 1 | 1 |
| `.h` | 1 | 1 | 1 |
| `.md` | 2 | 179 | 16 |
| `.py` | 2 | 2 | 2 |
| `.toml` | 1 | 1 | 1 |
| `.wasm` | 2 | Binary | Binary |
| No extension | 1 | 1 | 1 |
| **Total** | **10** | **185** | **22** |
