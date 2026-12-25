// @vitest-environment happy-dom
// Task keys in the app (OpenSpec change task-keys): a link by key opens the task and gives
// way to its address, the page, its facts, rows and the timeline show the key, the palette lists the named task
// first, and the project's setting refuses what the server would.
import 'fake-indexeddb/auto'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { db } from '../lib/db'
import { applyOps, createProject, createTask, resetDeviceId, updateTask } from '../lib/ops'
import { describeRejected, forgetRejected } from '../lib/sharing'
import { duplicateTask } from '../lib/templates'
import type { Op, User } from '../lib/types'
import { click, render, type, waitFor } from '../ui/test-utils'
import CompleteLinkConfirm from './CompleteLinkConfirm'
import CommandPalette from './palette/CommandPalette'
import { resetPanel } from './panel'
import { ProjectKeyDialog } from './ProjectKeyDialog'
import { navigate } from './router'
import { TaskPageHost } from './taskPage.testkit'
import { resetTaskTrail } from './taskTrail'
import { TaskFacts } from './task-detail/TaskFacts'
import { TaskListView } from './TaskListView'
import { saveViewMode } from '../lib/sections'

const user = { id: 'u1', email: 'a@example.com', name: 'Ada', role: 'owner', created_at: 0 } as unknown as User
const copied: string[] = []
let asked: string[] = []
let known: Record<string, string> = {}

beforeEach(async () => {
  await db.delete()
  await db.open()
  resetDeviceId()
  resetPanel()
  resetTaskTrail()
  copied.length = 0
  asked = []
  known = {}
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    const key = /\/api\/v1\/tasks\/([^/?]+)$/.exec(String(url))?.[1]
    if (key) asked.push(key)
    return key && known[key] ? new Response(JSON.stringify({ id: known[key] }), { status: 200, headers: { 'Content-Type': 'application/json' } }) : new Response('{}', { status: 404 })
  }))
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: async (s: string) => { copied.push(s) } } })
  history.replaceState(null, '', '/')
})
afterEach(() => { vi.unstubAllGlobals() })

/** What the server says of a field, as a pull brings it. */
let n = 0
const server = (entity: 'task' | 'project', entityId: string, field: string, value: unknown) =>
  applyOps([{ id: `s${++n}`, entity, entityId, field, value, ts: Date.now() + 1000 + n, device: 'server:x' } as Op])

async function keyed() {
  const project = await createProject({ name: 'OpenTodo' })
  const task = await createTask({ title: 'Fix sync', project_id: project })
  await server('project', project, 'key_prefix', 'OT')
  await server('task', task, 'numbers', [`${project}:12`])
  return { project, task }
}
const title = () => document.querySelector<HTMLTextAreaElement>('[data-task-title]')?.value
const open = (path: string) => { history.replaceState(null, '', path); window.dispatchEvent(new PopStateEvent('popstate')) }

describe('a link by key', () => {
  it('opens the task offline in any case and gives way to its own address, comment anchor kept', async () => {
    const { task } = await keyed()
    open('/task/ot-12#comment-c1')
    const r = await render(<TaskPageHost userId="u1" />)
    await waitFor(() => title() === 'Fix sync', 'the page')
    expect(location.pathname + location.hash).toBe(`/task/${task}#comment-c1`)
    expect(asked).toEqual([])
    await r.unmount()
  })

  it('opens by an earlier key after a move', async () => {
    const { project, task } = await keyed()
    const web = await createProject({ name: 'Site' })
    await server('project', web, 'key_prefix', 'WEB')
    await updateTask(task, { project_id: web })
    open('/task/OT-12')
    const r = await render(<TaskPageHost userId="u1" />)
    await waitFor(() => title() === 'Fix sync', 'the page')
    // Not numbered in its new project yet: no key, never WEB-12.
    expect(document.querySelector('[data-task-key]')).toBeNull()
    await server('task', task, 'numbers', [`${project}:12`, `${web}:1`])
    await waitFor(() => document.querySelector('[data-task-key]')?.textContent === 'WEB-1', 'the new key')
    await r.unmount()
  })

  it('asks the server for a key this device does not know, and says not found like any id', async () => {
    const { task } = await keyed()
    known['WEB-3'] = task
    open('/task/WEB-3')
    const r = await render(<TaskPageHost userId="u1" />)
    await waitFor(() => title() === 'Fix sync', 'the page')
    await r.unmount()
    open('/task/WEB-4')
    const none = await render(<TaskPageHost userId="u1" />)
    await waitFor(() => none.container.textContent!.includes('This task no longer exists.'), 'not found')
    expect(asked).toEqual(['WEB-3', 'WEB-4'])
    await none.unmount()
  })

  it('a complete link names the task by key', async () => {
    await keyed()
    const r = await render(<CompleteLinkConfirm id="OT-12" />)
    await waitFor(() => document.querySelector('[data-complete-link-title]')?.textContent === 'Fix sync', 'the question')
    await r.unmount()
  })
})

describe('the key on screen', () => {
  it('stands on the page, and a click copies it', async () => {
    const { task } = await keyed()
    navigate({ view: 'task', id: task })
    const r = await render(<TaskPageHost userId="u1" />)
    await waitFor(() => document.querySelector('[data-task-key]')?.textContent === 'OT-12', 'the key')
    await click(document.querySelector('[data-task-key]')!)
    expect(copied).toEqual(['OT-12'])
    await r.unmount()
  })

  it('names the first result of the palette', async () => {
    const { project } = await keyed()
    await createTask({ title: 'ot-12 is mentioned here', project_id: project })
    const r = await render(<CommandPalette user={user} onClose={() => {}} showShortcuts={() => {}} />)
    await type(document.querySelector('[data-testid="command-palette"] input') as HTMLInputElement, 'ot-12')
    await waitFor(() => document.querySelector('[data-palette] [role="option"]')?.textContent?.includes('Fix sync') ?? false, 'the named task first')
    await r.unmount()
  })
})

describe('beside a task', () => {
  it('the facts column has it after the project and section, and a click copies it', async () => {
    const { project, task: id } = await keyed()
    const row = (await db.tasks.get(id))!
    const props = { task: row, projects: [(await db.projects.get(project))!], labelMap: new Map(), userId: 'u1', childCount: 0 }
    const r = await render(<TaskFacts {...props} readOnly={false} />)
    await waitFor(() => !!document.querySelector('[data-fact="key"]'), 'the key')
    const facts = [...document.querySelectorAll('[data-fact-group="where"] [data-fact]')].map((e) => e.getAttribute('data-fact'))
    expect(facts.at(-1)).toBe('key')
    await click(document.querySelector('[data-fact="key"] button')!)
    expect(copied).toEqual(['OT-12'])
    await r.unmount()
    const viewer = await render(<TaskFacts {...props} readOnly />)
    await waitFor(() => !!document.querySelector('[data-fact="key"]'), 'the key for a viewer')
    expect(document.querySelector('[data-fact="key"]')!.textContent).toContain('OT-12')
    await viewer.unmount()
  })

  it('the timeline has it after the title, with and without a date', async () => {
    const { project, task } = await keyed()
    await createTask({ title: 'Not numbered yet', project_id: project })
    await saveViewMode(project, 'timeline')
    const r = await render(<TaskListView route={{ view: 'project', id: project }} />)
    const name = () => document.querySelector(`[data-timeline-row="${task}"] [role="rowheader"] button`)
    await waitFor(() => !!name(), 'the row')
    expect(name()!.getAttribute('aria-label')).toBe('Fix sync OT-12')
    expect(document.querySelectorAll('[data-timeline] [data-row-key]')).toHaveLength(1)
    await updateTask(task, { due: { date: new Date().toISOString().slice(0, 10) } })
    await waitFor(() => !!document.querySelector(`[data-bar="${task}"]`), 'the bar')
    expect(document.querySelector(`[data-timeline-row="${task}"] [data-row-key]`)!.textContent).toBe('OT-12')
    await r.unmount()
  })
})

describe('the project setting', () => {
  const input = () => document.querySelector('[data-testid="project-key"] input') as HTMLInputElement
  const save = () => document.querySelector('[data-testid="project-key"] button[type="submit"]')!
  const text = () => document.querySelector('[data-testid="project-key"]')!.textContent!

  it('takes a key in any case and shows the two GitHub values', async () => {
    const id = await createProject({ name: 'OpenTodo' })
    const r = await render(<ProjectKeyDialog project={(await db.projects.get(id))!} onClose={() => {}} />)
    expect(document.querySelector('[data-autolink]')).toBeNull()
    await type(input(), 'ot')
    await click(save())
    await waitFor(() => !!document.querySelector('[data-autolink]'), 'the values')
    expect((await db.projects.get(id))!.key_prefix).toBe('OT')
    expect(text()).toContain(`${location.origin}/task/OT-<num>`)
    await r.unmount()
  })

  it('takes a start number above every number the project gave', async () => {
    const { project } = await keyed()
    const r = await render(<ProjectKeyDialog project={(await db.projects.get(project))!} onClose={() => {}} />)
    const start = () => document.querySelectorAll<HTMLInputElement>('[data-testid="project-key"] input')[1]
    await waitFor(() => start().placeholder === '13', 'the next number')
    await type(start(), '12')
    await click(save())
    await waitFor(() => text().includes('Start after OT-12.'), 'the reason')
    await type(start(), '01235x')
    expect(start().value).toBe('1235')
    await click(save())
    await waitFor(async () => (await db.projects.get(project))!.key_start === 1235, 'saved')
    await type(start(), '')
    await click(save())
    await waitFor(async () => (await db.projects.get(project))!.key_start === null, 'cleared')
    expect((await db.projects.get(project))!.key_prefix).toBe('OT')
    await r.unmount()
  })

  it('says why a key is refused, and clears one', async () => {
    const { project } = await keyed()
    const id = await createProject({ name: 'Site' })
    const r = await render(<ProjectKeyDialog project={(await db.projects.get(id))!} onClose={() => {}} />)
    for (const [bad, why] of [['O', 'Use 2 to 10'], ['1OT', 'Use 2 to 10'], ['GH', 'GitHub uses GH'], ['OT', 'Another project uses this key.']]) {
      await type(input(), bad)
      await click(save())
      expect(text(), bad).toContain(why)
    }
    expect((await db.projects.get(id))!.key_prefix ?? null).toBeNull()
    await r.unmount()
    const onClose = vi.fn()
    const own = await render(<ProjectKeyDialog project={(await db.projects.get(project))!} onClose={onClose} />)
    await type(input(), '')
    await click(save())
    await waitFor(() => onClose.mock.calls.length > 0, 'closed')
    expect((await db.projects.get(project))!.key_prefix).toBeNull()
    await own.unmount()
  })
})

describe('what a device sends and takes back', () => {
  it('a duplicate never claims the numbers of its original', async () => {
    const { task } = await keyed()
    const copy = (await db.tasks.get(await duplicateTask(task)))!
    expect([copy.copied_from ?? null, copy.numbers ?? []]).toEqual([null, []])
  })

  it('a refused key goes back to none and is named as the reason', async () => {
    const id = await createProject({ name: 'Site' })
    await db.projects.update(id, { key_prefix: 'OT' })
    const row = (await db.projects.get(id))!
    await db.projects.put({ ...row, _clock: { ...row._clock, key_prefix: { ts: 5, device: 'd' } } })
    const op = { id: 'o1', entity: 'project', entityId: id, field: 'key_prefix', value: 'OT', ts: 5, device: 'd' } as Op
    const { notice } = await forgetRejected([op], [{ id: 'o1', reason: 'key_taken' }])
    expect((await db.projects.get(id))!.key_prefix).toBeNull()
    expect(describeRejected(notice!)).toBe('1 change was not accepted (another project uses this key)')
  })

  it('takes the server’s list when it dropped a number, though the clock is the same', async () => {
    const { project, task } = await keyed()
    const ts = Date.now() + 9_000_000
    const op = (value: string[]) => ({ id: `c${value.length}`, entity: 'task', entityId: task, field: 'numbers', value, ts, device: 'd' } as Op)
    await applyOps([op([`${project}:12`, `${project}:13`])])
    await applyOps([op([`${project}:12`])])
    expect((await db.tasks.get(task))!.numbers).toEqual([`${project}:12`])
  })
})
