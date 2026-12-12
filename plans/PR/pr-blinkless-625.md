## Summary

- Completes the Blinkless static-PDF program: all 625 PDF-eligible CSS properties now have a proven HTML-to-PDF effect, verified batch by batch with control-versus-changed PDF checks (625 verified, 0 partial, 0 open in the phase ledgers).
- The last pre-PR commit also clears every pre-existing test failure found while running the full gate, and regenerates fifteen output fixture samples whose committed renders predated the batch work.

## Motivation / context

- Plans: `plans/0.2.7/96-canonical-blinkless.md` plus phase ledgers `plans/0.2.7/blinkless/97-properties.md` to `102-properties.md`. Batch sections in the phase 96 file record per-batch results, counts, and deferred items.
- Issues: see **Related issues**

## Changes

### Cascade, boxes and layout (phase 97)

- Winner-selection integrity: bogus later declarations no longer erase earlier valid values (per-family cascade gates delegating to existing parsers), shorthand expansion for gap, flex, place-*, text-box, size shorthands, and the two-word inheritable declared mask (entries 64-70 previously had dead suppression bits).
- Absolute boxes resolve against the padding box per spec; position, containment, container queries, tables, field-sizing, zoom, inline relative, and the `all` family including exact `revert-layer` rollback through bounded loser retention.
- Sizing: min/max/block/inline sizes, aspect-ratio, intrinsic sizing including min-intrinsic compression on both axes plus grid min-content tracks.

### Text, fonts and inline layout (phase 98)

- Shaped advances now reach measure and PDF placement (TJ adjustments and a source-form fallback for unmapped glyphs), carrying font-variant east-asian, ligatures, and numeric clusters into the writer.
- Baselines, line padding, text spacing trim (both sides), hanging punctuation including force-end packing, balanced/pretty/avoid-short-last-line wrapping, bounded line-break tiers, stepped text-overflow fade, baseline-shift HTML painting, and the `-webkit-text-stroke` family through native render mode 2 with cascade-time shorthand expansion.
- Text rendering fills shaping discretion space (optimizeLegibility forces kern/ligatures, optimizeSpeed disables them, explicit font settings still win).

### Paged flow and document structure (phase 99)

- Named pages, page groups, bookmarks/TOC interplay, link parameters, string-set, footnote collector with a per-page footnote area and separator (body content shifts by the reserved height, block-policy groups travel whole), and reading-order structure sorting (normal, source-order, flex-visual, flex-flow, grid-rows/columns/order).

### Page paint and image composition (phase 100)

- Background shorthand/position parsing, border-image tiling (percent, round/space), real border-image repeat, shadows and compositing, object-fit cropping, `/Interpolate` emission, backdrop-filter backdrop raster (blur and saturate with pixel proof), and true `background-attachment: fixed` page-box semantics.

### Inline SVG, clipping and masks (phase 101)

- Stroke tail completed: align/alignment, dash-corner/dashcorner, dash-justify/dashadjust (aliases of one fit), stroke-image tiling with origin/position/repeat/size, stylesheet geometry and marker cases.
- Fill-image tiling past plain rects, point-light falloff, color-interpolation provenance (undeclared default now linear), `clip-path:url(#id)` resolution for SVG shapes and HTML elements, bounded SVG text outlining with stroke-break/fill-break fragment remapping, mask placement (size/position/repeat/origin/clip) with webkit aliases sharing fields, and the SVG `<mask>` element rasterizer for mask-type.

### Advanced layout and draft features (phase 102)

- All 33 corner spellings by per-name geometric proof, border-shape outline replacement, border-boundary parent runs, column/row/generic rule insets through a shared grid paint entry, `@position-try` store with dashed-ident resolution, anchor-visible true page assignment at the pagination seam, preserve-3d transform composition, the three webkit 3D aliases (with a cascade alias-mapping fix), and the flow/wrap wiring set (continue clamp, named flows, region fragments, masonry tolerance, wrap breaks, exclusions).
- Draft honesty preserved where it belongs: block-step stepping implements the css-rhythm self-box model past upstream storage-only status, while `box-snap` (line-grid model), `copy-into` (op cloning into named regions), math layout subset, and iframe opted-in sizing also landed past upstream. Four rows were the last partials and closed in the final batch.
- Showcase tooling: `scripts/gen-partials-html.py` generates per-phase partial HTML cards; rendered PNGs under `testdata/partials/` drove the last three batches and are removed now that the ledger is complete. The generator stays for reuse.

### Pre-PR gate fixes

- Gap shorthand no longer splits `calc()` values on whitespace; the break-before/after gate accepts `auto` and `avoid-column` (both were dropping valid declarations and shifting fixture 56 by a full page).
- Hyphenate-character accepts bare single-rune tokens; border-image shorthand source validation accepts the parser-extracted target; spaced functional border colors (`hsl(160, 68%, 36%)`) tokenize paren-aware in the cascade gate.
- Font-width/stretch percentages now scale painted run widths in measure builders; the named-flow planner cycle check no longer counts a completed final step as a cycle.
- Fifteen `output/fixture-*.pdf` samples regenerated through the same per-fixture CLI flags as `make samples` (plus fixture-57 PNGs), with pins updated in the fixture tests. Each delta was classified against committed samples first: intended batch mechanisms (line padding, gap behavior, object-fit crop, footnote reservation, fixed-background anchoring, stacking stamps, border seal) versus the bugs above. Golden fixture 56 envelope corrected 21 to 20 pages on the now-correct two-value gap behavior, with the justification recorded at the envelope entry.

## Impact

| Area | Impact |
|------|--------|
| **Performance** | No benchmark comparison run in this program. Pipeline structure is unchanged (one local layout pass, paint, PDF write); new work is mostly gate checks, one mask canvas capped at 512px per side, and per-page fixed-background template expansion. Phase 103 gate in the phase 96 file still records the before/after benchmark protocol. |
| **Memory** | Bounded additions: mask placement canvas capped 512px per side, point-light falloff grid capped 256 cells, text outline subset per text element. No unbounded allocations introduced; oversized mask handling terminates (pinned by existing tests). |
| **Behavior / correctness** | Output visuals change across many fixtures (samples regenerated). Notable deliberate changes: absolute boxes use the padding box; `background-attachment:fixed` is now page-anchored and repeats per fragment page (reverses the earlier paints-as-scroll decision); footnote areas reserve page-bottom space and shift body content; border-shape replaces fill and border along the shaped outline; undeclared `color-interpolation-filters` now defaults to linear through the PDF serializer. |
| **API / CLI** | No new CLI flags. Library surface unchanged. The pinned Blinkless module from phase 96 is now a go.mod dependency used by tests and inventory scripts; no replace directive. The Brotli direct/indirect designation question from phase 96.1 remains open and untouched here. |
| **Dependencies** | `github.com/chinmay-sawant/blinkless` pinned in go.mod (see go.mod/go.sum diff). Direct-dependency allowlist test still governs: Blinkless is consumed as the upstream catalog/engine reference, not linked into the shipped binaries' layout path. |
| **Binary size / build time** | Not measured in this program; no CGO, no new runtime dependencies in the shipped binaries. `make build` produces both stamped binaries from VERSION as before. |

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Visual output changes across fixtures (gap application, padding-box absolutes, footnote reservation, fixed backgrounds, border-shape fill replacement, spacing trims) | Review regenerated `output/` samples in this diff. Golden corpus passes with the fixture-56 envelope at 20 pages. |
| Golden fixture 56 envelope 21 -> 20 pages | Recorded at the envelope entry in `internal/convert/golden_test.go` with the gap-behavior justification. |
| `background-attachment:fixed` semantics | Now page-box anchored per CSS paginated behavior. Documents relying on the old paints-as-scroll rendering will see the layer re-anchor per page. |
| `color-interpolation-filters` undeclared default through PDF | Now linear (upstream parity) instead of the previously baked sRGB initial. |

## Test plan

- [x] `make test` — passes (exit 0, 29 packages ok). Run after the pre-PR fix commit; the only skips are long-standing conditional ones.
- [x] `make golden` — passes through the convert suite envelope for fixture 56 at 20 pages; the full golden corpus is part of `make test` above.
- [x] `make claim-scan` — clean.
- [x] `make size-check` — clean (6 allowlisted over-limit files; counts updated for layout.go, style_cascade.go, inline_paint.go, flex.go during this program).
- [x] `make build` — both binaries build with the VERSION stamp.
- [ ] `make lint` — **not run successfully in the author environment**: the locally installed golangci-lint is v2.15.0 and rejects the repo v1 config, and a locally built pinned v1.64.8 reports go1.23 against the go1.26.12 target at config load. Master CI is green with the same pinned install, so CI is the arbiter here. `go vet` on all touched packages shows only pre-existing unkeyed-field warnings in untouched test files; `gofmt` is clean on every touched file.
- [ ] `make test-race`, visual GS corpus, and benchmark comparison — phase 103 items, not run in this program.
- [x] Per-property PDF proof: every one of the 625 rows carries a control-versus-changed PDF case (text positions, page operations, content-stream operators, or pixel probes) recorded in the phase ledgers.

### Commands

```sh
make test
make golden
make claim-scan
make size-check
go vet ./internal/layout ./internal/convert ./internal/css ./internal/svg ./internal/pdf ./internal/imageout
```

## Screenshots / sample output

```
make test exit=0 (29 packages ok)
make golden: fixture-56 envelope 20/20 pass; all other fixtures pass
showcase: testdata/partials generated cards drove batches 6-8; final render
showed the negative z-index box restored behind its sibling after the fix
```

Regenerated samples: `output/fixture-22`, `35`, `40`, `43`, `47`, `50`, `56`, `57`, `58`, `59`, `60`, `61`, `62`, `63`, `64` PDFs (plus the two fixture-57 PNGs the samples target produces).

## Related issues

- None open. Work is tracked in `plans/0.2.7/` (phase 96 canonical ledger plus phase 97-102 checklists, all rows closed except phase 103 final-verification items).

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (enhancement, documentation)
- [x] Related issues filled with real ticket IDs (none open; plans linked instead)
- [x] Filled body committed under `plans/PR/pr-blinkless-625.md`

## Follow-ups (out of scope)

- Phase 103 final verification: race run, pinned-GS visual corpus, benchmark comparison against the phase 96.1 baseline, matrix regeneration.
- Brotli dependency designation decision from phase 96.1 (`go mod tidy -diff` proposal still open).
- Lint toolchain: pinned golangci-lint v1.64.8 versus current Go versions (local v2 binary cannot read the v1 config; consider a config migration or version bump as its own change).
- `flex.go` crossed the 2,000-line soft limit during this program (recorded at 2,002); split when next touched.
- Fill tile length conversion still handles px/pt only on the fill side (stroke side converts the full unit table since batch 5).
- Inline-block vertical margins are dropped by the line box model (pre-existing simplification found while classifying fixture 60).

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] Public API / CLI changes documented
- [ ] New rules have fixture coverage when applicable
- [ ] PR has assignee and labels
- [ ] Related issues use correct Closes/Relates keywords
- [ ] No secrets or generated artifacts committed
- [ ] Diff-stat-by-extension table pasted at the bottom

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 299 | 91083 | 1166 |
| `.html` | 5 | 47 | 7 |
| `.json` | 2 | 27 | 27 |
| `.md` | 21 | 4601 | 79 |
| `.mod` | 1 | 15 | 15 |
| `.pdf` | 16 | Binary | Binary |
| `.png` | 2 | Binary | Binary |
| `.py` | 2 | 956 | 0 |
| `.sum` | 1 | 36 | 33 |
| `.txt` | 1 | 6 | 1 |
| No extension | 1 | 2 | 1 |
| **Total** | **350** | **96624** | **1329** |
