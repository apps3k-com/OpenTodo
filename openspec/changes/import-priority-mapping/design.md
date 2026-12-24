# Design: import-priority-mapping

## D1. The Notion pattern, for every format

`migration-everywhere` D3 already lets the preview propose a mapping, take a changed one in the options and preview again. This change does the same for priorities instead of adding a second mechanism: `options.priorities` is `{level: 1-4}`, a level left out keeps the proposal, and the job stores the options it ran with.

## D2. Levels carry the source app's names

A profile reports the level by the name a person saw in the app, not the stored code: TickTick's `5` is "High", Vikunja's `5` "DO NOW", Todoist's red flag "p1" (in the CSV and in the API's JSON, which counts the other way). Asana, Notion, Linear, CSV and generic JSON hold the word itself. iCalendar has only numbers, so its levels are "1" to "9". Names are matched ignoring case; the first spelling in the file is shown.

The proposals, checked against each app's documentation on 2026-12-24:

| Source | Levels | Proposal |
| --- | --- | --- |
| [Todoist](https://www.todoist.com/help/articles/set-a-priority-in-todoist-Wy82Jp) | p1, p2, p3 (p4 is the default) | 1, 2, 3 |
| [TickTick](https://developer.ticktick.com/docs/openapi.md) | High, Medium, Low | 1, 2, 3 |
| [Linear](https://linear.app/changelog/2024-07-25-priority-for-projects-and-micro-adjust) | Urgent, High, Medium, Low | 1, 2, 3, 4 |
| [Vikunja](https://github.com/go-vikunja/vikunja/blob/main/frontend/src/constants/priorities.ts) | DO NOW, Urgent, High, Medium, Low | 1, 1, 2, 3, 4 |
| [Tududi](https://github.com/chrisvel/tududi/blob/main/backend/models/task.js) | High, Medium, Low | 1, 2, 3 |
| [Apple Reminders](https://developer.apple.com/documentation/eventkit/ekreminderpriority) | High, Medium, Low | 1, 2, 3 |
| [Microsoft To Do](https://learn.microsoft.com/en-us/graph/api/resources/todotask?view=graph-rest-1.0) | High, Low (normal is the default) | 1, 4 |
| Any.do | High (Normal is the default) | 1 |
| [OmniFocus](https://support.omnigroup.com/documentation/omnifocus/ios/2.9/en/prioritizing-with-flags) | Flagged | 1 |
| [iCalendar](https://www.rfc-editor.org/rfc/rfc5545#section-3.8.1.9) | 1 to 9 | 1–3: 1, 4–6: 2, 7–9: 3 |
| [Asana](https://help.asana.com/s/article/schedule-tasks-based-on-priority?language=en_US), [Notion](https://www.notion.com/help/create-a-database) | the team's own words | High, Medium, Low and the words the profile knows; others none |
| CSV, generic JSON | the file's words | what `priority` accepts today; others none |
| JSON lists | Starred | 1 |

Linear and Vikunja have five levels for four. The proposal keeps the top ones apart and lets "Low" meet "no priority", as the shipped tables do.

## D3. Only levels that say something

The level every task starts at in the source ("No priority", Todoist's p4, Microsoft's normal) is not listed: mapping it would give every task a priority. A file without any level shows nothing. A preview lists at most 20 levels of at most 60 characters, recognised ones first, because a Notion or CSV column can hold free text; other values keep today's behaviour.

## D4. One step after the profiles

A profile sets the proposal and names the level on the row. `Parse` then applies the choices to all rows of all files in an archive, so no profile sees the options. An unrecognised level holds back its warning or row error until that step; the texts are unchanged. Source ids are made before it and never from the priority, so a changed mapping does not defeat duplicate detection.

A choice for a level the file does not use is refused like an unknown Notion column. The client drops the choices when the file, the format or the Notion priority column changes.

## D5. The screen

The choices are a `fieldset` in the preview, below the Notion columns: the pattern the screen already has, one select per level labelled with the source's name, the options named as the person named their priorities.

Import moves from the options into the preview, below the choices and above the rows, because a button that commits comes after what it commits; its progress, result and error show beside it. Before a preview there is only Preview. Drawn as `Proposals/import-priority-mapping`: "A: Import below the choices" (built) and "B: Options folded away", which also hides the six options behind one button. B is a change to the whole screen, so it is left for its own proposal.

No new pattern, no new words, no chrome above a list and no shortcut; the story is `Screens/Import` "Priorities". A choice shows at once and the selects stay enabled while the preview follows, so the keyboard keeps its place; choices made meanwhile share the next preview. Import needs a connection as before.

Data model: none. Image size and memory: no dependency; one small struct per row while a file is read.
