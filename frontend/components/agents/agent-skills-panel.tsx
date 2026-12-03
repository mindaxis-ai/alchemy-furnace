'use client'

import { useEffect, useRef, useState } from 'react'
import { useTranslations } from 'next-intl'
import { BookOpen, ChevronDown, FileText, PackagePlus } from 'lucide-react'
import { del, get, post, put, request } from '@/services/api'
import { AgentCapabilitySection, AgentCapabilitySwitch } from './agent-capability-section'

type Skill = { name: string; description: string; enabled: boolean }
type LibrarySkill = Skill & { mcp_tools: string[]; available_tools: string[] }

export function AgentSkillsPanel({ agentId }: { agentId: string }) {
  const t = useTranslations('agentSkills')
  const path = `/agents/${encodeURIComponent(agentId)}/skills`
  const libraryPath = `/agents/${encodeURIComponent(agentId)}/skill-library`
  const [library, setLibrary] = useState<LibrarySkill[]>([])
  const [skills, setSkills] = useState<Skill[] | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const zipInput = useRef<HTMLInputElement>(null)
  const markdownInput = useRef<HTMLInputElement>(null)

  useEffect(() => {
    let live = true
    void get<Skill[]>(path).then(
      result => { if (live) setSkills(result) },
      () => { if (live) setError(t('failed')) },
    )
    void get<LibrarySkill[]>(libraryPath).then(
      result => { if (live) setLibrary(result) },
      () => { if (live) setError(t('failed')) },
    )
    return () => { live = false }
  }, [path, libraryPath, t])

  const updateLibrary = async (action: () => Promise<LibrarySkill[]>) => {
    setBusy(true)
    setError('')
    try {
      setLibrary(await action())
    } catch (err) {
      setError(err instanceof Error ? err.message : t('failed'))
    } finally {
      setBusy(false)
    }
  }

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
    <AgentCapabilitySection icon={<BookOpen />} title={t('title')} description={t('description')} actions={
      <>
        <button type="button" className="dao-btn-gold px-3 py-1.5 text-xs disabled:opacity-50" disabled={busy} onClick={() => zipInput.current?.click()}>
          <PackagePlus className="size-3.5" />{t('installZip')}
        </button>
        <button type="button" className="dao-btn-ghost px-3 py-1.5 text-xs disabled:opacity-50" disabled={!skills || busy} onClick={() => markdownInput.current?.click()}>
          <FileText className="size-3.5" />{t('import')}
        </button>
      </>
    }>
        <input ref={zipInput} type="file" accept=".zip,application/zip" disabled={busy} hidden
          onChange={event => {
            const file = event.target.files?.[0]
            event.target.value = ''
            if (!file) return
            void updateLibrary(async () => {
              await request('/skill-library', {
                method: 'POST',
                headers: { 'Content-Type': 'application/zip' },
                body: file,
              })
              return get<LibrarySkill[]>(libraryPath)
            })
          }}
        />
      {(library.length > 0 || Boolean(skills?.length)) && (
      <ul className="mt-4 divide-y divide-border/70 border-t border-border/70">
      {library.map(skill => (
        <li key={skill.name} className="space-y-2 py-3">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0 break-words">
              <p className="text-sm font-semibold text-foreground">{skill.name}</p>
              <p className="mt-0.5 text-xs leading-relaxed text-muted-foreground">{skill.description}</p>
            </div>
            <AgentCapabilitySwitch label={skill.name} disabled={busy} checked={skill.enabled} onChange={enabled => {
              void updateLibrary(() => put<LibrarySkill[]>(`${libraryPath}/${encodeURIComponent(skill.name)}`, { enabled }))
            }} />
          </div>
          {skill.enabled && <code className="block w-fit rounded-md bg-sage/10 px-2 py-1 text-xs text-sage" title={t('invoke', { name: skill.name })}>/skill {skill.name}</code>}
          {skill.enabled && skill.available_tools.length > 0 && (
            <details className="group rounded-xl border border-border/60 bg-muted/25 px-3 py-2">
              <summary className="flex cursor-pointer list-none items-center gap-2 text-xs font-medium text-sage [&::-webkit-details-marker]:hidden">
                <ChevronDown className="size-3.5 group-open:rotate-180" />
                {t('mappedTools')}
                <span className="ml-auto tabular-nums">{skill.mcp_tools.length}/{skill.available_tools.length}</span>
              </summary>
              <div className="mt-2 grid gap-2 sm:grid-cols-2">
              {skill.available_tools.map(tool => (
                <div key={tool} className="flex min-w-0 items-center justify-between gap-2 rounded-lg bg-card/70 px-2 py-1.5">
                  <span className="break-all font-mono text-xs">{tool}</span>
                  <AgentCapabilitySwitch label={tool} checked={skill.mcp_tools.includes(tool)} disabled={busy} onChange={checked => {
                    const tools = checked
                      ? [...skill.mcp_tools, tool]
                      : skill.mcp_tools.filter(name => name !== tool)
                    void updateLibrary(() => put<LibrarySkill[]>(`${libraryPath}/${encodeURIComponent(skill.name)}`, {
                      enabled: true, mcp_tools: tools,
                    }))
                  }} />
                </div>
              ))}
              </div>
            </details>
          )}
        </li>
      ))}
      {skills?.map(skill => {
        const skillPath = `${path}/${encodeURIComponent(skill.name)}`
        return (
          <li key={`legacy-${skill.name}`} className="flex flex-wrap items-center justify-between gap-3 py-3">
            <div className="min-w-0 flex-1 break-words">
              <p className="text-sm font-semibold">{skill.name}</p>
              <p className="mt-0.5 text-xs text-muted-foreground">{skill.description}</p>
            </div>
            <AgentCapabilitySwitch label={skill.name} checked={skill.enabled} disabled={busy}
              onChange={enabled => void update(() => put<Skill[]>(skillPath, { enabled }))} />
            <button type="button" disabled={busy} className="dao-btn-ghost px-3 py-1.5 text-xs"
              onClick={() => void update(() => del<Skill[]>(skillPath))}>{t('remove', { name: skill.name })}</button>
          </li>
        )
      })}
      </ul>
      )}
        <input ref={markdownInput} type="file" accept=".md,text/markdown" disabled={!skills || busy} hidden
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
      {error && <p role="alert" className="mt-3 text-sm text-destructive">{error}</p>}
    </AgentCapabilitySection>
  )
}
