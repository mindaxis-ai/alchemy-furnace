'use client'

import { useEffect, useState } from 'react'
import { useTranslations } from 'next-intl'
import { del, get, post, put } from '@/services/api'

type Skill = { name: string; description: string; enabled: boolean }

export function AgentSkillsPanel({ agentId }: { agentId: string }) {
  const t = useTranslations('agentSkills')
  const path = `/agents/${encodeURIComponent(agentId)}/skills`
  const [skills, setSkills] = useState<Skill[] | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    let live = true
    void get<Skill[]>(path).then(
      result => { if (live) setSkills(result) },
      () => { if (live) setError(t('failed')) },
    )
    return () => { live = false }
  }, [path, t])

  const update = async (action: () => Promise<Skill[]>) => {
    setBusy(true)
    setError('')
    try {
      setSkills(await action())
    } catch (err) {
      setError(err instanceof Error ? err.message : t('failed'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="dao-card mb-6 space-y-3 p-5">
      <h2 className="font-medium">{t('title')}</h2>
      <p className="text-sm text-muted-foreground">{t('description')}</p>
      <label className="block text-sm">
        {t('import')}
        <input type="file" accept=".md,text/markdown" disabled={!skills || busy} className="mt-1 block max-w-full"
          onChange={event => {
            const file = event.target.files?.[0]
            event.target.value = ''
            if (!file) return
            if (file.size > 32 * 1024) {
              setError(t('tooLarge'))
              return
            }
            void update(async () => post<Skill[]>(path, { markdown: await file.text() }))
          }}
        />
      </label>
      {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
      {skills?.length ? (
        <ul className="divide-y divide-border">
          {skills.map(skill => {
            const skillPath = `${path}/${encodeURIComponent(skill.name)}`
            return (
              <li key={skill.name} className="flex flex-wrap items-center justify-between gap-2 py-2">
                <label className="flex items-start gap-2 text-sm">
                  <input type="checkbox" className="mt-1" checked={skill.enabled} disabled={busy}
                    onChange={event => {
                      const enabled = event.target.checked
                      void update(() => put<Skill[]>(skillPath, { enabled }))
                    }}
                  />
                  <span className="break-words">{skill.name}<span className="block text-muted-foreground">{skill.description}</span></span>
                </label>
                <button type="button" disabled={busy} className="dao-btn-ghost text-xs"
                  onClick={() => void update(() => del<Skill[]>(skillPath))}>{t('remove', { name: skill.name })}</button>
              </li>
            )
          })}
        </ul>
      ) : null}
    </section>
  )
}
