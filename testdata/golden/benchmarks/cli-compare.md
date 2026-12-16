# Direct CLI comparison: gowkhtmltopdf vs wkhtmltopdf

Process-level measurement. Each cell is the median of three timed runs after one warmup.
Wall time is Go `time.Since` around `/usr/bin/time`; RSS is peak resident set from `%M` (KiB).
gowkhtmltopdf used `--quiet --allow-local-files -o OUTPUT INPUT`; wkhtmltopdf used its native local-file flags. on the same generated report fixture.

- gowkhtmltopdf: `../../bin/gowkhtmltopdf` (generic CLI)
- wkhtmltopdf: `/usr/local/bin/wkhtmltopdf` (wkhtmltopdf 0.12.6.1 (with patched qt))
- Reproduce: `make bench-cli-compare`

| Pages | Gowk time | wkhtmltopdf time | Speedup | Gowk RSS | wkhtmltopdf RSS | Gowk PDF bytes | wkhtmltopdf PDF bytes |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 2 | 24 ms | 354 ms | 14.90x | 25,152 KiB | 44,576 KiB | 34,247 | 18,486 |
| 5 | 42 ms | 343 ms | 8.11x | 29,760 KiB | 45,028 KiB | 42,888 | 30,584 |
| 10 | 31 ms | 305 ms | 9.84x | 31,296 KiB | 45,664 KiB | 57,406 | 50,994 |
| 20 | 41 ms | 403 ms | 9.94x | 34,560 KiB | 47,224 KiB | 85,044 | 90,742 |
| 50 | 70 ms | 415 ms | 5.91x | 40,128 KiB | 52,156 KiB | 168,499 | 210,678 |
| 100 | 75 ms | 590 ms | 7.90x | 41,972 KiB | 59,168 KiB | 308,201 | 411,260 |
| 200 | 131 ms | 903 ms | 6.89x | 44,512 KiB | 74,192 KiB | 587,500 | 816,285 |
| 250 | 218 ms | 1.395 s | 6.39x | 46,272 KiB | 81,728 KiB | 727,119 | 1,019,315 |
| 500 | 307 ms | 2.023 s | 6.60x | 50,432 KiB | 123,020 KiB | 1,429,732 | 2,036,776 |
