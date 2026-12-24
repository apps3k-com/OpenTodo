// A task's key, "OT-12" (OpenSpec change task-keys), under the title of its page
// and panel: a click copies it. Nothing for a task without one.
import { useTaskKey } from '../../lib/localData'
import { t } from '../../lib/i18n'
import type { Task } from '../../lib/types'
import { Tooltip, useCopy } from '../../ui'

export function TaskKey({ task, className = '' }: { task: Task; className?: string }) {
  const key = useTaskKey(task)
  const { copy, copied } = useCopy({ resetMs: 1500 })
  if (!key) return null
  return (
    <div className={`flex ${className}`}>
      <Tooltip label={t('Copy task key')}>
        <button type="button" onClick={() => void copy(key)} aria-label={t('Copy {key}', { key })} data-task-key
          className="touch-target -mx-1 rounded-control px-1 text-meta tabular-nums text-faint hover:bg-hover hover:text-default focus-visible:outline-2 focus-visible:outline-focus">
          {copied ? t('Copied') : key}
        </button>
      </Tooltip>
      <span role="status" className="sr-only">{copied && t('Copied')}</span>
    </div>
  )
}
