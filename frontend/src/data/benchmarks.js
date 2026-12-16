// Benchmark data for the Benchmarks page.
//
// CLI and external-engine rows (CLI_ROWS, WEASYPRINT_ROWS, PUPPETEER_ROWS):
// 2026-12-16 make bench capture on the 0.3.0 tree plus the perf/improvements
// changes (built against the local Blinkless perf/improvements checkout via a
// go.work file). Cold full-process runs: median of three timed runs after one
// warmup. All three engine tables share the same gowk CLI column. The
// 2026-09-13 CLI rows on the 0.2.6 tree stay as PREVIOUS_CLI_ROWS.
//
// Everything else below (in-process, public library, Python) is the
// 2026-09-13 full-matrix capture on the 0.2.6 release tree
// (VERSION 0.2.6) and was not re-run for 0.3.0. In-process
// rows: median of three fresh-process -benchtime=1x -count=1 rounds; B/op and
// allocs/op are the median-time sample's raw values, never averages; the
// 2-page row is cold (first conversion in its process) and later rows are warm.
// Python rows: warm median of 10 timed iterations after one warmup.
// Consolidated record: documentation/benchmarks.md. Raw results:
// plans/0.2.6/perf-review/results/2026-09-13/.
//
// Historical snapshots stay dated and are never relabeled: the 2026-09-12 full
// capture, the 2026-09-11 perf-time closure capture, the 2026-09-11 recovery
// capture, and the 2026-08-19 full 0.2.4 matrices below.

export const SNAPSHOT = {
  date: '2026-12-17',
  host: 'Linux amd64, 13th Gen Intel Core i7-13700HX (WSL2, 24 CPUs)',
  go: 'go1.26.12',
  gowk: 'gowkhtmltopdf 0.3.0 generic CLI (perf/improvements branch, local Blinkless checkout), freshly built',
  wkhtml: 'wkhtmltopdf 0.12.6.1 (with patched qt)',
  flags: '--quiet --allow-local-files -o OUTPUT INPUT',
  method: 'median of 3 timed process runs after 1 warmup',
  fixture: 'report.html.tmpl, 20 invoice rows per requested page',
}

export const CLI_ROWS = [
  { pages: 2, gowkMs: 14, wkMs: 255, speedup: 18.14, gowkRss: 25152, wkRss: 44832, gowkBytes: 34247, wkBytes: 18486 },
  { pages: 5, gowkMs: 16, wkMs: 266, speedup: 16.82, gowkRss: 29568, wkRss: 45144, gowkBytes: 42888, wkBytes: 30584 },
  { pages: 10, gowkMs: 20, wkMs: 275, speedup: 13.64, gowkRss: 31488, wkRss: 46032, gowkBytes: 57406, wkBytes: 50994 },
  { pages: 20, gowkMs: 25, wkMs: 303, speedup: 12.16, gowkRss: 34752, wkRss: 47460, gowkBytes: 85044, wkBytes: 90742 },
  { pages: 50, gowkMs: 38, wkMs: 387, speedup: 10.25, gowkRss: 39744, wkRss: 52040, gowkBytes: 168499, wkBytes: 210678 },
  { pages: 100, gowkMs: 59, wkMs: 517, speedup: 8.73, gowkRss: 41856, wkRss: 59492, gowkBytes: 308201, wkBytes: 411260 },
  { pages: 200, gowkMs: 106, wkMs: 805, speedup: 7.59, gowkRss: 44736, wkRss: 74316, gowkBytes: 587500, wkBytes: 816285 },
  { pages: 250, gowkMs: 129, wkMs: 957, speedup: 7.41, gowkRss: 46272, wkRss: 81648, gowkBytes: 727119, wkBytes: 1019315 },
  { pages: 500, gowkMs: 250, wkMs: 1664, speedup: 6.65, gowkRss: 50880, wkRss: 122836, gowkBytes: 1429732, wkBytes: 2036776 },
]

// 2026-09-13 capture on the 0.2.6 release tree, kept so the page can show the
// change since then and so the 2026-09-13 library and in-process rows keep a
// same-capture wkhtmltopdf baseline.
export const PREVIOUS_CLI_ROWS = [
  { pages: 2, gowkMs: 13, wkMs: 258, speedup: 19.68, gowkRss: 19584, wkRss: 44528, gowkBytes: 34210, wkBytes: 18486 },
  { pages: 5, gowkMs: 18, wkMs: 269, speedup: 14.68, gowkRss: 22080, wkRss: 44784, gowkBytes: 42795, wkBytes: 30584 },
  { pages: 10, gowkMs: 24, wkMs: 279, speedup: 11.65, gowkRss: 24384, wkRss: 45888, gowkBytes: 57239, wkBytes: 50994 },
  { pages: 20, gowkMs: 35, wkMs: 310, speedup: 8.75, gowkRss: 26304, wkRss: 47300, gowkBytes: 84680, wkBytes: 90742 },
  { pages: 50, gowkMs: 67, wkMs: 393, speedup: 5.84, gowkRss: 29376, wkRss: 51652, gowkBytes: 167525, wkBytes: 210678 },
  { pages: 100, gowkMs: 124, wkMs: 532, speedup: 4.30, gowkRss: 35520, wkRss: 59172, gowkBytes: 306321, wkBytes: 411260 },
  { pages: 200, gowkMs: 240, wkMs: 814, speedup: 3.39, gowkRss: 45888, wkRss: 74356, gowkBytes: 583670, wkBytes: 816285 },
  { pages: 250, gowkMs: 279, wkMs: 973, speedup: 3.49, gowkRss: 52032, wkRss: 81632, gowkBytes: 722322, wkBytes: 1019315 },
  { pages: 500, gowkMs: 573, wkMs: 1718, speedup: 3.00, gowkRss: 80448, wkRss: 123068, gowkBytes: 1420537, wkBytes: 2036776 },
]

export const WEASYPRINT_ROWS = [
  { pages: 2, gowkMs: 14, engineMs: 577, speedup: 41.19, gowkRss: 25152, engineRss: 81664, gowkBytes: 34247, engineBytes: 15585 },
  { pages: 10, gowkMs: 20, engineMs: 1301, speedup: 65.07, gowkRss: 31488, engineRss: 111116, gowkBytes: 57406, engineBytes: 45175 },
  { pages: 50, gowkMs: 38, engineMs: 4969, speedup: 130.76, gowkRss: 39744, engineRss: 252848, gowkBytes: 168499, engineBytes: 190547 },
  { pages: 100, gowkMs: 59, engineMs: 9892, speedup: 167.66, gowkRss: 41856, engineRss: 428396, gowkBytes: 308201, engineBytes: 372867 },
]

export const PUPPETEER_ROWS = [
  { pages: 2, gowkMs: 14, engineMs: 1407, speedup: 100.48, gowkRss: 25152, engineRss: 944196, gowkBytes: 34247, engineBytes: 134319 },
  { pages: 10, gowkMs: 20, engineMs: 1453, speedup: 72.65, gowkRss: 31488, engineRss: 1012196, gowkBytes: 57406, engineBytes: 450799 },
  { pages: 50, gowkMs: 38, engineMs: 1722, speedup: 45.31, gowkRss: 39744, engineRss: 1111176, gowkBytes: 168499, engineBytes: 1981892 },
  { pages: 100, gowkMs: 59, engineMs: 2054, speedup: 34.81, gowkRss: 41856, engineRss: 1237204, gowkBytes: 308201, engineBytes: 3936067 },
]

export const HISTORY_DATE = '2026-08-19'

// The in-process, public library, and Python rows. Not re-run on the 0.3.0
// tree; the CLI rows above carry their own 2026-12-16 date in SNAPSHOT.
export const CURRENT_CAPTURE = {
  date: '2026-09-13',
  label: 'full-matrix capture',
  raw: 'plans/0.2.6/perf-review/results/2026-09-13/',
}

// Current 2026-09-13 in-process internal matrix: full ascending warm matrix
// in one process per round, median of three rounds. The 2-page row is the
// first conversion in its process and includes the one-time font load.
export const INPROC_PDF_GENERIC = [
  { n: 2, ms: 5.2, mb: 4.1, allocs: '4.1K' },
  { n: 5, ms: 7.89, mb: 6.84, allocs: '8.2K' },
  { n: 10, ms: 11.75, mb: 4.63, allocs: '14.9K' },
  { n: 20, ms: 21.44, mb: 5.2, allocs: '28.4K' },
  { n: 50, ms: 54.76, mb: 11.56, allocs: '69.4K' },
  { n: 100, ms: 103.51, mb: 23.19, allocs: '137.9K' },
  { n: 200, ms: 207.91, mb: 44.73, allocs: '275.2K' },
  { n: 250, ms: 262.21, mb: 56.49, allocs: '344.0K' },
  { n: 500, ms: 539.33, mb: 111.43, allocs: '687.4K' },
]

// Current 2026-09-13 make bench-engine workloads (2 / 10 / 100 / 500), median
// of three fresh processes. PDF pages run after the image workloads in the
// same process, so those rows are warm and read lower than the standalone
// INPROC_PDF_GENERIC matrix above.
export const INPROC_TEMPLATE_GENERIC = [
  { n: 2, ms: 3.34, mb: 2.12, allocs: '4.2K' },
  { n: 10, ms: 11.04, mb: 3.13, allocs: '15.9K' },
  { n: 100, ms: 104.47, mb: 24.36, allocs: '148.1K' },
  { n: 500, ms: 539.47, mb: 116.27, allocs: '738.6K' },
]

export const INPROC_WEB_FETCH = [
  { n: 2, ms: 10.51, mb: 2.82, allocs: '1.7K' },
  { n: 10, ms: 11.44, mb: 3.1, allocs: '2.1K' },
  { n: 100, ms: 38.03, mb: 6.93, allocs: '5.3K' },
  { n: 500, ms: 38.44, mb: 11.54, allocs: '19.9K' },
]

export const INPROC_INLINE = [
  { n: 2, ms: 10.96, mb: 5.85, allocs: '1.2K' },
  { n: 10, ms: 9.1, mb: 2.93, allocs: '1.6K' },
  { n: 100, ms: 40.2, mb: 20.92, allocs: '4.7K' },
  { n: 500, ms: 35.79, mb: 11.82, allocs: '19.4K' },
]

export const LIBRARY_PDF = [
  { n: 2, ms: 5.5, mb: 4.11, allocs: '4.2K' },
  { n: 5, ms: 8.99, mb: 6.87, allocs: '8.2K' },
  { n: 10, ms: 13.41, mb: 3.85, allocs: '14.9K' },
  { n: 20, ms: 21.92, mb: 6.09, allocs: '28.4K' },
  { n: 50, ms: 54.49, mb: 12.55, allocs: '69.5K' },
  { n: 100, ms: 107.2, mb: 23.52, allocs: '137.9K' },
  { n: 200, ms: 214.32, mb: 45.39, allocs: '275.2K' },
  { n: 250, ms: 267.34, mb: 57.33, allocs: '344.0K' },
  { n: 500, ms: 554.56, mb: 113.09, allocs: '687.4K' },
]

// Current 2026-09-13 public image rows. Lossless PNG output stays at about
// 141,917 B for 250 tiles and 282,749 B for 500 tiles. The 250+ tile canvases
// take the direct-raster path, so 250 and 500 tiles are faster than 200.
export const LIBRARY_IMAGE = [
  { n: 2, ms: 14.26, mb: 11.91, allocs: '490' },
  { n: 5, ms: 11.4, mb: 3.45, allocs: '578' },
  { n: 10, ms: 13.33, mb: 3.68, allocs: '873' },
  { n: 20, ms: 14.1, mb: 3.82, allocs: '1.1K' },
  { n: 50, ms: 16.67, mb: 4.2, allocs: '1.9K' },
  { n: 100, ms: 28.82, mb: 20.0, allocs: '3.2K' },
  { n: 200, ms: 59.39, mb: 37.09, allocs: '5.8K' },
  { n: 250, ms: 16.86, mb: 6.38, allocs: '7.2K' },
  { n: 500, ms: 33.51, mb: 9.92, allocs: '13.7K' },
]

// Current 2026-09-13 Python c-shared rows: warm median of 10 timed iterations
// after one warmup, same engine and fixture as the Go library. Kept separate
// from LIBRARY_PDF / LIBRARY_IMAGE because the method is warm, not 1x fresh.
export const PYTHON_LIBRARY_PDF = [
  { n: 2, ms: 3.52 },
  { n: 5, ms: 5.75 },
  { n: 10, ms: 10.76 },
  { n: 20, ms: 21.91 },
  { n: 50, ms: 49.63 },
  { n: 100, ms: 98.44 },
  { n: 200, ms: 198.74 },
  { n: 250, ms: 246.38 },
  { n: 500, ms: 504.93 },
]

export const PYTHON_LIBRARY_IMAGE = [
  { n: 2, ms: 9.67 },
  { n: 5, ms: 10.01 },
  { n: 10, ms: 11.91 },
  { n: 20, ms: 11.76 },
  { n: 50, ms: 15.06 },
  { n: 100, ms: 25.19 },
  { n: 200, ms: 47.29 },
  { n: 250, ms: 15.65 },
  { n: 500, ms: 31.66 },
]

// Historical 2026-09-11 perf-improve phase-7 engine rows. Dated, not current.
export const INPROC_PDF_GENERIC_IMPROVE_HISTORY = [
  { n: 2, ms: 6.11, mb: 2.67, allocs: '6.2K' },
  { n: 500, ms: 1297.98, mb: 235.5, allocs: '1.23M' },
]

export const LIBRARY_PDF_IMPROVE_HISTORY = [
  { n: 2, ms: 7.14, mb: 2.68, allocs: '6.2K' },
  { n: 500, ms: 1240.82, mb: 236.91, allocs: '1.23M' },
]

export const LIBRARY_IMAGE_IMPROVE_HISTORY = [
  { n: 250, ms: 50.72, mb: 14.45, allocs: '9.4K' },
  { n: 500, ms: 98.47, mb: 26.73, allocs: '18.0K' },
]

// Historical 2026-08-19 full 0.2.4 matrices. Kept dated; not current claims.
export const INPROC_PDF_GENERIC_HISTORY = [
  { n: 2, ms: 3.58, mb: 2.21, allocs: '5.8K', multiplier: 72.43 },
  { n: 5, ms: 7.29, mb: 3.61, allocs: '12.7K', multiplier: 36.74 },
  { n: 10, ms: 14.86, mb: 6.08, allocs: '24.1K', multiplier: 18.58 },
  { n: 20, ms: 28.64, mb: 10.73, allocs: '46.9K', multiplier: 11.07 },
  { n: 50, ms: 84.17, mb: 24.98, allocs: '115.8K', multiplier: 4.82 },
  { n: 100, ms: 157.69, mb: 48.73, allocs: '230.5K', multiplier: 3.34 },
  { n: 200, ms: 384.45, mb: 96.32, allocs: '460.3K', multiplier: 2.11 },
  { n: 250, ms: 449.51, mb: 119.36, allocs: '575.3K', multiplier: 2.14 },
  { n: 500, ms: 1009.8, mb: 237.76, allocs: '1.15M', multiplier: 1.65 },
]

export const INPROC_TEMPLATE_GENERIC_HISTORY = [
  { n: 2, ms: 3.34, mb: 2.23, allocs: '6.0K' },
  { n: 5, ms: 8.27, mb: 3.68, allocs: '13.2K' },
  { n: 10, ms: 14.93, mb: 6.23, allocs: '25.1K' },
  { n: 20, ms: 33.8, mb: 11.02, allocs: '49.0K' },
  { n: 50, ms: 80.62, mb: 25.56, allocs: '120.9K' },
  { n: 100, ms: 182.06, mb: 49.95, allocs: '240.8K' },
  { n: 200, ms: 374.28, mb: 98.79, allocs: '480.8K' },
  { n: 250, ms: 497.18, mb: 121.91, allocs: '600.8K' },
  { n: 500, ms: 1033.27, mb: 242.68, allocs: '1.20M' },
]

export const INPROC_WEB_FETCH_HISTORY = [
  { n: 2, ms: 11.43, mb: 7.46, allocs: '2.0K' },
  { n: 5, ms: 11.97, mb: 7.75, allocs: '2.2K' },
  { n: 10, ms: 13.43, mb: 8.35, allocs: '2.7K' },
  { n: 20, ms: 16.92, mb: 10.07, allocs: '3.1K' },
  { n: 50, ms: 26.91, mb: 15.2, allocs: '4.5K' },
  { n: 100, ms: 43.67, mb: 23.8, allocs: '6.9K' },
  { n: 200, ms: 78.72, mb: 41.01, allocs: '11.5K' },
  { n: 250, ms: 90.66, mb: 49.44, allocs: '13.9K' },
  { n: 500, ms: 171.25, mb: 92.48, allocs: '25.5K' },
]

export const INPROC_INLINE_HISTORY = [
  { n: 2, ms: 16.01, mb: 13.96, allocs: '2.1K' },
  { n: 5, ms: 10.2, mb: 7.26, allocs: '1.7K' },
  { n: 10, ms: 11.07, mb: 7.87, allocs: '2.1K' },
  { n: 20, ms: 13.56, mb: 9.61, allocs: '2.5K' },
  { n: 50, ms: 25.47, mb: 14.75, allocs: '3.9K' },
  { n: 100, ms: 42.97, mb: 23.4, allocs: '6.3K' },
  { n: 200, ms: 71.34, mb: 40.71, allocs: '11.0K' },
  { n: 250, ms: 91.51, mb: 49.21, allocs: '13.3K' },
  { n: 500, ms: 174.12, mb: 92.45, allocs: '24.9K' },
]

export const LIBRARY_PDF_HISTORY = [
  { n: 2, ms: 3.77, mb: 1.48, allocs: '5.7K', multiplier: 68.73 },
  { n: 5, ms: 8.33, mb: 3.06, allocs: '12.6K', multiplier: 32.19 },
  { n: 10, ms: 16.03, mb: 5.38, allocs: '24.1K', multiplier: 17.22 },
  { n: 20, ms: 31.19, mb: 10.31, allocs: '46.9K', multiplier: 10.16 },
  { n: 50, ms: 74.83, mb: 24.83, allocs: '115.8K', multiplier: 5.43 },
  { n: 100, ms: 160.94, mb: 48.46, allocs: '230.5K', multiplier: 3.27 },
  { n: 200, ms: 337.38, mb: 95.63, allocs: '460.3K', multiplier: 2.4 },
  { n: 250, ms: 441.4, mb: 118.89, allocs: '575.3K', multiplier: 2.18 },
  { n: 500, ms: 1104.51, mb: 236.85, allocs: '1.15M', multiplier: 1.51 },
]

export const LIBRARY_IMAGE_HISTORY = [
  { n: 2, ms: 11.07, mb: 4.17, allocs: '444' },
  { n: 5, ms: 13.43, mb: 6.13, allocs: '647' },
  { n: 10, ms: 14.61, mb: 6.81, allocs: '1.0K' },
  { n: 20, ms: 14.67, mb: 6.1, allocs: '1.4K' },
  { n: 50, ms: 17.42, mb: 7.32, allocs: '2.4K' },
  { n: 100, ms: 30.11, mb: 8.26, allocs: '4.1K' },
  { n: 200, ms: 63.03, mb: 19.35, allocs: '7.5K' },
  { n: 250, ms: 73.06, mb: 20.66, allocs: '9.2K' },
  { n: 500, ms: 142.59, mb: 52.0, allocs: '17.6K' },
]

export const CHART_PAGES = [2, 10, 50, 100, 500]

export function speedup(row) {
  return row.speedup ?? row.wkMs / row.gowkMs
}

export function externalSpeedup(row) {
  return row.speedup ?? row.engineMs / row.gowkMs
}

export function relativeMultiplier(row, baselineRows = PREVIOUS_CLI_ROWS) {
  const baseline = baselineRows.find((item) => item.pages === row.n)
  return row.multiplier ?? (baseline ? baseline.wkMs / row.ms : null)
}

export function rssDelta(row) {
  return (row.wkRss - row.gowkRss) / row.wkRss
}

export function formatMs(ms) {
  if (ms >= 1000) return `${(ms / 1000).toFixed(3)} s`
  if (Number.isInteger(ms)) return `${ms} ms`
  return `${ms} ms`
}

export function formatKiB(kib) {
  return `${kib.toLocaleString('en-US')} KiB`
}

export function formatBytes(n) {
  return n.toLocaleString('en-US')
}

export function formatSpeedup(n) {
  return `${n.toFixed(2)}x`
}

// Complex CSS fixture (templates/complex-css.html.tmpl), same capture. Not chunk-safe, so
// these rows show the regular converter path.
export const COMPLEX_CSS_ROWS = [
  { sheets: 2, gowkMs: 35, wkMs: 282, speedup: 8.08, gowkRss: 36672, wkRss: 47412 },
  { sheets: 10, gowkMs: 91, wkMs: 354, speedup: 3.89, gowkRss: 44736, wkRss: 49564 },
  { sheets: 50, gowkMs: 408, wkMs: 751, speedup: 1.84, gowkRss: 80448, wkRss: 58756 },
  { sheets: 100, gowkMs: 884, wkMs: 1302, speedup: 1.47, gowkRss: 126404, wkRss: 70272 },
]

// First page count at which gowk's peak RSS is above wkhtmltopdf's, or null
// when it is lower (or even) at every tested size.
export const RSS_CROSSOVER_PAGES = CLI_ROWS.find((row) => row.gowkRss > row.wkRss * 1.02)?.pages ?? null

export function formatRssDelta(row) {
  const delta = rssDelta(row)
  if (Math.abs(delta) < 0.02) return 'about even'
  if (delta > 0) return `${Math.round(delta * 100)}% less RSS`
  return `${Math.round(-delta * 100)}% more RSS`
}

export const HEADLINE = {
  smallPages: 2,
  smallSpeedup: speedup(CLI_ROWS[0]),
  smallGowk: CLI_ROWS[0].gowkMs,
  smallWk: CLI_ROWS[0].wkMs,
  largePages: 500,
  largeSpeedup: speedup(CLI_ROWS[CLI_ROWS.length - 1]),
  largeGowk: CLI_ROWS[CLI_ROWS.length - 1].gowkMs,
  largeWk: CLI_ROWS[CLI_ROWS.length - 1].wkMs,
}

// Public library 2-page row from the 2026-09-13 capture, used for the
// landing-page multiplier against the same capture's wkhtmltopdf CLI baseline.
export const LIBRARY_2P_MS = 5.5

export const LIBRARY_HEADLINE = {
  pages: LIBRARY_PDF[0].n,
  ms: LIBRARY_2P_MS,
  wkMs: PREVIOUS_CLI_ROWS[0].wkMs,
  multiplier: PREVIOUS_CLI_ROWS[0].wkMs / LIBRARY_2P_MS,
  displayMultiplier: Math.round(PREVIOUS_CLI_ROWS[0].wkMs / LIBRARY_2P_MS / 10) * 10,
}
