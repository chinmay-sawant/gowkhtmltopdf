# Benchmarks

Consolidated benchmark capture for gowkhtmltopdf. This page is the keeper for
the current numbers; the deep historical record stays in
[performance.md](performance.md) and
[testdata/golden/benchmarks/README.md](../testdata/golden/benchmarks/README.md).

## Current capture: 2026-12-17 (CLI and external engines)

- Engine: generic `bin/gowkhtmltopdf`, `VERSION` 0.3.0 plus the
  `perf/improvements` changes in this repo, built with `make build` against a
  local Blinkless checkout (`perf/improvements`) through a `go.work` file, so
  the numbers include Blinkless changes that are not in a released version
- Not re-run: the in-process, public library, image, Python, relative, and
  `cli-rss` sections below are the 2026-09-13 capture on the 0.2.6 release tree
  (`8aab63a`) and are labeled as such
- Host: Linux 6.6.87.2-microsoft-standard-WSL2 x86_64, 13th Gen Intel Core
  i7-13700HX (24 CPUs), 7.6 GiB RAM
- Toolchain: `go version go1.26.12 linux/amd64`
- Fixture: `testdata/golden/benchmarks/templates/report.html.tmpl`
  (20 invoice rows per requested page), sha256 `e3b5387b...`
- CLI and external rows: cold full-process runs, median of 3 timed runs after
  one warmup; wall time via `/usr/bin/time`, peak RSS via `%M` (Puppeteer
  samples the process tree). The three engine tables share the gowk column
  from the same capture's `make bench-cli-compare` run
  (`--gowk-baseline=testdata/golden/benchmarks/cli-compare-results.csv`)
- In-process rows: `go test -benchmem -benchtime=1x -count=1`, one fresh
  process per round; the value is the median of three rounds and `B/op` and
  `allocs/op` are the median-time sample's raw values, never averages. Sizes
  run ascending in one process, so the 2-page row is cold and carries the
  one-time font load; every later row is warm
- Python rows: `make python-benchmarks`, 10 warm timed iterations after one
  warmup on the c-shared library, median shown
- Reproduce: `make build`, `make bench` (`make bench-cli-compare` plus
  `./scripts/bench-external.sh`), `make bench-engine`, `make bench-lib`,
  `make python-benchmarks`, and
  `./scripts/bench-performance-recovery.sh --mode=<mode>` (see the modes below)

Raw captures for the 2026-09-13 sections (gitignored, local):
`plans/0.2.6/perf-review/results/2026-09-13/`. The 2026-12-17 CLI and external
rows are the committed `testdata/golden/benchmarks/` artifacts.
Machine-generated committed artifacts: `testdata/golden/benchmarks/`
`cli-compare.md` / `weasyprint-compare.md` / `puppeteer-compare.md` plus their
`-results.csv` siblings.

## CLI vs wkhtmltopdf (cold full-process runs)

Source: `testdata/golden/benchmarks/cli-compare.md`. gowk runs
`--quiet --allow-local-files -o OUTPUT INPUT`; wkhtmltopdf 0.12.6.1 (patched
Qt) runs `--quiet --enable-local-file-access INPUT OUTPUT`.

| Pages | gowk time | wkhtmltopdf time | Speedup | gowk RSS | wkhtmltopdf RSS | gowk PDF | wkhtmltopdf PDF |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 2 | 14 ms | 255 ms | 18.14x | 25,152 KiB | 44,832 KiB | 34,247 B | 18,486 B |
| 5 | 16 ms | 266 ms | 16.82x | 29,568 KiB | 45,144 KiB | 42,888 B | 30,584 B |
| 10 | 20 ms | 275 ms | 13.64x | 31,488 KiB | 46,032 KiB | 57,406 B | 50,994 B |
| 20 | 25 ms | 303 ms | 12.16x | 34,752 KiB | 47,460 KiB | 85,044 B | 90,742 B |
| 50 | 38 ms | 387 ms | 10.25x | 39,744 KiB | 52,040 KiB | 168,499 B | 210,678 B |
| 100 | 59 ms | 517 ms | 8.73x | 41,856 KiB | 59,492 KiB | 308,201 B | 411,260 B |
| 200 | 106 ms | 805 ms | 7.59x | 44,736 KiB | 74,316 KiB | 587,500 B | 816,285 B |
| 250 | 129 ms | 957 ms | 7.41x | 46,272 KiB | 81,648 KiB | 727,119 B | 1,019,315 B |
| 500 | 250 ms | 1.664 s | 6.65x | 50,880 KiB | 122,836 KiB | 1,429,732 B | 2,036,776 B |

gowkhtmltopdf is faster than wkhtmltopdf at every tested size (18.14x at 2
pages, 6.65x at 500 pages) and peaks at lower RSS at every size (50,880 KiB against
122,836 KiB at 500 pages, 2.41x less). This is the section-by-section path described
below, so it holds for documents built like the fixture. The 2026-09-13 capture on
0.2.6 is kept in the next table for comparison.

### Change since 2026-09-13 (0.2.6)

| Pages | gowk time 09-13 | gowk time now | gowk RSS 09-13 | gowk RSS now |
|---:|---:|---:|---:|---:|
| 2 | 13 ms | 14 ms | 19,584 KiB | 25,152 KiB |
| 5 | 18 ms | 16 ms | 22,080 KiB | 29,568 KiB |
| 10 | 24 ms | 20 ms | 24,384 KiB | 31,488 KiB |
| 20 | 35 ms | 25 ms | 26,304 KiB | 34,752 KiB |
| 50 | 67 ms | 38 ms | 29,376 KiB | 39,744 KiB |
| 100 | 124 ms | 59 ms | 35,520 KiB | 41,856 KiB |
| 200 | 240 ms | 106 ms | 45,888 KiB | 44,736 KiB |
| 250 | 279 ms | 129 ms | 52,032 KiB | 46,272 KiB |
| 500 | 573 ms | 250 ms | 80,448 KiB | 50,880 KiB |

## Comparison with master (2026-12-17)

Master is the tree at `25e44fcf`, before the `perf/improvements` branch. Both
builds were built with `GOWORK=off` and run through `scripts/bench-vs-master.py`
(median of three timed runs after one warmup, wall time and peak RSS, same host).
"Flowing" is the report fixture with its `page-break-before: always` rule
removed, so the whole document is one continuous flow. The report fixtures wrote
byte-identical PDFs on both builds; the complex CSS PDFs differ in size because
repeated gradient and shadow images are now embedded once, and a rendered
comparison of three pages (plus an identical text dump) showed no pixel
differences.

| Case | master time | now time | wkhtmltopdf time | now vs master | now vs wkhtmltopdf | master memory | now memory | wkhtmltopdf memory | memory vs master | memory vs wkhtmltopdf |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| report-2 | 17 ms | 14 ms | 252 ms | 1.23x faster | 18.24x faster | 28.9 MB | 24.0 MB | 44.0 MB | 1.20x less | 1.83x less |
| report-10 | 38 ms | 19 ms | 274 ms | 1.93x faster | 14.11x faster | 43.7 MB | 30.8 MB | 44.6 MB | 1.42x less | 1.45x less |
| report-50 | 146 ms | 37 ms | 385 ms | 3.94x faster | 10.38x faster | 111.9 MB | 37.3 MB | 50.9 MB | 3.00x less | 1.36x less |
| report-100 | 276 ms | 63 ms | 524 ms | 4.41x faster | 8.36x faster | 232.9 MB | 40.7 MB | 57.6 MB | 5.72x less | 1.42x less |
| report-200 | 549 ms | 109 ms | 807 ms | 5.03x faster | 7.40x faster | 436.5 MB | 44.1 MB | 72.4 MB | 9.91x less | 1.64x less |
| report-500 | 1550 ms | 257 ms | 1694 ms | 6.03x faster | 6.59x faster | 989.2 MB | 49.5 MB | 120.2 MB | 19.98x less | 2.43x less |
| flowing-100 | 324 ms | 188 ms | 540 ms | 1.72x faster | 2.87x faster | 216.8 MB | 73.7 MB | 57.8 MB | 2.94x less | 1.27x more |
| flowing-500 | 2822 ms | 1673 ms | 1734 ms | 1.69x faster | 1.04x faster | 1004.2 MB | 251.4 MB | 120.1 MB | 3.99x less | 2.09x more |
| complex-10 | 121 ms | 95 ms | 354 ms | 1.28x faster | 3.72x faster | 48.8 MB | 45.2 MB | 48.4 MB | 1.08x less | 1.07x less |
| complex-50 | 567 ms | 420 ms | 753 ms | 1.35x faster | 1.79x faster | 113.1 MB | 78.5 MB | 57.4 MB | 1.44x less | 1.37x more |
| complex-100 | 1204 ms | 894 ms | 1332 ms | 1.35x faster | 1.49x faster | 181.0 MB | 124.3 MB | 68.8 MB | 1.46x less | 1.81x more |

The converter renders a document section by section, in parallel, when every
top-level section in `<body>` starts on a new page (`page-break-before: always`
or similar) and the CSS has nothing that crosses sections (`position: fixed`,
counters, footnotes, `@page :first`, sibling selectors on body children). The
check is `scanChunkableDocument` and `verifyChunkSafety` in
`internal/convert/chunk_scan.go`; when it says no, the whole document goes
through the regular single-pass path. The report fixture used for the CLI
tables is built that way, so those rows show the section-by-section path. A
document that flows continuously does not get it.

To see the other case, run `scripts/bench-vs-master.py` with the report fixture
after removing its `page-break-before: always` rule (the flowing rows below),
and with the complex CSS fixture, which the safety check also rejects. Master
means the tree at commit `25e44fcf`, before the `perf/improvements` branch.

## Complex CSS benchmark (2026-12-17)

`make bench-complex-css` times the CLI against wkhtmltopdf on
`templates/complex-css.html.tmpl`, one A4 sheet per "page". Each sheet uses:
flexbox with `flex-wrap` and `gap`, CSS grid with `repeat()`, `fr` tracks, named
areas and column spans, a nested flex column and a three column grid, custom
properties with `calc()` and `clamp()`, linear and radial gradients, layered
box shadows, a clipped ribbon, a rotated stamp with `translate`, a two column
`column-count` block with a column rule, `:is()`, `:nth-child()`,
`:not()`, `[data-state]` attribute selectors, `::before` and `::after` with
`attr()`, `text-overflow`, `font-variant-numeric`, an inline SVG sparkline with a
gradient stroke, `@supports` and `@media print`. wkhtmltopdf's Qt WebKit predates
most of that, so it lays the same page out as a plain vertical stack; the
two outputs are not equivalent and the times only say how long each engine took
to produce a PDF. Chrome renders the sheet as designed and was the reference when
the fixture was written.

| Sheets | Gowk time | wkhtmltopdf time | Speedup | Gowk RSS | wkhtmltopdf RSS | Gowk pages | wkhtmltopdf pages |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 2 | 35 ms | 282 ms | 8.08x | 36,672 KiB | 47,412 KiB | 2 | 2 |
| 10 | 91 ms | 354 ms | 3.89x | 44,736 KiB | 49,564 KiB | 10 | 10 |
| 50 | 408 ms | 751 ms | 1.84x | 80,448 KiB | 58,756 KiB | 50 | 50 |
| 100 | 884 ms | 1.302 s | 1.47x | 126,404 KiB | 70,272 KiB | 100 | 100 |

This fixture does not take the section-by-section path: `verifyChunkSafety`
rejects it (see the open issues below), so these rows show the regular
single-pass converter. gowk is faster than wkhtmltopdf at every size and uses
more memory from 50 sheets up.

Known gowk gaps found while writing the fixture (Chrome renders all of these
correctly). The fixture is written around the first two so every row of every
sheet reaches the PDF:

- A `border-bottom` or `border-top` rule on `tbody td` in a `table-layout: fixed`
  table drops the text of rows 2 and later from the PDF. The fixture puts the
  rule on `tbody tr`.
- An inline `<svg>` with `width: 100%` inside a grid cell that holds a flex column
  makes the grid wider than the page. The fixture gives the SVG a fixed width.
- The masthead gradient (a radial layer over a 135 degree linear one) only paints
  its right part, so the white title on it is hard to see.
- `text-overflow: ellipsis` on table cells is not applied; long text runs under the
  next cell.

Open issues in the section-by-section path found while writing this fixture:

- `selectorHasCrossChunkDependency` (`internal/convert/chunk_scan.go`) treats any
  selector whose first compound has `:nth-child()` or `:first-child` as unsafe
  without asking whether that compound could match a body section. A zebra stripe
  such as `tbody tr:nth-child(even)` is written with a type selector after a
  descendant combinator and passes; `.kpi:nth-child(1)` or `.tag:first-child`
  does not, and a document with either one loses the fast path.
- Loosening that check locally (not committed) let this page take the fast path,
  and the chunked output then differed from the regular path on every page: the
  SVG sparkline and gradient images landed in the wrong places. The check should
  stay as it is until the chunk path renders this page identically.
  `TestChunkStreamComplexCSSFallsBack` pins the current behavior.

## External engines (cold full-process runs, 2 / 10 / 50 / 100 pages)

### WeasyPrint 69.0

Source: `testdata/golden/benchmarks/weasyprint-compare.md`.

| Pages | gowk time | WeasyPrint time | Speedup | gowk RSS | WeasyPrint RSS | gowk PDF | WeasyPrint PDF |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 2 | 14 ms | 577 ms | 41.19x | 25,152 KiB | 81,664 KiB | 34,247 B | 15,585 B |
| 10 | 20 ms | 1.301 s | 65.07x | 31,488 KiB | 111,116 KiB | 57,406 B | 45,175 B |
| 50 | 38 ms | 4.969 s | 130.76x | 39,744 KiB | 252,848 KiB | 168,499 B | 190,547 B |
| 100 | 59 ms | 9.892 s | 167.66x | 41,856 KiB | 428,396 KiB | 308,201 B | 372,867 B |

### Puppeteer / Chrome (puppeteer-core 24.43.1 + Chrome 143)

Source: `testdata/golden/benchmarks/puppeteer-compare.md`.

| Pages | gowk time | Puppeteer time | Speedup | gowk RSS | Puppeteer RSS | gowk PDF | Puppeteer PDF |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 2 | 14 ms | 1.407 s | 100.48x | 25,152 KiB | 944,196 KiB | 34,247 B | 134,319 B |
| 10 | 20 ms | 1.453 s | 72.65x | 31,488 KiB | 1,012,196 KiB | 57,406 B | 450,799 B |
| 50 | 38 ms | 1.722 s | 45.31x | 39,744 KiB | 1,111,176 KiB | 168,499 B | 1,981,892 B |
| 100 | 59 ms | 2.054 s | 34.81x | 41,856 KiB | 1,237,204 KiB | 308,201 B | 3,936,067 B |

Puppeteer RSS is the peak process-tree reading for the Node driver plus
headless Chrome, not a single-process `%M` value.

## In-process engine (internal, generic path; 2 pages cold, later rows warm; 2026-09-13 capture on 0.2.6, not re-run)

Full ascending warm matrix in one process per round; the 2-page row is the
first conversion in its process and carries the one-time font load. Median of
three rounds.

| Pages | Time | B/op | allocs/op |
|---:|---:|---:|---:|
| 2 | 5.20 ms | 4.10 MB | 4,139 |
| 5 | 7.89 ms | 6.84 MB | 8,163 |
| 10 | 11.75 ms | 4.63 MB | 14,876 |
| 20 | 21.44 ms | 5.20 MB | 28,374 |
| 50 | 54.76 ms | 11.56 MB | 69,429 |
| 100 | 103.51 ms | 23.19 MB | 137,943 |
| 200 | 207.91 ms | 44.73 MB | 275,212 |
| 250 | 262.21 ms | 56.49 MB | 344,008 |
| 500 | 539.33 ms | 111.43 MB | 687,406 |

### Full workload matrix (`make bench-engine`)

The compact 2 / 10 / 100 / 500 view of the four internal workloads, median of
three fresh processes, `-benchtime=1x -count=1`. The PDF row runs after the
image workloads in the same process, so it is warm and does not match the
standalone recovery matrix above. Cells are time / B/op / allocs.

| Workload | 2 | 10 | 100 | 500 |
|---|---:|---:|---:|---:|
| PDF pages | 3.21 ms / 3.75 MB / 4,033 | 11.53 ms / 4.63 MB / 14,877 | 100.60 ms / 23.18 MB / 137,932 | 521.72 ms / 111.45 MB / 687,425 |
| Template + PDF pages | 3.34 ms / 2.12 MB / 4,159 | 11.04 ms / 3.13 MB / 15,858 | 104.47 ms / 24.36 MB / 148,135 | 539.47 ms / 116.27 MB / 738,635 |
| Web-fetch image tiles | 10.51 ms / 2.82 MB / 1,661 | 11.44 ms / 3.10 MB / 2,120 | 38.03 ms / 6.93 MB / 5,261 | 38.44 ms / 11.54 MB / 19,929 |
| Inline image tiles | 10.96 ms / 5.85 MB / 1,247 | 9.10 ms / 2.93 MB / 1,619 | 40.20 ms / 20.92 MB / 4,746 | 35.79 ms / 11.82 MB / 19,416 |

## Public Go library (`Document.WritePDF`; 2 pages cold, later rows warm; 2026-09-13 capture on 0.2.6, not re-run)

The public API runs directly, without a CLI process or disk HTML. The rows
below come from the `public-pdf` recovery mode (the same `BenchmarkLibraryPDF`
benchmark), median of three fresh `1x` processes. The canonical `make bench-lib`
run measures the same benchmark warm at `-benchtime=10x`; its 500-page row is
493.99 ms at 109.35 MB `B/op`.

| Pages | Time | B/op | allocs/op |
|---:|---:|---:|---:|
| 2 | 5.50 ms | 4.11 MB | 4,151 |
| 5 | 8.99 ms | 6.87 MB | 8,179 |
| 10 | 13.41 ms | 3.85 MB | 14,854 |
| 20 | 21.92 ms | 6.09 MB | 28,421 |
| 50 | 54.49 ms | 12.55 MB | 69,474 |
| 100 | 107.20 ms | 23.52 MB | 137,948 |
| 200 | 214.32 ms | 45.39 MB | 275,217 |
| 250 | 267.34 ms | 57.33 MB | 344,028 |
| 500 | 554.56 ms | 113.09 MB | 687,420 |

## Public Go library image (`ImageDocument.WriteImage`; 2 pages cold, later rows warm; 2026-09-13 capture on 0.2.6, not re-run)

Tile counts are the benchmark's requested output tiles, 1024 px wide. The PNG
writer is lossless with filter-none level-2 compression; 250 tiles encode to
141,917 B and 500 tiles to 282,749 B.

| Tiles | Time | B/op | allocs/op |
|---:|---:|---:|---:|
| 2 | 14.26 ms | 11.91 MB | 490 |
| 5 | 11.40 ms | 3.45 MB | 578 |
| 10 | 13.33 ms | 3.68 MB | 873 |
| 20 | 14.10 ms | 3.82 MB | 1,137 |
| 50 | 16.67 ms | 4.20 MB | 1,918 |
| 100 | 28.82 ms | 20.00 MB | 3,215 |
| 200 | 59.39 ms | 37.09 MB | 5,793 |
| 250 | 16.86 ms | 6.38 MB | 7,179 |
| 500 | 33.51 ms | 9.92 MB | 13,705 |

## Public Python library (`make python-benchmarks`; warm medians; 2026-09-13 capture on 0.2.6, not re-run)

The opt-in c-shared Python bindings on the same fixture and page data:
`Document.pdf()` for PDF and `ImageDocument.image()` for PNG tiles. One warmup
plus 10 timed iterations per size; the median is shown. This is a warm library
measurement, not a fresh-process CLI row. The Python path runs the same
in-process engine, so the rows land close to the public Go library: 3.52 ms at
2 pages and 504.93 ms at 500 pages, with 500 image tiles at 31.66 ms.

| Pages | PDF median | Tiles | Image median |
|---:|---:|---:|---:|
| 2 | 3.52 ms | 2 | 9.67 ms |
| 5 | 5.75 ms | 5 | 10.01 ms |
| 10 | 10.76 ms | 10 | 11.91 ms |
| 20 | 21.91 ms | 20 | 11.76 ms |
| 50 | 49.63 ms | 50 | 15.06 ms |
| 100 | 98.44 ms | 100 | 25.19 ms |
| 200 | 198.74 ms | 200 | 47.29 ms |
| 250 | 246.38 ms | 250 | 15.65 ms |
| 500 | 504.93 ms | 500 | 31.66 ms |

## Library rows relative to the wkhtmltopdf CLI (indicative; 2026-09-13 capture on 0.2.6, not re-run)

The library paths do not launch a process, so these ratios are not exactly
like-for-like: the wkhtmltopdf value includes process startup while the
library value is the in-process conversion. Both sides are from the same
2026-09-13 capture.

| Pages | wkhtmltopdf CLI | Public library PDF | Multiplier | In-process PDF | Multiplier |
|---:|---:|---:|---:|---:|---:|
| 2 | 258 ms | 5.50 ms | 46.91x | 5.20 ms | 49.62x |
| 5 | 269 ms | 8.99 ms | 29.92x | 7.89 ms | 34.09x |
| 10 | 279 ms | 13.41 ms | 20.81x | 11.75 ms | 23.74x |
| 20 | 310 ms | 21.92 ms | 14.14x | 21.44 ms | 14.46x |
| 50 | 393 ms | 54.49 ms | 7.21x | 54.76 ms | 7.18x |
| 100 | 532 ms | 107.20 ms | 4.96x | 103.51 ms | 5.14x |
| 200 | 814 ms | 214.32 ms | 3.80x | 207.91 ms | 3.91x |
| 250 | 973 ms | 267.34 ms | 3.64x | 262.21 ms | 3.71x |
| 500 | 1.718 s | 554.56 ms | 3.10x | 539.33 ms | 3.19x |

## CLI process, gowk only (`cli-rss`; cold full-process runs; 2026-09-13 capture on 0.2.6, not re-run)

`/usr/bin/time %e` at 10 ms resolution, so the small sizes quantize. The CLI
comparison table above is the vs-wkhtmltopdf view; this is the gowk-only
cross-check. Median of 3 timed runs after one warmup.

| Pages | Time | Peak RSS |
|---:|---:|---:|
| 2 | 10 ms | 19,968 KiB |
| 5 | 10 ms | 22,080 KiB |
| 10 | 20 ms | 24,768 KiB |
| 20 | 30 ms | 26,496 KiB |
| 50 | 60 ms | 29,568 KiB |
| 100 | 120 ms | 35,712 KiB |
| 200 | 240 ms | 45,696 KiB |
| 250 | 290 ms | 51,264 KiB |
| 500 | 570 ms | 79,296 KiB |

## Public Go library on 0.3.0 (`make bench-lib`, 2026-12-16)

`make bench-lib` runs `Document.WritePDF` ten times per size
(`-benchtime=10x`), so its method differs from the 2026-09-13 single-run rows
above and the two are not like-for-like. It is listed because it shows what the
0.3.0 library path allocates: at 500 pages 433.62 MB per call and 1,343,461
allocations, against 113.09 MB and 687.4K allocations in the 2026-09-13 rows.

| Pages | Time | B/op | allocs/op |
|---:|---:|---:|---:|
| 2 | 4.48 ms | 2.72 MB | 6,722 |
| 5 | 7.98 ms | 4.60 MB | 14,246 |
| 10 | 14.96 ms | 8.76 MB | 26,689 |
| 20 | 30.29 ms | 16.75 MB | 51,323 |
| 50 | 72.16 ms | 41.62 MB | 126,281 |
| 100 | 144.48 ms | 84.68 MB | 251,332 |
| 200 | 315.21 ms | 176.19 MB | 527,393 |
| 250 | 399.18 ms | 219.08 MB | 665,549 |
| 500 | 849.74 ms | 433.62 MB | 1,343,461 |

## Historical captures

- 2026-09-12 full capture: the previous consolidated capture (0.2.5 working
  tree, 18.50x at 2 pages and 3.13x at 500 pages). Full tables remain in
  [performance.md](performance.md).
- 2026-09-11 perf-time phase-7 closure capture: 2-page and 500-page rows in
  [performance.md](performance.md).
- 2026-09-11 recovery capture: the previous CLI vs wkhtmltopdf table.
- 2026-08-19 0.2.4 matrices: full internal, public PDF, and image rows in
  [testdata/golden/benchmarks/README.md](../testdata/golden/benchmarks/README.md).
