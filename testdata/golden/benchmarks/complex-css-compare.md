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
| 2 | 27 ms | 288 ms | 10.77x | 29,952 KiB | 46,404 KiB | 2 | 2 |
| 10 | 49 ms | 386 ms | 7.87x | 44,544 KiB | 47,720 KiB | 10 | 10 |
| 50 | 78 ms | 630 ms | 8.05x | 63,360 KiB | 53,284 KiB | 50 | 50 |
| 100 | 122 ms | 911 ms | 7.44x | 66,532 KiB | 60,632 KiB | 100 | 100 |
