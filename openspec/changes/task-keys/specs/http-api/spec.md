## ADDED Requirements

### Requirement: Task keys on the API
Each `/api/v1/tasks/{id}` route SHALL accept a task's key, current or past and in any case, in place of its id. Task JSON SHALL carry `key` (string or null) and `past_keys` (list of the earlier keys whose project the caller can see), both read-only. Project JSON SHALL carry `key_prefix`, writable by the owner and admins through the project's create and update routes. The answer SHALL describe the task by its id. A request limited to workspaces SHALL resolve keys only inside them.

#### Scenario: Read by key
- **WHEN** a caller requests `GET /api/v1/tasks/ot-12`
- **THEN** the response is 200 with the task, its `id` and `"key":"OT-12"`

#### Scenario: Created with a key
- **WHEN** a caller creates a task in a project with a key
- **THEN** the 201 response already carries its `key`

#### Scenario: Key taken
- **WHEN** a caller sets `key_prefix` to a key of another project
- **THEN** the response is 409 `key_taken` and nothing changes

#### Scenario: Read-only fields
- **WHEN** a caller sends a `key`, `past_keys` or `numbers` other than the task's current value in a task write
- **THEN** the response is 400 `invalid_input` and nothing changes

#### Scenario: Unknown or hidden key
- **WHEN** a caller requests a key that does not exist, or one of a task they cannot see
- **THEN** both responses are the same 404 `not_found`

#### Scenario: Anonymous request
- **WHEN** a request without credentials asks for `GET /api/v1/tasks/OT-12`
- **THEN** the response is 401 `unauthorized`, whether or not the key exists
