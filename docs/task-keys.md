---
title: Task keys
summary: Give a project a key such as OT, so its tasks are OT-1, OT-2 and so on, to name in commits, pull requests and to coding agents.
audience: user
section: Guides
specs: [task-management]
screens: []
order: 16
---
# Task keys

<picture><source srcset="images/task-keys-dark.webp" media="(prefers-color-scheme: dark)"><img src="images/task-keys-light.webp" alt="The Task key dialog of the project App: the key OT, and the reference prefix and target URL of its GitHub autolink."></picture>

A project can have a key, such as `OT`. Its tasks are then `OT-1`, `OT-2`, `OT-3` in the order they were made: a short name for commits and coding agents.

1. Open the project's menu and choose **Task key**.
2. Type a key of 2 to 10 letters and digits that starts with a letter, and choose **Save**.

The project's owner and admins can set it. Tasks the project already has are numbered at once, oldest first, completed ones and subtasks included. A key belongs to one project on the server. `GH` is not possible, because GitHub links `GH-12` to its own issue 12.

The key stands under a task's title and beside its facts, where a click copies it, and in lists and the timeline. To open a task, type its key in the search or go to `/task/OT-12`, in upper or lower case.

## Bring numbers from another tool

If the tasks had numbers in another tool before:

- **Go on counting.** Type a **Start number** beside the key: with 1235, the next task is `OT-1235`. It must be above every number the project gave.
- **Keep the old keys.** [Import](import.md#task-keys) a file that names each task's key into the project that has this key. `OT-7` stays `OT-7`, and new tasks go on after the highest. A script can send `key` to [`POST /api/v1/tasks`](api.md#task-keys).
- **Start new numbers** and keep the old names beside them, as [legacy IDs](legacy-ids.md).

## What a key promises

- **It never changes.** Renaming, completing or sharing the task keeps it.
- **It is never given to another task**, also after the task is permanently deleted.
- **A moved task gets a new key** in its new project, if that project has one. The old key keeps opening the task, and a task moved back has its first key again.
- **A project's key can change.** `OT` to `APP` makes `OT-12` show as `APP-12`, and `OT-12` keeps opening it. No other project can take the old key.

Two things end the promise: permanently deleting the *project* frees its key, and deleting the account frees all of its keys.

A task added offline has no key until the device syncs, because only the server knows the next number. Each past occurrence of a repeating task belongs to its series and has no key of its own.

## GitHub autolinks

GitHub can turn `OT-12` in commit messages, pull requests, issues and release descriptions into a link to the task. **Task key** in the project's menu shows both values to copy.

1. In the repository on GitHub, open **Settings**, then **Autolink references**, and choose **Add autolink reference**.
2. Choose **Numeric**.
3. **Reference prefix**: `OT-`
4. **Target URL**: `https://todo.example.com/task/OT-<num>`

You need admin rights on the repository and GitHub's Pro, Team or Enterprise plan ([GitHub's guide](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/managing-repository-settings/configuring-autolinks-to-reference-external-resources)). Add one autolink for each project. After changing a project's key, add one for the new key and keep the old one: its links still work.

The link names the task only by its key. Whoever opens it must sign in, and sees the task only if they already could.

## Assistants, the API and `ot`

Coding agents can use the key wherever they need a task's id:

- [MCP](mcp.md#task-keys): "Read OT-12, do it and mark it done."
- [REST](api.md#task-keys): `GET /api/v1/tasks/OT-12`
- [`ot`](cli.md#task-keys): `ot show OT-12`, `ot done OT-12`

## With end-to-end encryption

The server gives the numbers, so it reads a project's key and its tasks' numbers also when your account is [encrypted](e2ee.md). Choose a key that does not say more than you want it to.
