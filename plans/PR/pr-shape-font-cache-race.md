## Summary

- Serialize go-text shaping per `Font` so parallel conversions that share one cached face stop racing on go-text's lazy cmap cache.
- Fixes the master CI failure in the `race (hot packages)` job (run 50761433710, merge of PR #103).

---

## Motivation / context

- go-text/typesetting v0.3.5 fills `font.Font`'s cmap cache during shaping (`font/cmap_cache.go:60`) with no lock.
- `Font.gotextFace()` in `internal/pdf/shape_gotext.go` caches one `*gtfont.Face` per `Font`, and the font file cache hands the same `Font` to parallel tests in `internal/convert/blinkless_text_spacing_test.go`. Two goroutines shaped at once and wrote the cache.

---

## Changes

### internal/pdf

- `fonts.go`: add `shapeMu sync.Mutex` to `Font`.
- `shape_gotext.go`: hold `shapeMu` across segment and shape in `ShapeGlyphsWithFeaturesLanguage` and `tryShapeOpenType`.
- `shape_race_test.go`: new test shapes one `Font` from eight goroutines. It fails under `-race` without the lock and passes with it.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Shaping on the same font is serialized; different fonts still run in parallel. |
| **Memory** | One mutex per Font. |
| **Behavior / correctness** | Output unchanged; data race removed. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `make test-race` (twice, exit 0)
- [x] `make lint`
- [x] `make claim-scan`

---

## Related issues

- Relates to #103

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 3 | 43 | 0 |
| **Total** | **3** | **43** | **0** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
