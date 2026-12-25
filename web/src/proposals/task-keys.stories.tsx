import type { Meta, StoryObj } from '@storybook/react-vite'
import { ProjectKeyDialog } from '../app/ProjectKeyDialog'
import { HEX, project, task, TODAY, TOMORROW, withSeed } from '../app/stories/fixtures'
import { TaskRow } from '../app/TaskRow'
import { TaskFacts } from '../app/task-detail/TaskFacts'
import { TaskKey } from '../app/task-detail/TaskKey'
import { db } from '../lib/db'

// Task keys (OpenSpec change task-keys D9), for a project whose key is OT. A: the key
// under the title of the task's page only. B: A, and beside the title of a list row.
// C: the key as a row of the page's facts column, under the project and section.
// Then the project menu's setting with the values GitHub asks for.
const app = project({ id: 'p-ot', name: 'OpenTodo', color: HEX.blue, key_prefix: 'OT' })
const seed = withSeed(async () => { await db.projects.put(app) })
const noop = () => {}

const TASKS = [
  { id: 't1', title: 'Sync stops after a server restart', priority: 1 as const, n: 12, due: { date: TODAY } },
  { id: 't2', title: 'Show who completed a shared task', priority: 4 as const, n: 14, due: null },
  { id: 't3', title: 'Write the release notes for October', priority: 2 as const, n: 131, due: { date: TOMORROW } },
].map(({ n, ...x }) => task({ ...x, project_id: 'p-ot', numbers: [`p-ot:${n}`] }))

function Screens({ rows }: { rows: boolean }) {
  return (
    <div className="max-w-3xl space-y-10">
      <ul className="space-y-0.5">
        {TASKS.map((x, i) => <TaskRow key={x.id} selected={false} showProject={false} groupSeparator={i > 0} project={app} onToggle={noop} onOpen={noop} task={rows ? x : { ...x, numbers: [] }} />)}
      </ul>
      <div className="ps-7">
        <h1 className="text-h1 font-semibold text-strong">{TASKS[0].title}</h1>
        <TaskKey task={TASKS[0]} />
      </div>
    </div>
  )
}

const meta: Meta = { title: 'Proposals/Task keys', tags: ['no-visual', '!autodocs'] }
export default meta
export const APageOnly: StoryObj = { name: 'A: On the task page', ...seed, render: () => <Screens rows={false} /> }
export const BPageAndRows: StoryObj = { name: 'B: On the task page and in lists', ...seed, render: () => <Screens rows /> }
export const CFacts: StoryObj = {
  name: 'C: In the facts column', ...seed,
  render: () => (
    <div className="w-80 rounded-card border border-default bg-surface p-4">
      <TaskFacts task={TASKS[0]} userId="u-ada" readOnly={false} projects={[app]} labelMap={new Map()} childCount={0} />
    </div>
  ),
}
export const Setting: StoryObj = { name: 'The project setting', ...seed, render: () => <ProjectKeyDialog project={app} onClose={noop} /> }
