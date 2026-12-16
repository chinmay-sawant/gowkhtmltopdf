# Direct CLI comparison: gowkhtmltopdf vs WeasyPrint

Process-level measurement. Each cell is the median of 3 timed runs after one warmup.
Wall time is measured around `/usr/bin/time`; RSS is peak resident set from `%M` (KiB).
Fixture: `/home/chinmay/ChinmayPersonalProjects/gowkhtmltopdf/testdata/golden/benchmarks/templates/report.html.tmpl` (20 invoice rows per requested page).
Host: Linux 6.6.87.2-microsoft-standard-WSL2 x86_64 (24 CPUs); toolchain: go version go1.26.12 linux/amd64; gowkhtmltopdf: 0.3.0.
Ghostscript `gs` was present; rendered page counts were checked against the requested size.
gowkhtmltopdf used `--quiet --allow-local-files -o OUTPUT INPUT`; weasyprint used `-q` (quiet).
Gowk source: baseline rows from testdata/golden/benchmarks/cli-compare-results.csv (the same session's make bench-cli-compare run); engine rows are measured in this session.
weasyprint RSS is the peak of the weasyprint CLI process from `%M`; gowkhtmltopdf RSS is `%M`.

- gowkhtmltopdf: `/home/chinmay/ChinmayPersonalProjects/gowkhtmltopdf/bin/gowkhtmltopdf` (generic CLI)
- WeasyPrint: `/home/chinmay/ChinmayPersonalProjects/gowkhtmltopdf/scripts/weasyprint/print.sh` (WeasyPrint version 69.0)
- Reproduce: `./scripts/bench-external.sh --engines=weasyprint` (or `make bench`)

| Pages | Gowk time | WeasyPrint time | Speedup | Gowk RSS | WeasyPrint RSS | Gowk PDF bytes | WeasyPrint PDF bytes |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 2 | 14 ms | 577 ms | 41.19x | 25,152 KiB | 81,664 KiB | 34,247 | 15,585 |
| 10 | 20 ms | 1.301 s | 65.07x | 31,488 KiB | 111,116 KiB | 57,406 | 45,175 |
| 50 | 38 ms | 4.969 s | 130.76x | 39,744 KiB | 252,848 KiB | 168,499 | 190,547 |
| 100 | 59 ms | 9.892 s | 167.66x | 41,856 KiB | 428,396 KiB | 308,201 | 372,867 |
