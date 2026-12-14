## Summary

Sync user-facing documentation, plans index, and the product site (`frontend/` + rebuilt `docs/`) with the shipped `v0.3.0` release on `master`. Replaces stale `v0.2.6` / `unreleased` references and deleted `internal/html`, `internal/css`, and `internal/layout` paths with the actual `v0.3.0` Blinkless + Skialess architecture, `go.mod` direct modules, and 625-property static-PDF CSS coverage.

---

## Motivation / context

- Release notes: `plans/0.3.0/PR/release-v0.3.0.md`
- Version source: `VERSION` (`0.3.0`), `go.mod` (`go 1.26.12`, five direct pure-Go modules)
- Issues: see **Related issues**

---

## Changes

### Root and user guides (`README.md`, `documentation/*.md`, `output/README.md`)

- Updated current release stamps from `0.2.6` to `0.3.0` across `README.md`, `documentation/overview.md`, `documentation/getting-started.md`, `documentation/cli.md`, `documentation/library-api.md`, and `documentation/python.md`.
- Replaced stale `WithPDFProfile` references in `README.md` with `Document.PDFProfile` and stale `--enable-local-file-access` in `output/README.md` with `--allow-local-files`.
- Updated direct module descriptions and pipeline diagrams (`documentation/overview.md`, `documentation/getting-started.md`, `documentation/architecture.md`, `documentation/samples.md`) to match `go.mod` (`blinkless`, `skialess`, `go-text/typesetting`, `tdewolff/canvas`, `andybalholm/brotli`) and the removal of `internal/html`, `internal/css`, and `internal/layout` in favor of `blinkless`, `skialess`, `internal/pdfdom`, and `internal/pdfpaint`.
- Updated `documentation/fidelity.md` and `documentation/deferred.md` to reflect shipped `v0.3.0` capabilities (625 verified static-PDF CSS properties, multi-layer backgrounds and conic gradients, `box-shadow` inset/spread, `clip-path`, SVG `<mask>`, `backdrop-filter`, `-webkit-text-stroke`, host state selectors on public `css`/`layout`) while keeping honest limits (default unclaimed PDF 1.4, version vs profile separation, WOFF2 rejected, no JS, no Chrome parity).
- Updated `make test-race` package list in `documentation/getting-started.md` (`internal/pdfpaint` instead of deleted `internal/layout`) and PNG count in `documentation/samples.md`.
- Left historical benchmark snapshots (`2026-09-13` `0.2.6` capture) untouched per `skills/release-note/SKILL.md` Section 4.

### Plans index (`plans/README.md`)

- Indexed `0.3.0/` (`plans/0.3.0/PR/release-v0.3.0.md` and `plans/0.3.0/PR/pr-release-0.3.0.md`) and updated the `0.2.7/` row to note that the next-72 wave, 625-property Blinkless program, and 65-PDF visual regression suite shipped in `v0.3.0`.

### Product site (`frontend/` and rebuilt `docs/`)

- Updated `frontend/src/pages/LandingPage.jsx` and `frontend/src/data/content/page-{about,architecture,compatibility,dossier,fonts,getting-started,library-api,overview}.json` to `v0.3.0`, dropped "unreleased" wording, replaced deleted `internal/layout`/`internal/html`/`internal/css` references, and listed the public `html`, `css`, `layout` (`DisplayList`), and `screen` packages.
- Rebuilt `docs/` via `npm --prefix frontend run build`.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | None (docs and site only) |
| **Memory** | None |
| **Behavior / correctness** | None; documentation now matches `v0.3.0` code and `go.mod` |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `make claim-scan` (exit 0: `claim-scan: clean`)
- [x] `make check-versions` (exit 0: `versions aligned: 0.3.0`)
- [x] `make lint` (exit 0: `golangci-lint`, `size-check`, and `lint-frontend` clean)
- [x] `npm --prefix frontend run build` (exit 0: rebuilt `docs/`)

### Commands

```sh
npm --prefix frontend run build
make claim-scan
make check-versions
make lint
```

---

## Screenshots / sample output

```text
claim-scan: clean
versions aligned: 0.3.0
size-check: clean (1 allowlisted over-limit file).
src/data lint clean (11 content pages, 68 showcase items)
```

---

## Related issues

- Relates to #97 (v0.3.0 release)

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`documentation`)
- [x] Related issues filled with real ticket IDs
- [x] Filled body committed under `plans/PR/pr-docs-sync-v0.3.0.md`

---

## Follow-ups (out of scope)

- Refreshing external benchmarks for `v0.3.0` is separate from this documentation sync.

---

## Reviewer checklist

- [x] Behavior matches summary and test plan
- [x] No unrelated changes in diff
- [x] Public API / CLI changes documented
- [x] PR has assignee and labels
- [x] Related issues use correct Closes/Relates keywords
- [x] Diff-stat-by-extension table pasted at the bottom

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.html` | 1 | 1 | 1 |
| `.js` | 7 | 160 | 160 |
| `.json` | 8 | 31 | 29 |
| `.jsx` | 1 | 3 | 3 |
| `.md` | 12 | 128 | 106 |
| **Total** | **29** | **323** | **299** |
