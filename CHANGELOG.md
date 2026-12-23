# Changelog

All notable changes to gowkhtmltopdf are recorded here. This project follows
semantic versioning; `VERSION` holds the current release and is stamped into
binaries at build time (see README "Versioning").

## Unreleased

- Footnotes with `footnote-display: inline` no longer print over the text of their line, and `compact` notes stay on that line when they fit.

- An image or a line of text pushed to the next page takes its box's top padding with it when it opens the box, so a section heading is no longer left alone at the page foot.

### Security

- A `file://` path with `..` after a symlink inside an allowed directory could read a file outside it. The path is now cleaned before it is checked and opened. A missing file under a symlink that leads outside the allowed directories is now reported as access denied, like an existing one.

- **CLI default change: named input files are readable.** A local file (path or `file://` URL) typed as a page, `--cover`, `--header-html` or `--footer-html` argument is now read without `--allow-local-files`, and named symlinks are followed. Files that document references stay blocked, `--url` grants nothing, and `--no-allow-local-files` blocks the named files too. A wrapper that passes untrusted strings in those positions can now render any file its user can read; use `--url` or `--no-allow-local-files`. Library and C ABI defaults are unchanged.

### Added

- WOFF2 fonts with CFF outlines, network WOFF2 `@font-face` sources (this relaxes an earlier security restriction) and `.woff2` files through `--font-path`.
- `writing-mode: sideways-rl` and `sideways-lr`.
- Vertical text: `text-combine-upright` cells squeezed to 1em, ruby beside its base, and `direction: rtl` text without Hebrew or Arabic letters now flow into columns.
- `-` as a page or `--cover` argument reads HTML from stdin in `gowkhtmltopdf` and `gowkhtmltoimage`: once per command, not empty, at most 100 MiB. It has no base URL, so relative references are not loaded. Use `./-` for a file named `-`.
- `<tfoot>` rows repeat at the bottom of every page a table spans (PDF output), as `<thead>` already does at the top. Rows move to the next page to make room. A footer taller than a quarter of the page is not repeated.
- WOFF2 `@font-face` from local files and `data:` URLs (through the updated blinkless engine). Network WOFF2 and `data:` TTF/OTF/WOFF1 stay refused. Refused or undecodable stylesheet and font sources are now reported in the log.
- Vertical text (`writing-mode: vertical-rl` / `vertical-lr`) wraps into columns at the box height (through the updated blinkless engine). Block children still stack downward.
- A text-survival test over the golden corpus (`internal/convert/golden_text_test.go`) and `<tfoot>` text needles for the fixtures that have footers. Known gaps are listed as exemptions in that test.

### Fixed

- **Page foot:** `line-height: normal` comes from the font metrics, as in Chrome, instead of 1.2 times the font size, so line and page counts change. Rows of a table without a `thead` now move whole to the next page, and columns inside a table cell no longer break at page edges.
- Nested lists no longer get blank lines around them, nested bullets are circle then square, and `dl`, `dd` and `dir` are spaced like in Chrome (updated blinkless engine).
- Form controls: a closed `<select>` shows only the selected option and an arrow, `multiple` and `size` show a list box, textarea placeholders paint, and placeholders are grey.
- Page breaks match Chrome at the foot of a page: a line stays when its line box fits (before, baseline plus line height had to fit, about one line less). Orphans and widows now count lines the same way and carry only the lines needed, and a box already moved off its page no longer shifts the text after it again.
- Lines no longer wrap a word early: the space after a word hangs past the edge, as in browsers. Many documents now fit more words per line.
- Text inputs without a set size now have one and show their value, also through `screen.Render` (passwords are masked).
- Vertical text follows `shape-outside`, picks punctuation forms by `lang`, and flows upright Latin down the column (updated blinkless engine).
- Column boxes (through the updated blinkless engine): `max-height` alone adds columns, `column-height` and `column-wrap` rows split paragraphs, and `column-fill: auto` fills the first column in image output and splits a paragraph rather than move it whole.
- Wrapped `<li>` elements keep their list's numbering, `counter(list-item)` matches the marker and `decimal-leading-zero` pads (updated blinkless engine).
- Form controls with no set size now look like Chrome's: text fields and buttons have a real size, sliders, progress and meter bars have tracks, and borders on controls in vertical text stay on the authored side.
- `<ol start>`, `<ol reversed>` and `<li value>` number list items (updated blinkless engine).
- Column boxes with a fixed height, and column boxes in image output, split paragraphs across columns.
- Vertical text flows beside floats and around form controls.
- Vertical text uses the font's `vert` glyph forms for Japanese and Chinese punctuation, in PDF and image output (updated blinkless engine).
- Multi-column content splits between lines across columns and pages, including boxes with images or floats, and inline tags such as `<em>` stay on their line.
- Column rules keep their colour and line style; column borders stay whole; wide list markers no longer touch their text.
- Vertical text flows pseudo content, inline-blocks and images down the column, and draws Chinese, Japanese and Korean characters upright.
- Chinese, Japanese and Korean line breaking follows Chrome (updated blinkless engine).
- Vertical text sits inside its line box, and its overlines break with their words across pages.
- Multi-column text that starts mid-page fills the rest of the page in every column, and the last page is balanced.
- Gradient and image backgrounds paint on tables, row groups, rows and cells, and follow page breaks.
- A bordered box keeps its background to the page foot when a child moves to the next page, and the `body` background colour covers every page.
- Highlights (`<mark>`) paint, including in vertical text; image output draws stroked transparent text hollow.
- More browser-like margins, `colspan` widths, stray table cells, multi-column balancing, layered backgrounds, rounded background clipping and translucent decoration and border colours (updated blinkless engine).
- Transparent and translucent text no longer prints solid, including the black run under gradient text.
- Gradient and image backgrounds now cover boxes whose content pagination pushes to a later page, and a float that already hangs below its parent no longer stretches it when moved.
- Margin fixes from the updated blinkless engine: table margins apply; first-child top margins pass through their parent; empty blocks and blocks before floats collapse as in browsers; negative margins combine as CSS says.
- Backgrounds of boxes without side borders (body, sections) now cover content that pagination pushes further down.
- Text that crosses an `overflow:hidden` edge is cut at the box edge in PDF output instead of painting across the border.
- Links and underlines in vertical text follow their words across a page break and no longer add blank pages.
- Gradient text (`background-clip: text`, `fill-image`) is painted through the glyphs instead of flat black.
- A sticky box with its own overflow no longer shifts down over the content after it.
- Layout fixes from the updated blinkless engine: a last child's bottom margin collapses through its parent, so spacing in many documents changes; text keeps wrapping beside a float to its bottom; gradient stops with spaces inside `rgba()` keep their colour; multi-column boxes with `overflow` keep all columns; the `line-clamp` ellipsis fits its line; percentage widths on `colspan` cells apply; sized empty boxes keep their table row's height; more `::before` and `::after` cases are painted.
- Colours with alpha (`rgba()`, `#rrggbbaa`) applied the alpha twice in PDF and image output, so 50% painted as 25% on backgrounds, borders, shadows and text. Documents that use them now look stronger.
- A very tall table cell could end a few points, or much more, below its bottom border. Its lines are now laid out again after rows move, with slightly closer line spacing where page breaks take up room, and links and underlines move with them.
- A row taller than a page in a table without a header or footer had lines drawn across the page edges.
- A wrapper whose first child had `backdrop-filter` was filtered as a whole, which could leave the first page blank.
- A grid, flex or block box with a gradient or background image that crossed a page edge moved wholly to the next page, which could leave a page nearly empty. The background now splits at the page edge like a background colour.
- A table cell cut by a page break was closed at the top of the next page but not at the foot of the page it left.
- Vertical text with bold words, fallback fonts or combining accents could overlap itself across a page break, with an accent landing away from its letter.
- A word longer than a page in vertical text was cut at the page foot. It now breaks between characters, and a CJK break never separates a character from its combining mark.
- Multi-column text past the last column is no longer dropped; it goes to overflow columns or further rows. Well formed `<div>` CSS tables now get table layout (both through the updated blinkless engine).
- `<tfoot>` rows were silently dropped from output. Fixed through an updated blinkless engine.
- A localized glyph that a font encodes only at a private-use code (such as the Serbian `б` selected by `font-language-override: 'SRB'`) now copies and searches as the authored character.
- Characters that no font covers were written as `?` silently. PDF conversions now emit one warning with the count and code points.
- A local path that does not exist reported "network policy denied request: URL host is empty". It now says the file was not found, or access denied when the path is not allowed.
- Text after a multi-page table with a `<thead>` and no `<tfoot>` could be left far below the table.
- Text after a table with a repeating `<tfoot>` could be left far below the table, sometimes alone on a new page.
- In a table with a `<thead>` or `<tfoot>`, a `rowspan` group or row taller than a page pushed the following rows about ten pages down, and with only a `<thead>` the conversion could crash. Such rows now split where they are.
- Vertical text that started part way down a page ran off the page foot. Its box now moves to the next page when it fits on one.
- A `--header-html`, `--footer-html` or other header/footer flag placed after a page flag such as `--zoom` or `--allow-local-files` was not applied to the `--toc` page.
- `--load-error-handling skip` now warns when it leaves out a header or footer, and a header or footer that fails to load is fetched and reported once, not once per page.
- Repeated warnings are written once per PDF conversion, and a failed stylesheet or font fetch writes one line instead of two.
- Vertical text in a box taller than a page was cut at the page foot. Its columns now continue on the next page (between words, or between CJK characters), in table cells too, the box background and border carry on, and what follows moves down.
- Text after a table with a repeating header or footer could sit up to about 15pt lower than it should, and text after some multi-page tables now moves up by a few points.
- Lines of a spanning or very tall table cell could print over the repeated header or footer at a page edge.
- A line whose baseline fell just under a page edge was drawn partly in the top margin. It now moves down onto the page.
- Collapsed table borders disappeared after the first page of a row taller than a page.
- In a table with a `<thead>`, `<th>` or `<tfoot>`, the room of an empty spacer row such as `<tr style="height:40px">` moved to the bottom of the table.
- Rows of a table with a `<thead>` or `<tfoot>` and no borders were squeezed together. They keep the spacing they were laid out with.
- Height and width on `table`, `tr` and `td`, spacer rows, and `writing-mode` set directly on a `<td>` now size the table (through the updated blinkless engine).
- Header and footer HTML files rendered the page body when the page was inline HTML. They now load their own file, and the library returns an error if that file is not allowed.

### Changed

- Documentation: corrected a broken source link.

## 0.3.1 (2026-12-22)

### Fixed

- **Shaping race on shared fonts ([#104](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/104)):** `Font` now holds a mutex across go-text shaping in `internal/pdf`. Parallel conversions that share one cached face no longer race on go-text's lazy cmap cache. The new `shape_race_test.go` fails under `-race` without the lock.
- **Property demo sheets ([#99](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/99), [#101](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/101)):** repaired wrong demos, fixed `vector-effect: non-scaling-stroke` when the stroke width comes from an inline `style`, painted gradient `mask-border` frames, and regenerated the 50 demo PDFs and PNGs.

### Changed

- **Faster long documents ([#100](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/100)):** documents whose top-level sections each start on a new page render section by section in parallel. At 500 report pages the CLI takes 250 ms and 50,880 KiB, against 573 ms and 80 MB on 0.2.6.
- `go.mod` now requires `github.com/chinmay-sawant/blinkless v0.2.1` ([#103](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/103), [#105](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/105)).
- Bumped `VERSION`, `internal/cli.Version`, `bindings/c/include/gowkhtmltopdf.h`, and `bindings/python` (`pyproject.toml`, `__init__.py`, tests) to `0.3.1`, and rebuilt the browser WASM asset with `wasmVersion=0.3.1`.

### Added

- Demo sheet 51 for the seven UI properties `appearance`, `caret-color`, `cursor`, `pointer-events`, `resize`, `touch-action`, and `user-select` ([#102](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/102)).

## 0.3.0 (2026-12-15)

### Added

- **Blinkless layout unification and Skialess rasterization ([#92](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/92), [#93](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/93), [#94](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/94), [#95](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/95), [#96](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/96)):** unified PDF body, header/footer, TOC, `@page`, outline, `screen.Render`, `imageout.RunRequest`, and `layout.Lay` onto `github.com/chinmay-sawant/blinkless v0.2.0` and `github.com/chinmay-sawant/skialess v0.1.0`. Replaced the local `internal/html`, `internal/css`, and `internal/layout` packages (~151k lines removed) with `internal/pdfpaint` and `internal/pdfdom`.
- **625-property static-PDF CSS coverage ([#76](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/76), [#90](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/90), [#91](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/91), [#96](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/96)):** completed control-versus-changed PDF proof for all 625 eligible CSS properties (including the next-72 batch and Chrome Flexbox interaction cases 1-40), covering cascade/box shorthands, container queries, `all`/`revert-layer`, shaped glyph advances (`TJ`), `text-spacing-trim`, `hanging-punctuation`, named pages, `string-set`, footnote areas, `reading-order`, `border-image` tiling, `object-fit` cropping, `backdrop-filter`, `clip-path: url(#id)`, SVG `<mask>`, `border-shape`, `@position-try`, and named flows/exclusions, backed by 50 regenerated property demo PDFs and PNGs under `testdata/properties/`.
- **Modern CSS, math, at-rules, fonts, and relayout ([#74](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/74), [#83](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/83), [#87](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/87)):** added modern color functions, CSS math/units, `@supports`/`@layer`/`@property`, font loading, conic gradients, `clip-path`, native control UA faces, host state selectors (`:focus`, `:hover`, `:active`, `:checked`), incremental relayout, viewport root percentage heights, and `text-decoration: none` on links.
- **Public `html`, `css`, and `layout` packages ([#81](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/81)):** exposed top-level `html`, `css`, and `layout` packages so Go callers can parse, cascade, and lay out HTML without writing a PDF.
- **Display-list export ([#84](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/84)):** `layout.DisplayList` returns the retained display list of vector operations for a document instead of a flattened bitmap, so a caller can replay the placement on its own canvas and keep text as glyphs rather than pixels. Additive and backward compatible: `layout.Lay` is unchanged and stays the way to get a picture. The new public surface is `Display`, `DisplayOp`, `DisplayGroup`, `DisplayKind`, `DisplayOrder`, `DisplayFakeBold`, `DisplayTransformText`, the `DisplayOp*` kind constants including `DisplayOpNoop`, and the nil-safe accessors on an operation (`LinkURI`, `ImageBytes`, `ImageAlt`, `Transform`, `BlendModeName`, `Opacity`, `Outline`, `TextTransformValue`, and `NoFakeBoldValue`). `op.Font.Bytes()` hands the raw SFNT face to an independent shaper. Both entries share one placement, so boxes and geometry agree. `DisplayList` skips the raster budget; `screen.Render` still goes through `Lay`.
- **Structural and pixel fixture regression suite ([#79](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/79)):** added `internal/pdf/page_ops.go`, `internal/convert/fixturetests/`, deterministic `Font.reverseCmap()` tie-breaking, and an opt-in 65-PDF pixel regression suite (`GOWKHTMLTOPDF_VISUAL_GS`) pinned to Ghostscript 10.08.0 under `output/validated/`.

### Fixed

- **Windows local file access ([#88](https://github.com/chinmay-sawant/gowkhtmltopdf/issues/88), [#89](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/89)):** `internal/load/file_url.go` now encodes Windows drive paths as `file:///C:/...` with an empty host and strips the leading slash on open, fixing `blocked file access` with `--allow-local-files`.
- **Typography and property demo fixes ([#91](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/91), [#96](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/96)):** wrapped lines drop leading collapsible spaces (preserving `pre`/`pre-wrap`/`break-spaces`), `winAnsiFold` preserves U+2026 ellipsis on the Type0 path, and clipped backgrounds, mask-border paint, grid/column rules, and final-line hyphenation are fixed.

### Changed

- Bumped `VERSION`, `internal/cli.Version`, `bindings/c/include/gowkhtmltopdf.h`, and `bindings/python` (`pyproject.toml`, `__init__.py`, tests) to `0.3.0`.
- `go.mod` now directly requires `github.com/chinmay-sawant/blinkless v0.2.0`, `github.com/chinmay-sawant/skialess v0.1.0`, and `github.com/andybalholm/brotli v1.3.0` alongside `github.com/go-text/typesetting` and `github.com/tdewolff/canvas`; default builds remain pure Go (`CGO_ENABLED=0`).
- Updated site showcase, guides, and CI (`RACE_PKGS` on `internal/pdfpaint`, `fonts-droid-fallback` for kana line-break tests).

## 0.2.6 (2026-09-13)

### Added

- **Extended CSS Coverage (354 properties implemented):** full coverage program over W3C webref catalog (818 properties), bringing pure-Go layout and paint support to 354 properties with zero partial states and honest unsupported tracking for 464 non-goals.
- **Logical Box & Border Radii:** full support for logical border longhands (`border-block-start/end`, `border-inline-start/end`) and logical corner radii (`border-start-start-radius`, `border-start-end-radius`, `border-end-start-radius`, `border-end-end-radius`) mapping onto physical display geometry across horizontal and vertical writing modes.
- **Advanced Backgrounds & Borders:** support for multi-layer background images, `background-size` (`contain`, `cover`, explicit dimensions), `background-position`, `background-repeat`, `background-clip`, and `background-origin`, plus multi-layer `box-shadow` with `inset` and `border-image`.
- **Text Styling & Typography:** added `text-shadow` rendering, `text-decoration-thickness`, `text-decoration-color`, `text-underline-offset`, `text-align-last`, `tab-size`, and `hyphens` (manual).
- **2D Transform Extensions:** individual transform properties (`translate`, `rotate`, `scale`, `transform-box`) alongside matrix operations with full PDF CTM integration.
- **Vendor-Prefix Compatibility:** added automatic remaps for common `-webkit-*` prefix aliases (`-webkit-box-sizing`, `-webkit-text-fill-color`, `-webkit-box-shadow`, `-webkit-border-radius`, etc.).
- **Golden Test Corpus:** split into fixture 57 (vanguard telemetry report proving all 354 implemented properties) and fixture 58 (unsupported worklist audit proving safe degradation for all 464 unsupported properties); total golden corpus stands at 63 verified fixtures.

### Changed

- **Catalog & Documentation Honesty:** reconciled `documentation/compatibility-matrix.md` and `documentation/deferred.md` with explicit non-goal classifications for screen-only UI, animation timelines, and 3D scenes.
- **Mechanical Honesty Verification:** enforced catalog mapping integrity via `scripts/css-catalog-map.py --check` and `make claim-scan`.

## 0.2.5 (2026-08-26)

### Added

- **Python bindings (in-process, [#35](https://github.com/chinmay-sawant/gowkhtmltopdf/issues/35)):** new `bindings/c` frozen C ABI v1 (`GOWKHTMLTOPDF_VERSION 0.2.5`, `GOWKHTMLTOPDF_ABI_VERSION 1`, 7 status codes, `abi_version`+`struct_size` gate, borrowed inputs, `malloc`/`free` ownership) and `bindings/c/include/gowkhtmltopdf.h` as committed header. `CGO_ENABLED=1 -buildmode=c-shared` exports `gowkhtmltopdf_html_to_pdf` / `html_to_image` over `Document.WritePDF` / `ImageDocument.WriteImage` with timeout/context.
- **Python package `gowkhtmltopdf` on PyPI:** `bindings/python` (`pyproject.toml`, `src` layout, `setup.py` `VERSION` shim, `py.typed`, zero runtime deps, `requires-python >=3.8`) with `ctypes` loader (`_lib.py` search `GOWKHTMLTOPDF_LIBRARY_PATH` then wheel then `dist/`, `RTLD_LOCAL`, pinned `argtypes`, `ABI_VERSION` check, keepalive, `GIL` released during render), `Document`/`ImageDocument` snake_case parity plus `PDFOptions`/`ImageOptions`, `convert_html_to_pdf` / `convert_file_to_pdf` (file parent `file://` base for linked CSS) / `convert_html_to_image`, and typed errors with sentinels. `make c-shared`, `make python-binding-test`, and `scripts/build_cshared_for_wheel.sh` for wheels.
- **Wheels and publish:** `tool.cibuildwheel` `manylinux_2_28` `x86_64`+`aarch64`, single `macos-latest` (arm64), and `windows-latest` in `.github/workflows/publish-pypi.yml` (tag `v*` + `workflow_dispatch`, `id-token: write` Trusted Publishing, `check` with `scripts/check_versions.sh` + `twine check --strict` before `pypa/gh-action-pypi-publish`).
- **Docs:** new `documentation/python.md` (install, both snippet styles, options/mapping, errors 0-6, timeouts, security, ABI stability, self-build, platforms) plus `README.md` teaser and `documentation/README.md` / `getting-started.md` / `deferred.md` updates.

### Changed

- Bumped `VERSION` / `internal/cli.Version` / `bindings/python` / `bindings/c/include/gowkhtmltopdf.h` to `0.2.5` and aligned `scripts/check_versions.sh` single source.
- `Makefile` now has `BINDINGS_VERSION_LDFLAGS`, guarded `c-shared` / `bindings-clean` / `check-versions` / `python-binding-test` targets; `.golangci.yml` excludes `bindings` (cgo glue via `go vet`); `.gitignore` ignores `dist/` and `bindings/**/*.so/.dylib/.dll`; `ci.yml` adds purity guard and `build-shared` + `python-binding` jobs.

## 0.2.4 (2026-08-18)

### Breaking

- Replaced the public wkhtml-shaped `Converter`, dotted settings, and typed
  request wrappers with `Document` / `ImageDocument`, explicit `Content`
  sources, validation, writer-first methods, and `PDF` / `Image` helpers.
- Redesigned both command binaries around `-o/--output`, explicit
  `--html`/`--url` sources, positional page files, and `--cover`/`--toc`.
  The old `page`/`cover`/`toc` object grammar is no longer accepted.
- Added [the 0.2.4 migration guide](documentation/MIGRATION-0.2.4.md).

### Changed

- External comparison paths are frozen as `bench-cli-compare` for
  wkhtmltopdf and `bench` for WeasyPrint/Puppeteer; optional host tools are
  skipped with explicit evidence.
- The benchmark and sample commands now use the native 0.2.4 CLI grammar.

## 0.2.3 (2026-08-15)

Same engine as [0.2.2](#022-2026-08-15). Module path is
`github.com/chinmay-sawant/gowkhtmltopdf` so `go install` works.

```sh
go install github.com/chinmay-sawant/gowkhtmltopdf/cmd/gowkhtmltopdf@v0.2.3
go install github.com/chinmay-sawant/gowkhtmltopdf/cmd/gowkhtmltoimage@v0.2.3
```

PRs: [#50](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/50),
[#51](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/51).
Compare:
[v0.2.2...v0.2.3](https://github.com/chinmay-sawant/gowkhtmltopdf/compare/v0.2.2...v0.2.3).

### Changed

- **Module path ([#51](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/51)):**
  `go.mod` is `github.com/chinmay-sawant/gowkhtmltopdf`. Library import and
  `go install` / `go get` use that path. Nested stub modules keep `frontend/`,
  `output/`, and `docs/` out of the parent module zip.

## 0.2.2 (2026-08-15)

PDF version and conformance-profile release after [0.2.1](#021-2026-08-14).
Default output remains **unclaimed PDF 1.4**. `--pdf-version` `1.4` / `1.7` /
`2.0` is a version header, **not** a conformance claim. The claim is
`--pdf-profile` / `WithPDFProfile`. Encryption, AcroForm, and JavaScript
remain out of scope.

PRs: [#44](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/44),
[#45](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/45),
[#46](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/46),
[#47](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/47),
[#48](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/48),
[#49](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/49).
Compare:
[v0.2.1...v0.2.2](https://github.com/chinmay-sawant/gowkhtmltopdf/compare/v0.2.1...v0.2.2).

### Added

- **PDF 1.7 profiles ([#45](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/45)):**
  Opt-in PDF/A-3a, PDF/UA-1, and dual `a3a-ua1` via `--pdf-profile` /
  `WithPDFProfile` (implies PDF 1.7). Claiming XMP (`pdfaid:part=3`,
  `pdfaid:conformance=A`, `pdfuaid:part=1`), sRGB OutputIntent, `/DefaultRGB`,
  MarkInfo, and a logical structure tree. Multi-page structure elements emit
  MCR dictionaries; CIDFontType2 `/FontName` matches parent `/BaseFont`.
- **PDF 2.0 and 2.0 profiles ([#46](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/46)):**
  Opt-in `%PDF-2.0` via `--pdf-version 2.0` / `WithPDFVersion("2.0")`
  (trailer `/ID`, UTF-8 document strings, non-claiming XMP). Opt-in PDF/A-4,
  PDF/UA-2, and dual `a4-ua2` via `--pdf-profile` / `WithPDFProfile` (implies
  PDF 2.0). Claiming XMP (`pdfaid:part=4` / `rev=2020`, `pdfuaid:part=2` /
  `rev=2024`), sRGB+Gray OutputIntent, structure `/Namespace`, ListNumbering,
  and dual named destinations (`/D` page + `/SD` structure).

### Changed

- **Profile Get and sentinels ([#47](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/47)):**
  `Get("pdfprofile")` returns the canonical token (`a3a-ua1` →
  `PDF/A-3a+PDF/UA-1`; `ua1` → `PDF/UA-1`; `a4-ua2` → `PDF/A-4+PDF/UA-2`;
  and so on). Profile + wrong-version conflicts use unified
  `ErrConformanceRequiresPDF17` / `ErrConformanceRequiresPDF20` (with
  `ErrProfileRequiresPDF17` / `ErrProfileRequiresPDF20` aliases).
  `ErrProfilePDF20Unsupported` remains defined for source compatibility but
  is never returned - 2.0 profiles are supported.

### Fixed

- **Tagged PDF wiring ([#45](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/45),
  [#47](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/47)):**
  Structure-tree and Arlington CIDFontType2 FontName issues on the 1.7 path;
  cloned-page MCIDs, link/outline `/SD` identity, single `/Document`, and
  header/footer isolation from the body tree. List tags nest
  `L` → `LI` → `LBody` → `Link` (inline links inside `<li>` are no longer
  siblings of `LI`).

## 0.2.1 (2026-08-14)

Contracts, print layout, and verification release. Tightens embedder public
APIs, unifies error/panic policies, enhances table and float layout handling,
and adds parser fuzzing and CI integration.

### Added

- **Library & Settings:** Unified `NetworkPolicy` definition between root
  `api` and `internal/load`. Added `EnableLocalFileAccess()` helpers on
  `PDFRequest`, `ImageRequest`, `Converter`, `GlobalSettings`, and `ObjectSettings`.
  Fluent builder `PdfGlobalOptions` stores options without panicking and validates
  at request boundary (`ValidatePDF` / `RunPDF`). Safe nil-receiver handling on `AddHTML`.
- **Flow & Tables:** Consecutive same-side float vertical stacking when
  overlapping; margin collapse through empty block elements; `flex-shrink`
  assertion testing; content-based grid row height calculations.
  Deterministic table continuation edge rendering for multi-page collapsed tables.
- **Verification & Fuzzing:** Continuous fuzz targets `FuzzParseHTML`,
  `FuzzParseCSS`, and `FuzzConvertHTML`. Added `master` branch to GitHub Actions CI workflow.

## 0.2.0 (2026-08-14)

Post-MVP release after [0.1.0](#010-2026-08-03). Still a **no-cgo, no-browser**
HTML template engine (HTML→PDF / HTML→image) for **structured templates and
documents**: invoices, receipts, certificates, storybooks, posters, boarding
passes, letters, statements, tables, and multi-page documents with headers,
footers, TOC, and PDF outlines. **Tier 1** (template quality) and **Tier 2**
(leave wkhtmltopdf for most template jobs) are closed. This is **not** Chrome
print parity.

PRs: [#7](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/7)–[#34](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/34)
(engine, docs, samples), [#36](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/36)
(release prep), [#37](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/37)
(docs site), [#38](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/38)
(CONTRIBUTING). Compare:
[v0.1.0...v0.2.0](https://github.com/chinmay-sawant/gowkhtmltopdf/compare/v0.1.0...v0.2.0).

### Added

- **Typography:** Liberation Sans/Serif/Mono Regular/Bold/Italic/BoldItalic
  plus DejaVu Sans Unicode fallback. CSS `font-weight` / `font-style` select
  real faces. Image mode rasterizes TTF outlines (coverage AA) instead of the
  0.1.0 5×7 bitmap font.
- **Fonts / Unicode:** `--font-path` / `--use-system-fonts`; Type0/CID
  Identity-H for runes above U+00FF; local/HTTPS `@font-face` TTF/OTF/WOFF1
  (PDF and image). OpenType GSUB via allowlisted `go-text/typesetting` when
  the face has it; Arabic presentation-form + Lam-Alef fallback. No bundled
  Noto CJK - pass a capable face or you still get tofu.
- **Print CSS for templates:** attribute / `:nth-child` / sibling selectors; float
  lite; real `inline-block`; `box-sizing`; `text-align: justify`; cell
  `vertical-align`; flex Stage A; grid Stage B + Stage C lite (named areas,
  dense, copy-inherit subgrid, one-axis masonry); `position`
  relative/absolute/fixed lite; print-scoped sticky; repeating `<thead>`;
  CSS `orphans`/`widows`; nested HTML headers/footers; multicol lite;
  static 2D transforms + opacity; `:has()`; size-only `@container`; print
  `@media` subset; HTML entity decoding; SVG-as-`<img>` via allowlisted
  `tdewolff/canvas`.
- **Library:** `ConvertHTML`; typed `PDFRequest` / `RunPDF` and
  `ImageRequest` / `RunImage` (string `Converter` API kept); `GuessURL`
  `inline:` prefix; `web.images=false` skips image XObjects; settings
  cloned at ownership boundaries; context cancellation through layout,
  HF paint, and raster.
- **CLI / ops:** mode-invalid flags fail at parse; Restricted dial pinning;
  opt-in `--simplify-dom` chrome-strip (default off); `v*` tag workflow
  publishes linux/windows/darwin × amd64/arm64 binaries + `SHA256SUMS`.
- **Documentation site:** https://chinmay-sawant.github.io/gowkhtmltopdf/
  - Overview, Getting Started, sidebar docs, Issue Dossier (1,329 open
  wkhtmltopdf issues classified), Showcase gallery, Benchmarks tab.
- **Docs:** fidelity guide, fonts guide, performance snapshots,
  comparison with SebastiaanKlippert/go-wkhtmltopdf, 2026 landscape note,
  architecture deep-dives, `CONTRIBUTING.md`, versioned `plans/0.1.0/` and
  `plans/0.2.0/`.
- **Samples:** fixtures 21–56 (detailed report, float chrome, thead, flex,
  CJK, sticky, nested HF, posters, storybooks, boarding pass, architecture
  diagram). Regenerated `output/` PDFs and showcase thumbs.
- **Benchmarks:** `make bench` / `make bench-cli-compare`. 2026-08-14
  generic CLI vs wkhtmltopdf 0.12.6.1: **16x** at 2 pages, **1.6x** at
  500 pages. Faster at every tested size. See
  `documentation/performance.md`.

### Changed

- `box-sizing: content-box` is now the default. Explicit `width` + padding
  without `box-sizing` grows vs 0.1.0; add `box-sizing: border-box` to keep
  the old visual size.
- Direct modules are the allowlisted `go-text/typesetting` and
  `tdewolff/canvas` (0.1.0 was stdlib-only). Still `CGO_ENABLED=0`.
- User docs rewritten from source; root README slimmed to landing +
  quick start + index.
- `CONTRIBUTIONS.md` renamed to `CONTRIBUTING.md` so GitHub surfaces it.

### Fixed

- Backgrounds and borders paint **under** text; unique multi-image
  XObjects; `tr` row backgrounds; `rgba()` composite; nested-table document
  order and `%` widths vs the parent containing block.
- Table cell height at final column width; empty-row collapse; per-row
  border-collapse; rowspan cite alignment; continuation-page table chrome.
- Long tokens / URLs honor `overflow-wrap` / `word-break`; emergency wrap;
  float tails clear; caption wrap; link-underline coalesce (skip bare URLs
  in ref lists).
- Pagination: `page-break-before:always` lands at next-page top; multi-section
  reports paginate 1:1; `preferSplitOverBlank` for short avoid-boxes;
  **disabled** document-global gap packing that interleaved body and
  reference text.
- `display:flex` / `grid` restored after lint adoption; sticky chrome no
  longer clones like `fixed`; dashed / left borders no longer stretch into
  solid stubs.
- Original-template typography: `letter-spacing`, `text-transform`, and
  `border-radius` survive into the PDF.

### Known limitations

- **Not a browser.** No JavaScript (`<script>` stripped; JS flags are
  unknown options). No Chrome / Wikipedia visual parity.
- Flex/grid/float/sticky are a **print CSS subset**, not full CSS3.
- CJK/Arabic **Partial** (operator-supplied faces + OT when present).
  `writing-mode: vertical-*` is parsed but lays out horizontal. No WOFF2.
- No AcroForm, no PDF encryption / PDF/A / 1.7 / 2.0 / UA (tickets
  #29–#33 remain open).
- Full list: [`documentation/deferred.md`](documentation/deferred.md).

## 0.1.0 (2026-08-03)

First MVP release: a pure-Go HTML-to-PDF engine (no cgo, no browser) with a
wkhtmltopdf-compatible CLI and library API. Direct module dependencies are
the allowlisted `github.com/go-text/typesetting` and `github.com/tdewolff/canvas`
modules recorded in `go.mod`.

### Added

- **Settings + CLI (phases 0-1):** wkhtmltopdf-compatible flag surface  - 
  global options, `page`/`cover`/`toc` object grammar, `-V`/`--version`,
  exit-code mapping; dotted-name settings model with defaults matching
  pdfsettings.cc.
- **Resource loader (phase 2):** URL guess, HTTP(S) with auth/cookies/POST,
  local-file ACL (deny by default) and `--allow` list, `data:`/`inline:`
  sources.
- **PDF writer (phase 3):** object model, xref, content streams, Flate
  compression, TTF subset embedding, JPEG/PNG images, link annotations,
  outlines; PDF/A, encryption and AcroForm intentionally out of scope.
- **HTML + CSS layout (phase 4):** stdlib HTML parser, CSS subset with
  cascade/important, block/inline boxes, tables (colspan), lists, images,
  colors/backgrounds/borders, `page-break-*`.
- **Pagination (phase 5):** fragment-level pagination, multi-object
  assembly, copies/collate, TOC page reordering, smart-shrinking
  over-width warning.
- **Headers/footers, TOC, outline, links (phase 6):** text headers/footers
  with `[page]`/`[frompage]`/`[title]`/… placeholders, table of contents,
  PDF outline, internal/external links.
- **Image converter (phase 7):** `gowkhtmltoimage` PNG/JPEG raster output
  (bitmap-font text, no anti-aliasing - see limits).
- **Library API (phase 8):** `gowkhtmltopdf` root package  - 
  `NewConverter`/`AddObject`/`Convert`/`Output`,
  `NewImageConverter`, settings `Set`/`Get`.
- **Release gates (phase 9):** 10-page table-report performance budget
  test, GitHub Actions CI (test + lint + `CGO_ENABLED=0` builds), `VERSION`
  file with ldflags stamping, this changelog, README rewrite.

### Known limitations

- No JavaScript/WebKit features; no floats/positioned layout, flex or grid;
  subset CSS selectors only.
- Single embedded font (Liberation Sans subset) for all font families; no
  CJK/complex-script shaping; italics render upright, `ol` markers are
  bullets.
- Image mode renders text with a 5x7 bitmap font - no anti-aliasing, no
  glyph rasterizer.
- No XSLT TOC stylesheets, no AcroForm forms, no SVG/BMP output, no SOCKS5
  proxy, no PDF encryption/PDF-A.
- Full list: README → "Deferred / not planned".
