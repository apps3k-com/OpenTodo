// A task's key, "OT-12" (OpenSpec change task-keys): under the title of its page
// and panel, and as a row of the page's facts column. A click copies it. Nothing
// for a task without one.
import { useTaskKey } from '../../lib/localData'
import { t } from '../../lib/i18n'
import type { Task } from '../../lib/types'
import { Icon, Tooltip, useCopy } from '../../ui'

export function TaskKey({ task, className = '' }: { task: Task; className?: string }) {
  const key = useTaskKey(task)
  const { copy, copied } = useCopy({ resetMs: 1500 })
  if (!key) return null
  return (
    <div className={`flex ${className}`}>
      <Tooltip label={t('Copy task key')}>
        <button type="button" onClick={() => void copy(key)} aria-label={t('Copy {key}', { key })} data-task-key
          className="touch-target -mx-1 rounded-control px-1 text-meta normal-nums text-faint hover:bg-hover hover:text-default focus-visible:outline-2 focus-visible:outline-focus">
          {copied ? t('Copied') : key}
        </button>
      </Tooltip>
      <span role="status" className="sr-only">{copied && t('Copied')}</span>
    </div>
  )
}

/** The key as a fact, beside the project and section it belongs to (TaskFacts). */
export function TaskKeyFact({ task }: { task: Task }) {
  const key = useTaskKey(task)
  const { copy, copied } = useCopy({ resetMs: 1500 })
  if (!key) return null
  return (
    <div className="grid grid-cols-[6.5rem_minmax(0,1fr)] items-center gap-2" data-fact="key">
      <span className="truncate text-meta text-muted">{t('Task key')}</span>
      <Tooltip label={t('Copy task key')}>
        <button type="button" onClick={() => void copy(key)} aria-label={t('Copy {key}', { key })}
          className="flex min-h-8 min-w-0 items-center gap-2 rounded-control px-1.5 text-start text-body text-default hover:bg-hover focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-focus">
          <Icon name="copy" size="sm" className="shrink-0 text-faint" />
          <span className="min-w-0 truncate">{copied ? t('Copied') : key}</span>
        </button>
      </Tooltip>
      <span role="status" className="sr-only">{copied && t('Copied')}</span>
    </div>
  )
}
