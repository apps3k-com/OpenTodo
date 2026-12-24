## ADDED Requirements

### Requirement: Priority mapping
The import preview SHALL list the priority levels the file uses as `priorities`, each with its `level`, named as the source app shows it, and the `priority` 1 to 4 its tasks get, or `null` when the level is not recognised. Levels SHALL be told apart ignoring case and listed from the highest proposal to the lowest, unrecognised ones last. The level that means no priority in the source app or that its tasks start with SHALL NOT be listed, and neither SHALL the priorities of an own export; a file without levels SHALL have no `priorities`. At most 20 levels of at most 60 characters SHALL be listed.

`POST /api/v1/import/preview` and `POST /api/v1/import` SHALL accept `priorities` in the options, an object from level to a priority 1 to 4. A chosen priority SHALL apply to every task with that level; a level left out SHALL keep its proposal. An unrecognised level without a choice SHALL be handled as its format says, with a warning or as an error row. A level the file does not use, a priority outside 1 to 4 and a level given twice SHALL be refused with a 400 `invalid_input` error. A choice SHALL NOT change which rows count as already imported.

The Import screen SHALL offer one choice per listed level with the user's own priority names, preview again when one changes, and drop the choices when another file or format is chosen. It SHALL offer Import below the choices, and only once there is a preview. Like every import this needs a connection; the chosen priority is written as an ordinary `priority` operation and converges like any edit.

#### Scenario: Proposal from the source's scale
- **WHEN** a Linear export with issues at Urgent, High, Low and No priority is previewed
- **THEN** `priorities` lists Urgent as 1, High as 2 and Low as 4, and does not list No priority

#### Scenario: Changed level
- **WHEN** the user sets Low to priority 3 and imports
- **THEN** every issue at Low is imported with priority 3 and the others keep their proposal

#### Scenario: A team's own word
- **WHEN** an Asana export has tasks with the priority "Blocker" and the user chooses priority 1 for it
- **THEN** those tasks are imported with priority 1 and without a warning about their priority

#### Scenario: Unrecognised CSV priority
- **WHEN** a CSV has a row with the priority "Blocker"
- **THEN** the preview lists Blocker with `null` and the row as an error, and once a priority is chosen for it the row is `create`

#### Scenario: File without priorities
- **WHEN** a Google Tasks file is previewed
- **THEN** the preview has no `priorities` and the screen shows no choice

#### Scenario: Level not in the file
- **WHEN** a preview request maps the level "Nope", which the file does not use
- **THEN** the response is a 400 `invalid_input` error naming the level, and nothing is written

#### Scenario: No session
- **WHEN** a preview with `priorities` is requested without a session or token
- **THEN** the response is 401 and the file is not read
