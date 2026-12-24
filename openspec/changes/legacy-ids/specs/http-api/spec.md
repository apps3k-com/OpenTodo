## ADDED Requirements

### Requirement: Legacy IDs in the API
Task JSON SHALL carry `legacy_id` (null without one). `POST /api/v1/tasks` SHALL accept it, and `PATCH` SHALL accept it only for a task that has none; another value for one that has SHALL be 400 `invalid_input`. Every `/api/v1/tasks/{id}` route SHALL accept a legacy ID. When several tasks the caller can see have it, the answer SHALL be 409 `ambiguous_id` naming their ids, and nothing SHALL change.

#### Scenario: Read by legacy ID
- **WHEN** a client requests `GET /api/v1/tasks/WEB-4711` and one task has that legacy ID
- **THEN** the answer is that task

#### Scenario: Ambiguous
- **WHEN** a client sends `DELETE /api/v1/tasks/12` and two of its tasks have the legacy ID `12`
- **THEN** the answer is 409 `ambiguous_id` with both ids, and both tasks stay
