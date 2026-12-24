## Context

Facts this design rests on:

- **Sync.** A device writes offline and the server merges field by field. Two offline devices cannot both know the next free number, so only the server can give one. A pull skips ops of the asking device but not those of `server:<boot id>`, so a number the server writes reaches the device that created the task.
- **Moves.** Within one sharing scope a move is a `project_id` op. Into another scope the client copies the task under a new id and tombstones the original (`moveTaskAcrossScopes`).
- **GitHub** ([guide](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/managing-repository-settings/configuring-autolinks-to-reference-external-resources), [REST](https://docs.github.com/en/rest/repos/autolinks), read 2026-12-24). An autolink is a reference prefix plus a target URL that must contain `<num>`. `<num>` is digits only, or `A-Z`, `0-9` and `-` when alphanumeric. Prefixes of one repository may not overlap (`TICKET` and `TICK`). `GH-26` is GitHub's own. Autolinks work in conversations, commit messages and release descriptions, not in files of the repository or wikis.
- **Jira** ([space keys](https://support.atlassian.com/jira-cloud-administration/docs/edit-a-projects-details/), [moved issues](https://support.atlassian.com/jira/kb/moved-issues-no-longer-redirect-from-previous-issue-key-or-url-in-jira/)): at least two characters, starting with an uppercase letter, uppercase letters and digits. A moved issue gets a new key; all earlier keys redirect. A changed space key keeps working and stays reserved.
- **Linear** ([issues](https://linear.app/docs/creating-issues)): numbers are consecutive in creation order. A moved issue gets a new id; old ids and URLs keep resolving.

## Goals / Non-Goals

**Goals:** one short name per task that never comes to mean another task, works with GitHub autolinks as they are, and costs nothing to people who do not use it.

**Non-Goals:** see the proposal's out of scope.

## Decisions

### D1. The server gives numbers, in the batch that brings the task

At the end of `Apply`, inside its transaction, each task the batch touched that is live, is in a keyed project and has no number there gets the next one. The server writes it as an op (device `server:<boot id>`, `ServerTS`), so it syncs, reaches webhooks with the creation, and appears in the REST response of the request that created the task.

- **Alternative: the device picks a number and the server renumbers a clash.** Rejected: a key seen, copied or committed could change afterwards.
- **Alternative: blocks of numbers reserved per device.** Rejected: gaps, numbers out of order, and an offline device still runs out.
- **Alternative: a short hash of the UUID (`OT-7F3K`), known offline.** This is the serious one: no server step at all. Rejected because it is not what people asked for, is harder to say and remember, and needs GitHub's alphanumeric mode, which also links `OT-anything`.

`task-created-by` D3 refused to add server ops to a device's batch because the device could write that value itself. Here it cannot.

### D2. Data model

Additive op fields, none of them content:

| Entity | Field | Kind | Written by |
| --- | --- | --- | --- |
| project | `key_prefix` | nullable string, default null | owner and admins |
| project | `key_start` | nullable whole number from 1 to 100,000,000, default null | owner and admins |
| project | `past_prefixes` | string list, default `[]` | server |
| task | `numbers` | string list of `"<project id>:<n>"`, default `[]` | server |
| task | `copied_from` | nullable string (task id), default null | the client, in the batch of a cross-scope move |

A task's key is derived, never stored: the last `numbers` entry of its current project plus that project's `key_prefix`. So an offline move never shows a wrong key (no entry for the new project means no key yet), a move back shows the first key at once, and a changed prefix rewrites no task.

- **Alternative: a stored string `key: "OT-12"`.** Rejected: an offline move would show the old project's key, and a changed prefix would rewrite every task.

Table `task_numbers(id, project_id, number, task_id)` (migration 0086) is the ledger: the next number is one above the highest given, or the project's `key_start` when that is higher. Rows survive the purge of a task, which is what stops reuse. `project_prefixes(prefix PRIMARY KEY, project_id, current)` holds current and past prefixes. Both are cleared only with the account, or when the project itself is purged from the Trash: its key is then free again, as in Jira, and an old link could then open another project's task. The guide says so.

### D3. Who gets a number

Every live task of the project: open, completed, subtasks. Not an occurrence record (`series_id` set): it is one date of its series and shows no key. Tasks in the Trash get one when they are restored.

Setting a key on a project with tasks numbers them in the same transaction by `created_at`, then id. One op per task. 10,000 tasks take 1.2 s (`BenchmarkKeyBackfill`), once in a project's life, so there is no chunking.

`key_start` is for a project that was numbered elsewhere before: with 501, new tasks and the ones already there without a number are `OT-501` onward, and 1 to 500 stay free for tasks that are brought over with their key. It is a lower bound, not a counter: below the highest number given it changes nothing, so it can never make a number come back, and the dialog says so instead of saving silently.

### D4. Moves and changed prefixes keep old keys working

- Same scope: the entry of the old project stays in `numbers`; an entry for the new project is added.
- Another scope: the copy carries `copied_from`. When the author may delete the original, the server gives the copy the original's entries behind the original's own, plus a new number. While the original is live it answers to them, being the one the number was first given to; once it is deleted the copy does. A copy that showed a number whose original came back (a restore from the Trash) gets a new one and so may hold two of one project: the last one shows. An ordinary Duplicate never sets `copied_from`.
- `key_prefix` changed or cleared: the old prefix joins `past_prefixes` and stays reserved for the project, which may take it back. A cleared key hides keys; setting one again continues the count.

- **Alternative: the task keeps its first key for life, whatever project it is in.** Simpler to state and literally immutable. Rejected: `OT-12` inside the project `WEB` misleads, lists mix prefixes, and it is not how Jira or Linear work. References in commits are equally safe either way.

### D5. Prefix rules

`^[A-Z][A-Z0-9]{1,9}$`, stored in upper case. `GH` is refused: GitHub links `GH-12` to its own issue 12. The reference prefix always ends in `-` and the key never contains one, so no two project keys can overlap as GitHub defines it (`OT-` is not the start of `OTA-`).

Unique on the server, because `/task/OT-12` names no owner and two people may later share projects. A taken key is refused with `key_taken` and does not say by whom. That tells an account that some project uses the key; accepted, as with any server-wide name.

- **Alternative: unique per account.** Rejected: joining a shared project could make a key someone already committed ambiguous.

`key_prefix` is an ordinary op, so it can be set offline. If it turns out to be taken, the device gets its old value back and the usual notice for a refused change.

### D6. Devices may repeat numbers, not invent them

After a restore from a backup, devices re-send every field they hold (log generation), `numbers` included. So a device's op for `numbers` or `past_prefixes` is a claim, entry by entry: what is free, or its own already, becomes the entity's; the rest is dropped and the device gets the server's list back, as for any value the server corrects. Refusing the whole op would lose the good entries with the bad one. Only numbers of projects whose tasks the author may write can be claimed, so nobody can take numbers of a project they only read. A number an editor claims may be at most 10,000 above the count of the project's numbers (the count, so that claims cannot climb in steps) or above its `key_start`, whichever is further. The owner and admins may claim up to 100,000,000, as they can start the project there anyway: a tracker that ran for years has high numbers and gaps. That leaves 899,999,999 numbers above. Further, a task claims or inherits at most 100 numbers, and a project holds at most 20 keys, earlier ones included. So one bad client cannot burn a project's range, take every short key of the server in one request, or make every member download huge lists.

Known limit: a task created after the backup may meet its number already given to a newer task, and then gets a new one. `docs/backups.md` says so.

### D7. One resolver, key before id

`lib/taskKey.ts` and `internal/taskkey` parse `^[A-Za-z][A-Za-z0-9]{1,9}-[1-9][0-9]{0,8}$`, ignoring case, against shared vectors (`docs/contracts.md`). Lookup: prefix, current or past, to project; project and number to the live task. The device looks in local data first and asks the server only when it finds nothing. Entity ids may be any 64 characters, so a member could name a task `OT-12` to catch what is meant for someone's task: a new task whose id reads as a key of a registered project is refused. Refusing the shape itself would break clients that name tasks `task-1`. A task that had such an id before the project's key keeps it, and the id wins over the key, so a write by id never lands on another task.

A key the caller may not see answers exactly like one that does not exist.

### D8. `/task/OT-12`, not a new route

The existing task address already has sign-in, the app banner, the phone apps' link handling, `?complete` and comment anchors. The page replaces the address with the task's id address once resolved, so history and Copy link stay as they are.

GitHub needs numeric autolinks: prefix `OT-`, target `https://<server>/task/OT-<num>`.

### D9. Interface

The key is off until someone sets it, so the core's screens do not change for anyone else ("the core stays simple"). It is a project setting rather than a workspace feature switch: a switch would only hide a field that is already empty.

A screen's new layout is the maintainer's choice first. `Proposals/task-keys` in the workbench draws:

- **A**: the key on the task page only, faint under the title, so the title stays level with its checkbox; click copies it.
- **B** (recommended, and what this branch builds): A, plus the key in rows of keyed projects. An agent's user reads keys off a list. In a list it stands beside the title, because a meta line of its own would make every row of such a project taller; on cards, detailed rows and phone rows it is the first, faint item of the meta line, and in the columns layout too, whose title column is narrow. Known cost: a phone row with no other fact gets that line for its key (60 px instead of 48 px).
- In both, the task page's facts column lists the key with the project and the section, and the timeline shows it after the title, faint, where rows without dates have nothing else to be named by (asked for by the person who tested B). The phone's task page keeps the one place under the title.
- The project's **Key** setting, with the start number beside the key, with the two GitHub values under it once a key is set.

Budget: no new chrome row, destination, scroll region or shortcut. The task page's facts column adds one row; in B a row's meta stays within `MAX_ROW_META_ITEMS` (5), the key counting as one. Command palette: **Copy task key**.

### D10. Encrypted accounts

Keys and numbers are plaintext like `position`: the server must check and count them. A key can hint at a project's name, so the setting says so on an encrypted account, and `docs/e2ee.md` lists both.

### D11. Import and export

The export carries the fields. An import keeps a key and its numbers when they are free on the target server; otherwise the project arrives without a key and the preview says so.

Files of other tools name a task by its whole key (`OT-1234`), so an import never has to guess which project a number belongs to. Per prefix in the file:

- It is a live project's of the person: the tasks take their numbers there. A task that the file puts in another project keeps its old key as a link to it (as after a move) and shows its own project's.
- No project has it: the tasks arrive without it, exactly as before this change, and the preview says which key to set first. An import never gives a project a key, so no existing import changes by itself, and the person decides which project takes the old numbers.
- It is another project's: the tasks arrive without it and the preview says so. A deleted project holds its key until it is permanently deleted.

A number that a task already has is not given twice; the row says so. When that task is in the Trash and has no other number, the imported one replaces it (`copied_from`, D4): importing a file again after **Undo import** gives the same keys. Tasks with a key are written before those without, so a new number never takes one the file still brings.

This adds no format and no importer: the key is one more field of the rows that the existing profiles read, and one pass of the shared planner, so preview, duplicates and Undo are those of every import. An app without a profile (Jira, for example) is not special-cased in the generic CSV; it would get its own profile in its own change, as `docs/contributing/add-an-importer.md` says.

- **Alternative: a plain number column plus the project's key.** Rejected: a file with two projects could not say which, and `1234` in a column named `id` already means something else.
- **Alternative: the project that gets most of the tasks takes a free key.** Built first, then dropped: every Linear import would have given a project a key nobody asked for. The cost is one step before the import.
- **Alternative: a field on the import screen asking which project gets the key.** Rejected for now: setting the key on the project already answers it.

### D12. Creating a task with its old key

`POST /api/v1/tasks` takes `key: "OT-1234"` when the task's project has the key `OT`. The same rules apply as to a claim (D6), but nothing is dropped silently: a number that is taken or out of reach is `409 key_taken` and no task is created. `PATCH` cannot change a key. MCP tools do not take one: an assistant adds new work, and each argument costs every conversation tokens.

## Size

No dependency. Expected: about 2 KB gzipped in the web app (measured by `make bundle-budget`), a few tens of KB in the binary, and one ledger row (about 60 bytes) and one op per keyed task. No memory held at runtime.

## Risks / Trade-offs

- **No key while offline.** The person sees the task without one until the next sync. A temporary key would be worse (D1).
- **An older server** refuses the new fields as `unknown_field`; current clients hold and retry them. **An older client** ignores them, and its cross-scope moves lack `copied_from`, so the old key then opens nothing once the original is in the Trash.
- **GitHub's matching** of `OT-12` inside longer words (`BOT-12`) and of lower case is not documented. Task 7.2 tests it on a real repository before the guide says anything about it.
- **Autolinks need** GitHub Pro, Team or Enterprise according to GitHub's guide; the guide links there.

## Migration Plan

One migration adds two empty tables. No project has a key afterwards. Rolling back leaves unknown ops in the log, which older servers ignore on read.

## Open Questions

- A or B in D9: the choice is the OpenTodo maintainers', when the change is offered to them. Taking A means removing the key from the rows only.
