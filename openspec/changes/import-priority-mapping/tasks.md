## 1. Server

- [x] 1.1 Each profile names the level it reads; `Parse` lists the levels and applies `options.priorities` (`internal/importer/priorities.go`). Verify: `go test ./internal/importer` (levels per format, choices, warnings and row errors cleared, refused options, the 20-level bound; the goldens of the real exports stay unchanged)
- [x] 1.2 The iCalendar decoder keeps the written `PRIORITY`. Verify: `go test ./internal/caldav`
- [x] 1.3 Preview and import over HTTP: `priorities` answered and applied, an unknown level 400, no session 401. Verify: `go test ./internal/httpapi -run TestImportPriorities`

## 2. Web app

- [x] 2.1 One select per level in the preview; a change previews again and the import sends it; another format drops the choices. Verify: `npx vitest run src/app/importScreen` and the story `Screens/Import` "Priorities"
- [x] 2.2 Import sits below the choices with its progress and errors; drawn first as `Proposals/import-priority-mapping`. Verify: `make proposal-shots NAME=import-priority-mapping`
- [x] 2.3 Looked at in the running app at 1280 and 390 px, light and dark

## 3. Docs and checks

- [x] 3.1 `docs/import.md`, `docs/api.md` and the switch guides; `make docs`, `make docs-check`
- [x] 3.2 Changelog fragment `changelog.d/Added/import-priority-mapping.md`
- [ ] 3.3 `make check` on the final state, the proposal deleted and the change archived
