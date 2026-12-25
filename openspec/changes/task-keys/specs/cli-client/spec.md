## ADDED Requirements

### Requirement: Task keys in the CLI
Every `ot` command that takes a task reference SHALL accept a task's key, current or past and in any case, before it tries an id or id prefix. Lists and `ot task show` SHALL print the key of a task that has one, and `--json` SHALL carry `key`. `ot project add` and `ot project edit` SHALL take `--key`, where `none` clears it.

#### Scenario: Show by key
- **WHEN** a person runs `ot task show ot-12`
- **THEN** it prints the task `OT-12`

#### Scenario: Complete by key
- **WHEN** a person runs `ot done OT-12`
- **THEN** that task is completed

#### Scenario: Unknown key
- **WHEN** no task they can see has the key `OT-999`
- **THEN** the command says no task matches `OT-999` and exits as for any unknown reference
