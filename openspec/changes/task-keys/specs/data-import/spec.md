## ADDED Requirements

### Requirement: Import tasks with their keys
An import SHALL give each task the key the file names for it, in the `key` column of a CSV file, the `key` attribute of generic JSON, Linear's `ID` or Vikunja's project `identifier` and task `index`, where that key is free and one of the person's live projects has its prefix. An import of another app's file SHALL NOT give a project a key or a start number; when no project has the prefix, the tasks SHALL be imported as before and the preview SHALL say which key to set first. A task in another project SHALL be opened by its old key and SHALL NOT show it. No task SHALL lose or change its key through an import. The preview SHALL name every key that is not kept with the reason; those tasks SHALL be imported all the same.

#### Scenario: CSV with keys
- **WHEN** the person's empty project "App" has the key `OT`, and a CSV's rows for "App" have the keys `OT-7` and `OT-1234` and one row has none
- **THEN** the tasks are `OT-7` and `OT-1234`, and the third is `OT-1235`

#### Scenario: No project has the key
- **WHEN** a person imports a Linear export with `ENG` identifiers and no project has the key `ENG`
- **THEN** the tasks arrive without keys, no project gets one, and the preview says to give a project the key `ENG` before the import

#### Scenario: Into a project with the key
- **WHEN** the person's project "App" already has the key `OT` and a task `OT-7`, and the file has `OT-7` and `OT-8`
- **THEN** the first row says that `OT-7` is given already and gets the next free number, and the second is `OT-8`

#### Scenario: Someone else's key
- **WHEN** another account's project has the key `OT`
- **THEN** the preview says that the key `OT` is taken, without naming the project, and the tasks arrive without it

#### Scenario: Import again after Undo
- **WHEN** an import of `OT-8` into "App" is undone and the same file is imported again
- **THEN** the new task is `OT-8`

#### Scenario: One key over two projects
- **WHEN** "Web" has the key `ENG`, and a file has 5 tasks with `ENG` keys in "Web" and 2 in "Ops"
- **THEN** the 5 tasks keep their keys, and the 2 tasks in "Ops" are opened by their `ENG` keys and do not show them

#### Scenario: Not a key
- **WHEN** a row's key is `1234`
- **THEN** the row says so and the task is imported without it
