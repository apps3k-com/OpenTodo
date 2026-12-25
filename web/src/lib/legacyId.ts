// Legacy IDs (OpenSpec change legacy-ids): the ID a task had in another tool. It
// names the task after the keys, as long as one task has it. The Go twin is
// ResolveTaskRef in internal/sync.
import { taskByKey } from './taskKey'
import type { Project, Task } from './types'

type Named = Pick<Task, 'id' | 'project_id' | 'numbers' | 'deleted_at' | 'copied_from' | 'legacy_id'>

/** The live tasks with this legacy ID, in any case. */
export function tasksByLegacyId<T extends Named>(ref: string, tasks: Iterable<T>): T[] {
  const want = ref.toLowerCase()
  return want ? [...tasks].filter((x) => !x.deleted_at && x.legacy_id?.toLowerCase() === want) : []
}

/** The task a name opens: the one whose key it is, else the only one with it as its legacy ID. */
export function taskNamed<T extends Named>(ref: string, tasks: readonly T[], projects: readonly Pick<Project, 'id' | 'key_prefix' | 'past_prefixes'>[]): T | null {
  const keyed = taskByKey(ref, tasks, projects)
  if (keyed) return keyed
  const found = tasksByLegacyId(ref, tasks)
  return found.length === 1 ? found[0] : null
}

/** The tasks a search names: the one whose key it is, then those with it as their legacy ID. */
export function tasksNamed<T extends Named>(ref: string, tasks: readonly T[], projects: readonly Pick<Project, 'id' | 'key_prefix' | 'past_prefixes'>[]): T[] {
  const keyed = taskByKey(ref, tasks, projects)
  return [...(keyed ? [keyed] : []), ...tasksByLegacyId(ref, tasks).filter((x) => x !== keyed)]
}
