# Tasks

## 1. Design choice

- [ ] 1.1 `web/src/proposals/task-keys.stories.tsx` with A, B and the Key setting (design D9); `make proposal-shots NAME=task-keys`, shots shown to the maintainer, the choice recorded in `design.md`

## 2. Sync

- [x] 2.1 Fields `project.key_prefix`, `project.past_prefixes`, `task.numbers`, `task.copied_from` in `internal/sync/ops.go`; `UPDATE_OP_SCHEMA=1 go test ./internal/sync -run TestGeneratedOpSchema`
- [ ] 2.2 `internal/taskkey` (parse, format, prefix rule) with vectors shared with the web; `go test ./internal/taskkey`
- [x] 2.3 Migration with `task_numbers` and `project_prefixes`, cleared with the account and the project; `go test ./internal/store ./internal/sync -run 'Migration|DeleteAccount|Purge'`
- [x] 2.4 Numbering at the end of `Apply`: creation, move, restore, occurrence records, purge without reuse, two devices; `go test ./internal/sync -run TestTaskNumbers`
- [x] 2.5 Back-fill when a key is first set, with a benchmark of 10,000 tasks (design D3); `go test ./internal/sync -run TestKeyBackfill -bench KeyBackfill`
- [x] 2.6 Prefix ownership, past prefixes, claims after a restore and the 10,000 bound; `go test ./internal/sync -run 'TestProjectKey|TestNumberClaims'`
- [x] 2.7 `copied_from`: inherited numbers, original deleted or live, an original the author cannot see; `go test ./internal/sync -run TestCopiedFrom`

## 3. API, assistants and CLI

- [x] 3.1 Keys on every `/api/v1/tasks/{id}` route, `key`, `past_keys`, `key_prefix`, `key_taken`, equal 404s, workspace-limited tokens; `go test ./internal/httpapi -run TestTaskKey`
- [x] 3.2 Keys in tool arguments and results, excluded projects; `go test ./internal/agenttools -run TestTaskKey`
- [x] 3.3 `ot` references, output and `--key`; `go test ./internal/cli`
- [x] 3.4 Export and import (design D11); `go test ./internal/importer -run TestTaskKeys`
- [x] 3.5 Snapshots of the v1 surface and OpenAPI grow only; `go test ./internal/httpapi -run 'Surface|OpenAPI'`

## 4. App

- [ ] 4.1 `lib/taskKey.ts` against the shared vectors, local lookup with the server as fallback; `npx vitest run src/lib/taskKey.test.ts`
- [ ] 4.2 `copied_from` on cross-scope moves, never on Duplicate; History hides the server's fields; `npx vitest run src/lib/ops`
- [ ] 4.3 `/task/<key>`, the palette's first result and **Copy task key**; `npx vitest run src/app/router.test.ts src/app/palette`
- [ ] 4.4 The chosen design on the task page (and rows), and the project's Key setting with the GitHub values; `npm test`, `make shots` at 1280 and 390 px, light and dark
- [ ] 4.5 Every new string in every catalog; `make i18n-check`

## 5. Two devices

- [ ] 5.1 End to end: a task added offline on two devices gets two keys, a moved task opens by both keys, a link opens offline; `make e2e`

## 6. Projects numbered elsewhere

- [x] 6.1 `project.key_start`: next number, back-fill, bounds and who may set it, the further reach of owners' claims; `go test ./internal/sync -run 'TestKeyStart|TestNumberClaims'`
- [x] 6.2 `POST /api/v1/tasks` with `key`, `key_start` on projects; `go test ./internal/httpapi -run TestTaskKey`
- [ ] 6.3 Imports (design D11): CSV, generic JSON, Linear and Vikunja; `go test ./internal/importer -run Keys`
- [ ] 6.4 Start number in the project's Key setting; the key in the task page's facts column and in the timeline; `npx vitest run src/app/taskKeys.test.tsx src/app/timelineView.test.tsx`

## 7. Docs and release

- [ ] 7.1 `docs/task-keys.md`, `docs/sync.md`, `docs/api.md`, `docs/mcp.md`, `docs/cli.md`, `docs/e2ee.md`, `docs/backups.md`; `make docs && make docs-check`
- [ ] 7.2 A numeric autolink on a real GitHub repository: a commit, a pull request and an issue link `OT-12`; note what `BOT-12` and `ot-12` do and say it in the guide
- [ ] 7.3 `changelog.d/Added/task-keys.md`, `make bundle-budget`, security review of the diff, `make check`
