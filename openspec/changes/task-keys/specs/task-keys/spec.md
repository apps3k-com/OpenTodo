## ADDED Requirements

### Requirement: Project key
A project SHALL have an optional key, none by default: 2 to 10 characters, a letter `A-Z` followed by `A-Z` or `0-9`, entered in any case and stored in upper case. `GH` SHALL be refused. The owner and admins of the project SHALL be able to set, change and clear it, as an operation like any other project field, offline included. A key, current or past, SHALL belong to one project on the server; an operation that sets a key of another project SHALL be refused with `key_taken` without naming that project, and the device SHALL return to the server's value, so every device converges on one owner of each key. A project's keys SHALL become free only when the project is purged or its account is deleted. A project without a key SHALL look and behave as before.

#### Scenario: Set a key
- **WHEN** the owner of "OpenTodo" sets the key `ot`
- **THEN** the project's key is `OT` on every device after the next sync

#### Scenario: Taken
- **WHEN** Ana's project has the key `OT` and Ben, who cannot see it, sets `OT` on his project
- **THEN** the change is refused with `key_taken`, Ben is told the key is taken and not by whom, and his project keeps the key it had

#### Scenario: Two devices offline
- **WHEN** two devices set `OT` on two different projects while offline and then both sync
- **THEN** the project whose change reached the server first has `OT`, and the other device shows its project's earlier value and says the change was refused

#### Scenario: A deleted project
- **WHEN** the project with the key `OT` is in the Trash
- **THEN** no other project can take `OT`, and one can once the project is purged

#### Scenario: Not a valid key
- **WHEN** someone enters `O`, `1OT`, `O-T`, `GH` or eleven letters
- **THEN** it is refused with the rule it breaks

#### Scenario: Not allowed
- **WHEN** an editor or viewer of a shared project sets its key
- **THEN** the change is refused with `forbidden`

### Requirement: Task numbers
The server SHALL give each live task of a project with a key the next number of that project, starting at 1 or at the project's start number, when it first stores the task there. Subtasks and completed tasks SHALL get their own; an occurrence record of a recurring task SHALL get none. The task's key SHALL be the project's key, a hyphen and the number without leading zeros. A number SHALL be given once per project and never to another task, also after the task is purged. When a project gets its first key, its live tasks SHALL be numbered in order of creation. A device SHALL never make up or predict a number.

#### Scenario: New tasks
- **WHEN** a project with the key `OT` and 11 numbered tasks receives a new task
- **THEN** the task is `OT-12` on every device, the one that created it included, after that exchange

#### Scenario: Created offline
- **WHEN** a person adds a task to the project while offline
- **THEN** the task shows no key, and shows one after the next sync

#### Scenario: Two devices add offline
- **WHEN** two devices each add a task offline and then sync
- **THEN** the two tasks get two different numbers in the order they reached the server, and neither number changes later

#### Scenario: An existing project
- **WHEN** a project with 30 tasks, 10 of them completed, gets the key `OT`
- **THEN** they are `OT-1` to `OT-30` from the oldest to the newest

#### Scenario: A purged task
- **WHEN** `OT-12`, the newest task, is deleted and purged and another task is added
- **THEN** the new task is `OT-13`

#### Scenario: Recurring task
- **WHEN** the recurring task `OT-5` is completed for today
- **THEN** the series stays `OT-5` and the completed occurrence has no key

### Requirement: Start number
A project SHALL have an optional start number, a whole number from 1 to 100,000,000, which its owner and admins can set and clear with or after its key. The next number SHALL be one above the highest the project has given, or the start number when that is higher. A start number SHALL never change a number already given nor make one be given again. The key's setting SHALL say when a start number has no effect because a task already has it or a higher one.

#### Scenario: A project from another tool
- **WHEN** a project without tasks gets the key `OT` and the start number 1235
- **THEN** its first new task is `OT-1235`

#### Scenario: A project with tasks
- **WHEN** a project with 3 tasks gets the key `OT` and the start number 100 at once
- **THEN** they are `OT-100` to `OT-102` from the oldest to the newest

#### Scenario: Too low
- **WHEN** the newest task is `OT-40` and the start number is set to 10
- **THEN** the setting says that `OT-40` exists, and the next task is `OT-41`

#### Scenario: Not allowed
- **WHEN** an editor of a shared project sets its start number
- **THEN** the change is refused with `forbidden`

### Requirement: Import tasks with their keys
An import SHALL give each task the key the file names for it, in the `key` column of a CSV file, the `key` attribute of generic JSON, Linear's `ID` or Vikunja's project `identifier` and task `index`, where that key is free. A key's project SHALL be the person's live project that has it; when no project has it, the project that receives most of those tasks, has no key and whose key the person may set SHALL get it, with a start number above the highest one in the file. A task in another project SHALL be opened by its old key and SHALL NOT show it. No task SHALL lose or change its key through an import. The preview SHALL say which project gets which key, and SHALL name every key that is not kept with the reason; those tasks SHALL be imported all the same.

#### Scenario: CSV with keys
- **WHEN** a person imports a CSV whose rows of the new project "App" have the keys `OT-7` and `OT-1234` and one row has none
- **THEN** "App" has the key `OT`, the tasks are `OT-7` and `OT-1234`, and the third is `OT-1235`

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
- **WHEN** a file has 5 tasks with `ENG` keys in "Web" and 2 in "Ops"
- **THEN** "Web" has the key `ENG`, and the 2 tasks in "Ops" are opened by their `ENG` keys and do not show them

#### Scenario: Not a key
- **WHEN** a row's key is `1234`
- **THEN** the row says so and the task is imported without it

### Requirement: A key keeps naming its task
Every key a task has had SHALL keep resolving to it. A task moved to another project with a key SHALL get a key there; moved back, it SHALL have its earlier key again. This SHALL hold for a move between projects shared with different people, which makes a copy: the earlier keys SHALL resolve to the copy while the original is deleted, and to the original while it is live. A changed or cleared project key SHALL keep resolving and stay reserved for that project. A task without a number in its current project SHALL show no key, so a device never shows a key that is not the task's.

#### Scenario: Moved to another project
- **WHEN** `OT-12` is moved to a project with the key `WEB`
- **THEN** it shows a `WEB` key, and `OT-12` still opens it

#### Scenario: Moved while offline
- **WHEN** `OT-12` is moved to the `WEB` project offline
- **THEN** it shows no key until the next sync, never `WEB-12` or `OT-12`

#### Scenario: Moved to a project without a key
- **WHEN** `OT-12` is moved to a project without a key
- **THEN** it shows no key, and `OT-12` still opens it

#### Scenario: Moved into a shared project
- **WHEN** `OT-12` is moved from a personal project into a project shared with others
- **THEN** `OT-12` opens the task in the shared project, and after Undo it opens the original again

#### Scenario: Moves on two devices
- **WHEN** two devices move `OT-12` offline to the projects `WEB` and `APP`, both keyed, and sync
- **THEN** every device shows it in the project of the later move with that project's key, and every key it was given opens it

#### Scenario: The project's key changes
- **WHEN** the key `OT` is changed to `OPEN`
- **THEN** the task `OT-12` shows `OPEN-12`, `OT-12` still opens it, and no other project can take `OT`

### Requirement: Restored servers
After a restore from a backup, a device that sends its data again SHALL keep the keys it holds wherever the restored server has not given them to something else. The server SHALL accept a key or number from a device only when it is free or already belongs to that project or task, only in a project whose tasks the sender may write, at most 10,000 above the count of numbers the project has given or above its start number, or at most 100,000,000 from its owner and admins, at most 100 numbers per task and at most 20 keys per project. It SHALL drop every other entry and give the device its own list back.

#### Scenario: Restore, then sync
- **WHEN** the server is restored to a moment before `OT-12` was created and a device that has it syncs first
- **THEN** the task is `OT-12` again

#### Scenario: An invented number
- **WHEN** a device sends a number that belongs to another task
- **THEN** the task does not get it, the other task keeps it, and the device returns to the server's value

### Requirement: Open and find a task by its key
`/task/<key>` SHALL open the task for a person who can see it, in any case (`ot-12`), after sign-in when needed, and offline when the device holds the task. A new task whose id reads as a key of a project on the server SHALL be refused, and a task that already has such an id SHALL answer to it before any key. A key that does not exist and one the person may not see SHALL give the same "not found" page. Search SHALL list the task first when the query is one of its keys. The task page SHALL show the key under the title and with the task's project and section, and copy it on request. The timeline SHALL show it beside the title, for tasks with and without dates.

#### Scenario: A link from GitHub
- **WHEN** a signed-in person opens `https://todo.example.org/task/OT-12`
- **THEN** the task's page opens

#### Scenario: Offline
- **WHEN** the same link is opened offline on a device that holds the task
- **THEN** the task's page opens

#### Scenario: Someone else's task
- **WHEN** a signed-in person who cannot see `OT-12` opens the link
- **THEN** they get the page for a task that does not exist

#### Scenario: Search
- **WHEN** a person searches for `ot-12`
- **THEN** that task is the first result

### Requirement: GitHub autolink values
Where a project's key is set, OpenTodo SHALL show the reference prefix (`OT-`) and the target URL (`<server address>/task/OT-<num>`) for a numeric custom autolink in a GitHub repository, each with a way to copy it. OpenTodo SHALL send nothing to GitHub.

#### Scenario: Copy the values
- **WHEN** the owner of a project with the key `OT` on `https://todo.example.org` opens the key's setting
- **THEN** it offers `OT-` and `https://todo.example.org/task/OT-<num>` to copy

#### Scenario: A commit message
- **WHEN** those values are saved as a numeric autolink and a commit message reads "Fix sync (OT-12)"
- **THEN** GitHub links `OT-12` to `https://todo.example.org/task/OT-12`

### Requirement: Keys on encrypted accounts
On an account with end-to-end encryption, keys and numbers SHALL work the same and SHALL be stored readable by the server. The key's setting SHALL say so there.

#### Scenario: Encrypted account
- **WHEN** a person with end-to-end encryption opens the key's setting
- **THEN** it says the server can read the key, and tasks get numbers as on any account
