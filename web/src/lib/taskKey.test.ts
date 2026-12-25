import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { autolinkOf, parseEntry, parseKey, prefixesOf, taskByKey, taskKeyOf, validPrefix } from './taskKey'

type Case<T> = { in: string } & Partial<T>
// Read, not imported: the image build type-checks the web app without this file.
const vectors = JSON.parse(readFileSync(new URL('../../../internal/taskkey/taskkey.vectors.json', import.meta.url), 'utf8')) as {
  prefixes: Case<{ ok: boolean }>[]; keys: Case<{ prefix: string; number: number }>[]; entries: Case<{ project: string; number: number }>[]
}

describe('task keys', () => {
  it('reads the shared vectors as the server does', () => {
    for (const v of vectors.prefixes) expect([v.in, validPrefix(v.in)]).toEqual([v.in, v.ok])
    for (const v of vectors.keys) expect([v.in, parseKey(v.in)]).toEqual([v.in, 'prefix' in v ? { prefix: v.prefix, number: v.number } : null])
    for (const v of vectors.entries) expect([v.in, parseEntry(v.in)]).toEqual([v.in, 'project' in v ? { project: v.project, number: v.number } : null])
  })

  const ot = { id: 'p1', key_prefix: 'OPEN', past_prefixes: ['OT'] }
  const web = { id: 'p2', key_prefix: 'WEB', past_prefixes: [] }
  const plain = { id: 'p3', key_prefix: null, past_prefixes: [] }
  const projects = [ot, web, plain]
  const task = (id: string, project_id: string | null, numbers: string[] | undefined, more = {}) => ({ id, project_id, numbers, deleted_at: null, copied_from: null, ...more })

  it('shows the number of the project the task is in, or nothing', () => {
    const of = prefixesOf(projects)
    expect(taskKeyOf(task('a', 'p1', ['p1:12']), of)).toBe('OPEN-12')
    expect(taskKeyOf(task('a', 'p2', ['p1:12', 'p2:3']), of)).toBe('WEB-3')
    // Moved, not synced yet: never another project's number.
    expect(taskKeyOf(task('a', 'p2', ['p1:12']), of)).toBeNull()
    expect(taskKeyOf(task('a', 'p3', ['p1:12', 'p3:1']), of)).toBeNull()
    expect(taskKeyOf(task('a', null, ['p1:12']), of)).toBeNull()
    expect(taskKeyOf(task('a', 'p1', undefined), of)).toBeNull()
  })

  it('finds a task by its current and earlier keys', () => {
    const moved = task('a', 'p2', ['p1:12', 'p2:3'])
    const all = [task('b', 'p1', ['p1:1']), moved]
    for (const key of ['WEB-3', 'open-12', 'ot-12']) expect(taskByKey(key, all, projects)?.id).toBe('a')
    expect(taskByKey('WEB-12', all, projects)).toBeNull()
    expect(taskByKey('nothing', all, projects)).toBeNull()
  })

  it('names the copy of a move while the original is deleted, and the original while it is live', () => {
    const copy = task('copy', 'p2', ['p1:12', 'p2:3'], { copied_from: 'a' })
    expect(taskByKey('OT-12', [task('a', 'p1', ['p1:12'], { deleted_at: 5 }), copy], projects)?.id).toBe('copy')
    expect(taskByKey('OT-12', [copy, task('a', 'p1', ['p1:12'])], projects)?.id).toBe('a')
  })

  it('gives GitHub its two values', () => {
    expect(autolinkOf('OT', 'https://todo.example.org')).toEqual({ reference: 'OT-', target: 'https://todo.example.org/task/OT-<num>' })
  })
})
