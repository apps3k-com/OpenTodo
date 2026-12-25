# Design: legacy IDs

### D1. A field of its own, not `origin`

`task.legacy_id` is null or a text of 1 to 200 characters without spaces, control characters or any of `" \ < > &`. The longest IDs we import (Microsoft To Do) have about 150. The refused characters are never part of an ID, and leave no room for a sentence in a value an assistant reads.

- **Alternative: `origin.id`.** Rejected: origin can be removed and replaced, holds one source of any kind, is absent for CSV and JSON, and is ciphertext on encrypted accounts. The planner reads it, though: for most apps it already holds the original ID.
- **Alternative: a custom field.** Rejected: it can be edited, belongs to one project, and no client knows its meaning.

### D2. Written once

The resolver refuses a value that differs from a stored one, null included (`legacy_id_set`; 400 over REST), as `occurrence_date` and `split_from` do. A task without one can be given one later, so a script can add them to tasks that were imported earlier.

A move to another sharing scope copies the task, so the copy gets the ID and the original is deleted. **Duplicate**, occurrence records and split series do not get it: they are new tasks.

### D3. Not content

The server must read it to find it for an assistant or an API client, as with keys. On an encrypted account it is therefore stored in plaintext like a key and `position`. `docs/e2ee.md` lists it. Original IDs can hint at the former tool and project, no more: D1 leaves no room for text. Someone who does not want that leaves the import's default.

### D4. What a name opens

Wherever a task is named, in this order:

1. the task's own `id`,
2. a task key, current or earlier (task-keys D7),
3. a legacy ID, ignoring the case of A-Z.

Legacy IDs are not unique: two tools both had a task `12`, and a file can be imported twice. So step 3 opens a task only when exactly one live task the caller can see has the ID (or, with no live one, exactly one in the Trash). With several, REST answers `409 ambiguous_id` and a tool refuses the call; both name the tasks' ids, so the caller can ask or choose. Nothing guesses: the next call may complete or delete the task.

A legacy ID can read like a key someone else's task has now: after an import into a project with the key `OT` and fresh numbers, the old `OT-7` and the new `OT-7` are different tasks. The key wins everywhere, because keys are in commits and links from today on, and what a key opens must not depend on a later import. The import preview says so per prefix, and `search_tasks` and the palette list both, the key's first.

- **Alternative: the legacy ID wins**, or the call is refused. Rejected: an import would break the project's existing links, or make keys unusable.
- **Alternative: a separate `legacy_id` argument on every tool.** Rejected: each argument costs every conversation tokens, and people do not say which kind of ID they mean.

Only tasks the caller can see count, so an ambiguity never tells of others' tasks; for an assistant, tasks in projects kept away from it do not count either.

A tool takes legacy IDs only in arguments that name a task: any text can be one, so in a tool whose `id` is a project's or a chosen new id nothing is looked up.

The lookup uses a partial index on the lower-cased text, `scope_fields(lower(json_extract(value, '$'))) WHERE entity = 'task' AND field = 'legacy_id'`, so tasks without one cost nothing.

### D5. Import

The option `taskIds` is `keys` (default) or `legacy`. `keys` is unchanged (task-keys D11). With `legacy` no row takes a number and the project numbers the tasks itself, if it has a key.

The original ID of a row, the first of:

1. the `legacy_id` column (CSV) or attribute (JSON), which is kept with either choice,
2. what the source shows people: the `key` column or attribute, Linear's `ID`, Vikunja's identifier and index, a linked issue's ID (Super Productivity),
3. the ID the source stores: the `id` column or attribute, or the one the importer already keeps as the task's origin.

IDs that an importer makes up have no meaning elsewhere and are left out: Todoist's CSV backup has no IDs, OmniFocus's are positions, and checklist items have only their parent's.

The preview says how many tasks arrive without one, which IDs name several tasks (D4), and which read like a key in use. A text that is no legacy ID (D1) is dropped with a warning on its row. The default stays `keys`, so no existing import changes.

### D6. Interface

- Import: one more select among the options, **Original IDs**: **Use as task keys** / **Keep as legacy IDs**. Not for an OpenTodo export, which carries both.
- Task page: a **Legacy ID** row under the task key in the facts column, which copies on click. Not under the title and not in lists: it is for looking up, not for daily use.
- Search: tasks with that legacy ID come right after the one whose key it is.
- `/task/<legacy ID>` works for IDs shaped like a key, so a GitHub autolink for an old prefix keeps working.
