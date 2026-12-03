'use client'

import Link from 'next/link'
import { useCallback, useEffect, useState } from 'react'
import { useTranslations } from 'next-intl'
import { CalendarClock } from 'lucide-react'
import { chatSessionHref } from '@/lib/chat-route'
import { del, get, post } from '@/services/api'
import type { MCPProposal } from '@/services/chatService'
import { AgentCapabilitySection, AgentCapabilitySwitch } from './agent-capability-section'

type Task = { id: string; agent_id: string; prompt: string; next_at: string | null }
type Execution = { id: string; task_id: string; status: string; due_at: string; session_id: string; error: string }
type Dashboard = { tasks: Task[]; executions: Execution[] }

export function AgentSchedulePanel({ agentId }: { agentId: string }) {
  const t = useTranslations('agentSchedule')
  const [dashboard, setDashboard] = useState<Dashboard>({ tasks: [], executions: [] })
  const [skills, setSkills] = useState<{ name: string; enabled: boolean }[]>([])
  const [prompt, setPrompt] = useState('')
  const [skill, setSkill] = useState('')
  const [at, setAt] = useState('')
  const [daily, setDaily] = useState(false)
  const [mcp, setMCP] = useState(false)
  const [review, setReview] = useState<{ id: string; proposal: MCPProposal | null } | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const load = useCallback(async () => {
    const [next, library] = await Promise.all([
      get<Dashboard>('/scheduled-tasks'),
      get<{ name: string; enabled: boolean }[]>(`/agents/${encodeURIComponent(agentId)}/skill-library`),
    ])
    setDashboard(next)
    setSkills(library)
  }, [agentId])

  useEffect(() => {
    const refresh = () => void load().catch(() => setError(t('failed')))
    refresh()
    const timer = window.setInterval(refresh, 5000)
    return () => window.clearInterval(timer)
  }, [load, t])

  const act = async (action: () => Promise<void>) => {
    setError('')
    setBusy(true)
    try {
      await action()
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : t('failed'))
    } finally {
      setBusy(false)
    }
  }
  const tasks = dashboard.tasks.filter(task => task.agent_id === agentId)
  const own = new Set(tasks.map(task => task.id))

  return (
    <AgentCapabilitySection icon={<CalendarClock />} title={t('title')} description={t('description')}>
      <form className="mt-4 space-y-3" onSubmit={event => {
        event.preventDefault()
        void act(async () => {
          await post('/scheduled-tasks', {
            agent_id: agentId, prompt, skill, daily, use_mcp: mcp,
            next_at: new Date(at).toISOString(), time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
          })
          setPrompt('')
          setAt('')
        })
      }}>
        <label className="block text-sm">{t('prompt')}
          <textarea required maxLength={4000} value={prompt} onChange={e => setPrompt(e.target.value)}
            className="dao-input mt-1 block min-h-20 resize-y" />
        </label>
        <div className="flex flex-wrap gap-3 text-sm">
          <label className="min-w-0 flex-1">{t('start')} <input className="dao-input mt-1" required type="datetime-local" value={at} onChange={e => setAt(e.target.value)} /></label>
          <label className="min-w-0 flex-1">Skill <select className="dao-input mt-1" value={skill} onChange={e => setSkill(e.target.value)}>
            <option value="">{t('noSkill')}</option>
            {skills.filter(item => item.enabled).map(item => <option key={item.name}>{item.name}</option>)}
          </select></label>
        </div>
        <div className="flex flex-wrap items-center gap-4 text-sm text-muted-foreground">
          <div className="flex items-center gap-2"><AgentCapabilitySwitch label={t('daily')} checked={daily} onChange={setDaily} />{t('daily')}</div>
          <div className="flex items-center gap-2"><AgentCapabilitySwitch label={t('mcp')} checked={mcp} onChange={setMCP} />{t('mcp')}</div>
          <button className="dao-btn-gold ml-auto px-3 py-1.5 text-xs" disabled={busy}>{t('add')}</button>
        </div>
      </form>
      {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
      {tasks.filter(task => task.next_at).map(task => (
        <div key={task.id} className="mt-3 flex flex-wrap items-center gap-2 border-t border-border/70 pt-3 text-sm">
          <span className="break-all">{task.prompt}</span>
          <time>{new Date(task.next_at!).toLocaleString()}</time>
          <button type="button" disabled={busy} className="dao-btn-ghost" onClick={() => void act(async () => {
            await del(`/scheduled-tasks/${task.id}`)
          })}>{t('cancel')}</button>
        </div>
      ))}
      {dashboard.executions.filter(run => own.has(run.task_id)).map(run => (
        <div key={run.id} className="mt-3 space-y-2 border-t border-border/70 pt-3 text-sm">
          <div className="flex flex-wrap items-center gap-2">
            <time>{new Date(run.due_at).toLocaleString()}</time>
            <span>{t(`status.${run.status}`)}</span>
            {run.session_id && <Link href={chatSessionHref(run.session_id)}>{t('result')}</Link>}
            {run.error && <span>{run.error}</span>}
          </div>
          {run.status === 'awaiting_approval' && (
            <>
              {review?.id !== run.id && <button type="button" className="dao-btn-ghost" disabled={busy}
                onClick={() => void act(async () => {
                  const { proposal } = await post<{ proposal: MCPProposal | null }>(`/scheduled-executions/${run.id}/proposal`)
                  setReview({ id: run.id, proposal })
                })}>{t('review')}</button>}
              {review?.id === run.id && (review.proposal ? (
                <div className="space-y-1">
                  <p className="break-all">{review.proposal.tool} · {review.proposal.endpoint}</p>
                  <pre className="whitespace-pre-wrap break-all">{review.proposal.arguments_json}</pre>
                  <button type="button" className="dao-btn-primary" disabled={busy} onClick={() => void act(async () => {
                    await post(`/scheduled-executions/${run.id}/decision`, { approval: review.proposal?.id })
                    setReview(null)
                  })}>{t('approve')}</button>
                </div>
              ) : <p>{t('noProposal')}</p>)}
              <button type="button" className="dao-btn-ghost" disabled={busy} onClick={() => void act(async () => {
                await post(`/scheduled-executions/${run.id}/decision`, { skip: true })
                setReview(null)
              })}>{t('skip')}</button>
            </>
          )}
        </div>
      ))}
    </AgentCapabilitySection>
  )
}
