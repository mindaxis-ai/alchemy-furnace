'use client'

import { useEffect, useState } from 'react'
import { useTranslations } from 'next-intl'
import { Cable } from 'lucide-react'
import { del, get, put } from '@/services/api'
import { AgentCapabilitySection, AgentCapabilitySwitch } from './agent-capability-section'

type Config = { endpoint: string; has_token: boolean; allowed_tools: string[] }
type Tool = { name: string; description?: string }
type Connection = { config: Config | null; tools?: Tool[] }

export function AgentMCPPanel({ agentId }: { agentId: string }) {
  const t = useTranslations('agentMCP')
  const path = `/agents/${encodeURIComponent(agentId)}/mcp`
  const [loaded, setLoaded] = useState(false)
  const [config, setConfig] = useState<Config | null>(null)
  const [endpoint, setEndpoint] = useState('')
  const [token, setToken] = useState('')
  const [tools, setTools] = useState<Tool[]>([])
  const [allowed, setAllowed] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    let live = true
    void (async () => {
      try {
        const result = await get<Connection>(path)
        if (!live) return
        setConfig(result.config)
        setEndpoint(result.config?.endpoint ?? '')
        setAllowed(result.config?.allowed_tools ?? [])
        setLoaded(true)
        if (result.config) {
          const catalog = await get<Tool[]>(`${path}/tools`)
          if (live) setTools(catalog)
        }
      } catch {
        if (live) setError(t('failed'))
      }
    })()
    return () => { live = false }
  }, [path, t])

  const update = async (action: () => Promise<Connection>) => {
    setBusy(true)
    setError('')
    try {
      const result = await action()
      setConfig(result.config)
      setEndpoint(result.config?.endpoint ?? '')
      setAllowed(result.config?.allowed_tools ?? [])
      setTools(result.tools ?? [])
      setToken('')
    } catch (err) {
      setError(err instanceof Error ? err.message : t('failed'))
    } finally {
      setBusy(false)
    }
  }

  const connectionChanged = endpoint.trim() !== config?.endpoint || Boolean(token)
  const save = () => update(() => put<Connection>(path, {
    endpoint: endpoint.trim(),
    ...(token ? { token } : {}),
    allowed_tools: connectionChanged ? [] : allowed,
  }))

  return (
    <AgentCapabilitySection icon={<Cable />} title={t('title')} description={t('description')}>
      <form className="mt-4 space-y-3" onSubmit={event => { event.preventDefault(); void save() }}>
        <label className="block text-sm">
          {t('endpoint')}
          <input type="url" required maxLength={2048} value={endpoint} disabled={busy || !loaded}
            onChange={event => setEndpoint(event.target.value)} placeholder="https://example.com/mcp"
            className="dao-input mt-1 block" />
        </label>
        <label className="block text-sm">
          {t('token')}
          <input type="password" autoComplete="off" maxLength={8192} value={token} disabled={busy || !loaded}
            onChange={event => setToken(event.target.value)} placeholder={config?.has_token ? t('tokenSaved') : ''}
            className="dao-input mt-1 block" />
        </label>
        {!connectionChanged && tools.length > 0 && (
          <fieldset disabled={busy} className="max-h-48 space-y-2 overflow-y-auto">
            <legend className="mb-2 text-sm font-medium">{t('tools')}</legend>
            {tools.map(tool => (
              <div key={tool.name} className="flex items-start justify-between gap-2 rounded-xl border border-border/60 bg-muted/25 px-3 py-2 break-all text-sm">
                <span>{tool.name}<span className="block text-xs text-muted-foreground">{tool.description}</span></span>
                <AgentCapabilitySwitch label={tool.name} checked={allowed.includes(tool.name)} disabled={busy}
                  onChange={checked => setAllowed(previous => checked
                    ? [...previous, tool.name]
                    : previous.filter(name => name !== tool.name))} />
              </div>
            ))}
          </fieldset>
        )}
        <div className="flex flex-wrap gap-2">
          <button type="submit" className="dao-btn-gold px-3 py-1.5 text-xs" disabled={!loaded || busy || !endpoint.trim()}>
            {t(busy ? 'saving' : connectionChanged ? 'connect' : 'save')}
          </button>
          {config && <button type="button" className="dao-btn-ghost px-3 py-1.5 text-xs" disabled={busy}
            onClick={() => void update(() => del<Connection>(path))}>{t('disconnect')}</button>}
        </div>
      </form>
      {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
    </AgentCapabilitySection>
  )
}
