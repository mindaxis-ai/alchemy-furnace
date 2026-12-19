'use client'

import { useEffect, useState } from 'react'
import { BookOpen, Cable } from 'lucide-react'
import Link from 'next/link'
import { useTranslations } from 'next-intl'
import { get, put } from '@/services/api'
import type { ArchiveBinding } from '@/services/types'

type Catalog = { endpoint: string; online: boolean; libraries: { id: number; name: string }[] | null }

function useCatalog() {
  const [catalog, setCatalog] = useState<Catalog | null>()
  useEffect(() => {
    let live = true
    get<Catalog>('/archive').then(data => { if (live) setCatalog(data) })
      .catch(() => { if (live) setCatalog(null) })
    return () => { live = false }
  }, [])
  return [catalog, setCatalog] as const
}

export function ArchiveSettings() {
  const t = useTranslations('archiveBinding')
  const [catalog, setCatalog] = useCatalog()
  const [draft, setDraft] = useState<string>()
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  const address = draft ?? (catalog?.endpoint || 'http://127.0.0.1:17831/mcp')
  async function connect(endpoint: string) {
    if (catalog?.endpoint && endpoint !== catalog.endpoint && !window.confirm(t('confirm'))) return
    setBusy(true)
    setFailed(false)
    try {
      setCatalog(await put<Catalog>('/archive', { endpoint }))
      setDraft(undefined)
    } catch {
      setFailed(true)
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="mx-auto max-w-6xl px-4 py-8 sm:px-6">
      <div className="mb-6 flex min-w-0 items-center gap-3">
        <BookOpen aria-hidden className="size-6 shrink-0 text-gold" />
        <div className="min-w-0">
          <h1 className="page-title">{t('pageTitle')}</h1>
          <p className="page-subtitle">{t('guide')}</p>
        </div>
      </div>
      <section className="dao-card min-w-0 space-y-4 p-5" aria-labelledby="archive-address">
        <label id="archive-address" htmlFor="archive-endpoint" className="flex items-center gap-2 font-serif font-bold text-gold">
          <Cable aria-hidden className="size-5 shrink-0" />
          {t('address')}
        </label>
        <div className="flex flex-col gap-3 lg:flex-row lg:items-center">
          <input id="archive-endpoint" className="dao-input min-w-0 font-mono text-sm lg:flex-1" value={address}
            disabled={busy || catalog === undefined} spellCheck={false} onChange={e => setDraft(e.target.value)} />
          <div className="flex flex-wrap gap-3 text-sm">
            <button type="button" className="dao-btn-primary" disabled={busy || !address.trim() || catalog === undefined}
              onClick={() => void connect(address.trim())}>{t(busy ? 'busy' : 'connect')}</button>
            {catalog?.endpoint && <button type="button" className="dao-btn-ghost" disabled={busy}
              onClick={() => void connect('')}>{t('disconnect')}</button>}
          </div>
        </div>
        {(failed || catalog === null || (catalog?.endpoint && !catalog.online)) &&
          <p role="alert" className="break-words text-sm text-destructive">{t('offline')}</p>}
        {catalog?.endpoint && catalog.endpoint !== address && <p className="break-all text-sm">{t('stored')} {catalog.endpoint}</p>}
        {catalog?.online && <p role="status" className="text-sm text-sage">{t('online', { count: catalog.libraries?.length ?? 0 })}</p>}
        <p className="border-t border-border/60 pt-3 text-sm leading-relaxed text-muted-foreground">{t('usage')}</p>
      </section>
    </div>
  )
}

type PickerProps = { agentId: string; initial?: ArchiveBinding; onChange?: never }
  | { agentId?: never; initial?: never; onChange: (binding?: ArchiveBinding) => void }

export function ArchivePicker({ agentId, initial, onChange }: PickerProps) {
  const t = useTranslations('archiveBinding')
  const [catalog] = useCatalog()
  const [ids, setIds] = useState(initial?.kb_ids ?? [])
  const [status, setStatus] = useState<'saving' | 'saved' | 'error'>()
  const libraries = catalog?.libraries ?? []
  const stale = ids.some(id => !libraries.some(lib => lib.id === id)) || (ids.length > 0 && initial && initial.endpoint !== catalog?.endpoint)
  function select(next: number[]) {
    setIds(next)
    setStatus(undefined)
    onChange?.(next.length && catalog ? { endpoint: catalog.endpoint, kb_ids: next } : undefined)
  }
  async function save() {
    setStatus('saving')
    try {
      await put('/agents/' + encodeURIComponent(agentId!) + '/archive', { endpoint: catalog?.endpoint ?? '', kb_ids: ids })
      setStatus('saved')
    } catch {
      setStatus('error')
    }
  }
  return (
    <fieldset disabled={status === 'saving'} className="min-w-0 space-y-3 rounded-2xl border border-sage/25 p-4 text-sm">
      <legend className="px-1 font-medium">{t('title')}</legend>
      <Link href="/settings?tab=archive" className="text-muted-foreground underline underline-offset-4">{t('settings')}</Link>
      {catalog === undefined ? <p>{t('busy')}</p> : catalog === null || (catalog.endpoint && !catalog.online)
        ? <p>{t('offline')}</p> : catalog.online && !libraries.length ? <p>{t('empty')}</p> : null}
      {!!libraries.length && <div className="max-h-44 space-y-2 overflow-y-auto">
        {libraries.map(lib => <label key={lib.id} className="flex items-center gap-2 break-all">
          <input type="checkbox" checked={ids.includes(lib.id)} disabled={!ids.includes(lib.id) && ids.length >= 128}
            onChange={e => select(e.target.checked ? [...ids, lib.id] : ids.filter(id => id !== lib.id))} />
          {lib.name}
        </label>)}
      </div>}
      {agentId && catalog !== undefined && (catalog?.online || initial) && <div className="flex flex-wrap items-center gap-3">
        {stale && <button type="button" className="dao-btn-ghost" onClick={() => select([])}>{t('clear')}</button>}
        <button type="button" className="dao-btn-primary" disabled={Boolean(stale)} onClick={() => void save()}>{t('save')}</button>
        {status && <span role="status">{t(status)}</span>}
      </div>}
    </fieldset>
  )
}
