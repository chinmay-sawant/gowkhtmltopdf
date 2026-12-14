## Summary

- This branch makes Blinkless the only layout engine behind the PDF output. The old local `internal/html`, `internal/css` and most of `internal/layout` code is deleted (about 151k lines out, 8k in).
- It also fixes the CSS property demos and regenerates their screenshots and PDFs, then pins Blinkless `v0.2.0` and regenerates the fixture 56 samples.
- Sibling PRs: see sibling PRs for blinkless, skialess, ownframe. This PR depends on them (see Merge order).

---

## Motivation / context

- Plan: `plans/0.2.7/97-single-source-of-truth-blinkless.md` (one engine instead of two that disagree).
- Triage notes: `plans/0.2.7/98-convert-test-triage.md`, `99-box-test-decisions.md`, `99-svg-test-decisions.md`, `99-text-test-decisions.md`.
- Overlap note: an earlier PR #49 from the same branch name `chore/fixes` was already merged. The merge base of this branch with `origin/master` is `1443b736` (master tip, PR #95), so none of the commits below are in master. The list is the real net diff against current master.

---

## Changes

### CSS demo and property fixes (7c0bf9eb ... d52cae0f, 6d44080b)

- `7c0bf9eb` fix(properties): regenerate demo screenshots with gowkhtmltoimage
- `3293bead` chore(properties): regenerate demo PDFs
- `4a9d6f49` fix(properties): stronger demos and regenerated screenshots after gradient fixes
- `86315e73` fix(properties): regenerate screenshots after mask, blend and attachment fixes
- `98e0135f` fix(properties): regenerate prop-003 so the fixed background shows only the gradient
- `6d44080b` Merge master into chore/fixes
- `673a7794` fix(properties): clearer slice demo and copy for border rows
- `dfd0fe59` chore(properties): regenerate the 50 property screenshots
- `06bdbd0a` chore(properties): fix demos and regenerate the 50 property screenshots and PDFs
- `bb80eebf` fix: pin rendering engines, correct final-line hyphenation and refresh CSS demos
- `22a78ea4` fix(properties): show PDF page breaks and clarify browser checks in CSS demos
- `6f008436` fix(layout): mask-border cascade and group paint, border-boundary replacement, gradient fill-image text
- `17b3133d` fix(layout): hanging alignment, column-rule visibility occupancy, box-snap and mask demo parity
- `d52cae0f` fix(layout): grid rule occupancy gates, per-line decoration fills, demo parity for rows 518/614/618
- `b3daa0bb` fix(layout): crop clipped background images, inset clipped borders, and regenerate 50 property PNGs

Files: `testdata/properties/` (149 files), `scripts/property-pdf-previews.py`, `testdata/properties/README.md`.

### Blinkless bridge migration (470d7356 ... 97b1bb54)

- `470d7356` refactor(imageout): remove legacy internal/layout duplication and add Blinkless unification plan
- `370ba45e` feat(layout): add ResultFromBlinkless bridge feeding Blinkless Display into PDF PaintContext
- `889c2bb0` feat(convert): switch PDF body layout to Blinkless via ResultFromBlinkless
- `5059d09f` feat(convert,layout): switch HF/TOC layout to Blinkless and wire backdrop-filter and SoftMask in bridge
- `e23cb5e6` feat(layout,convert): pass InkDescent and pagination styles through Blinkless bridge; 63/63 golden green
- `7a4a8f0f` fix(layout,convert): restore outlines, TOC links, fonts, PDF/UA TH, masks, sticky on the Blinkless bridge
- `dd64ebb5` fix: bridge and test updates across SVG, text, and CSS box themes
- `0e41215f` fix: quiet smart-shrink logging, fetch cache, and spec-backed convert test updates
- `f6d19e01` fix: restore thead repeat and HF heights on blinkless bridge, refresh fixtures, clear lint gate
- `b6d92f94` refactor(convert,public): remove legacy independent-blocks fallback and unify public wrappers on Blinkless
- `e3a73cfa` refactor(convert,layout): switch PDF metadata, @page rules, and outline headings to Blinkless
- `87306fe4` chore(go.mod): remove local replaces and pin pushed blinkless and skialess commits
- `c15f2fb3` refactor(prepare,layout,imageout): remove dead local html/css prep code and alias Blinkless DisplayOp
- `97b1bb54` refactor: extract pdfpaint and pdfdom, delete legacy html, css, and layout packages

Net effect: `internal/layout` loses 387 files, `internal/css` 35 and `internal/html` 5. New small packages `internal/pdfpaint` (48 files) and `internal/pdfdom` (3 files) keep only the PDF painting and DOM helpers that Blinkless output still needs. `internal/convert` takes the `ResultFromBlinkless` path.

### Pin and fixture 56 samples (2fa2cc13)

- `2fa2cc13` chore(deps): pin blinkless e3130fa and regenerate fixture 56 samples
- `7f04a8a6` fix(ci): install a CJK font, race the packages that exist, pin blinkless b7afd3d
- `7c979792` chore(deps): pin blinkless 778ccf6
- `b3c9b735` chore(deps): pin blinkless a1d6279
- `a444dfac` chore(deps): pin blinkless v0.2.0 and skialess v0.1.0
- `go.mod` pins blinkless `v0.2.0` and skialess `v0.1.0` (tags cut after the sibling PRs merged).
- The new blinkless brings the box-decoration-break slice (wrapped code spans' continuation lines now start at the margin, a 2.65pt shift), plus clip-path, overflow, shadow and rule fixes.
- Regenerated 5 PDFs with the same commands as `make samples`: `output/fixture-56-architecture-diagram.pdf` and the copies under `output/pdf-1.7`, `pdf-1.7-compliance`, `pdf-2.0`, `pdf-2.0-compliance`. All 92 page-op mismatches were x or width shifts of fills, strokes and text. No content changed.
- `documentation/compatibility-matrix.md`: the box-decoration-break row said "no visual effect" and "clone downgraded". That described the deleted local engine, so it is corrected.
- Not regenerated: `output/python` and `output/validated` fixture 56 PDFs (other generators, no test reads them) and `documentation/blinkless-matrix.md` (generated copy that `scripts/blinkless-pdf.py` pins to an older blinkless commit).

---

### CI fixes after the first push

- The `test + lint` job failed in `TestPrintLineBreakTiersTail`. The test lays out kana, the CI runner has no CJK font, so every glyph was missing and the line never wrapped. The `test` and `race` jobs now install `fonts-droid-fallback` (`.github/workflows/ci.yml`), the face the golden and Type0 tests already read from `/usr/share/fonts/truetype/droid`.
- The `race` job failed at setup: `RACE_PKGS` in the `Makefile` listed `./internal/layout`, which this PR deletes. It now lists `./internal/pdfpaint`. `AGENTS.md` names the same hot packages, so it is updated too.
- Pin moved from `e3130fa` to blinkless `778ccf6`, which adds the hover paint-order fix and the text allocation fix (both are in the blinkless PR). Commits: `7f04a8a6` (CI fixes and the intermediate pin), `7c979792` (final pin).

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not measured in this PR. |
| **Memory** | Not measured in this PR. |
| **Behavior / correctness** | PDF layout now comes only from Blinkless. Small x/width shifts in some output (see fixture 56). |
| **API / CLI** | Public wrappers unchanged; the legacy independent-blocks fallback is removed. |
| **Dependencies** | blinkless and skialess pins moved. No new direct modules. |
| **Binary size / build time** | Smaller source tree (151k lines deleted). Binary size not measured. |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Packages `internal/html`, `internal/css`, old `internal/layout` deleted | Internal only. Nothing outside the repo can import them. |

`CHANGELOG.md` and `VERSION` are not touched by this PR. Add a CHANGELOG entry at release time.

---

## Merge order

1. blinkless PR first, then skialess PR, then ownframe PR and this PR (see sibling PRs for blinkless, skialess, ownframe).
2. `go.mod` pins blinkless and skialess by pseudo-version of commits on their `chore/fixes` branches. Maintainer: please use MERGE COMMITS (not squash) on those PRs. A squash makes the pinned commits unreachable from their default branch, so this PR would need a re-pin after they merge.

---

## Test plan

After the pin (all seen passing in this tree after regenerating fixtures):

- [x] `make test TEST_P=2` exit 0
- [x] `make golden` exit 0
- [x] `make claim-scan` clean
- [x] `make lint` exit 0 (includes size-check and frontend lint)
- [x] CI on `7c979792`: test + lint, race (hot packages), static build, c-shared build, python binding suite, frontend production build and the WASM adapter test all pass
- [ ] `make run` wall time: not run
- [ ] `make reference-metrics`: not run (detector surface unchanged)

### Commands

```sh
make test TEST_P=2
make golden
make claim-scan
make lint
```

---

## Related issues

- Relates to #49 (earlier PR from the same branch name, already merged)
- Sibling PRs: blinkless, skialess, ownframe

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`enhancement`)
- [x] Related issues filled
- [x] Body committed under `plans/PR/pr-chore-fixes-blinkless-unification.md`

---

## Follow-ups (out of scope)

- Re-pin blinkless and skialess to their default branches if the sibling PRs are squash-merged.
- Regenerate `documentation/blinkless-matrix.md` and the `output/python`, `output/validated` fixture 56 PDFs.

---

## Diff stat by extension

Generated with `bash scripts/pr-diff-stat.sh origin/master`.

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 646 | 8131 | 151303 |
| `.html` | 48 | 504 | 467 |
| `.md` | 9 | 310 | 55 |
| `.mod` | 1 | 2 | 2 |
| `.pdf` | 127 | Binary | Binary |
| `.png` | 54 | Binary | Binary |
| `.py` | 2 | 106 | 1 |
| `.sum` | 1 | 10 | 4 |
| `.txt` | 1 | 0 | 8 |
| No extension | 1 | 5 | 8 |
| **Total** | **890** | **9068** | **151848** |

## Sibling PRs

Merge in this order, with merge commits (not squash):

1. blinkless: https://github.com/chinmay-sawant/blinkless/pull/76
2. skialess: https://github.com/chinmay-sawant/skialess/pull/1
3. ownframe: https://github.com/chinmay-sawant/ownframe/pull/161
4. gowkhtmltopdf: https://github.com/chinmay-sawant/gowkhtmltopdf/pull/96 (this PR)

🤖 Generated with [Claude Code](https://claude.com/claude-code)
