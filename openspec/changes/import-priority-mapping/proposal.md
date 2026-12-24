# Choose what an import's priorities become

## Why

Every app has its own priority scale. Linear and Vikunja have five levels, Microsoft To Do and OmniFocus one mark, Asana and Notion whatever the team typed. The importer maps each onto OpenTodo's four with a fixed table, and nobody can change it: Linear's "Low" always ends up as no priority, and an Asana value such as "Blocker" is dropped with a warning on every task. The only way out is to edit the file or the tasks afterwards.

## What Changes

- The import preview lists the priority levels the file uses, by the name the source app shows, with the priority each becomes. Today's tables are the proposal, unchanged.
- Changing one previews the file again with that choice, and the import uses it, as a Notion export's columns already do.
- A level the importer does not recognise is listed too, without a proposal. Until one is chosen, such a row behaves as today: imported without a priority and with a warning, or an error row in a CSV or generic JSON file.
- `POST /api/v1/import/preview` and `POST /api/v1/import` accept `priorities` in the options; the preview answers `priorities`.

Not **BREAKING**: no op field, entity, route, environment variable or dependency. A client that does not send `priorities` gets the same import as before.

## Out of scope

- Changing a default mapping. That includes iCalendar's 4 and 6, which RFC 5545 calls high and low and OpenTodo reads as priority 2: the CalDAV sync shares that table, so it needs a change of its own.
- Apps without priority levels (Things, Google Tasks, Super Productivity) and Trello, whose priority is a custom field and is imported as one.
- Remembering a mapping for the next file, and an `ot import` flag: the terminal has none for a Notion export's columns either.
- The own export, which keeps every task's priority.

ROADMAP.md item advanced: none. This refines the shipped `data-import` capability.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `data-import`: a new requirement "Priority mapping".

## Impact

- **Code:** `internal/importer` (`priorities.go`; each profile names the level it reads), `internal/caldav` (the decoder keeps the written `PRIORITY` beside the mapped one), `web/src/app/ImportScreen.tsx`.
- **Data model, op log, sync:** none. The chosen number is written as the task's `priority`, as before.
