---
title: Legacy IDs
summary: Keep the IDs tasks had in another tool beside their new numbers, and find a task by either.
audience: user
section: Guides
specs: [task-management]
screens: []
order: 16
---
# Legacy IDs

<picture><source srcset="images/legacy-ids-dark.webp" media="(prefers-color-scheme: dark)"><img src="images/legacy-ids-light.webp" alt="The fields of the import screen for a file from Linear: Original IDs is set to Keep as legacy IDs."></picture>

A task that comes from another tool can keep the ID it had there, such as `WEB-4711`, beside its own [key](task-keys.md) here. Old commits, documents and people's memory still lead to it.

## Import them

1. In **Settings → Data → Import data**, choose the file.
2. Set **Original IDs** to **Keep as legacy IDs** and choose **Preview**.
3. Read the remarks under the preview, then import.

A project with a key numbers the tasks itself: `WEB-4711` becomes, for example, `OT-3`. To keep the old numbers as keys instead, leave **Use as task keys** and see [Bring numbers from another tool](task-keys.md#bring-numbers-from-another-tool). Which ID each format gives is under [Original IDs](import.md#original-ids).

## Find a task

The legacy ID stands beside the task's facts, where a click copies it. It opens the task like its key does, in upper or lower case:

- in the search,
- for an [assistant](mcp.md#legacy-ids): "Read WEB-4711 and mark it done.",
- over the [API](api.md#legacy-ids) and in [`ot`](cli.md#task-keys),
- as a link, `/task/WEB-4711`, when it looks like a key. A GitHub autolink for the old prefix can point here.

Two cases need care:

- **A key comes first.** If the old `OT-7` and the new `OT-7` are different tasks, `OT-7` opens the new one. The search lists both.
- **An ID that several tasks have opens none of them**, for example `12` from two tools. The search lists them all.

## What stays

A legacy ID never changes and cannot be removed. It moves with the task to another project; a duplicate does not get it.

## With end-to-end encryption

The server finds tasks by their legacy IDs, so it reads them also when your account is [encrypted](e2ee.md). They can hint at the tool and project a task came from. If that is too much, leave **Use as task keys**.
