# Direct CLI comparison: gowkhtmltopdf vs wkhtmltopdf

Process-level measurement. Each cell is the median of three timed runs after one warmup.
Wall time is Go `time.Since` around `/usr/bin/time`; RSS is peak resident set from `%M` (KiB).
gowkhtmltopdf used `--quiet --allow-local-files -o OUTPUT INPUT`; wkhtmltopdf used its native local-file flags. on the same generated report fixture.

- gowkhtmltopdf: `../../bin/gowkhtmltopdf` (generic CLI)
- wkhtmltopdf: `/usr/local/bin/wkhtmltopdf` (wkhtmltopdf 0.12.6.1 (with patched qt))
- Reproduce: `make bench-cli-compare`

| Pages | Gowk time | wkhtmltopdf time | Speedup | Gowk RSS | wkhtmltopdf RSS | Gowk PDF bytes | wkhtmltopdf PDF bytes |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 2 | 14 ms | 255 ms | 18.14x | 25,152 KiB | 44,832 KiB | 34,247 | 18,486 |
| 5 | 16 ms | 266 ms | 16.82x | 29,568 KiB | 45,144 KiB | 42,888 | 30,584 |
| 10 | 20 ms | 275 ms | 13.64x | 31,488 KiB | 46,032 KiB | 57,406 | 50,994 |
| 20 | 25 ms | 303 ms | 12.16x | 34,752 KiB | 47,460 KiB | 85,044 | 90,742 |
| 50 | 38 ms | 387 ms | 10.25x | 39,744 KiB | 52,040 KiB | 168,499 | 210,678 |
| 100 | 59 ms | 517 ms | 8.73x | 41,856 KiB | 59,492 KiB | 308,201 | 411,260 |
| 200 | 106 ms | 805 ms | 7.59x | 44,736 KiB | 74,316 KiB | 587,500 | 816,285 |
| 250 | 129 ms | 957 ms | 7.41x | 46,272 KiB | 81,648 KiB | 727,119 | 1,019,315 |
| 500 | 250 ms | 1.664 s | 6.65x | 50,880 KiB | 122,836 KiB | 1,429,732 | 2,036,776 |
