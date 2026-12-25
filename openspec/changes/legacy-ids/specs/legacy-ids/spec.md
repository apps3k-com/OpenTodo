## ADDED Requirements

### Requirement: Legacy ID of a task
A task SHALL be able to carry one legacy ID, the ID it had in another tool: 1 to 200 characters without spaces, control characters or any of `" \ < > &`. Once set it SHALL never change and SHALL never be removed; the same value written again SHALL be accepted. A copy that a move to another sharing scope makes SHALL keep it; a duplicate, an occurrence record and a split series SHALL NOT.

#### Scenario: Changing it
- **WHEN** a device or an API client writes `WEB-2` or null as the legacy ID of a task that has `WEB-1`
- **THEN** the write is refused and the task keeps `WEB-1`

#### Scenario: Moved to a shared project
- **WHEN** a task with the legacy ID `WEB-1` moves to a project shared with others
- **THEN** the task there has the legacy ID `WEB-1`, and `WEB-1` opens it

### Requirement: Find a task by its legacy ID
Wherever a task key names a task, a legacy ID SHALL name it too, in any case of A-Z. A task's own id SHALL come first, then a key, current or earlier, then a legacy ID. A legacy ID SHALL open a task only when exactly one live task that the reader can see has it, or, with no live one, exactly one in the Trash. A search for it SHALL list every such live task first, after the task whose key it is.

#### Scenario: Both names
- **WHEN** the task `OT-3` has the legacy ID `WEB-4711`
- **THEN** `OT-3`, `WEB-4711` and `web-4711` all open it

#### Scenario: Two tasks with one ID
- **WHEN** two live tasks have the legacy ID `12`
- **THEN** `12` opens neither, and a search for `12` lists both first

#### Scenario: The ID reads like a key
- **WHEN** a task has the legacy ID `OT-7` and another task has the key `OT-7`
- **THEN** `OT-7` opens the one with the key, and a search lists it first and the other second

#### Scenario: Someone else's task
- **WHEN** two tasks have the legacy ID `12` and the reader can see one of them
- **THEN** `12` opens that one, and nothing tells of the other

### Requirement: Show the legacy ID
The task page SHALL show a task's legacy ID beside its facts, where a click copies it, and nothing for a task without one. The readable CSV export SHALL have it in the column `legacy_id`.

#### Scenario: Task page
- **WHEN** a person opens a task with the legacy ID `WEB-4711`
- **THEN** the facts column shows **Legacy ID** with `WEB-4711`
