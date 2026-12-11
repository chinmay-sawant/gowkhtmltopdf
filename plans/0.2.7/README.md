# Plans 0.2.7 - CSS coverage and Blinkless integration

> **Blinkless branch:** `feature/new-blinkless-implementation`
> **Earlier branch:** `feature/027-next-72` (next-100 authored on `docs/027-next-100` then merged)
> **Status:** Next-72 complete. Next-100 planned. Phase 95 has 65 reference PDFs and a corpus comparator. The pinned corpus run and CI job remain open. Phase 94 stays active until all references pass.
> **Baseline:** 354 Implemented / 0 Partial / 464 Unsupported (v0.2.6 catalog)
> **After next-72 honest flips:** 407 Implemented / 0 Partial / 411 Unsupported of 818 (53 of 72 Implemented; 0 Partial; 19 Unsupported by choice)

The [Blinkless comparison](../../documentation/blinkless-pdf.md) uses the
Blinkless module in CSS tests. Its property counts do not change the PDF
baseline above. The PDF renderer still uses the local layout engine.

The [Blinkless implementation plan](96-canonical-blinkless.md) covers 625
eligible names in phases 96 to 103. The two-page pilot passed. Four property checks passed, one is partial
and 620 remain open. Phase 96 still has resource, dependency and catalog work.

## What this folder is

The Blinkless plan builds on two CSS waves and the sample-PDF visual checks.

1. The next 72 print-relevant properties in `next-72-properties.json`, proven by
   `testdata/golden/fixture-64-next-72-props.html`.
2. The next 100 after that, in `next-100-properties.json`. Zero overlap with the
   72. Fixture contract: `next-100-fixture-authoring.md` (fixture-66).
3. Pixel-level comparison of approved reference PDFs and fresh conversions, in
   [validator-test/](validator-test/95-canonical-pixel-regression-tests.md).
   The Go comparator and fixture 01 pilot pass. The corpus test now covers all
   65 body PDFs, and the inventory test rejects missing or extra references
   (`internal/convert/fixturetests/pixel_regression_corpus_test.go:18-96`).
   The pinned corpus run, CI target, and final gates stay open. Phase 94's
   page-operation suite stays in place until all visual references pass, then is retired
   (`validator-test/95-canonical-pixel-regression-tests.md:57-118`).

## Start here

| File | Role |
|------|------|
| [96-canonical-blinkless.md](96-canonical-blinkless.md) | Integration, prioritized property checklists and PDF acceptance gates |
| [87-canonical-0.2.7-next-72.md](87-canonical-0.2.7-next-72.md) | Next-72 parent: batches 87.1-87.8 |
| [88-canonical-0.2.7-next-100.md](88-canonical-0.2.7-next-100.md) | Next-100 parent: batches 88.1-88.9 |
| [89-canonical-0.2.7-selectors-functions-atrules.md](89-canonical-0.2.7-selectors-functions-atrules.md) | Selector, function, and at-rule ledger: batches 89.1-89.8; starts with a recount because those catalog counts are stale |
| [phases/](phases/) | Per-batch atomic checklists (87.1-87.8 and 88.1-88.9) |
| [next-72-properties.json](next-72-properties.json) | 72-property inventory + Chrome BCD labels |
| [next-100-properties.json](next-100-properties.json) | 100-property inventory + Chrome BCD labels |
| [next-72-fixture-authoring.md](next-72-fixture-authoring.md) | Fixture-64 authoring contract |
| [next-100-fixture-authoring.md](next-100-fixture-authoring.md) | Fixture-66 authoring contract |
| [validator-test/](validator-test/95-canonical-pixel-regression-tests.md) | Pixel-level PDF visual regression; 65 references and corpus test are present, pinned comparison and CI remain open |

## Gate policy for phases 87 through 95

Phases 96 through 103 use their own [phase exit checks](96-canonical-blinkless.md#phase-exit-checks).

| When | Allowed | Forbidden |
|------|---------|-----------|
| Mid-batch | `go test ./internal/<pkg> -run '…'` (and sibling package tests) | `make lint`, `make test`, bare `go test ./...` |
| Final batch only (`phase-87.8`, `phase-88.9`, or `validator-test/phase-95.8`) | `make test`, `make golden`, `make visual-golden`, catalog `--check` when CSS arms changed, claim-scan if docs touched | Still no `make lint` (owner runs lint manually after) |

## Soft file-size rule

Do not grow allowlisted files further:

- `internal/layout/layout.go` (2497)
- `internal/layout/style_properties.go` (2015 after gap+multicol extracts)
- `internal/imageout/imageout.go` (2010)

New apply arms go in focused `style_*_props.go` files registered on `styleGroups`.
Split consumers by responsibility (`shape_exclusion.go`, `object_fit.go`, …).

## Honesty

Every Implemented flip needs apply arm + consumer + package test + matrix note, then
mapping last. See `plans/0.2.6/HONESTY-GATES.md`.
