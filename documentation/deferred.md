# Deferred features and workload priority

This page is the product-facing inventory of work that is **partial**,
**not implemented**, or **not planned**. The historical post-MVP ledger is
[`plans/0.2.0/10-canonical-post-mvp-roadmap.md`](../plans/0.2.0/10-canonical-post-mvp-roadmap.md).
Print CSS coverage expanded from the 0.2.6 ledger
([`plans/0.2.6/48-canonical-0.2.6-css-coverage.md`](../plans/0.2.6/48-canonical-0.2.6-css-coverage.md))
to 625 verified static-PDF properties on Blinkless + Skialess in **v0.3.0**
([`plans/0.3.0/PR/release-v0.3.0.md`](../plans/0.3.0/PR/release-v0.3.0.md)).
Fidelity language and degrade rules: [fidelity.md](fidelity.md). The normative
per-property contract is [compatibility-matrix.md](compatibility-matrix.md).

Status here is checked against current code (CLI flag registration, load,
layout, and PDF write). Stale “accepted + warning” wording elsewhere loses
to this table when they disagree.

---

## Workload priority

The dominant practical workload for an HTML-to-PDF tool is backend-generated
business documents, not arbitrary public websites:

```text
application data
  -> server-side HTML template
  -> HTML/CSS
  -> PDF
```

Typical documents are invoices, receipts, reports, statements, purchase
orders, contracts, certificates, and shipping documents. Integrations in
Python, PHP, Ruby, and Go commonly expose both HTML/string/file input and
URL input. The template path is usually the primary path because it avoids
an HTTP loopback, authentication and cookie problems, and makes assets and
testing more predictable.

URL input is still valuable when it points to a server-rendered internal
page, such as `/orders/123/print`: it reuses an existing web view, CSS,
data loading, and localisation. It should not be conflated with a
client-rendered SPA URL. A dossier URL whose initial HTML is an empty root
element, with React constructing the document in JavaScript, is a
lower-frequency browser-rendering workload and is not representative of the
core invoice or report path.

Highest-impact order for gowkhtmltopdf:

1. **HTML strings** (in-memory / library `InlineHTML` and similar)
2. **Local HTML template files**
3. **Server-rendered internal URLs**
4. **JavaScript-heavy SPA URLs**

The core product should prioritise tables, pagination, headers and footers,
images, fonts, CSS layout, page breaks, and repeated sections. SPA execution
should remain a separate capability rather than the definition of the main
HTML-to-PDF workload.

String input via the library is the first-class path for (1). The CLI also
reads HTML from stdin when the page input is `-` (see
[cli.md](cli.md#sources-and-security)).
Do not treat a public SPA URL as the acceptance bar for report work.

The opt-in browser adapter is narrower than a browser renderer. It accepts
inline HTML, runs the existing engine in a Web Worker, and returns PDF, PNG,
or JPEG bytes. It does not execute document JavaScript or provide native file,
arbitrary network, or Chrome-parity behavior. See [wasm.md](wasm.md).

---

## Deferred inventory

| Item | Status / reason | Next gate |
|------|-----------------|-----------|
| JavaScript / `--enable-javascript` | Flags **not registered** (unknown option). `<script>` is stripped at load; scripts are **not** executed. Related stubs (`--javascript-delay`, `--run-script`, `--window-status`, `--debug-javascript`, `--enable-plugins`) are also unknown. | Phase 22 |
| Full CSS / Chrome print parity | Not a product goal for this PDF engine based on HTML templates (without any wrappers). | Phase 23 deferred |
| Full flex / grid / subgrid / masonry | **Partial** print CSS subset (fixtures 25/28/32-35). Joint subgrid intrinsic sizing and CSS Grid L3 masonry are out. | - |
| Chrome sticky scroll parity | Print-scoped sticky: page content box is the scrollport; overflow boxes are scrollports at **offset 0**. No continuous scroll, no Chrome pixel match. | Non-goal |
| CJK / complex scripts | Type0/CID + `--font-path`; Arabic OpenType (GSUB) with presentation-form fallback; Indic **Partial**. `writing-mode: vertical-rl` / `vertical-lr` are **partial**: lines read top to bottom (CJK characters upright, other text turned a quarter turn) and sit at the right (`rl`) or left (`lr`) edge, and a block of text wraps into columns at the box height. Block children still stack downward, not side by side. `sideways-rl` lays out like `vertical-rl`; `sideways-lr` reads bottom to top, and such a box taller than a page is not split. | No CGO HarfBuzz |
| AcroForm / `--enable-forms` | No form model in the PDF writer. `--produce-forms` is not a working forms path. | Intermediate roadmap |
| XSLT TOC (`--xsl-style-sheet`) | Flag is accepted and **warns**; the built-in Go-template TOC is used. | Not planned |
| SVG image **output** (`--format svg`) | Image mode encodes PNG/JPEG only. | Not planned |
| BMP output | No demand; PNG/JPEG cover `image/*`. | Not planned |
| SOCKS5 proxy | `parseProxy` accepts `http` / `https` only. | Not planned |
| PDF 1.7 + PDF/A-3a / PDF/UA-1 | **Shipped in 0.2.2** (#31, [#45](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/45)/[#47](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/47)): opt-in `--pdf-version 1.7` / `Document.PDFVersion = "1.7"` is a version, not a claim. Profiles `--pdf-profile a3a-ua1` / `a3a` / `ua1` (or `Document.PDFProfile`) imply 1.7. Tagged lists nest `L` → `LI` → `LBody` → `Link`. | #31 done |
| PDF 2.0 (ISO 32000-2) | **Shipped in 0.2.2** (#32, [#46](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/46)): opt-in version via `--pdf-version 2.0` / `Document.PDFVersion = "2.0"` - header, trailer `/ID`, UTF-8 document strings, non-claiming XMP. Version alone is **not** a PDF/A or PDF/UA claim. | #32 done |
| PDF/A-4 / PDF/UA-2 (PDF 2.0 conformance profiles) | **Shipped in 0.2.2** (#33, [#46](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/46)/[#47](https://github.com/chinmay-sawant/gowkhtmltopdf/pull/47)): opt-in via `--pdf-profile a4-ua2` / `Document.PDFProfile` (also `a4`, `ua2`). Implies PDF 2.0. Emits claiming XMP (`pdfaid:part=4`, `pdfuaid:part=2`), OutputIntent, structure namespaces, and full tagging. | #33 done |
| PDF encryption / AcroForm / signatures | Out of scope; no writer support (rejected on every version, incl. 2.0). | Not planned |
| C ABI (`gowkhtmltopdf_*` c-shared exports) | **Shipped in 0.2.5**: opt-in c-shared exports under `bindings/c` (`-buildmode=c-shared`) power the Python bindings; see [python.md](python.md). Default Go builds stay `CGO_ENABLED=0`; cgo lives only in the isolated shared-library target. | Python bindings track, `plans/0.2.5/` |
| Browser WASM preview | **Shipped in 0.2.6**: opt-in `make wasm` build and `/live-demo` frontend route for inline HTML PDF, PNG, and JPEG output. The adapter runs in a worker with bounded input, output, image dimensions, and request lifetime. | Future resource bridge with explicit origin, CORS, size, timeout, and cancellation rules |
| `--read-args-from-stdin` | **Not implemented.** The flag is not a working batch loop (rejected / unused). | Not planned |
| `data:` TTF, OTF, WOFF1 `@font-face` | **Refused** with a warning. WOFF2 loads from local files, `data:` URLs and `http(s)`; local and `http(s)` TTF/OTF/WOFF1 work. | No variable-font instancing |
| Multi-column overflow | **Partial.** Text that overflows into extra columns (`column-height`, or `column-fill: auto` with a fixed height) can be left out of the PDF. | Engine fix |
| `[subject]` placeholder | Expands **empty** (no subject setting field). | Not planned |
| HTML header / footer | **Partial** nested child layout (body CSS subset, flex/grid/images, local `@font-face`), clipped to the reserved margin band. Not a browser nested browsing context; no CSS running elements. | Browser HF out |
| `:hover` / `:focus` / `:active` | Static print PDF has no pointer or focus; host state selectors (`:focus`, `:hover`, `:active`, `:checked`) are supported on the public `css`/`layout` path in v0.3.0. | - |
| `table-layout: fixed` | **Partial** (fixed lite): consumed when `fixed` and table width is definite. Content max-content ignored. | Matrix §2.5 |
| `@page size` | **Consumed** via `applyCSSPageMargins` (EXT-04); unnamed `@page margin` likewise. | #EXT-04 done |
| `background-image` / gradients | **Implemented** multi-layer background images with pure-Go linear, radial, and conic gradient rasterization (conic gradients added in v0.3.0). | Shipped (0.2.6 / 0.3.0) |
| Overflow clip | **Partial**: `hidden`/`clip`/`auto`/`scroll` clip descendant paint to the padding box. Sticky still uses overflow as scrollport at offset 0. | Phase 52 |
| Leftover print CSS | v0.3.0 shipped 625 verified static-PDF properties on Blinkless + Skialess (`plans/0.3.0/PR/release-v0.3.0.md`). Historical 0.2.6 ledger: [`plans/0.2.6/48-canonical-0.2.6-css-coverage.md`](../plans/0.2.6/48-canonical-0.2.6-css-coverage.md). | Remaining non-goals below |
| `box-shadow` | **Implemented**: multi-layer `box-shadow` with inset and spread. | Shipped (0.2.6 / 0.3.0) |
| `list-style-image` | Paints via the img fetch path; type marker fallback. | 53.4 `[x]` |
| `@page :first` / `:left` / `:right` | Margins applied. LTR page 1 is `:right`; `:first` wins on page 1. Size unnamed-only. | 54.1.2 `[x]` |
| `page: ident` | Used-value inherit; sibling name change breaks; named `@page` margin on overlapping pages. No per-page size. | 54.1.3 `[x]` lite |
| `@page` margin boxes (`@top-center`) | Unnamed quoted `@top-*` / `@bottom-*` fill empty CLI header/footer slots. `running()` / corners out. | 54.3 `[x]` lite |
| Draft corner-shape CSS (34 properties: corner, corner-block-*, corner-inline-*, etc.) | Not implemented - Draft corner-shape CSS; not in print PDF engine. Left unsupported. | Deferred indefinitely (permanent non-goal) |
| Ruby/MathML/rhythmic niche (33 properties: block-ellipsis, block-step-*, box-snap, ruby-*, math-*, etc.) | Not implemented - Ruby/MathML/rhythmic niche; not implemented for print PDF. Left unsupported. | Deferred indefinitely (permanent non-goal) |
| Draft gap/row-rule decorations (27 properties: row-rule*, rule*) | Not implemented - Draft gap/row-rule decorations; no print consumer. Left unsupported. | Deferred indefinitely (permanent non-goal) |
| SVG presentation properties (53 properties: alignment-baseline, baseline-shift, color-interpolation, cx, cy, d, dominant-baseline, fill-*, marker-*, stroke-*, text-anchor, vector-effect, etc.) | Not implemented - SVG-as-`<img>` is implemented via `internal/svg` rasterizer; 5 CSS properties (`fill`, `stroke`, `stroke-width`, `fill-opacity`, `stroke-opacity`) parsed in style; remaining 53 SVG presentation properties are unsupported. | Phase 83 hard defer |
| Mask, clip, and filter effects | **Partially shipped in v0.3.0**: `clip-path` (including `url(#id)`), SVG `<mask>` rasterization, `mask-border`, and `backdrop-filter` blur/saturate shipped on Blinkless + Skialess. `background-clip: text` and `-webkit-mask-box-image` masking remain unsupported. | Remaining limits documented in `release-v0.3.0.md` |
| CSS Regions and Exclusions (9 properties: flow-from, flow-into, flow-tolerance, region-fragment, wrap-after, wrap-before, wrap-flow, wrap-inside, wrap-through) | Not implemented - CSS Regions and Exclusions are permanent non-goals for print PDF. | Permanent non-goal |
| Animation, transition, and view-transition properties (45 properties: animation, animation-*, transition, transition-*, trigger-*, view-transition-*) | Not implemented - Static print PDF has no animation time loop, transition timeline, trigger activation, or view-transition engine. Left unsupported. | Phase 84 print-noop (permanent non-goal) |
| Scroll snap, overscroll, and scrollbar properties (41 properties: overscroll-behavior-*, scroll-behavior, scroll-margin-*, scroll-padding-*, scroll-snap-*, scroll-timeline-*, scrollbar-*) | Not implemented - Static print PDF has no interactive scroll viewport, scroll snapping, scroll margin/padding offsets, scroll timeline drivers, or scrollbar chrome. Left unsupported. | Phase 84 print-noop (permanent non-goal) |
| Pointer, caret, and form UI properties (24 properties: appearance, caret-*, cursor, nav-*, pointer-events, resize, touch-action, user-select, etc.) | Not implemented - Static print PDF has no mouse pointer, cursor styling, text caret, focus navigation, dynamic form resizing, touch gestures, or OS window dragging. Left unsupported. | Phase 84 print-noop (permanent non-goal) |
| Anchor positioning, motion path, and view timeline properties (21 properties: anchor-*, offset-*, position-anchor, position-try-*, view-timeline-*, will-change) | Not implemented - Anchor positioning, motion path offset animations, view timelines, scroll anchoring, and paint invalidation hints have no print PDF consumer. Left unsupported. | Phase 84 print-noop (permanent non-goal) |
| Speech and aural CSS properties (19 properties: cue-*, pause-*, rest-*, speak, speak-as, voice-*) | Not implemented - Visual print PDF has no aural speech synthesis, sound cues, pauses, rests, or speech voice properties. Left unsupported. | Phase 84 print-noop (permanent non-goal) |
| 3D transform and perspective properties (4 properties: backface-visibility, perspective, perspective-origin, transform-style) | Not implemented - Static 2D affine transforms (`transform`, `transform-origin`) are Implemented for paint CTM; 3D transform matrices, perspective projection, and backface culling are permanent non-goals for print PDF. | Phase 84 print-noop (permanent non-goal) |
| Vendor aliases - Implemented slice A (6) | **Implemented** in `blinkless` vendor-prefix normalization (28 total `-webkit-*` aliases remapped to implemented bases, including `-webkit-box-align` -> `align-items`, `-webkit-box-flex` -> `flex-grow`, `-webkit-box-ordinal-group` -> `order`, `-webkit-box-orient` -> `flex-direction`, `-webkit-box-pack` -> `justify-content`, `-webkit-text-fill-color` -> `color`, plus `display: -webkit-box` / `-webkit-inline-box`). | Shipped (0.2.6 / 0.3.0) |
| Vendor aliases - Unsupported group B (3) | **Not implemented** - unprefixed `background-clip` / `background-origin` / `background-size` are Implemented; the `-webkit-background-clip` / `-origin` / `-size` aliases still do not remap. | matrix 5.3 |
| Next-72 wave leftovers | Next-72 wave shipped in **v0.3.0**; `border-shape` and `border-boundary` also landed in the 625-property static-PDF program. Remaining Borders-4 / draft leftovers (`border-clip` family, `border-limit`, `text-fit` scale-search, `shape-inside`, `shape-padding`, `shape-image-threshold`, `float-defer`) stay unsupported. | matrix §2.3, §5.5 |
| Vendor aliases - Unsupported group C (14) | **Not implemented** - `-webkit-mask-*` and `-webkit-mask-box-image-*` aliases remain unsupported. | No consumer planned |
| Vendor aliases - Unsupported group D (20) | **Not implemented** - print-noop bases with no print PDF consumer. `-webkit-animation` (9), `-webkit-transition` (5), `-webkit-backface-visibility`, `-webkit-perspective`, `-webkit-perspective-origin`, `-webkit-transform-style`, `-webkit-appearance`, `-webkit-user-select`. Bases stay skipped for print, so aliases stay unsupported. | Permanent non-goal (print-noop) |
| Vendor aliases - Group E | `-webkit-text-stroke` shipped in **v0.3.0** via native PDF render mode 2. `-webkit-line-clamp` and `-webkit-text-size-adjust` stay unsupported unless a consumer lands. | Partial (v0.3.0) |

---

## How to use this list

- A row marked **Phase 22** or **Phase 23** is a ledger item, not a shipped
  date. Phase 23 (open-web / browser competition) stays deferred unless the
  roadmap is amended.
- **Not planned** means there is no active design; a future amendment would
  be required.
- **Partial** means a report-shaped subset exists; Chrome/layout-test
  parity is still out.

When behavior claims change, update this table together with
[fidelity.md](fidelity.md) and [compatibility-matrix.md](compatibility-matrix.md).
