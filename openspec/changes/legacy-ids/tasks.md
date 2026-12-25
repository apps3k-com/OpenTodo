# Tasks

## 1. Sync

- [x] 1.1 `task.legacy_id` with its check, written once, and the partial index; `go test ./internal/sync ./internal/store -run 'LegacyID|Kinds|Schema|Migration'`
- [x] 1.2 Lookup among the tasks a user can see; `go test ./internal/sync -run TestLegacyID`

## 2. API and assistants

- [x] 2.1 Task routes, `ambiguous_id`, create and patch; `go test ./internal/httpapi -run 'LegacyID|Surface|OpenAPI'`
- [x] 2.2 Tool arguments, search, results, instructions, excluded projects; `go test ./internal/agenttools ./internal/mcp -run LegacyID`

## 3. Import

- [x] 3.1 The option `taskIds`, the original ID of every format and the preview's remarks; `go test ./internal/importer -run LegacyID`
- [x] 3.2 `ot import --task-ids`; `go test ./internal/cli`

## 4. App

- [x] 4.1 The choice on the import screen, the row on the task page, the search, `/task/<legacy ID>`, moves across sharing scopes, the readable export; `npx vitest run src/app/legacyId.test.tsx`
- [x] 4.2 Strings in every catalog, shots at 1280 and 390 px, light and dark

## 5. Docs and release

- [x] 5.1 Guides, changelog fragment, `make docs-check`, security review of the diff
- [ ] 5.2 Tried on real data in the local preview by the person who asked for it
