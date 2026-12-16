# Complex CSS comparison: gowkhtmltopdf vs wkhtmltopdf

Each sheet is one print page of flexbox gap, CSS grid with named areas, custom properties,
calc and clamp, gradients, box shadows, a rotated stamp, pseudo-elements and :nth-child /
:not selectors (`templates/complex-css.html.tmpl`). wkhtmltopdf's Qt WebKit predates most of
this CSS, so it lays the page out differently and its page count can differ; the output is
not equivalent, so read the times as time to produce a PDF, not as like-for-like work.
Median of three timed runs after one warmup; RSS is peak resident set (KiB).

- gowkhtmltopdf: `../../bin/gowkhtmltopdf`
- wkhtmltopdf: `/usr/local/bin/wkhtmltopdf` (wkhtmltopdf 0.12.6.1 (with patched qt))
- Reproduce: `make bench-complex-css`

| Sheets | Gowk time | wkhtmltopdf time | Speedup | Gowk RSS | wkhtmltopdf RSS | Gowk pages | wkhtmltopdf pages |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 2 | 35 ms | 282 ms | 8.08x | 36,672 KiB | 47,412 KiB | 2 | 2 |
| 10 | 91 ms | 354 ms | 3.89x | 44,736 KiB | 49,564 KiB | 10 | 10 |
| 50 | 408 ms | 751 ms | 1.84x | 80,448 KiB | 58,756 KiB | 50 | 50 |
| 100 | 884 ms | 1.302 s | 1.47x | 126,404 KiB | 70,272 KiB | 100 | 100 |
