## Summary

- Invoices and receipts were losing their `<tfoot>` totals. This pins a blinkless commit that keeps them.
- `-` now reads HTML from stdin, and a local file you name on the command line is readable without `--allow-local-files`.

---

## Motivation / context

- The layout engine skipped every `table-footer-group` row, and the command still exited 0. Five golden fixtures were missing their totals.
- `-` was treated as the URL `http://-`, and `gowkhtmltopdf -o out.pdf page.html` failed with "local file access denied".
- Plans: none
- Issues: see **Related issues**

---

## Changes

### Engine pin

- `github.com/chinmay-sawant/blinkless` moves to `v0.2.2-0.20261222060141-0992e187e357` ([blinkless#84](https://github.com/chinmay-sawant/blinkless/pull/84)). No new blinkless release or tag.
- That brings footer rows, multi-column text past the last column, and table layout for well formed `<div>` CSS tables.

### CLI

- `-` as a page or `--cover` argument reads stdin, once, up to 100 MiB (`internal/cli/input.go`).
- Positional pages, `--cover`, `--header-html` and `--footer-html` files are readable. What they reference stays blocked. `--url` gets no grant.

### Fixes

- Header and footer HTML files printed the page body when the page was inline HTML (`internal/convert/hf.go`).
- A localized glyph such as the Serbian б copies and searches as the typed character (`internal/pdf/glyph_text.go`).
- Characters no font covers now produce one warning. They were written as `?` silently.

### Tests, docs and samples

- `internal/convert/golden_text_test.go` checks that every visible word of each golden fixture reaches the PDF. Known gaps are listed there as exemptions.
- Regenerated the sample PDFs and showcase images for fixtures 02, 10, 44, 45, 48, 64 and property sheet 15, and updated their expected positions and counts.
- Docs corrected for WOFF2 and vertical writing mode, which are both more limited than they said.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not measured |
| **Memory** | Not measured |
| **Behavior / correctness** | Footer rows and multi-column overflow now paint. 7 of 170 test HTML files render differently from master |
| **API / CLI** | `-` reads stdin; named input files are readable. Library and C ABI defaults unchanged |
| **Dependencies** | blinkless pseudo-version bump only |
| **Binary size / build time** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| **Security default:** a wrapper that passes an untrusted string as a page, `--cover`, `--header-html` or `--footer-html` argument can now render any file its user can read. Named symlinks are followed | Pass untrusted addresses with `--url`, or add `--no-allow-local-files` |
| A library `Document` with an inline body and a header HTML file the ACL does not allow now errors instead of printing the body as the header | Allow the header file |

---

## Test plan

- [x] `make test` (`TEST_P=1 TEST_PARALLEL=1`, without `go.work`)
- [x] `make golden`
- [x] `make lint`
- [x] `make claim-scan`
- [x] `make check-versions`
- [x] `make build`
- [x] Compared PDF pages and PNGs against master for 170 HTML files. 4 of them are too large for `gowkhtmltoimage` on both builds, so only their PDFs were compared
- [ ] Race tests (left to CI)

### Commands

```sh
make test TEST_P=1 TEST_PARALLEL=1
make golden
make lint
```

---

## Screenshots / sample output

```
fixture-44-receipt, before: the last item is followed by "PAID".
After: Subtotal 66.40, VAT 12.62, Paid total 79.02, then "PAID".
```

---

## Related issues

- Relates to chinmay-sawant/blinkless#84

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied
- [x] Related issues filled with real ticket IDs
- [x] Filled body committed under `plans/PR/pr-<slug>.md` when process-gated

---

## Follow-ups (out of scope)

- WOFF2 and `data:` `@font-face` sources are still refused by blinkless, and the fallback font is used without a warning.
- Vertical writing mode rotates lines but does not wrap them at the box height.
- Repeat table footers on every page.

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
| `.go` | 33 | 1124 | 70 |
| `.html` | 1 | 1 | 1 |
| `.js` | 6 | 27 | 24 |
| `.json` | 6 | 14 | 14 |
| `.md` | 13 | 252 | 38 |
| `.mod` | 1 | 1 | 1 |
| `.pdf` | 13 | Binary | Binary |
| `.png` | 40 | Binary | Binary |
| `.py` | 1 | 1 | 1 |
| `.sum` | 1 | 2 | 0 |
| `.webp` | 39 | Binary | Binary |
| **Total** | **154** | **1422** | **149** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
