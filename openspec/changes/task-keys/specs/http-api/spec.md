## ADDED Requirements

### Requirement: Task keys on the API
Each `/api/v1/tasks/{id}` route SHALL accept a task's key, current or past and in any case, in place of its id. Task JSON SHALL carry `key` (string or null) and `past_keys` (list of the earlier keys whose project the caller can see), both read-only except that a create MAY give `key`. A create with a `key` SHALL give the new task that number when the key is the current one of the task's project and the number is free, and SHALL otherwise create nothing. Project JSON SHALL carry `key_prefix` and `key_start`, writable by the owner and admins through the project's create and update routes. The answer SHALL describe the task by its id. A request limited to workspaces SHALL resolve keys only inside them.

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
- **WHEN** a caller sends a `past_keys` or `numbers`, or in an update a `key`, other than the task's current value
- **THEN** the response is 400 `invalid_input` and nothing changes

#### Scenario: Created with its old key
- **WHEN** a caller creates a task with `"key":"OT-1234"` in the project whose key is `OT`
- **THEN** the 201 response carries `"key":"OT-1234"`

#### Scenario: The old key is taken
- **WHEN** a caller creates a task with a `key` that a task has or had
- **THEN** the response is 409 `key_taken` and no task is created

#### Scenario: A key of another project
- **WHEN** a caller creates a task with a `key` whose project is not the task's
- **THEN** the response is 400 `invalid_input` and no task is created

#### Scenario: Unknown or hidden key
- **WHEN** a caller requests a key that does not exist, or one of a task they cannot see
- **THEN** both responses are the same 404 `not_found`

#### Scenario: Anonymous request
- **WHEN** a request without credentials asks for `GET /api/v1/tasks/OT-12`
- **THEN** the response is 401 `unauthorized`, whether or not the key exists
