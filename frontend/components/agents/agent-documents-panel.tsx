'use client'

import { useEffect, useRef, useState } from 'react'
import { useTranslations } from 'next-intl'
import { FilePlus2, Library } from 'lucide-react'
import { del, get, post } from '@/services/api'
import { AgentCapabilitySection } from './agent-capability-section'

type Document = { id: string; title: string }

export function AgentDocumentsPanel({ agentId }: { agentId: string }) {
  const t = useTranslations('agentDocuments')
  const path = `/agents/${encodeURIComponent(agentId)}/documents`
  const [documents, setDocuments] = useState<Document[]>([])
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  useEffect(() => {
    let current = true
    void get<Document[]>(path).then(items => { if (current) setDocuments(items) },
      () => { if (current) setError(t('failed')) })
    return () => { current = false }
  }, [path, t])
  const update = async (fn: () => Promise<void>) => {
    setBusy(true)
    setError('')
    try {
      await fn()
      setDocuments(await get<Document[]>(path))
    } catch {
      setError(t('failed'))
    } finally {
      setBusy(false)
    }
  }
  return (
    <AgentCapabilitySection icon={<Library />} title={t('title')} description={t('description')} actions={
      <button type="button" className="dao-btn-ghost px-3 py-1.5 text-xs" disabled={busy} onClick={() => input.current?.click()}>
        <FilePlus2 className="size-3.5" />{t('import')}
      </button>
    }>
        <input ref={input} type="file" accept=".txt,.md,text/plain,text/markdown" disabled={busy}
          hidden onChange={event => {
            const file = event.target.files?.[0]
            event.target.value = ''
            if (!file) return
            if (file.size > 64 * 1024) { setError(t('tooLarge')); return }
            void update(async () => { await post(path, { title: file.name, text: await file.text() }) })
          }} />
      {error && <p role="alert" className="mt-3 text-sm text-destructive">{error}</p>}
      {documents.length > 0 && <ul className="mt-4 divide-y divide-border/70 border-t border-border/70">
        {documents.map(doc => <li key={doc.id} className="flex items-center justify-between gap-2 py-2 text-sm">
          <span className="break-all">{doc.title}</span>
          <button type="button" className="dao-btn-ghost" disabled={busy}
            onClick={() => void update(async () => { await del(`${path}/${doc.id}`) })}>{t('remove')}</button>
        </li>)}
      </ul>}
    </AgentCapabilitySection>
  )
}
