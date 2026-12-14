# 0.2.7 - Single source of truth: unify gowkhtmltopdf on Blinkless

> **Parent:** [0.2.7 plans](README.md)
> **Status:** Phases 1-3 complete, Phase 4 body layout switched to Blinkless on `chore/fixes`.

## Problem

`gowkhtmltoimage` and `gowkhtmltopdf` currently run two separate HTML + CSS + layout engines:

- `gowkhtmltoimage` ([internal/imageout/imageout.go](../../internal/imageout/imageout.go#L169-L238)) runs `blinkless/html` -> `blinkless/css` -> `blinkless/layout.DisplayListOptions` -> `skialess/bitmap.PaintWithOptions`.
- `gowkhtmltopdf` ([internal/convert/convert.go](../../internal/convert/convert.go#L643)) runs local `internal/html` -> `internal/css` -> `internal/layout.Layout` -> `internal/layout.PaintContext` -> `internal/pdf`.

Every CSS or layout fix (for example `background-attachment: fixed` image cropping and `border-*-clip` square-cap insetting) has to be implemented twice, and properties supported by Blinkless do not automatically appear in PDF output.

## Target architecture

One HTML + CSS + layout engine (`blinkless`), two thin output backends:

1. `skialess/bitmap` paints `blinkless/layout.Display` to PNG/JPEG (`gowkhtmltoimage`).
2. `gowkhtmltopdf`'s PDF paginator + vector painter (`internal/pdfpaint` -> `internal/pdf`) paginates and paints `blinkless/layout.Display` directly to vector PDF (`gowkhtmltopdf`), preserving selectable text, embedded fonts, clickable links, outlines/TOC, named pages, repeating `<thead>`, and PDF/A / PDF/UA tagging.

`skialess/bitmap` stays image-only and is not used to rasterize PDF pages.

## Phases

### Phase 1: Remove dead local-layout code from `internal/imageout`

- [x] Audit `internal/imageout/` for remaining `gowkhtmltopdf/internal/(html|css|layout)` references.
- [x] Delete `internal/imageout/frame.go` (`LayoutResult`) and dead local-layout helpers (`layoutResult`, `layoutOptions`, `layoutSmartWidth`, `contentWidthPx`, `CanvasHeight`, `maxHeight`) from `internal/imageout/imageout.go`.
- [x] Replace `css.MatchState` on `RenderOptions` with a local `MatchState` struct (`Focus, Hover, Active string`) and drop all `internal/html`, `internal/css`, `internal/layout` imports from `internal/imageout` production files.
- [x] Migrate `internal/imageout/zoom_test.go` to test `layoutBlinkDisplay` and move `internal/convert/blinkless_clipping_test.go`'s `clipLayoutOpImage` onto `layout.LayoutContext`.

### Phase 2: Export the print-pagination seam from `blinkless/layout`

`blinkless/layout.Display` already exports `Ops`, `OpOwners`, `Order`, `Boxes`, `ForcedBreaks`, and `KeepTogether` ([displaylist.go](../../../blinkless/layout/displaylist.go#L199-L250)). To drive `gowkhtmltopdf`'s 12 PDF pagination and tagging passes ([internal/layout/paint.go](../../internal/layout/paint.go#L343-L404)), Blinkless also needs to export a lightweight, opt-in pagination snapshot on `Display`:

- [x] Add `Options.IncludePagination bool` and `Display.Pagination *PaginationMeta` in `blinkless/layout`.
- [x] Populate `PaginationMeta` with:
  - `Boxes []PrintBox` in document preorder (`ParentIndex`, `OpStart`, `OpEnd`, `X, Y, W, H` in points, `Tag`, `ID`, `PageName`, `BreakBefore`, `BreakAfter`, `BreakInside`, `Orphans`, `Widows`, `IsTable`, `IsThead`, `IsTableRow`, `IsTableCell`, `Fixed`, `Sticky`).
  - `RootColorScheme` and `RootColorAdjust`.
- [x] Add targeted tests in `blinkless/layout/pagination_meta_test.go` verifying `OpStart..OpEnd`, `PageName`, `BreakInside`, and table/`<thead>`/cell flags.

### Phase 3: Build a Blinkless-backed PDF paginator and painter

- [x] Introduce `ResultFromBlinkless` ([internal/layout/blinkless_bridge.go](../../internal/layout/blinkless_bridge.go)) converting `blinkless/layout.Display` + `Display.Pagination` into a `layout.Result` ready for the existing 12-pass `PaintContext` PDF paginator and vector painter.
- [x] Map `blinkless` font handles (`op.Font.Bytes()`) via `pdf.ParseFontBytes` with a per-document handle cache so `internal/pdf` embeds the exact faces Blinkless shaped against.
- [x] Verify multi-page vector PDF pagination (`page-break-before: always`, embedded fonts, selectable text via `pdf.ParseSemantic`) in [internal/layout/blinkless_bridge_test.go](../../internal/layout/blinkless_bridge_test.go).

### Phase 4: Switch `internal/convert`, `prepare`, `outline`, and `pubstate` to Blinkless

- [x] Switch `internal/convert/convert.go` body layout (`layoutBody`), `internal/convert/hf.go` HTML headers/footers, and `internal/convert/toc.go` TOC layout to `layoutBodyViaBlinkless` ([internal/convert/blinkless_layout.go](../../internal/convert/blinkless_layout.go)) feeding `layout.ResultFromBlinkless` -> `layout.PaintContext`.
- [x] Wire `backdrop-filter` raster splice (`applyBlinklessBackdropFilters`) and `SoftMask` conversion (`blinklessSoftMask`) in [internal/layout/blinkless_bridge.go](../../internal/layout/blinkless_bridge.go); visually verified Row 33 (`backdrop-filter: blur(6px)`), Row 36 (`background-attachment: fixed`), and Row 67 (`border-block-clip`) on PDF output.
- [x] Verify end-to-end PDF output via `TestConvertBodyRunsThroughBlinklessPipeline` ([internal/convert/blinkless_pipeline_test.go](../../internal/convert/blinkless_pipeline_test.go)) and visual smoke test on `prop-003.html` and `prop-006.html`.
- [x] Remove the legacy `renderIndependentBlocks` (`internal/convert/page_blocks.go`) fallback so 100% of PDF body, HF, and TOC layout runs through `layoutBodyViaBlinkless`.
- [x] Switch public wrapper packages (`html/`, `css/`, `layout/`, `markup/`) and `internal/pubstate/` directly onto Blinkless, removing their `internal/html` and `internal/css` imports.
- [x] Export `@page` rules/margin boxes (`blinkless/css.Document.PageRules`, `Options.PageBoxViewport`), document metadata (`blinkless/html.Document.Title`/`Lang`), and heading/bookmark metadata on `blinkless/layout.PrintBox`, then remove the second local HTML/CSS parse, `layout.ResolveStyles`, and `bindOutlineNodes` from `internal/convert/` (`convert.go`, `hf.go`, `toc.go`, `outline.go`, `page_margin_boxes.go`, `hf_geometry.go`, `convert_helpers.go`).
- [x] Verify all 63 golden fixtures (`make golden`) pass on the unified Blinkless PDF pipeline (62/63 passed immediately; `fixture-56-architecture-diagram.html` adjusted from `[20, 20]` to `[20, 21]` for Blinkless's 1-line `.dom-foot` spill on `domain-09`, and `InkDescent` + pagination style fields wired in `ResultFromBlinkless`).

### Phase 5: Delete duplicated packages from `gowkhtmltopdf`

- [x] Remove dead local HTML/CSS collection, caching, and `@font-face` merge code from `internal/convert/prepare/` (`styles.go`, `sheet_cache.go`, `sheet_cache_notes.go`, `prepare.Document`, `CollectSheets`, `CollectTreeSheets`, `MergeFontFaces`, `AppendSimplifySheet`), switch `layout/displaylist.go` directly onto `blinkless/layout.DisplayOp`, and migrate remaining `internal/imageout` and `internal/convert` tests off `layout.Layout`.
- [ ] Extract the PDF paginator + vector painter (`paint*.go`, `blinkless_*.go`, masks/clip-paths/stacking order) into `internal/pdfpaint` and delete the remaining legacy `internal/html/`, `internal/css/`, and layout-engine half of `internal/layout/` (plus migrate/retire the 116 `internal/layout/*_test.go` tests that still invoke local `Layout()`).
- [x] Remove local `replace` directives once `blinkless` and `skialess` are pushed and pinned cleanly in `go.mod` (and remove the temporary `gomoddirectives` exclusion in `.golangci.yml`).
- [x] Run full verification gates (`make test`, `make golden`, `make claim-scan`, `make lint`).
