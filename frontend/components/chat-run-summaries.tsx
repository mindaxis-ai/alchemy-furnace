'use client'

import { useState, useSyncExternalStore } from 'react'
import { useTranslations } from 'next-intl'
import { get } from '@/services/api'
import { getDefaultRunLogEnabled, getRunLogEnabled, subscribeRunLog } from '@/lib/run-log-pref'

type Run = { id: string; status: string; started_at: string; elapsed_ms?: number }

export function ChatRunSummaries({ sessionId }: { sessionId: string }) {
  const visible = useSyncExternalStore(subscribeRunLog, getRunLogEnabled, getDefaultRunLogEnabled)
  return visible ? <RunSummaries sessionId={sessionId} /> : null
}

function RunSummaries({ sessionId }: { sessionId: string }) {
  const t = useTranslations('chatRuns')
  const [runs, setRuns] = useState<Run[]>([])
  const [open, setOpen] = useState(false)
  const [error, setError] = useState(false)
  return (
    <details className="relative text-xs" onToggle={event => {
      setOpen(event.currentTarget.open)
      if (!event.currentTarget.open) return
      setError(false)
      void get<Run[]>(`/chat/sessions/${encodeURIComponent(sessionId)}/run-summaries`).then(setRuns, () => setError(true))
    }}>
      <summary className="cursor-pointer whitespace-nowrap">{t('title')}</summary>
      {open && <div className="absolute right-0 z-30 mt-2 max-h-60 w-64 overflow-auto rounded border bg-card p-3 shadow">
        {error ? <p role="alert">{t('failed')}</p> : (
          <ul className="space-y-2">
            {runs.map(run => (
              <li key={run.id} className="flex justify-between gap-2">
                <time>{new Date(run.started_at).toLocaleTimeString()}</time>
                <span>{t(`status.${run.status}`)}</span>
                {run.elapsed_ms !== undefined && <span>{(run.elapsed_ms / 1000).toFixed(1)} s</span>}
              </li>
            ))}
          </ul>
        )}
      </div>}
    </details>
  )
}
