// Task keys (OpenSpec change task-keys): a project's key and a number, "OT-12".
// The server alone gives numbers; a device reads a task's keys from its `numbers`
// ("<project id>:<n>") and the keys of the projects they name. The Go twin is
// internal/taskkey; both run its taskkey.vectors.json.
import type { Project, Task } from './types'

const PREFIX = /^[A-Z][A-Z0-9]{1,9}$/
const KEY = /^([A-Z][A-Z0-9]{1,9})-([1-9][0-9]{0,8})$/i
const ENTRY = /^(.+):([1-9][0-9]{0,8})$/

/** Whether `p` can be a project's key: 2 to 10 of A-Z and 0-9, a letter first. GH is GitHub's own. */
export function validPrefix(p: string): boolean {
  return p !== 'GH' && PREFIX.test(p)
}

/** The project's key (upper case) and the number of a task key written in any case, or null. */
export function parseKey(s: string): { prefix: string; number: number } | null {
  const m = KEY.exec(s)
  const prefix = m?.[1].toUpperCase() ?? ''
  return m && validPrefix(prefix) ? { prefix, number: Number(m[2]) } : null
}

/** One entry of a task's `numbers`: a number it has or had, and in which project. */
export function parseEntry(s: string): { project: string; number: number } | null {
  const m = ENTRY.exec(s)
  return m && { project: m[1], number: Number(m[2]) }
}

type Keyed = Pick<Task, 'project_id' | 'numbers'>

/** The task's key: its number in the project it is in now, or null while it has none there. */
export function taskKeyOf(task: Keyed, prefixOf: ReadonlyMap<string, string>): string | null {
  const prefix = task.project_id ? prefixOf.get(task.project_id) : undefined
  if (!prefix) return null
  const entry = (task.numbers ?? []).map(parseEntry).filter((e) => e?.project === task.project_id).at(-1)
  return entry ? `${prefix}-${entry.number}` : null
}

/** The current keys of projects, by project id. */
export function prefixesOf(projects: readonly Pick<Project, 'id' | 'key_prefix'>[]): ReadonlyMap<string, string> {
  return new Map(projects.flatMap((p) => (p.key_prefix ? [[p.id, p.key_prefix] as const] : [])))
}

/**
 * The task a key names, a current or an earlier one, or null. A copy made by a move
 * holds the original's numbers: it answers while the original is deleted, and the
 * original while it is live (task-keys D4).
 */
export function taskByKey<T extends Keyed & Pick<Task, 'id' | 'deleted_at' | 'copied_from'>>(
  key: string, tasks: Iterable<T>, projects: readonly Pick<Project, 'id' | 'key_prefix' | 'past_prefixes'>[],
): T | null {
  const want = parseKey(key)
  if (!want) return null
  const entries = new Set(projects.filter((p) => p.key_prefix === want.prefix || p.past_prefixes?.includes(want.prefix)).map((p) => `${p.id}:${want.number}`))
  if (!entries.size) return null
  const rank = (x: T) => (x.deleted_at ? 2 : 0) + (x.copied_from ? 1 : 0)
  let best: T | null = null
  for (const task of tasks) {
    if (task.numbers?.some((n) => entries.has(n)) && (!best || rank(task) < rank(best))) best = task
  }
  return best
}

/** The two values of a numeric custom autolink in a GitHub repository. */
export function autolinkOf(prefix: string, origin: string): { reference: string; target: string } {
  return { reference: `${prefix}-`, target: `${origin}/task/${prefix}-<num>` }
}
