## Summary

- Bumps every version source from `0.3.0` to `0.3.1`, adds the `0.3.1 (2026-12-22)` changelog entry and the GitHub Release body, and rebuilds the browser WASM asset.
- 0.3.1 carries the shaping race fix (#104), the long-document speedup (#100), the property demo fixes (#99, #101, #102), and blinkless v0.2.1 (#103, #105).

## Changes

- `VERSION`, `internal/cli/help.go`, `bindings/c/include/gowkhtmltopdf.h`, `bindings/python/pyproject.toml`, `bindings/python/src/gowkhtmltopdf/__init__.py`, `bindings/python/tests/test_binding.py`: `0.3.1`. `LibraryVersion` (`0.12.7-dev`) is unchanged on purpose.
- `CHANGELOG.md`: new `0.3.1` section.
- `frontend/public/wasm/gowkhtmltopdf.wasm` and `docs/wasm/gowkhtmltopdf.wasm`: rebuilt with `wasmVersion=0.3.1`.
- `plans/0.3.1/PR/release-v0.3.1.md` (release body), `plans/README.md` (index row), and this file.

## Test plan

- [x] `make check-versions` prints `versions aligned: 0.3.1`.
- [x] `go build ./...`, `make test-quick`, `make golden`, and `make claim-scan` all exit 0.
- [ ] CI green before merge.
- [ ] After merge: tag `v0.3.1` and let `release.yml` publish. PyPI publishes from the tag.

## Related issues

None.

## Diff stat by extension

__TABLE__

🤖 Generated with [Claude Code](https://claude.com/claude-code)
