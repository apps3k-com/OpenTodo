// @vitest-environment happy-dom
// import-priority-mapping: the preview offers one select per priority level the
// file uses; changing one asks for a new preview with that choice.
import { act } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { render } from '../ui/test-utils'
import { DEFAULT_OPTIONS, ImportScreen, ImportView, type ImportViewProps } from './ImportScreen'
import { api } from '../lib/api'
import type { ImportOptions, ImportPreview } from '../lib/types'

const noop = () => {}
const preview: ImportPreview = {
  format: 'linear-csv', options: {}, truncated: false, notes: [],
  totals: { rows: 2, create: 2, update: 0, skip: 0, error: 0, possibleDuplicates: 0, warnings: 0, newProjects: 1, newLabels: 0, entities: 3, written: 0, ops: 0 },
  rows: [{ row: 2, kind: 'task', title: 'Plan the garden', outcome: 'create' }],
  priorities: [{ level: 'Urgent', priority: 1 }, { level: 'Low', priority: 4 }, { level: 'Odd', priority: null }],
}

function props(p: Partial<ImportViewProps>): ImportViewProps {
  return {
    offline: false, fileName: 'Linear.csv', format: '', options: { ...DEFAULT_OPTIONS, targetProject: '' },
    projects: [], workspaces: [], workspace: '', onWorkspace: noop, zones: [], preview, busy: false, error: null,
    job: null, jobs: [], onPickFile: noop, onFormat: noop, onOption: noop, onPreview: noop, switchFrom: null, onSwitchFrom: noop, encrypted: false,
    onColumn: noop, onPriority: noop, onStart: noop, onUndo: noop,
    ...p,
  }
}

const select = (level: string) =>
  [...document.querySelectorAll('[data-import-priorities] label')].find((l) => l.querySelector('span')?.textContent === level)!.querySelector('select')!

async function choose(el: HTMLSelectElement, value: string) {
  await act(async () => {
    el.value = value
    el.dispatchEvent(new Event('change', { bubbles: true }))
  })
}

describe('Priority mapping', () => {
  it('shows what each level becomes and reports a change', async () => {
    const onPriority = vi.fn()
    const { unmount } = await render(<ImportView {...props({ onPriority })} />)
    expect(select('Urgent').value).toBe('1')
    expect([...select('Low').options].map((o) => o.textContent)).toEqual(['Priority 1', 'Priority 2', 'Priority 3', 'No priority'])
    expect(select('Odd').selectedOptions[0]?.textContent).toBe('Choose…')
    await choose(select('Low'), '3')
    expect(onPriority).toHaveBeenLastCalledWith('Low', 3)
    await unmount()
  })

  it('offers Import after the choices, and only once there is a preview', async () => {
    const first = await render(<ImportView {...props({ preview: null, error: 'No connection' })} />)
    expect(document.querySelector('[data-import-start]')).toBeNull()
    expect(document.body.textContent).toContain('No connection')
    await first.unmount()
    const second = await render(<ImportView {...props({ error: 'No connection' })} />)
    const start = document.querySelector('[data-import-start]')!
    expect(document.querySelector('[data-import-priorities]')!.compareDocumentPosition(start)).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
    expect(start.compareDocumentPosition(document.querySelector('table')!)).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
    expect(document.body.textContent!.split('No connection')).toHaveLength(2)
    await second.unmount()
  })

  it('is absent when the file uses no priority', async () => {
    const { unmount } = await render(<ImportView {...props({ preview: { ...preview, priorities: undefined } })} />)
    expect(document.querySelector('[data-import-priorities]')).toBeNull()
    await unmount()
  })

  it('keeps focus and the choice while the preview follows, and previews a choice made meanwhile', async () => {
    const sent: ImportOptions[] = []
    const answers: (() => void)[] = []
    vi.spyOn(api, 'listImportJobs').mockResolvedValue({ jobs: [] })
    vi.spyOn(api, 'previewImport').mockImplementation(async (_f, _n, options) => {
      sent.push(options)
      if (sent.length > 1) await new Promise<void>((done) => answers.push(done))
      return preview
    })
    const { unmount } = await render(<ImportScreen />)
    const input = document.querySelector<HTMLInputElement>('#import-file')!
    Object.defineProperty(input, 'files', { value: [new File(['x'], 'Linear.csv')] })
    await act(async () => { input.dispatchEvent(new Event('change', { bubbles: true })) })
    await vi.waitFor(() => expect(document.querySelector('[data-import-priorities]')).not.toBeNull())
    select('Low').focus()
    await choose(select('Low'), '3')
    await vi.waitFor(() => expect(sent).toHaveLength(2))
    expect(select('Low').value).toBe('3')
    expect(select('Low').disabled).toBe(false)
    expect(document.activeElement).toBe(select('Low'))
    await choose(select('Urgent'), '2')
    expect(sent).toHaveLength(2)
    await act(async () => answers[0]!())
    await vi.waitFor(() => expect(sent).toHaveLength(3))
    expect(sent[2]!.priorities).toEqual({ Low: 3, Urgent: 2 })
    await act(async () => answers[1]!())
    expect(select('Urgent').value).toBe('2')
    await unmount()
    vi.restoreAllMocks()
  })

  it('sends the choices with the next preview and drops them with another format', async () => {
    const sent: ImportOptions[] = []
    vi.spyOn(api, 'listImportJobs').mockResolvedValue({ jobs: [] })
    vi.spyOn(api, 'previewImport').mockImplementation(async (_f, _n, options) => { sent.push(options); return preview })
    const { unmount } = await render(<ImportScreen />)
    const input = document.querySelector<HTMLInputElement>('#import-file')!
    Object.defineProperty(input, 'files', { value: [new File(['x'], 'Linear.csv')] })
    await act(async () => { input.dispatchEvent(new Event('change', { bubbles: true })) })
    await vi.waitFor(() => expect(document.querySelector('[data-import-priorities]')).not.toBeNull())
    await choose(select('Low'), '3')
    await vi.waitFor(() => expect(sent).toHaveLength(2))
    await vi.waitFor(() => expect(select('Urgent').disabled).toBe(false))
    await choose(select('Urgent'), '2')
    await vi.waitFor(() => expect(sent).toHaveLength(3))
    expect(sent.map((o) => o.priorities)).toEqual([undefined, { Low: 3 }, { Low: 3, Urgent: 2 }])
    await vi.waitFor(() => expect(select('Urgent').disabled).toBe(false))
    const format = [...document.querySelectorAll('select')].find((s) => [...s.options].some((o) => o.value === 'csv'))!
    await choose(format, 'csv')
    await vi.waitFor(() => expect(sent).toHaveLength(4))
    expect(sent[3]!.priorities).toBeUndefined()
    await unmount()
    vi.restoreAllMocks()
  })
})
