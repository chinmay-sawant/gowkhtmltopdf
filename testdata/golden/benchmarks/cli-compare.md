# Direct CLI comparison: gowkhtmltopdf vs wkhtmltopdf

Process-level measurement. Each cell is the median of three timed runs after one warmup.
Wall time is Go `time.Since` around `/usr/bin/time`; RSS is peak resident set from `%M` (KiB).
gowkhtmltopdf used `--quiet --allow-local-files -o OUTPUT INPUT`; wkhtmltopdf used its native local-file flags. on the same generated report fixture.

- gowkhtmltopdf: `../../bin/gowkhtmltopdf` (generic CLI)
- wkhtmltopdf: `/usr/local/bin/wkhtmltopdf` (wkhtmltopdf 0.12.6.1 (with patched qt))
- Reproduce: `make bench-cli-compare`

| Pages | Gowk time | wkhtmltopdf time | Speedup | Gowk RSS | wkhtmltopdf RSS | Gowk PDF bytes | wkhtmltopdf PDF bytes |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 2 | 16 ms | 254 ms | 16.26x | 25,728 KiB | 44,584 KiB | 34,247 | 18,486 |
| 5 | 21 ms | 261 ms | 12.38x | 28,992 KiB | 45,068 KiB | 42,888 | 30,584 |
| 10 | 30 ms | 275 ms | 9.33x | 32,448 KiB | 45,768 KiB | 57,406 | 50,994 |
| 20 | 45 ms | 302 ms | 6.68x | 38,208 KiB | 47,352 KiB | 85,044 | 90,742 |
| 50 | 102 ms | 387 ms | 3.80x | 62,208 KiB | 51,932 KiB | 168,499 | 210,678 |
| 100 | 192 ms | 526 ms | 2.75x | 93,696 KiB | 59,168 KiB | 308,201 | 411,260 |
| 200 | 405 ms | 812 ms | 2.00x | 149,376 KiB | 74,192 KiB | 587,500 | 816,285 |
| 250 | 504 ms | 948 ms | 1.88x | 199,680 KiB | 81,756 KiB | 727,119 | 1,019,315 |
| 500 | 1.103 s | 1.714 s | 1.55x | 297,408 KiB | 123,388 KiB | 1,429,732 | 2,036,776 |
