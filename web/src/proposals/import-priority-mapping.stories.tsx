import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { DEFAULT_OPTIONS, ImportView, type ImportViewProps } from '../app/ImportScreen'
import type { ImportPreview, Priority } from '../lib/types'
import { Button, Icon } from '../ui'

// Where Import goes once the preview asks for choices (OpenSpec change
// import-priority-mapping D5). Deleted when the change is archived.
const LEVELS: [string, Priority][] = [['Urgent', 1], ['High', 2], ['Medium', 3], ['Low', 4]]
const TITLES = ['Fix the login page', 'Write the release notes', 'Answer the survey', 'Order new chairs']
const noop = () => {}
const preview: ImportPreview = {
  format: 'linear-csv', options: {}, truncated: false,
  totals: { rows: 4, create: 4, update: 0, skip: 0, error: 0, possibleDuplicates: 0, warnings: 0, newProjects: 1, newLabels: 0, entities: 5, written: 0, ops: 0 },
  rows: TITLES.map((title, i) => ({ row: i + 2, kind: 'task', title, project: 'Website', outcome: 'create' })),
  priorities: LEVELS.map(([level, priority]) => ({ level, priority })),
}
const props: ImportViewProps = {
  offline: false, fileName: 'Linear.csv', format: '', options: { ...DEFAULT_OPTIONS, timeZone: 'Europe/Berlin', targetProject: '' },
  projects: [], workspaces: [], workspace: '', onWorkspace: noop, zones: ['Europe/Berlin'], preview, busy: false, error: null, job: null, jobs: [],
  onPickFile: noop, onFormat: noop, onOption: noop, onPreview: noop, switchFrom: null, onSwitchFrom: noop, encrypted: false,
  onColumn: noop, onPriority: noop, onStart: noop, onUndo: noop,
}

/** B: the options fold away, so the file, its preview and Import share the first screen. */
function OptionsFolded() {
  const [open, setOpen] = useState(false)
  return (
    <div className="max-w-[45rem] space-y-6 p-4">
      <h1 className="text-title font-semibold text-strong">Import data</h1>
      <section className="space-y-2">
        <h2 className="font-semibold">File</h2>
        <p className="text-body">Linear.csv · Linear export (CSV)</p>
        <Button variant="ghost" aria-expanded={open} onClick={() => setOpen(!open)}>
          <Icon name={open ? 'chevron-down' : 'chevron-right'} size="sm" /> Options
        </Button>
        {open && <p className="text-body text-muted">Format, project, time zone, sections, duplicates, errors</p>}
      </section>
      <section className="space-y-2">
        <h2 className="font-semibold">Preview · Linear export (CSV)</h2>
        <p className="text-body text-muted">4 rows: 4 to create · 1 new project</p>
        <fieldset className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <legend className="mb-1 text-body text-muted">Priorities</legend>
          {LEVELS.map(([level, priority]) => (
            <label key={level} className="text-body">
              <span className="mb-1 block text-muted">{level}</span>
              <select className="ui-input" defaultValue={priority}>
                {[1, 2, 3, 4].map((n) => <option key={n} value={n}>{n === 4 ? 'No priority' : `Priority ${n}`}</option>)}
              </select>
            </label>
          ))}
        </fieldset>
        <div className="py-2"><Button variant="primary">Import 4 items</Button></div>
        <ul className="divide-y divide-(--ot-border) rounded-control border border-default">
          {TITLES.map((title) => <li key={title} className="px-2 py-1 text-body">{title}</li>)}
        </ul>
      </section>
    </div>
  )
}

const meta: Meta = { title: 'Proposals/import-priority-mapping', tags: ['no-visual', '!autodocs'] }
export default meta
export const AImportBelowChoices: StoryObj = { name: 'A: Import below the choices', render: () => <ImportView {...props} /> }
export const BOptionsFolded: StoryObj = { name: 'B: Options folded away', render: () => <OptionsFolded /> }
