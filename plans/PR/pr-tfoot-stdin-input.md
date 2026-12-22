## Summary

- Invoices and receipts were losing their `<tfoot>` totals. This pins a blinkless commit that keeps them.
- `-` now reads HTML from stdin, and a local file you name on the command line is readable without `--allow-local-files`.
- Table footers repeat on every page, WOFF2 fonts load from local files and `data:` URLs, and vertical text wraps.

---

## Motivation / context

- The layout engine skipped every `table-footer-group` row, and the command still exited 0. Five golden fixtures were missing their totals.
- `-` was treated as the URL `http://-`, and `gowkhtmltopdf -o out.pdf page.html` failed with "local file access denied".
- Plans: none
- Issues: see **Related issues**

---

## Changes

### Engine pin

- `github.com/chinmay-sawant/blinkless` moves to `v0.2.2-0.20261222082202-e1a719c33436` (blinkless [#84](https://github.com/chinmay-sawant/blinkless/pull/84), [#85](https://github.com/chinmay-sawant/blinkless/pull/85), [#86](https://github.com/chinmay-sawant/blinkless/pull/86), [#87](https://github.com/chinmay-sawant/blinkless/pull/87)). No new blinkless release or tag.
- That brings footer rows, multi-column text past the last column, table layout for well formed `<div>` CSS tables, floats inside columns, `row-gap` between wrapped column rows, and `url()` resolved against the stylesheet that holds it. A network stylesheet can no longer pass `file:` addresses to the image loader.

### CLI

- `-` as a page or `--cover` argument reads stdin, once, up to 100 MiB (`internal/cli/input.go`).
- Positional pages, `--cover`, `--header-html` and `--footer-html` files are readable. What they reference stays blocked. `--url` gets no grant.

### Fixes

- Header and footer HTML files printed the page body when the page was inline HTML (`internal/convert/hf.go`).
- A localized glyph such as the Serbian б copies and searches as the typed character (`internal/pdf/glyph_text.go`).
- Characters no font covers now produce one warning. They were written as `?` silently.

### Footers, fonts and vertical text

- `<tfoot>` repeats at the bottom of each page a table spans (`internal/pdfpaint/paint_table_footer.go`). A footer taller than a quarter page is not repeated.
- WOFF2 `@font-face` works from local files and `data:` URLs. Network WOFF2 is still refused. Font refusals now reach the log.
- `vertical-rl` and `vertical-lr` text wraps into columns at the box height.
- `TestPrintMinIntrinsicSizingVerticalColumnFlex` now expects 34pt, not 24pt: the flex item's minimum width counts its 10pt padding. Not checked against a browser.

### Bugs found while testing the above

- Text after a repeating header or footer table no longer drifts down the page (`internal/pdfpaint/paint_flow_tables.go`).
- A table row or `rowspan` group taller than a page no longer pushes later rows pages down or panics.
- A vertical text box that starts mid-page moves to the next page when it fits there (`internal/pdfpaint/paint_vertical_text.go`).
- A header or footer that fails to load now warns under `skip` and reports once under `abort`.
- A header/footer flag placed before `--header-html` also reaches the `--toc` page.
- Identical warnings are logged once.
- A missing local file says `file not found`, not a network policy error.
- **Security:** `--allow DIR` could be escaped with `DIR/link/../file` when `link` is a symlink leaving `DIR`. The path is now cleaned before it is checked and opened (`internal/load/load.go`).

### Tests, docs and samples

- `internal/convert/golden_text_test.go` checks that every visible word of each golden fixture reaches the PDF. Known gaps are listed there as exemptions.
- Regenerated the sample PDFs and showcase images for fixtures 02, 10, 44, 45, 48, 64 and property sheet 15, the sample PDFs for fixtures 62 and 64 and property sheet 22, and updated their expected positions and counts.
- Docs updated for WOFF2 and vertical writing mode, including what is still unsupported.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not measured |
| **Memory** | Not measured |
| **Behavior / correctness** | Footer rows and multi-column overflow now paint. 9 of 170 test HTML files render differently from master |
| **API / CLI** | `-` reads stdin; named input files are readable. Library and C ABI defaults unchanged |
| **Dependencies** | blinkless pseudo-version bump only. No new direct dependency |
| **Binary size / build time** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| **Fonts:** untrusted HTML can now make the engine decode WOFF2 from a `data:` URL. This loosens part of an earlier hardening change | Sanitize untrusted HTML before converting it |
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

- WOFF2 over the network, CFF/OTTO fonts, and WOFF2 through `--font-path` are still unsupported.
- Vertical writing: block children still stack downward, mixed content keeps the one-line layout, and `sideways-*` is rejected.
- Up to about 15pt of extra space can remain after a repeating table, and a very tall spanning cell's text can overlap a repeated header or footer by a few points.
- A vertical text box taller than a page is still cut.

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
| `.go` | 55 | 2551 | 191 |
| `.html` | 1 | 1 | 1 |
| `.js` | 6 | 28 | 25 |
| `.json` | 8 | 20 | 20 |
| `.md` | 18 | 336 | 60 |
| `.mod` | 1 | 1 | 1 |
| `.pdf` | 15 | Binary | Binary |
| `.png` | 40 | Binary | Binary |
| `.py` | 1 | 1 | 1 |
| `.sum` | 1 | 8 | 0 |
| `.webp` | 39 | Binary | Binary |
| `.woff2` | 1 | Binary | Binary |
| **Total** | **186** | **2946** | **299** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
