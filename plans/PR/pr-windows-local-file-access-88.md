## Summary

Windows drive paths were turned into malformed `file://C:/...` URLs. The loader treated the drive letter as a remote host and blocked local inputs. This change writes `file:///C:/...` URLs and converts them back to Windows paths when opening local resources.

## Motivation / context

- Issue: #88 reports that `gowkhtmltopdf.exe --allow-local-files -o invoice.pdf invoice.html` fails on Windows 11 with `blocked file access to "file://C:/Temp/invoice.html"`.
- The path becomes a file URL in `internal/load/load.go:352-365`. `internal/load/file_url.go:13-25` now keeps the drive letter in the URL path, and `internal/load/file_url.go:47-68` removes the URL's leading slash before opening a Windows path.

## Changes

### Area 1

- Encode Windows drive paths as file URLs with an empty host, and recognize absolute Windows paths before host-and-port detection.
- Add portable URL/path tests and a Windows test for relative and absolute local HTML inputs with local access enabled.

### Area 2

- Remove the local-only knowledge-base instructions and ignore entry, and point active skills at committed documentation or fixture guidance.
- The local `knowledge-base/` directory was deleted. It was ignored by Git, so it is not part of the repository diff.

## Impact

| Area | Impact |
|------|--------|
| **Performance** | No expected change. |
| **Memory** | No expected change. |
| **Behavior / correctness** | Windows local inputs now pass the local-file access check and open from their drive path. |
| **API / CLI** | No option or API changes. |
| **Dependencies** | None. |
| **Binary size / build time** | No expected change. |

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

## Test plan

- [x] `make test` with the repository's capped test concurrency.
- [ ] `make lint` is blocked by `gomoddirectives`, which rejects the required local Blinkless replacement in `go.mod`. Focused `internal/load` lint passed with that rule disabled.
- [x] `go vet ./...`
- [x] `make build`
- [x] `make golden`
- [x] `make claim-scan`
- [x] Native Windows test and CLI reproduction: v0.2.6 fails with the reported error; this branch generates the PDF.
- `make run` wall-time and reference metrics do not apply to this input parsing fix.

### Commands

```sh
make test
make golden
make build
make claim-scan
go vet ./...
```

The Windows test binary and CLI were also built with Go 1.26.12 and run in Windows PowerShell. The Linux checks used a temporary module-file overlay to select that toolchain; the overlay was removed before this commit.

## Screenshots / sample output

```text
v0.2.6: exit 1, blocked file access to "file://C:/Temp/invoice.html"
fix branch: exit 0, invoice.pdf generated
```

## Related issues

- Closes #88

## PR metadata checklist (author)

- [ ] Self-assigned (`--assignee @me`)
- [ ] Labels applied
- [x] Related issues filled with real ticket IDs
- [x] Filled body committed under `plans/PR/pr-windows-local-file-access-88.md`

## Follow-ups (out of scope)

- None.

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] Public API / CLI changes documented
- [ ] New rules have fixture coverage when applicable
- [ ] PR has assignee and labels
- [ ] Related issues use correct Closes/Relates keywords
- [ ] No secrets or generated artifacts committed
- [ ] Diff-stat-by-extension table pasted at the bottom

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
|-----------|-------|------------|-----------|
| `.go` | 0 | 0 | 0 |
| `.md` | 0 | 0 | 0 |
| no extension | 0 | 0 | 0 |
| **Total** | **0** | **0** | **0** |
