## Summary

Pins the matching blinkless and Skialess versions and brings the PDF and image painters in line with them: footnotes at the foot of their call's page, page-break box fixes, and `filter`, `mask-border` and image perspective in PDF output.

---

## Motivation / context

- Plans: none
- Issues: none

---

## Changes

### Pagination and boxes

- Footnotes sit at the foot of the page that holds their call, and no longer cover their line.
- Borders, corners and padding stay whole across page breaks, including an image pushed to the next page.
- An empty box below the last line keeps its background. The orphan-row cleanup used to zero it.

### Paint

- Translucent images are no longer darkened.
- Colour filters apply to vector text, fills and borders. `blur()`, `drop-shadow()` and images in perspective are painted by Skialess and placed as pictures.
- `mask-border` masks the element. It used to draw the frame picture over the box. The old frame painter is removed.
- Image output lets Skialess draw `filter`.

### Tests and samples

- `mask-border` tests now sample the soft mask. The `blur()` test expects the blur to spread past the image.
- The 500-page output-size pin moves from 1429732 to 1429958 bytes: table layout changed and now matches Chrome closely.
- Committed `output/` samples refreshed.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Line breaks and page layout change in many documents |
| **API / CLI** | None |
| **Dependencies** | blinkless and Skialess pins only |
| **Performance, memory, binary size** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Text under `blur()` or `drop-shadow()` becomes a picture in PDF and cannot be selected | Remove the filter where the text must stay selectable |
| Renderings reflow | Regenerate pinned outputs |

---

## Test plan

- [x] `go test` on root, `internal/pdf`, `internal/pdfpaint`, `internal/convert/...`, `internal/imageout`, `layout`, `screen`
- [x] `make golden`, `make lint`
- [ ] `make test` and the rest (CI)

---

## Related issues

- Relates to chinmay-sawant/blinkless#100

---

## Follow-ups (out of scope)

- Only images get true perspective in PDF; text and borders are drawn as before.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 100 | 2337 | 2900 |
| `.html` | 1 | 1 | 1 |
| `.md` | 3 | 94 | 4 |
| `.mod` | 1 | 2 | 2 |
| `.pdf` | 76 | Binary | Binary |
| `.png` | 4 | Binary | Binary |
| `.sum` | 1 | 4 | 0 |
| **Total** | **186** | **2438** | **2907** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
