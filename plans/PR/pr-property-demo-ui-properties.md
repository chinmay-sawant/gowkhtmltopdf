# docs(properties): add demo sheet 51 for the seven UI properties

## Summary

Adds `prop-051.html` and its screenshot for the seven properties blinkless now implements through `Box.Declared`: `appearance`, `caret-color`, `cursor`, `pointer-events`, `resize`, `touch-action` and `user-select`. Each row shows the value the engine exported, or the rejection of a bad value, read back from the engine when the sheet was built.

## Changes

- `testdata/properties/html/prop-051.html` and `img/prop-051.png`: rows 626 to 632, including a checkbox and radio pair that shows `appearance: none` removing the native widget.
- `testdata/properties/README.md`: mentions file 51.

## Test plan

- [x] Rendered with the README command against the local blinkless: `--allow-local-files --font-path testdata/fonts/implemented-audit --width 794`.
- [x] The 50 existing property PNGs render byte-identical with the new engine.
- [x] Opened the PNG and checked every row.

## Related issues

Depends on chinmay-sawant/blinkless#82. Nothing in this repo's `go.mod` changes.

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.html` | 1 | 173 | 0 |
| `.md` | 1 | 4 | 1 |
| `.png` | 1 | Binary | Binary |
| **Total** | **3** | **177** | **1** |
