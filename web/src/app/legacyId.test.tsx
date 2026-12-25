// @vitest-environment happy-dom
// Legacy IDs in the app (OpenSpec change legacy-ids): the task page shows and copies one,
// the search and a link find the task by it, a copy to another sharing scope keeps it and a
// duplicate does not, and the import offers the choice.
import 'fake-indexeddb/auto'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resolveRefs } from '../lib/assistantDevice/refs'
import { loadSnapshot } from '../lib/assistantDevice/data'
import { searchTasks } from '../lib/assistantDevice/read'
import { db } from '../lib/db'
import { applyOps, createProject, createTask, resetDeviceId, updateTask } from '../lib/ops'
import { tasksCsv } from '../lib/readableExport'
import { duplicateTask } from '../lib/templates'
import type { Op, User } from '../lib/types'
import { click, render, type, waitFor } from '../ui/test-utils'
import { DEFAULT_OPTIONS, ImportView, type ImportViewProps } from './ImportScreen'
import CommandPalette from './palette/CommandPalette'
import { resetPanel } from './panel'
import { TaskPageHost } from './taskPage.testkit'
import { resetTaskTrail } from './taskTrail'
import { TaskFacts } from './task-detail/TaskFacts'

const user = { id: 'u1', email: 'a@example.com', name: 'Ada', role: 'owner', created_at: 0 } as unknown as User
const copied: string[] = []

beforeEach(async () => {
  await db.delete()
  await db.open()
  resetDeviceId()
  resetPanel()
  resetTaskTrail()
  copied.length = 0
  vi.stubGlobal('fetch', vi.fn(async () => new Response('{}', { status: 404 })))
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: async (s: string) => { copied.push(s) } } })
  history.replaceState(null, '', '/')
})
afterEach(() => { vi.unstubAllGlobals() })

let n = 0
const server = (entity: 'task' | 'project', entityId: string, field: string, value: unknown) =>
  applyOps([{ id: `s${++n}`, entity, entityId, field, value, ts: Date.now() + 1000 + n, device: 'server:x' } as Op])

/** OT-3 with the legacy ID WEB-4711, and OT-4 with OT-3 as its legacy ID. */
async function imported() {
  const project = await createProject({ name: 'OpenTodo' })
  const task = await createTask({ title: 'Fix sync', project_id: project })
  const other = await createTask({ title: 'Reads like a key', project_id: project })
  await server('project', project, 'key_prefix', 'OT')
  await server('task', task, 'numbers', [`${project}:3`])
  await server('task', other, 'numbers', [`${project}:4`])
  await server('task', task, 'legacy_id', 'WEB-4711')
  await server('task', other, 'legacy_id', 'OT-3')
  return { project, task, other }
}

describe('the task page', () => {
  it('lists it after the key, copies it, and shows nothing without one', async () => {
    const { project, task } = await imported()
    const plain = await createTask({ title: 'Plain', project_id: project })
    const props = { userId: 'u1', readOnly: true, projects: [], labelMap: new Map(), childCount: 0, onOpen: () => {} }
    const r = await render(<TaskFacts {...props} task={(await db.tasks.get(task))!} />)
    await waitFor(() => !!document.querySelector('[data-fact="key"]'), 'the facts')
    expect([...document.querySelectorAll('[data-fact]')].map((e) => e.getAttribute('data-fact')).slice(-2)).toEqual(['key', 'legacy_id'])
    await click(document.querySelector('[data-fact="legacy_id"] button')!)
    expect(copied).toEqual(['WEB-4711'])
    await r.unmount()
    const none = await render(<TaskFacts {...props} task={(await db.tasks.get(plain))!} />)
    expect(document.querySelector('[data-fact="legacy_id"]')).toBeNull()
    await none.unmount()
    // Also for a task without a project.
    const loose = await createTask({ title: 'Loose' })
    await server('task', loose, 'legacy_id', '12')
    const inbox = await render(<TaskFacts {...props} task={(await db.tasks.get(loose))!} />)
    expect(document.querySelector('[data-fact="legacy_id"]')!.textContent).toContain('12')
    await inbox.unmount()
  })

  it('opens from /task/<legacy ID>, the key first', async () => {
    const { task } = await imported()
    for (const ref of ['web-4711', 'OT-3']) {
      history.replaceState(null, '', `/task/${ref}`)
      window.dispatchEvent(new PopStateEvent('popstate'))
      const r = await render(<TaskPageHost userId="u1" />)
      await waitFor(() => location.pathname === `/task/${task}`, `the address of ${ref}`)
      await r.unmount()
    }
  })
})

it('the palette lists the key’s task first, then the legacy ID’s', async () => {
  await imported()
  const r = await render(<CommandPalette user={user} onClose={() => {}} showShortcuts={() => {}} />)
  const options = () => [...document.querySelectorAll('[role="option"]')].map((e) => e.textContent ?? '')
  await type(document.querySelector('input')!, 'OT-3')
  await waitFor(() => options().length > 1 && options()[0].includes('Fix sync'), 'the key’s task')
  expect(options()[1]).toContain('Reads like a key')
  await r.unmount()
})

it('a move to another sharing scope keeps it, a duplicate does not', async () => {
  const { task } = await imported()
  expect((await db.tasks.get(await duplicateTask(task)))!.legacy_id ?? null).toBeNull()
  const shared = await createProject({ name: 'Shared' })
  await db.memberships.put({ projectId: shared, role: 'owner', shared: true, members: [] } as never)
  await updateTask(task, { project_id: shared })
  const copy = (await db.tasks.where('project_id').equals(shared).toArray())[0]
  expect([copy.id === task, copy.legacy_id]).toEqual([false, 'WEB-4711'])
})

it('the readable CSV has it', () => {
  const { text } = tasksCsv({ tasks: [{ id: 't', title: 'A', key: 'OT-1', legacy_id: 'WEB-1' }] } as never)
  expect(text.split('\r\n')[1]).toMatch(/^t,OT-1,WEB-1,A,/)
})

it('the assistant on this device resolves names like the server', async () => {
  const { task, other } = await imported()
  let snap = await loadSnapshot()
  expect(resolveRefs(snap, 'get_task', { id: 'web-4711' })).toEqual({ id: task })
  expect(resolveRefs(snap, 'complete_tasks', { ids: ['OT-3', 'OT-4', 'x'] })).toEqual({ ids: [task, other, 'x'] })
  expect(resolveRefs(snap, 'update_tasks', { updates: [{ id: 'OT-4', title: 'WEB-4711', blocked_by: ['WEB-4711'], fields: [{ id: 'WEB-4711', value: '1' }], due: { date: '2026-01-01' } }] }))
    .toEqual({ updates: [{ id: other, title: 'WEB-4711', blocked_by: [task], fields: [{ id: 'WEB-4711', value: '1' }], due: { date: '2026-01-01' } }] })
  // An id that is not a task's is left alone.
  expect(resolveRefs(snap, 'create_tasks', { items: [{ title: 'A', id: 'WEB-4711', parent_id: 'WEB-4711' }] })).toEqual({ items: [{ title: 'A', id: 'WEB-4711', parent_id: task }] })
  const found = searchTasks(snap, { query: 'OT-3' }, Date.now(), 10).tasks as { id: string; key: string; untrusted_text: { legacy_id: string } }[]
  expect(found.map((x) => [x.id, x.key, x.untrusted_text.legacy_id])).toEqual([[task, 'OT-3', 'WEB-4711'], [other, 'OT-4', 'OT-3']])
  await server('task', await createTask({ title: 'Twin' }), 'legacy_id', 'WEB-4711')
  snap = await loadSnapshot()
  expect(() => resolveRefs(snap, 'get_task', { id: 'WEB-4711' })).toThrow('2 tasks have the legacy ID WEB-4711')
})

it('the import offers the choice, except for an OpenTodo export', async () => {
  const onOption = vi.fn()
  const props = { offline: false, fileName: 'a.csv', format: '', options: { ...DEFAULT_OPTIONS, targetProject: '' }, projects: [], zones: [], onOption, busy: false, error: '', preview: null, job: null, jobs: [], workspaces: [], workspace: '' } as unknown as ImportViewProps
  const r = await render(<ImportView {...props} />)
  const select = document.querySelector<HTMLSelectElement>('[data-import-task-ids]')!
  expect([select.value, [...select.options].map((o) => o.textContent)]).toEqual(['keys', ['Use as task keys', 'Keep as legacy IDs']])
  select.value = 'legacy'
  select.dispatchEvent(new Event('change', { bubbles: true }))
  expect(onOption).toHaveBeenCalledWith('taskIds', 'legacy')
  await r.unmount()
  const own = await render(<ImportView {...props} format="opentodo" />)
  expect(document.querySelector('[data-import-task-ids]')).toBeNull()
  await own.unmount()
})
