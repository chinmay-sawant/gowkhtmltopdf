<h1 align="center">
  <img src="docs/logo.png" width="220" alt="gowkhtmltopdf"><br>
  gowkhtmltopdf
</h1>

gowkhtmltopdf is a no-cgo **PDF engine based on HTML templates** (and HTML->image)
for **structured templates and documents**: invoices, receipts, certificates,
storybooks, posters, statements, tables, and multi-page documents with headers,
footers, tables of contents, and PDF outlines, without any wrappers.

It is a clean-room work-alike of the [wkhtmltopdf](https://wkhtmltopdf.org/)
CLI surface. Native builds use **no browser process**, **no cgo**, and no
native converter process. Two static binaries (`gowkhtmltopdf`,
`gowkhtmltoimage`) and a Go library run a pure-Go pipeline (load -> parse ->
style -> layout -> paginate -> paint -> write). An opt-in browser build runs the
same pipeline through WebAssembly for inline HTML previews. Direct modules in
`go.mod` are:
[`blinkless`](https://github.com/chinmay-sawant/blinkless) (HTML parsing, CSS cascade, and layout),
[`skialess`](https://github.com/chinmay-sawant/skialess) (pure-Go CSS paint, masking, backdrop-filter, and CPU rasterization, zero Ebiten),
[`go-text/typesetting`](https://github.com/go-text/typesetting) (OpenType
shaping), [`tdewolff/canvas`](https://github.com/tdewolff/canvas) (SVG
rasterization), and [`andybalholm/brotli`](https://github.com/andybalholm/brotli).
The product is HTML templates and documents, not Chrome visual parity.

**Status:** **v0.3.2** (current release). Unified onto Blinkless and Skialess
with 625 verified static-PDF CSS properties, public `html`/`css`/`layout`
packages (including `layout.DisplayList`), the native Document API, explicit
CLI grammar, and opt-in PDF 1.7 / 2.0 and PDF/A + PDF/UA profiles.
**License:** [MIT](LICENSE).

> **Note on `master`:** `master` tracks active development and may be broken
> at times. For a stable build, use the [latest tagged release](https://github.com/chinmay-sawant/gowkhtmltopdf/releases).

## Recent releases

**0.3.2** (2026-12-23):

- Full WOFF2 `@font-face` support (including CFF outlines, `data:` URLs, network sources, and `.woff2` via `--font-path`), stdin HTML input (`-`), and named CLI input files readable without `--allow-local-files`.
- Repeating `<tfoot>` rows, CSS footnotes at the foot of their call page, real `::before`/`::after` boxes, UAX #9 right-to-left text and Arabic shaping, vertical and CJK text wrapping/upright glyphs/`vert` forms, and multi-column fragmentation.
- PDF `filter` (with searchable text inside `blur()`/`drop-shadow()`), soft-mask `mask-border`, 3D perspective projection, vector list markers, accurate PDFDocEncoding metadata, preserved bullets and curly quotes, straight-alpha PNGs, and sharp 1px inside borders in image output.
- Pins `blinkless v0.2.2` and `skialess v0.2.0`.

**0.3.1** (2026-12-22):

- Documents whose top-level sections each start on a new page now render
  section by section in parallel. See [Performance](#performance).
- Fixed a race when parallel conversions shape text with the same cached font.
- Fixed several CSS property demos, `vector-effect: non-scaling-stroke` with an
  inline stroke width, and gradient `mask-border` frames.
- Now requires `blinkless v0.2.1`.

**0.3.0** (2026-12-15):

- HTML parsing, CSS cascade, and layout moved to Blinkless, and rasterization
  to Skialess.
- 625 static-PDF CSS properties verified with control-versus-changed PDFs.
- New public `html`, `css`, and `layout` packages, including
  `layout.DisplayList`.
- Fixed local file access on Windows.

Full history: [CHANGELOG.md](CHANGELOG.md).

## What it is for

| You need… | This project |
|-----------|----------------|
| Invoices, tables, page breaks from Go | Yes |
| Headers, footers, TOC, PDF bookmarks | Yes |
| PDF 1.4 / PDF 1.7 / PDF 2.0 output | Default PDF 1.4. Opt-in 1.7 / 2.0 via `--pdf-version`. Version alone is **not** a PDF/A or PDF/UA claim |
| PDF/A-3a & PDF/UA-1 compliance | Opt-in via `--pdf-profile a3a-ua1` / `Document.PDFProfile` (implies PDF 1.7) |
| PDF/A-4 & PDF/UA-2 compliance | Opt-in via `--pdf-profile a4-ua2` / `Document.PDFProfile` (implies PDF 2.0) |
| Offline native static binaries; no browser process / no cgo | Yes |
| Browser preview for inline HTML | Yes, through the opt-in [WASM adapter](documentation/wasm.md) |
| Full CSS, JavaScript, or Chrome parity | No - print CSS subset (625 verified static-PDF properties); no JS |
| CJK / complex Unicode | Partial - Type0/CID + `--font-path`; see [fonts.md](documentation/fonts.md) |

## Quick start

Requires Go 1.26+. Install the released CLIs:

```sh
go install github.com/chinmay-sawant/gowkhtmltopdf/cmd/gowkhtmltopdf@v0.3.2
go install github.com/chinmay-sawant/gowkhtmltopdf/cmd/gowkhtmltoimage@v0.3.2
```

Or build from a checkout:

```sh
make build
./bin/gowkhtmltopdf -o /tmp/invoice.pdf \
  testdata/golden/fixture-01-simple-invoice.html
echo '<h1>Hello</h1>' | ./bin/gowkhtmltopdf -o /tmp/hello.pdf -
```

A local file you name on the command line (a page, `--cover`, `--header-html` or `--footer-html`) is read without extra flags. Files it references (CSS, images, fonts) stay blocked unless you pass `--allow` or `--allow-local-files`. `-` reads HTML from stdin. The Go
library still denies all local files by default.

Committed samples live in [output/](output/) (`make samples`).
Python API samples land under [output/python/](output/python/)
(`make samples-python`; needs `CGO_ENABLED=1`).
Install, flags, and HTTP URLs: [getting-started.md](documentation/getting-started.md).
Browser build and preview: [wasm.md](documentation/wasm.md).

## Documentation

| Document | What it covers |
|----------|----------------|
| [documentation/README.md](documentation/README.md) | Documentation index |
| [documentation/overview.md](documentation/overview.md) | Product overview and design principles |
| [documentation/getting-started.md](documentation/getting-started.md) | Install and first conversion |
| [documentation/cli.md](documentation/cli.md) | CLI grammar and flags |
| [documentation/library-api.md](documentation/library-api.md) | Go library API |
| [documentation/wasm.md](documentation/wasm.md) | Browser WASM conversion and previews |
| [documentation/python.md](documentation/python.md) | Python bindings: in-process `pip install gowkhtmltopdf` |
| [documentation/MIGRATION-0.2.4.md](documentation/MIGRATION-0.2.4.md) | 0.2.3 library/CLI to the 0.2.4 Document API |
| [documentation/architecture.md](documentation/architecture.md) | Package map and pipeline |
| [documentation/architecture/README.md](documentation/architecture/README.md) | Deep-dive architecture notes |
| [documentation/fidelity.md](documentation/fidelity.md) | Fidelity tiers and claims language |
| [documentation/compatibility-matrix.md](documentation/compatibility-matrix.md) | Per-element / per-property / per-flag contract |
| [documentation/fonts.md](documentation/fonts.md) | Bundled faces, `--font-path`, `@font-face` |
| [documentation/samples.md](documentation/samples.md) | Golden fixtures and `output/` |
| [documentation/performance.md](documentation/performance.md) | Benchmarks and how to measure |
| [documentation/benchmarks.md](documentation/benchmarks.md) | Consolidated current benchmark capture (2026-12-17) |
| [testdata/golden/benchmarks/README.md](testdata/golden/benchmarks/README.md) | Current CLI vs wkhtmltopdf snapshot |
| [documentation/deferred.md](documentation/deferred.md) | Deferred features and next gates |
| [documentation/THREAT-MODEL.md](documentation/THREAT-MODEL.md) | Security / ACL / network policy |
| [documentation/integration-security.md](documentation/integration-security.md) | Embedding in HTTP apps (SSRF) |
| [comparison: go-wkhtmltopdf](documentation/comparison-with-others/sebastiaanklippert-go-wkhtmltopdf.md) | Binary wrapper vs this in-process engine |
| [comparison: 2026 landscape](documentation/comparison-with-others/landscape-2026.md) | Chromium, wkhtmltopdf, WeasyPrint, Prince |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Setup, tests, PR workflow |
| [CHANGELOG.md](CHANGELOG.md) | Release history |
| [examples/](examples/) | Library example programs |
| [output/](output/) | Regenerable sample PDFs/PNG |
| [plans/README.md](plans/README.md) | Implementation ledger index |
| [LICENSE](LICENSE) | MIT license |

## Library

The supported Go API is `Document` / `ImageDocument` with explicit `Content`
sources. The pre-0.2.4 wkhtml-shaped root exports are removed.

```go
doc := gowkhtmltopdf.Document{
    Pages: []gowkhtmltopdf.Page{{
        Source: gowkhtmltopdf.Content{
            HTML: []byte(`<html><body><h1>Invoice</h1></body></html>`),
        },
    }},
    PageSize: "A4",
}
pdfBytes, err := doc.PDF(ctx)
```

To place HTML and CSS without writing a PDF, call the `html`, `css`, and
`layout` packages. `screen.Render` is those three steps plus a PNG encode.
Details and a full example: [documentation/library-api.md](documentation/library-api.md).

Local files, TOC/cover fields, network policy, and the migration table:
[documentation/library-api.md](documentation/library-api.md),
[documentation/MIGRATION-0.2.4.md](documentation/MIGRATION-0.2.4.md).

Python callers get the same engine in-process through an opt-in shared
library: [documentation/python.md](documentation/python.md).

```python
from gowkhtmltopdf import PDFOptions, convert_html_to_pdf

pdf_bytes = convert_html_to_pdf(
    b"<html><body><h1>Invoice</h1></body></html>",
    options=PDFOptions(page_size="A4"),
)
```

## Performance

**Current snapshot (2026-12-17):** generic `bin/gowkhtmltopdf` (`VERSION`
0.3.0 plus the `perf/improvements` changes, built against a local Blinkless
checkout) versus installed **wkhtmltopdf 0.12.6.1 (patched Qt)** on Linux
amd64 (WSL2), 13th Gen Intel Core i7-13700HX. Same report fixture (20 invoice
rows per requested page, each page group on its own sheet), median of three
timed process runs after one warmup. The `perf/improvements` changes shipped in
0.3.1; the capture has not been re-run on the released build.

| Pages | gowkhtmltopdf | wkhtmltopdf | Faster by |
|------:|--------------:|------------:|----------:|
| 2 | 14 ms | 255 ms | **18.14x** |
| 10 | 20 ms | 275 ms | **13.64x** |
| 100 | 59 ms | 517 ms | **8.73x** |
| 500 | 250 ms | 1.664 s | **6.65x** |

Faster and lighter at every tested size on this fixture: at 500 pages gowk
takes 250 ms against 1.664 s and peaks at 50,880 KiB against 122,836 KiB
(2.41x less). That result depends on the document shape. The converter lays
out sections that each start on a new page in parallel and drops each page as
it is written, which keeps memory flat; a document that flows continuously uses
the regular path, where a 500 page flowing report ran about as fast as
wkhtmltopdf (1.06x) and used about 2x its memory. Details, the comparison with
the previous build, and the complex CSS benchmark are in
[`documentation/benchmarks.md`](documentation/benchmarks.md).

Same host, same fixture family against other engines (default external
matrix: 2 / 10 / 50 / 100 pages):

| Pages | vs WeasyPrint | vs Puppeteer / Chrome |
|------:|--------------:|----------------------:|
| 2 | **41.19x** | **100.48x** |
| 10 | **65.07x** | **72.65x** |
| 50 | **130.76x** | **45.31x** |
| 100 | **167.66x** | **34.81x** |

The public Go library (`Document.WritePDF`) measured 5.50 ms at 2 pages (about
47x against the 2026-09-13 capture's 258 ms wkhtmltopdf baseline) and 554.56 ms
at 500 pages; the Python bindings measured 3.52 ms and 504.93 ms (warm
medians). Those library and Python rows are from the 2026-09-13 capture on
0.2.6 and have not been re-run since.

Full matrices, RSS, PDF sizes, internal-engine and public-library
`go test -bench` rows, and historical snapshots:

- [documentation/benchmarks.md](documentation/benchmarks.md)
- [documentation/performance.md](documentation/performance.md)
- [testdata/golden/benchmarks/README.md](testdata/golden/benchmarks/README.md)
- [cli-compare.md](testdata/golden/benchmarks/cli-compare.md)
- [weasyprint-compare.md](testdata/golden/benchmarks/weasyprint-compare.md)
- [puppeteer-compare.md](testdata/golden/benchmarks/puppeteer-compare.md)

Reproduce:

```sh
make build
make bench-cli-compare
./scripts/bench-external.sh
./scripts/bench-performance-recovery.sh --mode=<mode>
make bench
make bench-engine
make bench-lib
make python-benchmarks
```

`make python-benchmarks` rebuilds `dist/libgowkhtmltopdf.so` (`CGO_ENABLED=1`)
and times the in-process Python `Document.pdf()` / `ImageDocument.image()`
path on the same `report.html.tmpl` fixture (20 invoice rows per page) that
`make bench-lib` uses. Override sizes with
`GOWKHTMLTOPDF_BENCH_SIZES=2,10,50`. The Python architecture sample is
`make python-api` (`testdata/golden/python_api` ->
`output/python/architecture-diagram.pdf`).

## Development

gowkhtmltopdf is a pure-Go rendering engine written from scratch. Humans own
the architecture and domain design. AI tools including Grok, OpenAI Codex,
OpenCode, and Cursor help with implementation drafts, visual checks against
golden fixtures, and test suites.

Much of the code starts as an AI draft. It does not ship unchecked. Human
maintainers own the pipeline of load, parse, style, layout, paginate, paint,
and write. Humans review changes and require proof before merge: `make test`,
`make lint`, `make golden`, and `make claim-scan`, and they also validate
all 50+ sample templates manually.

Performance is part of that proof. The full record lives in
[documentation/performance.md](documentation/performance.md). Raw numbers and
reproduce steps live in
[testdata/golden/benchmarks/README.md](testdata/golden/benchmarks/README.md).
Profile with `go test -cpuprofile` plus `go tool pprof -top`; see
[How to measure](documentation/performance.md#how-to-measure). The CI perf
budget is `TestTenPageTableReportPerformance` in
[internal/convert/perf_test.go](internal/convert/perf_test.go).

## License

[MIT License](LICENSE) - Copyright (c) 2026 **Chinmay Sawant**.

Bundled Liberation and DejaVu fonts are SIL OFL / Bitstream Vera; see
[internal/pdf/assets/NOTICE](internal/pdf/assets/NOTICE).
The Noto KR test subset ships [testdata/fonts/OFL.txt](testdata/fonts/OFL.txt).

### Ghostscript for visual tests

The optional visual fixture test uses a separately installed Ghostscript
executable. See [Ghostscript licensing](documentation/ghostscript-licensing.md)
for the test setup and licensing details.
