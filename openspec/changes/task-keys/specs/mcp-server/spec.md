## ADDED Requirements

### Requirement: Task keys in tools
Every tool argument that takes a task id SHALL accept the task's key, current or past and in any case. Every task in a tool result SHALL carry `key` when it has one, on encrypted accounts too. `search_tasks` SHALL return the task first when the query is one of its keys. `list_projects` SHALL carry each project's `key_prefix`, and `create_project` and `update_project` SHALL accept it. A key outside the token's workspaces or excluded projects SHALL be reported as not found.

#### Scenario: An agent is told a key
- **WHEN** a person asks an assistant to work on OT-12 and it calls `get_task` with `{"id":"OT-12"}`
- **THEN** the result is that task, with its `id` and `"key":"OT-12"`

#### Scenario: Complete by key
- **WHEN** an assistant that may write calls `complete_tasks` with the key `OT-12`
- **THEN** that task is completed

#### Scenario: Outside the token's reach
- **WHEN** a token limited to one workspace names a key of a project in another
- **THEN** the tool reports that the task was not found
