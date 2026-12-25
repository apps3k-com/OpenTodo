// The project menu's "Task key…" (OpenSpec change task-keys): the OT of OT-12, for the
// owner and admins, the number its tasks start at, and, once set, the two values of a
// custom autolink in a GitHub repository. Both are ops like any project field; the
// server gives the numbers.
import { type FormEvent, useState } from 'react'
import { useEncryption } from '../lib/e2ee'
import { messageOf } from '../lib/errorText'
import { t } from '../lib/i18n'
import { useHighestKeyNumber, useProjectsOfEveryWorkspace } from '../lib/localData'
import { updateProject } from '../lib/ops'
import { autolinkOf, validPrefix } from '../lib/taskKey'
import type { Project } from '../lib/types'
import { Button, CopyButton, Dialog, Field, Input } from '../ui'

export function ProjectKeyDialog({ project, onClose }: { project: Project; onClose: () => void }) {
  const projects = useProjectsOfEveryWorkspace()
  const encrypted = useEncryption().enabled
  // The row as it is now: the menu's copy is the one of the moment it opened.
  const row = projects.find((p) => p.id === project.id) ?? project
  const saved = row.key_prefix ?? ''
  // A start number the project has passed says nothing any more: the field is empty
  // and shows the next number.
  const highest = useHighestKeyNumber(project.id)
  const savedStart = (row.key_start ?? 0) > highest ? String(row.key_start) : ''
  const [value, setValue] = useState(saved)
  const [typed, setTyped] = useState<string | null>(null)
  const start = typed ?? savedStart
  const [error, setError] = useState<string | null>(null)
  const [startError, setStartError] = useState<string | null>(null)
  const next = value.trim()

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (next === 'GH') return setError(t('GitHub uses GH for its own issues.'))
    if (next && !validPrefix(next)) return setError(t('Use 2 to 10 letters and digits, a letter first.'))
    // The server decides; this says at once what this device already knows.
    if (next && projects.some((p) => p.id !== project.id && (p.key_prefix === next || p.past_prefixes?.includes(next)))) return setError(t('Another project uses this key.'))
    if (next && start && Number(start) <= highest) return setStartError(t('Start after {key}.', { key: `${next}-${highest}` }))
    try {
      // The start first: the key numbers the project's tasks.
      await updateProject(project.id, {
        ...(start !== savedStart && { key_start: start ? Number(start) : null }),
        ...(next !== saved && { key_prefix: next || null }),
      })
      if (!next) onClose()
    } catch (err) {
      setError(messageOf(err))
    }
  }

  const link = saved ? autolinkOf(saved, location.origin) : null
  return (
    <Dialog title={t('Task key')} onClose={onClose} placement="sheet" testId="project-key">
      <div className="space-y-5">
        <form onSubmit={(e) => void submit(e)} className="flex items-start gap-2">
          <Field label={t('Key', { context: 'project' })} error={error} className="min-w-0 flex-1"
            description={encrypted ? t('Your server can read the key.') : undefined}>
            <Input value={value} onChange={(e) => { setValue(e.target.value.toUpperCase()); setError(null) }} placeholder="OT" maxLength={10}
              autoCapitalize="characters" autoComplete="off" spellCheck={false} data-autofocus />
          </Field>
          <Field label={t('Start number')} error={startError} className="w-32 shrink-0">
            <Input value={start} onChange={(e) => { setTyped(e.target.value.replace(/\D|^0+/g, '')); setStartError(null) }} placeholder={String(highest + 1)} maxLength={8}
              inputMode="numeric" autoComplete="off" />
          </Field>
          <Button variant="primary" type="submit" className="mt-6.5" disabled={next === saved && start === savedStart}>{t('Save')}</Button>
        </form>
        {link && (
          <section aria-label={t('GitHub autolink')} className="space-y-2" data-autolink>
            <h3 className="text-meta font-semibold text-muted">{t('GitHub autolink')}</h3>
            <AutolinkValue label={t('Reference prefix')} value={link.reference} />
            <AutolinkValue label={t('Target URL')} value={link.target} />
          </section>
        )}
      </div>
    </Dialog>
  )
}

function AutolinkValue({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center gap-2">
      <div className="min-w-0 flex-1">
        <p className="text-meta text-muted">{label}</p>
        <p className="break-all text-body text-default" dir="ltr">{value}</p>
      </div>
      <CopyButton text={value} size="sm" variant="secondary" aria-label={t('Copy {key}', { key: value })}>{t('Copy')}</CopyButton>
    </div>
  )
}
