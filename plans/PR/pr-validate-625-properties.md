# Pull Request

## Summary

Fixes engine bugs and demo problems found while validating the 625-property demo set in `testdata/properties/`. Wrapped lines no longer start with a stray space, the ellipsis from line-clamp and block-ellipsis paints as a real ellipsis, and the demos for files 001 to 005 now show what their text says.

## Motivation and context

- A five-agent review of the 50 demo images checked each Effect (live) cell against its description. 528 of 625 rows matched. Most of the rest are properties the engine paints flat, and their rows already say so.
- A second pass on files 001 to 005 turned up a repeated leading space at the start of wrapped lines, a "." where "..." should be, and several unreadable or misleading demos.
- Related issue: none was provided for this branch.

## Changes

### Engine

- `internal/layout/inline.go`: a wrapped line drops the collapsible space that separated it from the previous word. Runs under `white-space: pre`, `pre-wrap` and `break-spaces` keep their spaces. The clamp ellipsis attaches to the last word, not to the space after it.
- `internal/pdf/pdf.go`: `winAnsiFold` no longer turns U+2026 into a full stop, so the ellipsis keeps its own glyph on the Type0 path.

### Demo data (`testdata/properties/`)

- `prop-001` to `prop-005`: color spelling, readable labels over dot grids, flush dot positions, text-stroke samples that keep their fill, a visible backdrop-filter blur, a one-line block-ellipsis box, and clearer SVG baseline spacing.
- All 50 PDFs and PNGs regenerated.
- Committed samples for fixtures 29, 38 and 61 regenerated. The fixture 61 pinned text-run count moves from 989 to 990.

## Impact

| Area | Impact |
|------|--------|
| **Performance** | None measured. One extra trim per wrapped line. |
| **Memory** | None. |
| **Behavior / correctness** | Wrapped lines lose a leading space. Ellipsis shows as a real glyph. Text extraction of "…" now returns U+2026, not ".". |
| **API / CLI** | None. |
| **Dependencies** | None. |
| **Binary size / build time** | None. |

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

## Test plan

- [x] `go test ./internal/layout ./internal/pdf` passes
- [x] `make golden` passes
- [ ] `make test`: one existing failure, `TestOutputFixture56ArchitectureDiagram`. It fails the same way on an untouched copy of `master`'s parent state before these changes (stroke and fill counts have drifted), so it is not caused here.
- [ ] `make lint`: could not run on the author machine. The installed golangci-lint is v2.15 and the repo pins v1.64.8.

## Not changed on purpose

- `background-clip: text`, `-webkit-mask-box-image` masking, and 3D transforms (`perspective`, `transform-style`) are still unsupported. The mask-border frame behavior mirrors Blinkless and was left alone.
- `block-ellipsis` keeps its value set (`no-ellipsis`, `ellipsis`, a string).
- `scripts/__pycache__/generate_showcase_thumbs.cpython-313.pyc` was committed earlier on this branch and is still in the diff.

## Related issues

- None.

## PR metadata checklist (author)

- [x] Self-assigned
- [x] Labels applied
- [x] Body committed under `plans/PR/pr-validate-625-properties.md`

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 70 | 2822 | 155 |
| `.html` | 50 | 11808 | 0 |
| `.md` | 2 | 199 | 0 |
| `.pdf` | 55 | Binary | Binary |
| `.png` | 50 | Binary | Binary |
| `.py` | 1 | 205 | 0 |
| `.pyc` | 1 | Binary | Binary |
| `.ttf` | 1 | Binary | Binary |
| `.txt` | 1 | 1 | 1 |
| No extension | 1 | 5 | 0 |
| **Total** | **232** | **15040** | **156** |
