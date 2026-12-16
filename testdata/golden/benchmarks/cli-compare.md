# Direct CLI comparison: gowkhtmltopdf vs wkhtmltopdf

Process-level measurement. Each cell is the median of three timed runs after one warmup.
Wall time is Go `time.Since` around `/usr/bin/time`; RSS is peak resident set from `%M` (KiB).
gowkhtmltopdf used `--quiet --allow-local-files -o OUTPUT INPUT`; wkhtmltopdf used its native local-file flags. on the same generated report fixture.

- gowkhtmltopdf: `../../bin/gowkhtmltopdf` (generic CLI)
- wkhtmltopdf: `/usr/local/bin/wkhtmltopdf` (wkhtmltopdf 0.12.6.1 (with patched qt))
- Reproduce: `make bench-cli-compare`

| Pages | Gowk time | wkhtmltopdf time | Speedup | Gowk RSS | wkhtmltopdf RSS | Gowk PDF bytes | wkhtmltopdf PDF bytes |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 2 | 14 ms | 252 ms | 17.84x | 24,576 KiB | 44,828 KiB | 34,247 | 18,486 |
| 5 | 20 ms | 262 ms | 12.91x | 28,608 KiB | 45,284 KiB | 42,888 | 30,584 |
| 10 | 29 ms | 272 ms | 9.43x | 32,184 KiB | 45,796 KiB | 57,406 | 50,994 |
| 20 | 44 ms | 303 ms | 6.91x | 35,136 KiB | 47,512 KiB | 85,044 | 90,742 |
| 50 | 91 ms | 388 ms | 4.27x | 48,384 KiB | 52,152 KiB | 168,499 | 210,678 |
| 100 | 174 ms | 538 ms | 3.10x | 71,424 KiB | 59,292 KiB | 308,201 | 411,260 |
| 200 | 341 ms | 809 ms | 2.38x | 117,504 KiB | 74,596 KiB | 587,500 | 816,285 |
| 250 | 447 ms | 975 ms | 2.18x | 149,568 KiB | 81,716 KiB | 727,119 | 1,019,315 |
| 500 | 896 ms | 1.684 s | 1.88x | 259,392 KiB | 123,404 KiB | 1,429,732 | 2,036,776 |
