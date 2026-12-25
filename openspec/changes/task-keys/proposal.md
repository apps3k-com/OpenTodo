# Task keys

## Why

A task's only name for a machine is its UUID. Nobody types `45dbeb40-787f-4d04-9123-d271413aae0d` in a commit message, a branch name or a prompt, so people paste titles or number tasks by hand. Coding agents already work on OpenTodo tasks through MCP and `ot`; what is missing is a short name that a person, an agent, a commit and a pull request can all use for the same task. Jira and Linear have one (`ENG-123`), and GitHub turns such names into links with [custom autolinks](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/managing-repository-settings/configuring-autolinks-to-reference-external-resources).

Asked for in [#2631](https://github.com/OpenTodoApp/OpenTodo/issues/2631) and its duplicate [#2790](https://github.com/OpenTodoApp/OpenTodo/issues/2790).

## What Changes

- **A project can have a key**, such as `OT`: 2 to 10 characters, `A-Z` then `A-Z0-9`, unique on the server. None by default; a project without one looks and works as today.
- **Every task of a keyed project gets the next number**: `OT-1`, `OT-2`, subtasks and completed tasks included. The server gives the number when it first receives the task. Until then (offline) the task has no key; it never shows a provisional one.
- **A key never changes meaning.** A number is never given to another task of the project, even after the task is purged. A task moved to another keyed project gets a key there and its old key keeps opening it; moved back, it has its first key again. A project whose key changes keeps the old one working. This is how Jira and Linear behave.
- **A key works wherever a task id does**: `/task/OT-12`, search, `GET /api/v1/tasks/OT-12`, the MCP tools' task ids and every `ot` task reference. Task JSON, MCP results and `ot` output carry it.
- **A project can start at another number**, so new tasks follow the ones another tool already numbered.
- **Tasks can come with the key they had**: `POST /api/v1/tasks` takes a `key`, and imports read it from a `key` column (CSV), a `key` attribute (JSON), Linear's `ID` and Vikunja's `identifier` and `index`.
- **GitHub autolinks**: the project's key setting shows the two values GitHub asks for, reference prefix `OT-` and target URL `https://<server>/task/OT-<num>`, each with Copy. OpenTodo never contacts GitHub.

Out of scope:
- Keys for tasks without a project, and one numbering for the whole server (the `T-102` of #2631): the Inbox is where a task waits for its project. A later change can add it with the same ledger.
- Creating the autolink through GitHub's API, and reading commits or pull requests ("Fixes OT-12" completing a task). Both need a connection to GitHub and are changes of their own.
- Turning `OT-12` inside notes and comments into links.
- Keys in CalDAV, the Markdown vault and the Obsidian plugin.
- Changing the number of an existing task: a key never changes.

ROADMAP: adds a row under Next. It builds on `task-origin`, `issue-connections` and `agent-ready-cli`.

Nothing here is **BREAKING**: additive op fields, one new table, no environment variable, no dependency.

## Capabilities

### New Capabilities

- `task-keys`: project keys, task numbers, how a key is resolved, and the GitHub autolink values.

### Modified Capabilities

- `http-api`: task routes accept a key; task JSON carries it.
- `mcp-server`: task arguments accept a key; results carry it.
- `cli-client`: a task reference may be a key.
- `data-import`: the existing profiles keep the key a file names.

## Impact

- `internal/sync`: five schema fields, a numbering step at the end of `Apply`, claim checks in the resolver. `internal/store/migrations`: the ledger table.
- `internal/httpapi`, `internal/agenttools`, `internal/cli`, `internal/importer`.
- `web/src/lib` (resolver, cross-scope move), `web/src/app` (router, task page, palette, project settings).
- Docs: a new `docs/task-keys.md`, `docs/sync.md`, `docs/api.md`, `docs/mcp.md`, `docs/cli.md`, `docs/e2ee.md`, `docs/backups.md`.
- Merge class: **sensitive** (`internal/sync`, `httpapi`, `store/migrations`, `importer`, `web/src/lib` sync code).
