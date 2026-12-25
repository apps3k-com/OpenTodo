## ADDED Requirements

### Requirement: Legacy IDs in tools
The server's instructions SHALL say that a task can be named by its id, its key or its legacy ID. Every tool argument that names a task by key SHALL take a legacy ID too, and its description SHALL say so. When several tasks the assistant may see have it, the call SHALL be refused with their ids and nothing SHALL change. A task in a result SHALL carry its legacy ID, marked as text written by people. A task in a project kept away from assistants SHALL neither be found nor counted.

#### Scenario: Complete by the old name
- **WHEN** an assistant calls `complete_tasks` with `WEB-4711`, the legacy ID of `OT-3`
- **THEN** `OT-3` is completed

#### Scenario: Search
- **WHEN** an assistant calls `search_tasks` with `WEB-4711`
- **THEN** the task with that legacy ID comes first, completed or not

#### Scenario: A new id that is a legacy ID
- **WHEN** an assistant creates a project with the chosen id `12` and a task has the legacy ID `12`
- **THEN** the project gets the id `12` and the task is untouched
