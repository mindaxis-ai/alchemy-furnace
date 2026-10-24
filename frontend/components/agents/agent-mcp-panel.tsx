'use client'

import { useEffect, useState } from 'react'
import { useTranslations } from 'next-intl'
import { del, get, put } from '@/services/api'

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
    <section className="dao-card mb-6 space-y-3 p-5">
      <h2 className="font-medium">{t('title')}</h2>
      <p className="text-sm text-muted-foreground">{t('description')}</p>
      <form className="space-y-3" onSubmit={event => { event.preventDefault(); void save() }}>
        <label className="block text-sm">
          {t('endpoint')}
          <input type="url" required maxLength={2048} value={endpoint} disabled={busy || !loaded}
            onChange={event => setEndpoint(event.target.value)} placeholder="https://example.com/mcp"
            className="mt-1 block w-full rounded-lg border border-input bg-background px-3 py-2" />
        </label>
        <label className="block text-sm">
          {t('token')}
          <input type="password" autoComplete="off" maxLength={8192} value={token} disabled={busy || !loaded}
            onChange={event => setToken(event.target.value)} placeholder={config?.has_token ? t('tokenSaved') : ''}
            className="mt-1 block w-full rounded-lg border border-input bg-background px-3 py-2" />
        </label>
        {!connectionChanged && tools.length > 0 && (
          <fieldset disabled={busy} className="max-h-48 space-y-2 overflow-y-auto">
            <legend className="mb-2 text-sm font-medium">{t('tools')}</legend>
            {tools.map(tool => (
              <label key={tool.name} className="flex items-start gap-2 break-all text-sm">
                <input type="checkbox" checked={allowed.includes(tool.name)} className="mt-1"
                  onChange={event => setAllowed(previous => event.target.checked
                    ? [...previous, tool.name]
                    : previous.filter(name => name !== tool.name))} />
                <span>{tool.name}<span className="block text-muted-foreground">{tool.description}</span></span>
              </label>
            ))}
          </fieldset>
        )}
        <div className="flex flex-wrap gap-2">
          <button type="submit" className="dao-btn-primary" disabled={!loaded || busy || !endpoint.trim()}>
            {t(busy ? 'saving' : connectionChanged ? 'connect' : 'save')}
          </button>
          {config && <button type="button" className="dao-btn-ghost" disabled={busy}
            onClick={() => void update(() => del<Connection>(path))}>{t('disconnect')}</button>}
        </div>
      </form>
      {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
    </section>
  )
}
