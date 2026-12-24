# Legacy IDs

## Why

A team that moves to OpenTodo has its old task names in commits, pull requests, documents and people's heads. An import can keep them as [task keys](../task-keys/proposal.md), but only when the project has the same key and the team wants to go on with that numbering. A team that wants a fresh start (`OT-1` for what was `WEB-4711`) loses the old name: nothing on the task finds it, and an assistant asked about `WEB-4711` finds nothing.

`task.origin` does not fill this gap. It says where a task came from, one value for mails, pages and issues as well as imports; a person can remove it; CSV and generic JSON imports set none; and it is content, so the server cannot look it up on an encrypted account.

## What Changes

- **A task can have a legacy ID**: `task.legacy_id`, the ID it had in another tool, as text. It is written once and never changes.
- **An import asks what to do with the original IDs**: use them as task keys (as today, the default), or keep them as legacy IDs while OpenTodo gives its own numbers.
- **A legacy ID opens the task like its key does**: over MCP, the REST API and `ot`, in the search, and at `/task/WEB-4711`. A key always wins over a legacy ID, and an ID on several tasks opens none of them; the search lists them all.
- **Assistants are told so**: the server's instructions and the task arguments of the tools name all three ways, and results carry the legacy ID.
- The task page shows it, and the readable CSV export has a `legacy_id` column that the import reads back.

Out of scope:
- Several legacy IDs on one task, and the name of the tool each came from.
- Editing or removing a legacy ID in the app.
- Looking up `origin`: tasks imported before this change get no legacy ID, but an API client can set one.

ROADMAP: part of the `task-keys` row. Nothing here is **BREAKING**: one additive op field, one partial index, no environment variable, no dependency.

## Capabilities

### New Capabilities

- `legacy-ids`: the field, how it is resolved, and where it shows.

### Modified Capabilities

- `data-import`: the choice for original IDs, and where each format's comes from.
- `http-api`: task routes accept a legacy ID.
- `mcp-server`: task arguments accept a legacy ID; results carry it.

## Impact

- `internal/sync` (field, check, lookup), `internal/store/migrations` (index), `internal/httpapi`, `internal/agenttools`, `internal/mcp`, `internal/importer`, `internal/cli` (one import flag).
- `web/src/lib` (lookup, copy across sharing scopes, readable export), `web/src/app` (import, task page, palette).
- Docs: `task-keys.md`, `import.md`, `api.md`, `mcp.md`, `sync.md`, `e2ee.md`.
- Merge class: **sensitive**.
