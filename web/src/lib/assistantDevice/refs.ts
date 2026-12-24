// The names of tasks in a call's arguments, as the server's taskArgs replaces them
// (internal/agenttools/taskkeys.go): a task key or a legacy ID becomes the task's id.
import { tasksByLegacyId } from '../legacyId'
import { taskByKey } from '../taskKey'
import type { Project, Task } from '../types'
import { ArgError, type Args } from './args'
import type { Snapshot } from './data'

const KEYS = new Set(['id', 'ids', 'task_id', 'parent_id', 'blocked_by'])
/** The arguments that always name a task, so that any text in them can be a legacy ID. */
const LEGACY: Record<string, readonly string[]> = {
  get_task: ['id'], update_tasks: ['id', 'parent_id'], create_tasks: ['parent_id'],
  complete_tasks: ['ids'], reopen_tasks: ['ids'], move_tasks: ['ids'], schedule_tasks: ['ids'], trash_tasks: ['ids'], set_today_focus: ['ids'],
}

export const projectsOf = (snap: Snapshot) => snap.projList as unknown as Project[]
export const tasksOf = (snap: Snapshot) => snap.tasks as unknown as Task[]

export function resolveRefs(snap: Snapshot, tool: string, args: Args): Args {
  const idOf = (name: string, ref: string, legacy: ReadonlySet<string>): string => {
    if (!KEYS.has(name) || snap.byId.has(ref)) return ref
    const keyed = taskByKey(ref, tasksOf(snap), projectsOf(snap))
    if (keyed) return keyed.id
    const found = legacy.has(name) ? tasksByLegacyId(ref, tasksOf(snap)) : []
    if (found.length > 1) throw new ArgError(`${name}: ${found.length} tasks have the legacy ID ${ref}; name one by its id or key: ${found.slice(0, 10).map((x) => x.id).join(', ')}`)
    return found[0]?.id ?? ref
  }
  // Strings, lists of them and lists of objects, whose fields carry their own names.
  const one = (name: string, v: unknown, legacy: ReadonlySet<string>): unknown =>
    typeof v === 'string' ? idOf(name, v, legacy) : v && typeof v === 'object' && !Array.isArray(v) ? each(v as Args, legacy) : v
  const each = (o: Args, legacy: ReadonlySet<string>): Args => Object.fromEntries(Object.entries(o).map(([name, v]) => {
    // The ids in `fields` are the fields' own; an object that is a value holds no names.
    if (Array.isArray(v)) return [name, v.map((x) => one(name, x, name === 'fields' ? new Set() : legacy))]
    return [name, typeof v === 'string' ? idOf(name, v, legacy) : v]
  }))
  return each(args, new Set(['task_id', 'blocked_by', ...(LEGACY[tool] ?? [])]))
}
