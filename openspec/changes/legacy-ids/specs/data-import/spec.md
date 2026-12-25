## ADDED Requirements

### Requirement: Choose what happens to original IDs
For every format except an OpenTodo export, an import SHALL offer to use the file's original task IDs as task keys (the default) or to keep them as legacy IDs. As legacy IDs, no task SHALL take a number from the file, and a project with a key SHALL number the tasks itself. The original ID SHALL be the one the source shows people (the `key` column or attribute, Linear's `ID`, Vikunja's identifier and index), else the one it stores; an ID the importer made up SHALL NOT be used. The `legacy_id` column of a CSV file and attribute of generic JSON SHALL be kept with either choice. The preview SHALL say how many tasks arrive without a legacy ID, that an ID names several tasks, and that IDs read like the keys of a project the person can see.

#### Scenario: Fresh numbers, old names
- **WHEN** a person imports a Linear export with `ENG-12` and `ENG-15` into a project with the key `OT` and chooses to keep the original IDs as legacy IDs
- **THEN** the tasks are `OT-1` and `OT-2` with the legacy IDs `ENG-12` and `ENG-15`

#### Scenario: IDs that are no keys
- **WHEN** a CSV file has an `id` column with `4711` and no `key` column, and the original IDs are kept as legacy IDs
- **THEN** the task has the legacy ID `4711`

#### Scenario: A source without IDs
- **WHEN** a Todoist CSV backup of 5 tasks is imported with the original IDs as legacy IDs
- **THEN** the tasks arrive without one and the preview says so

#### Scenario: The default
- **WHEN** a person imports a file without touching the choice
- **THEN** the import works as before, and no task gets a legacy ID from a `key` or `id` column
