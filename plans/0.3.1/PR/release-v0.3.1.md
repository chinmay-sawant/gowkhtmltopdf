## v0.3.1

Patch release of **gowkhtmltopdf**. It fixes a data race when parallel conversions share one font, makes long documents faster and lighter, and moves to **blinkless v0.2.1**. The Go, C ABI and Python surfaces are unchanged.

- **Version source:** [`VERSION`](https://github.com/chinmay-sawant/gowkhtmltopdf/blob/v0.3.1/VERSION) (`0.3.1`)
- **Compare:** https://github.com/chinmay-sawant/gowkhtmltopdf/compare/v0.3.0...v0.3.1
- **PRs:** [#99](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/99), [#100](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/100), [#101](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/101), [#102](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/102), [#103](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/103), [#104](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/104), [#105](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/105)

### What changed

- **Race fix ([#104](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/104)).** go-text fills a cmap cache while it shapes, with no lock. Two conversions that shared one cached font could write that cache at the same time. Each `Font` now holds a mutex while it shapes (`internal/pdf/shape_gotext.go`).
- **Long documents ([#100](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/100)).** When every top-level section starts on a new page, sections render in parallel. A 500-page report takes 250 ms and 50,880 KiB. 0.2.6 took 573 ms and 80 MB.
- **Property demos ([#99](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/99), [#101](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/101), [#102](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/102)).** `vector-effect: non-scaling-stroke` now works with an inline `style` stroke width, gradient `mask-border` frames paint, and a new demo sheet covers seven UI properties. The 50 demo PDFs and PNGs are regenerated.
- **Dependency ([#103](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/103), [#105](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/105)).** `github.com/chinmay-sawant/blinkless` is pinned to the tagged `v0.2.1`.

### Install

```sh
go install github.com/chinmay-sawant/gowkhtmltopdf/cmd/gowkhtmltopdf@v0.3.1
go install github.com/chinmay-sawant/gowkhtmltopdf/cmd/gowkhtmltoimage@v0.3.1
go get github.com/chinmay-sawant/gowkhtmltopdf@v0.3.1
pip install gowkhtmltopdf
```

Binaries for linux, windows and darwin on amd64 and arm64, `SHA256SUMS`, and the WASM artifacts are attached to this release. Default Go builds stay `CGO_ENABLED=0`.

The known limits from [v0.3.0](https://github.com/chinmay-sawant/gowkhtmltopdf/releases/tag/v0.3.0) still apply.
