## v0.3.0

Eighth public release of **gowkhtmltopdf**: a **pure-Go**, **no-cgo**, **no Qt/WebKit**, **no browser** HTML template engine that turns structured HTML and templates into multi-page PDFs and images.

**v0.2.6** shipped the 354-property print CSS catalog and the browser WASM adapter. **v0.3.0** unifies the entire layout and rasterization pipeline onto **Blinkless** (`github.com/chinmay-sawant/blinkless v0.2.0`) and **Skialess** (`github.com/chinmay-sawant/skialess v0.1.0`), deleting the duplicated local `internal/html`, `internal/css`, and `internal/layout` packages (~151k lines removed) and replacing them with small PDF-specific packages (`internal/pdfpaint`, `internal/pdfdom`). It expands verified static-PDF CSS coverage to **625 eligible properties**, exposes public `html`, `css`, and `layout` packages with retained display-list export, adds modern CSS colors/math/at-rules/fonts/relayout, fixes Windows local file loading, and adds structural and pixel-level fixture regression checks.

Default output is still **unclaimed PDF 1.4**. `--pdf-version` / `Document.PDFVersion` is a version header, **not** a conformance claim. The claim is `--pdf-profile` / `Document.PDFProfile`. The Python and C ABI surfaces keep their v1 contract.

- **License:** [MIT](https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/LICENSE) - Copyright (c) 2026 Chinmay Sawant
- **Version source:** [`VERSION`](https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/VERSION) (`0.3.0`)
- **Site:** https://chinmay-sawant.github.io/gowkhtmltopdf/
- **Live demo:** https://chinmay-sawant.github.io/gowkhtmltopdf/#/live-demo
- **Compare:** https://github.com/chinmay-sawant/gowkhtmltopdf/compare/v0.2.6...v0.3.0
- **PRs:** [#74](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/74), [#76](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/76), [#77](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/77), [#78](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/78), [#79](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/79), [#81](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/81), [#83](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/83), [#84](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/84), [#85](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/85), [#87](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/87), [#89](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/89), [#90](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/90), [#91](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/91), [#92](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/92), [#93](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/93), [#94](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/94), [#95](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/95), [#96](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/96)

---

### Highlights

| Area | What ships in v0.3.0 |
|------|----------------------|
| **Blinkless + Skialess unification** | PDF layout, image output, and `screen.Render` now share one layout engine (`blinkless v0.2.0`) and one bitmap rasterizer (`skialess v0.1.0`). Local `internal/html`, `internal/css`, `internal/layout`, and the duplicated CPU rasterizer are removed (~151k lines out); `internal/pdfpaint` and `internal/pdfdom` remain for PDF painting and DOM helpers. |
| **625-property static-PDF coverage** | All 625 PDF-eligible CSS properties carry control-versus-changed PDF proof (625 verified, 0 partial, 0 open in the phase ledgers), backed by 50 regenerated property demo PDFs and PNGs under `testdata/properties/`. |
| **Modern CSS and Chrome flex** | Modern color functions, CSS math and units, `@supports` / `@layer` / `@property`, font loading, conic gradients, `clip-path`, control UA faces, host state selectors (`:focus`, `:hover`, `:active`, `:checked`), incremental relayout, next-72 CSS properties, and Chrome flex interaction cases 1-40. |
| **Public engine packages + display list** | New top-level `html`, `css`, and `layout` packages let Go callers parse, cascade, and lay out HTML without writing a PDF. `layout.DisplayList` exports the retained vector display list and `Font.Bytes()` so callers can replay placement on their own canvas. |
| **Windows local file loading** | Fixes [#88](https://github.com/chinmay-sawant/gowkhtmltopdf/issues/88): Windows drive paths now encode as `file:///C:/...` instead of malformed `file://C:/...` URLs that triggered `blocked file access`. |
| **Fixture regression suite** | Adds PDF operation checks (`internal/pdf/page_ops.go`, `internal/convert/fixturetests/`) and a 65-PDF pixel-level visual regression suite pinned to Ghostscript 10.08.0 (`output/validated/`). |

PDF 1.7 / 2.0 and the PDF/A + PDF/UA profiles from earlier releases are unchanged.

---

### Install / build

Cross-platform Go binaries are attached to this release (`gowkhtmltopdf` and `gowkhtmltoimage` for linux / windows / darwin on amd64 and arm64), plus `SHA256SUMS` and the four WASM artifacts.

Install the CLIs with Go 1.26+:

```sh
go install github.com/chinmay-sawant/gowkhtmltopdf/cmd/gowkhtmltopdf@v0.3.0
go install github.com/chinmay-sawant/gowkhtmltopdf/cmd/gowkhtmltoimage@v0.3.0
gowkhtmltopdf --version
```

Library pin:

```sh
go get github.com/chinmay-sawant/gowkhtmltopdf@v0.3.0
```

Python (in-process; wheels are published from this tag):

```sh
pip install gowkhtmltopdf
```

```python
from gowkhtmltopdf import PDFOptions, convert_html_to_pdf

pdf_bytes = convert_html_to_pdf(
    b"<html><body><h1>Invoice #42</h1></body></html>",
    options=PDFOptions(page_size="A4"),
)
```

Default Go builds stay `CGO_ENABLED=0`. The shared library and Python wheels rebuild with `CGO_ENABLED=1 make c-shared` and a C toolchain.

---

### What landed in v0.3.0

#### 1. Blinkless layout unification and Skialess rasterization (PRs [#92](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/92), [#93](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/93), [#94](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/94), [#95](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/95), [#96](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/96))

- Unified PDF body, header/footer, TOC, `@page` rules, outline headings, and PDF metadata layout onto `github.com/chinmay-sawant/blinkless` (`v0.2.0`) through `ResultFromBlinkless`.
- Unified `screen.Render`, `imageout.RunRequest`, and `layout.Lay` onto `blinkless` and `github.com/chinmay-sawant/skialess` (`v0.1.0`), sharing backdrop filters, masking, and bitmap rasterization and removing the duplicated CPU rasterizer in `internal/imageout`.
- Deleted the old local `internal/html` (5 files), `internal/css` (35 files), and `internal/layout` (387 files) packages, leaving `internal/pdfpaint` (48 files) and `internal/pdfdom` (3 files) for PDF-specific painting and DOM helpers.
- Removed the legacy independent-blocks fallback in `internal/convert` and unified public wrappers on Blinkless.
- Restored `thead` repetition, header/footer heights, outlines, TOC links, PDF/UA `TH` structure, masks, `backdrop-filter`, `SoftMask`, sticky bands, and `InkDescent` across the bridge; 63/63 golden fixtures pass.

#### 2. 625-property static-PDF CSS coverage and demo validation (PRs [#76](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/76), [#90](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/90), [#91](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/91), [#96](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/96))

- Shipped the next-72 CSS batch and Chrome Flexbox interaction cases 1-40 with allocation reductions in PDF and layout hot paths (PR [#76](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/76)).
- Completed the 625-property static-PDF program (PR [#90](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/90)):
  - Cascade and boxes: winner-selection integrity so invalid later declarations do not erase valid earlier values, shorthand expansion for `gap`, `flex`, `place-*`, `text-box`, and size shorthands, padding-box absolute positioning, container queries, `all` with `revert-layer` rollback, and min-intrinsic sizing.
  - Text and typography: shaped glyph advances (`TJ` adjustments) in measure and PDF placement, `text-spacing-trim`, `hanging-punctuation`, balanced/pretty wrapping, bounded `line-break` tiers, stepped `text-overflow` fade, `baseline-shift`, and `-webkit-text-stroke` via native PDF render mode 2.
  - Paged flow: named pages, page groups, bookmarks/TOC interplay, `string-set`, per-page footnote areas with separator and reserved height, and `reading-order` structure sorting.
  - Paint, SVG, and masks: `border-image` tiling and repeat, `object-fit` cropping, `/Interpolate`, `backdrop-filter` blur/saturate, page-anchored `background-attachment: fixed`, SVG stroke/fill tiling, `clip-path: url(#id)`, SVG `<mask>` rasterization, `border-shape`, `border-boundary`, `@position-try`, and named flows/exclusions.
- Audited all 50 property demo sheets under `testdata/properties/` (PRs [#91](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/91), [#96](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/96)):
  - Wrapped lines drop the leading collapsible space (preserving `white-space: pre`, `pre-wrap`, and `break-spaces`), and clamp ellipses attach to the last word.
  - `winAnsiFold` no longer folds U+2026 into `.`, keeping the real ellipsis glyph on the Type0 path.
  - Fixed clipped background image cropping, clipped border insets, mask-border cascade/group paint, grid/column rule occupancy gates, per-line decoration fills, and final-line hyphenation; regenerated all 50 property demo PDFs and PNGs.

#### 3. Modern CSS, math, at-rules, fonts, and relayout (PRs [#74](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/74), [#83](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/83), [#87](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/87))

- Honored `text-decoration: none` on links (PR [#74](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/74)).
- Resolved root percentage heights against the viewport (PR [#83](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/83)).
- Added modern CSS colors, math functions and units, `@supports`, `@layer`, and `@property` at-rules, font support, conic gradients, `clip-path`, native control UA faces and input text, host state (`:focus`, `:hover`, `:active`, `:checked`), and incremental CSS relayout (PR [#87](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/87)).

#### 4. Public `html`, `css`, `layout` packages and retained display-list export (PRs [#81](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/81), [#84](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/84))

- Exposed top-level `html` (`html.Parse`, `Find`), `css` (`css.Parse`, `css.Apply`, incremental relayout), and `layout` (`layout.Lay`) packages so downstream Go modules can parse, cascade, and lay out HTML without invoking PDF pagination or writing.
- Added `layout.DisplayList` returning a retained vector display list (`Display`, `DisplayOp`, `DisplayGroup`, `DisplayKind`, `DisplayOpNoop`, nil-safe accessors, and `op.Font.Bytes()`), sharing one placement path with `layout.Lay` and skipping the bitmap raster budget.

#### 5. Windows local file access fix (PR [#89](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/89))

- Closes [#88](https://github.com/chinmay-sawant/gowkhtmltopdf/issues/88): `internal/load/file_url.go` now encodes Windows drive paths as `file:///C:/...` with an empty host and strips the leading slash when opening local Windows paths, preventing `blocked file access to "file://C:/..."` when running `gowkhtmltopdf.exe --allow-local-files`.

#### 6. Structural and visual fixture regression suite (PR [#79](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/79))

- Added `internal/pdf/page_ops.go` and `internal/convert/fixturetests/` to assert measured page boxes, text runs, strokes, fills, and image placements across the numbered fixture corpus.
- Made equal-priority Unicode aliases in `Font.reverseCmap()` choose the lowest code point deterministically.
- Added an opt-in 65-PDF pixel regression suite (`GOWKHTMLTOPDF_VISUAL_GS`) pinned to Ghostscript 10.08.0 (`png16m`, 150 DPI, smoothing level 4) with approved references under `output/validated/`, plus `documentation/ghostscript-licensing.md`.

#### 7. Docs, showcase, site, and CI hygiene (PRs [#77](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/77), [#78](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/78), [#85](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/85), [#96](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/96))

- Listed fixtures 57-64 on the site showcase, named the next-72 properties on the site guides, updated `documentation/compatibility-matrix.md` for `box-decoration-break`, and regenerated fixture 56 samples (`output/fixture-56-architecture-diagram.pdf` and the PDF 1.7 / 2.0 compliance copies).
- Cleared linter findings across hot packages, updated CI `RACE_PKGS` from `./internal/layout` to `./internal/pdfpaint`, and installed `fonts-droid-fallback` in CI so kana line-break tests run cleanly.

---

### Behavioral and dependency notes

- **Dependencies:** `go.mod` now directly requires `github.com/chinmay-sawant/blinkless v0.2.0`, `github.com/chinmay-sawant/skialess v0.1.0`, and `github.com/andybalholm/brotli v1.3.0` alongside `github.com/go-text/typesetting v0.3.5` and `github.com/tdewolff/canvas`. Default builds remain pure Go (`CGO_ENABLED=0`).
- **Internal package removal:** `internal/html`, `internal/css`, and `internal/layout` are deleted (internal only; no external module could import them). Public `Document`, `ImageDocument`, `html`, `css`, `layout`, `screen`, and CLI flags are preserved.
- **Intentional output changes:**
  - `background-attachment: fixed` is now page-box anchored and repeats per page instead of painting as scroll.
  - Absolute boxes resolve against the padding box per CSS spec.
  - Footnote areas reserve page-bottom space and shift body content accordingly.
  - Undeclared `color-interpolation-filters` defaults to linear in PDF output.
  - Wrapped lines no longer begin with a stray space, and ellipsis text extracts as U+2026 rather than `.`.
  - `box-decoration-break: slice` shifts wrapped inline continuation lines to the margin (2.65 pt shift seen in fixture 56).

---

### Documentation

| Doc | Link |
|------|------|
| **Site** | https://chinmay-sawant.github.io/gowkhtmltopdf/ |
| **Overview** | https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/documentation/overview.md |
| **Getting started** | https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/documentation/getting-started.md |
| **CLI** | https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/documentation/cli.md |
| **Library API** | https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/documentation/library-api.md |
| **Python** | https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/documentation/python.md |
| **Browser WASM** | https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/documentation/wasm.md |
| **Compatibility matrix** | https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/documentation/compatibility-matrix.md |
| **Benchmarks** | https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/documentation/benchmarks.md |
| **Ghostscript licensing** | https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/documentation/ghostscript-licensing.md |
| **Deferred work** | https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/documentation/deferred.md |
| **Changelog** | https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.0/CHANGELOG.md |

---

### Known limits (honest)

- Not a browser. There is no Chrome, WebKit, or Qt print parity claim, no JavaScript execution, and no cgo on the default build path. URL sources render on a best-effort basis; live-site output is exploratory.
- `background-clip: text`, `-webkit-mask-box-image` masking, and true 3D transforms (`perspective`, `transform-style`) remain unsupported. WOFF2 fonts are rejected with an explicit error; fonts load from TTF, OTF, and WOFF1 under the configured ACL, with no HarfBuzz and no variable-font instancing.
- The browser WASM adapter accepts inline HTML only. Local files, arbitrary remote CSS / images / fonts, and system fonts are disabled, and limits stay at 4 MiB HTML, 32 MiB output, 4096 px per image axis, and 60 seconds. No native-versus-WASM byte-identity claim.
- The C ABI is a one-shot inline-HTML interface with no document handle. `GwkPdfOptions` has no cover, TOC, header/footer, outline, font-path, or system-font fields, so it keeps engine defaults. Python file and URL sources raise `NotImplementedError`.
- Python wheels ship for Linux x86_64 / aarch64 (`manylinux_2_28`), macOS arm64, and Windows x86_64. Intel macOS wheels are not built. Rebuilding the shared library needs `CGO_ENABLED=1` and a C toolchain.
